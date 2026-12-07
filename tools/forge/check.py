#!/usr/bin/env python3
"""check.py <frames dir> [--fps 30] [--loop] [--region x0,y0,x1,y1 (for detail only)] [--sheet out.png]

Numbers for what a still picture cannot show, plus a contact sheet to look at.
  flashes   the most light-dark-light swings any large part of the picture makes
            in one second (more than 3 can trigger seizures: WCAG 2.3.1)
  seam      for a loop, how much the last frame differs from the first, against
            a normal step between frames (1 is seamless, above 1.5 shows)
  blown     share of the picture burnt out to pure white
  detail    share of the picture that holds fine structure (edges a soft blob lacks)
  motion    average change from one frame to the next
"""
import sys, glob, json, argparse
import numpy as np
from PIL import Image

ap = argparse.ArgumentParser()
ap.add_argument('src'); ap.add_argument('--fps', type=float, default=30); ap.add_argument('--loop', action='store_true')
ap.add_argument('--region', default=''); ap.add_argument('--sheet', default=''); ap.add_argument('--cols', type=int, default=6)
a = ap.parse_args()
files = sorted(glob.glob(a.src + '/f*.png'))
if not files: sys.exit('no frames in ' + a.src)

def lin(u8):
    c = u8.astype(np.float32) / 255.0
    return np.where(c <= 0.04045, c / 12.92, ((c + 0.055) / 1.055) ** 2.4)

frames = []
for f in files:
    frames.append(np.asarray(Image.open(f).convert('RGB')))
Y = [lin(f) @ np.array([0.2126, 0.7152, 0.0722], dtype=np.float32) for f in frames]
h, w = Y[0].shape

# Flashes: each quarter of the picture is a large enough area to count.
tiles = []
for y in Y:
    tiles.append([y[r * h // 2:(r + 1) * h // 2, c * w // 2:(c + 1) * w // 2].mean() for r in range(2) for c in range(2)] + [y.mean()])
tiles = np.array(tiles)
worst = 0
for k in range(tiles.shape[1]):
    s = tiles[:, k]; swings = []; ref = s[0]; direction = 0
    for i in range(1, len(s)):
        d = s[i] - ref
        if abs(d) >= 0.1 and min(s[i], ref) < 0.8:
            nd = 1 if d > 0 else -1
            if nd != direction: swings.append(i); direction = nd
            ref = s[i]
        elif (direction >= 0 and s[i] > ref) or (direction <= 0 and s[i] < ref): ref = s[i]
    win = int(round(a.fps))
    for i in range(len(swings)):
        n = sum(1 for j in swings if swings[i] <= j < swings[i] + win)
        worst = max(worst, n // 2)

diffs = [float(np.abs(Y[i + 1] - Y[i]).mean()) for i in range(len(Y) - 1)]
seam = None
if a.loop and diffs:
    seam = float(np.abs(Y[-1] - Y[0]).mean()) / (float(np.median(diffs)) + 1e-9)

blown = float(np.mean([(f.min(axis=2) >= 250).mean() for f in frames]))
# Detail: 8-pixel blocks whose brightness varies inside them, in display values.
det = []
for f in frames[::max(1, len(frames) // 12)]:
    if a.region:
        x0, y0, x1, y1 = [float(v) for v in a.region.split(',')]
        f = f[int(y0 * f.shape[0]):int(y1 * f.shape[0]), int(x0 * f.shape[1]):int(x1 * f.shape[1])]
    g = f.astype(np.float32).mean(axis=2); hh, ww = (g.shape[0] // 8) * 8, (g.shape[1] // 8) * 8
    b = g[:hh, :ww].reshape(hh // 8, 8, ww // 8, 8).transpose(0, 2, 1, 3).reshape(hh // 8, ww // 8, 64)
    det.append(float((b.std(axis=2) > 6).mean()))
out = {'frames': len(files), 'flashes_per_second': worst, 'flash_ok': worst <= 3, 'seam': None if seam is None else round(seam, 2),
       'blown': round(blown, 4), 'detail': round(float(np.mean(det)), 3), 'motion': round(float(np.mean(diffs)) * 1000, 2) if diffs else 0,
       'mean_light': round(float(np.mean([y.mean() for y in Y])), 4)}
if a.sheet:
    pick = [files[int(i)] for i in np.linspace(0, len(files) - 1, min(len(files), a.cols * 2))]
    th = [Image.open(f).convert('RGB') for f in pick]; tw = 320; tht = int(th[0].height * tw / th[0].width)
    sheet = Image.new('RGB', (tw * a.cols, tht * -(-len(th) // a.cols)))
    for i, im in enumerate(th): sheet.paste(im.resize((tw, tht), Image.LANCZOS), ((i % a.cols) * tw, (i // a.cols) * tht))
    sheet.save(a.sheet); out['sheet'] = a.sheet
print(json.dumps(out))
