package io.github.superfive666.catanisland.ui.game

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.DevCard
import io.github.superfive666.catanisland.data.net.EventType
import io.github.superfive666.catanisland.data.net.GameEvent
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Hand
import io.github.superfive666.catanisland.data.net.HeldDevCard
import io.github.superfive666.catanisland.data.net.LegalAction
import io.github.superfive666.catanisland.data.net.ReplyState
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
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * The table's panels rendered from contract fixtures (no server): discard, robber, watching, badges, stall; the
 * build menu, bank and offer sheets, both sides of an open offer, the cards sheet and the results.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], qualifiers = "w667dp-h375dp-land")
class GameContentTest {
    @get:Rule
    val compose = createComposeRule()

    private val island = FakeGame.island()
    private val geometry = BoardGeometry(island)

    private fun state(name: String): WsGameState = Wire.json.decodeFromJsonElement(
        WsGameState.serializer(),
        Wire.json.parseToJsonElement(Fixtures.read(name)).jsonObject.getValue("data"),
    )

    private fun view(name: String): GameView = Wire.json.decodeFromString(GameView.serializer(), Fixtures.read(name))

    private fun ui(view: GameView, selection: Target? = null, discard: Map<Resource, Int> = emptyMap()) = GameUiState(
        view = view,
        geometry = geometry,
        rules = island.rules,
        table = table(view, selection),
        discard = discard,
    )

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
        compose.onNodeWithTag("game_turn_length").assertTextIs("60 s turns")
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

    @Test
    fun buildMenu_showsCosts_andGreysWhatIsNotLegal_withTheReason() {
        val view = state("WsMessage.game-state-main.json").view
        var shown by mutableStateOf(view)
        var tool: BuildTool? = null
        var bought = false
        compose.setContent {
            CatIslandTheme {
                GameContent(
                    ui(shown),
                    CommandState(),
                    GameActions(chooseTool = { tool = it }, buyDevCard = { bought = true }),
                )
            }
        }
        compose.onNodeWithTag("build_settlement").assertIsNotEnabled()
        compose.onNodeWithTag("build_settlement_note", useUnmergedTree = true).assertTextIs("no spot")
        compose.onNodeWithTag("build_road_note", useUnmergedTree = true).assertTextIs("13 left")
        compose.onNodeWithTag("build_city").assertIsEnabled().performClick()
        assertEquals(BuildTool.CITY, tool)
        compose.onNodeWithTag("build_card").performClick()
        assertTrue(bought)
        compose.onNodeWithTag("dock_offer").assertIsEnabled()
        compose.onNodeWithTag("dock_offer_limit").assertDoesNotExist()
        // Five offers made: the entry closes and says why.
        shown = view.copy(legalActions = view.legalActions.filter { it.type != ActionType.PROPOSE_TRADE })
        compose.onNodeWithTag("dock_offer").assertIsNotEnabled()
        compose.onNodeWithTag("dock_offer_limit").assertExists()
    }

    @Test
    fun bankSheet_showsMyRates_andTradesTheChosenPair() {
        val view = state("WsMessage.game-state-main.json").view
        var draft by mutableStateOf(BankDraft())
        var traded = 0
        compose.setContent {
            CatIslandTheme {
                GameContent(
                    ui(view).copy(sheet = Sheet.BANK, bank = draft),
                    CommandState(),
                    GameActions(
                        pickBankGive = { draft = draft.copy(give = it) },
                        pickBankGet = { draft = draft.copy(get = it) },
                        bankTrade = { traded++ },
                    ),
                )
            }
        }
        compose.onNodeWithTag("bank_best").assertTextIs("Your best rate: 4:1")
        compose.onNodeWithTag("bank_trade").assertIsNotEnabled()
        compose.onNodeWithTag("bank_give_brick").assertIsNotEnabled() // 1 held, 4 needed
        compose.onNodeWithTag("bank_give_grain").performClick()
        compose.onNodeWithTag("bank_get_grain").assertIsNotEnabled() // never the same resource
        compose.onNodeWithTag("bank_get_ore").performClick()
        compose.onNodeWithTag("bank_trade").performScrollTo().assertTextIs("Pay 4 grain for 1 ore")
        compose.onNodeWithTag("bank_trade").performClick()
        compose.onNodeWithTag("bank_trade").performClick()
        assertEquals(2, traded)
    }

    @Test
    fun responder_seesTheOffer_answersLeft_andCanCounter() {
        val view = state("WsMessage.game-state-trade.json").view
        var answers = listOf<String>()
        var opened: Sheet? = null
        var shown by mutableStateOf(view)
        compose.setContent {
            CatIslandTheme {
                GameContent(
                    ui(shown),
                    CommandState(),
                    GameActions(
                        acceptOffer = { answers = answers + "accept" },
                        rejectOffer = { answers = answers + "reject" },
                        openSheet = { opened = it },
                    ),
                )
            }
        }
        compose.onNodeWithTag("game_status").assertTextIs("Ada makes you an offer")
        compose.onNodeWithTag("offer_from").assertTextIs("Offer from Ada")
        compose.onNodeWithTag("offer_my_state").assertTextIs("waiting")
        compose.onNodeWithTag("offer_answers_left").assertTextIs("3 answers left")
        compose.onNodeWithTag("offer_banner").assertExists()
        compose.onNodeWithTag("offer_accept").performScrollTo().performClick()
        compose.onNodeWithTag("offer_reject").performClick()
        compose.onNodeWithTag("offer_counter").performScrollTo().performClick()
        assertEquals(listOf("accept", "reject"), answers)
        assertEquals(Sheet.COUNTER, opened)

        // Out of answers: the offer only shows, with everyone's answer.
        shown = view.copy(
            legalActions = emptyList(),
            pendingTrade = view.pendingTrade!!.copy(
                responses = view.pendingTrade.responses.map {
                    if (it.seat == 3) it.copy(response = ReplyState.REJECT, responsesUsed = 3) else it
                },
            ),
        )
        compose.onNodeWithTag("offer_accept").assertDoesNotExist()
        compose.onNodeWithTag("offer_reply_0_state").assertTextIs("counters")
        compose.onNodeWithTag("offer_reply_3_state").assertTextIs("declines")
        compose.onNodeWithTag("game_status").assertTextIs("Ada is waiting on answers to an offer")
    }

    @Test
    fun counterSheet_composesFromMySide() {
        val view = state("WsMessage.game-state-trade.json").view
        var draft by mutableStateOf(TradeDraft.answering(view.pendingTrade!!))
        var sent = false
        val hand = view.players.first { it.seat == view.you }.resources!!
        compose.setContent {
            CatIslandTheme {
                GameContent(
                    ui(view).copy(sheet = Sheet.COUNTER, trade = draft),
                    CommandState(),
                    GameActions(
                        adjustTrade = { side, r, d -> draft = adjustedTrade(draft, side, r, d, hand) },
                        submitCounter = { sent = true },
                    ),
                )
            }
        }
        compose.onNodeWithText("Your counter-offer").assertExists()
        compose.onNodeWithTag("trade_give_ore").assertTextIs("1")
        compose.onNodeWithTag("trade_get_wool").assertTextIs("2")
        compose.onNodeWithTag("trade_get_wool_plus").performScrollTo().performClick()
        compose.onNodeWithTag("trade_get_wool").assertTextIs("3")
        compose.onNodeWithTag("trade_give_ore_plus").performScrollTo().performClick()
        compose.onNodeWithTag("trade_give_ore_plus").performClick() // only 2 held
        compose.onNodeWithTag("trade_give_ore").assertTextIs("2")
        compose.onNodeWithTag("trade_send").assertTextIs("Send counter-offer")
        compose.onNodeWithTag("trade_send").performClick()
        assertTrue(sent)
    }

    @Test
    fun proposer_confirmsACounter_orCancels() {
        val trade = state("WsMessage.game-state-trade.json").view
        val mine = trade.copy(
            you = 1,
            players = trade.players.map { if (it.seat == 1) it.copy(resources = Hand(0, 1, 4, 0, 0)) else it },
            legalActions = listOf(
                LegalAction(ActionType.CONFIRM_TRADE, seats = listOf(0)),
                LegalAction(ActionType.CANCEL_TRADE),
            ),
        )
        var confirmed: Int? = null
        var cancelled = false
        compose.setContent {
            CatIslandTheme {
                GameContent(
                    ui(mine),
                    CommandState(),
                    GameActions(confirmTrade = { confirmed = it }, cancelTrade = { cancelled = true }),
                )
            }
        }
        compose.onNodeWithTag("game_status").assertTextIs("Your offer is out: pick a deal or cancel")
        compose.onNodeWithTag("offer_reply_3_state").assertTextIs("waiting")
        compose.onNodeWithTag("offer_reply_2_state").assertTextIs("declines")
        compose.onNodeWithTag("offer_confirm_2").assertDoesNotExist()
        compose.onNodeWithTag("offer_confirm_0").performScrollTo().assertTextIs("Trade with Bot 1")
        compose.onNodeWithTag("offer_confirm_0").performClick()
        compose.onNodeWithTag("offer_cancel").performScrollTo().performClick()
        assertEquals(0, confirmed)
        assertTrue(cancelled)
    }

    @Test
    fun cardsSheet_saysWhatCanBePlayed_andWhyNot() {
        val main = state("WsMessage.game-state-main.json").view
        val cards = listOf(
            HeldDevCard(DevCard.KNIGHT, boughtThisTurn = true),
            HeldDevCard(DevCard.MONOPOLY, boughtThisTurn = false),
            HeldDevCard(DevCard.VICTORY_POINT, boughtThisTurn = false),
        )
        val view = main.copy(
            players = main.players.map { if (it.seat == main.you) it.copy(devCards = cards, devCardCount = 3) else it },
            legalActions = main.legalActions + LegalAction(ActionType.PLAY_MONOPOLY),
        )
        var played: Sheet? = null
        compose.setContent {
            CatIslandTheme {
                GameContent(
                    ui(view).copy(sheet = Sheet.CARDS),
                    CommandState(),
                    GameActions(openSheet = {
                        played = it
                    }),
                )
            }
        }
        compose.onNodeWithTag("card_knight_new", useUnmergedTree = true).assertTextIs("new ×1")
        compose.onNodeWithTag("card_knight_note", useUnmergedTree = true)
            .assertTextIs("Bought this turn: play it from your next turn.")
        compose.onNodeWithTag("card_knight_play").assertIsNotEnabled()
        compose.onNodeWithTag("card_victory_point_play").assertDoesNotExist()
        compose.onNodeWithTag("card_victory_point_note", useUnmergedTree = true)
            .assertTextIs("+1 VP, kept secret until the end.")
        compose.onNodeWithTag("card_monopoly_play").assertIsEnabled().performClick()
        assertEquals(Sheet.MONOPOLY, played)
    }

    @Test
    fun gameOver_showsTheWinner_andRevealedStandings() {
        val view = view("GameView.game-over.json")
        var home = false
        compose.setContent {
            CatIslandTheme { GameContent(ui(view), CommandState(), GameActions(home = { home = true })) }
        }
        compose.onNodeWithTag("results_winner").assertTextIs("Bot Fern wins")
        compose.onNodeWithTag("results_seat_3_vp").assertTextIs("VP 8") // hidden VP cards revealed
        compose.onNodeWithTag("results_seat_3_points").assertTextIs("4 settlements · 1 city · 2 VP cards")
        compose.onNodeWithTag(
            "results_seat_1_points",
        ).assertTextIs("2 settlements · 3 cities · longest road · 0 VP cards")
        compose.onNodeWithTag("results_seat_0_hand").assertExists()
        compose.onNodeWithTag("board").assertDoesNotExist()
        compose.onNodeWithTag("results_home").performClick()
        assertTrue(home)
    }

    @Test
    fun harvestShow_dealsEachSeatsCards_marksTheRail_andATapSkipsIt() {
        val pushed = state("WsMessage.game-state-main.json")
        // The push arrived a second ago: the dice have landed and every grant is dealt.
        var harvest by mutableStateOf(harvestOf(pushed, monotonicNowMs() - 1_200))
        var skipped = 0
        compose.mainClock.autoAdvance = false
        compose.setContent {
            CatIslandTheme {
                GameContent(
                    ui(pushed.view).copy(harvest = harvest),
                    CommandState(),
                    GameActions(skipHarvest = { skipped++ }),
                )
            }
        }
        compose.mainClock.advanceTimeByFrame()
        compose.onNodeWithTag("harvest_title", useUnmergedTree = true).assertTextIs("You rolled 9")
        // Every seat sees every grant (production is public); seat 0 earned nothing.
        compose.onNodeWithTag("harvest_seat_3_grain", useUnmergedTree = true).assertExists()
        compose.onNodeWithTag("harvest_seat_2_grain", useUnmergedTree = true).assertExists()
        compose.onNodeWithTag("harvest_seat_1_wool", useUnmergedTree = true).assertExists()
        compose.onNodeWithTag("harvest_seat_0", useUnmergedTree = true).assertDoesNotExist()
        compose.onNodeWithTag("player_3_harvest").assertTextIs("+2")
        compose.onNodeWithTag("player_2_harvest").assertTextIs("+1")
        compose.onNodeWithTag("player_0_harvest").assertDoesNotExist()
        // The tiles that paid out are lit on the board, on their own layer.
        compose.onNodeWithTag("board_glow").assertExists()
        // On the narrow sea of the smallest phone the tally sits below the banner: the countdown stays readable.
        val banner = compose.onNodeWithTag("game_banner").getUnclippedBoundsInRoot()
        val tally = compose.onNodeWithTag("harvest").getUnclippedBoundsInRoot()
        assertTrue("tally top ${tally.top} over the banner's bottom ${banner.bottom}", tally.top >= banner.bottom)
        // The dock is never locked by the show.
        compose.onNodeWithTag("dock_end_turn").assertIsEnabled()

        compose.onNodeWithTag("harvest").performClick()
        assertEquals(1, skipped)
        harvest = null // what the ViewModel does on skip
        compose.mainClock.advanceTimeByFrame()
        compose.onNodeWithTag("harvest").assertDoesNotExist()
        compose.onNodeWithTag("player_3_harvest").assertDoesNotExist()
        compose.onNodeWithTag("board_glow").assertDoesNotExist()
        compose.mainClock.autoAdvance = true
    }

    @Test
    fun harvestShow_shortageAndSeven_andNothingBeforeTheDiceLand() {
        val base = state("WsMessage.game-state-main.json")
        val shortage = base.copy(
            events = listOf(
                GameEvent(EventType.DICE_ROLLED, seat = 2, dice = listOf(5, 5)),
                GameEvent(EventType.PRODUCED, resource = Resource.ORE, reason = "shortage"),
            ),
        )
        var harvest by mutableStateOf(harvestOf(shortage, monotonicNowMs() - 1_200))
        compose.mainClock.autoAdvance = false
        compose.setContent {
            CatIslandTheme { GameContent(ui(base.view).copy(harvest = harvest), CommandState(), GameActions()) }
        }
        compose.mainClock.advanceTimeByFrame()
        compose.onNodeWithTag(
            "harvest_shortage_ore",
            useUnmergedTree = true,
        ).assertTextIs("Not enough ore in the supply: none dealt")
        compose.onNodeWithTag("harvest_nothing", useUnmergedTree = true).assertExists()

        val seven = base.copy(events = listOf(GameEvent(EventType.DICE_ROLLED, seat = 2, dice = listOf(3, 4))))
        harvest = harvestOf(seven, monotonicNowMs() - 1_200)
        compose.mainClock.advanceTimeByFrame()
        compose.onNodeWithTag(
            "harvest_seven",
            useUnmergedTree = true,
        ).assertTextIs("Seven: no harvest, the robber moves")

        // A roll that just arrived: the dice are still in the air, so no panel (nothing to catch a tap) yet.
        harvest = harvestOf(seven.copy(version = seven.version + 1), monotonicNowMs())
        compose.mainClock.advanceTimeByFrame()
        compose.onNodeWithTag("harvest").assertDoesNotExist()
        compose.mainClock.autoAdvance = true
    }
}
