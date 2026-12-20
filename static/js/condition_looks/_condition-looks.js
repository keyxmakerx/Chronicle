// Copied unchanged from the Chronicle Sync Foundry module (scripts/_condition-looks.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * Pure rules for condition looks on tokens: which of an actor's statuses
 * have a look, what changed, each condition's frame at a moment (arrive,
 * last, leave, at the person's motion level), which way fear points, and
 * how the lasting motion slows to a stop when nobody is at the screen.
 */

import { LOOKS, clamp } from './_condition-looks-draw.js';

/** Draw order, so overlapping looks always stack the same way. */
export const LOOK_ORDER = ['frightened', 'weakened', 'bleeding', 'slowed', 'restrained', 'dazed'];

/** Seconds without input before the lasting motion rests, and how long it takes to come to a stop. */
export const IDLE_S = 8;
export const SETTLE_S = 2;

/** The statuses, in draw order, that have a look. */
export function lookedStatuses(statuses) {
  const has = statuses instanceof Set ? (k) => statuses.has(k) : (k) => Array.isArray(statuses) && statuses.includes(k);
  return LOOK_ORDER.filter(has);
}

/** What arrived and what left between two lists of looked statuses. */
export function statusChanges(before, after) {
  const was = new Set(before), now = new Set(after);
  return { started: after.filter((k) => !was.has(k)), ended: before.filter((k) => !now.has(k)) };
}

/**
 * How a condition leaves: a passed save breaks it off, anything else (its
 * time running out, the Director removing it) lets it fade. Draw Steel marks
 * a passed save by setting the effect's duration to expired.
 */
export function endingOf(changed) {
  return changed?.duration?.expired === true ? 'save' : 'time';
}

/** Seconds a condition takes to leave at a motion level; 0 means it is gone at once. */
export function leaveSeconds(k, motion) {
  if (motion === 'off') return 0;
  if (motion === 'calm') return 0.3;
  return LOOKS[k]?.leave ?? 0.7;
}

/**
 * One condition's frame. `st` is { t0, tOff, end }: when it arrived, when it
 * left (null while it lasts) and how. Under Calm it fades in and out and
 * holds still; under Off it shows at once and holds still. A condition that
 * was already there when the map loaded has t0 far in the past, so it never
 * replays its arrival.
 */
export function conditionFrame(k, st, t, lt, motion, idx = 0) {
  const look = LOOKS[k] ?? {};
  let a = clamp((t - st.t0) / (look.arrive ?? 0.8));
  let l = st.tOff == null ? 0 : clamp((t - st.tOff) / (look.leave ?? 0.7));
  let alpha = 1;
  if (motion === 'calm') {
    alpha = clamp((t - st.t0) / 0.3) * (st.tOff == null ? 1 : 1 - clamp((t - st.tOff) / 0.3));
    a = 1; l = 0;
  } else if (motion === 'off') { a = 1; l = 0; }
  const still = motion !== 'full';
  return { k, a, l, alpha, end: st.end ?? 'time', t, age: t - st.t0, lt: still ? 0.6 + idx * 0.37 : lt, still,
    seed: LOOK_ORDER.indexOf(k) * 977 + 13, ux: 0, uy: 1 };
}

/** True once a condition that left has finished leaving. */
export function hasLeft(k, st, t, motion) {
  return st.tOff != null && t - st.tOff >= leaveSeconds(k, motion);
}

/**
 * Which way fear points: away from the source's centre. With no source on
 * this scene, the shadow falls straight down the screen.
 */
export function awayFrom(source, centre) {
  if (!source || !centre) return { ux: 0, uy: 1 };
  const dx = centre.x - source.x, dy = centre.y - source.y, d = Math.hypot(dx, dy);
  return d ? { ux: dx / d, uy: dy / d } : { ux: 0, uy: 1 };
}

/**
 * Turn the fear direction towards a new source over 0.6 s rather than
 * jumping: Draw Steel allows one source of fear, and a new one replaces the
 * old. `mem` keeps { ang, from, want, t0 } between frames.
 */
export function swingFear(mem, want, t, motion) {
  const target = Math.atan2(want.uy, want.ux);
  if (mem.ang == null || motion !== 'full') { mem.ang = target; mem.want = target; mem.from = target; mem.t0 = t; }
  if (mem.want !== target) { mem.from = mem.ang; mem.want = target; mem.t0 = t; }
  let d = mem.want - mem.from;
  while (d > Math.PI) d -= Math.PI * 2;
  while (d < -Math.PI) d += Math.PI * 2;
  const k = clamp((t - mem.t0) / 0.6), e = k < 0.5 ? 4 * k * k * k : 1 - Math.pow(-2 * k + 2, 3) / 2;
  mem.ang = mem.from + d * e;
  return { ux: Math.cos(mem.ang), uy: Math.sin(mem.ang) };
}

/** The lasting motion's speed, 0..1: it eases to a stop after IDLE_S without input and comes back quickly. */
export function nextPace(pace, idle, dt) {
  return clamp(pace + (idle ? -dt / SETTLE_S : dt / 0.6));
}

/**
 * The colour matrix for a drained token (PIXI's 4x5 layout): saturation
 * down to a quarter and brightness down a fifth at full drain, the same
 * as the CSS saturate() and brightness() the signed mockup used.
 */
export function drainMatrix(k) {
  const s = 1 - 0.75 * clamp(k), b = 1 - 0.22 * clamp(k);
  return [
    (0.213 + 0.787 * s) * b, (0.715 - 0.715 * s) * b, (0.072 - 0.072 * s) * b, 0, 0,
    (0.213 - 0.213 * s) * b, (0.715 + 0.285 * s) * b, (0.072 - 0.072 * s) * b, 0, 0,
    (0.213 - 0.213 * s) * b, (0.715 - 0.715 * s) * b, (0.072 + 0.928 * s) * b, 0, 0,
    0, 0, 0, 1, 0,
  ];
}

/**
 * Which restrained look shows: it follows whatever restrained the token, read
 * from the names of the effect and the ability or creature it came from. A
 * net, rope or web throws the net; earth or stone raises the rocks; iron,
 * chains or shackles bring the manacles; spirits, ghosts or telekinesis
 * bind with ghostly cuffs. Anything else takes the world's
 * chosen look.
 */
export function restrainedVariant(names, fallback = 'manacles') {
  const text = (Array.isArray(names) ? names : [names]).filter((n) => typeof n === 'string').join(' ').toLowerCase();
  if (/\b(nets?|netted|ropes?|lasso|snares?|webs?|webbing|bolas?|tangle)\b/.test(text)) return 'net';
  if (/\b(stones?|earth|earthen|rocks?|boulders?|mud)\b|\b(petrif|entomb)/.test(text)) return 'stone';
  if (/\b(iron|chains?|shackles?|manacles?|fetters?|cuffs?)\b/.test(text)) return 'manacles';
  if (/\b(spectral|ghostly|ghost|spirits?|soul|telekinetic|telekinesis)\b/.test(text)) return 'spectral';
  return fallback;
}
