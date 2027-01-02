/**
 * hero_hands.js - the hero creator's hands-on look: the hero stands in the
 * middle with a place for every part, and the pieces sit in a list beside it,
 * to be dragged on, or added with a plus or the keyboard.
 *
 * window.ChronicleHeroHands(Stage, kit) returns a subclass of the stage look.
 * hero_creator.js hands a mounted creator over to it when the plan carries
 * `build` (a system's creator_build, docs/system-hero-builder.md); without that
 * the steps stay. The plan, the rules, drafts, own entries and saving are still
 * the creator's: this file draws them another way and adds
 * - change(): the one way a pick changes, so Undo takes back exactly one thing;
 * - fill(): what the book suggests with a piece, only into places still empty
 *   and only what this player may simply take;
 * - the hero's sheet so far, worked out by the server and drawn by the system's
 *   own widget.
 * Carrying pieces is hero_hands_drag.js. Styles are hero_hands.css.
 */
(function () {
  'use strict';

  var HERE = document.currentScript ? document.currentScript.src : '';
  var PIECES = HERE.replace(/js\/[^/]*$/, 'img/hands/pieces.webp');
  // The kinds of thing a pick gives that are one pool whatever gave them, so
  // each is one list; an ability belongs to the choice that asked for it.
  var POOLS = ['skill', 'language', 'perk'];
  var NOUNS = { skill: ['skill', 'skills'], language: ['language', 'languages'], perk: ['perk', 'perks'] };
  // The places of hands/pieces.webp, four across.
  var PIECE = { fire: 4, cold: 5, lightning: 6, acid: 7, poison: 7, psychic: 8, corruption: 9, holy: 10, sonic: 12 };
  var GROUP = { crafting: 16, exploration: 17, interpersonal: 18, intrigue: 19, lore: 20 };
  var SHEET_WAIT = 180, HISTORY = 100;

  window.ChronicleHeroHands = function (Stage, kit) {
    var esc = kit.esc, lower = kit.lower, cap = kit.cap, an = kit.an, plain = kit.plain, buyList = kit.buyList, qa = kit.qa, I = kit.I, ms = kit.ms, gm = kit.gm;
    var base = Stage.prototype;
    function Hands(root) { Stage.call(this, root); this.begin(); }
    Hands.prototype = Object.create(base);
    Hands.prototype.constructor = Hands;
    var P = Hands.prototype;

    // The name the system's own tables know an entry by.
    function printed(c) { return c.standsFor || c.name; }
    function same(a, b) { return lower(a) === lower(b); }
    // Inside an outside app's window, which can't take a picture file.
    function framed() { return !!(window.Chronicle && window.Chronicle.embed); }
    function has(list, n) { return list.some(function (x) { return same(x, n); }); }
    function listing(a) { return a.length < 2 ? a.join('') : a.slice(0, -1).join(', ') + ' and ' + a[a.length - 1]; }
    function some(a) { return listing(a.length > 3 ? a.slice(0, 2).concat(a.length - 2 + ' more') : a); }
    function plural(w) { return /(s|x|ch|sh)$/i.test(w) ? w + 'es' : /[^aeiou]y$/i.test(w) ? w.slice(0, -1) + 'ies' : w + 's'; }
    function signed(v) { return v < 0 ? '−' + -v : v > 0 ? '+' + v : '0'; }
    function fa(name) { return '<i class="fa-solid fa-' + name + '" aria-hidden="true"></i>'; }
    function word(list, text, cls) { return '<button type="button" class="hh-word' + (cls ? ' ' + cls : '') + '" data-hh-go="' + esc(list) + '">' + text + '</button>'; }

    P.begin = function () {
      this.undo = []; this.redo = [];
      this.list = ''; this.openKey = ''; this.openEntry = null;
      this.note = ''; this.noteUndo = false; this.leftOpen = false;
      this.trayAt = 'half';
      this.items = [];
      this.mode = 'list';
      try { this.borderLib = JSON.parse(this.root.getAttribute('data-borders') || 'null') || {}; } catch (e) { this.borderLib = {}; }
      this.wireHands();
    };

    // --- What the hero holds -----------------------------------------------

    P.mainKey = function () {
      var n = this.plan.numbers && this.plan.numbers.characteristics, pic = this.plan.build.picture;
      return n && n.step || pic && pic.field || '';
    };
    P.asksOf = function (kind) { return this.plan.steps.filter(function (st) { return st.levelAsk && st.levelAsk.kind === kind; }); };
    P.chosen = function (kind) {
      var self = this, out = [];
      this.asksOf(kind).forEach(function (st) { out = out.concat(self.namesOf(st.fieldKey)); });
      return out;
    };
    // What the picks give outright of one kind: the entry it came from, by name.
    P.givenOf = function (kind) {
      var self = this, out = {};
      this.plan.steps.forEach(function (st) {
        self.grantEntries(st).forEach(function (c) {
          kit.grantList(c, st.grants).forEach(function (g) {
            if (kit.grantKind(st, g) === kind) kit.grantOpts(g.gives).forEach(function (o) { out[lower(o.name)] = out[lower(o.name)] || { name: o.name, by: c.name, option: o }; });
          });
        });
      });
      return out;
    };
    P.setNames = function (st, names) {
      if (names.length) this.picks[st.fieldKey] = { name: names.join(', '), options: [] }; else delete this.picks[st.fieldKey];
    };
    // Gives a name to a choice of its kind that allows it, moving earlier
    // answers between choices when that makes room. only keeps to one choice,
    // drop is an answer on its way out, dry just asks.
    P.assign = function (kind, name, o) {
      o = o || {};
      var self = this, asks = o.only ? [o.only] : this.asksOf(kind), hold = {};
      asks.forEach(function (st) { hold[st.fieldKey] = self.namesOf(st.fieldKey).filter(function (n) { return !o.drop || !same(n, o.drop); }); });
      function put(n, seen) {
        for (var i = 0; i < asks.length; i++) {
          var st = asks[i], at = hold[st.fieldKey];
          if (seen[st.fieldKey] || !st.choices.some(function (c) { return same(c.name, n); })) continue;
          seen[st.fieldKey] = true;
          if (at.length < st.levelAsk.count) { at.push(n); return true; }
          for (var j = 0; j < at.length; j++) if (put(at[j], seen)) { at[j] = n; return true; }
        }
        return false;
      }
      if (!put(name, {})) return false;
      if (!o.dry) asks.forEach(function (st) { self.setNames(st, hold[st.fieldKey]); });
      return true;
    };
    // Every name on the hero, so a change can say what came and what went.
    P.inventory = function () {
      var self = this, out = [];
      this.plan.steps.forEach(function (st) {
        self.namesOf(st.fieldKey).forEach(function (n) { out.push({ name: n, kind: st.levelAsk ? st.levelAsk.kind : 'step', st: st }); });
        var p = self.picks[st.fieldKey];
        (p && p.options || []).forEach(function (n) { out.push({ name: n, kind: 'trait', st: st }); });
      });
      return out;
    };
    // Runs a change to the picks and puts the answers back after it: the
    // choices a pick asks are numbered afresh when the picks change, so an
    // answer goes to the same choice when it is still there, else to another
    // that allows it.
    P.keepAnswers = function (fn) {
      var self = this, kept = [];
      function sig(st) { var a = st.levelAsk; return a.id + '|' + st.levelBy + '|' + a.src; }
      this.plan.steps.forEach(function (st) {
        if (!st.levelAsk) return;
        self.namesOf(st.fieldKey).forEach(function (n) { kept.push({ sig: sig(st), kind: st.levelAsk.kind, name: n }); });
        delete self.picks[st.fieldKey];
      });
      fn();
      this.scrub();
      kept.forEach(function (k) {
        if (self.givenOf(k.kind)[lower(k.name)] || has(self.chosen(k.kind), k.name)) return;
        var home = self.asksOf(k.kind).filter(function (st) { return sig(st) === k.sig; })[0];
        if (!(home && self.assign(k.kind, k.name, { only: home }))) self.assign(k.kind, k.name);
      });
    };

    // --- Changes, and taking them back --------------------------------------

    // Names and words typed about the hero are not in it: a step back through
    // the pieces never undoes writing.
    P.snap = function () {
      var c = this.chars;
      return JSON.stringify({ picks: this.picks, buys: this.buys, skipped: this.skipped, chars: c && { of: c.of, arr: c.arr, place: c.place, held: null, up: c.up } });
    };
    P.restoreSnap = function (s) {
      var d = JSON.parse(s), all = d.picks, self = this;
      this.picks = {};
      Object.keys(all).forEach(function (k) { if (k.indexOf(kit.levelKey) !== 0) self.picks[k] = all[k]; });
      this.syncLevelSteps();
      Object.keys(all).forEach(function (k) { if (self.stepByKey(k)) self.picks[k] = all[k]; });
      this.buys = d.buys; this.skipped = d.skipped; this.chars = d.chars;
    };
    P.change = function (fn) {
      var was = this.snap(), said = fn.call(this);
      if (this.snap() === was) return false;
      this.undo.push(was);
      if (this.undo.length > HISTORY) this.undo.shift();
      this.redo = [];
      this.save();
      this.tell(said, true);
      this.redraw();
      return true;
    };
    P.stepBack = function (back) {
      var from = back ? this.undo : this.redo, to = back ? this.redo : this.undo;
      if (!from.length || this.own) return;
      to.push(this.snap());
      this.restoreSnap(from.pop());
      this.save();
      this.tell(back ? 'Undone.' : 'Done again.', false);
      this.redraw();
    };
    // While a piece is only held over the hero nothing is kept.
    P.save = function () { if (!this.trying) base.save.call(this); };
    // The figures as they would be with a piece on.
    P.peek = function (it, over) {
      var was = this.snap(), out;
      this.trying = true;
      try { this.put(it, over); out = this.stats(); } finally { this.restoreSnap(was); this.trying = false; }
      return out;
    };
    P.tell = function (t, undo) {
      this.note = t || ''; this.noteUndo = !!undo;
      if (t) this.say(t);
      this.paintFoot();
    };

    // A piece is { t: 'pick'|'buy'|'ans'|'score', st, c, name, ... }.
    // A list only the Director changes on a hero already made (its abilities).
    P.stuck = function (kind) { return !!(this.rebuild && kind && this.preload && has(this.preload.fixed || [], kind)); };
    P.stuckWhy = function (st, kind) { return 'A hero already made keeps its ' + (NOUNS[kind] || st.levelNoun)[1] + '. Ask your ' + gm() + ' to change them on its page'; };
    P.isOn = function (it) {
      if (it.t === 'pick') return has(this.namesOf(it.st.fieldKey), it.name);
      if (it.t === 'buy') return has(this.mine(it.st.fieldKey, it.c), it.name);
      if (it.t === 'ans') return it.only ? has(this.namesOf(it.only.fieldKey), it.name) || !!this.givenOf(it.kind)[lower(it.name)] : has(this.chosen(it.kind), it.name) || !!this.givenOf(it.kind)[lower(it.name)];
      return false;
    };
    P.givenBy = function (it) { var g = it.t === 'ans' && this.givenOf(it.kind)[lower(it.name)]; return g ? g.by : ''; };
    P.left = function (st, c, bl) { return bl.budget - this.spent(st.fieldKey, c, bl); };
    // Why a piece can't go on, in the player's words; empty when it can.
    P.refuse = function (it, over) {
      if (it.t === 'score') return '';
      var by = this.givenBy(it);
      if (it.t === 'ans' && this.stuck(it.kind)) return this.stuckWhy(it.st, it.kind);
      if (this.isOn(it)) return 'You already have ' + it.name + (by ? ', from ' + by : '');
      if (it.t === 'pick') {
        if (this.locked(it.st)) return 'Your ' + gm() + ' set the ' + lower(it.st.label) + ' for everyone';
        return this.stepState(it.st) === 'unused' ? this.unusedLine(it.st).replace(/\.$/, '') : '';
      }
      if (it.t === 'buy') {
        var left = this.left(it.st, it.c, it.bl);
        return it.cost > left ? it.name + ' costs ' + it.cost + (it.cost === 1 ? ' point' : ' points') + ' and you have ' + (left || 'none') + ' left' : '';
      }
      if (this.assign(it.kind, it.name, { only: it.only, drop: over && over.name, dry: true }) || this.trades(it)) return '';
      if (it.only) return 'All ' + it.only.levelAsk.count + ' of those picks are used. Drop it on the one to replace';
      return 'Every ' + it.kind + ' pick that allows ' + it.name + ' is used. Take one off first';
    };
    // A choice of one simply trades what it holds.
    P.trades = function (it) { return it.only && it.only.levelAsk.count === 1 ? this.namesOf(it.only.fieldKey)[0] || '' : ''; };

    // Puts a piece on and says what happened. Looking at a piece over the hero
    // runs the same code.
    P.put = function (it, over) {
      var self = this, was = over ? over.name : '', before = this.inventory(), skipped = [];
      if (it.t === 'score') {
        var a = this.chars.place[it.key];
        this.chars.place[it.key] = this.chars.place[over.key]; this.chars.place[over.key] = a;
        return it.label + ' and ' + over.label + ' changed places.';
      }
      if (it.t === 'buy') this.mine(it.st.fieldKey, it.c).push(it.name);
      else if (it.t === 'ans') {
        if (!this.assign(it.kind, it.name, { only: it.only, drop: was })) { was = this.trades(it); this.assign(it.kind, it.name, { only: it.only, drop: was }); }
      } else {
        this.keepAnswers(function () { was = self.setPick(it.st, it.c, over); });
        skipped = this.fill(it.st, it.c);
      }
      var after = this.inventory();
      function without(a, b) { return a.filter(function (x) { return !b.some(function (y) { return same(x.name, y.name); }); }); }
      var got = without(after, before).filter(function (x) { return !same(x.name, it.name) && !self.stuck(x.kind); });
      var gone = without(before, after).filter(function (x) { return !same(x.name, was) && !self.stuck(x.kind) && !(self.givenOf(x.kind) || {})[lower(x.name)]; });
      var said = it.name + (was ? (got.length ? ', instead of ' + was + ',' : ' instead of ' + was) : got.length ? '' : ' is on') + (got.length ? ' came with ' + this.gotWords(got) : '') + '.';
      if (gone.length) said += ' ' + cap(some(gone.map(function (x) { return x.name; }))) + ' went back to the list.';
      return said + (skipped.length ? ' ' + skipped.join(' ') : '');
    };
    // Steps and traits by name; skills, abilities and the like as a count.
    P.gotWords = function (got) {
      var out = [], n = {}, order = [];
      got.forEach(function (x) {
        if (x.kind === 'step') out.push(x.st.parent ? x.name : 'the ' + x.name + ' ' + lower(x.st.label));
        else if (x.kind === 'trait') out.push(x.name);
        else { if (!n[x.kind]) { n[x.kind] = 0; order.push(x); } n[x.kind]++; }
      });
      order.forEach(function (x) { var w = NOUNS[x.kind] || x.st.levelNoun; out.push(n[x.kind] + ' ' + w[n[x.kind] === 1 ? 0 : 1]); });
      return listing(out);
    };
    // Makes an entry the step's pick; returns the one that made way.
    P.setPick = function (st, c, over) {
      var k = st.fieldKey, names = this.namesOf(k), was = '';
      delete this.skipped[k];
      if (!st.multi) {
        was = names[0] || '';
        // What was bought from the old pick is there again if it comes back.
        if (was) this.buys[k + '|' + lower(was)] = this.picks[k].options || [];
        this.picks[k] = { name: c.name, options: this.mine(k, c) };
        return was;
      }
      if (over) { was = over.name; names = names.map(function (n) { return same(n, was) ? c.name : n; }); }
      else { if (names.length >= this.multiMax(st)) was = names.pop(); names.push(c.name); }
      this.setNames(st, names);
      return was;
    };
    P.takeOff = function (it) {
      var self = this, before = this.inventory();
      if (it.t === 'buy') { var m = this.mine(it.st.fieldKey, it.c); m.splice(m.indexOf(it.name), 1); }
      else if (it.t === 'ans') (it.only ? [it.only] : this.asksOf(it.kind)).forEach(function (st) { self.setNames(st, self.namesOf(st.fieldKey).filter(function (n) { return !same(n, it.name); })); });
      else this.keepAnswers(function () {
        var k = it.st.fieldKey, p = self.picks[k];
        if (!it.st.multi && p) self.buys[k + '|' + lower(p.name)] = p.options || [];
        self.setNames(it.st, self.namesOf(k).filter(function (n) { return !same(n, it.name); }));
      });
      var now = this.inventory(), gone = before.filter(function (x) { return !same(x.name, it.name) && !self.stuck(x.kind) && !now.some(function (y) { return same(x.name, y.name); }); });
      return it.name + ' went back to the list' + (gone.length ? ', and so did ' + some(gone.map(function (x) { return x.name; })) : '') + '.';
    };

    // --- What the book suggests with a piece --------------------------------

    // Fills what is still empty from the system's suggestions for an entry, and
    // returns a line for each suggestion the Director's rules keep back. A
    // campaign's own entry has none unless it replaces one of the system's, and
    // one that waits for a yes brings none.
    P.fill = function (st, c) {
      var self = this, out = [], all = this.plan.build.suggest, sug = all && all[st.fieldKey] && all[st.fieldKey][printed(c)] || {}, asks = !this.practice && !this.tryout;
      if (c.source === 'campaign' && !c.standsFor || asks && c.state === 'ask_first') return out;
      function usable(e, name) {
        if (!e) { out.push(name + ' isn’t offered here, so it was left out.'); return false; }
        if (asks && (e.state === 'ask_first' || e.state === 'not_offered')) { out.push(name + ' needs your ' + gm() + '’s yes, so it was left for you to ask for.'); return false; }
        return true;
      }
      var bl = buyList(c.properties), mine = bl && this.mine(st.fieldKey, c);
      if (bl && !mine.length) this.buySuggested(st, c, bl);
      this.plan.steps.forEach(function (to) {
        var names = !to.levelAsk && sug[to.fieldKey];
        if (!names || self.stepState(to) !== 'open' || self.namesOf(to.fieldKey).length) return;
        names.forEach(function (n) {
          if (self.namesOf(to.fieldKey).length >= self.multiMax(to)) return;
          var e = self.choice(to.fieldKey, n) || to.choices.filter(function (x) { return same(printed(x), n); })[0];
          if (usable(e, n)) self.keepAnswers(function () { self.setPick(to, e); });
        });
      });
      ['ability'].concat(POOLS).forEach(function (kind) {
        // A class taken off and put back finds the hero's own again.
        if (self.stuck(kind)) { ((self.held0 || {})[kind] || []).forEach(function (h) { if (!has(self.chosen(kind), h.name)) self.assign(kind, h.name); }); return; }
        (sug[kind] || []).forEach(function (n) {
          if (!self.givenOf(kind)[lower(n)] && !has(self.chosen(kind), n)) self.assign(kind, n);
        });
      });
      if (st.fieldKey === this.mainKey() && Object.keys(sug).length && !this.numbersState()) this.numbersChoose(0);
      return out;
    };

    P.buySuggested = function (st, c, bl) {
      var self = this, mine = this.mine(st.fieldKey, c);
      (Array.isArray(c.properties.quick_build) ? c.properties.quick_build : []).forEach(function (n) {
        var t = bl.items.filter(function (x) { return String(n).indexOf(x.name) === 0; })[0];
        if (t && !has(mine, t.name) && t.cost <= self.left(st, c, bl)) mine.push(t.name);
      });
    };

    // --- What is still to choose --------------------------------------------

    P.missing = function () {
      var self = this, out = [], open = {};
      this.plan.steps.forEach(function (st) {
        var k = st.fieldKey, names = self.namesOf(k);
        if (st.levelAsk) {
          var short = st.levelAsk.count - names.length, kind = st.levelAsk.kind;
          if (short <= 0 || self.stuck(kind)) return;
          if (POOLS.indexOf(kind) >= 0) { if (!open[kind]) { open[kind] = { n: 0, list: 'k:' + kind }; out.push(open[kind]); } open[kind].n += short; open[kind].w = open[kind].n + ' ' + NOUNS[kind][open[kind].n === 1 ? 0 : 1]; return; }
          var w = (st.levelAsk.grant && st.levelAsk.short !== st.levelBy ? st.levelAsk.short + ' ' : '') + st.levelNoun[short === 1 ? 0 : 1];
          out.push({ w: short === 1 ? an(w) + ' ' + w : short + ' ' + w, list: 'a:' + st.levelAsk.id });
          return;
        }
        if (self.stepState(st) !== 'open' || self.skipped[k]) return;
        var need = self.multiMax(st) - names.length, lbl = lower(st.label);
        if (need > 0 && (names.length || st.parent || !self.optional(st))) out.push({ w: need === 1 ? an(lbl) + ' ' + lbl : need + ' ' + plural(lbl), list: 's:' + k });
        var e = names.length && self.pickedAt(k), bl = e && buyList(e.properties), left = bl ? self.left(st, e, bl) : 0;
        if (left > 0 && bl.items.some(function (it) { return it.cost <= left && !has(self.mine(k, e), it.name); })) out.push({ w: left + ' ' + lower(kit.words(bl.budgetKey)).replace(/s$/, left === 1 ? '' : 's'), list: 'buy:' + k });
      });
      if (this.hasNumbers()) {
        var info = this.numbersInfo();
        if (info.entry && info.arrays.length && !this.numbersPlaced() && !(this.preload && this.preload.scores)) out.push({ w: lower(info.def.label || 'characteristics'), list: 'num' });
      }
      if (!this.rebuild && !this.name.trim()) out.push({ w: 'a name', list: 'name' });
      return out;
    };

    // --- The lists ----------------------------------------------------------

    P.tabs = function () {
      var self = this, main = this.mainKey(), origin = [], cls = [], abil = [], known = [], grants = false, leans = {};
      if (main) leans[main] = true;
      this.plan.steps.forEach(function (st) {
        grants = grants || !!st.grants;
        if (st.levelAsk) {
          if (POOLS.indexOf(st.levelAsk.kind) < 0) abil.push({ id: 'a:' + st.levelAsk.id, label: st.levelAsk.grant && st.levelAsk.short !== st.levelBy ? cap(st.levelAsk.short) : st.label });
          return;
        }
        if (st.parent && leans[st.parent] || (st.countFrom || []).some(function (c) { return leans[c.step]; })) leans[st.fieldKey] = true;
        var to = leans[st.fieldKey] ? cls : origin, state = self.stepState(st), e = self.pickedAt(st.fieldKey), bl = e && buyList(e.properties);
        if (state !== 'open') return;
        to.push({ id: 's:' + st.fieldKey, label: self.childWord(st) });
        if (bl) to.push({ id: 'buy:' + st.fieldKey, label: cap(lower(kit.words(bl.key)).split(' ').pop()) });
        if (st.fieldKey === main && self.hasNumbers()) to.push({ id: 'num', label: self.numbersDef().label || 'Characteristics' });
      });
      POOLS.forEach(function (k) { if (self.asksOf(k).length || Object.keys(self.givenOf(k)).length) known.push({ id: 'k:' + k, label: cap(NOUNS[k][1]) }); });
      var ms2 = this.stepByKey(main), t = [{ key: 'origin', label: ms2 ? 'Origin' : 'Choices', lists: origin }];
      if (ms2) t.push({ key: 'main', label: ms2.label, lists: cls });
      if (grants && !this.practice) { t.push({ key: 'abil', label: 'Abilities', lists: abil }); t.push({ key: 'known', label: 'Skills', lists: known }); }
      if (this.hasAbout()) t.push({ key: 'about', label: 'About', lists: [{ id: 'about', label: 'About your hero' }] });
      return t.filter(function (x) { return x.lists.length || x.key === 'abil' || x.key === 'known'; });
    };
    // A step under a pick is called what the pick calls it ("Censor order").
    P.childWord = function (st) {
      var e = st.parent && this.pickedAt(st.parent), w = e && e.properties && e.properties[st.fieldKey + '_type'];
      return typeof w === 'string' && w ? w.replace(/ \(.*/, '') : st.label;
    };
    P.tabOf = function (id) { return this.tabs().filter(function (t) { return t.lists.some(function (l) { return l.id === id; }); })[0]; };
    // Points the creator at the step a list stands for, so its own parts (find,
    // sort, pins, writing an entry) work on it.
    P.useList = function (id) {
      var t = this.tabOf(id), tabs = this.tabs(), steps = this.plan.steps, key = '', i = -1;
      if (!t) { t = tabs.filter(function (x) { return x.key === this.tab; }, this)[0] || tabs[0]; id = t.lists[0] ? t.lists[0].id : ''; }
      this.tab = t.key; this.list = id;
      if (id === 'num') this.step = this.numIdx();
      else if (id === 'about') this.step = this.aboutIdx();
      else {
        if (id.indexOf('s:') === 0) key = id.slice(2); else if (id.indexOf('buy:') === 0) key = id.slice(4);
        steps.forEach(function (st, n) { if (i < 0 && (key ? st.fieldKey === key : st.levelAsk && (id === 'a:' + st.levelAsk.id || id === 'k:' + st.levelAsk.kind))) i = n; });
        this.step = Math.max(0, i);
      }
    };
    P.listFor = function (i) {
      if (this.hasNumbers() && i === this.numIdx()) return 'num';
      if (this.hasAbout() && i === this.aboutIdx()) return 'about';
      var st = this.plan.steps[i], a = st && st.levelAsk;
      return !st ? '' : a ? (POOLS.indexOf(a.kind) >= 0 ? 'k:' + a.kind : 'a:' + a.id) : 's:' + st.fieldKey;
    };
    P.go = function (id, name, quiet) {
      var self = this;
      if (this.own) { this.own.editor.requestClose(function () { self.endOwn(); self.go(id, name, quiet); }); return; }
      if (id === 'name') { var n = this.$('[data-name]'); n.focus(); n.select(); return; }
      if (this.cur()) this.find[this.cur().fieldKey] = '';
      this.useList(id);
      this.openKey = name ? lower(name) : '';
      this.leftOpen = false;
      this.find[this.cur() ? this.cur().fieldKey : ''] = '';
      if (!quiet && this.phone() && this.trayAt === 'rest') this.setTray('half');
      this.paintTray(true);
      var row = name && this.$('.hh-row.is-open');
      if (row) row.scrollIntoView({ block: 'nearest' });
    };
    P.goStep = function (i) { this.go(this.listFor(i)); };
    P.firstStep = function () {
      this.useList(this.list);
      var m = base.firstStep.call(this);
      this.useList(this.listFor(m < this.plan.steps.length ? m : 0));
      return this.step;
    };

    // The pieces of the list in front.
    P.pieces = function () {
      var self = this, id = this.list, st = this.cur(), q = st ? lower((this.find[st.fieldKey] || '').trim()) : '', out = [];
      if (!st) return out;
      if (id.indexOf('s:') === 0) {
        out = this.entries(this.step).map(function (c) { return { t: 'pick', st: st, c: c, name: c.name }; });
        return q ? out : out.filter(this.isOn, this).concat(out.filter(function (x) { return !self.isOn(x); }));
      }
      if (id.indexOf('buy:') === 0) {
        var e = this.pickedAt(st.fieldKey), bl = e && buyList(e.properties);
        out = bl ? bl.items.map(function (it) { return { t: 'buy', st: st, c: e, bl: bl, item: it, cost: it.cost, name: it.name, text: kit.itemText(it) }; }) : [];
      } else if (id.indexOf('a:') === 0) out = st.choices.map(function (c) { return { t: 'ans', kind: st.levelAsk.kind, only: st, st: st, c: c, name: c.name }; });
      else if (id.indexOf('k:') === 0) {
        var kind = id.slice(2), seen = {}, given = this.givenOf(kind);
        var add = function (c, from) { if (seen[lower(c.name)]) return; seen[lower(c.name)] = true; out.push({ t: 'ans', kind: kind, st: from, c: c, name: c.name, group: kind !== 'language' && c.properties && c.properties.skill_group || '' }); };
        this.asksOf(kind).forEach(function (a) { a.choices.forEach(function (c) { add(c, a); }); });
        Object.keys(given).forEach(function (k) { var o = given[k].option; add({ name: o.name, summary: o.description || '', description: o.description || '', source: 'package', properties: o.group ? { skill_group: o.group } : {} }, st); });
        out.sort(function (a, b) { return a.group.localeCompare(b.group) || a.name.localeCompare(b.name); });
      }
      return q ? out.filter(function (x) { return lower(x.name + ' ' + plain(x.text || x.c.summary) + ' ' + (x.group || '')).indexOf(q) >= 0; }) : out;
    };

    // --- Pictures -----------------------------------------------------------

    function piece(i, cls) { return '<span class="hh-pic is-art' + (cls || '') + '" style="background-image:url(&quot;' + esc(PIECES) + '&quot;);background-position:' + (i % 4) * 100 / 3 + '% ' + Math.floor(i / 4) * 20 + '%"></span>'; }
    function textOf(o) { return Object.keys(o || {}).map(function (k) { return typeof o[k] === 'string' ? o[k] : Array.isArray(o[k]) ? o[k].join(' ') : ''; }).join(' ').toLowerCase(); }
    // The kind of damage an ability deals, as its tiers and effect say it.
    function damage(text) { var m = /(fire|cold|lightning|acid|poison|psychic|corruption|holy|radiant|necrotic|sonic|thunder) damage/.exec(text); return m ? { radiant: 'holy', necrotic: 'corruption', thunder: 'sonic' }[m[1]] || m[1] : ''; }
    function weapon(t) {
      return /bow|shot|arrow|volley/.test(t) ? 3 : /shield|guard|protect|parry/.test(t) ? 2 : /unarmed|fist|grab|slam/.test(t) ? 15 : /net|whip|ensnar|restrain|chain/.test(t) ? 14 : /heavy|axe|hammer|polearm/.test(t) ? 0 : /light|medium|melee|weapon|sword/.test(t) ? 1 : -1;
    }
    function abilityPiece(name, o) {
      var t = (name + ' ' + textOf(o)).toLowerCase(), d = damage(t);
      if (d) return PIECE[d];
      if (/roar|howl|bite|claw|beast/.test(t)) return 11;
      if (/shadow|vanish|hide|teleport|smoke/.test(t)) return 13;
      if (/regain|recover|heal/.test(t)) return 10;
      var w = weapon(t);
      return w >= 0 ? w : /each ally|allies/.test(t) ? 12 : /psionic/.test(t) ? 8 : /magic/.test(t) ? 9 : 12;
    }
    P.pic = function (it) {
      var c = it.c, build = this.plan.build, key = it.st && it.st.fieldKey, name = it.name;
      if (it.t === 'score') return '<span class="hh-pic is-num">' + signed(it.v) + '</span>';
      if (it.t === 'buy') return '<span class="hh-pic is-num is-cost">' + it.cost + '</span>';
      if (it.t === 'ans') {
        var g = GROUP[lower(it.group || '').split(' ')[0]];
        return g != null ? piece(g) : it.kind === 'ability' ? piece(abilityPiece(name, c.properties && c.properties.ability)) : it.kind === 'language' ? '<span class="hh-pic">' + fa('comment-dots') + '</span>' : letter(name);
      }
      var pics = build.picture, pic = pics && pics.field === key && pics.of && pics.of[name];
      if (pic && pic.small) return '<span class="hh-pic is-art is-whole" style="background-image:url(&quot;' + esc(pic.small) + '&quot;)"></span>';
      var icon = build.icons && build.icons[key] && build.icons[key][printed(c)], look = c.look, b = look && this.borderLib[look.border];
      icon = /^[a-z0-9-]{1,40}$/.test(icon || '') ? fa(icon) : '';
      if (look && /^#[0-9a-f]{6}$/i.test(look.colour || '')) {
        return '<span class="hh-pic is-own" style="--c:' + look.colour + (b && /^[\w\-./?=%:]+$/.test(b.img) ? ';background-image:url(&quot;' + b.img + '&quot;)' : '') + '">' + (icon || '<b>' + esc(name.charAt(0)) + '</b>') + '</span>';
      }
      if (icon) return '<span class="hh-pic">' + icon + '</span>';
      var p = c.properties || {}, w = p.weapon || p.weapons ? weapon(textOf({ a: p.weapon || p.weapons }) + (/shield/i.test(textOf({ a: p.armor })) ? ' shield' : '')) : -1;
      return w >= 0 ? piece(w) : letter(name);
    };
    function letter(n) { return '<span class="hh-pic"><b>' + esc(Array.from(n)[0] || '?') + '</b></span>'; }
    // The colour a piece leaves behind: a class picture's own light, an entry's
    // own colour, or the damage an ability deals.
    P.tintOf = function (it) {
      var pics = this.plan.build.picture, e = it.st && it.st.parent && it.t === 'pick' ? this.pickedAt(it.st.parent) : null;
      var n = e ? e.name : it.name, key = e ? it.st.parent : it.st && it.st.fieldKey, p = pics && pics.field === key && pics.of && pics.of[n], s = p && p.motion && p.motion.spark;
      if (Array.isArray(s) && Math.max.apply(null, s) > 0) { var top = Math.max.apply(null, s); return '#' + s.map(function (v) { return ('0' + Math.round(255 * Math.min(1, v / top)).toString(16)).slice(-2); }).join(''); }
      var c = it.t === 'buy' ? it.c : e || it.c;
      if (c && c.look && c.look.colour) return c.look.colour;
      if (it.t === 'ans' && it.kind === 'ability') return damage(textOf(c.properties && c.properties.ability)) || 'steel';
      return it.t === 'ans' ? 'holy' : 'steel';
    };

    // --- The list's words ---------------------------------------------------

    P.lineOf = function (it) {
      var c = it.c, p = c.properties || {}, a = p.ability;
      if (it.t === 'buy') return plain(it.text);
      if (a) { var bits = [a.action_type, a.cost, a.distance].filter(function (x) { return typeof x === 'string' && x; }).map(plain); if (bits.length) return bits.join(' · '); }
      var plus = Object.keys(p).filter(function (k) { return /_bonus$/.test(k) && (typeof p[k] === 'number' ? p[k] : /^\+/.test(p[k])); }).map(function (k) { return (typeof p[k] === 'number' ? signed(p[k]) : p[k]) + ' ' + lower(kit.words(k.replace(/_bonus$/, ''))); });
      if (plus.length) return plus.join(' · ');
      return plain(c.summary) || kit.factsOf(c, this.plan.hides).slice(0, 3).map(function (f) { return f[0] + ' ' + f[1]; }).join(' · ');
    };
    P.rowHTML = function (it, n) {
      var on = this.isOn(it), by = this.givenBy(it), open = this.openKey === lower(it.name), no = on ? '' : this.refuse(it), bare = it.group && !this.find[this.cur().fieldKey], i = this.items.push(it) - 1;
      var end = it.t === 'ans' && this.stuck(it.kind) ? (on ? '<small class="hh-from">on your hero</small>' : '') : by ? '<small class="hh-from">from ' + esc(by) + '</small>'
        : on ? (it.t === 'pick' && this.locked(it.st) ? '<small class="hh-from">set for everyone</small>' : '<button type="button" class="hh-ic is-on" data-hh-off="' + i + '" tabindex="' + (n ? -1 : 0) + '" aria-label="Take ' + esc(it.name) + ' off" title="Take it off">' + fa('check') + fa('xmark') + '</button>')
          : '<button type="button" class="hh-ic" data-hh-add="' + i + '" tabindex="' + (n ? -1 : 0) + '" aria-label="Add ' + esc(it.name) + '"' + (no ? ' aria-disabled="true" title="' + esc(no) + '"' : ' title="Add"') + '>' + fa('plus') + '</button>';
      return '<div class="hh-row' + (on ? ' is-on' : '') + (no ? ' is-no' : '') + (open ? ' is-open' : '') + (bare ? ' is-bare' : '') + '" data-hh-i="' + i + '"><button type="button" class="hh-rb" data-hh-open="' + i + '" tabindex="' + (n ? -1 : 0) + '" aria-expanded="' + open + '">' + (bare ? '' : this.pic(it)) +
        '<span class="hh-t"><b>' + esc(it.name) + (it.t === 'pick' ? this.marksHTML(it.st, it.c, false) : '') + '</b><small>' + esc(this.lineOf(it)) + '</small></span></button>' + end + '</div>' + (open ? this.openHTML(it, on, by, i) : '');
    };
    // A piece's whole entry, in the frame its card wears.
    P.openHTML = function (it, on, by, i) {
      var h = it.t === 'buy' ? '<div class="hc-det"><p>' + kit.inline(it.text, this.terms) + '</p></div>' : this.detHTML(it.c, it.st), st = it.st;
      if (!by && !(it.t === 'ans' && this.stuck(it.kind)) && !(on && it.t === 'pick' && this.locked(st))) h += '<p class="hh-do"><button type="button" class="hh-word" data-hh-' + (on ? 'off' : 'add') + '="' + i + '">' + (on ? 'Take ' + esc(it.name) + ' off' : it.t === 'pick' && it.c.state === 'ask_first' && !this.practice ? 'Ask for ' + esc(it.name) : 'Add ' + esc(it.name)) + '</button></p>';
      return '<div class="hc-gcard hh-open"' + (it.t === 'pick' ? this.cardAttrs(it.c) : '') + '>' + h + '</div>';
    };
    // Inside an opened entry its traits are read; they are bought from their own list.
    P.buyHTML = function (st, c, bl) {
      var T = this.terms;
      return '<section><h4>' + esc(kit.words(bl.key)) + ', ' + bl.budget + ' points to spend</h4>' + bl.items.map(function (it) {
        return '<div class="hc-item"><b>' + esc(it.name) + '</b> <small>' + it.cost + (it.cost === 1 ? ' point' : ' points') + '</small>' + (kit.itemText(it) ? '<p>' + kit.inline(kit.itemText(it), T) + '</p>' : '') + '</div>';
      }).join('') + '</section>';
    };
    P.toolsHTML = function () {
      var st = this.cur(), q = st && this.find[st.fieldKey] || '', own = this.list.indexOf('s:') === 0;
      var n = !st ? 0 : own ? this.pool(st).length : q ? 99 : this.pieces().length, name = lower(this.listName());
      return '<div class="hc-tools hh-tools">' + (n < 12 && !q ? '' : '<label class="hc-find">' + I.find + '<span class="hc-sr">Search ' + esc(name) + '</span><input type="search" data-find autocomplete="off" placeholder="Search" value="' + esc(q) + '">' +
        (q ? '<button type="button" class="hc-ibtn hc-clr" data-act="clear" aria-label="Clear the search">' + I.x + '</button>' : '') + '</label>') +
        (own && n > 2 ? this.sortWordHTML() + '<button type="button" class="hc-ibtn hc-die" data-act="die" aria-label="Pick one at random" title="Pick one at random">' + I.die + '</button>' : '') + '</div>';
    };
    P.listName = function () { var id = this.list, t = this.tabOf(id), l = t && t.lists.filter(function (x) { return x.id === id; })[0]; return l ? l.label : ''; };
    // What a hero already made keeps whatever is picked here, said before the
    // list so nobody picks for nothing.
    P.stayHTML = function (id, st) {
      var pre = this.preload || {}, kind = id.indexOf('k:') === 0 ? id.slice(2) : st.levelAsk ? st.levelAsk.kind : '', kept = id.indexOf('s:') === 0 && (pre.kept || {})[st.fieldKey];
      if (!this.rebuild) return '';
      if (this.stuck(kind)) return '<p class="hh-lead">' + esc(this.stuckWhy(st, kind)) + '.</p>';
      return kept ? '<p class="hh-lead">Your hero also has ' + esc(listing(kept)) + (kept.length > 1 ? ', which aren’t on this list. They stay' : ', which isn’t on this list. It stays') + ' when you save.</p>' : '';
    };
    P.bodyHTML = function () {
      var self = this, id = this.list, st = this.cur(), h = '', grp = '', q;
      this.items = [];
      if (id === 'num') return this.numbersHTML();
      if (id === 'about') return this.aboutHTML();
      if (!id) {
        var main = this.stepByKey(this.mainKey()), want = this.tab === 'known' ? this.plan.steps.filter(function (s) { return s.grants && !s.parent && !self.picked(self.plan.steps.indexOf(s)); })[0] : main && !this.pickedAt(main.fieldKey) ? main : null;
        return '<p class="hh-none">' + (want ? 'These come with the rest of your hero. ' + word('s:' + want.fieldKey, 'Choose ' + esc(an(want.label) + ' ' + lower(want.label))) : 'Nothing you have picked asks for these.') + '</p>';
      }
      q = (this.find[st.fieldKey] || '').trim();
      var stay = this.stayHTML(id, st), stuck = stay && id.indexOf('s:') !== 0;
      h += stay;
      var ps = this.pieces();
      if (id.indexOf('s:') === 0) {
        var al = this.allowance(st);
        h += this.notesHTML(st) + (al.known && al.count > 0 && al.note ? '<p class="hh-lead">' + esc(al.note) + '</p>' : this.multiMax(st) > 1 ? '<p class="hh-lead">Choose ' + this.multiMax(st) + '.</p>' : '');
      } else if (id.indexOf('buy:') === 0 && ps[0]) h += '<p class="hh-lead">' + this.left(st, ps[0].c, ps[0].bl) + ' of ' + ps[0].bl.budget + ' points left' +
        ((ps[0].c.properties.quick_build || []).length ? ' <button type="button" class="hh-word" data-act="quick">Use the suggested set</button>' : '') +
        (this.mine(st.fieldKey, ps[0].c).length ? ' <button type="button" class="hh-word" data-act="unbuy">Clear</button>' : '') + '</p>';
      else if (id.indexOf('k:') === 0 && !stuck) {
        var kind = id.slice(2), n = 0, got = this.chosen(kind).length, gave = Object.keys(this.givenOf(kind)).length;
        this.asksOf(kind).forEach(function (a) { n += a.levelAsk.count; });
        h += '<p class="hh-lead">' + (n > got ? 'Choose ' + (n - got) + (got ? ' more. ' : '. ') : n ? 'All chosen. ' : '') + (gave ? gave + ' given to you.' : '') + '</p>';
      } else if (id.indexOf('a:') === 0 && !stuck) h += '<p class="hh-lead">Choose ' + st.levelAsk.count + ', from ' + esc(st.levelAsk.src || st.levelBy) + '.</p>';
      if (!ps.length) h += q ? '<p class="hh-none">Nothing matches “' + esc(q) + '”. <button type="button" class="hh-word" data-act="clear">Clear the search</button></p>' : id.indexOf('s:') === 0 && (this.showNh(st) || this.canOwn(st)) ? '' : this.emptyHTML();
      ps.forEach(function (it, n) {
        if (!q && it.group && it.group !== grp) { grp = it.group; h += '<h3 class="hh-grp">' + (GROUP[lower(grp).split(' ')[0]] != null ? self.pic(it) : '') + esc(grp) + '</h3>'; }
        h += self.rowHTML(it, n);
      });
      if (id.indexOf('s:') === 0) h += this.ownCardHTML('row') + (this.showNh(st) ? '<div class="hc-nhbox">' + this.nhHTML(st) + '</div>' : '');
      return h;
    };

    // --- Painting -----------------------------------------------------------

    P.phone = function () { return this.view !== 'desk'; };
    // The creator's computer paths (own entries beside the page, not in a
    // sheet) are right at every width here.
    P.desk = function () { return true; };
    P.makeWord = function () { return this.rebuild || this.updateUrl ? 'Save changes' : this.tryout ? 'Keep it on this device' : this.practice ? 'Keep this practice hero' : 'Make the hero'; };
    P.bandHTML = function () {
      var h = base.bandHTML.call(this);
      if (!this.practice && !this.forSelf && !this.rebuild) h += '<p class="hc-band">This hero goes on a new ' + esc(this.typeName) + ' page, not yet claimed by a player.</p>';
      return h;
    };
    P.render = function () {
      this.closeTip(true);
      if (!this.$('.hh-cols')) {
        var name = '<input class="hh-name hc-disp" data-name maxlength="200" autocomplete="off" aria-label="Your hero’s name" placeholder="Name your hero" value="' + esc(this.name) + '"' + (this.rebuild ? ' readonly' : '') + '>';
        this.root.innerHTML = '<div class="hc-app hh" data-view="desk">' +
          '<header class="hh-bar"><a class="hc-lv" href="' + esc(this.backHref()) + '">' + I.back + '<span>' + this.leaveWord() + '</span></a><span class="hh-ava" data-hh-ava aria-hidden="true"></span>' +
          '<h1 class="hh-who"><b data-hh-name></b><small>' + esc(this.title()) + ' · ' + esc(this.plan.systemName || 'Game system') + '</small></h1>' + this.statusHTML() + '<span class="hh-gap"></span>' +
          '<button type="button" class="hh-ic" data-hh-step="undo" aria-label="Undo" title="Undo (Ctrl Z)">' + fa('rotate-left') + '</button><button type="button" class="hh-ic" data-hh-step="redo" aria-label="Redo" title="Redo (Ctrl Y)">' + fa('rotate-right') + '</button>' +
          '<button type="button" class="hc-btn hh-make" data-act="create">' + this.makeWord() + '</button></header>' +
          '<div class="hh-top">' + this.bandHTML() + '<div data-hh-wait></div><p class="hc-error" role="alert" hidden data-error></p></div>' +
          '<div class="hh-cols"><div class="hh-main" data-hh-main><div class="hh-doll"><div class="hh-side" data-hh-left></div><div class="hh-fig"><span class="hh-por" data-hh-por></span>' + name +
          '<p class="hh-line" data-hh-line></p><p class="hh-words" data-hh-words></p><input type="file" accept="image/jpeg,image/png,image/webp,image/gif" hidden data-hh-file><dl class="hh-figs" data-hh-figs></dl></div><div class="hh-side is-r" data-hh-right></div>' +
          '<div class="hh-chars" data-hh-chars></div><div class="hh-abs" data-hh-abs></div><div class="hh-pips" data-hh-pips></div></div><section class="hh-sheet" data-hh-sheetbox hidden aria-label="The sheet so far"><div data-hh-sheet></div></section></div>' +
          '<aside class="hh-tray" data-hh-tray aria-label="Pieces"><button type="button" class="hh-grip" aria-label="Open or fold the list"><i></i><b></b></button><div class="hh-tabs" role="tablist" aria-label="Kinds of piece"></div><div class="hh-lists" role="group" aria-label="What to choose"></div>' +
          '<div data-hh-tools></div><div class="hh-body" data-hh-body></div><div class="hh-foot" data-hh-foot></div><div class="hh-bin" aria-hidden="true"><span>Let go here to take it off</span></div></aside></div></div>';
        this.useList(this.list);
      }
      this.app().setAttribute('data-hh', this.phone() ? 'phone' : 'desk');
      this.app().setAttribute('data-mo', kit.motion());
      this.setTray(this.trayAt, true);
      this.redraw();
      this.fit();
      this.lockSite(true);
    };
    P.after = P.previewStage = P.deal = P.focusHead = function () {};
    P.refreshStage = function () { if (this.$('.hh-cols')) this.paintHero(); };
    P.refreshList = function () { this.paintTray(false, true); };
    P.refreshRight = function () { this.paintTray(); };
    P.curEntry = function () { return this.openEntry; };
    P.dealTo = function (i) { var c = this.entries(this.step)[i]; if (c) this.go(this.list, c.name); };

    // Redrawing keeps the keyboard where it was.
    P.keepFocus = function (fn) {
      var f = document.activeElement, mark = null, app = this.app();
      if (f && app && app.contains(f) && f.attributes) ['data-hh-sock', 'data-hh-go', 'data-hh-list', 'data-hh-tab', 'data-char', 'data-hh-step'].forEach(function (a) { if (!mark && f.hasAttribute(a)) mark = '[' + a + '="' + f.getAttribute(a).replace(/["\\]/g, '\\$&') + '"]'; });
      var row = f && f.closest && f.closest('.hh-row, .hh-open'), it = row && this.items[+(row.classList.contains('hh-row') ? row : row.previousElementSibling).getAttribute('data-hh-i')];
      fn.call(this);
      if (document.activeElement === f) return;
      var to = it ? qa('.hh-row', app).filter(function (r) { return same(this.items[+r.getAttribute('data-hh-i')].name, it.name); }, this)[0] : mark && app.querySelector(mark);
      if (it && to) { this.rove(to); to = to.querySelector('.hh-rb'); }
      if (to) to.focus({ preventScroll: true });
    };
    P.redraw = function () {
      if (!this.$('.hh-cols')) return;
      if (this.list && !this.tabOf(this.list)) this.openKey = '';
      this.useList(this.list);
      this.keepFocus(function () { this.paintHero(); this.paintTray(); });
      this.queueSheet();
    };
    P.write = function (sel, html) { var el = this.$(sel); if (el && el._was !== html) { el.innerHTML = html; el._was = html; } return el; };

    P.sock = function (id, it, label, more) {
      return '<button type="button" class="hh-sock' + (it ? '' : ' is-empty') + '" data-hh-sock="' + esc(id) + '" data-hh-go="' + esc(id) + '"' + (it ? ' data-n="' + esc(it.name) + '"' : '') + '>' + (it ? this.pic(it) : '<span class="hh-pic">' + fa('plus') + '</span>') +
        '<span><small>' + esc(label) + '</small><b>' + (it ? esc(it.name) : 'Empty') + '</b>' + (more || '') + '</span></button>';
    };
    P.placeHTML = function (st) {
      var self = this, k = st.fieldKey, id = 's:' + k, state = this.stepState(st), names = this.namesOf(k), h = '', wait = this.pickNote(st);
      if (state === 'unused') {
        var a = this.allowance(st), by = a.by || this.picked(this.plan.steps.indexOf(this.stepByKey(st.parent)));
        return '<div class="hh-place"><div class="hh-sock is-not"><span><small>' + esc(st.label) + '</small><b>None for ' + esc(an(by) + ' ' + by) + '</b><i>' + esc(this.unusedLine(st)) + '</i></span></div></div>';
      }
      for (var i = 0, n = Math.max(this.multiMax(st), names.length, 1); i < n; i++) {
        var c = names[i] && this.choice(k, names[i]);
        h += this.sock(id, c && { t: 'pick', st: st, c: c, name: c.name }, st.label, c && wait ? '<i>' + esc(cap(wait)) + '</i>' : '');
      }
      var kids = '';
      this.plan.steps.forEach(function (ch) {
        if (ch.levelAsk || ch.parent !== k || self.stepState(ch) !== 'open') return;
        var got = self.namesOf(ch.fieldKey), left = self.multiMax(ch) - got.length, w = lower(self.childWord(ch)).replace(/([^s])s$/, '$1');
        got.forEach(function (x) { kids += '<button type="button" class="hh-word" data-hh-go="s:' + esc(ch.fieldKey) + '" data-hh-sock="s:' + esc(ch.fieldKey) + '" data-n="' + esc(x) + '">' + esc(x) + '</button>'; });
        if (left > 0) kids += '<button type="button" class="hh-word is-todo" data-hh-go="s:' + esc(ch.fieldKey) + '" data-hh-sock="s:' + esc(ch.fieldKey) + '">Choose ' + esc(left === 1 ? an(w) + ' ' + w : left + ' ' + plural(w)) + '</button>';
      });
      return '<div class="hh-place">' + h + (kids ? '<div class="hh-kids">' + kids + '</div>' : '') + '</div>';
    };
    P.paintHero = function () {
      var self = this, steps = this.plan.steps.filter(function (st) { return !st.parent && !st.levelAsk; }), half = Math.ceil(steps.length / 2);
      this.write('[data-hh-left]', steps.slice(0, half).map(this.placeHTML, this).join(''));
      this.write('[data-hh-right]', steps.slice(half).map(this.placeHTML, this).join(''));
      this.write('[data-hh-line]', esc(this.heroLine(false)));
      var any = Object.keys(this.picks).length > 0, real = !this.practice && !this.rebuild;
      this.write('[data-hh-words]', (real && !framed() ? '<button type="button" class="hh-word" data-hh-pic>' + (this.ownFile ? 'Back to the class picture' : 'Use your own picture') + '</button>' : '') + (any && !this.rebuild ? '<button type="button" class="hh-word" data-hh-clear>Start over</button>' : ''));
      var s = this.stats(), was = this.lastStats || {};
      this.write('[data-hh-figs]', this.figureList().map(function (f) { return '<div><dt>' + esc(f[1]) + '</dt><dd data-stat="' + f[0] + '">' + (s[f[0]] == null ? '–' : esc(s[f[0]])) + '</dd></div>'; }).join(''));
      this.$$('[data-stat]').forEach(function (el) { var k = el.getAttribute('data-stat'); if (self.lastStats && s[k] !== was[k] && !self.still()) { el.classList.remove('is-new'); void el.offsetWidth; el.classList.add('is-new'); } });
      this.lastStats = s;
      this.write('[data-hh-chars]', this.charsHTML());
      this.write('[data-hh-abs]', this.plan.steps.map(function (st) {
        if (!st.levelAsk || POOLS.indexOf(st.levelAsk.kind) >= 0) return '';
        var id = 'a:' + st.levelAsk.id, got = self.namesOf(st.fieldKey), lbl = self.askLabel(st), h = '';
        for (var i = 0; i < st.levelAsk.count; i++) { var c = got[i] && self.choice(st.fieldKey, got[i]); if (c || !self.stuck(st.levelAsk.kind)) h += self.sock(id, c && { t: 'ans', kind: st.levelAsk.kind, only: st, st: st, c: c, name: c.name }, lbl); }
        return h;
      }).join('') + this.keptHTML());
      this.write('[data-hh-pips]', this.pipsHTML());
      this.write('[data-hh-name]', esc(this.heroName()));
      var asks = this.plan.steps.map(function (st) { return self.waitName(st); }).filter(Boolean);
      this.write('[data-hh-wait]', asks.length ? '<p class="hc-band"><b>' + esc(listing(asks)) + (asks.length > 1 ? ' need' : ' needs') + ' your ' + gm() + '’s okay.</b> You can finish now. They get a note, and your hero plays once they agree.</p>' : '');
      this.paintPortrait();
    };
    P.askLabel = function (st) { return st.levelAsk.grant && st.levelAsk.short !== st.levelBy ? cap(st.levelAsk.short) : st.label; };
    // What a made hero keeps though its new class doesn't offer it.
    P.keptHTML = function () {
      var self = this, h = '';
      Object.keys(this.held0 || {}).forEach(function (kind) {
        if (!self.stuck(kind) || POOLS.indexOf(kind) >= 0) return;
        self.held0[kind].forEach(function (k) {
          if (!has(self.chosen(kind), k.name)) h += '<div class="hh-sock">' + self.pic({ t: 'ans', kind: kind, c: k.c, name: k.name }) + '<span><small>' + esc(k.label) + '</small><b>' + esc(k.name) + '</b></span></div>';
        });
      });
      return h;
    };
    P.charsHTML = function () {
      var info = this.hasNumbers() && this.numbersInfo();
      if (!info) return '';
      var c = this.numbersState(info), up = this.raisesChosen() || {}, mods = !!this.plan.numbers.modifier, self = this, had = this.preload && this.preload.scores || {};
      return info.def.fields.map(function (f) {
        var fixed = info.entry && info.fixed.indexOf(f) >= 0, v = fixed ? info.def.fixedValue : c ? c.place[f.key] : info.entry || self.rebuild ? had[f.key] : null;
        if (v != null && (fixed || c)) v += up[f.key] || 0;
        var held = c && c.held === f.key;
        return '<button type="button" class="hh-char' + (fixed ? ' is-fixed' : c ? ' is-free' : '') + (held ? ' is-held' : '') + '" data-hh-go="num" data-char="' + esc(f.key) + '" aria-label="' + esc(f.label + ' ' + (v == null ? 'not placed' : signed(v)) + (fixed ? ', set by ' + info.entry.name : '')) + '"><b>' + (v == null ? '–' : signed(v)) + '</b><small>' + esc(f.label) + '</small>' + (mods && v != null ? '<i>' + signed(self.modOf(v)) + '</i>' : '') + '</button>';
      }).join('');
    };
    P.pipsHTML = function () {
      var self = this, h = '';
      this.plan.steps.forEach(function (st) {
        var e = !st.levelAsk && self.pickedAt(st.fieldKey), bl = e && buyList(e.properties);
        if (!bl) return;
        var left = self.left(st, e, bl), id = 'buy:' + st.fieldKey;
        h += '<div data-hh-sock="' + esc(id) + '"><small>' + esc(st.label + ' ' + lower(kit.words(bl.key)).split(' ').pop()) + '</small>' + self.mine(st.fieldKey, e).map(function (n) { return word(id, esc(n)); }).join('') + (left > 0 ? word(id, left + (left === 1 ? ' point left' : ' points left'), 'is-todo') : '') + '</div>';
      });
      var know = POOLS.map(function (k) {
        var need = 0, got = self.chosen(k).length + Object.keys(self.givenOf(k)).length;
        if (!self.stuck(k)) self.asksOf(k).forEach(function (a) { need += a.levelAsk.count - self.namesOf(a.fieldKey).length; });
        return need || got ? '<span data-hh-sock="k:' + k + '">' + word('k:' + k, got + ' ' + NOUNS[k][got === 1 ? 0 : 1]) + (need ? word('k:' + k, need + ' to choose', 'is-todo') : '') + '</span>' : '';
      }).join('');
      if (know) h += '<div><small>Knows</small>' + know + '</div>';
      if (this.hasAbout() && this.aboutLine()) h += '<div><small>About</small>' + word('about', esc(this.aboutLine())) + '</div>';
      return h;
    };
    // The hero's own picture, else the class's, else the first letter.
    P.paintPortrait = function () {
      var box = this.$('[data-hh-por]'), pics = this.plan.build.picture, e = pics && this.pickedAt(pics.field), own = this.ownUrl || this.preload && this.preload.image || '';
      var pic = !own && pics && (e && pics.of && pics.of[e.name] || pics.none) || null, url = own || pic && pic.url || '', still = own || pic && pic.small || '', now = url || 'letter ' + this.initial(), lib = window.ChronicleHeroPortrait;
      if (box._was === now) return;
      box._was = now;
      var img = box.querySelector('img');
      if (!url) { if (lib) lib.hide(box); box.innerHTML = '<b>' + esc(this.initial()) + '</b>'; }
      else {
        var b = box.querySelector('b'); if (b) b.remove();
        if (!img) { img = document.createElement('img'); img.alt = ''; box.insertBefore(img, box.firstChild); }
        // The old picture stays until the new one can be drawn.
        var next = new Image();
        next.onload = next.onerror = function () { if (box._was === url) img.src = url; };
        next.src = url;
        if (lib) { if (pic) lib.show(box, pic); else lib.hide(box); }
      }
      this.$('[data-hh-ava]').innerHTML = still ? '<img alt="" src="' + esc(still) + '">' : '<b>' + esc(this.initial()) + '</b>';
    };

    // fresh: another list is in front, so it starts at its top. rows: the find
    // box is being typed in, so it stays.
    P.paintTray = function (fresh, rows) {
      var tray = this.$('[data-hh-tray]'), self = this;
      if (!tray || this.own) return;
      var left = this.missing(), b = this.$('[data-hh-body]'), top = fresh ? 0 : b.scrollTop;
      function open(id) { return left.some(function (m) { return m.list === id; }); }
      if (!rows) {
        this.write('.hh-tabs', this.tabs().map(function (t) {
          var n = t.lists.filter(function (l) { return open(l.id); }).length, on = t.key === self.tab;
          return '<button type="button" role="tab" data-hh-tab="' + t.key + '" aria-selected="' + on + '" tabindex="' + (on ? 0 : -1) + '">' + esc(t.label) + (n ? '<small aria-label="' + n + ' still to choose">' + n + '</small>' : '') + '</button>';
        }).join(''));
        var lists = (this.tabs().filter(function (t) { return t.key === self.tab; })[0] || { lists: [] }).lists;
        this.$('.hh-lists').hidden = lists.length < 2;
        this.write('.hh-lists', lists.map(function (l) { return '<button type="button" data-hh-list="' + esc(l.id) + '" aria-pressed="' + (l.id === self.list) + '">' + esc(l.label) + (open(l.id) ? '<span class="hh-dot" role="img" aria-label="still to choose"></span>' : '') + '</button>'; }).join(''));
        this.write('[data-hh-tools]', this.list && !this.isExtra() ? this.toolsHTML() : '');
      }
      b.innerHTML = this.bodyHTML();
      var it = this.openKey && this.items.filter(function (x) { return lower(x.name) === self.openKey; })[0];
      this.openEntry = it ? it.c : null;
      b.scrollTop = rows ? 0 : top;
      if (fresh) this.anim(b, [{ opacity: 0 }, { opacity: 1 }], { duration: ms(110), easing: 'linear', fill: 'none' });
      this.paintFoot(left);
    };
    P.paintFoot = function (left) {
      var el = this.$('[data-hh-foot]');
      if (!el || this.own) return;
      left = left || this.missing();
      var n = left.length, line = n ? 'Still to choose: ' + left[0].w + (n > 1 ? ' and ' + (n - 1) + ' more' : '') : 'Nothing left to choose';
      el.innerHTML = (this.note ? '<p>' + esc(this.note) + (this.noteUndo && this.undo.length ? ' <button type="button" class="hh-word" data-hh-step="undo">Undo</button>' : '') + '</p>' : '') +
        (n > 1 ? '<button type="button" class="hh-word" data-hh-left aria-expanded="' + this.leftOpen + '">' + esc(line) + '</button>' : n ? word(left[0].list, esc(line)) : '<span>' + line + '</span>') +
        (this.leftOpen && n > 1 ? '<ul>' + left.map(function (m) { return '<li>' + word(m.list, esc(cap(m.w))) + '</li>'; }).join('') + '</ul>' : '');
      this.$('.hh-grip b').textContent = this.trayAt === 'rest' ? this.note || line : '';
      var self = this;
      this.$$('.hh-bar [data-hh-step]').forEach(function (b) { b.disabled = !(b.getAttribute('data-hh-step') === 'undo' ? self.undo : self.redo).length; });
    };

    // --- The sheet so far ---------------------------------------------------

    P.queueSheet = function () {
      var self = this;
      if (this.trying || !this.plan.build.sheet || !this.root.getAttribute('data-preview-url')) return;
      clearTimeout(this.sheetWait);
      if (!Object.keys(this.picks).length) return;
      this.sheetWait = setTimeout(function () { self.askSheet(); }, this.sheetEl ? SHEET_WAIT : 0);
    };
    P.askSheet = function () {
      var self = this, n = this.sheetAsk = (this.sheetAsk || 0) + 1, lv = this.levelPicks(), level = {}, grants = {}, picks = {};
      Object.keys(lv.picks).forEach(function (id) { (id.indexOf('grant:') === 0 ? grants : level)[id] = lv.picks[id]; });
      Object.keys(this.picks).forEach(function (k) { if (self.picks[k].name && k.indexOf(kit.levelKey) !== 0) picks[k] = self.picks[k]; });
      var body = this.heroBody(this.name.trim() || 'Your hero', picks, level, grants), drop = this.droppedNow();
      if (drop) body.dropped = drop;
      Chronicle.apiFetch(this.root.getAttribute('data-preview-url'), { method: 'POST', body: body, csrfToken: this.csrf }).then(function (r) { return r.ok ? r.json() : null; }).then(function (b) {
        if (b && b.fields && n === self.sheetAsk && document.body.contains(self.root)) self.drawSheet(b.fields);
      }).catch(function () { /* the last sheet stays */ });
    };
    P.drawSheet = function (fields) {
      var box = this.$('[data-hh-sheetbox]'), slug = this.plan.build.sheet, kinds = Chronicle.widgets || {}, el = this.sheetEl;
      var data = JSON.stringify({ name: this.name.trim() || 'Your hero', fields_data: fields });
      if (el && el.getAttribute('data-fields-data') === data) return;
      box.hidden = false;
      if (el && kinds[slug] && typeof kinds[slug].update === 'function' && Chronicle.isMounted && Chronicle.isMounted(el)) {
        var next = el.cloneNode(false);
        next.setAttribute('data-fields-data', data);
        try { kinds[slug].update(el, next); el.setAttribute('data-fields-data', data); return; } catch (e) { /* mounted afresh below */ }
      }
      if (el) Chronicle.destroyWidget(el);
      el = this.sheetEl = document.createElement('div');
      el.setAttribute('data-widget', slug); el.setAttribute('data-campaign-id', this.campaignId); el.setAttribute('data-fields-data', data); el.setAttribute('data-hero-preview', '');
      // Nothing is in Foundry yet, and the class is being picked right here.
      el.setAttribute('data-foundry-linked', 'false');
      var holder = this.$('[data-hh-sheet]');
      holder.textContent = ''; holder.appendChild(el);
      if (Chronicle.mountWidget) Chronicle.mountWidget(el);
    };

    // --- Opening and saving -------------------------------------------------

    P.adopt = function (d) {
      base.adopt.call(this, d);
      if (!this.rebuild) return;
      var self = this, names = {};
      this.held0 = {}; this.picks0 = Object.assign({}, this.picks);
      // A hero's lists hold an option's stored word; the choices show its name.
      this.plan.steps.forEach(function (st) {
        self.grantEntries(st).forEach(function (c) {
          kit.grantList(c, st.grants).forEach(function (g) { kit.grantOpts(g.options).forEach(function (o) { var k = kit.grantKind(st, g); names[k] = names[k] || {}; names[k][lower(o.value)] = names[k][lower(o.name)] = o; }); });
        });
      });
      Object.keys(d.held || {}).forEach(function (kind) {
        var given = self.givenOf(kind);
        self.held0[kind] = [];
        (d.held[kind] || []).forEach(function (h) {
          var o = names[kind] && names[kind][lower(h)];
          if (!o || given[lower(o.name)] || has(self.chosen(kind), o.name) || !self.assign(kind, o.name)) return;
          var at = self.asksOf(kind).filter(function (st) { return has(self.namesOf(st.fieldKey), o.name); })[0];
          self.held0[kind].push({ name: o.name, as: [h, o.name], c: self.choice(at.fieldKey, o.name), label: self.askLabel(at) });
        });
      });
      var info = this.hasNumbers() && this.numbersInfo(), sc = d.scores;
      if (!info || !info.entry || !sc || this.plan.numbers.characteristics.raises) return;
      var vals = info.rest.map(function (f) { return sc[f.key]; }), sorted = function (a) { return a.slice().sort().join(); };
      info.arrays.forEach(function (a, i) {
        if (self.chars || sorted(a) !== sorted(vals)) return;
        self.chars = { of: info.entry.name, arr: i, place: {}, held: null };
        info.rest.forEach(function (f, j) { self.chars.place[f.key] = vals[j]; });
      });
    };
    // What the opened hero held and the player has since let go of.
    P.droppedNow = function () {
      var self = this, out = {}, any = false;
      Object.keys(this.held0 || {}).forEach(function (kind) {
        self.held0[kind].forEach(function (h) {
          if (has(self.chosen(kind), h.name) || self.givenOf(kind)[lower(h.name)]) return;
          out[kind] = (out[kind] || []).concat(h.as); any = true;
        });
      });
      // A step emptied here is emptied on the hero too; one the plan couldn't
      // bring back was never the player's to take off.
      this.plan.steps.forEach(function (st) {
        if (st.levelAsk || !(self.picks0 || {})[st.fieldKey] || self.namesOf(st.fieldKey).length) return;
        out.step = (out.step || []).concat(st.fieldKey); any = true;
      });
      return any ? out : null;
    };
    P.sinceOpened = function (body) {
      base.sinceOpened.call(this, body);
      var d = this.droppedNow();
      if (d) body.dropped = d;
    };
    // A pick's own choices may be left part done: the hero is made with what is
    // there. A class's level 1 choice still takes all or none, as its server
    // side does.
    P.levelPicks = function () {
      var self = this, out = base.levelPicks.call(this);
      if (out.short && out.short.levelAsk.grant) out.short = '';
      this.plan.steps.forEach(function (st) {
        var a = st.levelAsk, names = a ? self.namesOf(st.fieldKey) : [];
        if (!names.length || names.length === a.count) return;
        if (a.grant) out.picks[a.id] = names; else out.short = out.short || st;
      });
      return out;
    };
    P.keepDraftsTo = function (id) {
      var self = this, file = this.ownFile, done = base.keepDraftsTo.call(this, id);
      if (!file || !id) return done;
      var fd = new FormData();
      fd.append('file', file); fd.append('usage_type', 'entity_image'); fd.append('campaign_id', this.campaignId); fd.append('entity_id', id);
      return Promise.all([done, Chronicle.apiFetch('/media/upload', { method: 'POST', body: fd, csrfToken: this.csrf }).then(function (r) { return r.json(); }).then(function (m) {
        if (m && m.id) return Chronicle.apiFetch('/campaigns/' + encodeURIComponent(self.campaignId) + '/entities/' + encodeURIComponent(id) + '/image', { method: 'PUT', body: { image_path: m.id }, csrfToken: self.csrf });
      }).catch(function () { /* the hero is made; the picture can be set on its page */ })]);
    };
    P.takePicture = function (f) {
      if (this.ownUrl) URL.revokeObjectURL(this.ownUrl);
      if (f && f.size > 10 * 1024 * 1024) { f = null; this.tell('That picture is over 10 MB. Choose a smaller one.'); }
      this.ownFile = f || null; this.ownUrl = f ? URL.createObjectURL(f) : '';
      this.paintHero();
    };
    P.startOver = function () {
      this.change(function () {
        this.picks = {}; this.buys = {}; this.skipped = {}; this.chars = null;
        this.syncLevelSteps(); this.prefill(); this.syncLevelSteps();
        return 'Every piece went back to the list.';
      });
      this.go(this.listFor(0), '', true);
    };

    // --- A player's own entry, in the list's place --------------------------

    P.showOwn = function (instant) {
      var o = this.own;
      if (!o) return;
      if (this.phone()) this.setTray('full');
      this.write('[data-hh-tools]', '');
      var b = this.$('[data-hh-body]'), f = this.$('[data-hh-foot]');
      b.innerHTML = '<div data-ownbody></div>'; f.innerHTML = '<div data-ownfoot></div>';
      this.$('[data-hh-tray]').classList.add('is-writing');
      o.editor.mount(b.firstChild, f.firstChild);
      if (!instant) o.editor.focusFirst();
    };
    P.endOwn = function () {
      base.endOwn.call(this);
      var t = this.$ && this.app() && this.$('[data-hh-tray]');
      if (t) { t.classList.remove('is-writing'); this.paintTray(); }
    };
    P.ownSaved = function (st, was, e, mode, isNew) { this.openKey = lower(e.name || ''); base.ownSaved.call(this, st, was, e, mode, isNew); this.redraw(); };

    // --- Pressing and typing ------------------------------------------------

    P.add = function (it, over, pt) {
      var no = this.refuse(it, over), first = it.t === 'pick' && !this.isFull(it.st);
      if (no) { this.tell(no + '.'); return false; }
      if (!this.change(function () { return this.put(it, over); })) return false;
      this.land(it, pt);
      if (it.t === 'pick') {
        if (first && this.isFull(it.st)) this.goOn();
        if (this.phone() && this.trayAt !== 'rest') this.setTray('rest');
      }
      return true;
    };
    P.isFull = function (st) { return this.namesOf(st.fieldKey).length >= this.multiMax(st); };
    // A finished list turns to the next part still empty, the big ones first.
    P.goOn = function () {
      var self = this, left = this.missing().filter(function (m) { return m.list !== 'name'; });
      if (!left.length || left.some(function (m) { return m.list === self.list; })) return;
      var big = left.filter(function (m) { var st = m.list.indexOf('s:') === 0 && self.stepByKey(m.list.slice(2)); return st && !st.parent; })[0];
      this.go((big || left[0]).list, '', true);
    };
    P.off = function (it) {
      if (it.t === 'pick' && this.locked(it.st)) { this.tell('Your ' + gm() + ' set this for everyone.'); return; }
      if (it.t === 'ans' && this.stuck(it.kind)) { this.tell(this.stuckWhy(it.st, it.kind) + '.'); return; }
      this.change(function () { return this.takeOff(it); });
    };
    P.numbersRefresh = function () {};
    P.act = function (n, el) {
      if (n === 'quick' || n === 'unbuy') { this.buySet(n === 'quick'); return; }
      if (!/^nums/.test(n)) { if (n !== 'back' && n !== 'next' && n !== 'skip') base.act.call(this, n, el); return; }
      var k = el.getAttribute('data-arr') != null ? 'data-arr' : el.hasAttribute('data-char') ? 'data-char' : '', sel = '[data-hh-body] [data-act="' + n + '"]' + (k ? '[' + k + '="' + el.getAttribute(k) + '"]' : ''), held = this.chars && this.chars.held;
      if (!this.change(function () { base.act.call(this, n, el); return held ? 'Two scores changed places.' : 'Scores placed.'; })) this.redraw();
      var f = this.$(sel);
      if (f) f.focus({ preventScroll: true });
    };
    // All of an entry's traits at once: the book's set, or none.
    P.buySet = function (suggested) {
      var self = this, st = this.cur(), c = this.pickedAt(st.fieldKey), bl = c && buyList(c.properties);
      if (!bl) return;
      this.change(function () {
        var mine = self.mine(st.fieldKey, c);
        mine.length = 0;
        if (suggested) self.buySuggested(st, c, bl);
        return mine.length ? listing(mine) + (mine.length > 1 ? ' are on.' : ' is on.') : 'Every trait went back to the list.';
      });
      var f = this.$('[data-hh-body] [data-act="quick"]') || this.$('[data-hh-body] .hh-rb');
      if (f) f.focus({ preventScroll: true });
    };
    P.rove = function (row) { this.$$('.hh-row button').forEach(function (b) { b.tabIndex = row.contains(b) ? 0 : -1; }); };

    P.wireHands = function () {
      var self = this, root = this.root;
      root.addEventListener('click', function (ev) {
        var t = ev.target, b = t.closest('button'), v = function (a) { return b && b.hasAttribute(a) ? b.getAttribute(a) : null; }, x;
        if (!b || !self.$('.hh-cols') || b.closest('[data-hh-sheet]')) return;
        // The creator leaves words on its cards alone; an opened entry's are live.
        var term = t.closest('[data-term], button[data-tip]');
        if (term && term.closest('.hh-open')) { if (self.tipPinned && self.tipFor === term) self.closeTip(); else self.showTip(term, true); return; }
        if ((x = v('data-hh-add')) != null) self.add(self.items[x]);
        else if ((x = v('data-hh-off')) != null) self.off(self.items[x]);
        else if ((x = v('data-hh-open')) != null) {
          var n = lower(self.items[x].name);
          self.openKey = self.openKey === n ? '' : n;
          self.keepFocus(function () { self.paintTray(); });
        } else if ((x = v('data-hh-tab')) != null) self.goTab(x);
        else if ((x = v('data-hh-list')) != null) { self.keepFocus(function () { self.go(x); }); }
        else if (v('data-hh-left') != null) { self.leftOpen = !self.leftOpen; self.paintFoot(); self.$('[data-hh-left]').focus(); }
        else if ((x = v('data-hh-step')) != null) self.stepBack(x === 'undo');
        else if (v('data-hh-clear') != null) self.startOver();
        else if (v('data-hh-pic') != null) { if (self.ownFile) self.takePicture(null); else self.$('[data-hh-file]').click(); }
        else if ((x = v('data-hh-go')) != null) self.go(x, b.getAttribute('data-n'));
      });
      root.addEventListener('change', function (ev) { if (ev.target.hasAttribute('data-hh-file') && ev.target.files[0]) { self.takePicture(ev.target.files[0]); ev.target.value = ''; } });
      root.addEventListener('input', function (ev) {
        if (!ev.target.hasAttribute('data-name') || !self.$('.hh-cols')) return;
        self.write('[data-hh-name]', esc(self.heroName())); self.paintPortrait(); self.paintFoot(); self.queueSheet();
      });
      // Runs ahead of the creator's own keys, which are made for its cards.
      root.addEventListener('keydown', function (ev) {
        var t = ev.target, k = ev.key, row = t.closest && t.closest('.hh-row'), typing = /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName) || t.isContentEditable;
        if (!self.$('.hh-cols') || t.closest('[data-hh-sheet]')) return;
        var mine = function () { ev.stopPropagation(); ev.preventDefault(); };
        if (t.hasAttribute('data-name') && k === 'Enter') { mine(); t.blur(); return; }
        if (typing) return;
        if (self.stepKey(ev)) return;
        if (ev.ctrlKey || ev.metaKey || ev.altKey) return;
        if (k === '/') { var f = self.$('[data-find]'); if (f) { mine(); f.focus(); } return; }
        if (t.hasAttribute('data-hh-tab') && /^Arrow(Left|Right)$/.test(k)) {
          var tabs = self.$$('[data-hh-tab]'), to = tabs[(tabs.indexOf(t) + (k === 'ArrowRight' ? 1 : -1) + tabs.length) % tabs.length].getAttribute('data-hh-tab');
          mine(); self.goTab(to); self.$('[data-hh-tab="' + to + '"]').focus(); return;
        }
        if (t.closest('.hh-open')) { ev.stopPropagation(); return; }
        if (!row) return;
        var rows = self.$$('.hh-row'), at = rows.indexOf(row), it = self.items[+row.getAttribute('data-hh-i')];
        var next = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: rows.length - 1 }[k];
        if (next != null) { mine(); var r = rows[Math.max(0, Math.min(rows.length - 1, next))]; self.rove(r); r.querySelector('.hh-rb').focus(); return; }
        if (k === '+' || k === 'Insert') { mine(); self.add(it); return; }
        if (k === 'Delete' || k === 'Backspace') { mine(); if (self.isOn(it) && !self.givenBy(it)) self.off(it); }
      }, true);
      // After a drag nothing holds the focus, and undo still has to answer.
      this.onPageKey = function (ev) { if (ev.target === document.body && self.$('.hh-cols') && !self.sh) self.stepKey(ev); };
      document.addEventListener('keydown', this.onPageKey);
      if (window.ChronicleHeroHandsDrag) this.carrying = window.ChronicleHeroHandsDrag(this, kit);
    };
    P.stepKey = function (ev) {
      if (!(ev.ctrlKey || ev.metaKey) || ev.altKey || !/^[zy]$/i.test(ev.key)) return false;
      ev.stopPropagation(); ev.preventDefault();
      this.stepBack(!(lower(ev.key) === 'y' || ev.shiftKey));
      return true;
    };
    P.goTab = function (key) {
      var t = this.tabs().filter(function (x) { return x.key === key; })[0], left = this.missing();
      if (!t) return;
      this.tab = key;
      var l = t.lists.filter(function (x) { return left.some(function (m) { return m.list === x.id; }); })[0] || t.lists[0];
      if (l) { this.keepFocus(function () { this.go(l.id); }); return; }
      this.list = ''; this.openKey = '';
      this.paintTray(true);
    };

    // The place on the hero a piece belongs to: an empty one first.
    P.placeOf = function (it, empty) {
      var id = it.t === 'score' ? '' : it.t === 'ans' ? (it.only ? 'a:' + it.only.levelAsk.id : 'k:' + it.kind) : (it.t === 'buy' ? 'buy:' : 's:') + it.st.fieldKey;
      var all = this.$$('[data-hh-sock]').filter(function (n) { return n.getAttribute('data-hh-sock') === id; });
      if (!empty) { var on = all.filter(function (n) { return same(n.getAttribute('data-n') || '', it.name); })[0]; if (on) return on; }
      return all.filter(function (n) { return !n.hasAttribute('data-n'); })[0] || all[0] || (it.t === 'pick' && it.st.parent ? this.placeOf({ t: 'pick', st: this.stepByKey(it.st.parent), name: '' }) : null);
    };
    // The piece has landed: its place takes the colour for a moment.
    P.land = function (it, pt) {
      var el = this.placeOf(it), B = window.ChronicleHeroBurst;
      if (!el) return;
      this.showPlace(el);
      if (this.still()) return;
      var r = el.getBoundingClientRect();
      if (B) { var c = B.tint(this.tintOf(it)).c[1]; el.style.setProperty('--hh-el', B.css(c, 1)); B.burst(pt ? pt.x : r.left + Math.min(40, r.width / 2), pt ? pt.y : r.top + r.height / 2, this.tintOf(it), 260); }
      el.classList.remove('is-land'); void el.offsetWidth; el.classList.add('is-land');
    };
    P.showPlace = function (el) {
      var main = this.$('[data-hh-main]'), m = main.getBoundingClientRect(), r = el.getBoundingClientRect(), low = m.bottom - (this.phone() ? this.trayHeight() : 0) - 16;
      if (r.top < m.top + 8 || r.bottom > low) main.scrollBy({ top: r.top - m.top - Math.max(24, (low - m.top - r.height) / 2), behavior: this.lively() ? 'smooth' : 'auto' });
    };

    // --- The list on a phone ------------------------------------------------

    P.trayHeight = function (at) {
      var h = this.app().clientHeight - 56;
      return { rest: 60, half: Math.round(h * 0.55), full: h }[at || this.trayAt];
    };
    P.setTray = function (at) {
      var t = this.$('[data-hh-tray]');
      if (!t) return;
      this.trayAt = at;
      t.setAttribute('data-h', at);
      t.style.height = this.phone() ? this.trayHeight() + 'px' : '';
      this.$('[data-hh-main]').style.paddingBottom = this.phone() ? this.trayHeight(at === 'full' ? 'half' : at) + 24 + 'px' : '';
      this.paintFoot();
    };
    P.fit = function () { base.fit.call(this); if (this.phone() && this.$('.hh-cols')) this.setTray(this.trayAt); };
    P.destroy = function () {
      clearTimeout(this.sheetWait);
      document.removeEventListener('keydown', this.onPageKey);
      if (this.carrying) this.carrying.destroy();
      if (this.sheetEl && window.Chronicle && Chronicle.destroyWidget) Chronicle.destroyWidget(this.sheetEl);
      if (this.ownUrl) URL.revokeObjectURL(this.ownUrl);
      var por = this.$('[data-hh-por]');
      if (por && window.ChronicleHeroPortrait) window.ChronicleHeroPortrait.hide(por);
      base.destroy.call(this);
    };

    return Hands;
  };
})();
