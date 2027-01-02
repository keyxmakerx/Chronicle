/**
 * hero_hands_drag.js - lifting a piece, carrying it and letting it go, for
 * hero_hands.js.
 *
 * window.ChronicleHeroHandsDrag(look, kit) listens on the look's mount and
 * returns { destroy }. A piece comes from a row of the list or off the hero. A
 * mouse lifts it from anywhere on the row; a finger from its picture at once, or
 * from the row after a short hold, so the list still scrolls. Over the hero its
 * place lights up and the figures show what they would become; a place that is
 * taken gives up its piece; back over the list takes a piece off. Escape puts it
 * back. Everything here can also be done with the plus, or the keyboard.
 */
(function () {
  'use strict';

  var HOLD_MS = 320, SLACK = 6, EDGE = 64;

  window.ChronicleHeroHandsDrag = function (look, kit) {
    var root = look.root, carrying = false;
    function $(s) { return look.$(s); }
    function burst() { return window.ChronicleHeroBurst; }
    function dist(a, b) { return Math.sqrt(a * a + b * b); }

    function numbers(key) {
      var info = look.hasNumbers() && look.numbersInfo(), c = info && look.numbersState(info), f = c && info.rest.filter(function (x) { return x.key === key; })[0];
      return f ? { t: 'score', key: key, label: f.label, name: f.label, v: c.place[key] } : null;
    }
    // The piece a place on the hero holds.
    function placed(el) {
      var n = el.closest('.hh-char.is-free');
      if (n) return { it: numbers(n.getAttribute('data-char')), el: n };
      n = el.closest('[data-hh-sock][data-n]');
      if (!n) return null;
      var id = n.getAttribute('data-hh-sock'), name = n.getAttribute('data-n'), st = look.plan.steps.filter(function (s) { return id === 's:' + s.fieldKey || s.levelAsk && id === 'a:' + s.levelAsk.id; })[0], c = st && look.choice(st.fieldKey, name);
      if (!c) return null;
      return { it: st.levelAsk ? { t: 'ans', kind: st.levelAsk.kind, only: st, st: st, c: c, name: c.name } : { t: 'pick', st: st, c: c, name: c.name }, el: n };
    }
    // What is under the pointer that a piece could trade places with.
    function under(it, x, y) {
      var n = document.elementFromPoint(x, y), p = n && root.contains(n) && placed(n);
      if (!p || !p.it) return null;
      if (it.t === 'score') return p.it.t === 'score' && p.it.key !== it.key ? { key: p.it.key, label: p.it.label, name: p.it.label, el: p.el } : null;
      var ok = p.it.t === it.t && p.it.st === it.st && (it.t === 'pick' || it.only && p.it.only === it.only);
      return ok ? { name: p.it.name, el: p.el } : null;
    }

    function lift(ev, it, from, off, held) {
      var id = ev.pointerId, x0 = ev.clientX, y0 = ev.clientY, x = x0, y = y0, vx = 0, vy = 0, tilt = 0, live = false, raf = 0, last = 0;
      var ghost, goal, no = off ? '' : look.refuse(it), over = false, out = false, trade = null, back = '', tint = look.tintOf(it), B = burst();
      // A full choice still takes a piece dropped on the one it replaces.
      var swapOnly = !!no && it.t === 'ans' && !!it.only && !look.isOn(it);

      function start() {
        live = carrying = true;
        if (B) B.ready();
        look.closeTip(true);
        if (look.phone()) { back = look.trayAt; look.setTray('rest'); $('.hh-grip b').textContent = off ? (it.t === 'score' ? 'Drop it on another score' : 'Let go here to take ' + it.name + ' off') : no || 'Let go on the hero to add ' + it.name; }
        look.app().classList.add('is-carrying');
        from.classList.add('is-lifted');
        ghost = document.createElement('div');
        ghost.className = 'hh-ghost';
        ghost.setAttribute('aria-hidden', 'true');
        if (B) { var c = B.tint(tint).c[1]; look.app().style.setProperty('--hh-el', B.css(c, 1)); look.app().style.setProperty('--hh-glow', B.css(c, 0.6)); }
        ghost.innerHTML = '<div>' + look.pic(it) + '</div>';
        look.app().appendChild(ghost);
        place();
        look.anim(ghost.querySelector('.hh-pic'), [{ transform: 'scale(.75)' }, { transform: 'none' }], { duration: kit.ms(120), fill: 'none' });
        if (off && it.t !== 'score') $('.hh-bin').classList.add('is-on');
        if (it.t === 'score') look.$$('.hh-char.is-free').forEach(function (n) { if (n !== from) n.classList.add('is-can'); });
        else {
          goal = look.placeOf(it, !off);
          if (goal) { look.showPlace(goal); goal.classList.add(no ? 'is-cant' : 'is-can'); }
          if (no) { var w = document.createElement('span'); w.className = 'hh-why'; w.textContent = no; ghost.appendChild(w); }
        }
        last = performance.now();
        raf = requestAnimationFrame(frame);
      }
      function place() {
        ghost.style.transform = 'translate(' + x + 'px,' + (y - look.app().getBoundingClientRect().top) + 'px)';
        ghost.firstChild.style.transform = 'rotate(' + tilt.toFixed(1) + 'deg)';
      }
      function frame(t) {
        var dt = Math.max(0.001, (t - last) / 1000), m = $('[data-hh-main]'), r = m.getBoundingClientRect();
        last = t;
        if (look.lively()) tilt += (Math.max(-16, Math.min(16, vx * 0.02)) - tilt) * Math.min(1, dt * 12);
        place();
        if (B && (!no || trade)) B.trail(x, y, tint, vx, vy);
        vx *= 0.86; vy *= 0.86;
        if (over) { if (y < r.top + EDGE) m.scrollTop -= 9; else if (y > r.bottom - EDGE - (look.phone() ? look.trayHeight() : 0)) m.scrollTop += 9; }
        raf = requestAnimationFrame(frame);
      }
      function tryOn(on) {
        look.$$('.hh-try').forEach(function (n) { n.remove(); });
        if (!on || no && !trade) return;
        var was = look.stats(), now = look.peek(it, trade);
        look.$$('[data-stat]').forEach(function (el) {
          var k = el.getAttribute('data-stat');
          if (now[k] == null || now[k] === was[k]) return;
          var s = document.createElement('span');
          s.className = 'hh-try'; s.textContent = now[k];
          el.appendChild(s);
        });
      }
      function move(e) {
        if (e.pointerId !== id) return;
        if (!live) { if (dist(e.clientX - x0, e.clientY - y0) < SLACK) return; start(); }
        vx = vx * 0.5 + (e.clientX - x) * 30; vy = vy * 0.5 + (e.clientY - y) * 30; x = e.clientX; y = e.clientY;
        var n = document.elementFromPoint(x, y), was = over, had = trade;
        out = !!n && $('[data-hh-tray]').contains(n); over = !out && !!n && $('[data-hh-main]').contains(n);
        ghost.classList.toggle('is-flip', x > window.innerWidth - 280);
        $('.hh-bin').classList.toggle('is-hot', out);
        trade = over ? under(it, x, y) : null;
        if (trade && !off && no && !swapOnly) trade = null;
        if ((trade && trade.el) !== (had && had.el)) { if (had) had.el.classList.remove('is-hot'); if (trade) trade.el.classList.add('is-hot'); was = null; }
        if (goal) goal.classList.toggle('is-hot', over && !no && !trade);
        if (over !== was && (!off || it.t === 'score')) tryOn(it.t === 'score' ? !!trade : over);
      }
      function end(e) {
        if (e.pointerId !== id) return;
        ['pointermove', 'pointerup', 'pointercancel'].forEach(function (n) { window.removeEventListener(n, n === 'pointermove' ? move : end); });
        window.removeEventListener('keydown', key, true);
        if (!live) return;
        live = carrying = false;
        cancelAnimationFrame(raf);
        tryOn(false);
        look.app().classList.remove('is-carrying');
        from.classList.remove('is-lifted');
        look.$$('.is-can, .is-cant, .is-hot').forEach(function (n) { n.classList.remove('is-can', 'is-cant', 'is-hot'); });
        $('.hh-bin').classList.remove('is-on', 'is-hot');
        swallow();
        if (back) look.setTray(back);
        var dropped = e.type === 'pointerup', pt = { x: x, y: y }, g = ghost;
        if (dropped && it.t === 'score' && trade) { g.remove(); look.change(function () { return look.put(it, trade); }); return; }
        if (dropped && off && it.t !== 'score' && out) { g.remove(); look.off(it); return; }
        // A piece already on moves onto another place of its own kind.
        if (dropped && over && !off && (!no || trade && swapOnly)) { g.remove(); look.add(it, trade, pt); return; }
        if (dropped && over && !off) look.tell(no + '.');
        home(g);
      }
      // Nothing happened, so it goes back where it came from.
      function home(g) {
        var r = from.getBoundingClientRect(), top = look.app().getBoundingClientRect().top;
        var a = look.lively() && document.body.contains(from) && look.anim(g, [{ transform: g.style.transform }, { transform: 'translate(' + (r.left + 28) + 'px,' + (r.top - top + 28) + 'px)', opacity: 0.2 }], { duration: kit.ms(200) });
        if (a) a.onfinish = function () { g.remove(); }; else g.remove();
      }
      function key(e) {
        if (e.key !== 'Escape' || !live) return;
        e.stopPropagation(); e.preventDefault();
        end({ pointerId: id, type: 'cancel' });
        look.tell('Put back.');
      }
      window.addEventListener('pointermove', move); window.addEventListener('pointerup', end); window.addEventListener('pointercancel', end);
      window.addEventListener('keydown', key, true);
      if (held) { start(); if (navigator.vibrate) navigator.vibrate(8); }
    }

    // The click that ends a carry is not a press on what lies under it.
    function swallow() {
      function stop(e) { e.stopPropagation(); e.preventDefault(); }
      window.addEventListener('click', stop, { capture: true, once: true });
      setTimeout(function () { window.removeEventListener('click', stop, true); }, 60);
    }
    function grab(ev, it, from, off, atOnce) {
      if (ev.button || carrying || look.own || look.busy) return;
      if (ev.pointerType !== 'touch' || atOnce) { lift(ev, it, from, off); return; }
      var x = ev.clientX, y = ev.clientY, wait = setTimeout(function () { stop(); lift(ev, it, from, off, true); }, HOLD_MS);
      function stop(e) {
        if (e && e.type === 'pointermove' && dist(e.clientX - x, e.clientY - y) < 8) return;
        clearTimeout(wait);
        ['pointermove', 'pointerup', 'pointercancel'].forEach(function (n) { window.removeEventListener(n, stop); });
      }
      ['pointermove', 'pointerup', 'pointercancel'].forEach(function (n) { window.addEventListener(n, stop); });
    }

    function down(ev) {
      var t = ev.target, row = t.closest('.hh-row');
      if (row) {
        var it = look.items[+row.getAttribute('data-hh-i')];
        if (it && !look.isOn(it) && !t.closest('.hh-ic')) grab(ev, it, row, false, !!t.closest('.hh-pic'));
        return;
      }
      var p = t.closest('[data-hh-main]') && placed(t);
      if (p && p.it && !(p.it.t === 'pick' && look.locked(p.it.st))) grab(ev, p.it, p.el, true, !!t.closest('.hh-pic, .hh-char'));
    }
    function still(ev) { if (carrying) ev.preventDefault(); }
    function grip(ev) {
      var g = ev.target.closest('.hh-grip');
      if (!g || !look.phone()) return;
      var tray = $('[data-hh-tray]'), y0 = ev.clientY, h0 = look.trayHeight(), h = h0, moved = false, v = 0, y = y0;
      tray.classList.add('is-grip');
      function mv(e) { if (Math.abs(e.clientY - y0) > 4) moved = true; v = e.clientY - y; y = e.clientY; h = Math.max(60, Math.min(look.trayHeight('full'), h0 + y0 - y)); tray.style.height = h + 'px'; }
      function up() {
        window.removeEventListener('pointermove', mv); window.removeEventListener('pointerup', up); window.removeEventListener('pointercancel', up);
        tray.classList.remove('is-grip');
        if (!moved) return;
        swallow();
        var near = ['rest', 'half', 'full'].sort(function (a, b) { return Math.abs(look.trayHeight(a) - h + v * 12) - Math.abs(look.trayHeight(b) - h + v * 12); })[0];
        look.setTray(near);
      }
      window.addEventListener('pointermove', mv); window.addEventListener('pointerup', up); window.addEventListener('pointercancel', up);
    }
    root.addEventListener('pointerdown', down);
    root.addEventListener('pointerdown', grip);
    root.addEventListener('click', function (ev) { if (ev.target.closest('.hh-grip') && look.phone()) look.setTray(look.trayAt === 'rest' ? 'half' : 'rest'); });
    root.addEventListener('dragstart', function (ev) { if (ev.target.closest('.hh')) ev.preventDefault(); });
    root.addEventListener('contextmenu', function (ev) { if (carrying || ev.target.closest('.hh-row') && window.matchMedia('(pointer: coarse)').matches) ev.preventDefault(); });
    document.addEventListener('touchmove', still, { passive: false });
    return { destroy: function () { document.removeEventListener('touchmove', still); } };
  };
})();
