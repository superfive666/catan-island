package io.github.superfive666.catanisland.domain

/**
 * Client-side checks for login and profile input, mirroring contracts/openapi.yaml (`loginDev.username`,
 * `Nickname`) and the server's validator, so a typo is caught before a request. The server still validates.
 */
object ProfileInput {
    /** Longest nickname, in code points. */
    const val MAX_NICKNAME = 20

    /** Longest dev username. */
    const val MAX_USERNAME = 20

    private val usernameRegex = Regex("^[a-z0-9_]{3,20}$")

    /** True for a dev-login username: 3-20 of `a-z`, `0-9`, `_`. */
    fun isValidUsername(input: String): Boolean = usernameRegex.matches(input)

    /** Lowercases [input] and drops characters a dev username cannot contain. */
    fun cleanUsername(input: String): String =
        input.lowercase().filter { it in 'a'..'z' || it in '0'..'9' || it == '_' }.take(MAX_USERNAME)

    /** True for a nickname the server accepts as is: 1-20 letters, digits, space, `_` or `-`, no outer spaces. */
    fun isValidNickname(input: String): Boolean {
        if (input != input.trim()) return false
        val count = input.codePointCount(0, input.length)
        if (count !in 1..MAX_NICKNAME) return false
        var i = 0
        while (i < input.length) {
            val cp = input.codePointAt(i)
            if (!Character.isLetter(cp) &&
                !Character.isDigit(cp) &&
                cp != ' '.code &&
                cp != '_'.code &&
                cp != '-'.code
            ) {
                return false
            }
            i += Character.charCount(cp)
        }
        return true
    }
}
