package io.github.superfive666.catanisland.audio

import android.content.Context
import android.media.AudioAttributes
import android.media.SoundPool
import android.os.SystemClock
import androidx.annotation.RawRes
import io.github.superfive666.catanisland.R

/**
 * [SoundOutput] on a [SoundPool], the platform's player for short, low-latency effects. Game effects are mixed in
 * under the game usage and never ask for audio focus, so music or a podcast the player is listening to keeps
 * playing (the platform's convention for short sounds). The volume keys move the media volume (MainActivity).
 */
class SoundPoolOutput(private val context: Context) : SoundOutput {
    private var pool: SoundPool? = null
    private val ids = mutableMapOf<Sound, Int>()

    /** Sample ids that finished decoding. */
    private val ready = mutableSetOf<Int>()

    /**
     * The last sound asked for while still decoding (the tick that answers turning sound on, or the first dice after
     * a start): it plays when its sample is ready, if that is within [LATE_MS]; later it would no longer match.
     */
    private var waiting: Waiting? = null

    override fun prepare() {
        if (pool != null) return
        val attributes = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_GAME)
            .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
            .build()
        val created = SoundPool.Builder().setMaxStreams(MAX_STREAMS).setAudioAttributes(attributes).build()
        created.setOnLoadCompleteListener { loaded, id, status ->
            if (status != 0) return@setOnLoadCompleteListener
            ready += id
            val due = waiting?.takeIf { it.id == id }
            if (due != null) {
                waiting = null
                if (SystemClock.uptimeMillis() - due.askedAtMs <= LATE_MS) loaded.play(id, due.volume, due.rate)
            }
        }
        // Declaration order: the tap, the first thing a switched-on board plays, decodes first.
        Sound.entries.forEach { ids[it] = created.load(context, rawOf(it), 1) }
        pool = created
    }

    override fun play(sound: Sound, rate: Float) {
        val p = pool ?: return
        val id = ids[sound] ?: return
        val volume = VOLUME * gainOf(sound)
        val clamped = rate.coerceIn(MIN_RATE, MAX_RATE)
        if (id in ready) {
            p.play(id, volume, clamped)
        } else {
            waiting = Waiting(id, volume, clamped, SystemClock.uptimeMillis())
        }
    }

    override fun release() {
        pool?.release()
        pool = null
        ids.clear()
        ready.clear()
        waiting = null
    }

    private fun SoundPool.play(id: Int, volume: Float, rate: Float) = play(id, volume, volume, 1, 0, rate)

    private data class Waiting(val id: Int, val volume: Float, val rate: Float, val askedAtMs: Long)

    private companion object {
        /** Dice, a harvest arpeggio and a tap can overlap; more than this is noise. */
        const val MAX_STREAMS = 4

        /** Below full scale: the effects accompany the table, they do not announce it. */
        const val VOLUME = 0.8f
        const val MIN_RATE = 0.5f
        const val MAX_RATE = 2f

        /** A sound still decoding plays only if it is ready this soon after it was asked for. */
        const val LATE_MS = 300L

        @RawRes
        fun rawOf(sound: Sound): Int = when (sound) {
            Sound.TAP -> R.raw.sfx_tap
            Sound.DICE -> R.raw.sfx_dice
            Sound.HARVEST -> R.raw.sfx_harvest
            Sound.BUILD -> R.raw.sfx_build
            Sound.TRADE -> R.raw.sfx_trade
            Sound.KNIGHT -> R.raw.sfx_knight
            Sound.ROBBER -> R.raw.sfx_robber
            Sound.VICTORY -> R.raw.sfx_victory
            Sound.DEFEAT -> R.raw.sfx_defeat
        }

        /** The masters are already levelled (synth.py); a tap stays quieter still on a busy dock. */
        fun gainOf(sound: Sound): Float = if (sound == Sound.TAP) 0.7f else 1f
    }
}
