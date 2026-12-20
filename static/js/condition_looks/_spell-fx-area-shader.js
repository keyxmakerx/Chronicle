// Copied unchanged from the Chronicle Sync Foundry module (scripts/_spell-fx-area-shader.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * The blast and the spray: the approved Burst (an area blast on a spot) and
 * Cone (a spray from the caster's hand), each in fire, frost and dark magic.
 * This is the showcase's shader text made into a see-through overlay the way
 * the comet was (_spell-fx-strike-shader.mjs, whose head, tail, grim mood,
 * ice and sprite pass these share): the page's floor, tokens, their shadows,
 * the floor lighting, the floor's bending and the grim floor grade are left
 * out. What the page painted on the floor (scorch, glowing cracks, rime, the
 * frozen sheet, the wall and fan of ice, the dark's stain) is kept as a
 * decal (dMul, dMix, dAdd) that the shared tail keeps off both tokens.
 *
 * Fire's billows, its scorch and the dark's splash read area-a.png and
 * area-b.png; without them each draws its code-only stand-in. Frost is all
 * code. The dark's hole is marked for the void fix, as the lance's is.
 */

/**
 * The pictures, in slot order: area-a (clamped; red a burn figure, green a
 * blast scorch, blue an ink splash, all centred) and area-b (repeating; red
 * flame tongues, green shadow tendrils, blue explosion billows).
 */
export const AREA_TEXTURES = Object.freeze([{ name: 'area-a.png', clamp: true }, 'area-b.png']);

// The page's two pictures by its names; the painted path needs both.
const PICS = `
#define tx1 fxTex0
#define tx2 fxTex1
#define hasTex min(fxHas0,fxHas1)
`;

const BLAST_COMMON = `
const float TH=.8,TF=2.2,AMB=.4,RB=150.;
vec2 Nn;float h,g,fd;int E;
void setup(){Nn=vec2(-D.y,D.x);h=t-TH;g=seg(t,0.,TH);fd=1.-smoothstep(TF,2.8,t);E=int(el+.5);}
vec3 ramp(float x){x=max(x,0.);
 if(E==0)return vec3(1.5*smoothstep(0.,.55,x)+1.5*x*x,1.75*pow(x,3.1),1.15*pow(x,7.));
 if(E==1)return vec3(.2*x+1.3*pow(x,2.6),.36*x+1.3*pow(x,2.),.6*smoothstep(0.,.5,x)+1.1*x);
 return vec3(.2*smoothstep(0.,.6,x)+1.05*x*x,.04*x+.9*pow(x,5.),.42*smoothstep(0.,.45,x)+.8*x);}
vec3 lcol(){return E==0?vec3(1.,.3,.07):E==1?vec3(.46,.6,.74):vec3(.36,.17,.62);}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 float fl=.85+.15*sin(rt*31.)*sin(rt*17.3);
 if(h<0.){l1p=vec3(B,22.+30.*g);l1c=lcol()*fl*g*g*(E==2?.9:1.7);}
 else{float R=1.-exp(-h*6.);l1p=vec3(B,36.+70.*R);l1c=lcol()*((E==0?6.5:E==1?3.6:3.)*exp(-h*5.)+(E==0?2.6:1.2)*exp(-h*1.5))*fl*fd;}
 // The caster's hand glows while the spell is being called and goes out as it lands.
 l2p=vec3(F,24.);l2c=lcol()*1.3*g*g*exp(-max(h,0.)*9.);}
`;

const BLAST_SCENE = `
// The painted billows of an explosion, crowns bright and creases dark; without the picture, packed round cells.
float billow(vec2 q,float sc,float lod){
 if(hasTex>.5){vec2 u=q/sc+.5;u=abs(fract(u*.5)*2.-1.);return textureLod(tx2,u*.94+.03,lod).b;}
 vec2 w=q*.72/sc+seed*.07;return (1.-nt(w).b)*.65+(1.-nt(w*2.7+.37).b)*.35;}
// A broken wall of ice thrown up round a spot: a few great blades, some middling, many small, each with its
// own foot, lean and length, rising a few frames apart from the inside out. shat crazes them and drops them.
void iceRing(vec2 q,vec2 C,float hh,float shat,float fade,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 vec2 r0=q-C;float d0=length(r0);if(d0>200.||d0<36.||fade<=0.)return;
 for(int j=0;j<28;j++){int i=27-j;float fi=float(i);vec4 k=fract(sin(vec4(fi*12.99+seed,fi*78.23+seed*1.3,fi*37.72+seed*.7,fi*93.9+seed))*43758.5453);
  float an,rb,L0,w0;
  if(i<6){an=(fi+k.x*.8)/6.*TAU+seed;rb=74.+14.*k.y;L0=50.+30.*k.w*k.w+(i==0?12.:0.);w0=13.+6.*k.z;}
  else if(i<15){an=(fi-6.+k.x*.9)/9.*TAU+seed*1.7+.4;rb=80.+22.*k.y;L0=30.+20.*k.w;w0=8.+5.*k.z;}
  else{an=(fi-15.+k.x*.95)/13.*TAU+seed*2.3+1.1;rb=62.+62.*k.y;L0=13.+15.*k.w;w0=5.+3.*k.z;}
  // They all lean round the ring the same way, some hard over, so the wall reads as a wall and not as a star.
  vec2 bd=vec2(cos(an),sin(an));vec2 dv=rot(.62+(k.z-.5)*1.1)*bd,nv=vec2(-dv.y,dv.x);
  float t0=(rb-56.)*.0008+k.w*.03;float gk=seg(hh,t0,t0+.1);if(gk<.02)continue;float grow=gk*(1.+.35*sin(gk*PI));
  float L=L0*grow,w=w0*min(grow,1.);vec2 rb0=r0-bd*rb;vec2 ql=vec2(dot(rb0,dv),dot(rb0,nv));if(ql.x<-w-14.||ql.x>L+14.||abs(ql.y)>w+14.)continue;
  float sh2=sat(shat*1.35-k.x*.35);vec2 g2=vec2(ql.x*.06+ql.y*.07,ql.y*.13-ql.x*.04)+fi;vec2 gi=floor(g2),gf=fract(g2);float hv=hash12(gi+fi*3.+seed);
  float there=step(sh2,hv*.72+.28)*fade;
  vec2 rs=rb0-vec2(5.,7.)*(.4+.6*ql.x/max(L,1.));vec2 qs=vec2(dot(rs,dv),dot(rs,nv));
  float shd=smoothstep(-2.5,2.5,spikeW(qs.x,L,w,L*(.14+.14*k.x))-abs(qs.y))*step(-w*.6,qs.x)*step(qs.x,L)*.68*fade*(1.-sh2);
  dMul(1.-shd);gem*=1.-shd;
  vec3 c,N;float cov=spike(ql,L,w,k,dv,q,(1.-gk)*2.5+.5*pow(.5+.5*sin(rt*2.3+fi*2.),12.),c,N)*there;if(cov<=0.)continue;
  float crack=sat(1.-min(min(gf.x,1.-gf.x)/.07,min(gf.y,1.-gf.y)/.13));c+=vec3(.8,.95,1.1)*crack*smoothstep(0.,.2,sh2)*step(hv*.5,sh2*1.5);
  c=cold(c)*.9;dMix(c*.26,cov);gem=mix(gem,c*.62,cov);n=normalize(mix(n,N,cov));wet=mix(wet,1.,cov);}
}
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 vec2 r=q-B;float d=length(r);vec2 dir=r/(d+1e-3);float rad=nt(dir*.11+d*.0012).r;
 if(E==0){
  float cr=nt(q*.0034+.21+seed*.05).a,cr2=nt(q*.0081).a;float near=smoothstep(130.,10.,d);float ck=smoothstep(.05+.07*near,.0,cr)+.5*smoothstep(.05,.0,cr2);
  if(h<0.){
   // The stone heats from the spot outward and its cracks begin to glow.
   float Rg=16.+124.*g;float reach=smoothstep(Rg,Rg*.3,d+(rad-.5)*50.)*g;
   gem+=ramp(sat(ck*reach*(.5+.55*g))*(.75+.2*sin(rt*9.+d*.15)))*1.1;dMul(1.-reach*.35);}
  else{float gr=1.-exp(-h*9.);float m;
   // The scorch: burnt black in the middle, breaking into soot streaks at its rim.
   if(hasTex>.5){vec2 u=rot(seed*2.3)*r/410.+.5;m=sat(max(texture(tx1,u).g*1.5,textureLod(tx1,u,3.).g*2.4))*smoothstep(RB*1.3,RB*.7,d);}
   else m=smoothstep(RB*1.05,40.,d+(rad-.5)*100.+(nt(q*.006).g-.5)*40.);
   m=max(m,smoothstep(104.,30.,d+(rad-.5)*60.))*gr*fd;dMul(1.-m*.93);dAdd(vec3(.012,.01,.008)*m*nt(q*.02).b);
   float reach=smoothstep(140.,16.,d+(rad-.5)*60.)*gr;float heat=ck*reach*exp(-h*(.7+d*.009))*(1.2-.3*sin(rt*7.+d*.2));
   gem+=ramp(sat(heat)*.9)*1.5*fd;dMul(1.-sat(ck)*reach*.6);n=normalize(n+vec3((nt(q*.0034+.21+seed*.05).rg-.5)*1.4*reach*fd,0.));
   float pit=smoothstep(.2,.08,nt(q*.019+.4).b)*smoothstep(150.,30.,d)*step(.3,nt(q*.003).g);gem+=ramp(.45+.25*sin(rt*9.+d))*pit*exp(-h*1.1)*gr*.9*fd;}}
 else if(E==1){vec4 f1=nt(q*.0046+.13),f2=nt(q*.011);float dd=99.,film=0.,hz=0.;
  if(h<0.){
   // Hoar creeps out from the spot, and a thin broken line of rime shows how far the cold will reach.
   hz=hoar(r,24.+126.*g,seed)*.75*g;float Rr=RB*(1.-pow(1.-g,3.));
   dd=abs(d-Rr+(f1.r-.5)*16.)+smoothstep(.55,.3,nt(dir*1.3+seed).g)*5.+(1.-g)*2.;film=smoothstep(64.,10.,d+(f1.g-.5)*40.)*g*.3*f2.b;}
  else{float gr=1.-exp(-h*6.);dd=rimeAt(r,182.*gr,seed);hz=hoar(r,156.*(1.-exp(-h*4.5)),seed);
   // Inside the wall the floor is flash-frozen to a sheet of dark, glassy ice.
   float sheet=smoothstep(124.,56.,d+(f1.g-.5)*50.)*(1.-exp(-h*8.))*fd;film=sheet*.45*(smoothstep(.16,.0,f1.a)*.7+f2.b*.5);
   dMix(vec3(.02,.045,.09)*(.6+.8*f2.b),sheet*.72);wet+=sheet*1.6;n=normalize(mix(n,vec3((f2.rg-.5)*.5,1.),sheet*.8));}
  rimePaint(dd,film,hz,f1,f2,fd,alb,gem,n,wet);
  if(h>0.)iceRing(q,B,h,seg(h,1.,1.55),fd,alb,gem,n,wet);}
 else{
  if(h<0.){
   // The floor round the spot dims as its light is drunk, and veins of light crawl in toward it.
   float dk=smoothstep(175.,40.,d+(rad-.5)*60.)*g;dMul(1.-dk*.6);
   float v=abs(nt(dir*.6+vec2(d*.004+rt*.45)).r-.5)*2.;gem+=ramp(.62)*smoothstep(.05,.0,v)*smoothstep(150.*g+10.,36.,d)*smoothstep(16.,44.,d)*g*.7*(.5+.5*sin(rt*8.+d*.12));}
  else{float gr=1.-exp(-h*7.);float m;
   // The stain it leaves is the splash itself, soaked into the stone.
   if(hasTex>.5){vec2 u=rot(seed*1.3)*r/330.+.5;m=sat(textureLod(tx1,u,2.5).b*2.4+texture(tx1,u).b*.7);}
   else m=smoothstep(120.,24.,d+(rad-.5)*110.);
   m*=gr*fd;dMul(1.-m*.9);float v=abs(nt(q*.0042+.3).r-.5)*2.,v2=abs(nt(q*.0095).g-.5)*2.;float vein=smoothstep(.07,.0,v)+.6*smoothstep(.06,.0,v2);
   gem+=ramp(.62)*vein*m*exp(-h*1.3)*(.55+.45*sin(rt*8.-d*.12))*1.1;}}
}
void fireAll(vec2 p){vec2 q=p-B;float r=length(q);vec2 dir=q/(r+1e-3);
 if(h<0.){
  // Wind-up: flame winds in to a white knot on the spot, which clenches just before it goes.
  float sq=g*g*(1.-smoothstep(.86,1.,g)*.8);float R=3.+13.*sq;
  vec2 tw=rot(-rt*7.+r*.1)*q;float n=nt(tw*.0075+vec2(0.,rt*.5)).r,n2=nt(tw*.016-rt*.3).g;
  float d=1.-r/(R*(.75+(n-.5)*1.5));float heat=sat(d*1.5+(n2-.5)*.35);g_em+=ramp(heat*(.75+.3*g))*smoothstep(0.,.25,heat);
  vec2 sp=rot(rt*5.5+log(r+4.)*2.6)*q;float arms=nt(sp*.006).r;float fe=smoothstep(.56,.74,arms)*smoothstep(116.*g+8.,14.,r)*smoothstep(R*.7,R*1.5,r)*g;
  g_em+=ramp(.42+.4*fe)*fe;g_em=mix(g_em,vec3(2.8,1.9,.9),smoothstep(0.,.5,1.-r/(R*.52)));
  // A thin broken line of embers creeps out to where the blast will reach.
  float Rr=RB*(1.-pow(1.-g,3.));float tn=nt(dir*1.4+seed).g;
  g_em+=ramp(.62)*exp(-pow((r-Rr+(nt(dir*.4+seed).r-.5)*14.)/1.7,2.))*smoothstep(.45,.62,tn)*g*.5*(.7+.3*sin(rt*11.+tn*30.));
  return;}
 float R=26.+124.*(1.-exp(-h*5.5))+h*12.;float ex=.3+.7*R/150.;
 // The ball of fire. Its billows are carried out with the blast and roll over one another; fire stays in the
 // creases while the crowns cool to soot.
 vec2 nq=rot(h*.25+seed)*q/ex;float fb=nt(nq*.0042+.5+seed*.1).r,ff=nt(q*.012+.2-dir*h*.03).g;
 float b1=billow(nq+(nt(nq*.003+seed).rg-.5)*16.,430.,1.),b2=billow(nq*1.9+dir*h*70.+90.,430.,1.);float bump=b1*.68+b2*.32;
 float rr=r/R;float edge=rr-(bump-.5)*.44+(fb-.5)*.34;float cover=smoothstep(1.,.88,edge);
 cover*=mix(1.,smoothstep(.1,.5,rr+(fb-.5)*.5),smoothstep(.25,.7,h));
 float T0=1.3*exp(-h*1.8-max(h-.2,0.)*5.5);float lobe=smoothstep(.28,.8,bump);
 float temp=T0-lobe*(1.-exp(-h*5.))*(.8+.5*fb)+(ff-.5)*.26-rr*rr*.2*smoothstep(.05,.3,h);
 float fire=smoothstep(.05,.22,temp)*cover;g_em+=ramp(min(temp,1.12))*fire*1.12;
 // Soot: the same billows gone black, lit from the upper left, with the last fire in their creases. They are
 // eaten away from their thin parts and open in the middle, so the scorched floor and the target show.
 float sh=max(h-.06,0.);vec2 sq=q-vec2(-16.,-34.)*sh;float sr=length(sq);float SR=52.+104.*(1.-exp(-sh*3.))+sh*16.;float sx=.42+.58*SR/156.;
 mat2 M=rot(sh*.2+seed);vec2 sp=M*sq/sx+(nt(sq*.0022+vec2(0.,rt*.02)).rg-.5)*10.;
 vec2 lo=M*vec2(-7.,-11.)/sx;float sbm=billow(sp,760.,2.2)*.8+billow(sp*1.7+40.,760.,1.2)*.2,sbL=billow(sp+lo,760.,2.2)*.8+billow((sp+lo)*1.7+40.,760.,1.2)*.2;
 float er=smoothstep(.3,1.95,sh)*1.25;float sf=(1.-sr/SR)*.95+(sbm-.5)*1.1-er;
 sf=min(sf,mix(9.,(sr/SR-.24)*3.+(sbm-.5)*.9,smoothstep(.22,.75,sh)));
 float sm=smoothstep(0.,.1+.12*smoothstep(.3,1.2,sh),sf)*smoothstep(0.,.14,sh)*(1.-.7*smoothstep(1.3,1.9,sh));
 float tone=(sbm-sbL)*5.+(sbm-.5)*2.;float lit=smoothstep(-.3,.15,tone)*.45+smoothstep(.3,.7,tone)*.55;
 vec3 sc=mix(vec3(.003,.0025,.0025),mix(vec3(.007,.0065,.006),vec3(.019,.017,.016),smoothstep(.45,1.,lit)),smoothstep(0.,.45,lit));
 sc*=mix(vec3(1.),vec3(2.4,.9,.4),exp(-sh*3.));sc*=.6+.4*smoothstep(0.,.3,sf);
 sc+=vec3(1.,.16,.02)*exp(-sh*4.)*smoothstep(.5,.2,sbm)*sat(1.2-sr/(SR*.8))*.85;
 smoke(sc,sm*.93*fd);
 // Along the floor a low ring of flame races out to the edge of the blast and licks there.
 float rs=RB*(1.-exp(-h*7.5));float tn=nt(dir*.55+vec2(seed,r*.004-h*.5)).r,tn2=nt(dir*1.6+vec2(r*.011-h*1.4,.3)).g;
 float lick=exp(-pow((r-rs+(tn-.5)*44.)/(8.+30.*h),2.))*smoothstep(.36,.66,tn*.55+tn2*.65)*exp(-h*5.)*smoothstep(0.,.02,h);
 g_em+=ramp(.5+.45*tn2)*lick*1.5;
 // First instant: a hard white heart.
 g_em+=vec3(2.7,2.,1.15)*exp(-h*17.)*smoothstep(R*.75,R*.12,r+(fb-.5)*20.);
}
void frostAll(vec2 p){vec2 r=p-B;float d=length(r);vec2 dir=r/(d+1e-3);
 if(h<0.){
  // Wind-up: a wide ring of cold mist closes on the spot, and a hard glint grows at its heart.
  vec2 tw=rot(rt*2.+d*.03)*r;float n=nt(tw*.007).r,n2=nt(tw*.015+rt*.2).g;float rin=mix(178.,46.,g*g);
  float ring=exp(-pow((d-rin)/(12.+16.*(1.-g)),2.))*g;smoke(vec3(.45,.62,.85)*(.5+.7*n2),ring*smoothstep(.35,.75,n)*.5);g_em+=vec3(.15,.4,.8)*ring*n*.4;
  float gl=g*g;vec2 a=abs(rot(.5+rt*.4)*r);g_em+=vec3(1.2,1.6,2.)*exp(-min(a.x,a.y)*.9)*exp(-max(a.x,a.y)/(5.+24.*gl))*gl*1.3+vec3(.2,.5,1.)*exp(-d*d/(300.+900.*gl))*gl*.5;
  return;}
 // Snow and mist are thrown out past the wall in a ring, hang there, and thin.
 float R=44.+176.*(1.-exp(-h*3.4))+h*14.;vec2 cur=(nt(r*.004+vec2(rt*.06,-rt*.04)).rg-.5);float n=nt(r*.0046/(.5+R/190.)+seed*.1+cur*.03).r,n2=nt(r*.011-dir*h*.05+cur*.04).g;
 float rr=d/R;float prof=mix(1.-rr,1.-abs(rr-.8)/.32,smoothstep(.05,.3,h));float dens=prof+(n-.5)*1.5+(n2-.5)*.5;
 float sm=smoothstep(.35,1.1,dens-h*.5)*smoothstep(1.1,.8,rr)*(1.-smoothstep(.5,1.7,h))*smoothstep(.2,.75,rr+h*.4)*smoothstep(64.,124.,d);
 smoke(vec3(.4,.56,.78)*(.45+.8*n2),sm*.26*fd);g_em+=vec3(.2,.5,1.)*sm*exp(-h*3.)*.4;
 g_em+=vec3(1.3,1.7,2.)*exp(-h*18.)*smoothstep(44.,6.,d+(n-.5)*30.);g_em+=vec3(.2,.5,1.)*exp(-d*d/7000.)*exp(-h*7.)*.6;
}
void darkAll(vec2 p){vec2 r=p-B;float d=length(r);vec2 dir=r/(d+1e-3);
 if(h<0.){
  // Wind-up: a hole opens on the spot and drinks. Threads of light are wound in round it; at the last it caves in to a point.
  float cv=smoothstep(.88,1.,g);float R=(4.+18.*pow(g,1.4))*(1.-cv*cv)*(1.+.05*sin(rt*23.));float on=step(.6,R);
  vec2 sp=rot(-rt*4.-log(d+3.)*3.2)*r;float v=abs(nt(sp*.0052).r-.5)*2.,v2=abs(nt(sp*.011+.4).g-.5)*2.;
  float fil=(smoothstep(.045,.0,v)+.5*smoothstep(.035,.0,v2))*smoothstep(134.*g+6.,18.,d)*smoothstep(R*.9,R*1.8,d)*g;g_em+=ramp(.6)*fil*.5;
  smoke(vec3(.006,.0,.012),exp(-d*d/(2600.*g+1.))*g*.65);
  float disc=smoothstep(R+1.2,R-1.2,d)*on;smoke(vec3(0.),disc);g_em*=1.-disc;g_void=smoothstep(R-.3,R-2.4,d)*on;
  g_em+=ramp(.97)*exp(-pow((d-R)/(1.5+2.*cv),2.))*(1.5+2.2*cv)*on+ramp(.6)*exp(-pow((d-R*1.42-2.)/1.1,2.))*.5*smoothstep(8.,14.,R);
  // The edge of its reach closes in as a thin, broken ring.
  float Rr=mix(RB,30.,g*g*g);float tn=nt(dir*1.4+seed).g;g_em+=ramp(.62)*exp(-pow((d-Rr+(nt(dir*.4+seed).r-.5)*12.)/1.6,2.))*smoothstep(.45,.62,tn)*g*(1.-cv)*.45;
  return;}
 // The splash: ink thrown out from the spot. Its thick roots show first, its thin tips last; then it is eaten
 // away tips first. The middle stays hollow, so the target is never hidden.
 float S=330.*(.2+.8*(1.-exp(-h*7.)));float val;float n3=nt(r*.011+dir*h*.04).r;
 if(hasTex>.5){val=texture(tx1,rot(seed*1.3)*r/S+.5).b;}
 else{float n=nt(dir*.13+d*.0011+seed*.3).r,n2=nt(dir*.55+d*.0016+seed).g,n4=nt(dir*1.3+d*.002).r;float rr=d/(S*.46);
  val=sat((1.-rr)*1.1+(n-.5)*1.2+(n2-.5)*1.5+(n4-.5)*.6)*smoothstep(.3,.42,rr+(n-.5)*.16);}
 float th=mix(.62,.1,1.-exp(-h*10.))+smoothstep(.4,1.5,h)*.95;float f=val+(n3-.5)*.24*smoothstep(.15,1.,h)-th;
 float sm=smoothstep(0.,.05,f)*fd;float edge=smoothstep(-.035,.0,f)*(1.-smoothstep(.0,.07,f))*fd;
 smoke(vec3(.004,.0,.01),sm*.97);g_em*=1.-sm;g_void=sm*.9;
 // Its rim is lit for the first moment only; after that the black carries it.
 g_em+=ramp(.72)*edge*(.3+2.4*exp(-h*4.5));
 float v=abs(nt(dir*.7+d*.004-h*.1).g-.5)*2.;g_em+=ramp(.9)*smoothstep(.045,.0,v)*sm*exp(-h*2.8)*1.2*(.6+.4*sin(rt*23.+d*.3));
 g_em+=vec3(1.9,1.2,2.5)*exp(-h*20.)*smoothstep(30.,4.,d);
}
void body(vec2 p){if(E==0)fireAll(p);else if(E==1)frostAll(p);else darkAll(p);g_em=grimEm(g_em);if(E==1)g_sm.rgb=cold(g_sm.rgb);}
`;

const BLAST_PART = `
vec3 smokeAlb(){return E==0?vec3(.03,.025,.022):E==1?vec3(.25,.29,.33):vec3(.012,.004,.02);}
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);vec3 l1p,l1c,l2p,l2c;lights(l1p,l1c,l2p,l2c);float lum=dot(l1c,vec3(.33));
 if(id<44.){kind=1.;float tb=TH+.03+r.x*.16;float life=1.2+r.y*.9;float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));vec2 o=B+dv*(24.+50.*r2.x);vec2 v=dv*(150.+310.*r.w)+vec2(-12.,-26.);
  float age=t-tb;if(age<0.||age>life)return;float k=age/life;pos=o+v*(1.-exp(-age*3.))/3.;float sz=(12.+12.*r2.y)*(1.+1.9*(1.-exp(-age*2.2)));ax=vec2(sz,0.);hw=sz;
  float a=smoothstep(0.,.22,k)*(1.-smoothstep(.35,1.,k))*(E==1?.05:.26)*fd;vec2 ld=l1p.xy-pos;float att=1./(1.+dot(ld,ld)/5000.);
  col=vec4(smokeAlb(),a);prm=vec4(r.x*6.28+age*(r.y-.5)*1.6,normalize(ld+1e-4),min(lum*att*.16,E==0?1.2:E==1?.3:.12));
  // Fire's smoke is the ball's own soot, so it throws no puffs.
  if(E==0){hw=0.;return;}
  return;}
 if(id<66.){kind=2.;float an=r.x*TAU;vec2 dv=vec2(cos(an),sin(an));bool late=E==1&&fract(id*.5)>.1;float age=t-TH-(late?1.05+r2.x*.45:0.);if(age<0.)return;
  float sp=late?40.+110.*r.y:150.+380.*r.y;pos=B+dv*((late?80.+50.*r2.y:26.)+sp*(1.-exp(-age*3.6))/3.6);float sz=1.6+2.8*r.z*r.z;float ang=r.w*6.28+(1.-exp(-age*3.))*(r.x-.5)*9.;ax=vec2(cos(ang),sin(ang))*sz*1.3+dv*sp*exp(-age*3.6)*.012;hw=sz;
  vec3 glow=E==0?vec3(1.7,.26,.02)*exp(-age*1.8):E==1?vec3(.42,.52,.6)*(.4+.6*exp(-age*2.)):vec3(.55,.12,.75)*exp(-age*1.5);
  col=vec4(E==0?vec3(.02,.01,.006):E==1?vec3(.17,.24,.31):vec3(.012,.0,.022),fd*(late?1.-smoothstep(.5,.9,age):1.));prm=vec4(r.w*6.28,glow);return;}
 kind=0.;
 if(id<210.){ // drawn in to the spot while it gathers, on a tightening curl
  if(r2.w<.25)return;float tb=r.x*(TH-.22);float life=.28+.22*r.y;float age=t-tb;if(age<0.||age>life)return;float k=age/life;float sg=E==2?-1.:1.;
  float R0=(56.+110.*r.w)*(.3+.7*seg(tb,0.,TH*.6));float an=r.z*TAU+sg*k*2.6;float rad=R0*pow(1.-k,1.4)+6.;pos=B+vec2(cos(an),sin(an))*rad;
  float k1=k+.03;float an1=r.z*TAU+sg*k1*2.6;vec2 p1=B+vec2(cos(an1),sin(an1))*(R0*pow(max(1.-k1,0.),1.4)+6.);
  hw=.8+1.2*r2.z;ax=(p1-pos)*.9+normalize(p1-pos+1e-3)*hw;col=vec4(ramp(.55+.4*k),sin(k*PI)*1.25);return;}
 if(id<520.){ // thrown out by the blast: sparks, and ash or grit that tumbles
  float ash=step(r2.w,.6);float age=t-TH-r.x*.04;float life=(.35+1.2*r.y*r.y)*(1.+ash*1.1);if(age<0.||age>life)return;float k=age/life;
  float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));float sp=(90.+700.*r.w*r.w)*(1.-ash*.3);float kd=2.8+2.*r2.x;
  vec2 wob=(nt(vec2(id*.137,age*.3+r.x)).rg-.5)*30.*age;pos=B+dv*(20.+26.*r2.y+sp*(1.-exp(-age*kd))/kd)+wob;vec2 vel=dv*sp*exp(-age*kd)+wob/(age+.05)*.3;
  hw=(.9+1.7*r2.z)*(1.-k*.5);ax=vel*.02+normalize(vel+1e-3)*hw;
  if(ash>.5){kind=3.;float sz=1.2+2.4*r2.z*r2.z;float sn=id+age*(2.+7.*r.y);ax=vec2(cos(sn),sin(sn))*sz*(.45+.55*abs(sin(sn*.6+id)));hw=sz*.6;col=vec4(ashCol(age,r2.x),(1.-k*k)*.92*fd);prm=vec4(1.,0.,0.,0.);return;}
  float tw=E==1?.8+.2*sin(rt*34.+id):.8+.2*sin(rt*50.+id);col=vec4(ramp(.92-.62*k),(1.-k*k)*tw*1.3*fd);return;}
 { // what hangs in the air afterwards and drifts up
  float tb=TH+.15+r.x*1.;float life=.5+.8*r.y;float age=t-tb;if(age<0.||age>life)return;float k=age/life;
  float an=r.z*TAU;float rad=sqrt(r.w)*138.;vec2 wob=(nt(vec2(id*.137,age*.25+r.x)).rg-.5)*26.;pos=B+vec2(cos(an),sin(an))*rad+vec2(-5.,-20.)*age+wob;
  hw=.7+1.*r2.z;ax=vec2(hw,0.);col=vec4(ramp(.75-.4*k),sin(k*PI)*(.6+.4*sin(rt*20.+id))*.9*fd);return;}
}
`;

const SPRAY_COMMON = `
const float TB=.45,TS=.72,TO=1.4,TF=2.2,AMB=.4,TM=.74;
vec2 Nn;float g,fd,RC,front,tail,pw,lng,dose;int E;
void setup(){Nn=vec2(-D.y,D.x);E=int(el+.5);g=seg(t,0.,TB);fd=1.-smoothstep(TF,2.8,t);RC=distance(F,B)+52.;
 float k=seg(t,TB,TS);front=RC*(1.-(1.-k)*(1.-k));float k2=seg(t,TO,TO+.34);tail=RC*1.06*pow(k2,1.4);
 pw=step(TB,t)*(1.-seg(t,TO,TO+.3));lng=max(t-TO,0.);dose=seg(t,TS,TO);}
vec3 ramp(float x){x=max(x,0.);
 if(E==0)return vec3(1.5*smoothstep(0.,.55,x)+1.5*x*x,1.75*pow(x,3.1),1.15*pow(x,7.));
 if(E==1)return vec3(.2*x+1.3*pow(x,2.6),.36*x+1.3*pow(x,2.),.6*smoothstep(0.,.5,x)+1.1*x);
 return vec3(.2*smoothstep(0.,.6,x)+1.05*x*x,.04*x+.9*pow(x,5.),.42*smoothstep(0.,.45,x)+.8*x);}
vec3 lcol(){return E==0?vec3(1.,.3,.07):E==1?vec3(.46,.6,.74):vec3(.36,.17,.62);}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){float fl=.84+.16*sin(rt*37.)*sin(rt*23.3);
 l1p=vec3(F+D*max(front,30.)*.6,52.);l1c=lcol()*(E==0?3.6:E==1?2.4:1.5)*pw*fl*(.4+.6*front/RC)*fd+lcol()*.6*exp(-lng*2.2)*step(TO,t)*fd;
 l2p=vec3(F,24.);l2c=lcol()*(1.5*g*g*step(t,TB)+(E==2?1.2:2.4)*pw*fl);}
`;

const SPRAY_SCENE = `
// Where a point sits in the cone: x how far out from the hand, y the angle off its middle line.
vec2 fan(vec2 p){vec2 q=p-F;return vec2(length(q),atan(dot(q,Nn),dot(q,D)));}
// The cone's own width at a distance: a tight jet at the hand that opens out.
float fanW(float r){return TM*(.16+.84*smoothstep(0.,110.,r));}
// 1 inside the body of the spray between its tail and its front, with a rounded end.
// How far the spray has got along one direction: further in the middle than at the sides, and ragged.
float frontAt(float th){return front*(1.-.2*(th/TM)*(th/TM))*(.86+.26*nt(vec2(th*1.9+seed,.37)).g);}
float fanM(float r,float th){float fr=frontAt(th);return smoothstep(tail-14.,tail+30.,r)*smoothstep(fr+6.,fr-30.,r);}
// Ice thrown up across the floor in the cone, each blade pointing away from the caster and rising as the
// front passes its foot: a few great ones far out, some middling, many small.
void iceFan(vec2 q,float shat,float fade,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 vec2 r0=q-F;if(dot(r0,D)<10.||fade<=0.)return;
 for(int j=0;j<24;j++){int i=23-j;float fi=float(i);vec4 k=fract(sin(vec4(fi*12.99+seed,fi*78.23+seed*1.3,fi*37.72+seed*.7,fi*93.9+seed))*43758.5453);
  float an,rb,L0,w0;
  if(i<5){an=(fi-2.+(k.x-.5)*.9)/2.6*TM*.8;rb=RC*(.58+.26*k.y);L0=50.+34.*k.w*k.w;w0=12.+6.*k.z;}
  else if(i<12){an=(fi-8.+(k.x-.5)*.9)/3.6*TM*.86;rb=RC*(.3+.5*k.y);L0=28.+20.*k.w;w0=7.+5.*k.z;}
  else{an=(k.x-.5)*2.*TM*.9;rb=RC*(.16+.74*k.y);L0=12.+15.*k.w;w0=4.+3.*k.z;}
  vec2 bd=rot(-an)*D;vec2 foot=F+bd*rb;if(distance(foot,B)<TR+12.)foot+=normalize(foot-B+vec2(.01,.02))*(TR+12.-distance(foot,B)+8.);
  vec2 dv=rot((k.z-.5)*.9)*bd,nv=vec2(-dv.y,dv.x);
  float gk=seg(front-rb,-6.,34.)*step(TB,t);if(gk<.02)continue;float grow=gk*(1.+.35*sin(gk*PI));
  float L=L0*grow,w=w0*min(grow,1.);vec2 rb0=q-foot;vec2 ql=vec2(dot(rb0,dv),dot(rb0,nv));if(ql.x<-w-14.||ql.x>L+14.||abs(ql.y)>w+14.)continue;
  float sh2=sat(shat*1.35-k.x*.35);vec2 g2=vec2(ql.x*.06+ql.y*.07,ql.y*.13-ql.x*.04)+fi;vec2 gi=floor(g2),gf=fract(g2);float hv=hash12(gi+fi*3.+seed);
  float there=step(sh2,hv*.72+.28)*fade;
  vec2 rs=rb0-vec2(5.,7.)*(.4+.6*ql.x/max(L,1.));vec2 qs=vec2(dot(rs,dv),dot(rs,nv));
  float shd=smoothstep(-2.5,2.5,spikeW(qs.x,L,w,L*(.14+.14*k.x))-abs(qs.y))*step(-w*.6,qs.x)*step(qs.x,L)*.68*fade*(1.-sh2);
  dMul(1.-shd);gem*=1.-shd;
  vec3 c,N;float cov=spike(ql,L,w,k,dv,q,(1.-gk)*2.5+.5*pow(.5+.5*sin(rt*2.3+fi*2.),12.),c,N)*there;if(cov<=0.)continue;
  float crack=sat(1.-min(min(gf.x,1.-gf.x)/.07,min(gf.y,1.-gf.y)/.13));c+=vec3(.8,.95,1.1)*crack*smoothstep(0.,.2,sh2)*step(hv*.5,sh2*1.5);
  c=cold(c)*.9;dMix(c*.26,cov);gem=mix(gem,c*.62,cov);n=normalize(mix(n,N,cov));wet=mix(wet,1.,cov);}
}
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 vec2 f=fan(q);float r=f.x,th=f.y;float e=1.-abs(th)/fanW(r);float fr=frontAt(th);
 float reach=smoothstep(fr+4.,fr-26.,r)*step(TB,t);vec4 f1=nt(q*.0046+.13),f2=nt(q*.011);float edge=smoothstep(-.1,.3,e+(f1.r-.5)*.3+(nt(q*.0021+seed).g-.5)*.5);
 if(E==0){
  // The floor under the gout is burnt in streaks that run out from the hand; its cracks glow and cool.
  float strk=nt(vec2(th*2.6+seed,r*.0035)).r;float m=edge*reach*smoothstep(8.,50.,r)*(.35+.65*dose)*(.55+.6*strk)*fd;dMul(1.-sat(m)*.9);
  float cr=nt(q*.0034+.21+seed*.05).a,cr2=nt(q*.0081).a;float ck=smoothstep(.07,.0,cr)+.5*smoothstep(.05,.0,cr2);
  float cool=lng>0.?exp(-lng*(1.3+r*.006)):1.;gem+=ramp(sat(ck*edge*reach*(.25+.75*dose)*smoothstep(.3,.7,strk+(f1.g-.5)*.5))*.85*(.9+.1*sin(rt*8.+r*.2)))*1.3*cool*fd;
  float hs=smoothstep(.62,.8,strk)*edge*reach*dose;gem+=ramp(.5)*hs*cool*.5*fd;}
 else if(E==1){
  // Crystals race over the floor: feathers of rime run out from the hand, needles fill in between them, and
  // the leading edge glitters as it goes.
  float dd=99.;if(t>TB&&e>-.25){float i0=floor(th/TM*3.3+.5);
   for(int j=-1;j<=1;j++){float i=i0+float(j);if(abs(i)>3.5)continue;float h1=hash12(vec2(i+9.,seed)),h2=hash12(vec2(i+31.,seed)),h3=hash12(vec2(i+57.,seed));
    float a=(i+(h1-.5)*.7)/3.3*TM*.92;vec2 dv=rot(-a)*D;vec2 r0=q-F;vec2 ql=vec2(dot(r0,dv),dot(r0,vec2(-dv.y,dv.x)));
    ql.y+=(h3-.5)*ql.x*ql.x*.0016+sin(ql.x*.024+h2*6.)*5.*smoothstep(0.,60.,ql.x)+(f1.r-.5)*12.;
    dd=min(dd,fern(ql-vec2(26.,0.),min(front,RC*(.62+.38*h2))-30.,7.+3.5*h1,20.+30.*h2,i+seed));}}
  float hz=hoar(q-F,front*.96,seed)*edge*.55;float film=edge*reach*smoothstep(10.,60.,r)*.22*(smoothstep(.16,.0,f1.a)*.6+f2.b*.5);
  rimePaint(dd,film,hz,f1,f2,fd,alb,gem,n,wet);
  gem+=vec3(.7,.9,1.1)*exp(-pow((r-fr+10.)/6.,2.))*edge*step(TB,t)*step(t,TS+.05)*smoothstep(.35,.7,f1.g)*(.3+.9*pow(f2.b,3.));
  if(t>TB)iceFan(q,seg(t,TO+.45,TO+1.),fd,alb,gem,n,wet);}
 else{
  // The stone in the cone goes dark and veins of light crawl out along it, then die back.
  float st=edge*reach*smoothstep(6.,50.,r)*(.4+.6*dose)*fd;dMul(1.-st*.82*(.6+.5*f1.g));
  float v=abs(nt(q*.0042+.3).r-.5)*2.,v2=abs(f2.g-.5)*2.;float vein=smoothstep(.07,.0,v)+.6*smoothstep(.06,.0,v2);
  gem+=ramp(.62)*vein*st*(.8+.2*sin(rt*8.-r*.1))*(lng>0.?exp(-lng*1.5):.45)*.8;}
}
// The licking tongues of a gout, from the picture; without it, streaming noise.
float tongues(float u,float v){
 if(hasTex>.5){float wv=(nt(vec2(u*1.6-rt*.6,.3)).r-.5)*.1;float a=texture(tx2,vec2(u*1.35-rt*1.9,clamp(v*.86+.07+wv,.02,.98))).r;
  float y2=v*1.5+.2-wv;float b=texture(tx2,vec2(u*2.3-rt*2.9+.37,.03+.94*abs(fract(y2*.5)*2.-1.))).r;return a*.62+b*.44;}
 return nt(vec2(u*.8-rt*2.1,v*.33)).r*.6+nt(vec2(u*1.9-rt*3.3,v*.7+.2)).g*.5;}
void body0(vec2 p){
 vec2 q=p-F;float rq=length(q);vec2 f=fan(p);float r=f.x,th=f.y;float tm=fanW(r);float e=1.-abs(th)/tm;float u=r/RC;float m=fanM(r,th)*pw;
 // It parts round the target and leaves a lee behind it, so the target is never lost in it.
 float dB=distance(p,B);float lee=smoothstep(.2,.09,abs(th))*smoothstep(RC-70.,RC-30.,r);float part=1.-.8*smoothstep(TR+16.,TR-4.,dB)-.55*lee;
 // Charge: the element is dragged into a hard knot at the hand.
 if(t<TB+.1){float rel=seg(t,TB,TB+.1);vec2 sp=rot((E==2?-1.:1.)*(rt*6.+log(rq+3.)*2.8))*q;float sw=nt(sp*.006).r;float R=(2.+10.*g*g)*(1.-rel);
  if(E==2){float v=abs(sw-.5)*2.;g_em+=ramp(.75)*smoothstep(.07,.0,v)*smoothstep(60.*g+6.,10.,rq)*smoothstep(R,R*2.,rq)*g*(1.-rel);
   smoke(vec3(0.),smoothstep(R+1.,R-1.,rq));g_em+=ramp(.97)*exp(-pow((rq-R)/1.6,2.))*1.8*step(.5,R);}
  else{float fe=smoothstep(.55,.75,sw)*smoothstep(60.*g+8.,10.,rq)*g*(1.-rel);g_em+=ramp(.45+.4*fe)*fe;
   float dd=1.-rq/(R*(.8+(nt(q*.02+rt).r-.5)));g_em+=ramp(sat(dd*1.6)*(.8+.3*g))*smoothstep(0.,.3,dd);g_em=mix(g_em,E==0?vec3(2.6,2.1,1.2):vec3(1.8,2.3,2.8),smoothstep(.3,.8,dd));}}
 if(m<=.001&&lng<=0.)return;
 float v=th/tm*.5+.5;
 if(E==0){
  float tg=tongues(pow(u,.8),v);float n2=nt(vec2(r*.006-rt*3.3,th*.9+.5)).r,n3=nt(vec2(r*.0019-rt*1.,th*.5+.3)).g;
  // Flame: thick and bright by the hand, torn into loose tongues and flecks toward its end and its sides.
  float dens=((e*1.15+.05)*(1.-u*.5)+(tg-.5)*(1.25+1.5*u)+(n2-.5)*.35-u*u*.45-.12)*m*part;float heat=sat((dens-.1)*1.7);
  g_em+=ramp(heat*(.86-.4*u))*smoothstep(0.,.2,heat)*1.;
  // Soot rolls along its edges and past its tips: the dark the flame stands against.
  float sb=(e*1.2+.34)*(.55+1.*n3)+(n2-.5)*.5-.1;float sm=smoothstep(.2,.62,sb)*smoothstep(30.,90.,r)*fanM(r*.93,th)*pw*(1.-heat*.95)*(.4+.6*u)*part;
  smoke(mix(vec3(.012,.01,.009),vec3(.4,.06,.01),sat(e)*(1.-u)*.6)*(.55+.9*n2),sm*.86);
  // A white-yellow jet at the hand.
  float jet=exp(-pow(th/(tm*.34),2.))*smoothstep(110.,6.,r)*smoothstep(tail-8.,tail+16.,r)*pw*(.6+.5*tg);g_em=mix(g_em,vec3(2.4,1.6,.7),sat(jet*1.1));
  // After it stops, the burnt fan smokes and the smoke is eaten away.
  if(lng>0.){vec2 dq=vec2(r*.004-lng*.1,th*1.1);float s1=nt(dq).r,s2=nt(dq*2.2+.3).g;float fm=smoothstep(RC*1.02,RC*.8,r)*smoothstep(10.,60.,r);
   float sf=(e+.2)*(.5+1.1*s1)+(s2-.5)*.5-.3-lng*.55;smoke(vec3(.024,.021,.019)*(.6+.8*s2),smoothstep(0.,.25,sf)*fm*smoothstep(0.,.2,lng)*.8*fd*part);}}
 else if(E==1){
  // A blast of freezing air: streaked mist, thin enough to see the floor freeze under it, with needles of light shot through.
  float n=nt(vec2(r*.0022-rt*2.8,th*1.2)).r,n2=nt(vec2(r*.005-rt*4.4,th*2.6+.3)).g;float dens=(e*1.1+.15)*(.5+1.*n)+(n2-.5)*.6-u*.35;
  float mist=smoothstep(.2,.9,dens)*m*part;smoke(vec3(.36,.52,.78)*(.4+.8*n2),mist*.2);g_em+=vec3(.06,.22,.6)*mist*.45;
  float nd=smoothstep(.63,.82,nt(vec2(r*.0011-rt*4.6,th*3.4)).r)*smoothstep(0.,.3,e)*m*part;g_em+=vec3(.7,.9,1.1)*nd*(1.3-.7*u);
  float jet=exp(-pow(th/(tm*.3),2.))*smoothstep(80.,6.,r)*smoothstep(tail-8.,tail+16.,r)*pw;g_em=mix(g_em,vec3(1.7,2.2,2.7),sat(jet));
  // What is left hangs as a low mist and thins.
  if(lng>0.){float s1=nt(q*.005+vec2(rt*.05,0.)).r,s2=nt(q*.012).g;float sf=(e+.2)*(.5+1.1*s1)+(s2-.5)*.5-.35-lng*.7;
   smoke(vec3(.4,.56,.78)*(.45+.8*s2),smoothstep(0.,.3,sf)*smoothstep(RC*1.02,RC*.8,r)*smoothstep(10.,60.,r)*smoothstep(0.,.2,lng)*.22*fd);}}
 else{
  // Shadow tendrils: thick at the root, forking to hooked tips, stretching as the wave runs out and writhing as
  // they hold. They are black; only their reaching tips are edged with light. They wither from the root.
  float fr=max(frontAt(th),1.);float ut=r/fr;float wr=(nt(vec2(ut*1.4-rt*.5,.7+seed)).r-.5)*.2*ut;float val;
  if(hasTex>.5){val=texture(tx2,vec2(clamp(ut*.96+.01,.01,.99),clamp(v+wr,.02,.98))).g*step(ut,1.)*step(0.,e+.15);}
  else{float a=abs(nt(vec2(ut*.7-rt*.1+seed,(v+wr)*1.1)).r-.5)*2.,b=abs(nt(vec2(ut*1.4+.3,(v+wr)*2.4+seed)).g-.5)*2.;
   val=max(smoothstep(.2-.12*ut,.0,a),.8*smoothstep(.12-.07*ut,.0,b))*smoothstep(1.,.86,ut)*smoothstep(-.05,.2,e);}
  float n3=nt(p*.012+vec2(rt*.1,0.)).r;float eat=smoothstep(tail+46.,tail-6.,r)*step(.001,tail)*1.2+lng*.25;
  float fv=val-.2-eat+(n3-.5)*.3*sat(lng*3.);float sm=smoothstep(0.,.07,fv)*step(TB,t)*fd*part;float ed=smoothstep(-.05,.0,fv)*(1.-smoothstep(.0,.09,fv))*step(TB,t)*fd*part;
  // A low violet light under them, so the black has something to stand against.
  g_em+=ramp(.5)*smoothstep(-.1,.4,e+(n3-.5)*.5)*fanM(r,th)*pw*(.07+.13*n3)*smoothstep(8.,60.,r);
  smoke(vec3(.004,.0,.01),sm*.97);g_em*=1.-sm;g_void=sm*.9;
  float tip=smoothstep(.45,1.,ut);g_em+=ramp(.74)*ed*(.22+1.5*tip*(1.-dose*.6)+1.2*sat(lng*4.)*exp(-lng*3.));
  g_em+=ramp(.5)*smoothstep(.72,.96,val)*sm*.1;
  g_em+=ramp(.9)*exp(-rq*rq/90.)*pw*.8;}
}
void body(vec2 p){body0(p);g_em=grimEm(g_em);if(E==1)g_sm.rgb=cold(g_sm.rgb);}
`;

const SPRAY_PART = `
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);vec3 l1p,l1c,l2p,l2c;lights(l1p,l1c,l2p,l2c);
 float an=(r.z-.5)*2.*TM*.92;vec2 dv=rot(-an)*D;
 if(id<26.){kind=1.;float tb=TO-.1+r.x*.5;float life=.9+.8*r.y;float age=t-tb;if(age<0.||age>life)return;float k=age/life;
  vec2 o=F+dv*RC*(.2+.75*sqrt(r.w));vec2 v=dv*30.+vec2(-8.,-22.);pos=o+v*(1.-exp(-age*2.5))/2.5;float sz=(8.+9.*r2.x)*(1.+1.8*(1.-exp(-age*2.)));ax=vec2(sz,0.);hw=sz;
  float a=smoothstep(0.,.2,k)*(1.-smoothstep(.35,1.,k))*(E==0?.3:E==1?.05:.2)*fd;vec2 ld=l1p.xy-pos;float att=1./(1.+dot(ld,ld)/5000.);
  col=vec4(E==0?vec3(.03,.025,.022):E==1?vec3(.25,.29,.33):vec3(.012,.004,.02),a);prm=vec4(r.x*6.28+age*(r.y-.5)*1.6,normalize(ld+1e-4),min(dot(l1c,vec3(.33))*att*.16,E==0?1.:.15));return;}
 if(id<46.){if(E!=1)return;kind=2.;float age=t-TO-.5-r2.x*.45;if(age<0.)return;float sp=40.+110.*r.y;pos=F+dv*(RC*(.3+.6*r.w)+sp*(1.-exp(-age*3.6))/3.6);
  float sz=1.6+2.8*r2.z*r2.z;float ang=r.w*6.28+(1.-exp(-age*3.))*(r.x-.5)*9.;ax=vec2(cos(ang),sin(ang))*sz*1.3;hw=sz;
  col=vec4(vec3(.17,.24,.31),fd*(1.-smoothstep(.5,.9,age)));prm=vec4(r.w*6.28,vec3(.42,.52,.6)*(.4+.6*exp(-age*2.)));return;}
 kind=0.;
 if(id<360.){ // carried out along the spray
  float ash=E==0?step(r2.w,.45):0.;float tb=mix(TB,TO+.05,r.x);float age=t-tb;float life=(.3+.55*r.y)*(1.+ash*.8);if(age<0.||age>life)return;float k=age/life;
  float sp=RC*(1.6+2.4*r.w);float kd=3.2+1.5*r2.x;vec2 wob=(nt(vec2(id*.137,age*.5+r.x)).rg-.5)*40.*age;
  pos=F+dv*(8.+sp*(1.-exp(-age*kd))/kd)+wob;vec2 vel=dv*sp*exp(-age*kd)+wob/(age+.05)*.3;
  hw=(.8+1.5*r2.z)*(1.-k*.5);ax=vel*.02+normalize(vel+1e-3)*hw;
  if(ash>.5){kind=3.;float sz=1.1+2.*r2.z;float sn=id+age*(2.+6.*r.y);ax=vec2(cos(sn),sin(sn))*sz*(.45+.55*abs(sin(sn*.6+id)));hw=sz*.6;col=vec4(ashCol(age,r2.x),(1.-k*k)*.9*fd);prm=vec4(1.,0.,0.,0.);return;}
  float tw=E==1?.8+.2*sin(rt*30.+id):1.;col=vec4(ramp(.9-.6*k),(1.-k)*tw*(E==2?.9:1.25)*fd);return;}
 if(id<440.){if(r2.w<.4)return;float tb=r.x*(TB-.14);float life=.18+.12*r.y;float age=t-tb;if(age<0.||age>life)return;float k=age/life;
  float a2=r.z*TAU;vec2 d2=vec2(cos(a2),sin(a2));float rad=(40.+60.*r.w)*pow(1.-k,1.6)+5.;pos=F+d2*rad;
  hw=.7+.9*r2.z;ax=d2*(6.+14.*(1.-k));col=vec4(ramp(.6+.35*k),sin(k*PI)*1.15);return;}
 { // what hangs over the marked floor afterwards
  float tb=TO+r.x*.8;float life=.5+.7*r.y;float age=t-tb;if(age<0.||age>life)return;float k=age/life;
  vec2 wob=(nt(vec2(id*.137,age*.25+r.x)).rg-.5)*24.;pos=F+dv*RC*(.15+.8*sqrt(r.w))+vec2(-5.,-18.)*age+wob;
  hw=.7+1.*r2.z;ax=vec2(hw,0.);col=vec4(ramp(.75-.4*k),sin(k*PI)*(.6+.4*sin(rt*20.+id))*.85*fd);return;}
}
`;

/**
 * Each look's pieces. The scene is spliced after the shared grim mood and
 * ice; the sprites after the shared ash.
 */
export const AREA_PIECES = Object.freeze({
  blast: Object.freeze({ common: PICS + BLAST_COMMON, scene: BLAST_SCENE, part: BLAST_PART, count: 600, textures: AREA_TEXTURES, voidFix: true }),
  spray: Object.freeze({ common: PICS + SPRAY_COMMON, scene: SPRAY_SCENE, part: SPRAY_PART, count: 520, textures: AREA_TEXTURES, voidFix: true }),
});
