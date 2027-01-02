/**
 * encounter_run.js: the DM Screen's Fight tab.
 *
 * With no fight on, the tab lists every fight: the Ready ones with Start, the
 * rest still being planned, the nearest few shown and the rest behind "Show
 * all". A fight opens on its Adventure page, and "Plan a fight" asks which
 * adventure to start a new one on.
 *
 * It runs a prepped fight when nobody is in Foundry: the DM starts one of the
 * encounters marked Ready, types each side's initiative, and steps through
 * the turns, with a hit point box for each copy of a creature and conditions
 * named from the game system's list or typed. There is one fight per
 * campaign, kept on the server, so a co-DM opening the screen sees the same
 * one. It saves as you go; a save that lost a race with another DM reloads
 * the fight and says so. Every piece of user text goes in with textContent.
 *
 * Before the first turn the lines stay in the order they were listed, so the
 * DM can type initiative down the column; from the first turn on they are in
 * turn order. A creature's name folds its numbers out under its line
 * (creature_fold.js). When another app says what each creature's page
 * leaves (the server's leaves, from Crafting's drop lists), a chip says so
 * beside its name, and ending the fight shows that app's report of what
 * was left.
 *
 * The pure helpers are exposed as window.EncounterRunHelpers for the node
 * tests. Styles live in static/css/encounters.css, scoped under .erun.
 */
(function () {
  'use strict';

  // The server's limits, mirrored so the tab stops short of a refusal.
  var LIM = { conds: 12, cond: 40, hp: 99999, initLo: -99, initHi: 999, round: 9999, pool: 9999, villain: 9, creatures: 40 };
  var SAVE_DELAY = 500;
  // A practice uses Foundry's practice words, so the two read the same.
  var PRACTICE_ON = 'Practice \u00b7 nothing is kept.';
  var PRACTICE_OVER = 'Practice over. Everyone is back as they were.';

  // A save still in flight when the tab is torn down (a refresh of the
  // screen) is waited on by the next mount, so it never shows the fight from
  // before that save.
  var inflight = {};

  // ---------- Pure helpers ----------
  function clone(o) { return JSON.parse(JSON.stringify(o)); }

  function intOrNull(v) { return typeof v === 'number' && isFinite(v) ? Math.round(v) : null; }

  function normaliseLine(l) {
    l = l && typeof l === 'object' ? l : {};
    var hp = Array.isArray(l.hp) && l.hp.length ? l.hp.map(intOrNull) : [null];
    return {
      id: String(l.id || ''), kind: l.kind === 'hero' ? 'hero' : 'creature',
      name: typeof l.name === 'string' ? l.name : '', entityId: l.entityId || '',
      group: typeof l.group === 'string' ? l.group : '',
      init: intOrNull(l.init), max: intOrNull(l.max), hp: hp,
      conds: (l.conds || []).filter(function (c) { return typeof c === 'string' && c; }),
      waiting: !!l.waiting, acted: !!l.acted,
      twice: !!l.twice, took: l.twice ? Math.max(0, Math.min(2, intOrNull(l.took) || (l.acted ? 2 : 0))) : 0,
      squad: !!l.squad, pool: intOrNull(l.pool),
      villain: Math.max(0, intOrNull(l.villain) || 0), villainMax: Math.max(0, intOrNull(l.villainMax) || 0)
    };
  }

  function sideWord(v) { return v === 'heroes' || v === 'enemies' ? v : ''; }

  function normaliseRun(r) {
    if (!r || typeof r !== 'object') return null;
    return {
      encounterId: r.encounterId || '', name: typeof r.name === 'string' ? r.name : '',
      round: Math.max(1, intOrNull(r.round) || 1), turn: r.turn || '',
      lines: (r.lines || []).map(normaliseLine),
      kind: r.kind === 'scene' ? 'scene' : 'fight',
      turns: r.turns === 'sides' ? 'sides' : '', first: sideWord(r.first), side: sideWord(r.side),
      last: typeof r.last === 'string' ? r.last : '',
      director: intOrNull(r.director), directorLabel: typeof r.directorLabel === 'string' ? r.directorLabel : '',
      directorGrows: !!r.directorGrows, directorMax: intOrNull(r.directorMax) || 0,
      party: intOrNull(r.party), partyLabel: typeof r.partyLabel === 'string' ? r.partyLabel : '',
      partyLeft: intOrNull(r.partyLeft),
      awardLabel: typeof r.awardLabel === 'string' ? r.awardLabel : '',
      shows: (r.shows || []).map(function (sh) {
        return {
          id: String(sh.id || ''), kind: sh.kind || 'note', label: typeof sh.label === 'string' ? sh.label : '',
          text: typeof sh.text === 'string' ? sh.text : '', to: sh.to || '', entityId: sh.entityId || '', shownAt: sh.shownAt || ''
        };
      })
    };
  }

  // ---------- Two screens changing one fight ----------

  var LINE_FIELDS = [['init', 'initiative'], ['max', 'full health'], ['pool', 'shared health'],
    ['acted', 'turn taken'], ['took', 'turns taken'], ['waiting', 'waiting to arrive'], ['villain', 'villain actions']];
  var RUN_FIELDS = ['round', 'turn', 'side', 'first', 'last', 'director', 'party', 'partyLeft'];

  // had says what a refused change would have set, for the DM to redo it.
  function had(label, mine, theirs) {
    if (typeof mine !== 'number') return label;
    return label + ' ' + mine + (typeof theirs === 'number' ? ' (it is ' + theirs + ' now)' : '');
  }

  function runLabel(run, k) {
    if (k === 'director') return run.directorLabel || 'the Director\u2019s pool';
    if (k === 'party' || k === 'partyLeft') return run.partyLabel || 'the heroes\u2019 pool';
    return { round: 'round', turn: 'whose turn it is', side: 'which side acts', first: 'which side goes first', last: 'who acted last' }[k];
  }

  // merge applies what this screen changed since base onto theirs, the newest
  // fight. A value both changed differently stays theirs and is listed in
  // lost; nothing is dropped without being named. run is null when the fight
  // that was changed is no longer the one running.
  function merge(base, mine, theirs) {
    var lost = [];
    var same = !!theirs && theirs.encounterId === base.encounterId;
    var out = same ? clone(theirs) : null;
    function put(to, k, b, m, t, label) {
      if (m === b || m === t) return;
      if (to && t === b) to[k] = m;
      else if (lost.indexOf(had(label, m, t)) < 0) lost.push(had(label, m, t));
    }
    RUN_FIELDS.forEach(function (k) {
      put(out, k, base[k], mine[k], same ? theirs[k] : undefined, runLabel(mine, k));
    });
    var byId = function (run) {
      var m = Object.create(null);
      (run ? run.lines : []).forEach(function (l) { m[l.id] = l; });
      return m;
    };
    var was = byId(base), now = byId(out), server = byId(theirs);
    mine.lines.forEach(function (l) {
      var b = was[l.id];
      if (!b) return;
      var t = same ? server[l.id] : undefined, to = now[l.id];
      LINE_FIELDS.forEach(function (f) {
        put(to, f[0], b[f[0]], l[f[0]], t && t[f[0]], l.name + ': ' + f[1]);
      });
      l.hp.forEach(function (v, i) {
        put(to && to.hp, i, b.hp[i], v, t && t.hp[i], l.name + (l.hp.length > 1 ? ' ' + (i + 1) : '') + ': health');
      });
      l.conds.filter(function (c) { return b.conds.indexOf(c) < 0; }).forEach(function (c) {
        if (!to) lost.push(l.name + ': ' + c + ' added');
        else if (to.conds.indexOf(c) < 0) to.conds.push(c);
      });
      b.conds.filter(function (c) { return l.conds.indexOf(c) < 0; }).forEach(function (c) {
        if (!to) lost.push(l.name + ': ' + c + ' removed');
        else to.conds = to.conds.filter(function (x) { return x !== c; });
      });
    });
    return { run: out, lost: lost };
  }

  // parseNum reads a typed number: '' clears it (null), anything unreadable
  // leaves it as it was (undefined), and the rest is kept inside lo..hi.
  function parseNum(text, lo, hi) {
    var s = String(text == null ? '' : text).trim();
    if (s === '') return null;
    if (!/^[-+]?\d+$/.test(s)) return undefined;
    return Math.max(lo, Math.min(hi, parseInt(s, 10)));
  }

  // order is the lines in turn order: initiative high to low, lines with
  // none last, ties as listed. Lines waiting to arrive are left out.
  function order(run) {
    var live = [];
    run.lines.forEach(function (l, i) { if (!l.waiting) live.push({ l: l, i: i }); });
    live.sort(function (a, b) {
      var x = a.l.init, y = b.l.init;
      if (x === null && y === null) return a.i - b.i;
      if (x === null) return 1;
      if (y === null) return -1;
      return (y - x) || (a.i - b.i);
    });
    return live.map(function (e) { return e.l; });
  }

  // shown is the order the tab draws: as listed until the first turn, so
  // typing initiative never moves the line being typed in.
  function shown(run) {
    if (run.turn) return order(run);
    return run.lines.filter(function (l) { return !l.waiting; });
  }

  // nextTurn moves to the next line in turn order, and past the last one
  // to the first line of a new round. With no turn yet it starts round 1.
  function nextTurn(run) {
    var n = clone(run), ord = order(n), at = -1;
    if (!ord.length) return n;
    for (var i = 0; i < ord.length; i++) if (ord[i].id === n.turn) at = i;
    if (at < 0) {
      n.turn = ord[0].id;
    } else if (at === ord.length - 1) {
      n.round = Math.min(LIM.round, n.round + 1);
      n.turn = ord[0].id;
    } else {
      n.turn = ord[at + 1].id;
    }
    return n;
  }

  function edit(run, id, fn) {
    var n = clone(run);
    n.lines.forEach(function (l) { if (l.id === id) fn(l); });
    return n;
  }

  function setInit(run, id, v) { return edit(run, id, function (l) { l.init = v; }); }
  function setMax(run, id, v) { return edit(run, id, function (l) { l.max = v; }); }
  function setHP(run, id, box, v) {
    return edit(run, id, function (l) { if (box >= 0 && box < l.hp.length) l.hp[box] = v; });
  }
  function bringIn(run, id) { return edit(run, id, function (l) { l.waiting = false; }); }

  // addCond adds a condition once, whatever its case, up to the limit.
  function addCond(run, id, name) {
    name = String(name || '').trim().slice(0, LIM.cond);
    if (!name) return run;
    return edit(run, id, function (l) {
      var have = l.conds.some(function (c) { return c.toLowerCase() === name.toLowerCase(); });
      if (!have && l.conds.length < LIM.conds) l.conds.push(name);
    });
  }

  function removeCond(run, id, name) {
    return edit(run, id, function (l) { l.conds = l.conds.filter(function (c) { return c !== name; }); });
  }

  // ---------- Sides that take turns (Draw Steel) ----------
  // In a fight whose sides take turns there is no initiative: the side that
  // goes first picks one of its own to act, then the other side does, and
  // so on; when one side has no one left to act the other side's remaining
  // ones go in turn. Each line is marked when it has acted. The side that
  // went first goes first every round.

  function sideOf(l) { return l.kind === 'hero' ? 'heroes' : 'enemies'; }
  function otherSide(side) { return side === 'heroes' ? 'enemies' : 'heroes'; }

  // mustWait is a creature between its two turns that just took the first:
  // someone else has to act before its second.
  function mustWait(run, l) { return !!l.twice && l.took === 1 && run.last === l.id; }

  // waitingOn is the lines of a side still to act this round. A creature
  // that must wait counts only while someone else can still act before it.
  function waitingOn(run, side) {
    var left = run.lines.filter(function (l) { return !l.waiting && !l.acted; });
    if (left.length === 1 && mustWait(run, left[0])) return [];
    return left.filter(function (l) { return sideOf(l) === side; });
  }

  // canAct is the lines of a side that may take the very next turn.
  function canAct(run, side) {
    return waitingOn(run, side).filter(function (l) { return !mustWait(run, l); });
  }

  function roundDone(run) {
    return run.lines.some(function (l) { return !l.waiting; }) && !waitingOn(run, 'heroes').length && !waitingOn(run, 'enemies').length;
  }

  // pickFirst starts round 1 with the side that goes first.
  function pickFirst(run, side) {
    var n = clone(run);
    n.first = n.side = sideWord(side);
    return n;
  }

  // markActed marks a line acted (or not); a creature with two turns takes
  // or gives back one at a time. Marking it passes the pick to
  // the other side while that side has anyone left, else keeps it here.
  function markActed(run, id, acted) {
    var n = clone(run), line = null;
    n.lines.forEach(function (l) { if (l.id === id) line = l; });
    if (!line || (acted && mustWait(n, line))) return n;
    if (line.twice) {
      line.took = Math.max(0, Math.min(2, line.took + (acted ? 1 : -1)));
      line.acted = line.took === 2;
    } else line.acted = !!acted;
    if (acted) n.last = id;
    else if (n.last === id) n.last = '';
    if (!acted) return n;
    var other = otherSide(sideOf(line));
    if (canAct(n, other).length) n.side = other;
    else if (canAct(n, sideOf(line)).length) n.side = sideOf(line);
    return n;
  }

  // heroCount is the heroes in the fight, which is what grows the
  // Director's pool each round.
  function heroCount(run) {
    return run.lines.filter(function (l) { return l.kind === 'hero'; }).length;
  }

  // nextRound clears every mark, gives the pick back to the side that went
  // first and grows the Director's pool by the heroes plus the new round.
  function nextRound(run) {
    var n = clone(run);
    n.round = Math.min(LIM.round, n.round + 1);
    n.lines.forEach(function (l) { l.acted = false; l.took = 0; });
    n.last = '';
    n.partyLeft = null;
    n.side = n.first || n.side;
    if (n.directorGrows && n.director !== null) n.director = Math.min(n.directorMax || LIM.pool, n.director + heroCount(n) + n.round);
    return n;
  }

  function setPool(run, which, v) {
    var n = clone(run);
    if (which === 'director' && n.director !== null) n.director = Math.max(0, Math.min(n.directorMax || LIM.pool, v));
    // Once the heroes' pool is changed by hand, the offer to put the old
    // number back would undo that change, so it goes.
    if (which === 'party' && n.party !== null) { n.party = Math.max(0, Math.min(LIM.pool, v)); n.partyLeft = null; }
    return n;
  }

  // squadFull is a squad's shared box at full: each copy's Stamina times
  // the copies; null while the full number isn't known.
  function squadFull(l) { return l.max === null ? null : l.max * l.hp.length; }
  function squadNow(l) { return l.pool !== null ? l.pool : squadFull(l); }

  // squadLeft is how many of a squad still stand: one for every full
  // copy's worth of Stamina, a part counting as one.
  function squadLeft(l) {
    var now = squadNow(l);
    if (now === null) return l.hp.length;
    if (now <= 0) return 0;
    if (!l.max) return l.hp.length;
    return Math.min(l.hp.length, Math.ceil(now / l.max));
  }

  function setSquadPool(run, id, v) { return edit(run, id, function (l) { l.pool = v; }); }

  // markVillain marks the k-th villain action used, or unmarks it (and the
  // ones after it) when it already was.
  function markVillain(run, id, k) {
    return edit(run, id, function (l) {
      k = Math.max(1, Math.min(l.villainMax, k));
      l.villain = l.villain >= k ? k - 1 : k;
    });
  }

  // current is what a box shows: its own number, or the line's full hit
  // points while it hasn't been touched; null when neither is known.
  function current(line, box) {
    var v = line.hp[box];
    return v !== null && v !== undefined ? v : line.max;
  }

  function isDown(line, box) {
    var v = current(line, box);
    return v !== null && v <= 0;
  }

  // dropNote is the chip beside a creature: what its page leaves, or that a
  // line with no page leaves nothing. No chips at all when the server sent
  // none, which is when no page in the fight has a drop list.
  function dropNote(leaves, l) {
    if (l.kind !== 'creature' || !leaves || !Object.keys(leaves).length) return '';
    return l.entityId ? leaves[l.entityId] || '' : 'No page, so no drops';
  }

  // How many fights the tab shows before folding the rest behind "Show all".
  var SHOW_NEAREST = 3;

  // groupFights splits the campaign's fights for the tab: Ready first, then
  // the ones still being planned, each already in the server's order. Folded,
  // only the nearest few of the two together show; total is every fight in the
  // campaign, listed or not (the server lists up to its cap).
  function groupFights(ready, planned, plannedTotal, all) {
    ready = ready || []; planned = planned || [];
    var total = ready.length + (typeof plannedTotal === 'number' && plannedTotal >= planned.length ? plannedTotal : planned.length);
    var r = ready, p = planned;
    if (!all) {
      r = ready.slice(0, SHOW_NEAREST);
      p = planned.slice(0, Math.max(0, SHOW_NEAREST - r.length));
    }
    return {
      ready: r, planned: p, total: total,
      canFold: total > SHOW_NEAREST,
      unlisted: total - ready.length - planned.length
    };
  }

  // fightLine is the grey line under a fight's name: its adventure, then what
  // is in it.
  function fightLine(e) {
    var what;
    if (e.kind === 'scene') {
      var k = e.showCount || 0;
      what = 'Scene \u00b7 ' + k + (k === 1 ? ' thing to show' : ' things to show');
    } else {
      var n = e.creatureCount || 0;
      what = n ? n + (n === 1 ? ' foe' : ' foes') : 'no foes yet';
    }
    return (e.page && e.page.name ? e.page.name + ' \u00b7 ' : '') + what;
  }

  window.EncounterRunHelpers = {
    merge: merge, normaliseRun: normaliseRun,
    groupFights: groupFights, fightLine: fightLine, SHOW_NEAREST: SHOW_NEAREST,
    normaliseRun: normaliseRun, parseNum: parseNum, order: order, shown: shown, nextTurn: nextTurn,
    setInit: setInit, setMax: setMax, setHP: setHP, bringIn: bringIn, addCond: addCond,
    removeCond: removeCond, current: current, isDown: isDown, dropNote: dropNote, LIM: LIM,
    sideOf: sideOf, waitingOn: waitingOn, canAct: canAct, mustWait: mustWait, roundDone: roundDone, pickFirst: pickFirst, markActed: markActed,
    nextRound: nextRound, setPool: setPool, squadFull: squadFull, squadLeft: squadLeft, setSquadPool: setSquadPool,
    markVillain: markVillain, awardFor: awardFor
  };

  if (!window.Chronicle || typeof window.Chronicle.register !== 'function') return;
  var C = window.Chronicle;

  function h(tag, cls, text) {
    var el = document.createElement(tag);
    if (cls) el.className = cls;
    if (text != null && text !== '') el.textContent = text;
    return el;
  }

  function btn(cls, text, act, title) {
    var b = h('button', 'erun-btn' + (cls ? ' ' + cls : ''), text);
    b.type = 'button';
    if (act) b.setAttribute('data-act', act);
    if (title) b.title = title;
    return b;
  }

  function numInput(cls, label, value) {
    var i = h('input', cls);
    i.type = 'text';
    i.setAttribute('inputmode', 'numeric');
    i.setAttribute('autocomplete', 'off');
    i.setAttribute('aria-label', label);
    i.value = value === null || value === undefined ? '' : String(value);
    return i;
  }

  // setValue updates an input unless the DM is typing in it.
  function setValue(input, v) {
    var s = v === null || v === undefined ? '' : String(v);
    if (document.activeElement !== input && input.value !== s) input.value = s;
  }

  C.register('encounter-run', {
    init: function (el) {
      var cid = el.getAttribute('data-campaign-id');
      if (!cid) return;
      var conds = [];
      try { conds = JSON.parse(el.getAttribute('data-conditions') || '[]') || []; } catch (e) { conds = []; }
      var base = '/campaigns/' + encodeURIComponent(cid);
      // A practice mount (a monster's "Try it in a fight") shows only the
      // viewer's practice; the Fight tab shows the real fight, or the
      // viewer's practice while no real fight is on.
      var only = el.getAttribute('data-practice-only') === '1';
      var S = {
        el: el, cid: cid, rurl: base + '/encounter-run', purl: base + '/encounter-practice',
        url: only ? base + '/encounter-practice' : base + '/encounter-run', only: only, practice: only,
        creature: el.getAttribute('data-practice-creature') || '', askReplace: null, over: false, heroView: null,
        conds: conds, run: null, version: 0, ready: [], planned: [], plannedTotal: 0, blocks: [], leaves: {},
        showAll: false, plan: null,
        nodes: {}, open: {}, folds: {}, timer: 0, base: null, lost: [], dirty: false, saving: null, again: false,
        confirmEnd: false, loaded: false, gone: false, report: null, award: null
      };
      el._erun = S;
      el.classList.add('erun');
      el.addEventListener('click', function (e) { onClick(S, e); });
      el.addEventListener('change', function (e) { onChange(S, e); });
      el.addEventListener('keydown', function (e) { onKey(S, e); });
      el.addEventListener('input', function () { S.typing = true; });
      el.addEventListener('change', function () { S.typing = false; });
      el.addEventListener('focusout', function () { S.typing = false; });
      S.onLive = function () { follow(S, 200); };
      window.addEventListener('chronicle:fight-changed', S.onLive);
      draw(S);
      if (only) practise(S, { creatureId: S.creature }, null); else load(S, '');
    },
    destroy: function (el) {
      var S = el._erun;
      if (!S) return;
      S.gone = true;
      window.removeEventListener('chronicle:fight-changed', S.onLive);
      clearTimeout(S.follow);
      Object.keys(S.folds).forEach(function (id) { C.CreatureFold.dispose(S.folds[id]); });
      S.folds = {};
      save(S);
      el._erun = null;
    }
  });

  function status(S, text) {
    var s = S.el.querySelector('.erun-status');
    if (s) s.textContent = text || '';
  }

  // load reads the fight. Only a fresh mount waits for a save left in
  // flight by the tab before it; a save that lost a race reloads at once,
  // since it is the save in flight.
  function getJSON(url) {
    return C.apiFetch(url, { method: 'GET' }).then(function (res) {
      if (!res.ok) throw new Error('HTTP ' + res.status);
      return res.json();
    });
  }

  // flightKey keeps the real fight's save and a practice's apart.
  function flightKey(S, url) { return url === S.purl ? S.cid + '~practice' : S.cid; }

  function setPractice(S, on) {
    S.practice = on;
    S.url = on ? S.purl : S.rurl;
  }

  // load reads what this mount shows. The Fight tab shows the real fight
  // when one is on; otherwise the viewer's practice if they have one open,
  // else the list of fights.
  function load(S, note, now) {
    var wait = now ? Promise.resolve() :
      Promise.all([inflight[S.cid], inflight[S.cid + '~practice']].map(function (p) { return (p || Promise.resolve()).catch(function () {}); }));
    return wait.then(function () {
      if (S.only) return getJSON(S.purl).then(function (v) { return { v: v, p: true }; });
      return getJSON(S.rurl).then(function (v) {
        if (v && v.run) return { v: v, p: false };
        // The real fight's report and award show before an open practice
        // comes back; Done brings it back.
        if (S.report || S.award) { S.held = true; return { v: v, p: false }; }
        return getJSON(S.purl).then(function (pv) {
          return pv && pv.run ? { v: pv, p: true } : { v: v, p: false };
        }, function () { return { v: v, p: false }; });
      });
    }).then(function (got) {
      if (S.gone) return;
      S.confirmEnd = false;
      setPractice(S, got.p);
      take(S, got.v);
      status(S, note);
    }).catch(function () {
      if (S.gone) return;
      S.loaded = true;
      S.failed = true;
      draw(S);
    });
  }

  // take puts a read of the fight on the screen.
  function take(S, v) {
    S.loaded = true;
    // runFrom is where this run was read, and the only address its saves
    // go to: a practice's run can never be written over the real fight.
    S.runFrom = S.url;
    S.run = normaliseRun(v && v.run);
    S.version = (v && v.version) || 0;
    S.ready = (v && v.ready) || [];
    S.planned = (v && v.planned) || [];
    S.plannedTotal = (v && v.plannedTotal) || 0;
    S.blocks = (v && v.statBlocks) || [];
    S.leaves = (v && v.leaves) || {};
    S.players = (v && v.players) || [];
    S.heroView = (v && v.practice && v.heroView) || null;
    // A mount with no list of its own (a monster's Try drawer) takes the
    // game system's conditions from the practice.
    if (!S.conds.length && v && Array.isArray(v.conditions)) {
      S.conds = v.conditions.filter(function (c) { return typeof c === 'string' && c; }).slice(0, 60);
    }
    S.dirty = false;
    S.base = S.run && clone(S.run);
    draw(S);
  }

  // follow reads the fight after another screen changed it. It waits while
  // this one has a change typed or on its way, which the save then settles.
  function follow(S, delay) {
    clearTimeout(S.follow);
    S.follow = setTimeout(function () {
      if (S.gone || !S.loaded) return;
      if (S.saving || S.dirty || S.typing) { follow(S, 700); return; }
      // An answer for an address the tab has since left (a practice's, after
      // "Go to the fight") is dropped, or its run would be saved there.
      var asked = S.url;
      C.apiFetch(asked, { method: 'GET' }).then(function (res) {
        return res.ok ? res.json() : null;
      }).then(function (v) {
        if (!v || S.gone || S.url !== asked) return;
        if (S.saving || S.dirty || S.typing) { follow(S, 700); return; }
        if (S.practice && !S.only) { followReal(S, v); return; }
        var was = S.run && S.run.encounterId, is = v.run && v.run.encounterId;
        if ((v.version || 0) === S.version && !!S.run === !!v.run && was === (is || was)) return;
        if (!v.run) S.confirmEnd = false;
        // A fight ended elsewhere: load again, which brings back the
        // viewer's practice if one is still open.
        if (!v.run && S.run && !S.only) { load(S, '', true); return; }
        take(S, v);
      }).catch(function () { /* the next change tries again */ });
    }, delay);
  }

  // followReal keeps a practice on the Fight tab in step with the table: a
  // real fight someone else starts gets one line and a way to it (the
  // practice stays), and a practice gone elsewhere hands the tab back.
  function followReal(S, v) {
    if (!v.run) { setPractice(S, false); load(S, '', true); return; }
    getJSON(S.rurl).then(function (rv) {
      if (S.gone || !S.practice) return;
      var on = !!(rv && rv.run);
      if (on !== !!S.realOn) { S.realOn = on; draw(S); }
    }, function () { /* the next change tries again */ });
    if ((v.version || 0) !== S.version) take(S, v);
  }

  function change(S, next) {
    S.run = next;
    S.dirty = true;
    clearTimeout(S.timer);
    S.timer = setTimeout(function () { save(S); }, SAVE_DELAY);
    draw(S);
  }

  // clash reads the newest fight after a save was refused, and puts this
  // screen's changes on top of it.
  function clash(S, url, sent) {
    return C.apiFetch(url, { method: 'GET' }).then(function (res) {
      if (!res.ok) throw new Error('HTTP ' + res.status);
      return res.json();
    }).then(function (v) {
      if (S.runFrom !== url) {
        // The screen has moved to another fight: put this change on top of
        // its own fight there and leave the screen alone.
        var away = merge(S.base, sent, normaliseRun(v && v.run));
        if (!away.run || !v.run) return null;
        return C.apiFetch(url, { method: 'PUT', body: { version: v.version || 0, run: away.run } }).then(function () { return null; });
      }
      var m = merge(S.base, S.run, normaliseRun(v && v.run));
      var lost = m.lost;
      S.lost = S.lost.concat(lost);
      clearTimeout(S.timer);
      S.timer = 0;
      if (!v.run) S.confirmEnd = false;
      take(S, v);
      if (m.run && JSON.stringify(m.run) !== JSON.stringify(S.run)) {
        S.run = m.run;
        S.dirty = true;
        S.again = true;
        draw(S);
      }
      status(S, 'Changed elsewhere, so this is the latest.');
      if (S.gone && lost.length && C.notify) C.notify(lostText(lost), 'warning');
    });
  }

  function lostText(lost) {
    return 'Not saved, because another screen changed it first: ' + lost.join('; ') + '.';
  }

  // drawLost keeps what could not be saved on screen until the DM has read it.
  function drawLost(S) {
    var box = S.el.querySelector('.erun-lost');
    if (!S.lost.length) { if (box) box.remove(); return; }
    if (!box) {
      box = h('div', 'erun-lost');
      box.setAttribute('role', 'alert');
      box.appendChild(h('p', 'erun-note'));
      box.appendChild(btn('', 'Got it', 'lost-ok'));
      S.el.insertBefore(box, S.el.querySelector('.erun-foot'));
    }
    box.firstChild.textContent = lostText(S.lost);
  }

  // save sends the whole fight with the version it was read at. A change
  // made while a save is in flight goes in a second save after it.
  function save(S) {
    clearTimeout(S.timer);
    S.timer = 0;
    if (S.saving) { if (S.dirty) S.again = true; return S.saving; }
    if (!S.dirty || !S.run) return Promise.resolve();
    S.dirty = false;
    // A practice keeps its one line: nothing in it is kept anywhere else.
    if (!S.practice) status(S, 'Saving\u2026');
    var sent = clone(S.run);
    var url = S.runFrom;
    if (url !== S.purl && url !== S.rurl) return Promise.resolve();
    var key = flightKey(S, url);
    var p = C.apiFetch(url, { method: 'PUT', body: { version: S.version, run: sent } }).then(function (res) {
      if (res.status === 409) return clash(S, url, sent);
      if (!res.ok) throw new Error('HTTP ' + res.status);
      return res.json().then(function (v) {
        if (S.runFrom !== url) return;
        S.version = (v && v.version) || S.version;
        S.base = sent;
        status(S, S.practice ? PRACTICE_ON : 'Saved');
      });
    }).catch(function () {
      if (S.runFrom !== url) return;
      S.dirty = true;
      status(S, 'Couldn\u2019t save. It tries again with your next change.');
    }).then(function () {
      S.saving = null;
      if (inflight[key] === p) delete inflight[key];
      if (S.again) { S.again = false; return save(S); }
      return null;
    });
    S.saving = p;
    inflight[key] = p;
    return p;
  }

  // ---------- Drawing ----------
  var seq = 0;

  function mode(S) {
    if (!S.loaded) return 'loading';
    if (S.failed) return 'failed';
    if (!S.run) return 'none';
    if (S.run.kind === 'scene') return 'scene';
    return S.run.turns === 'sides' ? 'sides' : 'run';
  }

  function draw(S) {
    var m = mode(S);
    // A practice and the real fight never share a skeleton: its words differ.
    var mk = m + (S.practice ? ':practice' : '');
    if (S.modeKey !== mk) {
      S.modeKey = mk;
      Object.keys(S.folds).forEach(function (id) { C.CreatureFold.dispose(S.folds[id]); });
      S.folds = {}; S.nodes = {}; S.open = {};
      // The adventure chooser belongs to the list of fights; a started or
      // ended fight starts from a closed one.
      S.plan = null;
      S.el.textContent = '';
      S.mode = m;
      if (m === 'loading') S.el.appendChild(h('p', 'erun-note', 'Loading the fight\u2026'));
      if (m === 'failed') {
        S.el.appendChild(h('p', 'erun-note', 'Couldn\u2019t load the fight.'));
        S.el.appendChild(btn('', 'Try again', 'retry'));
      }
      if (m === 'none') S.el.appendChild(h('div', 'erun-none'));
      if (m === 'run') skeleton(S);
      if (m === 'sides') sidesSkeleton(S);
      if (m === 'scene') sceneSkeleton(S);
      if (m !== 'loading' && m !== 'failed') S.el.appendChild(foot());
      if (S.practice && (m === 'run' || m === 'sides')) S.el.insertBefore(practiceStrip(), S.el.firstChild);
    }
    if (S.practice && (m === 'run' || m === 'sides')) drawStrip(S);
    if (m === 'none') drawReady(S);
    if (m === 'run') drawRun(S);
    if (m === 'sides') drawSides(S);
    if (m === 'scene') drawScene(S);
    drawLost(S);
    // The DM Screen's bar and full screen show the same fight (dm_sizes.js).
    S.el.dispatchEvent(new CustomEvent('encounter-run:drawn', { bubbles: true }));
  }

  function foot() {
    var f = h('div', 'erun-foot');
    var st = h('span', 'erun-status');
    st.setAttribute('role', 'status');
    st.setAttribute('aria-live', 'polite');
    f.appendChild(st);
    return f;
  }

  // ended is the report of the fight just ended: a line per creature and,
  // when something was left, the way to it. It stays until Done or the
  // next fight.
  function ended(S) {
    var r = S.report, box = h('div', 'erun-ended');
    box.setAttribute('role', 'status');
    box.appendChild(h('b', '', (r.name || 'The fight') + ' is over.'));
    var ul = h('ul');
    r.lines.forEach(function (t) { ul.appendChild(h('li', '', t)); });
    box.appendChild(ul);
    var foot = h('div', 'erun-ended-foot');
    if (r.link && r.link.charAt(0) === '/' && r.link.charAt(1) !== '/') {
      var a = h('a', 'erun-btn erun-go', r.linkText || 'Open');
      a.href = r.link;
      foot.appendChild(a);
    }
    if (r.note) foot.appendChild(h('span', 'erun-note', r.note));
    foot.appendChild(btn('', 'Done', 'report-done'));
    box.appendChild(foot);
    return box;
  }

  // awardFor is what "Award a victory" will need once the run is gone: the
  // label and the hero pages that fought. Nil for a scene or a game with no
  // award.
  function awardFor(run) {
    if (!run || run.kind === 'scene' || !run.awardLabel) return null;
    var heroes = [];
    run.lines.forEach(function (l) { if (l.kind === 'hero' && l.entityId) heroes.push(l.entityId); });
    return heroes.length ? { label: run.awardLabel, heroes: heroes, busy: false, done: '' } : null;
  }

  // awardBox offers the win to every hero who fought, once; after the press
  // it says what was given, and the toast carries the Undo.
  function awardBox(S) {
    var a = S.award, box = h('div', 'erun-award');
    if (a.done) {
      box.appendChild(h('span', 'erun-note', a.done));
    } else {
      var b = btn('erun-go', a.busy ? 'Saving\u2026' : a.label, 'award');
      if (a.busy) b.disabled = true;
      box.appendChild(b);
      box.appendChild(h('span', 'erun-note', a.heroes.length === 1 ? 'Adds one to the hero who fought.' : 'Adds one to each of the ' + a.heroes.length + ' heroes who fought.'));
    }
    box.appendChild(btn('', 'Done', 'report-done'));
    return box;
  }

  // The award is the DM Screen's, which owns writing to heroes' sheets.
  function awardUrl(S, tail) {
    return '/campaigns/' + encodeURIComponent(S.cid) + '/dm-screen/award' + (tail || '');
  }

  function award(S) {
    var a = S.award;
    if (!a || a.busy || a.done) return;
    a.busy = true;
    draw(S);
    C.apiFetch(awardUrl(S), { method: 'POST', body: { heroes: a.heroes } }).then(function (res) {
      return res.json().catch(function () { return {}; }).then(function (j) {
        if (!res.ok) throw new Error(j.message || '');
        return j;
      });
    }).then(function (r) {
      a.busy = false;
      a.done = r.message || 'Awarded.';
      var undo = r.undo || [];
      if (C.notify) {
        C.notify(a.done, r.failed && r.failed.length ? 'warning' : 'success', undo.length ? { undo: function () {
          C.apiFetch(awardUrl(S, '/undo'), { method: 'POST', body: { undo: undo } }).then(function (res) {
            return res.json().catch(function () { return {}; }).then(function (j) {
              if (!res.ok) throw new Error(j.message || '');
              C.notify(j.message || 'Taken back.', 'success');
              if (S.award === a) { a.done = ''; draw(S); }
            });
          }).catch(function () { C.notify('Not taken back. Try again from the heroes\u2019 sheets.', 'error'); });
        } } : undefined);
      }
      draw(S);
    }).catch(function () {
      a.busy = false;
      draw(S);
      // The award may have landed before the answer was lost, so a blind
      // retry could give a second win.
      status(S, 'Couldn\u2019t confirm the award. Check the heroes\u2019 sheets before pressing again.');
    });
  }

  // practiceStrip marks a practice in the DM-only colour, in Foundry's words.
  function practiceStrip() {
    var st = h('div', 'erun-pstrip');
    st.setAttribute('role', 'note');
    st.appendChild(h('b', '', 'Practice'));
    st.appendChild(h('span', 'erun-pstrip-t', 'Only you see it, and nothing is kept.'));
    st.appendChild(h('span', 'erun-pstrip-n'));
    st.appendChild(h('span', 'erun-pstrip-real'));
    return st;
  }

  // drawStrip says why there is no Roll when the game system can't roll
  // privately yet, rather than leaving the buttons silently missing.
  function drawStrip(S) {
    var n = S.el.querySelector('.erun-pstrip-n');
    if (!n) return;
    n.textContent = S.blocks.length || S.heroView ? '' :
      'This game system can\u2019t roll in a practice yet, so there are no Roll buttons here.';
    var real = S.el.querySelector('.erun-pstrip-real');
    if (!real) return;
    var want = !!(S.realOn && !S.only);
    if (want === !!real.firstChild) return;
    real.textContent = '';
    if (!want) return;
    real.appendChild(document.createTextNode('A fight has started at the table. Your practice stays open. '));
    real.appendChild(btn('erun-prac', 'Go to the fight', 'to-real'));
  }

  // replaceBox asks before a new practice replaces one already open.
  function replaceBox() {
    var box = h('div', 'erun-ask');
    box.setAttribute('role', 'group');
    box.setAttribute('aria-label', 'Replace your open practice');
    box.appendChild(h('p', '', 'You already have a practice open. Replace it with this one?'));
    box.appendChild(btn('erun-go', 'Replace it', 'practice-replace'));
    box.appendChild(btn('', 'Keep the open one', 'practice-keep'));
    return box;
  }

  function drawReady(S) {
    var box = S.el.querySelector('.erun-none');
    box.textContent = '';
    if (S.askReplace) box.appendChild(replaceBox());
    if (S.only) {
      if (S.askReplace) return;
      box.appendChild(h('p', 'erun-note', S.over ? PRACTICE_OVER : 'Setting up the practice\u2026'));
      if (S.over) box.appendChild(btn('erun-go', 'Try again', 'again'));
      return;
    }
    if (S.over) box.appendChild(h('p', 'erun-note erun-over', PRACTICE_OVER));
    if (S.report) box.appendChild(ended(S));
    if (S.award) box.appendChild(awardBox(S));
    if (S.held && (S.report || S.award)) box.appendChild(h('p', 'erun-note', 'Your practice is still open. It comes back after Done.'));
    var g = groupFights(S.ready, S.planned, S.plannedTotal, S.showAll);
    if (!g.total) {
      box.appendChild(h('p', 'erun-lbl', 'Ready to run'));
      box.appendChild(h('p', 'erun-note', 'No fight is marked Ready yet. Fights are planned on Adventure pages: open one, build the fight in its Encounters block and turn on Ready.'));
    } else {
      if (g.ready.length) {
        box.appendChild(h('p', 'erun-lbl', 'Ready to run'));
        box.appendChild(fightList(S, g.ready, true));
      } else {
        box.appendChild(h('p', 'erun-lbl', 'Ready to run'));
        box.appendChild(h('p', 'erun-note', 'No fight is marked Ready yet. Open one below and turn on Ready.'));
      }
      if (g.planned.length) {
        box.appendChild(h('p', 'erun-lbl', 'Still being planned'));
        box.appendChild(fightList(S, g.planned, false));
      }
      if (g.canFold) {
        var all = btn('erun-quiet', S.showAll ? 'Show fewer' : 'Show all ' + g.total, 'fights-all');
        all.setAttribute('aria-expanded', S.showAll ? 'true' : 'false');
        box.appendChild(all);
      }
      if (S.showAll && g.unlisted > 0) {
        box.appendChild(h('p', 'erun-note', 'The newest ' + (g.total - g.unlisted) + ' are listed. The other ' + g.unlisted + ' are on their Adventure pages.'));
      }
    }
    box.appendChild(planBox(S));
  }

  // fightList draws fights as rows: the name and its adventure open the
  // fight on its page; Ready ones also carry Start.
  function fightList(S, list, withStart) {
    var ul = h('ul', 'erun-ready');
    list.forEach(function (e) {
      var li = h('li', 'erun-pick');
      var open = h('button', 'erun-pick-txt erun-open');
      open.type = 'button';
      open.setAttribute('data-act', 'open-fight');
      open.setAttribute('data-page', (e.page && e.page.id) || '');
      open.appendChild(h('b', '', e.name || 'Untitled encounter'));
      open.appendChild(h('span', 'erun-sub', fightLine(e)));
      open.setAttribute('aria-label', 'Open ' + (e.name || 'this encounter') + ' on its page');
      li.appendChild(open);
      var acts = h('div', 'erun-acts');
      if (withStart) {
        var b = btn('erun-go', 'Start', 'start');
        b.setAttribute('data-id', e.id);
        b.setAttribute('aria-label', 'Start ' + (e.name || 'this encounter'));
        acts.appendChild(b);
      }
      // Any fight can be practised, planned ones too; a scene shows things
      // to players, so it can't.
      if (e.kind !== 'scene') {
        var pr = h('button', 'erun-prac', 'Practice');
        pr.type = 'button';
        pr.setAttribute('data-act', 'practice');
        pr.setAttribute('data-id', e.id);
        pr.setAttribute('aria-label', 'Practise ' + (e.name || 'this encounter') + ' on your own');
        acts.appendChild(pr);
      }
      if (acts.firstChild) li.appendChild(acts);
      ul.appendChild(li);
    });
    return ul;
  }

  // planBox is the "Plan a fight" button and, once pressed, the chooser of
  // which adventure the new fight belongs to.
  function planBox(S) {
    var wrap = h('div', 'erun-plan');
    var p = S.plan;
    var go = btn('', 'Plan a fight', 'plan');
    go.setAttribute('aria-expanded', p ? 'true' : 'false');
    wrap.appendChild(go);
    if (!p) return wrap;
    var ch = h('div', 'erun-choose');
    ch.setAttribute('role', 'group');
    ch.setAttribute('aria-labelledby', 'erun-choose-h');
    var hd = h('p', 'erun-lbl', 'For which adventure?');
    hd.id = 'erun-choose-h';
    ch.appendChild(hd);
    if (p.loading) {
      ch.appendChild(h('p', 'erun-note', 'Looking for your adventures\u2026'));
    } else if (p.failed) {
      ch.appendChild(h('p', 'erun-note', 'The adventures could not be loaded. Try again.'));
    } else {
      var res = p.res || {};
      if (!res.has_category) {
        ch.appendChild(h('p', 'erun-note', 'This campaign has no Adventures category yet. The owner can add it in Customize, under Categories.'));
      } else {
        var ul = h('ul', 'erun-ready');
        (res.pages || []).forEach(function (pg) {
          var li = h('li');
          var b = h('button', 'erun-open erun-choice', pg.name);
          b.type = 'button';
          b.setAttribute('data-act', 'plan-on');
          b.setAttribute('data-page', pg.id);
          li.appendChild(b);
          ul.appendChild(li);
        });
        var nl = h('li');
        var a = h('a', 'erun-open erun-choice', 'A new adventure\u2026');
        a.href = '/campaigns/' + encodeURIComponent(S.cid) + '/entities/new' + (res.new_type_id ? '?type=' + encodeURIComponent(res.new_type_id) : '');
        nl.appendChild(a);
        ul.appendChild(nl);
        ch.appendChild(ul);
      }
    }
    wrap.appendChild(ch);
    return wrap;
  }

  // openFight opens a fight's Adventure page over the screen; with plan set,
  // its builder opens on a new fight. Without the sheet script it goes there.
  function openFight(S, btnEl, pageId, plan) {
    if (!pageId) return;
    var base = '/campaigns/' + encodeURIComponent(S.cid) + '/entities/' + encodeURIComponent(pageId);
    if (C.dmsSheet && typeof C.dmsSheet.open === 'function') {
      btnEl.setAttribute('data-sheet-url', base + '/sheet');
      C.dmsSheet.open(btnEl, { planFight: !!plan });
    } else {
      window.location.href = base;
    }
  }

  function togglePlan(S) {
    if (S.plan) { S.plan = null; draw(S); focusSel(S, '[data-act="plan"]'); return; }
    var p = S.plan = { loading: true, failed: false, res: null };
    draw(S);
    C.apiFetch('/campaigns/' + encodeURIComponent(S.cid) + '/dm-screen/adventures/pages', { method: 'GET' }).then(function (res) {
      if (!res.ok) throw new Error('HTTP ' + res.status);
      return res.json();
    }).then(function (v) {
      if (S.gone || S.plan !== p) return;
      p.loading = false; p.res = v;
      draw(S);
    }).catch(function () {
      if (S.gone || S.plan !== p) return;
      p.loading = false; p.failed = true;
      draw(S);
    });
  }

  function focusSel(S, sel) {
    var n = S.el.querySelector(sel);
    if (n) n.focus({ preventScroll: true });
  }

  function skeleton(S) {
    var bar = h('div', 'erun-bar');
    bar.appendChild(h('b', 'erun-name'));
    bar.appendChild(h('span', 'erun-round'));
    bar.appendChild(btn('erun-go', 'Next turn', 'next'));
    S.el.appendChild(bar);
    S.el.appendChild(h('p', 'erun-note erun-hint', 'Type each side\u2019s initiative, then press First turn.'));
    var list = h('ol', 'erun-order');
    list.setAttribute('aria-label', 'Turn order');
    S.el.appendChild(list);
    S.el.appendChild(h('p', 'erun-note erun-empty', 'No one is in this fight.'));
    skeletonTail(S);
  }

  // skeletonTail is what every fight has under its lines: who arrives
  // later, the condition names and the end of the fight.
  function skeletonTail(S) {
    var wait = h('div', 'erun-wait');
    wait.appendChild(h('p', 'erun-lbl', 'Arriving later'));
    wait.appendChild(h('ul', 'erun-waiting'));
    S.el.appendChild(wait);
    var dl = h('datalist');
    dl.id = 'erun-conds-' + (++seq);
    S.conds.forEach(function (c) { var o = h('option'); o.value = String(c); dl.appendChild(o); });
    S.el.appendChild(dl);
    S.listId = dl.id;
    var end = h('div', 'erun-endbox');
    var word = S.practice ? 'End practice' : 'End the fight';
    end.appendChild(btn('erun-end', word, 'end'));
    var ask = h('div', 'erun-confirm');
    ask.setAttribute('role', 'group');
    ask.setAttribute('aria-label', word);
    ask.appendChild(h('p', '', S.practice
      ? 'End the practice? Everyone\u2019s Stamina, Recoveries, resources, hero tokens and Malice go back to how they were.'
      : 'End this fight? Its turn order, hit points and conditions are cleared. The encounter itself stays as it is.'));
    ask.appendChild(btn('erun-end erun-armed', 'End it', 'end-yes'));
    ask.appendChild(btn('', 'Keep going', 'end-no'));
    end.appendChild(ask);
    S.el.appendChild(end);
  }

  // ---------- A fight whose sides take turns ----------
  var SIDE_NAME = { heroes: 'Heroes', enemies: 'Enemies' };

  function sidesSkeleton(S) {
    var bar = h('div', 'erun-bar');
    bar.appendChild(h('b', 'erun-name'));
    bar.appendChild(h('span', 'erun-round'));
    bar.appendChild(btn('', 'Next round', 'next-round'));
    S.el.appendChild(bar);
    var first = h('div', 'erun-first');
    first.setAttribute('role', 'group');
    first.setAttribute('aria-label', 'Who goes first');
    first.appendChild(h('p', 'erun-note', 'Who goes first? Roll a d10: on 6 or more the players choose the side, otherwise you do. That side goes first every round.'));
    ['heroes', 'enemies'].forEach(function (sd) {
      var b = btn('erun-go', SIDE_NAME[sd], 'first');
      b.setAttribute('data-side', sd);
      b.setAttribute('aria-label', SIDE_NAME[sd] + ' go first');
      first.appendChild(b);
    });
    S.el.appendChild(first);
    var cols = h('div', 'erun-sides');
    ['heroes', 'enemies'].forEach(function (sd) {
      var col = h('section', 'erun-side');
      col.setAttribute('data-side', sd);
      col.setAttribute('aria-label', SIDE_NAME[sd]);
      var hd = h('div', 'erun-side-hd');
      hd.appendChild(h('p', 'erun-lbl', SIDE_NAME[sd]));
      hd.appendChild(h('span', 'erun-pick-now'));
      hd.appendChild(h('div', 'erun-pool'));
      col.appendChild(hd);
      if (sd === 'heroes') col.appendChild(h('p', 'erun-filled'));
      var list = h('ol', 'erun-order');
      list.setAttribute('aria-label', SIDE_NAME[sd]);
      col.appendChild(list);
      cols.appendChild(col);
    });
    S.el.appendChild(cols);
    S.el.appendChild(h('p', 'erun-note erun-empty', 'No one is in this fight.'));
    skeletonTail(S);
  }

  // drawPool draws one side's pool with a step down and a step up. It is
  // rebuilt only when its number changes, and a pressed step keeps focus.
  function drawPool(box, which, label, value) {
    if (value === null) { box.textContent = ''; box.removeAttribute('data-sig'); return; }
    var sig = which + ':' + label + ':' + value;
    if (box.getAttribute('data-sig') === sig) return;
    var had = document.activeElement && box.contains(document.activeElement) && document.activeElement.getAttribute('data-d');
    box.setAttribute('data-sig', sig);
    box.textContent = '';
    box.appendChild(h('span', 'erun-pool-k', label));
    var down = btn('erun-step', '\u2212', 'pool', 'One less');
    down.setAttribute('data-pool', which);
    down.setAttribute('data-d', '-1');
    down.setAttribute('aria-label', 'One less: ' + label);
    down.disabled = value <= 0;
    var num = h('span', 'erun-pool-n', String(value));
    var up = btn('erun-step', '+', 'pool', 'One more');
    up.setAttribute('data-pool', which);
    up.setAttribute('data-d', '1');
    up.setAttribute('aria-label', 'One more: ' + label);
    box.appendChild(down);
    box.appendChild(num);
    box.appendChild(up);
    if (had) {
      var again = box.querySelector('[data-d="' + had + '"]');
      if (again && !again.disabled) again.focus({ preventScroll: true });
    }
  }

  // drawFilled says under the heroes' pool that a new session's first fight
  // filled it, and offers the number it stood at before.
  function drawFilled(box, run) {
    var left = run.party === null ? null : run.partyLeft;
    var sig = left === null ? '' : left + ':' + run.party;
    if (box.getAttribute('data-sig') === sig) return;
    box.setAttribute('data-sig', sig);
    box.textContent = '';
    box.hidden = left === null;
    if (left === null) return;
    box.appendChild(h('span', '', 'Filled for tonight\u2019s first fight.'));
    if (left > 0 && left !== run.party) box.appendChild(btn('erun-filled-keep', 'Keep the ' + left + ' left over', 'pool-keep'));
  }

  function drawSides(S) {
    var run = S.run, el = S.el;
    el.querySelector('.erun-name').textContent = run.name || 'Untitled encounter';
    var done = roundDone(run);
    var where = !run.side ? 'who goes first?' : done ? 'everyone has acted' : (run.side === 'heroes' ? 'heroes pick' : 'enemies pick');
    el.querySelector('.erun-round').textContent = 'Round ' + run.round + ' \u00b7 ' + where;
    var next = el.querySelector('[data-act="next-round"]');
    next.hidden = !run.side;
    next.classList.toggle('erun-go', done);
    el.querySelector('.erun-first').hidden = !!run.side;
    var live = run.lines.filter(function (l) { return !l.waiting; });
    el.querySelector('.erun-empty').hidden = live.length > 0 || run.lines.length > 0;
    var active = document.activeElement;
    var inside = active && el.contains(active);
    var keep = {};
    live.forEach(function (l) { keep[l.id] = true; });
    Object.keys(S.nodes).forEach(function (id) {
      if (!keep[id]) { S.nodes[id].remove(); delete S.nodes[id]; }
    });
    ['heroes', 'enemies'].forEach(function (sd) {
      var col = el.querySelector('.erun-side[data-side="' + sd + '"]');
      var up = run.side === sd && !done;
      col.classList.toggle('erun-up', up);
      col.querySelector('.erun-pick-now').textContent = up ? 'their pick' : '';
      if (sd === 'heroes') {
        drawPool(col.querySelector('.erun-pool'), 'party', run.partyLabel || 'Pool', run.party);
        drawFilled(col.querySelector('.erun-filled'), run);
      }
      else drawPool(col.querySelector('.erun-pool'), 'director', run.directorLabel || 'Pool', run.director);
      var list = col.querySelector('.erun-order');
      live.filter(function (l) { return sideOf(l) === sd; }).forEach(function (l, i) {
        var node = S.nodes[l.id] || (S.nodes[l.id] = makeLine(S, l));
        updateLine(S, node, l);
        if (list.children[i] !== node) list.insertBefore(node, list.children[i] || null);
      });
    });
    if (inside && active.isConnected && document.activeElement !== active) active.focus({ preventScroll: true });
    drawWaiting(S);
    var box = el.querySelector('.erun-endbox');
    box.querySelector('[data-act="end"]').hidden = S.confirmEnd;
    box.querySelector('.erun-confirm').hidden = !S.confirmEnd;
  }

  // ---------- A running scene ----------

  function sceneSkeleton(S) {
    var bar = h('div', 'erun-bar');
    bar.appendChild(h('b', 'erun-name'));
    bar.appendChild(h('span', 'erun-round', 'Scene'));
    S.el.appendChild(bar);
    S.el.appendChild(h('p', 'erun-note', 'Press Show and it lands on the players\u2019 Table, on their phones too.'));
    var list = h('ol', 'erun-shows');
    list.setAttribute('aria-label', 'Things to show');
    S.el.appendChild(list);
    S.el.appendChild(h('p', 'erun-note erun-empty', 'This scene has nothing to show. Add things in its builder.'));
    var end = h('div', 'erun-endbox');
    end.appendChild(btn('erun-end', 'End the scene', 'end'));
    var ask = h('div', 'erun-confirm');
    ask.setAttribute('role', 'group');
    ask.setAttribute('aria-label', 'End the scene');
    ask.appendChild(h('p', '', 'End this scene? What was shown stays on the players\u2019 Table for tonight.'));
    ask.appendChild(btn('erun-end erun-armed', 'End it', 'end-yes'));
    ask.appendChild(btn('', 'Keep going', 'end-no'));
    end.appendChild(ask);
    S.el.appendChild(end);
  }

  function whoGets(S, sh) {
    if (!sh.to) return 'Everyone';
    var p = (S.players || []).filter(function (x) { return x.userId === sh.to; })[0];
    return 'Only ' + (p ? p.name : 'one player');
  }

  var SHOW_KIND = { page: 'Page', reveal: 'Reveal', note: 'Note' };

  function timeOf(iso) {
    var d = new Date(iso);
    return isNaN(d.getTime()) ? '' : d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
  }

  function drawScene(S) {
    var run = S.run, el = S.el;
    el.querySelector('.erun-name').textContent = run.name || 'Untitled scene';
    el.querySelector('.erun-empty').hidden = run.shows.length > 0;
    var list = el.querySelector('.erun-shows');
    var focusId = document.activeElement && el.contains(document.activeElement) && document.activeElement.getAttribute('data-id');
    list.textContent = '';
    run.shows.forEach(function (sh) {
      var li = h('li', 'erun-show' + (sh.shownAt ? ' erun-shown' : ''));
      var txt = h('span', 'erun-pick-txt');
      txt.appendChild(h('b', '', sh.label || (sh.kind === 'note' ? 'A note' : 'A page')));
      txt.appendChild(h('span', 'erun-sub', (SHOW_KIND[sh.kind] || 'Note') + ' \u00b7 ' + whoGets(S, sh) +
        (sh.shownAt ? ' \u00b7 Shown ' + timeOf(sh.shownAt) : '')));
      li.appendChild(txt);
      var b = btn(sh.shownAt ? '' : 'erun-go', sh.shownAt ? 'Show again' : 'Show', 'show');
      b.setAttribute('data-id', sh.id);
      b.setAttribute('aria-label', (sh.shownAt ? 'Show again: ' : 'Show: ') + (sh.label || 'this'));
      li.appendChild(b);
      list.appendChild(li);
    });
    if (focusId) {
      var again = list.querySelector('[data-id="' + focusId + '"]');
      if (again) again.focus({ preventScroll: true });
    }
    el.querySelector('.erun-confirm').hidden = !S.confirmEnd;
    el.querySelector('[data-act="end"]').hidden = S.confirmEnd;
  }

  function show(S, id, b) {
    b.disabled = true;
    status(S, 'Showing\u2026');
    C.apiFetch(S.url + '/show', { method: 'POST', body: { showId: id } }).then(function (res) {
      return res.json().catch(function () { return null; }).then(function (v) {
        if (!res.ok) throw new Error((v && (v.message || v.error)) || 'It wasn\u2019t shown. Try again.');
        S.run = normaliseRun(v && v.run);
        S.base = S.run && clone(S.run);
        S.version = (v && v.version) || S.version;
        S.players = (v && v.players) || S.players;
        draw(S);
        status(S, 'Shown.');
      });
    }).catch(function (err) {
      b.disabled = false;
      status(S, err.message);
    });
  }

  function drawRun(S) {
    var run = S.run, el = S.el;
    el.querySelector('.erun-name').textContent = run.name || 'Untitled encounter';
    el.querySelector('.erun-round').textContent = run.turn ? 'Round ' + run.round : 'Not started';
    var go = el.querySelector('.erun-bar .erun-go');
    go.textContent = run.turn ? 'Next turn' : 'First turn';
    var lines = shown(run);
    go.disabled = !lines.length;
    el.querySelector('.erun-hint').hidden = !!run.turn || !lines.length;
    el.querySelector('.erun-empty').hidden = lines.length > 0 || run.lines.length > 0;

    var active = document.activeElement;
    var inside = active && el.contains(active);
    var list = el.querySelector('.erun-order');
    var keep = {};
    lines.forEach(function (l) { keep[l.id] = true; });
    Object.keys(S.nodes).forEach(function (id) {
      if (!keep[id]) { S.nodes[id].remove(); delete S.nodes[id]; }
    });
    lines.forEach(function (l, i) {
      var node = S.nodes[l.id] || (S.nodes[l.id] = makeLine(S, l));
      updateLine(S, node, l);
      if (list.children[i] !== node) list.insertBefore(node, list.children[i] || null);
    });
    if (inside && active.isConnected && document.activeElement !== active) active.focus({ preventScroll: true });

    drawWaiting(S);
    var box = el.querySelector('.erun-endbox');
    box.querySelector('[data-act="end"]').hidden = S.confirmEnd;
    box.querySelector('.erun-confirm').hidden = !S.confirmEnd;
  }

  function drawWaiting(S) {
    var run = S.run, el = S.el;
    var waiting = run.lines.filter(function (l) { return l.waiting; });
    var wait = el.querySelector('.erun-wait');
    wait.hidden = !waiting.length;
    var ul = wait.querySelector('.erun-waiting');
    ul.textContent = '';
    waiting.forEach(function (l) {
      var li = h('li', 'erun-pick');
      li.setAttribute('data-line', l.id);
      li.appendChild(h('span', 'erun-pick-txt', l.name + (l.hp.length > 1 ? ' \u00d7' + l.hp.length : '')));
      var b = btn('', 'Bring in', 'in');
      b.setAttribute('aria-label', 'Bring in ' + l.name);
      li.appendChild(b);
      ul.appendChild(li);
    });
  }

  function makeLine(S, l) {
    var li = h('li', 'erun-line');
    li.setAttribute('data-line', l.id);
    var row = h('div', 'erun-row');
    if (S.run.turns === 'sides') {
      // The mark sits where initiative would: press it when the line has
      // acted, like flipping its marker on the table. A creature with two
      // turns has one for each.
      var marks = l.twice ? h('div', 'erun-turns') : row;
      for (var t = 1; t <= (l.twice ? 2 : 1); t++) {
        var mark = h('button', 'erun-acted-btn');
        mark.type = 'button';
        mark.setAttribute('data-act', 'acted');
        mark.setAttribute('data-turn', String(t));
        mark.setAttribute('aria-label', l.twice ? l.name + ' has taken turn ' + t + ' of 2' : l.name + ' has acted');
        marks.appendChild(mark);
      }
      if (l.twice) row.appendChild(marks);
    } else {
      var init = numInput('erun-init', 'Initiative for ' + l.name, l.init);
      init.setAttribute('data-f', 'init');
      init.placeholder = '\u2013';
      row.appendChild(init);
    }
    // The boxes sit beside the name while they fit and wrap under it when
    // they don't, so a name is never squeezed to a few letters a line.
    var main = h('div', 'erun-main');
    main.appendChild(h('div', 'erun-who'));
    main.appendChild(h('div', 'erun-hp'));
    row.appendChild(main);
    var more = h('button', 'erun-more');
    more.type = 'button';
    more.setAttribute('data-act', 'more');
    more.setAttribute('aria-label', 'Hit points and conditions for ' + l.name);
    more.title = 'Hit points and conditions';
    var ic = h('i', 'fa-solid fa-ellipsis');
    ic.setAttribute('aria-hidden', 'true');
    more.appendChild(ic);
    row.appendChild(more);
    li.appendChild(row);
    return li;
  }

  function updateLine(S, li, l) {
    var now = S.run.turn === l.id;
    li.classList.toggle('erun-now', now);
    if (now) li.setAttribute('aria-current', 'true'); else li.removeAttribute('aria-current');
    var initIn = li.querySelector('.erun-init');
    if (initIn) setValue(initIn, l.init);
    li.querySelectorAll('.erun-acted-btn').forEach(function (mark) {
      var t = Number(mark.getAttribute('data-turn')), on = l.twice ? l.took >= t : l.acted;
      var wait = t === 2 && !on && mustWait(S.run, l);
      mark.setAttribute('aria-pressed', on ? 'true' : 'false');
      if (l.twice) mark.setAttribute('aria-disabled', wait ? 'true' : 'false');
      mark.title = on ? 'Acted this round. Press to take it back.'
        : wait ? 'Someone else acts first: ' + l.name + ' can\u2019t take its two turns in a row'
          : l.twice ? 'Press when ' + l.name + ' has taken turn ' + (l.took + 1) + ' of 2' : 'Press when ' + l.name + ' has acted';
    });
    li.classList.toggle('erun-acted', !!l.acted);

    var who = li.querySelector('.erun-who');
    var fold = S.folds[l.id];
    // Rebuilt only when what it shows changes: a change event can redraw
    // while Tab is moving focus into it, and a replaced button drops focus.
    var drop = dropNote(S.leaves, l);
    var sig = JSON.stringify([l.name, l.kind, l.entityId, l.hp.length, l.conds, !!fold, drop, l.squad, l.villain, l.villainMax, l.squad ? squadLeft(l) : 0]);
    if (who.getAttribute('data-sig') !== sig) {
      who.setAttribute('data-sig', sig);
      drawWho(S, who, l, fold, drop);
    }

    drawHP(li.querySelector('.erun-hp'), l);

    var open = !!S.open[l.id];
    li.querySelector('.erun-more').setAttribute('aria-expanded', open ? 'true' : 'false');
    var det = li.querySelector('.erun-detail');
    if (open && !det) det = li.appendChild(makeDetail(S, l));
    if (!open && det) { det.remove(); det = null; }
    if (det) setValue(det.querySelector('.erun-max'), l.max);
    // The fold sits last in the line, under its details.
    if (fold && li.lastChild !== fold) li.appendChild(fold);
  }

  function drawWho(S, who, l, fold, drop) {
    who.textContent = '';
    // A hero folds only in a practice whose game system can draw one.
    if (l.entityId && (l.kind === 'creature' || (S.practice && S.heroView))) {
      who.appendChild(C.CreatureFold.nameButton(l.name, !!fold, fold && fold.id, function () { toggleFold(S, l.id); }));
    } else {
      who.appendChild(h('b', 'erun-nm', l.name));
    }
    if (l.squad) {
      var left = squadLeft(l);
      who.appendChild(h('span', 'erun-x', left === l.hp.length ? 'squad of ' + l.hp.length : left + ' of ' + l.hp.length + ' left'));
    } else if (l.hp.length > 1) {
      who.appendChild(h('span', 'erun-x', '\u00d7' + l.hp.length));
    }
    if (l.villainMax > 0) who.appendChild(villainMarks(l));
    if (drop) who.appendChild(h('span', 'erun-drop' + (drop.indexOf('No ') === 0 ? '' : ' erun-has'), drop));
    l.conds.forEach(function (c) {
      var chip = h('button', 'erun-cond', c);
      chip.type = 'button';
      chip.setAttribute('data-act', 'cond-rm');
      chip.setAttribute('data-cond', c);
      chip.setAttribute('aria-label', 'Remove ' + c + ' from ' + l.name);
      chip.title = 'Remove';
      who.appendChild(chip);
    });
  }

  // villainMarks is a dot per villain action, filled once used; pressing a
  // dot marks it, pressing a used one takes it back.
  function villainMarks(l) {
    var g = h('span', 'erun-va');
    g.setAttribute('role', 'group');
    g.setAttribute('aria-label', 'Villain actions used by ' + l.name);
    g.appendChild(h('span', 'erun-va-k', 'Villain actions'));
    for (var k = 1; k <= l.villainMax; k++) {
      var used = k <= l.villain;
      var b = h('button', 'erun-va-dot' + (used ? ' erun-used' : ''));
      b.type = 'button';
      b.setAttribute('data-act', 'va');
      b.setAttribute('data-k', String(k));
      b.setAttribute('aria-pressed', used ? 'true' : 'false');
      b.setAttribute('aria-label', 'Villain action ' + k + (used ? ', used' : ''));
      g.appendChild(b);
    }
    return g;
  }

  // drawHP keeps the boxes while their number and shape hold, so a box the
  // DM is typing in is never replaced under them.
  function drawHP(box, l) {
    if (l.squad) { drawSquadHP(box, l); return; }
    var shape = l.hp.length + ':' + (l.max !== null);
    if (box.getAttribute('data-shape') !== shape) {
      box.setAttribute('data-shape', shape);
      box.textContent = '';
      l.hp.forEach(function (_, i) {
        var label = l.hp.length > 1 ? l.name + ' ' + (i + 1) + ', hit points' : l.name + ', hit points';
        var inp = numInput('erun-box', label, null);
        inp.setAttribute('data-f', 'hp');
        inp.setAttribute('data-box', String(i));
        box.appendChild(inp);
      });
      if (l.hp.length === 1 && l.max !== null) box.appendChild(h('span', 'erun-of'));
    }
    box.querySelectorAll('.erun-box').forEach(function (inp, i) {
      setValue(inp, current(l, i));
      inp.placeholder = l.max === null ? 'HP' : String(l.max);
      inp.classList.toggle('erun-down', isDown(l, i));
    });
    var of = box.querySelector('.erun-of');
    if (of) of.textContent = '/' + l.max;
  }

  // drawSquadHP is a squad's one shared box, out of every copy's Stamina.
  function drawSquadHP(box, l) {
    var full = squadFull(l);
    var shape = 'squad:' + (full !== null);
    if (box.getAttribute('data-shape') !== shape) {
      box.setAttribute('data-shape', shape);
      box.textContent = '';
      var inp = numInput('erun-box erun-pool-box', l.name + ', the squad\u2019s Stamina', null);
      inp.setAttribute('data-f', 'pool');
      box.appendChild(inp);
      if (full !== null) box.appendChild(h('span', 'erun-of'));
    }
    var b = box.querySelector('.erun-box');
    setValue(b, squadNow(l));
    b.placeholder = full === null ? 'HP' : String(full);
    b.classList.toggle('erun-down', squadLeft(l) === 0);
    var of = box.querySelector('.erun-of');
    if (of) of.textContent = '/' + full;
  }

  function makeDetail(S, l) {
    var d = h('div', 'erun-detail');
    var lab = h('label', 'erun-field');
    lab.appendChild(h('span', '', l.hp.length > 1 ? 'Full hit points, each' : 'Full hit points'));
    var max = numInput('erun-max', '', l.max);
    max.removeAttribute('aria-label');
    max.setAttribute('data-f', 'max');
    lab.appendChild(max);
    d.appendChild(lab);
    var add = h('div', 'erun-condadd');
    var inp = h('input', 'erun-condin');
    inp.type = 'text';
    inp.maxLength = LIM.cond;
    inp.setAttribute('autocomplete', 'off');
    inp.setAttribute('list', S.listId);
    inp.setAttribute('aria-label', 'Add a condition to ' + l.name);
    inp.placeholder = S.conds.length ? 'Add a condition' : 'Add a condition (type it)';
    add.appendChild(inp);
    add.appendChild(btn('', 'Add', 'cond-add'));
    d.appendChild(add);
    return d;
  }

  function toggleFold(S, id) {
    var l = lineOf(S, id);
    if (!l) return;
    if (S.folds[id]) {
      C.CreatureFold.dispose(S.folds[id]);
      delete S.folds[id];
    } else {
      var hero = l.kind === 'hero';
      S.folds[id] = C.CreatureFold.build({
        campaignId: S.cid, entityId: l.entityId, name: l.name,
        statBlocks: hero ? (S.heroView ? [S.heroView] : []) : S.blocks,
        practice: S.practice
      });
    }
    draw(S);
    var li = S.nodes[id], b = li && li.querySelector('.cf-name');
    if (b) b.focus({ preventScroll: true });
  }

  function lineOf(S, id) {
    var ls = (S.run && S.run.lines) || [];
    for (var i = 0; i < ls.length; i++) if (ls[i].id === id) return ls[i];
    return null;
  }

  // ---------- Events ----------
  function lineId(t) {
    var li = t.closest('[data-line]');
    return li ? li.getAttribute('data-line') : '';
  }

  function onChange(S, e) {
    var t = e.target, f = t.getAttribute && t.getAttribute('data-f');
    if (!f || !S.run) return;
    var id = lineId(t), l = lineOf(S, id);
    if (!l) return;
    var v, next;
    if (f === 'init') {
      v = parseNum(t.value, LIM.initLo, LIM.initHi);
      if (v !== undefined && v !== l.init) next = setInit(S.run, id, v);
      if (v === undefined) t.value = l.init === null ? '' : String(l.init);
    } else if (f === 'hp') {
      var i = parseInt(t.getAttribute('data-box'), 10);
      v = parseNum(t.value, -LIM.hp, LIM.hp);
      // Typing the full number back reads as untouched.
      if (v !== undefined && v !== null && v === l.max) v = null;
      if (v !== undefined && v !== l.hp[i]) next = setHP(S.run, id, i, v);
      if (v === undefined) t.value = current(l, i) === null ? '' : String(current(l, i));
    } else if (f === 'pool') {
      v = parseNum(t.value, -LIM.hp, LIM.hp * LIM.creatures);
      if (v !== undefined && v !== null && v === squadFull(l)) v = null;
      if (v !== undefined && v !== l.pool) next = setSquadPool(S.run, id, v);
      if (v === undefined) t.value = squadNow(l) === null ? '' : String(squadNow(l));
    } else if (f === 'max') {
      v = parseNum(t.value, 0, LIM.hp);
      if (v !== undefined && v !== l.max) next = setMax(S.run, id, v);
      if (v === undefined) t.value = l.max === null ? '' : String(l.max);
    }
    if (next) change(S, next);
    else draw(S);
  }

  function onKey(S, e) {
    var planBox = S.plan && S.el.querySelector('.erun-plan');
    if (e.key === 'Escape' && planBox && planBox.contains(e.target)) {
      e.preventDefault();
      e.stopPropagation();
      togglePlan(S);
      return;
    }
    if (e.key !== 'Enter') return;
    var t = e.target;
    if (t.classList.contains('erun-condin')) {
      e.preventDefault();
      addFrom(S, t);
    } else if (t.getAttribute('data-f')) {
      e.preventDefault();
      onChange(S, { target: t });
    }
  }

  function addFrom(S, input) {
    var id = lineId(input);
    if (!input.value.trim()) return;
    change(S, addCond(S.run, id, input.value));
    input.value = '';
    input.focus({ preventScroll: true });
  }

  function onClick(S, e) {
    var b = e.target.closest('[data-act]');
    if (!b || !S.el.contains(b)) return;
    var act = b.getAttribute('data-act'), id = lineId(b);
    if (act === 'retry') { S.loaded = false; S.failed = false; draw(S); load(S, ''); return; }
    if (act === 'start') { start(S, b.getAttribute('data-id'), b); return; }
    if (act === 'practice') { practise(S, { encounterId: b.getAttribute('data-id') }, b); return; }
    if (act === 'again') { practise(S, { creatureId: S.creature }, b); return; }
    if (act === 'practice-replace' && S.askReplace) {
      var body = S.askReplace.body;
      body.replace = true;
      practise(S, body, b);
      return;
    }
    if (act === 'to-real') {
      // The practice's last change is saved to the practice first; load then
      // moves the tab to the fight. The practice stays, and the Fight tab
      // comes back to it after the fight.
      b.disabled = true;
      save(S).then(function () {
        if (S.gone) return null;
        if (S.dirty) { b.disabled = false; return null; }
        S.realOn = false;
        return load(S, '', true);
      });
      return;
    }
    if (act === 'practice-keep') {
      S.askReplace = null;
      S.mine = false;
      // The open practice may be another fight's; a practice mount shows it.
      if (S.only) { S.over = false; load(S, PRACTICE_ON, true); } else { load(S, '', true); }
      return;
    }
    if (act === 'open-fight') { openFight(S, b, b.getAttribute('data-page'), false); return; }
    if (act === 'plan') { togglePlan(S); return; }
    if (act === 'plan-on') { openFight(S, b, b.getAttribute('data-page'), true); return; }
    if (act === 'fights-all') { S.showAll = !S.showAll; draw(S); focusSel(S, '[data-act="fights-all"]'); return; }
    if (act === 'report-done') {
      S.report = null; S.award = null;
      if (S.held) { S.held = false; load(S, '', true); return; }
      draw(S); return;
    }
    if (act === 'award') { award(S); return; }
    if (!S.run) return;
    if (act === 'show') { show(S, b.getAttribute('data-id'), b); return; }
    if (act === 'first') {
      change(S, pickFirst(S.run, b.getAttribute('data-side')));
      focusSel(S, '.erun-side.erun-up .erun-acted-btn');
      return;
    }
    if (act === 'acted') {
      var was = lineOf(S, id);
      var on = b.getAttribute('aria-pressed') === 'true';
      if (was && !on && mustWait(S.run, was)) { status(S, b.title + '.'); return; }
      if (was) { change(S, markActed(S.run, id, !on)); status(S, ''); }
      return;
    }
    if (act === 'next-round') {
      change(S, nextRound(S.run));
      var grew = S.run.directorGrows && S.run.director !== null;
      status(S, 'Round ' + S.run.round + '.' + (grew ? ' ' + (S.run.directorLabel || 'The pool') + ' is ' + S.run.director + '.' : ''));
      focusSel(S, '.erun-side.erun-up .erun-acted-btn');
      return;
    }
    if (act === 'pool') {
      var which = b.getAttribute('data-pool'), cur = which === 'party' ? S.run.party : S.run.director;
      if (cur !== null) change(S, setPool(S.run, which, cur + parseInt(b.getAttribute('data-d'), 10)));
      return;
    }
    if (act === 'lost-ok') { S.lost = []; drawLost(S); return; }
    if (act === 'pool-keep') {
      if (S.run.partyLeft === null) return;
      change(S, setPool(S.run, 'party', S.run.partyLeft));
      status(S, (S.run.partyLabel || 'The pool') + ': ' + S.run.party + ', as before.');
      focusSel(S, '.erun-side[data-side="heroes"] .erun-pool [data-d="1"]');
      return;
    }
    if (act === 'va') {
      var k = b.getAttribute('data-k');
      change(S, markVillain(S.run, id, parseInt(k, 10)));
      var dot = S.nodes[id] && S.nodes[id].querySelector('[data-act="va"][data-k="' + k + '"]');
      if (dot) dot.focus({ preventScroll: true });
      return;
    }
    if (act === 'next') {
      change(S, nextTurn(S.run));
      var now = S.nodes[S.run.turn];
      if (now && now.scrollIntoView) now.scrollIntoView({ block: 'nearest' });
    } else if (act === 'more') {
      S.open[id] = !S.open[id];
      draw(S);
      var max = S.open[id] && S.nodes[id] && S.nodes[id].querySelector('.erun-max');
      if (max) max.focus({ preventScroll: true });
    } else if (act === 'cond-add') {
      var inp = S.nodes[id] && S.nodes[id].querySelector('.erun-condin');
      if (inp) addFrom(S, inp);
    } else if (act === 'cond-rm') {
      change(S, removeCond(S.run, id, b.getAttribute('data-cond')));
      var more = S.nodes[id] && S.nodes[id].querySelector('.erun-more');
      if (more) more.focus({ preventScroll: true });
    } else if (act === 'in') {
      change(S, bringIn(S.run, id));
    } else if (act === 'end') {
      S.confirmEnd = true;
      draw(S);
      S.el.querySelector('[data-act="end-no"]').focus({ preventScroll: true });
    } else if (act === 'end-no') {
      S.confirmEnd = false;
      draw(S);
      S.el.querySelector('[data-act="end"]').focus({ preventScroll: true });
    } else if (act === 'end-yes') {
      end(S, b);
    }
  }

  // practise starts the viewer's practice of a fight or a creature. One is
  // open per person, so a second asks before it replaces the first.
  function practise(S, body, b) {
    if (b) b.disabled = true;
    S.report = null;
    S.award = null;
    S.held = false;
    // starting lets the drawer wait for this before it ends what it began;
    // mine says this mount began the open practice, and only then may it end it.
    S.starting = C.apiFetch(S.purl, { method: 'POST', body: body }).then(function (res) {
      if (res.status === 409 && !body.replace) {
        S.askReplace = { body: body };
        // A practice-only mount asks before it has read anything.
        S.loaded = true;
        if (b) b.disabled = false;
        draw(S);
        focusSel(S, '[data-act="practice-replace"]');
        return null;
      }
      if (!res.ok) throw new Error('HTTP ' + res.status);
      S.mine = true;
      return res.json().then(function (v) {
        if (S.gone) return;
        S.askReplace = null;
        S.over = false;
        S.confirmEnd = false;
        setPractice(S, true);
        take(S, v);
        status(S, PRACTICE_ON);
      });
    }).catch(function () {
      if (b) b.disabled = false;
      if (S.only && !S.run) { S.loaded = true; S.failed = true; draw(S); return; }
      status(S, 'Couldn\u2019t start the practice. Try again.');
    });
  }

  function start(S, encounterId, b) {
    b.disabled = true;
    S.over = false;
    S.report = null;
    S.award = null;
    S.held = false;
    C.apiFetch(S.url, { method: 'POST', body: { encounterId: encounterId } }).then(function (res) {
      if (res.status === 409) return load(S, 'A fight was already on, so this is that one.', true);
      if (!res.ok) throw new Error('HTTP ' + res.status);
      return load(S, 'The fight is on.', true);
    }).catch(function () {
      b.disabled = false;
      status(S, 'Couldn\u2019t start the fight. Try again.');
    });
  }

  // end saves the last change first, since a box set to 0 a moment ago is
  // what makes that creature drop its spoils; a save that fails stops the
  // end, so the fight isn't over on numbers the server never got.
  function end(S, b) {
    if (S.practice) { endPractice(S, b); return; }
    var scene = !!(S.run && S.run.kind === 'scene');
    var won = awardFor(S.run);
    b.disabled = true;
    save(S).then(function () {
      if (S.dirty || S.lost.length) throw new Error('unsaved');
      return C.apiFetch(S.url, { method: 'DELETE' });
    }).then(function (res) {
      if (!res.ok && res.status !== 404) throw new Error('HTTP ' + res.status);
      return res.status === 404 ? null : res.json().catch(function () { return null; });
    }).then(function (rep) {
      S.report = rep && Array.isArray(rep.lines) && rep.lines.length ? rep : null;
      S.award = won;
      return load(S, scene ? 'The scene is over.' : 'The fight is over.', true);
    }).catch(function () {
      b.disabled = false;
      status(S, 'Couldn\u2019t end the fight. Try again.');
    });
  }
  // endPractice drops the practice. Nothing it did is kept, so there is no
  // report and no award; the Fight tab goes back to the list of fights.
  function endPractice(S, b) {
    b.disabled = true;
    clearTimeout(S.timer);
    S.timer = 0;
    S.dirty = false;
    var wait = (S.saving || Promise.resolve()).catch(function () {});
    wait.then(function () {
      return C.apiFetch(S.purl, { method: 'DELETE' });
    }).then(function (res) {
      if (!res.ok && res.status !== 404) throw new Error('HTTP ' + res.status);
      S.lost = [];
      S.over = true;
      S.mine = false;
      if (S.only) {
        S.run = null;
        S.confirmEnd = false;
        draw(S);
        status(S, '');
        focusSel(S, '[data-act="again"]');
        return null;
      }
      setPractice(S, false);
      return load(S, '', true);
    }).catch(function () {
      b.disabled = false;
      status(S, 'Couldn\u2019t end the practice. Try again.');
    });
  }
})();
