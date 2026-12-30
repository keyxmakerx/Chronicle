/**
 * hero_log.js -- the hero's log in the "Items and money" panel.
 *
 * Enter sends a line. The panel is drawn afresh afterwards, so the box takes
 * the cursor back and says that it went.
 */
(function () {
  'use strict';

  function init(el) {
    var hero = el.getAttribute('data-hero-id');
    var form = el.querySelector('form');
    var input = form && form.querySelector('[name="body"]');
    if (!input) return;
    input.addEventListener('keydown', function (e) {
      if (e.key !== 'Enter' || e.isComposing) return;
      e.preventDefault();
      form.requestSubmit();
    });
    form.addEventListener('htmx:afterRequest', function (e) {
      if (e.detail && e.detail.successful) window.__heroLogSent = hero;
    });
    if (window.__heroLogSent !== hero) return;
    window.__heroLogSent = null;
    input.focus({ preventScroll: true });
    // Filled a moment after it is in the page, or nothing reads it out.
    var said = el.querySelector('[data-hl-said]');
    if (said) window.setTimeout(function () { said.textContent = 'Line added.'; }, 100);
  }

  if (window.Chronicle && Chronicle.register) Chronicle.register('hero-log', { init: init });
})();
