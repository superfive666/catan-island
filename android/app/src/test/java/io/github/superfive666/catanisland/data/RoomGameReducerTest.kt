package io.github.superfive666.catanisland.data

import io.github.superfive666.catanisland.data.net.RoomStatus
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
}
