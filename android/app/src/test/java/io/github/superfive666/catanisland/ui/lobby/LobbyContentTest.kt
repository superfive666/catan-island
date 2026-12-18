package io.github.superfive666.catanisland.ui.lobby

import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsNotSelected
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import io.github.superfive666.catanisland.data.net.RoomStatus
import io.github.superfive666.catanisland.data.net.Seat
import io.github.superfive666.catanisland.data.net.SeatKind
import io.github.superfive666.catanisland.testing.Samples
import io.github.superfive666.catanisland.ui.assertTextIs
import io.github.superfive666.catanisland.ui.common.CommandState
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The lobby renders straight from a Room: seat kinds, host/you badges, and owner-only controls. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], qualifiers = "w800dp-h400dp-land")
class LobbyContentTest {
    @get:Rule
    val compose = createComposeRule()

    private val room = Samples.room() // owner 7 in seat 0, a bot in seat 1, two empty seats

    @Test
    fun owner_seesSeatsAndOwnerControls() {
        var removed = -1
        compose.setContent {
            CatIslandTheme {
                LobbyContent(room, myUserId = 7, CommandState(), LobbyActions(removeBot = { removed = it }))
            }
        }
        compose.onNodeWithTag("seat_0_name").assertTextIs("Ada")
        compose.onNodeWithText("Player · Host · You").assertExists()
        compose.onNodeWithTag("seat_1_name").assertTextIs("Bot 1")
        compose.onNodeWithTag("seat_2_name").assertTextIs("Open seat")
        compose.onNodeWithTag("lobby_start").assertExists()
        compose.onNodeWithTag("seat_1_remove").performClick()
        assertEquals(1, removed)
    }

    @Test
    fun owner_picksTheTurnClock_fromNamedTiers() {
        var picked: TurnClock? = null
        compose.setContent {
            CatIslandTheme {
                LobbyContent(
                    room,
                    myUserId = 7,
                    CommandState(),
                    LobbyActions(pickTurnClock = { picked = it }),
                    turnClock = TurnClock.RELAXED,
                )
            }
        }
        compose.onNodeWithTag("lobby_turn_choice").assertTextIs("Relaxed · 90 s")
        compose.onNodeWithTag("lobby_turn_90").assertIsSelected()
        compose.onNodeWithTag("lobby_turn_30").assertIsNotSelected().assertTextIs("30 s")
        compose.onNodeWithText("Turn timer · 1½ min").assertExists()
        compose.onNodeWithTag("lobby_turn_120").assertTextIs("120 s")
        compose.onNodeWithTag("lobby_turn_120").performClick()
        assertEquals(TurnClock.LONG, picked)
    }

    @Test
    fun busyOwner_cannotChangeTheTurnClock() {
        compose.setContent { CatIslandTheme { LobbyContent(room, 7, CommandState(busy = true), LobbyActions()) } }
        compose.onNodeWithTag("lobby_turn_60").assertIsNotEnabled()
    }

    @Test
    fun guest_seesNoOwnerControls() {
        val withGuest = room.copy(
            seats = room.seats.toMutableList().also {
                it[2] = Seat(2, SeatKind.HUMAN, userId = 8, nickname = "Bob", connected = false)
            },
        )
        compose.setContent { CatIslandTheme { LobbyContent(withGuest, myUserId = 8, CommandState(), LobbyActions()) } }
        compose.onNodeWithTag("lobby_wait_host").assertExists()
        compose.onNodeWithTag("lobby_start").assertDoesNotExist()
        compose.onNodeWithTag("lobby_add_bot").assertDoesNotExist()
        compose.onNodeWithTag("seat_1_remove").assertDoesNotExist()
        compose.onNodeWithTag("lobby_turn_choice").assertDoesNotExist()
        compose.onNodeWithTag("lobby_turn_by_host").assertExists()
        compose.onNodeWithText("Player · You · Offline").assertExists()
    }

    @Test
    fun fullRoom_cannotAddABot() {
        val full = room.copy(
            seats = room.seats.map {
                if (it.kind ==
                    SeatKind.EMPTY
                ) {
                    Seat(it.seat, SeatKind.BOT, nickname = "Bot")
                } else {
                    it
                }
            },
        )
        compose.setContent { CatIslandTheme { LobbyContent(full, myUserId = 7, CommandState(), LobbyActions()) } }
        compose.onNodeWithTag("lobby_add_bot").assertIsNotEnabled()
        compose.onNodeWithTag("lobby_start").assertExists()
    }

    @Test
    fun playingRoom_hidesLobbyControls() {
        compose.setContent {
            CatIslandTheme {
                LobbyContent(
                    room.copy(status = RoomStatus.PLAYING, turnSeconds = 90),
                    7,
                    CommandState(),
                    LobbyActions(),
                )
            }
        }
        compose.onNodeWithText("Starting the game…").assertExists()
        compose.onNodeWithTag("lobby_start").assertDoesNotExist()
        compose.onNodeWithTag("lobby_turn_choice").assertDoesNotExist()
        compose.onNodeWithTag("lobby_rules").assertTextIs("Seats: 4 · Round limit: 60 · Turn timer: 90 s")
    }
}
