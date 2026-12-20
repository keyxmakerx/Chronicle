// Copied unchanged from the Chronicle Sync Foundry module (scripts/_spell-fx-lightning-shader.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * The comet and the lance in lightning, approved on the showcase with their
 * own impact: a knot of plasma that drags forked arcs and lands as one short,
 * heavy strike, and a held arc struck again and again along a new path. Each
 * is a program of its own, so the fire, frost and dark comet and lance keep
 * their approved text. Made into a see-through overlay the way those were
 * (_spell-fx-strike-shader.mjs): no floor, tokens, floor lighting, floor
 * bending or grade; the char lines, the branching burn and the ring of dust
 * are a decal kept off both tokens.
 *
 * Every arc is a crooked line of straight runs that forks at its kinks.
 * Large-area brightness changes at most three times a second; only thin arcs
 * flicker. The burn figures and the dust read marks-a.png and marks-b.png,
 * with area-a.png's burn as the next choice and forked strokes in code last.
 */

/** The pictures, in slot order, all clamped: marks-a, marks-b, area-a. */
export const LIGHTNING_TEXTURES = Object.freeze([{ name: 'marks-a.png', clamp: true }, { name: 'marks-b.png', clamp: true }, { name: 'area-a.png', clamp: true }]);

// The page's pictures by its names: its second pair (burns, dust) together, its first burn alone.
const PICS = `
#define tx3 fxTex0
#define tx4 fxTex1
#define hasTex3 min(fxHas0,fxHas1)
#define tx1 fxTex2
#define hasTex fxHas2
`;

const BOLT_LIB = `
float jg(float x,float sd){float i=floor(x),f=x-i;float a=hash12(vec2(i,sd)),b=hash12(vec2(i+1.,sd));
 float k=.22+.56*hash12(vec2(i+.5,sd+7.3));float mid=mix(a,b,k)+(hash12(vec2(i+.25,sd+13.1))-.5)*.7;
 return (f<k?mix(a,mid,f/k):mix(mid,b,(f-k)/(1.-k)))-.5;}
float jag(float x,float sd){return jg(x/41.,sd)+jg(x/17.+3.1,sd+1.7)*.45+jg(x/6.5+7.3,sd+2.9)*.17;}
// Distance to one crooked stroke from (0,0) to (L,0). amp is how far it strays; pin holds the far end
// in place as well as the root.
float strokeD(vec2 q,float L,float amp,float sd,float pin){
 float x=clamp(q.x,0.,L);float e0=L*.18+4.;float env=sat(x/e0)*mix(1.,sat((L-x)/e0),pin);
 float y=jag(x,sd)*amp*env,y2=jag(x+1.5,sd)*amp*env;float s=(y2-y)/1.5;
 return length(vec2(q.x-x,(q.y-y)*inversesqrt(1.+s*s)));}
// A forked bolt from (0,0) to (L,0). x is the distance to the main channel, y to its forks. Forks leave
// where the channel is, lean the way it is going, thin toward their tips and fork once more.
vec2 bolt(vec2 q,float L,float amp,float sd,float forks,float pin){
 if(L<2.||abs(q.y)>amp+L*.5+12.||q.x<-14.||q.x>L*1.35+14.)return vec2(99.);
 float dm=strokeD(q,L,amp,sd,pin);float df=99.;float e0=L*.18+4.;
 for(int i=0;i<5;i++){float fi=float(i);if(fi>=forks)break;vec4 k=fract(sin(vec4(fi*12.99+sd,fi*78.23+sd*1.3,fi*37.72+sd*.7,fi*93.9+sd))*43758.5453);
  float xb=L*(.1+.76*(fi+k.x*.8)/forks);vec2 o=vec2(xb,jag(xb,sd)*amp*sat(xb/e0)*mix(1.,sat((L-xb)/e0),pin));
  float sg=k.y<.5?-1.:1.;float Lf=min((L-xb)*(.3+.6*k.w)+10.,L*.5);float s1=sd+fi*17.3+5.;
  vec2 q2=rot(sg*(.3+.55*k.z))*(q-o);df=min(df,strokeD(q2,Lf,amp*.6,s1,0.)+sat(q2.x/Lf)*1.5);
  float x3=Lf*(.3+.3*k.x);vec2 o2=vec2(x3,jag(x3,s1)*amp*.6*sat(x3/(Lf*.18+4.)));float L3=Lf*(.3+.35*k.y);
  vec2 q3=rot(-sg*(.4+.45*k.w))*(q2-o2);df=min(df,strokeD(q3,L3,amp*.4,s1+11.,0.)+1.+sat(q3.x/L3)*1.3);}
 return vec2(dm,df);}
// A bolt's light: a hard white-violet core, thinner on the forks, and a tight glow that falls off fast.
vec3 boltLight(vec2 d,float w,float pw){
 float core=smoothstep(w+.8,w-.2,d.x)+smoothstep(w*.55+.7,w*.55-.3,d.y)*.8;
 float glow=exp(-d.x/(2.+w))*.6+exp(-d.y/2.)*.3+exp(-min(d.x,d.y)/8.)*.1;
 return (vec3(1.8,1.75,2.35)*core+vec3(.3,.36,1.25)*glow)*pw;}
// Only the glow: what the eye keeps of the stroke before.
vec3 boltGhost(vec2 d,float pw){return vec3(.22,.2,.95)*(exp(-d.x/2.6)*.6+exp(-d.y/2.)*.3)*pw;}
// The grim grade for lightning: it keeps its cold blue-violet and its white heart, and loses its soft haze.
vec3 grimL(vec3 e){float l=dot(e,vec3(.3,.55,.15));e=mix(vec3(l),e,.9)*vec3(.9,.92,1.);return e*mix(.45,1.,smoothstep(.03,.5,l));}
`;

// The branching burn a strike leaves on stone: from a picture when there is one, else from forked strokes.
const BURN_LIB = `
// Two different painted figures, each turned its own way and at its own size and pulled about unevenly,
// so no strike leaves the same mark and none is a tidy star.
void burnUV(vec2 r,float R,float sd,out vec2 u1,out vec2 u2){vec2 w=(nt(r*.0035+sd*.13).rg-.5)*R*.12;
 u1=rot(sd*1.7)*(r+w)/(R*2.)+.5;u2=clamp(rot(sd*1.7+2.3+.7*sin(sd*3.1))*(r-w*.8+vec2(R*.04,0.))/(R*1.46)+.5,0.,1.);}
float burnSoft(vec2 r,float R,float sd,float lod){
 if(hasTex3>.5){vec2 u1,u2;burnUV(r,R,sd,u1,u2);return max(textureLod(tx3,u1,lod).r,textureLod(tx3,u2,lod).g*.9);}
 if(hasTex>.5)return textureLod(tx1,rot(sd*1.7)*r/(R*2.)+.5,lod).r;
 return smoothstep(R*.8,R*.2,length(r))*.25;}
float burnFig(vec2 r,float R,float sd){float d=length(r);if(d>R*1.05)return 0.;
 if(hasTex3>.5){vec2 u1,u2;burnUV(r,R,sd,u1,u2);return sat(max(texture(tx3,u1).r,texture(tx3,u2).g*.9)*1.3)*smoothstep(R*1.02,R*.8,d);}
 if(hasTex>.5){vec2 u=rot(sd*1.7)*r/(R*2.)+.5;float v=texture(tx1,u).r;return sat(v*1.25)*smoothstep(R*1.02,R*.8,d);}
 float v=0.;for(int i=0;i<6;i++){float fi=float(i);float h1=hash12(vec2(fi,sd)),h2=hash12(vec2(fi+31.,sd));float a=(fi+(h1-.5)*.9)/6.*TAU+sd;
  vec2 dv=vec2(cos(a),sin(a));vec2 q=vec2(dot(r,dv),dot(r,vec2(-dv.y,dv.x)));float L=R*(.42+.58*h2*h2+(i<2?.3:0.));
  vec2 b=bolt(q,min(L,R),9.+8.*h1,sd+fi*7.7,5.,0.);float u=sat(q.x/L);
  v=max(v,max(smoothstep(2.6-1.8*u,.4,b.x),.6*smoothstep(1.3,.2,b.y)));}
 return v;}
`;

const COMET_COMMON = `
const float TG=.52,TH=.92,TF=2.2,AMB=.4;
vec2 Nn,P;float fk,h,g,fd;
vec2 headAt(float tt){float k=seg(tt,TG,TH);return mix(F,B-D*12.,k*(.3+.7*k));}
void setup(){Nn=vec2(-D.y,D.x);P=headAt(t);fk=seg(t,TG,TH);h=t-TH;g=seg(t,0.,TG);fd=1.-smoothstep(TF,2.8,t);}

const int E=3;
vec3 ramp(float x){x=max(x,0.);return vec3(.16*smoothstep(0.,.6,x)+1.5*pow(x,2.6),.12*x+1.5*pow(x,2.9),.6*smoothstep(0.,.42,x)+1.3*x);}
vec3 lcol(){return vec3(.42,.5,1.);}

// The strike, then one weaker return stroke: two beats of brightness and no more.
float crack(float x){return x<0.?0.:exp(-x*7.5)+.5*exp(-max(x-.19,0.)*11.)*step(.19,x);}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 float fl=.86+.14*sin(rt*31.)*sin(rt*17.3);
 if(h<0.){l1p=vec3(P,24.);l1c=lcol()*fl*(t<TG?1.5*g*g:3.);}
 else{l1p=vec3(B,34.+30.*(1.-exp(-h*6.)));l1c=lcol()*(5.5*crack(h)+.9*exp(-h*1.8))*fd;}
 l2p=vec3(F,24.);l2c=lcol()*1.3*exp(-max(t-TG,0.)*7.)*step(TG,t);}
`;

const COMET_SCENE = `
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 // A thin crooked char line under the flight, with twigs, laid down as the knot passes.
 float a=dot(q-F,D),c=dot(q-F,Nn);float fl=distance(P,F),Lf=distance(B,F)-26.;
 if(fk>0.&&abs(c)<70.){vec2 b=bolt(vec2(a-8.,c),Lf,7.,seed+3.,5.,1.);float m=smoothstep(fl,fl-26.,a)*fd;
  float ln=max(smoothstep(1.7,.4,b.x),.7*smoothstep(1.1,.2,b.y))*m;dMul(1.-ln*.9);dMul(1.-exp(-min(b.x,b.y)/5.)*.35*m);
  gem+=ramp(.75)*ln*exp(-max(fl-a,0.)*.02)*(h<0.?1.:exp(-h*4.))*.9;}
 if(h>0.){vec2 r=q-B;float d=length(r);float Rv=150.*(1.-exp(-h*13.));
  float v=burnFig(r,150.,seed)*smoothstep(Rv,Rv-24.,d);float soot=smoothstep(70.,14.,d+(nt(q*.006).g-.5)*50.)*(1.-exp(-h*9.))*.6;
  float ch=smoothstep(.06,.4,v);float halo=(hasTex>.5||hasTex3>.5)?burnSoft(r,150.,seed,3.5)*smoothstep(Rv,Rv-24.,d):ch*.3;dMul(1.-max(max(ch*.95,soot),sat(halo*1.6)*.6)*fd);n=normalize(n+vec3((nt(q*.02).rg-.5)*ch*1.2,0.));
  // It glows white where the current still runs, then cools through violet; the thick trunks hold a dull ember longest.
  // The current goes on running through patches of the figure for a second, a different patch each time, and dies.
  float pat=smoothstep(.52,.7,nt(q*.011+vec2(floor(rt*13.)*.37,seed)).r)*exp(-h*2.3)*(1.-smoothstep(1.,1.5,h))*smoothstep(.1,.25,h);
  float run=crack(h)*(.75+.25*sin(rt*43.-d*.25))+pat*.55;gem+=(vec3(1.5,1.5,2.1)*v*v*run*1.5+ramp(.7)*v*exp(-h*3.4)*.9)*fd;
  gem+=vec3(.7,.16,.05)*smoothstep(.55,.95,v)*exp(-h*1.5)*smoothstep(.15,.5,h)*.4*(.7+.3*sin(rt*9.+d*.4))*fd;
  // The shock lifts a ring of dust off the floor. It rolls out under the tokens, lit by the strike, and is eaten away.
  float x=max(h-.015,0.);float Rd=46.+135.*(1.-exp(-x*4.6))+x*12.;vec2 dr=dustRing(r,Rd,.08+seg(x,.06,.95)*.92,seed);
  float da=dr.y*.55*smoothstep(0.,.04,x)*fd;dMix(mix(vec3(.026,.026,.032),vec3(.12,.125,.15),smoothstep(.3,.95,dr.x)),da);n=normalize(mix(n,vec3(0.,0.,1.),da*.8));}
}
void gather(vec2 p){
 float rel=seg(t,TG,TG+.1);vec2 q=p-F;float r=length(q);float on=g*(1.-rel);
 smoke(vec3(.006,.008,.02),exp(-r*r/(1500.*g+1.))*on*.55);
 // Arcs crawl in to the hand from the air around it, each lasting a few frames.
 for(int i=0;i<4;i++){float fi=float(i);float id=floor(rt*(7.+fi)+fi*.37);float lf=fract(rt*(7.+fi)+fi*.37);vec2 k=hash22(vec2(id,fi+seed));
  float an=k.x*TAU;float L=(20.+44.*k.y)*g;vec2 dv=vec2(cos(an),sin(an));vec2 o=q-dv*L;vec2 ql=vec2(-dot(o,dv),dot(o,vec2(-dv.y,dv.x)));
  vec2 b=bolt(ql,L,5.+4.*k.y,id+fi*3.1,2.,1.);g_em+=boltLight(b,.5,on*(1.-lf*lf)*(.5+.5*g));}
 float R=2.+5.5*g*g*(1.-.25*smoothstep(.82,1.,g));float n=nt(rot(rt*5.)*q*.03).r;
 g_em+=ramp(.8)*exp(-r/(R*1.2+3.*n))*on*1.3;g_em=mix(g_em,vec3(2.2,2.2,2.9),smoothstep(R,R*.4,r)*on);
}
void flight(vec2 p){
 vec2 r=p-P;float a=dot(r,D),c=dot(r,Nn);float d=length(r);float len=distance(P,F);float L=clamp(len*.95,16.,170.);float bk=max(-a,0.),s=min(bk/L,1.);
 // Burnt air hangs behind the knot, dark, so the arcs have something to stand against.
 float n3=nt(vec2(a*.0021+rt*.8,c*.006+.3)).g,n4=nt(vec2(a*.005+rt*1.4,c*.013)).r;
 float sb=1.-abs(c+(n3-.5)*30.*s)/(10.+26.*s);float sm=smoothstep(.15,.65,sb*(.5+1.1*n3)+(n4-.5)*.5)*smoothstep(6.,-18.,a)*(1.-smoothstep(.6,1.,s));
 smoke(vec3(.012,.015,.03)*(.5+.9*n4),sm*.8);
 // The tail: a forked arc trailing back to where it came from, struck again and again, with the stroke before as a ghost.
 float id=floor(rt*11.),lf=fract(rt*11.);vec2 qt=vec2(-a,c);
 vec2 b=bolt(qt,L,10.+5.*hash12(vec2(id,1.)),id+seed,4.,0.);float tp=1.-.75*s;
 g_em+=boltLight(b,1.5*tp,(1.-.4*lf)*(.5+.6*tp));
 vec2 b2=bolt(vec2(-a,c+3.),L*.7,16.,id*1.7+seed+40.,3.,0.);g_em+=boltLight(b2,.5*tp,(1.-.6*lf)*tp*.8);
 vec2 b0=bolt(qt,L,10.+5.*hash12(vec2(id-1.,1.)),id-1.+seed,4.,0.);g_em+=boltGhost(b0,(1.-lf)*.8*tp);
 // It earths: short arcs jump from the knot to the floor beside it.
 for(int i=0;i<2;i++){float fi=float(i);float ph=rt*(6.+2.*fi)+fi*.5;float gi=floor(ph),gl=fract(ph);vec2 k=hash22(vec2(gi,fi+7.+seed));
  vec2 G=headAt((gi-fi*.5)/(6.+2.*fi))+Nn*(i==0?1.:-1.)*(20.+30.*k.x)-D*(6.+30.*k.y);vec2 dv=G-P;float Lg=length(dv);dv/=Lg+1e-3;if(Lg>110.)continue;
  vec2 ql=vec2(dot(r,dv),dot(r,vec2(-dv.y,dv.x)));vec2 bg=bolt(ql,Lg,6.+.08*Lg,gi+fi*5.,2.,1.);g_em+=boltLight(bg,.6,1.-gl*gl);
  vec2 rg=p-G;g_em+=vec3(.8,.8,1.5)*exp(-dot(rg,rg)/7.)*(1.-gl)*.7;}
 // The knot itself: a white heart, drawn out along its path, in a ragged corona that is brightest ahead.
 vec2 dir=r/(d+1e-3);float n=nt(dir*.42+vec2(rt*1.7,d*.004)).r,n2=nt(dir*1.1-vec2(d*.006,rt*2.3)).g;
 float bow=.6+.9*max(dot(dir,D),0.);float cor=exp(-d/(6.+19.*n*n*bow))*(.5+n2);g_em+=ramp(.55+.3*n2)*cor*1.3;
 vec2 ce=vec2(a>0.?a/11.:a/22.,c/7.5);float cd=1.-length(ce);g_em=mix(g_em,vec3(2.3,2.3,3.),smoothstep(0.,.45,cd+(n2-.5)*.3));
}
void hit(vec2 p){
 vec2 r=p-B;float d=length(r);
 // Thin acrid smoke lifts off the burn in the burn's own shape, drifts, and is eaten away from its thin parts.
 float sh=max(h-.08,0.);vec2 dr=vec2(-16.,-30.)*sh+(nt(r*.006+vec2(0.,rt*.05)).rg-.5)*26.*sh;float e1=nt((r-dr)*.011+seed).r,e2=nt((r-dr*.6)*.027).g;
 float src=(hasTex>.5||hasTex3>.5)?burnSoft(r-dr,150.,seed,2.2+2.*sat(sh))*2.2:smoothstep(120.,30.,length(r-dr))*.5;
 float sf=src*(.6+.9*e1)-.16-smoothstep(.1,1.5,sh)*.75+(e2-.5)*.3;float sm=smoothstep(0.,.1,sf)*smoothstep(0.,.12,sh);
 smoke(mix(vec3(.007,.008,.012),vec3(.04,.045,.062),smoothstep(.0,.35,sf)*(.5+e2))*(1.+2.*crack(h)),sm*.6*fd);
 // The strike column, seen from above: burnt air goes dark round it first, so the white has black beside it.
 float cn=nt(r/(d+1e-3)*.5+seed).r,cn2=nt(r/(d+1e-3)*1.7-seed).g;vec2 lop=vec2(cos(seed*2.3),sin(seed*2.3));float sd1=.55+.75*sat(dot(r/(d+1e-3),lop)*.5+.5);
 float col0=exp(-h*13.);smoke(vec3(.003,.004,.01),smoothstep(74.,30.,d+(cn-.5)*40.)*col0*.82);
 // A blinding core with a hard ragged edge inside a torn corona that reaches further on one side. No rays.
 float cn3=nt(r*.011+vec2(seed,rt*.9)).r;float cor=exp(-d/(7.+34.*cn*cn*sd1))*(.35+1.1*cn3)*smoothstep(.25,.6,cn+cn3*.5);g_em+=ramp(.62+.3*cn3)*cor*col0*1.5;
 g_em=mix(g_em,vec3(2.7,2.6,3.3),smoothstep(19.+9.*cn*sd1,11.,d)*sat(col0*1.6));
 // Forked bolts leap out: one long, one middling, two short, crowded to one side, a few frames apart. The long ones strike once more.
 for(int i=0;i<4;i++){float fi=float(i);float x=h-fi*.003;float pw=crack(x);if(pw<.02)continue;float st=step(.19,x);if(st>.5&&i>1)continue;
  vec3 k=fract(sin(vec3(fi*12.99+seed+st*5.,fi*78.23+seed*1.3,fi*37.72+seed*.7+st*3.))*43758.5453);
  float an=seed*2.3+(i==0?-.35:i==1?.5:i==2?2.4:4.2)+(k.x-.5)*.6;float L=(i==0?150.+40.*k.y:i==1?92.+26.*k.y:i==2?58.+18.*k.y:36.+14.*k.y)*(1.-.22*st);
  vec2 dv=vec2(cos(an),sin(an));vec2 o=r-dv*14.;vec2 ql=vec2(dot(o,dv),dot(o,vec2(-dv.y,dv.x)));
  vec2 b=bolt(ql,L,9.+.08*L,fi*9.1+seed+st*13.,i<2?5.:3.,0.);float u=sat(ql.x/L);b.x+=u*u*1.2;
  g_em+=boltLight(b,(i==0?2.5:i==1?1.7:1.1)*(1.-.6*u)*(.6+.4*pw),min(pw*1.6,1.3));}
 // The web: thin arcs go on jumping from the target to the floor and across the target itself, a new path
 // each time, fewer and shorter as the charge drains, and then none.
 float lg=smoothstep(.012,.04,h)*exp(-h*2.1)*(1.-smoothstep(1.,1.45,h));
 if(lg>.02&&d<150.){for(int i=0;i<5;i++){float fi=float(i);if(h>.45+.24*fi)continue;float ph=rt*(8.5+fi*1.9)+fi*.41;float id=floor(ph),lf=fract(ph);
   vec4 k=fract(sin(vec4(id*12.99+fi,id*78.23+fi*1.3,id*37.72+seed,id*93.9+fi*2.1))*43758.5453);
   float a1=k.x*TAU;float a2=a1+(k.y-.5)*(i<2?3.6:2.2);float r1=TR*(i<2?.9:.35+.6*k.z);float r2=i<2?TR*(.3+.65*k.w):TR+12.+(38.+70.*k.w)*exp(-h*1.6);
   vec2 P1=vec2(cos(a1),sin(a1))*r1,P2=vec2(cos(a2),sin(a2))*r2;vec2 dv=P2-P1;float L=length(dv);dv/=L+1e-3;vec2 o=r-P1;vec2 ql=vec2(dot(o,dv),dot(o,vec2(-dv.y,dv.x)));
   vec2 b=bolt(ql,L,5.+.11*L,id+fi*2.3,2.,1.);float pw=lg*(1.-lf*lf)*(i<2?.85:1.);g_em+=boltLight(b,.55+.35*k.z,pw);
   // Where an arc earths, a spot of the floor glows for the frames it lasts.
   vec2 e=r-P2;g_em+=vec3(.7,.75,1.5)*exp(-dot(e,e)/9.)*pw*.6*step(1.5,fi);}}
}
void body(vec2 p){if(t<TG+.25)gather(p);if(fk>0.&&h<0.)flight(p);if(h>=0.)hit(p);g_em=grimL(g_em);}
`;

const COMET_PART = `
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);vec3 l1p,l1c,l2p,l2c;lights(l1p,l1c,l2p,l2c);float lum=dot(l1c,vec3(.33));
 if(id<24.){kind=1.;float tb,life,sz;vec2 v,o;float k3;
  if(id<10.){tb=mix(TG+.05,TH-.03,(id+r.x)/10.);life=.6+r.y*.5;o=headAt(tb)-D*14.+Nn*(r.z-.5)*10.;v=Nn*(r.z-.5)*60.-D*24.*r.w;k3=2.5;sz=5.+6.*r.w;}
  else{tb=TH+.03+r.x*.14;life=1.+r.y*.8;float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));o=B+dv*(10.+20.*r2.x);v=dv*(90.+200.*r.w)+vec2(-20.,-40.);k3=3.2;sz=9.+9.*r2.y;}
  float age=t-tb;if(age<0.||age>life)return;float k=age/life;pos=o+v*(1.-exp(-age*k3))/k3;sz*=1.+1.8*(1.-exp(-age*2.2));ax=vec2(sz,0.);hw=sz;
  float a=smoothstep(0.,.2,k)*(1.-smoothstep(.35,1.,k))*.22*fd;vec2 ld=l1p.xy-pos;float att=1./(1.+dot(ld,ld)/5000.);
  col=vec4(vec3(.012,.014,.02),a);prm=vec4(r.x*6.28+age*(r.y-.5)*1.6,normalize(ld+1e-4),min(lum*att*.1,.25));return;}
 if(id<38.){kind=2.;float an=r.x*TAU;vec2 dv=normalize(vec2(cos(an),sin(an))+D*.4);float age=t-TH;if(age<0.)return;
  float sp=120.+320.*r.y;pos=B+dv*(20.+sp*(1.-exp(-age*3.6))/3.6);float sz=1.4+2.3*r.z*r.z;float ang=r.w*6.28+(1.-exp(-age*3.))*(r.x-.5)*9.;ax=vec2(cos(ang),sin(ang))*sz*1.3+dv*sp*exp(-age*3.6)*.012;hw=sz;
  col=vec4(vec3(.012,.012,.016),fd);prm=vec4(r.w*6.28,vec3(.5,.5,1.2)*exp(-age*3.));return;}
 kind=0.;
 if(id<170.){ // sparks spat sideways off the knot: quick, short, and they jink
  float tb=mix(TG,TH,r.x);float age=t-tb;float life=.1+.3*r.y*r.y;if(age<0.||age>life)return;float k=age/life;
  vec2 o=headAt(tb)+Nn*(r.z-.5)*10.;vec2 v=-D*(20.+160.*r2.x)+Nn*(r2.y-.5)*520.;float kd=5.;
  vec2 jk=(nt(vec2(id*.137,floor(age*26.)*.21+r.x)).rg-.5)*14.;pos=o+v*(1.-exp(-age*kd))/kd+jk*k;vec2 vel=v*exp(-age*kd)+jk*8.;
  hw=(.6+1.*r2.z)*(1.-k*.5);ax=vel*.02+normalize(vel+1e-3)*hw;col=vec4(ramp(.95-.5*k),(1.-k)*(.7+.3*sin(rt*70.+id))*1.3);return;}
 if(id<380.){ // thrown from the strike
  // Most leave with the strike; the last few dozen pop off the burn later, further out, as it crackles.
  float late=step(330.,id)*(.15+1.05*r2.y);float age=t-TH-r.x*.04-late;float life=.12+.75*r.y*r.y*(1.-.5*step(.01,late));if(age<0.||age>life)return;float k=age/life;
  float an=r.z*TAU;vec2 dv=normalize(vec2(cos(an),sin(an))+D*.25);float sp=(120.+640.*r.w*r.w)*(late>0.?.35:1.);float kd=3.5+3.*r2.x;
  vec2 jk=(nt(vec2(id*.137,floor(age*22.)*.21+r.x)).rg-.5)*18.;pos=B+dv*(22.+late*70.*r2.x+sp*(1.-exp(-age*kd))/kd)+jk*k;vec2 vel=dv*sp*exp(-age*kd)+jk*8.;
  hw=(.7+1.3*r2.z)*(1.-k*.5);ax=vel*.02+normalize(vel+1e-3)*hw;col=vec4(ramp(.97-.6*k),(1.-k*k)*(.65+.35*sin(rt*60.+id))*1.3*fd);return;}
 {if(r2.w<.4)return;float tb=r.x*(TG-.14);float life=.16+.12*r.y;float age=t-tb;if(age<0.||age>life)return;float k=age/life;
  float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));float rad=(34.+50.*r.w)*pow(1.-k,1.5)+5.;pos=F+dv*rad;
  hw=.6+.8*r2.z;ax=dv*(5.+12.*(1.-k));col=vec4(ramp(.6+.35*k),sin(k*PI)*1.1);return;}
}
`;

const LANCE_COMMON = `
const float TG=.5,TB=.5,TH=.58,TO=1.45,TF=2.2,AMB=.4;
vec2 Nn,I;float g,fd,W,front,Lb,on,lng,pz,dose;
void setup(){Nn=vec2(-D.y,D.x);g=seg(t,0.,TG);fd=1.-smoothstep(TF,2.8,t);I=B-D*30.;Lb=distance(F,I);
 front=Lb*seg(t,TB,TH);on=step(TB,t)*(1.-seg(t,TO,TO+.12));W=on*(1.+.6*exp(-max(t-TB,0.)*9.));lng=max(t-TO,0.);dose=seg(t,TH,TO);
 // The channel swells in beats, two and a half a second: brightness pulses, never a full flash.
 pz=exp(-fract((t-TH)*2.5)*6.)*step(TH,t)*step(t,TO);}

const int E=3;
vec3 ramp(float x){x=max(x,0.);return vec3(.16*smoothstep(0.,.6,x)+1.5*pow(x,2.6),.12*x+1.5*pow(x,2.9),.6*smoothstep(0.,.42,x)+1.3*x);}
vec3 lcol(){return vec3(.42,.5,1.);}

void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){float fl=.86+.14*sin(rt*37.)*sin(rt*23.3);
 float hit=step(TH,t)*on;l1p=vec3(I,34.);l1c=lcol()*(3.*hit*fl*(1.+.3*pz)+.8*exp(-lng*2.6)*step(TO,t))*fd;
 l2p=vec3(F,24.);l2c=lcol()*(1.5*g*g*step(t,TB)+2.2*on*fl);}
`;

const LANCE_SCENE = `
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 float a=dot(q-F,D),c=dot(q-F,Nn);float along=smoothstep(0.,14.,a)*smoothstep(front+6.,front-10.,a);
 float ds=length(q-F-D*clamp(a,0.,front));gem+=lcol()*W*step(.5,front)*(exp(-ds*ds/900.)*2.2+exp(-ds*ds/7000.)*.6)*POOL;
 float cool=on>0.?1.:exp(-lng*2.6);float hot=0.;float ch=0.;
 // A crooked char line under the arc; its twigs creep further out the longer it holds.
 if(t>TB&&abs(c)<80.){vec2 b=bolt(vec2(a-8.,c),Lb-8.,8.,seed+3.,5.,1.);float tw=.25+1.1*sqrt(dose);
  float ln=max(smoothstep(1.2+1.2*dose,.4,b.x),.75*smoothstep(tw,tw-.9,b.y))*along;ch=ln;dMul(1.-exp(-min(b.x,b.y)/(3.+5.*dose))*.5*along*fd);hot=ln*(.7+.3*sin(rt*31.-a*.2));}
 // Round the target the burn spreads as a branching figure, white at its growing edge.
 if(t>TH){vec2 r=q-B;float d=length(r);float Rv=34.+100.*sqrt(dose);float v=burnFig(r,134.,seed)*smoothstep(Rv,Rv-22.,d);
  float edge=exp(-pow((d-Rv+14.)/12.,2.))*on;ch=max(ch,smoothstep(.06,.4,v));hot=max(hot,v*(.2+1.25*edge+.12*pz));
  dMul(1.-smoothstep(60.,14.,d+(nt(q*.006).g-.5)*50.)*seg(t,TH,TH+.5)*.55*fd);
  gem+=vec3(.7,.16,.05)*smoothstep(.55,.95,v)*exp(-lng*1.5)*step(TO,t)*.4*fd;}
 dMul(1.-ch*.94*fd);n=normalize(n+vec3((nt(q*.02).rg-.5)*ch*1.2,0.));
 gem+=mix(ramp(.7),vec3(1.5,1.5,2.1),sat(hot-.4)*on)*hot*cool*fd*step(TB,t);
}
void crawl(vec2 r,float d,float pw,float rate,float sd){float an=atan(r.y,r.x);
 for(int i=0;i<3;i++){float fi=float(i);float ph=rt*(rate+fi*1.7)+fi*.4;float id=floor(ph),lf=fract(ph);vec2 k=hash22(vec2(id,fi+3.+sd));
  float a0=k.x*TAU;float da=mod(an-a0+PI,TAU)-PI;float span=.3+.55*k.y;float x=(da+span)*(TR+6.);
  float Ls=2.*span*(TR+6.);vec2 b=bolt(vec2(x,d-TR-5.-(2.+6.*k.x)*sin(PI*sat(x/Ls))),Ls,10.,id+fi*2.3,2.,1.);g_em+=boltLight(b,.55,pw*(1.-lf*lf)*step(abs(da),span+.3));}}
void body0(vec2 p){
 vec2 q=p-F;float a=dot(q,D),c=dot(q,Nn);float rq=length(q);
 // Charge: arcs crawl in to a knot at the hand.
 if(t<TB+.1){float rel=seg(t,TB,TB+.1);float pw=g*(1.-rel);smoke(vec3(.006,.008,.02),exp(-rq*rq/(1500.*g+1.))*pw*.55);
  for(int i=0;i<4;i++){float fi=float(i);float ph=rt*(7.+fi)+fi*.37;float id=floor(ph),lf=fract(ph);vec2 k=hash22(vec2(id,fi+seed));
   float an=k.x*TAU;float L=(20.+46.*k.y)*g;vec2 dv=vec2(cos(an),sin(an));vec2 o=q-dv*L;vec2 ql=vec2(-dot(o,dv),dot(o,vec2(-dv.y,dv.x)));
   vec2 b=bolt(ql,L,5.+4.*k.y,id+fi*3.1,2.,1.);g_em+=boltLight(b,.5,pw*(1.-lf*lf)*(.5+.5*g));}
  float R=2.+6.*g*g;float n=nt(rot(rt*5.)*q*.03).r;g_em+=ramp(.8)*exp(-rq/(R*1.2+3.*n))*pw*1.3;g_em=mix(g_em,vec3(2.2,2.2,2.9),smoothstep(R,R*.4,rq)*pw);}
 if(W>.01){float m=step(-4.,a)*smoothstep(front+2.,front-6.,a);
  // Burnt air along the line, dark, for the arc to stand against.
  float n3=nt(vec2(a*.0016-rt*1.7,.4)).g,n2=nt(vec2(a*.005-rt*5.,c*.024+.3)).g;
  float ss=smoothstep(.25,.8,(1.-abs(c+(n3-.5)*22.)/(22.+8.*n3))*(.4+1.2*n3)+(n2-.5)*.5)*m*on;smoke(vec3(.01,.012,.028)*(.5+n2),ss*.6);
  // The channel: struck ten times a second along a new path, the last path left as a ghost. It is thickest on the beat.
  float ph=rt*10.;float id=floor(ph),lf=fract(ph);vec2 qb=vec2(a,c);float amp=11.+5.*hash12(vec2(id,2.));
  vec2 b=bolt(qb,Lb,amp,id+seed,4.,1.);g_em+=boltLight(b,(1.5+1.1*pz)*W,(1.-.3*lf)*m*on);
  vec2 b0=bolt(qb,Lb,11.+5.*hash12(vec2(id-1.,2.)),id-1.+seed,4.,1.);g_em+=boltGhost(b0,(1.-lf)*.9*m*on);
  // A thinner arc wanders wide of it at its own pace.
  float ph2=rt*6.3+.5;float id2=floor(ph2),lf2=fract(ph2);vec2 b2=bolt(qb,Lb,24.,id2*1.3+seed+50.,2.,1.);g_em+=boltLight(b2,.45*W,(1.-lf2)*m*on*.8);
  g_em+=ramp(.5)*exp(-c*c/70.)*m*on*.22;
  g_em+=ramp(.9)*exp(-rq*rq/(70.*W+1.))*W*1.1;
 }
 if(t>TH){vec2 r=p-I;float d=length(r);vec2 rb=p-B;float db=length(rb);
  // Where it lands: a hard knot of light, arcs crawling round the target, and forks that jump off it into the floor.
  float n=nt(r/(d+1e-3)*.5+rt*.7).r;g_em+=ramp(.7)*exp(-d/(5.+16.*n*n))*on*(1.+.5*pz);g_em=mix(g_em,vec3(2.3,2.3,3.),smoothstep(5.+6.*n,2.,d)*on);
  float res=exp(-lng*4.)*step(TO,t)*smoothstep(.75,.3,lng);if(db<TR+30.)crawl(rb,db,on+res,5.,seed);
  for(int i=0;i<3;i++){float fi=float(i);float phg=rt*(4.3+1.9*fi)+fi*.61;float gi=floor(phg),gl=fract(phg);vec3 k=fract(sin(vec3(gi*12.99+fi,gi*78.23+fi*1.3,gi*37.72+seed))*43758.5453);
   float an=atan(-D.y,-D.x)+(k.x-.5)*4.4;float Lg=46.+70.*k.y*k.y;vec2 dv=vec2(cos(an),sin(an));vec2 ql=vec2(dot(r,dv),dot(r,vec2(-dv.y,dv.x)));
   vec2 bg=bolt(ql,Lg,7.+.08*Lg,gi+fi*5.,3.,0.);float u=sat(ql.x/Lg);bg.x+=u*u*1.2;g_em+=boltLight(bg,.9*(1.-.5*u),(1.-gl*gl)*(on+res*.7));}
 }
 // After it stops, the line smokes thinly and the smoke is eaten away.
 if(t>TO){float sa=step(4.,a)*step(a,Lb);vec2 dq=vec2(a*.004,c*.012-lng*.12);float s1=nt(dq).r,s2=nt(dq*2.2+.3).g;
  float sm=smoothstep(.3+lng*.4,.8+lng*.4,(1.-abs(c+(s2-.5)*20.)/(10.+20.*lng))*(.5+1.1*s1)+(s2-.5)*.4)*sa*exp(-lng*1.8)*smoothstep(0.,.15,lng);
  smoke(vec3(.012,.014,.022)*(.6+.8*s2),sm*.62*fd);}
}
void body(vec2 p){body0(p);g_em=grimL(g_em);}
`;

const LANCE_PART = `
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);vec3 l1p,l1c,l2p,l2c;lights(l1p,l1c,l2p,l2c);
 if(id<18.){kind=1.;float tb=id<8.?TO+r.x*.2:TH+.1+r.x*(TO-TH);float life=.8+.7*r.y;float age=t-tb;if(age<0.||age>life)return;float k=age/life;
  vec2 o,v;if(id<8.){o=F+D*Lb*(.08+.9*(id+r.z)/8.)+Nn*(r.w-.5)*8.;v=Nn*(r.w-.5)*26.+vec2(-6.,-14.);}else{float an=r.z*TAU;vec2 dv=normalize(vec2(cos(an),sin(an))-D*.5);o=I+dv*14.;v=dv*(40.+100.*r.w);}
  pos=o+v*(1.-exp(-age*2.5))/2.5;float sz=(6.+7.*r2.x)*(1.+1.8*(1.-exp(-age*2.)));ax=vec2(sz,0.);hw=sz;
  float a=smoothstep(0.,.2,k)*(1.-smoothstep(.35,1.,k))*.22*fd;vec2 ld=l1p.xy-pos;float att=1./(1.+dot(ld,ld)/5000.);
  col=vec4(vec3(.012,.014,.02),a);prm=vec4(r.x*6.28+age*(r.y-.5)*1.6,normalize(ld+1e-4),min(dot(l1c,vec3(.33))*att*.1,.2));return;}
 kind=0.;
 if(id<200.){ // sparks spat off the channel, quick and jinking
  float tb=mix(TB+.04,TO+.08,r.x);float age=t-tb;float life=.08+.3*r.y*r.y;if(age<0.||age>life)return;float k=age/life;
  vec2 o=F+D*Lb*r.z+Nn*(r.w-.5)*14.;vec2 v=D*(40.+120.*r2.x)+Nn*(r2.y-.5)*520.;float kd=5.;
  vec2 jk=(nt(vec2(id*.137,floor(age*26.)*.21+r.x)).rg-.5)*14.;pos=o+v*(1.-exp(-age*kd))/kd+jk*k;vec2 vel=v*exp(-age*kd)+jk*8.;
  hw=(.6+1.*r2.z)*(1.-k*.5);ax=vel*.02+normalize(vel+1e-3)*hw;col=vec4(ramp(.95-.5*k),(1.-k)*(.7+.3*sin(rt*70.+id))*1.25);return;}
 if(id<480.){ // sprayed off the target for as long as the arc holds
  float tb=mix(TH,TO+.05,r.x*r.x*.4+r.x*.6);float age=t-tb;float life=.1+.6*r.y*r.y;if(age<0.||age>life)return;float k=age/life;
  float an=(r.z-.5)*4.8;vec2 dv=rot(an)*(-D);float sp=140.+560.*r.w*r.w;float kd=3.5+3.*r2.x;
  vec2 jk=(nt(vec2(id*.137,floor(age*22.)*.21+r.x)).rg-.5)*18.;pos=I+dv*(10.+sp*(1.-exp(-age*kd))/kd)+jk*k;vec2 vel=dv*sp*exp(-age*kd)+jk*8.;
  hw=(.7+1.3*r2.z)*(1.-k*.5);ax=vel*.02+normalize(vel+1e-3)*hw;col=vec4(ramp(.97-.6*k),(1.-k*k)*(.65+.35*sin(rt*60.+id))*1.25*fd);return;}
 {if(r2.w<.4)return;float tb=r.x*(TB-.14);float life=.16+.12*r.y;float age=t-tb;if(age<0.||age>life)return;float k=age/life;
  float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));float rad=(36.+56.*r.w)*pow(1.-k,1.5)+5.;pos=F+dv*rad;
  hw=.6+.8*r2.z;ax=dv*(5.+12.*(1.-k));col=vec4(ramp(.6+.35*k),sin(k*PI)*1.1);return;}
}
`;

/**
 * Each program's pieces. The scene is spliced after the shared grim mood
 * (and the comet's after the blows' ring of dust, dust).
 * @param {string} dust  the blows' dustRing library
 */
export function lightningPieces(dust) {
  return {
    'comet-lightning': { common: PICS + COMET_COMMON, scene: BOLT_LIB + BURN_LIB + dust + COMET_SCENE, part: COMET_PART, count: 430, textures: LIGHTNING_TEXTURES },
    'lance-lightning': { common: PICS + LANCE_COMMON, scene: BOLT_LIB + BURN_LIB + LANCE_SCENE, part: LANCE_PART, count: 560, textures: LIGHTNING_TEXTURES },
  };
}
