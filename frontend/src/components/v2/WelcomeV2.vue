<template>
  <main class="page welcome-v2">
    <section class="state">
      <h1>{{ $t('welcome.title') }}</h1>
      <p>{{ $t('welcome.lead') }}</p>
      <p v-if="inviteExpired" class="welcome-notice" role="status">{{ $t('welcome.inviteExpired') }}</p>
      <div class="actions welcome-actions">
        <router-link class="btn" to="/groups/new">{{ $t('welcome.create') }}</router-link>
        <router-link class="btn btn-ghost" to="/join">{{ $t('welcome.join') }}</router-link>
      </div>
    </section>
  </main>
</template>

<script>
import { loadMyGroups } from '@/services/activeGroup';

// A signed-in player in no group: they just signed up with an invitation
// that stopped working (?invite=expired), left their last group, or were
// removed from it. The group pages send them here (router GROUP_PAGES); from
// here they create a group or join one. A player who does have a group by now
// (joined in another tab) goes home.
export default {
  name: 'WelcomeV2',
  inject: {
    v2Context: { default: () => ({}) },
  },
  computed: {
    inviteExpired() {
      return this.$route.query.invite === 'expired';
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
