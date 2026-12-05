import { mount, flushPromises } from '@vue/test-utils';
import ChatSearch from '@/components/v2/ChatSearch.vue';
import { searchChatMessages } from '@/services/api';

vi.mock('@/services/api', () => ({ searchChatMessages: vi.fn() }));

const result = (id, text) => ({ id, author_id: 'marco', author_name: 'Marco', text, created_at: new Date(2026, 11, 4, 10, id).toISOString() });

describe('ChatSearch', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.useFakeTimers();
  });
  afterEach(() => { vi.useRealTimers(); });

  it('waits for two characters, debounces, bolds the match and jumps to a result', async () => {
    searchChatMessages.mockResolvedValue([result(7, 'Le TERRAIN est réservé')]);
    const wrapper = mount(ChatSearch, { props: { groupId: 'g1', myId: 'me' } });
    const input = wrapper.get('input');
    await input.setValue('t');
    expect(wrapper.text()).toContain('Type at least 2 characters.');
    await input.setValue('terr');
    expect(searchChatMessages).not.toHaveBeenCalled();
    vi.advanceTimersByTime(300);
    await flushPromises();
    expect(searchChatMessages).toHaveBeenCalledWith('g1', 'terr');
    expect(wrapper.get('mark').text()).toBe('TERR');
    await wrapper.get('.chat-search-results button').trigger('click');
    expect(wrapper.emitted('jump')).toEqual([[7]]);
  });

  it('says when nothing matches', async () => {
    searchChatMessages.mockResolvedValue([]);
    const wrapper = mount(ChatSearch, { props: { groupId: 'g1' } });
    await wrapper.get('input').setValue('zzz');
    vi.advanceTimersByTime(300);
    await flushPromises();
    expect(wrapper.text()).toContain('No message found.');
  });
});
