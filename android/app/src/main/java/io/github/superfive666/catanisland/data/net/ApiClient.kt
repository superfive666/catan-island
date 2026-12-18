package io.github.superfive666.catanisland.data.net

import io.github.superfive666.catanisland.domain.RoomInput
import java.io.IOException
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerializationException
import okhttp3.Call
import okhttp3.Callback
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response

/** Failure of an API call, classified so the UI can pick a message and a recovery. */
sealed class ApiException(message: String, cause: Throwable? = null) : Exception(message, cause) {
    /**
     * The server answered with the contract's `Error` envelope (or at least a status). [code] is what the UI keys on;
     * [serverMessage] is for logs only and never shown to players.
     */
    class Server(
        val status: Int,
        val code: ErrorCode,
        val serverMessage: String,
        /** The server's `Retry-After` hint in milliseconds, if it sent one. */
        val retryAfterMs: Long? = null,
    ) : ApiException("HTTP $status ${code.wire}: $serverMessage") {
        /** 404: missing, or not a member (the contract answers both alike, so a room number is no oracle). */
        val isNotFound: Boolean get() = status == HTTP_NOT_FOUND

        /** 403: not the owner, wrong password, or not this seat's turn. */
        val isForbidden: Boolean get() = status == HTTP_FORBIDDEN

        /** 409: already in a room, room full or not open, or a stale `expected_version`. */
        val isConflict: Boolean get() = status == HTTP_CONFLICT

        /** 422: a GAME-RULES §14 rule violation on the action route. */
        val isRuleViolation: Boolean get() = status == HTTP_UNPROCESSABLE
    }

    /** No usable answer: DNS, connect, TLS or timeout failure. */
    class Network(cause: IOException) : ApiException("network: ${cause.javaClass.simpleName}", cause)

    /** The server answered with something that does not match the contract. */
    class Protocol(detail: String, cause: Throwable? = null) : ApiException("protocol: $detail", cause)

    companion object {
        const val HTTP_FORBIDDEN = 403
        const val HTTP_NOT_FOUND = 404
        const val HTTP_CONFLICT = 409
        const val HTTP_UNPROCESSABLE = 422
    }
}

/** True if retrying later may succeed without user action. */
val ApiException.isTransient: Boolean
    get() = this is ApiException.Network ||
        (this is ApiException.Server && (status >= 500 || code == ErrorCode.RATE_LIMITED))

/**
 * Bounded automatic retry for requests the server refused before doing any work: `429 rate_limited` on every call,
 * and `503 unavailable` on room creation (where the contract declares it transient). Retries wait [backoff] (or the
 * server's `Retry-After`, capped at [maxDelayMs]); after [maxRetries] the error reaches the caller.
 */
class RetryPolicy(
    val maxRetries: Int = 3,
    val backoff: Backoff = Backoff(baseMs = 1_000, maxMs = 4_000),
    val maxDelayMs: Long = 10_000,
    val sleep: suspend (Long) -> Unit = { delay(it) },
) {
    init {
        require(maxRetries >= 0 && maxDelayMs > 0) { "need maxRetries >= 0 and maxDelayMs > 0" }
    }

    /** Delay before retry [attempt] (0-based) of a request that failed with [error]. */
    fun delayFor(attempt: Int, error: ApiException.Server): Long =
        (error.retryAfterMs ?: backoff.delayFor(attempt)).coerceIn(0, maxDelayMs)

    companion object {
        /** No automatic retries (probes, tests). */
        val NONE = RetryPolicy(maxRetries = 0)
    }
}

/**
 * Typed client for every REST route of contracts/openapi.yaml 1.0.0.
 *
 * [baseUrl] and [token] are read per call, so a new session applies immediately. [onUnauthorized] fires for a 401
 * on an authenticated call: the session is no longer valid. Input is validated before anything is sent
 * ([IllegalArgumentException]); server failures are [ApiException]s.
 */
class ApiClient(
    private val http: OkHttpClient,
    private val baseUrl: () -> String,
    private val token: () -> String?,
    private val onUnauthorized: () -> Unit,
    private val retry: RetryPolicy = RetryPolicy(),
) {
    // ---- system / auth ----

    /** `GET /healthz`. */
    suspend fun health() {
        call<Unit>("GET", "healthz", authed = false, out = null)
    }

    /** `GET /api/v1/auth/config`. */
    suspend fun authConfig(): AuthConfig =
        call("GET", "api/v1/auth/config", authed = false, out = AuthConfig.serializer())

    /** `POST /api/v1/auth/google`: exchanges a Google ID token for a session. */
    suspend fun loginGoogle(idToken: String): Session {
        require(idToken.length in 1..MAX_ID_TOKEN) { "invalid id token" }
        return call("POST", "api/v1/auth/google", false, encode(GoogleLoginRequest(idToken)), Session.serializer())
    }

    /** `POST /api/v1/auth/dev` (development servers only; 404 elsewhere). */
    suspend fun loginDev(username: String): Session =
        call("POST", "api/v1/auth/dev", false, encode(DevLoginRequest(username)), Session.serializer())

    /** `POST /api/v1/auth/logout`. */
    suspend fun logout() {
        call<Unit>("POST", "api/v1/auth/logout", body = EMPTY_BODY, out = null)
    }

    // ---- profile ----

    /** `GET /api/v1/me`. */
    suspend fun me(): User = call("GET", "api/v1/me", out = User.serializer())

    /** `PATCH /api/v1/me`. */
    suspend fun updateMe(update: ProfileUpdate): User {
        require(update.isValid()) { "invalid ProfileUpdate" }
        return call("PATCH", "api/v1/me", body = encode(update), out = User.serializer())
    }

    // ---- island / app ----

    /** `GET /api/v1/island`. */
    suspend fun island(): Island = call("GET", "api/v1/island", authed = false, out = Island.serializer())

    /** `GET /api/v1/app/latest`. */
    suspend fun latestApp(): AppRelease =
        call("GET", "api/v1/app/latest", authed = false, out = AppRelease.serializer())

    // ---- rooms ----

    /** `POST /api/v1/rooms` (201); the caller becomes owner in seat 0. */
    suspend fun createRoom(request: CreateRoomRequest): Room {
        require(request.isValid()) { "invalid CreateRoomRequest" }
        return call("POST", "api/v1/rooms", body = encode(request), out = Room.serializer(), retryUnavailable = true)
    }

    /** `GET /api/v1/rooms/current`; null when the caller holds no seat (404). */
    suspend fun currentRoom(): Room? = try {
        call("GET", "api/v1/rooms/current", out = Room.serializer())
    } catch (e: ApiException.Server) {
        if (e.code == ErrorCode.NOT_FOUND) null else throw e
    }

    /** `GET /api/v1/rooms/{number}`. */
    suspend fun room(number: String): Room = call("GET", roomPath(number), out = Room.serializer())

    /** `POST /api/v1/rooms/{number}/join` (idempotent for members). */
    suspend fun joinRoom(number: String, password: String?): Room {
        val request = JoinRoomRequest(password)
        require(request.isValid()) { "invalid JoinRoomRequest" }
        return call("POST", "${roomPath(number)}/join", body = encode(request), out = Room.serializer())
    }

    /** `POST /api/v1/rooms/{number}/leave` (204). */
    suspend fun leaveRoom(number: String) {
        call<Unit>("POST", "${roomPath(number)}/leave", body = EMPTY_BODY, out = null)
    }

    /** `POST /api/v1/rooms/{number}/bots`: owner only, fills the lowest empty seat. */
    suspend fun addBot(number: String): Room =
        call("POST", "${roomPath(number)}/bots", body = EMPTY_BODY, out = Room.serializer())

    /** `DELETE /api/v1/rooms/{number}/seats/{seat}`: owner only, the seat must hold a bot. */
    suspend fun removeBot(number: String, seat: Int): Room {
        require(seat in 0 until MAX_PLAYERS) { "seat out of range" }
        return call("DELETE", "${roomPath(number)}/seats/$seat", out = Room.serializer())
    }

    /**
     * `POST /api/v1/rooms/{number}/start`: owner only; empty seats become bots. [turnSeconds] is the game's turn
     * clock; null sends `{}`, which keeps the server default.
     */
    suspend fun startGame(number: String, turnSeconds: Int? = null): Room {
        val request = StartGameRequest(turnSeconds)
        require(request.isValid()) { "invalid StartGameRequest" }
        return call("POST", "${roomPath(number)}/start", body = encode(request), out = Room.serializer())
    }

    // ---- game ----

    /** `GET /api/v1/rooms/{number}/game`: the caller's complete view, `events: []`. */
    suspend fun game(number: String): WsGameState =
        call("GET", "${roomPath(number)}/game", out = WsGameState.serializer())

    /** `POST /api/v1/rooms/{number}/game/actions`: the caller's new game.state on success. */
    suspend fun act(number: String, request: ActionRequest): WsGameState {
        require(request.isValid()) { "invalid ActionRequest" }
        return call("POST", "${roomPath(number)}/game/actions", body = encode(request), out = WsGameState.serializer())
    }

    // ---- plumbing ----

    private fun roomPath(number: String): String {
        require(RoomInput.isValidNumber(number)) { "invalid room number" }
        return "api/v1/rooms/$number"
    }

    private inline fun <reified T> encode(value: T): RequestBody =
        Wire.requestJson.encodeToString(kotlinx.serialization.serializer<T>(), value).toRequestBody(JSON)

    private suspend fun <T> call(
        method: String,
        path: String,
        authed: Boolean = true,
        body: RequestBody? = null,
        out: KSerializer<T>?,
        retryUnavailable: Boolean = false,
    ): T {
        var attempt = 0
        while (true) {
            try {
                return send(method, resolve(path), authed, body, out)
            } catch (e: ApiException.Server) {
                if (attempt >= retry.maxRetries || !e.isRetryable(retryUnavailable)) throw e
                retry.sleep(retry.delayFor(attempt, e))
                attempt++
            }
        }
    }

    private fun ApiException.Server.isRetryable(retryUnavailable: Boolean): Boolean =
        code == ErrorCode.RATE_LIMITED || (retryUnavailable && code == ErrorCode.UNAVAILABLE)

    private suspend fun <T> send(
        method: String,
        url: HttpUrl,
        authed: Boolean,
        body: RequestBody?,
        out: KSerializer<T>?,
    ): T {
        val builder = Request.Builder().url(url).method(method, body).header("Accept", "application/json")
        if (authed) {
            val bearer =
                token() ?: throw ApiException.Server(HTTP_UNAUTHORIZED, ErrorCode.UNAUTHENTICATED, "no session")
            builder.header("Authorization", "Bearer $bearer")
        }
        val response = try {
            http.newCall(builder.build()).await()
        } catch (e: IOException) {
            throw ApiException.Network(e)
        }
        // Reading and decoding the body may block on the network: never on the caller's (often main) thread.
        return withContext(Dispatchers.IO) { response.use { handle(it, authed, out) } }
    }

    private fun <T> handle(response: Response, authed: Boolean, out: KSerializer<T>?): T {
        val text = try {
            response.body?.string().orEmpty()
        } catch (e: IOException) {
            throw ApiException.Network(e)
        }
        if (!response.isSuccessful) {
            val error = runCatching { Wire.json.decodeFromString(ErrorBody.serializer(), text).error }.getOrNull()
            if (response.code == HTTP_UNAUTHORIZED && authed) onUnauthorized()
            throw ApiException.Server(
                status = response.code,
                code = error?.code?.takeIf { it != ErrorCode.UNKNOWN } ?: fallbackCode(response.code),
                serverMessage = error?.message.orEmpty(),
                retryAfterMs = response.header("Retry-After")?.trim()?.toLongOrNull()?.takeIf { it >= 0 }
                    ?.let { it * MS_PER_S },
            )
        }
        @Suppress("UNCHECKED_CAST")
        if (out == null) return Unit as T
        return try {
            Wire.json.decodeFromString(out, text)
        } catch (e: SerializationException) {
            throw ApiException.Protocol("response did not match the contract", e)
        } catch (e: IllegalArgumentException) {
            throw ApiException.Protocol("response did not match the contract", e)
        }
    }

    private fun resolve(path: String): HttpUrl {
        val base = baseUrl().trimEnd('/').toHttpUrlOrNull()
            ?: throw ApiException.Protocol("server URL is not a valid http(s) URL")
        return base.newBuilder().addPathSegments(path).build()
    }

    companion object {
        private val JSON = "application/json; charset=utf-8".toMediaType()
        private val EMPTY_BODY: RequestBody = "{}".toRequestBody(JSON)
        private const val MS_PER_S = 1_000L
        private const val HTTP_UNAUTHORIZED = 401
        private const val MAX_ID_TOKEN = 8192

        /** The code to assume when a non-2xx answer has no usable contract error body (a proxy page, a new code). */
        fun fallbackCode(status: Int): ErrorCode = when (status) {
            400 -> ErrorCode.INVALID_ARGUMENT
            401 -> ErrorCode.UNAUTHENTICATED
            403 -> ErrorCode.FORBIDDEN
            404 -> ErrorCode.NOT_FOUND
            422 -> ErrorCode.ILLEGAL_ACTION
            429 -> ErrorCode.RATE_LIMITED
            503 -> ErrorCode.UNAVAILABLE
            else -> if (status >= 500) ErrorCode.INTERNAL else ErrorCode.UNKNOWN
        }
    }
}

/** Suspends until the call completes; cancelling the coroutine cancels the HTTP call. */
suspend fun Call.await(): Response = suspendCancellableCoroutine { cont ->
    enqueue(
        object : Callback {
            override fun onResponse(call: Call, response: Response) {
                if (cont.isActive) cont.resume(response) else response.close()
            }

            override fun onFailure(call: Call, e: IOException) {
                if (!cont.isCancelled) cont.resumeWithException(e)
            }
        },
    )
    cont.invokeOnCancellation { runCatching { cancel() } }
}
