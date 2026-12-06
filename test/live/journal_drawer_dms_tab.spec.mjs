// journal_drawer_dms_tab.spec.mjs — the note details drawer and the tucked
// DM Screen tab.
//
// Both sit at the window's right edge under the top bar. While the drawer is
// open the tab hangs below the drawer's header, so the drawer's close button
// is never under it; once the drawer closes the tab goes back up.
//
// RUN: tools/live-checks.sh test/live/journal_drawer_dms_tab.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { join } from 'node:path';
import { person, newCampaign, enableAddons, api, go, done, OUT } from './_live.mjs';

after(done);

const overlaps = (a, b) => a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top;

function boxes(page) {
  return page.evaluate(() => {
    const r = (s) => { const e = document.querySelector(s); if (!e) return null; const b = e.getBoundingClientRect(); return { top: b.top, bottom: b.bottom, left: b.left, right: b.right }; };
    const x = document.querySelector('[data-act="drawer-close"]').getBoundingClientRect();
    const hit = document.elementFromPoint(x.left + x.width / 2, x.top + x.height / 2);
    return { tab: r('.dms-tab'), close: r('[data-act="drawer-close"]'), bar: r('#app-topbar'), closeOnTop: !!(hit && hit.closest('[data-act="drawer-close"]')) };
  });
}

for (const width of [1280, 900]) {
  test(`at ${width}px the drawer's close button stays clear of the tab`, async () => {
    const who = await person({ tag: 'jnltab' + width, context: { viewport: { width, height: 800 } } });
    const { page } = who;
    const cid = await newCampaign(who, 'Drawer and tab');
    await enableAddons(who, cid, ['notes']);
    await go(page, `/campaigns/${cid}`);
    const made = await api(page, `/campaigns/${cid}/notes`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ title: 'Harbour watch', content: [] }),
    });
    assert.ok(made.ok, 'note made: ' + JSON.stringify(made.body).slice(0, 200));
    await go(page, `/campaigns/${cid}/journal/${made.body.id}`);
    await page.waitForSelector('.dms-tab:not([hidden])');
    const tabTop = (await boxes(page)).tab.top;

    await page.click('[data-act="drawer"]');
    await page.waitForSelector('.jnl-drawer.open');
    await page.waitForTimeout(500);
    const open = await boxes(page);
    await page.screenshot({ path: join(OUT, `journal-drawer-${width}.png`) });
    assert.ok(!overlaps(open.tab, open.close), `tab ${JSON.stringify(open.tab)} covers close ${JSON.stringify(open.close)}`);
    assert.ok(open.closeOnTop, 'something sits over the close button');

    await page.click('[data-act="drawer-close"]');
    await page.waitForFunction(() => !document.querySelector('.jnl-drawer.open'));
    await page.waitForFunction((t) => Math.abs(document.querySelector('.dms-tab').getBoundingClientRect().top - t) <= 1, tabTop);
    who.assertClean();
  });
}
