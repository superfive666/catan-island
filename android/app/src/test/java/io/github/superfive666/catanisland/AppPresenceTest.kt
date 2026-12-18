package io.github.superfive666.catanisland

import io.github.superfive666.catanisland.data.net.ConnectionState
import io.github.superfive666.catanisland.testing.FakeServer
import io.github.superfive666.catanisland.testing.TestClient
import io.github.superfive666.catanisland.testing.await
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Foreground/background across activity instances. The regression: Back finished the activity, whose own 30 s
 * pause timer survived it and dropped the relaunched instance's socket ("lost touch" 30 s after returning).
 */
@OptIn(ExperimentalCoroutinesApi::class)
class AppPresenceTest {
    private val scope = TestScope(StandardTestDispatcher())
    private val calls = mutableListOf<String>()
    private val presence = AppPresence(
        scope = scope,
        graceMs = GRACE_MS,
        onForeground = { calls += "foreground" },
        onBackground = { calls += "background" },
        pause = { calls += "pause" },
    )

    private fun advance(ms: Long) {
        scope.advanceTimeBy(ms)
        scope.runCurrent()
    }

    @Test
    fun backThenRelaunch_theFinishedInstancesTimerNeverFires() {
        presence.activityStarted() // first instance
        presence.activityStopped() // Back: it stops and is destroyed
        advance(5_000)
        presence.activityStarted() // the relaunched instance
        advance(GRACE_MS * 3)
        assertEquals(listOf("foreground", "background", "foreground"), calls)
        assertTrue(presence.inForeground)
    }

    @Test
    fun aRelaunchOverlappingTheOldStop_staysInTheForeground() {
        presence.activityStarted()
        presence.activityStarted() // the new instance starts before the old one's stop arrives
        presence.activityStopped()
        advance(GRACE_MS * 3)
        assertEquals(listOf("foreground", "foreground"), calls)
        assertTrue(presence.inForeground)
    }

    @Test
    fun leavingTheRelaunchedInstance_pausesOnce_afterTheFullGrace() {
        presence.activityStarted()
        presence.activityStopped()
        advance(GRACE_MS - 1_000)
        presence.activityStarted()
        presence.activityStopped()
        advance(GRACE_MS - 1)
        assertFalse("paused before its own grace ran out", "pause" in calls)
        advance(GRACE_MS)
        assertEquals(1, calls.count { it == "pause" })
        assertFalse(presence.inForeground)
    }

    @Test
    fun aStrayStop_neverCountsBelowZero() {
        presence.activityStopped()
        presence.activityStarted()
        advance(GRACE_MS * 2)
        assertTrue(presence.inForeground)
        assertEquals(listOf("background", "foreground"), calls)
    }

    @Test
    fun backThenRelaunch_keepsTheRealSocketConnected() = runBlocking<Unit> {
        val server = FakeServer().also { it.start() }
        val client = TestClient(server.url)
        try {
            client.signIn("ada")
            val live =
                AppPresence(scope, GRACE_MS, { client.repo.resumeRealtime() }, {}, { client.repo.pauseRealtime() })
            live.activityStarted()
            await(client.repo.connection) { it == ConnectionState.Connected }

            live.activityStopped() // Back
            live.activityStarted() // relaunch
            advance(GRACE_MS * 2)
            assertEquals(ConnectionState.Connected, client.repo.connection.value)
            assertTrue(server.connected("ada"))

            live.activityStopped() // now really in the background: the grace still applies
            advance(GRACE_MS + 1)
            await(client.repo.connection) { it != ConnectionState.Connected }
        } finally {
            client.close()
            server.shutdown()
        }
    }

    private companion object {
        const val GRACE_MS = AppPresence.BACKGROUND_GRACE_MS
    }
}
