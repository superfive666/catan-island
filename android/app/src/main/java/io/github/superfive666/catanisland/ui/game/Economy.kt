package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.BuildingKind
import io.github.superfive666.catanisland.data.net.Costs
import io.github.superfive666.catanisland.data.net.DevCard
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Hand
import io.github.superfive666.catanisland.data.net.PlayerView
import io.github.superfive666.catanisland.data.net.PortType
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.ResourceCounts
import io.github.superfive666.catanisland.data.net.TradeRates

// The main phase's economy as pure functions of the view: what the build menu offers, the bank rates and the
// development card hand. Whether a control is enabled always comes from `legal_actions`; the rest (costs, reasons,
// rates' origin) only explains it.

/** The local seat's player view. */
val GameView.me: PlayerView? get() = players.firstOrNull { it.seat == you }

/** The local seat's hand (always present for `you`). */
val GameView.myHand: Hand? get() = me?.resources

/** True if [type] is in the view's legal actions. */
fun GameView.can(type: ActionType): Boolean = legalActions.any { it.type == type }

/** One entry of the build menu. */
enum class BuildKind(val action: ActionType, val tool: BuildTool?) {
    ROAD(ActionType.BUILD_ROAD, BuildTool.ROAD),
    SETTLEMENT(ActionType.BUILD_SETTLEMENT, BuildTool.SETTLEMENT),
    CITY(ActionType.BUILD_CITY, BuildTool.CITY),
    DEV_CARD(ActionType.BUY_DEV_CARD, null),
}

/** Why a build entry is greyed out, the first that applies. */
enum class Blocker { NOT_NOW, NO_PIECES, DECK_EMPTY, CANT_AFFORD, NO_SPOT }

/** A build menu entry: its [cost], whether it can be used now, and otherwise why not. */
data class BuildOption(
    val kind: BuildKind,
    val cost: List<Pair<Resource, Int>>,
    /** Pieces (or deck cards) left. */
    val left: Int,
    val enabled: Boolean,
    val blocker: Blocker?,
)

/** The build menu for [view]: enabled exactly when `legal_actions` lists the build. */
fun buildOptions(view: GameView, costs: Costs): List<BuildOption> {
    val me = view.me
    val hand = view.myHand
    val main = view.can(ActionType.END_TURN)
    return BuildKind.entries.map { kind ->
        val cost = costOf(kind, costs).entries()
        val left = when (kind) {
            BuildKind.ROAD -> me?.piecesLeft?.roads ?: 0
            BuildKind.SETTLEMENT -> me?.piecesLeft?.settlements ?: 0
            BuildKind.CITY -> me?.piecesLeft?.cities ?: 0
            BuildKind.DEV_CARD -> view.devDeckSize
        }
        val enabled = view.can(kind.action)
        val blocker = when {
            enabled -> null
            !main -> Blocker.NOT_NOW
            left == 0 -> if (kind == BuildKind.DEV_CARD) Blocker.DECK_EMPTY else Blocker.NO_PIECES
            hand == null || !hand.covers(cost) -> Blocker.CANT_AFFORD
            else -> Blocker.NO_SPOT
        }
        BuildOption(kind, cost, left, enabled, blocker)
    }
}

private fun costOf(kind: BuildKind, costs: Costs): ResourceCounts = when (kind) {
    BuildKind.ROAD -> costs.road
    BuildKind.SETTLEMENT -> costs.settlement
    BuildKind.CITY -> costs.city
    BuildKind.DEV_CARD -> costs.developmentCard
}

/** The hand holds at least [cards]. */
fun Hand.covers(cards: List<Pair<Resource, Int>>): Boolean = cards.all { (r, n) -> count(r) >= n }

// ---- bank ----

/** Where a bank rate comes from (GAME-RULES §6.1). */
enum class RateSource { BANK, GENERIC_PORT, RESOURCE_PORT }

/** Cards of a resource paid per card received, and why. */
data class Rate(val cards: Int, val source: RateSource)

/**
 * The local seat's bank rates. The server's `legal_actions[bank_trade].trade_rates` when listed; otherwise (not
 * my turn, or nothing affordable) derived the same way for display only: 2 at a port of that resource, else 3 at a
 * generic port, else 4, from my buildings on the port slots' corners ([portCorners] by slot id).
 */
fun bankRates(view: GameView, portCorners: List<Pair<Int, Int>>): Map<Resource, Rate> {
    val mine = view.board.buildings.filter { it.seat == view.you && it.kind != BuildingKind.UNKNOWN }
        .map { it.vertex }.toSet()
    val ports = view.board.ports.filterIndexed { slot, _ ->
        portCorners.getOrNull(slot)?.let { (a, b) -> a in mine || b in mine } == true
    }.toSet()
    val listed = view.legalActions.firstOrNull { it.type == ActionType.BANK_TRADE }?.tradeRates
    return Resources.associateWith { r ->
        val source = when {
            ports.any { it.resource == r } -> RateSource.RESOURCE_PORT
            PortType.GENERIC in ports -> RateSource.GENERIC_PORT
            else -> RateSource.BANK
        }
        Rate(listed?.of(r) ?: derivedCards(source), source)
    }
}

private fun derivedCards(source: RateSource): Int = when (source) {
    RateSource.RESOURCE_PORT -> 2
    RateSource.GENERIC_PORT -> 3
    RateSource.BANK -> 4
}

private val PortType.resource: Resource?
    get() = when (this) {
        PortType.BRICK -> Resource.BRICK
        PortType.LUMBER -> Resource.LUMBER
        PortType.WOOL -> Resource.WOOL
        PortType.GRAIN -> Resource.GRAIN
        PortType.ORE -> Resource.ORE
        PortType.GENERIC, PortType.UNKNOWN -> null
    }

/** The rate for [r]. */
fun TradeRates.of(r: Resource): Int? = when (r) {
    Resource.BRICK -> brick
    Resource.LUMBER -> lumber
    Resource.WOOL -> wool
    Resource.GRAIN -> grain
    Resource.ORE -> ore
    Resource.UNKNOWN -> null
}

/** What the bank panel is composing: pay [give], receive one [get]. */
data class BankDraft(val give: Resource? = null, val get: Resource? = null)

/** The bank trade [draft] can be submitted now: bank_trade is legal, I hold the rate and the supply has [get]. */
fun bankReady(view: GameView, draft: BankDraft, rates: Map<Resource, Rate>): Boolean {
    val give = draft.give ?: return false
    val get = draft.get ?: return false
    val hand = view.myHand ?: return false
    val rate = rates[give]?.cards ?: return false
    return view.can(ActionType.BANK_TRADE) && give != get && hand.count(give) >= rate && view.supply.count(get) > 0
}

// ---- development cards ----

/** Why a held card cannot be played now. */
enum class CardBlocker {
    /** Victory point cards are never played; they count in secret. */
    KEPT,

    /** Every copy was bought this turn. */
    BOUGHT_THIS_TURN,

    /** Only in my pre-roll or main phase, with no offer open. */
    NOT_NOW,

    /** One card per turn, and it has been played. */
    ONE_PER_TURN,

    /** Invention: the supply cannot hand out two cards. */
    SUPPLY_EMPTY,
}

/** One card type in my hand: [count] held, [fresh] of them bought this turn. */
data class CardRow(val card: DevCard, val count: Int, val fresh: Int, val playable: Boolean, val blocker: CardBlocker?)

/** The play action of [card], if it is ever played. */
val DevCard.play: ActionType?
    get() = when (this) {
        DevCard.KNIGHT -> ActionType.PLAY_KNIGHT
        DevCard.MONOPOLY -> ActionType.PLAY_MONOPOLY
        DevCard.ROAD_BUILDING -> ActionType.PLAY_ROAD_BUILDING
        DevCard.INVENTION -> ActionType.PLAY_INVENTION
        DevCard.VICTORY_POINT, DevCard.UNKNOWN -> null
    }

/** My development cards by type, in a fixed order; playable exactly when `legal_actions` lists the play. */
fun cardRows(view: GameView): List<CardRow> {
    val held = view.me?.devCards.orEmpty()
    val turn = view.can(ActionType.ROLL) || view.can(ActionType.END_TURN)
    return CARD_ORDER.mapNotNull { card ->
        val copies = held.filter { it.card == card }
        if (copies.isEmpty()) return@mapNotNull null
        val fresh = copies.count { it.boughtThisTurn }
        val action = card.play
        val playable = action != null && view.can(action)
        val blocker = when {
            playable -> null
            action == null -> CardBlocker.KEPT
            fresh == copies.size -> CardBlocker.BOUGHT_THIS_TURN
            !turn -> CardBlocker.NOT_NOW
            card == DevCard.INVENTION && !inventionPossible(view.supply) -> CardBlocker.SUPPLY_EMPTY
            else -> CardBlocker.ONE_PER_TURN
        }
        CardRow(card, copies.size, fresh, playable, blocker)
    }
}

private val CARD_ORDER = listOf(
    DevCard.KNIGHT,
    DevCard.ROAD_BUILDING,
    DevCard.INVENTION,
    DevCard.MONOPOLY,
    DevCard.VICTORY_POINT,
)

private fun inventionPossible(supply: Hand): Boolean =
    Resources.any { supply.count(it) >= 2 } || Resources.count { supply.count(it) >= 1 } >= 2

/**
 * [picks] after choosing [r] for an invention: up to two resources, the same one twice allowed, each only while
 * the supply holds enough of it. Choosing when two are picked starts over with [r].
 */
fun inventionPicks(picks: List<Resource>, r: Resource, supply: Hand): List<Resource> {
    val next = if (picks.size >= 2) listOf(r) else picks + r
    return if (next.count { it == r } <= supply.count(r)) next else picks
}
