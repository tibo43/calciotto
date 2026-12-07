// The rankings page.

const { test, expect } = require('@playwright/test');
const { gotoApp, expectEverythingStubbed, expectNoHorizontalOverflow } = require('./fixtures/app');

// agoranking is a hidden feature: on here, so every baseline shows its tab.
const V2 = { features: ['agoranking'] };

async function openRankings(page, path, options = {}) {
  return gotoApp(page, path, { ...V2, ...options });
}

test.describe('design v2 rankings', () => {
  test('points', async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings');
    await expect(page.locator('table.stand')).toBeVisible();
    await expect(page.locator('table.stand').getByText('(left the group)')).toBeVisible();
    await expect(page.getByRole('columnheader', { name: 'OG' })).toBeVisible();
    await expect(page).toHaveScreenshot('v2-rankings-points.png', { fullPage: true });
    expectEverythingStubbed(unstubbed);
  });

  test('points, dark', async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings', { theme: 'dark' });
    await expect(page.locator('.design-v2.dark-mode')).toBeVisible();
    await expect(page.locator('table.stand')).toBeVisible();
    await expect(page).toHaveScreenshot('v2-rankings-points-dark.png', { fullPage: true });
    expectEverythingStubbed(unstubbed);
  });

  test('points @mobile', async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings');
    await expect(page.locator('table.stand')).toBeHidden();
    await expect(page.locator('.pcard').first()).toBeVisible();
    await expect(page.getByText('P 9 · W 6 · D 2 · L 1 · GF 14')).toBeVisible();
    const widths = await page.locator('button.ctx').evaluateAll((els) => els.map((el) => el.getBoundingClientRect().width));
    expect(widths[0]).toBeGreaterThan(widths[1]);
    const pad = await page.locator('table.stand tr.is-me td.rk').evaluate((el) => getComputedStyle(el).paddingLeft);
    expect(pad).toBe('8px');
    await expect(page).toHaveScreenshot('v2-rankings-points-mobile.png', { fullPage: true });
    await expectNoHorizontalOverflow(page);
    expectEverythingStubbed(unstubbed);
  });

  // The top bar's group and season open the app's shared drop-down list
  // (the same as the Agora's group picker).
  for (const project of ['', ' @mobile']) {
    const suffix = project ? '-mobile' : '';
    test(`group list${project}`, async ({ page }) => {
      const { unstubbed } = await openRankings(page, '/rankings');
      await page.getByRole('button', { name: 'Group: Calciotto Milano' }).click();
      const list = page.locator('.pick-list');
      await expect(list.getByRole('button')).toHaveText(['Calciotto Milano', 'Sunday League']);
      await expect(list.getByRole('button', { name: 'Calciotto Milano' })).toBeFocused();
      await expect(page).toHaveScreenshot(`v2-rankings-group-list${suffix}.png`);
      await page.keyboard.press('Escape');
      await expect(list).toHaveCount(0);
      expectEverythingStubbed(unstubbed);
    });

    test(`season list${project}`, async ({ page }) => {
      const { unstubbed } = await openRankings(page, '/rankings');
      await page.getByRole('button', { name: /^Season:/ }).click();
      const list = page.locator('.pick-list');
      await expect(list.getByRole('button')).toHaveText(['2025-2026', '2026-2027']);
      await expect(page).toHaveScreenshot(`v2-rankings-season-list${suffix}.png`);
      await list.getByRole('button', { name: '2025-2026' }).click();
      await expect(list).toHaveCount(0);
      await expect(page.getByRole('button', { name: 'Season: 2025-2026' })).toBeVisible();
      expectEverythingStubbed(unstubbed);
    });
  }

  test('scorers', async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings?tab=scorers');
    await expect(page.locator('table.stand')).toBeVisible();
    await expect(page.getByRole('columnheader', { name: 'Goals' })).toBeVisible();
    await expect(page.getByText('9 matches').first()).toBeVisible();
    await expect(page).toHaveScreenshot('v2-rankings-scorers.png', { fullPage: true });
    expectEverythingStubbed(unstubbed);
  });

  test('scorers @mobile', async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings?tab=scorers');
    await expect(page.locator('table.stand')).toBeHidden();
    await expect(page.getByText('14 goals · 9 matches')).toBeVisible();
    await expect(page).toHaveScreenshot('v2-rankings-scorers-mobile.png', { fullPage: true });
    await expectNoHorizontalOverflow(page);
    expectEverythingStubbed(unstubbed);
  });

  test('motm', async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings?tab=motm');
    await expect(page.locator('table.stand')).toBeVisible();
    await expect(page.getByRole('columnheader', { name: 'Awards' })).toBeVisible();
    await expect(page).toHaveScreenshot('v2-rankings-motm.png', { fullPage: true });
    expectEverythingStubbed(unstubbed);
  });

  test('motm, dark', async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings?tab=motm', { theme: 'dark' });
    await expect(page.locator('table.stand')).toBeVisible();
    await expect(page).toHaveScreenshot('v2-rankings-motm-dark.png', { fullPage: true });
    expectEverythingStubbed(unstubbed);
  });

  test('motm @mobile', async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings?tab=motm');
    await expect(page.locator('table.stand')).toBeHidden();
    await expect(page.getByText('5 awards')).toBeVisible();
    await expect(page.getByText('1 award')).toBeVisible();
    await expect(page).toHaveScreenshot('v2-rankings-motm-mobile.png', { fullPage: true });
    await expectNoHorizontalOverflow(page);
    expectEverythingStubbed(unstubbed);
  });
  test('agoranking', async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings?tab=agoranking');
    await expect(page.locator('table.agr-table').first()).toBeVisible();
    await expect(page.getByRole('columnheader', { name: 'Rating' })).toBeVisible();
    await expect(page.locator('table.agr-table').first().locator('tr.is-me .agr-you')).toHaveText('YOU');
    await expect(page.locator('#agr-how-body')).toBeHidden();
    await expect(page.locator('#agr-unranked-body')).toBeHidden();
    await expect(page.getByRole('button', { name: 'Not ranked yet · 2' })).toBeVisible();
    await expect(page).toHaveScreenshot('v2-rankings-agoranking.png', { fullPage: true });
    expectEverythingStubbed(unstubbed);
  });

  test('agoranking, dark', async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings?tab=agoranking', { theme: 'dark' });
    await expect(page.locator('.design-v2.dark-mode')).toBeVisible();
    await expect(page.locator('table.agr-table').first()).toBeVisible();
    await expect(page).toHaveScreenshot('v2-rankings-agoranking-dark.png', { fullPage: true });
    expectEverythingStubbed(unstubbed);
  });

  test('agoranking, open', async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings?tab=agoranking');
    await page.getByRole('button', { name: "How it's calculated" }).click();
    await page.getByRole('button', { name: 'Not ranked yet · 2' }).click();
    await expect(page.locator('.agr-formula')).toHaveText('rating = (points + N × group avg) ÷ (matches + N)');
    await expect(page.locator('table.agr-unranked-table tr')).toHaveCount(2);
    await expect(page).toHaveScreenshot('v2-rankings-agoranking-open.png', { fullPage: true });
    expectEverythingStubbed(unstubbed);
  });

  test("agoranking, a player's calculation", async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings?tab=agoranking');
    await page.locator('table.agr-table').first().getByRole('button', { name: 'Andrea Conti' }).click();
    const dialog = page.getByRole('dialog', { name: 'Andrea Conti' });
    await expect(dialog).toBeVisible();
    await expect(dialog.locator('.agr-step.is-rating dd')).toHaveText('2.02');
    await expect(dialog.locator('.agr-step.is-rating .agr-step-how')).toHaveText('(20 + 3 × 1.42) ÷ (9 + 3)');
    await expect(page).toHaveScreenshot('v2-rankings-agoranking-detail.png');
    expectEverythingStubbed(unstubbed);
  });

  test("agoranking, a player's calculation @mobile", async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings?tab=agoranking');
    await page.locator('.pcard.agr-card').first().click();
    const dialog = page.getByRole('dialog', { name: 'Andrea Conti' });
    await expect(dialog).toBeVisible();
    await expect(dialog.locator('.agr-why')).toHaveText('The 3 “average” matches pull the rating towards the group average (1.42). The more you play, the more your own results count.');
    await expect(page).toHaveScreenshot('v2-rankings-agoranking-detail-mobile.png');
    await expectNoHorizontalOverflow(page);
    expectEverythingStubbed(unstubbed);
  });

  test('agoranking, not ranked yet, dark @mobile', async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings?tab=agoranking', { theme: 'dark' });
    await page.getByRole('button', { name: 'Not ranked yet · 2' }).click();
    await page.locator('.agr-ucard').last().click();
    const dialog = page.getByRole('dialog', { name: 'Nicola Sanna' });
    await expect(dialog.locator('.agr-why')).toHaveText('Come and play 2 more matches to be ranked!');
    await expect(page).toHaveScreenshot('v2-rankings-agoranking-detail-unranked-dark-mobile.png');
    expectEverythingStubbed(unstubbed);
  });

  test('agoranking @mobile', async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings?tab=agoranking');
    await expect(page.locator('table.agr-table').first()).toBeHidden();
    await expect(page.getByText('9 M · 4W 1D 4L · 13 pts')).toBeVisible();
    // Present, though the fixed tab bar sits over it in a full-page capture.
    await expect(page.getByRole('button', { name: 'Not ranked yet · 2' })).toBeVisible();
    const tops = await page.locator('.subnav a').evaluateAll((els) => new Set(els.map((el) => Math.round(el.getBoundingClientRect().top))).size);
    expect(tops).toBe(1);
    await expect(page).toHaveScreenshot('v2-rankings-agoranking-mobile.png', { fullPage: true });
    await expectNoHorizontalOverflow(page);
    expectEverythingStubbed(unstubbed);
  });

  test('agoranking, dark @mobile', async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings?tab=agoranking', { theme: 'dark' });
    await expect(page.locator('.pcard.agr-card').first()).toBeVisible();
    await expect(page).toHaveScreenshot('v2-rankings-agoranking-dark-mobile.png', { fullPage: true });
    await expectNoHorizontalOverflow(page);
    expectEverythingStubbed(unstubbed);
  });

  test('agoranking, open @mobile', async ({ page }) => {
    const { unstubbed } = await openRankings(page, '/rankings?tab=agoranking');
    await page.getByRole('button', { name: "How it's calculated" }).click();
    await page.getByRole('button', { name: 'Not ranked yet · 2' }).click();
    await expect(page.getByText('0W 1D 0L · 1 pt')).toBeVisible();
    await expect(page).toHaveScreenshot('v2-rankings-agoranking-open-mobile.png', { fullPage: true });
    await expectNoHorizontalOverflow(page);
    expectEverythingStubbed(unstubbed);
  });
});
