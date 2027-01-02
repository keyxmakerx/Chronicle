/**
 * calendar_first_year.js — what the calendar wizard's Generate step puts on a
 * new calendar besides its shape: the first year's weather, happenings and
 * sky sights, the ages before it, and what each moon does on its full nights.
 *
 * It decides nothing itself about what a year holds: the engine
 * (chronicle_gen.js) makes it and calendar_year_track.js's own fill turns it
 * into drafts and event bodies, so an event made here carries the same mark
 * and "Fill the rest of the year" can replace it later. Pure, so
 * calendar_first_year.test.mjs runs it as is; the wizard fetches it with the
 * engine.
 *
 * Moons have no ids before the calendar is saved. Here a moon's id is its
 * place in the list, from 1, sent as the moon's ref; the server maps refs to
 * real ids when it makes the calendar.
 */
(function () {
  'use strict';

  var NONE = ['none', 'None'];
  // What a moon can do on its full nights, and how its event is called.
  var NIGHTS = [
    ['', 'An ordinary moon'],
    ['blood', 'Blood red', 'The Blood {m}', '{m} rises full and blood red.'],
    ['harvest', 'Large and golden', 'The Harvest {m}', '{m} rises full, low and golden.'],
    ['hunters-moon', 'Amber, rising early', 'The Hunter’s {m}', '{m} rises early, full and amber.'],
    ['blue-moon', 'Cold blue', 'The Blue {m}', '{m} rises full, with a cold blue light.'],
    ['magic', 'Enchanted', 'The Enchanted {m}', 'A strange light gathers around the full {m}.'],
    ['eclipse', 'Darkened by a shadow', 'The Darkening of {m}', 'A shadow crosses the full {m}.']
  ];
  var OFTEN = [['1', 'every time it is full'], ['3', 'every 3rd time'], ['year', 'about once a year']];
  var SUNS = [['yellow', 'Yellow'], ['red', 'Red ember'], ['orange', 'Orange'], ['white', 'White'], ['blue', 'Blue-white']];

  function options(G, YT) {
    return {
      weather: [NONE].concat(G.weather.climates().map(function (c) { return [c.id, c.name]; })),
      events: [NONE].concat(YT.RECIPES.events), busy: YT.BUSY, sky: [NONE].concat(YT.RECIPES.sky), history: [NONE].concat(YT.RECIPES.history),
      see: YT.SEE, nights: NIGHTS, often: OFTEN, suns: SUNS
    };
  }
  function yearDays(cal) { return cal.months.reduce(function (n, m) { return n + (m.days || 0); }, 0); }
  function effectOf(id) { return NIGHTS.filter(function (n) { return n[0] === id; })[0] || NIGHTS[0]; }

  // The event that gives one moon its full nights.
  function nightEvent(cal, moon, ref, pick) {
    var every = pick.often === 'year' ? Math.round(yearDays(cal) / (moon.cycle_days || 1)) : +pick.often || 1;
    var rule = { match: [{ kind: 'moon_phase', moon_id: ref, phase: 'full' }] };
    every = Math.max(1, Math.min(99, every));
    if (every > 1) rule.every = every;
    return {
      name: effectOf(pick.type)[2].replace('{m}', moon.name), description: effectOf(pick.type)[3].replace('{m}', moon.name), year: cal.current_year, month: 1, day: 1, all_day: true,
      is_recurring: true, recurrence_type: 'rule', recurrence_rule: rule,
      visibility: 'everyone', announced: 'ahead',
      payload: JSON.stringify({ type: pick.type, moons: [ref] })
    };
  }

  // make(G, YT, cal, o): cal is the generated calendar; o.moons its moons in
  // the order they will be sent, a hidden one included; o.nights what each
  // does when full, by its place, so a new name keeps the choice. Returns events ready
  // for the preset, the year's weather, the past ages and what to list.
  function make(G, YT, cal, o) {
    var moons = (o.moons || cal.moons || []).map(function (m, i) { return Object.assign({}, m, { id: i + 1 }); });
    var seen = Object.assign({}, cal, { current_month: 1, current_day: 1, moons: moons.filter(function (m) { return !m.hidden_from_players; }) });
    var out = { events: [], weather: null, eras: null, list: [], counts: { events: 0, sky: 0, history: 0, weather: 0, nights: 0 } };
    var D = YT.blankDraft('fill', o.seed), onDay = o.see === 'day';
    D.from = { year: cal.current_year, month: 1, day: 1 };
    D.standing = (cal.festivals || []).map(function (f) { return Object.assign({ is_recurring: true }, f); });
    D.busy = o.busy || D.busy;
    ['events', 'sky'].forEach(function (lane) {
      if (!o[lane] || o[lane] === 'none') return;
      D.recipe[lane] = o[lane];
      YT.rollFillLane(G, seen, D, lane);
    });
    var made = D.ev.slice();
    if (o.history && o.history !== 'none') {
      var h = G.history.generate({ calendar: seen, seed: o.seed, recipe: o.history });
      made = made.concat(h.events.map(function (e) { return Object.assign({}, e, { _lane: 'history' }); }));
      // The calendar's own era stays the one they are living in now. Players
      // see eras, and the engine's words on one tell what its events hold
      // back, so only the name comes along.
      var now = cal.eras && cal.eras[0], ages = h.eras.filter(function (e) { return e.start_year < cal.current_year; });
      out.eras = ages.map(function (e, i) {
        var last = i === ages.length - 1;
        return { name: last && now ? now.name : e.name, start_year: e.start_year, end_year: last ? undefined : e.end_year, color: G.cal.hexColor(e.color), sort_order: i };
      });
    }
    made.forEach(function (e) {
      out.counts[e._lane]++;
      var b = YT.createBody(e, { lane: e._lane, onDay: onDay, moons: seen.moons });
      out.events.push(b);
      if (e.year === cal.current_year) out.list.push({ m: b.month, d: b.day, name: b.name, lane: e._lane });
    });
    moons.forEach(function (m, i) {
      var pick = (o.nights || {})[i];
      // A hidden moon's nights are its own yearly event, which also shows it.
      if (!pick || !effectOf(pick.type)[0] || m.hidden_from_players) return;
      out.counts.nights++;
      out.events.push(nightEvent(cal, m, m.id, pick));
    });
    (cal.festivals || []).forEach(function (f) { out.list.push({ m: f.month, d: f.day, name: f.name, lane: 'festival' }); });
    out.list.sort(function (a, b) { return a.m - b.m || a.d - b.d; });
    if (o.weather && o.weather !== 'none') {
      var setup = YT.weatherSetup(G, { climate: o.weather, continuity: 0.55 });
      YT.rollFillWeather(G, seen, D, cal.current_year, {}, setup);
      out.weather = { climate: o.weather, days: D.wx.map(function (d) { return Object.assign({ year: d.year, month: d.month, day: d.day }, G.weather.toWeatherInput(d)); }) };
      out.counts.weather = D.wx.length;
    }
    return out;
  }

  // What the hidden moon's yearly event does to it, as that event's payload.
  function hiddenPayload(pick, ref) {
    return pick && effectOf(pick.type)[0] ? JSON.stringify({ type: pick.type, moons: [ref] }) : null;
  }

  function plural(n, one, many) { return n + ' ' + (n === 1 ? one : many); }
  // One plain sentence on what the year holds.
  function sentence(c) {
    var p = [];
    if (c.events) p.push(plural(c.events, 'happening', 'happenings'));
    if (c.sky) p.push(plural(c.sky, 'sight in the sky', 'sights in the sky'));
    if (c.weather) p.push(c.weather + ' days of weather');
    if (c.history) p.push(plural(c.history, 'event', 'events') + ' in the ages before');
    if (c.nights) p.push(plural(c.nights, 'moon', 'moons') + ' with special full nights');
    if (!p.length) return 'Nothing yet. Pick what the first year holds on the left.';
    return (p.length > 1 ? p.slice(0, -1).join(', ') + ' and ' + p[p.length - 1] : p[0]) + '.';
  }

  var api = { options: options, make: make, hiddenPayload: hiddenPayload, sentence: sentence, NIGHTS: NIGHTS, OFTEN: OFTEN, SUNS: SUNS };
  window.Chronicle = window.Chronicle || {};
  Chronicle.calendarFirstYear = api;
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
})();
