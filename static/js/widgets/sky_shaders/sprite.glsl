/* What a sprite is, by its kind: 0 a picture, 1 a soft glow, 2 a streak (its head at the right), 3 a glint with a
   cross of light, 4 a bubble, 5 a thread, 6 a grain, 7 smoke lit from below, 8 a funnel that sways, 9 a swimming
   body, 10 a thick drop, 11 a doorway of light, 12 a lit mass of cloud, 13 a mountain with lava on it. */
uniform sampler2D uTex;
in vec2 vQ, vU;
in vec4 vC;
flat in vec4 vK;
flat in vec2 vS;
void main(){
  int k = int(vK.y + .5);
  float r = length(vQ), a = 0.0, add = vK.z;
  vec3 c = vC.rgb;
  if (k == 1){ a = pow(max(1.0 - r, 0.0), 2.0) * (.35 + .65 * exp(-r * r * 9.0)) + exp(-r * r * 40.0) * .6; }
  else if (k == 2){
    float u = vQ.x * .5 + .5, w = abs(vQ.y) / max(u, .08);
    a = exp(-w * w * 5.0) * u * u * (1.0 - smoothstep(.96, 1.0, u)) + exp(-dot((vQ - vec2(.9, 0.0)) * vec2(vS.x / vS.y, 1.0), (vQ - vec2(.9, 0.0)) * vec2(vS.x / vS.y, 1.0)) * 6.0) * .9;
    c = mix(c, vec3(max(c.r, max(c.g, c.b))), .45 * smoothstep(.75, 1.0, u) * exp(-w * w * 9.0));
  }
  else if (k == 3){ a = exp(-r * r * 60.0) * 1.6 + (exp(-abs(vQ.y) * 26.0) + exp(-abs(vQ.x) * 26.0)) * pow(max(1.0 - r, 0.0), 2.5) * .7 + pow(max(1.0 - r, 0.0), 3.0) * .12; }
  else if (k == 4){
    float e = smoothstep(.72, .98, r) * (1.0 - smoothstep(.98, 1.0, r)), ang = atan(vQ.y, vQ.x);
    vec3 film = .5 + .5 * cos(TAU * (r * 1.7 + ang * .16 + vK.w + vec3(0.0, .33, .67)));
    a = e * .5 + .05 + exp(-dot(vQ - vec2(-.42, -.48), vQ - vec2(-.42, -.48)) * 60.0) * 1.2; a *= step(r, 1.0);
    c *= mix(vec3(1.0), film * 1.6, .55 * e + .3);
  }
  else if (k == 5){
    float y = vQ.y - (vK.w - .5) * 1.4 * (1.0 - vQ.x * vQ.x), px = uPx / vS.y, sh = fract(vK.w * 7.3 + uT * .07) * 2.6 - 1.3;
    a = exp(-pow(y / max(px * .5, .01), 2.0)) * (1.0 - vQ.x * vQ.x) * (.1 + .6 * exp(-pow((vQ.x - sh) * 3.2, 2.0)));
  }
  else if (k == 6){ float u = vQ.x * .5 + .5; a = (1.0 - smoothstep(.35, 1.0, abs(vQ.y))) * smoothstep(0.0, .6, u) * (1.0 - smoothstep(.85, 1.0, u)); }
  else if (k == 10){
    /* A heavy drop: narrow behind, round below, one wet light on it. */
    float u = vQ.y * .5 + .5, w = abs(vQ.x) / max(smoothstep(0.0, .85, u) * sqrt(max(1.0 - pow(max(u - .72, 0.0) / .28, 2.0), 0.0)), .04);
    a = 1.0 - smoothstep(.8, 1.05, w); c *= .5 + .8 * u; c += vec3(.55, .2, .2) * exp(-dot(vQ - vec2(-.35, .45), vQ - vec2(-.35, .45)) * 26.0) * (.3 + luma(uSkyAmb));
  }
  else if (k == 11){
    /* An arch: its light pours out of it and along the ground. */
    vec2 p = vec2(vQ.x * vS.x / vS.y, vQ.y); float w = .13 * vK.w, y = max(-.32 - p.y, 0.0), d = length(vec2(max(abs(p.x) - 0.0, 0.0), y)) - w;
    float in1 = (1.0 - smoothstep(0.0, .02, d)) * step(p.y, .62), out1 = exp(-max(d, 0.0) * 5.0) * smoothstep(.95, .4, abs(p.y)) * smoothstep(1.0, .3, abs(vQ.x));
    float sp = exp(-pow((p.y - .66) * 9.0, 2.0)) * exp(-pow(p.x * 2.6, 2.0));
    a = in1 * (.18 + 1.5 * exp(-pow(p.x / (w * .55), 2.0))) * (.5 + .7 * smoothstep(-.6, .6, p.y)) * (.85 + .3 * n2(vec2(p.x * .7, p.y * .4 - uT * .03))) + .42 * out1 + .55 * sp;
  }
  else {
    vec2 u = vU; float h = vQ.y * .5 + .5;
    vec2 span = fwidth(vU);
    if (k == 8){
      /* Its foot stays where it stands on the land; the rope between sways. */
      float s = sin(h * 5.0 - uT * 1.1) * .055 + sin(h * 9.0 - uT * 1.9) * .018;
      u.x += s * (vU.x > 0.0 ? 1.0 : 1.0) * smoothstep(.12, .5, h) / 3.0;
    }
    if (k == 9){ float tl = vQ.x * .5 + .5; u.y += sin(tl * 3.4 - uT * .9 + vK.w * 6.0) * .16 * tl * tl; }
    vec4 t = textureGrad(uTex, u, dFdx(vU), dFdy(vU));
    a = t.a; vec3 p = lin(t.rgb); float g = luma(p);
    if (u.y < 0.0 || u.y > 1.0) a = 0.0;
    if (k == 8){
      float spin = n2(vec2(vQ.x * .28 + uT * .22, h * .9 - uT * .1));
      c *= (.35 + 1.5 * g) * (.7 + .6 * spin); a *= smoothstep(0.0, .1, h) * (1.0 - smoothstep(.75, 1.0, abs(vQ.x)));
    } else if (k == 7 || k == 12){
      vec2 to = (uSunDir.w > .5 ? uMoonD.xy : uSun.xy) - vP; to /= max(length(to), 1.0);
      float side = sat(.55 + .5 * dot(vQ, to));
      vec3 L = uSkyAmb * (.35 + .75 * g) + uSunHi * (.06 + g) * mix(.25, 1.1, side) * (1.0 - uWx.y * .7) + uMoonL * g * side * 2.6 + vec3(.0016, .002, .003) * uSunDir.w;
      vec3 b = c * L;
      if (k == 7) b += uFireC * uFire.z * exp(-dot((vP - uFire.xy) / (uFire.w * .8), (vP - uFire.xy) / (uFire.w * .8))) * (.08 + .7 * (1.0 - g)) * .4;
      if (uFlash.z > 0.0) b += vec3(.7, .75, 1.0) * uFlash.z * g * .5;
      if (k == 7) a *= 1.0 - smoothstep(.5, .98, r);
      if (k == 12) b = mix(b, hazeAt(vP.x), vK.w);
      c = b;
    } else if (k == 13){
      float lava = smoothstep(.12, .45, t.r - t.g) * smoothstep(.1, .35, t.r - t.b);
      c = p * (uSkyAmb * 1.15 + uSunL * .7 + uMoonL * 1.6 + vec3(.002, .0025, .0035) * uSunDir.w) * 1.5 + p * uFireC * uFire.z * (.7 + 5.0 * pow(sat(h), 3.0));
      c = mix(c, hazeAt(vP.x), vK.w) + vec3(2.6, .55, .07) * lava * (.65 + .35 * sin(uT * 1.3 + vP.y * .3)) * (.35 + .65 * uSunDir.w + .3 * uWx.y);
    } else if (k == 9){
      c = mix(p * c * .8, hazeAt(vP.x) * .9, vK.w);
    } else c *= p;
  }
  a *= vC.a;
  if (add < .5) a = min(a, 1.0);
  if (a < .002) discard;
  o = vec4(c * a, a * (1.0 - add));
}
