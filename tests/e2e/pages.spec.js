import { test, expect } from '@playwright/test';
import { guard, expectClean, TOOLS } from './helpers.js';

test('hub renders every category and tool, cleanly', async ({ page }) => {
  const ctx = await guard(page);
  await page.goto('index.html#/');
  await expect(page.locator('.tool-row')).toHaveCount(15);
  await expect(page.locator('.cat')).toHaveCount(5);
  await page.waitForTimeout(1500); // let the 3D gantry start
  await expectClean(page, ctx);
});

test('methods page lists all tools', async ({ page }) => {
  const ctx = await guard(page);
  await page.goto('index.html#/methods');
  await expect(page.locator('.m-item')).toHaveCount(15);
  await expectClean(page, ctx);
});

test('reader study landing', async ({ page }) => {
  const ctx = await guard(page);
  await page.goto('index.html#/study');
  await expect(page.getByRole('heading', { name: 'Reader study' })).toBeVisible();
  await expectClean(page, ctx);
});

for (const id of TOOLS) {
  test(`tool ${id} computes and lays out cleanly`, async ({ page }) => {
    const ctx = await guard(page);
    await page.goto(`index.html#/t/${id}`);
    await expect(page.locator('.headline')).toBeVisible({ timeout: 90000 });
    await expect(page.locator('.steps li').first()).toBeVisible();
    await page.waitForTimeout(300);
    await expectClean(page, ctx);
  });
}
