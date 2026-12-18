package io.github.superfive666.catanisland.data

import io.github.superfive666.catanisland.data.net.GameResult
import io.github.superfive666.catanisland.data.net.Phase
import io.github.superfive666.catanisland.data.net.Room
import io.github.superfive666.catanisland.data.net.RoomStatus
import io.github.superfive666.catanisland.data.net.WsGameState

/**
 * A game snapshot tied to the room it belongs to. [receivedAtMs] is the local monotonic time it arrived: with the
 * snapshot's `server_time` it anchors countdowns, however long after arrival a screen first shows it. [live] is true
 * only for a push received while connected or an action's own response; a connect snapshot or a REST re-read is a
 * catch-up, whose events (if any) were missed and are never animated.
 */
data class GameFeed(
    val roomNumber: String,
    val state: WsGameState,
    val receivedAtMs: Long = 0,
    val live: Boolean = false,
) {
    val version: Int get() = state.version
}

/**
 * A game that ended, kept after its room closed so the results stay on screen until the player dismisses them:
 * its last snapshot and the `room.closed` [result] (null when the close carried none).
 */
data class FinishedGame(val feed: GameFeed, val result: GameResult?) {
    val roomNumber: String get() = feed.roomNumber
}

/**
 * What the client knows about the caller's room and game; a pure value, updated only by [reduce]. [finished] is
 * the last game that ended, held after its room is gone (the server closes the room right after `game_over`).
 */
data class RoomGame(val room: Room? = null, val game: GameFeed? = null, val finished: FinishedGame? = null)

/** Inputs to [reduce]. */
sealed interface RoomGameInput {
    /** A full room snapshot (WS `room.state` or a REST room response). */
    data class RoomSnapshot(val room: Room) : RoomGameInput

    /** A full game snapshot (WS `game.state`, `GET …/game` or an action response); [live] as in [GameFeed]. */
    data class GameSnapshot(
        val roomNumber: String,
        val state: WsGameState,
        val receivedAtMs: Long = 0,
        val live: Boolean = false,
    ) : RoomGameInput

    /** `room.closed` ([result] only for a finished game), or the server reports the caller is in no room any more. */
    data class Closed(val number: String, val result: GameResult? = null) : RoomGameInput

    /** The player closed the results of the finished game. */
    data object DismissResults : RoomGameInput

    /** The caller left, or signed out. */
    data object Cleared : RoomGameInput
}

/**
 * Pure state transition for room + game. Every snapshot replaces what it covers (no diffs), with three guards:
 *
 * - `game.state` versions are monotonic: a snapshot not newer than the held one is dropped (a duplicate after a
 *   reconnect, or a REST response racing its own WS push).
 * - A game belongs to one room: a game snapshot for a room other than the held one (or with no room held) is
 *   dropped, and a room snapshot for another room drops the old game.
 * - Room status only moves forward: an `open` snapshot of a room held as `playing` is a stale REST read that raced
 *   the start broadcast, and is dropped. A `finished`/`closed` snapshot ends the room like `room.closed`.
 *
 * Closing a room whose held game reached `game_over` (or whose close carries a result) keeps that game as
 * [RoomGame.finished] until [RoomGameInput.DismissResults], a sign-out, or the next room.
 */
fun reduce(current: RoomGame, input: RoomGameInput): RoomGame = when (input) {
    is RoomGameInput.RoomSnapshot -> reduceRoom(current, input.room)
    is RoomGameInput.GameSnapshot -> {
        val held = current.game
        when {
            // No room (it closed, or none yet): an action's response racing `room.closed` must not revive it.
            current.room == null || current.room.number != input.roomNumber -> current
            held != null && held.roomNumber == input.roomNumber && input.state.version <= held.version -> current
            else -> current.copy(game = GameFeed(input.roomNumber, input.state, input.receivedAtMs, input.live))
        }
    }
    is RoomGameInput.Closed -> if (current.room == null || current.room.number == input.number) {
        RoomGame(finished = finishedOf(current, input) ?: current.finished)
    } else {
        current
    }
    RoomGameInput.DismissResults -> current.copy(finished = null)
    RoomGameInput.Cleared -> RoomGame()
}

private fun reduceRoom(current: RoomGame, room: Room): RoomGame {
    val held = current.room
    if (held != null &&
        held.number == room.number &&
        held.status == RoomStatus.PLAYING &&
        room.status == RoomStatus.OPEN
    ) {
        return current
    }
    return when (room.status) {
        RoomStatus.OPEN -> RoomGame(room, game = null)
        RoomStatus.FINISHED, RoomStatus.CLOSED -> reduce(current, RoomGameInput.Closed(room.number))
        // PLAYING, or a status appended after 1.0.0: keep the room and its game.
        RoomStatus.PLAYING, RoomStatus.UNKNOWN -> RoomGame(room, current.game?.takeIf { it.roomNumber == room.number })
    }
}

/** The held game of the closing room, if it ended (its last view is `game_over`, or the close names a result). */
private fun finishedOf(current: RoomGame, closed: RoomGameInput.Closed): FinishedGame? {
    val held = current.game?.takeIf { it.roomNumber == closed.number } ?: return null
    if (held.state.view.phase != Phase.GAME_OVER && closed.result == null) return null
    return FinishedGame(held, closed.result)
}
