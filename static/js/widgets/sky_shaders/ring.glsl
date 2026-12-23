/* Rings of light: a rainbow round the point opposite the sun, a halo round the sun or a moon, an owner's ring. */
uniform sampler2D uTex;  /* a picture of drifting light, for an owner's ring */
uniform vec4 uRg;    /* 0 a rainbow, 1 a halo, 2 a ring; strength; sun dogs; a ring's turn, or 1 for a moon's soft halo */
uniform vec4 uRc;    /* a rainbow: the anti-solar point's azimuth and height (rad); the others: x, y, radius (CSS px) */
uniform vec3 uRa, uRb;
vec3 bow(float t){
  /* Red outside to violet inside, the colours running into one another as a real bow's do. */
  vec3 c = vec3(exp(-pow((t - .84) / .19, 2.0)) + .35 * exp(-pow((t - .06) / .12, 2.0)), exp(-pow((t - .55) / .2, 2.0)), exp(-pow((t - .24) / .2, 2.0)));
  return max(c, 0.0);
}
void main(){
  vec3 c = vec3(0);
  if (uRg.x < .5){
    float v = skyV(vP.y); if (v < -.12) discard;
    float az = (vP.x / uP.x - .5) * 4.71238898, e = 1.5707963 * sign(v) * pow(abs(v), 1.8181818);
    vec3 d = vec3(cos(e) * sin(az), sin(e), cos(e) * cos(az)), s = vec3(cos(uRc.y) * sin(uRc.x), sin(uRc.y), cos(uRc.y) * cos(uRc.x));
    float t = degrees(acos(clamp(dot(d, s), -1.0, 1.0)));
    c = bow((t - 39.6) / 3.0) * .85 + bow((54.6 - t) / 4.4) * .22;
    /* Inside the bow the sky is brighter; between the two bows it is dark. */
    c += vec3(.05) * (1.0 - smoothstep(37.0, 41.0, t)) - vec3(.025) * smoothstep(42.6, 43.6, t) * (1.0 - smoothstep(49.0, 50.5, t));
    c *= uRa * smoothstep(-.1, .06, v) * (.75 + .5 * n2(vP / uP.y * .15));
  } else {
    vec2 d = vP - uRc.xy; float r = length(d) / uRc.z;
    if (uRg.x < 1.5){
      /* Ice's halo: a sharp, faintly red inner edge, a soft white outer one, and a darker sky inside it. */
      float in1 = smoothstep(mix(.965, .86, uRg.w), mix(.995, 1.06, uRg.w), r), out1 = exp(-max(r - .995, 0.0) * mix(9.0, 6.0, uRg.w));
      in1 *= mix(1.0, .25 + 1.5 * n2(vP / uP.y * .3 + uT * .0008), uRg.w);
      c = mix(uRb * vec3(1.25, .7, .45), uRa, smoothstep(.99, 1.05, r)) * in1 * out1 * .5 - uRa * .008 * (1.0 - in1) * (1.0 - uRg.w);
      vec2 q = vec2(abs(d.x) / uRc.z - 1.05, d.y / uRc.z);
      c += uRg.z * mix(uRb * vec3(1.6, .8, .45), uRa, smoothstep(-.06, .07, q.x)) * exp(-pow(q.y / .075, 2.0) - pow(max(-q.x, 0.0) / .06, 2.0) - max(q.x, 0.0) * 4.5) * 1.5;
    } else {
      /* Light that has gathered into a ring: it wavers, frays into wisps and is brighter where it runs thick. */
      vec2 e = d / uRc.z; float cs = cos(uRg.w * .5), sn = sin(uRg.w * .5); e = vec2(cs * e.x + sn * e.y, -sn * e.x + cs * e.y);
      float g = texture(uTex, e * vec2(.05, .36) + vec2(.31, .5)).r, g2 = texture(uTex, d / uRc.z * vec2(-.028, .22) + vec2(.71 + uT * .0004, .5)).r;
      r += (n2(e * .16 + uT * .002) - .5) * .11;
      float w = r - 1.0, aw = abs(w), run = .3 + .9 * smoothstep(.25, .75, n2(e * .12 + .4));
      c = uRa * (exp(-aw * 26.0) * (.04 + 2.2 * g * g) + exp(-aw * 6.0) * (.04 + 2.6 * g * g2)) * (.4 + .8 * run) + uRb * exp(-aw * 60.0) * (.03 + 2.0 * g2 * g2 + .9 * g * g2) * run;
    }
  }
  o = vec4(c * uRg.y, 0.0);
}
