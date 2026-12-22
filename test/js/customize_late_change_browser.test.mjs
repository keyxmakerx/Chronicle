// customize_late_change_browser.test.mjs — a change made in Customize while
// Save is on its way is never lost: made before the draft is stored it is
// published with the rest, made after that it stays as a change waiting.
//
// Runs the real boot.js and customize_shell.js in Chromium against a stand-in
// server (see _browser_env.mjs); skips locally, and fails under CI, when no
// browser is found.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const SHELL = `<div class="czs" data-widget="customize-shell" data-campaign-id="c1" data-csrf="x" data-areas="[]" data-find="[]" data-draft="{}" data-version="0">
  <button data-czs-find></button><div data-czs-savebar hidden><span class="czs-sdot"></span><button data-czs-what></button><button data-czs-undo></button><button data-czs-redo></button>
  <button data-czs-discard></button><button data-czs-save>Save</button></div><div data-czs-toasts></div></div>`;

/** The frame, with `on[step]` awaited before the first PUT or POST answers. */
async function open(t, on) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage();
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, []));
  const server = { draft: {}, version: 0, published: {} };
  await p.route('http://chronicle.test/**', async (r) => {
    const req = r.request();
    const path = new URL(req.url()).pathname;
    if (path.startsWith('/static/')) return r.fulfill({ path: join(root, path) });
    if (path === '/') return r.fulfill({ contentType: 'text/html', body: `<!doctype html><body><main id="main-content">${SHELL}</main>` + ['vendor/htmx.min.js', 'js/boot.js', 'js/widgets/customize_shell.js'].map((f) => `<script src="/static/${f}"></script>`).join('') });
    const json = (body, status = 200) => r.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });
    const edit = on[req.method()];
    delete on[req.method()];
    if (req.method() === 'GET') return json({});
    if (req.postDataJSON().version !== server.version) return json({ message: 'changed elsewhere' }, 409);
    if (req.method() === 'PUT') {
      server.draft = req.postDataJSON().draft;
      server.version += 1;
      const version = server.version;
      if (edit) await edit(p);
      return json({ version });
    }
    const applied = Object.keys(server.draft);
    Object.assign(server.published, server.draft);
    server.draft = {};
    server.version = 0;
    if (edit) await edit(p);
    return json({ applied, failed: [], draft: {}, version: 0 });
  });
  await p.goto('http://chronicle.test/');
  await p.waitForFunction(() => Chronicle.isMounted(document.querySelector('[data-widget]')));
  return { p, server };
}

const save = (p) => p.evaluate(() => { Chronicle.customizeSet('a', { x: 1 }); document.querySelector('[data-czs-save]').click(); });
const lateChange = (p) => p.evaluate(() => Chronicle.customizeSet('b', { y: 2 }));
const saved = (p) => p.locator('[data-czs-toasts]').getByText(/^Saved/).waitFor();

test('a change made while the draft is being stored is published too', { skip }, async (t) => {
  const { p, server } = await open(t, { PUT: lateChange });
  await save(p);
  await saved(p);
  assert.deepEqual(server.published, { a: { x: 1 }, b: { y: 2 } });
});

test('a change made while the publish is on its way stays waiting, and is stored', { skip }, async (t) => {
  const { p, server } = await open(t, { POST: lateChange });
  await save(p);
  await saved(p);
  assert.deepEqual(server.published, { a: { x: 1 } });
  assert.deepEqual(server.draft, { b: { y: 2 } });
  assert.deepEqual(await p.evaluate(() => Chronicle.customizeDraft()), { b: { y: 2 } });
  assert.equal(await p.evaluate(() => Chronicle.isDirty()), false);
});
