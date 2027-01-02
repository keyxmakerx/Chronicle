/**
 * hero_burst.js - what a piece leaves behind when it is dropped on the hero: a
 * painted burst in the piece's colour, and the chips that fall off as it is
 * carried.
 *
 * window.ChronicleHeroBurst:
 *   ready()                    loads the marks; called when a piece is lifted
 *   trail(x, y, tint, vx, vy)  a chip or two behind a moving piece
 *   burst(x, y, tint, size)    the drop
 *   tint(name or "#rrggbb")    { c: [hot, body, dark], kind, chip }
 *   css(rgb, alpha)            one of those colours for a style
 *
 * The burst is made of painted marks (cracks, spatter, dust, a brush stroke)
 * eaten away along a rough edge, so it reads as paint. Nothing plays unless
 * motion is full, and without WebGL only the chips do. Both canvases are made on
 * the first lift and the clock stops when nothing is left to draw.
 */
(function () {
  'use strict';

  // Colours are linear-ish and kept low, so a burst stays grim: hot core, body,
  // dark edge. kind picks the marks in the shader.
  var EL = {
    fire: { c: [[1, 0.62, 0.2], [0.78, 0.2, 0.03], [0.13, 0.03, 0.02]], kind: 0, chip: 'ember' },
    cold: { c: [[0.86, 0.95, 1], [0.3, 0.5, 0.66], [0.07, 0.13, 0.2]], kind: 1, chip: 'shard' },
    lightning: { c: [[0.95, 0.97, 1], [0.38, 0.55, 0.95], [0.06, 0.08, 0.2]], kind: 2, chip: 'spark' },
    acid: { c: [[0.78, 0.92, 0.3], [0.3, 0.48, 0.06], [0.06, 0.1, 0.02]], kind: 3, chip: 'drop' },
    poison: { c: [[0.7, 0.9, 0.36], [0.2, 0.42, 0.1], [0.04, 0.1, 0.04]], kind: 3, chip: 'drop' },
    corruption: { c: [[0.9, 0.3, 0.16], [0.2, 0.13, 0.15], [0.04, 0.02, 0.04]], kind: 4, chip: 'ash' },
    psychic: { c: [[0.88, 0.74, 1], [0.42, 0.22, 0.66], [0.09, 0.04, 0.16]], kind: 5, chip: 'spark' },
    sonic: { c: [[0.92, 0.92, 0.9], [0.42, 0.46, 0.5], [0.1, 0.11, 0.13]], kind: 5, chip: 'ash' },
    holy: { c: [[1, 0.93, 0.7], [0.8, 0.58, 0.2], [0.22, 0.13, 0.04]], kind: 6, chip: 'spark' },
    steel: { c: [[0.9, 0.92, 0.95], [0.36, 0.39, 0.43], [0.08, 0.09, 0.11]], kind: 7, chip: 'sliver' }
  };
  var GAMMA = 1.7, SIDE = 640, LIFE = 0.95;
  var HERE = document.currentScript ? document.currentScript.src : '';
  var MARKS = ['marks-a.webp', 'marks-b.webp'].map(function (f) { return HERE.replace(/js\/[^/]*$/, 'img/hands/') + f; });

  function css(c, a) { return 'rgba(' + c.map(function (v) { return Math.round(255 * Math.pow(Math.min(1, v), 1 / GAMMA)); }).join(',') + ',' + a + ')'; }
  function full() {
    var h = document.documentElement, m = h.getAttribute('data-motion');
    return m !== 'calm' && m !== 'off' && !h.classList.contains('nav-rm') && !h.hasAttribute('data-cz-reduce') &&
      !(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
  }

  // An entry's own colour as a burst: the colour for the body, and the marks of
  // whichever element sits nearest it on the wheel.
  var WHEEL = [[20, 'fire'], [48, 'holy'], [75, 'acid'], [150, 'poison'], [205, 'cold'], [245, 'lightning'], [300, 'psychic'], [340, 'corruption'], [361, 'fire']];
  function tint(of) {
    if (EL[of]) return EL[of];
    var m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(of || '');
    if (!m) return EL.steel;
    var s = [1, 2, 3].map(function (i) { return parseInt(m[i], 16) / 255; }), hi = Math.max.apply(null, s), lo = Math.min.apply(null, s), d = hi - lo;
    if (d < 0.08) return EL.steel;
    var hue = 60 * (hi === s[0] ? ((s[1] - s[2]) / d + 6) % 6 : hi === s[1] ? (s[2] - s[0]) / d + 2 : (s[0] - s[1]) / d + 4);
    var near = EL[WHEEL.filter(function (w) { return hue < w[0]; })[0][1]];
    var body = s.map(function (v) { return Math.pow(v / hi, GAMMA) * 0.75; });
    return { c: [body.map(function (v) { return 0.55 + v * 0.6; }), body, body.map(function (v) { return v * 0.16; })], kind: near.kind, chip: near.chip };
  }

  var FS = 'precision highp float;varying vec2 v;uniform float k,seed,kind;uniform vec3 hot,mid,low;uniform sampler2D A,B;' +
    'float h(vec2 p){p=fract(p*vec2(127.1,311.7));p+=dot(p,p+34.5);return fract(p.x*p.y);}' +
    'float n(vec2 p){vec2 i=floor(p),f=fract(p);f=f*f*(3.-2.*f);return mix(mix(h(i),h(i+vec2(1,0)),f.x),mix(h(i+vec2(0,1)),h(i+vec2(1,1)),f.x),f.y);}' +
    'float fb(vec2 p){return n(p)*.5+n(p*2.1+3.)*.28+n(p*4.3+7.)*.15+n(p*9.+1.)*.07;}' +
    'mat2 r(float a){float s=sin(a),c=cos(a);return mat2(c,-s,s,c);}' +
    'vec3 at(sampler2D t,vec2 p,float a,float s){vec2 q=r(a)*p/s*.5+.5;q+=(vec2(n(p*5.+seed),n(p*5.+seed+9.))-.5)*.03;vec2 o=step(vec2(.0),q)*step(q,vec2(1.));return texture2D(t,q).rgb*o.x*o.y;}' +
    'void main(){vec2 p=v;float R=length(p),e=1.-pow(1.-k,3.);float no=fb(p*3.5+seed);float m=0.,g=0.,a0=seed*6.28;' +
    'float grow=.42+.6*e;' +
    // dust or spatter all round: two copies at different turns and sizes
    'float dust=max(at(B,p,a0,grow).g,at(B,p,a0+2.4,grow*.8).g*.85);' +
    'float spat=max(at(B,p,a0+.4,grow*.95).r,max(at(B,p,a0+2.6,grow*.8).r,at(B,p,a0+4.5,grow*.9).r));' +
    'float crack=max(at(A,p,a0,grow*1.05).b,at(A,p,a0+1.9,grow*.7).b*.8);' +
    'float fork=max(at(A,p,a0,grow).r,at(A,p,a0+2.2,grow*.95).g);' +
    'float ring=smoothstep(.07,.0,abs(R-.86*e+(no-.5)*.12))*(1.-k);' +
    'if(kind<.5){m=max(dust*1.05,spat);g=spat*.35+smoothstep(.85,.05,R+(no-.5)*.5)*1.15;}' +
    'else if(kind<1.5){m=max(crack,dust*.5);g=crack;}' +
    'else if(kind<2.5){m=max(fork,dust*.28);g=fork*1.3;}' +
    'else if(kind<3.5){m=max(spat*1.1,dust*.45);g=spat*.5;}' +
    'else if(kind<4.5){m=max(dust*1.1,crack*.9);g=crack*smoothstep(.75,.1,R)*1.1-.1;}' +
    'else if(kind<5.5){float w=0.;for(int i=0;i<3;i++){float f=float(i);float q=e*1.05-f*.2;float wd=.012+.03*n(vec2(atan(p.y,p.x)*4.+f*7.,seed*8.));w=max(w,smoothstep(wd,.0,abs(R-q+(no-.5)*.24))*step(0.02,q)*(1.-q*.75));}m=max(w*1.3,dust*.62*(1.-R*.5));g=w*1.2;}' +
    'else if(kind<6.5){float an=atan(p.y,p.x);float ray=pow(n(vec2(an*11.+seed*9.,2.)),2.)*.8+pow(n(vec2(an*31.,seed)),3.)*.7;float fall=smoothstep(.95*e+.05,.0,R);m=max(ray*fall*1.15+fall*fall*.35,dust*.3);g=ray*fall*1.3+fall*fall*.5;}' +
    'else{vec2 q=r(-.55)*p;float st=at(B,vec2(q.x*.95,q.y*3.4),0.,1.05).b;float sweep=smoothstep(-1.1+2.6*e,-1.5+2.6*e,q.x);m=max(st*sweep,dust*.45);g=st*sweep*.55*smoothstep(.12,.0,abs(q.y));}' +
    // eaten away from the middle out, along rough paint edges
    'float cut=smoothstep(.0,1.,(k-.14)/.78);float eat=smoothstep(cut*1.25-.16,cut*1.25+.05,no*.75+m*.3+R*.22);' +
    'float al=smoothstep(.12,.5,m)*eat*smoothstep(1.,.8,R);' +
    'float edge=(1.-smoothstep(cut*1.25,cut*1.25+.16,no*.75+m*.3+R*.22))*step(.02,cut);' +
    // paint has its own light and shade: the marks' value, broken by noise, picks the tone
    'float gr=fb(p*9.+seed*3.)*.6+fb(p*22.+seed)*.4;float val=clamp(m*.55+(gr-.5)*1.5+(.5-R)*.95,0.,1.);' +
    'float heat=clamp(g*(.95-k*1.2)*smoothstep(.75,.1,R)+(gr-.55)*.7*(1.-k)+edge*.5,0.,1.);' +
    'vec3 col=mix(low,mid*.55,smoothstep(.08,.42,val));col=mix(col,mid*1.15,smoothstep(.42,.85,val));col=mix(col,hot,smoothstep(.5,.95,heat));' +
    'al=max(al,ring*.55);col=mix(col,mid*.8,ring*.5);' +
    'float core=smoothstep(.3,.0,R+(gr-.5)*.16)*pow(1.-min(k*2.8,1.),2.)*.9;col=mix(col,hot,core);al=max(al,core);' +
    'al*=smoothstep(1.,.82,k);col=pow(col,vec3(1./1.7));gl_FragColor=vec4(col*al,al);}';


  var canvas, gl, U = {}, drawn = false, dead = false, asked = false;
  var layer, pen, dpr = 1, burst = null, bits = [], raf = 0, last = 0;

  function picture(src) { return new Promise(function (ok, no) { var i = new Image(); i.onload = function () { ok(i); }; i.onerror = no; i.src = src; }); }
  function sheet(z) {
    var c = document.createElement('canvas');
    c.setAttribute('aria-hidden', 'true');
    c.style.cssText = 'position:fixed;left:0;top:0;pointer-events:none;display:none;z-index:' + z;
    document.body.appendChild(c);
    return c;
  }
  function build() {
    canvas = sheet(9400);
    canvas.width = canvas.height = SIDE;
    gl = canvas.getContext('webgl', { premultipliedAlpha: true, alpha: true });
    if (!gl) { dead = true; return; }
    canvas.addEventListener('webglcontextlost', function () { dead = true; canvas.style.display = 'none'; });
    var prog = gl.createProgram();
    [[gl.VERTEX_SHADER, 'attribute vec2 a;varying vec2 v;void main(){v=vec2(a.x,-a.y);gl_Position=vec4(a,0.,1.);}'], [gl.FRAGMENT_SHADER, FS]].forEach(function (x) {
      var sh = gl.createShader(x[0]);
      gl.shaderSource(sh, x[1]); gl.compileShader(sh); gl.attachShader(prog, sh);
    });
    gl.bindAttribLocation(prog, 0, 'a');
    gl.linkProgram(prog);
    if (!gl.getProgramParameter(prog, gl.LINK_STATUS)) { dead = true; return; }
    gl.useProgram(prog);
    gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
    gl.enableVertexAttribArray(0);
    gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);
    ['k', 'seed', 'kind', 'hot', 'mid', 'low', 'A', 'B'].forEach(function (n) { U[n] = gl.getUniformLocation(prog, n); });
    Promise.all(MARKS.map(picture)).then(function (pics) {
      pics.forEach(function (im, i) {
        gl.activeTexture(gl.TEXTURE0 + i);
        gl.bindTexture(gl.TEXTURE_2D, gl.createTexture());
        gl.pixelStorei(gl.UNPACK_COLORSPACE_CONVERSION_WEBGL, gl.NONE);
        gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGB, gl.RGB, gl.UNSIGNED_BYTE, im);
        [[gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE], [gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE], [gl.TEXTURE_MIN_FILTER, gl.LINEAR]].forEach(function (q) { gl.texParameteri(gl.TEXTURE_2D, q[0], q[1]); });
      });
      gl.uniform1i(U.A, 0); gl.uniform1i(U.B, 1);
      drawn = true;
    }).catch(function () { dead = true; });
  }
  function ready() {
    if (asked || !full()) return;
    asked = true;
    layer = sheet(9450);
    layer.style.width = '100vw'; layer.style.height = '100vh';
    pen = layer.getContext('2d');
    build();
  }

  // One clock for the burst and the chips.
  function tick(t) {
    raf = 0;
    var dt = Math.min(0.05, (t - last) / 1000 || 0.016);
    last = t;
    if (burst && !dead) {
      burst.t += dt;
      var k = Math.min(1, burst.t / LIFE);
      gl.viewport(0, 0, SIDE, SIDE); gl.clearColor(0, 0, 0, 0); gl.clear(gl.COLOR_BUFFER_BIT);
      if (k < 1) { gl.uniform1f(U.k, k); gl.drawArrays(gl.TRIANGLES, 0, 3); } else { burst = null; canvas.style.display = 'none'; }
    }
    pen.setTransform(dpr, 0, 0, dpr, 0, 0);
    pen.clearRect(0, 0, window.innerWidth, window.innerHeight);
    bits = bits.filter(function (b) { b.age += dt; return b.age < b.life; });
    bits.forEach(function (b) { move(b, dt); chip(b); });
    if (burst || bits.length) raf = requestAnimationFrame(tick); else layer.style.display = 'none';
  }
  function wake() {
    if (raf) return;
    dpr = Math.min(2, window.devicePixelRatio || 1);
    var w = Math.round(window.innerWidth * dpr), h = Math.round(window.innerHeight * dpr);
    if (layer.width !== w || layer.height !== h) { layer.width = w; layer.height = h; }
    layer.style.display = 'block';
    last = performance.now();
    raf = requestAnimationFrame(tick);
  }
  function move(b, dt) {
    b.vy += b.g * dt; b.vx *= 1 - 2.2 * dt; b.vy *= 1 - 1.4 * dt;
    b.x += b.vx * dt; b.y += b.vy * dt; b.rot += b.spin * dt;
  }
  function shape(points) { pen.beginPath(); points.forEach(function (p, i) { if (i) pen.lineTo(p[0], p[1]); else pen.moveTo(p[0], p[1]); }); pen.fill(); }
  function chip(b) {
    var q = b.age / b.life, s = b.s, along = b.kind === 'spark' || b.kind === 'sliver';
    pen.save();
    pen.globalAlpha = q < 0.15 ? q / 0.15 : Math.pow(1 - (q - 0.15) / 0.85, 1.4);
    pen.translate(b.x, b.y);
    pen.rotate(along ? Math.atan2(b.vy, b.vx) : b.rot);
    pen.fillStyle = css(q < 0.35 ? b.c[0] : b.c[1], 1);
    if (b.kind === 'ember' || b.kind === 'ash') shape([[-s, s * 0.3], [-s * 0.2, -s], [s, -s * 0.1], [s * 0.3, s * 0.8]]);
    else if (b.kind === 'shard') {
      shape([[-s * 0.5, s * 1.4], [0, -s * 2], [s * 0.55, s * 0.9]]);
      pen.fillStyle = css(b.c[1], 0.7);
      shape([[0, -s * 2], [s * 0.55, s * 0.9], [s * 0.05, s * 0.4]]);
    } else if (b.kind === 'drop') { pen.beginPath(); pen.ellipse(0, 0, s * 0.8, s * 1.2, 0, 0, 7); pen.fill(); }
    else shape([[-s * 3, 0], [0, -s * 0.45], [s * 1.6, 0], [0, s * 0.45]]);
    pen.restore();
  }
  function chips(x, y, E, n, speed, dx, dy) {
    for (var i = 0; i < n; i++) {
      var a = Math.random() * 6.283, v = speed * (0.35 + Math.random());
      bits.push({ x: x + (Math.random() - 0.5) * 14, y: y + (Math.random() - 0.5) * 14, vx: Math.cos(a) * v + dx, vy: Math.sin(a) * v + dy,
        g: E.chip === 'ember' ? -70 : E.chip === 'ash' ? 20 : 260, s: 1.6 + Math.random() * (E.chip === 'shard' ? 4 : 2.6), rot: a, spin: (Math.random() - 0.5) * 8,
        age: 0, life: 0.4 + Math.random() * 0.5, kind: E.chip, c: E.c });
    }
    wake();
  }

  window.ChronicleHeroBurst = {
    ready: ready, tint: tint, css: css,
    // More falls off the faster it goes.
    trail: function (x, y, of, vx, vy) {
      if (!asked || !full()) return;
      var sp = Math.min(1, Math.sqrt(vx * vx + vy * vy) / 900);
      if (Math.random() < 0.25 + sp) chips(x, y, tint(of), sp > 0.5 ? 2 : 1, 26, -vx * 0.12, -vy * 0.12);
    },
    burst: function (x, y, of, size) {
      if (!full()) return;
      ready();
      var E = tint(of), px = size || 380;
      if (drawn && !dead) {
        canvas.style.display = 'block';
        canvas.style.width = canvas.style.height = px + 'px';
        canvas.style.left = (x - px / 2) + 'px'; canvas.style.top = (y - px / 2) + 'px';
        gl.uniform1f(U.seed, Math.random()); gl.uniform1f(U.kind, E.kind);
        gl.uniform3fv(U.hot, E.c[0]); gl.uniform3fv(U.mid, E.c[1]); gl.uniform3fv(U.low, E.c[2]);
        burst = { t: 0 };
      }
      chips(x, y, E, 26, 330, 0, -60);
    }
  };
})();
