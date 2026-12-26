// Spun in silk: a great spider lets itself down on a thread, walks round the 1 and wraps it in web.
import { registerCrit } from '../engine.js';
import { stage, echoStage, rnd, T, smooth, out3, spriteTex, tintDie, shadeDie, hump, clamp01, shade, decal } from './stage3d.js';
import { V, body, canvasTex, loft, horn } from './bodies.js';
var FUR = canvasTex(512, 512, function (g) { g.fillStyle = '#120d10'; g.fillRect(0, 0, 512, 512); for (var i = 0; i < 9000; i++) { var x = rnd() * 512, y = rnd() * 512, v = rnd(); g.strokeStyle = v < .5 ? 'rgba(6,4,6,.6)' : v < .92 ? 'rgba(92,70,66,.35)' : 'rgba(190,150,130,.35)'; g.lineWidth = .8 + rnd(); g.beginPath(); g.moveTo(x, y); g.lineTo(x + (rnd() - .5) * 6, y + 5 + rnd() * 9); g.stroke(); } }, true);
// The mark on its back: a pale skull shape in blood red, down the middle of the lap.
var BACK = canvasTex(512, 512, function (g) { g.drawImage(FUR.image, 0, 0); g.globalCompositeOperation = 'lighter'; [-1, 1].forEach(function (d) { for (var i = 0; i < 6; i++) { var y = 130 + i * 48, w = 70 - i * 9; g.strokeStyle = 'rgba(205,30,22,.75)'; g.lineWidth = 13 - i; g.lineCap = 'round'; g.beginPath(); g.moveTo(256 + d * 8, y); g.quadraticCurveTo(256 + d * w * .7, y - 22, 256 + d * w, y + 26); g.stroke(); } }); var q = g.createLinearGradient(0, 80, 0, 430); q.addColorStop(0, 'rgba(230,60,30,.95)'); q.addColorStop(1, 'rgba(120,10,10,.3)'); g.fillStyle = q; g.beginPath(); g.ellipse(256, 240, 15, 170, 0, 0, 6.3); g.fill(); }, true);
function spider(x, s) {
  var fur = new T.MeshStandardMaterial({ map: FUR, bumpMap: FUR, bumpScale: 3, roughness: .62, metalness: .1, color: '#ffe6dc', envMapIntensity: 1.8 }), back = fur.clone(); back.map = BACK; back.emissiveMap = BACK; back.emissive = new T.Color('#ff3018'); back.emissiveIntensity = .5;
  var leg = new T.MeshStandardMaterial({ map: FUR, color: '#ffd8c4', envMapIntensity: 2.2, emissive: '#3a1a12', emissiveIntensity: .35, roughness: .38, metalness: .2, bumpMap: FUR, bumpScale: 2 }), claw = new T.MeshStandardMaterial({ color: '#2a0d08', roughness: .25, metalness: .3 });
  var B = new T.Group(); x.add(B); var add = function (g, m, p) { var q = new T.Mesh(g, m); q.position.set(p[0], p[1], p[2]); q.castShadow = q.receiveShadow = true; B.add(q); return q; };
  var ab = add(loft([[-1.95, .03, .03, .1], [-1.8, .35, .33, .1], [-1.25, .74, .66, .16], [-.7, .78, .68, .16], [-.2, .42, .4, .06], [0, .15, .15, 0]], 26), back, [0, .1, 0]);
  add(loft([[-.12, .16, .16, 0], [.1, .38, .28, 0], [.45, .46, .32, .02], [.8, .34, .26, .02], [.98, .12, .12, 0], [1.0, .02, .02, 0]], 20), fur, [0, 0, 0]);
  var eye = new T.MeshBasicMaterial({ color: '#ff3a18', toneMapped: false }); [[.86, .22, .10, .07], [.80, .26, .24, .045], [.68, .31, .13, .05], [.92, .12, .2, .035]].forEach(function (e) { [-1, 1].forEach(function (d) { add(new T.SphereGeometry(e[3], 10, 8), eye, [e[0], e[1], d * e[2]]).castShadow = false; }); });
  [-1, 1].forEach(function (d) { var f = add(horn(.5, .1, -.3, -d * .1), claw, [.92, -.05, d * .14]); f.rotation.z = -.25; });
  // Fine hairs that catch the light round the abdomen.
  var hg = [], i; for (i = 0; i < 420; i++) { var u = Math.acos(1 - 2 * rnd()), a = rnd() * 6.283, n = V(Math.cos(u), Math.sin(u) * Math.abs(Math.cos(a)), Math.sin(u) * Math.sin(a)), p = V(-1.0 + n.x * .9, .26 + n.y * .64, n.z * .74), t = p.clone().addScaledVector(n, .07 + rnd() * .06).add(V(-.05, 0, 0)); hg.push(p.x, p.y, p.z, t.x, t.y, t.z); }
  var lg = new T.BufferGeometry(); lg.setAttribute('position', new T.Float32BufferAttribute(hg, 3)); B.add(new T.LineSegments(lg, new T.LineBasicMaterial({ color: '#9a7a70', transparent: true, opacity: .32 })));
  var legs = []; for (i = 0; i < 8; i++) { var sd = i < 4 ? -1 : 1, k = i % 4; legs.push({ sd: sd, a: [.62, .22, -.28, -.78][k], L: [2.75, 2.35, 2.3, 2.95][k], hip: [.55, .38, .2, .05][k], ph: ((k + (sd > 0 ? 1 : 0)) % 2) * .5, m: x.add(body(26, 8, leg)), foot: null, from: null, u: 1 }); }
  var up = V(0, 1, 0);
  return { g: B, step: function (o) {
    // o: position, heading, scale, crouch, hanging (0 on the ground, 1 on the thread), t, moving, reach
    B.position.copy(o.p); B.rotation.set(0, -o.h, 0); B.rotation.z = (o.hang || 0) * -.35; B.scale.setScalar(s * o.k); ab.rotation.z = .05 * Math.sin(o.t * 3) + (o.dip || 0); B.updateMatrixWorld();
    legs.forEach(function (l, i) { var hip = V(l.hip, .02, l.sd * .3).applyMatrix4(B.matrixWorld), an = o.h + l.sd * (1.5708 - l.a), home = V(o.p.x + Math.cos(an) * l.L * s * o.k, .03 * s, o.p.z + Math.sin(an) * l.L * s * o.k);
      // Feet stay planted until the body has carried them too far, then step.
      var ph = ((o.walk || 0) * 1.0 + l.ph) % 1, swing = ph < .5, dirv = V(Math.cos(o.mh == null ? o.h : o.mh), 0, Math.sin(o.mh == null ? o.h : o.mh)), st = .62 * s * o.move, off = swing ? -1 + 4 * ph : 1 - 4 * (ph - .5), foot = home.clone().addScaledVector(dirv, off * st); foot.y += swing ? Math.sin(ph * 6.283) * .5 * s * o.move : 0;
      if (o.hang) { var curl = V(o.p.x + Math.cos(an) * 1.35 * s, o.p.y - .9 * s + .15 * s * Math.sin(o.t * 5 + i), o.p.z + Math.sin(an) * 1.35 * s); foot.lerp(curl, o.hang); }
      if (o.reach && l.a > .5) foot.lerp(o.reach.clone().add(V(-Math.sin(o.h) * l.sd * .42 * s, .1 * s * Math.sin(o.t * 6 + i * 2), Math.cos(o.h) * l.sd * .42 * s)), o.reachK);
      var d = foot.clone().sub(hip), L = d.length(), bend = Math.max(.35 * s, (1.35 * l.L * s - L) * .8), kn = hip.clone().addScaledVector(d, .36).addScaledVector(up, bend), an2 = hip.clone().addScaledVector(d, .78).addScaledVector(up, bend * .34);
      var q = new T.CatmullRomCurve3([hip, hip.clone().lerp(kn, .55).add(V(0, .05 * s, 0)), kn, an2, foot], false, 'centripetal'); l.m.set(function (w) { return q.getPoint(w); }, function (w) { var j = 1 + .28 * Math.exp(-Math.pow((w - .5) / .05, 2)) + .2 * Math.exp(-Math.pow((w - .76) / .04, 2)); return s * o.k * j * (.125 - .098 * w); }); });
  } };
}
var SILK = new T.MeshStandardMaterial({ color: '#9aa0ae', roughness: .5, metalness: 0, emissive: '#aab4cc', emissiveIntensity: .04, transparent: true, opacity: .92 }); SILK.userData.shared = 1;
function strands(curves, r, seg) { var pos = [], nor = [], idx = [], ends = []; curves.forEach(function (c) { var g = new T.TubeGeometry(c, seg, r * (.7 + rnd() * .7), 4), o = pos.length / 3; pos.push.apply(pos, g.attributes.position.array); nor.push.apply(nor, g.attributes.normal.array); for (var i = 0; i < g.index.count; i++) idx.push(g.index.array[i] + o); }); var g = new T.BufferGeometry(); g.setAttribute('position', new T.Float32BufferAttribute(pos, 3)); g.setAttribute('normal', new T.Float32BufferAttribute(nor, 3)); g.setIndex(idx); return g; }
// Loops round the die that keep off its number.
function wrap(x, s, n) { var cs = [], tries = 0; while (cs.length < n && tries++ < 4000) { var nx = V(rnd() - .5, (rnd() - .5) * .9, rnd() - .5).normalize(), off = (rnd() - .5) * 1.0, a = Math.abs(nx.x) > .9 ? V(0, 1, 0) : V(1, 0, 0), u = nx.clone().cross(a).normalize(), v = nx.clone().cross(u), rr = Math.sqrt(1 - off * off), pts = [], ok = true; for (var i = 0; i < 26; i++) { var t = i / 26 * 6.283, p = nx.clone().multiplyScalar(off).addScaledVector(u, Math.cos(t) * rr).addScaledVector(v, Math.sin(t) * rr), y = p.y; if (y > .875) { ok = false; break; } pts.push(p.multiplyScalar((.955 + .05 * rnd()) * s)); } if (!ok) continue; cs.push(new T.CatmullRomCurve3(pts, true)); }
  var g = strands(cs, .011 * s, 52), m = new T.Mesh(g, SILK.clone()); m.castShadow = true; return m; }
// The web on the table: spokes, then a sagging spiral.
function web(c, s, R, others) { var N = 17, sp = [], i, cs = [], rs = []; for (i = 0; i < N; i++) { var a = i / N * 6.283 + (rnd() - .5) * .16, r = R * (.78 + .32 * rnd()); rs.push([a, r]); cs.push(new T.LineCurve3(V(c.x + Math.cos(a) * .7 * s, .3 * s, c.z + Math.sin(a) * .7 * s), V(c.x + Math.cos(a) * r, .03 * s, c.z + Math.sin(a) * r))); }
  var g1 = strands(cs, .02 * s, 6), at = function (i, f) { var q = rs[(i + N * 10) % N], d = .7 * s + (q[1] - .7 * s) * f; return V(c.x + Math.cos(q[0]) * d, .3 * s + (.03 * s - .3 * s) * f, c.z + Math.sin(q[0]) * d); }, turns = 11; cs = [];
  for (var t = 0; t < turns; t++) for (i = 0; i < N; i++) { var f0 = .1 + .86 * (t + i / N) / turns, f1 = .1 + .86 * (t + (i + 1) / N) / turns, A = at(i, f0), B = at(i + 1, f1), M = A.clone().lerp(B, .5); M.x += (c.x - M.x) * .07; M.z += (c.z - M.z) * .07; M.y -= .03 * s; if (rnd() < .05) continue; cs.push(new T.QuadraticBezierCurve3(A, M, B)); }
  return [g1, strands(cs, .013 * s, 5)]; }
var E0 = 1.5, BEAT = E0 + 1.0;
var silk = stage({ reach: 60, slow: 1, sub: 'SPUN IN SILK', color: '#d8dce8', ink: '#ffffff', fumble: true, key: '#b8c8ff', e0: E0, dark: .92, life: 10.2, build: function (x) {
  var c = x.c, s = x.s, sp = spider(x, s * .92), a0 = Math.atan2(-c.z + 1, -c.x) + 2.2, R = 2.15 * s, W = web(c, s, 5.6 * s), wm = W.map(function (g) { var m = x.add(new T.Mesh(g, SILK.clone())); m.castShadow = true; m.frustumCulled = false; return m; }), wr = wrap(x, s, 80); x.add(wr); wr.frustumCulled = false;
  var th = x.add(new T.Mesh(new T.CylinderGeometry(.022 * s, .022 * s, 1, 5), SILK.clone())), pull = x.add(body(14, 4, SILK.clone())), sh = x.add(shade(12 * s)); sh.position.set(c.x, .003, c.z); var rim = x.add(new T.PointLight('#ff5a40', 0, 9 * s, 1.1)), cool = x.add(new T.PointLight('#9ab8ff', 0, 18 * s, 1));
  var T0 = E0 + .15, T1 = E0 + 3.3, TURN = 1.62 * 6.283, h0 = 0;
  return function (x) {
    var t = x.t, land = smooth(.15, E0, t), q = lin(T0, T1, t), go = q < .5 ? .5 * Math.pow(2 * q, 1.35) : 1 - .5 * Math.pow(2 * (1 - q), 1.35), a = a0 + TURN * go, mv = hump(t, T0 - .05, T0 + .2, T1 - .3, T1), P = V(c.x + Math.cos(a) * R, 0, c.z + Math.sin(a) * R), leave = smooth(x.LIFE - 1.3, x.LIFE - .1, t);
    var bob = .05 * s * Math.sin(t * 17) * mv; P.y = .72 * s + bob + (1 - land) * 13 * s + .25 * s * Math.exp(-Math.max(0, t - E0) * 5) * Math.sin(Math.max(0, t - E0) * 16) * (t > E0 ? -1 : 0); P.y += leave * 14 * s;
    // It walks sideways round the die with its spinnerets toward it, then turns to face what it caught.
    var face = smooth(T1 - .1, T1 + .55, t), tang = a + 1.5708, hd = tang + .35 * mv + (1.5708 - .0) * face * 1; h0 = hd;
    sp.step({ p: P, h: hd, mh: tang, k: 1, t: t, hang: Math.max(1 - smooth(E0 - .22, E0 + .06, t), leave), walk: go * 15 + face * 2, move: Math.max(mv, hump(t, T1 - .1, T1, T1 + .4, T1 + .6) * .6), reach: V(c.x, x.rest + .55 * s, c.z).addScaledVector(V(Math.cos(a), 0, Math.sin(a)), .82 * s), reachK: smooth(T1 + .45, T1 + 1.0, t) * (1 - leave), dip: .25 * mv * Math.sin(t * 13) });
    var on = 1 - smooth(E0 + .1, E0 + .5, t) + leave; th.visible = on > .01; th.material.opacity = .8 * Math.min(1, on); th.scale.y = 20 * s; th.position.set(P.x, P.y + 10 * s, P.z);
    // Web and wrapping grow with every step it takes.
    var n1 = wm[0].geometry.index.count, n2 = wm[1].geometry.index.count, n3 = wr.geometry.index.count, k = Math.min(1, x.k); wm[0].geometry.setDrawRange(0, Math.floor(n1 * smooth(E0 + .05, E0 + .9, t) / 3) * 3); wm[1].geometry.setDrawRange(0, Math.floor(n2 * lin(E0 + .35, T1 + .1, t) / 3) * 3); wr.geometry.setDrawRange(0, Math.floor(n3 * lin(E0 + .3, T1, t) / 3) * 3); wm.forEach(function (m) { m.material.opacity = .85 * k; }); wr.material.opacity = .95 * k;
    var tl = V(-1.75 * .92 * s, .15 * s, 0).applyAxisAngle(V(0, 1, 0), -hd).add(P), hit = V(c.x + Math.cos(a - .5) * .9 * s, x.rest + .3 * s * Math.sin(t * 9), c.z + Math.sin(a - .5) * .9 * s); pull.set(function (w) { return tl.clone().lerp(hit, w); }, function () { return .02 * s * mv + 1e-5; });
    // The die fights it, less and less.
    var fight = hump(t, E0 + .3, E0 + .6, T1 - .6, T1 + .8) + .35 * hump(t, T1 + 1.5, T1 + 1.6, T1 + 1.8, T1 + 2.0), d = x.die.group; d.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromEuler(new T.Euler(.09 * fight * Math.sin(t * 23), .16 * fight * Math.sin(t * 15), .09 * fight * Math.sin(t * 27 + 1)))); d.updateMatrixWorld(); wr.position.copy(d.position); wr.quaternion.copy(d.quaternion).multiply(x.q0.clone().invert());
    shadeDie(x.die, 1 - .4 * smooth(E0 + .5, T1, t)); sh.material.opacity = .55 * x.night; rim.position.set(P.x, P.y + 1.6 * s, P.z); rim.intensity = 12 * x.night * (1 - leave); cool.position.set(c.x - 5 * s, 4 * s, c.z - 5 * s); cool.intensity = 34 * x.k; x.key.position.set(c.x + 2.8 * s, 5.0 * s, c.z - 3 * s); x.key.intensity = 50 * x.night;
  };
} });
function lin(a, b, t) { return clamp01((t - a) / (b - a)); }
var silkEcho = echoStage(function (x) {
  var s = x.s, wr = wrap(x, s, 55), to = x.clearTo(x.p0.clone().addScaledVector(x.dir, -Math.max(0, x.dist - 4.4 * s) * .75)), ln = [0, 1, 2].map(function () { return x.add(body(18, 4, SILK.clone())); }); x.add(wr); wr.frustumCulled = false;
  return function (x) { var out = smooth(0, .3, x.t), u = smooth(.75, 2.3, x.t), tug = Math.pow(Math.max(0, Math.sin(u * 9.4)), 2), P = x.p0.clone().lerp(to, u), d = x.die.group; P.y = x.rest; d.position.copy(P); d.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromAxisAngle(x.side, .22 * hump(x.t, .8, 1, 2, 2.6) * (.4 + tug))); d.updateMatrixWorld();
    wr.position.copy(P); wr.quaternion.copy(d.quaternion).multiply(x.q0.clone().invert()); wr.geometry.setDrawRange(0, Math.floor(wr.geometry.index.count * lin(.3, 2.0, x.t) / 3) * 3); wr.material.opacity = .95 * x.k;
    ln.forEach(function (m, i) { var A = V(x.gc.x, .7 * s, x.gc.z).addScaledVector(x.dir, .8 * s).addScaledVector(x.side, (i - 1) * .3 * s), B = P.clone().addScaledVector(x.dir, -.85 * s).addScaledVector(x.side, (1 - i) * .4 * s); B.lerp(A, 1 - out); m.set(function (w) { var p = A.clone().lerp(B, w); p.y -= Math.sin(w * 3.14) * .4 * s * (1 - smooth(.6, .9, x.t) * .6); p.addScaledVector(x.side, .1 * s * Math.sin(w * 9 - x.t * 30) * hump(x.t, 0, .1, .3, .9)); return p; }, function () { return .024 * s * x.k + 1e-5; }); });
    shadeDie(x.die, 1 - .35 * u); };
}, BEAT);
registerCrit('silk', { name: 'Spun in silk', kind: 'fail', what: 'A great spider lets itself down on a thread, walks round the 1 and wraps it in web.', fx: silk, beat: BEAT, peak: BEAT + 2, echo: silkEcho, echoWhat: 'Threads shoot across and bind the die.' });
