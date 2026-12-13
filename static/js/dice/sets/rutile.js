// ==================== Rutilated quartz ====================
// Quartz with something caught inside as it grew. Rutile: fine golden needles, straight as wire, in loose
// sheaves that cross one another at their own depths, so they slide past each other as the die turns.
// Frost: a frozen feather, the white fern-like fracture that runs through clear crystal, hanging in the
// middle with a few smaller veils. The needles are real thin rods of metal inside the die and catch the
// room's light like wire. The number is solid ink on the surface with a dark keyline.
import {
  canvas, dot, hexA, mix, mulberry, paintNumeral, registerSet, strokeW
} from '../engine.js';

// ---------- Colours ----------
// tint and alpha: the quartz; lift: how far a clear body is held pale (see the shader); needles: their
// metal colour (none for frost) and count how many; feather: whether a frozen feather hangs inside.
var RUTILE = [
  { key: 'smoky', name: 'Smoky quartz and gold', note: 'Smoky brown quartz full of golden needles, cream numbers', tint: '#7a5a3c', alpha: 0.34,
    needles: '#f0bf55', count: 52, ink: '#fff2d6', keyline: 'rgba(18,10,4,.94)', burn: '#ffd36b', base: { grad: ['#b8a088', '#3a2c20'], rough: 0.03 } },
  { key: 'clear', name: 'Clear quartz and gold', note: 'Water-clear quartz with sheaves of golden needles, gold numbers', tint: '#e6edf4', alpha: 0.08, lift: 1,
    needles: '#e9b04a', count: 44, ink: '#f4c65a', keyline: 'rgba(10,12,20,.92)', burn: '#ffcf6b', base: { grad: ['#f4f8fc', '#9aa8b8'], rough: 0.03 } },
  { key: 'frost', name: 'Frost feather', note: 'Clear crystal with a frozen white feather caught inside, ice-blue numbers', tint: '#bcdcf6', alpha: 0.14, lift: 1,
    needles: null, feather: true, ink: '#a8d8ff', keyline: 'rgba(8,22,44,.94)', burn: '#9fd8ff', base: { grad: ['#f0f8ff', '#8fb0cc'], rough: 0.03 } }
];

// ---------- What is caught inside ----------
// A point well inside the die's faces (unit solid, so the margin is in die radii).
function inside(sd, p, margin) {
  for (var i = 0; i < sd.faces.length; i++) { var f = sd.faces[i]; if (dot(p, f.n) > dot(f.c, f.n) - margin) return false; }
  return true;
}
// Sheaves of needles: each sheaf has a main direction its needles lean along, a little apart.
function needleList(sd, count, rnd) {
  var out = [], sheaves = 2 + Math.floor(rnd() * 2), guard = 0;
  var dirs = []; for (var s = 0; s < sheaves; s++) { var a = rnd() * 6.283, z = rnd() * 2 - 1, r = Math.sqrt(1 - z * z); dirs.push({ x: Math.cos(a) * r, y: z, z: Math.sin(a) * r }); }
  while (out.length < count && guard++ < count * 60) {
    var d0 = dirs[out.length % sheaves], j = 0.14;
    var d = { x: d0.x + (rnd() - 0.5) * j, y: d0.y + (rnd() - 0.5) * j, z: d0.z + (rnd() - 0.5) * j }, l = Math.hypot(d.x, d.y, d.z);
    d = { x: d.x / l, y: d.y / l, z: d.z / l };
    var c = { x: (rnd() * 2 - 1) * 0.7, y: (rnd() * 2 - 1) * 0.7, z: (rnd() * 2 - 1) * 0.7 }, half = 0.3 + rnd() * 0.5;
    // Shorten a needle until both its ends sit inside the crystal.
    for (var k = 0; k < 6 && half > 0.08; k++) {
      var a1 = { x: c.x + d.x * half, y: c.y + d.y * half, z: c.z + d.z * half }, a2 = { x: c.x - d.x * half, y: c.y - d.y * half, z: c.z - d.z * half };
      if (inside(sd, a1, 0.1) && inside(sd, a2, 0.1)) { out.push({ c: c, d: d, half: half, r: 0.0045 + rnd() * rnd() * 0.006 }); break; }
      half *= 0.7;
    }
  }
  return out;
}
// The frozen feather: a curved spine with fine branches on both sides, white and part see-through.
var featherTex = null;
function feather(T) {
  if (featherTex) return featherTex;
  var S = 256, cv = canvas(S), g = cv.getContext('2d'), rnd = mulberry(77), i, t;
  g.lineCap = 'round';
  function pt(t) { return [S * 0.12 + t * S * 0.76, S * 0.5 + Math.sin(t * 2.6 + 0.4) * S * 0.12]; }
  // A milky veil along the spine, then the barbs and the spine over it.
  g.save(); g.filter = 'blur(6px)'; g.strokeStyle = 'rgba(255,255,255,.22)'; g.lineWidth = S * 0.18; g.beginPath();
  for (t = 0; t <= 1.001; t += 0.05) { var p0 = pt(t); if (t === 0) g.moveTo(p0[0], p0[1]); else g.lineTo(p0[0], p0[1]); } g.stroke(); g.restore();
  var barbs = [], DARK = 'rgba(28,58,96,';
  for (i = 0; i < 260; i++) {
    t = rnd(); var p = pt(t), side = rnd() > 0.5 ? 1 : -1, len = S * (0.05 + 0.2 * Math.sin(t * Math.PI)) * (0.6 + rnd() * 0.5);
    var ang = -0.9 * side + (rnd() - 0.5) * 0.3, q = pt(Math.min(1, t + 0.01)), base = Math.atan2(q[1] - p[1], q[0] - p[0]) + Math.PI / 2 * side + ang * 0.5;
    barbs.push({ p: p, base: base, len: len, side: side, a: 0.5 + rnd() * 0.5, w: 0.8 + rnd() * 1.4 });
  }
  // Each barb and the spine twice: a dark blue edge first, so the feather shows on a pale page, then
  // the white that glows on a dark one.
  [[DARK, 2.2], [null, 1]].forEach(function (pass) {
    barbs.forEach(function (b) {
      g.strokeStyle = pass[0] ? pass[0] + (b.a * 0.8) + ')' : 'rgba(255,255,255,' + b.a + ')'; g.lineWidth = b.w * pass[1];
      g.beginPath(); g.moveTo(b.p[0], b.p[1]);
      g.quadraticCurveTo(b.p[0] + Math.cos(b.base) * b.len * 0.5, b.p[1] + Math.sin(b.base) * b.len * 0.5, b.p[0] + Math.cos(b.base + 0.35 * b.side) * b.len, b.p[1] + Math.sin(b.base + 0.35 * b.side) * b.len); g.stroke();
    });
    g.strokeStyle = pass[0] ? pass[0] + '.85)' : 'rgba(255,255,255,.95)'; g.lineWidth = 2.2 * pass[1]; g.beginPath();
    for (t = 0; t <= 1.001; t += 0.02) { var p1 = pt(t); if (t === 0) g.moveTo(p1[0], p1[1]); else g.lineTo(p1[0], p1[1]); } g.stroke();
  });
  featherTex = new T.CanvasTexture(cv); featherTex.colorSpace = T.SRGBColorSpace; featherTex.anisotropy = 4;
  return featherTex;
}
var rutileCount = 0;
function rutileBuild(T, die, q) {
  var c = die.th, hd = q.detail !== 'basic', s = die.size, rnd = mulberry(++rutileCount * 977 + die.sides * 13), parts = [], dispose = [];
  if (c.needles) {
    var list = needleList(die.sd, hd ? c.count : Math.round(c.count * 0.5), rnd);
    var geo = new T.CylinderGeometry(1, 1, 1, hd ? 6 : 4, 1, true);
    var mat = new T.MeshPhysicalMaterial({ color: c.needles, metalness: 1, roughness: 0.18, envMapIntensity: 2.2, emissive: new T.Color(c.needles), emissiveIntensity: 0.35 });
    var im = new T.InstancedMesh(geo, mat, list.length), Y = new T.Vector3(0, 1, 0), M = new T.Matrix4(), Q = new T.Quaternion();
    list.forEach(function (n, i) {
      Q.setFromUnitVectors(Y, new T.Vector3(n.d.x, n.d.y, n.d.z));
      M.compose(new T.Vector3(n.c.x * s, n.c.y * s, n.c.z * s), Q, new T.Vector3(n.r * s, n.half * 2 * s, n.r * s)); im.setMatrixAt(i, M);
    });
    im.renderOrder = 1.5; parts.push(im); dispose.push(geo, mat);
  }
  if (c.feather) {
    // A fracture catches light inside the crystal: near white, with the drawing's own dark edge for a pale page.
    var fm = new T.MeshStandardMaterial({ map: feather(T), color: '#e2eefb', transparent: true, depthWrite: false, side: T.DoubleSide, roughness: 0.3, metalness: 0.3, envMapIntensity: 1.4,
      emissive: new T.Color('#cfe6ff'), emissiveMap: feather(T), emissiveIntensity: 0.28 });
    var fg = new T.PlaneGeometry(1, 1);
    [[1.55, 0], [0.7, 1], [0.55, 1]].slice(0, hd ? 3 : 1).forEach(function (f) {
      var m = new T.Mesh(fg, fm), sc = die.rest * f[0] * 1.3;
      m.scale.set(sc, sc, sc); m.rotation.set(rnd() * 6.28, rnd() * 6.28, rnd() * 6.28);
      // The main feather lies broadly face-up in the die's own space, so it shows on most landings.
      if (!f[1]) m.rotation.set(-Math.PI / 2 + (rnd() - 0.5) * 0.9, 0, rnd() * 6.28);
      if (f[1]) m.position.set((rnd() - 0.5) * die.rest * 0.6, (rnd() - 0.5) * die.rest * 0.6, (rnd() - 0.5) * die.rest * 0.6);
      m.renderOrder = 1.5; parts.push(m);
    });
    dispose.push(fg, fm);
  }
  return { parts: parts, tick: null, dispose: function () { dispose.forEach(function (o) { o.dispose(); }); } };
}

registerSet({
  key: 'rutile', name: 'Rutilated quartz', note: 'Clear or smoky quartz with fine golden needles grown through it, or a frozen white feather hanging inside.',
  show: 'molten', bev: 0.05, see: 'glass',
  colours: RUTILE,
  paint: function (g, lay, c) {
    var cv = lay.cv, w = strokeW(lay) * 1.1;
    g.clearRect(0, 0, cv, cv);
    g.globalAlpha = c.alpha; g.fillStyle = mix(c.tint, '#000000', 0.35); g.fillRect(0, 0, cv, cv); g.globalAlpha = 1;
    g.lineJoin = 'round';
    // A clear body is pale on a light page, so its number carries a coloured ink and a heavier keyline
    // that read on either page.
    g.fillStyle = g.strokeStyle = c.keyline; paintNumeral(g, lay, lay.style, w * (c.lift ? 2.1 : 1.75));
    g.fillStyle = g.strokeStyle = c.ink; paintNumeral(g, lay, lay.style, w);
  },
  surface: function (g, lay) {
    var w = strokeW(lay) * 1.1;
    g.fillStyle = g.strokeStyle = 'rgb(0,90,0)'; paintNumeral(g, lay, lay.style, w);
  },
  height: function (g, lay) {
    var w = strokeW(lay) * 1.1;
    g.fillStyle = g.strokeStyle = '#d8d8d8'; paintNumeral(g, lay, lay.style, w * 1.5);
  },
  rim: function (c) { return { col: hexA(mix(c.tint, '#000000', 0.35), Math.min(0.8, c.alpha + 0.2)), rough: 0.02, metal: 0 }; },
  physical: function (c, q) { return { clearcoat: q.detail === 'basic' ? 0 : 1, clearcoatRoughness: 0.02, envMapIntensity: 1.45, specularIntensity: 1, ior: 1.54 }; },
  shader: function (s, c) {
    // Glass laid over the page darkens it wherever its colour is below the page's, so clear quartz went
    // grey on a light page. Clear colours keep their body pale and half as dense instead: on a light page
    // it stays bright and the page shows through, on a dark one it is only a faint sheen.
    s.uniforms.uRqPale = { value: this.emissive.clone().set(mix(c.tint, '#ffffff', 0.4)) };
    s.uniforms.uRqLift = { value: c.lift || 0 };
    s.fragmentShader = 'uniform vec3 uRqPale; uniform float uRqLift;\n' + s.fragmentShader;
    // The rounded edges (red in the surface map) keep their grey, so the die still has an outline.
    var rqLift = ['float rqBody = rqShow * uRqLift * ( 1.0 - texture2D( emissiveMap, vEmissiveMapUv ).r );',
      'outgoingLight = mix( outgoingLight, max( outgoingLight, uRqPale ), rqBody );',
      'diffuseColor.a *= 1.0 - 0.5 * rqBody;', '#include <opaque_fragment>'].join('\n');
    // Quartz is clearest looking straight in and deepens toward the edges, where light crosses more stone.
    if (this.side !== 1) {
      s.fragmentShader = s.fragmentShader.replace('#include <lights_physical_fragment>', [
        'float rqShow = 1.0 - smoothstep( 0.62, 0.9, sampledDiffuseColor.a );',
        'float rqNv = clamp( dot( normal, normalize( vViewPosition ) ), 0.0, 1.0 );',
        'diffuseColor.a = mix( diffuseColor.a, diffuseColor.a * ( 0.45 + 1.4 * pow( 1.0 - rqNv, 1.6 ) ), rqShow );',
        '#include <lights_physical_fragment>'].join('\n'))
      .replace('#include <opaque_fragment>', rqLift);
      return;
    }
    // The far side's mirrored numbers drop to a faint ghost so they don't crowd the near ones.
    s.uniforms.uFarA = { value: c.alpha };
    s.fragmentShader = 'uniform float uFarA;\n' + s.fragmentShader.replace('float glassSpec',
      'float farKeep = smoothstep( uFarA + 0.12, uFarA + 0.4, diffuseColor.a );\ndiffuseColor.a = mix( diffuseColor.a, uFarA * 0.7, farKeep );\nfloat glassSpec')
      .replace('#include <opaque_fragment>', 'float rqShow = 1.0 - smoothstep( 0.62, 0.9, sampledDiffuseColor.a );\n' + rqLift);
  },
  build: rutileBuild,
  cover: function () { return 0.4; }
});
