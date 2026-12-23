// calendar_sky_day.test.mjs — the calendar hands its sky the day to draw.
//
// boot.js mounts every calendar on the same widget object, so what one
// calendar remembered about its sky must never stop the next one's fresh
// sky from being given its day. A change of date or time redraws the sky
// even when neither day has events.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';

const here = path.dirname(fileURLToPath(import.meta.url));
const src = readFileSync(path.join(here, '..', '..', 'static', 'js', 'widgets', 'calendar_view.js'), 'utf8');

function load() {
  const defs = {}, days = [];
  function Dock(o) { this.o = o; }
  Dock.prototype.setDay = function (cal) { days.push(this.o.calendarId + ' ' + [cal.current_year, cal.current_month, cal.current_day, cal.current_hour].join('-') + (cal.weather ? ' ' + cal.weather.preset_id : '')); };
  Dock.prototype.S = { layout: true };
  Dock.prototype.destroy = function () {};
  const SkyPane = { Dock };
  const sandbox = {
    module: { exports: {} }, console, Promise, URLSearchParams, Intl, SkyPane,
    window: { location: { search: '' }, SkyPane },
    Chronicle: { register(name, def) { defs[name] = def; }, apiFetch: () => Promise.resolve({ ok: true, json: () => Promise.resolve([]) }) },
  };
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  return { def: defs.calendar_view, days, sandbox };
}

// Mounts one calendar's sky on the shared widget object, as init does.
function mount(v, calendarId, cal) {
  const stub = () => ({ hidden: true, querySelector: () => null, querySelectorAll: () => [] });
  const parts = { '#cal5-skywrap': stub(), '#cal5-skybtn': stub() };
  Object.assign(v, {
    el: { querySelector: (s) => parts[s] || null, querySelectorAll: () => [] },
    calEl: { nextElementSibling: null }, calendarId, campaignId: 'c1', cal,
    eventsByMonth: { [cal.current_year + '_' + cal.current_month]: [] },
    _announce() {}, _dateLabel: (y, m, d) => d + '/' + m,
  });
  v._dockSky();
}

const world = (over) => Object.assign({ name: 'World', mode: 'fantasy', current_year: 1523, current_month: 1, current_day: 1, current_hour: 0, current_minute: 0, months: [{ days: 30 }] }, over);

test('a second calendar mounted on the same widget still gets its day', () => {
  const { def, days } = load();
  const v = Object.create(def);
  mount(v, 'real', world({ mode: 'reallife', current_year: 2026, current_month: 10, current_day: 4 }));
  mount(v, 'world', world());
  assert.deepEqual([...days], ['real 2026-10-4-0', 'world 1523-1-1-0']);
});

test('a new date or hour redraws the sky on days with no events', () => {
  const { def, days } = load();
  const v = Object.create(def);
  mount(v, 'world', world());
  v.cal = world({ current_day: 2 });
  v._skyDay();
  v.cal = world({ current_day: 2, current_hour: 6 });
  v._skyDay();
  v._skyDay();
  assert.deepEqual([...days], ['world 1523-1-1-0', 'world 1523-1-2-0', 'world 1523-1-2-6']);
});

test('a preview shows the chosen day, without today\'s weather, then comes back', () => {
  const { def, days } = load();
  const v = Object.create(def);
  v.canAuthorDmOnly = true;
  mount(v, 'world', world({ weather: { preset_id: 'rain' } }));
  v.previewSky(1523, 1, 14);
  v.endSkyPreview();
  assert.deepEqual([...days], ['world 1523-1-1-0 rain', 'world 1523-1-14-0', 'world 1523-1-1-0 rain']);
  assert.equal(v.cal.current_day, 1, 'the campaign date never moves');
});

test('a preview of a day with something in its sky opens at the hour it shows', () => {
  const { def, days, sandbox } = load();
  sandbox.window.SkyEvents = sandbox.SkyEvents = { bestHour: (cal, evs) => (evs.length ? 18 : null) };
  const v = Object.create(def);
  v.canAuthorDmOnly = true;
  mount(v, 'cal-a', world({ current_hour: 9, hours_per_day: 20, minutes_per_hour: 60 }));
  v.eventsByMonth['1523_1'] = [{ id: 'e', year: 1523, month: 1, day: 4 }];
  v.previewSky(1523, 1, 4);
  assert.equal(days[days.length - 1], 'cal-a 1523-1-4-15');
  assert.equal(v.cal.current_hour, 9, 'the campaign\'s own hour stays');
});

test('only viewers with DM access can preview', () => {
  const { def, days } = load();
  const v = Object.create(def);
  v.canAuthorDmOnly = false;
  mount(v, 'world', world());
  v.previewSky(1523, 1, 14);
  assert.deepEqual([...days], ['world 1523-1-1-0']);
});

// The sky's scripts load where a sky is shown, after the calendar is up.
function late({ folded = false } = {}) {
  const defs = {}, days = [], asked = [];
  let arrive;
  const sandbox = {
    module: { exports: {} }, console, Promise, URLSearchParams, Intl,
    window: {
      location: { search: '' },
      localStorage: { getItem: (k) => (k === 'chronicle.calendar.sky' && folded ? 'folded' : null) },
      sessionStorage: { getItem: () => null },
    },
    Chronicle: {
      register(name, def) { defs[name] = def; },
      apiFetch: () => Promise.resolve({ ok: true, json: () => Promise.resolve([]) }),
      widgetReady: (name) => { asked.push(name); return new Promise((r) => { arrive = r; }); },
    },
  };
  sandbox.window.Chronicle = sandbox.Chronicle;
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  function Dock(o) { this.o = o; }
  Dock.prototype = { S: { layout: true }, destroy() {}, setDay(cal) { days.push(this.o.calendarId + ' ' + cal.current_day); } };
  const put = (v, calendarId, cal) => {
    const classes = new Set(), style = {};
    const wrap = { hidden: true, clientWidth: 1000, style: { setProperty: (k, x) => { style[k] = x; } }, classList: { add: (c) => classes.add(c), remove: (c) => classes.delete(c) }, querySelector: () => null };
    const parts = { '#cal5-skywrap': wrap, '#cal5-skybtn': { hidden: true } };
    Object.assign(v, {
      el: { querySelector: (s) => parts[s] || null, querySelectorAll: () => [] },
      calEl: { nextElementSibling: null, isConnected: true }, calendarId, campaignId: 'c1', cal,
      eventsByMonth: { [cal.current_year + '_' + cal.current_month]: [] },
      _announce() {}, _dateLabel: () => '',
    });
    v._dockSky();
    return { wrap, classes, style };
  };
  return { v: Object.create(defs.calendar_view), put, days, asked, arrive: (ok = true) => { if (ok) sandbox.SkyPane = sandbox.window.SkyPane = { Dock }; arrive(); return new Promise((r) => setTimeout(r, 0)); } };
}

test('the calendar keeps the sky\'s room while its scripts load, then gives it the day', async () => {
  const e = late(), m = e.put(e.v, 'world', world());
  assert.deepEqual(e.asked, ['sky-pane']);
  assert.ok(!m.wrap.hidden && m.classes.has('open'), 'the room is there at once');
  assert.equal(m.style['--skyH'], '140px');
  assert.equal(e.days.length, 0);
  await e.arrive();
  assert.deepEqual(e.days, ['world 1']);
});

test('a sky the viewer folded takes no room while it loads, and one that never arrives gives its room back', async () => {
  const f = late({ folded: true });
  assert.ok(!f.put(f.v, 'world', world()).classes.has('open'));
  const e = late(), m = e.put(e.v, 'world', world());
  await e.arrive(false);
  assert.ok(m.wrap.hidden && !m.classes.has('open'));
});

test('a calendar closed before its sky arrived is not given one', async () => {
  const e = late();
  e.put(e.v, 'world', world());
  e.v.calEl.isConnected = false;
  await e.arrive();
  assert.equal(e.days.length, 0);
});
