/**
 * picture_crop.js -- the page header picture, cropped as chosen.
 *
 * The token maker saves where the page picture is framed (the crop the
 * director or player picked). The header box is wide, so a plain centre crop
 * of a tall portrait cuts the head off. This fits the whole saved crop into
 * the box, centred, and lets the rest of the picture fill the sides where
 * there is any; past the picture's edge the card shows through. Where it
 * does, the box's parent gets --pic-l and --pic-r, the bare widths on each
 * side, so the Editor tab centres on the picture, not the box.
 *
 * Config (from data-* attributes):
 *   data-place - the saved crop, {img:{x,y,s}, fr:{x,y,w,h}} in the token
 *                maker's work units: img is the picture's centre and scale,
 *                fr the crop's centre and size. Empty when none is saved.
 *   data-entity-id - the page, so only a Hero stage save on it moves the crop.
 */
(function () {
  function num(v) { return typeof v === 'number' && isFinite(v); }

  // The crop in the picture's own pixels, or null when the numbers don't
  // describe a crop mostly on this picture (it was replaced since, say).
  function cropOf(place, iw, ih) {
    var i = place && place.img, f = place && place.fr;
    if (!i || !f || !num(i.x) || !num(i.y) || !num(i.s) || !num(f.x) || !num(f.y) || !num(f.w) || !num(f.h)) return null;
    if (i.s <= 0 || f.w <= 0 || f.h <= 0 || !iw || !ih) return null;
    var c = { x: (f.x - i.x) / i.s + iw / 2, y: (f.y - i.y) / i.s + ih / 2, w: f.w / i.s, h: f.h / i.s };
    var ox = Math.min(c.x + c.w / 2, iw) - Math.max(c.x - c.w / 2, 0);
    var oy = Math.min(c.y + c.h / 2, ih) - Math.max(c.y - c.h / 2, 0);
    if (ox <= 0 || oy <= 0 || ox * oy < 0.4 * c.w * c.h) return null;
    return c;
  }

  // Where the picture goes in a W x H box: scaled so the whole crop fits,
  // centred on it, then slid so no gap opens on a side the picture can cover.
  function layout(c, iw, ih, W, H) {
    var d = Math.min(W / c.w, H / c.h);
    var pw = iw * d, ph = ih * d;
    function axis(size, box, centre) {
      var at = box / 2 - centre * d;
      if (size >= box) return Math.min(0, Math.max(box - size, at));
      return Math.max(0, Math.min(box - size, at));
    }
    return { w: pw, h: ph, x: axis(pw, W, c.x), y: axis(ph, H, c.y) };
  }

  // The crop a Hero stage save on this page carries, or null when it saved no
  // picture crop (a token-only save keeps the header as it is).
  function savedPlace(detail, entityId) {
    var patch = detail && detail.patch, f = patch && patch.token_framing;
    if (!entityId || !detail || detail.entityId !== entityId || !f) return null;
    if (typeof f === 'string') { try { f = JSON.parse(f); } catch (e) { return null; } }
    return (f && f.picture && f.picture.place) || null;
  }

  Chronicle.register('picture-crop', {
    init: function (el, config) {
      var img = el.querySelector('img');
      var place = null;
      try { place = JSON.parse(config.place || ''); } catch (e) { place = null; }
      if (!img) return;
      var lastW = -1, lastH = -1;
      function fit() {
        var iw = img.naturalWidth, ih = img.naturalHeight, W = el.clientWidth, H = el.clientHeight;
        if (W === lastW && H === lastH) return;
        lastW = W; lastH = H;
        var c = place && cropOf(place, iw, ih), host = el.parentElement;
        if (host) { host.style.removeProperty('--pic-l'); host.style.removeProperty('--pic-r'); }
        if (!c || !W || !H) { img.removeAttribute('style'); el.removeAttribute('style'); return; }
        var p = layout(c, iw, ih, W, H);
        if (host) {
          host.style.setProperty('--pic-l', Math.max(0, Math.round(p.x)) + 'px');
          host.style.setProperty('--pic-r', Math.max(0, Math.round(W - p.x - p.w)) + 'px');
        }
        el.style.position = 'relative';
        el.style.overflow = 'hidden';
        img.style.cssText = 'position:absolute;max-width:none;object-fit:fill;width:' + p.w + 'px;height:' + p.h + 'px;left:' + p.x + 'px;top:' + p.y + 'px';
      }
      function refit() { lastW = lastH = -1; fit(); }
      el._pcLoad = refit;
      img.addEventListener('load', refit);
      if (img.complete) refit();
      // Only the box's own size matters; it writes nothing but the picture's
      // style, so it never feeds back into a resize.
      if (typeof ResizeObserver === 'function') {
        el._pcRo = new ResizeObserver(fit);
        el._pcRo.observe(el);
      }
      // The Hero stage announces its save on the document; the header takes
      // the new crop at once instead of keeping the old one until a reload.
      el._pcSaved = function (e) {
        var next = savedPlace(e.detail, config.entityId);
        if (!next) return;
        place = next;
        el.setAttribute('data-place', JSON.stringify(next));
        refit();
      };
      document.addEventListener('chronicle:token-saved', el._pcSaved);
    },
    destroy: function (el) {
      if (el._pcRo) el._pcRo.disconnect();
      if (el._pcSaved) document.removeEventListener('chronicle:token-saved', el._pcSaved);
      var img = el.querySelector('img');
      if (img && el._pcLoad) img.removeEventListener('load', el._pcLoad);
    },
    _savedPlace: savedPlace,
    _cropOf: cropOf,
    _layout: layout
  });
})();
