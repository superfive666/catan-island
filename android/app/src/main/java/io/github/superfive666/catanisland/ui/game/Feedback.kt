package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.data.net.EventType
import io.github.superfive666.catanisland.data.net.GameEvent
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.WsGameState
import java.time.OffsetDateTime
import java.time.format.DateTimeParseException

/** One line of the short notice shown after a push (events are animation hooks; the view is the truth). */
sealed interface FlashLine {
    /** [seat] collected [cards] from a roll. */
    data class Produced(val seat: Int, val cards: List<Pair<Resource, Int>>) : FlashLine

    /** A roll produced nothing for anyone. */
    data object NothingProduced : FlashLine

    /** [thief] took a card from [victim]; [resource] only for those two seats (GAME-RULES §11). */
    data class Stolen(val thief: Int, val victim: Int, val resource: Resource?) : FlashLine

    /** [seat] discarded [count] cards. */
    data class Discarded(val seat: Int, val count: Int) : FlashLine

    /** The server played [seat]'s decision on its behalf. */
    data class AutoPlayed(val seat: Int) : FlashLine
}

/** What one push has to show briefly: [dice] if it rolled them, plus [lines]. Keyed by [version]. */
data class Flash(val version: Int, val dice: List<Int>?, val lines: List<FlashLine>)

/** The flash for [state], or null when its events have nothing worth a notice. */
fun flashOf(state: WsGameState): Flash? {
    val events = state.events
    val dice = events.lastOrNull { it.type == EventType.DICE_ROLLED }?.dice
    val lines = events.mapNotNull(::lineOf).toMutableList()
    if (dice != null && dice.sum() != SEVEN && lines.none { it is FlashLine.Produced }) {
        lines.add(0, FlashLine.NothingProduced)
    }
    if (dice == null && lines.isEmpty()) return null
    return Flash(state.version, dice, lines.take(MAX_LINES))
}

private fun lineOf(event: GameEvent): FlashLine? = when (event.type) {
    EventType.PRODUCED -> event.seat?.let { seat -> event.cards?.let { FlashLine.Produced(seat, it.entries()) } }
    EventType.STOLEN -> event.seat?.let { victim -> event.toSeat?.let { FlashLine.Stolen(it, victim, event.resource) } }
    EventType.DISCARDED -> event.seat?.let { seat ->
        FlashLine.Discarded(seat, event.cards?.entries()?.sumOf { it.second } ?: 0)
    }
    EventType.AUTO_PLAYED -> event.seat?.let(FlashLine::AutoPlayed)
    else -> null
}

private const val SEVEN = 7
private const val MAX_LINES = 4

/**
 * Countdown to a server deadline, corrected for clock skew: the push's `server_time` was "now" on the server when
 * it was received locally at [receivedAtMs] (a monotonic clock), so local elapsed time is added to it.
 */
data class ServerClock(val serverTimeMs: Long, val receivedAtMs: Long) {
    /** Milliseconds left until [deadlineMs] at local monotonic time [nowMs]; never negative. */
    fun remainingMs(deadlineMs: Long, nowMs: Long): Long =
        (deadlineMs - (serverTimeMs + (nowMs - receivedAtMs))).coerceAtLeast(0)

    companion object {
        /** A clock from the push's `server_time`, or null if it does not parse. */
        fun of(serverTime: String, receivedAtMs: Long): ServerClock? =
            parseInstantMs(serverTime)?.let { ServerClock(it, receivedAtMs) }
    }
}

/** RFC 3339 -> epoch milliseconds, or null. */
fun parseInstantMs(value: String): Long? = try {
    OffsetDateTime.parse(value).toInstant().toEpochMilli()
} catch (e: DateTimeParseException) {
    null
}

/** Whole seconds shown for [remainingMs] (rounded up, so 0 means the time is up). */
fun countdownSeconds(remainingMs: Long): Long = (remainingMs + MS_PER_S - 1) / MS_PER_S

private const val MS_PER_S = 1000L
