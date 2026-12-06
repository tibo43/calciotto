<template>
  <main class="page join-group-v2">
    <form class="narrow-form" novalidate @submit.prevent="join">
      <p class="lead">{{ $t('join.lead') }}</p>
      <div class="field">
        <label class="label" for="join-code">{{ $t('join.code') }}</label>
        <input id="join-code" v-model="code" class="code-input" type="text" placeholder="AB2N7TQR"
          autocapitalize="characters" autocomplete="off" spellcheck="false" aria-describedby="join-code-hint"
          :aria-invalid="String(Boolean(error))">
        <p id="join-code-hint" class="hint">{{ fromLink ? $t('auth.signup.hintFromLink') : $t('auth.signup.hintAskAdmin') }}</p>
        <p v-if="error" class="field-error" role="alert">{{ showText(error) }}</p>
      </div>
      <div class="actions">
        <button class="btn" type="submit" :disabled="joining">{{ joining ? $t('join.joining') : $t('join.submit') }}</button>
      </div>
    </form>
  </main>
</template>

<script>
import { joinGroup } from '@/services/api';
import { apiErrorMessage } from '@/services/apiError';
import { messageKey, showText } from '@/i18n';
import { clearMyGroupsCache, loadMyGroups, setActiveGroupId } from '@/services/activeGroup';

// Joining a group with its invite code, for a signed-in player (POST
// /groups/join). An invite link opened while signed in (/signup?invite=CODE)
// lands here with the code filled in. On success, or when the player is
// already in that group, the group becomes the active one and the app
// reloads into it: every page reads the active group once.
export default {
  name: 'JoinGroupV2',
  inject: {
    v2Context: { default: () => ({}) },
  },
  data() {
    const invite = typeof this.$route.query.invite === 'string' ? this.$route.query.invite : '';
    return { linkCode: invite, code: invite, error: '', joining: false };
  },
  computed: {
    fromLink() {
      return Boolean(this.linkCode) && this.code === this.linkCode;
    },
  },
  watch: {
    // The title follows a language switch while the page is open.
    '$i18n.locale': {
      handler() {
        this.v2Context.pageTitle = this.$t('join.title');
      },
      immediate: true,
    },
  },
  async created() {
    this.v2Context.hide = true;
    this.v2Context.backTo = '/profile';
    // In no group, back is the welcome page.
    const groups = await loadMyGroups().catch(() => null);
    if (groups && groups.length === 0) this.v2Context.backTo = '/welcome';
  },
  beforeUnmount() {
    this.v2Context.hide = false;
    this.v2Context.pageTitle = '';
    this.v2Context.backTo = '';
  },
  methods: {
    showText,
    async join() {
      if (this.joining) return;
      if (!this.code.trim()) {
        this.error = messageKey('apiError.invite_code_required');
        return;
      }
      this.error = '';
      this.joining = true;
      try {
        const { group } = await joinGroup(this.code);
        setActiveGroupId(group.id);
        clearMyGroupsCache();
        window.location.assign('/');
      } catch (error) {
        this.error = apiErrorMessage(error, messageKey('join.failed'));
        this.joining = false;
      }
    },
  },
};
</script>

<style scoped>
.narrow-form {
  max-width: 420px;
}

.lead {
  color: var(--v2-text-muted);
  margin: 0 0 20px;
}

.code-input {
  font-family: var(--v2-font-label);
  letter-spacing: 0.12em;
  text-transform: uppercase;
}

.code-input::placeholder {
  letter-spacing: 0.12em;
}
</style>
