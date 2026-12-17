package io.github.superfive666.catanisland.domain

/**
 * Client-side checks for what the user types before a room request is sent. They mirror contracts/openapi.yaml
 * (RoomNumber, RoomPassword) so obvious typos never reach the server; the server still validates everything.
 */
object RoomInput {
    private val numberRegex = Regex("^[1-9][0-9]{5}$")
    private val passwordRegex = Regex("^[0-9]{6}$")

    /** True for a 6-digit room number without a leading zero (ASCII digits only). */
    fun isValidNumber(input: String): Boolean = numberRegex.matches(input)

    /** True for an empty password (open room) or exactly 6 ASCII digits. */
    fun isValidPassword(input: String): Boolean = input.isEmpty() || passwordRegex.matches(input)
}
