package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.data.net.DevCard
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

    /** [seat] answered the open offer with [answer] (`accept`, `reject` or `counter`). */
    data class Responded(val seat: Int, val answer: String) : FlashLine

    /** A player trade went through: [from] gave [gave] to [to], who gave [got] back. */
    data class Traded(
        val from: Int,
        val to: Int,
        val gave: List<Pair<Resource, Int>>,
        val got: List<Pair<Resource, Int>>,
    ) : FlashLine

    /** Every responder declined [seat]'s offer, so it closed. */
    data class OfferDeclined(val seat: Int) : FlashLine

    /** [seat] withdrew their offer. */
    data class OfferCancelled(val seat: Int) : FlashLine

    /** [seat] paid [paid] to the supply for one [got]. */
    data class BankTraded(val seat: Int, val paid: List<Pair<Resource, Int>>, val got: Resource) : FlashLine

    /** [seat] bought a development card; [card] only for the buyer (GAME-RULES §11). */
    data class CardBought(val seat: Int, val card: DevCard?) : FlashLine

    /** [seat] played [card]; [resource]/[count] for a monopoly, [cards] for an invention. */
    data class CardPlayed(
        val seat: Int,
        val card: DevCard,
        val resource: Resource? = null,
        val count: Int? = null,
        val cards: List<Pair<Resource, Int>> = emptyList(),
    ) : FlashLine

    /** An award moved to [seat] (null: back to the supply). */
    data class Award(val longestRoute: Boolean, val seat: Int?) : FlashLine
}

/** What one push has to show briefly: [dice] if it rolled them, plus [lines]. Keyed by [version]. */
data class Flash(val version: Int, val dice: List<Int>?, val lines: List<FlashLine>)

/** The flash for [state], or null when its events have nothing worth a notice. */
fun flashOf(state: WsGameState): Flash? {
    val events = state.events
    val dice = events.lastOrNull { it.type == EventType.DICE_ROLLED }?.dice
    val lines = (tradeLine(events)?.let(::listOf).orEmpty() + events.mapNotNull(::lineOf)).toMutableList()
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
    EventType.TRADE_RESPONDED -> event.seat?.let { seat -> event.reason?.let { FlashLine.Responded(seat, it) } }
    EventType.TRADE_CLOSED -> event.seat?.let(FlashLine::OfferDeclined)
    EventType.TRADE_CANCELLED -> event.seat?.let(FlashLine::OfferCancelled)
    EventType.BANK_TRADED -> event.seat?.let { seat ->
        event.resource?.let { FlashLine.BankTraded(seat, event.cards?.entries().orEmpty(), it) }
    }
    EventType.DEV_CARD_BOUGHT -> event.seat?.let { FlashLine.CardBought(it, event.card) }
    EventType.KNIGHT_PLAYED -> event.seat?.let { FlashLine.CardPlayed(it, DevCard.KNIGHT) }
    EventType.ROAD_BUILDING_PLAYED -> event.seat?.let { FlashLine.CardPlayed(it, DevCard.ROAD_BUILDING) }
    EventType.MONOPOLY_PLAYED -> event.seat?.let {
        FlashLine.CardPlayed(it, DevCard.MONOPOLY, resource = event.resource, count = event.count)
    }
    EventType.INVENTION_PLAYED -> event.seat?.let {
        FlashLine.CardPlayed(it, DevCard.INVENTION, cards = event.cards?.entries().orEmpty())
    }
    EventType.LARGEST_ARMY_CHANGED -> FlashLine.Award(longestRoute = false, seat = event.seat)
    EventType.LONGEST_ROUTE_CHANGED -> FlashLine.Award(longestRoute = true, seat = event.seat)
    else -> null
}

/** A confirmed trade's two `trade_confirmed` events (one per direction) as one line. */
private fun tradeLine(events: List<GameEvent>): FlashLine? {
    val legs = events.filter { it.type == EventType.TRADE_CONFIRMED }
    val first = legs.firstOrNull() ?: return null
    val from = first.seat ?: return null
    val to = first.toSeat ?: return null
    val back = legs.firstOrNull { it.seat == to && it.toSeat == from }
    return FlashLine.Traded(from, to, first.cards?.entries().orEmpty(), back?.cards?.entries().orEmpty())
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
