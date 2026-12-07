<template>
  <div id="app" class="design-v2" :class="{ 'dark-mode': isDarkMode }">
    <PlayerGuide v-if="guideMode" :required="guideMode === 'required'" :saving="savingGuide"
      :dark="isDarkMode" :error="showText(guideError)" @finish="finishGuide" @dismiss="closeGuide" @skip="skipGuide" />
    <div v-else class="app-container wrap" :class="{ 'is-confirming': v2Context.confirming, 'is-picking-csc': v2Context.pickingCsc }">
        <header class="topbar" :class="{ 'has-chat': showChatLink }">
          <div class="topbar-left">
            <template v-if="v2Context.pageTitle">
              <router-link class="back" :to="v2Context.backTo || '/profile'" :aria-label="$t('common.back')">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M15 5l-7 7 7 7"/></svg>
              </router-link>
              <h1 class="page-title">{{ v2Context.pageTitle }}</h1>
            </template>
            <template v-else>
            <!-- The Agora on a phone: back instead of the logo, the same
                 group box as every page (no season), then search and mute;
                 no tab bar. -->
            <a v-if="isChatRoute" class="back chat-mobile-only" href="/" :aria-label="$t('common.back')" @click.prevent="leaveChat">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M15 5l-7 7 7 7"/></svg>
            </a>
            <router-link class="brand" :class="{ 'chat-web-only': isChatRoute }" to="/" :aria-label="$t('nav.home')">
              <img class="brand-mark brand-mark-dark" src="/icons/v2/header-symbole-sombre.png" width="40" height="40" alt="">
              <img class="brand-mark brand-mark-light" src="/icons/v2/header-symbole-clair.png" width="40" height="40" alt="">
            </router-link>
            <div v-if="isAuthenticatedRoute && !v2Context.hide" class="ctx-pair" :class="{ 'is-chat': isChatRoute }" :aria-label="$t('context.label')">
              <button ref="ctxGroup" class="ctx" type="button" aria-haspopup="true" :aria-expanded="String(ctxOpen === 'group')"
                :aria-label="ctxGroupAriaLabel" @click="toggleCtx('group')">
                <span class="ctx-name" aria-hidden="true">{{ v2GroupLabel }}</span>
                <span v-if="isChatRoute && otherGroupsUnread.count" class="ctx-dot" aria-hidden="true"></span>
                <svg class="chev" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><path d="M2 4l4 4 4-4"/></svg>
              </button>
              <button v-if="!isChatRoute" ref="ctxSeason" class="ctx" :class="{ 'is-disabled': !v2HasSeasons }" type="button" :disabled="!v2HasSeasons"
                aria-haspopup="true" :aria-expanded="String(ctxOpen === 'season')"
                :aria-label="`${$t('context.season')}: ${v2SeasonLabel}`" @click="toggleCtx('season')">
                <span v-if="showChatLink && v2SeasonShort !== v2SeasonLabel" class="ctx-name" aria-hidden="true"><span class="season-full">{{ v2SeasonLabel }}</span><span class="season-short">{{ v2SeasonShort }}</span></span>
                <span v-else class="ctx-name" aria-hidden="true">{{ v2SeasonLabel }}</span>
                <svg v-if="v2HasSeasons" class="chev" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><path d="M2 4l4 4 4-4"/></svg>
              </button>
              <!-- The app's one drop-down list; in the Agora each group
                   carries its unread messages. -->
              <PickList v-if="ctxOpen === 'group'" :items="ctxGroupItems" :current="v2Context.groupId" :label="$t('context.group')"
                :anchor="$refs.ctxGroup" @pick="pickCtx('group', $event)" @close="ctxOpen = ''" />
              <PickList v-if="ctxOpen === 'season'" :items="ctxSeasonItems" :current="v2Context.season" :label="$t('context.season')"
                :anchor="$refs.ctxSeason" align="right" @pick="pickCtx('season', $event)" @close="ctxOpen = ''" />
            </div>
            <ChatHeaderTools v-if="isChatRoute && v2Context.chatTools" class="chat-mobile-only" :muted="v2Context.chatTools.muted"
              :disabled="v2Context.chatTools.disabled" @search="v2Context.chatTools.onSearch()"
              @mute="v2Context.chatTools.onMute()" />
            </template>
          </div>
          <GearLink v-if="v2Context.pageTitle && v2Context.pageAction" class="btn btn-ghost hero-manage page-action"
            :to="v2Context.pageAction.to" :label="v2Context.pageAction.label" />
          <nav v-if="isAuthenticatedRoute && !v2Context.pageTitle" class="dnav" :aria-label="$t('nav.main')">
            <router-link v-for="item in v2NavItems" :key="item.to" :to="item.to" class="nav-text" :class="{ 'is-on': item.on }"
              :aria-current="item.on ? 'page' : null">
              <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="item.icon" /></svg>
              {{ item.label }}
            </router-link>
          </nav>
          <template v-if="showChatLink">
            <span class="chat-sep" aria-hidden="true"></span>
            <ChatLink :class="{ 'chat-web-only': isChatRoute }" :count="chatUnreadTotal.count" :capped="chatUnreadTotal.capped" :active="isChatRoute" />
          </template>
          <!-- No theme toggle here: in v2 the theme is a setting, on the
               Account page (ProfileV2), not a control on every page. -->
        </header>
        <!-- Main Content -->
        <main class="main-content" :class="{ 'no-top-bar-on-mobile': isAuthenticatedRoute, 'is-chat': isChatRoute }">
          <router-view />
        </main>

        <nav v-if="isAuthenticatedRoute && !isChatRoute" class="tabbar" :aria-label="$t('nav.main')">
          <router-link v-for="item in v2NavItems" :key="item.to" :to="item.to" class="nav-ico" :class="{ 'is-on': item.on }"
            :aria-current="item.on ? 'page' : null">
            <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="item.icon" /></svg>
            <span class="nav-ico-label">{{ item.label }}</span>
          </router-link>
        </nav>
    </div>
    <!-- Outside the guide/app switch, so a failed language save is reported
         on any page, the guide included. -->
    <LocaleSaveErrorToast />
  </div>
</template>

<script>
import PlayerGuide from '@/components/PlayerGuide.vue';
import { messageKey, showText } from '@/i18n';
import GearLink from '@/components/v2/GearLink.vue';
import ChatLink from '@/components/v2/ChatLink.vue';
import PickList from '@/components/v2/PickList.vue';
import ChatHeaderTools from '@/components/v2/ChatHeaderTools.vue';
import { hasChatFeature, shortSeason } from '@/services/chatThread';
import { UNREAD_CAP, chatUnread, refreshChatUnread, resetChatUnread, unreadBadgeText, unreadTotal } from '@/services/chatUnread';
import LocaleSaveErrorToast from '@/components/LocaleSaveErrorToast.vue';
import { clearToken, completeGuide, getSessionKey, getToken, logoutSession } from '@/services/api';
import { clearActiveGroupId, clearMyGroupsCache } from '@/services/activeGroup';
import { PUBLIC_PAGES } from '@/router/pages';
import { syncThemeColorMeta, prefersDarkTheme } from '@/services/theme';
import { resetSavedLocale, syncSavedLocale } from '@/services/playerLocale';
import { checkPushOnLoad, disablePushOnLogout } from '@/services/pushNotifications';
import {
  knownFeatureStatus, loadFeatureStatus, rememberGuideCompletion, resetFeatureStatus
} from '@/services/featureStatus';

// Routes reachable without a token — nothing group-related is shown there.
const PUBLIC_ROUTE_NAMES = PUBLIC_PAGES;

export default {
  name: 'App',
  components: { ChatHeaderTools, ChatLink, GearLink, LocaleSaveErrorToast, PickList, PlayerGuide },
  provide() {
    return {
      v2Context: this.v2Context,
      openGuide: this.openGuide,
    };
  },
  data() {
    return {
      isDarkMode: prefersDarkTheme(),
      guideMode: null,
      savingGuide: false,
      guideError: '',
      v2Context: { label: '', confirming: false, pickingCsc: false, hide: false, pageTitle: '', backTo: '', pageAction: null, groups: [], seasons: [], groupId: '', season: '', onGroup: null, onSeason: null, chatTools: null },
      // The hidden `chat` feature: the header bubble and the /chat page.
      chatEnabled: false,
      chatUnread,
      // The top bar's open list: '', 'group' or 'season'.
      ctxOpen: '',
      // Bumped on logout, so a guide answer for the previous session is
      // ignored when it lands.
      guideRequest: 0
    };
  },
  computed: {
    // Gates the nav-menu links (Matches/Groups) and the Profile/Logout icons:
    // all three require a token, so showing them on a public route (where
    // there's no session to act on) makes a standalone login/signup page
    // read as the logged-in app shell instead of its own view.
    isAuthenticatedRoute() {
      return this.isAuthenticatedRouteName(this.$route.name);
    },
    isV2Home() {
      // Only the home itself: a match page is not a tab of the menu, so it
      // highlights none (the same for the edit and new match pages).
      return this.$route.name === 'MatchesAndStandings';
    },
    // What the group select shows (see .ctx-name in design-v2-ui.css).
    v2GroupLabel() {
      const group = (this.v2Context.groups || []).find((item) => item.id === this.v2Context.groupId);
      return group ? group.name : '';
    },
    isChatRoute() {
      return this.$route.name === 'Chat';
    },
    ctxGroupItems() {
      return (this.v2Context.groups || []).map((group) => {
        const item = { id: group.id, label: group.name };
        // In the Agora, the other groups' unread messages (the one on
        // screen is being read).
        const unread = this.isChatRoute && group.id !== this.v2Context.groupId ? this.chatUnread.groups[group.id] : null;
        if (!unread || !unread.count) return item;
        item.badge = unreadBadgeText(unread);
        item.ariaLabel = unread.capped
          ? this.$t('chat.groupUnreadMore', { name: group.name, n: UNREAD_CAP })
          : this.$t('chat.groupUnread', { name: group.name, n: unread.count }, unread.count);
        return item;
      });
    },
    otherGroupsUnread() {
      return unreadTotal(this.chatUnread.groups, this.v2Context.groupId);
    },
    ctxGroupAriaLabel() {
      const base = `${this.$t('context.group')}: ${this.v2GroupLabel}`;
      return this.isChatRoute && this.otherGroupsUnread.count ? this.$t('chat.otherGroupsUnread', { name: base }) : base;
    },
    ctxSeasonItems() {
      return (this.v2Context.seasons || []).map((season) => ({ id: season, label: season }));
    },
    // The bubble's badge: every group's unread messages together.
    chatUnreadTotal() {
      return unreadTotal(this.chatUnread.groups);
    },
    showChatLink() {
      return this.chatEnabled && this.isAuthenticatedRoute && !this.v2Context.pageTitle;
    },
    // « 26-27 » for a header that also holds the bubble, under 400px.
    v2SeasonShort() {
      return this.v2HasSeasons ? shortSeason(this.v2Context.season) : this.v2SeasonLabel;
    },
    v2HasSeasons() {
      return (this.v2Context.seasons || []).length > 0;
    },
    // Keep the season control in the same place when a group has no
    // matches yet, so the header does not jump. The visible label is
    // "No season yet" and the select is disabled.
    v2SeasonLabel() {
      return this.v2HasSeasons ? (this.v2Context.season || '') : this.$t('context.noSeason');
    },
    isV2Profile() {
      return String(this.$route.path || '').startsWith('/profile');
    },
    // The v2 menu: icon and name in the desktop top bar, icon and name in
    // the phone tab bar. The visible label is the accessible name.
    v2NavItems() {
      return [
        { to: '/', label: this.$t('nav.matches'), on: this.isV2Home, icon: 'M3 9a9 3 0 1 0 18 0 9 3 0 1 0-18 0zM3 9v6a9 3 0 0 0 18 0V9M7 9a5 1.4 0 1 0 10 0 5 1.4 0 1 0-10 0zM7.5 17.6v-3M12 18v-3M16.5 17.6v-3' },
        { to: '/rankings', label: this.$t('nav.rankings'), on: this.$route.name === 'Rankings', icon: 'M8 21h8M12 17v4M7 4h10v5a5 5 0 0 1-10 0V4zM7 6H4v2a3 3 0 0 0 3 3M17 6h3v2a3 3 0 0 1-3 3' },
        { to: '/predictions', label: this.$t('nav.predictions'), on: this.$route.name === 'Predictions', icon: 'M11 12a1 1 0 1 0 2 0 1 1 0 1 0-2 0M12 7a5 5 0 1 0 5 5M13 3.055a9 9 0 1 0 7.941 7.945M15 6v3h3l3-3h-3V3zM15 9l-3 3' },
        { to: '/profile', label: this.$t('nav.profile'), on: this.isV2Profile, icon: 'M12 4a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM4 21a8 8 0 0 1 16 0' },
      ];
    }
  },
  watch: {
    isDarkMode(isDark) {
      syncThemeColorMeta(isDark);
    },
    '$route.fullPath'() {
      this.ctxOpen = '';
    },
    '$route.name'() {
      this.syncGuide();
      this.syncLocale();
      // Signed in without a reload (from the login page): put back the
      // notifications a session that expired had to drop (once per player).
      if (this.isAuthenticatedRoute && getToken()) checkPushOnLoad(true);
    }
  },
  created() {
    this.syncGuide();
    this.syncLocale();
  },
  mounted() {
    // Android keeps an uninstalled app's notifications going through Chrome,
    // and Chrome can drop a subscription on its own: checkPushOnLoad turns
    // the first off and, signed in, puts the second back. Fire and forget:
    // it never blocks the page.
    checkPushOnLoad(Boolean(getToken()));

    syncThemeColorMeta(this.isDarkMode);
    document.addEventListener('visibilitychange', this.onVisibilityChange);
  },
  beforeUnmount() {
    document.removeEventListener('visibilitychange', this.onVisibilityChange);
  },
  methods: {
    showText,
    toggleTheme() {
      this.isDarkMode = !this.isDarkMode;
      localStorage.setItem('calciotto-theme', this.isDarkMode ? 'dark' : 'light');
    },
    toggleCtx(which) {
      this.ctxOpen = this.ctxOpen === which ? '' : which;
    },
    pickCtx(which, value) {
      this.ctxOpen = '';
      if (which === 'group') {
        if (value !== this.v2Context.groupId && this.v2Context.onGroup) this.v2Context.onGroup(value);
      } else if (value !== this.v2Context.season && this.v2Context.onSeason) {
        this.v2Context.onSeason(value);
      }
    },
    isAuthenticatedRouteName(name) {
      // A missing name is the router's start location, before the real
      // route has matched. That is not an authenticated page — treating it
      // as one would flash the redesign onto login.
      return Boolean(name) && !PUBLIC_ROUTE_NAMES.includes(name);
    },
    // The first-run guide is the one thing the shell still asks the server
    // (GET /players/me/features, once per session). It never holds the page:
    // the app paints straight away and the guide opens when the answer says
    // the player has not done it yet.
    async syncGuide() {
      if (!this.isAuthenticatedRoute) {
        if (this.guideMode === 'required') this.guideMode = null;
        return;
      }
      const requestId = this.guideRequest;
      const sessionKey = getSessionKey();
      const status = knownFeatureStatus() ?? await loadFeatureStatus();
      if (requestId !== this.guideRequest || sessionKey !== getSessionKey()) return;
      if (!this.isAuthenticatedRoute) return;
      this.chatEnabled = hasChatFeature(status.features);
      this.refreshChatUnread();
      if (status.guideCompleted === false) {
        if (!this.guideMode) {
          this.guideMode = 'required';
          this.guideError = '';
          this.savingGuide = false;
        }
      } else if (this.guideMode === 'required') {
        this.guideMode = null;
      }
    },
    // After a failed save: let the player in for this session only. The
    // server still says the guide is incomplete, so the next session asks
    // again.
    skipGuide() {
      if (this.guideMode !== 'required' || this.savingGuide) return;
      rememberGuideCompletion();
      this.guideMode = null;
      this.guideError = '';
    },
    // Every group's unread count (services/chatUnread.js), for the
    // bubble and the Agora's group picker: on the first page, on each page
    // change and when the app comes back to the foreground, at most once
    // every 2 minutes.
    refreshChatUnread() {
      if (!this.chatEnabled || !this.isAuthenticatedRoute) return;
      refreshChatUnread();
    },
    onVisibilityChange() {
      if (document.visibilityState === 'visible') this.refreshChatUnread();
    },
    openGuide() {
      if (!this.guideMode) this.guideMode = 'replay';
    },
    closeGuide() {
      if (this.guideMode === 'replay') this.guideMode = null;
    },
    async finishGuide() {
      if (this.guideMode === 'replay') {
        this.closeGuide();
        return;
      }
      if (this.guideMode !== 'required' || this.savingGuide) return;
      const sessionKey = getSessionKey();
      this.savingGuide = true;
      this.guideError = '';
      try {
        await completeGuide();
        if (sessionKey === getSessionKey()) {
          rememberGuideCompletion();
          this.guideMode = null;
        }
      } catch {
        if (sessionKey === getSessionKey() && this.guideMode === 'required') {
          this.guideError = messageKey('guide.saveError');
        }
      } finally {
        if (sessionKey === getSessionKey()) this.savingGuide = false;
      }
    },
    // The player's saved language on a signed-in page (a no-op after the
    // first read of the session, or when main.js already did it); the
    // browser's language on a public one, whatever was chosen before.
    syncLocale() {
      if (this.isAuthenticatedRoute) syncSavedLocale();
      else resetSavedLocale();
    },
    // The chat's back arrow returns to the page the player came from; opened
    // straight on the chat (a notification, a shared link), there is none in
    // the app, so it goes home.
    leaveChat() {
      if (window.history.state && window.history.state.back) this.$router.back();
      else this.$router.push('/');
    },
    async logout() {
      // Invalidate an in-flight features response before anything awaits, so
      // it can't open this session's guide after logout.
      this.guideRequest += 1;
      this.guideMode = null;
      resetFeatureStatus();
      this.chatEnabled = false;
      resetChatUnread();
      // Before the token goes: the next account on this device must not get
      // this one's notifications, and the backend needs the token to forget
      // the device.
      await disablePushOnLogout();
      try {
        await logoutSession();
      } catch {
        console.warn('Could not revoke the server session.');
      }
      clearToken();
      resetSavedLocale();
      // The next account to log in on this browser must not inherit this
      // one's group — the stale-id fallback would catch it, but only after a
      // request scoped to a group they may not belong to.
      clearActiveGroupId();
      // Clear the cached groups promise to prevent the next logged-in user from
      // seeing the previous user's group memberships/roles. Without this, the
      // in-memory promise cache would survive the logout and return stale data.
      clearMyGroupsCache();
      this.$router.push('/login');
    }
  }
}
</script>

<style>
/* Import global styles - Add this import in your main.js or main.ts instead */
/* @import './assets/global-styles.css'; */

/* App-specific styles that can't be moved to global */
#app {
  position: relative;
  /* `.dark-mode` toggles here, not on <body> — global-styles.css's `body {
     color: var(--text-primary) }` resolves against :root's (light) value
     since body is an ANCESTOR of #app and never sees the .dark-mode class,
     then that already-resolved light colour is what plain CSS inheritance
     hands down to every descendant. Most components never notice, because
     they redeclare `color: var(--text-primary)` themselves — which
     re-resolves the variable against the nearer #app.dark-mode scope and
     picks up the dark value correctly. But anything that relies on plain
     inheritance instead of setting its own `color` (e.g. MatchDetails.vue's
     .signup-list-title) stays stuck showing light-mode text on a dark
     background. Restating the same declaration here breaks the inherited
     chain at the one point that actually sees the theme class, so every
     un-styled descendant inherits the *correct* value from here instead. */
  color: var(--text-primary);
}

/* Main Content */
.app-container {
  background-color: var(--bg-secondary);
}

.main-content {
  margin-top: var(--navbar-height);
  min-height: calc(100vh - var(--navbar-height));
}

/* Transitions */
.app-container-enter-active,
.app-container-leave-active {
  transition: all var(--transition-smooth);
}

.app-container-enter-from {
  opacity: 0;
  transform: translateY(20px);
}

.app-container-leave-to {
  opacity: 0;
  transform: translateY(-20px);
}

@media (max-width: 768px) {
  .main-content.no-top-bar-on-mobile {
    margin-top: 0;
    min-height: 100vh;
    padding-top: env(safe-area-inset-top, 0px);
  }

  /* Leaves room for the fixed bottom tab bar so the last bit of page
     content (e.g. a "Danger zone" card) isn't hidden underneath it. */
  .main-content {
    padding-bottom: calc(4.5rem + env(safe-area-inset-bottom, 0px));
  }

  /* The chat page has no tab bar: its composer takes the bottom edge. */
  .main-content.is-chat,
  .main-content.no-top-bar-on-mobile.is-chat {
    padding-bottom: 0;
    min-height: 0;
  }
}
</style>
