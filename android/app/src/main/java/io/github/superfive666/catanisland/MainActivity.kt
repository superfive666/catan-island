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

/**
 * The single activity. The manifest locks it to landscape (a hard product requirement), so every Compose screen
 * may assume a wide, short window; see [io.github.superfive666.catanisland.ui.LandscapeFrame].
 *
 * Its start/stop is the app's foreground/background, reported to the process-wide [AppPresence]: realtime resumes
 * at once on return and pauses after a short grace in the background; sound effects stop at once. The activity holds
 * no timer of its own: after Back finishes it, the pending pause belongs to the process, so the next instance's
 * start cancels it.
 */
class MainActivity : ComponentActivity() {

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
        container.presence.activityStarted()
    }

    override fun onStop() {
        super.onStop()
        container.presence.activityStopped()
    }
}
