package io.github.superfive666.catanisland.data

import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong

/**
 * Tells a read of server state whether it raced a write of the same state, so its (possibly older) answer can be
 * dropped instead of applied over the write's. A read is stale if a write was running when it began, or if one
 * started since: the server may have answered it before that write.
 */
class WriteTracker {
    private val generation = AtomicLong()
    private val running = AtomicInteger()

    /** Marks a read beginning now; pass the result to [isFresh] before applying its answer. */
    fun beginRead(): ReadMark = ReadMark(generation.get(), running.get() > 0)

    /** True if no write was running when [mark] was taken and none has started since. */
    fun isFresh(mark: ReadMark): Boolean = !mark.overlapped && generation.get() == mark.generation

    /** Runs the write [block]; reads overlapping it in any way are stale. */
    suspend fun <T> write(block: suspend () -> T): T {
        running.incrementAndGet()
        generation.incrementAndGet()
        try {
            return block()
        } finally {
            generation.incrementAndGet()
            running.decrementAndGet()
        }
    }

    /** Where a read began, for [isFresh]. */
    data class ReadMark(val generation: Long, val overlapped: Boolean)
}
