// discover_sky.test.mjs: the words over the front page's sky.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import vm from 'node:vm';

const here = path.dirname(fileURLToPath(import.meta.url));
const src = readFileSync(path.join(here, '..', '..', 'static', 'js', 'widgets', 'discover_sky.js'), 'utf8');
const sandbox = { module: { exports: {} } };
vm.runInNewContext(src, sandbox);
const S = sandbox.module.exports;

test('ordinal', () => {
  for (const [n, want] of [[1, '1st'], [2, '2nd'], [3, '3rd'], [4, '4th'], [11, '11th'], [12, '12th'], [13, '13th'], [21, '21st'], [112, '112th'], [30, '30th']]) {
    assert.equal(S.ordinal(n), want);
  }
});

test('dayPart: a low sun is dawn on its way up and dusk on its way down', () => {
  for (const [deg, falling, through, want] of [
    [-40, false, 0.02, 'night'], [-3, false, 0.25, 'dawn'], [-3, true, 0.77, 'dusk'],
    [30, false, 0.38, 'morning'], [60, false, 0.5, 'midday'], [30, true, 0.65, 'afternoon'],
  ]) assert.equal(S.dayPart(deg, falling, through), want);
});

const cal = {
  current_month: 2, current_day: 9, moons: [{}, {}],
  months: [{ name: 'Sowing', days: 30 }, { name: 'Threshing', days: 30 }, { name: 'Midwinter', days: 1, is_intercalary: true }],
};
const sky = { sunDeg: -3, falling: true, through: 0.77, moonsUp: 2, weather: 'Light rain' };

test('sentence: says what the sky shows and leaves out the rest', () => {
  const cases = [
    { name: 'everything', cal, sky, want: 'Right now in Ember: dusk, light rain, two moons up, the 9th of Threshing' },
    { name: 'clear, no moon', cal, sky: { ...sky, moonsUp: 0, weather: 'Clear skies' }, want: 'Right now in Ember: dusk, the 9th of Threshing' },
    { name: 'one of two', cal, sky: { ...sky, moonsUp: 1, weather: '' }, want: 'Right now in Ember: dusk, one moon up, the 9th of Threshing' },
    { name: 'the only moon', cal: { ...cal, moons: [{}] }, sky: { ...sky, moonsUp: 1, weather: '' }, want: 'Right now in Ember: dusk, the moon is up, the 9th of Threshing' },
    { name: 'a day outside the months', cal: { ...cal, current_month: 3, current_day: 1 }, sky: { ...sky, moonsUp: 0, weather: '' }, want: 'Right now in Ember: dusk, Midwinter' },
    { name: 'no month', cal: { current_month: 1, current_day: 1 }, sky: { ...sky, moonsUp: 0, weather: '' }, want: 'Right now in Ember: dusk' },
  ];
  for (const c of cases) assert.equal(S.sentence('Ember', c.cal, c.sky), c.want, c.name);
});
