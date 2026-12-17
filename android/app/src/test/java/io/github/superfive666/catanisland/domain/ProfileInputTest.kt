package io.github.superfive666.catanisland.domain

import org.junit.Assert.assertEquals
import org.junit.Test

class ProfileInputTest {
    @Test
    fun usernames() {
        mapOf("ada" to true, "ada_99" to true, "ab" to false, "Ada" to false, "a".repeat(21) to false, "ad-a" to false)
            .forEach { (input, want) -> assertEquals(input, want, ProfileInput.isValidUsername(input)) }
        assertEquals("ada_lovelace", ProfileInput.cleanUsername("Ada_Love-lace!"))
    }

    @Test
    fun nicknames() {
        mapOf(
            "Ada" to true, "小明" to true, "Ada L-2_x" to true, "a".repeat(20) to true, "😀" to false,
            "" to false, " Ada" to false, "a".repeat(21) to false, "<b>" to false, "Ada\n" to false,
        ).forEach { (input, want) -> assertEquals(input, want, ProfileInput.isValidNickname(input)) }
        // Counted in code points like the server: 20 supplementary-plane letters fit.
        assertEquals(true, ProfileInput.isValidNickname("𠀀".repeat(20)))
    }

    @Test
    fun digits() {
        assertEquals("042917", RoomInput.digits("04-29 17 99"))
        assertEquals("", RoomInput.digits("０４２９"))
    }
}
