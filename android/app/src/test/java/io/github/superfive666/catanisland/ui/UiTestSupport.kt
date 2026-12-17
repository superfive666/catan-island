package io.github.superfive666.catanisland.ui

import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.SemanticsNodeInteraction
import androidx.compose.ui.test.junit4.ComposeContentTestRule
import androidx.compose.ui.test.performTextClearance
import androidx.compose.ui.test.performTextInput
import org.junit.Assert.assertEquals

/** Waits (real time, the network is real) until a node matching [matcher] exists. */
@OptIn(ExperimentalTestApi::class)
fun ComposeContentTestRule.waitFor(matcher: SemanticsMatcher, timeoutMs: Long = 5_000) =
    waitUntilAtLeastOneExists(matcher, timeoutMs)

/** Asserts the node's whole text. */
fun SemanticsNodeInteraction.assertTextIs(expected: String) {
    val text = fetchSemanticsNode().config[SemanticsProperties.Text].joinToString("") { it.text }
    assertEquals(expected, text)
}

/** Replaces a text field's content. */
fun SemanticsNodeInteraction.performTextReplacementCompat(text: String) {
    performTextClearance()
    performTextInput(text)
}
