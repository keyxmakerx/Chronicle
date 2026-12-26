/**
 * hero_threads.js -- a hero's story threads (data-widget="hero-threads"), on
 * the hero's page (with data-hero) and in the DM Screen's party card
 *
 * The server draws both (threads.templ) and decides what each reader gets.
 * This sends one change at a time and asks for a fresh drawing after it.
 */
(function () {
  'use strict';

  // The page block's open forms, with the words and page in them, by campaign
  // and hero, so a redraw costs nobody what they were typing.
  var keep = {};
  var CHANGED = 'chronicle:hero-threads';
  var screenDue = 0;
  // The control the last change came from, so a redraw gives the focus back.
  var held = null;

  // The party card holds several of these, and one redraw serves them all.
  function redrawScreen() {
    clearTimeout(screenDue);
    screenDue = setTimeout(function () { if (window.htmx) window.htmx.trigger(document.body, 'dms-refresh'); }, 0);
  }

  function init(el) {
    var cid = el.getAttribute('data-campaign'), hero = el.getAttribute('data-hero') || '';
    var base = '/campaigns/' + encodeURIComponent(cid) + '/hero-threads';
    var on = base + '/on/' + encodeURIComponent(hero);
    var st = hero ? (keep[cid + hero] = keep[cid + hero] || {}) : {};
    var part = hero ? 'page' : el.classList.contains('sth-list') ? 'list' : 'lead';
    var timer = 0, seq = 0, redrawing = false, again = false;

    function $(sel, root) { return (root || el).querySelector(sel); }
    function $$(sel, root) { return Array.prototype.slice.call((root || el).querySelectorAll(sel)); }

    function fail(msg) {
      var p = $('[data-sth-err]');
      p.textContent = msg || 'That could not be saved. Check the connection and try again.';
      p.hidden = false;
      p.scrollIntoView({ block: 'nearest' });
    }

    function send(method, path, body) {
      return Chronicle.apiFetch(path, { method: method, body: body }).then(function (r) {
        if (r.ok) return null;
        return r.json().catch(function () { return {}; }).then(function (j) { throw new Error(j.message || j.error || ''); });
      });
    }

    function redraw() { document.dispatchEvent(new CustomEvent(CHANGED, { detail: { campaign: cid } })); }

    function onChanged(e) {
      if (!el.isConnected) { el._sthOff(); return; }
      if (e.detail.campaign !== cid) return;
      if (!hero) { redrawScreen(); return; }
      if (!window.htmx) return;
      // A change that lands while a redraw is on its way needs another one.
      if (redrawing) { again = true; return; }
      redrawing = true;
      if (el.contains(document.activeElement)) hold(document.activeElement);
      window.htmx.ajax('GET', on, { target: el, swap: 'outerHTML' }).catch(function () {}).then(function () {
        redrawing = false;
        if (again) { again = false; redraw(); }
      });
    }

    // hold remembers a control by its row, its form and what it does.
    function hold(x) {
      var r = x.closest('[data-sth-id]'), f = formOf(x), what = '';
      Array.prototype.forEach.call(x.attributes, function (a) { if (!what && a.name.indexOf('data-sth-') === 0) what = a.name; });
      held = {
        campaign: cid, part: part, id: r ? r.getAttribute('data-sth-id') : '', what: what,
        toggle: x.getAttribute('data-sth-toggle'), form: f ? f.getAttribute('data-sth-form') : '', at: x.selectionStart
      };
    }

    // refocus finds that control again, or the nearest one left. It leaves the
    // focus alone when the person has put it somewhere else.
    function refocus() {
      var h = held;
      if (!h || h.campaign !== cid || h.part !== part) return;
      var r = h.id ? $$('[data-sth-id]').concat(el).filter(function (x) { return x.getAttribute('data-sth-id') === h.id; })[0] : null;
      if (!r && part === 'lead') return;
      held = null;
      if (document.activeElement && document.activeElement !== document.body) return;
      var f = h.form && form(h.form);
      var root = f && !f.hidden ? f : r || el;
      var to = h.what && $$('[' + h.what + ']', root).filter(function (x) { return !h.toggle || x.getAttribute('data-sth-toggle') === h.toggle; })[0];
      if (!to || !to.offsetParent) to = $$('button:not([disabled])', r || el).filter(function (x) { return x.offsetParent; })[0];
      if (!to) return;
      to.focus({ preventScroll: true });
      if (typeof h.at === 'number' && to.setSelectionRange) to.setSelectionRange(h.at, h.at);
    }

    function press(b, method, path, body, then) {
      hold(b);
      b.disabled = true;
      b.setAttribute('aria-busy', 'true');
      return send(method, path, body).then(function () {
        if (then) then();
        redraw();
      }).catch(function (e) {
        b.disabled = false;
        b.removeAttribute('aria-busy');
        held = null;
        fail(e.message);
      });
    }

    function thread(b) { return base + '/' + b.closest('[data-sth-id]').getAttribute('data-sth-id'); }
    function formOf(b) { return b.closest('[data-sth-form]'); }
    function form(name) { return $$('[data-sth-form]').filter(function (f) { return f.getAttribute('data-sth-form') === name; })[0]; }

    function toggle(name, open, focus) {
      var f = form(name);
      if (!f) return;
      f.hidden = !open;
      f.classList.toggle('sth-in', open && focus);
      $$('[data-sth-toggle]').forEach(function (b) {
        if (b.getAttribute('data-sth-toggle') === name) b.setAttribute('aria-expanded', String(open));
      });
      if (!open) { delete st[name]; return; }
      st[name] = st[name] || {};
      if (!focus) return;
      $('[data-sth-words],[data-sth-q]', f).focus({ preventScroll: true });
      f.scrollIntoView({ block: 'nearest' });
    }

    // Kept as it is typed, because a redraw takes the block away without a
    // word to it.
    function note(f) {
      var text = $('[data-sth-words]', f);
      if (text) st[f.getAttribute('data-sth-form')] = { words: text.value, page: f.sthPage };
    }

    // pick shows the page a thread is about; an empty id asks for one again.
    function pick(f, id, name) {
      f.sthPage = { id: id, name: name };
      note(f);
      $('[data-sth-picked]', f).hidden = !id;
      $('[data-sth-name]', f).textContent = name;
      $('[data-sth-ask]', f).hidden = !!id;
      $('[data-sth-hits]', f).textContent = '';
      $('[data-sth-q]', f).value = '';
    }

    // What the form changes. The page goes along only when it was touched, so
    // saving the words never drops a page this reader isn't shown.
    function filled(f) {
      var text = $('[data-sth-words]', f);
      if (!text.value.trim()) { text.focus(); return null; }
      var body = { body: text.value };
      if (f.sthPage) body.about = f.sthPage.id;
      return body;
    }

    function forget(f) { delete st[f.getAttribute('data-sth-form')]; }

    function find(f) {
      var mine = ++seq, list = $('[data-sth-hits]', f), q = $('[data-sth-q]', f).value.trim();
      if (q.length < 2) { list.textContent = ''; return; }
      Chronicle.apiFetch(on + '/pages?q=' + encodeURIComponent(q)).then(function (r) {
        if (!r.ok) throw new Error('');
        return r.json();
      }).then(function (j) {
        if (mine !== seq) return;
        list.textContent = '';
        (j.data || []).forEach(function (p) {
          var li = document.createElement('li'), b = document.createElement('button');
          var n = document.createElement('span'), k = document.createElement('span');
          b.type = 'button';
          b.setAttribute('data-sth-take', p.id);
          n.textContent = p.name; k.textContent = p.kind; k.className = 'sth-sub';
          b.appendChild(n); b.appendChild(k); li.appendChild(b); list.appendChild(li);
        });
        if ((j.data || []).length) return;
        var none = document.createElement('li');
        none.className = 'sth-sub';
        none.textContent = 'No page by that name.';
        list.appendChild(none);
      }).catch(function () { if (mine === seq) fail('Pages could not be read. Try again.'); });
    }

    function came(b) {
      var path = thread(b) + '/came-up', was = b.getAttribute('data-was');
      press(b, 'POST', path, undefined, function () {
        Chronicle.notify('Noted. It came up.', 'success', { undo: function () {
          send('POST', path + '/undo', { was: was }).then(redraw)
            .catch(function (e) { Chronicle.notify(e.message || 'That could not be undone.', 'error'); });
        } });
      });
    }

    function remove(b) {
      Chronicle.askHere(b, {
        ask: 'Remove this thread?', detail: 'It can’t be brought back.', yes: 'Remove it',
        onYes: function () { press(b, 'DELETE', thread(b), undefined, function () { if (formOf(b)) forget(formOf(b)); }); }
      });
    }

    function onClick(e) {
      var b = e.target.closest && e.target.closest('button');
      if (!b || !el.contains(b)) return;
      var has = function (a) { return b.hasAttribute(a); }, f = formOf(b), body;
      if (has('data-sth-toggle')) { toggle(b.getAttribute('data-sth-toggle'), b.getAttribute('aria-expanded') !== 'true', true);
      } else if (has('data-sth-plan')) { press(b, 'PUT', thread(b) + '/plan', { session: b.getAttribute('data-sth-plan'), date: b.getAttribute('data-date') });
      } else if (has('data-sth-unplan')) { press(b, 'PUT', thread(b) + '/plan', {});
      } else if (has('data-sth-came')) { came(b);
      } else if (has('data-sth-settle')) { press(b, 'PUT', thread(b) + '/settled', { settled: b.getAttribute('data-sth-settle') === 'true' });
      } else if (has('data-sth-del')) { remove(b);
      } else if (has('data-sth-unfollow')) { press(b, 'DELETE', thread(b) + '/follows/' + encodeURIComponent(b.getAttribute('data-sth-unfollow')));
      } else if (has('data-sth-unpick')) {
        pick(f, '', '');
        // With no page shown at first there is none to take off: one this
        // reader isn't shown must stay.
        if ($('[data-sth-had]', f).getAttribute('data-sth-had') === 'false') { f.sthPage = undefined; note(f); }
        $('[data-sth-q]', f).focus();
      } else if (has('data-sth-take')) {
        if (f.hasAttribute('data-sth-follow')) press(b, 'POST', thread(b) + '/follows', { page: b.getAttribute('data-sth-take') }, function () { forget(f); });
        else { pick(f, b.getAttribute('data-sth-take'), b.firstChild.textContent); $('[data-sth-unpick]', f).focus(); }
      } else if (has('data-sth-add')) {
        body = filled(f);
        if (body) press(b, 'POST', on, body, function () { forget(f); });
      } else if (has('data-sth-save')) {
        body = filled(f);
        if (body) press(b, 'PUT', thread(b), body, function () { forget(f); });
      }
    }

    // field-sizing is not in every browser, so the height follows the words here.
    function fit(t) {
      if (window.CSS && CSS.supports && CSS.supports('field-sizing', 'content')) return;
      t.style.height = 'auto';
      if (t.scrollHeight) t.style.height = (t.scrollHeight + 1) + 'px';
    }
    function fitAll() { $$('textarea').forEach(fit); }

    function onInput(e) {
      var t = e.target;
      if (t.tagName === 'TEXTAREA') { fit(t); note(formOf(t)); }
      if (t.hasAttribute('data-sth-q')) { clearTimeout(timer); timer = setTimeout(function () { find(formOf(t)); }, 200); }
    }

    // A thread is one line, so Enter sends it.
    function onKey(e) {
      if (e.key !== 'Enter' || e.isComposing || !e.target.hasAttribute('data-sth-words')) return;
      e.preventDefault();
      $('[data-sth-add],[data-sth-save]', formOf(e.target)).click();
    }

    el.addEventListener('click', onClick);
    el.addEventListener('input', onInput);
    el.addEventListener('keydown', onKey);
    document.addEventListener(CHANGED, onChanged);
    Object.keys(st).forEach(function (name) {
      var f = form(name), was = st[name];
      if (!f) { delete st[name]; return; }
      toggle(name, true);
      if (was.words !== undefined) $('[data-sth-words]', f).value = was.words;
      if (was.page) pick(f, was.page.id, was.page.name);
    });
    // The screen opens its heroes again just after this.
    setTimeout(refocus, 0);
    var seen = hero && window.ResizeObserver ? new ResizeObserver(fitAll) : null;
    if (seen) seen.observe(el); else fitAll();

    el._sthOff = function () {
      clearTimeout(timer);
      if (seen) seen.disconnect();
      document.removeEventListener(CHANGED, onChanged);
    };
  }

  Chronicle.register('hero-threads', { init: init, destroy: function (el) { if (el._sthOff) el._sthOff(); } });
})();
