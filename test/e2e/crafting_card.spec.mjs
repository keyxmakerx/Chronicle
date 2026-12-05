// crafting_card.spec.mjs — the Projects block's drawn card.
//
// The real crafting_lib.js, crafting_tray.js, crafting_turns.js and
// crafting_block.js run in a page, with the markup the decks plugin's
// ProjectDraw renders for a drawn card. It pins: the roll's terms wait
// hidden while the card turns and show once it is face up; with no deck
// look to load, the face is shown as it is; a card already turned stays
// face up when the block draws again, with no back and no turn left; a card
// still turning moves into the re-rendered result; and a page that cannot
// load the deck's look (a copy of the block on another host) shows the
// card's name instead of an unstyled face.
//
// RUN: NODE_PATH="$(npm root -g)" node --test test/e2e/crafting_card.spec.mjs

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const js = (f) => readFileSync(join(repoRoot, 'internal/plugins/crafting/static/js', f), 'utf8');
const scripts = ['crafting_lib.js', 'crafting_tray.js', 'crafting_turns.js', 'crafting_block.js'].map(js).join('\n;\n');

// What ProjectDraw renders for a card named Ace of Embers with 7 in its
// corner: a face-down card and its face in a template.
const FACE = "<div class=\"dk-project-draw\" data-dk-one data-dk-stage><div class=\"dk-wrap dk-sz-hand dk-s-tall dk-t-flip\" data-dk-card data-widget=\"deck-cards\" data-turn=\"\" data-shape=\"\" data-state=\"down\"><span class=\"dk-turner\"><div class=\"dk-card dk-back dk-s-tall dk-p-lattice  dk-l-plain dk-sz-hand\" aria-hidden=\"true\"><span class=\"dk-bfr\"></span></div><span class=\"dk-faceslot\"></span></span> <span class=\"dk-sr\">Face-down card</span> <span class=\"dk-sr dk-live\" role=\"status\" aria-live=\"polite\"></span></div><template class=\"dk-face-tpl\" data-delay=\"0\"><div class=\"dk-card dk-compact dk-s-tall dk-b-double dk-w-arch dk-n-below dk-l-plain dk-c-roman dk-m-gem dk-f-matte  dk-sz-hand\" role=\"group\" aria-label=\"Ace of Embers\"><span class=\"dk-num\">7 </span><span class=\"dk-art\" aria-hidden=\"true\"><span class=\"dk-ph\"><span class=\"dk-ph-deck\"></span></span></span><b class=\"dk-name\"><span class=\"dk-nt\">Ace of Embers</span></b> </div></template></div>";

const page = (holder) => `<!doctype html><html><head><meta charset="utf-8"></head><body>
${holder ? '<div data-dkd-cards-src="/nowhere/deck_cards.js?v=1"></div>' : ''}
<div id="root"></div>
<script>window.Chronicle = { register: function () {} };</script>
<script>${scripts}</script></body></html>`;

let browser;
before(async () => { browser = await chromium.launch(); });
after(async () => { await browser?.close(); });

async function open(holder = true) {
  const p = await browser.newPage();
  await p.setContent(page(holder));
  return p;
}

const card = { name: 'Ace of Embers', number: 7, face: FACE };

test('the terms wait while the card turns, and show once it is face up', async () => {
  const p = await open();
  const out = await p.evaluate(async (c) => {
    let release;
    window.DeckCards = { turnOver: (el) => new Promise((r) => { release = () => { el.setAttribute('data-state', 'up'); r(); }; }) };
    const root = document.getElementById('root');
    root.innerHTML = '<div class="crp-result">' + window.CraftingBlock.drawnCard(c) + '<ul class="crp-terms"><li>Card drawn</li></ul><div class="crp-outcome">0 → 7</div></div>';
    const done = window.CraftingTray.throwCard(root.querySelector('.crp-result'));
    await new Promise((r) => setTimeout(r, 20));
    const during = root.querySelector('.crp-terms').style.visibility;
    release();
    await done;
    return { during, after: root.querySelector('.crp-terms').style.visibility, state: root.querySelector('[data-dk-card]').getAttribute('data-state'), label: root.querySelector('.crp-drawn').getAttribute('aria-label') };
  }, card);
  assert.equal(out.during, 'hidden');
  assert.equal(out.after, '');
  assert.equal(out.state, 'up');
  assert.equal(out.label, 'The card drawn is Ace of Embers, 7');
  await p.close();
});

test('with no deck look to load, the face is shown as it is', async () => {
  const p = await open();
  const out = await p.evaluate(async (c) => {
    const root = document.getElementById('root');
    root.innerHTML = '<div class="crp-result">' + window.CraftingBlock.drawnCard(c) + '<ul class="crp-terms"></ul></div>';
    await window.CraftingTray.throwCard(root.querySelector('.crp-result'));
    const el = root.querySelector('[data-dk-card]');
    return { state: el.getAttribute('data-state'), name: el.querySelector('.dk-faceslot .dk-name')?.textContent, terms: root.querySelector('.crp-terms').style.visibility };
  }, card);
  assert.deepEqual(out, { state: 'up', name: 'Ace of Embers', terms: '' });
  await p.close();
});

test('a card already turned stays face up when the block draws again', async () => {
  const p = await open();
  const out = await p.evaluate((c) => {
    const box = document.createElement('div');
    box.innerHTML = window.CraftingBlock.drawnCard({ ...c, turned: true });
    const el = box.querySelector('[data-dk-card]');
    return { state: el.getAttribute('data-state'), back: !!box.querySelector('.dk-back, .dk-turner, template'), sr: box.querySelectorAll('.dk-sr:not(.dk-live)').length, name: box.querySelector('.dk-name')?.textContent };
  }, card);
  assert.deepEqual(out, { state: 'up', back: false, sr: 0, name: 'Ace of Embers' });
  await p.close();
});

test('a card still turning moves into the re-rendered result', async () => {
  const p = await open();
  const out = await p.evaluate((c) => {
    const root = document.getElementById('root');
    const html = '<div class="crp-result">' + window.CraftingBlock.drawnCard(c) + '<ul class="crp-terms"></ul><div class="crp-outcome"></div></div>';
    root.innerHTML = html;
    const turning = root.querySelector('.crp-drawn');
    turning.setAttribute('data-mark', 'mid-turn');
    root.innerHTML = html;
    window.CraftingBlock.seat(root, turning);
    return { kept: root.querySelector('.crp-drawn').getAttribute('data-mark'), copies: root.querySelectorAll('.crp-drawn').length, terms: root.querySelector('.crp-terms').style.visibility, outcome: root.querySelector('.crp-outcome').style.visibility };
  }, card);
  assert.deepEqual(out, { kept: 'mid-turn', copies: 1, terms: 'hidden', outcome: 'hidden' });
  await p.close();
});

test('a page that cannot load the deck look shows the card by name', async () => {
  const p = await open(false);
  const out = await p.evaluate((c) => {
    const box = document.createElement('div');
    box.innerHTML = window.CraftingBlock.drawnCard(c);
    return { card: !!box.querySelector('[data-dk-card]'), name: box.querySelector('.crp-cardname')?.textContent };
  }, card);
  assert.deepEqual(out, { card: false, name: 'Ace of Embers7' });
  await p.close();
});
