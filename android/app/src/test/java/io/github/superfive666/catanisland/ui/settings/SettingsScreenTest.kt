package io.github.superfive666.catanisland.ui.settings

import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsNotSelected
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import io.github.superfive666.catanisland.AppContainer
import io.github.superfive666.catanisland.audio.Sound
import io.github.superfive666.catanisland.audio.SoundBoard
import io.github.superfive666.catanisland.data.MemorySettingsStore
import io.github.superfive666.catanisland.i18n.AppLanguage
import io.github.superfive666.catanisland.testing.FakeServer
import io.github.superfive666.catanisland.testing.MemorySessionStore
import io.github.superfive666.catanisland.testing.RecordingOutput
import io.github.superfive666.catanisland.ui.AppRoot
import io.github.superfive666.catanisland.ui.WRITE_REPLY_LAG_MS
import io.github.superfive666.catanisland.ui.art.LocalSounds
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme
import io.github.superfive666.catanisland.ui.waitFor
import kotlinx.coroutines.launch
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The settings entry on the design-floor landscape window: reaching it, the sound switch, and Back. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], qualifiers = "w667dp-h375dp-land")
class SettingsScreenTest {
    @get:Rule
    val compose = createComposeRule()

    private val server = FakeServer()
    private var container: AppContainer? = null

    @After
    fun tearDown() {
        container?.repository?.pauseRealtime()
        server.shutdown()
    }

    @Test
    fun theSwitch_showsTheChoice_andReportsTaps() {
        val picked = mutableListOf<Boolean>()
        var back = false
        compose.setContent {
            CatIslandTheme { SettingsContent(true, { picked += it }, AppLanguage.SYSTEM, {}, { back = true }) }
        }
        compose.onNodeWithTag("settings_sound_on").assertIsSelected()
        compose.onNodeWithTag("settings_sound_off").assertIsNotSelected().performClick()
        compose.onNodeWithTag("settings_back").performClick()
        assertEquals(listOf(false), picked)
        assertTrue(back)
    }

    @Test
    fun fromHome_turnSoundOff_buttonsGoSilent_thenOnAnswersWithATick() {
        val store = MemorySettingsStore()
        val output = RecordingOutput()
        server.writeReplyDelayMs = WRITE_REPLY_LAG_MS
        server.start()
        val app = AppContainer(server.url, MemorySessionStore(), sounds = SoundBoard(store, output))
        container = app
        compose.setContent {
            CompositionLocalProvider(LocalSounds provides app.sounds) { CatIslandTheme { AppRoot(app) } }
        }
        app.appScope.launch { app.repository.restore() }
        compose.waitFor(hasTestTag("login_username"))
        compose.onNodeWithTag("login_username").performTextInput("ada")
        compose.onNodeWithTag("login_dev").performClick()
        compose.waitFor(hasTestTag("home_greeting"))

        compose.onNodeWithTag("home_settings").performScrollTo().performClick()
        compose.waitFor(hasTestTag("settings"))
        compose.onNodeWithTag("settings_sound_on").assertIsSelected()
        compose.onNodeWithTag("settings_sound_off").performClick()
        compose.onNodeWithTag("settings_sound_off").assertIsSelected()
        compose.onNodeWithTag("settings_sound_on").assertIsNotSelected()
        assertFalse(store.soundOn)
        val muted = output.calls.toList()
        assertEquals("release", muted.last())

        compose.onNodeWithTag("settings_back").performClick()
        compose.waitFor(hasTestTag("home_greeting"))
        compose.onNodeWithTag("home_settings").performScrollTo().performClick() // a button press while muted
        compose.waitFor(hasTestTag("settings"))
        compose.onNodeWithTag("settings_sound_off").assertIsSelected() // the choice is kept
        assertEquals(muted, output.calls.toList()) // no audio call while off

        compose.onNodeWithTag("settings_sound_on").performClick()
        assertTrue(store.soundOn)
        assertEquals(listOf("prepare", "play ${Sound.TAP}"), output.calls.drop(muted.size))
    }
}
