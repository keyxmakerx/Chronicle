// cutscene_film_browser.test.mjs — a filmed scene played in Chromium: the
// clip runs under the words and holds the picture, comes round again when its
// story is over, and gives way to its still wherever it should not or cannot
// play, so a player never sits in front of a black screen.
//
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const js = join(dirname(fileURLToPath(import.meta.url)), '..', '..', 'static/js');
const engine = createRequire(import.meta.url)(join(js, 'cutscene_engine.js'));
const FILMS = engine.looks.film.map((f) => f.id);
// Films with paper carry the words themselves, and are tested apart.
const PAPER = engine.looks.film.filter((f) => f.paper).map((f) => f.id);

const PAGE = `<!doctype html><html><head><meta charset="utf-8"></head><body style="background:#fff"><p>The page.</p>
<script src="/fx/core.js"></script><script src="/fx/cutscene_fx.js"></script><script src="/cutscene_engine.js?v=t1"></script></body></html>`;

// open serves the real files the way Chronicle does, ranges included, since a
// browser seeks in a film by asking for part of it.
async function open(t, { viewport = { width: 1280, height: 720 }, reduced = false, film = 'serve', before } = {}) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const pg = await (await browser.newContext({ viewport, reducedMotion: reduced ? 'reduce' : 'no-preference' })).newPage();
  const errors = [], asked = [];
  pg.on('pageerror', (e) => errors.push(String(e)));
  if (before) await pg.addInitScript(before);
  await pg.route('http://t.test/**', (route) => {
    const u = new URL(route.request().url()), file = join(js, u.pathname);
    if (u.pathname === '/') return route.fulfill({ contentType: 'text/html', body: PAGE });
    if (!existsSync(file)) return route.fulfill({ status: 404, body: '' });
    if (u.pathname.startsWith('/cut_film/')) asked.push(u.pathname.slice(10) + u.search);
    if (!u.pathname.endsWith('.webm')) return route.fulfill({ contentType: u.pathname.endsWith('.js') ? 'text/javascript' : u.pathname.endsWith('.woff2') ? 'font/woff2' : 'image/webp', body: readFileSync(file) });
    if (film === 'never') return undefined;
    if (film === 'broken') return route.fulfill({ status: 200, contentType: 'video/webm', body: 'not a film' });
    const all = readFileSync(file), m = /bytes=(\d+)-(\d*)/.exec(route.request().headers().range || '');
    if (!m) return route.fulfill({ contentType: 'video/webm', body: all, headers: { 'accept-ranges': 'bytes' } });
    const from = +m[1], to = m[2] ? Math.min(+m[2], all.length - 1) : all.length - 1;
    return route.fulfill({ status: 206, contentType: 'video/webm', body: all.subarray(from, to + 1), headers: { 'accept-ranges': 'bytes', 'content-range': `bytes ${from}-${to}/${all.length}` } });
  });
  await pg.goto('http://t.test/');
  return { pg, errors, asked };
}

const scene = (look, extra = {}) => ({ id: 'f-' + look, name: 'Film', background: { kind: 'black' }, overlays: [{ kind: 'film', at: 0, params: { look } }],
  text: [{ say: 'Something is on the other side.', at: 0.2, seconds: 0, style: 'whisper' }], ending: { kind: 'tap' }, ...extra });
const start = (pg, s, opts = {}) => pg.evaluate(([s, opts]) => { window.run = ChronicleCutscene.play(document.body, s, opts); }, [s, opts]);
const state = (pg) => pg.evaluate(() => {
  const el = document.querySelector('.cs-cut-film'), v = el.querySelector('video'), i = el.querySelector('img');
  return { on: el.classList.contains('cs-cut-on'), video: v && { at: v.currentTime, paused: v.paused }, still: i.style.visibility !== 'hidden' && i.naturalWidth > 0,
    gl: !!document.querySelector('.cs-cut-gl') };
});

test('a film plays under the words, asks only for its own files, and needs no effects engine', { skip }, async (t) => {
  const { pg, errors, asked } = await open(t);
  assert.deepEqual(asked, [], 'nothing is fetched before a scene plays');
  await start(pg, scene('tear'));
  await pg.waitForFunction(() => { const v = document.querySelector('.cs-cut-film video'); return v && v.currentTime > 0.5; }, null, { timeout: 15000 });
  const s = await state(pg);
  assert.ok(s.on && !s.video.paused && !s.still && !s.gl, JSON.stringify(s));
  assert.deepEqual([...new Set(asked)].sort(), ['tear.webm?v=t1', 'tear.webp?v=t1']);
  const at = await pg.evaluate(() => { const w = document.querySelector('.cs-cut-line').getBoundingClientRect(); return { top: w.top / innerHeight, bottom: w.bottom / innerHeight }; });
  assert.ok(at.top > 0.7 && at.bottom < 0.95, 'the words sit at its foot: ' + JSON.stringify(at));
  await pg.evaluate(() => window.run.stop());
  await pg.waitForFunction(() => !document.querySelector('.cs-cut'));
  assert.deepEqual(errors, []);
});

test('a film goes back to its loop when it ends, and never to its start', { skip }, async (t) => {
  const { pg, errors } = await open(t);
  await start(pg, scene('sun'));
  await pg.waitForFunction(() => document.querySelector('.cs-cut-film video').currentTime > 0.2, null, { timeout: 15000 });
  const low = await pg.evaluate(async () => {
    const v = document.querySelector('.cs-cut-film video');
    v.currentTime = v.duration - 0.3;
    await new Promise((r) => v.addEventListener('ended', r, { once: true }));
    await new Promise((r) => v.addEventListener('playing', r, { once: true }));
    return v.currentTime;
  });
  const loop = engine.looks.film.find((f) => f.id === 'sun').loop;
  assert.ok(low >= loop - 0.05 && low < loop + 1, `came back at ${low}, its loop starts at ${loop}`);
  assert.deepEqual(errors, []);
});

for (const [why, opts, play] of [
  ['Calm', { reduced: true }, {}],
  ['Off', {}, { motion: 'off', reducedMotion: true }],
  ['a device that saves data', { before: () => Object.defineProperty(navigator, 'connection', { value: { saveData: true } }) }, {}],
  ['a phone that refuses to start it', { before: () => { HTMLMediaElement.prototype.play = () => Promise.reject(new DOMException('no', 'NotAllowedError')); } }, {}],
  ['a browser that cannot read it', { before: () => { HTMLMediaElement.prototype.canPlayType = () => ''; } }, {}],
  ['a broken download', { film: 'broken' }, {}],
  ['a download that never comes', { film: 'never' }, {}]
]) {
  test(`${why}: every film shows its still, with the words`, { skip }, async (t) => {
    const { pg, errors, asked } = await open(t, opts);
    // Waiting out a download takes seconds a film, so that one tries two.
    for (const look of opts.film === 'never' ? ['glass', 'tear'] : FILMS) {
      await start(pg, scene(look), play);
      await pg.waitForFunction(() => { const i = document.querySelector('.cs-cut-film.cs-cut-on img'); return i && i.style.visibility !== 'hidden' && i.naturalWidth > 0; }, null, { timeout: 9000 });
      assert.equal((await state(pg)).video, null, look);
      await pg.waitForSelector('.cs-cut-line');
      assert.equal(await pg.evaluate(() => document.querySelectorAll('.cs-cut-line').length), 1, look);
      await pg.evaluate(() => { window.run.stop(); document.querySelector('.cs-cut').remove(); });
    }
    if (why === 'Calm' || why === 'Off' || why.includes('saves')) assert.ok(!asked.some((a) => a.includes('.webm')), 'the film is not fetched at all');
    assert.deepEqual(errors, []);
  });
}

for (const viewport of [{ width: 390, height: 844 }, { width: 320, height: 568 }]) {
  test(`upright at ${viewport.width}, every film keeps to the upper part and its words wrap under it`, { skip }, async (t) => {
    const { pg, errors } = await open(t, { viewport });
    for (const look of FILMS.filter((id) => !PAPER.includes(id))) {
      await start(pg, scene(look, { text: [{ say: 'The house is still there, but the world around it is not.', at: 0, seconds: 0, style: 'whisper' }] }));
      await pg.waitForSelector('.cs-cut-film.cs-cut-on', { timeout: 15000 });
      await pg.waitForSelector('.cs-cut-line');
      const r = await pg.evaluate(() => { const v = document.querySelector('.cs-cut-film video').getBoundingClientRect(), l = document.querySelector('.cs-cut-line'), w = l.getBoundingClientRect(); return { v: [v.left, v.top, v.width, v.height], w: [w.left, w.top, w.right, w.bottom], fits: l.scrollWidth <= l.clientWidth, W: innerWidth, H: innerHeight, ink: getComputedStyle(l).color }; });
      const at = look + ' ' + JSON.stringify(r);
      // One that names how much of its width must show gets shorter to show it.
      const { fit } = engine.looks.film.find((f) => f.id === look), tall = Math.min(0.71, fit ? r.W / fit * 9 / 16 / r.H : 1);
      assert.ok(Math.abs(r.v[3] / r.H - tall) < 0.01 && r.v[2] === r.W, at);
      assert.ok(r.fits && r.w[0] >= 0 && r.w[2] <= r.W && r.w[3] < r.H - 40 && r.w[1] > r.v[1] + r.v[3] * 0.75, at);
      // Dark words on a bright film, light ones on every other.
      assert.equal(r.ink, look === 'glass' ? 'rgb(28, 24, 34)' : 'rgb(236, 231, 220)', at);
      await pg.evaluate(() => { window.run.stop(); document.querySelector('.cs-cut').remove(); });
    }
    assert.deepEqual(errors, []);
  });
}

test('a film that keeps stopping on a slow link gives way to its still', { skip }, async (t) => {
  const { pg, errors } = await open(t);
  await start(pg, scene('deep'));
  await pg.waitForSelector('.cs-cut-film.cs-cut-on', { timeout: 15000 });
  await pg.evaluate(() => Object.defineProperty(document.querySelector('.cs-cut-film video'), 'readyState', { get: () => 2 }));
  await pg.waitForTimeout(1000);
  assert.ok((await state(pg)).video, 'a short stop is waited out');
  await pg.waitForFunction(() => !document.querySelector('.cs-cut-film video'), null, { timeout: 8000 });
  assert.ok((await state(pg)).still);
  assert.deepEqual(errors, []);
});

test('a film without a loop holds its last picture', { skip }, async (t) => {
  const { pg, errors } = await open(t);
  await start(pg, scene('step'));
  await pg.waitForFunction(() => document.querySelector('.cs-cut-film video').currentTime > 0.2, null, { timeout: 15000 });
  await pg.evaluate(() => { const v = document.querySelector('.cs-cut-film video'); v.currentTime = v.duration - 0.2; return new Promise((r) => v.addEventListener('ended', r, { once: true })); });
  await pg.waitForTimeout(400);
  assert.ok(await pg.evaluate(() => { const v = document.querySelector('.cs-cut-film video'); return v.ended && v.currentTime > v.duration - 0.1; }));
  assert.deepEqual(errors, []);
});

test('of two films the later one is on top and the words are coloured for it', { skip }, async (t) => {
  const { pg, errors } = await open(t);
  for (const [first, second, ink] of [['glass', 'tear', 'rgb(236, 231, 220)'], ['tear', 'glass', 'rgb(28, 24, 34)']]) {
    // Listed the other way round, since the list is not in order of time.
    await start(pg, scene(first, { overlays: [{ kind: 'film', at: 1, params: { look: second } }, { kind: 'film', at: 0, params: { look: first } }] }));
    await pg.waitForFunction(() => document.querySelectorAll('.cs-cut-film.cs-cut-on').length === 2, null, { timeout: 15000 });
    const r = await pg.evaluate(() => ({ top: Array.from(document.querySelectorAll('.cs-cut-film video')).pop().src, ink: getComputedStyle(document.querySelector('.cs-cut-line')).color }));
    assert.ok(r.top.includes('/' + second + '.webm') && r.ink === ink, JSON.stringify(r));
    await pg.evaluate(() => { window.run.stop(); document.querySelector('.cs-cut').remove(); });
  }
  assert.deepEqual(errors, []);
});

test('the way out can be seen on a bright film, with film bars and without', { skip }, async (t) => {
  const { pg, errors } = await open(t);
  for (const bars of [false, true]) {
    await start(pg, scene('glass', { overlays: [{ kind: 'film', at: 0, params: { look: 'glass' } }].concat(bars ? [{ kind: 'letterbox', at: 0, seconds: 0.5 }] : []) }));
    await pg.waitForSelector('.cs-cut-light', { timeout: 15000 });
    for (const q of ['.cs-cut-x', '.cs-cut-end']) {
      // The way out fades to its bright colours; read them once it has arrived.
      await pg.waitForFunction((q) => document.querySelector(q).getAnimations().every((a) => a.playState === 'finished'), q, { timeout: 15000 });
      const [color, back] = await pg.evaluate((q) => { const s = getComputedStyle(document.querySelector(q)); return [s.color, s.backgroundColor]; }, q);
      if (bars) assert.deepEqual([color, back], ['rgb(255, 255, 255)', 'rgba(20, 18, 26, 0.72)'], q);
      else assert.equal(color, 'rgba(28, 24, 34, 0.78)', q);
    }
    await pg.evaluate(() => { window.run.stop(); document.querySelector('.cs-cut').remove(); });
  }
  assert.deepEqual(errors, []);
});

test('sparks fall in front of a film, and a scene change ends before it starts', { skip }, async (t) => {
  const { pg, errors } = await open(t);
  await start(pg, scene('slime', { background: { kind: 'fade-to-black', seconds: 1, params: { look: 'burn' } }, overlays: [{ kind: 'film', at: 0, params: { look: 'slime' } }, { kind: 'embers', at: 0 }] }));
  await pg.waitForTimeout(400);
  assert.equal((await state(pg)).on, false, 'the film waits for the page to burn away');
  await pg.waitForSelector('.cs-cut-film.cs-cut-on', { timeout: 20000 });
  const order = await pg.evaluate(() => Array.from(document.querySelectorAll('.cs-cut > canvas, .cs-cut-film')).map((e) => e.className.replace('cs-cut-on', '').trim()));
  assert.deepEqual(order, ['cs-cut-canvas', 'cs-cut-film', 'cs-cut-canvas cs-cut-gl', 'cs-cut-canvas']);
  assert.deepEqual(errors, []);
});

const LINES = [{ say: 'To those who would still answer,', at: 0.5, seconds: 0, style: 'plain' }, { say: 'The hidden line.', at: 3.5, seconds: 0, style: 'plain', in: 'burn' },
  { say: 'The bell at the old tower rang last night, though no hand has touched it in nine years.', at: 1, seconds: 0, style: 'whisper' }, { say: 'Its keeper', at: 2, seconds: 0, style: 'caption' }];

test('words on a letter wait until it is open, keeping the gaps between them', () => {
  const at = (s) => engine._pure.normalise(s).text.map((l) => l.at);
  const open = engine.looks.film.find((f) => f.id === 'letter').paper.open;
  assert.deepEqual(at(scene('letter', { text: LINES })), [open, open + 3, open + 0.5, open + 1.5]);
  assert.deepEqual(at(engine._pure.normalise(scene('letter', { text: LINES }))), [open, open + 3, open + 0.5, open + 1.5], 'and are moved only once');
  assert.deepEqual(at(scene('tear', { text: LINES })), [0.5, 3.5, 1, 2]);
  assert.deepEqual(at(scene('letter', { text: LINES.map((l) => ({ ...l, layout: 'corner' })) })), [0.5, 3.5, 1, 2], 'a corner card is not on the paper');
  const eye = { kind: 'eye', at: 0 }, film = { kind: 'film', at: 0, params: { look: 'letter' } };
  assert.deepEqual(at(scene('letter', { overlays: [film, eye], text: LINES })), [0.5, 3.5, 1, 2], 'nor are words with an eye over it');
});

for (const viewport of [{ width: 1280, height: 720 }, { width: 390, height: 844 }, { width: 1720, height: 720 }]) {
  for (const reduced of [false, true]) {
    test(`a letter's words stay on its paper at ${viewport.width} by ${viewport.height}${reduced ? ', under Calm' : ''}, however many`, { skip }, async (t) => {
      const { pg, errors, asked } = await open(t, { viewport, reduced });
      for (const text of [LINES, Array.from({ length: 12 }, (_, i) => ({ say: 'A long letter goes on and on and on. '.repeat(7), at: i * 0.1, seconds: 0, style: 'plain' }))]) {
        await start(pg, scene('letter', { text }));
        await pg.waitForFunction(() => document.querySelector('.cs-cut-line'), null, { timeout: 15000 });
        const first = await pg.evaluate(() => Array.from(document.querySelectorAll('.cs-cut-line')).map((l) => l.offsetTop));
        await pg.waitForFunction((n) => document.querySelectorAll('.cs-cut-line:not(.cs-cut-gap)').length === n, text.length, { timeout: 20000 });
        const r = await pg.evaluate(async () => {
          await document.fonts.ready;
          const m = document.querySelector('.cs-cut-film video, .cs-cut-film img').getBoundingClientRect(), box = document.querySelector('.cs-cut-paper');
          const wide = Math.max(m.width, m.height * 16 / 9), tall = wide * 9 / 16, left = m.left + (m.width - wide) / 2, top = m.top + (m.height - tall) / 2, x = [], y = [];
          for (const l of box.children) { const r = l.getBoundingClientRect(); x.push(r.left, r.right); y.push(r.top, r.bottom); }
          return { x: [(Math.min(...x) - left) / wide, (Math.max(...x) - left) / wide], y: [(Math.min(...y) - top) / tall, (Math.max(...y) - top) / tall],
            seen: [Math.min(...x), innerWidth - Math.max(...x)], font: document.fonts.check('20px cs-cut-hand'), inner: box.scrollHeight <= box.clientHeight, tops: Array.from(box.children).map((l) => l.offsetTop) };
        });
        const at = JSON.stringify(r);
        assert.ok(r.x[0] > 0.28 && r.x[1] < 0.73 && r.y[0] > 0.14 && r.y[1] < 0.94, at);
        assert.ok(r.seen[0] >= 0 && r.seen[1] >= 0 && r.inner && r.font, at);
        if (r.tops.length === LINES.length) assert.ok(first.length === r.tops.length, 'every line has its place from the start');
        await pg.evaluate(() => { window.run.stop(); document.querySelector('.cs-cut').remove(); });
      }
      assert.ok(asked.some((a) => a.startsWith('hand.woff2')));
      assert.deepEqual(errors, []);
    });
  }
}
