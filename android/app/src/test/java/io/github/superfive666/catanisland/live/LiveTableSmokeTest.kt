package io.github.superfive666.catanisland.live

import io.github.superfive666.catanisland.data.net.ConnectionState
import io.github.superfive666.catanisland.data.net.CreateRoomRequest
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Island
import io.github.superfive666.catanisland.data.net.Phase
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.testing.MainDispatcherRule
import io.github.superfive666.catanisland.testing.TestClient
import io.github.superfive666.catanisland.testing.await
import io.github.superfive666.catanisland.ui.game.GameViewModel
import io.github.superfive666.catanisland.ui.game.Mode
import io.github.superfive666.catanisland.ui.game.Pick
import io.github.superfive666.catanisland.ui.game.Resources
import io.github.superfive666.catanisland.ui.game.Table
import io.github.superfive666.catanisland.ui.game.Target
import io.github.superfive666.catanisland.ui.game.count
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import okhttp3.OkHttpClient
import okhttp3.Request
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test

/**
 * The island table against a real server (`make dev`), driven through [GameViewModel] exactly as the screen drives
 * it: pick from the view's legal targets, confirm, roll, discard, move the robber, end the turn. Two dev users and
 * two bots play the whole snake draft, then turns until our own seats have rolled a non-seven and a seven and moved
 * the robber (dice are server-random, hence the loop). Skipped unless `catan.liveUrl` is set (`make live-smoke`).
 */
class LiveTableSmokeTest {
    @get:Rule
    val main = MainDispatcherRule()

    private val url = System.getProperty("catan.liveUrl").orEmpty()
    private val clients = mutableListOf<TestClient>()

    @After
    fun tearDown() = clients.forEach { it.close() }

    @Test
    fun setupDraft_thenANonSevenAndASeven_withTheRobberMovedByUs() = runBlocking<Unit> {
        assumeTrue("set -Pcatan.liveUrl to run against a live server", url.isNotEmpty())
        strictIsland()
        val suffix = System.currentTimeMillis() % 1_000_000
        val host = client("table_a$suffix")
        val guest = client("table_b$suffix")
        val room = host.repo.createRoom(CreateRoomRequest(maxPlayers = 4, maxRounds = 100))
        guest.repo.joinRoom(room.number, null)
        host.repo.startGame()
        val players = listOf(host, guest).map { Player(it, GameViewModel(it.repo, room.number)) }
        players.forEach { p -> await(p.vm.state) { it.geometry != null && it.table != null } }

        val deadline = System.currentTimeMillis() + BUDGET_MS
        while (!players.goalsMet() && System.currentTimeMillis() < deadline) {
            players.forEach { it.step() }
            Thread.sleep(POLL_MS)
        }
        val summary = players.joinToString {
            "seat ${it.vm.state.value.view?.you}: rolls ${it.rolls}, robber ${it.robberMoves}"
        }
        println("live table smoke: $summary")
        assertTrue("setup not completed: $summary", players.all { it.sawSetupDone })
        assertTrue("no non-seven rolled by us: $summary", players.any { p -> p.rolls.any { it != SEVEN } })
        assertTrue("no seven rolled by us: $summary", players.any { p -> p.rolls.any { it == SEVEN } })
        assertTrue("robber never moved by us: $summary", players.any { it.robberMoves > 0 })

        guest.repo.leaveRoom()
        host.repo.leaveRoom()
        host.repo.logout()
        guest.repo.logout()
    }

    private fun List<Player>.goalsMet(): Boolean = all { it.sawSetupDone } &&
        any { p -> p.rolls.any { it != SEVEN } } &&
        any { p -> p.rolls.any { it == SEVEN } } &&
        any { it.robberMoves > 0 }

    /** One seat, acting only on what its view's legal actions allow. */
    private class Player(val client: TestClient, val vm: GameViewModel) {
        val rolls = mutableListOf<Int>()
        var robberMoves = 0
        var sawSetupDone = false
        private var rolledAt = -1
        private var robberFrom = -1

        fun step() {
            if (vm.command.value.busy) return
            val ui = vm.state.value
            val view = ui.view ?: return
            val table = ui.table ?: return
            if (view.phase != Phase.SETUP_SETTLEMENT && view.phase != Phase.SETUP_ROAD && !sawSetupDone) {
                assertEquals(8, view.board.buildings.size)
                assertEquals(8, view.board.roads.size)
                sawSetupDone = true
            }
            // A roll of ours is settled once a newer view has its dice.
            if (rolledAt >= 0 && view.version > rolledAt && table.mode != Mode.ROLL) {
                rolls += view.lastDice!!.sum()
                rolledAt = -1
            }
            if (robberFrom >= 0 && table.mode != Mode.ROBBER) {
                assertNotEquals(robberFrom, view.board.robberHex)
                robberMoves++
                robberFrom = -1
            }
            act(view, table)
        }

        private fun act(view: GameView, table: Table) {
            when (table.mode) {
                Mode.SETUP_SETTLEMENT, Mode.SETUP_ROAD -> {
                    val target = when (val pick = table.pick) {
                        is Pick.Vertices -> Target.Vertex(pick.ids.min())
                        is Pick.Edges -> Target.Edge(pick.ids.min())
                        else -> return
                    }
                    vm.select(target)
                    vm.confirmPlacement()
                }
                Mode.ROLL -> {
                    rolledAt = view.version
                    vm.roll()
                }
                Mode.DISCARD -> discard(view, table.discardCount!!)
                Mode.ROBBER -> {
                    val victims = (table.pick as Pick.RobberHexes).victims
                    val (hex, seats) = victims.entries.firstOrNull { it.value.isNotEmpty() } ?: victims.entries.first()
                    vm.select(Target.Hex(hex))
                    robberFrom = view.board.robberHex
                    vm.moveRobber(seats.firstOrNull() ?: -1)
                }
                Mode.MAIN -> vm.endTurn()
                Mode.RESPONDING -> vm.rejectOffer()
                Mode.ROAD_BUILDING, Mode.OFFERING, Mode.WAITING, Mode.GAME_OVER -> Unit
            }
        }

        private fun discard(view: GameView, count: Int) {
            val hand = view.players.first { it.seat == view.you }.resources!!
            var left = count - vm.state.value.discard.values.sum()
            for (r in Resources) {
                val take = minOf(left, hand.count(r) - (vm.state.value.discard[r] ?: 0))
                repeat(take) { vm.adjustDiscard(r, 1) }
                left -= take
            }
            vm.submitDiscard()
        }
    }

    private fun client(username: String): TestClient = TestClient(url).also {
        clients += it
        it.signIn(username)
        runBlocking { await(it.repo.connection) { c -> c == ConnectionState.Connected } }
    }

    /** `GET /api/v1/island` decodes strictly: the board draws from exactly the contract's topology. */
    private fun strictIsland() {
        val body = OkHttpClient().newCall(Request.Builder().url(url.trimEnd('/') + "/api/v1/island").build())
            .execute().use { it.body!!.string() }
        val island = Json { ignoreUnknownKeys = false }.decodeFromString(Island.serializer(), body)
        assertEquals(19, island.hexes.size)
        assertEquals(54, island.vertices.size)
        assertEquals(72, island.edges.size)
        assertEquals(9, island.portSlots.size)
        assertTrue(island.rules.resources.containsAll(Resources - Resource.UNKNOWN))
    }

    private companion object {
        const val SEVEN = 7
        const val POLL_MS = 100L
        const val BUDGET_MS = 6 * 60_000L
    }
}
