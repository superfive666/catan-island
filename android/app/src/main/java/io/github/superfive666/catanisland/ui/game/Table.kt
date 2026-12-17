package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.LegalAction
import io.github.superfive666.catanisland.data.net.Phase

/** Something on the island the local player picked (not yet submitted). */
sealed interface Target {
    data class Vertex(val id: Int) : Target
    data class Edge(val id: Int) : Target
    data class Hex(val id: Int) : Target
}

/** What the island asks of the local player now; every value comes from `legal_actions`. */
sealed interface Pick {
    /** Nothing to pick on the board. */
    data object None : Pick

    /** Pick a vertex for [action] (a setup settlement here; builds come next). */
    data class Vertices(val action: ActionType, val ids: Set<Int>) : Pick

    /** Pick an edge for [action]. */
    data class Edges(val action: ActionType, val ids: Set<Int>) : Pick

    /** Pick a robber hex; [victims] by hex (empty: the move names victim -1). */
    data class RobberHexes(val victims: Map<Int, List<Int>>) : Pick
}

/** The local player's situation, coarse enough to choose the dock panel. */
enum class Mode {
    /** Someone else must act (or the game is between pushes). */
    WAITING,
    SETUP_SETTLEMENT,
    SETUP_ROAD,
    ROLL,
    MAIN,
    DISCARD,
    ROBBER,
    GAME_OVER,
}

/**
 * The table as the local player sees it. A pure function of the latest view and the local [selected] target, so a
 * reconnect (a fresh view) rebuilds it from nothing; a selection the new view no longer allows is dropped.
 */
data class Table(
    val mode: Mode,
    val pick: Pick,
    /** The picked target, only while still legal. */
    val selected: Target?,
    /** Cards to discard, in [Mode.DISCARD]. */
    val discardCount: Int?,
    /** The selected robber hex's eligible victims (empty: no one to steal from). */
    val victims: List<Int>,
    /** Seats the game waits on: the timer's seats, else the current seat. */
    val waitingOn: List<Int>,
    /** 1 or 2 during the snake draft, else null. */
    val setupRound: Int?,
    val canRoll: Boolean,
    val canEndTurn: Boolean,
)

/** Builds the [Table] for [view] with the local [selection]. */
fun table(view: GameView, selection: Target?): Table {
    val legal = view.legalActions.associateBy { it.type }
    val pick = pickOf(legal)
    val selected = selection?.takeIf { pick.allows(it) }
    return Table(
        mode = modeOf(view, legal),
        pick = pick,
        selected = selected,
        discardCount = legal[ActionType.DISCARD]?.discardCount,
        victims = (selected as? Target.Hex)?.let { (pick as? Pick.RobberHexes)?.victims?.get(it.id) }.orEmpty(),
        waitingOn = view.timer?.seats?.takeIf { it.isNotEmpty() } ?: listOf(view.currentSeat),
        setupRound = setupRound(view),
        canRoll = ActionType.ROLL in legal,
        canEndTurn = ActionType.END_TURN in legal,
    )
}

/** The legal target set of [pick] contains [target]. */
fun Pick.allows(target: Target): Boolean = when (this) {
    Pick.None -> false
    is Pick.Vertices -> target is Target.Vertex && target.id in ids
    is Pick.Edges -> target is Target.Edge && target.id in ids
    is Pick.RobberHexes -> target is Target.Hex && target.id in victims
}

private fun pickOf(legal: Map<ActionType, LegalAction>): Pick {
    legal[ActionType.PLACE_SETTLEMENT]?.vertices?.let { return Pick.Vertices(ActionType.PLACE_SETTLEMENT, it.toSet()) }
    legal[ActionType.PLACE_ROAD]?.edges?.let { return Pick.Edges(ActionType.PLACE_ROAD, it.toSet()) }
    legal[ActionType.MOVE_ROBBER]?.robberTargets?.let { targets ->
        return Pick.RobberHexes(targets.associate { it.hex to it.victims })
    }
    return Pick.None
}

private fun modeOf(view: GameView, legal: Map<ActionType, LegalAction>): Mode = when {
    view.phase == Phase.GAME_OVER -> Mode.GAME_OVER
    ActionType.PLACE_SETTLEMENT in legal -> Mode.SETUP_SETTLEMENT
    ActionType.PLACE_ROAD in legal -> Mode.SETUP_ROAD
    ActionType.DISCARD in legal -> Mode.DISCARD
    ActionType.MOVE_ROBBER in legal -> Mode.ROBBER
    ActionType.ROLL in legal -> Mode.ROLL
    ActionType.END_TURN in legal -> Mode.MAIN
    else -> Mode.WAITING
}

/** Snake-draft round for display: each placing step adds one building, so the count says which pass is running. */
private fun setupRound(view: GameView): Int? {
    if (view.phase != Phase.SETUP_SETTLEMENT && view.phase != Phase.SETUP_ROAD) return null
    val placed = view.board.buildings.size - if (view.phase == Phase.SETUP_ROAD) 1 else 0
    return if (placed < view.players.size) 1 else 2
}
