package io.github.superfive666.catanisland.data

import android.content.Context
import android.content.SharedPreferences

/** The player's app settings, kept on the device across restarts. Nothing here is secret. */
interface SettingsStore {
    /** Whether sound effects play; true until the player turns them off. */
    var soundOn: Boolean
}

/** [SettingsStore] in the app's private SharedPreferences (excluded from backups like everything else). */
class PrefsSettingsStore(context: Context) : SettingsStore {
    private val prefs: SharedPreferences = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    override var soundOn: Boolean
        get() = prefs.getBoolean(KEY_SOUND_ON, true)
        set(value) = prefs.edit().putBoolean(KEY_SOUND_ON, value).apply()

    private companion object {
        const val PREFS = "catan_settings"
        const val KEY_SOUND_ON = "sound_on"
    }
}

/** A [SettingsStore] in memory: the default for tests and previews. */
class MemorySettingsStore(override var soundOn: Boolean = true) : SettingsStore
