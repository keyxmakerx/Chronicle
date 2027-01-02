// What the Warded dice, their throw and their crits share: invented sigils (never a real alphabet),
// the glyph pictures made from them once, and the solid pieces built from those (a ward ring, a glyph
// tile, a warding shard). Every piece is a lit mesh; only the carved glyphs give light.
import { mulberry } from '../engine.js';

// ---------- Sigils ----------
// A sigil is two to four marks on a small grid: a stem or a bowl to carry it, then rings, dots, bars,
// hooks and short arcs. At least one mark is curved, which keeps clear of straight-line runic
// alphabets; the grid and the mix keep clear of letters.
var NODES = [[-0.32, -0.36], [0, -0.4], [0.32, -0.36], [-0.34, 0], [0, 0], [0.34, 0], [-0.32, 0.36], [0, 0.4], [0.32, 0.36]];
function sigilMarks(seed) {
  var r = mulberry(seed * 7919 + 17), marks = [], stem = r() < 0.55;
  function node() { return NODES[Math.floor(r() * NODES.length)]; }
  // The carrier, always ended with a small ring or dot: that terminal is what keeps a sigil from
  // reading as a letter.
  if (stem) { var sx = (r() - 0.5) * 0.3, y0 = -0.42, y1 = 0.42; marks.push({ t: 'stem', x: sx, y0: y0, y1: r() < 0.5 ? y1 : 0.2 });
    marks.push(r() < 0.6 ? { t: 'ring', x: sx, y: r() < 0.5 ? y0 - 0.02 : 0.32, rad: 0.1 } : { t: 'dot', x: sx, y: y0, rad: 0.08 }); }
  else { var a0 = r() * 6.28, sp = 3.0 + r() * 1.4, rad = 0.26 + r() * 0.1, by = (r() - 0.5) * 0.2;
    marks.push({ t: 'bowl', x: 0, y: by, rad: rad, a0: a0, span: sp });
    marks.push({ t: 'dot', x: Math.cos(a0 + sp) * rad, y: by + Math.sin(a0 + sp) * rad, rad: 0.075 }); }
  var n = 2 + Math.floor(r() * 2);
  for (var i = 0; i < n; i++) {
    var u = r(), p = node();
    // Full bars across a stem make crosses and daggers, so a stem only takes short spurs.
    if (u < 0.2) marks.push({ t: 'ring', x: p[0] * 0.9, y: p[1] * 0.9, rad: 0.08 + r() * 0.05 });
    else if (u < 0.35) marks.push({ t: 'dot', x: p[0], y: p[1], rad: 0.055 + r() * 0.03 });
    else if (u < 0.5) { var x0 = stem ? (r() < 0.5 ? -0.36 : 0.04) : -0.3; marks.push({ t: 'bar', y: p[1] * 0.9, x0: x0, x1: x0 + 0.3 + r() * 0.08 }); }
    else if (u < 0.75) marks.push({ t: 'arc', x: p[0] * 0.6, y: p[1] * 0.6, rad: 0.14 + r() * 0.12, a0: r() * 6.28, span: 1.4 + r() * 1.6 });
    else { var q = node(); marks.push({ t: 'hook', x0: p[0], y0: p[1], x1: q[0] * 0.6, y1: q[1] * 0.6, bend: (r() - 0.5) * 0.6 }); }
  }
  // Only a few are mirrored: symmetric marks drift toward letters (crosses, tridents, omegas).
  return { marks: marks, mirror: r() < 0.18, lean: (r() - 0.5) * 0.35 };
}
// The sigils actually drawn: picked by eye from the generator's output, keeping only those that
// resemble no letter or numeral of any alphabet we could think of. Any seed maps onto this list.
var KEEP = [3, 10, 12, 13, 18, 19, 20, 22, 24, 25, 28, 32, 33, 36, 37, 41, 42, 43, 44, 45, 46, 49, 51, 54, 56, 59, 65, 67, 68, 72, 75, 76, 77, 78, 81, 82, 84, 87, 89, 91, 95];
// Draws a sigil (chosen by seed) centred at x, y, size px tall, with the current stroke and fill.
export function sigil(g, x, y, size, seed, w) {
  var sg = sigilMarks(KEEP[((Math.round(seed) % KEEP.length) + KEEP.length) % KEEP.length]), k = size;
  g.save(); g.translate(x, y); g.rotate(sg.lean); g.lineCap = 'round'; g.lineJoin = 'round'; g.lineWidth = w || Math.max(1, size * 0.1);
  function draw(sx) {
    sg.marks.forEach(function (m) {
      g.beginPath();
      if (m.t === 'stem') { g.moveTo(sx * m.x * k, m.y0 * k); g.lineTo(sx * m.x * k, m.y1 * k); g.stroke(); }
      else if (m.t === 'bowl' || m.t === 'arc') { g.arc(sx * m.x * k, m.y * k, m.rad * k, m.a0, m.a0 + m.span, sx < 0); g.stroke(); }
      else if (m.t === 'ring') { g.arc(sx * m.x * k, m.y * k, m.rad * k, 0, 6.2832); g.stroke(); }
      else if (m.t === 'dot') { g.arc(sx * m.x * k, m.y * k, m.rad * k, 0, 6.2832); g.fill(); }
      else if (m.t === 'bar') { g.moveTo(sx * m.x0 * k, m.y * k); g.lineTo(sx * m.x1 * k, m.y * k); g.stroke(); }
      else { var mx = (m.x0 + m.x1) / 2 + m.bend * (m.y1 - m.y0), my = (m.y0 + m.y1) / 2 - m.bend * (m.x1 - m.x0);
        g.moveTo(sx * m.x0 * k, m.y0 * k); g.quadraticCurveTo(sx * mx * k, my * k, sx * m.x1 * k, m.y1 * k); g.stroke(); }
    });
  }
  draw(1); if (sg.mirror) draw(-1);
  g.restore();
}

// ---------- Pictures ----------
function cnv(w, h) { var c = document.createElement('canvas'); c.width = w; c.height = h; return c; }
var TEX = {};
// A band of sigils for a ring: white glyphs on black, a fine double border, a small lozenge between
// glyphs. The ring reads it as light, so black gives none.
export function bandTex(T, seed) {
  var key = 'band' + seed; if (TEX[key]) return TEX[key];
  var W = 1024, H = 128, c = cnv(W, H), g = c.getContext('2d'), n = 14, r = mulberry(seed);
  g.fillStyle = '#000'; g.fillRect(0, 0, W, H);
  g.strokeStyle = g.fillStyle = '#fff';
  g.globalAlpha = 0.55; g.lineWidth = 5; g.beginPath(); g.moveTo(0, 12); g.lineTo(W, 12); g.moveTo(0, H - 12); g.lineTo(W, H - 12); g.stroke(); g.globalAlpha = 1;
  for (var i = 0; i < n; i++) {
    var x = (i + 0.5) * W / n;
    sigil(g, x, H / 2, 74, seed * 31 + i, 9);
    // Lozenges between glyphs, uneven in size so the band never ticks like a ruler.
    var lx = (i + 1) * W / n, s = 5 + r() * 5; g.beginPath(); g.moveTo(lx, H / 2 - s); g.lineTo(lx + s * 0.6, H / 2); g.lineTo(lx, H / 2 + s); g.lineTo(lx - s * 0.6, H / 2); g.closePath(); g.fill();
  }
  var t = new T.CanvasTexture(c); t.wrapS = T.RepeatWrapping; t.anisotropy = 8; t.userData.shared = true; TEX[key] = t; return t;
}
// Sixteen sigils on a 4 by 4 sheet, one per tile.
export function glyphSheet(T) {
  if (TEX.sheet) return TEX.sheet;
  var S = 512, c = cnv(S, S), g = c.getContext('2d');
  g.fillStyle = '#000'; g.fillRect(0, 0, S, S); g.strokeStyle = g.fillStyle = '#fff';
  for (var i = 0; i < 16; i++) {
    var x = (i % 4 + 0.5) * S / 4, y = (Math.floor(i / 4) + 0.5) * S / 4;
    g.globalAlpha = 0.5; g.lineWidth = 4; g.strokeRect(x - 56, y - 56, 112, 112); g.globalAlpha = 1;
    sigil(g, x, y, 80, 400 + i * 13, 10);
  }
  var t = new T.CanvasTexture(c); t.anisotropy = 8; t.userData.shared = true; TEX.sheet = t; return t;
}

// ---------- Pieces ----------
// A flat ring with its glyphs carved round the top and the underside, and short walls: from straight
// above a lying ring shows its face, and a tilted one its wall too. u runs round, v across.
export function annulus(T, rin, rout, th, seg) {
  seg = seg || 96;
  var pos = [], uv = [], nor = [], idx = [], rep = 1;
  function quad(a, b, c, d) { idx.push(a, b, d, b, c, d); }
  function ringFace(y, ny, flip) {
    var base = pos.length / 3;
    for (var i = 0; i <= seg; i++) {
      var a = i / seg * Math.PI * 2, ca = Math.cos(a), sa = Math.sin(a);
      pos.push(ca * rin, y, sa * rin, ca * rout, y, sa * rout); nor.push(0, ny, 0, 0, ny, 0);
      uv.push(i / seg * rep, 0.08, i / seg * rep, 0.92);
    }
    for (i = 0; i < seg; i++) { var p = base + i * 2; if (flip) quad(p, p + 2, p + 3, p + 1); else quad(p, p + 1, p + 3, p + 2); }
  }
  function wall(r, s) {
    var base = pos.length / 3;
    for (var i = 0; i <= seg; i++) {
      var a = i / seg * Math.PI * 2, ca = Math.cos(a), sa = Math.sin(a);
      pos.push(ca * r, -th / 2, sa * r, ca * r, th / 2, sa * r); nor.push(ca * s, 0, sa * s, ca * s, 0, sa * s);
      // The walls carry only the band's border line: too thin for glyphs to read.
      uv.push(i / seg * rep, 0.0, i / seg * rep, 0.12);
    }
    for (i = 0; i < seg; i++) { var p = base + i * 2; if (s > 0) quad(p, p + 2, p + 3, p + 1); else quad(p, p + 1, p + 3, p + 2); }
  }
  ringFace(th / 2, 1, false); ringFace(-th / 2, -1, true); wall(rout, 1); wall(rin, -1);
  var g = new T.BufferGeometry();
  g.setAttribute('position', new T.Float32BufferAttribute(pos, 3)); g.setAttribute('normal', new T.Float32BufferAttribute(nor, 3)); g.setAttribute('uv', new T.Float32BufferAttribute(uv, 2));
  g.setIndex(idx); return g;
}
// One arc of such a ring, from a0 to a1, with end caps: the pieces a ring breaks into.
export function arcPiece(T, rin, rout, th, a0, a1, rep) {
  var seg = Math.max(4, Math.round((a1 - a0) * 16)), pos = [], uv = [], idx = [];
  function v(x, y, z, u, w) { pos.push(x, y, z); uv.push(u, w); return pos.length / 3 - 1; }
  function quad(a, b, c, d) { idx.push(a, b, d, b, c, d); }
  var top = [], bot = [], ow = [], iw = [];
  for (var i = 0; i <= seg; i++) {
    var a = a0 + (a1 - a0) * i / seg, ca = Math.cos(a), sa = Math.sin(a), u = a / (Math.PI * 2) * (rep || 1);
    top.push([v(ca * rin, th / 2, sa * rin, u, 0.08), v(ca * rout, th / 2, sa * rout, u, 0.92)]);
    bot.push([v(ca * rin, -th / 2, sa * rin, u, 0.08), v(ca * rout, -th / 2, sa * rout, u, 0.92)]);
    ow.push([v(ca * rout, -th / 2, sa * rout, u, 0), v(ca * rout, th / 2, sa * rout, u, 0.12)]);
    iw.push([v(ca * rin, -th / 2, sa * rin, u, 0), v(ca * rin, th / 2, sa * rin, u, 0.12)]);
  }
  for (i = 0; i < seg; i++) {
    quad(top[i][0], top[i][1], top[i + 1][1], top[i + 1][0]);
    quad(bot[i][0], bot[i + 1][0], bot[i + 1][1], bot[i][1]);
    quad(ow[i][0], ow[i + 1][0], ow[i + 1][1], ow[i][1]);
    quad(iw[i][0], iw[i][1], iw[i + 1][1], iw[i + 1][0]);
  }
  [[0, -1], [seg, 1]].forEach(function (e) { var j = e[0], a = top[j], b = bot[j];
    if (e[1] < 0) quad(b[0], b[1], a[1], a[0]); else quad(b[0], a[0], a[1], b[1]); });
  var g = new T.BufferGeometry(); g.setAttribute('position', new T.Float32BufferAttribute(pos, 3)); g.setAttribute('uv', new T.Float32BufferAttribute(uv, 2));
  g.setIndex(idx); g.computeVertexNormals(); return g;
}
// Dark worked metal with its glyphs lit in the colour's glow. emissiveIntensity is how strongly.
export function wardMat(T, glow, seed, rep) {
  var t = bandTex(T, seed || 3).clone(); t.repeat.set(rep || 1, 1); t.needsUpdate = true; t.userData.shared = false;
  return new T.MeshStandardMaterial({ color: '#2a2634', roughness: 0.42, metalness: 0.75, envMapIntensity: 0.9, emissive: glow, emissiveMap: t, emissiveIntensity: 1.6 });
}
// A stone tile with one sigil cut into its top, lit from inside. i picks the sigil.
export function tileGeo(T, w, h, i) {
  var g = new T.BoxGeometry(w, h, w), uv = g.attributes.uv, u0 = (i % 4) / 4, v0 = 1 - (Math.floor(i / 4) + 1) / 4;
  // Only the top face (+y, the third of six) shows the sigil; the others take a dark corner of the sheet.
  for (var f = 0; f < 6; f++) for (var j = 0; j < 4; j++) {
    var n = f * 4 + j, x = uv.getX(n), y = uv.getY(n);
    if (f === 2) uv.setXY(n, u0 + x / 4, v0 + y / 4); else uv.setXY(n, u0 + 0.005, v0 + 0.005);
  }
  return g;
}
export function tileMat(T, glow) {
  return new T.MeshStandardMaterial({ color: '#34303c', roughness: 0.55, metalness: 0.3, emissive: glow, emissiveMap: glyphSheet(T), emissiveIntensity: 1.5, envMapIntensity: 0.7 });
}
// A warding shard: a long dark crystal point, faceted, glowing a little along its facets.
export function shardGeo(T) { var g = new T.OctahedronGeometry(1, 0); g.scale(0.5, 1.5, 0.5); return g; }
export function shardMat(T, glow) { return new T.MeshStandardMaterial({ color: '#1c1826', emissive: glow, emissiveIntensity: 0.7, roughness: 0.22, metalness: 0.55, flatShading: true }); }

// ---------- The die's own sigils ----------
// How brightly a Warded die's carved sigils glow (1 at rest). Crits dim them to nothing on a 1.
export function setGlow(die, k) { var u = die && die.mat && die.mat.userData.wd; if (u) u.k.value = k; }
export function getGlow(die) { var u = die && die.mat && die.mat.userData.wd; return u ? u.k.value : 0; }
export function glowOf(die) { return (die && die.th && die.th.glow) || '#9a6bff'; }
