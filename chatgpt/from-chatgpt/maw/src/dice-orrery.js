import * as THREE from 'three';
import {mergeGeometries} from 'three/addons/utils/BufferGeometryUtils.js';

const up = new THREE.Vector3(0, 1, 0);
const tau = Math.PI * 2;

function metal(color, metalness, roughness) {
  return new THREE.MeshStandardMaterial({color, metalness, roughness});
}

function rod(a, b, width, endWidth = width) {
  const axis = b.clone().sub(a);
  const center = a.clone().lerp(b, .5);
  const rotation = new THREE.Quaternion().setFromUnitVectors(up, axis.clone().normalize());
  return new THREE.CylinderGeometry(endWidth, width, axis.length(), 8, 1)
    .applyQuaternion(rotation).translate(center.x, center.y, center.z);
}

function assemble(group, geometries, material, shadows = true) {
  const expanded = geometries.map(geometry => geometry.index ? geometry.toNonIndexed() : geometry);
  const geometry = mergeGeometries(expanded);
  for (let i = 0; i < expanded.length; i++) {
    if (expanded[i] !== geometries[i]) expanded[i].dispose();
    geometries[i].dispose();
  }
  const object = new THREE.Mesh(geometry, material);
  object.castShadow = shadows;
  object.receiveShadow = true;
  group.add(object);
  return object;
}

function pipe(points, radius) {
  return new THREE.TubeGeometry(new THREE.CatmullRomCurve3(points), 20, radius, 7, false);
}

function ferrule(geometry, point, axis, width, length) {
  const a = point.clone().addScaledVector(axis, -length / 2);
  const b = point.clone().addScaledVector(axis, length / 2);
  geometry.push(rod(a, b, width));
}

function edgeParts(vertices, faces, parts) {
  const {frame, highlights, collars, conduits, patina} = parts;
  const edges = new Map();
  for (const face of faces) {
    for (let i = 0; i < face.length; i++) {
      const edge = [face[i], face[(i + 1) % face.length]].sort((a, b) => a - b);
      edges.set(edge.join('/'), edge);
    }
  }
  for (const [first, second] of edges.values()) {
    const a = vertices[first].clone().multiplyScalar(.957);
    const b = vertices[second].clone().multiplyScalar(.957);
    const radial = a.clone().add(b).normalize();
    const tangent = b.clone().sub(a).normalize();
    const across = tangent.clone().cross(radial).normalize();
    const type = (first * 11 + second * 7 + first * second) % 11;
    const at = (amount, depth = 0, offset = 0) => a.clone().lerp(b, amount)
      .addScaledVector(radial, -depth).addScaledVector(across, offset);
    frame.push(rod(a, b, type < 3 ? .017 : .022));

    if (type < 3) {
      const side = type === 0 ? -1 : 1;
      const turn = type === 2 ? .75 : .63;
      const radius = type === 1 ? .017 : .013;
      conduits.push(pipe([
        at(.09, .038), at(.24, .061, side * .078),
        at(turn, .081, side * .083), at(.90, .033),
      ], radius));
      ferrule(collars, at(.12, .041), tangent, .029, .049);
      ferrule(collars, at(.86, .046), tangent, .027, .043);
      ferrule(patina, at(.37, .074, side * .085), tangent, radius + .007, .037);
    } else if (type < 6) {
      const start = type % 2 === 0 ? .31 : .46;
      frame.push(rod(at(start, .057, -.058), at(start + .36, .05, .046), .018, .011));
      for (const shift of [0, .065, .13]) {
        ferrule(collars, at(start + shift, .028), tangent, .033 - shift * .05, .037);
      }
      const cap = at(start + .08, .019, -.008);
      highlights.push(new THREE.OctahedronGeometry(.020).translate(cap.x, cap.y, cap.z));
    } else if (type < 9) {
      const side = type % 2 ? -1 : 1;
      highlights.push(rod(at(.19, .021, side * .027), at(.76, .018, side * .034), .008));
      ferrule(collars, at(.78, .024), tangent, .035, .071);
      ferrule(patina, at(.69, .048, -side * .011), tangent, .023, .049);
    } else {
      ferrule(frame, at(.18, .018), tangent, .027, .038);
      ferrule(frame, at(.79, .036), tangent, .030, .064);
    }
  }

  vertices.forEach((tip, index) => {
    const axis = tip.clone().normalize();
    const raised = index % 4 !== 1;
    const first = tip.clone().multiplyScalar(raised ? .889 : .917);
    const last = tip.clone().multiplyScalar(index % 3 === 0 ? .970 : .980);
    frame.push(rod(first, last, raised ? .055 : .037, .015));
    const pin = last.clone().addScaledVector(axis, -.008);
    if (raised) {
      const collar = first.clone().lerp(last, .41);
      ferrule(index % 3 === 0 ? patina : collars, collar, axis, .037, .025);
      highlights.push(new THREE.IcosahedronGeometry(.014, 0).translate(pin.x, pin.y, pin.z));
    }
  });
}

function numeralTexture(number) {
  const canvas = document.createElement('canvas');
  const size = 192;
  canvas.width = canvas.height = size;
  const ctx = canvas.getContext('2d');
  const enamel = ctx.createRadialGradient(74, 57, 9, 96, 96, 105);
  enamel.addColorStop(0, '#23434a');
  enamel.addColorStop(.73, '#0d232b');
  enamel.addColorStop(1, '#09171c');
  ctx.fillStyle = enamel;
  ctx.fillRect(0, 0, size, size);

  let seed = 39817;
  const scatter = () => (seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0) / 4294967296;
  for (let i = 0; i < 1200; i++) {
    const x = scatter() * size;
    const y = scatter() * size;
    ctx.fillStyle = i % 2 ? '#e6cc8e1a' : '#090d0f32';
    ctx.fillRect(x, y, .9, .9);
  }
  ctx.strokeStyle = '#a8834f';
  ctx.lineWidth = 1.7;
  ctx.beginPath();
  ctx.arc(96, 96, 85, 0, tau);
  ctx.stroke();

  ctx.font = `bold ${number > 9 ? 105 : 125}px Georgia, serif`;
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  ctx.shadowColor = '#030709';
  ctx.shadowBlur = 5;
  ctx.shadowOffsetY = 2;
  ctx.fillStyle = '#ffefbb';
  ctx.fillText(String(number), 96, 100, 145);
  ctx.shadowBlur = 0;
  ctx.shadowOffsetY = 0;
  if (number === 6 || number === 9) {
    ctx.fillStyle = '#ddbd7a';
    ctx.fillRect(77, 152, 38, 4);
  }
  const texture = new THREE.CanvasTexture(canvas);
  texture.colorSpace = THREE.SRGBColorSpace;
  texture.anisotropy = 4;
  return texture;
}

function dialBasis(vertices, face, normal, center) {
  const apex = vertices[face[0]].clone().sub(center).normalize();
  const right = apex.clone().cross(normal).normalize();
  return new THREE.Matrix4().makeBasis(right, apex, normal)
    .setPosition(center.clone().addScaledVector(normal, -.022));
}

function dialParts(group, vertices, faces, normals, numbers, bands, arms, studs) {
  for (let index = 0; index < faces.length; index++) {
    const face = faces[index];
    const points = face.map(vertex => vertices[vertex]);
    const center = points.reduce((sum, point) => sum.add(point), new THREE.Vector3()).multiplyScalar(1 / 3);
    const normal = normals[index];
    const position = dialBasis(vertices, face, normal, center);
    bands.push(new THREE.CylinderGeometry(.154, .142, .027, 30, 1)
      .rotateX(Math.PI / 2).applyMatrix4(position));
    studs.push(new THREE.TorusGeometry(.1445, .0072, 7, 28)
      .translate(0, 0, .013).applyMatrix4(position));

    const label = new THREE.Mesh(new THREE.CircleGeometry(.139, 32),
      new THREE.MeshStandardMaterial({map: numeralTexture(numbers[index]), roughness: .67,
        metalness: .11, emissive: '#615737', emissiveIntensity: .25}));
    label.geometry.translate(0, 0, .017);
    position.decompose(label.position, label.quaternion, label.scale);
    label.receiveShadow = true;
    group.add(label);

    for (const tip of points) {
      const radial = tip.clone().sub(center).normalize();
      const sideways = normal.clone().cross(radial).normalize();
      const seat = center.clone().addScaledVector(radial, .154).addScaledVector(normal, -.018);
      const distant = tip.clone().lerp(center, .17).addScaledVector(normal, -.025);
      const curve = new THREE.CatmullRomCurve3([
        seat,
        seat.clone().lerp(distant, .44).addScaledVector(sideways, .035),
        distant,
      ]);
      arms.push(new THREE.TubeGeometry(curve, 8, .011, 6, false));
      const bead = seat.clone().addScaledVector(normal, .0035);
      studs.push(new THREE.SphereGeometry(.0135, 8, 6).translate(bead.x, bead.y, bead.z));
    }
  }
}

function wheel(radius, inner, teeth, depth) {
  const points = new THREE.Shape();
  for (let i = 0; i < teeth; i++) {
    for (let corner = 0; corner < 4; corner++) {
      const angle = tau * (i + [0, .18, .58, .74][corner]) / teeth;
      const r = radius * (corner === 1 || corner === 2 ? 1 : .882);
      const x = Math.cos(angle) * r;
      const y = Math.sin(angle) * r;
      if (i === 0 && corner === 0) points.moveTo(x, y);
      else points.lineTo(x, y);
    }
  }
  points.closePath();
  const bore = new THREE.Path();
  bore.absarc(0, 0, inner, 0, tau, true);
  points.holes.push(bore);
  return new THREE.ExtrudeGeometry(points, {depth, bevelEnabled: true,
    bevelThickness: .003, bevelSize: .003, bevelSegments: 1, curveSegments: 32})
    .translate(0, 0, -depth / 2);
}

function gearStation(group, config, materials) {
  const {radius, count, depth, position, arms, phase, rate} = config;
  const {rim, rail, hub} = materials;
  const turntable = new THREE.Group();
  turntable.position.copy(position);
  group.add(turntable);
  const handwheel = new THREE.Mesh(wheel(radius, radius * .74, count, depth), rim);
  handwheel.castShadow = handwheel.receiveShadow = true;
  turntable.add(handwheel);

  const ribs = [];
  const bosses = [new THREE.CylinderGeometry(radius * .30, radius * .31, depth * 1.65, 16)
    .rotateX(Math.PI / 2)];
  for (let index = 0; index < arms; index++) {
    const angle = tau * index / arms;
    const tip = new THREE.Vector3(.784 * radius * Math.cos(angle), .784 * radius * Math.sin(angle), 0);
    const offset = angle - .34;
    const base = new THREE.Vector3(.25 * radius * Math.cos(offset), .25 * radius * Math.sin(offset), 0);
    ribs.push(rod(base, tip, radius * .066, radius * .085));
    bosses.push(new THREE.CylinderGeometry(radius * .08, radius * .08, depth * .29, 9)
      .rotateX(Math.PI / 2).translate(tip.x, tip.y, depth * .55));
  }
  assemble(turntable, ribs, hub);
  assemble(turntable, bosses, rail, false);
  const axle = rod(position.clone().add(new THREE.Vector3(0, 0, -.085)),
    position.clone().add(new THREE.Vector3(0, 0, .055)), radius * .105);
  assemble(group, [axle], hub);
  return seconds => { turntable.rotation.z = seconds * rate + phase; };
}

function clockwork(group, metals) {
  const {brass, bright, copper, oxidised, redCopper, iron} = metals;
  const assembly = new THREE.Group();
  assembly.rotation.set(.62, -.49, .32);
  group.add(assembly);

  const drive = new THREE.Vector3(-.065, .080, .013);
  const stations = [
    {position: drive, radius: .267, depth: .034, count: 24, arms: 5, phase: .09, rate: .84, rim: brass, rail: bright},
    {position: new THREE.Vector3(.267, -.105, .013), radius: .148, depth: .029, count: 13,
      arms: 4, phase: .25, rate: -.84 * 24 / 13, rim: iron, rail: redCopper},
    {position: new THREE.Vector3(.089, .373, .013), radius: .106, depth: .037, count: 9,
      arms: 3, phase: -.19, rate: -.84 * 24 / 9, rim: redCopper, rail: bright},
  ];
  const turn = stations.map(config => gearStation(assembly, config, {...config, hub: copper}));
  const bracket = [
    pipe([new THREE.Vector3(-.413, -.263, -.064), new THREE.Vector3(-.301, -.327, -.082),
      new THREE.Vector3(-.148, -.248, -.040), new THREE.Vector3(-.173, -.119, -.068)], .025),
    pipe([new THREE.Vector3(-.413, -.263, -.124), new THREE.Vector3(-.289, -.360, -.149),
      new THREE.Vector3(-.110, -.313, -.131), new THREE.Vector3(-.099, -.234, -.141)], .012),
    pipe([new THREE.Vector3(.438, .056, -.062), new THREE.Vector3(.354, .227, -.085),
      new THREE.Vector3(.239, .234, -.092), new THREE.Vector3(.192, .144, -.072)], .023),
  ];
  assemble(assembly, bracket, redCopper);
  const joints = [];
  ferrule(joints, new THREE.Vector3(-.414, -.263, -.065), new THREE.Vector3(.72, -.48, 0).normalize(), .044, .057);
  ferrule(joints, new THREE.Vector3(.347, .222, -.086), new THREE.Vector3(-1, 1, 0).normalize(), .035, .044);
  ferrule(joints, new THREE.Vector3(-.10, -.235, -.14), new THREE.Vector3(0, 1, 0), .028, .035);
  assemble(assembly, joints, oxidised);

  const spline = [];
  for (let i = 0; i <= 34; i++) {
    const angle = -.46 + i * 3.09 / 34;
    const radius = .377 + i * .0035;
    spline.push(new THREE.Vector3(Math.cos(angle) * radius - .024, Math.sin(angle) * radius - .033, -.133));
  }
  assemble(assembly, [pipe(spline, .012)], copper, false);

  const cell = new THREE.Group();
  cell.position.set(.115, -.268, .105);
  cell.rotation.set(-.27, .32, -.19);
  assembly.add(cell);
  const frame = [];
  const brackets = [];
  const coil = [];
  for (let i = 0; i < 97; i++) {
    const t = i / 96;
    const angle = tau * t * 3.6;
    coil.push(new THREE.Vector3(Math.cos(angle) * .109, Math.sin(angle) * .109, -.123 + t * .239));
  }
  frame.push(pipe(coil, .012));
  for (const z of [-.128, .122]) {
    frame.push(new THREE.TorusGeometry(.108, .015, 7, 37).translate(0, 0, z));
  }
  for (const angle of [-.52, 1.84, 4.37]) {
    brackets.push(rod(
      new THREE.Vector3(Math.cos(angle) * .109, Math.sin(angle) * .109, -.131),
      new THREE.Vector3(Math.cos(angle) * .109, Math.sin(angle) * .109, .131), .010));
  }
  assemble(cell, frame, bright, false);
  assemble(cell, brackets, copper, false);
  const lens = new THREE.Mesh(new THREE.DodecahedronGeometry(.083, 0),
    new THREE.MeshPhysicalMaterial({color: '#147779', roughness: .22, metalness: .34,
      clearcoat: .59, emissive: '#187a78', emissiveIntensity: .31, flatShading: true}));
  lens.scale.set(.87, .87, 1.42);
  cell.add(lens);
  return function step(seconds) {
    for (const animate of turn) animate(seconds);
    lens.rotation.set(.16, .22, seconds * .58 + .26);
  };
}

export function createOrrery(mesh, {vertices, faces, normals, numbers}) {
  const brass = metal('#91603b', .77, .29);
  const bright = metal('#cfae72', .79, .27);
  const copper = metal('#684635', .74, .38);
  const redCopper = metal('#9d523a', .74, .36);
  const oxidised = metal('#36615a', .55, .45);
  const iron = metal('#4e5c66', .67, .39);
  const parts = {frame: [], highlights: [], collars: [], conduits: [], patina: []};
  edgeParts(vertices, faces, parts);
  dialParts(mesh, vertices, faces, normals, numbers, parts.collars, parts.frame, parts.highlights);
  assemble(mesh, parts.frame, brass);
  assemble(mesh, parts.highlights, bright);
  assemble(mesh, parts.collars, copper);
  assemble(mesh, parts.conduits, redCopper);
  assemble(mesh, parts.patina, oxidised);
  const step = clockwork(mesh, {brass, bright, copper, redCopper, oxidised, iron});
  step(0);
  return {step};
}
