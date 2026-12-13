// crafting_study.test.mjs — how a study is set up: the shared fields
// (internal/plugins/crafting/static/js/crafting_study.js), the tray's
// summary and result card for them, and that the drop list editors keep
// them through a save. Runs the scripts in a vm.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const js = join(dirname(fileURLToPath(import.meta.url)), '..', '..', 'internal', 'plugins', 'crafting', 'static', 'js');
const window = {};
const ctx = vm.createContext({ window, Chronicle: { register() {}, escapeHtml: (s) => String(s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c])) } });
for (const f of ['crafting_lib.js', 'crafting_tray.js', 'crafting_study.js', 'crafting_spoils.js', 'crafting_drops.js']) vm.runInContext(readFileSync(join(js, f), 'utf8'), ctx);
const CS = window.CraftingStudy, T = window.CraftingTray, S = window.CraftingSpoils, D = window.CraftingDrops;
const plain = (v) => JSON.parse(JSON.stringify(v));

const row = (key, label, range) => ({ key, label, range });
const test_ = {
  skill: 2,
  skills: ['Alchemy', 'Magic'],
  plain: [row('fail', 'fails', '11 or less'), row('success', 'succeeds', '12 to 16'), row('success_reward', 'succeeds, with a reward', '17 or more')],
  difficulties: [
    { key: 'easy', label: 'Easy', results: [row('success_cost', 'succeeds, at a cost', '11 or less'), row('success', 'succeeds', '12 to 16')] },
    { key: 'medium', label: 'Medium', results: [row('fail', 'fails', '11 or less'), row('success_cost', 'succeeds, at a cost', '12 to 16'), row('success', 'succeeds', '17 or more'), row('success_reward', 'succeeds, with a reward', 'Natural 19 or 20')] },
    { key: 'hard', label: 'Hard', results: [row('fail_cost', 'fails, with a consequence', '11 or less'), row('fail', 'fails', '12 to 16'), row('success', 'succeeds', '17 or more')] },
  ],
};

test('a new study starts at the middle difficulty, and none when the system has none', () => {
  assert.equal(CS.startingDifficulty(test_), 'medium');
  assert.equal(CS.startingDifficulty({ difficulties: [] }), '');
  assert.equal(CS.startingDifficulty(undefined), '');
});

test('changing the difficulty keeps only the lines for results it still comes to', () => {
  const l = { study: true, difficulty: 'medium', says: { fail: 'wrong', success_cost: 'cost', success_reward: 'bonus' } };
  CS.setDifficulty(l, 'hard', test_);
  assert.deepEqual(plain(l.says), { fail: 'wrong' });
  CS.setDifficulty(l, 'easy', test_);
  assert.equal(l.difficulty, 'easy');
  assert.equal(l.says, undefined);
  CS.setDifficulty(l, '', test_);
  assert.equal(l.difficulty, undefined);
});

test('skills are trimmed, never twice whatever the case, and capped', () => {
  const l = {};
  assert.equal(CS.addSkill(l, '  Magic '), true);
  assert.equal(CS.addSkill(l, 'magic'), false);
  assert.equal(CS.addSkill(l, '   '), false);
  assert.equal(CS.addSkill(l, 'A'.repeat(60)), true);
  assert.equal(l.skills[1].length, 40);
  for (let i = 0; i < 10; i++) CS.addSkill(l, 'S' + i);
  assert.equal(l.skills.length, 8);
  CS.removeSkill(l, 0);
  assert.equal(l.skills[0].length, 40);
  const one = { skills: ['Magic'] };
  CS.removeSkill(one, 0);
  assert.equal(one.skills, undefined);
});

test('a result’s line is held to 500 characters, and an empty one is no line', () => {
  const l = {};
  CS.setSays(l, 'fail', 'x'.repeat(600));
  assert.equal(l.says.fail.length, 500);
  CS.setSays(l, 'fail', '   ');
  assert.equal(l.says, undefined);
});

test('a save carries what is set and nothing else', () => {
  assert.deepEqual(plain(CS.saveBits({ study: true }, { study: true })), { study: true });
  assert.deepEqual(plain(CS.saveBits({ difficulty: 'medium', skills: ['Magic'], says: { fail: 'x' }, retry: 'say' }, {})),
    { difficulty: 'medium', skills: ['Magic'], says: { fail: 'x' }, retry: 'say' });
  assert.equal(CS.isSetUp({ study: true, studyStat: 'reason' }), false);
  assert.equal(CS.isSetUp({ study: true, retry: 'say' }), true);
  // The editors keep the fields through a save and a change of mode.
  assert.deepEqual(plain(D.saveLine({ itemId: 'a', mode: 'take', qty: 1, study: true, studyStat: 'reason', difficulty: 'hard', skills: ['Magic'] })),
    { itemId: 'a', mode: 'take', qty: 1, study: true, studyStat: 'reason', once: false, difficulty: 'hard', skills: ['Magic'] });
  assert.deepEqual(plain(S.lineAs({ itemId: 'a', mode: 'take', qty: 2, study: true, studyStat: 'reason', difficulty: 'hard', says: { fail: 'x' }, retry: 'say' }, 'harvest', [{ key: 'reason' }])),
    { itemId: 'a', mode: 'harvest', stat: 'reason', yields: [1, 2, 3], study: true, studyStat: 'reason', difficulty: 'hard', says: { fail: 'x' }, retry: 'say' });
});

test('the fields show the difficulty tabs, skills, a line per result and the retry choice', () => {
  const h = CS.fold({ study: true, difficulty: 'medium', skills: ['Magic'], says: { fail: 'Troll blood' }, retry: 'say' }, test_, 'data-id="p" data-i="0"');
  assert.match(h, /data-id="p" data-i="0"/);
  assert.match(h, /How hard/);
  assert.match(h, /aria-checked="true" class="cst-tab is-on" data-s="diff" data-v="medium">Medium/);
  assert.match(h, /aria-checked="false" class="cst-tab" data-s="diff" data-v="hard">Hard/);
  assert.match(h, /Skills that add \+2/);
  assert.match(h, /<span class="cst-chip">Magic<button[^>]*aria-label="Remove Magic">/);
  assert.match(h, /placeholder="\+ Skill"/);
  assert.match(h, /<option value="Alchemy">/);
  // Medium's four results, each with its totals and plain label.
  for (const r of test_.difficulties[1].results) assert.ok(h.includes('<b>' + r.range + '</b><small>' + r.label + '</small>'), r.key);
  assert.match(h, /maxlength="500" data-s="says" data-v="fail">Troll blood<\/textarea>/);
  // Only a failure is marked as reading true.
  assert.equal((h.match(/reads as true/g) || []).length, 1);
  assert.match(h, /aria-checked="true" class="cst-tab is-on" data-s="retry" data-v="say">When you say something changed/);
  assert.match(h, /data-s="retry" data-v="">After a respite/);
  // Hard has two failures, both reading as true.
  assert.equal((CS.fold({ study: true, difficulty: 'hard' }, test_).match(/reads as true/g) || []).length, 2);
});

test('with no difficulties the tabs are hidden, and with no skill bonus so are skills', () => {
  const h = CS.fold({ study: true }, { skill: 0, skills: [], plain: test_.plain, difficulties: [] }, '');
  assert.doesNotMatch(h, /How hard|data-s="diff"|Skills that add/);
  assert.match(h, /<b>11 or less<\/b><small>fails<\/small>/);
  assert.match(h, /data-s="retry"/);
});

test('the fields escape what they draw', () => {
  const h = CS.fold({ study: true, skills: ['<i>x</i>'], says: { fail: '"><script>' } }, test_, '');
  assert.doesNotMatch(h, /<i>x|<script>/i);
});

test('a click or a typed value changes the line', () => {
  const el = (attrs, value) => ({ getAttribute: (k) => attrs[k], value });
  const l = { study: true, difficulty: 'medium', says: { fail: 'x', success_reward: 'y' } };
  assert.equal(CS.click(l, el({ 'data-s': 'diff', 'data-v': 'hard' }), test_), true);
  assert.equal(l.difficulty, 'hard');
  assert.deepEqual(plain(l.says), { fail: 'x' });
  assert.equal(CS.click(l, el({ 'data-s': 'retry', 'data-v': 'say' }), test_), true);
  assert.equal(l.retry, 'say');
  CS.click(l, el({ 'data-s': 'retry', 'data-v': '' }), test_);
  assert.equal(l.retry, undefined);
  const box = el({ 'data-s': 'skill' }, ' Magic ');
  assert.equal(CS.change(l, box), true);
  assert.equal(box.value, '');
  assert.deepEqual(plain(l.skills), ['Magic']);
  assert.equal(CS.change(l, el({ 'data-s': 'says', 'data-v': 'fail_cost' }, 'It burns')), false);
  assert.equal(l.says.fail_cost, 'It burns');
});

test('the tray line reads like the mockup, and a plain study stays as it was', () => {
  const st = { roll: '2d10 + Reason', difficulty: 'Medium', skills: ['Magic', 'Alchemy'], skillBonus: 2 };
  assert.equal(T.studySummary(st), 'Study: 2d10 + Reason · <b>medium test</b> · Magic or Alchemy +2');
  assert.equal(T.studySummary({ roll: '2d10 + Reason', skills: ['Magic', 'Alchemy', 'Lore'], skillBonus: 2 }), 'Study: 2d10 + Reason · Magic, Alchemy or Lore +2');
  assert.equal(T.studySummary({ roll: '2d10 + Reason' }), 'Study: 2d10 + Reason');
  const line = { id: 1, itemId: 'blood', name: 'Vial of black blood', tags: [], mode: 'take', qty: 1, locked: true,
    study: { ...st, tiers: ['11 or less', '12 to 16', '17 or more'], says: ['a wrong answer', 'the answer, at a cost', 'the answer'] } };
  const h = T.card({ id: 's', source: 'Ashen drake', copy: 1, copies: 1, at: '2026-12-01T00:00:00Z', byHand: true, lines: [line] }, { acts: () => '' });
  assert.match(h, /Study: 2d10 \+ Reason · <b>medium test<\/b> · Magic or Alchemy \+2/);
  assert.match(h, /11 or less <b>a wrong answer<\/b>/);
  assert.match(h, /12 to 16 <b>the answer, at a cost<\/b>/);
  assert.match(h, /17 or more <b>the answer<\/b>/);
});

test('a line for a carried item says it stays in the pack', () => {
  const line = { id: 2, itemId: 'blood', name: 'Vial of black blood', tags: [], mode: 'carried', locked: true, study: { roll: '2d10 + Reason', carried: 'Saatraaol', tiers: [], says: [] } };
  assert.match(T.card({ id: 's', source: 'Carried by Saatraaol', copy: 1, copies: 1, at: '2026-12-01T00:00:00Z', byHand: true, lines: [line] }, { acts: () => '' }), /In Saatraaol’s pack: it stays there/);
  assert.match(T.card({ id: 's', source: 'x', copy: 1, copies: 1, at: '2026-12-01T00:00:00Z', lines: [{ ...line, itemId: undefined, name: 'Something unidentified' }] }, { acts: () => '' }), /In Saatraaol’s pack: it stays there/);
});

const base = { hero: 'Saatraaol', dice: [9, 6], sides: 10, terms: [{ text: '2d10', n: 15 }, { text: 'Reason, from Saatraaol’s sheet', n: 2 }, { text: 'Magic, a skill on Saatraaol’s sheet', n: 2 }], total: 19, tier: 2, tiers: ['11 or less', '12 to 16', '17 or more'], mode: 'take', notes: [] };

test('a result card shows the label and the Director’s line, and the skill term', () => {
  const h = T.studied({ ...base, outcome: 'success', label: 'succeeds', says: 'Drake blood, from a drake the Red Tide touched.', known: true, item: 'Vial of black blood' }, 5);
  assert.match(h, /<p class="cra-fine">succeeds\.<\/p>/);
  assert.match(h, /<p class="crp-said">“Drake blood, from a drake the Red Tide touched\.”<\/p>/);
  assert.match(h, /Magic, a skill on Saatraaol’s sheet/);
  // Only the reward names the recipes.
  assert.doesNotMatch(h, /No recipe the party knows/);
  assert.match(T.studied({ ...base, outcome: 'success_reward', label: 'succeeds, with a reward', known: true, item: 'X' }, 5), /No recipe the party knows uses it/);
  const carried = T.studied({ ...base, mode: 'carried', outcome: 'success', label: 'succeeds', known: true, item: 'Vial' }, 5);
  assert.match(carried, /it stays in Saatraaol’s pack\./);
});

test('a miss with a line reads the line as the finding, and says when they may try again', () => {
  const miss = { ...base, total: 7, tier: 0, outcome: 'fail', label: 'fails', says: 'Troll blood: it should close wounds.', known: false };
  const h = T.studied(miss, 5);
  assert.match(h, /<p class="crp-said">“Troll blood: it should close wounds\.”<\/p>/);
  assert.match(h, /can try again after the next respite/);
  assert.doesNotMatch(h, /wrong|consequence/);
  assert.match(T.studied({ ...miss, retry: 'say' }, 5), /can try again when the Director says something has changed/);
  // The line is escaped.
  assert.doesNotMatch(T.studied({ ...miss, says: '<b>x</b>' }, 5), /<b>x/);
});

test('a player’s miss with a line reads as that line, and a Director’s still reads as a miss', () => {
  const miss = { ...base, tier: undefined, total: 8, outcome: 'fail', label: 'fails', says: 'Troll blood: it should close wounds.', known: false };
  const player = T.studied({ ...miss, player: true }, 5);
  assert.match(player, /Saatraaol learns:/);
  assert.match(player, /<p class="crp-said">“Troll blood: it should close wounds\.”<\/p>/);
  assert.doesNotMatch(player, /fails|can’t be sure|unidentified|crp-made/);
  const director = T.studied({ ...miss, tier: 0 }, 5);
  assert.match(director, /<p class="cra-fine">fails\.<\/p>/);
  assert.match(director, /can’t be sure/);
  // With no line the player's card is as it was.
  assert.match(T.studied({ ...miss, says: '', player: true }, 5), /can’t make it out/);
});
