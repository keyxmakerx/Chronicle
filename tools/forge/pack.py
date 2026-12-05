#!/usr/bin/env python3
"""pack.py <frames dir> <out base> --keep 36 --fade 12 --cols 6 --cell 256

Turns baked raw frames (left half heat and smoke, right half movement) into
one looping plate: the tail is cross-faded into the head so the last frame
flows into the first, every frame is shrunk from its fine bake, and all are
laid in a grid. Writes <out>.png, <out>.webp and <out>.json.
"""
import sys, json, glob, argparse
import numpy as np
from PIL import Image

ap = argparse.ArgumentParser()
ap.add_argument('src'); ap.add_argument('out')
ap.add_argument('--keep', type=int, default=36); ap.add_argument('--fade', type=int, default=12)
ap.add_argument('--cols', type=int, default=6); ap.add_argument('--cell', type=int, default=256)
ap.add_argument('--fps', type=float, default=15); ap.add_argument('--quality', type=int, default=88)
a = ap.parse_args()

files = sorted(glob.glob(a.src + '/f*.png'))
need = a.keep + a.fade
if len(files) < need: sys.exit('need %d frames, found %d' % (need, len(files)))
fr = [np.asarray(Image.open(f).convert('RGB'), dtype=np.float32) for f in files[:need]]
out = []
for i in range(a.keep):
    f = fr[i]
    if i < a.fade:
        k = (i + 0.5) / a.fade
        k = k * k * (3 - 2 * k)
        f = fr[a.keep + i] * (1 - k) + f * k
    out.append(f)
rows = -(-a.keep // a.cols)
h, w = out[0].shape[:2]; half = w // 2
sheet = Image.new('RGB', (a.cols * a.cell * 2, rows * a.cell))
for i, f in enumerate(out):
    im = Image.fromarray(np.clip(f + 0.5, 0, 255).astype(np.uint8))
    x, y = (i % a.cols) * a.cell, (i // a.cols) * a.cell
    sheet.paste(im.crop((0, 0, half, h)).resize((a.cell, a.cell), Image.LANCZOS), (x, y))
    sheet.paste(im.crop((half, 0, w, h)).resize((a.cell, a.cell), Image.LANCZOS), (a.cols * a.cell + x, y))
sheet.save(a.out + '.png', optimize=True)
sheet.save(a.out + '.webp', quality=a.quality, method=6)
json.dump({'frames': a.keep, 'cols': a.cols, 'rows': rows, 'cell': a.cell, 'fps': a.fps, 'move': 8}, open(a.out + '.json', 'w'))
import os
print(json.dumps({'png_kb': os.path.getsize(a.out + '.png') // 1024, 'webp_kb': os.path.getsize(a.out + '.webp') // 1024, 'size': sheet.size}))
