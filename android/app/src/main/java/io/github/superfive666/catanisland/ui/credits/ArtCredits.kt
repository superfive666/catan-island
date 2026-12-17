package io.github.superfive666.catanisland.ui.credits

/** A licence an asset ships under. [attribution] marks the ones that oblige us to credit the author in the app. */
enum class License(val label: String, val url: String, val attribution: Boolean) {
    CC0("CC0 1.0", "https://creativecommons.org/publicdomain/zero/1.0/", attribution = false),
    PUBLIC_DOMAIN("Public domain", "https://commons.wikimedia.org/wiki/Template:PD-self", attribution = false),
    CC_BY_2("CC BY 2.0", "https://creativecommons.org/licenses/by/2.0/", attribution = true),
    CC_BY_4("CC BY 4.0", "https://creativecommons.org/licenses/by/4.0/", attribution = true),
    OFL(
        "SIL Open Font License 1.1",
        "https://openfontlicense.org/open-font-license-official-text/",
        attribution = true,
    ),
}

/**
 * One bundled asset: what it is in the game, the original [title] and [author], where it came from, its licence and
 * what we changed. Mirrors research/assets/05-art/CREDITS.md; the CC BY entries are a licence obligation.
 */
data class Credit(
    val use: String,
    val title: String,
    val author: String,
    val source: String,
    val license: License,
    val changes: String,
)

/** Every third-party asset in the APK. Attribution-required ones first. */
object ArtCredits {
    private const val CROPPED = "Cropped and scaled"
    private const val BAKED = "Lighting baked from its normal map, scaled"

    val all: List<Credit> = listOf(
        Credit(
            "Grain card",
            "Ripe wheat ears",
            "Jazzmaster1997",
            "https://commons.wikimedia.org/wiki/File:Ripe_wheat_ears.jpg",
            License.CC_BY_4,
            "$CROPPED to 640×800",
        ),
        Credit(
            "Ore card",
            "Nanisivik Ore",
            "Mike Beauregard",
            "https://commons.wikimedia.org/wiki/File:Nanisivik_Ore.jpg",
            License.CC_BY_2,
            "$CROPPED to 640×800",
        ),
        Credit(
            "Titles, buttons and number tokens",
            "Cinzel (Regular, Bold)",
            "Natanael Gama, The Cinzel Project Authors",
            "https://github.com/googlefonts/Cinzel",
            License.OFL,
            "Unmodified; licence text bundled with the app",
        ),
        Credit(
            "Lumber card",
            "Log pile (Unsplash)",
            "Patrick Tomasso",
            "https://commons.wikimedia.org/wiki/File:Log_pile_(Unsplash).jpg",
            License.CC0,
            CROPPED,
        ),
        Credit(
            "Brick card",
            "Bricks storage",
            "Artur Andrzej",
            "https://commons.wikimedia.org/wiki/File:Bricks_storage.JPG",
            License.CC0,
            CROPPED,
        ),
        Credit(
            "Wool card",
            "Sheep on Pasture in Voigtland, Germany",
            "Straktur",
            "https://commons.wikimedia.org/wiki/File:Sheep_on_Pasture_in_Voigtland,_Germany.jpg",
            License.PUBLIC_DOMAIN,
            CROPPED,
        ),
        Credit(
            "Forest",
            "Moss002",
            "ambientCG (Lennart Demes)",
            "https://ambientcg.com/view?id=Moss002",
            License.CC0,
            BAKED,
        ),
        Credit(
            "Pasture",
            "Grass004",
            "ambientCG (Lennart Demes)",
            "https://ambientcg.com/view?id=Grass004",
            License.CC0,
            BAKED,
        ),
        Credit(
            "Fields",
            "Reed Roof 04",
            "Rob Tuytel",
            "https://polyhaven.com/a/reed_roof_04",
            License.CC0,
            "$BAKED, recoloured to wheat gold",
        ),
        Credit(
            "Hills",
            "Red Laterite Soil Stones",
            "Amal Kumar",
            "https://polyhaven.com/a/red_laterite_soil_stones",
            License.CC0,
            "$BAKED, recoloured",
        ),
        Credit(
            "Mountains",
            "Aerial Rocks 02",
            "Rob Tuytel",
            "https://polyhaven.com/a/aerial_rocks_02",
            License.CC0,
            BAKED,
        ),
        Credit(
            "Desert and beach",
            "Aerial Beach 01",
            "Rob Tuytel",
            "https://polyhaven.com/a/aerial_beach_01",
            License.CC0,
            "$BAKED, recoloured",
        ),
        Credit(
            "Open sea",
            "Palm-fringed beach (Unsplash)",
            "Lance Asper",
            "https://commons.wikimedia.org/wiki/File:Palm-fringed_beach_(Unsplash).jpg",
            License.CC0,
            CROPPED,
        ),
        Credit(
            "Shallow water",
            "Black sea water near Fiolent 2009 G1",
            "George Chernilevsky",
            "https://commons.wikimedia.org/wiki/File:Black_sea_water_near_Fiolent_2009_G1.jpg",
            License.PUBLIC_DOMAIN,
            CROPPED,
        ),
        Credit("Jetties", "Old Planks 02", "Rob Tuytel", "https://polyhaven.com/a/old_planks_02", License.CC0, BAKED),
        Credit(
            "Mooring posts",
            "Rope001",
            "ambientCG (Lennart Demes)",
            "https://ambientcg.com/view?id=Rope001",
            License.CC0,
            BAKED,
        ),
        Credit(
            "Number tokens",
            "TreeEnd005",
            "ambientCG (Lennart Demes)",
            "https://ambientcg.com/view?id=TreeEnd005",
            License.CC0,
            "Colour and opacity maps combined, scaled",
        ),
        Credit(
            "Dice",
            "Ivory002A",
            "ambientCG (Lennart Demes)",
            "https://ambientcg.com/view?id=Ivory002A",
            License.CC0,
            BAKED,
        ),
        Credit(
            "Wood panels",
            "Black Walnut Veneer 01",
            "Jenelle van Heerden",
            "https://polyhaven.com/a/black_walnut_veneer_01",
            License.CC0,
            BAKED,
        ),
        Credit(
            "Leather panels",
            "Brown Leather",
            "Rob Tuytel",
            "https://polyhaven.com/a/brown_leather",
            License.CC0,
            BAKED,
        ),
        Credit(
            "Parchment",
            "Paper005",
            "ambientCG (Lennart Demes)",
            "https://ambientcg.com/view?id=Paper005",
            License.CC0,
            BAKED,
        ),
        Credit(
            "Brass",
            "Metal048C",
            "ambientCG (Lennart Demes)",
            "https://ambientcg.com/view?id=Metal048C",
            License.CC0,
            BAKED,
        ),
        Credit(
            "Daytime sky",
            "Kloofendal 43d Clear (Pure Sky)",
            "Greg Zaal",
            "https://polyhaven.com/a/kloofendal_43d_clear_puresky",
            License.CC0,
            CROPPED,
        ),
        Credit(
            "Dusk sky",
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
