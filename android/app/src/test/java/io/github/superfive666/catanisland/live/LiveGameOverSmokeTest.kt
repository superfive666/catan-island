package io.github.superfive666.catanisland.live

import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.ApiException
import io.github.superfive666.catanisland.data.net.ConnectionState
import io.github.superfive666.catanisland.data.net.CreateRoomRequest
import io.github.superfive666.catanisland.data.net.ErrorCode
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Phase
import io.github.superfive666.catanisland.testing.MainDispatcherRule
import io.github.superfive666.catanisland.testing.TestClient
import io.github.superfive666.catanisland.testing.await
import io.github.superfive666.catanisland.ui.common.UiText
import io.github.superfive666.catanisland.ui.common.toUiText
import io.github.superfive666.catanisland.ui.game.BuildTool
import io.github.superfive666.catanisland.ui.game.GameViewModel
import io.github.superfive666.catanisland.ui.game.Mode
import io.github.superfive666.catanisland.ui.game.Pick
import io.github.superfive666.catanisland.ui.game.Resources
import io.github.superfive666.catanisland.ui.game.Sheet
import io.github.superfive666.catanisland.ui.game.Side
import io.github.superfive666.catanisland.ui.game.Table
import io.github.superfive666.catanisland.ui.game.Target
import io.github.superfive666.catanisland.ui.game.bankRates
import io.github.superfive666.catanisland.ui.game.can
import io.github.superfive666.catanisland.ui.game.count
import io.github.superfive666.catanisland.ui.game.myHand
import io.github.superfive666.catanisland.ui.game.standings
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test

/**
 * A whole game against a real server (`make dev`), to the results: one dev user and three bots, `max_rounds` 20 so
 * the game must end. Our seat is driven through [GameViewModel] exactly as the screen drives it, with a simple
 * policy over the view's legal actions: cities, settlements, cards (bought and played), bank trades, one offer to
 * the bots per turn (confirmed when one accepts), a few roads, then end the turn. The bots play the rest. When the
 * server closes the room after `game_over`, the client must still hold the final view, fully revealed, with the
 * result. Skipped unless `catan.liveUrl` is set (`make live-smoke`).
 */
class LiveGameOverSmokeTest {
    @get:Rule
    val main = MainDispatcherRule()

    private val url = System.getProperty("catan.liveUrl").orEmpty()
    private val clients = mutableListOf<TestClient>()

    @After
    fun tearDown() = clients.forEach { it.close() }

    @Test
    fun aGameWithThreeBots_playsToTheResults() = runBlocking<Unit> {
        assumeTrue("set -Pcatan.liveUrl to run against a live server", url.isNotEmpty())
        val host = TestClient(url).also {
            clients += it
            it.signIn("over_${System.currentTimeMillis() % 1_000_000}")
            await(it.repo.connection) { c -> c == ConnectionState.Connected }
        }
        val room = host.repo.createRoom(CreateRoomRequest(maxPlayers = 4, maxRounds = MAX_ROUNDS))
        host.repo.startGame()
        val vm = GameViewModel(host.repo, room.number)
        await(vm.state) { it.geometry != null && it.table != null }
        val me = Player(vm)

        val deadline = System.currentTimeMillis() + BUDGET_MS
        while (host.repo.roomGame.value.finished == null && System.currentTimeMillis() < deadline) {
            me.step()
            Thread.sleep(POLL_MS)
        }
        println("live game-over smoke: ${me.tally}, errors ${me.errors}")
        val finished = host.repo.roomGame.value.finished
        assertNotNull("no game_over within the budget: ${me.tally}", finished)
        val view = finished!!.feed.state.view
        assertEquals(Phase.GAME_OVER, view.phase)
        assertEquals(null, host.repo.roomGame.value.room) // the server closed the room
        assertTrue(
            "hands not revealed",
            view.players.all {
                it.resources != null && it.devCards != null && it.vp != null
            },
        )
        val winner = finished.result?.winnerSeat ?: view.winnerSeat
        assertEquals(winner, standings(view, winner).first().seat)
        println("live game-over smoke: winner seat $winner (${finished.result?.reason}), round ${view.round}")
        assertTrue("we never built or bought anything: ${me.tally}", me.tally.keys.any { it in BUILDS })
        assertTrue("unexpected errors: ${me.errors}", me.errors.isEmpty())
        host.repo.dismissResults()
        host.repo.logout()
    }

    /** Our seat: acts at most once per view version, only on what that view's legal actions allow. */
    private class Player(val vm: GameViewModel) {
        val tally = mutableMapOf<String, Int>()
        val errors = mutableListOf<UiText>()
        private var actedAt = -1
        private var actedWhen = 0L
        private var offeredInRound = -1
        private var roads = 0
        private var seenError: UiText? = null

        fun step() {
            val command = vm.command.value
            if (command.busy) return
            command.error?.let { e ->
                // A version conflict is the server telling us the view moved on: the next view is acted on.
                if (e != seenError && e != ErrorCode.VERSION_CONFLICT.text()) errors += e
                seenError = e
                vm.clearError()
            }
            val ui = vm.state.value
            val view = ui.view ?: return
            val table = ui.table ?: return
            // Once per view; again only if nothing came of it for a while (an input the view no longer took).
            val stale = System.currentTimeMillis() - actedWhen > RETRY_AFTER_MS
            if (view.version <= actedAt && !stale) return
            actedAt = view.version
            actedWhen = System.currentTimeMillis()
            act(view, table)
        }

        private fun act(view: GameView, table: Table) {
            when (table.mode) {
                Mode.SETUP_SETTLEMENT, Mode.SETUP_ROAD -> placeLowest(table, "setup")
                Mode.ROAD_BUILDING -> placeLowest(table, "free road")
                Mode.ROLL -> if (view.can(ActionType.PLAY_KNIGHT)) count("knight") { vm.playKnight() } else vm.roll()
                Mode.DISCARD -> discard(view, table.discardCount!!)
                Mode.ROBBER -> robber(table)
                Mode.MAIN -> main(view)
                Mode.OFFERING -> {
                    val seat = table.confirmable.minOrNull()
                    if (seat != null) count("trade") { vm.confirmTrade(seat) } else vm.cancelTrade()
                }
                Mode.RESPONDING -> vm.rejectOffer()
                Mode.WAITING, Mode.GAME_OVER -> Unit
            }
        }

        private fun main(view: GameView) {
            when {
                view.can(ActionType.BUILD_CITY) -> build(BuildTool.CITY, "city")
                view.can(ActionType.BUILD_SETTLEMENT) -> build(BuildTool.SETTLEMENT, "settlement")
                view.can(ActionType.PLAY_MONOPOLY) -> count("monopoly") {
                    vm.openSheet(Sheet.MONOPOLY)
                    vm.pickMonopoly(Resources.minBy { view.myHand!!.count(it) })
                    vm.playMonopoly()
                }
                view.can(ActionType.PLAY_INVENTION) -> count("invention") {
                    vm.openSheet(Sheet.INVENTION)
                    Resources.sortedBy { view.myHand!!.count(it) }.take(2).forEach(vm::pickInvention)
                    vm.playInvention()
                }
                view.can(ActionType.PLAY_ROAD_BUILDING) -> count("road builder") { vm.playRoadBuilding() }
                view.can(ActionType.BUY_DEV_CARD) -> count("card") { vm.buyDevCard() }
                view.can(ActionType.BUILD_ROAD) && roads < MAX_ROADS -> {
                    roads++
                    build(BuildTool.ROAD, "road")
                }
                view.can(ActionType.BANK_TRADE) && bank(view) -> Unit
                view.can(ActionType.PROPOSE_TRADE) && offeredInRound != view.round && offer(view) -> Unit
                else -> vm.endTurn()
            }
        }

        /** Chooses the build tool, picks its lowest legal target and confirms (the dock's flow). */
        private fun build(tool: BuildTool, name: String) {
            vm.chooseTool(tool)
            val table = vm.state.value.table ?: return
            placeLowest(table.copy(pick = pickFor(tool)), name)
        }

        private fun pickFor(tool: BuildTool): Pick {
            val view = vm.state.value.view ?: return Pick.None
            val legal = view.legalActions.firstOrNull { it.type == tool.action } ?: return Pick.None
            legal.vertices?.let { return Pick.Vertices(tool.action, it.toSet()) }
            return legal.edges?.let { Pick.Edges(tool.action, it.toSet()) } ?: Pick.None
        }

        private fun placeLowest(table: Table, name: String) {
            val target = when (val pick = table.pick) {
                is Pick.Vertices -> Target.Vertex(pick.ids.min())
                is Pick.Edges -> Target.Edge(pick.ids.min())
                else -> return
            }
            vm.select(target)
            count(name) { vm.confirmPlacement() }
        }

        /** Pays the rate of the most-held resource for one of the least-held, when that leaves a card over. */
        private fun bank(view: GameView): Boolean {
            val hand = view.myHand ?: return false
            val rates = bankRates(view, vm.state.value.geometry!!.portCorners)
            val give = Resources.filter { hand.count(it) > rates.getValue(it).cards }.maxByOrNull { hand.count(it) }
                ?: return false
            val get = Resources.filter { it != give && view.supply.count(it) > 0 }.minBy { hand.count(it) }
            vm.pickBankGive(give)
            vm.pickBankGet(get)
            count("bank") { vm.bankTrade() }
            return true
        }

        /** Offers one of the most-held resource for one of the least-held, once per round. */
        private fun offer(view: GameView): Boolean {
            val hand = view.myHand ?: return false
            val give = Resources.maxBy { hand.count(it) }
            if (hand.count(give) == 0) return false
            val get = Resources.filter { it != give }.minBy { hand.count(it) }
            offeredInRound = view.round
            vm.openSheet(Sheet.OFFER)
            vm.adjustTrade(Side.GIVE, give, 1)
            vm.adjustTrade(Side.GET, get, 1)
            count("offer") { vm.proposeTrade() }
            return true
        }

        private fun robber(table: Table) {
            val victims = (table.pick as Pick.RobberHexes).victims
            val (hex, seats) = victims.entries.firstOrNull { it.value.isNotEmpty() } ?: victims.entries.first()
            vm.select(Target.Hex(hex))
            count("robber") { vm.moveRobber(seats.firstOrNull() ?: -1) }
        }

        private fun discard(view: GameView, count: Int) {
            val hand = view.myHand!!
            var left = count - vm.state.value.discard.values.sum()
            for (r in Resources) {
                val take = minOf(left, hand.count(r) - (vm.state.value.discard[r] ?: 0))
                repeat(take) { vm.adjustDiscard(r, 1) }
                left -= take
            }
            count("discard") { vm.submitDiscard() }
        }

        private inline fun count(name: String, block: () -> Unit) {
            tally[name] = (tally[name] ?: 0) + 1
            block()
        }

        private fun ErrorCode.text(): UiText = ApiException.Server(HTTP_CONFLICT, this, "").toUiText()
    }

    private companion object {
        const val MAX_ROUNDS = 20
        const val HTTP_CONFLICT = 409
        const val RETRY_AFTER_MS = 3_000L
        const val MAX_ROADS = 6
        const val POLL_MS = 100L
        const val BUDGET_MS = 15 * 60_000L
        val BUILDS = setOf("city", "settlement", "road", "card")
    }
}
