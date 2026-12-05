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
      await expect(page.locator('.chat-link')).toHaveAttribute('aria-label', 'Agora, 3 unread messages');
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

  const RICH = { chatMessages: data.chatMessagesRich, chatPinned: [data.chatPinnedMessage], groupMembers: data.chatMembers };

  for (const theme of ['light', 'dark']) {
    const suffix = theme === 'dark' ? '-dark' : '';

    test(`replies, reactions, edits, deletions and a pin${theme === 'dark' ? ', dark' : ''}`, async ({ page }) => {
      const { unstubbed } = await openChat(page, { ...RICH, theme });
      await expect(page.locator('.chat-pin')).toContainText('river park');
      await expect(page.locator('.chat-quote')).toContainText('Who brings the ball');
      await expect(page.locator('.chat-chip.is-mine')).toHaveCount(1);
      await fitViewportToPage(page);
      await expect(page).toHaveScreenshot(`v2-chat-rich${suffix}.png`, { fullPage: true });
      expectEverythingStubbed(unstubbed);
    });

    test(`replies, reactions, edits, deletions and a pin${theme === 'dark' ? ', dark' : ''} @mobile`, async ({ page }) => {
      await page.setViewportSize({ width: 360, height: 740 });
      const { unstubbed } = await openChat(page, { ...RICH, theme });
      await expect(page.locator('.chat-msg.is-deleted')).toHaveCount(2);
      await expect(page.locator('.chat-msg.is-for-me .chat-mention.is-me')).toHaveText('@Thibaut Fabre');
      await fitViewportToPage(page);
      await expect(page).toHaveScreenshot(`v2-chat-rich-mobile${suffix}.png`, { fullPage: true });
      await expectNoHorizontalOverflow(page);
      expectEverythingStubbed(unstubbed);
    });
  }

  test('the actions menu @mobile', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 740 });
    const { unstubbed } = await openChat(page, RICH);
    await page.locator('.chat-msg[data-message-id="306"]').click({ button: 'right' });
    await expect(page.locator('.chat-sheet')).toBeVisible();
    await expect(page.locator('.chat-reaction-pick')).toHaveCount(6);
    await expect(page.locator('.chat-sheet-actions button')).toHaveText(['Reply', 'Copy text', 'Edit', 'Pin', 'Delete']);
    for (const button of await page.locator('.chat-reaction-pick, .chat-sheet-actions button').all()) {
      const box = await button.boundingBox();
      expect(box.height).toBeGreaterThanOrEqual(44);
    }
    await expect(page).toHaveScreenshot('v2-chat-menu-mobile.png');
    expectEverythingStubbed(unstubbed);
  });

  test('replying with a mention @mobile', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 740 });
    const { unstubbed } = await openChat(page, RICH);
    await page.locator('.chat-msg[data-message-id="302"]').click({ button: 'right' });
    await page.locator('.chat-sheet-actions button', { hasText: 'Reply' }).click();
    await page.locator('textarea').pressSequentially('Thanks @ma');
    await expect(page.locator('.chat-context')).toContainText('Replying to Pierre Laurent');
    await expect(page.locator('.chat-mentions li')).toHaveText(['Marco Pellegrini', 'Jacopo Mascagna', 'Mathias']);
    await expect(page).toHaveScreenshot('v2-chat-reply-mention-mobile.png');
    expectEverythingStubbed(unstubbed);
  });

  test('search @mobile', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 740 });
    const { unstubbed } = await openChat(page, { ...RICH, chatSearch: [data.chatPinnedMessage] });
    await page.locator('.topbar .chat-tool[aria-label="Search"]').click();
    await page.locator('#chat-search-input').fill('river');
    await expect(page.locator('.chat-search-results mark')).toHaveText('river');
    await expect(page).toHaveScreenshot('v2-chat-search-mobile.png');
    expectEverythingStubbed(unstubbed);
  });
});
