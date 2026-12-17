package io.github.superfive666.catanisland.ui.art

import io.github.superfive666.catanisland.ui.credits.ArtCredits
import io.github.superfive666.catanisland.ui.credits.License
import io.github.superfive666.catanisland.ui.game.ROLL_MS
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ArtTest {
    @Test
    fun sampleSize_neverDecodesBelowTheDisplayWidth() {
        assertEquals(1, ArtLoader.sampleSize(1024, 1024))
        assertEquals(2, ArtLoader.sampleSize(1024, 512))
        assertEquals(1, ArtLoader.sampleSize(1024, 600))
        assertEquals(4, ArtLoader.sampleSize(640, 120))
        assertEquals(8, ArtLoader.sampleSize(2048, 200))
        assertEquals(1, ArtLoader.sampleSize(512, 4000))
        assertEquals(1, ArtLoader.sampleSize(0, 100))
        assertEquals(1, ArtLoader.sampleSize(1024, 0))
    }

    @Test
    fun quality_highNeedsAboutFourGigabytesAndNoLowRamFlag() {
        val gib = 1024L * 1024 * 1024
        // A "4 GB" phone reports a little less than 4 GiB.
        assertEquals(ArtQuality.HIGH, ArtQuality.of(3_700L * 1024 * 1024, lowRam = false))
        assertEquals(ArtQuality.HIGH, ArtQuality.of(8 * gib, lowRam = false))
        assertEquals(ArtQuality.STANDARD, ArtQuality.of(3 * gib, lowRam = false))
        assertEquals(ArtQuality.STANDARD, ArtQuality.of(8 * gib, lowRam = true))
        assertEquals(1024, ArtQuality.HIGH.terrainPx)
        assertEquals(512, ArtQuality.STANDARD.terrainPx)
        assertTrue(ArtQuality.HIGH.dynamic)
        assertTrue(!ArtQuality.STANDARD.dynamic)
    }

    @Test
    fun restingDie_showsTheServerValueOnTop() {
        for (value in 1..6) {
            for (yaw in listOf(-0.2f, 0f, 0.2f)) {
                assertEquals("value $value yaw $yaw", value, DiePose.topFace(DiePose.rest(value, yaw)))
            }
        }
    }

    @Test
    fun dieFaces_oppositeSidesAddUpToSeven() {
        DieFace.entries.forEach { face ->
            val opposite = DieFace.entries.first { (it.normal dot face.normal) < -0.99f }
            assertEquals(7, face.value + opposite.value)
        }
    }

    @Test
    fun roll_fallsBouncesAndEndsAtRestOnTheValue() {
        val start = RollFrame.at(0f)
        assertTrue(start.height > 2f && start.travel == 1f && start.spin > 0f)
        val end = RollFrame.at(1f)
        assertEquals(RollFrame(0f, 0f, 0f), end)
        // It touches the table and comes back up: at least one bounce.
        val heights = (0..100).map { RollFrame.at(it / 100f).height }
        val firstContact = heights.indexOfFirst { it < 0.01f }
        assertTrue(firstContact in 1..60)
        assertTrue(heights.drop(firstContact).max() > 0.2f)
        // The whole roll stays inside the animation budget (WORKPACKAGES wp/android: ≤ 1.5 s).
        assertTrue(ROLL_MS <= 1_500)
    }

    @Test
    fun credits_everyAttributionLicenceCarriesTheFullNotice() {
        val required = ArtCredits.all.filter { it.license.attribution }
        assertTrue(required.any { it.title == "Ripe wheat ears" && it.license == License.CC_BY_4 })
        assertTrue(required.any { it.title == "Nanisivik Ore" && it.license == License.CC_BY_2 })
        required.forEach { c ->
            assertTrue(c.title, c.author.isNotBlank() && c.source.startsWith("https://"))
            assertTrue(c.title, c.license.url.startsWith("https://") && c.changes.isNotBlank())
        }
        // Every bundled art file has a credit line (22 textures and photos, plus the font).
        assertEquals(ArtAsset.entries.size + 1, ArtCredits.all.size)
    }
}
