/**
 * The logbook
 *
 * Every recap on one page (internal/plugins/sessions/logbook.templ) beside a
 * rail of nights. The rail's rows are plain links and work without this file,
 * which adds two things:
 *
 *   - The marker on the rail follows the reading: it slides from one night's
 *     dot towards the next as that night is read, and the dots behind it fill.
 *     Under Calm and Off it steps from dot to dot.
 *   - On a narrow page the rail folds into one line that names the night being
 *     read and drapes the list when pressed.
 *
 * The page scrolls inside #main-content, so that is what is watched. Measuring
 * happens once a frame at most, and only while something scrolls or resizes:
 * there is no loop to rest.
 */
(function () {
  'use strict';

  // ---- Pure helpers (unit-tested in test/js/logbook.test.mjs) ----

  /** motionOf: how much motion the page allows ('full' | 'calm' | 'off'). */
  function motionOf(attr, reduced) {
    if (reduced) return 'off';
    return attr === 'calm' || attr === 'off' ? attr : 'full';
  }

  /**
   * reading: which night is being read and how far through it, from the
   * nights' tops and the last one's bottom (px from the top of the page area).
   * At the very end of the page it is the last night, even when that one is too
   * short to reach the line; between nights `part` runs 0 to 1.
   */
  function reading(tops, end, atEnd, line) {
    if (!tops.length) return { index: -1, part: 0 };
    if (atEnd) return { index: tops.length - 1, part: 0 };
    var i = 0;
    for (var k = 0; k < tops.length; k++) if (tops[k] <= line) i = k;
    var stop = i + 1 < tops.length ? tops[i + 1] : end;
    var part = stop > tops[i] ? (line - tops[i]) / (stop - tops[i]) : 0;
    return { index: i, part: Math.max(0, Math.min(1, part)) };
  }

  /**
   * markTop: where the marker sits on the rail, from the dots' offsets. Only
   * full motion slides between dots, and the last night has no dot to slide to.
   */
  function markTop(stops, at, motion) {
    if (at.index < 0 || !stops.length) return 0;
    var here = stops[at.index];
    var next = stops[at.index + 1];
    if (motion !== 'full' || next === undefined) return here;
    return here + (next - here) * at.part;
  }

  /**
   * keepInView: the rail's scroll position that shows the row from top to
   * bottom with some air around it, or its present one when it already does.
   */
  function keepInView(scroll, height, top, bottom, air) {
    if (top - air < scroll) return Math.max(0, top - air);
    if (bottom + air > scroll + height) return bottom + air - height;
    return scroll;
  }

  if (typeof module !== 'undefined' && module.exports) {
    module.exports = { motionOf: motionOf, reading: reading, markTop: markTop, keepInView: keepInView };
  }
  if (typeof document === 'undefined') return;

  function level() {
    var reduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    return motionOf(document.documentElement.getAttribute('data-motion'), reduced);
  }

  function mount(root) {
    var area = root.closest('#main-content') || document.scrollingElement;
    var rail = root.querySelector('.lb-rail');
    var panel = root.querySelector('.lb-panel');
    var mark = root.querySelector('[data-lb-mark]');
    var fill = root.querySelector('[data-lb-fill]');
    var now = root.querySelector('[data-lb-now]');
    var nowName = root.querySelector('[data-lb-now-name]');
    var nowDay = root.querySelector('[data-lb-now-day]');
    var stops = [].slice.call(root.querySelectorAll('[data-lb-stop]'));
    var nights = [].slice.call(root.querySelectorAll('[data-lb-night]'));
    var current = -1;
    var counts = false;
    var frame = 0;
    if (!nights.length) return function () {};

    function scroller() {
      return panel.scrollHeight > panel.clientHeight + 1 ? panel : rail;
    }

    function draw() {
      frame = 0;
      var top = area.getBoundingClientRect().top;
      var tops = nights.map(function (n) { return n.getBoundingClientRect().top - top; });
      var last = nights[nights.length - 1];
      var atEnd = area.scrollTop > 0 && area.scrollTop + area.clientHeight >= area.scrollHeight - 2;
      // The line is where a pressed row lands its night, so the marker then
      // rests exactly on that night's dot.
      var line = (parseFloat(getComputedStyle(nights[0]).scrollMarginTop) || 0) + 2;
      var at = reading(tops, last.getBoundingClientRect().bottom - top, atEnd, line);
      var y = markTop(stops.map(function (s) { return s.offsetTop; }), at, level());
      mark.style.transform = 'translateY(' + y + 'px)';
      fill.style.transform = 'scaleY(' + (fill.offsetHeight ? y / fill.offsetHeight : 0) + ')';
      // While the night's own heading shows, the line above it counts the
      // nights instead of saying the same name again.
      var head = nights[at.index].querySelector('.lb-h');
      var counting = !!head && head.getBoundingClientRect().bottom > now.getBoundingClientRect().bottom;
      if (at.index === current && counting === counts) return;
      current = at.index;
      counts = counting;
      now.toggleAttribute('data-counting', counting);
      stops.forEach(function (s, i) {
        s.classList.toggle('is-read', i <= current);
        if (i === current) s.setAttribute('aria-current', 'location');
        else s.removeAttribute('aria-current');
      });
      var stop = stops[current];
      // Copies of the elements themselves, since dates.js may still be about to
      // rewrite a date. A night named by its date has no separate day.
      if (counting) nowName.textContent = 'Night ' + (current + 1) + ' of ' + nights.length;
      else nowName.innerHTML = stop.querySelector('.lb-name').innerHTML;
      var day = stop.querySelector('[data-lb-day]');
      nowDay.innerHTML = day ? day.innerHTML : '';
      var box = scroller();
      box.scrollTop = keepInView(box.scrollTop, box.clientHeight, stop.offsetTop, stop.offsetTop + stop.offsetHeight, 24);
    }

    function later() { if (!frame) frame = requestAnimationFrame(draw); }

    function open(on) {
      rail.classList.toggle('is-open', on);
      now.setAttribute('aria-expanded', String(on));
    }

    function onNow() { open(!rail.classList.contains('is-open')); }

    function onStop(e) {
      var stop = e.target.closest('[data-lb-stop]');
      if (!stop || e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
      var night = nights[stops.indexOf(stop)];
      if (!night) return;
      e.preventDefault();
      open(false);
      night.scrollIntoView({ behavior: level() === 'full' ? 'smooth' : 'auto', block: 'start' });
      // The address keeps the night, so the page can be shared or reloaded there.
      history.replaceState(history.state, '', '#' + night.id);
      var h = night.querySelector('.lb-h a');
      if (h) h.focus({ preventScroll: true });
    }

    function onKey(e) {
      if (e.key !== 'Escape' || !rail.classList.contains('is-open')) return;
      open(false);
      now.focus();
    }

    function onOutside(e) {
      if (!rail.contains(e.target) && !now.contains(e.target)) open(false);
    }

    // A link from elsewhere names a night. The browser may go there before the
    // stylesheet that lays the page out is in, so it is done again once it is.
    function arrive() {
      var to = nights.filter(function (n) { return '#' + n.id === location.hash; })[0];
      if (!to) return;
      to.scrollIntoView({ block: 'start' });
      var css = document.querySelector('link[href*="logbook.css"]');
      if (css && !css.sheet) css.addEventListener('load', function () { to.scrollIntoView({ block: 'start' }); later(); }, { once: true });
    }

    now.addEventListener('click', onNow);
    rail.addEventListener('click', onStop);
    root.addEventListener('keydown', onKey);
    document.addEventListener('pointerdown', onOutside);
    area.addEventListener('scroll', later, { passive: true });
    // A picture that loads, a panel that docks and a turned phone all move the nights.
    var sizes = window.ResizeObserver ? new ResizeObserver(later) : null;
    if (sizes) sizes.observe(root);
    root.classList.add('is-on');
    arrive();
    draw();

    return function () {
      document.removeEventListener('pointerdown', onOutside);
      area.removeEventListener('scroll', later);
      if (sizes) sizes.disconnect();
      if (frame) cancelAnimationFrame(frame);
    };
  }

  if (window.Chronicle && window.Chronicle.register) {
    window.Chronicle.register('logbook', {
      init: function (el) { el.__logbook = mount(el); },
      destroy: function (el) { if (el.__logbook) { el.__logbook(); el.__logbook = null; } }
    });
  }
})();
