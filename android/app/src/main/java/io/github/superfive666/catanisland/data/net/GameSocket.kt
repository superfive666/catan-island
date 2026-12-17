package io.github.superfive666.catanisland.data.net

import kotlin.coroutines.resume
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.SerializationException
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener

/** Lifecycle of the realtime connection, for the UI's connection banner. */
sealed interface ConnectionState {
    /** Not started (signed out or app in background). */
    data object Idle : ConnectionState

    /** Opening the socket; [attempt] counts consecutive failures. */
    data class Connecting(val attempt: Int) : ConnectionState

    /** Open and greeted by the server (`hello` received). */
    data object Connected : ConnectionState

    /** Waiting [delayMs] before the next attempt. */
    data class Waiting(val attempt: Int, val delayMs: Long) : ConnectionState

    /** The server rejected the session; no further attempts until restarted with a new token. */
    data object Unauthorized : ConnectionState
}

/**
 * Push-only WebSocket client for `GET /api/v1/ws` (Bearer upgrade). It stays connected until [stop]: every drop is
 * followed by a reconnect with [Backoff], and the server's connect order (hello -> room.state -> game.state) makes
 * each new connection a full catch-up, since every game.state carries the complete view.
 *
 * Messages reach [messages] in order (single consumer). Frames that break the envelope contract or repeat a seen
 * `seq` are dropped; message types the client does not know arrive as [WsMessage.Unknown].
 */
class GameSocket(
    private val http: OkHttpClient,
    private val baseUrl: () -> String,
    private val scope: CoroutineScope,
    private val backoff: Backoff = Backoff(),
    private val onUnauthorized: () -> Unit = {},
) {
    private val _state = MutableStateFlow<ConnectionState>(ConnectionState.Idle)

    /** Current connection state. */
    val state: StateFlow<ConnectionState> = _state.asStateFlow()

    private val inbox = Channel<WsMessage>(Channel.UNLIMITED)

    /** Parsed server messages in arrival order. */
    val messages: Flow<WsMessage> = inbox.receiveAsFlow()

    private var loop: Job? = null
    private var wake = Channel<Unit>(Channel.CONFLATED)

    /** True while the loop runs (connected or trying to be). */
    val isRunning: Boolean get() = loop?.isActive == true

    /** Starts (or restarts with a new [token]) the connect-and-reconnect loop. */
    fun start(token: String) {
        stop()
        wake = Channel(Channel.CONFLATED)
        loop = scope.launch { run(token) }
    }

    /** Closes the connection and stops reconnecting. */
    fun stop() {
        loop?.cancel()
        loop = null
        _state.value = ConnectionState.Idle
    }

    /** Skips the current backoff wait (network back, app in the foreground again, user tapped retry). */
    fun reconnectNow() {
        wake.trySend(Unit)
    }

    private suspend fun run(token: String) {
        var attempt = 0
        while (true) {
            _state.value = ConnectionState.Connecting(attempt)
            when (val outcome = connectOnce(token)) {
                Outcome.Unauthorized -> {
                    _state.value = ConnectionState.Unauthorized
                    onUnauthorized()
                    return
                }
                is Outcome.Closed -> attempt = if (outcome.healthy) 0 else attempt + 1
            }
            val delayMs = backoff.delayFor(attempt)
            _state.value = ConnectionState.Waiting(attempt, delayMs)
            withTimeoutOrNull(delayMs) { wake.receive() }
        }
    }

    private suspend fun connectOnce(token: String): Outcome = suspendCancellableCoroutine { cont ->
        val request = try {
            Request.Builder().url(baseUrl().trimEnd('/') + WS_PATH).header("Authorization", "Bearer $token").build()
        } catch (e: IllegalArgumentException) {
            cont.resume(Outcome.Closed(healthy = false))
            return@suspendCancellableCoroutine
        }
        var lastSeq = 0L
        var gotHello = false
        val listener = object : WebSocketListener() {
            override fun onMessage(webSocket: WebSocket, text: String) {
                val message = try {
                    WsMessage.parse(text)
                } catch (e: SerializationException) {
                    return
                } catch (e: IllegalArgumentException) {
                    return
                }
                if (message.seq <= lastSeq) return
                lastSeq = message.seq
                if (message is WsMessage.Hello) {
                    gotHello = true
                    _state.value = ConnectionState.Connected
                }
                inbox.trySend(message)
            }

            override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                webSocket.close(NORMAL_CLOSURE, null)
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                if (cont.isActive) cont.resume(Outcome.Closed(healthy = gotHello))
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                val outcome = if (response?.code == HTTP_UNAUTHORIZED) {
                    Outcome.Unauthorized
                } else {
                    Outcome.Closed(healthy = gotHello)
                }
                response?.close()
                if (cont.isActive) cont.resume(outcome)
            }
        }
        val socket = http.newWebSocket(request, listener)
        cont.invokeOnCancellation {
            socket.close(NORMAL_CLOSURE, null)
            socket.cancel()
        }
    }

    private sealed interface Outcome {
        data object Unauthorized : Outcome

        /** [healthy]: the server greeted us, so the next failure starts a fresh backoff sequence. */
        data class Closed(val healthy: Boolean) : Outcome
    }

    private companion object {
        const val WS_PATH = "/api/v1/ws"
        const val NORMAL_CLOSURE = 1000
        const val HTTP_UNAUTHORIZED = 401
    }
}
