package io.github.superfive666.catanisland.ui.art

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.ui.game.board.IslandPalette
import io.github.superfive666.catanisland.ui.theme.CinzelFamily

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
const val PHOTO_SHARE = 0.7f
private const val CORNER_SHARE = 0.06f

/** Greyscale for a card the player holds none of: still recognisable, clearly "empty". */
private val Empty = ColorFilter.colorMatrix(ColorMatrix().apply { setToSaturation(0.15f) })

/**
 * The part of [r]'s photo a card shows, as fractions of the image. The ore photo is a whole hand specimen that turns
 * to grey noise at card size, so the card shows one galena block against its white quartz, close up.
 */
private fun cardCrop(r: Resource): Rect? = if (r == Resource.ORE) Rect(0.02f, 0.16f, 0.42f, 0.52f) else null

/** Ore close-up: more contrast and a little light, so the metal reads as metal on a small card. */
private val OreLift = ColorFilter.colorMatrix(
    ColorMatrix(
        floatArrayOf(
            1.3f, 0f, 0f, 0f, -12f,
            0f, 1.3f, 0f, 0f, -12f,
            0f, 0f, 1.36f, 0f, -8f,
            0f, 0f, 0f, 1f, 0f,
        ),
    ),
)

/**
 * A resource card: [resource]'s photograph full-bleed over the top [photoShare] of the card, a parchment strip
 * below, a 2 dp brass edge and rounded corners. [content] goes on the strip ([CardStrip]): the photo carries no
 * text. [empty] desaturates and darkens the photo. Falls back to the resource colour until the photo decodes.
 */
@Composable
fun ResourceCard(
    resource: Resource,
    width: Dp,
    modifier: Modifier = Modifier,
    empty: Boolean = false,
    highlight: Boolean = false,
    photoShare: Float = PHOTO_SHARE,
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
                val photoRect = Rect(0f, 0f, size.width, size.height * photoShare)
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
                                colorFilter = if (empty) Empty else OreLift.takeIf { resource == Resource.ORE },
                                alpha = if (empty) 0.75f else 1f,
                                crop = cardCrop(resource),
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

/**
 * The parchment strip of a card [photoShare] photo, [width] wide: [resource]'s stamped icon beside [text] in dark
 * ink, with an optional [second] line below. Place it in a [ResourceCard]'s content.
 */
@Composable
fun BoxScope.CardStrip(
    resource: Resource,
    text: String,
    width: Dp,
    photoShare: Float,
    fontSize: TextUnit,
    second: String? = null,
) {
    val height = width / CARD_ASPECT * (1f - photoShare)
    Column(
        Modifier.align(Alignment.BottomCenter).fillMaxWidth().height(height),
        verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.Center) {
            val icon = with(LocalDensity.current) { fontSize.toDp() } * 0.85f
            Canvas(Modifier.size(icon)) {
                drawResourceIcon(resource, center, size.minDimension, MaterialInk.Ink.copy(alpha = 0.85f))
            }
            Text(
                text,
                color = MaterialInk.Ink,
                fontFamily = CinzelFamily,
                fontWeight = FontWeight.Bold,
                fontSize = fontSize,
                lineHeight = fontSize,
                maxLines = 1,
                softWrap = false,
                modifier = Modifier.padding(start = 1.dp),
            )
        }
        if (second != null) {
            Text(
                second,
                color = MaterialInk.Ink,
                fontSize = fontSize * 0.62f,
                lineHeight = fontSize * 0.66f,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                softWrap = false,
            )
        }
    }
}
