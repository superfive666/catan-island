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

    /** Pick a vertex for [action] (a setup settlement, a settlement or a city). */
    data class Vertices(val action: ActionType, val ids: Set<Int>) : Pick

    /** Pick an edge for [action] (a setup road, or a paid or free road). */
    data class Edges(val action: ActionType, val ids: Set<Int>) : Pick

    /** Pick a robber hex; [victims] by hex (empty: the move names victim -1). */
    data class RobberHexes(val victims: Map<Int, List<Int>>) : Pick
}

/** A piece the player chose from the build menu, to place on the island. */
enum class BuildTool(val action: ActionType) {
    ROAD(ActionType.BUILD_ROAD),
    SETTLEMENT(ActionType.BUILD_SETTLEMENT),
    CITY(ActionType.BUILD_CITY),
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

    /** Placing the free roads of a road-building card. */
    ROAD_BUILDING,

    /** My offer is open: confirm a responder or cancel (the turn is frozen). */
    OFFERING,

    /** Someone else's offer waits for my answer. */
    RESPONDING,
    GAME_OVER,
}

/**
 * The table as the local player sees it. A pure function of the latest view and what the player is composing (the
 * picked [selected] target and the build [tool]), so a reconnect (a fresh view) rebuilds it from nothing; a
 * selection or tool the new view no longer allows is dropped.
 */
data class Table(
    val mode: Mode,
    val pick: Pick,
    /** The picked target, only while still legal. */
    val selected: Target?,
    /** The build menu's piece, only while it can still be placed. */
    val tool: BuildTool?,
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
    /** Free roads still to place, in [Mode.ROAD_BUILDING]. */
    val freeRoads: Int?,
    /** Responders whose terms can be confirmed now (`legal_actions[confirm_trade].seats`). */
    val confirmable: Set<Int>,
)

/** Builds the [Table] for [view] with the local [selection] and build [tool]. */
fun table(view: GameView, selection: Target?, tool: BuildTool? = null): Table {
    val legal = view.legalActions.associateBy { it.type }
    val mode = modeOf(view, legal)
    val activeTool = tool?.takeIf { mode == Mode.MAIN && it.action in legal }
    val pick = pickOf(legal, mode, activeTool)
    val selected = selection?.takeIf { pick.allows(it) }
    return Table(
        mode = mode,
        pick = pick,
        selected = selected,
        tool = activeTool,
        discardCount = legal[ActionType.DISCARD]?.discardCount,
        victims = (selected as? Target.Hex)?.let { (pick as? Pick.RobberHexes)?.victims?.get(it.id) }.orEmpty(),
        waitingOn = view.timer?.seats?.takeIf { it.isNotEmpty() } ?: listOf(view.currentSeat),
        setupRound = setupRound(view),
        canRoll = ActionType.ROLL in legal,
        canEndTurn = ActionType.END_TURN in legal,
        freeRoads = view.freeRoads.takeIf { mode == Mode.ROAD_BUILDING },
        confirmable = legal[ActionType.CONFIRM_TRADE]?.seats.orEmpty().toSet(),
    )
}

/** The legal target set of [pick] contains [target]. */
fun Pick.allows(target: Target): Boolean = when (this) {
    Pick.None -> false
    is Pick.Vertices -> target is Target.Vertex && target.id in ids
    is Pick.Edges -> target is Target.Edge && target.id in ids
    is Pick.RobberHexes -> target is Target.Hex && target.id in victims
}

/** The action the pick submits, for vertex and edge picks. */
val Pick.action: ActionType?
    get() = when (this) {
        is Pick.Vertices -> action
        is Pick.Edges -> action
        else -> null
    }

private fun pickOf(legal: Map<ActionType, LegalAction>, mode: Mode, tool: BuildTool?): Pick {
    legal[ActionType.PLACE_SETTLEMENT]?.vertices?.let { return Pick.Vertices(ActionType.PLACE_SETTLEMENT, it.toSet()) }
    legal[ActionType.PLACE_ROAD]?.edges?.let { return Pick.Edges(ActionType.PLACE_ROAD, it.toSet()) }
    legal[ActionType.MOVE_ROBBER]?.robberTargets?.let { targets ->
        return Pick.RobberHexes(targets.associate { it.hex to it.victims })
    }
    if (mode == Mode.ROAD_BUILDING) {
        legal[ActionType.BUILD_ROAD]?.edges?.let { return Pick.Edges(ActionType.BUILD_ROAD, it.toSet()) }
    }
    val chosen = tool?.let { legal[it.action] } ?: return Pick.None
    chosen.vertices?.let { return Pick.Vertices(chosen.type, it.toSet()) }
    chosen.edges?.let { return Pick.Edges(chosen.type, it.toSet()) }
    return Pick.None
}

private fun modeOf(view: GameView, legal: Map<ActionType, LegalAction>): Mode = when {
    view.phase == Phase.GAME_OVER -> Mode.GAME_OVER
    ActionType.PLACE_SETTLEMENT in legal -> Mode.SETUP_SETTLEMENT
    ActionType.PLACE_ROAD in legal -> Mode.SETUP_ROAD
    ActionType.DISCARD in legal -> Mode.DISCARD
    ActionType.MOVE_ROBBER in legal -> Mode.ROBBER
    ActionType.CANCEL_TRADE in legal -> Mode.OFFERING
    ActionType.RESPOND_TRADE in legal -> Mode.RESPONDING
    view.phase == Phase.ROAD_BUILDING && ActionType.BUILD_ROAD in legal -> Mode.ROAD_BUILDING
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
