// Copied unchanged from the Chronicle Sync Foundry module (scripts/_spell-fx-level1-shader.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * The level 1 hero abilities' looks: Mending (a Recovery spent on an ally),
 * Ward (temporary Stamina), Rally (an edge or a surge given), Curse (a bane
 * on an enemy), Judgment (a mark), Ash step (a teleport) and Mind spike (a
 * psionic strike), approved on the "Level 1 hero abilities" page and made
 * into see-through overlays the way the blows were (_spell-fx-blow-shader.mjs,
 * whose head, sprites, tail shape and dust they share). The page's floor,
 * tokens, token shadows, lights on the floor, the floor's bending and the grim
 * grade are left out: what an effect writes on the floor is run from black and
 * from white to become a decal kept off both token discs, and what it adds to
 * the floor (a warm pool, an ember light) is kept as light. Positions are the
 * page's pixels along the line from caster to target, the way the blows are.
 *
 * Light that helps is warm, dim and pale and sits on edges; light that harms
 * is cold or bruised; nothing flashes more than three times a second.
 * The shapes read one atlas, assets/fx/level-one.png (red a sigil, green a
 * ring of thorns, blue a ring of iron shards, all centred); without it each
 * draws a code-only stand-in.
 */

import { PHYS_PART } from './_spell-fx-blow-shader.js';

/** The atlas, clamped so its cells never wrap into each other. */
export const LEVEL1_TEXTURES = Object.freeze([{ name: 'level-one.png', clamp: true }, { name: 'hero-shapes.png', clamp: true }]);

// The page's atlas by its names.
const COMMON = `
#define tx5 fxTex0
#define hasTex5 fxHas0
#define tx6 fxTex1
#define hasTex6 fxHas1
uniform vec2 shk;uniform float kb;
uniform float sM,vr;uniform vec3 sC,sL,sK,sP;
const float TF=2.2;
vec2 Nn;float fd;
`;

const LIB = `
float sdSeg(vec2 p,vec2 a,vec2 b){vec2 pa=p-a,ba=b-a;return length(pa-ba*sat(dot(pa,ba)/dot(ba,ba)));}
void shade(float a){smoke(vec3(0.),a);}
// A bent path from a to b: x the distance to it, y how far along it the nearest point is (0 to 1).
vec2 arcD(vec2 p,vec2 a,vec2 b,float bend){vec2 d=b-a;vec2 n=vec2(-d.y,d.x)/max(length(d),1e-3);vec2 best=vec2(1e9,0.);vec2 pr=a;
 for(int i=1;i<=14;i++){float k=float(i)/14.;vec2 c=mix(a,b,k)+n*bend*4.*k*(1.-k);vec2 pa=p-pr,ba=c-pr;float hh=sat(dot(pa,ba)/dot(ba,ba));float dd=length(pa-ba*hh);
  if(dd<best.x)best=vec2(dd,(float(i-1)+hh)/14.);pr=c;}return best;}
vec2 arcAt(vec2 a,vec2 b,float bend,float k){vec2 d=b-a;vec2 n=vec2(-d.y,d.x)/max(length(d),1e-3);return mix(a,b,k)+n*bend*4.*k*(1.-k);}
// One mask of the atlas, centred on c, R pixels from the middle to the edge, turned by a.
float m5(int ch,vec2 r,float R,float a){vec2 u=rot(a)*r/(2.*R)+.5;if(u.x<0.||u.y<0.||u.x>1.||u.y>1.)return 0.;vec4 v=texture(tx5,u);return ch==0?v.r:ch==1?v.g:v.b;}
// The same for the shape variants' atlas (runes, bone cage, chain).
float m6(int ch,vec2 r,float R,float a){vec2 u=rot(a)*r/(2.*R)+.5;if(u.x<0.||u.y<0.||u.x>1.||u.y>1.)return 0.;vec4 v=texture(tx6,u);return ch==0?v.r:ch==1?v.g:v.b;}
`;

// A mote of pale light that drifts and fades; soft, never a sparkle.
const MOTE = `
void mote(vec2 o,vec2 v,float age,float life,float sz,vec3 c,out vec2 pos,out vec2 ax,out float hw,out vec4 col){
 hw=0.;col=vec4(0.);pos=o;ax=vec2(1.,0.);if(age<0.||age>life)return;float k=age/life;pos=o+v*age;hw=sz*(.7+.3*sin(k*PI));ax=vec2(hw,0.);
 col=vec4(c,smoothstep(0.,.2,k)*(1.-smoothstep(.45,1.,k)));}
`;

// The style's motes: the same paths, made of something else. Ember keeps the soft lights above, so nothing changes.
// Ash and bone are dull solid paint, so they read as matter rather than light; star dust is a hard pinpoint;
// leaf and petal is the sprite kind 15. They go out with the look (fd), as the soft lights do.
const MOTIF = `
void motif(float id,inout float kind,inout vec4 col,inout vec4 prm,inout vec2 ax,inout float hw){
 if(sM<.5||hw<=0.)return;vec4 r=h4(id+33.);float a=sat(col.a)*fd*(sM<3.5?.8:1.);float sp=r.x*6.28+rt*(1.5+2.*r.y)*(r.z<.5?-1.:1.);vec2 u=vec2(cos(sp),sin(sp));
 if(sM<1.5){kind=6.;hw*=1.35;ax=u*hw*(1.1+.6*r.w);col=vec4(sP*(.7+.5*r.w),a);prm=vec4(r.y*6.,sP*.25);}
 else if(sM<2.5){kind=6.;hw*=1.15;ax=u*hw*(1.4+.8*r.w);col=vec4(sP*(.75+.4*r.w),a);prm=vec4(r.y*6.,sP*.18);}
 else if(sM<3.5){kind=15.;hw*=1.6;ax=u*hw*1.8;col=vec4(mix(sP,sC*.2,r.w*r.w*.6)*(.8+.5*r.z),a);prm=vec4(r.y,sP*.4+sC*.03);}
 else{kind=7.;hw*=r.w<.7?.9:1.6;ax=vec2(hw,0.);col=vec4(sP*(.6+.9*r.w),a*(.6+.4*sin(rt*9.+r.x*20.)*.5+.2));}}
`;

/**
 * Each look's pieces: common (timing and the lights), the scene (the floor
 * marks and the picture) and the sprites (where each one sits).
 */
export const LEVEL1_PIECES = Object.freeze({
  mend: Object.freeze({ count: 58, common: COMMON + `

const float TG=.55,TA=.86,AMB=.42;
float g,h;
void setup(){Nn=vec2(-D.y,D.x);fd=1.-smoothstep(TF,2.8,t);g=seg(t,0.,TG);h=t-TA;}
vec3 wc(){return sC;}
// A heartbeat: quick to swell, slower to ebb.
float beat(float x){return x<0.?0.:exp(-x*8.)*(1.-exp(-x*40.));}
float pulse(){return beat(h)+.6*beat(h-.36);}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 l1p=vec3(B+vec2(-8.,-10.),34.);l1c=wc()*(1.*pulse()+.45*seg(t,TA-.06,TA+.12)*exp(-max(h,0.)*1.3))*fd;
 l2p=vec3(F,20.);l2c=wc()*1.3*g*g*exp(-max(t-TG,0.)*5.);}
`, scene: LIB + `

const float BEND=-12.;
vec2 T0(){return F+D*4.;}
vec2 T1(){return B-D*(TR+3.);}
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 if(h<0.)return;vec2 r=q-B;float d=length(r);float an=atan(r.y,r.x);
 // A low wave of warmth runs out over the stones and is eaten away, unevenly round the ring.
 float er=nt(q*.012+seed).g,er2=nt(vec2(an*1.3,seed)).r;float R=TR+5.+40.*(1.-exp(-h*3.4));
 float wave=exp(-pow((d-R)/(4.+h*8.),2.))*smoothstep(.35,.7,er*.8+er2*.6-h*.4);
 // A warm pool under the ally that cools last, from its rim inward.
 float pool=smoothstep(TR+30.-26.*seg(h,.4,1.5),TR,d+(er-.5)*26.)*seg(h,0.,.25);
 gem+=sL*(wave*.2*exp(-h*1.6)+pool*.06*exp(-h*.9))*fd*(.75+.5*er);}
// One wound across the ally: a ragged dark gash that closes from one end along a burning seam, leaving a thin scar.
void wound(vec2 p,vec2 a,vec2 b,float w0,float ts,float sd){
 vec2 ba=b-a;float L=length(ba);vec2 u=ba/L;float k=sat(dot(p-a,u)/L);float d=abs(dot(p-a,vec2(-u.y,u.x)));if(dot(p-a,u)<-3.||dot(p-a,u)>L+3.)return;
 float rag=(nt(vec2(k*L*.09,sd)).r-.5)*1.6+(nt(vec2(k*L*.33,sd+.3)).g-.5)*.7;float taper=sin(PI*k);
 float s=sat((t-ts)/.42);s=s*s*(3.-2.*s);float closed=step(k,s);float wid=mix(w0*taper,.45*taper,closed)+rag*taper;
 float cov=smoothstep(wid+.6,wid-.4,d)*step(.08,taper);
 // The style's scar, laid along the closed seam once it has cooled: gold leaf, rot, bark or a starless crack.
 if(sM>.5){float n=nt(vec2(k*L*.11,d*.25)+sd).r,n2=nt(p*.09+sd).g;float sw=smoothstep(1.6+2.2*n2,.3,d)*step(.08,taper)*closed*seg(t,ts+.15,ts+.65)*fd*(1.-.5*seg(t,TF,2.8));
  if(sM<1.5){smoke(sL*.34,sw*smoothstep(.42,.62,n)*.9);g_em+=sL*sw*smoothstep(.62,.8,n)*.22;}
  else if(sM<2.5){float rot=smoothstep(4.5+3.*n2,.5,d)*step(.08,taper)*closed*seg(t,ts+.2,ts+1.1)*fd;smoke(vec3(.014,.03,.024)*(.6+.8*n),rot*.75);g_em+=sC*sw*.06;}
  else if(sM<3.5){float rid=.5+.5*sin(k*L*1.7+n*5.);smoke(vec3(.085,.05,.026)*(.45+.7*rid*n2),sw*.95);}
  else{smoke(vec3(.002,.001,.004),sw*.95);g_em+=sC*smoothstep(2.8,1.6,d)*smoothstep(.8,1.6,d)*step(.08,taper)*closed*seg(t,ts+.15,ts+.65)*fd*.3;}}
 if(cov<=0.)return;
 vec3 c=mix(vec3(.075,.007,.006),vec3(.025,.003,.003),smoothstep(wid*.5,0.,d));
 smoke(c,cov*mix(.92,.75,closed)*mix(1.,.5,seg(t,TF,2.8))*fd);
 // The seam: pale at the closing point, dimming to a warm scar behind it.
 float front=exp(-pow((k-s)*L/3.5,2.))*step(.001,s)*(1.-step(.999,s));
 g_em+=wc()*cov*(front*1.6+closed*.32*exp(-max(t-ts-.42,0.)*1.6))*fd;}
// Laying on of hands: no thread crosses. Two uneven arcs of light close in on the ally like cupped hands and
// press down; on the touch, light opens out from under them in a few short uneven rays and is eaten away.
void hands(vec2 p){vec2 r=p-B;float d=length(r);float an=atan(r.y,r.x);
 float k=seg(t,TG-.2,TA);float R=mix(84.,TR+3.,k*k*(3.-2.*k));float tw=sin(an+seed*.7+.35*sin(an*2.));
 float cup=smoothstep(.1,.5,abs(tw)+(nt(vec2(an*.7+seed,1.3)).r-.5)*.9)*smoothstep(.25,.6,nt(vec2(an*1.4+seed,R*.01)).r+.2);
 g_em+=wc()*exp(-pow((d-R)/(1.8+4.*(1.-k)),2.))*cup*k*(.5+.4*k)*step(t,TA+.03);
 shade(smoothstep(R+10.,R-2.,d)*smoothstep(R-26.,R-6.,d)*cup*k*.25*step(t,TA));
 if(h>0.){float x=h;float ray=pow(sat(nt(vec2(an*1.15+seed*3.,.8)).r*1.5-.35),2.5);float reach=TR+18.+60.*(1.-exp(-x*4.5));
  float er=nt(p*.03+seed).g;float along=smoothstep(reach,TR*.4,d)*smoothstep(TR*.2,TR+4.,d);
  g_em+=wc()*(exp(-d*d/(200.+900.*x))*exp(-x*9.)*.32+ray*along*smoothstep(.2,.5,er-x*.35)*exp(-x*3.)*.7)*fd;}}
// The rising pillar: light stands up off the ally. Seen from above it leans away toward the top of the map, so it
// is drawn as a shaft from the token upward, narrowing and thinning with height, threaded with rising streaks.
void pillar(vec2 p){vec2 r=p-B;float up=-r.y;float hk=seg(t,TG-.05,TA+.1);hk=hk*hk*(3.-2.*hk);float fade=1.-seg(t,1.25,2.15);
 float H=10.+150.*hk;float lean=up*.12;float wid=TR*(.78-.4*sat(up/H))*(1.-seg(t,1.2,2.)*.55);float sx=abs(r.x+lean)/max(wid,1.);
 float on=smoothstep(-TR*.6,6.,up)*smoothstep(H,H*.45,up);float st=nt(vec2((r.x+lean)*.1+seed,up*.011-rt*1.3)).r*.7+nt(vec2((r.x+lean)*.31,up*.03-rt*2.1)).g*.3;
 float sh=smoothstep(1.,.25,sx)*on*(.3+.7*smoothstep(.35,.72,st));float core=smoothstep(.35,0.,sx)*on;
 g_em+=wc()*(sh*(.11+.22*exp(-max(h,0.)*2.5))+core*.12*exp(-max(h,0.)*3.))*fade*step(TG-.05,t);
 float d=length(r);g_em+=wc()*exp(-d*d/1100.)*.15*hk*fade;}
void body(vec2 p){
 // The healer cups a small warm light that swells as it is called.
 vec2 rf=p-T0();float gl=g*g*exp(-max(t-TG,0.)*9.);g_em+=wc()*(exp(-dot(rf,rf)/(30.+40.*g))*.9+exp(-dot(rf,rf)/700.)*.12)*gl;
 // The thread of breath: a soft warm ribbon with a brighter head, eaten away from its tail.
 if(vr<.5){float kh=seg(t,TG,TA);kh=kh*kh*(3.-2.*kh);vec2 ad=arcD(p,T0(),T1(),BEND);
 if(t>TG&&ad.x<20.){float tail=max(kh-.55,0.)+seg(t,TA,TA+.35)*.6;float on=step(tail,ad.y)*step(ad.y,kh+.02);
  float along=ad.y*300.;float er=nt(vec2(along*.03-rt*1.7,ad.x*.08)+seed).r;float lk=sat((ad.y-tail)/max(kh-tail,.01));
  float wid=(1.2+3.2*lk*lk)*(1.-seg(t,TA,TA+.3)*.7);float rib=smoothstep(wid,wid*.2,ad.x)*smoothstep(.25,.6,er+lk*.45)*on;
  g_em+=wc()*rib*(.18+.5*lk*lk)*(1.-seg(t,TA+.1,TA+.4));
  vec2 hp=arcAt(T0(),T1(),BEND,kh);vec2 rh=p-hp;g_em+=wc()*exp(-dot(rh,rh)/18.)*.9*step(t,TA+.02)*step(TG,t);}}
 else if(vr<1.5)hands(p);else pillar(p);
 // The ally's wounds close.
 vec2 r=p-B;if(length(r)<TR+4.){
  wound(p,B+vec2(-21.,-17.),B+vec2(17.,12.),2.6,TA+.04,seed);
  wound(p,B+vec2(-4.,-27.),B+vec2(22.,-13.),1.7,TA+.16,seed+3.1);
  wound(p,B+vec2(-19.,-3.),B+vec2(-7.,27.),2.2,TA+.27,seed+5.7);}
 // The light is taken in at the token's edge in two beats, never as a whole even ring.
 float d=length(r);float an=atan(r.y,r.x);float br=nt(vec2(an*1.6+seed,rt*.25)).r;
 float rimB=exp(-pow((d-TR-1.)/2.2,2.))*smoothstep(.3,.7,br+.15);float lit=sat(dot(-r/(d+1e-3),vec2(.5,.866))*.8+.4);
 g_em+=wc()*rimB*(pulse()*.9+.12*seg(h,0.,.2)*exp(-max(h-.4,0.)*.9)*fd)*lit;}
`, part: PHYS_PART + MOTE + MOTIF + `

void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);prm=vec4(0.);kind=4.;pos=vec2(0.);ax=vec2(1.,0.);hw=0.;col=vec4(0.);
 vec2 F0=F+D*4.;
 if(id<14.){// Drawn in to the healer's hands while the light is called.
  float tb=r.x*(TG-.3);float life=.32+.12*r.y;float an=r.z*TAU;vec2 o=F0+vec2(cos(an),sin(an))*(26.+22.*r.w);
  mote(o,(F0-o)/life*.9,t-tb,life,1.1+.8*r2.x,wc()*.55,pos,ax,hw,col);motif(id,kind,col,prm,ax,hw);return;}
 if(id<38.){// Rising off the ally once the light is in: few, slow, drifting up and a little aside.
  float j=id-14.;float tb=TA+.05+j/24.*.9+r.x*.06;float life=.9+.7*r.y;float an=r.z*TAU;vec2 o=B+vec2(cos(an),sin(an))*TR*sqrt(r.w)*.9;
  vec2 v=vec2((r2.x-.5)*14.,-14.-22.*r2.y);mote(o,v,t-tb,life,1.5+1.6*r2.z*r2.z,wc()*(.18+.22*r2.w)*fd,pos,ax,hw,col);
  pos.x+=sin((t-tb)*3.+r.x*6.)*3.;motif(id,kind,col,prm,ax,hw);return;}
 // Shed from the thread's head as it goes, falling behind and going out quickly.
 if(id>=58.)return;float j=id-38.;
 if(vr>.5){float tb=TA+.02+r.x*.12;float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));
  if(vr<1.5)mote(B+dv*TR*.5,dv*(50.+60.*r.w),t-tb,.35+.3*r.y,1.+.8*r2.x,wc()*(.35+.3*r2.z)*fd,pos,ax,hw,col);
  else{tb=mix(TG+.05,1.4,r.x);mote(B+vec2((r.w-.5)*TR*1.1,TR*.3*r2.y),vec2((r2.x-.5)*6.,-70.-60.*r2.y),t-tb,.6+.5*r.y,1.+.9*r2.x,wc()*(.3+.3*r2.z)*fd,pos,ax,hw,col);}
  motif(id,kind,col,prm,ax,hw);return;}float tb=mix(TG+.04,TA-.04,sat(j/20.+(r.x-.5)*.08));float k0=seg(tb,TG,TA);k0=k0*k0*(3.-2.*k0);
 vec2 dd=B-D*(TR+3.)-F0;vec2 nn=vec2(-dd.y,dd.x)/length(dd);vec2 o=mix(F0,B-D*(TR+3.),k0)+nn*-12.*4.*k0*(1.-k0);
 mote(o+vec2((r2.y-.5)*6.,(r2.w-.5)*6.),vec2((r.z-.5)*26.,(r.w-.5)*26.)-D*10.,t-tb,.2+.25*r.y,.8+.7*r2.x,wc()*(.3+.4*r2.z),pos,ax,hw,col);motif(id,kind,col,prm,ax,hw);
}
` }),
  rally: Object.freeze({ count: 60, common: COMMON + `

const float TG=.42,AMB=.42,TW=1.02;
float g;
void setup(){Nn=vec2(-D.y,D.x);fd=1.-smoothstep(TF,2.8,t);g=seg(t,0.,TG);}
vec3 ec(){return sC;}
// Ember i: when it leaves, when it lands, how its path bends and where on the ally's edge it lands.
float tl(int i){return TG+float(i)*.12;}
float ta(int i){return tl(i)+.27;}
float bendOf(int i){return i==0?-20.:i==1?9.:-6.;}
float angOf(int i){return i==0?-2.2:i==1?2.5:-.95;}
vec2 landAt(int i){float a=angOf(i);return B+vec2(cos(a),sin(a))*(TR+1.);}
float kick(){float s=0.;for(int i=0;i<3;i++){float x=t-ta(i);s+=x>0.?exp(-x*12.):0.;}return s;}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 l1p=vec3(B,30.);l1c=ec()*(.8*kick()+.7*seg(t,ta(2),ta(2)+.1)*exp(-max(t-ta(2),0.)*1.1))*fd;
 l2p=vec3(F,18.);l2c=ec()*.9*g*g*exp(-max(t-tl(2),0.)*7.);}
`, scene: LIB + `

void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 // Once all three are in, the stones under the ally catch a low ember light, broken and uneven, that cools.
 float x=t-ta(2);if(x<0.)return;vec2 r=q-B;float d=length(r);float er=nt(q*.02+seed).r*.7+nt(vec2(atan(r.y,r.x)*1.5,seed)).g*.5;
 gem+=ec()*exp(-pow((d-TR-10.-14.*x)/(6.+6.*x),2.))*smoothstep(.45,.75,er-x*.2)*exp(-x*1.6)*.16*fd;}
void body(vec2 p){
 vec2 r=p-B;float d=length(r);float an=atan(r.y,r.x);
 // Struck at the hand: a hot knot that grows and spits, then empties as the embers leave.
 vec2 rf=p-F;float left=0.;for(int i=0;i<3;i++)left+=step(t,tl(i));
 g_em+=ec()*exp(-dot(rf,rf)/(14.+12.*g))*g*g*(.4+.4*left/3.)*exp(-max(t-tl(2),0.)*9.);
 for(int i=0;i<3;i++){float k=seg(t,tl(i),ta(i));if(k<=0.)continue;
  vec2 P0=F,P1=landAt(i);float bd=bendOf(i);
  // In flight: a short hot head on a thin tail that is gone in a moment.
  if(k<1.){float kk=k*k*(2.-k);vec2 ad=arcD(p,P0,P1,bd);float tail=max(kk-.22,0.);float on=step(tail,ad.y)*step(ad.y,kk);
   float lk=sat((ad.y-tail)/max(kk-tail,.01));g_em+=ec()*smoothstep(.4+1.6*lk,0.,ad.x)*on*lk*lk*.8;
   vec2 hp=arcAt(P0,P1,bd,kk);vec2 rh=p-hp;g_em+=mix(ec(),sL,.5)*exp(-dot(rh,rh)/5.)*1.3;}
  // Landed: a notch that burns into the edge and stays, a little apart from the others.
  else{float x=t-ta(i);float a=angOf(i)+.08*sin(x*1.3+float(i));vec2 u=vec2(cos(a),sin(a));vec2 c=B+u*(TR+1.5);vec2 rr=p-c;
   vec2 lq=vec2(dot(rr,u),dot(rr,vec2(-u.y,u.x)));float sz=i==1?6.5:5.;
   float nd=min(sdSeg(lq,vec2(-sz*.9,-sz),vec2(sz*.5,0.)),sdSeg(lq,vec2(-sz*.9,sz),vec2(sz*.5,0.)));
   float burn=exp(-x*6.)*1.4+.5*exp(-max(x-.6,0.)*.7);g_em+=ec()*(smoothstep(1.7,.5,nd)+.25*exp(-nd*nd*.08))*burn*fd;
   g_em+=ec()*exp(-dot(rr,rr)/(30.+200.*x))*exp(-x*9.)*.9;}}
 // The edge given: one whetted glint runs round the ally's rim, quick, and is gone.
 float wk=seg(t,TW,TW+.34);if(wk>0.&&wk<1.){float a0=-2.3+wk*TAU*1.05;float da=mod(an-a0+PI,TAU)-PI;
  float trailA=exp(-max(-da,0.)*3.)*step(da,0.)+exp(-da*da*900.);g_em+=(sM<.5?vec3(1.,.7,.4):sL)*exp(-pow((d-TR-.5)/1.9,2.))*trailA*1.6*sin(PI*wk);}
}
`, part: PHYS_PART + MOTE + MOTIF + `

void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);prm=vec4(0.);kind=0.;pos=vec2(0.);ax=vec2(1.,0.);hw=0.;col=vec4(0.);
 // Sparks: spat at the hand while it is struck, and a few thrown off each landing.
 float tb,life;vec2 o,v;
 if(id<24.){tb=r.x*(TG+.2);life=.12+.15*r.y;float a=r.z*TAU;o=F+vec2(cos(a),sin(a))*3.;v=vec2(cos(a),sin(a))*(40.+70.*r.w)+D*30.;}
 else{int i=int(mod(id,3.));tb=ta(i)+r.x*.03;life=.12+.2*r.y;float a=angOf(i)+(r.z-.5)*2.2;o=landAt(i);v=vec2(cos(a),sin(a))*(50.+90.*r.w);}
 float age=t-tb;if(age<0.||age>life)return;float k=age/life;pos=o+v*age*(1.-.5*k);
 hw=.55+.4*r2.x;ax=v*.03*(1.-k)+normalize(v)*hw;col=vec4(mix(ec(),sL,.4)*1.4,1.-k*k);if(id>=24.)motif(id,kind,col,prm,ax,hw);}
` }),
  judge: Object.freeze({ count: 30, common: COMMON + `

const float TW=.3,TS=.82,AMB=.41;
float h,wr;vec2 Bk;
void setup(){Nn=vec2(-D.y,D.x);fd=1.-smoothstep(TF,2.8,t);h=t-TS;wr=seg(t,TW,TW+.32);Bk=B+D*kb;}
vec3 gc(){return sC;}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 float dsc=t<TS?1.:0.;l1p=vec3(Bk,40.+60.*(1.-seg(t,TW,TS)));l1c=gc()*(.5*wr*dsc+1.4*exp(-max(h,0.)*9.)*step(0.,h)+.22*seg(h,0.,.2))*fd;
 l2p=vec3(F,18.);l2c=gc()*.5*seg(t,0.,TW)*exp(-max(t-TS,0.)*4.);}
`, scene: LIB + `

void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 // Under the sigil the floor takes its light, and on the stamp a low ring of it runs out and goes.
 vec2 r=q-B;float d=length(r);if(h>0.){float er=nt(q*.018+seed).g;gem+=gc()*exp(-pow((d-TR-6.-60.*(1.-exp(-h*4.)))/(4.+h*14.),2.))*smoothstep(.3,.6,er)*.25*exp(-h*3.)*fd;}}
// The sigil at r, of radius R, turned by a, and how much of it has been written (an angle sweep).
float sigil(vec2 r,float R,float a,float wrt){vec2 w=(vec2(nt(r*.03+rt*.4).r,nt(r*.03+rt*.4+.5).g)-.5)*(1.5+3.*(1.-wrt));
 float v=hasTex5>.5?m5(0,r+w,R,a):smoothstep(.18,.08,abs(length(r)/R-.62))*step(.4,nt(vec2(atan(r.y,r.x)*2.,1.)).r);
 float an=mod(atan(r.y,r.x)-a+PI*.75,TAU)/TAU;return v*smoothstep(wrt*1.08-.02,wrt*1.08-.12,an);}
// The other two marks. Brand: nothing is written in the air; the sigil burns into the token from one point
// outward behind a white-hot edge, with a lick of smoke, and smoulders as the sigil does. Chain: a heavy chain
// (a painted mask) falls round the target in a double loop, turning, tightens with a jolt and a glint, and stays.
void mark2(vec2 p,vec2 r,float d){float a=seed+.05*seg(h,0.,2.);float x=max(h,0.);float er=nt(p*.05+seed).r;
 if(vr<1.5){float v=sigil(r,44.,a,1.);vec2 o=vec2(cos(seed*2.),sin(seed*2.))*14.;float bf=seg(t,TS-.3,TS+.1);bf=bf*(2.-bf);
  float rr=length(r-o)/64.+(er-.5)*.2;float on=smoothstep(bf+.02,bf-.04,rr)*step(.001,bf);float edge=exp(-pow((rr-bf)/.045,2.))*step(.001,bf)*(1.-step(.999,bf));
  float m=smoothstep(.1,.6,v);smoke(vec3(.03,.012,.004)*sK,smoothstep(.12,.4,v)*on*.85*fd);float sm=.24+.06*sin(rt*2.3)*(.6+.4*er);
  g_em+=mix(gc(),sL,.6)*m*edge*1.5*fd+gc()*m*on*(sm*seg(t,TS-.1,TS+.2)+.7*exp(-x*7.)*step(0.,h))*fd;
  g_em+=gc()*exp(-d*d/1200.)*exp(-x*14.)*.35*step(0.,h);
  float sw=nt(vec2(r.x*.05+seed,r.y*.035+rt*.8)).r;float sl=smoothstep(.5,.78,sw)*smoothstep(70.,12.,length(r+vec2(0.,25.*seg(t,TS-.2,TS+1.))))*seg(t,TS-.25,TS+.05)*(1.-seg(t,TS+.15,TS+1.3));
  smoke(vec3(.035,.032,.03)*sK,sl*.45);}
 else{float sc=t<TS?mix(1.9,1.,pow(seg(t,TW+.1,TS),2.)):1.+.06*exp(-x*12.)*sin(x*42.)-.05*seg(x,0.,.7);
  float an=seed*1.3+(1.-seg(t,TW+.1,TS))*1.3;float vis=seg(t,TW+.1,TW+.35);
  float v=hasTex6>.5?m6(2,r/sc,64.,an):sigil(r/sc,44.,an,1.);float vs=hasTex6>.5?m6(2,(r-vec2(4.,6.))/sc,64.,an):0.;
  float firm=t<TS?.3+.5*vis:1.;float cv=smoothstep(.1,.26,v)*vis*firm*fd;shade(smoothstep(.1,.26,vs)*vis*.5*fd);
  vec3 c=(mix(vec3(.02,.02,.022),vec3(.1,.095,.09),smoothstep(.25,.6,v))+vec3(.24,.22,.19)*smoothstep(.68,.92,v))*sK;smoke(c,cv);
  g_em+=sL*smoothstep(.7,.95,v)*cv*1.3*exp(-x*14.)*step(0.,h)+gc()*smoothstep(.55,.9,v)*cv*(.06+.03*sin(rt*2.+er*4.))*seg(h,0.,.2);
  g_em+=gc()*exp(-d*d/1200.)*exp(-x*14.)*.4*step(0.,h);}}
void body(vec2 p){
 // The line of sight: thin and cold, drawn out from the caster, and gone soon after the stamp.
 vec2 a0=F,b0=Bk-D*(TR+4.);float ds=sdSeg(p,a0,b0);float k=dot(p-a0,b0-a0)/dot(b0-a0,b0-a0);
 float los=seg(t,.08,TW+.12);float on=step(k,los)*(1.-seg(t,TS+.1,TS+.7));float br=nt(vec2(k*5.3-rt*.9,seed)).r*.65+nt(vec2(k*17.-rt*2.3,seed+.5)).g*.35;
 g_em+=gc()*smoothstep(1.,.2,ds)*on*smoothstep(.4,.62,br)*.3;
 vec2 rf=p-F;g_em+=gc()*exp(-dot(rf,rf)/14.)*seg(t,0.,TW)*exp(-max(t-TS,0.)*6.)*.8;
 // Over the target: written, turning, then drawn in and dropped on the token.
 vec2 r=p-Bk;float d=length(r);if(d>130.)return;
 if(vr>.5){mark2(p,r,d);return;}
 float k2=seg(t,TW+.22,TS);k2=k2*k2*k2;float R=mix(92.,44.,k2);float a=seed+(1.-seg(t,TW,TS))*1.1+.05*seg(h,0.,2.);
 if(t<TS){float v=sigil(r,R,a,wr);g_em+=gc()*v*(.16+.6*k2);
  // A fainter echo behind, a beat late and a little turned, so the drop reads as motion.
  float R2=mix(92.,44.,seg(t-.05,TW+.22,TS)*seg(t-.05,TW+.22,TS)*seg(t-.05,TW+.22,TS));g_em+=gc()*sigil(r,R2,a+.12,wr)*.1*k2;}
 else{
  // Burned in: white-gold for an instant, then an ember brand that smoulders on the token.
  float v=sigil(r,44.,a,1.);float er=nt(p*.04+seed).r;float st=exp(-h*14.);
  smoke(vec3(.03,.012,.004)*sK,smoothstep(.12,.4,v)*.85*fd);
  vec3 c=mix(gc(),sL,st);float sm=.24+.06*sin(rt*2.3)*(.6+.4*er);
  g_em+=c*smoothstep(.1,.6,v)*(st*1.8+sm*seg(h,0.,.15))*fd;
  g_em+=gc()*exp(-d*d/1200.)*st*.5;}
}
`, part: PHYS_PART + MOTE + MOTIF + `

void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);prm=vec4(0.);kind=0.;pos=vec2(0.);ax=vec2(1.,0.);hw=0.;col=vec4(0.);
 // Cinders thrown off the stamp, and later a few that lift off the brand.
 if(id<18.){vec2 vel;float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));sparkP(r,r2,B+dv*14.,dv,1.,t-TS-r.x*.02,180.,pos,ax,hw,col);col.rgb*=vec3(1.,.8,.55);return;}
 float tb=TS+.4+r.x*1.6;float life=.6+.5*r.y;float an=r.z*TAU;vec2 o=B+vec2(cos(an),sin(an))*18.*sqrt(r.w);
 mote(o,vec2((r2.x-.5)*8.,-10.-12.*r2.y),t-tb,life,.8+.6*r2.z,gc()*.45*fd,pos,ax,hw,col);kind=4.;motif(id,kind,col,prm,ax,hw);}
` }),
  mind: Object.freeze({ count: 0, common: COMMON + `

const float TG=.45,TH=.6,AMB=.41;
float g,h,GH;vec2 Bk;
void setup(){Nn=vec2(-D.y,D.x);fd=1.-smoothstep(TF,2.8,t);g=seg(t,0.,TG);h=t-TH;Bk=B+D*kb;GH=h>0.?(1.-exp(-h*40.))*exp(-h*3.2):0.;}
vec3 mc(){return sC;}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 l1p=vec3(B,34.);l1c=mc()*(.45*exp(-max(h,0.)*12.)*step(0.,h))*fd;l2p=vec3(A,30.);l2c=mc()*.35*g*g*exp(-max(t-TH,0.)*8.);}
`, scene: LIB + `

vec2 ghostOff(){float x=max(h,0.);return vec2(sin(x*37.+seed),cos(x*29.+seed*1.3))*15.*GH;}
// A ring of bent air: pushes the floor out at radius R, uneven round its length.
vec2 ring(vec2 r,float R,float w,float amp){float d=length(r);float an=atan(r.y,r.x);float u=.55+.9*nt(vec2(an*1.2+seed,R*.01)).r;return r/(d+1e-3)*exp(-pow((d-R)/w,2.))*amp*u;}
// How hard the air is pushed at p. The page bent the floor by this; an overlay can't read the map, so it
// is drawn as a faint veil (body) beside the thin pale edges.
vec2 bend(vec2 p){vec2 o=vec2(0.);vec2 ra=p-A;
 // Drawn in to the caster's head, ring after ring.
 for(int i=0;i<3;i++){float k=fract(g*1.6+float(i)*.37);float R=TR+6.+70.*(1.-k);o+=ring(ra,R,6.,-3.5*k*(1.-k)*4.)*step(.05,g)*step(t,TG+.05);}
 // The spike: a thin band of bent air that crosses in an instant.
 float k=seg(t,TG,TH);if(k>0.&&k<1.){vec2 a0=A+D*(TR+2.),b0=Bk-D*(TR-4.);float x=dot(p-a0,D),y=dot(p-a0,Nn);float L=length(b0-a0);float hx=k*L;
  o+=Nn*sign(y)*exp(-y*y/16.)*smoothstep(hx-150.,hx,x)*step(x,hx)*step(0.,x)*5.;}
 if(h>0.){vec2 rb=p-Bk;o+=ring(rb,TR+150.*(1.-exp(-h*4.)),8.+h*20.,9.*exp(-h*4.));o+=ring(rb,TR+90.*(1.-exp(-max(h-.12,0.)*4.)),6.+h*14.,6.*exp(-max(h-.12,0.)*4.))*step(.12,h);
  // The daze: the air round the target keeps trembling, less and less.
  float dz=seg(h,.2,.5)*(1.-seg(t,1.9,2.6));o+=(vec2(nt(p*.03+vec2(rt*1.7,0.)).r,nt(p*.03+vec2(0.,rt*1.9)).g)-.5)*7.*dz*exp(-length(rb)*length(rb)/3000.);}
 return o;}
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){}
void body(vec2 p){
 vec2 bw=bend(p);smoke(sM<.5?vec3(.5,.52,.66):sC*.8,sat(length(bw)*.045)*.4*fd);
 // The target's two pale doubles, drawn as broken outlines since the token itself can't be copied.
 if(GH>.01){vec2 go=ghostOff();float d1=length(p-Bk-go),d2=length(p-Bk-vec2(go.y,-go.x)*.8-go*.5);
  g_em+=mc()*(exp(-pow((d1-TR)/1.6,2.))*.5+exp(-pow((d2-TR)/1.6,2.))*.35)*GH;}
 // Only thin pale edges show the bent air: on the spike's path and on the first ring out of the target.
 float k=seg(t,TG,TH);vec2 a0=A+D*(TR+2.),b0=Bk-D*(TR-4.);float x=dot(p-a0,D),y=dot(p-a0,Nn);float hx=k*length(b0-a0);
 if(k>0.&&k<1.)g_em+=mc()*exp(-y*y/1.5)*smoothstep(hx-90.,hx,x)*step(x,hx)*step(0.,x)*.6;
 vec2 ra=p-A;float da=length(ra);g_em+=mc()*exp(-pow((da-TR-3.)/2.,2.))*g*g*step(t,TH)*.25;
 if(h>0.){vec2 rb=p-Bk;float d=length(rb);float an=atan(rb.y,rb.x);float R=TR+150.*(1.-exp(-h*4.));float br=nt(vec2(an*.35+seed,1.)).r*.7+nt(vec2(an*.9+seed,2.)).g*.3;
  g_em+=mc()*exp(-pow((d-R)/2.5,2.))*smoothstep(.35,.7,br)*.35*exp(-h*5.);
  g_em+=mc()*exp(-d*d/300.)*exp(-h*22.)*.35;
  // The daze, seen: a faint broken circlet of pale light turning slowly over the target.
  float dz=seg(h,.25,.6)*(1.-seg(t,2.,2.7));float a2=an-rt*.9;float bb=smoothstep(.55,.75,nt(vec2(a2*1.6,seed+2.)).g);
  g_em+=mc()*exp(-pow((d-TR-7.)/1.4,2.))*bb*dz*.4;}
}
`, part: PHYS_PART + MOTE + `
// Nothing is drawn as a sprite: the air does it all.
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){pos=vec2(0.);ax=vec2(1.,0.);hw=0.;kind=0.;col=vec4(0.);prm=vec4(0.);}
` }),
  ward: Object.freeze({ count: 44, common: COMMON + `

const float TG=.5,TL=.74,TO=1.75,AMB=.42;
float g,h,sk;
void setup(){Nn=vec2(-D.y,D.x);fd=1.-smoothstep(TF,2.8,t);g=seg(t,0.,TG);h=t-TL;sk=seg(t,TO,TO+.55);}
vec3 pc(){return sC;}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 l1p=vec3(B+vec2(-30.,-40.),60.);l1c=pc()*(.25*g+1.1*exp(-max(h,0.)*8.)*step(0.,h)+.35*(1.-sk)*step(0.,h))*fd;
 l2p=vec3(F,20.);l2c=pc()*.9*g*g*exp(-max(t-TG,0.)*6.);}
`, scene: LIB + `

// How far out a shard at angle an still is: each comes in at its own moment, so the ring never moves as one.
float reach(float an){float k=nt(vec2(an*.45+seed,.3)).r;float ts=mix(TG-.06,TL-.03,k);float x=sat((t-ts)/(TL-ts+.001));
 float o2=t<TL?1.+.45*(1.-x*x):1.;return o2+.06*exp(-max(h,0.)*14.)*step(0.,h)*sin(h*60.);}
// The shard ring at q: x its paint (0 to 1), y cover.
vec2 shards(vec2 r,float lift){float d=length(r);float an=atan(r.y,r.x);float sc=reach(an)*lift;float a=seed*1.7+.25*seg(t,TL,TO)+(1.-sc)*.4;
 if(hasTex5<.5){float cell=nt(vec2(an*1.1,d*.02)+seed).b;float band=smoothstep(36.,40.,d/sc)*smoothstep(76.,70.,d/sc);return vec2(.45+.3*cell,band*step(.25,cell));}
 float v=m5(2,r/sc,84.,a);return vec2(v,smoothstep(.07,.17,v));}
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 // A faint pale circle where the shards will stand, while the ward is called.
 vec2 r=q-B;float d=length(r);float er=nt(q*.015+seed).g;
 gem+=pc()*exp(-pow((d-58.)/14.,2.))*g*g*(1.-step(TL,t))*.05*smoothstep(.3,.6,er);
 // Scuffs where the shards bit into the floor.
 float sc=smoothstep(.62,.72,nt(q*.05+seed).r)*exp(-pow((d-74.)/7.,2.))*seg(h,0.,.05);alb*=1.-sc*.45*fd;}
// The other shapes come in the same way, each part at its own moment, and go the same way.
// Rune shell: a broken ring of invented glyphs, drawn as light over a dark backing so it reads, spun in and
// turning slowly while it holds. Bone cage: curved bones close in over the ally as solid paint, lit pale on top.
float glyphs(vec2 r,float a){return hasTex6>.5?m6(0,r,84.,a):shards(r,1.).x*shards(r,1.).y;}
float bones(vec2 r,float a){return hasTex6>.5?m6(1,r,80.,a):shards(r,1.).x*shards(r,1.).y;}
void cage(vec2 p,vec2 r,float d){if(d>130.||t<.08)return;
 float rise=seg(t,.08,TG);float er=nt(p*.02+seed*.3).r*.7+nt(p*.07+seed).g*.3;float keep=smoothstep(sk,sk+.12,er+.06)*(1.-step(.999,sk));
 float sc=reach(atan(r.y,r.x));float lk=exp(-max(h,0.)*10.)*step(0.,h);float firm=t<TL?.3+.5*rise*rise:1.;
 if(vr<1.5){float a=seed*1.3+2.4*(1.-seg(t,.08,TL))*(1.-seg(t,.08,TL))+.4*seg(t,TL,TO+.6);
  float v=glyphs(r/sc,a);shade(smoothstep(.08,.3,glyphs((r-vec2(2.,3.))/sc,a))*keep*.5*rise);
  float on=smoothstep(.14,.4,v)*keep*firm*rise;
  g_em+=pc()*on*(.035+.09*smoothstep(.5,.92,v)+lk*.9*smoothstep(.35,.85,v)+.025*sin(rt*2.1+d*.08)*step(0.,h));}
 else{float a=seed*1.1+.15*seg(t,TL,TO)+(1.-sc)*.35;
  float v=bones(r/sc,a);float inr=mix(.62,1.,smoothstep(TR-4.,TR+8.,d));float cv=smoothstep(.08,.22,v)*keep*firm*rise*inr;
  shade(smoothstep(.08,.22,bones((r-vec2(4.,6.))/sc,a))*.55*rise*keep*inr);
  vec3 c=(mix(vec3(.022,.02,.017),vec3(.08,.074,.06),smoothstep(.2,.6,v))+vec3(.13,.12,.1)*smoothstep(.68,.94,v))*sK;smoke(c,cv);
  g_em+=pc()*smoothstep(.66,.93,v)*cv*1.1*lk;}}
void body(vec2 p){
 vec2 r=p-B;float d=length(r);
 // The caster's lifted hand: a small cold-pale light.
 vec2 rf=p-F;g_em+=pc()*exp(-dot(rf,rf)/60.)*g*g*exp(-max(t-TG,0.)*8.)*.7;
 if(vr>.5)cage(p,r,d);
 else if(d<130.&&t>.08){
  // Lifted shards hang low and see-through; they firm up as they come in.
  float rise=seg(t,.08,TG);float er=nt(p*.02+seed*.3).r*.7+nt(p*.07+seed).g*.3;float keep=smoothstep(sk,sk+.12,er+.06)*(1.-step(.999,sk));
  vec2 s0=shards(r-vec2(4.,6.)*(1.+.6*(t<TL?1.:0.)),1.);shade(s0.y*.55*rise*keep);
  vec2 s=shards(r,1.);float firm=t<TL?.35+.45*rise*rise:1.;float cv=s.y*keep*firm*rise;
  float lit=smoothstep(.62,.9,s.x);vec3 c=(mix(vec3(.018,.019,.022),vec3(.09,.088,.085),smoothstep(.15,.6,s.x))+vec3(.26,.24,.21)*lit)*sK;
  smoke(c,cv);
  // The lock: one pale glint along the seams, and the seams keep a low warm line while it holds.
  float seamv=smoothstep(.17,.07,s.x)*smoothstep(.0,.04,s.x)*smoothstep(34.,40.,d)*smoothstep(80.,70.,d);
  g_em+=pc()*(lit*cv*1.3*exp(-max(h,0.)*16.)*step(0.,h)+seamv*.1*seg(h,0.,.06)*(1.-sk)*keep);}
 // What stays: a thin pale band round the token, broken where it faces away from the light.
 float lt=sat(dot(-r/(d+1e-3),vec2(.5,.866))*.7+.45);float bb=nt(vec2(atan(r.y,r.x)*2.+seed,.7)).g;
 g_em+=pc()*exp(-pow((d-TR-2.5)/1.4,2.))*smoothstep(.25,.55,bb)*lt*seg(t,TO+.2,TO+.6)*.55*fd;}
`, part: PHYS_PART + MOTE + MOTIF + `

void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);prm=vec4(0.);kind=1.;pos=vec2(0.);ax=vec2(1.,0.);hw=0.;col=vec4(0.);
 float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));
 if(id<26.){// Dust kicked out where the shards bite the floor.
  dustP(r,B+dv*(66.+10.*r.w),dv*(18.+40.*r2.y),t-TL-r.x*.05,.6+.5*r.y,3.+4.*r2.x,pos,ax,hw,col,prm);col.a*=.8;if(vr>.5&&vr<1.5)col.a*=.3;return;}
 // A few chips of iron struck off on the lock.
 vec2 vel;dropP(r,r2,B+dv*54.,dv,.6,t-TL,140.,pos,vel);float age=t-TL;if(age<0.||age>.9)return;
 kind=6.;hw=1.4+1.6*r2.z;ax=normalize(vel+1e-3)*hw*1.3;col=vec4(vec3(.16,.155,.15)*sK,1.-seg(age,.6,.9));prm=vec4(r.y*6.,vec3(.02)*sK);
 // Glyphs strike sparks of their own light, not chips; bones chip pale.
 if(vr>.5){if(vr<1.5){kind=0.;hw=.55;ax=normalize(vel+1e-3)*4.;col=vec4(pc()*1.1,1.-seg(age,.2,.45));}else col.rgb=vec3(.2,.19,.16)*sK;}}

` }),
  curse: Object.freeze({ count: 0, common: COMMON + `

const float TG=.5,TS=.78,AMB=.4;
float g,h;vec2 Bk;
void setup(){Nn=vec2(-D.y,D.x);fd=1.-smoothstep(TF,2.8,t);g=seg(t,0.,TG);h=t-TS;Bk=B+D*kb;}
vec3 bc(){return sC;}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 l1p=vec3(B,26.);l1c=bc()*(1.1*exp(-max(h,0.)*5.)*step(0.,h)+.2*seg(h,0.,.3)*exp(-max(h,0.)*.8))*fd;
 l2p=vec3(F,18.);l2c=bc()*.5*g*exp(-max(t-TG,0.)*6.);}
`, scene: LIB + `

// The seep: a crooked line of black from the caster's feet to the target's, wider and wetter as it goes.
float seep(vec2 q){vec2 a=A+D*(TR+2.),b=Bk-D*(TR-2.);vec2 ba=b-a;float L=length(ba);float x=dot(q-a,ba/L);float y=dot(q-a,vec2(-ba.y,ba.x)/L);
 float k=x/L;if(k<-.02||k>1.02)return 0.;float run=seg(t,TG,TS+.02);if(k>run)return 0.;
 float wig=(nt(vec2(x*.012,seed)).r-.5)*22.+(nt(vec2(x*.05,seed+.4)).g-.5)*6.;float w=2.+3.5*k+(nt(vec2(x*.09,seed+.8)).b-.5)*1.6;
 return smoothstep(w,w*.3,abs(y-wig*sin(PI*k)))*(1.-seg(t,TS+.3,TS+1.4)*(1.-k*.6));}
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 float s=seep(q);alb=mix(alb,vec3(.006,.003,.006),s*.9);gem+=bc()*s*.05*exp(-max(h,0.)*2.)*step(.0,t-TG);
 // The stain the thorns leave, soaked in from their ring and lasting.
 if(h>0.){vec2 r=q-B;float d=length(r);float er=nt(q*.017+seed).r*.7+nt(q*.05).g*.3;
  float st=smoothstep(TR+26.*seg(h,0.,.4)+4.,TR+2.,d+(er-.5)*24.);alb=mix(alb,vec3(.01,.004,.008),st*.75*seg(h,.05,.5)*fd);}}
// The thorns at r: two reads of one painted ring, turned and sized apart and pulled about unevenly.
vec2 thorns(vec2 r,float sc){vec2 w=(vec2(nt(r*.02+seed).r,nt(r*.02+seed+.5).g)-.5)*9.;
 float v1=m5(1,(r+w)/sc,74.,seed*2.1),v2=m5(1,(r-w*.7)/(sc*.9),74.,seed*2.1+2.4)*.75;
 if(hasTex5<.5){float an=atan(r.y,r.x),d=length(r)/sc;v1=smoothstep(.55,.7,nt(vec2(an*3.,d*.08)+seed).r)*smoothstep(26.,32.,d)*smoothstep(50.,42.,d);v2=0.;}
 return vec2(max(v1,v2),max(v1,v2));}
void body(vec2 p){
 vec2 rf=p-F;float dk=g*exp(-max(t-TG,0.)*5.);
 // The caster's hand drinks the light: a hollow of black, a bruised edge.
 float rr=length(rf);smoke(vec3(.004,.002,.005),exp(-rr*rr/90.)*dk*.85);g_em+=bc()*exp(-pow((rr-7.-4.*dk)/2.5,2.))*dk*.16*smoothstep(.3,.7,nt(vec2(atan(rf.y,rf.x)*1.5,rt)).r+.2);
 if(h<-.06)return;vec2 r=p-Bk;float d=length(r);if(d>95.)return;
 // Snaps shut from outside with a little give, then tightens and sinks in.
 float x=max(h,0.);float sc=1.+.8*exp(-x*22.)-.08*seg(x,.1,.9);float er=nt(p*.025+seed).r*.75+nt(p*.09+seed).b*.25;
 float sink=seg(t,1.35,2.2);float keep=smoothstep(sink,sink+.14,er)*(1.-step(.999,sink))*seg(h,-.06,0.);
 vec2 th=thorns(r,sc);float cv=smoothstep(.12,.3,th.x)*keep;
 shade(smoothstep(.1,.3,thorns(r-vec2(3.,4.),sc).x)*keep*.5);
 vec3 c=mix(vec3(.008,.006,.007),vec3(.05,.03,.035),smoothstep(.4,.9,th.x))*sK;smoke(c,cv);
 g_em+=bc()*smoothstep(.78,1.,th.x)*cv*(1.6*exp(-x*8.)+.1);
 // The token is dimmed: a bruised dark soaks in from the thorns and stays.
 float dim=smoothstep(TR+1.,TR-10.,d+(er-.5)*14.)*seg(h,.05,.6)*(1.-.35*seg(t,2.2,2.8))*fd;smoke(vec3(.012,.004,.01),dim*.42);}
`, part: PHYS_PART + MOTE + `
// Nothing is drawn as a sprite.
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){pos=vec2(0.);ax=vec2(1.,0.);hw=0.;kind=0.;col=vec4(0.);prm=vec4(0.);}
` }),
  ash: Object.freeze({ count: 72, common: COMMON + `

const float TD=.3,TO=.64,TJ=.68,TI=.72,TN=.95,AMB=.42;
const vec2 A0=vec2(170.,185.);
// Where it arrives: the second token's place.
#define Q B
float dv,av,TKV;
void setup(){Nn=vec2(-D.y,D.x);fd=1.-smoothstep(TF,2.8,t);dv=seg(t,TD,TO);av=seg(t,TI,TN);TKV=t<TJ?1.-dv*dv:av;}
vec3 ac(){return sC;}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 l1p=vec3(A0,26.);l1c=ac()*.5*sin(PI*dv)*fd;
 l2p=vec3(Q,26.);l2c=ac()*(.45*sin(PI*av)+.5*exp(-max(t-TN,0.)*9.)*step(TN,t))*fd;}
`, scene: LIB + `

// Eaten from the rim in on leaving, grown from the middle out on arriving; n is how deep in a point sits.
float depth(vec2 r){return nt(r*.045+seed).r*.55+nt(r*.13+seed+.3).g*.15+(1.-length(r)/TR)*.5;}
float front(){return t<TJ?dv*1.2-.08:(1.-av)*1.2-.08;}
float tokVis(vec2 r){return smoothstep(front(),front()+.06,depth(r));}
// A ring of soot where the caster stood, with a few embers dying in it.
void soot(vec2 q,vec2 c,float x,inout vec3 alb,inout vec3 gem){if(x<0.)return;vec2 r=q-c;float d=length(r);
 float er=nt(q*.02+c*.01).r*.7+nt(q*.06).g*.3;float m=smoothstep(TR+10.+14.*sat(x*3.),TR-6.,d+(er-.5)*22.)*sat(x*4.);alb=mix(alb,vec3(.012,.011,.011),m*.8);
 float em=smoothstep(.72,.8,nt(q*.09+c).b)*m*smoothstep(TR-8.,TR+4.,d);gem+=ac()*em*.5*exp(-x*2.2)*fd;}
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){soot(q,A0,t-TO+.1,alb,gem);soot(q,Q,t-TN+.05,alb,gem);}
void body(vec2 p){
 vec2 r=p-A;float d=length(r);
 // The line of embers where the token is being eaten, or grown back.
 if(d<TR+2.&&((t>TD&&t<TJ)||(t>TI&&t<TN+.05))){float fr=front();float n=depth(r);float b=exp(-pow((n-fr-.015)/.018,2.));float inr=step(length(r),TR+1.);g_em+=ac()*b*.75*inr;smoke(vec3(.015,.012,.011),smoothstep(fr+.13,fr+.03,n)*smoothstep(fr-.01,fr+.02,n)*.85*inr);}
 // Ash hangs in the air between the two spots for a moment: a dark, torn smear.
 vec2 ad=arcD(p,A0+D*0.,Q,-10.);float sm=seg(t,TO-.12,TJ)*(1.-seg(t,TI,TN+.3));
 if(sm>0.){float n=nt(vec2(ad.y*6.-t*2.,ad.x*.12)+seed).r;smoke(vec3(.02,.018,.018),smoothstep(13.,0.,ad.x)*smoothstep(.35,.7,n)*sm*.85);}
}
`, part: PHYS_PART + MOTE + MOTIF + `

void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);prm=vec4(0.);kind=6.;pos=vec2(0.);ax=vec2(1.,0.);hw=0.;col=vec4(0.);
 vec2 dq=normalize(Q-A0);
 if(id<26.){// Flakes lift off the caster as it is eaten and stream off toward where it is going.
  float tb=mix(TD,TO,r.x);float age=t-tb;float life=.35+.3*r.y;if(age<0.||age>life)return;float k=age/life;float an=r.z*TAU;
  vec2 o=A0+vec2(cos(an),sin(an))*TR*(.6+.4*r.w);pos=o+(dq*(90.+140.*r2.x)+vec2(cos(an),sin(an))*20.)*age*age*2.+vec2(0.,-12.)*age;
  hw=(2.2+3.2*r2.y)*(1.-k*.6);ax=vec2(cos(r2.z*9.+age*8.),sin(r2.z*9.+age*8.))*hw*1.4;col=vec4(vec3(.07,.064,.06)*sK,1.-k*k);prm=vec4(r2.w*6.,vec3(.012)*sK);
  if(r2.x>.75){kind=0.;hw=.6;ax=dq*3.;col=vec4(ac()*1.2,(1.-k));}else if(sM>.5){hw*=.55;motif(id,kind,col,prm,ax,hw);}return;}
 if(id<52.){// And pull in where it arrives, out of nothing.
  float tb=mix(TO-.04,TN-.12,r.x);float life=.22+.12*r.y;float age=t-tb;if(age<0.||age>life)return;float k=age/life;float an=r.z*TAU;
  vec2 o=Q+vec2(cos(an),sin(an))*(40.+40.*r.w)-dq*30.*r2.x;pos=mix(o,Q+vec2(cos(an),sin(an))*8.*r2.y,k*k);
  hw=(2.+3.*r2.y)*(.4+.6*k);ax=vec2(cos(r2.z*9.),sin(r2.z*9.))*hw*1.4;col=vec4(vec3(.07,.064,.06)*sK,sat(k*3.));prm=vec4(r2.w*6.,vec3(.012)*sK);if(sM>.5){hw*=.55;motif(id,kind,col,prm,ax,hw);}return;}
 // Puffs of ash: as it goes, and thrown out as it lands; eaten away, not faded.
 bool land=id>=62.;vec2 c=land?Q:A0;float tb=land?TN+r.x*.04:mix(TD,TO,r.x);float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));
 dustP(r,c+dv*TR*.8,dv*(land?70.:20.)+vec2(0.,land?0.:-10.),t-tb,.6+.5*r.y,4.+5.*r2.x,pos,ax,hw,col,prm);kind=1.;col.rgb=vec3(.03,.028,.027);col.a*=land?1.1:.8;}
` }),
});

/**
 * The tail every look shares: the blow tail's decal and token masks, with
 * the floor's own light kept (the blows have none) and the same alpha rule.
 * Ar is the caster's real centre, which the floor marks stay off.
 */
export const LEVEL1_TAIL = `
uniform vec2 Ar;
const float FLOOR_LIT=.62;
void main(){vec2 p=(vec2(uv.x,1.-uv.y)*res-uOrg)/uPx-shk;setup();
 vec3 a0=vec3(0.),a1=vec3(1.),gem=vec3(0.),g1=vec3(0.),n=vec3(0.,0.,1.);float wet=0.;
 ground(p,0.,a0,gem,n,wet);ground(p,0.,a1,g1,n,wet);
 dM=clamp(a1-a0,0.,1.);dC=max(a0,0.)*FLOOR_LIT;
 float under=smoothstep(rA*.8,rA*.97,length(p-Ar))*smoothstep(rB*.8,rB*.97,length(p-B))*fd;
 vec3 l1p,l1c,l2p,l2c;lights(l1p,l1c,l2p,l2c);vec2 m1=p-l1p.xy,m2=p-l2p.xy;
 vec3 pool=(l1c*exp(-dot(m1,m1)/(l1p.z*l1p.z*2.5))+l2c*exp(-dot(m2,m2)/(l2p.z*l2p.z*2.5)))*POOL;
 body(p);
 float keep=mix(1.,dot(dM,vec3(.3,.55,.15)),under);
 vec3 col=(dC+gem)*under*(1.-g_sm.a)+pool*(1.-g_sm.a*.7)+g_sm.rgb+g_em;
 float a=max(1.-keep*(1.-g_sm.a),clamp(max(col.r,max(col.g,col.b)),0.,1.));
 o=vec4(col,min(a,1.));}`;
