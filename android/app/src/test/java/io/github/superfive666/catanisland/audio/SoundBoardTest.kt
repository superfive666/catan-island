package io.github.superfive666.catanisland.audio

import io.github.superfive666.catanisland.data.MemorySettingsStore
import io.github.superfive666.catanisland.testing.RecordingOutput
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** The sound switch: on by default, persisted, applied at once, and when off nothing reaches the device at all. */
class SoundBoardTest {
    private val output = RecordingOutput()

    @Test
    fun onByDefault_loadsOnce_andPlays() {
        val board = SoundBoard(MemorySettingsStore(), output)
        assertTrue(board.on.value)
        board.play(Sound.DICE)
        board.play(Sound.HARVEST, 1.25f)
        assertEquals(listOf("prepare", "play DICE", "play HARVEST"), output.calls)
        assertEquals(1.25f, output.plays.last().second)
    }

    @Test
    fun off_releasesAtOnce_persists_andNoCallFollows() {
        val store = MemorySettingsStore()
        val board = SoundBoard(store, output)
        board.setOn(false)
        assertFalse(store.soundOn)
        assertFalse(board.on.value)
        Sound.entries.forEach { board.play(it) }
        board.setOn(false) // no change: no call
        assertEquals(listOf("prepare", "release"), output.calls)
    }

    @Test
    fun savedOff_neverTouchesTheDevice_untilTurnedOn() {
        val store = MemorySettingsStore(soundOn = false)
        val board = SoundBoard(store, output)
        assertFalse(board.on.value)
        Sound.entries.forEach { board.play(it) }
        assertTrue(output.calls.isEmpty())

        board.setOn(true)
        board.play(Sound.TAP)
        assertTrue(store.soundOn)
        assertEquals(listOf("prepare", "play TAP"), output.calls)
    }

    @Test
    fun background_isSilent_andForegroundPlaysAgain() {
        val board = SoundBoard(MemorySettingsStore(), output)
        board.foreground = false
        board.play(Sound.ROBBER)
        assertEquals(listOf("prepare"), output.calls)
        board.foreground = true
        board.play(Sound.ROBBER)
        assertEquals(listOf(Sound.ROBBER), output.sounds())
    }
}
