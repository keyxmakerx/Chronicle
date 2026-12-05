// heal.js: one spell on the live engine, seen from above as on a battle map.
// It follows the order professional effects follow: gather, hit, linger,
// dissolve. Lines are drawn from distances, so they stay sharp at any size,
// and the spell lights the ground and the token under it.
(function (root) {
  'use strict';
  var LOOP = 4.2;
  var HEAL = FX.NOISE + [
    'uniform float t;uniform vec2 res;const float R=.115;const float PI=3.14159265;',
    'float line(float d,float w){float aa=1.5/res.y;return smoothstep(w+aa,w-aa,abs(d))+.35*exp(-abs(d)*90.);}',
    'float poly(vec2 p,float n,float rad,float rot){float a=atan(p.y,p.x)+rot,s=2.*PI/n;return cos(floor(.5+a/s)*s-a)*length(p)-rad;}',
    'void main(){float asp=res.x/res.y;vec2 p=(uv-.5)*vec2(asp,1.)+vec2(0.,.02);float r=length(p),a=atan(p.y,p.x);',
    ' float T=mod(t,' + LOOP.toFixed(1) + ');float ant=smoothstep(0.,.45,T),hit=max(T-.45,0.),on=step(.45,T);',
    ' float gone=smoothstep(2.1,3.3,T);',
    // The table: dark stone with a faint grid, as a map would have.
    ' float st=fbm(p*7.)*.5+.5;vec3 ground=mix(vec3(.016,.018,.022),vec3(.05,.052,.05),st);',
    ' ground*=.75+.25*smoothstep(-.1,.3,fbm(p*23.+3.));',
    ' vec2 gq=abs(fract(p/.23+.5)-.5);ground*=1.-.35*smoothstep(.012,.0,min(gq.x,gq.y));',
    // Gather: a thin ring closes in on the token.
    ' float rin=mix(3.4*R,1.32*R,ant*ant*(3.-2.*ant));float L=line(r-rin,.0012)*(1.-on)*ant*.9;',
    // Hit: a flash, and a ring of light thrown outward that thins as it goes.
    ' float flash=exp(-hit*9.)*on;L+=flash*exp(-r*r/(R*R*4.))*3.5;',
    ' float rs=1.3*R+(1.-exp(-hit*2.6))*.42;L+=on*exp(-pow((r-rs)/(.012+hit*.03),2.))*exp(-hit*2.4)*1.5;',
    // Linger: the circle, drawn sharp, turning slowly; it dissolves along a
    // grain rather than fading, the way a mark burns out.
    ' float rot=t*.25;float seal=0.;',
    ' seal+=line(r-1.32*R,.0016)+line(r-1.62*R,.0011)+.7*line(r-1.7*R,.0006);',
    ' seal+=line(poly(p,3.,.66*R,rot),.0011)*step(r,1.32*R)+line(poly(p,3.,.66*R,rot+PI),.0011)*step(r,1.32*R);',
    ' float tk=abs(fract((a+rot*.6)*36./(2.*PI))-.5);seal+=smoothstep(.09,.05,tk)*step(1.62*R,r)*step(r,1.7*R)*.9;',
    ' float tk2=abs(fract((a-rot)*6./(2.*PI))-.5);float dots=length(vec2(tk2*2.*PI/6.*1.47*R,r-1.47*R));seal+=smoothstep(.011,.008,dots)+line(dots-.017,.0008);',
    ' float grainv=fbm(p*9.+vec2(0.,t*.05))*.5+.5;float keep=smoothstep(gone-.12,gone+.02,grainv*.8+.1);',
    ' float burn=smoothstep(gone-.12,gone,grainv*.8+.1)*(1.-smoothstep(gone,gone+.06,grainv*.8+.1));',
    ' float born=smoothstep(0.,.25,hit)*on;L+=seal*born*keep*1.25+seal*burn*gone*3.;',
    // Light moving inside the circle like sun through water, and slow breaths outward.
    ' vec2 w=p*5.+vec2(fbm3(p*4.+t*.15),fbm3(p*4.+7.-t*.12))*1.6;float ca=pow(smoothstep(-.05,.6,fbm(w)),2.);',
    ' L+=ca*smoothstep(1.34*R,1.1*R,r)*born*(1.-gone)*.55;',
    ' float br=fract(hit*.55);L+=on*(1.-gone)*exp(-pow((r-(1.7*R+br*.3))/.03,2.))*(1.-br)*.22;',
    ' vec3 green=vec3(.22,1.,.5),gold=vec3(1.,.86,.45);vec3 lc=mix(green,gold,clamp(L*.35+flash,0.,1.));',
    // The ground takes the light; the lines themselves glow over it.
    ' float amb=exp(-r*r/(R*R*11.))*(born*(1.-gone)*(.8+.2*sin(t*3.))+flash*3.+(1.-on)*ant*.25)+L*.25;',
    ' vec3 col=ground*(1.+amb*mix(green,gold,.25)*7.)+lc*L*.8;',
    // The token: a rimmed disc, lit by the spell from below and around.
    ' float td=r-R;float tm=smoothstep(.002,-.002,td);float rim=smoothstep(.014,.010,abs(td+.009));',
    ' vec3 face=mix(vec3(.16,.19,.26),vec3(.07,.08,.12),smoothstep(0.,R,length(p-vec2(-.03,.04))));',
    ' face=mix(face,vec3(.55,.42,.2),rim);face*=.9+.1*st;',
    ' float tl=born*(1.-gone)*(.7+.3*sin(t*3.))+flash*4.+(1.-on)*ant*.3;',
    ' vec3 tok=face*(1.+tl*vec3(.5,1.6,.8)*1.8)+green*tl*smoothstep(-.035,0.,td)*.5+gold*flash*.8;',
    ' float sh=smoothstep(.03,0.,td)*(1.-tm)*.5;col*=1.-sh;col=mix(col,tok,tm);',
    ' o=vec4(col,1.);}'
  ].join('\n');

  var MOTE_VS = ['#version 300 es', 'precision highp float;', 'uniform float t,asp;out vec2 q;out float glow;out float kind;',
    'const float R=.115;float h1(float n){return fract(sin(n*127.1+.7)*43758.5453);}',
    'void main(){float id=float(gl_InstanceID);float T=mod(t,' + LOOP.toFixed(1) + ');float r1=h1(id),r2=h1(id+.3),r3=h1(id+.6),r4=h1(id+.9);',
    ' float a=r1*6.2832,rad,size,g;',
    ' if(T<.45){float k=clamp((T-r2*.15)/.3,0.,1.);k=k*k;rad=mix(R*(2.2+2.4*r3),R*.6,k);a+=k*2.2;g=sin(k*3.1416)*1.2;size=.006+.006*r4;}',
    ' else{float h=T-.45,life=1.2+1.6*r2,k=clamp((h-r3*.5)/life,0.,1.);rad=R*(.7+.5*r4)+(1.-exp(-k*2.2))*(.1+.26*r3);a+=k*(1.2+r4)+sin(h*2.+id)*.15;',
    '  g=smoothstep(0.,.08,k)*(1.-smoothstep(.55,1.,k))*(.55+.45*sin(t*(7.+9.*r1)+id));size=(.005+.011*r4*r4)*(1.-.4*k);}',
    ' vec2 c=vec2(float(gl_VertexID&1),float((gl_VertexID>>1)&1))*2.-1.;q=c;glow=g;kind=r3;',
    ' vec2 pos=vec2(cos(a),sin(a))*rad-vec2(0.,.02)+c*size;gl_Position=vec4(pos.x/asp*2.,pos.y*2.,0.,1.);}'].join('\n');
  var MOTE_FS = ['#version 300 es', 'precision highp float;in vec2 q;in float glow;in float kind;out vec4 o;',
    'void main(){float d=dot(q,q);float core=exp(-d*14.);float star=exp(-abs(q.x*q.y)*70.)*exp(-d*2.5);',
    ' vec3 c=mix(vec3(.25,1.,.55),vec3(1.,.9,.55),kind);o=vec4(c*(core*5.+star*2.2+exp(-d*3.)*.25)*glow,1.);}'].join('\n');

  function HealSpell(fx, w, h) { this.fx = fx; this.hdr = fx.target(w, h); this.pr = fx.prog(HEAL); this.motes = fx.prog(MOTE_FS, MOTE_VS); }
  HealSpell.prototype.frame = function (t) {
    var fx = this.fx, gl = fx.gl;
    fx.draw(this.pr, this.hdr, { t: t, res: [this.hdr.w, this.hdr.h] });
    fx.use(this.motes, this.hdr, { t: t, asp: this.hdr.w / this.hdr.h });
    gl.enable(gl.BLEND); gl.blendFunc(gl.ONE, gl.ONE); gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, 90); gl.disable(gl.BLEND);
    fx.finish(this.hdr, { t: t, bloom: 0.07, vig: 0.45 });
  };
  HealSpell.LOOP = LOOP;
  root.HealSpell = HealSpell;
})(window);
