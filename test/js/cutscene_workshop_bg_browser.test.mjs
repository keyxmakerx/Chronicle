// cutscene_workshop_bg_browser.test.mjs — the editor's background pickers,
// toggled by the workshop script rather than an inline handler (which a
// strict script policy blocks): only black shows an arrival, only the
// arrival with looks shows its Look picker, and the hidden picker is off so
// a single bg_look posts.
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
const WORKSHOP = readFileSync(join(root, 'internal/plugins/cutscenes/static/js/cutscene_workshop.js'));

const PAGE = `<!doctype html><html><head><meta charset="utf-8"></head><body>
<div class="csw" id="mount"><form>
<select name="bg_kind"><option value="black" selected>Black</option><option value="none">Nothing</option></select>
<div data-csw-bg-in><select name="bg_in"><option value="cut">At once</option><option value="fade">Fades</option><option value="fall-asleep" selected>Falling asleep</option></select></div>
<div data-csw-bg-look="fall-asleep"><select name="bg_look"><option value="ink">Ink</option></select></div>
<div data-csw-bg-look="fade-to-black" hidden><select name="bg_look" disabled><option value="fade">Even</option><option value="burn" selected>Burns away</option></select></div>
<div data-csw-bg-sec><input name="bg_seconds" value="3"></div>
</form></div>
<script>
// Just enough of boot.js: register mounts the one widget on the mount.
window.Chronicle = { register: function (n, w) { w.init(document.getElementById('mount')); } };
</script><script src="/workshop.js"></script></body></html>`;

test('the background pickers follow black and the arrival, posting one look', { skip }, async (t) => {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const pg = await browser.newPage();
  const errors = [];
  pg.on('pageerror', (e) => errors.push(String(e)));
  await pg.route('http://t.test/**', (route) => {
    const p = new URL(route.request().url()).pathname;
    if (p === '/workshop.js') return route.fulfill({ contentType: 'text/javascript', body: WORKSHOP });
    return route.fulfill({ contentType: 'text/html', body: PAGE });
  });
  await pg.goto('http://t.test/');
  const state = () => pg.evaluate(() => ({
    looks: new FormData(document.querySelector('form')).getAll('bg_look'),
    inHidden: document.querySelector('[data-csw-bg-in]').hidden,
    secHidden: document.querySelector('[data-csw-bg-sec]').hidden
  }));
  await pg.selectOption('[name=bg_in]', 'fade');
  assert.deepEqual(await state(), { looks: ['burn'], inHidden: false, secHidden: false });
  await pg.selectOption('[name=bg_in]', 'fall-asleep');
  assert.deepEqual(await state(), { looks: ['ink'], inHidden: false, secHidden: false });
  await pg.selectOption('[name=bg_in]', 'cut');
  assert.deepEqual(await state(), { looks: [], inHidden: false, secHidden: true });
  await pg.selectOption('[name=bg_kind]', 'none');
  assert.deepEqual(await state(), { looks: [], inHidden: true, secHidden: true });
  assert.deepEqual(errors, []);
});
