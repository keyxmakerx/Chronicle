// ==================== Vampire ====================
// Polished bone-white dice with blood-red numbers, old silver inlaid between the faces, carried in by a
// few bats. The bats only follow a
// die's own flight, so a throw's result is the same as with any other dice.
import { mix, mulberry, paintNumeral, registerSet, registerSetting, strokeW, hexA } from '../engine.js';
import { makeBat } from '../crits/bat.js';

var VAMP = [
  { key: 'blood', name: 'Bone and blood', note: 'Bone-white with blood-red numbers', face: ['#fbf4e8', '#d8c8b0'], ink: '#b0061a', keyline: 'rgba(40,0,6,.9)',
    burn: '#ff3a3a', base: { grad: ['#fbf4e8', '#c8b49a'], rough: 0.3 } },
  { key: 'night', name: 'Moonless', note: 'Black with crimson numbers', face: ['#2a2430', '#0c0a10'], ink: '#ff2a3a', keyline: 'rgba(0,0,0,.95)',
    burn: '#ff5a5a', base: { grad: ['#3a3040', '#08060a'], rough: 0.28 } },
  { key: 'silver', name: 'Silver and violet', note: 'Pale silver with violet numbers', face: ['#eef0f6', '#b8bccc'], ink: '#6a18c0', keyline: 'rgba(16,4,30,.9)',
    burn: '#c08aff', base: { grad: ['#eef0f6', '#a0a4b8'], rough: 0.25 } }
];

// The first few dice of a throw get a bat each, the first of them two more beside it; all are gone
// before the dice settle.
var HOLD = 0.42, AWAY = 2.1, CARRY = 3, ESCORTS = 2;

// One bat flying in the scene: show() puts it at b.pos, heading along b.dir.
function flyer(T, hd, size, beatHz, ph0) {
  var b = makeBat(T, { hd: hd }); b.group.visible = false; b.group.scale.setScalar(0);
  b.size = size; b.hz = beatHz; b.ph = ph0; b.pos = new T.Vector3(); b.dir = new T.Vector3(0, 0, 1);
  return b;
}
function show(b, t, k, hard) {
  // Heads where it flies (the bat's head is its -z); bobs with each downstroke.
  var g = b.group, ph = b.ph + t * b.hz * (hard ? 1.25 : 1);
  g.position.copy(b.pos); g.position.y += Math.sin(ph * 6.283) * 0.04 * b.size;
  g.rotation.set(0, Math.atan2(-b.dir.x, -b.dir.z), 0);
  var sc = b.size * Math.max(0, k); g.scale.setScalar(sc); g.visible = sc > 1e-3;
  if (g.visible) b.pose(b.beat(ph, hard ? 1 : 0.9));
}

function vampBuild(T, die, q) {
  var hd = q.detail !== 'basic', R = die.rest, bats = null, t = 0, last = null, vel = new T.Vector3(), done = false;
  var P = new T.Vector3(), Y = new T.Vector3(0, 1, 0), side = new T.Vector3();
  function free() {
    (bats || []).forEach(function (b) { if (b.group.parent) b.group.parent.remove(b.group); b.dispose(); });
    bats = []; done = true;
  }
  return { parts: [],
    tick: function (dt, spin, skipped) {
      if (done) return;
      var g = die.group, scene = g.parent; if (!scene) return;
      // A skipped throw puts the die straight down where it lands, so the bats go at once.
      if (skipped) { free(); return; }
      var wp = g.position;
      if (!bats) {
        // Only a thrown die calls bats: one set down still (Calm, a portrait) never turns.
        if (!(spin > 0.5)) return;
        // Counted per throw, which has a scene of its own.
        var slot = scene.userData.vampCarried || 0; scene.userData.vampCarried = slot + 1;
        if (slot >= CARRY) { free(); return; }
        bats = [];
        var carrier = flyer(T, hd, R * (1.6 + 0.15 * Math.random()), 3.6 + Math.random() * 0.8, Math.random());
        carrier.role = 'carry'; bats.push(carrier);
        if (slot === 0) for (var i = 0; i < ESCORTS; i++) {
          var e = flyer(T, hd, R * (1.25 + 0.3 * Math.random()), 3.8 + Math.random() * 1.2, Math.random());
          e.role = 'escort'; e.side = i ? -1 : 1; e.lead = 0.6 + Math.random() * 1.2; e.lift = 2 + Math.random(); e.turn = (Math.random() - 0.5) * 0.9; bats.push(e);
        }
        bats.forEach(function (b) { scene.add(b.group); });
      }
      t += dt;
      if (last && t < HOLD) { var v = P.copy(wp).sub(last).divideScalar(Math.max(dt, 1e-3)); v.y = 0; vel.lerp(v, 0.5); }
      last = (last || new T.Vector3()).copy(wp);
      if (t > AWAY) { free(); return; }
      var fade = Math.min(1, t / 0.12) * (1 - Math.max(0, (t - AWAY + 0.35) / 0.35));
      var heading = vel.lengthSq() > 1e-4 ? P.copy(vel).normalize() : P.set(0, 0, 1), sp = Math.max(vel.length() * 1.1, 9 * R);
      side.crossVectors(Y, heading);
      bats.forEach(function (b) {
        if (b.role === 'carry') {
          if (t < HOLD) { b.pos.set(wp.x, wp.y + R * 1.35, wp.z); b.dir.copy(heading); }
          else { b.dir.applyAxisAngle(Y, 0.5 * dt); b.pos.addScaledVector(b.dir, sp * dt); b.pos.y += (wp.y + 2.6 * R - b.pos.y) * Math.min(1, dt * 2.5); }
          show(b, t, fade, t < HOLD);
        } else {
          // Escorts fly beside and a little ahead of the throw, then peel off to their side and climb away.
          if (t < HOLD) { b.pos.copy(wp).addScaledVector(side, b.side * 2.6 * R).addScaledVector(heading, b.lead * R); b.pos.y = wp.y + b.lift * R; b.dir.copy(heading); }
          else { b.dir.applyAxisAngle(Y, b.side * (0.9 + b.turn) * dt); b.pos.addScaledVector(b.dir, sp * 1.05 * dt); b.pos.y += 1.2 * R * dt; }
          show(b, t, fade, false);
        }
      });
    },
    dispose: free };
}

// Cathedral silver on the bone bars between the faces, never on a face, so the numbers stay as clean as
// the plain die's: one thin inlaid line down the middle of each bar, and a small rose where bars meet.
// The bars are found on the die's own body, so the silver sits flush on the rounded bevel.
function roseGeo(T) {
  var sh = new T.Shape(), n = 6;
  for (var i = 0; i <= n * 8; i++) {
    var a = i / (n * 8) * Math.PI * 2, petal = Math.pow(Math.abs(Math.cos(a * n / 2)), 0.6), r = 0.45 + 0.55 * petal;
    if (i) sh.lineTo(Math.cos(a) * r, Math.sin(a) * r); else sh.moveTo(Math.cos(a) * r, Math.sin(a) * r);
  }
  var hole = new T.Path(); hole.absarc(0, 0, 0.22, 0, Math.PI * 2, true); sh.holes.push(hole);
  var g = new T.ExtrudeGeometry(sh, { depth: 0.18, bevelEnabled: true, bevelThickness: 0.08, bevelSize: 0.06, bevelSegments: 2, curveSegments: 4 });
  g.translate(0, 0, -0.12); return g;
}
registerSetting('cathedral', function (T, die, kit) {
  var sd = die.sd, size = die.size, hd = die.q.detail !== 'basic', body = new T.Mesh(die.body.geo);
  body.updateMatrixWorld(true);
  var ray = new T.Raycaster(), V = function (p) { return new T.Vector3(p.x, p.y, p.z); };
  function onBody(p, n, lift) {
    ray.set(p.clone().multiplyScalar(size).addScaledVector(n, size), n.clone().negate());
    var hit = ray.intersectObject(body, false)[0];
    return (hit ? hit.point : p.clone().multiplyScalar(size)).addScaledVector(n, lift);
  }
  var silver = kit.metal({ color: '#a8a39a', roughness: 0.34, envMapIntensity: 1.0 }), parts = [];
  var edges = {}, faceN = sd.faces.map(function (f) { return V(f.n).normalize(); });
  sd.faces.forEach(function (f, fi) {
    f.idx.forEach(function (a, k) { var b = f.idx[(k + 1) % f.idx.length], key = Math.min(a, b) + '_' + Math.max(a, b); (edges[key] = edges[key] || { a: a, b: b, f: [] }).f.push(fi); });
  });
  var R = size * 0.018, N = hd ? 7 : 4;
  Object.keys(edges).forEach(function (key) {
    var e = edges[key]; if (e.f.length < 2) return;
    var n = faceN[e.f[0]].clone().add(faceN[e.f[1]]).normalize(), A = V(sd.v[e.a]), B = V(sd.v[e.b]), pts = [];
    // Stop short of the corners, where the rose sits.
    for (var i = 0; i <= N; i++) { var u = 0.17 + 0.66 * i / N, p = A.clone().lerp(B, u); pts.push(onBody(p, n, R * 0.25)); }
    var geo = new T.TubeGeometry(new T.CatmullRomCurve3(pts), hd ? 14 : 6, R, hd ? 6 : 4, false);
    parts.push(new T.Mesh(geo, silver));
  });
  var rose = roseGeo(T), Z = new T.Vector3(0, 0, 1), rs = size * 0.09;
  sd.v.forEach(function (v) {
    var n = V(v).normalize(), m = new T.Mesh(rose, silver);
    m.position.copy(onBody(V(v), n, size * 0.004)); m.quaternion.setFromUnitVectors(Z, n); m.scale.setScalar(rs);
    parts.push(m);
  });
  // One mesh for all of it, so a table of twelve dice costs twelve draws, not hundreds.
  var pos = [], nor = [];
  parts.forEach(function (m) {
    m.updateMatrix();
    var g = m.geometry.index ? m.geometry.toNonIndexed() : m.geometry.clone();
    g.applyMatrix4(m.matrix);
    for (var i = 0; i < g.attributes.position.array.length; i++) { pos.push(g.attributes.position.array[i]); nor.push(g.attributes.normal.array[i]); }
    g.dispose(); if (m.geometry !== rose) m.geometry.dispose();
  });
  rose.dispose();
  var all = new T.BufferGeometry();
  all.setAttribute('position', new T.Float32BufferAttribute(pos, 3)); all.setAttribute('normal', new T.Float32BufferAttribute(nor, 3));
  return { parts: [new T.Mesh(all, silver)] };
});
registerSet({
  key: 'vampire', name: 'Vampire', note: 'Bone-white dice with blood-red numbers. A few bats carry them in when thrown, and leave.',
  show: 'enamel', bev: 0.08, colours: VAMP, setting: 'cathedral',
  paint: function (g, lay, c, seed) {
    var cv = lay.cv, k = cv / 256, w = strokeW(lay) * 1.2, rnd = mulberry(seed * 7 + 3);
    var gr = g.createRadialGradient(cv * 0.4, cv * 0.35, 0, cv / 2, cv / 2, cv * 0.75); gr.addColorStop(0, c.face[0]); gr.addColorStop(1, c.face[1]);
    g.fillStyle = gr; g.fillRect(0, 0, cv, cv);
    for (var i = 0; i < 70; i++) { g.fillStyle = hexA(c.face[1], 0.06 + rnd() * 0.08); g.beginPath(); g.arc(rnd() * cv, rnd() * cv, (4 + rnd() * 22) * k, 0, 6.283); g.fill(); }
    g.lineJoin = 'round';
    g.fillStyle = g.strokeStyle = c.keyline; paintNumeral(g, lay, lay.style, w * 1.7);
    g.fillStyle = g.strokeStyle = c.ink; paintNumeral(g, lay, lay.style, w);
  },
  surface: function (g, lay) { var w = strokeW(lay) * 1.2; g.fillStyle = 'rgb(0,90,0)'; g.fillRect(0, 0, lay.cv, lay.cv); g.fillStyle = g.strokeStyle = 'rgb(0,40,0)'; paintNumeral(g, lay, lay.style, w); },
  height: function (g, lay) { var w = strokeW(lay) * 1.2; g.fillStyle = '#ffffff'; g.fillRect(0, 0, lay.cv, lay.cv); g.fillStyle = g.strokeStyle = '#606060'; paintNumeral(g, lay, lay.style, w); },
  rim: function (c) { return { col: mix(c.face[1], '#000000', 0.15), rough: 0.3, metal: 0 }; },
  build: vampBuild,
  cover: function (c) { return c.key === 'night' ? 0 : 0.6; }
});
