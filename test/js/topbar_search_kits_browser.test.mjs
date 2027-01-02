// topbar_search_kits_browser.test.mjs — quick search's words can be read in
// every style kit, light and dark, whether the header has the kit's own colours
// or light words over a dark colour, a picture or the sky.
//
// Draws the search markup in a real Chromium with style_kits.css and the header
// and search rules cut from input.css, and measures contrast. Needs
// playwright-core and a Chromium (see _browser_env.mjs); skips locally, and
// fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const file = (p) => readFileSync(join(root, p), 'utf8');
const input = file('static/css/input.css');

// The rules whose selector names the light-words header or the steps, and the
// page's own ink the header's menus take back.
const cut = (input.match(/^(?:\.cz-hdr-light|\.ts-trail)[^{}]*\{[^{}]*\}/gm) || []).join('\n') +
  (input.match(/^:root \{\s*--cz-page-ink-1:[^{}]*\}/m) || [''])[0];

const LIGHT = '--color-card-bg:#fff;--color-bg-secondary:#fff;--color-bg-tertiary:#f3f4f6;--color-text-primary:#111827;--color-text-body:#374151;--color-text-secondary:#4b5563;--color-text-muted:#646b78;--color-border:#e5e7eb;--color-accent:#6366f1;--color-accent-link:#4f46e5';
const DARK = '--color-card-bg:#1f2937;--color-bg-secondary:#1f2937;--color-bg-tertiary:#374151;--color-text-primary:#f9fafb;--color-text-body:#e5e7eb;--color-text-secondary:#c9d1dd;--color-text-muted:#a8afbb;--color-border:#374151;--color-accent:#6366f1;--color-accent-link:#a5b4fc';

function page(kit, dark, words) {
  return `<!doctype html><html class="${dark ? 'dark' : ''}" data-cz-page="annals"${kit ? ` data-cz-kit="${kit}"` : ''}><head><style>
:root{${LIGHT}} .dark{${DARK}}
${cut}
#app-topbar{background:var(--color-card-bg)} .bg-surface{background-color:var(--color-card-bg)} .bg-surface-alt{background-color:var(--color-bg-tertiary)}
button{background:none}
.text-fg{color:var(--color-text-primary)} .text-fg-muted{color:var(--color-text-muted)}
</style><style>${file('static/css/style_kits.css')}</style></head><body>
<header id="app-topbar" class="bg-surface${words ? ' cz-hdr-light' : ''}"${words ? ' style="background:#14213d"' : ''}><div id="topbar-bg">${words ? '<i></i>' : ''}</div>
<div id="topbar-search"><div class="bg-surface-alt" data-box><span class="text-fg" data-word="typed words">gull</span>
<div class="ts-trail"><button data-word="an earlier step">Osk</button><button aria-current="true" data-word="the current step">Gull Rock</button></div></div>
<div id="topbar-search-results" class="bg-surface"><a class="text-fg" data-word="a result">Osk</a><a class="bg-surface-alt"><b class="text-fg" data-word="the lit result">Gull Rock</b><i class="text-fg-muted" data-word="its kind">Quest</i></a></div>
</div></header></body></html>`;
}

// Contrast of each word against everything painted behind it.
const measure = () => {
  const c = document.createElement('canvas').getContext('2d', { willReadFrequently: true });
  const lum = (px) => px.map((v) => v / 255).map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)).reduce((t, v, i) => t + v * [0.2126, 0.7152, 0.0722][i], 0);
  return [...document.querySelectorAll('[data-word]')].map((el) => {
    const under = [];
    for (let e = el; e; e = e.parentElement) under.unshift(getComputedStyle(e).backgroundColor);
    const paint = (list) => { c.fillStyle = '#fff'; c.fillRect(0, 0, 1, 1); list.forEach((f) => { c.fillStyle = f; c.fillRect(0, 0, 1, 1); }); return lum([...c.getImageData(0, 0, 1, 1).data].slice(0, 3)); };
    const a = paint(under), b = paint([...under, getComputedStyle(el).color]);
    return { word: el.dataset.word, ratio: (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05) };
  });
};

test('quick search reads in every kit, light and dark, under every header', { skip }, async () => {
  const browser = await pw.chromium.launch({ executablePath: chromePath });
  try {
    const p = await browser.newPage();
    for (const kit of ['', 'sharp', 'ornate', 'flowing', 'lumen', 'sketchbook']) {
      for (const dark of [false, true]) {
        for (const words of [false, true]) {
          await p.setContent(page(kit, dark, words));
          for (const { word, ratio } of await p.evaluate(measure)) {
            assert.ok(ratio >= 4.5, `${kit || 'material'}, ${dark ? 'dark' : 'light'}${words ? ', light words' : ''}: ${word} is ${ratio.toFixed(2)}:1`);
          }
        }
      }
    }
  } finally {
    await browser.close();
  }
});
