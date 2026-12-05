/**
 * dm_levelup.js - the party card's level-up fold on the DM Screen: opening it
 * (for the whole party or for one hero), tonight's extras, and the start post.
 *
 * The panel is swapped by HTMX on every refresh, so the fold's controls call
 * in through inline handlers built Go-side (dmscreen/levelup_onclick.go), and
 * what the Director has typed lives here as a draft that dm_screen.js hands
 * back to restore() after each redraw. A refresh while the fold is open must
 * not cost anyone their extras.
 *
 * Each extra's "Offer it to" is a listbox picker: Everyone, the players by
 * hero name, then the campaign's player groups. A choice is kept as a value
 * string on the trigger ("everyone", "u:<user id>" or "g:<group id>"), and the
 * fold's data-lu-model attribute holds the players and groups the list is
 * built from. The group editor under the extras creates, edits and deletes
 * groups through the campaigns plugin's player-groups routes.
 */
(function () {
  'use strict';

  window.Chronicle = window.Chronicle || {};
  var C = window.Chronicle;

  var MAX_EXTRAS = 12;
  var draft = null; // { url, open, ticks, targets, setup, extras, check, self, selfDefault }
  var MAX_LEVEL = 99;

  function foldOf(el) {
    var sec = el.closest ? el.closest('[data-dms-sec]') : null;
    return sec ? sec.querySelector('[data-dms-lu]') : null;
  }

  function heroBoxes(fold) {
    return Array.prototype.slice.call(fold.querySelectorAll('[data-lu-hero]'));
  }

  function heroRow(box) {
    return box.closest ? box.closest('[data-lu-row]') : null;
  }

  function targetField(row) {
    return row ? row.querySelector('[data-lu-target]') : null;
  }

  function rows(fold) {
    return Array.prototype.slice.call(fold.querySelectorAll('[data-lu-extra]'));
  }

  var DELETED_GROUP = 'a group that was deleted';
  var seq = 0;

  // The model is the players an extra can name and the campaign's groups; it
  // is read from the fold each time so a redraw's fresh copy always wins.
  function model(fold) {
    var m = {};
    try { m = JSON.parse(fold.getAttribute('data-lu-model') || '{}') || {}; } catch (e) { m = {}; }
    return { players: m.players || [], groups: m.groups || [] };
  }

  function setModel(fold, m) {
    fold.setAttribute('data-lu-model', JSON.stringify(m));
  }

  function find(list, id) {
    for (var i = 0; i < list.length; i++) if (list[i].id === id) return list[i];
    return null;
  }

  // What a stored value reads as. A player no longer in the party falls back
  // to Everyone; a group that is gone is kept as it is and says so, so the
  // Director sees it before starting.
  function resolve(fold, value) {
    var m = model(fold);
    if (value && value.indexOf('u:') === 0) {
      var p = find(m.players, value.slice(2));
      return p ? { value: value, text: p.name, gone: false } : { value: 'everyone', text: 'Everyone', gone: false };
    }
    if (value && value.indexOf('g:') === 0) {
      var g = find(m.groups, value.slice(2));
      return g ? { value: value, text: g.name, gone: false } : { value: value, text: DELETED_GROUP, gone: true };
    }
    return { value: 'everyone', text: 'Everyone', gone: false };
  }

  function setPick(fold, trigger, value) {
    var r = resolve(fold, value);
    var out = trigger.querySelector('[data-lu-pickval]');
    trigger.setAttribute('data-value', r.value);
    out.textContent = r.text;
    out.classList.toggle('dms-lu-gone', r.gone);
    return r;
  }

  function relabelAll(fold) {
    rows(fold).forEach(function (r) {
      var t = r.querySelector('[data-lu-aud]');
      setPick(fold, t, t.getAttribute('data-value'));
    });
  }

  function entryBtn(fold) {
    var sec = fold.closest('[data-dms-sec]');
    return sec ? sec.querySelector('[data-dms-lu-open]') : null;
  }

  function showErr(fold, msg) {
    var e = fold.querySelector('[data-lu-err]');
    if (!e) return;
    e.textContent = msg || '';
    e.hidden = !msg;
  }

  // The draft is read from the fold itself, so it is never out of step with
  // what is on screen. It is keyed by the fold's url so one campaign's draft
  // is never painted into another's.
  function snapshot(fold) {
    var ticks = {};
    var targets = {};
    var setup = {};
    heroBoxes(fold).forEach(function (b) {
      var id = b.getAttribute('data-lu-hero');
      var row = heroRow(b);
      var f = targetField(row);
      ticks[id] = b.checked;
      if (f) targets[id] = f.value;
      setup[id] = !!row && !row.querySelector('[data-lu-to]').hidden;
    });
    var self = fold.querySelector('[data-lu-self]');
    draft = {
      url: fold.getAttribute('data-url'),
      open: !fold.hidden,
      ticks: ticks,
      targets: targets,
      setup: setup,
      extras: rows(fold).map(function (r) {
        return {
          name: r.querySelector('[data-lu-name]').value,
          desc: r.querySelector('[data-lu-desc]').value,
          aud: r.querySelector('[data-lu-aud]').getAttribute('data-value')
        };
      }),
      gm: gmSnapshot(fold),
      check: fold.querySelector('[data-lu-check]').checked,
      // Kept only when it differs from what the server drew, so an untouched
      // switch can never carry an old value over the campaign's setting.
      self: self && !self.disabled && self.checked !== self.defaultChecked ? self.checked : null,
      selfDefault: self ? self.defaultChecked : null
    };
  }

  function addRow(fold, vals) {
    var tpl = fold.querySelector('[data-lu-tpl]');
    var holder = fold.querySelector('[data-lu-extras]');
    if (!tpl || !holder || rows(fold).length >= MAX_EXTRAS) return null;
    var node = tpl.content.firstElementChild.cloneNode(true);
    if (vals) {
      node.querySelector('[data-lu-name]').value = vals.name || '';
      node.querySelector('[data-lu-desc]').value = vals.desc || '';
      holder.appendChild(node);
      setPick(fold, node.querySelector('[data-lu-aud]'), vals.aud || 'everyone');
    } else {
      holder.appendChild(node);
      setPick(fold, node.querySelector('[data-lu-aud]'), 'everyone');
    }
    var add = fold.querySelector('[data-lu-add]');
    if (add) add.hidden = rows(fold).length >= MAX_EXTRAS;
    return node;
  }

  function setOpen(fold, on) {
    fold.hidden = !on;
    var b = entryBtn(fold);
    if (b) b.setAttribute('aria-expanded', on ? 'true' : 'false');
  }

  function showTarget(row, on) {
    var wrap = row && row.querySelector('[data-lu-to]');
    var btn = row && row.querySelector('[data-lu-setup]');
    if (wrap) wrap.hidden = !on;
    if (btn) btn.setAttribute('aria-expanded', on ? 'true' : 'false');
  }

  function paint(fold, d) {
    heroBoxes(fold).forEach(function (b) {
      var id = b.getAttribute('data-lu-hero');
      var row = heroRow(b);
      var has = Object.prototype.hasOwnProperty;
      if (has.call(d.ticks, id)) b.checked = d.ticks[id];
      if (d.targets && has.call(d.targets, id) && targetField(row)) targetField(row).value = d.targets[id];
      if (d.setup && has.call(d.setup, id)) showTarget(row, d.setup[id]);
    });
    rows(fold).forEach(function (r) { r.remove(); });
    (d.extras || []).forEach(function (x) { addRow(fold, x); });
    gmRestore(fold, d.gm);
    fold.querySelector('[data-lu-check]').checked = !!d.check;
    var self = fold.querySelector('[data-lu-self]');
    // Restored only if the campaign's setting is still what it was when the
    // draft was taken; otherwise the server's value stands.
    if (self && !self.disabled && d.self !== null && self.defaultChecked === d.selfDefault) self.checked = !!d.self;
  }

  // Back to what the server drew: ticks and targets as defaulted, no extras.
  function reset(fold) {
    heroBoxes(fold).forEach(function (b) {
      var row = heroRow(b);
      var f = targetField(row);
      b.checked = b.defaultChecked;
      if (f) f.value = f.defaultValue;
      showTarget(row, false);
    });
    rows(fold).forEach(function (r) { r.remove(); });
    gmRestore(fold, null);
    var add = fold.querySelector('[data-lu-add]');
    if (add) add.hidden = false;
    fold.querySelector('[data-lu-check]').checked = fold.querySelector('[data-lu-check]').defaultChecked;
    var self = fold.querySelector('[data-lu-self]');
    if (self) self.checked = self.defaultChecked;
    showErr(fold, '');
  }

  function reveal(fold) {
    setOpen(fold, true);
    fold.classList.remove('dms-lu-enter');
    // Reflow so the entrance plays again on a second opening.
    void fold.offsetWidth;
    fold.classList.add('dms-lu-enter');
    if (fold.scrollIntoView) fold.scrollIntoView({ block: 'nearest' });
  }

  // heroId ticks that hero alone (a hero's own "Level up"); with none the
  // button is the party's, and it opens the fold or folds it shut again.
  function open(btn, heroId) {
    var fold = foldOf(btn);
    if (!fold) return;
    if (heroId) {
      reset(fold);
      heroBoxes(fold).forEach(function (b) { b.checked = b.getAttribute('data-lu-hero') === heroId; });
      reveal(fold);
      snapshot(fold);
      return;
    }
    if (!fold.hidden) { close(btn); return; }
    reset(fold);
    reveal(fold);
    snapshot(fold);
  }

  function close(btn) {
    var fold = btn.closest('[data-dms-lu]') || foldOf(btn);
    if (!fold) return;
    setOpen(fold, false);
    draft = null;
    var b = entryBtn(fold);
    if (b) b.focus({ preventScroll: true });
  }

  function add(btn) {
    var fold = btn.closest('[data-dms-lu]');
    if (!fold) return;
    var node = addRow(fold);
    if (node) node.querySelector('[data-lu-name]').focus({ preventScroll: true });
    snapshot(fold);
  }

  function remove(btn) {
    var fold = btn.closest('[data-dms-lu]');
    var row = btn.closest('[data-lu-extra]');
    if (!fold || !row) return;
    row.remove();
    var addBtn = fold.querySelector('[data-lu-add]');
    if (addBtn) addBtn.hidden = false;
    snapshot(fold);
  }

  // A row's quiet "Set up" word reveals that hero's "To level" field in the row.
  function setup(btn) {
    var row = btn.closest('[data-lu-row]');
    var fold = btn.closest('[data-dms-lu]');
    if (!row || !fold) return;
    var wrap = row.querySelector('[data-lu-to]');
    showTarget(row, wrap.hidden);
    if (!wrap.hidden) targetField(row).focus({ preventScroll: true });
    snapshot(fold);
  }

  function touch(el) {
    var fold = el.closest ? el.closest('[data-dms-lu]') : null;
    if (fold) snapshot(fold);
  }

  function body(fold) {
    var heroes = [];
    var badLevel = null;
    heroBoxes(fold).filter(function (b) { return b.checked; }).forEach(function (b) {
      var row = heroRow(b);
      var f = targetField(row);
      var min = f ? parseInt(f.min, 10) || 2 : 2;
      var n = f ? parseInt(f.value, 10) : NaN;
      if (!f || isNaN(n) || n < min || n > MAX_LEVEL) {
        if (!badLevel) badLevel = { row: row, min: min, name: b.parentNode.textContent.trim() };
        return;
      }
      heroes.push({ id: b.getAttribute('data-lu-hero'), target: n });
    });
    var extras = [];
    var bad = null;
    var gone = null;
    rows(fold).forEach(function (r) {
      var name = r.querySelector('[data-lu-name]').value.trim();
      var desc = r.querySelector('[data-lu-desc]').value.trim();
      var who = resolve(fold, r.querySelector('[data-lu-aud]').getAttribute('data-value'));
      if (!name && !desc) return; // a row left blank is not an extra
      if (!name) { bad = bad || r; return; }
      if (who.gone) { gone = gone || r; return; }
      var aud = { kind: 'everyone' };
      if (who.value.indexOf('u:') === 0) aud = { kind: 'players', userIds: [who.value.slice(2)] };
      else if (who.value.indexOf('g:') === 0) aud = { kind: 'group', groupId: who.value.slice(2) };
      extras.push({ name: name, description: desc, audience: aud });
    });
    var self = fold.querySelector('[data-lu-self]');
    var out = {
      heroes: heroes,
      extras: extras,
      checkPicks: fold.querySelector('[data-lu-check]').checked
    };
    // Sent only when changed, so an untouched switch leaves the campaign
    // setting alone.
    if (self && !self.disabled && self.checked !== self.defaultChecked) out.selfServe = self.checked;
    return { payload: out, bad: bad, gone: gone, badLevel: badLevel };
  }

  function start(btn) {
    var fold = btn.closest('[data-dms-lu]');
    if (!fold) return;
    var b = body(fold);
    var ticked = heroBoxes(fold).some(function (x) { return x.checked; });
    if (!ticked) { showErr(fold, 'Tick at least one hero.'); return; }
    if (b.badLevel) {
      showErr(fold, 'Pick a level from ' + b.badLevel.min + ' to ' + MAX_LEVEL + ' for ' + b.badLevel.name + '.');
      showTarget(b.badLevel.row, true);
      targetField(b.badLevel.row).focus({ preventScroll: true });
      return;
    }
    if (b.bad) {
      showErr(fold, 'Give each extra a name.');
      b.bad.querySelector('[data-lu-name]').focus({ preventScroll: true });
      return;
    }
    if (b.gone) {
      showErr(fold, 'A group you chose was deleted. Choose who that extra is offered to.');
      b.gone.querySelector('[data-lu-aud]').focus({ preventScroll: true });
      return;
    }
    showErr(fold, '');
    btn.disabled = true;
    C.apiFetch(fold.getAttribute('data-url'), { method: 'POST', body: b.payload }).then(function (r) {
      if (r.ok) {
        draft = null;
        if (C.notify) C.notify('Level-up night started.', 'success');
        if (window.htmx) window.htmx.trigger(document.body, 'dms-refresh');
        return null;
      }
      return r.json().catch(function () { return {}; }).then(function (j) {
        showErr(fold, (j && j.message) || 'That could not be started. Try again.');
      });
    }).catch(function () {
      showErr(fold, 'That could not be started. Try again.');
    }).then(function () { btn.disabled = false; });
  }

  // A hero's quiet "Take it back" withdraws just that hero's open level-up.
  // The url is the button's own attribute, so no id is ever built here.
  function takeBack(btn) {
    var url = btn.getAttribute('data-lu-withdraw-url');
    if (!url || btn.disabled) return;
    btn.disabled = true;
    C.apiFetch(url, { method: 'POST' }).then(function (r) {
      if (r.ok) {
        if (C.notify) C.notify('Level-up taken back.', 'success');
        if (window.htmx) window.htmx.trigger(document.body, 'dms-refresh');
        return null;
      }
      return r.json().catch(function () { return {}; }).then(function (j) {
        if (C.notify) C.notify((j && j.message) || 'That could not be taken back. Try again.', 'error');
        // A 404 means it is already gone; the redraw shows the true state.
        if (r.status === 404 && window.htmx) window.htmx.trigger(document.body, 'dms-refresh');
      });
    }).catch(function () {
      if (C.notify) C.notify('That could not be taken back. Try again.', 'error');
    }).then(function () { btn.disabled = false; });
  }

  // Called by dm_screen.js after the panel is redrawn: an open fold comes back
  // as it was left.
  function restore(rootEl) {
    if (!draft || !draft.open || !rootEl) return;
    var fold = rootEl.querySelector('[data-dms-lu]');
    if (!fold || fold.getAttribute('data-url') !== draft.url) return;
    paint(fold, draft);
    setOpen(fold, true);
  }

  // The game-night page's "Level up the party": opens the screen and its party
  // card, then the fold, from outside the screen.
  function fromNight() {
    var host = document.querySelector('[data-widget="dm-screen"][data-tb-tool="dms"]');
    var api = host && host._dmsApi;
    if (!api || !api.open) return false;
    api.open('party').then(function (card) {
      var fold = card && card.querySelector('[data-dms-lu]');
      if (!fold) {
        // No fold means no heroes (or level-ups not wired): say so rather
        // than leave the button looking dead.
        if (C.notify) C.notify(card ? 'No heroes in the party yet.' : 'The screen could not load. Try again.', card ? 'info' : 'error');
        return;
      }
      reset(fold);
      reveal(fold);
      snapshot(fold);
    });
    return true;
  }

  // ---- The audience picker -------------------------------------------------

  function pickParts(el) {
    var wrap = el.closest('[data-lu-pick]');
    return {
      wrap: wrap,
      btn: wrap.querySelector('[data-lu-aud]'),
      pop: wrap.querySelector('[data-lu-pop]'),
      list: wrap.querySelector('[data-lu-list]')
    };
  }

  function optionEls(list) {
    return Array.prototype.slice.call(list.querySelectorAll('[role="option"]'));
  }

  function activeIndex(list) {
    var opts = optionEls(list);
    for (var i = 0; i < opts.length; i++) if (opts[i].classList.contains('dms-lu-active')) return i;
    return 0;
  }

  function setActive(list, i) {
    var opts = optionEls(list);
    if (!opts.length) return;
    i = Math.max(0, Math.min(opts.length - 1, i));
    opts.forEach(function (o, k) { o.classList.toggle('dms-lu-active', k === i); });
    list.setAttribute('aria-activedescendant', opts[i].id);
    if (opts[i].scrollIntoView) opts[i].scrollIntoView({ block: 'nearest' });
  }

  function buildList(fold, p) {
    var m = model(fold);
    var cur = p.btn.getAttribute('data-value');
    var items = [{ value: 'everyone', text: 'Everyone', sep: false }];
    m.players.forEach(function (pl, i) { items.push({ value: 'u:' + pl.id, text: pl.name, sep: i === 0 }); });
    m.groups.forEach(function (g, i) { items.push({ value: 'g:' + g.id, text: g.name, sep: i === 0 }); });
    p.list.textContent = '';
    var selected = 0;
    items.forEach(function (it, i) {
      var li = document.createElement('li');
      li.id = 'lu-opt-' + (++seq);
      li.setAttribute('role', 'option');
      li.setAttribute('aria-selected', it.value === cur ? 'true' : 'false');
      li.className = 'dms-lu-opt' + (it.sep ? ' dms-lu-sep' : '');
      li.setAttribute('data-value', it.value);
      li.textContent = it.text;
      if (it.value === cur) selected = i;
      // The list keeps focus while the pointer works it.
      li.addEventListener('mousedown', function (e) { e.preventDefault(); });
      li.addEventListener('mousemove', function () { setActive(p.list, i); });
      li.addEventListener('click', function () { choose(fold, p, it.value); });
      p.list.appendChild(li);
    });
    setActive(p.list, selected);
  }

  function closePick(p, refocus) {
    if (p.pop.hidden) return;
    p.pop.hidden = true;
    p.btn.setAttribute('aria-expanded', 'false');
    if (p.wrap._luOut) {
      p.wrap.removeEventListener('focusout', p.wrap._luOut);
      p.wrap._luOut = null;
    }
    if (refocus) p.btn.focus({ preventScroll: true });
  }

  function closeOtherPicks(fold, except) {
    Array.prototype.slice.call(fold.querySelectorAll('[data-lu-pick]')).forEach(function (w) {
      if (w !== except) closePick(pickParts(w), false);
    });
  }

  // From the keyboard the list appears at once; a pointer press fades it in.
  function openPick(fold, p, keyboard) {
    closeOtherPicks(fold, p.wrap);
    buildList(fold, p);
    if (!keyboard) p.pop.classList.add('dms-lu-from');
    p.pop.hidden = false;
    void p.pop.offsetWidth;
    p.pop.classList.remove('dms-lu-from');
    p.btn.setAttribute('aria-expanded', 'true');
    p.list.focus({ preventScroll: true });
    if (p.list.scrollIntoView) p.list.scrollIntoView({ block: 'nearest' });
    // Leaving the picker by any route (a click elsewhere, Tab) shuts it.
    p.wrap._luOut = function (e) {
      if (!p.wrap.contains(e.relatedTarget)) closePick(p, false);
    };
    p.wrap.addEventListener('focusout', p.wrap._luOut);
    if (!p.pop._luDown) {
      // A press on the list's padding or the footer's gaps must not blur it.
      p.pop._luDown = true;
      p.pop.addEventListener('mousedown', function (e) {
        if (!e.target.closest('button')) e.preventDefault();
      });
    }
  }

  function choose(fold, p, value) {
    setPick(fold, p.btn, value);
    closePick(p, true);
    snapshot(fold);
  }

  function pick(e, btn) {
    var fold = btn.closest('[data-dms-lu]');
    if (!fold) return;
    var p = pickParts(btn);
    if (p.pop.hidden) openPick(fold, p, e.detail === 0);
    else closePick(p, true);
  }

  // Arrow keys open the list from the trigger; Enter and Space already press it.
  function pickKey(e, btn) {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    var fold = btn.closest('[data-dms-lu]');
    if (!fold) return;
    e.preventDefault();
    e.stopPropagation();
    var p = pickParts(btn);
    if (p.pop.hidden) openPick(fold, p, true);
  }

  // Every key in the open list stays in it, so no page shortcut hears a
  // letter typed here.
  function listKey(e, list) {
    e.stopPropagation();
    if (e.isComposing) return;
    var fold = list.closest('[data-dms-lu]');
    var p = pickParts(list);
    var opts = optionEls(list);
    var i = activeIndex(list);
    var k = e.key;
    if (k === 'ArrowDown') { e.preventDefault(); setActive(list, i + 1); }
    else if (k === 'ArrowUp') { e.preventDefault(); setActive(list, i - 1); }
    else if (k === 'Home') { e.preventDefault(); setActive(list, 0); }
    else if (k === 'End') { e.preventDefault(); setActive(list, opts.length - 1); }
    else if (k === 'Enter' || k === ' ') {
      e.preventDefault();
      if (opts[i]) choose(fold, p, opts[i].getAttribute('data-value'));
    } else if (k === 'Escape') {
      e.preventDefault();
      closePick(p, true);
    } else if (k === 'Tab') {
      closePick(p, true);
    } else if (k.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) {
      var ch = k.toLowerCase();
      for (var n = 1; n <= opts.length; n++) {
        var j = (i + n) % opts.length;
        if (opts[j].textContent.trim().toLowerCase().indexOf(ch) === 0) { setActive(list, j); break; }
      }
    }
  }

  // ---- The group editor ----------------------------------------------------

  var gen = 0; // bumps on every local change, so a late list fetch cannot undo one

  function gmEls(fold) {
    var gm = fold.querySelector('[data-lu-gm]');
    if (!gm) return null;
    return {
      gm: gm,
      listwrap: gm.querySelector('[data-lu-gm-listwrap]'),
      list: gm.querySelector('[data-lu-gm-list]'),
      empty: gm.querySelector('[data-lu-gm-empty]'),
      form: gm.querySelector('[data-lu-gform]'),
      name: gm.querySelector('[data-lu-gname]'),
      mem: gm.querySelector('[data-lu-gmem-list]'),
      err: gm.querySelector('[data-lu-gerr]'),
      save: gm.querySelector('[data-lu-gsave]'),
      status: gm.querySelector('[data-lu-gm-status]')
    };
  }

  function groupsUrl(fold) {
    return fold.getAttribute('data-groups-url');
  }

  function gmErr(g, msg) {
    g.err.textContent = msg || '';
    g.err.hidden = !msg;
  }

  function gmSnapshot(fold) {
    var g = gmEls(fold);
    if (!g) return null;
    var ticks = {};
    Array.prototype.slice.call(g.mem.querySelectorAll('input[type="checkbox"]')).forEach(function (b) {
      ticks[b.value] = b.checked;
    });
    return {
      open: !g.gm.hidden,
      form: !g.form.hidden,
      editing: g.form.getAttribute('data-editing') || '',
      target: parseInt(g.form.getAttribute('data-target') || '-1', 10),
      name: g.name.value,
      ticks: ticks
    };
  }

  function renderGroupList(fold) {
    var g = gmEls(fold);
    var m = model(fold);
    g.list.textContent = '';
    g.empty.hidden = m.groups.length > 0;
    m.groups.forEach(function (grp) {
      var li = document.createElement('li');
      var name = document.createElement('span');
      name.className = 'dms-lu-gm-name';
      name.textContent = grp.name;
      var n = document.createElement('span');
      n.className = 'dms-lu-gm-n';
      n.textContent = grp.userIds.length === 1 ? '1 player' : grp.userIds.length + ' players';
      var edit = document.createElement('button');
      edit.type = 'button';
      edit.className = 'dms-quiet';
      edit.setAttribute('data-lu-gedit', '');
      edit.setAttribute('aria-label', 'Edit ' + grp.name);
      edit.textContent = 'Edit';
      edit.addEventListener('click', function () { showForm(fold, grp.id, -1, false); });
      var del = document.createElement('button');
      del.type = 'button';
      del.className = 'dms-quiet';
      del.setAttribute('data-lu-gdelete', '');
      del.setAttribute('aria-label', 'Delete ' + grp.name);
      del.textContent = 'Delete';
      del.addEventListener('click', function () { askDelete(fold, del, grp); });
      [name, n, edit, del].forEach(function (el) { li.appendChild(el); });
      g.list.appendChild(li);
    });
  }

  function hideForm(fold) {
    var g = gmEls(fold);
    if (!g) return;
    g.form.hidden = true;
    g.form.setAttribute('data-editing', '');
    g.form.setAttribute('data-target', '-1');
    gmErr(g, '');
    g.listwrap.hidden = false;
  }

  // The form is for a new group (id empty) or an existing one. target is the
  // extra's index that asked for a new group, so the result is chosen there.
  function showForm(fold, id, target, noFocus) {
    var g = gmEls(fold);
    if (!g) return;
    var m = model(fold);
    var grp = id ? find(m.groups, id) : null;
    var ids = grp ? grp.userIds : [];
    var listed = {};
    g.mem.textContent = '';
    m.players.forEach(function (pl) {
      listed[pl.id] = true;
      var label = document.createElement('label');
      var box = document.createElement('input');
      box.type = 'checkbox';
      box.value = pl.id;
      box.checked = ids.indexOf(pl.id) >= 0;
      var t = document.createElement('span');
      t.textContent = pl.name;
      label.appendChild(box);
      label.appendChild(t);
      g.mem.appendChild(label);
    });
    // Members with no hero in the party have no checkbox; they stay in the group.
    g.form.setAttribute('data-keep', JSON.stringify(ids.filter(function (u) { return !listed[u]; })));
    g.form.setAttribute('data-orig-name', grp ? grp.name : '');
    g.form.setAttribute('data-orig-ids', JSON.stringify(ids));
    g.form.setAttribute('data-editing', grp ? grp.id : '');
    g.form.setAttribute('data-target', String(target));
    g.name.value = grp ? grp.name : '';
    gmErr(g, '');
    g.listwrap.hidden = true;
    g.form.hidden = false;
    if (!noFocus) g.name.focus({ preventScroll: true });
    snapshot(fold);
  }

  function gmRestore(fold, d) {
    var g = gmEls(fold);
    if (!g) return;
    if (!d || !d.open) {
      g.gm.hidden = true;
      hideForm(fold);
      return;
    }
    g.gm.hidden = false;
    renderGroupList(fold);
    if (!d.form) { hideForm(fold); return; }
    showForm(fold, d.editing, d.target, true);
    g.name.value = d.name || '';
    Array.prototype.slice.call(g.mem.querySelectorAll('input[type="checkbox"]')).forEach(function (b) {
      if (Object.prototype.hasOwnProperty.call(d.ticks || {}, b.value)) b.checked = !!d.ticks[b.value];
    });
  }

  function refreshGroups(fold) {
    var url = groupsUrl(fold);
    var mine = gen;
    if (!url) return;
    C.apiFetch(url).then(function (r) { return r.ok ? r.json() : null; }).then(function (j) {
      if (!j || !j.groups || mine !== gen) return;
      var m = model(fold);
      m.groups = j.groups;
      setModel(fold, m);
      relabelAll(fold);
      var g = gmEls(fold);
      if (g && g.form.hidden) renderGroupList(fold);
    }).catch(function () { /* the list from the last draw stands */ });
  }

  function openGM(fold, form, target) {
    var g = gmEls(fold);
    if (!g) return;
    g.gm.classList.add('dms-lu-from');
    g.gm.hidden = false;
    void g.gm.offsetWidth;
    g.gm.classList.remove('dms-lu-from');
    renderGroupList(fold);
    if (form) showForm(fold, '', target, false);
    else {
      hideForm(fold);
      refreshGroups(fold);
      snapshot(fold);
    }
    if (g.gm.scrollIntoView) g.gm.scrollIntoView({ block: 'nearest' });
  }

  function closeGM(fold) {
    var g = gmEls(fold);
    if (!g) return;
    hideForm(fold);
    g.gm.hidden = true;
    snapshot(fold);
  }

  function focusRowPick(fold, index) {
    var r = rows(fold)[index];
    if (r) r.querySelector('[data-lu-aud]').focus({ preventScroll: true });
  }

  function newGroupFromPicker(btn) {
    var fold = btn.closest('[data-dms-lu]');
    if (!fold) return;
    var row = btn.closest('[data-lu-extra]');
    closePick(pickParts(btn), false);
    openGM(fold, true, rows(fold).indexOf(row));
  }

  function editGroups(btn) {
    var fold = btn.closest('[data-dms-lu]');
    if (!fold) return;
    var row = btn.closest('[data-lu-extra]');
    var index = rows(fold).indexOf(row);
    closePick(pickParts(btn), false);
    openGM(fold, false, index);
  }

  function groupNew(btn) {
    var fold = btn.closest('[data-dms-lu]');
    if (fold) showForm(fold, '', -1, false);
  }

  function groupsDone(btn) {
    var fold = btn.closest('[data-dms-lu]');
    if (fold) closeGM(fold);
  }

  function groupCancel(btn) {
    var fold = btn.closest('[data-dms-lu]');
    var g = fold && gmEls(fold);
    if (!g) return;
    var target = parseInt(g.form.getAttribute('data-target') || '-1', 10);
    if (target >= 0) {
      closeGM(fold);
      focusRowPick(fold, target);
    } else {
      hideForm(fold);
      snapshot(fold);
    }
  }

  // Enter saves and Escape cancels the form; every key stays in the box.
  function groupNameKey(e, input) {
    e.stopPropagation();
    if (e.isComposing) return;
    var gm = input.closest('[data-lu-gm]');
    if (e.key === 'Enter') { e.preventDefault(); gm.querySelector('[data-lu-gsave]').click(); }
    else if (e.key === 'Escape') { e.preventDefault(); gm.querySelector('[data-lu-gcancel]').click(); }
  }

  function sameSet(a, b) {
    return a.length === b.length && a.every(function (x) { return b.indexOf(x) >= 0; });
  }

  function failMessage(r, j, fallback) {
    return (j && j.message) || fallback;
  }

  function groupSave(btn) {
    var fold = btn.closest('[data-dms-lu]');
    var g = fold && gmEls(fold);
    if (!g || btn.disabled) return;
    var name = g.name.value.trim();
    if (!name) { gmErr(g, 'Give the group a name.'); g.name.focus({ preventScroll: true }); return; }
    var ids = Array.prototype.slice.call(g.mem.querySelectorAll('input:checked')).map(function (b) { return b.value; });
    var keep = JSON.parse(g.form.getAttribute('data-keep') || '[]');
    ids = ids.concat(keep);
    var editing = g.form.getAttribute('data-editing');
    var target = parseInt(g.form.getAttribute('data-target') || '-1', 10);
    var body = { name: name, userIds: ids };
    var url = groupsUrl(fold);
    var method = 'POST';
    if (editing) {
      // Only what changed is sent, so a rename never rewrites the members.
      method = 'PUT';
      url += '/' + encodeURIComponent(editing);
      body = {};
      if (name !== g.form.getAttribute('data-orig-name')) body.name = name;
      if (!sameSet(ids, JSON.parse(g.form.getAttribute('data-orig-ids') || '[]'))) body.userIds = ids;
      if (!Object.keys(body).length) { hideForm(fold); snapshot(fold); return; }
    }
    gmErr(g, '');
    btn.disabled = true;
    C.apiFetch(url, { method: method, body: body }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (j) {
        if (!r.ok) { gmErr(g, failMessage(r, j, 'That group could not be saved. Try again.')); return; }
        gen++;
        var m = model(fold);
        var at = -1;
        m.groups.forEach(function (x, i) { if (x.id === j.id) at = i; });
        var grp = { id: j.id, name: j.name, userIds: j.userIds || [] };
        if (at >= 0) m.groups[at] = grp; else m.groups.push(grp);
        setModel(fold, m);
        relabelAll(fold);
        if (!editing && target >= 0) {
          var row = rows(fold)[target];
          if (row) setPick(fold, row.querySelector('[data-lu-aud]'), 'g:' + grp.id);
          closeGM(fold);
          focusRowPick(fold, target);
        } else {
          hideForm(fold);
          renderGroupList(fold);
        }
        snapshot(fold);
      });
    }).catch(function () {
      gmErr(g, 'That group could not be saved. Try again.');
    }).then(function () { btn.disabled = false; });
  }

  // The first press on Delete only asks; a second, within a few seconds, does
  // it. The ask is also said aloud: a changed label is not announced by itself.
  function askDelete(fold, btn, grp) {
    if (btn.getAttribute('data-ask') !== '1') {
      var g = gmEls(fold);
      var say = function (msg) { if (g && g.status) g.status.textContent = msg; };
      btn.setAttribute('data-ask', '1');
      btn.textContent = 'Delete it?';
      btn.setAttribute('aria-label', 'Delete ' + grp.name + '? Press again to confirm');
      say('Press Delete again to delete ' + grp.name + '.');
      setTimeout(function () {
        btn.removeAttribute('data-ask');
        btn.textContent = 'Delete';
        btn.setAttribute('aria-label', 'Delete ' + grp.name);
        say('');
      }, 4000);
      return;
    }
    if (btn.disabled) return;
    btn.disabled = true;
    C.apiFetch(groupsUrl(fold) + '/' + encodeURIComponent(grp.id), { method: 'DELETE' }).then(function (r) {
      // A 404 means it is already gone, which is what was asked for.
      if (!r.ok && r.status !== 404) {
        if (C.notify) C.notify('That group could not be deleted. Try again.', 'error');
        btn.disabled = false;
        return;
      }
      gen++;
      var m = model(fold);
      m.groups = m.groups.filter(function (x) { return x.id !== grp.id; });
      setModel(fold, m);
      relabelAll(fold);
      renderGroupList(fold);
      snapshot(fold);
    }).catch(function () {
      if (C.notify) C.notify('That group could not be deleted. Try again.', 'error');
      btn.disabled = false;
    });
  }

  C.dmsLevelUp = {
    open: open, close: close, add: add, remove: remove, touch: touch, setup: setup, start: start, takeBack: takeBack,
    restore: restore, fromNight: fromNight,
    pick: pick, pickKey: pickKey, listKey: listKey,
    newGroupFromPicker: newGroupFromPicker, editGroups: editGroups, groupNew: groupNew,
    groupsDone: groupsDone, groupSave: groupSave, groupCancel: groupCancel, groupNameKey: groupNameKey
  };
})();
