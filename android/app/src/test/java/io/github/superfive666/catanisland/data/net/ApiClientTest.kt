package io.github.superfive666.catanisland.data.net

import io.github.superfive666.catanisland.testing.Fixtures
import java.io.File
import kotlin.random.Random
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import okhttp3.OkHttpClient
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

class ApiClientTest {
    private val server = MockWebServer()
    private val logs = mutableListOf<String>()
    private var unauthorizedCalls = 0
    private var token: String? = "s3cr3t-token"
    private val sleeps = mutableListOf<Long>()
    private lateinit var api: ApiClient

    @Before
    fun setUp() {
        server.start()
        val http = OkHttpClient.Builder().addInterceptor(SafeLoggingInterceptor { logs += it }).build()
        val retry = RetryPolicy(backoff = Backoff(baseMs = 1_000, maxMs = 4_000, random = Random(7))) { sleeps += it }
        api = ApiClient(http, { server.url("/").toString() }, { token }, { unauthorizedCalls++ }, retry)
    }

    @After
    fun tearDown() = server.shutdown()

    // ---- every route: method, path, auth and body ----

    @Test
    fun authRoutes() = runTest {
        server.enqueue(json(200, Fixtures.read("AuthConfig.json")))
        assertTrue(api.authConfig().googleClientId.isNotEmpty())
        server.enqueue(json(200, Fixtures.read("Session.json")))
        assertEquals("Ada", api.loginDev("ada_dev").user.nickname)
        server.enqueue(json(200, Fixtures.read("Session.json")))
        api.loginGoogle("header.payload.sig")
        server.enqueue(MockResponse().setResponseCode(204))
        api.logout()

        expect("GET", "/api/v1/auth/config", authed = false)
        expect("POST", "/api/v1/auth/dev", authed = false, body = """{"username":"ada_dev"}""")
        expect("POST", "/api/v1/auth/google", authed = false, body = """{"id_token":"header.payload.sig"}""")
        expect("POST", "/api/v1/auth/logout", authed = true)
    }

    @Test
    fun profileIslandAndAppRoutes() = runTest {
        server.enqueue(json(200, Fixtures.read("User.json")))
        assertEquals(3, api.me().stats.gamesPlayed)
        server.enqueue(json(200, Fixtures.read("User.json")))
        api.updateMe(ProfileUpdate(nickname = "小明 2"))
        server.enqueue(json(200, File(Fixtures.dir, "island.json").readText()))
        assertEquals(VERTEX_COUNT, api.island().vertices.size)
        server.enqueue(json(200, Fixtures.read("AppRelease.json")))
        assertEquals(1, api.latestApp().versionCode)

        expect("GET", "/api/v1/me", authed = true)
        expect("PATCH", "/api/v1/me", authed = true, body = """{"nickname":"小明 2"}""")
        expect("GET", "/api/v1/island", authed = false)
        expect("GET", "/api/v1/app/latest", authed = false)
    }

    @Test
    fun roomRoutes() = runTest {
        val room = Fixtures.read("Room.open.json")
        server.enqueue(json(201, room))
        assertEquals(
            "482913",
            api.createRoom(CreateRoomRequest(password = "042917", maxPlayers = 3, maxRounds = 40)).number,
        )
        server.enqueue(json(200, room))
        api.createRoom(CreateRoomRequest())
        server.enqueue(json(200, room))
        assertEquals(RoomStatus.OPEN, api.currentRoom()?.status)
        server.enqueue(json(200, room))
        api.room("482913")
        server.enqueue(json(200, room))
        api.joinRoom("482913", "042917")
        server.enqueue(json(200, room))
        api.joinRoom("482913", null)
        server.enqueue(MockResponse().setResponseCode(204))
        api.leaveRoom("482913")
        server.enqueue(json(200, room))
        api.addBot("482913")
        server.enqueue(json(200, room))
        api.removeBot("482913", 1)
        server.enqueue(json(200, room))
        api.startGame("482913")
        server.enqueue(json(200, Fixtures.read("Room.playing.json")))
        assertEquals(90, api.startGame("482913", turnSeconds = 90).turnSeconds)

        expect("POST", "/api/v1/rooms", true, Fixtures.read("CreateRoomRequest.with-password.json"))
        expect("POST", "/api/v1/rooms", true, Fixtures.read("CreateRoomRequest.default.json"))
        expect("GET", "/api/v1/rooms/current", true)
        expect("GET", "/api/v1/rooms/482913", true)
        expect("POST", "/api/v1/rooms/482913/join", true, """{"password":"042917"}""")
        expect("POST", "/api/v1/rooms/482913/join", true, "{}")
        expect("POST", "/api/v1/rooms/482913/leave", true)
        expect("POST", "/api/v1/rooms/482913/bots", true)
        expect("DELETE", "/api/v1/rooms/482913/seats/1", true)
        expect("POST", "/api/v1/rooms/482913/start", true, Fixtures.read("StartGameRequest.default.json"))
        expect("POST", "/api/v1/rooms/482913/start", true, Fixtures.read("StartGameRequest.custom.json"))
    }

    @Test
    fun gameRoutes() = runTest {
        val state = Json.parseToJsonElement(Fixtures.read("WsMessage.game-state-trade.json"))
            .jsonObject.getValue("data").toString()
        server.enqueue(json(200, state))
        assertEquals(57, api.game("482913").view.version)
        server.enqueue(json(200, state))
        val counter = RespondTrade.counter(ResourceCounts(wool = 3), ResourceCounts(ore = 1))
        assertEquals(1, api.act("482913", ActionRequest(17, counter)).view.pendingTrade?.fromSeat)

        expect("GET", "/api/v1/rooms/482913/game", true)
        expect("POST", "/api/v1/rooms/482913/game/actions", true, Fixtures.read("ActionRequest.respond-counter.json"))
    }

    // ---- errors ----

    @Test
    fun errorEnvelopes_becomeTypedExceptions_withContractHttpSemantics() = runTest {
        val cases = listOf(
            Triple(404, "Error.not-found.json", ErrorCode.NOT_FOUND),
            Triple(409, "Error.version-conflict.json", ErrorCode.VERSION_CONFLICT),
            Triple(403, "Error.not-your-turn.json", ErrorCode.NOT_YOUR_TURN),
            Triple(422, "Error.insufficient-resources.json", ErrorCode.INSUFFICIENT_RESOURCES),
            Triple(400, "Error.invalid-argument.json", ErrorCode.INVALID_ARGUMENT),
        )
        for ((status, file, code) in cases) {
            server.enqueue(json(status, Fixtures.read(file)))
            val e = runCatching {
                api.act("482913", ActionRequest(1, EndTurn))
            }.exceptionOrNull() as ApiException.Server
            assertEquals(file, code, e.code)
            assertEquals(status, e.status)
            assertEquals(status == 404, e.isNotFound)
            assertEquals(status == 409, e.isConflict)
            assertEquals(status == 403, e.isForbidden)
            assertEquals(status == 422, e.isRuleViolation)
            assertFalse(e.isTransient)
        }
    }

    @Test
    fun ownerAndPasswordErrors() = runTest {
        server.enqueue(json(403, """{"error":{"code":"wrong_password","message":"wrong password"}}"""))
        val wrong = runCatching { api.joinRoom("482913", "123456") }.exceptionOrNull() as ApiException.Server
        assertEquals(ErrorCode.WRONG_PASSWORD, wrong.code)
        server.enqueue(json(403, """{"error":{"code":"forbidden","message":"owner only"}}"""))
        val forbidden = runCatching { api.addBot("482913") }.exceptionOrNull() as ApiException.Server
        assertEquals(ErrorCode.FORBIDDEN, forbidden.code)
        server.enqueue(json(409, """{"error":{"code":"already_in_room","message":"in another room"}}"""))
        val busy = runCatching { api.createRoom(CreateRoomRequest()) }.exceptionOrNull() as ApiException.Server
        assertEquals(ErrorCode.ALREADY_IN_ROOM, busy.code)
    }

    @Test
    fun engineOnlyCode_fallsBackToTheStatus() = runTest {
        server.enqueue(json(500, Fixtures.read("invalid/Error.engine-only-code.json")))
        val error = runCatching { api.me() }.exceptionOrNull() as ApiException.Server
        assertEquals(ErrorCode.INTERNAL, error.code)
        assertTrue(error.isTransient)
    }

    @Test
    fun nonContractErrorBody_fallsBackToStatus() = runTest {
        server.enqueue(MockResponse().setResponseCode(502).setBody("<html>bad gateway</html>"))
        val error = runCatching { api.island() }.exceptionOrNull() as ApiException.Server
        assertEquals(ErrorCode.INTERNAL, error.code)
        assertTrue(error.isTransient)
    }

    @Test
    fun unauthorized_firesHookOnlyForAuthedCalls() = runTest {
        server.enqueue(json(401, """{"error":{"code":"unauthenticated","message":"expired"}}"""))
        runCatching { api.me() }
        assertEquals(1, unauthorizedCalls)
        server.enqueue(json(401, """{"error":{"code":"unauthenticated","message":"bad id token"}}"""))
        runCatching { api.loginGoogle("header.payload.sig") }
        assertEquals(1, unauthorizedCalls)
    }

    @Test
    fun noSession_failsWithoutARequest() = runTest {
        token = null
        val error = runCatching { api.me() }.exceptionOrNull() as ApiException.Server
        assertEquals(ErrorCode.UNAUTHENTICATED, error.code)
        assertEquals(0, server.requestCount)
    }

    @Test
    fun currentRoom_notFoundMeansNoRoom() = runTest {
        server.enqueue(json(404, Fixtures.read("Error.not-found.json")))
        assertNull(api.currentRoom())
    }

    @Test
    fun viewWithoutReconnectFields_isProtocolError() = runTest {
        val view = Fixtures.read("invalid/GameView.missing-timer.json")
        server.enqueue(json(200, """{"version":5,"server_time":"2026-12-17T08:00:00Z","view":$view,"events":[]}"""))
        assertTrue(runCatching { api.game("482913") }.exceptionOrNull() is ApiException.Protocol)
    }

    @Test
    fun networkFailure_isTransientNetworkError() = runTest {
        server.shutdown()
        val error = runCatching { api.authConfig() }.exceptionOrNull()
        assertTrue(error is ApiException.Network)
        assertTrue((error as ApiException).isTransient)
    }

    @Test
    fun invalidInput_neverReachesTheServer() = runTest {
        val rejected = listOf<suspend () -> Unit>(
            { api.room("012345") },
            { api.joinRoom("123456", "１２３４５６") },
            { api.joinRoom("123456", "") },
            { api.createRoom(CreateRoomRequest(maxPlayers = 2)) },
            { api.createRoom(CreateRoomRequest(maxRounds = 200)) },
            { api.removeBot("123456", 4) },
            { api.updateMe(ProfileUpdate()) },
            { api.updateMe(ProfileUpdate(nickname = "<b>x</b>")) },
            { api.act("123456", ActionRequest(1, PlaceSettlement(54))) },
            { api.act("123456", ActionRequest(1, MoveRobber(9, -2))) },
            { api.act("123456", ActionRequest(1, ProposeTrade(ResourceCounts(wool = 20), ResourceCounts(ore = 1)))) },
            { api.act("123456", ActionRequest(1, RespondTrade(TradeAnswer.ACCEPT, give = ResourceCounts(wool = 1)))) },
            { api.act("123456", ActionRequest(1, RespondTrade(TradeAnswer.COUNTER))) },
            { api.act("123456", ActionRequest(-1, EndTurn)) },
        )
        rejected.forEachIndexed { i, call ->
            assertTrue("case $i", runCatching { call() }.exceptionOrNull() is IllegalArgumentException)
        }
        assertEquals(0, server.requestCount)
    }

    @Test
    fun logs_neverContainSecrets() = runTest {
        server.enqueue(json(200, Fixtures.read("Session.json")))
        val session = api.loginDev("alice")
        server.enqueue(json(201, Fixtures.read("Room.open.json")))
        api.createRoom(CreateRoomRequest(password = "654321"))
        val all = logs.joinToString("\n")
        assertEquals(2, logs.size)
        for (secret in listOf(session.token, "s3cr3t-token", "654321", "Bearer", "alice")) {
            assertFalse("log leaked $secret: $all", all.contains(secret))
        }
        assertFalse(session.toString().contains(session.token))
        assertFalse(CreateRoomRequest(password = "654321").toString().contains("654321"))
    }

    // ---- retries ----

    @Test
    fun rateLimited_isRetriedWithBackoffThenSucceeds() = runTest {
        server.enqueue(json(429, Fixtures.read("Error.rate-limited.json")))
        server.enqueue(json(429, Fixtures.read("Error.rate-limited.json")))
        server.enqueue(json(201, Fixtures.read("Room.open.json")))
        assertEquals("482913", api.createRoom(CreateRoomRequest()).number)
        assertEquals(3, server.requestCount)
        assertEquals(2, sleeps.size)
        assertTrue("first delay ${sleeps[0]}", sleeps[0] in 500L..1_000L)
        assertTrue("second delay ${sleeps[1]}", sleeps[1] in 1_000L..2_000L)
    }

    @Test
    fun rateLimited_reachesTheCallerAfterMaxRetries() = runTest {
        repeat(4) { server.enqueue(json(429, Fixtures.read("Error.rate-limited.json"))) }
        val error = runCatching { api.joinRoom("482913", null) }.exceptionOrNull() as ApiException.Server
        assertEquals(ErrorCode.RATE_LIMITED, error.code)
        assertEquals(4, server.requestCount)
        assertEquals(3, sleeps.size)
    }

    @Test
    fun retryAfterHeader_isHonouredAndCapped() = runTest {
        server.enqueue(json(429, Fixtures.read("Error.rate-limited.json")).setHeader("Retry-After", "3"))
        server.enqueue(json(429, Fixtures.read("Error.rate-limited.json")).setHeader("Retry-After", "3600"))
        server.enqueue(json(200, Fixtures.read("Room.open.json")))
        api.startGame("482913")
        assertEquals(listOf(3_000L, 10_000L), sleeps)
    }

    @Test
    fun unavailable_isRetriedOnlyOnRoomCreation() = runTest {
        val unavailable = """{"error":{"code":"unavailable","message":"no free room number"}}"""
        server.enqueue(json(503, unavailable))
        server.enqueue(json(201, Fixtures.read("Room.open.json")))
        api.createRoom(CreateRoomRequest())
        assertEquals(2, server.requestCount)
        server.enqueue(json(503, unavailable))
        val error = runCatching { api.joinRoom("482913", null) }.exceptionOrNull() as ApiException.Server
        assertEquals(ErrorCode.UNAVAILABLE, error.code)
        assertEquals(3, server.requestCount)
        assertEquals(1, sleeps.size)
    }

    @Test
    fun ruleViolations_areNeverRetried() = runTest {
        server.enqueue(json(422, Fixtures.read("Error.insufficient-resources.json")))
        runCatching { api.act("482913", ActionRequest(3, BuyDevCard)) }
        assertEquals(1, server.requestCount)
        assertTrue(sleeps.isEmpty())
    }

    private fun expect(method: String, path: String, authed: Boolean, body: String? = null) {
        val request = server.takeRequest()
        assertEquals(path, request.path)
        assertEquals("$method $path", method, request.method)
        assertEquals(path, if (authed) "Bearer s3cr3t-token" else null, request.getHeader("Authorization"))
        if (body != null) {
            assertEquals(path, Json.parseToJsonElement(body), Json.parseToJsonElement(request.body.readUtf8()))
        }
    }

    private fun json(code: Int, body: String) =
        MockResponse().setResponseCode(code).setHeader("Content-Type", "application/json").setBody(body)
}
