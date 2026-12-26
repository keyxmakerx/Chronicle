/* What a sprite is, by its kind: 0 a picture, 1 a soft glow, 2 a streak (its head at the right), 3 a glint with a
   cross of light, 4 a bubble, 5 a thread, 6 a grain, 7 smoke lit from below, 8 a funnel that sways, 9 a swimming
   body, 10 blood sinking from the moon (its colour's red is the moon's radius), 11 a doorway of light, 12 a lit mass of cloud, 13 a mountain with lava on it. */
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
    /* Blood let into the night as into still water: threads that sink, spread and come apart. vK.w is how far along. */
    float u = vK.w, h = vQ.y * .5 + .5; vec2 q = vP / uP.y;
    vec2 w = (vec2(n2(q * .55 + vec2(vU.x, uT * .006)), n2(q * .5 + vec2(.37, -uT * .008))) - .5) * vec2(.035, .05) * (.4 + h + u);
    float cl = floor(vU.x * 5.0), x = clamp(vU.x + w.x * .2, (cl + .01) / 5.0, (cl + .99) / 5.0);
    float g = textureLod(uTex, vec2(x, clamp(vU.y + w.y, .004, .996)), log2(max(400.0 * uPx / (vS.y * 2.0), 1.0)) + .5 + 1.8 * smoothstep(.5, 1.0, u)).r;
    /* It wells up on the moon's lower face, and lets go of it once it has run out. */
    vec2 m = vP - uMoonD.xy; float R = vC.r, dn = m.y / R;
    float side = abs(m.x) / R; a = g * smoothstep(.1, .8, dn) * mix(smoothstep(1.0, .7, side), 1.0, smoothstep(1.1, 2.4, dn));
    /* A thread's rounded head is let fade, or it reads as a drop. */
    a *= 1.0 - .8 * smoothstep(.74, .98, h);
    a *= smoothstep(0.0, .3, h - 1.15 * smoothstep(.5, 1.0, u) + .3) * smoothstep(0.0, .12, u) * (1.0 - smoothstep(.7, 1.0, u));
    float n = n2(q * 1.7 + vU * 3.0); a *= mix(1.0, smoothstep(-.1, .5, n - .5 * smoothstep(.45, 1.0, u) + .1), smoothstep(.3, .8, u));
    float near = exp(-max(length(m) - R, 0.0) / (uP.y * .5));
    /* Before the moon's glow the thin threads let light through and the thick ones are nearly black; lower down it is only
       a dark red, deepest where it is thickest. */
    c = mix(vec3(.075, .004, .004) * (.4 + g), mix(vec3(.30, .013, .010), vec3(.075, .0035, .0036), smoothstep(.15, .9, g)), smoothstep(.45, .95, near)) * (.45 + .6 * near);
    a = 1.0 - (1.0 - a) * (1.0 - a * .8);
  }
  else if (k == 11){
    /* An arch: its light pours out of it and along the ground. */
    vec2 p = vec2(vQ.x * vS.x / vS.y, vQ.y); float w = .24 * vK.w + .004, wob = (n2(p * .3 + uT * .003) - .5) * .05 + (n2(p * 1.1 - uT * .004) - .5) * .02;
    float y = max(-.2 - p.y, 0.0), d = length(vec2(p.x, y)) - w + wob, foot = 1.0 - smoothstep(.45, .74, p.y + wob * 2.0);
    float g = textureLod(uTex, vec2(p.x * .1 + .37, .5 + p.y * .42 + p.x * .1), 1.0).r, g2 = textureLod(uTex, vec2(p.x * .06 - p.y * .03 + .72 + uT * .0006, .5 + p.y * .3), 1.0).r;
    /* What is seen through it: mist with a light far back in it. */
    float in1 = 1.0 - smoothstep(-.02, .015, d), deep = exp(-dot(p * vec2(4.5, 2.6) - vec2(0.0, .35), p * vec2(4.5, 2.6) - vec2(0.0, .35)));
    float rim = exp(-abs(d) * 40.0) * (.03 + 1.9 * g * g2 + .5 * g * g) + exp(-abs(d) * 110.0) * (.04 + 1.7 * g2 * g2);
    float wisp = exp(-max(d, 0.0) * 6.5) * (1.0 - in1) * (.05 + 1.5 * g * g2 + .35 * g2 * g2);
    a = (in1 * (.05 + .55 * g2 + .5 * g * g + .8 * deep) + rim + wisp) * foot * smoothstep(1.0, .7, abs(vQ.x)) * smoothstep(-1.0, -.8, p.y);
    a += .22 * exp(-pow((p.y - .66) * 11.0, 2.0)) * exp(-pow(p.x * 2.4, 2.0)) * vK.w * (.5 + g);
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
