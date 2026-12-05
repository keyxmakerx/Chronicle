import {createRequire} from 'node:module';
import {readFile, writeFile} from 'node:fs/promises';
import assert from 'node:assert/strict';

const {chromium} = createRequire(import.meta.url)('playwright');
const browser = await chromium.launch({executablePath:'/usr/bin/chromium', headless:true, args:['--no-sandbox']});
const page = await browser.newPage({viewport:{width:960,height:540}, deviceScaleFactor:1});
const errors = [];
page.on('pageerror', err => errors.push(String(err)));
await page.setContent('<style>body{margin:0}canvas{width:960px;display:block}</style><canvas id="a"></canvas><canvas id="b"></canvas>');
await page.evaluate(() => {
  Object.defineProperty(window, 'requestAnimationFrame', {value: undefined});
  Object.defineProperty(window, 'ResizeObserver', {value: undefined});
});
await page.addScriptTag({path:'stage-upstream.js'});
await page.evaluate(() => { window.Stock = ItemLookFX; });
await page.addScriptTag({path:'stage-fixture.js'});
const scene = (await readFile('item-scene.mjs', 'utf8')).replace(/^export /gm, '');
const fixture = (await readFile('fixture-module.mjs', 'utf8')).replace(/^import .*?\n/m, '').replace(/^export /gm, '');
await page.addScriptTag({content:scene + '\n' + fixture});

const report = await page.evaluate(() => {
  const a = document.querySelector('#a');
  const b = document.querySelector('#b');
  const original = new Stock.Stage(a);
  const stage = new ItemLookFX.Stage(b);
  const look = {color:'#82e6d9',light:0,motif:'none',spots:{}};
  const thing = {name:'Receiver Cage',kind:'picture',target:'dummy'};
  original.set(thing, look);
  stage.set(thing, look);
  original.frame(0);
  stage.frame(0);
  const legacySame = a.toDataURL() === b.toDataURL();
  const toWorld = (x, y) => ({x:270 + (x - 120) / 2.4 * 1.45, y:290 + (y - 100) / 2.4 * 1.45});
  const sample = point => [...stage.g.getImageData(Math.round(point.x), Math.round(point.y), 1, 1).data];
  const delta = (first, second) => first.slice(0, 3).reduce((result, value, i) => result + Math.abs(value - second[i]), 0);
  const art = fixtureArt();
  const region = {rib:toWorld(82,101), aperture:toWorld(112,101), outside:toWorld(214,101)};
  const render = (profile, emit, pixels = region, motion='full') => {
    document.documentElement.dataset.motion = motion;
    stage.opts.itemScene = createItemScene(profile, emit);
    stage.t = 0;
    stage.play('idle');
    stage.frame(0);
    return Object.fromEntries(Object.entries(pixels).map(([key, pos])=>[key, sample(pos)]));
  };
  const plain = render(art, () => null);
  const passes = {};
  for (const pass of ['rear','inside','front']) {
    const draw = render(art, () => ({motes:Object.values(region).map(pos=>({...pos,plane:pass,k:1,c:'#ff7733',radius:12}))}));
    passes[pass] = Object.fromEntries(Object.keys(plain).map(key=>[key, delta(plain[key], draw[key])]));
  }
  const emit = side => () => ({lights:[{x:270 + side * 59, y:270, c:'#63ffe0', k:.84}]});
  const points = {left:toWorld(54,104),right:toWorld(184,104),groundLeft:{x:211,y:400},groundRight:{x:329,y:400}};
  const leftControl = render({...art,receivers:[]},emit(-1),points);
  const rightControl = render({...art,receivers:[]},emit(1),points);
  const left = render(art,emit(-1),points);
  const leftFrame = b.toDataURL().split(',')[1];
  const right = render(art,emit(1),points);
  const rightFrame = b.toDataURL().split(',')[1];
  const off = render(art,emit(1),points,'off');
  const offControl = render(art,() => null,points,'off');
  return {
    legacySame,
    passes,
    leftReceiver: delta(left.left,leftControl.left),
    leftUnlitSide: delta(left.right,leftControl.right),
    rightReceiver: delta(right.right,rightControl.right),
    rightUnlitSide: delta(right.left,rightControl.left),
    floorChange: delta(left.groundLeft,right.groundLeft),
    offMatch: JSON.stringify(off) === JSON.stringify(offControl),
    malformedFallback: createItemScene({...art,display:[-30,20]}, () => null) === null,
    leftFrame,rightFrame,
  };
});

const {leftFrame, rightFrame, ...checks} = report;
assert(checks.legacySame);
assert.deepEqual(checks.passes.rear.rib, 0);
assert(checks.passes.rear.aperture > 30);
assert.deepEqual(checks.passes.inside.rib, 0);
assert(checks.passes.inside.aperture > 30);
assert.deepEqual(checks.passes.inside.outside, 0);
assert(checks.passes.front.rib > 30);
assert(checks.leftReceiver > 35 && checks.leftUnlitSide < 5);
assert(checks.rightReceiver > 35 && checks.rightUnlitSide < 5);
assert(checks.floorChange > 18);
assert(checks.offMatch);
assert(checks.malformedFallback);
assert.deepEqual(errors,[]);
await writeFile('left-light.png', Buffer.from(leftFrame, 'base64'));
await writeFile('right-light.png', Buffer.from(rightFrame, 'base64'));
console.log(JSON.stringify(checks, null, 2));
await browser.close();
