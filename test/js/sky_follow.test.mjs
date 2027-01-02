// sky_follow.test.mjs — open skies and the open calendar follow the world.
//
// SkyPane.Scene.follow listens on the campaign's socket for a new date or new
// weather: one socket for all the skies on a page, one read for a burst of
// messages, a read after a reconnect, and a read now and then in case a
// message was missed. The calendar page then draws only what differs, and
// never under someone editing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const dir = join(dirname(fileURLToPath(import.meta.url)), '..', '..', 'static', 'js', 'widgets');
const plain = (v) => JSON.parse(JSON.stringify(v));

function load() {
  const socks = [], timers = new Map(), beats = new Map(), seen = {};
  let id = 0, now = 1e6;
  class WebSocket {
    constructor(url) { this.url = url; this.on = {}; socks.push(this); }
    addEventListener(k, f) { this.on[k] = f; }
    close() { this.closed = true; }
    say(m) { this.on.message({ data: JSON.stringify(m) }); }
  }
  const sb = {
    console, Math, JSON, Object, Array, Number, String, Float32Array, Uint8Array, Uint8ClampedArray, Error, Promise, WebSocket,
    Date: { now: () => now }, location: { protocol: 'https:', host: 'example.test' },
    document: { hidden: false, addEventListener: (k, f) => { seen[k] = f; }, removeEventListener: (k, f) => { if (seen[k] === f) delete seen[k]; } },
    matchMedia: () => ({ matches: false }), performance: { now: () => 0 }, requestAnimationFrame: () => 1,
    setTimeout: (f) => { timers.set(++id, f); return id; }, clearTimeout: (i) => timers.delete(i),
    setInterval: (f) => { beats.set(++id, f); return id; }, clearInterval: (i) => beats.delete(i),
    Chronicle: { register() {} },
  };
  sb.window = sb;
  vm.createContext(sb);
  for (const f of ['sky_world', 'sky_looks', 'sky_events', 'sky_2d', 'sky_pane']) vm.runInContext(readFileSync(join(dir, f + '.js'), 'utf8'), sb, { filename: f + '.js' });
  const run = () => { const fs = [...timers.values()]; timers.clear(); fs.forEach((f) => f()); return fs.length; };
  return { follow: sb.SkyPane.Scene.follow, socks, run, beat: () => beats.forEach((f) => f()), beats, seen, later: (ms) => { now += ms; }, doc: sb.document };
}
const nudge = { type: 'calendar.sky.changed', campaignId: 'c1' };

test('skies on one page share a socket, and a burst is one read', () => {
  const w = load();
  let a = 0, b = 0;
  const stopA = w.follow('c1', () => a++), stopB = w.follow('c1', () => b++);
  assert.equal(w.socks.length, 1);
  assert.equal(w.socks[0].url, 'wss://example.test/ws?campaign=c1');
  w.socks[0].say(nudge); w.socks[0].say({ ...nudge, type: 'calendar.event.created' });
  w.run();
  assert.deepEqual([a, b], [1, 1]);
  w.socks[0].say({ type: 'shop.changed', campaignId: 'c1' });
  w.socks[0].say({ ...nudge, campaignId: 'c2' });
  assert.equal(w.run(), 0, 'other news and other campaigns are not read');
  stopA();
  assert.ok(!w.socks[0].closed, 'someone is still following');
  stopB();
  assert.ok(w.socks[0].closed);
  assert.equal(w.beats.size, 0);
  assert.equal(w.seen.visibilitychange, undefined);
});

test('a dropped socket reconnects and reads once; one never let in does not retry', () => {
  const w = load();
  let n = 0;
  w.follow('c1', () => n++);
  w.socks[0].on.open(); w.socks[0].on.close();
  w.run();
  assert.equal(w.socks.length, 2);
  w.socks[1].on.open(); w.run();
  assert.equal(n, 1);
  const out = load();
  out.follow('c1', () => {});
  out.socks[0].on.close();
  assert.equal(out.run(), 0);
});

test('a missed message is made up for every few minutes, while the page is looked at', () => {
  const w = load();
  let n = 0;
  w.follow('c1', () => n++);
  w.later(60e3); w.beat();
  assert.equal(n, 0);
  w.later(5 * 60e3); w.doc.hidden = true; w.beat();
  assert.equal(n, 0, 'not in the background');
  w.doc.hidden = false; w.seen.visibilitychange();
  assert.equal(n, 1);
});

// The calendar page: _worldMoved against a fake server.
function page(over = {}) {
  const defs = {};
  const server = { cal: null, events: [], weather: [] };
  const sb = {
    module: { exports: {} }, console, Promise, URLSearchParams, Intl, window: { location: { search: '' } },
    Chronicle: {
      register: (n, d) => { defs[n] = d; },
      apiFetch: (url) => Promise.resolve({ ok: true, json: () => Promise.resolve(plain(/weather/.test(url) ? server.weather : /events/.test(url) ? server.events : server.cal)) }),
    },
  };
  vm.createContext(sb);
  vm.runInContext(readFileSync(join(dir, 'calendar_view.js'), 'utf8'), sb);
  const cal = { id: 'k', current_year: 10, current_month: 1, current_day: 30, current_hour: 8, current_minute: 0, months: [{ days: 30 }, { days: 30 }], moons: [] };
  const drawn = [], v = Object.create(defs.calendar_view);
  Object.assign(v, {
    cal, apiBase: '/c', calEl: { isConnected: true }, _audGen: 0, view: { y: 10, m: 1 }, eventsByMonth: { '10_1': [] }, weatherByYear: { 10: {} }, rollsByMonth: {}, nightsByMonth: {}, placeWxByYear: {},
    renderMonth() { drawn.push('month ' + this.view.m); }, renderToday() { drawn.push('today ' + this.cal.current_day); }, refreshWing() {}, skyWeatherChanged() { drawn.push('weather'); }, _skyDay() {}, fetchForecast() {},
  }, over);
  server.cal = plain(cal);
  return { v, drawn, server };
}

test('the calendar goes along to a new day, and draws nothing when nothing changed', async () => {
  const p = page();
  await p.v._worldMoved();
  assert.deepEqual(p.drawn, []);
  Object.assign(p.server.cal, { current_month: 2, current_day: 1 });
  await p.v._worldMoved();
  assert.deepEqual(p.drawn, ['month 2', 'today 1']);
});

test('new weather is drawn; a page turned to another month, or with a card open, stays there', async () => {
  const p = page();
  p.server.weather = [{ month: 1, day: 30, preset_id: 'rain' }];
  await p.v._worldMoved();
  assert.deepEqual(p.drawn, ['month 1', 'today 30', 'weather']);
  assert.equal(p.v.weatherByYear[10]['1_30'].preset_id, 'rain');
  for (const over of [{ view: { y: 10, m: 5 } }, { wingFor: '10-1-30' }]) {
    const q = page(over), m = q.v.view.m;
    Object.assign(q.server.cal, { current_month: 2, current_day: 1 });
    await q.v._worldMoved();
    assert.deepEqual(q.drawn, ['month ' + m, 'today 1']);
  }
});

test('nothing moves under someone editing', async () => {
  const p = page({ _editor: { editing: true } });
  p.server.cal.current_day = 31;
  await p.v._worldMoved();
  assert.deepEqual(p.drawn, []);
  assert.equal(p.v.cal.current_day, 30);
});
