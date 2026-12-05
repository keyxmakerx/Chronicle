/**
 * shop_storefront_architecture.js -- draws a storefront built from parts.
 *
 * The owner picks a footprint, roof, windows, door, walls and a rooftop
 * feature; the rest (colours, sign, awning, wares, lamp, closed look) are the
 * ShopFront's common settings. Every value is from a fixed list mirrored in
 * internal/plugins/armory/shop_front_model.go (test/js/shop_storefront.test.mjs
 * fails on drift), so a saved storefront can only ever pick shapes drawn here.
 * Text is escaped. The output keeps the street's hooks: .glass, .lampglow,
 * .flame, .closer.c-* and .c-bar. Drawn facades and the classic front stay in
 * shop_storefront.js.
 */
(function () {
'use strict';

const LISTS = Object.freeze({
  layout: Object.freeze(['market', 'canal', 'corner']),
  roof: Object.freeze(['hipped', 'gable', 'parapet']),
  windows: Object.freeze(['sash', 'leaded', 'plate']),
  entry: Object.freeze(['arch', 'square', 'double']),
  masonry: Object.freeze(['sandstone', 'brick', 'limewash', 'timber']),
  // feature is optional on the wire ("" or absent means none).
  feature: Object.freeze(['', 'chimney', 'bell', 'glasshouse', 'flags', 'steam']),
});
const REQUIRED = ['layout', 'roof', 'windows', 'entry', 'masonry'];

const DEFAULTS = {
  market: {roof: 'hipped', windows: 'sash', entry: 'arch', masonry: 'sandstone'},
  canal: {roof: 'gable', windows: 'leaded', entry: 'square', masonry: 'timber'},
  corner: {roof: 'parapet', windows: 'plate', entry: 'double', masonry: 'brick'},
};

/* clean returns a checked copy, or null when anything is missing, unknown or
   extra: a half-valid structure falls back to the classic front rather than
   drawing a guess. */
function clean(value) {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return null;
  const keys = Object.keys(value);
  if (keys.some(k => !Object.prototype.hasOwnProperty.call(LISTS, k))) return null;
  const architecture = {};
  for (const key of REQUIRED) {
    if (!LISTS[key].includes(value[key])) return null;
    architecture[key] = value[key];
  }
  const feature = value.feature == null ? '' : value.feature;
  if (!LISTS.feature.includes(feature)) return null;
  if (feature) architecture.feature = feature;
  return architecture;
}

function defaults(layout) {
  return LISTS.layout.includes(layout) ? {layout, ...DEFAULTS[layout]} : null;
}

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
      const beam = shade(front.trim || '#694f43', .72);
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

function windowGrid(x, y, width, height, windowType, trim, prefix, id, display = false, waresList = []) {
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
  const darkGlass = rect(x, y, width, height, `url(#${prefix}darkglass)`);
  const glazing = rect(x, y, width, height, `url(#${prefix}${display ? 'shopglass' : 'dayglass'})`);
  const displayWares = waresList.map((icon, index) => ware(icon, x + width * (index + 1) / (waresList.length + 1), y + height - 10, display ? 1.22 : .58, index % 2 ? '#d0a88c' : '#b49366'));
  const interior = display ? group('', [
    rect(x + 1, y + height - 8, width - 2, 5, '#574333'),
    ...displayWares,
    line(`M${x} ${y + height - 8}h${width}`, '#8f6c4d', 1),
  ]) : '';
  const shape = `M${x - 4} ${y - 4}h${width + 8}v${height + 8}h-${width + 8}z`;
  return path(shape, wood, `stroke="${outline}" stroke-width="1"`)
    + rect(x - 2, y - 2, width + 4, height + 4, trim)
    + `<defs>${clip(prefix + id, rect(x, y, width, height, '#fff'))}</defs>`
    + clipGroup(prefix + id, darkGlass, group('class="glass"', [glazing, interior]),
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
    return group('class="closer c-shutters"', [
      rect(x, y, width, height, finish, `stroke="${border}" stroke-width="1.6"`),
      line(`M${x + width / 2} ${y}v${height}`, border, 1.5),
      ...Array.from({length: 8}, (_, row) => line(`M${x + 1} ${y + 4 + row * (height - 2) / 8}h${width - 2}`, border, .82)),
      ellipse(x + width / 2, y + height * .62, 1.2, 1.2, metal),
    ]);
  }
  if (front.closed === 'curtains') {
    const curtain = front.curtainColour || '#745158';
    return group('class="closer c-curtL"', [
      path(`M${x + 1} ${y + 1}h${width / 2 - 2}l-4 ${height - 2}h-${width / 2 - 6}z`, curtain),
      line(`M${x + 5} ${y + 1}v${height - 2}`, shade(curtain, .45), .8),
    ]) + group('class="closer c-curtR"', [
      path(`M${x + width - 1} ${y + 1}h-${width / 2 - 2}l4 ${height - 2}h${width / 2 - 6}z`, curtain),
      line(`M${x + width - 5} ${y + 1}v${height - 2}`, shade(curtain, .45), .8),
    ]);
  }
  if (front.closed === 'boards') {
    return path(`M${x - 2} ${y + 6}l${width + 4} 11v7l-${width + 4} -11zm0 ${height * .58}l${width + 4} -10v7l-${width + 4} 10z`,
      '#8f7355', `class="closer c-boards" stroke="${outline}" stroke-width=".7"`);
  }
  return '';
}

function door(prefix, x, width, threshold, entry, trim) {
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
    panels.push(rect(wx, wy, ww, 15, `url(#${prefix}darkglass)`));
    panels.push(rect(wx, wy, ww, 15, `url(#${prefix}dayglass)`, 'class="glass"'));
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

/* fitText sets a sign's words in a serif that shrinks with length, and
   squeezes them into the space only when even the smallest size would
   overflow, so a long name never runs off its board. */
function fitText(text, cx, y, room, big, small, fill, extra = '') {
  const n = [...text].length || 1;
  const size = Math.max(small, Math.min(big, room / (n * .56)));
  const squeeze = n * size * .56 > room ? ` textLength="${room}" lengthAdjust="spacingAndGlyphs"` : '';
  return `<text x="${cx}" y="${y}" fill="${fill}" font-family="Spectral,Georgia,serif" font-weight="700" font-size="${size.toFixed(1)}" text-anchor="middle"${squeeze} ${extra}>${txt(text)}</text>`;
}

/* carvedBoard is the fascia sign the newer sign kinds share: a moulded board
   on two scrolled corbels, with gilt letters. */
function carvedBoard(prefix, building, front, trim) {
  const {x, width} = building;
  const name = front.words || front.name || 'Shop';
  const left = x + 9;
  const w = width - 18;
  const gold = '#e8c77e';
  const ground = shade(trim, .55);
  const corbel = cx => path(`M${cx - 3} 119h6v5q0 6-3 9-3-3-3-9z`, shade(trim, .35), `stroke="${outline}" stroke-width=".6"`);
  return corbel(left + 2) + corbel(left + w - 2)
    + path(`M${left} 119h${w}l2 2v13l-2 2H${left}l-2-2v-13z`, ground, `stroke="${outline}" stroke-width=".9"`)
    + rect(left + 3, 121.5, w - 6, 12, 'none', `stroke="${gold}" stroke-width=".7" rx="1.2"`)
    + rect(left + 3.5, 122, w - 7, 4, `url(#${prefix}localshade)`)
    + fitText(name, x + width / 2, 131.3, w - 14, 10.5, 6.5, gold, `stroke="${shade(ground, .5)}" stroke-width=".35" paint-order="stroke"`);
}

/* tradeSign hangs the sign's picture, large and gilded, from an iron bracket
   at the corner: the old trade sign a passer-by reads before the name. */
const WARE_TOP = {bottle: 10, sword: 13, scroll: 6, gem: 7, bread: 5, shield: 8, hammer: 8, herb: 8};
function tradeSign(building, front) {
  const {x} = building;
  const icon = front.icon || 'bottle';
  const hx = Math.max(14, x - 10);
  const iron = '#2d2a26';
  const scale = 2.1;
  return line(`M${x + 5} 98H${hx - 7}`, iron, 2.2, 'stroke-linecap="round"')
    + line(`M${x + 5} 110L${hx + 6} 98M${x + 1} 104q-7 1-9-5`, iron, 1.2, 'stroke-linecap="round" fill="none"')
    + path(`M${hx - 9} 98q-3-4 1-6 3 0 2 3`, 'none', `stroke="${iron}" stroke-width="1.2"`)
    + rect(x + 3, 95, 4, 18, iron, 'rx="1"')
    + line(`M${hx} 99v5`, '#3c372f', 1)
    // The herb is drawn in lines, so it takes the gilt as its stroke.
    + (icon === 'herb'
      ? group(`transform="translate(${hx} ${104 + WARE_TOP.herb * scale}) scale(${scale})" fill="none" stroke="#d9b166" stroke-width="1.6" stroke-linecap="round"`, [wares.herb])
      : ware(icon, hx, 104 + WARE_TOP[icon] * scale, scale, '#d9b166'));
}

/* windowWords is gilt lettering across the top of the display window. */
function windowWords(building, front) {
  const [wx, ww] = building.display;
  const name = front.words || front.name || 'Shop';
  return fitText(name, wx + ww / 2, 163, ww - 6, 11, 6, '#f6dc96', 'stroke="#2e1d0c" stroke-width="1.6" stroke-linejoin="round" paint-order="stroke"')
    + line(`M${wx + ww * .22} 166.5h${ww * .56}`, '#f0d48a', .9);
}

function signage(prefix, building, front, trim) {
  const {x, width} = building;
  const base = shade(trim, .46);
  const name = front.words || front.name || 'Shop';
  const room = width - 34;
  if (front.sign === 'carved') return carvedBoard(prefix, building, front, trim);
  if (front.sign === 'trade') return carvedBoard(prefix, building, front, trim) + tradeSign(building, front);
  if (front.sign === 'lettered') {
    return fitText(name, x + width / 2, 132, width - 20, 12, 7, '#ecd08f', `stroke="${shade(front.colour, .7)}" stroke-width=".6" paint-order="stroke"`)
      + line(`M${x + width / 2 - 18} 135.2h36`, '#e2c47f', .8);
  }
  if (front.sign === 'window') return '';
  if (front.sign === 'banner') {
    return path(`M${x + 10} 122h${width - 20}l-6 6 6 8H${x + 10}l6-8z`, trim, `stroke="${shade(trim, .55)}"`)
      + line(`M${x + 16} 124h${width - 32}`, lighten(trim, .47), .6)
      + fitText(name, x + width / 2, 131.9, room, 9.4, 6, '#fff0cc');
  }
  if (front.sign === 'hang') {
    const px = x - 13;
    return line(`M${x + 8} 120h-25q-5 0-5 4m19-4 5-6`, '#3b362a', 1.3, 'stroke-linecap="round"')
      + line(`M${px - 6} 121v5m12-5v5`, '#474031', .85)
      + rect(px - 9, 126, 18, 17, base, `rx="2.2" stroke="${outline}" stroke-width=".75"`)
      + rect(px - 7, 128, 14, 13, trim, `rx="1.5" stroke="${metal}" stroke-width=".6"`)
      + ware(front.icon, px, 136.5, .79, '#e0bb80')
      + fitText(name, x + width / 2, 131.5, room, 9.4, 6, '#f6e6c1');
  }
  return rect(x + 12, 120, width - 24, 16, base, `rx="1.4" stroke="${outline}" stroke-width=".9"`)
    + rect(x + 14, 122, width - 28, 12, trim, `rx="1" stroke="${lighten(trim, .60)}" stroke-width=".6"`)
    + rect(x + 15, 123, width - 30, 10, `url(#${prefix}localshade)`)
    + fitText(name, x + width / 2, 131.3, room, 9.4, 6, '#f5e6bf');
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

function fixtures(p, building, architecture, front, trim) {
  const {x, width, display, threshold, street} = building;
  const wallDark = shade(trim, .6);
  const lowerHeight = threshold - 122;
  const traits = [];
  traits.push(rect(x + 1, 117, width - 2, lowerHeight, shade(trim, .18)));
  traits.push(rect(x, 116.5, width + 1, 3.2, wallDark), line(`M${x + 1} 117h${width - 1}`, lighten(trim, .47), 1), rect(x + 1, 136, width - 2, 4, wallDark));
  traits.push(rect(x + 4, 143, 3, lowerHeight - 24, trim), rect(x + width - 8, 143, 3, lowerHeight - 24, trim));
  for (let i = 0; i < building.upper.length; i++) {
    const [wx, ww] = building.upper[i];
    traits.push(windowGrid(wx, 82, ww, 23, architecture.windows, lighten(trim, .14), p, 'upper-' + i));
  }
  const [wx, ww] = display;
  const wy = 150;
  const wh = 37;
  traits.push(windowGrid(wx, wy, ww, wh, architecture.windows, trim, p, 'shop', true, front.wares));
  if (front.sign === 'window') traits.push(windowWords(building, front));
  traits.push(rect(wx - 4, 192, ww + 8, threshold - 199, trim, `stroke="${wallDark}" stroke-width="1"`));
  traits.push(line(`M${wx} 194h${ww}v${threshold - 202}h-${ww}z`, lighten(trim, .33), .75));
  traits.push(closedWindow(wx, wy, ww, wh, trim, front));
  traits.push(door(p, ...building.door, threshold, architecture.entry, trim));
  if (front.closed === 'board') {
    const cx = building.door[0] + building.door[1] / 2;
    traits.push(group('class="closer c-board"', [
      line(`M${cx} 161l-16 7m16-7 16 7`, outline, .8),
      rect(cx - 21, 168, 42, 14, '#e6d6b0', `rx=".8" stroke="${outline}" stroke-width=".75"`),
      fitText(front.closedNote || 'Closed', cx, 177.8, 36, 7.5, 4.5, '#342f25'),
    ]));
  }
  const lampX = x + width - 13;
  if (front.lamp) {
    traits.push(ellipse(lampX, 157, 11.5, 15, `url(#${p}lamp)`, 'class="lampglow"'));
    traits.push(line(`M${lampX + 4} 147q-4-4-6 0v3`, outline, 1.35),
      path(`M${lampX - 4} 151l4-3 4 3-1 8h-6z`, '#312c23', 'stroke="#241f19" stroke-width=".85"'),
      rect(lampX - 2, 152.5, 4, 4.8, '#525450'),
      rect(lampX - 1.5, 153.25, 3, 4, '#e5b56b', 'class="flame" rx="1"'),
      line(`M${lampX - 3} 159h6`, '#706356', .7));
  }
  const [doorX, doorWidth] = building.door;
  const center = doorX + doorWidth / 2;
  traits.push(group('class="c-bar"', [
    rect(doorX - 4, 186, doorWidth + 8, 7, '#5b4028', `rx="1" stroke="${outline}" stroke-width=".75"`),
    line(`M${doorX - 3} 187h${doorWidth + 6}`, '#b09671', .8),
    rect(center - 19, 166, 38, 13, '#f1e3c4', `rx=".8" stroke="#8a2424" stroke-width="1"`),
    fitText((front.refuseNote || 'No trade').slice(0, 18), center, 175.2, 32, 7.5, 4.5, '#8a2424'),
  ]));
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

/* roofTop is where a rooftop feature stands: the ridge's centre and height
   for each roof shape. */
function roofY(b, roofType, px) {
  const {x, y, width} = b;
  if (roofType === 'gable') return y - 43 + Math.abs(px - (x + width / 2)) * 48 / (width / 2 + 9);
  return roofTop(b, roofType).top;
}
function roofTop(b, roofType) {
  const {x, y, width} = b;
  if (roofType === 'gable') return {cx: x + width / 2, top: y - 43, span: 10};
  if (roofType === 'hipped') return {cx: x + width / 2, top: y - 28, span: width - 46};
  return {cx: x + width / 2, top: y - 27, span: width - 60};
}

/* chimney stands behind the roof, so it is drawn first. */
function chimney(b, front) {
  const {x, y, width} = b;
  const cx = x + width * .74;
  const brick = shade(front.colour, .38);
  return rect(cx - 7, y - 52, 14, 52, brick, `stroke="${outline}" stroke-width="1.1"`)
    + line(`M${cx - 7} ${y - 44}h14M${cx - 7} ${y - 36}h14M${cx} ${y - 52}v8M${cx - 3} ${y - 44}v8M${cx + 3} ${y - 36}v8`, shade(brick, .4), .6)
    + rect(cx - 9.5, y - 56, 19, 5, shade(brick, .3), `stroke="${outline}" stroke-width="1"`)
    + rect(cx - 4, y - 61, 8, 6, '#6f5a49', `stroke="${outline}" stroke-width=".8"`);
}

/* rooftop draws the features that sit on or above the roof. */
function rooftop(p, b, roofType, feature, front, trim) {
  const {cx, top, span} = roofTop(b, roofType);
  const iron = '#2d2a26';
  if (feature === 'bell') {
    const base = top + 2;
    const cap = shade(trim, .3);
    return rect(cx - 10, base - 4, 20, 5, shade(front.colour, .3), `stroke="${outline}" stroke-width=".9"`)
      + line(`M${cx - 8} ${base - 4}v-12M${cx + 8} ${base - 4}v-12`, iron, 2)
      + path(`M${cx - 6} ${base - 6}q0-7 6-7t6 7z`, '#c99a45', `stroke="${outline}" stroke-width=".7"`)
      + ellipse(cx, base - 5.5, 1.3, 1.3, '#7a5a24')
      + path(`M${cx - 12} ${base - 15}h24l-12-9z`, cap, `stroke="${outline}" stroke-width="1"`)
      + line(`M${cx} ${base - 24}v-4`, iron, 1);
  }
  if (feature === 'glasshouse') {
    const w = Math.max(44, Math.min(span + 30, b.width * .62));
    const left = cx - w / 2;
    const base = top + 3;
    const h = 20;
    const frame = shade(trim, .35);
    const panes = [];
    for (let i = 1; i < 5; i++) panes.push(`M${left + w * i / 5} ${base}v-${h}`);
    return path(`M${left} ${base}v-${h}l${w / 2} -11 ${w / 2} 11v${h}z`, '#2a3436', `stroke="${outline}" stroke-width="1"`)
      + path(`M${left} ${base}v-${h}l${w / 2} -11 ${w / 2} 11v${h}z`, `url(#${p}shopglass)`, 'class="glass" opacity=".9"')
      + line(panes.join('') + `M${left} ${base - h}h${w}M${left} ${base - h / 2}h${w}M${cx} ${base - h - 11}v${h + 11}`, frame, 1.1)
      + line(`M${left + 4} ${base - 4}q${w * .15} -12 ${w * .3} 0M${cx + 4} ${base - 4}q${w * .12} -10 ${w * .24} 0`, '#5f7a4e', 1, 'stroke-opacity=".8"')
      + path(`M${left - 2} ${base}h${w + 4}v3h-${w + 4}z`, frame, `stroke="${outline}" stroke-width=".7"`);
  }
  if (feature === 'flags') {
    const poles = roofType === 'gable' ? [cx - 30, cx, cx + 30] : [cx - span / 2 + 4, cx, cx + span / 2 - 4];
    const colours = [front.awningColour || trim, trim, lighten(trim, .35)];
    return poles.map((px, i) => {
      const h = i === 1 ? 26 : 19;
      const foot = roofY(b, roofType, px) + 1;
      return line(`M${px} ${foot}v-${h}`, iron, 1.1)
        + path(`M${px} ${foot - h}l12 3.5-12 3.5z`, colours[i % 3], `stroke="${shade(colours[i % 3], .5)}" stroke-width=".5"`);
    }).join('');
  }
  if (feature === 'steam') {
    const vents = roofType === 'gable' ? [cx - 22, cx + 22] : [cx - span / 3, cx, cx + span / 3];
    return vents.map((vx, i) => {
      const vy = roofY(b, roofType, vx);
      return rect(vx - 3.5, vy - 7, 7, 8, shade(trim, .4), `stroke="${outline}" stroke-width=".8"`)
        + line(`M${vx} ${vy - 8}q-6 -6 0 -12t0 -12${i % 2 ? 'q5 -5 1 -8' : 'q-4 -4 0 -7'}`, '#f3efe6', 3.2, 'stroke-opacity=".28" stroke-linecap="round"')
        + line(`M${vx} ${vy - 8}q-6 -6 0 -12t0 -12${i % 2 ? 'q5 -5 1 -8' : 'q-4 -4 0 -7'}`, '#ffffff', 1.3, 'stroke-opacity=".6" stroke-linecap="round"');
    }).join('');
  }
  return '';
}

// Called with a sanitized ShopFront and the storefront renderer's unique ID.
function draw(front, id) {
  const {architecture} = front;
  const b = footprints[architecture.layout];
  const trim = front.trim || '#694f43';
  const p = 'sfa-' + id + '-';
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
  // The group sets the building on the street's ground line, as the drawn
  // facades and the classic front stand.
  return `<svg viewBox="0 0 240 236" role="img" aria-label="${txt((front.name || front.words || 'Shop') + ' storefront')}"><defs>${defs}</defs><g transform="translate(0 11)">${ellipse(122, 220, 113, 10.3, `url(#${p}ground)`)}${architecture.feature === 'chimney' ? chimney(b, front) : ''}${body(p, b, architecture.masonry, front)}${roofForms(p, b, architecture.roof, trim, front.colour)}${rooftop(p, b, architecture.roof, architecture.feature, front, trim)}${fixtures(p, b, architecture, front, trim)}</g></svg>`;
}

/* PRESETS are starting points in the storefront designer. Picking one fills
   in the building, colours, sign and closed look; the owner then changes
   anything. The ten with `replaces` rebuild the drawn facades of the same
   name from parts, so a shop that uses one can switch to a version it can
   change. They start with the trade sign; words, wares and the closed note
   stay the shop's own. */
function preset(id, name, replaces, architecture, front) {
  return Object.freeze({id, name, replaces, architecture: Object.freeze(architecture), front: Object.freeze({
    lamp: true, closed: 'shutters', awning: 'none', shutterColour: front.trim, ...front})});
}
const PRESETS = Object.freeze([
  preset('market-bakery', 'Market bakery', '', {layout: 'market', roof: 'hipped', windows: 'sash', entry: 'arch', masonry: 'sandstone'},
    {colour: '#a68562', trim: '#75463d', awning: 'stripe', awningColour: '#713f3b', sign: 'board', icon: 'bread'}),
  preset('canal-apothecary', 'Canal apothecary', '', {layout: 'canal', roof: 'gable', windows: 'leaded', entry: 'square', masonry: 'timber'},
    {colour: '#a59b76', trim: '#375d52', sign: 'hang', icon: 'herb'}),
  preset('corner-ironmonger', 'Corner ironmonger', '', {layout: 'corner', roof: 'parapet', windows: 'plate', entry: 'double', masonry: 'brick'},
    {colour: '#985d52', trim: '#365e6a', awning: 'plain', awningColour: '#415b65', sign: 'board', icon: 'hammer'}),
  preset('bridgekeeper-s-kitchen', 'Bridgekeeper’s Kitchen', 'bridgekeeper-s-kitchen',
    {layout: 'market', roof: 'gable', windows: 'leaded', entry: 'arch', masonry: 'sandstone', feature: 'chimney'},
    {colour: '#b5a287', trim: '#4e6053', sign: 'trade', icon: 'bread'}),
  preset('flood-bell-station', 'Flood Bell Station', 'flood-bell-station',
    {layout: 'canal', roof: 'gable', windows: 'leaded', entry: 'arch', masonry: 'sandstone', feature: 'bell'},
    {colour: '#8e9c98', trim: '#4e6a66', sign: 'trade', icon: 'scroll'}),
  preset('night-parcel-office', 'Night Parcel Office', 'night-parcel-office',
    {layout: 'corner', roof: 'parapet', windows: 'plate', entry: 'square', masonry: 'brick'},
    {colour: '#8a7a70', trim: '#3d5a5a', awning: 'plain', awningColour: '#3f6b4f', sign: 'trade', icon: 'scroll'}),
  preset('quiet-foundry', 'Quiet Foundry', 'quiet-foundry',
    {layout: 'market', roof: 'gable', windows: 'sash', entry: 'arch', masonry: 'sandstone', feature: 'chimney'},
    {colour: '#7f8577', trim: '#4f5a4c', sign: 'trade', icon: 'hammer', closed: 'boards'}),
  preset('rooftop-seed-bank', 'Rooftop Seed Bank', 'rooftop-seed-bank',
    {layout: 'corner', roof: 'parapet', windows: 'sash', entry: 'square', masonry: 'limewash', feature: 'glasshouse'},
    {colour: '#a9bfa0', trim: '#4f6b55', sign: 'trade', icon: 'herb'}),
  preset('salt-archive', 'Salt Archive', 'salt-archive',
    {layout: 'market', roof: 'hipped', windows: 'leaded', entry: 'arch', masonry: 'limewash'},
    {colour: '#c8c2a4', trim: '#3f5d58', sign: 'trade', icon: 'scroll', closed: 'curtains', curtainColour: '#3f5d58'}),
  preset('shutter-theatre', 'Shutter Theatre', 'shutter-theatre',
    {layout: 'corner', roof: 'parapet', windows: 'plate', entry: 'double', masonry: 'timber', feature: 'flags'},
    {colour: '#8f6f7a', trim: '#5a3448', awning: 'stripe', awningColour: '#2f5d50', sign: 'trade', icon: 'scroll', closed: 'curtains', curtainColour: '#6d2338'}),
  preset('skyline-survey-house', 'Skyline Survey House', 'skyline-survey-house',
    {layout: 'canal', roof: 'parapet', windows: 'plate', entry: 'square', masonry: 'limewash', feature: 'flags'},
    {colour: '#9db3ab', trim: '#3f6460', sign: 'trade', icon: 'gem'}),
  preset('the-returning-well', 'The Returning Well', 'the-returning-well',
    {layout: 'canal', roof: 'hipped', windows: 'sash', entry: 'arch', masonry: 'timber'},
    {colour: '#8fa39a', trim: '#4d6a5d', sign: 'trade', icon: 'bottle'}),
  preset('threefold-bathhouse', 'Threefold Bathhouse', 'threefold-bathhouse',
    {layout: 'market', roof: 'gable', windows: 'leaded', entry: 'arch', masonry: 'limewash', feature: 'steam'},
    {colour: '#b7c2b5', trim: '#567070', sign: 'trade', icon: 'bottle'}),
]);

/* applyPreset returns the front with the preset's look laid over it. */
function applyPreset(front, id) {
  const p = PRESETS.find(x => x.id === id);
  if (!p) return null;
  const out = {...front, ...p.front, facade: '', architecture: {...p.architecture}};
  for (const k of ['shutterColour', 'curtainColour', 'awningColour']) if (!(k in p.front)) out[k] = front[k] || '';
  return out;
}

window.ChronicleStorefrontArchitecture = {LISTS, PRESETS, SIGNS: Object.freeze(['carved', 'trade', 'lettered', 'window']), clean, defaults, applyPreset, draw};
})();
