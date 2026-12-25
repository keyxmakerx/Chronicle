// encounter_run.test.mjs: the pure helpers of the DM Screen's Fight tab:
// turn order, stepping through turns and rounds, and the edits to a line.
// The file is loaded in a bare vm context, the way the server ships it.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const src = readFileSync(join(here, '..', '..', 'internal', 'plugins', 'encounters', 'static', 'js', 'encounter_run.js'), 'utf8');

function load() {
  const sandbox = { window: {}, console };
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  return sandbox.window.EncounterRunHelpers;
}

const plain = (o) => JSON.parse(JSON.stringify(o));

function fight(H) {
  return H.normaliseRun({
    name: 'Ambush in the nave', round: 1, turn: '',
    lines: [
      { id: 'h-1', kind: 'hero', name: 'Kestrel Vane', hp: [null] },
      { id: 'r1', kind: 'creature', name: 'Drowned Acolyte', hp: [null, null, null, null] },
      { id: 'r2', kind: 'creature', name: 'Storm-eel', hp: [null] },
      { id: 'r3', kind: 'creature', name: 'Reinforcements', hp: [null, null], waiting: true }
    ]
  });
}

test('turn order is initiative high to low, unset last, ties as listed, waiting left out', () => {
  const H = load();
  let r = fight(H);
  r = H.setInit(r, 'r2', 9);
  r = H.setInit(r, 'h-1', 18);
  assert.deepEqual(plain(H.order(r).map((l) => l.id)), ['h-1', 'r2', 'r1']);
  r = H.setInit(r, 'r1', 18);
  assert.deepEqual(plain(H.order(r).map((l) => l.id)), ['h-1', 'r1', 'r2'], 'a tie keeps the listed order');
  assert.deepEqual(plain(H.shown(r).map((l) => l.id)), ['h-1', 'r1', 'r2'], 'before the first turn the list stays as listed');
  r = H.setInit(r, 'r2', 30);
  assert.deepEqual(plain(H.shown(r).map((l) => l.id)), ['h-1', 'r1', 'r2'], 'typing initiative never moves a line before the first turn');
  r = H.nextTurn(r);
  assert.deepEqual(plain(H.shown(r).map((l) => l.id)), ['r2', 'h-1', 'r1'], 'from the first turn on the list is in turn order');
});

test('next turn starts round 1, steps through the order and wraps to a new round', () => {
  const H = load();
  let r = H.setInit(H.setInit(fight(H), 'h-1', 18), 'r1', 14);
  r = H.nextTurn(r);
  assert.equal(r.turn, 'h-1');
  assert.equal(r.round, 1);
  r = H.nextTurn(r);
  assert.equal(r.turn, 'r1');
  r = H.nextTurn(r);
  assert.equal(r.turn, 'r2', 'a line without initiative still gets a turn, last');
  r = H.nextTurn(r);
  assert.equal(r.turn, 'h-1');
  assert.equal(r.round, 2);
  r = H.bringIn(r, 'r3');
  assert.deepEqual(plain(H.order(r).map((l) => l.id)), ['h-1', 'r1', 'r2', 'r3'], 'a line brought in joins the order');
  assert.equal(H.nextTurn(H.normaliseRun({ round: 1, lines: [] })).turn, '', 'an empty fight has no turn');
});

test('hit point boxes show full until touched, and a box at zero is down', () => {
  const H = load();
  let r = H.setMax(fight(H), 'r1', 9);
  let l = r.lines[1];
  assert.equal(H.current(l, 0), 9);
  assert.equal(H.isDown(l, 0), false);
  r = H.setHP(r, 'r1', 2, 0);
  l = r.lines[1];
  assert.equal(H.current(l, 2), 0);
  assert.equal(H.isDown(l, 2), true);
  assert.equal(H.current(l, 3), 9, 'only the touched copy changes');
  assert.equal(H.current(r.lines[0], 0), null, 'no full hit points known shows nothing');
  assert.equal(H.setHP(r, 'r1', 9, 3).lines[1].hp.length, 4, 'a box that is not there is ignored');
});

test('typed numbers clear on empty, ignore junk and stay in range', () => {
  const H = load();
  assert.equal(H.parseNum('', 0, 10), null);
  assert.equal(H.parseNum(' 7 ', 0, 10), 7);
  assert.equal(H.parseNum('-3', -99, 999), -3);
  assert.equal(H.parseNum('12', 0, 10), 10);
  assert.equal(H.parseNum('abc', 0, 10), undefined);
  assert.equal(H.parseNum('1.5', 0, 10), undefined);
});

test('conditions are added once whatever their case, up to the limit, and removed by name', () => {
  const H = load();
  let r = H.addCond(fight(H), 'r2', ' Grappled ');
  r = H.addCond(r, 'r2', 'grappled');
  r = H.addCond(r, 'r2', '');
  assert.deepEqual(plain(r.lines[2].conds), ['Grappled']);
  for (let i = 0; i < 20; i++) r = H.addCond(r, 'r2', 'C' + i);
  assert.equal(r.lines[2].conds.length, H.LIM.conds);
  r = H.removeCond(r, 'r2', 'Grappled');
  assert.equal(r.lines[2].conds.indexOf('Grappled'), -1);
  assert.equal(H.addCond(r, 'r1', 'x'.repeat(60)).lines[1].conds[0].length, H.LIM.cond);
});

test('normaliseRun fills what a short answer lacks', () => {
  const H = load();
  assert.equal(H.normaliseRun(null), null);
  const r = H.normaliseRun({ lines: [{ id: 'a', name: 'A' }] });
  assert.equal(r.round, 1);
  assert.equal(r.turn, '');
  assert.deepEqual(plain(r.lines[0].hp), [null]);
  assert.equal(r.lines[0].kind, 'creature');
  assert.deepEqual(plain(r.lines[0].conds), []);
});

test('a creature’s drop chip says what its page leaves, and nothing when no page has a drop list', () => {
  const H = load();
  const leaves = { troll: 'Has a drop list', rat: 'No drop list' };
  const cases = [
    { name: 'a page with a list', line: { kind: 'creature', entityId: 'troll' }, leaves, want: 'Has a drop list' },
    { name: 'a page without one', line: { kind: 'creature', entityId: 'rat' }, leaves, want: 'No drop list' },
    { name: 'a row with no page', line: { kind: 'creature', entityId: '' }, leaves, want: 'No page, so no drops' },
    { name: 'a page the server said nothing about', line: { kind: 'creature', entityId: 'bat' }, leaves, want: '' },
    { name: 'a hero', line: { kind: 'hero', entityId: '' }, leaves, want: '' },
    { name: 'no drop lists anywhere', line: { kind: 'creature', entityId: '' }, leaves: {}, want: '' },
    { name: 'an older server', line: { kind: 'creature', entityId: 'troll' }, leaves: undefined, want: '' },
  ];
  for (const c of cases) assert.equal(H.dropNote(c.leaves, c.line), c.want, c.name);
});

test('a scene run keeps its rows and when each was shown; an old run reads as a fight', () => {
  const H = load();
  assert.equal(fight(H).kind, 'fight');
  const r = H.normaliseRun({ name: 'The Gilded Flagon', kind: 'scene', shows: [
    { id: 's1', kind: 'page', entityId: 'p1', label: 'Lastwell', shownAt: '2026-11-08T20:00:00Z' },
    { id: 's2', kind: 'note', label: 'A vial', text: 'Pine.', to: 'u-ash' }
  ] });
  assert.equal(r.kind, 'scene');
  assert.deepEqual(plain(r.shows.map((s) => [s.id, !!s.shownAt, s.to || ''])), [['s1', true, ''], ['s2', false, 'u-ash']]);
});

// The Fight tab lists every fight: Ready first, the rest below, the nearest
// few shown and the tail folded behind "Show all N".
const fights = (n, ready) => Array.from({ length: n }, (_, i) => ({ id: (ready ? 'r' : 'p') + i, name: 'F' + i }));

test('groupFights shows the nearest three, Ready first, and folds the rest', () => {
  const H = load();
  const g = plain(H.groupFights(fights(1, true), fights(8, false), 8, false));
  assert.deepEqual(g.ready.map((e) => e.id), ['r0']);
  assert.deepEqual(g.planned.map((e) => e.id), ['p0', 'p1']);
  assert.equal(g.total, 9);
  assert.equal(g.canFold, true);
  assert.equal(g.unlisted, 0);
});

test('groupFights with Show all lists everything and says how many the server left out', () => {
  const H = load();
  const g = plain(H.groupFights(fights(1, true), fights(4, false), 150, true));
  assert.equal(g.ready.length, 1);
  assert.equal(g.planned.length, 4);
  assert.equal(g.total, 151);
  assert.equal(g.unlisted, 146);
});

test('groupFights keeps a short list whole and offers no fold', () => {
  const H = load();
  const g = plain(H.groupFights(fights(1, true), fights(2, false), 2, false));
  assert.equal(g.ready.length + g.planned.length, 3);
  assert.equal(g.canFold, false);
});

test('groupFights with more Ready than fit shows only Ready, and none planned', () => {
  const H = load();
  const g = plain(H.groupFights(fights(5, true), fights(2, false), 2, false));
  assert.equal(g.ready.length, 3);
  assert.equal(g.planned.length, 0);
  assert.equal(g.total, 7);
});

test('groupFights with no fights at all has a zero total', () => {
  const H = load();
  const g = plain(H.groupFights([], [], 0, false));
  assert.equal(g.total, 0);
  assert.equal(g.canFold, false);
});

test('fightLine names the adventure and how many foes, or that there are none yet', () => {
  const H = load();
  assert.equal(H.fightLine({ page: { name: 'Clear the cellar' }, creatureCount: 6 }), 'Clear the cellar · 6 foes');
  assert.equal(H.fightLine({ page: { name: 'The Shatter Road' }, creatureCount: 0 }), 'The Shatter Road · no foes yet');
  assert.equal(H.fightLine({ page: { name: 'Hollowmere' }, creatureCount: 1 }), 'Hollowmere · 1 foe');
  assert.equal(H.fightLine({ page: { name: 'Hollowmere' }, kind: 'scene', showCount: 2 }), 'Hollowmere · Scene · 2 things to show');
});

// A fight whose sides take turns (a system's fight rules, Draw Steel).
function sidesFight(H) {
  return H.normaliseRun({
    name: 'Ambush at the Lastwell', round: 1, turn: '', turns: 'sides',
    director: 6, directorLabel: 'Malice', directorGrows: true, party: 2, partyLabel: 'Hero tokens',
    lines: [
      { id: 'h-1', kind: 'hero', name: 'Tyne', hp: [null] },
      { id: 'h-2', kind: 'hero', name: 'Orsolya', hp: [null] },
      { id: 'r1', kind: 'creature', name: 'Goblin skirmishers', hp: [null, null, null, null], squad: true, max: 5 },
      { id: 'r2', kind: 'creature', name: 'Bugbear chief', hp: [null], villainMax: 3 },
      { id: 'r3', kind: 'creature', name: 'Wolves', hp: [null], waiting: true }
    ]
  });
}

test('sides: the pick passes to the other side while it has anyone left', () => {
  const H = load();
  let r = H.pickFirst(sidesFight(H), 'heroes');
  assert.equal(r.first, 'heroes');
  assert.equal(r.side, 'heroes');
  r = H.markActed(r, 'h-1', true);
  assert.equal(r.side, 'enemies');
  r = H.markActed(r, 'r1', true);
  assert.equal(r.side, 'heroes');
  r = H.markActed(r, 'h-2', true);
  assert.equal(r.side, 'enemies');
  assert.equal(H.roundDone(r), false);
  // The heroes are all done, so the enemies' last one keeps the pick.
  r = H.markActed(r, 'r2', true);
  assert.equal(H.roundDone(r), true, 'the waiting wolves are not in the round');
  // Taking a mark back leaves whose pick it is alone.
  const back = H.markActed(r, 'r2', false);
  assert.equal(back.lines[3].acted, false);
  assert.equal(back.side, r.side);
});

test('sides: a side with no one left lets the other side go on', () => {
  const H = load();
  let r = H.pickFirst(sidesFight(H), 'enemies');
  r = H.markActed(r, 'r1', true);
  r = H.markActed(r, 'h-1', true);
  r = H.markActed(r, 'r2', true);
  assert.equal(r.side, 'heroes');
  assert.deepEqual(plain(H.waitingOn(r, 'heroes').map((l) => l.id)), ['h-2']);
});

// Two heroes against a solo with two turns, and maybe a helper.
function soloFight(H, helper) {
  const lines = [
    { id: 'h-1', kind: 'hero', name: 'Tyne', hp: [null] },
    { id: 'h-2', kind: 'hero', name: 'Orsolya', hp: [null] },
    { id: 's', kind: 'creature', name: 'Lich', hp: [null], twice: true }
  ];
  if (helper) lines.push({ id: 'x', kind: 'creature', name: 'Ghoul', hp: [null] });
  return H.pickFirst(H.normaliseRun({ round: 1, turns: 'sides', lines }), 'enemies');
}

test('sides: a solo takes two turns, with someone else in between', () => {
  const H = load();
  let r = H.markActed(soloFight(H), 's', true);
  assert.deepEqual([r.lines[2].took, r.lines[2].acted, r.side], [1, false, 'heroes']);
  assert.equal(H.markActed(r, 's', true).lines[2].took, 1, 'not straight after its first');
  r = H.markActed(r, 'h-1', true);
  assert.equal(r.side, 'enemies');
  r = H.markActed(r, 's', true);
  assert.deepEqual([r.lines[2].took, r.lines[2].acted, r.side], [2, true, 'heroes']);
  assert.equal(H.roundDone(r), false);
  r = H.markActed(r, 'h-2', true);
  assert.equal(H.roundDone(r), true);
  const back = H.markActed(r, 's', false);
  assert.deepEqual([back.lines[2].took, back.lines[2].acted], [1, false]);
  assert.equal(H.roundDone(back), false, 'its second turn is open again');
  const next = H.nextRound(r);
  assert.deepEqual([next.lines[2].took, next.lines[2].acted, next.last], [0, false, '']);
});

test('sides: with the heroes done, another enemy goes between a solo’s turns, and alone it does not go again', () => {
  const H = load();
  let r = soloFight(H, true);
  for (const id of ['h-1', 'h-2', 's']) r = H.markActed(r, id, true);
  assert.equal(r.side, 'enemies');
  assert.deepEqual(plain(H.canAct(r, 'enemies').map((l) => l.id)), ['x']);
  r = H.markActed(r, 'x', true);
  assert.deepEqual(plain(H.canAct(r, 'enemies').map((l) => l.id)), ['s']);
  let alone = soloFight(H);
  for (const id of ['h-1', 'h-2', 's']) alone = H.markActed(alone, id, true);
  assert.equal(H.roundDone(alone), true);
  const back = H.normaliseRun(plain(alone));
  assert.deepEqual([back.last, back.lines[2].took], ['s', 1], 'the count survives a save');
});

test('sides: a new round clears the marks, gives the pick back and grows the pool', () => {
  const H = load();
  let r = H.pickFirst(sidesFight(H), 'enemies');
  r = H.markActed(r, 'r1', true);
  r = H.markActed(r, 'h-1', true);
  r = H.nextRound(r);
  assert.equal(r.round, 2);
  assert.equal(r.side, 'enemies');
  assert.ok(r.lines.every((l) => !l.acted));
  assert.equal(r.director, 6 + 2 + 2, 'two heroes plus round 2');
  assert.equal(r.party, 2, 'the heroes’ pool does not grow');
  const flat = H.nextRound(H.normaliseRun(Object.assign(plain(r), { directorGrows: false })));
  assert.equal(flat.director, r.director);
});

test('sides: pools stay between 0 and the limit, and a missing pool stays missing', () => {
  const H = load();
  const r = sidesFight(H);
  assert.equal(H.setPool(r, 'director', -3).director, 0);
  assert.equal(H.setPool(r, 'party', 1e9).party, H.LIM.pool);
  const none = H.normaliseRun(Object.assign(plain(r), { party: null }));
  assert.equal(H.setPool(none, 'party', 4).party, null);
});

test('sides: a filled pool offers the old number until the pool or the round moves', () => {
  const H = load();
  const filled = H.normaliseRun(Object.assign(plain(sidesFight(H)), { party: 4, partyLeft: 2 }));
  assert.equal(filled.partyLeft, 2);
  const kept = H.setPool(filled, 'party', filled.partyLeft);
  assert.equal(kept.party, 2);
  assert.equal(kept.partyLeft, null);
  assert.equal(H.setPool(filled, 'party', 5).partyLeft, null, 'a number set by hand is the DM’s');
  assert.equal(H.setPool(filled, 'director', 9).partyLeft, 2, 'the Director’s pool has no say');
  assert.equal(H.nextRound(H.pickFirst(filled, 'heroes')).partyLeft, null);
  assert.equal(sidesFight(H).partyLeft, null);
});

test('sides: a squad shares one box and counts who is left', () => {
  const H = load();
  const r = sidesFight(H);
  const sq = r.lines[2];
  assert.equal(H.squadFull(sq), 20);
  assert.equal(H.squadLeft(sq), 4);
  assert.equal(H.squadLeft(H.setSquadPool(r, 'r1', 11).lines[2]), 3);
  assert.equal(H.squadLeft(H.setSquadPool(r, 'r1', 10).lines[2]), 2);
  assert.equal(H.squadLeft(H.setSquadPool(r, 'r1', 0).lines[2]), 0);
  const unknown = H.normaliseRun(Object.assign(plain(r), {})).lines[2];
  unknown.max = null;
  assert.equal(H.squadFull(unknown), null);
  assert.equal(H.squadLeft(unknown), 4);
});

test('sides: villain actions mark in order and a used one can be taken back', () => {
  const H = load();
  let r = sidesFight(H);
  r = H.markVillain(r, 'r2', 1);
  assert.equal(r.lines[3].villain, 1);
  r = H.markVillain(r, 'r2', 3);
  assert.equal(r.lines[3].villain, 3);
  r = H.markVillain(r, 'r2', 2);
  assert.equal(r.lines[3].villain, 1, 'pressing a used dot takes it and the ones after back');
  r = H.markVillain(r, 'r2', 9);
  assert.equal(r.lines[3].villain, 3, 'kept to the creature’s villain actions');
});

test('a fight without sides reads as before', () => {
  const H = load();
  const r = H.normaliseRun({ round: 1, lines: [{ id: 'a', kind: 'creature', name: 'A', hp: [null] }] });
  assert.equal(r.turns, '');
  assert.equal(r.director, null);
  assert.equal(r.party, null);
  assert.equal(r.lines[0].acted, false);
  assert.equal(r.lines[0].squad, false);
});

test('the award offers the win to the heroes who fought, never in a scene', () => {
  const H = load();
  const lines = [
    { id: 'h1', kind: 'hero', name: 'Tyne', entityId: 'tyne', hp: [null] },
    { id: 'h2', kind: 'hero', name: 'Guest', entityId: '', hp: [null] },
    { id: 'c1', kind: 'creature', name: 'Goblin', entityId: 'gob', hp: [null] },
  ];
  const a = H.awardFor(H.normaliseRun({ round: 2, awardLabel: 'Award a victory', lines }));
  assert.equal(a.label, 'Award a victory');
  assert.equal(JSON.stringify(a.heroes), '["tyne"]');
  assert.equal(H.awardFor(H.normaliseRun({ round: 2, lines })), null, 'no award without the game’s label');
  assert.equal(H.awardFor(H.normaliseRun({ kind: 'scene', awardLabel: 'Award a victory', lines })), null);
  assert.equal(H.awardFor(H.normaliseRun({ awardLabel: 'Award a victory', lines: [lines[2]] })), null, 'no heroes, no award');
});

test('merge keeps both screens\' changes to different things', () => {
  const H = load();
  const base = fight(H);
  const mine = H.setInit(base, 'r2', 9);
  const theirs = H.setInit(base, 'h-1', 18);
  const m = H.merge(base, mine, theirs);
  assert.deepEqual(plain(m.lost), []);
  assert.equal(m.run.lines.find((l) => l.id === 'r2').init, 9);
  assert.equal(m.run.lines.find((l) => l.id === 'h-1').init, 18);
});

test('merge names what both changed differently and leaves theirs', () => {
  const H = load();
  const base = fight(H);
  const m = H.merge(base, H.setHP(base, 'r2', 0, 5), H.setHP(base, 'r2', 0, 3));
  assert.equal(m.run.lines.find((l) => l.id === 'r2').hp[0], 3);
  assert.deepEqual(plain(m.lost), ['Storm-eel: health 5 (it is 3 now)']);
  assert.deepEqual(plain(H.merge(base, H.setHP(base, 'r2', 0, 5), H.setHP(base, 'r2', 0, 5)).lost), []);
});

test('merge applies added and removed conditions over theirs', () => {
  const H = load();
  const base = H.addCond(fight(H), 'r2', 'Slowed');
  const mine = H.removeCond(H.addCond(base, 'r2', 'Weakened'), 'r2', 'Slowed');
  const m = H.merge(base, mine, H.addCond(base, 'r2', 'Bleeding'));
  assert.deepEqual(plain(m.run.lines.find((l) => l.id === 'r2').conds), ['Bleeding', 'Weakened']);
  assert.deepEqual(plain(m.lost), []);
});

test('merge names every change when the fight is no longer running', () => {
  const H = load();
  const base = fight(H);
  const m = H.merge(base, H.addCond(H.setHP(base, 'r2', 0, 5), 'r2', 'Slowed'), null);
  assert.equal(m.run, null);
  assert.deepEqual(plain(m.lost), ['Storm-eel: health 5', 'Storm-eel: Slowed added']);
});
