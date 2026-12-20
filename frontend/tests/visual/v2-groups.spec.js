// Players who are in no group, creating a group and joining one, signed in
// (WelcomeV2, and GroupDialogV2's pop-up over it or over Profile), and the
// Profile's two ways in.

const { test, expect } = require('@playwright/test');
const data = require('./fixtures/data');
const { gotoApp, expectEverythingStubbed, expectNoHorizontalOverflow, pickCity } = require('./fixtures/app');

const NO_GROUP = { groups: [] };

async function fillGroup(page) {
  await page.fill('#new-group-name', 'Thursday Football');
  await page.fill('#new-group-first', 'Saint-Etienne');
  await page.fill('#new-group-second', 'Napoli');
  await pickCity(page, 'new-group', 'Mila');
  await page.locator('#new-group-city').blur();
}

for (const theme of ['light', 'dark']) {
  const suffix = theme === 'dark' ? '-dark' : '';

  test.describe(`groups, ${theme}`, () => {
    test(`a player in no group lands on the welcome page ${theme}`, async ({ page }) => {
      const { unstubbed } = await gotoApp(page, '/', { ...NO_GROUP, theme });
      await expect(page).toHaveURL(/\/welcome$/);
      await expect(page.getByRole('heading', { name: 'Welcome to Agoran' })).toBeVisible();
      // No group, so no group or season select in the top bar.
      await expect(page.locator('.ctx-pair')).toHaveCount(0);
      await expect(page).toHaveScreenshot(`v2-welcome${suffix}.png`, { fullPage: true });
      expectEverythingStubbed(unstubbed);
    });

    test(`the welcome page after an invitation that stopped working ${theme} @mobile`, async ({ page }) => {
      const { unstubbed } = await gotoApp(page, '/welcome?invite=expired', { ...NO_GROUP, theme });
      await expect(page.locator('.welcome-notice')).toBeVisible();
      await expect(page).toHaveScreenshot(`v2-welcome-expired${suffix}-mobile.png`, { fullPage: true });
      await expectNoHorizontalOverflow(page);
      expectEverythingStubbed(unstubbed);
    });

    // Over Profile: the player has a group.
    test(`new group, filled in ${theme}`, async ({ page }) => {
      const { unstubbed } = await gotoApp(page, '/groups/new', { theme });
      await expect(page).toHaveURL(/\/profile\?group=create$/);
      await expect(page.getByRole('dialog', { name: 'New group' })).toBeVisible();
      await fillGroup(page);
      await expect(page).toHaveScreenshot(`v2-group-new${suffix}.png`);
      expectEverythingStubbed(unstubbed);
    });

    test(`new group, filled in ${theme} @mobile`, async ({ page }) => {
      const { unstubbed } = await gotoApp(page, '/groups/new', { theme });
      await fillGroup(page);
      await expect(page).toHaveScreenshot(`v2-group-new${suffix}-mobile.png`);
      await expectNoHorizontalOverflow(page);
      expectEverythingStubbed(unstubbed);
    });

    test(`new group, created, with its code to share ${theme} @mobile`, async ({ page }) => {
      const { unstubbed } = await gotoApp(page, '/groups/new', { theme });
      await fillGroup(page);
      await page.getByRole('button', { name: 'Create the group' }).click();
      await expect(page.getByRole('dialog', { name: 'Your group is ready' })).toBeVisible();
      await expect(page.locator('.invite-code')).toHaveText(data.inviteCode);
      await expect(page).toHaveScreenshot(`v2-group-created${suffix}-mobile.png`);
      await expectNoHorizontalOverflow(page);
      expectEverythingStubbed(unstubbed);
    });

    test(`join a group, from an invite link ${theme}`, async ({ page }) => {
      const { unstubbed } = await gotoApp(page, '/join?invite=A7FFYDMN', { theme });
      await expect(page.locator('#join-code')).toHaveValue('A7FFYDMN');
      await expect(page).toHaveScreenshot(`v2-group-join${suffix}.png`);
      expectEverythingStubbed(unstubbed);
    });

    test(`join a group, from an invite link ${theme} @mobile`, async ({ page }) => {
      const { unstubbed } = await gotoApp(page, '/join?invite=A7FFYDMN', { theme });
      await expect(page.locator('#join-code')).toHaveValue('A7FFYDMN');
      await expect(page).toHaveScreenshot(`v2-group-join${suffix}-mobile.png`);
      await expectNoHorizontalOverflow(page);
      expectEverythingStubbed(unstubbed);
    });
  });
}

test.describe('groups, behaviour', () => {
  test('every group page sends a player in no group to the welcome page', async ({ page }) => {
    const { unstubbed } = await gotoApp(page, '/welcome', NO_GROUP);
    for (const path of ['/', '/rankings', '/predictions', '/matches/new']) {
      await page.evaluate((target) => { window.history.pushState({}, '', target); window.dispatchEvent(new PopStateEvent('popstate')); }, path);
      await expect(page).toHaveURL(/\/welcome$/);
    }
    // From there, the two ways in, as pop-ups over the page.
    await page.getByRole('button', { name: 'Create a group' }).click();
    await expect(page).toHaveURL(/\/welcome\?group=create$/);
    await expect(page.getByRole('dialog', { name: 'New group' })).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await expect(page).toHaveURL(/\/welcome$/);
    expectEverythingStubbed(unstubbed);
  });

  test('the pop-up is whole on a phone, wherever Profile was scrolled to @mobile', async ({ page }) => {
    const { unstubbed } = await gotoApp(page, '/profile');
    await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
    expect(await page.evaluate(() => window.scrollY)).toBeGreaterThan(0);
    await page.getByRole('button', { name: 'Join a group' }).click();
    const dialog = page.getByRole('dialog', { name: 'Join a group' });
    await expect(dialog).toBeVisible();
    const box = await dialog.boundingBox();
    const viewport = page.viewportSize();
    expect(box.y).toBeGreaterThanOrEqual(0);
    expect(box.y + box.height).toBeLessThanOrEqual(viewport.height + 1);
    await expect(page.getByRole('heading', { name: 'Join a group' })).toBeInViewport();
    await page.getByRole('button', { name: 'Close' }).click();
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await expect(page).toHaveURL(/\/profile$/);
    expectEverythingStubbed(unstubbed);
  });

  test('an invite link opened while signed in joins the group', async ({ page }) => {
    const { unstubbed } = await gotoApp(page, '/signup?invite=A7FFYDMN');
    await expect(page).toHaveURL(/\/profile\?group=join&code=A7FFYDMN$/);
    await page.getByRole('button', { name: 'Join', exact: true }).click();
    await expect(page).toHaveURL(/\/$/);
    expect(await page.evaluate(() => localStorage.getItem('calciotto-active-group'))).toBe(data.GROUP_ID);
    expectEverythingStubbed(unstubbed);
  });

  test('a refused code shows under the field @mobile', async ({ page }) => {
    const { unstubbed } = await gotoApp(page, '/join', {
      joinGroup: { status: 404, body: { error: 'no group matches this invite code', code: 'invite_code_not_found' } },
    });
    await page.fill('#join-code', 'ZZZZZZZZ');
    await page.getByRole('button', { name: 'Join', exact: true }).click();
    await expect(page.locator('.field-error')).toHaveText('No group matches this invite code.');
    await expect(page).toHaveScreenshot('v2-group-join-error-mobile.png');
    expectEverythingStubbed(unstubbed);
  });

  test('the group limit shows above the button', async ({ page }) => {
    const { unstubbed } = await gotoApp(page, '/groups/new', {
      newGroup: { status: 409, body: { error: 'you can create at most 5 groups', code: 'group_limit_reached', params: { max: 5 } } },
    });
    await fillGroup(page);
    await page.getByRole('button', { name: 'Create the group' }).click();
    await expect(page.getByRole('alert')).toHaveText('You can create at most 5 groups.');
    expectEverythingStubbed(unstubbed);
  });
});
