// map_pin_looks.test.mjs — pins the pin finishes: every finish stays in the
// flat pin's 30x38 box, tiny pieces draw a piece for the kinds' own icons and
// keep any other icon on a token, and a colour that is not plain hex never
// reaches the markup.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const looks = createRequire(import.meta.url)('../../internal/plugins/maps/static/js/map_pin_looks.js');

test('every finish draws in the same box, flat is left to the viewer', () => {
  for (const f of looks.FINISHES) {
    const lk = looks.look(f, 'fa-anchor', '#334155');
    assert.ok(lk, f);
    assert.match(lk.svg, /viewBox="0 0 30 38"/);
    assert.ok(lk.ax >= 0 && lk.ax <= 30 && lk.ay >= 0 && lk.ay <= 38, `${f} anchor inside the box`);
  }
  assert.equal(looks.look('flat', 'fa-anchor', '#334155'), null);
  assert.equal(looks.look('chrome', 'fa-anchor', '#334155'), null);
});

test('the kinds’ own icons are pieces; other icons keep their icon on a token', () => {
  for (const icon of ['fa-chess-rook', 'fa-house', 'fa-flag', 'fa-skull', 'fa-gem', 'fa-book-open']) {
    assert.ok(looks.pieceOf(icon), icon);
    assert.equal(looks.look('piece', icon, '#334155').ico, null, `${icon} piece needs no icon`);
  }
  const anchor = looks.look('piece', 'fa-anchor', '#334155');
  assert.ok(anchor.ico, 'a port keeps its anchor');
  // The other finishes always show the pin's icon.
  for (const f of ['enamel', 'medal', 'stamp', 'metal']) assert.ok(looks.look(f, 'fa-chess-rook', '#334155').ico, f);
});

test('only a plain hex colour reaches the markup', () => {
  const evil = looks.look('metal', 'fa-anchor', '#fff" onload="alert(1)');
  assert.ok(!evil.svg.includes('onload'));
  assert.ok(evil.svg.includes('#6b7280'));
  assert.ok(looks.look('piece', 'fa-house', '#166534').svg.includes('#166534'));
});
