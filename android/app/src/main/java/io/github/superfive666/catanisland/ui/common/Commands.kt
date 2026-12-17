package io.github.superfive666.catanisland.ui.common

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/** Whether a screen's command is running, and the last failure to show. */
data class CommandState(val busy: Boolean = false, val error: UiText? = null)

/**
 * Runs a screen's commands one at a time in [scope] (a viewModelScope): while one runs, others are ignored (no
 * double submits), and a failure becomes [CommandState.error] instead of crashing.
 */
class CommandRunner(private val scope: CoroutineScope) {
    private val _state = MutableStateFlow(CommandState())

    /** Busy flag and last error. */
    val state: StateFlow<CommandState> = _state.asStateFlow()

    /** Runs [block] unless a command is already running; [onSuccess] runs after it completes normally. */
    fun run(block: suspend () -> Unit, onSuccess: () -> Unit = {}) {
        if (_state.value.busy) return
        _state.value = CommandState(busy = true)
        scope.launch {
            val error = try {
                block()
                null
            } catch (e: CancellationException) {
                _state.value = CommandState()
                throw e
            } catch (e: Exception) {
                e.toUiText()
            }
            if (error == null) onSuccess()
            // One write, last: whoever sees `busy = false` also sees the outcome and onSuccess's effects.
            _state.value = CommandState(error = error)
        }
    }

    /** Shows [error] without running anything (input rejected before sending). */
    fun fail(error: UiText) {
        _state.value = CommandState(error = error)
    }

    /** Clears the shown error. */
    fun clearError() {
        _state.value = _state.value.copy(error = null)
    }
}
