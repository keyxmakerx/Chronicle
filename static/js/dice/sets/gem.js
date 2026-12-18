// ==================== Cut gems ====================
// Solid gemstone, cut like a jewel: every edge and corner ground to a sharp facet round a flat table
// that carries the number. The stone is drawn by the engine's crystal shader, which follows light
// through the die, so the colour deepens where the stone is thick, the facets break the room into a
// mosaic of bright and dark, and the far side's numbers show through mirrored. The number is cut into
// the table and filled with ink, so it reads through the glass from any side. In Basic it falls back
// to tinted glass with the same faces.
import {
  hexA, mix, paintNumeral, registerSet, strokeW
} from '../engine.js';
// The settings that can hold these stones (claws, caps, pavé and the rest) register themselves.
import '../settings.js';

// tint: the stone's colour seen straight through the middle (longer paths go deeper);
// ink: the number's fill; inkBack: the ink seen from inside the stone; burn: the landed number's light;
// fluor: the stone's own glow in daylight (a ruby fluoresces red, which is why a good one looks lit).
var GEMS = [
  { key: 'peridot', name: 'Peridot', note: 'Bright olive green, black ink', tint: '#b4e04a', ink: '#141a08', burn: '#d8ff6a' },
  { key: 'amethyst', name: 'Amethyst', note: 'Deep violet, silver ink', tint: '#b07ae8', ink: '#f2ecff', inkBack: '#3a2a52', burn: '#d6b0ff' },
  { key: 'sapphire', name: 'Sapphire', note: 'Royal blue, white ink', tint: '#5f8ff0', ink: '#f4f8ff', inkBack: '#26324e', burn: '#8fc0ff' },
  { key: 'ruby', name: 'Ruby', note: 'Glowing pigeon-blood red, gold ink', tint: '#ff3a5c', fluor: 0.22, ink: '#ffd76a', inkBack: '#4a2410', burn: '#ff8a7a' },
  { key: 'citrine', name: 'Citrine', note: 'Warm honey gold, dark brown ink', tint: '#ffc94a', ink: '#2a1606', burn: '#ffe28a' },
  { key: 'emerald', name: 'Emerald', note: 'Rich green, gold ink', tint: '#3fcf86', ink: '#ffdd78', inkBack: '#3a2c0c', burn: '#7affbe' },
  { key: 'diamond', name: 'Diamond', note: 'Water-clear, black ink', tint: '#f4f7ff', ink: '#12141c', burn: '#cfe6ff' },
  { key: 'smoky', name: 'Smoky quartz', note: 'Smoked brown glass, white ink', tint: '#a8907a', ink: '#fbf6ee', inkBack: '#2e2620', burn: '#ffd9a8' }
];
GEMS.forEach(function (c) { c.base = { grad: [mix(c.tint, '#ffffff', 0.4), c.tint], rough: 0.02 }; });

// The face image: the body's alpha stays under 0.3, which the crystal shader reads as clear stone;
// the ink is opaque, which it reads as the number. Basic shows the same image as tinted glass.
function gemPaint(g, lay, c) {
  var cv = lay.cv, w = strokeW(lay) * 1.12;
  g.clearRect(0, 0, cv, cv);
  g.fillStyle = hexA(mix(c.tint, '#000000', 0.35), 0.26); g.fillRect(0, 0, cv, cv);
  g.lineJoin = 'round';
  // A thin dark lip round the ink, the shadow side of the engraving, so a pale ink reads on a pale stone.
  g.fillStyle = g.strokeStyle = 'rgba(8,8,10,.92)'; paintNumeral(g, lay, lay.style, w * 1.32);
  g.fillStyle = g.strokeStyle = c.ink; paintNumeral(g, lay, lay.style, w);
}

registerSet({
  key: 'gem', name: 'Cut gems', show: 'inscribe', style: 'classic', bev: 0.05, see: 'crystal', ior: 1.62,
  note: 'Solid gemstone with sharp cut facets. Light bends through the stone, and the numbers are engraved and inked.',
  // A brilliant cut: a narrow facet along every edge and a wider one at every corner.
  cut: { edge: 0.035, corner: 0.085 },
  colours: GEMS,
  paint: gemPaint,
  // Polished stone; the ink in the engraving is matte.
  surface: function (g, lay) {
    var w = strokeW(lay) * 1.12;
    g.fillStyle = g.strokeStyle = 'rgb(0,' + Math.round(0.5 * 255) + ',0)'; paintNumeral(g, lay, lay.style, w);
  },
  // The engraving: the number sits below the table, with soft walls that catch the light.
  height: function (g, lay) {
    var w = strokeW(lay) * 1.12;
    g.save(); try { g.filter = 'blur(' + Math.max(1, w * 0.12) + 'px)'; } catch (e) { /* filter missing: hard walls */ }
    g.fillStyle = g.strokeStyle = '#6a6a6a'; paintNumeral(g, lay, lay.style, w * 1.2); g.restore();
  },
  relief: 0.9,
  // Basic draws the stone as blended glass, which would leave it a dim, smoky film: thicker there.
  physical: function (c, q) { return q.detail === 'basic' ? { opacity: 2.4, envMapIntensity: 1.4 } : {}; },
  rim: function (c) { return { col: hexA(mix(c.tint, '#000000', 0.35), 0.26), rough: 0.02, metal: 0 }; },
  cover: function () { return 0.5; }
});
