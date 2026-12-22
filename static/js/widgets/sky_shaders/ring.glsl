/* Rings of light: a rainbow round the point opposite the sun, a halo round the sun or a moon, an owner's ring. */
uniform vec4 uRg;    /* 0 a rainbow, 1 a halo, 2 a ring; strength; sun dogs; turn */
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
      float in1 = smoothstep(.965, .995, r), out1 = exp(-max(r - .995, 0.0) * 9.0);
      c = mix(uRb * vec3(1.25, .7, .45), uRa, smoothstep(.99, 1.05, r)) * in1 * out1 * .5 - uRa * .008 * (1.0 - in1);
      vec2 q = vec2(abs(d.x) / uRc.z - 1.05, d.y / uRc.z);
      c += uRg.z * mix(uRb * vec3(1.6, .8, .45), uRa, smoothstep(-.06, .07, q.x)) * exp(-pow(q.y / .075, 2.0) - pow(max(-q.x, 0.0) / .06, 2.0) - max(q.x, 0.0) * 4.5) * 1.5;
    } else {
      float w = abs(r - 1.0), an = atan(d.y, d.x) - uRg.w, arc = pow(.5 + .5 * cos(an), 6.0);
      c = uRa * (exp(-w * 60.0) * .8 + exp(-w * 9.0) * .16) + uRb * exp(-w * 45.0) * arc * 1.2;
    }
  }
  o = vec4(c * uRg.y, 0.0);
}
