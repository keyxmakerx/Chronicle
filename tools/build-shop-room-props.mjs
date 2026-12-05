// Builds static/js/widgets/shop_room_parts_buildings.js from the ten room
// props in chatgpt/from-chatgpt/fifty-asset-ideas/assets/buildings. Only plain
// drawing elements with a fixed attribute list pass (tools/_svg-allowlist.mjs);
// anything else stops the build. Each prop was drawn in a 1200 x 700 room
// inside one translated group; the build measures the drawing so the room can
// stand each piece on its feet at the spot it picks.
import { readFileSync, writeFileSync, readdirSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { readTags, allow, writeTags, wraps } from './_svg-allowlist.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const src = join(root, 'chatgpt/from-chatgpt/fifty-asset-ideas/assets/buildings');
const ALLOWED = new Set(['svg', 'g', 'path', 'rect', 'circle', 'ellipse']);
const ATTRS = new Set(['xmlns', 'viewBox', 'width', 'height', 'role', 'aria-label', 'id', 'transform', 'd', 'fill', 'stroke', 'stroke-width', 'stroke-linejoin', 'stroke-linecap',
  'opacity', 'x', 'y', 'rx', 'ry', 'cx', 'cy', 'r', 'stroke-dasharray', 'fill-opacity', 'stroke-opacity']);
const SAFE_LABEL = /^[A-Za-z0-9 ,.-]+$/;
const noUrl = (k, v) => !/url\(/i.test(v);

// The extent of a path: every end and control point, which bounds the curves
// these drawings use closely enough to stand a piece on its feet.
function pathBox(slug, d, add) {
  const parts = d.match(/[A-Za-z]|[+-]?(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?/gi) || [];
  const ARGS = { M: 2, L: 2, H: 1, V: 1, Q: 4, T: 2, C: 6, S: 4, Z: 0 };
  let x = 0, y = 0, sx = 0, sy = 0, cmd = '', i = 0;
  while (i < parts.length) {
    if (/[A-Za-z]/.test(parts[i])) { cmd = parts[i++]; if (!(cmd.toUpperCase() in ARGS)) throw new Error(`${slug}: path command ${cmd} is not measured`); }
    const C = cmd.toUpperCase(), rel = cmd !== C, n = ARGS[C];
    if (C === 'Z') {
      x = sx; y = sy; add(x, y);
      // Z takes no numbers, so a number after it would never be consumed.
      if (i < parts.length && !/[A-Za-z]/.test(parts[i])) throw new Error(`${slug}: a number follows Z`);
      continue;
    }
    const v = parts.slice(i, i + n).map(Number); i += n;
    if (v.length < n || v.some(Number.isNaN)) throw new Error(`${slug}: path data ends early`);
    if (C === 'H') x = rel ? x + v[0] : v[0];
    else if (C === 'V') y = rel ? y + v[0] : v[0];
    else {
      for (let k = 0; k < n; k += 2) add(rel ? x + v[k] : v[k], rel ? y + v[k + 1] : v[k + 1]);
      x = rel ? x + v[n - 2] : v[n - 2]; y = rel ? y + v[n - 1] : v[n - 1];
    }
    add(x, y);
    if (C === 'M') { sx = x; sy = y; cmd = rel ? 'l' : 'L'; }
  }
}

function measure(slug, tags) {
  let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
  const add = (x, y) => { x0 = Math.min(x0, x); y0 = Math.min(y0, y); x1 = Math.max(x1, x); y1 = Math.max(y1, y); };
  const a = (t) => Object.fromEntries(t.attrs.map(([k, v]) => [k, Number(v)]));
  for (const t of tags) {
    if (t.close) continue;
    const v = a(t);
    if (t.name === 'rect') { add(v.x || 0, v.y || 0); add((v.x || 0) + v.width, (v.y || 0) + v.height); }
    else if (t.name === 'circle') { add(v.cx - v.r, v.cy - v.r); add(v.cx + v.r, v.cy + v.r); }
    else if (t.name === 'ellipse') { add(v.cx - v.rx, v.cy - v.ry); add(v.cx + v.rx, v.cy + v.ry); }
    else if (t.name === 'path') pathBox(slug, t.attrs.find(([k]) => k === 'd')[1], add);
  }
  if (!(x1 > x0 && y1 > y0)) throw new Error(`${slug}: nothing to measure`);
  return [x0, y0, x1 - x0, y1 - y0].map((n) => Math.round(n));
}

const props = {};
for (const slug of readdirSync(src).sort()) {
  const tags = readTags(slug, readFileSync(join(src, slug, 'room-prop.svg'), 'utf8').trim());
  allow(slug, tags, ALLOWED, ATTRS, noUrl);
  const label = (tags[0].attrs.find(([k]) => k === 'aria-label') || [])[1] || '';
  if (!wraps(tags, 'svg') || !SAFE_LABEL.test(label)) throw new Error(`${slug}: not a single labelled svg`);
  const body = tags.slice(1, -1).map((t) => ({ ...t, attrs: t.attrs.filter(([k]) => k !== 'id') }));
  if (body.some((t) => t.name === 'svg' || t.attrs.some(([k]) => k === 'role' || k === 'aria-label' || k === 'viewBox' || k === 'xmlns'))) throw new Error(`${slug}: attributes of the svg itself inside the drawing`);
  // One translated group holds the whole drawing; nothing inside it moves again.
  const move = wraps(body, 'g') && /^translate\((-?[\d.]+)[ ,](-?[\d.]+)\)$/.exec((body[0].attrs.find(([k]) => k === 'transform') || [])[1] || '');
  if (!move || body.slice(1).some((t) => t.attrs.some(([k]) => k === 'transform'))) throw new Error(`${slug}: the drawing is not one translated group`);
  const [bx, by, bw, bh] = measure(slug, body.slice(1, -1));
  props[slug] = { label, body: writeTags(body), box: [bx + Number(move[1]), by + Number(move[2]), bw, bh] };
}
const js = `/**
 * shop_room_parts_buildings.js -- ten drawn room pieces, one for each of the
 * drawn storefronts (shop_facades.js). Generated by
 * tools/build-shop-room-props.mjs from the ChatGPT exchange buildings; the
 * build allows only plain drawing elements. A parts pack for the counter room
 * (shop_room_counter.js): it loads after the other packs and adds its pieces
 * to the room's own tables, so they are drawn, saved and shared like any
 * other prop. The armory's list (shop_room_validate.go) names the same pieces.
 * Each piece stands on its feet at the spot the room gives it, at a size that
 * fits under a window; box is its drawing's extent in the artist's room.
 */
(function () {
  'use strict';
  var K = window.ShopRoomCounter && window.ShopRoomCounter.kit;
  if (!K || !K.n5prop) return;
  var SIZE = 0.5;
  var PIECES = ${JSON.stringify(props)};
  Object.keys(PIECES).forEach(function (name) {
    var piece = PIECES[name], b = piece.box;
    K.n5prop(name, 'piece', 'back');
    K.PROP_AT[name].h = Math.round(b[3] * SIZE);
    K.PROPS[name] = function (t, p) {
      return '<g class="src-nohit" role="img" aria-label="' + piece.label + '" transform="translate(' + p.x + ' ' + p.y + ') scale(' + SIZE + ') translate(' + -(b[0] + b[2] / 2) + ' ' + -(b[1] + b[3]) + ')">' + piece.body + '</g>';
    };
  });
})();
`;
writeFileSync(join(root, 'static/js/widgets/shop_room_parts_buildings.js'), js);
console.log(Object.keys(props).length + ' room props', JSON.stringify(Object.fromEntries(Object.entries(props).map(([k, v]) => [k, v.box]))));
