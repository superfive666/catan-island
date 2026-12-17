package io.github.superfive666.catanisland.ui.game

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Hand
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.Wire
import io.github.superfive666.catanisland.data.net.WsGameState
import io.github.superfive666.catanisland.testing.FakeGame
import io.github.superfive666.catanisland.testing.Fixtures
import io.github.superfive666.catanisland.ui.assertTextIs
import io.github.superfive666.catanisland.ui.common.CommandState
import io.github.superfive666.catanisland.ui.game.board.BoardGeometry
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme
import kotlinx.serialization.json.jsonObject
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The table's panels rendered from contract fixtures (no server): discard, robber, watching, badges, stall. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], qualifiers = "w667dp-h375dp-land")
class GameContentTest {
    @get:Rule
    val compose = createComposeRule()

    private val geometry = BoardGeometry(FakeGame.island())

    private fun state(name: String): WsGameState = Wire.json.decodeFromJsonElement(
        WsGameState.serializer(),
        Wire.json.parseToJsonElement(Fixtures.read(name)).jsonObject.getValue("data"),
    )

    private fun view(name: String): GameView = Wire.json.decodeFromString(GameView.serializer(), Fixtures.read(name))

    private fun ui(view: GameView, selection: Target? = null, discard: Map<Resource, Int> = emptyMap()) =
        GameUiState(view = view, geometry = geometry, table = table(view, selection), discard = discard)

    @Test
    fun discardPanel_countsDownToExactlyTheRequiredCards() {
        val view = state("WsMessage.game-state-discard.json").view
        var draft by mutableStateOf(emptyMap<Resource, Int>())
        var sent: Map<Resource, Int>? = null
        val hand = view.players.first { it.seat == view.you }.resources!!
        compose.setContent {
            CatIslandTheme {
                GameContent(
                    ui(view, discard = draft),
                    CommandState(),
                    GameActions(
                        adjustDiscard = { r, d -> draft = adjustedDiscard(draft, r, d, hand, 4) },
                        submitDiscard = { sent = draft },
                    ),
                )
            }
        }
        compose.onNodeWithTag("game_status").assertTextIs("Discard 4 cards")
        compose.onNodeWithTag("dock_discard").assertIsNotEnabled()
        compose.onNodeWithTag("discard_minus_grain").assertIsNotEnabled()
        repeat(3) { compose.onNodeWithTag("discard_plus_grain").performClick() }
        compose.onNodeWithTag("discard_plus_wool").performClick()
        compose.onNodeWithTag("discard_count_grain").assertTextIs("3")
        // Four chosen: every + is off, and the cards left show in the chips.
        compose.onNodeWithTag("discard_plus_lumber").assertIsNotEnabled()
        compose.onNodeWithTag("discard_left_grain").assertExists()
        compose.onNodeWithTag("dock_discard").performScrollTo().assertIsEnabled().performClick()
        assertEquals(mapOf(Resource.GRAIN to 3, Resource.WOOL to 1), sent)
        // Seats 1 and 3 must discard: both carry the badge.
        compose.onNodeWithTag("player_1_discarding").assertExists()
        compose.onNodeWithTag("player_3_discarding").assertExists()
    }

    @Test
    fun robberPanel_pickATile_thenStealFromOneOfItsVictims() {
        val view = view("GameView.move-robber.json")
        var stolen: Int? = null
        var selection by mutableStateOf<Target?>(null)
        compose.setContent {
            CatIslandTheme {
                GameContent(
                    ui(view, selection),
                    CommandState(),
                    GameActions(select = { selection = it }, moveRobber = { stolen = it }),
                )
            }
        }
        compose.onNodeWithText("Pick a tile first.").assertExists()
        selection = Target.Hex(4)
        compose.onNodeWithTag("dock_steal_1").assertExists()
        compose.onNodeWithTag("dock_steal_2").performScrollTo().performClick()
        assertEquals(2, stolen)
        selection = Target.Hex(2) // nobody to steal from there
        compose.onNodeWithTag("dock_steal_1").assertDoesNotExist()
        compose.onNodeWithTag("dock_robber").performScrollTo().performClick()
        assertEquals(-1, stolen)
    }

    @Test
    fun watching_showsWhoWeWaitFor_theAutoBadge_andTheCountdown() {
        val main = state("WsMessage.game-state-main.json").view
        val watching = main.copy(
            you = 0,
            legalActions = emptyList(),
            players = main.players.map { if (it.seat == 3) it.copy(autoPlayed = true) else it },
        )
        compose.setContent {
            CatIslandTheme {
                GameContent(
                    ui(watching).copy(clock = ServerClock.of("2026-12-17T08:03:10Z", monotonicNowMs())),
                    CommandState(),
                    GameActions(),
                )
            }
        }
        compose.onNodeWithTag("game_status").assertTextIs("Bot Fern's turn")
        compose.onNodeWithTag("dock_watching").assertExists()
        compose.onNodeWithTag("player_3_auto").assertExists()
        compose.onNodeWithTag("player_0_you").assertExists()
        compose.onNodeWithTag("game_timer").assertExists()
        compose.onNodeWithTag("dice_total").assertTextIs("9")
        compose.onNodeWithTag("dock_roll").assertDoesNotExist()
    }

    @Test
    fun stalled_offersRetryAndHome() {
        var retried = false
        var home = false
        compose.setContent {
            CatIslandTheme {
                GameContent(
                    GameUiState(stalled = true),
                    CommandState(),
                    GameActions(retry = { retried = true }, home = { home = true }),
                )
            }
        }
        compose.onNodeWithTag("game_stalled_retry").performClick()
        compose.onNodeWithTag("game_stalled_home").performClick()
        assertEquals(true, retried)
        assertEquals(true, home)
    }

    @Test
    fun yourHand_showsEveryResourceCount() {
        val view = state("WsMessage.game-state-main.json").view
        compose.setContent { CatIslandTheme { GameContent(ui(view), CommandState(), GameActions()) } }
        val hand: Hand = view.players.first { it.seat == view.you }.resources!!
        compose.onNodeWithTag("hand_grain").assertExists()
        assertEquals(13, hand.total)
        compose.onNodeWithTag("game_status").assertTextIs("Your turn: end it when ready")
        compose.onNodeWithTag("dock_end_turn").assertIsEnabled()
        compose.onNodeWithTag("dock_cards").assertIsNotEnabled()
    }
}
