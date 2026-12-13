import { mount } from '@vue/test-utils';
import ChatLink from '@/components/v2/ChatLink.vue';

const stubs = { 'router-link': { template: '<a :data-to="to"><slot /></a>', props: ['to'] } };
const link = (props) => mount(ChatLink, { props, global: { stubs } }).get('a');

describe('ChatLink', () => {
  it('opens /chat, with no badge at 0', () => {
    const a = link({ count: 0 });
    expect(a.attributes('data-to')).toBe('/chat');
    expect(a.attributes('aria-label')).toBe('Agora');
    expect(a.find('.chat-badge').exists()).toBe(false);
  });

  it('shows the count, hidden from screen readers, and says it in the name', () => {
    const a = link({ count: 3 });
    expect(a.get('.chat-badge').text()).toBe('3');
    expect(a.get('.chat-badge').attributes('aria-hidden')).toBe('true');
    expect(a.attributes('aria-label')).toBe('Agora, 3 unread messages');
    expect(link({ count: 1 }).attributes('aria-label')).toBe('Agora, 1 unread message');
  });

  it('caps at 50+', () => {
    const a = link({ count: 50, capped: true });
    expect(a.get('.chat-badge').text()).toBe('50+');
    expect(a.attributes('aria-label')).toBe('Agora, 50+ unread messages');
    // The wider 50+ badge sits a little further out (design-v2-ui.css).
    expect(a.get('.chat-badge').classes()).toContain('is-capped');
    expect(link({ count: 3 }).get('.chat-badge').classes()).not.toContain('is-capped');
  });

  it('is on, with no badge, on the chat page', () => {
    const a = link({ count: 3, active: true });
    expect(a.classes()).toContain('is-on');
    expect(a.attributes('aria-current')).toBe('page');
    expect(a.find('.chat-badge').exists()).toBe(false);
  });
});
