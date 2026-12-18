package io.github.superfive666.catanisland.ui.credits

import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import io.github.superfive666.catanisland.ui.assertTextIs
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], qualifiers = "w667dp-h375dp-land")
class CreditsScreenTest {
    @get:Rule
    val compose = createComposeRule()

    @Test
    fun attributionPhotos_showAuthorTitleLicenceSourceAndChanges() {
        var back = false
        compose.setContent { CatIslandTheme { CreditsScreen(onBack = { back = true }) } }
        compose.onNodeWithTag("credit_0_work").assertTextIs("“Ripe wheat ears” by Jazzmaster1997")
        compose.onNodeWithTag("credit_0_license")
            .assertTextIs("Licence: CC BY 4.0 — https://creativecommons.org/licenses/by/4.0/")
        compose.onNodeWithTag("credit_0_changes").assertTextIs("Changes: Cropped, scaled to 640×800 and colour-graded")
        compose.onNodeWithTag(
            "credit_0_source",
        ).assertTextIs("https://commons.wikimedia.org/wiki/File:Ripe_wheat_ears.jpg")
        compose.onNodeWithTag("credit_1_work").assertTextIs("“Nanisivik Ore” by Mike Beauregard")
        compose.onNodeWithTag("credit_1_license")
            .assertTextIs("Licence: CC BY 2.0 — https://creativecommons.org/licenses/by/2.0/")
        compose.onNodeWithTag("credit_1_changes").assertTextIs("Changes: Cropped and scaled to 640×800")
        compose.onNodeWithTag("credits_back").performClick()
        assertTrue(back)
    }

    @Test
    fun fontLicence_unfoldsTheFullOflText() {
        compose.setContent { CatIslandTheme { CreditsScreen(onBack = {}) } }
        compose.onNodeWithTag("credits_font_license").performScrollTo().performClick()
        val text = compose.onNodeWithTag("credits_ofl").performScrollTo().fetchSemanticsNode()
            .config[SemanticsProperties.Text].joinToString("") { it.text }
        assertTrue(text.contains("SIL OPEN FONT LICENSE Version 1.1"))
        assertTrue(text.contains("Cinzel"))
    }

    @Test
    fun soundEffects_areCreditedAsOurOwn() {
        compose.setContent { CatIslandTheme { CreditsScreen(onBack = {}) } }
        val text = compose.onNodeWithTag("credits_sound", useUnmergedTree = true).performScrollTo()
            .fetchSemanticsNode().let { node ->
                node.children.flatMap { it.config.getOrElse(SemanticsProperties.Text) { emptyList() } }
                    .joinToString(" ") { it.text }
            }
        assertTrue(text.contains("synthesised for CatIsland"))
        assertTrue(text.contains("no recordings, samples or third-party audio"))
    }
}
