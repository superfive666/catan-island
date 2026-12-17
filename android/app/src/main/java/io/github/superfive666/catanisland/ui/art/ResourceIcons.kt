package io.github.superfive666.catanisland.ui.art

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import io.github.superfive666.catanisland.data.net.Resource

/**
 * A small stamped motif per resource (brick bond, a fir, a sheep, a wheat ear, a pickaxe), centred on [c] and
 * [size] pixels across, in [ink]. Shared by the card strips and the island's terrain stamps, so a resource always
 * carries the same sign and colour is never the only cue.
 */
fun DrawScope.drawResourceIcon(resource: Resource, c: Offset, size: Float, ink: Color) {
    val u = size / 0.3f
    fun at(x: Float, y: Float) = c + Offset(x * u, y * u)
    val w = 0.018f * u
    when (resource) {
        Resource.LUMBER -> {
            poly(ink, listOf(at(0f, -0.13f), at(0.075f, -0.02f), at(-0.075f, -0.02f)))
            poly(ink, listOf(at(0f, -0.07f), at(0.1f, 0.07f), at(-0.1f, 0.07f)))
            drawLine(ink, at(0f, 0.07f), at(0f, 0.13f), w * 1.4f, StrokeCap.Round)
        }
        Resource.WOOL -> {
            listOf(-0.05f, 0f, 0.05f).forEach { dx -> drawCircle(ink, 0.045f * u, at(dx, 0f)) }
            listOf(-0.025f, 0.025f).forEach { dx -> drawCircle(ink, 0.04f * u, at(dx, -0.035f)) }
            drawCircle(ink, 0.032f * u, at(0.1f, -0.035f))
            drawLine(ink, at(-0.045f, 0.03f), at(-0.045f, 0.1f), w, StrokeCap.Round)
            drawLine(ink, at(0.045f, 0.03f), at(0.045f, 0.1f), w, StrokeCap.Round)
        }
        Resource.GRAIN -> {
            drawLine(ink, at(0f, -0.13f), at(0f, 0.13f), w, StrokeCap.Round)
            listOf(-0.09f, -0.04f, 0.01f).forEach { dy ->
                drawOval(ink, at(-0.062f, dy - 0.016f), Size(0.058f * u, 0.034f * u))
                drawOval(ink, at(0.004f, dy - 0.016f), Size(0.058f * u, 0.034f * u))
            }
            drawOval(ink, at(-0.018f, -0.15f), Size(0.036f * u, 0.05f * u))
        }
        Resource.BRICK -> listOf(-0.07f, -0.005f, 0.06f).forEachIndexed { row, dy ->
            val shift = if (row % 2 == 0) 0f else 0.045f
            listOf(-0.1f, -0.01f).forEach { dx ->
                drawRect(ink, at(dx + shift - 0.0f, dy), Size(0.083f * u, 0.052f * u))
            }
        }
        Resource.ORE -> {
            drawLine(ink, at(-0.085f, 0.11f), at(0.065f, -0.065f), w * 1.4f, StrokeCap.Round)
            drawArc(
                ink,
                startAngle = 200f,
                sweepAngle = 140f,
                useCenter = false,
                topLeft = at(-0.04f, -0.14f),
                size = Size(0.18f * u, 0.13f * u),
                style = Stroke(w * 1.5f, cap = StrokeCap.Round),
            )
        }
        Resource.UNKNOWN -> Unit
    }
}

private fun DrawScope.poly(color: Color, pts: List<Offset>) {
    val path = Path().apply {
        pts.forEachIndexed { i, p -> if (i == 0) moveTo(p.x, p.y) else lineTo(p.x, p.y) }
        close()
    }
    drawPath(path, color)
}
