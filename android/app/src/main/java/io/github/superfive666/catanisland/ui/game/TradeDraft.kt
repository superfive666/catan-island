package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Hand
import io.github.superfive666.catanisland.data.net.PendingTrade
import io.github.superfive666.catanisland.data.net.ProposeTrade
import io.github.superfive666.catanisland.data.net.ReplyState
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.ResourceCounts
import io.github.superfive666.catanisland.data.net.RespondTrade
import io.github.superfive666.catanisland.data.net.TradeReply

/** Which side of a trade a count is on, from the local player's point of view. */
enum class Side { GIVE, GET }

/**
 * A player-to-player trade being composed, always from **my** side: [give] leaves my hand, [get] comes in. An offer
 * sends it as is; a counter flips it, because counters are written from the proposer's side (GAME-RULES §6.2).
 */
data class TradeDraft(val give: Map<Resource, Int> = emptyMap(), val get: Map<Resource, Int> = emptyMap()) {
    /** Both sides are non-empty and my [hand] covers what I give (the server checks again). */
    fun ready(hand: Hand): Boolean = give.isNotEmpty() && get.isNotEmpty() && give.all { (r, n) -> hand.count(r) >= n }

    /** The offer I propose. */
    fun proposal(): ProposeTrade = ProposeTrade(ResourceCounts.of(give), ResourceCounts.of(get))

    /** My counter to an offer: the proposer would give what I get and get what I give. */
    fun counter(): RespondTrade = RespondTrade.counter(give = ResourceCounts.of(get), get = ResourceCounts.of(give))

    companion object {
        /** A counter draft pre-filled with [offer]'s terms as seen by a responder. */
        fun answering(offer: PendingTrade): TradeDraft = TradeDraft(give = offer.get.asMap(), get = offer.give.asMap())
    }
}

/**
 * [draft] with [resource] on [side] moved by [delta]. What I give stays within my [hand]; what I get stays within
 * 1-19. A resource is never on both sides: adding it to one side takes it off the other.
 */
fun adjustedTrade(draft: TradeDraft, side: Side, resource: Resource, delta: Int, hand: Hand): TradeDraft {
    val current = (if (side == Side.GIVE) draft.give else draft.get)[resource] ?: 0
    val cap = if (side == Side.GIVE) hand.count(resource) else ResourceCounts.MAX_COUNT
    val next = (current + delta).coerceIn(0, cap)
    fun Map<Resource, Int>.with(n: Int) = (this + (resource to n)).filterValues { it > 0 }
    return when {
        side == Side.GIVE -> TradeDraft(draft.give.with(next), if (next > 0) draft.get.with(0) else draft.get)
        else -> TradeDraft(if (next > 0) draft.give.with(0) else draft.give, draft.get.with(next))
    }
}

/** Listed counts as a map. */
fun ResourceCounts.asMap(): Map<Resource, Int> = entries().toMap()

/** The open offer as one responder sees it, with what they may still do. */
data class OfferForMe(
    val offer: PendingTrade,
    /** My current reply (null when I made the offer). */
    val mine: TradeReply?,
    /** Replies left to me on this offer. */
    val repliesLeft: Int,
    /** respond_trade is legal (my seat is a responder with replies left). */
    val canRespond: Boolean,
    /** My hand covers what the proposer asks for, so accepting can succeed. */
    val canAccept: Boolean,
)

/** The open offer from the local seat's side, or null when none is open. */
fun offerForMe(view: GameView, repliesPerOffer: Int): OfferForMe? {
    val offer = view.pendingTrade ?: return null
    val mine = offer.responses.firstOrNull { it.seat == view.you }
    val hand = view.myHand
    return OfferForMe(
        offer = offer,
        mine = mine,
        repliesLeft = mine?.let { (repliesPerOffer - it.responsesUsed).coerceAtLeast(0) } ?: 0,
        canRespond = view.can(ActionType.RESPOND_TRADE),
        canAccept = hand != null && offer.get.entries().all { (r, n) -> hand.count(r) >= n },
    )
}

/** The terms a reply would trade at, from the proposer's side: the offer for an accept, the counter's own terms. */
fun PendingTrade.termsOf(reply: TradeReply): Pair<ResourceCounts, ResourceCounts>? = when (reply.response) {
    ReplyState.ACCEPT -> give to get
    ReplyState.COUNTER -> reply.give?.let { g -> reply.get?.let { g to it } }
    else -> null
}
