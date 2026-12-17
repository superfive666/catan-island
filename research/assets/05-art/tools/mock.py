"""Compose a mood-board island (19 hexes) from the processed textures, to judge the art direction."""
import math, sys
from pathlib import Path
from PIL import Image, ImageDraw, ImageFilter, ImageFont

def hex_pts(cx: float, cy: float, r: float) -> list[tuple[float, float]]:
    angles = [math.radians(60 * i - 30) for i in range(6)]
    return [(cx + r * math.cos(a), cy + r * math.sin(a)) for a in angles]

def main(art: Path, out: Path) -> None:
    W, H, R = 1600, 900, 92
    sea = Image.open(art / "board/sea-open.webp").convert("RGB").resize((W, H))
    canvas = sea.copy()
    order = ["mountains", "pasture", "forest", "fields", "hills", "pasture", "forest", "fields", "desert", "forest",
             "hills", "fields", "pasture", "mountains", "forest", "fields", "pasture", "hills", "mountains"]
    nums = [10, 2, 9, 12, 6, 4, 10, 9, 0, 11, 3, 8, 8, 3, 4, 5, 5, 6, 11]
    axial = [(q, r) for r in range(-2, 3) for q in range(-2, 3) if abs(q + r) <= 2]
    tex = {k: Image.open(art / f"terrain/{k}.webp").convert("RGB") for k in set(order)}
    token = Image.open(art / "board/token-wood.webp").convert("RGBA").resize((70, 70))
    cx0, cy0 = W / 2, H / 2
    shadow = Image.new("L", (W, H), 0); sd = ImageDraw.Draw(shadow)
    centers = []
    for (q, r) in axial:
        x = cx0 + R * math.sqrt(3) * (q + r / 2); y = cy0 + R * 1.5 * r
        centers.append((x, y)); sd.polygon(hex_pts(x + 10, y + 14, R), fill=150)
    canvas.paste((10, 30, 40), (0, 0), shadow.filter(ImageFilter.GaussianBlur(14)))
    font = ImageFont.truetype("/System/Library/Fonts/Supplemental/Georgia Bold.ttf", 34)
    for (x, y), kind, n in zip(centers, order, nums):
        mask = Image.new("L", (W, H), 0); ImageDraw.Draw(mask).polygon(hex_pts(x, y, R - 3), fill=255)
        t = tex[kind].resize((2 * R + 40, 2 * R + 40))
        layer = Image.new("RGB", (W, H)); layer.paste(t, (int(x - R - 20), int(y - R - 20)))
        canvas.paste(layer, (0, 0), mask)
        ImageDraw.Draw(canvas).line(hex_pts(x, y, R - 3) + [hex_pts(x, y, R - 3)[0]], fill=(236, 220, 180), width=3)
        if n:
            canvas.paste(token, (int(x - 35), int(y - 35)), token)
            col = (150, 20, 20) if n in (6, 8) else (40, 28, 18)
            ImageDraw.Draw(canvas).text((x, y), str(n), font=font, fill=col, anchor="mm")
    canvas.save(out, "WEBP", quality=80, method=6)

if __name__ == "__main__":
    main(Path(sys.argv[1]), Path(sys.argv[2]))
