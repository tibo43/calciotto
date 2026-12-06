import { createRouter, createWebHistory } from 'vue-router';
import { getToken, getMatchDetailsByID } from '@/services/api';
import { decodeMatchId } from '@/services/shortLink';
import { loadMyGroups } from '@/services/activeGroup';
import { loadFeatureStatus } from '@/services/featureStatus';
import { hasChatFeature } from '@/services/chatThread';
import { GROUP_PAGES, PUBLIC_PAGES } from './pages';

// The match's own group isn't known ahead of time from a bare match id (it
// only ever appears alone, in a URL or a `/m/:code` link), and
// GetMatchDetailsByID resolves an unspecified group_id to the caller's
// *first* group — which silently 404s the moment the match belongs to any
// other group the caller is in. So this tries each of the caller's groups,
// from GET /groups/me, passing it explicitly as group_id until the match is
// found in one of them. A 404 for one group just means the match isn't in
// it, so the search continues; any other failure aborts the search and
// propagates, since it isn't "not this group" but "cannot verify". Returns
// null if the match belongs to no group in the given list at all — either it
// belongs to a group the caller isn't a member of, or the id names no match.
//
// Shared by canEditMatch below and MatchesAndStandings.vue's own resolution
// of a `?match=<code>` deep link (see the `/m/:code` route further down) —
// both need exactly this "which of my groups owns this match" search, one to
// decide an authorization question, the other to decide which group to
// switch into and which season to preselect.
export async function findGroupForMatch(matchId, groups) {
  for (const group of groups) {
    try {
      const details = await getMatchDetailsByID(matchId, group.id);
      return { group, details };
    } catch (error) {
      if (error?.response?.status !== 404) {
        throw error;
      }
      // Not this group — the match may still belong to another one the
      // caller is in, so keep looking rather than giving up here.
    }
  }
  return null;
}

// The editing page (/matches/:id/edit) is admin-only. Every member reads a
// match on /matches/:id (MatchView.vue), so a non-admin has no reason to be
// on the edit page.
//
// This is a FRONTEND-only gate. GET /matches/:id/details itself stays open to
// any group member on the backend (the match page depends on it).
//
// Uses findGroupForMatch above (the caller's groups from GET /groups/me) and
// checks that group's role. Any failure — no owning group found, or a non-404
// error propagated from the search — is treated as "cannot verify" one level
// up, in beforeEnter below: failing closed (redirect) rather than open.
export async function canEditMatch(matchId) {
  const groups = await loadMyGroups();
  const found = await findGroupForMatch(matchId, groups);
  return found ? found.group.role === 'admin' : false;
}

const routes = [
  {
    path: '/',
    name: 'MatchesAndStandings',
    component: () => import('@/components/MatchesAndStandings.vue'),
    props: true
  },
  {
    path: '/rankings',
    name: 'Rankings',
    component: () => import('@/components/v2/RankingsV2.vue'),
  },
  {
    // Creating a match (NewMatchV2.vue). The page itself sends a non-admin
    // home.
    path: '/matches/new',
    name: 'NewMatch',
    component: () => import('@/components/v2/NewMatchV2.vue'),
  },
  {
    path: '/matches/:id',
    name: 'MatchView',
    component: () => import('@/components/v2/MatchView.vue'),
    props: true,
  },
  {
    path: '/matches/:id/edit',
    name: 'MatchDetails',
    component: () => import('@/components/v2/EditMatchV2.vue'),
    props: true,
    beforeEnter: async (to) => {
      try {
        const allowed = await canEditMatch(to.params.id);
        if (!allowed) {
          return { path: '/' };
        }
      } catch (error) {
        // Same degrade-instead-of-break contract as resolveActiveGroup()'s own
        // callers: a failure here (a network error, a malformed id, ...) is
        // treated the same as "not allowed" rather than letting a half-broken
        // navigation through.
        console.error('Error checking match edit access:', error);
        return { path: '/' };
      }
      return true;
    }
  },
  // The "tinylink" used for sharing matches: a bare redirect to
  // `/?match=<code>`, which the home page turns into the match page
  // (MatchView.vue finds the match's own group). decodeMatchId is called here
  // only to validate the code: a malformed one (hand-edited, truncated in
  // transit) falls back home instead of throwing partway through a navigation.
  {
    path: '/m/:code',
    redirect: (to) => {
      try {
        decodeMatchId(to.params.code);
        return { path: '/', query: { match: to.params.code } };
      } catch {
        return '/';
      }
    }
  },
  // Matches and standings used to be two pages; they are one now. Kept as a
  // redirect so an old bookmark or link still lands on the merged page rather
  // than a blank 404.
  {
    path: '/standings',
    redirect: '/'
  },
  // Groups used to be its own page; group management (roster, roles, invite
  // code, teams) is now part of Profile. Kept as a redirect so an old
  // bookmark or link still lands on the merged page rather than a 404.
  {
    path: '/groups',
    redirect: '/profile'
  },
  {
    path: '/profile',
    name: 'Profile',
    component: () => import('@/components/v2/ProfileV2.vue')
  },
  {
    path: '/profile/groups/:id/settings',
    name: 'ProfileGroupSettings',
    component: () => import('@/components/v2/ProfileV2.vue'),
  },
  {
    path: '/profile/groups/:id',
    name: 'ProfileGroup',
    component: () => import('@/components/v2/ProfileV2.vue'),
  },
  {
    path: '/profile/notifications',
    name: 'ProfileNotifications',
    component: () => import('@/components/v2/ProfileV2.vue'),
  },
  {
    path: '/profile/account',
    name: 'ProfileAccount',
    component: () => import('@/components/v2/ProfileV2.vue'),
  },
  // Its own top-level destination, alongside Matches and Profile — not a
  // sub-tab of MatchesAndStandings.vue any more. It owns its own active-group/
  // season resolution the same way MatchesAndStandings.vue does, since it's
  // no longer a child that can read those off a parent page.
  {
    path: '/predictions',
    name: 'Predictions',
    component: () => import('@/components/v2/PredictionsV2.vue')
  },
  // The group chat (hidden `chat` feature, ChatV2.vue): the active group's
  // thread. Without the feature the page sends the player home, as the API
  // would answer 403 on every route.
  {
    path: '/chat',
    name: 'Chat',
    component: () => import('@/components/v2/ChatHost.vue'),
    beforeEnter: async () => {
      const status = await loadFeatureStatus();
      return hasChatFeature(status?.features) ? true : { path: '/' };
    },
  },
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/components/v2/LoginV2.vue')
  },
  {
    path: '/signup',
    name: 'Signup',
    component: () => import('@/components/v2/SignupV2.vue')
  },
  // The page the confirmation email links to: it creates the account
  // (POST /auth/signup/verify) and signs the player in.
  {
    path: '/verify-email',
    name: 'VerifyEmail',
    component: () => import('@/components/v2/VerifyEmailV2.vue')
  },
  // A signed-in player in no group (just signed up with an invitation that
  // stopped working, left their last group, was removed): create a group or
  // join one. The group pages send such a player here (see beforeEach).
  {
    path: '/welcome',
    name: 'Welcome',
    component: () => import('@/components/v2/WelcomeV2.vue')
  },
  // Creating or joining a group is a pop-up over the welcome page (or over
  // Profile for a player who has a group, see guardRoute): these two paths
  // open it. An invite link (/signup?invite=CODE) opened while signed in
  // lands on /join, code filled in.
  {
    path: '/groups/new',
    name: 'NewGroup',
    redirect: () => ({ name: 'Welcome', query: { group: 'create' } })
  },
  {
    path: '/join',
    name: 'JoinGroup',
    redirect: (to) => ({
      name: 'Welcome',
      query: typeof to.query.invite === 'string' && to.query.invite
        ? { group: 'join', code: to.query.invite }
        : { group: 'join' },
    })
  },
  {
    path: '/forgot-password',
    name: 'ForgotPassword',
    component: () => import('@/components/v2/ForgotPasswordV2.vue')
  },
  {
    path: '/reset-password',
    name: 'ResetPassword',
    component: () => import('@/components/v2/ResetPasswordV2.vue')
  }
];

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes,
});

// Where a navigation may go: the login page without a token, the join pop-up
// for an invite link opened while signed in, the welcome page for a group
// page while in no group. Exported for its unit test.
export async function guardRoute(to) {
  // The password-reset pages are public for the same reason Login/Signup are:
  // someone who lost their password has no token to be let through with.
  const isPublic = PUBLIC_PAGES.includes(to.name);
  if (!isPublic && !getToken()) {
    return { name: 'Login' };
  }
  // Signed in, an invite link joins the group rather than making a second
  // account.
  if (to.name === 'Signup' && getToken()) {
    const invite = typeof to.query.invite === 'string' ? to.query.invite : '';
    return invite ? { name: 'JoinGroup', query: { invite } } : { path: '/' };
  }
  // The create/join pop-up opens over Profile for a player who has a group:
  // the welcome page is for a player in none.
  if (to.name === 'Welcome' && to.query.group) {
    const groups = await loadMyGroups().catch(() => null);
    if (groups && groups.length > 0) {
      return { name: 'Profile', query: to.query };
    }
  }
  if (GROUP_PAGES.includes(to.name)) {
    // A failure lets the page through: it degrades the way it always has.
    const groups = await loadMyGroups().catch(() => null);
    if (groups && groups.length === 0) {
      return { name: 'Welcome' };
    }
  }
  return true;
}

router.beforeEach(guardRoute);

export default router;
