// hero_styles.js: the styles a hero's effects play in and the shapes four
// looks come in, which look an ability plays, and who wins when several
// people chose. No DOM, so the Hero stage (stage_styles.js), Customize's
// Tokens and effects tab (effect_looks.js) and the node tests share it.
//
// The picks ride in the look maps condition looks already use, under the
// reserved keys the server checks (campaigns/hero_styles.go):
//   campaign effect_looks: defaults.style, offered.style, offered.shape,
//                          abilities[key].style and .shape
//   a page's token_effects: {"*": {style}} for every ability,
//                           {"<ability key>": {style, shape}} for one.
// Who wins, closest last: the campaign style, a look set on the ability, the
// hero's style, the hero's pick for that ability. A hero's pick counts only
// while the campaign offers it.
//
// The names, one-liners and shapes are the approved showcase's.

export const STYLE_KEY = 'style';
export const SHAPE_KEY = 'shape';
export const EVERY = '*';

/** The styles, the approved one first; i is the style's frame in the swatch picture. */
export const STYLES = [
  { slug: 'ember', name: 'Ember', note: 'Warm ember light, soft glowing motes, warm scars. The look as it was approved.' },
  { slug: 'hallowed', name: 'Hallowed', note: 'Pale bone-gold light, cold and dim, motes of white ash, scars of gold leaf.' },
  { slug: 'grave', name: 'Grave', note: 'Bone and verdigris, sickly teal-grey light, chips of bone, scars that rot.' },
  { slug: 'wild', name: 'Wild', note: 'Amber light and moss, motes of leaf and petal, iron turned to bark, scars that bark over.' },
  { slug: 'void', name: 'Void', note: 'Bruise-violet light in starless black, motes of star dust, scars that open onto nothing.' },
].map((s, i) => Object.assign(s, { i }));

const shape = (slug, name, note) => ({ slug, name, note });

/**
 * The looks a hero's ability can play. `does` is what the ability does,
 * said on the stage ({who} is the hero); `shapes` lists a look's shapes,
 * the approved one first.
 */
export const LOOKS = {
  mend: { name: 'Mending', does: 'an ally spends a Recovery', shapes: [
    shape('thread', 'Thread', 'The light crosses to the ally as a slow thread of breath.'),
    shape('hands', 'Hands', 'No thread: two uneven arcs of light close on the ally like cupped hands and press down, and light opens out from under them in a few short rays.'),
    shape('pillar', 'Pillar', 'Light stands up off the ally as a narrowing pillar, leaning away toward the top of the map and threaded with rising streaks.'),
  ] },
  ward: { name: 'Ward', does: 'an ally gains temporary Stamina', shapes: [
    shape('iron-ring', 'Iron ring', 'A broken ring of dark iron shards rushes in round the ally and locks.'),
    shape('rune-shell', 'Rune shell', 'A broken ring of invented glyphs rushes in round the ally, turning, locks with a glint and turns slowly while it holds.'),
    shape('bone-cage', 'Bone cage', 'Long curved bones close in over the ally like the bars of a cage, lock with a jolt and a kick of dust, and are eaten away.'),
  ] },
  rally: { name: 'Rally', does: 'an ally gains an edge', shapes: [] },
  curse: { name: 'Curse', does: 'an enemy takes a bane', shapes: [] },
  judge: { name: 'Judgment', does: 'an enemy is judged', shapes: [
    shape('sigil', 'Sigil', 'The sigil is written in the air over the target and dropped onto it.'),
    shape('brand', 'Brand', 'Nothing is written in the air: the sigil burns straight into the token from one point outward, behind a white-hot edge, with a lick of smoke.'),
    shape('chain', 'Chain', 'A heavy chain falls round the target in a double loop, tightens with a jolt and stays wrapped round it for the scene.'),
  ] },
  ash: { name: 'Ash step', does: '{who} steps away and back', shapes: [] },
  mind: { name: 'Mind spike', does: 'an enemy’s mind is struck', shapes: [] },
  blade: { name: 'Blade', does: 'a blade cuts across the target', shapes: [
    shape('clean-arc', 'Clean arc', 'One blade, one fast arc.'),
    shape('double-cut', 'Double cut', 'Two blades, one from each side, a beat apart, crossing the target in two cuts.'),
    shape('heavy-cleave', 'Heavy cleave', 'A broader, longer blade with a longer wind-up: a slower, heavier arc, a harder stop, a deeper wound and more blood.'),
  ] },
};

// The abilities each look plays for, by name, as the showcase lists them;
// the first look to name an ability wins. `does` overrides the look's line
// where the ability says it better.
const NAMED = {
  mend: ['Healing Grace', 'Sermon of Grace', 'Drain', 'My Life for Yours', 'The Gods Punish and Defend', 'Breath of Dawn Remembered', 'Revitalizing Limerick', 'Hungry Like the Wolf', 'Catch Breath'],
  ward: ['Faith Is Our Armor', 'Warrior’s Prayer', 'Iron', 'Repel', 'Skin Like Castle Walls', 'Inertial Shield', 'Furious Change', 'The Pack Defends', 'Shields of Essence', 'Not Yet!', 'Defend'],
  rally: ['Battle Cry', 'Advanced Tactics', 'Strike Now!', 'Now!', 'Inspiring Strike', 'Word of Guidance', 'Blessed Light', 'Perfect Clarity', 'Again', 'Remote Assistance', 'Harmonize', 'Rallying Cry', 'Focus Fire!', 'Gasping in Pain', 'Aid Attack', 'Coat the Blade', 'Star Power', 'Make Peace With Your God!'],
  curse: ['Word of Judgment', 'Corruption’s Curse', 'Sacrificial Offer', 'Every Step... Death!', 'Purifying Fire', 'Harsh Critic', 'Turnabout Is Fair Play', 'Feedback Loop', 'Weakening Brand', 'Raider’s Awe'],
  judge: ['Judgment', 'Mark', 'Overwatch', 'Mind Game', 'Setup'],
  ash: ['Black Ash Teleport', 'In All This Confusion', 'Subtle Relocation', 'Grasp of Beyond', 'Lightfall', 'Flip the Script', 'Blocking', 'Bodyswap', 'Pyre', 'Living Arrow', 'Phase Inversion Strike', 'Battle Grace'],
  mind: ['Mind Spike', 'Awe', 'Kinetic Pulse', 'Choke', 'Psychic Pulse', 'Arcane Disruptor', 'Stunning Blow', 'Behold the Face of Justice', 'Cutting Sarcasm', 'Witty Banter'],
};
const DOES = { lightfall: '{who} steps through light' };

/** The key an ability's picks are kept under, as the server keys it. */
export function abilityKey(name) {
  const k = String(name == null ? '' : name).toLowerCase().split(/\s+/).filter(Boolean).join(' ');
  return k.length > 80 || /[\u0000-\u001f\u007f]/.test(k) ? '' : k;
}
// A name as the table matches it: quotes and apostrophes, straight or
// curly, left out, so "Warrior's Prayer" and “Strike Now!” both match.
const plain = (name) => abilityKey(name).replace(/['"‘’“”]/g, '');
const BY_NAME = new Map();
for (const [look, names] of Object.entries(NAMED)) for (const n of names) if (!BY_NAME.has(plain(n))) BY_NAME.set(plain(n), look);

// Melee weapon blows that are not a blade, by name, as the Foundry module
// tells them apart; an unnamed melee weapon strike is a blade.
const NOT_BLADE = /\bdaggers?\b|\bknife\b|\bknives\b|\bstab(?:s|bed|bing)?\b|\bdirks?\b|hammers?\b|\bmaces?\b|\bfists?\b|\bslam(?:s|med|ming)?\b|\bclubs?\b|\bpunch\w*|\bmauls?\b|\bcudgels?\b|\bflails?\b|\bclaws?\b|\btalons?\b|\bbites?\b|\bjaws?\b|\bfangs?\b|\bgrab(?:s|bed|bing)?\b|\bgrappl\w*|\bbash\w*|\bhorns?\b|\bgor(?:e|es|ed|ing)\b|\bhoof\b|\bhooves\b|\bheadbutt\w*|\bkicks?\b|\bstomp\w*|\btrampl\w*|\btails?\b|\bstaffs?\b|\bstaves\b|\bram(?:s|med|ming)?\b|\bflurry of blows\b|\bnips?\b|\bchomps?\b|\bdevour\w*|\bbeaks?\b|\bspears?\b|\bpikes?\b|\blances?\b|\brapiers?\b|\bimpal\w*|\bskewer\w*|\bpierc\w*|\bstingers?\b|\bsting\b|\btentacles?\b|\btong(?:ue|ues)\b|\btonguelash\b|\bconstrict\w*|\bcoils?\b|\bentangl\w*|\bensnar\w*|\bwhips?\b/i;

function words(v) {
  const list = Array.isArray(v) ? v : String(v == null ? '' : v).split(',');
  return list.map((w) => String(w).trim().toLowerCase()).filter(Boolean);
}

/**
 * The look an ability plays, or '' when it has none of these: its name in
 * the showcase's list first, then a melee weapon strike is a blade.
 * @param {{name?: string, keywords?: string[]|string, distanceType?: string}} a
 */
export function lookOf(a) {
  if (!a || typeof a.name !== 'string') return '';
  const named = BY_NAME.get(plain(a.name));
  if (named) return named;
  const kw = words(a.keywords);
  if (['magic', 'psionic', 'area'].some((w) => kw.includes(w))) return '';
  if (!kw.includes('weapon') && !kw.includes('strike')) return '';
  const reach = String(a.distanceType || a.distance || '').toLowerCase();
  const melee = reach ? /melee/.test(reach) : kw.includes('melee');
  return melee && !NOT_BLADE.test(a.name) ? 'blade' : '';
}

// A list field holds JSON as text, or (from older writers) the list itself.
function listOf(v) {
  if (Array.isArray(v)) return v;
  if (typeof v !== 'string' || !v.trim()) return [];
  try { const j = JSON.parse(v); return Array.isArray(j) ? j : []; } catch { return []; }
}

/** The page's abilities that play one of the looks: [{ key, name, look }]. */
export function abilitiesOf(fields) {
  const out = [], seen = new Set();
  for (const a of listOf(fields && fields.abilities_json)) {
    const look = lookOf(a), key = look ? abilityKey(a.name) : '';
    if (!key || seen.has(key)) continue;
    seen.add(key);
    out.push({ key, name: a.name.trim().replace(/\s+/g, ' '), look });
  }
  return out;
}

/** What the ability does, said on the stage. */
export function doesOf(ab, who) {
  const line = DOES[ab.key] || (LOOKS[ab.look] ? LOOKS[ab.look].does : '');
  return line.replace('{who}', who || 'the hero');
}

export const isStyle = (s) => STYLES.some((x) => x.slug === s);
export const styleOf = (s) => STYLES.find((x) => x.slug === s) || STYLES[0];
export const shapesOf = (look) => (LOOKS[look] ? LOOKS[look].shapes : []);
export const shapeName = (look, s) => (shapesOf(look).find((x) => x.slug === s) || { name: s }).name;

/** Whether the campaign offers heroes style or shape v (k is STYLE_KEY or SHAPE_KEY); an absent list offers all. */
export function offered(campaign, k, v) {
  const l = campaign && campaign.offered && campaign.offered[k];
  return !Array.isArray(l) || l.includes(v);
}

/** The campaign style: what creatures and every hero who has not chosen play in. */
export function campaignStyle(campaign) {
  const s = campaign && campaign.defaults && campaign.defaults[STYLE_KEY];
  return isStyle(s) ? s : STYLES[0].slug;
}

/** The styles a hero may pick, in order: those offered, and the campaign style, which every hero has. */
export function stylesFor(campaign) {
  const camp = campaignStyle(campaign);
  return STYLES.filter((s) => s.slug === camp || offered(campaign, STYLE_KEY, s.slug));
}

/** The shapes of a look a hero may pick. */
export function shapesFor(campaign, look) {
  return shapesOf(look).filter((s) => offered(campaign, SHAPE_KEY, s.slug));
}

const pickOf = (picks, key, k) => (picks && picks[key] && typeof picks[key][k] === 'string' ? picks[key][k] : '');

/**
 * The style an ability plays in. key '' asks for the hero's style for every
 * ability. picks is the page's token_effects; a hero's picks count only
 * while offered, a creature's always.
 */
export function styleFor(campaign, picks, key, hero) {
  let s = campaignStyle(campaign);
  const ab = key && campaign && campaign.abilities && campaign.abilities[key] && campaign.abilities[key][STYLE_KEY];
  if (isStyle(ab)) s = ab;
  const counts = (v) => isStyle(v) && (!hero || offered(campaign, STYLE_KEY, v));
  if (counts(pickOf(picks, EVERY, STYLE_KEY))) s = pickOf(picks, EVERY, STYLE_KEY);
  if (key && counts(pickOf(picks, key, STYLE_KEY))) s = pickOf(picks, key, STYLE_KEY);
  return s;
}

/**
 * The shape an ability plays in, '' for a look with one shape. A hero who
 * has not chosen plays the first shape offered, so a shape the Director
 * turned off is seen on no hero.
 */
export function shapeFor(campaign, picks, key, look, hero) {
  const all = shapesOf(look);
  if (!all.length) return '';
  const fits = (v) => all.some((x) => x.slug === v);
  let s = ((hero && all.find((x) => offered(campaign, SHAPE_KEY, x.slug))) || all[0]).slug;
  const ab = campaign && campaign.abilities && campaign.abilities[key] && campaign.abilities[key][SHAPE_KEY];
  if (fits(ab)) s = ab;
  const mine = pickOf(picks, key, SHAPE_KEY);
  if (fits(mine) && (!hero || offered(campaign, SHAPE_KEY, mine))) s = mine;
  return s;
}
