// deck_workshop_effects.test.mjs: the card editor's "What it does" reads a
// card's words for the effects they state, using only the sheet's own field
// labels and condition names, and turns the ticked chips into the effects the
// card update sends. The recogniser is pure, so it runs here without a browser.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const decks = join(here, '..', '..', 'internal', 'plugins', 'decks');

function load() {
  const sandbox = { console, Promise, setTimeout, clearTimeout };
  sandbox.window = sandbox;
  sandbox.Chronicle = { register() {} };
  sandbox.document = { addEventListener() {}, querySelector() { return null; }, querySelectorAll() { return []; } };
  vm.createContext(sandbox);
  vm.runInContext(readFileSync(join(decks, 'static', 'js', 'deck_workshop.js'), 'utf8'), sandbox);
  return sandbox.DeckWorkshop;
}
const DW = load();
// The script runs in its own realm; compare plain copies.
const plain = (x) => JSON.parse(JSON.stringify(x));

const fields = [
  { key: 'stamina', label: 'Stamina', kind: 'counter', options: [] },
  { key: 'heroic', label: 'Focus', kind: 'resource', options: [] },
  { key: 'recoveries', label: 'Recoveries', kind: 'counter', options: [] },
  { key: 'conditions', label: 'Conditions', kind: 'conditions', options: ['dazed', 'prone', 'bleeding'] },
];
const read = (text, f = fields) => Array.from(DW.recogniseEffects(text, f)).map((e) => (e.kind === 'number' ? `${e.field}${e.by > 0 ? '+' : ''}${e.by}` : `${e.field}=${e.value}`));

test('the limit is the server limit', () => {
  const m = readFileSync(join(decks, 'effects.go'), 'utf8').match(/MaxEffects\s*=\s*(\d+)/);
  assert.ok(m, 'no MaxEffects in effects.go');
  assert.equal(DW.MAX_EFFECTS, Number(m[1]));
});

test('"Regain 5 Stamina" is +5 on the field it names', () => {
  assert.deepEqual(read('Regain 5 Stamina'), ['stamina+5']);
  assert.deepEqual(read('You heal 12 stamina.'), ['stamina+12']);
  assert.deepEqual(read('Recover 2 Recoveries'), ['recoveries+2']);
});

test('the heroic resource is read by whatever the sheet calls it', () => {
  assert.deepEqual(read('gain 1 focus'), ['heroic+1']);
  const renamed = fields.map((f) => (f.key === 'heroic' ? { ...f, label: 'Ferocity' } : f));
  assert.deepEqual(read('gain 1 focus', renamed), []);
  assert.deepEqual(read('gain 1 Ferocity', renamed), ['heroic+1']);
});

test('"Lose 3 Stamina" is -3, and spend and take read the same way', () => {
  assert.deepEqual(read('Lose 3 Stamina'), ['stamina-3']);
  assert.deepEqual(read('Spend 1 Focus'), ['heroic-1']);
  assert.deepEqual(read('You take 4 stamina'), ['stamina-4']);
});

test('a condition is read after is, are, becomes, gains or be, or when it stands alone', () => {
  assert.deepEqual(read('You are dazed'), ['conditions=dazed']);
  assert.deepEqual(read('The target becomes prone until the end of the round.'), ['conditions=prone']);
  assert.deepEqual(read('Gains the bleeding condition'), ['conditions=bleeding']);
  assert.deepEqual(read('Dazed'), ['conditions=dazed']);
  assert.deepEqual(read('Something sharp.\nProne'), ['conditions=prone']);
});

test('a condition name inside other words is left alone', () => {
  assert.deepEqual(read('A dazed goblin watches you'), []);
  assert.deepEqual(read('The prone position is hard to hold'), []);
});

test('a label that is not a field of the sheet is never invented', () => {
  assert.deepEqual(read('Regain 5 Luck'), []);
  assert.deepEqual(read('Lose 3 Sanity and become cursed'), []);
  assert.deepEqual(read('Regain 5 Stamina', []), []);
  assert.deepEqual(read('Regain 5 Stamina', null), []);
});

test('only whole amounts that are not zero are read', () => {
  assert.deepEqual(read('Regain 0 Stamina'), []);
  assert.deepEqual(read('Regain 1000 Stamina'), []);
  assert.deepEqual(read('Regain five Stamina'), []);
});

test('two effects in one sentence come out in the order they are written', () => {
  assert.deepEqual(read('Regain 5 Stamina and gain 1 Focus.'), ['stamina+5', 'heroic+1']);
  assert.deepEqual(read('You are dazed, but regain 2 Recoveries'), ['conditions=dazed', 'recoveries+2']);
  assert.deepEqual(read('Lose 2 Stamina to gain 1 Focus'), ['stamina-2', 'heroic+1']);
});

test('the same number twice keeps the first, since the server refuses a repeat', () => {
  assert.deepEqual(read('Regain 5 Stamina. Then lose 2 Stamina.'), ['stamina+5']);
});

test('more than four are all read, and the chips take the first four', () => {
  const many = 'Regain 1 Stamina, gain 2 Focus, recover 3 Recoveries, you are dazed, you are prone';
  assert.equal(DW.recogniseEffects(many, fields).length, 5);
  const m = DW.mergeEffects([], DW.recogniseEffects(many, fields), DW.MAX_EFFECTS);
  assert.equal(m.items.length, 4);
  assert.ok(m.over);
  assert.ok(m.items.every((i) => i.on));
  assert.equal(DW.effectsOf(m.items).length, 4);
});

test('a label shared by two fields is skipped, not guessed', () => {
  const twice = [...fields, { key: 'temp', label: 'stamina', kind: 'counter', options: [] }];
  assert.deepEqual(read('Regain 5 Stamina', twice), []);
});

test('longer labels win over the shorter label they end with', () => {
  const both = [
    { key: 'stamina', label: 'Stamina', kind: 'counter', options: [] },
    { key: 'temp', label: 'Temporary Stamina', kind: 'counter', options: [] },
  ];
  assert.deepEqual(read('Gain 5 Temporary Stamina', both), ['temp+5']);
  assert.deepEqual(read('Gain 5 Stamina', both), ['stamina+5']);
});

test('a label with punctuation is matched as written', () => {
  const odd = [{ key: 'hp', label: 'H.P. (current)', kind: 'counter', options: [] }];
  assert.deepEqual(read('Heal 3 H.P. (current)', odd), ['hp+3']);
});

test('chips: a ticked phrase stays ticked as the words change, a gone phrase goes', () => {
  let m = DW.mergeEffects([], DW.recogniseEffects('Regain 5 Stamina', fields), 4);
  assert.deepEqual(Array.from(m.items).map((i) => [i.effect.field, i.on, i.src]), [['stamina', true, 'words']]);
  m.items[0].on = false;
  m = DW.mergeEffects(m.items, DW.recogniseEffects('Regain 5 Stamina, gain 1 Focus', fields), 4);
  assert.deepEqual(Array.from(m.items).map((i) => [i.effect.field, i.on]), [['stamina', false], ['heroic', true]]);
  m = DW.mergeEffects(m.items, DW.recogniseEffects('Gain 1 Focus', fields), 4);
  assert.deepEqual(Array.from(m.items).map((i) => i.effect.field), ['heroic']);
});

test('chips: a changed amount replaces the old one and starts ticked', () => {
  let m = DW.mergeEffects([], DW.recogniseEffects('Regain 5 Stamina', fields), 4);
  m.items[0].on = false;
  m = DW.mergeEffects(m.items, DW.recogniseEffects('Regain 6 Stamina', fields), 4);
  assert.deepEqual(Array.from(m.items).map((i) => [i.effect.by, i.on]), [[6, true]]);
});

test('chips: a stored effect stays until unticked, and a phrase for it takes its place', () => {
  const stored = [{ effect: { kind: 'number', field: 'stamina', by: 5, label: 'Stamina' }, on: true, src: 'saved' }];
  let m = DW.mergeEffects(stored, DW.recogniseEffects('Nothing in the words', fields), 4);
  assert.equal(m.items.length, 1);
  m = DW.mergeEffects(stored, DW.recogniseEffects('Regain 7 Stamina', fields), 4);
  assert.deepEqual(Array.from(m.items).map((i) => [i.effect.by, i.src]), [[7, 'words']]);
});

test('chips: a hand-added effect is not dropped when the words change', () => {
  const hand = [{ effect: { kind: 'condition', field: 'conditions', value: 'dazed', label: 'Conditions' }, on: true, src: 'hand' }];
  const m = DW.mergeEffects(hand, DW.recogniseEffects('Regain 2 Stamina', fields), 4);
  assert.deepEqual(Array.from(m.items).map((i) => i.effect.field).sort(), ['conditions', 'stamina']);
});

test('what is sent is the ticked chips with no label, since the server writes the labels', () => {
  const m = DW.mergeEffects([], DW.recogniseEffects('Lose 3 Stamina and you are dazed', fields), 4);
  m.items[0].on = false;
  assert.deepEqual(plain(DW.effectsOf(m.items)), [{ kind: 'condition', field: 'conditions', value: 'dazed' }]);
  m.items[0].on = true;
  assert.deepEqual(plain(DW.effectsOf(m.items)), [{ kind: 'number', field: 'stamina', by: -3 }, { kind: 'condition', field: 'conditions', value: 'dazed' }]);
  assert.deepEqual(plain(DW.effectsOf([])), []);
});

test('a chip reads like the sheet: "Stamina +5", "Focus −1", "Dazed"', () => {
  assert.equal(DW.chipText({ kind: 'number', field: 'stamina', by: 5, label: 'Stamina' }), 'Stamina +5');
  assert.equal(DW.chipText({ kind: 'number', field: 'heroic', by: -1, label: 'Focus' }), 'Focus −1');
  assert.equal(DW.chipText({ kind: 'condition', field: 'conditions', value: 'dazed', label: 'Conditions' }), 'Dazed');
});

test('the blank row makes an effect only from a real field and a whole amount', () => {
  assert.deepEqual(plain(DW.handEffect('n:stamina', '+5', fields)), { kind: 'number', field: 'stamina', by: 5, label: 'Stamina' });
  assert.deepEqual(plain(DW.handEffect('n:stamina', '−3', fields)), { kind: 'number', field: 'stamina', by: -3, label: 'Stamina' });
  assert.equal(DW.handEffect('n:stamina', '0', fields), null);
  assert.equal(DW.handEffect('n:stamina', '2.5', fields), null);
  assert.equal(DW.handEffect('n:stamina', '', fields), null);
  assert.equal(DW.handEffect('n:stamina', '1000', fields), null);
  assert.equal(DW.handEffect('n:nope', '5', fields), null);
  assert.equal(DW.handEffect('', '5', fields), null);
  assert.deepEqual(plain(DW.handEffect('c:conditions|prone', '', fields)), { kind: 'condition', field: 'conditions', value: 'prone', label: 'Conditions' });
});

test('a fate card keeps its bend through an edit of its words, and its chip says what it does', () => {
  const items = [{ effect: { kind: 'bend', how: 'reroll' }, on: true }];
  assert.deepEqual(plain(DW.effectsOf(items)), [{ kind: 'bend', how: 'reroll' }]);
  assert.equal(DW.chipText({ kind: 'bend', how: 'edge' }), 'Turns a bane into an edge');
  assert.equal(DW.chipText({ kind: 'bend', how: 'reroll' }), 'Rolls one die again');
});

// ---- fate cards: the bend chip ----

const bends = (text, f = fields) => Array.from(DW.recogniseEffects(text, f)).map((e) => (e.kind === 'bend' ? `bend:${e.how}` : e.kind));

test('"turn a bane into an edge" and "reroll one die" are read as a bend', () => {
  for (const t of ['Turn a bane into an edge.', 'turns the bane into an edge', 'You may turn your bane into an edge', 'Turn a double bane into an edge']) {
    assert.deepEqual(bends(t), ['bend:edge'], t);
  }
  for (const t of ['Reroll one die.', 'reroll a die', 'Re-roll one die', 'Rolls one die again', 'roll a die again', 'Reroll any die']) {
    assert.deepEqual(bends(t), ['bend:reroll'], t);
  }
});

test('a bend is read with no sheet at all', () => {
  assert.deepEqual(bends('Reroll one die.', []), ['bend:reroll']);
  assert.deepEqual(bends('Turn a bane into an edge', null), ['bend:edge']);
});

test('words that only sound alike are not a bend', () => {
  for (const t of ['Roll initiative', 'Roll two dice', 'Turn the page', 'A bane on your foe', 'Reroll the table', 'turn into an edge']) {
    assert.deepEqual(bends(t), [], t);
  }
});

test('two bend phrases make one bend, the earlier', () => {
  assert.deepEqual(bends('Reroll one die, or turn a bane into an edge.'), ['bend:reroll']);
  assert.deepEqual(bends('Turn a bane into an edge, or reroll one die.'), ['bend:edge']);
});

test('a bend chip carries only its how, in words, and nothing else', () => {
  const chip = { kind: 'bend', how: 'reroll', label: 'ignored' };
  assert.deepEqual(plain(DW.effectsOf([{ effect: chip, on: true }])), [{ kind: 'bend', how: 'reroll' }]);
  assert.equal(DW.chipText({ kind: 'bend', how: 'edge' }), 'Turns a bane into an edge');
  assert.equal(DW.chipText({ kind: 'bend', how: 'reroll' }), 'Rolls one die again');
});

test('the blank row can make a bend', () => {
  assert.deepEqual(plain(DW.handEffect('b:edge', '', fields)), { kind: 'bend', how: 'edge' });
  assert.deepEqual(plain(DW.handEffect('b:reroll', '', [])), { kind: 'bend', how: 'reroll' });
  assert.equal(DW.handEffect('b:swap', '', fields), null);
});

test('a bend phrase beside a number phrase is offered unticked, never both ticked', () => {
  const a = DW.mergeEffects([], DW.recogniseEffects('Regain 5 Stamina. Reroll one die.', fields), 4);
  const ticks = Array.from(a.items).map((i) => `${i.effect.kind}:${i.on}`);
  assert.deepEqual(ticks, ['number:true', 'bend:false']);
  assert.equal(a.mixed, true);
  // Alone, a bend starts ticked.
  const b = DW.mergeEffects([], DW.recogniseEffects('Turn a bane into an edge.', fields), 4);
  assert.deepEqual(Array.from(b.items).map((i) => i.on), [true]);
  assert.equal(b.mixed, false);
  // And a number phrase beside a ticked bend is the one left unticked.
  const c = DW.mergeEffects([{ effect: { kind: 'bend', how: 'edge' }, on: true, src: 'saved' }], DW.recogniseEffects('Regain 5 Stamina', fields), 4);
  assert.deepEqual(Array.from(c.items).map((i) => `${i.effect.kind}:${i.on}`), ['bend:true', 'number:false']);
});

test('changing the words from one bend to the other replaces the chip', () => {
  const first = DW.mergeEffects([], DW.recogniseEffects('Reroll one die.', fields), 4);
  const next = DW.mergeEffects(Array.from(first.items), DW.recogniseEffects('Turn a bane into an edge.', fields), 4);
  assert.deepEqual(Array.from(next.items).map((i) => i.effect.how), ['edge']);
});

// The editor shows each effect as a plain sentence with a quiet "leave out"; a
// left-out one stays in the list as a line with "put back". These are the pure
// parts of that.
test('each effect is a plain sentence', () => {
  const s = (e) => DW.sentenceOf(e);
  assert.equal(s({ kind: 'number', field: 'stamina', by: 5, label: 'Stamina' }), 'Adds 5 to the hero’s Stamina.');
  assert.equal(s({ kind: 'number', field: 'stamina', by: -3, label: 'Stamina' }), 'Takes 3 from the hero’s Stamina.');
  assert.equal(s({ kind: 'number', field: 'heroic', by: 1 }), 'Adds 1 to the hero’s heroic.', 'the key stands in when the label is not known');
  assert.equal(s({ kind: 'condition', field: 'conditions', value: 'dazed', label: 'Conditions' }), 'Puts the condition Dazed on the hero’s Conditions.');
  assert.equal(s({ kind: 'bend', how: 'edge' }), 'Turns a bane on the roll into an edge.');
  assert.equal(s({ kind: 'bend', how: 'reroll' }), 'Rolls one die again and keeps the better.');
});

const item = (effect, on = true, src = 'words') => ({ effect, on, src });
const st = (by) => ({ kind: 'number', field: 'stamina', by, label: 'Stamina' });
const fc = (by) => ({ kind: 'number', field: 'heroic', by, label: 'Focus' });

test('leaving one out takes it from the card, and the short words name it for the "Left out" line', () => {
  const items = [item(st(5)), item(fc(1))];
  const out = DW.leaveOut(items, 0);
  assert.deepEqual(plain(out.map((i) => i.on)), [false, true]);
  assert.deepEqual(plain(DW.effectsOf(out)), [{ kind: 'number', field: 'heroic', by: 1 }], 'a left-out effect is not sent');
  assert.equal(DW.chipText(out[0].effect), 'Stamina +5');
  assert.deepEqual(plain(items.map((i) => i.on)), [true, true], 'the list given is not changed');
});

test('putting it back makes it an effect again, in its place', () => {
  const out = DW.leaveOut([item(st(5)), item(fc(1))], 0);
  const back = DW.putBack(out, 0);
  assert.deepEqual(plain(back.map((i) => i.on)), [true, true]);
  assert.deepEqual(plain(DW.effectsOf(back).map((e) => e.field)), ['stamina', 'heroic']);
});

test('nothing is put back past the limit of four, or beside a bend', () => {
  const four = [item(st(1)), item(fc(1)), item({ kind: 'number', field: 'recoveries', by: 1, label: 'Recoveries' }),
    item({ kind: 'condition', field: 'conditions', value: 'dazed', label: 'Conditions' }), item(st(9), false)];
  assert.equal(DW.canPutBack(four, 4), false, 'four are on already');
  assert.equal(DW.putBack(four, 4), four, 'the list is returned as it was');
  const withBend = [item({ kind: 'bend', how: 'edge' }), item(st(5), false)];
  assert.equal(DW.canPutBack(withBend, 1), false, 'a bend stands alone');
  const bendOut = [item({ kind: 'bend', how: 'edge' }, false), item(st(5))];
  assert.equal(DW.canPutBack(bendOut, 0), false, 'and nothing joins a bend either way');
  assert.equal(DW.canPutBack([item(st(5))], 0), false, 'one that is on is not "put back"');
  assert.equal(DW.canPutBack([], 3), false);
});

test('a left-out phrase the words still say stays left out as they are edited', () => {
  const rec = (text) => Array.from(DW.recogniseEffects(text, fields)).map((e) => ({ ...e }));
  let m = DW.mergeEffects([], rec('Regain 5 Stamina.'), 4);
  m = { items: DW.leaveOut(m.items, 0) };
  m = DW.mergeEffects(m.items, rec('Regain 5 Stamina. And be dazed.'), 4);
  assert.deepEqual(plain(m.items.map((i) => [i.effect.field, i.on])), [['stamina', false], ['conditions', true]]);
});
