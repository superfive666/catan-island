package io.github.superfive666.catanisland.data

import io.github.superfive666.catanisland.data.net.GameEndReason
import io.github.superfive666.catanisland.data.net.GameResult
import io.github.superfive666.catanisland.data.net.RoomStatus
import io.github.superfive666.catanisland.testing.Samples
import io.github.superfive666.catanisland.testing.Samples.game
import io.github.superfive666.catanisland.testing.Samples.room
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Test

class RoomGameReducerTest {
    private val playing = RoomGame(room(status = RoomStatus.PLAYING), GameFeed("482913", game(10)))

    @Test
    fun roomSnapshot_replacesTheRoom() {
        val next = reduce(RoomGame(), RoomGameInput.RoomSnapshot(room()))
        assertEquals("482913", next.room?.number)
        assertNull(next.game)
    }

    @Test
    fun gameVersions_areMonotonic() {
        assertSame(playing, reduce(playing, RoomGameInput.GameSnapshot("482913", game(10))))
        assertSame(playing, reduce(playing, RoomGameInput.GameSnapshot("482913", game(9))))
        assertEquals(11, reduce(playing, RoomGameInput.GameSnapshot("482913", game(11))).game?.version)
    }

    @Test
    fun gameOfAnotherRoom_isDropped() {
        assertSame(playing, reduce(playing, RoomGameInput.GameSnapshot("111111", game(99))))
    }

    @Test
    fun staleOpenSnapshot_ofAPlayingRoom_isDropped() {
        assertSame(playing, reduce(playing, RoomGameInput.RoomSnapshot(room(status = RoomStatus.OPEN))))
    }

    @Test
    fun playingSnapshot_keepsTheGame() {
        val next = reduce(playing, RoomGameInput.RoomSnapshot(room(status = RoomStatus.PLAYING)))
        assertEquals(10, next.game?.version)
    }

    @Test
    fun anotherRoom_dropsTheOldGame() {
        val next = reduce(playing, RoomGameInput.RoomSnapshot(room("111111")))
        assertEquals("111111", next.room?.number)
        assertNull(next.game)
    }

    @Test
    fun closedOrFinished_endsTheRoom() {
        assertEquals(RoomGame(), reduce(playing, RoomGameInput.Closed("482913")))
        assertEquals(RoomGame(), reduce(playing, RoomGameInput.RoomSnapshot(room(status = RoomStatus.FINISHED))))
        assertSame(playing, reduce(playing, RoomGameInput.Closed("111111")))
    }

    @Test
    fun unknownStatus_keepsTheRoom() {
        val next = reduce(playing, RoomGameInput.RoomSnapshot(room(status = RoomStatus.UNKNOWN)))
        assertEquals(RoomStatus.UNKNOWN, next.room?.status)
        assertEquals(10, next.game?.version)
    }

    @Test
    fun aFinishedGame_outlivesItsRoom_untilDismissed() {
        val over = Samples.gameOver(11)
        val ended = reduce(playing, RoomGameInput.GameSnapshot("482913", over))
        val result = GameResult(winnerSeat = 1, reason = GameEndReason.VICTORY)
        val closed = reduce(ended, RoomGameInput.Closed("482913", result))
        assertNull(closed.room)
        assertNull(closed.game)
        assertEquals(FinishedGame(GameFeed("482913", over), result), closed.finished)
        // The action's own response, racing room.closed, does not bring the game back.
        assertSame(closed, reduce(closed, RoomGameInput.GameSnapshot("482913", Samples.gameOver(12))))
        assertNull(reduce(closed, RoomGameInput.DismissResults).finished)
        assertNull(reduce(closed, RoomGameInput.Cleared).finished)
        assertNull(reduce(closed, RoomGameInput.RoomSnapshot(room(number = "111111"))).finished)
    }

    @Test
    fun aRoomClosedMidGame_keepsNoResults_unlessTheCloseNamesOne() {
        assertNull(reduce(playing, RoomGameInput.Closed("482913")).finished)
        val result = GameResult(winnerSeat = 2, reason = GameEndReason.ROUND_LIMIT)
        assertEquals(playing.game, reduce(playing, RoomGameInput.Closed("482913", result)).finished?.feed)
        // A finished room snapshot (a REST read) ends the room like room.closed.
        val ended = reduce(playing, RoomGameInput.GameSnapshot("482913", Samples.gameOver(11)))
        assertEquals(
            11,
            reduce(ended, RoomGameInput.RoomSnapshot(room(status = RoomStatus.FINISHED))).finished?.feed?.version,
        )
    }
}
