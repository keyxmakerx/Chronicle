import * as THREE from 'three';
import {mawBeat} from './dice-maw-tentacles.js';

// Angle, height, inward reach, width and lateral lean for each tooth.
const fangs=[
  [.08,.40,.39,.105,.14],[.37,.23,.28,.087,-.10],[.64,.32,.35,.087,-.13],
  [.94,.51,.42,.137,.035],[1.24,.28,.34,.102,-.05],[1.51,.42,.44,.112,.07],
  [1.77,.23,.29,.088,-.041],[2.02,.46,.41,.127,.095],[2.31,.34,.38,.098,-.07],
  [2.66,.26,.35,.094,.086],[2.93,.52,.44,.142,-.026],[3.23,.33,.42,.101,-.071],
  [3.54,.53,.39,.123,.044],[3.82,.30,.29,.094,.032],[4.12,.49,.44,.120,-.055],
  [4.41,.32,.37,.102,.092],[4.69,.55,.42,.130,-.096],[4.98,.37,.31,.095,.05],
  [5.30,.47,.40,.118,-.07],[5.60,.29,.36,.087,-.065],[5.83,.40,.39,.115,.070],
  [6.05,.25,.34,.087,-.035],
];

function fangGeometry() {
  const sides=10;
  const rings=11;
  const points=[];
  const shades=[];
  const indices=[];
  const root=new THREE.Color('#42252e');
  const enamel=new THREE.Color('#cbb592');
  const highlight=new THREE.Color('#e0d3b7');
  const color=new THREE.Color();
  const {smoothstep}=THREE.MathUtils;
  for(let i=0;i<=rings;i++){
    const u=i/rings;
    for(let j=0;j<sides;j++){
      const a=j/sides*Math.PI*2;
      const rib=1+.065*Math.cos(a*3+u*3.2)+.035*Math.sin(a*5-u*6.4);
      const radius=(.017+Math.pow(1-u,.90)*(.82+Math.sin(u*Math.PI)*.37))*rib;
      points.push(Math.cos(a)*radius-.63*u*u,u,Math.sin(a)*radius*.68-.49*u*u);
      color.copy(root).lerp(enamel,smoothstep(u,.04,.53)).lerp(highlight,smoothstep(u,.42,.89)*.78);
      color.multiplyScalar(.91+.11*Math.cos(a-.26)+.045*Math.sin(u*62+a*4.2));
      shades.push(color.r,color.g,color.b);
      const index=i*sides+j;
      const next=i*sides+(j+1)%sides;
      if(i<rings) indices.push(index,index+sides,next,next,index+sides,next+sides);
    }
  }
  const geometry=new THREE.BufferGeometry();
  geometry.setAttribute('position',new THREE.Float32BufferAttribute(points,3));
  geometry.setAttribute('color',new THREE.Float32BufferAttribute(shades,3));
  geometry.setIndex(indices);
  geometry.computeVertexNormals();
  return geometry;
}

function fangPose([angle,height,reach,width,lean],state) {
  const {tear,t,draw}=state;
  const yaw=angle+(1-draw)*.022*Math.sin(t*8+angle*2.4);
  const gate=mawBeat(tear,.31,.81)*(1-mawBeat(t,1.45,1.60));
  const radial=(1.17+.13*Math.cos(angle*2+.38)+.033*Math.sin(angle*15))*
    (.70+.30*tear)*(1-.23*draw);
  const inward=(reach+.125*draw)*gate;
  const tip=height*gate*(1-.57*draw);
  const x=Math.cos(yaw);
  const z=Math.sin(yaw);
  return {
    x:x*radial, y:.021-.052*(1-gate), z:z*radial,
    dx:-x*inward-z*lean*gate, dy:tip, dz:-z*inward+x*lean*gate,
    width:width*(.66+gate*.34),
  };
}

export function buildTeeth(group) {
  const enamel=new THREE.MeshPhysicalMaterial({
    vertexColors:true,roughness:.56,clearcoat:.16,clearcoatRoughness:.34,
  });
  const tissue=new THREE.MeshStandardMaterial({color:'#2e1821',roughness:.56});
  const teeth=new THREE.InstancedMesh(fangGeometry(),enamel,fangs.length);
  teeth.name='Maw fangs';
  teeth.castShadow=true;
  teeth.receiveShadow=true;
  const sockets=new THREE.InstancedMesh(new THREE.SphereGeometry(1,12,6),tissue,fangs.length);
  sockets.name='Maw tooth sockets';
  for(const mesh of [teeth,sockets]){
    mesh.frustumCulled=false;
    mesh.visible=false;
    group.add(mesh);
  }
  const dummy=new THREE.Object3D();
  const axis=new THREE.Vector3(0,1,0);
  const tip=new THREE.Vector3();
  return state=>{
    teeth.visible=sockets.visible=state.tear>.34&&!state.still&&state.t<1.60;
    if(!teeth.visible)return;
    for(const [i,fang] of fangs.entries()){
      const pose=fangPose(fang,state);
      const {x,y,z,dx,dy,dz,width}=pose;
      tip.set(dx,dy,dz);
      const length=tip.length();
      dummy.position.set(x,y,z);
      dummy.quaternion.setFromUnitVectors(axis,tip.normalize());
      dummy.rotateY(fang[0]+.20*Math.sin(i*3.09));
      dummy.scale.set(width,length,width);
      dummy.updateMatrix();
      teeth.setMatrixAt(i,dummy.matrix);
      dummy.position.set(x,y-.036,z);
      dummy.rotation.set(0,Math.PI/2-fang[0],0);
      dummy.scale.set(width*1.56,.112+.028*Math.sin(i*4.8),width*.77);
      dummy.updateMatrix();
      sockets.setMatrixAt(i,dummy.matrix);
    }
    teeth.instanceMatrix.needsUpdate=true;
    sockets.instanceMatrix.needsUpdate=true;
  };
}

export function drawTeeth(ctx,point,entry,state,foreground) {
  if(state.tear<=.34 || entry.still || entry.t>=1.60) return;
  const phase={...state,t:entry.t};
  const project=(x,y,z)=>point({x:x+entry.x,y,z:z+entry.z});
  ctx.save();
  ctx.lineJoin='round';
  for(const fang of fangs){
    const [a]=fang;
    if((Math.sin(a)>=0)!==foreground)continue;
    const {x,y,z,dx,dy,dz,width}=fangPose(fang,phase);
    const left=project(x+Math.sin(a)*width,y,z-Math.cos(a)*width);
    const right=project(x-Math.sin(a)*width,y,z+Math.cos(a)*width);
    const tip=project(x+dx,y+dy,z+dz);
    const shoulder=project(x+dx*.32+Math.sin(a)*width*.77,y+dy*.41,z+dz*.32-Math.cos(a)*width*.77);
    const center=project(x,y,z);
    if(Math.hypot(center[0]-tip[0],center[1]-tip[1])<1)continue;
    const glaze=ctx.createLinearGradient(...center,...tip);
    glaze.addColorStop(0,'#472d35');
    glaze.addColorStop(.43,'#987c67');
    glaze.addColorStop(1,'#ddd0b3');
    ctx.beginPath();
    ctx.moveTo(...left);
    ctx.quadraticCurveTo(...shoulder,...tip);
    ctx.quadraticCurveTo(tip[0]*.57+right[0]*.43,(tip[1]+right[1])*.50,...right);
    ctx.closePath();
    ctx.lineWidth=.85;
    ctx.strokeStyle='#180e15';
    ctx.fillStyle=glaze;
    ctx.stroke();
    ctx.fill();
  }
  ctx.restore();
}
