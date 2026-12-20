// Copied unchanged from the Chronicle Sync Foundry module (scripts/_spell-fx-blow-shader.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * Weapon blows: a blade, a dagger, a blunt smash, a claw, a bite, an arrow, a
 * javelin, a thrown axe and a grab, each approved on the physical attacks
 * card. This is that page's shader text made into a see-through overlay the
 * way the comet was (_spell-fx-strike-shader.mjs, whose head and sprite pass
 * these share): the page's floor, its two drawn tokens, their shadows, the
 * floor lighting, the floor's bending and the squeeze of the grabbed target
 * (both need the map's pixels, which an overlay can't read) and the grim
 * grade are left out. Each blow's ground() still writes the floor as the page
 * did; BLOW_TAIL runs it twice to turn that into a decal (what it darkens,
 * what it lays on), kept off both token discs. Steel, wood, bone, blood and
 * dust keep their own drained colours; the only light is struck metal.
 *
 * Positions are the page's pixels along the blow: the shapes the page drew
 * facing right are turned with D, so a blow aimed any way looks the same.
 * The hit-stop, the shake and the knock-back move only what is drawn here,
 * never a token (_spell-fx-blow.mjs keeps the clock). Blood, dust, cracks
 * and the smears read two packed pictures, assets/fx/marks-a.png and
 * marks-b.png; without them each draws its code-only stand-in.
 */

import { TWIN_DELAY } from './_spell-fx-blow.js';

/**
 * The pictures, in slot order, both clamped: marks-a (red and green burn
 * figures, blue floor cracks) and marks-b (red blood spatter, green dust
 * ring, blue dry-brush smear).
 */
export const BLOW_TEXTURES = Object.freeze([{ name: 'marks-a.png', clamp: true }, { name: 'marks-b.png', clamp: true }]);

const PHYS_COMMON = `
// The page's two pictures by its names; both must be there for the painted path.
#define tx3 fxTex0
#define tx4 fxTex1
#define hasTex3 min(fxHas0,fxHas1)
uniform vec2 shk;uniform float kb;
const float AMB=.46,TF=2.2;
`;
/** Dust seen from above; the lightning comet's strike lifts the same ring. */
export const DUST_LIB=`
// A ring of dust seen from above, two turned copies so it never repeats. R is its outer radius, er how
// far it has been eaten away (0 fresh, 1 gone). x is its shade (bright tops), y its cover.
vec2 dustRing(vec2 r,float R,float er,float sd){float d=length(r);if(d>R*1.08)return vec2(0.);
 float v;if(hasTex3>.5){vec2 u1=rot(sd)*r/(R*2.)+.5,u2=rot(sd*2.3+2.1)*r/(R*1.55)+.5;
  v=max(texture(tx4,u1).g,texture(tx4,clamp(u2,0.,1.)).g*.85);}
 else{float n=nt(r*.011+sd).r,n2=nt(r*.027+sd).g;v=smoothstep(.25,.7,n+n2*.4)*exp(-pow((d/R-.68)/.22,2.));}
 float e=nt(r*.013+sd*.7).g;return vec2(v,smoothstep(er,er+.14,v*(.55+.9*e)-.04));}
vec3 dustCol(float v,float lit){return mix(vec3(.022,.02,.019),vec3(.2,.185,.16)*lit,smoothstep(.3,.95,v));}
`;
const PHYS_LIB=DUST_LIB+`
float sdSeg(vec2 p,vec2 a,vec2 b){vec2 pa=p-a,ba=b-a;return length(pa-ba*sat(dot(pa,ba)/dot(ba,ba)));}
float sdBox(vec2 p,vec2 b){vec2 d=abs(p)-b;return length(max(d,0.))+min(max(d.x,d.y),0.);}
// Solid paint, laid over whatever is under it, and a flat shadow.
void paint(vec3 c,float a){smoke(c,a);}
void shade(float a){smoke(vec3(0.),a);}
// Steel seen from above: dark in the body, a pale bevel on the side that faces the light, a hard bright edge.
vec3 steel(float bevel,float edge){return mix(vec3(.035,.038,.046),vec3(.2,.215,.25),sat(bevel))+vec3(.55,.58,.66)*sat(edge);}
// Blood thrown from a root along dir. The picture's root is its left edge. Returns cover; k runs 0 at the root to 1 at the tip.
float spat(vec2 r,vec2 dir,float len,float wid,float sd,out float k){
 vec2 q=vec2(dot(r,dir),dot(r,vec2(-dir.y,dir.x)));k=q.x/len;vec2 u=vec2(k*.96+.02,q.y/wid+.5);
 if(u.x<0.||u.x>1.||u.y<0.||u.y>1.)return 0.;
 if(hasTex3>.5)return texture(tx4,u).r;
 float n=nt(q*vec2(.004,.02)+sd).r,n2=nt(q*.03+sd).b;return smoothstep(.5,.62,n+(1.-k)*.3-abs(u.y-.5)*1.3)*step(k,1.)*smoothstep(.0,.3,n2+.4-k*.5);}
// What blood does to stone: a dark wet stain.
void bloodFloor(float m,vec2 q,inout vec3 alb,inout vec3 n,inout float wet){m=sat(m);alb=mix(alb,vec3(.2,.008,.007)*(.45+.55*nt(q*.03).g),m*.94);wet=max(wet,m*.9);}
// A four-point glint off polished metal.
float glint(vec2 q,float R){q=abs(q);return smoothstep(sqrt(R),sqrt(R)*.3,sqrt(q.x)+sqrt(q.y));}
`;
// A pale edge where a dark limb, jaw or cord faces the light, so a dark shape still reads on a dark token.
const PHYS_RIM=`
const vec2 LDIR=vec2(-.5,-.866);
// e is the signed distance to the shape's edge (negative inside), nrm the outward normal, w how deep the edge runs.
float litEdge(float e,vec2 nrm,float w){return smoothstep(-w,-w*.25,e)*smoothstep(.6,-.2,e)*sat(dot(nrm,LDIR)*1.15+.05);}
// A limb from S out to W, bowed at the elbow by bend, tapering from rs to rw. x cover, y lit edge, z a soft cover for its shadow.
vec3 limb(vec2 p,vec2 S,vec2 W,float rs,float rw,float bend){vec2 d=W-S;float L=length(d)+1e-3;vec2 E=(S+W)*.5+vec2(-d.y,d.x)/L*bend;float rm=mix(rs,rw,.5);
 vec2 ba=E-S;float h1=sat(dot(p-S,ba)/dot(ba,ba));vec2 c1=S+ba*h1;vec2 bb=W-E;float h2=sat(dot(p-E,bb)/dot(bb,bb));vec2 c2=E+bb*h2;
 float l1=length(p-c1),l2=length(p-c2);float e1=l1-mix(rs,rm,h1),e2=l2-mix(rm,rw,h2);float e=min(e1,e2);vec2 nr=e1<e2?(p-c1)/(l1+1e-3):(p-c2)/(l2+1e-3);
 return vec3(smoothstep(.6,-.6,e),litEdge(e,nr,1.5),smoothstep(6.,-2.,e));}
`;
export const PHYS_PART=`
// A hero style mixes its own colour into a spark by sA.w; 0 (Ember, and a look that sets none) leaves it as it was.
uniform vec4 sA;
// A spark of struck steel: quick, short, slowed hard by the air.
void sparkP(vec4 r,vec4 r2,vec2 o,vec2 dir,float spread,float age,float sp,out vec2 pos,out vec2 ax,out float hw,out vec4 col){
 float life=.07+.36*r.y*r.y;hw=0.;col=vec4(0.);pos=o;ax=vec2(1.,0.);if(age<0.||age>life)return;float k=age/life;
 vec2 dv=rot((r.z-.5)*spread)*dir;float s=sp*(.2+.8*r.w*r.w);float kd=5.+4.*r2.x;
 pos=o+dv*s*(1.-exp(-age*kd))/kd;vec2 vel=dv*s*exp(-age*kd);
 hw=(.5+.8*r2.z)*(1.-k*.5);ax=vel*.024+normalize(vel+1e-3)*hw;
 col=vec4(mix(vec3(.8,.2,.03),vec3(1.9,1.5,.9),pow(1.-k,2.)),(1.-k*k)*1.2);col.rgb=mix(col.rgb,sA.rgb*dot(col.rgb,vec3(.3,.55,.15)),sA.w);}
// A puff of dust: soft, dull, lit from the upper left, thinning as it spreads.
void dustP(vec4 r,vec2 o,vec2 v,float age,float life,float sz0,out vec2 pos,out vec2 ax,out float hw,out vec4 col,out vec4 prm){
 hw=0.;col=vec4(0.);prm=vec4(0.);pos=o;ax=vec2(1.,0.);if(age<0.||age>life)return;float k=age/life;pos=o+v*(1.-exp(-age*3.4))/3.4+vec2(-5.,-9.)*age;
 float sz=sz0*(1.+1.7*(1.-exp(-age*2.6)));ax=vec2(sz,0.);hw=sz;col=vec4(vec3(.07,.069,.066),smoothstep(0.,.12,k)*(1.-smoothstep(.3,1.,k))*.55*fd);prm=vec4(r.x*6.28+age*(r.y-.5)*1.5,-.6,-.7,0.);}
// Something thrown that lands and stays where it stops: a drop of blood, a chip of stone, a splinter.
void dropP(vec4 r,vec4 r2,vec2 o,vec2 dir,float spread,float age,float sp,out vec2 pos,out vec2 vel){
 float kd=4.5+3.*r2.x;vec2 dv=rot((r.z-.5)*spread)*dir;float s=sp*(.15+.85*r.w);age=max(age,0.);
 pos=o+dv*s*(1.-exp(-age*kd))/kd;vel=dv*s*exp(-age*kd);}
`;

// Blade: a sword or an axe swung across the target. The blade is held back and catches the light, then
// comes round in one fast arc; what the eye keeps of it is a smear, broad at the blade and thinning
// behind. Where it lands: a white cut line for an instant, sparks, and blood thrown the way the cut went.
function bladeFx(o){return{count:o.count,
common:PHYS_COMMON+`
const float TW=${o.TW},TH=${o.TH},RT=${o.RT};
vec2 Nn,C,S,bd,bn;float h,hr,fd,th;
void setup(){Nn=vec2(-D.y,D.x);h=t-TH;hr=rt-TH;fd=1.-smoothstep(TF,2.8,t);float w=seg(t,0.,TW);
 th=${o.th};
 bd=D*cos(th)+Nn*sin(th);bn=Nn*cos(th)-D*sin(th);C=B-D*10.-Nn*4.;S=normalize(Nn*.8+D*.6);}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 l1p=vec3(C,20.);l1c=vec3(1.,.78,.5)*3.2*exp(-max(hr,0.)*17.)*step(0.,hr);
 l2p=vec3((A+B)*.5+vec2(-40.,-70.),150.);l2c=vec3(.5,.53,.6)*.9;}
`,
scene:PHYS_LIB+`
// A hero style mixes its own colour into the smear by sT.w; 0 is the smear as approved.
uniform vec4 sT;vec3 sty3(vec3 c){return mix(c,sT.rgb*dot(c,vec3(.3,.55,.15)),sT.w);}
vec2 warp(vec2 p){return vec2(0.);}
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 if(hr<=0.)return;float x=max(hr-.06,0.);float fr=1.-exp(-x*11.);float k,k2;
 float m=spat(q-B-S*10.,S,${o.sl}*(.45+.55*fr),${o.sw},seed,k)*smoothstep(fr+.05,fr-.25,k*(.45+.55*fr));
 vec2 S2=rot(-.62)*S;float m2=spat(q-B-S2*14.,S2,${o.s2},seed+3.,k2)*smoothstep(fr,fr-.3,k2)*.9;
 bloodFloor(max(m,m2)*fd*step(.001,x),q,alb,n,wet);}
// The sword: grip, guard and blade along bd from the attacker's hand. x is cover, y a bevel, z the edge.
vec3 sword(vec2 q){float x=dot(q,bd),y=dot(q,bn);
 float w=${o.shape};
 float c=smoothstep(.7,-.3,abs(y)-w)*step(21.,x)*step(x,RT);
 return vec3(c,x<${o.gd}?(x<${o.gp}?-1.:.3):.25+.6*smoothstep(-w,w,y)-.35*smoothstep(.9,.2,abs(y)),x<${o.gd}?0.:smoothstep(w-1.3,w-.3,y));}
void body(vec2 p){vec2 q=p-A${o.thrust};float rr=length(q);float ang=atan(dot(q,Nn),dot(q,D));
 // The smear: only while the blade is moving, and a moment after. It is eaten away from its thin tail.
 if(t>TW&&h<${o.sm}){float sp=clamp(th+${o.arc},.05,${o.arcx});float da=th-ang;float er=seg(h,${o.er});
  if(da>-.02&&da<sp&&rr<RT+2.){float k=sat(da/sp);float rin=mix(${o.rin},pow(k,.62));float v=(RT+1.-rr)/(RT+1.-rin);
   if(v>0.&&v<1.){vec2 u=vec2((1.-k)*.93+.035,v*.82+.09);float tx,tb;
    if(hasTex3>.5){tx=texture(tx4,u).b;tb=textureLod(tx4,u,3.).b;}else{tx=smoothstep(.35,.7,nt(vec2(k*.05,v*1.7+seed)).r+(1.-k)*.45)*smoothstep(1.,.8,v)*smoothstep(0.,.15,v);tb=tx;}
    float hd=1.-k;float a=smoothstep(er*1.2,er*1.2+.16,tx*(.3+.7*hd))*(1.-er*er);
    shade(tb*.5*(1.-er));
    paint(sty3(mix(vec3(.045,.05,.065),vec3(.5,.54,.62),tx*tx*hd*hd)),a*.95);
    g_em+=sty3(vec3(.75,.8,.95))*tx*smoothstep(.72,1.,hd)*smoothstep(.2,.9,1.-v)*(1.-er)*.55;}}}
 // The blade and its shadow on the floor.
 float show=1.-smoothstep(1.9,2.3,t);vec3 sh=sword(q-vec2(3.,5.));shade(sh.x*.5*show);
 vec3 sw=sword(q);vec3 col=sw.y<0.?vec3(.03,.02,.014):steel(sw.y,sw.z*(.5+.5*smoothstep(-1.,.3,-bn.y)));
 paint(col,sw.x*show);
 // Wind-up: light runs up the edge to the point.
 float gk=seg(t,${o.gk});if(gk>0.&&gk<1.){vec2 G=A+bd*mix(${o.gl},RT-4.,gk)+bn*2.;float gs=sin(gk*PI);g_em+=vec3(1.5,1.6,1.9)*glint(rot(.5)*(p-G),13.*gs)*gs;}
 if(hr>0.){
  // The cut: a hard white line along the blade's path, for an instant, and a short flare across it.
  vec2 pk=p-D*kb;vec2 qk=pk-A;float rk=length(qk);float ak=atan(dot(qk,Nn),dot(qk,D));float fl=exp(-hr*24.);
  float ln=smoothstep(2.6*(1.-pow(abs(ak+.02)/${o.ca},2.)),.0,abs(rk-${o.cut}))*step(abs(ak+.02),${o.ca});
  g_em+=vec3(2.3,2.25,2.2)*ln*fl;
  vec2 qc=rot(-.5)*(p-C);g_em+=vec3(2.,1.9,1.7)*glint(qc*vec2(.35,1.),9.)*fl;
  // The wound stays on the target a while.
  float wn=nt(pk*.03).r;float wd=smoothstep(1.7,.5,abs(rk-${o.cut}+(wn-.5)*3.))*step(abs(ak+.02),${o.wa}+.1*wn)*smoothstep(TR-2.,TR-6.,length(pk-B));
  paint(mix(vec3(${o.wc}),vec3(.06,.003,.003),smoothstep(.2,1.2,hr)),wd*.9*(1.-fl)*(1.-smoothstep(1.3,2.,hr)));
  // Blood in the air: the leading edge of the spatter, brighter, before it lands.
  float x=max(hr-.06,0.);float fr=1.-exp(-x*11.);float k;float m=spat(p-vec2(-2.,-4.)-B-S*10.,S,${o.sl}*(.45+.55*fr),${o.sw},seed,k);
  float air=m*smoothstep(fr-.5,fr-.1,k*(.45+.55*fr))*step(.001,x)*(1.-smoothstep(.1,.3,x));paint(vec3(${o.ac}),air*.9);
 }
}`,
part:PHYS_PART+`
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);float age=t-TH-r.x*.012;prm=vec4(0.);
 if(id<${o.ns}){kind=0.;sparkP(r,r2,C,normalize(Nn*.85+D*.5),1.5,age,${o.sv},pos,ax,hw,col);ax*=1.5;return;}
 if(id<${o.count}.){kind=3.;if(age<0.){hw=0.;return;}vec2 vel;dropP(r,r2,B+S*6.,S,.95,age-.05,${o.bv},pos,vel);hw=.7+1.5*r2.z*r2.z;ax=vel*.035+normalize(S)*hw;
  col=vec4(vec3(${o.pc})*(.6+.4*r2.y),step(.05,age)*fd*(1.-.5*smoothstep(.3,1.2,age)));prm.x=1.;return;}
 hw=0.;kind=0.;
}`};}
// The sword, and the dagger made from it: shorter, with a short arc that is over almost at once, a step in
// behind the point and a smaller wound. Every number that differs is here; the drawing is shared.
const P1_O={count:150,TW:'.40',TH:'.47',RT:'94.',
 th:'t<TW?-1.7-.55*w*w*(3.-2.*w):t<TH?mix(-2.25,0.,pow(seg(t,TW,TH),1.8)):1.5*(1.-exp(-h*20.))',
 shape:'x<31.?1.7:x<34.5?6.5:3.4*(1.-smoothstep(RT-16.,RT,x))+.5*step(x,RT)',gp:'31.',gd:'34.5',
 sm:'.2',arc:'2.25',arcx:'2.3',er:'.006,.17',rin:'42.,RT-9.',gl:'48.',gk:'.17,.37',ca:'.62',cut:'80.',wa:'.36',sl:'128.',sw:'80.',s2:'74.,-50.',ns:'80.',sv:'760.',bv:'430.',thrust:'',wc:'.22,.008,.007',ac:'.2,.008,.007',pc:'.15,.006,.005'};
const P1=bladeFx(P1_O);
// The blade's other shapes are the same template with other numbers. The heavy cleave is only numbers: a
// broader, longer blade with an axe-like head, a longer wind-up, a slower and wider arc, a longer stop on the
// hit, a deeper wound and more blood.
const P1H = bladeFx({ ...P1_O, count: 190, TW: '.56', TH: '.65', RT: '110.',
 th:'t<TW?-1.95-.6*w*w*(3.-2.*w):t<TH?mix(-2.55,0.,pow(seg(t,TW,TH),2.1)):1.65*(1.-exp(-h*15.))',
 shape:'x<32.?2.:x<36.5?7.8:(x>RT-30.?8.5-3.5*smoothstep(RT-30.,RT-6.,x):4.)*(1.-smoothstep(RT-7.,RT,x))+.6*step(x,RT)',gp:'32.',gd:'36.5',
 sm:'.27',arc:'2.55',arcx:'2.6',er:'.008,.24',rin:'46.,RT-16.',gl:'52.',gk:'.22,.5',ca:'.78',cut:'90.',wa:'.5',sl:'160.',sw:'98.',s2:'96.,-64.',ns:'100.',sv:'820.',bv:'470.' });

// The double cut runs the blade's own drawing twice: a second blade from the other side, mirrored across the
// line of the blow, a beat later (its clock shifted by the delay), throwing its own sparks and blood.
function bladeTwin(e, dt) {
  const n = e.count;
  return { ...e, count: n * 2,
    // The drawing reads its time through T2 and R2, so it can be run again a beat late.
    common: e.common.replace('void setup(){', 'float T2,R2;float realT(){return t;}float realRT(){return rt;}\n#define t T2\n#define rt R2\nvoid setup0(){') + `
void setup(){T2=realT();R2=realRT();setup0();}
void shift(float dt){T2=realT()-dt;R2=realRT()-dt;setup0();}
vec2 mirr(vec2 p){vec2 q=p-A;return A+D*dot(q,D)-Nn*dot(q,Nn);}
vec2 mirv(vec2 v){return D*dot(v,D)-Nn*dot(v,Nn);}
`,
    scene: e.scene.replace('void ground(vec2 q,', 'void ground1(vec2 q,').replace('void body(vec2 p){', 'void body1(vec2 p){') + `
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){ground1(q,hgt,alb,gem,n,wet);shift(${dt});ground1(mirr(q),hgt,alb,gem,n,wet);shift(0.);}
void body(vec2 p){body1(p);shift(${dt});body1(mirr(p));shift(0.);}`,
    part: e.part.replace('void part(float id,', 'void part1(float id,') + `
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 if(id<${n}.){part1(id,pos,ax,hw,kind,col,prm);return;}
 shift(${dt});part1(id-${n}.,pos,ax,hw,kind,col,prm);pos=mirr(pos);ax=mirv(ax);shift(0.);}` };
}
const P1D=bladeFx({count:110,TW:'.28',TH:'.32',RT:'64.',
 th:'t<TW?-.95-.3*w*w*(3.-2.*w):t<TH?mix(-1.25,0.,pow(seg(t,TW,TH),1.4)):.55*(1.-exp(-h*30.))',
 shape:'x<26.?1.5:x<28.?4.4:2.5*(1.-smoothstep(RT-13.,RT,x))+.4*step(x,RT)',gp:'26.',gd:'28.',
 sm:'.12',arc:'1.25',arcx:'1.3',er:'.003,.1',rin:'30.,RT-6.',gl:'33.',gk:'.12,.26',ca:'.3',cut:'58.',wa:'.18',sl:'86.',sw:'54.',s2:'48.,-34.',ns:'44.',sv:'560.',bv:'360.',wc:'.12,.005,.004',ac:'.1,.005,.004',pc:'.09,.004,.003',
 thrust:'-D*10.*sin(PI*seg(t,TW-.03,TH+.1))'});

// Blunt: a hammer, a mace or a fist brought down from overhead. The head is lifted back over the attacker,
// growing as it rises and throwing its shadow wide, then falls on the target. The floor breaks under the
// blow, a low thin ring of dark dust runs out along the floor, the air kicks, and the target is driven back.
const P2={count:64,
common:PHYS_COMMON+`
const float TW=.52,TH=.62;
vec2 Nn,C,Hp,Hd,Top;float h,hr,fd,hz;
void setup(){Nn=vec2(-D.y,D.x);h=t-TH;hr=rt-TH;fd=1.-smoothstep(TF,2.8,t);C=B-D*9.+Nn*2.;
 float w=seg(t,.04,TW-.04);float up=w*w*(3.-2.*w);float dn=pow(seg(t,TW,TH),2.4);float lift=smoothstep(.28,.8,h);
 vec2 rest=A+D*42.+Nn*16.;Top=A-D*26.-Nn*8.;Hd=A+D*12.+Nn*8.;
 if(t<TW){Hp=mix(rest,Top,up)-Nn*sin(up*PI)*22.;hz=up;}else if(h<0.){Hp=mix(Top,C,dn);hz=1.-dn;}else{Hp=mix(C,rest,lift);hz=.3*sin(PI*lift);}}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 l1p=vec3(C,24.);l1c=vec3(1.,.88,.72)*2.4*exp(-max(hr,0.)*15.)*step(0.,hr);
 l2p=vec3((A+B)*.5+vec2(-40.,-70.),150.);l2c=vec3(.5,.53,.6)*.9;}
`,
scene:PHYS_LIB+`
vec2 warp(vec2 p){if(hr<=0.)return vec2(0.);vec2 r=p-C;float d=length(r);float rs=18.+280.*(1.-exp(-hr*4.6));
 return r/(d+1e-3)*exp(-pow((d-rs)/(9.+hr*34.),2.))*13.*exp(-hr*5.);}
// The painted cracks are a spider's web on their own: evenly spaced spokes and rings round one middle.
// So the picture is read twice, at two turns and two sizes and one of them mirrored, each through its
// own uneven bend of angle and reach, and each direction takes its spokes from one copy or the other.
vec2 crkBend(vec2 r,float k){float d=length(r);float a=atan(r.y,r.x);
 a+=.42*sin(a*2.+seed*k)+.3*(nt(vec2(a*.21,d*.011)+seed*.13*k).r-.5)+d*.0035*(k-1.5);
 d*=1.+.2*sin(a*3.+seed*2.*k)+.12*(nt(vec2(a*.3+k,seed)).g-.5);return d*vec2(cos(a),sin(a));}
float crk(vec2 r,float R){if(hasTex3>.5){float d=length(r);vec2 dir=r/(d+1e-3);
  float v1=texture(tx3,rot(seed*1.3)*crkBend(r,1.)/(R*2.)+.5).b;
  vec2 r2=crkBend(r,2.3);float v2=texture(tx3,rot(seed*1.3+2.4)*vec2(-r2.x,r2.y)/(R*1.45)+.5).b;
  float pick=smoothstep(.38,.62,nt(dir*.45+seed*.21).g);float mid=smoothstep(R*.16,R*.3,d);
  return max(v1*mix(1.,pick,mid),v2*(1.-pick)*mid*.95);}
 float d=length(r);return smoothstep(.05,.0,nt(r*.0036+seed*.07).a)*smoothstep(R,R*.2,d);}
// A low, thin ring of dark dust that hugs the floor, about a square across. Two turned copies of the
// dust picture at different sizes, bent unevenly, break it into clumps; it is eaten away, not faded.
// x is its shade (lit tops on the side that faces the light), y its cover.
vec2 lowDust(vec2 r,float Rr,float wd,float er){float d=length(r);if(d>Rr+wd*3.)return vec2(0.);vec2 dir=r/(d+1e-3);
 float b=d-Rr+(nt(dir*.7+seed*.4).r-.5)*wd*1.6;float prof=exp(-pow(b/(b>0.?wd*.7:wd*1.5),2.));
 vec2 w=(nt(r*.017+seed*.5).rg-.5)*wd*1.4;float v;
 if(hasTex3>.5){vec2 u1=rot(seed*.9)*(r+w)/(Rr*3.1)+.5,u2=rot(seed*2.3+2.1)*(r-w*.6)/(Rr*2.3)+.5;
  v=max(texture(tx4,clamp(u1,0.,1.)).g,texture(tx4,clamp(u2,0.,1.)).g*.8);}
 else v=smoothstep(.3,.75,nt(r*.023+seed).r+nt(r*.061+seed).g*.4);
 float e=nt(r*.021+seed*.7).g;float cov=prof*smoothstep(er,er+.16,v*(.45+.9*e)*prof-.02);
 float lit=sat(dot(dir,vec2(-.5,-.86))*.6+.4)*smoothstep(-wd*.4,wd*.5,b);return vec2(v*lit,cov);}
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 if(hr<=0.)return;vec2 r=q-C;float d=length(r);vec2 dir=r/(d+1e-3);const float R=122.;
 // The floor breaks at once. The painted cracks are too even on their own, so whole sectors of them
 // are held back and the reach differs with the direction.
 float sec=nt(dir*.33+seed*.3).r,sec2=nt(dir*.9+seed).g;float reach=R*(.38+.62*smoothstep(.3,.62,sec))*(.8+.4*sec2);
 float Rv=R*(1.-exp(-hr*20.));float m=smoothstep(reach,reach*.72,d)*smoothstep(Rv,Rv-18.,d)*step(d,R);
 vec2 w=(nt(q*.006+seed).rg-.5)*9.;float v=crk(r+w,R),v2=crk(r+w+vec2(-1.6,-2.2),R);
 float hair=smoothstep(.035,.0,nt(q*.0052+seed*.05).a)*smoothstep(88.,24.,d)*.7;
 float ck=max(smoothstep(.2,.55,v)*m,hair*smoothstep(Rv,Rv-18.,d))*fd;float lip=sat(v-v2)*m*fd;
 float dent=smoothstep(52.,8.,d+(sec-.5)*30.)*(1.-exp(-hr*30.))*fd;
 // Dust runs out low along the floor in a thin ring, under the tokens, and is eaten away.
 float x=max(hr-.03,0.);float Rd=TR-4.+22.*(1.-exp(-x*5.))+x*4.;vec2 dr=lowDust(r,Rd,5.+5.*(1.-exp(-x*4.)),.03+seg(x,.15,1.15)*.97);
 alb*=1.-dent*.42;alb*=1.-ck*.93;alb+=vec3(.05,.047,.043)*lip*smoothstep(.1,.5,lip)*2.;n=normalize(n+vec3(dir*ck*.9+(nt(q*.02).rg-.5)*dent*.8,0.));
 float da=dr.y*.92*smoothstep(0.,.04,x)*fd;alb=mix(alb,mix(vec3(.012,.011,.011),vec3(.2,.188,.165),smoothstep(.3,.9,dr.x)),da);n=normalize(mix(n,vec3(0.,0.,1.),da));}
// The hammer: a block of iron on a haft. sc is how near it is to the eye.
void hammer(vec2 p,vec2 hp,float sc,float soft,out float head,out float haft,out vec2 loc){
 vec2 ax=normalize(hp-Hd+1e-3);vec2 q=p-hp;loc=vec2(dot(q,ax),dot(q,vec2(-ax.y,ax.x)))/sc;
 head=smoothstep(.8+soft,-.6-soft,(sdBox(loc,vec2(8.,12.5))-1.5)*sc);haft=smoothstep(.8+soft,-.4-soft,sdSeg(p,Hd,hp+ax*9.*sc)-(1.7+.5*sc));}
void body(vec2 p){vec2 r=p-C;float d=length(r);vec2 dir=r/(d+1e-3);
 float show=1.-smoothstep(1.5,1.8,t);float sc=1.+.55*hz;float hd,hf;vec2 lc;
 // Its shadow slides away from under it and softens as it rises.
 hammer(p-vec2(5.,8.)*(.5+2.6*hz),Hp,1.+.2*hz,5.*hz,hd,hf,lc);shade(max(hd,hf*.8)*(.55-.25*hz)*show);
 // Coming down it is a streak.
 if(t>TW&&h<.07){vec2 pa=Hp-Top;float L=length(pa)+1e-3;pa/=L;vec2 q=p-Top;float s=dot(q,pa),c=dot(q,vec2(-pa.y,pa.x));float u=s/L;float er=seg(h,.004,.07);
  if(u>0.&&u<1.&&abs(c)<17.){vec2 uv2=vec2(u*.9+.05,c/34.+.5);float tx=hasTex3>.5?texture(tx4,uv2).b:smoothstep(.4,.7,nt(vec2(u*.03,c*.05)).r+u*.4);
   paint(mix(vec3(.02,.02,.024),vec3(.2,.2,.22),tx*u*u),smoothstep(er,er+.2,tx*(.25+.75*u))*.85*(1.-er));}}
 hammer(p,Hp,sc,0.,hd,hf,lc);
 paint(vec3(.05,.033,.02)*(1.+.5*hz),hf*show);
 float band=step(abs(abs(lc.y)-7.5),1.2);float bev=.02+.42*smoothstep(4.,-9.,lc.x+lc.y*.4)+.12*hz;
 paint(steel(bev*.5-band*.2,smoothstep(1.6,.2,sdBox(lc,vec2(8.,12.5))+2.6)*.16),hd*show);
 if(hr>0.){
  // The instant of the blow: a broken burst of pale streaks, never a full ring.
  float fl=exp(-hr*21.);float sn=nt(dir*.85+seed).r,sn2=nt(dir*2.3+seed*2.).g;
  float st=smoothstep(.68,.8,sn+sn2*.18)*smoothstep(16.,24.,d)*smoothstep(42.+56.*sn2,26.,d);g_em+=vec3(1.25,1.2,1.1)*st*fl;
  g_em+=vec3(2.1,2.,1.85)*smoothstep(15.,5.,d+(sn-.5)*9.)*fl*.8;
 }
}`,
part:PHYS_PART+`
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);float age=t-TH-r.x*.02;prm=vec4(0.);hw=0.;kind=0.;if(age<0.)return;
 float an=r.z*TAU;vec2 dv=normalize(vec2(cos(an),sin(an))+D*.35);
 if(id<16.){kind=0.;sparkP(r,r2,C,dv,.3,age,520.,pos,ax,hw,col);return;}
 if(id<26.){kind=1.;dustP(r,C+dv*26.,dv*(55.+70.*r.w),age,.45+.35*r.y,2.4+2.6*r2.x,pos,ax,hw,col,prm);col.rgb*=.6;col.a*=.8;return;}
 {kind=2.;vec2 vel;dropP(r,r2,C+dv*14.,dv,.4,age,520.,pos,vel);float big=step(.8,r2.y);hw=1.2+1.6*r2.z*r2.z+2.2*big;float a2=r.w*6.28+(1.-exp(-age*3.))*(r.x-.5)*11.;ax=vec2(cos(a2),sin(a2))*hw*1.25;
  col=vec4(vec3(.034,.032,.03)*(.7+.6*r2.x),fd);prm=vec4(r.w*6.28,vec3(.004));return;}
}`};

// Claw and Bite: a monster's paw or jaws, reaching out of the attacker's own token so it is plain who strikes.
// The claw: an arm grows from the attacker's edge, the paw cocks, and three talons, never quite parallel
// and never the same length, rake the target a few frames apart. Each leaves a pale streak in the air and a
// torn gash behind it. The bite: a muzzle pushes out from the attacker with its jaws gaping, snaps shut on
// the target, worries it for a beat and lets go, leaving two curved rows of tooth marks. Both throw blood
// the way the blow went; both share the clock, the reach, the lit edges, the blood and the sprites.
const CLAW_COMMON=`
// Each talon: how far to the side it runs, half its reach, how much it bows, and how late it starts.
vec4 clawK(int i){return i==0?vec4(-16.,50.,8.,0.):i==1?vec4(0.,64.,-5.,.014):vec4(12.,43.,11.,.032);}
float clawS(int i,float tt){vec4 k=clawK(i);float w=seg(tt,.02,TW);return mix(-k.y-20.-7.*w*w,k.y+8.,pow(seg(tt,TW+k.w,TW+k.w+DUR),1.5));}
`;
const BITE_COMMON=`
const float LJ=50.,AC=.1;
vec2 H;float ang,bex,bk;
// Where the jaws are and how wide they gape: out of the attacker's token through the wind-up, a lunge and
// a snap on the hit, a beat worrying at the target, then open and drawn back in.
void jaws(){vec2 Hc=B-D*36.,H0=A+D*(TR-16.);float ex=smoothstep(.03,.3,t);float ln=pow(seg(t,.3,TH),2.2);
 bk=seg(t,TH+.2,TH+.42);bk=bk*bk*(3.-2.*bk);H=mix(mix(H0,Hc-D*12.,ex),Hc,ln);
 if(h>0.)H=mix(Hc+D*kb+Nn*sin(h*38.)*1.6*exp(-h*6.),H0,bk);
 ang=t<.3?mix(.12,.6,ex):h<0.?mix(.6,AC,ln):mix(AC+.04*sat(sin(h*30.))*exp(-h*5.),.42,seg(t,TH+.16,TH+.26))-.3*bk;bex=mix(.45,1.,ex)*(1.-.35*bk);}
`;
// The pieces both share: blood on the floor and in the air.
const CLAW_SCENE=`
vec2 warp(vec2 p){return vec2(0.);}
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 if(hr<=0.)return;float x=max(hr-.07,0.);float fr=1.-exp(-x*11.);float k,k2;
 float m=spat(q-O-Rk*22.,Rk,112.*(.45+.55*fr),70.,seed,k)*smoothstep(fr+.05,fr-.25,k*(.45+.55*fr));
 vec2 R2=rot(.5)*Rk;float m2=spat(q-O-R2*20.-Rn*8.,R2,66.,-44.,seed+3.,k2)*smoothstep(fr,fr-.3,k2)*.9;
 float mm=max(m,m2)*fd*step(.001,x);bloodFloor(mm,q,alb,n,wet);alb*=1.-sat(mm)*.4;}
// The leading edge of the spatter, in the air before it lands.
void bloodAir(vec2 p){if(hr<=0.)return;float x=max(hr-.07,0.);float fr=1.-exp(-x*11.);float k;float m=spat(p-vec2(-2.,-4.)-O-Rk*22.,Rk,112.*(.45+.55*fr),70.,seed,k);
 paint(vec3(.085,.004,.003),m*smoothstep(fr-.5,fr-.1,k*(.45+.55*fr))*step(.001,x)*(1.-smoothstep(.1,.3,x))*.9);}
// How much of the reaching part is left as it is drawn back in: eaten away, not faded.
float keepOf(vec2 p,float b){float en=nt(p*.02+seed).r;return smoothstep(b*1.1,b*1.1+.15,en+.12)*(1.-smoothstep(.85,1.,b));}
// The arm or neck from the attacker's edge out to W, with its shadow, dark with a pale lit edge.
void reach(vec2 p,vec2 W,float rs,float rw,float bend,float vis){vec2 S0=A+normalize(W-A)*(TR-10.);
 vec3 ls=limb(p-vec2(5.,8.),S0,W,rs,rw,bend);shade(ls.z*.4*vis);
 vec3 lm=limb(p,S0,W,rs,rw,bend);float fur=nt(p*.05+seed).r;
 paint(vec3(.004,.004,.005)+vec3(.012,.011,.01)*fur+vec3(.33,.32,.31)*lm.y,lm.x*vis);}
`;
const CLAW_BODY=`
void body(vec2 p){
 vec2 pk=p-D*kb;float inB=smoothstep(TR-1.,TR-5.,length(pk-B));
 // The paw leaves the attacker's edge, reaches out to where the rake begins through the wind-up, rakes,
 // and is drawn back into the token, eaten away as it goes.
 float sm=clawS(1,t);vec2 pc=O+Rk*(sm-17.)-Rn*1.;vec2 pe=O+Rk*(clawK(1).y+8.-17.)-Rn*1.;
 float ex=smoothstep(.02,.26,t);ex=ex*ex*(3.-2.*ex);float bb=seg(t,TH+.1,TH+.34);bb=bb*bb*(3.-2.*bb);
 vec2 off=t<TW?(A+normalize(pc-A)*(TR-8.)-pc)*(1.-ex):(A+normalize(pe-A)*(TR-8.)-pe)*bb;
 float sz=mix(.5,1.,ex)*(1.-.4*bb);vec2 P=pc+off;float vis=smoothstep(0.,.05,t)*keepOf(p,bb);
 vec2 W=P+normalize(A-P)*6.*sz;vec2 dd=W-A;float bend=(dot(vec2(-dd.y,dd.x),-Rk)>0.?1.:-1.)*min(14.,length(dd)*.17);
 reach(p,W,11.,6.5*sz+1.,bend,vis);
 // The paw, with its shadow and a pale edge where it faces the light.
 vec2 pq=p-P;vec2 pl=vec2(dot(pq,Rk),dot(pq,Rn))/sz;float pn=nt(pl*.02+seed).r;float pe2=(length(pl*vec2(.8,1.))-17.-(pn-.5)*7.)*sz;
 vec2 ps=pq-vec2(5.,8.);shade(smoothstep(3.,-3.,length(vec2(dot(ps,Rk)*.8,dot(ps,Rn))/sz)-17.)*.4*vis);
 paint(vec3(.004,.004,.005)+vec3(.018,.016,.015)*smoothstep(.1,-.6,pl.x/17.+pl.y/30.)*pn+vec3(.34,.33,.32)*litEdge(pe2,normalize(pq+1e-3),1.6),smoothstep(1.,-1.,pe2)*vis);
 for(int i=0;i<3;i++){vec4 k=clawK(i);float tip=clawS(i,t);float st=-k.y-27.;
  vec2 q=p-O;float s=dot(q,Rk);float c=dot(q,Rn)-k.x-k.z*(1.-pow(s/k.y,2.))*.5;
  float t1=TW+k.w+DUR;float er=seg(t,t1-.01,t1+.11);
  // The streak in the air behind the talon, thinning to nothing.
  float len=clamp(tip-st,1.,k.y*1.5);float u=1.-(tip-s)/len;
  if(t>TW+k.w&&u>0.&&u<1.&&er<1.){float w=5.*pow(u,.8)+.6;float v=c/(2.*w)+.5;
   if(v>0.&&v<1.){float tx=hasTex3>.5?texture(tx4,vec2(u*.9+.06,v*.8+.1)).b:smoothstep(.3,.6,nt(vec2(u*.04,v+float(i))).r+u*.5)*smoothstep(.5,.3,abs(v-.5));
    paint(mix(vec3(.05,.045,.05),vec3(.5,.5,.54),tx*u*u),smoothstep(er*1.1,er*1.1+.2,tx*(.3+.7*u))*(1.-er)*.9);}}
  // The gash it tears in the target: white for an instant at the talon, then dark red, with a ragged edge.
  vec2 qk=pk-O;float sk=dot(qk,Rk);float ck=dot(qk,Rn)-k.x-k.z*(1.-pow(sk/k.y,2.))*.5;float gn=nt(pk*.045+float(i)*.3).r,gn2=nt(pk*.11).g;
  float ends=smoothstep(k.y,k.y*.45,abs(sk));float gw=(.5+2.3*ends*ends)*(.5+1.*gn);float done=step(sk,tip-2.);
  float gash=smoothstep(gw,gw-1.1,abs(ck+(gn2-.5)*2.2))*inB*done*step(TW+k.w,t);
  float hot=exp(-max(tip-sk,0.)/7.)*(1.-seg(t,t1,t1+.03));
  paint(mix(vec3(.075,.004,.003),vec3(.02,.002,.002),sat(smoothstep(gw-1.5,gw-.2,abs(ck))+.55*smoothstep(.25,1.2,hr))),gash*.95*(1.-smoothstep(1.4,2.05,hr)));
  g_em+=vec3(2.1,2.,1.95)*gash*hot*1.1;
  // The talon: a hooked sliver of bone, carried with the paw.
  vec2 q2=pc-O+(p-P)/sz;float s2=dot(q2,Rk);float c2=dot(q2,Rn)-k.x-k.z*(1.-pow(s2/k.y,2.))*.5;
  // The digit that carries it, from inside the paw out to the talon's root, so no talon floats free.
  float sr=tip-16.;vec2 rw=P+(O+Rk*sr+Rn*(k.x+k.z*(1.-pow(sr/k.y,2.))*.5)-pc)*sz;vec2 rb=mix(P,rw,.3);
  float fb=(float(i)-1.)*2.5*sz;vec3 dg=limb(p,rb,rw,4.6*sz,2.3*sz,fb),ds=limb(p-vec2(5.,8.),rb,rw,4.6*sz,2.3*sz,fb);
  shade(ds.z*.3*vis);paint(vec3(.004,.004,.005)+vec3(.28,.27,.26)*dg.y,dg.x*vis);
  vec2 tq=vec2(s2-tip,c2);float tw=3.7*sat(-tq.x/19.)*step(tq.x,0.)*step(-19.,tq.x);float tal=smoothstep(.6,-.5,(abs(tq.y+tq.x*tq.x*.016)-tw)*sz)*step(.2,tw);
  paint(mix(vec3(.05,.045,.04),vec3(.42,.39,.33),smoothstep(-1.5,1.5,tq.y+Rn.y)),tal*vis);}
 bloodAir(p);
}`;
const BITE_BODY=`
float bh(float i,float s,float k){return fract(sin(i*12.9898+s*78.233+k*37.719+seed*.37)*43758.5453);}
// Tooth i of the jaw on side s: where along the jaw it stands, how long it is and how wide at the root.
// Uneven on purpose: a long fang near the tip, small teeth between, and the two jaws never matching.
vec3 tooth(int i,float s){float fi=float(i);float b=i==0?.2:i==1?.33:i==2?.46:i==3?.58:i==4?.7:.84;
 return vec3(LJ*(b+(bh(fi,s,1.)-.5)*.05),i==5?7.5+bh(fi,s,2.):3.+2.4*bh(fi,s,2.),i==5?4.8:2.6+1.5*bh(fi,s,3.));}
float jawC(float u){return 13.*sin(PI*sat(u));}
float jawT(float u){return mix(7.5,2.,sat(u))*sqrt(sat((1.-u)*7.));}
// One jaw: x is along it from the hinge, y out away from the other jaw.
void jawAt(vec2 p,vec2 Hh,float an,float sc,float s,out vec2 aj,out vec2 nj,out float x,out float y){
 aj=normalize(D*cos(an)+Nn*s*sin(an));nj=s*vec2(-aj.y,aj.x);vec2 r=p-Hh;x=dot(r,aj)/sc;y=dot(r,nj)/sc;}
void body(vec2 p){
 vec2 pk=p-D*kb;float inB=smoothstep(TR-1.,TR-5.,length(pk-B));float vis=smoothstep(0.,.05,t)*keepOf(p,bk);
 // Tooth marks: where the teeth went in with the jaws shut on the target, in two curved rows facing
 // each other, dark red with a ragged edge. They show once the jaws let go and stay a while.
 if(hr>0.){float mk=0.,core=0.,bru=0.;for(int j=0;j<2;j++){float s=j==0?1.:-1.;vec2 aj,nj;float xx,yy;jawAt(pk,B-D*36.,AC,1.,s,aj,nj,xx,yy);
   for(int i=0;i<6;i++){vec3 tt=tooth(i,s);float yin=jawC(tt.x/LJ)-jawT(tt.x/LJ);float dep=tt.y*.55;
    vec2 d=vec2(xx-tt.x+dep*.22,yy-(yin-dep));float gn=nt(pk*.09+float(i)*.37+s).r;
    // A puncture: narrow along the jaw, drawn out the way the tooth closed, ragged at the rim.
    float e=length(d/vec2(tt.z*.48,tt.y*.55+1.2))+(gn-.5)*.5;mk=max(mk,smoothstep(1.05,.7,e));core=max(core,smoothstep(.8,.1,e));}
   // The crushed line each jaw leaves between its teeth, so each row reads as one curve.
   float u=xx/LJ;float yr=jawC(u)-jawT(u)-2.;bru=max(bru,smoothstep(3.,.6,abs(yy-yr))*smoothstep(.14,.24,u)*smoothstep(.92,.82,u));}
  float life=(1.-smoothstep(1.4,2.05,hr))*inB;paint(vec3(.03,.004,.004),bru*.6*life);paint(mix(vec3(.085,.005,.004),vec3(.04,.003,.003),core),mk*.95*life);}
 // The neck, from the attacker's edge to the hinge of the jaws.
 reach(p,H,10.,9.*bex,0.,vis);
 // The jaws: shadow, then each jaw dark with a pale lit edge, then the teeth along its inner edge.
 for(int j=0;j<2;j++){float s=j==0?1.:-1.;vec2 aj,nj;float x,y;
  jawAt(p-vec2(5.,8.),H,ang,bex,s,aj,nj,x,y);float u=x/LJ;float es=(abs(y-jawC(u))-jawT(u))*bex;shade(smoothstep(4.,-2.,es)*step(-.15,u)*step(u,1.)*.4*vis);
  jawAt(p,H,ang,bex,s,aj,nj,x,y);u=x/LJ;float yc=jawC(u);float e=(abs(y-yc)-jawT(u))*bex;float cv=smoothstep(.6,-.6,e)*step(-.15,u)*step(u,1.);
  float fur=nt(p*.05+seed+s).r;paint(vec3(.004,.004,.005)+vec3(.012,.011,.01)*fur+vec3(.34,.33,.32)*litEdge(e,nj*sign(y-yc),1.4),cv*vis);
  for(int i=0;i<6;i++){vec3 tt=tooth(i,s);float yin=jawC(tt.x/LJ)-jawT(tt.x/LJ);float ty=yin-y;float tx=x-tt.x+ty*.22;
   float tc=smoothstep(.5,-.5,(abs(tx)-tt.z*.5*(1.-ty/tt.y))*bex)*step(-.6,ty)*step(ty,tt.y);
   float lt=sat(.4+.6*(tx/(tt.z*.5))*sign(dot(aj,LDIR)+1e-3));paint(mix(vec3(.05,.045,.04),vec3(.46,.43,.37),lt*smoothstep(tt.y,0.,ty)*.8+.15),tc*vis);}}
 bloodAir(p);
}`;
function clawFx(bite){
 return{count:bite?90:110,
 common:PHYS_COMMON+`
const float TW=.34,TH=.40,DUR=.085;
vec2 Nn,Rk,Rn,O;float h,hr,fd;
`+(bite?BITE_COMMON:CLAW_COMMON)+`
void setup(){Nn=vec2(-D.y,D.x);h=t-TH;hr=rt-TH;fd=1.-smoothstep(TF,2.8,t);Rk=${bite?'normalize(D*.8+Nn*.6)':'normalize(D*.56+Nn*.83)'};Rn=vec2(-Rk.y,Rk.x);O=${bite?'B-D*4.':'B-D*5.-Nn*3.'};${bite?'jaws();':''}}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 l1p=vec3(O,22.);l1c=vec3(1.,.85,.8)*1.3*exp(-max(hr,0.)*17.)*step(0.,hr);
 l2p=vec3((A+B)*.5+vec2(-40.,-70.),150.);l2c=vec3(.5,.53,.6)*.9;}
`,
 scene:PHYS_LIB+PHYS_RIM+CLAW_SCENE+(bite?BITE_BODY:CLAW_BODY),
 part:PHYS_PART+`
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);float age=t-TH-.03-r.x*.05;prm=vec4(0.);hw=0.;kind=3.;if(age<0.)return;
 vec2 vel;float off=id<40.?-16.:id<80.?0.:12.;dropP(r,r2,O+Rn*off+Rk*(8.+20.*r2.y),Rk,.8,age,400.,pos,vel);hw=.7+1.5*r2.z*r2.z;ax=vel*.035+Rk*hw;
 col=vec4(vec3(.09,.004,.003)*(.6+.4*r2.y),fd*(1.-.5*smoothstep(.3,1.2,age)));prm.x=1.;
}`};}
const P3=clawFx(false),P3B=clawFx(true);

// Arrow: a bow is drawn, the string snaps, and a wooden shaft crosses the room in a few frames. It is
// wood, steel and feather with a hard shadow under it, and it leaves only a thin line of torn air. It
// stops dead in the target and stands there quivering.
function shaftFx(o){return{count:60,
common:PHYS_COMMON+`
const float TL=${o.TL},TH=${o.TH},AL=${o.AL};
vec2 Nn,Tip,ad,an,Tip0;float h,hr,fd,dr,fly;
void setup(){Nn=vec2(-D.y,D.x);h=t-TH;hr=rt-TH;fd=1.-smoothstep(TF,2.8,t);float w=seg(t,.05,.36);dr=w*w*(3.-2.*w);
 fly=seg(t,TL,TH);Tip0=${o.tip0};vec2 tip1=B-D*${o.stop}+Nn*3.;
 Tip=t<TL?Tip0:h<0.?mix(Tip0,tip1,fly):tip1+D*kb;
 float qv=h>=0.?${o.qv}:0.;ad=D*cos(qv)+Nn*sin(qv);an=vec2(-ad.y,ad.x);}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 l1p=vec3(B-D*30.,22.);l1c=vec3(1.,.9,.8)*.9*exp(-max(hr,0.)*17.)*step(0.,hr);
 l2p=vec3((A+B)*.5+vec2(-40.,-70.),150.);l2c=vec3(.5,.53,.6)*.9;}
`,
scene:PHYS_LIB+`
vec2 warp(vec2 p){return vec2(0.);}
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 if(hr<=0.)return;float x=max(hr-.05,0.);float k;vec2 S=normalize(Nn*.5-D*.86);
 float m=spat(q-B+D*30.,S,${o.spat},seed,k)*smoothstep(0.,.1,x)*.85;bloodFloor(m*fd,q,alb,n,wet);}
// The arrow from its point back along its shaft. x cover, y which part (0 shaft, 1 head, 2 feather), z shading.
vec3 arrow(vec2 q,float bury){float x=dot(q,ad),y=dot(q,an);if(x>1.||x<-AL-2.)return vec3(0.);
 float sh=smoothstep(.5,-.4,abs(y)-${o.sw})*step(-AL,x)*step(x,-${o.sx});
 float hd=smoothstep(.5,-.4,abs(y)-${o.hw})*step(-${o.hl},x)*step(x,0.);
 ${o.ft}
 float vis=step(x,-bury);vec3 o=vec3(max(sh,max(hd,ft))*vis,0.,.5+.5*smoothstep(1.,-1.,y));
 if(ft>sh&&ft>hd)o.y=2.;else if(hd>sh)o.y=1.;return o;}
// The bow: two limbs of dark wood, bent further the more it is drawn, and its string.
float bowD(vec2 q,float bend,out float str,float nx){float y=clamp(q.y,-33.,33.);float k=y/33.;float xb=44.-bend*k*k;float sl=2.*bend*k/33.;
 float d=abs(q.x-xb)*inversesqrt(1.+sl*sl);d=max(d,abs(q.y)-33.);float xt=44.-bend;
 // The string runs from each limb's tip to the nock.
 float ya=abs(q.y);float xs=mix(nx,xt,sat(ya/33.));str=max(abs(q.x-xs)*.9,ya-33.);return d-(2.3-1.2*k*k);}
void body(vec2 p){
 float show=1.-smoothstep(1.9,2.3,t);
${o.bow} // The line of torn air behind the shaft, gone almost at once.
 vec2 tail=Tip-ad*AL;if(t>TL&&h<.1){float a=dot(p-tail,D),c=dot(p-tail,Nn);float Ls=min(distance(tail,Tip0-D*AL)+1.,170.);float u=1.+a/Ls;float er=seg(h,.0,.1);
  if(u>0.&&u<1.&&abs(c)<7.){float n1=nt(vec2(a*.004,c*.09+seed)).r;float ln=smoothstep(1.3,.3,abs(c+(n1-.5)*2.))+.4*smoothstep(.9,.2,abs(abs(c)-4.5+n1*2.))*step(.5,n1);
   paint(vec3(.34,.35,.38),ln*u*u*.5*smoothstep(er,er+.25,n1*.8+u*.3)*(1.-er));}}
 // Its shadow: far from it while it flies, close under it once it stands in the target.
 float up=h<0.?1.:.35;vec3 as=arrow(p-Tip-vec2(4.,7.)*up,h>=0.?${o.bs}:0.);shade(as.x*.5*show);
 float bury=h>=0.?${o.bury}:0.;vec3 ar=arrow(p-Tip,bury);
 vec3 col=ar.y>1.5?mix(vec3(.2,.19,.17),vec3(.5,.48,.43),ar.z)*(.75+.25*step(.5,fract(dot(p-Tip,ad)*.45))):ar.y>.5?steel(ar.z*.8,ar.z*.25):mix(vec3(.05,.032,.016),vec3(.21,.14,.07),ar.z);
 paint(col,ar.x*show);
 if(hr>0.){vec2 e=Tip+ad*(-bury);float fl=exp(-hr*24.);
  // Where it went in: a dark hole in the target, and one hard glint for the instant it lands.
  paint(vec3(.03,.003,.003),smoothstep(${o.hole},length((p-e)*vec2(.8,1.)))*.9*smoothstep(TR,TR-4.,length(p-B-D*kb))*show);
  g_em+=vec3(1.9,1.8,1.65)*glint(rot(.35)*(p-e),10.)*fl;}
}`,
part:PHYS_PART+`
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);float age=t-TH-r.x*.02;prm=vec4(0.);hw=0.;kind=3.;if(age<0.)return;vec2 E=B-D*${o.E}+Nn*3.;vec2 vel;
 if(id<13.){ // splinters and grit thrown back the way it came
  dropP(r,r2,E,-D,2.5,age,330.,pos,vel);hw=.6+.9*r2.z;float a2=r.w*6.28+(1.-exp(-age*3.))*(r.x-.5)*12.;ax=vec2(cos(a2),sin(a2))*(2.5+3.5*r2.y);
  col=vec4(r2.w<.6?vec3(.16,.105,.05):vec3(.05,.048,.045),fd);prm.x=1.;return;}
 if(id<40.){dropP(r,r2,E,normalize(Nn*.5-D*.86),1.6,age-.03,300.,pos,vel);hw=.7+1.2*r2.z*r2.z;ax=vel*.035+vec2(hw,0.);
  col=vec4(vec3(.15,.006,.005)*(.6+.4*r2.y),step(.03,age)*fd*(1.-.5*smoothstep(.3,1.2,age)));prm.x=1.;return;}
 {kind=1.;float an=r.z*TAU;vec2 dv=normalize(vec2(cos(an),sin(an))-D*.8);dustP(r,E+dv*4.,dv*60.*r.w,age,.5+.4*r.y,3.5+4.*r2.x,pos,ax,hw,col,prm);return;}
}`};}
// The bow, which only the arrow has.
const ARROW_BOW=` // The bow, in the hand.
 vec2 q=vec2(dot(p-A,D),dot(p-A,Nn));float bend=10.+9.*dr*(1.-seg(t,TL,TL+.02));float tw=exp(-max(rt-TL,0.)*11.)*sin((rt-TL)*130.)*4.*step(TL,rt);
 float nx=t<TL?42.-21.*dr:44.-bend+tw;float str;float bd=bowD(q,bend,str,nx);float bs;float st2;bs=bowD(q-vec2(3.,5.),bend,st2,nx);
 shade(smoothstep(1.,-1.,bs)*.45*show);
 paint(vec3(.5,.48,.42),smoothstep(.75,.15,str)*.75*show);
 paint(mix(vec3(.028,.017,.01),vec3(.13,.085,.045),smoothstep(1.5,-1.5,bd+q.x*.0)),smoothstep(.6,-.5,bd)*show);
`;
// The arrow, from a drawn bow; and the javelin made from it: no bow, thrown from a hand raised over the
// shoulder, a longer and thicker shaft with a broad leaf of a head and no feathers, a slower flight, and it
// stands deeper in the target, quivering slower and heavier. The drawing is shared.
const P4=shaftFx({TL:'.44',TH:'.53',AL:'52.',tip0:'A+D*(42.-21.*dr+AL)',stop:'13.',
 qv:'.06+.13*exp(-hr*5.5)*cos(hr*60.)',sw:'1.05',sx:'7.',hw:'3.3*sat(-x/9.)',hl:'9.',
 ft:'float fx=x+AL;float fw=4.6*smoothstep(15.,5.,fx)*smoothstep(.5,2.5,fx);float ft=smoothstep(.5,-.4,abs(y)-fw)*step(fx,15.)*step(.5,fx)*step(.7,abs(y)+step(fw,.7));',
 bow:ARROW_BOW,bs:'9.',bury:'10.',hole:'3.6,1.6',spat:'46.,-36.',E:'23.'});
const P4J=shaftFx({TL:'.48',TH:'.64',AL:'88.',
 tip0:'A+D*(AL*.58-24.*dr)-Nn*(13.+5.*dr)',stop:'7.',qv:'.04+.085*exp(-hr*4.)*cos(hr*31.)',sw:'1.9',sx:'15.',
 hw:'4.8*sat(-x/6.)*sat((x+17.)/10.)+2.3*step(x,-14.)',hl:'17.',ft:'float ft=0.;',bow:'',bs:'15.',bury:'16.',hole:'5.,2.2',spat:'64.,-48.',E:'16.'});

// Thrown: a hand axe, turning end over end. In flight it is a hard dark shape with paler copies of where it
// just was and a curved smear behind its blade, and its shadow runs along the floor beneath it. It bites
// into the target and stays, haft shaking.
const P5={count:90,
common:PHYS_COMMON+`
const float T0=.42,TH=.74,SPIN=13.95;
vec2 Nn,Xp,Hand,Land;float h,hr,fd,sa,hz,fly,DA;
void pose(float tt,out vec2 x,out float a,out float z){float w=seg(tt,.03,T0-.04);float up=w*w*(3.-2.*w);float k=seg(tt,T0,TH);
 if(tt<T0){x=Hand-D*12.*up;a=-2.1-.5*up;z=.3*up;}else{x=mix(Hand-D*12.,Land,k)-Nn*30.*sin(PI*k);a=-2.6+SPIN*k;z=.3*(1.-k)+.55*sin(PI*k);}}
void setup(){Nn=vec2(-D.y,D.x);h=t-TH;hr=rt-TH;fd=1.-smoothstep(TF,2.8,t);fly=seg(t,T0,TH);
 Hand=A-D*4.-Nn*27.;DA=atan(D.y,D.x);Land=B-D*30.-Nn*6.;
 if(h<0.)pose(t,Xp,sa,hz);else{Xp=Land+D*kb;sa=-2.6+SPIN+.1*exp(-hr*6.)*cos(hr*52.);hz=0.;}}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 l1p=vec3(Land,20.);l1c=vec3(1.,.8,.55)*2.6*exp(-max(hr,0.)*17.)*step(0.,hr);
 l2p=vec3((A+B)*.5+vec2(-40.,-70.),150.);l2c=vec3(.5,.53,.6)*.9;}
`,
scene:PHYS_LIB+`
vec2 warp(vec2 p){return vec2(0.);}
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 if(hr<=0.)return;float x=max(hr-.06,0.);float fr=1.-exp(-x*11.);float k;vec2 S=normalize(Nn*.9-D*.42);
 float m=spat(q-B+D*20.-Nn*8.,S,78.*(.45+.55*fr),54.,seed,k)*smoothstep(fr+.05,fr-.25,k*(.45+.55*fr));bloodFloor(m*fd*step(.001,x),q,alb,n,wet);}
// The axe about the middle of its haft, turned by a. x haft cover, y head cover, z shading, w the cutting edge.
vec4 axe(vec2 q,float a,float sc,float soft){vec2 ax=vec2(cos(a+DA),sin(a+DA));vec2 l=vec2(dot(q,ax),dot(q,vec2(-ax.y,ax.x)))/sc;
 float haft=smoothstep(.6+soft,-.4-soft,sdSeg(l,vec2(-19.,0.),vec2(10.,0.))-1.5);
 float fl=sat((l.y+3.)/17.);float hwx=3.2+6.2*pow(fl,1.5);float dh=max(abs(l.x-6.+fl*2.)-hwx,max(-l.y-3.5,l.y-13.5+pow(abs(l.x-5.),2.)*.05));
 return vec4(haft,smoothstep(.6+soft,-.4-soft,dh),.25+.5*smoothstep(8.,-4.,l.x-l.y*.3),smoothstep(9.,12.5,l.y));}
void body(vec2 p){
 float show=1.-smoothstep(1.9,2.3,t);float sc=1.45+.35*hz;
 vec4 s=axe(p-Xp-vec2(4.,7.)*(.6+3.*hz),sa,1.45+.1*hz,3.*hz);shade(max(s.x,s.y)*(.5-.22*hz)*show);
 if(fly>0.&&h<0.){
  // What the eye keeps: where it was a moment ago, paler each time, and a curved smear behind the blade.
  for(int i=3;i>=1;i--){vec2 x;float a,z;pose(t-float(i)*.013,x,a,z);vec4 g=axe(p-x,a,1.45+.35*z,1.);paint(vec3(.085,.085,.1),max(g.x*.7,g.y)*(.62-.14*float(i)));}
  vec2 q=p-Xp;vec2 ax=vec2(cos(sa+DA),sin(sa+DA));float rr=length(q)/sc;float da=mod(atan(dot(q,vec2(-ax.y,ax.x)),dot(q,ax))-.9,TAU);float k=(TAU-da)/2.1;
  if(k>0.&&k<1.&&rr>5.&&rr<17.){float v=(17.-rr)/12.;float tx=hasTex3>.5?texture(tx4,vec2((1.-k)*.9+.05,v*.8+.1)).b:smoothstep(.3,.6,nt(vec2(k*.04,v)).r+(1.-k)*.5);
   paint(mix(vec3(.05,.05,.06),vec3(.45,.47,.53),tx*(1.-k)),sat(tx*(1.-k)*1.3)*.85*smoothstep(0.,.15,fly));}}
 vec4 g=axe(p-Xp,sa,sc,0.);
 paint(mix(vec3(.03,.019,.011),vec3(.15,.1,.05),g.z),g.x*show);
 paint(steel(g.z*.75-.1,g.w*.5),g.y*show);
 if(hr>0.){float fl=exp(-hr*24.);vec2 ax=vec2(cos(sa+DA),sin(sa+DA));vec2 e=Xp+ax*7.+vec2(-ax.y,ax.x)*16.;
  g_em+=vec3(2.,1.9,1.7)*glint(rot(.3)*(p-e),12.)*fl;
  float x=max(hr-.06,0.);float fr=1.-exp(-x*11.);float k;vec2 S=normalize(Nn*.9-D*.42);float m=spat(p-vec2(-2.,-4.)-B+D*20.-Nn*8.,S,78.*(.45+.55*fr),54.,seed,k);
  paint(vec3(.2,.008,.007),m*smoothstep(fr-.5,fr-.1,k*(.45+.55*fr))*step(.001,x)*(1.-smoothstep(.1,.3,x))*.9);}
}`,
part:PHYS_PART+`
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);float age=t-TH-r.x*.012;prm=vec4(0.);hw=0.;kind=0.;vec2 E=Land+D*12.+Nn*2.;
 if(id<34.){sparkP(r,r2,E,normalize(-D*.8+Nn*.5),2.6,age,560.,pos,ax,hw,col);ax*=1.4;return;}
 kind=3.;if(age<0.)return;vec2 vel;dropP(r,r2,E,normalize(Nn*.9-D*.42),1.3,age-.05,360.,pos,vel);hw=.7+1.4*r2.z*r2.z;ax=vel*.035+vec2(hw,0.);
 col=vec4(vec3(.15,.006,.005)*(.6+.4*r2.y),step(.05,age)*fd*(1.-.5*smoothstep(.3,1.2,age)));prm.x=1.;
}`};

// Grab: two dark arms reach round the target from the attacker's side, each splitting into fingers, and
// snap shut. While they hold, the target is squeezed and dragged a little toward the attacker, the fingers
// shake with the strain and dust is scuffed from under the target's feet. Then the grip lets go and is
// eaten away. The arms are near black, so a pale edge where they face the light keeps them readable on a
// dark token.
const P6={count:40,
common:PHYS_COMMON+`
const float TC=.47,TO=1.75;
vec2 Nn,Bk;float fd,on,rel,wr,pz;
void setup(){Nn=vec2(-D.y,D.x);fd=1.-smoothstep(TF,2.8,t);Bk=B+D*kb;float w=seg(t,.06,TC-.05);
 rel=seg(t,TO,TO+.3);on=seg(t,TC-.02,TC+.02)*(1.-seg(t,TO,TO+.22));
 wr=(1.25*w*w+1.7*(1.-exp(-max(t-TC+.05,0.)*38.)))*(1.-.55*rel);
 pz=exp(-fract((t-TC)*2.2)*5.)*on;}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 l1p=vec3(B,30.);l1c=vec3(0.);l2p=vec3((A+B)*.5+vec2(-40.,-70.),150.);l2c=vec3(.5,.53,.6)*.9;}
`,
scene:PHYS_LIB+PHYS_RIM+`
// The target is squeezed: everything inside the grip is drawn a little smaller.
vec2 warp(vec2 p){vec2 r=p-Bk;float d=length(r);return r*(.085+.045*pz)*on*smoothstep(TR+16.,TR-2.,d);}
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 // Scuffs where its feet drag: short dark streaks on the far side, more of them the longer it is held.
 vec2 r=q-B;float a=dot(r,D),c=dot(r,Nn);float dose=seg(t,TC,TO);float sn=nt(vec2(a*.004+seed,c*.05)).r;
 float sc=smoothstep(.62,.75,sn)*smoothstep(TR-14.,TR+4.,a)*smoothstep(TR+46.*dose+6.,TR+10.,a)*smoothstep(30.,18.,abs(c))*dose;alb*=1.-sc*.5*fd;}
// One arm: three cords that leave the attacker's side as one and fan into fingers. s is which side.
// x is cover, y its lit edge, z a wide soft cover for the shadow, w a thin band round all its edge.
vec4 arm(vec2 r,float s,float reach){float d=length(r);float a=atan(dot(r,Nn)*s,-dot(r,D));if(a<-.5)a+=TAU;
 float cov=0.,rim=0.,sh=0.,band=0.;
 for(int i=0;i<3;i++){float fi=float(i);float L=reach*(i==0?1.:i==1?.84:.93)*(s>0.?.9:1.);float u=a/max(L,.01);if(u<-.25||u>1.)continue;float uu=sat(u);
  float off=(fi-1.)*8.*smoothstep(.15,.8,uu)*(s>0.?.85:1.);float shake=sin(a*11.+rt*70.+fi*2.)*.7*on;
  float rb=TR+4.-8.*on*(1.+.25*pz)-uu*uu*10.*on-uu*uu*uu*4.+off+shake;float th=mix(6.6,1.9,pow(uu,1.2))*(1.-smoothstep(.93,1.,u));
  float e=abs(d-rb)-th;float c1=smoothstep(.6,-.5,e)*smoothstep(-.25,-.1,u);
  if(c1>cov){cov=c1;float sd=d>rb?1.:-1.;rim=litEdge(e,r/(d+1e-3)*sd,min(2.2,th*.8));band=smoothstep(-1.4,-.3,e);}sh=max(sh,smoothstep(5.,-1.,e)*smoothstep(-.25,-.1,u));}
 return vec4(cov,rim,sh,band);}
void body(vec2 p){
 vec2 r=p-Bk;float d=length(r);float er=rel*1.1;float en=nt(p*.02+seed).r;float keep=smoothstep(er,er+.15,en+.12)*(1.-smoothstep(.85,1.,rel));
 vec4 g1=arm(r,1.,wr),g2=arm(r,-1.,wr);
 // The arms themselves, from the attacker's shoulders to where the cords begin.
 float gr=seg(t,.02,.2)*keep;vec2 e1=Bk-D*(TR+1.)+Nn*13.,e2=Bk-D*(TR+1.)-Nn*13.;
 float s1=sdSeg(p,A+D*20.+Nn*16.,e1)-5.2,s2=sdSeg(p,A+D*20.-Nn*16.,e2)-5.2;float st=smoothstep(.7,-.6,min(s1,s2))*gr;
 float cov=max(max(g1.x,g2.x)*keep,st);float sh=max(max(g1.z,g2.z)*keep,smoothstep(6.,-1.,min(s1,s2))*gr);
 shade(sh*.5);
 // The lit edge: pale where it faces the light, a faint line all round the rest so the far side still reads.
 vec3 l1=limb(p,A+D*20.+Nn*16.,e1,5.2,5.2,0.),l2=limb(p,A+D*20.-Nn*16.,e2,5.2,5.2,0.);
 float rim=max(max(g1.y*g1.x,g2.y*g2.x)*keep,max(l1.y,l2.y)*gr);float band=max(max(g1.w*g1.x,g2.w*g2.x)*keep,0.);
 paint(vec3(.012,.011,.014)+vec3(.05,.05,.058)*band+vec3(.36,.355,.37)*rim*(.85+.3*pz),cov);
}`,
part:PHYS_PART+`
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);prm=vec4(0.);hw=0.;kind=9.;
 // Dust: a kick as the grip shuts, then puffs scuffed from under the target for as long as it struggles.
 float tb=id<10.?TC+r.x*.04:mix(TC+.1,TO,(id-10.+r.x)/30.);float age=t-tb;float life=.55+.5*r.y;
 float an=(r.z-.5)*(id<10.?5.:2.4);vec2 dv=rot(an)*D;kind=1.;dustP(r,B+dv*(TR-4.),dv*(30.+70.*r.w),age,life,3.5+5.*r2.x,pos,ax,hw,col,prm);
}`};

/** Each blow's shader pieces by its name; every one reads the same two pictures. */
export const BLOW_PIECES = Object.freeze(Object.fromEntries(Object.entries({
  blade: P1, 'blade-double-cut': bladeTwin(P1, TWIN_DELAY), 'blade-heavy-cleave': P1H, dagger: P1D, blunt: P2, claw: P3, bite: P3B, arrow: P4, javelin: P4J, thrown: P5, grab: P6,
}).map(([k, v]) => [k, Object.freeze({ ...v, textures: BLOW_TEXTURES })])));

/**
 * The picture pass for a blow. Its ground() writes the floor as the page did
 * (alb, an albedo it changes only by scaling, adding and mixing towards a
 * colour), so running it from black and from white gives exactly what it
 * darkens (dM) and what it lays on (dC). FLOOR_LIT stands for the room's
 * light the page's floor was lit by. Only the hit's own flash lights the map
 * round it; the page's steady room light is the map's own here.
 */
export const BLOW_TAIL = `
uniform vec2 Ar;
const float FLOOR_LIT=.62;
void main(){vec2 p=(vec2(uv.x,1.-uv.y)*res-uOrg)/uPx-shk;setup();
 vec3 a0=vec3(0.),a1=vec3(1.),gem=vec3(0.),n=vec3(0.,0.,1.);float wet=0.;
 ground(p,0.,a0,gem,n,wet);ground(p,0.,a1,gem,n,wet);
 dM=clamp(a1-a0,0.,1.);dC=max(a0,0.)*FLOOR_LIT;
 float under=smoothstep(rA*.8,rA*.97,length(p-Ar))*smoothstep(rB*.8,rB*.97,length(p-B))*fd;
 vec3 l1p,l1c,l2p,l2c;lights(l1p,l1c,l2p,l2c);vec2 m1=p-l1p.xy;
 vec3 pool=l1c*exp(-dot(m1,m1)/(l1p.z*l1p.z*2.5))*POOL;
 body(p);
 float keep=mix(1.,dot(dM,vec3(.3,.55,.15)),under);
 vec3 col=dC*under*(1.-g_sm.a)+pool*(1.-g_sm.a*.7)+g_sm.rgb+g_em;
 float a=max(1.-keep*(1.-g_sm.a),clamp(max(col.r,max(col.g,col.b)),0.,1.));
 o=vec4(col,min(a,1.));}`;
