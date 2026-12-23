/* The sky's own colour, drawn small once per moment: a scattering table's sky by day, dusk's bands painted over it, the
   palette's night. Rows under the horizon hold the colour distance fades into. */
uniform sampler2D uLut;
uniform vec3 uTintZ, uTintM, uTintH;
uniform vec3 uZen, uMid, uHor;
uniform vec4 uNight;    /* how dark, dusk's share, storm, a total eclipse */
uniform vec4 uBlood;    /* a blood moon: x, y, strength, 0 */
uniform vec4 uVoid;     /* a colour over the whole sky and how much */
vec3 lut(float az, float e){
  float d = abs(mod(az - uSunDir.x + PI, TAU) - PI);
  /* In the moon's shadow it is dusk all round the horizon, not only under the sun. */
  d = mix(d, 1.1, uNight.w);
  return texture(uLut, vec2(d / PI, sqrt(sat(e / 1.5707963)))).rgb * uSunDir.z;
}
/* Pull c toward a designed colour: its hue fully, its brightness most of the way. */
vec3 toward(vec3 c, vec3 t, float k){ float L = luma(c); return mix(c, t / max(luma(t), 1e-4) * mix(L, luma(t), .75), sat(k)); }
/* Single scattering alone gives a dusty brown twilight: over the sun a fan of deep orange, gold and pale yellow, the
   Earth's shadow and the rose Belt of Venus opposite, and a deep blue overhead. */
vec3 dusk(vec3 s, float az, float e){
  float alt = degrees(uSunDir.y);
  float k = smoothstep(-11.0, -2.0, alt) * (1.0 - smoothstep(5.0, 16.0, alt)) * (1.0 - smoothstep(.45, .9, uWx.x));
  if (k <= 0.0) return s;
  float da = mix(abs(mod(az - uSunDir.x + PI, TAU) - PI), .75, uNight.w), ed = degrees(e);
  float set = smoothstep(1.0, -8.0, alt), up = smoothstep(2.0, 12.0, alt);
  float w = mix(mix(1.4, .95, set), .55, smoothstep(0.0, 30.0, ed)), g = exp(-pow(da / w, 2.0));
  float top = mix(mix(24.0, 13.0, set), 30.0, up), fade = mix(1.0, .45, set), lift = mix(.55, 1.5, g * g) * mix(1.0, .7, set);
  vec3 deep = vec3(.62, .085, .014) * fade, gold = vec3(.58, .22, .045) * fade, pale = vec3(.36, .27, .17) * mix(1.0, .6, set);
  vec3 warm = mix(deep, gold, smoothstep(.3, (3.0 + 3.0 * set) * lift, ed));
  warm = mix(warm, pale, smoothstep(4.0 * lift, top * .7 * lift, ed));
  warm = mix(warm, mix(pale, vec3(.75, .62, .45), .6), up * smoothstep(2.0, 8.0, ed));
  float band = exp(-pow(ed / (top * .75 * lift), 1.6));
  s = toward(s, warm, g * band * k * mix(.92, .55, up));
  float ga = exp(-pow((PI - da) / 1.75, 2.0)) * k, es = max(-alt, 0.0) * 1.15 + .3, below = smoothstep(1.0, -2.0, alt);
  float belt = smoothstep(es - .5, es + 2.0, ed) * (1.0 - smoothstep(es + 6.0, es + 16.0, ed)), shad = (1.0 - smoothstep(es - 1.0, es + 1.0, ed)) * below;
  s = toward(s, vec3(.36, .2, .22) * mix(1.0, .55, set), ga * belt * mix(.5, .85, below) * (1.0 - up * .7));
  s = toward(s, vec3(.075, .09, .15) * mix(1.0, .5, set), ga * shad * .9);
  float side = (1.0 - g * band) * (1.0 - ga * max(belt, shad)) * (1.0 - smoothstep(8.0, 30.0, ed));
  s = toward(s, mix(mix(vec3(.36, .23, .18), vec3(.22, .2, .24), smoothstep(2.0, 16.0, ed)), vec3(.2, .15, .2), set), side * k * .65 * (1.0 - up * .6));
  float hi = smoothstep(9.0, 45.0, ed) * (1.0 - g * band);
  return toward(s, mix(vec3(.11, .12, .16), vec3(.042, .052, .088), smoothstep(12.0, 60.0, ed)) * mix(1.3, .7, set), hi * k * .8);
}
vec3 day(float x, float v){
  float az = (x / uP.x - .5) * 4.71238898, e = 1.5707963 * pow(max(v, 0.0), 1.8181818), low = 1.0 - smoothstep(4.0, 14.0, degrees(uSunDir.y));
  /* The pane is wider per degree across than up, so the glow round a high sun is narrowed across to read round. */
  float da = mod(az - uSunDir.x + PI, TAU) - PI, q = mix(clamp(1.25 / max(cos(uSunDir.y), .3), 1.0, 3.5), 1.0, low);
  /* Every direction meets overhead, so a sun near there would whiten the pane's whole top edge: the last stretch up is
     slowed to stop short of it. */
  float es = min(e, .7) + max(e - .7, 0.0) * .4;
  /* That slowing keeps the sky over a high sun as near to it as its glare: going up counts as going aside too, so the
     glow closes round the sun and does not stand on it as a pillar. */
  float up = max(e - uSunDir.y, 0.0) * 1.5 * (1.0 - low), aside = min(length(vec2(da, up)), PI);
  vec3 s = dusk(lut(uSunDir.x + (da < 0.0 ? -PI : PI) * (1.0 - pow(1.0 - aside / PI, q)), es), az, e);
  s *= mix(mix(uTintH, uTintM, smoothstep(.0, .45, v)), uTintZ, smoothstep(.45, 1.0, v));
  return mix(s, vec3(luma(s)), smoothstep(.45, .95, uWx.x) * .7);
}
vec3 night(float v){
  vec3 c = mix(mix(uHor, uMid, smoothstep(-.05, .55, v)), uZen, smoothstep(.3, 1.05, v));
  float nk = max(uNight.x, uNight.y * .7);
  c *= mix(1.0, mix(.72, .42, smoothstep(.15, 1.0, v)), nk * smoothstep(-.02, .12, v));
  return (c + nk * vec3(.0035, .0052, .0045) * (1.0 - smoothstep(0.0, .3, v))) * .85;
}
void main(){
  float v = vP.y, x = vP.x;
  vec3 c;
  if (v < -.03){
    vec3 grey = vec3(luma(uSkyAmb)) * vec3(.92, .96, 1.04) * .8 * (1.0 - .45 * uNight.z - .3 * uWx.y);
    c = mix(mix(day(x, .2), grey, smoothstep(.55, .95, uWx.x)), uHor * .8, uSunDir.w);
  } else c = mix(day(x, v), night(v), uSunDir.w);
  c = mix(c, uVoid.rgb * (.35 + .65 * luma(c) / (luma(c) + .12)), uVoid.a);
  if (uBlood.z > 0.0){
    /* Under a blood moon the night is nearly black: a dull red round the moon and a breath of it along the horizon. */
    vec2 p = vec2(x, uP.z - v * (uP.z - uP.w));
    float far = length(p - uBlood.xy) / uP.y;
    vec3 b = mix(vec3(.026, .008, .009), vec3(.0045, .0035, .0045), smoothstep(-.05, .55, v)) + vec3(.062, .0105, .0095) * exp(-far * far * 6.0) + vec3(.030, .0085, .0080) * exp(-far * 1.4);
    c = mix(c, b, sat(uBlood.z * 1.4) * .94);
  }
  o = vec4(max(c, 0.0), 1.0);
}
