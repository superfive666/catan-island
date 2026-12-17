package io.github.superfive666.catanisland.ui.game

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.ReplyState
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.TradeReply
import io.github.superfive666.catanisland.ui.art.CardStrip
import io.github.superfive666.catanisland.ui.art.KnobButton
import io.github.superfive666.catanisland.ui.art.Material
import io.github.superfive666.catanisland.ui.art.MaterialInk
import io.github.superfive666.catanisland.ui.art.MaterialPanel
import io.github.superfive666.catanisland.ui.art.ResourceCard
import io.github.superfive666.catanisland.ui.art.engraved
import io.github.superfive666.catanisland.ui.common.DockButton

// ---- sheets over the island ----

/**
 * A panel over the island with a title, an optional [action] (the sheet's submit) and a close button in its header;
 * the body scrolls when the phone is short, the header never does, so the submit is always in reach and never covers
 * a row of the body.
 */
@Composable
fun SheetFrame(
    title: String,
    tag: String,
    onClose: () -> Unit,
    action: (@Composable () -> Unit)? = null,
    content: @Composable ColumnScope.() -> Unit,
) {
    MaterialPanel(
        Material.PARCHMENT,
        Modifier.widthIn(max = 420.dp).testTag(tag),
        shape = RoundedCornerShape(12.dp),
        rim = true,
        shadow = 10.dp,
    ) {
        Column(Modifier.padding(horizontal = 10.dp, vertical = 6.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    title,
                    style = MaterialTheme.typography.titleMedium.merge(engraved(MaterialInk.Ink)),
                    maxLines = 2,
                    modifier = Modifier.weight(1f),
                )
                action?.let { Box(Modifier.width(ACTION_WIDTH)) { it() } }
                val close = stringResource(R.string.close)
                KnobButton(
                    "✕",
                    onClose,
                    enabled = true,
                    modifier = Modifier.size(44.dp).testTag("sheet_close").semantics { contentDescription = close },
                )
            }
            Column(Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState()), content = content)
        }
    }
}

private val ACTION_WIDTH = 132.dp

/**
 * Supply trade: pick what to pay (each with my rate and where it comes from) and what to get, then trade; every tap
 * trades one card, so the same choice can be traded again.
 */
@Composable
fun BankSheet(view: GameView, rates: Map<Resource, Rate>, draft: BankDraft, idle: Boolean, actions: GameActions) {
    val hand = view.myHand ?: return
    SheetFrame(stringResource(R.string.bank_title), "bank_sheet", actions.closeSheet) {
        val best = rates.values.minOfOrNull { it.cards } ?: BANK_RATE
        Text(
            stringResource(R.string.bank_best, best),
            style = MaterialTheme.typography.bodySmall,
            modifier = Modifier.testTag("bank_best"),
        )
        Text(stringResource(R.string.bank_give), style = MaterialTheme.typography.labelMedium)
        Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            Resources.forEach { r ->
                val rate = rates.getValue(r)
                ChoiceCard(
                    resource = r,
                    top = stringResource(R.string.bank_rate, rate.cards),
                    bottom = stringResource(rate.source.label),
                    selected = draft.give == r,
                    enabled = hand.count(r) >= rate.cards,
                    tag = "bank_give_${r.wire}",
                ) { actions.pickBankGive(r) }
            }
        }
        Text(stringResource(R.string.bank_get), style = MaterialTheme.typography.labelMedium)
        Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            Resources.forEach { r ->
                ChoiceCard(
                    resource = r,
                    top = stringResource(resourceName(r)),
                    bottom = stringResource(R.string.bank_supply, view.supply.count(r)),
                    selected = draft.get == r,
                    enabled = view.supply.count(r) > 0 && r != draft.give,
                    tag = "bank_get_${r.wire}",
                ) { actions.pickBankGet(r) }
            }
        }
        Spacer(Modifier.size(4.dp))
        val give = draft.give
        val get = draft.get
        val label = if (give != null && get != null) {
            stringResource(
                R.string.bank_trade,
                rates.getValue(give).cards,
                stringResource(resourceName(give)),
                stringResource(resourceName(get)),
            )
        } else {
            stringResource(R.string.bank_pick)
        }
        DockButton(label, actions.bankTrade, "bank_trade", enabled = idle && bankReady(view, draft, rates))
    }
}

private const val BANK_RATE = 4

private val RateSource.label: Int
    get() = when (this) {
        RateSource.BANK -> R.string.rate_bank
        RateSource.GENERIC_PORT -> R.string.rate_generic
        RateSource.RESOURCE_PORT -> R.string.rate_port
    }

/** A selectable resource card: [top] over the photo, [bottom] on the parchment strip (≥ 48 dp tall). */
@Composable
fun ChoiceCard(
    resource: Resource,
    top: String,
    bottom: String,
    selected: Boolean,
    enabled: Boolean,
    tag: String,
    role: Role = Role.RadioButton,
    width: Dp = 50.dp,
    onClick: () -> Unit,
) {
    ResourceCard(
        resource,
        width,
        Modifier
            .alpha(if (enabled) 1f else DIM)
            .clickable(enabled = enabled, role = role, onClick = onClick)
            .semantics { this.selected = selected }
            .testTag(tag),
        highlight = selected,
        photoShare = CHOICE_PHOTO,
    ) {
        CardStrip(resource, top, width, CHOICE_PHOTO, 12.sp, second = bottom)
    }
}

private const val CHOICE_PHOTO = 0.55f

private const val DIM = 0.4f

/**
 * Composes an offer ([Sheet.OFFER]) or a counter ([Sheet.COUNTER]), always from my side: per resource, how many I
 * give (up to my hand) and how many I want. A resource is never on both sides.
 */
@Composable
fun TradeSheet(view: GameView, sheet: Sheet, draft: TradeDraft, idle: Boolean, actions: GameActions) {
    val hand = view.myHand ?: return
    val counter = sheet == Sheet.COUNTER
    val title = stringResource(if (counter) R.string.trade_counter_title else R.string.trade_offer_title)
    val submit = if (counter) actions.submitCounter else actions.proposeTrade
    val send = @Composable {
        DockButton(
            stringResource(if (counter) R.string.trade_send_counter else R.string.trade_send_offer),
            submit,
            "trade_send",
            enabled = idle && draft.ready(hand),
        )
    }
    SheetFrame(title, "trade_sheet", actions.closeSheet, send) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Spacer(Modifier.width(RESOURCE_COLUMN))
            Text(stringResource(R.string.trade_you_give), Modifier.weight(1f), textAlign = TextAlign.Center)
            Text(stringResource(R.string.trade_you_get), Modifier.weight(1f), textAlign = TextAlign.Center)
        }
        Resources.forEach { r -> TradeRow(r, hand.count(r), draft, actions) }
    }
}

private val RESOURCE_COLUMN = 64.dp

@Composable
private fun TradeRow(r: Resource, held: Int, draft: TradeDraft, actions: GameActions) {
    val give = draft.give[r] ?: 0
    val get = draft.get[r] ?: 0
    val name = stringResource(resourceName(r))
    Row(Modifier.padding(vertical = 1.dp), verticalAlignment = Alignment.CenterVertically) {
        Row(Modifier.width(RESOURCE_COLUMN), verticalAlignment = Alignment.CenterVertically) {
            ResourceChip(r, held, "trade_held_${r.wire}", width = 30.dp)
        }
        Counter(give, "trade_give_${r.wire}", Modifier.weight(1f), stringResource(R.string.trade_give_more, name)) {
            actions.adjustTrade(Side.GIVE, r, it)
        }
        Counter(get, "trade_get_${r.wire}", Modifier.weight(1f), stringResource(R.string.trade_get_more, name)) {
            actions.adjustTrade(Side.GET, r, it)
        }
    }
}

/** − n + ; the server re-checks every count, so the steppers only keep the draft sensible. */
@Composable
private fun Counter(n: Int, tag: String, modifier: Modifier, moreLabel: String, onDelta: (Int) -> Unit) {
    Row(modifier, verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.Center) {
        KnobButton("−", { onDelta(-1) }, enabled = n > 0, modifier = Modifier.size(40.dp).testTag("${tag}_minus"))
        Text(
            n.toString(),
            fontWeight = FontWeight.Bold,
            textAlign = TextAlign.Center,
            modifier = Modifier.width(26.dp).testTag(tag),
        )
        KnobButton(
            "+",
            { onDelta(1) },
            enabled = true,
            modifier = Modifier.size(40.dp).testTag("${tag}_plus").semantics { contentDescription = moreLabel },
        )
    }
}

// ---- the open offer ----

/** My offer is open: each responder's answer (with counter terms); confirm an accept or counter, or cancel. */
@Composable
fun OfferingPanel(view: GameView, table: Table, idle: Boolean, actions: GameActions) {
    val offer = view.pendingTrade ?: return
    Text(stringResource(R.string.offer_yours), style = MaterialTheme.typography.labelMedium)
    Terms(offer.give.entries(), offer.get.entries())
    offer.responses.forEach { reply ->
        MaterialPanel(
            Material.PARCHMENT,
            Modifier.fillMaxWidth().testTag("offer_reply_${reply.seat}"),
            shape = RoundedCornerShape(7.dp),
            shadow = 3.dp,
        ) {
            Column(Modifier.padding(horizontal = 6.dp, vertical = 3.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        nameOf(view, reply.seat),
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f),
                    )
                    ReplyBadge(reply.response, "offer_reply_${reply.seat}_state")
                }
                if (reply.response == ReplyState.COUNTER) {
                    offer.termsOf(reply)?.let { (give, get) ->
                        // Counter terms are the proposer's side: what I would give and get.
                        Terms(give.entries(), get.entries())
                    }
                }
                if (reply.seat in table.confirmable) {
                    DockButton(
                        stringResource(R.string.offer_confirm, nameOf(view, reply.seat)),
                        { actions.confirmTrade(reply.seat) },
                        "offer_confirm_${reply.seat}",
                        enabled = idle,
                    )
                }
            }
        }
    }
    DockButton(
        stringResource(R.string.offer_cancel),
        actions.cancelTrade,
        "offer_cancel",
        enabled = idle,
        primary = false,
    )
}

/** Someone's offer: what I would get and give, my answer so far, and accept / reject / counter. */
@Composable
fun RespondingPanel(view: GameView, offer: OfferForMe, idle: Boolean, actions: GameActions) {
    val trade = offer.offer
    Text(
        stringResource(R.string.offer_from, nameOf(view, trade.fromSeat)),
        style = MaterialTheme.typography.labelMedium,
        modifier = Modifier.testTag("offer_from"),
    )
    // The proposer's give is what I would get.
    Terms(give = trade.get.entries(), get = trade.give.entries())
    offer.mine?.let { reply ->
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(stringResource(R.string.offer_your_answer), style = MaterialTheme.typography.bodySmall)
            Spacer(Modifier.width(4.dp))
            ReplyBadge(reply.response, "offer_my_state")
        }
    }
    Text(
        pluralStringResource(R.plurals.offer_answers_left, offer.repliesLeft, offer.repliesLeft),
        style = MaterialTheme.typography.bodySmall,
        modifier = Modifier.testTag("offer_answers_left"),
    )
    val can = idle && offer.canRespond && offer.repliesLeft > 0
    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        HalfButton(
            stringResource(R.string.offer_accept),
            actions.acceptOffer,
            "offer_accept",
            enabled = can && offer.canAccept,
            primary = true,
        )
        HalfButton(stringResource(R.string.offer_reject), actions.rejectOffer, "offer_reject", enabled = can)
    }
    if (!offer.canAccept) Hint(stringResource(R.string.offer_cannot_accept), "offer_cannot_accept")
    DockButton(
        stringResource(R.string.offer_counter),
        { actions.openSheet(Sheet.COUNTER) },
        "offer_counter",
        enabled = can,
        primary = false,
    )
}

/** An offer I cannot answer (any more): who offered what, and the answers so far. */
@Composable
fun OfferWatchPanel(view: GameView) {
    val offer = view.pendingTrade ?: return
    Text(
        stringResource(R.string.offer_from, nameOf(view, offer.fromSeat)),
        style = MaterialTheme.typography.labelMedium,
    )
    Terms(offer.give.entries(), offer.get.entries(), R.string.trade_they_give, R.string.trade_they_get)
    offer.responses.forEach { reply ->
        Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.testTag("offer_reply_${reply.seat}")) {
            Text(nameOf(view, reply.seat), modifier = Modifier.weight(1f), maxLines = 1)
            ReplyBadge(reply.response, "offer_reply_${reply.seat}_state")
        }
    }
}

/** A trade's two sides as "[giveLabel] chips" and "[getLabel] chips" lines. */
@Composable
private fun Terms(
    give: List<Pair<Resource, Int>>,
    get: List<Pair<Resource, Int>>,
    giveLabel: Int = R.string.trade_you_give,
    getLabel: Int = R.string.trade_you_get,
) {
    TermsLine(stringResource(giveLabel), give)
    TermsLine(stringResource(getLabel), get)
}

@Composable
private fun TermsLine(label: String, cards: List<Pair<Resource, Int>>) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text(label, style = MaterialTheme.typography.bodySmall, modifier = Modifier.width(60.dp))
        CostChips(cards)
    }
}

/** A responder's answer as a small coloured label. */
@Composable
fun ReplyBadge(state: ReplyState, tag: String) {
    val (text, color) = when (state) {
        ReplyState.ACCEPT -> R.string.reply_accept to Color(0xFF2E7D32)
        ReplyState.REJECT -> R.string.reply_reject to Color(0xFF8E2A2A)
        ReplyState.COUNTER -> R.string.reply_counter to Color(0xFF6A4C93)
        ReplyState.PENDING, ReplyState.UNKNOWN -> R.string.reply_pending to Color(0xFF5C6B73)
    }
    Text(
        stringResource(text),
        color = Color.White,
        fontSize = 11.sp,
        modifier = Modifier.background(color, RoundedCornerShape(4.dp)).padding(horizontal = 5.dp).testTag(tag),
    )
}

/**
 * The open offer, for every seat, as a strip at the bottom of the island: who offers what, and how the answers
 * stand. Live region, so it is announced as it arrives.
 */
@Composable
fun OfferBanner(view: GameView, modifier: Modifier = Modifier) {
    val offer = view.pendingTrade ?: return
    val proposer = nameOf(view, offer.fromSeat)
    MaterialPanel(
        Material.WALNUT,
        modifier.testTag("offer_banner").semantics { liveRegion = LiveRegionMode.Polite },
        shape = RoundedCornerShape(10.dp),
        rim = true,
    ) {
        // Stacked, so the open offer stays a small plate in the sea's corner instead of a strip over the island.
        Column(
            Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
            verticalArrangement = Arrangement.spacedBy(2.dp),
        ) {
            val who = if (offer.fromSeat == view.you) {
                stringResource(R.string.banner_offer_you)
            } else {
                stringResource(R.string.banner_offer, proposer)
            }
            Text(who, style = MaterialTheme.typography.labelMedium)
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                CostChips(offer.give.entries())
                Text("⇄", fontWeight = FontWeight.Bold)
                CostChips(offer.get.entries())
            }
            Text(
                answersSummary(offer.responses),
                style = MaterialTheme.typography.labelSmall,
                maxLines = 1,
                modifier = Modifier.testTag("offer_banner_answers"),
            )
        }
    }
}

@Composable
private fun answersSummary(replies: List<TradeReply>): String {
    val waiting = replies.count { it.response == ReplyState.PENDING }
    val yes = replies.count { it.response == ReplyState.ACCEPT || it.response == ReplyState.COUNTER }
    val no = replies.count { it.response == ReplyState.REJECT }
    return stringResource(R.string.banner_answers, yes, no, waiting)
}
