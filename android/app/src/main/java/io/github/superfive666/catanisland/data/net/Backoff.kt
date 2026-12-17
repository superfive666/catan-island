package io.github.superfive666.catanisland.data.net

import kotlin.math.min
import kotlin.random.Random

/**
 * Exponential backoff with "equal jitter": attempt n waits a random time in [cap/2, cap] with
 * cap = min(maxMs, baseMs * 2^n), so reconnecting clients spread out instead of hitting the server in lockstep.
 */
class Backoff(
    private val baseMs: Long = 500,
    private val maxMs: Long = 30_000,
    private val random: Random = Random.Default,
) {
    init {
        require(baseMs > 0 && maxMs >= baseMs) { "need 0 < baseMs <= maxMs" }
    }

    /** Delay before attempt [attempt] (0-based). */
    fun delayFor(attempt: Int): Long {
        val cap = min(maxMs, baseMs shl attempt.coerceIn(0, MAX_SHIFT))
        val half = cap / 2
        return half + random.nextLong(cap - half + 1)
    }

    private companion object {
        const val MAX_SHIFT = 20
    }
}
