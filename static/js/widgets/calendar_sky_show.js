/**
 * calendar_sky_show.js: "Show it now", the Director's way to give everyone
 * another sky for a while.
 *
 * A tab beside Time on the sky's lower edge raises a bar like the time bar.
 * Picking a sky there shows it on this page alone; "Show everyone" puts it on
 * every sky of this calendar (POST .../sky/show), for the minutes picked. No
 * weather, date or event is saved. It ends at its time, with Stop, or when
 * this page goes away: the page says every KEEP_MS that it is still open, and
 * stops the show as it closes.
 *
 * calendar_view.js loads this file for the Director's side only (the routes
 * refuse everyone else). It registers Chronicle.calendarSkyShow.mount(view)
 * and touches the view only through its sky (skyDock, _skyDay), its calendar
 * (cal, apiBase), its time bar (closeTimeBar) and its words (_toast,
 * _announce).
 */
(function () {
  'use strict';

  var KEEP_MS = 30000, LENGTHS = [5, 15, 30, 60];
  // What each special sky needs to be seen: how many moons, and when.
  var SPECIAL = {
    blood: [1, 'night'], eclipse: [1, 'night'], 'eclipse-solar': [1, 'noon'], harvest: [1, 'dusk'], 'hunters-moon': [1, 'night'], 'blue-moon': [1, 'night'],
    magic: [1, 'night'], conjunction: [2, 'night'], comet: [0, 'night'], 'meteor-shower': [0, 'night'], 'meteor-storm': [0, 'night'],
    'star-fall': [0, 'night'], aurora: [0, 'night'], 'arcane-aurora': [0, 'night'], 'dark-night': [0, 'night']
  };
  var HOURS = [['', 'the hour it is'], ['dawn', 'dawn'], ['noon', 'noon'], ['dusk', 'dusk'], ['night', 'night']];

  function esc(s) { return Chronicle.escapeHtml(s); }
  function options(list, cur) {
    return list.map(function (o) { return '<option value="' + esc(o[0]) + '"' + (String(o[0]) === String(cur) ? ' selected' : '') + '>' + esc(o[1]) + '</option>'; }).join('');
  }

  // moonsOn(cal): the moons everyone can be shown today: none hidden from
  // players, unrevealed, or set by hand to have vanished.
  function moonsOn(cal) {
    var SW = window.SkyWorld, today = SW.dayIndex(cal, cal.current_year, cal.current_month, cal.current_day);
    return (cal.moons || []).filter(function (m) {
      return !m.hidden_from_players && SW.revealedOn(cal, m, today) && !(m.phase_mode === 'manual' && SW.handState(cal, m, today) === 'vanished');
    });
  }

  // hourOf(cal, when): a word for the time of day as the calendar's own hour
  // and minute, read from today's sun; null for the hour it is.
  function hourOf(cal, when) {
    if (!when) return null;
    var h = window.SkyPane.Scene.hourWhen(cal, window.SkyWorld.makeSkym(cal), when);
    var mph = cal.minutes_per_hour || 60, hpd = cal.hours_per_day || 24, t = Math.min(hpd * mph - 1, Math.round(h / 24 * hpd * mph));
    return { hour: Math.floor(t / mph), minute: t % mph };
  }

  function Show(view) {
    var self = this;
    this.view = view;
    this.tabs = view.el.querySelector('.skytabs');
    this.wrap = view.el.querySelector('#cal5-skywrap');
    if (!this.tabs || !this.wrap || !view.skyDock || !window.SkyWorld) throw new Error('show it now: no sky to show');
    this.up = false; this.busy = false; this.mine = null; this.choices = null;
    this.pick = { sky: '', when: '', moon: '', minutes: 15 };
    this.tab = document.createElement('button');
    this.tab.type = 'button'; this.tab.className = 'timetab showtab'; this.tab.id = 'cal5-showtab';
    this.tab.setAttribute('aria-controls', 'cal5-showbar');
    this.tabs.appendChild(this.tab);
    this.bar = document.createElement('div');
    this.bar.className = 'timebar showbar'; this.bar.id = 'cal5-showbar'; this.bar.hidden = true;
    this.bar.setAttribute('role', 'group'); this.bar.setAttribute('aria-label', 'Show it now');
    this.wrap.appendChild(this.bar);
    this.tab.addEventListener('click', function () { self.open(); });
    this.bar.addEventListener('click', function (e) {
      if (e.target.closest('[data-ss-close]')) self.close();
      else if (e.target.closest('[data-ss-go]')) self.start();
      else if (e.target.closest('[data-ss-stop]')) self.stop();
    });
    this.bar.addEventListener('change', function (e) { self.picked(e.target); });
    this.bar.addEventListener('keydown', function (e) {
      if (e.key === 'Escape') { e.stopPropagation(); self.close(); self.tab.focus({ preventScroll: true }); }
    });
    this._gone = function () { self.leave(); };
    window.addEventListener('pagehide', this._gone);
    this._tick = setInterval(function () { self.tick(); }, 10000);
    this.paint();
  }

  // The sky everyone is shown, as this page last read it.
  Show.prototype.on = function () {
    var n = this.view.cal.sky_now;
    return n && Date.parse(n.ends_at) > Date.now() ? n : null;
  };

  Show.prototype.api = function (path, body, opts) {
    return Chronicle.apiFetch(this.view.apiBase + '/sky/show' + path, Object.assign(body ? { method: 'POST', body: body } : {}, opts));
  };

  Show.prototype.open = function () {
    var self = this;
    if (this.view._timeUp) this.view.closeTimeBar();
    this.up = true;
    this.paint();
    if (!this.choices) {
      this.api('').then(function (r) { return r.ok ? r.json() : null; }).catch(function () { return null; }).then(function (c) {
        if (self.gone) return;
        if (!c) { self.view._toast('The list of skies could not be read. Try again.'); self.close(); return; }
        self.choices = c;
        self.paint(true);
        self.focus();
      });
    } else this.focus();
  };
  Show.prototype.focus = function () {
    var f = this.up && this.bar.querySelector('select, [data-ss-stop]');
    if (f) f.focus({ preventScroll: true });
  };

  // Putting the bar away ends this page's own look; what everyone is shown
  // goes on, and the tab says so.
  Show.prototype.close = function () {
    if (!this.up) return;
    this.up = false;
    this.pick.sky = '';
    this.look();
    this.paint();
  };

  // What is picked, as the calendar read will give it once it is shown.
  Show.prototype.picked = function (el) {
    var p = this.pick, sp;
    if (el.name === 'sky') {
      p.sky = el.value;
      sp = SPECIAL[this.event()];
      p.when = sp ? sp[1] : '';
    } else if (el.name === 'when') p.when = el.value;
    else if (el.name === 'moon') p.moon = el.value;
    else if (el.name === 'minutes') p.minutes = Number(el.value);
    this.look();
    this.paint(true);
  };
  Show.prototype.event = function () { return this.pick.sky.slice(0, 2) === 's:' ? this.pick.sky.slice(2) : ''; };
  Show.prototype.body = function () {
    var p = this.pick, ev = this.event(), cal = this.view.cal, at = hourOf(cal, p.when), need = ev ? SPECIAL[ev][0] : 0, moons = moonsOn(cal).map(function (m) { return m.id; });
    if (need === 1 && p.moon && moons.indexOf(Number(p.moon)) >= 0) moons = [Number(p.moon)];
    return { weather: ev ? '' : p.sky.slice(2), event: ev, moons: moons.slice(0, need), hour: at ? at.hour : null, minute: at ? at.minute : 0, minutes: p.minutes };
  };
  // look shows the pick on this page's sky alone, or gives it back its own.
  Show.prototype.look = function () {
    var v = this.view, now = null;
    if (this.pick.sky && this.choices) {
      var b = this.body(), c = this.choices, id = b.event || b.weather, row = (b.event ? c.special : c.own.concat(c.weather)).filter(function (x) { return x.id === id; })[0];
      now = { label: row.label, hour: b.hour, minute: b.minute, ends_at: new Date(Date.now() + 864e5).toISOString() };
      if (b.event) { now.event = b.event; now.moons = b.moons; }
      else now.weather = { preset_id: row.id, preset_label: row.label, look: row.look };
    }
    v._showPick = now;
    v._skyDay();
  };

  Show.prototype.start = function () {
    var self = this, v = this.view;
    if (!this.pick.sky || this.busy) return;
    this.busy = true; this.paint();
    this.api('', this.body()).then(function (r) { return r.json().catch(function () { return {}; }).then(function (b) { return { ok: r.ok, b: b }; }); }).catch(function () { return { ok: false, b: {} }; }).then(function (got) {
      self.busy = false;
      if (!got.ok) { self.paint(); v._toast(got.b.message || 'The sky could not be shown. Try again.'); return; }
      if (self.gone) { self.end(got.b.id); return; }
      self.mine = got.b.id;
      clearInterval(self._keep);
      self._keep = setInterval(function () { self.keep(); }, KEEP_MS);
      self.pick.sky = ''; v._showPick = null;
      v.cal.sky_now = got.b.sky_now;
      v._skyDay();
      self.paint(true);
      self.focus();
      v._announce('Everyone sees ' + got.b.sky_now.label + ' now.');
    });
  };
  Show.prototype.keep = function () {
    var self = this, id = this.mine;
    if (!id) return;
    this.api('/keep', { id: id }).then(function (r) {
      if (r.status === 404 && self.mine === id) { self.mine = null; clearInterval(self._keep); }
    }).catch(function () { /* the next one may get through */ });
  };
  Show.prototype.stop = function () {
    var self = this, v = this.view;
    if (this.busy) return;
    this.busy = true;
    this.api('/stop', {}).then(function (r) { return r.ok; }).catch(function () { return false; }).then(function (ok) {
      self.busy = false;
      if (!ok) { v._toast('It could not be stopped. Try again.'); return; }
      self.mine = null; clearInterval(self._keep);
      v.cal.sky_now = null;
      v._skyDay();
      self.paint(true);
      self.focus();
      v._announce('Everyone sees the day’s own sky again.');
    });
  };
  // The page is going away, and its show with it. keepalive lets the request outlive the page.
  Show.prototype.end = function (id) { this.api('/stop', { id: id }, { keepalive: true }).catch(function () {}); };
  Show.prototype.leave = function () {
    if (!this.mine) return;
    this.end(this.mine);
    this.mine = null; clearInterval(this._keep);
  };
  Show.prototype.tick = function () {
    var was = this._wasOn, on = !!this.on();
    if (on || was) this.paint();
    if (was && !on) this.view._skyDay();
  };

  Show.prototype.left = function (n) {
    var m = Math.ceil((Date.parse(n.ends_at) - Date.now()) / 60000);
    return m <= 1 ? 'Ends within a minute' : 'Ends in ' + m + ' minutes';
  };

  // paint draws the tab and the bar. The pickers are only built again when
  // what they offer changed (fresh), so an open list is never pulled away.
  Show.prototype.paint = function (fresh) {
    if (this.gone) return;
    var v = this.view, n = this.on(), c = this.choices;
    if (v._players && this.up) { this.up = false; this.pick.sky = ''; if (v._showPick) { v._showPick = null; v._skyDay(); } }
    this._wasOn = !!n;
    this.tab.hidden = this.up || !!v._players || !!v._timeUp;
    this.tab.setAttribute('aria-expanded', String(this.up));
    this.tab.classList.toggle('on', !!n);
    this.tab.innerHTML = '<i class="fa-solid fa-' + (n ? 'eye' : 'cloud-sun') + '" aria-hidden="true"></i>' + (n ? 'Everyone sees: ' + esc(n.label) : 'Show it now');
    this.bar.hidden = !this.up;
    if (!this.up) { this._drawn = ''; return; }
    var close = '<button type="button" class="tbx" data-ss-close aria-label="Put this away" title="Put this away"><i class="fa-solid fa-chevron-down" aria-hidden="true"></i></button>';
    var mode = n ? 'on' : c ? 'pick' : 'wait';
    if (mode === this._drawn && !fresh) {
      if (n) this.bar.querySelector('.tbd').textContent = this.note(n);
      else if (c) this.bar.querySelector('[data-ss-go]').disabled = !this.pick.sky || this.busy;
      return;
    }
    this._drawn = mode;
    if (n) {
      this.bar.innerHTML = '<div class="tbr"><span class="tbl">Everyone sees</span><span class="tbw">' + esc(n.label) + '</span><span class="tbd">' + esc(this.note(n)) + '</span><span class="tbsp"></span>' +
        '<button type="button" class="tbgo" data-ss-stop>Stop</button>' + close + '</div>';
      return;
    }
    if (!c) { this.bar.innerHTML = '<div class="tbr"><span class="tbl">Show it now</span><span class="tbd">Reading the skies…</span><span class="tbsp"></span>' + close + '</div>'; return; }
    var p = this.pick, ev = this.event(), moons = moonsOn(v.cal), focus = document.activeElement && this.bar.contains(document.activeElement) ? document.activeElement.name : '';
    var group = function (label, list, pre) { return list.length ? '<optgroup label="' + label + '">' + options(list.map(function (x) { return [pre + x.id, x.label]; }), p.sky) + '</optgroup>' : ''; };
    this.bar.innerHTML = '<div class="tbr"><span class="tbl">Show it now</span>' +
      '<select class="tbsel" name="sky" aria-label="The sky to show"><option value="">Pick a sky</option>' +
        group('Special skies', c.special.filter(function (x) { return SPECIAL[x.id] && moons.length >= SPECIAL[x.id][0]; }), 's:') +
        group('Your own weather', c.own, 'w:') + group('Weather', c.weather, 'w:') + '</select>' +
      (ev && SPECIAL[ev][0] === 1 && ev !== 'magic' && moons.length > 1 ? '<select class="tbsel" name="moon" aria-label="Which moon">' + options(moons.map(function (m) { return [m.id, m.name]; }), p.moon) + '</select>' : '') +
      '<label class="tbf">at <select class="tbsel" name="when">' + options(HOURS, p.when) + '</select></label>' +
      '<label class="tbf">for <select class="tbsel" name="minutes">' + options(LENGTHS.map(function (m) { return [m, m === 60 ? '1 hour' : m + ' minutes']; }), p.minutes) + '</select></label>' +
      '<span class="tbsp"></span><button type="button" class="tbgo" data-ss-go' + (p.sky && !this.busy ? '' : ' disabled') + '>Show everyone</button>' + close + '</div>' +
      '<div class="tbr"><span class="tbd">' + (p.sky ? 'Only you see this yet.' : 'Everyone’s sky changes for a while.') + ' The saved weather and date stay as they are.</span></div>';
    if (focus) { var f = this.bar.querySelector('[name="' + focus + '"]'); if (f) f.focus({ preventScroll: true }); }
  };
  Show.prototype.note = function (n) { return this.left(n) + (this.mine ? ', or when you leave this page' : ''); };

  Show.prototype.destroy = function () {
    this.leave();
    this.gone = true;
    clearInterval(this._tick); clearInterval(this._keep);
    window.removeEventListener('pagehide', this._gone);
    this.view._showPick = null;
  };

  window.Chronicle = window.Chronicle || {};
  Chronicle.calendarSkyShow = { mount: function (view) { return new Show(view); }, hourOf: hourOf, moonsOn: moonsOn, SPECIAL: SPECIAL };
})();
