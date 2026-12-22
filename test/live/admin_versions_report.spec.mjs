// admin_versions_report.spec.mjs — Health & diagnostics names the build and
// what is installed, and the AI helper's short and long debug reports come
// back redacted, inside a real server.
//
// RUN: tools/live-checks.sh test/live/admin_versions_report.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { siteAdmin, installDrawSteel, done, picture, ADMIN } from './_live.mjs';

after(done);

test('Parts of Chronicle shows the version and the installed packages', async () => {
  const skipped = await installDrawSteel();
  const admin = await siteAdmin();
  const { page } = admin;
  await admin.go('/admin/systems');
  const section = page.locator('section.sv');
  await section.getByText('This server').waitFor();
  const version = (await section.locator('[data-sv="version"]').innerText()).trim();
  assert.ok(version.length > 0, 'the Chronicle version is blank');
  if (!skipped) {
    assert.match(await section.innerText(), /Draw.Steel/i, 'Draw Steel is not listed');
  }
  await picture(page, 'admin-versions', { about: 'Health & diagnostics, versions at the top', locator: section });
  await page.setViewportSize({ width: 390, height: 844 });
  await picture(page, 'admin-versions-phone', { about: 'Versions on a phone', locator: section });
  await page.setViewportSize({ width: 1280, height: 900 });
  admin.assertClean();
});

test('the short and long debug reports open in the sheet, redacted', async () => {
  const admin = await siteAdmin();
  const { page } = admin;
  await admin.go('/admin/diagnostics/workspace');
  const review = page.locator('#dw-review');
  for (const [word, title] of [['Short', 'Short debug report'], ['Long', 'Long debug report']]) {
    await page.getByRole('group', { name: 'Debug report' }).getByRole('button', { name: word, exact: true }).click();
    await review.getByText(title).waitFor();
    const text = await review.locator('pre').innerText();
    assert.match(text, /^# Chronicle debug report/m);
    assert.match(text, /^- Version: \S+/m, 'the report has no version line');
    assert.match(text, /^## Database checks/m);
    assert.ok(!text.includes(ADMIN.email), 'the report carries the admin email');
    if (word === 'Long') assert.match(text, /^## Detail/m, 'the long report has no detail');
    await picture(page, 'admin-report-' + word.toLowerCase(), { about: title + ' in the AI helper sheet' });
    // The open sheet can lie over the two words, by how many notices are up.
    await page.getByRole('button', { name: 'Close the review' }).click();
  }
  admin.assertClean();
});
