#!/usr/bin/env python3
"""Convert explicitly supplied owner-approved logo artwork into app icons.

Preserve the entire frame with proportional resampling and transparent
letterboxing when needed for square icon formats. No cropping,
recoloring, tracing, redrawing, or network access. Pillow is optional
local asset-generation tooling, not a runtime dependency.
The original reference remains with its owner, outside the repository.
"""
import argparse
from io import BytesIO
from pathlib import Path
from PIL import Image

ROOT = Path(__file__).resolve().parents[1]


def square_icon(original: Image.Image, size: int) -> Image.Image:
    scale = size / max(original.size)
    dims = tuple(max(1, round(n * scale)) for n in original.size)
    resized = original.resize(dims, Image.Resampling.LANCZOS)
    icon = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    icon.paste(resized, ((size - dims[0]) // 2, (size - dims[1]) // 2))
    return icon


def generate(source: Path):
    with Image.open(source) as original:
        if original.mode not in ("RGB", "RGBA") or min(original.size) < 512:
            raise ValueError("Expected RGB/RGBA artwork at least 512px on both axes")
        original.load()
        original = original.convert("RGBA")
        images = {size: square_icon(original, size) for size in (16, 32, 48, 180, 192, 512)}
    outputs = {}
    for size, name in ((192, "icon-192.png"), (512, "icon-512.png"), (180, "apple-touch-icon.png")):
        buf = BytesIO()
        images[size].save(buf, format="PNG", optimize=True)
        outputs[name] = buf.getvalue()
    ico = BytesIO()
    images[48].save(ico, format="ICO", sizes=[(16, 16), (32, 32), (48, 48)],
                    append_images=[images[16], images[32]])
    outputs["favicon.ico"] = ico.getvalue()
    # The transparent full-frame resize and its alpha must survive encoding.
    for name, size in (("icon-192.png", 192), ("icon-512.png", 512), ("apple-touch-icon.png", 180)):
        with Image.open(BytesIO(outputs[name])) as im:
            assert im.convert("RGBA").tobytes() == images[size].tobytes()
    with Image.open(BytesIO(outputs["favicon.ico"])) as icon:
        for size in (16, 32, 48):
            assert icon.ico.getimage((size, size)).convert("RGBA").tobytes() == images[size].tobytes()
    root = ROOT / "internal/dashboard/static"
    preview = ROOT / "frontend/public/preview-icons"
    for name, data in outputs.items():
        (preview / name).write_bytes(data)
        (root / ("favicon.ico" if name == "favicon.ico" else f"icons/{name}")).write_bytes(data)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path)
    generate(parser.parse_args().source)
