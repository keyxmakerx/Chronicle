import * as THREE from 'three';
import {buildLimbs,limbCurve,limbs,mawBeat} from './dice-maw-tentacles.js';
import {buildTeeth,drawTeeth} from './dice-maw-teeth.js';

const TAU=Math.PI*2;

export const mawTiming={pullStart:1.05,pullEnd:1.49,returnStart:3.25,returnEnd:3.70,end:3.74};
export const mawFire='#db642d';

export function mawPhase(t,still=false) {
  if(still)return {seal:.45,tear:0,draw:0,dark:.47,flame:.91};
  const {pullStart,pullEnd,returnStart,returnEnd}=mawTiming;
  return {
    seal:mawBeat(t,.018,.38)*(1-mawBeat(t,1.35,1.63)),
    tear:mawBeat(t,.16,.61)*(1-mawBeat(t,1.39,1.63)),
    draw:mawBeat(t,pullStart,pullEnd),
    dark:mawBeat(t,.025,.45)*(1-mawBeat(t,returnStart,returnEnd)),
    flame:mawBeat(t,1.59,1.76)*(1-mawBeat(t,3.02,3.23)),
  };
}

function opening() {
  const uniforms={time:{value:0},seal:{value:0},tear:{value:0},draw:{value:0}};
  const material=new THREE.ShaderMaterial({
    uniforms,transparent:true,depthWrite:false,toneMapped:false,
    polygonOffset:true,polygonOffsetFactor:-2,
    vertexShader:`
      varying vec2 place;
      varying vec3 world;
      void main(){
        place=uv*2.-1.;
        world=(modelMatrix*vec4(position,1.)).xyz;
        gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.);
      }
    `,
    fragmentShader:`
      varying vec2 place;
      varying vec3 world;
      uniform float time;
      uniform float seal;
      uniform float tear;
      uniform float draw;
      float ridge(float offset,float width){
        return 1.-smoothstep(width*.31,width,abs(offset));
      }
      float dust(vec2 spot){
        return fract(sin(dot(spot,vec2(127.1,311.7)))*43758.5453);
      }
      void main(){
        if(abs(world.x)>4.88 || abs(world.z)>2.48)discard;
        vec2 p=place*vec2(1.07,1.01);
        float r=length(p);
        float a=atan(p.y,p.x);
        float rough=.017*sin(a*19.+.5)+.024*sin(a*7.+time*2.4)+.009*cos(a*36.-.7);
        float aperture=(.016+.57*tear)*(.97+.12*cos(a*2.+.38));
        float d=r+rough-aperture;
        float outerFlake=.7+.3*dust(floor(p*230.));
        float ruptured=1.-smoothstep(-.006,.012,d);
        float rim=ridge(d,.020)*(.58+.42*cos(a*17.-time*8.))*tear;
        float felt=1.-smoothstep(.15,.96,r);
        float tracks=ridge(r-.82,.012)*smoothstep(-.63,-.31,cos(a*3.+.21))*.63
                   +ridge(r-.70,.008)*smoothstep(-.91,-.74,sin(a*6.1-1.1))*.58;
        float wedge=abs(fract((a+3.14159265)*1.750704)-.50);
        float glyphOffset=r-.76;
        float glyph=1.-smoothstep(.014,.044,abs(wedge-.105+glyphOffset*.71));
        glyph*=1.-smoothstep(.031,.053,abs(glyphOffset));
        float slash=ridge(wedge-.079-.08*cos(r*32.),.021)*smoothstep(.47,.59,r)*(1.-smoothstep(.66,.70,r));
        float cracks=ridge(wedge+.05*sin(r*46.+a*8.)-.105,.023)*smoothstep(.45,.56,r)*(1.-smoothstep(.77,.90,r));
        float ink=(tracks*.84+glyph*.59+slash*.29+cracks*.48*(.25+tear*.75))*outerFlake;
        float lamella=sin(r*86.3+a*4.+time*6.)*.5+.5;
        float fold=ridge(fract(r*.83+sin(a*11.+r*5.)*.18)-.16,.058);
        vec3 hole=vec3(.005,.002,.008)+vec3(.020,.006,.021)*lamella*fold*tear;
        vec3 carving=vec3(.48,.185,.117)*ink*(.26+.20*sin(time*9.+p.x*8.)+.34*tear);
        vec3 edge=vec3(.39,.119,.088)*rim*(.65+draw*.72);
        vec3 colour=mix(vec3(.010,.004,.011)+carving,hole,ruptured*.99)+edge;
        float opacity=seal*max(felt*.78,max(ruptured*.99,max(ink*.67,rim*.85)));
        gl_FragColor=vec4(colour,opacity);
        #include <colorspace_fragment>
      }
    `,
  });
  const mesh=new THREE.Mesh(new THREE.PlaneGeometry(4.35,4.04),material);
  mesh.rotation.x=-Math.PI/2;
  mesh.position.y=.012;
  mesh.renderOrder=1;
  return {mesh,uniforms};
}

function smoke() {
  const count=38;
  const positions=new THREE.BufferAttribute(new Float32Array(count*3),3);
  const wisps=new THREE.BufferAttribute(new Float32Array(count*2),2);
  const geometry=new THREE.BufferGeometry();
  geometry.setAttribute('position',positions);
  geometry.setAttribute('wisp',wisps);
  const material=new THREE.ShaderMaterial({
    uniforms:{tick:{value:0}},
    transparent:true,depthWrite:false,toneMapped:false,
    vertexShader:`
      attribute vec2 wisp;
      varying vec2 pulse;
      void main(){
        pulse=vec2(wisp.y,position.x);
        gl_PointSize=wisp.x;
        gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.);
      }
    `,
    fragmentShader:`
      varying vec2 pulse;
      uniform float tick;
      void main(){
        vec2 p=gl_PointCoord*2.-1.;
        float phase=tick*3.+pulse.y*10.;
        float swirl=.14*sin(p.x*10.+p.y*3.+phase)+.14*cos(p.y*7.-p.x*5.-phase);
        float fringe=1.-smoothstep(.11,1.,length(p)+swirl*.39);
        vec3 colour=mix(vec3(.014,.010,.021),vec3(.061,.035,.067),fringe*.74);
        gl_FragColor=vec4(colour,pulse.x*pow(fringe,1.8));
        #include <colorspace_fragment>
      }
    `,
  });
  const field=new THREE.Points(geometry,material);
  field.frustumCulled=false;
  field.renderOrder=4;
  return {field,step(t,state){
    field.visible=state.tear>.01;
    if(!field.visible)return;
    material.uniforms.tick.value=t;
    for(let i=0;i<count;i++){
      const seed=(i*57%73)/73;
      const strand=(t*(.73+seed*.31)+i*.311)%1;
      const angle=i*2.39996+strand*(.91+seed*.73)+t*.59;
      const orbit=(.52+strand*.89)*(1-.53*state.draw);
      positions.setXYZ(i,Math.cos(angle)*orbit,.036+strand**2*(.47+seed*.74)*state.tear,Math.sin(angle)*orbit*.88);
      wisps.setXY(i,17+strand*47+seed*26,state.tear*Math.sin(strand*Math.PI)*(.27+seed*.26));
    }
    positions.needsUpdate=true;
    wisps.needsUpdate=true;
  }};
}

export function buildMaw(group) {
  const tear=opening();
  const haze=smoke();
  const bend=buildLimbs(group);
  const bite=buildTeeth(group);
  const pitLight=new THREE.PointLight('#a57298',0,3.65,2);
  pitLight.position.set(-.65,.48,-.25);
  const sideLight=new THREE.PointLight('#c78780',0,3.50,2);
  sideLight.position.set(1.1,1.67,.75);
  group.add(tear.mesh,haze.field,pitLight,sideLight);
  return state=>{
    const {t,seal,tear:aperture,draw,still}=state;
    tear.mesh.visible=seal>.006;
    tear.uniforms.time.value=t;
    tear.uniforms.seal.value=seal;
    tear.uniforms.tear.value=aperture;
    tear.uniforms.draw.value=draw;
    haze.step(t,state);
    bend(still ? 0 : t,draw);
    bite(state);
    const tremor=1+Math.sin(t*31+Math.sin(t*13))*.12;
    pitLight.intensity=aperture*(4.0+3.3*draw)*tremor;
    sideLight.intensity=aperture*4.7*(1-draw*.63);
  };
}

function drawSeal(ctx,point,size,entry,state){
  const {x,z,t}=entry;
  if(state.seal<.01)return;
  const center=point({x,y:0,z});
  ctx.save();
  ctx.translate(...center);
  ctx.scale(1,.71);
  const radius=size*(.06+state.tear*1.17);
  const shade=ctx.createRadialGradient(0,0,radius*.42,0,0,size*2.05);
  shade.addColorStop(0,'#08040c');
  shade.addColorStop(.54,'#130d17c9');
  shade.addColorStop(1,'#130d1700');
  ctx.globalAlpha=state.seal;
  ctx.fillStyle=shade;
  ctx.fillRect(-size*2.1,-size*2.1,size*4.2,size*4.2);
  ctx.fillStyle='#070309';
  ctx.strokeStyle='#653933';
  ctx.lineWidth=Math.max(.65,size*.019);
  ctx.beginPath();
  for(let i=0;i<=82;i++){
    const a=TAU*i/82;
    const r=radius*(.94+.07*Math.sin(a*7+t*3)+.04*Math.sin(a*19));
    if(i===0)ctx.moveTo(Math.cos(a)*r,Math.sin(a)*r);
    else ctx.lineTo(Math.cos(a)*r,Math.sin(a)*r);
  }
  ctx.closePath();
  ctx.fill();
  ctx.stroke();
  ctx.strokeStyle='#986459';
  ctx.globalAlpha=state.seal*.61;
  ctx.setLineDash([size*.48,size*.14,size*.21,size*.25]);
  ctx.beginPath();
  ctx.arc(0,0,size*1.67,0,TAU);
  ctx.stroke();
  ctx.setLineDash([]);
  for(let i=0;i<11;i++){
    ctx.save();
    ctx.rotate(TAU*i/11);
    ctx.beginPath();
    ctx.moveTo(-size*.065,-size*1.48);
    ctx.lineTo(size*.044,-size*1.54);
    ctx.lineTo(-size*.023,-size*1.64);
    ctx.stroke();
    ctx.restore();
  }
  ctx.restore();
}

function drawLimbs(ctx,point,size,entry,state,foreground) {
  const {x,z,t,still}=entry;
  if(still || state.tear<.02)return;
  ctx.save();
  ctx.lineCap='round';
  for(const limb of limbs){
    if((Math.sin(limb.angle)>.14)!==foreground)continue;
    const sight=mawBeat(t,.2+limb.delay,.47+limb.delay)*(1-mawBeat(state.draw,.61,1));
    if(sight<.025)continue;
    const curve=limbCurve(limb,t,state.draw);
    for(let i=1;i<=38;i++){
      const u=i/38;
      const p=curve.getPoint((i-1)/38);
      const q=curve.getPoint(u);
      if(p.y<0 || q.y<0)continue;
      const a=point({x:x+p.x,y:p.y,z:z+p.z});
      const b=point({x:x+q.x,y:q.y,z:z+q.z});
      const width=size*(1-u)**.78*limb.thick*2*sight+.77;
      const light=1.15+Math.sin(u*23+limb.angle)*.12;
      ctx.lineWidth=width+1.7;
      ctx.strokeStyle='#09050d';
      ctx.beginPath();
      ctx.moveTo(...a);
      ctx.lineTo(...b);
      ctx.stroke();
      ctx.strokeStyle=`rgb(${30*light} ${19*light} ${29*light})`;
      ctx.lineWidth=width;
      ctx.stroke();
      ctx.strokeStyle='#9f768799';
      ctx.lineWidth=Math.max(.55,width*.16);
      ctx.beginPath();
      ctx.moveTo(a[0]-width*.14,a[1]-width*.2);
      ctx.lineTo(b[0]-width*.14,b[1]-width*.2);
      ctx.stroke();
    }
  }
  ctx.restore();
}

export function drawMawBelow(ctx,point,size,entry) {
  const state=mawPhase(entry.t,entry.still);
  drawSeal(ctx,point,size,entry,state);
  drawTeeth(ctx,point,entry,state,false);
  drawLimbs(ctx,point,size,entry,state,false);
}

export function drawMawAbove(ctx,point,size,entry) {
  const state=mawPhase(entry.t,entry.still);
  drawLimbs(ctx,point,size,entry,state,true);
  drawTeeth(ctx,point,entry,state,true);
}
