package io.github.superfive666.catanisland.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.ui.theme.CatIslandTheme
import io.github.superfive666.catanisland.ui.theme.IslandColors

/** Root of the UI. Scaffold: the title screen; navigation (login, lobby, table) arrives with wp/android. */
@Composable
fun AppRoot() {
    LandscapeFrame(
        stage = { TitleStage() },
        dock = { TitleDock() },
    )
}

/**
 * The landscape layout every screen uses: a wide stage on the left (the island) and a dock on the right in the
 * thumb zone (hand, actions). Designed for a landscape phone as small as an iPhone SE-class height; there is no
 * portrait variant.
 */
@Composable
fun LandscapeFrame(stage: @Composable () -> Unit, dock: @Composable () -> Unit) {
    Row(
        modifier = Modifier
            .fillMaxSize()
            .background(IslandColors.SeaDeep)
            .safeDrawingPadding(),
    ) {
        Box(Modifier.weight(STAGE_WEIGHT).fillMaxHeight(), contentAlignment = Alignment.Center) { stage() }
        Box(
            Modifier
                .weight(DOCK_WEIGHT)
                .fillMaxHeight()
                .background(IslandColors.Sand)
                .padding(16.dp),
            contentAlignment = Alignment.Center,
        ) { dock() }
    }
}

private const val STAGE_WEIGHT = 0.68f
private const val DOCK_WEIGHT = 0.32f

@Composable
private fun TitleStage() {
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        Text(
            stringResource(R.string.app_name),
            style = MaterialTheme.typography.displayMedium,
            color = MaterialTheme.colorScheme.onBackground,
        )
        Text(
            stringResource(R.string.tagline),
            style = MaterialTheme.typography.titleMedium,
            color = MaterialTheme.colorScheme.onBackground,
        )
    }
}

@Composable
private fun TitleDock() {
    Column(verticalArrangement = Arrangement.spacedBy(12.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        // Disabled until login exists; 48dp minimum touch target.
        Button(onClick = {}, enabled = false, modifier = Modifier.heightIn(min = 48.dp)) {
            Text(stringResource(R.string.play))
        }
        Text(stringResource(R.string.scaffold_note), style = MaterialTheme.typography.bodySmall)
    }
}

@Preview(widthDp = 667, heightDp = 375)
@Composable
private fun AppRootPreview() {
    CatIslandTheme { AppRoot() }
}
