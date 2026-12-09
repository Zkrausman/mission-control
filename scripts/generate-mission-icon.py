#!/usr/bin/env python3
"""Convert an explicitly supplied square, owner-approved logo into app icons.

No cropping, padding, recoloring, redrawing, masking or network access.
Pillow is an optional local asset-generation dependency, not a runtime one.
The original artwork remains with its owner, outside the repository.
"""
import argparse
from io import BytesIO
from pathlib import Path
from PIL import Image

ROOT = Path(__file__).resolve().parents[1]


def generate(source: Path):
    with Image.open(source) as original:
        if original.mode != "RGB" or original.width != original.height or original.width < 512:
            raise ValueError("Expected square RGB source at least 512px wide")
        original.load()
        images = {size: original.resize((size, size), Image.Resampling.LANCZOS)
                  for size in (16, 32, 48, 180, 192, 512)}
    outputs = {}
    for size, name in ((192, "icon-192.png"), (512, "icon-512.png"), (180, "apple-touch-icon.png")):
        buf = BytesIO()
        images[size].save(buf, format="PNG", optimize=True)
        outputs[name] = buf.getvalue()
    ico = BytesIO()
    images[48].save(ico, format="ICO", sizes=[(16, 16), (32, 32), (48, 48)],
                    append_images=[images[16], images[32]])
    outputs["favicon.ico"] = ico.getvalue()
    # Verify each representation is exactly the direct proportional resize.
    for name, size in (("icon-192.png", 192), ("icon-512.png", 512), ("apple-touch-icon.png", 180)):
        with Image.open(BytesIO(outputs[name])) as im:
            assert im.convert("RGB").tobytes() == images[size].tobytes()
    with Image.open(BytesIO(outputs["favicon.ico"])) as icon:
        for size in (16, 32, 48):
            assert icon.ico.getimage((size, size)).convert("RGB").tobytes() == images[size].tobytes()
    root = ROOT / "internal/dashboard/static"
    preview = ROOT / "frontend/public/preview-icons"
    for name, data in outputs.items():
        (preview / name).write_bytes(data)
        (root / ("favicon.ico" if name == "favicon.ico" else f"icons/{name}")).write_bytes(data)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path)
    generate(parser.parse_args().source)
