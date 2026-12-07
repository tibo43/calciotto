// GIFs in the Agora: the GIF panel (the composer's GIF button, or "/gif"
// typed in the composer) and a GIF sent into the thread. GIPHY is stubbed
// (fixtures/app.js): searches answer flat coloured SVGs named after the
// query.

const { test, expect } = require('@playwright/test');
const data = require('./fixtures/data');
const { gotoApp, expectEverythingStubbed, expectNoHorizontalOverflow } = require('./fixtures/app');

const CHAT = { features: [...data.features, 'chat'] };

async function openChat(page, options = {}) {
  const result = await gotoApp(page, '/chat', { ...CHAT, ...options });
  await expect(page.locator('.chat-page')).toBeVisible();
  return result;
}

// Every image of the GIF panel and the thread has loaded.
async function imagesLoaded(page) {
  await page.waitForFunction(() => [...document.querySelectorAll('.chat-gifs img, .chat-gif img')]
    .every((img) => img.complete && img.naturalWidth > 0));
}

test.describe('design v2 chat GIFs', () => {
  for (const mobile of [false, true]) {
    const tag = mobile ? ' @mobile' : '';
    const suffix = mobile ? '-mobile' : '';

    test(`the GIF button opens the trending GIFs${tag}`, async ({ page }) => {
      if (mobile) await page.setViewportSize({ width: 360, height: 740 });
      const { unstubbed } = await openChat(page);
      await page.getByRole('button', { name: 'Send a GIF' }).click();
      await expect(page.locator('.chat-gifs-item')).toHaveCount(9);
      await expect(page.locator('#chat-gif-search')).toBeFocused();
      await expect(page.locator('.chat-gifs-credit')).toHaveText('Powered by GIPHY');
      expect(page.giphyQueries).toEqual(['']);
      await imagesLoaded(page);
      await expect(page).toHaveScreenshot(`v2-chat-gif-picker${suffix}.png`);
      if (mobile) await expectNoHorizontalOverflow(page);
      expectEverythingStubbed(unstubbed);
    });
  }

  for (const theme of ['light', 'dark']) {
    const suffix = theme === 'dark' ? '-dark' : '';

    test(`/gif searches, Enter sends the first GIF${theme === 'dark' ? ', dark' : ''} @mobile`, async ({ page }) => {
      await page.setViewportSize({ width: 360, height: 740 });
      const { unstubbed } = await openChat(page, { theme });
      const input = page.locator('#chat-input');
      await input.fill('/gif goal');
      await expect(page.locator('.chat-gifs-hint')).toHaveText('GIFs for “goal” · Enter sends the first');
      await expect(page.locator('.chat-gifs-item').first()).toHaveAttribute('aria-label', 'goal GIF 1');
      await imagesLoaded(page);
      await expect(page).toHaveScreenshot(`v2-chat-gif-slash-mobile${suffix}.png`);

      const posted = page.waitForRequest((request) => request.url().includes('/chat/messages') && request.method() === 'POST');
      await input.press('Enter');
      const body = JSON.parse((await posted).postData());
      expect(body).toEqual({ text: '', gif: { id: 'goal1', width: 200, height: 150, title: 'goal GIF 1' } });
      await expect(page.locator('.chat-gifs')).toHaveCount(0);
      await expect(input).toHaveValue('');
      const sent = page.locator('.chat-gif img').last();
      await expect(sent).toHaveAttribute('src', 'https://media.giphy.com/media/goal1/200w.webp');
      await expect(sent).toHaveAttribute('alt', 'GIF: goal GIF 1');
      await imagesLoaded(page);
      await expect(page).toHaveScreenshot(`v2-chat-gif-sent-mobile${suffix}.png`);
      await expectNoHorizontalOverflow(page);
      expectEverythingStubbed(unstubbed);
    });
  }

  test('a GIF search GIPHY refuses says so, and Escape closes the panel', async ({ page }) => {
    const { unstubbed } = await openChat(page, { giphyStatus: 429 });
    await page.locator('#chat-input').fill('/gif goal');
    await expect(page.locator('.chat-gifs-state')).toHaveText('GIFs are unavailable right now. Try again later.');
    await page.locator('#chat-input').press('Escape');
    await expect(page.locator('.chat-gifs')).toHaveCount(0);
    await expect(page.locator('#chat-input')).toHaveValue('');
    expectEverythingStubbed(unstubbed);
  });
});
