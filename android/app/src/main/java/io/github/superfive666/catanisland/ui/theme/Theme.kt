package io.github.superfive666.catanisland.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

/** Island palette: deep sea chrome, sand surfaces, gold for the primary action. */
object IslandColors {
    val SeaDeep = Color(0xFF083D52)
    val Sea = Color(0xFF0E5A78)
    val Sand = Color(0xFFF6ECD2)
    val Gold = Color(0xFFE8C46A)
    val Ink = Color(0xFF1D2A30)
    val Online = Color(0xFF3FA34D)
    val Offline = Color(0xFF9AA5AB)
}

private val scheme = lightColorScheme(
    primary = IslandColors.Gold,
    onPrimary = IslandColors.Ink,
    secondary = IslandColors.Sea,
    onSecondary = Color.White,
    background = IslandColors.SeaDeep,
    onBackground = Color.White,
    surface = IslandColors.Sand,
    onSurface = IslandColors.Ink,
)

/** App theme; one light scheme, since the table art defines its own lighting. */
@Composable
fun CatIslandTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = scheme, content = content)
}
