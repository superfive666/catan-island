package io.github.superfive666.catanisland.ui.art

import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.State
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.ImageShader
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.ShaderBrush
import androidx.compose.ui.graphics.TileMode
import androidx.compose.ui.graphics.addOutline
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import kotlin.math.cos
import kotlin.math.max
import kotlin.math.pow
import kotlin.math.roundToInt
import kotlin.math.sin

/** Which sky a scene shows: daylight for home and the lobby, dusk for the results. */
enum class Scene(val sky: ArtAsset, val haze: Color, val glow: Color) {
    DAY(ArtAsset.SKY_DAY, Color(0xFFF4F1E6), Color(0xFFFFF4D6)),
    DUSK(ArtAsset.SKY_DUSK, Color(0xFFF7D2B8), Color(0xFFFFC58A)),
}

/** The screen's width in pixels, the most any full-bleed backdrop is decoded at (scaled down on the low tier). */
@Composable
fun backdropPx(): Int {
    val widthPx = with(LocalDensity.current) { LocalConfiguration.current.screenWidthDp.dp.roundToPx() }
    return (widthPx * LocalArtQuality.current.backdropScale).roundToInt()
}

/**
 * A sea horizon under [scene]'s sky: the photographed sky down to the horizon, then open water foreshortened toward
 * it, a haze band where they meet and the sun's warm glow. Everything off the table stands in this scene instead
 * of a flat colour panel.
 */
@Composable
fun SceneBackdrop(scene: Scene, modifier: Modifier = Modifier, content: @Composable BoxScope.() -> Unit = {}) {
    val px = backdropPx()
    val sky by rememberArt(scene.sky, px)
    val sea by rememberArt(ArtAsset.SEA_OPEN, px)
    Box(
        modifier.drawWithCache {
            val horizon = size.height * HORIZON
            onDrawBehind {
                drawRect(Brush.verticalGradient(listOf(Color(0xFF7FA6D0), scene.haze), endY = horizon))
                sky?.let { drawCover(it, Rect(0f, 0f, size.width, horizon), focusY = 0.7f) }
                drawRect(
                    DeepSea,
                    topLeft = Offset(0f, horizon),
                    size = Size(size.width, size.height - horizon),
                )
                sea?.let { drawReceding(it, horizon) }
                sunPath(scene, horizon)
                val haze = Brush.verticalGradient(
                    0f to scene.haze.copy(alpha = 0.85f),
                    1f to Color.Transparent,
                    startY = horizon - 2f,
                    endY = horizon + size.height * HAZE_DEPTH,
                )
                drawRect(haze, topLeft = Offset(0f, horizon - 2f))
                drawRect(
                    Brush.radialGradient(
                        listOf(scene.glow.copy(alpha = 0.45f), Color.Transparent),
                        center = Offset(size.width * 0.62f, horizon),
                        radius = size.width * 0.45f,
                    ),
                )
            }
        },
        content = content,
    )
}

private const val HORIZON = 0.58f

/** Deep water under the photo, and what shows until it decodes: a muted blue-green, not a pool's cyan. */
val DeepSea = Color(0xFF2C5E62)

/**
 * The sea photo is a saturated tropical cyan; real open water seen from above is greyer and greener. Half the
 * saturation, then a little less red and blue: a natural teal that lets the island be the brightest thing on the
 * table.
 */
val NaturalSea: ColorFilter = ColorFilter.colorMatrix(
    ColorMatrix().apply {
        setToSaturation(0.48f)
        timesAssign(
            ColorMatrix(
                floatArrayOf(
                    0.74f, 0f, 0f, 0f, 0f,
                    0f, 0.88f, 0f, 0f, 0f,
                    0f, 0f, 0.8f, 0f, 0f,
                    0f, 0f, 0f, 1f, 0f,
                ),
            ),
        )
    },
)
private const val SEA_BANDS = 28
private const val RECEDE = 0.42f
private const val HAZE_DEPTH = 0.12f

/**
 * The top-down sea photo laid flat and seen at a low angle: drawn in horizontal bands whose source rows and width
 * shrink toward the bottom of the screen, so the swell is dense at the horizon and broad up close.
 */
private fun DrawScope.drawReceding(sea: ImageBitmap, horizon: Float) {
    val depth = size.height - horizon
    for (i in 0 until SEA_BANDS) {
        val t0 = i / SEA_BANDS.toFloat()
        val t1 = (i + 1) / SEA_BANDS.toFloat()
        val src0 = sea.height * t0.pow(RECEDE)
        val src1 = sea.height * t1.pow(RECEDE)
        val srcW = sea.width * (1f - 0.62f * (t0 + t1) / 2f)
        val y0 = horizon + depth * t0
        val y1 = horizon + depth * t1
        drawImage(
            sea,
            srcOffset = IntOffset(((sea.width - srcW) / 2f).roundToInt(), src0.roundToInt()),
            srcSize = IntSize(srcW.roundToInt(), (src1 - src0).roundToInt().coerceAtLeast(1)),
            dstOffset = IntOffset(0, y0.roundToInt()),
            dstSize = IntSize(size.width.roundToInt(), (y1 - y0).roundToInt() + 1),
            colorFilter = NaturalSea,
        )
    }
    drawRect(
        Brush.verticalGradient(
            0f to Color.Transparent,
            1f to Color(0xFF05505E).copy(alpha = 0.35f),
            startY = horizon,
            endY = size.height,
        ),
        topLeft = Offset(0f, horizon),
    )
}

/** The sun's glitter path on the water: a soft bright column under the sun, widening toward the viewer. */
private fun DrawScope.sunPath(scene: Scene, horizon: Float) {
    val x = size.width * 0.62f
    val path = Path().apply {
        moveTo(x - size.width * 0.015f, horizon)
        lineTo(x + size.width * 0.015f, horizon)
        lineTo(x + size.width * 0.1f, size.height)
        lineTo(x - size.width * 0.08f, size.height)
        close()
    }
    castShadow(path, Offset.Zero, size.width * 0.045f, 0.3f, scene.glow)
}

/**
 * The game table: a pale, weathered oak top (the walnut photo bleached toward grey-beige, so it never matches the
 * walnut and leather pieces standing on it) under a warm lamp hung over the island: the light pools in the middle
 * and falls off toward the edges, making the board the brightest, most saturated thing on screen.
 */
@Composable
fun TableBackdrop(modifier: Modifier = Modifier, content: @Composable BoxScope.() -> Unit = {}) {
    val walnut = rememberMaterial(Material.WALNUT)
    Box(
        modifier.drawWithCache {
            val lamp = Brush.radialGradient(
                listOf(Color(0xFFFFEFCC).copy(alpha = 0.3f), Color(0xFFFFE2B0).copy(alpha = 0.1f), Color.Transparent),
                center = Offset(size.width * 0.5f, size.height * 0.42f),
                radius = max(size.width, size.height) * 0.62f,
            )
            val falloff = Brush.radialGradient(
                0.5f to Color.Transparent,
                1f to Color(0xFF1A1008).copy(alpha = 0.38f),
                center = Offset(size.width * 0.5f, size.height * 0.45f),
                radius = max(size.width, size.height) * 0.68f,
            )
            onDrawBehind {
                if (walnut == null) {
                    drawRect(TableOak)
                } else {
                    drawRect(
                        ShaderBrush(ImageShader(walnut, TileMode.Repeated, TileMode.Repeated)),
                        colorFilter = TableTint,
                    )
                }
                drawRect(lamp)
                drawRect(falloff)
            }
        },
        content = content,
    )
}

/** The table top's tone: the walnut photo bleached to a light grey-beige oak. */
private val TableTint = ColorFilter.lighting(Color(0xFFB4A390), Color(0xFF1C150E))

private val TableOak = Color(0xFF8E7C68)

/**
 * The recessed sea the island sits in: open water filling the whole board area, its swell magnified and its ripples
 * lifted so the surface reads as water, not cloth; clear turquoise over the shelf in the middle shading to deep teal
 * toward the edges; wave crests and the sun's glitter catching the key light; a raised walnut lip around it with its
 * shadow falling inward along the top-left edges. On the high tier the swell and the glitter drift.
 */
@Composable
fun SeaTray(modifier: Modifier = Modifier, content: @Composable BoxScope.() -> Unit) {
    val quality = LocalArtQuality.current
    val sea by rememberArt(ArtAsset.SEA_OPEN, backdropPx())
    val phase = if (quality.dynamic) seaPhase() else remember { mutableFloatStateOf(0f) }
    val sparkles = remember { Sparkle.scatter() }
    val shape = RoundedCornerShape(16.dp)
    Box(modifier) {
        Canvas(Modifier.fillMaxSize().clip(shape)) {
            drawRect(DeepSea)
            val t = phase.value
            sea?.let { img ->
                val full = Rect(Offset.Zero, size)
                drawCover(img, full, focusY = 0.5f, colorFilter = NaturalSea, crop = SWELL_CROP)
                // The ripples again in grey at high contrast, overlaid: crests lighter, troughs darker.
                drawCover(
                    img,
                    full,
                    alpha = 0.55f,
                    colorFilter = Ripples,
                    blendMode = BlendMode.Overlay,
                    crop = SWELL_CROP,
                )
                if (quality.dynamic) {
                    // A second, slightly larger copy sliding against the first: the swell moving under the light.
                    val drift = Offset(sin(t * TWO_PI) * 10f, sin(t * TWO_PI * 2) * 6f)
                    val grow = size.width * 0.03f
                    drawCover(
                        img,
                        Rect(-grow, -grow, size.width + grow, size.height + grow).translate(drift),
                        focusY = 0.5f,
                        alpha = 0.22f,
                        colorFilter = NaturalSea,
                        blendMode = BlendMode.Screen,
                        crop = SWELL_CROP,
                    )
                }
            }
            shelf()
            sunGlints(t)
            crests(sparkles, t)
            innerShade()
        }
        content()
        Canvas(Modifier.fillMaxSize()) { trayLip(shape) }
    }
}

/** The part of the sea photo the tray shows: about two thirds of it, so its swell is large enough to read. */
private val SWELL_CROP = Rect(0.12f, 0.08f, 0.68f, 0.92f)

/** The sea photo as grey ripples at high contrast around mid grey, for an overlay. */
private val Ripples: ColorFilter = ColorFilter.colorMatrix(
    ColorMatrix(
        floatArrayOf(
            0.9f, 1.8f, 0.6f, 0f, -265f,
            0.9f, 1.8f, 0.6f, 0f, -265f,
            0.9f, 1.8f, 0.6f, 0f, -265f,
            0f, 0f, 0f, 1f, 0f,
        ),
    ),
)

/** Clear turquoise water over the shallow shelf the island stands on, giving way to the deep toward the edges. */
private fun DrawScope.shelf() {
    drawRect(
        Brush.radialGradient(
            0f to Color(0xFF5CC2B2).copy(alpha = 0.42f),
            0.4f to Color(0xFF3FA79C).copy(alpha = 0.2f),
            0.75f to Color.Transparent,
            center = Offset(size.width / 2, size.height / 2),
            radius = max(size.width, size.height) * 0.6f,
        ),
    )
}

/** A light on the water: a wave crest (a short arc) or a glint of the sun, in tray fractions. */
private class Sparkle(val x: Float, val y: Float, val length: Float, val bright: Float, val glint: Boolean) {
    companion object {
        private const val CRESTS = 160
        private const val GLINTS = 70

        /** A fixed scatter: crests all over the water, glints gathered under the sun at the top left. */
        fun scatter(): List<Sparkle> {
            var seed = 2_917
            fun next(): Float {
                seed = (seed * 1_103_515_245 + 12_345) and 0x7fffffff
                return (seed % 10_000) / 10_000f
            }
            val crests = List(CRESTS) {
                Sparkle(next(), next(), 0.006f + next() * 0.012f, 0.35f + next() * 0.65f, glint = false)
            }
            val glints = List(GLINTS) {
                val r = next() * next()
                val a = next() * TWO_PI
                Sparkle(
                    0.28f + r * 0.4f * cos(a),
                    0.2f + r * 0.3f * sin(a),
                    0.004f + next() * 0.01f,
                    next(),
                    glint = true,
                )
            }
            return crests + glints
        }
    }
}

/** Wave crests catching the light as short pale arcs, and the sun's glitter as bright flecks that twinkle on [t]. */
private fun DrawScope.crests(sparkles: List<Sparkle>, t: Float) {
    val w = size.width
    val h = size.height
    sparkles.forEachIndexed { i, s ->
        val flicker = 0.55f + 0.45f * sin((t * 6f + i * 0.37f) * TWO_PI)
        val c = Offset(s.x * w + sin((t + i * 0.13f) * TWO_PI) * 4f, s.y * h)
        val len = s.length * w
        if (s.glint) {
            drawOval(
                Color(0xFFFFF8E0).copy(alpha = (0.85f * s.bright * flicker).coerceIn(0f, 1f)),
                topLeft = c - Offset(len, len * 0.3f),
                size = Size(len * 2, len * 0.6f),
            )
        } else {
            val arc = Path().apply {
                moveTo(c.x - len, c.y + len * 0.12f)
                quadraticTo(c.x, c.y - len * 0.14f, c.x + len, c.y + len * 0.12f)
            }
            // The trough's shade just below the crest, then the crest's lit edge: small, like the photo's own ripples.
            translate(0f, 1.dp.toPx()) {
                drawPath(arc, Color(0xFF0B3B3A).copy(alpha = 0.14f * s.bright), style = Stroke(1.dp.toPx()))
            }
            drawPath(arc, Color(0xFFE6FFF6).copy(alpha = 0.16f * s.bright), style = Stroke(1.dp.toPx()))
        }
    }
}

private const val TWO_PI = (2 * Math.PI).toFloat()
private const val SEA_CYCLE_MS = 14_000

@Composable
private fun seaPhase(): State<Float> = rememberInfiniteTransition(label = "sea").animateFloat(
    initialValue = 0f,
    targetValue = 1f,
    animationSpec = infiniteRepeatable(tween(SEA_CYCLE_MS, easing = LinearEasing), RepeatMode.Restart),
    label = "sea-phase",
)

/** The sun's reflection, a soft warm sheen from the top left, drifting with [t] on the high tier. */
private fun DrawScope.sunGlints(t: Float) {
    val cx = size.width * (0.3f + 0.05f * sin(t * TWO_PI))
    drawRect(
        Brush.radialGradient(
            listOf(Color(0xFFFFF6D8).copy(alpha = 0.30f), Color.Transparent),
            center = Offset(cx, size.height * 0.18f),
            radius = max(size.width, size.height) * 0.7f,
        ),
    )
}

/**
 * The lip's shadow inside the tray (top and left), deeper water toward the bottom right, and the far water darker
 * all round, so the light pools on the island in the middle.
 */
private fun DrawScope.innerShade() {
    drawRect(
        Brush.radialGradient(
            0.45f to Color.Transparent,
            1f to Color(0xFF0A2328).copy(alpha = 0.5f),
            center = Offset(size.width / 2, size.height / 2),
            radius = max(size.width, size.height) * 0.62f,
        ),
    )
    val edge = 18.dp.toPx()
    drawRect(Brush.verticalGradient(listOf(Color.Black.copy(alpha = 0.38f), Color.Transparent), endY = edge))
    drawRect(Brush.horizontalGradient(listOf(Color.Black.copy(alpha = 0.30f), Color.Transparent), endX = edge))
    drawRect(
        Brush.linearGradient(
            0.55f to Color.Transparent,
            1f to Color(0xFF02303E).copy(alpha = 0.35f),
            start = Offset.Zero,
            end = Offset(size.width, size.height),
        ),
    )
}

/** The tray's raised walnut lip: dark where it drops into the water, a thin lit edge on top. */
private fun DrawScope.trayLip(shape: RoundedCornerShape) {
    val outline = shape.createOutline(size, layoutDirection, this)
    val path = Path().apply { addOutline(outline) }
    drawPath(path, Color(0xFF2A160A).copy(alpha = 0.7f), style = Stroke(3.dp.toPx()))
    drawBevel(path, 2.dp.toPx(), light = 0.15f, dark = 0.45f)
}

/**
 * Draws [image] to fill [dst] like `ContentScale.Crop`: scaled to cover, cropped around the horizontal centre and
 * [focusY] vertically. [crop] (fractions of the image) limits the source to part of the picture first.
 */
fun DrawScope.drawCover(
    image: ImageBitmap,
    dst: Rect,
    focusY: Float = 0.5f,
    alpha: Float = 1f,
    colorFilter: ColorFilter? = null,
    blendMode: BlendMode = DrawScope.DefaultBlendMode,
    crop: Rect? = null,
) {
    if (dst.width <= 0f || dst.height <= 0f) return
    val area = crop?.let {
        Rect(it.left * image.width, it.top * image.height, it.right * image.width, it.bottom * image.height)
    } ?: Rect(0f, 0f, image.width.toFloat(), image.height.toFloat())
    val scale = max(dst.width / area.width, dst.height / area.height)
    val srcW = (dst.width / scale).coerceAtMost(area.width)
    val srcH = (dst.height / scale).coerceAtMost(area.height)
    val srcX = area.left + (area.width - srcW) / 2f
    val srcY = area.top + (area.height - srcH) * focusY.coerceIn(0f, 1f)
    drawImage(
        image,
        srcOffset = IntOffset(srcX.roundToInt(), srcY.roundToInt()),
        srcSize = IntSize(srcW.roundToInt().coerceAtLeast(1), srcH.roundToInt().coerceAtLeast(1)),
        dstOffset = IntOffset(dst.left.roundToInt(), dst.top.roundToInt()),
        dstSize = IntSize(dst.width.roundToInt(), dst.height.roundToInt()),
        alpha = alpha,
        colorFilter = colorFilter,
        blendMode = blendMode,
    )
}
