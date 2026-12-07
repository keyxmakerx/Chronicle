// The live engine example: every pixel worked out on the graphics chip each
// frame. Flame is warped noise eroding a soft body, smoke is lit by the
// flame, sparks are stretched along their own path. Nothing is a picture.
(function (root) {
  'use strict';
  var FIRE = FX.NOISE + [
    'uniform float t,amt,power;uniform vec2 res;',
    'void main(){float asp=res.x/res.y;vec2 p=vec2((uv.x-.5)*asp,uv.y+.04);',
    ' float gust=fbm3(vec2(t*.35,3.))*.5;float sway=(.06*sin(t*.6)+gust*.12)*p.y*2.;',
    ' float H=.33*power*(1.+.12*fbm3(vec2(t*.9,7.)));float y=p.y/H;float xn=(p.x-sway)/(.3+.16*power);',
    // Tall thin noise scrolling up, bent by a slower noise: tongues, not blobs.
    ' vec2 q=vec2(p.x*5.2,p.y*1.5-t*1.35);',
    ' vec2 w=vec2(fbm3(q*.5+vec2(0.,t*.25)),fbm3(q*.5+vec2(7.3,-t*.2)));',
    ' float n=fbm(q+w*1.6),n2=fbm(q*2.6+w*2.4+3.1+vec2(0.,-t*.8));',
    ' float x2=xn*xn;float lick=fbm3(vec2(p.x*3.1+w.x,t*.55))*.5+.5;',
    ' float g=(1.-x2*x2)-y*(.55+.9*lick+.35*x2);',
    ' float f=g+(n*1.25+n2*.4)*(.34+.8*min(y,1.5));',
    ' float heat=smoothstep(0.,.62,f);',
    // Hot gas is clear: the inside of a flame is dimmer than its skin, and
    // darker veins run up through it.
    ' float vein=.72+.28*smoothstep(-.25,.35,n2+n*.4);',
    ' float skin=smoothstep(0.,.1,f)*(1.-smoothstep(.1,.42,f));',
    ' float base=1.-smoothstep(0.,.5,y);',
    ' vec3 col=heatRamp(heat*(.62+.42*base)*vein)*1.5*amt+heatRamp(.5)*skin*.55*amt;',
    // Smoke: slow warped noise above the flame, seen only where the fire lights it.
    ' vec2 s=vec2(p.x*1.4-sway,p.y*1.1-t*.2);s+=.6*vec2(fbm3(s*1.1+t*.05),fbm3(s*1.1+4.+t*.04));',
    ' float sm=smoothstep(-.1,.5,fbm(s*1.7))*smoothstep(.12,.4,p.y)*(1.-smoothstep(.45,1.1,p.y));',
    ' float d=length(vec2(p.x*.75,p.y));',
    ' float flick=.78+.3*fbm3(vec2(t*2.3,1.7))+.12*fbm3(vec2(t*7.,9.));',
    ' col+=vec3(1.,.4,.13)*sm*exp(-d*2.6)*.5*flick*amt*(1.-heat);',
    // The air near the fire glows, and the ground line catches the light.
    ' col+=vec3(1.,.33,.09)*exp(-d*3.4)*.16*flick*amt;',
    ' o=vec4(col,1.);}'
  ].join('\n');

  var SPARK_VS = ['#version 300 es', 'precision highp float;',
    'uniform float t,asp,amt;uniform sampler2D vel;uniform float useVel;uniform vec2 vs;out vec2 q;out float heat;out float fade;',
    'float h1(float n){return fract(sin(n*127.1+.7)*43758.5453);}',
    'vec2 path(float id,float a){float r1=h1(id),r2=h1(id+.37),r3=h1(id+.71),r4=h1(id+.93);',
    ' float x0=(r1-.5);x0=x0*abs(x0)*2.*.9;float vy=mix(.12,.34,r2);',
    ' float w=a*mix(1.4,3.6,r3);',
    ' float x=x0+(.02+.06*r4)*sin(w+r1*40.)*min(a,3.)*.5+.015*sin(w*2.7+r2*50.)+(r3-.5)*.05*a;',
    ' float y=-.03+vy*a-.008*a*a+.012*sin(w*1.7+r3*30.);return vec2(x,y);}',
    'void main(){float id=float(gl_InstanceID);float life=mix(2.2,6.5,h1(id+.11));',
    ' float tt=t+h1(id+.5)*life;float a=mod(tt,life);id+=floor(tt/life)*977.;',
    ' vec2 p=path(id,a),p0=path(id,a-.045);',
    ' if(useVel>.5){vec2 u=vec2(p.x/asp+.5,p.y);vec2 v=texture(vel,u).xy*vs;p+=v;p0+=v*.93;}',
    ' vec2 d=p-p0;float len=length(d);vec2 dir=d/max(len,1e-5),nr=vec2(-dir.y,dir.x);',
    ' float k=a/life;float size=mix(.0016,.0042,h1(id+.23)*h1(id+.29))*(1.-.6*k);',
    ' vec2 c=vec2(float(gl_VertexID&1),float((gl_VertexID>>1)&1))*2.-1.;q=c;',
    ' vec2 pos=mix(p0,p,c.y*.5+.5)+dir*c.y*size+nr*c.x*size;',
    ' float tw=.6+.4*sin(tt*mix(9.,23.,h1(id+.61))+id);',
    ' heat=mix(1.05,.3,pow(k,.7))*tw;fade=smoothstep(0.,.06,k)*(1.-smoothstep(.75,1.,k))*amt*size/(size+len*.5);',
    ' gl_Position=vec4(pos.x/asp*2.,pos.y*2.-1.,0.,1.);}'].join('\n');
  var SPARK_FS = ['#version 300 es', 'precision highp float;in vec2 q;in float heat;in float fade;out vec4 o;',
    'void main(){float a=exp(-q.x*q.x*3.5)*(1.-q.y*q.y);a*=a;',
    ' vec3 c=vec3(1.6*heat,1.25*heat*heat*heat,1.1*pow(heat,7.))*9.;o=vec4(c*a*fade,1.);}'].join('\n');

  function Sparks(fx, n) { this.fx = fx; this.n = n; this.pr = fx.prog(SPARK_FS, SPARK_VS); }
  Sparks.prototype.draw = function (target, t, amt, vel, vs) {
    var fx = this.fx, gl = fx.gl;
    fx.use(this.pr, target, { t: t, asp: target.w / target.h, amt: amt, vel: vel || fx._blank(), useVel: vel ? 1 : 0, vs: vs || [0, 0] });
    gl.enable(gl.BLEND); gl.blendFunc(gl.ONE, gl.ONE);
    gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, this.n);
    gl.disable(gl.BLEND);
  };
  FX.prototype._blank = function () { return this._bl || (this._bl = this.tex(1, 1)); };

  function LiveFire(fx, w, h) {
    this.fx = fx; this.hdr = fx.target(w, h); this.fire = fx.prog(FIRE); this.sparks = new Sparks(fx, 700); this.power = 1;
  }
  LiveFire.prototype.frame = function (t) {
    var amt = Math.min(1, t / 1.5); amt = amt * amt * (3 - 2 * amt);
    this.fx.draw(this.fire, this.hdr, { t: t, amt: amt, power: this.power, res: [this.hdr.w, this.hdr.h] });
    this.sparks.draw(this.hdr, t, amt);
    this.fx.finish(this.hdr, { t: t, bloom: 0.09 });
  };
  root.LiveFire = LiveFire; root.Sparks = Sparks;
})(window);
