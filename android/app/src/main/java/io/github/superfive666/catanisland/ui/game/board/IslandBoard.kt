package io.github.superfive666.catanisland.ui.game.board

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.unit.toSize
import io.github.superfive666.catanisland.data.net.BoardState
import io.github.superfive666.catanisland.ui.art.MaterialButton
import io.github.superfive666.catanisland.ui.game.Pick
import io.github.superfive666.catanisland.ui.game.Target

/** Margin between the island's bounds and the canvas edge. */
val BoardPadding = 4.dp

/**
 * Finger radius for picking: a tap selects the nearest *legal* target within it. 28 dp makes a 56 dp disc, above
 * the 48 dp touch target guideline, while legal targets are sparse enough (distance rule, roads next to one
 * settlement) that nearest-wins is never a coin toss; pinch-zoom shrinks it in world units for crowded spots.
 */
val TouchRadius = 28.dp

/**
 * The island table: terrain, number tokens, ports, pieces in seat colours, the robber, and the legal targets of
 * [pick] highlighted ([selected] strongest), and while a roll's production show runs the tiles that paid out
 * ([glow], drawn on its own layer). Pinch to zoom (1-3x) and drag to pan; a tap picks the nearest legal target
 * ([onSelect]), never submits: the dock confirms. Purely a function of [board] plus the local viewport.
 */
@Composable
fun IslandBoard(
    geometry: BoardGeometry,
    board: BoardState,
    pick: Pick,
    selected: Target?,
    onSelect: (Target) -> Unit,
    description: String,
    fitLabel: String,
    modifier: Modifier = Modifier,
    glow: HexGlow? = null,
) {
    var size by remember { mutableStateOf(Size.Zero) }
    var viewport by remember { mutableStateOf(Viewport()) }
    val density = LocalDensity.current
    val paddingPx = with(density) { BoardPadding.toPx() }
    val touchPx = with(density) { TouchRadius.toPx() }
    val currentPick by rememberUpdatedState(pick)
    val currentOnSelect by rememberUpdatedState(onSelect)
    val measurer = rememberTextMeasurer()
    val art = rememberBoardArt()

    Box(modifier) {
        Canvas(
            Modifier
                .fillMaxSize()
                .onSizeChanged {
                    size = it.toSize()
                    viewport = Viewport()
                }
                .pointerInput(geometry) {
                    detectTransformGestures { centroid, pan, zoom, _ ->
                        viewport = viewport.transformed(centroid, pan, zoom, size)
                    }
                }
                .pointerInput(geometry) {
                    detectTapGestures { tap ->
                        val projection = BoardProjection(geometry.bounds, size, viewport, paddingPx)
                        pickAt(geometry, currentPick, projection, tap, touchPx)?.let(currentOnSelect)
                    }
                }
                .testTag("board")
                .semantics { contentDescription = description },
        ) {
            val projection = BoardProjection(geometry.bounds, this.size, viewport, paddingPx)
            BoardPainter(this, geometry, projection, measurer, art).paint(board, pick, selected)
        }
        if (glow != null && glow.hexes.isNotEmpty()) {
            // Its own layer: the glow's intensity changes every frame of the show, the island under it does not.
            Canvas(Modifier.fillMaxSize().testTag("board_glow")) {
                harvestGlow(geometry, BoardProjection(geometry.bounds, this.size, viewport, paddingPx), glow)
            }
        }
        if (viewport.zoom > 1f) {
            MaterialButton(
                fitLabel,
                { viewport = Viewport() },
                Modifier.align(Alignment.BottomStart).padding(8.dp),
                primary = false,
                tag = "board_fit",
                fontSize = 12.sp,
            )
        }
    }
}

/** The legal target of [pick] under a tap at [screen], if any. */
fun pickAt(geometry: BoardGeometry, pick: Pick, projection: BoardProjection, screen: Offset, touchPx: Float): Target? {
    val world = projection.toWorld(screen)
    val radius = touchPx / projection.scale
    return when (pick) {
        Pick.None -> null
        is Pick.Vertices -> BoardHit.vertex(geometry, pick.ids, world, radius)?.let(Target::Vertex)
        is Pick.Edges -> BoardHit.edge(geometry, pick.ids, world, radius)?.let(Target::Edge)
        is Pick.RobberHexes -> BoardHit.hex(geometry, pick.victims.keys, world, radius)?.let(Target::Hex)
    }
}
