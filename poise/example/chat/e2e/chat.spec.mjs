import { test, expect } from '@playwright/test';
import { chatPage } from '../src/chat.mjs';

test('Catch up after reading history', async ({ page }) => {
  for (const width of [1440, 375]) {
    await page.setViewportSize({ width, height: 900 });
    await page.setContent(chatPage());
    const divider = page.getByRole('separator');
    const thread = page.getByRole('article');
    const jump = page.getByText('Jump to latest');
    await expect(divider).toBeVisible();

    await thread.evaluate(el => { el.scrollTop = 32; });
    const before = await thread.evaluate(el => el.scrollTop);
    await page.getByText('Simulate arrival').click();
    await expect(jump).toBeVisible();
    const after = await thread.evaluate(el => el.scrollTop);
    expect(Math.abs(after - before)).toBeLessThan(2);

    await jump.click();
    await expect(page.getByText('Dinner at seven')).toBeInViewport();
    await expect(divider).toHaveCount(0);
  }
});
