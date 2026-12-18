package io.github.superfive666.catanisland.ui.settings

import androidx.lifecycle.ViewModel
import io.github.superfive666.catanisland.audio.SoundBoard
import kotlinx.coroutines.flow.StateFlow

/** The settings screen: today only the sound switch, which [sounds] persists and applies at once. */
class SettingsViewModel(private val sounds: SoundBoard) : ViewModel() {
    /** Whether sound effects play. */
    val soundOn: StateFlow<Boolean> = sounds.on

    /** Turns sound effects on or off. */
    fun setSoundOn(on: Boolean) = sounds.setOn(on)
}
