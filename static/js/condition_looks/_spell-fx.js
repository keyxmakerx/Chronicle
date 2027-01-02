// Copied unchanged from the Chronicle Sync Foundry module (scripts/_spell-fx.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * Spell effects on the board: which spell an ability plays, which look wins
 * when someone has chosen one, the timing of each spell, and where it sits on
 * the screen. No Foundry and no drawing here, so tools/test-spell-fx.mjs runs
 * all of it. The picture is in _spell-fx-shader.mjs; the player in spell-fx.mjs.
 *
 * A spell is a shape (where it is) in an element (what it is made of) in a
 * look (matter, crisp light, or matter written first as a sigil), so six
 * shapes, four elements and three looks make 72 spells from the same pieces.
 * More looks are whole spells of their own (_spell-fx-strike-shader.mjs):
 * the comet and the lance, thrown or held from the caster to the target in
 * fire, frost, shadow and lightning, are the guess for a bolt and a beam; the
 * blast (an area blast on the target) and the spray (from the caster's hand)
 * are the guess for a burst and a cone in fire, frost and shadow. The painted
 * bolt (`painted`, and `painted-comet` for its long-comet fire) is a thrown
 * bolt drawn from painted pictures; it plays only when chosen.
 *
 * Looks follow the order condition looks use (_condition-variants.mjs), the
 * closest choice winning field by field: the ability's own guess, the world's
 * default look, the campaign's default, the campaign's pick for the ability,
 * then whoever used it (a hero's pick only when the campaign offers it).
 * Picks sit under the key `spell` in the same `effect_looks` and
 * `token_effects` fields the conditions use, as words like `frost-sigil`.
 */

import { abilityLookKey, offered } from './_condition-variants.js';

export const SHAPES = Object.freeze(['bolt', 'beam', 'cone', 'ring', 'burst', 'aura']);
export const ELEMENTS = Object.freeze(['fire', 'frost', 'lightning', 'shadow']);
export const LOOKS = Object.freeze(['matter', 'light', 'sigil']);
/**
 * The painted bolt's looks: `painted` throws its cracked-lava fire,
 * `painted-comet` its long comet; frost and shadow are the same in both.
 */
export const PAINTED_LOOKS = Object.freeze(['painted', 'painted-comet']);
/** The area looks: `blast` lands on the target for a burst, or goes off round the caster for a ring; `spray` leaves the caster's hand for a cone. */
export const AREA_LOOKS = Object.freeze(['blast', 'spray']);
/** The looks that are whole spells of their own, between the caster and one target. */
export const STRIKE_LOOKS = Object.freeze(['comet', 'lance', ...PAINTED_LOOKS, ...AREA_LOOKS]);
/** Every look a pick may name. */
export const ALL_LOOKS = Object.freeze([...LOOKS, ...STRIKE_LOOKS]);
/** Each element's number in the strike shaders. */
export const STRIKE_ELEMENTS = Object.freeze({ fire: 0, frost: 1, shadow: 2, lightning: 3 });
const DRAWN = ['fire', 'frost', 'shadow'];
/** The elements each strike look is drawn in: lightning only as a comet or a lance. */
const LOOK_ELEMENTS = Object.freeze({ comet: [...DRAWN, 'lightning'], lance: [...DRAWN, 'lightning'], painted: DRAWN, 'painted-comet': DRAWN, blast: DRAWN, spray: DRAWN });
/**
 * The shapes each can stand for. A comet or a lance goes from the caster to
 * a target; the painted bolt is only ever thrown; the blast is a burst
 * or a ring and the spray a cone.
 */
const LOOK_SHAPES = Object.freeze({ comet: ['bolt', 'beam', 'burst'], lance: ['bolt', 'beam', 'burst'], painted: ['bolt'], 'painted-comet': ['bolt'], blast: ['burst', 'ring'], spray: ['cone'] });
/** Looks that, on a shape or element they can't draw, play that shape's own guess rather than matter. */
const GUESS_INSTEAD = [...PAINTED_LOOKS, ...AREA_LOOKS];

/**
 * The elements a strike look is drawn in.
 * @param {string} look  one of STRIKE_LOOKS
 * @returns {string[]}
 */
export function strikeElements(look) {
  return Object.hasOwn(LOOK_ELEMENTS, look) ? [...LOOK_ELEMENTS[look]] : [];
}

/**
 * The shader program that draws a strike look in an element: lightning's
 * comet and lance are programs of their own, every other look one program
 * for all its elements.
 * @param {string} look  one of STRIKE_LOOKS
 * @param {string} element
 * @returns {string}
 */
export function strikeProgram(look, element) {
  return element === 'lightning' && (look === 'comet' || look === 'lance') ? `${look}-lightning` : look;
}

/** The key a spell pick is kept under in a look map, beside the condition keys. */
export const SPELL_KEY = 'spell';

/** The size of a token's radius in the shader's own units. */
export const TOKEN_RADIUS = 0.085;
/** How far a spell reaches from the caster and the target, in those units. */
const REACH = 1;

const DAMAGE_ELEMENT = {
  fire: 'fire',
  cold: 'frost',
  lightning: 'lightning',
  sonic: 'lightning',
  holy: 'lightning',
  acid: 'shadow',
  poison: 'shadow',
  corruption: 'shadow',
  psychic: 'shadow',
};

const NAME_ELEMENT = [
  ['fire', /fire|flame|burn|inferno|ember|scorch|blaze|immolat/i],
  ['frost', /frost|\bice\b|icy|cold|freez|chill|snow|glacier|blizzard/i],
  ['lightning', /lightning|thunder|shock|storm|spark|electr/i],
  ['shadow', /shadow|dark|necro|void|death|corrupt|curse|doom|blight/i],
];

/** Draw Steel's ability reach types that make a spell, and the shape each draws. */
const DISTANCE_SHAPE = {
  ranged: 'bolt',
  meleeRanged: 'bolt',
  line: 'beam',
  burst: 'ring',
  cube: 'burst',
  wall: 'beam',
  aura: 'aura',
  special: 'burst',
};

/**
 * The element an ability is made of: its first damage type that has one, else
 * a word in its name, else null (a plain weapon blow plays no spell).
 * @param {{damageTypes?: unknown[], name?: unknown}} info
 * @returns {string|null}
 */
export function elementOf({ damageTypes = [], name = '' } = {}) {
  for (const t of damageTypes) {
    const e = DAMAGE_ELEMENT[String(t).toLowerCase()];
    if (e) return e;
  }
  for (const [el, re] of NAME_ELEMENT) if (re.test(String(name))) return el;
  return null;
}

/**
 * The shape an ability's reach draws, or null when it is not a spell at a
 * distance (a melee blow or a self-only effect).
 * @param {unknown} distanceType
 * @returns {string|null}
 */
export function shapeOf(distanceType) {
  return DISTANCE_SHAPE[String(distanceType)] ?? null;
}

/**
 * The spell an ability plays, or null when it plays none: it needs a reach
 * that draws a shape and an element, and a shot from a weapon (ranged, weapon
 * and not magic) is no spell, so a dart or an arrow draws nothing.
 * @param {{distanceType?: unknown, damageTypes?: unknown[], name?: unknown, keywords?: Iterable<string>}} info
 * @returns {{shape: string, element: string}|null}
 */
export function spellFor({ distanceType, damageTypes = [], name = '', keywords = [] } = {}) {
  const shape = shapeOf(distanceType);
  const element = elementOf({ damageTypes, name });
  if (!shape || !element) return null;
  const words = new Set([...(keywords ?? [])].map((k) => String(k).toLowerCase()));
  if (shape === 'bolt' && words.has('weapon') && !words.has('magic')) return null;
  return { shape, element };
}

/**
 * Whether this person may see a chat card, and so the spell it plays. A
 * whispered or blind card from the GM must not draw its spell on a screen
 * that can't read the card. Foundry's own answer wins; without one, a card
 * whispered to others is hidden.
 * @param {{visible?: boolean, isContentVisible?: boolean, blind?: boolean, whisper?: string[], author?: {id?: string}}|null} message
 * @param {string} [userId]
 * @param {boolean} [isGM]
 * @returns {boolean}
 */
export function cardVisible(message, userId, isGM = false) {
  if (!message) return false;
  if (message.visible === false || message.isContentVisible === false) return false;
  if (typeof message.visible === 'boolean') return true;
  if (message.blind && !isGM) return false;
  const whisper = message.whisper ?? [];
  return !whisper.length || whisper.includes(userId) || message.author?.id === userId;
}

/**
 * The uuid of the ability a Draw Steel chat card is about. The card keeps it
 * on its parts: the `abilityUse` part, and the result parts, each carry
 * `abilityUuid`. A card with none (a roll that isn't an ability) gives null.
 * @param {{system?: {parts?: Iterable<{type?: string, abilityUuid?: unknown}>}}|null} message
 * @returns {string|null}
 */
export function abilityUuidOf(message) {
  const parts = [...(message?.system?.parts ?? [])];
  const part = parts.find((p) => p?.type === 'abilityUse' && typeof p.abilityUuid === 'string' && p.abilityUuid)
    ?? parts.find((p) => typeof p?.abilityUuid === 'string' && p.abilityUuid);
  return part ? part.abilityUuid : null;
}

/**
 * Every damage type named in an ability's data, in the order found. Draw
 * Steel keeps them in sets and lists called `types` (or a single `type`)
 * deep in the power roll effects; this walks the whole thing so a change in
 * where they sit still finds them.
 * @param {unknown} data
 * @returns {string[]}
 */
export function damageTypesIn(data) {
  const found = [];
  const seen = new Set();
  const walk = (node, depth) => {
    if (!node || typeof node !== 'object' || depth > 8 || seen.has(node)) return;
    seen.add(node);
    const entries = node instanceof Set || node instanceof Map ? [...node.entries()].map(([k, v]) => [node instanceof Set ? '' : k, v]) : Object.entries(node);
    for (const [key, value] of entries) {
      if ((key === 'types' || key === 'type') && value) {
        const list = typeof value === 'string' ? [value] : [...value];
        for (const v of list) if (typeof v === 'string' && v in DAMAGE_ELEMENT && !found.includes(v)) found.push(v);
      }
      walk(value, depth + 1);
    }
  };
  walk(data, 0);
  return found;
}

/**
 * A pick as words: `frost-sigil`, `bolt-fire`, `light`. Words may come in any
 * order; each must be a known shape, element or look, and a word that isn't
 * makes the whole pick unusable, so a typo never plays something else.
 * `painted-comet` is one look, read as one word wherever it stands
 * (`frost-painted-comet`); two looks named apart still spoil the pick.
 * @param {unknown} value
 * @returns {{shape?: string, element?: string, look?: string}|null}
 */
export function parseSpellPick(value) {
  if (typeof value !== 'string' || !value || value.length > 32) return null;
  const out = {};
  const words = value.toLowerCase().split('-');
  for (let i = 0; i < words.length; i++) {
    let word = words[i];
    if (word === 'painted' && words[i + 1] === 'comet') { word = 'painted-comet'; i++; }
    if (SHAPES.includes(word) && !out.shape) out.shape = word;
    else if (ELEMENTS.includes(word) && !out.element) out.element = word;
    else if (ALL_LOOKS.includes(word) && !out.look) out.look = word;
    else return null;
  }
  return Object.keys(out).length ? out : null;
}

/**
 * The spell an ability plays, after every choice has had its say.
 * @param {{shape: string, element: string, look?: string}} base  what the ability itself suggests
 * @param {object} [from]
 * @param {unknown[]} [from.abilityNames]  the ability's name (and its effect's)
 * @param {{looks?: object|null, hero?: boolean}|null} [from.caster]  who used it, with their page's picks
 * @param {object|null} [from.campaign]  Chronicle's `effect_looks`
 * @param {string} [from.worldLook]  the world's default look
 * @returns {{shape: string, element: string, look: string}}
 */
export function pickSpell(base, { abilityNames = [], caster = null, campaign = null, worldLook } = {}) {
  const out = { shape: base.shape, element: base.element, look: ALL_LOOKS.includes(base.look) ? base.look : guessLook(base.shape, base.element) };
  const apply = (pick) => {
    if (!pick) return;
    if (pick.shape) out.shape = pick.shape;
    if (pick.element) out.element = pick.element;
    if (pick.look) out.look = pick.look;
  };
  if (ALL_LOOKS.includes(worldLook)) out.look = worldLook;
  apply(parseSpellPick(campaign?.defaults?.[SPELL_KEY]));
  const keys = abilityNames.map(abilityLookKey).filter(Boolean);
  for (const key of keys) apply(parseSpellPick(campaign?.abilities?.[key]?.[SPELL_KEY]));
  const own = caster?.looks && typeof caster.looks === 'object' ? caster.looks : null;
  if (own) {
    for (const key of keys) {
      const v = own[key]?.[SPELL_KEY];
      if (parseSpellPick(v) && (!caster.hero || offered(campaign, SPELL_KEY, v))) apply(parseSpellPick(v));
    }
  }
  if (!strikeFits(out.shape, out.element, out.look)) out.look = GUESS_INSTEAD.includes(out.look) ? guessLook(out.shape, out.element) : 'matter';
  return out;
}

/** The look each shape suggests where that look is drawn in the element. */
const GUESS = { bolt: 'comet', beam: 'lance', burst: 'blast', ring: 'blast', cone: 'spray' };

/**
 * The look an ability's shape and element suggest before anyone chooses:
 * a thrown bolt is a comet, a beam a lance, a burst or a ring a blast and a
 * cone a spray, where that look is drawn in the element; everything else (an
 * aura, a lightning burst, ring or cone) is matter.
 * @param {string} shape
 * @param {string} element
 * @returns {string}
 */
export function guessLook(shape, element) {
  const look = Object.hasOwn(GUESS, shape) ? GUESS[shape] : null;
  return look && LOOK_ELEMENTS[look].includes(element) ? look : 'matter';
}

/**
 * Whether a look can be drawn for this shape and element. The comet and the
 * lance need a target to reach and an element they are drawn in, so a pick
 * of `comet` on a ring plays matter instead of nothing. The painted bolt is
 * only thrown, the blast only bursts (on a target or round the caster) and the spray only sprays; anywhere else
 * each plays what that shape would have guessed, so a world set to painted
 * still draws beams as lances.
 */
function strikeFits(shape, element, look) {
  if (!STRIKE_LOOKS.includes(look)) return true;
  return LOOK_ELEMENTS[look].includes(element) && LOOK_SHAPES[look].includes(shape);
}

/**
 * What a strike look plays when this computer can't draw it: the painted bolt
 * (no pictures yet, or its shader won't build) is thrown as a comet, and a
 * comet, a lance, a blast or a spray as matter.
 * @param {string} look
 * @returns {string}
 */
export function strikeFallback(look) {
  return PAINTED_LOOKS.includes(look) ? 'comet' : 'matter';
}

/**
 * What actually plays at a motion level. The strike looks hold the picture
 * still on the hit or throw sparks and smoke about, so below Full
 * motion (Calm, which a computer asking for reduced motion starts on) they
 * play their stand-in: the same shape and element as matter, the calmer
 * spell the board played before them.
 * @param {{shape: string, element: string, look: string}} spell
 * @param {'full'|'calm'|'off'} motion
 */
export function standIn(spell, motion) {
  return STRIKE_LOOKS.includes(spell.look) && motion !== 'full' ? { ...spell, look: 'matter' } : spell;
}

/** How long a strike look plays, in seconds: the gather, the hit, the linger and the fade. */
export const STRIKE_LENGTH = 2.8;
/** When a held strike reaches the target: the lance's beam arrives, the spray starts to pour over it. */
const HELD_HIT = { lance: 0.58, spray: 0.66 };
/**
 * When a thrown strike lands and how long it holds there; the painted bolt
 * flies faster than the comet, and the blast lands on its spot as fast.
 */
const THROWN = { comet: { hit: 0.92, hold: 0.1 }, painted: { hit: 0.8, hold: 0.09 }, 'painted-comet': { hit: 0.8, hold: 0.09 }, blast: { hit: 0.8, hold: 0.1 } };

/**
 * When the spell reaches the target: the comet lands, the lance's beam arrives.
 * @param {string} look  one of STRIKE_LOOKS
 */
export function strikeHitAt(look) {
  if (Object.hasOwn(THROWN, look)) return THROWN[look].hit;
  return Object.hasOwn(HELD_HIT, look) ? HELD_HIT[look] : THROWN.comet.hit;
}

/**
 * The spell's own clock at a moment of real time. A thrown one (and the
 * blast) stands almost still for a beat on the hit (a hit-stop) and then
 * catches up; the lance's and the spray's run straight.
 * @param {string} look  one of STRIKE_LOOKS
 * @param {number} t  seconds since it began
 */
export function strikeClock(look, t) {
  if (!Object.hasOwn(THROWN, look)) return t;
  const { hit, hold } = THROWN[look];
  const h = t - hit;
  if (h < 0) return t;
  return h < hold ? hit + h * 0.12 : t - hold * 0.88;
}

/** About when a matter bolt (spellScore) lands. */
export const MATTER_HIT = 0.92;
/** How long before its hit a later target's turn begins, how long after it an earlier one gives way, and how long that takes to fade. */
const TURN_LEAD = 0.24, TURN_TAIL = 0.62, TURN_FADE = 0.18;

/**
 * The part of a cast one target's turn plays, in seconds: the first winds up
 * in full, each after it starts just before its hit, and only the last is
 * left to fade by itself. A lone target plays the whole of it.
 * @param {number} hit  when it lands
 * @param {number} length
 * @param {number} index
 * @param {number} count
 * @returns {[number, number]}
 */
export function turnSpan(hit, length, index, count) {
  return [index > 0 ? Math.max(0, hit - TURN_LEAD) : 0, index < count - 1 ? Math.min(length, hit + TURN_TAIL) : length];
}

/** How much of the picture shows as a turn gives way to the next: 1, then down to 0. */
export function turnFade(t, to) {
  return Math.max(0, Math.min(1, (to - t) / TURN_FADE));
}

/**
 * Where an area with several targets is aimed: a burst at the middle of
 * them, a line or a cone at the farthest. One target is aimed at itself.
 * @param {string} shape
 * @param {{center: {x: number, y: number}}} caster
 * @param {object[]} targets  placed tokens, at least one
 */
export function areaAim(shape, caster, targets) {
  if (targets.length < 2) return targets[0];
  const far = (t) => Math.hypot(t.center.x - caster.center.x, t.center.y - caster.center.y);
  if (shape !== 'burst') return targets.reduce((a, b) => (far(b) > far(a) ? b : a));
  const sum = targets.reduce((m, t) => ({ x: m.x + t.center.x, y: m.y + t.center.y }), { x: 0, y: 0 });
  return { center: { x: sum.x / targets.length, y: sum.y / targets.length } };
}

/** A token's radius in the comet and lance's own units, the size they were drawn at. */
export const STRIKE_TOKEN = 34;
/** Where the caster sits in those units: where it stood on the approved page, so its noise falls the same. */
const STRIKE_CASTER = [170, 185];

/**
 * The numbers a comet or a lance needs to sit on the board, from the
 * spell's geometry (spellGeometry) and the height of its canvas in backing
 * pixels. Its units run down the screen, as the page's did.
 * @param {{org: number[], ppu: number, B: number[]}} geo
 * @param {number} height  the canvas height in backing pixels
 * @param {{caster?: number, target?: number}} [radii]  each token's radius over half a grid square (1 for a one-square token)
 */
export function strikeFrame(geo, height, radii = {}) {
  const k = STRIKE_TOKEN / TOKEN_RADIUS;
  const uPx = geo.ppu / k;
  const A = STRIKE_CASTER;
  const B = [A[0] + geo.B[0] * k, A[1] - geo.B[1] * k];
  const len = Math.hypot(B[0] - A[0], B[1] - A[1]);
  const D = len > 1e-6 ? [(B[0] - A[0]) / len, (B[1] - A[1]) / len] : [1, 0];
  // The hand sits just off the caster's edge, nearer on a short throw so it never passes the target.
  const reach = Math.min(46, len * 0.3);
  const F = [A[0] + D[0] * reach, A[1] + D[1] * reach];
  const uOrg = [geo.org[0] - A[0] * uPx, height - geo.org[1] - A[1] * uPx];
  const size = (r) => STRIKE_TOKEN * (Number.isFinite(r) && r > 0 ? r : 1);
  return { A, B, D, F, uOrg, uPx, rA: size(radii.caster), rB: size(radii.target) };
}

/**
 * How much of a spell this screen plays: the person's own choice for spells,
 * held down further by their motion level. Off wins; Calm plays it small.
 * @param {string} choice  the client setting: 'on', 'low' or 'off'
 * @param {'full'|'calm'|'off'} motion
 * @returns {'full'|'low'|'off'}
 */
export function spellLevel(choice, motion) {
  if (choice === 'off' || motion === 'off') return 'off';
  return choice === 'low' || motion === 'calm' ? 'low' : 'full';
}

/**
 * The notes of one spell, in seconds. g is when it leaves the caster: after
 * the gather, or once a sigil is written and held whole, so nothing is thrown
 * from a half-written circle.
 * @param {string} shape
 * @param {string} look
 * @returns {object[]}
 */
export function spellScore(shape, look) {
  const sigil = look === 'sigil';
  let g = sigil ? 0.95 : 0.34;
  const n = [];
  if (shape === 'bolt' && !sigil) g = 0.52;
  if (sigil) n.push({ at: 0, for: 0.62, do: 'sigil' }, { at: 0.62, for: g - 0.62, do: 'sigilheld' }, { at: g, for: 1.2, do: 'release' });
  else n.push({ at: 0, for: g, do: 'gather' });
  if (shape === 'bolt') {
    n.push({ at: g - 0.36, for: 0.36, do: 'charge' }, { at: g, for: 0.4, do: 'bolt' }, { at: g + 0.4, for: 2, do: 'burst', on: 'B' }, { at: g + 0.4, do: 'hold', for: 0.05 });
  } else if (shape === 'beam') n.push({ at: g, for: 1.15, do: 'beam' });
  else if (shape === 'cone') n.push({ at: g, for: 2.4, do: 'cone' });
  else if (shape === 'ring') n.push({ at: g, for: 2.2, do: 'ring' });
  else if (shape === 'burst') n.push({ at: g + 0.12, for: 2, do: 'burst', on: 'B' }, { at: g + 0.12, do: 'hold', for: 0.05 });
  else n.push({ at: g, for: 1.9, do: 'aura', on: 'B' });
  return n;
}

/**
 * Where a spell sits on this screen: the canvas rectangle that covers it,
 * and the numbers the picture needs to draw it at the board's own scale.
 * Positions are world pixels; `stage` is the board's transform (scale a and d,
 * offset tx and ty), so the answer follows a pan and a zoom when asked again.
 * @param {object} o
 * @param {number} o.gridSize  world pixels in one grid square
 * @param {{x:number,y:number}} o.caster
 * @param {{x:number,y:number}} [o.target]  defaults to the caster
 * @param {{a:number,d:number,tx:number,ty:number}} o.stage
 * @param {{w:number,h:number}} o.view  the screen, in CSS pixels
 * @param {number} [o.scale]  backing pixels per CSS pixel
 * @param {{left:number,top:number,width:number,height:number}} [o.rect]  keep this rectangle (the spell has started)
 */
export function spellGeometry({ gridSize, caster, target = caster, stage, view, scale = 1, rect }) {
  const toScreen = (p) => ({ x: stage.a * p.x + stage.tx, y: stage.d * p.y + stage.ty });
  const c = toScreen(caster), t = toScreen(target);
  // One unit is 1/TOKEN_RADIUS of a token's radius.
  const ppu = (gridSize * Math.abs(stage.a)) / (2 * TOKEN_RADIUS);
  let box = rect;
  if (!box) {
    const m = REACH * ppu;
    const left = Math.max(0, Math.floor(Math.min(c.x, t.x) - m)), top = Math.max(0, Math.floor(Math.min(c.y, t.y) - m));
    const right = Math.min(view.w, Math.ceil(Math.max(c.x, t.x) + m)), bottom = Math.min(view.h, Math.ceil(Math.max(c.y, t.y) + m));
    box = { left, top, width: Math.max(0, right - left), height: Math.max(0, bottom - top) };
  }
  const org = [(c.x - box.left) * scale, (box.top + box.height - c.y) * scale];
  const B = [(t.x - c.x) / ppu, -(t.y - c.y) / ppu];
  return { rect: box, org, ppu: ppu * scale, B, scale };
}

/**
 * The backing pixels per CSS pixel for a canvas of this size: sharp on a
 * dense screen, held down so one spell never costs more than its level's cap.
 * @param {number} width
 * @param {number} height
 * @param {number} dpr
 * @param {'full'|'low'} level
 * @returns {number}
 */
export function backingScale(width, height, dpr, level) {
  const cap = level === 'low' ? 450000 : 1500000;
  const want = level === 'low' ? Math.min(dpr, 0.75) : Math.min(dpr, 1.5);
  const area = Math.max(1, width * height);
  return Math.max(0.25, Math.min(want, Math.sqrt(cap / area)));
}

/**
 * What the picture needs for one frame from the notes sounding now: how far
 * through each part of the spell is (the player's `step` result, each with
 * its `note`, `k` and `age`).
 * @param {{note: {do: string, for?: number}, k: number, age: number}[]} sounding
 * @returns {object} shader uniforms for the spell's parts
 */
export function partUniforms(sounding) {
  const u = { uGather: [0, 0], uSigil: [-1, -1], uBolt: [0, 0], uBeam: [0, 0], uCone: -1, uRing: -1, uBurst: -1, uCharge: -1, uAura: [-1, 1] };
  for (const { note, k, age: a } of sounding) {
    const d = note.do;
    if (d === 'gather') u.uGather = [k, 1];
    else if (d === 'sigil') u.uSigil = [k, u.uSigil[1]];
    else if (d === 'sigilheld') { if (u.uSigil[1] < 0) u.uSigil = [1, -1]; }
    else if (d === 'release') u.uSigil = [1, a];
    else if (d === 'charge') u.uCharge = k;
    else if (d === 'bolt') u.uBolt = [k, k < 1 ? 1 : 0];
    else if (d === 'beam') u.uBeam = [Math.min(1, a / 0.12), 1 - Math.max(0, (a - 0.85) / 0.3)];
    else if (d === 'cone') u.uCone = a;
    else if (d === 'ring') u.uRing = a;
    else if (d === 'burst') u.uBurst = a;
    else if (d === 'aura') u.uAura = [a, note.for];
  }
  return u;
}
