import * as THREE from 'three';

export const limbs=[
  {angle:-2.54,reach:1.14,height:1.88,thick:.194,delay:.08,twist:1.25},
  {angle:-1.73,reach:1.08,height:2.23,thick:.244,delay:0,twist:1.61},
  {angle:-.73,reach:1.12,height:1.63,thick:.174,delay:.19,twist:-1.19},
  {angle:.10,reach:1.20,height:1.43,thick:.206,delay:.12,twist:-1.76},
  {angle:.92,reach:1.01,height:1.25,thick:.153,delay:.29,twist:1.42},
  {angle:1.77,reach:1.04,height:1.17,thick:.160,delay:.22,twist:-1.23},
  {angle:2.67,reach:1.27,height:1.71,thick:.218,delay:.045,twist:-1.52},
];

const TWO_PI=Math.PI*2;
const rings=32;
const sides=12;
const cupsPerLimb=14;
const clip=new THREE.Plane(new THREE.Vector3(0,1,0),-.008);
const depthOptions={clippingPlanes:[clip],clipShadows:true};
const mix=THREE.MathUtils.lerp;
export const mawBeat=(t,a,b)=>THREE.MathUtils.smoothstep(t,a,b);

export function limbCurve(limb,t,draw) {
  const {angle,reach,height,delay,twist}=limb;
  const rise=mawBeat(t,.19+delay,.72+delay*.63);
  const grip=mawBeat(t,.65+delay*.32,1.09+delay*.40);
  const dig=1-.72*draw;
  const recoil=.13*Math.sin(t*10.7+angle*3.9)*rise*(1-grip);
  const sink=draw*(height*.88+.27);
  const fixed=1-draw*.46;
  const pole=(radius,y,direction)=>new THREE.Vector3(
    Math.cos(direction)*radius*fixed,y,Math.sin(direction)*radius*fixed,
  );
  return new THREE.CatmullRomCurve3([
    pole(reach*.75,-.22,angle-.09),
    pole(reach*(1.10+rise*.05),height*.32*rise*dig-.035-draw*.18,angle+twist*.11*rise),
    pole(reach*(1.16-grip*.42),height*.79*rise-sink*.76,angle+twist*(.18+.24*grip)),
    pole(mix(reach*.71,reach*.49,grip),height*rise-sink,angle+twist*(.33+.46*grip)+recoil),
    pole(mix(reach*.53,.54,grip),height*(.79-.34*grip)*rise-sink*.78,angle+twist*(.62+.72*grip)+recoil),
    pole(mix(reach*.43,.40,grip),height*(.67-.22*grip)*rise-sink*.73,angle+twist*(.84+1.14*grip)+recoil*1.4),
  ],false,'catmullrom',.53);
}

function skinTexture() {
  const width=256;
  const height=128;
  const rgba=new Uint8Array(width*height*4);
  for(let y=0;y<height;y++){
    const v=y/height*TWO_PI;
    for(let x=0;x<width;x++){
      const u=x/width;
      const id=(y*width+x)*4;
      const belly=.5+.5*Math.cos(v);
      const striation=Math.sin(u*159+Math.cos(v*3)*1.9+Math.sin(u*44+v)*1.35);
      const crease=Math.pow(1-Math.abs(Math.sin(v*3+u*12+Math.sin(u*22)*.78)),7);
      const mottling=Math.sin(u*67+v*3)*Math.sin(u*31-v*5)*.62+Math.cos(u*127+v*7)*.38;
      const pore=(Math.sin(x*131.701+y*161.77)*43758.547)%1;
      const tone=40+belly*24+striation*5+mottling*10+pore*10-crease*13;
      rgba.set([tone+7,Math.max(0,tone-5),tone+1,255],id);
    }
  }
  const map=new THREE.DataTexture(rgba,width,height);
  map.colorSpace=THREE.SRGBColorSpace;
  map.wrapT=THREE.RepeatWrapping;
  map.magFilter=THREE.LinearFilter;
  map.minFilter=THREE.LinearMipmapLinearFilter;
  map.generateMipmaps=true;
  map.anisotropy=4;
  map.needsUpdate=true;
  return map;
}

function makeSkin(material) {
  const geometry=new THREE.BufferGeometry();
  const positions=new THREE.BufferAttribute(new Float32Array((rings+1)*(sides+1)*3),3);
  const uv=new THREE.BufferAttribute(new Float32Array((rings+1)*(sides+1)*2),2);
  const indices=[];
  for(let r=0;r<=rings;r++){
    for(let j=0;j<=sides;j++){
      const i=r*(sides+1)+j;
      uv.setXY(i,r/rings,j/sides);
      if(r<rings && j<sides)indices.push(i,i+1,i+sides+1,i+1,i+sides+2,i+sides+1);
    }
  }
  geometry.setIndex(indices);
  geometry.setAttribute('position',positions);
  geometry.setAttribute('uv',uv);
  const mesh=new THREE.Mesh(geometry,material);
  mesh.frustumCulled=false;
  mesh.castShadow=true;
  mesh.receiveShadow=true;
  mesh.visible=false;
  return {mesh,geometry,positions};
}

function radiusAt(thick,u) {
  return thick*Math.pow(1-u,.84)*(.89+.11*Math.cos(u*14))+.009;
}

function updateSkin(skin,limb,curve,weight) {
  const point=new THREE.Vector3();
  const tangent=new THREE.Vector3();
  const normal=new THREE.Vector3();
  const cross=new THREE.Vector3();
  const belly=new THREE.Vector3(-Math.cos(limb.angle),.28,-Math.sin(limb.angle));
  const centers=[];
  const inward=[];
  const binormal=[];
  for(let r=0;r<=rings;r++){
    const u=r/rings;
    curve.getPoint(u,point);
    curve.getTangent(u,tangent).normalize();
    normal.copy(belly).addScaledVector(tangent,-belly.dot(tangent)).normalize();
    cross.crossVectors(tangent,normal).normalize();
    if(r>0 && normal.dot(inward[r-1])<0){normal.negate();cross.negate();}
    centers.push(point.clone());
    inward.push(normal.clone());
    binormal.push(cross.clone());
    const radius=radiusAt(limb.thick,u)*weight;
    for(let j=0;j<=sides;j++){
      const a=j/sides*TWO_PI;
      const ellipse=radius*Math.cos(a)*.84;
      const tube=radius*Math.sin(a);
      const index=r*(sides+1)+j;
      skin.positions.setXYZ(index,point.x+normal.x*ellipse+cross.x*tube,
        point.y+normal.y*ellipse+cross.y*tube,point.z+normal.z*ellipse+cross.z*tube);
    }
  }
  skin.positions.needsUpdate=true;
  skin.geometry.computeVertexNormals();
  return {centers,inward,binormal};
}

export function buildLimbs(group) {
  const map=skinTexture();
  const material=new THREE.MeshPhysicalMaterial({
    map,bumpMap:map,bumpScale:.031,roughness:.42,clearcoat:.63,clearcoatRoughness:.24,
    color:'#bd9eac',side:THREE.DoubleSide,...depthOptions,
  });
  const skins=limbs.map(()=>makeSkin(material));
  group.add(...skins.map(skin=>skin.mesh));
  const lip=new THREE.MeshStandardMaterial({color:'#362129',roughness:.39,metalness:.05,...depthOptions});
  const pit=new THREE.MeshStandardMaterial({color:'#110c12',roughness:.77,...depthOptions});
  const rims=new THREE.InstancedMesh(new THREE.TorusGeometry(1,.30,6,12),lip,limbs.length*cupsPerLimb);
  const sockets=new THREE.InstancedMesh(new THREE.SphereGeometry(1,10,6),pit,limbs.length*cupsPerLimb);
  const dummy=new THREE.Object3D();
  const outward=new THREE.Vector3(0,0,1);
  for(const cups of [rims,sockets]){
    cups.frustumCulled=false;
    cups.visible=false;
    group.add(cups);
  }
  return (t,draw)=>{
    rims.visible=sockets.visible=false;
    for(const [i,limb] of limbs.entries()){
      const skin=skins[i];
      const weight=mawBeat(t,.18+limb.delay,.46+limb.delay)*(1-mawBeat(draw,.61,1));
      skin.mesh.visible=weight>.025;
      if(!skin.mesh.visible) continue;
      rims.visible=sockets.visible=true;
      const {centers,inward,binormal}=updateSkin(skin,limb,limbCurve(limb,t,draw),weight);
      for(let j=0;j<cupsPerLimb;j++){
        const r=6+Math.floor(j/2)*3;
        const u=r/rings;
        const center=centers[r];
        const normal=inward[r];
        const across=binormal[r];
        const thickness=radiusAt(limb.thick,u)*weight;
        const side=j%2===0 ? -.41 : .40;
        const s=thickness*(.43+(j%3)*.025);
        dummy.position.copy(center).addScaledVector(normal,thickness*.76).addScaledVector(across,side*thickness);
        dummy.quaternion.setFromUnitVectors(outward,normal.clone().addScaledVector(across,side).normalize());
        dummy.scale.set(s,s*1.12,s*.68);
        dummy.updateMatrix();
        const index=i*cupsPerLimb+j;
        rims.setMatrixAt(index,dummy.matrix);
        dummy.position.addScaledVector(normal,-s*.21);
        dummy.scale.set(s*.83,s*.92,s*.31);
        dummy.updateMatrix();
        sockets.setMatrixAt(index,dummy.matrix);
      }
    }
    // Degenerate instances for limbs still under the felt.
    dummy.scale.set(0,0,0);
    dummy.updateMatrix();
    for(const [i,skin] of skins.entries()){
      if(skin.mesh.visible)continue;
      for(let j=0;j<cupsPerLimb;j++){
        rims.setMatrixAt(i*cupsPerLimb+j,dummy.matrix);
        sockets.setMatrixAt(i*cupsPerLimb+j,dummy.matrix);
      }
    }
    rims.instanceMatrix.needsUpdate=true;
    sockets.instanceMatrix.needsUpdate=true;
  };
}
