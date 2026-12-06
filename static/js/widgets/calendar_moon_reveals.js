/**
 * calendar_moon_reveals.js — the Director's controls for the days players
 * see a hidden moon: the list in the moon's panel, the line under each
 * revealed day on the month, and painting days on the grid. calendar_editor.js
 * (loaded after this file) hands it the editor; nothing here draws for a
 * viewer who cannot write Directors-only content.
 *
 * Reveals are rows on the moon (moon.reveals, Directors only): a days reveal
 * is a from-to range, an event reveal is every day an event spans. The pure
 * parts below carry the rules and are tested by
 * test/js/calendar_moon_reveals.test.mjs; the Reveals object is the screen.
 */
(function () {
  'use strict';

  var CalDate = Chronicle.calendarDate;
  var sanitizeColor = Chronicle.calendarColor;

  // The server keeps at most this many reveals on one moon (moon_reveals.go).
  var MAX_REVEALS = 200;
  // The event picker lists this many matches; the rest wait for a narrower search.
  var PICK_LIMIT = 30;

  function $(sel, root) { return (root || document).querySelector(sel); }
  function $$(sel, root) { return Array.prototype.slice.call((root || document).querySelectorAll(sel)); }
  function esc(s) { return Chronicle.escapeHtml(s); }
  function dayKey(y, m, d) { return y + '_' + m + '_' + d; }
  function parseKey(k) { var p = k.split('_'); return { y: +p[0], m: +p[1], d: +p[2] }; }
  function wire(t) { return { year: t.y, month: t.m, day: t.d }; }
  function monthDays(cal, y, m) {
    var mc = CalDate.monthCount(cal);
    return CalDate.monthDays(cal, ((m - 1) % mc + mc) % mc, y);
  }

  // ------------------------------------------------------------------
  // Pure rules
  // ------------------------------------------------------------------

  // dayIntervals are a moon's days reveals as runs of day counters, with
  // the dates each run begins and ends on.
  function dayIntervals(cal, moon) {
    var out = [];
    (moon.reveals || []).forEach(function (r) {
      if (!r || r.kind !== 'days' || !r.start) return;
      var s = { y: r.start.year, m: r.start.month, d: r.start.day };
      var e = r.end ? { y: r.end.year, m: r.end.month, d: r.end.day } : s;
      var a = CalDate.dayIndex(cal, s.y, s.m, s.d), b = CalDate.dayIndex(cal, e.y, e.m, e.d);
      if (b >= a) out.push({ id: r.id, a: a, b: b, start: s, end: e });
    });
    return out;
  }

  function eventIds(moon) {
    var out = [];
    (moon.reveals || []).forEach(function (r) { if (r && r.kind === 'event' && r.event_id) out.push(r.event_id); });
    return out;
  }

  // revealedDays names the days of month m of year y that players see the
  // moon: inside a days reveal, or under an event the moon is revealed for.
  // eventsOn(d) lists the events the grid draws on day d.
  function revealedDays(cal, moon, y, m, eventsOn) {
    var iv = dayIntervals(cal, moon), ids = eventIds(moon), out = {};
    for (var d = 1, n = monthDays(cal, y, m); d <= n; d++) {
      var abs = CalDate.dayIndex(cal, y, m, d);
      if (iv.some(function (x) { return x.a <= abs && abs <= x.b; }) ||
          (ids.length && eventsOn(d).some(function (e) { return ids.indexOf(e.id) >= 0; }))) out[d] = true;
    }
    return out;
  }

  // A painting holds only the days that differ from what is stored, so a
  // stroke that puts a day back leaves nothing to save.
  function newPaint(cal, moon) { return { cal: cal, iv: dayIntervals(cal, moon), delta: {} }; }

  function storedHas(p, abs) { return p.iv.some(function (x) { return x.a <= abs && abs <= x.b; }); }

  function isPainted(p, date) {
    var abs = CalDate.dayIndex(p.cal, date.y, date.m, date.d), c = p.delta[abs];
    return c ? c.on : storedHas(p, abs);
  }

  function setPainted(p, date, on) {
    var abs = CalDate.dayIndex(p.cal, date.y, date.m, date.d);
    if (on === storedHas(p, abs)) delete p.delta[abs];
    else p.delta[abs] = { on: on, date: { y: date.y, m: date.m, d: date.d } };
  }

  // planPaint turns a painting into the fewest writes: the days reveals a
  // changed day touches (or sits beside) are folded together with the
  // change and written back as merged runs; every other reveal stays.
  function planPaint(p) {
    var cal = p.cal, changes = Object.keys(p.delta).map(function (k) {
      return { abs: +k, on: p.delta[k].on, date: p.delta[k].date };
    });
    if (!changes.length) return { remove: [], add: [] };
    var hit = p.iv.filter(function (iv) {
      return changes.some(function (c) { return c.abs >= iv.a - 1 && c.abs <= iv.b + 1; });
    });
    var pieces = hit.map(function (iv) { return { a: iv.a, b: iv.b, start: iv.start, end: iv.end }; });
    changes.filter(function (c) { return !c.on; }).forEach(function (c) {
      var next = [];
      pieces.forEach(function (x) {
        if (c.abs < x.a || c.abs > x.b) { next.push(x); return; }
        if (c.abs > x.a) next.push({ a: x.a, b: c.abs - 1, start: x.start, end: CalDate.addDays(cal, c.date, -1) });
        if (c.abs < x.b) next.push({ a: c.abs + 1, b: x.b, start: CalDate.addDays(cal, c.date, 1), end: x.end });
      });
      pieces = next;
    });
    changes.filter(function (c) { return c.on; }).forEach(function (c) {
      pieces.push({ a: c.abs, b: c.abs, start: c.date, end: c.date });
    });
    pieces.sort(function (x, y) { return x.a - y.a; });
    var merged = [];
    pieces.forEach(function (x) {
      var last = merged[merged.length - 1];
      if (last && x.a <= last.b + 1) {
        if (x.b > last.b) { last.b = x.b; last.end = x.end; }
      } else merged.push({ a: x.a, b: x.b, start: x.start, end: x.end });
    });
    // A run that came out as it went in is left alone.
    var keepIds = {};
    var add = merged.filter(function (x) {
      var same = hit.filter(function (iv) { return iv.a === x.a && iv.b === x.b && !keepIds[iv.id]; })[0];
      if (same) { keepIds[same.id] = true; return false; }
      return true;
    });
    return {
      remove: hit.filter(function (iv) { return !keepIds[iv.id]; }).map(function (iv) { return iv.id; }),
      add: add.map(function (x) { return { kind: 'days', start: wire(x.start), end: wire(x.end) }; })
    };
  }

  // rangeText is a days reveal as the list says it: "Firstfrost 20 to 22, 100".
  function rangeText(cal, r) {
    var mo = function (m) { var def = (cal.months || [])[m - 1]; return def ? def.name : 'Month ' + m; };
    var s = r.start, e = r.end || r.start;
    var same = function (a, b) { return a.year === b.year && a.month === b.month && a.day === b.day; };
    if (same(s, e)) return mo(s.month) + ' ' + s.day + ', ' + s.year;
    if (s.year === e.year && s.month === e.month) return mo(s.month) + ' ' + s.day + ' to ' + e.day + ', ' + s.year;
    if (s.year === e.year) return mo(s.month) + ' ' + s.day + ' to ' + mo(e.month) + ' ' + e.day + ', ' + s.year;
    return mo(s.month) + ' ' + s.day + ', ' + s.year + ' to ' + mo(e.month) + ' ' + e.day + ', ' + e.year;
  }

  // ------------------------------------------------------------------
  // The screen
  // ------------------------------------------------------------------
  function Reveals(editor) {
    this.ed = editor;
    this.view = editor.view;
    this.painting = null; // { moonId, paint, stroke }
    this.form = null; // { kind: 'days'|'event', from, to, q }
    this.busy = false;
  }

  Reveals.prototype.moonURL = function (moon, tail) { return this.view.apiBase + '/moons/' + moon.id + '/reveals' + (tail || ''); };

  Reveals.prototype.eventName = function (id) {
    var view = this.view, name = null;
    (view._eventIndex || []).forEach(function (e) { if (e.id === id) name = e.name; });
    if (name === null) {
      Object.keys(view.eventsByMonth || {}).forEach(function (k) {
        (view.eventsByMonth[k] || []).forEach(function (e) { if (e.id === id) name = e.name; });
      });
    }
    return name;
  };

  Reveals.prototype.sectionHTML = function (moon) {
    var view = this.view, name = esc(moon.name);
    if (!view.canAuthorDmOnly) return '';
    if (!moon.hidden_from_players) {
      return '<div class="mvrv"><p class="mvhint">Reveals only matter while ' + name + ' is hidden from players.</p></div>';
    }
    var self = this, cal = view.cal, rows = moon.reveals || [], ink = sanitizeColor(moon.color);
    var tint = ink ? ' style="color:' + ink + '"' : '';
    var list = rows.length ? '<div class="rvlist">' + rows.map(function (r) {
      var isEvent = r.kind === 'event', title, sub;
      if (isEvent) {
        var en = self.eventName(r.event_id);
        title = en === null ? (view._eventIndex ? 'During an event that is gone' : 'During an event') : 'During “' + esc(en) + '”';
        sub = 'Its days, each time it happens';
      } else {
        title = esc(rangeText(cal, r));
        sub = 'Set days';
      }
      return '<div class="rvrow"><i class="' + (isEvent ? 'fa-solid fa-star' : 'fa-regular fa-square') + '" aria-hidden="true"' + tint + '></i>' +
        '<span class="rvt">' + title + '<small>' + sub + '</small></span>' +
        '<button type="button" class="mvact" data-rv-del="' + esc(r.id) + '" aria-label="Remove this reveal: ' + title.replace(/<[^>]*>/g, '') + '"><i class="fa-solid fa-xmark" aria-hidden="true"></i></button></div>';
    }).join('') + '</div>' : '<p class="mvhint">No days yet, so players never see ' + name + '.</p>';
    var f = this.form;
    return '<div class="mvrv' + (this.busy ? ' busy' : '') + '" aria-busy="' + this.busy + '">' +
      '<div class="phead mvsec"><h4 class="plabel">When players see ' + name + '</h4><span class="sp"></span><span class="mvcount">' + rows.length + '</span></div>' +
      list +
      '<div class="rvadd">' +
        '<button type="button" class="qword" data-rv-open="days" aria-expanded="' + !!(f && f.kind === 'days') + '">+ Days</button>' +
        '<button type="button" class="qword" data-rv-open="event" aria-expanded="' + !!(f && f.kind === 'event') + '">+ During an event</button>' +
        '<button type="button" class="qword" data-rv-paint>Paint days</button>' +
      '</div>' +
      (f ? (f.kind === 'days' ? this._daysFormHTML(f) : this._eventFormHTML(f)) : '') +
      '<p class="mvhint">Players see ' + name + ' on these days. They don’t see the event itself.</p>' +
      '<p class="mvhint">The line under a day shows where players see ' + name + '. Only you see it.</p>' +
    '</div>';
  };

  Reveals.prototype._dateFieldsHTML = function (p, label, t) {
    var cal = this.view.cal, months = '', days = '';
    (cal.months || []).forEach(function (mo, i) {
      months += '<option value="' + (i + 1) + '"' + (i + 1 === t.m ? ' selected' : '') + '>' + esc(mo.name) + '</option>';
    });
    for (var d = 1, n = monthDays(cal, t.y, t.m); d <= n; d++) days += '<option value="' + d + '"' + (d === t.d ? ' selected' : '') + '>' + d + '</option>';
    return '<div class="rvdate" data-rv-date="' + p + '"><span class="rvl">' + label + '</span>' +
      '<select data-rv-m aria-label="' + label + ' month">' + months + '</select>' +
      '<select data-rv-d aria-label="' + label + ' day">' + days + '</select>' +
      '<input type="number" data-rv-y value="' + t.y + '" aria-label="' + label + ' year"></div>';
  };

  Reveals.prototype._daysFormHTML = function (f) {
    return '<form class="rvform" data-rv-form="days" aria-label="Show on these days">' +
      this._dateFieldsHTML('from', 'From', f.from) + this._dateFieldsHTML('to', 'To', f.to) +
      '<p class="sterr" role="alert" hidden></p>' +
      '<div class="rvgo"><button type="button" class="qword" data-rv-cancel>Cancel</button><button type="submit" class="btn sm primary">Add days</button></div></form>';
  };

  Reveals.prototype._eventFormHTML = function (f) {
    return '<div class="rvform" data-rv-form="event">' +
      '<label class="fld"><span>Find an event</span><input type="search" data-rv-q value="' + esc(f.q) + '" placeholder="Name" autocomplete="off"></label>' +
      '<div class="rvpick" data-rv-picks>' + this._picksHTML(f) + '</div>' +
      '<div class="rvgo"><button type="button" class="qword" data-rv-cancel>Cancel</button></div></div>';
  };

  Reveals.prototype._picksHTML = function (f) {
    var view = this.view, moon = view.moonById(view.mvMoonId) || (view.cal.moons || [])[0];
    if (f.failed) return '<p class="mvhint">Couldn’t load the events. Close this and try again.</p>';
    if (!view._eventIndex) return '<p class="mvhint">Loading events…</p>';
    var have = {}, q = f.q.trim().toLowerCase();
    eventIds(moon || {}).forEach(function (id) { have[id] = true; });
    var all = view._eventIndex.filter(function (e) { return !have[e.id] && (!q || (e.name || '').toLowerCase().indexOf(q) >= 0); });
    if (!all.length) return '<p class="mvhint">' + (q ? 'No event by that name.' : 'No events to pick, or every one is already here.') + '</p>';
    return all.slice(0, PICK_LIMIT).map(function (e) {
      return '<button type="button" class="rvev" data-rv-event="' + esc(e.id) + '"><span>' + esc(e.name) + '</span><small>' + esc(view._dateLabel(e.year, e.month, e.day)) + '</small></button>';
    }).join('') + (all.length > PICK_LIMIT ? '<p class="mvhint">Showing ' + PICK_LIMIT + ' of ' + all.length + '. Type to narrow it.</p>' : '');
  };

  // ---- writes ----

  // send makes one request and redraws from the moon the server answers
  // with; null means nothing changed and the person was told why.
  Reveals.prototype._send = function (url, opts) {
    var view = this.view;
    return Chronicle.apiFetch(url, opts).then(function (resp) {
      return resp.json().catch(function () { return {}; }).then(function (body) {
        if (!resp.ok) { view.say(body && body.message ? body.message : 'Could not change the reveals.'); return null; }
        view.setMoon(body);
        return body;
      });
    }).catch(function () { view.say('Could not reach the server. Nothing changed.'); return null; });
  };

  // apply deletes then adds, one request after another, stopping at the
  // first that fails. It resolves to { moon, added } or null.
  Reveals.prototype._apply = function (moon, removeIds, adds) {
    var self = this, before = {}, last = moon;
    (moon.reveals || []).forEach(function (r) { before[r.id] = true; });
    if ((moon.reveals || []).length - removeIds.length + adds.length > MAX_REVEALS) {
      this.view.say('A moon keeps at most ' + MAX_REVEALS + ' reveals. Remove some first.');
      return Promise.resolve(null);
    }
    this.busy = true;
    var chain = Promise.resolve(true), failed = false;
    removeIds.forEach(function (id) {
      chain = chain.then(function (ok) {
        if (!ok) return false;
        return self._send(self.moonURL(moon, '/' + encodeURIComponent(id)), { method: 'DELETE' }).then(function (m) { if (m) last = m; else failed = true; return !!m; });
      });
    });
    adds.forEach(function (body) {
      chain = chain.then(function (ok) {
        if (!ok) return false;
        return self._send(self.moonURL(moon), { method: 'POST', body: body }).then(function (m) { if (m) last = m; else failed = true; return !!m; });
      });
    });
    return chain.then(function () {
      self.busy = false;
      if (self.view.mvEl.classList.contains('open')) self.view._refreshMv();
      if (failed) return null;
      return { moon: last, added: (last.reveals || []).filter(function (r) { return !before[r.id]; }) };
    });
  };

  Reveals.prototype._moon = function () {
    var view = this.view;
    return view.moonById(view.mvMoonId) || (view.cal.moons || [])[0] || null;
  };

  Reveals.prototype._remove = function (moon, id) {
    var self = this, view = this.view, was = (moon.reveals || []).filter(function (r) { return String(r.id) === String(id); })[0];
    if (!was || this.busy) return;
    var again = was.kind === 'event' ? { kind: 'event', event_id: was.event_id } : { kind: 'days', start: was.start, end: was.end || was.start };
    this._apply(moon, [was.id], []).then(function (out) {
      if (!out) return;
      view.say('Removed.', { label: 'Undo', run: function () {
        var m = view.moonById(moon.id);
        if (m && !self.busy) self._apply(m, [], [again]).then(function (o) { if (o) view.say('Put back.'); });
      } });
    });
  };

  Reveals.prototype._addEvent = function (moon, id) {
    var view = this.view, self = this;
    if (this.busy) return;
    this._apply(moon, [], [{ kind: 'event', event_id: id }]).then(function (out) {
      if (!out) return;
      self.form = null;
      view._refreshMv();
      view.say('Players see ' + moon.name + ' during “' + (self.eventName(id) || 'that event') + '”.');
    });
  };

  Reveals.prototype._addDays = function (moon, form) {
    var view = this.view, self = this, cal = view.cal, f = this.form, err = $('.sterr', form);
    var bad = function (msg) { err.textContent = msg; err.hidden = false; };
    var a = CalDate.dayIndex(cal, f.from.y, f.from.m, f.from.d), b = CalDate.dayIndex(cal, f.to.y, f.to.m, f.to.d);
    if (!isFinite(a) || !isFinite(b) || !f.from.y || !f.to.y) { bad('Give a year for both days.'); return; }
    if (b < a) { bad('The last day comes before the first. Change one of them.'); return; }
    if (this.busy) return;
    this._apply(moon, [], [{ kind: 'days', start: wire(f.from), end: wire(f.to) }]).then(function (out) {
      if (!out) return;
      self.form = null;
      view._refreshMv();
      view.say('Players see ' + moon.name + ' on ' + rangeText(cal, { start: wire(f.from), end: wire(f.to) }) + '.');
    });
  };

  // ---- the moon panel ----

  Reveals.prototype._openForm = function (kind) {
    var view = this.view;
    if (this.form && this.form.kind === kind) { this.form = null; view._refreshMv(); return; }
    var day = view.mvDayDate();
    this.form = { kind: kind, from: { y: day.y, m: day.m, d: day.d }, to: { y: day.y, m: day.m, d: day.d }, q: '', failed: false };
    view._refreshMv();
    var first = $(kind === 'days' ? '[data-rv-date="from"] select' : '[data-rv-q]', view.mvEl);
    if (first) first.focus({ preventScroll: true });
    if (kind === 'event' && !view._eventIndex) {
      var self = this;
      view.loadEventIndex().then(function (ok) {
        if (!self.form || self.form.kind !== 'event') return;
        self.form.failed = !ok;
        var box = $('[data-rv-picks]', view.mvEl);
        if (box) box.innerHTML = self._picksHTML(self.form);
      });
    }
  };

  // Event reveals name their event; when the list has not loaded yet, the
  // names fill in once it has.
  Reveals.prototype.afterPanel = function (moon) {
    var view = this.view, self = this;
    if (!moon || !moon.hidden_from_players || view._eventIndex || this._namesTried) return;
    if (!eventIds(moon).length) return;
    // One try: a list that will not load must not be asked for again by every redraw.
    this._namesTried = true;
    view.loadEventIndex().then(function () {
      if (view.mvEl.classList.contains('open')) view._refreshMv();
    });
  };

  Reveals.prototype._bindPanel = function () {
    var self = this, view = this.view, mv = view.mvEl;
    mv.addEventListener('click', function (e) {
      var t, moon = self._moon();
      if (!moon || !e.target.closest('.mvrv')) return;
      if ((t = e.target.closest('[data-rv-open]'))) { e.stopPropagation(); self._openForm(t.dataset.rvOpen); }
      else if ((t = e.target.closest('[data-rv-del]'))) { e.stopPropagation(); self._remove(moon, t.dataset.rvDel); }
      else if ((t = e.target.closest('[data-rv-event]'))) { e.stopPropagation(); self._addEvent(moon, t.dataset.rvEvent); }
      else if (e.target.closest('[data-rv-cancel]')) { e.stopPropagation(); self.form = null; view._refreshMv(); }
      else if (e.target.closest('[data-rv-paint]')) { e.stopPropagation(); self.startPainting(moon); }
    }, true);
    mv.addEventListener('submit', function (e) {
      var form = e.target.closest('[data-rv-form="days"]'), moon = self._moon();
      if (!form) return;
      e.preventDefault();
      if (moon) self._addDays(moon, form);
    });
    mv.addEventListener('change', function (e) {
      var box = e.target.closest('[data-rv-date]');
      if (!box || !self.form) return;
      var t = self.form[box.dataset.rvDate], cal = view.cal;
      t.m = +$('[data-rv-m]', box).value;
      t.y = parseInt($('[data-rv-y]', box).value, 10) || 0;
      var dsel = $('[data-rv-d]', box), n = monthDays(cal, t.y, t.m);
      t.d = Math.min(+dsel.value || 1, n);
      var opts = '';
      for (var d = 1; d <= n; d++) opts += '<option value="' + d + '"' + (d === t.d ? ' selected' : '') + '>' + d + '</option>';
      dsel.innerHTML = opts;
      // Moving the first day carries the last along when it would fall behind.
      if (box.dataset.rvDate === 'from' && CalDate.dayIndex(cal, self.form.to.y, self.form.to.m, self.form.to.d) < CalDate.dayIndex(cal, t.y, t.m, t.d)) {
        self.form.to = { y: t.y, m: t.m, d: t.d };
        var to = $('[data-rv-date="to"]', mv);
        if (to) { $('[data-rv-y]', to).value = t.y; $('[data-rv-m]', to).value = t.m; $('[data-rv-d]', to).innerHTML = opts; $('[data-rv-d]', to).value = t.d; }
      }
    });
    mv.addEventListener('input', function (e) {
      if (!e.target.matches('[data-rv-q]') || !self.form) return;
      self.form.q = e.target.value;
      var box = $('[data-rv-picks]', mv);
      if (box) box.innerHTML = self._picksHTML(self.form);
    });
    mv.addEventListener('keydown', function (e) {
      if (e.key !== 'Escape' || !self.form || !e.target.closest || !e.target.closest('.mvrv')) return;
      e.stopPropagation();
      self.form = null;
      view._refreshMv();
    });
  };

  // ------------------------------------------------------------------
  // The grid: the line under a revealed day, and painting
  // ------------------------------------------------------------------

  // decorate redraws what the month shows of reveals. While the Director is
  // editing, each hidden moon with reveals draws a line in its colour under
  // the days players see it; while painting, the painted days are tinted.
  Reveals.prototype.decorate = function () {
    var view = this.view, cal = view.cal, stage = view.stageEl, P = this.painting;
    $$('.rvline', stage).forEach(function (n) { n.remove(); });
    $$('.day.rvp, .day[data-rv-paint]', stage).forEach(function (n) { n.classList.remove('rvp'); n.removeAttribute('data-rv-paint'); n.removeAttribute('aria-pressed'); });
    if (!view.canAuthorDmOnly || !(this.ed.editing || P)) return;
    var moons = P ? [view.moonById(P.moonId)] : (cal.moons || []).filter(function (mo) { return mo.hidden_from_players; });
    var cells = $$('.day[data-key]', stage);
    var eventsOn = function (y, m) { return function (d) { return view.eventsOnDay(y, m, d); }; };
    var cache = {};
    // While painting, the tint shows the days reveals, so the line is left to event days.
    var lineOf = function (mo) {
      return P ? { id: mo.id, reveals: (mo.reveals || []).filter(function (r) { return r.kind === 'event'; }) } : mo;
    };
    var days = function (mo, y, m) {
      var k = mo.id + ':' + y + '_' + m;
      return cache[k] || (cache[k] = revealedDays(cal, lineOf(mo), y, m, eventsOn(y, m)));
    };
    cells.forEach(function (cell) {
      var t = parseKey(cell.dataset.key), lane = 0;
      moons.forEach(function (mo) {
        if (!mo || !days(mo, t.y, t.m)[t.d]) return;
        var line = document.createElement('span'), ink = sanitizeColor(mo.color);
        line.className = 'rvline';
        line.setAttribute('aria-hidden', 'true');
        line.style.setProperty('--rvl', ink || 'var(--ink2)');
        line.style.bottom = (lane++ * 4) + 'px';
        cell.appendChild(line);
      });
      if (P) {
        var on = isPainted(P.paint, t);
        cell.classList.toggle('rvp', on);
        cell.setAttribute('data-rv-paint', on ? 'on' : 'off');
        cell.setAttribute('aria-pressed', String(on));
      }
    });
    if (P) this._paintBar();
  };

  Reveals.prototype._paintBar = function () {
    var P = this.painting, bar = this.bar, n = Object.keys(P.paint.delta).length;
    if (!bar) return;
    $('.rvn', bar).textContent = n ? (n === 1 ? '1 day changed' : n + ' days changed') : 'No changes yet';
  };

  Reveals.prototype.startPainting = function (moon) {
    var view = this.view, cal = view.cal;
    if (this.painting || !moon || !moon.hidden_from_players || this.busy) return;
    this.form = null;
    this.painting = { moonId: moon.id, paint: newPaint(cal, moon), stroke: null };
    view.closeMoonView();
    var ink = sanitizeColor(moon.color) || 'var(--ink2)';
    view.calEl.classList.add('rvpainting');
    view.calEl.style.setProperty('--rvc', ink);
    var bar = this.bar = document.createElement('div');
    bar.className = 'rvbar';
    bar.setAttribute('role', 'group');
    bar.setAttribute('aria-label', 'Painting days for ' + moon.name);
    bar.innerHTML = '<span class="rvdot" aria-hidden="true"></span><b>Showing ' + esc(moon.name) + '</b>' +
      '<span class="rvsay">Click or drag across days to paint where players see it.</span>' +
      '<span class="rvend"><span class="rvn" aria-live="polite">No changes yet</span>' +
      '<button type="button" class="btn sm primary" data-rv-done>Done</button></span>';
    view.dowEl.parentNode.insertBefore(bar, view.dowEl);
    $('[data-rv-done]', bar).addEventListener('click', this._done);
    this.decorate();
    var cell = $('.day[data-key="' + view.mvDay + '"]', view.stageEl) || $('.day[data-key]', view.stageEl);
    if (cell) cell.focus({ preventScroll: true });
    view._announce('Painting ' + moon.name + '. Click or drag across days, or use the arrow keys and Space. Escape saves and leaves.');
  };

  // finish leaves painting and saves what was painted; with nothing
  // changed it only leaves.
  Reveals.prototype.finish = function () {
    var P = this.painting, view = this.view, self = this;
    if (!P) return Promise.resolve(null);
    this.painting = null;
    if (this.bar) { this.bar.remove(); this.bar = null; }
    view.calEl.classList.remove('rvpainting');
    view.calEl.style.removeProperty('--rvc');
    var plan = planPaint(P.paint), moon = view.moonById(P.moonId);
    this.decorate();
    if (!moon || (!plan.remove.length && !plan.add.length)) return Promise.resolve(null);
    var removed = (moon.reveals || []).filter(function (r) { return plan.remove.indexOf(r.id) >= 0; });
    return this._apply(moon, plan.remove, plan.add).then(function (out) {
      if (!out) { view.say('Some of the days couldn’t be saved. The calendar shows what is saved now.'); return null; }
      var addedIds = out.added.map(function (r) { return r.id; });
      var again = removed.map(function (r) { return { kind: 'days', start: r.start, end: r.end || r.start }; });
      view.say('Saved where players see ' + moon.name + '.', { label: 'Undo', run: function () {
        var m = view.moonById(moon.id);
        if (m && !self.busy) self._apply(m, addedIds, again).then(function (o) { if (o) view.say('Undone.'); });
      } });
      return out;
    });
  };

  Reveals.prototype._toggleKey = function (key, value) {
    var P = this.painting;
    if (!P) return;
    setPainted(P.paint, parseKey(key), value);
  };

  Reveals.prototype._bindGrid = function () {
    var self = this, view = this.view, ed = this.ed, stage = view.stageEl;
    this._done = function () { self.finish(); };
    var typing = function (t) {
      return !!(t && t.closest && t.closest('input, textarea, select, [contenteditable=""], [contenteditable="true"]')) || !!(t && t.isContentEditable);
    };
    var cellOf = function (e) { return e.target.closest ? e.target.closest('.day[data-key]') : null; };

    stage.addEventListener('pointerdown', function (e) {
      var P = self.painting, cell = P && cellOf(e);
      if (!cell || (e.pointerType !== 'touch' && e.button !== 0)) return;
      e.stopImmediatePropagation();
      var key = cell.dataset.key, value = !isPainted(P.paint, parseKey(key));
      P.stroke = { id: e.pointerId, value: value, last: key };
      self._toggleKey(key, value);
      self.decorate();
    }, true);
    stage.addEventListener('pointermove', function (e) {
      var P = self.painting, s = P && P.stroke;
      if (!s || e.pointerId !== s.id) return;
      var key = ed._keyAt(e.clientX, e.clientY);
      if (!key || key === s.last) return;
      ed._rangeBetween(s.last, key).forEach(function (k) { self._toggleKey(k, s.value); });
      s.last = key;
      self.decorate();
    }, true);
    var end = function (e) {
      var P = self.painting;
      if (P && P.stroke && e.pointerId === P.stroke.id) P.stroke = null;
    };
    document.addEventListener('pointerup', end, true);
    document.addEventListener('pointercancel', end, true);
    // The press already painted the day, so the click that follows must not
    // also choose it or open its card.
    stage.addEventListener('click', function (e) {
      if (!self.painting || !cellOf(e)) return;
      e.stopImmediatePropagation();
      e.preventDefault();
    }, true);
    stage.addEventListener('dblclick', function (e) {
      if (self.painting) e.stopImmediatePropagation();
    }, true);
    stage.addEventListener('keydown', function (e) {
      var P = self.painting, cell = P && cellOf(e);
      if (!cell || typing(e.target)) return;
      if (e.key === ' ' || e.key === 'Spacebar' || e.key === 'Enter') {
        e.preventDefault();
        e.stopImmediatePropagation();
        self._toggleKey(cell.dataset.key, !isPainted(P.paint, parseKey(cell.dataset.key)));
        self.decorate();
        return;
      }
      var cols = parseInt(view.calEl.style.getPropertyValue('--cols'), 10) || 7;
      var step = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -cols, ArrowDown: cols }[e.key];
      if (!step) return;
      e.stopImmediatePropagation();
      var cells = $$('.day', stage), to = cells[cells.indexOf(cell) + step];
      if (to && to.dataset.key) { e.preventDefault(); to.focus(); }
    }, true);
    var onEsc = function (e) {
      if (e.key !== 'Escape' || !self.painting || typing(e.target)) return;
      if (!document.contains(view.el)) { document.removeEventListener('keydown', onEsc, true); return; }
      e.preventDefault();
      e.stopPropagation();
      self.finish();
    };
    document.addEventListener('keydown', onEsc, true);
    ed._undo.push(function () {
      document.removeEventListener('keydown', onEsc, true);
      document.removeEventListener('pointerup', end, true);
      document.removeEventListener('pointercancel', end, true);
    });
  };

  function attach(editor) {
    var r = new Reveals(editor);
    r._bindPanel();
    r._bindGrid();
    return r;
  }

  Chronicle.calendarMoonReveals = {
    attach: attach, dayIntervals: dayIntervals, revealedDays: revealedDays, newPaint: newPaint,
    isPainted: isPainted, setPainted: setPainted, planPaint: planPaint, rangeText: rangeText
  };
  if (typeof module !== 'undefined' && module.exports) module.exports = Chronicle.calendarMoonReveals;
})();
