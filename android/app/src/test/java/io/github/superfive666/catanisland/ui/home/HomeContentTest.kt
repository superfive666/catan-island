package io.github.superfive666.catanisland.ui.home

import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import io.github.superfive666.catanisland.data.net.Gender
import io.github.superfive666.catanisland.data.net.RoomStatus
import io.github.superfive666.catanisland.data.net.User
import io.github.superfive666.catanisland.data.net.UserStats
import io.github.superfive666.catanisland.testing.Samples
import io.github.superfive666.catanisland.ui.common.CommandState
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], qualifiers = "w800dp-h400dp-land")
class HomeContentTest {
    @get:Rule
    val compose = createComposeRule()

    private val user = User(7, "Ada", Gender.UNSPECIFIED, UserStats(3, 1, 2))

    @Test
    fun overview_showsTheRecord_andTheCurrentRoomCard() {
        compose.setContent {
            CatIslandTheme {
                HomeContent(
                    user,
                    Samples.room(status = RoomStatus.PLAYING),
                    null,
                    CreateForm(),
                    JoinForm(),
                    CommandState(),
                    HomeActions(),
                )
            }
        }
        compose.onNodeWithText("Welcome, Ada").assertExists()
        compose.onNodeWithText("Games 3 · Wins 1 · Losses 2").assertExists()
        compose.onNodeWithText("Room 482913").assertExists()
        compose.onNodeWithText("Game in progress").assertExists()
        // One active room per user: create and join wait until this one is left.
        compose.onNodeWithTag("home_create").assertIsNotEnabled()
        compose.onNodeWithTag("home_join").assertIsNotEnabled()
    }

    @Test
    fun createPanel_sendsTheChosenSeatCount() {
        var players = 0
        compose.setContent {
            CatIslandTheme {
                HomeContent(
                    user,
                    null,
                    HomePanel.CREATE,
                    CreateForm(),
                    JoinForm(),
                    CommandState(),
                    HomeActions(onMaxPlayers = { players = it }),
                )
            }
        }
        compose.onNodeWithText("Round limit: 60").assertExists()
        compose.onNodeWithTag("create_players_3").performClick()
        assertEquals(3, players)
        compose.onNodeWithTag("create_confirm").assertIsEnabled()
    }

    @Test
    fun joinPanel_confirmWaitsForAValidNumber() {
        compose.setContent {
            CatIslandTheme {
                HomeContent(
                    user,
                    null,
                    HomePanel.JOIN,
                    CreateForm(),
                    JoinForm(number = "048291"),
                    CommandState(),
                    HomeActions(),
                )
            }
        }
        compose.onNodeWithText("6 digits, not starting with 0").assertExists()
        compose.onNodeWithTag("join_confirm").assertIsNotEnabled()
    }
}
