// The group chat (hidden `chat` feature): the header bubble with its badge,
// and the /chat page. The stream is left pending (see fixtures/app.js), so
// nothing arrives while the screenshot is taken.

const { test, expect } = require('@playwright/test');
const data = require('./fixtures/data');
const { gotoApp, expectEverythingStubbed, expectNoHorizontalOverflow } = require('./fixtures/app');
const { fitViewportToPage } = require('./fixtures/screens');

const CHAT = { features: [...data.features, 'chat'] };

async function openChat(page, options = {}) {
  const result = await gotoApp(page, '/chat', { ...CHAT, ...options });
  await expect(page.locator('.chat-page')).toBeVisible();
  return result;
}

test.describe('design v2 chat', () => {
  test('no bubble without the feature', async ({ page }) => {
    const { unstubbed } = await gotoApp(page, '/');
    await expect(page.locator('.dnav')).toBeVisible();
    await expect(page.locator('.chat-link')).toHaveCount(0);
    await expect(page.locator('.topbar.has-chat')).toHaveCount(0);
    expectEverythingStubbed(unstubbed);
  });

  for (const theme of ['light', 'dark']) {
    const suffix = theme === 'dark' ? '-dark' : '';

    test(`home with the bubble${theme === 'dark' ? ', dark' : ''}`, async ({ page }) => {
      const { unstubbed } = await gotoApp(page, '/', { ...CHAT, theme, chatReadMarker: data.chatReadMarker });
      await expect(page.locator('.chat-link .chat-badge')).toHaveText('3');
      await expect(page.locator('.chat-link')).toHaveAttribute('aria-label', 'Chat, 3 unread messages');
      await expect(page).toHaveScreenshot(`v2-chat-home${suffix}.png`, { fullPage: true });
      expectEverythingStubbed(unstubbed);
    });

    test(`home with the bubble${theme === 'dark' ? ', dark' : ''} @mobile`, async ({ page }) => {
      await page.setViewportSize({ width: 360, height: 740 });
      const { unstubbed } = await gotoApp(page, '/', { ...CHAT, theme, chatReadMarker: data.chatReadMarker });
      await expect(page.locator('.chat-link .chat-badge')).toHaveText('3');
      await expect(page).toHaveScreenshot(`v2-chat-home-mobile${suffix}.png`, { fullPage: true });
      await expectNoHorizontalOverflow(page);
      expectEverythingStubbed(unstubbed);
    });

    test(`thread${theme === 'dark' ? ', dark' : ''}`, async ({ page }) => {
      const { unstubbed } = await openChat(page, { theme, chatReadMarker: data.chatReadMarker });
      await expect(page.locator('.chat-day.is-new')).toBeVisible();
      await expect(page.locator('.chat-link.is-on')).toBeVisible();
      await expect(page.locator('.chat-badge')).toHaveCount(0);
      await fitViewportToPage(page);
      await expect(page).toHaveScreenshot(`v2-chat-thread${suffix}.png`, { fullPage: true });
      expectEverythingStubbed(unstubbed);
    });

    test(`thread${theme === 'dark' ? ', dark' : ''} @mobile`, async ({ page }) => {
      await page.setViewportSize({ width: 360, height: 740 });
      const { unstubbed } = await openChat(page, { theme, chatReadMarker: data.chatReadMarker });
      await expect(page.locator('.chat-day.is-new')).toBeVisible();
      await expect(page.locator('.tabbar')).toHaveCount(0);
      await expect(page.locator('.topbar-chat-mobile h1')).toHaveText('Calciotto Milano');
      await fitViewportToPage(page);
      await expect(page).toHaveScreenshot(`v2-chat-thread-mobile${suffix}.png`, { fullPage: true });
      await expectNoHorizontalOverflow(page);
      expectEverythingStubbed(unstubbed);
    });
  }

  test('empty @mobile', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 740 });
    const { unstubbed } = await openChat(page, { chatMessages: [] });
    await expect(page.locator('.chat-empty')).toBeVisible();
    await expect(page.locator('.chat-send')).toHaveAttribute('aria-disabled', 'true');
    await expect(page).toHaveScreenshot('v2-chat-empty-mobile.png', { fullPage: true });
    await expectNoHorizontalOverflow(page);
    expectEverythingStubbed(unstubbed);
  });

  test('a failed send @mobile', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 740 });
    const { unstubbed } = await openChat(page, { chatPost: 'fail', chatReadMarker: 115 });
    await page.locator('textarea').fill('On my way, 5 minutes late.');
    await page.locator('.chat-send').click();
    await expect(page.locator('.chat-failed')).toContainText('Not sent');
    for (const button of await page.locator('.chat-failed-btn, .chat-send, .topbar-chat-mobile .back').all()) {
      const box = await button.boundingBox();
      expect(box.height).toBeGreaterThanOrEqual(44);
    }
    await fitViewportToPage(page);
    await expect(page).toHaveScreenshot('v2-chat-failed-mobile.png', { fullPage: true });
    await expectNoHorizontalOverflow(page);
    expectEverythingStubbed(unstubbed);
  });
});
