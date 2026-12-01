import { test, expect } from '@playwright/test';

test('conversation SSE, restored script, explicit backtest and responsive layout', async ({ page, request }) => {
  const errors: string[] = [];
  page.on('pageerror', (error) => errors.push(error.message));
  const polling: string[] = [];
  page.on('request', (r) => { if (r.url().includes('/conversations') || r.url().includes('/jobs')) polling.push(r.url()); });
  await page.goto('/');
  await expect(page.getByRole('heading', { name: 'What would you like to backtest?' })).toBeVisible();
  await page.getByLabel('Describe your strategy').fill('Short call');
  await page.getByRole('button', { name: 'Send message' }).click();
  await expect(page.getByText('What entry time?', { exact: true })).toBeVisible();
  await expect(page).toHaveURL(/\/chat\//);
  await page.getByLabel('Describe your strategy').fill('09:15');
  await page.getByRole('button', { name: 'Send message' }).click();
  await expect(page.getByRole('button', { name: 'Run Backtest', exact: true })).toBeVisible();
  await expect(page.getByLabel('Generated strategy')).toContainText('def initialize(ctx)');
  await page.screenshot({ path: '../.cache/lab-chat-desktop.png', fullPage: true });
  const chatURL = page.url();
  await page.reload();
  await expect(page.getByRole('button', { name: 'Run Backtest', exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Run Backtest', exact: true }).click();
  await expect(page.getByRole('link', { name: 'View backtest', exact: true })).toBeVisible();
  const scripts = await (await request.get('http://127.0.0.1:18001/test/submissions')).json();
  expect(scripts).toHaveLength(1); expect(scripts[0]).toContain('def initialize(ctx):');
  await page.getByRole('link', { name: 'View backtest', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Backtest #1' })).toBeVisible();
  await page.getByRole('tab', { name: /Trades \(/ }).click();
  await expect(page.getByRole('table')).toContainText('NIFTY');
  await page.getByRole('tab', { name: 'Script', exact: true }).click();
  await expect(page.getByText('Read-only script saved with this historical backtest.')).toBeVisible();
  await page.getByRole('link', { name: 'New chat', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'What would you like to backtest?' })).toBeVisible();
  await page.goto(chatURL);
  await expect(page.getByRole('button', { name: 'Run Backtest', exact: true })).toBeVisible();
  await page.setViewportSize({ width: 1920, height: 1080 });
  await expect(page.locator('body')).toHaveJSProperty('scrollWidth', 1920);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: '../.cache/lab-chat-mobile.png', fullPage: true });
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  expect(polling).toEqual([]);
  expect(errors).toEqual([]);
});


test('an interrupted SSE response reconnects after reloading the chat', async ({ page }) => {
  await page.goto('/');
  await page.getByLabel('Describe your strategy').fill('Slow short call');
  await page.getByRole('button', { name: 'Send message' }).click();
  await expect(page).toHaveURL(/\/chat\//);
  await expect(page.getByText('Thinking...', { exact: true })).toBeVisible();
  await page.reload();
  await expect(page.getByText('What entry time?', { exact: true })).toBeVisible();
  await expect(page.getByLabel('Describe your strategy')).toBeEnabled();
});
