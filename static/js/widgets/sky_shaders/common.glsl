#version 300 es
precision highp float;
precision highp int;
/* One painted layer: every pixel of a sky is computed here in floating point, and quantised to 8 bits only at the very
   end, through a triangular dither, so a gradient can never show steps. */
out vec4 fragColor;

#define PI 3.14159265
#define TAU 6.28318531

uniform vec2 uRes;      /* drawing size, device pixels */
uniform float uDpr;
uniform float uT;       /* animation clock, seconds; frozen under reduced motion */
uniform vec2 uSize;     /* CSS pixels */
uniform vec4 uView;     /* horizon y, zenith y, body scale, small-surface flag */
uniform vec4 uSun;      /* x, y, radius, altitude (degrees) */
uniform vec3 uSunCol;   /* linear colour of the disc */
uniform vec3 uStar;     /* the sun's kind: its colour at brightness 1 */
uniform vec4 uSunK;     /* visibility through weather, eclipse cover, corona, diamond ring */
uniform vec4 uSunS;     /* the sun's style: black, white rim, reserved, reserved */
uniform vec4 uMoon[4];  /* x, y, radius, turn */
uniform vec4 uMoonA[4]; /* rectangle in the atlas */
uniform vec4 uMoonK[4]; /* shown (0..1), lit fraction, blood, halo */
uniform vec3 uMoonC[4]; /* tint, linear */
uniform sampler2D uAtlas;
uniform sampler2D uFx;  /* the moon effects of the calendar's moon view, premultiplied */
uniform float uFxOn;
uniform vec4 uStars;    /* visibility, sidereal turn (degrees), galaxy, twinkle */
uniform vec4 uWx;       /* cloud cover, cloud darkness, fog, wind */
uniform vec4 uPrecip;   /* rain, snow, storm, reserved */
uniform vec4 uFlash;    /* x, y, strength, segments in the main channel (the rest are branches) */
uniform vec4 uBolt[40]; /* lightning, as segments x1 y1 x2 y2 */
uniform vec4 uBoltK;    /* segment count, strength, bbox x0, bbox x1 */
uniform vec4 uMet[8];   /* meteors: head x y, tail x y */
uniform vec4 uMetK[8];  /* colour rgb, strength (negative: a lingering train, no head) */
uniform vec4 uAurA[2];  /* aurora: strength, centre azimuth (radians from south), half span (radians), base height */
uniform vec4 uAurB[2];  /* night (1) or day (0), seed, reserved... */
uniform vec3 uAurC0[2]; /* colour at the lower edge, linear */
uniform vec3 uAurC1[2]; /* colour toward the top, linear */
uniform vec4 uComet[2]; /* head x y, tail angle, length */
uniform vec4 uCometK[2];/* strength, width, day factor (1 night, .25 full sun), reserved */
uniform vec3 uCometC[2];/* dust tail colour, linear */
uniform vec4 uCam;      /* the view: azimuth at its centre (radians from south), reserved... */
uniform vec4 uEv;       /* blood stain, red moon index, reserved, eclipse cover */
uniform vec3 uEvC;      /* the stain's colour, linear */
uniform vec4 uMoonE[4]; /* the world's shadow on a moon: centre offset x y, radius, darkness */
uniform vec4 uAirA[3];  /* air layers: strength, type, drift x, drift y */
uniform vec4 uAirB[3];  /* band bottom and top (sky height, 0 horizon, 1 zenith), centre x (0..1; negative: the whole width), half width */
uniform vec4 uAirD[3];  /* depth (0 sky, 1 valleys, 2 near), rainbow, glow, seed */
uniform vec3 uAirC[3];  /* colour, linear, already lit by the scene */
uniform vec4 uPrecipK;  /* rain tint strength, extra slant, heavy, hail */
uniform vec3 uPrecipC;  /* rain tint, linear */
uniform vec4 uSunT;     /* the sun's colour through smoke: rgb, strength */
uniform vec4 uFxLight;  /* light on the drawn layers: rgb, fog */
uniform vec3 uFxFog;    /* the fog's colour, linear, that fog turns the drawn layers toward */
uniform vec4 uGlowL;    /* a fire on the land lighting the cloud over it: x, y, strength, width (share of the sky's) */
uniform vec3 uGlowC;    /* its colour, linear */
uniform sampler2D uNear;/* particles near the viewer, premultiplied */
uniform float uNearOn;
uniform vec3 uInk;      /* the page's ink and paper, for the few drawn lines */
uniform vec3 uPaper;
uniform vec4 uGrade;    /* grain; dither off (only for the banding check's control); almanac; reserved */

/* ── The realistic sky (sky_real.js). uLook.x is 1 when sky_real.js is loaded and 0 otherwise, which leaves the procedural
   sky below untouched. Each picture has a ready flag: a part whose picture hasn't arrived draws procedurally. ── */
uniform vec4 uLook;
uniform vec4 uReady;    /* land, clouds, moon, Milky Way */
uniform vec4 uReady2;   /* rift, plume, fire and smoke */
uniform sampler2D uSkyLut, uLandTex, uLandM, uCloudTex, uMoonTex, uMilky, uFxTex;
/* The fx atlas: the rift and the plume each stand in a quarter of its blue channel, clamped there; flames and smoke
   fill red and green and repeat across. */
float fxRift(vec2 uv, vec2 gx, vec2 gy){ return textureGrad(uFxTex, vec2(clamp(uv.x, .004, .996) * .25, clamp(uv.y, 0.0, 1.0)), gx * .25, gy).b; }
float fxPlume(vec2 uv, vec2 gx, vec2 gy){ return textureGrad(uFxTex, vec2(.5 + clamp(uv.x, .004, .996) * .25, clamp(uv.y, 0.0, 1.0)), gx * .25, gy).b; }
uniform vec3 uSunL;     /* sunlight reaching the ground, exposed, per unit albedo */
uniform vec3 uSkyAmb;   /* the sky's light on a level surface, exposed */
uniform vec3 uMoonL;    /* moonlight, the brightest moon's colour */
uniform vec4 uSunDir;   /* sun azimuth from the view's centre (rad), altitude (rad), exposure, night (0..1) */
uniform vec4 uMoonD;    /* brightest moon: azimuth from the view's centre, altitude (rad), strength */
uniform vec3 uTintZ, uTintM, uTintH; /* the weather's colour as a ratio over a clear sky's, overhead, middle, horizon */
uniform vec4 uMoonP[4]; /* phase (0..1), the face's turn, blood (drawn procedurally), reserved */
uniform vec4 uLandA[4], uLandB[4]; /* each layer's two picture copies: u = x * .x + .y, v = y * .z + .w */
uniform vec4 uLandK[4]; /* channel, distance (km), town, wood */
uniform vec3 uLandAlb[4]; /* each layer's albedo by day */
uniform vec4 uLandO[4];   /* a layer placed once: copy A's and copy B's picture span in u (all 0: repeated) */
uniform vec4 uLandWl;     /* each layer's waterline (px), where still water mirrors it */
uniform vec4 uLand2;          /* x: land kind (0 mountains, 1 coast, 2 desert, 3 forest, 4 city, 5 swamp); y: seed; z: heat; w: lit windows */
vec3 gEmis = vec3(0);       /* fire's own light, added after the grade so the grade cannot turn it pink */
uniform vec4 uMagic;    /* rift, holy light, witchfire, firestorm strengths */
uniform vec4 uMagic2;   /* eruption, night, reserved, reserved */
uniform vec3 uMagicC0, uMagicC1, uMagicC2; /* rift, witchfire, fire colours, lit */
uniform vec4 uGradeR;   /* saturation, exposure, steel in the shade, reserved */
uniform vec4 uWxHue;    /* the weather's own colour (rgb, luminance 1) and how much of the picture's colour it takes */

bool lookOn(){ return uLook.x > .5; }
float pickC(vec4 t, float c){ return c < .5 ? t.r : c < 1.5 ? t.g : t.b; }
/* The panorama's projection, inverted: elevation (rad) from the sky height v, azimuth (rad) from the view's centre. */
/* The realistic sky stretches the low sky (a projection gamma of .55, not .8), so a far range stands a few degrees high,
   as real ranges do, and the bands of colour near the horizon show above it. uLook.y is 1/gamma; the procedural sky
   keeps 1.25. */
float projInv(){ return uLook.y > 0.0 ? uLook.y : 1.25; }
float elevOf(float v){ return 1.5707963 * pow(max(v, 0.0), projInv()); }
float azOf(float x){ return (x / uSize.x - .5) * 4.71238898; }
/* The sky-view table: radiance toward (az, e), exposed. */
vec3 skyLut(float az, float e){
  float d = abs(mod(az - uSunDir.x + PI, TAU) - PI);
  return texture(uSkyLut, vec2(d / PI, sqrt(clamp(e / 1.5707963, 0.0, 1.0)))).rgb * uSunDir.z;
}
float hg(float c, float g){ float g2 = g * g; return (1.0 - g2) / (4.0 * PI * pow(1.0 + g2 - 2.0 * g * c, 1.5)); }
vec3 dirOf(float az, float e){ return vec3(cos(e) * sin(az), sin(e), cos(e) * cos(az)); }
/* A filmic curve: highlights roll off the way film's do, so a bright sky never flattens into one white. */
vec3 aces(vec3 x){ return clamp((x * (2.51 * x + .03)) / (x * (2.43 * x + .59) + .14), 0.0, 1.0); }

/* ── Hashes and noise. Integer hashes, so a pattern is the same on every GPU and at every size. ── */
uint pcg(uint v){ uint s = v * 747796405u + 2891336453u; uint w = ((s >> ((s >> 28u) + 4u)) ^ s) * 277803737u; return (w >> 22u) ^ w; }
float hu(uint v){ return float(pcg(v)) * (1.0 / 4294967295.0); }
uvec2 cellU(vec2 p){ return uvec2(ivec2(floor(p)) + ivec2(1 << 20)); }
float h2(vec2 p){ uvec2 q = cellU(p); return hu(q.x * 1973u + pcg(q.y + 9277u)); }
vec2 h22(vec2 p){ uvec2 q = cellU(p); uint a = pcg(q.x * 1973u + pcg(q.y + 9277u)); uint b = pcg(a ^ 0x9e3779b9u); return vec2(float(a), float(b)) * (1.0 / 4294967295.0); }
float h1(float x){ return hu(uint(int(floor(x)) + (1 << 20)) * 2654435761u + 7u); }
/* Gradient noise with a quintic fade: smooth to the second derivative, so edges built from it never kink. */
float gn(vec2 p){
  vec2 i = floor(p), f = fract(p), u = f * f * f * (f * (f * 6.0 - 15.0) + 10.0);
  vec2 ga = h22(i) * 2.0 - 1.0, gb = h22(i + vec2(1, 0)) * 2.0 - 1.0, gc = h22(i + vec2(0, 1)) * 2.0 - 1.0, gd = h22(i + vec2(1, 1)) * 2.0 - 1.0;
  float a = dot(ga, f), b = dot(gb, f - vec2(1, 0)), c = dot(gc, f - vec2(0, 1)), d = dot(gd, f - vec2(1, 1));
  return mix(mix(a, b, u.x), mix(c, d, u.x), u.y);
}
const mat2 ROT = mat2(.8, -.6, .6, .8);
float fbm(vec2 p, int o){ float s = 0.0, a = .5; for (int i = 0; i < 7; i++){ if (i >= o) break; s += a * gn(p); p = ROT * p * 2.03 + vec2(13.7, 7.3); a *= .5; } return s; }
/* 1D value noise, quintic: the hills are sums of these, so a ridge is always a smooth curve. */
float n1(float x){ float i = floor(x), f = fract(x), u = f * f * f * (f * (f * 6.0 - 15.0) + 10.0); return mix(h1(i), h1(i + 1.0), u); }

/* ── Colour ── */
vec3 toLin(vec3 c){ return mix(c / 12.92, pow((c + .055) / 1.055, vec3(2.4)), step(.04045, c)); }
vec3 toSrgb(vec3 c){ c = max(c, 0.0); return mix(c * 12.92, 1.055 * pow(c, vec3(1.0 / 2.4)) - .055, step(.0031308, c)); }
float luma(vec3 c){ return dot(c, vec3(.2126, .7152, .0722)); }
/* A soft shoulder instead of clipping, so a bright glow rolls off rather than flattening into a disc of white. */
vec3 shoulder(vec3 c){ vec3 k = vec3(.82); vec3 o = c - k; return mix(c, k + (1.0 - k) * (1.0 - exp(-o / (1.0 - k))), step(k, c)); }
/* Final write: linear colour, alpha, and a triangular dither of one step, plus optional grain. */
vec4 finishS(vec3 s, float alpha, float grain);
vec4 finish(vec3 lin, float alpha, float grain){ return finishS(toSrgb(shoulder(lin)), alpha, grain); }
vec4 finishS(vec3 s, float alpha, float grain){
  vec2 fc = floor(gl_FragCoord.xy);
  float d = h2(fc) + h2(fc + vec2(71.0, 113.0)) - 1.0;
  if (uGrade.y < .5) s += d / 255.0;
  if (grain > 0.0){ float g = h2(fc * .5 + vec2(311.0, 57.0)) - .5; s += g * grain * (.3 + .7 * smoothstep(.02, .45, luma(s))); }
  return vec4(clamp(s, 0.0, 1.0) * alpha, alpha);
}

vec2 px(){ return vec2(gl_FragCoord.x, uRes.y - gl_FragCoord.y) / uDpr; }
float aa(){ return 1.0 / uDpr; }
float segDist(vec2 p, vec2 a, vec2 b, out float t){ vec2 pa = p - a, ba = b - a; t = clamp(dot(pa, ba) / max(dot(ba, ba), 1e-6), 0.0, 1.0); return length(pa - ba * t); }

/* ── Stars, in sky coordinates (longitude turning with the sky, elevation), so the same stars stand in the same places at
   every size. Each cell may hold one star anywhere in it, searched with its neighbours so no glow is cut at a cell edge
   and no grid shows. Magnitudes are steep: many faint, few bright. Small skies keep only the brighter ones. ── */
vec3 starLayer(vec2 sky, vec2 cellDeg, vec2 pxPer, float fill, float magPow, float rad, float seed, float cut, float horizonK){
  vec2 g = sky / cellDeg, I0 = floor(g);
  vec3 acc = vec3(0);
  float per = floor(360.0 / cellDeg.x + .5);
  for (int j = -1; j <= 1; j++) for (int i = -1; i <= 1; i++){
    vec2 cid = I0 + vec2(i, j), wid = vec2(mod(cid.x, per), cid.y);
    float h = h2(wid + seed);
    if (h > fill) continue;
    float mag = pow(h2(wid + seed + 17.0), magPow);
    if (mag < cut) continue;
    vec2 c = cid + h22(wid + seed + 29.0);
    vec2 d = (g - c) * cellDeg * pxPer;
    float r = rad * (.55 + .9 * mag), dd = dot(d, d);
    if (dd > 16.0 * r * r) continue;
    /* A point of light, not a disc: a core under a device pixel wide that keeps about the same total light, and a
       faint glint round the bright ones. Twinkling is uneven flicker, stronger low in the sky, with a little colour. */
    float lum = .08 + 1.6 * mag * mag;
    float rc = max(r * .55, .5 * aa()), psf = exp(-dd / (rc * rc)) * min((r * r) / (rc * rc), 2.2) + mag * mag * .025 * exp(-sqrt(dd) / (r * 1.4));
    float ph = h * 71.0, rate = 1.3 + 2.6 * h2(wid + seed + 5.0);
    float fl = n1(uT * rate + ph) - .5 + .5 * (n1(uT * rate * 2.7 + ph * 3.0) - .5);
    float tw = max(1.0 + uStars.w * (.25 + .45 * mag) * (.5 + 1.2 * horizonK) * fl * 1.6, .15);
    vec3 sci = 1.0 + uStars.w * horizonK * .35 * vec3(n1(uT * 5.0 + ph) - .5, n1(uT * 5.0 + ph + 7.0) - .5, n1(uT * 5.0 + ph + 13.0) - .5);
    vec3 tint = mix(vec3(.74, .82, 1.0), vec3(1.0, .88, .72), smoothstep(.55, 1.0, h2(wid + seed + 19.0))) * sci;
    acc += tint * lum * psf * tw;
  }
  return acc;
}
vec3 starField(vec2 sky, float pxDegX, float pxRow, float horizonK){
  /* pxPer: CSS pixels per degree of longitude, and per unit of elevation. */
  vec2 pxPer = vec2(pxDegX, pxRow);
  float area = clamp(pxDegX * pxRow / (3.9 * 118.0), .15, 1.5), cut = mix(.28, 0.0, smoothstep(.2, .9, area));
  return starLayer(sky, vec2(2.8, .095), pxPer, .72, 4.0, .62, 7.0, cut, horizonK)
       + starLayer(sky, vec2(9.5, .33), pxPer, .55, 1.8, .85, 41.0, cut * .5, horizonK);
}
/* The galaxy: a slanting band that turns with the stars, grainy with unresolved stars and cut by dark lanes of dust. */
float galaxyDy(vec2 sky){
  float lon = sky.x * PI / 180.0;
  float cy = .46 + .3 * sin(lon + 1.1) + .05 * sin(lon * 2.0 + .3);
  return (sky.y - cy) / (.13 + .05 * sin(lon * 1.5 + 2.0));
}
vec3 galaxy(vec2 sky, float pxRow){
  float v = sky.y, dy = galaxyDy(sky);
  float band = exp(-dy * dy * 1.6);
  if (band < .003) return vec3(0);
  vec2 q = vec2(sky.x / 9.0, v * 7.0);
  /* Sharp, fine dust lanes over clumped light, so the band reads as star clouds, not a wiped smear. */
  float cloud = .3 + 1.1 * pow(clamp(fbm(q * 2.2 + 9.0, 5) + .5, 0.0, 1.0), 2.2);
  float lanes = smoothstep(.015, .09, abs(fbm(q * 2.6 + 5.0, 5) + .06 * dy));
  float core = exp(-pow((mod(sky.x - 250.0, 360.0) - 180.0) / 60.0, 2.0));
  vec3 col = mix(vec3(.58, .66, .9), vec3(1.0, .86, .7), .35 + .45 * core);
  return col * band * cloud * mix(.12, 1.0, lanes) * (.55 + .8 * core);
}
/* The galaxy's own stars, too faint to see one by one but grainy together, densest where the band is. */
vec3 galaxyStars(vec2 sky, float pxDegX, float pxRow, float horizonK){
  float dy = galaxyDy(sky), band = exp(-dy * dy * 2.2);
  if (band < .02) return vec3(0);
  vec2 q = vec2(sky.x / 9.0, sky.y * 7.0);
  float lanes = smoothstep(.015, .09, abs(fbm(q * 2.6 + 5.0, 5) + .06 * dy));
  return starLayer(sky, vec2(.6, .021), vec2(pxDegX, pxRow), .7, 3.2, .38, 83.0, 0.0, horizonK) * band * (.15 + .85 * lanes) * .26;
}

/* ── Moons. Each is a sprite from the moon view's renderer, turned so its lit side faces the sun. It hides whatever is
   behind it (stars, the sun in an eclipse) and adds its light to the air in front of it. ── */
vec4 moonTex(int i, vec2 p){
  vec4 m = uMoon[i];
  vec2 d = p - m.xy;
  if (dot(d, d) > m.z * m.z * 1.08) return vec4(0);
  float c = cos(m.w), s = sin(m.w);
  d = vec2(c * d.x + s * d.y, -s * d.x + c * d.y);
  vec2 uv = clamp(d / (2.0 * m.z) + .5, 0.0, 1.0);
  vec4 A = uMoonA[i], t = texture(uAtlas, A.xy + uv * A.zw);
  return t.a > 0.0 ? vec4(toLin(t.rgb / t.a) * t.a, t.a) : vec4(0);
}
/* A moon from a picture of a face, lit as a ball: the phase gives the sun's direction (the sprite's frame has the lit
   side to +x while waxing), the lunar law keeps a full moon flat-bright to its rim as the real one is, the terminator
   is soft, the dark side keeps a trace of earthshine. Each moon turns its face by its own angle, so two moons never
   wear one face; its colour tints the grey. */
vec4 moonReal(int i, vec2 p){
  vec4 m = uMoon[i];
  vec2 d = (p - m.xy) / m.z;
  float r2 = dot(d, d);
  if (r2 > 1.1) return vec4(0);
  float c = cos(m.w), s = sin(m.w);
  d = vec2(c * d.x + s * d.y, -s * d.x + c * d.y);
  float a = 1.0 - smoothstep(1.0 - 1.1 / m.z, 1.0 + .35 / m.z, sqrt(r2));
  float z = sqrt(max(1.0 - r2, 0.0));
  vec3 n = vec3(d, z);
  float tr = uMoonP[i].y;
  vec2 fd = vec2(cos(tr) * d.x - sin(tr) * d.y, sin(tr) * d.x + cos(tr) * d.y);
  float g = .49 / (m.z * uDpr);
  vec4 tx = textureGrad(uMoonTex, fd * .49 + .5, vec2(g, 0.0), vec2(0.0, g));
  float alb = pow(tx.r, 2.2) * 1.6;
  float ph = uMoonP[i].x * TAU;
  vec3 L = vec3(sin(ph), 0.0, -cos(ph));
  float mu0 = dot(n, L), mu = max(z, .05);
  float ls = mu0 > 0.0 ? 2.0 * mu0 / (mu0 + mu) : 0.0;
  float term = smoothstep(-.03, .08, mu0);
  float I = alb * mix(ls, max(mu0, 0.0), .25) * term + alb * .01 * (1.0 - term);
  vec3 tint = mix(vec3(1.0), uMoonC[i] / max(luma(uMoonC[i]), 1e-3), .5);
  /* By day the sky's own light lies in front of the moon: it is pale and the blue shows through its dark seas. */
  float day = 1.0 - uSunDir.w, da = a * mix(1.0, .6, day);
  /* Near the horizon the moon is seen through a long path of air: Kasten-Young air mass over Rayleigh and haze. */
  float eD = max(degrees(elevOf(clamp((uView.x - m.y) / (uView.x - uView.y), 0.0, 1.0))), 0.0);
  float am = 1.0 / (sin(radians(eD)) + .50572 * pow(eD + 6.07995, -1.6364));
  vec3 Tm = exp(-(vec3(.046, .108, .265) + .06) * am);
  tint *= Tm / max(luma(exp(-(vec3(.046, .108, .265) + .06))), 1e-4);
  return vec4(tint * I * mix(.62, .5, day), da);
}
/* skyOnly: the air alone (no stars, sun or far lights); col: everything drawn so far. darkK: how much darker the unlit
   side reads than the air (1 by day, when it cannot be seen). */
vec3 moonsOver(vec3 col, vec3 skyOnly, vec2 p, float darkK, float bright, float haloK){
  for (int i = 0; i < 4; i++){
    vec4 K = uMoonK[i];
    if (K.x <= 0.0) continue;
    vec4 m = uMoon[i];
    float dist = length(p - m.xy);
    /* Halo: a soft light round the moon, as bright as the moon is lit; red on a blood moon. */
    if (haloK > 0.0){
      /* K.w grows in cloud and fog: the moon's light spreads into a wide soft glow as the disc fades. The wide glow
         runs on across the disc, so a veiled moon is a patch of light, never a hole in one. */
      float o = max(dist - m.z, 0.0) / m.z, spread = clamp(K.w - 1.0, 0.0, 3.0);
      vec3 tint = mix(uMoonC[i], vec3(.9, .16, .1), K.z);
      float near = dist > m.z * .96 ? .07 * exp(-o * 2.4) * K.x : 0.0;
      col += tint * haloK * (near + (.08 + .05 * spread) * exp(-o * .85 / (1.0 + spread * .3)) * (dist > m.z ? 1.0 : 1.0 - K.x * .9)) * (.15 + .85 * K.y) * min(K.w, 1.6);
    }
    bool real = lookOn() && uReady.z > .5 && uMoonP[i].z < .5;
    vec4 t = real ? moonReal(i, p) : moonTex(i, p);
    if (t.a <= 0.0) continue;
    /* The world's shadow on the moon in an eclipse: a soft penumbra, then the umbra, which is never black but the deep
       copper of sunlight bent through the world's air. */
    vec4 E = uMoonE[i];
    if (E.w > 0.0){
      float de = length(p - m.xy - E.xy), umb = 1.0 - smoothstep(E.z - m.z * .12, E.z + m.z * .12, de), pen = 1.0 - smoothstep(E.z, E.z * 1.7, de);
      t.rgb *= mix(vec3(1.0), vec3(.13, .055, .04), umb * E.w) * (1.0 - pen * .3 * E.w);
    }
    /* A ball, not a coin: softer seas, a lit face that dims and cools toward its edge, and a dark side that catches
       a faint glow of light thrown back from the world. */
    float rr = clamp(dist / m.z, 0.0, 1.0), mu = sqrt(1.0 - rr * rr);
    if (!real){
      t.rgb = pow(t.rgb / t.a, vec3(.72)) * t.a * .78 * (.3 + .7 * pow(mu, .5)) * mix(vec3(.9, .95, 1.06), vec3(1.04, 1.0, .95), mu);
      t.rgb += uMoonC[i] * t.a * mu * (1.0 - K.y) * .006 * (1.0 - K.z);
    }
    if (K.z > 0.0){
      /* A blood moon is a ball of blood, not a red moon. Its face is wet and slowly churning, dark where it
         pools and crimson where it is thin, with one glossy highlight and an edge that trembles like a held drop. */
      vec2 dd = (p - m.xy) / m.z;
      float ang = atan(dd.y, dd.x), edgeR = .975 + .02 * gn(vec2(ang * 2.5, uT * .35));
      vec2 fq = dd * 1.15 + vec2(0.0, uT * .03), wp = .8 * vec2(fbm(fq * 1.2 + 3.0, 3), fbm(fq * 1.2 + 7.0 - uT * .02, 3));
      float n = fbm(fq + wp, 3), nx = fbm(fq + wp + vec2(.06, 0.0), 3), ny = fbm(fq + wp + vec2(0.0, .06), 3);
      vec3 N = normalize(vec3(dd - vec2(nx - n, ny - n) * 6.0, mu + .05));
      vec3 Ld = normalize(vec3(-.35, -.45, .82));
      float dif = max(dot(N, Ld), 0.0), rf = max(dot(reflect(-Ld, N), vec3(0, 0, 1)), 0.0);
      float pool = smoothstep(-.06, .16, n);
      vec3 bl = mix(vec3(.38, .015, .028), vec3(.045, .001, .004), pool) * (.25 + .75 * dif);
      bl += vec3(1.0, .78, .78) * (pow(rf, 60.0) * 1.1 + pow(rf, 8.0) * .07) + vec3(.35, .01, .02) * pow(1.0 - mu, 3.0) * .5;
      float body = 1.0 - smoothstep(edgeR - .035, edgeR, rr);
      t = vec4(bl * body * K.z / .55, body) * min(t.a * 1.5, 1.0);
    }
    float lum = luma(t.rgb / max(t.a, 1e-3));
    /* A moon in front of the sun in an eclipse is the darkest thing in the sky: we stand in its shadow, so none of
       it is lit. Behind cloud the veil is in front of the disc, so the unlit side hides nothing the cloud glows with. */
    float cover = uSunK.y > 0.0 ? 1.0 - smoothstep(m.z * .3, m.z * 2.0, length(m.xy - uSun.xy)) : 0.0;
    float unlit = max(1.0 - smoothstep(.004, .05, lum), cover);
    float a = t.a * K.x, veil = clamp(1.0 - K.x, 0.0, 1.0);
    vec3 behind = mix(skyOnly, col, veil) * mix(1.0, mix(mix(darkK, 1.0, veil), .06, cover), unlit);
    col = mix(col, behind, a) + t.rgb * K.x * bright * (1.0 - cover);
  }
  return col;
}
/* The drawn layers (the moon effects, the owner's shapes, sigils) laid in right after the moons, and the particles near
   the viewer laid in after the land. The scene lights both: its light colours them and fog softens them. */
vec3 layerOver(vec3 col, sampler2D tex){
  vec4 t = texture(tex, vec2(gl_FragCoord.x / uRes.x, 1.0 - gl_FragCoord.y / uRes.y));
  if (t.a <= 0.0) return col;
  /* Fog hazes a shape toward its own colour and leaves it solid, so a shape crossing the sun still hides it. */
  vec3 lin = mix(toLin(t.rgb / t.a) * uFxLight.rgb, uFxFog, uFxLight.w * .45);
  return col * (1.0 - t.a) + lin * t.a;
}
vec3 fxOver(vec3 col){ return uFxOn < .5 ? col : layerOver(col, uFx); }
vec3 nearOver(vec3 col){ return uNearOn < .5 ? col : layerOver(col, uNear); }

/* ── The sun: a limb-darkened disc; in an eclipse, a black moon over it and a pearly corona round it. Smoke reddens
   it; a black sun is a dark disc with a thin ember rim that hides what is behind it. ── */
vec3 sunDisc(vec2 p, float bloom){
  vec2 d = p - uSun.xy; float r = uSun.z, dist = length(d);
  float disc = 1.0 - smoothstep(r - .7, r + .7, dist);
  float mu = sqrt(max(0.0, 1.0 - dist * dist / (r * r)));
  vec3 sc = uSunCol * mix(vec3(1.0), uSunT.rgb, uSunT.w);
  vec3 c = sc * disc * (.55 + .45 * mu) * uSunK.x * (1.0 - uSunK.w);
  float o = max(0.0, dist - r) / r;
  c += sc * uSunK.x * bloom * (.35 * exp(-o * 1.8) + .08 * exp(-o * .35)) * (1.0 - uSunK.y * .97) * (1.0 - uSunK.w * .9) * (1.0 - step(uSunK.w, 0.0) * .85);
  if (uSunK.w <= 0.0){
    /* A sun as a camera sees it: no rays, a disc too bright to hold its colour except at its rim, a tight
       glare that whitens the sky round it, and near the horizon a deep orange disc you can look at, squashed a little
       by the air it shines through. */
    float low = 1.0 - smoothstep(1.0, 22.0, uSun.w), clear = uSunK.x * (1.0 - uSunK.y);
    vec2 dq = d * vec2(1.0, 1.0 + .18 * low);
    float dq2 = length(dq), dsc = 1.0 - smoothstep(r - .7, r + .7, dq2), mq = sqrt(max(0.0, 1.0 - dq2 * dq2 / (r * r)));
    vec3 lowC = vec3(1.0, .4, .1), hot = vec3(1.0, .97, .9);
    vec3 face = mix(hot * (1.5 + .5 * mq), mix(lowC * .9, vec3(1.0, .62, .3) * 1.15, mq), low) * mix(vec3(1.0, .82, .6), vec3(1.0), pow(mq, .4));
    vec3 fs = face * uStar;
    fs = mix(fs, fs / max(1.0, max(fs.r, max(fs.g, fs.b))), clamp(length(uStar - vec3(1.0)), 0.0, 1.0));
    c = fs * dsc * clear;
    float oq = max(0.0, dq2 - r) / r;
    vec3 gc = mix(hot, vec3(1.0, .55, .25), low) * uStar;
    c += gc * clear * (mix(.38, .25, low) * exp(-oq * 7.0) + mix(.13, .1, low) * exp(-oq * 1.3) + mix(.04, .06, low) * exp(-oq * .3)) * (1.0 - .5 * uWx.x);
    if (uSunS.y > 0.0){
      /* A white-rimmed sun: a face that warms toward amber inside, and a hard rim of white brighter than the disc, with a
         tight white glow outside it. The rim stays thin at every size: its width is a share of the disc, never under a pixel. */
      float rw = max(r * .07, aa() * .9), rim = exp(-pow((dq2 - r * .97) / rw, 2.0));
      vec3 amber = mix(vec3(1.0, .42, .1), vec3(1.0, .7, .32), mq) * uStar * (.55 + .3 * mq) * clear;
      c = mix(c, amber * dsc + c * (1.0 - dsc) * .55, uSunS.y);
      c += vec3(1.0) * clear * uSunS.y * (2.6 * rim + .5 * exp(-max(dq2 - r, 0.0) / max(r * .22, 1.0)) * step(r, dq2));
    }
  }
  if (uSunK.w > 0.0) c += vec3(.95, .22, .12) * uSunK.w * uSunK.x * exp(-abs(dist - r) / max(r * .05, .5)) * .7;
  /* In an eclipse what is left of the disc burns: a ring or a bite of fire against the dimmed sky. */
  if (uSunK.y > 0.0) c += vec3(1.0, .52, .18) * disc * uSunK.x * min(uSunK.y * 1.6, 1.0) * .9;
  return c;
}
/* Under a white-rimmed sun's amber face the glare is held back, or the face would add onto white and read as white. */
float sunFace(vec2 p){ return uSunS.y <= 0.0 || uSunK.w > 0.0 ? 0.0 : (1.0 - smoothstep(uSun.z * .9, uSun.z, length(p - uSun.xy))) * uSunS.y * uSunK.x * (1.0 - uSunK.y); }
float sunVoid(vec2 p){ return uSunK.w <= 0.0 ? 0.0 : (1.0 - smoothstep(uSun.z - .7, uSun.z + .7, length(p - uSun.xy))) * uSunK.w * uSunK.x; }
vec3 corona(vec2 p){
  if (uSunK.z <= 0.0) return vec3(0);
  vec2 d = p - uSun.xy; float r = uSun.z, dist = length(d), o = max(0.0, dist - r) / r;
  float ang = atan(d.y, d.x);
  float streak = .55 + .45 * gn(vec2(ang * 3.0, 1.7)) + .35 * gn(vec2(ang * 9.0, 4.1 + uT * .02));
  float cor = exp(-o * 1.35) * streak + .25 * exp(-o * .45);
  vec3 c = vec3(.92, .95, 1.0) * cor * .9;
  /* Chromosphere: a thin red rim, only at totality. */
  c += vec3(1.0, .25, .3) * exp(-abs(dist - r * 1.02) * 3.0 / max(r * .06, .6)) * .5 * smoothstep(.97, 1.0, uSunK.y);
  return c * uSunK.z;
}

/* ── Weather ── */
/* Rain: three depths. Far streaks are thin, short and dim; near ones longer and brighter. Each column carries drops
   at its own pace, slanted by the wind. */
float rainLayer(vec2 p, float cell, float speed, float len, float wid, float slant, float seed, float dens){
  vec2 q = p; q.x += q.y * slant;
  float col = floor(q.x / cell);
  float hc = h1(col * 1.37 + seed);
  if (hc > dens) return 0.0;
  float x0 = (col + .2 + .6 * h1(col + seed * 3.1)) * cell;
  float dx = abs(q.x - x0);
  /* Realistic sky: a drop blurred by its own motion, a soft streak, longer and fainter. */
  bool lk = lookOn();
  float w = lk ? exp(-dx * dx / (wid * wid * .5 + .3)) * .45 : 1.0 - smoothstep(wid * .5, wid * .5 + aa() * 1.2, dx);
  if (w <= .01) return 0.0;
  if (lk) len *= 1.7;
  float per = len * (3.0 + 4.0 * h1(col * 2.1 + seed));
  float y = q.y - uT * speed - hc * 977.0;
  float ph = mod(y, per) / len;
  return w * step(ph, 1.0) * smoothstep(0.0, 1.0, ph) * (.6 + .4 * h1(floor(y / per) + col));
}
float rain(vec2 p, float k, float scale){
  if (k <= 0.0) return 0.0;
  float s = scale;
  /* Thin and faint: rain is seen as a texture over the scene, not as marks drawn on it. */
  float sl = uPrecipK.y;
  float r = rainLayer(p, 6.0 * s, 330.0 * s, 10.0 * s, .5, -.12 - .1 * uWx.w - sl, 1.0, .55) * .16
          + rainLayer(p, 11.0 * s, 470.0 * s, 18.0 * s, .7, -.14 - .12 * uWx.w - sl, 7.0, .42) * .24
          + rainLayer(p, 21.0 * s, 700.0 * s, 30.0 * s, 1.0, -.16 - .15 * uWx.w - sl, 13.0, .3) * .32;
  /* A downpour adds a dense near sheet of long drops. */
  if (uPrecipK.z > 0.0) r += rainLayer(p, 4.0 * s, 820.0 * s, 42.0 * s, .8, -.2 - .2 * uWx.w - sl, 19.0, .5) * .22 * uPrecipK.z;
  return r * min(k, 1.3);
}
/* Snow: flakes on a moving grid, each swaying on its own; near flakes large and soft, far ones tiny. */
float snowLayer(vec2 p, float cell, float speed, float size, float seed, float dens){
  vec2 q = p;
  q.y -= uT * speed;
  float colid = floor(q.x / cell);
  q.x += sin(uT * (.6 + .5 * h1(colid + seed)) + h1(colid * 3.3 + seed) * 6.28) * cell * .28 + uT * uWx.w * 6.0;
  vec2 id = floor(q / cell), f = fract(q / cell);
  float h = h2(id + seed);
  if (h > dens) return 0.0;
  vec2 c = .25 + .5 * h22(id + seed * 1.7);
  float r = size * (.55 + .45 * h2(id + seed + 3.0));
  /* Realistic sky: a flake drawn out a little by its fall and soft at its edge, the nearest the softest; far flakes
     are faint, so a snowfall reads as depth rather than as static. */
  if (lookOn()){ float d2 = length((f - c) * cell * vec2(1.0, .62)); return (1.0 - smoothstep(r * .1, r * (.8 + .45 * size) + aa(), d2)) * (.1 + .26 * size * size); }
  float d = length((f - c) * cell);
  return 1.0 - smoothstep(r * .45, r + aa() * .8, d);
}
float snow(vec2 p, float k, float scale){
  if (k <= 0.0) return 0.0;
  float s = scale;
  return (snowLayer(p, 8.0 * s, 15.0 * s, .6, 3.0, .32) * .45 + snowLayer(p, 15.0 * s, 25.0 * s, 1.0, 9.0, .3) * .7
        + snowLayer(p, 30.0 * s, 40.0 * s, 1.9, 17.0, .2) * .85) * k;
}
/* Hail: hard white pellets falling fast and nearly straight, a few near ones large. */
float hail(vec2 p, float k, float scale){
  if (k <= 0.0) return 0.0;
  float s = scale;
  vec2 q = vec2(p.x + p.y * .06, p.y);
  return (snowLayer(q, 13.0 * s, 260.0 * s, .8, 23.0, .34) * .55 + snowLayer(q, 24.0 * s, 380.0 * s, 1.5, 29.0, .24) * .8) * min(k, 1.3);
}
/* Lightning: the bolt (segments laid out by the script) with a hot core and a wide glow. */
vec3 bolt(vec2 p){
  if (uBoltK.y <= 0.0 || p.x < uBoltK.z || p.x > uBoltK.w) return vec3(0);
  float dmin = 1e5, t, wmin = 1.0, nMain = uFlash.w;
  for (int i = 0; i < 40; i++){
    if (float(i) >= uBoltK.x) break;
    vec4 s = uBolt[i];
    float d = segDist(p, s.xy, s.zw, t);
    /* Forks thin and dim the farther down the list they were laid (the script lays the main channel first). */
    float wgt = float(i) < nMain ? 1.0 : mix(.5, .2, (float(i) - nMain) / max(uBoltK.x - nMain, 1.0));
    if (d / wgt < dmin / wmin){ dmin = d; wmin = wgt; }
  }
  /* A white channel thinner than a pixel at its edges, a hot blue-white sheath, and a wide violet glow in the air. The
     glow is sized to the sky, so a small sky's bolt lights no more of it than a large one's does. */
  float c2 = (1.0 - smoothstep(.3 * wmin, .3 * wmin + 1.1, dmin)) * wmin;
  float sheath = exp(-dmin / max(uSize.y * .006 * wmin, .6)) * wmin;
  float air = exp(-dmin / (uSize.y * .05)) * wmin + exp(-dmin / (uSize.y * .16)) * .25;
  return (vec3(1.0, .99, 1.0) * c2 * 4.0 + vec3(.72, .8, 1.0) * sheath * 1.1 + vec3(.55, .5, 1.0) * air * .22) * uBoltK.y;
}

/* ── Sky events ── */
/* Meteors: a hot head and a train that cools behind it, travelling straight away from the radiant. */
vec3 meteors(vec2 p){
  vec3 acc = vec3(0);
  for (int i = 0; i < 8; i++){
    vec4 k = uMetK[i];
    if (k.w == 0.0) continue;
    vec4 m = uMet[i]; float t;
    float d = segDist(p, m.zw, m.xy, t);
    if (k.w < 0.0){
      /* A train where a meteor burned: soft, faint, widening as it fades, thinning out at both ends. */
      float s = -k.w, w = .5 + 3.0 * max(.3 - s, 0.0);
      float tr = exp(-d * d / (w * w + .35)) * smoothstep(0.0, .3, t) * smoothstep(1.0, .75, t);
      acc += mix(vec3(.72, .92, .86), k.rgb, .35) * tr * s;
      continue;
    }
    float w = .45 + .6 * t;
    float line = (1.0 - smoothstep(w, w + 1.0, d)) * pow(t, 1.6);
    float glow = exp(-d / (2.0 + 2.0 * t)) * .25 * t * t;
    float head = exp(-dot(p - m.xy, p - m.xy) / 3.0);
    acc += mix(vec3(1.0, .95, .88), k.rgb, .6 + .4 * (1.0 - t)) * (line * 1.2 + glow + head * .9) * k.w;
  }
  return acc;
}
/* A comet: a small bright head, a broad curved dust tail in its own colour and a thin blue ion tail, both pointing away
   from the sun. By day (K.z falls to a quarter) it is a pale streak: its colours wash toward white. */
vec3 comet(int i, vec2 p, float scale){
  vec4 C = uComet[i], K = uCometK[i];
  if (K.x <= 0.0) return vec3(0);
  vec2 d = p - C.xy;
  vec2 ax = vec2(cos(C.z), sin(C.z)), nx = vec2(-ax.y, ax.x);
  float s = dot(d, ax), t = dot(d, nx), L = C.w, sw = scale * K.y, pale = clamp((1.0 - K.z) / .75, 0.0, 1.0);
  vec3 dustC = mix(uCometC[i], vec3(luma(uCometC[i])) * 1.08, pale * .8), ionC = mix(vec3(.55, .75, 1.0), vec3(.82, .86, .92), pale);
  float head = exp(-dot(d, d) / (2.2 * sw * sw)) * 2.2 + exp(-length(d) / (5.0 * sw)) * .5;
  vec3 c = mix(vec3(.86, .95, 1.0), dustC, .3) * head;
  if (s > 0.0){
    float u = s / L;
    /* The dust tail curves a little and widens as it goes. */
    float tb = t - u * u * L * .16, w = (1.5 + u * L * .2) * sw;
    float dust = exp(-tb * tb / (w * w)) * exp(-u * 2.6) * smoothstep(0.0, .04, u);
    float ion = exp(-t * t / (.9 * sw * sw + u * u * 2.0)) * exp(-u * 1.7) * (.7 + .3 * gn(vec2(u * 9.0 - uT * .15, 3.0)));
    c += dustC * dust * .9 + ionC * ion * .55;
  }
  return c * K.x;
}
/* Aurora: curtains of light. Each hangs from a lower edge that folds slowly across the sky; the edge is sharp and
   brightest, and the light runs up from it in rays that fade from the lower colour to the upper one. The rays shimmer
   sideways and bright patches drift along the curtain. A display stands round its own compass point and spans as much
   of the sky as it is wide, so the same curtains are seen whichever way the view faces. By night it is light added to
   the sky (rgb); by day it is a pale, grey ribbon (a: how much of the sky it veils). */
vec4 aurora(int i, vec2 p, vec2 sky, out vec3 pale){
  pale = vec3(0);
  vec4 A = uAurA[i];
  if (A.x <= 0.0) return vec4(0);
  vec4 B = uAurB[i];
  float v = sky.y, x = p.x / uSize.x;
  float az = (x - .5) * 4.71238898 + uCam.x, da = mod(az - A.y + PI, TAU) - PI;
  float ends = 1.0 - smoothstep(A.z * .55, A.z, abs(da));
  if (ends <= 0.0) return vec4(0);
  float xs = da / 4.71238898;
  vec3 acc = vec3(0);
  float isum = 0.0;
  for (int k = 0; k < 3; k++){
    float fk = float(k), sd = fk + B.y * 3.7;
    float fold = .065 * sin(xs * 5.3 + uT * .06 + sd * 1.7) + .035 * sin(xs * 11.7 - uT * .09 + sd * 3.1) + .025 * gn(vec2(xs * 7.0 + uT * .018, sd * 9.0));
    float base = A.w + fk * .11 + fold;
    float above = v - base;
    if (above < -.1) continue;
    float edge = smoothstep(-.014, .004, above), under = (1.0 - edge) * exp(min(above, 0.0) / .03) * .14;
    float ht = .16 + .13 * (.5 + .5 * gn(vec2(xs * 8.0 - uT * .04, sd * 4.0 + 1.0)));
    float up = exp(-max(above, 0.0) / (ht * .45));
    float r1 = gn(vec2(xs * 150.0 + uT * .3 * (1.0 + fk * .3), sd * 2.0 + .5)), r2 = gn(vec2(xs * 46.0 - uT * .1, sd * 5.0 + 2.0));
    /* The realistic sky blurs the fine rays, as a camera's exposure does, so the curtain reads as light, not a barcode. */
    float rays = uLook.x > .5 ? clamp(.6 + .6 * r1 + .55 * r2, 0.0, 1.6) : clamp(.55 + 1.0 * r1 + .55 * r2, 0.0, 1.7);
    float pch = smoothstep(-.35, .45, gn(vec2(xs * 3.1 + uT * .012, sd * 7.0 + 3.0)) + .12);
    float I = (edge * up * rays + under * (.5 + .3 * rays)) * pch * ends * (1.0 - fk * .28);
    vec3 c = mix(uAurC0[i], uAurC1[i], smoothstep(.06, .3, above));
    c = mix(mix(uAurC1[i], vec3(.85, .3, .75), .5), c, smoothstep(-.006, .012, above));
    acc += c * I;
    isum += I;
  }
  /* By night its own light, added to the dark. By day a pale, washed-out ribbon laid over the blue at about a fifth of
     its strength: its colour most of the way to white. */
  pale = mix(acc / max(isum, 1e-4), vec3(1.0), .62);
  return vec4(acc * A.x * .5 * B.x, (1.0 - exp(-isum * A.x * 14.0)) * (1.0 - B.x) * .3);
}
/* ── Air: veils, fog banks, haze, streaks, shafts of light, the void's pull, smoke. Each is a soft field in the air, lit
   on the page (its colour arrives lit), in a band of the sky's height and, for an owner's veil, round its compass
   point. It returns its colour and how much it covers. ── */
vec4 airLayer(int i, vec2 p, float v){
  vec4 A = uAirA[i], B = uAirB[i], D = uAirD[i];
  float H = uSize.y, x = p.x / uSize.x, ty = A.y, t = uT;
  float band = smoothstep(B.x - .12, B.x + .1, v) * (1.0 - smoothstep(B.y - .12, B.y + .08, v));
  if (B.z >= 0.0) band *= 1.0 - smoothstep(B.w * .5, B.w, abs(x - B.z));
  if (band <= 0.0) return vec4(0);
  float a = 0.0;
  vec3 c = uAirC[i];
  if (ty < .5){
    /* Veils: soft hanging folds drifting sideways and slowly down. */
    float f = .5 + .5 * sin(x * 17.0 + 2.8 * fbm(vec2(x * 2.6 + t * A.z, v * 1.4 + t * A.w), 3) + D.w);
    a = smoothstep(.2, .95, f) * (.5 + .5 * fbm(vec2(x * 5.0 - t * A.z * .7, v * 3.0 + t * A.w * 1.4 + D.w), 3));
  } else if (ty < 1.5){
    /* Clumps of glowing fog; a rainbow one turns its hue slowly across the sky. */
    float d = fbm(p / H * vec2(1.3, 2.4) + vec2(-t * A.z * 8.0, t * A.w * 8.0) + D.w, 4);
    a = smoothstep(-.12, .42, d + .08);
    if (D.y > .5){ vec3 rb = .5 + .5 * cos(TAU * (fract(x * .7 + t * .02 + d * .5) + vec3(0.0, .33, .67))); c = mix(c, rb * luma(c) * 2.2, .7); }
  } else if (ty < 2.5){
    /* Heat haze: a warm band low in the sky that shimmers. */
    float z = exp(-pow((v - .05) / .22, 2.0)) + .3 * (1.0 - smoothstep(0.0, .6, v));
    a = z * (.82 + .18 * gn(vec2(x * 70.0, v * 18.0 - t * 1.1)));
  } else if (ty < 3.5){
    /* Gusts: thin streaks racing sideways. */
    float s = fbm(vec2(x * 1.4 - t * A.z * 2.6, v * 15.0 + D.w), 3);
    a = smoothstep(.22, .62, s) * smoothstep(-.1, .5, fbm(vec2(x * 5.0 - t * A.z * 4.0, v * 44.0), 2) + .25) * .5;
  } else if (ty < 4.5){
    /* Sand: a dense streaked haze driven along the ground. */
    a = (.5 + .5 * fbm(vec2(x * 3.2 - t * A.z * 3.6, v * 11.0 + D.w), 4)) * (1.0 - smoothstep(-.1, B.y, v));
  } else if (ty < 5.5){
    /* Shafts of light from the sun, or from above when it is down. */
    vec2 src = uSun.w > -3.0 ? uSun.xy : vec2(uSize.x * .5, -H * .7);
    vec2 d = p - src;
    float ang = atan(d.x, d.y), dist = length(d);
    float r = pow(.5 + .5 * sin(ang * 24.0 + 2.2 * fbm(vec2(ang * 2.5, t * .04), 2)), 3.0);
    /* The realistic sky's shafts are uneven, as light through dust and broken cloud is: a few broad, a few faint,
       none ruled; the noise runs round a circle so there is no seam above the source. */
    if (uLook.x > .5){
      vec2 dir = d / max(dist, 1e-3);
      float sh = fbm(dir * 2.6 + vec2(t * .012, 7.0), 3), fine = fbm(dir * 7.0 + vec2(3.0, t * .02), 2);
      r = smoothstep(-.14, .24, sh) * (.65 + .7 * fine);
    }
    a = r * exp(-dist / (H * 1.7)) * smoothstep(0.0, H * .12, dist) * .7;
  } else if (ty < 6.5){
    /* The void: the sky pulled toward the black sun in slow dark wisps. */
    vec2 d = p - uSun.xy;
    float dist = length(d) + 1.0, ang = atan(d.y, d.x), lr = log(dist);
    float s = fbm(vec2(ang * 2.4 + lr * 1.8 + t * .06, lr * 2.2 + t * .12), 3);
    a = smoothstep(.02, .5, s) * exp(-dist / (H * 1.4)) * .9 + .3 * exp(-dist / (H * 2.4));
  } else if (ty < 7.5){
    /* Smoke rising in columns from behind the hills, leaning with the wind. */
    float acc = 0.0;
    for (int k = 0; k < 3; k++){
      float fk = float(k), hgt = clamp(v * 1.3 + .05, 0.0, 1.2), cx = .18 + .31 * fk + .05 * sin(t * .03 + fk * 2.0) + hgt * .1 * (1.0 + uWx.w);
      float w = .025 + .13 * hgt, dx = (x - cx) / w;
      acc += exp(-dx * dx) * (.55 + .45 * fbm(vec2(x * 7.0 + fk * 3.0, v * 3.4 - t * A.w * 12.0 + fk * 5.0), 3)) * (1.0 - smoothstep(.55, 1.15, v));
    }
    a = min(acc, 1.0);
  } else {
    /* Pouches: round sacs hanging under a storm deck. Toward the deck's far edge the rows shrink and flatten; each row
       slides by its own amount and every sac takes its own size, place and depth, some cells hold none and some two, so
       no grid shows. A low sun lights their undersides in its own colour, most on the side where it stands. */
    float v1 = B.x + .1, q = clamp((v - v1) / (1.1 - v1), -.15, 1.0), s = .3 + .7 * q;
    vec2 g = vec2((p.x - uSize.x * .5) / (H * .2 * (.55 + .45 * s)) + t * A.z * 20.0, log(s) * (1.1 - v1) / .14);
    /* The sacs melt into one another (a soft maximum), so the deck reads as one surface bulging down, not as discs;
       their shading is weighted the same way, so it flows across the seams. Five cells across are searched, as a sac
       can reach past its neighbour's cell. */
    float best = -1.0, nyS = 0.0, toneS = 0.0, sum = 0.0;
    for (int j = -1; j <= 1; j++){
      float row = floor(g.y) + float(j), off = h1(row * 7.0 + 3.0);
      for (int i = -2; i <= 2; i++){
        vec2 id = vec2(floor(g.x - off) + float(i), row);
        float e = h2(id + 19.0);
        if (e < .1) continue;
        float big = .7 + .6 * smoothstep(-.3, .3, gn(id * .27 + 4.0));
        for (int k = 0; k < 2; k++){
          if (k == 1 && e < .62) break;
          vec2 jt = h22(id + vec2(3.0 + float(k) * 11.0, 1.0)) - .5;
          vec2 ce = vec2(id.x + off + .5, row + .5) + jt * vec2(.6, .45) + float(k) * vec2(sign(jt.x) * .42, -.2);
          float rr = (.3 + .26 * h2(id + vec2(7.0, float(k)))) * big * (k == 1 ? .6 : 1.0);
          vec2 dd = (g - ce) / vec2(rr, rr * 1.12);
          float z = 1.0 - dot(dd, dd), wz = exp(5.0 * z);
          sum += wz; nyS += wz * dd.y; toneS += wz * (.86 + .24 * h2(id + vec2(11.0, float(k))));
          best = max(best, z);
        }
      }
    }
    float sw = max(sum, 1e-4), ny = nyS / sw, tone = sum > 1e-4 ? toneS / sw : 1.0;
    float f = log(sw) / 5.0, lobe = clamp(best, 0.0, 1.0), body = smoothstep(-.55, .5, f), far = smoothstep(0.0, .35, q);
    vec3 shaded = c * mix(.7, tone * (.74 + .38 * smoothstep(.9, -.7, ny)), body);
    float low = smoothstep(14.0, 1.0, uSun.w) * smoothstep(-7.0, -1.0, uSun.w);
    float w = low * (.15 + .85 * exp(-pow((p.x - uSun.x) / (uSize.x * .28), 2.0))) * smoothstep(.05, -.85, ny) * lobe * body;
    vec3 sunC = uSunCol / max(max(uSunCol.r, uSunCol.g), max(uSunCol.b, 1e-3));
    c = mix(c * .8, shaded * (1.0 + 1.8 * w * sunC) + sunC * .07 * w, far);
    /* The deck is drawn after the sky's lightning, so a strike lights it from inside and a bolt below it shows. */
    if (uFlash.z > 0.0){
      vec2 fw = (p - uFlash.xy) / vec2(uSize.x * .3, H * .5);
      c += vec3(.7, .74, 1.0) * uFlash.z * (.35 * exp(-dot(fw, fw)) + .02) * mix(.5, 1.0, body);
    }
    c += bolt(p);
    /* The deck's lower edge is ragged, and the last sacs hang a little below it. */
    float edge = v1 + .03 + .05 * (fbm(vec2(x * 8.0 + t * A.z * 4.0, 1.7), 2) - .5);
    a = max(smoothstep(edge - .03, edge + .04, v), smoothstep(.15, .5, f) * smoothstep(v1 - .05, v1 + .01, v));
    band = 1.0 - smoothstep(B.y - .12, B.y + .08, v);
  }
  return vec4(c, clamp(a * band * A.x, 0.0, 1.0));
}
/* Lays in the air layers at one depth: most cover what is behind them; a glowing one also adds its light. */
vec3 airOver(vec3 col, vec2 p, float v, float depth){
  for (int i = 0; i < 3; i++){
    vec4 D = uAirD[i];
    if (uAirA[i].x <= 0.0 || abs(D.x - depth) > .5) continue;
    vec4 l = airLayer(i, p, v);
    col = mix(col, l.rgb, l.a * (1.0 - D.z)) + l.rgb * l.a * D.z;
  }
  return col;
}
