// The AI's token kind (records/token_kind.go) names the token maker's frames
// in Go so the review can refuse a frame that doesn't exist. This pins its
// list, names and round-only marks to the frames the maker really draws.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

function makerDesigns() {
  // Only the list is read, so the canvas the engine reaches for at load is a
  // stand-in that takes any call.
  const any = new Proxy(function () {}, { get: (t, k) => (k === Symbol.toPrimitive ? () => 0 : any), apply: () => any, construct: () => any });
  const win = {};
  vm.runInNewContext(readFileSync('static/js/token_frames.js', 'utf8'), { window: win, document: any, Image: any, Math, Float32Array, Uint8ClampedArray, Uint8Array, Int32Array, Array, Object });
  return JSON.parse(JSON.stringify(win.ChronicleTokenFrames.designs));
}

function goMap(src, name) {
  const m = new RegExp(name + ' = map\\[string\\](string|bool)\\{([\\s\\S]*?)\\n\\t\\}').exec(src);
  assert.ok(m, name + ' not found in token_kind.go');
  const out = {};
  for (const p of m[2].matchAll(/"([a-z]+)":\s*("([^"]*)"|true)/g)) out[p[1]] = p[3] ?? true;
  return out;
}

test('the AI token kind lists exactly the token maker frames', () => {
  const go = readFileSync('internal/plugins/ai_workspace/records/token_kind.go', 'utf8');
  const frames = goMap(go, 'tokenFrames'), round = goMap(go, 'roundOnlyFrames');
  const designs = makerDesigns();
  assert.deepEqual(Object.keys(frames).sort(), designs.map((d) => d.id).sort());
  for (const d of designs) {
    assert.equal(frames[d.id], d.name, 'name of ' + d.id);
    assert.equal(!!round[d.id], d.roundOnly, 'round only for ' + d.id);
  }
});

test('the AI token kind names the token maker colours', () => {
  const go = readFileSync('internal/plugins/ai_workspace/records/token_kind.go', 'utf8');
  const named = goMap(go, 'tokenColours');
  const js = readFileSync('static/js/token_maker.js', 'utf8');
  const list = /var COLOURS = (\[[\s\S]*?\]\]);/.exec(js);
  assert.ok(list, 'COLOURS not found in token_maker.js');
  const maker = Object.fromEntries(JSON.parse(list[1].replace(/'/g, '"')).filter((c) => c[0]).map((c) => [c[1].toLowerCase(), c[0]]));
  assert.deepEqual(named, maker);
});
