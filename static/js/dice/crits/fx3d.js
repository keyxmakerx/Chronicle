// Shared pieces for the crits that wrap round the die in 3D. Nothing here moves the camera: every layer
// sits at a real depth round the die and is depth tested, so what is in front of the die covers it and
// what is behind it is hidden by it.
import { libs, smooth } from '../engine.js';
import { pictures } from './kit.js';

var L = await libs();
export var T = L.T;
// Light adds to what is under it but never to the canvas's cover, or its square shows over the page.
export var ADD = { blending: T.CustomBlending, blendSrc: T.SrcAlphaFactor, blendDst: T.OneFactor, blendSrcAlpha: T.ZeroFactor, blendDstAlpha: T.OneFactor };
export var PIC = await pictures('fx3d', ['flame', 'mist', 'feather']);

export function hump(t, a, b, c, d) { return smooth(a, b, t) * (1 - smooth(c, d, t)); }
export function at(die) { die.group.updateMatrixWorld(true); return new T.Vector3().setFromMatrixPosition(die.group.matrixWorld); }
// One frame of a 4x4 sheet on its own copy of the texture (the copies share one upload).
export function frameTex(tex) { var t = tex.clone(); t.repeat.set(0.25, 0.25); t.userData.shared = false; t.needsUpdate = true; return t; }
export function setFrame(t, f) { f = ((Math.floor(f) % 16) + 16) % 16; t.offset.set((f % 4) * 0.25, 0.75 - Math.floor(f / 4) * 0.25); }
export function once(ev, k, fn) { if (!ev.once[k]) { ev.once[k] = 1; fn(); } }

// A real light from the magic: it lights the dice and the table round them.
export function light(st, pos, color, range) {
  var l = new T.PointLight(color, 0, range, 1.2); l.position.set(pos.x, pos.y, pos.z); st.scene.add(l);
  return { l: l, drop: function () { st.scene.remove(l); } };
}

// A cloud of flipbook sprites, each with its own place in 3D round the die, its own speed, size and life.
// spawn(i) gives { p, v, size, grow, life, delay, spin, rate }. add: glow (fire) or cover (smoke).
export function cloud(st, o) {
  var list = [];
  for (var i = 0; i < o.n; i++) {
    var t = frameTex(o.tex), m = new T.SpriteMaterial({ map: t, color: o.color, transparent: true, opacity: 0, depthWrite: false, toneMapped: false });
    if (o.add) Object.assign(m, ADD); else m.alphaMap = t;
    var sp = new T.Sprite(m); sp.visible = false; if (o.center) sp.center.set(0.5, o.center); st.scene.add(sp);
    list.push({ sp: sp, t: t, q: o.spawn(i), age: 0, p: null, v: null });
  }
  var drag = o.drag == null ? 1.5 : o.drag, g = o.g || 0;
  return { list: list, step: function (dt, k, loop) {
    list.forEach(function (f, i) {
      var q = f.q; f.age += dt;
      var a = f.age - (q.delay || 0);
      if (a < 0) { f.sp.visible = false; return; }
      if (a > q.life) { if (!loop) { f.sp.visible = false; return; } f.q = o.spawn(i); f.q.delay = 0; f.age = 0; f.p = null; return; }
      if (!f.p) { f.p = new T.Vector3().fromArray(q.p); f.v = new T.Vector3().fromArray(q.v || [0, 0, 0]); }
      f.v.multiplyScalar(Math.exp(-drag * dt)); f.v.y += g * dt; f.p.addScaledVector(f.v, dt);
      var u = a / q.life, sz = q.size * (1 + (q.grow || 0) * u);
      f.sp.visible = true; f.sp.position.copy(f.p); f.sp.scale.set(sz * (o.aspect || 1), sz, 1);
      f.sp.material.opacity = k * (o.op || 1) * smooth(0, 0.12, u) * (1 - smooth(o.fade == null ? 0.55 : o.fade, 1, u));
      f.sp.material.rotation = (q.spin || 0) * a; setFrame(f.t, (q.f0 || 0) + a * (q.rate || 14));
    });
  }, drop: function () { list.forEach(function (f) { st.scene.remove(f.sp); f.t.dispose(); f.sp.material.dispose(); }); } };
}

// The moment's title, the one thing drawn flat: laid over the dice canvas, never over the rest of the
// page, and never catching a click. place: { bottom, still } for a crit that needs the card elsewhere,
// or held where it is.
export function titleCard(st, text, sub, color, fumble, place) {
  var cnv = st.canvas, host = (cnv && cnv.parentNode) || document.body, fixed = !cnv || getComputedStyle(cnv).position === 'fixed';
  var d = document.createElement('div');
  d.setAttribute('aria-hidden', 'true');
  d.style.cssText = (fixed ? 'position:fixed;' : 'position:absolute;') + 'left:0;right:0;bottom:' + ((place && place.bottom) || '7%') + ';text-align:center;pointer-events:none;z-index:901;font:700 clamp(24px,5vw,52px)/1 Cinzel,Georgia,serif;letter-spacing:.12em;-webkit-text-stroke:1px rgba(0,0,0,.6);color:' + color + ';text-shadow:0 0 18px ' + color + ',0 2px 0 #000;opacity:0';
  var big = document.createElement('div'), small = document.createElement('div');
  big.textContent = text; small.textContent = sub;
  small.style.cssText = 'font:600 13px/1.6 Inter,system-ui,sans-serif;letter-spacing:.3em;margin-top:8px;color:#e8e2f0;text-shadow:0 1px 2px #000';
  d.setAttribute('data-dice-title', '');
  d.appendChild(big); d.appendChild(small); host.appendChild(d);
  // The stage removes it if the throw ends before the crit does.
  if (st.overlays) st.overlays.push(d);
  return { set: function (u) {
    var a = smooth(0, 0.15, u) * (1 - smooth(0.85, 1, u)), sc = fumble ? 1 : 1 + 0.5 * Math.pow(1 - smooth(0, 0.18, u), 3);
    d.style.opacity = a; d.style.transform = 'translateY(' + (fumble && !(place && place.still) ? 24 * smooth(0.2, 1, u) : 0) + 'px) scale(' + sc + ')';
    if (fumble) d.style.filter = 'saturate(' + (1 - 0.8 * smooth(0.2, 0.8, u)) + ')';
  }, drop: function () { d.remove(); } };
}
