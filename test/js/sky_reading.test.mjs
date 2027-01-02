// sky_reading.test.mjs — a day's weather reading as the sky draws it: an
// owner's kind keeps the effect and colour picked for it, and the wind that
// was written down is the wind that blows.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const dir = join(dirname(fileURLToPath(import.meta.url)), '..', '..', 'static', 'js', 'widgets');
const sb = { console, Math, JSON, Object, Array, Number, String, Float32Array, Uint8Array, Uint8ClampedArray, Error };
sb.window = sb;
vm.createContext(sb);
for (const f of ['sky_world', 'sky_looks']) vm.runInContext(readFileSync(join(dir, f + '.js'), 'utf8'), sb, { filename: f + '.js' });
const L = sb.SkyLooks;
const draw = (w) => L.resolve(L.spec(w));

test("an owner's kind draws the effect and colour picked for it", () => {
  const row = { preset_id: 'red-sand', preset_label: 'Red sand', icon: 'cloud' };
  assert.equal(draw(row).effects[0], L.PRESET_EFFECT['partly-cloudy'], 'without its look, only the icon is left to go by');
  assert.equal(draw({ ...row, look: { like: 'sandstorm' } }).effects[0], L.PRESET_EFFECT.sandstorm);
  const plain = draw({ ...row, look: { like: 'sandstorm', effect: 'dust-wall' } });
  const red = draw({ ...row, look: { like: 'sandstorm', effect: 'dust-wall', tint: '#a03020' } });
  assert.equal(plain.effects[0], 'dust-wall');
  assert.equal(red.effects[0], 'dust-wall');
  assert.notEqual(red.sky[0], plain.sky[0], 'the colour reaches the sky');
  assert.notEqual(draw({ ...row, look: { like: 'sandstorm', tint: '#20a030' } }).sky[0], draw({ ...row, look: { like: 'sandstorm' } }).sky[0], 'also with no effect of its own');
});

test('an unknown effect or a built-in id is left to the built-in look', () => {
  assert.equal(draw({ preset_id: 'x', look: { like: 'rain', effect: 'lava' } }).effects[0], L.PRESET_EFFECT.rain);
  assert.equal(draw({ preset_id: 'rain', look: { like: 'snow', effect: 'embers' } }).effects[0], L.PRESET_EFFECT.rain);
});

test('the wind written down is the wind that blows', () => {
  const at = (wind) => draw({ preset_id: 'overcast', wind }).wind;
  assert.ok(at({ speed_kph: 2 }) < at({ speed_kph: 30 }) && at({ speed_kph: 30 }) < at({ speed_kph: 90 }));
  assert.ok(at({ speed_tier: 'calm' }) < at({ speed_tier: 'strong' }), 'a named strength counts too');
  const hurricane = (wind) => draw({ preset_id: 'hurricane', wind }).wind;
  assert.ok(hurricane({ speed_kph: 1 }) >= hurricane() * .8 - 1e-9, 'a storm stays a storm');
  assert.equal(L.spec({ preset_id: 'overcast', wind: { direction_degrees: 270 } }).wind.from, 270);
  assert.equal(L.spec({ preset_id: 'overcast', wind: { direction: 'W' } }).wind.from, 270);
  assert.equal(L.spec({ preset_id: 'overcast' }).wind, undefined);
});
