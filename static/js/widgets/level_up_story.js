/**
 * level_up_story.js - the player's level-up story: cards tapped through one at
 * a time, the choices they hold, and the posts that open, put away and finish
 * it (dmscreen/levelup_story.templ draws the page).
 *
 * Every control carries an inline handler built Go-side that calls in here, so
 * a boosted navigation that swaps the page in needs no script to run. The
 * widget's own part is small: it asks for the hold when the page opens, renews
 * it while the page stays open, and watches the arrow keys.
 */
(function () {
  'use strict';

  window.Chronicle = window.Chronicle || {};
  var C = window.Chronicle;

  var RENEW_MS = 30000;
  var live = null; // { el, timer, onKey }

  function rootOf(el) {
    return el && el.closest ? el.closest('[data-lus]') : null;
  }

  function cardList(r) {
    return Array.prototype.slice.call(r.querySelectorAll('[data-lus-card]'));
  }

  function current(r) {
    var cs = cardList(r);
    for (var i = 0; i < cs.length; i++) if (!cs[i].hidden) return i;
    return 0;
  }

  function chosen(card) {
    return Array.prototype.slice.call(card.querySelectorAll('[data-lus-opt][aria-checked="true"]'));
  }

  function showErr(r, msg) {
    var e = r.querySelector('[data-lus-err]');
    if (!e) return;
    e.textContent = msg || '';
    e.hidden = !msg;
  }

  // An ask's Next waits for exactly its count of picks; its label names the one
  // thing chosen when there is just one.
  function refresh(card) {
    var next = card.querySelector('[data-lus-next]');
    if (!next || card.getAttribute('data-kind') !== 'ask') return;
    var want = parseInt(card.getAttribute('data-count'), 10) || 1;
    var picked = chosen(card);
    next.disabled = picked.length !== want;
    next.textContent = picked.length === 1 && want === 1 ? 'Take ' + picked[0].getAttribute('data-name') : 'Next';
  }

  function show(r, n) {
    var cs = cardList(r);
    if (n < 0 || n >= cs.length) return;
    cs.forEach(function (c, i) { c.hidden = i !== n; });
    Array.prototype.forEach.call(r.querySelectorAll('[data-lus-seg]'), function (s, i) {
      s.setAttribute('data-done', i <= n ? 'true' : 'false');
    });
    showErr(r, '');
    var heading = cs[n].querySelector('h1');
    if (heading) { heading.setAttribute('tabindex', '-1'); heading.focus({ preventScroll: true }); }
    refresh(cs[n]);
  }

  function pick(btn) {
    var r = rootOf(btn);
    var card = btn.closest('[data-lus-card]');
    if (!r || !card || r.getAttribute('data-state') !== 'ready') return;
    var on = btn.getAttribute('aria-checked') === 'true';
    if (card.getAttribute('data-kind') === 'ask') {
      var want = parseInt(card.getAttribute('data-count'), 10) || 1;
      if (want === 1) {
        // One answer: choosing another replaces it.
        chosen(card).forEach(function (o) { o.setAttribute('aria-checked', 'false'); });
        btn.setAttribute('aria-checked', 'true');
      } else if (on) {
        btn.setAttribute('aria-checked', 'false');
      } else if (chosen(card).length < want) {
        btn.setAttribute('aria-checked', 'true');
      }
    } else {
      btn.setAttribute('aria-checked', on ? 'false' : 'true');
    }
    refresh(card);
  }

  function next(btn) {
    var r = rootOf(btn);
    if (!r || btn.disabled || r.getAttribute('data-state') !== 'ready') return;
    show(r, current(r) + 1);
  }

  function back(btn) {
    var r = rootOf(btn);
    if (r) show(r, current(r) - 1);
  }

  function leave(r) {
    var url = r.getAttribute('data-back-url');
    if (url) window.location.assign(url);
  }

  // Later puts the story away: the row stays open and the card on the hero's
  // page keeps offering it. Leaving never waits on the post.
  function later(btn) {
    var r = rootOf(btn);
    if (!r) return;
    var url = r.getAttribute('data-later-url');
    var go = function () { leave(r); };
    if (!url || r.getAttribute('data-state') !== 'ready') return go();
    btn.disabled = true;
    C.apiFetch(url, { method: 'POST' }).then(go, go);
  }

  function collect(r) {
    var asks = {};
    var extras = [];
    cardList(r).forEach(function (c) {
      var names = chosen(c).map(function (o) { return o.getAttribute('data-name'); });
      if (c.getAttribute('data-kind') === 'ask') asks[c.getAttribute('data-ask-id')] = names;
      else if (c.getAttribute('data-kind') === 'extras') extras = names;
    });
    return { asks: asks, extras: extras };
  }

  function finish(btn) {
    var r = rootOf(btn);
    if (!r || btn.disabled || r.getAttribute('data-state') !== 'ready') return;
    btn.disabled = true;
    showErr(r, '');
    C.apiFetch(r.getAttribute('data-picks-url'), { method: 'POST', body: collect(r) }).then(function (resp) {
      if (resp.ok) { leave(r); return null; }
      return resp.json().catch(function () { return {}; }).then(function (j) {
        showErr(r, (j && j.message) || 'That could not be saved. Try again.');
        btn.disabled = false;
      });
    }).catch(function () {
      showErr(r, 'That could not be saved. Try again.');
      btn.disabled = false;
    });
  }

  // Asking again while holding the level-up renews it; the reply says whether
  // another window has it.
  function open(r) {
    return C.apiFetch(r.getAttribute('data-open-url'), { method: 'POST' }).then(function (resp) {
      if (!resp.ok) throw new Error('refused');
      return resp.json();
    }).then(function (j) {
      if (j && j.held) {
        r.setAttribute('data-state', 'held');
        r.querySelector('[data-lus-held]').hidden = false;
        return;
      }
      if (r.getAttribute('data-state') === 'opening') {
        r.setAttribute('data-state', 'ready');
        show(r, 0);
      }
    });
  }

  function typing(t) {
    if (!t) return false;
    var tag = (t.tagName || '').toLowerCase();
    return tag === 'input' || tag === 'textarea' || tag === 'select' || !!t.isContentEditable;
  }

  function stop() {
    if (!live) return;
    if (live.timer) clearInterval(live.timer);
    document.removeEventListener('keydown', live.onKey);
    document.documentElement.removeAttribute('data-full-surface');
    live = null;
  }

  C.levelUpStory = { pick: pick, next: next, back: back, later: later, finish: finish };

  if (C.register) {
    Chronicle.register('level-up-story', {
      init: function (el) {
        stop();
        document.documentElement.setAttribute('data-full-surface', '');
        var onKey = function (e) {
          if (e.ctrlKey || e.metaKey || e.altKey || e.defaultPrevented || typing(e.target)) return;
          if (el.getAttribute('data-state') !== 'ready') return;
          if (e.key === 'ArrowRight') {
            var nb = cardList(el)[current(el)].querySelector('[data-lus-next]');
            if (nb && !nb.disabled) { e.preventDefault(); next(nb); }
          } else if (e.key === 'ArrowLeft') {
            e.preventDefault();
            show(el, current(el) - 1);
          }
        };
        document.addEventListener('keydown', onKey);
        live = { el: el, onKey: onKey, timer: null };
        open(el).then(function () {
          if (live && live.el === el && el.getAttribute('data-state') === 'ready') {
            live.timer = setInterval(function () { open(el).catch(function () {}); }, RENEW_MS);
          }
        }).catch(function () {
          // A failed open shows the story as read-only rather than a blank page.
          el.setAttribute('data-state', 'held');
          el.querySelector('[data-lus-held]').textContent = 'This level-up could not be opened. Reload the page to try again.';
          el.querySelector('[data-lus-held]').hidden = false;
        });
      },
      destroy: function () { stop(); }
    });
  }
})();
