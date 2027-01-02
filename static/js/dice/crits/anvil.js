// Struck on the anvil: the 20 goes white hot on an anvil and a runed hammer strikes it three times.
import { registerCrit } from '../engine.js';
import { stage, echoStage, rnd, T, smooth, spray, spriteTex, tintDie, shadeDie, hump, clamp01, backOut, addMat, glowSprite, shade, decal, glowNumeral } from './stage3d.js';
import { PIC, cloud } from './fx3d.js';
import { V, canvasTex, loft } from './bodies.js';
function wear(seed) { return canvasTex(256, 256, function (g) { g.fillStyle = '#808080'; g.fillRect(0, 0, 256, 256); for (var i = 0; i < 900; i++) { var x = rnd() * 256, y = rnd() * 256, r = 2 + rnd() * 9, v = 90 + rnd() * 90 | 0, h = g.createRadialGradient(x, y, 0, x, y, r); h.addColorStop(0, 'rgba(' + v + ',' + v + ',' + v + ',.5)'); h.addColorStop(1, 'rgba(' + v + ',' + v + ',' + v + ',0)'); g.fillStyle = h; g.fillRect(x - r, y - r, r * 2, r * 2); } for (i = 0; i < 60; i++) { g.strokeStyle = rnd() < .5 ? 'rgba(220,220,220,.35)' : 'rgba(30,30,30,.4)'; g.lineWidth = .6 + rnd(); g.beginPath(); var a = rnd() * 256, b = rnd() * 256; g.moveTo(a, b); g.lineTo(a + (rnd() - .5) * 70, b + (rnd() - .5) * 70); g.stroke(); } }); }
var WEAR = wear(), RUNE = canvasTex(256, 256, function (g) { g.fillStyle = '#000'; g.fillRect(0, 0, 256, 256); g.strokeStyle = '#fff'; g.lineWidth = 9; g.lineCap = 'round'; g.beginPath(); g.arc(128, 128, 78, 0, 6.29); g.stroke(); g.lineWidth = 5; g.beginPath(); g.arc(128, 128, 96, 0, 6.29); g.stroke(); g.lineWidth = 11; g.beginPath(); g.moveTo(128, 66); g.lineTo(128, 190); g.moveTo(84, 104); g.lineTo(128, 146); g.lineTo(172, 104); g.moveTo(98, 170); g.lineTo(158, 170); g.stroke(); });
function bevel(w, h, d, b) { var s = new T.Shape(), x = w / 2 - b, z = d / 2 - b; s.moveTo(-x, -z); s.lineTo(x, -z); s.lineTo(x, z); s.lineTo(-x, z); var g = new T.ExtrudeGeometry(s, { depth: h - 2 * b, bevelEnabled: true, bevelSize: b, bevelThickness: b, bevelSegments: 2 }); g.translate(0, 0, -(h - 2 * b) / 2); g.rotateX(Math.PI / 2); return g; }
function hammer(x, s) {
  var steel = new T.MeshStandardMaterial({ color: '#707a8a', metalness: .9, roughness: .38, roughnessMap: WEAR, bumpMap: WEAR, bumpScale: 1.2, envMapIntensity: .6 }), gold = new T.MeshStandardMaterial({ color: '#d79a36', metalness: .95, roughness: .42, envMapIntensity: .8 }), wood = new T.MeshStandardMaterial({ color: '#4a2412', roughness: .6 });
  var P = new T.Group(), g = new T.Group(); P.add(g); x.add(P); var add = function (geo, m, px, py, pz) { var q = new T.Mesh(geo, m); q.position.set(px, py, pz); q.castShadow = q.receiveShadow = true; g.add(q); return q; };
  // The pivot is the hand; the head is L away along -x with its face pointing down.
  var L = 5.4 * s; add(bevel(1.7 * s, 1.5 * s, 1.6 * s, .16 * s), steel, -L, 0, 0); add(bevel(1.95 * s, .34 * s, 1.85 * s, .12 * s), gold, -L, -.86 * s, 0); add(bevel(1.95 * s, .34 * s, 1.85 * s, .12 * s), gold, -L, .86 * s, 0); add(bevel(1.5 * s, .24 * s, 1.4 * s, .1 * s), steel, -L, -1.1 * s, 0); add(bevel(1.5 * s, .24 * s, 1.4 * s, .1 * s), steel, -L, 1.1 * s, 0);
  var rm = addMat({ map: RUNE, color: '#ff8a2a', opacity: 0 }), rp = new T.Mesh(new T.PlaneGeometry(1.15 * s, 1.15 * s), rm); rp.rotation.set(-Math.PI / 2, 0, Math.PI / 2); rp.position.set(-L, 1.24 * s, 0); g.add(rp);
  var hd = add(new T.CylinderGeometry(.2 * s, .24 * s, L - .3 * s, 14), wood, -L / 2, 0, 0); hd.rotation.z = Math.PI / 2; for (var i = 0; i < 9; i++) { var r = add(new T.TorusGeometry(.235 * s, .045 * s, 6, 18), i % 4 ? wood : gold, -L * .34 + i * .24 * s, 0, 0); r.rotation.y = Math.PI / 2; } add(new T.SphereGeometry(.34 * s, 14, 10), gold, .1 * s, 0, 0);
  return { g: P, rune: rm, L: L };
}
var E0 = 1.55, HITS = [0, 1.35, 2.75], BEAT = E0 + .1;
var anvil = stage({ reach: 60, slow: 1, sub: 'STRUCK ON THE ANVIL', color: '#ffc070', ink: '#fff0c8', key: '#ffa050', e0: E0, dark: 1, life: 9.5, build: function (x) {
  var c = x.c, s = x.s, iron = new T.MeshStandardMaterial({ color: '#2e3238', metalness: .85, roughness: .5, roughnessMap: WEAR, bumpMap: WEAR, bumpScale: 2, envMapIntensity: 1.1 }), top = 1.0 * s, A = new T.Group(); x.add(A);
  var ad = function (g, px, py) { var q = new T.Mesh(g, iron); q.position.set(px, py, 0); q.castShadow = q.receiveShadow = true; A.add(q); };
  ad(bevel(3.6 * s, .55 * s, 2.1 * s, .1 * s), .1 * s, -.28 * s); ad(bevel(2.0 * s, .6 * s, 1.4 * s, .1 * s), .1 * s, -.7 * s); ad(bevel(3.0 * s, .3 * s, 2.3 * s, .08 * s), .1 * s, -.95 * s);
  var hn = loft([[0, 1.0, .27, 0], [.5, .86, .26, .01], [1.2, .52, .2, .05], [1.8, .2, .11, .12], [2.05, .02, .02, .15]], 18); hn.scale(s, s, s); hn.rotateY(Math.PI); ad(hn, -1.62 * s, -.28 * s);
  A.rotation.y = -.22; var face = x.fi, h = hammer(x, s), ang = .62;
  h.g.rotation.order = 'YXZ';
  var sh = x.add(shade(11 * s)); sh.position.set(c.x, .003, c.z); var glow = x.add(decal(spriteTex(T), 9 * s, true)); glow.material.color.set('#ff6a18'); glow.position.set(c.x, .006, c.z);
  var hot = x.add(new T.PointLight('#ff8a30', 0, 7 * s, 1.1)), halo = x.add(glowSprite('#ff7a20', 4 * s)), rim = x.add(new T.PointLight('#6aa8ff', 0, 40 * s, 1));
  var steam = cloud(x.st, { n: 26, tex: PIC.mist, color: '#8a94a4', center: .5, drag: 1.2, g: .3 * s, fade: .35, op: .34, spawn: function () { var a = rnd() * 6.283, v = (1.2 + rnd() * 2.4) * s; return { p: [c.x, 1.2 * s, c.z], v: [Math.cos(a) * v, (.4 + rnd()) * s, Math.sin(a) * v], size: (1 + rnd()) * s, grow: 2, life: 1.2 + rnd() * 1.2, delay: E0 + 3.2 + rnd() * .5, spin: rnd() - .5, f0: rnd() * 16, rate: 0 }; } }); x.drop(function () { steam.drop(); });
  function burst(p, n, pw) { x.fx(spray(x.st, { n: Math.round(n * 1.7), colors: ['#ffffff', '#fff0a8', '#ffb040', '#ff7a20'], size: s * .085, life: [.5, 1.7], drag: .7, g: 15, blend: 'add', spawn: function (j, r) { var a = r() * 6.283, v = (2 + r() * 7) * s * pw; return { p: [p.x, p.y, p.z], v: [Math.cos(a) * v, (1.5 + r() * 5) * s * pw, Math.sin(a) * v] }; } })); }
  return function (x) {
    var e = x.e, up = backOut(clamp01((x.t - .25) / .55)), dn = 1 - x.k, lift = top * up * (x.t > 1 ? 1 : 1) * (x.t > x.LIFE - 1.3 ? x.k : 1); A.position.set(c.x, lift, c.z); A.visible = lift > .02;
    A.scale.setScalar(Math.max(.01, Math.min(1, up + .2) * (x.t > x.LIFE - 1.3 ? .3 + .7 * x.k : 1)));
    // Heat climbs to white, each blow knocks some out, then the quench takes the rest.
    var heat = smooth(.5, E0 - .1, x.t) * (1 - .2 * smooth(0, .3, e)) * (1 - smooth(3.4, 4.1, e)), hit = 0, sq = 0; HITS.forEach(function (h0) { if (e >= h0) { hit += Math.exp(-(e - h0) * 9); sq += Math.exp(-(e - h0) * 8) * Math.cos((e - h0) * 34); } });
    x.die.group.position.y = x.rest + lift - .05 * s * hit; x.die.group.scale.set(1 + .07 * sq, 1 - .13 * sq, 1 + .07 * sq);
    // The swing: drawn back slowly, down fast, a small bounce, and away after the last.
    var sw = 1.25; for (var i = 0; i < 3; i++) { var d = e - HITS[i]; if (d > -.62 && d <= 0) { var q = 1 + d / .62; sw = i || d > -.4 ? (q < .55 ? .85 : .85 * (1 - Math.pow((q - .55) / .45, 2.2))) : .85; if (!i) sw = d < -.17 ? .85 : .85 * (1 - Math.pow((d + .17) / .17, 2.2)); } else if (d > 0 && (i === 2 || d < HITS[i + 1] - HITS[i] - .62)) sw = .85 * smooth(.03, .30, d) + (i > 1 ? .5 * smooth(.35, .9, d) : 0); }
    if (e < -.62 + 0) sw = .85 + .5 * (1 - smooth(-1.0, -.62, e));
    var inn = smooth(-1.0, -.45, e) * (1 - smooth(3.05, 3.65, e)), off = (1 - inn) * 9 * s, ux = Math.cos(ang), uz = Math.sin(ang);
    h.g.position.set(c.x + ux * (h.L + off), x.rest + lift + 2.12 * s, c.z + uz * (h.L + off)); h.g.rotation.set(0, -ang, -sw); h.g.visible = inn > .001; h.rune.opacity = .35 + .65 * clamp01(hit);
    HITS.forEach(function (h0, i) { if (e >= h0) x.once('h' + i, function () { burst(V(c.x, x.rest + lift + .5 * s, c.z), 150 + i * 90, .8 + i * .22); }); });
    var fl = Math.min(1, hit); hot.position.set(c.x, x.rest + lift + 1.7 * s, c.z + .3 * s); hot.intensity = x.k * (18 * heat + 6 * fl); glow.material.opacity = x.k * (.07 * heat + .05 * fl); halo.position.set(c.x, x.rest + lift, c.z); halo.material.opacity = .13 * heat + .12 * fl;
    tintDie(x.die, heat > .6 ? '#ff8a2a' : '#ff4a10', x.k * (1.9 * heat * heat + .5 * fl * heat) + .1 * smooth(3, 4, e) * x.k); shadeDie(x.die, 1 - .25 * heat);
    if (e > 3.1) x.once('n', function () { glowNumeral(x.die, x.fi, '#ffe08a', 1); }); steam.step(x.dt, x.k, false);
    sh.material.opacity = .75 * x.night; rim.position.set(c.x - 16 * s, 11 * s, c.z - 13 * s); rim.intensity = 34 * x.k * smooth(0, .8, x.t); x.key.distance = 40 * s; x.key.position.set(c.x - 9 * s, 17 * s, c.z + 8 * s); x.key.intensity = 95 * smooth(.2, 1, x.t) * x.k;
    if (x.t >= x.LIFE - .05) x.die.group.scale.setScalar(1);
  };
} });
var anvilEcho = echoStage(function (x) {
  var s = x.s, l = x.add(new T.PointLight('#ff8a30', 0, 5 * s, 1.2)), h = hammer(x, s * .8), hit0 = .85 + .18 * x.order, a = Math.atan2(x.p0.z - x.gc.z, x.p0.x - x.gc.x); if (Math.abs(x.p0.x + Math.cos(a) * 4 * s) > x.st.hw + 3 * s) a += 1.2;
  return function (x) { var heat = smooth(0, .6, x.t) * (1 - smooth(2.4, 3.6, x.t)), d = x.t - hit0, hit = d > 0 ? Math.exp(-d * 8) : 0, inn = smooth(hit0 - .7, hit0 - .25, x.t) * (1 - smooth(hit0 + .3, hit0 + .8, x.t)), sw = d < -.16 ? .9 : d < 0 ? .9 * (1 - Math.pow((d + .16) / .16, 2.2)) : .3 * smooth(0, .16, d) + smooth(.25, .8, d), off = (1 - inn) * 10 * s;
    h.g.position.set(x.p0.x + Math.cos(a) * (h.L + off), x.rest + 1.86 * s, x.p0.z + Math.sin(a) * (h.L + off)); h.g.rotation.order = 'YXZ'; h.g.rotation.set(0, -a, -sw); h.g.visible = inn > .001; h.rune.opacity = .35 + .6 * hit;
    if (d > 0) x.once('b', function () { x.fx(spray(x.st, { n: 110, colors: ['#ffffff', '#fff0a8', '#ffb040', '#ff7a20'], size: s * .05, life: [.4, 1.1], drag: .8, g: 15, blend: 'add', spawn: function (j, r) { var q = r() * 6.283, v = (2 + r() * 5) * s; return { p: [x.p0.x, x.rest + .7 * s, x.p0.z], v: [Math.cos(q) * v, (1 + r() * 4) * s, Math.sin(q) * v] }; } })); glowNumeral(x.die, x.fi, '#ffe08a', 1); });
    l.position.set(x.p0.x, 2.1 * s, x.p0.z); l.intensity = x.k * (16 * heat + 14 * hit); tintDie(x.die, '#ff6a18', x.k * (.75 * heat * heat + .25 * hit) + .05 * x.k); };
}, BEAT);
registerCrit('anvil', { name: 'Struck on the anvil', kind: 'succ', what: 'The 20 goes white hot on an anvil and a runed hammer strikes it three times, throwing sparks.', fx: anvil, beat: BEAT, peak: BEAT + 2, echo: anvilEcho, echoWhat: 'This die heats too and a smaller hammer strikes it once.' });
