package io.github.superfive666.catanisland.ui.game

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.withFrameMillis
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.ui.art.Material
import io.github.superfive666.catanisland.ui.art.MaterialInk
import io.github.superfive666.catanisland.ui.art.MaterialPanel
import io.github.superfive666.catanisland.ui.game.board.IslandPalette
import io.github.superfive666.catanisland.ui.theme.CinzelFamily

/**
 * Milliseconds into [harvest]'s show, counted from the push's arrival (so a recomposed screen resumes where the show
 * is, never restarts it); [HARVEST_MS] when no show runs. Advanced frame by frame through [harvestStep], so a starved
 * main thread slows the show a little instead of skipping the tally; bounded: it ends with the show. A reader, not a
 * value: the show reads it in its layers' draw phase, so a running show never recomposes the table each frame.
 */
@Composable
fun rememberHarvestElapsed(harvest: Harvest?): () -> Float {
    val elapsed = remember(harvest?.version) {
        mutableFloatStateOf(harvest?.let { harvestStart(wallMsOf(it)) } ?: HARVEST_MS.toFloat())
    }
    LaunchedEffect(harvest?.version) {
        if (harvest == null) return@LaunchedEffect
        var last = withFrameMillis { it }
        while (elapsed.floatValue < HARVEST_MS) {
            val now = withFrameMillis { it }
            elapsed.floatValue = harvestStep(elapsed.floatValue, (now - last).toFloat(), wallMsOf(harvest))
            last = now
        }
    }
    return { elapsed.floatValue }
}

private fun wallMsOf(harvest: Harvest): Float = (monotonicNowMs() - harvest.startedAtMs).toFloat()

/**
 * How brightly the board lights the tiles that paid out, [elapsedMs] into the show: up as the dice land with the
 * tally, a short flare that settles, and down with the tally's fade. 0 outside the show.
 */
fun harvestGlow(elapsedMs: Float): Float {
    val settle = 1f - GLOW_SETTLE * ramp(elapsedMs, HARVEST_DEAL_MS + APPEAR_MS, GLOW_SETTLE_MS)
    return ramp(elapsedMs, HARVEST_DEAL_MS.toFloat(), APPEAR_MS) * fadeOut(elapsedMs) * settle
}

/** True while [elapsedMs] lies in [start, [HARVEST_MS]); recomposes only when that flips. */
@Composable
private fun rememberShowing(key: Int?, start: Float, elapsedMs: () -> Float): Boolean {
    val showing = remember(key, start) { derivedStateOf { elapsedMs() >= start && elapsedMs() < HARVEST_MS } }
    return showing.value
}

/**
 * A roll's production on a parchment tally over the island, once the dice have landed: the roll, then each earning
 * seat with its token and name, its cards dealt one seat after another; a shortage line per resource the supply could
 * not cover; on a seven or a dry roll, one line saying so. Every seat sees every grant (production is public). It
 * never locks the table: a tap on it skips it, the dock stays live, and it is gone by [HARVEST_MS].
 */
@Composable
fun HarvestShow(
    view: GameView,
    harvest: Harvest?,
    elapsedMs: () -> Float,
    onSkip: () -> Unit,
    modifier: Modifier = Modifier,
) {
    // Nothing (not even an invisible panel catching taps) before the dice land or once the show is over.
    val showing = rememberShowing(harvest?.version, HARVEST_DEAL_MS.toFloat(), elapsedMs)
    if (harvest == null || !showing) return
    val skip = stringResource(R.string.harvest_skip)
    MaterialPanel(
        Material.PARCHMENT,
        modifier
            .widthIn(max = HarvestPanelMaxWidth)
            .graphicsLayer {
                val t = elapsedMs()
                alpha = ramp(t, HARVEST_DEAL_MS.toFloat(), APPEAR_MS) * fadeOut(t)
            }
            .clickable(onClickLabel = skip, onClick = onSkip)
            .testTag("harvest")
            .semantics { liveRegion = LiveRegionMode.Polite },
        shape = RoundedCornerShape(10.dp),
        rim = true,
        shadow = 8.dp,
    ) {
        Column(
            Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
            verticalArrangement = Arrangement.spacedBy(3.dp),
        ) {
            Text(
                titleOf(view, harvest),
                style = MaterialTheme.typography.labelLarge,
                fontFamily = CinzelFamily,
                fontWeight = FontWeight.Bold,
                color = MaterialInk.Ink,
                modifier = Modifier.testTag("harvest_title"),
            )
            harvest.grants.forEachIndexed { i, grant ->
                GrantRow(view, grant) { ramp(elapsedMs(), dealtAt(i), DEAL_MS) }
            }
            harvest.shortages.forEach { r ->
                Text(
                    stringResource(R.string.harvest_shortage, stringResource(resourceName(r))),
                    style = MaterialTheme.typography.labelMedium,
                    color = IslandPalette.Hot,
                    modifier = Modifier.testTag("harvest_shortage_${r.wire}"),
                )
            }
            when {
                harvest.seven -> Note(stringResource(R.string.harvest_seven), "harvest_seven")
                harvest.grants.isEmpty() -> Note(stringResource(R.string.harvest_nothing), "harvest_nothing")
            }
            Text(
                skip,
                fontSize = 10.sp,
                lineHeight = 12.sp,
                color = MaterialInk.Ink.copy(alpha = 0.6f),
                modifier = Modifier.align(Alignment.End),
            )
        }
    }
}

/** One seat's grant: its token and name, then its cards dropping in as [dealt] goes 0 → 1 (read when drawn). */
@Composable
private fun GrantRow(view: GameView, grant: Grant, dealt: () -> Float) {
    val name = nameOf(view, grant.seat)
    val cards = cardsLine(grant)
    val description = if (grant.seat == view.you) {
        stringResource(R.string.harvest_collects_you, cards)
    } else {
        stringResource(R.string.harvest_collects, name, cards)
    }
    Row(
        Modifier
            .testTag("harvest_seat_${grant.seat}")
            .semantics(mergeDescendants = true) { contentDescription = description },
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        SeatToken(grant.seat, 13.dp)
        Text(
            name,
            style = MaterialTheme.typography.labelMedium,
            color = MaterialInk.Ink,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.width(NAME_WIDTH),
        )
        Row(
            Modifier.graphicsLayer {
                val d = dealt()
                alpha = d
                translationY = (1f - d) * -DROP_PX
            },
            horizontalArrangement = Arrangement.spacedBy(3.dp),
        ) {
            grant.cards.forEach { (r, n) -> ResourceChip(r, n, "harvest_seat_${grant.seat}_${r.wire}", CARD_WIDTH) }
        }
    }
}

@Composable
private fun Note(text: String, tag: String) {
    Text(text, style = MaterialTheme.typography.labelMedium, color = MaterialInk.Ink, modifier = Modifier.testTag(tag))
}

@Composable
private fun titleOf(view: GameView, harvest: Harvest): String {
    val total = harvest.dice.sum()
    return when (harvest.roller) {
        null -> stringResource(R.string.harvest_rolled_anon, total)
        view.you -> stringResource(R.string.harvest_rolled_you, total)
        else -> stringResource(R.string.harvest_rolled, nameOf(view, harvest.roller), total)
    }
}

@Composable
private fun cardsLine(grant: Grant): String =
    grant.cards.map { (r, n) -> stringResource(R.string.flash_cards, n, stringResource(resourceName(r))) }
        .joinToString(stringResource(R.string.list_separator))

/**
 * The seat rail's mark of a grant: a "+n" tab in the seat's colour, shown with the tally's row once its cards are
 * dealt. Only the count of this roll's cards, which the tally shows anyway (no hand contents or totals).
 */
@Composable
fun HarvestBadge(grant: Grant, index: Int, version: Int, elapsedMs: () -> Float, modifier: Modifier = Modifier) {
    if (!rememberShowing(version, dealtAt(index), elapsedMs)) return
    val description = pluralStringResource(R.plurals.harvest_badge_description, grant.total, grant.total)
    Text(
        stringResource(R.string.harvest_badge, grant.total),
        fontSize = 11.sp,
        lineHeight = 13.sp,
        fontWeight = FontWeight.Bold,
        color = MaterialInk.Ink,
        modifier = modifier
            .graphicsLayer {
                val t = elapsedMs()
                alpha = ramp(t, dealtAt(index), DEAL_MS) * fadeOut(t)
            }
            .background(MaterialInk.BrassLight, BADGE_SHAPE)
            .border(1.5.dp, IslandPalette.seat(grant.seat), BADGE_SHAPE)
            .padding(horizontal = 5.dp)
            .testTag("player_${grant.seat}_harvest")
            .semantics { contentDescription = description },
    )
}

/** The tally's widest: the table lays it out clear of the status banner within this. */
val HarvestPanelMaxWidth = 260.dp

/** When the [index]th grant starts dropping in, in ms from the push. */
private fun dealtAt(index: Int): Float = (HARVEST_DEAL_MS + index * HARVEST_STAGGER_MS).toFloat()

/** 1 until the last [HARVEST_FADE_MS] of the show, then down to 0 at [HARVEST_MS]. */
private fun fadeOut(t: Float): Float = ((HARVEST_MS - t) / HARVEST_FADE_MS).coerceIn(0f, 1f)

/** 0 before [start], 1 after [start] + [length], linear between. */
private fun ramp(t: Float, start: Float, length: Float): Float = ((t - start) / length).coerceIn(0f, 1f)

private const val APPEAR_MS = 160f
private const val GLOW_SETTLE = 0.3f
private const val GLOW_SETTLE_MS = 420f
private const val DEAL_MS = 220f
private const val DROP_PX = 18f
private val NAME_WIDTH = 58.dp
private val CARD_WIDTH = 24.dp
private val BADGE_SHAPE = RoundedCornerShape(6.dp)
