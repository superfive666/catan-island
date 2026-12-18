package io.github.superfive666.catanisland.ui.art

import android.graphics.BlurMaskFilter
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.ImageShader
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.ShaderBrush
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.TileMode
import androidx.compose.ui.graphics.addOutline
import androidx.compose.ui.graphics.asAndroidPath
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.superfive666.catanisland.audio.NoSounds
import io.github.superfive666.catanisland.audio.Sound
import io.github.superfive666.catanisland.audio.play
import io.github.superfive666.catanisland.ui.theme.CinzelFamily

/**
 * The physical materials the UI is made of (research/05 §3.8). Each tiles its photographed texture; [tint]
 * multiplies it into the warm, bright range the table needs (the walnut veneer photo is a cool grey-brown), and
 * [fallback] is drawn until the texture has decoded.
 */
enum class Material(val asset: ArtAsset, val tint: ColorFilter?, val fallback: Color) {
    WALNUT(ArtAsset.UI_WALNUT, ColorFilter.lighting(Color(0xFFB27450), Color(0xFF0E0503)), Color(0xFF6E4028)),
    LEATHER(ArtAsset.UI_LEATHER, ColorFilter.lighting(Color(0xFFE8C2A0), Color(0xFF0A0400)), Color(0xFF5E3518)),
    PARCHMENT(ArtAsset.UI_PARCHMENT, ColorFilter.lighting(Color(0xFFFFF4E0), Color(0xFF1A1206)), Color(0xFFE6CD9C)),
    BRASS(ArtAsset.UI_BRASS, ColorFilter.lighting(Color(0xFFFFD48A), Color(0xFF100800)), Color(0xFFD1A447)),
}

/** UI textures are 512 px tiles drawn at their native pixel size. */
private const val TILE_PX = 512

/** [material]'s texture, decoded once and shared. */
@Composable
fun rememberMaterial(material: Material): ImageBitmap? = rememberArt(material.asset, TILE_PX).value

/** Ink and light colours that read on each material. */
object MaterialInk {
    /** Dark brown ink on parchment and brass. */
    val Ink = Color(0xFF3B2614)

    /** Warm cream on walnut and leather. */
    val Cream = Color(0xFFFFF1D6)

    /** Brass edge colours, light to dark. */
    val BrassLight = Color(0xFFFFE29A)
    val BrassMid = Color(0xFFC9963A)
    val BrassDark = Color(0xFF6E4A16)
}

/** Fills [outline] with [material]'s tiled [texture] (or its flat fallback), tinted. */
fun DrawScope.drawMaterial(material: Material, texture: ImageBitmap?, outline: Outline) {
    val path = Path().apply { addOutline(outline) }
    if (material == Material.BRASS) {
        drawBrass(path, texture)
    } else if (texture == null) {
        drawPath(path, material.fallback)
    } else {
        drawPath(
            path,
            ShaderBrush(ImageShader(texture, TileMode.Repeated, TileMode.Repeated)),
            colorFilter = material.tint,
        )
    }
}

/**
 * Polished brass: a metal gradient with a bright band near the top (the key light's reflection), with the
 * photographed texture multiplied in faintly for grain, so its stains never read as dirt.
 */
private fun DrawScope.drawBrass(path: Path, texture: ImageBitmap?) {
    val bounds = path.getBounds()
    drawPath(
        path,
        Brush.verticalGradient(
            0f to Color(0xFFFFE9AE),
            0.2f to Color(0xFFF0C565),
            0.55f to Color(0xFFC58E36),
            0.8f to Color(0xFFE0B055),
            1f to Color(0xFFA2702A),
            startY = bounds.top,
            endY = bounds.bottom,
        ),
    )
    if (texture != null) {
        drawPath(
            path,
            ShaderBrush(ImageShader(texture, TileMode.Repeated, TileMode.Repeated)),
            alpha = BRASS_GRAIN,
            blendMode = BlendMode.Multiply,
        )
    }
}

/**
 * A soft shadow of [path] cast toward the bottom right (the scene's one key light is top-left), or with a light
 * [color], a glow. The blur needs a hardware canvas from API 28; older phones get the same shape with a hard edge.
 */
fun DrawScope.castShadow(path: Path, offset: Offset, blurPx: Float, alpha: Float, color: Color = Color.Black) {
    if (blurPx <= 0f) return
    val paint = android.graphics.Paint(android.graphics.Paint.ANTI_ALIAS_FLAG).apply {
        this.color = color.copy(alpha = alpha).toArgb()
        maskFilter = BlurMaskFilter(blurPx, BlurMaskFilter.Blur.NORMAL)
    }
    translate(offset.x, offset.y) {
        drawIntoCanvas { it.nativeCanvas.drawPath(path.asAndroidPath(), paint) }
    }
}

/** A bevel on [path]: lit along its top-left edges, shaded along the bottom-right ones. */
fun DrawScope.drawBevel(path: Path, widthPx: Float, light: Float = 0.35f, dark: Float = 0.4f) {
    val brush = Brush.linearGradient(
        0f to Color.White.copy(alpha = light),
        0.5f to Color.Transparent,
        1f to Color.Black.copy(alpha = dark),
        start = Offset.Zero,
        end = Offset(size.width, size.height),
    )
    drawPath(path, brush, style = Stroke(widthPx))
}

/** A brass rim along [path]: a polished gradient that catches the top-left light. */
fun DrawScope.drawBrassRim(path: Path, widthPx: Float) {
    val brush = Brush.linearGradient(
        0f to MaterialInk.BrassLight,
        0.45f to MaterialInk.BrassMid,
        0.7f to MaterialInk.BrassDark,
        1f to MaterialInk.BrassMid,
        start = Offset.Zero,
        end = Offset(size.width, size.height),
    )
    drawPath(path, brush, style = Stroke(widthPx))
}

/**
 * A polished brass frame [widthPx] wide along [path], like the inlay around a plaque: a metal band whose light runs
 * from the top left, a dark seat where it meets the surface inside, and a bright arris on its outer edge.
 */
fun DrawScope.drawBrassFrame(path: Path, widthPx: Float) {
    val metal = Brush.linearGradient(
        0f to Color(0xFFF6D98A),
        0.18f to Color(0xFFE0AE48),
        0.42f to Color(0xFFB8842E),
        0.6f to Color(0xFFF2CF78),
        0.82f to Color(0xFFA0702A),
        1f to Color(0xFFD9A84A),
        start = Offset.Zero,
        end = Offset(size.width, size.height),
    )
    drawPath(path, metal, style = Stroke(widthPx * 2))
    drawPath(path, MaterialInk.BrassDark.copy(alpha = 0.85f), style = Stroke(widthPx * 0.35f))
    drawBevel(path, widthPx * 2, light = 0.2f, dark = 0.3f)
}

/**
 * A panel made of [material]: texture, a bevel, an optional brass rim and a soft shadow on the table. Content
 * colour follows the material (cream on walnut and leather, ink on parchment and brass).
 */
@Composable
fun MaterialPanel(
    material: Material,
    modifier: Modifier = Modifier,
    shape: Shape = RoundedCornerShape(10.dp),
    rim: Boolean = false,
    shadow: Dp = 6.dp,
    contentAlignment: Alignment = Alignment.TopStart,
    content: @Composable BoxScope.() -> Unit,
) {
    val texture = rememberMaterial(material)
    Box(
        modifier.drawWithCache {
            val outline = shape.createOutline(size, layoutDirection, this)
            val path = Path().apply { addOutline(outline) }
            val shadowPx = shadow.toPx()
            val rimPx = if (rim) 2.dp.toPx() else 0f
            val bevelPx = 1.5.dp.toPx()
            onDrawBehind {
                castShadow(path, Offset(shadowPx * 0.6f, shadowPx * 0.8f), shadowPx * 1.4f, SHADOW_ALPHA)
                drawMaterial(material, texture, outline)
                drawBevel(path, bevelPx * 2)
                if (rim) drawBrassRim(path, rimPx * 2)
            }
        },
        contentAlignment = contentAlignment,
    ) {
        CompositionLocalProvider(LocalContentColor provides inkOn(material), content = { content() })
    }
}

private const val SHADOW_ALPHA = 0.42f
private const val BRASS_GRAIN = 0.16f

/** The readable content colour on [material]. */
fun inkOn(material: Material): Color = when (material) {
    Material.WALNUT, Material.LEATHER -> MaterialInk.Cream
    Material.PARCHMENT, Material.BRASS -> MaterialInk.Ink
}

/**
 * A soft smoked shade behind a caption standing on the sky: a dark warm blur with no hard edge, deep enough that
 * cream or brass text reads on the brightest part of the sky.
 */
fun Modifier.captionShade(alpha: Float = CAPTION_SHADE): Modifier = drawWithCache {
    val r = size.height * 0.5f
    val path = Path().apply {
        addRoundRect(
            RoundRect(Rect(Offset.Zero, size), CornerRadius(r)),
        )
    }
    val blur = minOf(size.height * 0.35f, 14.dp.toPx())
    onDrawBehind { castShadow(path, Offset.Zero, blur, alpha, Color(0xFF1E1208)) }
}.padding(horizontal = 14.dp, vertical = 2.dp)

private const val CAPTION_SHADE = 0.55f

/** Text stamped into a surface: a light edge below the glyphs reads as an engraving under a top light. */
fun engraved(color: Color, light: Color = Color.White.copy(alpha = 0.45f)): TextStyle =
    TextStyle(color = color, shadow = Shadow(light, Offset(0f, 2f), 1f))

/** Text raised off a dark surface: a soft dark drop shadow toward the bottom right. */
fun raised(color: Color): TextStyle =
    TextStyle(color = color, shadow = Shadow(Color.Black.copy(alpha = 0.6f), Offset(2f, 3f), 4f))

/**
 * Where the app's sound effects go. Defaults to [NoSounds], so previews and UI tests that compose a screen directly
 * stay silent; MainActivity provides the app's [io.github.superfive666.catanisland.audio.SoundBoard].
 */
val LocalSounds = staticCompositionLocalOf { NoSounds }

/**
 * A pressable material button, 48 dp minimum. [primary] is polished brass with engraved ink; otherwise leather with
 * a thin brass rim and cream text. Pressing sinks it (inner shade, no drop shadow); disabled dims it. Material's
 * button keeps only its behaviour here: click, role and enabled semantics. A press ticks ([Sound.TAP]) after its
 * action, so the switch that turns sound on answers with the first tick.
 */
@Composable
fun MaterialButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    primary: Boolean = true,
    tag: String? = null,
    fontSize: TextUnit = 14.sp,
    maxLines: Int = 1,
) {
    val material = if (primary) Material.BRASS else Material.LEATHER
    val texture = rememberMaterial(material)
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val shape = RoundedCornerShape(8.dp)
    val ink = if (primary) MaterialInk.Ink else MaterialInk.Cream
    val sounds = LocalSounds.current
    Box(
        modifier
            .heightIn(min = 48.dp)
            .alpha(if (enabled) 1f else DISABLED_ALPHA)
            .drawWithCache {
                val outline = shape.createOutline(size, layoutDirection, this)
                val path = Path().apply { addOutline(outline) }
                val gloss = Brush.verticalGradient(
                    0f to Color.White.copy(alpha = if (primary) 0.38f else 0.16f),
                    0.45f to Color.Transparent,
                    1f to Color.Black.copy(alpha = 0.28f),
                )
                val sunk = Brush.verticalGradient(
                    0f to Color.Black.copy(alpha = 0.38f),
                    0.35f to Color.Black.copy(alpha = 0.12f),
                    1f to Color.Transparent,
                )
                val px = 1.dp.toPx()
                onDrawBehind {
                    if (!pressed && enabled) castShadow(path, Offset(2 * px, 3 * px), 4 * px, SHADOW_ALPHA)
                    drawMaterial(material, texture, outline)
                    drawPath(path, if (pressed) sunk else gloss)
                    if (!pressed) drawBevel(path, 3 * px, light = 0.55f, dark = 0.35f)
                    if (primary) {
                        drawPath(path, MaterialInk.BrassDark, style = Stroke(2 * px))
                    } else {
                        drawBrassRim(path, 3 * px)
                    }
                }
            }
            .clickable(
                interactionSource = interaction,
                indication = null,
                enabled = enabled,
                role = Role.Button,
                onClick = {
                    onClick()
                    sounds.play(Sound.TAP)
                },
            )
            .let { if (tag != null) it.testTag(tag) else it }
            .padding(horizontal = 10.dp, vertical = 6.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text,
            style = LocalTextStyle.current.merge(
                if (primary) engraved(ink) else raised(ink),
            ),
            fontFamily = CinzelFamily,
            fontWeight = FontWeight.Bold,
            fontSize = fontSize,
            textAlign = TextAlign.Center,
            maxLines = maxLines,
            modifier = Modifier.padding(top = if (pressed) 2.dp else 0.dp),
        )
    }
}

private const val DISABLED_ALPHA = 0.48f

/** A round brass knob (− / + steppers): the same press and disabled behaviour as [MaterialButton]. */
@Composable
fun KnobButton(symbol: String, onClick: () -> Unit, enabled: Boolean, modifier: Modifier = Modifier) {
    val texture = rememberMaterial(Material.BRASS)
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    Box(
        modifier
            .alpha(if (enabled) 1f else DISABLED_ALPHA)
            .clickable(
                interactionSource = interaction,
                indication = null,
                enabled = enabled,
                role = Role.Button,
                onClick = onClick,
            )
            .drawWithCache {
                val r = size.minDimension / 2 * 0.86f
                val outline = Outline.Generic(
                    Path().apply {
                        addOval(Rect(Offset(size.width / 2, size.height / 2), r))
                    },
                )
                val path = Path().apply { addOutline(outline) }
                val px = 1.dp.toPx()
                val dome = Brush.radialGradient(
                    listOf(Color.White.copy(alpha = 0.5f), Color.Transparent, Color.Black.copy(alpha = 0.35f)),
                    center = Offset(size.width / 2 - r * 0.4f, size.height / 2 - r * 0.45f),
                    radius = r * 2f,
                )
                onDrawBehind {
                    if (!pressed && enabled) castShadow(path, Offset(px * 1.5f, px * 2.5f), px * 3f, SHADOW_ALPHA)
                    drawMaterial(Material.BRASS, texture, outline)
                    drawPath(path, if (pressed) SolidColor(Color.Black.copy(alpha = 0.25f)) else dome)
                    drawPath(path, MaterialInk.BrassDark, style = Stroke(px * 1.5f))
                }
            },
        contentAlignment = Alignment.Center,
    ) {
        Text(symbol, style = engraved(MaterialInk.Ink), fontWeight = FontWeight.Bold, fontSize = 18.sp)
    }
}

/** The CatIsland name as a cast-brass title standing in the scene. */
@Composable
fun BrandTitle(text: String, modifier: Modifier = Modifier, fontSize: TextUnit = 44.sp) {
    Text(
        text,
        style = TextStyle(
            color = Color(0xFFFFE2A0),
            shadow = Shadow(Color(0xFF3B2410).copy(alpha = 0.85f), Offset(3f, 5f), 8f),
        ),
        fontFamily = CinzelFamily,
        fontWeight = FontWeight.Bold,
        fontSize = fontSize,
        modifier = modifier,
    )
}
