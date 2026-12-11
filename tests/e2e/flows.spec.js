import { test, expect } from '@playwright/test';
import { guard } from './helpers.js';

test.describe('platform features', () => {
  test.skip(({ viewport }) => viewport.width < 1000, 'feature flows run once, on desktop');

  test('instant search finds tools by keyword', async ({ page }) => {
    await guard(page);
    await page.goto('index.html#/');
    await expect(page.locator('.tool-row').first()).toBeVisible();
    await page.fill('#search', 'aliasing');
    const hits = page.locator('.search-results a');
    await expect(hits.first()).toBeVisible();
    await expect(page.locator('.search-results')).toContainText('Doppler');
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/#\/t\//);
  });

  test('share links carry inputs and hostile values are ignored', async ({ page }) => {
    await guard(page);
    await page.goto('index.html#/t/spectrum?kvp=120&al=4&water=NaN&evil=%3Cscript%3E');
    await expect(page.locator('.headline')).toContainText('120 kVp');
    await expect(page.locator('#f-kvp')).toHaveValue('120');
    await expect(page.locator('.status')).toContainText('Done');
  });

  test('presets change the result and the URL', async ({ page }) => {
    await guard(page);
    await page.goto('index.html#/t/kspace');
    await expect(page.locator('.headline')).toBeVisible();
    await page.getByRole('button', { name: 'Truncation: Gibbs ringing' }).click();
    await expect(page).toHaveURL(/pattern=lowpass/);
  });

  test('chained workflow: CT → MTF keeps the filter', async ({ page }) => {
    await guard(page);
    await page.goto('index.html#/t/ct?filter=hann');
    await expect(page.locator('.headline')).toBeVisible();
    await page.getByRole('link', { name: /sharpness \(MTF\)/ }).click();
    await expect(page.locator('#f-filter')).toHaveValue('hann');
    await expect(page.locator('.headline')).toContainText('MTF50');
  });

  test('exports CSV and JSON', async ({ page }) => {
    await guard(page);
    await page.goto('index.html#/t/decay');
    await expect(page.locator('.headline')).toBeVisible();
    const [csv] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'CSV' }).click()]);
    expect(csv.suggestedFilename()).toBe('voxelry-decay.csv');
    const [json] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'JSON' }).click()]);
    expect(json.suggestedFilename()).toBe('voxelry-decay.json');
  });

  test('reader study: create, wake state and organiser view (mocked API)', async ({ page }) => {
    const ctx = await guard(page, {
      '/v1/studies/abcdef0123/results': { ok: true, readers: [{ name: 'Ada', auc: '0.9' }], truth: [] },
      '/v1/studies': { ok: true, id: 'abcdef0123', adminKey: 'a'.repeat(32), expires: '2026-12-12T00:00:00Z' },
      '/healthz': { status: 'ok' },
    });
    await page.goto('index.html#/study');
    await page.getByRole('button', { name: 'Create study' }).click();
    await expect(page).toHaveURL(/#\/study\/abcdef0123\?key=a{32}/);
    await expect(page.getByRole('cell', { name: 'Ada' })).toBeVisible();
    await expect(page.locator('#api-status')).toHaveText('online');
    expect(ctx.foreign).toEqual([]);
  });
});
