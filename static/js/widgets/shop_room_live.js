/**
 * shop_room_live.js: what moves in the long shop room (shop_room_long.js).
 *
 * The room's bays are still pictures with their glass cut clear. Behind the
 * glass this draws the world outside: a place or another plane, its weather
 * and its hour. One small picture per place serves every window looking at it,
 * each showing its own part. Over the bays go the creatures living in them
 * and whatever drifts through the air.
 *
 * One clock drives it all, about thirty times a second, and only for what is
 * on screen. It rests while the page or the shop is out of sight. With motion
 * calm or off everything is still there, drawn once and standing still.
 *
 * Pictures come from static/img/shop, and only the ones this room needs are
 * read. A host serving them elsewhere sets ShopRoomLive.base.
 *
 * The Shops street (shop_street.js) shows the same places behind its houses.
 */
(function () {
  'use strict';
  var VW = 640, VH = 360, TAU = Math.PI * 2, LANDS = { city: 1, market: 1, coast: 1, desert: 1, forest: 1, mountains: 1, swamp: 1 }, PLANES = { far: 1, sea: 1, fey: 1, clock: 1 };
  var SKY = { day: ['#3f6f9f', '#8fb4c8', '#d3dcd8'], dusk: ['#27304f', '#7d5a70', '#dc9468'], night: ['#060a18', '#131c38', '#2b3656'] }, LIGHT = { day: '#d8d8d0', dusk: '#a07a78', night: '#3a4668' };
  // How much each weather greys the sky.
  var DIM = { storm: .62, rain: .45, fog: .35, snow: .3, cloudy: .22, dust: .5, ash: .55 };

  // ---- Pictures ----
  var PICS = {}, INKED = {}, waiting = [];
  function base() { return window.ShopRoomLive.base; }
  // A picture once it has been read; asked for again and again until then, null meanwhile.
  function pic(n) {
    if (PICS[n]) return PICS[n].ok ? PICS[n].im : null;
    var im = new Image(), p = PICS[n] = { im: im, ok: false };
    im.onload = function () { p.ok = true; waiting.slice().forEach(function (f) { f(); }); };
    im.src = base() + n + '.webp'; return null;
  }
  function canvas(w, h) { var c = document.createElement('canvas'); c.width = w; c.height = h; return c; }
  function rgb(h) { return [1, 3, 5].map(function (i) { return parseInt(h.slice(i, i + 2), 16); }); }
  // A colour faded out to itself; fading to clear black would leave a dark ring.
  function clear(h) { return 'rgba(' + rgb(h).join() + ',0)'; }
  function mix(a, b, k) { var x = rgb(a), y = rgb(b); return '#' + x.map(function (v, i) { return ('0' + Math.round(v + (y[i] - v) * k).toString(16)).slice(-2); }).join(''); }
  /* A white-on-black sheet of cloud as a coloured, see-through one, its top
     and bottom faded so it never ends in a straight line across the sky. */
  function sheet(n, col) {
    var key = n + col, i = pic('s_' + n); if (INKED[key]) return INKED[key]; if (!i) return null;
    var c = canvas(i.width, i.height), x = c.getContext('2d'); x.drawImage(i, 0, 0);
    var d = x.getImageData(0, 0, c.width, c.height), p = d.data, r = rgb(col), j, v, s;
    for (j = 0; j < p.length; j += 4) { v = p[j]; p[j + 3] = Math.min(255, v * 1.1); s = .55 + v / 255 * .45; p[j] = r[0] * s; p[j + 1] = r[1] * s; p[j + 2] = r[2] * s; }
    x.putImageData(d, 0, 0); fade(x, 0, c.height, [[0, 0], [.1, 1], [.55, 1], [1, 0]]);
    return (INKED[key] = c);
  }
  function fade(x, top, bottom, st) {
    var g = x.createLinearGradient(0, top, 0, bottom); st.forEach(function (q) { g.addColorStop(q[0], 'rgba(0,0,0,' + q[1] + ')'); });
    x.globalCompositeOperation = 'destination-in'; x.fillStyle = g; x.fillRect(0, 0, x.canvas.width, x.canvas.height); x.globalCompositeOperation = 'source-over';
  }

  // ---- The world outside one place's windows ----
  function World() { this.cv = canvas(VW, VH); this.x = this.cv.getContext('2d'); this.key = ''; this.t = 0; this.flash = 0; this.next = 2; this.bits = []; }
  World.prototype.set = function (place, weather, hour) {
    // There is no night market by day: it opens as the light goes.
    if (place === 'market' && hour === 'day') hour = 'dusk';
    var key = place + weather + hour; if (key === this.key) return;
    this.key = key; this.place = place; this.weather = weather; this.hour = hour; this.flash = 0; this.next = 1.5; this.built = false; this.seed();
  };
  // The parts that stand still: the sky's colours and stars, and the land in front of the clouds.
  World.prototype.build = function () {
    var P = this.place, W = this.weather, H = this.hour, dim = DIM[W] || 0, grey = H === 'night' ? '#0c1018' : H === 'dusk' ? '#4a4652' : '#717a82', i;
    var land = LANDS[P] ? P : P === 'shadow' ? 'forest' : '', stars = (H === 'night' && dim < .3) || P === 'astral';
    var plane = PLANES[P] ? pic('pl_' + P) : null, li = land ? pic('l_' + land) : null, vol = P === 'burning' ? pic('f_volcano') : null, milky = stars && !PLANES[P] ? pic('milky') : null;
    if ((PLANES[P] && !plane) || (land && !li) || (P === 'burning' && !vol) || (stars && !PLANES[P] && !milky)) return;
    this.built = true; this.plane = !!plane;
    var sky = W === 'dust' ? ['#6a4a2a', '#9a6a38', '#c08a4a'].map(function (c) { return mix(c, '#0c0a08', H === 'night' ? .7 : .1); }) : SKY[H].map(function (c) { return mix(c, grey, dim); });
    if (P === 'burning') sky = ['#140404', '#4a1208', '#b8481a']; if (P === 'shadow') sky = ['#0a0b0f', '#1c1f26', '#3c404a']; if (P === 'astral') sky = ['#05040f', '#120e2a', '#241c44'];
    var b = this.back = canvas(VW, VH), x = b.getContext('2d'), g = x.createLinearGradient(0, 0, 0, VH * .86); this.front = null;
    sky.forEach(function (c, j) { g.addColorStop(j / 2, c); }); x.fillStyle = g; x.fillRect(0, 0, VW, VH);
    if (plane) {
      x.drawImage(plane, 0, 0, VW, VH);
      if (H !== 'dusk') { x.globalCompositeOperation = H === 'night' ? 'multiply' : 'soft-light'; x.fillStyle = H === 'night' ? '#8088b0' : '#e8e4d8'; x.fillRect(0, 0, VW, VH); }
      return;
    }
    if (milky) {
      var as = P === 'astral', mw = canvas(VW, VH), m2 = mw.getContext('2d'); m2.drawImage(milky, 0, as ? -10 : -20, VW, as ? 350 : 190);
      fade(m2, as ? -40 : 0, as ? VH + 20 : 170, [[0, as ? 0 : 1], [.2, 1], [.5, 1], [1, 0]]);
      x.globalCompositeOperation = 'screen'; x.globalAlpha = as ? 1 : .5; x.drawImage(mw, 0, 0); x.globalAlpha = 1;
      for (i = 0; i < 150; i++) { var a = Math.random(), s = a > .93 ? 2 : 1.2; x.fillStyle = 'rgba(230,236,255,' + (a * a * .9).toFixed(2) + ')'; x.fillRect(Math.random() * VW, Math.random() * VH * .7, s, s); }
      x.globalCompositeOperation = 'source-over';
    }
    if (H !== 'day' && dim < .3 && LANDS[P]) {
      var n = H === 'night', my = n ? 158 : 180, r = n ? 13 : 17, h = x.createRadialGradient(440, my, 2, 440, my, r * 6);
      h.addColorStop(0, n ? 'rgba(214,224,255,.5)' : 'rgba(255,190,120,.7)'); h.addColorStop(1, n ? 'rgba(214,224,255,0)' : 'rgba(255,190,120,0)'); x.fillStyle = h; x.fillRect(0, 0, VW, VH);
      x.fillStyle = n ? '#e8ecf6' : '#ffdca8'; x.beginPath(); x.arc(440, my, r, 0, TAU); x.fill();
    }
    if (!land && P !== 'burning') return;
    // The land is tinted for the hour and kept to its own outline, then hazed toward the horizon.
    var f = this.front = canvas(VW, VH), y = f.getContext('2d'), m = canvas(VW, VH), q = m.getContext('2d');
    // The market stands close by, so it fills the view; the other lands lie far off.
    if (P === 'market') q.drawImage(li, 0, VH - VW * li.height / li.width * .62, VW, VW * li.height / li.width * .62);
    else if (land) q.drawImage(li, -60, VH - VW * 1.25 * li.height / li.width, VW * 1.25, VW * 1.25 * li.height / li.width);
    else {
      q.drawImage(vol, 230, VH - 190, 330, 330 * vol.height / vol.width); q.fillStyle = '#140a08'; q.beginPath(); q.moveTo(0, VH);
      for (i = 0; i <= 16; i++) q.lineTo(i * 40, VH - 26 - 16 * Math.sin(i * 1.7) * Math.sin(i * .6));
      q.lineTo(VW, VH); q.fill();
    }
    y.drawImage(m, 0, 0); y.globalCompositeOperation = 'multiply';
    y.fillStyle = P === 'shadow' ? '#1c1e26' : P === 'burning' ? '#5a2a1c' : P === 'market' ? (H === 'night' ? '#c2b4b8' : '#e6cfc0') : mix(LIGHT[H], W === 'dust' ? '#b07a40' : grey, dim * .7); y.fillRect(0, 0, VW, VH);
    y.globalCompositeOperation = 'destination-in'; y.drawImage(m, 0, 0); y.globalCompositeOperation = 'source-atop';
    if (W === 'snow' && land) { y.globalAlpha = .55; y.fillStyle = mix('#e8eef6', '#26304a', H === 'night' ? .55 : H === 'dusk' ? .3 : 0); y.fillRect(0, 0, VW, VH); }
    var hz = y.createLinearGradient(0, VH - 150, 0, VH - 40); hz.addColorStop(0, sky[2]); hz.addColorStop(1, clear(sky[2])); y.globalAlpha = .5; y.fillStyle = hz; y.fillRect(0, 0, VW, VH); y.globalAlpha = 1;
    if (P === 'city' && H !== 'day') for (i = 0; i < 60; i++) { y.fillStyle = 'rgba(255,190,96,' + (.4 + Math.random() * .5) + ')'; y.fillRect(Math.random() * VW, VH - 124 + Math.random() * 30, 1.8, 2.4); }
  };
  World.prototype.seed = function () {
    var n = { rain: 130, storm: 190, snow: 110, leaves: 16, petals: 22, ash: 60, dust: 50, magic: 34 }[this.weather] || 0, i;
    this.bits = []; for (i = 0; i < n; i++) this.bits.push({ x: Math.random() * VW, y: Math.random() * VH, z: .4 + Math.random() * .6, p: Math.random() * 7, k: i % 4 });
    this.bub = []; if (this.place === 'sea') for (i = 0; i < 26; i++) this.bub.push({ x: Math.random() * VW, y: Math.random() * VH, z: .3 + Math.random() * .7, p: Math.random() * 7 });
  };
  // A sheet of cloud sliding by, its ends meeting.
  World.prototype.drift = function (n, col, y, h, sp, a, mode) {
    var s = sheet(n, col), x = this.x; if (!s) return;
    var w = h * s.width / s.height, i = -((this.t * sp) % w + w) % w; x.save(); x.globalAlpha = a; if (mode) x.globalCompositeOperation = mode;
    for (; i < VW; i += w) x.drawImage(s, i, y, w + 1, h);
    x.restore();
  };
  // One leaf, petal or rock of the bits sheet, turning as it goes.
  World.prototype.bit = function (k, X, Y, s, rot, a) {
    var f = pic('f_bits'), x = this.x; if (!f) return; var q = f.width / 8;
    x.save(); x.globalAlpha = a; x.translate(X, Y); x.rotate(rot); x.scale(1, .35 + .65 * Math.abs(Math.cos(rot * 1.7))); x.drawImage(f, (k % 8) * q, Math.floor(k / 8) * q, q, q, -s / 2, -s / 2, s, s); x.restore();
  };
  World.prototype.draw = function (dt) {
    if (!this.key) return;
    if (!this.built) this.build(); if (!this.back || !this.built) return false;
    var me = this, x = this.x, W = this.weather, H = this.hour, P = this.place, t = this.t += dt, nt = H === 'night', i, a, g, dark;
    var cl = nt ? '#5a6684' : H === 'dusk' ? '#c8a09a' : '#f0f2f2', dk = nt ? '#2a3146' : H === 'dusk' ? '#6a5a68' : '#8a929a';
    x.drawImage(this.back, 0, 0);
    if (P === 'astral') { this.drift('aether', '#8a7af0', 20, 260, 5, .5, 'screen'); this.drift('aether', '#50c0d8', 120, 200, -4, .35, 'screen'); for (i = 0; i < 7; i++) this.bit(16 + i % 4, (i * 107 + t * (3 + i)) % 700 - 30, 90 + i * 34 + Math.sin(t * .4 + i) * 9, 26 + i * 5, t * .12 + i, .8); }
    else if (P === 'burning') { this.drift('storm', '#5a2416', -20, 190, 6, .8); g = x.createRadialGradient(395, 212, 4, 395, 212, 120); g.addColorStop(0, 'rgba(255,150,50,' + (.55 + .2 * Math.sin(t * 2.1) * Math.sin(t * 5)) + ')'); g.addColorStop(1, 'rgba(255,90,20,0)'); x.fillStyle = g; x.fillRect(0, 0, VW, VH); }
    else if (!this.plane) {
      if (W === 'clear' && !nt) this.drift('cumulus', cl, 20, 130, 3, .5);
      if (/^(cloudy|leaves|petals)$/.test(W)) { this.drift('cumulus', cl, -10, 170, 5, .85); this.drift('cumulus', dk, 60, 120, 8, .5); }
      if (/^(rain|snow|ash)$/.test(W)) { this.drift('overcast', dk, -20, 230, 5, .85); this.drift('cumulus', dk, 30, 150, 9, .6); }
      if (W === 'storm') { this.drift('storm', mix(dk, '#0a0c12', .35), -20, 250, 9, .95); this.drift('cumulus', mix(dk, '#0a0c12', .5), 10, 170, 16, .8); }
    }
    if (W === 'aurora') { x.save(); x.translate(0, Math.sin(t * .3) * 6); this.drift('aurora', '#58f0a8', 0, 230, 5, .75 + .2 * Math.sin(t * .7), 'screen'); this.drift('aurora', '#a868f0', -30, 200, -4, .5, 'screen'); x.restore(); }
    if (W === 'magic') { this.drift('aether', '#c870f0', 0, 240, 14, .55, 'screen'); this.drift('aether', '#50e0c0', 60, 200, -11, .4, 'screen'); }
    if (W === 'storm') this.lightning(dt);
    if (P === 'far') {
      this.drift('fog', '#4a7a6a', 90, 150, 6, .3, 'screen');
      // The eye in the far realm blinks now and then.
      a = Math.max(0, Math.sin(t * .23) - .93) * 14; if (a > 0) { x.fillStyle = 'rgba(40,46,52,' + Math.min(.9, a) + ')'; x.beginPath(); x.ellipse(448, 92, 46, 25, 0, 0, TAU); x.fill(); }
    }
    if (P === 'sea') this.under(dt);
    if (P === 'fey') for (i = 0; i < 26; i++) { a = .5 + .5 * Math.sin(t * 1.3 + i * 1.9); x.fillStyle = 'rgba(' + (i % 2 ? '170,230,255' : '220,180,255') + ',' + (a * .8).toFixed(2) + ')'; x.beginPath(); x.arc((i * 83 + Math.sin(t * .3 + i) * 26) % VW, 130 + (i * 47) % 200 + Math.cos(t * .5 + i) * 13, 1.5, 0, TAU); x.fill(); }
    if (P === 'clock') { this.drift('fog', '#c8a878', 40, 150, 9, .3); this.drift('fog', '#8a6a48', 190, 130, 14, .22); }
    if (this.front) x.drawImage(this.front, 0, 0);
    if (P === 'burning') { this.drift('flames', '#ff8a2a', VH - 84 + Math.sin(t * 3) * 2, 90, 4, .75, 'screen'); this.drift('flames', '#ffcf6a', VH - 60 + Math.sin(t * 4.4) * 2, 66, -5, .6, 'screen'); }
    if (P === 'shadow') {
      this.drift('ink', '#08080c', -10, 190, 5, .8); g = pic('f_ghosts');
      if (g) for (i = 0; i < 4; i++) { x.save(); x.globalAlpha = Math.max(0, Math.sin(t * .35 + i * 1.8)) * .75; x.drawImage(g, i * g.width / 8, 0, g.width / 8, g.height, (90 + i * 150 + t * 5) % 700 - 40, 210 + Math.sin(t * .5 + i) * 8, 70, 110); x.restore(); }
    }
    dark = nt ? '#4a5670' : '#c8ccd0';
    if (W === 'fog') { this.drift('fog', dark, 150, 210, 7, .9); this.drift('fog', nt ? '#38425a' : '#d8dadc', 60, 260, 12, .75); x.fillStyle = nt ? 'rgba(48,56,76,.35)' : 'rgba(190,196,200,.35)'; x.fillRect(0, 0, VW, VH); }
    else if (P === 'swamp' || P === 'shadow') this.drift('fog', dark, 150, 210, 7, .4);
    if (W === 'dust') { this.drift('dust', nt ? '#5a4226' : '#c89458', 90, 280, 60, .9); this.drift('dust', nt ? '#46321c' : '#b07c44', 10, 300, 90, .6); }
    if (W === 'ash' && P !== 'burning') this.drift('dust', '#2a2624', -40, 220, 12, .6);
    me.fall(dt); return true;
  };
  World.prototype.lightning = function (dt) {
    var x = this.x, b = pic('f_bolts'); this.next -= dt;
    if (this.next < 0) { this.next = 3 + Math.random() * 6; this.flash = 1; this.bolt = [Math.floor(Math.random() * 8), 40 + Math.random() * 500]; }
    if (this.flash <= 0) return;
    this.flash = Math.max(0, this.flash - dt * 2.4); x.fillStyle = 'rgba(190,205,255,' + (this.flash * (.6 + .4 * Math.sin(this.flash * 26)) * .45) + ')'; x.fillRect(0, 0, VW, VH);
    if (b) { x.save(); x.globalAlpha = Math.min(1, this.flash * 1.5); x.globalCompositeOperation = 'screen'; x.drawImage(b, this.bolt[0] * b.width / 8, 0, b.width / 8, b.height, this.bolt[1], -6, 150, 270); x.restore(); }
  };
  // Under the sea: a great shape passing far off, light falling through the water, and bubbles.
  World.prototype.under = function (dt) {
    var x = this.x, t = this.t, L = pic('f_levi'), i;
    if (L) { x.save(); x.globalAlpha = .34; x.globalCompositeOperation = 'multiply'; x.translate((t * 13) % 1000 - 220, 96 + Math.sin(t * .4) * 9); x.scale(-1, 1); x.drawImage(L, -200, 0, 200, 200 * L.height / L.width); x.restore(); }
    for (i = 0; i < 4; i++) { x.fillStyle = 'rgba(190,240,240,' + (.05 + .05 * Math.sin(t * .6 + i * 2)) + ')'; x.beginPath(); x.moveTo(200 + i * 60, 0); x.lineTo(236 + i * 60, 0); x.lineTo(250 + i * 95, VH); x.lineTo(150 + i * 95, VH); x.fill(); }
    this.bub.forEach(function (b) { b.y -= dt * 26 * b.z; if (b.y < -8) { b.y = VH + 8; b.x = Math.random() * VW; } x.strokeStyle = 'rgba(200,240,244,' + (.2 + b.z * .3) + ')'; x.beginPath(); x.arc(b.x + Math.sin(t * 2 + b.p) * 4, b.y, 1 + b.z * 3, 0, TAU); x.stroke(); });
  };
  // What falls or blows past.
  World.prototype.fall = function (dt) {
    var W = this.weather, x = this.x, t = this.t, me = this, v, s; if (!this.bits.length) return; x.save();
    if (W === 'rain' || W === 'storm') {
      v = W === 'storm' ? 620 : 460; s = W === 'storm' ? .3 : .12; x.strokeStyle = this.hour === 'day' ? 'rgba(226,236,244,.5)' : 'rgba(170,190,225,.42)'; x.lineWidth = 1.1; x.beginPath();
      this.bits.forEach(function (b) { b.y += v * dt * b.z; b.x += v * dt * b.z * s; if (b.y > VH) { b.y = -20; b.x = Math.random() * VW * 1.2 - VW * .2; } x.moveTo(b.x, b.y); x.lineTo(b.x + 17 * b.z * s, b.y + 17 * b.z); }); x.stroke();
    } else if (W === 'snow') { x.fillStyle = this.hour === 'night' ? '#b8c4dc' : '#fff'; this.bits.forEach(function (b) { b.y += 34 * dt * b.z; b.x += (Math.sin(t * .8 + b.p) * 12 + 7) * dt; if (b.y > VH + 4) { b.y = -4; b.x = Math.random() * VW; } x.globalAlpha = .3 + b.z * .6; x.beginPath(); x.arc((b.x + VW) % VW, b.y, b.z * 2.1, 0, TAU); x.fill(); }); }
    else if (W === 'leaves' || W === 'petals') { v = W === 'leaves'; this.bits.forEach(function (b) { b.y += (v ? 44 : 26) * dt * b.z; b.x += (v ? 74 : 24) * dt * b.z; if (b.y > VH + 12 || b.x > VW + 12) { b.y = Math.random() * VH * .6 - 20; b.x = -10; } me.bit((v ? 0 : 4) + b.k, b.x, b.y + Math.sin(t * 1.6 + b.p) * 9, (v ? 24 : 15) * b.z, t * 1.4 + b.p, .95); }); }
    else if (W === 'ash') this.bits.forEach(function (b, i) { b.y += (i % 3 ? 22 : -34) * dt * b.z; b.x += 12 * dt; if (b.y > VH) b.y = 0; if (b.y < 0) b.y = VH; x.globalAlpha = i % 3 ? .55 : .5 + .5 * Math.sin(t * 5 + b.p); x.fillStyle = i % 3 ? '#9a9490' : '#ff9a3c'; x.beginPath(); x.arc(b.x % VW, b.y, (i % 3 ? 1.5 : 1.2) * b.z, 0, TAU); x.fill(); });
    else if (W === 'dust') { x.strokeStyle = 'rgba(224,180,120,.3)'; x.beginPath(); this.bits.forEach(function (b) { b.x += 380 * dt * b.z; if (b.x > VW) { b.x = -30; b.y = Math.random() * VH; } x.moveTo(b.x, b.y); x.lineTo(b.x + 26 * b.z, b.y + 2); }); x.stroke(); }
    else if (W === 'magic') this.bits.forEach(function (b, i) { b.y -= 12 * dt * b.z; if (b.y < 0) { b.y = VH; b.x = Math.random() * VW; } x.globalAlpha = Math.max(0, Math.sin(t * 1.7 + b.p)); x.fillStyle = i % 2 ? '#e8a8ff' : '#90ffe0'; x.beginPath(); x.arc(b.x + Math.sin(t + b.p) * 12, b.y, 1.7 * b.z, 0, TAU); x.fill(); });
    x.restore();
  };

  /* The kind of weather a calendar day has, as one of the room's own. */
  function weatherOf(like) {
    var m = [[/thunder|lightning|hurricane|cyclone|tornado|storm-?surge|supercell/, 'storm'], [/snow|blizzard|sleet|hail|ice|frost/, 'snow'], [/sand|dust/, 'dust'], [/ash|ember|smoke|fire|erupt/, 'ash'], [/rain|drizzle|monsoon|shower/, 'rain'], [/storm/, 'storm'], [/fog|mist|haze/, 'fog'], [/aurora/, 'aurora'], [/petal|blossom/, 'petals'], [/leaves|leaf|wind|gale/, 'leaves'], [/aether|magic|arcane|wild|fey/, 'magic'], [/cloud|overcast/, 'cloudy']];
    for (var i = 0; i < m.length; i++) if (m[i][0].test(like)) return m[i][1];
    return 'clear';
  }

  // ---- Creatures ----
  // Where each stands in its bay: share of the width, height, size; the others fill the bay.
  var SPOT = { drake: [.5, 640, 250], mimic: [.5, 660, 180], eye: [.5, 210, 105] };
  var SAID = { drake: ['The sleeping drake', 'It snorts a few sparks and goes back to sleep.'], mimic: ['An old chest', 'That chest is not for sale.'], eye: ['A watching eye', 'It blinks, slowly. It was watching you first.'] };
  function spotOf(b, n, w) {
    var low = (b.life || []).filter(function (q) { return q === 'drake' || q === 'mimic'; }), i = low.indexOf(n), s = SPOT[n].slice(), x = low.length > 1 && i >= 0 ? (i ? .76 : .26) : s[0];
    if (b.kind === 'keeper') { if (i >= 0) { x = i ? .1 : .82; s[1] = i ? 655 : 508; s[2] *= .74; } else x = .82; }
    return [x * w, s[1], s[2]];
  }
  // A picture standing on its foot, bent like weed in slow water: little at the foot, most at the tip.
  function wave(x, im, X, foot, h, t, ph, flip) {
    if (!im) return; var s = h / im.height, n = 40, sh = im.height / n, i, u, dx;
    for (i = 0; i < n; i++) { u = 1 - i / n; dx = Math.pow(u, 1.6) * h * (.13 * Math.sin(t * .9 + ph + u * 2.4) + .05 * Math.sin(t * 2.1 + ph * 2 + u * 5)); x.save(); x.translate(X + dx, foot - h + i * sh * s); if (flip) x.scale(-1, 1); x.drawImage(im, 0, i * sh, im.width, sh, -im.width * s / 2, 0, im.width * s, sh * s + .8); x.restore(); }
  }

  var CSS = '.srl-view{z-index:0}.srl-bay>.srl-pic{z-index:1}.srl-bay>.srl-life{z-index:2;filter:brightness(.86) saturate(.92)}.srl-air{position:absolute;inset:0;width:100%;height:100%;z-index:4;pointer-events:none}.srl-flash{position:absolute;inset:0;z-index:2;pointer-events:none;background:#bccbff;mix-blend-mode:screen;opacity:0}';

  /* o: { stage, room, scroller(), bays(), viewOf(bay), themeOf(bay), still(), H, campaignId(), say(title, words) } */
  function attach(o) {
    if (!document.getElementById('srl-live')) { var st = document.createElement('style'); st.id = 'srl-live'; st.textContent = CSS; document.head.appendChild(st); }
    var worlds = {}, B = null, sky = null, acts = {}, T = 0, last = 0, slow = 0, worldAt = 0, raf = 0, paused = false, dead = false, onceT = 0, mouse = { x: 0, y: 0 }, air = [], airOf = '', puffs = [], k = 1;
    var fx = document.createElement('canvas'); fx.className = 'srl-air'; fx.setAttribute('aria-hidden', 'true'); o.stage.insertBefore(fx, o.stage.querySelector('.src-hint'));
    function calm() { return o.still(); }
    function outside() { var w = B.world; return w.follow && sky ? { weather: weatherOf(sky.like), hour: sky.hour } : { weather: w.weather, hour: w.hour }; }
    function world(place) { var w = worlds[place] || (worlds[place] = new World()), s = outside(); w.set(place, s.weather, s.hour); return w; }
    function readSky() {
      var C = window.ShopRoomCounter; if (!B || !B.world.follow || !C.liveSky) return;
      C.liveSky(o.campaignId()).then(function (s) { if (!dead && s) { sky = s; once(); } });
    }
    // Bays on screen, with how far each stands from the left edge of the view.
    function seen() {
      var r = o.stage.getBoundingClientRect(), L = Math.max(0, r.left), R = Math.min(window.innerWidth, r.right);
      return o.bays().filter(function (el) { if (!el._v) return false; var q = el.getBoundingClientRect(); el._x = q.left; return q.left < R && q.right > L; });
    }
    function views(list, dt) {
      var done = {}, vw = window.innerWidth;
      list.forEach(function (el) {
        var c = el.querySelector('.srl-view'), p = o.viewOf(el._b); if (!c || !el._box || p === 'drawn') return;
        var w = world(p); if (!done[p]) { done[p] = true; w.draw(dt); }
        if (!w.built) return;
        // Each window shows its own part of the view, sliding a little as you walk past.
        var a = c.width / c.height, zz = el._box[2] > .8 ? 1 : w.plane ? .86 : .6, sh = VH * zz, sw = sh * a; if (sw > VW * .9) { sw = VW * .9; sh = sw / a; }
        var mid = (el._x + c.offsetLeft + c.offsetWidth / 2) / vw - .5, sx = Math.max(0, Math.min(VW - sw, (VW - sw) * (.5 + mid * .75)));
        c.getContext('2d').drawImage(w.cv, sx, VH - sh, sw, sh, 0, 0, c.width, c.height);
        if ((el._b.life || []).indexOf('tent') >= 0) wave(c.getContext('2d'), pic('tent0'), c.width * .3, c.height * 1.05, c.height * .7, w.t, 1);
        var f = el.querySelector('.srl-flash'); if (f) f.style.opacity = (w.flash * .16).toFixed(3);
      });
    }
    function life(el, t) {
      var l = el.querySelector('.srl-life'), b = el._b; if (!l) return;
      var x = l.getContext('2d'), z = l.height / o.H, w = l.width / z; x.setTransform(z, 0, 0, z, 0, 0); x.clearRect(0, 0, w, o.H);
      function shadow(X, Y, r) { var g = x.createRadialGradient(0, 0, 0, 0, 0, r); g.addColorStop(0, 'rgba(0,0,0,.6)'); g.addColorStop(1, 'rgba(0,0,0,0)'); x.save(); x.translate(X, Y); x.scale(1, .13); x.fillStyle = g; x.fillRect(-r, -r, 2 * r, 2 * r); x.restore(); }
      function glow(X, Y, r, c, a) { var g = x.createRadialGradient(X, Y, 0, X, Y, r); g.addColorStop(0, c); g.addColorStop(1, 'rgba(0,0,0,0)'); x.save(); x.globalCompositeOperation = 'screen'; x.globalAlpha = a; x.fillStyle = g; x.fillRect(X - r, Y - r, 2 * r, 2 * r); x.restore(); }
      (b.life || []).forEach(function (n) {
        var s = SPOT[n] && spotOf(b, n, w), im, h, i, on = acts[b.id + n] > t;
        if (n === 'tent') [[.04, 400, 0], [.93, 470, 1]].concat(w > 420 ? [[.74, 260, 2]] : []).forEach(function (q, j) { wave(x, pic('tent' + (q[2] + b.id) % 4), q[0] * w, 706, q[1], t, b.id * 1.7 + j * 2.1, j === 1); });
        else if (n === 'drake') {
          im = pic('drake'); if (!im) return; h = s[2] * im.height / im.width; var br = Math.sin(t * 1.15), nx = s[0] + s[2] * .16, ny = s[1] - h * .24;
          shadow(s[0], s[1] - 4, s[2] * .56); x.save(); x.translate(s[0], s[1]); x.scale(1 - br * .004, 1 + br * .016); x.drawImage(im, -s[2] / 2, -h, s[2], h); x.restore();
          glow(nx, ny, 46, 'rgba(255,130,40,.9)', .28 + .22 * Math.max(0, br)); if (on ? Math.random() < .6 : br > .985 && Math.random() < .25) puff(el, nx, ny, 'smoke', 1);
        } else if (n === 'mimic') {
          im = pic(on ? 'mimic' : 'chest'); pic('mimic'); if (!im) return; var W = on ? s[2] * 1.12 : s[2], sh = !on && t % 9 > 8.4 ? Math.sin(t * 60) * 1.6 : 0; h = W * im.height / im.width;
          shadow(s[0], s[1] - 4, s[2] * .6); x.drawImage(im, s[0] + sh + (on ? Math.sin(t * 44) * 2.4 : 0) - W / 2, s[1] - h, W, h);
        } else if (n === 'eye') {
          im = pic('eye'); if (!im) return; var r = el.getBoundingClientRect(), kk = r.height / o.H, dx = (mouse.x - r.left) / kk - s[0], dy = (mouse.y - r.top) / kk - s[1], q = Math.max(1, Math.sqrt(dx * dx + dy * dy)); h = s[2] * im.height / im.width;
          var X = s[0] + dx / q * Math.min(26, q * .1) + Math.sin(t * .5) * 12, Y = s[1] + dy / q * Math.min(18, q * .1) + Math.sin(t * 1.4) * 11;
          glow(X, Y - 10, 90, 'rgba(150,110,255,.6)', .35); x.save(); x.translate(X, Y); x.rotate(Math.max(-.3, Math.min(.3, dx / 900))); if (dx > 0) x.scale(-1, 1); x.drawImage(im, -s[2] / 2, -h / 2, s[2], h);
          if (t % 5.3 > 5.12 || on) { x.fillStyle = '#4a3f4c'; x.beginPath(); x.ellipse(-s[2] * .2, -h * .255, s[2] * .15, h * .135, 0, 0, TAU); x.fill(); } x.restore();
        } else if (n === 'jelly') { im = pic('jelly'); if (im) [[.2, 210, 1, 0], [.62, 130, .7, 2], [.86, 300, .85, 4]].forEach(function (q) { var p = Math.sin(t * 1.5 + q[3]), W2 = 86 * q[2], X2 = q[0] * w + Math.sin(t * .22 + q[3]) * 34, Y2 = q[1] + Math.sin(t * .5 + q[3]) * 30 - Math.max(0, p) * 7, h2 = W2 * im.height / im.width; glow(X2, Y2 - h2 * .2, W2 * 1.1, 'rgba(120,200,255,.8)', .42 + .12 * p); x.save(); x.globalAlpha = .9; x.translate(X2, Y2); x.scale(1 + p * .05, 1 - p * .05); x.drawImage(im, -W2 / 2, -h2 / 2, W2, h2); x.restore(); }); }
        else if (n === 'moths') { im = pic('f_bits'); if (im) for (i = 0; i < 5; i++) { x.save(); x.translate(w * (.5 + .44 * Math.sin(t * (.21 + i * .03) + i * 2)), 230 + 150 * Math.sin(t * (.33 + i * .04) + i * 1.3) + Math.sin(t * 5 + i) * 5); x.rotate(Math.sin(t + i) * .5); x.scale(.2 + .8 * Math.abs(Math.sin(t * 9 + i * 2)), 1); x.drawImage(im, (4 + i % 4) * im.width / 8, im.width / 8, im.width / 8, im.width / 8, -16, -16, 32, 32); x.restore(); } }
        else if (n === 'ghost') { im = pic('f_ghosts'); if (im) for (i = 0; i < 3; i++) { var c = (t * .09 + i * .33) % 1; x.save(); x.globalCompositeOperation = 'screen'; x.globalAlpha = Math.sin(c * Math.PI) * .8; x.drawImage(im, (i * 2 + Math.floor(t * .09 + i * .33)) % 8 * im.width / 8, 0, im.width / 8, im.height, w * (.12 + .3 * i) + Math.sin(t * .5 + i) * 20, 470 - c * 300, 130, 195); x.restore(); } }
      });
    }
    // A breath of smoke or a scatter of sparks from a spot in a bay.
    function puff(el, X, Y, kind, n) {
      if (calm()) return; var r = el.getBoundingClientRect(), s = o.stage.getBoundingClientRect(), i, sm = kind === 'smoke';
      for (i = 0; i < n; i++) puffs.push({ x: r.left - s.left + X * k, y: r.top - s.top + Y * k, at: o.scroller().scrollLeft, vx: (Math.random() - .5) * (sm ? 14 : 150), vy: sm ? -18 - Math.random() * 14 : -60 - Math.random() * 120, a: 1, k: kind, r: 2 + Math.random() * 3 });
      if (puffs.length > 160) puffs.splice(0, puffs.length - 160);
    }
    var UP = { embers: .05, bubbles: .07, spores: -.012, magic: .015, dust: .004, flies: 0 }, MANY = { dust: 46, embers: 40, flies: 20, magic: 44, bubbles: 30, spores: 40 };
    function drawAir(dt, t) {
      var W = o.stage.clientWidth, h = o.stage.clientHeight, A = B.air, i, x = fx.getContext('2d'), s = o.scroller().scrollLeft;
      if (airOf !== A) { airOf = A; air = []; for (i = 0; i < (MANY[A] || 0); i++) air.push({ x: Math.random(), y: Math.random(), z: .5 + Math.random() * .9, p: Math.random() * 7 }); }
      if (!air.length && !puffs.length) { if (fx.width > 1) fx.width = fx.height = 1; return; }
      if (fx.width !== W || fx.height !== h) { fx.width = W; fx.height = h; } x.clearRect(0, 0, W, h);
      x.globalCompositeOperation = A === 'dust' || A === 'bubbles' ? 'source-over' : 'lighter';
      air.forEach(function (p, j) {
        p.y -= (UP[A] || 0) * dt * p.z; if (p.y < -.02) p.y = 1.02; if (p.y > 1.02) p.y = -.02;
        // Nearer motes pass faster as you walk.
        var X = (((p.x * W * 1.4 + Math.sin(t * .3 + p.p) * 26 - s * p.z) % (W + 40)) + W + 40) % (W + 40) - 20, Y = (p.y + Math.sin(t * .4 + p.p) * .02) * h, b = .5 + .5 * Math.sin(t * (A === 'flies' ? 1.4 : 2.2) + p.p * 3);
        if (A === 'bubbles') { x.strokeStyle = 'rgba(200,240,250,' + (.2 + p.z * .22) + ')'; x.beginPath(); x.arc(X, Y, 1.5 + p.z * 3, 0, TAU); x.stroke(); return; }
        x.fillStyle = 'rgba(' + { dust: '255,232,196,' + (.1 + b * .26), embers: '255,' + (120 + j % 5 * 18) + ',50,' + (.3 + b * .6), flies: '200,255,120,' + b * b * .95, magic: (j % 2 ? '220,130,255,' : '110,240,220,') + b * .8, spores: '150,240,190,' + (.15 + b * .4) }[A] + ')';
        x.beginPath(); x.arc(X, Y, (A === 'flies' ? 2 : A === 'dust' ? 1.1 : 1.5) * p.z, 0, TAU); x.fill();
        if (A === 'flies' || A === 'magic' || A === 'embers') { x.globalAlpha = .16; x.beginPath(); x.arc(X, Y, 6 * p.z, 0, TAU); x.fill(); x.globalAlpha = 1; }
      });
      puffs = puffs.filter(function (p) { return (p.a -= dt * (p.k === 'smoke' ? .45 : 1.1)) > 0; });
      puffs.forEach(function (p) {
        var sm = p.k === 'smoke'; p.x += p.vx * dt; p.y += p.vy * dt; if (sm) p.r += dt * 11; else p.vy += 260 * dt;
        x.globalCompositeOperation = sm ? 'source-over' : 'lighter'; x.fillStyle = sm ? 'rgba(150,146,150,' + (p.a * .16).toFixed(3) + ')' : 'rgba(255,206,110,' + p.a + ')';
        x.beginPath(); x.arc(p.x - (s - p.at), p.y, sm ? p.r : 1.8, 0, TAU); x.fill();
      });
      x.globalCompositeOperation = 'source-over';
    }
    // Whether anything in the room moves at all; a plain room keeps no clock running.
    function busy() { return !!B && (B.air !== 'none' || puffs.length > 0 || o.bays().some(function (el) { return el._box || (el._b.life || []).length; })); }
    function frame(now) {
      raf = 0; if (dead || paused || calm() || !busy()) return;
      raf = requestAnimationFrame(frame); var dt = Math.min(.1, (now - last) / 1000); last = now; slow += dt; if (slow < 1 / 31) return;
      var d = slow; slow = 0; T += d; if (document.hidden) return;
      var list = seen(); worldAt += d; if (worldAt > .045) { views(list, worldAt); worldAt = 0; }
      list.forEach(function (el) { life(el, T); }); drawAir(d, T);
    }
    function run() { if (!raf && !dead && !paused) { last = performance.now(); if (calm()) once(); else raf = requestAnimationFrame(frame); } }
    // With motion calm or off, everything is drawn once, standing still.
    function once() { if (dead || paused || !B) return; if (!calm()) { run(); return; } clearTimeout(onceT); onceT = setTimeout(function () { if (dead) return; var l = seen(); views(l, .01); l.forEach(function (el) { life(el, T || 1.2); }); drawAir(0, 1.2); }, 40); }
    function onMouse(e) { mouse.x = e.clientX; mouse.y = e.clientY; }
    waiting.push(once); document.addEventListener('pointermove', onMouse, { passive: true });
    o.stage.addEventListener('scroll', once, { passive: true, capture: true });
    var skyT = setInterval(function () { if (!paused) readSky(); }, 5 * 60 * 1000);
    return {
      room: function (b) { var was = B && B.world.follow; B = b; if (b.world.follow && !(was && sky)) readSky(); once(); },
      // Sizes a bay's view and creature layers to its picture.
      dress: function (el, scale) {
        k = scale; var W = el.offsetWidth, h = o.H * k, d = Math.min(1.5, window.devicePixelRatio || 1), c = el.querySelector('.srl-view'), l = el.querySelector('.srl-life'), f = el.querySelector('.srl-flash'), q = el._box, n = (el._b.life || []).length;
        if (q && !c) { c = document.createElement('canvas'); c.className = 'srl-view'; el.insertBefore(c, el.firstChild); f = document.createElement('span'); f.className = 'srl-flash'; el.appendChild(f); }
        if (!q && c) { c.remove(); if (f) f.remove(); }
        if (q) { c.style.cssText = 'left:' + (q[0] * W - 1) + 'px;top:' + (q[1] * h - 1) + 'px;right:auto;bottom:auto;width:' + (q[2] * W + 2) + 'px;height:' + (q[3] * h + 2) + 'px'; size(c, (q[2] * W + 2) * d, (q[3] * h + 2) * d); }
        if (n && !l) { l = document.createElement('canvas'); l.className = 'srl-life'; el.insertBefore(l, el.querySelector('.srl-spots')); }
        if (!n && l) l.remove(); if (n) size(l, W * d, h * d);
        run();
      },
      spots: function (el, box, scale) {
        var b = el._b; (b.life || []).forEach(function (n) {
          if (!SPOT[n]) return; var s = spotOf(b, n, el._w), h = s[2] * .75, e = document.createElement('button'); e.type = 'button'; e.className = 'srl-hot'; e.setAttribute('data-k', 'life:' + b.id + ':' + n); e.setAttribute('aria-label', SAID[n][0]);
          e.style.cssText = 'left:' + s[0] * scale + 'px;top:' + (n === 'eye' ? s[1] + h / 2 : s[1]) * scale + 'px;width:' + s[2] * .8 * scale + 'px;height:' + h * scale + 'px'; box.appendChild(e);
        });
      },
      press: function (key) {
        var m = /^life:(\d+):(\w+)$/.exec(key); if (!m) return; acts[m[1] + m[2]] = T + 1.5;
        var el = o.bays().filter(function (e) { return String(e._b.id) === m[1]; })[0]; if (el && m[2] === 'drake') { var s = spotOf(el._b, 'drake', el._w); puff(el, s[0] + s[2] * .16, s[1] - 40, 'gold', 16); }
        o.say(SAID[m[2]][0], SAID[m[2]][1]); once();
      },
      puff: function (el, x, y, n) { puff(el, x, y, 'gold', n); run(); },
      pause: function (on) { paused = on; if (on) { cancelAnimationFrame(raf); raf = 0; } else { readSky(); run(); } },
      destroy: function () { dead = true; cancelAnimationFrame(raf); clearTimeout(onceT); clearInterval(skyT); waiting = waiting.filter(function (f) { return f !== once; }); document.removeEventListener('pointermove', onMouse); fx.remove(); }
    };
    function size(c, w, h) { w = Math.round(w); h = Math.round(h); if (c.width !== w || c.height !== h) { c.width = w; c.height = h; } }
  }
  /* A small still of a place, for the builder's choices: cb gets an image address once its pictures are read. */
  function still(place, weather, hour, cb) {
    var w = new World(), n = 0; w.set(place, weather, hour); w.t = 5;
    (function go() { var ok = w.draw(.03), wait = Object.keys(PICS).some(function (p) { return !PICS[p].ok; }); if ((ok && !wait) || ++n > 40) { cb(ok ? w.cv.toDataURL('image/webp', .75) : ''); return; } setTimeout(go, 100); })();
  }
  /* The world behind the Shops street, and what falls in front of it. o: host
     (what it fills), back and front (two canvases in it), foot (how high the
     road is), still(), smoke() (where chimneys stand, in the host's pixels).
     Runs only while the street is on screen. */
  function street(o) {
    var w = new World(), fall = new World(), raf = 0, last = 0, acc = 0, T = 0, seen = true, dead = false, puffs = [], io = null, timer = 0;
    function size(c, W, h) { if (c.width !== W || c.height !== h) { c.width = W; c.height = h; } }
    function paint(dt) {
      var W = o.host.clientWidth, h = o.host.clientHeight, k = Math.min(1, 960 / W), g = (h - o.foot() + 4) * k, s, x = o.back.getContext('2d'), y = o.front.getContext('2d'); if (!W || !h) return;
      size(o.back, Math.round(W * k), Math.round(h * k)); size(o.front, Math.round(W * k), Math.round(h * k)); T += dt;
      if (!w.draw(dt)) return;
      s = Math.max(o.back.width / VW, g / VH); x.drawImage(w.cv, (o.back.width - VW * s) / 2, g - VH * s, VW * s, VH * s);
      y.clearRect(0, 0, o.front.width, o.front.height);
      var pots = o.smoke();
      if (dt && pots.length && puffs.length < 60 && Math.random() < .3) { var q = pots[Math.floor(Math.random() * pots.length)]; puffs.push({ x: q[0] * k, y: q[1] * k, r: 3 * k, a: .34 }); }
      var wind = { storm: 46, dust: 60, leaves: 26 }[w.weather] || 8;
      puffs = puffs.filter(function (p) { return (p.a -= dt * .07) > 0; });
      puffs.forEach(function (p) {
        p.y -= dt * 15; p.x += dt * wind; p.r += dt * 5; var G = y.createRadialGradient(p.x, p.y, 0, p.x, p.y, p.r);
        G.addColorStop(0, 'rgba(150,146,150,' + p.a.toFixed(3) + ')'); G.addColorStop(1, 'rgba(150,146,150,0)'); y.fillStyle = G; y.fillRect(p.x - p.r, p.y - p.r, p.r * 2, p.r * 2);
      });
      if (w.place === 'sea') return;
      fall.x.clearRect(0, 0, VW, VH); fall.t = w.t; fall.fall(dt); s = Math.max(o.front.width / VW, o.front.height / VH); y.drawImage(fall.cv, 0, 0, VW * s, VH * s);
      if (w.flash > 0) { y.fillStyle = 'rgba(190,205,255,' + (w.flash * .2).toFixed(3) + ')'; y.fillRect(0, 0, o.front.width, o.front.height); }
    }
    function frame(now) {
      raf = 0; if (dead || !seen || document.hidden || o.still()) return;
      raf = requestAnimationFrame(frame); acc += Math.min(.2, (now - last) / 1000); last = now; if (acc < .045) return; paint(acc); acc = 0;
    }
    function run() { if (dead || raf) return; if (o.still()) { clearTimeout(timer); timer = setTimeout(function () { if (!dead) paint(0); }, 40); return; } last = performance.now(); raf = requestAnimationFrame(frame); }
    if (window.IntersectionObserver) { io = new IntersectionObserver(function (es) { seen = es[es.length - 1].isIntersecting; if (seen) run(); }); io.observe(o.host); }
    waiting.push(run); document.addEventListener('visibilitychange', run); window.addEventListener('resize', run);
    return {
      set: function (place, weather, hour) { w.set(place, weather, hour); fall.set(place, weather, hour); run(); },
      redraw: run,
      destroy: function () { dead = true; cancelAnimationFrame(raf); clearTimeout(timer); if (io) io.disconnect(); waiting = waiting.filter(function (f) { return f !== run; }); document.removeEventListener('visibilitychange', run); window.removeEventListener('resize', run); }
    };
  }
  window.ShopRoomLive = { attach: attach, still: still, street: street, weatherOf: weatherOf, base: '/static/img/shop/' };
})();
