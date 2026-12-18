package io.github.superfive666.catanisland.ui.game

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Phase
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.ui.art.KnobButton
import io.github.superfive666.catanisland.ui.art.Material
import io.github.superfive666.catanisland.ui.art.MaterialButton
import io.github.superfive666.catanisland.ui.art.MaterialInk
import io.github.superfive666.catanisland.ui.art.MaterialPanel
import io.github.superfive666.catanisland.ui.art.SeaTray
import io.github.superfive666.catanisland.ui.art.TableBackdrop
import io.github.superfive666.catanisland.ui.art.raised
import io.github.superfive666.catanisland.ui.common.CommandState
import io.github.superfive666.catanisland.ui.common.DockButton
import io.github.superfive666.catanisland.ui.common.ErrorLine
import io.github.superfive666.catanisland.ui.common.MaterialDialog
import io.github.superfive666.catanisland.ui.game.board.BoardGeometry
import io.github.superfive666.catanisland.ui.game.board.HexGlow
import io.github.superfive666.catanisland.ui.game.board.IslandBoard

/** The island table, bound to its ViewModel. Home keeps the seat; Leave gives it to a bot for good. */
@Composable
fun GameScreen(vm: GameViewModel, onHome: () -> Unit) {
    val state by vm.state.collectAsStateWithLifecycle()
    val command by vm.command.collectAsStateWithLifecycle()
    GameContent(state, command, GameActions.of(vm, onHome))
}

/** Every callback of the table, so [GameContent] stays a pure function of state (and testable without a server). */
data class GameActions(
    val select: (Target) -> Unit = {},
    val confirmPlacement: () -> Unit = {},
    val roll: () -> Unit = {},
    val endTurn: () -> Unit = {},
    val adjustDiscard: (Resource, Int) -> Unit = { _, _ -> },
    val submitDiscard: () -> Unit = {},
    val moveRobber: (Int) -> Unit = {},
    val chooseTool: (BuildTool?) -> Unit = {},
    val buyDevCard: () -> Unit = {},
    val openSheet: (Sheet) -> Unit = {},
    val closeSheet: () -> Unit = {},
    val pickBankGive: (Resource) -> Unit = {},
    val pickBankGet: (Resource) -> Unit = {},
    val bankTrade: () -> Unit = {},
    val adjustTrade: (Side, Resource, Int) -> Unit = { _, _, _ -> },
    val proposeTrade: () -> Unit = {},
    val confirmTrade: (Int) -> Unit = {},
    val cancelTrade: () -> Unit = {},
    val acceptOffer: () -> Unit = {},
    val rejectOffer: () -> Unit = {},
    val submitCounter: () -> Unit = {},
    val playKnight: () -> Unit = {},
    val playRoadBuilding: () -> Unit = {},
    val pickMonopoly: (Resource) -> Unit = {},
    val playMonopoly: () -> Unit = {},
    val pickInvention: (Resource) -> Unit = {},
    val playInvention: () -> Unit = {},
    val skipHarvest: () -> Unit = {},
    val retry: () -> Unit = {},
    val home: () -> Unit = {},
    val leave: () -> Unit = {},
) {
    companion object {
        fun of(vm: GameViewModel, onHome: () -> Unit) = GameActions(
            select = vm::select,
            confirmPlacement = vm::confirmPlacement,
            roll = vm::roll,
            endTurn = vm::endTurn,
            adjustDiscard = vm::adjustDiscard,
            submitDiscard = vm::submitDiscard,
            moveRobber = vm::moveRobber,
            chooseTool = vm::chooseTool,
            buyDevCard = vm::buyDevCard,
            openSheet = vm::openSheet,
            closeSheet = vm::closeSheet,
            pickBankGive = vm::pickBankGive,
            pickBankGet = vm::pickBankGet,
            bankTrade = vm::bankTrade,
            adjustTrade = vm::adjustTrade,
            proposeTrade = vm::proposeTrade,
            confirmTrade = vm::confirmTrade,
            cancelTrade = vm::cancelTrade,
            acceptOffer = vm::acceptOffer,
            rejectOffer = vm::rejectOffer,
            submitCounter = vm::submitCounter,
            playKnight = vm::playKnight,
            playRoadBuilding = vm::playRoadBuilding,
            pickMonopoly = vm::pickMonopoly,
            playMonopoly = vm::playMonopoly,
            pickInvention = vm::pickInvention,
            playInvention = vm::playInvention,
            skipHarvest = vm::skipHarvest,
            retry = vm::retry,
            home = onHome,
            leave = vm::leave,
        )
    }
}

/**
 * Landscape table: seats on the left, the island in the middle (banner on top, dice top-right, notices at the
 * bottom), and the dock on the right in the thumb zone with the hand and the controls of the current decision.
 */
@Composable
fun GameContent(state: GameUiState, command: CommandState, actions: GameActions) {
    var confirmLeave by rememberSaveable { mutableStateOf(false) }
    val view = state.view
    if (view != null && view.phase == Phase.GAME_OVER) {
        // The room closes right after; the results stay as their own screen (Navigation).
        GameOverContent(view, view.winnerSeat, reason = null, onHome = actions.home)
        return
    }
    val harvestMs = rememberHarvestElapsed(state.harvest)
    TableBackdrop(Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxSize().safeDrawingPadding().padding(6.dp)) {
            if (view != null) {
                PlayersRail(
                    view,
                    Modifier.width(RAIL_WIDTH).fillMaxHeight().verticalScroll(rememberScrollState()).padding(
                        end = 6.dp,
                        top = 2.dp,
                        bottom = 2.dp,
                    ),
                    harvest = state.harvest,
                    harvestMs = harvestMs,
                )
            }
            SeaTray(Modifier.weight(1f).fillMaxHeight()) {
                Stage(state, harvestMs, !command.busy, actions)
            }
            Spacer(Modifier.width(6.dp))
            MaterialPanel(
                Material.WALNUT,
                Modifier.width(DOCK_WIDTH).fillMaxHeight(),
                shape = RoundedCornerShape(12.dp),
                rim = true,
            ) {
                Column(
                    Modifier
                        .fillMaxSize()
                        .verticalScroll(rememberScrollState())
                        .padding(10.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Dock(state, command, actions)
                    Spacer(Modifier.heightIn(min = 4.dp))
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        HalfButton(stringResource(R.string.lobby_home), actions.home, "game_home", enabled = true)
                        HalfButton(
                            stringResource(R.string.game_leave),
                            { confirmLeave = true },
                            "game_leave",
                            enabled = !command.busy,
                        )
                    }
                }
            }
        }
    }
    if (confirmLeave) {
        LeaveDialog(
            onConfirm = {
                confirmLeave = false
                actions.leave()
            },
            onDismiss = { confirmLeave = false },
        )
    }
}

private val RAIL_WIDTH = 116.dp
private val DOCK_WIDTH = 206.dp

/** The status banner's width in the sea's top-left corner: two short lines beside the island's top row. */
private val BANNER_WIDTH = 120.dp

/** The narrowest a sheet over the sea may be: five 50 dp cards in a row plus the frame. */
private val SHEET_MIN_WIDTH = 300.dp

/** GAME-RULES §6.2, used until the island's rules have loaded. */
private const val REPLIES_PER_OFFER = 3

@Composable
private fun Stage(state: GameUiState, harvestMs: () -> Float, idle: Boolean, actions: GameActions) {
    val view = state.view
    val geometry = state.geometry
    val table = state.table
    var bannerHeightPx by remember { mutableIntStateOf(0) }
    Box(Modifier.fillMaxSize()) {
        if (view != null && geometry != null && table != null) {
            IslandBoard(
                geometry = geometry,
                board = view.board,
                pick = table.pick,
                selected = table.selected,
                onSelect = actions.select,
                description = stringResource(R.string.game_board_description),
                fitLabel = stringResource(R.string.game_fit),
                // The island fills the sea's height; the banner and the dice sit in the open water at its corners.
                modifier = Modifier.fillMaxSize(),
                glow = rememberHarvestGlow(state.harvest, view, geometry, harvestMs),
            )
            Dice(view.lastDice, state.flash?.takeIf { it.dice != null }?.version, Modifier.fillMaxSize())
            Banner(
                view,
                table,
                state.clock,
                Modifier
                    .align(Alignment.TopStart)
                    .padding(6.dp)
                    .width(BANNER_WIDTH)
                    .onSizeChanged { bannerHeightPx = it.height },
            )
            // Event notices in the open water of the bottom-right corner, clear of the pennants on the west coast;
            // a trade offer stays at the bottom left.
            Box(Modifier.align(Alignment.BottomEnd).padding(6.dp).widthIn(max = BANNER_WIDTH + 40.dp)) {
                FlashNotice(view, state.flash)
            }
            // The roll's production over the island's middle, after the dice; never while a sheet is open or while
            // the player picks a spot on the board (the rail still marks who collected).
            if (state.sheet == null && table.pick == Pick.None) {
                val bannerBottom = with(LocalDensity.current) { bannerHeightPx.toDp() } + 6.dp
                BoxWithConstraints(Modifier.fillMaxSize()) {
                    // Centred over the island when that leaves the banner clear; on a narrow sea, centred in the water
                    // below the banner, so a two- or three-line status never has its countdown covered.
                    val clear = (maxWidth - HarvestPanelMaxWidth) / 2 >= BANNER_WIDTH + 12.dp
                    val top = if (clear) 6.dp else bannerBottom + 6.dp
                    Box(Modifier.fillMaxSize().padding(start = 6.dp, top = top, end = 6.dp, bottom = 6.dp)) {
                        val centre = Modifier.align(Alignment.Center)
                        HarvestShow(view, state.harvest, harvestMs, actions.skipHarvest, centre)
                    }
                }
            }
            if (state.sheet == null) {
                Box(Modifier.align(Alignment.BottomStart).padding(6.dp).widthIn(max = BANNER_WIDTH + 24.dp)) {
                    OfferBanner(view)
                }
            }
            if (state.sheet != null) {
                BoxWithConstraints(Modifier.fillMaxSize()) {
                    // Beside the banner when the sea is wide enough, so the status and the clock stay in sight while
                    // a sheet is open; over the whole sea on a small phone.
                    val beside = maxWidth - BANNER_WIDTH - 18.dp >= SHEET_MIN_WIDTH
                    val start = if (beside) BANNER_WIDTH + 12.dp else 6.dp
                    Box(Modifier.fillMaxSize().padding(start = start, top = 6.dp, end = 6.dp, bottom = 6.dp)) {
                        Box(Modifier.align(Alignment.Center)) { SheetContent(state, state.sheet, idle, actions) }
                    }
                }
            }
        } else if (!state.stalled) {
            Placeholder(state, actions)
        }
        if (state.stalled) StallPrompt(actions, Modifier.align(Alignment.Center))
    }
}

/** The tiles [harvest] paid out on, lit in step with the tally ([harvestGlow]); null when no show runs. */
@Composable
private fun rememberHarvestGlow(
    harvest: Harvest?,
    view: GameView,
    geometry: BoardGeometry,
    harvestMs: () -> Float,
): HexGlow? {
    val hexes = remember(harvest?.version, view.board, geometry) {
        harvest?.let { producingHexes(it, view.board, geometry.hexCorners) }.orEmpty()
    }
    return if (hexes.isEmpty()) null else remember(hexes, harvestMs) { HexGlow(hexes) { harvestGlow(harvestMs()) } }
}

@Composable
private fun Placeholder(state: GameUiState, actions: GameActions) {
    Column(
        Modifier.fillMaxSize(),
        verticalArrangement = Arrangement.spacedBy(12.dp, Alignment.CenterVertically),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        if (state.islandFailed) {
            Text(stringResource(R.string.game_island_failed), style = raised(MaterialInk.Cream))
            MaterialButton(stringResource(R.string.retry), actions.retry, tag = "game_island_retry")
        } else {
            CircularProgressIndicator(color = MaterialInk.BrassLight)
            Text(
                stringResource(R.string.game_loading),
                style = raised(MaterialInk.Cream),
                modifier = Modifier.testTag("game_loading"),
            )
        }
    }
}

/** WORKPACKAGES wp/android: no `game.state` for 10 s -> Retry or Home (Home keeps the seat). */
@Composable
private fun StallPrompt(actions: GameActions, modifier: Modifier) {
    MaterialPanel(Material.PARCHMENT, modifier.testTag("game_stalled"), rim = true, shadow = 10.dp) {
        Column(
            Modifier.padding(16.dp).width(280.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(stringResource(R.string.game_stalled_title), style = MaterialTheme.typography.titleMedium)
            Text(stringResource(R.string.game_stalled_body), style = MaterialTheme.typography.bodySmall)
            DockButton(stringResource(R.string.retry), actions.retry, "game_stalled_retry")
            DockButton(stringResource(R.string.lobby_home), actions.home, "game_stalled_home", primary = false)
        }
    }
}

/** The open sheet over the island. */
@Composable
private fun SheetContent(state: GameUiState, sheet: Sheet, idle: Boolean, actions: GameActions) {
    val view = state.view ?: return
    when (sheet) {
        Sheet.BANK -> state.geometry?.let { geo ->
            BankSheet(view, bankRates(view, geo.portCorners), state.bank, idle, actions)
        }
        Sheet.OFFER, Sheet.COUNTER -> TradeSheet(view, sheet, state.trade, idle, actions)
        Sheet.CARDS -> CardsSheet(view, idle, actions)
        Sheet.MONOPOLY -> MonopolySheet(state.monopoly, idle, actions)
        Sheet.INVENTION -> InventionSheet(view, state.invention, idle, actions)
    }
}

/** The dock: the hand, then the controls of the current decision (all enabled from `legal_actions` only). */
@Composable
private fun Dock(state: GameUiState, command: CommandState, actions: GameActions) {
    val view = state.view ?: return
    val table = state.table ?: return
    HandRow(view)
    val idle = !command.busy
    when (table.mode) {
        Mode.SETUP_SETTLEMENT, Mode.SETUP_ROAD -> {
            Hint(stringResource(R.string.dock_pick_hint))
            val settlement = table.mode == Mode.SETUP_SETTLEMENT
            DockButton(
                stringResource(if (settlement) R.string.dock_place_settlement else R.string.dock_place_road),
                actions.confirmPlacement,
                "dock_place",
                enabled = idle && table.selected != null,
            )
        }
        Mode.ROLL -> RollPanel(view, table, idle, actions)
        Mode.MAIN -> MainPanel(view, table, state.rules?.costs, idle, actions)
        Mode.ROAD_BUILDING -> RoadBuildingPanel(table, idle, actions)
        Mode.OFFERING -> OfferingPanel(view, table, idle, actions)
        Mode.RESPONDING -> offerForMe(view, state.rules?.responsesPerOffer ?: REPLIES_PER_OFFER)?.let {
            RespondingPanel(view, it, idle, actions)
        }
        Mode.DISCARD -> DiscardPanel(view, table, state.discard, idle, actions)
        Mode.ROBBER -> RobberPanel(view, table, idle, actions)
        Mode.WAITING -> if (view.pendingTrade != null) {
            OfferWatchPanel(view)
        } else {
            Hint(stringResource(R.string.dock_watching), "dock_watching")
        }
        Mode.GAME_OVER -> Hint(stringResource(R.string.dock_game_over))
    }
    ErrorLine(command.error, tag = "game_error")
}

/** Pick exactly `discard_count` cards from the hand; the server validates again. */
@Composable
private fun DiscardPanel(
    view: GameView,
    table: Table,
    draft: Map<Resource, Int>,
    idle: Boolean,
    actions: GameActions,
) {
    val hand = view.players.firstOrNull { it.seat == view.you }?.resources ?: return
    val required = table.discardCount ?: return
    val chosen = draft.values.sum()
    Column(verticalArrangement = Arrangement.spacedBy(2.dp), modifier = Modifier.testTag("discard_panel")) {
        Resources.filter { hand.count(it) > 0 }.forEach { r ->
            val n = draft[r] ?: 0
            val name = stringResource(resourceName(r))
            Row(verticalAlignment = Alignment.CenterVertically) {
                ResourceChip(r, hand.count(r) - n, "discard_left_${r.wire}")
                Spacer(Modifier.width(6.dp))
                Stepper("−", stringResource(R.string.dock_discard_less, name), "discard_minus_${r.wire}", n > 0) {
                    actions.adjustDiscard(r, -1)
                }
                Text(
                    n.toString(),
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier.width(28.dp).testTag("discard_count_${r.wire}"),
                    textAlign = TextAlign.Center,
                )
                Stepper(
                    "+",
                    stringResource(R.string.dock_discard_more, name),
                    "discard_plus_${r.wire}",
                    n < hand.count(r) && chosen < required,
                ) { actions.adjustDiscard(r, 1) }
            }
        }
    }
    DockButton(
        stringResource(R.string.dock_discard, chosen, required),
        actions.submitDiscard,
        "dock_discard",
        enabled = idle && chosen == required,
    )
}

@Composable
private fun Stepper(symbol: String, description: String, tag: String, enabled: Boolean, onClick: () -> Unit) {
    KnobButton(
        symbol,
        onClick,
        enabled,
        Modifier.size(44.dp).testTag(tag).semantics {
            contentDescription = description
        },
    )
}

/** After a tile is picked: steal from one of its victims, or just move there when it has none. */
@Composable
private fun RobberPanel(view: GameView, table: Table, idle: Boolean, actions: GameActions) {
    if (table.selected == null) {
        Hint(stringResource(R.string.dock_robber_pick))
        return
    }
    if (table.victims.isEmpty()) {
        DockButton(stringResource(R.string.dock_robber_here), { actions.moveRobber(-1) }, "dock_robber", idle)
        return
    }
    table.victims.forEach { seat ->
        val cards = view.players.firstOrNull { it.seat == seat }?.resourceCount ?: 0
        DockButton(
            pluralStringResource(R.plurals.dock_steal_from, cards, nameOf(view, seat), cards),
            { actions.moveRobber(seat) },
            "dock_steal_$seat",
            idle,
        )
    }
}

@Composable
private fun LeaveDialog(onConfirm: () -> Unit, onDismiss: () -> Unit) {
    MaterialDialog(
        title = stringResource(R.string.game_leave_confirm_title),
        body = stringResource(R.string.game_leave_confirm_body),
        confirm = stringResource(R.string.game_leave),
        confirmTag = "game_leave_confirm",
        dismiss = stringResource(R.string.cancel),
        onConfirm = onConfirm,
        onDismiss = onDismiss,
    )
}
