import * as THREE from 'three';

const TILE = 224;
const COLUMNS = 5;
const ROWS = 4;
const BALL_RADIUS = .045;
const EDGE_STEPS = 6;
const CORNER_STEPS = 5;
const CREAM = '#e3d6bd';
const INK = '#112d55';
const WASH = '#91a8b4';
const RIM = '#a1a5a1';
const UV_TRIANGLE = [[112, 12], [9, 192], [215, 192]];

function randomFor(seed) {
  let state = seed >>> 0;
  return () => {
    state = (Math.imul(state, 1664525) + 1013904223) >>> 0;
    return state / 4294967296;
  };
}

function brushLeaf(ctx, x, y, length, angle, width, variant) {
  ctx.save();
  ctx.translate(x, y);
  ctx.rotate(angle);
  ctx.beginPath();
  ctx.moveTo(0, 0);
  ctx.bezierCurveTo(length * .21, -width * .65, length * .66, -width * .76, length, -width * .14);
  ctx.bezierCurveTo(length * .65, width * .41, length * .24, width * .51, 0, 0);
  const wash = ctx.createLinearGradient(0, -width, length, width * .5);
  wash.addColorStop(0, variant ? '#173d72f2' : '#10294bee');
  wash.addColorStop(.54, variant ? '#2f578df1' : '#254b7cee');
  wash.addColorStop(1, '#4e7aa6c9');
  ctx.fillStyle = wash;
  ctx.fill();
  ctx.strokeStyle = '#dce5d247';
  ctx.lineWidth = .74;
  ctx.beginPath();
  ctx.moveTo(length * .13, 0);
  ctx.quadraticCurveTo(length * .45, -width * .07, length * .84, -width * .12);
  ctx.stroke();
  ctx.restore();
}

function foliage(ctx, mirror, seed, variation) {
  ctx.save();
  if (mirror) {
    ctx.translate(TILE, 0);
    ctx.scale(-1, 1);
  }
  const bend = 2.3 * Math.sin(variation * 1.7);
  ctx.save();
  ctx.strokeStyle = '#8aa1b180';
  ctx.lineWidth = 6.5;
  ctx.lineCap = 'round';
  ctx.beginPath();
  ctx.moveTo(55, 163);
  ctx.bezierCurveTo(64, 147, 59, 127, 81, 108);
  ctx.quadraticCurveTo(88, 101, 86 + bend, 92);
  ctx.stroke();
  ctx.restore();
  ctx.strokeStyle = '#1f5081e3';
  ctx.lineWidth = 2;
  ctx.beginPath();
  ctx.moveTo(56, 165);
  ctx.bezierCurveTo(66, 150, 64, 132, 77, 116);
  ctx.quadraticCurveTo(89, 103, 87 + bend, 91);
  ctx.stroke();
  [
    [59, 154, 19, 3.82, 5.5],
    [64, 146, 16, -.88, 5.6],
    [67, 137, 15, 3.95, 5.9],
    [72, 126, 17, -.91, 6.4],
    [77, 117, 15, 4.2, 6.2],
    [82, 110, 14, -.87, 5.7],
    [87, 101, 13, -2.0, 4.9],
  ].forEach(([x, y, length, angle, w], index) => {
    brushLeaf(ctx, x, y, length * (.95 + seed() * .25), angle + (seed() - .5) * .22, w * 1.45, index % 3 === 0);
  });
  ctx.fillStyle = '#5f84a5b7';
  for (const [x, y, r] of [[53, 147, 1.5], [61, 123, 1.2], [83, 90, 1.45], [74, 157, 1.2]]) {
    ctx.beginPath();
    ctx.arc(x + seed() * 1.4, y, r, 0, Math.PI * 2);
    ctx.fill();
  }
  ctx.restore();
}

function drawFoam(ctx, phase) {
  const pigment=ctx.createLinearGradient(0,157,0,205);
  pigment.addColorStop(0,'#255d93');
  pigment.addColorStop(.40,'#183f78');
  pigment.addColorStop(1,'#10295a');
  ctx.beginPath();
  ctx.moveTo(8,180);
  for (let i=0;i<=78;i++) {
    const t=i/78;
    const x=8+t*208;
    const y=169+5.5*Math.sin(t*6*Math.PI+phase)+2.9*Math.sin(t*10*Math.PI-phase);
    ctx.lineTo(x,y);
  }
  ctx.lineTo(218,202);
  ctx.lineTo(6,202);
  ctx.closePath();
  ctx.fillStyle=pigment;
  ctx.fill();
  for (let i=0;i<10;i++) {
    const x=20+i*20.4;
    const y=183+2.8*Math.cos(i*1.71+phase);
    ctx.strokeStyle=i % 2 ? '#c4d7d69c' : '#7ea8c9aa';
    ctx.lineWidth=1.6;
    ctx.beginPath();
    ctx.moveTo(x-9,y+4);
    ctx.quadraticCurveTo(x,y-8,x+8,y+4);
    ctx.stroke();
  }
  for (let row = 0; row < 3; row += 1) {
    const x0 = 38 - row * 5;
    const y0 = 165 + row * 7;
    const swell = 7 - row * .75;
    const width = 148 + row * 11;
    ctx.strokeStyle = ['#163968f3', '#5d84abcd', '#8bb4cacd'][row];
    ctx.lineWidth = [2.55, 1.64, 1.02][row];
    ctx.lineCap = 'round';
    ctx.beginPath();
    for (let i = 0; i <= 58; i += 1) {
      const p = i / 58;
      const x = x0 + width * p;
      const env = Math.sin(Math.PI * p) ** .38;
      const wave = 4.6 * Math.sin(p * Math.PI * 6 + phase) +
        2.5 * Math.sin(p * Math.PI * 10 + phase * .5);
      const y = y0 - env * wave * swell / 7;
      if (!i) ctx.moveTo(x, y);
      else ctx.lineTo(x, y);
    }
    ctx.stroke();
  }
  for (const [x, y, sway] of [[79, 160, .9], [112, 160, -1], [144, 160, 1]]) {
    ctx.strokeStyle = '#2c5b8cba';
    ctx.lineWidth = 1.05;
    ctx.beginPath();
    ctx.moveTo(x - sway * 10, y + 3);
    ctx.bezierCurveTo(x - sway * 6, y - 5, x + sway * 7, y - 8, x + sway * 7, y - 3);
    ctx.quadraticCurveTo(x + sway * 7, y + 1, x + sway * 3, y - .2);
    ctx.stroke();
  }
}

function crown(ctx, variant) {
  const x = 112;
  const y = 49;
  ctx.strokeStyle = '#274e87c9';
  ctx.lineWidth = 1.65;
  ctx.lineCap = 'round';
  ctx.beginPath();
  ctx.moveTo(x, y + 18);
  ctx.quadraticCurveTo(x - 3.3, y + 8, x, y - 10);
  ctx.stroke();
  for (const side of [-1, 1]) {
    brushLeaf(ctx, x - side * 1.3, y + 6, 12 + variant % 3, side > 0 ? -.63 : -2.49, 5.1, side > 0);
    brushLeaf(ctx, x - side * 2.1, y - 1, 9.1, side > 0 ? -1.02 : -2.24, 4, side < 0);
  }
  ctx.fillStyle = '#47719ab8';
  ctx.beginPath();
  ctx.arc(x, y - 12, 2, 0, Math.PI * 2);
  ctx.fill();
}

function numeral(ctx, value) {
  const center = 112;
  const y = 126;
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  ctx.font = value >= 10 ? '600 66px Georgia, serif' : '600 73px Georgia, serif';
  ctx.fillStyle = '#5278a62e';
  ctx.fillText(String(value), center + .85, y + 1);
  ctx.fillStyle = INK;
  ctx.fillText(String(value), center, y);
  if (value === 6 || value === 9) {
    ctx.strokeStyle = INK;
    ctx.lineWidth = 1.9;
    ctx.lineCap = 'round';
    ctx.beginPath();
    ctx.moveTo(center - 7.3, y + 26);
    ctx.lineTo(center + 7.3, y + 26);
    ctx.stroke();
  }
}

function glazeFace(ctx, number, index) {
  const random = randomFor(41739 + 20791 * number);
  const glaze = ctx.createRadialGradient(109, 111, 19, 106, 108, 159);
  glaze.addColorStop(0, '#f7edd8');
  glaze.addColorStop(.62, CREAM);
  glaze.addColorStop(1, '#c6b397');
  ctx.fillStyle = glaze;
  ctx.fillRect(0, 0, TILE, TILE);

  for (let i = 0; i < 570; i += 1) {
    const x = random() * TILE;
    const y = random() * TILE;
    const opacity = .04 + random() * .10;
    ctx.fillStyle = random() < .43 ? 'rgba(255,251,229,' + opacity + ')' : 'rgba(103,99,86,' + opacity * .7 + ')';
    ctx.fillRect(x, y, .42 + random() * 1.45, .55 + random() * .82);
  }

  ctx.save();
  ctx.strokeStyle = WASH + '73';
  ctx.lineWidth = .97;
  ctx.beginPath();
  ctx.moveTo(32, 176);
  ctx.lineTo(110, 26);
  ctx.quadraticCurveTo(112, 23, 114, 26);
  ctx.lineTo(192, 176);
  ctx.stroke();
  ctx.restore();

  foliage(ctx, false, random, index);
  foliage(ctx, true, random, index + 2);
  drawFoam(ctx, .30 * Math.sin(index * 1.14) + .25);
  ctx.save();
  ctx.lineJoin = 'round';
  ctx.strokeStyle = '#254a707c';
  ctx.lineWidth = 5;
  ctx.beginPath();
  for (const [x, y] of UV_TRIANGLE) ctx.lineTo(x, y);
  ctx.closePath();
  ctx.stroke();
  ctx.restore();
  crown(ctx, index);
  numeral(ctx, number);
}

function texture(numbers) {
  const canvas = document.createElement('canvas');
  canvas.width = TILE * COLUMNS;
  canvas.height = TILE * ROWS;
  const ctx = canvas.getContext('2d');
  numbers.forEach((value, index) => {
    ctx.save();
    ctx.translate((index % COLUMNS) * TILE, Math.floor(index / COLUMNS) * TILE);
    glazeFace(ctx, value, index);
    ctx.restore();
  });
  const map = new THREE.CanvasTexture(canvas);
  map.colorSpace = THREE.SRGBColorSpace;
  map.anisotropy = 6;
  return map;
}

function mappedUV(index, corner) {
  const [x, y] = UV_TRIANGLE[corner];
  return [(x + (index % COLUMNS) * TILE) / (TILE * COLUMNS),
    1 - (y + Math.floor(index / COLUMNS) * TILE) / (TILE * ROWS)];
}

function writeVertex(list, vector) {
  list.push(vector.x, vector.y, vector.z);
}

function geometry(positions, normals, pixels) {
  const mesh = new THREE.BufferGeometry();
  mesh.setAttribute('position', new THREE.Float32BufferAttribute(positions, 3));
  mesh.setAttribute('normal', new THREE.Float32BufferAttribute(normals, 3));
  if (pixels) mesh.setAttribute('uv', new THREE.Float32BufferAttribute(pixels, 2));
  mesh.computeBoundingSphere();
  return mesh;
}

function faceSurfaces(core, faces, normals) {
  const positions = [];
  const directions = [];
  const pixels = [];
  for (let faceIndex = 0; faceIndex < faces.length; faceIndex += 1) {
    const normal = normals[faceIndex];
    faces[faceIndex].forEach((index, corner) => {
      writeVertex(positions, core[index].clone().addScaledVector(normal, BALL_RADIUS));
      writeVertex(directions, normal);
      pixels.push(...mappedUV(faceIndex, corner));
    });
  }
  return geometry(positions, directions, pixels);
}

function edgeMap(faces) {
  const connected = new Map();
  faces.forEach((face, index) => {
    for (let i = 0; i < 3; i += 1) {
      const u = face[i];
      const v = face[(i + 1) % 3];
      const a = Math.min(u, v);
      const b = Math.max(u, v);
      const key = a * 32 + b;
      if (!connected.has(key)) connected.set(key, {a, b, adjacent: []});
      connected.get(key).adjacent.push(index);
    }
  });
  return [...connected.values()];
}

function fillets(core, normals, faces) {
  const positions = [];
  const directions = [];
  const point = (p, n) => ({p: p.clone().addScaledVector(n, BALL_RADIUS), n});

  function triangle(p, q, r) {
    const cross = q.p.clone().sub(p.p).cross(r.p.clone().sub(p.p));
    if (cross.lengthSq() < 1e-16) return;
    const outward = p.n.clone().add(q.n).add(r.n);
    const order = cross.dot(outward) > 0 ? [p, q, r] : [p, r, q];
    order.forEach(vertex => {
      writeVertex(positions, vertex.p);
      writeVertex(directions, vertex.n);
    });
  }

  for (const {a, b, adjacent} of edgeMap(faces)) {
    if (adjacent.length !== 2) continue;
    const [u, v] = adjacent.map(index => normals[index]);
    for (let i = 0; i < EDGE_STEPS; i += 1) {
      const n0 = u.clone().lerp(v, i / EDGE_STEPS).normalize();
      const n1 = u.clone().lerp(v, (i + 1) / EDGE_STEPS).normalize();
      const a0 = point(core[a], n0);
      const a1 = point(core[a], n1);
      const b0 = point(core[b], n0);
      const b1 = point(core[b], n1);
      triangle(a0, b0, a1);
      triangle(a1, b0, b1);

      for (const vertex of [a, b]) {
        const root = core[vertex];
        const tip = root.clone().normalize();
        for (let j = 0; j < CORNER_STEPS; j += 1) {
          const t = j / CORNER_STEPS;
          const next = (j + 1) / CORNER_STEPS;
          const f0 = point(root, tip.clone().lerp(n0, t).normalize());
          const f1 = point(root, tip.clone().lerp(n1, t).normalize());
          const g0 = point(root, tip.clone().lerp(n0, next).normalize());
          const g1 = point(root, tip.clone().lerp(n1, next).normalize());
          triangle(f0, g0, f1);
          triangle(f1, g0, g1);
        }
      }
    }
  }
  return geometry(positions, directions);
}

function glaze(color, map = null) {
  return new THREE.MeshPhysicalMaterial({
    color, map, metalness: 0, roughness: .46, clearcoat: .32,
    clearcoatRoughness: .34, specularIntensity: .53, ior: 1.47,
  });
}

export function createPorcelain(mesh, {vertices, faces, normals, numbers}) {
  const plane = normals[0].dot(vertices[faces[0][0]]);
  const core = vertices.map(vertex => vertex.clone().multiplyScalar(1 - BALL_RADIUS / plane));
  const paint = new THREE.Mesh(faceSurfaces(core, faces, normals), glaze('#e7e1d5', texture(numbers)));
  paint.name = 'Tideware cobalt underglaze';
  paint.castShadow = true;
  paint.receiveShadow = true;
  const round = new THREE.Mesh(fillets(core, normals, faces), glaze(RIM));
  round.name = 'Tideware rounded ceramic glaze';
  round.castShadow = true;
  round.receiveShadow = true;
  mesh.add(paint, round);
}
