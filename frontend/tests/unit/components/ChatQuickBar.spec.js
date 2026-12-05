import { mount } from '@vue/test-utils';
import ChatQuickBar from '@/components/v2/ChatQuickBar.vue';

const rect = (left, top, width, height) => ({ left, top, width, height, right: left + width, bottom: top + height, x: left, y: top });

// A message in a page 360 px wide: top bar down to 56, composer from 676.
async function setup({ variant = 'touch', author = 'marco', bubble = rect(52, 300, 180, 44), message = bubble, width = 360 } = {}) {
  document.body.innerHTML = `
    <header class="topbar"></header>
    <div class="chat-card"><div class="chat-msg"><div class="chat-bubble"></div></div></div>
    <div class="chat-composer"></div>`;
  Object.defineProperty(document.documentElement, 'clientWidth', { configurable: true, value: width });
  document.querySelector('.topbar').getBoundingClientRect = () => rect(0, 0, width, 56);
  document.querySelector('.chat-composer').getBoundingClientRect = () => rect(0, 676, width, 64);
  document.querySelector('.chat-card').getBoundingClientRect = () => rect(0, 56, width, 620);
  const el = document.querySelector('.chat-bubble');
  el.getBoundingClientRect = () => bubble;
  document.querySelector('.chat-msg').getBoundingClientRect = () => message;
  const wrapper = mount(ChatQuickBar, {
    attachTo: document.querySelector('.chat-msg'),
    props: { message: { id: 1, author_id: author, text: 'Hi', reactions: [] }, myId: 'me', variant, anchor: el },
  });
  await wrapper.vm.$nextTick();
  return wrapper;
}

const at = (wrapper, selector) => {
  const { top, left } = wrapper.get(selector).element.style;
  return { top: parseInt(top, 10), left: parseInt(left, 10) };
};

describe('ChatQuickBar placement', () => {
  let wrapper;
  afterEach(() => {
    if (wrapper) wrapper.unmount();
    wrapper = null;
    document.body.innerHTML = '';
  });

  it('puts the reactions over the bubble and the actions under the message', async () => {
    wrapper = await setup();
    expect(at(wrapper, '.chat-quick-reacts')).toEqual({ top: 300 - 8 - 58, left: 52 });
    expect(at(wrapper, '.chat-quick-actions')).toEqual({ top: 344 + 8, left: 52 });
  });

  it('counts the row of reactions in the message when it puts the actions under it', async () => {
    wrapper = await setup({ message: rect(52, 300, 180, 80) });
    expect(at(wrapper, '.chat-quick-actions').top).toBe(380 + 8);
  });

  it('starts at the right edge of my own bubble', async () => {
    wrapper = await setup({ author: 'me', bubble: rect(120, 300, 232, 44) });
    expect(at(wrapper, '.chat-quick-reacts').left).toBe(352 - 278);
    expect(at(wrapper, '.chat-quick-actions').left).toBe(352 - 150);
  });

  it('keeps a block 8 px inside the screen, even at 320 px', async () => {
    wrapper = await setup({ width: 320, bubble: rect(52, 300, 231, 44) });
    expect(at(wrapper, '.chat-quick-reacts').left).toBe(320 - 8 - 278);
    wrapper.unmount();
    wrapper = await setup({ width: 320, author: 'me', bubble: rect(12, 300, 100, 44) });
    expect(at(wrapper, '.chat-quick-reacts').left).toBe(8);
  });

  it('stacks the two under the message when there is no room above', async () => {
    wrapper = await setup({ bubble: rect(52, 90, 180, 44) });
    const reacts = at(wrapper, '.chat-quick-reacts');
    const actions = at(wrapper, '.chat-quick-actions');
    expect(reacts.top).toBe(134 + 8);
    expect(actions.top).toBe(reacts.top + 58 + 8);
  });

  it('stacks the two above the bubble when there is no room under it, actions first', async () => {
    wrapper = await setup({ bubble: rect(52, 600, 180, 44) });
    const reacts = at(wrapper, '.chat-quick-reacts');
    const actions = at(wrapper, '.chat-quick-actions');
    expect(reacts.top).toBe(600 - 8 - 58);
    expect(actions.top).toBe(reacts.top - 8 - 46);
  });

  it('sticks them at the top, over a bubble that fills the screen', async () => {
    wrapper = await setup({ bubble: rect(52, 70, 180, 600) });
    expect(at(wrapper, '.chat-quick-reacts').top).toBe(56 + 8);
    expect(at(wrapper, '.chat-quick-actions').top).toBe(56 + 8 + 58 + 8);
  });

  it('puts the mouse bar over the top corner of the bubble, and under it when it would hit the top bar', async () => {
    wrapper = await setup({ variant: 'pointer', width: 1280, bubble: rect(276, 300, 180, 44) });
    expect(at(wrapper, '.chat-quick-bar')).toEqual({ top: 300 - 54 + 6, left: 456 - 56 });
    wrapper.unmount();
    wrapper = await setup({ variant: 'pointer', width: 1280, bubble: rect(276, 70, 180, 44) });
    expect(at(wrapper, '.chat-quick-bar').top).toBe(114 - 6);
  });

  it('starts the mouse bar from the left corner of my bubble, and keeps it in the card', async () => {
    wrapper = await setup({ variant: 'pointer', width: 1280, author: 'me', bubble: rect(900, 300, 200, 44) });
    expect(at(wrapper, '.chat-quick-bar').left).toBe(900 + 56 - 372);
    wrapper.unmount();
    wrapper = await setup({ variant: 'pointer', width: 1280, bubble: rect(1100, 300, 170, 44) });
    expect(at(wrapper, '.chat-quick-bar').left).toBe(1280 - 8 - 372);
    wrapper.unmount();
    wrapper = await setup({ variant: 'pointer', width: 1280, author: 'me', bubble: rect(12, 300, 100, 44) });
    expect(at(wrapper, '.chat-quick-bar').left).toBe(8);
  });
});
