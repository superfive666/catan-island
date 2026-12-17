package io.github.superfive666.catanisland.ui.art

import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.ImageShader
import androidx.compose.ui.graphics.Matrix
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.ShaderBrush
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.TileMode
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.withTransform
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.sin
import kotlin.math.sqrt

/** A vector in die space: x right, y down the screen, z toward the viewer. */
data class Vec3(val x: Float, val y: Float, val z: Float) {
    operator fun plus(o: Vec3) = Vec3(x + o.x, y + o.y, z + o.z)
    operator fun minus(o: Vec3) = Vec3(x - o.x, y - o.y, z - o.z)
    operator fun times(k: Float) = Vec3(x * k, y * k, z * k)
    infix fun dot(o: Vec3) = x * o.x + y * o.y + z * o.z

    /** This vector scaled to length 1. */
    fun unit(): Vec3 = sqrt(this dot this).let { Vec3(x / it, y / it, z / it) }
}

/** A 3 x 3 rotation, row-major. */
class Mat3(private val m: FloatArray) {
    operator fun times(v: Vec3) = Vec3(
        m[0] * v.x + m[1] * v.y + m[2] * v.z,
        m[3] * v.x + m[4] * v.y + m[5] * v.z,
        m[6] * v.x + m[7] * v.y + m[8] * v.z,
    )

    operator fun times(o: Mat3): Mat3 = Mat3(
        FloatArray(9) { i ->
            val r = i / 3
            val c = i % 3
            m[r * 3] * o.m[c] + m[r * 3 + 1] * o.m[3 + c] + m[r * 3 + 2] * o.m[6 + c]
        },
    )

    companion object {
        val Identity = Mat3(floatArrayOf(1f, 0f, 0f, 0f, 1f, 0f, 0f, 0f, 1f))

        fun rotX(a: Float) = Mat3(floatArrayOf(1f, 0f, 0f, 0f, cos(a), -sin(a), 0f, sin(a), cos(a)))
        fun rotY(a: Float) = Mat3(floatArrayOf(cos(a), 0f, sin(a), 0f, 1f, 0f, -sin(a), 0f, cos(a)))
        fun rotZ(a: Float) = Mat3(floatArrayOf(cos(a), -sin(a), 0f, sin(a), cos(a), 0f, 0f, 0f, 1f))

        /** Rotation by [angle] radians about the unit [axis] (Rodrigues). */
        fun axisAngle(axis: Vec3, angle: Float): Mat3 {
            val (x, y, z) = axis
            val c = cos(angle)
            val s = sin(angle)
            val t = 1 - c
            return Mat3(
                floatArrayOf(
                    t * x * x + c, t * x * y - s * z, t * x * z + s * y,
                    t * x * y + s * z, t * y * y + c, t * y * z - s * x,
                    t * x * z - s * y, t * y * z + s * x, t * z * z + c,
                ),
            )
        }
    }
}

/**
 * A standard die (opposite faces add to 7): each face's outward [normal] and the in-face axes [u], [v] its pips are
 * laid out along (u x v = normal).
 */
enum class DieFace(val value: Int, val normal: Vec3, val u: Vec3, val v: Vec3) {
    ONE(1, Vec3(0f, 0f, 1f), Vec3(1f, 0f, 0f), Vec3(0f, 1f, 0f)),
    SIX(6, Vec3(0f, 0f, -1f), Vec3(-1f, 0f, 0f), Vec3(0f, 1f, 0f)),
    TWO(2, Vec3(0f, 1f, 0f), Vec3(0f, 0f, 1f), Vec3(1f, 0f, 0f)),
    FIVE(5, Vec3(0f, -1f, 0f), Vec3(1f, 0f, 0f), Vec3(0f, 0f, 1f)),
    THREE(3, Vec3(1f, 0f, 0f), Vec3(0f, 1f, 0f), Vec3(0f, 0f, 1f)),
    FOUR(4, Vec3(-1f, 0f, 0f), Vec3(0f, 0f, 1f), Vec3(0f, 1f, 0f)),
    ;

    /** The point at ([fx], [fy]) in 0..1 face coordinates, on a unit cube centred at the origin. */
    fun point(fx: Float, fy: Float): Vec3 = normal * HALF + u * (fx - HALF) + v * (fy - HALF)

    companion object {
        private const val HALF = 0.5f

        fun of(value: Int): DieFace = entries.first { it.value == value.coerceIn(1, 6) }
    }
}

/** Pip centres per value, in 0..1 face coordinates. */
val PipLayout: List<List<Pair<Float, Float>>> = run {
    val lo = 0.27f
    val mid = 0.5f
    val hi = 0.73f
    listOf(
        listOf(mid to mid),
        listOf(lo to lo, hi to hi),
        listOf(lo to lo, mid to mid, hi to hi),
        listOf(lo to lo, hi to lo, lo to hi, hi to hi),
        listOf(lo to lo, hi to lo, mid to mid, lo to hi, hi to hi),
        listOf(lo to lo, hi to lo, lo to mid, hi to mid, lo to hi, hi to hi),
    )
}

/** Die poses: the resting orientation that shows a value on top, and the tumbling pose on the way there. */
object DiePose {
    /**
     * The camera's view of the table, the same as the island's: looking down at about 45 degrees from the front and a
     * little from the right, so the top face is foreshortened and the near and right sides show below and beside it.
     */
    val Tilt = Mat3.rotX(0.7f) * Mat3.rotY(-0.3f)

    /** The table's up direction on screen (x right, y down, z toward the viewer): mostly up, leaning a little left. */
    val TableUp: Vec3 = Tilt * Vec3(0f, 0f, 1f)

    /** Rotation that turns [value]'s face toward the viewer. */
    fun faceUp(value: Int): Mat3 = when (value.coerceIn(1, 6)) {
        1 -> Mat3.Identity
        6 -> Mat3.rotX(PI_F)
        2 -> Mat3.rotX(HALF_PI)
        5 -> Mat3.rotX(-HALF_PI)
        3 -> Mat3.rotY(-HALF_PI)
        else -> Mat3.rotY(HALF_PI)
    }

    /** At rest showing [value], turned [yaw] radians on the table. */
    fun rest(value: Int, yaw: Float): Mat3 = Tilt * Mat3.rotZ(yaw) * faceUp(value)

    /** Still [spin] radians about [axis] away from resting on [value]. */
    fun tumbling(value: Int, yaw: Float, axis: Vec3, spin: Float): Mat3 =
        Tilt * Mat3.rotZ(yaw) * Mat3.axisAngle(axis, spin) * faceUp(value)

    /** The face most turned toward the viewer under [rotation]: the value a player reads. */
    fun topFace(rotation: Mat3): Int = DieFace.entries.maxBy { (rotation * it.normal).z }.value

    private const val PI_F = Math.PI.toFloat()
    private const val HALF_PI = PI_F / 2
}

/**
 * Where a die is in its roll at progress [p] (0..1): [height] above the table in die sizes, [travel] still to go
 * toward its slot in die sizes, and the [spin] left. It falls, bounces twice (each lower) and settles; the spin and
 * the slide ease out so it comes to rest exactly on the server's value.
 */
data class RollFrame(val height: Float, val travel: Float, val spin: Float) {
    companion object {
        private const val DROP = 2.2f
        private const val SPINS = 17f
        private const val FALL_END = 0.42f
        private const val BOUNCE1_END = 0.68f
        private const val BOUNCE2_END = 0.84f
        private const val BOUNCE1 = 0.26f
        private const val BOUNCE2 = 0.08f
        private const val SLIDE_END = 0.9f

        fun at(p: Float): RollFrame {
            val t = p.coerceIn(0f, 1f)
            val height = when {
                t < FALL_END -> DROP * (1 - (t / FALL_END).let { it * it })
                t < BOUNCE1_END -> DROP * BOUNCE1 * arc((t - FALL_END) / (BOUNCE1_END - FALL_END))
                t < BOUNCE2_END -> DROP * BOUNCE2 * arc((t - BOUNCE1_END) / (BOUNCE2_END - BOUNCE1_END))
                else -> 0f
            }
            val slide = 1 - (t / SLIDE_END).coerceAtMost(1f)
            val easedSpin = (1 - (t / SLIDE_END).coerceAtMost(1f)).let { it * it }
            return RollFrame(height, slide * slide * slide, SPINS * easedSpin)
        }

        /** A bounce's height profile: 0 at both ends, 1 at the top. */
        private fun arc(s: Float) = 4 * s * (1 - s)
    }
}

/** Key light (top left, toward the viewer), matching the light baked into every texture. */
private val Light = Vec3(-0.45f, -0.45f, 0.77f).unit()

/** Half vector between the key light and the viewer: where the lacquered ivory shows its highlight. */
private val Half = (Light + Vec3(0f, 0f, 1f)).unit()

/** Camera distance in die sizes: close enough that a falling die visibly grows. */
private const val CAMERA = 8f
private const val FACE_PX = 256f
private const val CORNER = 0.18f
private const val SHININESS = 18

/** Brightness of a face turned to [n]: the top stays bright, the near side falls to about 60 % and the right to 45 %. */
fun faceShade(n: Vec3): Float = (0.55f + 0.45f * (n dot Light)).coerceIn(0.4f, 1f)

/** Strength of the specular highlight on a face turned to [n]: polished ivory catches the key light. */
fun faceGloss(n: Vec3): Float = (n dot Half).coerceAtLeast(0f).let { g -> (1..SHININESS).fold(1f) { a, _ -> a * g } }

/**
 * Draws one ivory die of edge [sizePx] resting at [center] (turned [yaw] on the table) under [rotation], [height]
 * die sizes above the table: its shadow on the table ([shadow] false for motion-trail copies), the rounded body lit
 * from the top left, and each visible face with the ivory texture, Lambert shading, a specular sheen and concave pips
 * (dark wall on the lit side, a lit lip on the far side). A raised die rises along the table's up direction under
 * the same camera as the island, and corners are projected in perspective, so a falling die visibly grows.
 */
fun DrawScope.drawDie(
    center: Offset,
    sizePx: Float,
    rotation: Mat3,
    height: Float,
    ivory: ImageBitmap?,
    shadow: Boolean = true,
    yaw: Float = 0f,
) {
    val up = DiePose.TableUp
    val lifted = center + Offset(up.x, up.y) * (height * sizePx)
    fun project(p: Vec3): Offset {
        val k = CAMERA / (CAMERA - (p.z + height * up.z))
        return lifted + Offset(p.x, p.y) * (sizePx * k)
    }
    if (shadow) tableShadow(center, sizePx, height, yaw)
    val corners = buildList {
        for (x in listOf(-0.5f, 0.5f)) for (y in listOf(-0.5f, 0.5f)) for (z in listOf(-0.5f, 0.5f)) add(Vec3(x, y, z))
    }.map { project(rotation * it) }
    val hull = convexHull(corners)
    val bounds = hull.getBounds()
    // The rounded edges between faces: an ivory body lit from the top left, in shade toward the bottom right.
    val body = Brush.linearGradient(
        listOf(Color(0xFFF3E9D2), Color(0xFFCDBB97), Color(0xFF8E7B5C)),
        start = Offset(bounds.left, bounds.top),
        end = Offset(bounds.right, bounds.bottom),
    )
    drawPath(hull, body, style = Stroke(sizePx * CORNER * 0.5f, join = StrokeJoin.Round))
    drawPath(hull, body)
    DieFace.entries.forEach { face ->
        val n = rotation * face.normal
        if (n.z > VISIBLE) face(face, rotation, ::project, n, ivory)
    }
}

private const val VISIBLE = 0.02f

/**
 * The die's shadow on the table under the key light (top left, high): the footprint of the cube, stretched toward
 * the bottom right as far as its top casts, soft-edged; plus a dark contact line where it touches. Both spread and
 * fade as the die rises.
 */
private fun DrawScope.tableShadow(center: Offset, sizePx: Float, height: Float, yaw: Float) {
    val lift = height.coerceAtLeast(0f)
    val floor = DiePose.Tilt * Mat3.rotZ(yaw)
    val foot = listOf(-0.5f to -0.5f, 0.5f to -0.5f, 0.5f to 0.5f, -0.5f to 0.5f).map { (x, y) ->
        val p = floor * Vec3(x, y, -0.5f)
        center + Offset(p.x, p.y) * sizePx
    }
    val reach = Offset(0.42f + lift * 0.5f, 0.3f + lift * 0.4f) * sizePx
    val cast = convexHull(foot + foot.map { it + reach })
    castShadow(cast, Offset.Zero, sizePx * (0.1f + lift * 0.25f), (0.5f / (1f + lift)).coerceIn(0.12f, 0.5f))
    if (lift < 0.3f) {
        val contact = convexHull(foot)
        castShadow(contact, Offset(0.03f, 0.05f) * sizePx, sizePx * 0.05f, 0.62f * (1f - lift / 0.3f))
    }
}

private fun DrawScope.face(face: DieFace, rotation: Mat3, project: (Vec3) -> Offset, n: Vec3, ivory: ImageBitmap?) {
    val o = project(rotation * face.point(0f, 0f))
    val ux = project(rotation * face.point(1f, 0f)) - o
    val vy = project(rotation * face.point(0f, 1f)) - o
    // Face coordinates (0..FACE_PX) -> screen, affine: close enough for a small die and keeps the texture mapped.
    val m = Matrix().apply {
        values[Matrix.ScaleX] = ux.x / FACE_PX
        values[Matrix.SkewY] = ux.y / FACE_PX
        values[Matrix.SkewX] = vy.x / FACE_PX
        values[Matrix.ScaleY] = vy.y / FACE_PX
        values[Matrix.TranslateX] = o.x
        values[Matrix.TranslateY] = o.y
    }
    val inset = FACE_PX * 0.035f
    val body = Path().apply {
        addRoundRect(
            RoundRect(
                Rect(inset, inset, FACE_PX - inset, FACE_PX - inset),
                CornerRadius(FACE_PX * CORNER),
            ),
        )
    }
    val shade = faceShade(n)
    val gloss = faceGloss(n)
    val toLight = towardLight(ux, vy)
    val mid = Offset(FACE_PX / 2, FACE_PX / 2)
    withTransform({ transform(m) }) {
        if (ivory != null) {
            drawPath(body, ShaderBrush(ImageShader(ivory, TileMode.Repeated, TileMode.Repeated)))
        } else {
            drawPath(body, Color(0xFFF2EBDC))
        }
        drawPath(body, Color(0xFF3A2410).copy(alpha = (1f - shade) * 0.92f))
        // A broad sheen falling off away from the light, then the tight highlight of polished ivory.
        drawPath(
            body,
            Brush.linearGradient(
                0f to Color.White.copy(alpha = 0.32f * shade),
                0.55f to Color.Transparent,
                1f to Color(0xFF2A1A0A).copy(alpha = 0.22f),
                start = mid + toLight * (FACE_PX * 0.55f),
                end = mid - toLight * (FACE_PX * 0.55f),
            ),
        )
        if (gloss > 0.02f) {
            val spot = mid + toLight * (FACE_PX * 0.22f)
            drawPath(
                body,
                Brush.radialGradient(
                    listOf(Color.White.copy(alpha = 0.85f * gloss), Color.Transparent),
                    center = spot,
                    radius = FACE_PX * 0.42f,
                ),
            )
        }
        drawPath(body, Color.White.copy(alpha = 0.22f * shade), style = Stroke(FACE_PX * 0.03f))
        PipLayout[face.value - 1].forEach { (x, y) -> pip(Offset(x * FACE_PX, y * FACE_PX), shade) }
    }
}

/**
 * The direction toward the key light (screen top left) in a face's own coordinates, given the screen vectors of its
 * axes [ux] and [vy]: the inverse of the face's 2 x 2 projection applied to the screen direction.
 */
private fun towardLight(ux: Offset, vy: Offset): Offset {
    val det = ux.x * vy.y - vy.x * ux.y
    if (abs(det) < 1e-3f) return Offset(-0.7f, -0.7f)
    val sx = -1f
    val sy = -1f
    val a = (sx * vy.y - vy.x * sy) / det
    val b = (ux.x * sy - sx * ux.y) / det
    val len = sqrt(a * a + b * b).coerceAtLeast(1e-3f)
    return Offset(a / len, b / len)
}

/** A drilled pip: dark hollow, its far (bottom-right) wall catching the light. */
private fun DrawScope.pip(c: Offset, shade: Float) {
    val r = FACE_PX * 0.085f
    drawCircle(Color(0xFF2B1E14).copy(alpha = 0.55f + 0.3f * shade), r * 1.08f, c)
    drawCircle(Color(0xFF6E5A44).copy(alpha = 0.8f * shade), r * 0.62f, c + Offset(r * 0.3f, r * 0.3f))
    drawCircle(Color(0xFF16100A), r * 0.55f, c + Offset(-r * 0.12f, -r * 0.12f))
}

/** The convex hull of [points] as a closed path (gift wrapping; eight points). */
private fun convexHull(points: List<Offset>): Path {
    val start = points.minWith(compareBy<Offset> { it.x }.thenBy { it.y })
    val hull = mutableListOf<Offset>()
    var current = start
    do {
        hull += current
        var next = points.first { it != current }
        points.forEach { p ->
            val cross = (next.x - current.x) * (p.y - current.y) - (next.y - current.y) * (p.x - current.x)
            if (cross < 0 || cross == 0f && (p - current).getDistance() > (next - current).getDistance()) next = p
        }
        current = next
    } while (current != start && hull.size <= points.size)
    return Path().apply {
        hull.forEachIndexed { i, p -> if (i == 0) moveTo(p.x, p.y) else lineTo(p.x, p.y) }
        close()
    }
}
