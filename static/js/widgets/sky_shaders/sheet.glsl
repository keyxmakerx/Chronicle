/* Rain, snow and hail: sheets of a small drawn tile, each nearer one larger and faster. */
uniform vec4 uSh;    /* rain, snow, hail, how far the wind drives them */
uniform vec4 uShT;   /* a colour of its own and how much */
uniform vec4 uBw;    /* how far the wind has carried things: gusts, snow's fall, snow's drift (seconds), and which way it blows */
uniform vec4 uShK;   /* 0 far or 1 near, how heavy the drops are, daylight, 0 */
float layer(vec2 p, float size, float down, float lean, float seed, int ch){
  p.x -= lean * p.y;
  vec2 q = vec2(p.x + seed * 91.7, p.y - down + seed * 37.3) / size;
  vec4 t = texture(uNoise, q);
  return ch == 0 ? t.r : ch == 1 ? t.g : t.b;
}
void main(){
  float H = uP.y, near = uShK.x, s = clamp(H / 150.0, .6, 1.2); vec2 p = vP;
  vec3 c = vec3(0); float a = 0.0;
  vec3 grey = mix(vec3(luma(uSkyAmb)), uSkyAmb, .3);
  /* Gusts: broad curtains, thicker and thinner, crossing the view. */
  float gust = .55 + .9 * n2(vec2(p.x / H * .11 - .02 * uBw.x, .3 + near * .3));
  if (uSh.x > .01){
    float k = uSh.x, w = uSh.w, hv = 1.0 + .5 * uShK.y, r = 0.0;
    if (near < .5){ r = layer(p, 100.0 * s, uT * 330.0 * s, w, 1.0, 0) * .5 + layer(p, 66.0 * s, uT * 260.0 * s, w, 2.0, 0) * .4; }
    else { r = layer(p, 165.0 * s * hv, uT * 620.0 * s, w, 3.0, 0) * .8 + layer(p, 118.0 * s, uT * 480.0 * s, w, 4.0, 0) * .6; }
    r *= min(k, 1.6) * gust;
    vec3 rc = mix(grey * 1.35 + uMoonL * .9 + vec3(.004, .005, .007), uShT.rgb, uShT.a);
    a = sat(r * .5); c = rc * a;
    /* Far rain is a grey veil, not lines. */
    float veil = near < .5 ? sat(k * .22 * gust) * smoothstep(.35, 1.0, p.y / H) : 0.0;
    c = c * (1.0 - veil) + mix(hazeAt(p.x) * .85, uShT.rgb * .5, uShT.a * .6) * veil; a = a + veil - a * veil;
  }
  if (uSh.y > .01){
    float k = uSh.y, f = 0.0;
    for (int i = 0; i < 4; i++){
      float z = float(i), sz = (near < .5 ? 62.0 : 88.0) * (1.0 + z * .34) * s, sway = sin(uT * (.5 + .2 * z) + z * 2.0) * 7.0 * s;
      float fall = (near < .5 ? 24.0 : 44.0) * (1.0 + .25 * z) * s;
      f += layer(p + vec2(sway - uBw.z * fall * (1.0 + .1 * z), 0.0), sz, uBw.y * fall, uWx.w * uWx.w * .35 * uBw.w, z + near * 5.0 + 1.0, 1) * (near < .5 ? .6 : 1.0 - .12 * z);
    }
    f = sat(f * min(k * 1.3, 1.5) * (.4 + .8 * gust));
    vec3 sc = mix(grey * 2.5 + uSunL * .3 + uMoonL * 1.8 + vec3(.012, .014, .018), uShT.rgb * 1.3, uShT.a);
    c = c * (1.0 - f) + sc * f; a = a + f - a * f;
    float veil = sat((k - .5) * .62) * gust * (near < .5 ? .6 : .4);
    c = c * (1.0 - veil) + mix(hazeAt(p.x) * 1.1, grey * 1.9, .6) * veil; a = a + veil - a * veil;
  }
  if (uSh.z > .01){
    float f = near < .5 ? layer(p, 96.0 * s, uT * 420.0 * s, uSh.w * .6, 7.0, 2) : layer(p, 128.0 * s, uT * 760.0 * s, uSh.w * .6, 8.0, 2);
    f = sat(f * min(uSh.z * 1.4, 1.6));
    c = c * (1.0 - f) + (grey * 2.4 + uMoonL + vec3(.01)) * f; a = a + f - a * f;
  }
  if (a < .003) discard;
  o = vec4(c, a);
}
