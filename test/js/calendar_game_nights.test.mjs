// calendar_game_nights.test.mjs — pins how calendar_view.js shows game
// nights and takes answers: silence reads as "no answer yet" (never a no),
// each night of a series answers for its own date, stored text is escaped,
// only the organiser or owner gets the "count me" switch, a world calendar
// places tonight's night on its own today, times read in the
// calendar's zone with the viewer's one press away, and a game-night link
// opens the right night.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import vm from 'node:vm';
import { escapeHtml } from './_escape.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const src = readFileSync(path.join(here, '..', '..', 'static', 'js', 'widgets', 'calendar_view.js'), 'utf8');

// o.zone is the browser's own zone; o.search the page's query string;
// o.nights(url) answers a nights read.
function load(o = {}) {
  const defs = {};
  const calls = [];
  const RealDTF = Intl.DateTimeFormat;
  const sandbox = {
    module: { exports: {} },
    console,
    Promise,
    URLSearchParams,
    // A plain function, so `new Intl.DateTimeFormat(...)` still works.
    Intl: o.zone ? { DateTimeFormat: function (loc, opts) { return new RealDTF(loc, { timeZone: o.zone, ...(opts || {}) }); } } : Intl,
    window: { location: { search: o.search || '' } },
    document: o.document,
    Chronicle: { escapeHtml,
      gmTerm: () => 'GM',
      register(name, def) { defs[name] = def; },
      apiFetch(url, opts) {
        calls.push({ url, opts });
        const body = o.nights ? o.nights(url) : [];
        return Promise.resolve({ ok: true, json: () => Promise.resolve(body) });
      },
    },
  };
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  return { def: defs.calendar_view, calls, win: sandbox.window, Chronicle: sandbox.Chronicle, exp: sandbox.module.exports };
}

// A view with just enough state for the game-night methods; the DOM bits
// they touch after a save are stubbed out.
function view(def, nights) {
  const v = Object.create(def);
  const nullEl = { querySelector: () => null, classList: { contains: () => false }, dataset: {} };
  Object.assign(v, {
    campaignId: 'c1', cal: { mode: 'reallife', tracks_real_time: true }, view: { y: 2026, m: 10 },
    nightsByMonth: { '2026_10': nights }, eventsByMonth: {}, showNights: true, _gnNoteFor: null, _gnPages: {}, _gnChk: {},
    wingEl: nullEl, evpEl: nullEl,
    _announce() {}, _toast() {}, refreshWing() {}, _paintMonth() {},
  });
  return v;
}

function night(over) {
  return Object.assign({
    sessionId: 's1', name: 'The Ashen Road', date: '2026-10-08', time: '19:00', tz: '',
    recurring: false, organizerId: 'dm', organizerName: 'Kael', past: false,
    tally: { going: 1, maybe: 0, cant: 0, noAnswer: 2 },
    roster: [
      { userId: 'dm', name: 'Kael', answer: 'yes', note: '', excluded: false },
      { userId: 'p1', name: 'Bryn', answer: '', note: '', excluded: false },
      { userId: 'p2', name: '<img src=x>', answer: '', note: 'late <b>maybe</b>', excluded: false },
    ],
    mine: { userId: 'p1', name: 'Bryn', answer: '', note: '' },
    canExclude: false,
  }, over || {});
}

test('a game night sits on its day, ahead of the events', () => {
  const { def } = load();
  const v = view(def, [night()]);
  v.eventsOnDay = () => [{ id: 'e1', name: 'Harvest', icon: '●' }];
  const html = v._marksHTML(2026, 10, 8);
  assert.ok(html.indexOf('gnm') < html.indexOf('data-ev="e1"'), 'game night mark comes first');
  assert.match(html, /data-ev="gn:s1:2026-10-08"/);
  assert.equal(v._marksHTML(2026, 10, 9).indexOf('gnm'), -1);
});

test('silence is "no answer yet", never a no', () => {
  const { def } = load();
  const v = view(def, [night()]);
  const html = v._gnRsvpHTML(night(), false);
  assert.match(html, /1 going · 0 maybe · 2 no answer yet/);
  assert.doesNotMatch(html, /aria-pressed="true"/);
  const full = v._gnRsvpHTML(night(), true);
  assert.match(full, /No answer yet/);
  assert.match(full, /A missing answer is never counted as a no/);
});

test('the day card is brief; the page adds the roster, escaped', () => {
  const { def } = load();
  const v = view(def, [night()]);
  assert.doesNotMatch(v._gnRsvpHTML(night(), false), /class="roster"/);
  const full = v._gnRsvpHTML(night(), true);
  assert.match(full, /class="roster"/);
  assert.doesNotMatch(full, /<img src=x>/);
  assert.doesNotMatch(full, /<b>maybe<\/b>/);
  assert.match(full, /Bryn \(you\)/);
  assert.match(full, /Kael · running it/);
});

test('only the organiser or owner gets the count-me switch', () => {
  const { def } = load();
  const v = view(def, [night()]);
  assert.doesNotMatch(v._gnRsvpHTML(night(), true), /data-gn-count/);
  const mine = { userId: 'dm', name: 'Kael', answer: 'yes', note: '', excluded: true };
  const html = v._gnRsvpHTML(night({ mine, canExclude: true }), true);
  assert.match(html, /data-gn-count/);
  assert.match(html, /aria-checked="false"/);
  assert.match(html, /Are you playing\?/);
});

test('a public viewer with no seat sees only the count', () => {
  const { def } = load();
  const v = view(def, [night()]);
  const html = v._gnRsvpHTML(night({ mine: null }), true);
  assert.doesNotMatch(html, /data-ans/);
  assert.doesNotMatch(html, /class="roster"/);
});

test('answering saves the stored words and recounts at once', async () => {
  const { def, calls } = load();
  const n = night();
  const v = view(def, [n]);
  v._gnSave('gn:s1:2026-10-08', { answer: 'maybe' });
  assert.equal(n.mine.answer, 'maybe');
  assert.deepEqual({ ...n.tally }, { going: 1, maybe: 1, cant: 0, noAnswer: 1 });
  assert.equal(calls[0].url, '/campaigns/c1/sessions/s1/rsvp');
  assert.equal(calls[0].opts.method, 'POST');
  assert.equal(calls[0].opts.body.status, 'tentative');
  assert.equal('occurrenceDate' in calls[0].opts.body, false, 'a one-off night answers the session itself');
});

test('a night of a series answers for its own date', () => {
  const { def, calls } = load();
  const n = night({ recurring: true, date: '2026-10-15' });
  const v = view(def, [n]);
  v._gnSave('gn:s1:2026-10-15', { answer: 'no' });
  assert.equal(calls[0].opts.body.status, 'declined');
  assert.equal(calls[0].opts.body.occurrenceDate, '2026-10-15');
});

test('clearing a note sends null, keeping the answer', () => {
  const { def, calls } = load();
  const n = night({ mine: { userId: 'p1', name: 'Bryn', answer: 'yes', note: 'late' } });
  const v = view(def, [n]);
  v._gnSave('gn:s1:2026-10-08', { note: '' });
  assert.equal(calls[0].opts.body.status, 'accepted');
  assert.equal(calls[0].opts.body.note, null);
});

test('no note is sent before there is an answer', () => {
  const { def, calls } = load();
  const v = view(def, [night()]);
  v._gnSave('gn:s1:2026-10-08', { note: 'hi' });
  assert.equal(calls.length, 0);
});

test('a time set in a zone carries its label', () => {
  const { def } = load();
  const v = view(def, []);
  assert.equal(v._gnTime(night({ time: '' })), '');
  assert.equal(v._gnTime(night()), '7pm');
  assert.match(v._gnTime(night({ tz: 'America/Chicago' })), /^7pm (CDT|GMT-5)$/);
});

// Harptos-like: twelve 30-day months, its today 1492-5-8. The real today
// in these tests is 2026-10-08.
const REAL_TODAY = Date.UTC(2026, 9, 8, 12);
function harptos(over) {
  return Object.assign({
    mode: 'fantasy', months: Array.from({ length: 12 }, (_, i) => ({ name: 'M' + (i + 1), days: 30 })),
    current_year: 1492, current_month: 5, current_day: 8,
  }, over || {});
}

function anchoredView(def, Chronicle, nights, over) {
  const v = view(def, []);
  v.cal = harptos(over);
  v._anchor = Chronicle.calendarRealAnchor(v.cal, REAL_TODAY);
  v.view = { y: 1492, m: 5 };
  v.nightsByMonth = { '1492_5': nights };
  return v;
}

test('a world calendar places a night beside its own today', () => {
  const { def, Chronicle } = load();
  const v = anchoredView(def, Chronicle, [night()]);
  assert.equal(v._realIso(1492, 5, 8), '2026-10-08');
  assert.equal(v._realIso(1492, 6, 1), '2026-10-31');
  assert.equal(v._todayIso(), '2026-10-08');
  assert.equal(v.nightsOnDay(1492, 5, 8).length, 1);
  assert.equal(v.nightsOnDay(1492, 5, 9).length, 0);
  assert.match(v._gnBoxHTML(night()), /Real date: Thu Oct 8 · 7pm/);
});

test('moving the world’s date moves tonight’s night with it', () => {
  const { def, Chronicle } = load();
  // The story jumped ahead to 1492-7-20; tonight is still 2026-10-08.
  const v = anchoredView(def, Chronicle, [], { current_month: 7, current_day: 20 });
  assert.equal(v._realIso(1492, 7, 20), '2026-10-08');
  assert.equal(v._realIso(1492, 7, 27), '2026-10-15');
  assert.equal(v._realIso(1492, 5, 8), '2026-07-28');
});

test('a world calendar with no date, or a real-world one, has no anchor', () => {
  const { Chronicle } = load();
  assert.equal(Chronicle.calendarRealAnchor(harptos({ current_day: 0 }), REAL_TODAY), null);
  assert.equal(Chronicle.calendarRealAnchor({ mode: 'reallife', tracks_real_time: true }, REAL_TODAY), null);
  const { def } = load();
  const v = view(def, [night()]);
  v.cal = harptos();
  v._anchor = null;
  assert.equal(v._realIso(1492, 5, 8), '');
});

test('a world month asks for the real days it covers', async () => {
  const { def, calls, Chronicle } = load();
  const v = anchoredView(def, Chronicle, []);
  v.nightsByMonth = {};
  await v.fetchNights(1492, 5);
  assert.equal(calls.length, 1);
  assert.match(calls[0].url, /from=2026-10-01&to=2026-10-30$/);
});

test('times read in the calendar zone, with your own one press away', () => {
  const { def } = load({ zone: 'America/Los_Angeles' });
  const v = view(def, []);
  v.calZone = 'America/Chicago';
  const n = night({ tz: 'America/Chicago' });
  assert.equal(v._gnTime(n), '7pm CDT');
  assert.match(v._gnZoneHTML(n), /The calendar’s time/);
  assert.match(v._gnZoneHTML(n), /Show in my time \(PDT\)/);
  v._gnSetZoneMode('mine');
  assert.equal(v._gnTime(n), '5pm PDT');
  assert.match(v._gnZoneHTML(n), /Your time.*Show the calendar’s time/);
  // A night set with no zone of its own is read in the calendar's.
  assert.equal(v._gnTime(night({ tz: '' })), '5pm PDT');
});

test('no switch when your zone reads the same as the calendar', () => {
  const { def } = load({ zone: 'America/Chicago' });
  const v = view(def, []);
  v.calZone = 'America/Chicago';
  assert.equal(v._gnZoneHTML(night({ tz: 'America/Chicago' })), '');
});

test('a night that falls on another day in your zone says which', () => {
  const { def } = load({ zone: 'Europe/Berlin' });
  const v = view(def, []);
  v.calZone = 'America/Chicago';
  v._gnZoneMode = 'mine';
  assert.match(v._gnTime(night({ tz: 'America/Chicago' })), /^Fri 2am /);
});

test('a game-night link opens its night; without a night and day, the calendar stays as it is', () => {
  const cases = [
    ['?night=s1&date=2026-10-08', { sessionId: 's1', date: '2026-10-08' }],
    ['?night=next', null],
    ['?night=s1&date=soon', null],
    ['', null],
  ];
  for (const [search, want] of cases) {
    const { def } = load({ search });
    const v = view(def, []);
    assert.deepEqual(v._linkTarget() && { ...v._linkTarget() }, want, search);
  }
  const { def } = load({ search: '?night=s1&date=2026-10-08' });
  const v = view(def, []);
  v.showNights = false;
  assert.equal(v._linkTarget(), null, 'a viewer shown no nights is not jumped anywhere');
});

// Who's free: a week as the availability overlay sends it, for the
// Director (with names and lanes).
function overlay(over) {
  const days = Array.from({ length: 7 }, (_, i) => ({
    date: '2026-10-' + String(5 + i).padStart(2, '0'),
    hours: Array.from({ length: 24 }, (_, h) => ({ free: 0 })),
  }));
  // Thu Oct 8 (day 3): everyone 19-22, Jack all day, Julie 18-22.
  const lanes = {
    jack: [{ day: 3, start: 0, end: 1440 }],
    julie: [{ day: 3, start: 1080, end: 1320 }],
    bryn: [{ day: 3, start: 1140, end: 1380 }],
  };
  for (let h = 0; h < 24; h++) {
    let n = 1; // Jack
    if (h >= 18 && h < 22) n++;
    if (h >= 19 && h < 23) n++;
    days[3].hours[h].free = n;
  }
  return Object.assign({
    weekStart: '2026-10-05', totalMembers: 4, includeDetail: true, days,
    members: [
      { userId: 'jack', name: 'Jack', hasAnswered: true, lanes: lanes.jack },
      { userId: 'julie', name: 'Julie', hasAnswered: true, lanes: lanes.julie },
      { userId: 'bryn', name: 'Bryn', hasAnswered: true, lanes: lanes.bryn },
      { userId: 'dee', name: 'Dee', hasAnswered: false, lanes: [] },
    ],
  }, over || {});
}

function freeView(def, ov) {
  const v = view(def, []);
  v.cal = { mode: 'reallife', tracks_real_time: true, current_year: 2026, current_month: 10, current_day: 3, months: Array.from({ length: 12 }, (_, i) => ({ name: 'M' + (i + 1), days: 31 })) };
  v.freeCan = true; v.freeDirector = true; v.showFree = true; v.role = 3;
  v.freeByDate = {}; v._freeWeeks = {};
  if (ov) v._fileFreeWeek(ov);
  return v;
}

test('each day draws one line per player, green where they are free', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  const html = v._freeCellHTML(2026, 10, 8);
  assert.equal((html.match(/class="ln"/g) || []).length, 4);
  assert.match(html, /left:0\.00%;width:100\.00%/, 'Jack is free all day');
  assert.match(html, /left:75\.00%;width:16\.67%/, 'Julie is free 6pm to 10pm');
  v.showFree = false;
  assert.equal(v._freeCellHTML(2026, 10, 8), '', 'nothing drawn with the switch off');
});

test('the band marks only the hours when everyone is free', () => {
  const { def } = load();
  const ov = overlay({ totalMembers: 3, members: overlay().members.slice(0, 3) });
  const v = freeView(def, ov);
  const html = v._freeCellHTML(2026, 10, 8);
  assert.match(html, /class="fband" style="left:79\.17%;width:12\.50%"/, '7pm to 10pm');
  assert.doesNotMatch(v._freeCellHTML(2026, 10, 9), /class="fband"/);
});

test('a player who never painted hours does not hide the band', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  assert.match(v._freeCellHTML(2026, 10, 8), /class="fband" style="left:79\.17%;width:12\.50%"/, 'Dee has not answered');
});

test('hovering names each player and their hours', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  const html = v._freeGlanceHTML('2026-10-08');
  assert.match(html, /Jack<\/span><span>free all day/);
  assert.match(html, /Julie<\/span><span>6pm to 10pm/);
  assert.match(html, /Dee<\/span><span>hasn’t painted hours yet/);
});

test('a player sees counts, never names', () => {
  const { def } = load();
  const ov = overlay({ includeDetail: false, members: [] });
  const v = freeView(def, ov);
  v.freeDirector = false; v.showFree = false; v.role = 1;
  assert.equal(v._freeCellHTML(2026, 10, 8), '');
  const wing = v._freeWingHTML({ y: 2026, m: 10, d: 8 });
  assert.match(wing, /3 of 4 free 7pm to 10pm/);
  assert.doesNotMatch(wing, /Julie|class="flines"/);
  assert.match(wing, /<button type="button" class="lnk" data-pl-mine>Change my usual hours/, 'opens My hours in the calendar');
  assert.doesNotMatch(wing, /href="[^"]*\/availability/, 'never leaves the calendar');
  assert.doesNotMatch(wing, /Plan a game night/);
});

test('Best times picks the strongest three-hour slot, with who is missing', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  const best = v.bestTimes(2026, 10);
  assert.equal(best.length, 1);
  assert.equal(best[0].iso, '2026-10-08');
  assert.deepEqual({ ...best[0].w }, { start: 19, end: 22, free: 3 });
  const html = v._fvDirectorHTML(2026, 10, 'October');
  assert.match(html, /Best times in October/);
  assert.match(html, /Thu Oct 8<\/b>, 7pm to 10pm/);
  assert.match(html, /3 of 4 free · Dee hasn’t painted hours/);
  assert.match(html, /data-best-plan="2026-10-08" data-plan-at="19"/, 'Plan it plans inside the calendar');
});

// A month of free hours filed straight into the view: who is free on each
// date, as [start hour, end hour] per player.
function fileMonth(v, byDate) {
  const people = ['ana', 'bo', 'cy'];
  Object.keys(byDate).forEach((iso) => {
    const hours = Array(24).fill(0);
    const members = people.map((id) => {
      const r = byDate[iso][id];
      if (r) for (let h = r[0]; h < r[1]; h++) hours[h]++;
      return { userId: id, name: id[0].toUpperCase() + id.slice(1), answered: true, segs: r ? [[r[0] * 60, r[1] * 60, false]] : [] };
    });
    v.freeByDate[iso] = { total: 3, detail: true, hours, members };
  });
}

test('Best times counts a window only up to a game night’s length', () => {
  const { def } = load();
  const v = freeView(def);
  const eve = [18, 22], day = [9, 17];
  // Mon Oct 5: everyone free all working day. Sat Oct 10 and 17: everyone
  // free for the evening, every week. The long Monday must not win on length alone.
  fileMonth(v, {
    '2026-10-05': { ana: day, bo: day, cy: day },
    '2026-10-12': { ana: day, bo: day },
    '2026-10-10': { ana: eve, bo: eve, cy: eve },
    '2026-10-17': { ana: eve, bo: eve, cy: eve },
  });
  const best = JSON.parse(JSON.stringify(v.bestTimes(2026, 10).map((b) => b.iso)));
  assert.deepEqual(best, ['2026-10-10', '2026-10-17', '2026-10-05'], 'the every-week Saturdays outrank one long Monday');
});

test('a weekday that is best overall says who it loses on which dates', () => {
  const { def } = load();
  const v = freeView(def);
  const eve = [18, 22];
  // Saturdays: Cy plays every other week. Thursdays: everyone, once.
  fileMonth(v, {
    '2026-10-10': { ana: eve, bo: eve, cy: eve },
    '2026-10-17': { ana: eve, bo: eve },
    '2026-10-24': { ana: eve, bo: eve, cy: eve },
    '2026-10-31': { ana: eve, bo: eve },
    '2026-10-08': { ana: eve, bo: eve, cy: eve },
  });
  const wk = v.bestWeekday(2026, 10);
  assert.equal(wk.weekday, 'Saturday');
  assert.deepEqual(JSON.parse(JSON.stringify(wk.away)), [{ name: 'Cy', dates: ['Oct 17', 'Oct 31'] }]);
  v._freeRoster = () => [{ userId: 'ana', name: 'Ana', answered: true }];
  assert.match(v._fvDirectorHTML(2026, 10, 'October'), /<b>Saturdays<\/b> are best overall, 6pm to 10pm\. Cy is away Oct 17 and Oct 31\./);
});

test('a run marked as a best time keeps its own colour in the lines', () => {
  const { def } = load();
  const ov = overlay();
  ov.members[1].lanes = [{ day: 3, start: 1080, end: 1200, state: 'available' }, { day: 3, start: 1200, end: 1320, state: 'preferred' }];
  const v = freeView(def, ov);
  const html = v._freeCellHTML(2026, 10, 8);
  assert.match(html, /<b class="p" style="left:83\.33%;width:8\.33%">/);
  assert.match(v._freeGlanceHTML('2026-10-08'), /Julie<\/span><span>6pm to 8pm, 8pm to 10pm \(best\)/);
});

test('the Director plans a game night inside the day’s card', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  v.calZone = 'America/Chicago';
  let wing = v._freeWingHTML({ y: 2026, m: 10, d: 8 });
  assert.match(wing, /<button type="button" class="btn sm" data-plan="2026-10-08" data-plan-at="19">.*Plan a game night at 7pm/);
  v._planFor = { iso: '2026-10-08', start: 19 };
  assert.doesNotMatch(v._freeWingHTML({ y: 2026, m: 10, d: 8 }), /data-plan=/, 'while planning, Who’s free drops its button');
  wing = v._planSlotHTML({ y: 2026, m: 10, d: 8 });
  assert.match(wing, /<form class="gnplan" data-plan-form="2026-10-08">/);
  assert.match(wing, /Starts \(CDT\)<\/span><input type="time" name="time" value="19:00"/);
  assert.match(wing, /<button type="button" class="lnk" data-plan-more>More options<\/button>/, 'More options opens the game night editor');
  assert.doesNotMatch(wing, /\/sessions\?plan_date/, 'never the Sessions page');
  assert.deepEqual({ ...v._planFields('2026-10-08', { name: ' Night one ', time: '19:30', repeat: 'weekly' }) }, {
    name: 'Night one', scheduled_date: '2026-10-08', scheduled_time: '19:30', scheduled_tz: 'America/Chicago',
    is_recurring: '1', recurrence_type: 'weekly',
  });
  assert.equal(v._planFields('2026-10-08', { name: 'x', time: '19:00', repeat: '' }).is_recurring, undefined);
});

test('any day from today on has its own plan-a-game-night icon, whoever is free', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  const day = { y: 2026, m: 10, d: 20 };
  assert.match(v._planIconHTML(day), /data-plan-icon="2026-10-20"[^>]*aria-label="Plan a game night on this day"/);
  assert.equal(v._planIconHTML({ y: 2026, m: 10, d: 1 }), '', 'not on a past day');
  v.role = 1;
  assert.equal(v._planIconHTML(day), '', 'players don’t plan nights');
  v.role = 3;
  assert.equal(v._planStartFor('2026-12-01'), 19, 'with nothing known, planning starts at 7pm');
});

test('a time fewer people are free is warned about, never refused', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  const hours = Array.from({ length: 24 }, (_, h) => (h >= 18 && h < 21 ? 3 : h === 21 ? 1 : 0));
  v.freeByDate = { '2026-10-20': { total: 3, hours } };
  assert.equal(v._freeWarn('2026-10-20', '19:00'), '', 'everyone free: no warning');
  assert.equal(v._freeWarn('2026-10-20', '21:30'), 'Only 1 of 3 are free at 9:30pm. You can still plan it.');
  assert.equal(v._freeWarn('2026-10-20', '08:00'), 'Nobody has said they’re free at 8am. You can still plan it.');
  assert.equal(v._freeWarn('2026-11-02', '21:00'), '', 'no Who’s free data: nothing to warn about');
  v._planFor = { iso: '2026-10-20', start: 21 };
  assert.match(v._planSlotHTML({ y: 2026, m: 10, d: 20 }), /<p class="gpwarn" role="status">Only 1 of 3 are free at 9pm\. You can still plan it\.<\/p>/);
});

test('the Director’s warning names who isn’t free, and who hasn’t said', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  const hours = Array.from({ length: 24 }, (_, h) => (h >= 18 && h < 21 ? 2 : h === 21 ? 1 : 0));
  const mem = (name, segs, extra) => Object.assign({ userId: name, name, answered: true, off: false, segs }, extra);
  v.freeByDate = { '2026-10-20': { total: 4, hours, detail: true, members: [
    mem('Ana', [[1080, 1380, false]]),
    mem('Bo', [[1080, 1260, false]]),
    mem('Cy', [[1080, 1380, false]], { off: true }),
    mem('Dee', [], { answered: false }),
  ] } };
  assert.equal(v._freeWarn('2026-10-20', '21:30'), 'Bo and Cy aren’t free at 9:30pm, and Dee hasn’t given hours. You can still plan it.');
  assert.equal(v._freeWarn('2026-10-20', '19:00'), 'Cy isn’t free at 7pm, and Dee hasn’t given hours. You can still plan it.');
  v.freeByDate['2026-10-20'].members = ['A', 'B', 'C', 'D', 'E', 'F'].map((n) => mem(n, []));
  v.freeByDate['2026-10-20'].total = 7;
  assert.match(v._freeWarn('2026-10-20', '19:00'), /^A, B, C and 3 more aren’t free at 7pm\./);
});

test('dragging a night: a whole series moves by the days it was dragged', () => {
  const { def } = load();
  const v = view(def, []);
  assert.equal(v._isoDays('2026-12-24', '2026-12-26'), 2);
  assert.equal(v._isoDays('2026-12-31', '2027-01-02'), 2);
  assert.equal(v._isoShift('2026-12-10', 2), '2026-12-12');
  assert.equal(v._isoShift('2026-03-30', -31), '2026-02-27');
});

test('a dropped night saves the right way: one night, the series, or a one-off', async () => {
  const series = night({ recurring: true, recurrenceType: 'weekly', seriesDate: '2026-10-01', date: '2026-10-08', tz: 'America/Chicago' });
  const run = async (n, how, time) => {
    const { def, calls } = load();
    const v = view(def, [n]);
    Object.assign(v, { closePop() {}, say() {}, reloadNights() { return Promise.resolve(); }, _todayIso: () => '2026-10-01' });
    const els = [];
    const form = { dataset: { sid: 's1', from: '2026-10-08', to: '2026-10-10' }, elements: { time: { value: time } },
      querySelector: () => ({}), querySelectorAll: () => els };
    v._gnMoveSave(form, how);
    await new Promise((r) => setTimeout(r, 0));
    return calls.at(-1);
  };
  let c = await run(series, 'one', '18:30');
  assert.equal(c.url, '/campaigns/c1/sessions/s1/move-night');
  assert.deepEqual({ ...c.opts.body }, { occurrenceDate: '2026-10-08', date: '2026-10-10', time: '18:30' });
  c = await run(series, 'all', '19:00');
  assert.equal(c.opts.method, 'PUT');
  assert.deepEqual({ ...c.opts.body }, { scheduled_date: '2026-10-03' }, 'the series start moves by the same two days; an unchanged time is not sent');
  c = await run(night(), 'all', '20:00');
  assert.deepEqual({ ...c.opts.body }, { scheduled_date: '2026-10-10', scheduled_time: '20:00' });
});

test('a night typed onto a day that has passed is refused before anything is sent', () => {
  const { def, calls } = load();
  const v = view(def, [night()]);
  v._todayIso = () => '2026-10-12';
  const err = { hidden: true, textContent: '' };
  const form = { dataset: { sid: 's1', from: '2026-10-08', to: '2026-10-10' }, elements: { time: { value: '19:00' } },
    querySelector: () => err, querySelectorAll: () => [] };
  v._gnMoveSave(form, 'all');
  assert.equal(calls.length, 0);
  assert.equal(err.hidden, false);
  assert.equal(err.textContent, 'Pick today or a later day.');
});

test('a night lands on any day from today on, but not on a day the same game night already meets', () => {
  const { def } = load();
  const series = night({ sessionId: 's1', recurring: true, recurrenceType: 'weekly', date: '2026-10-15' });
  const other = night({ sessionId: 's2', date: '2026-10-16' });
  const v = view(def, [series, other]);
  v._todayIso = () => '2026-10-10';
  assert.equal(v._gnCanDropOn('2026_10_12', series), true);
  assert.equal(v._gnCanDropOn('2026_10_09', series), false, 'a day that has passed');
  assert.equal(v._gnCanDropOn('2026_10_15', series), false, 'the series already meets that day');
  assert.equal(v._gnCanDropOn('2026_10_16', series), true, 'another game night on the day is fine');
});

test('the button that moves a whole series names how often it repeats', () => {
  const { def } = load();
  const v = view(def, []);
  const label = (recurrenceType, recurrenceInterval) => v._gnEveryLabel({ recurrenceType, recurrenceInterval });
  assert.equal(label('weekly'), 'Every week');
  assert.equal(label('biweekly'), 'Every 2 weeks');
  assert.equal(label('monthly'), 'Every month');
  assert.equal(label('custom', 3), 'Every 3 weeks');
  assert.equal(label('custom', 1), 'Every week');
  assert.equal(label(undefined), 'Whole series');
});

test('a night’s box offers "Move this night" to whoever can move it, and the card then asks for the day', () => {
  const { def } = load();
  const n = night({ recurring: true, recurrenceType: 'weekly', date: '2026-10-15' });
  const v = view(def, [n]);
  v.role = 3;
  assert.match(v._gnBoxHTML(n), /<button type="button" class="lnk" data-gn-move>Move this night<\/button>/);
  assert.doesNotMatch(v._gnBoxHTML(Object.assign({}, n, { past: true })), /data-gn-move/, 'not on a night that has passed');
  v.role = 1;
  assert.doesNotMatch(v._gnBoxHTML(n), /data-gn-move/, 'players don’t move nights');
  v.role = 3;
  v._todayIso = () => '2026-10-10';
  v.popEl = { innerHTML: '', querySelector: () => null };
  v._updateScrim = () => {};
  v.calEl = {};
  // growOpen positions the card, which needs a real page; only the markup is checked here.
  try { v._gnMoveOpen(n, {}, true); } catch (e) { /* positioning */ }
  const html = v.popEl.innerHTML;
  assert.match(html, /<input type="date" name="date" value="2026-10-15" min="2026-10-10">/);
  assert.match(html, /data-gnmove="one" data-working-label="Moving…">This night only/);
});

test('Escape ends a drag without closing the day card, and teardown lets go mid-drag', () => {
  const listeners = [];
  const doc = {
    addEventListener(type, fn, capture) { listeners.push({ type, fn, capture: !!capture }); },
    removeEventListener(type, fn, capture) {
      const i = listeners.findIndex((l) => l.type === type && l.fn === fn && l.capture === !!capture);
      if (i >= 0) listeners.splice(i, 1);
    },
    elementFromPoint: () => null,
  };
  const { def } = load({ document: doc });
  const series = night({ sessionId: 's1', recurring: true, date: '2026-10-15' });
  const v = view(def, [series]);
  const stage = {};
  v.stageEl = { addEventListener(type, fn) { stage[type] = fn; }, contains: () => true };
  v.calEl = { appendChild() {} };
  v.role = 3;
  v._findNight = () => series;
  v._gnDragWire();
  const day = { classList: { contains: () => false, add() {}, remove() {} }, dataset: { key: '2026_10_15' } };
  const mk = { closest: (sel) => (sel === '.day[data-key]' ? day : null), dataset: { ev: 'x' } };
  const press = () => stage.pointerdown({ button: 0, clientX: 0, clientY: 0, target: { closest: (sel) => (sel === '.gndie .gnm' ? mk : null) } });
  press();
  assert.equal(listeners.filter((l) => l.type.startsWith('pointer')).length, 3, 'the drag listens on the document');
  const esc = listeners.findLast((l) => l.type === 'keydown' && l.capture);
  assert.ok(esc, 'Escape is caught before the card sees it');
  let stopped = false;
  esc.fn({ key: 'Escape', preventDefault() {}, stopImmediatePropagation() { stopped = true; } });
  assert.equal(stopped, true, 'the card’s own Escape handler never runs');
  assert.equal(listeners.filter((l) => l.type.startsWith('pointer')).length, 0);
  stopped = false;
  esc.fn({ key: 'Escape', preventDefault() {}, stopImmediatePropagation() { stopped = true; } });
  assert.equal(stopped, false, 'with no drag, Escape is left to the card');
  press();
  v._gnDragEnd();
  assert.equal(listeners.filter((l) => l.type.startsWith('pointer')).length, 0, 'teardown mid-drag removes them');
});

test('the Director’s Who’s free view lists the players, a reminder and the full planner', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  const html = v._fvDirectorHTML(2026, 10, 'October');
  assert.match(html, /Jack<\/span><span class="ok">Hours given/);
  assert.match(html, /Dee<\/span><span class="wait">No hours yet/);
  assert.match(html, /data-best-nudge><i class="fa-solid fa-bell"><\/i> Remind the 1 without hours/);
  assert.match(html, /<input type="checkbox" role="switch" data-fv-lines checked>/, 'the lines switch, on');
  assert.match(html, /data-fv-planner="team">.*Open the full planner/, 'the full planner, inside the calendar');
});

test('a player’s Who’s free view asks for their hours until they give them', () => {
  const { def } = load();
  const v = freeView(def, overlay({ includeDetail: false, members: [] }));
  v.freeDirector = false; v.role = 1;
  v.mine = { answered: false, blocks: [] };
  let html = v._fvPlayerHTML(2026, 10);
  assert.match(html, /You haven’t given your hours yet/);
  assert.match(html, /<button type="button" class="btn fvgo" data-fv-planner="mine">.*Give my hours/);
  v.mine = { answered: true, tz: 'America/Chicago', blocks: [{ dayOfWeek: 6, startMinute: 1080, endMinute: 1320 }] };
  html = v._fvPlayerHTML(2026, 10);
  assert.match(html, /Sat<\/span><span class="ln"><b style="left:75\.00%;width:16\.67%">/, 'Saturday 6pm to 10pm');
  assert.match(html, /Change my hours/);
  assert.match(html, /in America\/Chicago time/);
  assert.doesNotMatch(html, /Jack|Julie/, 'no names for players');
});

test('a player sees how many are free at each game night this month', () => {
  const { def } = load();
  const v = freeView(def, overlay({ includeDetail: false, members: [] }));
  v.freeDirector = false; v.role = 1; v.mine = { answered: true, blocks: [] };
  v.nightsByMonth = { '2026_10': [night({ date: '2026-10-08', time: '19:00' })] };
  const html = v._fvPlayerHTML(2026, 10);
  assert.match(html, /data-best-open="2026_10_8"/);
  assert.match(html, /3 of 4 free at 7pm/);
});

test('the month reads the weeks its days fall in, in the calendar zone', async () => {
  const { def, calls } = load();
  const v = freeView(def);
  v.calZone = 'America/Chicago';
  await v.fetchFreeMonth(2026, 10);
  const weeks = calls.map((c) => c.url.match(/week=([\d-]+)/)[1]);
  assert.deepEqual(weeks, ['2026-09-28', '2026-10-05', '2026-10-12', '2026-10-19', '2026-10-26']);
  assert.match(calls[0].url, /tz=America%2FChicago/);
  await v.fetchFreeMonth(2026, 10);
  assert.equal(calls.length, 5, 'a week is read once');
});

test('a week read that lands while the day card unfolds redraws it once open', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  let redraws = 0;
  v.refreshWing = () => { redraws++; };
  v.wingFor = '2026_10_8';
  v._pw = { state: 'opening' };
  v._refreshWingOnceOpen();
  assert.equal(redraws, 0, 'not while unfolding');
  assert.equal(v._wingStale, '2026_10_8', 'remembered for when it opens');
  v._pw.state = 'open';
  v._refreshWingOnceOpen();
  assert.equal(redraws, 1);
});

test('the full planner shows the week day by day, the month’s nights with who is coming, and Best times', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  v._plWeek = '2026-10-05';
  v.nightsByMonth = { '2026_10': [night({ date: '2026-10-08' })] };
  const html = v._plTeamHTML();
  assert.match(html, /Week of Oct 5 – Oct 11/);
  assert.match(html, /data-pl-day="2026_10_8"><b>Thu Oct 8<\/b>/);
  assert.match(html, /Julie<\/span><span class="ln"><b style="left:75\.00%;width:16\.67%">/);
  assert.match(html, /Game nights in M10/);
  assert.match(html, /1 going · 0 maybe · 0 can’t · 2 no answer/);
  assert.match(html, /<span class="plw y" title="Kael: going">Kael<\/span>/);
  assert.match(html, /Best times in M10/);
  assert.doesNotMatch(html, /Open the full planner/, 'the drawer does not link to itself');
});

test('painting your hours saves the every-week pattern', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  v.mine = { answered: true, tz: 'America/Chicago', blocks: [
    { dayOfWeek: 6, startMinute: 1080, endMinute: 1320, state: 'available', weekCadence: 0 },
  ] };
  v._plLoadGrid();
  assert.equal(v._plMode, 'week');
  assert.equal(v._plGrids[0][5][18], 'available', 'Saturday 6pm, Monday first');
  v._plGrids[0][0][19] = 'preferred'; v._plGrids[0][0][20] = 'preferred';
  assert.deepEqual(JSON.parse(JSON.stringify(v._plBlocks())), [
    { dayOfWeek: 1, startMinute: 1140, endMinute: 1260, state: 'preferred', weekCadence: 0 },
    { dayOfWeek: 6, startMinute: 1080, endMinute: 1320, state: 'available', weekCadence: 0 },
  ]);
  v._plPaint = true; v._plTool = 'available';
  const html = v._plMineHTML();
  assert.match(html, /data-g="0" data-c="5" data-h="18" data-st="available"/);
  assert.match(html, /data-pl-mode="week" aria-pressed="true">Same every week/);
  assert.doesNotMatch(html, /href="[^"]*\/availability/, 'alternating weeks are painted here, not on another page');
});

test('alternating weeks paint two weeks, named by date, and save each as its own week', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  v.mine = { answered: true, tz: 'America/Chicago', blocks: [
    { dayOfWeek: 6, startMinute: 1080, endMinute: 1320, state: 'available', weekCadence: 0 },
    { dayOfWeek: 2, startMinute: 600, endMinute: 720, state: 'preferred', weekCadence: 1 },
  ] };
  v._plLoadGrid();
  assert.equal(v._plMode, 'alt', 'a member with alternating hours opens on them');
  assert.equal(v._plGrids[1][5][18], 'available', 'every-week Saturday holds on week one');
  assert.equal(v._plGrids[2][5][18], 'available', 'and on week two');
  assert.equal(v._plGrids[1][1][10], 'preferred', 'the alternating Tuesday is on week one only');
  assert.equal(v._plGrids[2][1][10], '');
  const blocks = JSON.parse(JSON.stringify(v._plBlocks()));
  assert.ok(blocks.every((b) => b.weekCadence === 1 || b.weekCadence === 2), 'only the two weeks are saved');
  assert.equal(blocks.filter((b) => b.dayOfWeek === 6).length, 2);
  // 2026-10-04 is a Sunday 2961 weeks after 1970-01-04, an odd week: the
  // server's WeekCadenceFor calls it week two (2), so Oct 11 is week one.
  v.cal.current_year = 2026; v.cal.current_month = 10; v.cal.current_day = 7;
  v._plPaint = true;
  const html = v._plMineHTML();
  assert.match(html, /Week of Sun Oct 4 and every other week after<\/h5><div class="plgrid" role="grid" aria-label="[^"]*"><div class="plgh" aria-hidden="true">(?:<span>[^<]*<\/span>)*<\/div><div class="plrow" role="row"><span class="nm">Sun<\/span><span class="plcells"><button type="button" class="plc" role="gridcell" data-g="2"/, 'the sooner week first, holding week two');
  assert.match(html, /Week of Sun Oct 11 and every other week after[\s\S]*data-g="1"/);
  assert.match(html, /<div class="plrow" role="row"><span class="nm">Sun<\/span>/, 'an alternating week starts on Sunday');
  assert.match(html, /data-g="2"/);
});

test('switching to alternating weeks starts both weeks from the usual hours', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  v.mine = { answered: true, tz: 'UTC', blocks: [{ dayOfWeek: 1, startMinute: 1140, endMinute: 1200, state: 'available', weekCadence: 0 }] };
  v._plLoadGrid();
  v.refreshPlanner = () => {};
  v._plSetMode('alt');
  assert.equal(v._plGrids[1][0][19], 'available');
  assert.equal(v._plGrids[2][0][19], 'available');
  assert.equal(v._plDirty, true);
  v._plGrids[2][0][19] = '';
  assert.deepEqual(JSON.parse(JSON.stringify(v._plBlocks())), [{ dayOfWeek: 1, startMinute: 1140, endMinute: 1200, state: 'available', weekCadence: 1 }]);
  v._plSetMode('week');
  assert.deepEqual(JSON.parse(JSON.stringify(v._plBlocks())), [{ dayOfWeek: 1, startMinute: 1140, endMinute: 1200, state: 'available', weekCadence: 0 }]);
});

test('one week a month off paints the usual week and saves it with the week the member is away', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  v.mine = { answered: true, tz: 'UTC', blocks: [{ dayOfWeek: 5, startMinute: 1080, endMinute: 1320, state: 'available', weekCadence: 0 }],
    skipWeeks: [{ cadence: 12, from: '2026-11-08', to: '2026-11-14' }, { cadence: 15, from: '2026-10-25', to: '2026-10-31' }] };
  v._plLoadGrid();
  v.refreshPlanner = () => {};
  v._plSetMode('month');
  assert.equal(v._plDirty, true);
  assert.deepEqual(JSON.parse(JSON.stringify(v._plBlocks())), [{ dayOfWeek: 5, startMinute: 1080, endMinute: 1320, state: 'available', weekCadence: 12 }], 'the 2nd week by default');
  v._plPaint = true;
  let html = v._plMineHTML();
  assert.match(html, /data-pl-mode="month" aria-pressed="true">One week a month off/);
  assert.match(html, /data-pl-skip="12" aria-pressed="true">2nd/);
  assert.match(html, /Next week off: Sun Nov 8 to Sat Nov 14\./);
  assert.match(html, /every week except the 2nd week \(the 8th to the 14th\) of each month/);
  v._plClick({ target: { closest: (sel) => sel === '[data-pl-skip]' ? { dataset: { plSkip: '15' } } : null } });
  assert.equal(v._plSkip, 15);
  assert.equal(v._plBlocks()[0].weekCadence, 15);
  assert.match(v._plMineHTML(), /Next week off: Sun Oct 25 to Sat Oct 31\./);
  v._plSetMode('week');
  assert.equal(v._plBlocks()[0].weekCadence, 0, 'back to every week, the same hours');
});

test('a member with a week a month off opens on it, and the quick view says so', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  v.mine = { answered: true, tz: 'UTC', blocks: [{ dayOfWeek: 5, startMinute: 1080, endMinute: 1320, state: 'available', weekCadence: 13 }] };
  v._plLoadGrid();
  assert.equal(v._plMode, 'month');
  assert.equal(v._plSkip, 13);
  assert.equal(v._plGrids[0][4][18], 'available', 'Friday 6pm, Monday first');
  assert.match(v._mineWeekHTML(v.mine), /Repeats every week except the 3rd week \(the 15th to the 21st\) of each month, in UTC time\./);
});

test('a day’s card shows the viewer’s own hours that day and changes just that day', async () => {
  const { def, calls } = load();
  const v = freeView(def, overlay({ includeDetail: false, members: [] }));
  v.freeDirector = false; v.role = 1;
  v.mine = { answered: true, tz: 'America/Chicago', blocks: [] };
  v.myDays = [{ id: 'x', onDate: '2026-10-09', startMinute: 0, endMinute: 1440, state: 'unavailable' }, { id: 'y', onDate: '2026-10-10', startMinute: 1200, endMinute: 1380, state: 'available' }];
  assert.match(v._myDayHTML('2026-10-08'), /This day: <b>Your usual hours/);
  assert.match(v._myDayHTML('2026-10-09'), /You can’t play/);
  assert.match(v._myDayHTML('2026-10-10'), /8pm to 11pm/);
  v._myDayFor = '2026-10-10';
  v._myDayForm = { mode: 'diff', start: 1200, end: 1380 };
  const form = v._myDayHTML('2026-10-10');
  assert.match(form, /<form class="myday edit" data-myday="2026-10-10">/, 'a form, so the card holds open');
  assert.match(form, /data-myday-from value="20:00"[\s\S]*data-myday-to value="23:00"/);
  assert.match(form, /In America\/Chicago time/);
});


test('a recap with formatting is never edited as plain text in the calendar', () => {
  const { def } = load();
  const v = view(def, [night()]);
  v.role = 2;
  v._gnPages = {
    'plain|2026-10-08': { recap: 'The vault opened.', recapHtml: '<p>The vault opened.</p>', links: [] },
    'rich|2026-10-08': { recap: 'The vault opened.', recapHtml: '<p>The <strong>vault</strong> opened.</p><ul><li>Loot</li></ul>', links: [] },
    'doc|2026-10-08': { recap: '{"type":"doc","content":[]}', recapHtml: '<p>The vault opened.</p>', links: [] },
  };
  assert.match(v._gnExtraHTML('plain', '2026-10-08'), /data-gn-recap="edit"><i class="fa-solid fa-pen"><\/i> Edit the recap/);
  const rich = v._gnExtraHTML('rich', '2026-10-08');
  assert.doesNotMatch(rich, /data-gn-recap="edit"/, 'no plain-text editor for a formatted recap');
  assert.match(rich, /<a class="lnk" href="\/campaigns\/c1\/sessions\/rich">.*Edit on the page/);
  v._gnRecapFor = 'rich';
  assert.doesNotMatch(v._gnExtraHTML('rich', '2026-10-08'), /data-gn-recap-input/, 'even when asked, the textarea never opens on it');
  const doc = v._gnExtraHTML('doc', '2026-10-08');
  assert.doesNotMatch(doc, /data-gn-recap="edit"/, 'a recap from the page editor is its JSON, never put in the textarea');
  assert.match(doc, /Edit on the page/);
  v.role = 1;
  assert.doesNotMatch(v._gnExtraHTML('plain', '2026-10-08'), /data-gn-recap="edit"/, 'players read the recap only');
});

test('the Director can remind any one player, never themselves', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  v.userId = 'jack';
  const html = v._fvDirectorHTML(2026, 10, 'October');
  assert.doesNotMatch(html, /data-remind="jack"/, 'no bell for yourself');
  assert.match(html, /Jack<\/span><span class="ok">Hours given<\/span><span class="fvme">You/);
  assert.match(html, /data-remind="julie"/);
  assert.match(html, /data-remind="dee"/, 'a player with no hours can be reminded too');
  v._reminded = { julie: true };
  assert.match(v._fvDirectorHTML(2026, 10, 'October'), /data-remind="julie" disabled aria-label="Reminded Julie"/);
});

test('after an ask, the roster shows who confirmed since', () => {
  const { def } = load();
  const v = freeView(def, overlay());
  v.userId = 'jack';
  v.answers = { askedAt: '2026-10-01T12:00:00Z', members: [
    { userId: 'julie', answeredAt: '2026-10-02T09:00:00Z' },
    { userId: 'bryn', answeredAt: '2026-09-20T09:00:00Z' },
  ] };
  const html = v._fvDirectorHTML(2026, 10, 'October');
  assert.match(html, /Julie<\/span><span class="ok">Confirmed/);
  assert.match(html, /Bryn<\/span><span class="wait">Not confirmed yet/);
  assert.match(html, /Dee<\/span><span class="wait">No hours yet/);
  assert.match(html, /<b>1 of 3<\/b> confirmed since you asked/, 'the asker is not counted');
  assert.match(html, /data-ask-confirm>.*Ask again/);
});

test('a player is asked to confirm only while an ask is newer than their answer', () => {
  const { def } = load();
  const v = freeView(def, overlay({ includeDetail: false, members: [] }));
  v.freeDirector = false; v.role = 1;
  v.answers = { askedAt: '2026-10-01T12:00:00Z' };
  v.mine = { answered: true, answeredAt: '2026-09-01T00:00:00Z', blocks: [] };
  assert.equal(v._confirmDue(), true);
  assert.match(v._fvPlayerHTML(2026, 10), /data-confirm-mine>.*My times are still right/);
  v.mine.answeredAt = '2026-10-02T00:00:00Z';
  assert.equal(v._confirmDue(), false);
  v.mine = { answered: false, blocks: [] };
  assert.equal(v._confirmDue(), false, 'no hours yet: asked to give them, not confirm');
});

test('whole days off read back as away stretches; shaped days do not', () => {
  const { exp } = load();
  const off = (d) => ({ onDate: d, startMinute: 0, endMinute: 1440, state: 'unavailable' });
  const got = exp.awayStretches([
    off('2026-10-03'), off('2026-10-04'), off('2026-10-05'),
    off('2026-10-09'),
    { onDate: '2026-10-12', startMinute: 1080, endMinute: 1320, state: 'available' },
    off('2026-09-20'),
  ], '2026-10-01');
  assert.deepEqual(JSON.parse(JSON.stringify(got)), [
    { from: '2026-10-03', to: '2026-10-05' },
    { from: '2026-10-09', to: '2026-10-09' },
  ]);
});

test('only the owner of a world calendar gets Set today, and it checks the form', () => {
  const { def } = load();
  const v = freeView(def);
  v.apiBase = '/campaigns/c1/calendar';
  assert.equal(v._canSetToday(), false, 'a real-world calendar follows the clock');
  v.cal = { mode: 'fantasy', current_year: 1200, current_month: 2, current_day: 5, hours_per_day: 24, minutes_per_hour: 60,
    months: [{ name: 'Frost', days: 30 }, { name: 'Thaw', days: 28 }] };
  assert.equal(v._canSetToday(), true);
  v.role = 2;
  assert.equal(v._canSetToday(), false, 'below owner: read only');
  const form = (o) => ({ elements: Object.fromEntries(Object.entries(Object.assign({ year: '1200', month: '2', day: '5', hour: '20', minute: '0' }, o)).map(([k, x]) => [k, { value: x }])) });
  assert.deepEqual(JSON.parse(JSON.stringify(v._readTodayForm(form()))), { y: 1200, m: 2, d: 5, h: 20, mi: 0 });
  assert.match(v._readTodayForm(form({ day: '29' })).error, /28 days/);
  assert.match(v._readTodayForm(form({ hour: '24' })).error, /0 to 23/);
  assert.match(v._readTodayForm(form({ year: 'soon' })).error, /every box/);
});

test('the DM sees a day a player marked off although usually free', () => {
  const { def } = load();
  const base = overlay();
  // Dee marked Thursday (column 3) off; their usual hours would cover it.
  const ov = overlay({ members: base.members.map((m) => (m.userId === 'dee' ? { ...m, hasAnswered: true, offDays: [3] } : m)) });
  const v = freeView(def, ov);
  v._todayIso = () => '2026-10-01';
  const wing = v._freeWingHTML({ y: 2026, m: 10, d: 8 });
  assert.match(wing, /Dee<\/span><span class="ln off"><\/span><span class="sr">Dee: off this day, usually free/);
  assert.match(wing, /<i class="o"><\/i>Off, usually free/, 'the key explains the broken line');
  assert.match(v._freeCellHTML(2026, 10, 8), /<span class="ln off"><\/span>/, 'on the month too');
  assert.doesNotMatch(v._freeWingHTML({ y: 2026, m: 10, d: 9 }), /ln off|Off, usually free/, 'only on that day');
});

test('whoever runs a night can remind a player to answer, and nobody else can', () => {
  const { def } = load();
  const v = view(def, [night()]);
  Object.assign(v, { _gnReminded: {}, _gnRemindedAll: {}, canAuthorDmOnly: false });
  const n = night({ roster: [...night().roster, { userId: 'p3', name: 'Cal', answer: 'maybe' }, { userId: 'p4', name: 'Dee', answer: 'no' }, { userId: 'p5', name: 'Eli', answer: '', excluded: true }], mine: { userId: 'dm', name: 'Kael', answer: 'yes' } });
  v.userId = 'p1';
  assert.doesNotMatch(v._gnRosterHTML(n), /data-gn-remind/, 'a player sees no reminders');
  assert.doesNotMatch(v._gnRsvpHTML(n, true), /data-gn-remind-all/);
  v.userId = 'dm';
  const html = v._gnRosterHTML(n);
  const reminded = [...html.matchAll(/data-gn-remind="([^"]+)"/g)].map((m) => m[1]);
  assert.deepEqual(reminded, ['p1', 'p2', 'p3'], 'no answer or a maybe; never a firm answer, the organiser or someone left out');
  assert.match(html, /aria-label="Remind &lt;img src=x&gt;"/, 'names are escaped');
  assert.match(v._gnRsvpHTML(n, true), /data-gn-remind-all/);
  assert.deepEqual(v._gnSilent(n).map((a) => a.userId), ['p1', 'p2'], 'everyone means those with no answer at all');
  v._gnReminded[v._gnId(n) + '|p1'] = true;
  assert.match(v._gnRosterHTML(n), /data-gn-remind="p1" disabled aria-label="Reminded Bryn"/);
  assert.doesNotMatch(v._gnRosterHTML(night({ past: true })), /data-gn-remind/, 'a played night takes no reminders');
  v.userId = 'p1'; v.canAuthorDmOnly = true;
  assert.match(v._gnRosterHTML(n), /data-gn-remind="p2"/, 'the owner or a co-Director can too');
});

// A night page as the server sends it with ?date=.
function nightPage(over) {
  return Object.assign({
    recap: '', recapHtml: '', links: [],
    entries: [
      { id: 'n2', title: '', authorId: 'p1', authorName: '<b>Bryn</b>', audience: 'gm' },
      { id: 'n1', title: 'Game night, Thu 8 Oct', authorId: 'dm', authorName: 'Kael', audience: 'private' },
    ],
    checkIn: [
      { entityId: 'e1', name: 'Maudry', noteId: 'n1', noteTitle: 'At the mill', moreNotes: 2, line: 'Met <Maudry> at the mill.' },
      { entityId: 'e2', name: 'Brother Ansel', noteId: 'n1', noteTitle: 'At the mill' },
    ],
  }, over || {});
}

test('a night lists its Journal entries, escaped, in the Journal\'s words', () => {
  const { def } = load();
  const v = view(def, [night()]);
  v.userId = 'dm'; v.canAuthorDmOnly = true;
  v._gnPages = { 's1|2026-10-08': nightPage({ checkIn: null }) };
  const html = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(html, /<h4>Entries for this night<\/h4>/);
  assert.match(html, /<a href="\/campaigns\/c1\/journal\/n1">Your entry<\/a><span class="gnaud">Private<\/span><span class="who">You<\/span>/);
  assert.match(html, />Untitled note<\/a><span class="gnaud dm">GM only<\/span><span class="who">&lt;b&gt;Bryn&lt;\/b&gt;<\/span>/);
  assert.match(html, /Your entry is made when you start writing\. It stays with this night if the date moves, and a cancelled night leaves nothing behind\./);
  assert.match(html, /a player’s private one is never read for the check-in/);
  assert.doesNotMatch(html, /Everyone in the campaign gets an entry/, 'nothing is made for people ahead of time');
  assert.doesNotMatch(html, /gnchk/, 'no check-in unless the server sent one');
  v.canAuthorDmOnly = false; v.userId = 'p1';
  const player = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(player, /Your entry is made when you start writing/);
  assert.doesNotMatch(player, /never read for the check-in/, 'the check-in is the Director\'s');
  v._gnPages['s1|2026-10-08'] = nightPage({ entries: [], checkIn: null });
  assert.match(v._gnExtraHTML('s1', '2026-10-08'), /Nobody has written about this night yet\./);
  assert.doesNotMatch(html, /Nobody has written/, 'the empty line is only for an empty list');
});

test('a member with no entry is offered "Write my entry", and only then', () => {
  const { def } = load();
  const v = view(def, [night()]);
  v.userId = 'p1';
  const key = 's1|2026-10-08';
  v._gnPages = { [key]: nightPage({ entries: [], checkIn: null, canStart: true }) };
  assert.match(v._gnExtraHTML('s1', '2026-10-08'),
    /<button type="button" class="lnk" data-gn-entry><i class="fa-solid fa-pen"><\/i> Write my entry<\/button>/);
  // Someone who has an entry, a cancelled night and a failed read have none.
  v._gnPages = { [key]: nightPage({ checkIn: null, canStart: false }) };
  assert.doesNotMatch(v._gnExtraHTML('s1', '2026-10-08'), /data-gn-entry/);
  v._gnPages = { [key]: nightPage({ entries: [], checkIn: null }) };
  assert.doesNotMatch(v._gnExtraHTML('s1', '2026-10-08'), /data-gn-entry/, 'no flag from the server, no link');
});

test('the page reads whether the viewer may start an entry', async () => {
  const { def } = load({ nights: () => ({ recap: '', links: [], night: { entries: [], hasEntry: false, canStart: true } }) });
  const v = view(def, [night()]);
  v._gnRedrawExtra = () => {};
  await v._gnLoadPage('s1', '2026-10-08');
  assert.equal(v._gnPages['s1|2026-10-08'].canStart, true);
});

// A press on "Write my entry": the entry is asked for, then opened.
function pressWrite(v, date) {
  const t = { dataset: {}, disabled: false, hasAttribute: (a) => a === 'data-gn-entry' };
  const box = { dataset: { gnExtra: 's1', gnDate: date }, querySelector: () => null };
  const e = { target: { closest: (sel) => (sel === '[data-gn-extra]' ? box : sel === 'button' ? t : null) } };
  v._gnExtraClick(e);
  return t;
}

test('"Write my entry" asks for the night\'s entry and opens it in the Journal', async () => {
  const { def, calls, win } = load({ nights: () => ({ noteId: 'note/1' }) });
  const v = view(def, [night()]);
  const t = pressWrite(v, '2026-10-08');
  assert.equal(t.disabled, true, 'a second press while it works does nothing');
  await new Promise((r) => setTimeout(r, 0));
  const post = calls[0];
  assert.equal(post.url, '/campaigns/c1/sessions/s1/entry');
  assert.equal(post.opts.method, 'POST');
  assert.deepEqual(JSON.parse(JSON.stringify(post.opts.body)), { date: '2026-10-08' });
  assert.equal(win.location.href, '/campaigns/c1/journal/note%2F1');
});

test('a failed "Write my entry" says so and can be pressed again', async () => {
  const { def, win } = load({ nights: () => ({}) });
  const v = view(def, [night()]);
  let said = '';
  v.say = (m) => { said = m; };
  const t = pressWrite(v, '2026-10-08');
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(t.disabled, false);
  assert.match(said, /couldn’t be started/);
  assert.equal(win.location.href, undefined);
});

test('the Director is asked who the players saw, with the line on request', () => {
  const { def } = load();
  const v = view(def, [night({ past: true })]);
  v.canAuthorDmOnly = true;
  v._gnPages = { 's1|2026-10-08': nightPage() };
  let html = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(html, /<section class="eps gnchk" data-dm-only/, 'the amber DM-only block');
  assert.match(html, /Maudry and Brother Ansel came up in this night’s entries\. Did the players see them\?/);
  assert.match(html, /In <a href="\/campaigns\/c1\/journal\/n1">At the mill<\/a>, and 2 more entries\./);
  assert.match(html, /data-gn-seen="seen" data-gn-ent="e1" aria-pressed="false"/);
  assert.match(html, /data-gn-chk="rest">Mark the rest not seen/);
  assert.doesNotMatch(html, /class="line"/, 'the line stays folded');
  v._gnChk = { 's1|2026-10-08': { open: { e1: true } } };
  html = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(html, /<q class="line">Met &lt;Maudry&gt; at the mill\.<\/q>/);
  assert.match(html, /aria-expanded="true">Hide the line/);
});

test('a check-in of many shows five, then all on request', () => {
  const { def } = load();
  const v = view(def, [night()]);
  const many = Array.from({ length: 14 }, (_, i) => ({ entityId: 'e' + i, name: 'Person ' + i }));
  v._gnPages = { 's1|2026-10-08': nightPage({ checkIn: many }) };
  let html = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(html, /14 people came up on this night\./);
  assert.equal((html.match(/class="gncrow"/g) || []).length, 5);
  assert.match(html, /data-gn-chk="all">Show all 14/);
  assert.match(html, /Linked to this game night as mentioned\./);
  v._gnChk = { 's1|2026-10-08': { all: true } };
  assert.equal((v._gnExtraHTML('s1', '2026-10-08').match(/class="gncrow"/g) || []).length, 14);
});

test('a finished check-in says who was seen and can be changed', () => {
  const { def } = load();
  const v = view(def, [night()]);
  const p = nightPage();
  p.checkIn[0].answer = 'seen'; p.checkIn[1].answer = 'not_seen';
  v._gnPages = { 's1|2026-10-08': p };
  let html = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(html, /Checked\. Maudry is in their Last seen for this night\. Brother Ansel stayed unseen\./);
  assert.match(html, /data-gn-chk="change">Change answers/);
  v._gnChk = { 's1|2026-10-08': { change: true } };
  html = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(html, /data-gn-seen="seen" data-gn-ent="e1" aria-pressed="true"/);
  assert.match(html, /data-gn-seen="not_seen" data-gn-ent="e2" aria-pressed="true"/);
  assert.match(html, /data-gn-chk="done">Done/);
});

test('answering saves one night\'s sighting and undo clears it', async () => {
  const { def, calls } = load();
  const v = view(def, [night()]);
  let action = null;
  v.say = (msg, a) => { action = a; };
  v._gnRedrawExtra = () => {};
  v._gnPages = { 's1|2026-10-08': nightPage() };
  v._gnAnswer('s1', '2026-10-08', ['e1'], 'seen', 'Maudry added.');
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(v._gnPages['s1|2026-10-08'].checkIn[0].answer, 'seen', 'shown at once');
  const put = calls.find((c) => c.opts && c.opts.method === 'PUT');
  assert.equal(put.url, '/campaigns/c1/sessions/s1/sightings');
  assert.deepEqual(JSON.parse(JSON.stringify(put.opts.body)), { entityId: 'e1', date: '2026-10-08', state: 'seen', source: 'checkin' });
  action.run();
  await new Promise((r) => setTimeout(r, 0));
  const del = calls.find((c) => c.opts && c.opts.method === 'DELETE');
  assert.equal(del.url, '/campaigns/c1/sessions/s1/sightings?entity=e1&date=2026-10-08');
  assert.equal(v._gnPages['s1|2026-10-08'].checkIn[0].answer, '');
});

test('a night page is read for its own date', async () => {
  const { def, calls } = load({ nights: () => ({ recap: '', links: [], night: { entries: [], checkIn: [] } }) });
  const v = view(def, [night()]);
  v._gnRedrawExtra = () => {};
  await v._gnLoadPage('s1', '2026-10-15');
  assert.equal(calls[0].url, '/campaigns/c1/sessions/s1/page?date=2026-10-15');
  assert.deepEqual(JSON.parse(JSON.stringify(v._gnPages['s1|2026-10-15'].checkIn)), []);
});

test('a night marked played keeps a grey die and points to its notes inside its own box', () => {
  const { def } = load();
  const played = night({ past: true, played: true });
  const v = view(def, [played]);
  assert.match(v._gnDiceHTML(2026, 10, 8), /class="mk gnm played"[^>]*title="The Ashen Road \(played\)"/);
  const box = v._gnBoxHTML(played);
  // The word is a button in the box, with no address of its own: it opens the
  // night's page in the calendar, which every member who sees the night may read.
  assert.match(box, /<button type="button" class="lnk gnnotes">Recap and journal notes<\/button><\/div>$/);
  assert.doesNotMatch(box, /href=/);
  assert.doesNotMatch(box, /data-rsvp|class="rbtn/);
  for (const n of [night(), night({ past: true })]) {
    assert.doesNotMatch(v._gnBoxHTML(n), /gnnotes/);
    assert.doesNotMatch(view(def, [n])._gnDiceHTML(2026, 10, 8), /played/);
  }
});
