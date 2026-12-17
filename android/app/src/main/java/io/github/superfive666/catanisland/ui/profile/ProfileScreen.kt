package io.github.superfive666.catanisland.ui.profile

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.net.Gender
import io.github.superfive666.catanisland.data.net.User
import io.github.superfive666.catanisland.data.net.UserStats
import io.github.superfive666.catanisland.ui.art.BrandTitle
import io.github.superfive666.catanisland.ui.art.Material
import io.github.superfive666.catanisland.ui.art.MaterialInk
import io.github.superfive666.catanisland.ui.art.MaterialPanel
import io.github.superfive666.catanisland.ui.art.raised
import io.github.superfive666.catanisland.ui.common.CommandState
import io.github.superfive666.catanisland.ui.common.DockButton
import io.github.superfive666.catanisland.ui.common.ErrorLine
import io.github.superfive666.catanisland.ui.common.LandscapeFrame
import io.github.superfive666.catanisland.ui.common.walnutFieldColors
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme

/** The profile screen, wired to [vm]. */
@Composable
fun ProfileScreen(vm: ProfileViewModel, user: User, onBack: () -> Unit, onCredits: () -> Unit = {}) {
    val nickname by vm.nickname.collectAsStateWithLifecycle()
    val saved by vm.saved.collectAsStateWithLifecycle()
    val command by vm.command.collectAsStateWithLifecycle()
    ProfileContent(
        user = user,
        nickname = nickname,
        nicknameValid = vm.nicknameValid(nickname),
        saved = saved,
        command = command,
        onNickname = vm::onNickname,
        onSave = vm::save,
        onSignOut = vm::signOut,
        onBack = onBack,
        onCredits = onCredits,
    )
}

/** Stateless profile UI: the record on the stage, nickname editing and sign-out in the dock. */
@Composable
fun ProfileContent(
    user: User,
    nickname: String,
    nicknameValid: Boolean,
    saved: Boolean,
    command: CommandState,
    onNickname: (String) -> Unit,
    onSave: () -> Unit,
    onSignOut: () -> Unit,
    onBack: () -> Unit,
    onCredits: () -> Unit = {},
) {
    LandscapeFrame(
        stage = {
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(16.dp),
            ) {
                BrandTitle(stringResource(R.string.profile_title), fontSize = 34.sp)
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    StatTile(stringResource(R.string.profile_games), user.stats.gamesPlayed, "stat_games")
                    StatTile(stringResource(R.string.profile_wins), user.stats.wins, "stat_wins")
                    StatTile(stringResource(R.string.profile_losses), user.stats.losses, "stat_losses")
                }
            }
        },
        dock = {
            OutlinedTextField(
                value = nickname,
                onValueChange = onNickname,
                label = { Text(stringResource(R.string.profile_nickname)) },
                singleLine = true,
                isError = !nicknameValid,
                supportingText = {
                    Text(stringResource(if (saved) R.string.profile_saved else R.string.profile_nickname_rule))
                },
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                colors = walnutFieldColors(),
                modifier = Modifier.fillMaxWidth().testTag("profile_nickname"),
            )
            DockButton(
                stringResource(R.string.profile_save),
                onSave,
                "profile_save",
                enabled = nicknameValid && nickname.trim() != user.nickname && !command.busy,
            )
            DockButton(stringResource(R.string.back), onBack, "profile_back", primary = false)
            DockButton(stringResource(R.string.credits_open), onCredits, "profile_credits", primary = false)
            DockButton(stringResource(R.string.sign_out), onSignOut, "profile_sign_out", !command.busy, primary = false)
            ErrorLine(command.error, tag = "profile_error")
        },
    )
}

@Composable
private fun StatTile(label: String, value: Int, tag: String) {
    MaterialPanel(Material.LEATHER, Modifier.widthIn(min = 96.dp), rim = true, shadow = 8.dp) {
        Column(Modifier.padding(16.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            Text(
                "$value",
                style = MaterialTheme.typography.headlineMedium.merge(raised(MaterialInk.BrassLight)),
                modifier = Modifier.testTag(tag),
            )
            Text(label, style = MaterialTheme.typography.labelMedium)
        }
    }
}

@Preview(widthDp = 667, heightDp = 375)
@Composable
private fun ProfilePreview() {
    CatIslandTheme {
        ProfileContent(
            user = User(7, "Ada", Gender.UNSPECIFIED, UserStats(3, 1, 2)),
            nickname = "Ada",
            nicknameValid = true,
            saved = false,
            command = CommandState(),
            onNickname = {},
            onSave = {},
            onSignOut = {},
            onBack = {},
        )
    }
}
