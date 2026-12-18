package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.data.net.CreateRoomRequest
import io.github.superfive666.catanisland.data.net.EndTurn
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.Roll
import io.github.superfive666.catanisland.testing.FakeServer
import io.github.superfive666.catanisland.testing.MainDispatcherRule
import io.github.superfive666.catanisland.testing.TestClient
import io.github.superfive666.catanisland.testing.await
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test

/**
 * The production show through the real client stack against the scripted fake server (you in seat 0, three bots):
 * which rolls stage a show and what it holds — many seats, one seat, a seven, a shortage, a bot's roll — and that
 * skipping, moving on and a reconnect behave.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class HarvestViewModelTest {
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
        server.withGame(number) { it.completeSetup() }
        Unit
    }

    @After
    fun tearDown() {
        client.close()
        server.shutdown()
    }

    @Test
    fun myRoll_manySeatsCollect_thenSkipLeavesTheTableAsItWas() = runBlocking {
        val vm = rollReady()
        val total = totalWhere { earners -> earners.size >= 2 }
        val expected = grantsOn(total)
        vm.rollFor(total)

        val shown = vm.idle { it.harvest != null }
        val h = shown.harvest!!
        assertEquals(0, h.roller)
        assertEquals(total, h.dice.sum())
        assertEquals(expected, h.grants)
        assertTrue(h.shortages.isEmpty())
        // Pure presentation: the dock is live while it runs.
        assertEquals(Mode.MAIN, shown.table!!.mode)

        vm.skipHarvest()
        val skipped = await(vm.state) { it.harvest == null }
        assertNull(skipped.harvest)
        assertEquals(shown.view, skipped.view)
        assertEquals(Mode.MAIN, skipped.table!!.mode)
    }

    @Test
    fun myRoll_oneSeatCollects_andTheShowEndsByItself() = runBlocking {
        val vm = rollReady()
        val total = totalWhere { earners -> earners.size == 1 }
        val expected = grantsOn(total)
        vm.rollFor(total)

        val h = vm.idle { it.harvest != null }.harvest!!
        assertEquals(1, h.grants.size)
        assertEquals(expected, h.grants)
        main.dispatcher.scheduler.advanceTimeBy(HARVEST_MS + HARVEST_STALL_SLACK_MS + 1)
        main.dispatcher.scheduler.runCurrent()
        val ended = vm.idle { it.harvest == null }
        assertEquals(Mode.MAIN, ended.table!!.mode)
    }

    @Test
    fun seven_showsNoHarvest() = runBlocking {
        val vm = rollReady()
        server.withGame(number) { it.nextDice.add(listOf(3, 4)) }
        vm.roll()

        val shown = vm.idle { it.harvest != null && it.table?.mode == Mode.ROBBER }
        assertTrue(shown.harvest!!.seven)
        assertTrue(shown.harvest.grants.isEmpty())
    }

    @Test
    fun shortage_isNamed_andNobodyGetsThatResource() = runBlocking {
        val vm = rollReady()
        // A roll on which two seats earn the same resource, with that resource's supply drained to nothing.
        val (total, resource) = shortageRoll()
        val idle = (0 until 4).first { seat -> earnedOn(total)[seat][resource.ordinal] == 0 }
        server.withGame(number) { it.drainSupply(resource, left = 0, seat = idle) }
        vm.idle { it.view?.supply?.count(resource) == 0 }
        vm.rollFor(total)

        val h = vm.idle { it.harvest != null }.harvest!!
        assertEquals(listOf(resource), h.shortages)
        assertTrue(h.grants.none { g -> g.cards.any { it.first == resource } })
    }

    @Test
    fun botRoll_isShownToo() = runBlocking {
        val vm = rollReady()
        vm.rollFor(TOTALS.first())
        vm.idle { it.table?.mode == Mode.MAIN }
        vm.skipHarvest()
        // The three bots roll in turn; the last one's (seat 3) is the show still running when the turn comes back.
        val last = totalWhere { earners -> earners.isNotEmpty() }
        val expected = grantsOn(last)
        // The server ends our turn (a timeout), so every bot move reaches us as a live push, in order.
        server.withGame(number) {
            it.nextBotDice.addAll(listOf(listOf(1, 2), listOf(1, 2), split(last)))
            assertNull(it.autoPlay(0, EndTurn))
        }

        val back = vm.idle { it.table?.mode == Mode.ROLL && it.harvest?.roller == 3 }
        assertEquals(expected, back.harvest!!.grants)
    }

    @Test
    fun choosingABuildTool_orOpeningASheet_endsTheShow() = runBlocking {
        val vm = rollReady()
        vm.rollFor(totalWhere { it.isNotEmpty() })
        vm.idle { it.harvest != null }
        vm.openSheet(Sheet.CARDS)
        await(vm.state) { it.harvest == null }
        Unit
    }

    @Test
    fun reconnect_neverReplaysAMissedRoll() = runBlocking {
        val vm = rollReady()
        val total = totalWhere { it.isNotEmpty() }
        server.realtimeDown = true
        server.dropSockets()
        // While we are away, the server rolls for us (a timeout) and production lands in the hands.
        server.withGame(number) {
            it.nextDice.add(split(total))
            assertNull(it.autoPlay(0, Roll))
        }
        server.realtimeDown = false
        client.repo.reconnectNow()

        val healed = vm.idle { it.view?.lastDice?.sum() == total }
        assertNull(healed.harvest) // the snapshot is the truth; the missed roll is not played
        Thread.sleep(300)
        assertNull(vm.state.value.harvest)
    }

    // ---- helpers ----

    private suspend fun rollReady(): GameViewModel {
        val vm = GameViewModel(client.repo, number)
        vm.idle { it.table?.mode == Mode.ROLL && it.geometry != null }
        return vm
    }

    private suspend fun GameViewModel.idle(predicate: (GameUiState) -> Boolean): GameUiState {
        await(command) { !it.busy }
        return await(state) { predicate(it) }.also { await(command) { !it.busy } }
    }

    /** Our roll through the ViewModel, with dice adding up to [total]. */
    private fun GameViewModel.rollFor(total: Int) {
        server.withGame(number) { it.nextDice.add(split(total)) }
        roll()
    }

    private fun earnedOn(total: Int): List<List<Int>> {
        var out = emptyList<List<Int>>()
        server.withGame(number) { out = it.earnedOn(total) }
        return out
    }

    /** The non-seven total whose earning seats satisfy [ok] (the first one, from 2 up). */
    private fun totalWhere(ok: (List<Int>) -> Boolean): Int = TOTALS.first { t ->
        ok(earnedOn(t).withIndex().filter { it.value.sum() > 0 }.map { it.index })
    }

    private fun shortageRoll(): Pair<Int, Resource> = TOTALS.firstNotNullOf { t ->
        val earned = earnedOn(t)
        RESOURCES.firstOrNull { r -> earned.count { it[r.ordinal] > 0 } >= 2 }?.let { t to it }
    }

    /** The show's grants for a roll of [total] with a full supply, in turn order (0..3 in the fake). */
    private fun grantsOn(total: Int): List<Grant> = earnedOn(total).withIndex()
        .filter { it.value.sum() > 0 }
        .map { (seat, counts) -> Grant(seat, RESOURCES.zip(counts).filter { it.second > 0 }) }

    private fun split(total: Int): List<Int> = listOf(minOf(6, total - 1), total - minOf(6, total - 1))

    private companion object {
        val TOTALS = listOf(2, 3, 4, 5, 6, 8, 9, 10, 11, 12)
        val RESOURCES = listOf(Resource.BRICK, Resource.LUMBER, Resource.WOOL, Resource.GRAIN, Resource.ORE)
    }
}
