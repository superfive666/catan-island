package io.github.superfive666.catanisland.testing

import io.github.superfive666.catanisland.data.net.Action
import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.BoardState
import io.github.superfive666.catanisland.data.net.Building
import io.github.superfive666.catanisland.data.net.BuildingKind
import io.github.superfive666.catanisland.data.net.Discard
import io.github.superfive666.catanisland.data.net.EndTurn
import io.github.superfive666.catanisland.data.net.ErrorCode
import io.github.superfive666.catanisland.data.net.EventType
import io.github.superfive666.catanisland.data.net.GameEvent
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Hand
import io.github.superfive666.catanisland.data.net.Island
import io.github.superfive666.catanisland.data.net.LegalAction
import io.github.superfive666.catanisland.data.net.MoveRobber
import io.github.superfive666.catanisland.data.net.Phase
import io.github.superfive666.catanisland.data.net.Pieces
import io.github.superfive666.catanisland.data.net.PlaceRoad
import io.github.superfive666.catanisland.data.net.PlaceSettlement
import io.github.superfive666.catanisland.data.net.PlayerKind
import io.github.superfive666.catanisland.data.net.PlayerView
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.ResourceCounts
import io.github.superfive666.catanisland.data.net.RoadPiece
import io.github.superfive666.catanisland.data.net.RobberTarget
import io.github.superfive666.catanisland.data.net.Roll
import io.github.superfive666.catanisland.data.net.Terrain
import io.github.superfive666.catanisland.data.net.Timer
import io.github.superfive666.catanisland.data.net.TimerKind
import io.github.superfive666.catanisland.data.net.Wire
import io.github.superfive666.catanisland.data.net.WsGameState

/**
 * A scripted stand-in for the server's game, for client tests: snake-draft setup, rolls (dice from [nextDice], so
 * tests choose them), production, sevens with discards and the robber, and end of turn. Bot seats act at once after
 * every change, so the game always rests at a human decision. It is **not** the rules engine: it keeps just enough
 * rules to produce realistic, contract-shaped views (legal targets, timer, pending discards) in any sequence.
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
    private var round = 0
    private var robberHex = robberStart
    private val buildings = linkedMapOf<Int, Building>()
    private val roads = linkedMapOf<Int, Int>()
    private val hands = Array(seats) { IntArray(RESOURCES.size) }
    private var setupStep = 0
    private var lastSettlement = -1
    private var lastDice: List<Int>? = null
    private var discardPending: MutableSet<Int> = sortedSetOf()
    private var events: List<GameEvent> = emptyList()

    /** Dice for the next human rolls, in order; bots always roll [BOT_DICE]. */
    val nextDice = ArrayDeque<List<Int>>()

    private val autoPlayed = mutableSetOf<Int>()

    private val snake = turnOrder + turnOrder.reversed()

    init {
        runBots()
    }

    /** Gives [seat] [hand] (test setup, e.g. more than 7 cards before a seven). */
    fun setHand(seat: Int, hand: Hand) {
        hands[seat] = intArrayOf(hand.brick, hand.lumber, hand.wool, hand.grain, hand.ore)
        step(emptyList())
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
        if (error == null) runBots()
        return error
    }

    /** The full `game.state` for [seat]. */
    fun stateFor(seat: Int): WsGameState = WsGameState(version, NOW, viewFor(seat), events)

    // ---- rules (just enough) ----

    private fun applyLegal(seat: Int, action: Action): ErrorCode? = when (action) {
        is PlaceSettlement -> placeSettlement(seat, action.vertex)
        is PlaceRoad -> placeRoad(seat, action.edge)
        Roll -> roll(seat, if (seat in humans) nextDice.removeFirstOrNull() ?: HUMAN_DICE else BOT_DICE)
        is Discard -> discard(seat, action.cards)
        is MoveRobber -> moveRobber(seat, action.hex, action.victim)
        EndTurn -> endTurn()
        else -> ErrorCode.ILLEGAL_ACTION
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
            phase = if (discardPending.isEmpty()) Phase.MOVE_ROBBER else Phase.DISCARD
            step(listOf(rolled))
            return null
        }
        phase = Phase.MAIN
        step(listOf(rolled) + produce(dice.sum()))
        return null
    }

    private fun produce(total: Int): List<GameEvent> {
        val earned = Array(seats) { IntArray(RESOURCES.size) }
        layout.tokens.forEachIndexed { hex, token ->
            val resource = resourceOf(hex)
            if (token != total || hex == robberHex || resource == null) return@forEachIndexed
            island.hexes[hex].vertices.mapNotNull { buildings[it] }.forEach { b ->
                earned[b.seat][resource.ordinal] += if (b.kind == BuildingKind.CITY) 2 else 1
            }
        }
        return (0 until seats).filter { earned[it].sum() > 0 }.map { seat ->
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
        phase = Phase.MAIN
        step(moved)
        return null
    }

    private fun endTurn(): ErrorCode? {
        val next = (turnOrder.indexOf(current) + 1) % seats
        if (next == 0) round++
        current = turnOrder[next]
        phase = Phase.PRE_ROLL
        step(listOf(GameEvent(EventType.TURN_STARTED, seat = current)))
        return null
    }

    /** Bots (and nobody else) act until a human decision is due. */
    private fun runBots() {
        repeat(MAX_BOT_STEPS) {
            val bot = (0 until seats).firstOrNull { it !in humans && legalFor(it).isNotEmpty() } ?: return
            val legal = legalFor(bot).first()
            applyLegal(bot, botAction(bot, legal))
        }
        error("bots did not settle")
    }

    private fun botAction(seat: Int, legal: LegalAction): Action = when (legal.type) {
        ActionType.PLACE_SETTLEMENT -> PlaceSettlement(legal.vertices!!.first())
        ActionType.PLACE_ROAD -> PlaceRoad(legal.edges!!.first())
        ActionType.ROLL -> Roll
        ActionType.DISCARD -> Discard(botDiscard(seat, legal.discardCount!!))
        ActionType.MOVE_ROBBER -> legal.robberTargets!!.first().let {
            MoveRobber(it.hex, it.victims.firstOrNull() ?: -1)
        }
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

    // ---- views ----

    private fun legalFor(seat: Int): List<LegalAction> {
        val mine = seat == current
        return when (phase) {
            Phase.SETUP_SETTLEMENT -> if (mine) {
                listOf(LegalAction(ActionType.PLACE_SETTLEMENT, vertices = freeVertices()))
            } else {
                emptyList()
            }
            Phase.SETUP_ROAD -> if (mine) {
                listOf(
                    LegalAction(ActionType.PLACE_ROAD, edges = setupEdges()),
                )
            } else {
                emptyList()
            }
            Phase.PRE_ROLL -> if (mine) listOf(LegalAction(ActionType.ROLL)) else emptyList()
            Phase.MAIN -> if (mine) listOf(LegalAction(ActionType.END_TURN)) else emptyList()
            Phase.DISCARD -> if (seat in discardPending) {
                listOf(LegalAction(ActionType.DISCARD, discardCount = hands[seat].sum() / 2))
            } else {
                emptyList()
            }
            Phase.MOVE_ROBBER -> if (mine) {
                listOf(LegalAction(ActionType.MOVE_ROBBER, robberTargets = robberTargets()))
            } else {
                emptyList()
            }
            else -> emptyList()
        }
    }

    private fun freeVertices(): List<Int> = island.vertices.filter { v ->
        v.id !in buildings && v.vertices.none { it in buildings }
    }.map { it.id }

    private fun setupEdges(): List<Int> = island.vertices[lastSettlement].edges.filter { it !in roads }.sorted()

    private fun robberTargets(): List<RobberTarget> = island.hexes.filter { it.id != robberHex }.map { hex ->
        val victims = hex.vertices.mapNotNull { buildings[it]?.seat }.filter { it != current }.distinct().sorted()
        RobberTarget(hex.id, victims)
    }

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
            buildings = buildings.values.toList(),
            roads = roads.map { (e, s) -> RoadPiece(e, s) },
        ),
        players = (0 until seats).map { player(it, seat) },
        supply = Hand(SUPPLY, SUPPLY, SUPPLY, SUPPLY, SUPPLY),
        devDeckSize = DECK,
        lastDice = lastDice,
        discardPending = discardPending.toList().takeIf { phase == Phase.DISCARD },
        pendingTrade = null,
        timer = timer(),
        legalActions = legalFor(seat),
    )

    private fun player(p: Int, viewer: Int) = PlayerView(
        seat = p,
        name = names[p],
        kind = if (p in humans) PlayerKind.HUMAN else PlayerKind.BOT,
        autoPlayed = p in autoPlayed,
        resourceCount = hands[p].sum(),
        resources = if (p == viewer) hands[p].let { Hand(it[0], it[1], it[2], it[3], it[4]) } else null,
        devCardCount = 0,
        devCards = if (p == viewer) emptyList() else null,
        knightsPlayed = 0,
        publicVp = buildings.values.count { it.seat == p },
        vp = if (p == viewer) buildings.values.count { it.seat == p } else null,
        routeLength = roads.values.count { it == p },
        piecesLeft = Pieces(
            15 - roads.values.count { it == p },
            5 - buildings.values.count { it.seat == p },
            4,
        ),
    )

    private fun timer(): Timer? {
        val kind = when (phase) {
            Phase.SETUP_SETTLEMENT, Phase.SETUP_ROAD -> TimerKind.SETUP
            Phase.DISCARD -> TimerKind.DISCARD
            Phase.MOVE_ROBBER -> TimerKind.ROBBER
            Phase.GAME_OVER -> return null
            else -> TimerKind.TURN
        }
        val waiting = if (phase == Phase.DISCARD) discardPending.toList() else listOf(current)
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
        else -> ActionType.UNKNOWN
    }

    companion object {
        const val NOW = "2026-12-17T08:00:00Z"
        const val DEADLINE = "2026-12-17T08:00:31.5Z"
        val HUMAN_DICE = listOf(2, 3)
        val BOT_DICE = listOf(1, 2)
        private val RESOURCES = listOf(Resource.BRICK, Resource.LUMBER, Resource.WOOL, Resource.GRAIN, Resource.ORE)
        private const val SEVEN = 7
        private const val DISCARD_ABOVE = 7
        private const val MAX_ROUNDS = 60
        private const val SUPPLY = 19
        private const val DECK = 25
        private const val MAX_BOT_STEPS = 200

        /** The contract island (contracts/island.json). */
        fun island(): Island = Wire.json.decodeFromString(Island.serializer(), Fixtures.readContract("island.json"))

        /** The setup fixture's layout (terrain, tokens, ports), pieces cleared. */
        private fun setupFixtureBoard(): BoardState =
            Wire.json.decodeFromString(GameView.serializer(), Fixtures.read("GameView.setup.json")).board
                .copy(buildings = emptyList(), roads = emptyList())

        private fun counts(n: IntArray) = ResourceCounts.of(RESOURCES.indices.associate { RESOURCES[it] to n[it] })
    }
}
