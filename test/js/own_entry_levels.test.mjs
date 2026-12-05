// own_entry_editor.js: the level table of a homemade class. The form edits
// rows, gives and asks as text and counts; a save must hand back the ids and
// unknown keys of whatever it did not change, and the form must refuse what
// the server (internal/systems/entry_levels.go) would.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import vm from 'node:vm';

const here = path.dirname(fileURLToPath(import.meta.url));
const js = path.join(here, '..', '..', 'internal', 'plugins', 'entities', 'static', 'js');
const read = (f) => readFileSync(path.join(js, f), 'utf8');
const load = () => {
  const document = { readyState: 'complete', addEventListener() {}, querySelectorAll() { return []; } };
  const window = {};
  const sandbox = { window, document, Chronicle: { escapeHtml: (s) => String(s) }, JSON, Object, Array, String, Number, Math, Promise, DOMParser: class {} };
  vm.createContext(sandbox);
  vm.runInContext(read('own_entry_editor.js'), sandbox);
  vm.runInContext(read('own_entries.js'), sandbox);
  return { OE: window.ChronicleOwnEntry, Entries: window.ChronicleOwnEntries };
};
const { OE, Entries } = load();
const plain = (v) => JSON.parse(JSON.stringify(v));

// A class field whose creator step carries a level table, as the plan reports it.
const field = { facts: [], lists: [], abilities: [], budgetKey: '', budget: 0, label: 'Class', levels: { max: 10 } };

const TABLE = () => [
  { level: 1, gives: [{ id: 'g1abc123', kind: 'increase', stat: 'stamina', amount: 2 }, { id: 'g2abc123', kind: 'feature', name: 'Storm Surge', description: 'Wind.', rank: 3 }], extra_row_key: 'kept' },
  { level: 3, gives: [{ id: 'g3abc123', kind: 'ability', ability: { name: 'Crackle', distance: 'Ranged 5' } }],
    asks: [{ id: 'a1abc123', kind: 'skill', count: 1, from: ['Alertness', 'Lore'] },
      { id: 'a2abc123', kind: 'ability', count: 1, options: [{ name: 'Thunderhead', ability: { name: 'Thunderhead', effect: 'Boom.' } }, { name: 'Eye', ability: { name: 'Eye' } }] }] },
];
const klass = (levels) => ({ id: 5, name: 'Stormcaller', visibility: 'directors', status: 'accepted', properties: levels ? { levels } : {} });

test('an untouched table saves back exactly, ids and unknown keys included', () => {
  const d = OE.draftOf(klass(TABLE()), field);
  assert.equal(d.levels.length, 2);
  assert.deepEqual(plain(d.carried), {}, 'the table is not left among the kept parts');
  const out = OE.propsOf(d, field);
  assert.equal(out.error, undefined);
  assert.deepEqual(plain(out.props.levels), TABLE());
});

test('an edited give keeps its id and other keys; a changed kind or a new give gets none', () => {
  const d = OE.draftOf(klass(TABLE()), field);
  const feature = d.levels[0].gives[1];
  feature.description = 'Gale.';
  d.levels[0].gives[0].kind = 'feature';
  d.levels[0].gives[0].name = 'Hardy';
  d.levels[0].gives.push(OE.giveDraft({ kind: 'feature' }));
  d.levels[0].gives[2].name = 'New';
  const g = plain(OE.propsOf(d, field).props.levels[0].gives);
  assert.deepEqual(g[1], { id: 'g2abc123', kind: 'feature', name: 'Storm Surge', description: 'Gale.', rank: 3 });
  assert.deepEqual(g[0], { kind: 'feature', name: 'Hardy' }, 'a give of another kind is a new give');
  assert.deepEqual(g[2], { kind: 'feature', name: 'New' });
});

test('an ask keeps its id while its words and options change', () => {
  const d = OE.draftOf(klass(TABLE()), field);
  const [skill, pick] = d.levels[1].asks;
  skill.from = 'Alertness\n\n Lore \nHistory';
  skill.count = 2;
  pick.options.pop();
  const a = plain(OE.propsOf(d, field).props.levels[1].asks);
  assert.deepEqual(a[0], { id: 'a1abc123', kind: 'skill', count: 2, from: ['Alertness', 'Lore', 'History'] });
  assert.equal(a[1].id, 'a2abc123');
  assert.deepEqual(a[1].options, [{ name: 'Thunderhead', ability: { name: 'Thunderhead', effect: 'Boom.' } }]);
});

test('an ability option takes its name from the ability', () => {
  const d = OE.draftOf(klass(TABLE()), field);
  d.levels[1].asks[1].options[1].ab.name = 'Eye of the Gale';
  const o = plain(OE.propsOf(d, field).props.levels[1].asks[1].options[1]);
  assert.equal(o.name, 'Eye of the Gale');
  assert.equal(o.ability.name, 'Eye of the Gale');
});

test('rows go back in level order, and an emptied table sends none', () => {
  const d = OE.draftOf(klass(TABLE()), field);
  d.levels[0].level = 7;
  assert.deepEqual(plain(OE.propsOf(d, field).props.levels).map((r) => r.level), [3, 7]);
  d.levels = [];
  assert.equal('levels' in OE.propsOf(d, field).props, false);
});

test('a new row is the next free level and empty rows are refused', () => {
  const rows = OE.levelsDraft(TABLE());
  assert.equal(OE.nextLevel(rows, 10), 2);
  rows.push(...OE.levelsDraft([{ level: 2 }]));
  assert.equal(OE.nextLevel(rows, 10), 4);
  assert.equal(OE.nextLevel(rows, 4), 4);
  assert.equal(OE.nextLevel(OE.levelsDraft([{ level: 1 }, { level: 2 }]), 2), 0, 'every level up to max is taken');
  const msgs = OE.levelProblems(rows, 10).map((p) => p[0]);
  assert.deepEqual(plain(msgs), ['Level 2 gives and asks nothing. Add something, or remove the level.']);
});

test('the problems say what the server would refuse', () => {
  const bad = (levels, max) => OE.levelProblems(OE.levelsDraft(levels), max).map((p) => p[0]);
  assert.deepEqual(plain(OE.levelProblems(OE.levelsDraft(TABLE()), 10)), []);
  assert.deepEqual(plain(bad([{ level: 1, gives: [{ kind: 'feature' }] }])), ['Level 1: a feature it gives needs a name.']);
  assert.deepEqual(plain(bad([{ level: 1, gives: [{ kind: 'increase', stat: ' ', amount: 1 }] }])), ['Level 1: a stat increase needs the stat’s name.']);
  assert.deepEqual(plain(bad([{ level: 1, gives: [{ kind: 'ability', ability: {} }] }])), ['Level 1: give the ability a name.']);
  // When the system names the sheet's numbers, an increase raises one of them.
  const STATS = [{ key: 'stamina_max', label: 'Max Stamina' }, { key: 'might', label: 'Might' }];
  const picked = (stat) => plain(OE.levelProblems(OE.levelsDraft([{ level: 1, gives: [{ kind: 'increase', stat, amount: 1 }] }]), 10, STATS).map((p) => p[0]));
  assert.deepEqual(picked('stamina_max'), []);
  assert.deepEqual(picked(''), ['Level 1: pick the number the increase raises.']);
  assert.deepEqual(picked('stamina'), ['Level 1: the sheet has no number called “stamina”. Pick the number to raise.']);
  assert.deepEqual(plain(bad([{ level: 1, asks: [{ kind: 'skill', count: 1, from: [] }] }])), ['Level 1: a choice of skills needs at least one to pick from.']);
  assert.deepEqual(plain(bad([{ level: 1, asks: [{ kind: 'perk', count: 3, from: ['A', 'B'] }] }])), ['Level 1: it asks for 3 but offers only 2.']);
  assert.deepEqual(plain(bad([{ level: 1, asks: [{ kind: 'feature', count: 1, options: [{ name: '' }] }] }])), ['Level 1: every option needs a name.']);
  assert.deepEqual(plain(bad([{ level: 1, asks: [{ kind: 'feature', count: 1, options: [] }] }])), ['Level 1: a choice of features needs options to pick from.']);
  assert.deepEqual(plain(bad([{ level: 2, gives: [{ kind: 'feature', name: 'A' }] }, { level: 2, gives: [{ kind: 'feature', name: 'B' }] }])), ['Level 2 is in the table twice.']);
  assert.deepEqual(plain(bad([{ level: 11, gives: [{ kind: 'feature', name: 'A' }] }], 10)), ['Give each level row a number from 1 to 10.']);
  assert.deepEqual(plain(bad([{ gives: [{ kind: 'feature', name: 'A' }] }], 10)), ['Give each level row a number from 1 to 10.']);
});

test('problems() carries the table\'s, and only for a field that has one', () => {
  const d = OE.draftOf(klass([{ level: 1, gives: [{ kind: 'feature' }] }]), field);
  assert.ok(OE.problems(d, field).some((p) => p[1] && /feature it gives needs a name/.test(p[0])));
});

test('a row\'s heading counts gives and choices', () => {
  const [a, b] = OE.levelsDraft(TABLE());
  assert.equal(OE.levelHeading(a), 'Level 1 · 2 gives');
  assert.equal(OE.levelHeading(b), 'Level 3 · 1 give · 2 choices');
  assert.equal(OE.levelHeading(OE.levelsDraft([{ level: 4 }])[0]), 'Level 4 · nothing yet');
});

test('the ability forms of a table are listed in the order they are drawn', () => {
  const d = OE.draftOf(klass(TABLE()), field);
  const pool = OE.levelAbilities(d);
  assert.deepEqual(plain(pool.map((a) => a.name)), ['Crackle', 'Thunderhead', 'Eye']);
  assert.equal(new Set(pool.map((a) => a.uiKey)).size, 3, 'each form has its own paste state');
});

test('paste from an AI reads a level table, and says what is wrong with one', () => {
  const p = Object.create(Entries.Entries.prototype);
  p.cur = () => field;
  p.fields = [field];
  const fresh = () => { p.draft = OE.draftOf(null, field); p.abUi = {}; p.tryBuy = []; };
  fresh();
  const ok = JSON.stringify({ kind: 'system-entry', entry: undefined, name: 'Stormcaller', levels: TABLE() });
  assert.equal(p.readIn(ok), '');
  assert.equal(p.draft.levels.length, 2);
  assert.equal(OE.propsOf(p.draft, field).props.levels[1].asks[0].from.length, 2);
  fresh();
  assert.match(p.readIn(JSON.stringify({ name: 'X', levels: [{ level: 1, gives: [{ kind: 'feature' }] }] })), /feature it gives needs a name/);
  fresh();
  assert.match(p.readIn(JSON.stringify({ name: 'X', levels: 'lots' })), /list of rows/);
  p.cur = () => ({ ...field, levels: null });
  fresh();
  assert.match(p.readIn(JSON.stringify({ name: 'X', levels: TABLE() })), /no level table/);
});

test('the AI guide explains the level table only when the field has one', () => {
  const p = Object.create(Entries.Entries.prototype);
  p.system = 'Draw Steel';
  p.cur = () => field;
  assert.match(p.guide(), /levels is a list of rows, one per level from 1 to 10/);
  p.cur = () => ({ ...field, levels: null });
  assert.doesNotMatch(p.guide(), /levels/);
});

test('the Levels section shows for a field with a table and not otherwise', () => {
  const p = Object.create(Entries.Entries.prototype);
  p.lvOpen = {}; p.lvConfirm = null; p.abUi = {}; p.power = null;
  p.cur = () => field;
  const d = OE.draftOf(klass(TABLE()), field);
  const html = p.levelsHTML(d);
  assert.match(html, /<h3[^>]*>Levels<\/h3>/);
  assert.match(html, /Level 3/);
  assert.match(html, /Choose 1 skill; Choose 1 ability|Choose 1 skill/);
  assert.doesNotMatch(html, /Add an extra/);
  p.cur = () => ({ ...field, levels: null });
  assert.equal(p.levelsHTML(d), '');
});

test('a levels list that is not a table of rows rides back unchanged', () => {
  const d = OE.draftOf(klass([7, 8]), field);
  assert.equal(d.levels.length, 0);
  assert.deepEqual(plain(OE.propsOf(d, field).props.levels), [7, 8]);
});

test('a give or choice of a kind the table does not know is named as a problem', () => {
  const d = OE.draftOf(klass([{ level: 2, gives: [{ kind: 'bogus', name: 'X' }], asks: [{ kind: 'nope', count: 1, from: ['a'] }] }]), field);
  const msgs = OE.levelProblems(d.levels, 10).map((p) => p[0]).join(' | ');
  assert.match(msgs, /gives has a kind the table does not know: bogus/);
  assert.match(msgs, /choice has a kind the table does not know: nope/);
});
