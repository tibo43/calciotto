import { guardRoute } from '@/router/index';
import { getToken } from '@/services/api';
import { loadMyGroups } from '@/services/activeGroup';
import { GROUP_PAGES, PUBLIC_PAGES } from '@/router/pages';

vi.mock('@/services/api', () => ({ getToken: vi.fn(), getMatchDetailsByID: vi.fn() }));
vi.mock('@/services/activeGroup', () => ({ loadMyGroups: vi.fn() }));
vi.mock('@/services/featureStatus', () => ({ loadFeatureStatus: vi.fn() }));

beforeEach(() => {
  vi.clearAllMocks();
  getToken.mockReturnValue('jwt');
  loadMyGroups.mockResolvedValue([{ id: 'group-a' }]);
});

describe('guardRoute', () => {
  it('sends a visitor without a token to the login page, except on the public pages', async () => {
    getToken.mockReturnValue(null);
    await expect(guardRoute({ name: 'Profile', query: {} })).resolves.toEqual({ name: 'Login' });
    for (const name of PUBLIC_PAGES) {
      await expect(guardRoute({ name, query: {} })).resolves.toBe(true);
    }
    expect(PUBLIC_PAGES).toContain('VerifyEmail');
  });

  it('turns an invite link opened while signed in into joining the group', async () => {
    await expect(guardRoute({ name: 'Signup', query: { invite: 'A7FFYDMN' } }))
      .resolves.toEqual({ name: 'JoinGroup', query: { invite: 'A7FFYDMN' } });
    await expect(guardRoute({ name: 'Signup', query: {} })).resolves.toEqual({ path: '/' });
  });

  it('sends a player in no group from every group page to the welcome page', async () => {
    loadMyGroups.mockResolvedValue([]);
    for (const name of GROUP_PAGES) {
      await expect(guardRoute({ name, query: {} })).resolves.toEqual({ name: 'Welcome' });
    }
    for (const name of ['Profile', 'Welcome', 'NewGroup', 'JoinGroup', 'ProfileAccount']) {
      await expect(guardRoute({ name, query: {} })).resolves.toBe(true);
    }
  });

  it('opens the create/join pop-up over Profile for a player who has a group, over the welcome page otherwise', async () => {
    const query = { group: 'join', code: 'A7FFYDMN' };
    await expect(guardRoute({ name: 'Welcome', query })).resolves.toEqual({ name: 'Profile', query });
    loadMyGroups.mockResolvedValue([]);
    await expect(guardRoute({ name: 'Welcome', query })).resolves.toBe(true);
  });

  it('lets a group page through for a player with a group, or when the groups cannot be read', async () => {
    await expect(guardRoute({ name: 'MatchesAndStandings', query: {} })).resolves.toBe(true);
    loadMyGroups.mockRejectedValue(new Error('offline'));
    await expect(guardRoute({ name: 'Rankings', query: {} })).resolves.toBe(true);
  });
});
