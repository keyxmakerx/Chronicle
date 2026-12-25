/**
 * mysteries.js -- the DM Screen's Mysteries card and the page block "What this
 * page gives away" (data-widget="mysteries"; the block also has data-page)
 *
 * The server draws both (screen.templ). This saves each field as it changes and
 * redraws both after anything that changes what they list. Every write goes
 * through one queue, so a field being saved lands before the press after it.
 */
(function () {
  'use strict';

  // What stays open across a redraw, per card: the open rows, the open forms
  // with the words typed and the way picked in them, and the form that should take the focus.
  var keep = {};
  var CHANGED = 'chronicle:mysteries';

  function init(el) {
    var cid = el.getAttribute('data-campaign'), pageId = el.getAttribute('data-page') || '';
    var base = '/campaigns/' + encodeURIComponent(cid) + '/mysteries';
    var st = keep[cid + pageId] = keep[cid + pageId] || { open: {}, forms: {}, words: {}, how: {}, focus: '' };
    var queue = Promise.resolve();
    var findTimer = 0, findSeq = 0;
    var typing = null; // the field with words not saved yet

    function $(sel, root) { return (root || el).querySelector(sel); }
    function $$(sel, root) { return Array.prototype.slice.call((root || el).querySelectorAll(sel)); }
    function by(attr, value) { return $$('[' + attr + ']').filter(function (x) { return x.getAttribute(attr) === value; })[0]; }

    function fail(msg) {
      var p = $('[data-my-err]');
      p.textContent = msg || 'That could not be saved. Check the connection and try again.';
      p.hidden = false;
      p.scrollIntoView({ block: 'nearest' });
    }

    function send(method, path, body) {
      var p = queue.then(function () {
        return Chronicle.apiFetch(base + path, { method: method, body: body }).then(function (r) {
          if (r.ok) { $('[data-my-err]').hidden = true; return r.status === 204 ? null : r.json(); }
          return r.json().catch(function () { return {}; }).then(function (j) { throw new Error(j.message || j.error || ''); });
        });
      });
      queue = p.catch(function () {});
      return p;
    }

    function redraw() { document.dispatchEvent(new CustomEvent(CHANGED, { detail: { campaign: cid } })); }

    // The card redraws with its screen; the page block fetches itself.
    function onChanged(e) {
      if (e.detail.campaign !== cid) return;
      if (!pageId) { if (window.htmx) window.htmx.trigger(document.body, 'dms-refresh'); return; }
      if (!el.isConnected) { el._myOff(); return; }
      // The block is swapped whole, which tells it nothing, so the words in
      // hand are kept first.
      hold();
      window.htmx.ajax('GET', base + '/on/' + encodeURIComponent(pageId), { target: el, swap: 'outerHTML' });
    }

    // press runs a command from a button that can't be pressed twice.
    function press(b, method, path, body, then) {
      b.disabled = true;
      return send(method, path, body).then(function (out) {
        if (then) then(out);
        redraw();
      }).catch(function (e) { b.disabled = false; fail(e.message); });
    }

    function idOf(node, kind) { var x = node.closest('[data-my-' + kind + ']'); return x && x.getAttribute('data-my-' + kind); }

    function reveal(b, body, on, animate) {
      b.setAttribute('aria-expanded', String(on));
      body.hidden = !on;
      body.classList.toggle('my-in', on && animate);
    }

    // One mystery at a time, and one answer in it.
    function open(key, on, animate) {
      $$('[data-my-open]').forEach(function (b) {
        var k = b.getAttribute('data-my-open');
        if (k.charAt(0) !== key.charAt(0)) return;
        reveal(b, document.getElementById(b.getAttribute('aria-controls')), on && k === key, animate);
      });
      st.open[key.charAt(0)] = on ? key : '';
    }

    function form(name, on, focus) {
      var f = by('data-my-form', name), b = by('data-my-toggle', name);
      if (!f) return;
      if (b) reveal(b, f, on, focus); else { f.hidden = !on; f.classList.toggle('my-in', on && focus); }
      st.forms[name] = on;
      if (on && focus && $('[data-my-text]', f)) $('[data-my-text]', f).focus({ preventScroll: true });
      if (on && focus) f.scrollIntoView({ block: 'nearest' });
    }

    // heading is the players' one from before, or null when nothing was shown.
    function undo(id, heading) {
      send('POST', '/answers/' + id + '/found/undo', { heading: heading }).then(redraw)
        .catch(function (e) { Chronicle.notify(e.message || 'That could not be undone.', 'error'); });
    }

    function tick(b) {
      var id = idOf(b, 'answer');
      if (b.getAttribute('aria-pressed') !== 'true') {
        if (st.open.a) open(st.open.a, false);
        form('mark' + id, !!by('data-my-form', 'mark' + id).hidden, true);
        return;
      }
      var back = function () { press(b, 'DELETE', '/answers/' + id + '/found'); };
      if (b.closest('[data-my-answer]').getAttribute('data-told') !== 'true') { back(); return; }
      Chronicle.askHere(b, { ask: 'Not found after all?', detail: 'Players will no longer see it.', yes: 'Take it back', onYes: back });
    }

    function told(root, on) {
      var how = $('[data-my-how][aria-pressed="true"]', root);
      return { page: how ? how.getAttribute('data-my-how') : '', show: on, line: $('[data-my-told]', root).value, heading: $('[data-my-heading]', root).value };
    }

    function pick(b) {
      $$('[data-my-how]', b.parentNode).forEach(function (x) { x.setAttribute('aria-pressed', String(x === b)); });
    }

    function mark(b) {
      var id = idOf(b, 'answer'), show = b.getAttribute('data-my-mark') === 'show';
      var f = b.closest('[data-my-form]');
      if (show && !$('[data-my-told]', f).value.trim()) { $('[data-my-told]', f).focus(); return; }
      var was = show ? $('[data-my-heading]', f).getAttribute('data-was') : null;
      press(b, 'POST', '/answers/' + id + '/found', told(f, show), function () {
        clear(f);
        Chronicle.notify(show ? 'Found, and players can read it.' : 'Found. Only you know.', 'success', { undo: function () { undo(id, was); } });
      });
    }

    // clear forgets a form that went through.
    function clear(f) {
      st.forms[f.getAttribute('data-my-form')] = false;
      delete st.how[f.getAttribute('data-my-form')];
      $$('textarea', f).forEach(function (t) { t.value = t.defaultValue; });
    }

    function remove(b) {
      var what = b.getAttribute('data-my-del'), path, ask;
      if (what === 'mystery') {
        path = '/' + idOf(b, 'mystery');
        ask = { ask: 'Remove this mystery?', detail: 'Its answers go with it.', yes: 'Remove the mystery' };
        if (b.getAttribute('data-told') === 'true') ask.detail = 'Its answers go with it, and players will no longer see the ones they found.';
      } else if (what === 'answer') {
        path = '/answers/' + idOf(b, 'answer');
        ask = { ask: 'Remove this answer?', yes: 'Remove the answer' };
        if (b.closest('[data-my-answer]').getAttribute('data-told') === 'true') ask.detail = 'Players will no longer see it.';
      } else {
        path = '/ways/' + idOf(b, 'way');
        ask = { ask: 'Remove this way in?', detail: 'The page itself stays.', yes: 'Remove it' };
      }
      ask.onYes = function () { press(b, 'DELETE', path); };
      Chronicle.askHere(b, ask);
    }

    function post(b) {
      var what = b.getAttribute('data-my-post'), f = b.closest('[data-my-form]'), text = $('[data-my-text]', f);
      if (what !== 'here' && !text.value.trim()) { text.focus(); return; }
      var path = '', body = { body: text.value };
      if (what === 'answer') path = '/' + idOf(b, 'mystery') + '/answers';
      if (what === 'here') { path = '/answers/' + $('[data-my-which]', f).value + '/ways'; body = { page: pageId, hint: text.value }; }
      press(b, 'POST', path, body, function (out) {
        clear(f);
        if (what === 'mystery') { st.open.m = 'm' + out.id; st.focus = 'answer' + out.id; }
        if (what === 'answer') st.open.a = 'a' + out.id;
      });
    }

    function find(box) {
      var seq = ++findSeq, list = $('[data-my-hits]', box), q = $('[data-my-q]', box).value.trim();
      var say = function (words) {
        var li = document.createElement('li');
        li.className = 'my-sub';
        li.textContent = words;
        list.appendChild(li);
      };
      Chronicle.apiFetch(base + '/answers/' + idOf(box, 'answer') + '/pages?q=' + encodeURIComponent(q)).then(function (r) {
        if (!r.ok) throw new Error('');
        return r.json();
      }).then(function (j) {
        if (seq !== findSeq) return;
        list.textContent = '';
        (j.data || []).forEach(function (p) {
          var li = document.createElement('li'), b = document.createElement('button');
          var n = document.createElement('span'), k = document.createElement('span');
          b.type = 'button';
          b.setAttribute('data-my-take', p.id);
          n.textContent = p.name; k.textContent = p.kind; k.className = 'my-sub';
          b.appendChild(n); b.appendChild(k); li.appendChild(b); list.appendChild(li);
        });
        if (!(j.data || []).length) say(q.length > 1 ? 'No page by that name.' : 'Type a page’s name to find it.');
      }).catch(function () { if (seq === findSeq) fail('Pages could not be read. Try again.'); });
    }

    function onClick(e) {
      var b = e.target.closest && e.target.closest('button');
      if (!b || !el.contains(b)) return;
      var has = function (a) { return b.hasAttribute(a); };
      if (has('data-my-open')) { open(b.getAttribute('data-my-open'), b.getAttribute('aria-expanded') !== 'true', true);
      } else if (has('data-my-toggle')) { form(b.getAttribute('data-my-toggle'), b.getAttribute('aria-expanded') !== 'true', true);
      } else if (has('data-my-tick')) { tick(b);
      } else if (has('data-my-how')) {
        pick(b);
        st.how[b.closest('[data-my-form]').getAttribute('data-my-form')] = b.getAttribute('data-my-how');
      } else if (has('data-my-mark')) { mark(b);
      } else if (has('data-my-show')) {
        press(b, 'PUT', '/answers/' + idOf(b, 'answer') + '/shown', told(b.parentNode, true), function () { clear(b.parentNode); Chronicle.notify('Players can read it.', 'success'); });
      } else if (has('data-my-hide')) { press(b, 'DELETE', '/answers/' + idOf(b, 'answer') + '/shown');
      } else if (has('data-my-post')) { post(b);
      } else if (has('data-my-del')) { remove(b);
      } else if (has('data-my-up')) {
        press(b, 'PUT', b.getAttribute('data-my-up') === 'mystery' ? '/' + idOf(b, 'mystery') : '/answers/' + idOf(b, 'answer'), { up: true });
      } else if (has('data-my-find')) {
        var box = document.getElementById(b.getAttribute('aria-controls'));
        reveal(b, box, box.hidden, true);
        if (!box.hidden) { find(box); $('[data-my-q]', box).focus({ preventScroll: true }); }
      } else if (has('data-my-take')) { press(b, 'POST', '/answers/' + idOf(b, 'answer') + '/ways', { page: b.getAttribute('data-my-take') });
      } else if (has('data-my-all')) {
        // A narrow screen's dock closes on a press outside it, which this is.
        e.stopPropagation();
        document.dispatchEvent(new CustomEvent('chronicle:dms-show', { detail: { section: 'mysteries' } }));
      }
    }

    function onChange(e) {
      var t = e.target, key = t.getAttribute('data-my-save'), body = {}, path;
      if (t === typing) typing = null;
      if (!key) return;
      body[key] = t.value;
      if (key === 'title' || key === 'heading') path = '/' + idOf(t, 'mystery');
      else if (key === 'hint' || key === 'rumour') path = '/ways/' + idOf(t, 'way');
      else path = '/answers/' + idOf(t, 'answer');
      send('PUT', path, body).then(function () {
        t.defaultValue = t.value;
        if (key !== 'hint' && key !== 'told') redraw();
      }).catch(function (err) { fail(err.message); });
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
      if (t.tagName === 'TEXTAREA') { fit(t); if (t.hasAttribute('data-my-save')) typing = t; }
      if (t.hasAttribute('data-my-q')) { clearTimeout(findTimer); findTimer = setTimeout(function () { find(t.closest('[data-my-finder]')); }, 200); }
    }

    // A line has no breaks: Enter saves it, or adds it in a form.
    function onKey(e) {
      if (e.key !== 'Enter' || e.isComposing || e.target.tagName !== 'TEXTAREA') return;
      e.preventDefault();
      var f = e.target.closest('[data-my-form]'), go = f && $('[data-my-post]', f);
      if (go && !e.target.hasAttribute('data-my-save')) go.click(); else e.target.blur();
    }

    // Every field in a form, named so its words find it again after a redraw.
    function each(fn) {
      $$('[data-my-form]').forEach(function (f) {
        $$('textarea:not([data-my-save])', f).forEach(function (t, i) { fn(f.getAttribute('data-my-form') + '/' + i, t); });
      });
    }

    function hold() { each(function (key, t) { if (t.value !== t.defaultValue) st.words[key] = t.value; }); }

    el.addEventListener('click', onClick);
    el.addEventListener('change', onChange);
    el.addEventListener('input', onInput);
    el.addEventListener('keydown', onKey);
    document.addEventListener(CHANGED, onChanged);
    if (st.open.m) open(st.open.m, true);
    if (st.open.a) open(st.open.a, true);
    Object.keys(st.forms).forEach(function (n) { if (st.forms[n]) form(n, true); });
    each(function (key, t) { if (st.words[key] !== undefined) t.value = st.words[key]; });
    st.words = {};
    Object.keys(st.how).forEach(function (n) {
      var b = by('data-my-form', n) && $$('[data-my-how]', by('data-my-form', n)).filter(function (x) { return x.getAttribute('data-my-how') === st.how[n]; })[0];
      if (b) pick(b); else delete st.how[n];
    });
    if (st.focus) form(st.focus, true, true);
    st.focus = '';
    var seen = window.ResizeObserver ? new ResizeObserver(fitAll) : null;
    if (seen) seen.observe(el); else fitAll();
    // The screen redraws itself for other reasons too, and that must not cost
    // the Director the words in hand.
    el._myOff = function () {
      clearTimeout(findTimer);
      if (seen) seen.disconnect();
      document.removeEventListener(CHANGED, onChanged);
      hold();
      if (typing && typing.value !== typing.defaultValue) { onChange({ target: typing }); queue.then(redraw); }
    };
  }

  Chronicle.register('mysteries', { init: init, destroy: function (el) { if (el._myOff) el._myOff(); } });
})();
