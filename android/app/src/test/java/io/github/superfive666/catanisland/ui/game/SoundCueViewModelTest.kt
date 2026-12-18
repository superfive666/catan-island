package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.audio.Sound
import io.github.superfive666.catanisland.audio.SoundBoard
import io.github.superfive666.catanisland.data.MemorySettingsStore
import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.CreateRoomRequest
import io.github.superfive666.catanisland.data.net.DevCard
import io.github.superfive666.catanisland.data.net.Hand
import io.github.superfive666.catanisland.data.net.Roll
import io.github.superfive666.catanisland.testing.FakeServer
import io.github.superfive666.catanisland.testing.MainDispatcherRule
import io.github.superfive666.catanisland.testing.RecordingOutput
import io.github.superfive666.catanisland.testing.TestClient
import io.github.superfive666.catanisland.testing.await
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test

/**
 * The table's sounds through the real client stack against the scripted fake server (you in seat 0, three bots):
 * what a live push plays and when, that a catch-up stays silent, and that a muted board makes no audio call at all
 * through a whole turn while turning sound back on applies at once.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class SoundCueViewModelTest {
    @get:Rule
    val main = MainDispatcherRule()

    private val server = FakeServer(scripted = true)
    private val output = RecordingOutput()
    private val board = SoundBoard(MemorySettingsStore(), output)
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
    fun myRoll_diceFirst_thenARisingNotePerEarningSeat() = runBlocking {
        val vm = rollReady()
        vm.rollFor(totalWhere { it.size >= 2 })
        val show = vm.idle { it.harvest != null }.harvest!!
        flush()

        assertEquals(Sound.DICE, output.sounds().first())
        val notes = output.plays.filter { it.first == Sound.HARVEST }.map { it.second }
        assertEquals(listOf(1f, 9f / 8f, 5f / 4f, 3f / 2f).take(show.grants.size), notes)
    }

    @Test
    fun skippingTheShow_silencesTheNotesNotYetDealt() = runBlocking {
        val vm = rollReady()
        vm.rollFor(totalWhere { it.isNotEmpty() })
        vm.idle { it.harvest != null }
        vm.skipHarvest() // before the tally deals (virtual time has not moved)
        flush()
        assertEquals(listOf(Sound.DICE), output.sounds())
    }

    @Test
    fun setupPieces_soundAsTheyAreSetDown() = runBlocking {
        val vm = GameViewModel(client.repo, number, sounds = board)
        val settle = vm.idle { it.table?.mode == Mode.SETUP_SETTLEMENT && it.geometry != null }
        vm.select(Target.Vertex((settle.table!!.pick as Pick.Vertices).ids.min()))
        vm.confirmPlacement()
        val road = vm.idle { it.table?.mode == Mode.SETUP_ROAD }
        flush()
        assertEquals(listOf(Sound.BUILD), output.sounds())

        vm.select(Target.Edge((road.table!!.pick as Pick.Edges).ids.min()))
        vm.confirmPlacement()
        vm.idle { it.table?.mode != Mode.SETUP_ROAD }
        flush()
        assertTrue(output.sounds().count { it == Sound.BUILD } >= 2)
        assertFalse(Sound.DICE in output.sounds())
    }

    @Test
    fun aWinningBuy_playsVictory() = runBlocking {
        val vm = rollReady()
        vm.rollFor(totalWhere { true })
        vm.idle { it.table?.mode == Mode.MAIN }
        server.withGame(number) {
            it.giveCards(0, *Array(7) { DevCard.VICTORY_POINT }) // 2 settlements + 7 = 9 VP
            it.devDeck.clear()
            it.devDeck.add(DevCard.VICTORY_POINT)
            it.setHand(0, Hand(0, 0, 1, 1, 1))
        }
        vm.idle { it.view?.me?.vp == 9 && it.view.can(ActionType.BUY_DEV_CARD) }
        vm.buyDevCard()
        await(client.repo.roomGame) { it.finished != null }
        flush()

        assertTrue(Sound.VICTORY in output.sounds())
        assertFalse(Sound.DEFEAT in output.sounds())
    }

    @Test
    fun muted_noAudioCallThroughAWholeTurn_andOnAgainAppliesAtOnce() = runBlocking {
        val vm = rollReady()
        board.setOn(false)
        vm.rollFor(totalWhere { it.isNotEmpty() })
        vm.idle { it.harvest != null }
        val round = vm.state.value.view!!.round
        vm.endTurn() // the three bots roll and play
        vm.idle { it.table?.mode == Mode.ROLL && it.view?.round == round + 1 }
        flush()
        assertEquals(listOf("release"), output.calls)

        board.setOn(true)
        vm.rollFor(totalWhere { it.isNotEmpty() })
        vm.idle { it.view?.round == round + 1 && it.table?.mode == Mode.MAIN }
        flush()
        assertEquals(listOf("release", "prepare", "play DICE"), output.calls.take(3))
    }

    @Test
    fun aRollMissedWhileOffline_isNotHeardOnReconnect() = runBlocking {
        val vm = rollReady()
        val total = totalWhere { it.isNotEmpty() }
        server.realtimeDown = true
        server.dropSockets()
        server.withGame(number) {
            it.nextDice.add(split(total))
            assertNull(it.autoPlay(0, Roll))
        }
        server.realtimeDown = false
        client.repo.reconnectNow()

        vm.idle { it.view?.lastDice?.sum() == total }
        flush()
        assertTrue(output.sounds().isEmpty())
    }

    // ---- helpers ----

    /** Plays every cue due within the show (virtual time; the cues are timed from the push). */
    private fun flush() {
        main.dispatcher.scheduler.advanceTimeBy(HARVEST_MS)
        main.dispatcher.scheduler.runCurrent()
    }

    private suspend fun rollReady(): GameViewModel {
        server.withGame(number) { it.completeSetup() }
        val vm = GameViewModel(client.repo, number, sounds = board)
        vm.idle { it.table?.mode == Mode.ROLL && it.geometry != null }
        // The bots' setup pieces may still arrive as live pushes (and sound); start each test from silence.
        flush()
        output.clear()
        return vm
    }

    private suspend fun GameViewModel.idle(predicate: (GameUiState) -> Boolean): GameUiState {
        await(command) { !it.busy }
        return await(state) { predicate(it) }.also { await(command) { !it.busy } }
    }

    private fun GameViewModel.rollFor(total: Int) {
        server.withGame(number) { it.nextDice.add(split(total)) }
        roll()
    }

    /** The first non-seven total whose earning seats satisfy [ok]. */
    private fun totalWhere(ok: (List<Int>) -> Boolean): Int = TOTALS.first { t ->
        var earned = emptyList<List<Int>>()
        server.withGame(number) { earned = it.earnedOn(t) }
        ok(earned.withIndex().filter { it.value.sum() > 0 }.map { it.index })
    }

    private fun split(total: Int): List<Int> = listOf(minOf(6, total - 1), total - minOf(6, total - 1))

    private companion object {
        val TOTALS = listOf(2, 3, 4, 5, 6, 8, 9, 10, 11, 12)
    }
}
