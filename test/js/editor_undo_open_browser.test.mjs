// editor_undo_open_browser.test.mjs -- undo on a page just opened, in the
// real editor and a real browser: the text stays, and nothing is saved.
//
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');

async function openPage(t, data) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage();
  await p.setContent('<!doctype html><html><body><div id="ed"></div></body></html>');
  await p.evaluate(() => {
    window.sent = [];
    window.Chronicle = {
      register(n, w) { this[n] = w; }, drawn() {}, markDirty() {}, markClean() {}, gmTerm: () => 'DM',
      notify() {}, firstPaint: () => window.seed,
      apiFetch: (u, o) => { window.sent.push(o.body); return Promise.resolve({ ok: true, json: () => Promise.resolve({}) }); },
    };
  });
  for (const f of ['static/vendor/tiptap-bundle.min.js', 'static/js/widgets/editor.js']) {
    await p.addScriptTag({ content: readFileSync(join(root, f), 'utf8') });
  }
  await p.evaluate((data) => {
    window.seed = data;
    Chronicle.editor.init(document.getElementById('ed'), { endpoint: '/entry', editable: true });
  }, data);
  await p.click('.chronicle-editor__edit-btn');
  await p.click('.ProseMirror p');
  return p;
}

const TEXT = 'Wind and old stones.';
const bodies = {
  'saved by the editor': { entry: JSON.stringify({ type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text: TEXT }] }] }) },
  'that came as HTML': { entry_html: `<p>${TEXT}</p>` },
};
for (const [name, data] of Object.entries(bodies)) {
  test(`undo right after opening a text ${name} keeps it and saves nothing`, { skip }, async (t) => {
    const p = await openPage(t, data);
    await p.keyboard.press('Control+z');
    await p.waitForTimeout(2600); // the save that follows a pause in typing
    assert.match(await p.innerText('.ProseMirror'), /Wind and old stones/);
    assert.deepEqual(await p.evaluate(() => window.sent), []);
  });
}

test('undo still takes back what was typed, and stops at the text as opened', { skip }, async (t) => {
  const p = await openPage(t, bodies['saved by the editor']);
  await p.keyboard.press('Control+End');
  await p.keyboard.type(' Rain.');
  for (let i = 0; i < 4; i++) await p.keyboard.press('Control+z');
  assert.equal((await p.innerText('.ProseMirror')).trim(), TEXT);
});
