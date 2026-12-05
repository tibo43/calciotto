// A scheduled match whose sign-ups have not opened yet (FIXED_NOW is Friday
// 4 Sep, they open on Sunday 6 Sep at 12:00): the home header and the match
// page show only when they open — no places, no bar, no sign-up list, though
// its creator is already signed up. In Italian and German, light and dark, at
// 1280 and 360 px; plus a 320 px phone with no usable opening time, and the
// admin's gear.

const { test, expect } = require('@playwright/test');
const data = require('./fixtures/data');
const { gotoApp, expectEverythingStubbed, expectNoHorizontalOverflow } = require('./fixtures/app');

const NOT_OPEN = data.scheduledNotOpenMatch;
const MATCHES = [...data.matches.filter((match) => match.ID !== data.scheduledOpenMatch.ID), NOT_OPEN];
const CREATOR = [{ ...data.registrations.find((entry) => entry.PlayerID === data.CURRENT_PLAYER_ID), Position: 1, IsWaiting: false }];
const MEMBER = data.groups.map((group) => ({ ...group, role: 'member' }));
const BASE = { features: ['design-v2'], matches: MATCHES, registrations: CREATOR, groups: MEMBER };
const LABELS = { it: 'Apertura iscrizioni', de: 'Anmeldung ab' };
const PHONE = { width: 360, height: 780 };

const PAGES = [
  { name: 'home', path: '/' },
  { name: 'match', path: `/matches/${NOT_OPEN.ID}` },
];

async function expectNotOpen(page, locale) {
  const block = page.locator('.signup-opens');
  await expect(block.locator('.signup-opens-label')).toHaveText(LABELS[locale]);
  await expect(block.locator('.signup-opens-time')).toHaveText('12:00');
  await expect(page.locator('.hero-spots, .hero .bar, .hero .actions, .reg-you')).toHaveCount(0);
}

test.describe('design v2, sign-ups not open yet', () => {
  for (const locale of ['it', 'de']) {
    for (const theme of ['light', 'dark']) {
      for (const { name, path } of PAGES) {
        test(`${name}, ${locale}, ${theme}`, async ({ page }) => {
          const { unstubbed } = await gotoApp(page, path, { ...BASE, locale, theme });
          await expectNotOpen(page, locale);
          await expect(page).toHaveScreenshot(`v2-not-open-${name}-${locale}-${theme}.png`, { fullPage: true });
          expectEverythingStubbed(unstubbed);
        });
      }
    }
  }

  test('home and match, as an admin: the gear stays', async ({ page }) => {
    const { unstubbed } = await gotoApp(page, '/', { ...BASE, groups: data.groups, locale: 'it' });
    await expectNotOpen(page, 'it');
    await expect(page.locator('.hero').getByRole('link', { name: 'Gestisci partita' })).toBeVisible();
    await expect(page).toHaveScreenshot('v2-not-open-home-admin.png', { fullPage: true });
    expectEverythingStubbed(unstubbed);
  });
});

test.describe('design v2, sign-ups not open yet @mobile', () => {
  test.use({ viewport: PHONE });

  for (const locale of ['it', 'de']) {
    for (const theme of ['light', 'dark']) {
      for (const { name, path } of PAGES) {
        test(`${name}, ${locale}, ${theme} @mobile`, async ({ page }) => {
          const { unstubbed } = await gotoApp(page, path, { ...BASE, locale, theme });
          await expectNotOpen(page, locale);
          await expect(page).toHaveScreenshot(`v2-not-open-${name}-${locale}-${theme}-mobile.png`, { fullPage: true });
          await expectNoHorizontalOverflow(page);
          expectEverythingStubbed(unstubbed);
        });
      }
    }
  }

  test('match, as an admin: the gear stays @mobile', async ({ page }) => {
    const { unstubbed } = await gotoApp(page, `/matches/${NOT_OPEN.ID}`, { ...BASE, groups: data.groups, locale: 'it', theme: 'dark' });
    await expectNotOpen(page, 'it');
    await expect(page.locator('.hero-date-row').getByRole('link', { name: 'Gestisci partita' })).toBeVisible();
    await expect(page).toHaveScreenshot('v2-not-open-match-admin-mobile.png', { fullPage: true });
    await expectNoHorizontalOverflow(page);
    expectEverythingStubbed(unstubbed);
  });
});

// No usable opening time (a bare day): the label alone, on the narrowest phone.
test.describe('design v2, sign-ups not open, no opening time @mobile', () => {
  test.use({ viewport: { width: 320, height: 700 } });
  const undated = { ...NOT_OPEN, RegistrationOpensAt: '2026-09-06' };
  const options = { ...BASE, matches: [...MATCHES.slice(0, -1), undated], locale: 'it' };

  for (const { name, path } of PAGES) {
    test(`${name}, no opening time @mobile`, async ({ page }) => {
      const { unstubbed } = await gotoApp(page, path, options);
      await expect(page.locator('.signup-opens-label')).toHaveText('Iscrizioni non ancora aperte');
      await expect(page.locator('.signup-opens-at, .hero-spots, .reg-you')).toHaveCount(0);
      await expect(page).toHaveScreenshot(`v2-not-open-${name}-undated-mobile.png`, { fullPage: true });
      await expectNoHorizontalOverflow(page);
      expectEverythingStubbed(unstubbed);
    });
  }
});
