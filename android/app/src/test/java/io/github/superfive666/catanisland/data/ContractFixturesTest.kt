package io.github.superfive666.catanisland.data

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Parses contract examples straight from contracts/examples, so model drift fails the Android build. */
class ContractFixturesTest {
    private val examples = File(System.getProperty("catan.contractsDir"), "examples")

    private fun read(name: String): String = File(examples, name).readText()

    @Test
    fun authConfig() {
        val config = ApiJson.decodeFromString<AuthConfig>(read("AuthConfig.json"))
        assertTrue(config.googleClientId.isNotEmpty())
        assertEquals(false, config.devLoginEnabled)
    }

    @Test
    fun appRelease() {
        val release = ApiJson.decodeFromString<AppRelease>(read("AppRelease.json"))
        assertEquals("/download/catan-island.apk", release.url)
        assertEquals(64, release.sha256.length)
    }
}
