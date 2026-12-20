// Copied unchanged from the Chronicle Sync Foundry module (scripts/_condition-looks-draw.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * How a Draw Steel condition looks on a token, drawn with the 2D canvas so
 * it runs on every client and needs no Foundry: a real cut and blood for
 * bleeding, drawn stars for dazed, a clock for slowed, one of four looks for
 * restrained (_restrained-looks.mjs), and for frightened a shadow stretched away from the source of
 * the fear with a shiver. Signed as "Your mix" on the condition looks card.
 * Weakened drains the token's colour (tokenDrain) with grey motes falling
 * off it, the option Key Maker picked on the restrained and weakened card.
 *
 * Everything is drawn in a token of radius R (34) round (x, y); the caller
 * scales the context to the real token. Time comes only from the frame
 * (`t`, `age`, `lt`), so a held frame stays held and a test can step it.
 */

import { drawRestrained } from './_restrained-looks.js';

export const R = 34;

/** The conditions that have a look, with their colour. */
export const LOOK_COLOURS = {
  bleeding: '#d0303a',
  dazed: '#f2c14e',
  slowed: '#6cc4ee',
  restrained: '#c89150',
  frightened: '#a08cf0',
  weakened: '#9aa3c4',
};

export const clamp = (x, a = 0, b = 1) => (x < a ? a : x > b ? b : x);
export const eo = (x) => 1 - Math.pow(1 - clamp(x), 3);
export const eio = (x) => { x = clamp(x); return x < 0.5 ? 4 * x * x * x : 1 - Math.pow(-2 * x + 2, 3) / 2; };
const ei = (x) => Math.pow(clamp(x), 3);
const back = (x) => { x = clamp(x); const c = 1.7; return 1 + (c + 1) * Math.pow(x - 1, 3) + c * Math.pow(x - 1, 2); };
const mix = (a, b, k) => a + (b - a) * k;

/** A repeatable sequence of chances, so the same frame draws the same way. */
export function rng(seed) {
  let s = seed >>> 0;
  return () => {
    s += 0x6D2B79F5; let t = s;
    t = Math.imul(t ^ t >>> 15, t | 1); t ^= t + Math.imul(t ^ t >>> 7, t | 61);
    return ((t ^ t >>> 14) >>> 0) / 4294967296;
  };
}

function rgba(hex, a) { const n = parseInt(hex.slice(1), 16); return `rgba(${n >> 16},${n >> 8 & 255},${n & 255},${a})`; }
function glow(c, col, b) { c.shadowColor = col; c.shadowBlur = b; }

function star4(c, x, y, s, rot) {
  c.save(); c.translate(x, y); c.rotate(rot || 0); c.beginPath();
  for (let i = 0; i < 8; i++) { const a = i * Math.PI / 4, rr = i % 2 ? s * 0.32 : s; c.lineTo(Math.cos(a) * rr, Math.sin(a) * rr); }
  c.closePath(); c.fill(); c.restore();
}

/** The cut: a thin dark slash with a bruised lip, tapered both ends, and runs of blood creeping down. */
function gash(c, k, close, age) {
  const x0 = -R * 0.62, y0 = R * 0.02, x1 = -R * 0.02, y1 = R * 0.5, cx = -R * 0.26, cy = R * 0.12;
  const at = (u) => { const v = 1 - u; return [v * v * x0 + 2 * v * u * cx + u * u * x1, v * v * y0 + 2 * v * u * cy + u * u * y1]; };
  const n = 24, open = 1 - close;
  // Each layer is one filled outline, so overlapping strokes never build up.
  for (const [width, colour] of [[3.4, 'rgba(150,40,44,.28)'], [1.7, '#2c0306'], [0.7, '#0d0001']]) {
    const left = [], right = [];
    for (let i = 0; i <= n; i++) {
      const u = i / n * k, q = at(u), q2 = at(Math.min(k, u + 0.01)), q1 = at(Math.max(0, u - 0.01));
      const dx = q2[0] - q1[0], dy = q2[1] - q1[1], d = Math.hypot(dx, dy) || 1;
      const w = width / 2 * Math.pow(Math.sin(i / n * Math.PI), 0.6) * open;
      left.push([q[0] - dy / d * w, q[1] + dx / d * w]); right.push([q[0] + dy / d * w, q[1] - dx / d * w]);
    }
    c.fillStyle = colour; c.beginPath();
    left.concat(right.reverse()).forEach((q, i) => (i ? c.lineTo(q[0], q[1]) : c.moveTo(q[0], q[1])));
    c.closePath(); c.fill();
  }
  c.strokeStyle = `rgba(255,190,180,${0.5 * open})`; c.lineWidth = 0.7; c.beginPath();
  for (let j = 2; j < n - 2; j++) { const q = at(j / n * k); if (j === 2) c.moveTo(q[0] - 0.8, q[1] - 1.8); else c.lineTo(q[0] - 0.8, q[1] - 1.8); }
  c.stroke();
  [0.3, 0.55, 0.8].forEach((u, i) => {
    if (u > k) return;
    const q = at(u), len = Math.min(1, Math.max(0, age - 0.3 - i * 0.5) / 4) * (8 + i * 4) * open;
    if (len <= 0) return;
    const gr = c.createLinearGradient(0, q[1], 0, q[1] + len);
    gr.addColorStop(0, 'rgba(110,8,14,.9)'); gr.addColorStop(1, 'rgba(110,8,14,.2)');
    c.strokeStyle = gr; c.lineWidth = 1.3; c.beginPath(); c.moveTo(q[0], q[1]); c.quadraticCurveTo(q[0] + 1, q[1] + len * 0.5, q[0] - 0.5, q[1] + len); c.stroke();
  });
}

function drop(c, x, y, s) {
  const gr = c.createRadialGradient(x - s * 0.4, y - s * 0.4, 0.2, x, y, s * 1.6);
  gr.addColorStop(0, '#ff9a9a'); gr.addColorStop(0.35, '#b0121c'); gr.addColorStop(1, '#5a0408');
  c.fillStyle = gr; c.beginPath(); c.moveTo(x, y - s * 2.4); c.quadraticCurveTo(x + s * 1.2, y, x, y + s * 1.1); c.quadraticCurveTo(x - s * 1.2, y, x, y - s * 2.4); c.fill();
}

/**
 * Each look: how long it arrives (`arrive`) and leaves (`leave`), and what it
 * draws under the token (`ground`), on the token's picture (`tint`, clipped
 * to its circle) and over it (`over`). `p` is one frame of one condition:
 * a and l are how far it has arrived and left (0..1), `end` is 'save' (it
 * breaks off) or 'time' (it fades), `lt` is the lasting time, which stops
 * when nobody is at the screen, and ux, uy point away from the source.
 */
export const LOOKS = {
  bleeding: { arrive: 0.45, leave: 1.2,
    ground(c, p) {
      const grow = Math.min(1, 0.35 + p.age / 14), rx = R * 0.75 * grow, ry = R * 0.42 * grow, x = -6, y = R * 0.72;
      c.globalAlpha *= 1 - p.l;
      const gr = c.createRadialGradient(x, y, 1, x, y, rx);
      gr.addColorStop(0, 'rgba(92,8,14,.85)'); gr.addColorStop(0.7, 'rgba(110,12,18,.7)'); gr.addColorStop(1, 'rgba(110,12,18,0)');
      c.fillStyle = gr; c.beginPath(); c.ellipse(x, y, rx, ry, 0, 0, 7); c.fill();
      c.fillStyle = 'rgba(255,190,190,.25)'; c.beginPath(); c.ellipse(x - rx * 0.3, y - ry * 0.3, rx * 0.25, ry * 0.15, -0.3, 0, 7); c.fill();
    },
    tint(c, p) {
      const close = p.end === 'save' ? eo(p.l) : 0, fade = p.end === 'time' ? p.l : 0;
      c.globalAlpha *= 1 - fade * 0.8;
      gash(c, eo(p.a), close * 0.85, p.still ? 4 : p.age);
      const beat = p.still ? 0.3 : Math.pow(Math.max(0, Math.sin(p.lt * 4)), 6);
      const gr = c.createRadialGradient(-R * 0.3, R * 0.35, 2, -R * 0.3, R * 0.35, R * 0.9);
      gr.addColorStop(0, `rgba(150,10,20,${(0.22 + beat * 0.12) * (1 - close)})`); gr.addColorStop(1, 'rgba(150,10,20,0)');
      c.fillStyle = gr; c.fillRect(-R, -R, R * 2, R * 2);
    },
    over(c, p) {
      if (p.still || p.l > 0 || p.a < 1) return;
      const r0 = rng(p.seed), base = c.globalAlpha;
      for (let i = 0; i < 2; i++) {
        const per = 1.5 + r0() * 0.8, k = ((p.lt + i * 0.9) % per) / per;
        c.globalAlpha = base * (k < 0.9 ? 1 : (1 - k) * 10);
        drop(c, -R * (0.18 - i * 0.12), R * 0.78 + ei(k) * 22, 2.4);
      }
    } },
  dazed: { arrive: 0.7, leave: 0.8,
    over(c, p) {
      const n = 3, spin = p.lt * 1.7, fly = p.end === 'save' ? eo(p.l) : 0, fall = p.end === 'time' ? eio(p.l) : 0;
      const rx = R * (0.92 + fly * 1.4) * eo(p.a), ry = R * 0.3 * eo(p.a), cy = -R * 1.02 + fall * R * 0.5;
      c.globalAlpha *= 1 - (p.end === 'save' ? fly : fall);
      if (p.a < 1) { c.strokeStyle = rgba(LOOK_COLOURS.dazed, (1 - p.a) * 0.9); c.lineWidth = 2; c.beginPath(); c.ellipse(0, cy, R * (0.4 + p.a * 1.1), R * 0.36 * (0.4 + p.a * 1.1), 0, 0, 7); c.stroke(); }
      for (let i = 0; i < n; i++) {
        const ang = spin * (1 - fall * 0.8) + i * Math.PI * 2 / n + (1 - eo(p.a)) * 3, z = Math.sin(ang);
        const x = Math.cos(ang) * rx, y = cy + z * ry, s = (6.5 + z * 1.8) * back(p.a);
        c.save(); c.globalAlpha *= 0.62 + z * 0.38; glow(c, LOOK_COLOURS.dazed, 10); c.fillStyle = LOOK_COLOURS.dazed; star4(c, x, y, s, ang * 0.6);
        c.shadowBlur = 0; c.fillStyle = '#fff8e0'; star4(c, x, y, s * 0.45, ang * 0.6); c.restore();
      }
    } },
  slowed: { arrive: 0.9, leave: 0.8,
    over(c, p) {
      const shat = p.end === 'save' ? eo(p.l) : 0, fade = p.end === 'time' ? p.l : 0, n = 12, base = c.globalAlpha;
      c.lineCap = 'round'; c.strokeStyle = LOOK_COLOURS.slowed; glow(c, rgba(LOOK_COLOURS.slowed, 0.7), 5);
      const hand = Math.floor(p.lt / 1.1) % n;
      for (let i = 0; i < n; i++) {
        const shown = clamp(p.a * n * 1.1 - i); if (shown <= 0) continue;
        const a = -Math.PI / 2 + i * Math.PI * 2 / n, r0 = R + 6 + shat * 18, r1 = r0 + (i % 3 ? 5 : 9), lit = i === hand && !p.still;
        c.globalAlpha = base * shown * (1 - shat) * (1 - fade) * (lit ? 1 : 0.55);
        c.lineWidth = lit ? 3 : 2;
        c.beginPath(); c.moveTo(Math.cos(a) * r0, Math.sin(a) * r0); c.lineTo(Math.cos(a) * r1, Math.sin(a) * r1); c.stroke();
      }
      c.shadowBlur = 0;
      for (let j = 0; j < 2; j++) {
        const k = ((p.lt / 3.2) + j / 2) % 1;
        c.globalAlpha = base * Math.sin(k * Math.PI) * 0.55 * eo(p.a) * (1 - shat) * (1 - fade);
        c.lineWidth = 1.5; c.beginPath(); c.arc(0, 0, R + 26 - k * 20, 0, 7); c.stroke();
      }
    } },
  restrained: { arrive: 1, leave: 0.9,
    over(c, p) { drawRestrained(c, p, R, LOOK_COLOURS.restrained); } },
  frightened: { arrive: 0.8, leave: 0.7,
    ground(c, p) {
      const k = p.l > 0 ? (p.end === 'save' ? 1 - eo(p.l) : 1 - p.l) : eo(p.a);
      const len = (22 + (p.still ? 0 : Math.sin(p.lt * 1.7) * 3)) * k, ang = Math.atan2(p.uy, p.ux);
      c.save(); c.translate(p.ux * (len + 10), p.uy * (len + 10) + 6); c.rotate(ang); c.scale(1.9, 0.8);
      let gr = c.createRadialGradient(0, 0, 4, 0, 0, R * 1.2);
      gr.addColorStop(0, `rgba(40,16,80,${0.5 * k})`); gr.addColorStop(1, 'rgba(40,16,80,0)');
      c.fillStyle = gr; c.beginPath(); c.arc(0, 0, R * 1.2, 0, 7); c.fill(); c.restore();
      c.save(); c.translate(p.ux * len, p.uy * len + 8); c.rotate(ang); c.scale(1 + 0.9 * k, 1 - 0.2 * k);
      gr = c.createRadialGradient(0, 0, R * 0.2, 0, 0, R * 1.15);
      gr.addColorStop(0, `rgba(0,0,0,${0.5 * (1 + 0.3 * k) * k})`); gr.addColorStop(1, 'rgba(0,0,0,0)');
      c.fillStyle = gr; c.beginPath(); c.arc(0, 0, R * 1.15, 0, 7); c.fill(); c.restore();
      // A faint thread towards the source, fading out before the edge of the drawing.
      c.save(); c.globalAlpha *= 0.55 * k; c.strokeStyle = LOOK_COLOURS.frightened; c.lineWidth = 1.5;
      c.setLineDash([2, 6]); c.lineDashOffset = p.lt * 10;
      const g2 = c.createLinearGradient(-p.ux * R, -p.uy * R, -p.ux * R * 2.8, -p.uy * R * 2.8);
      g2.addColorStop(0, LOOK_COLOURS.frightened); g2.addColorStop(1, 'rgba(160,140,240,0)'); c.strokeStyle = g2;
      c.beginPath(); c.moveTo(-p.ux * R, -p.uy * R); c.lineTo(-p.ux * R * 2.8, -p.uy * R * 2.8); c.stroke(); c.restore();
    } },
  weakened: { arrive: 1, leave: 0.9,
    // The drain itself is on the token's picture (tokenDrain); here grey motes drift down off it like strength leaking away.
    over(c, p) {
      if (p.still) return;
      const R0 = rng(77), k = p.l > 0 ? 1 - p.l : eo(p.a);
      for (let i = 0; i < 14; i++) {
        const u = (p.lt * 0.22 + R0()) % 1, a = R0() * Math.PI - Math.PI, rr = 2 + R0() * 2.5;
        const x = Math.cos(a) * R * (0.5 + R0() * 0.45), y = R * 0.1 + u * R * 1.4, al = 0.7 * Math.sin(u * Math.PI) * k;
        const g = c.createRadialGradient(x, y, 0, x, y, rr);
        g.addColorStop(0, rgba('#b9bdc9', al)); g.addColorStop(1, rgba('#b9bdc9', 0));
        c.fillStyle = g; c.beginPath(); c.arc(x, y, rr, 0, 7); c.fill();
      }
    } },
};

/** How drained a weakened token is, 0..1: it fades in on arrival and back out as it leaves, by a save or by time. */
export function tokenDrain(p) {
  if (!p || p.k !== 'weakened') return 0;
  return (p.l > 0 ? 1 - p.l : eo(p.a)) * p.alpha;
}

/** How far the token itself moves this frame: frightened recoils on arrival and shivers now and then. */
export function tokenOffset(p) {
  if (p.k !== 'frightened' || p.still) return { x: 0, y: 0 };
  const rec = p.age < 0.6 ? Math.sin(clamp(p.age / 0.6) * Math.PI) * 7 : 0;
  const sh = p.l === 0 && p.lt % 2.6 > 2.25 ? Math.sin(p.lt * 90) * 1.8 : 0;
  return { x: p.ux * rec - p.uy * sh, y: p.uy * rec + p.ux * sh };
}

/** Half the width of the drawing round a token, in look units: room for the stars, the clock and the stretched shadow. */
export const HALF = R * 3;

/**
 * Draw one token's conditions. `frames` are the conditions' frames, in a
 * fixed order. Ground goes first, the token's circle is then cleared so
 * the ground sits under the token, then the cut, then what goes over.
 */
export function drawConditions(c, frames) {
  // A frame may carry another look for its condition (`p.look`, from
  // _condition-variants.mjs); each part it has replaces the condition's own.
  const part = (p, n) => p.look?.[n] ?? LOOKS[p.k]?.[n];
  for (const p of frames) { const f = part(p, 'ground'); if (f) { c.save(); c.globalAlpha = p.alpha; f(c, p); c.restore(); } }
  c.save(); c.globalCompositeOperation = 'destination-out'; c.beginPath(); c.arc(0, 0, R * 0.98, 0, 7); c.fill(); c.restore();
  for (const p of frames) {
    const f = part(p, 'tint');
    if (!f) continue;
    c.save(); c.globalAlpha = p.alpha; c.beginPath(); c.arc(0, 0, R * 0.98, 0, 7); c.clip(); f(c, p); c.restore();
  }
  for (const p of frames) { const f = part(p, 'over'); if (f) { c.save(); c.globalAlpha = p.alpha; f(c, p); c.restore(); } }
}
