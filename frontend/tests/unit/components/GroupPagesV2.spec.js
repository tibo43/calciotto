import { mount, flushPromises } from '@vue/test-utils';
import GroupDialogV2 from '@/components/v2/GroupDialogV2.vue';
import WelcomeV2 from '@/components/v2/WelcomeV2.vue';
import CityPickerV2 from '@/components/v2/CityPickerV2.vue';
import { groupDialogOf, withGroupDialog } from '@/services/v2Groups';
import { createGroup, getInviteCode, joinGroup } from '@/services/api';
import { clearMyGroupsCache, loadMyGroups, setActiveGroupId } from '@/services/activeGroup';

vi.mock('@/services/api', () => ({ createGroup: vi.fn(), getInviteCode: vi.fn(), joinGroup: vi.fn(), searchCities: vi.fn() }));
vi.mock('@/services/activeGroup', () => ({ clearMyGroupsCache: vi.fn(), loadMyGroups: vi.fn(), setActiveGroupId: vi.fn() }));

let assign;

function mountPage(component, query = {}, props = {}) {
  const replace = vi.fn();
  const v2Context = { hide: false, pageTitle: '', backTo: '' };
  const wrapper = mount(component, {
    props,
    attachTo: document.body,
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

const joinDialog = (invite = '') => mountPage(GroupDialogV2, {}, { mode: 'join', invite });
const createDialog = () => mountPage(GroupDialogV2, {}, { mode: 'create' });

beforeEach(() => {
  vi.clearAllMocks();
  loadMyGroups.mockResolvedValue([{ id: 'g0' }]);
  assign = vi.fn();
  vi.stubGlobal('location', { ...window.location, assign, origin: 'https://club.example.test' });
});

afterEach(() => {
  vi.unstubAllGlobals();
  document.body.innerHTML = '';
  document.documentElement.style.overflow = '';
});

describe('the pop-up in the URL', () => {
  it('reads ?group=create or ?group=join with its code', () => {
    expect(groupDialogOf({})).toBeNull();
    expect(groupDialogOf({ group: 'other' })).toBeNull();
    expect(groupDialogOf({ group: 'create', code: 'X' })).toEqual({ mode: 'create', invite: '' });
    expect(groupDialogOf({ group: 'join', code: 'A7FFYDMN' })).toEqual({ mode: 'join', invite: 'A7FFYDMN' });
    // The welcome page's own ?invite=expired is not a code.
    expect(groupDialogOf({ group: 'join', invite: 'expired' })).toEqual({ mode: 'join', invite: '' });
  });

  it('opens and closes it, keeping the rest of the query', () => {
    expect(withGroupDialog({ invite: 'expired' }, 'create')).toEqual({ invite: 'expired', group: 'create' });
    expect(withGroupDialog({ group: 'join', code: 'A', invite: 'expired' }, '')).toEqual({ invite: 'expired' });
    expect(withGroupDialog({ group: 'join', code: 'A' }, 'join')).toEqual({ code: 'A', group: 'join' });
  });
});

describe('WelcomeV2.vue', () => {
  it('offers to create a group or join one', async () => {
    loadMyGroups.mockResolvedValue([]);
    const { wrapper, replace } = mountPage(WelcomeV2);
    await flushPromises();
    expect(wrapper.find('h1').text()).toBe('Welcome to Agoran');
    expect(wrapper.findAll('.welcome-actions button').map((b) => b.text())).toEqual(['Create a group', 'Join with a code']);
    await wrapper.findAll('.welcome-actions button')[0].trigger('click');
    expect(replace).toHaveBeenCalledWith({ query: { group: 'create' } });
    replace.mockClear();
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

  it('shows the pop-up the URL asks for, and closes it by dropping it from the URL', async () => {
    loadMyGroups.mockResolvedValue([]);
    const { wrapper, replace } = mountPage(WelcomeV2, { invite: 'expired', group: 'join', code: 'A7FFYDMN' });
    await flushPromises();
    expect(wrapper.find('[role="dialog"]').exists()).toBe(true);
    expect(wrapper.find('#join-code').element.value).toBe('A7FFYDMN');
    await wrapper.find('.dialog-v2-close').trigger('click');
    expect(replace).toHaveBeenCalledWith({ query: { invite: 'expired' } });
  });

  it('sends a player who has a group by now home', async () => {
    const { replace } = mountPage(WelcomeV2);
    await flushPromises();
    expect(replace).toHaveBeenCalledWith('/');
  });
});

describe('GroupDialogV2.vue, joining', () => {
  it('is a titled pop-up that closes on its button, on Escape and on the dimmed page', async () => {
    const { wrapper } = joinDialog();
    const dialog = wrapper.find('[role="dialog"]');
    expect(dialog.attributes('aria-modal')).toBe('true');
    expect(wrapper.find(`#${dialog.attributes('aria-labelledby')}`).text()).toBe('Join a group');
    // The page behind does not scroll, and the field has the focus.
    expect(document.documentElement.style.overflow).toBe('hidden');
    expect(document.activeElement.id).toBe('join-code');
    await wrapper.find('.dialog-v2-close').trigger('click');
    await dialog.trigger('keydown', { key: 'Escape' });
    await wrapper.find('.dialog-v2-scrim').trigger('click');
    expect(wrapper.emitted('close')).toHaveLength(3);
    // A click inside the card is not a click on the dimmed page.
    await dialog.trigger('click');
    expect(wrapper.emitted('close')).toHaveLength(3);
    wrapper.unmount();
    expect(document.documentElement.style.overflow).toBe('');
  });

  it('fills the code in from an invite link, joins, makes the group active and reloads into it', async () => {
    joinGroup.mockResolvedValue({ group: { id: 'g1' }, already_member: false });
    const { wrapper } = joinDialog('A7FFYDMN');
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
    const { wrapper } = joinDialog('A7FFYDMN');
    await wrapper.find('form').trigger('submit');
    await flushPromises();
    expect(setActiveGroupId).toHaveBeenCalledWith('g2');
    expect(assign).toHaveBeenCalledWith('/');
  });

  it('asks for a code, and shows a refusal under the field', async () => {
    const { wrapper } = joinDialog();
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

describe('GroupDialogV2.vue, creating', () => {
  async function fill(wrapper, { name = 'Thursday Five', first = 'Reds', second = 'Blues' } = {}) {
    await wrapper.find('#new-group-name').setValue(name);
    await wrapper.find('#new-group-first').setValue(first);
    await wrapper.find('#new-group-second').setValue(second);
    wrapper.findComponent(CityPickerV2).vm.pick({ id: 3451190, name: 'Rio de Janeiro', region: 'Rio de Janeiro', country_code: 'BR', time_zone: 'America/Sao_Paulo' });
    await flushPromises();
  }

  it('creates the group, then shows its invite code to share', async () => {
    createGroup.mockResolvedValue({ id: 'g9', name: 'Thursday Five' });
    getInviteCode.mockResolvedValue({ invite_code: 'K7PQ2MXA' });
    const { wrapper } = createDialog();
    expect(wrapper.find('.dialog-v2-title').text()).toBe('New group');
    await fill(wrapper, { name: ' Thursday Five ' });
    await wrapper.find('form').trigger('submit');
    await flushPromises();
    expect(createGroup).toHaveBeenCalledWith('Thursday Five', ['Reds', 'Blues'], { id: 3451190, name: 'Rio de Janeiro' });
    expect(setActiveGroupId).toHaveBeenCalledWith('g9');
    expect(clearMyGroupsCache).toHaveBeenCalled();
    expect(wrapper.find('.dialog-v2-title').text()).toBe('Your group is ready');
    expect(wrapper.find('.invite-code').text()).toBe('K7PQ2MXA');
    expect(wrapper.find('.share-stub').attributes('data-text')).toContain('https://club.example.test/signup?invite=K7PQ2MXA');
    await wrapper.find('.created-open').trigger('click');
    expect(assign).toHaveBeenCalledWith('/');
  });

  it('still opens the group when its code cannot be read', async () => {
    createGroup.mockResolvedValue({ id: 'g9' });
    getInviteCode.mockRejectedValue(new Error('offline'));
    const { wrapper } = createDialog();
    await fill(wrapper);
    await wrapper.find('form').trigger('submit');
    await flushPromises();
    expect(wrapper.find('.invite-code').exists()).toBe(false);
    expect(wrapper.find('.created-open').exists()).toBe(true);
  });

  it('checks the names before any request', async () => {
    const { wrapper } = createDialog();
    await fill(wrapper, { second: 'reds' });
    await wrapper.find('form').trigger('submit');
    expect(createGroup).not.toHaveBeenCalled();
    expect(wrapper.find('.field-error').text()).toBe('The two teams need different names.');
  });

  it('shows the limit, and other refusals, above the button', async () => {
    createGroup.mockRejectedValue({ response: { status: 409, data: { error: 'you can create at most 5 groups', code: 'group_limit_reached', params: { max: 5 } } } });
    const { wrapper } = createDialog();
    await fill(wrapper);
    await wrapper.find('form').trigger('submit');
    await flushPromises();
    expect(wrapper.find('[role="alert"]').text()).toBe('You can create at most 5 groups.');
    expect(setActiveGroupId).not.toHaveBeenCalled();
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined();
  });
});
