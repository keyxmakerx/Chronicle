// ---------- A bat built from its bones ----------
// Shared by the Vampire set's throw and its crits. Each wing is an arm (upper arm, forearm) and four
// long fingers with skin stretched between them, cut in scallops between the finger tips. The skin is
// one geometry re-shaped from the joint angles each frame, so a beat folds the hand in on the way up
// and spreads it wide on the way down, as a real bat's wing does.
// Built at unit size: half a wingspan, spread, is about 1.2; head toward -z, back up +y.
import { libs } from '../engine.js';
import { pictures } from './kit.js';

var T0 = (await libs()).T;
var D = Math.PI / 180;
function lerp(a, b, t) { return a + (b - a) * t; }

// Bone lengths and the spread and folded angles (degrees from +x toward the tail).
var SH = [0.07, -0.08], LH = 0.28, LF = 0.42;
var DL = [0.30, 0.52, 0.50, 0.55];          // second to fifth finger
var SPREAD = [-10, 14, 52, 95], FOLDED = [60, 61, 62, 64];
var FOOT = [0.11, 0.33];

// The painted skin: its colour varies the wing's tone and its brightness raises the veins and
// creases a little. Waited for here, so no bat is drawn before it; without it the bats are plain.
var SKIN = await pictures('fx3d', ['batskin', 'batskin_h']).then(function (p) {
  var c = p.batskin, h = p.batskin_h;
  [c, h].forEach(function (t) { t.wrapS = t.wrapT = T0.RepeatWrapping; });
  // Heights are numbers, not colour.
  h.colorSpace = T0.NoColorSpace;
  return { c: c, h: h };
}, function () { return null; });

function makeBat(T, o) {
  o = o || {};
  var hd = o.hd !== false, NU = hd ? 9 : 6, NV = hd ? 6 : 4, NR = hd ? 7 : 5, NA = hd ? 5 : 3;
  var skin = o.skin || '#36121a', bone = o.bone || '#0c0506', fur = o.fur || '#1c1210', edge = o.edge || '#a4b0d8';
  var g = new T.Group(); g.name = 'bat';

  // One skin geometry for both wings and the tail: panels are grids of (u, v) laid out in order.
  var panels = [], nVert = 0, idx = [];
  function panel(kind, a, nu, nv) {
    var p = { kind: kind, a: a, nu: nu, nv: nv, at: nVert };
    for (var i = 0; i < nu; i++) for (var j = 0; j < nv; j++) {
      if (i < nu - 1 && j < nv - 1) { var q = nVert + i * nv + j; idx.push(q, q + nv, q + 1, q + 1, q + nv, q + nv + 1); }
    }
    nVert += nu * nv; panels.push(p); return p;
  }
  [1, -1].forEach(function (side) {
    panel('arm', side, NU, NV);
    for (var k = 0; k < 3; k++) panel('hand', side * (k + 1), NR, NA);
  });
  panel('tail', 0, 5, 4);
  var pos = new Float32Array(nVert * 3), col = new Float32Array(nVert * 3);
  var geo = new T.BufferGeometry();
  geo.setAttribute('position', new T.BufferAttribute(pos, 3));
  geo.setAttribute('color', new T.BufferAttribute(col, 3));
  geo.setIndex(idx);
  var uv = new Float32Array(nVert * 2); geo.setAttribute('uv', new T.BufferAttribute(uv, 2));
  var sk = SKIN;
  var mat = new T.MeshStandardMaterial({ vertexColors: true, side: T.DoubleSide, roughness: 0.62, metalness: 0,
    map: sk ? sk.c : null, bumpMap: sk ? sk.h : null, bumpScale: 0.6,
    emissive: '#4a0410', emissiveIntensity: 0.22 });
  var wing = new T.Mesh(geo, mat); wing.castShadow = true; wing.frustumCulled = false; g.add(wing);

  // The bones: thin dark ribbons along the arm and each finger, just over the skin, so the hand
  // reads as fingers even where the skin's shading is flat.
  var NB = 2 * 5 * 2, bpos = new Float32Array(NB * 4 * 3), bidx = [];
  for (var q2 = 0; q2 < NB; q2++) { var o4 = q2 * 4; bidx.push(o4, o4 + 1, o4 + 2, o4 + 2, o4 + 1, o4 + 3); }
  var bgeo = new T.BufferGeometry(); bgeo.setAttribute('position', new T.BufferAttribute(bpos, 3)); bgeo.setIndex(bidx);
  var boneMat = new T.MeshStandardMaterial({ color: bone, roughness: 0.85, metalness: 0, side: T.DoubleSide });
  var bones = new T.Mesh(bgeo, boneMat); bones.frustumCulled = false; g.add(bones);
  // Fixed colours: dark along the bones and at the edge, warmer skin between them.
  var cS = new T.Color(skin), cB = new T.Color(bone), cE = new T.Color(edge), cc = new T.Color();
  function paint(p, i, j, w, e) { cc.copy(cS).lerp(cB, w); if (e) cc.lerp(cE, e); var n = (p.at + i * p.nv + j) * 3; col[n] = cc.r; col[n + 1] = cc.g; col[n + 2] = cc.b; }
  panels.forEach(function (p) {
    for (var i = 0; i < p.nu; i++) for (var j = 0; j < p.nv; j++) {
      var u = i / (p.nu - 1), v = j / (p.nv - 1), w;
      if (p.kind === 'arm') w = Math.max(v === 0 ? 1 : 0, i === p.nu - 1 ? 0.85 : 0, j === p.nv - 1 ? 0.4 : 0, 0.15 * u);
      else if (p.kind === 'hand') w = Math.max(v === 0 || v === 1 ? 0.9 : 0, i === p.nu - 1 ? 0.35 : 0, 0.2 * (1 - u));
      else w = j === p.nv - 1 ? 0.7 : 0.5;
      // A thin cool light along the front edge keeps the wing's outline on a dark board.
      var e = (p.kind === 'arm' && j === 0) || (p.kind === 'hand' && Math.abs(p.a) === 1 && j === 0) ? 0.8 : 0;
      paint(p, i, j, w, e);
    }
  });

  // Body: a furry body, a round head with a short snout and two tall ears.
  var furTone = new T.Color(fur);
  var furMat = new T.MeshStandardMaterial({ color: furTone, roughness: 0.95, metalness: 0, vertexColors: true });
  function furry(geo2, base) {
    var n = geo2.attributes.position.count, c2 = new Float32Array(n * 3), P = geo2.attributes.position;
    for (var i = 0; i < n; i++) { var k = 0.75 + 0.5 * Math.abs(Math.sin(P.getX(i) * 91 + P.getY(i) * 57 + P.getZ(i) * 33)); c2[i * 3] = k; c2[i * 3 + 1] = k * 0.92; c2[i * 3 + 2] = k * 0.88; }
    geo2.setAttribute('color', new T.BufferAttribute(c2, 3)); return geo2;
  }
  var bg = furry(new T.SphereGeometry(1, 14, 10)); bg.scale(0.092, 0.075, 0.17);
  var body = new T.Mesh(bg, furMat); body.position.set(0, 0.01, 0.04); g.add(body);
  var hg = furry(new T.SphereGeometry(0.075, 12, 8)); hg.scale(1, 0.9, 1.05);
  var head = new T.Mesh(hg, furMat); head.position.set(0, 0.025, -0.15); g.add(head);
  var dark = new T.MeshStandardMaterial({ color: bone, roughness: 0.7, metalness: 0 });
  var sn = new T.Mesh(new T.ConeGeometry(0.035, 0.07, 8), dark); sn.rotation.x = -Math.PI / 2; sn.position.set(0, 0.005, -0.225); g.add(sn);
  [-1, 1].forEach(function (s) {
    var ear = new T.Mesh(new T.ConeGeometry(0.05, 0.17, 6), dark);
    ear.position.set(s * 0.05, 0.08, -0.16); ear.rotation.set(-0.25, 0, -s * 0.75); ear.castShadow = true; g.add(ear);
  });
  var ng = furry(new T.SphereGeometry(0.05, 10, 6)); ng.scale(1, 0.85, 1.2);
  var neck = new T.Mesh(ng, furMat); neck.position.set(0, 0.02, -0.1); g.add(neck);
  // Shoulders that run into the arms, placed with the wing each frame.
  var shg = furry(new T.SphereGeometry(0.045, 8, 6)); shg.scale(1.5, 0.8, 1);
  var shoulders = [0, 1].map(function () { var m = new T.Mesh(shg, furMat); m.castShadow = true; g.add(m); return m; });
  [body, head, sn, neck].forEach(function (m) { m.castShadow = true; });
  // A thumb claw at each wrist.
  var thumbs = [-1, 1].map(function () { var m = new T.Mesh(new T.ConeGeometry(0.018, 0.07, 5), dark); g.add(m); return m; });

  // The key points of one wing for a pose, in 3D, mirrored by side.
  var V = function () { return new T.Vector3(); };
  var K = { S: V(), E: V(), W: V(), H: V(), n: [V(), V(), V(), V()], t: [V(), V(), V(), V()] };
  var KL = { S: V(), E: V(), W: V(), H: V(), n: [V(), V(), V(), V()], t: [V(), V(), V(), V()] };
  function place(out, x, z, side, phi, base) {
    // Rotated about the line through `base` along the body (a beat), mirrored for the left wing.
    var dx = x - base[0];
    out.set(side * (base[0] + dx * Math.cos(phi)), (base[1] || 0) + dx * Math.sin(phi), z);
    return out;
  }
  function wingPoints(KK, side, pose) {
    var f = pose.fold, phi = pose.phi, psi = pose.psi;
    var ah = (30 + 34 * f) * D, af = (-20 - 65 * f) * D;
    var ex = SH[0] + LH * Math.cos(ah), ez = SH[1] + LH * Math.sin(ah);
    var wx = ex + LF * Math.cos(af), wz = ez + LF * Math.sin(af);
    place(KK.S, SH[0], SH[1], side, phi, [SH[0], 0]);
    place(KK.E, ex, ez, side, phi, [SH[0], 0]);
    place(KK.W, wx, wz, side, phi, [SH[0], 0]);
    place(KK.H, FOOT[0], FOOT[1], side, phi * 0.25, [SH[0], 0]);
    // The hand turns about the wrist a little more or less than the arm: the tips lag the beat.
    var wy = KK.W.y, wxx = Math.abs(KK.W.x);
    for (var k = 0; k < 4; k++) {
      var a = lerp(SPREAD[k], FOLDED[k], f) * D, L = DL[k] * (1 - 0.3 * f), bend = (6 + 14 * f) * D;
      var nx = wx + 0.45 * L * Math.cos(a), nz = wz + 0.45 * L * Math.sin(a);
      var tx = nx + 0.55 * L * Math.cos(a + bend), tz = nz + 0.55 * L * Math.sin(a + bend);
      place(KK.n[k], nx, nz, side, phi + psi * 0.5, [wx, 0]); KK.n[k].y += wy; KK.n[k].x = side * (Math.abs(KK.n[k].x) - wx + wxx);
      place(KK.t[k], tx, tz, side, phi + psi, [wx, 0]); KK.t[k].y += wy; KK.t[k].x = side * (Math.abs(KK.t[k].x) - wx + wxx);
    }
  }
  var A = V(), B = V(), Pt = V();
  function poly3(out, pts, u) { // along a chain of points by a 0..1 share, equal steps per bone
    var n = pts.length - 1, s = Math.min(n - 1e-6, u * n), i = Math.floor(s);
    return out.copy(pts[i]).lerp(pts[i + 1], s - i);
  }
  var R1 = V(), R2 = V(), UPV = new T.Vector3(0, 1, 0);
  function rib(n, a, b, w) {
    R1.copy(b).sub(a); R2.crossVectors(R1, UPV).normalize().multiplyScalar(w / 2);
    var k = n * 12, y = 0.012;
    bpos[k] = a.x + R2.x; bpos[k + 1] = a.y + R2.y + y; bpos[k + 2] = a.z + R2.z;
    bpos[k + 3] = a.x - R2.x; bpos[k + 4] = a.y - R2.y + y; bpos[k + 5] = a.z - R2.z;
    bpos[k + 6] = b.x + R2.x * 0.6; bpos[k + 7] = b.y + R2.y * 0.6 + y; bpos[k + 8] = b.z + R2.z * 0.6;
    bpos[k + 9] = b.x - R2.x * 0.6; bpos[k + 10] = b.y - R2.y * 0.6 + y; bpos[k + 11] = b.z - R2.z * 0.6;
  }
  function setV(n, p) { pos[n * 3] = p.x; pos[n * 3 + 1] = p.y; pos[n * 3 + 2] = p.z; }
  var chain = [[], [], [], []], arm = [];

  function pose(p) {
    var cam = p.camber == null ? 0.04 : p.camber;
    panels.forEach(function (pn) {
      var side = pn.a === 0 ? 1 : Math.sign(pn.a), KK = side > 0 ? K : KL;
      if (pn.kind === 'arm') {
        wingPoints(KK, side, p);
        arm = [KK.S, KK.E, KK.W];
        for (var k = 0; k < 4; k++) chain[k] = [KK.W, KK.n[k], KK.t[k]];
        for (var i = 0; i < pn.nu; i++) {
          var u = i / (pn.nu - 1);
          poly3(A, arm, u);
          // Trailing edge from the foot to the fifth finger's tip, scalloped in toward the arm.
          B.copy(KK.H).lerp(KK.t[3], u); B.lerp(A, 0.28 * Math.sin(Math.PI * u));
          for (var j = 0; j < pn.nv; j++) {
            var v = j / (pn.nv - 1);
            Pt.copy(A).lerp(B, v); Pt.y += cam * Math.sin(Math.PI * v) * (0.4 + 0.6 * Math.sin(Math.PI * u));
            setV(pn.at + i * pn.nv + j, Pt);
          }
        }
      } else if (pn.kind === 'hand') {
        var m = Math.abs(pn.a), ca = chain[m - 1], cb = chain[m]; // between finger m+1 and m+2
        for (i = 0; i < pn.nu; i++) {
          var r = i / (pn.nu - 1);
          poly3(A, ca, r); poly3(B, cb, r);
          for (j = 0; j < pn.nv; j++) {
            var a2 = j / (pn.nv - 1);
            Pt.copy(A).lerp(B, a2);
            Pt.lerp(KK.W, 0.34 * Math.sin(Math.PI * a2) * r * r * r);
            Pt.y += cam * 0.6 * Math.sin(Math.PI * a2) * r;
            setV(pn.at + i * pn.nv + j, Pt);
          }
        }
      } else {
        // The tail skin, between the feet and a short tail, scalloped at its back edge.
        for (i = 0; i < pn.nu; i++) {
          var u2 = i / (pn.nu - 1), xs = lerp(-FOOT[0], FOOT[0], u2);
          A.set(xs, 0.005, lerp(0.12, FOOT[1], Math.pow(Math.abs(2 * u2 - 1), 6)));
          B.set(xs * 0.45, 0.005, 0.27 + 0.05 * Math.sin(Math.PI * u2));
          for (j = 0; j < pn.nv; j++) { Pt.copy(A).lerp(B, j / (pn.nv - 1)); setV(pn.at + i * pn.nv + j, Pt); }
        }
      }
    });
    geo.attributes.position.needsUpdate = true; geo.computeVertexNormals(); geo.computeBoundingSphere();
    var nb = 0;
    [K, KL].forEach(function (KK) {
      var cs = [[KK.S, KK.E, 0.03], [KK.E, KK.W, 0.026]];
      for (var k = 0; k < 4; k++) { cs.push([KK.W, KK.n[k], 0.018]); cs.push([KK.n[k], KK.t[k], 0.011]); }
      cs.slice(0, 10).forEach(function (c) { rib(nb++, c[0], c[1], c[2]); });
    });
    bgeo.attributes.position.needsUpdate = true; bgeo.computeVertexNormals();
    [K, KL].forEach(function (KK, s) {
      var sh = shoulders[s]; sh.position.copy(KK.S).lerp(KK.E, 0.3); sh.position.x *= 0.8; sh.rotation.z = (s ? -1 : 1) * Math.atan2(KK.E.y - KK.S.y, Math.abs(KK.E.x - KK.S.x)) * 0.8;
      var th = thumbs[s]; th.position.copy(KK.W); th.position.z -= 0.03;
      th.rotation.set(-Math.PI / 2 - 0.3, 0, (s ? 1 : -1) * 0.4);
    });
  }

  // A wing beat by its phase (0..1): down with the hand spread, up with it half folded.
  function beat(ph, strength) {
    var k = strength == null ? 1 : strength, ph1 = ph - Math.floor(ph), p = {};
    if (ph1 < 0.5) { var d = ph1 / 0.5, e = 0.5 - 0.5 * Math.cos(Math.PI * d);
      p.phi = lerp(58, -38, e) * D * k; p.fold = lerp(0.32, 0, Math.min(1, d * 3)); p.psi = 16 * D * k; p.camber = 0.06; }
    else { var d2 = (ph1 - 0.5) / 0.5, e2 = 0.5 - 0.5 * Math.cos(Math.PI * d2);
      p.phi = lerp(-38, 58, e2) * D * k; p.fold = d2 < 0.35 ? lerp(0, 0.55, d2 / 0.35) : lerp(0.55, 0.32, (d2 - 0.35) / 0.65); p.psi = -22 * D * k; p.camber = 0.01; }
    return p;
  }
  var GLIDE = { phi: 6 * D, fold: 0.04, psi: 4 * D, camber: 0.05 };
  var TUCK = { phi: 70 * D, fold: 1, psi: 0, camber: 0 };

  pose(GLIDE);
  // The skin's picture is pinned to the spread wing, so it creases and folds with it.
  for (var vi = 0; vi < nVert; vi++) { uv[vi * 2] = pos[vi * 3] * 1.6 + 0.5; uv[vi * 2 + 1] = pos[vi * 3 + 2] * 1.6 + 0.5; }
  geo.attributes.uv.needsUpdate = true;
  return { group: g, pose: pose, beat: beat, GLIDE: GLIDE, TUCK: TUCK,
    dispose: function () { g.traverse(function (m) { if (m.geometry) m.geometry.dispose(); }); mat.dispose(); furMat.dispose(); dark.dispose(); boneMat.dispose(); } };
}

export { SKIN, makeBat };
