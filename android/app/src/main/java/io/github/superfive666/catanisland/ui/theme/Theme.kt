package io.github.superfive666.catanisland.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import io.github.superfive666.catanisland.R

/** Island palette: warm table wood, sea, parchment surfaces and brass for the primary action. */
object IslandColors {
    val SeaDeep = Color(0xFF083D52)
    val Sea = Color(0xFF0E5A78)
    val Sand = Color(0xFFF6ECD2)
    val Gold = Color(0xFFE8C46A)
    val Ink = Color(0xFF3B2614)
    val Online = Color(0xFF3FA34D)
    val Offline = Color(0xFF9AA5AB)
}

/**
 * Cinzel (SIL OFL 1.1, res/raw/cinzel_ofl.txt): a carved Roman serif for titles, buttons and the number tokens.
 * Body text stays on the system sans for legibility at small sizes.
 */
val CinzelFamily = FontFamily(
    Font(R.font.cinzel_regular, FontWeight.Normal),
    Font(R.font.cinzel_bold, FontWeight.Bold),
)

private val scheme = lightColorScheme(
    primary = Color(0xFFB8862E),
    onPrimary = Color(0xFF2A1A08),
    secondary = Color(0xFF6B4524),
    onSecondary = Color(0xFFFFF1D6),
    background = Color(0xFF6B4524),
    onBackground = Color(0xFFFFF1D6),
    surface = Color(0xFFF1E0BC),
    onSurface = IslandColors.Ink,
    error = Color(0xFFA3261B),
)

private val typography = Typography().let { base ->
    base.copy(
        displaySmall = base.displaySmall.copy(fontFamily = CinzelFamily, fontWeight = FontWeight.Bold),
        headlineLarge = base.headlineLarge.copy(fontFamily = CinzelFamily, fontWeight = FontWeight.Bold),
        headlineMedium = base.headlineMedium.copy(fontFamily = CinzelFamily, fontWeight = FontWeight.Bold),
        headlineSmall = base.headlineSmall.copy(fontFamily = CinzelFamily, fontWeight = FontWeight.Bold),
        titleLarge = base.titleLarge.copy(fontFamily = CinzelFamily, fontWeight = FontWeight.Bold),
        titleMedium = base.titleMedium.copy(fontFamily = CinzelFamily, fontWeight = FontWeight.Bold),
        titleSmall = base.titleSmall.copy(fontFamily = CinzelFamily, fontWeight = FontWeight.Bold),
    )
}

/** App theme; one light scheme, since the table art defines its own lighting. */
@Composable
fun CatIslandTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = scheme, typography = typography, content = content)
}
