import { mount } from '@vue/test-utils';
import ChatMessage, { swipeOffset } from '@/components/v2/ChatMessage.vue';

const message = (extra = {}) => ({
  id: 7, revision: 7, author_id: 'marco', author_name: 'Marco', text: 'River park, 10:30.', created_at: '2026-12-04T10:00:00.000Z',
  mentions: [], reactions: [], ...extra,
});

function mountMessage(props = {}, options = {}) {
  return mount(ChatMessage, {
    attachTo: document.body,
    props: { message: message(), myId: 'me', authorName: 'Marco', ...props },
    ...options,
  });
}

const touch = (extra = {}) => ({ pointerType: 'touch', clientX: 100, clientY: 200, ...extra });
const down = (root, extra) => root.trigger('pointerdown', touch(extra));
const moveTo = (root, dx, dy = 0) => root.trigger('pointermove', touch({ clientX: 100 + dx, clientY: 200 + dy }));
const lastEmit = (wrapper, name) => (wrapper.emitted(name) || []).slice(-1)[0];

describe('ChatMessage quick actions', () => {
  let wrapper;
  afterEach(() => {
    if (wrapper) wrapper.unmount();
    wrapper = null;
    vi.useRealTimers();
    delete navigator.vibrate;
  });

  describe('swipe to reply', () => {
    it('offers no reply below the threshold, and shows the icon growing', async () => {
      wrapper = mountMessage();
      const root = wrapper.get('.chat-msg');
      await down(root);
      await moveTo(root, 40);
      expect(Number(wrapper.get('.chat-swipe-icon').element.style.opacity)).toBeCloseTo(40 / 56, 3);
      expect(wrapper.find('.chat-swipe-icon.is-armed').exists()).toBe(false);
      expect(Number(/scale\(([\d.]+)\)/.exec(wrapper.get('.chat-swipe-icon').element.style.transform)[1])).toBeCloseTo(0.6 + 0.4 * (40 / 56), 4);
      expect(root.element.style.transform).toBe('translateX(40px)');
      await root.trigger('pointerup', touch({ clientX: 140 }));
      expect(wrapper.emitted('reply')).toBeUndefined();
      expect(wrapper.emitted('quick')).toBeUndefined();
    });

    it('arms past 56 px and replies on release', async () => {
      wrapper = mountMessage();
      const root = wrapper.get('.chat-msg');
      await down(root);
      await moveTo(root, 60);
      const icon = wrapper.get('.chat-swipe-icon');
      expect(icon.classes()).toContain('is-armed');
      expect(icon.element.style.opacity).toBe('1');
      expect(icon.element.style.transform).toBe('none');
      await root.trigger('pointerup', touch({ clientX: 160 }));
      expect(wrapper.emitted('reply')).toHaveLength(1);
      expect(wrapper.emitted('reply')[0][0].id).toBe(7);
      expect(root.element.style.transform).toBe('');
    });

    it('never draws the bubble past 80 px, nor left of where it rests', async () => {
      wrapper = mountMessage();
      const root = wrapper.get('.chat-msg');
      await down(root);
      await moveTo(root, 200);
      expect(root.element.style.transform).toBe('translateX(80px)');
      await moveTo(root, 300);
      expect(root.element.style.transform).toBe('translateX(80px)');
      expect(swipeOffset(-30)).toBe(0);
      expect(swipeOffset(56)).toBe(56);
      expect(swipeOffset(96)).toBe(72);
    });

    it('does not stretch with reduced motion', () => {
      expect(swipeOffset(200, true)).toBe(56);
      expect(swipeOffset(30, true)).toBe(30);
    });

    it('vibrates once when it arms, and again only after dropping under the threshold', async () => {
      navigator.vibrate = vi.fn();
      wrapper = mountMessage();
      const root = wrapper.get('.chat-msg');
      await down(root);
      await moveTo(root, 30);
      expect(navigator.vibrate).not.toHaveBeenCalled();
      await moveTo(root, 60);
      await moveTo(root, 80);
      await moveTo(root, 120);
      expect(navigator.vibrate).toHaveBeenCalledTimes(1);
      await moveTo(root, 40);
      await moveTo(root, 70);
      expect(navigator.vibrate).toHaveBeenCalledTimes(2);
    });

    it('goes back without replying when the gesture is cancelled', async () => {
      wrapper = mountMessage();
      const root = wrapper.get('.chat-msg');
      await down(root);
      await moveTo(root, 70);
      await root.trigger('pointercancel', touch());
      expect(wrapper.emitted('reply')).toBeUndefined();
      expect(root.element.style.transform).toBe('');
    });

    it('is not a swipe when the finger goes up or sideways more than it goes right', async () => {
      wrapper = mountMessage();
      const root = wrapper.get('.chat-msg');
      await down(root);
      await moveTo(root, 60, 40);
      await root.trigger('pointerup', touch({ clientX: 160, clientY: 240 }));
      expect(wrapper.emitted('reply')).toBeUndefined();
      expect(wrapper.find('.chat-swipe-icon').exists()).toBe(false);
    });

    it('does not swipe with a mouse', async () => {
      wrapper = mountMessage();
      const root = wrapper.get('.chat-msg');
      await root.trigger('pointerdown', { pointerType: 'mouse', clientX: 100, clientY: 200 });
      await root.trigger('pointermove', { pointerType: 'mouse', clientX: 180, clientY: 200 });
      expect(wrapper.find('.chat-swipe-icon').exists()).toBe(false);
    });

    it('closes an open bar before the bubble moves', async () => {
      wrapper = mountMessage({ quickOpen: true, quickVariant: 'touch' });
      const root = wrapper.get('.chat-msg');
      await down(root);
      await moveTo(root, 30);
      expect(wrapper.emitted('quick-close')).toHaveLength(1);
    });
  });

  describe('long press', () => {
    it('does nothing on a plain tap', async () => {
      wrapper = mountMessage();
      const root = wrapper.get('.chat-msg');
      await down(root);
      await root.trigger('pointerup', touch());
      expect(wrapper.emitted('quick')).toBeUndefined();
      expect(wrapper.emitted('menu')).toBeUndefined();
    });

    it('is not a long press when the finger moved more than 10 px', async () => {
      vi.useFakeTimers();
      wrapper = mountMessage();
      const root = wrapper.get('.chat-msg');
      await down(root);
      await moveTo(root, 4, 14);
      vi.advanceTimersByTime(500);
      await root.trigger('pointerup', touch({ clientY: 214 }));
      expect(wrapper.emitted('quick')).toBeUndefined();
    });

    it('opens the bar after 450 ms, not the sheet, and the release does nothing more', async () => {
      vi.useFakeTimers();
      navigator.vibrate = vi.fn();
      wrapper = mountMessage();
      const root = wrapper.get('.chat-msg');
      await down(root);
      vi.advanceTimersByTime(449);
      expect(wrapper.emitted('quick')).toBeUndefined();
      vi.advanceTimersByTime(2);
      expect(wrapper.emitted('quick')).toHaveLength(1);
      expect(lastEmit(wrapper, 'quick')[1]).toEqual({ variant: 'touch', focus: false });
      expect(navigator.vibrate).toHaveBeenCalledWith(10);
      await root.trigger('pointerup', touch());
      expect(wrapper.emitted('quick')).toHaveLength(1);
      expect(wrapper.emitted('menu')).toBeUndefined();
    });

    it('keeps the action of a quote', async () => {
      wrapper = mountMessage({ message: message({ reply_to: { id: 3, author_id: 'me', author_name: 'Me', text: 'Who brings the ball?', deleted: false } }) });
      const quote = wrapper.get('.chat-quote');
      await quote.trigger('pointerdown', touch());
      await quote.trigger('pointerup', touch());
      await quote.trigger('click');
      expect(wrapper.emitted('quick')).toBeUndefined();
      expect(lastEmit(wrapper, 'jump')).toEqual([3]);
    });

    it('keeps the action of a link, of a reaction chip and of the « + »', async () => {
      wrapper = mountMessage({
        message: message({ text: 'See https://agoran.app/pitches', reactions: [{ reaction: 'like', player_ids: ['luca'] }] }),
      });
      for (const selector of ['.chat-link-out', '.chat-chip:not(.is-add):not(.is-who)']) {
        const target = wrapper.get(selector);
        await target.trigger('pointerdown', touch());
        await target.trigger('pointerup', touch());
        expect(wrapper.emitted('quick')).toBeUndefined();
      }
      await wrapper.get('.chat-chip:not(.is-add):not(.is-who)').trigger('click');
      expect(lastEmit(wrapper, 'react')[1]).toBe('like');
    });

    it('ignores what happens inside the bar', async () => {
      wrapper = mountMessage({ quickOpen: true, quickVariant: 'touch' });
      const pick = wrapper.get('.chat-quick .chat-reaction-pick');
      await pick.trigger('pointerdown', touch());
      await pick.trigger('pointerup', touch());
      expect(wrapper.emitted('quick')).toBeUndefined();
    });
  });

  describe('right click', () => {
    it('opens the full sheet with a mouse', async () => {
      wrapper = mountMessage();
      await wrapper.get('.chat-msg').trigger('contextmenu');
      expect(wrapper.emitted('menu')).toHaveLength(1);
    });

    it('only prevents the browser menu after a finger, the long press opens the bar', async () => {
      wrapper = mountMessage();
      const root = wrapper.get('.chat-msg');
      await down(root);
      await root.trigger('contextmenu');
      expect(wrapper.emitted('menu')).toBeUndefined();
    });
  });

  describe('messages without an action', () => {
    const cases = {
      'a deleted message': { message: message({ deleted_at: '2026-12-04T10:05:00.000Z', deleted_by: 'marco', text: '' }) },
      'an unsent message': { message: { localId: 'local-1', author_id: 'me', text: 'Sending', status: 'sending', created_at: '2026-12-04T10:00:00.000Z', mentions: [], reactions: [] } },
    };
    for (const [name, props] of Object.entries(cases)) {
      it(`${name}: no tabindex, no swipe, no bar, no « + »`, async () => {
        wrapper = mountMessage(props);
        const root = wrapper.get('.chat-msg');
        expect(root.attributes('tabindex')).toBeUndefined();
        expect(wrapper.find('.chat-chip.is-add').exists()).toBe(false);
        await down(root);
        await moveTo(root, 70);
        await root.trigger('pointerup', touch({ clientX: 170 }));
        await root.trigger('contextmenu');
        await root.trigger('pointerenter', { pointerType: 'mouse' });
        await root.trigger('keydown', { key: 'Enter' });
        for (const event of ['reply', 'quick', 'menu', 'peek']) expect(wrapper.emitted(event)).toBeUndefined();
        expect(wrapper.find('.chat-swipe-icon').exists()).toBe(false);
      });
    }
  });

  describe('the « + »', () => {
    it('is absent without a reaction', () => {
      wrapper = mountMessage();
      expect(wrapper.find('.chat-reactions').exists()).toBe(false);
      expect(wrapper.find('.chat-chip.is-add').exists()).toBe(false);
    });

    it('closes the row of reactions, before « who reacted »', () => {
      wrapper = mountMessage({ message: message({ reactions: [{ reaction: 'like', player_ids: ['luca'] }, { reaction: 'fire', player_ids: ['me'] }] }) });
      const chips = wrapper.findAll('.chat-chip');
      expect(chips).toHaveLength(4);
      expect(chips[2].classes()).toContain('is-add');
      expect(chips[3].classes()).toContain('is-who');
      expect(chips[2].attributes('aria-label')).toBe('Add reaction');
    });

    it('opens the bar for a mouse or the keyboard, with the focus in it, and for a finger without', async () => {
      wrapper = mountMessage({ message: message({ reactions: [{ reaction: 'like', player_ids: ['luca'] }] }) });
      await wrapper.get('.chat-chip.is-add').trigger('click');
      expect(lastEmit(wrapper, 'quick')[1]).toEqual({ variant: 'pointer', focus: true });
      await wrapper.get('.chat-chip.is-add').trigger('click', { pointerType: 'touch' });
      expect(lastEmit(wrapper, 'quick')[1]).toEqual({ variant: 'touch', focus: false });
      expect(wrapper.emitted('react')).toBeUndefined();
    });

    it('takes a finger from the pointerdown when the click does not say', async () => {
      wrapper = mountMessage({ message: message({ reactions: [{ reaction: 'like', player_ids: ['luca'] }] }) });
      const add = wrapper.get('.chat-chip.is-add');
      await add.trigger('pointerdown', touch());
      await add.trigger('pointerup', touch());
      await add.trigger('click');
      expect(lastEmit(wrapper, 'quick')[1]).toEqual({ variant: 'touch', focus: false });
    });
  });

  describe('mouse', () => {
    it('tells the page when the pointer comes and goes, the mouse only', async () => {
      wrapper = mountMessage();
      const root = wrapper.get('.chat-msg');
      await root.trigger('pointerenter', { pointerType: 'touch' });
      expect(wrapper.emitted('peek')).toBeUndefined();
      await root.trigger('pointerenter', { pointerType: 'mouse' });
      expect(wrapper.emitted('peek')).toHaveLength(1);
      await root.trigger('pointerleave', { pointerType: 'mouse' });
      expect(wrapper.emitted('unpeek')).toHaveLength(1);
    });

    it('outlines the bubble while the pointer bar is open', () => {
      wrapper = mountMessage({ quickOpen: true, quickVariant: 'pointer' });
      expect(wrapper.get('.chat-msg').classes()).toContain('is-peek');
      expect(wrapper.get('.chat-msg').classes()).not.toContain('is-quick');
    });
  });

  describe('keyboard', () => {
    it('makes the message a tab stop', () => {
      wrapper = mountMessage();
      expect(wrapper.get('.chat-msg').attributes('tabindex')).toBe('0');
    });

    it('asks for the bar, with the focus in it, on Enter and Space', async () => {
      wrapper = mountMessage();
      const root = wrapper.get('.chat-msg');
      await root.trigger('keydown', { key: 'Enter' });
      expect(lastEmit(wrapper, 'quick')[1]).toEqual({ variant: 'pointer', focus: true });
      await root.trigger('keydown', { key: ' ' });
      expect(wrapper.emitted('quick')).toHaveLength(2);
    });

    it('puts the focus on the first reaction when the bar is already open', async () => {
      wrapper = mountMessage({ quickOpen: true, quickVariant: 'pointer' });
      await wrapper.get('.chat-msg').trigger('keydown', { key: 'Enter' });
      expect(document.activeElement.classList.contains('chat-reaction-pick')).toBe(true);
      expect(document.activeElement.getAttribute('aria-label')).toBe('Like');
      expect(wrapper.emitted('quick')).toBeUndefined();
    });

    it('moves the focus with the arrows, round the bar, and to its ends', async () => {
      wrapper = mountMessage({ quickOpen: true, quickVariant: 'pointer', quickFocus: true });
      await wrapper.vm.$nextTick();
      await wrapper.vm.$nextTick();
      const buttons = wrapper.findAll('.chat-quick button');
      expect(buttons).toHaveLength(8);
      expect(document.activeElement).toBe(buttons[0].element);
      await buttons[0].trigger('keydown', { key: 'ArrowRight' });
      expect(document.activeElement).toBe(buttons[1].element);
      await buttons[1].trigger('keydown', { key: 'ArrowLeft' });
      await buttons[0].trigger('keydown', { key: 'ArrowLeft' });
      expect(document.activeElement).toBe(buttons[7].element);
      await buttons[7].trigger('keydown', { key: 'ArrowRight' });
      expect(document.activeElement).toBe(buttons[0].element);
      await buttons[0].trigger('keydown', { key: 'End' });
      expect(document.activeElement).toBe(buttons[7].element);
      await buttons[7].trigger('keydown', { key: 'Home' });
      expect(document.activeElement).toBe(buttons[0].element);
    });

    it('closes on Escape from the bar, and gives the focus back to the message', async () => {
      wrapper = mountMessage({ quickOpen: true, quickVariant: 'pointer', quickFocus: true });
      await wrapper.vm.$nextTick();
      await wrapper.vm.$nextTick();
      await wrapper.get('.chat-quick button').trigger('keydown', { key: 'Escape' });
      expect(wrapper.emitted('quick-close')).toHaveLength(1);
      await wrapper.setProps({ quickOpen: false });
      expect(document.activeElement).toBe(wrapper.get('.chat-msg').element);
      // Giving the focus back does not open the bar again.
      expect(wrapper.emitted('quick')).toBeUndefined();
    });

    it('closes when the focus leaves the message and its bar', async () => {
      wrapper = mountMessage({ quickOpen: true, quickVariant: 'pointer' });
      const root = wrapper.get('.chat-msg');
      await root.trigger('focusout', { relatedTarget: wrapper.get('.chat-quick button').element });
      expect(wrapper.emitted('quick-close')).toBeUndefined();
      await root.trigger('focusout', { relatedTarget: document.body });
      expect(wrapper.emitted('quick-close')).toHaveLength(1);
    });
  });

  describe('the bar', () => {
    it('sends the reaction, Reply and ⋯ of its message', async () => {
      wrapper = mountMessage({ quickOpen: true, quickVariant: 'touch' });
      const bar = wrapper.get('.chat-quick');
      expect(bar.attributes('role')).toBe('toolbar');
      expect(bar.get('.chat-quick-reacts').attributes('role')).toBe('group');
      expect(bar.findAll('.chat-reaction-pick')).toHaveLength(6);
      await bar.get('.chat-reaction-pick[aria-label="Goal!"]').trigger('click');
      expect(lastEmit(wrapper, 'react')[1]).toBe('great');
      await bar.get('.is-reply').trigger('click');
      expect(lastEmit(wrapper, 'reply')[0].id).toBe(7);
      await bar.get('button[aria-label="More"]').trigger('click');
      expect(lastEmit(wrapper, 'menu')[0].id).toBe(7);
      expect(bar.get('button[aria-label="More"]').attributes('title')).toBe('More actions');
    });

    it('marks the reaction already chosen', () => {
      wrapper = mountMessage({ message: message({ reactions: [{ reaction: 'fire', player_ids: ['me'] }] }), quickOpen: true, quickVariant: 'pointer' });
      expect(wrapper.get('.chat-quick .chat-reaction-pick.is-mine').attributes('aria-pressed')).toBe('true');
      expect(wrapper.findAll('.chat-quick .chat-reaction-pick[aria-pressed="false"]')).toHaveLength(5);
    });

    it('draws one toolbar with Reply and ⋯ as icons for a mouse', () => {
      wrapper = mountMessage({ quickOpen: true, quickVariant: 'pointer' });
      expect(wrapper.get('.chat-quick').attributes('role')).toBe('toolbar');
      expect(wrapper.find('.chat-quick-reacts').exists()).toBe(false);
      expect(wrapper.get('.chat-quick-bar').text()).toBe('');
    });
  });
});

describe('ChatMessage GIF', () => {
  it('shows a GIF from its GIPHY id, at most 220 px wide, with its title as the alt text', () => {
    const wrapper = mountMessage({ message: message({ text: '', gif: { id: 'abc123', width: 400, height: 300, title: 'Goal celebration' } }) });
    const img = wrapper.get('.chat-bubble.is-gif .chat-gif img');
    expect(img.attributes('src')).toBe('https://media.giphy.com/media/abc123/200w.webp');
    expect(img.attributes('width')).toBe('220');
    expect(img.attributes('height')).toBe('165');
    expect(img.attributes('alt')).toBe('GIF: Goal celebration');
    expect(wrapper.find('.chat-text').exists()).toBe(false);
    wrapper.unmount();
  });

  it('shows no image for a deleted GIF, and quotes a GIF reply as "GIF"', () => {
    const deleted = mountMessage({ message: message({ text: '', gif: null, deleted_at: '2026-12-04T11:00:00Z', deleted_by: 'marco' }) });
    expect(deleted.find('.chat-gif').exists()).toBe(false);
    deleted.unmount();
    const reply = mountMessage({ message: message({ reply_to: { id: 3, author_id: 'luca', author_name: 'Luca', text: '', gif: true, deleted: false } }) });
    expect(reply.get('.chat-quote span').text()).toBe('GIF');
    reply.unmount();
  });
});
