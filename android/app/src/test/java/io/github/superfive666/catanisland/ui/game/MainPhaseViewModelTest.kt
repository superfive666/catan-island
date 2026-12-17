package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.BuildingKind
import io.github.superfive666.catanisland.data.net.ConfirmTrade
import io.github.superfive666.catanisland.data.net.CreateRoomRequest
import io.github.superfive666.catanisland.data.net.DevCard
import io.github.superfive666.catanisland.data.net.GameEndReason
import io.github.superfive666.catanisland.data.net.Hand
import io.github.superfive666.catanisland.data.net.Phase
import io.github.superfive666.catanisland.data.net.ProposeTrade
import io.github.superfive666.catanisland.data.net.ReplyState
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.ResourceCounts
import io.github.superfive666.catanisland.data.net.RespondTrade
import io.github.superfive666.catanisland.data.net.Roll
import io.github.superfive666.catanisland.data.net.TimerKind
import io.github.superfive666.catanisland.testing.FakeGame
import io.github.superfive666.catanisland.testing.FakeServer
import io.github.superfive666.catanisland.testing.MainDispatcherRule
import io.github.superfive666.catanisland.testing.TestClient
import io.github.superfive666.catanisland.testing.await
import io.github.superfive666.catanisland.testing.roadTowardsASpot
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
 * The main phase through [GameViewModel] and the real client stack against the scripted fake server: the player
 * trade protocol end to end (offer -> accept -> confirm, counter -> confirm, the responder timeout's automatic
 * rejects, the 5-offers-per-turn limit, the 3-answers-per-offer limit), the four development cards, the four
 * builds, bank trades at the listed rates, and a win that ends on the results.
 *
 * Seat 0 is us (ada). Seat 1 is bob, a second human played through server hooks, when a test needs one; the other
 * seats are bots, which answer offers at once.
 */
class MainPhaseViewModelTest {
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
    }

    @After
    fun tearDown() {
        client.close()
        server.shutdown()
    }

    // ---- player trades ----

    @Test
    fun offer_botAccepts_weConfirm() = runBlocking {
        val vm = begin()
        vm.rollTo()
        vm.hands(Hand(3, 0, 0, 0, 0), Hand(0, 0, 0, 2, 0), EMPTY, EMPTY)
        vm.idle { it.view?.myHand == Hand(3, 0, 0, 0, 0) }

        vm.openSheet(Sheet.OFFER)
        vm.proposeTrade() // nothing composed: not sent
        vm.adjustTrade(Side.GIVE, Resource.BRICK, 5) // capped at the 3 held
        vm.adjustTrade(Side.GIVE, Resource.BRICK, -2)
        vm.adjustTrade(Side.GET, Resource.GRAIN, 1)
        val composed = vm.idle { it.trade.get.isNotEmpty() }.trade
        assertEquals(TradeDraft(mapOf(Resource.BRICK to 1), mapOf(Resource.GRAIN to 1)), composed)
        vm.proposeTrade()

        // The bots answer at once: seat 1 holds the grain and accepts; the others reject.
        await(vm.command) { !it.busy }
        val offering = vm.synced()
        assertEquals(Mode.OFFERING, offering.table!!.mode)
        assertNull(offering.sheet)
        val replies = offering.view!!.pendingTrade!!.responses.associate { it.seat to it.response }
        assertEquals(mapOf(1 to ReplyState.ACCEPT, 2 to ReplyState.REJECT, 3 to ReplyState.REJECT), replies)
        assertEquals(setOf(1), offering.table!!.confirmable)
        assertEquals(TimerKind.TRADE_CONFIRM, offering.view.timer!!.kind)

        vm.confirmTrade(2) // a rejecting seat: not confirmable, not sent
        vm.confirmTrade(1)
        val done = vm.idle { it.table?.mode == Mode.MAIN && it.view?.pendingTrade == null }
        assertEquals(Hand(2, 0, 0, 1, 0), done.view!!.myHand)
        assertEquals(2, done.view.players[1].resourceCount)
        val traded = done.flash!!.lines.filterIsInstance<FlashLine.Traded>().single()
        assertEquals(FlashLine.Traded(0, 1, listOf(Resource.BRICK to 1), listOf(Resource.GRAIN to 1)), traded)
        assertNull(vm.command.value.error)
    }

    @Test
    fun counterOffer_isConfirmedOnItsOwnTerms() = runBlocking {
        val vm = begin(bob = true)
        vm.rollTo()
        server.withGame(number) { it.botsAccept = false }
        vm.hands(Hand(2, 0, 0, 0, 0), Hand(0, 0, 0, 3, 0), EMPTY, EMPTY)
        vm.idle { it.view?.myHand == Hand(2, 0, 0, 0, 0) }
        vm.propose(give = Resource.BRICK to 1, get = Resource.GRAIN to 1)

        val waiting = vm.idle { s -> s.view?.pendingTrade?.responses?.any { it.seat == 1 } == true }
        assertEquals(TimerKind.TRADE_RESPONSE, waiting.view!!.timer!!.kind)
        assertEquals(listOf(1), waiting.view.timer!!.seats)
        assertEquals(emptySet<Int>(), waiting.table!!.confirmable)

        // Bob wants both bricks for the grain; counters are written from our (the proposer's) side.
        val counter = RespondTrade.counter(give = ResourceCounts(brick = 2), get = ResourceCounts(grain = 1))
        server.withGame(number) { assertNull(it.apply(1, counter)) }
        vm.synced()
        val countered = vm.idle { it.table?.confirmable == setOf(1) }
        val reply = countered.view!!.pendingTrade!!.responses.first { it.seat == 1 }
        assertEquals(ReplyState.COUNTER, reply.response)
        val terms = countered.view.pendingTrade!!.termsOf(reply)
        assertEquals(ResourceCounts(brick = 2) to ResourceCounts(grain = 1), terms)

        vm.confirmTrade(1)
        val done = vm.idle { it.view?.pendingTrade == null && it.table?.mode == Mode.MAIN }
        assertEquals(Hand(0, 0, 0, 1, 0), done.view!!.myHand)
        assertEquals(4, done.view.players[1].resourceCount)
    }

    @Test
    fun responderTimeout_rejectsForThem_andAnAllRejectedOfferCloses() = runBlocking {
        val vm = begin(bob = true)
        vm.rollTo()
        server.withGame(number) { it.botsAccept = false }
        vm.hands(Hand(1, 0, 0, 0, 0), Hand(0, 0, 0, 1, 0), EMPTY, EMPTY)
        vm.idle { it.view?.myHand == Hand(1, 0, 0, 0, 0) }
        vm.propose(give = Resource.BRICK to 1, get = Resource.GRAIN to 1)
        vm.idle { it.table?.mode == Mode.OFFERING }

        server.withGame(number) { it.expireTradeResponses() }
        vm.synced()
        val closed = vm.idle { it.view?.pendingTrade == null && it.table?.mode == Mode.MAIN }
        assertTrue(closed.flash!!.lines.contains(FlashLine.OfferDeclined(0)))
        assertEquals(Hand(1, 0, 0, 0, 0), closed.view!!.myHand) // nothing moved
    }

    @Test
    fun fiveOffersPerTurn_thenTheOfferEntryCloses() = runBlocking {
        val vm = begin()
        vm.rollTo()
        vm.hands(Hand(1, 0, 0, 0, 0), EMPTY, EMPTY, EMPTY)
        vm.idle { it.view?.myHand == Hand(1, 0, 0, 0, 0) }
        repeat(FakeGame.PROPOSAL_LIMIT) { n ->
            // Nobody holds grain: every bot rejects and each offer closes by itself.
            vm.propose(give = Resource.BRICK to 1, get = Resource.GRAIN to 1)
            vm.idle { it.table?.mode == Mode.MAIN && it.view?.pendingTrade == null }
            assertEquals(n + 1, server.withGame(number) { it.proposalsMade })
        }
        val spent = vm.idle { !(it.view?.can(ActionType.PROPOSE_TRADE) ?: true) }
        assertFalse(spent.view!!.can(ActionType.PROPOSE_TRADE))
        vm.openSheet(Sheet.OFFER)
        assertNull(vm.state.value.sheet) // the view no longer allows composing an offer
        vm.proposeTrade()
        assertEquals(FakeGame.PROPOSAL_LIMIT, server.withGame(number) { it.proposalsMade })
    }

    @Test
    fun responder_hasThreeAnswers_andTheLastOneStands() = runBlocking {
        val vm = begin(bob = true)
        vm.rollTo()
        vm.endTurn()
        vm.idle { it.view?.currentSeat == 1 }
        server.withGame(number) { assertNull(it.apply(1, Roll)) }
        vm.synced()
        // Seat 2 (a bot) accepts too, so our reject never closes the offer.
        vm.hands(Hand(0, 0, 1, 0, 2), Hand(0, 0, 3, 0, 0), Hand(0, 0, 0, 0, 1), EMPTY)
        server.withGame(number) {
            assertNull(it.apply(1, ProposeTrade(ResourceCounts(wool = 2), ResourceCounts(ore = 1))))
        }
        vm.synced()

        val asked = vm.idle { it.table?.mode == Mode.RESPONDING }
        val offer = offerForMe(asked.view!!, FakeGame.REPLY_LIMIT)!!
        assertTrue(offer.canAccept)
        assertEquals(3, offer.repliesLeft)

        vm.acceptOffer()
        vm.idle { it.myReply()?.let { r -> r.response == ReplyState.ACCEPT && r.responsesUsed == 1 } == true }
        vm.rejectOffer()
        vm.idle { it.myReply()?.let { r -> r.response == ReplyState.REJECT && r.responsesUsed == 2 } == true }

        vm.openSheet(Sheet.COUNTER)
        // Pre-filled from the offer as we see it: we give the ore it asks for and get its wool.
        val prefilled = vm.idle { it.sheet == Sheet.COUNTER }.trade
        assertEquals(TradeDraft(mapOf(Resource.ORE to 1), mapOf(Resource.WOOL to 2)), prefilled)
        vm.adjustTrade(Side.GET, Resource.WOOL, 1)
        vm.submitCounter()
        val spent = vm.idle { it.myReply()?.responsesUsed == 3 }
        assertEquals(ReplyState.COUNTER, spent.myReply()!!.response)
        assertEquals(Mode.WAITING, spent.table!!.mode) // no answers left: respond_trade is gone
        assertEquals(0, offerForMe(spent.view!!, FakeGame.REPLY_LIMIT)!!.repliesLeft)
        vm.acceptOffer() // ignored
        assertEquals(ReplyState.COUNTER, vm.state.value.myReply()!!.response)

        // Bob takes our counter: 3 wool for 1 ore.
        server.withGame(number) { assertNull(it.apply(1, ConfirmTrade(0))) }
        val done = vm.idle { it.view?.myHand?.wool == 4 && it.view.pendingTrade == null }
        assertEquals(Hand(0, 0, 4, 0, 1), done.view!!.myHand)
    }

    // ---- development cards ----

    @Test
    fun knight_monopoly_roadBuilding_invention_oneATurn() = runBlocking {
        val vm = begin()
        server.withGame(number) {
            it.giveCards(0, DevCard.KNIGHT, DevCard.MONOPOLY, DevCard.ROAD_BUILDING, DevCard.INVENTION)
        }
        vm.synced()
        val held = vm.idle { it.view?.me?.devCards?.size == 4 }
        assertTrue(cardRows(held.view!!).all { it.playable })

        // Knight before the roll: the robber, then back to the roll.
        vm.playKnight()
        val robber = vm.idle { it.table?.mode == Mode.ROBBER }
        val (hex, victims) = (robber.table!!.pick as Pick.RobberHexes).victims.entries.first { it.value.isNotEmpty() }
        vm.select(Target.Hex(hex))
        vm.moveRobber(victims.first())
        val back = vm.idle { it.table?.mode == Mode.ROLL }
        assertEquals(1, back.view!!.me!!.knightsPlayed)
        assertEquals(hex, back.view.board.robberHex)
        val blocked = cardRows(back.view).first { it.card == DevCard.MONOPOLY }
        assertEquals(CardBlocker.ONE_PER_TURN, blocked.blocker)
        vm.nextTurn()

        // Monopoly on wool: every other seat hands theirs over.
        val before = vm.state.value.view!!.myHand!!.wool
        vm.hands(null, Hand(0, 0, 2, 0, 0), Hand(0, 0, 1, 0, 0), EMPTY)
        vm.idle { it.view?.players?.get(1)?.resourceCount == 2 }
        vm.openSheet(Sheet.MONOPOLY)
        vm.playMonopoly() // nothing picked: not sent
        vm.pickMonopoly(Resource.WOOL)
        vm.playMonopoly()
        val taken = vm.idle { it.view?.myHand?.wool == before + 3 }
        assertNull(taken.sheet)
        val played = taken.flash!!.lines.filterIsInstance<FlashLine.CardPlayed>().single()
        assertEquals(3, played.count)
        vm.nextTurn()

        // Road builder: two free roads through the same pick-and-confirm flow.
        val roads = vm.state.value.view!!.board.roads.count { it.seat == 0 }
        val hand = vm.state.value.view!!.myHand
        vm.playRoadBuilding()
        repeat(2) { n ->
            val free = vm.idle { it.table?.mode == Mode.ROAD_BUILDING && it.table.freeRoads == 2 - n }
            val pick = free.table!!.pick as Pick.Edges
            assertEquals(ActionType.BUILD_ROAD, pick.action)
            vm.select(Target.Edge(pick.ids.min()))
            vm.confirmPlacement()
        }
        val built = vm.idle { it.table?.mode == Mode.ROLL }
        assertEquals(roads + 2, built.view!!.board.roads.count { it.seat == 0 })
        assertEquals(hand, built.view.myHand) // free
        vm.nextTurn()

        // Invention: the same resource twice.
        val grain = vm.state.value.view!!.myHand!!.grain
        vm.openSheet(Sheet.INVENTION)
        vm.pickInvention(Resource.GRAIN)
        vm.pickInvention(Resource.GRAIN)
        assertEquals(listOf(Resource.GRAIN, Resource.GRAIN), vm.idle { it.invention.size == 2 }.invention)
        vm.playInvention()
        val invented = vm.idle { it.view?.myHand?.grain == grain + 2 }
        assertEquals(0, invented.view!!.me!!.devCards!!.size)
    }

    @Test
    fun aCardBoughtThisTurn_waitsForTheNextTurn() = runBlocking {
        val vm = begin()
        vm.rollTo()
        server.withGame(number) {
            it.devDeck.clear()
            it.devDeck.add(DevCard.KNIGHT)
        }
        vm.hands(Hand(0, 0, 1, 1, 1), null, null, null)
        vm.idle { it.view?.can(ActionType.BUY_DEV_CARD) == true }
        vm.buyDevCard()
        val bought = vm.idle { it.view?.me?.devCards?.size == 1 }
        val row = cardRows(bought.view!!).single()
        assertEquals(1, row.fresh)
        assertEquals(CardBlocker.BOUGHT_THIS_TURN, row.blocker)
        val card = buildOptions(bought.view, costs()).first { it.kind == BuildKind.DEV_CARD }
        assertEquals(Blocker.DECK_EMPTY, card.blocker)
        assertTrue(bought.flash!!.lines.contains(FlashLine.CardBought(0, DevCard.KNIGHT)))

        vm.nextTurn()
        val next = vm.state.value
        assertTrue(cardRows(next.view!!).single().playable)
    }

    // ---- building and the bank ----

    @Test
    fun buildRoadSettlementCity_andBuyACard() = runBlocking {
        val vm = begin()
        vm.rollTo()
        vm.hands(Hand(6, 6, 2, 4, 5), null, null, null)
        vm.idle { it.view?.myHand == Hand(6, 6, 2, 4, 5) }

        // A tool the view does not allow (no settlement spot yet) is never active.
        vm.chooseTool(BuildTool.SETTLEMENT)
        assertNull(vm.state.value.table!!.tool)

        var roads = vm.state.value.view!!.board.roads.count { it.seat == 0 }
        while (!vm.state.value.view!!.can(ActionType.BUILD_SETTLEMENT)) {
            vm.chooseTool(BuildTool.ROAD)
            val choosing = vm.idle { it.table?.tool == BuildTool.ROAD }
            vm.select(Target.Edge(roadTowardsASpot(choosing)))
            vm.confirmPlacement()
            roads++
            // Built, and the tool is put away.
            vm.idle { s -> s.view?.board?.roads?.count { it.seat == 0 } == roads && s.table?.tool == null }
            assertTrue("no settlement spot after two roads", roads <= 4)
        }

        vm.chooseTool(BuildTool.SETTLEMENT)
        val spot = (vm.idle { it.table?.tool == BuildTool.SETTLEMENT }.table!!.pick as Pick.Vertices).ids.min()
        vm.select(Target.Vertex(spot))
        vm.confirmPlacement()
        val settled = vm.idle { s -> s.view?.board?.buildings?.any { it.vertex == spot } == true }
        assertEquals(3, settled.view!!.me!!.publicVp)

        vm.chooseTool(BuildTool.CITY)
        val cityPick = vm.idle { it.table?.tool == BuildTool.CITY }.table!!.pick
        assertEquals(Pick.Vertices(ActionType.BUILD_CITY, cityTargets(settled)), cityPick)
        vm.select(Target.Vertex(spot))
        vm.confirmPlacement()
        val city = vm.idle { s ->
            s.view?.board?.buildings?.any { it.vertex == spot && it.kind == BuildingKind.CITY } == true
        }
        assertEquals(4, city.view!!.me!!.publicVp)
        assertEquals(3, city.view.me!!.piecesLeft.cities)

        vm.buyDevCard()
        vm.idle { it.view?.me?.devCards?.size == 1 }
        assertNull(vm.command.value.error)
    }

    @Test
    fun bankTrade_atTheListedRate_repeatsWithTheSameChoice() = runBlocking {
        val vm = begin()
        vm.rollTo()
        vm.hands(Hand(9, 0, 0, 0, 0), null, null, null)
        val ready = vm.idle { it.view?.myHand?.brick == 9 }
        val listed = ready.view!!.legalActions.first { it.type == ActionType.BANK_TRADE }.tradeRates!!
        val rates = bankRates(ready.view, ready.geometry!!.portCorners)
        // The derivation agrees with the server's numbers (it is what shows when bank_trade is not listed).
        assertEquals(Resources.map { listed.of(it) }, Resources.map { rates.getValue(it).cards })
        val rate = rates.getValue(Resource.BRICK).cards

        vm.openSheet(Sheet.BANK)
        vm.bankTrade() // nothing picked: not sent
        vm.pickBankGive(Resource.BRICK)
        vm.pickBankGet(Resource.ORE)
        vm.bankTrade()
        vm.idle { it.view?.myHand?.ore == 1 }
        vm.bankTrade()
        val twice = vm.idle { it.view?.myHand?.ore == 2 }
        assertEquals(9 - 2 * rate, twice.view!!.myHand!!.brick)
        assertEquals(Sheet.BANK, twice.sheet) // still open for more
        val line = twice.flash!!.lines.filterIsInstance<FlashLine.BankTraded>().single()
        assertEquals(FlashLine.BankTraded(0, listOf(Resource.BRICK to rate), Resource.ORE), line)
    }

    // ---- game over ----

    @Test
    fun aWinningBuy_endsTheGame_andTheResultsOutliveTheRoom() = runBlocking {
        val vm = begin()
        vm.rollTo()
        server.withGame(number) {
            it.giveCards(0, *Array(7) { DevCard.VICTORY_POINT }) // 2 settlements + 7 = 9 VP
            it.devDeck.clear()
            it.devDeck.add(DevCard.VICTORY_POINT)
        }
        vm.synced()
        vm.hands(Hand(0, 0, 1, 1, 1), null, null, null)
        vm.idle { it.view?.me?.vp == 9 && it.view.can(ActionType.BUY_DEV_CARD) }
        vm.buyDevCard()

        val rg = await(client.repo.roomGame) { it.finished != null }
        assertNull(rg.room) // the server closed the room right after game_over
        assertNull(rg.game)
        val finished = rg.finished!!
        val view = finished.feed.state.view
        assertEquals(Phase.GAME_OVER, view.phase)
        assertEquals(0, view.winnerSeat)
        assertEquals(0, finished.result!!.winnerSeat)
        assertEquals(GameEndReason.VICTORY, finished.result.reason)
        assertTrue(view.players.all { it.resources != null && it.vp != null }) // everything revealed
        val top = standings(view).first()
        assertEquals(0, top.seat)
        assertEquals(10, top.vp)
        assertEquals(8, top.vpCards)

        client.repo.dismissResults()
        assertNull(client.repo.roomGame.value.finished)
    }

    // ---- helpers ----

    /** Starts the game (bob joining first if asked), plays the whole draft, and opens the table at our roll. */
    private suspend fun begin(bob: Boolean = false): GameViewModel {
        if (bob) server.joinAs("bob", number)
        client.repo.startGame()
        await(client.repo.roomGame) { it.game != null }
        server.withGame(number) { it.completeSetup() }
        val vm = GameViewModel(client.repo, number)
        vm.idle { it.table?.mode == Mode.ROLL && it.geometry != null && it.rules != null }
        return vm
    }

    /** Rolls a non-seven and waits for the main phase. */
    private suspend fun GameViewModel.rollTo() {
        server.withGame(number) { it.nextDice.add(listOf(2, 3)) }
        roll()
        idle { it.table?.mode == Mode.MAIN }
    }

    /** Rolls, ends the turn, and waits until the bots hand the next turn back (at our roll). */
    private suspend fun GameViewModel.nextTurn() {
        if (state.value.table?.mode == Mode.ROLL) rollTo()
        val round = state.value.view!!.round
        endTurn()
        idle { it.table?.mode == Mode.ROLL && it.view?.round == round + 1 }
    }

    private suspend fun GameViewModel.propose(give: Pair<Resource, Int>, get: Pair<Resource, Int>) {
        openSheet(Sheet.OFFER)
        adjustTrade(Side.GIVE, give.first, give.second)
        adjustTrade(Side.GET, get.first, get.second)
        proposeTrade()
        await(command) { !it.busy }
        assertNull(command.value.error)
        synced() // the bots' answers follow the offer
    }

    /** Sets the hands of seats 0..3 ([null] keeps one), then waits until the table shows the result. */
    private suspend fun GameViewModel.hands(vararg hands: Hand?): GameUiState {
        server.withGame(number) { game -> hands.forEachIndexed { seat, hand -> hand?.let { game.setHand(seat, it) } } }
        return synced()
    }

    /**
     * Waits for the server's current version. Hooks push several versions back to back; acting on an older one
     * would be a (correct) 409 `version_conflict`.
     */
    private suspend fun GameViewModel.synced(): GameUiState {
        val version = server.withGame(number) { it.version }
        return idle { it.view?.version == version }
    }

    private fun GameUiState.myReply() = view?.pendingTrade?.responses?.firstOrNull { it.seat == 0 }

    private fun cityTargets(state: GameUiState): Set<Int> = state.view!!.board.buildings
        .filter { it.seat == 0 && it.kind == BuildingKind.SETTLEMENT }
        .map { it.vertex }
        .toSet()

    private fun costs() = FakeGame.island().rules.costs

    private fun roadTowardsASpot(state: GameUiState): Int =
        roadTowardsASpot(state.view!!, (state.table!!.pick as Pick.Edges).ids)

    /** Waits for a state matching [predicate] with no command in flight (the dock enables controls only then). */
    private suspend fun GameViewModel.idle(predicate: (GameUiState) -> Boolean): GameUiState {
        await(command) { !it.busy }
        return await(state) { predicate(it) }.also { await(command) { !it.busy } }
    }

    private companion object {
        val EMPTY = Hand(0, 0, 0, 0, 0)
    }
}
