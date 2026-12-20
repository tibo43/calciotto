import { mount, flushPromises } from '@vue/test-utils';
import AppToast from '@/components/AppToast.vue';
import SignupV2 from '@/components/v2/SignupV2.vue';
import CityPickerV2 from '@/components/v2/CityPickerV2.vue';
import { signup, setToken } from '@/services/api';

vi.mock('@/services/api', () => ({ signup: vi.fn(), setToken: vi.fn(), searchCities: vi.fn() }));

const ROME = { id: 3169070, name: 'Roma', region: 'Lazio', country_code: 'IT', time_zone: 'Europe/Rome' };

function mountSignup(query = {}) {
  const push = vi.fn();
  const wrapper = mount(SignupV2, {
    attachTo: document.body,
    global: {
      mocks: { $route: { query }, $router: { push } },
      stubs: { 'router-link': { props: ['to'], template: '<a :href="to"><slot /></a>' } },
    },
  });
  return { wrapper, push };
}

const toast = (wrapper) => {
  const { message, type } = wrapper.findComponent(AppToast).vm;
  return { message, type };
};

const options = (wrapper) => wrapper.findAll('.choice-option');

async function choose(wrapper, mode) {
  await options(wrapper)[mode === 'join' ? 0 : 1].trigger('click');
}

async function fillAccount(wrapper) {
  await wrapper.find('#name').setValue('Damien Rossi');
  await wrapper.find('#email').setValue(' damien@calciotto.test ');
  await wrapper.find('#password').setValue('password');
}

async function fillGroup(wrapper, { name = 'Thursday Five', first = 'Reds', second = 'Blues' } = {}) {
  await wrapper.find('#signup-group-name').setValue(name);
  await wrapper.find('#signup-group-first').setValue(first);
  await wrapper.find('#signup-group-second').setValue(second);
  wrapper.findComponent(CityPickerV2).vm.pick(ROME);
  await flushPromises();
}

async function submit(wrapper) {
  await wrapper.find('form').trigger('submit');
  await flushPromises();
}

beforeEach(() => {
  vi.clearAllMocks();
});

describe('SignupV2.vue', () => {
  it('asks for the account first, then the group, with neither choice made', () => {
    const { wrapper } = mountSignup();
    expect(wrapper.find('main').classes()).toEqual(expect.arrayContaining(['page', 'is-auth', 'auth-v2', 'has-toast-room']));
    expect(wrapper.find('h1').text()).toBe('Sign up');
    expect(wrapper.find('.auth-lead').text()).toBe('Join your group with its invite code, or create your own.');
    expect(wrapper.findAll('form label').map((label) => [label.attributes('for'), label.text()])).toEqual([
      ['name', 'Name'],
      ['email', 'Email'],
      ['password', 'Password'],
    ]);
    expect(wrapper.find('#password').attributes('aria-describedby')).toBe('password-hint');
    expect(wrapper.find('#password-hint').text()).toBe('Between 8 and 36 characters.');
    expect(wrapper.find('#signup-group-title').text()).toBe('Your group');
    expect(wrapper.find('[role="radiogroup"]').attributes('aria-labelledby')).toBe('signup-group-title');
    expect(options(wrapper).map((option) => [option.find('.choice-title').text(), option.attributes('aria-checked')])).toEqual([
      ['I have an invite code', 'false'],
      ['Create a group', 'false'],
    ]);
    expect(wrapper.find('#invite-code').exists()).toBe(false);
    expect(wrapper.find('#signup-group-name').exists()).toBe(false);
    expect(wrapper.find('form button[type="submit"]').text()).toBe('Sign up');
    expect(wrapper.findAll('.auth-links a').map((a) => [a.text(), a.attributes('href')])).toEqual([
      ['Already have an account? Log in', '/login'],
    ]);
  });

  it('asks to choose before any request when no group is picked', async () => {
    const { wrapper } = mountSignup();
    await fillAccount(wrapper);
    await submit(wrapper);
    expect(signup).not.toHaveBeenCalled();
    expect(wrapper.find('#choice-missing').text()).toBe('Choose how you join: with an invite code, or by creating a group.');
    expect(wrapper.find('[role="radiogroup"]').attributes('aria-describedby')).toBe('choice-missing');
    await choose(wrapper, 'create');
    expect(wrapper.find('#choice-missing').exists()).toBe(false);
  });

  it('shows the code field under the choice once "invite code" is picked', async () => {
    const { wrapper } = mountSignup();
    await choose(wrapper, 'join');
    expect(options(wrapper)[0].attributes('aria-checked')).toBe('true');
    expect(wrapper.findAll('form label').map((label) => label.attributes('for'))).toEqual(['name', 'email', 'password', 'invite-code']);
    const code = wrapper.find('#invite-code');
    expect(code.classes()).toContain('code-input');
    expect(code.attributes('autocapitalize')).toBe('characters');
    expect(wrapper.find('#invite-code-hint').text()).toBe('Ask your group admin for it.');
    expect(wrapper.find('#password').attributes('autocomplete')).toBe('new-password');
  });

  it('says an address that already has an account under the field, with a link to log in', async () => {
    signup.mockRejectedValue({ response: { status: 400, data: { error: 'email already in use', code: 'email_already_used' } } });
    const { wrapper } = mountSignup({ invite: 'A7FFYDMN' });
    await fillAccount(wrapper);
    await submit(wrapper);
    const error = wrapper.find('#email-taken');
    expect(error.text()).toBe('An account already exists with this email address. Log in');
    expect(error.find('a').attributes('href')).toBe('/login');
    expect(wrapper.find('#email').attributes('aria-invalid')).toBe('true');
    expect(wrapper.find('#email').attributes('aria-describedby')).toBe('email-taken');
    expect(toast(wrapper).message).toBe('');
    await wrapper.find('#email').setValue('other@calciotto.test');
    expect(wrapper.find('#email-taken').exists()).toBe(false);
  });

  it('picks "invite code" and fills it in from ?invite=, saying so while the field holds it', async () => {
    const { wrapper } = mountSignup({ invite: 'A7FFYDMN' });
    expect(options(wrapper)[0].attributes('aria-checked')).toBe('true');
    expect(wrapper.find('#invite-code').element.value).toBe('A7FFYDMN');
    expect(wrapper.find('#invite-code-hint').text()).toBe('Filled in from your invite link.');
    await wrapper.find('#invite-code').setValue('OTHERCOD');
    expect(wrapper.find('#invite-code-hint').text()).toBe('Ask your group admin for it.');
  });

  it.each([[''], ['   ']])('refuses an empty code (%j) in the toast, without calling the API', async (code) => {
    const { wrapper, push } = mountSignup();
    await choose(wrapper, 'join');
    await wrapper.find('#invite-code').setValue(code);
    await fillAccount(wrapper);
    await submit(wrapper);
    expect(signup).not.toHaveBeenCalled();
    expect(toast(wrapper)).toEqual({ message: 'Invite code is required.', type: 'error' });
    expect(push).not.toHaveBeenCalled();
  });

  it('creates a group: its name and two teams, then the account', async () => {
    signup.mockResolvedValue({ verification_sent: true });
    const { wrapper } = mountSignup();
    await choose(wrapper, 'create');
    expect(wrapper.find('#invite-code').exists()).toBe(false);
    expect(wrapper.find('label[for="signup-group-name"]').text()).toBe('Group name');
    expect(wrapper.find('legend').text()).toBe('Teams');
    await fillGroup(wrapper, { name: '  Thursday Five ', first: ' Reds', second: 'Blues ' });
    await fillAccount(wrapper);
    await submit(wrapper);
    expect(signup).toHaveBeenCalledWith({
      name: 'Damien Rossi', email: 'damien@calciotto.test', password: 'password',
      group: { name: 'Thursday Five', teams: ['Reds', 'Blues'], city: { id: 3169070, name: 'Roma' } },
    });
  });

  it.each([
    [{ name: ' ' }, 'signup-group-name', 'Group name must not be empty.'],
    [{ second: '' }, 'signup-group-second', 'Team name must not be empty.'],
    [{ first: 'Blu', second: 'blu' }, 'signup-group-second', 'The two teams need different names.'],
  ])('checks the group (%j) before any request, under the field', async (group, field, message) => {
    const { wrapper } = mountSignup();
    await choose(wrapper, 'create');
    await fillGroup(wrapper, group);
    await fillAccount(wrapper);
    await submit(wrapper);
    expect(signup).not.toHaveBeenCalled();
    expect(wrapper.find(`#${field}`).attributes('aria-invalid')).toBe('true');
    expect(wrapper.find('.field-error').text()).toBe(message);
  });

  it('shows "check your inbox" with the address, and sends the same request again', async () => {
    signup.mockResolvedValue({ verification_sent: true, message: 'check your inbox' });
    const { wrapper, push } = mountSignup({ invite: 'A7FFYDMN' });
    await fillAccount(wrapper);
    await submit(wrapper);
    expect(signup).toHaveBeenCalledWith({ name: 'Damien Rossi', email: 'damien@calciotto.test', password: 'password', inviteCode: 'A7FFYDMN' });
    expect(setToken).not.toHaveBeenCalled();
    expect(push).not.toHaveBeenCalled();
    expect(wrapper.find('h1').text()).toBe('Check your inbox');
    expect(wrapper.find('.sent-email').text()).toBe('damien@calciotto.test');
    expect(wrapper.find('.auth-lead').text()).toContain('It works for 24 hours.');
    expect(wrapper.find('[role="status"]').text()).toBe('Nothing there? Check your spam folder.');

    await wrapper.find('.btn-block').trigger('click');
    await flushPromises();
    expect(signup).toHaveBeenCalledTimes(2);
    expect(signup.mock.calls[1]).toEqual(signup.mock.calls[0]);
    expect(wrapper.find('[role="status"]').text()).toBe('We sent the link again.');

    // Another address: back to the form, as it was.
    await wrapper.find('.link-button').trigger('click');
    expect(wrapper.find('h1').text()).toBe('Sign up');
    expect(wrapper.find('#email').element.value).toBe('damien@calciotto.test');
    expect(wrapper.find('#invite-code').element.value).toBe('A7FFYDMN');
  });

  it('without a mailer (development), stores the token and goes home', async () => {
    signup.mockResolvedValue({ id: 'player-uuid', token: 'jwt-token' });
    const { wrapper, push } = mountSignup({ invite: 'A7FFYDMN' });
    await fillAccount(wrapper);
    await submit(wrapper);
    expect(setToken).toHaveBeenCalledWith('jwt-token');
    expect(push).toHaveBeenCalledWith('/');
  });

  it('shows "Signing up…" and ignores a second submit while the request runs', async () => {
    let resolve;
    signup.mockReturnValue(new Promise((res) => { resolve = res; }));
    const { wrapper } = mountSignup({ invite: 'A7FFYDMN' });
    await fillAccount(wrapper);
    await wrapper.find('form').trigger('submit');
    await flushPromises();
    const button = wrapper.find('form button[type="submit"]');
    expect(button.text()).toBe('Signing up…');
    expect(button.attributes('disabled')).toBeDefined();
    await wrapper.find('form').trigger('submit');
    expect(signup).toHaveBeenCalledTimes(1);
    resolve({ verification_sent: true });
    await flushPromises();
  });

  it("puts the backend's reason in the toast, in the player's language, and stays on the form", async () => {
    signup.mockRejectedValue({ response: { status: 400, data: { error: 'no group matches this invite code', code: 'invite_code_not_found' } } });
    const { wrapper, push } = mountSignup({ invite: 'A7FFYDMN' });
    await fillAccount(wrapper);
    await submit(wrapper);
    expect(toast(wrapper)).toEqual({ message: 'No group matches this invite code.', type: 'error' });
    expect(push).not.toHaveBeenCalled();
    expect(wrapper.find('form button[type="submit"]').text()).toBe('Sign up');
  });

  it("puts a refused group name under its field", async () => {
    signup.mockRejectedValue({ response: { status: 400, data: { error: 'group name must be at most 60 characters', code: 'group_name_too_long', params: { max: 60 } } } });
    const { wrapper } = mountSignup();
    await choose(wrapper, 'create');
    await fillGroup(wrapper);
    await fillAccount(wrapper);
    await submit(wrapper);
    expect(wrapper.find('.field-error').text()).toBe('Group name must be at most 60 characters.');
    expect(toast(wrapper).message).toBe('');
  });

  it('falls back to a generic toast when the backend gives no reason', async () => {
    signup.mockRejectedValue(new Error('Network Error'));
    const { wrapper } = mountSignup({ invite: 'A7FFYDMN' });
    await fillAccount(wrapper);
    await submit(wrapper);
    expect(toast(wrapper)).toEqual({ message: 'Signup failed. Please try again.', type: 'error' });
  });
});
