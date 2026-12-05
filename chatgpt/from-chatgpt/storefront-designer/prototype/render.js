import {normalizeDesign} from './presets.js';

const footprints = {
  market: {
    x: 30, y: 62, width: 170, side: 17, rise: 10,
    upper: [[53, 42], [103, 42], [153, 33]],
    display: [43, 98], door: [154, 33], awning: [37, 112],
    threshold: 216, street: 'square',
  },
  canal: {
    x: 47, y: 66, width: 139, side: 23, rise: 10,
    upper: [[61, 30], [103, 28], [143, 29]],
    display: [99, 73], door: [61, 29], awning: [93, 84],
    threshold: 209, street: 'wharf',
  },
  corner: {
    x: 22, y: 59, width: 166, side: 35, rise: 14,
    upper: [[43, 33], [89, 30], [135, 33]],
    display: [108, 65], door: [36, 59], awning: [102, 77],
    threshold: 216, street: 'corner',
  },
};

const wares = {
  bottle: '<path d="M-2-10h4v3l3 4v7H-5v-7l3-4z"/><path d="M-3-9h6" fill="none"/>',
  sword: '<path d="M-1 3v-13l1-3 1 3V3z"/><path d="M-4-2h8" fill="none"/>',
  scroll: '<rect x="-5" y="-6" width="10" height="9" rx="1"/><path d="M-3-3h6m-6 2h4" fill="none"/>',
  gem: '<path d="M-5-3l2-4h6l2 4-5 7z M-5-3h10M-2-3 0 4l2-7" fill="none"/>',
  bread: '<path d="M-6 3q-2-6 4-8 7-1 8 6 0 3-12 2z"/><path d="M-4 0l2-3m1 4 2-3m1 3 2-2" fill="none"/>',
  shield: '<path d="M-5-8h10v5q0 5-5 8-5-3-5-8z"/><path d="M0-7v9m-4-5h8" fill="none"/>',
  hammer: '<path d="M-5-8h10v4H-5zm4 4h2v9h-2z"/>',
  herb: '<path d="M0 5V-8m0 6q-4 0-6-5 4-1 6 5zm0 1q4 0 6-5-4-1-6 5z" fill="none"/>',
};

const outline = '#2b2722';
const recess = '#282828';
const metal = '#bfa378';

function mix(first, second, ratio) {
  return '#' + [1, 3, 5].map(start => {
    const a = parseInt(first.slice(start, start + 2), 16);
    const b = parseInt(second.slice(start, start + 2), 16);
    return Math.round(a + (b - a) * ratio).toString(16).padStart(2, '0');
  }).join('');
}
const lighten = (colour, factor) => mix(colour, '#f4e5c7', factor);
const shade = (colour, factor) => mix(colour, '#201c1a', factor);
const txt = text => text.replace(/[&<>"']/g, character =>
  ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&apos;'})[character]);

function rect(x, y, width, height, fill, attrs = '') {
  return `<rect x="${x}" y="${y}" width="${width}" height="${height}" fill="${fill}" ${attrs}/>`;
}
function path(d, fill, attrs = '') {
  return `<path d="${d}" fill="${fill}" ${attrs}/>`;
}
function line(d, stroke, width = 1, extra = '') {
  return path(d, 'none', `stroke="${stroke}" stroke-width="${width}" ${extra}`);
}
function ellipse(cx, cy, rx, ry, fill, attrs = '') {
  return `<ellipse cx="${cx}" cy="${cy}" rx="${rx}" ry="${ry}" fill="${fill}" ${attrs}/>`;
}
function clip(id, shape) {
  return `<clipPath id="${id}">${shape}</clipPath>`;
}
const group = (attrs, layers) => `<g ${attrs}>${layers.join('')}</g>`;
const clipGroup = (id, ...layers) => group(`clip-path="url(#${id})"`, layers);
const gradient = (prefix, id, values) =>
  `<linearGradient id="${prefix}${id}" x2="0" y2="1">${values.map(([at, fill, opacity = 1]) =>
    `<stop offset="${at}" stop-color="${fill}" stop-opacity="${opacity}"/>`).join('')}</linearGradient>`;

function roofForms(prefix, building, roofType, trim, wall) {
  const {x, y, width, side, rise} = building;
  const right = x + width;
  const peak = x + width / 2;
  const slate = mix(trim, '#272d30', .79);
  const darkSlate = shade(slate, .47);
  let face;
  let sideFace;
  let joints;
  let gable = '';
  if (roofType === 'gable') {
    const high = y - 43;
    sideFace = `M${peak} ${high}L${peak + side} ${high + rise - 3}L${right + side + 9} ${y + rise + 3}L${right + 9} ${y + 5}z`;
    face = `M${x - 9} ${y + 5}l${width / 2 + 9} -48 ${width / 2 + 9} 48z`;
    joints = line(`M${x - 7} ${y + 4}L${peak} ${high + 4}l${width / 2 + 7} 44`, lighten(slate, .44), 1.9)
      + line(`M${peak} ${high}l${side} ${rise - 3}`, darkSlate, 2.5);
    gable = path(`M${x + 10} ${y + 2}L${peak} ${high + 10}L${right - 10} ${y + 2}z`, shade(wall, .21), `stroke="${darkSlate}" stroke-width="1.25"`)
      + line(`M${peak} ${high + 12}v29m-22 -13v13m44-13v13M${x + 12} ${y + 1}H${right - 12}`, darkSlate, 2.3)
      + rect(peak - 4.6, high + 20, 9.2, 14, '#252d30', `rx="1" stroke="${lighten(slate, .38)}" stroke-width="1"`)
      + line(`M${peak} ${high + 22}v10`, darkSlate, .71);
  } else if (roofType === 'hipped') {
    face = `M${x - 11} ${y + 5}l29 -33h${width - 40}l32 33z`;
    sideFace = `M${right - 22} ${y - 28}L${right - 22 + side} ${y - 32}L${right + side + 9} ${y + rise + 3}L${right + 10} ${y + 5}z`;
    joints = line(`M${x + 19} ${y - 28}h${width - 40}l${side + 3} -5`, lighten(slate, .34), 1.75);
  } else {
    face = `M${x - 8} ${y + 4}v-20h14v-6h20v-5h${width - 56}v5h20v6h20v20z`;
    sideFace = `M${right + 10} ${y - 16}l${side - 3} ${rise - 4}v22l-${side - 3} -${rise - 4}z`;
    joints = line(`M${x - 8} ${y - 14}h14v-6h20v-5h${width - 56}v5h20v6h20`, lighten(slate, .44), 1.3);
  }
  const tiles = [];
  for (let i = 0; i < 7; i++) {
    const ty = y - 40 + 7 * i;
    tiles.push(line(`M${x - 11} ${ty}h${width + 25}`, '#0d1517', .85, 'stroke-opacity=".44"'));
    for (let j = 0; j < Math.ceil(width / 8) + 3; j++) {
      const tx = x - 10 + j * 8 + (i % 2) * 4;
      tiles.push(line(`M${tx} ${ty}v7`, '#1e2224', .49, 'stroke-opacity=".63"'));
    }
  }
  return path(sideFace, darkSlate, `stroke="${outline}" stroke-width="1.3"`)
    + `<defs>${clip(prefix + 'roof', path(face, '#fff'))}</defs>`
    + path(face, slate, `stroke="${outline}" stroke-width="1.55" stroke-linejoin="round"`)
    + clipGroup(prefix + 'roof', rect(x - 12, y - 45, width + 29, 51, `url(#${prefix}eaves)`), ...tiles)
    + gable
    + joints
    + line(`M${x - 9} ${y + 6}H${right + 9}l${side - 1} ${rise - 1}`, darkSlate, 4.2, 'stroke-linecap="round"')
    + line(`M${x - 8} ${y + 5}H${right + 9}`, lighten(slate, .38), .9);
}

function stonewall(x, y, width, height, colour, kind) {
  const tiles = [];
  const brick = kind === 'brick';
  const rowSize = brick ? 7 : 10;
  for (let row = 0; row * rowSize < height; row++) {
    let cursor = x - (row % 2 ? 8 : 3);
    let column = 0;
    while (cursor < x + width) {
      const texture = (row * 17 + column * 11 + row * column * 3) % 13;
      const cell = brick ? 13 + texture % 4 : 17 + texture % 10;
      const tone = texture % 2 ? lighten(colour, texture / 64) : shade(colour, texture / 78);
      const top = y + row * rowSize;
      const bottom = top + rowSize - 1.05;
      tiles.push(rect(cursor + .45, top + .5, cell - 1, rowSize - 1, tone, 'rx=".55"'));
      tiles.push(line(`M${cursor + 1} ${top + 1.45}h${cell - 2.2}`, lighten(tone, .29), .44, 'stroke-opacity=".63"'));
      if (texture > 6) tiles.push(line(`M${cursor + 3} ${bottom - .75}l${cell * .38} -.4`, shade(tone, .36), .55, 'stroke-opacity=".45"'));
      cursor += cell;
      column++;
    }
  }
  return tiles.join('');
}

function body(prefix, b, style, front) {
  const {x, y, width, side, rise, threshold} = b;
  const right = x + width;
  const wall = front.colour;
  const sideShape = `M${right} ${y + 2}l${side} ${rise}v${threshold - y - 16 - rise}l-${side} 9z`;
  const frontWall = rect(x, y, width, threshold - y - 4, shade(wall, .20));
  const wallMarks = [];
  const sideMarks = [];
  if (style === 'sandstone' || style === 'brick') {
    wallMarks.push(stonewall(x, y, width, threshold - y - 5, wall, style));
    sideMarks.push(`<g transform="matrix(1 .29 0 1 0 -${right * .29})">${stonewall(right, y + 3, side + 12, threshold - y - 5, shade(wall, .35), style)}</g>`);
  } else {
    wallMarks.push(rect(x, y, width, threshold - y - 4, wall));
    for (let index = 0; index < 33; index++) {
      const sx = x + (index * 51 % width);
      const sy = y + 12 + (index * 29 % (threshold - y - 17));
      wallMarks.push(line(`M${sx} ${sy}l${4 + index % 10} -.7`, shade(wall, .13), .48));
    }
    if (style === 'timber') {
      const beam = shade(front.trim, .72);
      wallMarks.push(rect(x, 111, width, 7, beam), rect(x, 74, width, 4, beam),
        rect(x + 4, y + 1, 4, 113 - y, beam), rect(right - 9, y + 4, 4, 109 - y, beam),
        line(`M${x + 7} 111l23-34m${width - 60} 0 23 34M${x + width / 2} 80v32`, beam, 4),
        line(`M${x + 4} 114h${width - 8}`, lighten(beam, .34), .8));
    }
    for (let row = 0; row < 14; row++) {
      const yy = y + 13 + row * 10;
      sideMarks.push(line(`M${right} ${yy}l${side} ${rise * .68}`, shade(wall, .58), .74, 'stroke-opacity=".37"'));
    }
  }
  return `<defs>${clip(prefix + 'front', frontWall)}${clip(prefix + 'return', path(sideShape, '#fff'))}</defs>`
    + path(sideShape, shade(wall, .43), `stroke="${outline}" stroke-width="1.2"`)
    + clipGroup(prefix + 'return', ...sideMarks, rect(right, y, side + 3, threshold - y, `url(#${prefix}side)`))
    + frontWall
    + clipGroup(prefix + 'front', ...wallMarks, rect(x, y + 3, width, threshold - y, `url(#${prefix}wallshade)`))
    + line(`M${x} ${y + 4}V${threshold - 4}H${right}V${y + 4}`, outline, 1.25);
}

function ware(icon, cx, cy, scale = 1, fill = '#bba17a') {
  return group(`transform="translate(${cx} ${cy}) scale(${scale})" fill="${fill}" stroke="#372d24" stroke-width=".75" stroke-linejoin="round"`, [wares[icon] || '']);
}

function windowGrid(x, y, width, height, windowType, trim, prefix, id, open, display = false, waresList = []) {
  const wood = shade(trim, .5);
  const rows = [];
  if (windowType === 'sash') {
    for (const ratio of (display ? [.33, .67] : [.5])) rows.push(line(`M${x + width * ratio} ${y}v${height}`, wood, 1.8));
    rows.push(line(`M${x} ${y + height * .46}h${width}`, wood, 2.2));
  }
  if (windowType === 'leaded') {
    for (let dy = -width; dy < height + width; dy += 7) {
      rows.push(line(`M${x} ${y + dy}l${width} ${width}M${x} ${y + dy}l${width} -${width}`, wood, .6, 'stroke-opacity=".81"'));
    }
    rows.push(line(`M${x + width * .5} ${y}v${height}m-${width * .5} -${height * .34}h${width}`, wood, 1.45));
  }
  if (windowType === 'plate') rows.push(line(`M${x} ${y + height * .22}h${width}`, wood, 2.15));
  const glazing = rect(x, y, width, height, `url(#${prefix}${open ? display ? 'shopglass' : 'dayglass' : 'darkglass'})`);
  const displayWares = waresList.map((icon, index) => ware(icon, x + width * (index + 1) / (waresList.length + 1), y + height - 10, display ? 1.22 : .58, index % 2 ? '#d0a88c' : '#b49366'));
  const interior = display && open ? group('', [
    rect(x + 1, y + height - 8, width - 2, 5, '#574333'),
    ...displayWares,
    line(`M${x} ${y + height - 8}h${width}`, '#8f6c4d', 1),
  ]) : '';
  const shape = `M${x - 4} ${y - 4}h${width + 8}v${height + 8}h-${width + 8}z`;
  return path(shape, wood, `stroke="${outline}" stroke-width="1"`)
    + rect(x - 2, y - 2, width + 4, height + 4, trim)
    + `<defs>${clip(prefix + id, rect(x, y, width, height, '#fff'))}</defs>`
    + clipGroup(prefix + id, glazing, interior,
      path(`M${x} ${y + 1}h${width * .68}l-${width * .45} ${height}h-${width * .24}z`, '#f6e5bf', 'opacity=".15"'),
      line(`M${x + width * .1} ${y + 1}h${width * .63}`, '#ebd7ad', .85, 'stroke-opacity=".47"'),
      ...rows,
      rect(x, y, width, Math.max(3, height * .12), `url(#${prefix}localshade)`))
    + line(`M${x - 4} ${y + height + 4}h${width + 8}`, lighten(trim, .31), 1.35)
    + rect(x - 5, y + height + 4.5, width + 10, 1.6, wood);
}

function closedWindow(x, y, width, height, trim, front) {
  const finish = front.shutterColour || trim;
  const border = shade(finish, .43);
  if (front.closed === 'shutters') {
    return rect(x, y, width, height, finish, `stroke="${border}" stroke-width="1.6"`)
      + line(`M${x + width / 2} ${y}v${height}`, border, 1.5)
      + Array.from({length: 8}, (_, row) => line(`M${x + 1} ${y + 4 + row * (height - 2) / 8}h${width - 2}`, border, .82)).join('')
      + ellipse(x + width / 2, y + height * .62, 1.2, 1.2, metal);
  }
  if (front.closed === 'curtains') {
    const curtain = front.curtainColour || '#745158';
    return path(`M${x + 1} ${y + 1}h${width / 2 - 2}l-4 ${height - 2}h-${width / 2 - 6}zM${x + width - 1} ${y + 1}h-${width / 2 - 2}l4 ${height - 2}h${width / 2 - 6}z`, curtain)
      + line(`M${x + 5} ${y + 1}v${height - 2}M${x + width - 5} ${y + 1}v${height - 2}`, shade(curtain, .45), .8);
  }
  if (front.closed === 'boards') {
    return path(`M${x - 2} ${y + 6}l${width + 4} 11v7l-${width + 4} -11zm0 ${height * .58}l${width + 4} -10v7l-${width + 4} 10z`,
      '#8f7355', `stroke="${outline}" stroke-width=".7"`);
  }
  return '';
}

function door(prefix, x, width, threshold, entry, trim, open) {
  const top = 145;
  const base = threshold - 5;
  const height = base - top;
  const wood = shade(trim, .42);
  const isArch = entry === 'arch';
  const doubled = entry === 'double';
  const doorPath = (margin, end) => {
    const left = x + margin;
    const w = width - margin * 2;
    const upper = top + margin;
    return isArch
      ? `M${left} ${end}V${upper + 11}q0 -11 ${w / 2} -11t${w / 2} 11v${end - upper - 11}z`
      : `M${left} ${end}V${upper}h${w}v${end - upper}z`;
  };
  const panels = [];
  const count = doubled ? 8 : 5;
  for (let i = 0; i < count; i++) {
    const px = x + 3 + i * (width - 5) / count;
    panels.push(rect(px, top + 2, (width - 5) / count, height - 3, i % 2 ? wood : shade(wood, .16)));
    panels.push(line(`M${px + 1} ${top + 6}v${height - 9}`, lighten(wood, .26), .55, 'stroke-opacity=".53"'));
  }
  if (!doubled) {
    const wx = x + 8;
    const wy = top + 13;
    const ww = width - 16;
    panels.push(rect(wx - 1, wy - 1, ww + 2, 17, outline, 'rx="1"'));
    panels.push(rect(wx, wy, ww, 15, `url(#${prefix}${open ? 'dayglass' : 'darkglass'})`));
    panels.push(line(`M${wx + ww / 2} ${wy}v15M${wx} ${wy + 8}h${ww}`, wood, 1.25));
  }
  panels.push(line(`M${x} ${base - 11}h${width}`, shade(wood, .42), 2));
  if (doubled) panels.push(line(`M${x + width / 2} ${top}v${height}`, outline, 2.2), line(`M${x + width / 2 - 3} ${base - 26}v6m6 -6v6`, metal, 1.3));
  else panels.push(ellipse(x + width - 9, base - 21, 1.7, 1.7, metal, `stroke="${outline}" stroke-width=".45"`));
  return path(doorPath(-2.5, base + 2), lighten(trim, .2), `stroke="${outline}" stroke-width="1.05"`)
    + path(doorPath(1.6, base), recess)
    + `<defs>${clip(prefix + 'door', path(doorPath(2.6, base - .65), '#fff'))}</defs>`
    + clipGroup(prefix + 'door', ...panels, rect(x, top, width, height / 2, `url(#${prefix}localshade)`))
    + path(`M${x - 5} ${base + 1}h${width + 9}l4 3h-${width + 16}z`, '#918a75', `stroke="${outline}" stroke-width=".6"`)
    + rect(x - 7, base + 4, width + 13, 2.7, '#6d655a');
}

function signage(prefix, building, front, trim) {
  const {x, width} = building;
  const base = shade(trim, .46);
  const name = front.words || 'Shop';
  const size = [...name].length > 17 ? 6.8 : [...name].length > 13 ? 8 : 9.4;
  if (front.sign === 'banner') {
    return path(`M${x + 10} 122h${width - 20}l-6 6 6 8H${x + 10}l6-8z`, trim, `stroke="${shade(trim, .55)}"`)
      + line(`M${x + 16} 124h${width - 32}`, lighten(trim, .47), .6)
      + `<text x="${x + width / 2}" y="131.9" fill="#fff0cc" font-family="Georgia,serif" font-weight="600" font-size="${size}" text-anchor="middle">${txt(name)}</text>`;
  }
  if (front.sign === 'hang') {
    const px = x - 13;
    return line(`M${x + 8} 120h-25q-5 0-5 4m19-4 5-6`, '#3b362a', 1.3, 'stroke-linecap="round"')
      + line(`M${px - 6} 121v5m12-5v5`, '#474031', .85)
      + rect(px - 9, 126, 18, 17, base, `rx="2.2" stroke="${outline}" stroke-width=".75"`)
      + rect(px - 7, 128, 14, 13, trim, `rx="1.5" stroke="${metal}" stroke-width=".6"`)
      + ware(front.icon, px, 136.5, .79, '#e0bb80')
      + `<text x="${x + width / 2}" y="131.5" fill="#f6e6c1" font-family="Georgia,serif" font-weight="600" font-size="${size}" text-anchor="middle">${txt(name)}</text>`;
  }
  return rect(x + 12, 120, width - 24, 16, base, `rx="1.4" stroke="${outline}" stroke-width=".9"`)
    + rect(x + 14, 122, width - 28, 12, trim, `rx="1" stroke="${lighten(trim, .60)}" stroke-width=".6"`)
    + rect(x + 15, 123, width - 30, 10, `url(#${prefix}localshade)`)
    + `<text x="${x + width / 2}" y="131.3" fill="#f5e6bf" font-family="Georgia,serif" font-weight="600" font-size="${size}" text-anchor="middle">${txt(name)}</text>`;
}

function awning(x, width, trim, type) {
  if (type === 'none') return '';
  const count = 9;
  const cloth = [];
  for (let i = 0; i < count; i++) {
    const start = x + width * i / count;
    const span = width / count;
    const colour = type === 'stripe' && i % 2 ? '#c5ad8c' : trim;
    cloth.push(path(`M${start} 137h${span}l1 10q-${span / 2} 4-${span} 0z`, colour));
    cloth.push(line(`M${start + .5} 139l1 7`, shade(colour, .36), .47, 'stroke-opacity=".5"'));
  }
  return path(`M${x - 2} 135h${width + 4}v4h-${width + 4}z`, shade(trim, .45))
    + cloth.join('')
    + line(`M${x} 138h${width}`, lighten(trim, .35), .68);
}

function fixtures(p, building, architecture, front, open, trim) {
  const {x, width, display, threshold, street} = building;
  const wallDark = shade(trim, .6);
  const lowerHeight = threshold - 122;
  const traits = [];
  traits.push(rect(x + 1, 117, width - 2, lowerHeight, shade(trim, .18)));
  traits.push(rect(x, 116.5, width + 1, 3.2, wallDark), line(`M${x + 1} 117h${width - 1}`, lighten(trim, .47), 1), rect(x + 1, 136, width - 2, 4, wallDark));
  traits.push(rect(x + 4, 143, 3, lowerHeight - 24, trim), rect(x + width - 8, 143, 3, lowerHeight - 24, trim));
  for (let i = 0; i < building.upper.length; i++) {
    const [wx, ww] = building.upper[i];
    traits.push(windowGrid(wx, 82, ww, 23, architecture.windows, lighten(trim, .14), p, 'upper-' + i, open));
  }
  const [wx, ww] = display;
  const wy = 150;
  const wh = 37;
  traits.push(windowGrid(wx, wy, ww, wh, architecture.windows, trim, p, 'shop', open, true, front.wares));
  traits.push(rect(wx - 4, 192, ww + 8, threshold - 199, trim, `stroke="${wallDark}" stroke-width="1"`));
  traits.push(line(`M${wx} 194h${ww}v${threshold - 202}h-${ww}z`, lighten(trim, .33), .75));
  if (!open) traits.push(closedWindow(wx, wy, ww, wh, trim, front));
  traits.push(door(p, ...building.door, threshold, architecture.entry, trim, open));
  if (!open && front.closed === 'board') {
    const cx = building.door[0] + building.door[1] / 2;
    traits.push(line(`M${cx} 163l-13 7m13-7 13 7`, outline, .8),
      rect(cx - 16, 170, 32, 11, '#d7c49c', `rx=".7" stroke="${outline}" stroke-width=".75"`),
      `<text x="${cx}" y="177.6" font-family="Georgia,serif" font-size="4.1" text-anchor="middle" fill="#342f25">${txt(front.closedNote || 'Closed')}</text>`);
  }
  const lampX = x + width - 13;
  if (front.lamp) {
    if (open) traits.push(ellipse(lampX, 157, 11.5, 15, `url(#${p}lamp)`));
    traits.push(line(`M${lampX + 4} 147q-4-4-6 0v3`, outline, 1.35),
      path(`M${lampX - 4} 151l4-3 4 3-1 8h-6z`, '#312c23', 'stroke="#241f19" stroke-width=".85"'),
      rect(lampX - 2, 152.5, 4, 4.8, open ? '#e5b56b' : '#525450'),
      line(`M${lampX - 3} 159h6`, '#706356', .7));
  }
  traits.push(signage(p, building, front, trim));
  traits.push(awning(...building.awning, front.awningColour || trim, front.awning));
  if (street === 'wharf') {
    traits.push(path(`M${x - 5} ${threshold}h${width + 13}l11 10h-${width + 33}z`, '#807564', `stroke="${outline}" stroke-width=".95"`),
      line(`M${x - 3} ${threshold + 3}h${width + 12}m-90 3h74`, '#ad9f87', .8),
      rect(x - 3, threshold - 3, 5, 14, '#605548'), rect(x + width + 9, threshold - 6, 5, 16, '#665945'));
  } else {
    traits.push(path(`M${x - 7} ${threshold - 2}h${width + 17}l11 5h-${width + 35}z`, '#8c7f6a', `stroke="${outline}" stroke-width=".8"`),
      line(`M${x - 2} ${threshold - 1}h${width + 11}`, '#b5a58c', .72));
  }
  if (street === 'corner') {
    const px = x + width + 11;
    traits.push(path(`M${px} ${threshold - 11}v-10l13-4 8 4v10l-8 4z`, '#6f5340', `stroke="${outline}" stroke-width=".9"`),
      path(`M${px} ${threshold - 21}l13 4 8-4-8-4z`, '#95775b'),
      line(`M${px + 13} ${threshold - 18}v10m-11-13 8 11m-8-1 8-6`, '#b09573', .65, 'stroke-opacity=".8"'),
      line(`M${x + width + 15} 114v82`, '#554f43', 2.5),
      line(`M${x + width + 16} 114v82`, '#998b73', .55, 'stroke-opacity=".9"'));
  }
  return traits.join('');
}

export function drawStorefront(input, {id = 'facade', open = true} = {}) {
  const model = normalizeDesign(input);
  const {front, architecture} = model;
  const b = footprints[architecture.layout];
  const trim = front.trim || '#694f43';
  const p = 'sf-' + String(id).replace(/[^\w-]/g, '') + '-';
  const defs = [
    gradient(p, 'eaves', [[0, '#d4ceb8', .31], [.44, '#7f857f', .0], [1, '#060a0a', .49]]),
    gradient(p, 'wallshade', [[0, '#2b211a', .49], [.16, '#2a1e15', 0], [.54, '#4c3229', .16], [1, '#352621', .3]]),
    gradient(p, 'side', [[0, '#18171d', .54], [.21, '#160e1b', .14], [1, '#1e1721', .26]]),
    gradient(p, 'shopglass', [[0, '#775e45'], [.52, '#b89c70'], [1, '#805c44']]),
    gradient(p, 'dayglass', [[0, '#567276'], [.52, '#526869'], [1, '#34494c']]),
    gradient(p, 'darkglass', [[0, '#353e41'], [1, '#252c30']]),
    gradient(p, 'localshade', [[0, '#20180e', .5], [1, '#20180e', 0]]),
    `<radialGradient id="${p}ground"><stop stop-color="#191815" stop-opacity=".43"/><stop offset="1" stop-color="#191815" stop-opacity="0"/></radialGradient>`,
    `<radialGradient id="${p}lamp"><stop stop-color="#efc678" stop-opacity=".69"/><stop offset="1" stop-color="#efc678" stop-opacity="0"/></radialGradient>`,
  ].join('');
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 240 236" width="240" height="236" role="img" aria-label="${txt(front.words || 'Storefront')}, ${open ? 'open' : 'closed'}">
    <defs>${defs}</defs>
    ${ellipse(122, 220, 113, 10.3, `url(#${p}ground)`)}
    ${body(p, b, architecture.masonry, front)}
    ${roofForms(p, b, architecture.roof, trim, front.colour)}
    ${fixtures(p, b, architecture, front, open, trim)}
  </svg>`;
}
