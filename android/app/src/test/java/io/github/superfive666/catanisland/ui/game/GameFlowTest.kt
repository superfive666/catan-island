package io.github.superfive666.catanisland.ui.game

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.click
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isEnabled
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTouchInput
import io.github.superfive666.catanisland.AppContainer
import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.DevCard
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Hand
import io.github.superfive666.catanisland.data.net.ReplyState
import io.github.superfive666.catanisland.testing.FakeGame
import io.github.superfive666.catanisland.testing.FakeServer
import io.github.superfive666.catanisland.testing.MemorySessionStore
import io.github.superfive666.catanisland.testing.roadTowardsASpot
import io.github.superfive666.catanisland.ui.AppRoot
import io.github.superfive666.catanisland.ui.assertTextIs
import io.github.superfive666.catanisland.ui.game.board.BoardGeometry
import io.github.superfive666.catanisland.ui.game.board.BoardPadding
import io.github.superfive666.catanisland.ui.game.board.BoardProjection
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme
import io.github.superfive666.catanisland.ui.waitFor
import kotlinx.coroutines.launch
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * The main paths through the whole app against the scripted fake server, on an iPhone SE-class landscape window:
 * create a 4-seat room, start (three bots), place both settlements and roads by tapping the island (the bots make
 * the other six placements), roll, and end the turn; and a whole main-phase turn: roads and a settlement from the
 * build menu, an offer a bot accepts and we confirm, end of turn.
 */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], qualifiers = "w667dp-h375dp-land")
class GameFlowTest {
    @get:Rule
    val compose = createComposeRule()

    private val server = FakeServer(scripted = true)
    private val geometry = BoardGeometry(FakeGame.island())
    private lateinit var container: AppContainer

    @Before
    fun setUp() {
        // The server pushes each new state before it answers the action; lag the answers so every test meets that
        // order (a slow runner's network) instead of whichever one the machine happens to produce.
        server.actionReplyDelayMs = ACTION_REPLY_LAG_MS
        server.start()
        container = AppContainer(server.url, MemorySessionStore())
        compose.setContent { CatIslandTheme { AppRoot(container) } }
        container.appScope.launch { container.repository.restore() }
    }

    @After
    fun tearDown() {
        container.repository.pauseRealtime()
        server.shutdown()
    }

    @Test
    fun setupDraft_roll_endTurn() {
        compose.waitFor(hasTestTag("login_username"))
        compose.onNodeWithTag("login_username").performTextInput("ada")
        compose.onNodeWithTag("login_dev").performClick()
        compose.waitFor(hasTestTag("home_create"))
        compose.onNodeWithTag("home_create").performClick()
        compose.onNodeWithTag("create_confirm").performClick()
        compose.waitFor(hasTestTag("lobby_start"))
        compose.onNodeWithTag("lobby_start").performScrollTo().performClick()

        compose.waitFor(hasTestTag("board"))
        repeat(2) { pass ->
            compose.waitFor(hasTestTag("game_round") and hasText("Setup · pass ${pass + 1} of 2"))
            compose.waitFor(hasTestTag("game_status") and hasText("Pick a corner for a settlement"))
            compose.onNodeWithTag("dock_place").assertIsNotEnabled()
            val vertex = legal { it.legalActions.single().vertices!!.min() }
            tapWorld(geometry.vertices[vertex])
            confirmPick()

            compose.waitFor(hasTestTag("game_status") and hasText("Pick a path for your road"))
            val edge = legal { it.legalActions.single().edges!!.max() }
            tapWorld(geometry.edgeMid(edge))
            confirmPick()
        }

        compose.waitFor(hasTestTag("game_round") and hasText("Round 1 of 60"))
        compose.waitFor(hasTestTag("dock_roll"))
        val placed = container.repository.roomGame.value.game!!.state.view.board
        assertEquals(8, placed.buildings.size)
        assertEquals(8, placed.roads.size)

        tapWhenEnabled("dock_roll")
        compose.waitFor(hasTestTag("dice_total") and hasText("5"))
        tapWhenEnabled("dock_end_turn", scroll = true)

        // The bots play round 1 out; the turn comes back to us in round 2.
        compose.waitFor(hasTestTag("game_round") and hasText("Round 2 of 60"))
        compose.waitFor(hasTestTag("game_status") and hasText("Your turn: roll the dice"))
    }

    @Test
    fun roll_thenTheHarvestShow_aTapSkipsIt_andTheTurnGoesOn() {
        compose.waitFor(hasTestTag("login_username"))
        compose.onNodeWithTag("login_username").performTextInput("ada")
        compose.onNodeWithTag("login_dev").performClick()
        compose.waitFor(hasTestTag("home_create"))
        compose.onNodeWithTag("home_create").performClick()
        compose.onNodeWithTag("create_confirm").performClick()
        compose.waitFor(hasTestTag("lobby_start"))
        compose.onNodeWithTag("lobby_start").performScrollTo().performClick()
        compose.waitFor(hasTestTag("board"))
        val number = server.roomNumbers.last()
        // Dice on which at least one seat collects, so the tally has a row.
        val (seat, dice) = server.withGame(number) { game ->
            game.completeSetup()
            val total = listOf(2, 3, 4, 5, 6, 8, 9, 10, 11, 12).first { t -> game.earnedOn(t).any { it.sum() > 0 } }
            val split = listOf(minOf(6, total - 1), total - minOf(6, total - 1))
            game.nextDice.add(split)
            game.earnedOn(total).indexOfFirst { it.sum() > 0 } to split
        }

        compose.waitFor(hasTestTag("dock_roll"))
        // Step the frame clock by hand: the dice throw, then the tally once they land.
        compose.mainClock.autoAdvance = false
        compose.onNodeWithTag("dock_roll").performClick()
        frameUntil("the harvest show") {
            compose.onAllNodesWithTag("harvest_seat_$seat", useUnmergedTree = true).fetchSemanticsNodes().isNotEmpty()
        }
        compose.onNodeWithTag("harvest_title", useUnmergedTree = true).assertTextIs("You rolled ${dice.sum()}")
        compose.onNodeWithTag("player_${seat}_harvest").assertExists()
        compose.onNodeWithTag("dock_end_turn").assertIsEnabled() // the show never locks the dock

        compose.onNodeWithTag("harvest").performClick()
        compose.mainClock.advanceTimeByFrame()
        compose.onNodeWithTag("harvest").assertDoesNotExist()
        compose.onNodeWithTag("player_${seat}_harvest").assertDoesNotExist()
        compose.mainClock.autoAdvance = true

        compose.onNodeWithTag("dock_end_turn").performScrollTo().assertIsEnabled().performClick()
        compose.waitFor(hasTestTag("game_status") and hasText("Your turn: roll the dice"))
    }

    @Test
    fun mainPhaseTurn_buildASettlement_offerABot_endTurn() {
        compose.waitFor(hasTestTag("login_username"))
        compose.onNodeWithTag("login_username").performTextInput("ada")
        compose.onNodeWithTag("login_dev").performClick()
        compose.waitFor(hasTestTag("home_create"))
        compose.onNodeWithTag("home_create").performClick()
        compose.onNodeWithTag("create_confirm").performClick()
        compose.waitFor(hasTestTag("lobby_start"))
        compose.onNodeWithTag("lobby_start").performScrollTo().performClick()
        compose.waitFor(hasTestTag("board"))
        val number = server.roomNumbers.last()
        server.withGame(number) { it.completeSetup() }

        compose.waitFor(hasTestTag("dock_roll"))
        compose.onNodeWithTag("dock_roll").performClick()
        compose.waitFor(hasTestTag("build_menu"))
        // Enough for two roads, a settlement and one brick to offer; seat 1 (a bot) holds the grain we ask for.
        server.withGame(number) {
            it.setHand(0, Hand(brick = 4, lumber = 3, wool = 1, grain = 1, ore = 0))
            it.setHand(1, Hand(brick = 0, lumber = 0, wool = 0, grain = 2, ore = 0))
            it.setHand(2, Hand(0, 0, 0, 0, 0))
            it.setHand(3, Hand(0, 0, 0, 0, 0))
        }
        synced(number)
        compose.onNodeWithTag("build_city").assertIsNotEnabled()
        compose.onNodeWithTag("build_city_note", useUnmergedTree = true).assertTextIs("need cards")

        // Roads (build menu -> glowing path -> confirm) until a corner opens up, then the settlement.
        var roads = 0
        val chosen = mutableListOf<Int>()
        while (!legal { v -> v.legalActions.any { it.type == ActionType.BUILD_SETTLEMENT } }) {
            assertTrue("no settlement spot after roads $chosen", roads < 2)
            tapWhenEnabled("build_road")
            compose.waitFor(hasTestTag("dock_place_hint"))
            val edge = roadTowardsASpot()
            chosen += edge
            tapWorld(geometry.edgeMid(edge))
            confirmPick()
            roads++
            eventually("road $roads") { legal { v -> v.board.roads.count { it.seat == 0 } } == 2 + roads }
            compose.waitFor(hasTestTag("build_menu"))
        }
        tapWhenEnabled("build_settlement")
        compose.waitFor(hasTestTag("game_status") and hasText("Pick a glowing corner for a settlement"))
        val spot = legal { v -> v.legalActions.first { it.type == ActionType.BUILD_SETTLEMENT }.vertices!!.min() }
        tapWorld(geometry.vertices[spot])
        confirmPick()
        eventually("the settlement") { legal { v -> v.board.buildings.count { it.seat == 0 } } == 3 }

        // Offer one brick for one grain: the bots answer at once, seat 1 accepts, and we take it.
        tapWhenEnabled("dock_offer", scroll = true)
        compose.waitFor(hasTestTag("trade_sheet"))
        compose.onNodeWithTag("trade_send").assertIsNotEnabled()
        compose.onNodeWithTag("trade_give_brick_plus").performScrollTo().performClick()
        compose.onNodeWithTag("trade_get_grain_plus").performScrollTo().performClick()
        compose.onNodeWithTag("trade_give_brick").assertTextIs("1")
        compose.onNodeWithTag("trade_send").assertIsEnabled().performClick()
        eventually("the bots' answers") {
            legal { v -> v.pendingTrade?.responses?.none { it.response == ReplyState.PENDING } == true }
        }
        compose.waitFor(hasTestTag("offer_confirm_1"))
        compose.onNodeWithTag("offer_reply_1_state").assertTextIs("accepts")
        compose.onNodeWithTag("offer_reply_2_state").assertTextIs("declines")
        compose.onNodeWithTag("offer_banner").assertExists()
        tapWhenEnabled("offer_confirm_1", scroll = true)
        eventually("the trade") { legal { it.pendingTrade == null && it.players[0].resources!!.grain == 1 } }

        tapWhenEnabled("dock_end_turn", scroll = true)
        compose.waitFor(hasTestTag("game_round") and hasText("Round 2 of 60"))
        compose.waitFor(hasTestTag("game_status") and hasText("Your turn: roll the dice"))
    }

    @Test
    fun aWinningBuy_opensTheResults_whichOutliveTheRoom_untilHome() {
        compose.waitFor(hasTestTag("login_username"))
        compose.onNodeWithTag("login_username").performTextInput("ada")
        compose.onNodeWithTag("login_dev").performClick()
        compose.waitFor(hasTestTag("home_create"))
        compose.onNodeWithTag("home_create").performClick()
        compose.onNodeWithTag("create_confirm").performClick()
        compose.waitFor(hasTestTag("lobby_start"))
        compose.onNodeWithTag("lobby_start").performScrollTo().performClick()
        compose.waitFor(hasTestTag("board"))
        val number = server.roomNumbers.last()
        server.withGame(number) { it.completeSetup() }
        compose.waitFor(hasTestTag("dock_roll"))
        compose.onNodeWithTag("dock_roll").performClick()
        compose.waitFor(hasTestTag("build_menu"))
        server.withGame(number) {
            it.giveCards(0, *Array(7) { DevCard.VICTORY_POINT }) // 2 settlements + 7 cards = 9 VP
            it.devDeck.clear()
            it.devDeck.add(DevCard.VICTORY_POINT)
            it.setHand(0, Hand(brick = 0, lumber = 0, wool = 1, grain = 1, ore = 1))
        }
        synced(number)
        compose.onNodeWithTag("player_0_vp").assertTextIs("VP 9")

        tapWhenEnabled("build_card")
        // The server closes the room right after game_over; the results stay.
        compose.waitFor(hasTestTag("results_winner") and hasText("You win!"))
        eventually("the room to close") { container.repository.roomGame.value.room == null }
        compose.onNodeWithTag("results_winner").assertExists()
        compose.onNodeWithTag("results_seat_0_vp").assertTextIs("VP 10")
        compose.onNodeWithTag("results_seat_0_points", useUnmergedTree = true)
            .assertTextIs("2 settlements · 0 cities · 8 VP cards")

        compose.onNodeWithTag("results_home").performClick()
        compose.waitFor(hasTestTag("home_create"))
        assertEquals(null, container.repository.roomGame.value.finished)
    }

    /**
     * Confirms the spot just tapped. The dock enables it once the pick is held and no command of ours is still
     * awaiting its answer (the previous placement's may land after its push); a pick that was lost times out here.
     */
    private fun confirmPick() = tapWhenEnabled("dock_place")

    /**
     * Taps the [tag] control once it is enabled. A command's push can draw the next controls before the command's
     * own answer arrives, and the dock keeps them disabled until then (a tap would do nothing).
     */
    private fun tapWhenEnabled(tag: String, scroll: Boolean = false) {
        compose.waitFor(hasTestTag(tag) and isEnabled())
        val node = compose.onNodeWithTag(tag)
        (if (scroll) node.performScrollTo() else node).performClick()
    }

    /** Waits until the client holds the server's newest version (hooks push several back to back). */
    private fun synced(number: String) {
        val version = server.withGame(number) { it.version }
        eventually("client at server version $version") {
            container.repository.roomGame.value.game?.version == version
        }
    }

    /** Advances the paused frame clock one frame at a time until [condition] holds (up to 5 s of real time). */
    private fun frameUntil(what: String, condition: () -> Boolean) {
        val deadline = System.currentTimeMillis() + 5_000
        while (!condition()) {
            check(System.currentTimeMillis() < deadline) { "timed out: $what" }
            compose.mainClock.advanceTimeByFrame()
            Thread.sleep(5)
        }
    }

    /** Polls [condition] against the client's state, letting the UI settle in between (up to 5 s). */
    private fun eventually(what: String, condition: () -> Boolean) {
        val deadline = System.currentTimeMillis() + 5_000
        while (!condition()) {
            check(System.currentTimeMillis() < deadline) { "timed out: $what" }
            compose.waitForIdle()
            Thread.sleep(20)
        }
        compose.waitForIdle()
    }

    private fun roadTowardsASpot(): Int {
        val view = container.repository.roomGame.value.game!!.state.view
        return roadTowardsASpot(view, view.legalActions.first { it.type == ActionType.BUILD_ROAD }.edges!!)
    }

    /** A value from the newest view (the client's own copy, so the tap matches what is drawn). */
    private fun <T> legal(read: (GameView) -> T): T = read(container.repository.roomGame.value.game!!.state.view)

    /** Taps the board where [world] is drawn, through the same projection the board uses (fit, no zoom). */
    private fun tapWorld(world: Offset) {
        val node = compose.onNodeWithTag("board").fetchSemanticsNode()
        val density = node.layoutInfo.density.density
        val projection = BoardProjection(
            geometry.bounds,
            Size(node.size.width.toFloat(), node.size.height.toFloat()),
            paddingPx = BoardPadding.value * density,
        )
        compose.onNodeWithTag("board").performTouchInput { click(projection.toScreen(world)) }
        compose.waitForIdle()
    }

    private companion object {
        const val ACTION_REPLY_LAG_MS = 300L
    }
}
