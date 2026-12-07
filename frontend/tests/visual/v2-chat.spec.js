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
      await expect(page.locator('.ctx-pair .ctx')).toHaveText('Calciotto Milano');
      await expect(page.locator('.chat-head h1')).toHaveText('Agora');
      await fitViewportToPage(page);
      await expect(page).toHaveScreenshot(`v2-chat-thread-mobile${suffix}.png`, { fullPage: true });
      await expectNoHorizontalOverflow(page);
      expectEverythingStubbed(unstubbed);
    });
  }

  // The Agora's group picker: each group's unread count, and a switch that
  // makes the picked group the active one without reloading the page.
  const OTHER_UNREAD = { chatReadMarkers: { [data.OTHER_GROUP_ID]: 5 }, chatOtherUnread: { count: 2, latest_id: 9 } };

  test('home, the bubble adds every group up', async ({ page }) => {
    const { unstubbed } = await gotoApp(page, '/', { ...CHAT, ...OTHER_UNREAD, chatReadMarker: data.chatReadMarker });
    await expect(page.locator('.chat-link .chat-badge')).toHaveText('5');
    expectEverythingStubbed(unstubbed);
  });

  for (const project of ['', ' @mobile']) {
    test(`group picker${project}`, async ({ page }) => {
      if (project) await page.setViewportSize({ width: 360, height: 740 });
      const { unstubbed } = await openChat(page, { ...OTHER_UNREAD, chatReadMarker: data.chatReadMarker });
      // The top bar's group box, as on every page, without the season.
      await expect(page.locator('.ctx-pair .ctx')).toHaveCount(1);
      const toggle = page.locator('.ctx-pair .ctx');
      await expect(toggle).toHaveText('Calciotto Milano');
      await expect(toggle.locator('.ctx-dot')).toBeVisible();
      await toggle.click();
      const list = page.locator('.pick-list').filter({ visible: true });
      await expect(list.getByRole('button', { name: 'Sunday League, 2 unread messages' })).toBeVisible();
      await expect(page).toHaveScreenshot(`v2-chat-group-picker${project ? '-mobile' : ''}.png`);

      await page.evaluate(() => { window.notReloaded = true; });
      await list.getByRole('button', { name: /Sunday League/ }).click();
      await expect(page.locator('.ctx-pair .ctx')).toHaveText('Sunday League');
      await expect(page.locator('.chat-bubble').first()).toBeVisible();
      expect(await page.evaluate(() => window.notReloaded)).toBe(true);
      expect(await page.evaluate(() => localStorage.getItem('calciotto-active-group'))).toBe(data.OTHER_GROUP_ID);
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
    for (const button of await page.locator('.chat-failed-btn, .chat-send, .topbar .back').all()) {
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
  // ---- Reply / react shortcuts: swipe, the quick bar, the « + » ----------
  //
  // A finger is played with pointer events (pointerType 'touch'): the desktop
  // Chromium of these projects has no touch screen, and the component only
  // reads the pointer events.
  const touchEvent = (x, y) => ({ pointerType: 'touch', pointerId: 7, isPrimary: true, clientX: x, clientY: y, bubbles: true });
  const messageAt = (page, id) => page.locator(`.chat-msg[data-message-id="${id}"]`);

  async function bubbleCentre(message) {
    const box = await message.locator('.chat-bubble').boundingBox();
    return { x: Math.round(box.x + box.width / 2), y: Math.round(box.y + box.height / 2) };
  }

  // A long press (the quick bar opens after 450 ms; a plain tap does nothing).
  async function longPress(message) {
    const { x, y } = await bubbleCentre(message);
    await message.locator('.chat-bubble').dispatchEvent('pointerdown', touchEvent(x, y));
    await message.page().waitForTimeout(500);
    await message.locator('.chat-bubble').dispatchEvent('pointerup', touchEvent(x, y));
  }

  // Drags the bubble right by `dx` and stays there (finger still down).
  async function dragRight(message, dx) {
    const { x, y } = await bubbleCentre(message);
    await message.dispatchEvent('pointerdown', touchEvent(x, y));
    for (const step of [Math.min(dx, 12), Math.round(dx / 2), dx]) {
      await message.dispatchEvent('pointermove', touchEvent(x + step, y));
    }
    return { x, y };
  }

  const releaseAt = (message, x, y) => message.dispatchEvent('pointerup', touchEvent(x, y));

  // Every button the page offers is at least 44 px: the bar's and the sheet's
  // by their box, the reaction chips by the zone around them (a point 7 px
  // above and below the drawn chip, and 22 px each side of its centre, still
  // reaches it).
  async function smallTargets(page, scope = '.chat-page button, .topbar button, .chat-quick button, .chat-sheet button') {
    return page.evaluate((selector) => {
      const small = [];
      const label = (el) => `${el.className || el.tagName} ${el.getAttribute('aria-label') || ''}`.trim();
      for (const el of document.querySelectorAll(selector)) {
        const r = el.getBoundingClientRect();
        if (!r.width || el.closest('.chat-quote')) continue;
        if (el.classList.contains('chat-chip')) {
          const cx = r.left + r.width / 2;
          const cy = r.top + r.height / 2;
          const hits = [[cx, r.top - 7], [cx, r.bottom + 7], [cx - 21, cy], [cx + 21, cy]];
          const reached = (point) => {
            const hit = document.elementFromPoint(point[0], point[1]);
            return hit && hit.closest('.chat-chip') === el;
          };
          if (!hits.every(reached)) small.push(`${label(el)} (zone)`);
        } else if (r.width < 43.5 || r.height < 43.5) {
          small.push(`${label(el)} ${Math.round(r.width)}x${Math.round(r.height)}`);
        }
      }
      return small;
    }, scope);
  }

  async function expectBarInsideScreen(page) {
    const boxes = await page.evaluate(() => {
      const width = document.documentElement.clientWidth;
      const topbar = document.querySelector('.topbar').getBoundingClientRect().bottom;
      const composer = document.querySelector('.chat-composer').getBoundingClientRect().top;
      const blocks = [...document.querySelectorAll('.chat-quick-bar, .chat-quick-reacts, .chat-quick-actions')].map((el) => {
        const r = el.getBoundingClientRect();
        return { left: r.left, right: r.right, top: r.top, bottom: r.bottom };
      });
      return { width, topbar, composer, blocks };
    });
    expect(boxes.blocks.length).toBeGreaterThan(0);
    for (const block of boxes.blocks) {
      expect(block.left).toBeGreaterThanOrEqual(7.5);
      expect(block.right).toBeLessThanOrEqual(boxes.width - 7.5);
      expect(block.top).toBeGreaterThanOrEqual(boxes.topbar - 0.5);
      expect(block.bottom).toBeLessThanOrEqual(boxes.composer + 0.5);
    }
  }

  for (const theme of ['light', 'dark']) {
    const suffix = theme === 'dark' ? '-dark' : '';

    test(`swiping a bubble to reply${theme === 'dark' ? ', dark' : ''} @mobile`, async ({ page }) => {
      await page.setViewportSize({ width: 360, height: 740 });
      const { unstubbed } = await openChat(page, { ...RICH, theme });
      await fitViewportToPage(page);
      const message = messageAt(page, 302);
      const { x, y } = await dragRight(message, 76);
      await expect(page.locator('.chat-swipe-icon.is-armed')).toBeVisible();
      await expect(page.locator('.chat-swipe-icon.is-armed')).toHaveCSS('background-color', 'rgb(232, 116, 59)');
      await expect(page.locator('.chat-swipe-icon.is-armed')).toHaveCSS('color', 'rgb(20, 26, 51)');
      await expect(page).toHaveScreenshot(`v2-chat-swipe-armed-mobile${suffix}.png`, { fullPage: true });
      await expectNoHorizontalOverflow(page);
      await releaseAt(message, x + 76, y);
      await expect(page.locator('.chat-context')).toContainText('Replying to Pierre Laurent');
      await expect(page.locator('.chat-swipe-icon')).toHaveCount(0);
      await expectNoHorizontalOverflow(page);
      expectEverythingStubbed(unstubbed);
    });

    test(`the quick bar after a long press${theme === 'dark' ? ', dark' : ''} @mobile`, async ({ page }) => {
      await page.setViewportSize({ width: 360, height: 740 });
      const { unstubbed } = await openChat(page, { ...RICH, theme });
      await fitViewportToPage(page);
      // The page at rest, then the bar (the backdrop covers the page once it is open).
      expect(await smallTargets(page)).toEqual([]);
      await longPress(messageAt(page, 302));
      await expect(page.locator('.chat-quick-reacts')).toBeVisible();
      await expect(page.locator('.chat-quick-reacts .chat-reaction-pick')).toHaveCount(6);
      await expect(page.locator('.chat-quick-actions button')).toHaveText(['Reply', '']);
      expect(await smallTargets(page, '.chat-quick button')).toEqual([]);
      await expectBarInsideScreen(page);
      await expect(page).toHaveScreenshot(`v2-chat-quick-touch-mobile${suffix}.png`, { fullPage: true });
      await expectNoHorizontalOverflow(page);
      expectEverythingStubbed(unstubbed);
    });

    test(`the quick bar next to the mouse${theme === 'dark' ? ', dark' : ''}`, async ({ page }) => {
      const { unstubbed } = await openChat(page, { ...RICH, theme });
      await fitViewportToPage(page);
      await messageAt(page, 302).hover();
      await expect(page.locator('.chat-quick.is-pointer .chat-quick-bar')).toBeVisible();
      await expect(page.locator('.chat-quick-backdrop')).toHaveCount(0);
      await expect(page.locator('.chat-quick-bar button')).toHaveCount(8);
      expect(await smallTargets(page)).toEqual([]);
      await expectBarInsideScreen(page);
      await expect(page).toHaveScreenshot(`v2-chat-quick-pointer${suffix}.png`, { fullPage: true });
      expectEverythingStubbed(unstubbed);
    });
  }

  test('a message with reactions has the « + » before « who reacted » @mobile', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 740 });
    const { unstubbed } = await openChat(page, { ...RICH, theme: 'dark' });
    await expect(messageAt(page, 303).locator('.chat-chip')).toHaveCount(4);
    await expect(messageAt(page, 303).locator('.chat-chip.is-add')).toBeVisible();
    await expect(messageAt(page, 302).locator('.chat-chip')).toHaveCount(0);
    expect(await smallTargets(page)).toEqual([]);
    expectEverythingStubbed(unstubbed);
  });

  test('the « + » opens the bar with the focus on the first reaction, dark', async ({ page }) => {
    const { unstubbed } = await openChat(page, { ...RICH, theme: 'dark' });
    await fitViewportToPage(page);
    await messageAt(page, 303).locator('.chat-chip.is-add').click();
    await expect(page.locator('.chat-quick.is-pointer .chat-quick-bar')).toBeVisible();
    await expect(page.locator('.chat-quick .chat-reaction-pick').first()).toBeFocused();
    await expectBarInsideScreen(page);
    await expect(page).toHaveScreenshot('v2-chat-quick-add-dark.png', { fullPage: true });
    expectEverythingStubbed(unstubbed);
  });

  test('the keyboard reaches the bar, Reply and the « + », dark', async ({ page }) => {
    const { unstubbed } = await openChat(page, { ...RICH, theme: 'dark' });
    await fitViewportToPage(page);
    await messageAt(page, 303).focus();
    await expect(page.locator('.chat-quick.is-pointer .chat-quick-bar')).toBeVisible();
    await expect(messageAt(page, 303)).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(page.locator('.chat-quick .chat-reaction-pick').first()).toBeFocused();
    for (let i = 0; i < 6; i += 1) await page.keyboard.press('ArrowRight');
    await expect(page.locator('.chat-quick button[aria-label="Reply"]')).toBeFocused();
    await expect(page).toHaveScreenshot('v2-chat-quick-keyboard-dark.png', { fullPage: true });
    // Tab goes on: ⋯, then the chips and the « + », then the next message.
    await page.keyboard.press('Tab');
    await expect(page.locator('.chat-quick button[aria-label="More"]')).toBeFocused();
    for (let i = 0; i < 3; i += 1) await page.keyboard.press('Tab');
    await expect(messageAt(page, 303).locator('.chat-chip.is-add')).toBeFocused();
    // Escape gives the message its focus back.
    await page.locator('.chat-quick .chat-reaction-pick').first().focus();
    await page.keyboard.press('Escape');
    await expect(page.locator('.chat-quick')).toHaveCount(0);
    await expect(messageAt(page, 303)).toBeFocused();
    expectEverythingStubbed(unstubbed);
  });

  test('Reply from the bar fills the preview above the composer', async ({ page }) => {
    const { unstubbed } = await openChat(page, { ...RICH, theme: 'dark' });
    await messageAt(page, 305).hover();
    await page.locator('.chat-quick-bar button[aria-label="Reply"]').click();
    await expect(page.locator('.chat-context')).toContainText('Replying to Hassam');
    await expect(page.locator('.chat-quick')).toHaveCount(0);
    await expect(page.locator('textarea')).toBeFocused();
    expectEverythingStubbed(unstubbed);
  });

  test('⋯ in the bar opens the full sheet, and a right click still does @mobile', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 740 });
    const { unstubbed } = await openChat(page, RICH);
    await longPress(messageAt(page, 306));
    await page.locator('.chat-quick button[aria-label="More"]').click();
    await expect(page.locator('.chat-sheet')).toBeVisible();
    await expect(page.locator('.chat-quick')).toHaveCount(0);
    await expect(page.locator('.chat-sheet-actions button')).toHaveText(['Reply', 'Copy text', 'Edit', 'Pin', 'Delete']);
    await page.keyboard.press('Escape');
    await messageAt(page, 306).click({ button: 'right' });
    await expect(page.locator('.chat-sheet')).toBeVisible();
    expectEverythingStubbed(unstubbed);
  });

  test('a bar that does not fit above a message is stacked under it, dark @mobile', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 740 });
    const { unstubbed } = await openChat(page, { chatMessages: data.chatMessagesFull, chatPinned: [data.chatPinnedMessage], groupMembers: data.chatMembers, theme: 'dark' });
    const message = messageAt(page, 230);
    // Scrolled so that the message sits right under the pinned message.
    await page.evaluate(() => {
      const pin = document.querySelector('.chat-pin').getBoundingClientRect().bottom;
      const top = document.querySelector('.chat-msg[data-message-id="230"]').getBoundingClientRect().top;
      window.scrollBy(0, top - pin - 6);
    });
    await page.waitForTimeout(200);
    await longPress(message);
    await expect(page.locator('.chat-quick-reacts')).toBeVisible();
    const [reacts, actions, box] = await Promise.all([
      page.locator('.chat-quick-reacts').boundingBox(),
      page.locator('.chat-quick-actions').boundingBox(),
      message.boundingBox(),
    ]);
    expect(reacts.y).toBeGreaterThanOrEqual(box.y + box.height);
    expect(actions.y).toBeGreaterThanOrEqual(reacts.y + reacts.height);
    await expectBarInsideScreen(page);
    await expect(page).toHaveScreenshot('v2-chat-quick-fallback-mobile-dark.png');
    expectEverythingStubbed(unstubbed);
  });

  for (const width of [320, 360]) {
    for (const own of [false, true]) {
      test(`no horizontal scroll at ${width} px at rest, with the bar open and while swiping a bubble of ${own ? 'mine' : 'another player'} @mobile`, async ({ page }) => {
        await page.setViewportSize({ width, height: 740 });
        const { unstubbed } = await openChat(page, { ...RICH, theme: 'dark' });
        const id = own ? 306 : 305;
        await expectNoHorizontalOverflow(page);
        await longPress(messageAt(page, id));
        await expect(page.locator('.chat-quick-reacts')).toBeVisible();
        await expectBarInsideScreen(page);
        await expectNoHorizontalOverflow(page);
        await page.keyboard.press('Escape');
        await expect(page.locator('.chat-quick')).toHaveCount(0);
        const { x, y } = await dragRight(messageAt(page, id), 200);
        await expectNoHorizontalOverflow(page);
        await releaseAt(messageAt(page, id), x + 200, y);
        await expectNoHorizontalOverflow(page);
        expectEverythingStubbed(unstubbed);
      });
    }
  }

  test('the widest bar at 320 px, dark @mobile', async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 740 });
    const { unstubbed } = await openChat(page, { ...RICH, theme: 'dark' });
    await fitViewportToPage(page);
    expect(await smallTargets(page)).toEqual([]);
    await longPress(messageAt(page, 305));
    await expect(page.locator('.chat-quick-reacts')).toBeVisible();
    await expectBarInsideScreen(page);
    expect(await smallTargets(page, '.chat-quick button')).toEqual([]);
    await expect(page).toHaveScreenshot('v2-chat-quick-touch-320-dark.png', { fullPage: true });
    expectEverythingStubbed(unstubbed);
  });

  test('a deleted message has no action at all @mobile', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 740 });
    const { unstubbed } = await openChat(page, RICH);
    const deleted = messageAt(page, 304);
    await expect(deleted).toHaveClass(/is-deleted/);
    await expect(deleted).not.toHaveAttribute('tabindex', /.*/);
    await longPress(deleted);
    const { x, y } = await dragRight(deleted, 70);
    await expect(page.locator('.chat-swipe-icon')).toHaveCount(0);
    await releaseAt(deleted, x + 70, y);
    await expect(page.locator('.chat-quick')).toHaveCount(0);
    await expect(page.locator('.chat-context')).toHaveCount(0);
    expectEverythingStubbed(unstubbed);
  });

  test('a link, a quote and a chip keep their action, without a bar @mobile', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 740 });
    const { unstubbed } = await openChat(page, RICH);
    const link = messageAt(page, 305).locator('.chat-link-out');
    await link.dispatchEvent('pointerdown', touchEvent(40, 300));
    await link.dispatchEvent('pointerup', touchEvent(40, 300));
    await expect(page.locator('.chat-quick')).toHaveCount(0);
    const quote = messageAt(page, 303).locator('.chat-quote');
    await quote.dispatchEvent('pointerdown', touchEvent(40, 300));
    await quote.dispatchEvent('pointerup', touchEvent(40, 300));
    await quote.click();
    await expect(page.locator('.chat-quick')).toHaveCount(0);
    await expect(page.locator('.chat-msg[data-message-id="302"].is-highlight')).toHaveCount(1);
    const chip = messageAt(page, 303).locator('.chat-chip.is-mine');
    await chip.dispatchEvent('pointerdown', touchEvent(40, 300));
    await chip.dispatchEvent('pointerup', touchEvent(40, 300));
    await expect(page.locator('.chat-quick')).toHaveCount(0);
    expectEverythingStubbed(unstubbed);
  });
});
