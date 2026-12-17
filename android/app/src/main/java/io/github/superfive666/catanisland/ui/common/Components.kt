package io.github.superfive666.catanisland.ui.common

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import io.github.superfive666.catanisland.domain.RoomInput
import io.github.superfive666.catanisland.ui.theme.IslandColors

/**
 * The landscape layout every screen uses: a wide stage on the left and a dock on the right in the thumb zone.
 * Designed for a landscape phone as short as an iPhone SE-class height; there is no portrait variant. The dock
 * scrolls if its controls do not fit.
 */
@Composable
fun LandscapeFrame(stage: @Composable () -> Unit, dock: @Composable () -> Unit) {
    Row(
        modifier = Modifier
            .fillMaxSize()
            .background(IslandColors.SeaDeep)
            .safeDrawingPadding(),
    ) {
        Box(
            Modifier.weight(STAGE_WEIGHT).fillMaxHeight().padding(16.dp),
            contentAlignment = Alignment.Center,
        ) { stage() }
        Column(
            Modifier
                .weight(DOCK_WEIGHT)
                .fillMaxHeight()
                .background(IslandColors.Sand)
                .verticalScroll(rememberScrollState())
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterVertically),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) { dock() }
    }
}

private const val STAGE_WEIGHT = 0.64f
private const val DOCK_WEIGHT = 0.36f

/** Primary dock action: full dock width, 48 dp minimum touch target. */
@Composable
fun DockButton(text: String, onClick: () -> Unit, tag: String, enabled: Boolean = true, primary: Boolean = true) {
    val modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp).testTag(tag)
    if (primary) {
        Button(onClick = onClick, enabled = enabled, modifier = modifier) { Text(text) }
    } else {
        // Ink on sand: the theme's gold primary is too faint as text on the dock's sand surface.
        OutlinedButton(
            onClick = onClick,
            enabled = enabled,
            modifier = modifier,
            colors = ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.onSurface),
        ) { Text(text) }
    }
}

/** A message shown in the dock or a dialog in the error colour. */
@Composable
fun ErrorLine(text: UiText?, tag: String = "error") {
    if (text != null) {
        Text(
            text.resolve(),
            color = MaterialTheme.colorScheme.error,
            style = MaterialTheme.typography.bodySmall,
            modifier = Modifier.testTag(tag),
        )
    }
}

/**
 * A 6-digit field (room number or password): keeps ASCII digits only, shows [rule] while the input is invalid.
 * [secret] masks the digits.
 */
@Composable
fun DigitField(
    value: String,
    onValue: (String) -> Unit,
    label: String,
    rule: String,
    valid: Boolean,
    tag: String,
    secret: Boolean = false,
) {
    OutlinedTextField(
        value = value,
        onValueChange = { onValue(RoomInput.digits(it)) },
        label = { Text(label) },
        singleLine = true,
        isError = !valid,
        supportingText = if (valid) null else ({ Text(rule) }),
        keyboardOptions = KeyboardOptions(
            keyboardType = if (secret) KeyboardType.NumberPassword else KeyboardType.Number,
        ),
        visualTransformation = if (secret) PasswordVisualTransformation() else VisualTransformation.None,
        modifier = Modifier.fillMaxWidth().testTag(tag),
    )
}
