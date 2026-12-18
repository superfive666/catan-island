package io.github.superfive666.catanisland.testing

import io.github.superfive666.catanisland.data.net.ActionRequest
import io.github.superfive666.catanisland.data.net.AuthConfig
import io.github.superfive666.catanisland.data.net.ErrorBody
import io.github.superfive666.catanisland.data.net.ErrorCode
import io.github.superfive666.catanisland.data.net.ErrorDetail
import io.github.superfive666.catanisland.data.net.Gender
import io.github.superfive666.catanisland.data.net.Phase
import io.github.superfive666.catanisland.data.net.Room
import io.github.superfive666.catanisland.data.net.RoomStatus
import io.github.superfive666.catanisland.data.net.Seat
import io.github.superfive666.catanisland.data.net.SeatKind
import io.github.superfive666.catanisland.data.net.Session
import io.github.superfive666.catanisland.data.net.User
import io.github.superfive666.catanisland.data.net.UserStats
import io.github.superfive666.catanisland.data.net.Wire
import io.github.superfive666.catanisland.data.net.WsGameState
import io.github.superfive666.catanisland.data.net.WsHello
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.TimeUnit
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.decodeFromJsonElement
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest

/**
 * An in-memory server speaking the REST + WebSocket contract for auth, profile and rooms (the local mock server
 * the client tests run against). It follows the contract's semantics: dev login, one active room per user, 404 for
 * non-members, owner-only routes (403), 409 conflicts, and `room.state` pushes to every connected member after each
 * change. Starting a game pushes the `WsMessage.game-state-main` fixture view, or, when [scripted], runs a
 * [FakeGame] behind the action route and pushes each seat its own view after every step.
 *
 * Test hooks ([joinAs], [closeRoom], [dropSockets]) play the other players and the server's own events.
 */
class FakeServer(
    private val devLogin: Boolean = true,
    private val googleClientId: String = "",
    /** Started rooms play a [FakeGame] (actions, bots, pushes) instead of the static fixture view. */
    private val scripted: Boolean = false,
) {
    val web = MockWebServer()
    private val lock = Any()
    private val users = mutableMapOf<String, FakeUser>() // by token
    private val rooms = mutableMapOf<String, FakeRoom>()
    private val sockets = mutableMapOf<Long, Peer>()
    private var nextUserId = 7L
    private var nextRoom = 482913

    /** Delays the logout answer (the session is revoked at once), to race other calls against a logout. */
    @Volatile
    var logoutDelayMs = 0L

    /**
     * Delays the `GET /me` answer (its body is read at once): a profile read that the server answered before a
     * write, but that reaches the client after it.
     */
    @Volatile
    var meDelayMs = 0L

    /** Delays the `GET /rooms/current` answer (read at once), like [meDelayMs]. */
    @Volatile
    var currentRoomDelayMs = 0L

    /**
     * Delays the answer to every write (POST, PATCH, DELETE), as on a slow network. The write applies and its pushes
     * go out at once, as on the real server, so the client sees the new state over the socket before its own command
     * completes.
     */
    @Volatile
    var writeReplyDelayMs = 0L

    /** While true, WebSocket upgrades fail (503): the realtime channel is down, REST still answers. */
    @Volatile
    var realtimeDown = false

    /** Every request seen, as "METHOD /path", oldest first. */
    val calls: MutableList<String> = CopyOnWriteArrayList()

    /** Base URL for the client. */
    val url: String get() = web.url("/").toString()

    /** Every room number created so far, oldest first. */
    val roomNumbers: List<String> get() = synchronized(lock) { rooms.keys.toList() }

    fun start() {
        web.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse = synchronized(lock) {
                calls += "${request.method} ${request.requestUrl!!.encodedPath}"
                route(request).also { if (request.method in WRITES) it.lagHeaders(writeReplyDelayMs) }
            }
        }
        web.start()
    }

    fun shutdown() {
        dropSockets()
        web.shutdown()
    }

    // ---- test hooks ----

    /** Another player signs in as [username] and joins [number]; members get a `room.state` push. */
    fun joinAs(username: String, number: String) = synchronized(lock) {
        val user = login(username)
        val room = rooms.getValue(number)
        val free = room.seats.indexOfFirst { it.kind == SeatKind.EMPTY }
        room.seats[free] = SeatState(SeatKind.HUMAN, user.id, user.nickname)
        pushRoom(room)
    }

    /** The server closes [number] for [reason]; members get `room.closed` unless [notify] is false (they were away). */
    fun closeRoom(number: String, reason: String, notify: Boolean = true) = synchronized(lock) {
        val room = rooms.remove(number) ?: return@synchronized
        if (!notify) return@synchronized
        val data = buildJsonObject {
            put("number", number)
            put("reason", reason)
        }
        room.members().forEach { sockets[it]?.send("room.closed", data) }
    }

    /** Runs [block] on [number]'s scripted game under the server lock (pushes go out as it steps). */
    fun <T> withGame(number: String, block: (FakeGame) -> T): T = synchronized(lock) {
        block(rooms.getValue(number).game ?: error("room $number has no scripted game"))
    }

    /** Closes every server-side socket (a server restart or network drop); clients reconnect. */
    fun dropSockets() = synchronized(lock) {
        sockets.values.forEach { it.socket.close(GOING_AWAY, "restart") }
        sockets.clear()
    }

    /** True while [username] has a socket open. */
    fun connected(username: String): Boolean = synchronized(lock) {
        users.values.firstOrNull { it.nickname == username }?.let { sockets.containsKey(it.id) } == true
    }

    // ---- routing ----

    private fun route(request: RecordedRequest): MockResponse {
        val path = request.requestUrl!!.encodedPath
        val method = request.method!!
        if (path == "/api/v1/auth/config") return ok(AuthConfig(googleClientId, devLogin), AuthConfig.serializer())
        if (path == "/api/v1/auth/dev" && method == "POST") return devLogin(request)
        if (path == "/api/v1/island") {
            return MockResponse().setHeader(
                "Content-Type",
                "application/json",
            ).setBody(Fixtures.readContract("island.json"))
        }
        val user = request.getHeader("Authorization")?.removePrefix("Bearer ")?.let { users[it] }
            ?: return error(401, ErrorCode.UNAUTHENTICATED)
        return when {
            path == "/api/v1/ws" -> if (realtimeDown) error(503, ErrorCode.UNAVAILABLE) else upgrade(user)
            path == "/api/v1/auth/logout" -> {
                users.values.remove(user)
                MockResponse().setResponseCode(204).setHeadersDelay(logoutDelayMs, TimeUnit.MILLISECONDS)
            }
            path == "/api/v1/me" && method == "GET" ->
                ok(user.toUser(), User.serializer()).setHeadersDelay(meDelayMs, TimeUnit.MILLISECONDS)
            path == "/api/v1/me" && method == "PATCH" -> updateMe(user, body(request))
            path == "/api/v1/rooms" && method == "POST" -> createRoom(user, body(request))
            path == "/api/v1/rooms/current" -> (
                currentOf(user)?.let { ok(it.toRoom(), Room.serializer()) }
                    ?: error(404, ErrorCode.NOT_FOUND)
                ).setHeadersDelay(currentRoomDelayMs, TimeUnit.MILLISECONDS)
            path.startsWith("/api/v1/rooms/") -> roomRoute(user, method, path.removePrefix("/api/v1/rooms/"), request)
            else -> error(404, ErrorCode.NOT_FOUND)
        }
    }

    private fun roomRoute(user: FakeUser, method: String, rest: String, request: RecordedRequest): MockResponse {
        val parts = rest.split("/")
        val room = rooms[parts[0]]
        if (parts.size == 2 && parts[1] == "join" && method == "POST") return join(user, room, body(request))
        // Non-members get exactly what a missing room gets: no existence oracle.
        if (room == null || user.id !in room.members()) return error(404, ErrorCode.NOT_FOUND)
        return when (parts.drop(1).joinToString("/")) {
            "" -> ok(room.toRoom(), Room.serializer())
            "leave" -> leave(user, room)
            "bots" -> ownerOpen(user, room) { addBot(it) }
            "start" -> ownerOpen(user, room) { start(it, body(request)) }
            "game" -> if (room.status == RoomStatus.PLAYING) {
                MockResponse().setHeader("Content-Type", "application/json").setBody(room.gameJson(user.id).toString())
            } else {
                error(404, ErrorCode.NOT_FOUND)
            }
            "game/actions" -> act(user, room, request)
            else -> if (parts.size == 3 && parts[1] == "seats" && method == "DELETE") {
                ownerOpen(user, room) { removeBot(it, parts[2].toInt()) }
            } else {
                error(404, ErrorCode.NOT_FOUND)
            }
        }
    }

    private fun act(user: FakeUser, room: FakeRoom, request: RecordedRequest): MockResponse {
        val game = room.game ?: return error(404, ErrorCode.NOT_FOUND)
        val body =
            runCatching { Wire.requestJson.decodeFromString(ActionRequest.serializer(), request.body.readUtf8()) }
                .getOrNull() ?: return error(400, ErrorCode.INVALID_ARGUMENT)
        if (body.expectedVersion != game.version) return error(409, ErrorCode.VERSION_CONFLICT)
        val seat = room.seats.indexOfFirst { it.userId == user.id }
        when (val code = game.apply(seat, body.action)) {
            null -> Unit
            ErrorCode.NOT_YOUR_TURN -> return error(403, code)
            else -> return error(422, code)
        }
        return MockResponse().setHeader("Content-Type", "application/json").setBody(room.gameJson(user.id).toString())
    }

    private fun devLogin(request: RecordedRequest): MockResponse {
        if (!devLogin) return error(404, ErrorCode.NOT_FOUND)
        val username = body(request)["username"]?.jsonPrimitive?.contentOrNull.orEmpty()
        if (!Regex("^[a-z0-9_]{3,20}$").matches(username)) return error(400, ErrorCode.INVALID_ARGUMENT)
        val user = login(username)
        return ok(Session(user.token, "2027-01-16T12:00:00Z", user.toUser()), Session.serializer())
            .setHeader("Cache-Control", "no-store")
    }

    private fun login(username: String): FakeUser = users.values.firstOrNull { it.nickname == username }
        ?: FakeUser(nextUserId++, username, "tok-$username-0123456789abcdef0123456789abc").also {
            users[it.token] =
                it
        }

    private fun updateMe(user: FakeUser, body: JsonObject): MockResponse {
        val nickname = body["nickname"]?.jsonPrimitive?.contentOrNull ?: return error(400, ErrorCode.INVALID_ARGUMENT)
        user.nickname = nickname.trim()
        rooms.values.filter { user.id in it.members() }.forEach { room ->
            room.seats.replaceAll { if (it.userId == user.id) it.copy(nickname = user.nickname) else it }
            pushRoom(room)
        }
        return ok(user.toUser(), User.serializer())
    }

    private fun createRoom(user: FakeUser, body: JsonObject): MockResponse {
        if (currentOf(user) != null) return error(409, ErrorCode.ALREADY_IN_ROOM)
        val players = body["max_players"]?.jsonPrimitive?.intOrNull ?: 4
        val rounds = body["max_rounds"]?.jsonPrimitive?.intOrNull ?: 60
        if (players !in 3..4 || rounds !in 20..100) return error(400, ErrorCode.INVALID_ARGUMENT)
        val room = FakeRoom(
            number = (nextRoom++).toString(),
            ownerId = user.id,
            password = body["password"]?.jsonPrimitive?.contentOrNull,
            maxRounds = rounds,
            seats = MutableList(players) {
                if (it ==
                    0
                ) {
                    SeatState(SeatKind.HUMAN, user.id, user.nickname)
                } else {
                    SeatState()
                }
            },
        )
        rooms[room.number] = room
        pushRoom(room)
        return ok(room.toRoom(), Room.serializer()).setResponseCode(201)
    }

    private fun join(user: FakeUser, room: FakeRoom?, body: JsonObject): MockResponse {
        if (room == null) return error(404, ErrorCode.NOT_FOUND)
        if (user.id in room.members()) return ok(room.toRoom(), Room.serializer())
        if (currentOf(user) != null) return error(409, ErrorCode.ALREADY_IN_ROOM)
        if (room.status != RoomStatus.OPEN) return error(409, ErrorCode.ROOM_NOT_OPEN)
        if (room.password != null && body["password"]?.jsonPrimitive?.contentOrNull != room.password) {
            return error(403, ErrorCode.WRONG_PASSWORD)
        }
        val free = room.seats.indexOfFirst { it.kind == SeatKind.EMPTY }
        if (free < 0) return error(409, ErrorCode.ROOM_FULL)
        room.seats[free] = SeatState(SeatKind.HUMAN, user.id, user.nickname)
        pushRoom(room)
        return ok(room.toRoom(), Room.serializer())
    }

    private fun leave(user: FakeUser, room: FakeRoom): MockResponse {
        val seat = room.seats.indexOfFirst { it.userId == user.id }
        if (room.status == RoomStatus.OPEN && user.id == room.ownerId) {
            val others = room.members() - user.id
            rooms.remove(room.number)
            val data = buildJsonObject {
                put("number", room.number)
                put("reason", "owner_left")
            }
            others.forEach { sockets[it]?.send("room.closed", data) }
        } else {
            room.seats[seat] = if (room.status == RoomStatus.OPEN) SeatState() else SeatState(SeatKind.BOT, null, "Bot")
            pushRoom(room)
        }
        return MockResponse().setResponseCode(204)
    }

    private fun ownerOpen(user: FakeUser, room: FakeRoom, change: (FakeRoom) -> ErrorCode?): MockResponse {
        if (user.id != room.ownerId) return error(403, ErrorCode.FORBIDDEN)
        if (room.status != RoomStatus.OPEN) return error(409, ErrorCode.ROOM_NOT_OPEN)
        change(room)?.let { return error(409, it) }
        pushRoom(room)
        if (room.status == RoomStatus.PLAYING) pushGame(room)
        return ok(room.toRoom(), Room.serializer())
    }

    private fun addBot(room: FakeRoom): ErrorCode? {
        val free = room.seats.indexOfFirst { it.kind == SeatKind.EMPTY }
        if (free < 0) return ErrorCode.ROOM_FULL
        room.seats[free] = SeatState(SeatKind.BOT, null, "Bot ${free + 1}")
        return null
    }

    private fun removeBot(room: FakeRoom, seat: Int): ErrorCode? {
        if (room.seats.getOrNull(seat)?.kind != SeatKind.BOT) return ErrorCode.ROOM_NOT_OPEN
        room.seats[seat] = SeatState()
        return null
    }

    private fun start(room: FakeRoom, body: JsonObject): ErrorCode? {
        room.turnSeconds = body["turn_seconds"]?.jsonPrimitive?.intOrNull ?: DEFAULT_TURN_SECONDS
        room.seats.replaceAll { if (it.kind == SeatKind.EMPTY) SeatState(SeatKind.BOT, null, "Bot") else it }
        room.status = RoomStatus.PLAYING
        if (scripted) {
            room.game = FakeGame(
                FakeGame.island(),
                room.seats.map { it.nickname ?: "Bot" },
                room.seats.indices.filter { room.seats[it].kind == SeatKind.HUMAN }.toSet(),
            ) {
                pushGame(room)
                if (room.game?.phase == Phase.GAME_OVER) finish(room)
            }
        }
        return null
    }

    /** The game ended: like the server, close the room at once with the result (`room.closed`, reason finished). */
    private fun finish(room: FakeRoom) {
        val winner = room.game?.winner ?: return
        rooms.remove(room.number)
        val data = buildJsonObject {
            put("number", room.number)
            put("reason", "finished")
            put(
                "result",
                buildJsonObject {
                    put("winner_seat", winner)
                    put("reason", "victory")
                },
            )
        }
        room.members().forEach { sockets[it]?.send("room.closed", data) }
    }

    // ---- realtime ----

    private fun upgrade(user: FakeUser): MockResponse = MockResponse().withWebSocketUpgrade(
        object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) = synchronized(lock) {
                val peer = Peer(webSocket)
                sockets.put(user.id, peer)?.socket?.close(GOING_AWAY, "replaced")
                peer.send("hello", Wire.json.encodeToJsonElement(WsHello.serializer(), WsHello(user.id, NOW)))
                val room = currentOf(user) ?: return@synchronized
                pushRoom(room) // `connected` changed for everyone, and this connection's room.state is next
                if (room.status == RoomStatus.PLAYING) peer.send("game.state", room.gameJson(user.id))
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) = forget(webSocket)

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) = forget(webSocket)

            private fun forget(webSocket: WebSocket) = synchronized(lock) {
                if (sockets[user.id]?.socket === webSocket) sockets.remove(user.id)
            }
        },
    )

    private fun pushRoom(room: FakeRoom) {
        val data = encode(room.toRoom(), Room.serializer())
        room.members().forEach { sockets[it]?.send("room.state", data) }
    }

    private fun pushGame(room: FakeRoom) = room.members().forEach { sockets[it]?.send("game.state", room.gameJson(it)) }

    private inner class Peer(val socket: WebSocket) {
        private var seq = 0

        fun send(type: String, data: JsonElement) {
            socket.send(
                buildJsonObject {
                    put("type", type)
                    put("seq", ++seq)
                    put("data", data)
                }.toString(),
            )
        }
    }

    // ---- model ----

    private fun currentOf(user: FakeUser): FakeRoom? = rooms.values.firstOrNull { user.id in it.members() }

    private inner class FakeRoom(
        val number: String,
        val ownerId: Long,
        val password: String?,
        val maxRounds: Int,
        val seats: MutableList<SeatState>,
        var status: RoomStatus = RoomStatus.OPEN,
        var game: FakeGame? = null,
        var turnSeconds: Int? = null,
    ) {
        fun members(): Set<Long> = seats.mapNotNull { it.userId }.toSet()

        /** [userId]'s `game.state` data: their seat's scripted view, or the fixture. */
        fun gameJson(userId: Long): JsonElement {
            val g = game ?: return gameStateJson()
            return Wire.json.encodeToJsonElement(
                WsGameState.serializer(),
                g.stateFor(
                    seats.indexOfFirst {
                        it.userId ==
                            userId
                    },
                ),
            )
        }

        fun toRoom() = Room(
            number = number,
            status = status,
            ownerId = ownerId,
            hasPassword = password != null,
            maxPlayers = seats.size,
            maxRounds = maxRounds,
            turnSeconds = turnSeconds,
            seats = seats.mapIndexed { i, s ->
                Seat(
                    i,
                    s.kind,
                    s.userId,
                    s.nickname,
                    if (s.kind ==
                        SeatKind.HUMAN
                    ) {
                        sockets.containsKey(s.userId)
                    } else {
                        null
                    },
                )
            },
        )
    }

    private data class SeatState(
        val kind: SeatKind = SeatKind.EMPTY,
        val userId: Long? = null,
        val nickname: String? = null,
    )

    private class FakeUser(val id: Long, var nickname: String, val token: String) {
        fun toUser() = User(id, nickname, Gender.UNSPECIFIED, UserStats(3, 1, 2))
    }

    private fun body(request: RecordedRequest): JsonObject =
        request.body.readUtf8().takeIf { it.isNotBlank() }?.let { Wire.json.parseToJsonElement(it).jsonObject }
            ?: JsonObject(emptyMap())

    /** Delays this answer's headers by [ms] more, on top of any delay its route set (e.g. [logoutDelayMs]). */
    private fun MockResponse.lagHeaders(ms: Long) {
        if (ms > 0) setHeadersDelay(getHeadersDelay(TimeUnit.MILLISECONDS) + ms, TimeUnit.MILLISECONDS)
    }

    companion object {
        private const val GOING_AWAY = 1001
        private val WRITES = setOf("POST", "PATCH", "DELETE")
        private const val DEFAULT_TURN_SECONDS = 60
        private const val NOW = "2026-12-17T08:00:00Z"

        /**
         * The game a started room plays: the `game.state` data of the `WsMessage.game-state-main` fixture, served as
         * the fixture's own JSON (re-encoding would drop the required-but-null `pending_trade` and `timer`).
         */
        fun gameStateJson(): JsonElement =
            Wire.json.parseToJsonElement(Fixtures.read("WsMessage.game-state-main.json")).jsonObject.getValue("data")

        /** [gameStateJson], decoded. */
        fun gameState(): WsGameState = Wire.json.decodeFromJsonElement(gameStateJson())

        private fun <T> encode(value: T, serializer: KSerializer<T>): JsonElement =
            Wire.requestJson.encodeToJsonElement(serializer, value)

        private fun <T> ok(value: T, serializer: KSerializer<T>): MockResponse = MockResponse()
            .setHeader("Content-Type", "application/json")
            .setBody(Wire.requestJson.encodeToString(serializer, value))

        fun error(status: Int, code: ErrorCode): MockResponse = MockResponse()
            .setResponseCode(status)
            .setHeader("Content-Type", "application/json")
            .setBody(
                Wire.requestJson.encodeToString(
                    ErrorBody.serializer(),
                    ErrorBody(ErrorDetail(code, "fake ${code.wire}")),
                ),
            )
    }
}
