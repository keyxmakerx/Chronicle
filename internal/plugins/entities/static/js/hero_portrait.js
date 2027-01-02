/**
 * hero_portrait.js - a game system's picture of a hero, alive: smoke, fire and
 * light move inside a painted still (docs/system-hero-pictures.md).
 *
 * window.ChronicleHeroPortrait.show(box, picture) lays one small canvas over
 * the still image already in box. The still stays underneath, so a browser
 * without WebGL, a lost context or a picture without `motion` simply keeps it.
 * There is one canvas and one context for the whole page: the last box shown
 * has it. A change of picture in the same box burns from one into the other.
 *
 * Mounted as data-widget="hero-portrait" with the picture as JSON in
 * data-picture. It runs on the page's shared rest clock (MotionRest), at thirty
 * frames a second, only while it is on screen, and not at all under Calm, Off or
 * reduced motion.
 */
(function () {
  'use strict';

  var VS = 'attribute vec2 p;varying vec2 v;void main(){v=vec2(p.x*.5+.5,.5-p.y*.5);gl_Position=vec4(p,0.,1.);}';
  var FS = 'precision mediump float;varying vec2 v;uniform sampler2D a,b;uniform float t,k,rings,rain,n;uniform vec4 F[3],G[3],fog;uniform vec3 s1,s2;' +
    'float h(vec2 q){q=fract(q*vec2(123.34,345.45));q+=dot(q,q+34.345);return fract(q.x*q.y);}' +
    'float ns(vec2 q){vec2 i=floor(q),f=fract(q);f=f*f*(3.-2.*f);return mix(mix(h(i),h(i+vec2(1,0)),f.x),mix(h(i+vec2(0,1)),h(i+vec2(1,1)),f.x),f.y);}' +
    'float fb(vec2 q){return ns(q)*.55+ns(q*2.1+7.)*.3+ns(q*4.3+3.)*.15;}' +
    'vec3 spark(vec2 u,vec3 c,float side){vec3 o=vec3(0);for(int i=0;i<3;i++){float f=float(i),z=7.+f*4.;vec2 q=u*z;q.y+=t*(.5+f*.28);q.x+=sin(q.y*.9+f*2.+t*.4)*.35;vec2 d=floor(q),e=fract(q)-.5;float r=h(d+f*17.);if(r>.72){vec2 w=vec2(h(d+3.)-.5,h(d+9.)-.5)*.6;float l=length((e-w)*vec2(1.,.75));float tw=.55+.45*sin(t*(3.+r*5.)+r*40.);o+=c*smoothstep(.1,.0,l)*tw*(1.-f*.22);}}return o;}' +
    'void main(){vec2 u=(v-.5)*(.975+.012*sin(t*.35))+.5,w=vec2(0);' +
    'for(int i=0;i<3;i++){vec4 f=F[i];float m=f.w*smoothstep(f.z,0.,distance(u,f.xy));vec2 q=vec2(u.x*6.,u.y*5.+t*.55);w+=m*vec2(fb(q+vec2(t*.07,0.))-.5,(fb(q+11.)-.5)*1.25)*.085;}' +
    'vec2 c=u-vec2(.5,.36);float r=length(c);if(rings>.5)w+=normalize(c+1e-4)*sin(r*46.-t*1.5)*.0065*smoothstep(.17,.3,r);' +
    'vec3 x=texture2D(a,u+w).rgb;float lum=dot(x,vec3(.3,.55,.15));' +
    'float fl=.5*ns(vec2(t*2.3,1.))+.32*ns(vec2(t*5.1,4.))+.18*ns(vec2(t*11.,8.))-.42,g=0.;' +
    'for(int i=0;i<3;i++){vec4 f=G[i];g+=f.w*smoothstep(f.z,0.,distance(u,f.xy));}' +
    'x*=1.+g*fl*1.5*smoothstep(.06,.5,lum);' +
    'float sm=fb(vec2(u.x*3.-t*.06,u.y*3.4+t*.1))*fb(vec2(u.x*5.+t*.05,u.y*4.+t*.16+5.));x+=fog.rgb*fog.a*sm*.85*(.35+.65*u.y)*(1.-lum);' +
    'if(n>0.){vec3 sc=mix(s1,s2,smoothstep(.45,.55,u.x));x+=spark(u,sc,0.)*n*.85;}' +
    'if(rain>.5){for(int i=0;i<2;i++){float f=float(i);vec2 q=vec2(u.x*(26.+f*14.)+u.y*5.,u.y*(2.2+f)-t*(4.6+f*1.6));float z=h(floor(vec2(q.x,0.)+f*9.));float y=fract(q.y+z*7.);x+=s1*.2*step(.74,z)*smoothstep(.5,.0,abs(fract(q.x)-.5)*3.)*smoothstep(.0,.35,y)*smoothstep(.42,.36,y);}}' +
    'if(k<1.){float e=fb(u*5.)*.7+(1.-u.y)*.3,q=k*1.25-.12;vec3 o=texture2D(b,u).rgb;float m=smoothstep(q+.05,q-.05,e);x=mix(o,x,m)+s1*smoothstep(.07,0.,abs(e-q))*.9*(1.-k);}' +
    'gl_FragColor=vec4(x,1.);}';
  var SPOTS = 3, FRAME_MS = 30, CHANGE_MS = 900, PX = 260;

  var canvas, gl, uniforms = {}, textures = {};
  var dead = false; // no WebGL here, or its context was lost: stills only
  var shown = null, wanted = null, changedAt = 0, raf = 0, last = 0, seen = true;

  function quiet() {
    var d = document.documentElement, m = d.getAttribute('data-motion');
    return m === 'calm' || m === 'off' || d.getAttribute('data-view-motion') === 'calm' || d.hasAttribute('data-cz-reduce') ||
      !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
  }
  function seconds() { return window.MotionRest ? window.MotionRest.now() : performance.now() / 1000; }
  function resting() { return !!(window.MotionRest && window.MotionRest.still()); }

  function build() {
    var c = document.createElement('canvas');
    c.width = c.height = Math.min(2, window.devicePixelRatio || 1) * PX;
    c.setAttribute('aria-hidden', 'true');
    c.style.cssText = 'position:absolute;inset:0;width:100%;height:100%;object-fit:cover;border-radius:inherit;pointer-events:none';
    gl = c.getContext('webgl', { antialias: false, alpha: false, powerPreference: 'low-power' });
    if (!gl) { dead = true; return; }
    var prog = gl.createProgram();
    [[gl.VERTEX_SHADER, VS], [gl.FRAGMENT_SHADER, FS]].forEach(function (x) {
      var sh = gl.createShader(x[0]);
      gl.shaderSource(sh, x[1]); gl.compileShader(sh); gl.attachShader(prog, sh);
    });
    gl.linkProgram(prog);
    if (!gl.getProgramParameter(prog, gl.LINK_STATUS)) { dead = true; return; }
    gl.useProgram(prog);
    gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
    var at = gl.getAttribLocation(prog, 'p');
    gl.enableVertexAttribArray(at); gl.vertexAttribPointer(at, 2, gl.FLOAT, false, 0, 0);
    ['a', 'b', 't', 'k', 'rings', 'rain', 'n', 'F', 'G', 'fog', 's1', 's2'].forEach(function (n) { uniforms[n] = gl.getUniformLocation(prog, n); });
    gl.uniform1i(uniforms.a, 0); gl.uniform1i(uniforms.b, 1);
    c.addEventListener('webglcontextlost', function () { dead = true; c.remove(); });
    if (window.IntersectionObserver) {
      new IntersectionObserver(function (e) { seen = e[e.length - 1].isIntersecting; wake(); }).observe(c);
    }
    document.addEventListener('visibilitychange', wake);
    if (window.MotionRest) window.MotionRest.onWake(wake);
    // Calm can be chosen, and taken back, while the picture is up.
    new MutationObserver(function () { if (!shown || !canvas.parentNode) return; canvas.hidden = quiet(); wake(); })
      .observe(document.documentElement, { attributes: true, attributeFilter: ['data-motion', 'data-view-motion', 'data-cz-reduce'] });
    canvas = c;
  }

  function load(url, done) {
    if (textures[url]) { done(); return; }
    var img = new Image();
    img.onload = function () {
      if (dead) return;
      var t = textures[url] = gl.createTexture();
      // Unit 0 is the picture on show, so a texture is filled on a spare one.
      gl.activeTexture(gl.TEXTURE2); gl.bindTexture(gl.TEXTURE_2D, t);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGB, gl.RGB, gl.UNSIGNED_BYTE, img);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
      done();
    };
    img.src = url;
  }

  function spots(list) {
    var out = [];
    for (var i = 0; i < SPOTS; i++) out = out.concat((list && list[i]) || [0, 0, 0.001, 0]);
    return new Float32Array(out);
  }

  function dress(pic, was) {
    var m = pic.motion, spark = m.spark || [0, 0, 0];
    gl.activeTexture(gl.TEXTURE1); gl.bindTexture(gl.TEXTURE_2D, textures[was] || textures[pic.url]);
    gl.activeTexture(gl.TEXTURE0); gl.bindTexture(gl.TEXTURE_2D, textures[pic.url]);
    gl.uniform4fv(uniforms.F, spots(m.drift)); gl.uniform4fv(uniforms.G, spots(m.glow));
    gl.uniform4fv(uniforms.fog, m.fog || [0, 0, 0, 0]);
    gl.uniform3fv(uniforms.s1, spark); gl.uniform3fv(uniforms.s2, m.spark2 || spark);
    gl.uniform1f(uniforms.n, m.sparks || 0);
    gl.uniform1f(uniforms.rings, m.rings ? 1 : 0); gl.uniform1f(uniforms.rain, m.rain ? 1 : 0);
  }

  function running() { return canvas && !dead && shown && canvas.isConnected && seen && !document.hidden && !quiet(); }
  function draw(ts) {
    gl.viewport(0, 0, canvas.width, canvas.height);
    // The shader's float is small on some phones, so the clock wraps.
    gl.uniform1f(uniforms.t, seconds() % 600);
    gl.uniform1f(uniforms.k, Math.min(1, (ts - changedAt) / CHANGE_MS));
    gl.drawArrays(gl.TRIANGLES, 0, 3);
  }
  function frame(ts) {
    raf = 0;
    if (!running()) return;
    if (ts - last >= FRAME_MS) {
      last = ts;
      draw(ts);
      api.frames++;
    }
    if (!resting() || ts - changedAt < CHANGE_MS) raf = requestAnimationFrame(frame);
  }
  function wake() { if (!raf && running()) raf = requestAnimationFrame(frame); }

  function place(box) {
    if (getComputedStyle(box).position === 'static') box.style.position = 'relative';
    canvas.hidden = quiet();
    // A canvas nothing is drawn on yet is black, so it arrives with its picture.
    if (canvas.parentNode !== box) { if (!canvas.hidden) draw(performance.now()); box.appendChild(canvas); }
    wake();
  }

  function hide(box) { if (canvas && (!box || box.contains(canvas))) canvas.remove(); }

  function show(box, pic) {
    wanted = pic && pic.motion ? pic.url : null;
    if (!wanted) { hide(box); return; }
    if (!canvas && !dead) build();
    if (dead) return;
    if (shown === pic.url) { place(box); return; }
    // The old picture must not sit over the new still while it loads.
    load(pic.url, function () {
      if (wanted !== pic.url || !box.isConnected) return;
      var was = canvas.parentNode === box || api.keep ? shown : null;
      shown = pic.url;
      dress(pic, was);
      changedAt = was ? performance.now() : -CHANGE_MS;
      place(box);
    });
  }

  // keep: a page that redraws its box sets it, so a change still burns across.
  var api = window.ChronicleHeroPortrait = { show: show, hide: hide, frames: 0, keep: false };

  if (window.Chronicle && window.Chronicle.register) {
    window.Chronicle.register('hero-portrait', {
      init: function (el, config) {
        var pic = config && config.picture;
        try { if (typeof pic === 'string') pic = JSON.parse(pic); } catch (e) { return; }
        show(el, pic);
      },
      destroy: function (el) { hide(el); }
    });
  }
})();
