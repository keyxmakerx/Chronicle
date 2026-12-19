/* ── Painted: a sky over layered hills. The light comes from a palette keyed to the sun's height (warmer at dusk than at
   dawn), the hills take the sky's colour with distance, and a very fine grain lies over all. */
uniform vec3 uZen, uMid, uHor, uGlow, uAnti, uCLit, uCShade, uFogC, uRim, uNight;
uniform vec3 uHill0, uHill1, uHill2, uHill3;
uniform vec4 uPal;  /* glow strength, dusk belt, darkness, moonlight on the land */
uniform sampler2D uLand;  /* ridge tops (row 0) and bases (row 1) of the four hills, as a share of the height */
uniform vec4 uFunnel;     /* a funnel cloud: x, strength, width, seed */
uniform vec3 uFunnelC;

float skyV(vec2 p){ return (uView.x - p.y) / (uView.x - uView.y); }

vec3 skyAir(vec2 p){
  float H = uSize.y, W = uSize.x, v = skyV(p);
  vec3 c = mix(uHor, uMid, smoothstep(-.05, .55, v));
  c = mix(c, uZen, smoothstep(.3, 1.05, v));
  /* A faint wash: broad, slow unevenness in the colour, never a pattern. */
  float w = fbm(p / H * vec2(.9, 1.8) + vec2(3.1, 7.7), 3);
  c *= 1.0 + .0175 * w;
  /* At night and dusk the sky falls toward black overhead, with a faint glow of air along the horizon. */
  float nk = max(uPal.z, uPal.y * .7);
  c *= mix(1.0, mix(.72, .42, smoothstep(.15, 1.0, v)), nk * smoothstep(-.02, .12, v));
  c += nk * vec3(.0035, .0052, .0045) * (1.0 - smoothstep(0.0, .3, v));
  /* The glow where the sun is, or where it has just gone under: wide along the horizon when the sun is low, a tight
     halo round it when it is high. */
  float low = 1.0 - smoothstep(2.0, 18.0, uSun.w);
  vec2 sp = vec2(uSun.x, max(uSun.y, uView.x - .1 * H));
  vec2 dg = (p - sp) / vec2(mix(H * 1.1, W * .2 + H * .8, low), mix(H * .5, H * .62, low));
  float g = exp(-dot(dg, dg));
  float band = exp(-pow((p.x - uSun.x) / (W * .5), 2.0)) * (1.0 - smoothstep(-.1, .5, v)) * low;
  c += uGlow * uPal.x * (g * mix(.45, 1.0, low) + .5 * band);
  /* At dusk and dawn, a rose belt on the far side of the sky, just above the horizon. */
  float far = smoothstep(.12, .45, abs(p.x - uSun.x) / W);
  float belt = smoothstep(-.02, .1, v) * (1.0 - smoothstep(.12, .38, v));
  c = mix(c, uAnti, belt * far * uPal.y * .6);
  /* A blood moon stains the sky like wet glass: a deep red close round the moon, fading with distance, and a faint
     red cast over the whole night. */
  if (uEv.x > 0.0){
    vec4 m = uMoon[int(uEv.y)];
    float d = length(p - m.xy), near = exp(-d / (H * .5)), close = exp(-pow(d / (H * .32), 1.5));
    c = mix(c, c * vec3(1.3, .55, .55), uEv.x * .5);
    c = mix(c, uEvC * (.05 + .08 * close) + c * .25, uEv.x * (.2 * near + .55 * close));
    /* Under a blood moon the whole sky turns to blood, darkest overhead and a deep crimson low down and round the moon. */
    vec3 blood = mix(vec3(.2, .01, .014), vec3(.03, .001, .003), smoothstep(-.05, .9, v)) + vec3(.16, .008, .01) * close;
    c = mix(c, blood, clamp(uEv.x * 1.6, 0.0, .92));
  }
  return c;
}

/* The moon that lights the clouds at night (position, strength) and its colour, set once per pixel. */
vec3 gMoonL = vec3(0);
vec3 gMoonC = vec3(0);
/* Clouds: soft heaps with flat-ish bases, lit on the side toward the sun and shaded under, with a bright rim when the
   sun is behind them. Two layers drift at different speeds. */
vec4 cloud(vec2 p, float scale, float speed, float v0, float v1, float cover, float seed, float soft){
  float H = uSize.y, v = skyV(p);
  float band = smoothstep(v0 - .1, v0 + .06, v) * (1.0 - smoothstep(v1 - .12, v1 + .14, v));
  if (band <= 0.0) return vec4(0);
  /* A strong wind draws the clouds out into long streaks. */
  vec2 q = p / H * vec2(scale / (1.0 + 2.4 * max(uWx.w - .35, 0.0)), scale * 2.4) + vec2(uT * speed + seed, seed * .37);
  float d = fbm(q, 5);
  float dens = (d + cover - .52) * band;
  float a = smoothstep(0.0, soft, dens);
  if (a <= 0.0) return vec4(0);
  vec2 toSun = uSun.xy - p; float ls = length(toSun);
  vec2 sd = toSun / max(ls, 1.0);
  float d2 = fbm(q + vec2(sd.x, -sd.y * 2.4) * .09, 3);
  float lit = clamp(.55 + (d - d2) * 3.2 + (v - v0) * .6, 0.0, 1.0);
  vec3 c = mix(uCShade, uCLit, lit) * (1.0 - .45 * uWx.y);
  /* Silver lining where the cloud is thin and the sun is close behind it. */
  float near = exp(-ls / (H * .9)) * uSunK.x * (1.0 - uSunK.y * .95);
  c += uGlow * near * (1.0 - a) * 1.6 + uCLit * near * .35 * (1.0 - lit);
  /* Storm cloud at night is darker, and the moon picks out its edges: bright where the cloud thins toward
     the moon, a faint silver on every billow facing it, so the deck has shape instead of being one grey sheet. */
  c *= 1.0 - .45 * uPrecip.z * uPal.z;
  /* A storm by day is darker too, with heavy dark bases and paler tops where the sun catches them, so the
     deck reads as many clouds at different depths rather than one grey sheet. */
  float dayStorm = uPrecip.z * (1.0 - uPal.z);
  c *= mix(1.0, mix(.3, 1.22, smoothstep(.2, .85, lit)) * (.72 + .45 * smoothstep(-.1, .25, d - .1)), dayStorm);
  if (gMoonL.z > 0.0){
    vec2 toM = gMoonL.xy - p; float lm = length(toM); vec2 md = toM / max(lm, 1.0);
    float d3 = fbm(q + vec2(md.x, -md.y * 2.4) * .09, 3);
    float edge = smoothstep(0.0, .14, d - d3), nearM = exp(-lm / (H * .8));
    c *= mix(.65, 1.0, edge);
    c += gMoonC * gMoonL.z * (edge * (.05 + .45 * nearM) + (1.0 - a) * nearM * .6);
  }
  c *= 1.0 + .06 * gn(q * 3.0);
  return vec4(c, a * (.72 + .28 * uWx.x));
}

/* The four ridges come from a small texture the page draws once per size: a far range with soft peaks, rolling hills,
   a wooded rise whose tree crowns stand above its ground line, and a low dark foreground. */
float landAt(int i, float x, int row){
  int n = textureSize(uLand, 0).x;
  float fx = clamp(x / uSize.x * float(n) - .5, 0.0, float(n - 1));
  int j0 = int(floor(fx));
  vec4 t = mix(texelFetch(uLand, ivec2(j0, row), 0), texelFetch(uLand, ivec2(min(j0 + 1, n - 1), row), 0), fx - float(j0));
  return (i == 0 ? t.x : i == 1 ? t.y : i == 2 ? t.z : t.w) * uSize.y;
}
float hillAt(int i, float x){ return landAt(i, x, 0); }
float hillBase(int i, float x){ return landAt(i, x, 1); }

/* A funnel cloud: a twisting column from the cloud base down to the land, narrowest at the ground, swaying slowly. */
vec4 funnel(vec2 p, float ground){
  if (uFunnel.y <= 0.0) return vec4(0);
  float H = uSize.y, W = uSize.x, y0 = H * .16, s = (p.y - y0) / (ground - y0);
  if (s < -.05 || s > 1.02) return vec4(0);
  float sc = clamp(s, 0.0, 1.0), w = W * uFunnel.z * mix(.075, .01, pow(sc, .55));
  float cx = uFunnel.x + sin(sc * 3.1 + uT * .45 + uFunnel.w) * W * .018 * sc + gn(vec2(sc * 3.0, uT * .25 + uFunnel.w)) * W * .012;
  float d = abs(p.x - cx) / w;
  float body = 1.0 - smoothstep(.55, 1.0, d + .28 * fbm(vec2(sc * 7.0 - uT * .9, (p.x - cx) / w * 1.8), 3));
  float twist = .5 + .5 * sin((p.x - cx) / w * 3.2 + sc * 16.0 - uT * 3.6);
  vec3 c = uFunnelC * (.72 + .4 * twist) * (1.0 - .35 * sc);
  return vec4(c, body * uFunnel.y * smoothstep(-.05, .12, s) * smoothstep(1.02, .95, s));
}

void main(){
  vec2 p = px();
  float W = uSize.x, H = uSize.y, sc = uView.z;
  float dark = uPal.z;
  vec3 air = skyAir(p);
  vec3 col = air;
  /* The far sky: galaxy, stars, auroras, comets, sun, corona. */
  float v = skyV(p);
  if (v > -.02){
    vec2 sky = vec2(((p.x / W) - .5) * 270.0 + uStars.y, v);
    float pxDeg = W / 270.0, pxRow = uView.x - uView.y;
    float sv = uStars.x * (1.0 - smoothstep(.3, .85, uWx.x));
    if (sv > 0.0){
      col += galaxy(sky, pxRow) * uStars.z * sv * .05;
      col += galaxyStars(sky, pxDeg, pxRow, 1.0 - v) * uStars.z * sv;
      col += starField(sky, pxDeg, pxRow, 1.0 - v) * sv * .85;
    }
    vec3 pa0, pa1;
    vec4 au0 = aurora(0, p, sky, pa0), au1 = aurora(1, p, sky, pa1);
    float through = 1.0 - uWx.x * .85;
    col += (au0.rgb + au1.rgb) * through;
    col = mix(col, pa0, clamp(au0.a, 0.0, 1.0) * through);
    col = mix(col, pa1, clamp(au1.a, 0.0, 1.0) * through);
    col += (comet(0, p, sc) + comet(1, p, sc)) * (1.0 - uWx.x * .9);
  }
  col += corona(p);
  col = mix(col, col * .1, sunVoid(p));
  col = mix(col, col * .15, sunFace(p));
  col += sunDisc(p, .45 + uWx.z * 1.2);
  col = moonsOver(col, air, p, mix(1.0, .72, dark), .95 + .25 * dark, .9 + .6 * dark);
  col = fxOver(col);
  col += meteors(p) * (1.0 - uWx.x * .9);
  /* Clouds, far then near. */
  float cov = uWx.x;
  if (dark > .2){
    for (int i = 0; i < 4; i++){
      vec4 K = uMoonK[i];
      float s = K.x > 0.0 ? K.y * (1.0 - .9 * K.z) * smoothstep(.2, .7, dark) : 0.0;
      if (s > gMoonL.z){ gMoonL = vec3(uMoon[i].xy, s); gMoonC = uMoonC[i]; }
    }
  }
  vec4 c1 = cloud(p, 1.1, .006, .1, .75, .38 + cov * .62, 3.0, .32 + cov * .5);
  col = mix(col, c1.rgb, c1.a);
  /* Lightning lights the cloud from inside, close round the strike only: a large area never flashes. */
  if (uFlash.z > 0.0){
    vec2 fq = (p - uFlash.xy) / vec2(W * .07, H * .2);
    float fl = exp(-dot(fq, fq));
    col += vec3(.8, .84, 1.0) * uFlash.z * fl * (.05 + .34 * c1.a);
    /* A strike also lights the whole cloud deck from inside, so a storm is seen at night, not only heard. */
    vec2 fw = (p - uFlash.xy) / vec2(W * .45, H * .7);
    col += vec3(.7, .74, 1.0) * uFlash.z * (exp(-dot(fw, fw)) * (.02 + .3 * c1.a * c1.a) + .015 * c1.a);
  }
  vec4 c2 = cloud(p, .62, .011, .28, 1.05, .28 + cov * .72, 11.0, .26 + cov * .5);
  col = mix(col, c2.rgb, c2.a * (.35 + .65 * cov) * (1.0 - .07 * cov));
  /* Storm clouds at night keep a faint light of their own, and a moon behind them glows through as a
     bright patch, so their shapes show in the dark. */
  float deck = max(c1.a, c2.a) * cov;
  col += vec3(.004, .005, .008) * deck * dark;
  for (int i = 0; i < 4; i++){
    vec4 K = uMoonK[i];
    if (K.y <= 0.0 || uMoon[i].z <= 0.0) continue;
    float dm = length(p - uMoon[i].xy);
    col += uMoonC[i] * deck * K.y * (.02 * exp(-dm / (H * .35)) + .08 * exp(-dm / (uMoon[i].z * 2.5))) * (1.0 - K.z);
  }
  /* A fire on the land (an eruption's crater) lights the underside of the cloud over it. */
  if (uGlowL.z > 0.0){
    vec2 gq = (p - uGlowL.xy) / vec2(W * uGlowL.w, H * .5);
    col += uGlowC * uGlowL.z * exp(-dot(gq, gq)) * deck * .45;
  }
  col += bolt(p);
  /* Air in the sky: veils, glowing fog, haze, shafts of light, smoke, in front of the clouds and behind the hills. */
  col = airOver(col, p, v, 0.0);
  /* Hills: four layers, far to near. Each takes more of the sky's colour the farther it is, and a soft light along
     its ridge from the sun (or the moon at night). */
  vec3 fogc = uFogC;
  float fog = uWx.z;
  vec3 hc[4];
  hc[0] = uHill0; hc[1] = uHill1; hc[2] = uHill2; hc[3] = uHill3;
  for (int i = 0; i < 4; i++){
    float top = hillAt(i, p.x), ground = hillBase(i, p.x);
    float dx = aa(), depth = float(i) / 3.0;
    float slope = hillAt(i, p.x + 1.0) - top;
    float dist = (p.y - top) / sqrt(1.0 + slope * slope);
    float a = smoothstep(-dx * .9, dx * .9, dist);
    if (a > 0.0){
      float below = clamp((p.y - top) / (H * .25), 0.0, 1.0);
      /* The far range sinks into the sky's colour and the near land darkens, more so at dusk and night, so the layers
         stand apart. */
      vec3 base = mix(mix(uHor, hc[i], .7), hc[i] * (1.0 - .3 * depth), depth);
      base *= 1.0 - max(uPal.z, uPal.y) * (.25 + .45 * depth);
      vec3 c = base * (1.0 - .32 * below);
      /* Ridge light: brighter on the side facing the sun, fading down the slope. */
      float facing = exp(-pow((p.x - uSun.x) / (W * .35), 2.0));
      float gd = (p.y - ground) / sqrt(1.0 + pow(hillBase(i, p.x + 1.0) - ground, 2.0));
      float ridge = exp(-max(i == 2 ? gd : dist, 0.0) / (1.6 + 1.2 * depth)) * (.35 + .65 * facing) * (i == 2 ? step(0.0, gd) : 1.0);
      c += uRim * ridge * (.9 - .45 * depth);
      c *= 1.0 + .05 * gn(p / H * vec2(6.0, 3.0) + float(i) * 5.0);
      col = mix(col, c, a);
    }
    /* Valley fog: pooled low in front of each layer, drifting slowly. */
    float fy = clamp((p.y - (ground - H * .06)) / (H * .22), 0.0, 1.0);
    float drift = .65 + .35 * fbm(vec2(p.x / H * .8 + uT * .01 * (1.0 + float(i)) * uPrecip.w, p.y / H * 2.0 + float(i)), 3);
    float fk = (.10 + fog * 1.05) * fy * drift * (1.0 - depth * .3) * (.35 + .65 * (1.0 - dark * .4));
    col = mix(col, fogc, clamp(fk * (i < 3 ? 1.0 : .6), 0.0, .95));
    /* A funnel and low air stand between the far hills and the near ones; rain, snow and hail fall between the
       layers too, so the far drops sit behind the near hills. */
    if (i == 1){
      vec4 fu = funnel(p, H * .86);
      col = mix(col, fu.rgb, fu.a);
      col = airOver(col, p, v, 1.0);
      col = mix(col, mix(col * 1.35 + fogc * .25 + .015, uPrecipC * (.1 + .55 * (1.0 - dark)) + col * .55, uPrecipK.x), rain(p, uPrecip.x * .7, sc * .7));
      col = mix(col, vec3(.9, .93, 1.0) * (.06 + .86 * (1.0 - dark)) + uRim * .1, snow(p, uPrecip.y * .7, sc * .6) * .8);
      col = mix(col, vec3(.92, .95, 1.0) * (.1 + .84 * (1.0 - dark)), hail(p, uPrecipK.w * .7, sc * .7) * .8);
    }
  }
  /* Particles near the viewer, then near air, near rain, snow and hail, and a last veil of fog over everything when
     it is thick. */
  col = nearOver(col);
  col = airOver(col, p, v, 2.0);
  col = mix(col, mix(col * 1.4 + fogc * .3 + .02, uPrecipC * (.12 + .6 * (1.0 - dark)) + col * .5, uPrecipK.x), rain(p + vec2(31.0, 0), uPrecip.x, sc));
  col = mix(col, vec3(.92, .95, 1.0) * (.08 + .89 * (1.0 - dark)) + uRim * .12, snow(p + vec2(0, 17.0), uPrecip.y, sc));
  col = mix(col, vec3(.94, .96, 1.0) * (.12 + .86 * (1.0 - dark)), hail(p + vec2(13.0, 5.0), uPrecipK.w, sc));
  col = mix(col, fogc, fog * .58 * (.6 + .4 * fbm(vec2(p.x / H * .6 + uT * .015 * uPrecip.w, p.y / H), 3)));
  /* A little more colour and a firmer mid-tone by day, so the sky never reads pastel; at night the colour is held back
     so the dark stays dark rather than purple. */
  col = max(mix(vec3(luma(col)), col, 1.0 + mix(.18, -.12, dark)), 0.0);
  /* Under a bleeding sky the land takes its red light too. */
  if (uEv.x > 0.0) col *= mix(vec3(1.0), vec3(1.3, .6, .6), clamp(uEv.x, 0.0, 1.0) * .7 * smoothstep(uView.x - .06 * H, uView.x + .04 * H, p.y));
  col = pow(col, vec3(1.08)) * 1.06;
  fragColor = finish(col, 1.0, uGrade.x);
}
