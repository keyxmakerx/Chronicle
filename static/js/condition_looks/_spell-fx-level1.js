// Copied unchanged from the Chronicle Sync Foundry module (scripts/_spell-fx-level1.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * The level 1 hero abilities' looks on the board: which look an ability
 * plays, which pick wins when someone has chosen one, each look's clock and
 * where it sits. No Foundry and no drawing here, so tools/test-spell-fx-level1.mjs
 * runs all of it. The pictures are _spell-fx-level1-shader.mjs; spell-fx.mjs
 * plays them.
 *
 * Seven looks stand for the families of ability that no spell or blow draws:
 * mend (a Recovery spent on an ally), ward (temporary Stamina), rally (an edge
 * or a surge given to an ally), curse (a bane or a weakness on an enemy),
 * judge (a mark or a judgment), ash (a teleport) and mind (a psionic strike).
 * An ability is read by its name, then its words, and only when it plays no
 * spell and no blow; a psionic strike is the one exception, since psychic
 * damage would otherwise draw a shadow comet. Picks follow the order spells
 * use, under the key `level1` beside `spell` and `blow`.
 *
 * Like a blow, a look never moves a token: its shake and knock-back are the
 * drawing's own, kept small enough that what rides on the target stays on its disc.
 */

import { abilityLookKey, offered } from './_condition-variants.js';
import { strikeFrame } from './_spell-fx.js';
import { KNOCK_MAX, SHAKE_KEPT } from './_spell-fx-blow.js';
import { level1StyleUniforms } from './_hero-styles.js';

/** Every look a pick may name. */
export const LEVEL1_LOOKS = Object.freeze(['mend', 'ward', 'rally', 'curse', 'judge', 'ash', 'mind']);
/** The looks that land on an ally; the rest land on an enemy. */
export const ALLY_LOOKS = Object.freeze(['mend', 'ward', 'rally']);
/** The looks that need no target: a teleport is played from where the caster stood to where it lands. */
export const MOVE_LOOKS = Object.freeze(['ash']);
/** The key a pick is kept under in a look map, beside `spell` and `blow`. */
export const LEVEL1_KEY = 'level1';
/** How long a look plays, in seconds; each fades out by 2.8 on its own clock. */
export const LEVEL1_LENGTH = 2.8;

/** A damage type that already draws a spell of its own. */
const ELEMENTAL_DAMAGE = /\b(?:fire|cold|lightning|sonic|holy|acid|poison|corruption) damage\b/i;

/** Words, first match winning, that name a family. Order matters: a mark outranks a rider's bane. */
const WORDS = [
  ['judge', /\bjudg(?:e|es|ed|ment)\b|\bmark(?:s|ed)?\b|\boverwatch\b/i],
  ['ward', /\btemporary stamina\b|\bhalf damage\b|\bhalves? (?:all )?damage\b/i],
  ['mend', /\bspends? (?:a |an |one |their |his |her |its |your )?recover(?:y|ies)\b|\bregains? (?:\d+|[a-z]+) stamina\b|\bheals?\b/i],
  ['ash', /\bteleport/i],
  ['rally', /\b(?:gains?|has|have|gets?) an edge\b|\bsurges?\b|\bfree strike\b/i],
  ['curse', /\bbane\b|\bweakened\b|\bslowed\b|\bdazed\b|\bcurse[ds]?\b/i],
];

/**
 * The look an ability plays, or null when it plays none. The ability must
 * play no spell and no blow (the caller asks those first), except a psionic
 * strike, which is the mind look. The caller finds the target; ash needs none, since it is played from where the caster stood to where it lands.
 * @param {{keywords?: Iterable<string>, name?: unknown, text?: unknown, distanceType?: unknown}} info
 * @returns {string|null}
 */
export function level1For({ keywords = [], name = '', text = '', distanceType } = {}) {
  const words = new Set([...(keywords ?? [])].map((k) => String(k).toLowerCase()));
  // Psychic damage only: a psionic bolt of fire or cold keeps the element's own spell.
  if (words.has('psionic') && words.has('strike') && !words.has('weapon') && !words.has('area') && ['melee', 'ranged', 'meleeRanged'].includes(String(distanceType)) && /\bdamage\b/i.test(String(text)) && !ELEMENTAL_DAMAGE.test(String(text))) return 'mind';
  const named = (s) => WORDS.find(([, re]) => re.test(String(s ?? '')))?.[0] ?? null;
  const look = named(name) ?? named(text);
  // A boon lands on an ally, so an ability that never mentions one gives none.
  return look === 'rally' && !/\ball(?:y|ies)\b/i.test(String(text)) ? null : look;
}

/**
 * The look an ability plays, after every choice has had its say: the world's,
 * the campaign's default, the campaign's pick for this ability, then the
 * user's own (a hero's only when the campaign offers that look). A pick that
 * names no look is passed over, so a typo never plays another.
 * @param {string|null} base  what the ability itself suggests (level1For)
 * @param {object} [from]
 * @param {unknown[]} [from.abilityNames]
 * @param {{looks?: object|null, hero?: boolean}|null} [from.caster]
 * @param {object|null} [from.campaign]  Chronicle's `effect_looks`
 * @param {string} [from.worldLook]  the world's look ('auto' keeps the guess)
 * @returns {string|null}
 */
export function pickLevel1(base, { abilityNames = [], caster = null, campaign = null, worldLook } = {}) {
  if (!LEVEL1_LOOKS.includes(base)) return null;
  let out = base;
  const take = (v) => { if (typeof v === 'string' && LEVEL1_LOOKS.includes(v)) out = v; };
  take(worldLook);
  take(campaign?.defaults?.[LEVEL1_KEY]);
  const keys = abilityNames.map(abilityLookKey).filter(Boolean);
  for (const key of keys) take(campaign?.abilities?.[key]?.[LEVEL1_KEY]);
  const own = caster?.looks && typeof caster.looks === 'object' ? caster.looks : null;
  if (own) {
    for (const key of keys) {
      const v = own[key]?.[LEVEL1_KEY];
      if (LEVEL1_LOOKS.includes(v) && (!caster.hero || offered(campaign, LEVEL1_KEY, v))) take(v);
    }
  }
  return out;
}

/**
 * The page's own clocks: when the look lands, and the shake and knock-back
 * it gives what it draws on the target. The shaders' own constants are the
 * same numbers (the test checks).
 */
export const LEVEL1_CLOCKS = Object.freeze({
  mend: { hit: 0.86 },
  ward: { hit: 0.74, shake: 2.2, shakeRate: 10 },
  rally: { hit: 0.69 },
  curse: { hit: 0.78, shake: 2.5, shakeRate: 10, press: 3 },
  ash: { hit: 0.95, shake: 1.8, shakeRate: 10, leaves: 0.68 },
  judge: { hit: 0.82, shake: 3, shakeRate: 11, push: 4, pushRate: 7, wobble: 18 },
  mind: { hit: 0.6, shake: 2.4, shakeRate: 9, push: 6, pushRate: 6, wobble: 21 },
});

const clampKnock = (kb) => Math.max(-KNOCK_MAX, Math.min(KNOCK_MAX, kb));

/**
 * A look's clock at a moment of real time: the time its picture is drawn at,
 * how far what it draws on the target is driven back, and the shake.
 * @param {string} look  one of LEVEL1_LOOKS
 * @param {number} t  seconds since it began
 * @returns {{t: number, kb: number, shk: number[], moved: boolean}} moved: the caster has gone (ash)
 */
export function level1Clock(look, t) {
  const o = LEVEL1_CLOCKS[look];
  const h = t - (o?.hit ?? 0);
  const moved = o?.leaves !== undefined && t >= o.leaves;
  if (!o?.shake || h <= 0) return { t, kb: 0, shk: [0, 0], moved };
  const s = o.shake * Math.exp(-h * o.shakeRate) * SHAKE_KEPT;
  // A curse presses what it draws on the target down and lets it up; the rest rock and settle.
  const kb = o.press ? -o.press * Math.exp(-h * 4) * (1 - Math.exp(-h * 30)) : (o.push ?? 0) * Math.exp(-h * (o.pushRate ?? 0)) * Math.sin(h * (o.wobble ?? 0));
  return { t, kb: clampKnock(kb), shk: [s * Math.sin(t * 97), s * Math.cos(t * 113)], moved };
}

/**
 * Where a look sits: strikeFrame's numbers, with Ar the caster's real centre
 * (the floor marks stay off it). The caster's hand sits just off its edge, as
 * the page placed it, so a near ally still gets a thread from the hand.
 * @param {{org: number[], ppu: number, B: number[]}} geo  spellGeometry's answer
 * @param {number} height  the canvas height in backing pixels
 * @param {{caster?: number, target?: number}} [radii]
 */
export function level1Frame(geo, height, radii) {
  const f = strikeFrame(geo, height, radii);
  return { ...f, Ar: f.A };
}

/**
 * The frame's uniforms for one moment, in the hero's style and shape (Ember
 * and the look's first shape when none is given).
 * @param {ReturnType<typeof level1Frame>} frame
 * @param {ReturnType<typeof level1Clock>} clock
 * @param {{look?: string, style?: string, shape?: string}} [hero]
 */
export function level1Uniforms(frame, clock, hero = {}) {
  // Ash step: once the caster has gone the picture's caster stands where it lands, hand and all.
  const A = clock.moved ? frame.B : frame.A;
  const F = clock.moved ? [A[0] + frame.D[0] * 46, A[1] + frame.D[1] * 46] : frame.F;
  return { A, B: frame.B, D: frame.D, F, Ar: frame.Ar, uOrg: frame.uOrg, uPx: frame.uPx, rA: frame.rA, rB: frame.rB, t: clock.t, kb: clock.kb, shk: clock.shk, ...level1StyleUniforms(hero.look, hero.style, hero.shape) };
}
