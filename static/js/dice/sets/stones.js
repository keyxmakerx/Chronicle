// ==================== Polished stones ====================
// Solid stones and strange materials cut from a painted slab. The slab (tex/stone/) is wrapped through
// the die from three sides in the die's own space, so a vein that leaves one face carries on over the
// edge onto the next, and it is read at a few depths under the polish, so a translucent stone shows its
// veins sinking into it. The engine's crystal shader supplies the glassy skin.
import { hexA, isLight, mix, paintNumeral, registerSet, strokeW } from '../engine.js';

// scale: how much of the slab the die covers; seed: which part; steps, depth: how many layers are read
// and how far down; front, op: the cover of the first layer and of the deeper ones; sink: how much the
// deep ones darken; iri, iriMix: colour that turns with the angle; deep: how far the darks
// are pushed down; glow: molten cracks; alpha: under 1 lets the light through; whole: for things that must
// not be bent or blended into each other (skulls, feathers, wings).
function slab(o) {
  var f = function (x) { return (+x).toFixed(4); };
  return `
float sH( vec3 p ) { return fract( sin( dot( p, vec3( 127.1, 311.7, 74.7 ) ) ) * 43758.5453 ); }
vec3 sTri( vec3 q, vec3 n ) {
  vec3 w = pow( abs( n ), vec3( 6.0 ) ); w /= w.x + w.y + w.z;
  return texture2D( uCrTex, q.yz ).rgb * w.x + texture2D( uCrTex, q.zx + 0.37 ).rgb * w.y + texture2D( uCrTex, q.xy + 0.71 ).rgb * w.z;
}
float sN( vec3 p ) { vec3 i = floor( p ), f = fract( p ); f = f * f * ( 3.0 - 2.0 * f );
  return mix( mix( mix( sH( i ), sH( i + vec3( 1, 0, 0 ) ), f.x ), mix( sH( i + vec3( 0, 1, 0 ) ), sH( i + vec3( 1, 1, 0 ) ), f.x ), f.y ),
              mix( mix( sH( i + vec3( 0, 0, 1 ) ), sH( i + vec3( 1, 0, 1 ) ), f.x ), mix( sH( i + vec3( 0, 1, 1 ) ), sH( i + vec3( 1, 1, 1 ) ), f.x ), f.y ), f.z ); }
// One picture read once repeats like wallpaper, so it is read twice, turned and scaled differently,
// bent unevenly, and the two are blended in drifting patches.
vec3 sSlab( vec3 q, vec3 n ) {
  q += ( vec3( sN( q * 1.7 ), sN( q * 1.7 + 11.0 ), sN( q * 1.7 + 23.0 ) ) - 0.5 ) * ${f(o.whole ? 0.04 : 0.22)};
  vec3 r = mat3( 0.8, 0.36, -0.48, -0.6, 0.48, -0.64, 0.0, 0.8, 0.6 ) * q * 1.37 + 5.1;
  float m = smoothstep( ${o.whole ? '0.49, 0.51' : '0.3, 0.7'}, sN( q * 1.3 + 7.0 ) );
  return mix( sTri( q, n ), sTri( r, mat3( 0.8, 0.36, -0.48, -0.6, 0.48, -0.64, 0.0, 0.8, 0.6 ) * n ), m );
}
vec3 sHue( vec3 c, float a ) {
  // Turn the colour round the grey axis, for stones whose colour changes with the angle.
  vec3 k = vec3( 0.57735 ); float ca = cos( a );
  return c * ca + cross( k, c ) * sin( a ) + k * dot( k, c ) * ( 1.0 - ca );
}
vec4 crInner( vec3 p, vec3 dir, float len ) {
  vec3 n = normalize( p ), col = vec3( 0.0 ), first = vec3( 0.0 ); float a = 0.0;
  for ( int i = 0; i < ${o.steps}; i++ ) {
    float d = ${f(o.depth)} * uCrR * float( i ) / float( ${o.steps} );
    #ifdef CR_LITE
    if ( i > 0 ) break;
    #endif
    if ( d > len ) break;
    vec3 x = p + dir * d, c = sSlab( x / uCrR * ${f(o.scale)} + ${f(o.seed)}, normalize( x ) );
    if ( i == 0 ) first = c;
    float da = ( 1.0 - a ) * ( i == 0 ? ${f(o.front)} : ${f(o.op)} );
    col += da * c * ( 1.0 - ${f(o.sink)} * float( i ) / float( ${o.steps} ) ); a += da;
  }
  col /= max( a, 1e-3 );
  vec3 Dw = normalize( mat3( modelMatrix ) * dir ), Nw = normalize( mat3( modelMatrix ) * n );
  ${o.iri ? `col = mix( col, sHue( col, dot( Dw, Nw ) * ${f(o.iri)} + uCrTime * 0.05 ), ${f(o.iriMix || 0.85)} );` : ''}
  // The house look is grim: colour held back a little and the darks kept deep.
  float lum = dot( col, vec3( 0.2126, 0.7152, 0.0722 ) );
  col = pow( max( mix( vec3( lum ), col, ${f(o.sat || 0.8)} ), 0.0 ), vec3( ${f(o.deep || 1.1)} ) );
  float lit = 0.62 + 0.38 * max( dot( Nw, normalize( vec3( 0.3, 1.0, 0.25 ) ) ), 0.0 );
  col *= lit * ${f(o.light)};
  ${o.glow ? `float hot = smoothstep( 0.18, 0.5, first.r - first.b ) * smoothstep( 0.35, 0.8, first.r );
  col += first * hot * ( 0.65 + 0.35 * sin( uCrTime * 1.2 + sH( floor( p / uCrR * 3.0 ) ) * 6.0 ) ) * ${f(o.glow)};` : ''}
  return vec4( col, ${f(o.alpha || 1)} );
}`;
}

var STONES = [
  { key: 'marble', name: 'White marble', note: 'Carrara white with grey veins, black numbers', base: ['#f4f3f0', '#b9babd'], ink: '#14161c', burn: '#e0701a',
    look: { scale: 0.75, seed: 0.1, steps: 4, depth: 0.1, front: 0.8, op: 0.35, sink: 0.25, light: 1.0, deep: 2.1 } },
  { key: 'nero', name: 'Black and gold marble', note: 'Black stone crackled with gold, white numbers', base: ['#3a3026', '#0d0c0e'], ink: '#f4f1ea', burn: '#ffd27a',
    look: { scale: 0.5, seed: 0.3, steps: 3, depth: 0.05, front: 0.75, op: 0.5, sink: 0.4, light: 1.6 } },
  { key: 'malachite', name: 'Malachite', note: 'Rings of deep and bright green, white numbers', base: ['#2f9a6a', '#06301f'], ink: '#f2f7f2', burn: '#a8ffcf',
    look: { scale: 0.55, seed: 0.2, steps: 3, depth: 0.05, front: 0.8, op: 0.5, sink: 0.3, light: 1.05 } },
  { key: 'blackopal', name: 'Black opal', note: 'Flashes of colour that shift as it turns', base: ['#5a6a86', '#1c1a24'], ink: '#f6f6fa', burn: '#bfe6ff',
    look: { scale: 0.5, seed: 0.4, steps: 6, depth: 0.3, front: 0.35, op: 0.3, sink: 0.35, light: 1.1, iri: 1.3, iriMix: 0.55, sat: 0.85 }, tex: 'stone/opal' },
  { key: 'meteor', name: 'Meteorite iron', note: 'The crossed plates of a cut meteorite, amber numbers', base: ['#a4a6aa', '#4a4b50'], ink: '#ffb765', lip: 'rgba(12,11,12,.95)', burn: '#ffcf96',
    look: { scale: 0.42, seed: 0.0, steps: 1, depth: 0.0, front: 1.0, op: 1.0, sink: 0.0, light: 0.85 } },
  { key: 'lava', name: 'Lava rock', note: 'Black basalt with molten cracks that breathe', base: ['#c8481a', '#141112'], ink: '#f7f2ec', burn: '#ffb070',
    look: { scale: 0.5, seed: 0.6, steps: 1, depth: 0.0, front: 1.0, op: 1.0, sink: 0.0, light: 0.9, glow: 1.6 } },
  { key: 'abalone', name: 'Abalone shell', note: 'Sea-blue and rose shell, white numbers', base: ['#7fb6c0', '#3a3f78'], ink: '#ffffff', burn: '#ffc53a',
    look: { scale: 0.5, seed: 0.5, steps: 4, depth: 0.08, front: 0.6, op: 0.4, sink: 0.3, light: 1.05, iri: 0.9, iriMix: 0.4, sat: 0.72 } },
  { key: 'ice', name: 'Frozen breath', note: 'Glacier ice with frost deep inside, blue numbers', base: ['#dcebf4', '#8fb0c6'], ink: '#14284a', burn: '#1e6fe8',
    look: { scale: 0.55, seed: 0.7, steps: 6, depth: 0.45, front: 0.25, op: 0.22, sink: 0.2, light: 0.85, alpha: 0.5 } },
  { key: 'ossuary', name: 'Ossuary', note: 'Packed skulls and old bone, gold numbers', base: ['#a39680', '#2a241c'], ink: '#ffcf7a', burn: '#ffc53a',
    look: { scale: 0.62, seed: 0.2, steps: 1, depth: 0, front: 1, op: 1, sink: 0, light: 1.15, sat: 0.95, deep: 1.25, whole: true } },
  { key: 'feather', name: 'Raven feather', note: 'Black feathers with a blue and green sheen, white numbers', base: ['#4a5566', '#0f1218'], ink: '#f1f3f8', burn: '#ffc53a',
    look: { scale: 0.5, seed: 0.2, steps: 1, depth: 0, front: 1, op: 1, sink: 0, light: 1.5, sat: 1.25, iri: 0.8, iriMix: 0.35, whole: true } },
  { key: 'lapis', name: 'Lapis and gold', note: 'Deep blue stone flecked and veined with gold, gold numbers', base: ['#2a4fc0', '#0a1440'], ink: '#ffd98a', burn: '#ffc53a',
    look: { scale: 0.4, seed: 0.42, steps: 3, depth: 0.05, front: 0.8, op: 0.5, sink: 0.3, light: 1.2, sat: 0.95 } },
  { key: 'bloodstone', name: 'Bloodstone', note: 'Dark green stone spattered with red, pale numbers', base: ['#5a7060', '#14221a'], ink: '#f2ede4', burn: '#ffc53a',
    look: { scale: 0.5, seed: 0.45, steps: 3, depth: 0.05, front: 0.8, op: 0.5, sink: 0.3, light: 2.3, sat: 1.2 } },
  { key: 'copper', name: 'Drowned copper', note: 'Old copper eaten by green, copper numbers', base: ['#7fb0aa', '#2e2420'], ink: '#ffc98f', burn: '#ffc53a',
    look: { scale: 0.5, seed: 0.2, steps: 1, depth: 0, front: 1, op: 1, sink: 0, light: 1.2, sat: 1.1 } },
  { key: 'moth', name: 'Death\'s-head moth', note: 'Moth wings with a skull on the back, cream numbers', base: ['#a08a74', '#2a211c'], ink: '#fff1da', burn: '#ffc53a',
    look: { scale: 0.55, seed: 0.2, steps: 1, depth: 0, front: 1, op: 1, sink: 0, light: 1.2, whole: true, sat: 1.0 } }
];
STONES.forEach(function (c) {
  c.inner = slab(c.look); c.tex = c.tex || 'stone/' + c.key; c.tint = c.key === 'ice' ? '#e2eff8' : '#f4f6fa';
  c.base = { grad: c.base, rough: 0.02 }; c.inkBack = mix(c.ink, '#101218', 0.7);
});

// What every stone with a look inside shares: a crisp cut, a clear face whose alpha tells the shader
// where the ink is, and a number engraved and filled. Spellglass is built on it too.
function inkedStone() {
  function width(lay) { return strokeW(lay) * 1.12; }
  return {
    style: 'classic', bev: 0.05, see: 'crystal', dense: true, cut: { edge: 0.012, corner: 0 }, relief: 0.9,
    paint: function (g, lay, c) {
      var cv = lay.cv, w = width(lay);
      g.clearRect(0, 0, cv, cv); g.fillStyle = hexA(c.tint, 0.2); g.fillRect(0, 0, cv, cv);
      g.lineJoin = 'round';
      // Magic burns right behind the number, as bright as its ink: a soft smoke round the number holds it back.
      if (c.room === 'night') {
        g.save(); try { g.filter = 'blur(' + w * 1.1 + 'px)'; } catch (e) { /* filter missing: a hard-edged smoke */ }
        g.fillStyle = g.strokeStyle = 'rgba(8,8,10,.86)'; paintNumeral(g, lay, lay.style, w * 4.4); g.restore();
      }
      // The engraving's shadow side, wider where a busy stone would break up the number.
      g.fillStyle = g.strokeStyle = c.lip || 'rgba(8,8,10,.92)'; paintNumeral(g, lay, lay.style, w * (c.lip ? 2.1 : 1.32));
      g.fillStyle = g.strokeStyle = c.ink; paintNumeral(g, lay, lay.style, w);
    },
    // Matte ink: a gloss lets a softbox bleach half of a dark number.
    surface: function (g, lay) { g.fillStyle = g.strokeStyle = 'rgb(0,242,0)'; paintNumeral(g, lay, lay.style, width(lay)); },
    height: function (g, lay) {
      var w = width(lay);
      g.save(); try { g.filter = 'blur(' + Math.max(1, w * 0.12) + 'px)'; } catch (e) { /* filter missing: hard walls */ }
      g.fillStyle = g.strokeStyle = '#6a6a6a'; paintNumeral(g, lay, lay.style, w * 1.2); g.restore();
    },
    cover: function (c) { return isLight(c) ? 0.65 : 0.5; }
  };
}

registerSet(Object.assign(inkedStone(), {
  key: 'stones', name: 'Polished stones', show: 'enamel', colours: STONES, ior: 1.5, fire: false,
  note: 'Real slabs of marble, malachite, meteorite, lapis, old bone and more, cut and polished, the veins running deep.',
  rim: function (c) { return { col: hexA(c.tint, 0.2), rough: 0.02, metal: 0 }; }
}));
export { inkedStone, slab };
