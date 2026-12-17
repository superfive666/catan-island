package io.github.superfive666.catanisland.ui.art

import android.app.ActivityManager
import android.content.Context
import android.content.res.Resources
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.util.LruCache
import androidx.annotation.DrawableRes
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.State
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalContext
import io.github.superfive666.catanisland.R
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** The licensed art bundled in `res/drawable-nodpi` (research/assets/05-art, CREDITS.md). */
enum class ArtAsset(@DrawableRes val res: Int) {
    TERRAIN_FOREST(R.drawable.art_terrain_forest),
    TERRAIN_PASTURE(R.drawable.art_terrain_pasture),
    TERRAIN_FIELDS(R.drawable.art_terrain_fields),
    TERRAIN_HILLS(R.drawable.art_terrain_hills),
    TERRAIN_MOUNTAINS(R.drawable.art_terrain_mountains),
    TERRAIN_DESERT(R.drawable.art_terrain_desert),
    SEA_OPEN(R.drawable.art_board_sea_open),
    SEA_SHALLOW(R.drawable.art_board_sea_shallow),
    PORT_PLANKS(R.drawable.art_board_port_planks),
    PORT_ROPE(R.drawable.art_board_port_rope),
    TOKEN_WOOD(R.drawable.art_board_token_wood),
    DICE_IVORY(R.drawable.art_board_dice_ivory),
    CARD_BRICK(R.drawable.art_card_brick),
    CARD_LUMBER(R.drawable.art_card_lumber),
    CARD_WOOL(R.drawable.art_card_wool),
    CARD_GRAIN(R.drawable.art_card_grain),
    CARD_ORE(R.drawable.art_card_ore),
    UI_WALNUT(R.drawable.art_ui_wood_walnut),
    UI_LEATHER(R.drawable.art_ui_leather_brown),
    UI_PARCHMENT(R.drawable.art_ui_paper_parchment),
    UI_BRASS(R.drawable.art_ui_brass_rough),
    SKY_DAY(R.drawable.art_sky_day),
    SKY_DUSK(R.drawable.art_sky_dusk),
}

/**
 * Render quality tier (research/05 §3.10). [HIGH] keeps the 1024 px terrain and the moving sea; [STANDARD], for
 * phones under ~4 GB, decodes terrain at 512 px, halves the large backdrops and turns every ambient animation off.
 * The dice roll still plays on both: it is feedback, not decoration.
 */
enum class ArtQuality(val terrainPx: Int, val backdropScale: Float, val dynamic: Boolean) {
    HIGH(terrainPx = 1024, backdropScale = 1f, dynamic = true),
    STANDARD(terrainPx = 512, backdropScale = 0.5f, dynamic = false),
    ;

    companion object {
        /**
         * A "4 GB" phone reports roughly 3.6-3.8 GiB of total memory (the kernel and carve-outs take the rest), so the
         * line sits below that.
         */
        const val HIGH_TIER_MIN_BYTES: Long = 3_400L * 1024 * 1024

        /** The tier for a device with [totalMemBytes] of RAM; [lowRam] is `ActivityManager.isLowRamDevice`. */
        fun of(totalMemBytes: Long, lowRam: Boolean): ArtQuality =
            if (!lowRam && totalMemBytes >= HIGH_TIER_MIN_BYTES) HIGH else STANDARD

        /** Detects this device's tier. */
        fun detect(context: Context): ArtQuality {
            val am = context.getSystemService(ActivityManager::class.java) ?: return STANDARD
            val info = ActivityManager.MemoryInfo().also(am::getMemoryInfo)
            return of(info.totalMem, am.isLowRamDevice)
        }
    }
}

/**
 * The tier the art renders at. Defaults to [ArtQuality.STANDARD] (no ambient animation), so previews and UI tests
 * that compose a screen directly never run an endless animation; MainActivity provides the detected tier.
 */
val LocalArtQuality = staticCompositionLocalOf { ArtQuality.STANDARD }

/**
 * Decodes bundled art at the size it is shown, never larger: a power-of-two `inSampleSize` keeps every decode at or
 * above [targetPx] wide (so nothing is upscaled more than needed) while a 1024 px texture shown at 200 px costs a
 * sixteenth of the memory. Decoded bitmaps are shared through a small LRU cache sized in bytes.
 */
object ArtLoader {
    private const val CACHE_FRACTION = 8
    private const val MIN_CACHE_BYTES = 16 * 1024 * 1024

    private val cache: LruCache<String, Bitmap> = object : LruCache<String, Bitmap>(cacheBytes()) {
        override fun sizeOf(key: String, value: Bitmap): Int = value.allocationByteCount
    }

    private fun cacheBytes(): Int =
        maxOf(MIN_CACHE_BYTES.toLong(), Runtime.getRuntime().maxMemory() / CACHE_FRACTION).toInt()

    /** The largest power-of-two sample that keeps a [sourcePx]-wide image at least [targetPx] wide. */
    fun sampleSize(sourcePx: Int, targetPx: Int): Int {
        if (targetPx <= 0 || sourcePx <= 0) return 1
        var sample = 1
        while (sourcePx / (sample * 2) >= targetPx) sample *= 2
        return sample
    }

    /** Decodes [asset] for display [targetPx] wide (blocking: call off the main thread). Null if it cannot load. */
    fun load(resources: Resources, asset: ArtAsset, targetPx: Int): Bitmap? {
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeResource(resources, asset.res, bounds)
        val sample = sampleSize(bounds.outWidth, targetPx)
        val key = "${asset.name}@$sample"
        cache.get(key)?.let { return it }
        val options = BitmapFactory.Options().apply {
            inSampleSize = sample
            inPreferredConfig = Bitmap.Config.ARGB_8888
        }
        val bitmap = try {
            BitmapFactory.decodeResource(resources, asset.res, options)
        } catch (_: OutOfMemoryError) {
            // A frame without one texture beats a crash: the painters fall back to flat colour.
            cache.evictAll()
            null
        } ?: return null
        bitmap.prepareToDraw()
        cache.put(key, bitmap)
        return bitmap
    }
}

/** [asset] decoded for [targetPx] on a background thread; null until it is ready (callers draw a flat fallback). */
@Composable
fun rememberArt(asset: ArtAsset, targetPx: Int): State<ImageBitmap?> {
    val resources = LocalContext.current.resources
    val state = remember(asset, targetPx) { mutableStateOf<ImageBitmap?>(null) }
    LaunchedEffect(asset, targetPx) {
        state.value = withContext(Dispatchers.IO) { ArtLoader.load(resources, asset, targetPx)?.asImageBitmap() }
    }
    return state
}

/** Several assets at once, keyed by asset; entries appear as they finish decoding. */
@Composable
fun rememberArtSet(targets: Map<ArtAsset, Int>): State<Map<ArtAsset, ImageBitmap>> {
    val resources = LocalContext.current.resources
    val state = remember(targets) { mutableStateOf(emptyMap<ArtAsset, ImageBitmap>()) }
    LaunchedEffect(targets) {
        for ((asset, px) in targets) {
            val bitmap = withContext(Dispatchers.IO) { ArtLoader.load(resources, asset, px)?.asImageBitmap() }
            if (bitmap != null) state.value += asset to bitmap
        }
    }
    return state
}
