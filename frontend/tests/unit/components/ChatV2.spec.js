import { mount, flushPromises } from '@vue/test-utils';
import ChatV2 from '@/components/v2/ChatV2.vue';
import {
  deleteChatMessage, editChatMessage, getChatMessages, getChatMute, getGroupMembers, getPinnedChatMessages, getSeasons,
  pinChatMessage, postChatMessage, reactToChatMessage, removeChatReaction, sendChatTyping, setChatMute,
} from '@/services/api';
import { resolveActiveGroup } from '@/services/activeGroup';
import { createChatStream } from '@/services/chatStream';

vi.mock('@/services/api', () => ({
  getChatMessages: vi.fn(),
  getSeasons: vi.fn(),
  postChatMessage: vi.fn(),
  editChatMessage: vi.fn(),
  deleteChatMessage: vi.fn(),
  reactToChatMessage: vi.fn(),
  removeChatReaction: vi.fn(),
  pinChatMessage: vi.fn(),
  unpinChatMessage: vi.fn(),
  getPinnedChatMessages: vi.fn(),
  searchChatMessages: vi.fn(),
  sendChatTyping: vi.fn(),
  getChatMute: vi.fn(),
  setChatMute: vi.fn(),
  getGroupMembers: vi.fn(),
  getToken: vi.fn(() => ''),
}));
vi.mock('@/services/activeGroup', () => ({ resolveActiveGroup: vi.fn(), setActiveGroupId: vi.fn() }));
vi.mock('@/services/chatStream', () => ({ createChatStream: vi.fn() }));
vi.mock('@/services/chatUnread', async (original) => ({
  ...(await original()),
  chatUnread: { groups: { g2: { count: 3, capped: false } } },
  markChatRead: vi.fn(),
  readMarker: vi.fn(() => 0),
}));
vi.mock('@/services/chatThread', async (original) => ({ ...(await original()), currentPlayerId: () => 'me' }));

const iso = (min) => new Date(2026, 11, 4, 10, min).toISOString();
const entry = (id, author, text, min = id) => ({
  id, revision: id, author_id: author, author_name: author === 'me' ? 'Me' : 'Marco', text, created_at: iso(min), mentions: [], reactions: [],
});

let streamOptions;
let replace;
function mountChat(messages = [], { role = 'member', query = {}, pinned = [], groups = [], switchChatGroup = null } = {}) {
  resolveActiveGroup.mockResolvedValue({ groups: [{ id: 'g1', name: 'Giovedì Calciotto', role }, ...groups], activeGroupId: 'g1' });
  getSeasons.mockResolvedValue(['2026-2027']);
  getChatMessages.mockResolvedValue({ messages, hasMore: false, hasNewer: false });
  getGroupMembers.mockResolvedValue([{ id: 'me', name: 'Me' }, { id: 'marco', name: 'Marco' }, { id: 'luca', name: 'Luca Rossi' }]);
  getChatMute.mockResolvedValue(false);
  getPinnedChatMessages.mockResolvedValue(pinned);
  sendChatTyping.mockResolvedValue();
  createChatStream.mockImplementation((groupId, options) => {
    streamOptions = options;
    return { start: vi.fn(), stop: vi.fn() };
  });
  replace = vi.fn();
  const v2Context = { groups: [], seasons: [], groupId: '', season: '', hide: false, chatTitle: '', chatSub: '' };
  const wrapper = mount(ChatV2, {
    attachTo: document.body,
    global: {
      provide: { v2Context, switchChatGroup },
      mocks: { $route: { query }, $router: { replace } },
    },
  });
  return { wrapper, v2Context };
}

async function type(wrapper, text) {
  await wrapper.get('textarea').setValue(text);
  await wrapper.get('form').trigger('submit');
}

const bubbles = (wrapper) => wrapper.findAll('.chat-bubble').map((b) => b.text());

async function openMenu(wrapper, index = 0) {
  await wrapper.findAll('.chat-msg')[index].trigger('contextmenu');
  return wrapper.get('.chat-sheet');
}

const menuButton = (wrapper, label) => wrapper.findAll('.chat-sheet-actions button').find((b) => b.text() === label);

describe('ChatV2', () => {
  let wrapper;
  beforeEach(() => {
    vi.clearAllMocks();
    window.scrollTo = vi.fn();
    window.scrollBy = vi.fn();
    Element.prototype.scrollIntoView = vi.fn();
  });
  afterEach(() => {
    if (wrapper) wrapper.unmount();
    wrapper = null;
    vi.useRealTimers();
  });

  it('fills the header context and shows the empty state', async () => {
    let v2Context;
    ({ wrapper, v2Context } = mountChat([]));
    await flushPromises();
    expect(v2Context.chatTitle).toBe('Giovedì Calciotto');
    expect(v2Context.chatSub).toBe('Agora');
    expect(v2Context.groupId).toBe('g1');
    expect(wrapper.get('.chat-empty h2').text()).toBe('Say hi to the group');
    expect(wrapper.get('.chat-send').attributes('aria-disabled')).toBe('true');
  });

  it('hides the top bar selects, and switches group through its own picker', async () => {
    const switchChatGroup = vi.fn();
    let v2Context;
    ({ wrapper, v2Context } = mountChat([], { groups: [{ id: 'g2', name: 'Sunday League', role: 'member' }], switchChatGroup }));
    await flushPromises();
    expect(v2Context.hide).toBe(true);
    expect(wrapper.find('.cgp-dot').exists()).toBe(true);
    await wrapper.get('.cgp-toggle').trigger('click');
    expect(wrapper.findAll('.pick-badge').map((badge) => badge.text())).toEqual(['3']);
    await wrapper.findAll('.pick-item')[1].trigger('click');
    expect(switchChatGroup).toHaveBeenCalledWith('g2');
    // The phone header's picker goes through the same path.
    v2Context.onGroup('g2');
    expect(switchChatGroup).toHaveBeenCalledTimes(2);
    v2Context.onGroup('g1');
    expect(switchChatGroup).toHaveBeenCalledTimes(2);
    wrapper.unmount();
    wrapper = null;
    expect(v2Context.hide).toBe(false);
  });

  it('loads the history, then opens the stream resuming after its highest revision', async () => {
    ({ wrapper } = mountChat([entry(1, 'marco', 'Hello'), entry(4, 'marco', 'Anyone?')]));
    await flushPromises();
    expect(getChatMessages.mock.invocationCallOrder[0]).toBeLessThan(createChatStream.mock.invocationCallOrder[0]);
    expect(streamOptions.lastRevision()).toBe(4);
  });

  it('keeps messages the stream delivered while a reset reloads the history', async () => {
    ({ wrapper } = mountChat([entry(1, 'marco', 'Old')]));
    await flushPromises();
    let resolve;
    getChatMessages.mockReturnValueOnce(new Promise((r) => { resolve = r; }));
    const reload = streamOptions.onReset();
    await streamOptions.onMessage(entry(9, 'marco', 'Live'));
    resolve({ messages: [entry(7, 'marco', 'Page')], hasMore: true, hasNewer: false });
    await reload;
    await flushPromises();
    expect(bubbles(wrapper)).toEqual(['Marco: Page', 'Marco: Live']);
  });

  it('sends optimistically, then shows the server message', async () => {
    let resolve;
    postChatMessage.mockReturnValue(new Promise((r) => { resolve = r; }));
    ({ wrapper } = mountChat([entry(1, 'marco', 'Hello')]));
    await flushPromises();
    await type(wrapper, '  See you there.  ');
    await flushPromises();
    expect(postChatMessage).toHaveBeenCalledWith('g1', 'See you there.', { replyToId: 0, mentions: [] });
    expect(wrapper.get('.chat-line.is-sending').text()).toContain('See you there.');
    expect(wrapper.text()).toContain('Sending…');
    resolve(entry(2, 'me', 'See you there.'));
    await flushPromises();
    expect(wrapper.find('.chat-line.is-sending').exists()).toBe(false);
    expect(wrapper.findAll('.chat-group.is-mine .chat-bubble')).toHaveLength(1);
  });

  it('merges the stream copy of my message with its POST answer', async () => {
    let resolve;
    postChatMessage.mockReturnValue(new Promise((r) => { resolve = r; }));
    ({ wrapper } = mountChat([]));
    await flushPromises();
    await type(wrapper, 'Hi');
    await streamOptions.onMessage(entry(5, 'me', 'Hi'));
    await flushPromises();
    resolve(entry(5, 'me', 'Hi'));
    await flushPromises();
    expect(wrapper.findAll('.chat-bubble')).toHaveLength(1);
    await streamOptions.onMessage(entry(5, 'me', 'Hi'));
    expect(wrapper.findAll('.chat-bubble')).toHaveLength(1);
  });

  it('marks a failed send, retries it, or discards it', async () => {
    postChatMessage.mockRejectedValueOnce({ response: { status: 429, data: { code: 'rate_limited' } } });
    ({ wrapper } = mountChat([]));
    await flushPromises();
    await type(wrapper, 'Hi');
    await flushPromises();
    expect(wrapper.get('.chat-line.is-failed').text()).toContain('Hi');
    expect(wrapper.get('.chat-failed').text()).toContain('Not sent');
    postChatMessage.mockResolvedValueOnce(entry(3, 'me', 'Hi'));
    const [retry] = wrapper.findAll('.chat-failed-btn');
    await retry.trigger('click');
    await flushPromises();
    expect(wrapper.find('.chat-failed').exists()).toBe(false);
    expect(postChatMessage).toHaveBeenCalledTimes(2);

    postChatMessage.mockRejectedValueOnce(new Error('network'));
    await type(wrapper, 'Again');
    await flushPromises();
    await wrapper.findAll('.chat-failed-btn')[1].trigger('click');
    expect(wrapper.find('.chat-failed').exists()).toBe(false);
    expect(wrapper.text()).not.toContain('Again');
  });

  it('replaces a message the stream sends again at a higher revision', async () => {
    ({ wrapper } = mountChat([entry(1, 'marco', 'Hello'), entry(2, 'marco', 'Anyone?')]));
    await flushPromises();
    await streamOptions.onMessage({ ...entry(1, 'marco', 'Hello, edited'), revision: 5, edited_at: iso(30) });
    await streamOptions.onMessage({ ...entry(2, 'marco', 'stale copy'), revision: 1 });
    await flushPromises();
    expect(bubbles(wrapper)).toEqual(['Marco: Hello, editededited', 'Marco: Anyone?']);
  });

  it('adds messages from the stream', async () => {
    ({ wrapper } = mountChat([entry(1, 'marco', 'Hello')]));
    await flushPromises();
    await streamOptions.onMessage(entry(2, 'marco', 'Anyone?'));
    expect(bubbles(wrapper)).toEqual(['Marco: Hello', 'Marco: Anyone?']);
  });

  it('shows the counter from 900 runes and blocks past 1000', async () => {
    ({ wrapper } = mountChat([]));
    await flushPromises();
    await wrapper.get('textarea').setValue('a'.repeat(1001));
    expect(wrapper.get('.chat-counter').classes()).toContain('is-over');
    expect(wrapper.get('.chat-send').attributes('aria-disabled')).toBe('true');
  });

  describe('message actions', () => {
    it('offers edit on my own messages only, and asks before deleting', async () => {
      ({ wrapper } = mountChat([entry(1, 'marco', 'Theirs'), entry(2, 'me', 'Mine')]));
      await flushPromises();
      await openMenu(wrapper, 0);
      const labels = () => wrapper.findAll('.chat-sheet-actions button').map((b) => b.text());
      expect(labels()).toEqual(['Reply', 'Copy text']);
      await wrapper.get('.chat-sheet-backdrop').trigger('click');
      expect(wrapper.find('.chat-sheet').exists()).toBe(false);

      await openMenu(wrapper, 1);
      expect(labels()).toEqual(['Reply', 'Copy text', 'Edit', 'Delete']);
      deleteChatMessage.mockResolvedValue({ ...entry(2, 'me', ''), revision: 9, deleted_at: iso(40), deleted_by: 'me' });
      await menuButton(wrapper, 'Delete').trigger('click');
      expect(deleteChatMessage).not.toHaveBeenCalled();
      expect(wrapper.get('.chat-sheet-confirm').text()).toContain('Delete this message for everyone?');
      await wrapper.get('.chat-sheet-confirm .is-danger').trigger('click');
      await flushPromises();
      expect(deleteChatMessage).toHaveBeenCalledWith('g1', 2);
      expect(wrapper.findAll('.chat-msg')[1].classes()).toContain('is-deleted');
      expect(wrapper.findAll('.chat-msg')[1].text()).toContain('Message deleted');
    });

    it('lets an admin delete and pin anyone\'s message', async () => {
      ({ wrapper } = mountChat([entry(1, 'marco', 'Rules')], { role: 'admin' }));
      await flushPromises();
      await openMenu(wrapper, 0);
      expect(wrapper.findAll('.chat-sheet-actions button').map((b) => b.text())).toEqual(['Reply', 'Copy text', 'Pin', 'Delete']);
      pinChatMessage.mockResolvedValue({ ...entry(1, 'marco', 'Rules'), revision: 3, pinned_at: iso(50), pinned_by: 'me' });
      await menuButton(wrapper, 'Pin').trigger('click');
      await flushPromises();
      expect(pinChatMessage).toHaveBeenCalledWith('g1', 1);
      expect(wrapper.get('.chat-pin').text()).toContain('Rules');
    });

    it('replies with a quote and sends the reply id', async () => {
      postChatMessage.mockReturnValue(new Promise(() => {}));
      ({ wrapper } = mountChat([entry(1, 'marco', 'Who brings the ball?')]));
      await flushPromises();
      await openMenu(wrapper, 0);
      await menuButton(wrapper, 'Reply').trigger('click');
      expect(wrapper.get('.chat-context').text()).toContain('Replying to Marco');
      await type(wrapper, 'Me');
      await flushPromises();
      expect(postChatMessage).toHaveBeenCalledWith('g1', 'Me', { replyToId: 1, mentions: [] });
      expect(wrapper.find('.chat-context').exists()).toBe(false);
      expect(wrapper.get('.chat-line.is-sending .chat-quote').text()).toContain('Who brings the ball?');
    });

    it('edits my message in the composer and shows it as edited', async () => {
      ({ wrapper } = mountChat([entry(1, 'me', 'See you at 8')]));
      await flushPromises();
      await wrapper.get('textarea').setValue('draft kept');
      await openMenu(wrapper, 0);
      await menuButton(wrapper, 'Edit').trigger('click');
      expect(wrapper.get('textarea').element.value).toBe('See you at 8');
      expect(wrapper.get('.chat-context').text()).toContain('Edit message');
      editChatMessage.mockResolvedValue({ ...entry(1, 'me', 'See you at 9'), revision: 4, edited_at: iso(20) });
      await type(wrapper, 'See you at 9');
      await flushPromises();
      expect(editChatMessage).toHaveBeenCalledWith('g1', 1, 'See you at 9', []);
      expect(postChatMessage).not.toHaveBeenCalled();
      expect(wrapper.get('.chat-edited').text()).toBe('edited');
      expect(wrapper.get('textarea').element.value).toBe('draft kept');
    });

    it('toggles a reaction from the bar and from its chip', async () => {
      ({ wrapper } = mountChat([entry(1, 'marco', 'Goal of the season')]));
      await flushPromises();
      await openMenu(wrapper, 0);
      reactToChatMessage.mockResolvedValue({ ...entry(1, 'marco', 'Goal of the season'), revision: 2, reactions: [{ reaction: 'great', player_ids: ['me'] }] });
      await wrapper.get('.chat-reaction-pick[aria-label="Goal!"]').trigger('click');
      await flushPromises();
      expect(reactToChatMessage).toHaveBeenCalledWith('g1', 1, 'great');
      const chip = wrapper.get('.chat-chip.is-mine');
      expect(chip.text()).toBe('1');
      removeChatReaction.mockResolvedValue({ ...entry(1, 'marco', 'Goal of the season'), revision: 3 });
      await chip.trigger('click');
      await flushPromises();
      expect(removeChatReaction).toHaveBeenCalledWith('g1', 1);
      expect(wrapper.find('.chat-chip.is-mine').exists()).toBe(false);
    });

    it('lists who reacted', async () => {
      ({ wrapper } = mountChat([{ ...entry(1, 'me', 'Pizza after?'), reactions: [{ reaction: 'beer', player_ids: ['marco', 'me'] }] }]));
      await flushPromises();
      await wrapper.get('.chat-chip.is-who').trigger('click');
      const names = wrapper.findAll('.chat-reactors-name').map((n) => n.text());
      expect(names).toEqual(['Marco', 'You']);
      expect(wrapper.get('.chat-reactors').text()).toContain('Third half');
    });
  });

  it('autocompletes a mention and sends its id', async () => {
    postChatMessage.mockReturnValue(new Promise(() => {}));
    ({ wrapper } = mountChat([]));
    await flushPromises();
    const input = wrapper.get('textarea');
    input.element.value = 'Hi @ro';
    input.element.setSelectionRange(6, 6);
    await input.trigger('input');
    const options = wrapper.findAll('.chat-mentions li');
    expect(options.map((o) => o.text())).toEqual(['Luca Rossi']);
    await input.trigger('keydown', { key: 'Enter' });
    expect(input.element.value).toBe('Hi @Luca Rossi ');
    await input.setValue('Hi @Luca Rossi you in?');
    await wrapper.get('form').trigger('submit');
    await flushPromises();
    expect(postChatMessage).toHaveBeenCalledWith('g1', 'Hi @Luca Rossi you in?', { replyToId: 0, mentions: ['luca'] });
  });

  it('shows who is typing for a few seconds, and who is online', async () => {
    ({ wrapper } = mountChat([entry(1, 'marco', 'Hello')]));
    await flushPromises();
    vi.useFakeTimers();
    streamOptions.onTyping('marco');
    streamOptions.onPresence(['me', 'marco']);
    await wrapper.vm.$nextTick();
    expect(wrapper.get('.chat-typing').text()).toBe('Marco is typing…');
    expect(wrapper.get('.chat-presence').text()).toBe('Marco online');
    expect(wrapper.get('.chat-avatar').classes()).toContain('is-online');
    vi.advanceTimersByTime(6100);
    await wrapper.vm.$nextTick();
    expect(wrapper.find('.chat-typing').exists()).toBe(false);
  });

  it('tells the others I am typing at most every few seconds', async () => {
    ({ wrapper } = mountChat([]));
    await flushPromises();
    const input = wrapper.get('textarea');
    await input.setValue('H');
    await input.setValue('He');
    expect(sendChatTyping).toHaveBeenCalledTimes(1);
    expect(sendChatTyping).toHaveBeenCalledWith('g1');
  });

  it('jumps to the message of a notification link, then comes back to the latest', async () => {
    ({ wrapper } = mountChat([entry(90, 'marco', 'Latest')], { query: { group: 'g1', message: '7' } }));
    getChatMessages.mockResolvedValueOnce({ messages: [entry(90, 'marco', 'Latest')], hasMore: true, hasNewer: false })
      .mockResolvedValueOnce({ messages: [entry(6, 'marco', 'Before'), entry(7, 'marco', 'Target'), entry(8, 'marco', 'After')], hasMore: true, hasNewer: true });
    await flushPromises();
    expect(getChatMessages).toHaveBeenCalledWith('g1', { around: 7 });
    expect(replace).toHaveBeenCalledWith({ path: '/chat' });
    expect(wrapper.get('.chat-msg.is-highlight').text()).toContain('Target');

    await streamOptions.onMessage(entry(91, 'marco', 'Newer'));
    expect(bubbles(wrapper)).not.toContain('Marco: Newer');
    expect(wrapper.get('.chat-latest').text()).toContain('1');

    getChatMessages.mockResolvedValueOnce({ messages: [entry(90, 'marco', 'Latest'), entry(91, 'marco', 'Newer')], hasMore: true, hasNewer: false });
    await wrapper.get('.chat-latest').trigger('click');
    await flushPromises();
    expect(bubbles(wrapper)).toEqual(['Marco: Latest', 'Marco: Newer']);
    expect(wrapper.find('.chat-latest').exists()).toBe(false);
  });

  it('shows the pinned message and drops it once unpinned', async () => {
    const pinned = { ...entry(3, 'marco', 'Pitch address'), pinned_at: iso(10) };
    ({ wrapper } = mountChat([pinned], { pinned: [pinned] }));
    await flushPromises();
    expect(wrapper.get('.chat-pin').text()).toContain('Pitch address');
    await wrapper.get('.chat-pin').trigger('click');
    await flushPromises();
    expect(wrapper.get('.chat-msg.is-highlight').text()).toContain('Pitch address');
    await streamOptions.onMessage({ ...entry(3, 'marco', 'Pitch address'), revision: 8 });
    await flushPromises();
    expect(wrapper.find('.chat-pin').exists()).toBe(false);
  });

  it('mutes the chat notifications', async () => {
    setChatMute.mockResolvedValue(true);
    ({ wrapper } = mountChat([]));
    await flushPromises();
    const bell = wrapper.findAll('.chat-tool')[1];
    await bell.trigger('click');
    await flushPromises();
    expect(setChatMute).toHaveBeenCalledWith('g1', true);
    expect(bell.attributes('aria-pressed')).toBe('true');
    expect(wrapper.get('.chat-banner').text()).toContain('Notifications muted for Giovedì Calciotto only.');
    expect(wrapper.get('.chat-banner').text()).toContain('Mentions and replies');
  });
  describe('quick bar', () => {
    const touch = { pointerType: 'touch', clientX: 100, clientY: 200 };
    const tap = async (target) => {
      await target.trigger('pointerdown', touch);
      await target.trigger('pointerup', touch);
    };
    // Only the timers are faked: Vue ignores an event older than its handler,
    // so a faked clock left 450 ms ahead would swallow the next real click.
    const longPress = async (target) => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      try {
        await target.trigger('pointerdown', touch);
        vi.advanceTimersByTime(450);
        await target.trigger('pointerup', touch);
      } finally {
        vi.useRealTimers();
      }
    };
    const reacted = (id, text, reaction, who) => ({ ...entry(id, 'marco', text), revision: id + 10, reactions: [{ reaction, player_ids: who }] });

    it('opens on a long press with a darkened page, not on a tap, and the backdrop closes it', async () => {
      ({ wrapper } = mountChat([entry(1, 'marco', 'Hello'), entry(2, 'marco', 'Anyone?')]));
      await flushPromises();
      const messages = wrapper.findAll('.chat-msg');
      await tap(messages[0]);
      expect(wrapper.find('.chat-quick').exists()).toBe(false);
      await longPress(messages[0]);
      expect(wrapper.findAll('.chat-quick')).toHaveLength(1);
      expect(wrapper.find('.chat-quick-backdrop').exists()).toBe(true);
      expect(messages[0].classes()).toContain('is-quick');
      expect(wrapper.find('.chat-sheet').exists()).toBe(false);
      // Another message takes the bar over.
      await longPress(messages[1]);
      expect(wrapper.findAll('.chat-quick')).toHaveLength(1);
      expect(messages[1].find('.chat-quick').exists()).toBe(true);
      await wrapper.get('.chat-quick-backdrop').trigger('pointerdown');
      expect(wrapper.find('.chat-quick').exists()).toBe(false);
      expect(wrapper.find('.chat-quick-backdrop').exists()).toBe(false);
    });

    it('reacts from the bar and closes it, or removes the reaction already chosen', async () => {
      ({ wrapper } = mountChat([entry(1, 'marco', 'Goal of the season')]));
      await flushPromises();
      await longPress(wrapper.get('.chat-msg'));
      reactToChatMessage.mockResolvedValue(reacted(1, 'Goal of the season', 'great', ['me']));
      await wrapper.get('.chat-quick .chat-reaction-pick[aria-label="Goal!"]').trigger('click');
      await flushPromises();
      expect(reactToChatMessage).toHaveBeenCalledWith('g1', 1, 'great');
      expect(wrapper.find('.chat-quick').exists()).toBe(false);

      await longPress(wrapper.get('.chat-msg'));
      expect(wrapper.get('.chat-quick .chat-reaction-pick.is-mine').attributes('aria-label')).toBe('Goal!');
      removeChatReaction.mockResolvedValue({ ...entry(1, 'marco', 'Goal of the season'), revision: 30 });
      await wrapper.get('.chat-quick .chat-reaction-pick.is-mine').trigger('click');
      await flushPromises();
      expect(removeChatReaction).toHaveBeenCalledWith('g1', 1);
      expect(wrapper.find('.chat-quick').exists()).toBe(false);
    });

    it('replies from the bar, and opens the sheet from ⋯', async () => {
      ({ wrapper } = mountChat([entry(1, 'marco', 'Who brings the ball?')]));
      await flushPromises();
      await longPress(wrapper.get('.chat-msg'));
      await wrapper.get('.chat-quick .is-reply').trigger('click');
      expect(wrapper.find('.chat-quick').exists()).toBe(false);
      expect(wrapper.get('.chat-context').text()).toContain('Replying to Marco');

      await longPress(wrapper.get('.chat-msg'));
      await wrapper.get('.chat-quick button[aria-label="More"]').trigger('click');
      expect(wrapper.find('.chat-quick').exists()).toBe(false);
      expect(wrapper.find('.chat-sheet').exists()).toBe(true);
    });

    it('replies when the bubble is swiped, without any bar', async () => {
      ({ wrapper } = mountChat([entry(1, 'marco', 'Who brings the ball?')]));
      await flushPromises();
      const root = wrapper.get('.chat-msg');
      await root.trigger('pointerdown', touch);
      await root.trigger('pointermove', { ...touch, clientX: 170 });
      await root.trigger('pointerup', { ...touch, clientX: 170 });
      expect(wrapper.get('.chat-context').text()).toContain('Replying to Marco');
      expect(wrapper.find('.chat-quick').exists()).toBe(false);
    });

    it('closes on the backdrop, on Escape, on a resize and on a scroll', async () => {
      ({ wrapper } = mountChat([entry(1, 'marco', 'Hello')]));
      await flushPromises();
      const isOpen = () => wrapper.find('.chat-quick').exists();

      await longPress(wrapper.get('.chat-msg'));
      expect(isOpen()).toBe(true);
      await wrapper.get('.chat-quick-backdrop').trigger('pointerdown');
      expect(isOpen()).toBe(false);

      await longPress(wrapper.get('.chat-msg'));
      expect(isOpen()).toBe(true);
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
      await wrapper.vm.$nextTick();
      expect(isOpen()).toBe(false);

      await longPress(wrapper.get('.chat-msg'));
      expect(isOpen()).toBe(true);
      window.dispatchEvent(new Event('resize'));
      await wrapper.vm.$nextTick();
      expect(isOpen()).toBe(false);

      // A scroll right after opening only places the bar again (a focus that
      // scrolled its message into view); a later one closes it.
      await longPress(wrapper.get('.chat-msg'));
      expect(isOpen()).toBe(true);
      window.dispatchEvent(new Event('scroll'));
      await wrapper.vm.$nextTick();
      expect(isOpen()).toBe(true);
      wrapper.vm.quickOpenedAt -= 1000;
      window.dispatchEvent(new Event('scroll'));
      await wrapper.vm.$nextTick();
      expect(isOpen()).toBe(false);
    });

    it('closes when its message is deleted', async () => {
      ({ wrapper } = mountChat([entry(1, 'marco', 'Hello')]));
      await flushPromises();
      await longPress(wrapper.get('.chat-msg'));
      await streamOptions.onMessage({ ...entry(1, 'marco', ''), revision: 20, deleted_at: iso(30), deleted_by: 'marco' });
      await flushPromises();
      expect(wrapper.find('.chat-quick').exists()).toBe(false);
      expect(wrapper.find('.chat-quick-backdrop').exists()).toBe(false);
    });

    it('gives an unsent message no bar and no tab stop', async () => {
      postChatMessage.mockReturnValue(new Promise(() => {}));
      ({ wrapper } = mountChat([entry(1, 'marco', 'Hello')]));
      await flushPromises();
      await type(wrapper, 'On my way');
      await flushPromises();
      const sending = wrapper.get('.chat-line.is-sending .chat-msg');
      await longPress(sending);
      expect(wrapper.find('.chat-quick').exists()).toBe(false);
      expect(sending.attributes('tabindex')).toBeUndefined();
    });

    it('keeps the right-click sheet for a mouse', async () => {
      ({ wrapper } = mountChat([entry(1, 'marco', 'Hello')]));
      await flushPromises();
      await wrapper.get('.chat-msg').trigger('contextmenu');
      expect(wrapper.find('.chat-sheet').exists()).toBe(true);
      expect(wrapper.find('.chat-quick').exists()).toBe(false);
    });

    it('opens it from the « + » of a message that has reactions, with the focus on the first reaction', async () => {
      ({ wrapper } = mountChat([reacted(1, 'Hello', 'like', ['luca'])]));
      await flushPromises();
      await wrapper.get('.chat-chip.is-add').trigger('click');
      await flushPromises();
      expect(wrapper.find('.chat-quick.is-pointer').exists()).toBe(true);
      expect(wrapper.find('.chat-quick-backdrop').exists()).toBe(false);
      expect(document.activeElement.getAttribute('aria-label')).toBe('Like');
    });

    describe('with a mouse', () => {
      const mouse = { pointerType: 'mouse' };
      beforeEach(() => vi.useFakeTimers());

      it('opens after 300 ms of hover and closes 200 ms after the pointer left', async () => {
        ({ wrapper } = mountChat([entry(1, 'marco', 'Hello')]));
        await flushPromises();
        const root = wrapper.get('.chat-msg');
        await root.trigger('pointerenter', mouse);
        vi.advanceTimersByTime(299);
        await wrapper.vm.$nextTick();
        expect(wrapper.find('.chat-quick').exists()).toBe(false);
        vi.advanceTimersByTime(2);
        await wrapper.vm.$nextTick();
        expect(wrapper.find('.chat-quick.is-pointer').exists()).toBe(true);
        expect(wrapper.find('.chat-quick-backdrop').exists()).toBe(false);
        expect(root.classes()).toContain('is-peek');

        await root.trigger('pointerleave', mouse);
        vi.advanceTimersByTime(199);
        await wrapper.vm.$nextTick();
        expect(wrapper.find('.chat-quick').exists()).toBe(true);
        // Coming back in time keeps it.
        await root.trigger('pointerenter', mouse);
        vi.advanceTimersByTime(500);
        await wrapper.vm.$nextTick();
        expect(wrapper.find('.chat-quick').exists()).toBe(true);
        await root.trigger('pointerleave', mouse);
        vi.advanceTimersByTime(201);
        await wrapper.vm.$nextTick();
        expect(wrapper.find('.chat-quick').exists()).toBe(false);
      });

      it('never opens when the pointer only passes by, and moves to the next message', async () => {
        ({ wrapper } = mountChat([entry(1, 'marco', 'Hello'), entry(2, 'marco', 'Anyone?')]));
        await flushPromises();
        const [first, second] = wrapper.findAll('.chat-msg');
        await first.trigger('pointerenter', mouse);
        vi.advanceTimersByTime(150);
        await first.trigger('pointerleave', mouse);
        vi.advanceTimersByTime(1000);
        await wrapper.vm.$nextTick();
        expect(wrapper.find('.chat-quick').exists()).toBe(false);

        await first.trigger('pointerenter', mouse);
        vi.advanceTimersByTime(300);
        await wrapper.vm.$nextTick();
        expect(first.find('.chat-quick').exists()).toBe(true);
        await first.trigger('pointerleave', mouse);
        await second.trigger('pointerenter', mouse);
        vi.advanceTimersByTime(300);
        await wrapper.vm.$nextTick();
        expect(first.find('.chat-quick').exists()).toBe(false);
        expect(second.find('.chat-quick').exists()).toBe(true);
      });
    });
  });
});
