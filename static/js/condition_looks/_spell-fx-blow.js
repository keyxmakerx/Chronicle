// Copied unchanged from the Chronicle Sync Foundry module (scripts/_spell-fx-blow.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * Weapon blows on the board: which blow a weapon ability plays, which pick
 * wins when someone has chosen one, each blow's clock, and where it sits.
 * No Foundry and no drawing here, so tools/test-spell-fx-blow.mjs runs all
 * of it. The pictures are _spell-fx-blow-shader.mjs; spell-fx.mjs plays them.
 *
 * A weapon ability (Weapon or Strike, never Magic, Psionic or Area) at melee
 * or ranged reach plays a blow chosen from its name, then its text: a sword
 * or an axe a blade, a hammer, a fist, a horn or a shield a blunt smash, a claw, a bow's
 * arrow, a thrown axe, a grab or a whip, a dagger or a spear's thrust, a javelin, a bite. Nothing named
 * plays a blade in melee and an arrow at range. Picks follow the order
 * spells use: the guess, the world's blow look, the campaign's default, the
 * campaign's pick for the ability, then whoever used it (a hero's only when
 * the campaign offers it), under the key `blow` beside `spell`.
 *
 * A blow never moves a token: its hit-stop, shake and knock-back are the
 * drawing's own (blowClock), kept small enough that what rides on the
 * target stays on its disc.
 */

import { abilityLookKey, offered } from './_condition-variants.js';
import { strikeFrame } from './_spell-fx.js';
import { blowStyleUniforms } from './_hero-styles.js';

/** Every blow a pick may name. */
export const BLOWS = Object.freeze(['blade', 'dagger', 'blunt', 'claw', 'bite', 'arrow', 'javelin', 'thrown', 'grab']);
/** The blade's shapes, the approved one first. */
export const BLADE_SHAPES = Object.freeze(['clean-arc', 'double-cut', 'heavy-cleave']);
/** How long after the first blade the double cut's second one comes, in seconds. */
export const TWIN_DELAY = 0.2;

/**
 * The program that draws a blow: the blade's shapes are programs of their
 * own, every other blow (and the clean arc) is its own name.
 * @param {string} blow  one of BLOWS
 * @param {string} [shape]  one of BLADE_SHAPES; only the blade has shapes
 */
export function blowProgram(blow, shape) {
  return blow === 'blade' && (shape === 'double-cut' || shape === 'heavy-cleave') ? `blade-${shape}` : blow;
}

/** The blows that fly from the attacker; the rest are struck from beside the target. */
export const RANGED_BLOWS = Object.freeze(['arrow', 'javelin', 'thrown']);
/** The key a blow pick is kept under in a look map, beside `spell` and the conditions. */
export const BLOW_KEY = 'blow';

/** Keywords that make an ability something other than a weapon blow. */
const NOT_A_BLOW = ['magic', 'psionic', 'area'];
/** Reach types a blow is struck at. */
const BLOW_REACH = ['melee', 'ranged', 'meleeRanged'];

/**
 * Words that name a blow, first match winning, so a hand axe is thrown
 * before an axe is a blade and a spear throw is a javelin before a throw.
 */
const BLOW_WORDS = [
  ['javelin', /\bjavelins?\b|\bspear[- ]?throw|\bthrown spears?\b|\bthrows? (?:a |the |its |their |his |her )?spears?\b/i],
  ['thrown', /\bhand ?axes?\b|\bhatchets?\b|\bthrow(?:s|n|ing)?\b|\btomahawks?\b/i],
  ['arrow', /\b(?:long|short|cross)?bows?\b|\barrows?\b|\bshots?\b|\bshoots?\b|\bquarrels?\b/i],
  ['grab', /\bgrab(?:s|bed|bing)?\b|\bgrappl\w*|\btentacles?\b|\btong(?:ue|ues)\b|\btonguelash\b|\bconstrict\w*|\bcoils?\b|\bentangl\w*|\bensnar\w*|\bwhips?\b/i],
  ['bite', /\bbites?\b|\bbiting\b|\bjaws?\b|\bfangs?\b|\bmaw\b|\bgnaw\w*|\bnips?\b|\bchomps?\b|\bdevour\w*|\bbeaks?\b/i],
  ['claw', /\bclaws?\b|\bclawing\b|\btalons?\b|\brakes?\b|\braking\b/i],
  ['dagger', /\bdaggers?\b|\bknife\b|\bknives\b|\bstab(?:s|bed|bing)?\b|\bdirks?\b|\bspears?\b|\bpikes?\b|\blances?\b|\brapiers?\b|\bimpal\w*|\bskewer\w*|\bpierc\w*|\bstingers?\b|\bsting\b/i],
  ['blunt', /hammers?\b|\bmaces?\b|\bfists?\b|\bslam(?:s|med|ming)?\b|\bclubs?\b|\bpunch\w*|\bmauls?\b|\bcudgels?\b|\bflails?\b|\bbash\w*|\bhorns?\b|\bgor(?:e|es|ed|ing)\b|\bhoof\b|\bhooves\b|\bheadbutt\w*|\bkicks?\b|\bstomp\w*|\btrampl\w*|\btails?\b|\bstaffs?\b|\bstaves\b|\bram(?:s|med|ming)?\b|\bflurry of blows\b/i],
  ['blade', /swords?\b|(?:\b|battle|great)axes?\b|\bblades?\b|\bslash\w*|\bcleav\w*|\bscimitars?\b|\bsabres?\b|\bsabers?\b|\bglaives?\b/i],
];

/** Keys in an ability's data whose text is never read: pictures, ids, and what only the director sees. */
const SKIP_KEYS = new Set(['img', 'director', 'gm', 'secret', 'uuid', '_id', '_stats', 'flags', 'formula', 'source', 'sort', 'parent', '_source', 'schema']);
const MAX_TEXT = 4000;

/**
 * An ability's words, for choosing its blow: every string in its data but
 * pictures, ids and the director's own notes, without HTML, cut at a length.
 * @param {unknown} data  the ability's `system`
 * @returns {string}
 */
export function abilityText(data) {
  const out = [];
  let size = 0;
  const seen = new Set();
  const walk = (node, depth) => {
    if (size > MAX_TEXT || depth > 6 || node == null) return;
    if (typeof node === 'string') {
      if (/^[\w.-]+\/|\.(?:png|webp|jpe?g|svg|gif)$/i.test(node)) return;
      const text = node.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ').trim();
      if (text) { out.push(text); size += text.length; }
      return;
    }
    if (typeof node !== 'object' || seen.has(node)) return;
    seen.add(node);
    const entries = node instanceof Set ? [...node].map((v) => ['', v]) : node instanceof Map ? [...node.entries()] : Object.entries(node);
    for (const [key, value] of entries) if (!SKIP_KEYS.has(key)) walk(value, depth + 1);
  };
  walk(data, 0);
  return out.join(' ').slice(0, MAX_TEXT);
}

/** The first blow these words name that suits the reach, or null. */
function named(words, fits) {
  const text = String(words ?? '');
  if (!text) return null;
  for (const [blow, re] of BLOW_WORDS) if (fits(blow) && re.test(text)) return blow;
  return null;
}

/**
 * The blow a weapon ability plays, or null when it plays none. It needs a
 * melee or ranged reach and the Weapon or Strike keyword, and no Magic,
 * Psionic or Area (a spell plays a spell, or nothing); a grab by name needs
 * no keyword, since a grab is a maneuver. Its name chooses first, then its
 * text; a melee reach takes only blows struck from beside the target, a
 * ranged one only those that fly, and a reach that may be either goes by
 * whether the target stands near.
 * @param {{distanceType?: unknown, keywords?: Iterable<string>, name?: unknown, text?: unknown, near?: boolean}} info
 * @returns {string|null}
 */
export function blowFor({ distanceType, keywords = [], name = '', text = '', near = true } = {}) {
  const reach = String(distanceType);
  if (!BLOW_REACH.includes(reach)) return null;
  const words = new Set([...(keywords ?? [])].map((k) => String(k).toLowerCase()));
  if (NOT_A_BLOW.some((w) => words.has(w))) return null;
  const grabbed = BLOW_WORDS.find(([b]) => b === 'grab')[1].test(String(name ?? ''));
  const fits = (blow) => reach === 'meleeRanged' || (reach === 'ranged') === RANGED_BLOWS.includes(blow);
  if (!words.has('weapon') && !words.has('strike')) return grabbed && fits('grab') ? 'grab' : null;
  const fallback = reach === 'ranged' || (reach === 'meleeRanged' && !near) ? 'arrow' : 'blade';
  return named(name, fits) ?? named(text, fits) ?? fallback;
}

/**
 * The blow an ability plays, after every choice has had its say: the
 * world's, the campaign's default, the campaign's pick for this ability,
 * then the user's own (a hero's only when the campaign offers that blow).
 * A pick that names no blow is passed over, so a typo never plays another.
 * @param {string} base  what the ability itself suggests (blowFor)
 * @param {object} [from]
 * @param {unknown[]} [from.abilityNames]
 * @param {{looks?: object|null, hero?: boolean}|null} [from.caster]
 * @param {object|null} [from.campaign]  Chronicle's `effect_looks`
 * @param {string} [from.worldBlow]  the world's blow look ('auto' keeps the guess)
 * @returns {string|null}
 */
export function pickBlow(base, { abilityNames = [], caster = null, campaign = null, worldBlow } = {}) {
  if (!BLOWS.includes(base)) return null;
  let out = base;
  const take = (v) => { if (typeof v === 'string' && BLOWS.includes(v)) out = v; };
  take(worldBlow);
  take(campaign?.defaults?.[BLOW_KEY]);
  const keys = abilityNames.map(abilityLookKey).filter(Boolean);
  for (const key of keys) take(campaign?.abilities?.[key]?.[BLOW_KEY]);
  const own = caster?.looks && typeof caster.looks === 'object' ? caster.looks : null;
  if (own) {
    for (const key of keys) {
      const v = own[key]?.[BLOW_KEY];
      if (BLOWS.includes(v) && (!caster.hero || offered(campaign, BLOW_KEY, v))) take(v);
    }
  }
  return out;
}

/**
 * How long a blow plays, in seconds: its wind-up, the hit, what it leaves and
 * the fade. Its drawing fades out by 2.8 on its own clock, which the hit-stop
 * holds back by up to 0.12 s, so the real time runs a little past that.
 */
export const BLOW_LENGTH = 2.95;

/**
 * Each blow's clock, as approved: wind-up end TW, hit TH, how long the hit
 * holds, how far the target is driven back and how fast it recovers, its
 * rock, the shake, and how far the attacker leans back and steps in.
 * The shaders' own TW and TH are the same numbers (the test checks).
 */
export const BLOW_CLOCKS = Object.freeze({
  blade: { TW: 0.40, TH: 0.47, hold: 0.1, push: 8, back: 7, rock: 3, shake: 6, lean: 6, step: 11 },
  dagger: { TW: 0.28, TH: 0.32, hold: 0.07, push: 5, back: 9, rock: 2, shake: 4, lean: 7, step: 17 },
  blunt: { TW: 0.52, TH: 0.62, hold: 0.13, push: 30, back: 3.2, rock: 0, shake: 15, lean: 9, step: 12 },
  claw: { TW: 0.34, TH: 0.40, hold: 0.09, push: 7, back: 7, rock: 4, shake: 7, lean: 5, step: 14 },
  bite: { TW: 0.34, TH: 0.40, hold: 0.09, push: 4, back: 7, rock: 4, shake: 8, lean: 5, step: 10 },
  arrow: { TW: 0.44, TH: 0.53, hold: 0.06, push: 7, back: 8, rock: 3, shake: 4, lean: 3, step: 0 },
  javelin: { TW: 0.48, TH: 0.64, hold: 0.09, push: 13, back: 6, rock: 5, shake: 9, lean: 9, step: 5 },
  thrown: { TW: 0.42, TH: 0.74, hold: 0.09, push: 13, back: 6, rock: 4, shake: 9, lean: 8, step: 8 },
  // The heavy cleave: a longer wind-up, a longer stop on the hit and a harder push.
  'blade-heavy-cleave': { TW: 0.56, TH: 0.65, hold: 0.16, push: 13, back: 5, rock: 4, shake: 10, lean: 9, step: 14 },
  // The grab holds rather than strikes: it shuts at TH and lets go at TO.
  grab: { TW: 0.45, TH: 0.47, TO: 1.75 },
});

/**
 * The most a blow drives back what it draws on the target, in the page's
 * pixels (a token's radius is 34): the token stays put, so a wound or a
 * stuck arrow that went further would slide off it.
 */
export const KNOCK_MAX = 8;
/** How much of the page's shake the drawing keeps; the map under it is still, so a full shake would part them. */
export const SHAKE_KEPT = 0.5;

const cl = (x) => Math.max(0, Math.min(1, x));

/**
 * A blow's clock at a moment of real time: the time its picture is drawn at
 * (standing almost still for a beat on the hit), how far what it draws on
 * the target is driven back, the shake, and how far along the blow the
 * attacker's hand has moved (back through the wind-up, in on the blow).
 * @param {string} blow  one of BLOWS, or a program blowProgram picked
 * @param {number} t  seconds since it began
 * @returns {{t: number, kb: number, shk: number[], step: number}}
 */
export function blowClock(blow, t) {
  if (blow === 'blade-double-cut') {
    // The second blade's push and shake add to the first's, a beat later.
    const a = blowClock('blade', t), b = blowClock('blade', t - TWIN_DELAY);
    return { ...a, kb: clampKnock(a.kb + b.kb * 0.8), shk: [a.shk[0] + b.shk[0], a.shk[1] + b.shk[1]] };
  }
  const o = BLOW_CLOCKS[blow] ?? BLOW_CLOCKS.blade;
  if (blow === 'grab') {
    const on = cl((t - o.TH) / 0.04) * (1 - cl((t - o.TO) / 0.22));
    const w = cl(t / o.TW), e = w * w * (3 - 2 * w);
    const sn = t > o.TH ? Math.exp(-(t - o.TH) * 9) : 0;
    const kb = on * (-5 + 1.5 * Math.sin(t * 43) * (0.4 + 0.6 * Math.sin(t * 7.3) ** 2));
    const s = 3.5 * sn * SHAKE_KEPT;
    return { t, kb: clampKnock(kb), shk: [s * Math.sin(t * 97), s * Math.cos(t * 113)], step: 6 * e - 4 * on };
  }
  const h = t - o.TH;
  const te = h < 0 ? t : h < o.hold ? o.TH + h * 0.1 : t - o.hold * 0.9;
  const x = Math.max(h - o.hold * 0.6, 0);
  const kb = h > 0 ? o.push * (Math.exp(-x * (o.back || 6)) - Math.exp(-x * 45)) + (o.rock || 0) * Math.exp(-x * 6) * Math.sin(x * 16) : 0;
  const s = h > 0 ? o.shake * Math.exp(-h * 9) * SHAKE_KEPT : 0;
  const w = cl(t / o.TW), go = cl((t - o.TW) / (o.TH - o.TW));
  const step = -(o.lean || 0) * w * w * (3 - 2 * w) * (1 - go) + (o.step || 0) * go * go * Math.exp(-Math.max(h - o.hold, 0) * 2.6);
  return { t: te, kb: clampKnock(kb), shk: [s * Math.sin(t * 97), s * Math.cos(t * 113)], step };
}

function clampKnock(kb) {
  return Math.max(-KNOCK_MAX, Math.min(KNOCK_MAX, kb));
}

/** When a blow lands, in seconds. */
export function blowHitAt(blow) {
  return (BLOW_CLOCKS[blow] ?? BLOW_CLOCKS.blade).TH;
}

/** How far the page stood the attacker from the target for a blow struck from beside it (a square and a bit). */
const CLOSE_SPAN = 75;
/** The least room a blow that flies needs, so the bow or the hand never stands past the target. */
const FLIGHT_SPAN = 130;

/**
 * Where a blow sits: strikeFrame's numbers, with the attacker's hand placed
 * where the page placed it. A blow struck from beside the target is drawn
 * from the page's own distance, so a reach of two squares still cuts the
 * target and an adjacent one never overlaps; a blow that flies keeps the
 * real distance, but never less than its flight needs. Ar is the caster's
 * real centre, which the floor marks stay off.
 * @param {{org: number[], ppu: number, B: number[]}} geo  spellGeometry's answer
 * @param {number} height  the canvas height in backing pixels
 * @param {{caster?: number, target?: number}} [radii]
 * @param {string} blow  one of BLOWS
 */
export function blowFrame(geo, height, radii, blow) {
  const f = strikeFrame(geo, height, radii);
  const len = Math.hypot(f.B[0] - f.A[0], f.B[1] - f.A[1]);
  const span = RANGED_BLOWS.includes(blow) ? Math.max(len, FLIGHT_SPAN) : CLOSE_SPAN;
  const A0 = [f.B[0] - f.D[0] * span, f.B[1] - f.D[1] * span];
  return { ...f, A0, Ar: f.A };
}

/**
 * The frame's uniforms for one moment: the attacker's hand moved along the
 * blow by the clock, and the clock's own numbers.
 * @param {ReturnType<typeof blowFrame>} frame
 * @param {ReturnType<typeof blowClock>} clock
 * @param {string} [style]  the hero's style: its smear and spark colour (Ember when none)
 */
export function blowUniforms(frame, clock, style) {
  const { A0, D } = frame;
  const A = [A0[0] + D[0] * clock.step, A0[1] + D[1] * clock.step];
  return { A, B: frame.B, D, F: [A[0] + D[0] * 46, A[1] + D[1] * 46], Ar: frame.Ar, uOrg: frame.uOrg, uPx: frame.uPx, rA: frame.rA, rB: frame.rB, t: clock.t, kb: clock.kb, shk: clock.shk, ...blowStyleUniforms(style) };
}
