import {createItemScene} from './item-scene.mjs';

const W = 240;
const H = 200;
const display = [100, 100 * H / W];

function surface() {
  const canvas = document.createElement('canvas');
  canvas.width = W;
  canvas.height = H;
  return canvas.getContext('2d');
}

function rounded(g, x, y, width, height, r, fill) {
  g.beginPath();
  g.roundRect(x, y, width, height, r);
  g.fillStyle = fill;
  g.fill();
}

function metal(g, x, y, w, h, fill) {
  const shade = g.createLinearGradient(x, y, x + w, y + h);
  for (const [offset, color] of fill) shade.addColorStop(offset, color);
  return shade;
}

export function fixtureArt() {
  const g = surface();
  const brass = [[0, '#493124'], [.17, '#a67b46'], [.35, '#e2be77'], [.61, '#896138'], [.83, '#52392a'], [1, '#35272a']];
  const color = (x, y, w, h) => metal(g, x, y, w, h, brass);
  for (const x of [48, 177]) {
    rounded(g, x, 45, 15, 117, 5, color(x, 45, 15, 10));
    rounded(g, x + 6, 46, 2, 112, 1, '#ad8658');
  }
  for (const x of [75, 150]) {
    rounded(g, x, 53, 15, 103, 5, color(x, 53, 14, 8));
    rounded(g, x + 4, 57, 1.5, 97, 1, '#d4af67');
  }
  rounded(g, 46, 42, 148, 21, 7, color(48, 42, 90, 16));
  rounded(g, 53, 38, 134, 12, 6, color(61, 38, 25, 10));
  rounded(g, 43, 155, 154, 27, 7, color(51, 155, 123, 28));
  rounded(g, 48, 154, 142, 6, 3, '#ac8757');
  rounded(g, 54, 173, 132, 5, 3, '#342522');
  for (const [x, y] of [[57, 52], [183, 52], [57, 166], [183, 166], [120, 47], [120, 168]]) {
    g.fillStyle = '#ead280'; g.beginPath(); g.arc(x, y, 2.4, 0, Math.PI * 2); g.fill();
    g.fillStyle = '#583d2c'; g.beginPath(); g.arc(x, y + 2.8, 1.7, 0, Math.PI * 2); g.fill();
  }

  const inside = surface();
  rounded(inside, 63, 63, 114, 92, 2, '#fff');
  inside.globalCompositeOperation = 'destination-out';
  for (const x of [75, 150]) rounded(inside, x, 61, 15, 96, 5, '#fff');

  const left = surface();
  const right = surface();
  const cap = surface();
  for (const [receiver, outer, inner] of [[left, 49, 76], [right, 178, 151]]) {
    rounded(receiver, outer, 51, 12, 105, 4, '#fff');
    rounded(receiver, inner, 56, 12, 100, 4, '#fff');
  }
  rounded(cap, 45, 39, 148, 22, 5, '#fff');

  return {
    body: g.canvas, aperture: inside.canvas, display,
    receivers: [
      {mask: left.canvas, normal: [-1, -.12], at: [60, 104]},
      {mask: right.canvas, normal: [1, -.12], at: [180, 104]},
      {mask: cap.canvas, normal: [0, -1], at: [120, 50]},
    ],
  };
}

export function createFixture(art = fixtureArt(), override) {
  return createItemScene(art, override || (frame => {
    const quiet = frame.motion === 'calm';
    const a = quiet ? 1.2 : frame.time * 1.65;
    const x = frame.x + 65 * Math.sin(a);
    const y = frame.y - 29 + 12 * Math.cos(a);
    const phase = (Math.cos(a) + 1) / 2;
    const plane = phase > .67 ? 'rear' : phase < .34 ? 'front' : 'inside';
    const color = frame.tint;
    const k = quiet ? .24 : .52;
    return {
      lights: [{x, y, c: color, k}],
      motes: [{x, y, c: color, k: quiet ? .27 : .96, radius: 14, plane}],
    };
  }));
}
