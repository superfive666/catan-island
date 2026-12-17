package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.Building
import io.github.superfive666.catanisland.data.net.BuildingKind
import io.github.superfive666.catanisland.data.net.DevCard
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Hand
import io.github.superfive666.catanisland.data.net.HeldDevCard
import io.github.superfive666.catanisland.data.net.LegalAction
import io.github.superfive666.catanisland.data.net.PlayerView
import io.github.superfive666.catanisland.data.net.PortType
import io.github.superfive666.catanisland.data.net.ProposeTrade
import io.github.superfive666.catanisland.data.net.ReplyState
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.ResourceCounts
import io.github.superfive666.catanisland.data.net.RespondTrade
import io.github.superfive666.catanisland.data.net.TradeAnswer
import io.github.superfive666.catanisland.data.net.Wire
import io.github.superfive666.catanisland.data.net.WsGameState
import io.github.superfive666.catanisland.testing.FakeGame
import io.github.superfive666.catanisland.testing.Fixtures
import io.github.superfive666.catanisland.ui.game.board.BoardGeometry
import kotlinx.serialization.json.jsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The main phase's pure rules over the contract fixtures: the build menu and its reasons, the table's build tool
 * and trade modes, bank rates (listed, and derived from ports), trade drafts, card rows, standings and the trade
 * flash. Enablement always mirrors `legal_actions`; the rest only explains it.
 */
class EconomyTest {
    private val island = FakeGame.island()
    private val costs = island.rules.costs
    private val portCorners = BoardGeometry(island).portCorners

    private fun view(name: String): GameView = Wire.json.decodeFromString(GameView.serializer(), Fixtures.read(name))

    private fun state(name: String): WsGameState = Wire.json.decodeFromJsonElement(
        WsGameState.serializer(),
        Wire.json.parseToJsonElement(Fixtures.read(name)).jsonObject.getValue("data"),
    )

    /** Seat 1 in main: road, city, card, bank (4:1), offer and end turn are legal; no settlement spot. */
    private val main = state("WsMessage.game-state-main.json").view

    /** Seat 3 answering seat 1's offer (2 wool for 1 ore); seat 0 countered, seat 2 rejected. */
    private val trade = state("WsMessage.game-state-trade.json").view

    private fun GameView.withMe(edit: (PlayerView) -> PlayerView) =
        copy(players = players.map { if (it.seat == you) edit(it) else it })

    // ---- build menu ----

    @Test
    fun buildMenu_enabledExactlyFromLegalActions_withTheReason() {
        val options = buildOptions(main, costs).associateBy { it.kind }
        assertTrue(options.getValue(BuildKind.ROAD).enabled)
        assertTrue(options.getValue(BuildKind.CITY).enabled)
        assertTrue(options.getValue(BuildKind.DEV_CARD).enabled)
        // Affordable (1 brick, 2 lumber, 3 wool, 4 grain), but no spot: not listed.
        assertEquals(Blocker.NO_SPOT, options.getValue(BuildKind.SETTLEMENT).blocker)
        assertEquals(listOf(Resource.GRAIN to 2, Resource.ORE to 3), options.getValue(BuildKind.CITY).cost)
        assertEquals(13, options.getValue(BuildKind.ROAD).left)
        assertEquals(main.devDeckSize, options.getValue(BuildKind.DEV_CARD).left)
    }

    @Test
    fun buildMenu_saysNoPieces_deckEmpty_needCards_notNow() {
        val noRoads = main.withMe { it.copy(piecesLeft = it.piecesLeft.copy(roads = 0)) }
            .copy(legalActions = main.legalActions.filter { it.type != ActionType.BUILD_ROAD })
        assertEquals(Blocker.NO_PIECES, buildOptions(noRoads, costs).first { it.kind == BuildKind.ROAD }.blocker)

        val noDeck = main.copy(
            devDeckSize = 0,
            legalActions = main.legalActions.filter { it.type != ActionType.BUY_DEV_CARD },
        )
        assertEquals(Blocker.DECK_EMPTY, buildOptions(noDeck, costs).first { it.kind == BuildKind.DEV_CARD }.blocker)

        val broke = main.withMe { it.copy(resources = Hand(0, 0, 0, 0, 0), resourceCount = 0) }
            .copy(legalActions = listOf(LegalAction(ActionType.END_TURN)))
        assertTrue(buildOptions(broke, costs).all { it.blocker == Blocker.CANT_AFFORD })

        assertTrue(buildOptions(trade, costs).all { !it.enabled && it.blocker == Blocker.NOT_NOW })
    }

    // ---- table ----

    @Test
    fun buildTool_picksItsLegalTargets_andAnUnlistedToolIsDropped() {
        val city = table(main, Target.Vertex(35), BuildTool.CITY)
        assertEquals(Mode.MAIN, city.mode)
        assertEquals(BuildTool.CITY, city.tool)
        assertEquals(Pick.Vertices(ActionType.BUILD_CITY, setOf(8, 35)), city.pick)
        assertEquals(Target.Vertex(35), city.selected)

        val road = table(main, Target.Edge(7), BuildTool.ROAD)
        assertEquals(ActionType.BUILD_ROAD, road.pick.action)
        assertEquals(Target.Edge(7), road.selected)

        val settle = table(main, Target.Vertex(8), BuildTool.SETTLEMENT)
        assertNull(settle.tool)
        assertEquals(Pick.None, settle.pick)
        assertNull(settle.selected)
        // Not my main phase: a held tool means nothing.
        assertNull(table(trade, null, BuildTool.ROAD).tool)
    }

    @Test
    fun roadBuilding_picksFreeRoads() {
        val v = view("GameView.road-building.json")
        val t = table(v, null)
        assertEquals(Mode.ROAD_BUILDING, t.mode)
        assertEquals(Pick.Edges(ActionType.BUILD_ROAD, v.legalActions.single().edges!!.toSet()), t.pick)
        assertEquals(v.freeRoads, t.freeRoads)
    }

    @Test
    fun responder_andProposer_modes() {
        val responding = table(trade, null)
        assertEquals(Mode.RESPONDING, responding.mode)
        assertEquals(listOf(3), responding.waitingOn)
        val offer = offerForMe(trade, 3)!!
        assertEquals(ReplyState.PENDING, offer.mine!!.response)
        assertEquals(3, offer.repliesLeft)
        assertTrue(offer.canRespond)
        assertTrue(offer.canAccept) // 1 ore asked, 2 held
        val broke = trade.withMe { it.copy(resources = it.resources!!.copy(ore = 0)) }
        assertFalse(offerForMe(broke, 3)!!.canAccept)

        // The same offer from the proposer's seat: confirm seat 0's counter, or cancel.
        val mine = trade.copy(
            you = 1,
            legalActions = listOf(
                LegalAction(ActionType.CONFIRM_TRADE, seats = listOf(0)),
                LegalAction(ActionType.CANCEL_TRADE),
            ),
        )
        val offering = table(mine, null)
        assertEquals(Mode.OFFERING, offering.mode)
        assertEquals(setOf(0), offering.confirmable)
        val counter = mine.pendingTrade!!.responses.first { it.seat == 0 }
        assertEquals(ResourceCounts(wool = 3) to ResourceCounts(ore = 1), mine.pendingTrade.termsOf(counter))
        assertNull(mine.pendingTrade.termsOf(mine.pendingTrade.responses.first { it.seat == 2 }))
    }

    @Test
    fun sheets_closeWhenTheViewNoLongerAllowsThem() {
        val mode = table(main, null).mode
        assertEquals(Sheet.BANK, sheetAllowed(main, mode, Sheet.BANK))
        assertEquals(Sheet.OFFER, sheetAllowed(main, mode, Sheet.OFFER))
        assertNull(sheetAllowed(main, mode, Sheet.COUNTER))
        assertNull(sheetAllowed(main, mode, Sheet.MONOPOLY)) // no monopoly play listed
        val respondingMode = table(trade, null).mode
        assertEquals(Sheet.COUNTER, sheetAllowed(trade, respondingMode, Sheet.COUNTER))
        assertNull(sheetAllowed(trade, respondingMode, Sheet.BANK))
        assertNull(sheetAllowed(trade, respondingMode, Sheet.CARDS))
    }

    // ---- bank ----

    @Test
    fun bankRates_useTheListedRates() {
        val rates = bankRates(main, portCorners)
        assertTrue(rates.values.all { it.cards == 4 && it.source == RateSource.BANK })
        assertFalse(bankReady(main, BankDraft(Resource.BRICK, Resource.ORE), rates)) // 1 brick < 4
        assertTrue(bankReady(main, BankDraft(Resource.GRAIN, Resource.ORE), rates))
        assertFalse(bankReady(main, BankDraft(Resource.GRAIN, Resource.GRAIN), rates))
        assertFalse(bankReady(main, BankDraft(Resource.GRAIN, null), rates))
    }

    @Test
    fun bankRates_derivedFromMyPorts_whenNotListed() {
        val ports = main.board.ports
        val generic = ports.indexOf(PortType.GENERIC)
        val brick = ports.indexOf(PortType.BRICK)
        fun on(vararg slots: Int) = main.copy(
            legalActions = listOf(LegalAction(ActionType.END_TURN)),
            board = main.board.copy(
                buildings = main.board.buildings + slots.map {
                    Building(portCorners[it].second, main.you, BuildingKind.SETTLEMENT)
                },
            ),
        )
        assertTrue(bankRates(on(), portCorners).values.all { it.cards == 4 })
        val three = bankRates(on(generic), portCorners)
        assertTrue(three.values.all { it.cards == 3 && it.source == RateSource.GENERIC_PORT })
        val two = bankRates(on(generic, brick), portCorners)
        assertEquals(Rate(2, RateSource.RESOURCE_PORT), two.getValue(Resource.BRICK))
        assertEquals(Rate(3, RateSource.GENERIC_PORT), two.getValue(Resource.ORE))
        // Someone else's building on a port does nothing for me.
        val theirs = main.copy(
            legalActions = listOf(LegalAction(ActionType.END_TURN)),
            board = main.board.copy(
                buildings = main.board.buildings + Building(portCorners[brick].first, 0, BuildingKind.CITY),
            ),
        )
        assertEquals(4, bankRates(theirs, portCorners).getValue(Resource.BRICK).cards)
    }

    // ---- trade drafts ----

    @Test
    fun tradeDraft_keepsEachResourceOnOneSide_withinTheHand() {
        val hand = Hand(brick = 2, lumber = 0, wool = 1, grain = 0, ore = 0)
        var d = TradeDraft()
        d = adjustedTrade(d, Side.GIVE, Resource.BRICK, 5, hand)
        assertEquals(mapOf(Resource.BRICK to 2), d.give) // capped at the hand
        d = adjustedTrade(d, Side.GIVE, Resource.LUMBER, 1, hand)
        assertEquals(mapOf(Resource.BRICK to 2), d.give) // none held
        d = adjustedTrade(d, Side.GET, Resource.ORE, 25, hand)
        assertEquals(mapOf(Resource.ORE to 19), d.get)
        d = adjustedTrade(d, Side.GET, Resource.BRICK, 1, hand)
        assertEquals(emptyMap<Resource, Int>(), d.give) // moved to the other side
        assertEquals(mapOf(Resource.ORE to 19, Resource.BRICK to 1), d.get)
        assertFalse(d.ready(hand))
        d = adjustedTrade(d, Side.GIVE, Resource.WOOL, 1, hand)
        assertTrue(d.ready(hand))
        assertFalse(d.ready(hand.copy(wool = 0)))

        assertEquals(ProposeTrade(ResourceCounts(wool = 1), ResourceCounts(brick = 1, ore = 19)), d.proposal())
        // A counter is written from the proposer's side: the sides swap.
        val counter = d.counter()
        assertEquals(TradeAnswer.COUNTER, counter.response)
        assertEquals(RespondTrade.counter(ResourceCounts(brick = 1, ore = 19), ResourceCounts(wool = 1)), counter)
    }

    @Test
    fun counterDraft_startsFromTheOfferAsTheResponderSeesIt() {
        val d = TradeDraft.answering(trade.pendingTrade!!)
        assertEquals(TradeDraft(give = mapOf(Resource.ORE to 1), get = mapOf(Resource.WOOL to 2)), d)
        assertEquals(RespondTrade.counter(ResourceCounts(wool = 2), ResourceCounts(ore = 1)), d.counter())
    }

    @Test
    fun inventionPicks_twoCards_theSameTwice_withinTheSupply() {
        val supply = Hand(brick = 1, lumber = 0, wool = 5, grain = 5, ore = 5)
        assertEquals(listOf(Resource.WOOL, Resource.WOOL), inventionPicks(listOf(Resource.WOOL), Resource.WOOL, supply))
        assertEquals(listOf(Resource.BRICK), inventionPicks(listOf(Resource.BRICK), Resource.BRICK, supply))
        assertEquals(emptyList<Resource>(), inventionPicks(emptyList(), Resource.LUMBER, supply))
        assertEquals(listOf(Resource.ORE), inventionPicks(listOf(Resource.WOOL, Resource.GRAIN), Resource.ORE, supply))
    }

    // ---- cards ----

    @Test
    fun cardRows_playableFromLegalActions_otherwiseWhy() {
        val cards = listOf(
            HeldDevCard(DevCard.KNIGHT, boughtThisTurn = true),
            HeldDevCard(DevCard.MONOPOLY, boughtThisTurn = false),
            HeldDevCard(DevCard.INVENTION, boughtThisTurn = false),
            HeldDevCard(DevCard.VICTORY_POINT, boughtThisTurn = true),
        )
        val held = main.withMe { it.copy(devCards = cards, devCardCount = cards.size) }
        val playing = held.copy(legalActions = held.legalActions + LegalAction(ActionType.PLAY_MONOPOLY))
        val rows = cardRows(playing).associateBy { it.card }
        val order = listOf(DevCard.KNIGHT, DevCard.INVENTION, DevCard.MONOPOLY, DevCard.VICTORY_POINT)
        assertEquals(order, cardRows(playing).map { it.card })
        assertEquals(CardBlocker.BOUGHT_THIS_TURN, rows.getValue(DevCard.KNIGHT).blocker)
        assertEquals(1, rows.getValue(DevCard.KNIGHT).fresh)
        assertTrue(rows.getValue(DevCard.MONOPOLY).playable)
        assertEquals(CardBlocker.ONE_PER_TURN, rows.getValue(DevCard.INVENTION).blocker)
        assertEquals(CardBlocker.KEPT, rows.getValue(DevCard.VICTORY_POINT).blocker)

        val dry = held.copy(supply = Hand(0, 0, 0, 1, 0))
        assertEquals(CardBlocker.SUPPLY_EMPTY, cardRows(dry).first { it.card == DevCard.INVENTION }.blocker)
        val away = held.copy(legalActions = emptyList())
        assertEquals(CardBlocker.NOT_NOW, cardRows(away).first { it.card == DevCard.MONOPOLY }.blocker)
    }

    // ---- results ----

    @Test
    fun standings_winnerFirst_thenByRevealedVp() {
        val over = view("GameView.game-over.json")
        val lines = standings(over)
        assertEquals(listOf(1, 3, 0, 2), lines.map { it.seat })
        assertEquals(listOf(1, 2, 3, 4), lines.map { it.rank })
        assertTrue(lines.first().winner)
        assertTrue(lines.first().longestRoute)
        val moss = lines[1]
        assertEquals(8, moss.vp) // revealed: 6 public + 2 victory point cards
        assertEquals(2, moss.vpCards)
        assertTrue(moss.bot)
        assertEquals(Hand(0, 2, 0, 0, 2), moss.hand)
        // A close that carried a result but no final view: public numbers, nothing revealed.
        val hidden = standings(main, winner = 2)
        assertEquals(2, hidden.first().seat)
        assertNull(hidden.first { it.seat != main.you }.hand)
    }

    @Test
    fun tradeFlash_joinsBothDirectionsOfAConfirmedTrade() {
        val flash = flashOf(state("WsMessage.game-state-trade-confirmed.json"))!!
        assertEquals(
            FlashLine.Traded(3, 2, listOf(Resource.BRICK to 1), listOf(Resource.GRAIN to 1)),
            flash.lines.single(),
        )
        val proposed = flashOf(state("WsMessage.game-state-trade.json"))!!
        assertEquals(listOf<FlashLine>(FlashLine.Responded(0, "counter")), proposed.lines)
    }
}
