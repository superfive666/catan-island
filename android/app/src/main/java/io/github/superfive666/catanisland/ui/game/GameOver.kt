package io.github.superfive666.catanisland.ui.game

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.scale
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.net.GameEndReason
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.ui.common.DockButton
import io.github.superfive666.catanisland.ui.game.board.IslandPalette
import io.github.superfive666.catanisland.ui.theme.IslandColors

/**
 * The results, landscape: standings on the left (every hand and VP card revealed at game over), the winner and
 * Home in the dock. Shown by the table at `game_over` and kept as its own screen after the room closes.
 * [winner] is the view's, or the `room.closed` result's; [reason] is known from the close only.
 */
@Composable
fun GameOverContent(view: GameView, winner: Int?, reason: GameEndReason?, onHome: () -> Unit) {
    val lines = standings(view, winner)
    Row(
        Modifier
            .fillMaxSize()
            .background(IslandColors.SeaDeep)
            .safeDrawingPadding()
            .testTag("game_over"),
    ) {
        Column(
            Modifier.weight(1f).fillMaxHeight().verticalScroll(rememberScrollState()).padding(10.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            lines.forEach { StandingRow(view, it) }
        }
        Column(
            Modifier.width(212.dp).fillMaxHeight().background(IslandColors.Sand).padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterVertically),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            WinnerBadge(view, winner)
            if (reason == GameEndReason.ROUND_LIMIT) {
                Text(
                    stringResource(R.string.results_round_limit),
                    style = MaterialTheme.typography.bodySmall,
                    textAlign = TextAlign.Center,
                )
            }
            DockButton(stringResource(R.string.lobby_home), onHome, "results_home")
        }
    }
}

/** The winner's name with a small pop (the only celebration: short, and never in the way). */
@Composable
private fun WinnerBadge(view: GameView, winner: Int?) {
    val pop = remember { Animatable(0.6f) }
    LaunchedEffect(winner) { pop.animateTo(1f, spring(dampingRatio = Spring.DampingRatioMediumBouncy)) }
    val text = when (winner) {
        null -> stringResource(R.string.game_over_banner)
        view.you -> stringResource(R.string.results_you_win)
        else -> stringResource(R.string.status_winner, nameOf(view, winner))
    }
    Column(
        Modifier.scale(pop.value).semantics { liveRegion = LiveRegionMode.Polite },
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text("★", fontSize = 40.sp, color = IslandColors.Gold)
        Text(
            text,
            style = MaterialTheme.typography.titleLarge,
            fontWeight = FontWeight.Bold,
            textAlign = TextAlign.Center,
            modifier = Modifier.testTag("results_winner"),
        )
    }
}

@Composable
private fun StandingRow(view: GameView, s: Standing) {
    Row(
        Modifier
            .fillMaxWidth()
            .background(if (s.winner) IslandColors.Gold else IslandColors.Sand, RoundedCornerShape(10.dp))
            .padding(horizontal = 8.dp, vertical = 4.dp)
            .testTag("results_seat_${s.seat}"),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text("${s.rank}", fontWeight = FontWeight.Bold, fontSize = 20.sp, modifier = Modifier.width(22.dp))
        Box(
            Modifier.size(14.dp).background(IslandPalette.seat(s.seat), CircleShape)
                .border(1.dp, IslandPalette.Ink, CircleShape),
        )
        Spacer(Modifier.width(6.dp))
        Column(Modifier.weight(1f)) {
            Text(
                if (s.seat == view.you) stringResource(R.string.results_name_you, s.name) else s.name,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                breakdown(s),
                fontSize = 11.sp,
                lineHeight = 13.sp,
                modifier = Modifier.testTag("results_seat_${s.seat}_points"),
            )
            s.hand?.let { hand ->
                CostChips(Resources.map { it to hand.count(it) }, Modifier.testTag("results_seat_${s.seat}_hand"))
            }
        }
        Text(
            stringResource(R.string.game_player_vp, s.vp),
            fontWeight = FontWeight.Bold,
            fontSize = 18.sp,
            color = Color.Unspecified,
            modifier = Modifier.testTag("results_seat_${s.seat}_vp"),
        )
    }
}

@Composable
private fun breakdown(s: Standing): String = buildList {
    add(pluralStringResource(R.plurals.results_settlements, s.settlements, s.settlements))
    add(pluralStringResource(R.plurals.results_cities, s.cities, s.cities))
    if (s.longestRoute) add(stringResource(R.string.results_longest_route))
    if (s.largestArmy) add(stringResource(R.string.results_largest_army))
    s.vpCards?.let { add(pluralStringResource(R.plurals.results_vp_cards, it, it)) }
}.joinToString(" · ")
