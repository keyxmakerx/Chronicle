// page_questions_helpers.test.mjs: the pure helpers of the Open question
// block. The widget file is loaded in a bare vm context, the way the server
// ships it, and its exported helpers are driven directly; no DOM is needed.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const src = readFileSync(join(here, '..', '..', 'internal', 'plugins', 'questions', 'static', 'js', 'page_questions.js'), 'utf8');

function load() {
  const sandbox = { window: {}, console };
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  return sandbox.window.QuestionsHelpers;
}

const plain = (o) => JSON.parse(JSON.stringify(o));
const rules = { dice: '2d10', skill: 2, characteristics: [{ key: 'reason', label: 'Reason' }], difficulties: [{ key: 'medium', label: 'Medium' }] };

test('a player\'s answer stays a player\'s answer: no layers, wrong answers or tries appear', () => {
  const H = load();
  const q = H.normalise({ id: 'q1', name: 'What is this blood?', learned: [{ id: 'a', text: 'It is drake blood.', hero: 'Saatraaol', date: '3rd day' }], more: true });
  assert.equal(q.layers.length, 0);
  assert.equal(q.wrong.length, 0);
  assert.equal(q.tries.length, 0);
  assert.equal(q.more, true);
  assert.equal(H.normalise(null).name, '');
});

test('the Director\'s line names the roll, the difficulty and the skills', () => {
  const H = load();
  const q = H.normalise({ test: { characteristic: 'reason', difficulty: 'medium', skills: ['Magic', 'Alchemy'] } });
  assert.equal(H.metaLine(q, rules), '2d10 + Reason · medium · Magic or Alchemy +2');
  assert.equal(H.metaLine(H.normalise({}), { dice: '2d10', characteristics: [], difficulties: [] }), '2d10');
});

test('a system with no difficulties leaves the difficulty out of the line', () => {
  const H = load();
  const q = H.normalise({ test: { characteristic: 'reason', difficulty: 'medium', skills: [] } });
  assert.equal(H.metaLine(q, { dice: '2d10', characteristics: rules.characteristics, difficulties: [] }), '2d10 + Reason');
});

test('the player\'s roll words never name a difficulty', () => {
  const H = load();
  const words = H.rollWords({ dice: '2d10', characteristic: 'Reason', skills: ['Magic', 'Alchemy'], skill: 2 });
  assert.equal(words, 'You roll 2d10 + Reason. Your Director says if Magic or Alchemy adds +2.');
  assert.equal(H.rollWords({ dice: '2d10', characteristic: '', skills: [], skill: 0 }), 'You roll 2d10.');
});

test('tries read as the table would say them', () => {
  const H = load();
  const t = (o) => H.normalise({ tries: [o] }).tries[0];
  assert.equal(H.tryLine(t({ hero: 'Saatraaol', angle: 'Heat it', total: 9, result: 'fail', learned: ['x'], dateLabel: '2nd day' })), '2nd day Saatraaol, heat it: 9, wrong answer');
  assert.equal(H.tryLine(t({ hero: 'Velka', angle: 'Taste it', total: 14, result: 'success', learned: ['a', 'b'] })), 'Velka, taste it: 14, found 2');
  assert.match(H.tryLine(t({ hero: 'V', angle: 'A', total: 20, result: 'success_reward', learned: ['a'], reward: true })), /earned a reward/);
  assert.match(H.tryLine(t({ hero: 'V', angle: 'A', total: 3, result: 'fail_cost', learned: [] })), /nothing learned, with a consequence/);
});

test('a learned line says who found it and when, whichever side sent it', () => {
  const H = load();
  assert.equal(H.learnedNote({ hero: 'Saatraaol', date: '3rd day' }), 'Saatraaol, 3rd day');
  assert.equal(H.learnedNote({ hero: '', dateLabel: '3rd day' }), '3rd day');
  assert.equal(H.learnedNote({ hero: '', date: '' }), '');
});

test('move shifts a row one place and stops at the ends', () => {
  const H = load();
  assert.deepEqual(plain(H.move(['a', 'b', 'c'], 2, -1)), ['a', 'c', 'b']);
  assert.deepEqual(plain(H.move(['a', 'b', 'c'], 0, -1)), ['a', 'b', 'c']);
  assert.deepEqual(plain(H.move(['a', 'b', 'c'], 2, 1)), ['a', 'b', 'c']);
});

test('the save body drops blank rows and waiting suggestions, and keeps ids', () => {
  const H = load();
  const q = H.normalise({
    id: 'q1', name: ' ', version: 4, shown: true,
    test: { characteristic: 'reason', difficulty: '', skills: [' Magic ', ''] },
    layers: [{ id: 'l1', text: ' It is drake blood. ' }, { id: 'l2', text: '  ' }],
    wrong: [{ id: 'w1', text: 'Troll blood.' }],
    angles: [{ id: 'a1', text: 'Heat it', note: ' edge ' }, { id: 'a2', text: 'Their idea', pending: true }, { id: 'a3', text: '' }]
  });
  assert.deepEqual(plain(H.toSave(q)), {
    name: 'Untitled question', shown: true,
    test: { characteristic: 'reason', difficulty: '', skills: ['Magic'] },
    layers: [{ id: 'l1', text: 'It is drake blood.' }], wrong: [{ id: 'w1', text: 'Troll blood.' }],
    angles: [{ id: 'a1', text: 'Heat it', note: 'edge' }], version: 4
  });
});
