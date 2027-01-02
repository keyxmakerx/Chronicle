/*
 * sky_pane.js — the sky pane widget (issue #763). Chronicle.register('sky-pane', ...).
 *
 * Fetches the campaign's default calendar (already resolved server-side —
 * see the "skybox" block in internal/app/routes.go, which passes the
 * calendar id straight into the mount so this widget never has to fetch
 * /calendars/list just to find it) plus its events, then draws the current
 * moment's sky with the painted sky (sky_gl.js), or the basic sky (sky_2d.js)
 * where that can't run, using SkyWorld's astronomy/palette
 * (sky_world.js), SkyLooks' weather-to-look mapping (sky_looks.js), SkyMoon's
 * body specs (sky_moon.js) and SkyEvents' payload-driven overlays
 * (sky_events.js).
 *
 * Motion (issue #760): the pane is a real button-controlled disclosure. Its
 * box-model height changes AT ONCE (no animated reflow — the rule against
 * animating layout properties is followed by never animating one); the
 * reveal itself animates only `clip-path` on the (already full-size) sky
 * element, like a shade rolling down. `prefers-reduced-motion` — and
 * Chronicle's own site-wide total-disable guard (static/css/input.css),
 * which is STRICTER than the design contract's suggested crossfade and is
 * followed here instead, since it's the established house convention next
 * to which a per-widget crossfade would be inconsistent and would in any
 * case be clamped to ~0ms by that guard's `transition-duration: .01ms
 * !important` — collapses the reveal to instant and the render loop to a
 * single still frame (see PACE below): no continuous rAF loop runs for a
 * reduced-motion viewer.
 */
(function () {
  'use strict';

  var SW = window.SkyWorld, LOOKS = window.SkyLooks, EV = window.SkyEvents;

  // The sky's time is the page's rest clock (motion_rest.js): it slows to a
  // standstill when the viewer steps away and resumes where it stopped.
  function clock() { return window.MotionRest ? window.MotionRest.now() : performance.now() / 1000; }
  // A sky that changed on a page nobody is touching still turns all the way. was and now are the models before and
  // after; each keeps what it showed, since a page may change its calendar in place.
  function stirFor(was, now) {
    var c = now.calendar, key = JSON.stringify([c.current_year, c.current_month, c.current_day, c.current_hour, c.current_minute, now.dayWeather || c.weather, c.sky_now, c.sky_place, c.sky_land, c.sky_seasons]);
    if (was && was.key !== key && window.MotionRest && window.MotionRest.stir) window.MotionRest.stir(12);
    now.key = key;
  }
  function resting() { return !!(window.MotionRest && window.MotionRest.still()); }

  // ── One shared render loop for every sky-pane instance on the page, so N
  // panes cost one rAF, not N. An instance only receives ticks while it opts
  // in (continuousInstances) — see PACE below. ──
  var LOOP = (function () {
    var insts = [], running = false;
    function tick() {
      if (!document.hidden) {
        var t = clock();
        insts.slice().forEach(function (inst) {
          // One failing sky must not stop the loop for the others.
          try { if (inst.onScreen !== false) inst.render(t, true); }
          catch (e) { LOOP.remove(inst); if (window.console) console.error('[sky-pane] render failed', e); }
        });
      }
      // At rest the last frame stays up and no frames are asked for until the viewer is back.
      if (insts.length && !resting()) requestAnimationFrame(tick);
      else running = false;
    }
    function start() { if (!running && insts.length) { running = true; requestAnimationFrame(tick); } }
    if (window.MotionRest) window.MotionRest.onWake(start);
    return {
      add: function (inst) { if (insts.indexOf(inst) < 0) insts.push(inst); start(); },
      remove: function (inst) { var i = insts.indexOf(inst); if (i >= 0) insts.splice(i, 1); }
    };
  })();

  // A sky where only clouds drift and stars twinkle is painted 12 times a second.
  var IDLE_S = 1 / 12;

  function reducedMotion() {
    // Either reduce switch counts too: the campaign's (data-cz-reduce) and the
    // person's own Calmer choice (data-view-motion), so the sky holds still.
    try {
      var root = document.documentElement;
      return !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches) ||
        root.hasAttribute('data-cz-reduce') || root.getAttribute('data-view-motion') === 'calm';
    }
    catch (e) { return false; }
  }

  function injectStyles() {
    if (document.getElementById('sky-pane-styles')) return;
    var style = document.createElement('style');
    style.id = 'sky-pane-styles';
    style.textContent = SKY_PANE_CSS;
    document.head.appendChild(style);
  }

  // Phase name thresholds mirror Moon.MoonPhaseName exactly (Go,
  // internal/plugins/calendar/model.go) so the pane's caption and the
  // server's own phase name never disagree.
  // handWord names a hand-set moon's state today in the Director's word.
  var HAND_WORD = { full: 'Full', half: 'Half', crescent: 'Crescent', dark: 'Dark', vanished: 'Vanished' };
  function handWord(cal, mo) {
    var st = SW.handState(cal, mo, SW.dayIndex(cal, cal.current_year, cal.current_month, cal.current_day));
    var w = mo.state_names && mo.state_names[st];
    return w && String(w).trim() ? String(w).trim() : HAND_WORD[st] || '';
  }
  function phaseName(p) {
    if (p < .0625 || p >= .9375) return 'New Moon';
    if (p < .1875) return 'Waxing Crescent';
    if (p < .3125) return 'First Quarter';
    if (p < .4375) return 'Waxing Gibbous';
    if (p < .5625) return 'Full Moon';
    if (p < .6875) return 'Waning Gibbous';
    if (p < .8125) return 'Last Quarter';
    return 'Waning Crescent';
  }
  function hhmm(hour, minute) {
    var h = Math.floor(hour), m = Math.round(minute || 0);
    var ap = h >= 12 ? 'PM' : 'AM', h12 = h % 12; if (h12 === 0) h12 = 12;
    return h12 + ':' + (m < 10 ? '0' : '') + m + ' ' + ap;
  }
  function getJSON(url) {
    return (window.Chronicle && Chronicle.apiFetch ? Chronicle.apiFetch(url) : fetch(url, { credentials: 'same-origin', headers: { Accept: 'application/json' } }))
      .then(function (r) { if (!r.ok) throw new Error('http ' + r.status); return r.json(); });
  }
  // The shown day's own weather reading, or null. A day's reading wins over
  // the calendar's current weather; a server without day weather, or any
  // failure, just leaves the current weather in charge. onFail, when given,
  // is what a failure resolves to instead of null.
  function fetchDayWeather(cid, calid, cal, onFail) {
    var y = cal.current_year, m = cal.current_month, d = cal.current_day;
    return getJSON('/campaigns/' + encodeURIComponent(cid) + '/calendars/' + encodeURIComponent(calid) + '/weather/days?year=' + y + '&month=' + m)
      .then(function (days) {
        days = Array.isArray(days) ? days : (days && days.data) || [];
        for (var i = 0; i < days.length; i++) if (days[i] && days[i].year === y && days[i].month === m && days[i].day === d) return days[i];
        return null;
      }, function () { return onFail === undefined ? null : onFail; });
  }
  // follow(cid, fn) calls fn when the campaign's date or weather may have
  // moved, and returns a stop. Skies on one page share one socket. Players
  // hear only calendar.sky.changed; a Director's page also hears its own
  // calendar messages, so a new event reaches its sky. What can be missed is
  // read anyway: after a reconnect, every few minutes, and when a page left
  // in the background for that long is looked at again.
  var REREAD_MS = 5 * 60 * 1000, FOLLOWS = {};
  function follow(cid, fn) {
    if (!cid) return function () {};
    var F = FOLLOWS[cid] || (FOLLOWS[cid] = openFollow(cid, function () { delete FOLLOWS[cid]; }));
    return F.add(fn);
  }
  function openFollow(cid, onEmpty) {
    var fns = [], ws = null, dead = false, ever = false, dropped = false, retry = 0, soon = 0, delay = 2000, last = Date.now();
    function tell() {
      clearTimeout(soon); soon = 0; last = Date.now();
      fns.slice().forEach(function (f) { try { f(); } catch (e) { if (window.console) console.warn('[sky] re-read failed', e); } });
    }
    // A save can send several messages, and everyone's page hears them at
    // once: one read a moment later, not in step with the others.
    function nudge() { if (!soon) soon = setTimeout(tell, 400 + Math.random() * 800); }
    function stale() { if (!document.hidden && Date.now() - last >= REREAD_MS) tell(); }
    function connect() {
      if (dead || typeof WebSocket === 'undefined') return;
      var s;
      try { s = new WebSocket((location.protocol === 'https:' ? 'wss:' : 'ws:') + '//' + location.host + '/ws?campaign=' + encodeURIComponent(cid)); } catch (e) { return; }
      ws = s;
      s.addEventListener('open', function () { ever = true; delay = 2000; if (dropped) { dropped = false; nudge(); } });
      s.addEventListener('message', function (ev) {
        var m; try { m = JSON.parse(ev.data); } catch (e) { return; }
        if (m && m.campaignId === cid && String(m.type).indexOf('calendar.') === 0) nudge();
      });
      s.addEventListener('close', function () {
        if (ws !== s) return;
        ws = null;
        // A first socket that never opens means nobody is signed in; the slow re-read still runs.
        if (dead || !ever) return;
        dropped = true; retry = setTimeout(connect, delay); delay = Math.min(delay * 2, 60000);
      });
    }
    var beat = setInterval(stale, 30000);
    document.addEventListener('visibilitychange', stale);
    connect();
    return { add: function (fn) {
      fns.push(fn);
      return function () {
        var i = fns.indexOf(fn); if (i < 0) return;
        fns.splice(i, 1);
        if (fns.length || dead) return;
        dead = true; clearInterval(beat); clearTimeout(retry); clearTimeout(soon);
        document.removeEventListener('visibilitychange', stale);
        if (ws) { var s = ws; ws = null; try { s.close(); } catch (e) { /* already closed */ } }
        onEmpty();
      };
    } };
  }
  function hashSeed(s) { s = String(s || ''); var v = 0; for (var i = 0; i < s.length; i++) v = (v * 131 + s.charCodeAt(i)) >>> 0; return v || 1; }

  // buildState(model, tSeconds, dt): the per-frame render state both
  // painters consume. Mirrors the design contract's Surface.prototype.state.
  // dt (seconds since the last frame) lets a weather change roll in instead
  // of snapping: each dial with an ease glides at its own pace.
  var GLIDE = LOOKS.DIALS.filter(function (d) { return d.ease; });
  // Things with a place in the sky arrive by their kind instead of fading
  // where they stand: 'edge' moves in from beyond the right edge and leaves
  // the same way (a funnel), 'open' grows in place from nothing (every moon
  // event: a blood moon's size and red, an eclipse's shadow, a harvest
  // moon's size and glow, the thread between meeting moons, a magic moon's tint).
  // Meteors, fireballs and lightning are the third kind, 'once': they play
  // and need nothing here. Weather layers fade with the look (FADE_S).
  var BLOOD_SIZE = 1.6;
  var BODIES = { funnel: { enter: 'edge', s: 8 }, moonEvent: { enter: 'open', s: 6 } };
  // A body's progress toward being fully here (1) or gone (0). True while it is still on its way.
  function arrive(b, want, live, dt, s, key) {
    key = key || 'v';
    b[key] = !live ? want : want > b[key] ? Math.min(want, b[key] + dt / s) : Math.max(want, b[key] - dt / s);
    return b[key] !== want;
  }
  function ease(v) { return v * v * (3 - 2 * v); }
  // ── "Show it now": the sky the Director shows everyone for a while (the calendar's sky_now, sky_show.go) stands in
  // for the day's weather, its events and its time of day. The sun runs to the shown hour and back, and a shown moon
  // climbs from where it is to where it can be seen, over SHOW_S each way, so the sky turns rather than jumps. ──
  var SHOW_S = 6, SHOWN_MOON = { blood: 1, eclipse: 1, harvest: 1, 'hunters-moon': 1, 'blue-moon': 1, magic: 1, conjunction: 1 };
  // A show whose end never reached this page is over a little after its time; clocks differ by that much.
  function skyNow(cal) {
    var n = cal.sky_now;
    return n && !(Date.parse(n.ends_at) + 120000 < Date.now()) ? n : null;
  }
  // hourWhen(cal, skym, when): a word for the time of day (day, dawn, dusk or night) as an hour of 24, from today's sun.
  function hourWhen(cal, skym, when) {
    var h = when === 'night' ? 22 : 12, alt = function (t) { return skym.sun(cal.current_year, cal.current_month, cal.current_day, t).alt / SW.D2R; };
    if (when === 'dawn') { for (h = 3; h < 12 && alt(h) < 2; h += .1); }
    if (when === 'dusk') { for (h = 21; h > 12 && alt(h) < 0; h -= .1); }
    return h;
  }
  // Moves the show along and says what it is now: {now: the sky shown or, on the way out, the last one; h24; k: how far
  // its moons are risen}.
  function showing(model, g, h24, live, dt) {
    var cal = model.calendar, now = skyNow(cal), s = g.show, place = cal.sky_place;
    if (!now && !s && !(place && place.when)) return null;
    if (!s) s = g.show = { h: h24, from: h24, hk: 1, k: 0, hour: null };
    if (now) s.now = now;
    var hour = now && now.hour != null ? SW.hour24(cal, now.hour, now.minute || 0) : place && place.when ? hourWhen(cal, model.skym, place.when) : null;
    if (hour !== s.hour) { s.hour = hour; s.from = s.h; s.hk = 0; }
    s.hk = live ? Math.min(1, s.hk + dt / SHOW_S) : 1;
    arrive(s, now ? 1 : 0, live, dt, SHOW_S, 'k');
    if (!now && s.k <= 0) { s.now = null; if (s.hk >= 1 && hour == null) { g.show = null; return null; } }
    s.h = s.from + ((hour != null ? hour : h24) - s.from) * ease(s.hk);
    return { now: s.now, on: !!now, h24: s.h, k: ease(s.k), moving: s.hk < 1 || (s.k > 0 && s.k < 1) };
  }
  // The day's events with the lights a place always has (the calendar's sky_place) among them.
  function withPlace(cal, events) {
    var p = cal.sky_place;
    if (!p || !p.event) return events;
    return (events || []).filter(function (e) { return String(e && e.payload).indexOf('"' + p.event + '"') < 0; }).concat(shownEvent(cal, p));
  }
  // A shown sky's event, as the day's list would hold it, at its peak at the hour shown.
  function shownEvent(cal, now) {
    return { id: 'sky-now', is_recurring: true, year: cal.current_year, month: cal.current_month, day: cal.current_day, all_day: false,
      start_hour: now.hour != null ? now.hour : cal.current_hour || 0, start_minute: now.hour != null ? now.minute || 0 : cal.current_minute || 0,
      payload: JSON.stringify({ type: now.event, moons: now.moons || [] }) };
  }
  // A shown moon: full, and on its way to a place high in the south, two that meet side by side.
  function raise(skym, m, i, n, k) {
    var alt = m.alt + ((n > 1 ? 34 : 38) * SW.D2R - m.alt) * k, az = m.az * (1 - k) + (i - (n - 1) / 2) * 7 * SW.D2R * k;
    return Object.assign({}, m, { p: .5, lit: 1, alt: alt, az: az, v: skym.vec(alt, az) });
  }

  function buildState(model, tSeconds, dt) {
    var cal = model.calendar, g = model.glide || (model.glide = {}), live = !model.reduced && dt >= 0 && dt < 1;
    var year = cal.current_year, month = cal.current_month, day = cal.current_day;
    var h24 = SW.hour24(cal, cal.current_hour || 0, cal.current_minute || 0);
    // A page that opens while a sky is shown opens on it.
    var show = showing(model, g, h24, live && !!g.shown, dt), shown = show && show.now, risen = shown && SHOWN_MOON[shown.event] ? shown.moons || [] : [];
    if (show) h24 = show.h24;
    var skym = model.skym;
    var sun = skym.sun(year, month, day, h24);
    var tCont = SW.dayIndex(cal, year, month, day) + h24 / 24;

    // Astronomy first (independent of the view's facing), so the day's
    // events can point the camera before the projection is built.
    //
    // No client-side hidden_from_players filter here: the server already
    // strips hidden moons for a Player viewer (see filterMoonsForViewer in
    // the calendar plugin), so re-filtering here is redundant for a Player
    // and actively wrong for a GM — it would hide the GM's own hidden moon
    // from the GM. The server decides what a viewer receives; this widget
    // trusts the response as-is (CLAUDE.md).
    // A moon set by hand is missing from the sky while it is vanished, or
    // before the first mark this viewer was shown; a moon shown only on
    // revealed days is missing on every other day.
    // One with no mark yet still comes out, full, on a night that names it: a
    // blood moon needs its moon.
    var today = Math.floor(tCont), dayEvents = EV.parseDayEvents(shown && shown.event ? [shownEvent(cal, shown)] : withPlace(cal, model.todayEvents));
    var astro = (cal.moons || []).map(function (mo) {
      return mo.phase_mode === 'manual' && !SW.handState(cal, mo, today) && EV.namesMoon(dayEvents, mo.id) ? SW.fullByHand(mo) : mo;
    }).filter(function (mo) {
      if (!SW.revealedOn(cal, mo, today)) return false;
      if (mo.phase_mode !== 'manual') return true;
      var st = SW.handState(cal, mo, today);
      return st && st !== 'vanished';
    }).map(function (mo) {
      var m = skym.moon(mo, tCont, year, month, day, h24), nth = risen.indexOf(mo.id);
      if (nth >= 0) m = raise(skym, m, nth, risen.length, show.k);
      return { mo: mo, m: m, up: m.alt > -6 * SW.D2R };
    });
    var cam = EV.camFor(dayEvents, astro, sun.az / SW.D2R);
    var overlay = EV.overlaysFor(dayEvents, astro);

    var L = { W: model.width, H: model.height, hor: model.height * .82, top: model.height * .07, az0: cam };
    var sp = SW.PROJ.at(L, sun.alt, sun.az);
    var sunDeg = sun.alt / SW.D2R, eve = h24 >= 12 ? 1 : 0;
    var R = SW.clamp(model.height * .11, 7, 26);
    // A solar eclipse slides its moon over the sun before the moons are
    // placed, and darkens the sky as if the sun had set.
    var when = { cal: cal, tNow: tCont, sp: sp, R: R };
    if (EV.pre) EV.pre(when, dayEvents);
    var eSky = when.eclSky || when.ecl || 0;
    var altDeg = eSky > 0 ? sunDeg + (Math.min(sunDeg, -7) - sunDeg) * Math.pow(eSky, 5) : sunDeg;
    // A black sun gives no daylight: while it is up the sky stays in deep
    // dusk, the stars out, as if the sun had just set.
    var sunStyle = SW.sunStyle(cal.sun), blackK = sunStyle === 'black' ? SW.smooth01(-9, 1, sunDeg) : 0;
    if (blackK > 0) altDeg += (Math.min(altDeg, -8) - altDeg) * blackK;
    var dark = SW.smooth01(4, -14, altDeg);
    // A folding pane draws at every height it passes through, but shades its
    // moons once, at the height it rests at (restH), and scales them.
    var RS = model.restH ? SW.clamp(model.restH * .11, 7, 26) : R;

    var moons = astro.map(function (a, i) {
      var mo = a.mo, up = a.up, r = R * (mo.size || 1), sr = RS * (mo.size || 1);
      var blood = up && !!overlay.blood[mo.id];
      var harvest = up && !!overlay.harvest[mo.id];
      if (harvest) { r *= 1.18; sr *= 1.18; }
      // A blood moon is the night's subject, so it hangs large.
      if (blood) { r *= BLOOD_SIZE; sr *= BLOOD_SIZE; }
      var shadow = null;
      if (up && overlay.eclipse[mo.id] != null) shadow = [0, 0, r * .55, overlay.eclipse[mo.id]];
      var p = up ? PROJ_at(L, a.m.alt, a.m.az) : { x: 0, y: 0 }, m = a.m;
      // Large as it is, it stays whole when it stands high.
      if (blood) p.y = Math.max(p.y, r * 1.3);
      var rot = up ? SW.moonTurn(L, a.m, sun) : 0;
      // A moon crossing the sun turns its unlit side to us, whatever the
      // calendar's phase says. With no moon named, the first moon crosses.
      var E = when.eclMoon;
      if (E && (E.id === mo.id || (E.id == null && i === 0))) {
        p = { x: E.x, y: E.y }; r = sr = E.r; up = true; rot = 0; m = Object.assign({}, a.m, { p: 0, lit: 0 });
      }
      // i: the moon's slot in the painter's atlas; past its four slots a
      // moon is drawn in the painted sky's drawn layer instead.
      return { i: i < 4 ? i : -1, extra: i >= 4, mo: mo, m: m, up: up, x: p.x, y: p.y, r: r, sr: sr, rot: rot, spec: window.SkyMoon.specFor(mo), blood: blood, shadow: shadow };
    });

    // A special sky is shown over a clear one, so cloud never hides it.
    var reading = model.dayWeather || cal.weather || null;
    // A place with a weather of its own always looks like it; the day's reading is untouched, and its wind still blows.
    var place = show && show.on ? null : cal.sky_place;
    if (place && place.weather) reading = { preset_id: place.weather, preset_label: place.label, wind: reading && reading.wind };
    if (show && show.on) reading = { preset_id: 'clear', preset_label: shown.label, wind: reading && reading.wind };
    if (show && show.on && shown.weather) { reading.preset_id = shown.weather.preset_id; reading.preset_label = shown.weather.preset_label; reading.look = shown.weather.look; }
    var weatherSpec = LOOKS.spec(reading);
    var look = LOOKS.resolve(weatherSpec);
    // A blood moon brings its own weather over whatever the day's already is: a nearly black, dry night with torn cloud
    // and a little red mist in the valleys, so the moon is what is seen.
    if (moons.some(function (M) { return M.blood; })) {
      look = LOOKS.blend(look || LOOKS.blank(), LOOKS.blank(), .8);
      look.dark = Math.max(look.dark, .35); look.stars = Math.min(look.stars, .5); look.fog = Math.max(look.fog, .3);
      look.rain = 0; look.snow = 0; look.hail = 0; look.cloud = .4; look.sky = null; look.fogTint = null; look.rainTint = null;
    }
    // A solar eclipse never changes the weather. Broken cloud parts before the sun as the bite grows; under an overcast
    // the bitten disc shows through it (eclVeil), and only a storm or heavy rain hides it. A sun only bitten never
    // brings the night a full one does, but the day goes thin.
    var bite = SW.smooth01(0, .12, when.ecl || 0);
    if (bite > 0 && look) {
      var deck = SW.smooth01(.5, .7, look.cloud), part = when.eclMoon && when.eclMoon.type === 'total' ? 0 : SW.smooth01(.1, .8, when.ecl);
      when.eclVeil = bite * deck * (1 - SW.smooth01(.28, .55, look.dark)) * (1 - SW.smooth01(.3, .8, look.rain)) * (1 - .8 * SW.smooth01(.4, .9, look.fog));
      look = Object.assign({}, look, { cloud: look.cloud + (Math.min(look.cloud, .09) - look.cloud) * bite * (1 - deck), light: look.light * (1 - .5 * part), grey: Math.max(look.grey, .3 * part) });
    }
    // A change of weather rolls in: the look's layers and its unpaced dials fade across over FADE_S, and each paced
    // dial heads for the new weather itself at its own pace. A first frame, a jump in time or reduced motion shows the
    // new weather at once; a repaint with no time passed holds where it is. g is kept across frames, and across days
    // by the dock.
    var goal = look || LOOKS.blank(), gliding = !!(show && show.moving);
    var key = JSON.stringify(reading) + (moons.some(function (M) { return M.blood; }) ? ':blood' : '');
    if (g.key !== key) { g.from = live && g.shown ? g.shown : null; g.k = 0; g.key = key; }
    if (g.from && live) {
      g.k = Math.min(1, g.k + dt / LOOKS.FADE_S);
      look = LOOKS.blend(g.from, goal, g.k * g.k * (3 - 2 * g.k)); gliding = true;
      if (g.k >= 1) { g.from = null; look = goal; }
    } else g.from = null;
    g.shown = look || goal;
    var wx = g.wx;
    if (!wx || !live) { wx = g.wx = {}; GLIDE.forEach(function (d) { wx[d.n] = goal[d.n]; }); }
    else GLIDE.forEach(function (d) { wx[d.n] += (goal[d.n] - wx[d.n]) * (1 - Math.exp(-dt / d.ease)); if (Math.abs(goal[d.n] - wx[d.n]) > .005) gliding = true; });
    // How far the wind has carried things, added up as it changes, so a new wind turns the clouds round and never throws
    // them across the sky: s seconds of a plain breeze, g of this wind, c the same with a gale's extra for cloud, f the
    // fall of snow and d its drift. It blows the way the day's reading says, seen from where the view faces (the wind's
    // bearing is where it comes from; the sky's azimuths count from south), and to the right without one.
    var from = weatherSpec.wind && weatherSpec.wind.from, across = from == null ? 1 : Math.sin((from - cam) * SW.D2R);
    var side = (across < 0 ? -1 : 1) * (.45 + .55 * Math.abs(across)), run = g.run, went = run ? tSeconds - run.t : -1;
    if (!run || went < 0) { run = g.run = { t: 0, s: 0, g: 0, c: 0, f: 0, d: 0, side: side }; went = tSeconds; }
    run.side += (side - run.side) * (live ? 1 - Math.exp(-dt / 1.5) : 1);
    var gale = 1 + 1.6 * wx.wind, step = went * run.side;
    run.s += step; run.g += step * wx.wind; run.c += step * (.25 + wx.wind * (1 + 2.5 * wx.wind * wx.wind));
    run.f += went * gale; run.d += step * gale * (.13 + 1.21 * wx.wind + .25 * ((look || goal).slant || 0)); run.t = tSeconds;
    var Bd = g.bodies || (g.bodies = { funnel: { v: 0, spec: null } }), fun = Bd.funnel;
    // Each moon event showing today opens by its own progress, kept by its kind and moon; asked twice in a frame it
    // answers the same. One no longer showing is forgotten, so it opens again when it comes back.
    var EVS = g.events || (g.events = {}), seen = {};
    function opened(key) {
      if (seen[key] != null) return seen[key];
      var b = EVS[key] || (EVS[key] = { v: 0 });
      if (arrive(b, 1, live, dt, BODIES.moonEvent.s)) gliding = true;
      return (seen[key] = ease(b.v));
    }
    if (goal.funnel) fun.spec = goal.funnel;
    if (arrive(fun, goal.funnel ? 1 : 0, live, dt, BODIES.funnel.s)) gliding = true;
    // The funnel keeps its full strength while it moves; only the fade of step 2 is replaced.
    if (fun.v > 0 || (look && look.funnel)) look = Object.assign({}, look || goal, { funnel: fun.v > 0 && fun.spec ? fun.spec : null });
    var P = SW.paletteFor(altDeg, eve, look, wx, dark, false);
    // The sun's colour tints daylight, lightly overhead so blue stays blue.
    var sunHue = SW.sunHue(cal.sun);
    if (sunHue) {
      SW.tintPalette(P, sunHue.hex, sunHue.k * (1 - dark), ['hor', 'anti', 'clit', 'glow']);
      SW.tintPalette(P, sunHue.hex, sunHue.k * .3 * (1 - dark), ['zen', 'mid']);
    }
    if (blackK > 0) SW.tintPalette(P, '#3a2560', .4 * blackK, ['zen', 'mid', 'hor', 'anti', 'clit', 'glow']);
    if (overlay.magic) SW.tintPalette(P, '#8a5fe0', .3 * opened('magic'), ['zen', 'mid', 'hor', 'anti', 'clit', 'cshade', 'h0', 'h1', 'h2', 'h3']);

    var st = {
      P: P, L: L, W: model.width, H: model.height, restH: model.restH || 0, wx: wx, run: run, t: tSeconds, look: look, rm: !!model.reduced, almanac: false,
      sun: sun, sp: sp, alt: sun.alt, altEff: altDeg, altSun: sunDeg, dark: dark, R: R, sunHue: sunHue, sunStyle: sunStyle, blackSun: blackK,
      cal: cal, tNow: tCont, skym: skym, ecl: when.ecl || 0, eclMoon: when.eclMoon, eclVeil: when.eclVeil || 0,
      moons: moons, cam: cam, sidereal: SW.mod((sun.H + sun.lon) / SW.D2R, 360),
      landSeed: model.landSeed, land: cal.sky_land, season: seasonOf(cal), overlay: overlay, fxItems: [], eve: eve,
      weatherLabel: place && !place.weather ? place.label + ' · ' + (weatherSpec.label || 'Clear skies') : weatherSpec.label || 'Clear skies',
      // How fast the sky is moving: below 1 while it comes to rest, when lightning fades rather than freezing mid-flash.
      motion: window.MotionRest ? window.MotionRest.speed() : 1
    };
    // What the painted sky adds: the scene's light, then the day's events
    // and the look's moving things (meteors, aurora, an eclipsed moon).
    st.sl = window.SkyFX.sceneLight(st, P);
    EV.apply(st, dayEvents);
    // How far the funnel still is beyond the right edge, as a share of the width.
    st.funnelOff = (1 - ease(fun.v)) * .62;
    st.moons.forEach(function (M) {
      if (!M.up) return;
      var id = M.mo.id, e, sh = M.i >= 0 && st.shadows[M.i];
      // The world's shadow darkens across the moon; a blood moon swells and reddens with it.
      if (sh) { e = opened('shadow:' + id); st.shadows[M.i] = [sh[0], sh[1], sh[2], sh[3] * e]; M.shadowCover = (M.shadowCover || 0) * e; }
      if (M.blood) {
        e = opened('shadow:' + id); var swell = (1 + (BLOOD_SIZE - 1) * e) / BLOOD_SIZE; M.r *= swell; M.sr *= swell; M.bloodK = (M.bloodK || 1) * e;
        if (st.bloodMoon && st.bloodMoon.M === M) st.bloodMoon = { M: M, k: st.bloodMoon.k * e };
      }
      if (M.conj) M.conj *= opened('conj:' + id);
      // A harvest moon swells to its size and warms.
      if (overlay.harvest[id]) {
        e = opened('harvest:' + id);
        var grow = (1 + .18 * e) / 1.18; M.r *= grow; M.sr *= grow;
        if (M.warm) M.warm = [M.warm[0], M.warm[1] * e];
        st.fxItems.forEach(function (f) { if (f.shape === 'warm' && f.x === M.x && f.y === M.y) { f.k *= e; f.r *= grow; } });
      }
    });
    // A magic night comes up with its violet sky.
    if (overlay.magic) st.fxItems.forEach(function (f) { if (f.shape === 'aura') { f.k *= opened('magic'); f.M.warm = [f.M.warm[0], .7 * opened('magic')]; } });
    Object.keys(EVS).forEach(function (k) { if (seen[k] == null) delete EVS[k]; });
    st.pace = motionOf(st);
    // A change rolling in is painted at the full rate, so it never steps.
    st.gliding = gliding;
    if (gliding && st.pace) st.pace = 2;
    return st;
  }
  // seasonOf(cal): the season the land wears on the day shown ('autumn', 'winter', or '' for its everyday look), by the
  // spans the server worked out.
  function seasonOf(cal) {
    var day = cal.current_month * 10000 + cal.current_day, now = (cal.sky_seasons || []).filter(function (w) {
      var from = w.start_month * 10000 + w.start_day, to = w.end_month * 10000 + w.end_day;
      return from <= to ? day >= from && day <= to : day >= from || day <= to;
    });
    return now.length ? now[now.length - 1].season : '';
  }
  // motionOf(st): how much the painted sky moves — 2 when something visibly
  // moves (particles, rain and snow, meteors, a storm, aurora, a bleeding moon), 1 when only clouds drift and stars twinkle, 0 under reduced
  // motion.
  function motionOf(st) {
    if (st.rm) return 0;
    var lk = st.look, moving = !!(st.met.length || st.aur.length || (st.comets && st.comets.length) || st.bloodMoon || st.fxItems.some(function (f) { return !f.still; }) || st.airs.length ||
      st.moons.some(function (M) { return M.conj && M.up; }) ||
      (lk && (lk.parts.length || lk.rain + lk.snow + lk.hail > .04 || lk.storm > .1 || lk.air.length || lk.fire.length || lk.sigils.length || lk.funnel)));
    return moving ? 2 : 1;
  }
  function PROJ_at(L, alt, az) { return SW.PROJ.at(L, alt, az); }
  // Today's events from a month's list: those on today, and a one-off event
  // whose days run over today (a comet's weeks, an aurora's nights). The
  // calendar page works this out itself, repeats included.
  function eventsToday(cal, events) {
    var now = SW.dayIndex(cal, cal.current_year, cal.current_month, cal.current_day);
    return (events || []).filter(function (e) {
      if (e.year === cal.current_year && e.month === cal.current_month && e.day === cal.current_day) return true;
      if (e.is_recurring || e.end_year == null || e.end_month == null || e.end_day == null) return false;
      return SW.dayIndex(cal, e.year, e.month, e.day) <= now && now <= SW.dayIndex(cal, e.end_year, e.end_month, e.end_day);
    });
  }

  // paceOf(state): how often the sky must be painted. The painted sky
  // moves as motionOf says; the basic sky moves only while
  // a change of weather rolls in or an event opens.
  function paceOf(state) {
    if (window.SkyGL && window.SkyGL.available()) return state.pace;
    return !state.rm && state.gliding ? 2 : 0;
  }
  // paintSky: the painted sky when it can be had, the basic sky otherwise.
  // hold is the sky's owner: hold.glHost, an element behind ctx's canvas,
  // shows the painter's own canvas, so the picture is never copied. The first
  // painted frame comes up through the basic sky it takes over from.
  var RISE_S = .5;
  function paintSky(ctx, hold, st, dpr, oy, moving) {
    if (!window.SkyGL || !window.SkyGL.paint(ctx, hold, st, dpr, oy, moving)) {
      window.Sky2D.draw(ctx, st, dpr, oy);
      hold.basic = true; hold.rise = null;
      return '2d';
    }
    var t = performance.now() / 1000;
    if (hold.basic && !st.rm) {
      var cv = document.createElement('canvas'); cv.width = ctx.canvas.width; cv.height = ctx.canvas.height;
      window.Sky2D.draw(cv.getContext('2d'), st, dpr, oy);
      hold.rise = { cv: cv, t: t };
    }
    hold.basic = false;
    if (hold.rise) {
      var k = 1 - (t - hold.rise.t) / RISE_S;
      if (k <= 0) hold.rise = null;
      else { ctx.save(); ctx.setTransform(1, 0, 0, 1, 0, 0); ctx.globalAlpha = k * k * (3 - 2 * k); ctx.drawImage(hold.rise.cv, 0, 0); ctx.restore(); st.pace = 2; }
    }
    return 'gl';
  }
  // glHost(sky): the element the painter's canvas is shown in, behind the
  // sky's own canvas, which is left for what lies over the picture.
  function glHost(sky) {
    var d = document.createElement('div');
    d.setAttribute('aria-hidden', 'true');
    d.style.cssText = 'position:absolute;inset:0;overflow:hidden;z-index:-1;pointer-events:none';
    sky.style.isolation = 'isolate';
    sky.appendChild(d);
    return d;
  }
  // A moving sky is painted at most this often: weather reads as smooth at 30
  // frames a second, and a phone's battery feels the difference.
  var FRAME_MS = 1000 / 30 - 4;

  // The moon that lights the sky most: the fullest, weighted by its size.
  function brightestMoon(st) {
    return st.moons.filter(function (m) { return m.up && m.m.alt > 0; })
      .sort(function (a, b) { return b.m.lit * (b.mo.size || 1) - a.m.lit * (a.mo.size || 1); })[0] || null;
  }

  // The sky in words: weather, the brightest moon and its phase, the time.
  function describe(model, st) {
    var cal = model.calendar, bits = [st.weatherLabel], b = brightestMoon(st);
    if (b) bits.push(b.mo.name + ' – ' + (b.mo.phase_mode === 'manual' ? handWord(cal, b.mo) : phaseName(b.m.p)));
    bits.push(hhmm(cal.current_hour || 0, cal.current_minute || 0));
    return bits.join(' · ');
  }

  function Instance(el) {
    this.el = el;
    this.chip = el.querySelector('.skychip');
    this.chipSw = el.querySelector('.skychip .sw');
    this.chipText = el.querySelector('.skychip-text');
    this.wrap = el.querySelector('.skywrap');
    this.sky = el.querySelector('.sky');
    this.canvas = el.querySelector('.sky canvas');
    this.caption = el.querySelector('.skycap');
    this.ctx = this.canvas.getContext('2d');
    this.glHost = glHost(this.sky);
    this.model = null;
    this.open = false;
    this.onScreen = true;
    this.dpr = Math.max(1, Math.min(2, window.devicePixelRatio || 1));
    this.reduced = reducedMotion();
    this._boundKeydown = this.onKeydown.bind(this);
    this._boundClick = this.toggle.bind(this);
    this._boundResize = this.onResize.bind(this);
    this._refreshTimer = null;
  }
  Instance.prototype.init = function () {
    var self = this;
    this.chip.addEventListener('click', this._boundClick);
    this.el.addEventListener('keydown', this._boundKeydown);
    window.addEventListener('resize', this._boundResize);
    if ('IntersectionObserver' in window) {
      this.io = new IntersectionObserver(function (es) { es.forEach(function (e) { self.onScreen = e.isIntersecting; }); }, { threshold: 0 });
      this.io.observe(this.sky);
    }
    // The painted sky becoming ready, or giving way to the basic one, repaints.
    this._glChange = function () { if (self.open) self.renderNow(); };
    if (window.SkyGL) window.SkyGL.onChange(this._glChange);
    this.load();
    this._unfollow = follow(this.el.getAttribute('data-campaign-id'), function () { self.load(); });
    // A slow drift check even while closed, so the chip swatch and caption
    // never go stale across a long-open page (the world clock advances).
    this._refreshTimer = window.setInterval(function () { self.refreshPalette(); }, 60000);
  };
  Instance.prototype.destroy = function () {
    this.chip.removeEventListener('click', this._boundClick);
    this.el.removeEventListener('keydown', this._boundKeydown);
    if (window.SkyGL) { window.SkyGL.offChange(this._glChange); window.SkyGL.release(this); }
    window.removeEventListener('resize', this._boundResize);
    if (this._unfollow) this._unfollow();
    this.gone = true;
    if (this.io) this.io.disconnect();
    if (this._refreshTimer) window.clearInterval(this._refreshTimer);
    LOOP.remove(this);
  };
  Instance.prototype.load = function () {
    var self = this, cid = this.el.getAttribute('data-campaign-id'), calid = this.el.getAttribute('data-calendar-id');
    var fetchJSON = getJSON;
    fetchJSON('/campaigns/' + cid + '/calendars/' + calid).then(function (cal) {
      var y = cal.current_year, m = cal.current_month;
      return Promise.all([
        fetchJSON('/campaigns/' + cid + '/calendars/' + calid + '/events?year=' + y + '&month=' + m),
        fetchDayWeather(cid, calid, cal)
      ]).then(function (got) {
        if (self.gone) return;
        var events = got[0], prev = self.model;
        var todayEvents = eventsToday(cal, events);
        self.model = { calendar: cal, todayEvents: todayEvents, dayWeather: got[1], skym: SW.makeSkym(cal), landSeed: hashSeed(calid), width: 0, height: 0, glide: prev ? prev.glide : null };
        stirFor(prev, self.model);
        self.onDataReady();
      });
    }).catch(function (err) {
      // A re-read that fails leaves the sky that is showing.
      if (self.gone || self.model) return;
      self.caption.textContent = 'The sky could not be reached.';
      if (window.console) console.error('[sky-pane] load failed', err);
    });
  };
  Instance.prototype.onDataReady = function () {
    this.refreshPalette();
    if (this.open) this.renderNow();
  };
  // refreshPalette: cheap — no canvas paint — just recomputes the chip's
  // two-colour swatch and its caption text, so a closed pane still reflects
  // "the sky now" (the mockup's own promise for the chip) without running
  // the render loop while nothing is visible.
  Instance.prototype.refreshPalette = function () {
    if (!this.model) return;
    // A copy without the glide, so a refresh never cuts short a change that is rolling in.
    var m = this.model, st = buildState({ calendar: m.calendar, todayEvents: m.todayEvents, dayWeather: m.dayWeather, skym: m.skym, landSeed: m.landSeed, width: m.width, height: m.height, reduced: m.reduced }, 0);
    var hexOf = function (lin) { return LOOKS.linHex(lin); };
    this.chipSw.style.background = 'linear-gradient(' + hexOf(st.P.zen) + ',' + hexOf(st.P.hor) + ')';
    var cal = this.model.calendar;
    this.chipText.textContent = hhmm(cal.current_hour || 0, cal.current_minute || 0);
    this.caption.textContent = describe(this.model, st);
  };
  Instance.prototype.onResize = function () {
    clearTimeout(this._resizeT);
    var self = this;
    this._resizeT = setTimeout(function () {
      if (!self.open) return;
      self.resizeCanvas();
      // Setting canvas.width/height (inside resizeCanvas, on an actual size
      // change) clears the canvas per the HTML canvas spec. Nothing redraws
      // it afterward unless the shared render loop happens to be running —
      // and the basic sky only runs it while something is changing
      // (see paceOf) — so a resize/rotation would otherwise leave the sky
      // blank until the next such effect. Force one paint here instead.
      self.render(self.reduced ? 0 : clock());
    }, 100);
  };
  Instance.prototype.resizeCanvas = function () {
    var w = this.sky.clientWidth, h = this.sky.clientHeight;
    if (!w || !h) return;
    var W = Math.max(1, Math.round(w * this.dpr)), H = Math.max(1, Math.round(h * this.dpr));
    if (this.canvas.width !== W || this.canvas.height !== H) { this.canvas.width = W; this.canvas.height = H; }
    if (this.model) { this.model.width = w; this.model.height = h; }
  };
  // render(t, looping): one frame. In the loop, a sky that only drifts is
  // painted at a low idle rate rather than every frame.
  Instance.prototype.render = function (tSeconds, looping) {
    if (!this.model || !this.open) return;
    if (!this.model.width) this.resizeCanvas();
    if (!this.model.width) return;
    if (looping && tSeconds - (this.lastPaint || 0) < (this.pace === 1 ? IDLE_S : FRAME_MS / 1000)) return;
    var dt = this.lastPaint ? tSeconds - this.lastPaint : 0;
    this.lastPaint = tSeconds;
    this.model.reduced = this.reduced;
    var st = buildState(this.model, tSeconds, dt);
    this.ctx.setTransform(1, 0, 0, 1, 0, 0);
    this.ctx.clearRect(0, 0, this.canvas.width, this.canvas.height);
    paintSky(this.ctx, this, st, this.dpr, 0, !!looping);
    var pace = this.reduced ? 0 : paceOf(st);
    if (pace !== this.pace) { this.pace = pace; if (pace) LOOP.add(this); else LOOP.remove(this); }
  };
  Instance.prototype.renderNow = function () {
    this.resizeCanvas();
    this.lastPaint = 0;
    this.render(this.reduced ? 0 : clock());
  };
  Instance.prototype.toggle = function () {
    if (this.open) this.close(); else this.openPane();
  };
  Instance.prototype.openPane = function () {
    if (this.open) return;
    this.open = true;
    this.chip.setAttribute('aria-expanded', 'true');
    // The room changes at once — no transition on height/display, ever.
    this.wrap.classList.add('sky-open');
    if (this.reduced) {
      this.sky.classList.add('sky-reveal');
      this.renderNow();
      return;
    }
    // Force layout so the browser sees the closed clip-path before we
    // animate to the open one (otherwise the two writes coalesce and there
    // is nothing to transition).
    void this.sky.offsetHeight;
    var self = this;
    requestAnimationFrame(function () { self.sky.classList.add('sky-reveal'); });
    this.renderNow();
  };
  Instance.prototype.close = function () {
    if (!this.open) return;
    this.open = false;
    this.chip.setAttribute('aria-expanded', 'false');
    this.sky.classList.remove('sky-reveal');
    LOOP.remove(this); this.pace = 0;
    var self = this, doneAfter = this.reduced ? 0 : 320;
    var finish = function () {
      if (self.open) return;
      self.wrap.classList.remove('sky-open');
      // Closed, the painter's canvas goes to another sky on the page.
      if (window.SkyGL && self.glOn) window.SkyGL.release(self);
    };
    window.setTimeout(finish, doneAfter);
    if (this.el.contains(document.activeElement) && document.activeElement !== this.chip) {
      try { this.chip.focus({ preventScroll: true }); } catch (e) {}
    }
  };
  Instance.prototype.onKeydown = function (e) {
    if (e.key === 'Escape' && this.open) {
      e.preventDefault();
      this.close();
      try { this.chip.focus({ preventScroll: true }); } catch (err) {}
    }
  };

  // ── Scoped styles. Ported layout from sky-widget.css (the design
  // contract), values re-mapped onto Chronicle's own design tokens
  // (static/css/input.css's --color-*/--ease-*/--dur-* family) instead of
  // the mockup's own --ink/--paper/--edge names, so the pane matches the
  // rest of the app in both themes without a second palette to maintain.
  // .dsky/.dscrub/.dwx/.dcard (the day-card weather band + its grow
  // interaction) are ported here too, at the CSS layer only, ahead of need:
  // the calendar docks its sky through SkyPane.Dock above, with its own
  // markup and styles (calendar-view.css), and its day card has no sky band
  // yet (TODO(#833)).
  //
  // Declared BEFORE Chronicle.register below, not after: every script here
  // loads with `defer`, and a deferred script executes once the document is
  // already "interactive" — so Chronicle.register's own mount scan (it
  // mounts any matching element immediately when the DOM isn't still
  // "loading", see boot.js) runs SYNCHRONOUSLY as part of evaluating this
  // very statement, calling injectStyles() before a `var` declared further
  // down this same file would exist. That was a real, shipped bug: the
  // hoisted-but-unassigned SKY_PANE_CSS read as undefined,
  // `style.textContent = undefined` silently became an empty string
  // (confirmed in Chromium — assigning undefined does NOT stringify to the
  // word "undefined"), and injectStyles()'s own guard (return early once
  // #sky-pane-styles exists) meant the pane never got a second chance: the
  // ENTIRE scoped stylesheet below was permanently empty on every real page
  // load, in every browser — the widget worked (fetch, render, toggle
  // state) but rendered fully unstyled. Caught by
  // test/e2e/sky_pane.spec.mjs's real-browser assertion that the closed
  // pane's computed height is 0. ──
  var SKY_PANE_CSS = [
    // container-name "cal" reuses the design contract's own container name
    // (.cal in sky-widget.css) so the phone rule below matches whether this
    // pane sits standalone (a dashboard/entity block, establishing its own
    // container) or, if a future caller nests it inside a real .cal
    // calendar card, that becomes the nearest match instead — either way
    // `cqw` below resolves against a real size container, never falling
    // back to 0.
    '.skypane{display:block;border-radius:var(--shape-r-panel,12px);overflow:hidden;background:var(--color-card-bg);box-shadow:var(--elev-resting);container-type:inline-size;container-name:cal;}',
    '.skypane-bar{display:flex;align-items:center;justify-content:space-between;gap:10px;padding:8px 12px;}',
    '.skypane-title{font-weight:600;font-size:12px;line-height:1;font-family:var(--font-serif,inherit);color:var(--color-text-primary);}',
    // The opener is a tab, the standard's weight for a drawer: small capitals with a hairline under them and up the
    // side the sky hangs from, no fill, box or lift.
    '.skychip{display:inline-flex;align-items:center;gap:6px;padding:4px 10px 3px 8px;font-weight:600;font-size:11px;line-height:1.2;letter-spacing:.08em;text-transform:uppercase;font-family:inherit;color:var(--color-text-secondary,var(--color-text-body));background:none;border:0;border-left:1px solid var(--color-border);border-bottom:1px solid var(--color-border);border-radius:0;cursor:pointer;}',
    '.skychip:hover{color:var(--color-text-primary);}',
    '.skychip:focus-visible{outline:2px solid var(--color-text-primary);outline-offset:2px;}',
    '.skychip[aria-expanded="true"]{color:var(--color-text-primary);border-color:var(--color-text-primary);}',
    '.skychip .sw{width:9px;height:9px;border-radius:50%;flex:none;box-shadow:inset 0 0 0 1px rgba(0,0,0,.14);background:linear-gradient(#35507f,#9fb2d4);}',
    '.skychip-text{font-variant-numeric:tabular-nums;white-space:nowrap;}',
    '.skywrap{position:relative;height:0;overflow:hidden;--skyH:clamp(100px,32cqw,180px);}',
    '.skywrap.sky-open{height:var(--skyH);}',
    '.sky{position:relative;width:100%;height:var(--skyH);visibility:hidden;clip-path:inset(100% 0 0 0);transition:clip-path var(--dur-large,280ms) var(--ease-out,ease);}',
    '.skywrap.sky-open .sky{visibility:visible;}',
    '.skywrap.sky-open .sky.sky-reveal{clip-path:inset(0 0 0 0);}',
    '.sky canvas{position:absolute;inset:0;width:100%;height:100%;display:block;}',
    '.skycap{position:absolute;left:8px;bottom:6px;margin:0;font-size:11px;line-height:1.3;color:#f2f4fa;text-shadow:0 1px 2px rgba(0,0,0,.55);pointer-events:none;}',
    '@container cal (max-width:600px){.skywrap{--skyH:clamp(100px,14cqw,166px);}}',
    '@media (max-width:600px){.skywrap{--skyH:clamp(100px,14cqw,166px);}}',
    /* ── Day card: ready to wire in, but unused until the calendar's day
       card gets its own sky band (TODO(#833)). ── */
    '.dcard{position:relative;width:100%;max-width:340px;}',
    '.dsky{position:relative;height:80px;cursor:pointer;border:0;padding:0;display:block;width:100%;background:none;}',
    '.dsky canvas{position:absolute;left:0;top:0;width:100%;height:100%;display:block;}',
    '.dsky:focus-visible{outline:2px solid var(--color-text-primary);outline-offset:-2px;}',
    '.dscrub{padding:10px 14px 4px;}',
    '.dwx{display:flex;align-items:center;gap:8px;width:100%;margin-top:8px;padding:8px 10px;border-radius:10px;background:var(--color-bg-tertiary);font:500 12.5px/1.3 inherit;color:var(--color-text-primary);border:0;cursor:pointer;}',
    '.dwx:hover{box-shadow:inset 0 0 0 1px var(--color-border);}',
    '.dwx:focus-visible{outline:2px solid var(--color-text-primary);outline-offset:2px;}',
    '@container cal (max-width:600px){.dcard{max-width:100%;}}'
  ].join('\n');

  // ── The sky docked over a calendar's month (#830). The calendar builds the
  // markup (the pane flush at the top of its card, the Sky chip in its
  // header) and hands it here; this draws the sky and folds it.
  //
  // The fold, as signed: at the first frame the pane takes (or gives up) its
  // room; the card rides a transform so its top edge stays put and a clip
  // hides what is not there yet; the sky is drawn whole into the strip that
  // shows, its lower edge riding the header, like a shade rolling into the
  // chip. Reduced motion only fades. Frames run only while something moves:
  // folded, at rest, off screen or in a hidden tab, nothing is drawn. ──
  var FOLD_KEY = 'chronicle.calendar.sky';
  function readFolded() { try { return window.localStorage.getItem(FOLD_KEY) === 'folded'; } catch (e) { return false; } }
  function writeFolded(folded) {
    try { if (folded) window.localStorage.setItem(FOLD_KEY, 'folded'); else window.localStorage.removeItem(FOLD_KEY); }
    catch (e) { /* a private window: not remembered */ }
  }

  // When the browser struggles with the moving sky, the sky folds itself away
  // and, for the rest of the visit, opens only as a still picture. The verdict
  // lives in sessionStorage, not beside the player's own fold choice, so a bad
  // evening never hides the sky for good. Firefox tells a page nothing about
  // its memory, so slow frames are the signal there (memory pressure shows as
  // garbage-collection pauses); where the browser does report its JS heap, a
  // heap close to its limit counts as well.
  var TROUBLE_KEY = 'chronicle.calendar.sky.still';
  var TROUBLE = { WINDOW: 60, SLOW_MS: 40, STALL_MS: 250, STALLS: 3, GAP_MS: 400, GAPS: 5, HEAP: .85, HEAP_EVERY_MS: 20000 };
  function readTrouble() { try { return window.sessionStorage.getItem(TROUBLE_KEY) || ''; } catch (e) { return ''; } }
  function writeTrouble(why) { try { window.sessionStorage.setItem(TROUBLE_KEY, why); } catch (e) { /* not remembered */ } }
  function troubleTitle(why) { return 'Fold or open the sky. It is held still for this visit because this browser was struggling (' + why + ').'; }
  function heapNearLimit() {
    var m = window.performance && performance.memory;
    return !!(m && m.jsHeapSizeLimit && m.usedJSHeapSize / m.jsHeapSizeLimit > TROUBLE.HEAP);
  }

  // Opening springs with a little give; closing is critically damped and
  // stiffer, so it settles sooner without passing its mark.
  function spring(sp, dt, opening) {
    var k = opening ? 240 : 900, z = opening ? .8 : 1, c = 2 * Math.sqrt(k) * z, n = Math.max(1, Math.ceil(dt / (1 / 240))), h = dt / n;
    for (var i = 0; i < n; i++) { sp.v += (k * (sp.target - sp.e) - c * sp.v) * h; sp.e += sp.v * h; }
    if (Math.abs(sp.target - sp.e) < .0012 && Math.abs(sp.v) < .015) { sp.e = sp.target; sp.v = 0; sp.on = false; }
  }
  function px(v) { return (Math.round(v * 100) / 100) + 'px'; }
  // The card's clip while it travels: its top edge rounded like the card,
  // open to the sides and below so its shadow still shows. g is the card's
  // size and corner, measured once per fold.
  function cardGeo(el) { return { W: el.offsetWidth, H: el.offsetHeight, r: parseFloat(getComputedStyle(el).borderTopLeftRadius) || 0 }; }
  function clipTop(g, top) {
    var W = g.W, H = g.H, r = g.r, s = 40, t = Math.round(top * 100) / 100;
    return 'path("M0 ' + (t + r) + (r ? ' A' + r + ' ' + r + ' 0 0 1 ' + r + ' ' + t : '') + ' H' + (W - r) + (r ? ' A' + r + ' ' + r + ' 0 0 1 ' + W + ' ' + (t + r) : '') +
      ' H' + (W + s) + ' V' + (H + s) + ' H' + (-s) + ' V' + (t + r) + ' Z")';
  }
  // The pane's height: 14% of the card's width, at least 100px (a phone's
  // compact strip) and at most 166px. Set from here because the card cannot
  // be a size container: its phone sheets are position:fixed.
  function paneHeight(w) { return Math.round(SW.clamp(w * .14, 100, 166)); }

  // o: {card, wrap (.skywrap holding .sky > canvas), chip (holding .sw),
  //     seed, name, campaignId + calendarId (to read the day's own weather;
  //     without them the calendar's current weather shows), followers() → elements below the card that ride with it,
  //     before() → called as a fold starts, travel() → false to fold without
  //     moving the card, say(text), overlay(ctx, state, dpr, y) → draws over
  //     each frame, such as the hand controls' ring on the chosen body}. Throws when there is nothing to draw with.
  function Dock(o) {
    var self = this;
    this.o = o;
    this.card = o.card; this.wrap = o.wrap; this.chip = o.chip;
    this.sky = o.wrap.querySelector('.sky');
    this.canvas = this.sky.querySelector('canvas');
    this.sw = o.chip.querySelector('.sw');
    this.ctx = this.canvas.getContext('2d');
    if (!this.ctx || !window.Sky2D || !SW || !LOOKS || !EV || !window.SkyFX) throw new Error('sky: nothing to draw with');
    this.glHost = glHost(this.sky);
    this.rm = reducedMotion();
    this.dpr = Math.max(1, Math.min(2, window.devicePixelRatio || 1));
    this.model = null; this.pace = 0; this.tmo = 0; this.W = 0; this.H = 0; this.raf = 0; this.lastT = 0; this.onScreen = true;
    this.trouble = readTrouble();
    this.frames = []; this.stalls = 0; this.gaps = 0; this.heapAt = 0;
    var open = !readFolded() && !this.trouble;
    this.S = { target: open ? 1 : 0, e: open ? 1 : 0, v: 0, on: false, layout: open, fade: 1, lastE: open ? 1 : 0 };
    this.wrap.classList.toggle('open', open);
    this.chip.setAttribute('aria-expanded', String(open));
    if (this.trouble) this.chip.title = troubleTitle(this.trouble);
    this._tick = function (tMs) { self.tick(tMs); };
    this._click = function () { self.fold(!self.S.layout); };
    this._vis = function () { self.kick(); };
    // Back from rest: start drawing again.
    if (window.MotionRest) window.MotionRest.onWake(this._vis);
    // The painted sky becoming ready, or giving way to the basic one, repaints.
    this._glChange = function () { self.frames = []; self.stalls = 0; if (self.S.layout && !self.S.on) self.paint(clock(), 0, self.H); self.kick(); };
    if (window.SkyGL) window.SkyGL.onChange(this._glChange);
    this.chip.addEventListener('click', this._click);
    document.addEventListener('visibilitychange', this._vis);
    if ('ResizeObserver' in window) {
      this.ro = new ResizeObserver(function () { if (self.wrap.clientWidth !== self.W) self.resized(); });
      this.ro.observe(this.wrap);
    } else {
      this._resize = function () { self.resized(); };
      window.addEventListener('resize', this._resize);
    }
    if ('IntersectionObserver' in window) {
      this.io = new IntersectionObserver(function (es) { es.forEach(function (e) { self.onScreen = e.isIntersecting; }); self.kick(); }, { threshold: 0 });
      this.io.observe(this.sky);
    }
    this.measure();
  }
  Dock.prototype.measure = function () {
    var W = this.wrap.clientWidth;
    if (!W) return false;
    var H = paneHeight(W), bw = Math.round(W * this.dpr), bh = Math.round(H * this.dpr);
    if (H !== this.H) this.wrap.style.setProperty('--skyH', H + 'px');
    this.W = W; this.H = H;
    if (this.canvas.width !== bw || this.canvas.height !== bh) { this.canvas.width = bw; this.canvas.height = bh; }
    return true;
  };
  // The day the sky shows: the calendar as this viewer may see it, and that
  // day's events. Players only ever get today as it is from here.
  Dock.prototype.setDay = function (cal, events) {
    // A new day keeps the weather it is rolling from, so a change rolls in.
    var self = this, prev = this.model, glide = prev ? prev.glide : null;
    // The same day keeps its reading while a fresh one loads.
    var same = prev && prev.calendar.current_year === cal.current_year && prev.calendar.current_month === cal.current_month && prev.calendar.current_day === cal.current_day;
    this.model = { calendar: cal, todayEvents: events || [], dayWeather: same ? prev.dayWeather : null, skym: SW.makeSkym(cal), landSeed: hashSeed(this.o.seed), width: 0, height: 0, reduced: this.rm, glide: glide };
    stirFor(prev, this.model);
    this.redraw();
    // A new time on the same day (a preview's time of day) keeps the reading it has.
    var day = [cal.current_year, cal.current_month, cal.current_day].join('-');
    if (same && this._wxDay === day) return;
    this._wxDay = day;
    var tok = this._wxTok = (this._wxTok || 0) + 1;
    // A failed read keeps the reading the day already has.
    var failed = {};
    if (this.o.campaignId && this.o.calendarId) fetchDayWeather(this.o.campaignId, this.o.calendarId, cal, failed).then(function (w) {
      if (w === failed || tok !== self._wxTok || !self.model || JSON.stringify(w) === JSON.stringify(self.model.dayWeather)) return;
      self.model.dayWeather = w;
      stirFor(prev && { key: self.model.key }, self.model);
      // The first reading is what the sky was all along, not a change to roll in.
      if (!prev) self.model.glide = null;
      self.redraw();
    });
  };
  // Reads the shown day's weather again, for a page that has just saved
  // weather: setDay keeps a day's reading, so without this the sky shows the
  // old weather until a reload. The new weather rolls in like any change.
  Dock.prototype.refreshWeather = function () {
    if (this.destroyed || !this.model) return;
    this._wxDay = null;
    this.setDay(this.model.calendar, this.model.todayEvents);
  };
  // Re-reads the model into the chip, the pace and (when it rests open) the sky.
  Dock.prototype.redraw = function () {
    if (this.destroyed) return;
    // Held still, no frames will carry a change through, so it shows at once.
    if (this.trouble) this.model.glide = null;
    var m = this.model;
    var st = buildState({ calendar: m.calendar, todayEvents: m.todayEvents, dayWeather: m.dayWeather, skym: m.skym, landSeed: m.landSeed, width: this.W || 640, height: this.H || 120, reduced: this.rm }, 0);
    this.pace = paceOf(st);
    this.label(st);
    if (this.measure() && this.S.layout && !this.S.on) this.paint(clock(), 0, this.H);
    this.kick();
  };
  // The chip's swatch is the sky now, in two colours, with its brightest body
  // as a dot; the sky's own name says the same in words.
  Dock.prototype.label = function (st) {
    var src = st.alt > 0 ? st.sp : brightestMoon(st), body = st.alt > 0 ? 'rgba(255,236,190,.95)' : 'rgba(230,236,248,.9)';
    var dot = src ? 'radial-gradient(circle at ' + SW.clamp(src.x / st.W * 100, 20, 80).toFixed(0) + '% ' + SW.clamp(src.y / st.H * 100, 22, 70).toFixed(0) + '%,' + body + ' 0 2px,transparent 2.6px),' : '';
    this.sw.style.setProperty('--sw', dot + 'linear-gradient(' + LOOKS.linHex(st.P.zen) + ',' + LOOKS.linHex(st.P.hor) + ')');
    this.sky.setAttribute('aria-label', 'The sky over ' + (this.o.name || 'the world') + ' now. ' + describe(this.model, st));
  };
  // Draws the whole sky into the strip [y, y+h) of the pane, snapped to
  // device pixels, and clears the rest.
  Dock.prototype.paint = function (t, y, h) {
    if (!this.model || !this.W) return;
    var d = this.dpr, y0 = Math.round(y * d) / d, h0 = Math.round((y + h) * d) / d - y0;
    this.ctx.setTransform(1, 0, 0, 1, 0, 0);
    this.ctx.clearRect(0, 0, this.canvas.width, this.canvas.height);
    if (h0 < 2) return;
    this.model.width = this.W; this.model.height = h0; this.model.restH = this.H;
    var dt = this.lastPaint ? t - this.lastPaint : 0;
    this.lastPaint = t;
    var st = buildState(this.model, this.rm ? 0 : t, dt);
    paintSky(this.ctx, this, st, d, y0, !!this.looping);
    this.pace = paceOf(st);
    this.lastSt = st; this.lastY = y0;
    if (this.o.overlay) this.o.overlay(this.ctx, st, d, y0);
  };
  // The body drawn under a point of the pane (CSS pixels from its top-left):
  // 'sun', a moon's id, or null. Read from the last frame, so it matches
  // what the viewer clicked; nothing while the pane is folded or folding.
  Dock.prototype.bodyAt = function (x, y) {
    var st = this.lastSt, hit = null;
    if (!st || !this.S.layout || this.S.on) return null;
    y -= this.lastY || 0;
    st.moons.forEach(function (M) { if (M.up && Math.hypot(M.x - x, M.y - y) <= Math.max(16, M.r * 1.4)) hit = M.mo.id; });
    if (hit == null && st.alt > -.02 && Math.hypot(st.sp.x - x, st.sp.y - y) <= Math.max(18, st.R * 1.7)) hit = 'sun';
    return hit;
  };
  // Which bodies are above the horizon in the last frame: 'sun' and moon ids.
  Dock.prototype.bodiesUp = function () {
    var st = this.lastSt, up = {};
    if (!st) return up;
    st.moons.forEach(function (M) { if (M.up) up[M.mo.id] = true; });
    if (st.alt > -.02) up.sun = true;
    return up;
  };
  // auto: the sky folding itself, which leaves the player's own choice alone.
  Dock.prototype.fold = function (open, auto) {
    var S = this.S, target = open ? 1 : 0;
    if (target === S.target && (S.on || S.e === target)) return;
    if (this.o.before) this.o.before();
    S.target = target;
    // The first frame: the room changes at once; transforms hold everything where it was.
    this.wrap.classList.toggle('open', open); S.layout = open;
    this.chip.setAttribute('aria-expanded', String(open));
    if (!auto) writeFolded(!open);
    // A browser already struggling is not asked to run the fold's frames too.
    var travel = !this.rm && !this.trouble && !document.hidden && (!this.o.travel || this.o.travel());
    if (travel) S.on = true;
    else { S.e = target; S.v = 0; S.on = false; S.fade = open && this.rm ? 0 : 1; }
    this.measure();
    this.geo = cardGeo(this.card);
    this.apply(clock());
    this.kick();
    if (this.o.say) this.o.say(open ? (this.trouble ? 'Sky open, held still' : 'Sky open') : 'Sky folded into its chip');
  };
  // Moving frames are watched for trouble: how long a paint takes, how long
  // the browser leaves between frames, and the heap where it is reported.
  Dock.prototype.watch = function (paintMs, gapMs) {
    if (this.trouble) return;
    this.stalls = paintMs > TROUBLE.STALL_MS ? this.stalls + 1 : 0;
    if (this.stalls >= TROUBLE.STALLS) return this.struggling('slow frames');
    this.gaps = gapMs > TROUBLE.GAP_MS ? this.gaps + 1 : 0;
    if (this.gaps >= TROUBLE.GAPS) return this.struggling('long pauses');
    this.frames.push(paintMs); if (this.frames.length > TROUBLE.WINDOW) this.frames.shift();
    if (this.frames.length === TROUBLE.WINDOW) {
      var sum = 0; this.frames.forEach(function (v) { sum += v; });
      if (sum / TROUBLE.WINDOW > TROUBLE.SLOW_MS) return this.struggling('slow frames');
    }
    var now = performance.now();
    if (now - this.heapAt > TROUBLE.HEAP_EVERY_MS) { this.heapAt = now; if (heapNearLimit()) return this.struggling('memory'); }
  };
  // The sky stops moving for the rest of the visit and folds into its chip;
  // pressing the chip still opens it, as one still picture.
  Dock.prototype.struggling = function (why) {
    if (this.trouble || this.destroyed) return;
    this.trouble = why;
    writeTrouble(why);
    this.chip.title = troubleTitle(why);
    if (window.console) console.warn('[sky] the moving sky was put away: ' + why);
    var said = this.o.say;
    if (this.S.layout) { this.o.say = null; try { this.fold(false, true); } finally { this.o.say = said; } }
    else this.kick();
    if (said) said('The sky was folded away because this browser was struggling. Press Sky to see it still.');
  };
  Dock.prototype.apply = function (t) {
    var S = this.S, H = this.H, e = S.e, card = this.card, fol = this.o.followers ? this.o.followers() : [];
    if (!S.on && (e === 0 || e === 1)) {
      card.style.transform = ''; card.style.clipPath = ''; card.classList.remove('moving'); this.sky.style.clipPath = '';
      fol.forEach(function (el) { el.style.transform = ''; });
      this.sky.style.opacity = this.rm && S.layout && S.fade < 1 ? String(S.fade) : '';
      if (S.layout) this.paint(t, 0, H);
      // Folded away, the painter's canvas goes to another sky on the page.
      else if (window.SkyGL && this.glOn) window.SkyGL.release(this);
      // The shade rolled into the chip, and the chip catches it.
      if (S.lastE !== e && e === 0 && !this.rm) { this.chip.classList.remove('caught'); void this.chip.offsetWidth; this.chip.classList.add('caught'); }
      S.lastE = e;
      return;
    }
    S.lastE = e;
    var ty = S.layout ? -H * (1 - e) : H * e, top = S.layout ? H * (1 - e) : -H * e;
    card.classList.add('moving');
    card.style.transform = 'translateY(' + px(ty) + ')';
    card.style.clipPath = clipTop(this.geo || (this.geo = cardGeo(card)), top);
    this.sky.style.clipPath = 'inset(' + px(H * (1 - e)) + ' 0 0 0)';
    fol.forEach(function (el) { el.style.transform = 'translateY(' + px(ty) + ')'; });
    this.paint(t, H * (1 - e), H * e);
  };
  Dock.prototype.tick = function (tMs) {
    this.raf = 0;
    var S = this.S, gap = this.lastT ? tMs - this.lastT : 0, dt = gap ? Math.min(.05, gap / 1000) : 1 / 60, t = clock();
    this.lastT = tMs;
    if (S.on || S.fade < 1) {
      if (S.fade < 1) S.fade = Math.min(1, S.fade + dt / .18);
      // The frame a spring settles in is applied too, so the rest state lands.
      if (S.on) spring(S, dt, S.target === 1);
      this.apply(t);
    } else if (this.pace && S.layout && tMs - (this.paintedAt || 0) >= FRAME_MS) {
      this.paintedAt = tMs;
      var t0 = performance.now();
      this.looping = true; this.paint(t, 0, this.H); this.looping = false;
      this.watch(performance.now() - t0, gap);
    }
    this.kick();
  };
  Dock.prototype.kick = function () {
    var S = this.S, self = this, live = !document.hidden && !this.rm && !this.trouble && S.layout && this.onScreen && !resting();
    var want = !document.hidden && (S.on || S.fade < 1 || (live && this.pace === 2));
    if (want) { if (this.tmo) { clearTimeout(this.tmo); this.tmo = 0; } if (!this.raf) this.raf = requestAnimationFrame(this._tick); return; }
    if (this.raf) { cancelAnimationFrame(this.raf); this.raf = 0; }
    this.lastT = 0;
    // A sky where only clouds drift is painted at the idle rate.
    if (live && this.pace === 1) { if (!this.tmo) this.tmo = setTimeout(function () { self.tmo = 0; if (!self.raf) self.raf = requestAnimationFrame(self._tick); }, IDLE_S * 1000); }
    else if (this.tmo) { clearTimeout(this.tmo); this.tmo = 0; }
    // A fold that could not run its frames (a hidden tab) lands at once.
    if (S.on) { S.e = S.target; S.v = 0; S.on = false; this.apply(clock()); }
  };
  Dock.prototype.resized = function () {
    var S = this.S;
    if (S.on) { S.e = S.target; S.v = 0; S.on = false; }
    if (!this.measure()) return;
    this.apply(clock());
  };
  Dock.prototype.destroy = function () {
    this.destroyed = true;
    if (this.raf) cancelAnimationFrame(this.raf);
    this.raf = 0;
    if (this.tmo) clearTimeout(this.tmo);
    this.tmo = 0;
    if (window.SkyGL) { window.SkyGL.offChange(this._glChange); window.SkyGL.release(this); }
    if (this.glHost.parentNode) this.glHost.parentNode.removeChild(this.glHost);
    this.chip.removeEventListener('click', this._click);
    document.removeEventListener('visibilitychange', this._vis);
    if (window.MotionRest) window.MotionRest.offWake(this._vis);
    if (this.ro) this.ro.disconnect();
    if (this._resize) window.removeEventListener('resize', this._resize);
    if (this.io) this.io.disconnect();
    this.card.style.transform = ''; this.card.style.clipPath = ''; this.card.classList.remove('moving');
    (this.o.followers ? this.o.followers() : []).forEach(function (el) { el.style.transform = ''; });
  };
  window.SkyPane = { Dock: Dock, paneHeight: paneHeight, spring: spring, FOLD_KEY: FOLD_KEY, TROUBLE_KEY: TROUBLE_KEY, TROUBLE: TROUBLE };
  // The pieces another sky (the header's Sky background) draws with, so it
  // shows the same sky as the pane: the same state, painters, pace and words.
  window.SkyPane.Scene = {
    state: buildState, paint: paintSky, pace: paceOf, reduced: reducedMotion,
    getJSON: getJSON, dayWeather: fetchDayWeather, seed: hashSeed, describe: describe, eventsToday: eventsToday, IDLE_S: IDLE_S,
    follow: follow, stirFor: stirFor, hourWhen: hourWhen, glHost: glHost, FRAME_S: FRAME_MS / 1000
  };

  Chronicle.register('sky-pane', {
    init: function (el) { injectStyles(); var inst = new Instance(el); el._skyPane = inst; inst.init(); },
    destroy: function (el) { if (el._skyPane) { el._skyPane.destroy(); el._skyPane = null; } }
  });
})();
