/**
 * discover_sky.js -- the words over the sky on the front page
 * (data-widget="discover-sky", campaigns/discover.templ).
 *
 * "Right now in The Lantern Coast: dusk, two moons up, the 9th of Threshing".
 * header_sky.js paints the sky beside it and announces what it painted
 * ('chronicle:sky' on the element); this says the same thing, so the words
 * never promise a moon the picture doesn't show. No sky, no words: the line
 * stays hidden and the still picture stands alone.
 */
(function () {
  'use strict';

  var NUMBERS = ['no', 'one', 'two', 'three', 'four', 'five', 'six', 'seven', 'eight', 'nine'];

  /** ordinal: 1 is "1st", 12 is "12th", 23 is "23rd". */
  function ordinal(n) {
    var tens = n % 100;
    if (tens >= 11 && tens <= 13) return n + 'th';
    return n + (['th', 'st', 'nd', 'rd'][n % 10] || 'th');
  }

  /**
   * dayPart: the part of the day from the sun's height in degrees, whether it
   * is on its way down, and how far through the day it is (0 to 1).
   */
  function dayPart(sunDeg, falling, through) {
    if (sunDeg < -12) return 'night';
    if (sunDeg < 4) return falling ? 'dusk' : 'dawn';
    if (through < 0.44) return 'morning';
    if (through < 0.56) return 'midday';
    return 'afternoon';
  }

  /** moonWords: "two moons up"; a world with one moon says "the moon is up". Nothing when none is. */
  function moonWords(up, all) {
    if (!up) return '';
    if (all === 1) return 'the moon is up';
    return (NUMBERS[up] || up) + (up === 1 ? ' moon' : ' moons') + ' up';
  }

  /** dateWords: "the 9th of Threshing", or "Midwinter" for a one-day month outside the count. */
  function dateWords(cal) {
    var month = (cal.months || [])[cal.current_month - 1];
    if (!month || !cal.current_day) return '';
    if (month.is_intercalary && month.days === 1) return month.name;
    return 'the ' + ordinal(cal.current_day) + ' of ' + month.name;
  }

  /** sentence: the whole line, leaving out what there is nothing to say about. */
  function sentence(world, cal, sky) {
    var parts = [
      dayPart(sky.sunDeg, sky.falling, sky.through),
      sky.weather && sky.weather !== 'Clear skies' ? sky.weather.toLowerCase() : '',
      moonWords(sky.moonsUp, (cal.moons || []).length),
      dateWords(cal)
    ].filter(Boolean);
    return 'Right now in ' + world + ': ' + parts.join(', ');
  }

  if (typeof module !== 'undefined' && module.exports) {
    module.exports = { ordinal: ordinal, dayPart: dayPart, moonWords: moonWords, dateWords: dateWords, sentence: sentence };
  }
  if (typeof document === 'undefined') return;

  Chronicle.register('discover-sky', {
    init: function (el) {
      var sky = el.parentNode.querySelector('[data-widget="header-sky"]');
      if (!sky) return;
      function say(got) {
        el.textContent = sentence(el.getAttribute('data-world'), got.calendar, got);
        el.hidden = false;
      }
      el._onSky = function (e) { say(e.detail); };
      el._sky = sky;
      sky.addEventListener('chronicle:sky', el._onSky);
      // The sky may have been painted before this arrived.
      if (sky._headerSky && sky._headerSky.now) say(sky._headerSky.now);
    },
    destroy: function (el) {
      if (el._sky) el._sky.removeEventListener('chronicle:sky', el._onSky);
      el._sky = null;
    }
  });
})();
