// editor_phone_browser.test.mjs: the writing row on a phone
// (static/js/widgets/editor_phone.js) in a real browser, over a stand-in for
// the editor. It pins: the row shows only while someone writes on a phone, and
// never on a computer however narrow; it stands on the bottom of what the
// keyboard leaves; pressing a tool keeps the text focused; a reader who may not
// hide words gets no Hide; the rest open from the dots; a list opened at the
// caret stands on the row, clear of the line being written.

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (p) => readFileSync(join(root, p), 'utf8');
const input = read('static/css/input.css');
const css = input.slice(input.indexOf('  /* The writing row on a phone'), input.indexOf('  .chronicle-editor__btn {\n'));
let browser;
after(async () => { if (browser) await browser.close(); });

const PAGE = `<!doctype html><html><head><meta name="viewport" content="width=device-width"><style>:root{--z-popup:50}body{margin:0;font:16px/24px sans-serif}button{border:0;padding:0;background:none}${css}</style></head><body>
<main id="main-content" style="height:100vh;overflow-y:auto"><div id="ed"><div class="chronicle-editor__toolbar chronicle-editor__toolbar--desk">The toolbar</div><div class="ProseMirror" contenteditable="true">${'<p>A line.</p>'.repeat(30)}</div></div></main>
<div id="menu" style="position:fixed;overflow:auto;max-height:300px">${'<div>Captain</div>'.repeat(4)}</div>
<script>window.Chronicle = { gmTerm: function () { return 'GM'; } }; window.ran = [];</script>
<script>${read('static/js/widgets/editor_phone.js')}</script>
<script>
window.attach = function (secrets) {
  var el = document.getElementById('ed');
  window.row = Chronicle.phoneRow.attach({ el: el, secrets: secrets,
    editor: { isEditable: true, state: { selection: { head: 0 } }, view: { coordsAtPos: function () { var r = el.querySelectorAll('p')[window.line || 0].getBoundingClientRect(); return { top: r.top, bottom: r.bottom, left: r.left }; } } },
    run: function (c) { ran.push(c); }, insert: function (a) { ran.push('+' + a); }, paint: function () {} });
};
</script></body></html>`;

async function open({ phone = true, secrets = true } = {}) {
  browser = browser || await pw.chromium.launch({ executablePath: chromePath });
  const ctx = await browser.newContext(phone ? { viewport: { width: 390, height: 500 }, isMobile: true, hasTouch: true } : { viewport: { width: 390, height: 500 } });
  const p = await ctx.newPage();
  p.setDefaultTimeout(4000);
  await p.route('http://t.test/', (r) => r.fulfill({ contentType: 'text/html', body: PAGE }));
  await p.goto('http://t.test/');
  await p.evaluate((s) => window.attach(s), secrets);
  return { p, close: () => ctx.close() };
}
const focused = (p) => p.evaluate(() => document.activeElement.className);

test('the row stands on the keyboard while someone writes, in place of the toolbar', { skip }, async () => {
  const { p, close } = await open();
  assert.equal(await p.isVisible('.chronicle-editor__toolbar'), false);
  assert.equal(await p.locator('.wrow-row').count(), 0, 'nothing until the text has focus');
  await p.focus('.ProseMirror');
  const r = await p.locator('.wrow-row').boundingBox();
  assert.equal(Math.round(r.y + r.height), 500);
  assert.ok(await p.evaluate(() => { const l = document.querySelector('.wrow-line'); return l.scrollWidth <= l.clientWidth; }), 'one row, nothing past its end');
  await p.setViewportSize({ width: 390, height: 360 });
  await p.waitForFunction(() => Math.round(document.querySelector('.wrow-row').getBoundingClientRect().bottom) === 360);
  await p.evaluate(() => document.activeElement.blur());
  assert.equal(await p.isVisible('.wrow-row'), false);
  await close();
});

test('a tool runs without taking the text’s focus, and the rest open from the dots', { skip }, async () => {
  const { p, close } = await open();
  await p.focus('.ProseMirror');
  await p.tap('.wrow-line [data-cmd="secret"]');
  await p.tap('[aria-label="More tools"]');
  await p.tap('.wrow-more [data-cmd="italic"]');
  await p.tap('.wrow-line [data-insert="mention"]');
  assert.deepEqual(await p.evaluate(() => window.ran), ['secret', 'italic', '+mention']);
  assert.equal(await p.isVisible('.wrow-more'), false);
  assert.equal(await focused(p), 'ProseMirror');
  await close();
});

test('someone who may not hide words is not offered it', { skip }, async () => {
  const { p, close } = await open({ secrets: false });
  await p.focus('.ProseMirror');
  assert.equal(await p.locator('[data-cmd="secret"]').count(), 0);
  await close();
});

test('a computer keeps its toolbar, however narrow the window', { skip }, async () => {
  const { p, close } = await open({ phone: false });
  await p.focus('.ProseMirror');
  assert.equal(await p.isVisible('.chronicle-editor__toolbar'), true);
  assert.equal(await p.locator('.wrow-row').count(), 0);
  assert.equal(await p.evaluate(() => Chronicle.phoneRow.dock(document.getElementById('menu'))), false);
  await close();
});

test('a list at the caret stands on the row and leaves the line in view', { skip }, async () => {
  const { p, close } = await open();
  await p.evaluate(() => { window.line = 12; });
  await p.focus('.ProseMirror');
  assert.equal(await p.evaluate(() => Chronicle.phoneRow.dock(document.getElementById('menu'))), true);
  const [line, menu, row] = await p.evaluate(() => [document.querySelectorAll('p')[12], document.getElementById('menu'), document.querySelector('.wrow-row')].map((e) => { const r = e.getBoundingClientRect(); return { top: r.top, bottom: r.bottom }; }));
  assert.ok(line.top >= 0 && line.bottom <= menu.top, `line ${line.bottom}, list ${menu.top}`);
  assert.ok(menu.bottom <= row.top);
  await p.evaluate(() => { document.getElementById('menu').insertAdjacentHTML('beforeend', '<div>Captain</div>'.repeat(3)); });
  assert.ok(await p.evaluate(() => document.getElementById('menu').getBoundingClientRect().bottom <= document.querySelector('.wrow-row').getBoundingClientRect().top), 'more results grow it upward');
  await close();
});
