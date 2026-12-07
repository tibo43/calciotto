import { mount } from '@vue/test-utils';
import ChatGroupPicker from '@/components/v2/ChatGroupPicker.vue';
import ChatHost from '@/components/v2/ChatHost.vue';
import { setActiveGroupId } from '@/services/activeGroup';

vi.mock('@/services/activeGroup', () => ({ setActiveGroupId: vi.fn() }));

const groups = [{ id: 'g1', name: 'Giovedì' }, { id: 'g2', name: 'Sunday League' }, { id: 'g3', name: 'Venerdì' }];

function mountPicker(props) {
  return mount(ChatGroupPicker, { attachTo: document.body, props: { groups, groupId: 'g1', unread: {}, ...props } });
}

describe('ChatGroupPicker', () => {
  afterEach(() => { document.body.innerHTML = ''; });

  it('is only a title with a single group', () => {
    const wrapper = mountPicker({ groups: [groups[0]] });
    expect(wrapper.get('h1').text()).toBe('Giovedì');
    expect(wrapper.find('button').exists()).toBe(false);
  });

  it('lists the groups with their unread counts, none on the group on screen', async () => {
    const wrapper = mountPicker({ unread: { g1: { count: 4, capped: false }, g2: { count: 3, capped: false }, g3: { count: 50, capped: true } } });
    const toggle = wrapper.get('.cgp-toggle');
    expect(toggle.text()).toContain('Giovedì');
    expect(wrapper.find('.cgp-dot').exists()).toBe(true);
    expect(toggle.attributes('aria-label')).toBe('Giovedì, Change group, unread messages in your other groups');
    await toggle.trigger('click');
    expect(toggle.attributes('aria-expanded')).toBe('true');
    const items = wrapper.findAll('.pick-item');
    expect(items.map((item) => item.find('.pick-badge').exists() ? item.get('.pick-badge').text() : '')).toEqual(['', '3', '50+']);
    expect(items[0].attributes('aria-current')).toBe('true');
    expect(items[1].attributes('aria-label')).toBe('Sunday League, 3 unread messages');
    expect(items[2].attributes('aria-label')).toBe('Venerdì, 50+ unread messages');
  });

  it('has no dot when only the group on screen has unread messages', () => {
    const wrapper = mountPicker({ unread: { g1: { count: 4, capped: false } } });
    expect(wrapper.find('.cgp-dot').exists()).toBe(false);
  });

  it('picks another group, and closes on Escape or a click outside', async () => {
    const wrapper = mountPicker();
    await wrapper.get('.cgp-toggle').trigger('click');
    await wrapper.findAll('.pick-item')[0].trigger('click');
    expect(wrapper.emitted('pick')).toBeUndefined();
    await wrapper.get('.cgp-toggle').trigger('click');
    await wrapper.findAll('.pick-item')[1].trigger('click');
    expect(wrapper.emitted('pick')).toEqual([['g2']]);
    expect(wrapper.find('.pick-list').exists()).toBe(false);

    await wrapper.get('.cgp-toggle').trigger('click');
    await wrapper.get('.cgp').trigger('keydown', { key: 'Escape' });
    expect(wrapper.find('.pick-list').exists()).toBe(false);
    await wrapper.get('.cgp-toggle').trigger('click');
    document.body.click();
    await wrapper.vm.$nextTick();
    expect(wrapper.find('.pick-list').exists()).toBe(false);
  });
});

describe('ChatHost', () => {
  it('makes the picked group the active one and starts a fresh chat page on it', async () => {
    const created = vi.fn();
    const v2Context = { groupId: 'g1' };
    const wrapper = mount(ChatHost, {
      global: {
        provide: { v2Context },
        stubs: { ChatV2: { inject: ['switchChatGroup'], created() { created(); }, template: '<button @click="switchChatGroup(\'g2\')">switch</button>' } },
      },
    });
    expect(created).toHaveBeenCalledTimes(1);
    await wrapper.get('button').trigger('click');
    expect(setActiveGroupId).toHaveBeenCalledWith('g2');
    expect(v2Context.groupId).toBe('g2');
    expect(created).toHaveBeenCalledTimes(2);
  });
});
