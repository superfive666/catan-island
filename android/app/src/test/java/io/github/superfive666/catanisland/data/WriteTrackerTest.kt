package io.github.superfive666.catanisland.data

import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class WriteTrackerTest {
    private val tracker = WriteTracker()

    @Test
    fun aReadWithNoWriteAround_isFresh() = runBlocking {
        tracker.write { }
        val mark = tracker.beginRead()
        assertTrue(tracker.isFresh(mark))
    }

    @Test
    fun aReadThatAWriteStartedAfter_isStale_evenBeforeTheWriteEnds() = runBlocking {
        val mark = tracker.beginRead()
        tracker.write { assertFalse(tracker.isFresh(mark)) }
        assertFalse(tracker.isFresh(mark))
    }

    /** The race behind the "not in a room" flake: the read began mid-write and is checked before the write ends. */
    @Test
    fun aReadBegunDuringAWrite_isStale_whenCheckedBeforeOrAfterItEnds() = runBlocking {
        lateinit var mark: WriteTracker.ReadMark
        tracker.write {
            mark = tracker.beginRead()
            assertFalse(tracker.isFresh(mark))
        }
        assertFalse(tracker.isFresh(mark))
    }

    @Test
    fun overlappingWrites_keepReadsStaleUntilTheLastEnds() = runBlocking {
        tracker.write {
            tracker.write { }
            assertFalse(tracker.isFresh(tracker.beginRead()))
        }
        assertTrue(tracker.isFresh(tracker.beginRead()))
    }

    @Test
    fun aFailedWrite_stillEnds() = runBlocking {
        runCatching { tracker.write { error("boom") } }
        assertTrue(tracker.isFresh(tracker.beginRead()))
    }
}
