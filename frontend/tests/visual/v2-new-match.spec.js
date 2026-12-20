// Creating a match with design v2 on: the home page's floating "New match"
// button (admins) and the page it opens.

const { test, expect } = require('@playwright/test');
const data = require('./fixtures/data');
const { gotoApp, expectEverythingStubbed, expectNoHorizontalOverflow } = require('./fixtures/app');

const NOTHING_SCHEDULED = { matches: data.matches.filter((match) => match.ID !== data.scheduledOpenMatch.ID) };

test.describe('design v2 new match', () => {
  test('home, nothing scheduled, as an admin @mobile', async ({ page }) => {
    const { unstubbed } = await gotoApp(page, '/', NOTHING_SCHEDULED);
    await expect(page.getByRole('link', { name: 'New match' })).toBeVisible();
    await expect(page).toHaveScreenshot('v2-home-new-match-mobile.png');
    await expectNoHorizontalOverflow(page);
    expectEverythingStubbed(unstubbed);
  });

  test('new match page', async ({ page }) => {
    const { unstubbed } = await gotoApp(page, '/matches/new');
    await expect(page.getByRole('button', { name: 'Create match' })).toBeVisible();
    await expect(page).toHaveScreenshot('v2-new-match.png', { fullPage: true });
    expectEverythingStubbed(unstubbed);
  });

  test('new match page, dark', async ({ page }) => {
    const { unstubbed } = await gotoApp(page, '/matches/new', { theme: 'dark' });
    await expect(page.getByRole('button', { name: 'Create match' })).toBeVisible();
    await expect(page).toHaveScreenshot('v2-new-match-dark.png', { fullPage: true });
    expectEverythingStubbed(unstubbed);
  });

  test('new match page, a missing field @mobile', async ({ page }) => {
    const { unstubbed } = await gotoApp(page, '/matches/new');
    await page.getByRole('button', { name: 'Create match' }).click();
    await expect(page.getByText('Pick the match day.')).toBeVisible();
    await expect(page).toHaveScreenshot('v2-new-match-error-mobile.png', { fullPage: true });
    await expectNoHorizontalOverflow(page);
    expectEverythingStubbed(unstubbed);
  });

  // The incident behind the group's city: an admin abroad (here the browser
  // is in Paris, the group in Rio) types the group's time, and every screen
  // shows it on the group's clock.
  test("a group in another zone: kick-offs are typed and shown on the group's clock", async ({ page }) => {
    const rio = data.groups.map((group) => group.id === data.GROUP_ID
      ? { ...group, city_id: 3451190, city: 'Rio de Janeiro', country_code: 'BR', time_zone: 'America/Sao_Paulo' }
      : group);
    const { unstubbed } = await gotoApp(page, '/matches/new', { groups: rio });
    await expect(page.getByText('Times are in Rio de Janeiro time.')).toBeVisible();
    let sent = null;
    await page.route('http://127.0.0.1:8080/matches', (route) => {
      sent = route.request().postDataJSON();
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(data.scheduledOpenMatch.ID) });
    });
    await page.fill('#new-match-day', '2026-09-20');
    await page.fill('#new-match-time', '19:45');
    await page.getByRole('button', { name: 'Create match' }).click();
    await expect.poll(() => sent && sent.scheduled_at).toBe('2026-09-20T19:45:00-03:00');
    expectEverythingStubbed(unstubbed);
  });

  test("a group in another zone: home shows the kick-off on the group's clock", async ({ page }) => {
    const rio = data.groups.map((group) => group.id === data.GROUP_ID ? { ...group, time_zone: 'America/Sao_Paulo' } : group);
    const { unstubbed } = await gotoApp(page, '/', { groups: rio });
    // The fixture's 20:30 Paris kick-off is 15:30 in Rio.
    await expect(page.locator('.hero-time').first()).toHaveText('15:30');
    expectEverythingStubbed(unstubbed);
  });
});
