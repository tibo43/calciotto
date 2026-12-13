import { mount, flushPromises } from '@vue/test-utils';
import VerifyEmailV2 from '@/components/v2/VerifyEmailV2.vue';
import { getToken, setToken, verifySignup } from '@/services/api';
import { clearActiveGroupId } from '@/services/activeGroup';
import { disablePushOnLogout } from '@/services/pushNotifications';

vi.mock('@/services/api', () => ({ getToken: vi.fn(), setToken: vi.fn(), verifySignup: vi.fn() }));
vi.mock('@/services/activeGroup', () => ({ clearActiveGroupId: vi.fn() }));
vi.mock('@/services/pushNotifications', () => ({ disablePushOnLogout: vi.fn() }));

let assign;

function mountVerify(query = { token: 'raw-token' }) {
  return mount(VerifyEmailV2, {
    global: {
      mocks: { $route: { query } },
      stubs: { 'router-link': { props: ['to'], template: '<a :href="to"><slot /></a>' } },
    },
  });
}

const codeError = (code) => ({ response: { status: 400, data: { error: 'x', code } } });

beforeEach(() => {
  vi.clearAllMocks();
  getToken.mockReturnValue(null);
  disablePushOnLogout.mockResolvedValue();
  assign = vi.fn();
  vi.stubGlobal('location', { ...window.location, assign });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('VerifyEmailV2.vue', () => {
  it('confirms the address, signs in and loads the app', async () => {
    let resolve;
    verifySignup.mockReturnValue(new Promise((res) => { resolve = res; }));
    const wrapper = mountVerify();
    await flushPromises();
    expect(wrapper.find('h1').text()).toBe('Confirming your email');
    expect(wrapper.find('[role="status"]').text()).toBe('One moment…');
    resolve({ id: 'p1', token: 'jwt', invite_no_longer_valid: false });
    await flushPromises();
    expect(verifySignup).toHaveBeenCalledWith('raw-token');
    expect(disablePushOnLogout).not.toHaveBeenCalled();
    expect(clearActiveGroupId).toHaveBeenCalled();
    expect(setToken).toHaveBeenCalledWith('jwt');
    expect(assign).toHaveBeenCalledWith('/');
  });

  it('sends a player whose invitation stopped working to the welcome page', async () => {
    verifySignup.mockResolvedValue({ id: 'p1', token: 'jwt', invite_no_longer_valid: true });
    mountVerify();
    await flushPromises();
    expect(assign).toHaveBeenCalledWith('/welcome?invite=expired');
  });

  it('first stops the notifications of an account already signed in here', async () => {
    getToken.mockReturnValue('old-jwt');
    const order = [];
    disablePushOnLogout.mockImplementation(async () => { order.push('push-off'); });
    setToken.mockImplementation(() => order.push('set-token'));
    verifySignup.mockResolvedValue({ id: 'p1', token: 'jwt' });
    mountVerify();
    await flushPromises();
    expect(order).toEqual(['push-off', 'set-token']);
  });

  it.each([
    [{}, 'expired'],
    [{ token: '' }, 'expired'],
  ])('says the link does not work without a token (%j)', async (query) => {
    const wrapper = mountVerify(query);
    await flushPromises();
    expect(verifySignup).not.toHaveBeenCalled();
    expect(wrapper.find('h1').text()).toBe('This link doesn’t work');
    expect(wrapper.findAll('.auth-links a').map((a) => a.attributes('href'))).toEqual(['/login', '/signup']);
  });

  it('explains an expired or used link, with a way back', async () => {
    verifySignup.mockRejectedValue(codeError('invalid_signup_token'));
    const wrapper = mountVerify();
    await flushPromises();
    expect(wrapper.find('[role="alert"]').text()).toContain('expired or was already used');
    expect(wrapper.find('.btn').exists()).toBe(false);
    expect(setToken).not.toHaveBeenCalled();
  });

  it('sends a taken address to the login page', async () => {
    verifySignup.mockRejectedValue(codeError('email_already_used'));
    const wrapper = mountVerify();
    await flushPromises();
    expect(wrapper.find('[role="alert"]').text()).toBe('An account already exists for this email address. Log in instead.');
    expect(wrapper.findAll('.auth-links a').map((a) => a.attributes('href'))).toEqual(['/login']);
  });

  it('offers to try again after any other failure', async () => {
    verifySignup.mockRejectedValueOnce(new Error('Network Error'));
    const wrapper = mountVerify();
    await flushPromises();
    expect(wrapper.find('[role="alert"]').text()).toBe('Could not confirm your email. Please try again.');
    verifySignup.mockResolvedValue({ id: 'p1', token: 'jwt' });
    await wrapper.find('.btn').trigger('click');
    await flushPromises();
    expect(verifySignup).toHaveBeenCalledTimes(2);
    expect(assign).toHaveBeenCalledWith('/');
  });
});
