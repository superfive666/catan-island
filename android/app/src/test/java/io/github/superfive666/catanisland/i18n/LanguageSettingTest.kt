package io.github.superfive666.catanisland.i18n

import android.content.Context
import androidx.compose.foundation.layout.Column
import androidx.compose.material3.Button
import androidx.compose.material3.Text
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import io.github.superfive666.catanisland.AppContainer
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.MemorySettingsStore
import io.github.superfive666.catanisland.data.PrefsSettingsStore
import io.github.superfive666.catanisland.testing.FakeServer
import io.github.superfive666.catanisland.testing.MemorySessionStore
import io.github.superfive666.catanisland.ui.AppRoot
import io.github.superfive666.catanisland.ui.WRITE_REPLY_LAG_MS
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme
import io.github.superfive666.catanisland.ui.waitFor
import kotlinx.coroutines.launch
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/**
 * The language choice: follow the phone / English / Simplified Chinese, kept in real SharedPreferences across a
 * restart, and applied at once to everything on screen (no activity restart, remembered state kept).
 */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], qualifiers = "en-rUS-w667dp-h375dp-land")
class LanguageSettingTest {
    @get:Rule
    val compose = createComposeRule()

    private val context: Context = RuntimeEnvironment.getApplication()
    private val server = FakeServer()
    private var container: AppContainer? = null

    @After
    fun tearDown() {
        container?.repository?.pauseRealtime()
        server.shutdown()
    }

    @Test
    fun freshInstall_followsThePhone_andAnUnknownTagDoesToo() {
        assertEquals(AppLanguage.SYSTEM, LanguageSetting(PrefsSettingsStore(context)).current.value)
        assertEquals(AppLanguage.SYSTEM, LanguageSetting(MemorySettingsStore(language = "tlh")).current.value)
    }

    @Test
    fun everyChoice_survivesARestart() {
        AppLanguage.entries.reversed().forEach { language ->
            LanguageSetting(PrefsSettingsStore(context)).set(language)
            // A restart: a new store and setting over the same preferences file.
            assertEquals(language, LanguageSetting(PrefsSettingsStore(context)).current.value)
        }
    }

    @Test
    fun switching_rewordsAtOnce_andKeepsRememberedState() {
        val setting = LanguageSetting(MemorySettingsStore())
        showProbe(setting)
        compose.onNodeWithTag("tap").performClick()
        compose.onNodeWithTag("title").assertTextEquals("Settings") // the phone is in English
        compose.onNodeWithTag("plural").assertTextEquals("2 cities")

        setting.set(AppLanguage.CHINESE)
        compose.onNodeWithTag("title").assertTextEquals("设置")
        compose.onNodeWithTag("plural").assertTextEquals("2 座城市")
        compose.onNodeWithTag("taps").assertTextEquals("1") // remembered state survived the switch

        setting.set(AppLanguage.ENGLISH)
        compose.onNodeWithTag("title").assertTextEquals("Settings")
        setting.set(AppLanguage.SYSTEM)
        compose.onNodeWithTag("title").assertTextEquals("Settings")
        compose.onNodeWithTag("taps").assertTextEquals("1")
    }

    @Test
    @Config(qualifiers = "zh-rCN-w667dp-h375dp-land")
    fun onAChinesePhone_systemIsChinese_andEnglishStillWins() {
        val setting = LanguageSetting(MemorySettingsStore())
        showProbe(setting)
        compose.onNodeWithTag("title").assertTextEquals("设置")
        setting.set(AppLanguage.ENGLISH)
        compose.onNodeWithTag("title").assertTextEquals("Settings")
        compose.onNodeWithTag("plural").assertTextEquals("2 cities")
        setting.set(AppLanguage.SYSTEM)
        compose.onNodeWithTag("title").assertTextEquals("设置")
    }

    @Test
    fun fromSettings_chineseRewordsTheWholeApp_andIsKept() {
        val store = MemorySettingsStore()
        server.writeReplyDelayMs = WRITE_REPLY_LAG_MS
        server.start()
        val app = AppContainer(server.url, MemorySessionStore(), language = LanguageSetting(store))
        container = app
        compose.setContent { CatIslandTheme { AppRoot(app) } }
        app.appScope.launch { app.repository.restore() }
        compose.waitFor(hasTestTag("login_username"))
        compose.onNodeWithTag("login_username").performTextInput("ada")
        compose.onNodeWithTag("login_dev").performClick()
        compose.waitFor(hasTestTag("home_greeting"))

        compose.onNodeWithTag("home_settings").performScrollTo().performClick()
        compose.waitFor(hasTestTag("settings"))
        compose.onNodeWithTag("settings_language_system").assertIsSelected()
        compose.onNodeWithTag("settings_language_chinese").performClick()
        compose.onNodeWithTag("settings_language_chinese").assertIsSelected()
        assertEquals("zh-CN", store.language)
        compose.waitFor(hasText("语言"))

        compose.onNodeWithTag("settings_back").performClick()
        compose.waitFor(hasText("欢迎，ada"))
        compose.waitFor(hasText("创建房间"))

        compose.onNodeWithTag("home_settings").performScrollTo().performClick()
        compose.waitFor(hasTestTag("settings"))
        compose.onNodeWithTag("settings_language_english").performClick()
        assertEquals("en", store.language)
        compose.waitFor(hasText("Language"))
    }

    /** A title, a plural and a tap counter in [setting]'s language. */
    private fun showProbe(setting: LanguageSetting) {
        compose.setContent {
            val language by setting.current.collectAsState()
            ProvideLanguage(language) {
                var taps by remember { mutableIntStateOf(0) }
                Column {
                    Text(stringResource(R.string.settings_title), Modifier.testTag("title"))
                    Text(pluralStringResource(R.plurals.results_cities, 2, 2), Modifier.testTag("plural"))
                    Text("$taps", Modifier.testTag("taps"))
                    Button({ taps++ }, Modifier.testTag("tap")) { Text("+") }
                }
            }
        }
    }
}
