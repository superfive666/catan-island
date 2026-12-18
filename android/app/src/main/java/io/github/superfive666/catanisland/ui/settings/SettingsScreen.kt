package io.github.superfive666.catanisland.ui.settings

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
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
    SettingsContent(soundOn, vm::setSoundOn, onBack)
}

/**
 * Stateless settings UI: the sound switch on the stage as two choices (the picked one in brass, like the seat count
 * when creating a room), Back in the dock. A choice applies at once; there is nothing to save.
 */
@Composable
fun SettingsContent(soundOn: Boolean, onSound: (Boolean) -> Unit, onBack: () -> Unit) {
    LandscapeFrame(
        stage = {
            ParchmentCard(Modifier.widthIn(max = 480.dp).testTag("settings")) {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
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

@Preview(widthDp = 667, heightDp = 375)
@Composable
private fun SettingsPreview() {
    CatIslandTheme { SettingsContent(soundOn = true, onSound = {}, onBack = {}) }
}
