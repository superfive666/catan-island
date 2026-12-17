package io.github.superfive666.catanisland.data.net

import io.github.superfive666.catanisland.testing.Fixtures
import kotlin.random.Random
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.take
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import okhttp3.OkHttpClient
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

class GameSocketTest {
    private val server = MockWebServer()
    private val serverSockets = mutableListOf<WebSocket>()
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private var unauthorized = 0
    private lateinit var socket: GameSocket

    @Before
    fun setUp() {
        server.start()
        socket = GameSocket(
            http = OkHttpClient(),
            baseUrl = { server.url("/").toString() },
            scope = scope,
            backoff = Backoff(baseMs = 10, maxMs = 40, random = Random(1)),
            onUnauthorized = { unauthorized++ },
        )
    }

    @After
    fun tearDown() {
        socket.stop()
        scope.cancel()
        synchronized(serverSockets) { serverSockets.forEach { it.close(GOING_AWAY, null) } }
        server.shutdown()
    }

    @Test
    fun connectOrder_isDeliveredInOrder_withBearerUpgrade() = runBlocking {
        server.enqueue(upgrade(hello(1), roomState(2), gameState(3)))
        socket.start("tok")
        val messages = withTimeout(TIMEOUT) { socket.messages.take(3).toList() }
        assertTrue(messages[0] is WsMessage.Hello)
        assertEquals("482913", (messages[1] as WsMessage.RoomState).room.number)
        val game = (messages[2] as WsMessage.GameState).state
        assertEquals(game.version, game.view.version)
        assertEquals(ConnectionState.Connected, socket.state.value)
        val request = server.takeRequest()
        assertEquals("/api/v1/ws", request.path)
        assertEquals("Bearer tok", request.getHeader("Authorization"))
        assertEquals("websocket", request.getHeader("Upgrade"))
    }

    @Test
    fun repeatedSeq_isDropped_andUnknownTypesPassThroughAsUnknown() = runBlocking {
        server.enqueue(upgrade(hello(1), roomState(2), roomState(2), """{"type":"x.new","seq":3,"data":{}}"""))
        socket.start("tok")
        val messages = withTimeout(TIMEOUT) { socket.messages.take(3).toList() }
        assertEquals(listOf(1L, 2L, 3L), messages.map { it.seq })
        assertTrue(messages[2] is WsMessage.Unknown)
    }

    @Test
    fun malformedFrames_areIgnored() = runBlocking {
        server.enqueue(
            upgrade(
                "not json",
                Fixtures.read("invalid/WsMessage.bad-seq.json"),
                """{"type":"game.state","seq":1,"data":{"version":1}}""",
                hello(2),
            ),
        )
        socket.start("tok")
        val first = withTimeout(TIMEOUT) { socket.messages.first() }
        assertTrue(first is WsMessage.Hello)
        assertEquals(2L, first.seq)
    }

    @Test
    fun serverClose_isFollowedByReconnect_whoseSnapshotRestartsTheSequence() = runBlocking {
        server.enqueue(upgrade(hello(1), roomState(2), close = true))
        server.enqueue(upgrade(hello(1), roomState(2), gameState(3)))
        socket.start("tok")
        val messages = withTimeout(TIMEOUT) { socket.messages.take(5).toList() }
        assertEquals(listOf(1L, 2L, 1L, 2L, 3L), messages.map { it.seq })
        assertTrue(messages[4] is WsMessage.GameState)
        assertEquals(2, server.requestCount)
    }

    @Test
    fun handshakeRejected_stopsWithUnauthorized() = runBlocking {
        server.enqueue(MockResponse().setResponseCode(401))
        socket.start("expired")
        withTimeout(TIMEOUT) { socket.state.first { it == ConnectionState.Unauthorized } }
        assertEquals(1, unauthorized)
        assertEquals(1, server.requestCount)
    }

    @Test
    fun failedHandshake_isRetriedWithBackoff() = runBlocking {
        server.enqueue(MockResponse().setResponseCode(503))
        server.enqueue(upgrade(hello(1)))
        socket.start("tok")
        withTimeout(TIMEOUT) { socket.messages.first() }
        assertEquals(2, server.requestCount)
    }

    @Test
    fun stop_returnsToIdle() = runBlocking {
        server.enqueue(upgrade(hello(1)))
        socket.start("tok")
        withTimeout(TIMEOUT) { socket.state.first { it == ConnectionState.Connected } }
        socket.stop()
        assertEquals(ConnectionState.Idle, socket.state.value)
    }

    private fun upgrade(vararg frames: String, close: Boolean = false) = MockResponse().withWebSocketUpgrade(
        object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                synchronized(serverSockets) { serverSockets += webSocket }
                frames.forEach { webSocket.send(it) }
                if (close) webSocket.close(GOING_AWAY, "restart")
            }
        },
    )

    private companion object {
        const val TIMEOUT = 5_000L
        const val GOING_AWAY = 1001

        fun hello(seq: Int) = Fixtures.read("WsMessage.hello.json").replace("\"seq\": 1", "\"seq\": $seq")

        fun roomState(seq: Int) = """{"type":"room.state","seq":$seq,"data":${Fixtures.read("Room.open.json")}}"""

        fun gameState(seq: Int) = Fixtures.read("WsMessage.game-state-main.json")
            .replaceFirst(Regex("\"seq\":\\s*\\d+"), "\"seq\": $seq")
    }
}
