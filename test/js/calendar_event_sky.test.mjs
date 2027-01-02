// calendar_event_sky.test.mjs — pins what the event editor's In the sky
// section saves: nothing when it was not touched, null when cleared, and a
// payload sky_event.go accepts for every sight it offers, on any moon.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFileSync } from 'node:fs';

globalThis.window = globalThis;
globalThis.Chronicle = { escapeHtml: (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/"/g, '&quot;') };
const require = createRequire(import.meta.url);
const Sky = require('../../static/js/widgets/calendar_event_sky.js');

const moons = [{ id: 11, name: 'Selka' }, { id: 12, name: 'Brine' }, { id: 13, name: 'Umbra', hidden_from_players: true }];
const parsed = (f) => JSON.parse(Sky.toPayload(f));

test('offers every sky type the server knows, and no other', () => {
  const go = readFileSync(new URL('../../internal/plugins/calendar/sky_event.go', import.meta.url), 'utf8') +
    readFileSync(new URL('../../internal/plugins/calendar/model.go', import.meta.url), 'utf8');
  const list = /var skyEventTypes = \[\]string\{([^}]*)\}/.exec(go)[1].match(/\w+/g);
  const words = list.map((n) => new RegExp('\\b' + n + '\\s*=\\s*"([^"]+)"').exec(go)[1]);
  assert.deepEqual(Sky.TYPES.map((t) => t.id).sort(), words.sort());
});

test('an untouched sky is left out of the save, a cleared one is null', () => {
  const f = Sky.fromPayload('{"type":"blood","moons":[13]}');
  assert.equal(Sky.toPayload(f), undefined);
  Sky.setType(f, '', moons);
  assert.equal(Sky.toPayload(f), null);
  assert.equal(Sky.toPayload(Sky.fromPayload(null)), undefined);
});

test('a moon night opens on the moon the event repeats by, else the first', () => {
  const f = Sky.fromPayload(null);
  Sky.setType(f, 'blood', moons, 13);
  assert.deepEqual(parsed(f), { type: 'blood', moons: [13] });
  assert.equal(Sky.sentence(f, moons), 'Umbra full and blood red.');
  const g = Sky.fromPayload(null);
  Sky.setType(g, 'harvest', moons, null);
  assert.deepEqual(parsed(g).moons, [11]);
});

test('moons meeting needs two, an eclipse of the sun takes one', () => {
  const f = Sky.fromPayload('{"type":"blood","moons":[13]}');
  Sky.setType(f, 'conjunction', moons);
  assert.deepEqual(parsed(f).moons, [13, 11]);
  Sky.toggleMoon(f, 11);
  assert.equal(parsed(f).moons.length, 2, 'never fewer than two');
  Sky.toggleMoon(f, 12);
  assert.deepEqual(parsed(f).moons, [13, 11, 12]);
  Sky.setType(f, 'eclipse-solar', moons);
  Sky.toggleMoon(f, 12);
  assert.deepEqual(parsed(f).moons, [12]);
  assert.match(Sky.validate(Sky.setType(Sky.fromPayload(null), 'conjunction', moons.slice(0, 1)), moons.slice(0, 1)), /two moons/);
  assert.match(Sky.validate(Sky.setType(Sky.fromPayload(null), 'blood', []), []), /Pick a moon/);
});

test('changing a detail keeps what the form does not offer and drops the generator’s mark', () => {
  const f = Sky.fromPayload('{"type":"comet","tail_degrees":22,"direction":{"compass":"W","altitude":"low"},"generated":{"lane":"sky","sig":"x"}}');
  Sky.set(f, 'altitude', 'high');
  Sky.set(f, 'intensity', '0.65');
  assert.deepEqual(parsed(f), { type: 'comet', tail_degrees: 22, direction: { compass: 'W', altitude: 'high' }, intensity: 0.65 });
  Sky.set(f, 'color', '#aabbcc');
  assert.equal(parsed(f).color, '#aabbcc');
  Sky.set(f, 'color', '');
  assert.equal('color' in parsed(f), false);
});

test('another feature’s payload is never offered for editing; the generator’s own mark is', () => {
  assert.equal(Sky.fromPayload('{"type":"something-else"}'), null);
  assert.equal(Sky.fromPayload('{"type":"generated","lane":"events","sig":"x"}').type, '');
});

test('moon sights are offered only where there are moons for them, and names are escaped', () => {
  const none = Sky.html(Sky.fromPayload(null), []);
  assert.ok(!none.includes('value="blood"') && none.includes('value="comet"'));
  assert.ok(!Sky.html(Sky.fromPayload(null), moons.slice(0, 1)).includes('value="conjunction"'));
  const h = Sky.html(Sky.setType(Sky.fromPayload(null), 'blood', moons), [moons[0], { id: 9, name: '<b>x' }]);
  assert.ok(h.includes('&lt;b>x') && !h.includes('<b>x'));
});

test('a moon that has been deleted does not stay on the event', () => {
  const f = Sky.fromPayload('{"type":"blood","moons":[99,13]}', moons);
  assert.deepEqual(f.base.moons, [13]);
  assert.equal(Sky.toPayload(f), undefined, 'opening an event changes nothing');
});
