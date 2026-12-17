package io.github.superfive666.catanisland.ui.profile

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.superfive666.catanisland.data.CatIslandRepository
import io.github.superfive666.catanisland.data.bestEffort
import io.github.superfive666.catanisland.data.net.ProfileUpdate
import io.github.superfive666.catanisland.domain.ProfileInput
import io.github.superfive666.catanisland.ui.common.CommandRunner
import io.github.superfive666.catanisland.ui.common.CommandState
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/** Profile: edit the nickname, refresh the record, sign out. */
class ProfileViewModel(private val repo: CatIslandRepository, initialNickname: String) : ViewModel() {
    private val runner = CommandRunner(viewModelScope)
    private val _nickname = MutableStateFlow(initialNickname)
    private val _saved = MutableStateFlow(false)

    /** Nickname as typed. */
    val nickname: StateFlow<String> = _nickname.asStateFlow()

    /** True right after a successful save, until the next edit. */
    val saved: StateFlow<Boolean> = _saved.asStateFlow()

    /** Busy flag and last error. */
    val command: StateFlow<CommandState> = runner.state

    init {
        // The record changes after every game; show the server's numbers, not the ones from sign-in.
        viewModelScope.launch { bestEffort { repo.refreshMe() } }
    }

    fun onNickname(value: String) {
        _nickname.value = value.take(NICKNAME_INPUT_LIMIT)
        _saved.value = false
    }

    /** True if the typed nickname (trimmed) would be accepted. */
    fun nicknameValid(value: String = _nickname.value): Boolean = ProfileInput.isValidNickname(value.trim())

    /** Saves the trimmed nickname. */
    fun save() {
        val name = _nickname.value.trim()
        if (!nicknameValid(name)) return
        runner.run({ repo.updateProfile(ProfileUpdate(nickname = name)) }, onSuccess = {
            _nickname.value = name
            _saved.value = true
        })
    }

    /** Signs out (revokes the session on the server, best effort). */
    fun signOut() = runner.run({ repo.logout() })

    private companion object {
        /** Generous bound for typing (code units); validation counts code points. */
        const val NICKNAME_INPUT_LIMIT = 40
    }
}
