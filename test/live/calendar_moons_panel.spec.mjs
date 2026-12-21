// calendar_moons_panel.spec.mjs — the Moons panel lines up. Its left column
// hangs from one left edge (the moon's name, the picker, the lore link), every
// moon's name in the picker is shown whole, the chosen moon is marked once,
// the month's strip shows every day without a sideways scroll, and a hand-set
// moon with no phase yet says so quietly. Pictured in light, dark and on a
// phone.
//
// RUN: tools/live-checks.sh test/live/calendar_moons_panel.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { person, newCampaign, enableAddons, done, picture, repoRoot } from './_live.mjs';

after(done);

const PHONE = { width: 390, height: 844 };
const DESKTOP = { width: 1280, height: 800 };

const MOONS = [
  { name: 'Lacrimosa', cycle_days: 24, phase_offset: 0, color: '#e5e7eb' },
  { name: 'Sanguin’mor', cycle_days: 24, phase_offset: 12, color: '#b91c1c' },
  { name: 'Umbra', cycle_days: 30, phase_offset: 0, color: '#6b7280', hidden_from_players: true },
];

// What the panel draws, measured: left edges in the left column, cut names,
// rings and boxes on the chosen moon, and the strip's sideways overflow.
const readPanel = (page) => page.evaluate(() => {
  const mv = document.querySelector('#cal5-mv');
  const left = (s) => { const el = mv.querySelector(s); return el ? Math.round(el.getBoundingClientRect().left) : null; };
  const names = [...mv.querySelectorAll('.msi .mst b')];
  const on = mv.querySelector('.msi[aria-pressed="true"]');
  const frame = mv.querySelector('.gframe');
  return {
    nameLeft: left('.mvname'), litLeft: left('.mvlit'), loreLeft: left('.mv-lore'), stripLeft: left('.msi'),
    // A name is cut if it is clipped, or broken over a second line.
    cut: names.filter((b) => b.scrollWidth > b.clientWidth + 1 || b.offsetHeight > 1.5 * parseFloat(getComputedStyle(b).lineHeight)).map((b) => b.textContent),
    names: names.map((b) => b.textContent),
    onBox: on ? getComputedStyle(on).boxShadow : '',
    stripScrolls: frame ? frame.scrollWidth > frame.clientWidth + 1 : null,
    ticks: frame ? frame.querySelectorAll('.gtick').length : 0,
    lit: (mv.querySelector('.mvlit') || {}).textContent || '',
    quiet: !!mv.querySelector('.mvlit .mvnone'),
  };
});

test('the Moons panel lines up, shows every name and the whole month, light, dark and phone', async () => {
  const owner = await person({ tag: 'mvp', name: 'Mara Vell' });
  const cid = await newCampaign(owner, 'Moons Panel');
  await enableAddons(owner, cid, '*');
  const file = JSON.parse(readFileSync(join(repoRoot, 'internal/plugins/calendar/presets/imperial.json'), 'utf8'));
  file.calendar.moons = MOONS;
  const made = await owner.page.evaluate(async ({ cid, text }) => {
    const form = new FormData();
    form.append('file', new File([text], 'calendar.json', { type: 'application/json' }));
    const res = await Chronicle.apiFetch(`/campaigns/${cid}/calendars/import`, { method: 'POST', body: form });
    return { status: res.status, body: await res.json().catch(() => ({})) };
  }, { cid, text: JSON.stringify(file) });
  assert.equal(made.status, 201, `making the calendar answered ${made.status}`);
  const base = `/campaigns/${cid}/calendars/${made.body.calendar.id}`;
  const cal = await owner.api(base);
  const umbra = cal.body.moons.find((m) => m.name === 'Umbra');
  const mode = await owner.api(`${base}/moons/${umbra.id}/mode`, { method: 'PUT', body: { mode: 'manual' } });
  assert.ok(mode.ok, `making Umbra hand-set answered ${mode.status}`);

  const { page } = owner;
  const open = async (moon) => {
    await owner.go(`${base}/view`);
    const utc = page.getByRole('button', { name: 'Use UTC time' });
    if (await utc.count()) { await utc.first().click(); await owner.go(`${base}/view`); }
    await page.locator('.cal-v5 .day.today .msil').first().click();
    await page.locator('#cal5-mv.open .msi').first().waitFor();
    if (moon) await page.locator('#cal5-mv .msi', { hasText: moon }).click();
    await page.mouse.move(2, 2);
    await page.waitForTimeout(400);
  };

  await page.setViewportSize(DESKTOP);
  await open('Sanguin’mor');
  let p = await readPanel(page);
  assert.deepEqual(p.names, ['Lacrimosa', 'Sanguin’mor', 'Umbra']);
  assert.deepEqual(p.cut, [], `names cut short: ${p.cut.join(', ')}`);
  assert.equal(p.nameLeft, p.litLeft, 'the line under the name does not start where the name does');
  // The picker's first plate hangs out by its own 6px of padding, so its label sits under the name. The disc is
  // centred over its label, so measuring the disc would track the label's text width and the font, not the layout.
  const hang = p.nameLeft - p.stripLeft;
  assert.ok(hang >= 0 && hang <= 8, `the picker's first moon starts ${p.stripLeft - p.nameLeft}px from the name's edge, not the 6px overhang its padding gives`);
  assert.equal(p.onBox, 'none', 'the chosen moon wears a box as well as its ring');
  assert.equal(p.stripScrolls, false, 'the month strip scrolls sideways');
  assert.ok(p.ticks >= 28, `the strip shows ${p.ticks} days`);
  await picture(page, 'calendar-moons-panel-desktop-light', { about: 'Moons panel, a cycling moon chosen', locator: page.locator('#cal5-mv') });
  await page.emulateMedia({ colorScheme: 'dark' });
  await picture(page, 'calendar-moons-panel-desktop-dark', { about: 'The same panel in dark', locator: page.locator('#cal5-mv') });

  await page.locator('#cal5-mv .msi', { hasText: 'Umbra' }).click();
  await page.mouse.move(2, 2);
  await page.waitForTimeout(300);
  p = await readPanel(page);
  assert.equal(p.lit.trim(), 'No phase set yet');
  assert.ok(p.quiet, 'a hand-set moon with no phase is not written quietly');
  await picture(page, 'calendar-moons-panel-unset-dark', { about: 'A hand-set moon with no phase yet, dark', locator: page.locator('#cal5-mv') });
  await page.emulateMedia({ colorScheme: 'light' });
  await picture(page, 'calendar-moons-panel-unset-light', { about: 'A hand-set moon with no phase yet, light', locator: page.locator('#cal5-mv') });

  await page.setViewportSize(PHONE);
  await open('Lacrimosa');
  p = await readPanel(page);
  assert.deepEqual(p.cut, [], `names cut short on a phone: ${p.cut.join(', ')}`);
  assert.equal(p.stripScrolls, false, 'the month strip scrolls sideways on a phone');
  const close = await page.locator('#cal5-mv [data-close]').boundingBox();
  const covered = await page.evaluate(({ x, y }) => !document.elementFromPoint(x, y).closest('#cal5-mv'), { x: close.x + close.width / 2, y: close.y + close.height / 2 });
  assert.ok(!covered, 'something covers the panel\'s close on a phone');
  await picture(page, 'calendar-moons-panel-phone-light', { about: 'Moons panel on a phone', locator: page.locator('#cal5-mv') });
  await page.emulateMedia({ colorScheme: 'dark' });
  await picture(page, 'calendar-moons-panel-phone-dark', { about: 'Moons panel on a phone, dark', locator: page.locator('#cal5-mv') });
  await page.emulateMedia({ colorScheme: 'light' });
});
