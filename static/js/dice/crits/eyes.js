// ---------- Two natural 1s with watching eyes ----------
// The gorgon's gaze, on any dice: snakes curl round the die, stare with gold eyes and it turns to
// stone. The blood eyes, on Vampire dice: the die bursts into bats, its blood pools, and eyes open in a
// face under the blood to watch the bats bring it back drained.
import { registerCrit } from '../engine.js';
import { stage, echoStage, rnd, T, smooth, hump, glowNumeral, clamp01, shade, spray, shadeDie, tintDie, roomBeside, underMask } from './stage3d.js';
import { bat, place, poolGeo, poolMat } from './vampcrits.js';

// Scales for the serpent's hide, drawn once: overlapping rows with bronze edges on near-black green.
var SCALES = null;
function scales() {
  if (SCALES) return SCALES;
  var cv = document.createElement('canvas'); cv.width = cv.height = 256; var g = cv.getContext('2d');
  g.fillStyle = '#0c120c'; g.fillRect(0, 0, 256, 256);
  for (var row = -1; row < 18; row++) for (var col = -1; col < 18; col++) {
    var cx = col * 16 + (row % 2 ? 8 : 0), cy = row * 14, v = 0.7 + rnd() * 0.5, gr = g.createRadialGradient(cx, cy - 4, 1, cx, cy, 11);
    gr.addColorStop(0, 'rgb(' + (62 * v | 0) + ',' + (80 * v | 0) + ',' + (50 * v | 0) + ')'); gr.addColorStop(0.7, 'rgb(' + (26 * v | 0) + ',' + (36 * v | 0) + ',' + (22 * v | 0) + ')'); gr.addColorStop(0.92, 'rgb(' + (8 * v | 0) + ',' + (10 * v | 0) + ',' + (6 * v | 0) + ')'); gr.addColorStop(1, 'rgb(' + (120 * v | 0) + ',' + (92 * v | 0) + ',' + (48 * v | 0) + ')');
    g.fillStyle = gr; g.beginPath(); g.arc(cx, cy, 10, 0, Math.PI); g.lineTo(cx - 10, cy); g.fill();
  }
  var t = new T.CanvasTexture(cv); t.wrapS = t.wrapT = T.RepeatWrapping; t.colorSpace = T.SRGBColorSpace; t.repeat.set(3, 3); t.userData.shared = true; SCALES = t; return t;
}

// ---------- The gorgon's gaze ----------
// Thin snakes, like a gorgon's hair: each slides in out of the dark on an S-curve, curls round the die,
// lifts its small head and stares. Bodies are chains of overlapping beads, which read as one smooth,
// tapering body from above and cost one draw for all of them.
var BEADS = 64;
function snakes(x, ctr, count, size, look) {
  var s = size, hd = x.st.q.detail !== 'basic', list = [];
  var hide = new T.MeshStandardMaterial({ map: scales(), color: '#ffffff', roughness: 0.5, metalness: 0.15, envMapIntensity: 0.45 });
  var body = new T.InstancedMesh(new T.SphereGeometry(1, 12, 8), hide, count * (BEADS + 1)); body.castShadow = true; x.add(body);
  var eyeM = new T.MeshStandardMaterial({ color: '#c89a2a', emissive: '#ffb020', emissiveIntensity: 0.3, roughness: 0.3, metalness: 0.2 });
  var eyes = new T.InstancedMesh(new T.SphereGeometry(1, 8, 6), eyeM, count * 2); x.add(eyes);
  // A flat wedge of a head, wider than the neck and narrowing to the snout, so it reads as a snake's.
  var hg = new T.SphereGeometry(1, 18, 10), HP = hg.attributes.position;
  for (var q = 0; q < HP.count; q++) { var hz = HP.getZ(q); HP.setX(q, HP.getX(q) * (1 - 0.45 * Math.max(hz, 0))); HP.setY(q, HP.getY(q) * (hz > 0 ? 1 - 0.35 * hz : 1)); }
  hg.computeVertexNormals();
  var heads = new T.InstancedMesh(hg, hide, count); heads.castShadow = true; x.add(heads);
  var hc = new T.Color().setHSL(0.22, 0.4, 0.66); for (q = 0; q < count; q++) heads.setColorAt(q, hc);
  var col = new T.Color();
  for (var i = 0; i < count; i++) {
    var a = i / count * 6.283 + rnd() * 0.5, from = a + (rnd() - 0.5) * 0.8, dir = rnd() < 0.5 ? 1 : -1, pts = [];
    // The way in: from the dark, bending one way then the other, onto a ring round the die, part way round it.
    // It starts far out in the dark, at full length, and meets the ring moving along it, so it curves on
    // with no elbow: inward speed falls to nothing and turning speed matches the ring's at the join.
    var far = 15 * s, ring = 1.55 * s, sweep = dir * 0.9;
    for (var j = 0; j <= 60; j++) { var f = j / 60, r = ring + (far - ring) * Math.pow(1 - f, 2), aa = a - sweep * (1 - f) + (from - a + sweep) * Math.pow(1 - f, 3) + 0.5 * Math.sin(f * 6.283) * Math.pow(1 - f, 2);
      pts.push(new T.Vector3(ctr.x + Math.cos(aa) * r, 0, ctr.z + Math.sin(aa) * r)); }
    for (j = 1; j <= 20; j++) { var g = a + dir * j / 20 * 1.1; pts.push(new T.Vector3(ctr.x + Math.cos(g) * ring, 0, ctr.z + Math.sin(g) * ring)); }
    var curve = new T.CatmullRomCurve3(pts), L = curve.getLength();
    for (j = 0; j <= BEADS; j++) { col.setHSL(0.22 + 0.03 * Math.sin(j * 0.5 + i), 0.4, 0.72 + 0.08 * Math.sin(j * 0.9 + i * 2)); body.setColorAt(i * (BEADS + 1) + j, col); }
    list.push({ curve: curve, L: L, t0: i * 0.12 + rnd() * 0.1, ph: rnd() * 6 });
  }
  var M = new T.Matrix4(), Q = new T.Quaternion(), S = new T.Vector3(), P = new T.Vector3(), Tn = new T.Vector3(), N = new T.Vector3(), E = new T.Euler(), LEN = 4.2 * s;
  return { eyeM: eyeM, update: function (e, k) {
    list.forEach(function (o, i) {
      // How far along its way the head is: in, held while it stares, then back out the way it came.
      var go = smooth(o.t0, o.t0 + 1.6, e) * (1 - smooth(4.4 + o.t0 * 0.5, 5.6, e)), head = LEN + (o.L - LEN) * go, lift = smooth(1.5, 2.0, e) * (1 - smooth(4.0, 4.5, e));
      for (var j = 0; j <= BEADS; j++) {
        var f = j / BEADS, d = head - (1 - f) * LEN, u = clamp01(d / o.L), vis = d > 0 ? 1 : 0;
        o.curve.getPointAt(u, P); o.curve.getTangentAt(u, Tn); N.set(-Tn.z, 0, Tn.x);
        // The slither: a wave that runs back down the body, dying out at the head once it has stopped.
        var w = Math.sin(d / s * 2.2 - e * 9 + o.ph) * 0.22 * s * (1 - f * 0.7) * (1 - 0.8 * lift);
        P.addScaledVector(N, w);
        var r = s * (0.05 + 0.13 * Math.pow(f, 0.6)) * vis * k;
        P.y = r + (f > 0.8 ? lift * 0.75 * s * Math.pow((f - 0.8) / 0.2, 1.5) : 0);
        S.set(r, r, r); if (j === BEADS - 1) S.multiplyScalar(0.85); if (j === BEADS) S.setScalar(0.001);
        E.set(0, Math.atan2(Tn.x, Tn.z), 0); Q.setFromEuler(E);
        M.compose(P, Q, S); body.setMatrixAt(i * (BEADS + 1) + j, M);
        if (j === BEADS) {
          S.set(r * 1.5, r * 0.62, r * 2.0); M.compose(P.clone().addScaledVector(Tn, r * 0.6), Q, S); heads.setMatrixAt(i, M);
          // Two small gold eyes on top of the head, at its widest.
          [-1, 1].forEach(function (sd, n) { var ex = P.clone().addScaledVector(N, sd * r * 0.85).addScaledVector(Tn, r * 0.5); ex.y += r * 0.38;
            S.setScalar(r * 0.32); M.compose(ex, Q, S); eyes.setMatrixAt(i * 2 + n, M); });
        }
      }
    });
    body.instanceMatrix.needsUpdate = eyes.instanceMatrix.needsUpdate = heads.instanceMatrix.needsUpdate = true;
    if (body.instanceColor) body.instanceColor.needsUpdate = true;
  } };
}
var GAZE_BEAT = 0.55 + 1.6;
var gaze = stage({ sub: "THE GORGON'S GAZE", color: '#d8c890', ink: '#6a6a5a', key: '#fff0c8', fumble: true, dark: 1, life: 9.2, build: function (x) {
  var c = x.c, s = x.s;
  var hair = snakes(x, c, 6, s);
  var sh = x.add(shade(9 * s)); sh.position.set(c.x, 0.003, c.z);
  var skin = crust(x, x.die);
  return function (x) {
    var e = x.e, k = x.k;
    hair.update(e, k);
    // Their eyes kindle as they stare, and the stone spreads.
    hair.eyeM.emissiveIntensity = (0.3 + 1.6 * hump(e, 1.9, 2.2, 2.8, 3.4)) * k;
    var stone = smooth(2.1, 3.3, e);
    shadeDie(x.die, 1 - 0.5 * stone * k);
    // Once it has set, the crust thins a little over the die so the lit number shows through it.
    skin.opacity = (0.62 - 0.24 * smooth(3.3, 3.9, e)) * stone * k;
    if (e > 2.4) x.once('c1', function () { chips(x, x.die, s, 14); });
    if (e > 3.0) x.once('c2', function () { chips(x, x.die, s, 10); });
    // The number keeps the serpents' gold light, so it still reads on the grey stone.
    if (e > 3.3) x.once('n', function () { glowNumeral(x.die, x.fi, '#ffd860', 1); });
    sh.material.opacity = 0.6 * x.night;
    x.key.position.set(c.x + 1.5 * s, 10 * s, c.z + 2.5 * s); x.key.intensity = 30 * x.night; x.key.distance = 0; x.key.shadow.camera.far = 60 * s;
  };
} });
// A crust of grey stone over the die: its own shape, a hair larger, speckled and cracked, never so thick
// that the number underneath can't be read.
var STONE = null;
function stoneTex() {
  if (STONE) return STONE;
  var cv = document.createElement('canvas'); cv.width = cv.height = 256; var g = cv.getContext('2d');
  g.fillStyle = '#5e5c54'; g.fillRect(0, 0, 256, 256);
  for (var i = 0; i < 900; i++) { var v = 60 + rnd() * 70 | 0; g.fillStyle = 'rgba(' + v + ',' + v + ',' + (v - 6) + ',0.5)'; g.fillRect(rnd() * 256, rnd() * 256, 1 + rnd() * 3, 1 + rnd() * 3); }
  g.strokeStyle = 'rgba(20,20,16,0.8)'; g.lineWidth = 1.5;
  for (i = 0; i < 14; i++) { var x0 = rnd() * 256, y0 = rnd() * 256; g.beginPath(); g.moveTo(x0, y0); for (var j = 0; j < 6; j++) { x0 += (rnd() - 0.5) * 50; y0 += (rnd() - 0.5) * 50; g.lineTo(x0, y0); } g.stroke(); }
  var t = new T.CanvasTexture(cv); t.wrapS = t.wrapT = T.RepeatWrapping; t.colorSpace = T.SRGBColorSpace; t.userData.shared = true; STONE = t; return t;
}
function crust(x, die) {
  var src = null; die.group.traverse(function (m) { if (!src && m.isMesh && m.geometry && m.geometry.attributes.position.count > 20) src = m; });
  var mat = new T.MeshStandardMaterial({ map: stoneTex(), color: '#ffffff', roughness: 0.92, metalness: 0, transparent: true, opacity: 0, depthWrite: false });
  if (!src) return mat;
  var m = new T.Mesh(src.geometry, mat); m.scale.setScalar(1.025); src.add(m); x.drop(function () { src.remove(m); mat.dispose(); });
  return mat;
}
// Grey chips of stone breaking off a die as it turns.
function chips(x, die, s, n) {
  var p = die.group.position;
  x.fx(spray(x.st, { n: n, colors: ['#8a8778', '#5a5850', '#a8a494'], size: s * 0.07, life: [0.5, 0.9], g: -9, drag: 0.8,
    spawn: function (j, r) { var a = r() * 6.283; return { p: [p.x + Math.cos(a) * 0.7 * s, p.y + 0.4 * s, p.z + Math.sin(a) * 0.7 * s], v: [Math.cos(a) * 1.6 * s, 1.4 * s, Math.sin(a) * 1.6 * s] }; } }));
}
// Another 1: two snakes of its own come for it, stare, and it goes to stone with the grand die.
var gazeEcho = echoStage(function (x) {
  var s = x.s, skin = crust(x, x.die), hair = snakes(x, x.p0, 3, s * 0.8);
  return function (x) {
    var t = x.t, e = t + 0.3, stone = smooth(e > 0 ? 1.8 : 9, 3.0, e);
    hair.update(e, x.k); hair.eyeM.emissiveIntensity = (0.3 + 1.4 * hump(e, 1.9, 2.2, 2.8, 3.4)) * x.k;
    shadeDie(x.die, 1 - 0.5 * stone * x.k); skin.opacity = (0.58 - 0.22 * smooth(3.0, 3.6, e)) * stone * x.k;
    if (e > 2.3) x.once('c', function () { chips(x, x.die, s, 8); });
    if (e > 3.0) x.once('n', function () { glowNumeral(x.die, x.fi, '#ffd860', 0.8); });
  };
}, GAZE_BEAT);
registerCrit('gorgon', { name: "The gorgon's gaze", kind: 'fail', fx: gaze, beat: GAZE_BEAT, peak: GAZE_BEAT + 1.6, echo: gazeEcho,
  what: 'Thin snakes slide in out of the dark, curl round the die, lift their heads and stare with gold eyes; the die turns to grey stone, chips breaking off it, and the snakes slide away.',
  echoWhat: 'A few snakes curl round this die and stare, and it turns to stone.' });

// ---------- The blood eyes ----------
// A face's relief, for blood to press up into: brow, nose, cheekbones and chin as soft rises, the eye
// sockets as hollows. u across (-1..1), v down the face (-1 brow .. 1 chin). Mask-like, never gory.
function faceH(u, v) {
  function g(cu, cv, su, sv, a) { var du = (u - cu) / su, dv = (v - cv) / sv; return a * Math.exp(-(du * du + dv * dv)); }
  var h = g(0, -0.05, 0.52, 0.9, 0.55);                                   // a long, narrow face
  h += g(-0.32, -0.4, 0.28, 0.09, 0.32) + g(0.32, -0.4, 0.28, 0.09, 0.32);  // brows
  h -= g(-0.3, -0.22, 0.2, 0.11, 0.5) + g(0.3, -0.22, 0.2, 0.11, 0.5);      // deep sockets
  h += g(0, 0.02, 0.08, 0.3, 0.4) + g(0, 0.3, 0.11, 0.07, 0.14);            // nose and its tip
  h += g(-0.4, 0.1, 0.13, 0.09, 0.24) + g(0.4, 0.1, 0.13, 0.09, 0.24);      // sharp cheekbones
  h -= g(-0.3, 0.38, 0.13, 0.15, 0.2) + g(0.3, 0.38, 0.13, 0.15, 0.2);      // hollow cheeks
  h -= g(0, 0.52, 0.17, 0.022, 0.08);                                      // a thin, straight mouth
  h += g(0, 0.76, 0.13, 0.11, 0.16);                                       // a narrow chin
  return h;
}
// A slit of light, brightest along its middle, for an eye that opens flush with the surface.
var SLIT = null;
function slitTex() {
  if (SLIT) return SLIT;
  var cv = document.createElement('canvas'); cv.width = 128; cv.height = 32; var g = cv.getContext('2d'), gr = g.createLinearGradient(0, 0, 0, 32);
  gr.addColorStop(0, 'rgba(0,0,0,0)'); gr.addColorStop(0.3, '#c01808'); gr.addColorStop(0.5, '#ffb070'); gr.addColorStop(0.7, '#c01808'); gr.addColorStop(1, 'rgba(0,0,0,0)');
  g.fillStyle = gr; g.beginPath(); g.moveTo(0, 16); g.quadraticCurveTo(64, -6, 128, 16); g.quadraticCurveTo(64, 38, 0, 16); g.fill();
  var t = new T.CanvasTexture(cv); t.colorSpace = T.SRGBColorSpace; t.userData.shared = true; SLIT = t; return t;
}
function slit(x, len) { var m = new T.Mesh(new T.PlaneGeometry(len, len * 0.25), new T.MeshBasicMaterial({ map: slitTex(), transparent: true, depthWrite: false, opacity: 0, blending: T.AdditiveBlending, toneMapped: false })); m.rotation.x = -Math.PI / 2; m.scale.y = 0.001; x.add(m); return m; }
var EYES_BEAT = 0.55 + 1.4;
var bloodEyes = stage({ sub: 'THE BLOOD EYES', color: '#e0a8b0', ink: '#7a0a14', key: '#ffc0b0', fumble: true, dark: 1, life: 9.4, build: function (x) {
  var c = x.c, s = x.s, die = x.die, hd = x.st.q.detail !== 'basic', at = roomBeside(x, 2.9 * s, 0, 2.4 * s), sc = at.k;
  underMask(x, 30 * s);
  // The die's own pool, which runs out to where the face will come.
  var bm = poolMat(), pool = x.add(new T.Mesh(poolGeo(rnd() * 9, 5), bm)); pool.position.set(c.x, 0, c.z); pool.scale.setScalar(0.001); pool.receiveShadow = true;
  var FW = 2.6 * s * sc, FL = 3.2 * s * sc, TOP = 0.7 * 0.12 * s;
  // The face's pool is the bleeding's raised pool; the face rises inside it from a disc laid on its top,
  // in the same material, so it is one body of blood, never a picture with an edge.
  var pm2 = poolMat(), pool2 = x.add(new T.Mesh(poolGeo(rnd() * 9, 4), pm2)); pool2.position.set(at.x, 0, at.z); pool2.scale.setScalar(0.001); pool2.receiveShadow = true;
  var geo = new T.RingGeometry(0.0001, 1, 96, 40); geo.rotateX(-Math.PI / 2);
  // The disc takes the pool's picture the same way, so while flat the face is the pool.
  var fm = pm2, PR = [2.1 * s * sc, 2.5 * s * sc], UVA = geo.attributes.uv;
  var face = x.add(new T.Mesh(geo, fm)); face.position.set(at.x, TOP + 0.002 * s, at.z); face.scale.setScalar(0.001); face.receiveShadow = true;
  var P = geo.attributes.position, base = new Float32Array(P.count * 3);
  for (var i = 0; i < P.count; i++) {
    var X = P.getX(i) * FW * 0.62, Z = P.getZ(i) * FL * 0.62, rho = Math.sqrt(P.getX(i) * P.getX(i) + P.getZ(i) * P.getZ(i));
    P.setX(i, X); P.setZ(i, Z); UVA.setXY(i, 0.5 + X / PR[0] * 0.42, 0.5 - Z / PR[1] * 0.42);
    // Never below the pool's surface (that showed the table through as pale patches), and settling to
    // nothing well inside the disc's rim.
    base[i * 3] = Math.max(0, faceH(X / (FW * 0.5), Z / (FL * 0.5))); base[i * 3 + 1] = 1 - smooth(0.3, 0.95, rho); base[i * 3 + 2] = 0;
  }
  var eyes = [-1, 1].map(function () { return slit(x, 0.88 * s * sc); });
  var sh = x.add(shade(8 * s)); sh.position.set(c.x, 0.003, c.z);
  // Five bats burst out of the die, wheel away round the table, and come back to make it again.
  var bl = [];
  for (i = 0; i < 5; i++) bl.push({ b: bat(x, s * (1.25 + 0.25 * rnd()), hd), a0: i * 1.257 + rnd() * 0.4, dir: i % 2 ? -1 : 1, rr: 3.4 + rnd() * 1.4 });
  var Pb = new T.Vector3(), D = new T.Vector3();
  x.drop(function () { die.group.visible = true; die.group.scale.set(1, 1, 1); });
  return function (x) {
    var e = x.e, k = x.k;
    // The die shrinks into the bats as they burst out and grows back as they fold into it, never
    // simply vanishing or reappearing.
    var ds = e < 1 ? 1 - smooth(0, 0.14, e) : smooth(3.3, 3.58, e);
    die.group.visible = ds > 0.01; die.group.scale.setScalar(Math.max(0.001, ds));
    if (e > 0.05) x.once('burst', function () {
      x.fx(spray(x.st, { n: 26, colors: ['#4a000a', '#6a0010', '#2a0004'], size: s * 0.08, life: [0.4, 0.8], g: -12, drag: 0.6,
        spawn: function (j, r) { var a = r() * 6.283; return { p: [c.x, x.rest, c.z], v: [Math.cos(a) * 2.4 * s, 1.6 * s, Math.sin(a) * 2.4 * s] }; } }));
    });
    if (e > 3.55) x.once('back', function () {
      x.fx(spray(x.st, { n: 14, colors: ['#4a000a', '#2a0004'], size: s * 0.06, life: [0.3, 0.6], g: -10, drag: 0.8,
        spawn: function (j, r) { var a = r() * 6.283; return { p: [c.x + Math.cos(a) * 0.9 * s, x.rest + 0.5 * s, c.z + Math.sin(a) * 0.9 * s], v: [-Math.cos(a) * 1.2 * s, -0.4 * s, -Math.sin(a) * 1.2 * s] }; } }));
    });
    // Both pools drain away completely, so no stain is left to vanish when the moment ends.
    var grow = smooth(0.1, 0.9, e), drain = smooth(5.2, 6.8, e);
    var r1 = 1.6 * s * grow * (1 - drain) + 0.001; pool.scale.set(r1, 0.12 * s * smooth(0, 0.4, grow) + 0.001, r1);
    var g2 = smooth(0.5, 1.3, e) * (1 - drain); face.scale.set(g2 + 0.001, 1, g2 + 0.001);
    pool2.scale.set(2.1 * s * sc * g2 + 0.001, 0.12 * s * smooth(0, 0.4, g2) + 0.001, 2.5 * s * sc * g2 + 0.001);
    // As it drains, what is left runs back towards the die rather than shrinking where it lay.
    var back = 0.8 * drain; pool2.position.set(at.x + (c.x - at.x) * back, 0, at.z + (c.z - at.z) * back); face.position.x = pool2.position.x; face.position.z = pool2.position.z;
    face.position.y = TOP * smooth(0, 0.4, g2) + 0.002 * s;
    bm.opacity = pm2.opacity = k;
    // The face presses up from under the blood, waits, and sinks away again.
    var rise = smooth(1.2, 2.3, e) * (1 - smooth(4.5, 5.4, e)), amp = 0.75 * s * sc * rise;
    for (var i = 0; i < P.count; i++) P.setY(i, base[i * 3] * base[i * 3 + 1] * amp);
    P.needsUpdate = true; geo.computeVertexNormals();
    // Shut, then narrow slits of light open flush in the sockets, level to whoever looks down.
    var op = smooth(2.3, 2.8, e) * (1 - smooth(4.0, 4.4, e));
    eyes.forEach(function (m, j) {
      var u = (j ? 1 : -1) * 0.32, v = -0.22;
      m.position.set(at.x + u * FW * 0.5 * g2, face.position.y + Math.max(0, faceH(u, v)) * amp + 0.025 * s, at.z + v * FL * 0.5 * g2);
      m.scale.set(g2 + 0.001, 0.15 + 0.85 * op + 0.001, 1); m.material.opacity = op * k;
    });
    bl.forEach(function (o) {
      var f = e - 0.05; if (f < 0) { place(o.b, Pb, D, x.t, 0, 'beat'); return; }
      var a = o.a0 + o.dir * f * 1.4, home = smooth(2.7, 3.55, e), r = s * (o.rr * smooth(0, 0.7, f) * (1 - home) + 0.3);
      Pb.set(c.x + Math.cos(a) * r, x.rest + s * (0.6 + 1.6 * smooth(0, 0.5, f) * (1 - home)), c.z + Math.sin(a) * r);
      D.set(-Math.sin(a) * o.dir, 0, Math.cos(a) * o.dir);
      place(o.b, Pb, D, x.t, smooth(0, 0.15, f) * (1 - smooth(3.4, 3.55, e)) * k, 'beat');
    });
    var dr = smooth(3.55, 4.6, e);
    shadeDie(die, 1 - 0.6 * dr * k); tintDie(die, '#30000a', 0.25 * dr * k);
    if (e > 4.4) x.once('n', function () { glowNumeral(die, x.fi, '#9a1020', 0.45); });
    sh.material.opacity = 0.6 * x.night;
    x.key.position.set(at.x - 1 * s, 3.2 * s, at.z - 5 * s); x.key.intensity = 26 * x.night; x.key.distance = 0; x.key.shadow.camera.far = 60 * s;
  };
} });
// Another 1: it bleeds a little pool, and two narrow slits of light open in it, look, and close.
var bloodEyesEcho = echoStage(function (x) {
  var s = x.s, p0 = x.p0, side = x.side, at = new T.Vector3(p0.x + side.x * 1.4 * s, 0, p0.z + side.z * 1.4 * s);
  var bm = poolMat(), pool = x.add(new T.Mesh(poolGeo(rnd() * 9, 4), bm)); pool.position.set(at.x, 0, at.z); pool.scale.setScalar(0.001);
  var eyes = [-1, 1].map(function () { return slit(x, 0.46 * s); });
  return function (x) {
    var t = x.t, k = x.k, g = smooth(0.1, 0.8, t) * (1 - smooth(3.2, 4.2, t)), op = smooth(1.0, 1.4, t) * (1 - smooth(2.4, 2.8, t));
    pool.scale.set(1.0 * s * g + 0.001, 0.1 * s * g + 0.001, 0.9 * s * g + 0.001); bm.opacity = k;
    eyes.forEach(function (m, j) { m.position.set(at.x + (j ? 1 : -1) * 0.26 * s, 0.09 * s, at.z - 0.05 * s); m.scale.set(1, 0.15 + 0.85 * op, 1); m.material.opacity = op * k; });
    shadeDie(x.die, 1 - 0.5 * smooth(1.2, 2.4, t) * k); tintDie(x.die, '#30000a', 0.2 * smooth(1.6, 2.6, t) * k);
    if (t > 2.4) x.once('n', function () { glowNumeral(x.die, x.fi, '#9a1020', 0.35); });
  };
}, EYES_BEAT);
registerCrit('bloodeyes', { name: 'The blood eyes', kind: 'fail', fx: bloodEyes, beat: EYES_BEAT, peak: EYES_BEAT + 1.6, echo: bloodEyesEcho,
  what: 'The die bursts into bats and leaves its blood on the table; a face presses up out of the pool and opens narrow, burning eyes, watching until the bats come home and make the die again, drained. Then it sinks.',
  echoWhat: 'This die bleeds a small pool, and two narrow eyes of light open in it to watch it drain.' });
