// ---------- Crit success: Burning seal ----------
// A seal of strange signs burns itself into the table round the die, ring by ring, flares once as the
// number lights, sheds embers, and cools to a dull red scar that fades.
import { dimmer, glowNumeral, registerCrit, smooth, spray, wave } from '../engine.js';
import { critScene, hump, once, paint, pictures } from './kit.js';

var P = await pictures('grim', ['seal']), HOT = '#ffd08a', SCAR = '#8a1c10';

// The seal's colour as it burns and cools: white-gold, a flare, then down through red.
function burn(L, t, a, b, c, d, e) {
  var flare = hump(t, a, b, c, d), cool = smooth(d, e, t);
  L.heat.set(HOT).lerp(L.scar, cool); L.u.uTint.value.copy(L.heat); L.u.uGain.value = 1.15 + 0.6 * flare - 0.4 * cool;
}

function fxSeal(st, die, fi) {
  var x = critScene(st, die, fi), s = x.s, c = x.c, t = 0, END = 4.6, state = {}, T = x.T;
  var dim = dimmer(st, c, 9 * s); x.own.push(dim);
  var seal = paint(x, P.seal, 5.6 * s, 'add', 0.015, 1); seal.uFloor.value = 0.2; seal.uRad.value = 0.9; seal.uSweep.value = 0;
  var L = { u: seal, heat: new T.Color(), scar: new T.Color(SCAR) };
  return { update: function (dt) {
    if (x.done) return false;
    t += dt; seal.uTime.value = t;
    dim.material.opacity = 0.5 * smooth(0, 0.5, t) * (1 - smooth(3.9, 4.6, t));
    seal.uSweep.value = smooth(0.25, 1.5, t); seal.uOp.value = 1 - smooth(3.6, 4.5, t); seal.uRot.value = 0.05 * t;
    burn(L, t, 1.5, 1.7, 1.9, 2.4, 3.8);
    if (t >= 1.6) once(state, 'embers', function () { st.fx.push(spray(st, { n: x.hd ? 200 : 80, colors: ['#ffb347', '#ff7a1a', '#ffe2a8'], size: s * 0.04, life: [0.8, 1.6], drag: 0.5, g: -0.8, blend: 'add',
      spawn: function (j, r) { var a = r() * 6.28, d = (1.6 + r() * 1.0) * s; return { p: [c.x + Math.cos(a) * d, 0.05, c.z + Math.sin(a) * d], v: [0, 0.6 + r() * 1.0, 0], delay: r() * 0.6 }; } }));
      st.fx.push(wave(st, { x: c.x, z: c.z }, '#ffb347', s * 0.6, s * 3, 0.7)); });
    if (t >= 1.7) once(state, 'lit', function () { glowNumeral(die, fi, HOT); });
    if (t >= END) { x.end(HOT); return false; }
    return true;
  } };
}

// The echo: a small seal burns round the die in one quick sweep and cools.
function fxSealEcho(st, die, fi) {
  var x = critScene(st, die, fi), s = x.s, t = 0, END = 2.0, lit = false, T = x.T;
  var seal = paint(x, P.seal, 2.6 * s, 'add', 0.015, 1); seal.uFloor.value = 0.2; seal.uRad.value = 0.9; seal.uSweep.value = 0;
  var L = { u: seal, heat: new T.Color(), scar: new T.Color(SCAR) };
  return { update: function (dt) {
    if (x.done) return false;
    t += dt; seal.uTime.value = t;
    seal.uSweep.value = smooth(0, 0.6, t); seal.uOp.value = 0.85 * (1 - smooth(1.4, 2.0, t));
    burn(L, t, 0.5, 0.6, 0.7, 0.9, 1.7);
    if (!lit && t >= 0.55) { lit = true; glowNumeral(die, fi, HOT); }
    if (t >= END) { x.end(HOT); return false; }
    return true;
  } };
}

registerCrit('seal', { name: 'Burning seal', kind: 'succ', what: 'A seal of strange signs burns itself into the table round the die, flares, and cools to a scar.',
  fx: fxSeal, beat: 1.6, peak: 2.5, echo: fxSealEcho, echoWhat: 'A small seal burns round the die in one quick sweep and cools.' });
