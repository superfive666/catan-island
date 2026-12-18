package io.github.superfive666.catanisland.ui.credits

import androidx.annotation.StringRes
import io.github.superfive666.catanisland.R

/**
 * A licence an asset ships under. [attribution] marks the ones that oblige us to credit the author in the app. The
 * licences' own names stay as published in every language; only "public domain" is a description and is translated.
 */
enum class License(@StringRes val label: Int, val url: String, val attribution: Boolean) {
    CC0(R.string.license_cc0, "https://creativecommons.org/publicdomain/zero/1.0/", attribution = false),
    PUBLIC_DOMAIN(
        R.string.license_public_domain,
        "https://commons.wikimedia.org/wiki/Template:PD-self",
        attribution = false,
    ),
    CC_BY_2(R.string.license_cc_by_2, "https://creativecommons.org/licenses/by/2.0/", attribution = true),
    CC_BY_4(R.string.license_cc_by_4, "https://creativecommons.org/licenses/by/4.0/", attribution = true),
    OFL(R.string.license_ofl, "https://openfontlicense.org/open-font-license-official-text/", attribution = true),
}

/**
 * One bundled asset: what it is in the game ([use]), the original [title] and [author], where it came from, its
 * licence and what we changed ([changes]). Mirrors research/assets/05-art/CREDITS.md; the CC BY entries are a licence
 * obligation. Titles and authors are quoted as published, in every language; what the asset is and what we changed
 * are ours and translated.
 */
data class Credit(
    @StringRes val use: Int,
    val title: String,
    val author: String,
    val source: String,
    val license: License,
    @StringRes val changes: Int,
)

/** Every third-party asset in the APK. Attribution-required ones first. */
object ArtCredits {
    private val CROPPED = R.string.credit_change_cropped
    private val CROPPED_CARD = R.string.credit_change_cropped_card
    private val GRADED_CARD = R.string.credit_change_graded_card
    private val BAKED = R.string.credit_change_baked
    private val RECOLOURED = R.string.credit_change_baked_recoloured

    val all: List<Credit> = listOf(
        Credit(
            R.string.credit_use_grain_card,
            "Ripe wheat ears",
            "Jazzmaster1997",
            "https://commons.wikimedia.org/wiki/File:Ripe_wheat_ears.jpg",
            License.CC_BY_4,
            GRADED_CARD,
        ),
        Credit(
            R.string.credit_use_ore_card,
            "Nanisivik Ore",
            "Mike Beauregard",
            "https://commons.wikimedia.org/wiki/File:Nanisivik_Ore.jpg",
            License.CC_BY_2,
            CROPPED_CARD,
        ),
        Credit(
            R.string.credit_use_font,
            "Cinzel (Regular, Bold)",
            "Natanael Gama, The Cinzel Project Authors",
            "https://github.com/googlefonts/Cinzel",
            License.OFL,
            R.string.credit_change_font,
        ),
        Credit(
            R.string.credit_use_lumber_card,
            "Stack of spruce logs near Wernigerode, Germany – front view C (portrait)",
            "Profpcde",
            "https://commons.wikimedia.org/wiki/File:Stack_of_spruce_logs_near_Wernigerode,_Germany_" +
                "%E2%80%93_front_view_C_(portrait).jpg",
            License.CC0,
            GRADED_CARD,
        ),
        Credit(
            R.string.credit_use_brick_card,
            "Red Bricks Stack on Sidewalk of Lane 212, Section 5, Minsheng East Road, Taipei 20160829",
            "玄史生",
            "https://commons.wikimedia.org/wiki/File:Red_Bricks_Stack_on_Sidewalk_of_Lane_212,_Section_5," +
                "_Minsheng_East_Road,_Taipei_20160829.jpg",
            License.CC0,
            GRADED_CARD,
        ),
        Credit(
            R.string.credit_use_wool_card,
            "Sheep on Pasture in Voigtland, Germany",
            "Straktur",
            "https://commons.wikimedia.org/wiki/File:Sheep_on_Pasture_in_Voigtland,_Germany.jpg",
            License.PUBLIC_DOMAIN,
            GRADED_CARD,
        ),
        Credit(
            R.string.credit_use_forest,
            "Pine Bark",
            "Dimitrios Savva",
            "https://polyhaven.com/a/pine_bark",
            License.CC0,
            RECOLOURED,
        ),
        Credit(
            R.string.credit_use_pasture,
            "Grass005",
            "ambientCG (Lennart Demes)",
            "https://ambientcg.com/view?id=Grass005",
            License.CC0,
            RECOLOURED,
        ),
        Credit(
            R.string.credit_use_fields,
            "Reed Roof 04",
            "Rob Tuytel",
            "https://polyhaven.com/a/reed_roof_04",
            License.CC0,
            R.string.credit_change_baked_gold,
        ),
        Credit(
            R.string.credit_use_hills,
            "Large Red Bricks",
            "Rob Tuytel",
            "https://polyhaven.com/a/large_red_bricks",
            License.CC0,
            RECOLOURED,
        ),
        Credit(
            R.string.credit_use_mountains,
            "Aerial Rocks 02",
            "Rob Tuytel",
            "https://polyhaven.com/a/aerial_rocks_02",
            License.CC0,
            RECOLOURED,
        ),
        Credit(
            R.string.credit_use_desert,
            "Aerial Beach 01",
            "Rob Tuytel",
            "https://polyhaven.com/a/aerial_beach_01",
            License.CC0,
            RECOLOURED,
        ),
        Credit(
            R.string.credit_use_open_sea,
            "Palm-fringed beach (Unsplash)",
            "Lance Asper",
            "https://commons.wikimedia.org/wiki/File:Palm-fringed_beach_(Unsplash).jpg",
            License.CC0,
            CROPPED,
        ),
        Credit(
            R.string.credit_use_shallow_water,
            "Black sea water near Fiolent 2009 G1",
            "George Chernilevsky",
            "https://commons.wikimedia.org/wiki/File:Black_sea_water_near_Fiolent_2009_G1.jpg",
            License.PUBLIC_DOMAIN,
            CROPPED,
        ),
        Credit(
            R.string.credit_use_jetties,
            "Old Planks 02",
            "Rob Tuytel",
            "https://polyhaven.com/a/old_planks_02",
            License.CC0,
            BAKED,
        ),
        Credit(
            R.string.credit_use_mooring_posts,
            "Rope001",
            "ambientCG (Lennart Demes)",
            "https://ambientcg.com/view?id=Rope001",
            License.CC0,
            BAKED,
        ),
        Credit(
            R.string.credit_use_number_tokens,
            "TreeEnd005",
            "ambientCG (Lennart Demes)",
            "https://ambientcg.com/view?id=TreeEnd005",
            License.CC0,
            R.string.credit_change_tokens,
        ),
        Credit(
            R.string.credit_use_dice,
            "Ivory002A",
            "ambientCG (Lennart Demes)",
            "https://ambientcg.com/view?id=Ivory002A",
            License.CC0,
            BAKED,
        ),
        Credit(
            R.string.credit_use_wood_panels,
            "Black Walnut Veneer 01",
            "Jenelle van Heerden",
            "https://polyhaven.com/a/black_walnut_veneer_01",
            License.CC0,
            BAKED,
        ),
        Credit(
            R.string.credit_use_leather_panels,
            "Brown Leather",
            "Rob Tuytel",
            "https://polyhaven.com/a/brown_leather",
            License.CC0,
            BAKED,
        ),
        Credit(
            R.string.credit_use_parchment,
            "Paper005",
            "ambientCG (Lennart Demes)",
            "https://ambientcg.com/view?id=Paper005",
            License.CC0,
            BAKED,
        ),
        Credit(
            R.string.credit_use_brass,
            "Metal048C",
            "ambientCG (Lennart Demes)",
            "https://ambientcg.com/view?id=Metal048C",
            License.CC0,
            BAKED,
        ),
        Credit(
            R.string.credit_use_day_sky,
            "Kloofendal 43d Clear (Pure Sky)",
            "Greg Zaal",
            "https://polyhaven.com/a/kloofendal_43d_clear_puresky",
            License.CC0,
            CROPPED,
        ),
        Credit(
            R.string.credit_use_dusk_sky,
            "Qwantani Dusk 2 (Pure Sky)",
            "Greg Zaal, Jarod Guest",
            "https://polyhaven.com/a/qwantani_dusk_2_puresky",
            License.CC0,
            CROPPED,
        ),
    )
}

/** A library the art was taken from: its [name], how many bundled files came from it and under which [licenses]. */
data class CreditSource(val name: String, val files: Int, val licenses: List<License>)

/** The libraries behind [ArtCredits.all], most files first. */
fun creditSources(credits: List<Credit> = ArtCredits.all): List<CreditSource> = credits
    .groupBy { sourceName(it.source) }
    .map { (name, group) -> CreditSource(name, group.size, group.map { it.license }.distinct()) }
    .sortedByDescending { it.files }

/** A library's own name for a credit's [url] (its host otherwise). */
private fun sourceName(url: String): String {
    val host = url.removePrefix("https://").substringBefore('/')
    return when (host) {
        "commons.wikimedia.org" -> "Wikimedia Commons"
        "polyhaven.com" -> "Poly Haven"
        "ambientcg.com" -> "ambientCG"
        "github.com" -> "Google Fonts"
        else -> host
    }
}
