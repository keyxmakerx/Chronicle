/**
 * world_turn.js -- the DM Screen's World turn card (data-widget="world-turn")
 *
 * The server draws the card (screen.templ). This saves each field as it
 * changes, settles the waiting turn and asks the screen to redraw itself after
 * anything that changes the lists. Every write goes through one queue, so a
 * field being saved always lands before the press that settles the turn.
 */
(function () {
  'use strict';

  // What stays open across a redraw, per campaign: the plan, the form with the
  // words typed in it so far, and whether the form should take the focus back.
  var keep = {};

  function init(el) {
    var cid = el.getAttribute('data-campaign');
    var base = '/campaigns/' + encodeURIComponent(cid) + '/world-turn';
    var st = keep[cid] = keep[cid] || { plan: '', form: '', draft: null, focus: false };
    var queue = Promise.resolve();
    var findTimer = 0, findSeq = 0;
    var typing = null; // the field with words not saved yet
    var known = {};    // each step as this card last knew it to be saved

    function $(sel, root) { return (root || el).querySelector(sel); }
    function $$(sel, root) { return Array.prototype.slice.call((root || el).querySelectorAll(sel)); }

    function fail(msg) {
      var p = $('[data-wt-err]');
      p.textContent = msg || 'That could not be saved. Check the connection and try again.';
      p.hidden = false;
      p.scrollIntoView({ block: 'nearest' });
    }

    function send(method, path, body) {
      var run = function () {
        return Chronicle.apiFetch(base + path, { method: method, body: body }).then(function (r) {
          if (r.ok) { $('[data-wt-err]').hidden = true; return r.status === 204 ? null : r.json(); }
          return r.json().catch(function () { return {}; }).then(function (j) {
            var e = new Error(j.message || j.error || '');
            e.status = r.status;
            throw e;
          });
        });
      };
      var p = queue.then(run);
      queue = p.catch(function () {});
      return p;
    }

    function redraw() { if (window.htmx) window.htmx.trigger(document.body, 'dms-refresh'); }

    // press runs a command from a button that can't be pressed twice.
    function press(b, method, path, body, then) {
      b.disabled = true;
      return send(method, path, body).then(function (out) {
        if (then) then(out);
        redraw();
      }).catch(function (e) {
        b.disabled = false;
        // Changed or settled on another screen: this card is out of date.
        if (e.status === 409) { Chronicle.notify(e.message, 'error'); redraw(); return; }
        fail(e.message);
      });
    }

    function stepOf(li) {
      var body = $('[data-wt-body]', li), tell = $('[data-wt-tell]', li), k = $('[data-wt-pick="keep"]', li);
      var out = { id: Number(li.getAttribute('data-wt-step')) };
      if (body) { out.body = body.value; out.news = tell.value; out.keep = k.getAttribute('aria-pressed') === 'true'; }
      return out;
    }

    function saveStep(body) {
      return send('PUT', '/steps', body).then(function () {
        ['keep', 'body', 'news'].forEach(function (k) { if (k in body && known[body.id]) known[body.id][k] = body[k]; });
      });
    }

    function choose(li, on) {
      $$('[data-wt-pick]', li).forEach(function (x) { x.setAttribute('aria-pressed', String((x.getAttribute('data-wt-pick') === 'keep') === on)); });
      li.classList.toggle('wt-skipped', !on);
      keepLabel();
    }

    // Worded as keepLabel in view.go; change both together.
    function keepLabel() {
      var b = $('[data-wt-keep]');
      if (!b) return;
      var kept = 0, told = 0;
      $$('[data-wt-step][data-moves="true"]').forEach(function (li) {
        var s = stepOf(li);
        if (!s.keep) return;
        kept++;
        if (s.news.trim()) told++;
      });
      b.textContent = !kept ? 'Done, nothing kept' : !told ? 'Keep ' + kept
        : 'Keep ' + kept + ', tell players ' + told + (told === 1 ? ' thing' : ' things');
    }

    function missedNote(out, what) {
      if (out && out.missed && out.missed.length) {
        Chronicle.notify(what + ' for ' + out.missed.join(', ') + '. Change it on the page itself.', 'error');
      }
    }

    function undo(id) {
      send('POST', '/turns/' + id + '/undo', {}).then(function (out) {
        missedNote(out, 'The clock could not be put back');
        redraw();
      }).catch(function (e) { Chronicle.notify(e.message || 'That turn could not be undone.', 'error'); });
    }

    function settle(b) {
      var id = $('[data-wt-turn]').getAttribute('data-wt-turn');
      press(b, 'POST', '/turns/' + id + '/keep', { steps: $$('[data-wt-step]').map(function (li) { var s = stepOf(li); s.was = known[s.id]; return s; }) }, function (out) {
        Chronicle.notify('The world has moved.', 'success', { undo: function () { undo(id); } });
        missedNote(out, 'The clock could not be ticked');
      });
    }

    function plan(id, on, animate) {
      $$('[data-wt-plan]').forEach(function (b) {
        var open = on && b.getAttribute('data-wt-plan') === id;
        var body = document.getElementById(b.getAttribute('aria-controls'));
        b.setAttribute('aria-expanded', String(open));
        body.hidden = !open;
        body.classList.toggle('wt-in', open && animate);
      });
      st.plan = on ? id : '';
    }

    function form(name, on, quiet) {
      var f = $$('[data-wt-form]').filter(function (x) { return x.getAttribute('data-wt-form') === name; })[0];
      var b = $$('[data-wt-open]').filter(function (x) { return x.getAttribute('data-wt-open') === name; })[0];
      if (!f) return;
      // One form at a time, so its words are the only ones to carry over.
      if (on && st.form && st.form !== name) form(st.form, false);
      f.hidden = !on;
      b.setAttribute('aria-expanded', String(on));
      st.form = on ? name : '';
      if (on && !quiet) $('[data-wt-body]', f).focus({ preventScroll: true });
    }

    function find() {
      var seq = ++findSeq, list = $('[data-wt-found]');
      Chronicle.apiFetch(base + '/pages?q=' + encodeURIComponent($('[data-wt-q]').value.trim())).then(function (r) {
        if (!r.ok) throw new Error('');
        return r.json();
      }).then(function (j) {
        if (seq !== findSeq) return;
        list.textContent = '';
        (j.data || []).forEach(function (p) {
          var li = document.createElement('li'), b = document.createElement('button');
          b.type = 'button';
          b.setAttribute('data-wt-take', p.id);
          var n = document.createElement('span'), k = document.createElement('span');
          n.textContent = p.name; k.textContent = p.kind; k.className = 'wt-sub';
          b.appendChild(n); b.appendChild(k); li.appendChild(b); list.appendChild(li);
        });
        if (!(j.data || []).length) {
          var none = document.createElement('li');
          none.className = 'wt-sub';
          none.textContent = $('[data-wt-q]').value.trim() ? 'No page by that name.' : 'Type a page’s name to find it.';
          list.appendChild(none);
        }
      }).catch(function () { if (seq === findSeq) fail('Pages could not be read. Try again.'); });
    }

    function remove(b) {
      var what = b.getAttribute('data-wt-del'), path, ask;
      if (what === 'faction') {
        var f = b.closest('[data-wt-faction]');
        path = '/factions/' + encodeURIComponent(f.getAttribute('data-wt-faction'));
        ask = { ask: 'Take ' + f.getAttribute('data-name') + ' out?', detail: 'Their goal and planned moves go. Their page and its clock stay.', yes: 'Take them out' };
      } else if (what === 'move') {
        path = '/moves/' + b.closest('[data-wt-move]').getAttribute('data-wt-move');
        ask = { ask: 'Remove this move?', yes: 'Remove the move' };
      } else {
        path = '/news/' + b.closest('[data-wt-news]').getAttribute('data-wt-news');
        ask = { ask: 'Remove this news?', detail: 'Players will no longer see it.', yes: 'Remove the news' };
      }
      ask.onYes = function () { press(b, 'DELETE', path); };
      Chronicle.askHere(b, ask);
    }

    function onClick(e) {
      var b = e.target.closest && e.target.closest('button');
      if (!b || !el.contains(b)) return;
      var has = function (a) { return b.hasAttribute(a); };
      if (has('data-wt-pick')) {
        var li = b.closest('[data-wt-step]');
        choose(li, b.getAttribute('data-wt-pick') === 'keep');
        li.setAttribute('data-chosen', '');
        saveStep({ id: stepOf(li).id, keep: stepOf(li).keep }).catch(function (err) { fail(err.message); });
      } else if (has('data-wt-anyway')) {
        press(b, 'PUT', '/steps', { id: Number(b.closest('[data-wt-step]').getAttribute('data-wt-step')), move: true });
      } else if (has('data-wt-keep')) { settle(b);
      } else if (has('data-wt-drop')) { press(b, 'POST', '/turns/' + $('[data-wt-turn]').getAttribute('data-wt-turn') + '/drop', {});
      } else if (has('data-wt-undo')) { b.disabled = true; undo(b.getAttribute('data-wt-undo'));
      } else if (has('data-wt-plan')) { plan(b.getAttribute('data-wt-plan'), b.getAttribute('aria-expanded') !== 'true', true);
      } else if (has('data-wt-open')) { form(b.getAttribute('data-wt-open'), b.getAttribute('aria-expanded') !== 'true');
      } else if (has('data-wt-add')) {
        var box = $('[data-wt-find]'), on = box.hidden;
        box.hidden = !on;
        b.setAttribute('aria-expanded', String(on));
        if (on) { find(); $('[data-wt-q]').focus(); }
      } else if (has('data-wt-take')) {
        st.plan = b.getAttribute('data-wt-take');
        press(b, 'POST', '/factions', { page: st.plan });
      } else if (has('data-wt-up')) { press(b, 'PUT', '/moves/' + b.closest('[data-wt-move]').getAttribute('data-wt-move'), { up: true });
      } else if (has('data-wt-del')) { remove(b);
      } else if (has('data-wt-post')) {
        var f = b.closest('[data-wt-form]'), text = $('[data-wt-body]', f), tell = $('[data-wt-tell]', f);
        if (!text.value.trim()) { text.focus(); return; }
        var isNews = b.getAttribute('data-wt-post') === 'news';
        press(b, 'POST', isNews ? '/news' : '/factions/' + encodeURIComponent(b.closest('[data-wt-faction]').getAttribute('data-wt-faction')) + '/moves',
          { body: text.value, news: tell ? tell.value : undefined }, function () {
            text.value = '';
            if (tell) tell.value = '';
            if (isNews) st.form = ''; else st.focus = true;
          });
      } else if (has('data-wt-allnews')) {
        $$('[data-wt-news][hidden]').forEach(function (x) { x.hidden = false; });
        b.remove();
      }
    }

    function onChange(e) {
      var t = e.target, li = t.closest('[data-wt-step]');
      var path, body = {};
      if (t === typing) typing = null;
      if (li) {
        // Only what changed here: another open card may have changed the rest.
        var s = stepOf(li);
        path = '/steps';
        body = t.hasAttribute('data-wt-tell') ? { id: s.id, news: s.news } : { id: s.id, body: s.body };
        if (li.hasAttribute('data-woken')) body.keep = s.keep;
      }
      else if (t.hasAttribute('data-wt-save')) {
        var key = t.getAttribute('data-wt-save'), mv = t.closest('[data-wt-move]'), nw = t.closest('[data-wt-news]');
        body[nw ? 'body' : key] = t.value;
        path = mv ? '/moves/' + mv.getAttribute('data-wt-move') : nw ? '/news/' + nw.getAttribute('data-wt-news')
          : '/factions/' + encodeURIComponent(t.closest('[data-wt-faction]').getAttribute('data-wt-faction'));
      } else return;
      (li ? saveStep(body) : send('PUT', path, body)).then(function () {
        if (t.tagName === 'SELECT') redraw();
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
      if (t.tagName === 'TEXTAREA') { fit(t); if (!t.closest('[data-wt-form]')) typing = t; }
      var li = t.closest('[data-wt-step]');
      if (li) {
        // A faction with nothing planned starts skipped; writing its move or
        // its news is the Director choosing it.
        if (t.value.trim() && !li.hasAttribute('data-chosen') && !stepOf(li).keep && !$('[data-wt-body]', li).defaultValue) {
          li.setAttribute('data-woken', '');
          choose(li, true);
        } else keepLabel();
      }
      if (t.hasAttribute('data-wt-q')) { clearTimeout(findTimer); findTimer = setTimeout(find, 200); }
    }

    // A line has no breaks: Enter saves it, or adds it in a form.
    function onKey(e) {
      if (e.key !== 'Enter' || e.isComposing || e.target.tagName !== 'TEXTAREA') return;
      e.preventDefault();
      var f = e.target.closest('[data-wt-form]');
      if (f) $('[data-wt-post]', f).click(); else e.target.blur();
    }

    el.addEventListener('click', onClick);
    el.addEventListener('change', onChange);
    el.addEventListener('input', onInput);
    el.addEventListener('keydown', onKey);
    $$('[data-wt-step]').forEach(function (li) {
      var s = stepOf(li);
      if ('body' in s) known[s.id] = { keep: s.keep, body: s.body, news: s.news };
    });
    if (st.plan) plan(st.plan, true, false);
    if (st.form) {
      form(st.form, true, !st.focus);
      var open = $('[data-wt-form]:not([hidden])');
      if (open && st.draft) {
        $('[data-wt-body]', open).value = st.draft.body;
        if ($('[data-wt-tell]', open)) $('[data-wt-tell]', open).value = st.draft.tell;
      }
    }
    st.draft = null; st.focus = false;
    var seen = window.ResizeObserver ? new ResizeObserver(fitAll) : null;
    if (seen) seen.observe(el); else fitAll();
    // The screen redraws itself for other reasons too (a request answered, the
    // date moved), and that must not cost the Director the words in hand.
    el._wtOff = function () {
      clearTimeout(findTimer);
      if (seen) seen.disconnect();
      var f = $('[data-wt-form]:not([hidden])');
      if (f) st.draft = { body: $('[data-wt-body]', f).value, tell: ($('[data-wt-tell]', f) || {}).value || '' };
      if (typing && typing.value !== typing.defaultValue && !typing.hasAttribute('data-wt-q')) { onChange({ target: typing }); queue.then(redraw); }
    };
  }

  Chronicle.register('world-turn', { init: init, destroy: function (el) { if (el._wtOff) el._wtOff(); } });
})();
