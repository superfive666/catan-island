package io.github.superfive666.catanisland.data

import io.github.superfive666.catanisland.data.net.CloseReason
import io.github.superfive666.catanisland.data.net.ConnectionState
import io.github.superfive666.catanisland.data.net.CreateRoomRequest
import io.github.superfive666.catanisland.data.net.ProfileUpdate
import io.github.superfive666.catanisland.data.net.RoomStatus
import io.github.superfive666.catanisland.data.net.SeatKind
import io.github.superfive666.catanisland.testing.FakeServer
import io.github.superfive666.catanisland.testing.MemorySessionStore
import io.github.superfive666.catanisland.testing.TestClient
import io.github.superfive666.catanisland.testing.await
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.async
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

/** The repository against the local fake server: session, rooms and realtime refresh end to end. */
class RepositoryTest {
    private val server = FakeServer()
    private val clients = mutableListOf<TestClient>()

    @Before
    fun setUp() = server.start()

    @After
    fun tearDown() {
        clients.forEach { it.close() }
        server.shutdown()
    }

    private fun client(sessions: MemorySessionStore = MemorySessionStore()) = TestClient(server.url, sessions).also {
        clients +=
            it
    }

    @Test
    fun devLogin_savesTheSession_andConnectsRealtime() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        assertEquals("ada", (c.repo.auth.value as AuthState.SignedIn).user.nickname)
        assertNotNull(c.sessions.load())
        await(c.repo.connection) { it == ConnectionState.Connected }
        assertTrue(server.connected("ada"))
    }

    @Test
    fun restore_withASavedSession_signsIn_andAnExpiredOneSignsOut() = runBlocking<Unit> {
        val first = client()
        first.signIn("ada")
        val token = first.sessions.load()
        val restored = client(MemorySessionStore(token))
        restored.repo.restore()
        assertTrue(restored.repo.auth.value is AuthState.SignedIn)

        val expired = client(MemorySessionStore("tok-nobody-0000000000000000000000000000000"))
        expired.repo.restore()
        assertEquals(AuthState.SignedOut(expired = true), expired.repo.auth.value)
        assertNull(expired.sessions.load())
    }

    @Test
    fun restore_whenUnreachable_keepsTheSession_andRecovers() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        val dead = FakeServer().also {
            it.start()
            it.shutdown()
        }
        val offline = TestClient(dead.url, MemorySessionStore(c.sessions.load()))
        clients += offline
        offline.repo.restore()
        assertTrue(offline.repo.auth.value is AuthState.Unreachable)
        assertNotNull(offline.sessions.load())
    }

    @Test
    fun aRoomFoundAtSignIn_isLoaded() = runBlocking<Unit> {
        val owner = client()
        owner.signIn("ada")
        owner.repo.createRoom(CreateRoomRequest())
        val other = client(MemorySessionStore(owner.sessions.load()))
        other.repo.restore()
        assertEquals(
            owner.repo.roomGame.value.room?.number,
            await(other.repo.roomGame) {
                it.room != null
            }.room?.number,
        )
    }

    @Test
    fun lobby_isRefreshedByRoomStatePushes() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        await(c.repo.connection) { it == ConnectionState.Connected }
        val room = c.repo.createRoom(CreateRoomRequest(maxPlayers = 3))
        assertEquals(3, room.seats.size)

        server.joinAs("bob", room.number)
        val joined = await(c.repo.roomGame) { rg -> rg.room?.seats?.any { it.nickname == "bob" } == true }
        assertEquals(SeatKind.HUMAN, joined.room!!.seats[1].kind)

        c.repo.addBot()
        assertEquals(SeatKind.BOT, c.repo.roomGame.value.room!!.seats[2].kind)
        c.repo.removeBot(2)
        assertEquals(SeatKind.EMPTY, c.repo.roomGame.value.room!!.seats[2].kind)
    }

    @Test
    fun start_movesTheRoomToPlaying_withTheFullGameView() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        c.repo.createRoom(CreateRoomRequest())
        c.repo.startGame(turnSeconds = 90)
        val playing = await(c.repo.roomGame) { it.game != null }
        assertEquals(RoomStatus.PLAYING, playing.room?.status)
        assertEquals(90, playing.room?.turnSeconds)
        assertEquals(FakeServer.gameState().version, playing.game?.version)
        assertTrue(playing.room!!.seats.none { it.kind == SeatKind.EMPTY })
    }

    @Test
    fun roomClosed_clearsTheRoom_withANotice() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        await(c.repo.connection) { it == ConnectionState.Connected }
        val number = c.repo.createRoom(CreateRoomRequest()).number
        val notice = async(start = CoroutineStart.UNDISPATCHED) { withTimeout(5_000) { c.repo.notices.first() } }
        server.closeRoom(number, "idle")
        assertEquals(Notice.RoomClosed(number, CloseReason.IDLE, null), notice.await())
        assertNull(c.repo.roomGame.value.room)
    }

    @Test
    fun reconnect_catchesUp_andNoticesARoomThatEndedMeanwhile() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        await(c.repo.connection) { it == ConnectionState.Connected }
        val number = c.repo.createRoom(CreateRoomRequest()).number
        val notice = async(start = CoroutineStart.UNDISPATCHED) { withTimeout(5_000) { c.repo.notices.first() } }
        server.closeRoom(number, "idle", notify = false)
        server.dropSockets()
        assertEquals(Notice.RoomEndedAway, notice.await())
        assertNull(c.repo.roomGame.value.room)
        await(c.repo.connection) { it == ConnectionState.Connected }
    }

    @Test
    fun profileUpdate_andLogout() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        c.repo.updateProfile(ProfileUpdate(nickname = "Ada L"))
        assertEquals("Ada L", (c.repo.auth.value as AuthState.SignedIn).user.nickname)
        c.repo.logout()
        assertEquals(AuthState.SignedOut(), c.repo.auth.value)
        assertNull(c.sessions.load())
        assertEquals(ConnectionState.Idle, c.repo.connection.value)
    }

    @Test
    fun leave_clearsTheRoom() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        c.repo.createRoom(CreateRoomRequest())
        c.repo.leaveRoom()
        assertEquals(RoomGame(), c.repo.roomGame.value)
        assertNull(c.api.currentRoom())
    }

    @Test
    fun logout_racingAnAuthenticatedCall_isNotReportedAsExpiry() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        val seen = mutableListOf<AuthState>()
        val watch = c.scope.launch { c.repo.auth.collect { synchronized(seen) { seen += it } } }
        server.logoutDelayMs = 300
        val logout = c.scope.launch { c.repo.logout() }
        delay(100) // the server has revoked the session; its answer is still on the way
        bestEffort { c.repo.refreshMe() } // 401 while signing out
        logout.join()
        delay(100)
        watch.cancel()
        assertEquals(AuthState.SignedOut(expired = false), c.repo.auth.value)
        synchronized(seen) { assertTrue("$seen", AuthState.SignedOut(expired = true) !in seen) }
    }

    @Test
    fun aProfileReadAnsweredBeforeASave_neverRevertsTheSavedNickname() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        server.meDelayMs = 400
        // The server answers this read with the old nickname now; the answer lands after the save below.
        val reads = server.calls.count { it == "GET /api/v1/me" }
        val refresh = c.scope.launch { c.repo.refreshMe() }
        waitUntil { server.calls.count { it == "GET /api/v1/me" } > reads }
        server.meDelayMs = 0
        c.repo.updateProfile(ProfileUpdate(nickname = "Ada L-2"))
        refresh.join()
        assertEquals("Ada L-2", (c.repo.auth.value as AuthState.SignedIn).user.nickname)
    }

    @Test
    fun aRoomReadAnsweredBeforeACreate_neverClosesTheNewRoom() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        await(c.repo.connection) { it == ConnectionState.Connected }
        delay(300) // sign-in's own room reads (at sign-in and after hello) are done
        server.currentRoomDelayMs = 400
        val reads = server.calls.count { it.endsWith("/rooms/current") }
        val sync = c.scope.launch { c.repo.syncRoom() } // answered "no room", delivered late
        waitUntil { server.calls.count { it.endsWith("/rooms/current") } > reads }
        server.currentRoomDelayMs = 0
        val room = c.repo.createRoom(CreateRoomRequest())
        sync.join()
        assertEquals(room.number, c.repo.roomGame.value.room?.number)
    }

    /** The server pushes before it answers: a room.closed can land between an owner action's push and its answer. */
    @Test
    fun anOwnerActionsLateAnswer_neverRevivesARoomThatClosedMeanwhile() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        await(c.repo.connection) { it == ConnectionState.Connected }
        val number = c.repo.createRoom(CreateRoomRequest()).number
        server.writeReplyDelayMs = 500
        val add = c.scope.launch { c.repo.addBot() }
        await(c.repo.roomGame) { rg -> rg.room?.seats?.any { it.kind == SeatKind.BOT } == true } // the push
        server.closeRoom(number, "idle")
        await(c.repo.roomGame) { it.room == null }
        add.join() // the answer, still holding the open room with its bot
        assertNull(c.repo.roomGame.value.room)
    }

    private suspend fun waitUntil(condition: () -> Boolean) = withTimeout(2_000) {
        while (!condition()) delay(10)
    }
}
