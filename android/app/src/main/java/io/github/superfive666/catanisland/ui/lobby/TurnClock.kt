package io.github.superfive666.catanisland.ui.lobby

import androidx.annotation.StringRes
import io.github.superfive666.catanisland.R

/**
 * The turn clocks a host can pick before starting (contracts StartGameRequest.turn_seconds), with their names and
 * their length in minutes, shown next to the seconds on the buttons. The server accepts 30 s up to its turn hard cap (180 s by default), so every
 * tier fits a default server; the server still checks the value.
 */
enum class TurnClock(val seconds: Int, @StringRes val label: Int, @StringRes val minutes: Int) {
    QUICK(30, R.string.turn_quick, R.string.turn_minutes_30),
    STANDARD(60, R.string.turn_standard, R.string.turn_minutes_60),
    RELAXED(90, R.string.turn_relaxed, R.string.turn_minutes_90),
    LONG(120, R.string.turn_long, R.string.turn_minutes_120),
    ;

    companion object {
        /** The server's default clock (`CATAN_TURN_TIMEOUT`), preselected in the lobby. */
        val DEFAULT = STANDARD
    }
}
