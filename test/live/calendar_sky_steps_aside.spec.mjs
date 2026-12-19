// calendar_sky_steps_aside.spec.mjs: the sky over the calendar folds itself
// away when the browser struggles to draw it.
//
// A player's browser that cannot keep up (slow frames, long pauses, a heap
// near its limit) must not be dragged down by a moving sky. The sky's painters
// are slowed here on purpose, so every frame takes 300 ms: the sky must fold
// into its chip, say why, leave the player's own fold choice alone, and open
// again only as a still picture for the rest of the visit. A sky that keeps up
// stays open and keeps moving.
//
// RUN: tools/live-checks.sh test/live/calendar_sky_steps_aside.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, enableAddons, addMember, done, once, BASE } from './_live.mjs';

after(done);

const setup = once(async () => {
  const owner = await person({ tag: 'skyaside' });
  const cid = await newCampaign(owner, 'Sky steps aside');
  await enableAddons(owner, cid, '*');
  const cal = await owner.api(`/campaigns/${cid}/calendars/presets/harptos`, { method: 'POST', body: {} });
  assert.equal(cal.status, 201, 'calendar preset: ' + cal.status);
  return { owner, cid, calendar: cal.body.calendar.id };
});

// A player with motion on (the live checks otherwise ask for reduced motion,
// which holds the sky still from the start). slow makes every sky frame cost
// 300 ms; either way paints are counted.
async function player(slow) {
  const { owner, cid, calendar } = await setup();
  const who = await person({ tag: 'skyaside-pl', context: { reducedMotion: 'no-preference' } });
  await addMember(owner, cid, who);
  await who.ctx.addInitScript((slow) => {
    window.__skyPaints = 0;
    const busy = (ms) => { const end = performance.now() + ms; while (performance.now() < end) { /* a browser that cannot keep up */ } };
    const wrap = (obj, name) => {
      const v = obj[name];
      obj[name] = function () { window.__skyPaints++; if (slow) busy(300); return v.apply(this, arguments); };
    };
    let sky2d, skyGL;
    Object.defineProperty(window, 'Sky2D', { configurable: true, get: () => sky2d, set: (x) => { sky2d = x; wrap(x, 'draw'); } });
    Object.defineProperty(window, 'SkyGL', { configurable: true, get: () => skyGL, set: (x) => { skyGL = x; wrap(x, 'paint'); } });
  }, slow);
  await who.page.goto(`${BASE}/campaigns/${cid}/calendars/${calendar}/view`, { waitUntil: 'networkidle' });
  await who.page.bringToFront();
  return who;
}

// Whether this browser can draw the painted (WebGL2) sky. A runner with no GPU
// cannot, and the page then draws the basic sky, which holds still unless a
// blood moon or a change of weather is moving it. That sky cannot struggle,
// because it never runs a moving frame to be timed.
const paintedSky = (page) => page.evaluate(() => !!(window.SkyGL && window.SkyGL.available()));

function state(page) {
  return page.evaluate(() => {
    const chip = document.querySelector('#cal5-skybtn');
    return {
      open: chip && chip.getAttribute('aria-expanded') === 'true',
      still: sessionStorage.getItem('chronicle.calendar.sky.still'),
      folded: localStorage.getItem('chronicle.calendar.sky'),
      said: (document.querySelector('#cal5-live') || {}).textContent || '',
      paints: window.__skyPaints,
    };
  });
}

// Keeps the viewer present (the sky rests when nothing is touched).
async function stay(page, ms) {
  for (let t = 0; t < ms; t += 400) { await page.mouse.move(300 + (t / 40) % 200, 320); await page.waitForTimeout(400); }
}

test('a sky the browser cannot keep up with folds itself away and stays still', async () => {
  const pl = await player(true);
  const { page } = pl;
  if (!(await paintedSky(page))) {
    // No GPU: the basic sky is drawn once and rests; nothing runs slowly enough to be judged.
    await stay(page, 4000);
    const s = await state(page);
    assert.equal(s.open, true, 'the basic sky folded itself with nothing moving');
    assert.equal(s.still, null, 'the basic sky was judged to be struggling: ' + s.still);
    assert.equal(s.folded, null, "the player's own fold choice was changed");
    assert.ok(s.paints >= 1, 'the basic sky was never drawn');
    assert.ok(s.paints <= 8, `the basic sky kept repainting: ${s.paints} paints`);
    pl.assertClean();
    return;
  }
  await page.waitForFunction(() => sessionStorage.getItem('chronicle.calendar.sky.still'), null, { timeout: 20000 });
  // The calendar's announcer clears its line and writes the words a moment later.
  await page.waitForFunction(() => /struggling/.test((document.querySelector('#cal5-live') || {}).textContent || ''), null, { timeout: 5000 }).catch(() => {});
  let s = await state(page);
  assert.equal(s.open, false, 'the sky is still open after struggling');
  assert.match(s.said, /folded away because this browser was struggling/);
  assert.equal(s.folded, null, "the player's own fold choice was changed");

  await page.locator('#cal5-skybtn').click();
  await page.waitForTimeout(1500);
  const opened = await state(page);
  assert.equal(opened.open, true, 'the Sky button did not open the sky again');
  assert.match(opened.said, /held still/);
  await stay(page, 3000);
  s = await state(page);
  // A moving sky paints a dozen times a second; a still one only when the day itself changes.
  assert.ok(s.paints - opened.paints <= 4, `the reopened sky kept moving: ${s.paints - opened.paints} more paints`);
  pl.assertClean();
});

test('a sky the browser keeps up with stays open and moving', async () => {
  const pl = await player(false);
  const { page } = pl;
  await stay(page, 1000);
  const before = await state(page);
  await stay(page, 5000);
  const s = await state(page);
  assert.equal(s.open, true, 'a healthy sky folded itself');
  assert.equal(s.still, null, 'a healthy sky was judged to be struggling: ' + s.still);
  if (!(await paintedSky(page))) {
    // No GPU: the basic sky was drawn and now rests, so it must not be repainting.
    assert.ok(s.paints >= 1, 'the basic sky was never drawn');
    assert.ok(s.paints - before.paints <= 4, `the basic sky kept repainting: ${s.paints - before.paints} paints in 5 s`);
    pl.assertClean();
    return;
  }
  assert.ok(s.paints - before.paints >= 10, `the sky did not move: ${s.paints - before.paints} paints in 5 s`);
  pl.assertClean();
});
