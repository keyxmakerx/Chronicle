// sheet_motion_click_off_browser.test.mjs — a paper beside the sheet goes
// away on a click off it, and stays when someone is working in it.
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

const PAGE = `<!doctype html><html><head><script src="/sheet_motion.js"></script>
<style>body{margin:0;padding:40px} .paper{width:500px;padding:20px} .paper-well{position:absolute} #bare{height:200px}</style></head><body>
<main id="around"><div data-sheet><div data-sheet-folio><div class="paper-stack"><div class="paper">
<section data-sheet-section="skills" class="paper-pull"><button type="button" data-sheet-open="skills">Skills</button></section>
<p id="bare">Words on the sheet that open nothing.</p>
<button type="button" id="other">Another control</button>
<template data-sheet-panel="skills" data-title="Skills"><p id="inside">What each one covers</p><input id="field" hidden></template>
</div></div></div></div></main><div id="float">A menu on the body</div></body></html>`;

test('a click off the open paper puts it away', { skip }, async () => {
  const browser = await pw.chromium.launch({ executablePath: chromePath });
  try {
    const page = await browser.newPage({ viewport: { width: 1400, height: 800 } });
    await page.route('http://t.test/**', (route) => {
      const p = new URL(route.request().url()).pathname;
      if (p === '/sheet_motion.js') return route.fulfill({ contentType: 'text/javascript', body: readFileSync(join(root, 'static/js/sheet_motion.js')) });
      return route.fulfill({ contentType: 'text/html', body: PAGE });
    });
    await page.goto('http://t.test/');
    await page.waitForFunction(() => document.querySelector('[data-sheet]')._sheet);
    const isOpen = () => page.evaluate(() => !!document.querySelector('[data-sheet]')._sheet.state.panel);
    const open = async () => {
      if (!(await isOpen())) await page.evaluate(() => document.querySelector('[data-sheet]')._sheet.open('skills'));
      assert.equal(await isOpen(), true, 'the paper did not open');
    };
    const click = (sel) => page.evaluate((s) => document.querySelector(s).click(), sel);

    await open();
    await click('#inside');
    assert.equal(await isOpen(), true, 'a click inside the paper closed it');
    await click('#float');
    assert.equal(await isOpen(), true, 'a click on a floating menu closed the paper');

    await click('#bare');
    assert.equal(await isOpen(), false, 'a click on a bare part of the sheet left the paper open');

    await open();
    await click('#around');
    assert.equal(await isOpen(), false, 'a click on the page around the sheet left the paper open');

    await open();
    await page.evaluate(() => document.querySelector('[data-sheet]')._sheet.setDirty(true));
    await click('#bare');
    assert.equal(await isOpen(), true, 'a click off closed a paper holding an unsaved choice');
    await page.evaluate(() => document.querySelector('[data-sheet]')._sheet.setDirty(false));

    // A field to fill makes it a paper someone is working in.
    // A paper put away earlier may still be sliding back, so the open one is asked for.
    await page.evaluate(() => { document.querySelector('[data-sheet]')._sheet.state.panel.card.querySelector('#field').hidden = false; });
    await click('#bare');
    assert.equal(await isOpen(), true, 'a click off closed a paper with a field to fill');
    await click('#around');
    assert.equal(await isOpen(), true, 'a click on the page around closed a paper with a field to fill');
  } finally { await browser.close(); }
});
