<template>
  <main class="page">
    <section v-if="loading" class="state">
      <div class="skel md"></div>
      <div class="skel lg"></div>
    </section>
    <section v-else-if="failed" class="state">
      <p class="label">{{ $t('common.error') }}</p>
      <h1>{{ $t('profile.loadError') }}</h1>
      <p>{{ $t('common.checkConnection') }}</p>
      <button class="btn" type="button" @click="load">{{ $t('common.tryAgain') }}</button>
    </section>

    <template v-else-if="page === 'home' || page === 'group'">
      <section v-if="page === 'home'" class="ident">
        <div class="avatar" aria-hidden="true">{{ initials }}</div>
        <div class="ident-name">
          <p class="label">{{ $t('profile.account') }}</p>
          <h1>{{ displayName(record.Name) }}</h1>
        </div>
        <GearLink class="group-gear ident-gear" to="/profile/account" :label="$t('profile.manageAccount')" />
      </section>
      <section v-if="page === 'group' && (currentGroup?.description || currentGroup?.website_url)" class="sec">
        <div class="sec-head"><h2>{{ $t('profile.aboutGroup') }}</h2></div>
        <p v-if="currentGroup.description" class="group-description">{{ currentGroup.description }}</p>
        <a v-if="currentGroup.website_url" class="group-website" :href="currentGroup.website_url"
          target="_blank" rel="noopener noreferrer">
          <span>{{ currentGroup.website_label || $t('profile.openGroupLink') }}</span>
          <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor"
            stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M4 12l8-8M6 4h6v6" />
          </svg>
        </a>
      </section>
      <section class="sec">
        <div class="sec-head"><h2>{{ $t('profile.record') }}</h2></div>
        <div class="season-field">
          <label class="sr-only" for="profile-season">{{ $t('context.season') }}</label>
          <select id="profile-season" :aria-label="$t('context.season')" :value="season" @change="onSeason">
            <option value="">{{ $t('profile.allSeasons') }}</option>
            <option v-for="item in seasonOptions" :key="item" :value="item">{{ item }}</option>
          </select>
        </div>
        <p class="scope">{{ scopeText }}</p>
        <div class="stats">
          <div v-for="stat in stats" :key="stat.label" class="stat">
            <div class="n">{{ stat.value }}</div>
            <p class="label l">{{ stat.label }}</p>
          </div>
        </div>
      </section>
      <EloCurveV2 v-if="page === 'group' && groupHas('elo-curve')" :group-id="groupId" />
      <section v-if="page === 'home'" class="sec">
        <div class="sec-head"><h2>{{ $t('profile.groups') }}</h2></div>
        <p v-if="rows.length === 0" class="scope">{{ $t('profile.noGroup') }}</p>
        <div v-for="row in rows" :key="row.GroupID" class="group-row">
          <button class="fav-star" :class="{ 'is-off': !isFavorite(row) }" type="button"
            :aria-label="isFavorite(row) ? $t('profile.favouriteGroup') : $t('profile.setFavourite')"
            @click="favourite(row)">
            <svg v-if="isFavorite(row)" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1.6"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>
            <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>
          </button>
          <router-link class="grow" :to="`/profile/groups/${row.GroupID}`">
            <h3>{{ row.GroupName }}
              <span v-if="isFavorite(row)" class="tag tag-acc">{{ $t('profile.favourite') }}</span>
              <span class="tag">{{ roleOf(row) === 'admin' ? $t('common.admin') : $t('common.member') }}</span>
            </h3>
            <p class="meta">{{ $t('profile.groupMeta', { matches: $t('profile.groupMatches', row.Played || 0), points: $t('profile.groupPoints', row.Points || 0) }) }}</p>
          </router-link>
          <GearLink v-if="roleOf(row) === 'admin'" class="group-gear" :to="`/profile/groups/${row.GroupID}/settings`" :label="$t('profile.groupSettings')" />
          <router-link class="chev-link" :to="`/profile/groups/${row.GroupID}`" aria-hidden="true" tabindex="-1">
            <svg class="chev" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.6"><path d="M4 2l4 4-4 4"/></svg>
          </router-link>
        </div>
        <div class="group-actions">
          <button class="btn btn-ghost" type="button" @click="openGroupDialog('create')">{{ $t('profile.createGroup') }}</button>
          <button class="btn btn-ghost" type="button" @click="openGroupDialog('join')">{{ $t('profile.joinGroup') }}</button>
        </div>
      </section>
      <section v-if="page === 'home'" class="sec">
        <div class="sec-head"><h2>{{ $t('profile.settings.title') }}</h2></div>
        <router-link v-if="hasPush" class="pref-row" to="/profile/notifications">
          <div>
            <div class="who">{{ $t('profile.settings.notifications') }}</div>
            <div class="note">{{ pushOn ? $t('profile.settings.pushOn') : $t('profile.settings.pushOff') }}</div>
          </div>
          <span class="switch" :class="{ 'is-on': pushOn }" aria-hidden="true"><span class="track"></span></span>
        </router-link>
        <!-- Hidden feature pwa-install, like today's install card: shown only
             where the browser can install the app (see pwaInstall.js). -->
        <div v-if="installOffered" class="pref-row">
          <div>
            <div class="who">{{ $t('profile.settings.install') }}</div>
            <div v-if="installState === 'prompt'" class="note">{{ $t('profile.settings.installPrompt') }}</div>
            <div v-else class="note">{{ $t('profile.settings.installIos') }}</div>
          </div>
          <button v-if="installState === 'prompt'" class="btn btn-ghost" type="button" @click="install">{{ $t('profile.settings.installButton') }}</button>
        </div>
        <button class="pref-row guide-action" type="button" @click="openGuide">
          <span class="who">{{ $t('profile.settings.replayGuide') }}</span>
          <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor"
            stroke-width="1.6" aria-hidden="true"><path d="m6 3 5 5-5 5" /></svg>
        </button>
      </section>
      <div v-if="page === 'home'" class="logout-row">
        <button class="btn btn-ghost btn-block" type="button" @click="logout">{{ $t('profile.logout') }}</button>
      </div>
    </template>

    <template v-else-if="page === 'notifications'">
      <section class="sec">
        <div class="pref-row">
          <div>
            <div class="who">{{ $t('profile.notifications.device') }}</div>
            <div class="note">{{ pushNote }}</div>
          </div>
          <button class="switch" :class="{ 'is-on': pushOn }" type="button" role="switch" :disabled="!canTogglePush" :aria-checked="pushOn.toString()" :aria-label="$t('profile.notifications.device')" @click="togglePush"><span class="track"></span></button>
        </div>
        <p v-if="pushError" class="scope">{{ showText(pushError) }}</p>
        <template v-if="canTestPush">
          <button class="btn btn-ghost btn-block" type="button" :disabled="testingPush" @click="testPush">{{ $t('profile.notifications.test') }}</button>
          <p class="scope">{{ $t('profile.notifications.testHint') }}</p>
        </template>
      </section>
      <section class="sec">
        <div class="sec-head"><h2>{{ $t('profile.notifications.types') }}</h2></div>
        <section v-for="group in preferenceGroups" :key="group.label" class="pref-group" :class="{ 'is-locked': !pushOn }">
          <p class="label">{{ group.label }}</p>
          <div v-for="item in group.items" :key="item.key" class="pref-row">
            <div class="who">{{ item.label }}</div>
            <button class="switch" :class="{ 'is-on': prefOn(item.key) }" type="button" role="switch" :disabled="!pushOn" :aria-checked="prefOn(item.key).toString()" :aria-label="item.label" @click="togglePref(item.key)"><span class="track"></span></button>
          </div>
        </section>
      </section>
    </template>

    <template v-else-if="page === 'account'">
      <section class="sec">
        <div class="sec-head"><h2>{{ $t('profile.appearance.title') }}</h2></div>
        <div class="pref-row">
          <div>
            <div class="who">{{ $t('profile.appearance.dark') }}</div>
            <div class="note">{{ $t('profile.appearance.darkNote') }}</div>
          </div>
          <button class="switch" :class="{ 'is-on': dark }" type="button" role="switch" :aria-checked="dark.toString()" :aria-label="$t('profile.appearance.dark')" @click="toggleTheme"><span class="track"></span></button>
        </div>
        <LanguageSelectorV2 />
      </section>
      <section class="sec">
        <div class="sec-head"><h2>{{ $t('profile.identity.title') }}</h2></div>
        <div class="field">
          <label class="label" for="account-name">{{ $t('profile.identity.name') }}</label>
          <input id="account-name" v-model="nameInput" type="text" autocomplete="name">
        </div>
        <p><button class="btn" type="button" :disabled="savingName || !nameInput.trim()" @click="saveName">{{ savingName ? $t('common.saving') : $t('profile.identity.save') }}</button></p>
        <p v-if="nameError" class="scope">{{ showText(nameError) }}</p>
      </section>
      <!-- Preferred positions: each tap saves the whole set at once (toast),
           and a refused save puts the buttons back as they were. -->
      <section class="sec account-positions">
        <div class="sec-head"><h2>{{ $t('profile.positions.title') }}</h2></div>
        <p class="label">{{ $t('profile.positions.label') }}</p>
        <div class="pos-picks" role="group" :aria-label="$t('profile.positions.label')">
          <button v-for="position in positionOptions" :key="position" class="pos-pick" :class="{ 'is-on': positions.includes(position) }"
            type="button" :aria-pressed="positions.includes(position).toString()" :disabled="!positionsReady" @click="togglePosition(position)">
            <span v-if="positions.includes(position)" class="tick" aria-hidden="true">✓</span>{{ $t(`positions.${position}`) }}
          </button>
        </div>
        <p class="scope pos-help">{{ $t('profile.positions.help') }}</p>
        <p v-if="positionsLoadFailed" class="scope">{{ $t('profile.positions.loadError') }}</p>
      </section>
      <section class="sec">
        <div class="sec-head"><h2>{{ $t('profile.email.title') }}</h2></div>
        <div class="field account-email">
          <p id="account-email-label" class="label">{{ $t('profile.email.title') }}</p>
          <p class="account-email-value" aria-labelledby="account-email-label">{{ email }}</p>
          <p class="note">{{ $t('profile.email.unavailable') }}</p>
        </div>
      </section>
      <section class="sec">
        <div class="sec-head"><h2>{{ $t('profile.password.title') }}</h2></div>
        <p class="scope">{{ $t('profile.password.note') }}</p>
        <p v-if="hasPasskeys" class="scope">{{ $t('profile.password.passkeysNote') }}</p>
        <p><button class="btn btn-ghost" type="button" :disabled="sendingReset || !email" @click="sendReset">{{ sendingReset ? $t('common.sending') : $t('profile.password.send') }}</button></p>
        <p v-if="resetNote" class="scope">{{ showText(resetNote) }}</p>
      </section>
      <PasskeysV2 v-if="hasPasskeys" @confirming="onChildConfirming" />
      <section class="danger">
        <p class="label">{{ $t('profile.delete.zone') }}</p>
        <h2 class="h2">{{ $t('profile.delete.title') }}</h2>
        <p>{{ $t('profile.delete.text') }}</p>
        <span class="withdraw-wrap"><button class="btn btn-danger" type="button" aria-haspopup="dialog" @click="openDelete">{{ $t('profile.delete.title') }}</button></span>
      </section>
      <DialogV2 v-if="deleting" class="delete-dialog" :title="$t('profile.delete.confirmTitle')" danger @close="closeDelete">
        <form novalidate @submit.prevent="confirmDelete">
          <p class="ref">{{ $t('profile.delete.confirmText') }}</p>
          <div class="field">
            <label class="label" for="delete-password">{{ $t('profile.delete.password') }}</label>
            <input id="delete-password" v-model="deletePassword" type="password" autocomplete="current-password">
          </div>
          <p v-if="deleteError" class="field-error" role="alert">{{ showText(deleteError) }}</p>
          <div class="dialog-actions">
            <button class="btn btn-ghost" type="button" @click="closeDelete">{{ $t('common.cancel') }}</button>
            <button class="btn btn-danger" type="submit">{{ $t('profile.delete.title') }}</button>
          </div>
        </form>
      </DialogV2>
    </template>

    <template v-else-if="page === 'settings'">
      <GroupDetailsForm v-if="isAdmin" :key="groupId" :group="currentGroup" @saved="applyGroupDetails" />
      <GroupLocationForm v-if="isAdmin" :key="`location-${groupId}`" :group="currentGroup" @saved="applyGroupDetails" />
      <section class="sec">
        <div class="sec-head"><h2>{{ $t('profile.teams.title') }}</h2></div>
        <p class="scope">{{ $t('profile.teams.note') }}</p>
        <div v-for="team in teams" :key="team.id" class="team-edit">
          <input v-model="team.name" type="text" :aria-label="$t('profile.teams.nameAria', { name: team.name })">
          <button class="btn" type="button" @click="saveTeam(team)">{{ $t('common.save') }}</button>
        </div>
        <p v-if="teamNote" class="scope">{{ showText(teamNote) }}</p>
      </section>
      <InvitationV2 :group-id="groupId" :code="inviteCode" :share-text="inviteShareText"
        @updated="applyInvitation" @confirming="onChildConfirming" />
      <section class="sec">
        <div class="sec-head"><h2>{{ $t('profile.members.title') }}</h2></div>
        <p class="scope">{{ $t('profile.members.note') }}</p>
        <div v-for="member in members" :key="member.id" class="member-row">
          <div>
            <div class="nm" :class="{ 'is-self': member.id === playerId }">
              {{ displayName(member.name) }}
              <span v-if="member.role === 'admin'" class="tag">{{ $t('common.admin') }}</span>
              <span v-if="member.id === playerId" class="tag">{{ $t('match.you') }}</span>
            </div>
          </div>
          <div v-if="member.id !== playerId" class="member-actions withdraw-wrap">
            <button v-if="member.role === 'admin'" class="btn btn-ghost" type="button" :aria-expanded="(demoting === member.id).toString()" @click="askDemote(member)">{{ $t('profile.members.removeAdmin') }}</button>
            <button v-else-if="member.has_account" class="btn btn-ghost" type="button" @click="promote(member)">{{ $t('profile.members.makeAdmin') }}</button>
            <button class="btn btn-ghost btn-remove" type="button" :aria-expanded="(removing === member.id).toString()" @click="askRemove(member)">{{ $t('common.remove') }}</button>
            <div v-if="removing === member.id" class="confirm-pop" role="dialog">
              <h3>{{ $t('profile.members.removeTitle') }}</h3>
              <p class="ref">{{ $t('profile.members.removeText', { name: displayName(member.name) }) }}</p>
              <div class="confirm-actions actions">
                <button class="btn btn-ghost" type="button" @click="removing = ''">{{ $t('common.cancel') }}</button>
                <button class="btn btn-danger" type="button" @click="confirmRemove(member)">{{ $t('common.remove') }}</button>
              </div>
            </div>
            <div v-if="demoting === member.id" class="confirm-pop" role="dialog">
              <h3>{{ $t('profile.members.demoteTitle') }}</h3>
              <p class="ref">{{ $t('profile.members.demoteText', { name: displayName(member.name) }) }}</p>
              <div class="confirm-actions actions">
                <button class="btn btn-ghost" type="button" @click="demoting = ''">{{ $t('common.cancel') }}</button>
                <button class="btn btn-danger" type="button" @click="confirmDemote(member)">{{ $t('profile.members.removeAdmin') }}</button>
              </div>
            </div>
          </div>
        </div>
        <p v-if="roleError" class="scope">{{ showText(roleError) }}</p>
      </section>
      <div v-if="removing" class="confirm-scrim" @click="removing = ''"></div>
      <div v-if="removing" class="confirm-sheet" role="dialog">
        <h3>{{ $t('profile.members.removeTitle') }}</h3>
        <p class="ref">{{ $t('profile.members.removeText', { name: displayName(removeMemberRow.name) }) }}</p>
        <div class="confirm-actions">
          <button class="btn btn-danger" type="button" @click="confirmRemove(removeMemberRow)">{{ $t('common.remove') }}</button>
          <button class="btn btn-ghost" type="button" @click="removing = ''">{{ $t('common.cancel') }}</button>
        </div>
      </div>
      <div v-if="demoting" class="confirm-scrim" @click="demoting = ''"></div>
      <div v-if="demoting" class="confirm-sheet" role="dialog">
        <h3>{{ $t('profile.members.demoteTitle') }}</h3>
        <p class="ref">{{ $t('profile.members.demoteText', { name: displayName(demoteName) }) }}</p>
        <div class="confirm-actions">
          <button class="btn btn-danger" type="button" @click="confirmDemote(demoteMember)">{{ $t('profile.members.removeAdmin') }}</button>
          <button class="btn btn-ghost" type="button" @click="demoting = ''">{{ $t('common.cancel') }}</button>
        </div>
      </div>
    </template>
    <GroupDialogV2 v-if="groupDialog" :mode="groupDialog.mode" :invite="groupDialog.invite" @close="openGroupDialog('')" />
    <AppToast ref="toast" />
  </main>
</template>

<script>
import PasskeysV2 from './PasskeysV2.vue';
import DialogV2 from './DialogV2.vue';
import GroupDialogV2 from './GroupDialogV2.vue';
import { groupDialogOf, withGroupDialog } from '@/services/v2Groups';
import { hasPasskeyAccess } from '@/services/passkeyAccess';
import {
  getPlayerProfile, getMyGroups, getSeasons, setFavoriteGroup, updateMyName,
  deleteMyAccount, clearToken, getToken, getTeamsByGroup, updateTeam, getInviteCode,
  getGroupMembers, updateMemberRole, removeMember, getNotificationPreferences, updateNotificationPreferences,
  forgotPassword, getMyFeatures, getMyPositions, updateMyPositions,
} from '@/services/api';
import { POSITIONS, normalizePositions } from '@/services/v2Positions';
import { apiErrorMessage } from '@/services/apiError';
import { actionErrorMessage } from '@/services/v2Match';
import AppToast from '@/components/AppToast.vue';
import { getPushState, enablePush, disablePush, checkPushOnLoad, sendTestToThisDevice, PUSH_STATE, PUSH_FEATURE, PUSH_TEST_FEATURE } from '@/services/pushNotifications';
import { getInstallTracker, INSTALL_STATE, PWA_INSTALL_FEATURE } from '@/services/pwaInstall';
import { buildGroupInviteShareText } from '@/services/shareMessages';
import InvitationV2 from './InvitationV2.vue';
import EloCurveV2 from './EloCurveV2.vue';
import GroupDetailsForm from './GroupDetailsForm.vue';
import GroupLocationForm from './GroupLocationForm.vue';
import GearLink from './GearLink.vue';
import LanguageSelectorV2 from './LanguageSelectorV2.vue';
import { MOTM_ANNOUNCED_KEY } from '@/services/notificationLabels';
import { formatDecimal } from '@/services/intl';
import { messageKey, showText } from '@/i18n';

const PREFERENCE_GROUPS = [
  { id: 'match', items: [
    { key: 'registration_open', labelKey: 'profile.notifications.registrationOpen' },
    { key: 'team_assigned', labelKey: 'profile.notifications.teamAssigned' },
    { key: 'result_recorded', labelKey: 'profile.notifications.resultRecorded' },
    { key: 'motm_announced', labelKey: MOTM_ANNOUNCED_KEY },
  ] },
  { id: 'predictions', items: [
    { key: 'predictions_open', labelKey: 'profile.notifications.predictionsOpen' },
    { key: 'predictions_settled', labelKey: 'profile.notifications.predictionsSettled' },
  ] },
  { id: 'reminder', items: [
    { key: 'kickoff_reminder', labelKey: 'profile.notifications.kickoffReminder' },
  ] },
  { id: 'admin', admin: true, items: [
    { key: 'member_joined', labelKey: 'profile.notifications.memberJoined' },
  ] },
  // Only listed to a player with the (hidden) chat feature.
  { id: 'chat', feature: 'chat', items: [
    { key: 'chat_message', labelKey: 'profile.notifications.chatMessage' },
    { key: 'chat_mention', labelKey: 'profile.notifications.chatMention' },
    { key: 'chat_reaction', labelKey: 'profile.notifications.chatReaction' },
  ] },
];

function playerIdFromToken() {
  const token = getToken();
  if (!token) return '';
  try {
    const payload = token.split('.')[1];
    const decoded = JSON.parse(atob(payload.replace(/-/g, '+').replace(/_/g, '/')));
    return decoded.player_id || '';
  } catch {
    return '';
  }
}

export default {
  name: 'ProfileV2',
  components: { AppToast, DialogV2, EloCurveV2, GearLink, GroupDetailsForm, GroupDialogV2, GroupLocationForm, InvitationV2, LanguageSelectorV2, PasskeysV2 },
  inject: {
    v2Context: { default: () => ({}) },
    openGuide: { default: () => {} },
  },
  data() {
    return {
      loading: true,
      failed: false,
      overall: {},
      perGroup: [],
      seasons: [],
      season: '',
      groups: [],
      playerId: '',
      pushState: PUSH_STATE.OFF,
      preferences: {},
      nameInput: '',
      savingName: false,
      nameError: '',
      positionOptions: POSITIONS,
      positions: [],
      savedPositions: [],
      positionsReady: false,
      positionsLoadFailed: false,
      positionsSeq: 0,
      email: '',
      resetNote: '',
      sendingReset: false,
      deleting: false,
      deletePassword: '',
      deleteError: '',
      teams: [],
      inviteCode: '',
      members: [],
      teamNote: '',
      demoting: '',
      removing: '',
      childConfirming: false,
      roleError: '',
      pushError: '',
      testingPush: false,
      // Hidden features (GET /players/me/features): notifications and the
      // install row only show for players they were enabled for, as on
      // today's profile.
      features: [],
      installState: INSTALL_STATE.UNAVAILABLE,
    };
  },
  computed: {
    // The create/join pop-up, opened through the URL (?group=...).
    groupDialog() {
      return groupDialogOf(this.$route.query);
    },
    // The admin notifications are only listed to someone who is an admin of
    // at least one group, the chat ones to someone with the chat feature.
    preferenceGroups() {
      const admin = this.groups.some((group) => group.role === 'admin');
      return PREFERENCE_GROUPS
        .filter((group) => (admin || !group.admin) && (!group.feature || this.features.includes(group.feature)))
        .map((group) => ({
          ...group,
          label: this.$t(`profile.notifications.groups.${group.id}`),
          items: group.items.map((item) => ({ key: item.key, label: this.$t(item.labelKey) })),
        }));
    },
    page() {
      const name = this.$route.name;
      if (name === 'ProfileGroup') return 'group';
      if (name === 'ProfileGroupSettings') return 'settings';
      if (name === 'ProfileNotifications') return 'notifications';
      if (name === 'ProfileAccount') return 'account';
      return 'home';
    },
    groupId() {
      return this.$route.params.id || '';
    },
    currentGroup() {
      return this.groups.find((group) => group.id === this.groupId);
    },
    inviteShareText() {
      if (!this.inviteCode) return '';
      const inviteUrl = `${window.location.origin}/signup?invite=${this.inviteCode}`;
      return buildGroupInviteShareText({ inviteUrl, groupInviteCode: this.inviteCode });
    },
    record() {
      if (this.page === 'group') {
        return this.perGroup.find((row) => row.GroupID === this.groupId) || {};
      }
      return this.overall || {};
    },
    rows() {
      return this.perGroup;
    },
    seasonOptions() {
      return [...this.seasons].reverse();
    },
    scopeText() {
      if (this.page === 'group') return this.record.GroupName || this.$t('profile.thisGroup');
      if (this.rows.length === 1) return this.rows[0].GroupName;
      return this.$t('profile.groupsCombined', this.rows.length);
    },
    isAdmin() {
      return this.currentGroup?.role === 'admin';
    },
    initials() {
      return String(this.record.Name || '')
        .split(' ').filter(Boolean).slice(0, 2).map((part) => part.charAt(0).toUpperCase()).join('') || '?';
    },
    stats() {
      const row = this.record;
      return [
        { label: this.$t('profile.stats.wins'), value: row.Won || 0 },
        { label: this.$t('profile.stats.draws'), value: row.Drawn || 0 },
        { label: this.$t('profile.stats.losses'), value: row.Lost || 0 },
        { label: this.$t('profile.stats.points'), value: row.Points || 0 },
        { label: this.$t('profile.stats.goals'), value: row.GoalsFor || 0 },
        { label: this.$t('profile.stats.ownGoals'), value: row.OwnGoals || 0 },
        { label: this.$t('glossary.mvp'), value: row.MotmAwards || 0 },
        { label: this.$t('profile.stats.predictionPoints'), value: this.predictionLabel(row.PredictionPoints) },
      ];
    },
    dark() {
      return Boolean(this.$root.isDarkMode);
    },
    pushOn() {
      return this.pushState === PUSH_STATE.ON;
    },
    // Only on or off can be switched: turning on needs the installed app
    // (getPushState says needs-install in a tab), a blocked permission only
    // changes in the settings, and an unsupported browser has nothing to do.
    canTogglePush() {
      return this.pushState === PUSH_STATE.ON || this.pushState === PUSH_STATE.OFF;
    },
    pushNote() {
      if (this.pushState === PUSH_STATE.NEEDS_INSTALL) return this.$t('profile.notifications.needsInstall');
      if (this.pushState === PUSH_STATE.DENIED) return this.$t('profile.notifications.denied');
      if (this.pushState === PUSH_STATE.UNSUPPORTED) return this.$t('profile.notifications.unsupported');
      return this.$t('profile.notifications.choose');
    },
    demoteMember() {
      return this.members.find((member) => member.id === this.demoting) || {};
    },
    demoteName() {
      return this.demoteMember.name || '';
    },
    removeMemberRow() {
      return this.members.find((member) => member.id === this.removing) || {};
    },
    // A diagnostic for whoever has the hidden push-test feature: a push to
    // this device only, once it is subscribed.
    canTestPush() {
      return this.pushOn && this.features.includes(PUSH_TEST_FEATURE);
    },
    hasPush() {
      return this.features.includes(PUSH_FEATURE);
    },
    hasPasskeys() {
      return hasPasskeyAccess(this.features);
    },
    hasInstall() {
      return this.features.includes(PWA_INSTALL_FEATURE);
    },
    installOffered() {
      return this.hasInstall && (this.installState === INSTALL_STATE.PROMPT || this.installState === INSTALL_STATE.IOS);
    },
  },
  watch: {
    // The page title follows a language switch.
    '$i18n.locale'() {
      this.syncChrome();
    },
    '$route.fullPath'() {
      this.syncChrome();
      if (this.page === 'settings') this.loadSettings();
      if (this.page === 'notifications') this.loadNotifications();
      if (this.page === 'account') this.loadPositions();
    },
    demoting() {
      this.syncConfirming();
    },
    removing() {
      this.syncConfirming();
    },
  },
  created() {
    this.playerId = playerIdFromToken();
    const tracker = getInstallTracker();
    this.installState = tracker.state();
    this.unsubscribeInstall = tracker.subscribe((state) => {
      this.installState = state;
    });
    this.load();
  },
  beforeUnmount() {
    if (this.unsubscribeInstall) this.unsubscribeInstall();
    if (!this.v2Context) return;
    this.v2Context.hide = false;
    this.v2Context.pageTitle = '';
    this.v2Context.backTo = '';
    this.v2Context.pageAction = null;
    this.v2Context.confirming = false;
  },
  methods: {
    // A feature switched on for the group on screen (GET /groups/me).
    groupHas(feature) {
      return Array.isArray(this.currentGroup?.features) && this.currentGroup.features.includes(feature);
    },
    showText,
    onChildConfirming(open) {
      this.childConfirming = open;
      this.syncConfirming();
    },
    syncConfirming() {
      if (this.v2Context) this.v2Context.confirming = Boolean(this.demoting || this.removing || this.childConfirming);
    },
    install() {
      getInstallTracker().prompt();
    },
    displayName(name) {
      return String(name || '').split(' ').filter(Boolean)
        .map((word) => word.charAt(0).toUpperCase() + word.slice(1).toLowerCase())
        .join(' ');
    },
    predictionLabel(points) {
      const rounded = Math.round(Number(points || 0) * 10) / 10;
      const text = formatDecimal(Math.abs(rounded), 1);
      if (rounded > 0) return `+${text}`;
      if (rounded < 0) return `−${text}`;
      return text;
    },
    roleOf(row) {
      const group = this.groups.find((item) => item.id === (row.GroupID || row.id));
      return group ? group.role : 'member';
    },
    isFavorite(row) {
      const group = this.groups.find((item) => item.id === row.GroupID);
      return Boolean(group && group.is_favorite);
    },
    syncChrome() {
      if (!this.v2Context) return;
      this.v2Context.hide = true;
      const titles = {
        group: this.record.GroupName || this.$t('profile.group'),
        settings: this.$t('profile.groupSettings'),
        notifications: this.$t('profile.settings.notifications'),
        account: this.$t('profile.account'),
      };
      this.v2Context.pageTitle = titles[this.page] || '';
      this.v2Context.backTo = this.page === 'settings'
        ? `/profile/groups/${this.groupId}`
        : '/profile';
      // The gear to the group's settings, on the title row; admins only.
      this.v2Context.pageAction = this.page === 'group' && this.isAdmin
        ? { to: `/profile/groups/${this.groupId}/settings`, label: this.$t('profile.groupSettings') }
        : null;
    },
    async load() {
      this.loading = true;
      this.failed = false;
      try {
        const [profile, groups, features] = await Promise.all([
          getPlayerProfile(this.season),
          getMyGroups(),
          getMyFeatures().catch(() => []),
        ]);
        this.features = Array.isArray(features) ? features : [];
        this.overall = profile.Overall || {};
        this.perGroup = Array.isArray(profile.PerGroup) ? profile.PerGroup : [];
        this.groups = Array.isArray(groups) ? groups : [];
        this.nameInput = this.overall.Name || '';
        this.email = profile.Email || '';
        if (this.page === 'group') {
          this.seasons = await getSeasons(this.groupId).catch(() => []);
        } else {
          this.seasons = Array.isArray(profile.Seasons) ? profile.Seasons : [];
        }
        // A lost subscription may be being put back (App.vue): wait for it so
        // the switch doesn't read "off" in the meantime.
        await checkPushOnLoad(true);
        this.pushState = await getPushState().catch(() => PUSH_STATE.UNSUPPORTED);
        this.syncChrome();
        if (this.page === 'settings') await this.loadSettings();
        if (this.page === 'notifications') {
          // Reached by URL without the feature: nothing to turn on here.
          if (!this.hasPush) {
            this.$router.replace('/profile');
            return;
          }
          await this.loadNotifications();
        }
        if (this.page === 'account') await this.loadPositions();
      } catch (error) {
        console.error(error);
        this.failed = true;
      } finally {
        this.loading = false;
      }
    },
    async onSeason(event) {
      this.season = event.target.value;
      this.loading = true;
      try {
        const profile = await getPlayerProfile(this.season);
        this.overall = profile.Overall || {};
        this.perGroup = Array.isArray(profile.PerGroup) ? profile.PerGroup : [];
      } catch (error) {
        console.error(error);
        this.failed = true;
      } finally {
        this.loading = false;
      }
    },
    async favourite(row) {
      if (this.isFavorite(row)) return;
      await setFavoriteGroup(row.GroupID);
      this.groups = await getMyGroups();
    },
    toggleTheme() {
      if (this.$root.toggleTheme) this.$root.toggleTheme();
    },
    logout() {
      if (this.$root.logout) this.$root.logout();
    },
    async loadNotifications() {
      const prefs = await getNotificationPreferences().catch(() => ({}));
      this.preferences = prefs.preferences || prefs || {};
      this.pushState = await getPushState().catch(() => PUSH_STATE.UNSUPPORTED);
    },
    prefOn(key) {
      return this.preferences[key] !== false;
    },
    async togglePref(key) {
      if (!this.pushOn) return;
      const next = { ...this.preferences, [key]: !this.prefOn(key) };
      this.preferences = next;
      try {
        const saved = await updateNotificationPreferences(next);
        this.preferences = (saved && saved.preferences) || next;
      } catch (error) {
        console.error(error);
      }
    },
    async togglePush() {
      if (!this.canTogglePush) return;
      this.pushError = '';
      try {
        this.pushState = this.pushOn ? await disablePush() : await enablePush();
      } catch (error) {
        console.error(error);
        this.pushError = apiErrorMessage(error, error.message || messageKey('profile.notifications.error'));
      }
    },
    async testPush() {
      this.testingPush = true;
      try {
        const result = await sendTestToThisDevice();
        if (!result) {
          this.$refs.toast?.show(this.$t('profile.notifications.testNoDevice'), 'error');
          return;
        }
        this.$refs.toast?.show(this.$t('profile.notifications.testSent', { service: result.service, status: result.status }), 'success');
      } catch (error) {
        console.error(error);
        const data = error?.response?.data || {};
        const detail = data.status ? ` (${data.service}, HTTP ${data.status})` : '';
        this.$refs.toast?.show(apiErrorMessage(error, this.$t('profile.notifications.error')) + detail, 'error');
      } finally {
        this.testingPush = false;
      }
    },
    async loadPositions() {
      this.positionsLoadFailed = false;
      try {
        const positions = normalizePositions(await getMyPositions());
        this.positions = positions;
        this.savedPositions = positions;
        this.positionsReady = true;
      } catch (error) {
        console.error(error);
        this.positionsReady = false;
        this.positionsLoadFailed = true;
      }
    },
    // Saved at every tap, optimistically: the button changes at once and
    // the whole set is sent. Saves go out one after the other, so the server
    // ends on the latest tap; the server's answer becomes the saved state and
    // a refusal puts back the last saved set with the server's reason. Only
    // the latest tap's answer updates the buttons.
    togglePosition(position) {
      if (!this.positionsReady) return Promise.resolve();
      const picked = new Set(this.positions);
      if (picked.has(position)) picked.delete(position);
      else picked.add(position);
      const next = normalizePositions([...picked]);
      this.positions = next;
      this.positionsSeq += 1;
      const seq = this.positionsSeq;
      const send = async () => {
        try {
          const saved = normalizePositions(await updateMyPositions(next));
          this.savedPositions = saved;
          if (seq !== this.positionsSeq) return;
          this.positions = saved;
          this.$refs.toast?.show(this.$t('profile.positions.saved'), 'success');
        } catch (error) {
          console.error(error);
          if (seq !== this.positionsSeq) return;
          this.positions = this.savedPositions;
          this.$refs.toast?.show(actionErrorMessage(error, this.$t('profile.positions.error')), 'error');
        }
      };
      this.positionsQueue = (this.positionsQueue || Promise.resolve()).then(send);
      return this.positionsQueue;
    },
    async saveName() {
      this.savingName = true;
      this.nameError = '';
      try {
        await updateMyName(this.nameInput.trim());
        await this.load();
      } catch (error) {
        this.nameError = apiErrorMessage(error, messageKey('profile.identity.error'));
      } finally {
        this.savingName = false;
      }
    },
    // Same request as the Forgot password page, with the signed-in player's
    // own address; the backend's generic answer is shown as it comes back.
    async sendReset() {
      if (!this.email || this.sendingReset) return;
      this.resetNote = '';
      this.sendingReset = true;
      try {
        const { message } = await forgotPassword(this.email);
        this.resetNote = message;
      } catch (error) {
        this.resetNote = apiErrorMessage(error, messageKey('profile.password.error'));
      } finally {
        this.sendingReset = false;
      }
    },
    openGroupDialog(mode) {
      this.$router.replace({ query: withGroupDialog(this.$route.query, mode) });
    },
    openDelete() {
      this.deleting = true;
      this.deleteError = '';
    },
    closeDelete() {
      this.deleting = false;
      this.deletePassword = '';
    },
    async confirmDelete() {
      this.deleteError = '';
      try {
        await deleteMyAccount(this.deletePassword);
        clearToken();
        window.location.href = '/login?accountDeleted=success';
      } catch (error) {
        this.deleteError = apiErrorMessage(error, messageKey('profile.delete.error'));
      }
    },
    async loadSettings() {
      const groupId = this.groupId;
      this.applyInvitation(null);
      if (!this.isAdmin) {
        this.$router.replace(`/profile/groups/${groupId}`);
        return;
      }
      const [teams, code, members] = await Promise.all([
        getTeamsByGroup(groupId).catch(() => []),
        getInviteCode(groupId).catch(() => ({ invite_code: '' })),
        getGroupMembers(groupId).catch(() => []),
      ]);
      if (this.page !== 'settings' || this.groupId !== groupId) return;
      this.teams = (Array.isArray(teams) ? teams : []).map((team) => ({
        id: team.id || team.ID,
        name: team.name || team.Name,
      }));
      this.applyInvitation(code);
      this.members = Array.isArray(members) ? members : [];
      this.syncChrome();
    },
    applyInvitation(invitation) {
      this.inviteCode = invitation?.invite_code || invitation?.InviteCode || '';
    },
    applyGroupDetails(updated) {
      this.groups = this.groups.map((group) => group.id === updated.id ? { ...group, ...updated } : group);
    },
    async saveTeam(team) {
      this.teamNote = '';
      try {
        await updateTeam(this.groupId, team.id, team.name.trim());
        this.teamNote = messageKey('common.saved');
      } catch {
        this.teamNote = messageKey('profile.teams.error');
      }
    },
    askDemote(member) {
      this.removing = '';
      this.demoting = member.id;
      this.roleError = '';
    },
    askRemove(member) {
      this.demoting = '';
      this.removing = member.id;
      this.roleError = '';
    },
    // Same as today's roster panel: offered on every row but your own (the
    // backend refuses that one too), behind a confirmation.
    async confirmRemove(member) {
      if (!member || !member.id) return;
      try {
        await removeMember(this.groupId, member.id);
        this.removing = '';
        await this.loadSettings();
      } catch (error) {
        this.removing = '';
        this.roleError = apiErrorMessage(error, messageKey('profile.members.removeError'));
      }
    },
    async confirmDemote(member) {
      if (!member || !member.id) return;
      try {
        await updateMemberRole(this.groupId, member.id, 'member');
        this.demoting = '';
        await this.loadSettings();
      } catch (error) {
        this.roleError = apiErrorMessage(error, messageKey('profile.members.roleError'));
      }
    },
    async promote(member) {
      this.roleError = '';
      try {
        await updateMemberRole(this.groupId, member.id, 'admin');
        await this.loadSettings();
      } catch (error) {
        this.roleError = apiErrorMessage(error, messageKey('profile.members.roleError'));
      }
    },
  },
};
</script>

<style scoped>
.group-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 16px;
}

.group-actions .btn {
  flex: 1 1 160px;
}

.guide-action {
  width: 100%;
  color: inherit;
  text-align: left;
  background: transparent;
  border: 0;
  border-bottom: 1px solid var(--v2-rule);
}

.group-description {
  margin-bottom: 8px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.group-website {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 44px;
  max-width: 100%;
  color: inherit;
  font-weight: 600;
  text-decoration: underline;
  overflow-wrap: anywhere;
}

.group-website svg {
  flex: none;
}
</style>
