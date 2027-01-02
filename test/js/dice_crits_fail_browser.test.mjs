// dice_crits_fail_browser.test.mjs — every crit failure plays its grand and
// its echo in a real Chromium without an error. Separate from
// dice_browser.test.mjs because the crits play in real time on a software
// GPU, so CI gives them a runner of their own.
//
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { skip, playCrits, cutShort } from './_dice_page.mjs';

test('every crit failure plays its grand and its echo, without an error', { skip, timeout: 600000 }, async (t) => {
  assert.deepEqual(await playCrits(t, 'fail'), ['bloodeyes', 'brokentable', 'candles', 'chains', 'coffin', 'gorgon', 'holeout', 'maelstrom', 'misfire', 'nightcloak', 'pit', 'rift', 'rot', 'silk', 'void', 'voidhunger', 'wardbreak', 'wilt']);
});

test('a 3D crit failure cut short leaves no title, and a skipped one leaves every die flat', { skip, timeout: 600000 }, async (t) => {
  for (const r of await cutShort(t, 'fail')) {
    assert.ok(r.shown, `${r.key}: its title showed`);
    assert.equal(r.left, false, `${r.key}: no title left after a stop`);
    assert.ok(r.tip < 3, `${r.key}: tipped ${r.tip} degrees after a skip`);
  }
});
