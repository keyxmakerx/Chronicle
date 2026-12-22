// core.js: the effects engine's core (window.FX). The small WebGL2 layer
// every effect draws through: programs, float render targets, a multi-level
// bloom, a film finish, and the noise functions. One copy, so a change to the
// finish changes every effect. static/js/fx/fx.ai.md is the guide.
(function (root) {
  'use strict';

  var VS = '#version 300 es\nout vec2 uv;void main(){vec2 p=vec2(float((gl_VertexID<<1)&2),float(gl_VertexID&2));uv=p;gl_Position=vec4(p*2.-1.,0.,1.);}';
  var HEAD = '#version 300 es\nprecision highp float;precision highp sampler2D;in vec2 uv;out vec4 o;\n';

  // Gradient noise and friends. Gradient noise has no lattice squares, which
  // is the blotchy look value noise gives when it is scaled up.
  var NOISE = [
    'float hash12(vec2 p){vec3 q=fract(vec3(p.xyx)*.1031);q+=dot(q,q.yzx+33.33);return fract((q.x+q.y)*q.z);}',
    'vec2 hash22(vec2 p){vec3 q=fract(vec3(p.xyx)*vec3(.1031,.1030,.0973));q+=dot(q,q.yzx+33.33);return fract((q.xx+q.yz)*q.zy);}',
    'float gnoise(vec2 p){vec2 i=floor(p),f=fract(p);vec2 u=f*f*f*(f*(f*6.-15.)+10.);',
    ' float a=dot(hash22(i)*2.-1.,f),b=dot(hash22(i+vec2(1,0))*2.-1.,f-vec2(1,0));',
    ' float c=dot(hash22(i+vec2(0,1))*2.-1.,f-vec2(0,1)),d=dot(hash22(i+vec2(1,1))*2.-1.,f-vec2(1,1));',
    ' return mix(mix(a,b,u.x),mix(c,d,u.x),u.y)*1.4;}',
    'float fbm(vec2 p){float a=.5,s=0.;mat2 m=mat2(1.6,1.2,-1.2,1.6);for(int i=0;i<5;i++){s+=a*gnoise(p);p=m*p+17.3;a*=.5;}return s;}',
    'float fbm3(vec2 p){float a=.5,s=0.;mat2 m=mat2(1.6,1.2,-1.2,1.6);for(int i=0;i<3;i++){s+=a*gnoise(p);p=m*p+17.3;a*=.5;}return s;}',
    // Heat to colour: each channel rises at its own rate, so cool is deep red,
    // warm is orange and hot rolls through yellow to white.
    'vec3 heatRamp(float h){h=max(h,0.);return vec3(1.6*h,1.25*h*h*h,1.1*pow(h,7.))+vec3(.5,.02,0.)*smoothstep(0.,.25,h)*(1.-smoothstep(.25,.7,h));}',
    ''
  ].join('\n');

  function FX(canvas, opts) {
    opts = opts || {};
    // alpha: an effect laid over a page leaves it showing through, so the
    // canvas carries premultiplied alpha and the finish writes it.
    var gl = canvas.getContext('webgl2', { alpha: !!opts.alpha, premultipliedAlpha: true, antialias: false, depth: false, preserveDrawingBuffer: !!opts.keep, powerPreference: 'high-performance' });
    if (!gl) throw new Error('This browser has no WebGL2.');
    this.gl = gl; this.canvas = canvas;
    this.float = !!gl.getExtension('EXT_color_buffer_float') || !!gl.getExtension('EXT_color_buffer_half_float');
    gl.getExtension('OES_texture_float_linear');
    this.vs = this._sh(gl.VERTEX_SHADER, VS);
    this.vao = gl.createVertexArray();
    this._bloom = null;
    this.progs = {};
    // Set by FXStage when the canvas is shared: the corner this effect may draw to.
    this.view = null;
  }
  FX.NOISE = NOISE; FX.HEAD = HEAD;

  FX.prototype._sh = function (type, src) {
    var gl = this.gl, s = gl.createShader(type);
    gl.shaderSource(s, src); gl.compileShader(s);
    if (!gl.getShaderParameter(s, gl.COMPILE_STATUS)) {
      var log = gl.getShaderInfoLog(s);
      throw new Error('Shader: ' + log + '\n' + src.split('\n').map(function (l, i) { return (i + 1) + ': ' + l; }).join('\n'));
    }
    return s;
  };
  // A fragment program over the whole target; with vs it is a custom pair.
  FX.prototype.prog = function (fs, vs) {
    var gl = this.gl, p = gl.createProgram();
    gl.attachShader(p, vs ? this._sh(gl.VERTEX_SHADER, vs) : this.vs);
    gl.attachShader(p, this._sh(gl.FRAGMENT_SHADER, vs ? fs : HEAD + fs));
    gl.linkProgram(p);
    if (!gl.getProgramParameter(p, gl.LINK_STATUS)) throw new Error('Link: ' + gl.getProgramInfoLog(p));
    return { p: p, loc: {} };
  };
  FX.prototype.tex = function (w, h, o) {
    o = o || {};
    var gl = this.gl, t = gl.createTexture();
    gl.bindTexture(gl.TEXTURE_2D, t);
    var f = o.filter === 'nearest' ? gl.NEAREST : gl.LINEAR, wr = o.repeat ? gl.REPEAT : gl.CLAMP_TO_EDGE;
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, f); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, f);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, wr); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, wr);
    if (o.source) gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, o.source);
    else if (o.bytes) gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, w, h, 0, gl.RGBA, gl.UNSIGNED_BYTE, null);
    else gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA16F, w, h, 0, gl.RGBA, gl.HALF_FLOAT, null);
    return t;
  };
  FX.prototype.target = function (w, h, o) {
    var gl = this.gl; w = Math.max(1, Math.round(w)); h = Math.max(1, Math.round(h));
    var t = { w: w, h: h, tex: this.tex(w, h, o), fbo: gl.createFramebuffer() };
    gl.bindFramebuffer(gl.FRAMEBUFFER, t.fbo);
    gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, t.tex, 0);
    gl.clearColor(0, 0, 0, 0); gl.clear(gl.COLOR_BUFFER_BIT);
    return t;
  };
  FX.prototype.pair = function (w, h, o) {
    var a = this.target(w, h, o), b = this.target(w, h, o);
    return { w: a.w, h: a.h, read: a, write: b, swap: function () { var x = this.read; this.read = this.write; this.write = x; } };
  };
  FX.prototype.use = function (pr, target, u) {
    var gl = this.gl, unit = 0;
    gl.bindFramebuffer(gl.FRAMEBUFFER, target ? target.fbo : null);
    var v = this.view;
    gl.viewport(0, 0, target ? target.w : v ? v.w : gl.drawingBufferWidth, target ? target.h : v ? v.h : gl.drawingBufferHeight);
    gl.useProgram(pr.p); gl.bindVertexArray(this.vao);
    for (var k in u) {
      var l = pr.loc[k]; if (l === undefined) l = pr.loc[k] = gl.getUniformLocation(pr.p, k);
      if (l === null) continue;
      var v = u[k];
      if (typeof v === 'number') gl.uniform1f(l, v);
      else if (v instanceof WebGLTexture || (v && v.tex)) {
        gl.activeTexture(gl.TEXTURE0 + unit); gl.bindTexture(gl.TEXTURE_2D, v.tex || v); gl.uniform1i(l, unit++);
      } else if (v.length === 2) gl.uniform2fv(l, v);
      else if (v.length === 3) gl.uniform3fv(l, v);
      else if (v.length === 4) gl.uniform4fv(l, v);
    }
  };
  FX.prototype.draw = function (pr, target, u) {
    this.use(pr, target, u);
    this.gl.disable(this.gl.BLEND);
    this.gl.drawArrays(this.gl.TRIANGLES, 0, 3);
  };

  // Bloom the way film and modern games do it: no brightness cut-off, the
  // picture is shrunk through several levels and added back, so a bright
  // core carries a wide soft halo and a tight one at once.
  var DOWN = 'uniform sampler2D s;uniform vec2 px;void main(){' +
    'vec3 a=texture(s,uv+px*vec2(-2,2)).rgb,b=texture(s,uv+px*vec2(0,2)).rgb,c=texture(s,uv+px*vec2(2,2)).rgb;' +
    'vec3 d=texture(s,uv+px*vec2(-2,0)).rgb,e=texture(s,uv).rgb,f=texture(s,uv+px*vec2(2,0)).rgb;' +
    'vec3 g=texture(s,uv+px*vec2(-2,-2)).rgb,h=texture(s,uv+px*vec2(0,-2)).rgb,i=texture(s,uv+px*vec2(2,-2)).rgb;' +
    'vec3 j=texture(s,uv+px*vec2(-1,1)).rgb,k=texture(s,uv+px*vec2(1,1)).rgb,l=texture(s,uv+px*vec2(-1,-1)).rgb,m=texture(s,uv+px*vec2(1,-1)).rgb;' +
    'o=vec4(e*.125+(a+c+g+i)*.03125+(b+d+f+h)*.0625+(j+k+l+m)*.125,1.);}';
  var UP = 'uniform sampler2D s;uniform vec2 px;uniform float r;void main(){vec2 d=px*r;' +
    'vec3 c=texture(s,uv).rgb*4.;c+=(texture(s,uv+vec2(d.x,0)).rgb+texture(s,uv-vec2(d.x,0)).rgb+texture(s,uv+vec2(0,d.y)).rgb+texture(s,uv-vec2(0,d.y)).rgb)*2.;' +
    'c+=texture(s,uv+d).rgb+texture(s,uv-d).rgb+texture(s,uv+vec2(d.x,-d.y)).rgb+texture(s,uv+vec2(-d.x,d.y)).rgb;o=vec4(c/16.,1.);}';
  FX.prototype.bloom = function (src, levels) {
    var gl = this.gl, B = this._bloom;
    if (!B || B.w !== src.w || B.h !== src.h) {
      B = this._bloom = { w: src.w, h: src.h, mips: [], down: this.prog(DOWN), up: this.prog(UP) };
      var w = src.w, h = src.h;
      for (var i = 0; i < (levels || 6); i++) { w = Math.max(2, w / 2); h = Math.max(2, h / 2); B.mips.push(this.target(w, h)); }
    }
    var from = src, n = B.mips.length, i2;
    for (i2 = 0; i2 < n; i2++) {
      this.draw(B.down, B.mips[i2], { s: from, px: [1 / from.w, 1 / from.h] });
      from = B.mips[i2];
    }
    for (i2 = n - 1; i2 > 0; i2--) {
      this.use(B.up, B.mips[i2 - 1], { s: B.mips[i2], px: [1 / B.mips[i2].w, 1 / B.mips[i2].h], r: 1 });
      gl.enable(gl.BLEND); gl.blendFunc(gl.ONE, gl.ONE);
      gl.drawArrays(gl.TRIANGLES, 0, 3); gl.disable(gl.BLEND);
    }
    return B.mips[0];
  };

  // The finish: bloom mixed in, a soft lens fringe toward the edges, a film
  // curve that rolls bright colour to white instead of clipping it, a
  // vignette, and grain that moves, which hides banding in dark gradients.
  // With keepA the picture is premultiplied over a page: its alpha is kept,
  // widened by the bloom so a glow shows over the page, and grain and colour
  // never exceed it. Capping each colour by itself turns a faint glow's edge
  // green or grey, so with hue the alpha rises to meet the colour instead.
  var FINISH = NOISE + 'uniform sampler2D s,b;uniform float bloom,grain,fringe,vig,t,expo,keepA,hue;uniform vec2 res;' +
    'vec3 film(vec3 x){x*=expo;vec3 a=x*(2.51*x+.03),c=x*(2.43*x+.59)+.14;return clamp(a/c,0.,1.);}' +
    'void main(){vec2 c=uv-.5;float r2=dot(c,c);vec2 off=c*r2*fringe;' +
    'vec3 col=vec3(texture(s,uv+off).r,texture(s,uv).g,texture(s,uv-off).b);' +
    'vec3 bl=vec3(texture(b,uv+off).r,texture(b,uv).g,texture(b,uv-off).b);' +
    'col=col+bl*bloom;col*=1.-vig*smoothstep(.15,.85,r2*1.6);' +
    'col=film(col);float lum=dot(col,vec3(.3,.6,.1));col=mix(vec3(lum),col,1.08);' +
    'float A=1.;if(keepA>.5){A=clamp(texture(s,uv).a+dot(bl,vec3(.3,.6,.1))*bloom*2.,0.,1.);}' +
    'col=pow(max(col,0.),vec3(1./2.2));float g=hash12(gl_FragCoord.xy+fract(t*7.13)*371.)-.5;col+=g*grain*(1.-lum*.5)*A;' +
    'if(hue>.5){col=max(col,0.);A=max(A,max(col.r,max(col.g,col.b)));}o=vec4(min(max(col,0.),vec3(A)),A);}';
  FX.prototype.finish = function (hdr, o) {
    o = o || {};
    if (!this._fin) this._fin = this.prog(FINISH);
    var bl = this.bloom(hdr);
    this.draw(this._fin, o.target || null, {
      s: hdr, b: bl, bloom: o.bloom === undefined ? 0.5 : o.bloom, grain: o.grain === undefined ? 0.03 : o.grain,
      fringe: o.fringe === undefined ? 0.012 : o.fringe, vig: o.vig === undefined ? 0.55 : o.vig, t: o.t || 0,
      expo: o.expo || 1, keepA: o.alpha ? 1 : 0, hue: o.hue ? 1 : 0, res: [hdr.w, hdr.h]
    });
  };

  // Whether this browser can run the engine at all. An effect asks before it
  // builds anything, and plays its stand-in when the answer is no.
  // The answer is kept, and the context it took to find out is given back:
  // a browser allows only a handful at once.
  var can = null;
  FX.can = function () {
    if (can !== null) return can;
    try {
      var gl = root.WebGL2RenderingContext && document.createElement('canvas').getContext('webgl2', { failIfMajorPerformanceCaveat: true });
      can = !!gl; var lose = gl && gl.getExtension('WEBGL_lose_context'); if (lose) lose.loseContext();
    } catch (e) { can = false; }
    return can;
  };
  // 'off', 'calm' or 'full', from the device setting and Chronicle's own
  // motion choices, read the way the crafting bench and the sky read them.
  // Off shows a still, calm waits to be asked, full plays.
  FX.mode = function (el, reduce) {
    if (el.getAttribute('data-motion') === 'off') return 'off';
    if (reduce || el.getAttribute('data-motion') === 'calm' || el.getAttribute('data-view-motion') === 'calm' || el.hasAttribute('data-cz-reduce')) return 'calm';
    return 'full';
  };

  root.FX = FX;
})(typeof window !== 'undefined' ? window : globalThis);
