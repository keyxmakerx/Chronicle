// The line at a page's end that names its empty parts, against a real page.
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { pw, chromePath, skip } from './_browser_env.mjs';

const SRC = readFileSync(new URL('../../static/js/widgets/empty_parts.js', import.meta.url), 'utf8');


const PAGE = `<style>[data-quiet-parts]:not([data-editing]) [data-part-empty]:not([data-part-open]){display:none}</style>
<div data-quiet-parts>
  <section id="attrs" data-part-empty="attributes"><button data-part-start="press">Edit</button></section>
  <section id="drops" data-part-empty="drops"><button data-part-start="focus">Add a drop</button></section>
  <section id="full"><button>Something is here</button></section>
  <div id="line" hidden><span data-parts-names></span></div>
</div>`;

test('empty parts wait in one line and open from it', { skip }, async (t) => {
  const browser = await pw.chromium.launch({ executablePath: chromePath });
  t.after(() => browser.close());
  const page = await browser.newPage();
  await page.setContent(PAGE);
  await page.evaluate(() => {
    window.pressed = [];
    document.querySelectorAll('section button').forEach((b) => b.addEventListener('click', () => window.pressed.push(b.textContent)));
    window.Chronicle = { register: (n, w) => { window.widget = w; } };
  });
  await page.addScriptTag({ content: SRC });
  await page.evaluate(() => window.widget.init(document.getElementById('line')));
  const names = () => page.locator('[data-part-name]').allTextContents();

  assert.deepEqual(await names(), ['attributes', 'drops']);
  assert.equal(await page.locator('#attrs').isVisible(), false);

  await page.click('[data-part-name="attributes"]');
  assert.equal(await page.locator('#attrs').isVisible(), true);
  assert.deepEqual(await page.evaluate(() => window.pressed), ['Edit'], 'its first control is pressed');

  // A control that would save at once only takes the focus.
  await page.click('[data-part-name="drops"]');
  assert.deepEqual(await page.evaluate(() => window.pressed), ['Edit']);
  assert.equal(await page.evaluate(() => document.activeElement.textContent), 'Add a drop');
  assert.equal(await page.locator('#line').isVisible(), false, 'nothing left to name');

  // An opened part that redraws itself still empty stays open, and one that
  // arrives late joins the line.
  await page.evaluate(() => {
    document.getElementById('drops').outerHTML = '<section id="drops" data-part-empty="drops">again</section>';
    document.getElementById('full').insertAdjacentHTML('afterend', '<section id="file" data-part-empty="a file">files</section>');
  });
  await page.waitForSelector('[data-part-name="a file"]');
  assert.equal(await page.locator('#drops').isVisible(), true);
  assert.deepEqual(await names(), ['a file']);

  // A part something was put in leaves the line by itself.
  await page.evaluate(() => document.getElementById('file').removeAttribute('data-part-empty'));
  await page.waitForFunction(() => !document.querySelector('[data-part-name]'));
  assert.equal(await page.locator('#file').isVisible(), true);
});
