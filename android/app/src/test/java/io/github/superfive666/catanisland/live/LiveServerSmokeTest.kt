package io.github.superfive666.catanisland.live

import io.github.superfive666.catanisland.data.AuthState
import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.ApiException
import io.github.superfive666.catanisland.data.net.ConnectionState
import io.github.superfive666.catanisland.data.net.CreateRoomRequest
import io.github.superfive666.catanisland.data.net.ErrorCode
import io.github.superfive666.catanisland.data.net.PlaceSettlement
import io.github.superfive666.catanisland.data.net.ProfileUpdate
import io.github.superfive666.catanisland.data.net.Room
import io.github.superfive666.catanisland.data.net.RoomStatus
import io.github.superfive666.catanisland.data.net.SeatKind
import io.github.superfive666.catanisland.data.net.User
import io.github.superfive666.catanisland.data.net.WsGameState
import io.github.superfive666.catanisland.testing.TestClient
import io.github.superfive666.catanisland.testing.await
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.Json
import okhttp3.OkHttpClient
import okhttp3.Request
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test

/**
 * The real client stack against a real server (`make dev`: dev login on). Skipped unless the `catan.liveUrl` system
 * property is set (`make -C android live-smoke`). Every REST body is also decoded with a strict codec that rejects
 * unknown keys, so a field the backend sends but the 1.0.0 models lack fails here: the client never invents fields,
 * and drift between contract and backend surfaces instead of being silently ignored.
 */
class LiveServerSmokeTest {
    private val url = System.getProperty("catan.liveUrl").orEmpty()
    private val strict = Json { ignoreUnknownKeys = false }
    private val raw = OkHttpClient()
    private val clients = mutableListOf<TestClient>()

    @After
    fun tearDown() = clients.forEach { it.close() }

    @Test
    fun twoPlayersAndBots_lobbyToFirstMove() = runBlocking<Unit> {
        assumeTrue("set -Pcatan.liveUrl to run against a live server", url.isNotEmpty())
        val suffix = System.currentTimeMillis() % 1_000_000
        val host = client().also { it.signIn("smoke_a$suffix") }
        val guest = client().also { it.signIn("smoke_b$suffix") }
        await(host.repo.connection) { it == ConnectionState.Connected }
        await(guest.repo.connection) { it == ConnectionState.Connected }
        strictGet(host, "/api/v1/me", User.serializer())

        // Profile round trip.
        host.repo.updateProfile(ProfileUpdate(nickname = "Smoke A"))
        assertEquals("Smoke A", (host.repo.auth.value as AuthState.SignedIn).user.nickname)

        // Lobby: private room, wrong then right password, live refresh over the WebSocket.
        val room = host.repo.createRoom(CreateRoomRequest(password = "042917", maxPlayers = 4, maxRounds = 20))
        assertTrue(room.hasPassword)
        val wrong = runCatching { guest.repo.joinRoom(room.number, "111111") }.exceptionOrNull() as ApiException.Server
        assertEquals(ErrorCode.WRONG_PASSWORD, wrong.code)
        assertEquals(403, wrong.status)
        guest.repo.joinRoom(room.number, "042917")
        await(host.repo.roomGame) { rg -> rg.room?.seats?.count { it.kind == SeatKind.HUMAN } == 2 }
        strictGet(host, "/api/v1/rooms/current", Room.serializer())
        strictGet(guest, "/api/v1/rooms/${room.number}", Room.serializer())

        // Owner-only routes: 403 for the guest; bots come and go for the host.
        val forbidden = runCatching { guest.repo.addBot() }.exceptionOrNull() as ApiException.Server
        assertEquals(ErrorCode.FORBIDDEN, forbidden.code)
        host.repo.addBot()
        val botSeat = host.repo.roomGame.value.room!!.seats.first { it.kind == SeatKind.BOT }.seat
        host.repo.removeBot(botSeat)
        await(guest.repo.roomGame) { rg -> rg.room?.seats?.none { it.kind == SeatKind.BOT } == true }

        // Start: empty seats become bots; both players get their own complete view.
        host.repo.startGame()
        val hostGame = await(host.repo.roomGame) { it.game != null }.game!!.state
        val guestGame = await(guest.repo.roomGame) { it.game != null }.game!!.state
        assertEquals(RoomStatus.PLAYING, host.repo.roomGame.value.room!!.status)
        assertNotEquals(hostGame.view.you, guestGame.view.you)
        val strictGame = strictGet(host, "/api/v1/rooms/${room.number}/game", WsGameState.serializer())
        assertEquals(4, strictGame.view.players.size)
        assertTrue(strictGame.events.isEmpty())

        // A real move through the action route when a human seat opens the setup draft (bots may open instead).
        for (c in listOf(host, guest)) {
            val view = c.repo.roomGame.value.game!!.state.view
            val place = view.legalActions.firstOrNull { it.type == ActionType.PLACE_SETTLEMENT } ?: continue
            c.repo.act(PlaceSettlement(place.vertices!!.first()))
            val after = c.repo.roomGame.value.game!!.state.view
            assertTrue(after.version > view.version)
            assertTrue(after.board.buildings.any { it.seat == view.you })
        }

        // Leaving a running game hands the seat to a bot; the room survives for the other human.
        guest.repo.leaveRoom()
        await(host.repo.roomGame) { rg -> rg.room?.seats?.count { it.kind == SeatKind.HUMAN } == 1 }
        host.repo.leaveRoom()
        host.repo.logout()
        guest.repo.logout()
    }

    private fun client(): TestClient = TestClient(url).also { clients += it }

    /** GETs [path] as [c] and decodes the body strictly (unknown keys fail). */
    private fun <T> strictGet(c: TestClient, path: String, serializer: KSerializer<T>): T {
        val request = Request.Builder()
            .url(url.trimEnd('/') + path)
            .header("Authorization", "Bearer ${c.sessions.load()}")
            .build()
        val body = raw.newCall(request).execute().use { response ->
            assertTrue("$path -> ${response.code}", response.isSuccessful)
            response.body!!.string()
        }
        return strict.decodeFromString(serializer, body)
    }
}
