// sheet_marks.test.mjs: the mark a hero's number wears after a rule changed it
// (static/js/widgets/sheet_marks.js). The grouping and the words are pure, so
// they run here without a browser: several changes on one field make one mark
// that names the newest card, the detail shows the newest in full with "+N more"
// behind it, a change past the window or with no field is left out, and a list
// that did not change draws nothing again.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const src = readFileSync(join(here, '..', '..', 'static', 'js', 'widgets', 'sheet_marks.js'), 'utf8');

function load() {
  const sandbox = { console, Date, Math, Number, String, Promise };
  sandbox.window = sandbox;
  sandbox.Chronicle = {};
  sandbox.document = { documentElement: { getAttribute: () => null }, dispatchEvent() {} };
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  return sandbox.Chronicle.sheetMarks;
}
const SM = load();
const plain = (x) => JSON.parse(JSON.stringify(x));

const NOW = Date.parse('2026-12-04T20:00:00Z');
const at = (minAgo) => new Date(NOW - minAgo * 60000).toISOString();
const change = (id, source, marks, over = {}) => ({ id, source, by: 'Kai', lines: ['Tam’s Stamina 20 → 25'], at: at(3), canUndo: true, marks, ...over });
const stamina = (by) => ({ field: 'stamina', label: 'Stamina', by });

test('one change is one mark on its number: the amount and the card', () => {
  const g = SM.group([change('r1', 'card: Second wind', [stamina(5)])], NOW);
  assert.deepEqual(Object.keys(g), ['stamina']);
  assert.equal(SM.markText(g.stamina), '+5 Second wind');
});

test('a loss wears a true minus sign, and an amount keeps its decimals', () => {
  assert.equal(SM.signed(-3), '−3');
  assert.equal(SM.signed(5), '+5');
  assert.equal(SM.signed(0.5), '+0.5');
  assert.equal(SM.markText(SM.group([change('r1', 'card: Pact', [stamina(-4)])], NOW).stamina), '−4 Pact');
});

test('several changes on one field are one mark, naming the newest card, with the net amount', () => {
  const g = SM.group([
    change('r3', 'card: Second wind', [stamina(5)], { at: at(1) }),
    change('r2', 'card: Tonic', [stamina(2)], { at: at(5) }),
    change('r1', 'card: Pact', [stamina(-1)], { at: at(9) }),
  ], NOW).stamina;
  assert.equal(g.items.length, 3);
  assert.equal(SM.markText(g), '+6 Second wind', 'the net of all three, led by the newest card');
  const d = SM.detail(g, NOW);
  assert.equal(d.rows.length, 1, 'the newest change is shown in full');
  assert.equal(d.rows[0].id, 'r3');
  assert.deepEqual(plain(d.more.map((r) => r.id)), ['r2', 'r1'], '"+2 more" holds the older ones, newest first');
});

test('the detail says what happened, the card, who played it and when, and Undo only when allowed', () => {
  const g = SM.group([
    change('r1', 'card: Second wind', [stamina(5)]),
    change('r2', 'card: Tonic', [stamina(2)], { canUndo: false, by: '' }),
  ], NOW).stamina;
  const [a, b] = g.items.map((i) => SM.detail({ items: [i] }, NOW).rows[0]);
  assert.equal(a.line, 'Tam’s Stamina 20 → 25', 'the server\'s own sentence');
  assert.equal(a.from, 'Second wind · played by Kai · 3 min ago');
  assert.equal(a.canUndo, true);
  assert.equal(b.from, 'Tonic · 3 min ago', 'no one is named when the server named no one');
  assert.equal(b.canUndo, false);
});

test('a change that moved two fields marks both, and a condition is named by its word', () => {
  const g = SM.group([change('r1', 'card: Second wind', [stamina(5), { field: 'conditions', label: 'Conditions', condition: 'dazed' }])], NOW);
  assert.deepEqual(Object.keys(g).sort(), ['conditions', 'stamina']);
  assert.equal(SM.markText(g.conditions), 'Dazed Second wind');
  assert.equal(g.conditions.items[0].id, g.stamina.items[0].id, 'one run: Undo on either takes the whole change back');
});

test('a rule that is not a card is named by its recipe, and a bare one has no name', () => {
  assert.equal(SM.markText(SM.group([change('r1', 'Homebrew: Respite', [stamina(3)])], NOW).stamina), '+3 Respite');
  assert.equal(SM.markText(SM.group([change('r1', '', [stamina(3)])], NOW).stamina), '+3');
});

test('a change with no field, a malformed entry and one past the twelve hours are left out', () => {
  const g = SM.group([
    change('a', 'card: X', []),
    change('b', 'card: X', [{ label: 'No field', by: 4 }]),
    null,
    change('c', 'card: Old', [stamina(5)], { at: at(13 * 60) }),
    change('d', 'card: Fresh', [stamina(1)], { at: at(11 * 60) }),
  ], NOW);
  assert.deepEqual(plain(g.stamina.items.map((i) => i.id)), ['d']);
  assert.deepEqual(plain(SM.group(undefined, NOW)), {});
});

test('"ago" reads in minutes and hours and never negative', () => {
  assert.equal(SM.ago(at(0), NOW), 'just now');
  assert.equal(SM.ago(at(12), NOW), '12 min ago');
  assert.equal(SM.ago(at(150), NOW), '3 h ago');
  assert.equal(SM.ago(new Date(NOW + 60000).toISOString(), NOW), 'just now');
  assert.equal(SM.ago('not a date', NOW), '');
});

test('a read that changed nothing has the same signature, so nothing is redrawn', () => {
  const a = [change('r2', 'card: A', [stamina(1)]), change('r1', 'card: B', [stamina(1)])];
  assert.equal(SM.signature(a), 'r2,r1');
  assert.equal(SM.signature(a.slice().map((x) => ({ ...x }))), SM.signature(a));
  assert.notEqual(SM.signature(a.slice(1)), SM.signature(a), 'an undone change drops out of it');
  assert.equal(SM.signature([]), '');
});

test('the routes are the Workshop\'s own, and a refusal is a sentence', () => {
  assert.equal(SM.listUrl('c 1', 'h/1'), '/campaigns/c%201/homebrew/sheet-changes?hero=h%2F1');
  assert.equal(SM.undoUrl('c1', 'r1'), '/campaigns/c1/homebrew/runs/r1/undo');
  assert.equal(SM.words(new Error('this change was already undone')), 'This change was already undone.');
  assert.equal(SM.words(new Error('Failed to fetch')), 'That did not go through. Check your connection and try again.');
  assert.equal(SM.undoneText(true), 'Undone. The card stays where it is.');
  assert.equal(SM.undoneText(false), 'Undone.');
});
