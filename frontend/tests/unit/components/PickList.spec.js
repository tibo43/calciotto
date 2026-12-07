import { mount } from '@vue/test-utils';
import PickList from '@/components/v2/PickList.vue';

const items = [{ id: 'a', label: 'Alpha' }, { id: 'b', label: 'Beta', badge: '3', ariaLabel: 'Beta, 3 unread messages' }, { id: 'c', label: 'Gamma' }];

function mountList(props = {}) {
  const anchor = document.createElement('button');
  anchor.getBoundingClientRect = () => ({ left: 40, right: 240, bottom: 60 });
  document.body.appendChild(anchor);
  const wrapper = mount(PickList, { attachTo: document.body, props: { items, current: 'b', label: 'Group', anchor, ...props } });
  return { wrapper, anchor };
}

describe('PickList', () => {
  afterEach(() => { document.body.innerHTML = ''; });

  it('lists the choices, ticks the current one and opens focused on it', () => {
    const { wrapper } = mountList();
    const buttons = wrapper.findAll('.pick-item');
    expect(buttons.map((button) => button.text())).toEqual(['Alpha', 'Beta3', 'Gamma']);
    expect(buttons[1].attributes('aria-current')).toBe('true');
    expect(buttons[1].find('.pick-check').exists()).toBe(true);
    expect(buttons[1].attributes('aria-label')).toBe('Beta, 3 unread messages');
    expect(buttons[0].attributes('aria-label')).toBeUndefined();
    expect(document.activeElement).toBe(buttons[1].element);
  });

  it('hangs under its control, from its left edge or its right one', async () => {
    const left = mountList().wrapper;
    await left.vm.$nextTick();
    expect(left.attributes('style')).toContain('top: 68px; left: 40px');
    document.body.innerHTML = '';
    const { wrapper } = mountList({ align: 'right' });
    await wrapper.vm.$nextTick();
    expect(wrapper.attributes('style')).toMatch(/top: 68px; right: \d+px/);
  });

  it('follows its control on a scroll instead of closing', async () => {
    const { wrapper, anchor } = mountList();
    anchor.getBoundingClientRect = () => ({ left: 40, right: 240, bottom: 20 });
    window.dispatchEvent(new Event('scroll'));
    await wrapper.vm.$nextTick();
    expect(wrapper.attributes('style')).toContain('top: 28px');
    expect(wrapper.emitted('close')).toBeUndefined();
  });

  it('moves with the arrows, picks, and closes on Escape or a click elsewhere', async () => {
    const { wrapper, anchor } = mountList();
    await wrapper.trigger('keydown', { key: 'ArrowDown' });
    expect(document.activeElement.textContent).toContain('Gamma');
    await wrapper.trigger('keydown', { key: 'ArrowDown' });
    expect(document.activeElement.textContent).toContain('Alpha');
    await wrapper.trigger('keydown', { key: 'ArrowUp' });
    expect(document.activeElement.textContent).toContain('Gamma');
    await wrapper.findAll('.pick-item')[0].trigger('click');
    expect(wrapper.emitted('pick')).toEqual([['a']]);

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    expect(wrapper.emitted('close')).toHaveLength(1);
    expect(document.activeElement).toBe(anchor);
    // A click on the control is the control's (it toggles the list).
    anchor.click();
    expect(wrapper.emitted('close')).toHaveLength(1);
    document.body.click();
    expect(wrapper.emitted('close')).toHaveLength(2);
  });
});
