// hero_styles.test.mjs — the hero styles' data and who wins
// (static/js/condition_looks/hero_styles.js): which look an ability plays,
// and the order the Hero stage and the Foundry module both follow: the
// campaign style, a look set on the ability, the hero's style, the hero's
// pick for the ability, a hero's pick counting only while offered.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import * as H from '../../static/js/condition_looks/hero_styles.js';

test('the styles and shapes are the approved ones, in their order', () => {
  assert.deepEqual(H.STYLES.map((s) => s.slug), ['ember', 'hallowed', 'grave', 'wild', 'void']);
  assert.deepEqual(H.STYLES.map((s) => s.i), [0, 1, 2, 3, 4]);
  const shapes = Object.fromEntries(Object.entries(H.LOOKS).filter(([, l]) => l.shapes.length).map(([k, l]) => [k, l.shapes.map((s) => s.name)]));
  assert.deepEqual(shapes, {
    mend: ['Thread', 'Hands', 'Pillar'],
    ward: ['Iron ring', 'Rune shell', 'Bone cage'],
    judge: ['Sigil', 'Brand', 'Chain'],
    blade: ['Clean arc', 'Double cut', 'Heavy cleave'],
  });
});

test('an ability plays its look by name, and a melee weapon strike is a blade', () => {
  assert.equal(H.lookOf({ name: 'Healing Grace' }), 'mend');
  assert.equal(H.lookOf({ name: 'healing  grace' }), 'mend');
  assert.equal(H.lookOf({ name: 'Blessed Light' }), 'rally');
  assert.equal(H.lookOf({ name: 'Lightfall' }), 'ash');
  assert.equal(H.lookOf({ name: "Warrior's Prayer" }), 'ward', 'a straight apostrophe matches the curly one');
  assert.equal(H.lookOf({ name: '"Strike Now!"' }), 'rally');
  assert.equal(H.lookOf({ name: 'Judgment' }), 'judge');
  assert.equal(H.lookOf({ name: 'Word of Judgment' }), 'curse');
  assert.equal(H.lookOf({ name: 'Brutal Slam', keywords: ['Melee', 'Strike', 'Weapon'] }), '', 'a slam is a blunt blow');
  assert.equal(H.lookOf({ name: 'Gouge', keywords: ['Melee', 'Strike', 'Weapon'] }), 'blade');
  assert.equal(H.lookOf({ name: 'Gouge', keywords: 'Melee, Strike, Weapon' }), 'blade');
  assert.equal(H.lookOf({ name: 'Gouge', keywords: ['Strike', 'Weapon'], distanceType: 'melee' }), 'blade');
  assert.equal(H.lookOf({ name: 'Arrow Rain', keywords: ['Ranged', 'Strike', 'Weapon'] }), '');
  assert.equal(H.lookOf({ name: 'Hex Blade', keywords: ['Magic', 'Melee', 'Strike', 'Weapon'] }), '');
  assert.equal(H.lookOf({ name: 'Unknown Gift' }), '');
});

test('a page lists its abilities with a look, once each', () => {
  const fields = { abilities_json: JSON.stringify([
    { name: 'Healing Grace' }, { name: 'Healing  Grace' }, { name: 'Blessed Light' }, { name: 'Lightfall' }, { name: 'Nothing Much' }, { name: 3 },
  ]) };
  assert.deepEqual(H.abilitiesOf(fields), [
    { key: 'healing grace', name: 'Healing Grace', look: 'mend' },
    { key: 'blessed light', name: 'Blessed Light', look: 'rally' },
    { key: 'lightfall', name: 'Lightfall', look: 'ash' },
  ]);
  assert.deepEqual(H.abilitiesOf({ abilities_json: 'not json' }), []);
  assert.equal(H.doesOf({ key: 'lightfall', look: 'ash' }, 'Sister Vell'), 'Sister Vell steps through light');
  assert.equal(H.doesOf({ key: 'healing grace', look: 'mend' }, 'Sister Vell'), 'an ally spends a Recovery');
});

test('style: campaign, then the ability, then the hero, then the hero for that ability', () => {
  const campaign = { defaults: { style: 'grave' }, abilities: { 'blessed light': { style: 'wild' } } };
  assert.equal(H.styleFor({}, {}, 'healing grace', true), 'ember', 'no campaign style is Ember');
  assert.equal(H.styleFor(campaign, {}, 'healing grace', true), 'grave');
  assert.equal(H.styleFor(campaign, {}, 'blessed light', true), 'wild');
  const picks = { '*': { style: 'hallowed' }, 'healing grace': { style: 'void' } };
  assert.equal(H.styleFor(campaign, picks, 'blessed light', true), 'hallowed');
  assert.equal(H.styleFor(campaign, picks, 'healing grace', true), 'void');
  assert.equal(H.styleFor(campaign, picks, '', true), 'hallowed', 'the hero style alone');
  assert.equal(H.styleFor(campaign, { '*': { style: 'neon' } }, 'x', true), 'grave', 'an unknown style is passed over');
});

test("a hero's pick counts only while offered; a creature's always", () => {
  const campaign = { defaults: { style: 'ember' }, offered: { style: ['ember', 'hallowed'] } };
  const picks = { '*': { style: 'void' }, 'healing grace': { style: 'hallowed' } };
  assert.equal(H.styleFor(campaign, picks, 'blessed light', true), 'ember');
  assert.equal(H.styleFor(campaign, picks, 'healing grace', true), 'hallowed');
  assert.equal(H.styleFor(campaign, picks, 'blessed light', false), 'void');
  assert.deepEqual(H.stylesFor(campaign).map((s) => s.slug), ['ember', 'hallowed']);
  assert.deepEqual(H.stylesFor({ defaults: { style: 'wild' }, offered: { style: [] } }).map((s) => s.slug), ['wild'], 'the campaign style is always there');
});

test('shape: the first offered, then the ability, then the hero', () => {
  assert.equal(H.shapeFor({}, {}, 'healing grace', 'mend', true), 'thread');
  assert.equal(H.shapeFor({}, {}, 'blessed light', 'rally', true), '', 'a look with one shape');
  const off = { offered: { shape: ['hands', 'pillar', 'chain'] } };
  assert.equal(H.shapeFor(off, {}, 'healing grace', 'mend', true), 'hands', 'a hero never plays a shape turned off');
  assert.equal(H.shapeFor(off, {}, 'healing grace', 'mend', false), 'thread', 'a creature plays the approved shape');
  assert.equal(H.shapeFor(off, { 'healing grace': { shape: 'pillar' } }, 'healing grace', 'mend', true), 'pillar');
  assert.equal(H.shapeFor(off, { 'healing grace': { shape: 'thread' } }, 'healing grace', 'mend', true), 'hands', 'a pick not offered is kept but not played');
  assert.equal(H.shapeFor(off, { 'healing grace': { shape: 'chain' } }, 'healing grace', 'mend', true), 'hands', 'a shape of another look is passed over');
  assert.equal(H.shapeFor({ abilities: { 'healing grace': { shape: 'pillar' } } }, {}, 'healing grace', 'mend', true), 'pillar');
  assert.deepEqual(H.shapesFor(off, 'mend').map((s) => s.slug), ['hands', 'pillar']);
});
