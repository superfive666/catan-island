package io.github.superfive666.catanisland.i18n

import java.io.File
import javax.xml.parsers.DocumentBuilderFactory
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.w3c.dom.Element

/**
 * The translations are complete: every translatable English string and plural has a Simplified Chinese one with the
 * same placeholders, nothing in Chinese is left over from a removed key, and no Chinese hides in the English file.
 * Lint's MissingTranslation says the same at build time; this names the exact keys in a plain test run.
 */
class StringResourcesTest {
    private val english = entries(File(RES, "values/strings.xml"))
    private val chinese = entries(File(RES, "values-zh-rCN/strings.xml"))

    @Test
    fun everyTranslatableString_isInChinese_andNothingElseIs() {
        val translatable = english.filterValues { it.translatable }.keys
        assertEquals("missing in values-zh-rCN", emptySet<String>(), translatable - chinese.keys)
        assertEquals("not in values (or not translatable)", emptySet<String>(), chinese.keys - translatable)
    }

    @Test
    fun translations_keepEveryPlaceholder() {
        chinese.forEach { (key, zh) ->
            val en = english.getValue(key)
            en.texts.forEach { text -> assertEquals(key, placeholders(text), placeholders(zh.texts.first())) }
            zh.texts.forEach { text -> assertEquals(key, placeholders(en.texts.first()), placeholders(text)) }
        }
    }

    @Test
    fun chinesePlurals_haveTheOtherForm() {
        chinese.filterValues { it.plural }.forEach { (key, zh) -> assertEquals(key, listOf("other"), zh.quantities) }
    }

    @Test
    fun noTranslationIsBlank_andEnglishHoldsNoChinese() {
        chinese.forEach { (key, zh) -> zh.texts.forEach { assertTrue(key, it.isNotBlank()) } }
        english.filterValues { it.translatable }.forEach { (key, en) ->
            en.texts.forEach { assertTrue(key, CJK.find(it) == null) }
        }
    }

    private class Entry(
        val translatable: Boolean,
        val plural: Boolean,
        val quantities: List<String>,
        val texts: List<String>,
    )

    private fun entries(file: File): Map<String, Entry> {
        val root = DocumentBuilderFactory.newInstance().newDocumentBuilder().parse(file).documentElement
        val nodes = root.childNodes
        return (0 until nodes.length).mapNotNull { nodes.item(it) as? Element }.associate { e ->
            val list = e.getElementsByTagName("item")
            val items = (0 until list.length).map { list.item(it) as Element }
            val plural = e.tagName == "plurals"
            e.getAttribute("name") to Entry(
                translatable = e.getAttribute("translatable") != "false",
                plural = plural,
                quantities = items.map { it.getAttribute("quantity") },
                texts = if (plural) items.map { it.textContent } else listOf(e.textContent),
            )
        }
    }

    private fun placeholders(text: String): Set<String> = PLACEHOLDER.findAll(text).map { it.value }.toSet()

    private companion object {
        val RES = File("src/main/res")
        val PLACEHOLDER = Regex("""%\d+\$[-0-9]*[a-z]""")
        val CJK = Regex("""\p{IsHan}""")
    }
}
