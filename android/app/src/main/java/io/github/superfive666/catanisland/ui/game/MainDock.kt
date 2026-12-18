package io.github.superfive666.catanisland.ui.game

import androidx.annotation.StringRes
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.addOutline
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.Costs
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.ui.art.CardStrip
import io.github.superfive666.catanisland.ui.art.Material
import io.github.superfive666.catanisland.ui.art.MaterialButton
import io.github.superfive666.catanisland.ui.art.MaterialInk
import io.github.superfive666.catanisland.ui.art.ResourceCard
import io.github.superfive666.catanisland.ui.art.castShadow
import io.github.superfive666.catanisland.ui.art.drawBevel
import io.github.superfive666.catanisland.ui.art.drawBrassFrame
import io.github.superfive666.catanisland.ui.art.drawMaterial
import io.github.superfive666.catanisland.ui.art.rememberMaterial
import io.github.superfive666.catanisland.ui.common.DockButton
import io.github.superfive666.catanisland.ui.game.board.IslandPalette
import io.github.superfive666.catanisland.ui.theme.CinzelFamily

/**
 * My main phase: the build menu (a 2 x 2 grid with costs; greyed with the reason when `legal_actions` does not
 * list the build), the trade and card entries, and End turn. With a build tool chosen, the dock asks for the spot.
 */
@Composable
fun MainPanel(view: GameView, table: Table, costs: Costs?, idle: Boolean, actions: GameActions) {
    val tool = table.tool
    if (tool != null) {
        PlacePanel(table, tool.label, free = false, idle = idle, actions = actions)
        return
    }
    if (costs != null) BuildMenu(buildOptions(view, costs), idle, actions)
    Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
        HalfButton(
            stringResource(R.string.dock_bank),
            { actions.openSheet(Sheet.BANK) },
            "dock_bank",
            enabled = idle,
        )
        HalfButton(
            stringResource(R.string.dock_offer),
            { actions.openSheet(Sheet.OFFER) },
            "dock_offer",
            enabled = idle && view.can(ActionType.PROPOSE_TRADE),
        )
        CardsButton(view, idle, actions)
    }
    if (!view.can(ActionType.PROPOSE_TRADE) && (view.myHand?.total ?: 0) > 0) {
        Hint(stringResource(R.string.dock_offer_limit), "dock_offer_limit")
    }
    DockButton(
        stringResource(R.string.dock_end_turn),
        actions.endTurn,
        "dock_end_turn",
        enabled = idle && table.canEndTurn,
    )
}

/** Before the roll: roll, or play a card first (a knight is the usual one). */
@Composable
fun RollPanel(view: GameView, table: Table, idle: Boolean, actions: GameActions) {
    DockButton(stringResource(R.string.dock_roll), actions.roll, "dock_roll", enabled = idle && table.canRoll)
    Row { CardsButton(view, idle, actions) }
}

/** The free roads of a road-building card, through the same pick-and-confirm flow as a paid road. */
@Composable
fun RoadBuildingPanel(table: Table, idle: Boolean, actions: GameActions) {
    PlacePanel(table, R.string.tool_road, free = true, idle = idle, actions = actions)
}

/** Pick a glowing spot, then confirm; Cancel puts the tool away (not offered for free roads). */
@Composable
private fun PlacePanel(table: Table, @StringRes piece: Int, free: Boolean, idle: Boolean, actions: GameActions) {
    val name = stringResource(piece)
    val hint = when {
        free -> stringResource(R.string.dock_free_road_hint, table.freeRoads ?: 1)
        table.tool == BuildTool.CITY -> stringResource(R.string.dock_city_hint)
        else -> stringResource(R.string.dock_build_hint, name)
    }
    Hint(hint, "dock_place_hint")
    DockButton(
        stringResource(if (free) R.string.dock_place_free else R.string.dock_place_build, name),
        actions.confirmPlacement,
        "dock_place",
        enabled = idle && table.selected != null,
    )
    if (!free) {
        DockButton(stringResource(R.string.cancel), {
            actions.chooseTool(null)
        }, "dock_tool_cancel", primary = false)
    }
}

private val BuildTool.label: Int
    get() = when (this) {
        BuildTool.ROAD -> R.string.tool_road
        BuildTool.SETTLEMENT -> R.string.tool_settlement
        BuildTool.CITY -> R.string.tool_city
    }

@Composable
private fun BuildMenu(options: List<BuildOption>, idle: Boolean, actions: GameActions) {
    Column(verticalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.testTag("build_menu")) {
        options.chunked(2).forEach { row ->
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                row.forEach { option ->
                    BuildTile(option, idle, Modifier.weight(1f)) {
                        val tool = option.kind.tool
                        if (tool != null) actions.chooseTool(tool) else actions.buyDevCard()
                    }
                }
            }
        }
    }
}

/** One build entry: name, cost chips and pieces left; greyed with a one-word reason when it cannot be used. */
@Composable
private fun BuildTile(option: BuildOption, idle: Boolean, modifier: Modifier, onClick: () -> Unit) {
    val enabled = idle && option.enabled
    val name = stringResource(option.kind.label)
    val reason = option.blocker?.let { stringResource(it.label) }
    Column(
        modifier
            .heightIn(min = 56.dp)
            .alpha(if (option.enabled) 1f else DISABLED_ALPHA)
            .parchmentTile()
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .semantics { if (reason != null) stateDescription = reason }
            .padding(horizontal = 4.dp, vertical = 3.dp)
            .testTag("build_${option.kind.tag}"),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text(
            name,
            color = MaterialInk.Ink,
            fontFamily = CinzelFamily,
            fontSize = 11.sp,
            fontWeight = FontWeight.Bold,
            maxLines = 1,
        )
        // Four cards (a settlement) fit the half-width tile at this size.
        CostChips(option.cost, width = 18.dp)
        Text(
            reason ?: pluralStringResource(R.plurals.build_left, option.left, option.left),
            color = MaterialInk.Ink,
            fontSize = 9.sp,
            lineHeight = 10.sp,
            maxLines = 1,
            modifier = Modifier.testTag("build_${option.kind.tag}_note"),
        )
    }
}

private const val DISABLED_ALPHA = 0.45f

private val BuildKind.tag: String
    get() = when (this) {
        BuildKind.ROAD -> "road"
        BuildKind.SETTLEMENT -> "settlement"
        BuildKind.CITY -> "city"
        BuildKind.DEV_CARD -> "card"
    }

private val BuildKind.label: Int
    get() = when (this) {
        BuildKind.ROAD -> R.string.tool_road
        BuildKind.SETTLEMENT -> R.string.tool_settlement
        BuildKind.CITY -> R.string.tool_city
        BuildKind.DEV_CARD -> R.string.tool_card
    }

private val Blocker.label: Int
    get() = when (this) {
        Blocker.NOT_NOW -> R.string.blocker_not_now
        Blocker.NO_PIECES -> R.string.blocker_no_pieces
        Blocker.DECK_EMPTY -> R.string.blocker_deck_empty
        Blocker.CANT_AFFORD -> R.string.blocker_cant_afford
        Blocker.NO_SPOT -> R.string.blocker_no_spot
    }

/** Small resource cards with counts: a cost or one side of a trade. The count sits on the parchment, in ink. */
@Composable
fun CostChips(cards: List<Pair<Resource, Int>>, modifier: Modifier = Modifier, width: Dp = 20.dp) {
    val names = cards.map { (r, n) -> stringResource(R.string.flash_cards, n, stringResource(resourceName(r))) }
        .joinToString(stringResource(R.string.list_separator))
    Row(
        modifier.semantics(mergeDescendants = true) { contentDescription = names },
        horizontalArrangement = Arrangement.spacedBy(2.dp),
    ) {
        cards.forEach { (r, n) ->
            ResourceCard(r, width, photoShare = MINI_PHOTO) {
                CardStrip(r, n.toString(), width, MINI_PHOTO, (width.value * 0.5f).sp)
            }
        }
    }
}

private const val MINI_PHOTO = 0.5f

/** Opens my cards (count on the button); the cards sheet says which can be played now. */
@Composable
private fun RowScope.CardsButton(view: GameView, idle: Boolean, actions: GameActions) {
    val count = view.me?.devCards?.size ?: 0
    HalfButton(
        pluralStringResource(R.plurals.dock_cards, count, count),
        { actions.openSheet(Sheet.CARDS) },
        "dock_cards",
        enabled = idle && count > 0,
    )
}

/** A dock button sharing its row with others (equal widths); 48 dp tall. */
@Composable
fun RowScope.HalfButton(text: String, onClick: () -> Unit, tag: String, enabled: Boolean, primary: Boolean = false) {
    MaterialButton(
        text,
        onClick,
        Modifier.weight(1f),
        enabled = enabled,
        primary = primary,
        tag = tag,
        fontSize = 11.sp,
        maxLines = 2,
    )
}

/** A short line of guidance in the dock. */
@Composable
fun Hint(text: String, tag: String = "dock_hint") {
    Text(text, style = MaterialTheme.typography.bodySmall, modifier = Modifier.testTag(tag))
}

/**
 * A small parchment plate with a bevel: build tiles and card lines in the dock and the sheets. [framed] sets it in a
 * polished brass frame (an entry that stands out, such as a credit that requires attribution).
 */
fun Modifier.parchmentTile(selected: Boolean = false, framed: Boolean = false): Modifier = composed {
    val texture = rememberMaterial(Material.PARCHMENT)
    drawWithCache {
        val outline = RoundedCornerShape(7.dp).createOutline(size, layoutDirection, this)
        val path = Path().apply { addOutline(outline) }
        val px = 1.dp.toPx()
        onDrawBehind {
            castShadow(path, Offset(px * 1.5f, px * 2f), px * 3f, 0.35f)
            drawMaterial(Material.PARCHMENT, texture, outline)
            drawBevel(path, px * 2.5f)
            if (framed) {
                drawBrassFrame(path, px * 3.5f)
            } else if (selected) {
                drawPath(path, IslandPalette.Highlight, style = Stroke(px * 5f))
            } else {
                drawPath(path, MaterialInk.BrassDark.copy(alpha = 0.6f), style = Stroke(px))
            }
        }
    }
}
