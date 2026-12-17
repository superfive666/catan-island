package io.github.superfive666.catanisland.ui.game

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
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
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.net.DevCard
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.ui.common.DockButton
import io.github.superfive666.catanisland.ui.game.board.IslandPalette
import io.github.superfive666.catanisland.ui.theme.IslandColors

/**
 * My development cards, one row per type: count, how many were bought this turn, and Play when `legal_actions`
 * lists it (otherwise why not: bought this turn, one card per turn, not now). Victory point cards only count.
 */
@Composable
fun CardsSheet(view: GameView, idle: Boolean, actions: GameActions) {
    val rows = cardRows(view)
    SheetFrame(stringResource(R.string.cards_title), "cards_sheet", actions.closeSheet) {
        if (rows.isEmpty()) Hint(stringResource(R.string.cards_none))
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            rows.forEach { row -> CardLine(row, idle, actions) }
        }
    }
}

@Composable
private fun CardLine(row: CardRow, idle: Boolean, actions: GameActions) {
    val tag = "card_${row.card.wire}"
    Row(
        Modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp)
            .background(IslandPalette.Cream, RoundedCornerShape(8.dp))
            .padding(horizontal = 8.dp, vertical = 2.dp)
            .testTag(tag),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(stringResource(row.card.label), fontWeight = FontWeight.SemiBold)
                Text(" ×${row.count}", modifier = Modifier.testTag("${tag}_count"))
                if (row.fresh > 0) {
                    Spacer(Modifier.width(4.dp))
                    Text(
                        stringResource(R.string.cards_new, row.fresh),
                        color = Color.White,
                        fontSize = 10.sp,
                        modifier = Modifier.background(IslandColors.Sea, RoundedCornerShape(4.dp))
                            .padding(horizontal = 4.dp).testTag("${tag}_new"),
                    )
                }
            }
            Text(
                stringResource(row.blocker?.label ?: row.card.effect),
                style = MaterialTheme.typography.bodySmall,
                modifier = Modifier.testTag("${tag}_note"),
            )
        }
        if (row.card != DevCard.VICTORY_POINT) {
            Row(Modifier.width(96.dp)) {
                HalfButton(
                    stringResource(R.string.cards_play),
                    { actions.playCard(row.card) },
                    "${tag}_play",
                    enabled = idle && row.playable,
                    primary = true,
                )
            }
        }
    }
}

/** What Play does for [card]: knight and road building play at once; monopoly and invention ask first. */
fun GameActions.playCard(card: DevCard) = when (card) {
    DevCard.KNIGHT -> playKnight()
    DevCard.ROAD_BUILDING -> playRoadBuilding()
    DevCard.MONOPOLY -> openSheet(Sheet.MONOPOLY)
    DevCard.INVENTION -> openSheet(Sheet.INVENTION)
    DevCard.VICTORY_POINT, DevCard.UNKNOWN -> Unit
}

/** Monopoly: pick the resource every other player hands over. */
@Composable
fun MonopolySheet(chosen: Resource?, idle: Boolean, actions: GameActions) {
    SheetFrame(stringResource(R.string.monopoly_title), "monopoly_sheet", actions.closeSheet) {
        Hint(stringResource(R.string.monopoly_hint))
        ResourcePicker(selected = setOfNotNull(chosen), tagPrefix = "monopoly", onPick = actions.pickMonopoly)
        val label = chosen?.let { stringResource(R.string.monopoly_play, stringResource(resourceName(it))) }
            ?: stringResource(R.string.monopoly_pick)
        DockButton(label, actions.playMonopoly, "monopoly_play", enabled = idle && chosen != null)
    }
}

/** Invention: pick two resources from the supply (the same one twice is fine). */
@Composable
fun InventionSheet(view: GameView, picks: List<Resource>, idle: Boolean, actions: GameActions) {
    SheetFrame(stringResource(R.string.invention_title), "invention_sheet", actions.closeSheet) {
        Hint(stringResource(R.string.invention_hint))
        ResourcePicker(
            selected = picks.toSet(),
            tagPrefix = "invention",
            enabled = { view.supply.count(it) > 0 },
            onPick = actions.pickInvention,
        )
        Text(
            if (picks.isEmpty()) {
                stringResource(R.string.invention_none)
            } else {
                picks.map { stringResource(resourceName(it)) }.joinToString(" + ")
            },
            style = MaterialTheme.typography.bodySmall,
            modifier = Modifier.testTag("invention_picks"),
        )
        val left = 2 - picks.size
        DockButton(
            if (left == 0) {
                stringResource(R.string.invention_take)
            } else {
                pluralStringResource(R.plurals.invention_play, left, left)
            },
            actions.playInvention,
            "invention_play",
            enabled = idle && picks.size == 2,
        )
    }
}

@Composable
private fun ResourcePicker(
    selected: Set<Resource>,
    tagPrefix: String,
    enabled: (Resource) -> Boolean = { true },
    onPick: (Resource) -> Unit,
) {
    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        Resources.forEach { r ->
            val on = r in selected
            val can = enabled(r)
            Column(
                Modifier
                    .size(width = 56.dp, height = 48.dp)
                    .alpha(if (can) 1f else 0.4f)
                    .background(IslandPalette.resource(r), RoundedCornerShape(8.dp))
                    .border(
                        if (on) 3.dp else 1.dp,
                        if (on) IslandPalette.Highlight else IslandPalette.Ink.copy(alpha = 0.5f),
                        RoundedCornerShape(8.dp),
                    )
                    .clickable(enabled = can, role = Role.Button) { onPick(r) }
                    .semantics { this.selected = on }
                    .testTag("${tagPrefix}_${r.wire}"),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center,
            ) {
                Text(
                    stringResource(resourceName(r)),
                    color = chipInk(r),
                    fontWeight = FontWeight.Bold,
                    fontSize = 12.sp,
                )
            }
        }
    }
}

/** A card type's display name. */
val DevCard.label: Int
    get() = when (this) {
        DevCard.KNIGHT -> R.string.card_knight
        DevCard.ROAD_BUILDING -> R.string.card_road_building
        DevCard.INVENTION -> R.string.card_invention
        DevCard.MONOPOLY -> R.string.card_monopoly
        DevCard.VICTORY_POINT -> R.string.card_victory_point
        DevCard.UNKNOWN -> R.string.card_unknown
    }

private val DevCard.effect: Int
    get() = when (this) {
        DevCard.KNIGHT -> R.string.card_knight_effect
        DevCard.ROAD_BUILDING -> R.string.card_road_building_effect
        DevCard.INVENTION -> R.string.card_invention_effect
        DevCard.MONOPOLY -> R.string.card_monopoly_effect
        DevCard.VICTORY_POINT, DevCard.UNKNOWN -> R.string.card_victory_point_effect
    }

private val CardBlocker.label: Int
    get() = when (this) {
        CardBlocker.KEPT -> R.string.card_victory_point_effect
        CardBlocker.BOUGHT_THIS_TURN -> R.string.card_blocker_new
        CardBlocker.NOT_NOW -> R.string.card_blocker_not_now
        CardBlocker.ONE_PER_TURN -> R.string.card_blocker_one_per_turn
        CardBlocker.SUPPLY_EMPTY -> R.string.card_blocker_supply
    }
