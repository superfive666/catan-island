package io.github.superfive666.catanisland.i18n

import io.github.superfive666.catanisland.data.SettingsStore
import java.util.Locale
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * A language the app can be shown in. [SYSTEM] follows the phone (English when the phone's language is neither);
 * the others pin [locale] whatever the phone says. [tag] is what [SettingsStore.language] keeps.
 */
enum class AppLanguage(val tag: String, val locale: Locale?) {
    SYSTEM("", null),
    ENGLISH("en", Locale.ENGLISH),
    CHINESE("zh-CN", Locale.SIMPLIFIED_CHINESE),
    ;

    companion object {
        /** The language stored as [tag]; anything unknown (a tag from a later version, a damaged file) follows the phone. */
        fun fromTag(tag: String): AppLanguage = entries.firstOrNull { it.tag == tag } ?: SYSTEM
    }
}

/**
 * The player's language choice in front of [settings]: read once at start, written at once on every change, and
 * published as [current] so the UI switches without a restart.
 */
class LanguageSetting(private val settings: SettingsStore) {
    private val _current = MutableStateFlow(AppLanguage.fromTag(settings.language))

    /** The language the UI is shown in. */
    val current: StateFlow<AppLanguage> = _current.asStateFlow()

    /** Switches the UI to [language] and keeps the choice. */
    fun set(language: AppLanguage) {
        if (language == _current.value) return
        settings.language = language.tag
        _current.value = language
    }
}
