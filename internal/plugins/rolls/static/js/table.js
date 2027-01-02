/**
 * table.js — the header's Table tab: the roll log, the roller, your dice and
 * the roll notice (the header island). Built against the signed Table tab
 * mockup (ui-standard.md, "The table is one tab away").
 *
 * Every number comes from the server: a roll made here is decided by
 * POST /campaigns/:id/rolls, and every roll anyone makes (here, in Foundry,
 * or by crafting) arrives as a roll.made message on the campaign's socket,
 * already cut to what this person may see. This script only shows them.
 *
 * Per person, remembered in this browser: which section each leaf shows and
 * how dice are drawn (quick 2D, rune 3D or numbers only; a new player starts
 * on the table's choice). Kept with their account (GET/PUT my-dice), when the
 * Director allows it: a theme or their own rune set, its colour, and a mix of
 * crit animations each roll plays one of. Every
 * roll carries the dice the server settled for its roller (rollerDice), and
 * every screen throws it in them (roll_dice.js).
 */
(function () {
  'use strict';

  // A duration token in ms, read when the move starts so the owner's Motion
  // speed retimes it.
  function tokMs(name, fallback) {
    return window.Chronicle && window.Chronicle.motionMs ? window.Chronicle.motionMs(name, fallback) : fallback;
  }

  var W = window;
  var C = W.Chronicle;

  // The sections a leaf can show.
  var BASE_SECTIONS = [['rolls', 'Rolls'], ['tonight', 'Tonight'], ['dice', 'My dice']];
  // With the Card decks add-on on, the Hand leaf joins, second in the default order.
  var HAND_SECTIONS = [['rolls', 'Rolls'], ['hand', 'Hand'], ['tonight', 'Tonight'], ['dice', 'My dice']];
  var SECTION_NAME = { rolls: 'Rolls', hand: 'Hand', tonight: 'Tonight', dice: 'My dice' };
  var LOOKS = [['quick', 'Quick 2D'], ['rune', 'Rune 3D'], ['none', 'Numbers only']];
  var QUICK = [4, 6, 8, 10, 12, 20];
  // Picture sizes in CSS pixels: a theme card's die and a die tile's.
  var THEME_PX = 44, DIE_PX = 40;
  // A game with a power roll puts its own dice first; the rest wait behind "Other dice".
  var POWER_QUICK = [10, 6, 3];
  // Rune dice come in these sizes; any other die plays as quick 2D.
  var RUNE_SIDES = { 4: 1, 6: 1, 8: 1, 10: 1, 12: 1, 20: 1 };
  // How many rolls the log holds in the page before older ones are fetched.
  var PAGE = 50;
  // How long the island stays out, in ms.
  var ISLAND_STAY = 3400;
  // How long the sum beside the dice stays once it has finished building, in ms.
  var REVEAL_STAY = 2600;
  // On a phone the drawer is a sheet resting on the bottom edge instead of
  // hanging from the header. Same drawer, same leaves, same data.
  var SHEET_QUERY = '(max-width: 639px), (pointer: coarse) and (max-width: 899px)';
  var HEIGHTS = ['rest', 'lift', 'full'];
  // The resting line is this tall, plus the phone's safe area.
  var REST_PX = 38;
  // The lifted sheet covers this much of the screen. It shows the dice only.
  var LIFT_SHARE = 0.6;

  // Dice figures go into markup unescaped, so anything that isn't a whole
  // number becomes 0 rather than trusting the payload's shape.
  function num(v) { var n = Number(v); return isFinite(n) ? Math.trunc(n) : 0; }
  function esc(s) { return Chronicle.escapeHtml(s); }
  function $(sel, root) { return (root || document).querySelector(sel); }
  function $$(sel, root) { return Array.prototype.slice.call((root || document).querySelectorAll(sel)); }
  function store(key, val) {
    try {
      if (val === undefined) return W.localStorage.getItem('chronicle.table.' + key);
      W.localStorage.setItem('chronicle.table.' + key, val);
    } catch (e) { /* private window: nothing is remembered */ }
    return null;
  }
  function motion() { return C.tableDice ? C.tableDice.motion() : 'full'; }
  function initials(name) {
    var parts = String(name || '?').trim().split(/\s+/);
    return ((parts[0] || '?').charAt(0) + (parts.length > 1 ? parts[parts.length - 1].charAt(0) : '')).toUpperCase();
  }
  function timeOf(iso) {
    var d = new Date(iso);
    if (isNaN(d.getTime())) return '';
    return d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
  }
  // How long a cut scene can be watched again: a time today, else the day too.
  function untilText(iso) {
    var d = new Date(iso);
    if (isNaN(d.getTime())) return '';
    var t = d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
    return d.toDateString() === new Date().toDateString() ? t : d.toLocaleDateString([], { weekday: 'short' }) + ' ' + t;
  }
  // A single-key shortcut never fires while typing.
  function typing(t) {
    return !!(t && (t.isContentEditable || (t.closest && t.closest('input, textarea, select, [contenteditable]:not([contenteditable="false"])'))));
  }

  var X = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18"/></svg>';
  var CHEV = '<svg class="tt-more" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg>';

  // Leaf boxes that mounted before the Table did; the Table adopts them.
  var pendingMounts = [];

  // ---------- One table per page ----------

  function Table(host) {
    var me = this;
    this.host = host;
    this.campaignId = host.getAttribute('data-campaign-id');
    this.userId = host.getAttribute('data-user-id');
    this.director = host.getAttribute('data-director') === 'true';
    // In an outside app's frame (the Foundry window's screens) the Table has
    // no tab, drawer or sheet: it only draws into the screen's cards and
    // feeds the Dice tray.
    this.embed = host.hasAttribute('data-tt-embed');
    this.gm = host.getAttribute('data-gm-term') || 'Director';
    this.decks = host.getAttribute('data-decks') === 'true';
    this.sections = this.decks ? HAND_SECTIONS : BASE_SECTIONS;
    this.tab = $('[data-tt-tab]', host);
    this.count = $('[data-tt-count]', host);
    this.header = host.closest('header') || host.parentNode;
    this.base = '/campaigns/' + encodeURIComponent(this.campaignId) + '/rolls';
    var key = this.campaignId + '.' + this.userId;
    this.key = key;
    this.leaves = this.readLeaves(store('leaves.' + key));
    this.phoneLeaf = 0;
    this.look = store('look.' + key) || '';
    // Crit animations are on unless this person turned them off in this browser.
    this.crits = store('crits.' + key) !== 'off';
    // The sum beside landed power roll dice is on unless this person turned it off.
    this.sums = store('sum.' + key) !== 'off';
    this.tableLook = 'quick';
    // The campaign's dice settings, once read; rolls use the defaults until then.
    this.camp = null;
    // This person's own dice, kept with their account; read with the settings.
    this.personal = readPicks('');
    this.pickErr = '';
    this.cat = null;
    // Whether the crit shelves are open; first drawn open when the person has a mix of their own.
    this.mixOpen = null;
    // Die pictures by set|colour|px, and the ones asked for.
    this.pics = {};
    this.picAsked = {};
    // The game system's power roll and this person's hero (power_roll.js does the math).
    this.power = null;
    this.step = 0;
    this.otherDice = false;
    this.lastStat = '';
    // The fate line under the viewer's latest power roll for their hero:
    // { rollId, cards, choosing, die, busy, err }, or null when none is offered.
    this.fate = null;
    this.catAsked = false;
    this.rolls = [];
    this.byId = {};
    // What the director has shown tonight, oldest first.
    this.shown = [];
    this.shownById = {};
    this.shownLoaded = false;
    // The table log under Tonight: tonight's game night and its lines, for
    // members (the Director's screen has its own). Absent when the script is.
    this.nl = !this.director && C.tableNightLog ? new C.tableNightLog.Log({ campaignId: this.campaignId, onChange: function () { me.nlRedraw(); } }) : null;
    this.nlShowing = false;
    // The Cut scenes shown to this person that can still be watched again.
    this.cuts = host.getAttribute('data-cutscenes') === 'true';
    this.cutRows = [];
    this.cutErr = {};
    this.cutTimer = 0;
    this.cutAsked = false;
    this.more = false;
    this.loaded = false;
    this.open = false;
    this.openRow = '';
    this.unseen = 0;
    // A card's moment (Card decks, Directors only): what is waiting, from the
    // server, and the notice that shows one of them. The Table's count is the
    // rolls not yet seen plus these.
    this.momentsOn = this.decks && this.director;
    this.moments = { count: 0, rows: [] };
    this.momKnown = null;
    this.momOpen = '';
    this.momHTML = '';
    this.momSeq = 0;
    this.momEl = null;
    // Table limits (the tablelimits plugin): the link to the limits page and the
    // hand that asks for a pause, for players; for the DM team, the notice that
    // someone asked. The team keeps the notice while viewing as a player.
    this.limits = host.getAttribute('data-limits') === 'true' && !this.embed;
    this.pauseTeam = this.limits && host.getAttribute('data-dm-team') === 'true';
    this.pauseOn = false;
    this.pauseSeq = 0;
    this.pauseErr = '';
    this.asked = null; // what the last press of the hand came to: { text, bad }
    this.asking = false;
    this.isl = null;
    this.queue = [];
    this.ws = null;
    this.wsDelay = 0;
    this.alive = true;
    this.handlers = [];
    this.sheet = false;
    this.h = 'rest';
    this.mql = W.matchMedia && !this.embed ? W.matchMedia(SHEET_QUERY) : { matches: false };
    // Rolls, Tonight and Dice drawn into the players' screen's cards, by
    // section id; and that screen's element, for those who get it.
    this.mounts = {};
    this.mountSeen = null;
    this.plsHost = this.director ? null : document.querySelector(this.embed ? '[data-dms-embed][data-screen="player"]' : '[data-pls-host]');
    this.wire();
    this.connect();
    if (this.momentsOn) {
      this.on(W, 'chronicle:decks-moment', function () { me.askMoments(); });
      this.loadMoments();
    }
    if (this.pauseTeam) this.loadPause();
    this.loadSettings();
    this.loadPower();
    this.syncSheet();
    if (this.mql.addEventListener) this.on(this.mql, 'change', function () { me.syncSheet(); });
    this.wireScreen();
    pendingMounts.splice(0).forEach(function (m) { me.mount(m.sec, m.el); });
    this.openFromLink();
    this.watchDraw();
    if (this.cuts) this.wireCuts();
  }

  // A bell notice opens the Table on a leaf with ?table=<leaf>.
  Table.prototype.openFromLink = function () {
    var want = '';
    try { want = new URLSearchParams(W.location.search).get('table') || ''; } catch (e) { return; }
    if (this.leaves.indexOf(want) < 0 || want === 'rolls') return;
    var me = this;
    setTimeout(function () { if (me.alive) me.openTable(want); }, 0);
  };

  // A remembered layout keeps only sections that exist, each once.
  // On the phone's sheet every section is a tab, so none is out of reach; on
  // a desktop the drawer shows at most three side by side.
  Table.prototype.readLeaves = function (raw) {
    var out = [], all = this.sections.map(function (s) { return s[0]; });
    (raw || '').split(',').forEach(function (s) { if (all.indexOf(s) >= 0 && out.indexOf(s) < 0) out.push(s); });
    all.forEach(function (s) { if (out.indexOf(s) < 0) out.push(s); });
    return out.slice(0, this.sheet ? all.length : Math.min(3, all.length));
  };

  Table.prototype.on = function (target, type, fn, opt) {
    target.addEventListener(type, fn, opt);
    this.handlers.push([target, type, fn, opt]);
  };

  Table.prototype.destroy = function () {
    this.alive = false;
    // A log read still in flight is dropped rather than drawn on a torn-down screen.
    if (this.nl) this.nl.seq++;
    this.handlers.forEach(function (h) { h[0].removeEventListener(h[1], h[2], h[3]); });
    this.handlers = [];
    clearTimeout(this.wsRetry);
    if (this.ws) { try { this.ws.close(); } catch (e) { /* already closed */ } }
    var d = $('#tt-drawer'); if (d) d.remove();
    document.documentElement.removeAttribute('data-tt-sheet');
    var c = $('.tt-isl-clip', this.header); if (c) c.remove();
    var t = $('#tt-tray'); if (t) t.remove();
    var det = $('#tt-isl-detail'); if (det) det.remove();
    var mo = $('#tt-moment'); if (mo) mo.remove();
    var pa = $('#tt-pause'); if (pa) pa.remove();
    this.unreveal();
    clearTimeout(this.noticeWait);
    clearTimeout(this.momTimer);
    clearTimeout(this.cutTimer);
    clearTimeout(this.fateTimer);
    if (this.drawWatch) this.drawWatch.disconnect();
    if (this.mountSeen) this.mountSeen.disconnect();
    this.mounts = {};
  };

  // The dice this person sees: their own pick, else the table's.
  Table.prototype.myLook = function () { return this.look || this.tableLook || 'quick'; };

  Table.prototype.loadSettings = function () {
    var self = this;
    C.apiFetch(this.base + '/settings').then(function (r) { return r.ok ? r.json() : null; }).then(function (s) {
      if (s && s.look) self.tableLook = s.look;
      if (s) self.camp = s;
      self.applyDice();
      if (self.drawn()) self.renderSection('dice');
      if (s) self.loadMyDice();
    }).catch(function () { /* the table's choice stays quick 2D */ });
  };

  // This person's own dice, kept with their account. A pick an older Table
  // kept in this browser moves to the account the first time, then the
  // browser's copy is dropped.
  Table.prototype.loadMyDice = function () {
    var self = this, local = 'dice.' + this.key;
    C.apiFetch(this.base + '/my-dice').then(function (r) { return r.ok ? r.json() : null; }).then(function (m) {
      if (!m || !self.alive) return;
      self.personal = fromServer(m.pick);
      self.mixOpen = null;
      var old = readPicks(store(local));
      var hasOld = !!(old.set || old.colour || old.succ || old.fail);
      if (hasOld && !self.hasPicks() && m.mayPick) {
        self.personal = old;
        self.savePicks(function () { store(local, ''); });
      } else if (hasOld) {
        store(local, '');
      }
      self.applyDice();
      if (self.open) self.renderSection('dice');
    }).catch(function () { /* the campaign's dice stand in */ });
  };

  // The campaign's power roll, when its game system declares one. Without it the
  // Table is unchanged.
  Table.prototype.loadPower = function () {
    var self = this;
    C.apiFetch(this.base + '/power').then(function (r) { return r.ok ? r.json() : null; }).then(function (p) {
      if (!p || !p.declared || !C.powerRoll || !(p.characteristics || []).length) return;
      self.power = { dice: p.dice || '2d10', edge: num(p.edge), bane: num(p.bane), tiers: [num((p.tiers || [])[0]), num((p.tiers || [])[1])], characteristics: p.characteristics, hero: p.hero || '', heroId: p.heroId || '' };
      if (self.loaded) self.refreshLog(true);
      var d = self.drawer();
      if (self.sheet && d) {
        var keep = self.keepForm();
        d.innerHTML = self.drawerHTML(); self.paintPause();
        self.restoreForm(keep);
      } else if (self.drawn()) { self.renderSection('rolls'); self.renderSection('dice'); }
    }).catch(function () { /* no power roll line */ });
  };

  // How a roll reads as a power roll: { tier, crit, total } or null.
  Table.prototype.pread = function (r) {
    return this.power ? C.powerRoll.read(r, this.power) : null;
  };

  // The big figure for a roll: the tier first for a power roll, else the total.
  Table.prototype.figure = function (r) {
    if (r.hidden) return '?';
    var p = this.pread(r);
    return p ? C.powerRoll.headline(p) : String(r.total);
  };

  // The bonus typed for a hero with no numbers on the sheet, kept in this browser.
  Table.prototype.myBonus = function () {
    var n = parseInt(store('pbonus.' + this.key), 10);
    return isFinite(n) ? Math.max(-9, Math.min(20, n)) : 0;
  };

  // The server's pick ({ set, colour, critSucc, critFail }) in the picker's own names.
  function fromServer(p) {
    p = p || {};
    return readPicks(JSON.stringify({ set: p.set, colour: p.colour, succ: p.critSucc, fail: p.critFail }));
  }

  // Picks as JSON: only known keys, as strings shaped like a dice key. A crit is a mix: keys
  // joined by commas, as the server stores it.
  function readPicks(raw) {
    var out = { set: '', colour: '', succ: '', fail: '' };
    try {
      var o = JSON.parse(raw || '{}');
      Object.keys(out).forEach(function (k) {
        var shape = k === 'succ' || k === 'fail' ? /^[a-z0-9,-]{0,255}$/ : /^[a-z0-9-]{0,24}$/;
        if (typeof o[k] === 'string' && shape.test(o[k])) out[k] = o[k];
      });
    } catch (e) { /* nothing remembered */ }
    return out;
  }
  // A mix's keys, in order, without blanks or repeats.
  function mixKeys(s) {
    var out = [];
    String(s || '').split(',').forEach(function (k) { if (k && out.indexOf(k) < 0) out.push(k); });
    return out;
  }
  // One crit of a mix, at random: a roll plays one.
  function oneOf(list) { return list.length ? list[Math.floor(Math.random() * list.length)] : ''; }
  Table.prototype.hasPicks = function () {
    var p = this.personal;
    return !!(p.set || p.colour || p.succ || p.fail);
  };
  // savePicks stores this person's pick with their account. The server checks it against
  // what the campaign offers; a refused pick goes back to what was saved, with the reason.
  // after runs once the server has answered, either way.
  Table.prototype.savePicks = function (after, was) {
    var self = this, p = this.personal;
    this.pickErr = '';
    this.applyDice();
    C.apiFetch(this.base + '/my-dice', { method: 'PUT', body: { set: p.set, colour: p.colour, critSucc: p.succ, critFail: p.fail } }).then(function (res) {
      if (!res.ok) return res.json().catch(function () { return {}; }).then(function (b) { throw new Error((b && b.message) || ''); });
      return res.json();
    }).then(function (m) {
      if (!self.alive) return;
      self.personal = fromServer(m && m.pick);
    }, function (e) {
      if (!self.alive) return;
      self.personal = was || readPicks('');
      self.pickErr = 'That wasn’t saved. ' + (e && e.message ? e.message : 'Try again.');
    }).then(function () {
      if (!self.alive) return;
      if (after) after();
      self.applyDice();
      if (self.open) self.renderSection('dice');
    });
  };

  // The campaign's own 3D dice. An empty name is the default, which dice.js fills in. A crit is
  // one of the campaign's mix, or of its theme's own, picked at random as the server does.
  Table.prototype.campDice = function () {
    var c = this.camp || {}, set = c.diceSet || '';
    return { set: set, colour: c.diceColour || '', succ: oneOf(this.baseMix('succ', set)), fail: oneOf(this.baseMix('fail', set)), quality: c.quality || '' };
  };

  // ---------- Themes and crit mixes (the server's rules in themes.go, repeated to draw them) ----------

  // The theme a set belongs to, from the settings answer, or null.
  Table.prototype.themeOf = function (set) {
    return ((this.camp && this.camp.themes) || []).filter(function (t) { return t.set === set; })[0] || null;
  };
  // Whether a crit may play on set: a crit kept to a theme plays only on that theme's set.
  Table.prototype.critAllowed = function (key, set) {
    return !((this.camp && this.camp.themes) || []).some(function (t) {
      return t.only && t.set !== set && ((t.succ || []).indexOf(key) >= 0 || (t.fail || []).indexOf(key) >= 0);
    });
  };
  // The part of a mix that may play on set.
  Table.prototype.playable = function (mix, set) {
    var self = this;
    return mixKeys(mix).filter(function (k) { return self.critAllowed(k, set); });
  };
  // The set this person's rolls are thrown in ('' is the engine's default).
  Table.prototype.effSet = function () {
    var c = this.camp || {}, p = this.personal;
    return c.playersPick && p.set && this.offered(p.set) ? p.set : (c.diceSet || '');
  };
  // What plays on set when the person has no mix of their own: the campaign's mix where the set is
  // unthemed or is the campaign's own, else the theme's own. Empty leaves the engine's default.
  Table.prototype.baseMix = function (kind, set) {
    var c = this.camp || {}, th = this.themeOf(set);
    if (!th || set === (c.diceSet || '')) {
      var camp = this.playable(kind === 'succ' ? c.critSucc : c.critFail, set);
      if (camp.length) return camp;
    }
    return th ? (th[kind] || []).slice() : [];
  };
  // The person's own mix for kind, where it has a crit that may play on their set.
  Table.prototype.ownMix = function (kind) {
    return this.camp && this.camp.playersPick ? this.playable(this.personal[kind], this.effSet()) : [];
  };
  // The crits one of which plays on each of this person's rolls.
  Table.prototype.mixOf = function (kind) {
    var own = this.ownMix(kind);
    return own.length ? own : this.baseMix(kind, this.effSet());
  };

  // Whether the Director has put a set on the shelf for players; none listed means all.
  Table.prototype.offered = function (set) {
    var o = this.camp && this.camp.diceOffered;
    return !o || !o.length || o.indexOf(set) >= 0;
  };

  // The dice for this person's own rolls: their picks where the Director lets players pick
  // (a set that is no longer offered falls back to the campaign's, colour with it), else the campaign's.
  // Each crit is one of their mix, picked when the look is made.
  Table.prototype.myDice = function () {
    var out = this.campDice(), p = this.personal;
    if (this.camp && this.camp.playersPick && p.set && this.offered(p.set)) { out.set = p.set; out.colour = p.colour; }
    out.succ = oneOf(this.mixOf('succ'));
    out.fail = oneOf(this.mixOf('fail'));
    return out;
  };

  // The 3D dice one roll is thrown in. Without roll_dice.js loaded, the old rule stands.
  Table.prototype.diceFor = function (r) {
    if (C.rollDice) return C.rollDice.forRoll(r, this.campDice(), this.myDice());
    return r.mine ? this.myDice() : this.campDice();
  };

  // The page-wide look for this person's rolls from other places (shop, crafting, hero builder).
  // Only an explicit false turns crit effects off (see dice.js withTable), so the field is left out while they are on.
  // Its crits are read afresh each time, so each roll from elsewhere plays one of the mix too.
  Table.prototype.applyDice = function () {
    var self = this, t = this.myDice();
    ['succ', 'fail'].forEach(function (kind) {
      Object.defineProperty(t, kind, { enumerable: true, configurable: true, get: function () { return oneOf(self.mixOf(kind)); } });
    });
    if (!this.crits) t.crits = false;
    C.diceTable = t;
  };

  // ---------- Live rolls ----------

  Table.prototype.connect = function () {
    if (!this.alive || typeof W.WebSocket !== 'function') return;
    var self = this;
    var url = (W.location.protocol === 'https:' ? 'wss:' : 'ws:') + '//' + W.location.host + '/ws?campaign=' + encodeURIComponent(this.campaignId);
    var sock, embed = C.embed;
    // A frame has no sign-in cookie; its grant travels as a subprotocol.
    try { sock = embed && embed.token ? new W.WebSocket(url, ['chronicle.notes', 'chronicle.grant.' + embed.token]) : new W.WebSocket(url); } catch (e) { return; }
    this.ws = sock;
    sock.addEventListener('open', function () {
      self.wsDelay = 0;
      // A reconnect may have missed a change to the fight or a tracker.
      if (self.wsSeen) {
        W.dispatchEvent(new CustomEvent('chronicle:fight-changed'));
        W.dispatchEvent(new CustomEvent('chronicle:trackers-changed'));
        W.dispatchEvent(new CustomEvent('chronicle:fight-stale'));
        W.dispatchEvent(new CustomEvent('chronicle:hands-stale'));
      }
      self.wsSeen = true;
      // Rolls made while the socket was down are in the log, not replayed.
      if (self.loaded) self.reload();
      // Nor are moments that came while it was down.
      if (self.momentsOn && self.momKnown) self.askMoments();
      if (self.pauseTeam) self.loadPause();
    });
    sock.addEventListener('message', function (ev) {
      var msg;
      try { msg = JSON.parse(ev.data); } catch (e) { return; }
      if (msg && msg.type === 'roll.made' && msg.payload) self.receive(msg.payload, true);
      if (msg && msg.type === 'table.shown' && msg.payload) self.receiveShown(msg.payload, true);
      // The reader's own bell; carries the row's id, the bell reads the row.
      if (msg && msg.type === 'bell.rang') W.dispatchEvent(new CustomEvent('chronicle:bell-rang', { detail: { id: msg.resourceId } }));
      // Both carry nothing: the fight runner and the Trackers block read
      // their own view.
      if (msg && msg.type === 'fight.changed') W.dispatchEvent(new CustomEvent('chronicle:fight-changed'));
      // Carries nothing: the players' turn order reads its own card again.
      if (msg && msg.type === 'fight.stale') W.dispatchEvent(new CustomEvent('chronicle:fight-stale'));
      if (msg && (msg.type === 'trackers.stale' || msg.type === 'trackers.changed')) W.dispatchEvent(new CustomEvent('chronicle:trackers-changed'));
      // A player's raised hand went up or came down (raised_hand.js).
      if (msg && msg.type === 'hand.changed') W.dispatchEvent(new CustomEvent('chronicle:hand-changed', { detail: msg.payload || null }));
      // Carries nothing: the hand and the hero strips fetch their own view.
      if (msg && msg.type === 'decks.changed') W.dispatchEvent(new CustomEvent('chronicle:decks-changed'));
      // Directors only; carries nothing, the moments panel fetches its own list.
      if (msg && msg.type === 'decks.moment') W.dispatchEvent(new CustomEvent('chronicle:decks-moment'));
      // Carry nothing: the slip on a hero's page and the Director's list of
      // benches read their own view. A slip showing a result waits for Done.
      if (msg && msg.type === 'crafting.turn' && W.htmx) {
        var slot = document.querySelector('[data-craft-turn]');
        if (slot && !slot.querySelector('[data-crt-busy]')) W.htmx.trigger(slot, 'craft-turn');
      }
      if (msg && msg.type === 'crafting.benches' && W.htmx) W.htmx.trigger(document.body, 'crafting-benches');
      // The DM team only; carries nothing, above all not who asked.
      if (msg && msg.type === 'table.pause' && self.pauseTeam) self.loadPause();
      // An ask to the Director was made, answered or taken back; carries only
      // its id and state, the drawer and the asks list read their own.
      if (msg && (msg.type === 'homebrew.ask' || msg.type === 'homebrew.answered')) W.dispatchEvent(new CustomEvent('chronicle:homebrew-asks', { detail: msg.payload || null }));
    });
    sock.addEventListener('close', function () {
      if (!self.alive) return;
      self.wsDelay = Math.min(30000, (self.wsDelay || 1000) * 2);
      self.wsRetry = setTimeout(function () { self.connect(); }, self.wsDelay);
    });
  };

  // receive takes a roll from the socket or this person's own POST. The same
  // roll can arrive twice (the reply and the socket); it plays once, and a
  // full copy replaces a blind stub, never the other way.
  Table.prototype.receive = function (r, live) {
    if (!r || !r.id) return;
    r.mine = r.mine || (!!r.rollerId && r.rollerId === this.userId);
    var had = this.byId[r.id];
    if (had) {
      if (had.hidden && !r.hidden) { this.replace(had, r); this.settleFate(r.id); this.refreshLog(); }
      else if (r.bent && r.bent !== had.bent && !r.hidden) {
        // A card bent the roll: the row takes the dice, total, label and note the
        // server now holds, wherever the bend was played.
        r.mine = had.mine || r.mine;
        this.replace(had, r);
        this.settleFate(r.id);
        this.refreshLog(true);
      }
      return;
    }
    this.byId[r.id] = r;
    this.rolls.push(r);
    // The Dice tray card listens for live rolls here; what it may draw is its own rule (public only).
    if (live) { W.dispatchEvent(new CustomEvent('chronicle:roll-made', { detail: r })); this.play(r); }
  };

  Table.prototype.replace = function (old, r) {
    var i = this.rolls.indexOf(old);
    if (i >= 0) this.rolls[i] = r;
    this.byId[r.id] = r;
  };

  Table.prototype.load = function () {
    var self = this;
    return C.apiFetch(this.base + '?limit=' + PAGE).then(function (res) {
      if (!res.ok) throw new Error('status ' + res.status);
      return res.json();
    }).then(function (page) {
      self.loaded = true;
      self.more = !!page.more;
      var known = self.byId;
      self.rolls = [];
      self.byId = {};
      (page.rolls || []).forEach(function (r) { self.receive(r, false); });
      // A roll that arrived live after the page was read stays.
      Object.keys(known).forEach(function (id) { if (!self.byId[id]) self.receive(known[id], false); });
      self.rolls.sort(function (a, b) { return a.createdAt < b.createdAt ? -1 : a.createdAt > b.createdAt ? 1 : 0; });
      self.loadError = '';
      self.refreshLog();
      self.refreshGrab(false);
    }).catch(function () {
      self.loadError = 'The roll log could not be read. Close the Table and open it again to retry.';
      self.refreshLog();
    });
  };

  Table.prototype.reload = function () {
    if (this.drawn()) { this.load(); this.loadShown(); this.loadCuts(); } else { this.loaded = false; this.shownLoaded = false; this.cutAsked = false; }
  };

  // ---------- Tonight: what the director shows ----------

  // receiveShown takes an item the director showed. Each one is listed once;
  // a live one also slides out the island.
  Table.prototype.receiveShown = function (it, live) {
    if (!it || !it.id || this.shownById[it.id]) return;
    it.shown = true;
    this.shownById[it.id] = it;
    this.shown.push(it);
    if (!live) return;
    if (this.drawn()) this.renderSection('tonight');
    // The Director showed it themselves; the list is record enough.
    if (this.director) return;
    if (it.entityId) this.glimpse(it);
    if (this.leafShowing('tonight')) {
      var li = $('#tt-tonight li[data-id="' + (W.CSS && CSS.escape ? CSS.escape(it.id) : it.id) + '"]');
      if (li) li.classList.add('tt-fresh');
    } else {
      this.notice(it);
    }
  };

  Table.prototype.loadShown = function () {
    var self = this;
    return C.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/table/shown').then(function (res) {
      if (!res.ok) throw new Error('status ' + res.status);
      return res.json();
    }).then(function (out) {
      self.shownLoaded = true;
      var known = self.shownById;
      self.shown = [];
      self.shownById = {};
      ((out && out.items) || []).forEach(function (it) { self.receiveShown(it, false); });
      Object.keys(known).forEach(function (id) { if (!self.shownById[id]) self.receiveShown(known[id], false); });
      self.shown.sort(function (a, b) { return a.shownAt < b.shownAt ? -1 : a.shownAt > b.shownAt ? 1 : 0; });
      self.shownError = '';
      if (self.drawn()) self.renderSection('tonight');
    }).catch(function () {
      self.shownError = 'What was shown tonight could not be read. Close the Table and open it again to retry.';
      if (self.drawn()) self.renderSection('tonight');
    });
  };

  // ---------- Tonight: cut scenes to watch again ----------

  // The stage widget plays scenes and tells the page what changed; the list
  // follows it rather than opening another socket.
  Table.prototype.wireCuts = function () {
    var self = this;
    this.on(W, 'chronicle:cutscene-shown', function () { self.cutAsked = false; if (self.drawn()) self.loadCuts(); });
    this.on(W, 'chronicle:cutscene-list', function (ev) { if (ev.detail && Array.isArray(ev.detail.rows)) self.takeCuts(ev.detail.rows); });
    this.on(W, 'chronicle:cutscene-watched', function (ev) {
      var id = ev.detail && ev.detail.showingId;
      self.cutRows.forEach(function (r) { if (String(r.showingId) === String(id)) r.watched = true; });
      self.renderCuts();
    });
  };

  Table.prototype.loadCuts = function () {
    var self = this;
    if (!this.cuts || this.cutAsked) return;
    this.cutAsked = true;
    C.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/cutscenes/mine').then(function (res) {
      if (!res.ok) throw new Error('status ' + res.status);
      return res.json();
    }).then(function (body) {
      self.takeCuts(Array.isArray(body) ? body : (body && body.data) || []);
    }).catch(function () { self.cutAsked = false; });
  };

  Table.prototype.takeCuts = function (rows) {
    this.cutRows = rows.filter(function (r) { return r && r.showingId; });
    this.renderCuts();
  };

  // renderCuts redraws Tonight and wakes again when the next row's time to
  // watch again runs out, so a row is gone once it can no longer be played.
  Table.prototype.renderCuts = function () {
    var self = this, now = Date.now(), next = Infinity;
    clearTimeout(this.cutTimer);
    this.cutRows.forEach(function (r) {
      var until = Date.parse(r.rewatchUntil);
      if (until > now) next = Math.min(next, until);
    });
    if (next !== Infinity) this.cutTimer = setTimeout(function () { self.renderCuts(); }, Math.min(next - now + 500, 2147483000));
    if (this.drawn()) this.renderSection('tonight');
  };

  Table.prototype.liveCuts = function () {
    var now = Date.now();
    return this.cutRows.filter(function (r) { return Date.parse(r.rewatchUntil) > now; });
  };

  Table.prototype.cutHTML = function (r) {
    var id = String(r.showingId), err = this.cutErr[id];
    return '<li class="tt-shown tt-cut" data-cut="' + esc(id) + '"><div class="tt-shead"><b>' + esc(r.name || 'A cut scene') + '</b>' +
      (r.watched ? '' : '<span class="tt-chip">Missed it</span>') +
      '<span class="tt-time">until ' + esc(untilText(r.rewatchUntil)) + '</span></div>' +
      '<button type="button" class="tt-quiet tt-open" data-tt-cut="' + esc(id) + '">' + (r.watched ? 'Watch again' : 'Watch') + '</button>' +
      (err ? '<p class="tt-note" role="alert">' + esc(err) + '</p>' : '') + '</li>';
  };

  Table.prototype.watchCut = function (id, btn) {
    var self = this;
    delete this.cutErr[id];
    if (!C.cutscenes || typeof C.cutscenes.watch !== 'function') {
      this.cutErr[id] = 'Cut scenes are still loading on this page. Try again in a moment.';
      this.renderSection('tonight');
      return;
    }
    btn.disabled = true;
    btn.setAttribute('aria-busy', 'true');
    C.cutscenes.watch(id).then(function () {
      if (btn.isConnected) { btn.disabled = false; btn.removeAttribute('aria-busy'); }
    }, function (e) {
      self.cutErr[id] = e && e.plain ? e.message : 'The scene could not be played. Try again in a moment.';
      self.renderSection('tonight');
    });
  };

  // leafShowing says whether a section is on screen now: open, in a leaf,
  // and on a phone the leaf that is picked.
  Table.prototype.leafShowing = function (sec) {
    if (this.mounts[sec] && !this.sheet) return this.mountShowing(sec);
    var i = this.leaves.indexOf(sec);
    if (!this.open || i < 0) return false;
    if (this.sheet) return this.h === 'full' && this.phoneLeaf === i;
    var b = document.getElementById('tt-lb-' + i);
    return !!b && b.offsetParent !== null;
  };

  Table.prototype.pageURL = function (it) {
    return '/campaigns/' + encodeURIComponent(this.campaignId) + '/entities/' + encodeURIComponent(it.entityId);
  };

  Table.prototype.shownWhat = function (it) {
    return it.label || (it.kind === 'note' ? 'A note' : 'A page');
  };

  // glimpse asks for a shown page's picture and first line. The server answers
  // for this reader; a page closed to them since answers nothing.
  Table.prototype.glimpse = function (it) {
    if (it.seen) return it.seen;
    it.seen = C.apiFetch(this.pageURL(it) + '/glimpse').then(function (r) {
      if (!r.ok) throw new Error('status ' + r.status);
      return r.json();
    }).then(function (g) {
      // The picture is fetched ahead, so the card grows with it in place.
      if (g.image) { it.img = new Image(); it.img.src = g.image; }
      it.glimpse = g;
      return g;
    }).catch(function () { it.seen = null; return null; });
    return it.seen;
  };

  // pageCard is what the slip grows into: the page's picture, name and first
  // line, and the way to it.
  Table.prototype.pageCard = function (it) {
    var g = it.glimpse || {};
    return (g.image ? '<img class="tt-gl-pic" src="' + esc(g.image) + '" alt="">' : '') +
      '<div class="tt-gl-words"><b class="tt-gl-name">' + esc(g.name || this.shownWhat(it)) + '</b>' +
      (it.text ? '<p class="tt-note">' + esc(it.text) + '</p>' : '') +
      (g.line ? '<p class="tt-gl-line">' + esc(g.line) + '</p>' : '') +
      '<a class="tt-quiet tt-open" href="' + esc(this.pageURL(it)) + '">Open the page</a></div>';
  };

  // kept points at where a shown page can be found again.
  Table.prototype.kept = function () {
    var sheet = $('.tt-sheet'), old = $('.tt-kept');
    if (old) old.remove();
    var t = document.createElement('span');
    t.className = 'tt-kept';
    t.setAttribute('role', 'status');
    t.textContent = 'Kept under Table, in Tonight';
    document.body.appendChild(t);
    // The Table is a sheet along the bottom on a phone, a tab in the bar elsewhere.
    var r = (sheet || this.tab).getBoundingClientRect(), mid = W.innerWidth - (r.left + r.right) / 2 - t.offsetWidth / 2;
    if (sheet) t.style.bottom = Math.round(W.innerHeight - r.top + 8) + 'px';
    else t.style.top = Math.round(r.bottom + 8) + 'px';
    t.style.right = Math.round(Math.max(10, mid)) + 'px';
    setTimeout(function () { t.remove(); }, 3200);
  };

  // shownBody is the same under a Tonight row and under the island: the
  // note's words, or a link to the page.
  Table.prototype.shownBody = function (it) {
    var out = '';
    if (it.text) out += '<p class="tt-note">' + esc(it.text) + '</p>';
    if (it.entityId) out += '<a class="tt-quiet tt-open" href="' + esc(this.pageURL(it)) + '">Open the page</a>';
    return out;
  };

  Table.prototype.tonightHTML = function () {
    var self = this, rows, cuts = this.liveCuts();
    // Pages, notes and cut scenes in the order they were shown.
    var all = this.shown.map(function (it) { return { at: it.shownAt, it: it }; })
      .concat(cuts.map(function (r) { return { at: r.shownAt, cut: r }; }))
      .sort(function (a, b) { return a.at < b.at ? -1 : a.at > b.at ? 1 : 0; });
    var log = this.nl ? this.nl.html() : '';
    if (this.shownError && !cuts.length) rows = '<li class="tt-empty">' + esc(this.shownError) + '</li>';
    else if (!this.shownLoaded && !cuts.length) rows = '<li class="tt-empty">Reading…</li>';
    else if (!all.length) {
      // Under a table log the empty line only repeats itself.
      if (log) return log;
      rows = '<li class="tt-empty">Nothing shown yet. When the ' + esc(this.gm) + ' shows you a page, a note or a cut scene, it lands here.</li>';
    } else rows = all.map(function (x) {
      if (x.cut) return self.cutHTML(x.cut);
      var it = x.it;
      return '<li class="tt-shown" data-id="' + esc(it.id) + '"><div class="tt-shead"><b>' + esc(self.shownWhat(it)) + '</b>' +
        (it.to ? '<span class="tt-chip">Only you</span>' : '') + '<span class="tt-time">' + esc(timeOf(it.shownAt)) + '</span></div>' +
        self.shownBody(it) + '</li>';
    }).join('');
    return log + (log ? '<span class="tt-nl-k tt-nl-k2">Shown tonight</span>' : '') +
      '<ul class="tt-log tt-tonight" id="tt-tonight" aria-label="Shown tonight">' + rows + '</ul>';
  };

  // ---------- Tonight: the table log ----------

  // nlRedraw draws the card again after the log changed, and keeps the
  // Tonight card's summary naming the night.
  Table.prototype.nlRedraw = function () {
    if (this.drawn()) this.renderSection('tonight');
    if (this.nl) this.nl.afterPaint();
    this.nlSummary();
  };

  // nlSummary names tonight's night on the players' screen card, which says
  // what the Director showed until there is a log beside it.
  Table.prototype.nlSummary = function () {
    var el = this.mounts.tonight, card = el && el.closest && el.closest('[data-dms-sec]');
    var sum = card && card.querySelector('.dms-sec-sum');
    if (!sum) return;
    if (sum.getAttribute('data-nl-was') === null) sum.setAttribute('data-nl-was', sum.textContent);
    var on = this.nl && this.nl.active() && this.nl.night.name;
    sum.textContent = on ? this.nl.night.name : sum.getAttribute('data-nl-was');
  };

  // nlCheck reads the log again each time the Tonight card comes into view:
  // opened, unfolded, or its leaf picked. It is not polled.
  Table.prototype.nlCheck = function () {
    if (!this.nl) return;
    var showing = this.leafShowing('tonight');
    if (showing && !this.nlShowing) this.nl.load();
    this.nlShowing = showing;
  };

  // ---------- Hand: the Card decks leaf ----------

  // The leaf is a place the server's hand fragment is put in; the deck-hand
  // widget (decks plugin) owns everything inside it.
  Table.prototype.handHTML = function () {
    var self = this;
    Promise.resolve().then(function () { self.fillHand(); });
    return '<div class="tt-hand" id="tt-hand" data-tt-hand aria-busy="true"><p class="tt-from">Reading your hand…</p></div>';
  };

  Table.prototype.fillHand = function () {
    var self = this;
    $$('[data-tt-hand]').forEach(function (box) {
      if (box.hasAttribute('data-tt-filling')) return;
      box.setAttribute('data-tt-filling', '');
      var url = '/campaigns/' + encodeURIComponent(self.campaignId) + '/decks/hand';
      C.apiFetch(url, { headers: { 'HX-Request': 'true', 'Accept': 'text/html' } }).then(function (res) {
        if (!res.ok) throw new Error('status ' + res.status);
        return res.text();
      }).then(function (html) {
        if (!box.isConnected) return;
        box.innerHTML = html;
        box.removeAttribute('aria-busy');
        if (C.mountWidgets) C.mountWidgets(box);
      }).catch(function () {
        if (!box.isConnected) return;
        box.removeAttribute('aria-busy');
        box.innerHTML = '<p class="tt-from">Your hand could not be read.</p><button type="button" class="tt-quiet" data-tt-handretry>Try again</button>';
        var b = box.querySelector('[data-tt-handretry]');
        b.addEventListener('click', function () {
          box.innerHTML = '<p class="tt-from">Reading your hand…</p>';
          box.setAttribute('aria-busy', 'true');
          self.fillHand();
        });
        b.focus();
      }).then(function () { box.removeAttribute('data-tt-filling'); });
    });
  };

  Table.prototype.older = function () {
    var self = this, first = this.rolls[0];
    if (!first) return;
    C.apiFetch(this.base + '?limit=' + PAGE + '&before=' + encodeURIComponent(first.id)).then(function (res) {
      return res.ok ? res.json() : null;
    }).then(function (page) {
      if (!page) return;
      self.more = !!page.more;
      var older = (page.rolls || []).filter(function (r) { return !self.byId[r.id]; });
      older.forEach(function (r) { r.mine = !!r.rollerId && r.rollerId === self.userId; self.byId[r.id] = r; });
      self.rolls = older.concat(self.rolls);
      self.refreshLog(true);
    });
  };

  // ---------- What a roll says ----------

  Table.prototype.seenBy = function (mode) {
    return { 'public': 'Everyone', gm: 'The ' + this.gm + ' and the roller', blind: 'Only the ' + this.gm, self: 'Only the roller' }[mode] || '';
  };

  // modeChip names a hidden roll's mode on its row; public rolls have none.
  Table.prototype.modeChip = function (r) {
    if (r.mode === 'gm') return this.gm + ' only';
    if (r.mode === 'blind') return 'Blind';
    if (r.mode === 'self') return 'Just me';
    return '';
  };

  Table.prototype.who = function (r) {
    if (r.mine) return 'You';
    return r.rollerName || (r.origin === 'foundry' ? 'Someone in Foundry' : 'Someone');
  };

  function fromWhere(r) {
    if (r.from) return r.from;
    if (r.origin === 'foundry') return 'Foundry';
    return 'The Table roller';
  }

  // detailHTML is the same under a log row and under the island.
  Table.prototype.detailHTML = function (r) {
    var rows = '';
    if (r.hidden) {
      rows += '<dt>Result</dt><dd>Only the ' + esc(this.gm) + ' sees it</dd><dt>Dice</dt><dd>' + esc(r.formula) + '</dd>';
    } else {
      var faces = (r.dice || []).map(function (d) {
        return '<span class="tt-face" title="d' + num(d.sides) + '">' + num(d.value) + '</span>';
      }).join('<span>+</span>');
      // A power roll names its parts: the characteristic, then the edge or bane.
      var bd = this.power && C.powerRoll ? C.powerRoll.breakdown(r, this.power) : null, mod = num(r.modifier);
      if (bd) {
        bd.parts.forEach(function (p) {
          faces += '<span>' + (p.value < 0 ? '−' : '+') + '</span><span>' + Math.abs(num(p.value)) + (p.word ? ' ' + esc(p.word) : '') + '</span>';
        });
      } else if (mod) faces += '<span>' + (mod > 0 ? '+' : '−') + '</span><span>' + Math.abs(mod) + '</span>';
      rows += '<dt>Math</dt><dd class="tt-math">' + (faces || esc(r.formula)) + '<span>=</span><span class="tt-eq">' + esc(r.total) + '</span></dd>';
      if (r.outcome) rows += '<dt>Result</dt><dd>' + esc(r.outcome) + '</dd>';
      var pr = this.pread(r);
      if (pr) rows += '<dt>Power roll</dt><dd>' + esc(C.powerRoll.headline(pr)) + '</dd>';
    }
    if (r.why) rows += '<dt>Why</dt><dd>' + esc(r.why) + '</dd>';
    rows += '<dt>From</dt><dd>' + esc(fromWhere(r)) + (r.origin === 'foundry' ? ' <span class="tt-chip">Foundry</span>' : '') + '</dd>';
    // Whose dice the roll was thrown in, named from the dice catalogue, which is read the
    // first time a roll that carries its dice is opened.
    if (!r.hidden && r.rollerDice && C.rollDice) {
      if (!this.cat) this.loadCatalogue();
      var dn = C.rollDice.name(r, this.cat, r.mine ? 'Your' : (r.rollerName || 'Their') + '’s');
      if (dn) rows += '<dt>Dice</dt><dd>' + esc(dn) + '</dd>';
    }
    rows += '<dt>Seen by</dt><dd>' + esc(this.seenBy(r.mode)) + '</dd>';
    return '<dl class="tt-dl">' + rows + '</dl>';
  };

  Table.prototype.rowHTML = function (r) {
    var open = this.openRow === r.id, chip = this.modeChip(r);
    var chips = '';
    if (r.origin === 'foundry') chips += '<span class="tt-chip">Foundry</span>';
    if (r.source === 'crafting') chips += '<span class="tt-chip">Crafting</span>';
    if (chip) chips += '<span class="tt-chip tt-dmc">' + esc(chip) + '</span>';
    if (!r.hidden && r.outcome) chips += '<span class="tt-chip tt-out">' + esc(r.outcome) + '</span>';
    var did = 'tt-det-' + esc(r.id);
    var bent = !r.hidden && r.bent ? '<p class="tt-bent">' + esc(r.bent) + '</p>' : '';
    return '<li data-id="' + esc(r.id) + '"' + (chip ? ' class="tt-dm"' : '') + '>' +
      '<button type="button" class="tt-row" data-tt-row="' + esc(r.id) + '" aria-expanded="' + open + '" aria-controls="' + did + '">' +
      '<span class="tt-who" aria-hidden="true">' + esc(initials(r.rollerName)) + '</span>' +
      '<span class="tt-l1"><b>' + esc(this.who(r)) + '</b><span>' + esc(r.label || r.formula) + '</span>' + chips + '</span>' +
      '<span class="tt-tot' + (r.hidden ? ' tt-hid' : '') + (this.pread(r) ? ' tt-tier' : '') + '">' + esc(this.figure(r)) + '</span>' +
      '<span class="tt-l2">' + esc(r.formula) + ' · ' + esc(timeOf(r.createdAt)) + '</span></button>' + bent +
      (r.mine && this.decks && this.power ? '<div class="tt-fate" data-tt-fate-slot="' + esc(r.id) + '" aria-live="polite">' + this.fateHTML(r) + '</div>' : '') +
      '<div class="tt-detail" id="' + did + '"' + (open ? '' : ' hidden') + '>' + this.detailHTML(r) + '</div></li>';
  };

  // ---------- Fate cards on a roll ----------
  // After the viewer's own power roll for their hero, one quiet line under it names
  // the fate cards in their hand that could change it. The result on screen is only
  // ever what the server answers; the tier in the line is a preview of an offer.

  var HOW_ALLOWED = { edge: 1, reroll: 1 };

  function decksBase(t) { return '/campaigns/' + encodeURIComponent(t.campaignId) + '/decks'; }

  // modOf: the bonus a formula like "2d10+5" carries, for the detail row's math.
  function modOf(formula) {
    var m = /([+-])(\d+)$/.exec(String(formula || ''));
    return m ? (m[1] === '-' ? -1 : 1) * parseInt(m[2], 10) : 0;
  }

  Table.prototype.fateCards = function () {
    var self = this;
    return C.apiFetch(decksBase(this) + '/hand/bends').then(function (res) { return res.ok ? res.json() : []; }).then(function (list) {
      var hero = self.power && self.power.heroId;
      return (Array.isArray(list) ? list : []).filter(function (c) {
        return c && c.deckId && c.copyId && HOW_ALLOWED[c.how] === 1 && (!hero || c.heroId === hero);
      });
    }).catch(function () { return []; });
  };

  // offerFate starts the line for a roll the viewer just made for their hero.
  Table.prototype.offerFate = function (id) {
    var self = this, r = this.byId[id];
    if (!this.decks || !this.power || !C.powerRoll || !C.powerRoll.bendOffers || !r || !this.pread(r)) return;
    this.fate = { rollId: id, cards: [], choosing: null, die: 0, busy: false, err: '' };
    clearTimeout(this.fateTimer);
    this.fateCards().then(function (cards) {
      if (!self.alive || !self.fate || self.fate.rollId !== id) return;
      self.fate.cards = cards;
      self.renderFate();
      // The line goes when the roll is too old for a card, without waiting for a refresh.
      var left = Date.parse(r.createdAt) + C.powerRoll.BEND_WINDOW_MS - Date.now();
      if (isFinite(left) && left > 0) self.fateTimer = setTimeout(function () { if (self.alive) self.renderFate(); }, left + 250);
    });
  };

  Table.prototype.settleFate = function (id) {
    if (this.fate && this.fate.rollId === id) { this.fate = null; clearTimeout(this.fateTimer); }
    this.renderFate(id);
  };

  // fateOffers: the cards that still fit this roll, or none.
  Table.prototype.fateOffers = function (r) {
    if (!this.fate || this.fate.rollId !== r.id || !this.power || !r.mine) return [];
    return C.powerRoll.bendOffers(r, this.power, this.fate.cards);
  };

  Table.prototype.fateHTML = function (r) {
    var f = this.fate, offers = this.fateOffers(r);
    if (!f || f.rollId !== r.id) return '';
    if (!offers.length && !f.err) return '';
    var err = f.err ? '<span class="tt-err" role="alert">' + esc(f.err) + '</span> ' : '';
    if (f.choosing && f.choosing.card) {
      var dice = (r.dice || []).map(function (d, i) {
        var on = i === f.die;
        return '<button type="button" class="tt-fdie" role="radio" aria-checked="' + on + '" data-tt-fate-die="' + i + '"' + (f.busy ? ' disabled' : '') +
          ' aria-label="d' + num(d.sides) + ' showing ' + num(d.value) + '"><b>' + num(d.value) + '</b><span aria-hidden="true">d' + num(d.sides) + '</span></button>';
      }).join('');
      return '<span class="tt-from">Roll which die again with <b>' + esc(f.choosing.card.name) + '</b>?</span> ' +
        '<span class="tt-fdice" role="radiogroup" aria-label="Die to roll again">' + dice + '</span> ' +
        '<button type="button" class="tt-quiet" data-tt-fate-go' + (f.busy ? ' disabled aria-busy="true"' : '') + '>' + (f.busy ? 'Playing…' : 'Roll it again') + '</button> ' +
        '<button type="button" class="tt-quiet" data-tt-fate-cancel' + (f.busy ? ' disabled' : '') + '>Never mind</button> ' + err;
    }
    var line = offers.map(function (o, i) {
      return '<button type="button" class="tt-quiet tt-fword" data-tt-fate-pick="' + i + '"' + (f.busy ? ' disabled' : '') + '><b>' + esc(o.card.name) + '</b></button> ' + esc(C.powerRoll.describe(o));
    }).join(' · ');
    return '<span class="tt-from">Fate could help: ' + (f.busy ? '<span aria-busy="true">playing…</span>' : '') + '</span> ' + (f.busy ? '' : line + ' ') + err;
  };

  // drape unrolls the fate line down from the result it belongs to (the standard's
  // Drape move): clipped closed, opening over the Drape duration with the line
  // easing down a few pixels. Calm fades it in place and Off shows it at once.
  // The line's height is already settled, so nothing below it moves afterwards.
  function drape(slot) {
    var m = motion();
    if (m === 'off' || !slot || !slot.firstChild || typeof slot.animate !== 'function') return;
    var ms = C.motionMs ? C.motionMs('--dur-standard', 200) : 200;
    var ease = 'cubic-bezier(0.16, 1, 0.3, 1)';
    if (m === 'calm') { slot.animate([{ opacity: 0 }, { opacity: 1 }], { duration: ms, easing: ease }); return; }
    slot.animate([
      { clipPath: 'inset(0 0 100% 0)', transform: 'translateY(-12px)' },
      { clipPath: 'inset(0 0 0 0)', transform: 'none' }
    ], { duration: ms, easing: ease });
  }

  // renderFate redraws only the line, so the log keeps its scroll and open rows.
  Table.prototype.renderFate = function (id) {
    var self = this, rid = id || (this.fate && this.fate.rollId);
    if (!rid) return;
    $$('[data-tt-fate-slot]').forEach(function (slot) {
      if (slot.getAttribute('data-tt-fate-slot') !== rid) return;
      var r = self.byId[rid];
      var had = slot.contains(document.activeElement) ? document.activeElement.getAttribute('data-tt-fate-pick') !== null ? 'pick' : null : null;
      var wasEmpty = !slot.firstChild;
      slot.innerHTML = r ? self.fateHTML(r) : '';
      // Only the line's first appearance for a roll drapes; later redraws are in place.
      if (wasEmpty && slot.firstChild && self.fate && !self.fate.draped) { self.fate.draped = true; drape(slot); }
      if (self.fate && self.fate.focus) {
        var want = self.fate.focus === 'die' ? slot.querySelector('[data-tt-fate-die][aria-checked="true"]') : slot.querySelector('[data-tt-fate-pick="' + self.fate.focusAt + '"]');
        self.fate.focus = '';
        if (want) want.focus({ preventScroll: true });
      } else if (had) {
        var first = slot.querySelector('[data-tt-fate-pick]');
        if (first) first.focus({ preventScroll: true });
      }
    });
  };

  // fatePick: an edge card plays at once; a reroll first asks which die.
  Table.prototype.fatePick = function (i) {
    var f = this.fate, r = f && this.byId[f.rollId];
    if (!f || !r || f.busy) return;
    var o = this.fateOffers(r)[i];
    if (!o) return;
    f.choosing = { card: o.card, kind: o.kind };
    f.err = '';
    if (o.kind === 'reroll') {
      f.die = C.powerRoll.lowerDie(r.dice || []);
      f.focus = 'die';
      this.renderFate();
      return;
    }
    this.fateBend();
  };

  // fateBend asks the server to play the chosen card and shows only its answer.
  Table.prototype.fateBend = function () {
    var self = this, f = this.fate, c = f && f.choosing && f.choosing.card;
    if (!f || !c || f.busy) return;
    var id = f.rollId, body = { rollId: id };
    if (f.choosing.kind === 'reroll') body.die = f.die;
    f.busy = true;
    f.err = '';
    this.renderFate();
    var url = decksBase(this) + '/' + encodeURIComponent(c.deckId) + '/copies/' + encodeURIComponent(c.copyId) + '/bend';
    C.apiFetch(url, { method: 'POST', body: body }).then(function (res) {
      return res.json().catch(function () { return {}; }).then(function (data) { return { ok: res.ok, data: data }; });
    }).then(function (out) {
      if (!self.alive || !self.fate || self.fate.rollId !== id) return;
      if (out.ok && out.data && out.data.bend) { self.applyBend(id, out.data.bend, f.choosing && f.choosing.kind === 'reroll' ? f.die : -1); return; }
      f.busy = false;
      f.choosing = null;
      f.err = (out.data && (out.data.message || out.data.error)) || 'That did not go through. Try again.';
      // The hand may have changed under the refusal; the line reads it again.
      self.fateCards().then(function (cards) {
        if (!self.alive || self.fate !== f) return;
        f.cards = cards;
        f.focus = 'pick';
        f.focusAt = 0;
        self.renderFate();
      });
    }).catch(function () {
      if (!self.alive || self.fate !== f) return;
      f.busy = false;
      f.choosing = null;
      f.err = 'That did not go through. Check your connection and try again.';
      self.renderFate();
    });
  };

  // applyBend puts the server's bent roll in the row, from its reply; the same roll
  // arrives live for everyone else and for this screen again, harmlessly.
  //
  // A reroll throws the one die that was rolled again, with the Table's own throw,
  // and lands on the value the server kept; the row changes when it has landed.
  // Nothing about the result is worked out here.
  Table.prototype.applyBend = function (id, b, die) {
    var self = this, had = this.byId[id];
    var one = die >= 0 && b.dice && b.dice[die] ? b.dice[die] : null;
    var thrown = had && one ? Promise.resolve().then(function () {
      return self.throwDice({ id: id, mine: true, hidden: had.hidden, label: had.label, formula: had.formula,
        dice: [{ sides: one.sides, value: one.value, crit: one.crit || '' }] });
    }).catch(function () { /* a throw that fails is no throw: the row still changes */ }) : Promise.resolve();
    thrown.then(function () { if (self.alive) self.landBend(id, b); });
  };

  Table.prototype.landBend = function (id, b) {
    var had = this.byId[id];
    this.fate = null;
    clearTimeout(this.fateTimer);
    if (had) {
      var next = {};
      Object.keys(had).forEach(function (k) { next[k] = had[k]; });
      next.dice = (b.dice || []).map(function (d) { return { sides: d.sides, value: d.value, crit: d.crit || '' }; });
      next.total = b.total;
      next.label = b.label;
      next.formula = b.formula;
      next.modifier = modOf(b.formula);
      next.bent = b.note;
      this.replace(had, next);
      this.refreshLog(true);
      var row = $('#tt-log li[data-id="' + (W.CSS && CSS.escape ? CSS.escape(id) : id) + '"] .tt-row');
      if (row) row.focus({ preventScroll: true });
    }
    this.say(b.note || '');
  };

  Table.prototype.logHTML = function () {
    if (!this.loaded && !this.loadError) return '<ul class="tt-log" id="tt-log"><li class="tt-empty">Reading the roll log…</li></ul>';
    var head = this.loadError ? '<li class="tt-empty tt-err">' + esc(this.loadError) + '</li>' : '';
    if (this.more) head += '<li class="tt-empty"><button type="button" class="tt-quiet" data-tt-older>Show older rolls</button></li>';
    if (!this.rolls.length) return '<ul class="tt-log" id="tt-log">' + head + (this.loadError ? '' : '<li class="tt-empty">No rolls yet. Pick a die below, or roll from a sheet.</li>') + '</ul>';
    var self = this;
    return '<ul class="tt-log" id="tt-log" aria-label="Roll log">' + head + this.rolls.map(function (r) { return self.rowHTML(r); }).join('') + '</ul>';
  };

  // The power roll line: the hero's characteristics as one-press rolls, and a
  // five-step edge or bane set before the press. A person with no hero numbers
  // types their bonus instead.
  Table.prototype.powerHTML = function () {
    var pw = this.power;
    if (!pw) return '';
    var self = this;
    var known = pw.characteristics.some(function (c) { return c.value != null; });
    var head = '<p class="tt-k">Power roll · ' + esc(pw.dice) + ' + a characteristic' + (pw.hero ? ' <span class="tt-from">' + esc(pw.hero) + '</span>' : '') + '</p>';
    var row;
    if (known) {
      row = '<div class="tt-pstats">' + pw.characteristics.map(function (c) {
        var v = c.value == null ? 0 : num(c.value);
        return '<button type="button" class="tt-dbtn tt-pchip" data-tt-pstat="' + esc(c.key) + '" aria-pressed="' + (self.lastStat === c.key) + '">' + esc(c.label) +
          ' <b>' + (v > 0 ? '+' + v : v) + '</b></button>';
      }).join('') + '</div>';
    } else {
      row = '<div class="tt-pstats"><label class="tt-pbonus"><span class="tt-from">Your bonus</span>' +
        '<input class="tt-field" id="tt-pbonus" type="number" inputmode="numeric" min="-9" max="20" step="1" value="' + this.myBonus() + '"></label>' +
        '<button type="button" class="tt-dbtn" data-tt-pplain>Power roll</button></div>';
    }
    var steps = [[-2, 'Double bane', '2× bane'], [-1, 'Bane', 'Bane'], [0, 'Plain', 'Plain'], [1, 'Edge', 'Edge'], [2, 'Double edge', '2× edge']];
    var seg = '<div class="tt-seg tt-pedge" role="group" aria-label="Edge or bane">' + steps.map(function (st) {
      return '<button type="button" data-tt-pstep="' + st[0] + '" aria-pressed="' + (self.step === st[0]) + '" aria-label="' + st[1] + '"><span class="tt-pw" aria-hidden="true">' + st[1] + '</span><span class="tt-pn" aria-hidden="true">' + st[2] + '</span></button>';
    }).join('') + '</div>';
    return '<div class="tt-power" role="group" aria-label="Power roll">' + head + row + seg +
      '<p class="tt-from">Press a characteristic to roll it. Edge or bane is set first and clears after the roll.</p></div>';
  };

  // powerRoll asks the server for one power roll; the edge or bane clears after.
  // A roll of the hero's own number names the hero, so Foundry posts it as
  // the hero's actor.
  Table.prototype.powerRoll = function (name, value, key, heroId) {
    var p = C.powerRoll.plan(this.power, name, value, this.step);
    this.lastStat = key || '';
    this.setStep(0);
    this.roll(p.formula, p.label, heroId);
    $$('[data-tt-pstat]').forEach(function (b) { b.setAttribute('aria-pressed', String(b.getAttribute('data-tt-pstat') === key)); });
  };

  Table.prototype.setStep = function (n) {
    this.step = n;
    $$('[data-tt-pstep]').forEach(function (b) { b.setAttribute('aria-pressed', String(+b.getAttribute('data-tt-pstep') === n)); });
  };

  Table.prototype.rollerHTML = function () {
    var gm = esc(this.gm);
    var modes = this.director ?
      [['public', 'Everyone sees it'], ['gm', gm + 's only'], ['self', 'Just me']] :
      [['public', 'Everyone sees it'], ['gm', 'The ' + gm + ' and me'], ['blind', 'Blind: only the ' + gm], ['self', 'Just me']];
    var die = function (s) {
      return '<button type="button" class="tt-dbtn" data-tt-quick="d' + s + '" aria-label="Roll a d' + s + '"><span class="tt-mini" aria-hidden="true">' + C.tableDice.svg(s) + '</span>d' + s + '</button>';
    };
    var pw = this.power;
    var buttons = (pw ? POWER_QUICK : QUICK).map(die).join('');
    var rest = '';
    if (pw) {
      rest = '<button type="button" class="tt-quiet" data-tt-other aria-expanded="' + this.otherDice + '" aria-controls="tt-otherdice">Other dice</button>' +
        '<span class="tt-dice tt-other" id="tt-otherdice"' + (this.otherDice ? '' : ' hidden') + '>' +
        QUICK.filter(function (s) { return POWER_QUICK.indexOf(s) < 0; }).map(die).join('') + '</span>';
    }
    return '<form class="tt-roller" data-tt-form novalidate>' + this.powerHTML() + '<div class="tt-dice">' + buttons + rest + '</div>' +
      '<div class="tt-crow"><label class="tt-sr" for="tt-fx">Dice to roll</label><input class="tt-field" id="tt-fx" autocomplete="off" maxlength="120" placeholder="' + (pw ? '2d10+2, d6, d3' : '2d10+2, d20, 4d6') + '">' +
      '<label class="tt-sr" for="tt-mode">Who sees it</label><select class="tt-mode" id="tt-mode">' +
      modes.map(function (m) { return '<option value="' + m[0] + '">' + m[1] + '</option>'; }).join('') + '</select>' +
      '<button type="submit" class="tt-go">Roll</button></div><p class="tt-ferr" id="tt-ferr" role="alert" hidden></p>' + this.limitsHTML() + '</form>';
  };

  Table.prototype.diceHTML = function () {
    var self = this, mine = this.myLook();
    var seg = function (attr, cur) {
      return LOOKS.map(function (l) { return '<button type="button" ' + attr + '="' + l[0] + '" aria-pressed="' + (cur === l[0]) + '">' + l[1] + '</button>'; }).join('');
    };
    var note = { quick: 'Light and quick on any device, and fine on a busy table.', rune: 'The rune dice, thrown in 3D. Dice they don’t come in play as quick 2D.', none: 'No dice are thrown: the result goes straight to the notice and the log.' }[mine];
    var out = '<div class="tt-mydice"><div><p class="tt-k">Your dice</p><p class="tt-from">How dice are drawn for you. It changes nothing anyone else sees.</p></div>' +
      '<div class="tt-seg" role="group" aria-label="How your dice are drawn">' + seg('data-tt-look', mine) + '</div><p class="tt-from">' + note + '</p>';
    if (this.look) out += '<button type="button" class="tt-quiet" data-tt-look-reset>Use the table’s choice (' + esc(lookName(this.tableLook)) + ')</button>';
    var cseg = [['on', 'On'], ['off', 'Off']].map(function (c) {
      return '<button type="button" data-tt-crits="' + c[0] + '" aria-pressed="' + ((c[0] === 'on') === self.crits) + '">' + c[1] + '</button>';
    }).join('');
    out += '<div><p class="tt-k">Crit animations</p></div><div class="tt-seg" role="group" aria-label="Crit animations">' + cseg + '</div>' +
      '<p class="tt-from">Off keeps a crit’s coloured edge on the dice, without the effects. Only for you.</p>';
    if (this.power) {
      var sseg = [['on', 'On'], ['off', 'Off']].map(function (c) {
        return '<button type="button" data-tt-sums="' + c[0] + '" aria-pressed="' + ((c[0] === 'on') === self.sums) + '">' + c[1] + '</button>';
      }).join('');
      out += '<div><p class="tt-k">Show the sum when dice land</p></div><div class="tt-seg" role="group" aria-label="Show the sum when dice land">' + sseg + '</div>' +
        '<p class="tt-from">Beside a power roll’s dice, the bonuses add up and the tier bar fills. Off leaves the dice and the notice. Only for you.</p>';
    }
    if (this.director) {
      out += '<div><p class="tt-k">The table’s dice</p><p class="tt-from">What a player who hasn’t picked starts on.</p></div>' +
        '<div class="tt-seg" role="group" aria-label="The table’s dice">' + seg('data-tt-tablelook', self.tableLook) + '</div>';
    }
    if (mine === 'rune') out += this.pickHTML();
    out += '<div class="tt-ptray" id="tt-ptray"></div><button type="button" class="tt-quiet" data-tt-try>Throw a test set</button></div>';
    return out;
  };

  // The person's own rune dice: a theme or no theme, the die's colour, and the mix of 20s and 1s
  // each roll plays one of. Needs the catalogue, which the first draw asks for.
  Table.prototype.pickHTML = function () {
    if (!this.camp) return '';
    if (!this.camp.playersPick) return '<p class="tt-from">Your ' + esc(this.gm) + ' has set everyone’s dice.</p>';
    if (!this.cat) { this.loadCatalogue(); return '<p class="tt-from">Reading the dice…</p>'; }
    var set = this.curSet(), th = this.themeOf(set);
    var own = this.ownMix('succ').length > 0 || this.ownMix('fail').length > 0;
    // A mix of their own opens the shelves, so the line above them is never wrong.
    if (this.mixOpen === null) this.mixOpen = own;
    var out = '<div class="tt-picks"><div><p class="tt-k">Your rune dice</p><p class="tt-from">Your rolls are thrown in these on everyone’s screen. Saved with your account.</p></div>';
    if (this.pickErr) out += '<p class="tt-ferr" role="alert">' + esc(this.pickErr) + '</p>';
    out += this.themesHTML(set, th);
    if (!th) out += this.diesHTML(set);
    out += this.coloursHTML(set);
    if (!this.mixOpen) {
      out += '<p class="tt-from">' + (own ? 'A different 20 or 1 from your own mix plays on each roll.' : th ? 'A different 20 or 1 from the theme plays on each roll.' : 'Plays the campaign’s 20s and 1s.') + '</p>';
    }
    out += '<div class="tt-try"><button type="button" class="tt-quiet" data-tt-trycrit="succ">Try a 20</button><button type="button" class="tt-quiet" data-tt-trycrit="fail">Try a 1</button></div>' +
      '<button type="button" class="tt-quiet tt-mix" data-tt-mix data-tt-fk="mix" aria-expanded="' + !!this.mixOpen + '" aria-controls="tt-mixbox">Mix and match <span aria-hidden="true">›</span></button>';
    if (this.mixOpen) out += this.mixHTML(set, th, own);
    return out + '</div>';
  };

  // Number words for what a theme brings: "two 20s, three 1s".
  var NUMBER = ['no', 'one', 'two', 'three', 'four', 'five', 'six', 'seven', 'eight', 'nine', 'ten', 'eleven', 'twelve'];
  function countOf(n, what) { return (NUMBER[n] || String(n)) + ' ' + what + (n === 1 ? '' : 's'); }

  // Catalogue entries, and the set the picker shows (the engine's default for an empty one).
  Table.prototype.setInfo = function (key) {
    return this.cat.sets.filter(function (x) { return x.key === key; })[0] || this.cat.sets[0];
  };
  Table.prototype.curSet = function () { return this.effSet() || (this.cat.defaults && this.cat.defaults.set) || this.cat.sets[0].key; };
  // The colour a set is drawn in for this person: on their set, the one they or the campaign
  // chose; on any other, the one picking that set would give.
  Table.prototype.colourOf = function (key) {
    var x = this.setInfo(key), c = this.camp || {}, p = this.personal, want = '';
    if (key === this.curSet()) want = c.playersPick && p.set && this.offered(p.set) ? p.colour : c.diceColour;
    var def = this.cat.defaults && this.cat.defaults.colour;
    return x.colours.filter(function (o) { return o.key === want; })[0] || x.colours.filter(function (o) { return o.key === def; })[0] || x.colours[0];
  };
  // The unthemed sets on offer, and the one "No theme" leads to: the campaign's die where it
  // has no theme, else the first of them.
  Table.prototype.plainSets = function () {
    var self = this;
    return this.cat.sets.filter(function (x) { return !self.themeOf(x.key) && self.offered(x.key); });
  };
  Table.prototype.plainTarget = function () {
    var camp = (this.camp && this.camp.diceSet) || (this.cat.defaults && this.cat.defaults.set) || '', plain = this.plainSets();
    return plain.some(function (x) { return x.key === camp; }) ? camp : (plain[0] ? plain[0].key : '');
  };

  // A die's picture, drawn once by the engine and kept for the page. '' until it arrives, when
  // every picture waiting on it is filled; without WebGL the tile keeps its name alone.
  Table.prototype.pic = function (set, colour, px) {
    var key = set + '|' + colour + '|' + px, self = this, d = C.dice;
    if (this.pics[key]) return this.pics[key];
    if (!this.picAsked[key] && d && typeof d.portrait === 'function') {
      this.picAsked[key] = true;
      d.portrait({ set: set, colour: colour, value: 20, px: px }).then(function (url) {
        self.pics[key] = url;
        $$('img[data-tt-pic]').forEach(function (im) { if (im.getAttribute('data-tt-pic') === key) { im.src = url; im.classList.add('tt-in'); } });
      }, function () { /* the name stands alone */ });
    }
    return '';
  };
  function picImg(key, url) {
    return '<img alt="" draggable="false" data-tt-pic="' + esc(key) + '"' + (url ? ' class="tt-in" src="' + esc(url) + '"' : '') + '>';
  }
  Table.prototype.picFor = function (set, px) {
    var col = this.colourOf(set).key;
    return picImg(set + '|' + col + '|' + px, this.pic(set, col, px));
  };

  // One choice in a radiogroup: a button that reads as a radio, reached by arrows, one tab stop.
  function radio(cls, on, attrs, body) {
    return '<button type="button" class="' + cls + '" role="radio" aria-checked="' + on + '" tabindex="' + (on ? 0 : -1) + '" ' + attrs + '>' + body + '</button>';
  }

  // The themes as cards: "No theme" first, then each themed set on offer, with what it brings.
  Table.prototype.themesHTML = function (set, th) {
    var self = this, cards = '';
    if (this.plainSets().length) {
      var to = th ? this.plainTarget() : set;
      cards += radio('tt-theme', !th, 'data-tt-theme="" data-tt-fk="theme:"', this.picFor(to, THEME_PX) +
        '<span><b>No theme</b><small>Any die, with the campaign’s 20s and 1s</small></span>');
    }
    ((this.camp && this.camp.themes) || []).forEach(function (t) {
      if (!self.offered(t.set) || !self.cat.sets.some(function (x) { return x.key === t.set; })) return;
      var brings = (t.note ? t.note + ' · ' : '') + countOf((t.succ || []).length, '20') + ', ' + countOf((t.fail || []).length, '1');
      cards += radio('tt-theme', !!th && th.set === t.set, 'data-tt-theme="' + esc(t.set) + '" data-tt-fk="theme:' + esc(t.set) + '"', self.picFor(t.set, THEME_PX) +
        '<span><b>' + esc(self.setInfo(t.set).name) + '</b><small>' + esc(brings) + '</small></span>');
    });
    return '<div class="tt-themes" role="radiogroup" aria-label="Theme">' + cards + '</div>';
  };

  // With no theme, the die itself: every unthemed set on offer.
  Table.prototype.diesHTML = function (set) {
    var self = this, plain = this.plainSets();
    var tiles = plain.map(function (x) {
      return radio('tt-dtile', x.key === set, 'data-tt-die="' + esc(x.key) + '" data-tt-fk="die:' + esc(x.key) + '"', self.picFor(x.key, DIE_PX) + '<span>' + esc(x.name) + '</span>');
    }).join('');
    return '<div class="tt-dies"><p class="tt-shelf-h" aria-hidden="true">Die <span>' + plain.length + (plain.length === 1 ? ' die' : ' dice') + '</span></p>' +
      '<div class="tt-dgrid" role="radiogroup" aria-label="Die">' + tiles + '</div></div>';
  };

  // A colour dot wears the colourway's own swatch; only hex colours reach the style.
  function hexOr(c, d) { return /^#[0-9a-f]{3,8}$/i.test(c || '') ? c : d; }
  Table.prototype.coloursHTML = function (set) {
    var x = this.setInfo(set), cur = this.colourOf(set).key;
    var dots = x.colours.map(function (c) {
      var g = c.swatch || [], a = hexOr(g[0], '#9ca3af'), b = hexOr(g[g.length - 1], a);
      return '<button type="button" data-tt-colour="' + esc(c.key) + '" data-tt-fk="colour:' + esc(c.key) + '" aria-pressed="' + (c.key === cur) + '" aria-label="' + esc(c.name) + '" title="' + esc(c.name) + '" style="--c:linear-gradient(135deg,' + a + ',' + b + ')"></button>';
    }).join('');
    return '<div class="tt-cols"><span class="tt-from" id="tt-cols-h">Colour</span><span class="tt-dots" role="group" aria-labelledby="tt-cols-h">' + dots + '</span></div>';
  };

  // The two shelves, opened by Mix and match.
  Table.prototype.mixHTML = function (set, th, own) {
    return '<div class="tt-mixbox" id="tt-mixbox"><p class="tt-from"><b class="tt-own">Your own mix.</b> Each roll plays one of the ticked ones at random. Tick one to always see it.</p>' +
      this.shelfHTML('succ', 'Your 20s', set, th) + this.shelfHTML('fail', 'Your 1s', set, th) +
      '<button type="button" class="tt-quiet" data-tt-mixreset' + (own ? '' : ' disabled') + '>' + (th ? 'Back to the theme’s own' : 'Back to the campaign’s own') + '</button></div>';
  };

  // The ticked crits as shown: the mix that plays, or the engine's default when none is set.
  Table.prototype.shownMix = function (kind) {
    var mix = this.mixOf(kind), def = this.cat.defaults && this.cat.defaults[kind];
    return mix.length ? mix : (def ? [def] : []);
  };

  // A shelf of still pictures, each ticked or not. Only crits that may play on the set are
  // offered; the theme's own come first, named by the theme.
  Table.prototype.shelfHTML = function (kind, label, set, th) {
    var self = this, shown = this.shownMix(kind), mine = th ? th[kind] || [] : [];
    var list = this.cat.crits[kind].filter(function (c) { return self.critAllowed(c.key, set); });
    list = list.filter(function (c) { return mine.indexOf(c.key) >= 0; }).concat(list.filter(function (c) { return mine.indexOf(c.key) < 0; }));
    var ticked = list.filter(function (c) { return shown.indexOf(c.key) >= 0; }).length;
    var tag = th ? '<small>' + esc(this.setInfo(th.set).name) + '</small>' : '';
    var tiles = list.map(function (c) {
      var on = shown.indexOf(c.key) >= 0, last = on && ticked === 1;
      return '<button type="button" class="tt-ctile" data-tt-crit="' + kind + '" data-tt-key="' + esc(c.key) + '" data-tt-fk="crit:' + kind + ':' + esc(c.key) + '" aria-pressed="' + on + '"' +
        (last ? ' aria-disabled="true" title="' + esc(c.name) + ' (keep one ticked)"' : ' title="' + esc(c.name) + '"') + '>' +
        (c.still ? '<img alt="" loading="lazy" draggable="false" src="' + esc(c.still) + '">' : '<span class="tt-ctile-pic"></span>') +
        '<span class="tt-ctile-n">' + esc(c.name) + (mine.indexOf(c.key) >= 0 ? tag : '') + '</span></button>';
    }).join('');
    return '<div class="tt-shelf"><p class="tt-shelf-h" id="tt-sh-' + kind + '">' + label + ' <span>shuffle ' + ticked + ' of ' + list.length + '</span></p>' +
      '<div class="tt-cgrid" role="group" aria-labelledby="tt-sh-' + kind + '">' + tiles + '</div></div>';
  };

  // ---------- Picking ----------

  // A pick starts from what is saved, is drawn at once, and goes back with the server's reason if
  // refused (savePicks).
  Table.prototype.repick = function (next) {
    var was = readPicks(JSON.stringify(this.personal));
    this.personal = next;
    this.savePicks(null, was);
    this.renderSection('dice');
  };
  // A theme brings its own 20s and 1s, so choosing one starts the mix afresh.
  Table.prototype.pickTheme = function (key) {
    var th = this.themeOf(this.curSet());
    if (key ? th && th.set === key : !th) return;
    var to = key;
    if (!key) {
      // No theme on the campaign's own die follows it.
      to = this.plainTarget();
      if (to === ((this.camp && this.camp.diceSet) || (this.cat.defaults && this.cat.defaults.set))) to = '';
    }
    this.repick({ set: to, colour: '', succ: '', fail: '' });
  };
  Table.prototype.pickDie = function (key) {
    if (key === this.curSet()) return;
    var camp = (this.camp && this.camp.diceSet) || (this.cat.defaults && this.cat.defaults.set);
    var p = readPicks(JSON.stringify(this.personal));
    p.set = key === camp ? '' : key;
    p.colour = '';
    this.repick(p);
  };
  // A colour belongs to its die, so the die is saved with it.
  Table.prototype.pickColour = function (key) {
    var p = readPicks(JSON.stringify(this.personal));
    p.set = this.curSet();
    p.colour = key;
    this.repick(p);
  };
  // Ticking or unticking one crit of the mix. The mix starts from what plays now; at least one
  // stays ticked, and a mix that is just what plays without one is saved as none.
  Table.prototype.toggleCrit = function (kind, key) {
    var set = this.curSet(), cur = this.shownMix(kind);
    var next = cur.indexOf(key) >= 0 ? cur.filter(function (k) { return k !== key; }) : cur.concat([key]);
    if (!next.length || !this.critAllowed(key, set)) return;
    var base = this.baseMix(kind, set), def = this.cat.defaults && this.cat.defaults[kind];
    if (!base.length && def) base = [def];
    var same = next.length === base.length && next.every(function (k) { return base.indexOf(k) >= 0; });
    var p = readPicks(JSON.stringify(this.personal));
    p[kind] = same ? '' : this.cat.crits[kind].map(function (c) { return c.key; }).filter(function (k) { return next.indexOf(k) >= 0; }).join(',');
    this.repick(p);
  };
  Table.prototype.resetMix = function () {
    var p = readPicks(JSON.stringify(this.personal));
    p.succ = ''; p.fail = '';
    this.repick(p);
    var m = $('[data-tt-mix]');
    if (m) m.focus({ preventScroll: true });
  };
  // A 20 or a 1 thrown in the card's tray, playing one crit of the mix that would play now.
  Table.prototype.tryCrit = function (kind) {
    var tray = document.getElementById('tt-ptray');
    if (!tray || !C.dice || typeof C.dice.roll !== 'function') return;
    var label = kind === 'succ' ? 'Try a 20' : 'Try a 1';
    C.dice.roll([{ label: label, dice: [{ sides: 20, value: kind === 'succ' ? 20 : 1, crit: this.crits ? kind : 'none' }] }], {
      host: tray, table: this.myDice(), describe: function () { return label + '.'; }
    }).catch(function () { /* nothing was thrown */ });
  };

  Table.prototype.loadCatalogue = function () {
    var self = this;
    if (this.catAsked || !C.dice || typeof C.dice.catalogue !== 'function') return;
    this.catAsked = true;
    C.dice.catalogue().then(function (c) {
      self.cat = c;
      if (!self.alive) return;
      if (self.drawn()) self.renderSection('dice');
      // Rows' details are drawn with the rows, so they are redrawn to name their dice.
      if (self.loaded) self.refreshLog(true);
    }).catch(function () { self.catAsked = false; });
  };

  function lookName(k) { var l = LOOKS.filter(function (x) { return x[0] === k; })[0]; return l ? l[1] : k; }

  Table.prototype.sectionHTML = function (id) {
    if (id === 'rolls') return this.logHTML() + this.rollerHTML();
    if (id === 'tonight') return this.tonightHTML();
    if (id === 'hand') return this.handHTML();
    return this.diceHTML();
  };

  Table.prototype.leafHTML = function (i) {
    var cur = this.leaves[i], self = this;
    var menu = this.sections.map(function (s) {
      var j = self.leaves.indexOf(s[0]);
      var note = s[0] === cur ? 'Showing here' : j >= 0 ? 'Swaps with leaf ' + (j + 1) : '';
      return '<button type="button" role="menuitemradio" aria-checked="' + (s[0] === cur) + '" data-tt-leaf="' + i + '" data-tt-sec="' + s[0] + '"><span>' + s[1] + '</span><span class="tt-mnote">' + note + '</span></button>';
    }).join('');
    return '<section class="tt-leaf' + (this.phoneLeaf === i ? ' tt-on-phone' : '') + '" aria-label="' + SECTION_NAME[cur] + '">' +
      '<div class="tt-ltabs"><button type="button" class="tt-lpick" data-tt-pick="' + i + '" aria-haspopup="menu" aria-expanded="false" aria-controls="tt-lm-' + i + '">' + SECTION_NAME[cur] +
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg></button>' +
      '<div class="tt-lmenu" id="tt-lm-' + i + '" role="menu" aria-label="Show in this leaf" hidden>' + menu + '</div></div>' +
      '<div class="tt-lbody" id="tt-lb-' + i + '">' + this.sectionHTML(cur) + '</div></section>';
  };

  Table.prototype.drawerHTML = function () {
    var self = this;
    var sw = '<div class="tt-phone-sw" role="group" aria-label="Leaves">' + this.leaves.map(function (s, i) {
      return '<button type="button" class="tt-ptab" data-tt-phone="' + i + '" aria-pressed="' + (self.phoneLeaf === i) + '">' + SECTION_NAME[s] + '</button>';
    }).join('') + '</div>';
    // A player's phone has the rest of their screen one press away.
    var rest = this.sheet && this.plsHost ? '<button type="button" class="tt-quiet tt-rest" data-tt-screen>Hero, turn order, trackers</button>' : '';
    var body = '<div class="tt-dhead"><h2>Table</h2><button type="button" class="tt-icon" data-tt-close aria-label="Close the Table">' + X + '</button></div>' + this.waitHTML() + sw + rest +
      '<div class="tt-leaves" style="--tt-n:' + this.leaves.length + '">' + this.leaves.map(function (s, i) { return self.leafHTML(i); }).join('') + '</div>';
    if (!this.sheet) return body;
    // Resting, the sheet's contents sit off screen: inert keeps them out of
    // the tab order until it is lifted.
    return this.grabHTML() + '<div class="tt-sheetbody" id="tt-sheetbody"' + (this.h === 'rest' ? ' inert' : '') + '>' + this.sheetMomentHTML() + body + '</div>';
  };

  // ---------- The phone's sheet ----------

  Table.prototype.syncSheet = function () {
    var on = !!this.mql.matches;
    if (on === this.sheet) return;
    this.sheet = on;
    this.leaves = this.readLeaves(store('leaves.' + this.key));
    var d = this.drawer(); if (d) d.remove();
    this.open = false;
    this.h = 'rest';
    this.tab.setAttribute('aria-expanded', 'false');
    if (on) {
      document.documentElement.setAttribute('data-tt-sheet', '');
      this.ensureSheet();
      if (!this.loaded) this.load();
      // The sheet holds Tonight from the start, so its list is read now too.
      if (!this.shownLoaded) this.loadShown();
    } else {
      document.documentElement.removeAttribute('data-tt-sheet');
    }
    // A phone keeps the sheet: the players' screen tucks away and its cards
    // point to the sheet; back on a computer they are drawn again.
    var h = this.plsHost, api = h && h._dmsApi;
    if (on && api && api.out()) api.toggle(false);
    if (this.mounts) { this.paintMounts(); if (!on) this.armScreen(); }
    this.paintPause();
    this.labelTab();
  };

  // labelTab names what the die opens: the players' screen on a computer,
  // the drawer or the phone's sheet otherwise.
  Table.prototype.labelTab = function () {
    if (!this.plsHost) return;
    var screen = !this.sheet;
    var name = screen ? "Your screen: hero, rolls and dice" : 'The table: rolls and dice';
    this.tab.setAttribute('aria-label', name);
    this.tab.setAttribute('title', name + ' (T)');
    if (screen) this.tab.removeAttribute('aria-controls');
    else this.tab.setAttribute('aria-controls', 'tt-drawer');
  };

  Table.prototype.ensureSheet = function () {
    var d = this.drawer();
    if (d && d.classList.contains('tt-sheet')) return d;
    if (d) d.remove();
    d = document.createElement('div');
    d.id = 'tt-drawer';
    d.className = 'tt-drawer tt-sheet';
    d.dataset.h = this.h;
    d.setAttribute('role', 'region');
    d.setAttribute('aria-label', 'Table');
    d.innerHTML = this.drawerHTML();
    document.body.appendChild(d);
    this.wireSheet(d);
    this.refreshGrab(false);
    return d;
  };

  Table.prototype.grabHTML = function () {
    return '<button type="button" class="tt-grab" data-tt-grab aria-expanded="' + (this.h !== 'rest') + '" aria-controls="tt-sheetbody" aria-label="The table: rolls and dice">' +
      '<span class="tt-grip" aria-hidden="true"></span><span class="tt-last" data-tt-last>' + esc(this.lastRollText()) + '</span>' +
      '<span class="tt-gn" data-tt-gcount hidden></span></button>' +
      // A phone's screen is a press away, so its raise-hand button rests here.
      (C.raisedHand ? C.raisedHand.html('tt-raise') : '');
  };

  // The resting line: who rolled last and what came up.
  Table.prototype.lastRollText = function () {
    var r = this.rolls[this.rolls.length - 1];
    if (!r) return 'The table';
    return this.who(r) + ' · ' + (r.label || r.formula) + ' · ' + (r.hidden ? '?' : r.total);
  };

  // refreshGrab redraws only the line's words and count, so a drag on it is
  // never interrupted; move is true for a new roll, which nudges the text.
  Table.prototype.refreshGrab = function (move) {
    var last = $('[data-tt-last]'), n = $('[data-tt-gcount]');
    if (!last) return;
    var text = this.lastRollText();
    if (last.textContent !== text) {
      last.textContent = text;
      if (move && motion() !== 'off') { last.classList.remove('tt-grow'); void last.offsetWidth; last.classList.add('tt-grow'); }
    }
    if (n) {
      var total = this.total();
      n.hidden = !total;
      n.textContent = total > 99 ? '99+' : String(total);
    }
  };

  Table.prototype.leafTo = function (sec) {
    var i = this.leaves.indexOf(sec);
    if (i < 0 || this.phoneLeaf === i) return;
    this.phoneLeaf = i;
    var keep = this.keepForm(), d = this.drawer();
    if (d) { d.innerHTML = this.drawerHTML(); this.paintPause(); }
    this.restoreForm(keep);
  };

  // setHeight moves the sheet to a height. The move itself is CSS: a
  // transform on [data-h], so dragging and letting go share one path.
  Table.prototype.setHeight = function (h) {
    var d = this.ensureSheet();
    this.h = h;
    d.dataset.h = h;
    d.style.transform = '';
    d.classList.remove('tt-drag');
    this.open = h !== 'rest';
    if (motion() === 'calm') { d.classList.remove('tt-fadein'); void d.offsetWidth; d.classList.add('tt-fadein'); }
    if (h === 'lift') this.leafTo('rolls');
    var body = $('.tt-sheetbody', d), grab = $('[data-tt-grab]', d);
    if (body) { if (h === 'rest') body.setAttribute('inert', ''); else body.removeAttribute('inert'); }
    if (grab) grab.setAttribute('aria-expanded', String(h !== 'rest'));
    this.closeMenus();
    if (h === 'rest') {
      var a = document.activeElement;
      if (a && d.contains(a) && a !== grab && a.blur) a.blur();
    } else if (h === 'full') {
      this.scrollLog();
    }
    this.seen();
    this.nlCheck();
    this.refreshGrab(false);
  };

  Table.prototype.stepSheet = function (dir) {
    var i = HEIGHTS.indexOf(this.h);
    if (dir === undefined) dir = this.h === 'full' ? -1 : 1;
    this.setHeight(HEIGHTS[Math.max(0, Math.min(2, i + dir))]);
  };

  // The three resting places, as how far down the sheet's own height each sits.
  Table.prototype.offsets = function (d) {
    var H = d.offsetHeight, probe = document.createElement('div');
    probe.style.cssText = 'position:fixed;visibility:hidden;padding-bottom:env(safe-area-inset-bottom,0px)';
    document.body.appendChild(probe);
    var safe = parseFloat(getComputedStyle(probe).paddingBottom) || 0;
    probe.remove();
    return { rest: Math.max(0, H - REST_PX - safe), lift: Math.max(0, H - LIFT_SHARE * W.innerHeight), full: 0 };
  };

  // Dragging follows the finger 1:1 and lets go to the nearest height; a
  // quick flick goes one height in its direction; a tap goes one up.
  Table.prototype.wireSheet = function (d) {
    var self = this, st = null;
    d.addEventListener('pointerdown', function (ev) {
      var g = ev.target.closest && ev.target.closest('[data-tt-grab]');
      if (!g || (ev.pointerType === 'mouse' && ev.button !== 0)) return;
      var off = self.offsets(d);
      st = { id: ev.pointerId, y0: ev.clientY, from: off[self.h], off: off, moved: false, t0: Date.now(), samples: [[Date.now(), ev.clientY]] };
      try { g.setPointerCapture(ev.pointerId); } catch (e) { /* the drag still follows the sheet */ }
    });
    d.addEventListener('pointermove', function (ev) {
      if (!st || ev.pointerId !== st.id) return;
      var dy = ev.clientY - st.y0;
      if (!st.moved && Math.abs(dy) < 6) return;
      st.moved = true;
      d.classList.add('tt-drag');
      var y = Math.max(0, Math.min(st.off.rest, st.from + dy));
      d.style.transform = 'translateY(' + y + 'px)';
      st.y = y;
      st.samples.push([Date.now(), ev.clientY]);
      if (st.samples.length > 6) st.samples.shift();
    });
    var end = function (ev) {
      if (!st || ev.pointerId !== st.id) return;
      var s = st; st = null;
      if (!s.moved) { if (ev.type === 'pointerup') self.stepSheet(); return; }
      var a = s.samples[0], b = s.samples[s.samples.length - 1];
      var v = b[0] > a[0] ? (b[1] - a[1]) / (b[0] - a[0]) : 0;
      var idx = HEIGHTS.indexOf(self.h), to;
      if (Math.abs(v) > 0.5) to = Math.max(0, Math.min(2, idx + (v < 0 ? 1 : -1)));
      else {
        to = 0;
        HEIGHTS.forEach(function (h, i) { if (Math.abs(s.off[h] - s.y) < Math.abs(s.off[HEIGHTS[to]] - s.y)) to = i; });
      }
      self.setHeight(HEIGHTS[to]);
    };
    d.addEventListener('pointerup', end);
    d.addEventListener('pointercancel', end);
  };

  // ---------- The players' screen ----------
  // A player or scribe on a computer gets the players' screen (the dmscreen
  // plugin's fragment, docked by dm_screen.js) instead of the drawer: the die,
  // T and R show it, and its Tonight, Rolls and Dice cards are drawn here, so
  // those leaves have one implementation. On a phone the sheet keeps those, and
  // a word on it opens the screen for the other cards.

  // armScreen names the screen's element a widget once there is a computer to
  // show it on, or a phone asks for it, so no phone downloads the dock unasked.
  Table.prototype.armScreen = function (asked) {
    var h = this.plsHost;
    if (!h || (this.sheet && !asked) || h.getAttribute('data-widget')) return;
    h.setAttribute('data-widget', h.getAttribute('data-pls-widget') || 'dm-screen');
    if (C.mountWidget) C.mountWidget(h);
  };

  // screen is the players' screen's handle when it, not the drawer, answers
  // the die now; null for a Director, on a phone, or before its script runs.
  Table.prototype.screen = function () {
    var h = this.plsHost;
    return h && !this.sheet && h._dmsApi ? h._dmsApi : null;
  };

  // openPhoneScreen lowers the sheet and lays the players' screen over the
  // page, once its script has come.
  Table.prototype.openPhoneScreen = function () {
    var self = this, h = this.plsHost, tries = 100;
    this.setHeight('rest');
    this.armScreen(true);
    (function go() {
      var api = h._dmsApi;
      if (api) { if (!api.out()) api.toggle(false); return; }
      if (self.sheet && tries--) setTimeout(go, 50);
    })();
  };

  Table.prototype.wireScreen = function () {
    var self = this, h = this.plsHost;
    if (!h) return;
    this.armScreen();
    this.labelTab();
    // The screen stays on the page across boosted links, so what it shows of
    // a hero or the day can go stale: coming out after a page change, or
    // after a minute away, it fetches itself again.
    this.plsFresh = 0;
    this.plsStale = false;
    this.on(document, 'htmx:pushedIntoHistory', function () { self.plsStale = true; });
    this.on(h, 'dms:docked', function (ev) {
      var d = ev.detail || {};
      if (d.out) {
        var old = self.plsStale || Date.now() - self.plsFresh > 60000;
        if (old && h.querySelector('[data-pls]') && W.htmx) W.htmx.trigger(document.body, 'pls-refresh');
        self.plsStale = false;
        self.plsFresh = Date.now();
      }
      self.tab.setAttribute('aria-expanded', d.out ? 'true' : 'false');
      if (d.refocus) self.tab.focus({ preventScroll: true });
    });
  };

  // openScreen shows the screen, on one section when sec is set; resolves
  // once that card is drawn.
  Table.prototype.openScreen = function (api, sec) {
    if (!sec) { if (!api.out()) api.toggle(false); return Promise.resolve(null); }
    return api.open(sec);
  };

  // openRoller opens Rolls with the roller in focus: the first of the hero's
  // characteristics when stats is set and the game has a power roll, else the
  // dice field.
  Table.prototype.openRoller = function (stats) {
    var done = function () {
      var b = stats && $('[data-tt-pstat], [data-tt-pplain]');
      var f = b || document.getElementById('tt-fx');
      if (f) f.focus({ preventScroll: false });
    };
    var api = this.screen();
    if (api) { this.openScreen(api, 'rolls').then(done); return; }
    this.openTable('rolls');
    done();
  };

  // mount draws a section into a box on the players' screen. A drawer left
  // open (the die pressed before the screen's script came) closes first, so
  // the two never hold the same ids.
  Table.prototype.mount = function (sec, el) {
    if (this.open && !this.sheet) this.closeTable(false);
    this.mounts[sec] = el;
    this.paintMount(sec);
    if (!this.loaded) this.load();
    if (!this.shownLoaded) this.loadShown();
    this.loadCuts();
    this.nlCheck();
    var self = this;
    // A card unfolding or the screen coming out shows the log: that is when
    // its rolls count as seen.
    if (W.ResizeObserver) {
      if (!this.mountSeen) {
        this.mountSeen = new W.ResizeObserver(function () {
          if (self.mountShowing('rolls')) { self.scrollLog(); self.seen(); }
          self.nlCheck();
        });
      }
      this.mountSeen.observe(el);
    }
  };

  Table.prototype.unmount = function (el) {
    var self = this;
    Object.keys(this.mounts).forEach(function (s) { if (self.mounts[s] === el) delete self.mounts[s]; });
    if (this.mountSeen) this.mountSeen.unobserve(el);
  };

  Table.prototype.hasMounts = function () { return Object.keys(this.mounts).length > 0; };

  // drawn says whether anything shows the Table's sections: the drawer, the
  // phone's sheet, or a card on the players' screen.
  Table.prototype.drawn = function () { return this.open || this.sheet || this.hasMounts(); };

  Table.prototype.mountShowing = function (sec) {
    var el = this.mounts[sec];
    return !!el && !this.sheet && el.isConnected && el.getClientRects().length > 0;
  };

  // paintMount draws one card. On a phone the sheet holds these sections, so
  // a card left on screen points there instead of drawing them twice.
  Table.prototype.paintMount = function (sec) {
    var el = this.mounts[sec];
    if (!el) return;
    el.setAttribute('data-tt-mount', sec);
    el.classList.add('tt-mount');
    if (this.sheet) { el.innerHTML = '<p class="tt-empty">On a phone this is on the Table at the foot of the screen.</p>'; return; }
    el.innerHTML = this.sectionHTML(sec);
    if (sec === 'rolls') this.scrollLog();
    if (sec === 'dice') this.showChosenDie();
  };

  Table.prototype.paintMounts = function () {
    var self = this;
    Object.keys(this.mounts).forEach(function (s) { self.paintMount(s); });
  };

  // ---------- Opening, closing, leaves ----------

  Table.prototype.drawer = function () { return document.getElementById('tt-drawer'); };

  Table.prototype.openTable = function (sec) {
    var api = this.screen();
    if (api) { this.openScreen(api, sec); return; }
    if (this.embed) return;
    if (this.sheet) {
      if (sec) {
        var k = this.leaves.indexOf(sec);
        if (k < 0) { k = this.leaves.length - 1; this.leaves[k] = sec; this.saveLeaves(); }
        if (sec !== 'rolls') this.leafTo(sec);
      }
      this.setHeight(sec && sec !== 'rolls' ? 'full' : this.h === 'full' ? 'full' : 'lift');
      if (!this.loaded) this.load();
      if (!this.shownLoaded) this.loadShown();
      this.loadCuts();
      return;
    }
    if (sec) {
      var i = this.leaves.indexOf(sec);
      if (i < 0) { i = this.leaves.length - 1; this.leaves[i] = sec; this.saveLeaves(); }
      this.phoneLeaf = i;
    }
    var was = this.open;
    this.open = true;
    // The drawer lists what is waiting, so a notice hanging beside it goes.
    if (this.momOpen && !this.sheet) this.closeMoment(false);
    this.tab.setAttribute('aria-expanded', 'true');
    var d = this.drawer();
    if (!d) {
      d = document.createElement('div');
      d.id = 'tt-drawer';
      d.className = 'tt-drawer';
      d.setAttribute('role', 'region');
      d.setAttribute('aria-label', 'Table');
      this.header.appendChild(d);
    }
    d.innerHTML = this.drawerHTML();
    this.paintPause();
    if (!was && this.draft) { this.restoreForm(this.draft); this.draft = null; }
    if (!was && motion() !== 'off') {
      d.classList.add('tt-opening');
      d.addEventListener('animationend', function () { d.classList.remove('tt-opening'); }, { once: true });
    }
    if (!this.loaded) this.load();
    if (!this.shownLoaded) this.loadShown();
    this.loadCuts();
    this.scrollLog();
    this.seen();
    this.nlCheck();
  };

  // closeTable keeps a half-typed roll for next time, since a click off the
  // drawer closes it too. refocus is false for that click, so focus stays
  // where the person pressed.
  Table.prototype.closeTable = function (refocus) {
    if (!this.open) return;
    if (this.sheet) {
      // The sheet stays on the page, so a half-typed roll stays in its field.
      this.setHeight('rest');
      return;
    }
    var self = this, d = this.drawer();
    var keep = this.keepForm();
    this.draft = keep.fx || keep.mode ? { fx: keep.fx, mode: keep.mode } : null;
    var finish = function () {
      if (self.open) return;
      if (d) d.remove();
    };
    this.open = false;
    this.closeMenus();
    this.paintPause();
    this.tab.setAttribute('aria-expanded', 'false');
    if (d && motion() !== 'off') { d.classList.add('tt-closing'); setTimeout(finish, 120); } else finish();
    if (refocus !== false) this.tab.focus();
  };

  Table.prototype.saveLeaves = function () { store('leaves.' + this.key, this.leaves.join(',')); };

  // Picking a section another leaf shows swaps the two, so nothing shows twice.
  Table.prototype.setLeaf = function (i, sec) {
    var j = this.leaves.indexOf(sec);
    if (j === i) return;
    if (j >= 0) this.leaves[j] = this.leaves[i];
    this.leaves[i] = sec;
    this.saveLeaves();
    var keep = this.keepForm();
    var d = this.drawer();
    if (d) { d.innerHTML = this.drawerHTML(); this.paintPause(); }
    this.restoreForm(keep);
    $$('.tt-lbody', d).forEach(function (b) { if (motion() === 'full') b.classList.add('tt-settle'); });
    this.scrollLog();
    this.seen();
    this.nlCheck();
  };

  Table.prototype.renderSection = function (sec) {
    if (this.mounts[sec]) {
      var k = this.keepForm();
      this.paintMount(sec);
      this.restoreForm(k);
      if (!this.open) return;
    }
    var i = this.leaves.indexOf(sec), b = document.getElementById('tt-lb-' + i);
    if (i < 0 || !b) return;
    var keep = this.keepForm();
    b.innerHTML = this.sectionHTML(sec);
    this.restoreForm(keep);
    if (sec === 'dice') this.showChosenDie();
  };

  // The die grid scrolls inside itself, so the chosen die is brought into its view.
  Table.prototype.showChosenDie = function () {
    $$('.tt-dgrid').forEach(function (g) {
      var on = g.querySelector('[aria-checked="true"]');
      // A grid on a leaf that isn't showing has no size; it is placed when its leaf shows.
      if (!on || !g.clientHeight) return;
      var top = on.offsetTop - g.offsetTop, h = g.clientHeight;
      if (top < g.scrollTop || top + on.offsetHeight > g.scrollTop + h) g.scrollTop = Math.max(0, top - 1);
    });
  };

  // keepForm and restoreForm carry a half-typed roll across a redraw.
  Table.prototype.keepForm = function () {
    var fx = document.getElementById('tt-fx'), mode = document.getElementById('tt-mode'), a = document.activeElement;
    return { fx: fx ? fx.value : '', mode: mode ? mode.value : '', focus: a && a.id, fk: a && a.getAttribute ? a.getAttribute('data-tt-fk') : null };
  };
  Table.prototype.restoreForm = function (k) {
    var fx = document.getElementById('tt-fx'), mode = document.getElementById('tt-mode');
    if (fx) fx.value = k.fx || '';
    if (mode && k.mode && mode.querySelector('option[value="' + k.mode + '"]')) mode.value = k.mode;
    // A dice pick keeps its place under the keyboard after the section is redrawn.
    var back = k.fk && $$('[data-tt-fk]').filter(function (el) { return el.getAttribute('data-tt-fk') === k.fk; })[0];
    if (back) back.focus({ preventScroll: true });
    else if (k.focus === 'tt-fx' && fx) fx.focus();
    else if (this.nl && k.focus === 'tt-nl-in') this.nl.refocus('[data-nl-in]');
    else if (this.nl && k.focus === 'tt-nl-edit') this.nl.refocus('[data-nl-edit-in]');
    else if (this.nl && k.focus === 'tt-nl-aud') this.nl.refocus('[data-nl-aud]');
  };

  // Only the log is redrawn when a roll lands, so the roller keeps its text.
  Table.prototype.refreshLog = function (keepScroll) {
    var log = document.getElementById('tt-log');
    if (!log) return;
    var top = log.scrollTop, height = log.scrollHeight;
    var tmp = document.createElement('div');
    tmp.innerHTML = this.logHTML();
    log.replaceWith(tmp.firstChild);
    log = document.getElementById('tt-log');
    if (keepScroll) log.scrollTop = top + (log.scrollHeight - height);
    else log.scrollTop = log.scrollHeight;
  };

  Table.prototype.scrollLog = function () { var log = document.getElementById('tt-log'); if (log) log.scrollTop = log.scrollHeight; };

  Table.prototype.logVisible = function () {
    if (this.mounts.rolls && !this.sheet) return this.mountShowing('rolls');
    if (!this.open) return false;
    var i = this.leaves.indexOf('rolls');
    if (i < 0) return false;
    if (this.sheet) return this.h === 'full' && this.phoneLeaf === i;
    return W.matchMedia('(min-width: 761px)').matches || this.phoneLeaf === i;
  };

  // The Table's count has two sources: rolls this browser has not seen, and
  // the moments the server says are waiting on a Director. Looking at the roll
  // log clears only the first.
  Table.prototype.total = function () { return this.unseen + this.moments.count; };

  Table.prototype.paintCount = function (grow) {
    var c = this.count, n = this.total();
    c.hidden = !n;
    c.textContent = n > 99 ? '99+' : String(n);
    if (grow && n) {
      c.classList.remove('hdr-n-grow');
      void c.offsetWidth;
      c.classList.add('hdr-n-grow');
    }
    this.refreshGrab(false);
  };

  Table.prototype.seen = function () {
    if (!this.logVisible()) return;
    this.unseen = 0;
    this.paintCount(false);
  };

  Table.prototype.bump = function () {
    if (this.logVisible()) return;
    this.unseen++;
    this.paintCount(true);
  };

  Table.prototype.closeMenus = function () {
    $$('.tt-lmenu').forEach(function (m) { m.hidden = true; });
    $$('.tt-lpick').forEach(function (p) { p.setAttribute('aria-expanded', 'false'); });
  };

  // ---------- Dice and the notice ----------

  Table.prototype.tray = function () {
    var t = document.getElementById('tt-tray');
    if (!t) {
      t = document.createElement('div');
      t.id = 'tt-tray';
      t.className = 'tt-tray';
      t.setAttribute('aria-hidden', 'true');
      document.body.appendChild(t);
    }
    return t;
  };

  // throwDice draws the roll's dice the way this person picked, and resolves
  // once they land, with where they rest ([{ x, y }] in window pixels, or none
  // when that isn't known). A hidden roll throws nothing.
  Table.prototype.throwDice = function (r, tray, stay) {
    var look = this.myLook(), dice = r.dice || [];
    if (r.hidden || look === 'none' || !dice.length) return Promise.resolve();
    // A roll made from the Dice tray card is thrown in that card's tray, not across the page as well.
    if (C.diceTray && C.diceTray.owns && C.diceTray.owns(r)) return Promise.resolve();
    var rune = look === 'rune' && C.dice && typeof C.dice.roll === 'function' &&
      dice.every(function (d) { return RUNE_SIDES[d.sides]; });
    // Rune dice are thrown full screen whether or not a preview tray was offered: the tray is for
    // quick 2D. Every roll wears the dice the server settled for its roller (rollDice.forRoll).
    if (rune) {
      // The server decides which dice crit under the campaign's game system. With animations off
      // every die says 'none', which dice.js treats as a die's own word, so nothing plays, and the
      // table says crits: false, which also stops a d10's small show on a 10 or a 1.
      var crits = this.crits, rest = [], table = Object.assign({}, this.diceFor(r));
      if (!crits) table.crits = false;
      return C.dice.roll([{ label: r.label || r.formula, dice: dice.map(function (d) {
        return { sides: d.sides, value: d.value, crit: crits && (d.crit === 'succ' || d.crit === 'fail') ? d.crit : 'none' };
      }) }], {
        table: table,
        describe: function () { return ''; },
        onSettle: function (points) { rest = points || []; }
      }).then(function () { return rest; }, function () { return rest; });
    }
    return C.tableDice.throwInto(tray || this.tray(), dice, { fromLeft: !!r.mine, flash: this.crits, stay: stay });
  };

  Table.prototype.play = function (r) {
    var self = this, sum = this.sumFor(r);
    // Foundry already threw its own rolls; its window doesn't throw them again.
    if (this.embed && r.origin === 'foundry') { if (this.drawn()) this.refreshLog(); return; }
    // While the sum shows, the quick dice it stands beside stay down with it.
    this.throwDice(r, null, sum ? sum.span : 0).then(function (rest) {
      if (!self.alive) return;
      // The switch may have gone off while the dice were in the air.
      var wait = sum && self.sums ? self.reveal(sum, rest) : 0;
      if (self.drawn()) self.refreshLog();
      if (self.sheet) {
        // The sheet never lifts for a roll: the resting line changes.
        if (!self.logVisible()) self.bump();
        self.refreshGrab(true);
        if (self.logVisible()) {
          var row = $('#tt-log li[data-id="' + (W.CSS && CSS.escape ? CSS.escape(r.id) : r.id) + '"]');
          if (row) row.classList.add('tt-fresh');
        }
        return;
      }
      if (self.logVisible()) {
        var li = $('#tt-log li[data-id="' + (W.CSS && CSS.escape ? CSS.escape(r.id) : r.id) + '"]');
        if (li) li.classList.add('tt-fresh');
      } else if (!self.embed) {
        // A frame has no top bar for the island; the Dice tray shows the roll.
        self.notice(r, wait);
      }
    });
  };

  Table.prototype.clip = function () {
    var c = $('.tt-isl-clip', this.header);
    if (!c) {
      c = document.createElement('div');
      c.className = 'tt-isl-clip';
      this.header.appendChild(c);
    }
    // The empty part of the bar, left of Search, where every notice from the
    // table shows; just under the bar while it has too little room.
    var bar = this.header.getBoundingClientRect(), gap = C.barGap && C.barGap();
    var room = !!gap && gap.right - gap.left > 220;
    c.classList.toggle('tt-under', !room);
    c.style.right = (room ? Math.max(0, bar.right - gap.right) : 0) + 'px';
    return c;
  };

  Table.prototype.say = function (text) {
    var live = document.getElementById('tt-live');
    if (!live) {
      live = document.createElement('p');
      live.id = 'tt-live';
      live.className = 'tt-sr';
      live.setAttribute('aria-live', 'polite');
      document.body.appendChild(live);
    }
    live.textContent = text;
  };

  // ---------- The sum beside the dice ----------
  // When a power roll's dice land, the bonuses slide in beside them one at a
  // time, the total counts up and a tier bar fills to the tier hit. It is
  // decoration: aria-hidden, never focused, no pointer events, and it leaves
  // by itself; the live region and the island say the result.

  // sumFor: the roll's breakdown when its sum shows for this person, else null.
  // Not for dice thrown in the Dice tray card, which draws its own rolls.
  Table.prototype.sumFor = function (r) {
    if (!this.sums || !this.power || !C.powerRoll || r.hidden || this.myLook() === 'none' || motion() === 'off') return null;
    if (C.diceTray && C.diceTray.owns && C.diceTray.owns(r)) return null;
    var b = C.powerRoll.breakdown(r, this.power);
    if (b) b.span = this.sumSteps(b).leave;
    return b;
  };

  // sumSteps: when each part of the sum shows, in ms after the dice land,
  // scaled by the owner's Motion speed. Calm shows the end at once.
  Table.prototype.sumSteps = function (b) {
    var k = (C.motionMs ? C.motionMs('--dur-standard', 200) : 200) / 200 || 1;
    var calm = motion() === 'calm', first = 350 * k, each = 620 * k;
    var bar = calm ? 0 : first + b.parts.length * each;
    var done = calm ? 0 : bar + 900 * k;
    return { k: k, calm: calm, first: first, each: each, bar: bar, done: done, leave: done + REVEAL_STAY };
  };

  // reveal builds the sum beside the dice that rest at `rest` and returns how
  // long the island waits for it.
  Table.prototype.reveal = function (b, rest) {
    this.unreveal();
    var P = C.powerRoll, self = this, st = this.sumSteps(b), calm = st.calm;
    var sc = P.scale(b, this.power), near = P.nearMiss(b, this.power), notes = [];
    if (b.top) notes.push('Natural ' + b.natural + ': always tier 3');
    else if (b.moved) notes.push((b.net > 0 ? 'Double edge' : 'Double bane') + ': ' + (b.moved > 0 ? 'up' : 'down') + ' a tier');
    if (near) notes.push(near.short + ' short of tier ' + near.tier);
    var el = document.createElement('div');
    el.className = 'tt-rv' + (calm ? ' tt-bar tt-notes' : '');
    el.setAttribute('aria-hidden', 'true');
    el.innerHTML = '<div class="tt-rv-head"><span class="tt-rv-tot">' + num(calm ? b.total : b.natural) + '</span><span class="tt-rv-slot"></span></div>' +
      '<p class="tt-rv-sum">' + esc(P.sumWords(b, calm ? null : 0)) + '</p>' +
      '<div class="tt-rv-bar"><div class="tt-rv-bands">' + sc.bands.map(function (x) {
        return '<span class="tt-rv-band' + (calm && x.tier === b.tier ? ' tt-on' : '') + '" data-tier="' + x.tier + '" style="flex:' + x.share.toFixed(4) + ' 1 0"><span>' + esc(x.label) + '</span></span>';
      }).join('') + '</div><div class="tt-rv-run"><i class="tt-rv-mk"></i></div></div>' +
      notes.map(function (n) { return '<p class="tt-rv-note">' + esc(n) + '</p>'; }).join('');
    document.body.appendChild(el);
    this.placeSum(el, rest);
    var me = { el: el, timers: [] };
    this.sum = me;
    var at = function (ms, fn) { me.timers.push(setTimeout(function () { if (self.sum === me) fn(); }, ms)); };
    var tot = $('.tt-rv-tot', el), slot = $('.tt-rv-slot', el), line = $('.tt-rv-sum', el), run = $('.tt-rv-run', el);
    var mark = function () { run.style.transform = 'translateX(' + (sc.at * 100).toFixed(2) + '%)'; };
    if (calm) mark();
    requestAnimationFrame(function () { el.classList.add('tt-in'); });
    if (!calm) {
      var running = b.natural;
      b.parts.forEach(function (p, i) {
        var from = running, to = running + p.value, t = st.first + i * st.each;
        running = to;
        var chip;
        at(t, function () {
          chip = document.createElement('span');
          chip.className = 'tt-rv-chip';
          chip.textContent = P.partWord(p);
          slot.appendChild(chip);
          requestAnimationFrame(function () { chip.classList.add('tt-in'); });
        });
        at(t + 380 * st.k, function () {
          chip.classList.add('tt-gone');
          countUp(tot, from, to, 240 * st.k);
          line.textContent = P.sumWords(b, i + 1);
        });
      });
      at(st.bar, function () { el.classList.add('tt-bar'); });
      at(st.bar + 100 * st.k, mark);
      at(st.bar + 600 * st.k, function () {
        var lit = $('.tt-rv-band[data-tier="' + b.tier + '"]', el);
        if (lit) lit.classList.add('tt-on');
      });
      at(st.bar + 800 * st.k, function () { el.classList.add('tt-notes'); });
    }
    at(st.leave, function () { el.classList.add('tt-leave'); });
    at(st.leave + 240, function () { self.unreveal(); });
    return st.done;
  };

  // countUp steps a number from one whole value to the next, a frame at a time.
  function countUp(el, from, to, ms) {
    if (from === to) { el.textContent = String(to); return; }
    var t0 = 0;
    (function step(ts) {
      if (!t0) t0 = ts || 1;
      var p = Math.min(1, ((ts || t0) - t0) / Math.max(1, ms));
      el.textContent = String(Math.round(from + (to - from) * p));
      if (p < 1) requestAnimationFrame(step);
    })();
  }

  // placeSum puts the sum beside the dice, with its total level with them; with
  // no room to the right it goes under them. Where the dice rest isn't known
  // (no 3D on this device), it stands where the quick dice land.
  Table.prototype.placeSum = function (el, rest) {
    var pts = (rest || []).filter(function (p) { return p && isFinite(p.x) && isFinite(p.y); });
    var x0, x1, y = 0;
    if (pts.length) {
      x0 = Infinity; x1 = -Infinity;
      pts.forEach(function (p) { x0 = Math.min(x0, p.x); x1 = Math.max(x1, p.x); y += p.y; });
      y /= pts.length;
    } else {
      var t = this.tray().getBoundingClientRect();
      x0 = x1 = t.left + t.width / 2;
      y = t.top + t.height * 0.42;
    }
    var vw = W.innerWidth, vh = W.innerHeight, w = el.offsetWidth, h = el.offsetHeight;
    var left = x1 + 60, top = y - 42;
    if (left + w > vw - 12) { left = (x0 + x1) / 2 - w / 2; top = y + 60; }
    el.style.left = Math.round(Math.max(12, Math.min(left, vw - w - 12))) + 'px';
    el.style.top = Math.round(Math.max(64, Math.min(top, vh - h - 12))) + 'px';
  };

  Table.prototype.unreveal = function () {
    var me = this.sum;
    if (!me) return;
    this.sum = null;
    me.timers.forEach(clearTimeout);
    me.el.remove();
  };

  // notice slides the island out from behind the Table tab, waits, and slides
  // it back in. While a roll's details are open, new rolls wait their turn.
  // wait holds the island back while the sum beside the dice builds; the live
  // region says the result at once, and a later notice takes the turn.
  Table.prototype.notice = function (r, wait) {
    if (r.shown) { this.noticeShown(r); return; }
    var who = r.hidden ? 'You rolled blind' : this.who(r) + (r.origin === 'foundry' ? ' in Foundry' : '');
    var num = this.figure(r);
    var what = (r.label || r.formula) + (!r.hidden && r.outcome ? ' · ' + r.outcome : '');
    var self = this;
    clearTimeout(this.noticeWait);
    this.say(who + ', ' + what + ': ' + (r.hidden ? 'sent to the ' + this.gm : num));
    // A notice held behind the sum is dropped if the log opened meanwhile, as one landing then would be.
    if (wait > 0) { this.noticeWait = setTimeout(function () { if (self.alive && !self.logVisible()) self.hang(r, who, what, num); }, wait); return; }
    this.hang(r, who, what, num);
  };

  Table.prototype.hang = function (r, who, what, num) {
    if ((this.isl && this.isl.expanded) || (C.arriving && C.arriving())) { this.queue.push(r); return; }
    this.retire(this.isl, true);
    var self = this, c = this.clip(), b = document.createElement('button');
    b.type = 'button';
    b.className = 'tt-island' + (this.modeChip(r) ? ' tt-dm' : '');
    b.setAttribute('aria-expanded', 'false');
    b.setAttribute('aria-label', who + ', ' + what + ', ' + num + '. Show the details');
    var first = (r.dice && r.dice[0]) ? r.dice[0].sides : 20;
    b.innerHTML = '<span class="tt-mini tt-mini-l" aria-hidden="true">' + C.tableDice.svg(first) + '</span><span class="tt-who2">' + esc(who) + '</span>' +
      '<span class="tt-what2">' + esc(what) + '</span><span class="tt-num">' + esc(num) + '</span>' + CHEV;
    c.appendChild(b);
    var me = { el: b, r: r, timer: 0, expanded: false };
    this.isl = me;
    requestAnimationFrame(function () { requestAnimationFrame(function () { b.classList.add('tt-in'); }); });
    me.timer = setTimeout(function () { if (!me.expanded) self.retire(me); }, ISLAND_STAY);
    b.addEventListener('click', function () { if (me.expanded) self.collapse(me); else self.expand(me); });
  };

  // noticeShown is the island for something the director showed. It stays
  // out twice as long as a roll, since there is something to open.
  Table.prototype.noticeShown = function (it) {
    // Something shown takes the turn from a roll notice still held behind its sum.
    clearTimeout(this.noticeWait);
    var who = 'The ' + this.gm + ' shows' + (it.to ? ' you' : '');
    var what = this.shownWhat(it);
    this.say(who + ': ' + what);
    if ((this.isl && this.isl.expanded) || (C.arriving && C.arriving())) { this.queue.push(it); return; }
    this.retire(this.isl, true);
    var self = this, c = this.clip(), b = document.createElement('button');
    b.type = 'button';
    b.className = 'tt-island tt-shown-isl';
    b.setAttribute('aria-expanded', 'false');
    b.setAttribute('aria-label', who + ': ' + what + '. Show it');
    b.innerHTML = '<span class="tt-who2">' + esc(who) + '</span><span class="tt-what2">' + esc(what) + '</span>' + CHEV;
    c.appendChild(b);
    var me = { el: b, r: it, timer: 0, expanded: false };
    this.isl = me;
    requestAnimationFrame(function () { requestAnimationFrame(function () { b.classList.add('tt-in'); }); });
    me.timer = setTimeout(function () { if (!me.expanded) self.retire(me); }, ISLAND_STAY * 2);
    b.addEventListener('click', function () { if (me.expanded) self.collapse(me); else self.expand(me); });
  };

  Table.prototype.retire = function (me, instant) {
    if (!me) return;
    var self = this;
    clearTimeout(me.timer);
    if (me === this.isl) this.isl = null;
    var b = me.el;
    if (!instant && me.r.shown && me.r.entityId) this.kept();
    if (instant || motion() === 'off') { b.remove(); this.bump(); return; }
    b.classList.remove('tt-in');
    b.classList.add('tt-out');
    setTimeout(function () { b.remove(); self.bump(); self.next(); }, 200);
  };

  Table.prototype.next = function () {
    if (this.queue.length && !this.isl) this.notice(this.queue.shift());
  };

  Table.prototype.expand = function (me) {
    clearTimeout(me.timer);
    me.expanded = true;
    me.el.setAttribute('aria-expanded', 'true');
    var d = document.createElement('div'), a = me.el.getBoundingClientRect();
    d.className = 'tt-isl-detail' + (motion() === 'off' ? '' : ' tt-opening');
    d.id = 'tt-isl-detail';
    d.setAttribute('role', 'region');
    d.setAttribute('aria-label', 'Roll details');
    d.style.right = Math.max(10, W.innerWidth - a.right) + 'px';
    if (me.el.parentNode.classList.contains('tt-under')) d.style.top = Math.round(a.bottom + 6) + 'px';
    var r = me.r;
    if (r.shown && r.entityId) {
      d.setAttribute('aria-label', 'What was shown');
      d.classList.add('tt-glimpse');
      d.innerHTML = this.pageCard(r);
      document.body.appendChild(d);
      me.detail = d;
      // Tapped before the answer came: the card fills in when it does.
      if (!r.glimpse) {
        var self = this;
        this.glimpse(r).then(function (g) { if (g && me.detail === d && me.expanded) d.innerHTML = self.pageCard(r); });
      }
      return;
    }
    if (r.shown) {
      d.setAttribute('aria-label', 'What was shown');
      d.innerHTML = '<div class="tt-dhd"><b>' + esc(this.shownWhat(r)) + '</b></div>' + this.shownBody(r) +
        '<div class="tt-foot"><button type="button" class="tt-quiet" data-tt-totonight>See tonight’s list</button><button type="button" class="tt-quiet" data-tt-iclose>Done</button></div>';
      document.body.appendChild(d);
      me.detail = d;
      return;
    }
    d.innerHTML = '<div class="tt-dhd"><b>' + esc(r.label || r.formula) + '</b><span class="tt-bignum">' + esc(this.figure(r)) + '</span></div>' + this.detailHTML(r) +
      '<div class="tt-foot"><button type="button" class="tt-quiet" data-tt-tolog>Open in the roll log</button><button type="button" class="tt-quiet" data-tt-iclose>Done</button></div>';
    document.body.appendChild(d);
    me.detail = d;
  };

  Table.prototype.collapse = function (me) {
    var self = this, d = me.detail;
    me.expanded = false;
    me.el.setAttribute('aria-expanded', 'false');
    if (d) {
      d.classList.remove('tt-opening');
      d.classList.add('tt-closing');
      setTimeout(function () { d.remove(); }, motion() === 'off' ? 0 : 120);
    }
    // A page's slip has said its piece once its card is closed.
    me.timer = setTimeout(function () { self.retire(me); }, me.r.shown && me.r.entityId ? 120 : 900);
  };


  // ---------- A card's moment: what is waiting on a Director ----------

  // askMoments asks again soon, so a burst of messages is one request.
  Table.prototype.askMoments = function () {
    var self = this;
    clearTimeout(this.momTimer);
    this.momTimer = setTimeout(function () { if (self.alive) self.loadMoments(); }, 80);
  };

  Table.prototype.momentURL = function (tail) {
    return '/campaigns/' + encodeURIComponent(this.campaignId) + '/decks/moments' + tail;
  };

  // fetchMoments gets the Director's notice fragment: the open moments and the
  // one shown. Only a Director's Table ever calls it; the server answers anyone
  // else with a 404 and nothing.
  Table.prototype.fetchMoments = function (at) {
    return C.apiFetch(this.momentURL('/panel' + (at ? '?at=' + encodeURIComponent(at) : '')), { headers: { 'HX-Request': 'true', 'Accept': 'text/html' } }).then(function (res) {
      if (!res.ok) throw new Error('status ' + res.status);
      return res.text();
    });
  };

  Table.prototype.parseMoments = function (html) {
    var doc = new DOMParser().parseFromString('<div>' + html + '</div>', 'text/html');
    var rows = $$('[data-dkm-index] li', doc).map(function (li) {
      return { id: li.getAttribute('data-id'), slide: li.getAttribute('data-slide') === 'true', deck: li.getAttribute('data-deck') || '', reading: li.getAttribute('data-reading') || '' };
    });
    var root = $('[data-dkm]', doc);
    return { rows: rows, at: root ? root.getAttribute('data-at') : '' };
  };

  Table.prototype.loadMoments = function () {
    if (!this.momentsOn || !this.alive) return Promise.resolve();
    var self = this, seq = ++this.momSeq;
    return this.fetchMoments(this.momOpen).then(function (html) {
      if (seq !== self.momSeq || !self.alive) return;
      self.receiveMoments(html);
    }).catch(function () { /* the count stays as it was */ });
  };

  // receiveMoments takes the server's list: it sets the count, redraws "Waiting
  // on you", keeps an open notice current (or closes it when its moment went
  // away) and slides in one that is new and not quiet.
  Table.prototype.receiveMoments = function (html) {
    var got = this.parseMoments(html), first = this.momKnown === null;
    var known = this.momKnown || {};
    var fresh = got.rows.filter(function (r) { return !known[r.id]; });
    this.momKnown = {};
    var self = this;
    got.rows.forEach(function (r) { self.momKnown[r.id] = true; });
    this.moments = { count: got.rows.length, rows: got.rows };
    this.paintCount(!first && fresh.length > 0);
    this.paintWait();
    if (this.momOpen) {
      var still = got.rows.some(function (r) { return r.id === self.momOpen; });
      if (still && got.at === this.momOpen) this.paintMoment(html);
      else if (still) this.loadMomentAt(this.momOpen);
      else this.closeMoment(false);
      return;
    }
    // A moment that was already waiting when the page opened is in the count;
    // only one that comes while the page is open slides in.
    var slide = first ? [] : fresh.filter(function (r) { return r.slide; });
    if (slide.length) this.openMoment(slide[0].id, { slide: true, deck: slide[0].deck });
  };

  // ---------- Table limits and the pause ----------

  var HAND = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 11V6a2 2 0 0 0-4 0"/><path d="M14 10V4a2 2 0 0 0-4 0v2"/><path d="M10 10.5V6a2 2 0 0 0-4 0v8"/><path d="M18 8a2 2 0 1 1 4 0v6a8 8 0 0 1-8 8h-2c-2.8 0-4.5-.86-5.99-2.34l-3.6-3.6a2 2 0 0 1 2.83-2.82L7 15"/></svg>';

  Table.prototype.limitsURL = function () { return '/campaigns/' + encodeURIComponent(this.campaignId) + '/table-limits'; };
  Table.prototype.pauseURL = function () { return '/campaigns/' + encodeURIComponent(this.campaignId) + '/table-pause'; };

  // limitsHTML is the roller's last row. A Director has no hand: the pause is
  // asked of them.
  Table.prototype.limitsHTML = function () {
    if (!this.limits) return '';
    if (this.director) return '<div class="tt-foot tt-limits" data-tt-limits><a class="tt-quiet" href="' + this.limitsURL() + '">The table’s limits</a></div>';
    return '<div data-tt-limits>' + this.limitsInner() + '</div>';
  };
  Table.prototype.limitsInner = function () {
    var a = this.asked;
    return '<p class="tt-asked' + (a && a.bad ? ' tt-err' : '') + '" role="status"' + (a ? '' : ' hidden') + '>' + (a ? esc(a.text) : '') + '</p>' +
      '<div class="tt-foot tt-limits"><a class="tt-quiet" href="' + this.limitsURL() + '">Your table limits</a>' +
      '<button type="button" class="tt-handask" data-tt-ask title="Tell the ' + esc(this.gm) + ' without your name">' + HAND + 'Pause or skip</button></div>';
  };
  // The words change in place, so the pressed hand keeps its focus.
  Table.prototype.paintAsked = function () {
    var a = this.asked;
    $$('[data-tt-limits]').forEach(function (box) {
      var p = $('.tt-asked', box);
      if (!p) return;
      p.textContent = a ? a.text : '';
      p.hidden = !a;
      p.classList.toggle('tt-err', !!(a && a.bad));
    });
  };

  // askPause sends nothing but the press. The server passes on that someone
  // asked, never who.
  Table.prototype.askPause = function () {
    var self = this, out = 'That did not go through. Say “pause” out loud, or try again.';
    if (this.asking) return;
    this.asking = true;
    C.apiFetch(this.pauseURL(), { method: 'POST' }).then(function (res) {
      return res.json().catch(function () { return {}; }).then(function (d) {
        if (res.ok) {
          self.asked = { text: 'Asked. The ' + self.gm + '’s Chronicle shows it now, ' +
            (d.onlyPlayer ? 'but with no other players they’ll know it’s you.' : 'without your name.') + ' If play doesn’t stop, they may not have it open.' };
          return;
        }
        self.asked = { text: (res.status === 403 || res.status === 429) && d.message ? d.message : out, bad: true };
      });
    }).catch(function () { self.asked = { text: out, bad: true }; }).then(function () {
      self.asking = false;
      if (self.alive) self.paintAsked();
    });
  };

  Table.prototype.loadPause = function () {
    var self = this, seq = ++this.pauseSeq;
    C.apiFetch(this.pauseURL()).then(function (res) { return res.ok ? res.json() : null; }).then(function (d) {
      if (!d || !self.alive || seq !== self.pauseSeq) return;
      self.setPause(!!d.waiting);
    }).catch(function () { /* the next message or reconnect asks again */ });
  };

  Table.prototype.setPause = function (on) {
    if (on === this.pauseOn) return;
    this.pauseOn = on;
    this.pauseErr = '';
    if (on) {
      this.say('Someone asked to pause or skip this scene.');
      if (this.sheet && this.h === 'rest') this.setHeight('lift');
    }
    this.paintPause(true);
    if (this.sheet) this.refreshGrab();
  };

  Table.prototype.pauseInner = function () {
    return '<h3>' + HAND + '<span>Someone asked to pause or skip this scene.</span></h3>' +
      '<p>No name is kept, and nobody else was told.</p>' +
      '<p class="tt-err" role="alert"' + (this.pauseErr ? '' : ' hidden') + '>' + esc(this.pauseErr) + '</p>' +
      '<div class="tt-foot"><a class="tt-quiet" href="' + this.limitsURL() + '">The table’s limits</a><button type="button" class="tt-go" data-tt-gotit>Got it</button></div>';
  };

  // paintPause puts the notice where it is seen: hanging from the Table tab, or
  // inside the open drawer or the phone's sheet. It stays until Got it, takes
  // no focus and no click off it closes it.
  Table.prototype.paintPause = function (fresh) {
    var box = document.getElementById('tt-pause'), inside = this.sheet || this.open;
    if (!this.pauseOn) { if (box) box.remove(); return; }
    if (box && box.parentNode === document.body && !inside && !fresh) return;
    if (box) box.remove();
    box = document.createElement('div');
    box.id = 'tt-pause';
    box.className = 'tt-pause' + (inside ? ' tt-pause-in' : '');
    box.setAttribute('role', 'region');
    box.setAttribute('aria-label', 'Someone asked to pause');
    box.innerHTML = this.pauseInner();
    if (this.sheet) {
      var body = $('.tt-sheetbody', this.ensureSheet());
      body.insertBefore(box, body.firstChild);
    } else if (this.open) {
      $('.tt-dhead', this.drawer()).insertAdjacentElement('afterend', box);
    } else {
      // One notice hangs from the tab at a time. A card's moment stays counted.
      if (this.momOpen) this.closeMoment(false);
      document.body.appendChild(box);
      this.placeMoment(box);
      if (fresh && motion() !== 'off') box.classList.add('tt-opening');
    }
  };

  Table.prototype.settlePause = function (btn) {
    // Read before the button is off: a disabled button gives up its focus.
    var self = this, held = btn === document.activeElement;
    btn.disabled = true;
    C.apiFetch(this.pauseURL(), { method: 'DELETE' }).then(function (res) {
      if (!res.ok) throw new Error('status ' + res.status);
      self.pauseSeq++;
      self.setPause(false);
      var back = self.sheet ? $('[data-tt-grab]') : self.tab;
      if (held && back) back.focus();
    }).catch(function () {
      self.pauseErr = 'That did not go through. Try again.';
      self.paintPause(false);
      var box = document.getElementById('tt-pause'), p = box && $('.tt-err', box);
      if (p) { p.textContent = self.pauseErr; p.hidden = false; $('.tt-go', box).disabled = false; if (held) $('.tt-go', box).focus(); }
    });
  };

  Table.prototype.wireLimits = function () {
    var self = this;
    this.on(document, 'click', function (ev) {
      var b = ev.target.closest && ev.target.closest('[data-tt-ask], [data-tt-gotit]');
      if (!b) return;
      if (b.hasAttribute('data-tt-ask')) self.askPause(); else self.settlePause(b);
    });
    this.on(W, 'resize', function () { var box = document.getElementById('tt-pause'); if (box && box.parentNode === document.body) self.placeMoment(box); });
  };

  Table.prototype.waitHTML = function () {
    if (!this.momentsOn || !this.moments.rows.length) return '';
    return '<div class="tt-wait" data-tt-wait><h3>Waiting on you</h3><ul>' + this.moments.rows.map(function (r) {
      return '<li><button type="button" class="tt-waitrow" data-tt-moment="' + esc(r.id) + '"><b>' + esc(r.deck) + '</b><span>' + esc(r.reading) + '</span></button></li>';
    }).join('') + '</ul></div>';
  };

  Table.prototype.paintWait = function () {
    var d = this.drawer();
    if (!d) return;
    var old = $('[data-tt-wait]', d), html = this.waitHTML();
    if (!html) { if (old) old.remove(); return; }
    if (old) { old.outerHTML = html; return; }
    var head = $('.tt-dhead', d);
    if (head) head.insertAdjacentHTML('afterend', html);
  };

  Table.prototype.sheetMomentHTML = function () {
    if (!this.momentsOn || !this.momOpen) return '';
    return '<div class="tt-moment tt-moment-sheet" id="tt-moment" role="region" aria-label="A card’s moment">' + this.momHTML + '</div>';
  };

  // momentBox is the notice's surface: under the Table tab on a wide screen, the
  // top of the sheet on a phone.
  Table.prototype.momentBox = function () {
    var box = document.getElementById('tt-moment');
    if (box) return box;
    box = document.createElement('div');
    box.id = 'tt-moment';
    box.setAttribute('role', 'region');
    box.setAttribute('aria-label', 'A card’s moment');
    if (this.sheet) {
      box.className = 'tt-moment tt-moment-sheet';
      var body = $('.tt-sheetbody', this.ensureSheet());
      body.insertBefore(box, body.firstChild);
    } else {
      box.className = 'tt-moment';
      document.body.appendChild(box);
    }
    return box;
  };

  Table.prototype.placeMoment = function (box) {
    if (this.sheet) return;
    var r = this.tab.getBoundingClientRect();
    box.style.right = Math.max(10, W.innerWidth - r.right) + 'px';
    // An ask to pause keeps the place at the tab; a card's moment hangs below it.
    var ask = box.id === 'tt-moment' && document.getElementById('tt-pause');
    if (box.id === 'tt-moment') box.style.top = ask && ask.parentNode === document.body ? ask.getBoundingClientRect().bottom + 8 + 'px' : '';
  };

  Table.prototype.paintMoment = function (html) {
    this.momHTML = html;
    var box = this.momentBox();
    box.innerHTML = html;
    this.placeMoment(box);
    if (C.mountWidgets) C.mountWidgets(box);
  };

  // openMoment shows one waiting moment. A slide-in comes by itself, so it
  // takes no focus and is said once in the live region; one the Director opened
  // (from "Waiting on you") puts focus on the notice's heading.
  Table.prototype.openMoment = function (id, opt) {
    opt = opt || {};
    var self = this, was = this.momOpen;
    return this.fetchMoments(id).then(function (html) {
      if (!self.alive) return;
      var got = self.parseMoments(html);
      if (got.at !== id) return;
      if (opt.slide) self.say('A card’s moment has come in ' + (opt.deck || 'a deck') + '.');
      // The open drawer already lists it, and a notice hung beside the drawer covers that list.
      if (self.open && !self.sheet) { if (opt.slide) return; self.closeTable(false); }
      // Nor does it slide over someone's ask to pause. It stays counted.
      if (self.pauseOn && opt.slide) return;
      self.momOpen = id;
      if (self.sheet && self.h === 'rest') self.setHeight('lift');
      self.paintMoment(html);
      var box = document.getElementById('tt-moment');
      if (!was && box && motion() !== 'off' && !self.sheet) {
        box.classList.add('tt-opening');
        box.addEventListener('animationend', function () { box.classList.remove('tt-opening'); }, { once: true });
      }
      if (!opt.slide) self.focusMoment();
    }).catch(function () { /* nothing to show */ });
  };

  Table.prototype.focusMoment = function () {
    var h = document.getElementById('dkm-h');
    if (h) h.focus({ preventScroll: true });
  };

  // loadMomentAt redraws the notice at one moment, after an answer or a step.
  // It is the newest word on what is waiting, so a list asked for earlier and
  // answered later is dropped; an answer that leaves nothing waiting hands
  // focus back to the Table tab, since the button that held it is gone.
  Table.prototype.loadMomentAt = function (id, then) {
    var self = this, seq = ++this.momSeq;
    return this.fetchMoments(id).then(function (html) {
      if (seq !== self.momSeq || !self.alive || !self.momOpen) return;
      var got = self.parseMoments(html);
      self.momKnown = {};
      got.rows.forEach(function (r) { self.momKnown[r.id] = true; });
      self.moments = { count: got.rows.length, rows: got.rows };
      self.paintCount(false);
      self.paintWait();
      if (!got.rows.length) {
        self.closeMoment(false);
        var back = then && (self.sheet ? $('[data-tt-grab]') : self.tab);
        if (back) back.focus();
        return;
      }
      self.momOpen = got.at;
      self.paintMoment(html);
      if (then) then();
    }).catch(function () { /* the notice stays as it was */ });
  };

  // closeMoment puts the notice away. The count stays: the moment is still
  // waiting. Focus goes to the Table tab only if it was inside the notice.
  Table.prototype.closeMoment = function (refocus) {
    var box = document.getElementById('tt-moment');
    if (!this.momOpen && !box) return;
    var inside = box && box.contains(document.activeElement);
    this.momOpen = '';
    this.momHTML = '';
    var finish = function () { if (box && box.parentNode && !box.hasAttribute('data-keep')) box.remove(); };
    if (box && motion() !== 'off' && !this.sheet) { box.classList.remove('tt-opening'); box.classList.add('tt-closing'); setTimeout(finish, 120); } else finish();
    if (inside && refocus !== false) { var t = this.sheet ? $('[data-tt-grab]') : this.tab; if (t) t.focus(); }
  };

  Table.prototype.momentSay = function (msg) {
    var box = document.getElementById('tt-moment'), line = box && $('[data-dkm-msg]', box);
    if (!line) return;
    line.textContent = msg || '';
    line.hidden = !msg;
  };

  // answerMoment sends one answer and redraws the notice from the server's
  // reply: the next waiting moment, or nothing. A 409 (someone else answered, or
  // the card has gone) is said in a line and the notice redraws.
  Table.prototype.answerMoment = function (btn) {
    var self = this, box = document.getElementById('tt-moment');
    var panel = box && $('[data-dkm-panel]', box);
    if (!panel || btn.disabled) return;
    var id = panel.getAttribute('data-moment'), act = btn.getAttribute('data-dkm-act');
    var label = btn.textContent;
    $$('button', panel).forEach(function (b) { b.disabled = true; });
    btn.setAttribute('aria-busy', 'true');
    btn.setAttribute('data-working', '');
    if (btn.getAttribute('data-working-label')) btn.textContent = btn.getAttribute('data-working-label');
    this.momentSay('');
    C.apiFetch(this.momentURL('/' + encodeURIComponent(id) + '/' + act), { method: 'POST', body: {} }).then(function (res) {
      return res.json().catch(function () { return {}; }).then(function (data) { return { ok: res.ok, status: res.status, data: data }; });
    }).then(function (out) {
      if (!self.alive) return;
      if (!out.ok) {
        var said = (out.data && out.data.message) || 'That did not go through. Try again.';
        return self.loadMomentAt(id, function () { self.momentSay(said); self.focusMoment(); });
      }
      // Dealt or put away: the next waiting moment shows. Another card or an
      // invitation: the same moment, redrawn.
      var next = act === 'deal' || act === 'dismiss' ? '' : id;
      return self.loadMomentAt(next, function () {
        var again = $('[data-dkm-act="' + (act === 'invite' ? 'dismiss' : act) + '"]', document.getElementById('tt-moment') || document);
        if (again && act !== 'deal' && act !== 'dismiss') again.focus({ preventScroll: true }); else self.focusMoment();
      });
    }).catch(function () {
      btn.textContent = label;
      btn.removeAttribute('aria-busy');
      btn.removeAttribute('data-working');
      $$('button', panel).forEach(function (b) { b.disabled = false; });
      self.momentSay('That did not go through. Check your connection and try again.');
    });
  };

  Table.prototype.wireMoments = function () {
    var self = this;
    this.on(document, 'click', function (ev) {
      var b = ev.target.closest && ev.target.closest('[data-dkm-act], [data-dkm-nav], [data-dkm-close], [data-tt-moment]');
      if (!b || !self.momentsOn) return;
      if (b.hasAttribute('data-dkm-close')) { self.closeMoment(); return; }
      if (b.hasAttribute('data-dkm-act')) { self.answerMoment(b); return; }
      if (b.hasAttribute('data-dkm-nav')) { self.loadMomentAt(b.getAttribute('data-dkm-nav'), function () { self.focusMoment(); }); return; }
      if (b.hasAttribute('data-tt-moment')) { self.openMoment(b.getAttribute('data-tt-moment'), {}); }
    });
    // A press outside puts the notice away, and the count stays.
    this.on(document, 'pointerdown', function (ev) {
      var t = ev.target;
      if (!self.momOpen || self.sheet || ev.button !== 0 || !t || !t.closest) return;
      if (!t.closest('#tt-moment, [data-tt-tab], .tt-island, [data-dkh-over], [data-dkd-ov]')) self.closeMoment(false);
    }, true);
    this.on(W, 'resize', function () { var box = document.getElementById('tt-moment'); if (box) self.placeMoment(box); });
  };

  // ---------- Rolling ----------

  Table.prototype.roll = function (formula, label, characterId) {
    var self = this, err = document.getElementById('tt-ferr'), mode = document.getElementById('tt-mode');
    var body = { formula: formula, label: label || '', mode: mode ? mode.value : 'public' };
    if (characterId) body.characterId = characterId;
    C.apiFetch(this.base, { method: 'POST', body: body }).then(function (res) {
      return res.json().catch(function () { return {}; }).then(function (data) { return { ok: res.ok, data: data }; });
    }).then(function (out) {
      if (!out.ok) {
        if (err) { err.hidden = false; err.textContent = (out.data && (out.data.message || out.data.error)) || 'The roll didn’t go through. Try again.'; }
        return;
      }
      if (err) err.hidden = true;
      out.data.mine = true;
      self.receive(out.data, true);
      // A roll of the hero's own number may be bent by a card in their hand.
      if (characterId && out.data.id) self.offerFate(out.data.id);
    }).catch(function () {
      if (err) { err.hidden = false; err.textContent = 'The roll didn’t go through. Check your connection and try again.'; }
    });
  };

  // ---------- Events ----------

  Table.prototype.wire = function () {
    var self = this;
    this.on(this.tab, 'click', function (ev) {
      // The players' screen answers the die on a computer; the click must
      // not also reach the screen's own press-outside rule.
      var api = self.screen();
      if (api) { ev.stopPropagation(); api.toggle(true); return; }
      if (self.open) self.closeTable(); else self.openTable();
    });
    if (this.momentsOn) this.wireMoments();
    if (this.limits) this.wireLimits();
    // Another part of the page can ask for the Table (a fate card's "play this on a
    // roll"); it opens, and never closes, on the leaf asked for.
    this.on(W, 'chronicle:open-table', function (ev) {
      var leaf = ev && ev.detail && ev.detail.leaf;
      self.openTable(leaf && self.leaves.indexOf(leaf) >= 0 ? leaf : undefined);
    });

    this.on(document, 'click', function (ev) {
      var t = ev.target;
      if (!t.closest('.tt-ltabs')) self.closeMenus();
      var b = t.closest('button');
      if (!b || !(b.closest('#tt-drawer') || b.closest('#tt-isl-detail') || b.closest('[data-tt-mount]'))) return;
      var d = b.dataset;
      if (self.nl && b.hasAttribute('data-nl-act') && self.nl.click(b)) return;
      if (b.hasAttribute('data-tt-close')) { self.closeTable(); return; }
      if (b.hasAttribute('data-tt-screen')) { self.openPhoneScreen(); return; }
      if (d.ttCut) { self.watchCut(d.ttCut, b); return; }
      // A press on the line is handled by its pointer events; a click with no
      // pointer behind it is the keyboard.
      if (b.hasAttribute('data-tt-grab')) { if (!ev.detail) self.stepSheet(); return; }
      if (d.ttPick !== undefined) {
        var m = document.getElementById('tt-lm-' + d.ttPick), opening = m.hidden;
        self.closeMenus();
        if (opening) {
          m.hidden = false;
          b.setAttribute('aria-expanded', 'true');
          var f = m.querySelector('[aria-checked="true"]'); if (f) f.focus();
        }
        return;
      }
      if (d.ttSec) { self.closeMenus(); self.setLeaf(+d.ttLeaf, d.ttSec); return; }
      if (d.ttPhone !== undefined) {
        self.phoneLeaf = +d.ttPhone;
        var keep = self.keepForm();
        self.drawer().innerHTML = self.drawerHTML(); self.paintPause();
        self.restoreForm(keep);
        // The names also stand in the lifted sheet's top row: a tap on one
        // raises the sheet to full height on that leaf.
        if (self.sheet && self.h === 'lift') self.setHeight('full');
        self.scrollLog();
        self.showChosenDie();
        self.seen();
        self.nlCheck();
        if (!ev.detail) {
          var again = document.querySelector('[data-tt-phone="' + d.ttPhone + '"]');
          if (again) again.focus({ preventScroll: true });
        }
        return;
      }
      if (b.hasAttribute('data-tt-older')) { self.older(); return; }
      if (d.ttFatePick !== undefined) { self.fatePick(+d.ttFatePick); return; }
      if (d.ttFateDie !== undefined && self.fate && !self.fate.busy) { self.fate.die = +d.ttFateDie; self.fate.focus = 'die'; self.renderFate(); return; }
      if (b.hasAttribute('data-tt-fate-go')) { self.fateBend(); return; }
      if (b.hasAttribute('data-tt-fate-cancel')) {
        if (self.fate) { self.fate.choosing = null; self.fate.focus = 'pick'; self.fate.focusAt = 0; self.renderFate(); }
        return;
      }
      if (d.ttRow) { self.toggleRow(b, d.ttRow); return; }
      if (d.ttQuick) { self.roll('1' + d.ttQuick, ''); return; }
      if (d.ttSums) {
        self.sums = d.ttSums !== 'off';
        store('sum.' + self.key, self.sums ? 'on' : 'off');
        if (!self.sums) self.unreveal();
        self.renderSection('dice');
        return;
      }
      if (d.ttCrits) {
        self.crits = d.ttCrits !== 'off';
        store('crits.' + self.key, self.crits ? 'on' : 'off');
        self.applyDice();
        self.renderSection('dice');
        return;
      }
      if (self.power && d.ttPstat !== undefined) {
        var st = self.power.characteristics.filter(function (c) { return c.key === d.ttPstat; })[0];
        if (st) self.powerRoll(st.label, st.value == null ? 0 : num(st.value), st.key, st.value == null ? '' : self.power.heroId);
        return;
      }
      if (self.power && b.hasAttribute('data-tt-pplain')) {
        var bi = document.getElementById('tt-pbonus'), bv = Math.max(-9, Math.min(20, parseInt(bi && bi.value, 10) || 0));
        store('pbonus.' + self.key, String(bv));
        self.powerRoll(C.powerRoll.PLAIN, bv, '');
        return;
      }
      if (d.ttPstep !== undefined) { self.setStep(+d.ttPstep); return; }
      if (b.hasAttribute('data-tt-other')) {
        self.otherDice = !self.otherDice;
        b.setAttribute('aria-expanded', String(self.otherDice));
        var od = document.getElementById('tt-otherdice'); if (od) od.hidden = !self.otherDice;
        return;
      }
      if (d.ttLook) { self.look = d.ttLook; store('look.' + self.key, self.look); self.renderSection('dice'); return; }
      if (d.ttTheme !== undefined) { self.pickTheme(d.ttTheme); return; }
      if (d.ttDie) { self.pickDie(d.ttDie); return; }
      if (d.ttColour) { self.pickColour(d.ttColour); return; }
      if (d.ttCrit) { if (b.getAttribute('aria-disabled') !== 'true') self.toggleCrit(d.ttCrit, d.ttKey); return; }
      if (b.hasAttribute('data-tt-mix')) { self.mixOpen = !self.mixOpen; self.renderSection('dice'); return; }
      if (b.hasAttribute('data-tt-mixreset')) { self.resetMix(); return; }
      if (d.ttTrycrit) { self.tryCrit(d.ttTrycrit); return; }
      if (b.hasAttribute('data-tt-look-reset')) { self.look = ''; store('look.' + self.key, ''); self.renderSection('dice'); return; }
      if (d.ttTablelook) { self.setTableLook(d.ttTablelook); return; }
      if (b.hasAttribute('data-tt-try')) {
        self.throwDice({ dice: QUICK.map(function (s) { return { sides: s, value: 1 + Math.floor(Math.random() * s) }; }), mine: true }, document.getElementById('tt-ptray'));
        return;
      }
      if (b.hasAttribute('data-tt-iclose')) { if (self.isl) self.collapse(self.isl); return; }
      if (b.hasAttribute('data-tt-totonight')) {
        if (self.isl) self.collapse(self.isl);
        self.openTable('tonight');
        return;
      }
      if (b.hasAttribute('data-tt-tolog')) {
        var me = self.isl;
        if (me) { self.openRow = me.r.id; self.collapse(me); }
        var api = self.screen();
        if (!api) { self.openTable('rolls'); return; }
        // A Rolls card already on the screen is not drawn again by opening
        // it, so it is redrawn here with the roll's details open.
        self.openScreen(api, 'rolls').then(function () {
          if (!self.mounts.rolls) return;
          self.paintMount('rolls');
          var det = self.openRow && document.getElementById('tt-det-' + self.openRow);
          if (det && det.scrollIntoView) det.scrollIntoView({ block: 'nearest' });
        });
      }
    });

    // A notice held while another stood in the bar takes its turn.
    this.on(document, 'chronicle:bar-free', function () { self.next(); });

    // The drawer and a roll's details are pull-downs: a press anywhere off
    // them closes them, losing nothing. Pointerdown, not click, because a
    // click inside redraws the drawer and its target is gone by then.
    this.on(document, 'pointerdown', function (ev) {
      var t = ev.target;
      if (ev.button !== 0 || !t || !t.closest) return;
      if (self.isl && self.isl.expanded && !t.closest('#tt-isl-detail, .tt-island')) self.collapse(self.isl);
      if (self.open && !t.closest('#tt-drawer, [data-tt-tab], .tt-island, #tt-isl-detail, [data-dkh-over], [data-dkd-ov]')) self.closeTable(false);
    }, true);

    this.on(document, 'submit', function (ev) {
      if (!ev.target.matches || !ev.target.matches('[data-tt-form]')) return;
      ev.preventDefault();
      var fx = document.getElementById('tt-fx'), err = document.getElementById('tt-ferr'), f = fx.value.trim();
      if (!/^[+]?(\d*d\d+|\d+)([+-](\d*d\d+|\d+))*$/i.test(f.replace(/\s+/g, '')) || !/d/i.test(f)) {
        err.hidden = false;
        err.textContent = f ? 'Write the dice like 2d10+2, d20 or 4d6.' : 'Type the dice to roll, like 2d10+2.';
        fx.focus();
        return;
      }
      err.hidden = true;
      self.roll(f, '');
    });

    // What is typed in the table log stays in its state across redraws.
    this.on(document, 'input', function (ev) { if (self.nl) self.nl.input(ev.target); });

    this.on(document, 'keydown', function (ev) {
      if (self.nl && self.nl.key(ev)) return;
      // The theme cards and the die tiles are radio groups: arrows move along and choose.
      var rg = ev.target && ev.target.closest && ev.target.closest('.tt-themes, .tt-dgrid');
      if (rg && /^Arrow(Up|Down|Left|Right)$/.test(ev.key)) {
        var opts = $$('[role="radio"]', rg), at2 = opts.indexOf(ev.target);
        if (at2 >= 0) {
          ev.preventDefault();
          var go = opts[(at2 + (ev.key === 'ArrowDown' || ev.key === 'ArrowRight' ? 1 : -1) + opts.length) % opts.length];
          go.focus();
          go.click();
        }
        return;
      }
      var open = $('.tt-lmenu:not([hidden])');
      if (open && (ev.key === 'ArrowDown' || ev.key === 'ArrowUp' || ev.key === 'Home' || ev.key === 'End')) {
        var items = $$('button', open), at = items.indexOf(document.activeElement);
        var to = ev.key === 'Home' ? 0 : ev.key === 'End' ? items.length - 1 : (at + (ev.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length;
        ev.preventDefault();
        items[to].focus();
        return;
      }
      if (ev.key === 'Escape') {
        if (ev.defaultPrevented) return;
        var menu = open;
        if (menu) { var op = $('.tt-lpick[aria-expanded="true"]'); self.closeMenus(); if (op) op.focus(); return; }
        if (self.isl && self.isl.expanded) { self.collapse(self.isl); return; }
        var mb = document.getElementById('tt-moment');
        if (self.momOpen && mb && mb.contains(document.activeElement)) { self.closeMoment(); return; }
        if (self.open) { self.closeTable(); }
        return;
      }
      // A surface that covers the window stands the page's shortcuts down, so
      // the drawer never opens where nobody can see it.
      if (typing(ev.target) || ev.ctrlKey || ev.metaKey || ev.altKey || ev.defaultPrevented || document.documentElement.hasAttribute('data-full-surface')) return;
      var k = (ev.key || '').toLowerCase();
      var api = self.screen();
      if (k === 't') { if (self.embed) return; ev.preventDefault(); if (api) api.toggle(false); else if (self.open) self.closeTable(); else self.openTable(); }
      else if (k === 'r') { ev.preventDefault(); self.openRoller(false); }
    });

    this.on(W, 'resize', function () { if ($('.tt-isl-clip', self.header)) self.clip(); });

    // With a text field on the page focused and the keyboard up, the sheet
    // steps aside and comes back after.
    this.on(document, 'focusin', function (ev) {
      var d = self.drawer();
      if (!self.sheet || !d || !typing(ev.target) || d.contains(ev.target) || !W.matchMedia('(pointer: coarse)').matches) return;
      d.classList.add('tt-away');
    });
    this.on(document, 'focusout', function () {
      setTimeout(function () {
        var d = self.drawer();
        if (d && !typing(document.activeElement)) d.classList.remove('tt-away');
      }, 0);
    });
  };

  Table.prototype.toggleRow = function (b, id) {
    var det = document.getElementById('tt-det-' + id), open = this.openRow === id;
    $$('.tt-row[aria-expanded="true"]').forEach(function (x) {
      x.setAttribute('aria-expanded', 'false');
      var dd = document.getElementById('tt-det-' + x.getAttribute('data-tt-row')); if (dd) dd.hidden = true;
    });
    this.openRow = open ? '' : id;
    if (!open && det) {
      det.hidden = false;
      b.setAttribute('aria-expanded', 'true');
      if (motion() === 'full' && det.animate) det.animate([{ opacity: 0, transform: 'translateY(-4px)' }, { opacity: 1, transform: 'none' }], { duration: tokMs('--dur-standard', 200), easing: 'cubic-bezier(0.16,1,0.3,1)' });
    }
  };

  Table.prototype.setTableLook = function (look) {
    var self = this, was = this.tableLook;
    this.tableLook = look;
    this.renderSection('dice');
    C.apiFetch(this.base + '/settings', { method: 'PUT', body: { look: look } }).then(function (res) {
      if (!res.ok) throw new Error('status ' + res.status);
    }).catch(function () {
      self.tableLook = was;
      self.renderSection('dice');
      if (C.notify) C.notify('The table’s dice weren’t saved. Try again.', 'error');
    });
  };

  // ---------- The draw overlay (Card decks) ----------

  // deck_draw.js, its stylesheet and the card motion script load on the first
  // use: a press on a Draw button, the DM Screen's Card decks section, or a
  // card dealt to this player. A page that never needs them never loads them.
  var drawLoad = null;
  function loadScript(src) {
    return new Promise(function (resolve, reject) {
      var s = document.createElement('script');
      s.src = src;
      s.onload = resolve;
      s.onerror = function () { reject(new Error('script')); };
      document.head.appendChild(s);
    });
  }
  // Only the version token is read from the page; each path is fixed here, so
  // a changed attribute can never point the loader at another script.
  var DRAW_ASSETS = {
    'data-dkd-src': '/static/plugins/decks/js/deck_draw.js',
    'data-dkd-cards-src': '/static/plugins/decks/js/deck_cards.js',
    'data-dkd-css': '/static/css/decks_draw.css',
    'data-dkd-card-css': '/static/css/decks_card.css'
  };
  C.drawAsset = function (holder, attr) {
    var v = holder && holder.getAttribute(attr);
    if (!v) return '';
    var m = /\?v=([A-Za-z0-9._-]{1,80})$/.exec(v);
    return DRAW_ASSETS[attr] + (m ? '?v=' + encodeURIComponent(m[1]) : '');
  };
  C.loadDeckDraw = function () {
    if (W.DeckDraw) return Promise.resolve(W.DeckDraw);
    if (drawLoad) return drawLoad;
    var holder = document.querySelector('[data-dkd-src]');
    var src = C.drawAsset(holder, 'data-dkd-src');
    if (!src) return Promise.reject(new Error('no source'));
    // The overlay's own sheet, and the card sheet a page without cards lacks.
    ['data-dkd-css', 'data-dkd-card-css'].forEach(function (attr) {
      var href = C.drawAsset(holder, attr);
      if (!href || document.querySelector('link[' + attr + '], link[href^="' + DRAW_ASSETS[attr] + '"]')) return;
      var link = document.createElement('link');
      link.rel = 'stylesheet';
      link.href = href;
      link.setAttribute(attr, '');
      document.head.appendChild(link);
    });
    var cards = W.DeckCards ? Promise.resolve() : loadScript(C.drawAsset(holder, 'data-dkd-cards-src') || DRAW_ASSETS['data-dkd-cards-src']);
    drawLoad = cards.then(function () { return loadScript(src); }).then(function () { return W.DeckDraw; }, function (e) {
      drawLoad = null;
      throw e;
    });
    return drawLoad;
  };

  // The DM Screen's Card decks section mounts itself once the script is there;
  // the script is fetched when the section first appears on the page.
  Table.prototype.watchDraw = function () {
    var self = this;
    if (!this.decks) return;
    if (this.director && W.MutationObserver) {
      var done = false, queued = false, mo;
      var look = function () {
        queued = false;
        if (done || !self.alive || !document.querySelector('[data-dkd-screen]')) return;
        done = true;
        if (mo) mo.disconnect();
        C.loadDeckDraw().then(function (d) { d.scan(); }, function () { /* the section stays as the server drew it */ });
      };
      mo = new W.MutationObserver(function () { if (!queued) { queued = true; (W.requestAnimationFrame || W.setTimeout)(look); } });
      mo.observe(document.documentElement, { childList: true, subtree: true });
      this.drawWatch = mo;
      look();
    }
    if (!this.director) {
      this.freshShowing = false;
      this.freshSeen = {};
      // Any deck move in the campaign says the decks changed, so a burst of
      // moves asks once.
      var freshTimer = 0;
      this.on(W, 'chronicle:decks-changed', function () {
        clearTimeout(freshTimer);
        freshTimer = setTimeout(function () { self.askFresh(); }, 250);
      });
      // A card that waited behind another overlay comes once that one closes.
      this.on(W, 'chronicle:deck-draw-closed', function () { self.askFresh(); });
      this.askFresh();
    }
  };

  // A card a Director dealt to one of this player's heroes pops up once. The
  // server says which are new; the script is loaded only when there is one.
  Table.prototype.askFresh = function () {
    var self = this;
    if (!this.alive || this.freshShowing) return;
    var base = '/campaigns/' + encodeURIComponent(this.campaignId) + '/decks';
    C.apiFetch(base + '/hand/fresh').then(function (res) { return res.ok ? res.json() : null; }).then(function (data) {
      var cards = ((data && data.cards) || []).filter(function (c) { return !self.freshSeen[c.copyId]; });
      var card = cards[0];
      if (!card) return self.askDraw((data && data.asks) || []);
      if (!self.alive || self.freshShowing) return;
      self.freshShowing = true;
      return C.loadDeckDraw().then(function (d) {
        return d.arrive({ campaignId: self.campaignId, card: card, onClose: function () { self.freshShowing = false; self.askFresh(); } });
      }).then(function (shown) {
        // Several dealt at once pop up once, as the newest: the server marks
        // the older ones seen with it, and they wait in the Hand.
        if (!shown) { self.freshShowing = false; return; }
        cards.forEach(function (c) { self.freshSeen[c.copyId] = true; });
      });
    }).catch(function () { self.freshShowing = false; });
  };

  // A Director's ask to draw opens the draw on this player's screen once per
  // ask; closing it without drawing leaves the ask in the Hand.
  Table.prototype.askDraw = function (asks) {
    var self = this;
    var ask = asks.filter(function (a) { return !askShown(a.key); })[0];
    // Another draw already open: its closing asks again.
    if (!ask || !this.alive || this.freshShowing || document.querySelector('[data-dkd-ov]')) return;
    this.freshShowing = true;
    return C.loadDeckDraw().then(function (d) {
      return d.open({ campaignId: self.campaignId, deckId: ask.deckId, heroId: ask.heroId,
        onClose: function () { self.freshShowing = false; self.askFresh(); } });
    }).then(function () { markAskShown(ask.key); }, function () { self.freshShowing = false; });
  };

  function askShown(key) {
    try { return sessionStorage.getItem('dk-ask:' + key) === '1'; } catch (e) { return askSeen[key]; }
  }
  function markAskShown(key) {
    askSeen[key] = true;
    try { sessionStorage.setItem('dk-ask:' + key, '1'); } catch (e) { /* private mode: this page only */ }
  }
  var askSeen = {};

  C.register('table', {
    init: function (el) {
      if (el._table || !el.getAttribute('data-campaign-id') || !C.tableDice) return;
      var css = el.getAttribute('data-css');
      if (css && !document.querySelector('link[data-tt-css]')) {
        var link = document.createElement('link');
        link.rel = 'stylesheet';
        link.href = css;
        link.setAttribute('data-tt-css', '');
        document.head.appendChild(link);
      }
      el._table = new Table(el);
    },
    destroy: function (el) {
      if (el._table) { el._table.destroy(); el._table = null; }
    }
  });

  function pageTable() {
    var host = document.querySelector('[data-widget="table"]');
    return host && host._table && host._table.alive ? host._table : null;
  }

  // A box on the players' screen that one of the Table's sections is drawn
  // into (data-tt-mount names it); table_leaf.js is the widget that calls
  // these. A box that comes before the Table has started waits for it.
  C.tableLeaf = {
    mount: function (el) {
      var sec = el.getAttribute('data-tt-mount');
      if (['rolls', 'tonight', 'hand', 'dice'].indexOf(sec) < 0) return;
      var t = pageTable();
      if (t) t.mount(sec, el); else pendingMounts.push({ sec: sec, el: el });
    },
    unmount: function (el) {
      var t = pageTable();
      if (t) t.unmount(el);
      pendingMounts = pendingMounts.filter(function (m) { return m.el !== el; });
    }
  };

  // The players' screen's Power roll: Rolls, with the hero's characteristics
  // ready to press.
  C.tableRoller = function () {
    var t = pageTable();
    if (t) t.openRoller(true);
  };
})();
