package io.github.superfive666.catanisland.ui.game

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.click
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTouchInput
import io.github.superfive666.catanisland.AppContainer
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.testing.FakeGame
import io.github.superfive666.catanisland.testing.FakeServer
import io.github.superfive666.catanisland.testing.MemorySessionStore
import io.github.superfive666.catanisland.ui.AppRoot
import io.github.superfive666.catanisland.ui.game.board.BoardGeometry
import io.github.superfive666.catanisland.ui.game.board.BoardPadding
import io.github.superfive666.catanisland.ui.game.board.BoardProjection
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme
import io.github.superfive666.catanisland.ui.waitFor
import kotlinx.coroutines.launch
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * The main path through the whole app against the scripted fake server, on an iPhone SE-class landscape window:
 * create a 4-seat room, start (three bots), place both settlements and roads by tapping the island (the bots make
 * the other six placements), roll, and end the turn.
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
            compose.onNodeWithTag("dock_place").assertIsEnabled().performClick()

            compose.waitFor(hasTestTag("game_status") and hasText("Pick a path for your road"))
            val edge = legal { it.legalActions.single().edges!!.max() }
            tapWorld(geometry.edgeMid(edge))
            compose.waitFor(hasTestTag("dock_place"))
            compose.onNodeWithTag("dock_place").assertIsEnabled().performClick()
        }

        compose.waitFor(hasTestTag("game_round") and hasText("Round 1 of 60"))
        compose.waitFor(hasTestTag("dock_roll"))
        val placed = container.repository.roomGame.value.game!!.state.view.board
        assertEquals(8, placed.buildings.size)
        assertEquals(8, placed.roads.size)

        compose.onNodeWithTag("dock_roll").performClick()
        compose.waitFor(hasTestTag("dice_total") and hasText("5"))
        compose.waitFor(hasTestTag("dock_end_turn"))
        compose.onNodeWithTag("dock_end_turn").performClick()

        // The bots play round 1 out; the turn comes back to us in round 2.
        compose.waitFor(hasTestTag("game_round") and hasText("Round 2 of 60"))
        compose.waitFor(hasTestTag("game_status") and hasText("Your turn: roll the dice"))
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
}
