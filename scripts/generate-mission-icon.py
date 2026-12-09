#!/usr/bin/env python3
"""Generate the original Mission Control mission-signal identity.

The SVG geometry is the master. Raster variants use the same polygons with
Pillow supersampling; generation is an optional local design task, not a
runtime or Go dependency. No external assets or private data.
"""
from pathlib import Path
from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parents[1]
BASE = (32, 31, 33, 255)     # Relay Carbon surface
BORDER = (72, 71, 73, 255)
SIGNAL = (255, 208, 91, 255) # Relay Carbon accent
RETURN = (242, 243, 237, 255)
# Two angular mission gates connected by an inward vector, plus a single
# return/beacon diamond. The heavy silhouette survives tiny favicons.
GATE = [(116,346),(116,215),(207,124),(256,173),(305,124),(396,215),
        (396,346),(342,346),(342,237),(305,200),(256,249),
        (207,200),(170,237),(170,346)]
BEACON = [(256,280),(289,313),(256,346),(223,313)]
def points(shape, scale):
    return [(256+(x-256)*scale, 256+(y-256)*scale) for x,y in shape]
def data(shape, scale):
    return " ".join(f"{x:g},{y:g}" for x,y in points(shape,scale))
def master():
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" role="img" aria-labelledby="title">
  <title id="title">Mission Control mission-signal mark</title>
  <rect x="5" y="5" width="502" height="502" rx="104" fill="#201f21" stroke="#484749" stroke-width="8"/>
  <polygon points="{data(GATE,1.14)}" fill="#ffd05b"/>
  <polygon points="{data(BEACON,1.14)}" fill="#f2f3ed"/>
</svg>
'''
def render(size, maskable=False):
    scale=4
    factor=size*scale/512
    im=Image.new("RGBA",(size*scale,size*scale),(0,0,0,0))
    d=ImageDraw.Draw(im)
    if maskable:
        d.rectangle((0,0,size*scale-1,size*scale-1),fill=BASE)
    else:
        d.rounded_rectangle((factor*5,factor*5,factor*507,factor*507),
                            radius=factor*104,fill=BASE,outline=BORDER,width=max(1,round(factor*8)))
    glyph_scale=1 if maskable else 1.14
    for shape,color in ((GATE,SIGNAL),(BEACON,RETURN)):
        d.polygon([(x*factor,y*factor) for x,y in points(shape,glyph_scale)],fill=color)
    return im.resize((size,size),Image.Resampling.LANCZOS)
def generate(directory, favicon):
    directory.mkdir(parents=True,exist_ok=True)
    (directory/"mission-control.svg").write_text(master(),encoding="utf-8")
    for size in (192,512):
        render(size).save(directory/f"icon-{size}.png",optimize=True)
        render(size,True).convert("RGB").save(directory/f"icon-{size}-maskable.png",optimize=True)
    render(180,True).convert("RGB").save(directory/"apple-touch-icon.png",optimize=True)
    render(48).save(favicon,format="ICO",sizes=[(16,16),(32,32),(48,48)])
if __name__ == "__main__":
    # Maskable foreground stays entirely within the central 80% safe circle.
    assert all((x-256)**2+(y-256)**2 < (512*.4)**2 for x,y in GATE+BEACON)
    root=ROOT/"internal/dashboard/static"
    preview=ROOT/"frontend/public/preview-icons"
    generate(root/"icons",root/"favicon.ico")
    generate(preview,preview/"favicon.ico")
