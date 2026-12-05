// account_two_factor_forms.spec.mjs — with two-factor on, changing the
// password on My account asks for a code: a wrong code shows a readable
// message, a right one changes the password. The email form shows its code
// field too.
//
// RUN: tools/live-checks.sh test/live/account_two_factor_forms.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { createHmac } from 'node:crypto';
import { person, done, picture } from './_live.mjs';

after(done);

// A current authenticator code for a base32 secret (RFC 6238, 30 s, 6 digits).
function totp(secret) {
  const alpha = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
  let bits = '';
  for (const ch of secret.replace(/[\s=]/g, '').toUpperCase()) bits += alpha.indexOf(ch).toString(2).padStart(5, '0');
  const key = Buffer.from(bits.match(/.{8}/g).map((b) => parseInt(b, 2)));
  const ctr = Buffer.alloc(8);
  ctr.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const h = createHmac('sha1', key).update(ctr).digest();
  const o = h[h.length - 1] & 15;
  return String((h.readUInt32BE(o) & 0x7fffffff) % 1e6).padStart(6, '0');
}

test('password change asks for the code when two-factor is on', async () => {
  const who = await person({ tag: 'twofactorforms', name: 'Ilsa Brandt' });
  await who.go('/account');
  const setup = await who.api('/account/two-factor/setup', { method: 'POST', body: { password: who.password } });
  assert.equal(setup.status, 200, JSON.stringify(setup.body));
  const on = await who.api('/account/two-factor/enable', { method: 'POST', body: { code: totp(setup.body.secret) } });
  assert.equal(on.status, 200, JSON.stringify(on.body));

  await who.go('/account');
  const page = who.page;
  await page.locator('#email-code').waitFor();
  await page.locator('#password-code').waitFor();

  const card = page.locator('#password-code').locator('xpath=ancestor::div[contains(@class,"card")][1]');
  const fields = card.locator('input[type="password"]');
  await fields.nth(0).fill(who.password);
  await fields.nth(1).fill('live-new-pass-67890');
  await fields.nth(2).fill('live-new-pass-67890');
  const save = card.locator('button[type="button"]').last();

  await page.fill('#password-code', '000000');
  await save.click();
  const msg = card.locator('span[x-text="pwMsg"]');
  await msg.filter({ hasText: /\w/ }).waitFor();
  const wrong = (await msg.textContent()).trim();
  assert.doesNotMatch(wrong, /^(bad_request|unauthorized|Failed)$/, `the message is a machine word: ${wrong}`);
  await picture(page, 'account-two-factor-wrong-code');

  // Wait for a fresh 30-second step so the right code is not one already used.
  await page.waitForTimeout(31000 - (Date.now() % 30000));
  await page.fill('#password-code', totp(setup.body.secret));
  await save.click();
  await msg.filter({ hasText: 'Password changed' }).waitFor();
  await picture(page, 'account-two-factor-password-changed');
  who.assertClean();
});
