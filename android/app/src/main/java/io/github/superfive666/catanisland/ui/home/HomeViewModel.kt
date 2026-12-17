package io.github.superfive666.catanisland.ui.home

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.superfive666.catanisland.data.CatIslandRepository
import io.github.superfive666.catanisland.data.net.CreateRoomRequest
import io.github.superfive666.catanisland.data.net.DEFAULT_ROUNDS
import io.github.superfive666.catanisland.data.net.MAX_PLAYERS
import io.github.superfive666.catanisland.data.net.MAX_ROUNDS
import io.github.superfive666.catanisland.data.net.MIN_PLAYERS
import io.github.superfive666.catanisland.data.net.MIN_ROUNDS
import io.github.superfive666.catanisland.domain.RoomInput
import io.github.superfive666.catanisland.ui.common.CommandRunner
import io.github.superfive666.catanisland.ui.common.CommandState
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

/** The create-room form; defaults are the server's (4 players, 60 rounds, open room). */
data class CreateForm(
    val maxPlayers: Int = MAX_PLAYERS,
    val maxRounds: Int = DEFAULT_ROUNDS,
    val password: String = "",
) {
    val passwordValid: Boolean get() = RoomInput.isValidPassword(password)
    val canSubmit: Boolean get() = passwordValid

    /** The request; an empty password means an open room (field omitted). */
    fun toRequest() = CreateRoomRequest(password.ifEmpty { null }, maxPlayers, maxRounds)
}

/** The join-room form. */
data class JoinForm(val number: String = "", val password: String = "") {
    /** Valid once complete; an incomplete number shows no error yet. */
    val numberValid: Boolean get() = number.length < RoomInput.LENGTH || RoomInput.isValidNumber(number)
    val passwordValid: Boolean get() = RoomInput.isValidPassword(password)
    val canSubmit: Boolean get() = RoomInput.isValidNumber(number) && passwordValid
}

/** Which form the home screen shows in place of its default stage and dock. */
enum class HomePanel { CREATE, JOIN }

/**
 * Home: create a room or join one by number. On success the repository holds the room and navigation moves to its
 * lobby by itself; this model only closes the form.
 */
class HomeViewModel(private val repo: CatIslandRepository) : ViewModel() {
    private val runner = CommandRunner(viewModelScope)
    private val _panel = MutableStateFlow<HomePanel?>(null)
    private val _create = MutableStateFlow(CreateForm())
    private val _join = MutableStateFlow(JoinForm())

    val panel: StateFlow<HomePanel?> = _panel.asStateFlow()
    val create: StateFlow<CreateForm> = _create.asStateFlow()
    val join: StateFlow<JoinForm> = _join.asStateFlow()

    /** Busy flag and last error (shown in the open form). */
    val command: StateFlow<CommandState> = runner.state

    /** Opens [panel] with a fresh form. */
    fun open(panel: HomePanel) {
        runner.clearError()
        _create.value = CreateForm()
        _join.value = JoinForm()
        _panel.value = panel
    }

    /** Closes the form. */
    fun dismiss() {
        _panel.value = null
    }

    fun onMaxPlayers(n: Int) = _create.update { it.copy(maxPlayers = n.coerceIn(MIN_PLAYERS, MAX_PLAYERS)) }

    fun onMaxRounds(n: Int) = _create.update { it.copy(maxRounds = n.coerceIn(MIN_ROUNDS, MAX_ROUNDS)) }

    fun onCreatePassword(value: String) = _create.update { it.copy(password = RoomInput.digits(value)) }

    fun onJoinNumber(value: String) = _join.update { it.copy(number = RoomInput.digits(value)) }

    fun onJoinPassword(value: String) = _join.update { it.copy(password = RoomInput.digits(value)) }

    /** Creates the room from the form. */
    fun submitCreate() {
        val form = _create.value
        if (!form.canSubmit) return
        runner.run({ repo.createRoom(form.toRequest()) }, onSuccess = ::dismiss)
    }

    /** Joins the room from the form. */
    fun submitJoin() {
        val form = _join.value
        if (!form.canSubmit) return
        runner.run({ repo.joinRoom(form.number, form.password.ifEmpty { null }) }, onSuccess = ::dismiss)
    }
}
