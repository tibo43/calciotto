import { mount, flushPromises } from '@vue/test-utils';
import ChatV2 from '@/components/v2/ChatV2.vue';
import { getChatMessages, getSeasons, postChatMessage } from '@/services/api';
import { resolveActiveGroup } from '@/services/activeGroup';
import { createChatStream } from '@/services/chatStream';

vi.mock('@/services/api', () => ({
  getChatMessages: vi.fn(),
  getSeasons: vi.fn(),
  postChatMessage: vi.fn(),
  getToken: vi.fn(() => ''),
}));
vi.mock('@/services/activeGroup', () => ({ resolveActiveGroup: vi.fn(), setActiveGroupId: vi.fn() }));
vi.mock('@/services/chatStream', () => ({ createChatStream: vi.fn() }));
vi.mock('@/services/chatUnread', () => ({ markChatRead: vi.fn(), readMarker: vi.fn(() => 0) }));
vi.mock('@/services/chatThread', async (original) => ({ ...(await original()), currentPlayerId: () => 'me' }));

const iso = (min) => new Date(2026, 11, 4, 10, min).toISOString();
const entry = (id, author, text, min = id) => ({ id, revision: id, author_id: author, author_name: author === 'me' ? 'Me' : 'Marco', text, created_at: iso(min) });

let streamOptions;
function mountChat(messages = []) {
  resolveActiveGroup.mockResolvedValue({ groups: [{ id: 'g1', name: 'Giovedì Calciotto' }], activeGroupId: 'g1' });
  getSeasons.mockResolvedValue(['2026-2027']);
  getChatMessages.mockResolvedValue({ messages, hasMore: false });
  createChatStream.mockImplementation((groupId, options) => {
    streamOptions = options;
    return { start: vi.fn(), stop: vi.fn() };
  });
  const v2Context = { groups: [], seasons: [], groupId: '', season: '', hide: false, chatTitle: '', chatSub: '' };
  const wrapper = mount(ChatV2, {
    global: {
      provide: { v2Context },
      mocks: { $route: { query: {} }, $router: { replace: vi.fn() } },
    },
  });
  return { wrapper, v2Context };
}

async function type(wrapper, text) {
  await wrapper.get('textarea').setValue(text);
  await wrapper.get('form').trigger('submit');
}

describe('ChatV2', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    window.scrollTo = vi.fn();
  });

  it('fills the header context and shows the empty state', async () => {
    const { wrapper, v2Context } = mountChat([]);
    await flushPromises();
    expect(v2Context.chatTitle).toBe('Giovedì Calciotto');
    expect(v2Context.chatSub).toBe('Group chat');
    expect(v2Context.groupId).toBe('g1');
    expect(wrapper.get('.chat-empty h2').text()).toBe('Say hi to the group');
    expect(wrapper.get('.chat-send').attributes('aria-disabled')).toBe('true');
  });

  it('loads the history, then opens the stream resuming after its highest revision', async () => {
    mountChat([entry(1, 'marco', 'Hello'), entry(4, 'marco', 'Anyone?')]);
    await flushPromises();
    expect(getChatMessages.mock.invocationCallOrder[0]).toBeLessThan(createChatStream.mock.invocationCallOrder[0]);
    expect(streamOptions.lastRevision()).toBe(4);
  });

  it('keeps messages the stream delivered while a reset reloads the history', async () => {
    const { wrapper } = mountChat([entry(1, 'marco', 'Old')]);
    await flushPromises();
    let resolve;
    getChatMessages.mockReturnValueOnce(new Promise((r) => { resolve = r; }));
    const reload = streamOptions.onReset();
    await streamOptions.onMessage(entry(9, 'marco', 'Live'));
    resolve({ messages: [entry(7, 'marco', 'Page')], hasMore: true });
    await reload;
    await flushPromises();
    expect(wrapper.findAll('.chat-bubble').map((b) => b.text())).toEqual(['Marco: Page', 'Marco: Live']);
  });

  it('sends optimistically, then shows the server message', async () => {
    let resolve;
    postChatMessage.mockReturnValue(new Promise((r) => { resolve = r; }));
    const { wrapper } = mountChat([entry(1, 'marco', 'Hello')]);
    await flushPromises();
    await type(wrapper, '  See you there.  ');
    await flushPromises();
    expect(postChatMessage).toHaveBeenCalledWith('g1', 'See you there.');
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
    const { wrapper } = mountChat([]);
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
    const { wrapper } = mountChat([]);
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
    const { wrapper } = mountChat([entry(1, 'marco', 'Hello'), entry(2, 'marco', 'Anyone?')]);
    await flushPromises();
    await streamOptions.onMessage({ ...entry(1, 'marco', 'Hello, edited'), revision: 5 });
    await streamOptions.onMessage({ ...entry(2, 'marco', 'stale copy'), revision: 1 });
    await flushPromises();
    expect(wrapper.findAll('.chat-bubble').map((b) => b.text())).toEqual(['Marco: Hello, edited', 'Marco: Anyone?']);
  });

  it('adds messages from the stream', async () => {
    const { wrapper } = mountChat([entry(1, 'marco', 'Hello')]);
    await flushPromises();
    await streamOptions.onMessage(entry(2, 'marco', 'Anyone?'));
    expect(wrapper.findAll('.chat-bubble').map((b) => b.text())).toEqual(['Marco: Hello', 'Marco: Anyone?']);
  });

  it('shows the counter from 900 runes and blocks past 1000', async () => {
    const { wrapper } = mountChat([]);
    await flushPromises();
    await wrapper.get('textarea').setValue('a'.repeat(1001));
    expect(wrapper.get('.chat-counter').classes()).toContain('is-over');
    expect(wrapper.get('.chat-send').attributes('aria-disabled')).toBe('true');
  });
});
