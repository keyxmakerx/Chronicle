// kept_words_browser.test.mjs — words typed while a save is on its way are
// saved too, whether the writer presses Done or leaves the page; the find
// bar can't change text that no longer saves; and a post's editor opens as
// soon as the post is made, and keeps what is typed when the post is folded.
//
// Runs the real boot.js, TipTap bundle, editor.js and entity_posts.js in
// Chromium against a stand-in server (see _browser_env.mjs); skips locally,
// and fails under CI, when no browser is found.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const doc = (words) => JSON.stringify({ type: 'doc', content: [{ type: 'paragraph', content: words ? [{ type: 'text', text: words }] : [] }] });

/** A page holding `body`. store.saved lists each body PUT; store.hold, when
 *  set, is awaited before a save is answered. */
async function open(t, body) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage();
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, []));
  const store = { saved: [], hold: null, posts: [] };
  await p.route('http://chronicle.test/**', async (r) => {
    const req = r.request();
    const path = new URL(req.url()).pathname;
    if (path.startsWith('/static/')) return r.fulfill({ path: join(root, path) });
    if (path === '/') {
      const s = (f) => `<script src="/static/${f}"></script>`;
      return r.fulfill({ contentType: 'text/html', body: `<!doctype html><html><body><main id="main-content">${body}</main>` +
        s('vendor/htmx.min.js') + s('js/boot.js') + s('vendor/tiptap-bundle.min.js') + s('js/widgets/editor.js') + s('js/widgets/entity_posts.js') + '</body></html>' });
    }
    const answer = (v) => r.fulfill({ contentType: 'application/json', body: JSON.stringify(v) });
    if (req.method() === 'PUT') {
      store.saved.push(req.postDataJSON());
      if (store.hold) await store.hold;
      return answer({ status: 'ok' });
    }
    if (path === '/posts' && req.method() === 'POST') {
      store.posts.push({ id: 'p' + (store.posts.length + 1), name: req.postDataJSON().name, isPrivate: false });
      return answer(store.posts.at(-1));
    }
    if (path === '/posts') return answer(store.posts);
    return answer({ entry: doc(path === '/entry' ? 'aaaa' : ''), entry_html: '' });
  });
  await p.goto('http://chronicle.test/');
  return { p, store };
}

const ENTRY = '<div id="ed" data-widget="editor" data-endpoint="/entry" data-editable="true"></div>';
const button = (p, name) => p.getByRole('button', { name, exact: true });
const until = async (check, what) => {
  for (let i = 0; i < 100; i++) { if (check()) return; await new Promise((r) => setTimeout(r, 30)); }
  assert.fail(what);
};

/** Opens the entry, types, and types more while the first save is held. */
async function typeDuringSave(t) {
  const { p, store } = await open(t, ENTRY);
  let release;
  store.hold = new Promise((r) => { release = r; });
  await button(p, 'Edit').click();
  await p.locator('.ProseMirror').click();
  await p.keyboard.type(' first');
  await p.keyboard.press('Control+s');
  await until(() => store.saved.length === 1, 'the first save was not sent');
  await p.keyboard.type(' second');
  return { p, store, release: () => { store.hold = null; release(); } };
}

test('Done pressed while a save is on its way still saves the last words', { skip }, async (t) => {
  const { p, store, release } = await typeDuringSave(t);
  await button(p, 'Done').click();
  release();
  await until(() => store.saved.length === 2, 'the words typed during the save were never sent');
  assert.match(store.saved[1].entry_html, /first second/);
  await p.waitForFunction(() => !Chronicle.isDirty());
});

test('an editor closed while a save is on its way still saves the last words', { skip }, async (t) => {
  const { p, store, release } = await typeDuringSave(t);
  await p.evaluate(() => Chronicle.destroyWidget(document.getElementById('ed')));
  release();
  await until(() => store.saved.length === 2, 'the words typed during the save were never sent');
  assert.match(store.saved[1].entry_html, /first second/);
});

test('replace all takes the box as plain words, once per match, and goes away with Done', { skip }, async (t) => {
  const { p } = await open(t, ENTRY);
  await button(p, 'Edit').click();
  await p.locator('.ProseMirror').click();
  await p.keyboard.press('Control+h');
  await p.locator('#ed input').nth(0).fill('aa');
  await p.locator('#ed input').nth(1).fill('<b>Q</b>');
  await button(p, 'All').click();
  assert.equal(await p.locator('.ProseMirror').innerText(), '<b>Q</b><b>Q</b>');
  await button(p, 'Done').click();
  assert.equal(await p.locator('#ed input').count(), 0, 'the find bar stayed over text that no longer saves');
});

test('a new post opens ready to write, and folding it keeps the words', { skip }, async (t) => {
  const { p, store } = await open(t, '<div data-widget="entity-posts" data-endpoint="/posts" data-campaign-id="c1" data-editable="true"></div>');
  await p.evaluate(() => { Chronicle.askName = (el, o) => o.onSave('Rumours'); });
  await p.getByRole('button', { name: 'Add post' }).click();
  await button(p, 'Edit').click();
  await p.locator('.ProseMirror').click();
  await p.keyboard.type('The well is dry');
  await p.getByText('Rumours').click();
  await p.locator('.ProseMirror').waitFor({ state: 'detached' });
  await p.getByText('Rumours').click();
  assert.equal(await p.locator('.ProseMirror').innerText(), 'The well is dry');
  await button(p, 'Done').click();
  await until(() => store.saved.length > 0, 'the post was not saved');
  assert.match(store.saved.at(-1).entry_html, /The well is dry/);
});

test('posts move from their menu, where a drag can\'t reach', { skip }, async (t) => {
  const { p, store } = await open(t, '<style>.hidden{display:none}</style>');
  store.posts.push(...['One', 'Two', 'Three'].map((name, i) => ({ id: 'p' + (i + 1), name, isPrivate: false })));
  await p.evaluate(() => {
    const el = document.createElement('div');
    el.innerHTML = '<div data-widget="entity-posts" data-endpoint="/posts" data-campaign-id="c1" data-editable="true"></div>';
    document.getElementById('main-content').appendChild(el);
    Chronicle.mountWidgets(el);
  });
  const menu = (id) => p.locator(`[data-action="post-menu"][data-post-id="${id}"]`);
  await menu('p1').click();
  assert.equal(await p.locator('[data-menu="p1"] [data-by="-1"]').isDisabled(), true, 'the first post has nowhere up to go');
  await p.locator('[data-menu="p1"] [data-by="1"]').click();
  await until(() => store.saved.length > 0, 'the order was not saved');
  assert.deepEqual(store.saved[0], { postIds: ['p2', 'p1', 'p3'] });
  assert.equal(await p.evaluate(() => document.activeElement.getAttribute('data-post-id')), 'p1', 'focus stays on the moved post');
});
