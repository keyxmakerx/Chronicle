// cutscene_engine.test.mjs — the parts of the Cut scenes engine that decide
// what plays when: reading a scene safely, which layers are on screen at a
// moment, and when the player may close it.

import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';

const engine = createRequire(import.meta.url)('../../static/js/cutscene_engine.js');
const { normalise, timeline, activeAt, ending, lidOpen, eyeOpen, ESCAPE_AFTER, TEXT_IN, TEXT_OUT } = engine._pure;

const EYE_SCENE = {
  id: 's1', name: 'The Eye Opens',
  background: { kind: 'fall-asleep', seconds: 7, params: {} },
  overlays: [{ kind: 'eye', at: 7.5, seconds: 3.5, params: { color: '#3dff7a' } }],
  text: [{ say: 'Something has noticed you.', at: 11, seconds: 5, style: 'whisper' }],
  ending: { kind: 'tap' }
};

test('the kinds the engine lists are the ones it is built to draw', () => {
  assert.deepEqual(engine.kinds.background, ['fall-asleep', 'black', 'fade-to-black', 'none']);
  assert.deepEqual(engine.kinds.arrivals, ['cut', 'fade', 'fall-asleep']);
  assert.deepEqual(engine.kinds.overlays, ['eye', 'embers', 'letterbox', 'rain', 'lightning', 'snow', 'fog', 'stars', 'sigil', 'firelight', 'dust', 'film']);
  // Every layer but the film bars and the films has its own colour.
  for (const k of engine.kinds.overlays) assert.equal(k === 'letterbox' || k === 'film', !engine.colors[k], k + ' colour');
  assert.deepEqual(engine.kinds.textStyles, ['whisper', 'title', 'plain', 'caption']);
  assert.deepEqual(engine.kinds.layouts, ['middle', 'corner']);
  assert.deepEqual(engine.kinds.textArrivals, ['fade', 'rise', 'settle', 'slide', 'ink', 'stars', 'burn']);
  assert.deepEqual(engine.kinds.textLeavings, ['fade', 'sink', 'slide', 'ash', 'water']);
  assert.deepEqual(engine.kinds.ways, ['write', 'director', 'roll']);
  // Every look has a plain name for the editor and the AI, and the default is one of them.
  for (const [kind, looks] of Object.entries(engine.looks)) {
    assert.ok(looks.length >= 2, kind);
    for (const l of looks) assert.ok(l.id && l.name && l.about, kind + ' ' + l.id);
    assert.ok(looks.some((l) => l.id === engine._pure.DEFAULT_LOOK[kind]), kind + ' default');
  }
  // Any eye takes either pupil, and each eye look names its own.
  assert.deepEqual(engine.pupils.map((p) => p.id), ['round', 'slit']);
  for (const p of engine.pupils) assert.ok(p.name && p.about, p.id);
  for (const [key, list] of Object.entries(engine.eyes)) for (const c of list) assert.ok(c.id && c.name && c.about, key + ' ' + c.id);
  for (const e of engine.eyes.eye) for (const k of ['power', 'sparks']) assert.ok(engine.eyes[k].some((c) => c.id === e[k]), e.id + ' ' + k);
  for (const l of engine.looks.eye) assert.ok(engine.pupils.some((p) => p.id === l.pupil), l.id + ' pupil');
});

test('an eye that fills the screen keeps its lids on it, and is never smaller than a large one', () => {
  const { EYE, eyeScale } = engine._pure;
  for (const [w, h] of [[1440, 810], [1280, 720], [2560, 1080], [390, 844]]) {
    const W = Math.min(w * 0.72, h * 0.5, 560), cy = h * 0.49;
    for (const e of EYE.eye) {
      const k = (size) => eyeScale({ eye: e.id, size }, W, w, h, cy), full = k('full') * W;
      assert.ok(k('small') < k('normal') && k('normal') < k('large') && k('large') <= k('full'), `${e.id} at ${w}`);
      if (w > h) assert.ok(e.box[0] * full <= w && e.box[1] * full <= cy && e.box[2] * full <= h - cy, `${e.id} fits ${w} by ${h}`);
      if (w > h && w / h < 2) assert.ok(Math.max(e.box[0] * full / w, (e.box[1] + e.box[2]) * full / h) > 0.9, `${e.id} fills ${w} by ${h}`);
    }
  }
});

test('the server and the engine name the same kinds', () => {
  // The Go side greps for each quoted kind; the file must carry them literally.
  const src = readFileSync(new URL('../../static/js/cutscene_engine.js', import.meta.url), 'utf8');
  for (const k of ['fall-asleep', 'black', 'fade-to-black', 'none', 'eye', 'embers', 'whisper', 'title', 'plain', 'tap', 'auto']) {
    assert.ok(src.includes(`'${k}'`), k);
  }
});

test('normalise clamps, checks and fills in what a scene leaves out', () => {
  const cases = [
    {
      name: 'empty input plays nothing and offers Close',
      in: null,
      want: { background: { kind: 'none', seconds: 7, params: {} }, overlays: [], text: [], ending: { kind: 'tap', after: 0 } }
    },
    {
      name: 'numbers are clamped to the documented ranges',
      in: { background: { kind: 'fade-to-black', seconds: 900 }, overlays: [{ kind: 'embers', at: -4, seconds: 0.01 }], text: [{ say: 'x', at: 500, seconds: 0.1 }], ending: { kind: 'auto', after: 1e9 } },
      check: (s) => {
        assert.equal(s.background.seconds, 60);
        assert.equal(s.overlays[0].at, 0);
        assert.equal(s.overlays[0].seconds, 0.5);
        assert.equal(s.text[0].at, 120);
        assert.equal(s.text[0].seconds, 0.5);
        assert.equal(s.ending.after, 60);
      }
    },
    {
      name: 'a firelight names its look only when it is not the campfire',
      in: { overlays: [{ kind: 'firelight' }, { kind: 'firelight', params: { look: 'campfire' } }, { kind: 'firelight', params: { look: 'glow' } }, { kind: 'firelight', params: { look: 'rift' } }] },
      check: (s) => assert.deepEqual(s.overlays.map((o) => o.params.look), [undefined, undefined, 'glow', undefined])
    },
    {
      name: 'unknown kinds never break an older client',
      in: { background: { kind: 'lightning' }, overlays: [{ kind: 'dragon' }, { kind: 'eye' }], text: [{ say: 'hi', style: 'shout' }], ending: { kind: 'explode' } },
      check: (s) => {
        assert.equal(s.background.kind, 'none');
        assert.deepEqual(s.overlays.map((o) => o.kind), ['eye']);
        assert.equal(s.text[0].style, 'plain');
        assert.equal(s.ending.kind, 'tap');
      }
    },
    {
      name: 'colours must be #rrggbb, else the kind default',
      in: { overlays: [{ kind: 'eye', params: { color: 'red' } }, { kind: 'eye', params: { color: '#ABCDEF' } }, { kind: 'embers', params: { color: 'javascript:1' } }] },
      check: (s) => assert.deepEqual(s.overlays.map((o) => o.params.color), ['#3dff7a', '#abcdef', '#ff9a3c'])
    },
    {
      name: 'each new layer starts from its own colour, never the eye\'s',
      in: { overlays: [{ kind: 'rain' }, { kind: 'sigil', params: { color: 'nope' } }, { kind: 'firelight', params: { color: '#112233' } }] },
      check: (s) => assert.deepEqual(s.overlays.map((o) => o.params.color), ['#9fb4c8', '#b47cff', '#112233'])
    },
    {
      name: 'looks fall back to the default, never to nothing',
      in: { background: { kind: 'fall-asleep', params: { look: 'nope' } }, overlays: [{ kind: 'eye', params: { look: 'almond' } }, { kind: 'eye', params: { look: '<b>' } }] },
      check: (s) => {
        assert.equal(s.background.params.look, engine._pure.DEFAULT_LOOK['fall-asleep']);
        assert.equal(s.overlays[0].params.look, 'almond');
        assert.equal(s.overlays[1].params.look, engine._pure.DEFAULT_LOOK.eye);
      }
    },
    {
      name: 'an eye draws its look\'s own pupil unless it names a known one; nothing else has one',
      in: { overlays: [{ kind: 'eye' }, { kind: 'eye', params: { look: 'almond' } }, { kind: 'eye', params: { look: 'gather' } }, { kind: 'eye', params: { pupil: 'slit' } },
        { kind: 'eye', params: { look: 'almond', pupil: 'round' } }, { kind: 'eye', params: { look: 'almond', pupil: 'cat' } }, { kind: 'embers', params: { pupil: 'slit' } }] },
      check: (s) => {
        assert.deepEqual(s.overlays.map((o) => o.params.pupil), ['round', 'slit', 'slit', 'slit', 'round', 'slit', undefined]);
      }
    },
    {
      name: 'an eye keeps only the settings that differ from what it plays without them; nothing else has any',
      in: { overlays: [{ kind: 'eye', params: { look: 'almond', color: '#112233' } }, { kind: 'eye', params: { eye: 'original', size: 'normal', power: 'steady', life: 'awake', lids: 'wide', sparks: 'none', glow: '#d8ff6a' } },
        { kind: 'eye', params: { eye: 'god', size: 'large', sparks: 'none', power: 'cat' } }, { kind: 'eye', params: { eye: 'cat' } }, { kind: 'embers', params: { eye: 'god', size: 'large', glow: '#ffffff' } }] },
      check: (s) => {
        assert.deepEqual(s.overlays.map((o) => o.params), [
          { color: '#112233', look: 'almond', pupil: 'slit' },
          { color: '#3dff7a', look: 'rift', pupil: 'round' },
          { color: '#ff3a12', look: 'rift', pupil: 'round', eye: 'god', size: 'large', sparks: 'none' },
          { color: '#3dff7a', look: 'rift', pupil: 'round' },
          { color: '#ff9a3c' }
        ]);
        assert.deepEqual(engine._pure.normalise(s).overlays, s.overlays, 'a second reading changes nothing');
      }
    },
    {
      name: 'words are plain text, trimmed, capped and never empty',
      in: { text: [{ say: '  <img src=x onerror=alert(1)>  ' }, { say: '   ' }, { say: 'a'.repeat(400) }, { say: 7 }] },
      check: (s) => {
        assert.equal(s.text.length, 3);
        assert.equal(s.text[0].say, '<img src=x onerror=alert(1)>');
        assert.equal(s.text[1].say.length, 280);
        assert.equal(s.text[2].say, '7');
      }
    },
    {
      name: 'at most 8 overlays and 12 lines',
      in: { overlays: Array(20).fill({ kind: 'embers' }), text: Array(20).fill({ say: 'x' }) },
      check: (s) => { assert.equal(s.overlays.length, 8); assert.equal(s.text.length, 12); }
    },
    {
      name: 'a line of 0 seconds or less stays to the end',
      in: { text: [{ say: 'x', seconds: 0 }, { say: 'y', seconds: -3 }] },
      check: (s) => assert.deepEqual(s.text.map((t) => t.seconds), [0, 0])
    },
    {
      name: 'times keep tenths of a second',
      in: { background: { kind: 'fade-to-black', seconds: 6.66 }, overlays: [{ kind: 'eye', at: 7.25, seconds: 3.44 }], ending: { kind: 'auto' } },
      check: (s) => {
        assert.equal(s.background.seconds, 6.7);
        assert.equal(s.overlays[0].at, 7.3);
        assert.equal(s.overlays[0].seconds, 3.4);
        assert.equal(s.ending.after, 3);
      }
    }
  ];
  for (const c of cases) {
    const got = normalise(c.in);
    if (c.want) for (const k of Object.keys(c.want)) assert.deepEqual(got[k], c.want[k], c.name + ': ' + k);
    if (c.check) c.check(got);
  }
});

test('timeline knows when the last layer has finished arriving', () => {
  const cases = [
    { name: 'the eye scene ends with its last line', scene: EYE_SCENE, last: 16, closeAt: null },
    { name: 'a line that stays counts once it has arrived', scene: { ...EYE_SCENE, text: [{ say: 'x', at: 11, seconds: 0 }] }, last: 11 + TEXT_IN, closeAt: null },
    { name: 'black is there at once', scene: { background: { kind: 'black', seconds: 30 } }, last: 0, closeAt: null },
    { name: 'auto closes after the last layer', scene: { background: { kind: 'fade-to-black', seconds: 4 }, ending: { kind: 'auto', after: 3 } }, last: 4, closeAt: 7 },
    { name: 'an overlay counts once built', scene: { background: { kind: 'none' }, overlays: [{ kind: 'embers', at: 2, seconds: 5 }] }, last: 7, closeAt: null },
    { name: 'a moment after every layer is reached before Close', scene: { ...EYE_SCENE, moments: [{ at: 20, ask: 'Who is it?' }] }, last: 20, closeAt: null }
  ];
  for (const c of cases) {
    const tl = timeline(c.scene);
    assert.equal(tl.last, c.last, c.name);
    assert.equal(tl.closeAt, c.closeAt, c.name);
  }
});

test('normalise reads moments and never keeps the Director\'s note', () => {
  const cases = [
    { name: 'a scene without moments has no moments key', in: EYE_SCENE, want: undefined },
    { name: 'an empty list is the same as none', in: { ...EYE_SCENE, moments: [] }, want: undefined },
    {
      name: 'a moment keeps its time, question and ways, and drops the note',
      in: { moments: [{ at: 12, ask: '  What do the\nfishermen whisper? ', ways: [{ kind: 'director' }, { kind: 'write' }], to: 'one', note: 'they lie' }] },
      want: [{ at: 12, ask: 'What do the fishermen whisper?', ways: [{ kind: 'write' }, { kind: 'director' }], to: 'one' }]
    },
    {
      name: 'no known way is writing it; bare names are read too; each person is the default',
      in: { moments: [{ at: 3, ask: 'A', ways: ['juggle'] }, { at: 4, ask: 'B', ways: ['director'], to: 'everyone' }] },
      want: [{ at: 3, ask: 'A', ways: [{ kind: 'write' }] }, { at: 4, ask: 'B', ways: [{ kind: 'director' }] }]
    },
    {
      name: 'a moment with no question is dropped, times are clamped, and only the first six entries are read',
      in: { moments: [{ at: 500, ask: 'late' }, { ask: ' ' }, null, ...Array.from({ length: 8 }, (_, i) => ({ at: i, ask: 'q' + i }))] },
      check: (m) => { assert.equal(m.length, 4); assert.equal(m[0].at, 120); assert.equal(m[0].ask, 'late'); }
    }
  ];
  for (const c of cases) {
    const got = normalise(c.in).moments;
    if (c.check) c.check(got);
    else assert.deepEqual(got, c.want, c.name);
    assert.ok(!JSON.stringify(normalise(c.in)).includes('note'), c.name + ': no note');
  }
});

test('activeAt lists the layers on screen at a moment', () => {
  const tl = timeline(EYE_SCENE);
  const at = (t) => activeAt(tl, t).map((a) => a.type + ':' + a.index);
  assert.deepEqual(at(0), ['background:0']);
  assert.deepEqual(at(7.4), ['background:0']);
  assert.deepEqual(at(8), ['background:0', 'overlay:0']);
  assert.deepEqual(at(12), ['background:0', 'overlay:0', 'text:0']);
  // A line fades out after its seconds, then is gone; the eye stays.
  assert.deepEqual(at(16 + TEXT_OUT / 2), ['background:0', 'overlay:0', 'text:0']);
  assert.deepEqual(at(16 + TEXT_OUT + 0.01), ['background:0', 'overlay:0']);

  const bg = (t) => activeAt(tl, t).find((a) => a.type === 'background');
  assert.equal(bg(0).progress, 0);
  assert.equal(bg(3.5).progress, 0.5);
  assert.equal(bg(30).progress, 1);
  const eye = (t) => activeAt(tl, t).find((a) => a.type === 'overlay');
  assert.ok(Math.abs(eye(9.25).progress - 0.5) < 1e-9);
  const line = (t) => activeAt(tl, t).find((a) => a.type === 'text');
  assert.equal(line(15).leaving, 0);
  assert.ok(line(16 + TEXT_OUT / 2).leaving > 0.4);

  // A background of none draws nothing, so it is never active.
  assert.deepEqual(activeAt(timeline({ background: { kind: 'none' } }), 5), []);
});

test('ending: the escape hatch, the quiet Close and the self-closing scene', () => {
  const tap = timeline(EYE_SCENE);
  const cases = [
    { name: 'nothing for the first two seconds', tl: tap, t: ESCAPE_AFTER - 0.01, want: { canClose: false, showClose: false, tapCloses: false, autoClose: false } },
    { name: 'Esc and the close mark from two seconds', tl: tap, t: ESCAPE_AFTER, want: { canClose: true, showClose: false, tapCloses: false, autoClose: false } },
    { name: 'Close once everything arrived', tl: tap, t: 16, want: { canClose: true, showClose: true, tapCloses: true, autoClose: false } },
    { name: 'an empty tap scene still waits two seconds', tl: timeline({}), t: 1, want: { canClose: false, showClose: false, tapCloses: false, autoClose: false } },
    { name: 'auto never shows Close', tl: timeline({ background: { kind: 'black' }, ending: { kind: 'auto', after: 4 } }), t: 3, want: { canClose: true, showClose: false, tapCloses: false, autoClose: false } },
    { name: 'auto closes itself', tl: timeline({ background: { kind: 'black' }, ending: { kind: 'auto', after: 4 } }), t: 4, want: { canClose: true, showClose: false, tapCloses: false, autoClose: true } },
    { name: 'auto never closes before the escape delay', tl: timeline({ background: { kind: 'black' }, ending: { kind: 'auto', after: 0 } }), t: 1, want: { canClose: false, showClose: false, tapCloses: false, autoClose: false } }
  ];
  for (const c of cases) assert.deepEqual(ending(c.tl, c.t), c.want, c.name);
});

test('the lids fight sleep twice, then close; each eye ends fully open', () => {
  assert.equal(lidOpen(0), 1);
  assert.equal(lidOpen(1), 0);
  // Two moments where the lids snap well back open after drooping; a last
  // small flicker before they close does not count.
  let rises = 0, low = 1;
  for (let p = 0; p <= 1; p += 0.005) {
    const v = lidOpen(p);
    if (v < low) low = v;
    else if (v - low > 0.25) { rises++; low = v; }
  }
  assert.equal(rises, 2);
  for (const lk of ['almond', 'rift', 'gather']) {
    assert.equal(eyeOpen(lk, 1), 1, lk);
    assert.ok(eyeOpen(lk, 0) <= eyeOpen(lk, 1), lk);
  }
});

test('play is browser-only and says so in node', () => {
  assert.throws(() => engine.play(null, EYE_SCENE), /browser/);
});

test('a tap scene keeps its wait only when it differs from the 20-second default', () => {
  const cases = [
    { name: 'none given', ending: { kind: 'tap' }, want: { kind: 'tap', after: 0 } },
    { name: 'the default is not stored', ending: { kind: 'tap', wait: 20 }, want: { kind: 'tap', after: 0 } },
    { name: 'a longer wait', ending: { kind: 'tap', wait: 45 }, want: { kind: 'tap', after: 0, wait: 45 } },
    { name: '0 waits for a tap for ever and is kept', ending: { kind: 'tap', wait: 0 }, want: { kind: 'tap', after: 0, wait: 0 } },
    { name: 'tenths of a second', ending: { kind: 'tap', wait: 7.26 }, want: { kind: 'tap', after: 0, wait: 7.3 } },
    { name: 'clamped to ten minutes', ending: { kind: 'tap', wait: 99999 }, want: { kind: 'tap', after: 0, wait: 600 } },
    { name: 'clamped from below', ending: { kind: 'tap', wait: -4 }, want: { kind: 'tap', after: 0, wait: 0 } },
    { name: 'a word is not a number', ending: { kind: 'tap', wait: 'soon' }, want: { kind: 'tap', after: 0 } },
    { name: 'an auto scene has no wait', ending: { kind: 'auto', after: 2, wait: 45 }, want: { kind: 'auto', after: 2 } }
  ];
  for (const c of cases) assert.deepEqual(normalise({ ending: c.ending }).ending, c.want, c.name);
});

test('timeline says when a tap scene nobody taps ends by itself', () => {
  const black = { background: { kind: 'black' } };
  const cases = [
    { name: 'twenty seconds after the last layer by default', scene: EYE_SCENE, foldAt: 36 },
    { name: 'a chosen wait', scene: { ...EYE_SCENE, ending: { kind: 'tap', wait: 5 } }, foldAt: 21 },
    { name: '0 never ends by itself', scene: { ...EYE_SCENE, ending: { kind: 'tap', wait: 0 } }, foldAt: null },
    { name: 'the wait counts from after the last moment', scene: { ...EYE_SCENE, moments: [{ at: 30, ask: 'Who?' }] }, foldAt: 50 },
    { name: 'an auto scene closes on its own clock', scene: { ...black, ending: { kind: 'auto', after: 3 } }, foldAt: null },
    { name: 'an empty scene', scene: black, foldAt: 20 }
  ];
  for (const c of cases) assert.equal(timeline(c.scene).foldAt, c.foldAt, c.name);
});

test('ending says waitClose once the wait has run out, never before the escape delay', () => {
  const tl = timeline({ ...EYE_SCENE, ending: { kind: 'tap', wait: 5 } });
  assert.equal(ending(tl, 20.9).waitClose, undefined);
  assert.equal(ending(tl, 21).waitClose, true);
  assert.equal(ending(tl, 21).tapCloses, true, 'a tap still closes at once');
  assert.equal(ending(timeline({ ...EYE_SCENE, ending: { kind: 'tap', wait: 0 } }), 9999).waitClose, undefined);
  assert.equal(ending(timeline({ background: { kind: 'black' }, ending: { kind: 'auto', after: 1 } }), 9999).waitClose, undefined);
  // A wait shorter than the escape delay still leaves the player two seconds.
  assert.equal(ending(timeline({ background: { kind: 'black' }, ending: { kind: 'tap', wait: 0.5 } }), 1.9).waitClose, undefined);
  assert.equal(ending(timeline({ background: { kind: 'black' }, ending: { kind: 'tap', wait: 0.5 } }), 2).waitClose, true);
});

test('a moment that asks for a roll offers that one way and never keeps the tiers\' lines', () => {
  const cases = [
    { name: 'a roll with its test, difficulty and picks', in: { ask: 'Q', roll: { test: 'might', difficulty: 'hard', picks: 'party', lines: ['a', 'b', 'c'] } },
      want: { at: 0, ask: 'Q', ways: [{ kind: 'roll' }], roll: { test: 'might', difficulty: 'hard', picks: 'party' } } },
    { name: 'difficulty and picks have defaults', in: { ask: 'Q', roll: { test: 'presence' } },
      want: { at: 0, ask: 'Q', ways: [{ kind: 'roll' }], roll: { test: 'presence', difficulty: 'medium', picks: 'own' } } },
    { name: 'a roll replaces the other ways', in: { ask: 'Q', ways: ['write', 'director'], roll: { test: 'reason' } },
      want: { at: 0, ask: 'Q', ways: [{ kind: 'roll' }], roll: { test: 'reason', difficulty: 'medium', picks: 'own' } } },
    { name: 'an unknown test is no roll, and the way falls back to writing', in: { ask: 'Q', ways: ['roll'], roll: { test: 'luck' } },
      want: { at: 0, ask: 'Q', ways: [{ kind: 'write' }] } },
    { name: 'a roll way with no roll is writing', in: { ask: 'Q', ways: ['roll'] }, want: { at: 0, ask: 'Q', ways: [{ kind: 'write' }] } },
    { name: 'an unknown difficulty and picks take the defaults', in: { ask: 'Q', roll: { test: 'agility', difficulty: 'brutal', picks: 'dm' } },
      want: { at: 0, ask: 'Q', ways: [{ kind: 'roll' }], roll: { test: 'agility', difficulty: 'medium', picks: 'own' } } }
  ];
  for (const c of cases) assert.deepEqual(normalise({ moments: [c.in] }).moments[0], c.want, c.name);
});
