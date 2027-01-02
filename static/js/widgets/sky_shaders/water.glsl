/* The sea where the sky was. uWt.x 0: its surface seen from below, with the sun's round window in it; 1: the water lying
   before the land, with the net of light the waves throw on the ground and the shafts that come down through it. */
uniform vec4 uWt;     /* which, how much, the sun's x and its height in the pane (pane heights) */
uniform vec3 uDay;    /* light from above, exposed */
uniform vec4 uWk;     /* how much water lies before this layer, shafts, the net of light, 0 */
float wav(vec2 q){ return n2(q * .125 + uT * vec2(.0085, .004)) + .5 * n2(q * .29 - uT * vec2(.011, -.006)) + .25 * n2(q * .71 + uT * vec2(.017, .012)); }
float shaft(vec2 p){
  vec2 d = p - vec2(uWt.z, -.35); float a = atan(d.x, d.y);
  float r = .6 * n2(vec2(a * .8 + uT * .006, uT * .006)) + .4 * n2(vec2(a * 2.3 - uT * .008, .4 + uT * .009));
  return smoothstep(.45, .82, r) * exp(-length(d) * .7) * smoothstep(1.35, .3, abs(a));
}
float net(vec2 q){
  vec2 w = vec2(n2(q * .31 + uT * .009), n2(q * .29 + .5 - uT * .008)) * .9;
  float a = abs(n2(q * .5 + w * .5 + uT * .010) - .5), b = abs(n2(q * .43 - w * .5 + .37 - uT * .012) - .5);
  return pow(sat(1.0 - sqrt(a * b) * 7.0), 2.0);
}
void main(){
  vec2 p = vP / uP.y; float hz = uP.z / uP.y, day = luma(uDay);
  vec3 deep = uDay * vec3(.020, .21, .235), c;
  if (uWt.x < .5){
    float sy = max(hz + .02 - p.y, .002), far = smoothstep(.10, .42, sy), e = .06;
    vec2 s = vec2(p.x - uP.x / uP.y * .5, 1.15) / sy * .9;
    float h = wav(s), hx = wav(s + vec2(e, 0.0)) - h, hy = wav(s + vec2(0.0, e)) - h; vec2 n = vec2(hx, hy) / e;
    vec2 sun = uWt.zw, w = (p - sun) * vec2(1.0, 1.55) + n * .16 * (.4 + far); float d = length(w), win = smoothstep(.95, .25, d);
    vec3 top = mix(vec3(.10, .50, .55), vec3(.42, .92, .90), smoothstep(.42, 0.0, d)) * .62 + vec3(1.0, .95, .75) * (3.2 * exp(-pow(d / .06, 2.0)) + .7 * exp(-d * 9.0));
    vec3 und = vec3(.012, .15, .19) + vec3(.06, .34, .38) * pow(sat(.5 + n.x * .5 + n.y * .8), 2.0);
    c = mix(und, top, win) + vec3(.35, .8, .72) * pow(sat(1.0 - abs(h - .92) * 7.0), 3.0) * .25 * win;
    c = mix(deep * mix(.55, 1.5, exp(-length((p - sun) * vec2(.6, 1.0)) * 1.3)), c * uDay, far);
    c += uDay * vec3(.25, .75, .70) * shaft(p) * .55;
    o = vec4(c * uWt.y, uWt.y); return;
  }
  float low = smoothstep(hz - .10, hz + .05, p.y), f = uWk.x * mix(.35, 1.0, low), sh = shaft(p);
  float g = net(vec2(p.x * 3.4, (p.y - hz) * 9.0 + 3.0)) * low * uWk.z * (.35 + .9 * exp(-abs(p.x - uWt.z) * .9));
  c = deep * f + uDay * (vec3(.20, .70, .62) * sh * uWk.y * (1.0 - .5 * low) + vec3(.22, .60, .50) * g * .26);
  o = vec4(c * uWt.y, f * uWt.y);
}
