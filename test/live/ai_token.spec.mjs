// ai_token.spec.mjs — a connected AI asks for a creature's or NPC's token,
// and the owner reviews and applies it in the AI panel (Chronicle#3095).
//
// Covers: the AI's request is refused with a reason for a page with no
// picture; a good one waits in the panel, where the row shows the page's
// picture and the token drawn with the token maker's frames, small, and
// larger on click; Apply draws, uploads and saves the token, which the page
// then has, still, with the AI's frame and colour.
// Needs a person: the look of the token at the table (Foundry).
//
// RUN: tools/live-checks.sh test/live/ai_token.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, newPage, done, picture } from './_live.mjs';

after(done);

async function makeKey(owner, cid) {
  const { page } = owner;
  await owner.go(`/campaigns/${cid}/ai`);
  await page.getByRole('radio', { name: /Look and ask for changes/ }).click();
  await page.getByRole('button', { name: 'Make a key', exact: true }).last().click();
  await page.locator('.aic-key').waitFor();
  const [addr, key] = await page.locator('.aic-copy code').allInnerTexts();
  const rpc = async (method, params) => {
    const r = await fetch(addr, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + key, Accept: 'application/json, text/event-stream' },
      body: JSON.stringify({ jsonrpc: '2.0', id: 1, method, params }),
    });
    return r.json();
  };
  await rpc('initialize', { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 'Claude Code', version: '1' } });
  return async (name, args) => {
    const j = await rpc('tools/call', { name, arguments: args });
    const res = j.result;
    return { isError: !!(res && res.isError) || !!j.error, out: res ? res.content.map((c) => c.text).join('\n') : j.error.message };
  };
}

// A generated goblin, so the check needs no file.
async function givePicture(owner, cid, eid) {
  return owner.page.evaluate(async ({ cid, eid }) => {
    const c = document.createElement('canvas'); c.width = c.height = 400;
    const x = c.getContext('2d');
    x.fillStyle = '#2c3418'; x.fillRect(0, 0, 400, 400);
    x.fillStyle = '#7d9b45'; x.beginPath(); x.ellipse(200, 200, 80, 90, 0, 0, 7); x.fill();
    x.fillStyle = '#f2d23c'; x.beginPath(); x.arc(172, 190, 11, 0, 7); x.arc(228, 190, 11, 0, 7); x.fill();
    x.fillStyle = '#4a3a22'; x.fillRect(90, 300, 220, 100);
    const blob = await new Promise((r) => c.toBlob(r, 'image/png'));
    const fd = new FormData(); fd.append('file', blob, 'goblin.png'); fd.append('usage_type', 'entity_image'); fd.append('campaign_id', cid); fd.append('entity_id', eid);
    const media = await (await Chronicle.apiFetch('/media/upload', { method: 'POST', body: fd })).json();
    const set = await Chronicle.apiFetch(`/campaigns/${cid}/entities/${eid}/image`, { method: 'PUT', body: { image_path: media.id } });
    return set.status;
  }, { cid, eid });
}

const fields = (owner, cid, eid) => owner.page.evaluate(async ({ cid, eid }) =>
  (await (await Chronicle.apiFetch(`/campaigns/${cid}/entities/${eid}/fields`)).json()).fields_data || {}, { cid, eid });

test('the AI asks for a token; the owner sees it small, then large, and Apply saves it', async () => {
  const owner = await person({ tag: 'aitoken', name: 'Token Owner' });
  const { page } = owner;
  const cid = await newCampaign(owner, 'AI Tokens');
  const eid = await newPage(owner, cid, 'Character', 'Goblin Sneak');
  await newPage(owner, cid, 'Character', 'Dire Wolf');
  await owner.go(`/campaigns/${cid}/entities/${eid}`);
  assert.equal(await givePicture(owner, cid, eid), 200);
  const call = await makeKey(owner, cid);

  // A page without a picture is refused at once, with the reason.
  const bad = await call('ask_for_changes', { summary: 'Token for the wolf', changes: '---\nkind: token\npage: Dire Wolf\nframe: granite\n---\n' });
  assert.ok(bad.isError, 'a token for a page with no picture was accepted');
  assert.match(bad.out, /has no picture yet/);

  const sent = await call('ask_for_changes', { summary: 'A token for the goblin', changes: '---\nkind: token\npage: Goblin Sneak\nframe: rustiron\ncolour: green\n---\n' });
  assert.ok(!sent.isError, sent.out);

  await owner.go(`/campaigns/${cid}/ai`);
  await page.locator('[data-ai-open]').first().click();
  await page.locator('#ai-panel.is-open').waitFor();
  const card = page.locator('#ai-panel section.aic-request');
  await card.getByRole('button', { name: 'Review' }).click();
  const row = card.locator('.air-row[data-ai-token]');
  await row.waitFor();
  assert.match(await row.innerText(), /Rusted iron frame, green/);
  await row.locator('.air-token-small.is-ready').waitFor({ timeout: 60000 });
  await picture(page, 'ai-token-row', { check: '#3095', about: 'A token row in the AI panel: the picture and the token, small', locator: row });

  // Click opens the pair larger over the panel; Escape closes it.
  await row.locator('[data-token-open]').click();
  const big = page.locator('.air-tokencard.is-in');
  await big.waitFor();
  await page.waitForTimeout(400);
  await picture(page, 'ai-token-zoom', { check: '#3095', about: 'The token row opened larger', locator: page.locator('#ai-panel') });
  await page.keyboard.press('Escape');
  await page.locator('.air-tokencard.is-in').waitFor({ state: 'detached' }).catch(() => {});
  assert.equal(await page.locator('.air-tokencard.is-in').count(), 0, 'Escape left the card open');
  assert.equal(await page.locator('#ai-panel.is-open').count(), 1, 'Escape closed the whole panel');

  await card.getByRole('button', { name: 'Apply' }).click();
  await page.locator('#ai-panel .aic-done').waitFor({ timeout: 60000 });
  assert.match(await page.locator('#ai-panel .aic-done-line').innerText(), /Made 1 of 1 change/);

  const f = await fields(owner, cid, eid);
  assert.match(f.token_image || '', /^[0-9a-f-]{36}$/, 'the page has no token after Apply');
  assert.equal(f.token_motion, 'still');
  assert.equal(f.token_framing && f.token_framing.frame, 'rustiron');
  assert.equal(f.token_framing && f.token_framing.colour, '#3c9a4a');
  owner.assertClean();
});

// A picture the AI app sends to a one-time drop link, drawn in the page so
// the check needs no file.
async function dropPicture(owner, url) {
  return owner.page.evaluate(async (url) => {
    const c = document.createElement('canvas'); c.width = c.height = 400;
    const x = c.getContext('2d');
    x.fillStyle = '#1d2733'; x.fillRect(0, 0, 400, 400);
    x.fillStyle = '#8a8f96'; x.beginPath(); x.moveTo(110, 300); x.lineTo(200, 90); x.lineTo(290, 300); x.fill();
    x.fillStyle = '#e8c547'; x.beginPath(); x.arc(170, 200, 10, 0, 7); x.arc(230, 200, 10, 0, 7); x.fill();
    const blob = await new Promise((r) => c.toBlob(r, 'image/png'));
    const r = await fetch(url, { method: 'POST', headers: { 'Content-Type': 'image/png' }, body: blob });
    return { status: r.status, body: await r.json() };
  }, url);
}

test('the AI brings a picture: a private link is refused, a drop link becomes the page picture and token', async () => {
  const owner = await person({ tag: 'aibring', name: 'Bring Owner' });
  const { page } = owner;
  const cid = await newCampaign(owner, 'AI Pictures');
  const eid = await newPage(owner, cid, 'Character', 'Dire Wolf');
  const call = await makeKey(owner, cid);

  const inside = await call('bring_picture', { link: 'https://127.0.0.1/wolf.png' });
  assert.ok(inside.isError, 'fetched a picture from this machine');
  assert.match(inside.out, /public internet/);

  const drop = await call('bring_picture', {});
  assert.ok(!drop.isError, drop.out);
  const url = (drop.out.match(/https?:\/\/\S+\/api\/ai\/drop\/[A-Za-z0-9_-]+/) || [])[0];
  assert.ok(url, 'no drop link in: ' + drop.out);
  const sent = await dropPicture(owner, url);
  assert.equal(sent.status, 200, JSON.stringify(sent.body));
  const id = sent.body.picture;
  assert.match(id, /^[0-9a-f-]{36}$/);
  assert.equal((await dropPicture(owner, url)).status, 404, 'the drop link took a second picture');

  // A picture over the site's general 2 MB request cap still gets through:
  // the drop route has its own, up to 10 MB.
  const drop2 = await call('bring_picture', {});
  const url2 = (drop2.out.match(/https?:\/\/\S+\/api\/ai\/drop\/[A-Za-z0-9_-]+/) || [])[0];
  const bigSent = await owner.page.evaluate(async (url) => {
    const c = document.createElement('canvas'); c.width = c.height = 1100;
    const x = c.getContext('2d'); const img = x.createImageData(1100, 1100);
    for (let i = 0; i < img.data.length; i++) img.data[i] = (Math.random() * 256) | 0;
    x.putImageData(img, 0, 0);
    const blob = await new Promise((r) => c.toBlob(r, 'image/png'));
    const r = await fetch(url, { method: 'POST', headers: { 'Content-Type': 'image/png' }, body: blob });
    return { size: blob.size, status: r.status, text: await r.text() };
  }, url2);
  assert.ok(bigSent.size > 2 << 20, 'the test picture is not over 2 MB: ' + bigSent.size);
  assert.equal(bigSent.status, 200, bigSent.text);

  const listed = await call('list_pictures', {});
  assert.ok(listed.out.includes(id), 'list_pictures does not list the dropped picture');

  const asked = await call('ask_for_changes', { summary: 'A picture and token for the wolf', changes: `---\nkind: token\npage: Dire Wolf\npicture: ${id}\nframe: granite\n---\n` });
  assert.ok(!asked.isError, asked.out);

  await owner.go(`/campaigns/${cid}/ai`);
  await page.locator('[data-ai-open]').first().click();
  await page.locator('#ai-panel.is-open').waitFor();
  const card = page.locator('#ai-panel section.aic-request');
  await card.getByRole('button', { name: 'Review' }).click();
  const row = card.locator('.air-row[data-ai-token]');
  await row.waitFor();
  assert.match(await row.innerText(), /a picture your AI app sent/);
  await row.locator('.air-token-small.is-ready').waitFor({ timeout: 60000 });
  await picture(page, 'ai-token-dropped', { check: '#3095', about: 'A token row for a picture the AI app sent', locator: row });

  await card.getByRole('button', { name: 'Apply' }).click();
  await page.locator('#ai-panel .aic-done').waitFor({ timeout: 60000 });
  assert.match(await page.locator('#ai-panel .aic-done-line').innerText(), /Made 1 of 1 change/);

  const f = await fields(owner, cid, eid);
  assert.match(f.token_image || '', /^[0-9a-f-]{36}$/, 'no token after Apply');
  assert.equal(f.token_framing && f.token_framing.frame, 'granite');
  await owner.go(`/campaigns/${cid}/entities/${eid}`);
  assert.ok(await page.locator(`img[src*="${id}"]`).count() > 0, 'the dropped picture is not the page picture');
  owner.assertClean();
});
