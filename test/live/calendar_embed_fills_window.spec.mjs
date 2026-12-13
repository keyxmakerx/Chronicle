// calendar_embed_fills_window.spec.mjs — the calendar in an outside app's
// window (Foundry's Calendar window) fills the window edge to edge and
// scrolls as one page: no rounded card with its own frame inside the window,
// and only one scrollbar.
//
// RUN: tools/live-checks.sh test/live/calendar_embed_fills_window.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { person, newCampaign, enableAddons, done, picture, repoRoot, BASE } from './_live.mjs';

after(done);

test('the calendar fills an outside app\'s window and scrolls once', async () => {
  const owner = await person({ tag: 'own', name: 'Mara Vell' });
  const { page } = owner;
  const cid = await newCampaign(owner, 'Window Calendar');
  await enableAddons(owner, cid, '*');
  const file = readFileSync(join(repoRoot, 'internal/plugins/calendar/presets/imperial.json'), 'utf8');
  const made = await page.evaluate(async ({ cid, text }) => {
    const form = new FormData();
    form.append('file', new File([text], 'calendar.json', { type: 'application/json' }));
    const res = await Chronicle.apiFetch(`/campaigns/${cid}/calendars/import`, { method: 'POST', body: form });
    return res.status;
  }, { cid, text: file });
  assert.equal(made, 201, `importing the calendar answered ${made}`);
  const grant = await owner.api(`/campaigns/${cid}/notes/allow-app`, { method: 'POST', body: { origin: BASE } });
  assert.equal(grant.status, 201, `allowing the app answered ${grant.status}`);

  // A stand-in for Foundry's Calendar window: the embed page framed at the
  // window's size, given its grant by the parent once it says it is ready.
  await page.goto(`${BASE}/healthz`);
  await page.evaluate(({ src, token }) => new Promise((resolve) => {
    document.documentElement.innerHTML = '<body style="margin:0;background:#222"></body>';
    const frame = document.createElement('iframe');
    frame.style.cssText = 'width:960px;height:760px;border:0;display:block';
    window.addEventListener('message', (e) => {
      if (e.data?.type !== 'chronicle:embed-ready') return;
      frame.contentWindow.postMessage({ type: 'chronicle:notes-token', token }, '*');
      resolve();
    });
    frame.src = src;
    document.body.appendChild(frame);
  }), { src: `${BASE}/embed/campaigns/${cid}/notes/calendar`, token: grant.body.token });
  const frame = page.frames().find((f) => f.url().includes('/notes/calendar'));
  await frame.waitForSelector('.cal-v5 .cal .day');
  await page.waitForTimeout(800);
  await picture(page, 'calendar-embed-window');

  const look = await frame.evaluate(() => {
    const cal = document.querySelector('.cal-v5 .cal');
    const s = getComputedStyle(cal);
    const box = cal.getBoundingClientRect();
    // Every element that scrolls its content vertically right now.
    const scrollers = [document.scrollingElement, ...document.querySelectorAll('body *')].filter((el) => {
      if (el.scrollHeight <= el.clientHeight + 1) return false;
      if (el === document.scrollingElement) return true;
      const o = getComputedStyle(el).overflowY;
      return (o === 'auto' || o === 'scroll') && el.getClientRects().length > 0 && getComputedStyle(el).visibility !== 'hidden';
    }).map((el) => el.id || el.className || el.tagName);
    return { radius: s.borderTopLeftRadius, border: s.borderTopWidth, left: box.left, right: innerWidth - box.right, top: box.top, scrollers };
  });
  assert.equal(look.radius, '0px', 'the calendar has no rounded card corners in the window');
  assert.equal(look.border, '0px', 'the calendar has no card edge in the window');
  assert.ok(look.left <= 1 && look.right <= 1 && look.top <= 1, `the calendar reaches the window's edges: ${JSON.stringify(look)}`);
  assert.ok(look.scrollers.length <= 1, `one scroll at most: ${JSON.stringify(look.scrollers)}`);
  owner.assertClean();
});
