// editor_hint_browser.test.mjs -- the real editor in a real browser: the
// Hint button of a text its host keeps (data-local), and undo stopping at
// the text as it was opened.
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
const P = (t, extra) => ({ type: 'paragraph', content: [{ type: 'text', text: t, ...extra }] });
const DOC = (...c) => ({ type: 'doc', content: c });

async function mount(t, attrs, doc) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage();
  await p.setContent('<!doctype html><html><body><div id="ed"></div></body></html>');
  await p.evaluate(() => {
    window.said = []; window.sent = []; window.heard = 0;
    document.addEventListener('chronicle:editor-text', () => { window.heard++; });
    window.Chronicle = {
      register(n, w) { this[n] = w; }, drawn() {}, markDirty() {}, markClean() {}, gmTerm: () => 'DM',
      notify: (m) => window.said.push(m), firstPaint: () => window.seed,
      apiFetch: (u, o) => { window.sent.push([u, o]); return Promise.resolve({ ok: true, json: () => Promise.resolve({}) }); },
    };
  });
  for (const f of ['static/vendor/tiptap-bundle.min.js', 'static/js/widgets/editor_secret.js', 'static/js/widgets/editor.js']) {
    await p.addScriptTag({ content: readFileSync(join(root, f), 'utf8') });
  }
  await p.evaluate(({ attrs, doc }) => {
    window.seed = { entry: JSON.stringify(doc) };
    window.el = document.getElementById('ed');
    Chronicle.editor.init(el, attrs);
  }, { attrs, doc });
  return p;
}
const lines = (p) => p.evaluate(() => JSON.parse(Chronicle.EditorText.get(el).json).content.map((n) => [n.type, (n.attrs && n.attrs.prompt) || '', (n.content || []).map((c) => c.text).join('')]));
const hint = (p) => p.click('[data-cmd="hint"]');

test('Hint turns a line into a hint and back', { skip }, async (t) => {
  const p = await mount(t, { local: true }, DOC({ type: 'heading', attrs: { level: 2 }, content: [{ type: 'text', text: 'First look' }] }, P('What do they smell?')));
  await p.click('.ProseMirror p');
  await hint(p);
  assert.deepEqual(await lines(p), [['heading', '', 'First look'], ['paragraph', 'What do they smell?', '']]);
  await hint(p);
  assert.deepEqual((await lines(p))[1], ['paragraph', '', 'What do they smell?']);
  assert.ok(await p.evaluate(() => window.heard) >= 2, 'the host hears each change');
  assert.equal(await p.evaluate(() => window.sent.length), 0, 'a text its host keeps is never sent by the editor');
  assert.equal(await p.locator('[data-cmd="save"], .chronicle-editor__edit-btn').count(), 0);
});

test('several lines turn into hints together; a line with a secret or a link stays', { skip }, async (t) => {
  const p = await mount(t, { local: true }, DOC(P('One'), P('The cook is a spy', { marks: [{ type: 'secret' }] }), P('Ask Vael', { marks: [{ type: 'link', attrs: { href: '/x' } }] }), P('Two')));
  await p.click('.ProseMirror p');
  await p.keyboard.press('Control+a');
  await hint(p);
  assert.deepEqual(await lines(p), [['paragraph', 'One', ''], ['paragraph', '', 'The cook is a spy'], ['paragraph', '', 'Ask Vael'], ['paragraph', 'Two', '']]);
  assert.match((await p.evaluate(() => window.said)).join(), /secret/);
});

test('one undo after writing over a hint brings the hint back', { skip }, async (t) => {
  const p = await mount(t, { local: true }, DOC({ type: 'paragraph', attrs: { prompt: 'Who lives here?' } }));
  await p.click('.ProseMirror p');
  await p.keyboard.type('Nobody');
  assert.deepEqual(await lines(p), [['paragraph', '', 'Nobody']]);
  await p.keyboard.press('Control+z');
  assert.deepEqual(await lines(p), [['paragraph', 'Who lives here?', '']]);
  await p.keyboard.press('Control+Shift+z');
  assert.deepEqual(await lines(p), [['paragraph', '', 'Nobody']]);
});

test('undo on a page just opened leaves its text, and the page editor has no Hint button', { skip }, async (t) => {
  const p = await mount(t, { endpoint: '/entry', editable: true, startEditing: true }, DOC(P('Wind and old stones.')));
  await p.click('.ProseMirror p');
  await p.keyboard.press('Control+z');
  assert.match(await p.innerText('.ProseMirror'), /Wind and old stones/);
  assert.equal(await p.locator('[data-cmd="hint"]').count(), 0);
});

// A phone keyboard composes a word on the line: redrawing the line under it
// would double its letters.
test('a word composed on a hint stays whole, and one undo brings the hint back', { skip }, async (t) => {
  const p = await mount(t, { local: true }, DOC({ type: 'paragraph', attrs: { prompt: 'Plot hooks.' } }));
  await p.click('.ProseMirror p');
  const cdp = await p.context().newCDPSession(p);
  for (const w of ['s', 'sp', 'spy']) await cdp.send('Input.imeSetComposition', { text: w, selectionStart: w.length, selectionEnd: w.length });
  await cdp.send('Input.insertText', { text: 'spy' });
  await p.waitForFunction(() => !document.querySelector('.ProseMirror [data-prompt]'));
  assert.deepEqual(await lines(p), [['paragraph', '', 'spy']]);
  await p.keyboard.press('Control+z');
  assert.deepEqual(await lines(p), [['paragraph', 'Plot hooks.', '']]);
});
