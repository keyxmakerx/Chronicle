#!/usr/bin/env python3
"""lit_atlas.py <dir of k-c.png and k-d.png> <out base> item... [--cell 384]

Packs item pictures for the engine's lit sprites: one row of colour (stored
already multiplied by its own coverage, so soft edges do not fringe) over one
row of surface directions. Every item is stood on the same base line, so a
shelf can place them by their feet. Writes <out>.webp and <out>.json.
"""
import sys, json
from PIL import Image
import numpy as np

args = sys.argv[1:]
cell = 384
if '--cell' in args:
    i = args.index('--cell'); cell = int(args[i + 1]); del args[i:i + 2]
src, out, items = args[0], args[1], args[2:]
sheet = np.zeros((cell * 2, cell * len(items), 4), np.uint8)
sheet[cell:, :, :3] = (128, 128, 255); sheet[cell:, :, 3] = 255
meta = []
for n, k in enumerate(items):
    c = Image.open(f'{src}/{k}-c.png').convert('RGBA'); d = Image.open(f'{src}/{k}-d.png').convert('RGBA')
    a = np.asarray(c)[:, :, 3]; ys, xs = np.where(a > 8)
    x0, x1, y0, y1 = xs.min(), xs.max(), ys.min(), ys.max()
    size = c.size[0]; dx = size // 2 - (x0 + x1) // 2; dy = int(size * .97) - y1
    def place(im):
        o = Image.new('RGBA', im.size, (0, 0, 0, 0)); o.paste(im, (dx, dy)); return o.resize((cell, cell), Image.LANCZOS)
    cc = np.asarray(place(c)).astype(np.float32); dd = np.asarray(place(d)).astype(np.float32)
    al = cc[:, :, 3:4] / 255
    cc[:, :, :3] *= al
    # Directions keep their full value under a soft edge; where there is no item they face the viewer.
    da = dd[:, :, 3:4] / 255
    dd[:, :, :3] = dd[:, :, :3] * da + np.array([128, 128, 255], np.float32) * (1 - da); dd[:, :, 3] = 255
    sheet[:cell, n * cell:(n + 1) * cell] = cc.round().astype(np.uint8)
    sheet[cell:, n * cell:(n + 1) * cell] = dd.round().astype(np.uint8)
    meta.append({'item': k, 'width': round((x1 - x0) / size, 3), 'height': round((y1 - y0) / size, 3)})
Image.fromarray(sheet, 'RGBA').save(out + '.webp', quality=90, method=6, exact=True)
json.dump({'cell': cell, 'items': meta}, open(out + '.json', 'w'))
print(out + '.webp', sheet.shape, meta)
