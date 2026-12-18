package io.github.superfive666.catanisland

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * The app's foreground/background, counted over started activity instances and owned by the process, not by one
 * activity. Back finishes the activity while the process lives on; a timer held by that finished instance would
 * fire into the next one's session. Here every start cancels the one pending pause, whichever instance began it,
 * and a stop that leaves another instance started (a relaunch overlapping the old one's stop) changes nothing.
 *
 * [onForeground] runs on every start; [onBackground] at once when the last instance stops; [pause] [graceMs] later
 * unless an instance starts meanwhile (sharing the room number must not drop the socket).
 */
class AppPresence(
    private val scope: CoroutineScope,
    private val graceMs: Long,
    private val onForeground: () -> Unit,
    private val onBackground: () -> Unit,
    private val pause: () -> Unit,
) {
    private var started = 0
    private var pauseJob: Job? = null

    /** True while at least one activity instance is started. */
    val inForeground: Boolean get() = started > 0

    /** An activity instance started. */
    fun activityStarted() {
        started++
        pauseJob?.cancel()
        pauseJob = null
        onForeground()
    }

    /** An activity instance stopped (including one that is finishing for good). */
    fun activityStopped() {
        started = (started - 1).coerceAtLeast(0)
        if (started > 0) return
        onBackground()
        pauseJob?.cancel()
        pauseJob = scope.launch {
            delay(graceMs)
            pause()
        }
    }

    companion object {
        /** How long the socket outlives the app leaving the screen. */
        const val BACKGROUND_GRACE_MS = 30_000L
    }
}
