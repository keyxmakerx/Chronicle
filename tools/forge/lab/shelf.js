// shelf.js: a shop shelf lit by a lamp you carry. The goods are Chronicle's
// own item pictures, rendered a second time as the way each surface faces, so
// the lamp's light falls across them, they throw shadows on the wall behind,
// and an item that glows lights its neighbours.
(function (root) {
  'use strict';
  var N = 6;
  var SHELF = FX.NOISE + [
    'uniform sampler2D atlas;uniform float t,glow;uniform vec2 res;uniform vec3 lamp;',
    'const float CELL=.40,BASE=-.2,SP=.285,ZI=.075;',
    'vec2 cell(vec2 p,int i){return vec2((p.x-(float(i)-2.5)*SP)/CELL+.5,1.-(p.y-BASE+.02)/CELL);}',
    'vec4 pic(vec2 q,int i){if(q.x<0.||q.x>1.||q.y<0.||q.y>1.)return vec4(0.);q=clamp(q,.004,.996);return texture(atlas,vec2((float(i)+q.x)/6.,q.y*.5));}',
    'vec3 facing(vec2 q,int i){q=clamp(q,.004,.996);return normalize(texture(atlas,vec2((float(i)+q.x)/6.,.5+q.y*.5)).rgb*2.-1.);}',
    'float cover(vec2 p){float a=0.;for(int i=0;i<6;i++)a=max(a,pic(cell(p,i),i).a);return a;}',
    // What the wall sees of the lamp: a few looks toward it, spread wider the
    // further the shadow falls, which is what makes its edge soft.
    'float shade(vec2 p,vec3 L){vec2 q=p+(L.xy-p)*(ZI/L.z);float r=.006+length(L.xy-p)*.03,s=cover(q);',
    ' for(int k=0;k<4;k++){float a=float(k)*1.5708+.6;s+=cover(q+r*vec2(cos(a),sin(a)));}return s/5.;}',
    'float wood(vec2 p){float id=floor(p.y*4.6);return fbm(vec2(p.x*2.2+id*13.7,p.y*38.))*.5+.5;}',
    'vec3 light(vec3 P,vec3 Nn,vec3 L,vec3 c,float reach){vec3 d=L-P;float r2=dot(d,d);return c*max(dot(Nn,d*inversesqrt(r2)),0.)/(1.+r2*reach);}',
    'void main(){float asp=res.x/res.y;vec2 p=(uv-.5)*vec2(asp,1.);',
    ' float fl=.9+.1*gnoise(vec2(t*7.,3.))+.04*gnoise(vec2(t*23.,9.));vec3 LC=vec3(1.,.62,.28)*2.6*fl;',
    ' vec3 OP=vec3(-.5*SP,BASE+.54*CELL,ZI+.03);vec3 OC=vec3(.55,.42,1.)*glow*(.8+.2*sin(t*2.3));',
    // The wall of boards behind the shelf.
    ' float id=floor(p.y*4.6),gy=fract(p.y*4.6);float gap=smoothstep(0.,.03,gy)*smoothstep(1.,.97,gy);',
    ' float h=wood(p),hx=wood(p+vec2(.004,0.)),hy=wood(p+vec2(0.,.004));',
    ' vec3 Nw=normalize(vec3((h-hx)*1.4,(h-hy)*1.4+(smoothstep(.06,0.,gy)-smoothstep(.94,1.,gy))*.6,1.));',
    ' vec3 wc=mix(vec3(.10,.058,.03),vec3(.26,.16,.085),h)*(.78+.22*hash12(vec2(id,2.)))*mix(.25,1.,gap);',
    ' vec3 P=vec3(p,0.);float sh=1.-.92*shade(p,lamp);',
    ' vec3 col=wc*(vec3(.02,.024,.034)+light(P,Nw,lamp,LC,9.)*sh+light(P,Nw,OP,OC,22.));',
    // The board the goods stand on: its top seen a little from above, then its front edge.
    ' float top=BASE+.04,lip=BASE-.05,foot=BASE-.092;col*=mix(.45,1.,smoothstep(top,top+.05,p.y));',
    ' if(p.y<top&&p.y>foot){float g2=fbm(vec2(p.x*3.,p.y*60.+4.))*.5+.5;vec3 bc=mix(vec3(.2,.12,.06),vec3(.42,.27,.14),g2);',
    '  if(p.y>lip){float z=mix(0.,.17,(top-p.y)/(top-lip));vec3 Pb=vec3(p.x,BASE,z);float d=1.;',
    '   for(int i=0;i<6;i++){float cx=(float(i)-2.5)*SP;vec2 e=(p-vec2(cx+(cx-lamp.x)*.06,BASE-.004))/vec2(.105,.026);d*=1.-.8*smoothstep(1.,.15,dot(e,e));}d*=mix(.5,1.,smoothstep(top,top-.02,p.y));',
    '   col=bc*(vec3(.02,.024,.034)+light(Pb,vec3(0.,1.,0.),lamp,LC,9.)*d+light(Pb,vec3(0.,1.,0.),OP,OC,22.)*d);}',
    '  else{vec3 Pf=vec3(p,.17);float bev=smoothstep(lip-.012,lip,p.y);vec3 Nf=normalize(vec3(0.,bev*.8,1.));',
    '   col=bc*.6*(vec3(.02,.024,.034)+light(Pf,Nf,lamp,LC,9.)+light(Pf,Nf,OP,OC,22.));}}',
    ' else if(p.y<=foot){col*=mix(.12,.7,smoothstep(foot,foot-.2,p.y));}',
    // The goods, each lit by the way its own surfaces face.
    ' for(int i=0;i<6;i++){vec2 q=cell(p,i);vec4 c=pic(q,i);if(c.a<.004)continue;vec3 n=facing(q,i);',
    '  vec3 Pi=vec3(p,ZI+n.z*.035);vec3 al=pow(c.rgb/c.a,vec3(2.2))*1.5;',
    '  vec3 l=vec3(.03,.036,.05)+light(Pi,n,lamp,LC,9.)+(i==2?vec3(0.):light(Pi,n,OP,OC,22.));',
    '  vec3 hv=normalize(normalize(lamp-Pi)+vec3(0.,0.,1.));float sp=pow(max(dot(n,hv),0.),48.)/(1.+dot(lamp-Pi,lamp-Pi)*9.);',
    '  vec3 it=al*l+LC*sp*.5;',
    '  if(i==2){vec2 oc=p-OP.xy;float core=exp(-dot(oc,oc)/.0042);it+=OC*(al*2.2+.35)*core*1.6;}',
    '  col=mix(col,it,c.a);}',
    // The lamp's flame, in front of everything.
    ' vec2 f=p-lamp.xy;f.x+=.006*gnoise(vec2(t*5.,f.y*30.));float fy=f.y-.012;float fd=length(vec2(f.x*1.9,fy*(fy>0.?.75:1.6)));',
    ' col+=vec3(1.,.72,.36)*(smoothstep(.03,.0,fd)*7.*fl+exp(-dot(f,f)/.012)*.22);',
    ' o=vec4(col,1.);}'
  ].join('\n');

  // Dust in the air, which shows only where the lamp's light reaches it.
  var DUST_VS = ['#version 300 es', 'precision highp float;', 'uniform float t,asp;uniform vec3 lamp;out vec2 q;out float glow;',
    'float h1(float n){return fract(sin(n*127.1+.7)*43758.5453);}',
    'void main(){float id=float(gl_InstanceID);float r1=h1(id),r2=h1(id+.3),r3=h1(id+.6),r4=h1(id+.9);',
    ' vec2 pos=vec2((r1-.5)*asp+.05*sin(t*.3+id),mod(r2+t*(.006+.012*r3),1.)-.5+.02*sin(t*.5+id*2.));',
    ' vec2 d=pos-lamp.xy;glow=(.25+.75*r4)*(.6+.4*sin(t*(1.+2.*r3)+id))/(1.+dot(d,d)*26.);',
    ' vec2 c=vec2(float(gl_VertexID&1),float((gl_VertexID>>1)&1))*2.-1.;q=c;float s=.0022+.0035*r4*r4;',
    ' gl_Position=vec4((pos.x+c.x*s)/asp*2.,(pos.y+c.y*s)*2.,0.,1.);}'].join('\n');
  var DUST_FS = ['#version 300 es', 'precision highp float;in vec2 q;in float glow;out vec4 o;',
    'void main(){float d=dot(q,q);o=vec4(vec3(1.,.8,.55)*exp(-d*5.)*glow*.9,1.);}'].join('\n');

  function LitShelf(fx, w, h, base) {
    var self = this; this.fx = fx; this.hdr = fx.target(w, h); this.pr = fx.prog(SHELF); this.dust = fx.prog(DUST_FS, DUST_VS);
    this.glow = 1; this.hand = null; this.atlas = null;
    this.ready = new Promise(function (ok, no) {
      var im = new Image(); im.onload = function () { self.atlas = fx.tex(0, 0, { source: im }); ok(); }; im.onerror = no; im.src = base + '.webp';
    });
    var cv = fx.canvas;
    cv.addEventListener('pointermove', function (e) {
      var r = cv.getBoundingClientRect(); self.hand = [((e.clientX - r.left) / r.width - .5) * (w / h), .5 - (e.clientY - r.top) / r.height]; self.touched = performance.now();
    });
    cv.addEventListener('pointerleave', function () { self.hand = null; });
  }
  LitShelf.prototype.frame = function (t) {
    var fx = this.fx, gl = fx.gl, asp = this.hdr.w / this.hdr.h;
    // With no hand on it, the lamp is walked slowly along the shelf.
    var to = this.hand || [.62 * Math.sin(t * .45), .13 + .09 * Math.sin(t * .8 + 1)];
    this.at = this.at || to.slice();
    this.at[0] += (to[0] - this.at[0]) * .12; this.at[1] += (to[1] - this.at[1]) * .12;
    var lamp = [this.at[0], this.at[1], .26];
    fx.draw(this.pr, this.hdr, { atlas: this.atlas, t: t, glow: this.glow, res: [this.hdr.w, this.hdr.h], lamp: lamp });
    fx.use(this.dust, this.hdr, { t: t, asp: asp, lamp: lamp });
    gl.enable(gl.BLEND); gl.blendFunc(gl.ONE, gl.ONE); gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, 160); gl.disable(gl.BLEND);
    fx.finish(this.hdr, { t: t, bloom: 0.1, vig: 0.5, fringe: 0.006 });
  };
  root.LitShelf = LitShelf;
})(window);
