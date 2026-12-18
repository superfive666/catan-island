package io.github.superfive666.catanisland.ui.nav

import io.github.superfive666.catanisland.data.AuthState
import io.github.superfive666.catanisland.data.net.Room
import io.github.superfive666.catanisland.data.net.RoomStatus

/** A screen on the back stack. */
sealed interface Screen {
    /** Checking a saved session. */
    data object Restoring : Screen

    /** A saved session the server could not confirm yet. */
    data object Offline : Screen

    data class Login(val expired: Boolean) : Screen
    data object Home : Screen
    data class Lobby(val number: String) : Screen
    data class Game(val number: String) : Screen

    /** The results of room [number]'s finished game (the room itself is gone). */
    data class Results(val number: String) : Screen
    data object Profile : Screen

    /** Who made the art and type, and their licences. */
    data object Credits : Screen

    /** The player's settings (sound on or off, the app language). */
    data object Settings : Screen
}

/** The back stack; [top] is shown. Never empty. */
data class NavState(val stack: List<Screen>) {
    init {
        require(stack.isNotEmpty()) { "empty back stack" } // i18n-exempt: a programming error, never shown
    }

    val top: Screen get() = stack.last()

    /** True if Back pops a screen (false: Back leaves the app). */
    val canGoBack: Boolean get() = stack.size > 1
}

/**
 * Pure navigation rules: login gating from [AuthState], room screens from the caller's room. Screens never navigate
 * to a room screen for a room the client does not hold.
 *
 * - Not signed in: the stack is exactly one gate screen (restoring, offline or login).
 * - Signed in: Home is the root. Entering a room (create, join, or a room found at sign-in) pushes its screen;
 *   a room that starts its game turns its Lobby into Game in place; a room that ends drops its screens (back Home),
 *   except that a finished game the client still holds ([finished]) turns its Game into Results in place. Results
 *   stay until that game is dismissed.
 * - Backing out of a room screen keeps the seat: Home shows the room card to return to it.
 */
object Navigation {
    /** The stack before anything is known. */
    val initial = NavState(listOf(Screen.Restoring))

    /**
     * Applies the current [auth] and room ([previous] -> [room]) to [nav]; [finished] is the room number of the held
     * finished game, if any.
     */
    fun reconcile(nav: NavState, auth: AuthState, previous: Room?, room: Room?, finished: String? = null): NavState {
        val gate = when (auth) {
            AuthState.Restoring -> Screen.Restoring
            is AuthState.Unreachable -> Screen.Offline
            is AuthState.SignedOut -> Screen.Login(auth.expired)
            is AuthState.SignedIn -> null
        }
        if (gate != null) return NavState(listOf(gate))
        val base = if (nav.stack.first() == Screen.Home) nav.stack else listOf(Screen.Home)
        val target = room?.let(::roomScreen)
        val kept = base.mapNotNull { screen ->
            when {
                screen is Screen.Results -> screen.takeIf { it.number == finished }
                !screen.isRoomScreen() -> screen
                target != null && screen.roomNumber() == target.roomNumber() -> target
                screen is Screen.Game && screen.number == finished -> Screen.Results(finished)
                else -> null
            }
        }.dedupeAdjacent()
        val entered = target != null && previous?.number != room.number
        return NavState(if (entered && kept.last() != target) kept + target!! else kept)
    }

    /**
     * Opens [screen] on top (Profile, Credits or Settings from anywhere signed in, a held room's screen only from
     * Home).
     */
    fun open(nav: NavState, screen: Screen): NavState = if (nav.top == screen ||
        nav.top !is Screen.Home &&
        screen !is Screen.Profile &&
        screen !is Screen.Credits &&
        screen !is Screen.Settings
    ) {
        nav
    } else {
        NavState(nav.stack + screen)
    }

    /** Pops the top screen; unchanged at the root. */
    fun back(nav: NavState): NavState = if (nav.canGoBack) NavState(nav.stack.dropLast(1)) else nav

    /** The screen for [room]: the game once it plays, the lobby before. */
    fun roomScreen(room: Room): Screen = if (room.status ==
        RoomStatus.PLAYING
    ) {
        Screen.Game(room.number)
    } else {
        Screen.Lobby(room.number)
    }

    private fun Screen.isRoomScreen() = this is Screen.Lobby || this is Screen.Game

    private fun Screen.roomNumber(): String? = when (this) {
        is Screen.Lobby -> number
        is Screen.Game -> number
        else -> null
    }

    private fun List<Screen>.dedupeAdjacent(): List<Screen> = filterIndexed { i, s -> i == 0 || this[i - 1] != s }
}
