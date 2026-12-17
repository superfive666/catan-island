package io.github.superfive666.catanisland.ui.login

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.net.AuthConfig
import io.github.superfive666.catanisland.domain.ProfileInput
import io.github.superfive666.catanisland.ui.art.BrandTitle
import io.github.superfive666.catanisland.ui.art.MaterialInk
import io.github.superfive666.catanisland.ui.art.raised
import io.github.superfive666.catanisland.ui.common.CommandState
import io.github.superfive666.catanisland.ui.common.DockButton
import io.github.superfive666.catanisland.ui.common.ErrorLine
import io.github.superfive666.catanisland.ui.common.LandscapeFrame
import io.github.superfive666.catanisland.ui.common.UiText
import io.github.superfive666.catanisland.ui.common.walnutFieldColors
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme

/** The sign-in screen, wired to [vm]. */
@Composable
fun LoginScreen(vm: LoginViewModel, expired: Boolean) {
    val options by vm.options.collectAsStateWithLifecycle()
    val username by vm.username.collectAsStateWithLifecycle()
    val command by vm.command.collectAsStateWithLifecycle()
    val context = LocalContext.current
    LoginContent(
        options = options,
        username = username,
        command = command,
        expired = expired,
        onRetry = vm::loadOptions,
        onUsername = vm::onUsername,
        onDevLogin = vm::loginDev,
        onGoogle = { vm.loginGoogle(context) },
    )
}

/** Stateless sign-in UI: title on the stage, the server's sign-in options in the dock. */
@Composable
fun LoginContent(
    options: LoginOptions,
    username: String,
    command: CommandState,
    expired: Boolean,
    onRetry: () -> Unit,
    onUsername: (String) -> Unit,
    onDevLogin: () -> Unit,
    onGoogle: () -> Unit,
) {
    LandscapeFrame(
        stage = { TitleStage() },
        dock = {
            if (expired) Text(stringResource(R.string.login_expired), style = MaterialTheme.typography.bodySmall)
            when (options) {
                LoginOptions.Loading -> CircularProgressIndicator(
                    Modifier.testTag("login_loading"),
                    color = MaterialInk.BrassLight,
                )
                LoginOptions.Failed -> {
                    Text(stringResource(R.string.login_options_failed))
                    DockButton(stringResource(R.string.retry), onRetry, tag = "login_retry")
                }
                is LoginOptions.Ready -> ReadyOptions(options, username, command, onUsername, onDevLogin, onGoogle)
            }
            ErrorLine(command.error)
        },
    )
}

@Composable
private fun ReadyOptions(
    options: LoginOptions.Ready,
    username: String,
    command: CommandState,
    onUsername: (String) -> Unit,
    onDevLogin: () -> Unit,
    onGoogle: () -> Unit,
) {
    if (options.google) {
        DockButton(stringResource(R.string.login_google), onGoogle, tag = "login_google", enabled = !command.busy)
    }
    if (options.config.devLoginEnabled) {
        if (options.google) HorizontalDivider(color = MaterialInk.BrassMid.copy(alpha = 0.6f))
        Text(stringResource(R.string.login_dev_title), style = MaterialTheme.typography.titleSmall)
        val valid = username.isEmpty() || ProfileInput.isValidUsername(username)
        OutlinedTextField(
            value = username,
            onValueChange = onUsername,
            label = { Text(stringResource(R.string.login_dev_username)) },
            singleLine = true,
            isError = !valid,
            supportingText = if (valid) null else ({ Text(stringResource(R.string.login_username_rule)) }),
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Ascii, imeAction = ImeAction.Go),
            keyboardActions = KeyboardActions(onGo = { onDevLogin() }),
            colors = walnutFieldColors(),
            modifier = Modifier.fillMaxWidth().testTag("login_username"),
        )
        DockButton(
            stringResource(R.string.login_dev_button),
            onDevLogin,
            tag = "login_dev",
            enabled = !command.busy && ProfileInput.isValidUsername(username),
        )
    }
    if (!options.google && !options.config.devLoginEnabled) Text(stringResource(R.string.login_no_options))
}

/** The game title, shown on the stage of gate screens. */
@Composable
fun TitleStage(subtitle: String = stringResource(R.string.tagline)) {
    Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
        BrandTitle(stringResource(R.string.app_name), fontSize = 52.sp)
        Text(subtitle, style = MaterialTheme.typography.titleMedium.merge(raised(MaterialInk.Cream)))
    }
}

@Preview(widthDp = 667, heightDp = 375)
@Composable
private fun LoginPreview() {
    CatIslandTheme {
        LoginContent(
            options = LoginOptions.Ready(AuthConfig(googleClientId = "id", devLoginEnabled = true)),
            username = "ada",
            command = CommandState(error = UiText(R.string.err_network)),
            expired = false,
            onRetry = {},
            onUsername = {},
            onDevLogin = {},
            onGoogle = {},
        )
    }
}
