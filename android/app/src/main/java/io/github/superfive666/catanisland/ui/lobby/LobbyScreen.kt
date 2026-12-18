package io.github.superfive666.catanisland.ui.lobby

import android.content.Intent
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.net.Room
import io.github.superfive666.catanisland.data.net.RoomStatus
import io.github.superfive666.catanisland.data.net.Seat
import io.github.superfive666.catanisland.data.net.SeatKind
import io.github.superfive666.catanisland.ui.art.BrandTitle
import io.github.superfive666.catanisland.ui.art.Material
import io.github.superfive666.catanisland.ui.art.MaterialButton
import io.github.superfive666.catanisland.ui.art.MaterialInk
import io.github.superfive666.catanisland.ui.art.MaterialPanel
import io.github.superfive666.catanisland.ui.art.captionShade
import io.github.superfive666.catanisland.ui.art.raised
import io.github.superfive666.catanisland.ui.common.CommandState
import io.github.superfive666.catanisland.ui.common.DockButton
import io.github.superfive666.catanisland.ui.common.ErrorLine
import io.github.superfive666.catanisland.ui.common.LandscapeFrame
import io.github.superfive666.catanisland.ui.game.SeatToken
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme
import io.github.superfive666.catanisland.ui.theme.IslandColors

/** What the lobby can ask for. */
class LobbyActions(
    val addBot: () -> Unit = {},
    val removeBot: (Int) -> Unit = {},
    val start: () -> Unit = {},
    val pickTurnClock: (TurnClock) -> Unit = {},
    val share: () -> Unit = {},
    val home: () -> Unit = {},
    val leave: () -> Unit = {},
)

/** The lobby, wired to [vm]; [room] is the repository's room (refreshed by every `room.state` push). */
@Composable
fun LobbyScreen(vm: LobbyViewModel, room: Room, myUserId: Long, onHome: () -> Unit) {
    val command by vm.command.collectAsStateWithLifecycle()
    val turnClock by vm.turnClock.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val shareText = stringResource(R.string.lobby_share_text, room.number)
    val shareTitle = stringResource(R.string.lobby_share)
    LobbyContent(
        room = room,
        myUserId = myUserId,
        command = command,
        turnClock = turnClock,
        actions = LobbyActions(
            addBot = vm::addBot,
            removeBot = vm::removeBot,
            start = vm::start,
            pickTurnClock = vm::pickTurnClock,
            share = {
                val send = Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, shareText)
                context.startActivity(Intent.createChooser(send, shareTitle))
            },
            home = onHome,
            leave = vm::leave,
        ),
    )
}

/**
 * Stateless lobby UI: the seat table on the stage, room controls in the dock (owner controls for the host only).
 * [turnClock] is the host's pick for the start, shown as a picker to the host of an open room.
 */
@Composable
fun LobbyContent(
    room: Room,
    myUserId: Long,
    command: CommandState,
    actions: LobbyActions,
    turnClock: TurnClock = TurnClock.DEFAULT,
) {
    val isOwner = room.ownerId == myUserId
    val open = room.status == RoomStatus.OPEN
    LandscapeFrame(
        stage = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    BrandTitle(
                        stringResource(R.string.lobby_title, room.number),
                        Modifier.testTag("lobby_title"),
                        fontSize = 30.sp,
                    )
                    if (room.hasPassword) {
                        Icon(
                            Icons.Filled.Lock,
                            contentDescription = stringResource(R.string.lobby_private),
                            tint = MaterialInk.BrassLight,
                        )
                    }
                }
                Text(
                    rulesText(room),
                    style = MaterialTheme.typography.bodyLarge.merge(raised(MaterialInk.Cream)),
                    modifier = Modifier.captionShade().testTag("lobby_rules"),
                )
                // Two columns: four seats fit a landscape phone's height in two rows.
                room.seats.chunked(2).forEach { pair ->
                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        pair.forEach { seat ->
                            Box(Modifier.weight(1f)) {
                                SeatCard(
                                    seat,
                                    room,
                                    myUserId,
                                    canRemove = isOwner && open,
                                    removeEnabled = !command.busy,
                                    onRemove = actions.removeBot,
                                )
                            }
                        }
                        if (pair.size == 1) Box(Modifier.weight(1f))
                    }
                }
            }
        },
        dock = {
            if (isOwner && open) {
                TurnClockPicker(turnClock, enabled = !command.busy, onPick = actions.pickTurnClock)
                DockButton(stringResource(R.string.lobby_start), actions.start, "lobby_start", enabled = !command.busy)
                Text(stringResource(R.string.lobby_start_hint), style = MaterialTheme.typography.bodySmall)
                val hasEmpty = room.seats.any { it.kind == SeatKind.EMPTY }
                DockButton(
                    stringResource(R.string.lobby_add_bot),
                    actions.addBot,
                    "lobby_add_bot",
                    enabled = hasEmpty && !command.busy,
                    primary = false,
                )
            } else if (open) {
                Text(stringResource(R.string.lobby_wait_host), modifier = Modifier.testTag("lobby_wait_host"))
                Text(
                    stringResource(R.string.lobby_turn_by_host),
                    style = MaterialTheme.typography.bodySmall,
                    modifier = Modifier.testTag("lobby_turn_by_host"),
                )
            } else {
                Text(stringResource(R.string.lobby_starting))
            }
            DockButton(stringResource(R.string.lobby_share), actions.share, "lobby_share", primary = false)
            DockButton(stringResource(R.string.lobby_home), actions.home, "lobby_home", primary = false)
            DockButton(
                stringResource(R.string.lobby_leave),
                actions.leave,
                "lobby_leave",
                enabled = !command.busy,
                primary = false,
            )
            ErrorLine(command.error, tag = "lobby_error")
        },
    )
}

/** Seats and round limit, plus the turn clock once a game has started (the server reports it from then on). */
@Composable
private fun rulesText(room: Room): String = room.turnSeconds
    ?.let { stringResource(R.string.lobby_rules_turn, room.maxPlayers, room.maxRounds, it) }
    ?: stringResource(R.string.lobby_rules, room.maxPlayers, room.maxRounds)

/**
 * The host's turn clock, above Start in the dock: the picked tier's length in minutes, its name and seconds, then
 * the tiers as a 2 × 2 grid of buttons (the dock scrolls, so the seat table on the stage keeps its height).
 */
@Composable
private fun TurnClockPicker(picked: TurnClock, enabled: Boolean, onPick: (TurnClock) -> Unit) {
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(
            stringResource(R.string.lobby_turn_title, stringResource(picked.minutes)),
            style = MaterialTheme.typography.labelSmall,
        )
        Text(
            stringResource(R.string.lobby_turn_choice, stringResource(picked.label), picked.seconds),
            style = MaterialTheme.typography.titleSmall.merge(raised(MaterialInk.BrassLight)),
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.testTag("lobby_turn_choice"),
        )
        TurnClock.entries.chunked(2).forEach { pair ->
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                for (clock in pair) {
                    MaterialButton(
                        stringResource(R.string.lobby_turn_button, clock.seconds),
                        { onPick(clock) },
                        Modifier.weight(1f).semantics { selected = clock == picked },
                        enabled = enabled,
                        primary = clock == picked,
                        tag = "lobby_turn_${clock.seconds}",
                        fontSize = 13.sp,
                    )
                }
            }
        }
    }
}

@Composable
private fun SeatCard(
    seat: Seat,
    room: Room,
    myUserId: Long,
    canRemove: Boolean,
    removeEnabled: Boolean,
    onRemove: (Int) -> Unit,
) {
    val empty = seat.kind == SeatKind.EMPTY
    MaterialPanel(
        if (empty) Material.PARCHMENT else Material.LEATHER,
        Modifier.fillMaxWidth().heightIn(min = 64.dp).alpha(if (empty) EMPTY_SEAT_ALPHA else 1f)
            .testTag("seat_${seat.seat}"),
        rim = !empty,
        shadow = if (empty) 3.dp else 8.dp,
    ) {
        Row(Modifier.padding(horizontal = 12.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    if (!empty) SeatToken(seat.seat, 12.dp)
                    Text(
                        stringResource(R.string.lobby_seat, seat.seat + 1),
                        style = MaterialTheme.typography.labelSmall,
                    )
                }
                // Nicknames are user content: plain text only, never markup.
                Text(
                    if (empty) stringResource(R.string.lobby_seat_open) else seat.nickname.orEmpty(),
                    style = MaterialTheme.typography.titleMedium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.testTag("seat_${seat.seat}_name"),
                )
                if (!empty) Text(seatBadges(seat, room, myUserId), style = MaterialTheme.typography.labelSmall)
            }
            if (seat.kind == SeatKind.HUMAN) ConnectedDot(seat.connected != false)
            if (seat.kind == SeatKind.BOT && canRemove) {
                // Disabled while a command runs, like the other lobby controls (the runner would ignore the tap).
                IconButton(
                    onClick = { onRemove(seat.seat) },
                    enabled = removeEnabled,
                    modifier = Modifier.testTag("seat_${seat.seat}_remove"),
                ) {
                    Icon(
                        Icons.Filled.Close,
                        contentDescription = stringResource(
                            R.string.lobby_remove_bot,
                            seat.seat + 1,
                        ),
                    )
                }
            }
        }
    }
}

private const val EMPTY_SEAT_ALPHA = 0.82f

@Composable
private fun seatBadges(seat: Seat, room: Room, myUserId: Long): String = buildList {
    add(stringResource(if (seat.kind == SeatKind.BOT) R.string.lobby_kind_bot else R.string.lobby_kind_player))
    if (seat.userId != null && seat.userId == room.ownerId) add(stringResource(R.string.lobby_host))
    if (seat.userId != null && seat.userId == myUserId) add(stringResource(R.string.lobby_you))
    if (seat.kind == SeatKind.HUMAN && seat.connected == false) add(stringResource(R.string.lobby_offline))
}.joinToString(" · ")

@Composable
private fun ConnectedDot(online: Boolean) {
    Box(
        Modifier
            .size(10.dp)
            .background(if (online) IslandColors.Online else IslandColors.Offline, CircleShape),
    )
}

@Preview(widthDp = 667, heightDp = 375)
@Composable
private fun LobbyPreview() {
    CatIslandTheme {
        LobbyContent(
            room = Room(
                number = "482913",
                status = RoomStatus.OPEN,
                ownerId = 7,
                hasPassword = true,
                maxPlayers = 4,
                maxRounds = 60,
                seats = listOf(
                    Seat(0, SeatKind.HUMAN, userId = 7, nickname = "Ada", connected = true),
                    Seat(1, SeatKind.BOT, nickname = "Bot 1"),
                    Seat(2, SeatKind.EMPTY),
                    Seat(3, SeatKind.EMPTY),
                ),
            ),
            myUserId = 7,
            command = CommandState(),
            actions = LobbyActions(),
        )
    }
}
