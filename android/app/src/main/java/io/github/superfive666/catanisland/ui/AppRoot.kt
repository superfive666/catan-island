package io.github.superfive666.catanisland.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import io.github.superfive666.catanisland.AppContainer
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.AuthState
import io.github.superfive666.catanisland.data.Notice
import io.github.superfive666.catanisland.data.net.CloseReason
import io.github.superfive666.catanisland.data.net.ConnectionState
import io.github.superfive666.catanisland.i18n.ProvideLanguage
import io.github.superfive666.catanisland.ui.art.Material
import io.github.superfive666.catanisland.ui.art.MaterialButton
import io.github.superfive666.catanisland.ui.art.MaterialInk
import io.github.superfive666.catanisland.ui.art.MaterialPanel
import io.github.superfive666.catanisland.ui.common.DockButton
import io.github.superfive666.catanisland.ui.common.LandscapeFrame
import io.github.superfive666.catanisland.ui.credits.CreditsScreen
import io.github.superfive666.catanisland.ui.game.GameOverContent
import io.github.superfive666.catanisland.ui.game.GameScreen
import io.github.superfive666.catanisland.ui.game.GameViewModel
import io.github.superfive666.catanisland.ui.home.HomeScreen
import io.github.superfive666.catanisland.ui.home.HomeViewModel
import io.github.superfive666.catanisland.ui.lobby.LobbyScreen
import io.github.superfive666.catanisland.ui.lobby.LobbyViewModel
import io.github.superfive666.catanisland.ui.login.LoginScreen
import io.github.superfive666.catanisland.ui.login.LoginViewModel
import io.github.superfive666.catanisland.ui.login.TitleStage
import io.github.superfive666.catanisland.ui.nav.Navigation
import io.github.superfive666.catanisland.ui.nav.Screen
import io.github.superfive666.catanisland.ui.profile.ProfileScreen
import io.github.superfive666.catanisland.ui.profile.ProfileViewModel
import io.github.superfive666.catanisland.ui.settings.SettingsScreen
import io.github.superfive666.catanisland.ui.settings.SettingsViewModel
import kotlinx.coroutines.launch

/** Root of the UI, in the player's language: the back stack's top screen, the reconnect banner and one-off notices. */
@Composable
fun AppRoot(container: AppContainer) {
    val language by container.language.current.collectAsStateWithLifecycle()
    ProvideLanguage(language) { AppScreens(container) }
}

@Composable
private fun AppScreens(container: AppContainer) {
    val repo = container.repository
    val app: AppViewModel = viewModel { AppViewModel(repo) }
    val nav by app.nav.collectAsStateWithLifecycle()
    val auth by repo.auth.collectAsStateWithLifecycle()
    val snackbar = remember { SnackbarHostState() }
    // The latest context, so a notice after a language switch is worded in the new language.
    val context by rememberUpdatedState(LocalContext.current)
    LaunchedEffect(repo) {
        repo.notices.collect { snackbar.showSnackbar(context.getString(noticeText(it))) }
    }
    BackHandler(enabled = nav.canGoBack) { app.back() }

    Box(Modifier.fillMaxSize()) {
        ScreenContent(nav.top, container, auth, app)
        if (auth is AuthState.SignedIn) ConnectionBanner(container, Modifier.align(Alignment.TopCenter))
        SnackbarHost(snackbar, Modifier.align(Alignment.BottomStart).safeDrawingPadding()) { data ->
            MaterialPanel(Material.PARCHMENT, Modifier.padding(12.dp), rim = true) {
                Text(data.visuals.message, Modifier.padding(horizontal = 14.dp, vertical = 10.dp))
            }
        }
    }
}

@Composable
private fun ScreenContent(screen: Screen, container: AppContainer, auth: AuthState, app: AppViewModel) {
    val repo = container.repository
    val roomGame by repo.roomGame.collectAsStateWithLifecycle()
    val user = (auth as? AuthState.SignedIn)?.user
    when (screen) {
        Screen.Restoring -> LandscapeFrame(
            stage = { TitleStage(stringResource(R.string.restoring)) },
            dock = { CircularProgressIndicator(color = MaterialInk.BrassLight) },
        )
        Screen.Offline -> LandscapeFrame(
            stage = { TitleStage(stringResource(R.string.offline_title)) },
            dock = {
                Text(stringResource(R.string.offline_body))
                DockButton(stringResource(R.string.retry), repo::reconnectNow, "offline_retry")
                val signOut = rememberCommand { repo.logout() }
                DockButton(stringResource(R.string.sign_out), signOut, "offline_sign_out", primary = false)
            },
        )
        is Screen.Login -> LoginScreen(viewModel { LoginViewModel(repo, container.api) }, screen.expired)
        Screen.Home -> if (user != null) {
            HomeScreen(
                vm = viewModel { HomeViewModel(repo) },
                user = user,
                room = roomGame.room,
                openRoom = { roomGame.room?.let { app.open(Navigation.roomScreen(it)) } },
                openProfile = { app.open(Screen.Profile) },
                openCredits = { app.open(Screen.Credits) },
                openSettings = { app.open(Screen.Settings) },
            )
        }
        is Screen.Lobby -> {
            val room = roomGame.room
            if (user != null && room != null && room.number == screen.number) {
                LobbyScreen(viewModel { LobbyViewModel(repo) }, room, user.id, onHome = app::back)
            }
        }
        is Screen.Game -> GameScreen(
            viewModel(key = "game-${screen.number}") {
                GameViewModel(repo, screen.number, sounds = container.sounds)
            },
            app::back,
        )
        is Screen.Results -> roomGame.finished?.takeIf { it.roomNumber == screen.number }?.let { finished ->
            val dismiss = rememberCommand { repo.dismissResults() }
            val view = finished.feed.state.view
            GameOverContent(view, view.winnerSeat ?: finished.result?.winnerSeat, finished.result?.reason, dismiss)
        }
        Screen.Profile -> if (user != null) {
            ProfileScreen(
                viewModel(key = "profile-${user.id}") {
                    ProfileViewModel(repo, user.nickname)
                },
                user,
                app::back,
                onCredits = { app.open(Screen.Credits) },
            )
        }
        Screen.Credits -> CreditsScreen(app::back)
        Screen.Settings -> SettingsScreen(
            viewModel { SettingsViewModel(container.sounds, container.language) },
            app::back,
        )
    }
}

/** A click handler that runs [block] in the composition's scope (for commands that cannot fail, like sign-out). */
@Composable
private fun rememberCommand(block: suspend () -> Unit): () -> Unit {
    val scope = rememberCoroutineScope()
    return { scope.launch { block() } }
}

/** Shown while the socket is down after a failure: the state may be stale until the reconnect's snapshot arrives. */
@Composable
private fun ConnectionBanner(container: AppContainer, modifier: Modifier) {
    val state by container.repository.connection.collectAsStateWithLifecycle()
    val down = when (val s = state) {
        is ConnectionState.Waiting -> true
        is ConnectionState.Connecting -> s.attempt > 0
        else -> false
    }
    if (!down) return
    MaterialPanel(
        Material.WALNUT,
        modifier
            .safeDrawingPadding()
            .padding(top = 4.dp)
            .testTag("connection_banner")
            .semantics { liveRegion = LiveRegionMode.Polite },
        rim = true,
    ) {
        Row(
            Modifier.padding(horizontal = 12.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text(stringResource(R.string.conn_reconnecting))
            MaterialButton(
                stringResource(R.string.conn_retry_now),
                container.repository::reconnectNow,
                fontSize = 12.sp,
            )
        }
    }
}

private fun noticeText(notice: Notice): Int = when (notice) {
    Notice.RoomEndedAway -> R.string.notice_ended_away
    is Notice.RoomClosed -> when (notice.reason) {
        CloseReason.OWNER_LEFT -> R.string.notice_owner_left
        CloseReason.IDLE -> R.string.notice_idle
        CloseReason.FINISHED -> R.string.notice_finished
        CloseReason.ABANDONED, CloseReason.QUARANTINED, CloseReason.UNKNOWN -> R.string.notice_room_closed
    }
}
