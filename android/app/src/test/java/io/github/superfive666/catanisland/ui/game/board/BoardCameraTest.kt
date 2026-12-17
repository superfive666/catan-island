package io.github.superfive666.catanisland.ui.game.board

import androidx.compose.ui.geometry.Offset
import io.github.superfive666.catanisland.ui.art.Vec3
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class BoardCameraTest {
    @Test
    fun camera_showsTopSouthAndEastFacesOnly() {
        fun seen(n: Vec3) = (n dot BoardCamera.View) > 0f
        assertTrue(seen(Vec3(0f, 0f, 1f)))
        assertTrue(seen(Vec3(0f, 1f, 0f)))
        assertTrue(seen(Vec3(1f, 0f, 0f)))
        assertTrue(!seen(Vec3(0f, -1f, 0f)))
        assertTrue(!seen(Vec3(-1f, 0f, 0f)))
    }

    @Test
    fun camera_heightLiftsUpTheScreenAndShadowsFallBottomRight() {
        val top = BoardCamera.flat(Vec3(0f, 0f, 1f))
        assertTrue(top.y < 0f && top.x < 0f)
        val shadow = BoardCamera.shadowOf(Vec3(0f, 0f, 1f))
        assertEquals(0f, shadow.z)
        assertTrue(shadow.x > 0f && shadow.y > 0f)
        // The lit faces are the ones turned to the top left.
        assertTrue((Vec3(-1f, 0f, 0f) dot BoardCamera.Light) > (Vec3(1f, 0f, 0f) dot BoardCamera.Light))
    }

    @Test
    fun convexHull_dropsInnerPoints() {
        val square = listOf(Offset(0f, 0f), Offset(1f, 0f), Offset(1f, 1f), Offset(0f, 1f))
        val hull = convexHull(square + Offset(0.5f, 0.5f) + Offset(0.2f, 0.7f))
        assertEquals(square.toSet(), hull.toSet())
        assertEquals(4, hull.size)
    }
}
