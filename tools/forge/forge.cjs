#!/usr/bin/env node
// forge frames <page> --n 90 --fps 30 --w 960 --h 540 --out dir [--from 0] [--every 1] [--canvas]
// Steps a page that exposes window.FORGE.frame(i, fps) one frame at a time and
// saves each as a PNG, so what is saved does not depend on how fast this
// machine draws. --canvas saves the canvas pixels alone, with their alpha.
// <page> is a full address, or a path inside the repository (such as
// tools/forge/lab/index.html?demo=heal), which is then served from here for
// the length of the run. README.md beside this file lists every switch.
const { chromium } = require('playwright');
const fs = require('fs'), path = require('path'), http = require('http');
const TYPES = { '.html': 'text/html', '.js': 'application/javascript', '.cjs': 'application/javascript', '.json': 'application/json', '.css': 'text/css', '.webp': 'image/webp', '.png': 'image/png', '.svg': 'image/svg+xml', '.woff2': 'font/woff2' };
// Serves one folder to this machine only, and nothing above it.
function serve(root) {
  return new Promise(ok => {
    const s = http.createServer((q, r) => {
      let file; try { file = path.join(root, path.normalize(decodeURIComponent(q.url.split('?')[0]))); } catch (e) { r.writeHead(400); r.end(); return; }
      if (!file.startsWith(root + path.sep) || !fs.existsSync(file) || fs.statSync(file).isDirectory()) { r.writeHead(404); r.end(); return; }
      r.writeHead(200, { 'Content-Type': TYPES[path.extname(file)] || 'application/octet-stream' }); fs.createReadStream(file).pipe(r);
    });
    s.listen(0, '127.0.0.1', () => ok(s));
  });
}
function arg(name, d) { const i = process.argv.indexOf('--' + name); return i < 0 ? d : (process.argv[i + 1] && !process.argv[i + 1].startsWith('--') ? process.argv[i + 1] : true); }
(async () => {
  const cmd = process.argv[2]; let url = process.argv[3], server = null;
  if (cmd !== 'frames' || !url) { console.error('usage: forge frames <url> --n N --fps F --w W --h H --out DIR'); process.exit(2); }
  const n = +arg('n', 60), fps = +arg('fps', 30), w = +arg('w', 960), h = +arg('h', 540), out = arg('out', 'out/frames');
  const jump = !!arg('jump', false), clock = !!arg('clock', false), sel = arg('clip', ''), from = +arg('from', 0), every = +arg('every', 1), canvasOnly = !!arg('canvas', false), warm = +arg('warm', 0);
  fs.mkdirSync(out, { recursive: true });
  if (!/^https?:/.test(url)) { server = await serve(path.resolve(String(arg('root', path.join(__dirname, '..', '..'))))); url = 'http://127.0.0.1:' + server.address().port + '/' + url.replace(/^\//, ''); }
  const b = await chromium.launch({ args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist', '--allow-file-access-from-files'] });
  const p = await b.newPage({ viewport: { width: w, height: h } });
  const errs = [];
  p.on('pageerror', e => errs.push(String(e))); p.on('console', m => { if (m.type() === 'error') errs.push(m.text()); });
  if (clock) await p.clock.install({ time: 0 });
  await p.goto(url);
  if (!clock) {
    await p.waitForFunction('window.FORGE', null, { timeout: 15000 }).catch(() => {});
    if (errs.length) { console.error(errs.join('\n')); await b.close(); process.exit(1); }
    await p.evaluate(() => window.FORGE.ready);
  } else {
    // Installed alone, the stepped clock still runs with the wall clock, so a slow machine would skip ahead. Hold it once the page is up.
    await p.waitForLoadState('networkidle');
    await p.clock.pauseAt(await p.evaluate(() => Date.now()) + 1000);
  }
  const shot = sel ? p.locator(sel) : p;
  // --pointer x0,y0,x1,y1,f0,f1 sweeps the pointer across the clip between two frames; --click f:selector presses something at a frame.
  const ptr = arg('pointer', '') ? String(arg('pointer')).split(',').map(Number) : null;
  const clicks = String(arg('click', '') || '').split(';').filter(Boolean).map(c => [+c.split(':')[0], c.slice(c.indexOf(':') + 1)]);
  const t0 = Date.now(); let saved = 0;
  for (let i = jump ? from : 0; i < from + n; i++) {
    for (const c of clicks) if (c[0] === i) await p.click(c[1]);
    if (ptr && i >= ptr[4] && i <= ptr[5]) {
      const box = await shot.boundingBox ? await shot.boundingBox() : { x: 0, y: 0, width: w, height: h };
      const k = (i - ptr[4]) / Math.max(1, ptr[5] - ptr[4]), wob = Math.sin(k * Math.PI * 6) * 0.06;
      await p.mouse.move(box.x + box.width * (ptr[0] + (ptr[2] - ptr[0]) * k), box.y + box.height * (ptr[1] + (ptr[3] - ptr[1]) * k + wob));
    }
    if (clock) await p.clock.runFor(1000 / fps); else await p.evaluate(([i, fps]) => window.FORGE.frame(i, fps), [i - warm, fps]);
    if (i < from || (i - from) % every) continue;
    const file = path.join(out, 'f' + String(saved++).padStart(4, '0') + '.png');
    if (canvasOnly) {
      const data = await p.evaluate(() => (window.FORGE.canvas || document.querySelector('canvas')).toDataURL('image/png'));
      fs.writeFileSync(file, Buffer.from(data.split(',')[1], 'base64'));
    } else await shot.screenshot({ path: file });
  }
  if (errs.length) console.error(errs.join('\n'));
  console.log(JSON.stringify({ saved, out, seconds: (Date.now() - t0) / 1000 }));
  await b.close(); if (server) server.close();
  if (errs.length) process.exit(1);
})();
