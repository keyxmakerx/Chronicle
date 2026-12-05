// sheet_motion_release_browser.test.mjs — a character sheet removed by a
// boosted navigation lets go of the window. Its resize listener holds the
// sheet and the page around it, so without release() every visit to a sheet
// page stays in memory until the window is next resized.
//
// Runs sheet_motion.js in a real Chromium. Needs playwright-core and a
// Chromium (see _browser_env.mjs); skips locally, and fails under CI, when
// either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');

const SHEET = '<div data-sheet><div data-sheet-folio><div class="paper-stack"><div class="paper">sheet</div></div></div></div>';
const PAGE = `<!doctype html><html><head><script src="/sheet_motion.js"></script></head><body>
<main id="main-content">${SHEET}</main></body></html>`;

test('a sheet that left the page takes its window listener with it', { skip }, async () => {
  const browser = await pw.chromium.launch({ executablePath: chromePath });
  try {
    const page = await browser.newPage();
    await page.route('http://t.test/**', (route) => {
      const p = new URL(route.request().url()).pathname;
      if (p === '/sheet_motion.js') return route.fulfill({ contentType: 'text/javascript', body: readFileSync(join(root, 'static/js/sheet_motion.js')) });
      return route.fulfill({ contentType: 'text/html', body: PAGE });
    });
    const cdp = await page.context().newCDPSession(page);
    const resizeListeners = async () => {
      const { result } = await cdp.send('Runtime.evaluate', { expression: 'window' });
      const { listeners } = await cdp.send('DOMDebugger.getEventListeners', { objectId: result.objectId });
      return listeners.filter((l) => l.type === 'resize').length;
    };
    await page.goto('http://t.test/');
    await page.waitForFunction(() => document.querySelector('[data-sheet]')._sheet);
    const mountedCount = await resizeListeners();
    assert.ok(mountedCount >= 1, 'the mounted sheet listens for resize');

    // A boosted navigation: the sheet is swapped out, the next page settles.
    await page.evaluate(() => {
      document.getElementById('main-content').innerHTML = '<p>next page</p>';
      document.dispatchEvent(new CustomEvent('htmx:afterSettle', { detail: {} }));
    });
    assert.equal(await resizeListeners(), mountedCount - 1, 'the removed sheet still listens for resize');

    // A sheet on the next page mounts as usual.
    await page.evaluate((html) => {
      document.getElementById('main-content').innerHTML = html;
      document.dispatchEvent(new CustomEvent('htmx:afterSettle', { detail: {} }));
    }, SHEET);
    assert.equal(await resizeListeners(), mountedCount, 'the new sheet did not mount');
  } finally { await browser.close(); }
});
