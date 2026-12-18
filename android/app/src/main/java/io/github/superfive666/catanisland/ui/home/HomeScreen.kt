package io.github.superfive666.catanisland.ui.home

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Slider
import androidx.compose.material3.SliderDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.net.Gender
import io.github.superfive666.catanisland.data.net.MAX_PLAYERS
import io.github.superfive666.catanisland.data.net.MAX_ROUNDS
import io.github.superfive666.catanisland.data.net.MIN_PLAYERS
import io.github.superfive666.catanisland.data.net.MIN_ROUNDS
import io.github.superfive666.catanisland.data.net.Room
import io.github.superfive666.catanisland.data.net.RoomStatus
import io.github.superfive666.catanisland.data.net.SeatKind
import io.github.superfive666.catanisland.data.net.User
import io.github.superfive666.catanisland.data.net.UserStats
import io.github.superfive666.catanisland.ui.art.BrandTitle
import io.github.superfive666.catanisland.ui.art.IslandVignette
import io.github.superfive666.catanisland.ui.art.MaterialButton
import io.github.superfive666.catanisland.ui.art.MaterialInk
import io.github.superfive666.catanisland.ui.art.captionShade
import io.github.superfive666.catanisland.ui.art.engraved
import io.github.superfive666.catanisland.ui.art.raised
import io.github.superfive666.catanisland.ui.common.CommandState
import io.github.superfive666.catanisland.ui.common.DigitField
import io.github.superfive666.catanisland.ui.common.DockButton
import io.github.superfive666.catanisland.ui.common.ErrorLine
import io.github.superfive666.catanisland.ui.common.LandscapeFrame
import io.github.superfive666.catanisland.ui.common.ParchmentCard
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme

/** What the home screen can ask for. */
class HomeActions(
    val openPanel: (HomePanel) -> Unit = {},
    val dismiss: () -> Unit = {},
    val onMaxPlayers: (Int) -> Unit = {},
    val onMaxRounds: (Int) -> Unit = {},
    val onCreatePassword: (String) -> Unit = {},
    val submitCreate: () -> Unit = {},
    val onJoinNumber: (String) -> Unit = {},
    val onJoinPassword: (String) -> Unit = {},
    val submitJoin: () -> Unit = {},
    val openRoom: () -> Unit = {},
    val openProfile: () -> Unit = {},
    val openCredits: () -> Unit = {},
    val openSettings: () -> Unit = {},
)

/** The home screen, wired to [vm]; [room] is the caller's current room, if any. */
@Composable
fun HomeScreen(
    vm: HomeViewModel,
    user: User,
    room: Room?,
    openRoom: () -> Unit,
    openProfile: () -> Unit,
    openCredits: () -> Unit,
    openSettings: () -> Unit,
) {
    val panel by vm.panel.collectAsStateWithLifecycle()
    val create by vm.create.collectAsStateWithLifecycle()
    val join by vm.join.collectAsStateWithLifecycle()
    val command by vm.command.collectAsStateWithLifecycle()
    BackHandler(enabled = panel != null) { vm.dismiss() }
    HomeContent(
        user = user,
        room = room,
        panel = panel,
        create = create,
        join = join,
        command = command,
        actions = HomeActions(
            openPanel = vm::open,
            dismiss = vm::dismiss,
            onMaxPlayers = vm::onMaxPlayers,
            onMaxRounds = vm::onMaxRounds,
            onCreatePassword = vm::onCreatePassword,
            submitCreate = vm::submitCreate,
            onJoinNumber = vm::onJoinNumber,
            onJoinPassword = vm::onJoinPassword,
            submitJoin = vm::submitJoin,
            openRoom = openRoom,
            openProfile = openProfile,
            openCredits = openCredits,
            openSettings = openSettings,
        ),
    )
}

/**
 * Stateless home UI. By default: greeting, record and the current room card on the stage; create / join / profile /
 * settings / credits in the dock. The create and join forms replace the stage (fields) and the dock (confirm / cancel) instead of opening
 * a dialog: on a landscape phone the keyboard takes most of the height, and a centred dialog would be squashed.
 */
@Composable
fun HomeContent(
    user: User,
    room: Room?,
    panel: HomePanel?,
    create: CreateForm,
    join: JoinForm,
    command: CommandState,
    actions: HomeActions,
) {
    when (panel) {
        HomePanel.CREATE -> FormFrame(
            form = { CreateFields(create, actions) },
            confirm = stringResource(R.string.create_confirm),
            confirmTag = "create_confirm",
            canConfirm = create.canSubmit && !command.busy,
            onConfirm = actions.submitCreate,
            command = command,
            onCancel = actions.dismiss,
        )
        HomePanel.JOIN -> FormFrame(
            form = { JoinFields(join, actions) },
            confirm = stringResource(R.string.join_confirm),
            confirmTag = "join_confirm",
            canConfirm = join.canSubmit && !command.busy,
            onConfirm = actions.submitJoin,
            command = command,
            onCancel = actions.dismiss,
        )
        null -> LandscapeFrame(
            stage = { Overview(user, room, actions.openRoom) },
            dock = {
                val free = room == null
                DockButton(
                    stringResource(R.string.home_create),
                    { actions.openPanel(HomePanel.CREATE) },
                    "home_create",
                    enabled = free,
                )
                DockButton(
                    stringResource(R.string.home_join),
                    { actions.openPanel(HomePanel.JOIN) },
                    "home_join",
                    enabled = free,
                )
                if (!free) Text(stringResource(R.string.home_in_room_hint), style = MaterialTheme.typography.bodySmall)
                DockButton(stringResource(R.string.home_profile), actions.openProfile, "home_profile", primary = false)
                DockButton(
                    stringResource(R.string.home_settings),
                    actions.openSettings,
                    "home_settings",
                    primary = false,
                )
                DockButton(stringResource(R.string.credits_open), actions.openCredits, "home_credits", primary = false)
            },
        )
    }
}

@Composable
private fun Overview(user: User, room: Room?, openRoom: () -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(10.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        BrandTitle(stringResource(R.string.app_name))
        Text(
            stringResource(R.string.home_greeting, user.nickname),
            style = MaterialTheme.typography.headlineSmall.merge(raised(MaterialInk.Cream)),
            modifier = Modifier.testTag("home_greeting"),
        )
        Text(
            stringResource(R.string.home_stats, user.stats.gamesPlayed, user.stats.wins, user.stats.losses),
            style = MaterialTheme.typography.bodyLarge.merge(raised(MaterialInk.Cream)),
            modifier = Modifier.captionShade(),
        )
        if (room != null) {
            CurrentRoomCard(room, openRoom)
        } else {
            IslandVignette(Modifier.width(380.dp).height(128.dp))
        }
    }
}

@Composable
private fun CurrentRoomCard(room: Room, onOpen: () -> Unit) {
    ParchmentCard(Modifier.widthIn(max = 360.dp).testTag("home_room_card")) {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(stringResource(R.string.home_current_room, room.number), style = MaterialTheme.typography.titleMedium)
            val taken = room.seats.count { it.kind != SeatKind.EMPTY }
            Text(
                if (room.status == RoomStatus.PLAYING) {
                    stringResource(R.string.home_room_playing)
                } else {
                    stringResource(R.string.home_room_waiting, taken, room.maxPlayers)
                },
            )
            MaterialButton(stringResource(R.string.home_room_return), onOpen, tag = "home_room_return")
        }
    }
}

/** A form on the stage, with its confirm / cancel buttons and the last error in the dock. */
@Composable
private fun FormFrame(
    form: @Composable () -> Unit,
    confirm: String,
    confirmTag: String,
    canConfirm: Boolean,
    onConfirm: () -> Unit,
    command: CommandState,
    onCancel: () -> Unit,
) {
    LandscapeFrame(
        stage = { ParchmentCard(Modifier.widthIn(max = 480.dp)) { Column { form() } } },
        dock = {
            DockButton(confirm, onConfirm, confirmTag, enabled = canConfirm)
            DockButton(stringResource(R.string.cancel), onCancel, "form_cancel", primary = false)
            ErrorLine(command.error, tag = "form_error")
        },
    )
}

@Composable
private fun CreateFields(form: CreateForm, actions: HomeActions) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(
            stringResource(R.string.create_title),
            style = MaterialTheme.typography.titleLarge.merge(engraved(MaterialInk.Ink)),
        )
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            Text(stringResource(R.string.create_players))
            for (n in MIN_PLAYERS..MAX_PLAYERS) {
                MaterialButton(
                    "$n",
                    { actions.onMaxPlayers(n) },
                    Modifier.width(56.dp).semantics { selected = form.maxPlayers == n },
                    primary = form.maxPlayers == n,
                    tag = "create_players_$n",
                )
            }
        }
        Text(stringResource(R.string.create_rounds, form.maxRounds))
        Slider(
            value = form.maxRounds.toFloat(),
            onValueChange = { actions.onMaxRounds(Math.round(it / ROUND_STEP) * ROUND_STEP) },
            valueRange = MIN_ROUNDS.toFloat()..MAX_ROUNDS.toFloat(),
            steps = (MAX_ROUNDS - MIN_ROUNDS) / ROUND_STEP - 1,
            colors = SliderDefaults.colors(
                thumbColor = MaterialInk.BrassMid,
                activeTrackColor = MaterialInk.BrassDark,
                inactiveTrackColor = MaterialInk.Ink.copy(alpha = 0.25f),
                activeTickColor = MaterialInk.BrassLight,
                inactiveTickColor = MaterialInk.Ink.copy(alpha = 0.4f),
            ),
            modifier = Modifier.fillMaxWidth().testTag("create_rounds"),
        )
        DigitField(
            value = form.password,
            onValue = actions.onCreatePassword,
            label = stringResource(R.string.create_password),
            rule = stringResource(R.string.input_password_rule),
            valid = form.passwordValid,
            tag = "create_password",
            secret = true,
        )
    }
}

@Composable
private fun JoinFields(form: JoinForm, actions: HomeActions) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(
            stringResource(R.string.join_title),
            style = MaterialTheme.typography.titleLarge.merge(engraved(MaterialInk.Ink)),
        )
        // Side by side: the stage has width to spare and, with the keyboard up, little height.
        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Column(Modifier.weight(1f)) {
                DigitField(
                    value = form.number,
                    onValue = actions.onJoinNumber,
                    label = stringResource(R.string.join_number),
                    rule = stringResource(R.string.input_number_rule),
                    valid = form.numberValid,
                    tag = "join_number",
                )
            }
            Column(Modifier.weight(1f)) {
                DigitField(
                    value = form.password,
                    onValue = actions.onJoinPassword,
                    label = stringResource(R.string.join_password),
                    rule = stringResource(R.string.input_password_rule),
                    valid = form.passwordValid,
                    tag = "join_password",
                    secret = true,
                )
            }
        }
    }
}

private const val ROUND_STEP = 10

@Preview(widthDp = 667, heightDp = 375)
@Composable
private fun HomePreview() {
    CatIslandTheme {
        HomeContent(
            user = User(7, "Ada", Gender.UNSPECIFIED, UserStats(3, 1, 2)),
            room = null,
            panel = null,
            create = CreateForm(),
            join = JoinForm(),
            command = CommandState(),
            actions = HomeActions(),
        )
    }
}

@Preview(widthDp = 667, heightDp = 375)
@Composable
private fun CreatePreview() {
    CatIslandTheme {
        HomeContent(
            user = User(7, "Ada", Gender.UNSPECIFIED, UserStats(3, 1, 2)),
            room = null,
            panel = HomePanel.CREATE,
            create = CreateForm(),
            join = JoinForm(),
            command = CommandState(),
            actions = HomeActions(),
        )
    }
}
