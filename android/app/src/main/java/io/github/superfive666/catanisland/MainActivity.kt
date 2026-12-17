package io.github.superfive666.catanisland

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import io.github.superfive666.catanisland.ui.AppRoot
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme

/**
 * The single activity. The manifest locks it to landscape (a hard product requirement), so every Compose screen
 * may assume a wide, short window; see [io.github.superfive666.catanisland.ui.LandscapeFrame].
 */
class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent {
            CatIslandTheme {
                AppRoot()
            }
        }
    }
}
