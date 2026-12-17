"""Turn downloaded source art into compressed WebP files for the repo.

Usage: python process.py <src_root> <out_root>
<src_root> holds the originals listed in ../CREDITS.md: Poly Haven files under ph/, unzipped ambientCG packs under
acg/<asset>_2K-JPG/, Wikimedia Commons files under commons/ (file names as served, URL-encoded). Keep it a separate,
empty directory: the files are downloaded data.
Every output is listed in SPEC with its source file, crop box (fractions of the source) and target size.
"""
import sys
from pathlib import Path

import numpy as np
from PIL import Image

# Key light from the top-left, in OpenGL normal-map space (+Y up).
LIGHT = np.array([-0.45, 0.45, 0.77]) / np.linalg.norm([-0.45, 0.45, 0.77])

# output name -> (normal map, ambient-occlusion map or None), both relative to the source root. These outputs get
# their relief baked in, because their colour maps are nearly flat on their own.
RELIEF: dict[str, tuple[str, str | None]] = {
    "terrain/forest.webp": ("acg/Moss002_2K-JPG/Moss002_2K-JPG_NormalGL.jpg",
                            "acg/Moss002_2K-JPG/Moss002_2K-JPG_AmbientOcclusion.jpg"),
    "terrain/pasture.webp": ("acg/Grass004_2K-JPG/Grass004_2K-JPG_NormalGL.jpg", None),
    "terrain/fields.webp": ("ph/reed_roof_04_nor_gl_2k.jpg", "ph/reed_roof_04_ao_2k.jpg"),
    "terrain/hills.webp": ("ph/red_laterite_soil_stones_nor_gl_2k.jpg", "ph/red_laterite_soil_stones_ao_2k.jpg"),
    "terrain/mountains.webp": ("ph/aerial_rocks_02_nor_gl_2k.jpg", "ph/aerial_rocks_02_ao_2k.jpg"),
    "terrain/desert.webp": ("ph/aerial_beach_01_nor_gl_2k.jpg", "ph/aerial_beach_01_ao_2k.jpg"),
    "board/port-planks.webp": ("ph/old_planks_02_nor_gl_2k.jpg", "ph/old_planks_02_ao_2k.jpg"),
    "board/port-rope.webp": ("acg/Rope001_2K-JPG/Rope001_2K-JPG_NormalGL.jpg", None),
    "board/dice-ivory.webp": ("acg/Ivory002A_2K-JPG/Ivory002A_2K-JPG_NormalGL.jpg", None),
    "ui/wood-walnut.webp": ("ph/black_walnut_veneer_01_nor_gl_2k.jpg", "ph/black_walnut_veneer_01_ao_2k.jpg"),
    "ui/leather-brown.webp": ("ph/brown_leather_nor_gl_2k.jpg", "ph/brown_leather_ao_2k.jpg"),
    "ui/paper-parchment.webp": ("acg/Paper005_2K-JPG/Paper005_2K-JPG_NormalGL.jpg", None),
    "ui/brass-rough.webp": ("acg/Metal048C_2K-JPG/Metal048C_2K-JPG_NormalGL.jpg", None),
}

# name -> (source path relative to src_root, crop (l, t, r, b) as fractions or None, (w, h), quality)
SPEC: dict[str, tuple[str, tuple[float, float, float, float] | None, tuple[int, int], int]] = {
    "terrain/forest.webp": ("acg/Moss002_2K-JPG/Moss002_2K-JPG_Color.jpg", None, (1024, 1024), 80),
    "terrain/pasture.webp": ("acg/Grass004_2K-JPG/Grass004_2K-JPG_Color.jpg", None, (1024, 1024), 80),
    "terrain/fields.webp": ("ph/reed_roof_04_diff_2k.jpg", None, (1024, 1024), 80),
    "terrain/hills.webp": ("ph/red_laterite_soil_stones_diff_2k.jpg", None, (1024, 1024), 80),
    "terrain/mountains.webp": ("ph/aerial_rocks_02_diff_2k.jpg", None, (1024, 1024), 80),
    "terrain/desert.webp": ("ph/aerial_beach_01_diff_2k.jpg", None, (1024, 1024), 82),
    "board/sea-open.webp": ("commons/Palm-fringed_beach_%28Unsplash%29.jpg", (0.0, 0.70, 1.0, 1.0), (2048, 1092), 78),
    "board/sea-shallow.webp": ("commons/Black_sea_water_near_Fiolent_2009_G1.jpg", (0.125, 0.0, 0.875, 1.0),
                               (1024, 1024), 78),
    "board/port-planks.webp": ("ph/old_planks_02_diff_2k.jpg", None, (512, 512), 80),
    "board/port-rope.webp": ("acg/Rope001_2K-JPG/Rope001_2K-JPG_Color.jpg", None, (512, 512), 80),
    "board/dice-ivory.webp": ("acg/Ivory002A_2K-JPG/Ivory002A_2K-JPG_Color.jpg", None, (512, 512), 85),
    "cards/lumber.webp": ("commons/Log_pile_%28Unsplash%29.jpg", (0.2, 0.0, 0.8, 1.0), (640, 800), 80),
    "cards/brick.webp": ("commons/Bricks_storage.JPG", (0.2665, 0.19, 0.7333, 0.9333), (640, 800), 80),
    "cards/wool.webp": ("commons/Sheep_on_Pasture_in_Voigtland%2C_Germany.jpg", (0.48, 0.45, 0.81, 1.0),
                        (640, 800), 80),
    "cards/grain.webp": ("commons/Ripe_wheat_ears.jpg", (0.2, 0.0, 0.8, 1.0), (640, 800), 80),
    "cards/ore.webp": ("commons/Nanisivik_Ore.jpg", (0.30, 0.08, 0.72, 0.82), (640, 800), 82),
    "ui/wood-walnut.webp": ("ph/black_walnut_veneer_01_diff_2k.jpg", None, (512, 512), 80),
    "ui/leather-brown.webp": ("ph/brown_leather_diff_2k.jpg", None, (512, 512), 80),
    "ui/paper-parchment.webp": ("acg/Paper005_2K-JPG/Paper005_2K-JPG_Color.jpg", None, (512, 512), 80),
    "ui/brass-rough.webp": ("acg/Metal048C_2K-JPG/Metal048C_2K-JPG_Color.jpg", None, (512, 512), 82),
    "backdrop/sky-day.webp": ("ph/kloofendal_43d_clear_puresky_tonemapped.jpg", (0.30, 0.05, 0.80, 0.50),
                              (2048, 922), 78),
    "backdrop/sky-dusk.webp": ("ph/qwantani_dusk_2_puresky_tonemapped.jpg", (0.25, 0.10, 0.75, 0.55), (2048, 922), 78),
}

# output name -> per-channel (r, g, b) gain and overall brightness. Pulls terrains apart in hue so each reads at a
# glance next to its neighbours (golden fields vs grey mountains, warm sand vs cold rock, terracotta hills).
GRADE: dict[str, tuple[tuple[float, float, float], float]] = {
    "terrain/fields.webp": ((1.30, 1.08, 0.55), 1.25),
    "terrain/desert.webp": ((1.18, 1.02, 0.78), 1.12),
    "terrain/hills.webp": ((1.25, 0.88, 0.70), 1.20),
    "terrain/mountains.webp": ((0.94, 0.98, 1.06), 1.05),
}


def grade(im: Image.Image, gain: tuple[float, float, float], brightness: float) -> Image.Image:
    """Apply a per-channel gain and a brightness factor."""
    rgb = np.asarray(im, dtype=np.float32) * np.array(gain, dtype=np.float32) * brightness
    return Image.fromarray(np.clip(rgb + 0.5, 0, 255).astype(np.uint8))


def crop_frac(im: Image.Image, box: tuple[float, float, float, float] | None) -> Image.Image:
    """Crop by fractional box; None keeps the whole image."""
    if box is None:
        return im
    w, h = im.size
    return im.crop((round(box[0] * w), round(box[1] * h), round(box[2] * w), round(box[3] * h)))


def fit(im: Image.Image, size: tuple[int, int]) -> Image.Image:
    """Center-crop to the target aspect ratio, then resize with Lanczos."""
    tw, th = size
    w, h = im.size
    if w / h > tw / th:
        nw = round(h * tw / th)
        im = im.crop(((w - nw) // 2, 0, (w - nw) // 2 + nw, h))
    else:
        nh = round(w * th / tw)
        im = im.crop((0, (h - nh) // 2, w, (h - nh) // 2 + nh))
    return im.resize(size, Image.LANCZOS)


def bake_relief(color: Image.Image, normal: Image.Image, ao: Image.Image | None) -> Image.Image:
    """Light the colour map with its own normal map (and AO), so a flat 2D renderer still shows relief."""
    rgb = np.asarray(color, dtype=np.float32) / 255.0
    n = np.asarray(normal.convert("RGB").resize(color.size), dtype=np.float32) / 127.5 - 1.0
    n /= np.linalg.norm(n, axis=2, keepdims=True) + 1e-6
    shade = np.clip(n @ LIGHT, 0.0, 1.0) / LIGHT[2]  # 1.0 where the surface is flat
    if ao is not None:
        shade *= np.sqrt(np.asarray(ao.convert("L").resize(color.size), dtype=np.float32) / 255.0)
    out = np.clip(rgb * shade[..., None], 0.0, 1.0)
    return Image.fromarray((out * 255.0 + 0.5).astype(np.uint8))


def token_disc(src: Path, out: Path) -> None:
    """Combine the TreeEnd005 color and opacity maps into a transparent wooden disc."""
    color = Image.open(src / "TreeEnd005_2K-JPG_Color.jpg").convert("RGB")
    alpha = Image.open(src / "TreeEnd005_2K-JPG_Opacity.jpg").convert("L")
    rgba = color.copy()
    rgba.putalpha(alpha)
    bbox = alpha.point(lambda v: 255 if v > 16 else 0).getbbox()
    rgba = rgba.crop(bbox)
    side = max(rgba.size)
    canvas = Image.new("RGBA", (side, side), (0, 0, 0, 0))
    canvas.paste(rgba, ((side - rgba.width) // 2, (side - rgba.height) // 2))
    canvas.resize((512, 512), Image.LANCZOS).save(out, "WEBP", quality=85, method=6)


def main(src_root: Path, out_root: Path) -> None:
    for name, (rel, box, size, q) in SPEC.items():
        path = src_root / rel
        if not path.exists():
            print("missing source, skipped:", name, rel)
            continue
        out = out_root / name
        out.parent.mkdir(parents=True, exist_ok=True)
        im = Image.open(path).convert("RGB")
        if name in RELIEF:
            nrm, ao = RELIEF[name]
            im = bake_relief(im, Image.open(src_root / nrm), Image.open(src_root / ao) if ao else None)
        if name in GRADE:
            im = grade(im, *GRADE[name])
        fit(crop_frac(im, box), size).save(out, "WEBP", quality=q, method=6)
        print(f"{out.stat().st_size / 1024:7.1f} KB  {name}")
    out = out_root / "board/token-wood.webp"
    token_disc(src_root / "acg/TreeEnd005_2K-JPG", out)
    print(f"{out.stat().st_size / 1024:7.1f} KB  board/token-wood.webp")


if __name__ == "__main__":
    main(Path(sys.argv[1]), Path(sys.argv[2]))
