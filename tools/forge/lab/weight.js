// weight.js: coins and gems poured onto a counter. Where each one is comes
// from bodies.js; this file only draws them, and hangs a shadow, a glint, a
// few sparks, a sound and a small shake on what the bodies report.
(function (root) {
  'use strict';
  var CAP = 44, SPARKS = 160;
  var BG = FX.NOISE + [
    'uniform float t,floorY;uniform vec2 res,shake;',
    'float wood(vec2 p){float id=floor(p.y*4.2);return fbm(vec2(p.x*2.2+id*13.7,p.y*38.))*.5+.5;}',
    'void main(){float asp=res.x/res.y;vec2 p=(uv-.5)*vec2(asp,1.)-shake;vec3 col;',
    ' vec2 lp=p-vec2(-.35,.5);float pool=1./(1.+dot(lp,lp)*3.2);',
    ' if(p.y>floorY){float h=wood(p),gy=fract(p.y*4.2);col=mix(vec3(.05,.032,.02),vec3(.15,.095,.055),h)*mix(.3,1.,smoothstep(0.,.03,gy)*smoothstep(1.,.97,gy));',
    '  col*=.06+.62*pool;col*=mix(.55,1.,smoothstep(floorY,floorY+.07,p.y));}',
    ' else if(p.y>floorY-.05){float g=fbm(vec2(p.x*3.,p.y*70.))*.5+.5;col=mix(vec3(.2,.12,.065),vec3(.42,.27,.15),g)*(.14+.95*pool);}',
    ' else{float g=fbm(vec2(p.x*2.5,p.y*30.+9.))*.5+.5;col=mix(vec3(.09,.055,.03),vec3(.2,.125,.07),g)*(.08+.5*pool)*mix(1.25,.5,smoothstep(floorY-.05,floorY-.3,p.y));}',
    ' o=vec4(col,1.);}'
  ].join('\n');
  var QUAD = 'vec2 c=vec2(float(gl_VertexID&1),float((gl_VertexID>>1)&1))*2.-1.;';
  var SHADOW_VS = ['#version 300 es', 'precision highp float;', 'uniform sampler2D data;uniform float asp,floorY;uniform vec2 shake;out vec2 q;out float dark;',
    'void main(){vec4 a=texelFetch(data,ivec2(gl_InstanceID,0),0);' + QUAD + 'q=c;float h=max(a.y-a.z-floorY,0.);dark=a.z>0.?.62/(1.+h*9.):0.;',
    ' vec2 pos=vec2(a.x+h*.22,floorY-.02)+c*vec2(a.z*(1.25+h*1.6),a.z*.34)+shake;gl_Position=vec4(pos.x/asp*2.,pos.y*2.,0.,1.);}'].join('\n');
  var SHADOW_FS = ['#version 300 es', 'precision highp float;in vec2 q;in float dark;out vec4 o;', 'void main(){o=vec4(0.,0.,0.,dark*exp(-dot(q,q)*2.6));}'].join('\n');
  var BODY_VS = ['#version 300 es', 'precision highp float;', 'uniform sampler2D data;uniform float asp;uniform vec2 shake;out vec2 q;out float turn;out float kind;out float px;',
    'void main(){vec4 a=texelFetch(data,ivec2(gl_InstanceID,0),0);vec4 b=texelFetch(data,ivec2(gl_InstanceID,1),0);' + QUAD + 'q=c*1.04;turn=a.w;kind=b.x;px=a.z;',
    ' vec2 pos=a.xy+c*a.z*1.04+shake;gl_Position=a.z>0.?vec4(pos.x/asp*2.,pos.y*2.,0.,1.):vec4(2.,2.,0.,1.);}'].join('\n');
  var BODY_FS = ['#version 300 es', 'precision highp float;in vec2 q;in float turn;in float kind;in float px;uniform float resY;out vec4 o;',
    'const vec3 L=normalize(vec3(-.45,.7,.55));',
    'void main(){float d=length(q),aa=1.5/(px*resY);float cs=cos(-turn),sn=sin(-turn);vec2 r=vec2(q.x*cs-q.y*sn,q.x*sn+q.y*cs);vec3 col;float m;',
    ' if(kind<1.5){m=smoothstep(1.,1.-aa,d);',
    // A coin: a raised rim, a stamped star that turns with it, and a glint.
    '  float rim=smoothstep(.74,.8,d)-smoothstep(.93,1.,d);float ang=atan(r.y,r.x);float star=length(r)-(.34+.13*cos(ang*5.));',
    '  vec2 lr=vec2(L.x*cs-L.y*sn,L.x*sn+L.y*cs);float st2=length(r+lr*.05)-(.34+.13*cos(atan(r.y+lr.y*.05,r.x+lr.x*.05)*5.));',
    '  float emb=smoothstep(.03,-.03,star)-smoothstep(.03,-.03,st2);',
    '  vec3 n=normalize(vec3(q*(.5+rim*1.1*sign(.865-d)),1.));float dif=pow(max(dot(n,L),0.),1.6);',
    '  vec3 al=kind<.5?vec3(.95,.56,.13):vec3(.52,.55,.62);',
    '  float sp=pow(max(dot(n,normalize(L+vec3(0.,0.,1.))),0.),70.);',
    '  col=al*(.05+.85*dif+emb*.4)+vec3(1.,.95,.8)*sp*2.6;}',
    ' else{float ang=atan(r.y,r.x);float s=6.2832/6.;float hx=cos(floor(.5+ang/s)*s-ang)*length(r);m=smoothstep(.92,.92-aa,hx);',
    // A gem: six facets round a flat table; a facet turned to the light flares.
    '  float id=floor(.5+ang/s);float fa=id*s+turn;float face=cos(fa-2.14);float table=smoothstep(.5,.46,hx);',
    '  vec3 al=kind<2.5?vec3(.95,.08,.16):kind<3.5?vec3(.08,.85,.42):vec3(.15,.4,1.);',
    '  float edge=smoothstep(.06,0.,abs(fract(ang/s)-.5)*2.*hx*.5)*(1.-table);',
    '  float lit=mix(.28+.5*max(face,0.)+.25*fract(sin(id*12.9+kind)*43758.5),.75,table);',
    '  col=al*lit*.7+vec3(1.)*pow(max(face,0.),18.)*(1.-table)*2.2+al*edge*.5+vec3(1.)*table*pow(max(1.-length(q-vec2(-.18,.2))*2.4,0.),3.)*.9;}',
    ' o=vec4(col*m,m);}'].join('\n');
  var SPARK_VS = ['#version 300 es', 'precision highp float;', 'uniform sampler2D data;uniform float asp;uniform vec2 shake;out vec2 q;out float life;',
    'void main(){vec4 a=texelFetch(data,ivec2(gl_InstanceID,0),0);vec4 b=texelFetch(data,ivec2(gl_InstanceID,1),0);' + QUAD + 'q=c;life=b.x;',
    ' float sp=length(a.zw);vec2 dir=sp>1e-4?a.zw/sp:vec2(0.,1.);vec2 nr=vec2(-dir.y,dir.x);',
    ' vec2 pos=a.xy+dir*c.x*clamp(sp*.035,.004,.03)+nr*c.y*.0028+shake;gl_Position=life>0.?vec4(pos.x/asp*2.,pos.y*2.,0.,1.):vec4(2.,2.,0.,1.);}'].join('\n');
  var SPARK_FS = ['#version 300 es', 'precision highp float;in vec2 q;in float life;out vec4 o;',
    'void main(){float d=exp(-q.y*q.y*3.)*(1.-q.x*q.x);o=vec4(vec3(1.,.75,.4)*d*life*5.,1.);}'].join('\n');

  function Weight(fx, w, h, sound) {
    var gl = fx.gl; this.fx = fx; this.hdr = fx.target(w, h); this.sound = sound;
    this.bg = fx.prog(BG); this.sh = fx.prog(SHADOW_FS, SHADOW_VS); this.bd = fx.prog(BODY_FS, BODY_VS); this.sp = fx.prog(SPARK_FS, SPARK_VS);
    this.world = new FXBodies({ cap: CAP });
    this.data = new Float32Array(CAP * 2 * 4); this.sdata = new Float32Array(SPARKS * 2 * 4); this.sparks = [];
    this.tex = this._ftex(CAP); this.stex = this._ftex(SPARKS);
    this.queue = []; this.shake = 0; this.seed = 7; this.next = 0.2; this.poured = 0;
    void gl;
  }
  Weight.prototype._ftex = function (n) {
    var gl = this.fx.gl, t = gl.createTexture(); gl.bindTexture(gl.TEXTURE_2D, t);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA32F, n, 2, 0, gl.RGBA, gl.FLOAT, null); return t;
  };
  // The same order of chances every time, so a recording can be repeated.
  Weight.prototype._r = function () { this.seed = (this.seed * 16807) % 2147483647; return (this.seed - 1) / 2147483646; };
  Weight.prototype.pour = function (n, x) {
    for (var i = 0; i < n; i++) this.queue.push({ wait: i * 0.07, x: (x === undefined ? (this._r() - .5) * 1.1 : x) + (this._r() - .5) * .12 });
  };
  Weight.prototype.frame = function (t, dt) {
    var fx = this.fx, gl = fx.gl, W = this.world, self = this, i, asp = this.hdr.w / this.hdr.h;
    dt = Math.min(dt || 1 / 60, 0.05);
    if (t >= this.next && !this.hands) { this.pour(this.poured ? 5 : 16); this.poured++; this.next = t + (this.poured < 4 ? 3.2 : 6); }
    this.queue = this.queue.filter(function (q) {
      q.wait -= dt; if (q.wait > 0) return true;
      var k = self._r(), kind = k < .45 ? 0 : k < .7 ? 1 : k < .8 ? 2 : k < .9 ? 3 : 4;
      W.add({ x: q.x, y: .58 + self._r() * .1, vx: (self._r() - .5) * .7, vy: -.4 - self._r() * .8, spin: (self._r() - .5) * 14, r: kind < 2 ? .04 + self._r() * .014 : .034 + self._r() * .01, kind: kind });
      return false;
    });
    var knocks = W.step(dt);
    knocks.forEach(function (k) {
      var n = Math.min(7, 1 + Math.floor(k.speed * 2.5));
      for (var j = 0; j < n && self.sparks.length < SPARKS; j++) { var a = self._r() * 6.2832, s = (.3 + self._r()) * k.speed * .55; self.sparks.push({ x: k.x, y: k.y, vx: Math.cos(a) * s, vy: Math.abs(Math.sin(a)) * s + .15, life: 1, fade: 2.2 + self._r() * 3 }); }
      if (k.speed > 1.5) self.shake = Math.min(.012, self.shake + k.speed * .0016);
      if (self.sound) self.sound.play('clink', Math.min(1, k.speed / 2.2), 0.035);
    });
    this.sparks = this.sparks.filter(function (s) { s.vy -= 2.4 * dt; s.x += s.vx * dt; s.y += s.vy * dt; s.life -= s.fade * dt; return s.life > 0 && s.y > W.floor - .02; });
    this.shake *= Math.exp(-dt * 11);
    var sk = [this.shake * Math.sin(t * 71), this.shake * Math.cos(t * 83)];

    var d = this.data; d.fill(0);
    W.list.forEach(function (b, n) { d[n * 4] = b.x; d[n * 4 + 1] = b.y; d[n * 4 + 2] = b.r; d[n * 4 + 3] = b.turn; d[(CAP + n) * 4] = b.kind; });
    gl.bindTexture(gl.TEXTURE_2D, this.tex); gl.texSubImage2D(gl.TEXTURE_2D, 0, 0, 0, CAP, 2, gl.RGBA, gl.FLOAT, d);
    var s = this.sdata; s.fill(0);
    this.sparks.forEach(function (p, n) { s[n * 4] = p.x; s[n * 4 + 1] = p.y; s[n * 4 + 2] = p.vx; s[n * 4 + 3] = p.vy; s[(SPARKS + n) * 4] = p.life; });
    gl.bindTexture(gl.TEXTURE_2D, this.stex); gl.texSubImage2D(gl.TEXTURE_2D, 0, 0, 0, SPARKS, 2, gl.RGBA, gl.FLOAT, s);

    fx.draw(this.bg, this.hdr, { t: t, floorY: W.floor, res: [this.hdr.w, this.hdr.h], shake: sk });
    gl.enable(gl.BLEND);
    fx.use(this.sh, this.hdr, { data: this.tex, asp: asp, floorY: W.floor, shake: sk });
    gl.blendFunc(gl.ZERO, gl.ONE_MINUS_SRC_ALPHA); gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, CAP);
    fx.use(this.bd, this.hdr, { data: this.tex, asp: asp, shake: sk, resY: this.hdr.h });
    gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA); gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, CAP);
    fx.use(this.sp, this.hdr, { data: this.stex, asp: asp, shake: sk });
    gl.blendFunc(gl.ONE, gl.ONE); gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, SPARKS);
    gl.disable(gl.BLEND);
    fx.finish(this.hdr, { t: t, bloom: 0.09, vig: 0.5, fringe: 0.005 });
  };
  root.Weight = Weight;
})(window);
