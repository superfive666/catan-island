package io.github.superfive666.catanisland.ui.settings

import androidx.lifecycle.ViewModel
import io.github.superfive666.catanisland.audio.SoundBoard
import io.github.superfive666.catanisland.i18n.AppLanguage
import io.github.superfive666.catanisland.i18n.LanguageSetting
import kotlinx.coroutines.flow.StateFlow

/** The settings screen: the sound switch and the app language, each persisted and applied at once. */
class SettingsViewModel(private val sounds: SoundBoard, private val languages: LanguageSetting) : ViewModel() {
    /** Whether sound effects play. */
    val soundOn: StateFlow<Boolean> = sounds.on

    /** The language the app is shown in. */
    val language: StateFlow<AppLanguage> = languages.current

    /** Turns sound effects on or off. */
    fun setSoundOn(on: Boolean) = sounds.setOn(on)

    /** Shows the app in [language] from now on. */
    fun setLanguage(language: AppLanguage) = languages.set(language)
}
