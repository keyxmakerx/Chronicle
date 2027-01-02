/**
 * hero_bench.js -- "On the bench", the first container in a hero's pack.
 *
 * The Armory's hero panel draws the empty box (character_panel.templ
 * benchBox); this widget fills it from the Crafting app's own answer for the
 * hero: a tile for each project being made, dashed, filling from the bottom as
 * points grow, with the accent edge when a roll is waiting. Pressing the box
 * drapes the Crafting block down from it over the rest of the page. It opens
 * only on a press, never on hover: the drape covers the pack below it, so a
 * pointer passing over the box on its way to the backpack must not open it.
 * Escape, the close button or a second press closes it.
 *
 * Who may see the box is decided on the server (the Crafting block's
 * CanCraftFor); this file only draws what the service already let through.
 * The panel reloads itself after a move, which remounts the widget, so which
 * heroes have the drape pinned open is kept for the page.
 */
(function () {
  'use strict';

  var pinned = {};
  var MAX_TILES = 4;

  function esc(s) { return Chronicle.escapeHtml(String(s == null ? '' : s)); }
  function plural(n, one, many) { return n + ' ' + (n === 1 ? one : many); }
  function still() {
    return !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches) ||
      document.documentElement.classList.contains('nav-rm');
  }

  /* How many recipes the hero has everything for right now: the Crafting
     block's own blockers() says none stand in the way. Without the block's
     script the count is left out rather than guessed. */
  function couldMake(D) {
    var B = window.CraftingBlock;
    if (!B || !B.blockers || !D.recipes || !D.pack) return null;
    var n = 0;
    D.recipes.forEach(function (r) {
      try { if (!B.blockers(r, D.pack, D.character.name).length) n++; } catch (e) { /* skip a recipe it can't read */ }
    });
    return n;
  }

  function tiles(D) {
    var active = (D.projects || []).filter(function (p) { return p.status === 'active'; });
    var ready = 0;
    var out = active.slice(0, MAX_TILES).map(function (p) {
      var ok = p.rollsReady > 0 && !p.waits;
      if (ok) ready += p.rollsReady;
      var pct = p.goal > 0 ? Math.max(0, Math.min(100, Math.round(p.points / p.goal * 100))) : 0;
      return '<span class="hb-tile' + (ok ? ' is-ready' : '') + '" style="--hb-fill:' + pct + '%">' +
        '<span class="hb-name">' + esc(p.name) + '</span>' +
        '<span class="hb-pts">' + Math.min(p.points, p.goal) + ' / ' + p.goal + '</span></span>';
    });
    active.slice(MAX_TILES).forEach(function (p) { if (p.rollsReady > 0 && !p.waits) ready += p.rollsReady; });
    if (active.length > MAX_TILES) out.push('<span class="hb-tile is-more"><span class="hb-name">+' + (active.length - MAX_TILES) + ' more</span></span>');
    var could = couldMake(D);
    if (!active.length) {
      out.push('<span class="hb-tile is-slot"><span class="hb-name">Nothing being made.</span>' +
        (could ? '<span class="hb-pts">' + could + ' you could make.</span>' : '') + '</span>');
    }
    var head = active.length ? active.length + ' being made' : '';
    if (ready) head += (head ? ' · ' : '') + plural(ready, 'roll ready', 'rolls ready');
    return {html: out.join(''), head: head, ready: ready};
  }

  function mount(el, cfg) {
    var cid = String(cfg.campaignId || ''), eid = String(cfg.entityId || '');
    var face = el.querySelector('[data-hb-face]');
    var list = el.querySelector('[data-hb-tiles]');
    var count = el.querySelector('[data-hb-n]');
    var hint = el.querySelector('[data-hb-hint]');
    var wrap = el.closest('.hp-wrap');
    var drape = wrap && wrap.querySelector('[data-hb-drape]');
    if (!face || !list || !drape) return null;

    var dead = false, shown = false, blockEl = null, closeBtn = null;

    function draw(D) {
      if (dead) return;
      var t = tiles(D);
      list.innerHTML = t.html;
      if (count) count.textContent = t.head;
      el.classList.toggle('has-ready', t.ready > 0);
    }

    /* The open block reads the hero again after every roll, start and take,
       so the tiles follow it instead of asking a second time. */
    function onLoaded(e) { if (e.detail && e.detail.character) draw(e.detail.character); }

    function load() {
      var url = '/campaigns/' + encodeURIComponent(cid) + '/crafting/characters/' + encodeURIComponent(eid);
      return Chronicle.apiFetch(url).then(function (res) {
        if (!res.ok) throw new Error('status ' + res.status);
        return res.json();
      }).then(draw).catch(function () {
        if (dead) return;
        list.innerHTML = '<span class="hp-empty">Crafting didn’t load.</span>';
      });
    }

    function ensureBlock() {
      if (blockEl) return;
      closeBtn = document.createElement('button');
      closeBtn.type = 'button';
      closeBtn.className = 'hb-close';
      closeBtn.setAttribute('aria-label', 'Close crafting');
      closeBtn.innerHTML = '<i class="fa-solid fa-xmark" aria-hidden="true"></i>';
      closeBtn.addEventListener('click', function () { setOpen(false); face.focus({preventScroll: true}); });
      blockEl = document.createElement('div');
      blockEl.setAttribute('data-widget', 'crafting-block');
      blockEl.setAttribute('data-campaign-id', cid);
      blockEl.setAttribute('data-entity-id', eid);
      drape.appendChild(closeBtn);
      drape.appendChild(blockEl);
      Chronicle.mountWidget(blockEl);
    }

    /* The drape hangs from the bench box, at the pack's full width. */
    function seat() { drape.style.top = (el.offsetTop + el.offsetHeight + 6) + 'px'; }

    /* open (true) shows the drape, and keeps it open across the panel's reloads. */
    function setOpen(open) {
      if (open) {
        pinned[eid] = true;
        if (shown) { face.setAttribute('aria-expanded', 'true'); return; }
        shown = true;
        ensureBlock();
        drape.hidden = false;
        seat();
        drape.classList.remove('is-leaving');
        // A frame after unhiding, so the drape's own transition plays.
        if (!still()) { drape.classList.remove('is-in'); void drape.offsetWidth; }
        drape.classList.add('is-in');
        face.setAttribute('aria-expanded', 'true');
        el.classList.add('is-open');
        if (hint) hint.textContent = 'Close crafting';
        return;
      }
      if (!shown) return;
      shown = false;
      delete pinned[eid];
      face.setAttribute('aria-expanded', 'false');
      el.classList.remove('is-open');
      if (hint) hint.textContent = 'Open crafting';
      var done = function () { if (!shown) drape.hidden = true; drape.classList.remove('is-leaving'); };
      drape.classList.remove('is-in');
      if (still()) done(); else { drape.classList.add('is-leaving'); setTimeout(done, 180); }
      load();
    }

    function onFace() {
      var on = face.getAttribute('aria-expanded') === 'true';
      setOpen(!on);
    }
    function onKey(e) {
      if (e.key !== 'Escape' || !shown || e.defaultPrevented) return;
      if (drape.querySelector('.cra [aria-expanded="true"]')) return; // the block closes its own menu first
      setOpen(false);
      face.focus({preventScroll: true});
    }

    face.addEventListener('click', onFace);
    drape.addEventListener('crafting:loaded', onLoaded);
    document.addEventListener('keydown', onKey);
    window.addEventListener('resize', seat);

    load();
    if (pinned[eid]) setOpen(true);

    return {
      destroy: function () {
        dead = true;
        face.removeEventListener('click', onFace);
        drape.removeEventListener('crafting:loaded', onLoaded);
        document.removeEventListener('keydown', onKey);
        window.removeEventListener('resize', seat);
        if (blockEl && Chronicle.destroyWidget) Chronicle.destroyWidget(blockEl);
      }
    };
  }

  Chronicle.register('hero-bench', {
    init: function (el, cfg) { el._hb = mount(el, cfg || {}); },
    destroy: function (el) { if (el._hb) { el._hb.destroy(); el._hb = null; } }
  });
})();
