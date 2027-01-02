// The stage the 3D crits and fumbles run on. The camera never moves. When the moment lands the room light dims and the effect's own light takes
// over, casting real shadows; everything it adds is a mesh or sprite at a real depth round the die.
import { glowNumeral, smooth, out3, spray, spriteTex, shadeDie, tintDie, PX } from '../engine.js';
import { pictures } from './kit.js';
import { T, titleCard, hump, at, ADD } from './fx3d.js';

export var TEN = await pictures('fx3d', ['tentacle', 'void', 'starring']);
export var G2 = await pictures('fx3d', ['burst_crack']);
export var rnd = Math.random, UP = new T.Vector3(0, 1, 0);
export { T, smooth, out3, spray, spriteTex, shadeDie, tintDie, hump, at, ADD, glowNumeral };

export function clamp01(x) { return x < 0 ? 0 : x > 1 ? 1 : x; }
export function backOut(x) { var c = 1.7; x = clamp01(x) - 1; return 1 + (c + 1) * x * x * x + c * x * x; }
export function addMat(o) { var m = new T.MeshBasicMaterial(Object.assign({ transparent: true, depthWrite: false, toneMapped: false }, o)); Object.assign(m, ADD); return m; }
export function glowSprite(color, size) { var m = new T.SpriteMaterial({ map: spriteTex(T), color: color, transparent: true, opacity: 0, depthWrite: false, toneMapped: false }); Object.assign(m, ADD); var sp = new T.Sprite(m); sp.scale.setScalar(size || 1); return sp; }
// A depth-only sheet just under the table: the table is see-through, so anything rising out of it or
// stuck into it would show below; drawn first, it hides every part under the surface.
export function underMask(x, size) {
  var m = new T.Mesh(new T.PlaneGeometry(size, size), new T.MeshBasicMaterial({ colorWrite: false, depthWrite: true }));
  m.rotation.x = -Math.PI / 2; // An echo has no centre of its own, only where its die lies.
  var at0 = x.c || x.p0; m.position.set(at0.x, -0.003, at0.z); m.renderOrder = -50; x.add(m); return m;
}
// A flat dark patch on the table (normal blend that never writes the canvas's alpha).
export function shade(size, color) {
  var m = new T.MeshBasicMaterial({ map: spriteTex(T), color: color || '#000000', transparent: true, opacity: 0, depthWrite: false });
  m.blending = T.CustomBlending; m.blendSrc = T.SrcAlphaFactor; m.blendDst = T.OneMinusSrcAlphaFactor; m.blendSrcAlpha = T.ZeroFactor; m.blendDstAlpha = T.OneFactor;
  var p = new T.Mesh(new T.PlaneGeometry(size, size), m); p.rotation.x = -Math.PI / 2; return p;
}
export function decal(tex, size, add) {
  var m = add ? addMat({ map: tex, opacity: 0 }) : new T.MeshBasicMaterial({ map: tex, transparent: true, opacity: 0, depthWrite: false });
  if (!add) { m.blending = T.CustomBlending; m.blendSrc = T.SrcAlphaFactor; m.blendDst = T.OneMinusSrcAlphaFactor; m.blendSrcAlpha = T.ZeroFactor; m.blendDstAlpha = T.OneFactor; }
  var p = new T.Mesh(new T.PlaneGeometry(size, size), m); p.rotation.x = -Math.PI / 2; return p;
}
function free(o) { o.traverse(function (m) { if (m.geometry) m.geometry.dispose(); if (m.material) { [].concat(m.material).forEach(function (mt) { if (mt.map && mt.map.userData && !mt.map.userData.shared && mt.map !== spriteTex(T)) mt.map.dispose(); mt.dispose(); }); } if (m.dispose && m.isLight) m.dispose(); }); }

// Takes the tilt out of a die an effect turned, by f (0 to 1): the turn about the upright is kept, so a
// spun or dragged die stays as it is, but it comes to lie flat with its number up and back down on the
// table. Run over the effect's fade, and in full on its last frame, so a skipped crit (which jumps to
// the end) leaves no die tipped either.
var QA = new T.Quaternion(), QB = new T.Quaternion();
function settle(x, f) {
  if (f <= 0) return;
  var g = x.die.group, d = QA.copy(g.quaternion).multiply(QB.copy(x.q0).invert()), tw = QB.set(0, d.y, 0, d.w), n = tw.length();
  if (n < 1e-6) tw.identity(); else tw.normalize();
  g.quaternion.slerp(tw.multiply(x.q0), f);
  g.position.y += (x.rest - g.position.y) * f;
}

// Where something that hovers beside the die goes (a loose hole, a white hole): of 24 directions round
// it, the one whose spot has the most room from every other die and from the board's edge, leaning
// toward the table's middle when room is equal. r is the thing's reach. The point carries k, how far to
// shrink it (1 is full size, never under 0.45) when even the best side has less room than r, so it
// covers another die's number as little as it can and stays on the board. Two d10s land close together, so this matters on every Draw Steel roll.
export function roomBeside(x, dist, h, r) {
  var st = x.st, c = x.c, s = x.s, others = (st.dice || []).filter(function (d) { return d !== x.die; });
  var top = -st.hh + (st.padTop || 0) / PX, mid = new T.Vector3(-c.x, 0, -c.z), best = null;
  if (mid.length() > 1e-6) mid.normalize();
  for (var i = 0; i < 24; i++) {
    var a = i / 24 * 6.283, dx = Math.cos(a), dz = Math.sin(a);
    var m = 0.45 * r, px = Math.max(-st.hw + m, Math.min(st.hw - m, c.x + dx * dist)), pz = Math.max(top + m, Math.min(st.hh - m, c.z + dz * dist));
    // Its own die counts only when the board's edge has pushed the spot in closer than asked.
    var own = Math.hypot(px - c.x, pz - c.z), room = own < dist - 1e-3 ? Math.max(0, own - s) : Infinity;
    room = Math.min(room, px + st.hw, st.hw - px, pz - top, st.hh - pz);
    others.forEach(function (d) { var q = d.group.position; room = Math.min(room, Math.max(0, Math.hypot(q.x - px, q.z - pz) - d.size)); });
    var score = Math.min(room, r) + 0.15 * s * (dx * mid.x + dz * mid.z);
    if (!best || score > best.score) best = { score: score, room: room, x: px, z: pz };
  }
  var P = new T.Vector3(best.x, h, best.z); P.k = Math.max(0.45, Math.min(1, best.room / r)); return P;
}

// The grand die's moment. o: { title, sub, color, fumble, key, reach, dark, life, e0, slow, place, build(x) -> tick(x) }. reach is how far the key
// light carries, in die sizes; slow is the speed of the short held beat at e0 (1 for none); place is where the title card sits.
export function stage(o) {
  return function (st, die, fi, th, how) {
    var c = at(die), s = die.size, t = 0, E0 = o.e0 == null ? 0.55 : o.e0, LIFE = o.life || 9, objs = [], drops = [], lit = false, flags = {};
    var dimmed = [], floor = null;
    st.scene.children.forEach(function (m) { if (m.isLight && !m.userData.ten) dimmed.push({ l: m, i: m.intensity }); if (m.material && m.material.isShadowMaterial) floor = { m: m.material, o: m.material.opacity }; });
    var key = new T.PointLight(o.key || '#ffffff', 0, (o.reach || 16) * s, 1.1); key.userData.ten = 1; key.castShadow = st.q.detail !== 'basic'; key.shadow.mapSize.set(512, 512); key.shadow.bias = -0.002; key.shadow.radius = 4;
    key.position.set(c.x + 0.35 * s, 2.4 * s, c.z + 0.5 * s); st.scene.add(key);
    var card = titleCard(st, o.title || (o.fumble ? 'NATURAL 1' : 'NATURAL 20'), o.sub, o.color, !!o.fumble, o.place);
    var x = { st: st, die: die, fi: fi, how: how || {}, c: c, s: s, E0: E0, LIFE: LIFE, key: key, rest: die.group.position.y, q0: die.group.quaternion.clone(),
      add: function (m) { if (m.isLight) m.userData.ten = 1; st.scene.add(m); objs.push(m); return m; }, drop: function (f) { drops.push(f); },
      once: function (k, f) { if (!flags[k]) { flags[k] = 1; f(); } }, fx: function (f) { st.fx.push(f); } };
    var tick = o.build(x);
    // The frame that starts an effect is drawn before its first update, so its pieces take their places now.
    x.t = x.dt = x.k = x.night = 0; x.e = -E0; tick(x);
    return { update: function (dt) {
      var rate = t > E0 && t < E0 + 0.14 ? o.slow || 0.1 : 1, d = dt * rate; t += d;
      x.t = t; x.dt = d; x.e = t - E0; x.k = smooth(0, 0.5, t) * (1 - smooth(LIFE - 1.2, LIFE, t));
      x.night = x.k * smooth(E0 - 0.3, E0 + 0.7, t) * (o.dark == null ? 1 : o.dark);
      dimmed.forEach(function (q) { q.l.intensity = q.i * (1 - 0.68 * x.night); }); if (floor) floor.m.opacity = floor.o + 0.4 * x.night;
      tick(x);
      settle(x, t >= LIFE ? 1 : smooth(LIFE - 1.2, LIFE - 0.2, t));
      card.set(clamp01((t - E0 - 0.2) / 3.4));
      if (!lit && t > 0.05) { lit = true; glowNumeral(die, fi, o.ink || '#ffffff', o.fumble ? 0.45 : 1); }
      if (t >= LIFE) {
        dimmed.forEach(function (q) { q.l.intensity = q.i; }); if (floor) floor.m.opacity = floor.o;
        st.scene.remove(key); key.dispose(); card.drop(); objs.forEach(function (m) { st.scene.remove(m); free(m); }); drops.forEach(function (f) { f(); });
        shadeDie(die, 1); tintDie(die, '#000000', 0); return false;
      }
      return true;
    } };
  };
}

// Another die of the same kind, acted on by the grand one. x.gc is the grand die's centre.
export function echoStage(build, beat) {
  return function (st, die, fi, th, e) {
    var t = 0, objs = [], drops = [], flags = {}, s = die.size, end = 8.6 - beat - 0.1 * e.order;
    var x = { st: st, die: die, fi: fi, s: s, from: e.from, gc: at(e.from), gs: e.from.size, order: e.order, end: end, p0: die.group.position.clone(), q0: die.group.quaternion.clone(), rest: die.group.position.y,
      add: function (m) { st.scene.add(m); objs.push(m); return m; }, drop: function (f) { drops.push(f); }, once: function (k, f) { if (!flags[k]) { flags[k] = 1; f(); } }, fx: function (f) { st.fx.push(f); } };
    // Where a pulled die may stop: stepped back along its path until it is clear of every other die.
    x.clearTo = function (to) { var P = to.clone(), others = st.dice.filter(function (d) { return d !== die && d !== e.from; });
      // Dice already being pulled count where they will end, not where they are now.
      var claimed = st._pullTo = st._pullTo || [];
      for (var n = 0; n < 24; n++) { var ok = others.every(function (d) { var q = d._pullTo || d.group.position; return Math.hypot(q.x - P.x, q.z - P.z) > 2.15 * s; }); if (ok) break; P.lerp(x.p0, 0.12); }
      die._pullTo = P.clone(); x.drop(function () { die._pullTo = null; }); return P; };
    x.dir = new T.Vector3(x.p0.x - x.gc.x, 0, x.p0.z - x.gc.z); x.dist = x.dir.length(); x.dir.normalize(); x.side = new T.Vector3().crossVectors(UP, x.dir);
    var tick = build(x);
    x.t = x.dt = 0; x.k = 1; tick(x);
    return { update: function (dt) {
      t += dt; x.t = t; x.dt = dt; x.k = 1 - smooth(end - 1.2, end - 0.1, t);
      tick(x);
      settle(x, t >= end ? 1 : smooth(end - 1.2, end - 0.1, t));
      if (t >= end) { objs.forEach(function (m) { st.scene.remove(m); free(m); }); drops.forEach(function (f) { f(); }); shadeDie(die, 1); tintDie(die, '#000000', 0); return false; }
      return true;
    } };
  };
}

// A hole in the table: jagged walls going down from the surface and a floor far below. The table itself
// is the page, so seeing the inside walls from above is what reads as a hole.
export function pit(x, r, depth, o) {
  var J = o.jag == null ? 1 : o.jag, g = new T.CylinderGeometry(r, r * 0.8, depth, 48, 6, true); g.translate(0, -depth / 2, 0);
  var p = g.attributes.position, cols = new Float32Array(p.count * 3);
  for (var i = 0; i < p.count; i++) { var vx = p.getX(i), vz = p.getZ(i), vy = p.getY(i), a = Math.atan2(vz, vx), top = vy > -1e-4;
    var jag = top ? 1 + J * (0.18 * Math.sin(a * 7) * Math.sin(a * 3 + 1) + 0.1 * Math.sin(a * 17)) : 1 + 0.06 * Math.sin(a * 11 + vy);
    p.setX(i, vx * jag); p.setZ(i, vz * jag); var d = -vy / depth; cols[i * 3] = cols[i * 3 + 1] = cols[i * 3 + 2] = 1 - 0.85 * d; }
  g.setAttribute('color', new T.BufferAttribute(cols, 3)); g.computeVertexNormals();
  var wall = new T.Mesh(g, new T.MeshStandardMaterial({ color: o.wall || '#3a302a', roughness: 1, metalness: 0, side: T.BackSide, vertexColors: true, emissive: o.glow || '#000000', emissiveIntensity: 0 }));
  wall.receiveShadow = true;
  var floor = new T.Mesh(new T.CircleGeometry(r * 0.8, 48), o.floor || new T.MeshBasicMaterial({ color: '#000000' })); floor.rotation.x = -Math.PI / 2; floor.position.y = -depth + 0.001;
  // The table is see-through, so a depth-only sheet with the hole cut out hides every part of the pit
  // that lies under the table outside the opening; drawn first so the pit tests against it.
  var sq = 30 * r, shp = new T.Shape([new T.Vector2(-sq, -sq), new T.Vector2(sq, -sq), new T.Vector2(sq, sq), new T.Vector2(-sq, sq)]), hole = [];
  for (var k = 47; k >= 0; k--) { var a = k / 48 * 6.283, jag = 1 + J * (0.18 * Math.sin(a * 7) * Math.sin(a * 3 + 1) + 0.1 * Math.sin(a * 17)); hole.push(new T.Vector2(Math.cos(a) * r * jag, -Math.sin(a) * r * jag)); }
  shp.holes.push(new T.Path(hole));
  var mask = new T.Mesh(new T.ShapeGeometry(shp), new T.MeshBasicMaterial({ colorWrite: false, depthWrite: true }));
  mask.rotation.x = -Math.PI / 2; mask.position.y = -0.003; mask.renderOrder = -50;
  wall.renderOrder = floor.renderOrder = -40;
  var grp = new T.Group(); grp.add(mask); grp.add(wall); grp.add(floor); x.add(grp);
  return { group: grp, wall: wall, floor: floor };
}
