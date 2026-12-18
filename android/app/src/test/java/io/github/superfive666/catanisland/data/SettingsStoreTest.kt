package io.github.superfive666.catanisland.data

import android.content.Context
import io.github.superfive666.catanisland.audio.Sound
import io.github.superfive666.catanisland.audio.SoundBoard
import io.github.superfive666.catanisland.audio.play
import io.github.superfive666.catanisland.testing.RecordingOutput
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** The sound switch in real SharedPreferences: on for a fresh install, and a choice survives a restart. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34])
class SettingsStoreTest {
    private val context: Context = RuntimeEnvironment.getApplication()

    @Test
    fun freshInstall_soundIsOn() {
        assertTrue(PrefsSettingsStore(context).soundOn)
    }

    @Test
    fun off_survivesARestart_andTheNewBoardStaysSilent() {
        SoundBoard(PrefsSettingsStore(context), RecordingOutput()).setOn(false)

        // A restart: a new store and board over the same preferences file.
        val output = RecordingOutput()
        val board = SoundBoard(PrefsSettingsStore(context), output)
        assertFalse(board.on.value)
        board.play(Sound.VICTORY)
        assertTrue(output.calls.isEmpty())

        board.setOn(true)
        assertTrue(PrefsSettingsStore(context).soundOn)
        assertEquals(listOf("prepare"), output.calls)
    }
}
