/**
 * ai_token_preview.js -- a token row on the AI review
 * (ai_workspace/import_review_records.templ, recordToken).
 *
 * The row ([data-ai-token]) carries the plan the server checked: the page,
 * its picture and the frame, colour and shape the AI picked. This widget
 * draws the token small beside the picture, with the token maker's own
 * frames (Chronicle.tokenMaker's kit), so what the reviewer sees is what is
 * saved.
 *
 * - Clicking the pair, or Enter, opens them larger in a card over the panel;
 *   hovering for 250 ms peeks the same card. Escape, a click elsewhere or
 *   scrolling closes it. Calm fades only, Off appears.
 * - On Apply, Chronicle.aiTokens.make(row) draws the token at full size,
 *   uploads it as a picture of the campaign and writes its id and placement
 *   into the row's rec_N_generated field; the server writes nothing without
 *   it (records/token_kind.go).
 */
(function () {
  'use strict';

  var SMALL = 112, LARGE = 480, HOVER_MS = 250, LEAVE_MS = 150, GAP = 6, MARGIN = 12;

  function plan(row) {
    try { return JSON.parse(row.getAttribute('data-ai-token') || ''); } catch (e) { return null; }
  }

  function motionOff() { return document.documentElement.getAttribute('data-motion') === 'off'; }

  // draw resolves { canvas, place } for a plan at px pixels, using the
  // picture link the server rendered (signed, same site).
  function draw(p, pictureURL, px) {
    var C = window.Chronicle;
    if (!p || !pictureURL || !C || !C.tokenMaker) return Promise.reject(new Error('no token maker'));
    return C.tokenMaker.ready().then(function (tm) {
      var K = tm.kit;
      return K.loadEngine().then(function (F) {
        return K.loadPicture(pictureURL).then(function (img) {
          if (!img) throw new Error('no picture');
          var place = F.place(img, 'token', 1), c = document.createElement('canvas');
          c.width = c.height = px;
          F.render(c.getContext('2d'), px, px, { img: img, place: place, frame: p.frame, colour: p.colour || '', shape: p.shape || 'round', name: p.name || '', still: true, t: 0 });
          return { canvas: c, place: place, kit: K };
        });
      });
    });
  }

  function pictureOf(row) {
    var w = row.querySelector('[data-widget="ai-token-preview"]');
    return w ? w.getAttribute('data-picture') || '' : '';
  }

  // make draws, uploads and records one row's token. It never rejects: a row
  // it could not make goes without, and the server says so.
  function make(row) {
    var out = row.querySelector('input[name$="_generated"]'), p = plan(row);
    if (!out || !p) return Promise.resolve();
    return draw(p, pictureOf(row), 512).then(function (d) {
      return d.kit.toBlob(d.canvas).then(function (blob) {
        return d.kit.upload({ campaignId: p.campaign, entityId: p.entity }, blob, 'token.png', 'entity_image', 'The token did not upload.');
      }).then(function (m) {
        out.value = JSON.stringify({ token: m.id, place: d.place });
      });
    }).catch(function () { out.value = ''; });
  }

  window.Chronicle = window.Chronicle || {};
  window.Chronicle.aiTokens = { make: make, draw: draw };

  function mount(el) {
    var row = el.closest('[data-ai-token]'), btn = el.querySelector('[data-token-open]');
    var small = el.querySelector('[data-token-small]'), p = row && plan(row), pic = el.getAttribute('data-picture') || '';
    if (!row || !btn || !small || !p) return null;
    var card = null, open = false, byHover = false, hoverT = 0, leaveT = 0, hideT = 0, big = null;

    draw(p, pic, SMALL).then(function (d) {
      small.getContext('2d').drawImage(d.canvas, 0, 0);
      small.classList.add('is-ready');
    }, function () { small.classList.add('is-failed'); });

    function bigToken() {
      big = big || draw(p, pic, LARGE).then(function (d) { return d.canvas; }, function () { return null; });
      return big;
    }

    function buildCard() {
      card = document.createElement('div');
      card.className = 'air-mapcard air-tokencard';
      card.setAttribute('role', 'dialog');
      card.setAttribute('aria-label', btn.getAttribute('aria-label').replace(/^See /, '').replace(/ larger$/, ''));
      card.hidden = true;
      var img = document.createElement('img');
      img.src = pic; img.alt = 'The picture'; img.className = 'air-tokencard-pic';
      var cv = document.createElement('canvas');
      cv.width = cv.height = LARGE; cv.className = 'air-tokencard-tok';
      cv.setAttribute('role', 'img'); cv.setAttribute('aria-label', 'The token, as it will be saved');
      card.appendChild(img); card.appendChild(cv);
      card.addEventListener('pointerenter', function () { clearTimeout(leaveT); });
      card.addEventListener('pointerleave', function () { if (byHover) leaveSoon(); });
      (el.closest('.air-main') || el.parentNode).appendChild(card);
      bigToken().then(function (c) { if (c) cv.getContext('2d').drawImage(c, 0, 0); });
    }

    function bounds() {
      var panel = el.closest('.ai-panel'), r = panel ? panel.getBoundingClientRect() : null;
      return r ? { left: r.left, right: Math.min(r.right, window.innerWidth), top: Math.max(0, r.top), bottom: Math.min(r.bottom, window.innerHeight) }
        : { left: 0, right: window.innerWidth, top: 0, bottom: window.innerHeight };
    }

    function place() {
      var a = btn.getBoundingClientRect(), b = bounds(), w = Math.min(520, b.right - b.left - 2 * MARGIN), h = w / 2 + 16;
      var below = b.bottom - MARGIN - (a.bottom + GAP), up = h > below && a.top - b.top > below;
      card.style.width = w.toFixed(0) + 'px';
      card.style.left = Math.max(b.left + MARGIN, Math.min(a.left, b.right - MARGIN - w)).toFixed(0) + 'px';
      card.style.top = (up ? a.top - GAP - h : a.bottom + GAP).toFixed(0) + 'px';
    }

    function show(hover) {
      clearTimeout(hoverT); clearTimeout(leaveT); clearTimeout(hideT);
      if (!card) buildCard();
      byHover = hover && !open;
      open = true;
      btn.setAttribute('aria-expanded', 'true');
      card.hidden = false;
      place();
      document.addEventListener('keydown', onKey, true);
      document.addEventListener('pointerdown', onAway, true);
      if (motionOff()) card.classList.add('is-in');
      else requestAnimationFrame(function () { requestAnimationFrame(function () { if (open) card.classList.add('is-in'); }); });
    }

    function hide(now) {
      clearTimeout(hoverT); clearTimeout(leaveT);
      if (!open) return;
      open = false; byHover = false;
      btn.setAttribute('aria-expanded', 'false');
      document.removeEventListener('keydown', onKey, true);
      document.removeEventListener('pointerdown', onAway, true);
      card.classList.remove('is-in');
      var c = card;
      if (now || motionOff()) c.hidden = true;
      else hideT = setTimeout(function () { c.hidden = true; }, 140);
    }

    function leaveSoon() { clearTimeout(leaveT); leaveT = setTimeout(function () { hide(false); }, LEAVE_MS); }
    function onKey(ev) { if (ev.key === 'Escape') { ev.stopPropagation(); hide(true); btn.focus(); } }
    function onAway(ev) { if (!el.contains(ev.target) && !(card && card.contains(ev.target))) hide(false); }
    function onClick(ev) { ev.preventDefault(); if (open && !byHover) hide(false); else show(false); }
    function onEnter(ev) { if (ev.pointerType !== 'touch' && !open) { clearTimeout(leaveT); hoverT = setTimeout(function () { show(true); }, HOVER_MS); } }
    function onLeave(ev) { if (ev.pointerType !== 'touch') { clearTimeout(hoverT); if (byHover) leaveSoon(); } }
    function onScroll() { hide(true); }

    btn.addEventListener('click', onClick);
    btn.addEventListener('pointerenter', onEnter);
    btn.addEventListener('pointerleave', onLeave);
    var scroller = el.closest('.ai-panel');
    if (scroller) scroller.addEventListener('scroll', onScroll, { passive: true });
    window.addEventListener('resize', onScroll);

    return function destroy() {
      hide(true);
      clearTimeout(hideT);
      btn.removeEventListener('click', onClick);
      window.removeEventListener('resize', onScroll);
      if (scroller) scroller.removeEventListener('scroll', onScroll);
      if (card) card.remove();
    };
  }

  var mounted = new WeakMap();
  if (window.Chronicle.register) {
    window.Chronicle.register('ai-token-preview', {
      init: function (el) { mounted.set(el, mount(el)); },
      destroy: function (el) { var d = mounted.get(el); if (d) d(); mounted.delete(el); }
    });
  }
})();
