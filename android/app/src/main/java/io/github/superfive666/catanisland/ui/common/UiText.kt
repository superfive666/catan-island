package io.github.superfive666.catanisland.ui.common

import androidx.annotation.StringRes
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.ui.res.stringResource
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.net.ApiException
import io.github.superfive666.catanisland.data.net.ErrorCode

/** A user-facing message resolved from resources at render time. */
@Immutable
data class UiText(@StringRes val id: Int, val args: List<Any> = emptyList()) {
    /** Resolves the message. */
    @Composable
    fun resolve(): String = stringResource(id, *args.toTypedArray())
}

/** A failure whose message is already chosen for the user (e.g. a Google sign-in problem). */
class UserFacingException(val text: UiText) : Exception()

/** Maps a failed command to a message. Server text is never shown: codes are stable, messages are not. */
fun Throwable.toUiText(): UiText = when (this) {
    is UserFacingException -> text
    is ApiException.Network -> UiText(R.string.err_network)
    is ApiException.Protocol -> UiText(R.string.err_protocol)
    is ApiException.Server -> UiText(code.messageRes())
    is IllegalArgumentException -> UiText(R.string.err_invalid_argument)
    else -> UiText(R.string.err_unexpected)
}

@StringRes
private fun ErrorCode.messageRes(): Int = when (this) {
    ErrorCode.INVALID_ARGUMENT -> R.string.err_invalid_argument
    ErrorCode.UNAUTHENTICATED -> R.string.err_unauthenticated
    ErrorCode.FORBIDDEN -> R.string.err_forbidden
    ErrorCode.WRONG_PASSWORD -> R.string.err_wrong_password
    ErrorCode.NOT_YOUR_TURN -> R.string.err_not_your_turn
    ErrorCode.NOT_FOUND -> R.string.err_not_found
    ErrorCode.ALREADY_IN_ROOM -> R.string.err_already_in_room
    ErrorCode.ROOM_FULL -> R.string.err_room_full
    ErrorCode.ROOM_NOT_OPEN -> R.string.err_room_not_open
    ErrorCode.VERSION_CONFLICT -> R.string.err_version_conflict
    ErrorCode.INSUFFICIENT_RESOURCES -> R.string.err_insufficient_resources
    ErrorCode.SUPPLY_EMPTY -> R.string.err_supply_empty
    ErrorCode.NO_PIECES -> R.string.err_no_pieces
    ErrorCode.DECK_EMPTY -> R.string.err_deck_empty
    ErrorCode.DEV_LIMIT -> R.string.err_dev_limit
    ErrorCode.INVALID_TRADE -> R.string.err_invalid_trade
    ErrorCode.TRADE_LIMIT -> R.string.err_trade_limit
    ErrorCode.ILLEGAL_ACTION, ErrorCode.INVALID_PLACEMENT, ErrorCode.INVALID_DISCARD, ErrorCode.INVALID_ROBBER_HEX,
    ErrorCode.INVALID_VICTIM,
    -> R.string.err_rule
    ErrorCode.RATE_LIMITED -> R.string.err_rate_limited
    ErrorCode.UNAVAILABLE -> R.string.err_unavailable
    ErrorCode.INTERNAL -> R.string.err_internal
    ErrorCode.UNKNOWN -> R.string.err_unexpected
}
