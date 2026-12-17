package io.github.superfive666.catanisland.ui.lobby

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.superfive666.catanisland.data.CatIslandRepository
import io.github.superfive666.catanisland.ui.common.CommandRunner
import io.github.superfive666.catanisland.ui.common.CommandState
import kotlinx.coroutines.flow.StateFlow

/**
 * Lobby and in-game room commands. The seats on screen come from the repository's room, which every WebSocket
 * `room.state` replaces; each command's response is folded in as well, so the screen never waits for the push.
 */
class LobbyViewModel(private val repo: CatIslandRepository) : ViewModel() {
    private val runner = CommandRunner(viewModelScope)

    /** Busy flag and last error. */
    val command: StateFlow<CommandState> = runner.state

    /** Owner: a bot takes the lowest empty seat. */
    fun addBot() = runner.run({ repo.addBot() })

    /** Owner: removes the bot in [seat]. */
    fun removeBot(seat: Int) = runner.run({ repo.removeBot(seat) })

    /** Owner: starts the game. */
    fun start() = runner.run({ repo.startGame() })

    /** Leaves the room (in a running game the seat becomes a bot for good). */
    fun leave() = runner.run({ repo.leaveRoom() })

    /** Clears the shown error. */
    fun clearError() = runner.clearError()
}
