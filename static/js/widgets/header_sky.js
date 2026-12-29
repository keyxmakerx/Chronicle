/**
 * header_sky.js -- the header's Sky background (data-widget="header-sky").
 *
 * The campaign's sky, the same one the calendar draws over the month, painted
 * across the header. It reads the default calendar (the server puts its id on
 * the element, already checked against what this viewer may see), that day's
 * events and that day's own weather, then paints with SkyPane.Scene from
 * sky_pane.js so both skies agree. Slow devices get the basic sky, as the
 * pane does. The painter's canvas is shown behind this one, not copied into
 * it, unless a sky pane on the page needs it more (glYields).
 *
 * Time comes from MotionRest (static/js/motion_rest.js): the sky slows to a
 * stop when the person steps away, stops drawing while still, and picks up
 * where it stopped. Under prefers-reduced-motion or either reduce switch it
 * is painted once and held still. Until the sky is ready, or if it cannot be
 * read, the server's still night colours behind the canvas show instead.
 */
(function () {
  'use strict';

  // How stale the world's clock may get on a page left open; the header
  // outlives boosted navigation, so it re-reads the calendar this often.
  var REFRESH_MS = 5 * 60 * 1000;

  function clock() { return window.MotionRest ? window.MotionRest.now() : performance.now() / 1000; }
  function resting() { return !!(window.MotionRest && window.MotionRest.still()); }

  // Sky(el, o) draws into el's canvas. o: {campaignId, calendarId, still
  // (true to paint once and hold, on top of the page's own reduce rules)}.
  // Throws when there is nothing to draw with.
  function Sky(el, o) {
    var self = this;
    this.el = el;
    this.canvas = el.querySelector('canvas');
    this.ctx = this.canvas && this.canvas.getContext('2d');
    this.S = window.SkyPane && window.SkyPane.Scene;
    if (!this.ctx || !this.S || !window.SkyWorld || !window.Sky2D) throw new Error('header sky: nothing to draw with');
    this.cid = o.campaignId;
    this.calid = o.calendarId;
    // Inside a drawing (a shop's window) the picture is copied: browsers place
    // stacked elements there unreliably.
    this.glHost = el.closest('svg') ? null : this.S.glHost(this.canvas.parentNode); this.glYields = true;
    this.dpr = Math.max(1, Math.min(2, window.devicePixelRatio || 1));
    this.rm = !!o.still || this.S.reduced();
    this.model = null; this.W = 0; this.H = 0; this.pace = 0; this.raf = 0; this.tmo = 0; this.onScreen = true;
    this._tick = function () { self.tick(); };
    this._kick = function () { self.maybeRefresh(); self.kick(); };
    this._glChange = function () { self.paint(clock()); self.kick(); };
    if (window.MotionRest) window.MotionRest.onWake(this._kick);
    if (window.SkyGL) window.SkyGL.onChange(this._glChange);
    document.addEventListener('visibilitychange', this._kick);
    if ('ResizeObserver' in window) {
      this.ro = new ResizeObserver(function () { if (self.measure()) self.paint(clock()); });
      this.ro.observe(el);
    }
    if ('IntersectionObserver' in window) {
      this.io = new IntersectionObserver(function (es) { es.forEach(function (e) { self.onScreen = e.isIntersecting; }); self.kick(); }, { threshold: 0 });
      this.io.observe(el);
    }
    this.load();
  }

  // load reads the calendar as this viewer may see it, the day's events and
  // the day's own weather. A failure leaves whatever is showing in place.
  Sky.prototype.load = function () {
    var self = this, S = this.S, base = '/campaigns/' + encodeURIComponent(this.cid) + '/calendars/' + encodeURIComponent(this.calid);
    this.loadedAt = Date.now();
    return S.getJSON(base).then(function (cal) {
      return Promise.all([
        S.getJSON(base + '/events?year=' + cal.current_year + '&month=' + cal.current_month).catch(function () { return []; }),
        S.dayWeather(self.cid, self.calid, cal)
      ]).then(function (got) {
        if (self.gone) return;
        var events = Array.isArray(got[0]) ? got[0] : (got[0] && got[0].data) || [];
        var prev = self.model;
        self.model = {
          calendar: cal,
          todayEvents: S.eventsToday(cal, events),
          dayWeather: got[1], skym: window.SkyWorld.makeSkym(cal), landSeed: S.seed(self.calid),
          width: 0, height: 0, reduced: self.rm, glide: prev ? prev.glide : null
        };
        self.measure();
        self.paint(clock());
        self.el.classList.add('is-ready');
        self.kick();
        self.announce();
      });
    }).catch(function (err) {
      if (window.console) console.warn('[header-sky] the sky could not be read', err);
    });
  };
  // announce tells the page what was just painted, for words beside the sky
  // (discover_sky.js). It is kept in `now` for a listener that comes later.
  Sky.prototype.announce = function () {
    var cal = this.model.calendar;
    if (!this.W) return;
    var st = this.S.state(this.model, this.rm ? 0 : clock(), 0);
    this.now = {
      calendar: cal, sunDeg: st.altSun, falling: !!st.eve, through: st.tNow - Math.floor(st.tNow),
      weather: st.weatherLabel, moonsUp: st.moons.filter(function (M) { return M.up && M.y < st.L.hor; }).length
    };
    this.el.dispatchEvent(new CustomEvent('chronicle:sky', { detail: this.now }));
  };
  Sky.prototype.maybeRefresh = function () {
    if (!document.hidden && !this.gone && Date.now() - (this.loadedAt || 0) > REFRESH_MS) this.load();
  };

  Sky.prototype.measure = function () {
    var W = this.el.clientWidth, H = this.el.clientHeight;
    if (!W || !H) return false;
    var bw = Math.round(W * this.dpr), bh = Math.round(H * this.dpr);
    if (this.canvas.width !== bw || this.canvas.height !== bh) { this.canvas.width = bw; this.canvas.height = bh; }
    this.W = W; this.H = H;
    return true;
  };

  // paint draws one frame of the sky across the whole header.
  Sky.prototype.paint = function (t) {
    if (!this.model || (!this.W && !this.measure())) return;
    var dt = this.lastPaint ? t - this.lastPaint : 0;
    this.lastPaint = t;
    this.model.width = this.W; this.model.height = this.H;
    var st = this.S.state(this.model, this.rm ? 0 : t, dt);
    this.ctx.setTransform(1, 0, 0, 1, 0, 0);
    this.ctx.clearRect(0, 0, this.canvas.width, this.canvas.height);
    this.S.paint(this.ctx, this, st, this.dpr, 0, !!this.looping);
    this.pace = this.rm ? 0 : this.S.pace(st);
    if (window.SkyReal && window.SkyReal.active() && (!this.shadeAt || t - this.shadeAt > 10)) { this.shadeAt = t; this.shadeWords(); }
    else if (this.shadeAt && !(window.SkyReal && window.SkyReal.active())) { this.shadeAt = 0; this.unshade(); }
  };

  // shadeWords: the realistic sky puts busier land under the header's words. Behind each word that the sky under it
  // would make hard to read (too close to the words' own lightness, or too busy), a soft shade is laid; elsewhere
  // nothing. Read from the canvas every few seconds, never every frame.
  var SHADE_CSS = '.sky-shade{position:relative;isolation:isolate}' +
    '.sky-shade::before{content:"";position:absolute;inset:-6px -12px;z-index:-1;pointer-events:none;border-radius:999px;' +
    'background:radial-gradient(closest-side,rgba(8,10,16,.62),rgba(8,10,16,.34) 60%,rgba(8,10,16,0));}' +
    '.sky-shade-l::before{background:radial-gradient(closest-side,rgba(240,242,246,.55),rgba(240,242,246,.3) 60%,rgba(240,242,246,0));}';
  // unshade: the basic sky took over, so the shades come off.
  Sky.prototype.unshade = function () {
    Array.prototype.forEach.call(document.querySelectorAll('.sky-shade'), function (w) { w.classList.remove('sky-shade', 'sky-shade-l'); });
  };
  Sky.prototype.shadeWords = function () {
    var bar = document.getElementById('app-topbar'); if (!bar || !this.ctx) return;
    if (!document.getElementById('sky-shade-css')) { var st = document.createElement('style'); st.id = 'sky-shade-css'; st.textContent = SHADE_CSS; document.head.appendChild(st); }
    var pic = window.SkyGL && window.SkyGL.picture(this, Math.round(this.W), Math.round(this.H)), from = pic || this.canvas, ctx = pic ? pic.getContext('2d') : this.ctx;
    var cr = this.canvas.getBoundingClientRect(), sx = from.width / Math.max(1, cr.width), sy = from.height / Math.max(1, cr.height);
    var words = bar.querySelectorAll('.tb-left a, .tb-left button, .tb-left span, nav a, header > div > a, header > div > button, header button, header a');
    Array.prototype.forEach.call(words, function (w) {
      if ((!w.textContent || !w.textContent.trim()) && !w.querySelector('i, svg, img')) return;
      if (w.parentElement && w.parentElement.closest('.sky-shade')) return;
      var r = w.getBoundingClientRect(); if (r.width < 4 || r.height < 4) return;
      var x = Math.max(0, Math.floor((r.left - cr.left) * sx)), y = Math.max(0, Math.floor((r.top - cr.top) * sy));
      var ww = Math.min(from.width - x, Math.ceil(r.width * sx)), hh = Math.min(from.height - y, Math.ceil(r.height * sy));
      if (ww < 2 || hh < 2) return;
      var d; try { d = ctx.getImageData(x, y, ww, hh).data; } catch (e) { return; }
      var n = 0, sum = 0, sum2 = 0;
      for (var i = 0; i < d.length; i += pic ? 4 : 16) { var L = (.2126 * d[i] + .7152 * d[i + 1] + .0722 * d[i + 2]) / 255; sum += L; sum2 += L * L; n++; }
      var mean = sum / n, sd = Math.sqrt(Math.max(0, sum2 / n - mean * mean));
      var c = getComputedStyle(w).color.match(/\d+(\.\d+)?/g) || [255, 255, 255], wl = (.2126 * c[0] + .7152 * c[1] + .0722 * c[2]) / 255;
      var need = Math.abs(wl - mean) < .45 || sd > .12;
      w.classList.toggle('sky-shade', need); w.classList.toggle('sky-shade-l', need && wl < .5);
    });
  };

  Sky.prototype.tick = function () {
    this.raf = 0;
    var t = clock();
    if (t - (this.lastPaint || 0) >= this.S.FRAME_S) { this.looping = true; this.paint(t); this.looping = false; }
    this.kick();
  };
  // kick asks for the next frame: the pane's own rate while something visibly moves,
  // the idle rate while only clouds drift, none while still or out of sight.
  Sky.prototype.kick = function () {
    var self = this, live = !this.gone && !document.hidden && !this.rm && this.onScreen && !resting();
    if (live && this.pace === 2) { if (this.tmo) { clearTimeout(this.tmo); this.tmo = 0; } if (!this.raf) this.raf = requestAnimationFrame(this._tick); return; }
    if (this.raf) { cancelAnimationFrame(this.raf); this.raf = 0; }
    if (live && this.pace === 1) { if (!this.tmo) this.tmo = setTimeout(function () { self.tmo = 0; if (!self.raf) self.raf = requestAnimationFrame(self._tick); }, this.S.IDLE_S * 1000); }
    else if (this.tmo) { clearTimeout(this.tmo); this.tmo = 0; }
  };

  Sky.prototype.destroy = function () {
    this.gone = true;
    if (this.raf) cancelAnimationFrame(this.raf);
    if (this.tmo) clearTimeout(this.tmo);
    this.raf = 0; this.tmo = 0;
    if (window.MotionRest) window.MotionRest.offWake(this._kick);
    if (window.SkyGL) { window.SkyGL.offChange(this._glChange); window.SkyGL.release(this); }
    if (this.glHost && this.glHost.parentNode) this.glHost.parentNode.removeChild(this.glHost);
    document.removeEventListener('visibilitychange', this._kick);
    if (this.ro) this.ro.disconnect();
    if (this.io) this.io.disconnect();
  };

  // mount draws the sky into el, or returns null when it cannot, leaving
  // whatever is behind el showing. The Customize page's example header
  // uses it too, so both draw the same sky.
  function mount(el, o) {
    try { return new Sky(el, o); }
    catch (e) { if (window.console) console.warn('[header-sky]', e.message); return null; }
  }
  Chronicle.headerSky = { mount: mount };

  Chronicle.register('header-sky', {
    init: function (el) {
      el._headerSky = mount(el, { campaignId: el.getAttribute('data-campaign-id'), calendarId: el.getAttribute('data-calendar-id') });
    },
    destroy: function (el) {
      if (el._headerSky) el._headerSky.destroy();
      el._headerSky = null;
    }
  });
})();
