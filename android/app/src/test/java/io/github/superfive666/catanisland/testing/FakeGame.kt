package io.github.superfive666.catanisland.testing

import io.github.superfive666.catanisland.data.net.Action
import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.BankTrade
import io.github.superfive666.catanisland.data.net.BoardState
import io.github.superfive666.catanisland.data.net.BuildCity
import io.github.superfive666.catanisland.data.net.BuildRoad
import io.github.superfive666.catanisland.data.net.BuildSettlement
import io.github.superfive666.catanisland.data.net.Building
import io.github.superfive666.catanisland.data.net.BuildingKind
import io.github.superfive666.catanisland.data.net.BuyDevCard
import io.github.superfive666.catanisland.data.net.CancelTrade
import io.github.superfive666.catanisland.data.net.ConfirmTrade
import io.github.superfive666.catanisland.data.net.DevCard
import io.github.superfive666.catanisland.data.net.Discard
import io.github.superfive666.catanisland.data.net.EndTurn
import io.github.superfive666.catanisland.data.net.ErrorCode
import io.github.superfive666.catanisland.data.net.EventType
import io.github.superfive666.catanisland.data.net.GameEvent
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Hand
import io.github.superfive666.catanisland.data.net.HeldDevCard
import io.github.superfive666.catanisland.data.net.Island
import io.github.superfive666.catanisland.data.net.LegalAction
import io.github.superfive666.catanisland.data.net.MoveRobber
import io.github.superfive666.catanisland.data.net.PendingTrade
import io.github.superfive666.catanisland.data.net.Phase
import io.github.superfive666.catanisland.data.net.Pieces
import io.github.superfive666.catanisland.data.net.PlaceRoad
import io.github.superfive666.catanisland.data.net.PlaceSettlement
import io.github.superfive666.catanisland.data.net.PlayInvention
import io.github.superfive666.catanisland.data.net.PlayKnight
import io.github.superfive666.catanisland.data.net.PlayMonopoly
import io.github.superfive666.catanisland.data.net.PlayRoadBuilding
import io.github.superfive666.catanisland.data.net.PlayerKind
import io.github.superfive666.catanisland.data.net.PlayerView
import io.github.superfive666.catanisland.data.net.PortType
import io.github.superfive666.catanisland.data.net.ProposeTrade
import io.github.superfive666.catanisland.data.net.ReplyState
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.ResourceCounts
import io.github.superfive666.catanisland.data.net.RespondTrade
import io.github.superfive666.catanisland.data.net.RoadPiece
import io.github.superfive666.catanisland.data.net.RobberTarget
import io.github.superfive666.catanisland.data.net.Roll
import io.github.superfive666.catanisland.data.net.Terrain
import io.github.superfive666.catanisland.data.net.Timer
import io.github.superfive666.catanisland.data.net.TimerKind
import io.github.superfive666.catanisland.data.net.TradeAnswer
import io.github.superfive666.catanisland.data.net.TradeRates
import io.github.superfive666.catanisland.data.net.TradeReply
import io.github.superfive666.catanisland.data.net.Wire
import io.github.superfive666.catanisland.data.net.WsGameState

/**
 * A scripted stand-in for the server's game, for client tests: snake-draft setup, rolls (dice from [nextDice], so
 * tests choose them), production, sevens with discards and the robber, building, development cards, bank and
 * player trades (with the per-turn offer limit, three answers per responder, and the server's responder timeout
 * as [expireTradeResponses]) and game over at 10 VP. Bot seats act at once after every change, so the game always
 * rests at a human decision; bots answer offers with accept when they hold the asked cards (if [botsAccept]),
 * else reject, and never propose. It is **not** the rules engine: it keeps just enough rules to produce
 * realistic, contract-shaped views (legal targets, timer, pending trade) in any sequence. Awards are not modelled.
 *
 * Every applied step bumps [version] and is reported to [onStep], which the fake server turns into pushes.
 */
class FakeGame(
    private val island: Island,
    private val names: List<String>,
    private val humans: Set<Int>,
    private val onStep: () -> Unit = {},
) {
    private val seats = names.size
    private val turnOrder = (0 until seats).toList()
    private val layout: BoardState = setupFixtureBoard()
    private val robberStart = layout.terrain.indexOf(Terrain.DESERT)

    var version = 1
        private set
    var phase = Phase.SETUP_SETTLEMENT
        private set
    var current = turnOrder[0]
        private set
    var winner: Int? = null
        private set
    private var round = 0
    private var robberHex = robberStart
    private val buildings = linkedMapOf<Int, Building>()
    private val roads = linkedMapOf<Int, Int>()
    private val hands = Array(seats) { IntArray(RESOURCES.size) }
    private val devCards = Array(seats) { mutableListOf<HeldDevCard>() }
    private val knights = IntArray(seats)
    private var setupStep = 0
    private var lastSettlement = -1
    private var lastDice: List<Int>? = null
    private var discardPending: MutableSet<Int> = sortedSetOf()
    private var events: List<GameEvent> = emptyList()
    private var devPlayed = false
    private var freeRoads = 0
    private var resumePhase = Phase.MAIN
    private var trade: Trade? = null

    /** Offers made by the current player this turn (GAME-RULES §6.2: at most 5). */
    var proposalsMade = 0
        private set

    /** Dice for the next human rolls, in order; bots always roll [BOT_DICE]. */
    val nextDice = ArrayDeque<List<Int>>()

    /** Dice for the next bot rolls, in order; [BOT_DICE] once empty. */
    val nextBotDice = ArrayDeque<List<Int>>()

    /** The development deck, front first (tests may replace it). */
    val devDeck = ArrayDeque(DEFAULT_DECK)

    /** Bots accept an offer when they hold what it asks for; false: they always reject. */
    var botsAccept = true

    private val autoPlayed = mutableSetOf<Int>()

    private val snake = turnOrder + turnOrder.reversed()

    init {
        runBots()
    }

    // ---- test hooks ----

    /** Gives [seat] [hand] (test setup, e.g. more than 7 cards before a seven). */
    fun setHand(seat: Int, hand: Hand) {
        hands[seat] = intArrayOf(hand.brick, hand.lumber, hand.wool, hand.grain, hand.ore)
        step(emptyList())
    }

    /** Moves cards of [resource] from the supply into [seat]'s hand until the supply holds only [left]. */
    fun drainSupply(resource: Resource, left: Int, seat: Int) {
        hands[seat][resource.ordinal] += (supply(resource.ordinal) - left).coerceAtLeast(0)
        step(emptyList())
    }

    /** What each seat would earn on a roll of [total] before the shortage rule (per resource, canonical order). */
    fun earnedOn(total: Int): List<List<Int>> = earned(total).map { it.toList() }

    /** Plays the whole snake draft for every seat, humans included (first legal spot each), up to turn 1's roll. */
    fun completeSetup() {
        while (phase == Phase.SETUP_SETTLEMENT || phase == Phase.SETUP_ROAD) {
            val legal = legalFor(current).first()
            applyLegal(current, botAction(current, legal))
        }
        runBots()
    }

    /** Gives [seat] development [cards], playable this turn (bought on an earlier one). */
    fun giveCards(seat: Int, vararg cards: DevCard) {
        cards.forEach { devCards[seat] += HeldDevCard(it, boughtThisTurn = false) }
        step(emptyList())
    }

    /** The server's responder timer ran out: every human still pending answers reject (GAME-RULES §6.2). */
    fun expireTradeResponses() {
        val t = trade ?: return
        val expired = t.replies.filter { it.state == ReplyState.PENDING && it.seat in humans }
        expired.forEach { it.state = ReplyState.REJECT }
        val answered = expired.map { GameEvent(EventType.TRADE_RESPONDED, seat = it.seat, reason = "reject") }
        step(answered + closeIfAllRejected())
        runBots()
    }

    /** The server plays [seat]'s decision for it (a timeout): marks it `auto_played`, then applies [action]. */
    fun autoPlay(seat: Int, action: Action): ErrorCode? {
        autoPlayed += seat
        step(listOf(GameEvent(EventType.AUTO_PLAYED, seat = seat)))
        return apply(seat, action)
    }

    /** Applies [action] from [seat]; returns an error code or null. */
    fun apply(seat: Int, action: Action): ErrorCode? {
        if (legalFor(seat).none { it.type == typeOf(action) }) return ErrorCode.NOT_YOUR_TURN
        val error = applyLegal(seat, action)
        if (error == null) {
            checkWin()
            runBots()
        }
        return error
    }

    /** The full `game.state` for [seat]. */
    fun stateFor(seat: Int): WsGameState = WsGameState(version, NOW, viewFor(seat), events)

    // ---- rules (just enough) ----

    private fun applyLegal(seat: Int, action: Action): ErrorCode? = when (action) {
        is PlaceSettlement -> placeSettlement(seat, action.vertex)
        is PlaceRoad -> placeRoad(seat, action.edge)
        Roll -> roll(seat, (if (seat in humans) nextDice else nextBotDice).removeFirstOrNull() ?: diceFor(seat))
        is Discard -> discard(seat, action.cards)
        is MoveRobber -> moveRobber(seat, action.hex, action.victim)
        EndTurn -> endTurn()
        is BuildRoad -> buildRoad(seat, action.edge)
        is BuildSettlement -> buildSettlement(seat, action.vertex)
        is BuildCity -> buildCity(seat, action.vertex)
        BuyDevCard -> buyDevCard(seat)
        PlayKnight -> playKnight(seat)
        PlayRoadBuilding -> playRoadBuilding(seat)
        is PlayMonopoly -> playMonopoly(seat, action.resource)
        is PlayInvention -> playInvention(seat, action.a, action.b)
        is BankTrade -> bankTrade(seat, action.give, action.get)
        is ProposeTrade -> propose(seat, action.give, action.get)
        is RespondTrade -> respond(seat, action)
        is ConfirmTrade -> confirm(action.seat)
        CancelTrade -> cancel(seat)
    }

    private fun placeSettlement(seat: Int, vertex: Int): ErrorCode? {
        if (vertex !in freeVertices()) return ErrorCode.INVALID_PLACEMENT
        buildings[vertex] = Building(vertex, seat, BuildingKind.SETTLEMENT)
        lastSettlement = vertex
        val produced = mutableListOf<GameEvent>()
        if (setupStep >= seats) {
            island.vertices[vertex].hexes.mapNotNull { resourceOf(it) }.forEach { hands[seat][it.ordinal]++ }
            produced += GameEvent(EventType.SETUP_RESOURCES, seat = seat)
        }
        phase = Phase.SETUP_ROAD
        step(listOf(GameEvent(EventType.SETTLEMENT_PLACED, seat = seat, vertex = vertex)) + produced)
        return null
    }

    private fun placeRoad(seat: Int, edge: Int): ErrorCode? {
        if (edge !in setupEdges()) return ErrorCode.INVALID_PLACEMENT
        roads[edge] = seat
        setupStep++
        if (setupStep == snake.size) {
            phase = Phase.PRE_ROLL
            round = 1
            current = turnOrder[0]
        } else {
            phase = Phase.SETUP_SETTLEMENT
            current = snake[setupStep]
        }
        step(listOf(GameEvent(EventType.ROAD_PLACED, seat = seat, edge = edge)))
        return null
    }

    private fun roll(seat: Int, dice: List<Int>): ErrorCode? {
        lastDice = dice
        val rolled = GameEvent(EventType.DICE_ROLLED, seat = seat, dice = dice)
        if (dice.sum() == SEVEN) {
            discardPending = (0 until seats).filter { hands[it].sum() > DISCARD_ABOVE }.toSortedSet()
            resumePhase = Phase.MAIN
            phase = if (discardPending.isEmpty()) Phase.MOVE_ROBBER else Phase.DISCARD
            step(listOf(rolled))
            return null
        }
        phase = Phase.MAIN
        step(listOf(rolled) + produce(dice.sum()))
        return null
    }

    private fun diceFor(seat: Int): List<Int> = if (seat in humans) HUMAN_DICE else BOT_DICE

    private fun earned(total: Int): Array<IntArray> {
        val earned = Array(seats) { IntArray(RESOURCES.size) }
        layout.tokens.forEachIndexed { hex, token ->
            val resource = resourceOf(hex)
            if (token != total || hex == robberHex || resource == null) return@forEachIndexed
            island.hexes[hex].vertices.mapNotNull { buildings[it] }.forEach { b ->
                earned[b.seat][resource.ordinal] += if (b.kind == BuildingKind.CITY) 2 else 1
            }
        }
        return earned
    }

    /** GAME-RULES §4 with the shortage rule per resource; shortage events first, like the server. */
    private fun produce(total: Int): List<GameEvent> {
        val earned = earned(total)
        val shortages = RESOURCES.indices.mapNotNull { r ->
            val sum = earned.sumOf { it[r] }
            val earners = earned.count { it[r] > 0 }
            when {
                sum <= supply(r) -> null
                earners == 1 -> {
                    earned.forEach { it[r] = minOf(it[r], supply(r)) }
                    null
                }
                else -> {
                    earned.forEach { it[r] = 0 }
                    GameEvent(EventType.PRODUCED, resource = RESOURCES[r], reason = "shortage")
                }
            }
        }
        return shortages + (0 until seats).filter { earned[it].sum() > 0 }.map { seat ->
            earned[seat].forEachIndexed { r, n -> hands[seat][r] += n }
            GameEvent(EventType.PRODUCED, seat = seat, cards = counts(earned[seat]))
        }
    }

    private fun discard(seat: Int, cards: ResourceCounts): ErrorCode? {
        val count = cards.entries().sumOf { it.second }
        if (count != hands[seat].sum() / 2) return ErrorCode.INVALID_DISCARD
        if (cards.entries().any { (r, n) -> hands[seat][r.ordinal] < n }) return ErrorCode.INVALID_DISCARD
        cards.entries().forEach { (r, n) -> hands[seat][r.ordinal] -= n }
        discardPending.remove(seat)
        if (discardPending.isEmpty()) phase = Phase.MOVE_ROBBER
        step(listOf(GameEvent(EventType.DISCARDED, seat = seat, cards = cards)))
        return null
    }

    private fun moveRobber(seat: Int, hex: Int, victim: Int): ErrorCode? {
        val target = robberTargets().firstOrNull { it.hex == hex } ?: return ErrorCode.INVALID_ROBBER_HEX
        if (if (target.victims.isEmpty()) victim != -1 else victim !in target.victims) return ErrorCode.INVALID_VICTIM
        robberHex = hex
        val moved = mutableListOf(GameEvent(EventType.ROBBER_MOVED, seat = seat, hex = hex))
        val taken = if (victim >= 0) hands[victim].indexOfFirst { it > 0 } else -1
        if (taken >= 0) {
            // The server picks the card; this fake takes the first held one in canonical order.
            hands[victim][taken]--
            hands[seat][taken]++
            moved += GameEvent(EventType.STOLEN, seat = victim, toSeat = seat, resource = RESOURCES[taken], count = 1)
        }
        phase = resumePhase
        step(moved)
        return null
    }

    private fun endTurn(): ErrorCode? {
        val next = (turnOrder.indexOf(current) + 1) % seats
        if (next == 0) round++
        devCards[current].replaceAll { it.copy(boughtThisTurn = false) }
        current = turnOrder[next]
        phase = Phase.PRE_ROLL
        devPlayed = false
        proposalsMade = 0
        step(listOf(GameEvent(EventType.TURN_STARTED, seat = current, count = round)))
        return null
    }

    // ---- building ----

    private fun buildRoad(seat: Int, edge: Int): ErrorCode? {
        if (edge !in roadEdges(seat)) return ErrorCode.INVALID_PLACEMENT
        if (phase != Phase.ROAD_BUILDING) pay(seat, COST_ROAD)
        roads[edge] = seat
        if (phase == Phase.ROAD_BUILDING) {
            freeRoads--
            if (freeRoads == 0 || piecesLeft(seat).roads == 0 || roadEdges(seat).isEmpty()) phase = resumePhase
        }
        step(listOf(GameEvent(EventType.ROAD_BUILT, seat = seat, edge = edge)))
        return null
    }

    private fun buildSettlement(seat: Int, vertex: Int): ErrorCode? {
        if (vertex !in settleVertices(seat)) return ErrorCode.INVALID_PLACEMENT
        pay(seat, COST_SETTLEMENT)
        buildings[vertex] = Building(vertex, seat, BuildingKind.SETTLEMENT)
        step(listOf(GameEvent(EventType.SETTLEMENT_BUILT, seat = seat, vertex = vertex)))
        return null
    }

    private fun buildCity(seat: Int, vertex: Int): ErrorCode? {
        if (vertex !in cityVertices(seat)) return ErrorCode.INVALID_PLACEMENT
        pay(seat, COST_CITY)
        buildings[vertex] = Building(vertex, seat, BuildingKind.CITY)
        step(listOf(GameEvent(EventType.CITY_BUILT, seat = seat, vertex = vertex)))
        return null
    }

    private fun buyDevCard(seat: Int): ErrorCode? {
        val card = devDeck.removeFirstOrNull() ?: return ErrorCode.DECK_EMPTY
        pay(seat, COST_DEV)
        devCards[seat] += HeldDevCard(card, boughtThisTurn = true)
        step(listOf(GameEvent(EventType.DEV_CARD_BOUGHT, seat = seat, card = card)))
        return null
    }

    private fun pay(seat: Int, cost: IntArray) = cost.forEachIndexed { r, n -> hands[seat][r] -= n }

    // ---- development cards ----

    private fun takeCard(seat: Int, card: DevCard) {
        devCards[seat].remove(devCards[seat].first { it.card == card && !it.boughtThisTurn })
        devPlayed = true
    }

    private fun playKnight(seat: Int): ErrorCode? {
        takeCard(seat, DevCard.KNIGHT)
        knights[seat]++
        resumePhase = phase
        phase = Phase.MOVE_ROBBER
        step(listOf(GameEvent(EventType.KNIGHT_PLAYED, seat = seat, count = knights[seat])))
        return null
    }

    private fun playRoadBuilding(seat: Int): ErrorCode? {
        takeCard(seat, DevCard.ROAD_BUILDING)
        resumePhase = phase
        freeRoads = minOf(2, piecesLeft(seat).roads)
        phase = if (freeRoads > 0 && roadEdges(seat).isNotEmpty()) Phase.ROAD_BUILDING else resumePhase
        step(listOf(GameEvent(EventType.ROAD_BUILDING_PLAYED, seat = seat)))
        return null
    }

    private fun playMonopoly(seat: Int, resource: Resource): ErrorCode? {
        takeCard(seat, DevCard.MONOPOLY)
        var taken = 0
        (0 until seats).filter { it != seat }.forEach { other ->
            taken += hands[other][resource.ordinal]
            hands[other][resource.ordinal] = 0
        }
        hands[seat][resource.ordinal] += taken
        step(listOf(GameEvent(EventType.MONOPOLY_PLAYED, seat = seat, resource = resource, count = taken)))
        return null
    }

    private fun playInvention(seat: Int, a: Resource, b: Resource): ErrorCode? {
        val want = IntArray(RESOURCES.size).also {
            it[a.ordinal]++
            it[b.ordinal]++
        }
        if (want.indices.any { want[it] > supply(it) }) return ErrorCode.SUPPLY_EMPTY
        takeCard(seat, DevCard.INVENTION)
        want.forEachIndexed { r, n -> hands[seat][r] += n }
        step(listOf(GameEvent(EventType.INVENTION_PLAYED, seat = seat, cards = counts(want))))
        return null
    }

    // ---- trades ----

    private fun bankTrade(seat: Int, give: Resource, get: Resource): ErrorCode? {
        if (give == get) return ErrorCode.ILLEGAL_ACTION
        val rate = rateOf(seat, give)
        if (hands[seat][give.ordinal] < rate) return ErrorCode.INSUFFICIENT_RESOURCES
        if (supply(get.ordinal) == 0) return ErrorCode.SUPPLY_EMPTY
        hands[seat][give.ordinal] -= rate
        hands[seat][get.ordinal]++
        val paid = ResourceCounts.of(mapOf(give to rate))
        step(listOf(GameEvent(EventType.BANK_TRADED, seat = seat, cards = paid, resource = get, count = 1)))
        return null
    }

    private fun propose(seat: Int, give: ResourceCounts, get: ResourceCounts): ErrorCode? {
        if (!validTerms(give, get)) return ErrorCode.INVALID_TRADE
        if (!covers(seat, give)) return ErrorCode.INSUFFICIENT_RESOURCES
        if (proposalsMade >= PROPOSAL_LIMIT) return ErrorCode.TRADE_LIMIT
        proposalsMade++
        val others = (1 until seats).map { turnOrder[(turnOrder.indexOf(seat) + it) % seats] }
        trade = Trade(seat, give, get, others.map { Reply(it) })
        step(listOf(GameEvent(EventType.TRADE_PROPOSED, seat = seat, cards = give)))
        return null
    }

    private fun respond(seat: Int, answer: RespondTrade): ErrorCode? {
        val t = trade ?: return ErrorCode.ILLEGAL_ACTION
        val reply = t.replies.first { it.seat == seat }
        if (reply.used >= REPLY_LIMIT) return ErrorCode.TRADE_LIMIT
        when (answer.response) {
            TradeAnswer.ACCEPT -> if (!covers(seat, t.get)) return ErrorCode.INSUFFICIENT_RESOURCES
            TradeAnswer.COUNTER -> {
                val give = answer.give ?: return ErrorCode.INVALID_TRADE
                val get = answer.get ?: return ErrorCode.INVALID_TRADE
                if (!validTerms(give, get)) return ErrorCode.INVALID_TRADE
                if (!covers(seat, get)) return ErrorCode.INSUFFICIENT_RESOURCES
            }
            else -> Unit
        }
        reply.used++
        reply.state = when (answer.response) {
            TradeAnswer.ACCEPT -> ReplyState.ACCEPT
            TradeAnswer.COUNTER -> ReplyState.COUNTER
            else -> ReplyState.REJECT
        }
        reply.give = answer.give
        reply.get = answer.get
        val responded = GameEvent(EventType.TRADE_RESPONDED, seat = seat, reason = answer.response.wire)
        step(listOf(responded) + closeIfAllRejected())
        return null
    }

    private fun closeIfAllRejected(): List<GameEvent> {
        val t = trade ?: return emptyList()
        if (t.replies.any { it.state != ReplyState.REJECT }) return emptyList()
        trade = null
        return listOf(GameEvent(EventType.TRADE_CLOSED, seat = t.from, reason = "all_rejected"))
    }

    private fun confirm(with: Int): ErrorCode? {
        val t = trade ?: return ErrorCode.ILLEGAL_ACTION
        val (give, get) = t.termsOf(with) ?: return ErrorCode.ILLEGAL_ACTION
        if (!covers(t.from, give) || !covers(with, get)) return ErrorCode.INSUFFICIENT_RESOURCES
        give.entries().forEach { (r, n) -> move(t.from, with, r, n) }
        get.entries().forEach { (r, n) -> move(with, t.from, r, n) }
        trade = null
        step(
            listOf(
                GameEvent(EventType.TRADE_CONFIRMED, seat = t.from, toSeat = with, cards = give),
                GameEvent(EventType.TRADE_CONFIRMED, seat = with, toSeat = t.from, cards = get),
            ),
        )
        return null
    }

    private fun cancel(seat: Int): ErrorCode? {
        trade = null
        step(listOf(GameEvent(EventType.TRADE_CANCELLED, seat = seat)))
        return null
    }

    private fun move(from: Int, to: Int, r: Resource, n: Int) {
        hands[from][r.ordinal] -= n
        hands[to][r.ordinal] += n
    }

    private fun covers(seat: Int, cards: ResourceCounts) = cards.entries().all { (r, n) -> hands[seat][r.ordinal] >= n }

    private fun validTerms(give: ResourceCounts, get: ResourceCounts): Boolean = give.isValid() &&
        get.isValid() &&
        give.entries().none { (r, _) -> get.entries().any { it.first == r } }

    // ---- game end ----

    private fun checkWin() {
        if (phase == Phase.GAME_OVER || phase == Phase.SETUP_SETTLEMENT || phase == Phase.SETUP_ROAD) return
        if (vpOf(current) < WIN_VP) return
        winner = current
        phase = Phase.GAME_OVER
        trade = null
        step(listOf(GameEvent(EventType.GAME_OVER, seat = current, reason = "victory")))
    }

    private fun vpOf(seat: Int): Int = publicVp(seat) + devCards[seat].count { it.card == DevCard.VICTORY_POINT }

    private fun publicVp(seat: Int): Int =
        buildings.values.filter { it.seat == seat }.map { if (it.kind == BuildingKind.CITY) 2 else 1 }.sum()

    // ---- bots ----

    /** Bots (and nobody else) act until a human decision is due. */
    private fun runBots() {
        repeat(MAX_BOT_STEPS) {
            val bot = (0 until seats).firstOrNull { it !in humans && botDue(it) } ?: return
            val legal = legalFor(bot).first()
            applyLegal(bot, botAction(bot, legal))
            checkWin()
        }
        error("bots did not settle")
    }

    /** A bot has a decision to make: anything legal, except re-answering an offer it already answered. */
    private fun botDue(seat: Int): Boolean {
        val legal = legalFor(seat)
        if (legal.isEmpty()) return false
        if (legal.first().type == ActionType.RESPOND_TRADE) {
            return trade?.replies?.first { it.seat == seat }?.state == ReplyState.PENDING
        }
        return true
    }

    private fun botAction(seat: Int, legal: LegalAction): Action = when (legal.type) {
        ActionType.PLACE_SETTLEMENT -> PlaceSettlement(legal.vertices!!.first())
        ActionType.PLACE_ROAD -> PlaceRoad(legal.edges!!.first())
        ActionType.ROLL -> Roll
        ActionType.DISCARD -> Discard(botDiscard(seat, legal.discardCount!!))
        ActionType.MOVE_ROBBER -> legal.robberTargets!!.first().let {
            MoveRobber(it.hex, it.victims.firstOrNull() ?: -1)
        }
        ActionType.RESPOND_TRADE -> if (botsAccept &&
            covers(seat, trade!!.get)
        ) {
            RespondTrade.Accept
        } else {
            RespondTrade.Reject
        }
        ActionType.CANCEL_TRADE, ActionType.CONFIRM_TRADE -> CancelTrade
        ActionType.BUILD_ROAD -> BuildRoad(legal.edges!!.first())
        else -> EndTurn
    }

    private fun botDiscard(seat: Int, count: Int): ResourceCounts {
        val left = hands[seat].copyOf()
        val out = IntArray(RESOURCES.size)
        repeat(count) {
            val r = left.indices.maxBy { left[it] }
            left[r]--
            out[r]++
        }
        return counts(out)
    }

    // ---- legal actions ----

    private fun legalFor(seat: Int): List<LegalAction> {
        if (phase == Phase.GAME_OVER) return emptyList()
        if (phase == Phase.DISCARD) {
            return if (seat in discardPending) {
                listOf(LegalAction(ActionType.DISCARD, discardCount = hands[seat].sum() / 2))
            } else {
                emptyList()
            }
        }
        trade?.let { return tradeLegal(it, seat) }
        if (seat != current) return emptyList()
        return when (phase) {
            Phase.SETUP_SETTLEMENT -> listOf(LegalAction(ActionType.PLACE_SETTLEMENT, vertices = freeVertices()))
            Phase.SETUP_ROAD -> listOf(LegalAction(ActionType.PLACE_ROAD, edges = setupEdges()))
            Phase.PRE_ROLL -> listOf(LegalAction(ActionType.ROLL)) + devLegal(seat)
            Phase.MOVE_ROBBER -> listOf(LegalAction(ActionType.MOVE_ROBBER, robberTargets = robberTargets()))
            Phase.ROAD_BUILDING -> listOf(LegalAction(ActionType.BUILD_ROAD, edges = roadEdges(seat)))
            Phase.MAIN -> mainLegal(seat)
            else -> emptyList()
        }
    }

    private fun tradeLegal(t: Trade, seat: Int): List<LegalAction> {
        if (seat == t.from) {
            val ok = t.replies.map { it.seat }.filter { s ->
                t.termsOf(s)?.let { (give, get) -> covers(t.from, give) && covers(s, get) } == true
            }
            val confirm = ok.takeIf { it.isNotEmpty() }?.let { LegalAction(ActionType.CONFIRM_TRADE, seats = it) }
            return listOfNotNull(confirm, LegalAction(ActionType.CANCEL_TRADE))
        }
        val reply = t.replies.firstOrNull { it.seat == seat } ?: return emptyList()
        return if (reply.used < REPLY_LIMIT) listOf(LegalAction(ActionType.RESPOND_TRADE)) else emptyList()
    }

    private fun mainLegal(seat: Int): List<LegalAction> {
        val out = mutableListOf<LegalAction>()
        val pieces = piecesLeft(seat)
        if (pieces.roads > 0 && affords(seat, COST_ROAD)) {
            roadEdges(seat).takeIf { it.isNotEmpty() }?.let { out += LegalAction(ActionType.BUILD_ROAD, edges = it) }
        }
        if (pieces.settlements > 0 && affords(seat, COST_SETTLEMENT)) {
            settleVertices(seat).takeIf { it.isNotEmpty() }?.let {
                out += LegalAction(ActionType.BUILD_SETTLEMENT, vertices = it)
            }
        }
        if (pieces.cities > 0 && affords(seat, COST_CITY)) {
            cityVertices(seat).takeIf { it.isNotEmpty() }?.let {
                out +=
                    LegalAction(ActionType.BUILD_CITY, vertices = it)
            }
        }
        if (devDeck.isNotEmpty() && affords(seat, COST_DEV)) out += LegalAction(ActionType.BUY_DEV_CARD)
        out += devLegal(seat)
        val rates = RESOURCES.map { rateOf(seat, it) }
        val bankPossible = RESOURCES.indices.any { i ->
            hands[seat][i] >= rates[i] && RESOURCES.indices.any { k -> k != i && supply(k) > 0 }
        }
        if (bankPossible) {
            out += LegalAction(
                ActionType.BANK_TRADE,
                tradeRates = TradeRates(rates[0], rates[1], rates[2], rates[3], rates[4]),
            )
        }
        if (hands[seat].sum() > 0 && proposalsMade < PROPOSAL_LIMIT) out += LegalAction(ActionType.PROPOSE_TRADE)
        out += LegalAction(ActionType.END_TURN)
        return out
    }

    private fun devLegal(seat: Int): List<LegalAction> {
        if (devPlayed) return emptyList()
        val ready = devCards[seat].filter { !it.boughtThisTurn }.map { it.card }.toSet()
        return listOfNotNull(
            LegalAction(ActionType.PLAY_KNIGHT).takeIf { DevCard.KNIGHT in ready },
            LegalAction(ActionType.PLAY_MONOPOLY).takeIf { DevCard.MONOPOLY in ready },
            LegalAction(ActionType.PLAY_ROAD_BUILDING).takeIf {
                DevCard.ROAD_BUILDING in ready && piecesLeft(seat).roads > 0 && roadEdges(seat).isNotEmpty()
            },
            LegalAction(ActionType.PLAY_INVENTION).takeIf { DevCard.INVENTION in ready },
        )
    }

    private fun affords(seat: Int, cost: IntArray) = cost.indices.all { hands[seat][it] >= cost[it] }

    private fun freeVertices(): List<Int> = island.vertices.filter { v ->
        v.id !in buildings && v.vertices.none { it in buildings }
    }.map { it.id }

    private fun setupEdges(): List<Int> = island.vertices[lastSettlement].edges.filter { it !in roads }.sorted()

    /** Empty edges with an end at my building, or at my road's corner that holds no opponent building. */
    private fun roadEdges(seat: Int): List<Int> = island.edges.filter { e ->
        e.id !in roads &&
            e.vertices.any { v ->
                val b = buildings[v]
                b?.seat == seat || (b == null && island.vertices[v].edges.any { roads[it] == seat })
            }
    }.map { it.id }

    private fun settleVertices(seat: Int): List<Int> = freeVertices().filter { v ->
        island.vertices[v].edges.any { roads[it] == seat }
    }

    private fun cityVertices(seat: Int): List<Int> =
        buildings.values.filter { it.seat == seat && it.kind == BuildingKind.SETTLEMENT }.map { it.vertex }

    private fun rateOf(seat: Int, give: Resource): Int {
        var rate = DEFAULT_RATE
        island.portSlots.forEach { slot ->
            val owned = island.edges[slot.edge].vertices.any { buildings[it]?.seat == seat }
            if (!owned) return@forEach
            when (layout.ports[slot.id]) {
                PortType.GENERIC -> rate = minOf(rate, GENERIC_RATE)
                portOf(give) -> return PORT_RATE
                else -> Unit
            }
        }
        return rate
    }

    private fun robberTargets(): List<RobberTarget> = island.hexes.filter { it.id != robberHex }.map { hex ->
        val victims = hex.vertices.mapNotNull { buildings[it]?.seat }.filter { it != current }.distinct().sorted()
        RobberTarget(hex.id, victims)
    }

    private fun piecesLeft(seat: Int): Pieces {
        val mine = buildings.values.filter { it.seat == seat }
        return Pieces(
            roads = ROADS - roads.values.count { it == seat },
            settlements = SETTLEMENTS - mine.count { it.kind == BuildingKind.SETTLEMENT },
            cities = CITIES - mine.count { it.kind == BuildingKind.CITY },
        )
    }

    private fun supply(r: Int): Int = SUPPLY - hands.sumOf { it[r] }

    // ---- views ----

    private fun viewFor(seat: Int): GameView = GameView(
        version = version,
        you = seat,
        phase = phase,
        round = round,
        maxRounds = MAX_ROUNDS,
        currentSeat = current,
        turnOrder = turnOrder,
        board = layout.copy(
            robberHex = robberHex,
            buildings = buildings.values.sortedBy { it.vertex },
            roads = roads.map { (e, s) -> RoadPiece(e, s) }.sortedBy { it.edge },
        ),
        players = (0 until seats).map { player(it, seat) },
        supply = RESOURCES.indices.map(::supply).let { Hand(it[0], it[1], it[2], it[3], it[4]) },
        devDeckSize = devDeck.size,
        lastDice = lastDice,
        discardPending = discardPending.toList().takeIf { phase == Phase.DISCARD },
        freeRoads = freeRoads.takeIf { phase == Phase.ROAD_BUILDING },
        winnerSeat = winner,
        pendingTrade = trade?.toWire(),
        timer = timer(),
        legalActions = legalFor(seat),
    )

    private fun player(p: Int, viewer: Int): PlayerView {
        val open = p == viewer || phase == Phase.GAME_OVER
        return PlayerView(
            seat = p,
            name = names[p],
            kind = if (p in humans) PlayerKind.HUMAN else PlayerKind.BOT,
            autoPlayed = p in autoPlayed,
            resourceCount = hands[p].sum(),
            resources = if (open) hands[p].let { Hand(it[0], it[1], it[2], it[3], it[4]) } else null,
            devCardCount = devCards[p].size,
            devCards = if (open) devCards[p].toList() else null,
            knightsPlayed = knights[p],
            publicVp = publicVp(p),
            vp = if (open) vpOf(p) else null,
            routeLength = roads.values.count { it == p },
            piecesLeft = piecesLeft(p),
        )
    }

    private fun timer(): Timer? {
        val t = trade
        val (kind, waiting) = when {
            phase == Phase.GAME_OVER -> return null
            t != null -> t.replies.filter { it.state == ReplyState.PENDING }.map { it.seat }.let { pending ->
                if (pending.isEmpty()) {
                    TimerKind.TRADE_CONFIRM to listOf(t.from)
                } else {
                    TimerKind.TRADE_RESPONSE to
                        pending
                }
            }
            phase == Phase.SETUP_SETTLEMENT || phase == Phase.SETUP_ROAD -> TimerKind.SETUP to listOf(current)
            phase == Phase.DISCARD -> TimerKind.DISCARD to discardPending.toList()
            phase == Phase.MOVE_ROBBER -> TimerKind.ROBBER to listOf(current)
            else -> TimerKind.TURN to listOf(current)
        }
        return Timer(kind, waiting, DEADLINE)
    }

    private fun step(newEvents: List<GameEvent>) {
        version++
        events = newEvents
        onStep()
    }

    private fun resourceOf(hex: Int): Resource? = when (layout.terrain[hex]) {
        Terrain.HILLS -> Resource.BRICK
        Terrain.FOREST -> Resource.LUMBER
        Terrain.PASTURE -> Resource.WOOL
        Terrain.FIELDS -> Resource.GRAIN
        Terrain.MOUNTAINS -> Resource.ORE
        else -> null
    }

    private fun typeOf(action: Action): ActionType = when (action) {
        is PlaceSettlement -> ActionType.PLACE_SETTLEMENT
        is PlaceRoad -> ActionType.PLACE_ROAD
        Roll -> ActionType.ROLL
        is Discard -> ActionType.DISCARD
        is MoveRobber -> ActionType.MOVE_ROBBER
        EndTurn -> ActionType.END_TURN
        is BuildRoad -> ActionType.BUILD_ROAD
        is BuildSettlement -> ActionType.BUILD_SETTLEMENT
        is BuildCity -> ActionType.BUILD_CITY
        BuyDevCard -> ActionType.BUY_DEV_CARD
        PlayKnight -> ActionType.PLAY_KNIGHT
        PlayRoadBuilding -> ActionType.PLAY_ROAD_BUILDING
        is PlayMonopoly -> ActionType.PLAY_MONOPOLY
        is PlayInvention -> ActionType.PLAY_INVENTION
        is BankTrade -> ActionType.BANK_TRADE
        is ProposeTrade -> ActionType.PROPOSE_TRADE
        is RespondTrade -> ActionType.RESPOND_TRADE
        is ConfirmTrade -> ActionType.CONFIRM_TRADE
        CancelTrade -> ActionType.CANCEL_TRADE
    }

    /** One responder's state on the open offer. */
    private class Reply(val seat: Int) {
        var state = ReplyState.PENDING
        var used = 0
        var give: ResourceCounts? = null
        var get: ResourceCounts? = null
    }

    /** The open offer; [give]/[get] are the proposer's sides, as are a counter's. */
    private class Trade(val from: Int, val give: ResourceCounts, val get: ResourceCounts, val replies: List<Reply>) {
        fun termsOf(seat: Int): Pair<ResourceCounts, ResourceCounts>? {
            val reply = replies.firstOrNull { it.seat == seat } ?: return null
            return when (reply.state) {
                ReplyState.ACCEPT -> give to get
                ReplyState.COUNTER -> reply.give!! to reply.get!!
                else -> null
            }
        }

        fun toWire() = PendingTrade(
            fromSeat = from,
            give = give,
            get = get,
            responses = replies.map { TradeReply(it.seat, it.state, it.give, it.get, it.used) },
        )
    }

    companion object {
        const val NOW = "2026-12-17T08:00:00Z"
        const val DEADLINE = "2026-12-17T08:00:31.5Z"
        val HUMAN_DICE = listOf(2, 3)
        val BOT_DICE = listOf(1, 2)
        const val PROPOSAL_LIMIT = 5
        const val REPLY_LIMIT = 3
        private val RESOURCES = listOf(Resource.BRICK, Resource.LUMBER, Resource.WOOL, Resource.GRAIN, Resource.ORE)
        private val COST_ROAD = intArrayOf(1, 1, 0, 0, 0)
        private val COST_SETTLEMENT = intArrayOf(1, 1, 1, 1, 0)
        private val COST_CITY = intArrayOf(0, 0, 0, 2, 3)
        private val COST_DEV = intArrayOf(0, 0, 1, 1, 1)
        private val DEFAULT_DECK = listOf(
            DevCard.KNIGHT,
            DevCard.VICTORY_POINT,
            DevCard.ROAD_BUILDING,
            DevCard.INVENTION,
            DevCard.MONOPOLY,
            DevCard.KNIGHT,
        )
        private const val SEVEN = 7
        private const val DISCARD_ABOVE = 7
        private const val MAX_ROUNDS = 60
        private const val SUPPLY = 19
        private const val ROADS = 15
        private const val SETTLEMENTS = 5
        private const val CITIES = 4
        private const val DEFAULT_RATE = 4
        private const val GENERIC_RATE = 3
        private const val PORT_RATE = 2
        private const val WIN_VP = 10
        private const val MAX_BOT_STEPS = 200

        /** The contract island (contracts/island.json). */
        fun island(): Island = Wire.json.decodeFromString(Island.serializer(), Fixtures.readContract("island.json"))

        /** The setup fixture's layout (terrain, tokens, ports), pieces cleared. */
        private fun setupFixtureBoard(): BoardState =
            Wire.json.decodeFromString(GameView.serializer(), Fixtures.read("GameView.setup.json")).board
                .copy(buildings = emptyList(), roads = emptyList())

        private fun counts(n: IntArray) = ResourceCounts.of(RESOURCES.indices.associate { RESOURCES[it] to n[it] })

        private fun portOf(r: Resource): PortType = when (r) {
            Resource.BRICK -> PortType.BRICK
            Resource.LUMBER -> PortType.LUMBER
            Resource.WOOL -> PortType.WOOL
            Resource.GRAIN -> PortType.GRAIN
            Resource.ORE -> PortType.ORE
            Resource.UNKNOWN -> PortType.UNKNOWN
        }
    }
}
