package io.github.superfive666.catanisland.ui.common

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import io.github.superfive666.catanisland.domain.RoomInput
import io.github.superfive666.catanisland.ui.art.Material
import io.github.superfive666.catanisland.ui.art.MaterialButton
import io.github.superfive666.catanisland.ui.art.MaterialInk
import io.github.superfive666.catanisland.ui.art.MaterialPanel
import io.github.superfive666.catanisland.ui.art.Scene
import io.github.superfive666.catanisland.ui.art.SceneBackdrop
import io.github.superfive666.catanisland.ui.art.engraved
import io.github.superfive666.catanisland.ui.art.raised

/**
 * The landscape layout every screen uses: a wide stage on the left standing in [scene] (sky over a sea horizon)
 * and a walnut dock on the right in the thumb zone. Designed for a landscape phone as short as an iPhone SE-class
 * height; there is no portrait variant. The dock scrolls if its controls do not fit.
 */
@Composable
fun LandscapeFrame(stage: @Composable () -> Unit, dock: @Composable () -> Unit, scene: Scene = Scene.DAY) {
    SceneBackdrop(scene, Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxSize().safeDrawingPadding()) {
            Box(
                Modifier.weight(STAGE_WEIGHT).fillMaxHeight().padding(16.dp),
                contentAlignment = Alignment.Center,
            ) {
                CompositionLocalProvider(LocalContentColor provides MaterialInk.Cream) { stage() }
            }
            MaterialPanel(
                Material.WALNUT,
                Modifier.weight(DOCK_WEIGHT).fillMaxHeight().padding(top = 10.dp, bottom = 10.dp, end = 10.dp),
                shape = RoundedCornerShape(14.dp),
                rim = true,
                shadow = 10.dp,
            ) {
                Column(
                    Modifier
                        .fillMaxSize()
                        .verticalScroll(rememberScrollState())
                        .padding(16.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterVertically),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) { dock() }
            }
        }
    }
}

private const val STAGE_WEIGHT = 0.64f
private const val DOCK_WEIGHT = 0.36f

/** Primary dock action (brass) or a secondary one (leather): full dock width, 48 dp minimum touch target. */
@Composable
fun DockButton(text: String, onClick: () -> Unit, tag: String, enabled: Boolean = true, primary: Boolean = true) {
    MaterialButton(
        text,
        onClick,
        Modifier.fillMaxWidth(),
        enabled = enabled,
        primary = primary,
        tag = tag,
        fontSize = 13.sp,
        maxLines = 2,
    )
}

/** A parchment panel for a form or a card of facts on a scene: brass rim, ink text. */
@Composable
fun ParchmentCard(modifier: Modifier = Modifier, content: @Composable () -> Unit) {
    MaterialPanel(Material.PARCHMENT, modifier, shape = RoundedCornerShape(12.dp), rim = true, shadow = 10.dp) {
        Box(Modifier.padding(16.dp)) { content() }
    }
}

/** A confirm dialog on parchment: [title], [body], then [dismiss] (leather) and [confirm] (brass). */
@Composable
fun MaterialDialog(
    title: String,
    body: String,
    confirm: String,
    confirmTag: String,
    dismiss: String,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
) {
    Dialog(onDismissRequest = onDismiss) {
        ParchmentCard(Modifier.widthIn(max = 420.dp)) {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(title, style = MaterialTheme.typography.titleLarge.merge(engraved(MaterialInk.Ink)))
                Text(body, style = MaterialTheme.typography.bodyMedium)
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    MaterialButton(dismiss, onDismiss, Modifier.weight(1f), primary = false)
                    MaterialButton(confirm, onConfirm, Modifier.weight(1f), tag = confirmTag)
                }
            }
        }
    }
}

/** A message shown in the dock or a dialog in the error colour. */
@Composable
fun ErrorLine(text: UiText?, tag: String = "error") {
    if (text != null) {
        Text(
            text.resolve(),
            color = Color(0xFFFFB4A8),
            style = MaterialTheme.typography.bodySmall.merge(raised(Color(0xFFFFB4A8))),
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
        colors = parchmentFieldColors(),
        modifier = Modifier.fillMaxWidth().testTag(tag),
    )
}

/** Text field colours for ink on parchment: brass focus, a faint paper wash behind the text. */
@Composable
fun parchmentFieldColors() = OutlinedTextFieldDefaults.colors(
    focusedTextColor = MaterialInk.Ink,
    unfocusedTextColor = MaterialInk.Ink,
    focusedContainerColor = Color.White.copy(alpha = 0.35f),
    unfocusedContainerColor = Color.White.copy(alpha = 0.22f),
    focusedBorderColor = MaterialInk.BrassDark,
    unfocusedBorderColor = MaterialInk.Ink.copy(alpha = 0.45f),
    focusedLabelColor = MaterialInk.BrassDark,
    unfocusedLabelColor = MaterialInk.Ink.copy(alpha = 0.7f),
    cursorColor = MaterialInk.BrassDark,
)

/** Text field colours for cream text on the walnut dock. */
@Composable
fun walnutFieldColors() = OutlinedTextFieldDefaults.colors(
    focusedTextColor = MaterialInk.Cream,
    unfocusedTextColor = MaterialInk.Cream,
    focusedContainerColor = Color.Black.copy(alpha = 0.22f),
    unfocusedContainerColor = Color.Black.copy(alpha = 0.16f),
    focusedBorderColor = MaterialInk.BrassLight,
    unfocusedBorderColor = MaterialInk.BrassMid,
    focusedLabelColor = MaterialInk.BrassLight,
    unfocusedLabelColor = MaterialInk.Cream.copy(alpha = 0.8f),
    focusedSupportingTextColor = MaterialInk.Cream,
    unfocusedSupportingTextColor = MaterialInk.Cream.copy(alpha = 0.85f),
    cursorColor = MaterialInk.BrassLight,
    errorTextColor = MaterialInk.Cream,
    errorContainerColor = Color.Black.copy(alpha = 0.22f),
    errorSupportingTextColor = Color(0xFFFFB4A8),
    errorLabelColor = Color(0xFFFFB4A8),
)
