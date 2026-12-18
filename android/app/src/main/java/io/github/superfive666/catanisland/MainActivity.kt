package io.github.superfive666.catanisland

import android.media.AudioManager
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.CompositionLocalProvider
import io.github.superfive666.catanisland.ui.AppRoot
import io.github.superfive666.catanisland.ui.art.ArtQuality
import io.github.superfive666.catanisland.ui.art.LocalArtQuality
import io.github.superfive666.catanisland.ui.art.LocalSounds
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * The single activity. The manifest locks it to landscape (a hard product requirement), so every Compose screen
 * may assume a wide, short window; see [io.github.superfive666.catanisland.ui.LandscapeFrame].
 *
 * Being the only activity, its start/stop is the app's foreground/background: realtime resumes at once on return
 * and pauses after a short grace in the background (sharing the room number must not drop the socket). Sound effects
 * stop at once in the background.
 */
class MainActivity : ComponentActivity() {
    private var pauseJob: Job? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        // The volume keys set the volume the effects play at (media), even between two sounds.
        volumeControlStream = AudioManager.STREAM_MUSIC
        val quality = ArtQuality.detect(this)
        setContent {
            CompositionLocalProvider(LocalArtQuality provides quality, LocalSounds provides container.sounds) {
                CatIslandTheme {
                    AppRoot(container)
                }
            }
        }
    }

    override fun onStart() {
        super.onStart()
        pauseJob?.cancel()
        container.sounds.foreground = true
        container.repository.resumeRealtime()
    }

    override fun onStop() {
        super.onStop()
        container.sounds.foreground = false
        pauseJob = container.appScope.launch {
            delay(BACKGROUND_GRACE_MS)
            container.repository.pauseRealtime()
        }
    }

    private companion object {
        const val BACKGROUND_GRACE_MS = 30_000L
    }
}
