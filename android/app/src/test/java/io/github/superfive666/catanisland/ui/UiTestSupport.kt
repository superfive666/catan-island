package io.github.superfive666.catanisland.ui

import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.SemanticsNodeInteraction
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.isEnabled
import androidx.compose.ui.test.junit4.ComposeContentTestRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextClearance
import androidx.compose.ui.test.performTextInput
import org.junit.Assert.assertEquals

/** Waits (real time, the network is real) until a node matching [matcher] exists. */
@OptIn(ExperimentalTestApi::class)
fun ComposeContentTestRule.waitFor(matcher: SemanticsMatcher, timeoutMs: Long = 5_000) =
    waitUntilAtLeastOneExists(matcher, timeoutMs)

/**
 * How long the flow tests' FakeServer holds each write's answer (FakeServer.writeReplyDelayMs). The server pushes a
 * write's new state before it answers, so a fast machine and a slow runner can see the two in either order; the lag
 * makes every run meet the push first, the order that exposes taps on controls still disabled by a running command.
 */
const val WRITE_REPLY_LAG_MS = 300L

/**
 * Taps [tag] once it is enabled. A write's push can draw the next controls before the write's own answer arrives,
 * and screens keep controls disabled while a command runs: a tap then would do nothing.
 */
fun ComposeContentTestRule.tapWhenEnabled(tag: String, scroll: Boolean = false) {
    waitFor(hasTestTag(tag) and isEnabled())
    val node = onNodeWithTag(tag)
    (if (scroll) node.performScrollTo() else node).performClick()
}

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
