package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.data.net.ConnectionState
import io.github.superfive666.catanisland.data.net.CreateRoomRequest
import io.github.superfive666.catanisland.data.net.Hand
import io.github.superfive666.catanisland.data.net.Phase
import io.github.superfive666.catanisland.data.net.PlaceSettlement
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.testing.FakeServer
import io.github.superfive666.catanisland.testing.MainDispatcherRule
import io.github.superfive666.catanisland.testing.TestClient
import io.github.superfive666.catanisland.testing.await
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test

/**
 * The game ViewModel over the real client stack against the scripted fake server: a 4-seat room (you in seat 0, three
 * bots), the whole snake draft, a roll with production, end of turn, a seven with discards and the robber, the
 * 10-second stall rule and a reconnect that heals the table.
 */
class GameViewModelTest {
    @get:Rule
    val main = MainDispatcherRule()

    private val server = FakeServer(scripted = true)
    private lateinit var client: TestClient
    private lateinit var number: String

    @Before
    fun setUp() = runBlocking {
        server.start()
        client = TestClient(server.url).also { it.signIn("ada") }
        number = client.repo.createRoom(CreateRoomRequest(maxPlayers = 4)).number
        client.repo.startGame()
        await(client.repo.roomGame) { it.game != null }
        Unit
    }

    @After
    fun tearDown() {
        client.close()
        server.shutdown()
    }

    @Test
    fun snakeDraft_thenRollProduceEndTurn() = runBlocking {
        val vm = GameViewModel(client.repo, number)
        playSetup(vm)

        // Turn 1: a non-seven produces for the corners on its tiles; the flash shows the dice.
        server.withGame(number) { it.nextDice.add(listOf(4, 4)) }
        vm.roll()
        val rolled = vm.idle { it.table?.mode == Mode.MAIN }
        assertEquals(listOf(4, 4), rolled.view!!.lastDice)
        assertEquals(listOf(4, 4), rolled.flash!!.dice)
        assertEquals(1, rolled.view.round)

        vm.endTurn()
        // The three bots take their turns; the table comes back to us for round 2.
        val next = vm.idle { it.table?.mode == Mode.ROLL && it.view?.round == 2 }
        assertEquals(0, next.view!!.currentSeat)
        assertNull(vm.command.value.error)
    }

    /** The server pushes the new state before it answers: a pick made from that push outlives the late answer. */
    @Test
    fun aPickMadeFromThePush_survivesTheCommandsLateAnswer() = runBlocking {
        val vm = GameViewModel(client.repo, number)
        val settle = vm.idle { it.table?.mode == Mode.SETUP_SETTLEMENT && it.geometry != null }
        server.writeReplyDelayMs = 1_500
        vm.select(Target.Vertex((settle.table!!.pick as Pick.Vertices).ids.min()))
        vm.confirmPlacement()

        val road = await(vm.state) { it.table?.mode == Mode.SETUP_ROAD }
        assertTrue("the push came before the answer", vm.command.value.busy)
        val edge = Target.Edge((road.table!!.pick as Pick.Edges).ids.min())
        vm.select(edge)
        await(vm.command) { !it.busy }
        assertNull(vm.command.value.error)
        await(vm.state) { it.table?.selected == edge }
        Unit
    }

    @Test
    fun seven_discardHalf_thenMoveTheRobberAndSteal() = runBlocking {
        val vm = GameViewModel(client.repo, number)
        playSetup(vm)
        server.withGame(number) {
            it.setHand(0, Hand(brick = 3, lumber = 0, wool = 2, grain = 4, ore = 0)) // 9 cards: discard 4
            it.setHand(1, Hand(brick = 0, lumber = 4, wool = 4, grain = 0, ore = 2)) // a bot with 10: discards 5
            it.nextDice.add(listOf(3, 4))
        }
        vm.idle { s -> s.view?.players?.map { it.resourceCount }?.take(2) == listOf(9, 10) }
        vm.roll()

        val discarding = vm.idle { it.table?.mode == Mode.DISCARD && it.view?.discardPending == listOf(0) }
        assertEquals(4, discarding.table!!.discardCount)
        // The bot discarded at once; only our seat is still pending.
        assertEquals(listOf(0), discarding.view!!.discardPending)
        assertEquals(5, discarding.view.players[1].resourceCount)

        vm.submitDiscard() // nothing chosen: not sent
        repeat(5) { vm.adjustDiscard(Resource.GRAIN, 1) }
        await(vm.state) { it.discard == mapOf(Resource.GRAIN to 4) } // capped at the required 4
        vm.adjustDiscard(Resource.GRAIN, -1)
        vm.adjustDiscard(Resource.BRICK, 1)
        vm.submitDiscard()

        val robber = vm.idle { it.table?.mode == Mode.ROBBER }
        assertEquals(emptyMap<Resource, Int>(), robber.discard)
        assertEquals(5, robber.view!!.players[0].resourceCount)
        val victims = (robber.table!!.pick as Pick.RobberHexes).victims
        val (hex, seats) = victims.entries.first { it.value.isNotEmpty() }
        vm.select(Target.Hex(robber.view.board.robberHex)) // not a legal tile: ignored
        assertNull(vm.state.value.table!!.selected)
        vm.select(Target.Hex(hex))
        await(vm.state) { it.table?.victims == seats }
        val victimCards = robber.view.players[seats.first()].resourceCount
        vm.moveRobber(seats.first())

        val after = vm.idle { it.table?.mode == Mode.MAIN }
        assertEquals(hex, after.view!!.board.robberHex)
        assertEquals(6, after.view.players[0].resourceCount)
        assertEquals(victimCards - 1, after.view.players[seats.first()].resourceCount)
        val stolen = after.flash!!.lines.single() as FlashLine.Stolen
        assertEquals(0, stolen.thief)
        assertTrue(stolen.resource != null) // the thief sees which card
    }

    @Test
    fun noGameState_for10s_offersRetry_andAReconnectClearsIt() = runBlocking {
        val vm = GameViewModel(client.repo, number, stallAfterMs = 300)
        vm.idle { it.table?.mode == Mode.SETUP_SETTLEMENT }
        assertEquals(false, vm.state.value.stalled)

        server.realtimeDown = true
        server.dropSockets()
        vm.idle { it.stalled }

        server.realtimeDown = false
        vm.retry()
        await(vm.state) { !it.stalled }
        await(client.repo.connection) { it == ConnectionState.Connected }
        vm.idle { !it.stalled && it.view != null }
        Thread.sleep(500) // past another stall period: the reconnect's game.state ended the wait
        assertEquals(false, vm.state.value.stalled)
    }

    @Test
    fun reconnect_healsTheTableFromTheFreshSnapshot() = runBlocking {
        val vm = GameViewModel(client.repo, number)
        val first = vm.idle { it.table?.mode == Mode.SETUP_SETTLEMENT }
        val vertex = (first.table!!.pick as Pick.Vertices).ids.min()
        vm.select(Target.Vertex(vertex))

        // While we are offline, the server places for us (a timeout) and the bots play on.
        server.realtimeDown = true
        server.dropSockets()
        server.withGame(number) { assertNull(it.autoPlay(0, PlaceSettlement(vertex))) }
        assertEquals(first.view!!.version, vm.state.value.view!!.version) // nothing reached us yet
        server.realtimeDown = false
        client.repo.reconnectNow()

        val healed = vm.idle { it.table?.mode == Mode.SETUP_ROAD }
        assertTrue(healed.view!!.players[0].autoPlayed)
        assertTrue(healed.view.board.buildings.any { it.vertex == vertex && it.seat == 0 })
        assertNull(healed.table!!.selected) // the corner we had picked is no longer the question
    }

    @Test
    fun countdown_isAnchoredWhenThePushArrived_notWhenAScreenFirstShowsIt() = runBlocking {
        val feed = client.repo.roomGame.value.game!!
        Thread.sleep(300)
        // A screen opened later (or recreated) must not restart the clock from the old push's server_time.
        val vm = GameViewModel(client.repo, number)
        val clock = vm.idle { it.clock != null }.clock!!
        assertEquals(feed.receivedAtMs, clock.receivedAtMs)
        assertTrue(System.nanoTime() / 1_000_000 - clock.receivedAtMs >= 300)
    }

    /**
     * Waits for a state matching [predicate] with no command in flight (the dock enables controls only then). Under the
     * unconfined test Main, a push can be mid-combine on a socket thread when the test changes something locally, so
     * `state` may show that change a moment later: assertions on a local change wait for it (await) instead of reading
     * `state.value` at once.
     */
    private suspend fun GameViewModel.idle(predicate: (GameUiState) -> Boolean): GameUiState {
        await(command) { !it.busy }
        return await(state) { predicate(it) }.also { await(command) { !it.busy } }
    }

    /** The whole snake draft: our two placements (first and last), the bots' six in between. */
    private suspend fun playSetup(vm: GameViewModel) {
        repeat(2) { pass ->
            val settle = vm.idle { it.table?.mode == Mode.SETUP_SETTLEMENT && it.geometry != null }
            assertEquals(pass + 1, settle.table!!.setupRound)
            val vertex = (settle.table.pick as Pick.Vertices).ids.min()
            vm.confirmPlacement() // nothing picked yet: not sent
            vm.select(Target.Vertex(vertex))
            await(vm.state) { it.table?.selected == Target.Vertex(vertex) }
            vm.confirmPlacement()

            val road = vm.idle { it.table?.mode == Mode.SETUP_ROAD }
            assertNull(road.table!!.selected) // the question changed: the old pick is gone
            vm.select(Target.Edge((road.table.pick as Pick.Edges).ids.min()))
            vm.confirmPlacement()
        }
        val done = vm.idle { it.table?.mode == Mode.ROLL }
        assertEquals(8, done.view!!.board.buildings.size)
        assertEquals(8, done.view.board.roads.size)
        assertEquals(Phase.PRE_ROLL, done.view.phase)
    }
}
