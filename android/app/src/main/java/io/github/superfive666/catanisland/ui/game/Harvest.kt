package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.data.GameFeed
import io.github.superfive666.catanisland.data.net.BoardState
import io.github.superfive666.catanisland.data.net.EventType
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.Terrain
import io.github.superfive666.catanisland.data.net.WsGameState
import io.github.superfive666.catanisland.ui.game.board.TerrainLook
import kotlin.math.max

/** One seat's take from a roll: [cards] per resource, in the canonical resource order. */
data class Grant(val seat: Int, val cards: List<Pair<Resource, Int>>) {
    val total: Int get() = cards.sumOf { it.second }
}

/**
 * The production of one roll, played as a short show after the dice land (events are animation hooks; the view is
 * the truth, and the hands already hold these cards). Production is public (GAME-RULES §4): every seat sees every
 * [grants] entry, and nothing here reveals a hand's contents or size.
 *
 * @property version the push that rolled.
 * @property roller the seat that rolled (null if the event lacked it).
 * @property grants every earning seat, in turn order.
 * @property shortages resources two or more seats earned but the supply could not cover, so nobody got any.
 * @property startedAtMs the local monotonic time the push arrived: the show runs [HARVEST_MS] from there.
 */
data class Harvest(
    val version: Int,
    val roller: Int?,
    val dice: List<Int>,
    val grants: List<Grant>,
    val shortages: List<Resource>,
    val startedAtMs: Long,
) {
    /** A seven produces nothing (the robber moves instead). */
    val seven: Boolean get() = dice.sum() == SEVEN

    /** The take of [seat], or null when it earned nothing. */
    fun grantOf(seat: Int): Grant? = grants.firstOrNull { it.seat == seat }

    /** Milliseconds of the show left at local monotonic time [nowMs]; 0 once it is over. */
    fun remainingMs(nowMs: Long): Long = (startedAtMs + HARVEST_MS - nowMs).coerceAtLeast(0)

    /** Milliseconds until the show is gone for sure, even on a device whose frames stalled ([harvestStep]). */
    fun lastsMs(nowMs: Long): Long = remainingMs(nowMs) + HARVEST_STALL_SLACK_MS
}

/**
 * The tiles that paid out in [harvest] on [board] (its corners by hex id in [hexCorners]), for the board to light:
 * the rolled number's tiles without the robber whose resource a seat with a building on a corner actually received.
 * Read off the server's grants, never re-derived: a tile whose resource ran short (nobody got it) or that has no
 * building stays dark. A seven lights nothing.
 */
fun producingHexes(harvest: Harvest, board: BoardState, hexCorners: List<List<Int>>): Set<Int> {
    if (harvest.seven) return emptySet()
    val total = harvest.dice.sum()
    val owners = board.buildings.groupBy({ it.vertex }, { it.seat })
    fun paid(hex: Int): Boolean {
        val resource = TerrainLook.resource(board.terrain.getOrElse(hex) { Terrain.UNKNOWN }) ?: return false
        if (board.tokens.getOrNull(hex) != total || hex == board.robberHex) return false
        val seats = hexCorners.getOrNull(hex).orEmpty().flatMap { owners[it].orEmpty() }
        return seats.any { seat -> harvest.grantOf(seat)?.cards?.any { it.first == resource } == true }
    }
    return board.tokens.indices.filter(::paid).toSet()
}

/**
 * Where the show's own clock starts, given [wallMs] since the push arrived: [wallMs] itself, so a screen recomposed
 * mid-show resumes rather than restarts. A first frame that came late (a starved main thread) starts no later than
 * [HARVEST_STALL_SLACK_MS] before the end, so the tally still gets a readable moment; once the show's time is over
 * on the wall clock, it does not start at all.
 */
fun harvestStart(wallMs: Float): Float = when {
    wallMs >= HARVEST_MS -> HARVEST_MS.toFloat()
    else -> wallMs.coerceIn(0f, (HARVEST_MS - HARVEST_STALL_SLACK_MS).toFloat())
}

/**
 * The show's clock after a frame [frameMs] long, from [elapsedMs], with [wallMs] since the push. One frame advances it
 * at most [HARVEST_MAX_FRAME_MS]: a phone that drops frames plays the show slower rather than jumping past the tally.
 * It never falls more than [HARVEST_STALL_SLACK_MS] behind the wall clock, so the show always ends. At 60 fps neither
 * bound bites and the show keeps its normal pace.
 */
fun harvestStep(elapsedMs: Float, frameMs: Float, wallMs: Float): Float =
    max(elapsedMs + frameMs.coerceIn(0f, HARVEST_MAX_FRAME_MS), wallMs - HARVEST_STALL_SLACK_MS)
        .coerceAtMost(HARVEST_MS.toFloat())

/** The roll's production in [state], or null when the push rolled no dice. */
fun harvestOf(state: WsGameState, receivedAtMs: Long): Harvest? {
    val rolled = state.events.lastOrNull { it.type == EventType.DICE_ROLLED } ?: return null
    val dice = rolled.dice?.takeIf { it.size == 2 } ?: return null
    val produced = state.events.filter { it.type == EventType.PRODUCED }
    val bySeat = produced.mapNotNull { e ->
        val seat = e.seat ?: return@mapNotNull null
        Grant(seat, e.cards?.entries().orEmpty().filter { it.second > 0 }).takeIf { it.total > 0 }
    }
    val order = state.view.turnOrder
    return Harvest(
        version = state.version,
        roller = rolled.seat,
        dice = dice,
        grants = bySeat.sortedBy { order.indexOf(it.seat).let { i -> if (i < 0) Int.MAX_VALUE else i } },
        shortages = produced.filter { it.seat == null && it.reason == SHORTAGE }
            .mapNotNull { it.resource?.takeIf { r -> r != Resource.UNKNOWN } }
            .distinct(),
        startedAtMs = receivedAtMs,
    )
}

/**
 * The show [feed] starts, given the [previous] feed and local monotonic time [nowMs]: only a newer, live push that
 * rolled, and only while its show still has time left. A connect snapshot, a REST re-read or the first snapshot a
 * screen sees is a catch-up: whatever it missed is already in the view and is never replayed.
 */
fun stagedHarvest(previous: GameFeed?, feed: GameFeed, nowMs: Long): Harvest? {
    if (previous == null || !feed.live || feed.version <= previous.version) return null
    return harvestOf(feed.state, feed.receivedAtMs)?.takeIf { it.remainingMs(nowMs) > 0 }
}

/**
 * The whole show, from the push: the dice land ([HARVEST_DEAL_MS]), each grant is dealt [HARVEST_STAGGER_MS] after
 * the previous one (all motion done inside the 1.5 s animation grace), then the tally stays readable until it fades.
 * It never takes input: a tap on it, any dock decision or the next roll ends it at once.
 */
const val HARVEST_MS = 3_000L

/** The tally appears as the dice settle (RollingDice: 75 % of [ROLL_MS]). */
const val HARVEST_DEAL_MS = 860L

/** Delay between two seats' grants being dealt. */
const val HARVEST_STAGGER_MS = 140L

/** The fade-out at the end of [HARVEST_MS]. */
const val HARVEST_FADE_MS = 300L

/** How far a stalled device's show may run behind the wall clock (see [harvestStep]). */
const val HARVEST_STALL_SLACK_MS = 1_200L

/** The most one frame moves the show on: about four frames at 60 fps, so ordinary jank never slows it. */
const val HARVEST_MAX_FRAME_MS = 64f

private const val SEVEN = 7
private const val SHORTAGE = "shortage"
