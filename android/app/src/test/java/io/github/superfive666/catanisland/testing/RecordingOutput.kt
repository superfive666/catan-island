package io.github.superfive666.catanisland.testing

import io.github.superfive666.catanisland.audio.Sound
import io.github.superfive666.catanisland.audio.SoundOutput
import java.util.concurrent.CopyOnWriteArrayList

/** A [SoundOutput] that records every call it gets, in order (thread-safe: pushes arrive off the test thread). */
class RecordingOutput : SoundOutput {
    /** Every call: `prepare`, `release` or `play <SOUND>`. */
    val calls = CopyOnWriteArrayList<String>()

    /** The sounds played, with their rates. */
    val plays = CopyOnWriteArrayList<Pair<Sound, Float>>()

    override fun prepare() {
        calls += "prepare"
    }

    override fun play(sound: Sound, rate: Float) {
        calls += "play $sound"
        plays += sound to rate
    }

    override fun release() {
        calls += "release"
    }

    /** Forgets everything recorded so far. */
    fun clear() {
        calls.clear()
        plays.clear()
    }

    /** Just the sounds played, in order. */
    fun sounds(): List<Sound> = plays.map { it.first }
}
