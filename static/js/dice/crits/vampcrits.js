// ---------- The Vampire dice's crits ----------
// On a 20 the blood crown, where glowing blood rises from the die in ribbons and hardens into a ruby
// crown that bats come back to, or the bleeding, where the die bleeds out into a deep pool and settles
// back into it. On a 1 the coffin, which rises and takes the die, or the night cloak, which the bats
// close over it.
import { registerCrit } from '../engine.js';
import { stage, echoStage, rnd, UP, T, smooth, hump, glowNumeral, clamp01, backOut, shade, spray, glowSprite, shadeDie, tintDie, roomBeside, underMask } from './stage3d.js';
import { SKIN, makeBat } from './bat.js';

// A bat in the scene, starting at nothing.
function bat(x, size, hd) {
  var b = makeBat(T, { hd: hd }); b.group.scale.setScalar(0); b.group.visible = false; x.add(b.group);
  b.sz = size; b.ph = rnd(); b.hz = 3.4 + rnd() * 1.4; x.drop(function () { b.dispose(); }); return b;
}
// Puts a bat at p heading along d (its head is its -z), at k of its size, beating, gliding or folded.
function place(b, p, d, t, k, mode) {
  var g = b.group, sc = b.sz * Math.max(0, k); g.visible = sc > 1e-3; if (!g.visible) { g.scale.setScalar(0); return; }
  var ph = b.ph + t * b.hz; g.position.copy(p); if (mode === 'beat') g.position.y += Math.sin(ph * 6.283) * 0.04 * b.sz;
  if (d.lengthSq() > 1e-8) g.rotation.set(0, Math.atan2(-d.x, -d.z), 0);
  g.scale.setScalar(sc); b.pose(mode === 'tuck' ? b.TUCK : mode === 'glide' ? b.GLIDE : b.beat(ph));
}
// ---------- On a 20: the blood crown ----------
// Glowing blood: bright enough to read as magic, dark enough at its edges to stay blood.
function glowBlood(op) { return new T.MeshStandardMaterial({ color: '#4a000a', emissive: '#a00818', emissiveIntensity: 0.35, roughness: 0.5, metalness: 0, envMapIntensity: 0.2, transparent: op != null, opacity: op == null ? 1 : op }); }
// A tube along pts that grows from its start: grow(f) shows the first f of it.
function growTube(x, pts, r, mat, seg) {
  var cur = new T.CatmullRomCurve3(pts), g = new T.TubeGeometry(cur, seg || 48, r, 7, false), m = x.add(new T.Mesh(g, mat));
  var per = 7 * 6, all = g.index.count; g.setDrawRange(0, 0);
  return { m: m, cur: cur, grow: function (f) { g.setDrawRange(0, Math.floor(clamp01(f) * (all / per)) * per); } };
}
// Thins a grown tube along its length by w(f), 0 at its start and 1 at its end.
function taper(tb, w) {
  var g = tb.m.geometry, P = g.attributes.position, seg = g.parameters.tubularSegments, rs = g.parameters.radialSegments, C = new T.Vector3(), V = new T.Vector3();
  for (var i = 0; i <= seg; i++) { tb.cur.getPointAt(i / seg, C); var k = w(i / seg);
    for (var j = 0; j <= rs; j++) { var n = i * (rs + 1) + j; V.fromBufferAttribute(P, n).sub(C).multiplyScalar(k).add(C); P.setXYZ(n, V.x, V.y, V.z); } }
  P.needsUpdate = true; g.computeVertexNormals();
}
var CROWN_BEAT = 0.55 + 0.9;
var bloodCrown = stage({ sub: 'THE BLOOD CROWN', color: '#ffb0b8', ink: '#ff3a4a', key: '#ff7a80', dark: 0.9, life: 9, build: function (x) {
  var c = x.c, s = x.s, top = x.rest + 0.9 * s;
  var sh = x.add(shade(7 * s)); sh.position.set(c.x, 0.003, c.z);
  // Ribbons: they rise from the die in loose spirals, then curl in over its top where the crown forms.
  // Seven thin, uneven streams wind once round the die as they climb, each ending where a point of
  // the crown will stand, and thin to nothing there, so the points seem to grow out of them.
  var NR = 7, rib = [];
  for (var i = 0; i < NR; i++) {
    var pe = i / NR * 6.283, a0 = pe - 5.2 - rnd() * 0.6, pts = [], ph0 = rnd() * 6;
    for (var j = 0; j <= 18; j++) { var f = j / 18, a = a0 + (pe - a0) * f, r = s * (1.0 + 0.12 * Math.sin(f * 9 + ph0) + 0.2 * f), h = x.rest - 0.55 * s + f * (top - x.rest + 0.95 * s) + 0.08 * s * Math.sin(f * 13 + ph0); pts.push(new T.Vector3(c.x + Math.cos(a) * r, h, c.z + Math.sin(a) * r)); }
    var tb = growTube(x, pts, (0.05 + 0.025 * rnd()) * s, glowBlood(), 72);
    taper(tb, function (f) { return (0.55 + 0.45 * Math.abs(Math.sin(f * 7 + ph0))) * (1 - 0.85 * f * f * f); });
    rib.push(tb);
  }
  // The crown: a dark ruby band and seven crystal points, set just above the die.
  var crown = new T.Group(); crown.position.set(c.x, top, c.z); crown.scale.setScalar(0.001); x.add(crown);
  // A dark cut ruby: deep red, flat facets that catch the light, and almost no glow of its own.
  var ruby = new T.MeshPhysicalMaterial({ color: '#3a0008', emissive: '#8a0614', emissiveIntensity: 0.08, roughness: 0.1, metalness: 0, clearcoat: 0.6, clearcoatRoughness: 0.12, envMapIntensity: 0.25, specularIntensity: 0.6, flatShading: true });
  var band = new T.Mesh(new T.TorusGeometry(1.08 * s, 0.13 * s, 4, 14), ruby); band.rotation.x = Math.PI / 2; band.castShadow = true; crown.add(band);
  var NP = 7, tips = [];
  for (i = 0; i < NP; i++) {
    var pa = i / NP * 6.283, ph = (i % 2 ? 0.7 : 1.1) * s, cone = new T.Mesh(new T.ConeGeometry(0.2 * s, ph, 4), ruby);
    cone.position.set(Math.cos(pa) * (1.08 * s + ph * 0.3), ph * 0.42 + 0.05 * s, Math.sin(pa) * (1.08 * s + ph * 0.3)); cone.quaternion.setFromUnitVectors(UP, new T.Vector3(Math.cos(pa) * 0.8, 0.6, Math.sin(pa) * 0.8)); cone.castShadow = true; crown.add(cone);
    tips.push(new T.Vector3(c.x + Math.cos(pa) * (1.08 * s + ph * 0.6), top + ph * 0.8 + 0.1 * s, c.z + Math.sin(pa) * (1.08 * s + ph * 0.6)));
  }
  var glow = x.add(glowSprite('#ff2034', 3.2 * s)); glow.position.set(c.x, top, c.z);
  var red = x.add(new T.PointLight('#ff3040', 0, 7 * s, 1.2)), gleam = x.add(new T.PointLight('#ff8a90', 0, 8 * s, 1.2));
  // Four bats come back once it hardens: two land on the crown's points with their wings folded, two
  // circle it once and leave.
  var hd = x.st.q.detail !== 'basic', bl = [];
  for (i = 0; i < 4; i++) { var ba = i * 1.57 + 0.4 + rnd() * 0.5; bl.push({ b: bat(x, s * (1.5 + 0.25 * rnd()), hd), a0: ba, t0: 2.6 + i * 0.22, perch: null, dir: i % 2 ? -1 : 1 }); }
  return function (x) {
    var e = x.e, k = x.k, L0 = x.LIFE - x.E0;
    // Blood wells up inside the die through the slow moment.
    tintDie(x.die, '#a00818', (0.18 * smooth(-0.4, 0.1, e) * (1 - 0.6 * smooth(2.0, 2.6, e))) * k);
    var rise = smooth(0.05, 1.9, e), harden = smooth(2.0, 2.7, e);
    rib.forEach(function (r, i) { r.grow(rise * 1.04 - i * 0.02); r.m.visible = harden < 0.98; r.m.material.emissiveIntensity = 0.35 * (1 - harden); });
    if (e > 0.1 && e < 2.0) x.once('m' + Math.floor(e * 6), function () {
      x.fx(spray(x.st, { n: 10, colors: ['#ff2a3a', '#ff6a5a'], size: s * 0.05, life: [0.5, 0.9], g: -1.5, drag: 0.8,
        spawn: function (j, r) { var rr = rib[j % NR], p = rr.cur.getPoint(r() * rise); return { p: [p.x, p.y, p.z], v: [(r() - 0.5) * s, 0.4 * s, (r() - 0.5) * s] }; } }));
    });
    crown.scale.setScalar(Math.max(0.001, backOut(clamp01((e - 2.0) / 0.6))));
    crown.rotation.y = 0.12 * e;
    ruby.emissiveIntensity = 0.06 + 0.3 * hump(e, 2.0, 2.2, 2.4, 3.0);
    glow.material.opacity = 0.08 * hump(e, 1.6, 2.1, 2.3, 3.0) * k;
    red.position.set(c.x, top + 0.6 * s, c.z); red.intensity = (5 * smooth(0, 1.5, e) * (1 - 0.6 * smooth(2.4, 3.2, e)) + 6 * hump(e, 2.0, 2.2, 2.4, 3.2)) * k;
    gleam.position.set(c.x + Math.cos(x.t * 0.8) * 2.2 * s, top + 2.4 * s, c.z + Math.sin(x.t * 0.8) * 2.2 * s); gleam.intensity = 3 * smooth(2.2, 2.8, e) * k;
    bl.forEach(function (o, i) {
      var f = e - o.t0, out = smooth(L0 - 1.6, L0 - 0.8, e), P = new T.Vector3(), D = new T.Vector3();
      if (f < 0) { place(o.b, P, D, x.t, 0, 'beat'); return; }
      // In from far off on a wide curve, growing in as it comes so it never pops up over another die,
      // round the crown, then down onto a point or away.
      var a = o.a0 + o.dir * f * 1.6, r = s * (11 - 8 * smooth(0, 1.2, f)), arrive = smooth(0, 0.45, f);
      P.set(c.x + Math.cos(a) * r, top + s * (1.3 - 0.3 * smooth(0, 1.2, f)), c.z + Math.sin(a) * r);
      D.set(-Math.sin(a) * o.dir, 0, Math.cos(a) * o.dir);
      if (o.perch) {
        var land = smooth(1.3, 2.0, f); P.lerp(o.perch, land); if (land > 0.98) { D.set(o.perch.x - c.x, 0, o.perch.z - c.z); }
        place(o.b, P, D, x.t, arrive * (1 - out) * k, land > 0.98 ? 'tuck' : 'beat');
      } else {
        var go = smooth(1.6, 2.6, f); P.addScaledVector(D, go * go * 9 * s); P.y += go * 0.6 * s;
        place(o.b, P, D, x.t, arrive * (1 - go) * k, 'beat');
      }
    });
    sh.material.opacity = 0.6 * x.night;
    if (e > 2.4) x.once('n', function () { glowNumeral(x.die, x.fi, '#ff4a5a', 1); });
    x.key.position.set(c.x - 1.6 * s, 9.5 * s, c.z + 2.2 * s); x.key.intensity = 40 * x.night; x.key.distance = 0; x.key.shadow.camera.far = 60 * s;
  };
} });
var bloodCrownEcho = echoStage(function (x) {
  // Another 20 flushes red as the crown feeds, then pales.
  return function (x) {
    var t = x.t;
    tintDie(x.die, '#ff1030', 0.35 * hump(t, 0, 0.3, 0.9, 1.8) * x.k);
    shadeDie(x.die, 1 - 0.25 * smooth(0.6, 1.8, t) * x.k);
    if (t > 2.2) x.once('n', function () { glowNumeral(x.die, x.fi, '#ff4a5a', 0.6); });
  };
}, CROWN_BEAT);

registerCrit('bloodcrown', { name: 'The blood crown', kind: 'succ', fx: bloodCrown, beat: CROWN_BEAT, peak: CROWN_BEAT + 1.6, echo: bloodCrownEcho,
  what: 'Glowing blood seeps out of the die and rises round it in ribbons, making the other 20s flush red and pale as it feeds, then hardens into a ruby crown that bats come back to perch on.',
  echoWhat: 'This die flushes red, then pales, as the crown feeds.' });

// ---------- On a 1: the coffin ----------
// A coffin's outline from above: narrow at the head, widest at the shoulders, tapering to the foot.
function coffinShape(W, L, inset) {
  var w = W / 2 - inset, l = L / 2 - inset, s = new T.Shape(), hy = l, sy = l - 0.28 * L;
  s.moveTo(-0.55 * w, hy); s.lineTo(0.55 * w, hy); s.lineTo(w, sy); s.lineTo(0.45 * w, -l); s.lineTo(-0.45 * w, -l); s.lineTo(-w, sy); s.closePath();
  return s;
}
// Half the coffin's width at a point along it (shape y; the head is +y), and how fast it changes.
function halfW(W, L, y) { var w = W / 2, l = L / 2, sy = l - 0.28 * L; return y > sy ? w + (0.55 * w - w) * (y - sy) / (l - sy) : 0.45 * w + (w - 0.45 * w) * (y + l) / (sy + l); }
function slopeW(W, L, y) { var w = W / 2, l = L / 2, sy = l - 0.28 * L; return y > sy ? (0.55 * w - w) / (l - sy) : (w - 0.45 * w) / (sy + l); }
function bevelled(shape, depth, bev) {
  var g = new T.ExtrudeGeometry(shape, { depth: depth, bevelEnabled: true, bevelThickness: bev, bevelSize: bev, bevelSegments: 2, curveSegments: 1 }); g.rotateX(-Math.PI / 2); return g;
}
function extrude(shape, depth, holes) {
  if (holes) shape.holes.push(holes);
  var g = new T.ExtrudeGeometry(shape, { depth: depth, bevelEnabled: false, curveSegments: 1 }); g.rotateX(-Math.PI / 2); return g;
}
// Dark wood grain, drawn once: long uneven streaks so the lid reads as planks, not a flat brown shape.
var GRAIN = null;
function grain() {
  if (GRAIN) return GRAIN;
  var cv = document.createElement('canvas'); cv.width = 256; cv.height = 512; var g = cv.getContext('2d');
  g.fillStyle = '#120908'; g.fillRect(0, 0, 256, 512);
  for (var i = 0; i < 140; i++) { var x0 = rnd() * 256, w = 0.5 + rnd() * 2.5; g.strokeStyle = 'rgba(' + (60 + rnd() * 40 | 0) + ',' + (30 + rnd() * 20 | 0) + ',' + (24 + rnd() * 14 | 0) + ',' + (0.25 + rnd() * 0.4) + ')'; g.lineWidth = w;
    g.beginPath(); g.moveTo(x0, 0); for (var y = 0; y <= 512; y += 32) g.lineTo(x0 + Math.sin(y * 0.02 + i) * 4 + (rnd() - 0.5) * 2, y); g.stroke(); }
  for (i = 0; i < 4; i++) { g.strokeStyle = 'rgba(0,0,0,0.6)'; g.lineWidth = 2; g.beginPath(); g.moveTo(i * 64, 0); g.lineTo(i * 64, 512); g.stroke(); }
  var t = new T.CanvasTexture(cv); t.wrapS = t.wrapT = T.RepeatWrapping; t.colorSpace = T.SRGBColorSpace; t.repeat.set(0.35, 0.35); t.userData.shared = true; GRAIN = t; return t;
}
// One coffin, its lid and walls, scaled about its own floor; used for the grand 1 and for every other 1.
function makeCoffin(x, W, L, H) {
  var s = x.s, box = new T.Group();
  // Near-black wood with a warm sheen, brass at the corners: it must still show on a dark board.
  // Old dark wood, matt enough that the lid never flashes as it turns.
  var wood = new T.MeshStandardMaterial({ map: grain(), color: '#ffffff', roughness: 0.78, metalness: 0, envMapIntensity: 0.3, emissive: '#060101' });
  var trim = new T.MeshStandardMaterial({ color: '#2e1a16', roughness: 0.6, metalness: 0, envMapIntensity: 0.3 });
  // Dull old brass: bright metal here caught the glow pass and lit up like a lamp.
  var brass = new T.MeshStandardMaterial({ color: '#7a5e34', roughness: 0.55, metalness: 0.6, envMapIntensity: 0.35 });
  var velvet = new T.MeshStandardMaterial({ color: '#2a0208', roughness: 0.95, metalness: 0, emissive: '#1a0003', emissiveIntensity: 0.3 });
  var walls = new T.Mesh(extrude(coffinShape(W, L, 0), H, coffinShape(W, L, 0.12 * s)), wood); walls.castShadow = true; box.add(walls);
  var rim = new T.Mesh(extrude(coffinShape(W + 0.08 * s, L + 0.08 * s, 0), 0.1 * s, coffinShape(W, L, 0.12 * s)), trim); rim.position.y = H - 0.1 * s; box.add(rim);
  var floor = new T.Mesh(new T.ShapeGeometry(coffinShape(W, L, 0.12 * s)), velvet); floor.geometry.rotateX(-Math.PI / 2); floor.position.y = 0.02 * s; box.add(floor);
  // The lid, hinged at nothing: it slides off to one side and tips, and comes back to slam.
  var lid = new T.Group(); box.add(lid);
  // A raised lid: a bevelled slab with a second, smaller bevelled step on top.
  var lidM = new T.Mesh(bevelled(coffinShape(W + 0.1 * s, L + 0.1 * s, 0.06 * s), 0.12 * s, 0.06 * s), wood); lidM.castShadow = true; lid.add(lidM);
  var panel = new T.Mesh(bevelled(coffinShape(W, L, 0.36 * s), 0.08 * s, 0.07 * s), wood); panel.position.y = 0.18 * s; lid.add(panel);
  var plate = new T.Mesh(new T.BoxGeometry(0.5 * s, 0.03 * s, 0.32 * s), brass); plate.position.set(0, 0.34 * s, 0.5 * s); lid.add(plate);
  [[-1, 1], [1, 1], [-1, -1], [1, -1]].forEach(function (q) { var st = new T.Mesh(new T.SphereGeometry(0.07 * s, 8, 6), brass); st.position.set(q[0] * 0.33 * W, 0.2 * s, q[1] * 0.3 * L); lid.add(st); });
  // Handles fixed to the side walls, wherever the outline puts the wall at that point.
  [-1, 1].forEach(function (sd) { [0.55, -0.85].forEach(function (yy) { var hnd = new T.Mesh(new T.BoxGeometry(0.07 * s, 0.09 * s, 0.42 * s), brass); hnd.position.set(sd * (halfW(W, L, yy * s) + 0.02 * s), H * 0.55, -yy * s); hnd.rotation.y = sd * Math.atan2(slopeW(W, L, yy * s), 1); box.add(hnd); }); });
  lid.position.y = H;
  return { box: box, lid: lid, velvet: velvet };
}
var COFFIN_BEAT = 0.55 + 1.2;
// Its title sits low and holds still, clear of the coffin's foot and whole inside the board.
var coffin = stage({ sub: 'THE COFFIN', color: '#e0a8b0', ink: '#7a0a14', key: '#ffb090', fumble: true, dark: 1, life: 9.2, place: { bottom: '3%', still: true }, build: function (x) {
  var c = x.c, s = x.s, die = x.die, hd = x.st.q.detail !== 'basic';
  var W = 1.85 * s, L = 3.7 * s, H = 1.85 * s, at = roomBeside(x, 3.2 * s, 0, 2.1 * s), sc = at.k;
  // The title sits below the die, so the coffin goes above it when the board has room there.
  var st = x.st, up = c.z - (at.z - c.z);
  if (at.z > c.z + 0.5 * s && up - 2.1 * s > -st.hh + 0.6 * s) at.z = up;
  var yaw = Math.atan2(at.x - c.x, at.z - c.z) + Math.PI / 2;
  var box = new T.Group(); box.position.set(at.x, -H * sc, at.z); box.rotation.y = yaw; box.scale.setScalar(sc); x.add(box);
  underMask(x, 30 * s);
  var cf = makeCoffin(x, W, L, H), lid = cf.lid, LIDY = H; box.add(cf.box);
  var red = x.add(new T.PointLight('#ff2030', 0, 6 * s, 1.4)); red.castShadow = false;
  var sh = x.add(shade(8 * s)); sh.position.set(c.x, 0.003, c.z);
  // Four bats burst out of it; two come back for the die and carry it in.
  var bats = [];
  for (var i = 0; i < 4; i++) bats.push({ b: bat(x, s * (1.45 + 0.3 * rnd()), hd), a0: i * 1.57 + rnd() * 0.6, carry: i < 2, t0: 1.0 + i * 0.12, side: i % 2 ? -1 : 1 });
  var from = die.group.position.clone(), inside = new T.Vector3(at.x, x.rest, at.z), dieAt = new T.Vector3();
  // The other 1s are carried into this same coffin; they need to know where it stands.
  x.st._coffin = { at: inside.clone() };
  x.drop(function () { die.group.position.x = dieAt.x || from.x; die.group.position.z = dieAt.z || from.z; die.group.visible = true; });
  var P = new T.Vector3(), D = new T.Vector3(), Wp = new T.Vector3();
  return function (x) {
    var e = x.e, k = x.k, rise = smooth(-0.3, 0.6, e), open = smooth(0.7, 1.2, e), slam = Math.pow(smooth(3.5, 3.75, e), 2), sink = smooth(4.4, 5.6, e);
    box.position.y = -H * sc * (1 - rise) - (H + 0.4 * s) * sc * sink;
    if (sink > 0.99) x.st._coffin.gone = true;
    // The lid slides off sideways, tips onto its edge, and comes back down hard.
    var off = open * (1 - slam);
    lid.position.set(off * 0.75 * W, LIDY + off * 0.25 * s, off * -0.2 * L); lid.rotation.set(0, off * 0.25, -off * 0.35);
    if (e > 3.75) x.once('slam', function () {
      x.fx(spray(x.st, { n: 26, colors: ['#5a4a44', '#3a2c28'], size: s * 0.07, life: [0.5, 1.0], g: -6, drag: 1.2,
        spawn: function (j, r) { var a = r() * 6.283; return { p: [at.x + Math.cos(a) * W * 0.6 * sc, H * sc, at.z + Math.sin(a) * L * 0.4 * sc], v: [Math.cos(a) * 2 * s, 1.5 * s, Math.sin(a) * 2 * s] }; } }));
    });
    // Red light inside while it stands open; only a thin leak once shut, gone as it sinks.
    red.position.set(at.x, H * sc * 0.6, at.z);
    red.intensity = (14 * open * (1 - slam) + 4 * slam * (1 - sink)) * k * rise;
    // The die: lifted, carried over and lowered in; it is left where the coffin stood.
    var lift = smooth(2.2, 2.6, e), move = smooth(2.5, 3.1, e), lower = smooth(3.0, 3.4, e);
    if (e > 2.2) {
      dieAt.copy(from).lerp(inside, move);
      // Lowered on through the floor, out of sight under the table, so nothing shows through the walls once
      // shut; it rises back as the coffin sinks away round it.
      var deep = 1.6 * s * smooth(3.25, 3.5, e) * (1 - smooth(5.6, 6.2, e));
      die.group.position.set(dieAt.x, x.rest + (3.2 * s) * lift * (1 - lower) - deep, dieAt.z);
      // Hidden while it is under the table: its lit number draws over everything and would float there.
      die.group.visible = deep < 0.3 * s;
    }
    shadeDie(die, 1 - 0.45 * smooth(3.4, 5.4, e));
    tintDie(die, '#400008', 0.25 * smooth(5.6, 6.2, e) * k);
    if (e > 6.0) x.once('n', function () { glowNumeral(die, x.fi, '#9a1020', 0.5); });
    bats.forEach(function (o, i) {
      var f = e - o.t0, K = k;
      if (f < 0) { place(o.b, P, D, x.t, 0, 'beat'); return; }
      // Up out of the coffin in a spiral, round the die once.
      var a = o.a0 + o.side * f * 2.2, r = s * (0.3 + 2.6 * smooth(0, 0.8, f));
      var cx = at.x + (c.x - at.x) * smooth(0.2, 1.0, f), cz = at.z + (c.z - at.z) * smooth(0.2, 1.0, f);
      P.set(cx + Math.cos(a) * r, s * (0.8 + 1.6 * smooth(0, 0.6, f)), cz + Math.sin(a) * r);
      D.set(-Math.sin(a) * o.side, 0, Math.cos(a) * o.side);
      var grow = smooth(0, 0.25, f);
      if (o.carry && e > 2.0) {
        // Down onto the die, then over it while it is carried, then into the coffin with it.
        var hold = smooth(2.0, 2.25, e); Wp.copy(die.group.position); Wp.x += (i ? 0.35 : -0.35) * s; Wp.y += 1.2 * s;
        P.lerp(Wp, hold); D.set(inside.x - from.x, 0, inside.z - from.z);
        K *= 1 - smooth(3.3, 3.55, e);
      } else if (!o.carry) {
        var go = smooth(2.2, 3.2, e); P.addScaledVector(D, go * go * 10 * s); P.y += go * 0.5 * s; K *= 1 - go;
      }
      place(o.b, P, D, x.t, grow * K, 'beat');
    });
    sh.material.opacity = 0.65 * x.night;
    x.key.position.set(c.x - 2.4 * s, 10 * s, c.z + 2 * s); x.key.intensity = 22 * x.night; x.key.distance = 0; x.key.shadow.camera.far = 60 * s;
  };
} });
// Another 1: a bat comes for it and carries it into the grand coffin before the lid slams; once the
// coffin has sunk it comes back up out of the table where it lay, drained. One coffin, however
// crowded the board, so no coffins pile on each other.
var carried = echoStage(function (x) {
  var s = x.s, p0 = x.p0.clone(), st = x.st, box = st._coffin, n = x.order, hd = st.q.detail !== 'basic';
  var b = bat(x, s * 1.4, hd), P = new T.Vector3(), D = new T.Vector3(), W = new T.Vector3(), into = box.at.clone();
  // Dropped into the coffin a little apart, so two dice never meet in the same spot on the way down.
  into.x += (n % 2 ? 0.4 : -0.4) * s; into.z += (n % 4 - 0.5) * 0.3 * s;
  var a0 = rnd() * 6.283, up = null; x.drop(function () { x.die.group.visible = true; });
  return function (x) {
    // Later dice wait a little, but never so long that the lid is already shut.
    var t = x.t, k = x.k, d0 = Math.min(0.12 * n, Math.max(0, 1.3 - 0.1 * n));
    // In from the dark to just over the die.
    var come = smooth(0.4 + d0, 1.0 + d0, t), lift = smooth(1.0 + d0, 1.35 + d0, t), move = smooth(1.3 + d0, 1.9 + d0, t), lower = smooth(1.85 + d0, 2.2 + d0, t);
    // Back up only once the coffin has gone under, never while it still stands on the table.
    if (up == null && box.gone) up = t;
    var deep = 1.6 * s * smooth(2.1 + d0, 2.3 + d0, t) * (1 - (up == null ? 0 : smooth(up, up + 0.6, t)));
    var home = t > 2.35 + d0;
    W.copy(p0).lerp(into, move); if (home) W.copy(p0);
    x.die.group.position.set(W.x, x.rest + 2.8 * s * lift * (1 - lower) - deep, W.z);
    x.die.group.visible = deep < 0.3 * s;
    P.set(W.x + Math.cos(a0) * 7 * s * (1 - come), x.die.group.position.y + 1.2 * s, W.z + Math.sin(a0) * 7 * s * (1 - come));
    D.set(into.x - p0.x, 0, into.z - p0.z); if (come < 1) D.set(-Math.cos(a0), 0, -Math.sin(a0));
    place(b, P, D, t, smooth(0.4 + d0, 0.6 + d0, t) * (1 - smooth(2.05 + d0, 2.25 + d0, t)) * k, 'beat');
    shadeDie(x.die, 1 - 0.45 * smooth(2.3, 4.6, t) * k);
    tintDie(x.die, '#400008', 0.25 * (up == null ? 0 : smooth(up, up + 0.6, t)) * k);
    if (up != null && t > up + 0.6) x.once('n', function () { glowNumeral(x.die, x.fi, '#9a1020', 0.35); });
  };
}, COFFIN_BEAT);
// A 1 rolled beside another crit's grand has no coffin to go into, so a bat only swoops over it.
function coffinEcho(st, die, fi, th, e) { return (st._coffin ? carried : swoopEcho)(st, die, fi, th, e); }
registerCrit('coffin', { name: 'The coffin', kind: 'fail', fx: coffin, beat: COFFIN_BEAT, peak: COFFIN_BEAT + 1.6, echo: coffinEcho,
  what: 'A coffin rises out of the table beside the die and its lid slides open on red light; bats burst out and carry the die, and every other 1, inside, and the lid slams. The coffin sinks away and the dice come back up drained.',
  echoWhat: 'A bat carries this die into the same coffin before the lid slams; it comes back up where it lay, drained.' });

// Another 1 under the night cloak: a bat swoops low over it and it goes grey.
var swoopEcho = echoStage(function (x) {
  var s = x.s, p0 = x.p0, b = bat(x, s * 1.4, x.st.q.detail !== 'basic'), P = new T.Vector3(), D = x.side.clone();
  return function (x) {
    var t = x.t, f = clamp01((t - 0.2) / 1.2);
    P.copy(p0).addScaledVector(x.side, (f - 0.5) * 12 * s); P.y = x.rest + s * (1.2 + 2.5 * Math.pow(Math.abs(f - 0.5) * 2, 2));
    place(b, P, D, t, (f > 0 && f < 1 ? 1 : 0) * x.k, 'beat');
    shadeDie(x.die, 1 - 0.3 * smooth(0.6, 1.2, t) * x.k);
    if (t > 1.4) x.once('n', function () { glowNumeral(x.die, x.fi, '#9a1020', 0.35); });
  };
}, COFFIN_BEAT);
function splatGeo(seed, lobes) {
  var s = new T.Shape(), n = 64;
  for (var i = 0; i <= n; i++) { var a = i / n * 6.283, r = 1 + 0.09 * Math.sin(a * 2 + seed) + 0.07 * Math.sin(a * 3 + seed * 1.7) + 0.05 * Math.sin(a * lobes + seed * 2.3) + 0.03 * Math.sin(a * 9 + seed * 3.1);
    if (i === 0) s.moveTo(Math.cos(a) * r, Math.sin(a) * r); else s.lineTo(Math.cos(a) * r, Math.sin(a) * r); }
  var g = new T.ShapeGeometry(s, 2); g.rotateX(-Math.PI / 2); return g;
}

// ---------- On a 1: the night cloak ----------
// The cloak: a disc of dark cloth on ribs like a bat's fingers, its hem scalloped between them. Its
// shape each frame comes from how far it has formed, draped and lifted, so it never needs a cloth sim.
var CLOAK_BEAT = 0.55 + 1.0, NRIB = 10;
var nightCloak = stage({ sub: 'THE NIGHT CLOAK', color: '#d8b0c8', ink: '#7a0a14', key: '#ffd8c8', fumble: true, dark: 1, life: 9, build: function (x) {
  var c = x.c, s = x.s, die = x.die, hd = x.st.q.detail !== 'basic', R = 3.1 * s, NR = hd ? 12 : 8, NA = hd ? 80 : 50;
  var pos = new Float32Array((NR * NA + 1) * 3), col = new Float32Array((NR * NA + 1) * 3), idx = [];
  for (var a = 0; a < NA; a++) { var a1 = (a + 1) % NA; idx.push(0, 1 + a1, 1 + a); for (var r = 0; r < NR - 1; r++) { var p = 1 + r * NA; idx.push(p + a, p + a1, p + NA + a, p + a1, p + NA + a1, p + NA + a); } }
  var geo = new T.BufferGeometry(); geo.setAttribute('position', new T.BufferAttribute(pos, 3)); geo.setAttribute('color', new T.BufferAttribute(col, 3)); geo.setIndex(idx);
  // Near-black cloth, darker along the ribs, with a thin cool light at the hem so it holds its edge on a dark board.
  var cc = new T.Color(), base = new T.Color('#3a1820'), ribc = new T.Color('#0c0507'), hem = new T.Color('#8a7e86');
  for (r = 0; r < NR; r++) for (a = 0; a < NA; a++) {
    var u = (r + 1) / NR, ang = a / NA * 6.283, nearRib = Math.pow(Math.abs(Math.cos(ang * NRIB / 2)), 12);
    cc.copy(base).lerp(ribc, 0.8 * nearRib); if (r === NR - 1) cc.lerp(hem, 0.45);
    var n = (1 + r * NA + a) * 3; col[n] = cc.r; col[n + 1] = cc.g; col[n + 2] = cc.b;
  }
  col[0] = base.r; col[1] = base.g; col[2] = base.b;
  var skin = SKIN && SKIN.c;
  var uvs = new Float32Array((NR * NA + 1) * 2); geo.setAttribute('uv', new T.BufferAttribute(uvs, 2));
  for (r = 0; r < NR; r++) for (a = 0; a < NA; a++) { var q = 1 + r * NA + a, an = a / NA * 6.283, ur = (r + 1) / NR; uvs[q * 2] = 0.5 + Math.cos(an) * ur * 1.4; uvs[q * 2 + 1] = 0.5 + Math.sin(an) * ur * 1.4; }
  uvs[0] = uvs[1] = 0.5;
  // Each rib a little longer or shorter, so the hem is ragged like a real wing's, not a cut circle.
  var ribLen = []; for (i = 0; i < NRIB; i++) ribLen.push(0.86 + 0.22 * rnd());
  var cloth = new T.MeshStandardMaterial({ color: '#6a5a60', vertexColors: true, map: skin, bumpMap: skin, bumpScale: 0.5, side: T.DoubleSide, roughness: 0.66, metalness: 0, emissive: '#1a0206', emissiveIntensity: 0.25 });
  var cloak = x.add(new T.Mesh(geo, cloth)); cloak.castShadow = true; cloak.frustumCulled = false; cloak.visible = false;
  // When it tears away it leaves a few thin dark drips and small drops round the die: matt enough
  // that nothing on them shines white.
  var drip = new T.MeshPhysicalMaterial({ color: '#1c0004', roughness: 0.45, metalness: 0, specularIntensity: 0.15, envMapIntensity: 0.05, emissive: '#2a0004', emissiveIntensity: 0.3 });
  var drops = [];
  for (i = 0; i < 14; i++) { var da = rnd() * 6.283, thin = i < 6, dm = x.add(new T.Mesh(splatGeo(rnd() * 6, 4), drip)); dm.rotation.y = -da; dm.scale.setScalar(0.001);
    drops.push({ m: dm, a: da, r: (1.15 + rnd() * (thin ? 0.4 : 1.4)) * s, len: thin ? (0.5 + 0.6 * rnd()) * s : (0.06 + 0.08 * rnd()) * s, w: thin ? (0.035 + 0.03 * rnd()) * s : 0, t0: 2.9 + rnd() * 0.35 }); }
  var sh = x.add(shade(8 * s)); sh.position.set(c.x, 0.003, c.z);
  // Five bats: in from the edges, into the cloak, and out of it again when it tears.
  var bats = [];
  for (var i = 0; i < 5; i++) { var ba = i / 5 * 6.283 + 0.3; bats.push({ b: bat(x, s * (1.4 + 0.3 * rnd()), hd), a: ba, out: ba + (rnd() - 0.5) * 0.6, sp: 0.9 + 0.3 * rnd() }); }
  var top = x.rest + 1.05 * s, P = new T.Vector3(), D = new T.Vector3();
  // Draped, the cloth runs over the die's top, down its sides steeply and out across the table; the
  // spare cloth at each radius stands up in deep folds on the ribs, more as the bats pull it in.
  var SL = Math.sin(1.2), CL = Math.cos(1.2);
  function shape(form, drape, tight, lift, heave, t) {
    var rad = R * (0.35 + 0.65 * form), hover = top + 1.3 * s + lift * 1.2 * s, pull = 1 - 0.3 * tight;
    pos[0] = c.x; pos[1] = hover - 0.5 * s + (top + 0.12 * s + heave - hover + 0.5 * s) * drape; pos[2] = c.z;
    for (var r = 0; r < NR; r++) for (var a = 0; a < NA; a++) {
      var u = (r + 1) / NR, ang = a / NA * 6.283;
      var rf = ang / 6.283 * NRIB, r0i = Math.floor(rf) % NRIB, rl = ribLen[r0i] + (ribLen[(r0i + 1) % NRIB] - ribLen[r0i]) * (rf - Math.floor(rf));
      var scal = (1 - 0.2 * Math.pow(Math.abs(Math.sin(ang * NRIB / 2)), 0.8) * smooth(0.6, 1, u)) * (1 + (rl - 1) * u);
      var d = rad * u * scal, wob = Math.sin(t * 1.7 + ang * 3) * 0.06 * s * u;
      // Hanging from the bats at its hem: the middle sags.
      var fx = d, fy = hover - 0.5 * s * (1 - u * u) + wob;
      // Draped over the die.
      var dr = 0.85 * s, H0 = top + 0.12 * s, dx, dy;
      if (d <= dr) { dx = d; dy = H0 + heave * (1 - d / dr); }
      else { var down = Math.min(d - dr, (H0 - 0.03 * s) / SL); dx = dr + down * CL; dy = H0 - down * SL; var rest = d - dr - down; dx += rest * pull; }
      var spare = Math.max(0, d - dx) + (d > dr ? (1 - pull) * d * 0.5 : 0);
      var fold = Math.cos(ang * NRIB) * 0.5 + 0.5, A = Math.min(0.55 * s, spare * 0.45) * smooth(0.15, 0.6, u);
      dx += A * (fold - 0.5) * 0.6; dy += A * fold * 1.1 + (0.08 * s * Math.sin(ang * 23 + 1.3)) * u;
      // The hem curls up off the table.
      if (dy < 0.1 * s) dy += 0.28 * s * smooth(0.86, 1, u);
      var rr = fx + (dx - fx) * drape, y = fy + (dy - fy) * drape;
      var n = (1 + r * NA + a) * 3; pos[n] = c.x + Math.cos(ang) * rr; pos[n + 1] = Math.max(0.02 * s, y); pos[n + 2] = c.z + Math.sin(ang) * rr;
    }
    geo.attributes.position.needsUpdate = true; geo.computeVertexNormals(); geo.computeBoundingSphere();
  }
  // Where the hem is at a rib's angle, for the bats holding it.
  var HP = new T.Vector3();
  function hemAt(ang) {
    var a = Math.round(ang / 6.283 * NA) % NA, n = (1 + (NR - 1) * NA + (a + NA) % NA) * 3;
    return HP.set(pos[n], pos[n + 1], pos[n + 2]);
  }
  return function (x) {
    var e = x.e, k = x.k, t = x.t;
    var form = smooth(0.4, 0.9, e), drape = smooth(1.0, 1.7, e), tight = smooth(1.5, 2.8, e), tear = smooth(2.9, 3.4, e);
    var heave = 0.22 * s * (hump(e, 1.8, 2.05, 2.1, 2.4) + hump(e, 2.4, 2.65, 2.7, 3.0));
    cloak.visible = form > 0.001 && tear < 0.999;
    if (cloak.visible) { shape(form, drape * (1 - tear), tight, tear, heave, t); cloak.scale.setScalar(1); cloth.emissiveIntensity = 0.3 + 0.5 * heave / (0.22 * s); }
    // Shrinks to nothing round its middle as it tears into bats.
    if (tear > 0) { cloak.scale.setScalar(1 - tear); cloak.position.set(c.x * tear, 0, c.z * tear); } else cloak.position.set(0, 0, 0);
    drops.forEach(function (d) {
      var g2 = smooth(d.t0, d.t0 + 0.25, e), L2 = Math.max(0.001, d.len * g2), Wd = d.w ? d.w * g2 : L2;
      d.m.scale.set(d.w ? L2 * 0.5 : L2, 1, Math.max(0.001, d.w ? Wd : L2));
      d.m.position.set(c.x + Math.cos(d.a) * (d.r + (d.w ? L2 * 0.5 : 0)), 0.005 * s, c.z + Math.sin(d.a) * (d.r + (d.w ? L2 * 0.5 : 0)));
    });
    // The die under it is drained: grey, its number a dark red.
    shadeDie(die, 1 - 0.5 * smooth(2.0, 3.2, e)); tintDie(die, '#30000a', 0.3 * smooth(2.6, 3.4, e) * k);
    if (e > 3.4) x.once('n', function () { glowNumeral(die, x.fi, '#9a1020', 0.5); });
    bats.forEach(function (o, bi) {
      var ha = Math.round(o.a / 6.283 * NRIB) / NRIB * 6.283;
      if (e < 0.6) {
        // In from the board's edge to the hem of the forming cloak.
        var fin = smooth(-0.4, 0.6, e * o.sp), r0 = 11 * s * (1 - fin) + R * 0.75 * fin;
        P.set(c.x + Math.cos(ha) * r0, top + 1.3 * s + (1 - fin) * 0.6 * s, c.z + Math.sin(ha) * r0); D.set(-Math.cos(ha), 0, -Math.sin(ha));
        place(o.b, P, D, t, k, 'beat');
      } else if (tear <= 0) {
        // Holding the hem, beating hard, pulling it down and in round the die.
        hemAt(ha); P.copy(HP); P.y += 0.35 * s; D.set(-Math.cos(ha), 0, -Math.sin(ha));
        place(o.b, P, D, t * 1.3, k, 'beat');
      } else {
        var f = smooth(2.9, 4.2, e), r1 = R * 0.6 + f * 10 * s;
        P.set(c.x + Math.cos(o.out) * r1, top + 0.8 * s + f * 0.8 * s, c.z + Math.sin(o.out) * r1); D.set(Math.cos(o.out), 0, Math.sin(o.out));
        place(o.b, P, D, t, (1 - smooth(3.8, 4.3, e)) * k, 'beat');
      }
    });
    sh.material.opacity = 0.65 * x.night;
    // Key high over the cloak, so its shadow stays close round the die instead of sweeping the board.
    x.key.position.set(c.x - 3 * s, 9 * s, c.z + 2.5 * s); x.key.intensity = 30 * x.night; x.key.distance = 0; x.key.shadow.camera.far = 60 * s;
  };
} });
registerCrit('nightcloak', { name: 'The night cloak', kind: 'fail', fx: nightCloak, beat: CLOAK_BEAT, peak: CLOAK_BEAT + 1.6, echo: swoopEcho,
  what: 'Bats fly in from the dark and close over the die as a great cloak, which drapes over it and heaves as it feeds. It tears back into bats and leaves the die drained grey among a few dark drops.',
  echoWhat: 'A bat swoops low over this die and it goes grey.' });

// ---------- On a 20: the bleeding ----------
// Rings of slow red light deep in the pool, drawn once: soft bands that a moving scale makes spread.
var POOLGLOW = null;
function poolGlow() {
  if (POOLGLOW) return POOLGLOW;
  var cv = document.createElement('canvas'); cv.width = cv.height = 256; var g = cv.getContext('2d'), gr = g.createRadialGradient(128, 128, 0, 128, 128, 128);
  for (var i = 0; i <= 16; i++) { var f = i / 16, v = (0.35 + 0.35 * Math.pow(0.5 + 0.5 * Math.cos(f * 6.283 * 1.4), 2)) * Math.pow(1 - f, 1.5); gr.addColorStop(f, 'rgb(' + (255 * v | 0) + ',' + (40 * v | 0) + ',' + (50 * v | 0) + ')'); }
  g.fillStyle = gr; g.fillRect(0, 0, 256, 256);
  // A little unevenness, so the rings read as light in liquid rather than drawn circles.
  g.filter = 'blur(6px)'; for (i = 0; i < 90; i++) { g.fillStyle = 'rgba(0,0,0,' + (0.1 + rnd() * 0.25) + ')'; g.beginPath(); g.ellipse(rnd() * 256, rnd() * 256, 8 + rnd() * 26, 4 + rnd() * 12, rnd() * 3, 0, 6.283); g.fill(); } g.filter = 'none';
  var t = new T.CanvasTexture(cv); t.colorSpace = T.SRGBColorSpace; t.center.set(0.5, 0.5); t.userData.shared = true; POOLGLOW = t; return t;
}
// Deep, glossy blood with light far down in it; it never goes bright enough to wash out a number.
// Deeper and darker toward the rim, where the pool is thickest; a touch lighter at its middle.
var POOLCOL = null;
function poolCol() {
  if (POOLCOL) return POOLCOL;
  var cv = document.createElement('canvas'); cv.width = cv.height = 128; var g = cv.getContext('2d'), gr = g.createRadialGradient(64, 64, 0, 64, 64, 64);
  gr.addColorStop(0, '#48040e'); gr.addColorStop(0.6, '#32030b'); gr.addColorStop(0.85, '#1c0208'); gr.addColorStop(1, '#120005');
  g.fillStyle = gr; g.fillRect(0, 0, 128, 128); var t = new T.CanvasTexture(cv); t.colorSpace = T.SRGBColorSpace; t.userData.shared = true; POOLCOL = t; return t;
}
// A pool with a body: a low slab whose rounded edge stands up off the table like real spilt liquid.
function poolGeo(seed, lobes) {
  var sh = new T.Shape(), n = 72;
  for (var i = 0; i <= n; i++) { var a = i / n * 6.283, r = 1 + 0.09 * Math.sin(a * 2 + seed) + 0.07 * Math.sin(a * 3 + seed * 1.7) + 0.05 * Math.sin(a * lobes + seed * 2.3) + 0.03 * Math.sin(a * 9 + seed * 3.1);
    if (i === 0) sh.moveTo(Math.cos(a) * r, Math.sin(a) * r); else sh.lineTo(Math.cos(a) * r, Math.sin(a) * r); }
  var g = new T.ExtrudeGeometry(sh, { depth: 0.2, bevelEnabled: true, bevelThickness: 0.5, bevelSize: 0.07, bevelSegments: 5, curveSegments: 1 });
  g.rotateX(-Math.PI / 2); return centred(g);
}
function poolMat() {
  // A broad, soft sheen rather than a sharp one: a sharp highlight on a pool shows as a white spot from above.
  var m = new T.MeshPhysicalMaterial({ color: '#ffffff', map: poolCol(), roughness: 0.34, metalness: 0, specularIntensity: 0.3, specularColor: '#ff6070', envMapIntensity: 0.04,
    emissive: '#ffffff', emissiveMap: poolGlow().clone(), emissiveIntensity: 0, transparent: true, opacity: 1 });
  m.emissiveMap.center.set(0.5, 0.5); m.emissiveMap.needsUpdate = true; return m;
}
// The pool's light is centred on the pool: a shape's own UVs run from its corner.
function centred(geo) { var P = geo.attributes.position, uv = geo.attributes.uv; for (var i = 0; i < P.count; i++) uv.setXY(i, 0.5 + P.getX(i) * 0.42, 0.5 - P.getZ(i) * 0.42); return geo; }
var BLEED_BEAT = 0.55 + 1.3;
var bleeding = stage({ sub: 'THE BLEEDING', color: '#ffb0b8', ink: '#ff3a4a', key: '#ff8088', dark: 0.95, life: 9, build: function (x) {
  var c = x.c, s = x.s, die = x.die, R = 3.3 * s, hd = x.st.q.detail !== 'basic';
  var sh = x.add(shade(8 * s)); sh.position.set(c.x, 0.003, c.z);
  var pm = poolMat(), pool = x.add(new T.Mesh(poolGeo(rnd() * 9, 5), pm)); pool.position.set(c.x, 0, c.z); pool.scale.setScalar(0.001); pool.receiveShadow = true;
  underMask(x, 30 * s);
  // A soft light that drifts over the pool, so its wet sheen moves.
  var gleam = x.add(new T.PointLight('#ff3048', 0, 6 * s, 2)); gleam.castShadow = false;
  // The other 20s read the pool's glow from here, so their pools match it and run into it.
  var share = x.st._bleed = { g: 0, R: 0, c: c };
  // Three bats wheel high over it once and leave; their shadows cross the pool.
  var bl = [];
  for (var i = 0; i < 3; i++) bl.push({ b: bat(x, s * (1.4 + 0.25 * rnd()), hd), a0: i * 2.09 + rnd() * 0.5, t0: 1.5 + i * 0.25, dir: i % 2 ? -1 : 1 });
  // The pool's own light, low on the table, so the die is lit red from beneath as it drinks.
  var under = x.add(new T.PointLight('#ff2030', 0, 5 * s, 1.5)); under.castShadow = false; under.position.set(c.x, 0.35 * s, c.z);
  var P = new T.Vector3(), D = new T.Vector3(), base = die.group.position.clone();
  return function (x) {
    var e = x.e, k = x.k, L0 = x.LIFE - x.E0;
    // The die rises a little and hangs there while it bleeds, then settles back into its own pool.
    var lift = smooth(-0.2, 0.6, e) * (1 - smooth(3.4, 4.3, e));
    die.group.position.y = x.rest + 0.7 * s * lift + 0.05 * s * Math.sin(e * 5) * lift;
    tintDie(die, '#a00818', 0.22 * hump(e, 0, 0.5, 2.6, 3.6) * k);
    if (e > 0 && e < 1.8) x.once('d' + Math.floor(e * 5), function () {
      x.fx(spray(x.st, { n: 6, colors: ['#4a000a', '#6a0010'], size: s * 0.07, life: [0.35, 0.6], g: -14, drag: 0.4,
        spawn: function (j, r) { var a = r() * 6.283; return { p: [c.x + Math.cos(a) * 0.5 * s, x.rest + 0.3 * s, c.z + Math.sin(a) * 0.5 * s], v: [Math.cos(a) * 0.4 * s, -1 * s, Math.sin(a) * 0.4 * s] }; } }));
    });
    // The pool spreads out under it, creeping unevenly, and draws back a little once the die is down.
    var grow = smooth(0.1, 2.0, e), back = smooth(4.2, 6.2, e);
    var rr = R * grow * (1 - 0.35 * back);
    pool.scale.set(rr * (1 + 0.03 * Math.sin(e * 1.3)) + 0.001, 0.12 * s * smooth(0, 0.5, grow) + 0.001, rr * (1 + 0.03 * Math.cos(e * 1.1)) + 0.001);
    share.R = rr;
    gleam.position.set(c.x + Math.cos(e * 0.6) * 2.2 * s, 1.8 * s, c.z + Math.sin(e * 0.6) * 1.6 * s); gleam.intensity = 3 * grow * (1 - back) * k;
    pool.rotation.y = 0.04 * e;
    pm.opacity = k;
    // Light deep in it: rising with the pool, surging as the die drinks it back, then sinking out of sight.
    var deepG = 0.9 * smooth(0.6, 2.0, e) + 1.6 * hump(e, 2.6, 3.4, 3.8, 4.8);
    pm.emissiveIntensity = share.g = 0.7 * deepG * (1 - 0.8 * back) * k;
    under.intensity = (1.6 * smooth(0.6, 2.0, e) + 5 * hump(e, 2.6, 3.4, 3.8, 4.8)) * (1 - back) * k;
    var sc = 1.6 - 0.6 * smooth(0.4, 4.6, e); pm.emissiveMap.repeat.set(sc, sc);
    if (e > 3.9) x.once('n', function () { glowNumeral(die, x.fi, '#ff3a4a', 1); });
    bl.forEach(function (o) {
      var f = e - o.t0; if (f < 0) { place(o.b, P, D, x.t, 0, 'beat'); return; }
      var a = o.a0 + o.dir * f * 1.5, r = s * (6.5 - 3.5 * smooth(0, 1.0, f)), go = smooth(1.8, 2.8, f);
      P.set(c.x + Math.cos(a) * r, s * 3.4, c.z + Math.sin(a) * r); D.set(-Math.sin(a) * o.dir, 0, Math.cos(a) * o.dir);
      P.addScaledVector(D, go * go * 9 * s); P.y += go * 0.6 * s;
      place(o.b, P, D, x.t, smooth(0, 0.3, f) * (1 - go) * k, 'beat');
    });
    sh.material.opacity = 0.6 * x.night;
    x.key.position.set(c.x - 4.5 * s, 9.5 * s, c.z + 3.5 * s); x.key.intensity = 36 * x.night; x.key.distance = 0; x.key.shadow.camera.far = 60 * s;
  };
} });
// Another 20: a thin run of the pool reaches it across the table, and it bleeds into a small pool of its own.
var bleedingEcho = echoStage(function (x) {
  var s = x.s, p0 = x.p0, gc = x.gc, dir = x.dir, share = x.st._bleed || { g: 0, R: 3 * x.gs }, near = x.dist < 3.3 * x.gs + 1.8 * s, inside = x.dist < 3.3 * x.gs * 0.85;
  var pm = poolMat(), pool = x.add(new T.Mesh(poolGeo(rnd() * 9, 4), pm)); pool.position.set(p0.x, 0, p0.z); pool.scale.setScalar(0.001);
  underMask(x, 30 * s);
  // A die near the big pool bleeds straight into it; a far one is reached by a thin run that starts at
  // the big pool's edge and crosses the table to it.
  var run = null, ts = null, R0 = 0;
  if (!near) {
    R0 = 2.8 * x.gs; var from = new T.Vector3(gc.x + dir.x * R0, 0.03 * s, gc.z + dir.z * R0), to = new T.Vector3(p0.x - dir.x * 0.6 * s, 0.03 * s, p0.z - dir.z * 0.6 * s), pts = [];
    for (var j = 0; j <= 16; j++) { var f = j / 16; pts.push(from.clone().lerp(to, f).addScaledVector(x.side, s * (0.45 * Math.sin(f * 3.1 + 0.5) + 0.2 * Math.sin(f * 8.3 + x.order)) * (1 - 0.7 * f))); }
    // The pool's own dark crimson; the pool's picture doesn't map onto a tube, which left it near black.
    var runM = new T.MeshPhysicalMaterial({ color: '#2a020a', emissive: '#3a040c', emissiveIntensity: 0.15, roughness: 0.3, metalness: 0, specularIntensity: 0.3, specularColor: '#ff6070', transparent: true });
    // Wide where it leaves the pool and narrowing as it goes, so it reads as liquid, not a drawn line.
    run = growTube(x, pts, 0.26 * s, runM, 40); run.m.scale.y = 0.5;
    taper(run, function (f) { return (1.25 - 0.5 * f) * (0.85 + 0.15 * Math.sin(f * 9)); });
    // A rounded bead leads the run, so its front is a drop, never a cut end.
    var head = x.add(new T.Mesh(new T.SphereGeometry(0.24 * s, 14, 8), runM)); head.scale.set(1, 0.45, 1.3); head.visible = false;
  }
  return function (x) {
    var t = x.t, k = x.k, sg = share.g;
    // A run sets out only once the big pool's edge has reached its start, and drains back into the pool
    // before the pool shrinks, so no loose length ever lies on the table on its own.
    if (ts == null && (!run || share.R >= R0 || t > 1.6)) ts = t;
    var reach = ts == null ? 0 : smooth(ts, ts + 0.9, t) * (1 - smooth(2.3, 2.85, t));
    if (run) { run.grow(reach); run.m.material.opacity = k; run.m.material.emissiveIntensity = 0.15 + 0.25 * sg;
      head.visible = reach > 0.03 && reach < 0.97;
      if (head.visible) { var hp = run.cur.getPointAt(reach), ht = run.cur.getTangentAt(reach); head.position.set(hp.x, hp.y * 0.5, hp.z); head.rotation.y = Math.atan2(ht.x, ht.z); head.scale.setScalar(1); head.scale.set(1, 0.45, 1.3).multiplyScalar(0.85 + 0.15 * Math.sin(t * 6)); } }
    var g = ts == null ? 0 : smooth(ts + (run ? 0.8 : 0), ts + (run ? 1.5 : 1.0), t), rr = (near ? 1.8 : 1.4) * s * g;
    // A die the big pool already reaches bleeds into it; a second pool there only shows as a step.
    if (inside) rr = 0;
    pool.scale.set(rr + 0.001, 0.1 * s * g + 0.001, rr + 0.001); pm.opacity = k;
    pm.emissiveIntensity = sg;
    tintDie(x.die, '#a00818', 0.2 * hump(t, 0.6, 1.2, 1.8, 2.6) * k);
    if (t > 2.0) x.once('n', function () { glowNumeral(x.die, x.fi, '#ff3a4a', 0.7); });
  };
}, BLEED_BEAT);
registerCrit('bleeding', { name: 'The bleeding', kind: 'succ', fx: bleeding, beat: BLEED_BEAT, peak: BLEED_BEAT + 1.6, echo: bleedingEcho,
  what: 'The die rises and bleeds out into a deep, glossy pool with slow red light far down in it; bats wheel over it, and the die settles back into the pool, its 20 burning.',
  echoWhat: 'A thin run of the pool reaches this die and it bleeds into a small pool of its own.' });
// The blood eyes bleed the same blood.
export { bat, place, poolGeo, poolMat };
