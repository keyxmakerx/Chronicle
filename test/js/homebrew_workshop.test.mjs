// homebrew_workshop.test.mjs: the pure helpers of the Homebrew Workshop. The
// widget file is loaded in a bare vm context with a stubbed Chronicle, the
// way the server ships it, and its exported helpers are driven directly.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const plugin = join(here, '..', '..', 'internal', 'plugins', 'homebrew');
const src = readFileSync(join(plugin, 'static', 'js', 'homebrew_workshop.js'), 'utf8');

function load() {
  const registered = {};
  const sandbox = { window: {}, Chronicle: { register: (n, i) => { registered[n] = i; } }, document: {}, console };
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  return { H: sandbox.window.HomebrewWorkshop, registered };
}

const plain = (o) => JSON.parse(JSON.stringify(o));

function sample() {
  return {
    parts: [
      { key: 'need', kind: 'tracker', label: 'Need', see: 'party', data: { shape: 'count', min: 0, max: 5 } },
      { key: 'doom', kind: 'clock', label: 'Doom', see: 'director', data: { shape: 'clock', max: 6 } }
    ],
    rules: [
      { when: { event: 'tracker.reached', part: 'need', args: { value: 4 } }, timing: 'now',
        then: [{ action: 'tick', part: 'doom', args: {} }, { action: 'set', part: 'need', args: { to: 0 } }] },
      { when: { event: 'moon', part: '', args: {} }, timing: 'held', then: [{ action: 'step', part: 'need', args: { by: 1 } }] }
    ],
    layout: {}
  };
}

test('the widget registers once under its mount name', () => {
  const { registered } = load();
  assert.deepEqual(Object.keys(registered), ['homebrew-workshop']);
  assert.equal(typeof registered['homebrew-workshop'].init, 'function');
  assert.equal(typeof registered['homebrew-workshop'].destroy, 'function');
});

test('a part key is made from its label and never repeats', () => {
  const { H } = load();
  const go = readFileSync(join(plugin, 'validate.go'), 'utf8');
  const keyRe = new RegExp(/keyRe = regexp\.MustCompile\(`([^`]+)`\)/.exec(go)[1]);
  const cases = [
    ['New tracker', [], 'new-tracker'],
    ['New tracker', ['new-tracker'], 'new-tracker-2'],
    ['New tracker', ['new-tracker', 'new-tracker-2'], 'new-tracker-3'],
    ['  !!  ', [], 'part'],
    ['Ünïcode Ink', [], 'n-code-ink'],
    ['x'.repeat(80), [], 'x'.repeat(32)]
  ];
  for (const [label, taken, want] of cases) {
    const got = H.partKey(label, taken);
    assert.equal(got, want, label);
    assert.ok(keyRe.test(got) && got.length <= 40, `${got} is a key the server accepts`);
  }
});

test('cards come from the doc: one per part, When and Then', () => {
  const { H } = load();
  const doc = sample();
  const ids = plain(H.cardsOf(doc).map((c) => c.id));
  assert.deepEqual(ids, ['r0', 'r0.0', 'r0.1', 'r1', 'r1.0', 'p:need', 'p:doom']);
  // The ids are the layout keys the server keeps.
  const go = readFileSync(join(plugin, 'validate.go'), 'utf8');
  const ruleRe = new RegExp(/ruleCardRe = regexp\.MustCompile\(`([^`]+)`\)/.exec(go)[1]);
  ids.filter((id) => id[0] === 'r').forEach((id) => assert.ok(ruleRe.test(id), id));
});

test('a card sits where the layout puts it, else in its column without overlap', () => {
  const { H } = load();
  const doc = sample();
  doc.layout = { 'p:doom': { x: 900, y: 12 } };
  const cards = H.cardsOf(doc);
  const at = Object.fromEntries(cards.map((c) => [c.id, plain(c.pos)]));
  assert.deepEqual(at['p:doom'], { x: 900, y: 12 });
  assert.ok(at['r0'].x < at['r0.0'].x && at['r0.0'].x < at['p:need'].x, 'When, Then and Part columns run left to right');
  assert.ok(at['r0.1'].y > at['r0.0'].y, 'a rule\'s Thens stack downwards');
  assert.ok(at['r1'].y > at['r0.1'].y, 'the next rule starts below the last Then');
});

test('edges run from a part to its When, the When to its Thens, and each Then to its part', () => {
  const { H } = load();
  assert.deepEqual(plain(H.edgesOf(sample())), [
    ['p:need', 'r0'], ['r0', 'r0.0'], ['r0.0', 'p:doom'], ['r0', 'r0.1'], ['r0.1', 'p:need'],
    ['r1', 'r1.0'], ['r1.0', 'p:need']
  ]);
});

test('shapes and args read as words', () => {
  const { H } = load();
  assert.equal(H.shapeText({ shape: 'clock', max: 6 }), 'Clock of 6 segments');
  assert.equal(H.shapeText({ shape: 'steps', steps: [{ name: 'Calm' }, { name: 'Angry' }] }), 'Named steps: Calm, Angry');
  assert.equal(H.shapeText({ shape: 'count', min: 0, max: 5 }), 'A number, 0 to 5');
  assert.equal(H.shapeText({ shape: 'count' }), 'A number, no limits');
  assert.equal(H.shapeText({ shape: 'count', min: 1 }), 'A number, 1 to no highest');
  const fields = [{ name: 'by', label: 'By', type: 'whole' }, { name: 'note', label: 'Note', type: 'text' }];
  assert.equal(H.argsText(fields, { by: 2 }), 'By 2');
  assert.equal(H.argsText(fields, { by: 0, note: 'x' }), 'By 0, Note: x');
  assert.equal(H.argsText(fields, {}), '');
  assert.equal(H.argsText(undefined, { by: 1 }), '');
});

test('only parts of a kind the event or action takes are offered', () => {
  const { H } = load();
  const doc = sample();
  assert.deepEqual(H.compatible(doc, { partKinds: ['clock'] }).map((p) => p.key), ['doom']);
  assert.deepEqual(H.compatible(doc, { partKinds: ['tracker', 'clock'] }).map((p) => p.key), ['need', 'doom']);
  assert.deepEqual(plain(H.compatible(doc, { partKinds: [] })), []);
  assert.deepEqual(plain(H.compatible(doc, null)), []);
});

test('removing a part takes the rules and steps that used it, and says so', () => {
  const { H } = load();
  const doc = sample();
  const gone = H.removePart(doc, 'need');
  assert.deepEqual(plain(gone), { rules: 1, steps: 1 });
  assert.deepEqual(doc.parts.map((p) => p.key), ['doom']);
  assert.equal(doc.rules.length, 1);
  assert.equal(doc.rules[0].when.event, 'moon');
  assert.deepEqual(plain(doc.rules[0].then), []);
});

test('new trackers and clocks start with shapes the server accepts', () => {
  const { H } = load();
  assert.deepEqual(plain(H.defaultData('clock')), { shape: 'clock', max: 6 });
  assert.deepEqual(plain(H.defaultData('tracker')), { shape: 'count', min: 0, max: 5 });
  assert.deepEqual(plain(H.defaultData('creature-mark')), {});
  const go = readFileSync(join(here, '..', '..', 'internal', 'plugins', 'trackers', 'validate.go'), 'utf8');
  const num = (name) => Number(new RegExp(name + '\\s*=\\s*(\\d+)').exec(go)[1]);
  const seg = H.defaultData('clock').max;
  assert.ok(seg >= num('MinSegments') && seg <= num('MaxSegments'));
});

test('a new When or Then starts with every whole-number field at 1', () => {
  const { H } = load();
  assert.deepEqual(plain(H.startArgs({ fields: [{ name: 'by', label: 'By', type: 'whole' }, { name: 'note', label: 'Note', type: 'text' }] })), { by: 1 });
  assert.deepEqual(plain(H.startArgs({ fields: [{ name: 'value', type: 'whole' }, { name: 'every', type: 'whole', optional: true }] })), { value: 1 },
    'an optional field starts empty, since 1 would mean something there');
  assert.deepEqual(plain(H.startArgs({})), {});
  assert.deepEqual(plain(H.startArgs(null)), {});
});

test('a new card is moved down until it covers no other card', () => {
  const { H } = load();
  const doc = sample();
  doc.layout = { 'p:need': { x: 600, y: 40 }, 'p:doom': { x: 600, y: 150 } };
  const spot = plain(H.freeSpot(doc, { x: 610, y: 50 }));
  assert.equal(spot.x, 610);
  assert.ok(spot.y >= 250, `moved below both parts, got ${spot.y}`);
  assert.deepEqual(plain(H.freeSpot(doc, { x: 2000, y: 50 })), { x: 2000, y: 50 }, 'an empty place is kept');
});

// The catalog the trackers adapter registers, as the live preview reads it.
const CAT = {
  parts: [{ name: 'tracker', label: 'Tracker', preview: 'shape' }, { name: 'clock', label: 'Clock', preview: 'shape' },
    { name: 'creature-mark', label: 'Creature mark', forceSee: 'director' }],
  events: [{ name: 'tracker.reached', label: 'A tracker reaches', partKinds: ['tracker', 'clock'], preview: { op: 'reach', arg: 'value' } },
    { name: 'moon', label: 'The moon turns' }],
  actions: [{ name: 'step', label: 'Step a tracker', partKinds: ['tracker', 'clock'], preview: { op: 'add', arg: 'by' } },
    { name: 'set', label: 'Set a tracker', partKinds: ['tracker', 'clock'], preview: { op: 'set', arg: 'to' } },
    { name: 'tick', label: 'Tick a clock', partKinds: ['clock'], preview: { op: 'add' } },
    { name: 'rise-as-variant', label: 'Rise as its variant', partKinds: ['creature-mark'], clientRun: true }]
};

test('the preview keeps a shape\'s bounds and bands as the trackers ledger does', () => {
  const { H } = load();
  const cases = [
    [{ shape: 'count', min: 0, max: 5 }, 9, 5], [{ shape: 'count', min: 0, max: 5 }, -2, 0],
    [{ shape: 'count' }, -7, -7], [{ shape: 'count', max: 3 }, -7, -7], [{ shape: 'count', min: 2 }, 900, 900],
    [{ shape: 'clock', max: 6 }, 8, 6], [{ shape: 'clock', max: 6 }, -1, 0],
    [{ shape: 'steps', steps: [{ name: 'a' }, { name: 'b' }, { name: 'c' }] }, 5, 2]
  ];
  for (const [d, v, want] of cases) assert.equal(H.clampV(d, v), want, JSON.stringify(d) + ' ' + v);
  assert.deepEqual(plain(H.bounds({ shape: 'count' })), { lo: 0, hi: null, floor: false });
  const banded = { shape: 'count', max: 5, bands: [{ at: 4, text: 'Changes on the 24th' }, { at: 2, text: 'Bane to resist' }] };
  assert.equal(H.nowText(banded, 1), '');
  assert.equal(H.nowText(banded, 3), 'Bane to resist');
  assert.equal(H.nowText(banded, 5), 'Changes on the 24th');
  assert.equal(H.nowText({ shape: 'steps', steps: [{ name: 'Calm', text: '' }, { name: 'Angry', text: 'Attacks' }] }, 1), 'Angry: Attacks');
});

test('a new preview starts each numbered part at its lowest and leaves other kinds alone', () => {
  const { H } = load();
  const doc = sample();
  doc.parts.push({ key: 'mark', kind: 'creature-mark', label: 'Mark', see: 'director', data: {} });
  doc.parts[0].data.min = 1;
  const st = H.simStart(doc, CAT);
  assert.deepEqual(plain(st.v), { need: 1, doom: 0 });
  doc.parts[0].data.max = 0; doc.parts[0].data.min = -3;
  st.v.need = 4;
  H.simSync(doc, CAT, st);
  assert.equal(st.v.need, 0, 'a changed shape re-clamps');
  doc.parts.shift();
  H.simSync(doc, CAT, st);
  assert.deepEqual(plain(st.v), { doom: 0 }, 'a removed part is dropped');
});

test('stepping a part runs the rules that watch it, in order, and lights their cards', () => {
  const { H } = load();
  const doc = sample();
  const st = H.simStart(doc, CAT);
  let lit = [];
  for (let i = 0; i < 3; i++) lit = H.simNudge(doc, CAT, st, 'need', 1);
  assert.equal(st.v.need, 3);
  assert.deepEqual(plain(lit), ['p:need'], 'nothing watches 3');
  lit = H.simNudge(doc, CAT, st, 'need', 1);
  // Reaching 4 ticks Doom, then sets Need back to 0.
  assert.deepEqual(plain(lit), ['p:need', 'r0', 'r0.0', 'p:doom', 'r0.1', 'p:need']);
  assert.deepEqual(plain(st.v), { need: 0, doom: 1 });
  assert.match(st.log.at(-1), /Set a tracker: Need 4 to 0/);
  assert.deepEqual(plain(H.simNudge(doc, CAT, st, 'need', -1)), ['p:need'], 'a step past the floor is lost');
  assert.equal(st.v.need, 0);
});

test('a reach fires when the number lands on its value or moves past it, either way', () => {
  const { H } = load();
  const doc = sample();
  doc.rules[0].then = [{ action: 'tick', part: 'doom', args: {} }];
  const st = H.simStart(doc, CAT);
  H.simSetTo(doc, CAT, st, 'need', 5);
  assert.equal(st.v.doom, 1, 'jumping past 4 counts');
  H.simSetTo(doc, CAT, st, 'need', 2);
  assert.equal(st.v.doom, 2, 'coming down past 4 counts');
  assert.equal(H.simSetTo(doc, CAT, st, 'need', 2), null, 'already there');
  assert.equal(H.simSetTo(doc, CAT, st, 'need', 9), null, 'past the top');
});

// The server's crossesMark test uses the same cases, so the preview and the
// table fire on the same moves.
test('"again every" repeats a reach upward, matching the server', () => {
  const { H } = load();
  const cases = [
    [2, 3, 3, 0, true], [1, 5, 3, 0, true], [5, 3, 3, 0, true], [4, 1, 3, 0, true],
    [3, 4, 3, 0, false], [0, 2, 3, 0, false], [3, 3, 3, 0, false], [3, 2, 3, 0, false],
    [5, 6, 3, 3, true], [8, 9, 3, 3, true], [6, 7, 3, 3, false], [4, 5, 3, 3, false],
    [0, 1, 3, 3, false], [2, 3, 3, 3, true], [1, 20, 3, 3, true],
    [7, 6, 3, 3, true], [10, 9, 3, 3, true], [6, 5, 3, 3, false], [4, 2, 3, 3, true], [3, 1, 3, 3, false],
    [2, 1, 3, 3, false], [-6, -3, 3, 3, false], [-1, 0, 0, 2, true], [1, 2, 0, 2, true], [2, 3, 0, 2, false],
    [4, 5, 3, 1, true], [1, 2, 3, 1, false]
  ];
  for (const [was, to, at, every, want] of cases) {
    assert.equal(H.crossesMark(was, to, at, every), want, `from ${was} to ${to}, at ${at} every ${every}`);
  }
  const cat = JSON.parse(JSON.stringify(CAT));
  cat.events[0].preview.every = 'every';
  const doc = sample();
  doc.parts[0].data = { shape: 'count', min: 0, max: 12 };
  doc.rules[0] = { when: { event: 'tracker.reached', part: 'need', args: { value: 3, every: 3 } }, timing: 'now',
    then: [{ action: 'tick', part: 'doom', args: {} }] };
  const st = H.simStart(doc, cat);
  for (let i = 0; i < 9; i++) H.simNudge(doc, cat, st, 'need', 1);
  assert.equal(st.v.doom, 3, 'one rule ticks at 3, 6 and 9');
});

test('a part can use a tracker already kept on pages', () => {
  const { H } = load();
  const kinds = [
    { name: 'the Hunger', shape: 'count', min: 0, max: 3, steps: [], bands: [{ at: 1, text: 'Restless' }] },
    { name: 'Doom', shape: 'clock', max: 6, steps: [], bands: [] },
    { name: 'Eye opened', shape: 'steps', steps: [{ name: 'Not yet' }, { name: 'Open' }], bands: [] },
    { name: 'Kept', shape: 'count', managed: true }
  ];
  assert.deepEqual(plain(H.linkable(kinds, false)), ['Eye opened', 'the Hunger'], 'tracker parts: hand-made, not clocks, by name');
  assert.deepEqual(plain(H.linkable(kinds, true)), ['Doom']);
  assert.deepEqual(plain(H.linkable(null, false)), []);
  const d = H.linkData(kinds[0]);
  assert.deepEqual(plain(d), { link: 'the Hunger', shape: 'count', min: 0, max: 3, bands: [{ at: 1, text: 'Restless' }] });
  assert.equal(H.shapeText(d), 'Uses the Hunger, kept on pages');
  // The copied shape lets the preview act the linked tracker out.
  const doc = sample();
  doc.parts[0].data = d;
  const st = H.simStart(doc, CAT);
  H.simNudge(doc, CAT, st, 'need', 9);
  assert.equal(st.v.need, 3, 'clamped to the page tracker\'s top');
});

test('a rule timed for later waits until it is run', () => {
  const { H } = load();
  const doc = sample();
  doc.rules[0].timing = 'held';
  const st = H.simStart(doc, CAT);
  H.simSetTo(doc, CAT, st, 'need', 4);
  assert.equal(st.v.doom, 0);
  assert.deepEqual(plain(st.waiting.map((w) => [w.rule, w.what, w.timing])), [[0, 'A tracker reaches: Need', 'held']]);
  // Removing an earlier rule keeps the waiting one pointing at itself.
  doc.rules.unshift({ when: { event: 'moon', part: '', args: {} }, timing: 'now', then: [] });
  H.simSync(doc, CAT, st);
  assert.equal(st.waiting[0].rule, 1);
  const lit = H.simRunWaiting(doc, CAT, st, 0);
  assert.deepEqual(plain(lit), ['r1', 'r1.0', 'p:doom', 'r1.1', 'p:need']);
  assert.deepEqual(plain(st.v), { need: 0, doom: 1 });
  assert.equal(st.waiting.length, 0);
});

test('a When from outside the recipe is a button, and actions it can\'t act out say what they would do', () => {
  const { H } = load();
  const doc = sample();
  doc.parts.push({ key: 'mark', kind: 'creature-mark', label: 'Mark', see: 'director', data: {} });
  doc.rules[1].then.push({ action: 'rise-as-variant', part: 'mark', args: {} });
  assert.deepEqual(plain(H.firable(doc, CAT)), [1]);
  const st = H.simStart(doc, CAT);
  assert.deepEqual(plain(H.simFire(doc, CAT, st, 1)), ['r1'], 'a held rule only waits');
  assert.equal(st.waiting.length, 1);
  doc.rules[1].timing = 'now';
  const lit = H.simFire(doc, CAT, st, 1);
  assert.deepEqual(plain(lit), ['r1', 'r1.0', 'p:need', 'r1.1']);
  assert.equal(st.v.need, 1);
  assert.equal(st.log.at(-1), 'You would be asked to run: Rise as its variant, Mark');
});

test('a rule that ends in an action marked as your call waits, though it is timed for now', () => {
  const { H } = load();
  const doc = sample();
  const cat = { ...CAT, actions: CAT.actions.concat([{ name: 'deck.shuffle-back', label: 'Shuffle the used pile back into a deck', waits: true }]) };
  doc.rules[0].then.push({ action: 'deck.shuffle-back', part: '', args: { deck: 'Omens' } });
  const st = H.simStart(doc, cat);
  H.simSetTo(doc, cat, st, 'need', 4);
  assert.equal(st.v.doom, 0, 'nothing ran: at the table the whole rule is held');
  assert.deepEqual(plain(st.waiting.map((w) => [w.rule, w.timing])), [[0, 'held']]);
  assert.equal(st.log.at(-1), 'A tracker reaches: Need, waits for you to run it');
  H.simRunWaiting(doc, cat, st, 0);
  assert.equal(st.v.doom, 1, 'running it does every step');
  assert.equal(st.waiting.length, 0);
});

test('an action with its own line says it in the preview, filled from its args and part', () => {
  const { H } = load();
  const draw = { name: 'deck.draw', label: 'Draw cards for the hero', partKinds: ['deck'], waits: true,
    fields: [{ name: 'count', label: 'Cards', type: 'whole' }], says: 'draws {count} from {part}' };
  const cat = { ...CAT, parts: CAT.parts.concat([{ name: 'deck', label: 'Deck', forceSee: 'director' }]), actions: CAT.actions.concat([draw]) };
  const omens = { key: 'omens', kind: 'deck', label: 'Omens', see: 'director', data: { deckId: 'd1', name: 'Omens' } };
  const cases = [
    [{ action: 'deck.draw', part: 'omens', args: { count: 2 } }, omens, 'draws 2 from Omens'],
    [{ action: 'deck.draw', part: 'omens', args: {} }, omens, 'draws  from Omens'],
    [{ action: 'step', part: 'need', args: { by: 1 } }, null, '']
  ];
  for (const [d, tp, want] of cases) assert.equal(H.saysText(cat.actions.filter((a) => a.name === d.action)[0], d, tp), want);
  const doc = sample();
  doc.parts.push(omens);
  doc.rules[1].then = [{ action: 'deck.draw', part: 'omens', args: { count: 2 } }];
  const st = H.simStart(doc, cat);
  H.simFire(doc, cat, st, 1);
  H.simRunWaiting(doc, cat, st, 0);
  assert.equal(st.log.at(-1), 'At the table this would: draws 2 from Omens');
});

test('rules that set each other off stop instead of hanging the page', () => {
  const { H } = load();
  const doc = sample();
  doc.parts[0].data = { shape: 'count' };
  doc.rules = [
    { when: { event: 'tracker.reached', part: 'need', args: { value: 1 } }, timing: 'now', then: [{ action: 'set', part: 'need', args: { to: 0 } }] },
    { when: { event: 'tracker.reached', part: 'need', args: { value: 0 } }, timing: 'now', then: [{ action: 'set', part: 'need', args: { to: 1 } }] }
  ];
  const st = H.simStart(doc, CAT);
  H.simNudge(doc, CAT, st, 'need', 1);
  assert.match(st.log.at(-1), /^Stopped after 50 steps/);
  assert.ok(st.log.length <= 40, 'the log stays short');
});

test('a named drawer button is a preview button that says its name, and starts with no name', () => {
  const { H } = load();
  const cat = Object.assign({}, CAT, { events: CAT.events.concat([{ name: 'button.pressed', label: 'A drawer button is pressed',
    fields: [{ name: 'button', label: 'Button', type: 'text' }], pressArg: 'button' }]) });
  assert.deepEqual(plain(H.startArgs(cat.events.at(-1))), {}, 'a text field starts empty, for the Director to name');
  const doc = { parts: [{ key: 'need', kind: 'tracker', label: 'Need', see: 'party', data: { shape: 'count', min: 0, max: 5 } }],
    rules: [{ when: { event: 'button.pressed', part: '', args: { button: 'Dose' } }, timing: 'now', then: [{ action: 'set', part: 'need', args: { to: 0 } }] },
      { when: { event: 'button.pressed', part: '', args: {} }, timing: 'now', then: [] },
      { when: { event: 'moon', part: '', args: {} }, timing: 'now', then: [] }] };
  assert.deepEqual(plain(H.firable(doc, cat)), [0, 1, 2]);
  assert.equal(H.whenText(doc, cat, doc.rules[0]), 'A drawer button is pressed: Dose');
  assert.equal(H.whenText(doc, cat, doc.rules[1]), 'A drawer button is pressed');
  assert.equal(H.whenText(doc, cat, doc.rules[2]), 'The moon turns');
  const st = H.simStart(doc, cat);
  H.simSetTo(doc, cat, st, 'need', 3);
  H.simFire(doc, cat, st, 0);
  assert.equal(st.v.need, 0);
  assert.equal(st.log.at(-1), 'Set a tracker: Need 3 to 0');
});

test('a step with a list of effects reads as words, and the single-value fields step aside', () => {
  const { H } = load();
  const sheet = { name: 'sheet.change', label: "Change the hero's sheet", says: "changes the hero's {field}: {by}{condition}",
    fields: [{ name: 'field', label: 'Field', type: 'text' }, { name: 'by', label: 'By', type: 'whole', optional: true },
      { name: 'effects', label: 'Effects', type: 'list', optional: true }] };
  const list = [{ field: 'stamina_current', by: 5 }, { field: 'stamina_current', by: -2 }, { field: 'conditions_json', condition: 'dazed' }];
  assert.equal(H.listText(list), 'stamina_current +5, stamina_current -2, conditions_json dazed');
  assert.equal(H.argsText(sheet.fields, { effects: list }), 'stamina_current +5, stamina_current -2, conditions_json dazed');
  assert.equal(H.argsText(sheet.fields, { effects: [] }), '');
  assert.equal(H.argsText(sheet.fields, { field: 'stamina_current', by: 5 }), 'Field: stamina_current, By 5');
  assert.equal(H.saysText(sheet, { args: { effects: list } }, null), "Change the hero's sheet: stamina_current +5, stamina_current -2, conditions_json dazed");
  assert.equal(H.saysText(sheet, { args: { field: 'stamina_current', by: 5 } }, null), "changes the hero's stamina_current: 5");
  assert.equal(H.listField(sheet, { effects: list }).name, 'effects');
  assert.equal(H.listField(sheet, { field: 'x', by: 1 }), null);
});

// ---------- The player makes a test ----------

const kit = {
  dice: '2d10', skillBonus: 2, characteristics: [{ key: 'reason', label: 'Reason' }],
  results: [],
  difficulties: [
    { key: 'easy', label: 'Easy', results: [{ key: 'fail', words: 'fails', range: '11 or less', success: false }, { key: 'success', words: 'succeeds', range: '12 or more', success: true }] },
    { key: 'medium', label: 'Medium', results: [
      { key: 'fail_cost', words: 'fails, with a consequence', range: '11 or less', success: false },
      { key: 'success_cost', words: 'succeeds, at a cost', range: '12 to 16', success: true },
      { key: 'success', words: 'succeeds', range: '17 or more', success: true },
      { key: 'success_reward', words: 'succeeds, with a reward', range: 'Natural 19 or 20', success: true }] }
  ]
};

test('a test card reads like its roll, difficulty and result count', () => {
  const { H } = load();
  assert.equal(H.testSummary({ characteristic: 'Reason', difficulty: 'medium' }, kit), '2d10 + Reason · medium · 4 results');
  assert.equal(H.testSummary({ characteristic: 'Reason', difficulty: 'easy' }, kit), '2d10 + Reason · easy · 2 results');
  // Before the system's kit has loaded, the card counts the results written.
  assert.equal(H.testSummary({ difficulty: 'hard', results: { fail: [{}] } }, null), '2d10 · hard · 1 result');
});

test('a system with no difficulties shows its plain results and no difficulty', () => {
  const { H } = load();
  const plainKit = { dice: '2d10', difficulties: [], results: [{ key: 'fail' }, { key: 'success' }, { key: 'success_reward' }] };
  assert.equal(H.testSummary({ characteristic: 'Reason' }, plainKit), '2d10 + Reason · 3 results');
  assert.equal(H.testResults(plainKit, '').length, 3);
});

test('results come from the difficulty, and a changed difficulty drops steps that no longer fit', () => {
  const { H } = load();
  assert.deepEqual(plain(H.testResults(kit, 'medium')).map((r) => r.key), ['fail_cost', 'success_cost', 'success', 'success_reward']);
  assert.deepEqual(plain(H.testResults(kit, 'nope')), []);
  const args = { difficulty: 'easy', results: { fail: [{ action: 'tell' }], fail_cost: [{ action: 'tell' }], success: [{ action: 'tell' }] } };
  assert.equal(H.keepResults(args, kit), 1);
  assert.deepEqual(Object.keys(args.results).sort(), ['fail', 'success']);
});

test('only a tell under a failing result reads as true', () => {
  const { H } = load();
  const fail = { key: 'fail', success: false }, win = { key: 'success', success: true };
  assert.equal(H.readsAsTrue('tell', fail), true);
  assert.equal(H.readsAsTrue('tell', win), false);
  assert.equal(H.readsAsTrue('step', fail), false);
  assert.equal(H.readsAsTrue('tell', null), false);
});

test('the retry rules are the three the Director can pick, and the first is the default word', () => {
  const { H } = load();
  assert.deepEqual(plain(H.TEST_RETRY), [['manual', 'When you allow it'], ['respite', 'After a respite'], ['any', 'Any time']]);
});

test('an event nothing starts yet is not offered, but a saved rule keeps it', () => {
  const { H } = load();
  const cat = { events: [{ name: 'moon.changed', unfired: true }, { name: 'respite.logged' }] };
  const names = (cur) => plain(H.offeredEvents(cat, cur).map((e) => e.name));
  assert.deepEqual(names(), ['respite.logged']);
  assert.deepEqual(names('respite.logged'), ['respite.logged']);
  assert.deepEqual(names('moon.changed'), ['moon.changed', 'respite.logged']);
  assert.deepEqual(plain(H.offeredEvents(null)), []);
});

// A part shaped like the real ones: a choice that shows a group, rows, and a
// pick from the campaign.
const FORM = [
  { name: 'category', label: 'On pages in', type: 'text', from: 'categories' },
  { name: 'type', label: 'Kind', type: 'choice', options: [{ value: 'text', label: 'Text' }, { value: 'rule', label: 'Worked out' }] },
  { name: 'size', label: 'Size', type: 'whole', optional: true },
  { name: 'rule', label: 'How', type: 'group', show: { field: 'type', in: ['rule'] }, fields: [
    { name: 'follows', label: 'Looks at', type: 'text' },
    { name: 'rows', label: 'Answers', type: 'rows', row: 'answer', fields: [{ name: 'gives', label: 'Reads', type: 'text' }, { name: 'n', label: 'N', type: 'whole' }] }
  ] }
];

test('a new part starts with what can be chosen without asking', () => {
  const { H } = load();
  assert.deepEqual(plain(H.defaultData('field', { fields: FORM })), { type: 'text' });
  assert.deepEqual(plain(H.defaultData('clock', { fields: FORM })), { shape: 'clock', max: 6 });
});

test('a field that comes into view gets a start, and a hidden one is cleared', () => {
  const { H } = load();
  const data = { type: 'rule', source: 'kept' };
  H.tidyFields(FORM, data);
  assert.deepEqual(plain(data), { type: 'rule', source: 'kept', rule: { rows: [{ n: 1 }] } });
  data.type = 'text';
  H.tidyFields(FORM, data);
  assert.deepEqual(plain(data), { type: 'text', source: 'kept' });
});

test('a card names what was picked, not its id', () => {
  const { H } = load();
  const fields = [{ name: 'deckId', label: 'Which deck', type: 'choice', from: 'decks' }, { name: 'on', label: 'Hidden', type: 'yes' },
    { name: 'many', label: 'Creatures', type: 'many', from: 'creatures' }, { name: 'rows', label: 'Changes', type: 'rows', row: 'entry', fields: [] }];
  const names = (f, v) => f.from + '/' + v;
  assert.equal(H.argsText(fields, { deckId: 'd1', on: true, many: ['a', 'b'], rows: [{}, {}] }, names), 'Which deck: decks/d1, Hidden, creatures/a, creatures/b, 2 entries');
  assert.equal(H.argsText(fields, { deckId: '', on: false, many: [], rows: [] }, names), '');
  assert.equal(H.argsText(FORM, { category: 'Spells', type: 'rule', rule: { follows: 'x' } }), 'On pages in: Spells, Kind: Worked out');
});

test('a step is offered only where the rule has something for it to act on', () => {
  const { H } = load();
  const cat = { events: [{ name: 'draw', carries: [{ name: 'card', label: 'Card' }, { name: 'projectId', id: true }] }, { name: 'rest' }],
    actions: [{ name: 'points', after: ['draw'] }, { name: 'only-if', gate: true }, { name: 'step' }, { name: 'test', gives: [{ name: 'outcome', label: 'Outcome' }] }] };
  const [points, gate, step] = cat.actions;
  const rule = (event, ...then) => ({ when: { event, args: {} }, then: then.map((action) => ({ action, args: {} })) });
  assert.deepEqual([points, gate, step].map((a) => H.stepFits(cat, rule('draw'), a)), [true, true, true]);
  assert.deepEqual([points, gate, step].map((a) => H.stepFits(cat, rule('rest'), a)), [false, false, true]);
  // A test before it gives an Only if something to read, but not one after it.
  assert.equal(H.stepFits(cat, rule('rest', 'test'), gate), true);
  assert.equal(H.stepFits(cat, rule('rest', 'test'), gate, 0), false);
  assert.deepEqual(plain(H.carriedBefore(cat, rule('draw', 'test'))), [{ value: 'card', label: 'Card' }, { value: 'outcome', label: 'Outcome' }]);
});

test('a new part\u2019s name is free, and a refused save points at its card', () => {
  const { H } = load();
  assert.equal(H.freeLabel('New tracker', ['new Tracker', 'New tracker 2']), 'New tracker 3');
  const doc = sample();
  for (const [msg, want] of [['rule 1, step 2: say what', 'r0.1'], ['Rule 2 names a part', 'r1'], ['part 2 needs a name', 'p:doom'], ['rule 9 is odd', ''], ['the name is empty', ''], [undefined, '']]) {
    assert.equal(H.errorCard(doc, msg), want, String(msg));
  }
});

test('a rule reads as a sentence, and a picker finds a step by any of its words', () => {
  const { H } = load();
  assert.equal(H.midSentence('A tracker reaches'), 'a tracker reaches');
  assert.equal(H.midSentence('AI writes'), 'AI writes');
  assert.equal(H.midSentence(undefined), '');
  const defs = [{ label: 'Step a tracker' }, { label: 'Tell the hero' }, { label: 'Draw cards for the hero' }];
  assert.deepEqual(plain(H.findIn(defs, 'hero draw')).map((d) => d.label), ['Draw cards for the hero']);
  assert.equal(H.findIn(defs, ' ').length, 3);
  assert.equal(H.findIn(defs, 'moon').length, 0);
});
