import * as THREE from 'three';
import {numeral} from './dice-finishes.js';

const TAU = Math.PI * 2;

function projectionGeometry(vertices, faces) {
  const position = [];
  const marks = [];
  for (const face of faces) {
    face.forEach((index, corner) => {
      position.push(...vertices[index].toArray());
      marks.push(corner === 0 ? 1 : 0, corner === 1 ? 1 : 0, corner === 2 ? 1 : 0);
    });
  }
  const geometry = new THREE.BufferGeometry();
  geometry.setAttribute('position', new THREE.Float32BufferAttribute(position, 3));
  geometry.setAttribute('corner', new THREE.Float32BufferAttribute(marks, 3));
  return geometry;
}

function projectedBody(geometry) {
  const uniforms = {seconds: {value: 0}, roll: {value: 0}};
  const material = new THREE.ShaderMaterial({
    uniforms,
    transparent: true,
    depthWrite: false,
    side: THREE.DoubleSide,
    toneMapped: false,
    vertexShader: `
      attribute vec3 corner;
      uniform float seconds;
      uniform float roll;
      varying vec3 local;
      varying vec3 tri;
      varying vec3 eye;
      void main() {
        local = position;
        tri = corner;
        vec3 point = position;
        point.x += sin(point.y * 34. + seconds * 21.) * roll * .012;
        vec4 inView = modelViewMatrix * vec4(point,1.);
        eye = -inView.xyz;
        gl_Position = projectionMatrix * inView;
      }
    `,
    fragmentShader: `
      uniform float seconds;
      uniform float roll;
      varying vec3 local;
      varying vec3 tri;
      varying vec3 eye;

      void main() {
        float edge = min(tri.x,min(tri.y,tri.z));
        float outline = 1.0 - smoothstep(.008,.032,edge);
        float trace = 1.0 - smoothstep(.005,.013,abs(edge-.075));
        float brush = (sin(local.y * 64.0 - seconds * (7.0 + roll * 15.0))+1.0)*.5;
        float scan = pow(brush, 7.);
        float light = .5+.5*cos(local.x*3.9-local.y*4.2+local.z*3.0+seconds*2.8);
        float prong = max(max(min(tri.x,tri.y),min(tri.y,tri.z)),min(tri.z,tri.x));
        float ring = 1.0-smoothstep(.013,.026,abs(prong-.072));
        vec3 indigo = vec3(.075,.041,.285);
        vec3 violet = vec3(.45,.09,.88);
        vec3 cyan = vec3(.37,.94,1.);
        vec3 lume = mix(violet,cyan,light);
        vec3 colour = mix(indigo,lume,.22+scan*.31+trace*.15);
        colour += lume * (outline*.87+trace*.23+ring*.11);
        float alpha = .42+scan*.18+outline*.46+trace*.17;
        if (!gl_FrontFacing) alpha *= .39;
        gl_FragColor = vec4(colour,clamp(alpha,0.,1.));
        #include <colorspace_fragment>
      }
    `,
  });
  const mesh = new THREE.Mesh(geometry,material);
  mesh.renderOrder = 2;
  return {mesh,uniforms};
}

function lattice(vertices,faces) {
  const unique = new Set();
  const points = [];
  for (const face of faces) {
    for (let i=0;i<3;i++) {
      const a=face[i],b=face[(i+1)%3];
      const key=Math.min(a,b)+'-'+Math.max(a,b);
      if (unique.has(key)) continue;
      unique.add(key);
      points.push(...vertices[a].toArray(),...vertices[b].toArray());
    }
  }
  const geometry=new THREE.BufferGeometry();
  geometry.setAttribute('position',new THREE.Float32BufferAttribute(points,3));
  return geometry;
}

function orbitLines() {
  const positions=[];
  for (let j=0;j<3;j++) {
    const tilt=j*TAU/3;
    for (let i=0;i<48;i++) {
      if ((i+j)%6===0) continue;
      for (const angle of [i*TAU/48,(i+.77)*TAU/48]) {
        positions.push(.405*Math.cos(angle),.405*Math.sin(angle)*Math.cos(tilt),.405*Math.sin(angle)*Math.sin(tilt));
      }
    }
  }
  const geometry=new THREE.BufferGeometry();
  geometry.setAttribute('position',new THREE.Float32BufferAttribute(positions,3));
  return geometry;
}

function sparks() {
  const count=25;
  const positions=new Float32Array(count*3);
  const gains=new Float32Array(count);
  const geometry=new THREE.BufferGeometry();
  geometry.setAttribute('position',new THREE.BufferAttribute(positions,3));
  geometry.setAttribute('gain',new THREE.BufferAttribute(gains,1));
  const material=new THREE.ShaderMaterial({
    transparent:true,depthWrite:false,blending:THREE.AdditiveBlending,
    vertexShader:`
      attribute float gain;
      varying float amount;
      void main(){
        gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.);
        gl_PointSize=3.+gain*7.;
        amount=gain;
      }`,
    fragmentShader:`
      varying float amount;
      void main(){
        float bloom=max(0.,1.-length(gl_PointCoord-vec2(.5))*2.);
        gl_FragColor=vec4(.34,.67,1.,bloom*bloom*amount);
      }`,
  });
  const points=new THREE.Points(geometry,material);
  points.frustumCulled=false;
  points.renderOrder=3;
  return {
    points,
    update(t,rolling) {
      for (let j=0;j<count;j++) {
        const a=j*2.39996323+t*(rolling ? 1.68 : .33);
        const wave=(j*.267+t*(rolling ? 1.79 : .47))%1;
        const r=.29+wave*(rolling ? .49 : .27);
        positions[j*3]=r*Math.cos(a);
        positions[j*3+1]=.61*Math.sin(j*3.78+t*.85);
        positions[j*3+2]=r*Math.sin(a);
        gains[j]=(1-wave)*(.42+.51*Math.sin((j+1)*1.77)**2);
      }
      geometry.attributes.position.needsUpdate=true;
      geometry.attributes.gain.needsUpdate=true;
    },
  };
}

export function createSpecter(mesh,{vertices,faces,normals,numbers}) {
  const body=projectedBody(projectionGeometry(vertices,faces));
  mesh.add(body.mesh);
  const cage=new THREE.LineSegments(lattice(vertices,faces),new THREE.LineBasicMaterial({
    color:'#a1f6ff',transparent:true,opacity:.63,blending:THREE.AdditiveBlending,depthWrite:false,toneMapped:false,
  }));
  cage.renderOrder=3;
  mesh.add(cage);
  const orbits=new THREE.LineSegments(orbitLines(),new THREE.LineBasicMaterial({
    color:'#af69ff',transparent:true,opacity:.87,blending:THREE.AdditiveBlending,depthWrite:false,toneMapped:false,
  }));
  mesh.add(orbits);
  const core=new THREE.Mesh(new THREE.IcosahedronGeometry(.22,1),new THREE.MeshBasicMaterial({
    color:'#9b7cfe',transparent:true,opacity:.66,wireframe:true,depthWrite:false,blending:THREE.AdditiveBlending,toneMapped:false,
  }));
  const dust=sparks();
  mesh.add(core,dust.points);
  for (let i=0;i<faces.length;i++) {
    const face=faces[i];
    const center=face.reduce((sum,index)=>sum.add(vertices[index]),new THREE.Vector3()).multiplyScalar(1/3);
    const digit=numeral(numbers[i],{ink:'#e5ffff',trim:'#95f7ff',glass:true,motif:'projection'});
    digit.position.copy(center).addScaledVector(normals[i],.009);
    digit.quaternion.setFromUnitVectors(new THREE.Vector3(0,0,1),normals[i]);
    digit.renderOrder=4;
    mesh.add(digit);
  }
  return {
    step(seconds,rolling) {
      body.uniforms.seconds.value=seconds;
      body.uniforms.roll.value=rolling ? 1 : 0;
      core.rotation.set(seconds*.73,-seconds*.81,.4);
      const scale=.92+.11*Math.sin(seconds*2.4);
      core.scale.setScalar(scale);
      orbits.rotation.set(.61+seconds*.29,seconds*.43,-seconds*.36);
      cage.material.opacity=.53+.11*Math.sin(seconds*5);
      dust.update(seconds,rolling);
    },
  };
}
