<template>
  <main class="page welcome-v2">
    <section class="state">
      <h1>{{ $t('welcome.title') }}</h1>
      <p>{{ $t('welcome.lead') }}</p>
      <p v-if="inviteExpired" class="welcome-notice" role="status">{{ $t('welcome.inviteExpired') }}</p>
      <div class="actions welcome-actions">
        <button class="btn" type="button" @click="openGroupDialog('create')">{{ $t('welcome.create') }}</button>
        <button class="btn btn-ghost" type="button" @click="openGroupDialog('join')">{{ $t('welcome.join') }}</button>
      </div>
    </section>
    <GroupDialogV2 v-if="groupDialog" :mode="groupDialog.mode" :invite="groupDialog.invite" @close="openGroupDialog('')" />
  </main>
</template>

<script>
import GroupDialogV2 from './GroupDialogV2.vue';
import { loadMyGroups } from '@/services/activeGroup';
import { groupDialogOf, withGroupDialog } from '@/services/v2Groups';

// A signed-in player in no group: they just signed up with an invitation
// that stopped working (?invite=expired), left their last group, or were
// removed from it. The group pages send them here (router GROUP_PAGES); from
// here they create a group or join one, in a pop-up (GroupDialogV2, opened
// through the URL). A player who does have a group by now (joined in another
// tab) goes home.
export default {
  name: 'WelcomeV2',
  components: { GroupDialogV2 },
  inject: {
    v2Context: { default: () => ({}) },
  },
  computed: {
    inviteExpired() {
      return this.$route.query.invite === 'expired';
    },
    groupDialog() {
      return groupDialogOf(this.$route.query);
    },
  },
  async created() {
    // No group, so no group or season to pick in the top bar.
    this.v2Context.hide = true;
    try {
      const groups = await loadMyGroups({ force: true });
      if (groups.length > 0) this.$router.replace('/');
    } catch {
      // Stay: both ways out still work.
    }
  },
  beforeUnmount() {
    this.v2Context.hide = false;
  },
  methods: {
    openGroupDialog(mode) {
      this.$router.replace({ query: withGroupDialog(this.$route.query, mode) });
    },
  },
};
</script>

<style scoped>
.welcome-notice {
  color: var(--v2-text);
  border-left: 3px solid var(--v2-accent);
  padding-left: 12px;
}

.welcome-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.welcome-actions .btn {
  flex: 1 1 200px;
  max-width: 320px;
}
</style>
