package io.github.superfive666.catanisland.ui.credits

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.ui.art.MaterialInk
import io.github.superfive666.catanisland.ui.art.engraved
import io.github.superfive666.catanisland.ui.common.DockButton
import io.github.superfive666.catanisland.ui.common.LandscapeFrame
import io.github.superfive666.catanisland.ui.common.ParchmentCard
import io.github.superfive666.catanisland.ui.game.parchmentTile

/**
 * Who made the art and type in the app, and under which licence (research/assets/05-art/CREDITS.md). The CC BY
 * photos and the OFL font require this in-app notice: author, title, original link, licence and the changes made.
 * The sound effects are our own (research/assets/06-sound/CREDITS.md) and say so.
 */
@Composable
fun CreditsScreen(onBack: () -> Unit) {
    LandscapeFrame(
        stage = {
            ParchmentCard(Modifier.fillMaxSize().testTag("credits")) {
                Column(
                    Modifier.fillMaxSize().verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Text(
                        stringResource(R.string.credits_title),
                        style = MaterialTheme.typography.titleLarge.merge(engraved(MaterialInk.Ink)),
                    )
                    Text(stringResource(R.string.credits_intro), style = MaterialTheme.typography.bodySmall)
                    ArtCredits.all.forEachIndexed { i, credit -> CreditEntry(credit, "credit_$i") }
                    FontLicense()
                    SoundNote()
                }
            }
        },
        dock = {
            Sources()
            Text(stringResource(R.string.credits_dock_note), fontSize = 12.sp, lineHeight = 15.sp)
            DockButton(stringResource(R.string.back), onBack, "credits_back", primary = false)
        },
    )
}

/** The libraries the art came from, one engraved line each with its file count and licences. */
@Composable
private fun Sources() {
    Column(
        Modifier.fillMaxWidth().parchmentTile(framed = true).padding(10.dp).testTag("credits_sources"),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Text(
            stringResource(R.string.credits_sources_title),
            style = MaterialTheme.typography.titleSmall.merge(engraved(MaterialInk.Ink)),
        )
        creditSources().forEach { source ->
            Text(
                buildAnnotatedString {
                    withStyle(SpanStyle(fontWeight = FontWeight.Bold)) { append(source.name) }
                    append("  ")
                    append(
                        pluralStringResource(
                            R.plurals.credits_source_files,
                            source.files,
                            source.files,
                            source.licenses.map {
                                stringResource(it.label)
                            }.joinToString(stringResource(R.string.list_separator)),
                        ),
                    )
                },
                color = MaterialInk.Ink,
                fontSize = 12.sp,
                lineHeight = 15.sp,
            )
        }
    }
}

@Composable
private fun CreditEntry(credit: Credit, tag: String) {
    val uri = LocalUriHandler.current
    Column(
        Modifier.fillMaxWidth().parchmentTile(framed = credit.license.attribution).padding(8.dp).testTag(tag),
        verticalArrangement = Arrangement.spacedBy(1.dp),
    ) {
        Text(stringResource(credit.use), fontWeight = FontWeight.Bold, color = MaterialInk.Ink, fontSize = 13.sp)
        SelectionContainer {
            Column {
                Text(
                    stringResource(R.string.credits_work, credit.title, credit.author),
                    color = MaterialInk.Ink,
                    fontSize = 12.sp,
                    modifier = Modifier.testTag("${tag}_work"),
                )
                Text(
                    stringResource(R.string.credits_license, stringResource(credit.license.label), credit.license.url),
                    color = MaterialInk.Ink,
                    fontSize = 11.sp,
                    modifier = Modifier.testTag("${tag}_license"),
                )
                Text(
                    stringResource(R.string.credits_changes, stringResource(credit.changes)),
                    color = MaterialInk.Ink,
                    fontSize = 11.sp,
                    modifier = Modifier.testTag("${tag}_changes"),
                )
            }
        }
        // Fixed, reviewed URLs from the credits table only; never user content.
        Text(
            credit.source,
            color = Color(0xFF6E3A10),
            fontSize = 11.sp,
            textDecoration = TextDecoration.Underline,
            modifier = Modifier
                .clickable { runCatching { uri.openUri(credit.source) } }
                .testTag("${tag}_source"),
        )
    }
}

/** Where the sound effects come from: made for the app, no third-party audio. */
@Composable
private fun SoundNote() {
    Column(
        Modifier.fillMaxWidth().parchmentTile(framed = false).padding(8.dp).testTag("credits_sound"),
        verticalArrangement = Arrangement.spacedBy(1.dp),
    ) {
        Text(stringResource(R.string.credits_sound_title), fontWeight = FontWeight.Bold, color = MaterialInk.Ink)
        Text(stringResource(R.string.credits_sound), color = MaterialInk.Ink, fontSize = 12.sp)
    }
}

/** The full SIL OFL text the font licence requires to travel with the font, folded until asked for. */
@Composable
private fun FontLicense() {
    var open by rememberSaveable { mutableStateOf(false) }
    val context = LocalContext.current
    val text = remember(open) {
        if (open) context.resources.openRawResource(R.raw.cinzel_ofl).bufferedReader().use { it.readText() } else ""
    }
    DockButton(
        stringResource(if (open) R.string.credits_font_license_hide else R.string.credits_font_license_show),
        { open = !open },
        "credits_font_license",
        primary = false,
    )
    if (open) {
        SelectionContainer {
            Text(
                text,
                color = MaterialInk.Ink,
                fontSize = 10.sp,
                lineHeight = 13.sp,
                modifier = Modifier.testTag("credits_ofl"),
            )
        }
    }
}
