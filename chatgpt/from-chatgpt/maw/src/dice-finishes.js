import * as THREE from 'three';

export const finishes = {
  orrery: {body:'#87573b', trim:'#d1ae72', ink:'#fff3cf', accent:'#478e8a', concept:'orrery'},
  tideware: {body:'#f2e4ce', trim:'#28517e', ink:'#122d58', concept:'tideware'},
  specter: {body:'#5038a0', trim:'#9af7ff', ink:'#e7ffff', concept:'specter'},
  witchglass: {
    body:'#754a8c', trim:'#be92cb', ink:'#fff3de', accent:'#ffb5f0',
    glass:'#bb88f0', core:'#e64ccf', roughness:.12,
  },
  palefire: {
    body:'#417f87', trim:'#b6dce0', ink:'#fff8e2', accent:'#bdfdf0',
    glass:'#86d7dc', core:'#65ffdd', roughness:.085,
  },
  basalt: {body:'#354a4d', trim:'#c3a46d', ink:'#f9efc8'},
  jade: {body:'#286b57', trim:'#b8c994', ink:'#eeffdb'},
  oxblood: {body:'#772e37', trim:'#d29276', ink:'#ffe3c3'},
  honey: {body:'#815321', trim:'#dec08b', ink:'#fff4cc'},
  starlapis: {
    body:'#2f3f9e', trim:'#deb671', ink:'#fff1c9', accent:'#87c4fa',
    mineral:'#11183f', motif:'constellation', metalness:.46, roughness:.25, clearcoat:1,
  },
  dawnopal: {
    body:'#a4a392', trim:'#8c645c', ink:'#311a2a', accent:'#88f0d9',
    mineral:'#77576c', motif:'opal', metalness:.31, roughness:.21, clearcoat:1, iridescence:.67,
  },
  garnetgilt: {
    body:'#76242d', trim:'#e1a665', ink:'#fff0c8', accent:'#f56a5d',
    mineral:'#34131e', motif:'vine', metalness:.58, roughness:.27, clearcoat:.85,
  },
};

function surfaceTexture(finish) {
  const canvas = document.createElement('canvas');
  const width = 384;
  canvas.width = canvas.height = width;
  const ctx = canvas.getContext('2d');
  const {body, mineral, accent, motif, trim} = finish;
  ctx.fillStyle = body;
  ctx.fillRect(0, 0, width, width);

  // Make each material deterministic so changing the finish never changes the throw.
  let state = 9137;
  const rand = () => ((state = (Math.imul(state, 1664525) + 1013904223) >>> 0) / 4294967296);
  if (motif) {
    const field = ctx.createLinearGradient(0, 0, width, width);
    field.addColorStop(0, mineral);
    field.addColorStop(.43, body);
    field.addColorStop(.77, mineral);
    field.addColorStop(1, body);
    ctx.fillStyle = field;
    ctx.fillRect(0, 0, width, width);
    for (let i = 0; i < 28; i++) {
      const x = rand() * width, y = rand() * width, r = 18 + rand() * 114;
      const swirl = ctx.createRadialGradient(x, y, 0, x, y, r);
      swirl.addColorStop(0, (motif === 'opal' && i % 3 === 0 ? '#f6b59e' : accent) + '44');
      swirl.addColorStop(.68, body + '15');
      swirl.addColorStop(1, body + '00');
      ctx.fillStyle = swirl;
      ctx.fillRect(x-r, y-r, 2*r, 2*r);
    }
    if (motif !== 'constellation') {
      for (let j = 0; j < 17; j++) {
        const x = rand() * width - 55, y = rand() * width;
        ctx.strokeStyle = (j % 3 === 0 ? trim : accent) + (motif === 'opal' ? '3b' : '30');
        ctx.lineWidth = j % 5 === 0 ? 2.7 : .64;
        ctx.beginPath();
        ctx.moveTo(x, y);
        ctx.bezierCurveTo(x+56, y-82, x+138, y+21, x+256, y-61);
        ctx.stroke();
      }
    }
  }
  for (let i = 0; i < (motif ? 6500 : 17500); i++) {
    const x = rand() * width, y = rand() * width, bright = rand();
    const spark = motif === 'constellation' && bright > .991;
    ctx.fillStyle = spark ? trim + 'b0' : bright > .49 ? '#ffffff18' : '#10131a27';
    ctx.fillRect(x, y, spark ? 1.7 : .9, spark ? 1.7 : 1.1);
  }
  const map = new THREE.CanvasTexture(canvas);
  map.colorSpace = THREE.SRGBColorSpace;
  return map;
}

export function dieMaterial(finish) {
  if (finish.glass) {
    return new THREE.MeshPhysicalMaterial({
      color:'#faf7ef', roughness:finish.roughness, transmission:.986, thickness:1.22,
      ior:1.50, metalness:0, clearcoat:1, clearcoatRoughness:.14,
      attenuationColor:finish.glass, attenuationDistance:.94, flatShading:true,
      envMapIntensity:1.06,
    });
  }
  const props = {
    color:'#e9e4d8', map:surfaceTexture(finish), roughness:finish.roughness ?? .34,
    metalness:finish.metalness ?? .31, flatShading:true,
  };
  if (!finish.motif) return new THREE.MeshStandardMaterial(props);
  return new THREE.MeshPhysicalMaterial({
    ...props, clearcoat:finish.clearcoat, clearcoatRoughness:.28,
    iridescence:finish.iridescence ?? 0, iridescenceIOR:1.48, iridescenceThicknessRange:[130,310],
    envMapIntensity:1.04,
  });
}

export function numeral(label, finish) {
  const canvas = document.createElement('canvas');
  canvas.width = canvas.height = 192;
  const ctx = canvas.getContext('2d');
  const {ink, trim, motif} = finish;
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  ctx.font = (motif ? '600 110px Georgia' : 'bold 115px Georgia');
  ctx.shadowColor = motif === 'opal' ? '#ffebb8' : '#0f0f0f';
  ctx.shadowBlur = finish.glass ? 9 : motif ? 5 : 3;
  ctx.shadowOffsetY = 3;
  ctx.fillStyle = ink;
  ctx.fillText(String(label), 96, 99);
  if (label === 6 || label === 9) {
    ctx.fillStyle = trim;
    ctx.fillRect(79, 151, 34, 4);
  }
  const map = new THREE.CanvasTexture(canvas);
  map.colorSpace = THREE.SRGBColorSpace;
  return new THREE.Mesh(new THREE.PlaneGeometry(.40, .40),
    new THREE.MeshBasicMaterial({map, transparent:true, depthWrite:false, polygonOffset:true, polygonOffsetFactor:-1}));
}

function line(a, b, thickness) {
  const tangent = b.clone().sub(a);
  const geometry = new THREE.CylinderGeometry(thickness, thickness, tangent.length(), 5);
  const rotation = new THREE.Quaternion().setFromUnitVectors(new THREE.Vector3(0, 1, 0), tangent.normalize());
  geometry.applyQuaternion(rotation);
  const center = a.clone().lerp(b, .5);
  return geometry.translate(center.x, center.y, center.z);
}

export function faceInlay(points, center, normal, finish, lines) {
  const precision = finish.glass ? .0045 : finish.motif ? .0067 : .0058;
  const outline = points.map(point => point.clone().lerp(center, .16).addScaledVector(normal, .005));
  for (let j = 0; j < 3; j++) {
    const a = outline[j], b = outline[(j+1)%3];
    lines.push(line(a, b, precision));
    if (!finish.motif) continue;
    const arm = (p, q, base, width) => lines.push(line(p.clone().lerp(q, base), p.clone().lerp(q, base + width), precision * .63));
    const insideA = a.clone().lerp(center, .094).addScaledVector(normal,.001);
    const insideB = b.clone().lerp(center, .094).addScaledVector(normal,.001);
    arm(insideA, insideB, .04, .24);
    arm(insideA, insideB, .71, .24);
    const anchor = a.clone().lerp(center, .13).addScaledVector(normal,.003);
    const curl = anchor.clone().lerp(center, .37);
    if (finish.motif === 'vine') {
      const rest = outline[(j+2)%3];
      const left = a.clone().lerp(b, .25).lerp(center,.15);
      const right = a.clone().lerp(rest,.25).lerp(center,.15);
      lines.push(line(left, curl, precision * .76),line(right, curl, precision * .76),line(anchor,curl,precision));
    } else {
      lines.push(line(anchor, curl, precision * .78));
      if (finish.motif === 'constellation') {
        const star = line(curl.clone().addScaledVector(normal,-.002), curl.clone().addScaledVector(normal,.008), precision*1.62);
        lines.push(star);
      }
    }
  }
}

export function edgeInlay(a,b,finish) {
  return line(a,b,finish.glass ? .008 : finish.motif ? .016 : .012);
}

export function gems(points, finish) {
  if (!finish.motif) return null;
  const count = points.length;
  const geometry = new THREE.OctahedronGeometry(finish.motif === 'opal' ? .045 : .057, 0);
  const material = new THREE.MeshPhysicalMaterial({
    color:finish.accent, roughness:.25, metalness:.58, clearcoat:1, emissive:finish.accent,
    emissiveIntensity:finish.motif === 'vine' ? .1 : .065,
  });
  const gems = new THREE.InstancedMesh(geometry, material, count);
  points.forEach((point,i) => {
    const radial = point.clone().normalize();
    const orientation = new THREE.Quaternion().setFromUnitVectors(new THREE.Vector3(0, 1, 0), radial);
    const location = point.clone().addScaledVector(radial,-.036);
    gems.setMatrixAt(i,new THREE.Matrix4().compose(location,orientation,new THREE.Vector3(1,.62,1)));
  });
  return gems;
}


export function innerLight(finish) {
  if (!finish.glass) return null;
  const geometry = new THREE.IcosahedronGeometry(.212,0);
  const material = new THREE.MeshStandardMaterial({
    color:finish.glass, roughness:.28, metalness:.06, emissive:finish.core,
    emissiveIntensity:2.4, flatShading:true, toneMapped:false,
  });
  const crystal = new THREE.Mesh(geometry,material);
  crystal.rotation.set(.4,.6,.2);
  crystal.scale.set(.78,1.2,.81);

  // The crystal is drawn in the transmission pass. The point light spills onto the receiving felt.
  const lamp = new THREE.PointLight(finish.core,4.8,3.7,2);
  return {crystal,lamp};
}
