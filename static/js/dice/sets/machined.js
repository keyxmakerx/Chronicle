// ==================== Machined metal ====================
// Solid metal turned on a lathe: each face is spun with fine circular brushing, so its highlight runs
// round the face as a bright arc rather than sitting as one spot. The edges are polished to a mirror.
// The number is cut deep and filled flush with enamel, with the bright bevel of the cut showing round
// it. The brushing direction is a real anisotropy map built per face, not painted streaks.
import {
  canvas, hexA, isLight, mix, mulberry, paintNumeral, polyPath, registerSet, strokeW
} from '../engine.js';

// ---------- Colours ----------
// base.grad: the metal [light, shade]; rim: the polished edge; enamel: the fill in the number; lip:
// the bright bevel of the cut; pop: the enamel the landed number rises in (dark on a bright metal, so it reads).
var MACHINED = [
  { key: 'steel', name: 'Steel and black enamel', note: 'Brushed steel, mirror edges, black enamel numbers', burn: '#4aa8ff', ink: '#12151c',
    rim: '#eef1f5', enamel: '#12151c', pop: '#1238b8', lip: '#e6eaef', base: { grad: ['#bfc4cb', '#868d97'], rough: 0.34 } },
  { key: 'gold', name: 'Gold and oxblood enamel', note: 'Brushed gold, mirror edges, deep red enamel numbers', burn: '#ff5a3a', ink: '#4a0a10',
    rim: '#ffe29a', enamel: '#34050b', pop: '#3a040a', lip: '#fff3c8', base: { grad: ['#e2b75a', '#a17420'], rough: 0.32 } },
  { key: 'gunmetal', name: 'Gunmetal and copper', note: 'Dark brushed gunmetal, copper edges, ivory enamel numbers', burn: '#ffb070', ink: '#f2e8d2',
    rim: '#e9926a', enamel: '#f2e8d2', pop: '#fff0d8', lip: '#ffc7a6', base: { grad: ['#6f747e', '#3a3e46'], rough: 0.32 } }
];

function numberCut(g, lay, w) { paintNumeral(g, lay, lay.style, w * 1.55); }
function numberFill(g, lay, w) { paintNumeral(g, lay, lay.style, w); }

// ---------- The brushing ----------
// Anisotropy map: red and green hold the brushing direction in the face's own texture space, blue its
// strength. Each face is brushed in circles round its centre; the number (enamel) is not brushed.
var anisoCache = new WeakMap();
function anisoMap(T, atl) {
  if (anisoCache.has(atl)) return anisoCache.get(atl);
  var half = 0.5, W = Math.round(atl.W * half), H = Math.round(atl.H * half), cv = canvas(W, H), g = cv.getContext('2d');
  var img = g.createImageData(W, H), d = img.data, mask = canvas(W, H), mg = mask.getContext('2d');
  mg.fillStyle = '#000'; mg.fillRect(0, 0, W, H);
  atl.lays.forEach(function (lay) {
    var L = lay.cell; mg.save(); mg.translate(L.x * half, L.y * half); mg.scale(half, half);
    mg.fillStyle = '#fff'; polyPath(mg, lay.inner); mg.fill();
    // The polished chamfer is not brushed.
    mg.strokeStyle = '#000'; mg.lineWidth = 9 * lay.cv / 256; polyPath(mg, lay.inner); mg.stroke();
    mg.fillStyle = mg.strokeStyle = '#000'; numberCut(mg, lay, strokeW(lay)); mg.restore();
  });
  var m = mg.getImageData(0, 0, W, H).data;
  atl.lays.forEach(function (lay) {
    var L = lay.cell, x0 = Math.round(L.x * half), y0 = Math.round(L.y * half), n = Math.round(lay.cv * half), cx = lay.cx * half, cy = lay.cy * half;
    for (var y = 0; y < n; y++) for (var x = 0; x < n; x++) {
      var X = x0 + x, Y = y0 + y; if (X >= W || Y >= H) continue;
      var i = (Y * W + X) * 4, dx = x - cx, dy = y - cy, l = Math.hypot(dx, dy) || 1;
      // Along the circle: (-dy, dx) on the canvas; the texture's v runs up, so its sign flips.
      d[i] = Math.round((-dy / l * 0.5 + 0.5) * 255); d[i + 1] = Math.round((-dx / l * 0.5 + 0.5) * 255);
      d[i + 2] = m[i]; d[i + 3] = 255;
    }
  });
  g.putImageData(img, 0, 0);
  var t = new T.CanvasTexture(cv); t.anisotropy = 8;
  anisoCache.set(atl, t);
  return t;
}

registerSet({
  key: 'machined', name: 'Machined metal', note: 'Heavy turned metal with circular brushing on every face, mirror-polished edges and numbers cut deep and filled with enamel.',
  show: 'enamel', bev: 0.1, see: null, relief: 1.7, dense: true,
  colours: MACHINED,
  paint: function (g, lay, c, seed) {
    var cv = lay.cv, k = cv / 256, w = strokeW(lay), rnd = mulberry(seed);
    var gr = g.createLinearGradient(0, 0, cv, cv);
    gr.addColorStop(0, c.base.grad[0]); gr.addColorStop(1, c.base.grad[1]); g.fillStyle = gr; g.fillRect(0, 0, cv, cv);
    // Lathe rings: fine concentric lines a shade lighter or darker.
    g.save(); polyPath(g, lay.inner); g.clip();
    for (var r = 2 * k; r < cv * 0.75; r += (0.9 + rnd() * 1.4) * k) {
      g.strokeStyle = rnd() > 0.5 ? 'rgba(255,255,255,' + (0.04 + rnd() * 0.07) + ')' : 'rgba(0,0,0,' + (0.03 + rnd() * 0.06) + ')';
      g.lineWidth = (0.5 + rnd() * 0.8) * k; g.beginPath(); g.arc(lay.cx, lay.cy, r, 0, 7); g.stroke();
    }
    g.restore();
    // The polished chamfer round the face, where it turns into the rounded edge.
    g.strokeStyle = hexA(c.rim, 0.85); g.lineWidth = 5 * k; polyPath(g, lay.inner); g.stroke();
    // The cut: its bright bevel, a shadowed wall on the far side, then the enamel filling it.
    g.lineJoin = 'round';
    g.fillStyle = g.strokeStyle = c.lip; g.save(); g.translate(-w * 0.08, -w * 0.1); numberCut(g, lay, w); g.restore();
    g.fillStyle = g.strokeStyle = mix(c.base.grad[1], '#000000', 0.55); g.save(); g.translate(w * 0.1, w * 0.12); numberCut(g, lay, w * 0.92); g.restore();
    g.fillStyle = g.strokeStyle = c.enamel; numberFill(g, lay, w * 1.12);
    // A glint on the enamel, as a glossy fill catches the light.
    g.fillStyle = g.strokeStyle = hexA(mix(c.enamel, '#ffffff', 0.6), 0.35); g.save(); g.translate(-w * 0.12, -w * 0.16); numberFill(g, lay, w * 0.28); g.restore();
  },
  // Brushed metal everywhere, mirror on the chamfer, the enamel glossy and not metal.
  surface: function (g, lay, c) {
    var cv = lay.cv, k = cv / 256, w = strokeW(lay);
    g.fillStyle = 'rgb(0,' + Math.round(c.base.rough * 255) + ',255)'; g.fillRect(0, 0, cv, cv);
    g.strokeStyle = 'rgb(0,28,255)'; g.lineWidth = 5 * k; polyPath(g, lay.inner); g.stroke();
    g.fillStyle = g.strokeStyle = 'rgb(0,70,255)'; numberCut(g, lay, w);
    g.fillStyle = g.strokeStyle = 'rgb(0,30,0)'; numberFill(g, lay, w * 1.12);
  },
  height: function (g, lay) {
    var cv = lay.cv, k = cv / 256, w = strokeW(lay);
    g.fillStyle = '#c8c8c8'; g.fillRect(0, 0, cv, cv);
    g.save(); try { g.filter = 'blur(' + (0.8 * k) + 'px)'; } catch (e) {}
    g.fillStyle = g.strokeStyle = '#303030'; numberCut(g, lay, w);
    g.fillStyle = g.strokeStyle = '#9a9a9a'; numberFill(g, lay, w * 1.12); g.restore();
  },
  rim: function (c) { return { col: c.rim, rough: 0.1, metal: 1 }; },
  physical: function (c, q) {
    var hd = q.detail !== 'basic';
    return { envMapIntensity: 1.3, specularIntensity: 1, anisotropy: hd ? 0.75 : 0, clearcoat: 0 };
  },
  // The rounded edges all sample one point of the face image, so they have no texture direction to brush
  // along, and anisotropic light with no direction scatters into sparkles. There they take any direction
  // square to the surface, with the strength the map gives (none).
  shader: function (s) {
    s.fragmentShader = s.fragmentShader.replace('#include <lights_physical_fragment>', [
      '#include <lights_physical_fragment>',
      '#ifdef USE_ANISOTROPY',
      // Unbrushed spots (rims, chamfer, enamel) get a clean frame; brushed ones a frame squared to the surface.
      'vec3 mcT = material.anisotropyT - normal * dot( normal, material.anisotropyT );',
      'if ( material.anisotropy < 0.02 || dot( mcT, mcT ) < 1e-6 ) {',
      '  mcT = cross( normal, abs( normal.y ) < 0.9 ? vec3( 0.0, 1.0, 0.0 ) : vec3( 1.0, 0.0, 0.0 ) );',
      '  material.anisotropy = 0.0; material.alphaT = pow2( material.roughness );',
      '}',
      'mcT = normalize( mcT ); material.anisotropyT = mcT; material.anisotropyB = cross( normal, mcT );',
      '#endif'].join('\n'));
  },
  build: function (T, die, q) {
    if (q.detail !== 'basic') { var am = anisoMap(T, die.atl); die.mats.forEach(function (m) { m.anisotropyMap = am; }); }
    return { parts: [], tick: null, dispose: function () {} };
  },
  cover: function (c) { return isLight(c) ? 0.6 : 0; }
});
