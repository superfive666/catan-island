package io.github.superfive666.catanisland.i18n

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * Keeps hardcoded text out of the UI: every string literal under `ui/` that holds a letter must look like a test tag,
 * key or path (lowercase, digits, `_ - . / : @`, with templates read as words). Anything else, "Ready", "$count $name",
 * "准备", is player-facing text that belongs in res/values (and res/values-zh-rCN).
 *
 * Not scanned: comments, annotation lines, everything after a file's first `@Preview` (sample data for the IDE),
 * and [EXEMPT_FILES]. A literal that is truly not text says why on its line with `// i18n-exempt: <reason>`.
 */
class HardcodedTextTest {
    @Test
    fun uiCode_hasNoHardcodedText() {
        val found = UI.walk().filter { it.isFile && it.extension == "kt" }
            .filter { it.relativeTo(UI).invariantSeparatorsPath !in EXEMPT_FILES }
            .flatMap { file -> offenders(file) }
            .toList()
        assertEquals("Move these to string resources:\n" + found.joinToString("\n"), emptyList<String>(), found)
    }

    @Test
    fun theScan_catchesTextAndLetsTagsThrough() {
        val sample = File.createTempFile("Sample", ".kt").apply {
            deleteOnExit()
            writeText(
                """
                Text("Ready")
                Text("准备")
                Modifier.testTag("dock_${'$'}{r.wire}")
                contentDescription = "${'$'}count ${'$'}name"
                val sep = " · "
                @Suppress("MagicNumber")
                // Text("in a comment")
                val numeral = "I" // i18n-exempt: art
                @Preview
                fun Sample() = User("Ada")
                """.trimIndent(),
            )
        }
        val literals = offenders(sample).map { it.substringAfter(' ') }
        assertEquals(listOf("\"Ready\"", "\"准备\"", "\"\$count \$name\""), literals)
    }

    private fun offenders(file: File): List<String> = file.readLines()
        .takeWhile { !it.trimStart().startsWith("@Preview") }
        .withIndex()
        .filterNot { (_, line) -> skipped(line.trimStart()) }
        .flatMap { (i, line) ->
            LITERAL.findAll(line.substringBefore(" // ")).map { it.groupValues[1] }
                .filter { text -> TEMPLATE.replace(text, "x").let { LETTER.containsMatchIn(it) && !KEY.matches(it) } }
                .map { "${file.name}:${i + 1} \"$it\"" }
        }

    /** Comments, annotations and lines marked exempt. */
    private fun skipped(line: String): Boolean =
        listOf("//", "*", "/*", "@").any { line.startsWith(it) } || EXEMPT_MARK in line

    private companion object {
        val UI = File("src/main/java/io/github/superfive666/catanisland/ui")

        /** Credits quote titles, authors and links exactly as their owners published them, in every language. */
        val EXEMPT_FILES = setOf("credits/ArtCredits.kt")
        const val EXEMPT_MARK = "// i18n-exempt:"
        val LITERAL = Regex(""""((?:[^"\\]|\\.)*)"""")

        /** A template's `${expression}` or `$name`, read as a word: `"$a $b"` is text, `"${a}_x"` a tag. */
        val TEMPLATE = Regex("""\${'$'}(\{[^}]*}|\w+)""")
        val LETTER = Regex("""\p{L}""")
        val KEY = Regex("""[a-z0-9_.\-/:@]*""")
    }
}
