// rulebook_editor_keep_browser.test.mjs — nothing written in the rulebook
// editor is lost without being offered back: a save that would replace
// someone else's newer page asks first, a removed block or line can be put
// back, and own pages and house chapters move without dragging.
//
// Runs the editor in a real Chromium with a small stand-in server. Needs
// playwright-core and a Chromium (see _browser_env.mjs); skips locally, and
// fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (f) => readFileSync(join(root, f), 'utf8');

const text = (title, words) => ({ title, blocks: [{ text: words }] });
const SOURCE = {
  title: 'Rulebook', systemName: 'Draw Steel',
  parts: [
    { title: 'Heroes', chapters: [{ id: 'basics', title: 'Basics', pages: [
      { key: 'p0', rev: 'package', state: 'package', page: text('Rolls', 'Printed words.') },
    ] }] },
    { title: 'House rules', house: true, chapters: [
      { id: 'house_a', title: 'Table A', house: true, pages: [
        { key: 'o1', rev: 'r1', state: 'mine', page: { title: 'First', blocks: [{ text: 'One.' }, { type: 'example', title: 'Ex', steps: ['Step one', 'Step two'] }] } },
        { key: 'o2', rev: 'r2', state: 'mine', page: text('Second', 'Two.') },
      ] },
      { id: 'house_b', title: 'Table B', house: true, pages: [{ key: 'o3', rev: 'r3', state: 'mine', page: text('Third', 'Three.') }] },
    ] },
  ],
};

async function editor(t) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage({ viewport: { width: 1280, height: 900 } });
  p.errors = [];
  p.on('pageerror', (e) => p.errors.push(e.message));
  await p.setContent('<!doctype html><html><body><div id="ed"></div></body></html>');
  await p.evaluate((source) => {
    window.sent = [];
    window.clashWith = null; // the page someone else saved, until it is answered
    window.Chronicle = {
      register: function (name, def) { if (name === 'rulebook-editor') window.def = def; },
      escapeHtml: function (s) {
        return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;').replace(/'/g, '&#39;');
      },
      apiFetch: function (url, opts) {
        var method = (opts && opts.method) || 'GET', body = opts && opts.body;
        var answer = function (status, j) { return Promise.resolve({ ok: status < 400, status: status, json: function () { return Promise.resolve(j); } }); };
        if (method === 'GET') return answer(200, source);
        window.sent.push({ method: method, url: url, body: JSON.parse(JSON.stringify(body)) });
        if (/\/move$/.test(url)) {
          var ids = /pages/.test(url) ? ['o1', 'o2'] : ['house_a', 'house_b'];
          return answer(200, { order: body.by > 0 ? ids.reverse() : ids });
        }
        var c = window.clashWith;
        if (c && body.base_rev !== c.rev) return answer(409, { error: 'edit_conflict', entry: c });
        return answer(200, { entry: { key: url.split('/').pop(), rev: 'saved' + window.sent.length, state: 'edited' } });
      },
    };
  }, SOURCE);
  await p.addScriptTag({ content: read('static/js/notifications.js') });
  await p.addScriptTag({ content: read('static/js/widgets/rulebook_editor.js') });
  await p.evaluate(() => window.def.init(document.getElementById('ed'), { sourceUrl: '/campaigns/c1/systems/ds/book/source' }));
  await p.getByRole('textbox', { name: 'Title' }).waitFor();
  return p;
}
const sent = (p) => p.evaluate(() => window.sent);
const others = (page) => ({ key: 'p0', rev: 'theirs', state: 'edited', page });
const open = (p, name) => p.locator('.rbe-pg', { hasText: name }).click();

test('a page someone else saved first is never replaced without asking', { skip }, async (t) => {
  const p = await editor(t);
  await p.evaluate((c) => { window.clashWith = c; }, others({ title: 'Rolls', director: true, blocks: [{ text: 'Their words.' }] }));
  await p.locator('[data-path="blocks.0.text"]').fill('My words.');
  await p.getByText('Someone else saved this page while you were editing.').waitFor();
  assert.equal((await sent(p))[0].body.base_rev, 'package');

  // Typing on saves nothing until the person has answered.
  await p.locator('[data-path="blocks.0.text"]').fill('My words, and more.');
  await p.waitForTimeout(900);
  assert.equal((await sent(p)).length, 1);
  assert.match(await p.textContent('.rbe-saved'), /Not saved: someone else saved this page first/);

  await p.getByRole('button', { name: 'Keep both (mine on top)' }).click();
  await p.waitForFunction(() => window.sent.length === 2);
  const last = (await sent(p))[1].body;
  assert.equal(last.base_rev, 'theirs');
  assert.deepEqual(last.page.blocks, [{ text: 'My words, and more.' }, { director: true, text: 'Their words.' }],
    'blocks from a page players could not see stay hidden from them');
  assert.equal(last.page.director, true, 'and so does the page they hid');
  await p.waitForFunction(() => /All changes saved/.test(document.querySelector('.rbe-saved').textContent));

  // The next save starts from the answer to the last one.
  await p.evaluate(() => { window.clashWith = null; });
  await p.locator('[data-path="blocks.0.text"]').fill('Again.');
  await p.waitForFunction(() => window.sent.length === 3);
  assert.equal((await sent(p))[2].body.base_rev, 'saved2');
  assert.deepEqual(p.errors, []);
});

test('a block someone else just hid stays hidden when both are kept', { skip }, async (t) => {
  const p = await editor(t);
  await p.evaluate((c) => { window.clashWith = c; }, others({ title: 'Rolls', blocks: [{ director: true, text: 'Printed words.' }] }));
  await p.locator('[data-path="blocks.0.text"]').fill('Printed words!');
  await p.getByText('“Use mine” would show it again').waitFor();
  await p.getByRole('button', { name: 'Keep both (mine on top)' }).click();
  await p.waitForFunction(() => window.sent.length === 2);
  assert.deepEqual((await sent(p))[1].body.page.blocks, [{ director: true, text: 'Printed words!' }, { director: true, text: 'Printed words.' }]);
});

test('a save whose answer was lost is not taken for someone else', { skip }, async (t) => {
  const p = await editor(t);
  await p.evaluate(() => {
    const real = Chronicle.apiFetch;
    Chronicle.apiFetch = (url, opts) => {
      Chronicle.apiFetch = real;
      real(url, opts);
      window.clashWith = { key: 'p0', rev: 'mine1', state: 'edited', page: JSON.parse(JSON.stringify(opts.body.page)) };
      return Promise.reject(new TypeError('Failed to fetch'));
    };
  });
  await p.locator('[data-path="blocks.0.text"]').fill('First go.');
  await p.waitForFunction(() => /Couldn't save/.test(document.querySelector('.rbe-saved').textContent));
  await p.locator('[data-path="blocks.0.text"]').fill('First go, and more.');
  await p.waitForFunction(() => window.sent.length === 3);
  const last = (await sent(p))[2].body;
  assert.equal(last.base_rev, 'mine1');
  assert.deepEqual(last.page.blocks, [{ text: 'First go, and more.' }]);
  await p.waitForFunction(() => /All changes saved/.test(document.querySelector('.rbe-saved').textContent));
  assert.equal(await p.getByText('Someone else saved').count(), 0);
});

test('a clash left behind on another page can be reached from the notice', { skip }, async (t) => {
  const p = await editor(t);
  await p.evaluate((c) => { window.clashWith = c; }, others(text('Rolls', 'Their words.')));
  await p.locator('[data-path="blocks.0.text"]').fill('My words.');
  await open(p, 'Second');
  await p.getByRole('button', { name: 'Open that page' }).click();
  assert.equal(await p.inputValue('[data-path="blocks.0.text"]'), 'My words.');
  await p.getByRole('button', { name: 'Use mine' }).click();
  await p.waitForFunction(() => window.sent.length === 2);
  const last = (await sent(p))[1].body;
  assert.deepEqual([last.base_rev, last.page.blocks], ['theirs', [{ text: 'My words.' }]]);
  assert.deepEqual(p.errors, []);
});

test('a removed block and a removed line can be put back', { skip }, async (t) => {
  const p = await editor(t);
  await open(p, 'First');
  const saved = async (n) => { await p.waitForFunction((k) => window.sent.length === k, n); return (await sent(p))[n - 1].body.page.blocks; };
  await p.getByRole('button', { name: 'Remove item 1' }).click();
  assert.deepEqual((await saved(1))[1].steps, ['Step two']);
  await p.getByRole('button', { name: 'Undo' }).click();
  assert.deepEqual((await saved(2))[1].steps, ['Step one', 'Step two']);

  await p.getByRole('button', { name: 'Remove this block' }).first().click();
  assert.equal((await saved(3)).length, 1);
  // Undone from another page, the block goes back to its own.
  await open(p, 'Second');
  await p.getByRole('button', { name: 'Undo' }).last().click();
  assert.deepEqual((await saved(4))[0], { text: 'One.' });
  assert.match((await sent(p))[3].url, /pages\/o1$/);
  assert.equal(await p.inputValue('[data-path="blocks.0.text"]'), 'Two.');
  assert.deepEqual(p.errors, []);
});

test('own pages and house chapters move up and down', { skip }, async (t) => {
  const p = await editor(t);
  assert.equal(await p.getByRole('button', { name: 'Move down', exact: true }).count(), 1, "only the block's own on a package page");
  await open(p, 'First');
  const page = p.locator('.rbe-banner');
  assert.equal(await page.getByRole('button', { name: 'Move up' }).isDisabled(), true);
  await page.getByRole('button', { name: 'Move down' }).click();
  await p.waitForFunction(() => /Second[\s\S]*First/.test(document.querySelector('.rbe-toc').textContent));
  assert.equal(await page.getByRole('button', { name: 'Move down' }).isDisabled(), true);
  assert.equal(await p.evaluate(() => document.activeElement.textContent), 'Move up', 'focus stays with the pair');
  await p.locator('.rbe-chapter').getByRole('button', { name: 'Move down' }).click();
  await p.waitForFunction(() => /Table B[\s\S]*Table A/.test(document.querySelector('.rbe-toc').textContent));
  assert.deepEqual((await sent(p)).map((r) => r.url.replace(/.*chapters\//, '')), ['house_a/pages/o1/move', 'house_a/move']);
  assert.deepEqual(p.errors, []);
});
