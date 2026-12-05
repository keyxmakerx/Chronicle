// plates.js: plays a baked plate. The plate holds heat and smoke, not colour,
// so one bake can be any fire: the colour is chosen here. Each frame also
// carries how the fire was moving, so the frames in between are made by
// sliding one toward the next and the motion stays smooth at any speed.
(function (root) {
  'use strict';
  var PLAY = FX.NOISE + [
    'uniform sampler2D atlas;uniform vec2 res,grid;uniform float t,amt,frame,n,move,tint;',
    'vec2 at(float i,vec2 u,float side){float c=mod(i,grid.x),r=floor(i/grid.x);u=clamp(u,.004,.996);',
    ' return vec2((c+u.x)/(grid.x*2.)+side*.5,(r+1.-u.y)/grid.y);}',
    'vec2 plate(vec2 u,float f){float i0=mod(floor(f),n),i1=mod(i0+1.,n),k=fract(f);',
    ' vec2 m0=(texture(atlas,at(i0,u,1.)).rg-.5)/move,m1=(texture(atlas,at(i1,u,1.)).rg-.5)/move;',
    ' vec2 a=texture(atlas,at(i0,u-m0*k,0.)).rg,b=texture(atlas,at(i1,u+m1*(1.-k),0.)).rg;',
    ' float in01=smoothstep(0.,.08,u.x)*smoothstep(1.,.92,u.x)*step(0.,u.y)*smoothstep(1.,.85,u.y);return mix(a,b,k)*in01;}',
    'vec3 ramp(float h){vec3 c=heatRamp(h);return mix(c,c.gbr*vec3(.55,1.25,.9)+vec3(0.,.25,.12)*h*h,tint);}',
    'void main(){float asp=res.x/res.y;vec2 p=vec2((uv.x-.5)*asp,uv.y);',
    // One bake placed three times: the middle fire, and two smaller ones
    // flipped and out of step, so the bed is wide and nothing repeats in view.
    ' vec2 d=plate(vec2(p.x/.92+.5,(p.y+.012)/.92),frame);',
    ' d=max(d,plate(vec2(-(p.x+.3)/.62+.5,(p.y+.012)/.62),frame+13.3)*vec2(.92,.7));',
    ' d=max(d,plate(vec2((p.x-.31)/.58+.5,(p.y+.012)/.58),frame+24.6)*vec2(.88,.7));',
    ' float h=smoothstep(.1,1.,d.r)*amt;float skin=smoothstep(.04,.16,h)*(1.-smoothstep(.16,.5,h));',
    ' vec3 col=ramp(smoothstep(.03,1.,h)*1.02)*1.35+ramp(.5)*skin*.5;',
    ' float dd=length(vec2(p.x*.75,p.y));float flick=.8+.3*fbm3(vec2(t*2.3,1.7));',
    ' vec3 glow=mix(vec3(1.,.4,.13),vec3(.25,1.,.5),tint);',
    ' col+=glow*min(d.g*2.,1.5)*exp(-dd*2.3)*.42*flick*amt;col+=glow*exp(-dd*3.4)*.14*flick*amt;',
    ' o=vec4(col,1.);}'
  ].join('\n');

  function PlateFire(fx, w, h, base) {
    var self = this;
    this.fx = fx; this.hdr = fx.target(w, h); this.pr = fx.prog(PLAY); this.sparks = new Sparks(fx, 700); this.tint = 0; this.speed = 1;
    this.ready = fetch(base + '.json').then(function (r) { return r.json(); }).then(function (m) {
      self.m = m;
      return new Promise(function (ok, no) { var im = new Image(); im.onload = function () { self.atlas = fx.tex(0, 0, { source: im }); ok(); }; im.onerror = no; im.src = base + '.webp'; });
    });
  }
  PlateFire.prototype.frame = function (t) {
    if (!this.atlas) return;
    var m = this.m, amt = Math.min(1, t / 1.5); if (this.last === undefined || t < this.last) { this.last = t; this.clock = 0; }
    this.fx.draw(this.pr, this.hdr, { atlas: this.atlas, res: [this.hdr.w, this.hdr.h], grid: [m.cols, m.rows], t: t, amt: amt, frame: (this.clock += (t - this.last) * m.fps * this.speed), n: m.frames, move: m.move, tint: this.tint });
    this.sparks.draw(this.hdr, t, amt);
    this.fx.finish(this.hdr, { t: t, bloom: 0.09 }); this.last = t;
  };
  root.PlateFire = PlateFire;
})(window);
