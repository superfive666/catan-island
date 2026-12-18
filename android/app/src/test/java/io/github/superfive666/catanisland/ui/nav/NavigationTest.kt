package io.github.superfive666.catanisland.ui.nav

import io.github.superfive666.catanisland.data.AuthState
import io.github.superfive666.catanisland.data.net.ApiException
import io.github.superfive666.catanisland.data.net.Gender
import io.github.superfive666.catanisland.data.net.RoomStatus
import io.github.superfive666.catanisland.data.net.User
import io.github.superfive666.catanisland.data.net.UserStats
import io.github.superfive666.catanisland.testing.Samples.room
import java.io.IOException
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test

class NavigationTest {
    private val signedIn = AuthState.SignedIn(User(7, "Ada", Gender.UNSPECIFIED, UserStats(0, 0, 0)))
    private val home = NavState(listOf(Screen.Home))

    @Test
    fun gating_withoutASession_showsOnlyTheGate() {
        val deep = NavState(listOf(Screen.Home, Screen.Lobby("482913")))
        assertEquals(listOf(Screen.Restoring), Navigation.reconcile(deep, AuthState.Restoring, null, room()).stack)
        assertEquals(listOf(Screen.Login(false)), Navigation.reconcile(deep, AuthState.SignedOut(), null, room()).stack)
        assertEquals(
            listOf(Screen.Login(true)),
            Navigation.reconcile(deep, AuthState.SignedOut(true), null, null).stack,
        )
        val unreachable = AuthState.Unreachable(ApiException.Network(IOException()))
        assertEquals(listOf(Screen.Offline), Navigation.reconcile(deep, unreachable, null, null).stack)
    }

    @Test
    fun signingIn_landsOnHome() {
        val nav = Navigation.reconcile(NavState(listOf(Screen.Login(false))), signedIn, null, null)
        assertEquals(listOf(Screen.Home), nav.stack)
        assertFalse(nav.canGoBack)
    }

    @Test
    fun enteringARoom_pushesItsLobby_andStartingTurnsItIntoTheGame() {
        val lobby = Navigation.reconcile(home, signedIn, null, room())
        assertEquals(listOf(Screen.Home, Screen.Lobby("482913")), lobby.stack)
        val game = Navigation.reconcile(lobby, signedIn, room(), room(status = RoomStatus.PLAYING))
        assertEquals(listOf(Screen.Home, Screen.Game("482913")), game.stack)
    }

    @Test
    fun aRoomFoundAtSignIn_whileAlreadyPlaying_opensTheGame() {
        val nav = Navigation.reconcile(home, signedIn, null, room(status = RoomStatus.PLAYING))
        assertEquals(Screen.Game("482913"), nav.top)
    }

    @Test
    fun backingOutKeepsTheSeat_andRoomUpdatesDoNotPullTheUserBack() {
        val lobby = Navigation.reconcile(home, signedIn, null, room())
        val backHome = Navigation.back(lobby)
        assertEquals(listOf(Screen.Home), backHome.stack)
        assertEquals(backHome, Navigation.reconcile(backHome, signedIn, room(), room()))
        assertEquals(backHome, Navigation.reconcile(backHome, signedIn, room(), room(status = RoomStatus.PLAYING)))
        val reopened = Navigation.open(backHome, Navigation.roomScreen(room(status = RoomStatus.PLAYING)))
        assertEquals(Screen.Game("482913"), reopened.top)
    }

    @Test
    fun aClosedRoom_returnsHome() {
        val lobby = NavState(listOf(Screen.Home, Screen.Lobby("482913")))
        assertEquals(listOf(Screen.Home), Navigation.reconcile(lobby, signedIn, room(), null).stack)
        val game = NavState(listOf(Screen.Home, Screen.Game("482913")))
        assertEquals(listOf(Screen.Home), Navigation.reconcile(game, signedIn, room(), null).stack)
    }

    @Test
    fun aFinishedGame_turnsTheGameIntoResults_untilDismissed() {
        val game = NavState(listOf(Screen.Home, Screen.Game("482913")))
        val playing = room(status = RoomStatus.PLAYING)
        val results = Navigation.reconcile(game, signedIn, playing, null, finished = "482913")
        assertEquals(listOf(Screen.Home, Screen.Results("482913")), results.stack)
        // Stays while the finished game is held, whatever else happens.
        assertEquals(results, Navigation.reconcile(results, signedIn, null, null, finished = "482913"))
        // Dismissed: back home.
        assertEquals(listOf(Screen.Home), Navigation.reconcile(results, signedIn, null, null, finished = null).stack)
        // A finished game of another room does not hijack this one's close.
        assertEquals(
            listOf(Screen.Home),
            Navigation.reconcile(game, signedIn, playing, null, finished = "111111").stack,
        )
        // Away from the table (Home), nothing opens by itself.
        assertEquals(home, Navigation.reconcile(home, signedIn, playing, null, finished = "482913"))
    }

    @Test
    fun profile_opensFromHome_andBackReturns() {
        val profile = Navigation.open(home, Screen.Profile)
        assertEquals(listOf(Screen.Home, Screen.Profile), profile.stack)
        assertEquals(profile, Navigation.open(profile, Screen.Profile))
        assertEquals(profile, Navigation.open(profile, Screen.Lobby("482913")))
        assertEquals(home, Navigation.back(profile))
        assertEquals(home, Navigation.back(home))
    }

    @Test
    fun credits_openFromHomeOrProfile_andBackReturns() {
        val credits = Navigation.open(home, Screen.Credits)
        assertEquals(listOf(Screen.Home, Screen.Credits), credits.stack)
        assertEquals(credits, Navigation.open(credits, Screen.Credits))
        val fromProfile = Navigation.open(Navigation.open(home, Screen.Profile), Screen.Credits)
        assertEquals(listOf(Screen.Home, Screen.Profile, Screen.Credits), fromProfile.stack)
        assertEquals(home, Navigation.back(credits))
    }

    @Test
    fun settings_openFromHomeOrAnyScreen_once_andBackReturns() {
        val settings = Navigation.open(home, Screen.Settings)
        assertEquals(listOf(Screen.Home, Screen.Settings), settings.stack)
        assertEquals(settings, Navigation.open(settings, Screen.Settings))
        assertEquals(settings, Navigation.open(settings, Screen.Lobby("482913"))) // rooms only from Home
        val fromProfile = Navigation.open(Navigation.open(home, Screen.Profile), Screen.Settings)
        assertEquals(listOf(Screen.Home, Screen.Profile, Screen.Settings), fromProfile.stack)
        assertEquals(home, Navigation.back(settings))
    }

    @Test
    fun enteringARoomFromProfile_stacksTheLobbyOnTop() {
        val profile = Navigation.open(home, Screen.Profile)
        val nav = Navigation.reconcile(profile, signedIn, null, room())
        assertEquals(listOf(Screen.Home, Screen.Profile, Screen.Lobby("482913")), nav.stack)
    }
}
