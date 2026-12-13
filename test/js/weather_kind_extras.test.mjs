// The extras an owner's kind of weather can carry for Foundry maps
// (lightning, darker light) pass the generator's kind check, which mirrors
// internal/plugins/calendar/weather_kinds.go.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const G = require('../../static/js/widgets/chronicle_gen.js');
const kind = { id: 'dust-bowl', name: 'Dust bowl', icon: 'storm', color: '#c9a878', like: 'sandstorm', seasons: {} };

test('lightning and darker light are accepted on a kind\'s look without a warning', () => {
  const r = G.weather.validateKind({ ...kind, look: { lightning: true, dark: true } });
  assert.equal(r.ok, true);
  assert.deepEqual(r.warnings, []);
});

test('an extra that is not on or off is an error the owner can read', () => {
  const r = G.weather.validateKind({ ...kind, look: { lightning: 'yes' } });
  assert.equal(r.ok, false);
  assert.match(r.errors[0].message, /lightning is on or off/);
});
