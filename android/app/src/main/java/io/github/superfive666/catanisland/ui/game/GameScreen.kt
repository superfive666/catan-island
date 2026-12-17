package io.github.superfive666.catanisland.ui.game

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.GameFeed
import io.github.superfive666.catanisland.ui.common.CommandState
import io.github.superfive666.catanisland.ui.common.DockButton
import io.github.superfive666.catanisland.ui.common.ErrorLine
import io.github.superfive666.catanisland.ui.common.LandscapeFrame

/**
 * Placeholder for the island table (next phase): it already renders purely from the latest pushed view, so the
 * navigation shell, reconnects and `room.closed` are exercised end to end. Home keeps the seat; Leave gives it to a
 * bot for good (GAME-RULES §10), after a confirmation.
 */
@Composable
fun GameContent(game: GameFeed?, command: CommandState, onHome: () -> Unit, onLeave: () -> Unit) {
    var confirmLeave by rememberSaveable { mutableStateOf(false) }
    LandscapeFrame(
        stage = {
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text(
                    stringResource(R.string.game_title),
                    style = MaterialTheme.typography.headlineMedium,
                    color = MaterialTheme.colorScheme.onBackground,
                )
                val view = game?.state?.view
                Text(
                    when {
                        view == null -> stringResource(R.string.game_waiting)
                        view.round == 0 -> stringResource(R.string.game_setup)
                        else -> stringResource(R.string.game_round, view.round, view.maxRounds)
                    },
                    color = MaterialTheme.colorScheme.onBackground,
                    modifier = Modifier.testTag("game_status"),
                )
                Text(stringResource(R.string.game_table_note), color = MaterialTheme.colorScheme.onBackground)
            }
        },
        dock = {
            DockButton(stringResource(R.string.lobby_home), onHome, "game_home", primary = false)
            DockButton(stringResource(R.string.game_leave), { confirmLeave = true }, "game_leave", !command.busy, false)
            ErrorLine(command.error, tag = "game_error")
        },
    )
    if (confirmLeave) {
        AlertDialog(
            onDismissRequest = { confirmLeave = false },
            title = { Text(stringResource(R.string.game_leave_confirm_title)) },
            text = { Text(stringResource(R.string.game_leave_confirm_body)) },
            confirmButton = {
                TextButton(
                    onClick = {
                        confirmLeave = false
                        onLeave()
                    },
                    modifier = Modifier.testTag("game_leave_confirm"),
                ) { Text(stringResource(R.string.game_leave)) }
            },
            dismissButton = {
                TextButton(onClick = { confirmLeave = false }) { Text(stringResource(R.string.cancel)) }
            },
        )
    }
}
