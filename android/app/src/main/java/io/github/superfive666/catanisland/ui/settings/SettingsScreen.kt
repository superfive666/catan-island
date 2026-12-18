package io.github.superfive666.catanisland.ui.settings

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.i18n.AppLanguage
import io.github.superfive666.catanisland.ui.art.MaterialButton
import io.github.superfive666.catanisland.ui.art.MaterialInk
import io.github.superfive666.catanisland.ui.art.engraved
import io.github.superfive666.catanisland.ui.common.DockButton
import io.github.superfive666.catanisland.ui.common.LandscapeFrame
import io.github.superfive666.catanisland.ui.common.ParchmentCard
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme

/** The settings screen, wired to [vm]. */
@Composable
fun SettingsScreen(vm: SettingsViewModel, onBack: () -> Unit) {
    val soundOn by vm.soundOn.collectAsStateWithLifecycle()
    val language by vm.language.collectAsStateWithLifecycle()
    SettingsContent(soundOn, vm::setSoundOn, language, vm::setLanguage, onBack)
}

/**
 * Stateless settings UI: the sound switch and the language on the stage as rows of choices (the picked one in brass,
 * like the seat count when creating a room), Back in the dock. A choice applies at once; there is nothing to save.
 */
@Composable
fun SettingsContent(
    soundOn: Boolean,
    onSound: (Boolean) -> Unit,
    language: AppLanguage,
    onLanguage: (AppLanguage) -> Unit,
    onBack: () -> Unit,
) {
    LandscapeFrame(
        stage = {
            ParchmentCard(Modifier.widthIn(max = 480.dp).testTag("settings")) {
                Column(
                    Modifier.verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Text(
                        stringResource(R.string.settings_title),
                        style = MaterialTheme.typography.titleLarge.merge(engraved(MaterialInk.Ink)),
                    )
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(stringResource(R.string.settings_sound), Modifier.weight(1f))
                        SoundChoice(R.string.settings_sound_on, on = true, soundOn, onSound, "settings_sound_on")
                        SoundChoice(R.string.settings_sound_off, on = false, soundOn, onSound, "settings_sound_off")
                    }
                    Text(stringResource(R.string.settings_sound_hint), style = MaterialTheme.typography.bodySmall)
                    Text(stringResource(R.string.settings_language))
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        AppLanguage.entries.forEach { LanguageChoice(it, language, onLanguage, Modifier.weight(1f)) }
                    }
                    Text(stringResource(R.string.settings_language_hint), style = MaterialTheme.typography.bodySmall)
                }
            }
        },
        dock = {
            DockButton(stringResource(R.string.back), onBack, "settings_back", primary = false)
        },
    )
}

@Composable
private fun SoundChoice(label: Int, on: Boolean, soundOn: Boolean, onSound: (Boolean) -> Unit, tag: String) {
    MaterialButton(
        stringResource(label),
        { onSound(on) },
        Modifier.width(72.dp).semantics { selected = soundOn == on },
        primary = soundOn == on,
        tag = tag,
    )
}

@Composable
private fun LanguageChoice(
    choice: AppLanguage,
    language: AppLanguage,
    onLanguage: (AppLanguage) -> Unit,
    modifier: Modifier,
) {
    MaterialButton(
        stringResource(choice.label),
        { onLanguage(choice) },
        modifier.semantics { selected = language == choice },
        primary = language == choice,
        tag = "settings_language_${choice.name.lowercase()}",
    )
}

/** A language's name on its button: each language in its own words, so it can be found in any of them. */
private val AppLanguage.label: Int
    get() = when (this) {
        AppLanguage.SYSTEM -> R.string.settings_language_system
        AppLanguage.ENGLISH -> R.string.language_english
        AppLanguage.CHINESE -> R.string.language_chinese
    }

@Preview(widthDp = 667, heightDp = 375)
@Composable
private fun SettingsPreview() {
    CatIslandTheme {
        SettingsContent(soundOn = true, onSound = {}, language = AppLanguage.SYSTEM, onLanguage = {}, onBack = {})
    }
}
