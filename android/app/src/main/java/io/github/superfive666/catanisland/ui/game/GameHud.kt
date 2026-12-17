package io.github.superfive666.catanisland.ui.game

import androidx.annotation.StringRes
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.scale
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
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
import io.github.superfive666.catanisland.data.net.DevCard
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Phase
import io.github.superfive666.catanisland.data.net.PlayerKind
import io.github.superfive666.catanisland.data.net.PlayerView
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.ui.game.board.IslandPalette
import io.github.superfive666.catanisland.ui.theme.IslandColors
import kotlinx.coroutines.delay

/** Local monotonic milliseconds, the same clock [GameViewModel] stamps pushes with. */
fun monotonicNowMs(): Long = System.nanoTime() / NANOS_PER_MS

private const val NANOS_PER_MS = 1_000_000L
private const val TICK_MS = 250L
private const val URGENT_S = 10L
private const val FLASH_MS = 1_500L
private const val DICE_PULSE_MS = 300
private const val SECONDS_PER_MINUTE = 60

/** The seats in turn order, the current one outlined; badges for you, bots, auto-played seats and pending discards. */
@Composable
fun PlayersRail(view: GameView, modifier: Modifier = Modifier) {
    Column(modifier, verticalArrangement = Arrangement.spacedBy(6.dp)) {
        view.turnOrder.mapNotNull { seat -> view.players.firstOrNull { it.seat == seat } }.forEach { p ->
            PlayerCard(view, p)
        }
    }
}

@Composable
private fun PlayerCard(view: GameView, p: PlayerView) {
    val current = p.seat == view.currentSeat && view.phase != Phase.GAME_OVER
    Surface(
        color = IslandColors.Sand,
        shape = MaterialTheme.shapes.small,
        modifier = Modifier
            .fillMaxWidth()
            .border(if (current) 3.dp else 0.dp, IslandPalette.Highlight, MaterialTheme.shapes.small)
            .testTag("player_${p.seat}"),
    ) {
        Column(Modifier.padding(horizontal = 6.dp, vertical = 3.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Box(
                    Modifier.size(12.dp).background(IslandPalette.seat(p.seat), CircleShape)
                        .border(1.dp, IslandPalette.Ink, CircleShape),
                )
                Spacer(Modifier.width(4.dp))
                Text(
                    p.name,
                    style = MaterialTheme.typography.labelLarge,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                Text(
                    stringResource(R.string.game_player_vp, p.vp ?: p.publicVp),
                    style = MaterialTheme.typography.labelLarge,
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier.testTag("player_${p.seat}_vp"),
                )
            }
            SmallLine(stringResource(R.string.game_player_cards, p.resourceCount, p.devCardCount))
            SmallLine(stringResource(R.string.game_player_army, p.knightsPlayed, p.routeLength))
            Badges(view, p)
        }
    }
}

/** One compact stat line of a seat card: never wraps, so four seats fit an SE-class height. */
@Composable
private fun SmallLine(text: String) {
    Text(text, fontSize = 10.sp, lineHeight = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
}

@Composable
private fun Badges(view: GameView, p: PlayerView) {
    val badges = buildList {
        if (p.seat == view.you) add(R.string.game_you to "you")
        if (p.kind == PlayerKind.BOT) add(R.string.game_bot to "bot")
        if (p.autoPlayed) add(R.string.game_auto to "auto")
        if (view.discardPending?.contains(p.seat) == true) add(R.string.game_discarding to "discarding")
    }
    if (badges.isEmpty()) return
    Row(horizontalArrangement = Arrangement.spacedBy(3.dp)) {
        badges.forEach { (text, tag) -> Badge(text, "player_${p.seat}_$tag") }
    }
}

@Composable
private fun Badge(@StringRes text: Int, tag: String) {
    Text(
        stringResource(text),
        fontSize = 10.sp,
        lineHeight = 12.sp,
        color = Color.White,
        modifier = Modifier
            .background(IslandColors.Sea, RoundedCornerShape(4.dp))
            .padding(horizontal = 4.dp)
            .testTag(tag),
    )
}

/** Round (or setup pass), the status line, and the countdown of the running clock. */
@Composable
fun Banner(view: GameView, table: Table, clock: ServerClock?, modifier: Modifier = Modifier) {
    Surface(
        color = IslandColors.SeaDeep.copy(alpha = 0.88f),
        contentColor = Color.White,
        shape = RoundedCornerShape(16.dp),
        modifier = modifier.semantics { liveRegion = LiveRegionMode.Polite },
    ) {
        Row(
            Modifier.padding(horizontal = 12.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            // One line each, ellipsized: the banner stays short so it never grows over the island, and the
            // countdown keeps its width whatever the status says.
            Column(Modifier.weight(1f, fill = false)) {
                Text(
                    roundText(view, table),
                    style = MaterialTheme.typography.labelSmall,
                    maxLines = 1,
                    modifier = Modifier.testTag("game_round"),
                )
                Text(
                    statusText(view, table),
                    style = MaterialTheme.typography.labelLarge,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.testTag("game_status"),
                )
            }
            Countdown(view, clock)
        }
    }
}

@Composable
private fun roundText(view: GameView, table: Table): String = when {
    view.phase == Phase.GAME_OVER -> stringResource(R.string.game_over_banner)
    table.setupRound != null -> stringResource(R.string.game_setup_round, table.setupRound)
    else -> stringResource(R.string.game_round, view.round, view.maxRounds)
}

/** The status line: the local player's decision, or who the table waits on. */
@Composable
fun statusText(view: GameView, table: Table): String {
    val waiting = table.waitingOn.map { nameOf(view, it) }.joinToString(", ")
    return when (table.mode) {
        Mode.SETUP_SETTLEMENT -> stringResource(R.string.status_place_settlement)
        Mode.SETUP_ROAD -> stringResource(R.string.status_place_road)
        Mode.ROLL -> stringResource(R.string.status_roll)
        Mode.MAIN -> when (table.tool) {
            null -> stringResource(R.string.status_main)
            BuildTool.ROAD -> stringResource(R.string.status_build_road)
            BuildTool.SETTLEMENT -> stringResource(R.string.status_build_settlement)
            BuildTool.CITY -> stringResource(R.string.status_build_city)
        }
        Mode.ROAD_BUILDING -> stringResource(R.string.status_free_road, table.freeRoads ?: 1)
        Mode.OFFERING -> stringResource(R.string.status_offering)
        Mode.RESPONDING -> stringResource(R.string.status_responding, nameOf(view, view.pendingTrade?.fromSeat ?: -1))
        Mode.DISCARD -> (table.discardCount ?: 0).let { pluralStringResource(R.plurals.status_discard, it, it) }
        Mode.ROBBER -> stringResource(R.string.status_robber)
        Mode.GAME_OVER -> if (view.winnerSeat == view.you) {
            stringResource(R.string.results_you_win)
        } else {
            stringResource(R.string.status_winner, nameOf(view, view.winnerSeat ?: -1))
        }
        Mode.WAITING -> when (view.phase) {
            Phase.SETUP_SETTLEMENT -> stringResource(R.string.watch_settlement, waiting)
            Phase.SETUP_ROAD -> stringResource(R.string.watch_road, waiting)
            Phase.PRE_ROLL -> stringResource(R.string.watch_roll, waiting)
            Phase.DISCARD -> stringResource(R.string.watch_discard, waiting)
            Phase.MOVE_ROBBER -> stringResource(R.string.watch_robber, waiting)
            Phase.ROAD_BUILDING -> stringResource(R.string.watch_free_roads, nameOf(view, view.currentSeat))
            else -> if (view.pendingTrade != null) {
                stringResource(R.string.watch_offer, nameOf(view, view.pendingTrade.fromSeat))
            } else {
                stringResource(R.string.watch_turn, nameOf(view, view.currentSeat))
            }
        }
    }
}

/** A seat's display name ("You" for the local seat). */
@Composable
fun nameOf(view: GameView, seat: Int): String = if (seat == view.you) {
    stringResource(R.string.game_you)
} else {
    view.players.firstOrNull { it.seat == seat }?.name ?: "?"
}

/** Counts down to the timer's deadline against server time; urgent (red) in the last 10 s of the local seat's clock. */
@Composable
private fun Countdown(view: GameView, clock: ServerClock?) {
    val deadline = view.timer?.deadlineAt?.let(::parseInstantMs) ?: return
    clock ?: return
    var now by remember { mutableLongStateOf(monotonicNowMs()) }
    LaunchedEffect(deadline, clock) {
        while (true) {
            now = monotonicNowMs()
            delay(TICK_MS)
        }
    }
    val seconds = countdownSeconds(clock.remainingMs(deadline, now))
    val mine = view.timer?.seats?.contains(view.you) == true
    val description = pluralStringResource(R.plurals.game_timer_description, seconds.toInt(), seconds)
    Text(
        stringResource(R.string.game_timer, seconds / SECONDS_PER_MINUTE, seconds % SECONDS_PER_MINUTE),
        style = MaterialTheme.typography.titleMedium,
        fontWeight = FontWeight.Bold,
        color = if (mine && seconds <= URGENT_S) Color(0xFFFF8A80) else Color.White,
        maxLines = 1,
        softWrap = false,
        modifier = Modifier.testTag("game_timer").semantics { contentDescription = description },
    )
}

/** The last roll as two dice; pulses briefly when [rolledVersion] changes (≤ 0.6 s, never blocks input). */
@Composable
fun Dice(dice: List<Int>?, rolledVersion: Int?, modifier: Modifier = Modifier) {
    val pulse = remember { Animatable(1f) }
    LaunchedEffect(rolledVersion) {
        if (rolledVersion == null) return@LaunchedEffect
        pulse.animateTo(1.25f, tween(DICE_PULSE_MS))
        pulse.animateTo(1f, tween(DICE_PULSE_MS))
    }
    val description = if (dice != null && dice.size == 2) {
        stringResource(R.string.game_dice_description, dice[0], dice[1])
    } else {
        stringResource(R.string.game_dice_none)
    }
    Row(
        modifier.scale(pulse.value).testTag("dice").semantics { contentDescription = description },
        horizontalArrangement = Arrangement.spacedBy(4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (dice != null && dice.size == 2) {
            dice.forEach { Die(it) }
            Text(
                dice.sum().toString(),
                color = if (dice.sum() == SEVEN) Color(0xFFFF8A80) else Color.White,
                fontWeight = FontWeight.Bold,
                fontSize = 20.sp,
                modifier = Modifier.testTag("dice_total"),
            )
        }
    }
}

private const val SEVEN = 7

/** One die face with pips. */
@Composable
private fun Die(value: Int) {
    Canvas(Modifier.size(30.dp)) {
        drawRoundRect(IslandPalette.Cream, cornerRadius = CornerRadius(6.dp.toPx()))
        val r = size.width * 0.09f
        val pips = PIP_LAYOUT[value.coerceIn(1, 6) - 1]
        pips.forEach { (x, y) -> drawCircle(IslandPalette.Ink, r, Offset(size.width * x, size.height * y)) }
    }
}

private val PIP_LAYOUT: List<List<Pair<Float, Float>>> = run {
    val lo = 0.27f
    val mid = 0.5f
    val hi = 0.73f
    listOf(
        listOf(mid to mid),
        listOf(lo to lo, hi to hi),
        listOf(lo to lo, mid to mid, hi to hi),
        listOf(lo to lo, hi to lo, lo to hi, hi to hi),
        listOf(lo to lo, hi to lo, mid to mid, lo to hi, hi to hi),
        listOf(lo to lo, hi to lo, lo to mid, hi to mid, lo to hi, hi to hi),
    )
}

/** The latest push's notice, shown for 1.5 s; never covers the hand or the dock (it sits on the board). */
@Composable
fun FlashNotice(view: GameView, flash: Flash?, modifier: Modifier = Modifier) {
    var shown by remember { mutableStateOf<Flash?>(null) }
    LaunchedEffect(flash?.version) {
        shown = flash?.takeIf { it.lines.isNotEmpty() }
        delay(FLASH_MS)
        shown = null
    }
    val lines = shown?.lines ?: return
    Surface(
        color = IslandColors.Sand.copy(alpha = 0.92f),
        shape = RoundedCornerShape(12.dp),
        modifier = modifier.testTag("flash").semantics { liveRegion = LiveRegionMode.Polite },
    ) {
        Column(Modifier.padding(horizontal = 10.dp, vertical = 4.dp)) {
            lines.forEach { Text(flashText(view, it), style = MaterialTheme.typography.labelMedium) }
        }
    }
}

@Composable
private fun flashText(view: GameView, line: FlashLine): String = when (line) {
    is FlashLine.Produced -> {
        val cards = cardsText(line.cards)
        if (line.seat == view.you) {
            stringResource(R.string.flash_produced_you, cards)
        } else {
            stringResource(R.string.flash_produced, nameOf(view, line.seat), cards)
        }
    }
    FlashLine.NothingProduced -> stringResource(R.string.flash_nothing)
    is FlashLine.Stolen -> {
        val card = stringResource(resourceName(line.resource ?: Resource.UNKNOWN))
        when (view.you) {
            line.thief -> stringResource(R.string.flash_stole_you, card, nameOf(view, line.victim))
            line.victim -> stringResource(R.string.flash_stolen_from_you, nameOf(view, line.thief), card)
            else -> stringResource(R.string.flash_stolen, nameOf(view, line.thief), nameOf(view, line.victim))
        }
    }
    is FlashLine.Discarded -> stringResource(R.string.flash_discarded, nameOf(view, line.seat), line.count)
    is FlashLine.AutoPlayed -> if (line.seat == view.you) {
        stringResource(R.string.flash_auto_you)
    } else {
        stringResource(R.string.flash_auto, nameOf(view, line.seat))
    }
    is FlashLine.Responded -> if (line.seat == view.you) {
        stringResource(
            when (line.answer) {
                "accept" -> R.string.flash_you_accept
                "counter" -> R.string.flash_you_counter
                else -> R.string.flash_you_decline
            },
        )
    } else {
        stringResource(
            when (line.answer) {
                "accept" -> R.string.flash_accepts
                "counter" -> R.string.flash_counters
                else -> R.string.flash_declines
            },
            nameOf(view, line.seat),
        )
    }
    is FlashLine.Traded -> stringResource(
        R.string.flash_traded,
        nameOf(view, line.from),
        cardsText(line.gave),
        nameOf(view, line.to),
        cardsText(line.got),
    )
    is FlashLine.OfferDeclined -> if (line.seat == view.you) {
        stringResource(R.string.flash_your_offer_declined)
    } else {
        stringResource(R.string.flash_offer_declined, nameOf(view, line.seat))
    }
    is FlashLine.OfferCancelled -> stringResource(R.string.flash_offer_cancelled, nameOf(view, line.seat))
    is FlashLine.BankTraded -> stringResource(
        R.string.flash_bank,
        nameOf(view, line.seat),
        cardsText(line.paid),
        stringResource(resourceName(line.got)),
    )
    is FlashLine.CardBought -> if (line.card != null) {
        stringResource(R.string.flash_bought_card, nameOf(view, line.seat), stringResource(line.card.label))
    } else {
        stringResource(R.string.flash_bought, nameOf(view, line.seat))
    }
    is FlashLine.CardPlayed -> when (line.card) {
        DevCard.MONOPOLY -> stringResource(
            R.string.flash_monopoly,
            nameOf(view, line.seat),
            line.count ?: 0,
            stringResource(resourceName(line.resource ?: Resource.UNKNOWN)),
        )
        DevCard.INVENTION -> stringResource(R.string.flash_invention, nameOf(view, line.seat), cardsText(line.cards))
        else -> stringResource(R.string.flash_played, nameOf(view, line.seat), stringResource(line.card.label))
    }
    is FlashLine.Award -> when {
        line.seat == null -> stringResource(R.string.flash_route_returned)
        line.seat == view.you && line.longestRoute -> stringResource(R.string.flash_longest_route_you)
        line.seat == view.you -> stringResource(R.string.flash_largest_army_you)
        line.longestRoute -> stringResource(R.string.flash_longest_route, nameOf(view, line.seat))
        else -> stringResource(R.string.flash_largest_army, nameOf(view, line.seat))
    }
}

/** "2 brick, 1 ore". */
@Composable
private fun cardsText(cards: List<Pair<Resource, Int>>): String =
    cards.map { (r, n) -> stringResource(R.string.flash_cards, n, stringResource(resourceName(r))) }.joinToString(", ")

/** A resource's display name. */
@StringRes
fun resourceName(r: Resource): Int = when (r) {
    Resource.BRICK -> R.string.res_brick
    Resource.LUMBER -> R.string.res_lumber
    Resource.WOOL -> R.string.res_wool
    Resource.GRAIN -> R.string.res_grain
    Resource.ORE -> R.string.res_ore
    Resource.UNKNOWN -> R.string.res_unknown
}

/** The canonical resources, in order. */
val Resources: List<Resource> = listOf(Resource.BRICK, Resource.LUMBER, Resource.WOOL, Resource.GRAIN, Resource.ORE)

/** The local hand: one chip per resource with its count. */
@Composable
fun HandRow(view: GameView, modifier: Modifier = Modifier) {
    val hand = view.players.firstOrNull { it.seat == view.you }?.resources ?: return
    Column(modifier) {
        Text(stringResource(R.string.game_hand), style = MaterialTheme.typography.labelMedium)
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Resources.forEach { r -> ResourceChip(r, hand.count(r), "hand_${r.wire}") }
        }
    }
}

/** A resource-coloured chip showing [count]. */
@Composable
fun ResourceChip(resource: Resource, count: Int, tag: String) {
    val name = stringResource(resourceName(resource))
    Column(
        Modifier
            .width(34.dp)
            .background(IslandPalette.resource(resource), RoundedCornerShape(6.dp))
            .border(1.dp, IslandPalette.Ink.copy(alpha = 0.5f), RoundedCornerShape(6.dp))
            .padding(vertical = 2.dp)
            .testTag(tag)
            .semantics(mergeDescendants = true) { contentDescription = "$count $name" },
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text(count.toString(), fontWeight = FontWeight.Bold, fontSize = 15.sp, color = chipInk(resource))
        Text(name, fontSize = 9.sp, lineHeight = 10.sp, maxLines = 1, color = chipInk(resource))
    }
}

/** Text colour on a [r]-coloured chip. */
fun chipInk(r: Resource): Color = if (r == Resource.LUMBER || r == Resource.BRICK) Color.White else IslandPalette.Ink
