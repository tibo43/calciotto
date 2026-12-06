import { mount, flushPromises } from '@vue/test-utils';
import JoinGroupV2 from '@/components/v2/JoinGroupV2.vue';
import NewGroupV2 from '@/components/v2/NewGroupV2.vue';
import WelcomeV2 from '@/components/v2/WelcomeV2.vue';
import { createGroup, getInviteCode, joinGroup } from '@/services/api';
import { clearMyGroupsCache, loadMyGroups, setActiveGroupId } from '@/services/activeGroup';

vi.mock('@/services/api', () => ({ createGroup: vi.fn(), getInviteCode: vi.fn(), joinGroup: vi.fn() }));
vi.mock('@/services/activeGroup', () => ({ clearMyGroupsCache: vi.fn(), loadMyGroups: vi.fn(), setActiveGroupId: vi.fn() }));

let assign;

function mountPage(component, query = {}) {
  const replace = vi.fn();
  const v2Context = { hide: false, pageTitle: '', backTo: '' };
  const wrapper = mount(component, {
    global: {
      provide: { v2Context },
      mocks: { $route: { query }, $router: { replace } },
      stubs: {
        'router-link': { props: ['to'], template: '<a :href="to"><slot /></a>' },
        ShareButton: { props: ['text', 'label'], template: '<button class="share-stub" :data-text="text">{{ label }}</button>' },
      },
    },
  });
  return { wrapper, replace, v2Context };
}

beforeEach(() => {
  vi.clearAllMocks();
  loadMyGroups.mockResolvedValue([{ id: 'g0' }]);
  assign = vi.fn();
  vi.stubGlobal('location', { ...window.location, assign, origin: 'https://club.example.test' });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('WelcomeV2.vue', () => {
  it('offers to create a group or join one', async () => {
    loadMyGroups.mockResolvedValue([]);
    const { wrapper, replace } = mountPage(WelcomeV2);
    await flushPromises();
    expect(wrapper.find('h1').text()).toBe('Welcome to Agoran');
    expect(wrapper.findAll('.welcome-actions a').map((a) => [a.text(), a.attributes('href')])).toEqual([
      ['Create a group', '/groups/new'],
      ['Join with a code', '/join'],
    ]);
    expect(wrapper.find('.welcome-notice').exists()).toBe(false);
    expect(replace).not.toHaveBeenCalled();
    expect(loadMyGroups).toHaveBeenCalledWith({ force: true });
  });

  it('hides the top bar\'s group and season selects while it is open', async () => {
    loadMyGroups.mockResolvedValue([]);
    const { wrapper, v2Context } = mountPage(WelcomeV2);
    await flushPromises();
    expect(v2Context.hide).toBe(true);
    wrapper.unmount();
    expect(v2Context.hide).toBe(false);
  });

  it('explains an invitation that stopped working', async () => {
    loadMyGroups.mockResolvedValue([]);
    const { wrapper } = mountPage(WelcomeV2, { invite: 'expired' });
    await flushPromises();
    expect(wrapper.find('.welcome-notice').text()).toContain('no longer works');
  });

  it('sends a player who has a group by now home', async () => {
    const { replace } = mountPage(WelcomeV2);
    await flushPromises();
    expect(replace).toHaveBeenCalledWith('/');
  });
});

describe('JoinGroupV2.vue', () => {
  it('titles the page, and goes back to the welcome page for a player in no group', async () => {
    loadMyGroups.mockResolvedValue([]);
    const { v2Context } = mountPage(JoinGroupV2);
    await flushPromises();
    expect(v2Context.pageTitle).toBe('Join a group');
    expect(v2Context.hide).toBe(true);
    expect(v2Context.backTo).toBe('/welcome');
  });

  it('fills the code in from an invite link, joins, makes the group active and reloads into it', async () => {
    joinGroup.mockResolvedValue({ group: { id: 'g1' }, already_member: false });
    const { wrapper, v2Context } = mountPage(JoinGroupV2, { invite: 'A7FFYDMN' });
    await flushPromises();
    expect(v2Context.backTo).toBe('/profile');
    expect(wrapper.find('#join-code').element.value).toBe('A7FFYDMN');
    expect(wrapper.find('#join-code-hint').text()).toBe('Filled in from your invite link.');
    await wrapper.find('form').trigger('submit');
    await flushPromises();
    expect(joinGroup).toHaveBeenCalledWith('A7FFYDMN');
    expect(setActiveGroupId).toHaveBeenCalledWith('g1');
    expect(clearMyGroupsCache).toHaveBeenCalled();
    expect(assign).toHaveBeenCalledWith('/');
  });

  it('takes a player already in the group there too', async () => {
    joinGroup.mockResolvedValue({ group: { id: 'g2' }, already_member: true });
    const { wrapper } = mountPage(JoinGroupV2, { invite: 'A7FFYDMN' });
    await wrapper.find('form').trigger('submit');
    await flushPromises();
    expect(setActiveGroupId).toHaveBeenCalledWith('g2');
    expect(assign).toHaveBeenCalledWith('/');
  });

  it('asks for a code, and shows a refusal under the field', async () => {
    const { wrapper } = mountPage(JoinGroupV2);
    await wrapper.find('form').trigger('submit');
    expect(joinGroup).not.toHaveBeenCalled();
    expect(wrapper.find('.field-error').text()).toBe('Invite code is required.');

    joinGroup.mockRejectedValue({ response: { status: 404, data: { error: 'no group matches this invite code', code: 'invite_code_not_found' } } });
    await wrapper.find('#join-code').setValue('ZZZZZZZZ');
    await wrapper.find('form').trigger('submit');
    await flushPromises();
    expect(wrapper.find('.field-error').text()).toBe('No group matches this invite code.');
    expect(wrapper.find('#join-code').attributes('aria-invalid')).toBe('true');
    expect(assign).not.toHaveBeenCalled();
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined();
  });
});

describe('NewGroupV2.vue', () => {
  async function fill(wrapper, { name = 'Thursday Five', first = 'Reds', second = 'Blues' } = {}) {
    await wrapper.find('#new-group-name').setValue(name);
    await wrapper.find('#new-group-first').setValue(first);
    await wrapper.find('#new-group-second').setValue(second);
  }

  it('creates the group, then shows its invite code to share', async () => {
    createGroup.mockResolvedValue({ id: 'g9', name: 'Thursday Five' });
    getInviteCode.mockResolvedValue({ invite_code: 'K7PQ2MXA' });
    const { wrapper, v2Context } = mountPage(NewGroupV2);
    await flushPromises();
    expect(v2Context.pageTitle).toBe('New group');
    await fill(wrapper, { name: ' Thursday Five ' });
    await wrapper.find('form').trigger('submit');
    await flushPromises();
    expect(createGroup).toHaveBeenCalledWith('Thursday Five', ['Reds', 'Blues']);
    expect(setActiveGroupId).toHaveBeenCalledWith('g9');
    expect(clearMyGroupsCache).toHaveBeenCalled();
    expect(wrapper.find('.created-title').text()).toBe('Your group is ready');
    expect(wrapper.find('.invite-code').text()).toBe('K7PQ2MXA');
    expect(wrapper.find('.share-stub').attributes('data-text')).toContain('https://club.example.test/signup?invite=K7PQ2MXA');
    await wrapper.find('.created-actions .btn:not(.share-stub)').trigger('click');
    expect(assign).toHaveBeenCalledWith('/');
  });

  it('still opens the group when its code cannot be read', async () => {
    createGroup.mockResolvedValue({ id: 'g9' });
    getInviteCode.mockRejectedValue(new Error('offline'));
    const { wrapper } = mountPage(NewGroupV2);
    await fill(wrapper);
    await wrapper.find('form').trigger('submit');
    await flushPromises();
    expect(wrapper.find('.invite-code').exists()).toBe(false);
    expect(wrapper.find('.created-title').exists()).toBe(true);
  });

  it('checks the names before any request', async () => {
    const { wrapper } = mountPage(NewGroupV2);
    await fill(wrapper, { second: 'reds' });
    await wrapper.find('form').trigger('submit');
    expect(createGroup).not.toHaveBeenCalled();
    expect(wrapper.find('.field-error').text()).toBe('The two teams need different names.');
  });

  it('shows the limit, and other refusals, above the button', async () => {
    createGroup.mockRejectedValue({ response: { status: 409, data: { error: 'you can create at most 5 groups', code: 'group_limit_reached', params: { max: 5 } } } });
    const { wrapper } = mountPage(NewGroupV2);
    await fill(wrapper);
    await wrapper.find('form').trigger('submit');
    await flushPromises();
    expect(wrapper.find('[role="alert"]').text()).toBe('You can create at most 5 groups.');
    expect(setActiveGroupId).not.toHaveBeenCalled();
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined();
  });
});
