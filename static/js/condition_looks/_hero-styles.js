// Copied unchanged from the Chronicle Sync Foundry module (scripts/_hero-styles.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * The style and shape a hero's ability effect plays in. No Foundry and no
 * drawing here, so tools/test-hero-styles.mjs runs all of it.
 *
 * A style is only uniform values, one set per look: sC the look's main
 * light, sL its hot or pale accent, sK a tint for its dark bodies, sP the
 * paint of its motes and sM which motes they are (0 embers, 1 white ash,
 * 2 bone chips, 3 leaves, 4 star dust). Ember is the approved look: its
 * values are the ones the shaders were written with, so choosing it
 * changes nothing. The blows take a style only in their smear (sT) and
 * their sparks (sA), mixed in by the fourth number (0 for Ember); blood is
 * never recoloured. A shape is the index `vr` the four shaped looks read.
 *
 * Who wins, closest last, as Chronicle's hero_styles.js has it: the
 * campaign's style (`effect_looks.defaults.style`), the campaign's look on
 * the ability, the hero's `"*"` style, the hero's pick for the ability. A
 * hero's pick counts only while the campaign offers it; creatures always
 * play what the campaign says. A value that names nothing is passed over.
 */

import { abilityLookKey, offered } from './_condition-variants.js';

/** Keys the picks are kept under, beside the look keys of the same maps. */
export const STYLE_KEY = 'style';
export const SHAPE_KEY = 'shape';
/** The hero's pick for every ability. */
export const EVERY = '*';

/** The styles, the approved one first. */
export const STYLES = Object.freeze(['ember', 'hallowed', 'grave', 'wild', 'void']);

/** The shapes of each look that has more than one, the approved one first. */
export const SHAPES = Object.freeze({
  mend: Object.freeze(['thread', 'hands', 'pillar']),
  ward: Object.freeze(['iron-ring', 'rune-shell', 'bone-cage']),
  judge: Object.freeze(['sigil', 'brand', 'chain']),
  blade: Object.freeze(['clean-arc', 'double-cut', 'heavy-cleave']),
});

const BASE = {
  ember: { sM: 0, sP: [0, 0, 0] },
  hallowed: { sM: 1, sP: [0.34, 0.33, 0.3] },
  grave: { sM: 2, sP: [0.26, 0.24, 0.19] },
  wild: { sM: 3, sP: [0.075, 0.12, 0.03] },
  void: { sM: 4, sP: [0.85, 0.72, 1] },
};

// Per look, for each style in STYLES order: [sC, sL, sK].
const LOOK = {
  mend: [[[1, 0.7, 0.4], [1, 0.5, 0.2], [1, 1, 1]], [[0.92, 0.86, 0.66], [0.75, 0.66, 0.42], [1, 1, 1]], [[0.42, 0.7, 0.6], [0.3, 0.55, 0.46], [1, 1, 1]], [[1, 0.64, 0.22], [0.55, 0.72, 0.2], [1, 1, 1]], [[0.6, 0.4, 1], [0.36, 0.2, 0.72], [1, 1, 1]]],
  ward: [[[0.9, 0.8, 0.62], [0.9, 0.8, 0.62], [1, 1, 1]], [[0.86, 0.85, 0.8], [0.95, 0.93, 0.86], [1.3, 1.3, 1.25]], [[0.5, 0.74, 0.62], [0.7, 0.9, 0.78], [0.85, 1.15, 1.05]], [[0.85, 0.68, 0.36], [0.9, 0.8, 0.5], [0.95, 0.72, 0.48]], [[0.6, 0.46, 0.95], [0.82, 0.7, 1], [0.55, 0.42, 0.85]]],
  rally: [[[1, 0.42, 0.1], [1, 0.8, 0.5], [1, 1, 1]], [[0.95, 0.8, 0.48], [1, 0.96, 0.84], [1, 1, 1]], [[0.38, 0.78, 0.6], [0.74, 0.95, 0.82], [1, 1, 1]], [[1, 0.55, 0.12], [0.82, 0.92, 0.4], [1, 1, 1]], [[0.66, 0.3, 1], [0.9, 0.76, 1], [1, 1, 1]]],
  curse: [[[0.3, 0.035, 0.05], [0.3, 0.035, 0.05], [1, 1, 1]], [[0.24, 0.22, 0.16], [0.5, 0.47, 0.38], [1.5, 2.4, 2]], [[0.07, 0.22, 0.15], [0.2, 0.4, 0.3], [0.7, 2, 1.5]], [[0.13, 0.2, 0.03], [0.35, 0.42, 0.1], [1.6, 1.7, 0.7]], [[0.22, 0.04, 0.34], [0.45, 0.2, 0.7], [0.9, 0.8, 2.2]]],
  judge: [[[1, 0.74, 0.36], [1, 0.95, 0.85], [1, 1, 1]], [[0.92, 0.88, 0.7], [1, 1, 0.95], [1.4, 1.4, 1.4]], [[0.45, 0.82, 0.68], [0.85, 1, 0.92], [0.8, 1.2, 1.1]], [[0.95, 0.7, 0.25], [1, 0.92, 0.6], [1.4, 1, 0.5]], [[0.7, 0.45, 1], [0.95, 0.88, 1], [0.6, 0.4, 1]]],
  ash: [[[1, 0.33, 0.08], [1, 0.33, 0.08], [1, 1, 1]], [[0.92, 0.84, 0.62], [1, 0.95, 0.8], [2.5, 2.45, 2.3]], [[0.34, 0.7, 0.55], [0.6, 0.9, 0.75], [1.1, 1.35, 1.2]], [[0.95, 0.55, 0.14], [0.8, 0.9, 0.35], [1.4, 1.6, 0.6]], [[0.62, 0.3, 1], [0.85, 0.7, 1], [0.45, 0.32, 0.75]]],
  mind: [[[0.62, 0.62, 0.85], [0.62, 0.62, 0.85], [1, 1, 1]], [[0.82, 0.8, 0.72], [0.95, 0.93, 0.85], [1, 1, 1]], [[0.48, 0.72, 0.66], [0.7, 0.9, 0.84], [1, 1, 1]], [[0.6, 0.74, 0.42], [0.8, 0.85, 0.55], [1, 1, 1]], [[0.62, 0.46, 1], [0.85, 0.75, 1], [1, 1, 1]]],
};

// A blow's smear (sT) and sparks (sA), each as colour then how much of it is mixed in.
const BLOW = {
  ember: { sT: [1, 1, 1, 0], sA: [1, 1, 1, 0] },
  hallowed: { sT: [1.15, 1.06, 0.82, 0.8], sA: [1.25, 1.12, 0.82, 0.85] },
  grave: { sT: [0.72, 1.12, 1.02, 0.8], sA: [0.62, 1.25, 1, 0.85] },
  wild: { sT: [1.18, 1, 0.62, 0.8], sA: [1.45, 1, 0.38, 0.6] },
  void: { sT: [0.9, 0.68, 1.35, 0.85], sA: [1.05, 0.55, 1.9, 0.9] },
};

const isStyle = (s) => typeof s === 'string' && STYLES.includes(s);

/**
 * The uniforms a level 1 look is drawn with for a style and a shape; an
 * unknown style is Ember and an unknown shape the look's first.
 * @param {string} look  one of LEVEL1_LOOKS
 * @param {string} [style]
 * @param {string} [shape]
 */
export function level1StyleUniforms(look, style, shape) {
  const i = Math.max(0, STYLES.indexOf(style));
  const [sC, sL, sK] = (LOOK[look] ?? LOOK.mend)[i];
  const base = BASE[STYLES[i]];
  return { sC, sL, sK, sP: base.sP, sM: base.sM, vr: Math.max(0, (SHAPES[look] ?? []).indexOf(shape)) };
}

/** The uniforms a weapon blow takes from a style: the smear's and the sparks' colour. */
export function blowStyleUniforms(style) {
  return BLOW[isStyle(style) ? style : STYLES[0]];
}

/** The style the campaign sets for everyone who has not chosen: what creatures always play. */
export function campaignStyle(campaign) {
  const s = campaign?.defaults?.[STYLE_KEY];
  return isStyle(s) ? s : STYLES[0];
}

const pickOf = (picks, key, k) => (picks?.[key] && typeof picks[key][k] === 'string' ? picks[key][k] : '');

/**
 * The style an ability plays in.
 * @param {object|null} campaign  Chronicle's `effect_looks`
 * @param {object|null} picks  the actor's own picks (flag `effectLooks`, from the page's token_effects)
 * @param {string} key  the ability's key (abilityLookKey of its name); '' asks for the hero's style for every ability
 * @param {boolean} hero  a hero's picks count only while offered; a creature's always do
 * @returns {string}
 */
export function styleFor(campaign, picks, key, hero) {
  let s = campaignStyle(campaign);
  const own = key ? campaign?.abilities?.[key]?.[STYLE_KEY] : null;
  if (isStyle(own)) s = own;
  const counts = (v) => isStyle(v) && (!hero || offered(campaign, STYLE_KEY, v));
  if (counts(pickOf(picks, EVERY, STYLE_KEY))) s = pickOf(picks, EVERY, STYLE_KEY);
  if (key && counts(pickOf(picks, key, STYLE_KEY))) s = pickOf(picks, key, STYLE_KEY);
  return s;
}

/**
 * The shape an ability plays in, '' for a look with one shape. A hero who
 * has not chosen plays the first shape offered, so a shape the Director
 * turned off is seen on no hero; a creature plays the first shape.
 * @param {object|null} campaign
 * @param {object|null} picks
 * @param {string} key
 * @param {string} look  mend, ward, judge or blade
 * @param {boolean} hero
 * @returns {string}
 */
export function shapeFor(campaign, picks, key, look, hero) {
  const all = SHAPES[look];
  if (!all) return '';
  const fits = (v) => all.includes(v);
  let s = (hero && all.find((x) => offered(campaign, SHAPE_KEY, x))) || all[0];
  const own = key ? campaign?.abilities?.[key]?.[SHAPE_KEY] : null;
  if (fits(own)) s = own;
  const mine = key ? pickOf(picks, key, SHAPE_KEY) : '';
  if (fits(mine) && (!hero || offered(campaign, SHAPE_KEY, mine))) s = mine;
  return s;
}

/**
 * Both answers for an ability the module has already named a look for.
 * @param {object} from
 * @param {string} from.name  the ability's name
 * @param {string} from.look  mend, ward, judge, blade or any other
 * @param {object|null} from.campaign
 * @param {object|null} from.picks
 * @param {boolean} from.hero
 * @returns {{style: string, shape: string}}
 */
export function heroLook({ name, look, campaign = null, picks = null, hero = false }) {
  const key = abilityLookKey(name);
  return { style: styleFor(campaign, picks, key, hero), shape: shapeFor(campaign, picks, key, look, hero) };
}
