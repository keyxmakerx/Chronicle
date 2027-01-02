/**
 * crafting_block.js -- the Crafting block on a character page (data-widget="crafting-block")
 *
 * The party's spoils tray, the hero's projects in progress and the recipes
 * they know, laid out as the signed Crafting projects and Crafting Spoils
 * mockups. Taking or harvesting a spoil goes to the server, which rolls a
 * harvest's test and puts what it pays in the hero's pack; a find marked for
 * study reads "Something unidentified" until a hero's study, also rolled on
 * the server, tells the party what it is. Starting a project, working it and every
 * roll go to the server, which takes the materials and cost through the
 * Armory, rolls the dice and reads the recipe's rules; the block shows what
 * it answered, and throws Chronicle's dice on the server's numbers. The
 * bench is the campaign's own, played by the craft_bench widget, which hands
 * back how the steps went. The server renders the block only for the
 * Director and the player who claimed the character.
 *
 * Attributes: data-campaign-id, data-entity-id. With data-only (a project's
 * id) the block is that one project's turn and nothing else: data-start
 * "bench" opens its steps, "roll" makes the roll, and crafting:turn-over
 * bubbles once the person is done with it (detail.rolled says they rolled).
 */
(function () {
  'use strict';
  var L = window.CraftingLib, T = window.CraftingTray, U = window.CraftingTurns, esc = L.esc, progress = L.progress;
  // What the server says in place of a secret rule (verdict.go ruleWords).
  var HIDDEN = 'A rule the Director keeps hidden';
  var ICON = {
    more: '<svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><circle cx="3" cy="8" r="1.5" fill="currentColor"/><circle cx="8" cy="8" r="1.5" fill="currentColor"/><circle cx="13" cy="8" r="1.5" fill="currentColor"/></svg>',
    check: '<svg viewBox="0 0 20 20" width="18" height="18" aria-hidden="true"><path d="M4 10.5l4 4 8-9" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>'
  };

  function plural(n, one, many) { return n + ' ' + (n === 1 ? one : many); }
  function trimDot(s) { return String(s || '').replace(/[.]+$/, ''); }
  function num(cents) { var n = Math.round(cents) / 100; return n % 1 ? n.toFixed(2) : String(n); }
  function signed(n) { return n < 0 ? '−' + (-n) : '+' + n; }

  /* ---------- What the pack allows (pure, for the tests) ---------- */

  function held(pack, id) {
    var n = 0;
    (pack.items || []).forEach(function (it) { if (it.itemId === id) n += it.qty; });
    return n;
  }
  /* How many of an item the recipe's named materials take. */
  function reserved(r, id) {
    var n = 0;
    r.needs.forEach(function (m) { if (m.itemId === id) n += m.qty; });
    return n;
  }
  /* The carried items that can fill an "any <tag>" slot, after the recipe's
     named materials have taken theirs. */
  function tagged(pack, r, tag) {
    return (pack.items || []).filter(function (it) { return (it.tags || []).indexOf(tag) >= 0; })
      .map(function (it) { return {id: it.itemId, name: it.name, qty: it.qty - reserved(r, it.itemId)}; })
      .filter(function (x) { return x.qty > 0; });
  }
  /* What may stand in for a named material: carried items with its
     substitute's tag, other than the material itself. */
  function standIns(pack, r, m) {
    return m.sub ? tagged(pack, r, m.sub.tag).filter(function (x) { return x.id !== m.itemId && x.qty >= m.qty; }) : [];
  }
  var SUB_COST = {bane: 'at a bane on every roll', points: 'at −2 on every roll', none: 'at no cost'};
  /* The cost in words, against the hero's way of paying. */
  /* The remembered copies of an item in the pack that can still go in. */
  function keptOf(pack, id) {
    var out = [];
    (pack.items || []).forEach(function (it) {
      if (it.itemId === id) (it.kept || []).forEach(function (k) { if (!k.off) out.push(k); });
    });
    return out;
  }
  /* What a remembered copy is called in the start fold: "Fine", "Moonlit". */
  function keptName(k) {
    var w = [];
    if (k.quality === 'fine') w.push('Fine');
    if (k.quality === 'poor') w.push('Poor');
    (k.marks || []).forEach(function (m) { w.push(m.charAt(0).toUpperCase() + m.slice(1)); });
    (k.enchants || []).forEach(function (m) { w.push(m); });
    return w.join(', ') || 'Remembered';
  }

  function costText(r, pack) {
    if (!r.cost) return '';
    if (pack.payKind === 'wealth') return 'Wealth ' + num(r.charge);
    return L.money(r.cost);
  }
  /* The unit a coins sheet's money reads in: the recipe's coin when no
     exchange was needed, else the sheet's own word for it. */
  function unit(r, pack) {
    if (pack.payKind === 'purse') return 'gp';
    return r.cost && Math.round(r.cost.amount * 100) === r.charge ? r.cost.currency : pack.moneyLabel;
  }
  /* Why a recipe can't be started now, first reason first. */
  function blockers(r, pack, hero) {
    var out = [], named = {};
    if (r.goal < 1) out.push('No goal yet. The Director sets one.');
    if (!r.makes) out.push('It makes nothing yet. The Director picks the item.');
    r.needs.forEach(function (m) {
      if (m.itemId) {
        if (named[m.itemId]) return;
        named[m.itemId] = 1;
        var want = reserved(r, m.itemId), have = held(pack, m.itemId);
        if (have < want && !standIns(pack, r, m).length) out.push('Needs ' + want + ' × ' + m.name + '. ' + hero + ' has ' + (have || 'none') + '.');
      } else {
        var n = tagged(pack, r, m.tag).reduce(function (a, x) { return a + x.qty; }, 0);
        if (n < m.qty) out.push('Needs ' + m.qty + ' ' + m.name + '. ' + hero + ' has ' + (n || 'none') + '.');
      }
    });
    if (r.cost) {
      if (!pack.payKind) out.push('Costs ' + L.money(r.cost) + ', and ' + hero + '’s sheet has no money field.');
      else if (pack.have < r.charge) {
        if (pack.payKind === 'wealth') out.push('Needs Wealth ' + num(r.charge) + '. ' + hero + '’s Wealth is ' + num(pack.have) + '.');
        else out.push('Costs ' + L.money(r.cost) + '. ' + hero + ' has ' + num(pack.have) + ' ' + unit(r, pack) + '.');
      }
    }
    return out;
  }
  /* What befell the work on a roll, beside its points: a breakthrough, a
     mishap, ingredients lost to a botch, and what the item came out as. */
  function befell(R, name, hero) {
    var h = '', came = (R.project && R.project.came) || [];
    if (R.breakthrough) h += '<div class="crp-made crp-befell">' + ICON.check + '<span><b>A breakthrough.</b> The dice came up high, so they were rolled again and added.</span></div>';
    if (R.mishap) h += '<div class="crp-made is-warn crp-befell"><span><b>A mishap mid-brew:</b> ' + esc(R.mishap.text) + '</span></div>';
    if (R.lost) h += '<div class="crp-made is-warn crp-befell"><span><b>The botch ruined the ingredients.</b> ' + esc(hero) + ' has to start ' + esc(name) + ' again.</span></div>';
    if (R.finished && came.length) h += '<p class="cra-fine crp-came">It came out: ' + came.map(esc).join(' · ') + '</p>';
    return h;
  }
  /* The bench's look for a player: the one they switched to, else the
     Journal on a narrow screen, where the Desk is too small to work, and the
     Director's look anywhere wider. */
  function pickSkin(saved, narrow, director) {
    if (saved === 'desk' || saved === 'journal') return saved;
    if (narrow) return 'journal';
    return director === 'journal' ? 'journal' : 'desk';
  }
  /* A ready roll held by the recipe's rule, said in full. */
  function waitText(p, today) {
    var w = trimDot(p.waits);
    if (w === HIDDEN) return w + ' holds it today, so the roll waits.';
    return w + ' (the recipe’s rule). ' + (today ? 'Today is ' + today + ', so the roll waits.' : 'So the roll waits.');
  }
  /* What a roll's terms are, as the result lists them. */

  /* ---------- The block ---------- */

  function menuBtn(id, isOpen) {
    return '<button type="button" class="crp-ib" data-act="menu" data-id="' + esc(id) + '" aria-haspopup="menu" aria-expanded="' + isOpen + '" aria-label="More for this project">' + ICON.more + '</button>';
  }

  /* A bench whose scripts never arrive would say "Loading the bench…"
     forever; after a while it says so and offers another try. */
  function watchBench(node, retry) {
    setTimeout(function () {
      if (!node.isConnected || !node.querySelector(':scope > p[role="status"]')) return;
      node.innerHTML = '<p class="cra-fine cra-bad" role="alert">The bench didn’t load. <button type="button" class="cra-link">Try again</button></p>';
      node.querySelector('button').addEventListener('click', retry);
    }, 20000);
  }

  function mount(el, cfg) {
    var cid = String(cfg.campaignId || ''), eid = String(cfg.entityId || '');
    var base = '/campaigns/' + encodeURIComponent(cid) + '/crafting';
    var D = null, open = null, pick = {}, use = {}, last = null, got = null, busy = false, dead = false, benchEl = null, toastT = 0, momentT = 0, said = '', skinPick = '', lookEl = null, turning = null;
    // got is the harvest or study whose result is unfolded; open.kind says which.
    // tpicks is what goes into a try, by item; tried and broke the last try
    // and break-down; copy the copy picked to break; play says a moment is
    // playing at the bench, so the panel waits for it.
    var tpicks = {}, tried = null, broke = null, copy = '', play = false, moment = null;
    var only = String(cfg.only || ''), atWork = '', sheet = null;

    /* JSON in and out; a refusal rejects with the server's own words. */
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
        // The browser's own words for a dropped connection ("Failed to
        // fetch", "Load failed") mean nothing to a player.
        if (e && e.status) throw e;
        throw new Error('Chronicle couldn’t be reached. Check your connection and try again.');
      });
    }
    /* While a roll or a cancel is out, its project's buttons say so and
       can't be pressed twice. */
    function holdButtons(pid, on) {
      el.querySelectorAll('[data-id="' + pid + '"][data-act="plain"], [data-id="' + pid + '"][data-act="cancel"]').forEach(function (b) {
        b.disabled = on;
        if (on) b.setAttribute('aria-busy', 'true'); else b.removeAttribute('aria-busy');
      });
    }
    /* The message is kept, not just shown: a render right after it would
       otherwise rebuild the toast hidden before anyone reads it. */
    function toast(msg) {
      said = msg;
      showToast();
      clearTimeout(toastT);
      toastT = setTimeout(function () { said = ''; showToast(); }, 4000);
    }
    function showToast() {
      var t = el.querySelector('.cra-toast');
      if (!t) return;
      t.textContent = said; t.hidden = !said;
    }
    function isOpen(kind, id) { return !!(open && open.kind === kind && open.id === id); }
    function recipe(id) { for (var i = 0; i < D.recipes.length; i++) if (D.recipes[i].id === id) return D.recipes[i]; return null; }
    function project(id) { for (var i = 0; i < D.projects.length; i++) if (D.projects[i].id === id) return D.projects[i]; return null; }
    function hero() { return D.character.name; }
    function bench(kind) { for (var i = 0; i < D.benches.length; i++) if (D.benches[i].kind === kind) return D.benches[i]; return null; }
    /* Skipping the steps is the campaign's call for a player; a recipe with
       no steps is only ever rolled. */
    function canSkip(r) { return !r || !r.steps.length || D.settings.skip || D.director || !!r.skip; }

    function projectRow(p) {
      var r = recipe(p.recipeId), acts, id = p.id;
      if (p.status === 'made') acts = '<span class="crp-pill is-ok">Made</span>';
      else if (p.rollsReady > 0 && p.waits) acts = '<span class="crp-why is-block">' + esc(waitText(p, D.today)) + '</span>' + menuBtn(id, isOpen('menu', id));
      else if (p.rollsReady > 0) {
        var steps = r && r.steps.length;
        acts = '<span class="crp-pill is-ok">' + (p.rollsReady > 1 ? plural(p.rollsReady, 'roll', 'rolls') + ' ready' : 'Roll ready') + '</span>' +
          (steps ? '<button type="button" class="btn btn-primary btn-sm" data-act="bench" data-id="' + esc(id) + '" aria-expanded="' + isOpen('bench', id) + '">Work at the bench</button>' : '') +
          (canSkip(r) ? '<button type="button" class="btn ' + (steps ? 'btn-secondary' : 'btn-primary') + ' btn-sm" data-act="plain" data-id="' + esc(id) + '">' + (p.draws ? (steps ? 'Just draw' : 'Draw a card') : (steps ? 'Just roll' : 'Roll')) + '</button>' : '') +
          menuBtn(id, isOpen('menu', id));
      } else acts = '<span class="crp-why">Next roll at the next respite</span>' + menuBtn(id, isOpen('menu', id));
      if (isOpen('menu', id)) acts += '<div class="crp-menu" role="menu"><button type="button" role="menuitem" class="is-bad" data-act="askcancel" data-id="' + esc(id) + '">Cancel the project</button></div>';
      var h = '<li data-p="' + esc(id) + '"><div class="crp-row is-pr"><div class="crp-nm"><b>' + esc(p.name) + '</b><span class="cra-fine">' + esc([p.kind, p.roll].filter(Boolean).join(' · ')) + '</span></div>' +
        progress(p.points, p.goal, '', p.name) + '<div class="crp-acts">' + acts + '</div></div>';
      if (isOpen('bench', id) && r) h += benchFold(p, r);
      if (isOpen('result', id) && last) h += resultFold(p);
      if (isOpen('confirm', id)) h += '<div class="crp-confirm"><p>Cancel ' + esc(p.name) + '? What it took stays spent. The Director can give things back with <b>Give an item</b>.</p>' +
        '<button type="button" class="btn btn-secondary btn-sm" data-act="close" data-id="' + esc(id) + '">Keep it</button><button type="button" class="btn btn-danger btn-sm" data-act="cancel" data-id="' + esc(id) + '">Cancel the project</button></div>';
      return h + '</li>';
    }

    function recipeRow(r) {
      var why = blockers(r, D.pack, hero()), on = isOpen('start', r.id);
      var mats = r.needs.map(function (m) { return m.qty + ' × ' + m.name; }).concat(r.cost ? [costText(r, D.pack)] : []).join(' · ');
      var brk = r.salvage && r.salvage.length && r.makesId && held(D.pack, r.makesId) > 0;
      var h = '<li data-r="' + esc(r.id) + '"><div class="crp-row"><div class="crp-nm"><b>' + esc(r.name) + '</b><span class="cra-fine">' + esc(r.kind + ' · goal ' + r.goal + ' · ' + r.roll) + '</span></div>' +
        '<div class="cra-fine">' + esc(mats || 'No materials') + '</div><div class="crp-acts">' + (why.length ? '<span class="crp-why is-block">' + esc(why[0]) + '</span>' : '') +
        (brk ? '<button type="button" class="btn btn-secondary btn-sm" data-act="brk" data-id="' + esc(r.id) + '" aria-expanded="' + isOpen('break', r.id) + '">Break one down</button>' : '') +
        '<button type="button" class="btn btn-secondary btn-sm" data-act="start" data-id="' + esc(r.id) + '" aria-expanded="' + on + '"' + (why.length ? ' disabled' : '') + '>Start</button></div></div>';
      if (on && !why.length) h += startFold(r);
      if (brk && isOpen('break', r.id)) h += U.breakFold(r, hero(), U.breakable(D.pack, r.makesId, keptOf, keptName), copy, busy);
      if (broke && isOpen('broke', r.id)) h += U.brokeFold(broke, hero(), r.id, play);
      return h + '</li>';
    }

    /* The party's projects this hero may help with, and a hand's roll. */
    function helpRow(hv) {
      var id = hv.project.id, h = U.helpRow(hv, hero(), isOpen('help', id) ? 'help' : '', busy, progress);
      if (isOpen('helped', id) && last) h += play ? U.playing('Helping ' + hv.project.hero) : resultFold(last.project, hv.project.hero);
      return h + '</li>';
    }

    /* The item a material line takes: its own, or the one picked in its place. */
    function lineItem(m, i) { return (m.itemId && !(m.sub && pick[i])) ? m.itemId : pick[i]; }
    /* How many remembered copies line i already asks for, besides copy id. */
    function asked(i, but) {
      var n = 0, u = use[i] || {};
      Object.keys(u).forEach(function (id) { if (id !== String(but)) n += u[id]; });
      return n;
    }
    /* Under a material line, a stepper for each remembered kind of it in
       the pack; plain ones fill the rest. */
    function keptRows(m, i) {
      var id = lineItem(m, i), ks = id ? keptOf(D.pack, id) : [];
      if (!ks.length) { delete use[i]; return ''; }
      var u = use[i] = use[i] || {}, plain = Math.max(0, m.qty - asked(i, ''));
      return ks.map(function (k) {
        var n = u[k.id] || 0, max = Math.min(k.qty, m.qty - asked(i, k.id)), key = i + ':' + k.id;
        return '<li class="crp-kept"><span class="crp-k">' + esc(keptName(k)) + '<small>' + k.qty + ' held' + (k.by ? ' · ' + (k.how === 'harvested' ? 'harvested' : 'made') + ' by ' + esc(k.by) : '') + '</small></span>' +
          '<span class="crp-v crp-kstep"><button type="button" class="btn btn-secondary btn-sm" data-act="kless" data-id="' + key + '" aria-label="One fewer ' + esc(keptName(k)) + '"' + (n <= 0 ? ' disabled' : '') + '>−</button>' +
          '<span aria-live="polite">' + n + '</span>' +
          '<button type="button" class="btn btn-secondary btn-sm" data-act="kmore" data-id="' + key + '" aria-label="One more ' + esc(keptName(k)) + '"' + (n >= max ? ' disabled' : '') + '>+</button></span></li>';
      }).join('') + '<li class="crp-kept"><span class="crp-k">Plain<small>the rest of the ' + m.qty + ' are plain ones, which go first</small></span><span class="crp-v">' + plain + '</span></li>';
    }
    function step(key, d) {
      var at = key.indexOf(':'), i = key.slice(0, at), id = key.slice(at + 1), r = recipe(open && open.id);
      if (!r) return;
      var m = r.needs[i], k = keptOf(D.pack, lineItem(m, i)).filter(function (x) { return String(x.id) === id; })[0];
      if (!k) return;
      var u = use[i] = use[i] || {}, n = (u[id] || 0) + d;
      u[id] = Math.max(0, Math.min(n, k.qty, m.qty - asked(i, id)));
      render();
      focus('[data-act="' + (d > 0 ? 'kmore' : 'kless') + '"][data-id="' + key + '"]');
    }

    function startFold(r) {
      var who = esc(hero()), lines = r.needs.map(function (m, i) { return line(m, i) + keptRows(m, i); }).join('');
      function line(m, i) {
        if (m.itemId && m.sub) {
          var real = held(D.pack, m.itemId) >= reserved(r, m.itemId), subs = standIns(D.pack, r, m);
          if (pick[i] == null || (pick[i] && !subs.some(function (o) { return o.id === pick[i]; })) || (!pick[i] && !real)) pick[i] = real ? '' : subs[0] && subs[0].id;
          return '<li><span class="crp-k">' + m.qty + ' × ' + esc(m.name) + '<small><label for="crk-pick-' + i + '">Or something in its place, ' + esc(SUB_COST[m.sub.costs] || '') + '</label></small></span><span class="crp-v">' +
            '<select class="cra-in cra-sm" id="crk-pick-' + i + '" data-pick="' + i + '">' + (real ? '<option value=""' + (!pick[i] ? ' selected' : '') + '>' + esc(m.name) + ' (' + held(D.pack, m.itemId) + ')</option>' : '') +
            subs.map(function (o) { return '<option value="' + esc(o.id) + '"' + (o.id === pick[i] ? ' selected' : '') + '>' + esc(o.name) + ' (' + o.qty + '), in its place</option>'; }).join('') + '</select></span></li>';
        }
        if (m.itemId) return '<li><span class="crp-k">' + m.qty + ' × ' + esc(m.name) + '<small>from ' + who + '’s pack, which has ' + held(D.pack, m.itemId) + '</small></span><span class="crp-v is-ok">' + ICON.check + '</span></li>';
        var opts = tagged(D.pack, r, m.tag);
        if (!pick[i] || !opts.some(function (o) { return o.id === pick[i]; })) pick[i] = opts[0] && opts[0].id;
        return '<li><span class="crp-k">' + m.qty + ' ' + esc(m.name) + '<small><label for="crk-pick-' + i + '">Pick which one from ' + who + '’s pack</label></small></span><span class="crp-v">' +
          '<select class="cra-in cra-sm" id="crk-pick-' + i + '" data-pick="' + i + '">' + opts.map(function (o) {
            return '<option value="' + esc(o.id) + '"' + (o.id === pick[i] ? ' selected' : '') + '>' + esc(o.name) + ' (' + o.qty + ')</option>';
          }).join('') + '</select></span></li>';
      }
      if (r.enchant && r.needs[r.enchant.line]) lines += '<li><span class="crp-k">Enchanting<small>The ' + esc(r.needs[r.enchant.line].name) + ' comes back as itself, with what it remembers, plus ' +
        esc(r.enchant.name) + '. Cancelling the project gives it back as it was.</small></span><span class="crp-v">' + ICON.check + '</span></li>';
      var pk = D.pack.payKind;
      if (r.cost && pk === 'wealth') lines += '<li><span class="crp-k">Cost<small>Wealth is a threshold, as at a shop, so nothing is spent</small></span><span class="crp-v">Wealth ' + num(r.charge) + ' <span class="is-ok">· ' + who + ' has ' + num(D.pack.have) + '</span></span></li>';
      else if (r.cost) lines += '<li><span class="crp-k">Cost<small>' + who + ' has ' + num(D.pack.have) + ' ' + esc(unit(r, D.pack)) + ', so ' + num(D.pack.have - r.charge) + ' ' + esc(unit(r, D.pack)) + ' will be left</small></span><span class="crp-v">' + esc(L.money(r.cost)) + '</span></li>';
      lines += '<li><span class="crp-k">The project<small>One roll at each respite. The first comes with the next respite.</small></span><span class="crp-v">Goal ' + r.goal + ' · ' + esc(r.roll) + (r.statValue != null ? ' (' + r.statValue + ')' : '') + '</span></li>';
      var coins = r.cost && pk && pk !== 'wealth';
      return '<div class="crp-fold"><h4>Start ' + esc(r.name) + '</h4><ul class="crp-lines">' + lines + '</ul>' +
        '<div class="crp-foot"><p class="cra-fine">The materials' + (coins ? ' and the coins' : '') + ' leave ' + who + '’s pack now and show in the Armory’s history.</p>' +
        '<button type="button" class="btn btn-secondary btn-sm" data-act="close" data-id="' + esc(r.id) + '">Not now</button>' +
        '<button type="button" class="btn btn-primary btn-sm" data-act="begin" data-id="' + esc(r.id) + '"' + (busy ? ' disabled' : '') + '>Start the project</button></div></div>';
    }

    function benchFold(p, r) {
      var b = bench(r.bench), E = D.edge, B = D.bane;
      return '<div class="crp-fold"><h4>' + esc(p.name) + (b ? ' at ' + esc(b.name) : ' at the bench') + '</h4>' +
        '<div class="crp-bench" data-bench></div>' +
        '<p class="crp-look"><button type="button" class="cra-link" data-act="skin" data-id="' + esc(p.id) + '">' + (skinNow() === 'journal' ? 'Switch to the desk' : 'Switch to the journal') + '</button></p>' +
        '<div class="crp-foot"><p class="cra-fine">Clean work earns an edge (' + signed(E) + '). ' +
        (D.settings.bane ? 'Botched work gives a bane (' + signed(B) + ').' : 'Botched work makes a plain roll, because banes are off.') +
        ' Putting the bench away keeps the roll for later.</p>' +
        '<button type="button" class="btn btn-secondary btn-sm" data-act="close" data-id="' + esc(p.id) + '">Put it away</button></div></div>';
    }

    /* What the made item carries into the pack: the maker's mark and when it
       goes off, and its enchantments. Fine, marks and quirks are already in
       what befell. */
    function carries(k) {
      if (!k) return '';
      var rows = [];
      if (k.enchants && k.enchants.length) rows.push(['Enchanted', k.enchants.join(', ')]);
      if (k.how === 'made' && k.by) rows.push(['Maker’s mark', 'Made by ' + k.by + (k.on ? ', ' + k.on : '')]);
      if (k.offOn) rows.push(['Goes off', 'On ' + k.offOn + (k.becomes ? '. Then it becomes ' + k.becomes + '.' : '.')]);
      if (!rows.length) return '';
      return '<ul class="crp-lines crp-carries">' + rows.map(function (r) { return '<li><span class="crp-k">' + esc(r[0]) + '</span><span class="crp-v">' + esc(r[1]) + '</span></li>'; }).join('') + '</ul>';
    }

    /* The made copy's own picture when it has one, drawn from what went
       into it; the tick otherwise. The words beside it name the item. */
    function madeIcon(item) {
      if (item && item.look && window.CraftResults) {
        try { return window.CraftResults.svg(item.look, 44, {cls: 'crp-look'}); } catch (e) { /* the tick stands in */ }
      }
      return ICON.check;
    }
    function resultFold(p, who) {
      who = who || hero();
      var R = last, rows = T.terms(R), h = '<div class="crp-fold" aria-live="polite"><h4>Project roll: ' + esc(p.name) + '</h4>' +
        (lookEl ? '<div data-look></div>' : '') + '<div class="crp-result">' +
        (R.dice.length ? '<div class="crp-dice" aria-label="The dice show ' + esc(R.dice.join(' and ')) + '">' + R.dice.map(function (d) { return '<span class="crp-die">' + d + '</span>'; }).join('') + '</div>' : drawnCard(R.card)) +
        '<ul class="crp-terms">' + rows.map(function (t) { return '<li><span>' + esc(t.text) + '</span><span>' + esc(t.n) + '</span></li>'; }).join('') +
        '<li class="is-tot"><span>Project points</span><span>' + signed(R.total) + '</span></li></ul>' +
        '<div class="crp-outcome">' + progress(R.to, p.goal, R.from + ' → ' + R.to, p.name);
      if (R.look && R.look.words) h += '<p class="crp-said">“' + esc(R.look.words) + '”</p>';
      h += befell(R, p.name, who);
      if (R.finished && R.made) h += '<div class="crp-made">' + madeIcon(R.item) + '<span>' + esc(p.name) + ' is made. ' + esc(R.made) + ' is in ' + esc(who) + '’s pack.</span></div>';
      if (R.finished && R.made) h += carries(R.item);
      else if (R.finished) h += '<div class="crp-made is-warn"><span>' + esc(p.name) + ' is made.</span></div>';
      else if (!R.lost) h += '<p class="cra-fine">' + (p.goal - R.to) + ' more to go. ' + (p.rollsReady > 0 ? 'You have another roll ready.' : 'The next roll comes with the next respite.') + '</p>';
      return h + '</div></div><div class="crp-foot"><p class="cra-fine">' + esc(R.notes.join(' ')) + '</p>' +
        '<button type="button" class="btn btn-secondary btn-sm" data-act="close" data-id="' + esc(p.id) + '">Done</button></div></div>';
    }

    /* ---------- The spoils tray ---------- */

    function spoilActs(l) {
      if (got && isOpen('harvest', String(l.id))) return '<span class="crp-pill is-ok">Harvested</span>';
      if (got && isOpen('study', String(l.id))) return '<span class="crp-pill ' + (got.known ? 'is-ok">Identified' : got.lost ? 'is-warn">Lost' : 'is-warn">Not yet') + '</span>';
      if (l.locked) {
        var wait = l.study && l.study.wait;
        return '<button type="button" class="btn btn-primary btn-sm" data-act="study" data-id="' + l.id + '"' + (busy || wait ? ' disabled' : '') + (wait ? ' aria-describedby="crk-why-' + l.id + '"' : '') +
          ' aria-label="' + esc('Study ' + l.name + ' with ' + hero()) + '">Study it</button>' + (wait ? '<span class="crp-why" id="crk-why-' + l.id + '">' + esc(wait) + '</span>' : '');
      }
      var harvest = l.mode === 'harvest';
      return '<button type="button" class="btn ' + (harvest ? 'btn-primary' : 'btn-secondary') + ' btn-sm" data-act="take" data-id="' + l.id + '"' + (busy ? ' disabled' : '') +
        ' aria-label="' + esc((harvest ? 'Harvest ' : 'Take ') + l.name + ' for ' + hero()) + '">' + (harvest ? 'Harvest' : 'Take') + '</button>';
    }

    function harvestFold(l) {
      if (got && isOpen('study', String(l.id))) return T.studied(got, l.id);
      return got && isOpen('harvest', String(l.id)) ? T.result(got, l.id, 'Harvest: ' + got.item) : '';
    }

    function spoils() {
      if (!D.spoils || !D.spoils.length) return '';
      return '<p class="cra-fine">Spoils from the party’s fights wait here until someone takes them. Take a thing as it is, or harvest it with a test that adds a characteristic from ' +
        esc(hero()) + '’s sheet: the better the roll, the more ' + esc(hero()) + ' gets.' + (T.locked(D.spoils) ? ' Something unidentified has to be studied first, with a test of its own.' : '') +
        '</p><h4 class="crp-sub">Spoils to take</h4><div class="crs-tray">' +
        D.spoils.map(function (sp) {
          return T.card(sp, {acts: spoilActs, fold: harvestFold, hit: function (l) { return got && isOpen('harvest', String(l.id)) ? got.tier || 0 : (isOpen('study', String(l.id)) && typeof got.tier === 'number' ? got.tier : -1); }});
        }).join('') + '</div>';
    }

    /* One project's turn: its bench or its result, and no list around it. */
    function renderOnly() {
      var p = project(only), h = '';
      if (isOpen('bench', only) && p && recipe(p.recipeId)) h = benchFold(p, recipe(p.recipeId));
      else if (isOpen('result', only) && last) h = resultFold(p || last.project);
      else if (!busy) h = '<div class="crp-fold"><p role="status">' + esc(said || 'This roll isn’t ready any more.') + '</p><div class="crp-foot"><button type="button" class="btn btn-secondary btn-sm" data-act="close" data-id="' + esc(only) + '">Close</button></div></div>';
      el.innerHTML = '<div class="cra crp crp-only">' + h + '<div class="cra-toast" role="status" hidden></div></div>';
      if (said && open) showToast();
      if (isOpen('bench', only)) mountBench(only);
      seatLook();
      seatCard();
    }
    function render() {
      unmountBench();
      if (only) return renderOnly();
      var ready = 0, waiting = T.count(D.spoils), unknown = T.locked(D.spoils);
      D.projects.forEach(function (p) { if (p.status === 'active' && !p.waits) ready += p.rollsReady; });
      var h = '<div class="cra crp"><div class="crp-head"><h3 class="cb-head"><i class="fa-solid fa-flask" aria-hidden="true"></i> Projects</h3>' +
        (waiting ? '<span class="crp-pill">' + waiting + ' to take</span>' : '') + (unknown ? '<span class="crp-pill is-warn">' + unknown + ' to study</span>' : '') +
        (ready ? '<span class="crp-pill is-ok">' + plural(ready, 'roll', 'rolls') + ' ready</span>' : '') + '</div>' + spoils() +
        '<p class="cra-fine">Each project gets one roll for every respite the Director logs.' + (D.today ? ' Today is ' + esc(D.today) + '.' : '') + '</p>' +
        '<h4 class="crp-sub">In progress</h4><ul class="crp-rows">' +
        (D.projects.length ? D.projects.map(projectRow).join('') : '<li class="crp-empty">No projects yet. Start one from a recipe below.</li>') + '</ul>' +
        (D.try ? '<h4 class="crp-sub">Try something new</h4>' + (tried ? U.triedFold(tried, hero(), play) : U.tryFold(D, tpicks, busy)) : '') +
        (D.party && D.party.length ? '<h4 class="crp-sub">The party’s projects</h4><ul class="crp-rows">' + D.party.map(helpRow).join('') + '</ul>' : '') +
        '<h4 class="crp-sub">Recipes ' + esc(hero()) + ' knows</h4><ul class="crp-rows">' +
        (D.recipes.length ? D.recipes.map(recipeRow).join('') : '<li class="crp-empty">' + esc(hero()) + ' knows no recipes yet. The Director teaches them in the Crafting app.</li>') + '</ul>' +
        '<div class="cra-toast" role="status" hidden></div></div>';
      el.innerHTML = h;
      showToast();
      if (open && open.kind === 'bench') mountBench(open.id);
      if (play && moment) mountMoment();
      seatLook();
      seatCard();
    }
    /* A card still turning over survives a re-render (the pack reloads right
       after a roll), so the turn is never cut off. */
    function seatCard() { seat(el, turning); }
    /* A roll's dressed moment (the server sends only the one that
       happened) plays over the result. It survives re-renders by moving to
       the new result; once the result is gone, so is it. */
    function seatLook() {
      if (!lookEl) return;
      var slot = el.querySelector('[data-look]');
      if (!slot) { dropLook(); return; }
      slot.appendChild(lookEl);
      if (!lookEl._mounted) { lookEl._mounted = true; Chronicle.mountWidget(lookEl); }
    }
    function dropLook() {
      if (!lookEl) return;
      if (lookEl._mounted && Chronicle.destroyWidget) Chronicle.destroyWidget(lookEl);
      lookEl.remove(); lookEl = null;
    }
    function lookFor(res, r) {
      var l = res.look;
      if (!l || !l.spots || !Object.keys(l.spots).length || still()) return null;
      var n = document.createElement('div');
      n.setAttribute('data-widget', 'craft_moment_look');
      n._look = {spots: l.spots, words: l.words || '', makes: !!(res.finished && res.made), liquid: r && r.colors && r.colors.final};
      return n;
    }

    function load(keep) {
      return api('GET', '/characters/' + encodeURIComponent(eid)).then(function (got) {
        if (dead) return;
        var shown = keep && open && open.kind === 'result' && last && !got.projects.some(function (p) { return p.id === last.project.id; });
        if (shown) {
          var at = 0;
          D.projects.forEach(function (p, i) { if (p.id === last.project.id) at = i; });
          got.projects.splice(Math.min(at, got.projects.length), 0, last.project);
        }
        D = got;
        if (!keep) open = null;
        if (!only || open) render();
        // The bench box above this block shows the same projects.
        el.dispatchEvent(new CustomEvent('crafting:loaded', {bubbles: true, detail: {character: D}}));
      });
    }
    function fail(err) {
      if (dead) return;
      el.innerHTML = '<div class="cra-empty cra-bad" role="alert">Projects couldn’t load: ' + esc(err.message || 'something went wrong') +
        '. <button type="button" class="cra-link" data-retry>Try again</button></div>';
      el.querySelector('[data-retry]').addEventListener('click', function () { load().catch(fail); });
    }

    /* A player's switch is kept in this browser per campaign (pickSkin);
       where storage is blocked it holds until the page closes. */
    var LOOK_KEY = 'chronicle.crafting.look.' + cid;
    function skinNow() {
      var v = '';
      try { v = window.localStorage.getItem(LOOK_KEY) || ''; } catch (e) { v = ''; }
      return pickSkin(v || skinPick, !!(window.matchMedia && matchMedia('(max-width: 640px)').matches), D.settings.skin);
    }
    function switchSkin(pid) {
      var to = skinNow() === 'journal' ? 'desk' : 'journal';
      try { window.localStorage.setItem(LOOK_KEY, to); } catch (e) { /* not kept; it still switches for now */ }
      skinPick = to;
      render();
      focus('[data-act="skin"][data-id="' + pid + '"]');
    }
    function unmountBench() {
      if (!benchEl) return;
      if (Chronicle.destroyWidget) Chronicle.destroyWidget(benchEl);
      benchEl.remove(); benchEl = null;
    }
    /* The campaign's bench of the recipe's kind, as the Director arranged it
       for the campaign's look, playing this one recipe. When the steps are
       done it hands back how they went and the server makes the roll. */
    function mountBench(pid) {
      var p = project(pid), r = p && recipe(p.recipeId), box = el.querySelector('[data-bench]');
      if (!p || !r || !box || !window.Chronicle.mountWidget) return;
      var b = bench(r.bench), skin = skinNow(), data = L.benchRecipe(r, hero(), p.points);
      benchEl = document.createElement('div');
      benchEl.setAttribute('data-widget', 'craft_bench');
      benchEl.setAttribute('data-skin', skin);
      if (D.calendarId) { benchEl.setAttribute('data-campaign-id', cid); benchEl.setAttribute('data-calendar-id', D.calendarId); }
      benchEl.innerHTML = '<p class="cra-fine" role="status">Loading the bench…</p>';
      benchEl._craftApp = {state: b && b[skin] && typeof b[skin] === 'object' ? b[skin] : null, recipes: {work: data.recipe}, items: data.items, recipe: 'work',
        settings: {difficulty: D.settings.difficulty, bane: D.settings.bane, skip: false},
        onWorked: function (work) { roll(pid, work, b ? b.id : ''); }};
      box.appendChild(benchEl);
      Chronicle.mountWidget(benchEl);
      if (atWork !== pid) { atWork = pid; sayWorking(pid, true); }
      watchBench(benchEl, function () { unmountBench(); mountBench(pid); });
    }

    /* Tells the Director's screen who is at the bench. It is only a glance,
       so a miss is never shown or tried again. */
    function sayWorking(pid, on) {
      api('PUT', '/projects/' + encodeURIComponent(pid) + '/working', {on: on}).catch(function () {});
    }
    function leaveBench() {
      if (atWork) { sayWorking(atWork, false); atWork = ''; }
    }

    /* Motion at the bench: off under Calm, Off or reduced motion, where the
       panel is all there is. The bench's own scripts load when it mounts,
       so a page that has not opened a bench yet still plays the moment. */
    function still() {
      var h = document.documentElement, m = h.getAttribute('data-motion');
      return !window.Chronicle.mountWidget || m === 'off' || m === 'calm' ||
        h.getAttribute('data-view-motion') === 'calm' || h.hasAttribute('data-cz-reduce') ||
        !!(window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)').matches);
    }
    function tint(id) {
      var c = '';
      (D.pack.items || []).forEach(function (it) { if (it.itemId === id && it.picture && it.picture.tint) c = it.picture.tint; });
      return c;
    }
    /* Plays a moment at the campaign's bench (m: CraftMoments.play's
       options, the book's recipe, and the panel to show when it ends). */
    function playMoment(m) {
      moment = m;
      play = !still();
    }
    function mountMoment() {
      var box = el.querySelector('[data-moment]'), m = moment;
      if (!box || !m) return;
      var b = (m.kind && bench(m.kind)) || D.benches[0] || null, skin = skinNow();
      benchEl = document.createElement('div');
      benchEl.setAttribute('data-widget', 'craft_bench');
      benchEl.setAttribute('data-skin', skin);
      if (D.calendarId) { benchEl.setAttribute('data-campaign-id', cid); benchEl.setAttribute('data-calendar-id', D.calendarId); }
      benchEl._craftApp = {state: b && b[skin] && typeof b[skin] === 'object' ? b[skin] : null, recipes: {m: m.book}, items: {}, recipe: 'm',
        settings: {difficulty: D.settings.difficulty, bane: D.settings.bane, skip: false},
        moment: Object.assign({}, m.cue, {done: function () { if (!dead && play && moment === m) momentDone(box); }})};
      box.appendChild(benchEl);
      Chronicle.mountWidget(benchEl);
      // A bench whose scripts never arrive must not hold the result back.
      clearTimeout(momentT);
      momentT = setTimeout(function () { if (!dead && play && moment === m) momentDone(box); }, 20000);
    }
    /* The moment ended: the panel comes in under the bench, which stays
       until Done. */
    function momentDone(box) {
      var m = moment, fold = box.closest('.crp-fold');
      play = false;
      clearTimeout(momentT);
      if (!fold) return render();
      var tmp = document.createElement('div');
      tmp.innerHTML = m.panel();
      var src = tmp.firstElementChild;
      if (src) Array.prototype.slice.call(src.children, 1).forEach(function (c) { fold.appendChild(c); });
      if (m.after) m.after();
    }

    /* The server's dice, thrown on screen (CraftingTray.throwDice). */
    function throwDice(res, name, said) {
      if (res && res.card) {
        turning = el.querySelector('.crp-drawn');
        T.throwCard(el.querySelector('.crp-result')).then(function () {
          res.card.turned = true;
          turning = null;
          Array.prototype.forEach.call(el.querySelectorAll('.crp-result .crp-terms, .crp-result .crp-outcome'), function (x) { x.style.visibility = ''; });
        });
        return;
      }
      T.throwDice(el.querySelector('.crp-result'), res, name, said);
    }

    function focus(sel) { setTimeout(function () { var f = el.querySelector(sel); if (f) f.focus(); }, 0); }

    function roll(pid, work, benchId) {
      var p = project(pid);
      if (!p || busy) return;
      busy = true;
      holdButtons(pid, true);
      api('POST', '/projects/' + encodeURIComponent(pid) + '/roll', {work: work, bench: benchId || '', version: p.version}).then(function (res) {
        busy = false;
        if (dead) return;
        last = res;
        atWork = ''; // the roll itself says the work is done
        D.projects = D.projects.map(function (x) { return x.id === pid ? res.project : x; });
        open = {kind: 'result', id: pid};
        dropLook();
        lookEl = lookFor(res, recipe(p.recipeId));
        render();
        if (only) el.dispatchEvent(new CustomEvent('crafting:turn-rolled', {bubbles: true}));
        throwDice(res, p.name);
        focus('[data-p="' + pid + '"] [data-act="close"]');
        // A finished project changed the pack, and a roll can change what waits.
        load(true).catch(function () {});
      }, function (err) {
        busy = false;
        if (dead) return;
        holdButtons(pid, false);
        toast(err.message);
        // A turn that can't be rolled says why in the block's place.
        if (only && (err.status === 409 || !benchEl)) { open = null; render(); return; }
        // A held roll or a stale project: show where things stand now.
        if (err.status === 409) load().catch(fail);
        else if (benchEl && benchEl._crb && benchEl._crb.retry) benchEl._crb.retry();
      });
    }

    /* Takes a spoil for this hero; a harvest shows its test where the line
       was until Done, then the tray reloads. */
    function take(lid) {
      if (busy) return;
      busy = true;
      render();
      api('POST', '/spoil-lines/' + encodeURIComponent(lid) + '/take', {characterId: eid}).then(function (res) {
        busy = false;
        if (dead) return;
        if (!res.dice || !res.dice.length) {
          return load().then(function () { toast(res.got === 'nothing' ? 'That paid nothing.' : res.got + ' went to ' + res.hero + '’s pack.'); });
        }
        got = res;
        open = {kind: 'harvest', id: String(lid)};
        render();
        throwDice(res, 'Harvest: ' + res.item, 'a test of ' + res.total);
        focus('[data-act="sdone"]');
      }, function (err) {
        busy = false;
        if (dead) return;
        toast(err.message);
        load().catch(fail);
      });
    }

    /* Studies a find for this hero. The result unfolds under the line until
       Done; a landed study names the item for everyone, a one chance miss
       takes it out of the tray. */
    function study(lid) {
      if (busy) return;
      busy = true;
      render();
      api('POST', '/spoil-lines/' + encodeURIComponent(lid) + '/study', {characterId: eid}).then(function (res) {
        busy = false;
        if (dead) return;
        got = res;
        open = {kind: 'study', id: String(lid)};
        render();
        throwDice(res, 'Study', 'a test of ' + res.total);
        focus('[data-act="sdone"]');
      }, function (err) {
        busy = false;
        if (dead) return;
        toast(err.message);
        load().catch(fail);
      });
    }

    function begin(rid) {
      var r = recipe(rid);
      if (!r || busy) return;
      var picks = {};
      r.needs.forEach(function (m, i) { if ((!m.itemId || m.sub) && pick[i]) picks[i] = pick[i]; });
      var chosen = {};
      Object.keys(use).forEach(function (i) {
        var list = Object.keys(use[i]).filter(function (id) { return use[i][id] > 0; }).map(function (id) { return {id: Number(id), n: use[i][id]}; });
        if (list.length) chosen[i] = list;
      });
      busy = true;
      render();
      api('POST', '/characters/' + encodeURIComponent(eid) + '/projects', {recipeId: rid, picks: picks, use: chosen}).then(function (pv) {
        busy = false;
        return load().then(function () {
          toast(r.name + ' started. ' + (pv.took ? pv.took + ' left ' + hero() + '’s pack.' : '') + (r.cost && D.pack.payKind === 'wealth' ? ' Wealth is never spent.' : ''));
        });
      }, function (err) { busy = false; render(); toast(err.message); });
    }

    /* A try: what goes in goes to the server, which says what came of it. */
    function experiment() {
      var items = Object.keys(tpicks).map(function (id) { return {itemId: id, qty: tpicks[id]}; });
      if (!items.length || busy) return;
      var put = items.map(function (x) { var it = (D.pack.items || []).filter(function (p) { return p.itemId === x.itemId; })[0]; return x.qty + ' ' + (it ? it.name : ''); });
      busy = true;
      render();
      api('POST', '/characters/' + encodeURIComponent(eid) + '/experiment', {items: items}).then(function (res) {
        busy = false;
        if (dead) return;
        tried = res;
        var cols = items.map(function (x) { return tint(x.itemId); }).filter(Boolean);
        playMoment({cue: {kind: res.outcome, colors: cols.slice(0, 2), first: 'Experimenting: ' + hero() + ' puts in ' + put.join(' and '),
          last: U.triedWords(res, hero()), buttons: res.outcome === 'found' ? [{label: 'Start it', primary: true, fn: function () { startFound(res.recipeId); }}] : []},
          book: {name: 'An experiment', kind: 'Experiment', who: hero(), steps: [], noProject: true},
          panel: function () { return U.triedFold(res, hero(), false); }, after: function () { focus('[data-act="tdone"]'); }});
        render();
        if (!play) focus('[data-act="tdone"]');
      }, function (err) {
        busy = false;
        if (dead) return;
        toast(err.message);
        if (err.status === 409) load().catch(fail);
        else render();
      });
    }
    function startFound(rid) {
      tried = null; tpicks = {}; play = false; moment = null;
      load().then(function () {
        if (!recipe(rid)) return;
        open = {kind: 'start', id: rid}; pick = {}; use = {};
        render(); focus('[data-act="begin"]');
      }).catch(fail);
    }

    /* Breaks one made item down; what it gives back goes to the pack. */
    function breakDown(rid) {
      var r = recipe(rid);
      if (!r || busy) return;
      busy = true;
      render();
      api('POST', '/characters/' + encodeURIComponent(eid) + '/break-down', {recipeId: rid, copy: Number(copy) || 0}).then(function (res) {
        busy = false;
        if (dead) return;
        broke = res;
        open = {kind: 'broke', id: rid};
        var opt = U.breakable(D.pack, r.makesId, keptOf, keptName).options.filter(function (o) { return String(o.id) === String(copy); })[0];
        playMoment({kind: r.bench, cue: {kind: 'breakdown', colors: [tint(r.makesId), tint((r.needs[0] || {}).itemId)].filter(Boolean),
          first: 'Breaking down ' + res.item + (opt && opt.id ? ', ' + opt.name.charAt(0).toLowerCase() + opt.name.slice(1) : ''), last: U.brokeWords(res, hero())},
          book: {name: 'Breaking down ' + res.item, kind: r.kind, who: hero(), steps: [], noProject: true},
          panel: function () { return U.brokeFold(res, hero(), rid, false); }, after: function () { focus('[data-act="bdone"]'); }});
        render();
        if (!play) focus('[data-act="bdone"]');
      }, function (err) {
        busy = false;
        if (dead) return;
        toast(err.message);
        load().catch(fail);
      });
    }

    /* One extra roll on a party member's project, with this hero's sheet. */
    function help(pid) {
      var hv = (D.party || []).filter(function (x) { return x.project.id === pid; })[0];
      if (!hv || busy) return;
      var p = hv.project;
      busy = true;
      render();
      api('POST', '/projects/' + encodeURIComponent(pid) + '/help', {characterId: eid, version: p.version}).then(function (res) {
        busy = false;
        if (dead) return;
        last = res;
        hv.project = res.project; hv.helped = true;
        open = {kind: 'helped', id: pid};
        var r = recipe(p.recipeId);
        playMoment({kind: r && r.bench, cue: {kind: 'help', finished: res.finished, colors: [r && r.colors && r.colors.final].filter(Boolean),
          first: hero() + ' lends a hand: one extra roll on ' + p.hero + '’s ' + p.name,
          last: hero() + '’s roll: ' + res.total + (res.total === 1 ? ' point. ' : ' points. ') + p.hero + '’s project: ' + res.to + ' of ' + p.goal + (res.finished ? ', made.' : '.')},
          book: {name: p.name, kind: p.kind, who: p.hero, stat: String(p.roll || '').split(' + ')[1] || '', goal: p.goal, start: res.from, steps: []},
          panel: function () { return resultFold(res.project, p.hero); },
          after: function () { throwDice(res, p.name); focus('[data-hp="' + pid + '"] [data-act="close"]'); }});
        render();
        if (!play) { throwDice(res, p.name); focus('[data-hp="' + pid + '"] [data-act="close"]'); }
      }, function (err) {
        busy = false;
        if (dead) return;
        toast(err.message);
        load().catch(fail);
      });
    }

    function cancel(pid) {
      var p = project(pid);
      if (!p || busy) return;
      busy = true;
      holdButtons(pid, true);
      api('DELETE', '/projects/' + encodeURIComponent(pid)).then(function () {
        busy = false;
        return load().then(function () { toast(p.name + ' was cancelled. What it took stays spent.'); });
      }, function (err) { busy = false; holdButtons(pid, false); toast(err.message); load().catch(fail); });
    }

    function close(id) {
      var p = project(id);
      leaveBench();
      if (only) { el.dispatchEvent(new CustomEvent('crafting:turn-over', {bubbles: true, detail: {rolled: !!last}})); return; }
      if (p && p.status !== 'active') D.projects = D.projects.filter(function (x) { return x !== p; });
      open = null; render();
      focus('[data-id="' + id + '"][data-act]');
    }

    function onClick(e) {
      var b = e.target.closest('[data-act]');
      if (!b || !el.contains(b) || b.closest('[data-bench]') || !D) return;
      var act = b.getAttribute('data-act'), id = b.getAttribute('data-id');
      switch (act) {
        case 'menu': open = isOpen('menu', id) ? null : {kind: 'menu', id: id}; render(); focus('.crp-menu button'); break;
        case 'start': open = isOpen('start', id) ? null : {kind: 'start', id: id}; pick = {}; use = {}; render(); focus('[data-act="begin"]'); break;
        case 'begin': begin(id); break;
        case 'kmore': step(id, 1); break;
        case 'kless': step(id, -1); break;
        case 'bench':
          if (!only && narrow()) {
            sheet = openSheet({campaignId: cid, entityId: eid, projectId: id, name: (project(id) || {}).name, from: b, done: function () { sheet = null; if (!dead) load().catch(fail); }});
            break;
          }
          if (isOpen('bench', id)) { open = null; leaveBench(); } else open = {kind: 'bench', id: id};
          render(); break;
        case 'skin': switchSkin(id); break;
        case 'plain': roll(id, 'skipped', ''); break;
        case 'close':
          if (open && open.kind === 'helped') { open = null; last = null; play = false; moment = null; load().catch(fail); break; }
          close(id); break;
        case 'askcancel': open = {kind: 'confirm', id: id}; render(); focus('[data-act="cancel"]'); break;
        case 'cancel': open = null; cancel(id); break;
        case 'take': take(id); break;
        case 'study': study(id); break;
        case 'sdone': open = null; got = null; load().catch(fail); break;
        case 'tpick': tpicks[id] = (tpicks[id] || 0) >= held(D.pack, id) ? 0 : (tpicks[id] || 0) + 1; if (!tpicks[id]) delete tpicks[id]; render(); focus('[data-act="tpick"][data-id="' + id + '"]'); break;
        case 'tclear': tpicks = {}; render(); break;
        case 'ttry': experiment(); break;
        case 'tdone': tried = null; tpicks = {}; play = false; moment = null; load().catch(fail); break;
        case 'tstart': startFound(id); break;
        case 'brk':
          open = isOpen('break', id) ? null : {kind: 'break', id: id};
          var r = recipe(id), opts = r ? U.breakable(D.pack, r.makesId, keptOf, keptName).options : [];
          copy = opts.length ? String(opts[0].id) : '';
          render(); focus('[data-act="bgo"]'); break;
        case 'bgo': breakDown(id); break;
        case 'bdone': broke = null; open = null; play = false; moment = null; load().catch(fail); focus('[data-act="brk"][data-id="' + id + '"]'); break;
        case 'help': open = isOpen('help', id) ? null : {kind: 'help', id: id}; render(); focus('[data-act="hgo"]'); break;
        case 'hgo': help(id); break;
      }
    }
    function onChange(e) {
      var s = e.target.closest('[data-pick]');
      if (s) { var i = s.getAttribute('data-pick'); pick[i] = s.value; delete use[i]; render(); focus('#crk-pick-' + i); }
      var bk = e.target.closest('[data-brk]');
      if (bk) copy = bk.value;
    }
    function outside(e) {
      if (open && open.kind === 'menu' && !e.target.closest('.crp-menu, [data-act="menu"]')) { open = null; render(); }
    }
    function onKey(e) {
      if (e.key === 'Escape' && open && open.kind === 'menu') { var id = open.id; open = null; render(); focus('[data-act="menu"][data-id="' + id + '"]'); }
    }
    el.addEventListener('click', onClick);
    el.addEventListener('change', onChange);
    document.addEventListener('click', outside);
    document.addEventListener('keydown', onKey);

    el.innerHTML = '<div class="cra-loading" aria-hidden="true"><i></i><i></i><i></i></div><p class="sr-only" role="status">Loading crafting…</p>';
    load(!!only).then(function () {
      if (!only || dead) return;
      if (cfg.start === 'roll' && project(only)) { roll(only, 'skipped', ''); return; }
      open = project(only) ? {kind: 'bench', id: only} : null;
      render();
    }).catch(fail);
    return {destroy: function () { leaveBench(); dead = true; if (sheet) sheet.close(); clearTimeout(toastT); clearTimeout(momentT); unmountBench(); dropLook(); el.removeEventListener('click', onClick); el.removeEventListener('change', onChange); document.removeEventListener('click', outside); document.removeEventListener('keydown', onKey); el.innerHTML = ''; }};
  }

  function narrow() { return !!(window.matchMedia && matchMedia('(max-width: 640px)').matches); }

  /* One project's bench on a sheet over the page, the whole screen on a
     phone, where the bench is too small to work inside a card. It is a fixed
     panel, not a modal dialog, so the dice thrown on the page show above it;
     the page behind is inert until it closes. done runs after it closes. */
  function openSheet(o) {
    var box = document.createElement('div'), root = document.documentElement, shut = false, held = [];
    box.className = 'crw';
    box.setAttribute('role', 'dialog');
    box.setAttribute('aria-modal', 'true');
    box.setAttribute('aria-label', (o.name || 'Project') + ' at the bench');
    box.innerHTML = '<div class="crw-sheet"><div class="crw-head"><button type="button" class="crw-x" aria-label="Put the bench away"><i class="fa-solid fa-xmark" aria-hidden="true"></i></button></div></div>';
    var block = document.createElement('div');
    block.setAttribute('data-widget', 'crafting-block');
    block.setAttribute('data-campaign-id', o.campaignId);
    block.setAttribute('data-entity-id', o.entityId);
    block.setAttribute('data-only', o.projectId);
    block.setAttribute('data-start', 'bench');
    box.firstChild.appendChild(block);
    box.firstChild.insertAdjacentHTML('beforeend', '<p class="crw-turn">Turn your phone sideways for a bigger bench.</p>');
    Array.prototype.forEach.call(document.body.children, function (n) { if (!n.inert) { n.inert = true; held.push(n); } });
    document.body.appendChild(box);
    root.classList.add('crw-open');
    Chronicle.mountWidget(block);
    void box.offsetWidth; // so the sheet's own transition plays
    box.classList.add('is-in');
    box.querySelector('.crw-x').focus({preventScroll: true});

    function close() {
      if (shut) return;
      shut = true;
      document.removeEventListener('keydown', onKey);
      held.forEach(function (n) { n.inert = false; });
      root.classList.remove('crw-open');
      box.classList.remove('is-in');
      if (Chronicle.destroyWidget) Chronicle.destroyWidget(block);
      setTimeout(function () { box.remove(); }, 160);
      if (o.done) o.done(); // first, since it may free the button to go back to
      if (o.from && o.from.isConnected) o.from.focus({preventScroll: true});
    }
    function onKey(e) { if (e.key === 'Escape' && !e.defaultPrevented) close(); }
    box.querySelector('.crw-x').addEventListener('click', close);
    box.addEventListener('crafting:turn-over', close);
    document.addEventListener('keydown', onKey);
    return {close: close};
  }

  Chronicle.register('crafting-block', {
    init: function (el, cfg) {
      if (!window.CraftingLib || !window.CraftingTray || !window.CraftingTurns) {
        el.innerHTML = '<p class="text-sm text-fg-muted" role="status">Projects couldn’t load. Reload the page to try again.</p>';
        return;
      }
      el._crk = mount(el, cfg || {});
    },
    destroy: function (el) {
      if (el._crk) { el._crk.destroy(); el._crk = null; }
    }
  });

  /* The card a deck recipe drew: the deck's own card from the server
     (already escaped there), or its name and number when it has none or the
     page can't load the deck's look (an older tray has no cardsHere). */
  function drawnCard(c) {
    if (!c) return '<div></div>';
    var said = 'The card drawn is ' + c.name + (c.number ? ', ' + c.number : '');
    return '<div class="crp-drawn" role="img" aria-label="' + esc(said) + '">' + (c.face && T.cardsHere && T.cardsHere() ? (c.turned ? faceUp(c.face) : c.face) : '<span class="crp-cardname">' + esc(c.name) + '<b>' + esc(c.number) + '</b></span>') + '</div>';
  }
  /* A card already turned once stays face up when the block draws again
     (the pack reloads right after a roll): the face from its template
     takes the back's place, as a finished turn leaves it. */
  function faceUp(markup) {
    var box = document.createElement('div');
    box.innerHTML = markup;
    var card = box.querySelector('[data-dk-card]'), tpl = box.querySelector('template.dk-face-tpl'), turner = card && card.querySelector('.dk-turner');
    if (!card || !tpl || !turner) return markup;
    var face = document.createElement('div');
    face.innerHTML = tpl.innerHTML;
    while (face.firstChild) card.insertBefore(face.firstChild, turner);
    card.removeChild(turner);
    Array.prototype.forEach.call(card.querySelectorAll('.dk-turn, .dk-sr:not(.dk-live)'), function (n) { n.parentNode.removeChild(n); });
    card.setAttribute('data-state', 'up');
    tpl.parentNode.removeChild(tpl);
    return box.innerHTML;
  }
  /* seat moves a card still turning into root's new result, in place of the
     fresh copy, and holds the terms back until its face shows. */
  function seat(root, turning) {
    var slot = turning && root.querySelector('.crp-drawn');
    if (!slot || slot === turning) return;
    slot.parentNode.replaceChild(turning, slot);
    Array.prototype.forEach.call(root.querySelectorAll('.crp-result .crp-terms, .crp-result .crp-outcome'), function (x) { x.style.visibility = 'hidden'; });
  }

  window.CraftingBlock = {openSheet: openSheet, keptOf: keptOf, keptName: keptName, held: held, tagged: tagged, blockers: blockers, waitText: waitText, termRows: T.terms, costText: costText, befell: befell, standIns: standIns, pickSkin: pickSkin, drawnCard: drawnCard, faceUp: faceUp, seat: seat};
})();
