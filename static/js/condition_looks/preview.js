// preview.js: small living previews of the condition looks, for the Hero
// stage's Effects tab and Customize's Tokens and effects tab. The looks are
// the Foundry module's own drawing (the files beside this one), so what a
// person picks here is what the table sees on the map.
//
// One frame loop serves every preview on the page. Each preview plays the
// look's arrival, then its lasting motion, which rests with MotionRest when
// the person steps away; under Calm the look fades in and holds still, under
// Off it shows still at once. A preview is drawn over a disc: the token's own
// picture when one is given, otherwise a plain round token.

import { R, drawConditions, tokenDrain } from './_condition-looks-draw.js';
import { conditionFrame } from './_condition-looks.js';
import { LOOK_CATALOGUE, VARIANT_LOOKS } from './_condition-variants.js';

/** The conditions that have looks, in the order they are listed. */
export const CONDITIONS = ['bleeding', 'dazed', 'frightened', 'restrained', 'slowed', 'weakened'];

/** What each condition and look is called on screen. */
export const CONDITION_NAMES = {
  bleeding: 'Bleeding', dazed: 'Dazed', frightened: 'Frightened', restrained: 'Restrained', slowed: 'Slowed', weakened: 'Weakened',
};
export const LOOK_NAMES = {
  cut: 'A cut', stars: 'Stars', halo: 'Halo', sand: 'Sand', shadow: 'A shadow', clock: 'A clock', heavy: 'Weights',
  manacles: 'Iron manacles', stone: 'Stone shackles', net: 'A soft net', lines: 'Plain lines', spectral: 'Bound by the caster', drain: 'Drained',
};

/** Every look condition k can show; the first is its own. */
export function looksFor(k) { return (LOOK_CATALOGUE[k] || []).slice(); }

/** The conditions an ability's words cause, by name, in list order. */
export function conditionsIn(text) {
  const t = String(text || '').toLowerCase();
  return CONDITIONS.filter((k) => new RegExp('\\b' + k + '\\b').test(t));
}

function motionLevel() {
  const m = document.documentElement.getAttribute('data-motion');
  if (m === 'off' || (window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)').matches)) return 'off';
  return m === 'calm' ? 'calm' : 'full';
}
const wall = () => performance.now() / 1000;
const rest = () => (window.MotionRest ? window.MotionRest.now() : wall());

const live = new Set();
let raf = 0;

function draw(pv) {
  // Zoomed so the token fills over half the tile; the farthest reaches of a
  // look (a long fear shadow) are cut at the tile's edge.
  const c = pv.ctx, w = pv.canvas.width, u = w / (R * 3.4);
  if (!c || !w) return;
  const motion = motionLevel(), t = wall() - pv.t0;
  const p = conditionFrame(pv.k, { t0: 0, tOff: null, end: 'time' }, t, rest(), motion);
  if (pv.look && pv.look !== looksFor(pv.k)[0]) { p.variant = pv.look; p.look = VARIANT_LOOKS[pv.k] && VARIANT_LOOKS[pv.k][pv.look]; }
  else if (pv.k === 'restrained') p.variant = pv.look || 'manacles';
  c.setTransform(1, 0, 0, 1, 0, 0); c.clearRect(0, 0, w, w);
  c.setTransform(u, 0, 0, u, w / 2, w / 2);
  drawConditions(c, [p]);
  // The token goes under the look: what the look cut out round it shows it.
  const drained = tokenDrain(p);
  c.save();
  c.globalCompositeOperation = 'destination-over';
  if (drained > 0) c.filter = 'grayscale(' + drained.toFixed(2) + ') brightness(' + (1 - drained * 0.3).toFixed(2) + ')';
  const r = R * 0.98;
  c.beginPath(); c.arc(0, 0, r, 0, 7); c.closePath();
  if (pv.img && pv.img.complete && pv.img.naturalWidth) {
    c.save(); c.clip();
    const s = Math.max((r * 2) / pv.img.naturalWidth, (r * 2) / pv.img.naturalHeight);
    c.drawImage(pv.img, -pv.img.naturalWidth * s / 2, -pv.img.naturalHeight * s / 2, pv.img.naturalWidth * s, pv.img.naturalHeight * s);
    c.restore();
  } else {
    const g = c.createRadialGradient(-8, -10, 4, 0, 0, r);
    g.addColorStop(0, pv.disc[0]); g.addColorStop(1, pv.disc[1]);
    c.fillStyle = g; c.fill();
  }
  c.restore();
  pv.moving = motion === 'full' && (p.a < 1 || !(window.MotionRest && window.MotionRest.still && window.MotionRest.still()));
}

function loop() {
  raf = 0;
  let more = false;
  live.forEach((pv) => {
    if (!pv.canvas.isConnected) { live.delete(pv); return; }
    draw(pv);
    if (pv.moving) more = true;
  });
  if (more) raf = requestAnimationFrame(loop);
}
function kick() { if (!raf && live.size) raf = requestAnimationFrame(loop); }
if (window.MotionRest && window.MotionRest.onWake) window.MotionRest.onWake(kick);
new MutationObserver(kick).observe(document.documentElement, { attributes: true, attributeFilter: ['data-motion'] });

/**
 * Show condition k in look `look` on a canvas, playing its arrival. The
 * canvas is sized to its laid-out width at the screen's pixel density.
 * @param {HTMLCanvasElement} canvas
 * @param {string} k
 * @param {string} look
 * @param {{img?: HTMLImageElement, replay?: boolean}} [o]
 * @returns {{set(look: string): void, replay(): void, stop(): void}}
 */
export function preview(canvas, k, look, o = {}) {
  const px = Math.max(24, Math.round((canvas.clientWidth || 88) * Math.min(2, window.devicePixelRatio || 1)));
  canvas.width = canvas.height = px;
  // A plain token is the same slate grey in both themes, as on a map.
  const pv = { canvas, ctx: canvas.getContext('2d'), k, look, img: o.img || null, t0: wall(), moving: true, disc: ['#7a8390', '#2b3038'] };
  live.add(pv); kick();
  if (pv.img && !pv.img.complete) pv.img.addEventListener('load', kick, { once: true });
  return {
    set(v) { pv.look = v; pv.t0 = wall(); kick(); },
    replay() { pv.t0 = wall(); kick(); },
    stop() { live.delete(pv); },
  };
}
