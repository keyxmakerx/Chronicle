/*
 * encounter_try.js: "Try it in a fight" on a creature or NPC page.
 *
 * A quiet word for the Director team that opens a drawer running a practice
 * fight: the campaign's heroes against this creature, as its stat block
 * stands. The drawer holds the Fight tab's own widget in practice-only mode,
 * so it plays exactly as the Fight tab does, on the practice routes, and
 * nothing in it reaches players, sheets or the real fight. Closing the
 * drawer ends the practice, as the signed mockup does.
 *
 * Mounted as a page panel (data-widget="encounter-try"); the server adds it
 * only for the Director team.
 */
(function () {
  'use strict';

  if (!window.Chronicle || typeof window.Chronicle.register !== 'function') return;
  var C = window.Chronicle;

  function h(tag, cls, text) {
    var el = document.createElement(tag);
    if (cls) el.className = cls;
    if (text != null && text !== '') el.textContent = text;
    return el;
  }

  var FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

  function trapTab(aside, ev) {
    var f = Array.prototype.filter.call(aside.querySelectorAll(FOCUSABLE), function (n) {
      return n.offsetWidth || n.offsetHeight || n.getClientRects().length;
    });
    if (!f.length) { ev.preventDefault(); return; }
    var first = f[0], last = f[f.length - 1], a = document.activeElement;
    if (ev.shiftKey && (a === first || !aside.contains(a))) { ev.preventDefault(); last.focus(); }
    else if (!ev.shiftKey && (a === last || !aside.contains(a))) { ev.preventDefault(); first.focus(); }
  }

  function open(T) {
    if (T.drawer) return;
    var scrim = h('div', 'enc-scrim');
    scrim.addEventListener('click', function () { close(T); });
    var aside = h('aside', 'enc-drawer enc-try');
    aside.setAttribute('role', 'dialog');
    aside.setAttribute('aria-modal', 'true');
    aside.setAttribute('aria-labelledby', 'enc-try-h-' + T.seq);
    // On the document, not the drawer: a redraw inside can drop focus to the
    // page, and Escape and Tab must still work then.
    var onKey = function (ev) {
      if (ev.key === 'Escape') { ev.stopPropagation(); close(T); }
      else if (ev.key === 'Tab') { ev.stopPropagation(); trapTab(aside, ev); }
    };
    document.addEventListener('keydown', onKey, true);
    var top = h('div', 'enc-d-top');
    var title = h('h2', 'enc-try-h', 'Try it in a fight');
    title.id = 'enc-try-h-' + T.seq;
    top.appendChild(title);
    var x = h('button', 'enc-x enc-try-x');
    x.type = 'button';
    x.setAttribute('aria-label', 'Close and end the practice');
    x.textContent = '\u00d7';
    x.addEventListener('click', function () { close(T); });
    top.appendChild(x);
    var body = h('div', 'enc-d-body enc-try-body');
    body.appendChild(h('p', 'enc-try-note', 'Against your heroes, as their sheets stand. It uses the stat block as it is now, so change a number, end the practice and try again.'));
    var mount = h('div');
    mount.setAttribute('data-widget', 'encounter-run');
    mount.setAttribute('data-campaign-id', T.cid);
    mount.setAttribute('data-practice-only', '1');
    mount.setAttribute('data-practice-creature', T.eid);
    mount.setAttribute('data-conditions', T.conds);
    body.appendChild(mount);
    aside.appendChild(top);
    aside.appendChild(body);
    var root = h('div', 'enc enc-layer');
    root.appendChild(scrim);
    root.appendChild(aside);
    document.body.appendChild(root);
    T.drawer = { root: root, mount: mount, onKey: onKey };
    if (C.mountWidget) C.mountWidget(mount);
    x.focus({ preventScroll: true });
    // The drawer slides in on the next frame so the browser sees it move.
    requestAnimationFrame(function () { root.classList.add('open'); });
  }

  // close ends the practice this drawer began, once its start has settled,
  // so a slow start leaves nothing behind. One it only showed (the Director
  // kept an open one) is left alone.
  function close(T) {
    var d = T.drawer;
    if (!d) return;
    T.drawer = null;
    document.removeEventListener('keydown', d.onKey, true);
    var S = d.mount._erun;
    var none = function () {};
    var started = S && S.starting ? S.starting.catch(none) : Promise.resolve();
    if (C.destroyWidget) C.destroyWidget(d.mount);
    started.then(function () {
      return S && S.saving ? S.saving.catch(none) : null;
    }).then(function () {
      if (!S || !S.mine) return null;
      S.mine = false;
      return C.apiFetch('/campaigns/' + encodeURIComponent(T.cid) + '/encounter-practice', { method: 'DELETE' });
    }).catch(function () { /* an open practice clears itself within a day */ });
    d.root.classList.add('closing');
    d.root.classList.remove('open');
    setTimeout(function () { d.root.remove(); }, 240);
    if (T.word && T.word.isConnected) T.word.focus({ preventScroll: true });
  }

  // Entity pages don't link the encounters stylesheet, so the panel brings
  // it once per page, as the Drops panel does its own.
  function ensureStyles() {
    if (document.querySelector('link[href*="/static/css/encounters.css"]')) return;
    var l = document.createElement('link');
    l.rel = 'stylesheet';
    l.href = '/static/css/encounters.css';
    document.head.appendChild(l);
  }

  var seq = 0;
  C.register('encounter-try', {
    init: function (el) {
      var cid = el.getAttribute('data-campaign-id'), eid = el.getAttribute('data-entity-id');
      if (!cid || !eid || el.getAttribute('data-is-gm') !== 'true') return;
      var T = { el: el, cid: cid, eid: eid, conds: el.getAttribute('data-conditions') || '[]', seq: ++seq, drawer: null };
      el._etry = T;
      ensureStyles();
      el.classList.add('enc-try-line');
      var w = h('button', 'enc-try-word', 'Try it in a fight');
      w.type = 'button';
      w.setAttribute('aria-haspopup', 'dialog');
      w.addEventListener('click', function () { open(T); });
      el.appendChild(w);
      T.word = w;
    },
    destroy: function (el) {
      var T = el._etry;
      if (!T) return;
      close(T);
      el._etry = null;
      el.textContent = '';
    }
  });
})();
