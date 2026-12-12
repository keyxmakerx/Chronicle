// ==================== Dichroic glass ====================
// Clear glass with a thin metal film laid through it in sheets. Light passing through comes out one
// colour; light bouncing off comes back the other. So a face seen straight on shows one hue, and the
// same face tipped away from the eye turns to the second, which is how the die keeps changing colour as
// it rolls. The sheets are read from each point's place inside the die, so a band that leaves one face
// carries on across the edge. The number is solid ink on the surface with a dark keyline, so it reads
// over whatever shows through the glass.
import {
  hexA, mix, paintNumeral, registerSet, strokeW
} from '../engine.js';

// ---------- Colours ----------
// face: the colour seen straight through; edge: the colour it turns tipped away; alpha: how much of the
// page the glass hides; ink and keyline: the number.
var DICHROIC = [
  { key: 'teal', name: 'Teal and violet', note: 'Clear glass that turns from teal to violet, white numbers', face: '#14d6c4', edge: '#8a3cff',
    alpha: 0.3, ink: '#ffffff', keyline: 'rgba(8,10,28,.92)', burn: '#7affef', base: { grad: ['#9af5ec', '#3a1f8a'], rough: 0.04 } },
  { key: 'sunset', name: 'Gold and blue', note: 'Clear glass that turns from gold to deep blue, white numbers', face: '#ffb21e', edge: '#1f5cff',
    alpha: 0.3, ink: '#ffffff', keyline: 'rgba(16,10,4,.92)', burn: '#ffd36b', base: { grad: ['#ffe2a0', '#1a3a9a'], rough: 0.04 } },
  { key: 'rose', name: 'Rose and green', note: 'Clear glass that turns from rose to green, white numbers', face: '#ff3f8e', edge: '#2fe06a',
    alpha: 0.3, ink: '#ffffff', keyline: 'rgba(24,6,14,.92)', burn: '#ff9cc6', base: { grad: ['#ffb0d0', '#16703a'], rough: 0.04 } }
];

// ---------- The film ----------
var DC_GLSL = [
  'float dcH( vec3 p ) { return fract( sin( dot( p, vec3( 127.1, 311.7, 74.7 ) ) ) * 43758.5453 ); }',
  'float dcN( vec3 p ) { vec3 i = floor( p ), f = fract( p ); f = f * f * ( 3.0 - 2.0 * f );',
  '  return mix( mix( mix( dcH( i ), dcH( i + vec3( 1.0, 0.0, 0.0 ) ), f.x ), mix( dcH( i + vec3( 0.0, 1.0, 0.0 ) ), dcH( i + vec3( 1.0, 1.0, 0.0 ) ), f.x ), f.y ),',
  '    mix( mix( dcH( i + vec3( 0.0, 0.0, 1.0 ) ), dcH( i + vec3( 1.0, 0.0, 1.0 ) ), f.x ), mix( dcH( i + vec3( 0.0, 1.0, 1.0 ) ), dcH( i + vec3( 1.0, 1.0, 1.0 ) ), f.x ), f.y ), f.z ); }'
].join('\n');

function dichroicShader(s, c) {
  var m = this, col = function (h) { return m.emissive.clone().set(h); }, back = m.side === 1;
  s.uniforms.uDcA = { value: col(c.face) }; s.uniforms.uDcB = { value: col(c.edge) };
  s.uniforms.uDcAlpha = { value: c.alpha }; s.uniforms.uDcS = { value: m.userData.dcScale || 1 }; s.uniforms.uDcOff = { value: m.userData.dcOff || 0 };
  s.vertexShader = 'varying vec3 vDcP;\n' + s.vertexShader.replace('#include <begin_vertex>', '#include <begin_vertex>\n  vDcP = position;');
  s.fragmentShader = 'uniform vec3 uDcA, uDcB; uniform float uDcAlpha, uDcS, uDcOff; varying vec3 vDcP;\n' + DC_GLSL + '\n' +
    s.fragmentShader.replace('#include <lights_physical_fragment>', [
      // The face image marks the number as solid (alpha near 1): the film never runs over it.
      'float dcShow = 1.0 - smoothstep( 0.62, 0.9, sampledDiffuseColor.a );',
      'vec3 dcP = vDcP * uDcS + uDcOff;',
      // Sheets of film: thin bright layers stacked along one axis of the die, a little wavy, with clear
      // glass between them.
      'float dcW = dcN( vec3( dcP.x * 1.1, dcP.y * 5.0 + dcN( dcP * 1.6 ) * 2.2, dcP.z * 1.1 ) );',
      'float dcBand = smoothstep( 0.42, 0.62, dcW ) * ( 1.0 - smoothstep( 0.66, 0.9, dcW ) );',
      'float dcNv = clamp( dot( normal, normalize( vViewPosition ) ), 0.0, 1.0 );',
      // How far the face is tipped from the eye decides the hue; the sheets push it a little either way.
      'float dcT = clamp( pow( 1.0 - dcNv, 0.8 ) * 1.6 + ( dcW - 0.5 ) * 0.6, 0.0, 1.0 );',
      'vec3 dcHue = mix( uDcA, uDcB, smoothstep( 0.25, 0.75, dcT ) );',
      // The glass itself is a dark, saturated filter: on a pale page it tints, it never goes milky.
      'diffuseColor.rgb = mix( diffuseColor.rgb, dcHue * 0.16, dcShow );',
      'diffuseColor.a = mix( diffuseColor.a, uDcAlpha * ( 0.55 + 0.9 * dcT ) + 0.22 * dcBand, dcShow );',
      '#include <lights_physical_fragment>'].join('\n'))
    .replace('#include <opaque_fragment>', [
      // The film throws back the other colour: it glows a little on its own, strongest where the sheets
      // are thick, so the glass carries colour on a dark page as well as a light one.
      'vec3 dcBack = mix( uDcB, uDcA, smoothstep( 0.2, 0.8, dcT ) );',
      'float dcLift = ( 0.05 + 0.1 * dcT + 0.55 * dcBand ) * dcShow' + (back ? ' * 0.45' : '') + ';',
      'outgoingLight += mix( dcHue, dcBack, 0.3 * dcBand ) * dcLift;',
      'diffuseColor.a = clamp( diffuseColor.a + dcLift * 0.5, 0.0, 1.0 );',
      // Seen through the die, the far side numbers are mirrored: on the far copy they drop to a ghost.
      back ? 'diffuseColor.a = mix( diffuseColor.a, uDcAlpha * 0.9, 1.0 - dcShow );' : '',
      '#include <opaque_fragment>'].join('\n'));
}

registerSet({
  key: 'dichroic', name: 'Dichroic glass', note: 'Clear glass with a coloured film through it. Seen straight on it is one colour; tipped away it turns to another, so it shifts as it rolls.',
  show: 'inscribe', bev: 0.07, see: 'glass',
  colours: DICHROIC,
  paint: function (g, lay, c) {
    var cv = lay.cv, w = strokeW(lay) * 1.1;
    g.clearRect(0, 0, cv, cv);
    g.globalAlpha = c.alpha; g.fillStyle = mix(c.face, '#000000', 0.4); g.fillRect(0, 0, cv, cv); g.globalAlpha = 1;
    // A dark keyline, then the ink: the number reads on a light page and a dark one.
    g.lineJoin = 'round';
    g.fillStyle = g.strokeStyle = c.keyline; paintNumeral(g, lay, lay.style, w * 1.75);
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
  rim: function (c) { return { col: hexA(mix(c.edge, '#000000', 0.3), 0.5), rough: 0.03, metal: 0 }; },
  physical: function (c, q) {
    var hd = q.detail !== 'basic';
    return { clearcoat: hd ? 1 : 0, clearcoatRoughness: 0.03, envMapIntensity: 1.35, specularIntensity: 1,
      iridescence: hd ? 0.8 : 0, iridescenceIOR: 1.7, iridescenceThicknessRange: [260, 720] };
  },
  shader: dichroicShader,
  build: function (T, die) {
    var off = Math.random() * 30;
    die.mats.forEach(function (m) { m.userData.dcScale = 1.6 / die.size; m.userData.dcOff = off; });
    return { parts: [], tick: null, dispose: function () {} };
  },
  cover: function () { return 0.35; }
});
