/**
 * shop_street.js -- the Shops street.
 *
 * Draws the shop pages the viewer can see as one street of painted buildings
 * per town (a shop's town is the page it sits under), wide enough to walk
 * along. Behind them is the town's own place and sky, with the weather falling
 * in front; the GM picks those, or lets the campaign's calendar decide. A shop
 * whose owner picked one of the drawn buildings keeps it. Pressing a
 * storefront leans it toward the viewer and opens the shop's page, where the
 * shop room's door is. While the campaign's shops are closed (downtime is
 * off) every storefront takes its closed look; buying then needs the GM's OK,
 * which the shop page already handles.
 *
 * The GM (data-can-dress) gets a small icon on each storefront, and a
 * right-click or long-press does the same: it opens a card to dress that
 * storefront, with a live preview, saved through PUT .../front. In the preview
 * a press on any square of a painted building changes that square.
 *
 * A shop can be a dealer instead of a building: a painted person beside another
 * shop, or on their own. Who sees them is who can open their page, which the
 * server settles; when they turn up is settled here, by the street's own hour
 * and the calendar's day. The GM always sees them, faded while they are away.
 *
 * With data-shop it is one shop's own page instead: that building alone on its
 * street, hidden when there is nothing to show. Pressing it sends
 * "shop:enter" up the page and the shop room there opens; the empty
 * [data-shop-door] lies over the painted door, for the room to grow out of.
 *
 * Mount via:
 *   <section data-widget="shop_street" data-campaign-id="..." data-can-dress="true"></section>
 */
(function () {
  'use strict';

  // The campaign's own word for its game master.
  function gm() { return typeof Chronicle !== 'undefined' && Chronicle.gmTerm ? Chronicle.gmTerm() : 'GM'; }

  var TUNE = '<svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M3 17v2h6v-2H3zM3 5v2h10V5H3zm10 16v-2h8v-2h-8v-2h-2v6h2zM7 9v2H3v2h4v2h2V9H7zm14 4v-2H11v2h10zm-6-4h2V7h4V5h-4V3h-2v6z"/></svg>';
  var CLOSE = '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"/></svg>';
  var ARROW = '<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 5l7 7-7 7"/></svg>';
  // Must match shopDealerFigures and shopDealerWhen in internal/plugins/armory/shop_front_dealer.go; h is how tall each stands beside a street door.
  var DEALERS = { pedlar: { name: 'Travelling pedlar', h: 214 }, coat: { name: 'Open coat', h: 196 }, goblin: { name: 'Old goblin', h: 160 } };
  var WHEN = { always: 'Always', night: 'At night', some: 'Some days', away: 'Away for now' };
  // One calendar day in three, never the same three for two dealers.
  function someDay(id, day) { var h = 7, t = id + ':' + day, i; for (i = 0; i < t.length; i++) h = (h * 31 + t.charCodeAt(i)) >>> 0; return h % 3 === 0; }
  function dealerHere(d, id, hour, day) { return d.when === 'always' || (d.when === 'night' && hour === 'night') || (d.when === 'some' && (day ? someDay(id, day) : hour === 'night')); }
  // Shops with no town page share one street, named by this.
  var NO_TOWN = '';
  var LONG_PRESS_MS = 500;

  // A picture of the street; a host serving them elsewhere sets ShopFrontPainted.base.
  function art(n) { var P = window.ShopFrontPainted; return (P ? P.base : '/static/img/shop/front/') + n + '.webp'; }
  function esc(s) { return Chronicle.escapeHtml(String(s == null ? '' : s)); }
  function calm() { var m = document.documentElement.getAttribute('data-motion'); return m === 'calm' || m === 'off' || (window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)').matches); }
  function motionOff() { return document.documentElement.getAttribute('data-motion') === 'off'; }

  /* groupByTown keeps the server's order (by name) and lists towns in the
     order their first shop appears, with shops of no town last. */
  function groupByTown(shops) {
    var order = [], by = {};
    shops.forEach(function (s) {
      var k = s.townId || NO_TOWN;
      if (!by[k]) { by[k] = { id: k, name: s.townName || 'Other shops', shops: [] }; order.push(k); }
      by[k].shops.push(s);
    });
    order.sort(function (a, b) { return (a === NO_TOWN) - (b === NO_TOWN); });
    return order.map(function (k) { return by[k]; });
  }

  /* The hour and weather of the campaign's calendar, read with the sky pane's
     own code; null when there is no calendar or that code is not loaded. The
     shop room reads it the same way (cmLiveTime in shop_room_counter.js). */
  function calendarSky(cid) {
    // A host with its own calendar (the Foundry module) answers through skySource, with { like, hour, day } or null.
    var own = window.ChronicleShopStreet.skySource; if (typeof own === 'function') return Promise.resolve(own(cid)).catch(function () { return null; });
    var K = window.SkyPane && window.SkyPane.Scene, W = window.SkyWorld, L = window.SkyLooks; if (!K || !W) return Promise.resolve(null);
    var base = '/campaigns/' + encodeURIComponent(cid) + '/calendars/';
    return K.getJSON(base + 'list').then(function (l) {
      l = Array.isArray(l) ? l : (l && l.data) || []; var c = l.filter(function (x) { return x && x.is_default; })[0] || l[0]; if (!c || !c.id) return null;
      return K.getJSON(base + encodeURIComponent(c.id)).then(function (cal) {
        return K.dayWeather(cid, String(c.id), cal).then(function (w) {
          var alt = W.makeSkym(cal).sun(cal.current_year, cal.current_month, cal.current_day, W.hour24(cal, cal.current_hour || 0, cal.current_minute || 0)).alt / (W.D2R || Math.PI / 180);
          return { like: w && L && L.spec ? String(L.spec(w).like || '') : '', hour: alt > 4 ? 'day' : alt > -14 ? 'dusk' : 'night', day: [cal.current_year, cal.current_month, cal.current_day].join('-') };
        });
      });
    }).catch(function () { return null; });
  }
  // What the GM can put outside; the words are the long shop room's (shop_room_long.js), without its drawn view.
  window.ShopStreetPlaces = {
    places: [['city', 'City'], ['market', 'Night market'], ['coast', 'Coast'], ['desert', 'Desert'], ['forest', 'Forest'], ['mountains', 'Mountains'], ['swamp', 'Swamp'], ['far', 'Far realm'], ['sea', 'Under the sea'], ['fey', 'Fey twilight'], ['clock', 'Clockwork plane'], ['astral', 'Astral sea'], ['burning', 'Burning plain'], ['shadow', 'Shadow land']],
    weathers: [['clear', 'Clear'], ['cloudy', 'Cloudy'], ['rain', 'Rain'], ['storm', 'Storm'], ['snow', 'Snow'], ['fog', 'Fog'], ['aurora', 'Northern lights'], ['dust', 'Sandstorm'], ['leaves', 'Blowing leaves'], ['petals', 'Falling petals'], ['ash', 'Ash and embers'], ['magic', 'Wild magic']],
    hours: [['day', 'Day'], ['dusk', 'Dusk'], ['night', 'Night']]
  };

  Chronicle.register('shop_street', {
    init: function (el) {
      var S = window.ChronicleStorefront;
      var campaignId = el.dataset.campaignId;
      var canDress = el.dataset.canDress === 'true';
      var one = el.dataset.shop || '';
      var base = '/campaigns/' + encodeURIComponent(campaignId) + '/armory/shops';
      var st = { view: null, towns: [], town: null, dressing: null };
      var alive = true;

      el.classList.add('ss'); el.classList.toggle('one', !!one);
      el.innerHTML =
        '<div class="ss-towns" role="tablist" aria-label="Towns" hidden></div>' +
        '<div class="ss-stage"><canvas class="ss-sky" aria-hidden="true"></canvas><div class="ss-road"></div>' +
        '<div class="ss-row" role="list"></div><div class="ss-empty" hidden></div><canvas class="ss-fall" aria-hidden="true"></canvas>' +
        '<button type="button" class="ss-walk back" data-walk="-1" aria-label="Walk left" hidden>' + ARROW + '</button><button type="button" class="ss-walk" data-walk="1" aria-label="Walk right" hidden>' + ARROW + '</button>' +
        '<div class="ss-scrim"></div><div class="ss-card" role="dialog" aria-modal="true" tabindex="-1" hidden></div></div>' +
        '<p class="ss-foot" aria-live="polite"></p>';
      var townsEl = el.querySelector('.ss-towns'), row = el.querySelector('.ss-row'),
        empty = el.querySelector('.ss-empty'), foot = el.querySelector('.ss-foot'),
        scrim = el.querySelector('.ss-scrim'), card = el.querySelector('.ss-card'), stage = el.querySelector('.ss-stage');
      el.querySelector('.ss-road').style.backgroundImage = 'url(' + art('road') + ')';
      var P = window.ShopFrontPainted || null, Live = window.ShopRoomLive || null, live = null, sky = null, skyAsked = false, outside = null, fitT = 0;

      function load() {
        Chronicle.apiFetch(base + '/street' + (one ? '?shop=' + encodeURIComponent(one) : '')).then(function (r) {
          if (!r.ok) throw new Error('street ' + r.status);
          return r.json();
        }).then(function (v) {
          if (!alive) return;
          if (one) { if (!(v.shops || []).length) return; el.hidden = false; }
          st.view = v;
          st.towns = groupByTown(v.shops || []);
          if (!st.towns.some(function (t) { return t.id === st.town; })) st.town = st.towns.length ? st.towns[0].id : null;
          render();
          if (one) document.dispatchEvent(new CustomEvent('shop:outside', { detail: { shop: one } }));
        }).catch(function () {
          if (!alive || one) return;
          empty.hidden = false;
          empty.innerHTML = '<b>The street could not be loaded</b>Reload the page to try again.';
        });
      }

      function render() {
        var v = st.view;
        townsEl.hidden = st.towns.length < 2 && !(canDress && live && st.towns.length);
        townsEl.innerHTML = (st.towns.length < 2 ? [] : st.towns).map(function (t) {
          return '<button type="button" role="tab" aria-selected="' + (t.id === st.town) + '" data-town="' + esc(t.id) + '">' + esc(t.name) + '</button>';
        }).join('') + (canDress && live ? '<button type="button" class="ss-out" data-outside aria-haspopup="dialog">Change the outside</button>' : '');
        var town = st.towns.filter(function (t) { return t.id === st.town; })[0];
        var shops = town ? town.shops : [];
        empty.hidden = shops.length > 0;
        if (!shops.length) {
          empty.innerHTML = '<b>No shops yet</b>' + (canDress ? 'Make a page of the Shop kind and it appears here.' : 'Your ' + gm() + ' hasn’t opened any shops to you.');
        }
        row.innerHTML = inOrder(shops).map(function (s, i) {
          var front = s.front || {};
          if (front.dealer) return dealerLot(s, i);
          front.name = s.name;
          return '<div class="ss-lot" role="listitem" style="--i:' + i + '" data-id="' + esc(s.id) + '">' +
            '<a class="ss-front front' + (v.open ? '' : ' shut') + '" style="--i:' + i + '" href="' + esc(s.url) + '" data-front="' + esc(s.id) + '"' + (painted(front) ? ' aria-label="' + esc(s.name) + '">' + CANVAS : '>' + S.draw(front)) + '</a>' +
            (canDress ? '<button type="button" class="ss-gm" data-dress="' + esc(s.id) + '" aria-label="Dress the storefront of ' + esc(s.name) + '" aria-haspopup="dialog">' + TUNE + '</button>' : '') +
            (one ? '<i class="ss-door" data-shop-door="' + esc(s.id) + '" aria-hidden="true"></i>' : '') +
            '<div class="ss-plate"><span class="ss-nm">' + esc(s.name) + '</span>' +
            '<span class="ss-pill ' + (v.open ? 'open' : 'shut') + '">' + (v.open ? 'Open' : 'Closed') + '</span></div></div>';
        }).join('');
        light(); fit();
        var msg = v.open ? '' : 'Shops are closed for now. You can still ask the ' + gm() + ' to buy something.';
        if (v.truncated) msg += (msg ? ' ' : '') + 'Only the first shops are shown here; the rest are in the list below.';
        foot.textContent = msg;
        foot.hidden = !msg;
      }

      // ---- Dealers ----
      // Each dealer follows the shop they stand beside; one on their own comes last.
      function inOrder(shops) {
        var out = [], put = {}, by = function (id) { return shops.filter(function (s) { return s.front && s.front.dealer && (s.front.dealer.by || '') === id; }); };
        function add(s) { if (put[s.id]) return; put[s.id] = 1; out.push(s); by(s.id).forEach(add); }
        shops.forEach(function (s) { if (!(s.front && s.front.dealer)) add(s); });
        shops.forEach(add); return out;
      }
      function dealerLot(s, i) {
        var d = s.front.dealer, F = DEALERS[d.figure] || DEALERS.pedlar, img = art('d_' + (DEALERS[d.figure] ? d.figure : 'pedlar'));
        return '<div class="ss-lot ss-dealer" role="listitem" style="--i:' + i + '" data-id="' + esc(s.id) + '">' +
          '<a class="ss-front" href="' + esc(s.url) + '" data-front="' + esc(s.id) + '" aria-label="' + esc(s.name) + '"><img src="' + img + '" alt="" data-tall="' + F.h + '"></a>' +
          (canDress ? '<button type="button" class="ss-gm" data-dress="' + esc(s.id) + '" aria-label="Change the dealer ' + esc(s.name) + '" aria-haspopup="dialog">' + TUNE + '</button>' : '') +
          (one === s.id ? '<i class="ss-door" data-shop-door="' + esc(s.id) + '" aria-hidden="true"></i>' : '') +
          '<div class="ss-plate"><span class="ss-nm">' + esc(s.name) + '</span></div></div>';
      }
      // Who is on the street at this hour. A dealer who isn't leaves no gap for players; the GM sees them faded.
      function turnUp() {
        [].forEach.call(row.querySelectorAll('.ss-dealer'), function (l) {
          var s = shopById(l.getAttribute('data-id')), here = dealerHere(s.front.dealer, s.id, outside.hour, outside.follow && sky ? sky.day : '');
          l.classList.toggle('away', !here); l.hidden = !here && !canDress;
          var n = l.querySelector('.ss-nm'); n.textContent = s.name + (here ? '' : ' (not here now)');
        });
        if (one) el.hidden = !row.querySelector('.ss-lot:not([hidden])');
      }

      // ---- The painted street ----
      var CANVAS = '<canvas class="ss-pic" aria-hidden="true"></canvas>';
      // A drawn building or a front built from the older parts is its owner's choice and stays; everything else is painted.
      function painted(f) { return !!P && !(f && f.dealer) && (!!(f && f.building) || !(f && (f.facade || f.architecture))); }
      // The front ready to paint: cleaned, with a building worked out for one that has none.
      function ready(f, name) { return P.ready(f, name); }
      function lookNow() {
        var l = (st.view && st.view.looks || {})[st.town || ''] || {}, W = { place: l.place || 'city', weather: l.weather || 'clear', hour: l.hour || 'dusk', follow: l.follow !== false };
        if (W.follow && sky) { W.weather = Live.weatherOf(sky.like); W.hour = sky.hour; }
        return W;
      }
      // Points the scene at this town's place and hour, asking the calendar the first time it is wanted.
      function light(look) {
        outside = look || lookNow(); el.setAttribute('data-hour', outside.hour); if (st.view) turnUp(); if (!live) return;
        live.set(outside.place, outside.weather, outside.hour);
        if (outside.follow && !skyAsked) { skyAsked = true; calendarSky(campaignId).then(function (s) { if (alive && s) { sky = s; if (!card.classList.contains('on')) light(); fit(true); } }); }
      }
      /* Sizes every building to one scale, the tallest filling the stage, and
         paints those near the viewer; the rest wait until they are walked to. */
      function fit(again) {
        if (!P || !st.view) return;
        var lots = [].slice.call(row.querySelectorAll('.ss-lot')), room = one ? (stage.clientWidth < 620 ? 330 : 440) : stage.clientWidth < 620 ? 280 : 350, tall = 0;
        lots.forEach(function (l) { var s = shopById(l.getAttribute('data-id')); l._f = painted(s.front) ? ready(s.front, s.name) : null; l._s = l._f && P.size(l._f.building); if (l._s) tall = Math.max(tall, l._s.h); });
        var k = Math.min(one ? .62 : .46, room / (tall || 1));
        if (one && lots[0] && lots[0]._s) k = Math.min(k, (stage.clientWidth - 24) / lots[0]._s.w); else if (one) k = .62;
        lots.forEach(function (l) {
          var man = l.querySelector('img[data-tall]');
          if (man) { var mh = Math.round(man.getAttribute('data-tall') * (one ? k * 1.05 : Math.max(k, .4) * 1.1) * 1.18); man.style.height = mh + 'px'; l.style.width = 'auto'; var dd = l.querySelector('.ss-door'); if (dd) { dd.style.left = '20%'; dd.style.width = '60%'; dd.style.top = '10%'; dd.style.height = mh * .8 + 'px'; } return; }
          if (!l._s) { l.style.width = '200px'; return; }
          var c = l.querySelector('.ss-pic'), w = Math.round(l._s.w * k), h = Math.round(l._s.h * k); l.style.width = Math.max(w, 120) + 'px'; c.style.width = w + 'px'; c.style.height = h + 'px';
          if (again || l._k !== k) { l._k = k; l._done = false; }
        });
        paintNear(); walkable();
      }
      function paintNear() {
        var box = row.getBoundingClientRect();
        [].forEach.call(row.querySelectorAll('.ss-lot'), function (l) {
          if (!l._s || l._done) return; var q = l.getBoundingClientRect(); if (q.left > box.right + box.width || q.right < box.left - box.width) return;
          var c = l.querySelector('.ss-pic'), d = Math.min(2, window.devicePixelRatio || 1), s = shopById(l.getAttribute('data-id')); l._done = true;
          c.width = Math.round(parseFloat(c.style.width) * d); c.height = Math.round(parseFloat(c.style.height) * d);
          P.draw(c, l._f, { name: s.name, shut: !st.view.open, place: outside.place, hour: outside.hour, weather: outside.weather }, function (a) { l._smoke = a.smoke; c.classList.add('on'); doorAt(l, a.hits); });
        });
      }
      // Lays the marker over the building's first door.
      function doorAt(l, hits) {
        var d = l.querySelector('.ss-door'), c = l.querySelector('.ss-pic'), f = l._f; if (!d || !f) return;
        var i = Math.max(0, f.building.street.map(function (k) { return /door|forge/.test(k); }).indexOf(true));
        var h = (hits || []).filter(function (q) { return q[0] === 'g' + i; })[0]; if (!h) return;
        d.style.left = c.offsetLeft + h[1] * c.offsetWidth + 'px'; d.style.top = c.offsetTop + h[2] * c.offsetHeight + 'px'; d.style.width = h[3] * c.offsetWidth + 'px'; d.style.height = h[4] * c.offsetHeight + 'px';
      }
      function chimneys() {
        var out = [], o = stage.getBoundingClientRect(); if (!st.view || !st.view.open) return out;
        [].forEach.call(row.querySelectorAll('.ss-lot'), function (l) { if (!l._smoke || !l._smoke.length) return; var q = l.querySelector('.ss-pic').getBoundingClientRect(); if (q.right < o.left || q.left > o.right) return; l._smoke.forEach(function (p) { out.push([q.left - o.left + p[0] * q.width, q.top - o.top + p[1] * q.height]); }); });
        return out;
      }
      function walkable() { var w = el.querySelectorAll('[data-walk]'), max = row.scrollWidth - row.clientWidth; w[0].hidden = row.scrollLeft < 4; w[1].hidden = row.scrollLeft > max - 4; }
      function onWalk() { walkable(); paintNear(); }
      if (Live && Live.street) live = Live.street({ host: stage, back: el.querySelector('.ss-sky'), front: el.querySelector('.ss-fall'), foot: function () { return el.querySelector('.ss-road').offsetHeight; }, still: calm, smoke: chimneys });
      row.addEventListener('scroll', onWalk, { passive: true });
      var ro = window.ResizeObserver ? new ResizeObserver(function () { clearTimeout(fitT); fitT = setTimeout(function () { if (alive) fit(); }, 100); }) : null;
      if (ro) ro.observe(stage);

      function shopById(id) {
        var all = (st.view && st.view.shops) || [];
        for (var i = 0; i < all.length; i++) if (all[i].id === id) return all[i];
        return null;
      }

      /* Pressing a storefront leans it toward the viewer, then follows the
         link. A modified click (new tab) is left to the browser. */
      function enter(a, e) {
        if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
        if (one && a.getAttribute('data-front') === one) { e.preventDefault(); if (!calm()) { a.classList.add('going'); setTimeout(function () { a.classList.remove('going'); }, 900); } document.dispatchEvent(new CustomEvent('shop:enter', { detail: { shop: one } })); return; }
        if (motionOff()) return;
        e.preventDefault();
        a.classList.add('going');
        setTimeout(function () { window.location.href = a.getAttribute('href'); }, 200);
      }

      var WALLS = ['#d7b98f', '#8d9098', '#b7cdb0', '#3b3561', '#a9b9c6', '#d9c7a3', '#c98b6b', '#5d6272'];
      var ACCENTS = ['#2f5d50', '#7a1f2b', '#1f4e79', '#3f6b4f', '#9a7b2f', '#5a2d2d', '#7a5a2a', '#4f6b55'];
      var NAMES = {
        style: { timber: 'Timber', stone: 'Stone', plaster: 'Plaster', painted: 'Painted' },
        awning: { none: 'None', plain: 'Plain', stripe: 'Striped' },
        sign: { hang: 'Hanging', board: 'Board', banner: 'Banner', carved: 'Carved', trade: 'Trade sign', lettered: 'Gilt letters', window: 'On the glass' },
        facade: { '': 'Built from parts', 'bridgekeeper-s-kitchen': 'Bridgekeeper’s Kitchen', 'flood-bell-station': 'Flood Bell Station', 'night-parcel-office': 'Night Parcel Office', 'quiet-foundry': 'Quiet Foundry', 'rooftop-seed-bank': 'Rooftop Seed Bank', 'salt-archive': 'Salt Archive', 'shutter-theatre': 'Shutter Theatre', 'skyline-survey-house': 'Skyline Survey House', 'the-returning-well': 'The Returning Well', 'threefold-bathhouse': 'Threefold Bathhouse' },
        closed: { shutters: 'Shutters', curtains: 'Curtains', boards: 'Boarded', board: 'Note', dark: 'Dark' },
        ware: { bottle: 'Potions', sword: 'Blades', scroll: 'Scrolls', gem: 'Gems', bread: 'Bread', shield: 'Shields', hammer: 'Tools', herb: 'Herbs' },
        layout: { '': 'Painted', market: 'Market house', canal: 'Canal house', corner: 'Corner shop' },
        roof: { hipped: 'Hipped', gable: 'Gabled', parapet: 'Flat' },
        windows: { sash: 'Sash', leaded: 'Leaded', plate: 'Plate glass' },
        entry: { arch: 'Arched', square: 'Square', double: 'Double' },
        masonry: { sandstone: 'Sandstone', brick: 'Brick', limewash: 'Limewash', timber: 'Half-timbered' },
        feature: { '': 'Nothing', chimney: 'Chimney', bell: 'Bell', glasshouse: 'Glasshouse', flags: 'Flags', steam: 'Steam' }
      };
      // The classic front can't draw the newer signs; switching back to it
      // swaps each for the nearest classic one.
      var CLASSIC_SIGN = { carved: 'board', trade: 'hang', lettered: 'board', window: 'board' };
      function A() { return window.ChronicleStorefrontArchitecture || null; }
      function seg(key, val, list) {
        return '<div class="ss-seg" role="group">' + (list || S.LISTS[key]).filter(Boolean).map(function (v) {
          return '<button type="button" data-k="' + key + '" data-v="' + v + '" aria-pressed="' + (v === val) + '">' + NAMES[key][v] + '</button>';
        }).join('') + '</div>';
      }
      /* segA picks one part of the building; layout also offers the classic
         front (""), and feature offers "Nothing". */
      function segA(key, val) {
        var list = key === 'layout' ? [''].concat(A().LISTS.layout) : A().LISTS[key];
        return '<div class="ss-seg" role="group">' + list.map(function (v) {
          return '<button type="button" data-a="' + key + '" data-v="' + v + '" aria-pressed="' + (v === (val || '')) + '">' + NAMES[key][v] + '</button>';
        }).join('') + '</div>';
      }
      function swatches(key, val, list) {
        return '<div class="ss-sw" role="group">' + list.map(function (c) {
          return '<button type="button" data-k="' + key + '" data-v="' + c + '" aria-pressed="' + (c === val) + '" aria-label="Colour ' + c + '" style="background:' + c + '"></button>';
        }).join('') +
          '<label class="ss-cust' + (val && list.indexOf(val) < 0 ? ' on" style="background:' + val : '') + '" title="Another colour"><span class="sr-only">Another colour</span>' +
          '<input type="color" data-c="' + key + '" value="' + (val || list[0]) + '"></label></div>';
      }
      function field(label, html) { return '<div class="ss-f"><span>' + label + '</span>' + html + '</div>'; }
      function section(title, html) { return '<section class="ss-sec"><h4>' + title + '</h4>' + html + '</section>'; }

      /* starts is the "Start from" strip: the classic front, then each preset,
         drawn with this shop's name. Picking one fills in the look; it is
         drawn once per opening, since redrawing fourteen buildings on every
         click would lag. */
      function starts(d) {
        var arch = A();
        var items = P ? P.SETS.map(function (p) { return { id: 'set:' + p.id, name: p.name, set: p }; }) : [{ id: 'classic', name: 'Classic street', front: classicOf(d.f) }];
        if (arch) arch.PRESETS.forEach(function (p) { items.push({ id: p.id, name: p.name, front: arch.applyPreset(d.f, p.id) }); });
        return '<div class="ss-f"><span>Start from</span><div class="ss-starts" role="group" aria-label="Start from">' + items.map(function (it) {
          var prev = JSON.parse(JSON.stringify(it.front || {}));
          prev.name = d.shop.name;
          return '<button type="button" class="ss-start" data-start="' + it.id + '" aria-pressed="' + (d.start === it.id) + '">' +
            '<span class="ss-thumb front" aria-hidden="true">' + (it.set ? CANVAS : S.draw(prev)) + '</span><span class="ss-start-nm">' + esc(it.name) + '</span></button>';
        }).join('') + '</div></div>';
      }
      function setById(id) { return P.SETS.filter(function (p) { return 'set:' + p.id === id; })[0]; }
      // The painted starting points draw themselves once the strip is in the page.
      function paintStarts() {
        if (P) [].forEach.call(card.querySelectorAll('.ss-start'), function (b) {
          var p = setById(b.getAttribute('data-start')), c = b.querySelector('.ss-pic'); if (!p || !c) return;
          var f = S.clean({ awning: p.awning ? 'plain' : 'none', awningColour: p.awning, lamp: true }); f.building = JSON.parse(JSON.stringify(p.b)); f.building.noSign = true;
          var z = P.size(f.building), k = Math.min(66 / z.w, 76 / z.h); c.style.width = z.w * k + 'px'; c.style.height = z.h * k + 'px'; c.width = Math.round(z.w * k * 2); c.height = Math.round(z.h * k * 2);
          P.draw(c, f, { hour: 'day' }, function () { c.classList.add('on'); });
        });
      }
      function classicOf(f) {
        var c = JSON.parse(JSON.stringify(f));
        delete c.architecture;
        c.facade = '';
        if (P) { c.building = P.usual(c, st.dressing.shop.name); return c; }
        if (CLASSIC_SIGN[c.sign]) c.sign = CLASSIC_SIGN[c.sign];
        return c;
      }
      function presetFor(facade) {
        var arch = A();
        if (!arch || !facade) return null;
        return arch.PRESETS.filter(function (p) { return p.replaces === facade; })[0] || null;
      }

      function closedSection(f) {
        return section('When it’s closed', seg('closed', f.closed) +
            (f.closed === 'shutters' ? swatches('shutterColour', f.shutterColour, ACCENTS) : '') +
            (f.closed === 'curtains' ? swatches('curtainColour', f.curtainColour, ACCENTS) : '') +
            (f.closed === 'board' ? '<input type="text" data-t="closedNote" maxlength="26" placeholder="Back soon" value="' + esc(f.closedNote) + '" aria-label="Note on the door">' : ''));
      }
      /* The square being changed: what stands there, its own colours, and what
         is on the roof above it. */
      function squareName(k) { return k.charAt(0) === 'g' ? 'Street level, ' + (+k.slice(1) + 1) : k.charAt(0) === 't' ? 'On the roof, ' + (+k.slice(1) + 1) : 'Floor ' + (+k.charAt(1) + 1) + ' up, ' + (+k.slice(3) + 1); }
      function listOf(k) { return k.charAt(0) === 'g' ? P.LISTS.street : k.charAt(0) === 't' ? P.LISTS.top : P.LISTS.upper; }
      function squareAt(b, k, v) {
        var i = +k.slice(-1), list = k.charAt(0) === 'g' ? b.street : k.charAt(0) === 't' ? b.top : b.upper[+k.charAt(1)];
        if (!list || i >= list.length) return undefined;
        if (v !== undefined) list[i] = v;
        return list[i];
      }
      function tiles(d) {
        var list = listOf(d.cell), now = squareAt(d.f.building, d.cell);
        return '<div class="ss-tiles" role="group" aria-label="' + squareName(d.cell) + '">' + Object.keys(list).map(function (k) {
          return '<button type="button" data-sq="' + k + '" aria-pressed="' + (k === now) + '"><i' + (k ? ' style="background-image:url(' + P.base + k + '.webp)' + (k.charAt(0) === 'w' ? ';background-size:46px;background-repeat:repeat' : '') + '"' : '') + '></i><span>' + list[k] + '</span></button>';
        }).join('') + '</div>';
      }
      function stepper(key, label, n, lo, hi) {
        return '<div class="ss-row2"><span>' + label + '</span><span class="ss-step"><button type="button" data-step="' + key + ':-1" aria-label="Fewer: ' + label.toLowerCase() + '"' + (n <= lo ? ' disabled' : '') + '>−</button><b>' + n + '</b><button type="button" data-step="' + key + ':1" aria-label="More: ' + label.toLowerCase() + '"' + (n >= hi ? ' disabled' : '') + '>+</button></span></div>';
      }
      // A colour that may also be left as the picture has it.
      function dye(key, val, list) { return swatches(key, val, list) + (val ? '<button type="button" class="ss-quiet" data-undye="' + key + '">As painted</button>' : ''); }
      function paintedControls(d) {
        var f = d.f, b = f.building, own = (b.own || {})[d.cell] || {}, up = d.cell.charAt(0) !== 't';
        return section(squareName(d.cell), '<p class="ss-note">Press any square of the building above to change it.</p>' + tiles(d) +
            field('Its own woodwork', dye('own.paint', own.paint, ACCENTS)) + (up ? field('Its own wall', dye('own.wall', own.wall, WALLS)) : '')) +
          section('Building', stepper('wide', 'Bays wide', b.street.length, 1, P.MAX.bays) + stepper('tall', 'Floors above', b.upper.length, 0, P.MAX.floors) +
            field('Roof', '<div class="ss-seg" role="group">' + Object.keys(P.LISTS.roof).map(function (k) { return '<button type="button" data-roof="' + k + '" aria-pressed="' + (k === b.roof) + '">' + P.LISTS.roof[k] + '</button>'; }).join('') + '</div>')) +
          section('Colours', field('Woodwork', dye('b.paint', b.paint, ACCENTS)) + field('Walls', dye('b.wall', b.wall, WALLS)) +
            field('Awning', seg('awning', f.awning) + (f.awning !== 'none' ? swatches('awningColour', f.awningColour, ACCENTS) : ''))) +
          section('Sign', '<label class="ss-row2"><span>Hang the sign</span><input type="checkbox" data-act="sign"' + (b.noSign ? '' : ' checked') + '></label>' +
            (b.noSign ? '' : field('Kind', seg('sign', { trade: 'hang', carved: 'board', window: 'lettered' }[f.sign] || f.sign, ['board', 'hang', 'banner', 'lettered'])) +
              field('Words on the sign', '<input type="text" data-t="words" maxlength="24" placeholder="' + esc(d.shop.name) + '" value="' + esc(f.words) + '">') +
              (f.sign === 'banner' ? field('Banner', swatches('trim', f.trim, ACCENTS)) : '') +
              (f.sign === 'hang' || f.sign === 'trade' ? field('Picture on the sign', '<select data-t="icon">' + S.LISTS.icon.map(function (v) { return '<option value="' + v + '"' + (v === f.icon ? ' selected' : '') + '>' + (v ? NAMES.ware[v] : 'None') + '</option>'; }).join('') + '</select>') : ''))) +
          section('Light', '<label class="ss-row2"><span>Light in the windows</span><input type="checkbox" data-act="lamp"' + (f.lamp ? ' checked' : '') + '></label>') +
          closedSection(f);
      }
      // One more or one fewer bay or floor; a new one copies its neighbour.
      function resize(d, what, by) {
        var b = d.f.building, drop = function (re) { Object.keys(b.own || {}).forEach(function (k) { if (re(k)) delete b.own[k]; }); };
        if (what === 'wide') {
          var n = b.street.length + by; if (n < 1 || n > P.MAX.bays) return;
          if (by > 0) { b.street.push('g_curios'); b.top.push(''); b.upper.forEach(function (u) { u.push(u[u.length - 1]); }); }
          else { b.street.pop(); b.top.pop(); b.upper.forEach(function (u) { u.pop(); }); drop(function (k) { return +k.slice(-1) >= n; }); }
        } else {
          if (b.upper.length + by < 0 || b.upper.length + by > P.MAX.floors) return;
          if (by > 0) b.upper.push((b.upper[b.upper.length - 1] || b.street.map(function () { return 'u_timberlow'; })).slice());
          else { b.upper.pop(); drop(function (k) { return k.charAt(0) === 'u' && +k.charAt(1) >= b.upper.length; }); }
        }
        if (squareAt(b, d.cell) === undefined) d.cell = 'g0';
      }
      // Colours of the building or of one square live inside it; the rest are the front's own.
      function setColour(d, key, v) {
        var b = d.f.building, p = key.split('.');
        if (p[0] === 'b') { if (v) b[p[1]] = v; else delete b[p[1]]; }
        else if (p[0] === 'own') { b.own = b.own || {}; var o = b.own[d.cell] || (b.own[d.cell] = {}); if (v) o[p[1]] = v; else delete o[p[1]]; if (!Object.keys(o).length) delete b.own[d.cell]; }
        else d.f[key] = v;
      }
      /* controls is everything below the strip; it is redrawn on each pick. */
      function controls(d) {
        var f = d.f, arch = A(), a = f.architecture;
        if (f.building) return paintedControls(d);
        if (f.facade) {
          var p = presetFor(f.facade);
          return '<p class="ss-note">This shop shows the fixed drawing of <b>' + esc(NAMES.facade[f.facade] || f.facade) + '</b>, which can’t be changed. ' +
            (p ? '<button type="button" class="ss-quiet" data-start="' + p.id + '">Switch to a copy you can change</button>' : 'Pick a starting point above to build one you can change.') + '</p>';
        }
        var signs = a ? S.LISTS.sign : S.LISTS.sign.filter(function (v) { return !CLASSIC_SIGN[v]; });
        return section('Building',
            (arch ? field('Shape', segA('layout', a && a.layout)) : '') +
            (a ? field('Roof', segA('roof', a.roof)) + field('On the roof', segA('feature', a.feature)) +
              field('Windows', segA('windows', a.windows)) + field('Door', segA('entry', a.entry)) +
              field('Walls', segA('masonry', a.masonry)) : field('Walls', seg('style', f.style)))) +
          section('Colours',
            field('Walls', swatches('colour', f.colour, WALLS)) +
            field('Trim', swatches('trim', f.trim, ACCENTS)) +
            field('Awning', seg('awning', f.awning) + (f.awning !== 'none' ? swatches('awningColour', f.awningColour, ACCENTS) : ''))) +
          section('Sign',
            field('Kind', seg('sign', f.sign, signs)) +
            field('Words on the sign', '<input type="text" data-t="words" maxlength="24" placeholder="' + esc(d.shop.name) + '" value="' + esc(f.words) + '">') +
            (f.sign === 'hang' || f.sign === 'trade' ? field('Picture on the sign', '<select data-t="icon">' + S.LISTS.icon.map(function (v) {
              return '<option value="' + v + '"' + (v === f.icon ? ' selected' : '') + '>' + (v ? NAMES.ware[v] : 'None') + '</option>';
            }).join('') + '</select>') : '')) +
          section('Shop window',
            field('In the window (up to three)', '<div class="ss-seg" role="group">' + S.LISTS.ware.map(function (w) {
              return '<button type="button" data-ware="' + w + '" aria-pressed="' + (f.wares.indexOf(w) >= 0) + '">' + NAMES.ware[w] + '</button>';
            }).join('') + '</div>') +
            '<label class="ss-row2"><span>Lamp by the door</span><input type="checkbox" data-act="lamp"' + (f.lamp ? ' checked' : '') + '></label>') +
          closedSection(f);
      }

      /* The card edits a copy (st.dressing.f); nothing is saved until Save.
         The header, preview and strip are built once; drawCard redraws the
         rest, so the strip keeps its scroll. */
      function shell() {
        var d = st.dressing;
        card.innerHTML =
          '<header><div><div class="ss-sub">Only you see this</div><h3>' + esc(d.shop.name) + '</h3></div>' +
          '<button type="button" class="ss-x" data-act="close" aria-label="Close">' + CLOSE + '</button></header>' +
          '<div class="ss-stick"><div class="ss-prev"><div class="front"></div></div>' +
          '<label class="ss-row2"><span>Show it closed</span><input type="checkbox" data-act="peek"></label></div>' +
          '<div class="ss-f"><span>On the street it is</span><div class="ss-seg ss-kind" role="group"><button type="button" data-kind="">A building</button><button type="button" data-kind="dealer">A dealer</button></div></div>' +
          '<div class="ss-startbox">' + starts(d) + '</div>' +
          '<div class="ss-ctl"></div><div class="ss-msg" role="status"></div><div class="ss-acts"></div>';
      }
      /* A dealer: who they are, whose door they stand by, and when. Who sees
         them is the page's own sharing, so the card says so and no more. */
      function dealerControls(d) {
        var m = d.f.dealer, near = st.view.shops.filter(function (s) { return s.id !== d.shop.id && !(s.front && s.front.dealer) && (s.townId || '') === (d.shop.townId || ''); });
        if (m.by && !near.some(function (s) { return s.id === m.by; })) near = near.concat({ id: m.by, name: 'The shop chosen before' });
        return section('Who they are', '<div class="ss-tiles ss-men" role="group" aria-label="Who they are">' + Object.keys(DEALERS).map(function (k) {
            return '<button type="button" data-man="' + k + '" aria-pressed="' + (k === m.figure) + '"><i style="background-image:url(' + art('d_' + k) + ')"></i><span>' + DEALERS[k].name + '</span></button>'; }).join('') + '</div>') +
          section('Where and when', field('Stands beside', '<select data-by>' + [{ id: '', name: 'Nobody, on their own' }].concat(near).map(function (s) { return '<option value="' + esc(s.id) + '"' + (s.id === (m.by || '') ? ' selected' : '') + '>' + esc(s.name) + '</option>'; }).join('') + '</select>') +
            field('Here', '<div class="ss-seg" role="group">' + Object.keys(WHEN).map(function (k) { return '<button type="button" data-when="' + k + '" aria-pressed="' + (k === m.when) + '">' + WHEN[k] + '</button>'; }).join('') + '</div>') +
            '<p class="ss-note">' + ({ night: 'They come while it is night on this street.', some: 'They come on about one day in three of your calendar. Without a calendar they come at night.', away: 'Players don’t see them on the street until you change this.' }[m.when] || 'They are always here.') + '</p>') +
          section('Who sees them', '<p class="ss-note">Only players who can open this shop’s page. Share the page with the players who know the dealer, and nobody else is told.</p>');
      }
      function drawCard() {
        var d = st.dressing, man = !!d.f.dealer;
        card.querySelector('.ss-ctl').innerHTML = man ? dealerControls(d) : controls(d);
        card.querySelector('.ss-startbox').hidden = man; card.querySelector('.ss-stick .ss-row2').hidden = man;
        [].forEach.call(card.querySelectorAll('[data-kind]'), function (b) { b.setAttribute('aria-pressed', String(!!b.getAttribute('data-kind') === man)); });
        card.querySelector('[data-act="peek"]').checked = !!d.peekShut;
        card.querySelectorAll('[data-start]').forEach(function (b) {
          if (b.classList.contains('ss-start')) b.setAttribute('aria-pressed', String(d.start === b.getAttribute('data-start')));
        });
        card.querySelector('.ss-msg').textContent = d.msg || '';
        card.querySelector('.ss-acts').innerHTML = '<button type="button" class="btn-secondary text-sm" data-act="close">Cancel</button>' +
          '<button type="button" class="btn-primary text-sm" data-act="save"' + (d.saving ? ' disabled' : '') + '>' + (d.saving ? 'Saving…' : 'Save') + '</button>';
        card.classList.toggle('wide', !!d.f.building);
        redrawPreview();
      }
      /* redrawPreview swaps only the picture, so typing keeps focus. */
      function redrawPreview() {
        var d = st.dressing, prev = JSON.parse(JSON.stringify(d.f));
        prev.name = d.shop.name;
        var box = card.querySelector('.ss-prev .front');
        if (d.f.dealer) { d.hits = null; box.innerHTML = '<img class="ss-man" alt="" src="' + art('d_' + d.f.dealer.figure) + '">'; return; }
        if (box.querySelector('.ss-man')) box.innerHTML = '';
        if (d.f.building) {
          if (!box.querySelector('.ss-pic')) box.innerHTML = '<canvas class="ss-pic" role="img"></canvas>';
          var c = box.querySelector('.ss-pic'), z = P.size(d.f.building), k = Math.min(260 / z.h, (card.clientWidth - 40) / z.w), q = Math.min(2, window.devicePixelRatio || 1), nw = Math.round(z.w * k * q), nh = Math.round(z.h * k * q);
          c.setAttribute('aria-label', 'Your building. Press a square to change it.'); c.style.width = z.w * k + 'px'; c.style.height = z.h * k + 'px'; if (c.width !== nw || c.height !== nh) { c.width = nw; c.height = nh; }
          P.draw(c, d.f, { name: d.shop.name, shut: !!d.peekShut, place: outside.place, hour: outside.hour, weather: outside.weather, mark: d.cell }, function (a) { d.hits = a.hits; c.classList.add('on'); });
          return;
        }
        box.innerHTML = S.draw(prev);
        box.classList.toggle('shut', !!d.peekShut);
      }
      /* keepFocus redraws, then puts focus back on the control just used. */
      function keepFocus(sel) {
        drawCard();
        var el = sel && card.querySelector(sel);
        if (el) el.focus({ preventScroll: true });
      }

      function draftOf(shop) {
        var f = shop.front || {}, plain = JSON.parse(JSON.stringify(f)); delete plain.dealer;
        var out = painted(plain) ? ready(plain, shop.name) : S.clean(plain);
        if (f.dealer) out.dealer = JSON.parse(JSON.stringify(f.dealer)); return out;
      }
      function openDress(id, from) {
        var shop = shopById(id);
        if (!shop) return;
        st.dressing = { shop: shop, f: draftOf(shop), cell: 'g0', from: from, peekShut: false, msg: '', start: '' };
        card.hidden = false;
        shell();
        drawCard();
        paintStarts();
        openCard();
      }
      function openCard() {
        if (window.Chronicle && Chronicle.modal) Chronicle.modal(card, { opener: null, escape: false, focus: false });
        requestAnimationFrame(function () { card.classList.add('on'); scrim.classList.add('on'); card.focus({ preventScroll: true }); });
      }
      function closeDress() {
        var d = st.dressing;
        st.dressing = null;
        if (d && d.look) light();
        card.classList.remove('on');
        scrim.classList.remove('on');
        setTimeout(function () { if (!st.dressing) card.hidden = true; }, motionOff() ? 0 : 220);
        if (d && d.from && d.from.isConnected) d.from.focus({ preventScroll: true });
      }
      function save() {
        var d = st.dressing;
        if (!d || d.saving) return;
        if (d.look) { saveLook(d); return; }
        var body = JSON.parse(JSON.stringify(d.f));
        delete body.name;
        delete body.refuseNote;
        d.saving = true; d.msg = '';
        drawCard();
        Chronicle.apiAction(base + '/' + encodeURIComponent(d.shop.id) + '/front', { method: 'PUT', body: body }).then(function (res) {
          d.shop.front = res.front;
          d.shop.saved = true;
          closeDress();
          render();
        }).catch(function (err) {
          d.saving = false;
          d.msg = (err && err.message) || 'The storefront could not be saved.';
          if (st.dressing === d) drawCard();
        });
      }
      /* pickStart lays a starting point over the draft. */
      function pickStart(id) {
        var d = st.dressing, arch = A();
        var p = P && setById(id);
        if (p) {
          d.f = classicOf(d.f); d.f.building = JSON.parse(JSON.stringify(p.b)); d.cell = 'g0';
          d.f.icon = p.ware; d.f.awning = p.awning ? 'plain' : 'none'; if (p.awning) d.f.awningColour = p.awning;
        } else if (id === 'classic') d.f = classicOf(d.f);
        else {
          var next = arch && arch.applyPreset(d.f, id);
          if (!next) return;
          d.f = next;
          delete d.f.building;
        }
        d.start = id;
      }
      /* pickPart changes one part of the building. Leaving the classic front
         starts from that shape's usual parts; changing shape keeps the rest. */
      function pickPart(key, v) {
        var d = st.dressing, arch = A();
        d.start = '';
        if (key === 'layout') {
          if (!v) { d.f = classicOf(d.f); return; }
          d.f.architecture = d.f.architecture ? Object.assign({}, d.f.architecture, { layout: v }) : arch.defaults(v);
          return;
        }
        if (!d.f.architecture) return;
        if (key === 'feature' && !v) delete d.f.architecture.feature;
        else d.f.architecture[key] = v;
      }
      /* What lies outside: this town's place, weather and hour, tried on the
         street itself while the card is open. */
      function openOutside(from) {
        var l = lookNow(), saved = (st.view.looks || {})[st.town || ''] || {};
        st.dressing = { look: { place: l.place, weather: saved.weather || 'clear', hour: saved.hour || 'dusk', follow: l.follow }, from: from, msg: '' };
        card.classList.remove('wide'); card.hidden = false; drawLook(); openCard();
        var O = window.ShopStreetPlaces; O.places.forEach(function (p) { Live.still(p[0], 'clear', 'dusk', function (u) { var i = card.querySelector('[data-place="' + p[0] + '"] i'); if (i && u) i.style.backgroundImage = 'url(' + u + ')'; }); });
      }
      function picker(key, label, list, now) { return field(label, '<select data-look="' + key + '">' + list.map(function (o) { return '<option value="' + o[0] + '"' + (o[0] === now ? ' selected' : '') + '>' + o[1] + '</option>'; }).join('') + '</select>'); }
      function drawLook() {
        var d = st.dressing, l = d.look, O = window.ShopStreetPlaces, town = st.towns.filter(function (t) { return t.id === st.town; })[0], keep = card.querySelector('.ss-places');
        card.innerHTML = '<header><div><div class="ss-sub">Only you see this</div><h3>Outside: ' + esc(town ? town.name : '') + '</h3></div><button type="button" class="ss-x" data-act="close" aria-label="Close">' + CLOSE + '</button></header>' +
          '<p class="ss-note">The street behind this card shows your choices as you make them.</p>' +
          field('Place', '<div class="ss-places-at"></div>') +
          '<label class="ss-row2"><span>Match the calendar’s weather and hour</span><input type="checkbox" data-look="follow"' + (l.follow ? ' checked' : '') + '></label>' +
          (l.follow && !sky ? '<p class="ss-note">There is no calendar to follow yet, so the choices below are used.</p>' : '') +
          (l.follow && sky ? '' : picker('weather', 'Weather', O.weathers, l.weather) + picker('hour', 'Hour', O.hours, l.hour)) +
          '<div class="ss-msg" role="status">' + esc(d.msg) + '</div><div class="ss-acts"><button type="button" class="btn-secondary text-sm" data-act="close">Cancel</button><button type="button" class="btn-primary text-sm" data-act="save"' + (d.saving ? ' disabled' : '') + '>' + (d.saving ? 'Saving…' : 'Save') + '</button></div>';
        if (!keep) { keep = document.createElement('div'); keep.className = 'ss-tiles ss-places'; keep.setAttribute('role', 'group'); keep.setAttribute('aria-label', 'Place'); keep.innerHTML = O.places.map(function (p) { return '<button type="button" data-place="' + p[0] + '"><i></i><span>' + p[1] + '</span></button>'; }).join(''); }
        [].forEach.call(keep.children, function (b) { b.setAttribute('aria-pressed', String(b.getAttribute('data-place') === l.place)); });
        card.querySelector('.ss-places-at').replaceWith(keep);
        var now = Object.assign({}, l); if (now.follow && sky) { now.weather = Live.weatherOf(sky.like); now.hour = sky.hour; } light(now); fit(true);
      }
      function saveLook(d) {
        d.saving = true; d.msg = ''; drawLook();
        Chronicle.apiAction(base + '/street/look?town=' + encodeURIComponent(st.town || ''), { method: 'PUT', body: d.look }).then(function (res) {
          st.view.looks = st.view.looks || {}; st.view.looks[st.town || ''] = res; closeDress(); fit(true);
        }).catch(function (err) { d.saving = false; d.msg = (err && err.message) || 'The street could not be saved.'; if (st.dressing === d) drawLook(); });
      }
      card.addEventListener('click', function (e) {
        var d = st.dressing;
        if (!d) return;
        var pic = !d.look && e.target.closest('.ss-prev .ss-pic');
        if (pic && d.hits) {
          var q = pic.getBoundingClientRect(), hx = (e.clientX - q.left) / q.width, hy = (e.clientY - q.top) / q.height;
          var hit = d.hits.filter(function (h) { return hx >= h[1] && hx <= h[1] + h[3] && hy >= h[2] && hy <= h[2] + h[4]; })[0];
          if (hit) { d.cell = hit[0]; drawCard(); }
          return;
        }
        var b = e.target.closest('button,input[type=checkbox]');
        if (!b) return;
        var act = b.getAttribute('data-act');
        if (act === 'close') { closeDress(); return; }
        if (act === 'save') { save(); return; }
        if (act === 'peek') { d.peekShut = b.checked; redrawPreview(); return; }
        if (b.hasAttribute('data-kind')) {
          if (b.getAttribute('data-kind')) d.f.dealer = d.man || d.f.dealer || { figure: 'pedlar', when: 'night' }; else { d.man = d.f.dealer || d.man; delete d.f.dealer; }
          keepFocus('[data-kind="' + b.getAttribute('data-kind') + '"]'); return;
        }
        if (b.hasAttribute('data-man')) { d.f.dealer.figure = b.getAttribute('data-man'); keepFocus('[data-man="' + d.f.dealer.figure + '"]'); return; }
        if (b.hasAttribute('data-when')) { d.f.dealer.when = b.getAttribute('data-when'); keepFocus('[data-when="' + d.f.dealer.when + '"]'); return; }
        if (act === 'sign') { if (b.checked) delete d.f.building.noSign; else d.f.building.noSign = true; keepFocus('[data-act="sign"]'); return; }
        if (b.hasAttribute('data-place')) { d.look.place = b.getAttribute('data-place'); drawLook(); return; }
        if (b.hasAttribute('data-sq')) { squareAt(d.f.building, d.cell, b.getAttribute('data-sq')); d.start = ''; keepFocus('[data-sq="' + b.getAttribute('data-sq') + '"]'); return; }
        if (b.hasAttribute('data-roof')) { d.f.building.roof = b.getAttribute('data-roof'); d.start = ''; keepFocus('[data-roof="' + d.f.building.roof + '"]'); return; }
        if (b.hasAttribute('data-undye')) { setColour(d, b.getAttribute('data-undye'), ''); d.start = ''; drawCard(); return; }
        var step = b.getAttribute('data-step');
        if (step) { resize(d, step.split(':')[0], +step.split(':')[1]); d.start = ''; keepFocus('[data-step="' + step + '"]'); return; }
        if (act === 'lamp') { d.f.lamp = b.checked; redrawPreview(); return; }
        var start = b.getAttribute('data-start');
        if (start) {
          pickStart(start);
          keepFocus(b.classList.contains('ss-start') ? '[data-start="' + start + '"].ss-start' : '.ss-start[aria-pressed="true"]');
          return;
        }
        var w = b.getAttribute('data-ware');
        if (w) {
          var at = d.f.wares.indexOf(w);
          if (at >= 0) d.f.wares.splice(at, 1);
          else if (d.f.wares.length < 3) d.f.wares.push(w);
          keepFocus('[data-ware="' + w + '"]');
          return;
        }
        var v = b.getAttribute('data-v');
        var part = b.getAttribute('data-a');
        if (part) { pickPart(part, v); keepFocus('[data-a="' + part + '"][data-v="' + v + '"]'); return; }
        var k = b.getAttribute('data-k');
        if (k) {
          setColour(d, k, v);
          if (k === 'closed') d.peekShut = true;
          else d.start = '';
          keepFocus('[data-k="' + k + '"][data-v="' + v + '"]');
        }
      });
      card.addEventListener('input', function (e) {
        var d = st.dressing;
        if (!d) return;
        var t = e.target.getAttribute('data-t'), c = e.target.getAttribute('data-c');
        if (c) { setColour(d, c, e.target.value.toLowerCase()); redrawPreview(); return; }
        if (!t) return;
        d.f[t] = e.target.value;
        redrawPreview();
      });
      // A colour from the picker marks its swatch row once the picker closes.
      card.addEventListener('change', function (e) {
        var l = st.dressing && st.dressing.look && e.target.getAttribute('data-look');
        if (l) { st.dressing.look[l] = l === 'follow' ? e.target.checked : e.target.value; drawLook(); var lf = card.querySelector('[data-look="' + l + '"]'); if (lf) lf.focus({ preventScroll: true }); return; }
        if (st.dressing && st.dressing.f && e.target.hasAttribute('data-by')) { if (e.target.value) st.dressing.f.dealer.by = e.target.value; else delete st.dressing.f.dealer.by; return; }
        var c = st.dressing && e.target.getAttribute('data-c');
        if (c) keepFocus('[data-c="' + c + '"]');
        else if (st.dressing && e.target.getAttribute('data-t') === 'icon') redrawPreview();
      });

      function onClick(e) {
        var t = e.target.closest('[data-town]');
        if (t && townsEl.contains(t)) {
          st.town = t.getAttribute('data-town');
          row.classList.add('out');
          setTimeout(function () { render(); row.classList.remove('out'); }, motionOff() ? 0 : 200);
          return;
        }
        var w = e.target.closest('[data-walk]');
        if (w) { row.scrollBy({ left: +w.getAttribute('data-walk') * row.clientWidth * .7, behavior: calm() ? 'auto' : 'smooth' }); return; }
        var o = e.target.closest('[data-outside]');
        if (o) { openOutside(o); return; }
        var g = e.target.closest('[data-dress]');
        if (g) { openDress(g.getAttribute('data-dress'), g); return; }
        var a = e.target.closest('[data-front]');
        if (a) { if (a._held) { e.preventDefault(); a._held = false; return; } enter(a, e); }
      }
      function onContext(e) {
        var a = canDress && e.target.closest('[data-front]');
        if (!a) return;
        e.preventDefault();
        openDress(a.getAttribute('data-front'), a);
      }
      var pressTimer = null;
      function onDown(e) {
        var a = canDress && e.pointerType !== 'mouse' && e.target.closest('[data-front]');
        if (!a) return;
        pressTimer = setTimeout(function () {
          a._held = true;
          a.classList.add('held');
          setTimeout(function () { a.classList.remove('held'); }, 250);
          openDress(a.getAttribute('data-front'), a);
        }, LONG_PRESS_MS);
      }
      function onUp() { clearTimeout(pressTimer); }
      function onKey(e) { if (e.key === 'Escape' && st.dressing) closeDress(); }

      el.addEventListener('click', onClick);
      el.addEventListener('contextmenu', onContext);
      el.addEventListener('pointerdown', onDown);
      el.addEventListener('pointerup', onUp);
      el.addEventListener('pointercancel', onUp);
      el.addEventListener('pointerleave', onUp);
      el.addEventListener('keydown', onKey);
      scrim.addEventListener('click', function () { closeDress(); });
      el._ssDestroy = function () {
        alive = false;
        clearTimeout(pressTimer); clearTimeout(fitT); if (ro) ro.disconnect(); if (live) live.destroy();
        el.removeEventListener('click', onClick);
        el.removeEventListener('contextmenu', onContext);
        el.removeEventListener('pointerdown', onDown);
        el.removeEventListener('pointerup', onUp);
        el.removeEventListener('pointercancel', onUp);
        el.removeEventListener('pointerleave', onUp);
        el.removeEventListener('keydown', onKey);
      };
      load();
    },
    destroy: function (el) {
      if (el._ssDestroy) el._ssDestroy();
    }
  });

  // Exposed for the unit tests.
  window.ChronicleShopStreet = { skySource: null, groupByTown: groupByTown, dealers: DEALERS, when: WHEN, dealerHere: dealerHere };
})();
