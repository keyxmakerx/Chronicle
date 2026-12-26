// The maelstrom: black water wells up over the table, turns, and drags the 1 round and under.
import { registerCrit } from '../engine.js';
import { stage, echoStage, rnd, T, smooth, spray, spriteTex, tintDie, shadeDie, hump, clamp01, shade } from './stage3d.js';
import { V } from './bodies.js';
var VS = `
  uniform float uT, uH, uS, uR, uSpin, uFun; varying vec3 vW; varying vec2 vP; varying vec3 vN; varying float vH;
  float h2(vec2 p){ return fract(sin(dot(p, vec2(127.1,311.7))) * 43758.5); }
  float hgt(vec2 p){ float r = length(p), a = atan(p.y, p.x), e = 1.0 - smoothstep(uR * .72, uR, r + .35 * sin(a * 3.0 + uT * .7) + .25 * sin(a * 5.0 - uT));
    float arm = sin(a * 3.0 + uSpin + 5.5 * log(max(r, .25)) ), w = .055 * sin(p.x * 3.1 + uT * 2.3) + .05 * sin(p.y * 3.7 - uT * 2.0 + p.x) + .03 * sin((p.x - p.y) * 6.0 + uT * 3.4);
    float y = uH * e * (1.0 + .10 * arm * smoothstep(.3, 1.2, r) * uFun) + w * e * min(uH * 2.0, 1.0) - uFun * 1.02 * exp(-r * r / .62) - uFun * .34 * exp(-r * r / 3.4);
    y += .22 * uH * exp(-pow((r - uR * .74) / .35, 2.0)); return max(y, .0); }
  void main(){ vec2 p = position.xz; vP = p; float y = hgt(p), d = .03; vec3 n = normalize(vec3(hgt(p - vec2(d, 0)) - hgt(p + vec2(d, 0)), 2.0 * d, hgt(p - vec2(0, d)) - hgt(p + vec2(0, d))));
    vN = n; vH = y; vec4 w = modelMatrix * vec4(p.x, y + .004, p.y, 1.0); vW = w.xyz; gl_Position = projectionMatrix * viewMatrix * w; }`;
var FS = `
  uniform float uT, uH, uS, uR, uSpin, uFun, uK, uLit; varying vec3 vW; varying vec2 vP; varying vec3 vN; varying float vH;
  float h2(vec2 p){ return fract(sin(dot(p, vec2(127.1,311.7))) * 43758.5); }
  float ns(vec2 p){ vec2 i = floor(p), f = fract(p); f = f * f * (3.0 - 2.0 * f); return mix(mix(h2(i), h2(i + vec2(1,0)), f.x), mix(h2(i + vec2(0,1)), h2(i + vec2(1,1)), f.x), f.y); }
  float fb(vec2 p){ return ns(p) * .5 + ns(p * 2.1 + 7.0) * .28 + ns(p * 4.3 + 3.0) * .15 + ns(p * 8.7) * .07; }
  // Foam noise read in a frame that winds up toward the middle; two copies cross-fade so it never smears.
  float foam(vec2 p, float ph){ float r = length(p), c = fract(ph), a = c * uFun * 3.4 / (.35 + r) , s = sin(a), k = cos(a); vec2 q = mat2(k, -s, s, k) * p; return fb(q * 3.9 + floor(ph) * 5.3 + vec2(0, uT * .08)); }
  void main(){ float r = length(vP), a = atan(vP.y, vP.x); if (vH < .008 * uH + .004 && r > uR * .5) discard;
    float ph = uT * .55, f0 = foam(vP, ph), f1 = foam(vP, ph + .5), w = abs(fract(ph) * 2.0 - 1.0), f = mix(f0, f1, w);
    vec3 n = vN; float e = .012; vec2 q = vP * 5.0 + uT * vec2(.5, .3); n = normalize(n + vec3(ns(q + vec2(e * 30.0, 0)) - ns(q - vec2(e * 30.0, 0)), 0.0, ns(q + vec2(0, e * 30.0)) - ns(q - vec2(0, e * 30.0))) * .55);
    vec3 v = normalize(cameraPosition - vW), L1 = normalize(vec3(-.5, .55, -.65)), L2 = normalize(vec3(.75, .4, .35));
    float fr = pow(1.0 - max(dot(n, v), 0.0), 3.0), sp = pow(max(dot(reflect(-L1, n), v), 0.0), 60.0), s2 = pow(max(dot(reflect(-L2, n), v), 0.0), 26.0), df = max(dot(n, L1), 0.0);
    float th = clamp(vH / .9, 0.0, 1.0); vec3 deep = vec3(.002, .012, .020), mid = vec3(.004, .045, .058), lite = vec3(.02, .16, .17);
    float slope = 1.0 - n.y; vec3 c = mix(mid, deep, th) + lite * (df * .30 + slope * .55);
    c = mix(c, vec3(.0), .85 * uFun * exp(-r * r / .30));
    c += vec3(.16, .26, .34) * fr * .9 + vec3(.75, .9, 1.0) * sp * .9 * uLit + vec3(.20, .42, .5) * s2 * .35;
    // Foam: on the arms, the lip of the hole and the outer edge where the water runs thin.
    float arm = .5 + .5 * sin(a * 3.0 + uSpin + 5.5 * log(max(r, .25))), ed = 1.0 - smoothstep(.05, .34, vH), fm = smoothstep(.60, .80, f + .20 * pow(arm, 3.0) * uFun + .20 * ed - .03) * (.45 + .55 * uFun) + .55 * smoothstep(.45, .7, f) * exp(-pow((r - .95) / .22, 2.0)) * uFun;
    fm = clamp(fm, 0.0, 1.0) * smoothstep(.15, .8, r + (1.0 - uFun)); c = mix(c, vec3(.30, .44, .47) * (.40 + .85 * df), fm * .78);
    float al = clamp(max(mix(.55, 1.0, smoothstep(.05, .6, vH)), 1.0 - smoothstep(.8, 1.6, r)) * max(smoothstep(.0, .10, vH), 1.0 - smoothstep(.8, 1.6, r)) + fm * .2, 0.0, 1.0) * uK; gl_FragColor = vec4(c, al); }`;
var E0 = 1.0, BEAT = E0 + .9, SP = 3.1;
function spinAt(t) { return SP * (t - E0) * smooth(E0, E0 + 1.6, t); }
var mael = stage({ reach: 60, slow: 1, sub: 'THE MAELSTROM', color: '#a8dce0', ink: '#d8ffff', fumble: true, key: '#a8d8ff', e0: E0, dark: .9, life: 9.6, build: function (x) {
  var c = x.c, s = x.s, g = new T.RingGeometry(.001, 6.4, 220, 90); g.rotateX(-Math.PI / 2);
  var U = { uT: { value: 0 }, uH: { value: 0 }, uS: { value: s }, uR: { value: 1 }, uSpin: { value: 0 }, uFun: { value: 0 }, uK: { value: 1 }, uLit: { value: 1 } };
  var m = x.add(new T.Mesh(g, new T.ShaderMaterial({ uniforms: U, vertexShader: VS, fragmentShader: FS, transparent: true, depthWrite: true }))); m.scale.setScalar(s); m.position.set(c.x, 0, c.z); m.frustumCulled = false; m.renderOrder = 3; x.st._sea = { U: U, c: c, s: s };
  var sh = x.add(shade(15 * s, '#000406')); sh.position.set(c.x, .002, c.z); var a0 = 2.4, cool = x.add(new T.PointLight('#5ad0e0', 0, 14 * s, 1));
  return function (x) {
    var t = x.t, e = x.e, rise = smooth(.05, E0 + .9, t), drain = smooth(x.LIFE - 2.3, x.LIFE - .5, t), fun = smooth(E0 + .1, E0 + 1.5, t) * (1 - smooth(x.LIFE - 3.0, x.LIFE - 2.0, t));
    U.uT.value = t; U.uH.value = .92 * rise * (1 - drain); U.uR.value = .9 + 4.3 * smooth(0, E0 + 1.5, t) - 2.2 * drain; U.uSpin.value = -2.6 * t; U.uFun.value = fun; U.uK.value = 1 - smooth(x.LIFE - .7, x.LIFE - .1, t);
    // Lifted off its feet, flung round in a closing circle, then pulled down the throat and turned over in the deep.
    var fl = smooth(.35, E0 + .5, t), R = 1.75 * s * smooth(E0, E0 + 1.0, t) * (1 - smooth(E0 + 1.7, E0 + 3.5, t)), a = a0 + 2.3 * Math.max(0, t - E0) + 1.2 * Math.pow(Math.max(0, t - E0 - 1), 1.5), sink = smooth(E0 + 2.6, E0 + 4.0, t), up = smooth(x.LIFE - 2.6, x.LIFE - 1.6, t);
    var d = x.die.group, y = x.rest + .72 * s * fl + .07 * s * Math.sin(t * 5) * fl; y -= (3.0 * s) * sink * (1 - up) + .72 * s * smooth(x.LIFE - 2.2, x.LIFE - .9, t) * 1; if (sink > 0) y -= .1 * s * sink * (1 - up); y = sink > 0 ? y : Math.max(y, x.rest);
    d.position.set(c.x + Math.cos(a) * R, y, c.z + Math.sin(a) * R); var tip = .42 * fl * (1 - smooth(x.LIFE - 2.6, x.LIFE - 1.2, t)), ax = V(-Math.sin(a + 1), 0, Math.cos(a + 1));
    d.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromAxisAngle(ax, tip * (.6 + .4 * Math.sin(t * 3.3)) + 6.283 * smooth(E0 + 2.8, E0 + 4.6, t))).premultiply(new T.Quaternion().setFromAxisAngle(V(0, 1, 0), -6.283 * smooth(E0, E0 + 4.6, t)));
    shadeDie(x.die, 1 - .45 * sink * (1 - .4 * up)); tintDie(x.die, '#0a4a50', .25 * sink); sh.material.opacity = .5 * x.night; cool.position.set(c.x, 2.2 * s, c.z); cool.intensity = 10 * x.night * (1 - .5 * sink); x.key.position.set(c.x - 3.5 * s, 5 * s, c.z - 4 * s); x.key.intensity = 70 * x.night;
    if (e > 0) x.once('a', function () { [0, .5, 1, 1.5, 2, 2.5].forEach(function (dl) { x.fx(spray(x.st, { n: 46, colors: ['#d8f0f0', '#8ac8cc', '#ffffff'], size: s * .05, life: [.4, 1.0], drag: .8, g: 12, blend: 'normal', spawn: function (j, r) { var q = r() * 6.283, R0 = (1.2 + r() * 3.6) * s, v = (1 + r() * 2) * s; return { p: [c.x + Math.cos(q) * R0, .95 * s, c.z + Math.sin(q) * R0], v: [-Math.sin(q) * v * 1.6, (1.4 + r() * 2.8) * s, Math.cos(q) * v * 1.6], delay: dl + r() * .5 }; } })); }); });
    if (e > 3.6) x.once('p', function () { x.fx(spray(x.st, { n: 90, colors: ['#d8f0f0', '#8ac8cc'], size: s * .06, life: [.5, 1.2], drag: .8, g: 12, blend: 'normal', spawn: function (j, r) { var q = r() * 6.283, v = r() * 2.2 * s; return { p: [c.x, .6 * s, c.z], v: [Math.cos(q) * v, (3 + r() * 4.5) * s, Math.sin(q) * v] }; } })); });
  };
} });
var maelEcho = echoStage(function (x) {
  var s = x.s, tn = .5, near = clamp01((5.6 * x.gs - x.dist) / (1.6 * x.gs)), a0 = Math.atan2(x.p0.z - x.gc.z, x.p0.x - x.gc.x), l = x.add(new T.PointLight('#5ad0e0', 0, 5 * s, 1.2));
  [.5, -.5].forEach(function (q) { var m = 1e9; for (var u = 0; u <= 1; u += .1) { var X = x.gc.x + Math.cos(a0 + q * u) * x.dist, Z = x.gc.z + Math.sin(a0 + q * u) * x.dist; x.st.dice.forEach(function (d) { if (d !== x.die && d !== x.from && !d._sea) m = Math.min(m, Math.hypot(X - d.group.position.x, Z - d.group.position.z)); }); } if (q > 0) tn = m > 1.95 * s ? .5 : 0; else if (!tn && m > 1.95 * s) tn = -.5; });
  // Dice inside the water ride it a little way round; all turn by the same angle, so none meet.
  return function (x) { var t = x.t, fl = smooth(0, .8, t) * (1 - smooth(4.4, 5.6, t)), a = a0 + tn * smooth(.2, 4.6, t) * near, d = x.die.group; d.position.set(x.gc.x + Math.cos(a) * x.dist, x.rest + (.5 * near * s + .08 * s * Math.sin(t * 4 + x.order)) * fl, x.gc.z + Math.sin(a) * x.dist);
    d.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromAxisAngle(x.side, (.16 + .16 * Math.sin(t * 3.1 + x.order * 2)) * fl)).premultiply(new T.Quaternion().setFromAxisAngle(V(0, 1, 0), -.7 * smooth(.2, 4.6, t))); shadeDie(x.die, 1 - .3 * fl); l.position.set(d.position.x, 2 * s, d.position.z); l.intensity = 6 * fl; };
}, BEAT);
registerCrit('maelstrom', { name: 'The maelstrom', kind: 'fail', what: 'Black water wells up over the table and turns, and drags the 1 round and under.', fx: mael, beat: BEAT, peak: BEAT + 2, echo: maelEcho, echoWhat: 'The water lifts this die too and carries it a little way round.' });
