// Copied unchanged from the Chronicle Sync Foundry module (scripts/_restrained-looks.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * The five looks for restrained, signed on the restrained card as variants:
 * iron manacles, stone shackles, a soft rope net, plain drawn lines, and
 * ghostly cuffs bound by the caster.
 * Which one shows follows whatever restrained the token (restrainedVariant
 * in _condition-looks.mjs). Drawn round (0, 0) in a token of radius r, like
 * the other looks; time comes only from the frame.
 */

const clamp = (x, a = 0, b = 1) => (x < a ? a : x > b ? b : x);
const eo = (x) => 1 - Math.pow(1 - clamp(x), 3);
const eio = (x) => { x = clamp(x); return x < 0.5 ? 4 * x * x * x : 1 - Math.pow(-2 * x + 2, 3) / 2; };

function rng(seed) {
  let s = seed >>> 0;
  return () => {
    s += 0x6D2B79F5; let t = s;
    t = Math.imul(t ^ t >>> 15, t | 1); t ^= t + Math.imul(t ^ t >>> 7, t | 61);
    return ((t ^ t >>> 14) >>> 0) / 4294967296;
  };
}

/** One curved cuff hugging the token's rim at angle a; open 0..1 swings its halves apart. A ghost cuff is thinner, with no shadow and no hinge block. */
function ironCuff(c, r, a, open, tint, ghost) {
  const w = 0.27, rr = r + 2;
  for (const side of [-1, 1]) {
    c.save(); c.translate(Math.cos(a) * rr, Math.sin(a) * rr); c.rotate(side * open * 0.9);
    const a0 = side < 0 ? a - w : a, a1 = side < 0 ? a : a + w;
    c.translate(-Math.cos(a) * rr, -Math.sin(a) * rr);
    c.lineCap = 'butt';
    if (!ghost) { c.strokeStyle = 'rgba(0,0,0,.55)'; c.lineWidth = 9; c.beginPath(); c.arc(1, 2, rr, a0, a1); c.stroke(); }
    c.strokeStyle = tint || '#3a3a3e'; c.lineWidth = ghost ? 5 : 7.5; c.beginPath(); c.arc(0, 0, rr, a0, a1); c.stroke();
    c.strokeStyle = 'rgba(190,190,198,.55)'; c.lineWidth = 1.4; c.beginPath(); c.arc(0, 0, rr - 2.4, a0 + 0.03, a1 - 0.03); c.stroke();
    c.strokeStyle = 'rgba(0,0,0,.45)'; c.lineWidth = 1; c.beginPath(); c.arc(0, 0, rr + 3.4, a0, a1); c.stroke();
    const ra = side < 0 ? a0 + 0.08 : a1 - 0.08;
    c.fillStyle = '#9a9aa2'; c.beginPath(); c.arc(Math.cos(ra) * rr, Math.sin(ra) * rr, 1.5, 0, 7); c.fill();
    c.restore();
  }
  if (open < 0.05 && !ghost) {
    c.save(); c.translate(Math.cos(a) * (rr + 1), Math.sin(a) * (rr + 1)); c.rotate(a);
    c.fillStyle = '#26262a'; c.fillRect(-3.5, -4, 7, 8); c.fillStyle = 'rgba(200,200,210,.5)'; c.fillRect(-2.5, -3, 1.2, 6); c.restore();
  }
}

/** Two iron cuffs drop and clamp shut, a rigid bar and a padlock below; a save springs them, time rusts them away. */
function manacles(c, p, r) {
  const save = p.end === 'save' ? eo(p.l) : 0, rust = p.end === 'time' ? p.l : 0;
  const land = eo(clamp(p.a / 0.6)), shut = eo(clamp((p.a - 0.45) / 0.45));
  const A1 = Math.PI * 0.73, A2 = Math.PI * 0.27, open = Math.max(1 - shut, save);
  c.save(); c.globalAlpha *= clamp(p.a * 3) * (1 - rust) * (1 - save * 0.9);
  c.translate(0, (1 - land) * -26 + save * save * 22);
  const tint = rust ? `rgb(${Math.round(58 + 60 * rust)},${Math.round(58 + 10 * rust)},${Math.round(62 - 30 * rust)})` : null;
  if (save < 0.2) {
    c.lineCap = 'round'; c.strokeStyle = 'rgba(0,0,0,.5)'; c.lineWidth = 4; c.beginPath(); c.arc(1, 2, r + 9, A2 + 0.15, A1 - 0.15); c.stroke();
    c.strokeStyle = tint || '#45454a'; c.lineWidth = 2.6; c.beginPath(); c.arc(0, 0, r + 9, A2 + 0.15, A1 - 0.15); c.stroke();
    c.strokeStyle = 'rgba(200,200,208,.45)'; c.lineWidth = 1; c.beginPath(); c.arc(0, 0, r + 8, A2 + 0.2, A1 - 0.2); c.stroke();
    const sw = p.still ? 0 : Math.sin(p.lt * 1.6) * 0.12;
    c.save(); c.translate(0, r + 12); c.rotate(sw);
    c.strokeStyle = '#6d6d73'; c.lineWidth = 1.8; c.beginPath(); c.arc(0, 3, 3.4, Math.PI, 0); c.stroke();
    const g = c.createLinearGradient(-5, 0, 5, 0); g.addColorStop(0, '#5a4520'); g.addColorStop(0.5, '#b08a3c'); g.addColorStop(1, '#4a3818');
    c.fillStyle = g; c.beginPath(); c.rect(-5, 3, 10, 8); c.fill();
    c.fillStyle = '#1e1608'; c.beginPath(); c.arc(0, 6.5, 1.2, 0, 7); c.fill(); c.fillRect(-0.5, 6.5, 1, 2.6);
    c.restore();
  }
  ironCuff(c, r, A1, open, tint);
  ironCuff(c, r, A2, open, tint);
  c.restore();
  if (!p.still && p.l === 0 && p.age > 0.8 && p.age < 1.4) {
    const k = (p.age - 0.8) / 0.6; c.fillStyle = `rgba(205,180,140,${0.35 * (1 - k)})`;
    for (const a of [A1, A2]) { c.beginPath(); c.arc(Math.cos(a) * (r + 4), Math.sin(a) * (r + 4), 4 + k * 10, 0, 7); c.fill(); }
  }
}

/** Rocks push up out of the ground and lock round the token's base; a save crumbles them, time sinks them back. */
function stone(c, p, r) {
  const R0 = rng(23), crum = p.end === 'save' ? eo(p.l) : 0, sink = p.end === 'time' ? p.l : 0, rise = eo(p.a);
  const rocks = [];
  for (let i = 0; i < 7; i++) rocks.push({ a: Math.PI * (0.08 + i / 6 * 0.84) + (R0() - 0.5) * 0.12, s: 7 + R0() * 4, d: i * 0.08 });
  rocks.forEach((k, i) => {
    const sz = k.s * clamp((rise - k.d) / (1 - k.d)) * (1 - sink * 0.8);
    if (sz < 0.5) return;
    const fx = crum ? Math.cos(k.a) * crum * 18 : 0, fy = crum ? Math.sin(k.a) * crum * 10 + crum * crum * 16 : 0;
    c.save(); c.globalAlpha *= (1 - crum) * (1 - sink * 0.5);
    c.translate(Math.cos(k.a) * (r + 3) + fx, Math.sin(k.a) * (r + 1) + fy); c.rotate(k.a + Math.PI / 2 + crum * (i % 2 ? 1 : -1));
    c.fillStyle = 'rgba(0,0,0,.45)'; c.beginPath(); c.ellipse(1.5, 2.5, sz * 1.05, sz * 0.75, 0, 0, 7); c.fill();
    const g = c.createLinearGradient(0, -sz, 0, sz); g.addColorStop(0, '#a39684'); g.addColorStop(0.55, '#6e6457'); g.addColorStop(1, '#3d362e');
    c.fillStyle = g; c.beginPath();
    for (let j = 0; j < 7; j++) { const aa = j / 7 * Math.PI * 2, rr = sz * (0.78 + ((j * 37 + i * 11) % 7) / 7 * 0.3); c.lineTo(Math.cos(aa) * rr, Math.sin(aa) * rr * 0.78); }
    c.closePath(); c.fill();
    c.strokeStyle = 'rgba(30,24,18,.6)'; c.lineWidth = 0.8; c.beginPath(); c.moveTo(-sz * 0.4, -sz * 0.2); c.lineTo(sz * 0.1, sz * 0.15); c.lineTo(sz * 0.35, -sz * 0.05); c.stroke();
    c.restore();
  });
  if (rise > 0.6 && crum < 0.1) {
    c.save(); c.globalAlpha *= clamp((rise - 0.6) / 0.4) * (1 - sink); c.lineCap = 'round';
    c.strokeStyle = 'rgba(0,0,0,.45)'; c.lineWidth = 7; c.beginPath(); c.arc(1, 2, r - 1, Math.PI * 0.18, Math.PI * 0.82); c.stroke();
    c.strokeStyle = '#6a6053'; c.lineWidth = 5.5; c.beginPath(); c.arc(0, 0, r - 1, Math.PI * 0.18, Math.PI * 0.82); c.stroke();
    c.strokeStyle = 'rgba(190,178,160,.5)'; c.lineWidth = 1.2; c.beginPath(); c.arc(0, 0, r - 3, Math.PI * 0.22, Math.PI * 0.78); c.stroke();
    c.restore();
  }
  if (crum && !p.still) {
    c.fillStyle = `rgba(120,108,92,${1 - crum})`;
    for (let q = 0; q < 16; q++) { const qa = Math.PI * (0.1 + R0() * 0.8); c.fillRect(Math.cos(qa) * (r + crum * 22 * R0()), Math.sin(qa) * r + crum * crum * 26 * R0(), 1.6, 1.6); }
  }
}

/** A loose rope net falls, drapes over the token and spills onto the ground; a save tears it in two, time slides it off. */
function net(c, p, r) {
  const rr = r + 5, N = 4, s = 13, R0 = rng(61);
  const tear = p.end === 'save' ? eo(p.l) : 0, slide = p.end === 'time' ? eio(p.l) : 0;
  const settle = p.still || p.l ? 0 : Math.sin(p.age * 11) * 0.06 * (1 - clamp(p.age / 1.4));
  const sc = 1.55 - 0.55 * eo(clamp(p.a / 0.7)) + settle, rot = 0.785 + (1 - eo(clamp(p.a / 0.7))) * 0.5;
  const P = new Map(), cs = Math.cos(rot), sn = Math.sin(rot);
  for (let i = -N; i <= N; i++) for (let j = -N; j <= N; j++) {
    const u = (i + (R0() - 0.5) * 0.5) * s, v = (j + (R0() - 0.5) * 0.5) * s;
    let px = u * cs - v * sn, py = u * sn + v * cs;
    px += Math.sin(py * 0.11 + 1.3) * 3.2; py += Math.sin(px * 0.09 + 0.4) * 2.6;
    const d = Math.hypot(px, py), edgeR = rr * (1.45 + 0.25 * Math.sin(Math.atan2(py, px) * 3 + 1));
    if (d > edgeR) continue;
    const dd = d <= rr ? d : rr + (d - rr) * 0.45, k = d ? dd / d : 1, out = d > rr ? (d - rr) / (rr * 0.8) : 0;
    const sway = p.still ? 0 : Math.sin(p.lt * 1.3 + i * 0.7 + j * 0.5) * 1.2 * out, half = px < 0 ? -1 : 1;
    P.set(`${i},${j}`, { x: (px * k + sway) * sc + half * tear * 20, y: (py * k + out * 4 + sway * 0.5) * sc + slide * 26 + tear * tear * 18, out, half, edge: d > edgeR - s * 0.9 && ((i + j) & 1) === 0 });
  }
  c.save(); c.globalAlpha *= 0.9 * clamp(p.a * 2.5) * (1 - slide) * (1 - tear); c.lineCap = 'round';
  const segs = [];
  for (const [key, a] of P) {
    const [i, j] = key.split(',').map(Number);
    for (const [di, dj] of [[1, 0], [0, 1]]) { const b = P.get(`${i + di},${j + dj}`); if (b && !(tear > 0.02 && a.half !== b.half)) segs.push([a, b]); }
  }
  for (const [col, w, ox, oy] of [['rgba(0,0,0,.35)', 2, 1, 1.5], ['#c8ad7f', 1.15, 0, 0], ['rgba(110,84,48,.7)', 0.45, -0.3, -0.3]]) {
    c.strokeStyle = col; c.lineWidth = w; c.beginPath();
    for (const [a, b] of segs) {
      const mx = (a.x + b.x) / 2 + (a.y - b.y) * 0.12, my = (a.y + b.y) / 2 + 2.2 + (a.out + b.out) * 2.5;
      c.moveTo(a.x + ox, a.y + oy); c.quadraticCurveTo(mx + ox, my + oy, b.x + ox, b.y + oy);
    }
    c.stroke();
  }
  for (const a of P.values()) {
    if (a.edge) { c.fillStyle = 'rgba(0,0,0,.45)'; c.beginPath(); c.arc(a.x + 1, a.y + 1.5, 2.6, 0, 7); c.fill(); c.fillStyle = '#5b5148'; c.beginPath(); c.arc(a.x, a.y, 2, 0, 7); c.fill(); }
    else { c.fillStyle = '#8f7550'; c.beginPath(); c.arc(a.x, a.y, 1.1, 0, 7); c.fill(); }
  }
  c.restore();
}

/** Plain drawn lines: three bands wrap the token in the condition's colour; a save snaps them, time fades them. */
function lines(c, p, r, col) {
  const brk = p.end === 'save' ? eo(p.l) : 0, fade = p.end === 'time' ? p.l : 0, draw = eo(p.a);
  const tight = p.still ? 0 : Math.max(0, Math.sin(p.lt * 1.4)) * 0.04;
  c.save(); c.globalAlpha *= (1 - fade) * (1 - brk); c.lineCap = 'round'; c.strokeStyle = col; c.lineWidth = 2.4;
  c.shadowColor = 'rgba(0,0,0,.6)'; c.shadowBlur = 3;
  [-0.45, 0, 0.45].forEach((oy, i) => {
    const y = oy * r, half = Math.sqrt(Math.max(0, r * r - y * y)) + 6, spread = brk * 14 * (i - 1);
    c.save(); c.translate(0, y + spread); c.rotate(-0.18 + i * 0.05);
    c.beginPath(); c.ellipse(0, 0, half * (1 - tight), 4.5, 0, Math.PI * (1 - draw), Math.PI * (1 + draw)); c.stroke();
    c.restore();
  });
  c.restore();
}

/**
 * Pale-blue cuffs at the two wrists with a glow, a slow shimmer and drifting
 * motes, and a faint dashed thread to the caster (p.src, in look units; none
 * when the caster is hidden or off the scene). A save shatters them into
 * sparks, time fades them.
 */
function spectral(c, p, r) {
  const brk = p.end === 'save' ? eo(p.l) : 0, fade = p.end === 'time' ? p.l : 0, form = eo(p.a);
  const shimmer = p.still ? 0.8 : 0.7 + 0.15 * Math.sin(p.lt * 2.2);
  const A1 = Math.PI * 0.73, A2 = Math.PI * 0.27;
  for (const a of [A1, A2]) {
    c.save(); c.globalAlpha *= form * (1 - fade) * (1 - brk) * shimmer;
    c.shadowColor = 'rgba(120,190,255,.9)'; c.shadowBlur = 9;
    ironCuff(c, r, a, brk * 0.6, 'rgba(180,222,255,.7)', true);
    c.restore();
  }
  if (p.src && p.a > 0.3) {
    const k = clamp((p.a - 0.3) / 0.7), sx = p.src.x, sy = p.src.y;
    const ex = Math.cos(A2) * (r + 3), ey = Math.sin(A2) * (r + 3);
    const tx = sx + (ex - sx) * k, ty = sy + (ey - sy) * k, sag = 14 + (p.still ? 0 : Math.sin(p.lt * 1.1) * 4);
    c.save(); c.globalAlpha *= 0.55 * (1 - fade) * (1 - brk); c.lineWidth = 1.1;
    // The picture ends about three token radii out, so the thread fades before it would be cut off there.
    const d = Math.hypot(sx - ex, sy - ey) || 1, reach = Math.min(d, r * 2.7);
    const g = c.createLinearGradient(ex, ey, ex + (sx - ex) / d * reach, ey + (sy - ey) / d * reach);
    g.addColorStop(0, 'rgba(159,212,255,1)'); g.addColorStop(1, 'rgba(159,212,255,0)'); c.strokeStyle = g;
    c.shadowColor = 'rgba(120,190,255,.8)'; c.shadowBlur = 5;
    c.setLineDash([5, 4]); c.lineDashOffset = p.still ? 0 : -p.lt * 12;
    c.beginPath(); c.moveTo(sx, sy); c.quadraticCurveTo((sx + tx) / 2, (sy + ty) / 2 + sag, tx, ty); c.stroke(); c.setLineDash([]);
    c.restore();
  }
  if (!p.still && form > 0.5) {
    const R0 = rng(9); c.fillStyle = `rgba(180,220,255,${0.5 * (1 - fade) * (1 - brk)})`;
    for (let i = 0; i < 6; i++) {
      const a = Math.PI * (i < 3 ? 0.73 : 0.27) + (R0() - 0.5) * 0.5, ph = (p.lt * 0.5 + R0()) % 1;
      c.beginPath(); c.arc(Math.cos(a) * (r + 4), Math.sin(a) * (r + 4) - ph * 16, 1.3 * (1 - ph), 0, 7); c.fill();
    }
  }
  if (brk && !p.still) {
    const R1 = rng(4); c.fillStyle = `rgba(190,225,255,${1 - brk})`;
    for (let q = 0; q < 14; q++) {
      const qa = Math.PI * (0.2 + R1() * 0.6);
      c.fillRect(Math.cos(qa) * (r + 4 + brk * 26 * R1()), Math.sin(qa) * (r + 4) + brk * brk * 18 * R1(), 1.5, 1.5);
    }
  }
}

export const RESTRAINED_VARIANTS = ['manacles', 'stone', 'net', 'lines', 'spectral'];

/** Draw restrained in the frame's variant (`p.variant`), iron manacles when none is set. */
export function drawRestrained(c, p, r, col) {
  if (p.variant === 'stone') stone(c, p, r);
  else if (p.variant === 'net') net(c, p, r);
  else if (p.variant === 'lines') lines(c, p, r, col);
  else if (p.variant === 'spectral') spectral(c, p, r);
  else manacles(c, p, r);
}
