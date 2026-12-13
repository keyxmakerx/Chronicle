// deck_card_markup.test.mjs — the card markup the Foundry module draws:
// internal/plugins/decks/static/js/deck_card_markup.js.
//
// Replays every case internal/plugins/decks/card_markup_test.go wrote from
// CardView, so a card drawn from data in the browser is the card Chronicle's
// server draws. Whitespace between and at the edges of tags is not compared,
// nor the order of classes: neither changes what the stylesheet draws.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const fixture = JSON.parse(readFileSync(join(root, 'test', 'js', 'fixtures', 'deck_card_markup.json'), 'utf8'));

function load() {
  const ctx = vm.createContext({ window: {} });
  vm.runInContext(readFileSync(join(root, 'internal', 'plugins', 'decks', 'static', 'js', 'deck_card_markup.js'), 'utf8'), ctx);
  return ctx.window.Chronicle.deckCardMarkup;
}

// Classes sorted, empty attribute values from templ's joins collapsed, path
// data left out (the tables are compared on their own), and whitespace at tag
// edges dropped.
function norm(html) {
  return html
    .replace(/ d="[^"]*"/g, ' d=""')
    .replace(/class="([^"]*)"/g, (_, c) => `class="${c.split(/\s+/).filter(Boolean).sort().join(' ')}"`)
    .replace(/<img([^>]*?)\s*\/?>/g, '<img$1>')
    .replace(/>\s+/g, '>').replace(/\s+</g, '<').replace(/\s+/g, ' ').trim();
}

test('the tables are card_look.go\'s', () => {
  const M = load();
  assert.deepEqual(JSON.parse(JSON.stringify(M.tables)), fixture.tables);
});

test('every case draws as CardView does', () => {
  const M = load();
  assert.ok(fixture.cases.length > 100);
  for (const [i, c] of fixture.cases.entries()) {
    const look = fixture.looks[c.look];
    const got = norm(M.card(look, c.state, c.opts));
    assert.equal(got, norm(c.html), `case ${i}: ${JSON.stringify({ look: c.look, state: c.state, opts: c.opts })}`);
  }
});

test('a face-down card carries nothing of a face, whatever it is handed', () => {
  const M = load();
  const html = M.card({ shape: 'tall', kinds: [] }, { up: false, face: { name: 'Secret' }, picture: '/media/s.png' }, { size: 'hand' });
  assert.ok(!html.includes('Secret') && !html.includes('/media/s.png'));
});

test('words are escaped', () => {
  const M = load();
  const html = M.card({ shape: 'standard', kinds: [] }, { up: true, face: { name: '<img src=x onerror=alert(1)>', words: '"&' } }, { size: 'open' });
  assert.ok(!html.includes('<img src=x') && html.includes('&lt;img'));
});
