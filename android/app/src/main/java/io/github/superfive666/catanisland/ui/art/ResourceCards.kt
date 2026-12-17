package io.github.superfive666.catanisland.ui.art

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import androidx.compose.ui.graphics.ImageShader
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.ShaderBrush
import androidx.compose.ui.graphics.TileMode
import androidx.compose.ui.graphics.addOutline
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.ui.game.board.IslandPalette

/** The photograph on [r]'s card (null for an unknown resource). */
fun cardAsset(r: Resource): ArtAsset? = when (r) {
    Resource.BRICK -> ArtAsset.CARD_BRICK
    Resource.LUMBER -> ArtAsset.CARD_LUMBER
    Resource.WOOL -> ArtAsset.CARD_WOOL
    Resource.GRAIN -> ArtAsset.CARD_GRAIN
    Resource.ORE -> ArtAsset.CARD_ORE
    Resource.UNKNOWN -> null
}

/** Card proportions: 5:7, the photo on the top 70 %, a parchment strip below (research/05 §3.7). */
const val CARD_ASPECT = 5f / 7f
private const val PHOTO_SHARE = 0.7f
private const val CORNER_SHARE = 0.06f

/** Greyscale for a card the player holds none of: still recognisable, clearly "empty". */
private val Empty = ColorFilter.colorMatrix(ColorMatrix().apply { setToSaturation(0.15f) })

/**
 * A resource card: [resource]'s photograph full-bleed over the top 70 %, a parchment strip below, a 2 dp brass edge
 * and rounded corners. [photo] content (a count) sits over the picture, [strip] content (the name) on the
 * parchment. [empty] desaturates and darkens the photo. Falls back to the resource colour until the photo decodes.
 */
@Composable
fun ResourceCard(
    resource: Resource,
    width: Dp,
    modifier: Modifier = Modifier,
    empty: Boolean = false,
    highlight: Boolean = false,
    content: @Composable BoxScope.() -> Unit = {},
) {
    val px = with(LocalDensity.current) { width.roundToPx() }
    val asset = cardAsset(resource)
    val photo by rememberArt(asset ?: ArtAsset.CARD_BRICK, px)
    val parchment = rememberMaterial(Material.PARCHMENT)
    val fallback = IslandPalette.resource(resource)
    Box(
        modifier
            .width(width)
            .aspectRatio(CARD_ASPECT)
            .drawWithCache {
                val shape = RoundedCornerShape(size.width * CORNER_SHARE)
                val path = Path().apply { addOutline(shape.createOutline(size, layoutDirection, this@drawWithCache)) }
                val photoRect = Rect(0f, 0f, size.width, size.height * PHOTO_SHARE)
                val edge = 1.dp.toPx()
                val shade = Brush.verticalGradient(
                    0f to Color.White.copy(alpha = 0.12f),
                    0.55f to Color.Transparent,
                    1f to Color.Black.copy(alpha = 0.45f),
                    endY = photoRect.bottom,
                )
                onDrawBehind {
                    castShadow(path, Offset(edge * 1.2f, edge * 1.8f), edge * 2.5f, 0.45f)
                    clipPath(path) {
                        val strip = Size(size.width, size.height - photoRect.bottom)
                        if (parchment != null) {
                            drawRect(
                                ShaderBrush(ImageShader(parchment, TileMode.Repeated, TileMode.Repeated)),
                                topLeft = Offset(0f, photoRect.bottom),
                                size = strip,
                                colorFilter = Material.PARCHMENT.tint,
                            )
                        } else {
                            drawRect(Material.PARCHMENT.fallback, Offset(0f, photoRect.bottom), strip)
                        }
                        val img = photo.takeIf { asset != null }
                        if (img != null) {
                            drawCover(
                                img,
                                photoRect,
                                colorFilter = if (empty) Empty else null,
                                alpha = if (empty) 0.75f else 1f,
                            )
                        } else {
                            drawRect(fallback, size = photoRect.size)
                        }
                        drawRect(shade, size = photoRect.size)
                        drawLine(
                            MaterialInk.BrassDark,
                            Offset(0f, photoRect.bottom),
                            Offset(size.width, photoRect.bottom),
                            edge,
                        )
                    }
                    if (highlight) {
                        drawPath(path, IslandPalette.Highlight, style = Stroke(edge * 5))
                    }
                    drawBrassRim(path, edge * 2.5f)
                }
            },
        content = content,
    )
}
