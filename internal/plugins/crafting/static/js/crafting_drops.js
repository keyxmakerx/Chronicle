/**
 * crafting_drops.js -- the Drops panel on a creature's or NPC's page
 * (data-widget="crafting-drops"), as the signed "Harvesting: what first"
 * card's option A: the page's drop list edited where the creature is.
 *
 * A row per thing it drops: the Armory item, how it is got (taken, or
 * harvested with a test) and how many, with the recipes that use it. A row
 * opens its fields in place; every change saves a moment later, one save at
 * a time, against the list's version. "Copy from another creature" takes
 * another page's lines; "Drops what … drops too" points at another page whose
 * list drops first (a borrowed stat block's drops, a Remnant's original).
 * The server mounts it only for the Director team, and its routes refuse
 * anyone else; a 403 or 404 leaves the panel empty.
 *
 * Attributes: data-campaign-id, data-entity-id.
 */
(function () {
  'use strict';
  // The server's caps (spoils.go maxDropLines, validate.go maxQty).
  var MAX_LINES = 20, MAX_QTY = 999;
  var LOCK = '<svg viewBox="0 0 16 16" width="12" height="12" aria-hidden="true"><path d="M5 7V5a3 3 0 0 1 6 0v2" fill="none" stroke="currentColor" stroke-width="1.5"/><rect x="3.5" y="7" width="9" height="7" rx="1.5" fill="currentColor"/></svg>';

  function esc(s) { return Chronicle.escapeHtml(String(s == null ? '' : s)); }
  function plural(n, one, many) { return n + ' ' + (n === 1 ? one : many); }
  function clampQty(v, least) {
    var n = Math.round(Number(v));
    if (!isFinite(n)) n = least;
    return Math.max(least, Math.min(MAX_QTY, n));
  }

  /* ---------- What a line says (pure, for the tests) ---------- */

  function statLabel(stats, key) {
    for (var i = 0; i < stats.length; i++) if (stats[i].key === key) return stats[i].label;
    return key || '';
  }
  /* "Take" or "Harvest · Agility". */
  function howWords(l, stats) {
    if (l.mode !== 'harvest') return 'Take';
    return l.stat ? 'Harvest · ' + statLabel(stats, l.stat) : 'Harvest';
  }
  /* "1", or "1 · 2 · 4 by tier". */
  function manyWords(l) {
    if (l.mode !== 'harvest') return String(l.qty || 1);
    return (l.yields || [1, 1, 1]).join(' · ') + ' by tier';
  }
  /* The chips beside the item: a find that needs study, and whether a
     failed study loses it. */
  function chips(l) {
    if (!l.study) return [];
    return l.once ? ['study first', 'one chance'] : ['study first'];
  }
  /* Lines copied from another list onto this one, skipping items this one
     already drops and stopping at the cap. */
  function copyLines(mine, theirs) {
    var out = mine.slice(), have = {};
    mine.forEach(function (l) { have[l.itemId] = true; });
    theirs.forEach(function (l) {
      if (out.length >= MAX_LINES || have[l.itemId]) return;
      have[l.itemId] = true;
      out.push(JSON.parse(JSON.stringify(l)));
    });
    return out;
  }
  /* The save body: only what the server reads for each line's way. */
  function saveLine(l) {
    var out = {itemId: l.itemId, mode: l.mode};
    if (l.mode === 'harvest') { out.stat = l.stat || ''; out.yields = (l.yields || [1, 1, 1]).slice(0, 3); } else out.qty = l.qty || 1;
    if (l.study) {
      out.study = true; out.studyStat = l.studyStat || ''; out.once = !!l.once;
      if (window.CraftingStudy) window.CraftingStudy.saveBits(l, out);
    }
    return out;
  }

  /* ---------- The panel ---------- */

  /* The panel's stylesheet, once per page: entity pages don't link the
     crafting styles. */
  function styles() {
    if (document.querySelector('link[data-cdp-css]')) return;
    var l = document.createElement('link');
    l.rel = 'stylesheet';
    l.href = '/static/plugins/crafting/css/drops_panel.css';
    l.setAttribute('data-cdp-css', '');
    document.head.appendChild(l);
  }

  function mount(el) {
    styles();
    el.classList.add('cdp');
    el.setAttribute('data-dm-only', '');
    var cid = el.getAttribute('data-campaign-id') || '', eid = el.getAttribute('data-entity-id') || '';
    var base = '/campaigns/' + encodeURIComponent(cid) + '/crafting';
    // D is the server's view; open says which row's fields are unfolded,
    // or 'copy' / 'also' / 'rm:<i>' for the other folds.
    // note is a message about what was just done; state is Saving… / Saved.
    var D = null, open = '', timer = 0, saving = false, again = false, dead = false, note = '', state = '';

    function api(method, path, body) {
      return Chronicle.apiFetch(base + path, {method: method, body: body}).then(function (res) {
        if (res.status === 204) return null;
        return res.json().catch(function () { return null; }).then(function (data) {
          if (!res.ok) {
            var err = new Error((data && (data.message || data.error)) || 'Something went wrong. Try again.');
            err.status = res.status;
            throw err;
          }
          return data;
        });
      }, function (e) {
        if (e && e.status) throw e;
        throw new Error('Chronicle couldn’t be reached. Check your connection and try again.');
      });
    }

    function lines() { return D.drop ? D.drop.lines : []; }
    function item(id) { for (var i = 0; i < D.items.length; i++) if (D.items[i].id === id) return D.items[i]; return null; }
    function other(id) { for (var i = 0; i < D.others.length; i++) if (D.others[i].pageId === id) return D.others[i]; return null; }
    function name() { return D.page.name; }
    // An item the list doesn't hold: deleted, or past where a long Armory
    // list was cut.
    function missing() { return D.truncated ? 'An item the list here can’t show' : 'An item no longer in the Armory'; }
    function say(msg) { note = msg; var n = el.querySelector('.cdp-note'); if (n) { n.textContent = msg; n.hidden = !msg; } }
    function status(msg) { state = msg; var n = el.querySelector('.cdp-state'); if (n) n.textContent = msg; }
    function focus(sel) { setTimeout(function () { var f = el.querySelector(sel); if (f) f.focus(); }, 0); }

    function selectOf(f, i, options, value, label) {
      return '<label class="cdp-f"><span>' + esc(label) + '</span><select data-f="' + f + '" data-i="' + i + '">' +
        options.map(function (o) { return '<option value="' + esc(o.value) + '"' + (o.value === value ? ' selected' : '') + '>' + esc(o.label) + '</option>'; }).join('') +
        '</select></label>';
    }
    function numberOf(f, i, value, label, least) {
      return '<label class="cdp-f cdp-num"><span>' + esc(label) + '</span><input type="number" inputmode="numeric" min="' + least + '" max="' + MAX_QTY + '" data-f="' + f + '" data-i="' + i + '" value="' + esc(value) + '"></label>';
    }
    function statOptions(none) {
      return [{value: '', label: none}].concat(D.stats.map(function (s) { return {value: s.key, label: s.label}; }));
    }

    /* A row's fields, unfolded under it. */
    function fields(l, i) {
      var items = D.items.map(function (it) { return {value: it.id, label: it.name}; });
      if (!item(l.itemId)) items.unshift({value: l.itemId, label: missing()});
      var h = '<div class="cdp-fold" id="cdp-fold-' + i + '">' +
        selectOf('item', i, items, l.itemId, 'Item') +
        selectOf('mode', i, [{value: 'take', label: 'Taken as it is'}, {value: 'harvest', label: 'Harvested with a test'}], l.mode, 'How');
      if (l.mode === 'harvest') {
        h += selectOf('stat', i, statOptions('Dice only'), l.stat || '', 'Test adds') +
          '<span class="cdp-tiers">' + (D.tiers.length === 3 ? D.tiers : ['Low', 'Middle', 'High']).map(function (t, j) {
            return numberOf('y' + j, i, (l.yields || [1, 1, 1])[j], t, j === 0 ? 1 : 0);
          }).join('') + '</span>';
      } else h += numberOf('qty', i, l.qty || 1, 'How many', 1);
      h += '<label class="cdp-check"><input type="checkbox" data-f="study" data-i="' + i + '"' + (l.study ? ' checked' : '') + '> Needs study first: players see “Something unidentified” until a hero identifies it</label>';
      if (l.study) {
        h += selectOf('studyStat', i, statOptions('Dice only'), l.studyStat || '', 'Study adds') +
          '<label class="cdp-check"><input type="checkbox" data-f="once" data-i="' + i + '"' + (l.once ? ' checked' : '') + '> One chance: a failed study loses it</label>';
        if (window.CraftingStudy) h += window.CraftingStudy.fold(l, D.test, 'data-i="' + i + '"');
      }
      h += '<div class="cdp-fold-end">';
      if (open === 'rm:' + i) {
        h += '<span>Remove ' + esc((item(l.itemId) || {}).name || 'this drop') + ' from ' + esc(name()) + '’s drops? What is already in the tray stays.</span>' +
          '<button type="button" class="cdp-word" data-act="keep" data-i="' + i + '">Keep it</button>' +
          '<button type="button" class="cdp-word is-bad" data-act="rm" data-i="' + i + '">Remove it</button>';
      } else h += '<button type="button" class="cdp-word is-bad" data-act="askrm" data-i="' + i + '">Remove this drop</button>';
      return h + '</div></div>';
    }

    function row(l, i) {
      var it = item(l.itemId), used = D.usedIn[l.itemId] || [], on = open === String(i) || open === 'rm:' + i;
      var chipHtml = chips(l).map(function (c) { return '<span class="cdp-chip">' + esc(c) + '</span>'; }).join('');
      return '<li class="cdp-row' + (on ? ' is-open' : '') + '">' +
        '<button type="button" class="cdp-line" data-act="open" data-i="' + i + '" aria-expanded="' + on + '" aria-controls="cdp-fold-' + i + '">' +
        '<span class="cdp-it"><b>' + esc(it ? it.name : missing()) + '</b>' + chipHtml +
        (used.length ? '<small>Used in ' + esc(used.join(', ')) + '</small>' : '') + '</span>' +
        '<span class="cdp-how">' + esc(howWords(l, D.stats)) + '</span>' +
        '<span class="cdp-many">' + esc(manyWords(l)) + '</span></button>' +
        (on ? fields(l, i) : '') + '</li>';
    }

    /* The row for the page whose list drops first. */
    function alsoRow() {
      var d = D.drop, o = d && d.also ? other(d.also) : null;
      if (!d || !d.also) return '';
      var n = o ? o.lines.length : 0;
      return '<li class="cdp-row is-also"><div class="cdp-line is-static"><span class="cdp-it"><b>Everything ' + esc(d.alsoName || 'another page') + ' drops</b>' +
        '<small>' + (o ? esc(plural(n, 'line', 'lines')) + ', dropped first' : 'Dropped first') + '</small></span>' +
        '<span class="cdp-how">From its list</span><span class="cdp-many"><button type="button" class="cdp-word" data-act="unalso">Stop</button></span></div></li>';
    }

    function pickFold(kind) {
      var list = D.others.filter(function (o) { return kind === 'copy' ? o.lines.length > 0 : !o.also || o.also !== eid; });
      if (!list.length) return '<div class="cdp-pick"><p class="cdp-fine">No other page has a drop list yet. Give one a list on its own page or on the Crafting page’s Spoils tab.</p></div>';
      var lead = kind === 'copy' ? 'Copy the lines of' : 'Also drop everything this drops, first:';
      return '<div class="cdp-pick" role="group" aria-label="' + esc(lead) + '"><p class="cdp-fine">' + esc(lead) + '</p><ul>' + list.map(function (o) {
        return '<li><button type="button" class="cdp-word" data-act="' + kind + '" data-id="' + esc(o.pageId) + '">' + esc(o.page) + '</button>' +
          '<span class="cdp-fine">' + esc(o.kind ? o.kind + ' · ' : '') + esc(plural(o.lines.length, 'line', 'lines')) + '</span></li>';
      }).join('') + '</ul></div>';
    }

    function render() {
      if (dead) return;
      if (lines().length || (D.drop && D.drop.also)) el.removeAttribute('data-part-empty');
      else el.setAttribute('data-part-empty', 'drops');
      var ls = lines(), h = '<div class="cdp-head"><h3 class="cdp-label">Drops</h3>' +
        '<span class="cdp-dm cb-dm">' + LOCK + ' Only the ' + esc(Chronicle.gmTerm ? Chronicle.gmTerm() : 'Director') + ' sees this</span>' +
        '<span class="cdp-state" role="status" aria-live="polite">' + esc(state) + '</span>' +
        '<a class="cdp-word cdp-all" href="' + esc(base) + '#spoils">All drop lists</a></div>';
      if (!D.items.length) {
        h += '<p class="cdp-fine">Drops are items from the Armory. <a href="/campaigns/' + esc(encodeURIComponent(cid)) + '/armory">Add an item there</a> first.</p>';
        el.innerHTML = h;
        return;
      }
      if (ls.length || (D.drop && D.drop.also)) {
        h += '<div class="cdp-cols" aria-hidden="true"><span>Item</span><span>How</span><span>How many</span></div>' +
          '<ul class="cdp-rows">' + alsoRow() + ls.map(row).join('') + '</ul>';
      } else h += '<p class="cdp-empty">' + esc(name()) + ' drops nothing yet.</p>';
      h += '<div class="cdp-acts">' +
        (ls.length < MAX_LINES ? '<button type="button" class="cdp-word" data-act="add" data-part-start="focus">+ Add a drop</button>' : '<span class="cdp-fine">' + MAX_LINES + ' lines is the most a list holds.</span>') +
        '<button type="button" class="cdp-word" data-act="pick" data-id="copy" aria-expanded="' + (open === 'copy') + '">Copy from another creature</button>' +
        (D.drop && D.drop.also ? '' : '<button type="button" class="cdp-word" data-act="pick" data-id="also" aria-expanded="' + (open === 'also') + '">Drops what another creature drops</button>') +
        '</div>' + (open === 'copy' || open === 'also' ? pickFold(open) : '') +
        '<p class="cdp-fine cdp-tail">Each downed ' + esc(name()) + ' leaves these in the party’s spoils tray when a fight ends. Players take them into their packs, or harvest them with a roll, from their hero’s page or in Foundry.</p>' +
        '<p class="cdp-note" aria-live="polite"' + (note ? '' : ' hidden') + '>' + esc(note) + '</p>';
      el.innerHTML = h;
    }

    function load() {
      return api('GET', '/drops/' + encodeURIComponent(eid)).then(function (got) {
        D = got;
        D.others = D.others || [];
        D.usedIn = D.usedIn || {};
        render();
      }, function (err) {
        if (err.status === 403 || err.status === 404) { el.innerHTML = ''; el.classList.remove('cdp'); el.removeAttribute('data-part-empty'); el.removeAttribute('data-dm-only'); dead = true; return; }
        el.innerHTML = '<p class="cdp-fine">The drop list didn’t load: ' + esc(err.message) + '</p>';
      });
    }

    /* Saves a moment after the last change, one save at a time; a change
       made while a save is out goes in the next. An empty list with no
       "also" page is taken away. */
    function save() {
      clearTimeout(timer);
      status('Saving…');
      timer = setTimeout(flush, 400);
    }
    function flush() {
      if (saving) { again = true; return; }
      var d = D.drop;
      if (!d) return;
      saving = true;
      var p = (!d.lines.length && !d.also)
        ? (d.version ? api('DELETE', '/drops/' + encodeURIComponent(eid)).then(function () {
          // A line added while the delete was out starts a new list.
          if (D.drop && !D.drop.lines.length && !D.drop.also) D.drop = null;
          else if (D.drop) D.drop.version = 0;
          return null;
        }) : Promise.resolve(null))
        : api('PUT', '/drops/' + encodeURIComponent(eid), {also: d.also || '', lines: d.lines.map(saveLine), version: d.version || 0}).then(function (v) {
          // Keep the lines as edited: a change made while this save was out
          // is still on the page and goes in the next save.
          if (D.drop) { D.drop.version = v.version; D.drop.alsoName = v.alsoName || ''; }
          return v;
        });
      p.then(function () {
        saving = false;
        if (again) { again = false; flush(); return; }
        status('Saved');
      }, function (err) {
        saving = false;
        again = false;
        status('');
        say(err.status === 409 ? 'Someone else changed ' + name() + '’s drops. Reload the page to see them.' : 'Not saved: ' + err.message);
      });
    }

    function ensure() {
      if (!D.drop) D.drop = {pageId: eid, page: name(), lines: [], version: 0};
      return D.drop;
    }

    el.addEventListener('click', function (e) {
      var sb = e.target.closest('button[data-s]'), CS = window.CraftingStudy;
      if (sb && el.contains(sb) && CS && D && D.drop) {
        var sl = D.drop.lines[Number(sb.closest('.cst').getAttribute('data-i'))];
        if (sl && CS.click(sl, sb, D.test)) { render(); save(); }
        return;
      }
      var b = e.target.closest('[data-act]');
      if (!b || !el.contains(b) || !D) return;
      var act = b.getAttribute('data-act'), i = Number(b.getAttribute('data-i')), id = b.getAttribute('data-id') || '';
      switch (act) {
        case 'open':
          open = open === String(i) ? '' : String(i);
          render();
          if (open) focus('#cdp-fold-' + i + ' select');
          break;
        case 'add': {
          var d = ensure();
          if (d.lines.length >= MAX_LINES) return;
          d.lines.push({itemId: D.items[0].id, mode: 'take', qty: 1});
          open = String(d.lines.length - 1);
          render();
          focus('#cdp-fold-' + open + ' select');
          save();
          break;
        }
        case 'askrm': open = 'rm:' + i; render(); focus('[data-act="rm"]'); break;
        case 'keep': open = String(i); render(); focus('[data-act="askrm"]'); break;
        case 'rm':
          D.drop.lines.splice(i, 1);
          open = '';
          render();
          focus('[data-act="add"]');
          save();
          break;
        case 'pick': open = open === id ? '' : id; render(); break;
        case 'copy': {
          var src = other(id);
          if (!src) return;
          var dd = ensure(), before = dd.lines.length;
          dd.lines = copyLines(dd.lines, src.lines);
          open = '';
          render();
          say(dd.lines.length === before ? src.page + ' drops nothing ' + name() + ' doesn’t already.' : 'Copied ' + plural(dd.lines.length - before, 'line', 'lines') + ' from ' + src.page + '.');
          if (dd.lines.length !== before) save();
          break;
        }
        case 'also': {
          var a = other(id);
          if (!a) return;
          var da = ensure();
          da.also = a.pageId;
          da.alsoName = a.page;
          open = '';
          render();
          save();
          break;
        }
        case 'unalso':
          D.drop.also = '';
          D.drop.alsoName = '';
          render();
          save();
          break;
      }
    });

    el.addEventListener('change', function (e) {
      var t = e.target, f = t.getAttribute && t.getAttribute('data-f');
      if (t.getAttribute && t.getAttribute('data-s') && window.CraftingStudy && D && D.drop) {
        var cl = D.drop.lines[Number(t.closest('.cst').getAttribute('data-i'))];
        if (cl) {
          if (window.CraftingStudy.change(cl, t)) { render(); focus('[data-s="skill"]'); }
          save();
        }
        return;
      }
      if (!f || !D || !D.drop) return;
      var i = Number(t.getAttribute('data-i')), l = D.drop.lines[i];
      if (!l) return;
      var redraw = false;
      if (f === 'item') l.itemId = t.value;
      else if (f === 'mode') {
        l.mode = t.value;
        if (l.mode === 'harvest' && !l.yields) l.yields = [1, Math.max(1, l.qty || 1), Math.max(2, (l.qty || 1) * 2)];
        if (l.mode === 'take' && !l.qty) l.qty = 1;
        redraw = true;
      } else if (f === 'stat') l.stat = t.value;
      else if (f === 'qty') { l.qty = clampQty(t.value, 1); t.value = l.qty; }
      else if (/^y[0-2]$/.test(f)) {
        var j = Number(f.charAt(1));
        l.yields = (l.yields || [1, 1, 1]).slice();
        l.yields[j] = clampQty(t.value, j === 0 ? 1 : 0);
        t.value = l.yields[j];
      } else if (f === 'study') {
        l.study = t.checked;
        if (!l.study) { l.once = false; ['difficulty', 'skills', 'says', 'retry'].forEach(function (k) { delete l[k]; }); }
        else if (window.CraftingStudy && !l.difficulty && window.CraftingStudy.startingDifficulty(D.test)) l.difficulty = window.CraftingStudy.startingDifficulty(D.test);
        redraw = true;
      }
      else if (f === 'studyStat') l.studyStat = t.value;
      else if (f === 'once') l.once = t.checked;
      if (redraw) { render(); focus('[data-f="' + f + '"][data-i="' + i + '"]'); }
      else {
        // The row's own words follow the fields without redrawing them.
        var line = el.querySelector('[data-act="open"][data-i="' + i + '"]');
        if (line) {
          var it = item(l.itemId);
          line.querySelector('.cdp-it b').textContent = it ? it.name : missing();
          line.querySelector('.cdp-how').textContent = howWords(l, D.stats);
          line.querySelector('.cdp-many').textContent = manyWords(l);
        }
      }
      save();
    });

    el.addEventListener('keydown', function (e) {
      if (e.key !== 'Escape' || !open) return;
      var was = open;
      open = '';
      render();
      var n = Number(String(was).replace('rm:', ''));
      if (isFinite(n)) focus('[data-act="open"][data-i="' + n + '"]');
    });

    load();
    return {
      destroy: function () {
        if (timer) { clearTimeout(timer); flush(); }
        dead = true;
      }
    };
  }

  window.CraftingDrops = {howWords: howWords, manyWords: manyWords, chips: chips, copyLines: copyLines, saveLine: saveLine};
  if (window.Chronicle && Chronicle.register) {
    Chronicle.register('crafting-drops', {
      init: function (el) { el._cdp = mount(el); },
      destroy: function (el) { if (el._cdp) el._cdp.destroy(); }
    });
  }
})();
