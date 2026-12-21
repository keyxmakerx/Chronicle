// Copied unchanged from the Chronicle Sync Foundry module (scripts/_condition-variants.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * Which look a condition shows, and the looks beyond each condition's first.
 *
 * A condition's look follows whoever caused it. The order, closest first:
 * the causing creature's or hero's own pick for that ability (a hero's only
 * when the campaign offers that look to players), the campaign's look for
 * the ability, the campaign's look for that kind of ability (weapon, magic,
 * psionic or other, from the ability's keywords), a guess from the ability's
 * name (restrained only, unless the campaign turned guessing off), the
 * campaign's look for the condition, and last the condition's own first look.
 * A kind's look is the owner's choice for a whole group, so it wins over the
 * name guess. Chronicle keeps the picks: a page's
 * `token_effects` field and the campaign's `effect_looks` setting.
 *
 * The extra looks are drawn in the same units as _condition-looks-draw.mjs
 * (a token of radius R round 0,0) and replace that condition's `over` part.
 */

import { R, eio, eo, rng } from './_condition-looks-draw.js';
import { RESTRAINED_VARIANTS } from './_restrained-looks.js';
import { restrainedVariant } from './_condition-looks.js';
import { flagRemoval } from './_flag-removal.js';

/** Every look each condition can show; the first is the condition's own. */
export const LOOK_CATALOGUE = Object.freeze({
  dazed: ['stars', 'halo', 'sand'],
  slowed: ['clock', 'heavy'],
  restrained: [...RESTRAINED_VARIANTS],
  frightened: ['shadow'],
  bleeding: ['cut'],
  weakened: ['drain'],
});

/**
 * The key an ability's looks are kept under, as Chronicle keys them: the name
 * in lower case with runs of spaces made one.
 * @param {unknown} name
 * @returns {string} '' when there is no usable name
 */
export function abilityLookKey(name) {
  if (typeof name !== 'string') return '';
  const k = name.toLowerCase().split(/\s+/).filter(Boolean).join(' ');
  return k.length > 80 ? '' : k;
}

/** The kinds of ability a campaign can set looks for, as Chronicle stores them. */
export const ABILITY_KINDS = Object.freeze(['weapon', 'magic', 'psionic', 'other']);

/**
 * Which kind an ability is, from its keywords: psionic, then magic, then
 * weapon, so an ability carrying two lands in one group; 'other' for any
 * other ability, and '' when there is no ability at all.
 * @param {Iterable<unknown>|null|undefined} keywords
 * @returns {string}
 */
export function abilityKind(keywords) {
  if (!keywords || typeof keywords[Symbol.iterator] !== 'function' || typeof keywords === 'string') return '';
  const ks = new Set([...keywords].map((x) => String(x).toLowerCase()));
  for (const k of ['psionic', 'magic', 'weapon']) if (ks.has(k)) return k;
  return 'other';
}

/** Whether the campaign lets players pick look v for condition k (no list means every look). */
export function offered(campaign, k, v) {
  const list = campaign?.offered?.[k];
  return !Array.isArray(list) || list.includes(v);
}

/**
 * The look condition k shows.
 * @param {string} k the condition
 * @param {{abilityNames?: unknown[], kind?: string, caster?: {looks?: object|null, hero?: boolean}|null, campaign?: object|null, fallback?: string}} [from]
 *   abilityNames: the names of the ability (and effect) that caused it;
 *   kind: that ability's kind (abilityKind), '' when unknown;
 *   caster: the causing actor's own picks (its page's token_effects) and
 *   whether it is a hero; campaign: the campaign's effect_looks; fallback:
 *   the look when nothing chose one (the world's restrained setting).
 * @returns {string}
 */
export function pickLook(k, { abilityNames = [], kind = '', caster = null, campaign = null, fallback } = {}) {
  const list = LOOK_CATALOGUE[k];
  if (!list) return undefined;
  const known = (v) => (typeof v === 'string' && list.includes(v) ? v : null);
  const keys = abilityNames.map(abilityLookKey).filter(Boolean);
  const own = caster?.looks && typeof caster.looks === 'object' ? caster.looks : null;
  if (own) {
    for (const key of keys) {
      const v = known(own[key]?.[k]);
      if (v && (!caster.hero || offered(campaign, k, v))) return v;
    }
  }
  for (const key of keys) {
    const v = known(campaign?.abilities?.[key]?.[k]);
    if (v) return v;
  }
  if (ABILITY_KINDS.includes(kind)) {
    const v = known(campaign?.kinds?.[kind]?.[k]);
    if (v) return v;
  }
  if (k === 'restrained' && !campaign?.no_guess) {
    const g = restrainedVariant(abilityNames, null);
    if (g) return g;
  }
  return known(campaign?.defaults?.[k]) ?? known(fallback) ?? list[0];
}

/** The actor flag holding its page's own looks (Chronicle's token_effects). */
export const EFFECT_LOOKS_FLAG = 'effectLooks';

/**
 * A page's own looks from its fields, kept only as condition-to-look words:
 * `{ "repent!": { "dazed": "halo" } }`, or null when it has none.
 * @param {object|null|undefined} fieldsData
 * @returns {object|null}
 */
export function pageLooks(fieldsData) {
  const raw = fieldsData?.token_effects;
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return null;
  const out = {};
  for (const [ab, picks] of Object.entries(raw)) {
    const key = abilityLookKey(ab);
    if (!key || !picks || typeof picks !== 'object') continue;
    for (const [k, v] of Object.entries(picks)) {
      if (typeof v === 'string' && /^[a-z][a-z0-9-]{0,23}$/.test(k) && /^[a-z][a-z0-9-]{0,23}$/.test(v)) (out[key] ??= {})[k] = v;
    }
  }
  return Object.keys(out).length ? out : null;
}

/**
 * The actor update that brings its looks flag in line with the page, under
 * `scope`; {} when it already is.
 * @param {object|null|undefined} fieldsData the page's fields
 * @param {object|null|undefined} current the flag as the actor has it
 * @param {string} scope
 * @returns {object}
 */
export function pageLooksChange(fieldsData, current, scope) {
  const want = pageLooks(fieldsData);
  if (JSON.stringify(want) === JSON.stringify(current ?? null)) return {};
  return want ? { [`flags.${scope}.${EFFECT_LOOKS_FLAG}`]: want } : (current ? flagRemoval(scope, EFFECT_LOOKS_FLAG) : {});
}

/* ---------- The extra looks ---------- */

/** Dazed as a ring of light above the head, tipping as if the head swims. */
function halo(c, p) {
  const snap = p.end === 'save' ? eo(p.l) : 0, fade = p.end === 'time' ? p.l : 0, k = eo(p.a);
  const tip = p.still ? 0.18 : Math.sin(p.lt * 1.9) * 0.32, cy = -R * 1.05 - (1 - k) * 10, gone = (1 - fade) * (1 - snap);
  c.save(); c.globalAlpha *= gone;
  c.translate(0, cy); c.rotate(tip * 0.35);
  const rx = R * 0.72 * (0.6 + 0.4 * k) * (1 + snap * 1.5), ry = rx * (0.26 + Math.abs(tip) * 0.25);
  c.shadowColor = 'rgba(255,214,120,.9)'; c.shadowBlur = 12;
  c.strokeStyle = 'rgba(255,224,150,.95)'; c.lineWidth = 3; c.beginPath(); c.ellipse(0, 0, rx, ry, 0, 0, 7); c.stroke();
  c.shadowBlur = 0; c.strokeStyle = 'rgba(255,250,230,.9)'; c.lineWidth = 1; c.beginPath(); c.ellipse(0, 0, rx, ry, 0, 0, 7); c.stroke();
  const base = c.globalAlpha;
  for (let i = 0; i < 8; i++) {
    const a = i * Math.PI / 4 + (p.still ? 0 : p.lt * 0.8), x = Math.cos(a) * rx, y = Math.sin(a) * ry, z = Math.sin(a);
    c.globalAlpha = base * (0.35 + 0.45 * (z * 0.5 + 0.5)) * k;
    c.strokeStyle = '#ffe6a8'; c.lineWidth = 1.4; c.beginPath(); c.moveTo(x, y - 2); c.lineTo(x, y - 7 - (i % 2) * 3); c.stroke();
  }
  c.restore();
  // A soft light falling on the head.
  const g = c.createRadialGradient(0, -R * 0.55, 2, 0, -R * 0.55, R * 0.9);
  g.addColorStop(0, `rgba(255,226,150,${0.22 * k * gone})`); g.addColorStop(1, 'rgba(255,226,150,0)');
  c.fillStyle = g; c.beginPath(); c.arc(0, 0, R * 0.98, 0, 7); c.fill();
}

/** Dazed as fine blue grains circling the head, with two thin trickles from the eyes. */
function sand(c, p) {
  const R0 = rng(91), fly = p.end === 'save' ? eo(p.l) : 0, fall = p.end === 'time' ? eio(p.l) : 0, gather = eo(p.a);
  const cy = -R, spin = p.still ? 0 : p.lt * 1.25;
  c.save(); c.globalAlpha *= 1 - (p.end === 'save' ? fly : fall);
  for (let i = 0; i < 70; i++) {
    const a0 = R0() * Math.PI * 2, rr = R * (0.55 + R0() * 0.5) * (gather + (1 - gather) * 2.2) * (1 + fly * 1.3);
    const ang = a0 + spin * (0.7 + R0() * 0.6), z = Math.sin(ang);
    const x = Math.cos(ang) * rr, y = cy + z * rr * 0.28 + fall * (R * 0.4 + R0() * R * 0.8);
    const s = 0.7 + R0() * 1.3 + z * 0.4, al = (0.55 + z * 0.35) * (0.6 + R0() * 0.4);
    c.fillStyle = R0() < 0.25 ? `rgba(210,236,255,${al})` : `rgba(84,152,230,${al})`;
    c.fillRect(x - s / 2, y - s / 2, s, s);
  }
  if (!p.still && p.l === 0) {
    for (let j = 0; j < 10; j++) {
      const k = (p.lt * 0.6 + j / 10) % 1, side = j % 2 ? 1 : -1;
      c.fillStyle = `rgba(92,160,235,${0.8 * (1 - k)})`;
      c.fillRect(side * R * 0.22 + Math.sin(k * 9 + j) * 0.8, -R * 0.12 + k * R * 1.05, 1.4, 1.4);
    }
  }
  c.restore();
}

/** Slowed as three gold weights orbiting low round the feet, dragging on the ground. */
function heavy(c, p) {
  const fade = p.end === 'time' ? p.l : 0, shat = p.end === 'save' ? eo(p.l) : 0, k = eo(p.a), turn = p.still ? 0.6 : p.lt * 0.45;
  c.save(); c.globalAlpha *= (1 - fade) * (1 - shat);
  c.strokeStyle = 'rgba(255,210,120,.45)'; c.lineWidth = 1.5; c.setLineDash([3, 5]); c.lineDashOffset = p.still ? 0 : -p.lt * 4;
  c.beginPath(); c.ellipse(0, R * 0.78, R * 1.15 * k, R * 0.38 * k, 0, 0, 7); c.stroke(); c.setLineDash([]);
  for (let i = 0; i < 3; i++) {
    const a = turn + i * Math.PI * 2 / 3, x = Math.cos(a) * R * 1.15 * k, y = R * 0.78 + Math.sin(a) * R * 0.38 * k + shat * 20;
    c.shadowColor = 'rgba(255,200,110,.9)'; c.shadowBlur = 10; c.fillStyle = '#f6cd73';
    c.beginPath(); c.moveTo(x, y - 6); c.lineTo(x + 5, y); c.lineTo(x, y + 6); c.lineTo(x - 5, y); c.closePath(); c.fill();
  }
  c.restore();
}

/** Looks that replace a condition's own drawing, by condition and look; they keep its timings. */
export const VARIANT_LOOKS = Object.freeze({
  dazed: { halo: { over: halo }, sand: { over: sand } },
  slowed: { heavy: { over: heavy } },
});

