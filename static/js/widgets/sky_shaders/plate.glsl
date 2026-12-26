/* A lap of photographed cloud (or fog, dust, smoke, ink, flame, aurora) laid along the pane and lit by the scene. The
   picture gives the shape and its own soft shading; the light, the hour's colour and the weather come from here. */
uniform sampler2D uTex;
uniform vec4 uPl;    /* laps per CSS px, offset (laps), the band's height and top (CSS px) */
uniform vec4 uPm;    /* key from, key to (to 0: the picture covers), strength, broken repeat: 1 swapped halves, 2 two curtains */
uniform vec4 uPt;    /* the layer's own colour and how much of it */
uniform vec3 uPt2;   /* its colour at the top of the band (curtains) */
uniform vec4 uPg;    /* its own light, adds rather than covers, how much haze, how much sun */
uniform vec4 uPw;    /* window: centre and half width (CSS px, 0 for none), soft top, soft bottom (shares of the band) */
uniform vec3 uNl, uNs;  /* a cloud's lit and shaded colours by night */
uniform float uBl;   /* out of focus: far dust has no crisp edge */
float pic(vec2 q){ return texture(uTex, q, uBl).r; }
/* So a wide sky passes its lap without showing one shape twice, broad stretches come from elsewhere in it. */
float dens(vec2 q){
  float g = pic(q);
  if (uPm.w > .5 && uPm.w < 1.5){
    float m = smoothstep(.42, .58, n2(vec2(q.x * .73 + .21, .37)));
    if (m > 0.0) g = mix(g, pic(vec2(q.x * 1.23 + .31, q.y)), m);
  }
  return g;
}
void main(){
  float h = (vP.y - uPl.w) / uPl.z;
  vec2 q = vec2(vP.x * uPl.x + uPl.y, h);
  if (h < 0.0 || h > 1.0) discard;
  /* The shapes themselves change slowly, not only slide; never past the picture's top or foot, whose last row would smear. */
  vec2 wq = vP / uP.y * .35;
  q += (vec2(n2(wq + uT * .0011), n2(wq + vec2(.4, .7) - uT * .0013)) - .5) * vec2(.006, .05) * smoothstep(0.0, .18, h) * (1.0 - smoothstep(.8, 1.0, h));
  float g = dens(q), a = uPm.y > 0.0 ? sat((g - uPm.x) / (uPm.y - uPm.x)) : 1.0;
  if (uPm.w > 1.5) g = a = a * (.25 + 1.5 * pic(vec2(q.x * 1.61 + uT * .0021 + .4, h * .9 + .06)));
  a = min(a, 1.0);
  a = mix(1.0 - (1.0 - a) * (1.0 - a), a * a * (3.0 - 2.0 * a), uPt.a);
  float edge = 4.0 * a * (1.0 - a), thin = uPm.y > 0.0 ? 1.0 - smoothstep(.5, 2.2, (g - uPm.x) / (uPm.y - uPm.x)) : 0.0;
  a *= uPm.z * smoothstep(0.0, max(uPw.z, 1e-3), h) * (1.0 - smoothstep(1.0 - max(uPw.w, 1e-3), 1.0, h));
  if (uPw.y > 0.0) a *= exp(-pow((vP.x - uPw.x) / uPw.y, 2.0) * 1.6);
  /* The blood moon is what the night is about: cloud thins to almost nothing before it. */
  if (uMoonD.w > 0.0){ vec2 bd = (vP - uMoonD.xy) / (uP.y * .24); a *= 1.0 - .97 * uMoonD.w * exp(-pow(dot(bd, bd), 2.0)); }
  if (a < .002) discard;
  float night = uSunDir.w, lowS = 1.0 - smoothstep(.05, .5, uSunDir.y);
  /* Which way a lump faces: its picture read once more, a little toward the sun. */
  vec2 to = (night > .5 ? uMoonD.xy : uSun.xy) - vP; float far = length(to); to /= max(far, 1.0);
  float d1 = textureLod(uTex, q + to * uP.y * .05 * vec2(uPl.x, 1.0 / uPl.z), 2.5).r;
  float face = sat(.5 + (g - d1) * 1.6);
  float near = exp(-far / (uP.y * 1.1));
  float sunK = uPg.w * (1.0 - uWx.y * .75);
  vec3 c = uSkyAmb * (.3 + .5 * g) + uSunHi * sunK * ((.03 + .6 * pow(g, 2.6)) * mix(mix(.5, 1.2, face), mix(.12, 1.7, face * face), lowS) + near * (edge * mix(.18, .35, lowS) + .08 * (1.0 - g)));
  /* A low sun reaches under the cloud and warms its base. */
  c += uSunHi * sunK * lowS * (1.0 - g) * .16;
  c = mix(c, vec3(luma(c)) * vec3(.96, .98, 1.02), smoothstep(.6, .95, uWx.x) * .6);
  vec3 cn = mix(uNs, uNl, .15 + .7 * g) * (.2 + .3 * g) + uMoonL * (g * g * mix(.7, 1.6, face) + near * uMoonD.z * (.8 * edge + 1.4 * g)) * 1.5;
  c = mix(c, cn, night);
  /* Under a blood moon cloud is black, and only its frayed edges near the moon catch the red. */
  if (uMoonD.w > 0.0) c = mix(c, vec3(.0035, .0028, .0034) + vec3(.42, .062, .048) * pow(g, 1.5) * (exp(-far * far / (uP.y * uP.y * .5)) + .16 * exp(-far / (uP.y * 1.2))), uMoonD.w);
  c *= 1.0 - uWx.y * mix(.62, .22, g);
  /* The layer's own colour: lit like the cloud, keeping its hue. */
  c = mix(c, mix(uPt.rgb, uPt2, sat(1.15 - h * 1.15)) * (.3 + 1.0 * g), uPt.a);
  /* A cloud's thin edge lets the sky behind it through, so it is never darker than the glow round the sun. */
  c = mix(c, max(c, skyAt(vP)), thin * (1.0 - smoothstep(.62, .75, uPt.a)));
  c = mix(c, hazeAt(vP.x), uPg.z * exp(-max(skyV(vP.y), 0.0) * 6.0));
  c += mix(uPt.rgb, uPt2, sat(1.15 - h * 1.15)) * uPg.x * g * g;
  if (uFlash.z > 0.0){
    vec2 f = (vP - uFlash.xy) / uP.y;
    c += vec3(.72, .78, 1.0) * uFlash.z * (exp(-dot(f, f) * 2.2) * .9 + exp(-dot(f, f) * .16) * .16) * g;
  }
  /* A long fire still lights only what is low over it. */
  if (uFire.z > 0.0){ vec2 f = (vP - uFire.xy) / vec2(uFire.w, min(uFire.w, uP.y * .55)); c += uFireC * uFire.z * exp(-dot(f, f)) * (.25 + g) * .5; }
  o = vec4(max(c, 0.0) * a, a * (1.0 - uPg.y));
}
