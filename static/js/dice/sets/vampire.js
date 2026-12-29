// ==================== Vampire swarm ====================
// Polished bone-white dice with blood-red numbers, and a swarm of small bats that flies in once the die
// rests, wheels round it for a few seconds, then thins to a few that keep circling slowly. Only the
// tick moves them, so Calm (which sets dice down without ticking) shows no bats at all.
import { mix, mulberry, paintNumeral, registerSet, strokeW, hexA } from '../engine.js';

// bat: [wing, body]; eye: their eyes.
var VAMP = [
  { key: 'blood', name: 'Bone and blood', note: 'Bone-white with blood-red numbers, crimson bats', face: ['#fbf4e8', '#d8c8b0'], ink: '#b0061a', keyline: 'rgba(40,0,6,.9)',
    bat: ['#a8101e', '#3a0408'], eye: '#ffd040', burn: '#ff3a3a', base: { grad: ['#fbf4e8', '#c8b49a'], rough: 0.3 } },
  { key: 'night', name: 'Moonless', note: 'Black with crimson numbers, red-eyed bats', face: ['#2a2430', '#0c0a10'], ink: '#ff2a3a', keyline: 'rgba(0,0,0,.95)',
    bat: ['#c01830', '#4a0610'], eye: '#ff6040', burn: '#ff5a5a', base: { grad: ['#3a3040', '#08060a'], rough: 0.28 } },
  { key: 'silver', name: 'Silver and violet', note: 'Pale silver with violet numbers, violet bats', face: ['#eef0f6', '#b8bccc'], ink: '#6a18c0', keyline: 'rgba(16,4,30,.9)',
    bat: ['#8a3ae0', '#2a0850'], eye: '#c0ff6a', burn: '#c08aff', base: { grad: ['#eef0f6', '#a0a4b8'], rough: 0.25 } }
];

function wingGeo(T) {
  // One wing, root at the origin, reaching along +x: three finger bones and a scalloped trailing edge.
  var s = new T.Shape();
  s.moveTo(0, 0.05); s.lineTo(0.35, 0.22); s.lineTo(0.7, 0.3); s.lineTo(1.0, 0.18);
  s.quadraticCurveTo(0.86, 0.02, 0.88, -0.14); s.quadraticCurveTo(0.7, -0.06, 0.6, -0.2); s.quadraticCurveTo(0.45, -0.1, 0.32, -0.24); s.quadraticCurveTo(0.2, -0.1, 0.0, -0.12);
  var g = new T.ShapeGeometry(s, 4); g.rotateX(-Math.PI / 2); return g;
}

function vampBuild(T, die, q) {
  var c = die.th, hd = q.detail !== 'basic', R = die.rest, N = hd ? 16 : 9;
  var wm = new T.MeshStandardMaterial({ color: c.bat[0], roughness: 0.6, metalness: 0, side: T.DoubleSide, emissive: c.bat[0], emissiveIntensity: 0.25 });
  var bm = new T.MeshStandardMaterial({ color: c.bat[1], roughness: 0.5, metalness: 0 });
  var wg = wingGeo(T), bg = new T.SphereGeometry(1, 8, 6); bg.scale(0.13, 0.11, 0.3);
  var eg = new T.SphereGeometry(0.035, 6, 4), em = new T.MeshBasicMaterial({ color: c.eye, toneMapped: false });
  var wings = new T.InstancedMesh(wg, wm, N * 2), bodies = new T.InstancedMesh(bg, bm, N), eyes = new T.InstancedMesh(eg, em, N * 2);
  // Every instance starts folded to nothing: an untouched one would sit full size in the die's middle.
  var Z0 = new T.Matrix4().makeScale(0, 0, 0);
  [wings, bodies, eyes].forEach(function (m) { m.frustumCulled = false; m.castShadow = m !== eyes; for (var j = 0; j < m.count; j++) m.setMatrixAt(j, Z0); });
  var bats = [];
  for (var i = 0; i < N; i++) bats.push({ r: 1.55 + Math.random() * 0.9, h: 0.35 + Math.random() * 1.0, a: Math.random() * 6.283, w: (0.7 + Math.random() * 0.6) * (i % 5 ? 1 : -0.8),
    f: 7 + Math.random() * 4, ph: Math.random() * 6.283, sz: 0.32 + Math.random() * 0.16, bob: Math.random() * 6.283 });
  var M = new T.Matrix4(), Mi = new T.Matrix4(), Q = new T.Quaternion(), Qw = new T.Quaternion(), S = new T.Vector3(), P = new T.Vector3(), Pw = new T.Vector3(), O = new T.Vector3(), Y = new T.Vector3(0, 1, 0), Z = new T.Vector3(0, 0, 1), X = new T.Vector3(1, 0, 0);
  var wq = new T.Quaternion(), wp = new T.Vector3(), inv = new T.Matrix4(), stir = 1, still = 0, gather = 0, t = 0, KEEP = hd ? 5 : 3;
  function put(m, i, pos, quat, sc) { M.compose(pos, quat, S.setScalar(sc)); m.setMatrixAt(i, M); }
  return { parts: [wings, bodies, eyes],
    tick: function (dt, spin) {
      dt = Math.min(dt, 0.05); t += dt; var g = wings.parent; if (!g) return;
      // The swarm scatters while the die tumbles and gathers a second after it settles.
      stir = Math.max(stir * Math.exp(-dt * 1.8), Math.min(1, (spin || 0) / 6));
      still = (spin || 0) < 0.5 ? still + dt : 0;
      var want = (1 - stir) * Math.min(1, Math.max(0, still - 1)); gather += (want - gather) * Math.min(1, dt * 1.6);
      g.updateMatrixWorld(true); g.getWorldPosition(wp); inv.copy(g.matrixWorld).invert(); g.getWorldQuaternion(wq); wq.invert();
      var floor = wp.y - R;
      bats.forEach(function (b, i) {
        b.a += dt * b.w * 0.9;
        // Out of sight (folded to nothing) until they gather, flying in from far out; after a few seconds
        // all but the first few fly off again, so a table of these dice doesn't stay busy.
        var k = gather * (i < KEEP ? 1 : 1 - Math.min(1, Math.max(0, (still - 6 - i * 0.12) / 1.5))), rr = R * (b.r + (1 - k) * 3), hh = floor + R * (b.h + 0.12 * Math.sin(t * 1.3 + b.bob)) + (1 - k) * 2 * R;
        Pw.set(wp.x + Math.cos(b.a) * rr, hh, wp.z + Math.sin(b.a) * rr);
        // Facing along its flight, banked into the turn.
        var dir = b.w > 0 ? 1 : -1, yaw = dir > 0 ? Math.PI - b.a : -b.a;
        Qw.setFromAxisAngle(Y, yaw).multiply(Q.setFromAxisAngle(Z, dir * 0.35));
        var sc = R * b.sz * (k > 0.02 ? Math.min(1, k * 1.5) : 0);
        P.copy(Pw).applyMatrix4(inv); var ql = wq.clone().multiply(Qw);
        put(bodies, i, P, ql, sc);
        var flap = Math.sin(t * b.f + b.ph) * 0.9;
        [1, -1].forEach(function (side, j) {
          // The left wing is the right one mirrored (its x scale is negative), so it turns the other way to beat with it.
          var qq = ql.clone().multiply(Q.setFromAxisAngle(Z, side * flap));
          O.set(side * 0.08, 0, -0.05).applyQuaternion(ql).multiplyScalar(sc); M.compose(P.clone().add(O), qq, S.set(side * sc, sc, sc)); wings.setMatrixAt(i * 2 + j, M);
          O.set(side * 0.05, 0.05, -0.26).applyQuaternion(ql).multiplyScalar(sc); put(eyes, i * 2 + j, P.clone().add(O), ql, sc);
        });
      });
      wings.instanceMatrix.needsUpdate = bodies.instanceMatrix.needsUpdate = eyes.instanceMatrix.needsUpdate = true;
    },
    dispose: function () { [wings, bodies, eyes, wg, bg, eg, wm, bm, em].forEach(function (o) { o.dispose(); }); } };
}

registerSet({
  key: 'vampire', name: 'Vampire swarm', note: 'Bone-white dice with blood-red numbers. A swarm of bats gathers and wheels round the die while it rests.',
  show: 'enamel', bev: 0.08, colours: VAMP,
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
