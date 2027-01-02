// Wyrm's guard: a dragon runs in from the edge of the table, coils round the 20 and settles there to guard it.
import { registerCrit } from '../engine.js';
import { stage, echoStage, rnd, T, smooth, out3, spray, spriteTex, tintDie, hump, clamp01, backOut, addMat, glowSprite, shade, decal, glowNumeral } from './stage3d.js';
import { PIC, cloud } from './fx3d.js';
import { V, table, body, canvasTex, loft, horn } from './bodies.js';

// Scales, eight round by sixteen along a tile, each lit from its front edge, gold along the back.
function scales(kind) { return canvasTex(512, 512, function (g, w, h) {
  var hgt = kind === 'h'; g.fillStyle = hgt ? '#222' : '#04211f'; g.fillRect(0, 0, w, h);
  var nx = 16, ny = 16, sw = w / nx, sh = h / ny;
  for (var j = ny + 1; j >= -2; j--) for (var i = -1; i <= nx; i++) {
    var x = (i + (j & 1 ? .5 : 0) + .5) * sw, y = j * sh, u = x / w, back = Math.pow(Math.max(0, Math.cos((u - .5) * 6.283)), 3), belly = Math.pow(Math.max(0, Math.cos(u * 6.283)), 2);
    var gr = g.createLinearGradient(0, y - sh * .3, 0, y + sh * 1.45), v = .85 + .3 * (Math.sin(i * 12.9 + j * 78.2) * .5 + .5);
    if (hgt) { gr.addColorStop(0, '#000'); gr.addColorStop(.75, '#bbb'); gr.addColorStop(1, '#fff'); }
    else { var c = back > .96 ? [[50, 34, 8], [170, 124, 40]] : belly > .5 ? [[70, 54, 22], [196, 164, 88]] : [[3, 40, 38], [24, 150, 112]]; var f = function (q) { return 'rgb(' + q.map(function (z) { return Math.min(255, z * v) | 0; }).join() + ')'; }; gr.addColorStop(0, f(c[0])); gr.addColorStop(.8, f(c[1])); gr.addColorStop(1, f(c[1].map(function (z) { return z * 1.25 + 20; }))); }
    g.fillStyle = gr; g.beginPath(); g.moveTo(x - sw * .56, y); g.bezierCurveTo(x - sw * .56, y + sh * .9, x - sw * .2, y + sh * 1.3, x, y + sh * 1.5); g.bezierCurveTo(x + sw * .2, y + sh * 1.3, x + sw * .56, y + sh * .9, x + sw * .56, y); g.fill();
    g.strokeStyle = hgt ? '#000' : 'rgba(0,14,14,.8)'; g.lineWidth = 2; g.stroke();
  } }, kind !== 'h'); }
var MAP = scales('c'), HGT = scales('h');

function wyrm(x, c, s, k, o) {
  var map = MAP.clone(), hg = HGT.clone(); map.repeat.set(1, o.len / 1.6); hg.repeat.set(1, o.len / 1.6); map.needsUpdate = hg.needsUpdate = true;
  var skin = new T.MeshStandardMaterial({ map: map, bumpMap: hg, bumpScale: 3, metalness: .22, roughness: .36, envMapIntensity: 1.3 });
  var headSkin = skin.clone(); headSkin.map = MAP.clone(); headSkin.map.repeat.set(1, .8); headSkin.map.needsUpdate = true; headSkin.bumpMap = HGT.clone(); headSkin.bumpMap.repeat.set(1, .8); headSkin.bumpMap.needsUpdate = true;
  var gold = new T.MeshStandardMaterial({ color: '#e0a83c', metalness: .9, roughness: .3, envMapIntensity: 1.5 }), bone = new T.MeshStandardMaterial({ color: '#e8d2a0', roughness: .4, metalness: .2 });
  var u = s * k, R = .42 * u, LB = o.len * u;
  // The way in: a winding run from beyond the edge, round the die, then the neck leaves the coil and looks out over the table.
  var r1 = o.r1 * s, pts = [], far = o.far * s, i, best = null, others = x.st.dice.filter(function (d) { return d !== x.die; }).map(function (d) { return d.group.position; });
  // Of the ways in, the one that keeps clearest of the other dice.
  [-1, 1].forEach(function (dir) { for (var tn = .85; tn <= 1.4; tn += .05) { var a = o.out - dir * (.75 + tn * 6.283), m = 1e9; for (var f = .15; f < 1; f += .05) others.forEach(function (p) { m = Math.min(m, Math.hypot(c.x + Math.cos(a) * (r1 + far * f) - p.x, c.z + Math.sin(a) * (r1 + far * f) - p.z)); }); m = Math.min(m, 3.2 * s) + .4 * tn; if (!best || m > best.m) best = { m: m, dir: dir, tn: tn, a: a }; } });
  var a0 = best.a, dir = best.dir, T1 = best.tn;
  for (i = 0; i < 9; i++) { var f = 1 - i / 9, dd = r1 + far * f, aa = a0 - dir * .10 * f; pts.push(V(c.x + Math.cos(aa) * dd, R * .92, c.z + Math.sin(aa) * dd).add(V(-Math.sin(aa), 0, Math.cos(aa)).multiplyScalar(Math.sin(i * 1.75) * .75 * u * Math.min(1, f * 3)))); }
  var n = Math.ceil(T1 * 14);
  for (i = 1; i <= n; i++) { var w = i / n, t1 = w * T1, over = smooth(.72, 1.0, t1); pts.push(V(c.x + Math.cos(a0 + dir * t1 * 6.283) * (r1 + .05 * s * Math.sin(t1 * 9)), R * .92 + over * R * 1.5, c.z + Math.sin(a0 + dir * t1 * 6.283) * (r1 + .05 * s * Math.sin(t1 * 9)))); }
  [[-.42, 1.28], [-.16, 1.72], [0, 2.3], [.05, 2.9]].forEach(function (q, i) { var a = o.out + dir * q[0], d = r1 + (q[1] - 1) * R * 3.1; pts.push(V(c.x + Math.cos(a) * d, R * (2.42 + .2 * i), c.z + Math.sin(a) * d)); });
  var path = table(new T.CatmullRomCurve3(pts, false, 'centripetal'), 900), D0 = 0, D1 = path.L;
  var tail = function (w) { return Math.pow(smooth(0, .55, w), .8) * (1 - .30 * smooth(.84, .95, w)); };
  var tube = x.add(body(150, 18, skin));
  // Spines down the back.
  var NS = o.small ? 34 : 56, sg = new T.ConeGeometry(.16, .62, 5); sg.scale(1, 1, .4); sg.translate(0, .26, 0); var sp = x.add(new T.InstancedMesh(sg, gold, NS)); sp.castShadow = true; sp.frustumCulled = false;
  // The head, looking along +x.
  var H = new T.Group(), jaw = new T.Group(); x.add(H); H.add(jaw);
  var add = function (g, m, p, r, to) { var q = new T.Mesh(g, m); if (p) q.position.set(p[0], p[1], p[2]); if (r) q.rotation.set(r[0], r[1], r[2]); q.castShadow = q.receiveShadow = true; (to || H).add(q); return q; };
  add(loft([[-.55, .30, .27, 0], [-.25, .44, .36, .06], [.05, .50, .36, .08], [.35, .36, .27, .04], [.65, .27, .19, 0], [.95, .29, .18, -.02], [1.12, .20, .12, -.04], [1.18, .02, .02, -.05]], 18), headSkin);
  add(loft([[-.2, .34, .12, 0], [.2, .33, .12, -.02], [.6, .22, .09, -.02], [.95, .20, .08, 0], [1.08, .02, .02, .01]], 14), headSkin, null, null, jaw); jaw.position.set(0, -.17, 0);
  for (i = -1; i <= 1; i += 2) {
    add(horn(1.15, .13, .42, i * .28), gold, [-.18, .28, i * .27], [0, i * -.20 + 3.14159, 0]).scale.set(1, 1, 1);
    add(horn(.62, .08, .12, i * .1), gold, [-.12, .10, i * .42], [0, 3.14159 - i * .62, 0]); add(horn(.42, .06, .04, 0), gold, [.08, 0, i * .46], [0, 3.14159 - i * .85, 0]);
    add(horn(.36, .06, .1, 0), gold, [.42, .24, i * .22], [0, 3.14159 - i * .2, .2]); add(new T.SphereGeometry(.04, 8, 6), new T.MeshBasicMaterial({ color: '#100804' }), [1.05, .08, i * .1]);
    for (var j = 0; j < 5; j++) add(new T.ConeGeometry(.028, .15, 5), bone, [.45 + j * .13, -.15, i * (.27 - j * .012)], [Math.PI, 0, 0]);
    var br = add(loft([[-.28, .02, .02, 0], [-.1, .10, .07, .02], [.14, .09, .06, 0], [.3, .02, .02, -.04]], 8), gold, [.17, .33, i * .30], [i * .5, i * .22, 0]); }
  var eyeM = new T.MeshBasicMaterial({ color: '#ffcf40', toneMapped: false }), eyes = [-1, 1].map(function (i) { return add(new T.SphereGeometry(.095, 12, 10), eyeM, [.24, .25, i * .345]); });
  eyes.forEach(function (e) { e.castShadow = false; var p = new T.Mesh(new T.SphereGeometry(.05, 8, 8), new T.MeshBasicMaterial({ color: '#120400' })); p.scale.set(.45, 1.3, 1); p.position.set(.02, .055, 0); e.add(p); });
  // Whiskers and legs.
  var wh = [-1, 1].map(function () { return x.add(body(16, 5, gold)); });
  var legs = [], LP = [.80, .80, .50, .50]; for (i = 0; i < 4; i++) { var cl = new T.Group(); for (j = -1; j <= 1; j++) add(horn(.34, .06, -.04, 0), gold, [0, 0, 0], [0, j * .5, 0], cl); x.add(cl); legs.push({ m: x.add(body(12, 8, skin)), cl: cl, sd: i % 2 ? 1 : -1, w: LP[i], foot: null }); }
  // Wings: three long fingers and a skin between them.
  var wings = o.wings ? [-1, 1].map(function (sd) { var g = new T.BufferGeometry(), N = 4 * 8 * 5 * 6; g.setAttribute('position', new T.BufferAttribute(new Float32Array(N * 3), 3)); g.setAttribute('color', new T.BufferAttribute(new Float32Array(N * 3), 3));
    var m = x.add(new T.Mesh(g, new T.MeshStandardMaterial({ vertexColors: true, side: T.DoubleSide, roughness: .5, metalness: .25, emissive: '#2a0602', emissiveIntensity: .35 }))); m.castShadow = true; m.frustumCulled = false;
    return { sd: sd, m: m, b: [0, 1, 2, 3, 4].map(function () { return x.add(body(8, 6, gold)); }) }; }) : [];
  var M = new T.Matrix4(), Q = new T.Quaternion(), B = new T.Matrix4(), S = V(1, 1, 1), last = null;
  function step(t, run, k0) {
    // run: 0 at the edge, 1 curled up. The body ripples while it runs and only breathes once it lies still.
    var hd = D0 + LB * .02 + (D1 - LB * .02) * run, live = 1 - smooth(.9, 1, run), breathe = 1 + .035 * Math.sin(t * 2.1);
    var lift = smooth(.92, 1, run);
    tube.set(function (w) { var d = hd - LB * (1 - w), p; if (d < 0) { p = path.at(0); var q = path.at(1).sub(p).normalize(); p.addScaledVector(q, d); } else p = path.at(d);
        var nk = smooth(.90, 1, w); p.y += nk * lift * (.38 * u + .06 * u * Math.sin(t * 1.3)); p.y += .05 * u * Math.sin(d / u * 2 - t * 9) * live * smooth(.2, .5, w); return p; },
      function (w) { return R * Math.max(.02, tail(w)) * (1 + (breathe - 1) * hump(w, .4, .6, .75, .9)) * k0; }, .92);
    for (var i = 0; i < NS; i++) { var w = .06 + .86 * i / (NS - 1), f = tube.frame(w), z = u * (.35 + .75 * tail(w)) * k0 * (1 + .25 * (i % 2)); B.makeBasis(f.t.clone().multiplyScalar(-1), f.up, f.side); Q.setFromRotationMatrix(B); var lean = new T.Quaternion().setFromAxisAngle(V(0, 0, 1), -.75); S.setScalar(z); M.compose(f.p.clone().addScaledVector(f.up, f.r * .72), Q.multiply(lean), S); sp.setMatrixAt(i, M); } sp.instanceMatrix.needsUpdate = true;
    // Head: carries on where the neck ends, then turns to look out over the table.
    var e = tube.frame(1), look = lift * (o.look || 0) + .16 * Math.sin(t * .9) * lift + .10 * Math.sin(t * 9) * live; B.makeBasis(e.t, V(0, 1, 0).addScaledVector(e.t, -e.t.y).normalize(), e.t.clone().cross(V(0, 1, 0)).normalize()); H.quaternion.setFromRotationMatrix(B); H.rotateY(look); H.rotateZ(-.18 * lift + (o.roar ? .42 * o.roar(t) : 0)); H.position.copy(e.p).addScaledVector(V(1, 0, 0).applyQuaternion(H.quaternion), .28 * u); H.scale.setScalar(u * 1.12 * k0); jaw.rotation.z = -.10 - (o.roar ? .62 * o.roar(t) : 0); H.updateMatrixWorld();
    var blink = Math.pow(Math.max(0, Math.sin(t * 1.1 + 2)), 60); eyes.forEach(function (q) { q.scale.set(1, 1 - .9 * blink, 1); });
    wh.forEach(function (m, i) { var sd = i ? 1 : -1; m.set(function (w) { return V(1.02 - w * 1.0, .02 + .25 * w * w, sd * (.18 + w * (.75 + .12 * Math.sin(t * 2.4 + w * 4 + i)))).applyMatrix4(H.matrixWorld); }, function (w) { return .035 * u * (1 - w * .85) * k0; }); });
    legs.forEach(function (l, i) { var f = tube.frame(l.w), ph = (t * 2.6 + i * .5 + (i > 1 ? .25 : 0)) % 1, rest = f.p.clone().addScaledVector(f.side, l.sd * .72 * u).addScaledVector(f.t, .22 * u * (1 - 2 * ph) * live + .1 * u); var gy = Math.max(.05 * u, f.p.y - R * 1.15); rest.y = gy + .2 * u * Math.sin(ph * 6.283) * live * (ph < .5 ? 1 : 0);
      var hip = f.p.clone().addScaledVector(f.side, l.sd * f.r * .75), kn = hip.clone().lerp(rest, .5).add(V(0, .34 * u, 0)).addScaledVector(f.t, -.2 * u), q = new T.QuadraticBezierCurve3(hip, kn, rest); l.m.set(function (w) { return q.getPoint(w); }, function (w) { return u * (.155 - .09 * w) * k0; }); l.cl.position.copy(rest); l.cl.rotation.set(0, Math.atan2(-f.t.z, f.t.x) - l.sd * .5, 0); l.cl.scale.setScalar(u * k0); });
    wings.forEach(function (w) { var f = tube.frame(.875), open = o.open(t), flap = o.flap(t), sd = w.sd, fw = f.t, out = f.side.clone().multiplyScalar(sd), P = function (a, b, y) { return f.p.clone().addScaledVector(out, a * u).addScaledVector(fw, b * u).add(V(0, y * u, 0)); };
      var S0 = P(.2, 0, .28), E1 = P(.3 + .8 * open, -.35 + .75 * open, .5 + .5 * flap * open), W1 = P(.5 + 1.55 * open, -.1 + 1.0 * open, .55 + 1.0 * flap * open);
      var tips = [0, 1, 2, 3].map(function (i) { var an = (-.95 + .10 * i) * (1 - open) + open * (.18 - .62 * i), len = (2.1 - .24 * i) * (.62 + .38 * open); return W1.clone().addScaledVector(out, Math.cos(an) * len * u * (.35 + .65 * open)).addScaledVector(fw, Math.sin(an) * len * u - (1 - open) * .9 * u).add(V(0, (.9 * flap - .08 * i) * open * u, 0)); }), inn = P(.18, -1.2, .22);
      var bones = [[S0, E1], [E1, W1], [W1, tips[0]], [W1, tips[1]], [W1, tips[2]]]; w.b.forEach(function (b, i) { var A = bones[i][0], Z = bones[i][1], mid = A.clone().lerp(Z, .5).add(V(0, (i > 1 ? .12 : .05) * u, 0)), q = new T.QuadraticBezierCurve3(A, mid, Z); b.set(function (z) { return q.getPoint(z); }, function (z) { return u * (i < 2 ? .085 : .055 * (1 - z * .75)) * k0; }); });
      var ed = tips.concat([inn]), p = w.m.geometry.attributes.position, co = w.m.geometry.attributes.color, n = 0; 
      for (var a = 0; a < 4; a++) for (var b = 0; b < 8; b++) for (var h = 0; h < 5; h++) { var q0 = b / 8, q1 = (b + 1) / 8, h0 = h / 5, h1 = (h + 1) / 5, pt = function (z, r) { var L = ed[a].clone().lerp(ed[a + 1], z), sag = Math.sin(z * 3.1416); L.lerp(W1, .26 * sag); var c0 = a === 3 ? W1.clone().lerp(S0, z) : W1; return c0.clone().lerp(L, r).add(V(0, -.18 * sag * r * u, 0)); };
        [[q0, h0], [q0, h1], [q1, h1], [q0, h0], [q1, h1], [q1, h0]].forEach(function (z) { var v = pt(z[0], z[1]); p.setXYZ(n, v.x, v.y, v.z); var sh = .35 + .65 * Math.abs(z[0] - .5) * 2; var vein = .75 + .25 * Math.sin(z[0] * 40 + z[1] * 9) * Math.sin(z[1] * 23); co.setXYZ(n, (.16 + .22 * z[1]) * sh * vein, (.012 + .035 * z[1] * z[1]) * sh * vein, .012 * sh); n++; }); }
      p.needsUpdate = co.needsUpdate = true; w.m.geometry.computeVertexNormals(); });
    last = H;
  }
  return { step: step, head: H, path: path, mouth: function () { return V(1.15, -.05, 0).applyMatrix4(H.matrixWorld); } };
}
var E0 = 2.35, BEAT = E0 + .3;
var guard = stage({ reach: 60, slow: 1, sub: "WYRM'S GUARD", color: '#ffd98a', ink: '#fff2c4', key: '#fff0dc', e0: E0, dark: .8, life: 10.5, build: function (x) {
  var c = x.c, s = x.s, roar = function (t) { return hump(t, E0 + .75, E0 + 1.0, E0 + 1.9, E0 + 2.3); };
  // The neck reaches toward the emptiest part of the table, clear of the title along the bottom.
  var out = 0, bs = -1e9; for (var q = 0; q < 36; q++) { var aa = q / 36 * 6.283, m = 1e9; [3.2, 5.2].forEach(function (r) { var X = c.x + Math.cos(aa) * r * s, Z = c.z + Math.sin(aa) * r * s; x.st.dice.forEach(function (d) { if (d !== x.die) m = Math.min(m, Math.hypot(X - d.group.position.x, Z - d.group.position.z) - 1.6 * s); }); m = Math.min(m, x.st.hw - 1.2 * s - Math.abs(X), Z + x.st.hh - 1.2 * s, x.st.hh * .5 - Z); }); if (m > bs) { bs = m; out = aa; } }
  var w = wyrm(x, c, s, 1, { len: 15.8, far: 17, r1: 1.66, out: out, look: 0, wings: true, roar: roar,
    open: function (t) { return hump(t, E0 - .5, E0 + .25, E0 + 2.4, E0 + 3.3) * .94 + .06; }, flap: function (t) { return .25 + .5 * Math.sin((t - E0) * 5.2) * hump(t, E0 - .4, E0, E0 + 1.6, E0 + 2.4); } });
  var sh = x.add(shade(11 * s)); sh.position.set(c.x, .003, c.z); var glow = x.add(decal(spriteTex(T), 5 * s, true)); glow.material.color.set('#ff9a30'); glow.position.set(c.x, .006, c.z);
  var warm = x.add(new T.PointLight('#ffb050', 0, 6 * s, 1.2)), fl = x.add(new T.PointLight('#ff8a30', 0, 7 * s, 1.2)), rim = x.add(new T.PointLight('#5ab8ff', 0, 14 * s, 1));
  var fire = cloud(x.st, { n: 70, tex: PIC.flame, color: '#ffa850', add: true, center: .5, drag: 1.5, g: .4 * s, fade: .35, op: 1, spawn: function () { return { p: [0, -9, 0], size: 0, life: .1 }; } }), fireAt = function (i) { var m = w.mouth(), d = V(1, 0, 0).applyQuaternion(w.head.quaternion), v = (6 + rnd() * 3) * s; return { p: [m.x, m.y, m.z], v: [d.x * v + (rnd() - .5) * 1.8 * s, .5 * s, d.z * v + (rnd() - .5) * 1.8 * s], size: (.7 + rnd() * .5) * s, grow: 2.6, life: .45 + rnd() * .35, delay: i / 70 * .95, spin: (rnd() - .5) * 3, f0: rnd() * 16, rate: 16 }; }, lit = false; x.drop(function () { fire.drop(); });
  return function (x) {
    if (roar(x.t) > .5 && !lit) { lit = true; fire.list.forEach(function (f, i) { f.q = fireAt(i); f.age = 0; f.p = null; }); }
    if (lit) fire.step(x.dt, 1, false);
    var run = out3(clamp01((x.t - .05) / (E0 + .05))) * .4 + .6 * smooth(0, E0 + .15, x.t); w.step(x.t, run, Math.max(.001, x.k));
    if (x.t < .1) w.step(x.t, run, .999);
    sh.material.opacity = .6 * x.night; glow.material.opacity = .13 * x.night * (.85 + .15 * Math.sin(x.t * 2.6));
    warm.position.set(c.x, 1.5 * s, c.z); warm.intensity = 9 * x.night; rim.position.set(c.x + 5 * s, 3 * s, c.z - 5 * s); rim.intensity = 22 * x.k;
    var r = roar(x.t), m = w.mouth(), d = V(1, 0, 0).applyQuaternion(w.head.quaternion); fl.position.copy(m).add(V(0, .4 * s, 0)); fl.intensity = 16 * r * (.85 + .15 * Math.sin(x.t * 31));
    if (r > .5) x.once('b', function () { for (var q = 0; q < 6; q++) (function (q) { x.fx(spray(x.st, { n: 14, colors: ['#fff0a0', '#ffb040', '#ff6a18', '#ffd070'], size: s * .075, life: [.5, 1.5], drag: 2.2, g: -1.2 * s, blend: 'add', spawn: function (j, rr) { return { p: [m.x, m.y, m.z], v: [(d.x * 7 + (rr() - .5) * 3) * s, (d.y * 5 + .6 + (rr() - .5) * 2) * s, (d.z * 7 + (rr() - .5) * 3) * s], delay: q * .17 + rr() * .17 }; } })); })(q); });
    x.key.position.set(c.x + 1.6 * s, 5.2 * s, c.z - 1.8 * s); x.key.intensity = 60 * x.night; tintDie(x.die, '#ffb040', .10 * x.night);
  };
} });
var guardEcho = echoStage(function (x) {
  var s = x.s, g = x.die.group.position, w = wyrm(x, x.p0, s, .52, { small: true, len: 19, far: 13, r1: 1.3, out: Math.atan2(x.gc.z - x.p0.z, x.gc.x - x.p0.x), look: .3 }), gl = x.add(new T.PointLight('#ffc060', 0, 5 * s, 1.3));
  return function (x) { var on = smooth(0, .15, x.t); w.step(x.t + x.order * 1.7, smooth(0, 1.9, x.t), Math.max(.001, x.k * on)); gl.position.set(x.p0.x + s, 2 * s, x.p0.z - s); gl.intensity = 12 * x.k * smooth(.6, 1.6, x.t); if (x.t > 1.5) x.once('n', function () { glowNumeral(x.die, x.fi, '#fff0c0', .9); }); };
}, BEAT);
registerCrit('wyrm', { name: "Wyrm's guard", kind: 'succ', what: 'A green dragon runs in from the edge of the table, coils round the 20, spreads its wings and roars, then lies there guarding it.', fx: guard, beat: BEAT, peak: BEAT + 1.5, echo: guardEcho, echoWhat: 'A smaller dragon coils round the die.' });
