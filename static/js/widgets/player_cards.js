/**
 * player_cards.js -- the players' screen's Turn order and Trackers cards,
 * read again while the screen is open.
 *
 * Mount: <div data-widget="player-cards" data-card="fight|trackers" data-url="...">
 * around a card's server-drawn body. Only that body is fetched and swapped, so
 * a half-typed note elsewhere on the screen is never lost. The live socket is
 * the Table's (table.js), which tells the page with window events that carry
 * nothing; what this viewer may see is decided by the server on each read.
 *
 * After a swap the wrapper dispatches a bubbling 'dms:card-changed' with
 * detail {card}.
 */
(function () {
  'use strict';

  var WAIT = 300; // one action at the table can send several messages

  var CARDS = {
    fight: { event: 'chronicle:fight-stale', root: '[data-pls-fight]' },
    trackers: { event: 'chronicle:trackers-changed', root: '[data-pls-trackers]' }
  };

  function init(el) {
    var card = el.getAttribute('data-card');
    var url = el.getAttribute('data-url');
    var spec = CARDS[card];
    if (!spec || !url) return;
    var timer = null, asked = 0, last = null;

    function summary() {
      var body = el.querySelector(spec.root);
      var sec = el.closest('.dms-sec');
      var line = sec && sec.querySelector('.dms-sec-sum');
      if (body && line) line.textContent = body.getAttribute('data-summary') || '';
    }

    function swap(html) {
      var tmp = document.createElement('template');
      tmp.innerHTML = html;
      // Anything but the card itself (a sign-in page after a redirect) is
      // not drawn.
      if (!tmp.content.querySelector(spec.root)) return;
      if (html === last) return;
      last = html;
      var active = document.activeElement;
      var href = active && el.contains(active) ? active.getAttribute('href') : null;
      el.innerHTML = html;
      if (href) {
        Array.prototype.forEach.call(el.querySelectorAll('a'), function (a) {
          if (a.getAttribute('href') === href) a.focus({ preventScroll: true });
        });
      }
      summary();
      el.dispatchEvent(new CustomEvent('dms:card-changed', { bubbles: true, detail: { card: card } }));
    }

    function read() {
      var mine = ++asked;
      Chronicle.apiFetch(url, { headers: { Accept: 'text/html' } }).then(function (res) {
        if (!res.ok) return null;
        return res.text();
      }).then(function (html) {
        // A slower, older answer never replaces a newer one.
        if (html !== null && mine === asked) swap(html);
      }).catch(function () { /* the old markup stays */ });
    }

    function stale() {
      if (!el.isConnected) { off(); return; }
      clearTimeout(timer);
      timer = setTimeout(read, WAIT);
    }

    function off() {
      window.removeEventListener(spec.event, stale);
      clearTimeout(timer);
      asked++;
    }

    el._plsCard = { off: off };
    window.addEventListener(spec.event, stale);
    // A card mounts when first shown, which can be long after it was drawn.
    read();
  }

  function destroy(el) {
    if (el._plsCard) el._plsCard.off();
    delete el._plsCard;
  }

  Chronicle.register('player-cards', { init: init, destroy: destroy });
})();
