package io.github.superfive666.catanisland.ui

import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import io.github.superfive666.catanisland.AppContainer
import io.github.superfive666.catanisland.data.net.CreateRoomRequest
import io.github.superfive666.catanisland.testing.FakeServer
import io.github.superfive666.catanisland.testing.MemorySessionStore
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * The whole app (real container, ApiClient, WebSocket, repository, ViewModels and screens) against the local fake
 * server, on a landscape phone-sized window.
 */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], qualifiers = "w800dp-h400dp-land")
class AppFlowTest {
    @get:Rule
    val compose = createComposeRule()

    private val server = FakeServer()
    private lateinit var container: AppContainer

    @Before
    fun setUp() {
        server.writeReplyDelayMs = WRITE_REPLY_LAG_MS
        server.start()
        container = AppContainer(server.url, MemorySessionStore())
        compose.setContent { CatIslandTheme { AppRoot(container) } }
        container.appScope.launch { container.repository.restore() }
    }

    @After
    fun tearDown() {
        container.repository.pauseRealtime()
        server.shutdown()
    }

    @Test
    fun signedOut_onlyTheLoginGateIsReachable() {
        compose.waitFor(hasTestTag("login_username"))
        compose.onNodeWithTag("home_create").assertDoesNotExist()
        compose.onNodeWithTag("login_google").assertDoesNotExist() // the server has no Google client id
        compose.onNodeWithTag("login_dev").assertIsNotEnabled()
        compose.onNodeWithTag("login_username").performTextInput("ab")
        compose.onNodeWithText("3–20 characters: a–z, 0–9 or _").assertExists()
        compose.onNodeWithTag("login_dev").assertIsNotEnabled()
    }

    @Test
    fun devLogin_createRoom_lobbyRefreshesLive_thenClosesBackHome() {
        signIn("ada")

        compose.onNodeWithTag("home_create").performClick()
        compose.onNodeWithTag("create_players_3").performClick()
        compose.onNodeWithTag("create_confirm").performClick()

        compose.waitFor(hasTestTag("lobby_title"))
        val number = server.roomNumbers.single()
        compose.onNodeWithText("Room $number").assertExists()
        compose.onNodeWithTag("seat_0_name").assertTextIs("ada")
        compose.onNodeWithTag("seat_1_name").assertTextIs("Open seat")

        // Another player joins on the server: the WebSocket room.state push redraws the seats.
        server.joinAs("bob", number)
        compose.waitFor(hasTestTag("seat_1_name") and hasText("bob"))

        compose.tapWhenEnabled("lobby_add_bot", scroll = true)
        compose.waitFor(hasTestTag("seat_2_name") and hasText("Bot 3"))
        compose.onNodeWithTag("lobby_add_bot").assertIsNotEnabled() // no empty seat left
        compose.tapWhenEnabled("seat_2_remove") // the add-bot answer may still be on its way
        compose.waitFor(hasTestTag("seat_2_name") and hasText("Open seat"))

        compose.tapWhenEnabled("lobby_start", scroll = true)
        compose.waitFor(hasTestTag("game_status"))

        server.closeRoom(number, "idle")
        compose.waitFor(hasTestTag("home_create"))
        compose.onNodeWithTag("home_create").assertIsEnabled()
        compose.waitFor(hasText("The room closed after being idle."))
    }

    @Test
    fun backFromTheLobby_keepsTheSeat_andTheRoomCardReturnsToIt() {
        signIn("ada")
        compose.onNodeWithTag("home_create").performClick()
        compose.onNodeWithTag("create_confirm").performClick()
        compose.waitFor(hasTestTag("lobby_title"))

        compose.onNodeWithTag("lobby_home").performScrollTo().performClick()
        compose.waitFor(hasTestTag("home_room_card"))
        compose.onNodeWithTag("home_create").assertIsNotEnabled()
        compose.onNodeWithTag("home_room_return").performClick()
        compose.waitFor(hasTestTag("lobby_title"))

        compose.onNodeWithTag("lobby_leave").performScrollTo().performClick()
        compose.waitFor(hasTestTag("home_create"))
        compose.onNodeWithTag("home_room_card").assertDoesNotExist()
    }

    @Test
    fun joinByNumber_wrongPasswordStaysInTheDialog() {
        val owner = AppContainer(server.url, MemorySessionStore())
        runBlocking {
            owner.repository.loginDev("host")
            owner.repository.createRoom(CreateRoomRequest(password = "042917"))
        }
        val number = server.roomNumbers.single()
        signIn("ada")

        compose.onNodeWithTag("home_join").performClick()
        compose.onNodeWithTag("join_number").performTextInput(number)
        compose.onNodeWithTag("join_password").performTextInput("111111")
        compose.onNodeWithTag("join_confirm").performClick()
        compose.waitFor(hasTestTag("form_error"))
        compose.onNodeWithText("Wrong room password.").assertExists()

        compose.onNodeWithTag("join_password").performTextReplacementCompat("042917")
        compose.onNodeWithTag("join_confirm").performClick()
        compose.waitFor(hasTestTag("lobby_title"))
        compose.onNodeWithTag("lobby_wait_host").assertExists()
        compose.onNodeWithTag("lobby_start").assertDoesNotExist()
        owner.repository.pauseRealtime()
    }

    @Test
    fun profile_showsTheRecord_andRenamesTheUser() {
        signIn("ada")
        compose.onNodeWithTag("home_profile").performScrollTo().performClick()
        compose.waitFor(hasTestTag("stat_games"))
        compose.onNodeWithTag("stat_games").assertTextIs("3")
        compose.onNodeWithTag("stat_wins").assertTextIs("1")
        compose.onNodeWithTag("stat_losses").assertTextIs("2")
        compose.onNodeWithTag("profile_nickname").performTextReplacementCompat("Ada L")
        compose.onNodeWithTag("profile_save").performClick()
        compose.waitFor(hasText("Saved"))
        compose.onNodeWithTag("profile_back").performScrollTo().performClick()
        compose.waitFor(hasText("Welcome, Ada L"))

        compose.onNodeWithTag("home_profile").performScrollTo().performClick()
        compose.onNodeWithTag("profile_sign_out").performScrollTo().performClick()
        compose.waitFor(hasTestTag("login_username"))
    }

    private fun signIn(username: String) {
        compose.waitFor(hasTestTag("login_username"))
        compose.onNodeWithTag("login_username").performTextInput(username)
        compose.onNodeWithTag("login_dev").performClick()
        compose.waitFor(hasTestTag("home_greeting"))
    }
}
