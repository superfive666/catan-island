package io.github.superfive666.catanisland.audio

import io.github.superfive666.catanisland.data.SettingsStore
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** Every sound effect the app has (research/assets/06-sound: synthesised for CatIsland, no samples). */
enum class Sound {
    /** A light tick on a button press. */
    TAP,

    /** The dice tumbling; settles as the dice art lands. */
    DICE,

    /** One seat's harvest as its row of the production tally is dealt. */
    HARVEST,

    /** A road, settlement or city set down. */
    BUILD,

    /** A trade going through, with a player or the bank. */
    TRADE,

    /** A knight played. */
    KNIGHT,

    /** The robber moved (after a seven; a knight has its own call). */
    ROBBER,

    /** The game ended and I won. */
    VICTORY,

    /** The game ended and someone else won. */
    DEFEAT,
}

/** Plays sound effects. Fire and forget: a sound that cannot play now is simply skipped. */
fun interface Sounds {
    /** Plays [sound] at [rate] (1 = as recorded; SoundPool takes 0.5-2). */
    fun play(sound: Sound, rate: Float)
}

/** [Sounds] that never makes a sound: tests, previews, and screens outside the app. */
val NoSounds = Sounds { _, _ -> }

/** A [SoundOutput] with no device behind it: the [SoundBoard] of tests and previews. */
object SilentOutput : SoundOutput {
    override fun prepare() = Unit

    override fun play(sound: Sound, rate: Float) = Unit

    override fun release() = Unit
}

/** Plays [sound] as recorded. */
fun Sounds.play(sound: Sound) = play(sound, 1f)

/** The platform side of [SoundBoard]: loads, plays and frees the decoded effects. */
interface SoundOutput {
    /** Loads every effect; called only while sound is on. */
    fun prepare()

    fun play(sound: Sound, rate: Float)

    /** Frees the effects (sound turned off). [prepare] may follow. */
    fun release()
}

/**
 * The app's sound switch in front of [output]. While sound is off nothing reaches [output] at all: the effects are
 * released, and every [play] stops here. While the app is in the background ([foreground] false) nothing plays
 * either, so a bot's roll never sounds from a pocket. The switch is read from and written to [settings], so it
 * survives a restart and defaults to on.
 */
class SoundBoard(private val settings: SettingsStore, private val output: SoundOutput) : Sounds {
    private val _on = MutableStateFlow(settings.soundOn)

    /** Whether sound effects play. */
    val on: StateFlow<Boolean> = _on.asStateFlow()

    /** False while no screen of the app is visible. */
    var foreground: Boolean = true

    init {
        if (_on.value) output.prepare()
    }

    /** Turns sound effects on or off, at once and for good (persisted). */
    fun setOn(on: Boolean) {
        if (on == _on.value) return
        settings.soundOn = on
        _on.value = on
        if (on) output.prepare() else output.release()
    }

    override fun play(sound: Sound, rate: Float) {
        if (_on.value && foreground) output.play(sound, rate)
    }
}
