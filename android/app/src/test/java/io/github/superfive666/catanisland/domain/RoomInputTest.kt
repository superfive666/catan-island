package io.github.superfive666.catanisland.domain

import org.junit.Assert.assertEquals
import org.junit.Test

class RoomInputTest {
    @Test
    fun roomNumbers() {
        mapOf("482913" to true, "100000" to true, "012345" to false, "48291" to false, "４８２９１３" to false)
            .forEach { (input, want) -> assertEquals(input, want, RoomInput.isValidNumber(input)) }
    }

    @Test
    fun passwords() {
        mapOf("" to true, "042917" to true, "42917" to false, "04291a" to false, "０４２９１７" to false)
            .forEach { (input, want) -> assertEquals(input, want, RoomInput.isValidPassword(input)) }
    }
}
