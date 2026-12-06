<template>
  <div class="join-group-form">
    <form novalidate @submit.prevent="join">
      <p class="lead">{{ $t('join.lead') }}</p>
      <div class="field">
        <label class="label" for="join-code">{{ $t('join.code') }}</label>
        <input id="join-code" v-model="code" class="code-input" type="text" placeholder="AB2N7TQR"
          autocapitalize="characters" autocomplete="off" spellcheck="false" aria-describedby="join-code-hint"
          :aria-invalid="String(Boolean(error))">
        <p id="join-code-hint" class="hint">{{ fromLink ? $t('auth.signup.hintFromLink') : $t('auth.signup.hintAskAdmin') }}</p>
        <p v-if="error" class="field-error" role="alert">{{ showText(error) }}</p>
      </div>
      <button class="btn btn-block" type="submit" :disabled="joining">{{ joining ? $t('join.joining') : $t('join.submit') }}</button>
    </form>
  </div>
</template>

<script>
import { joinGroup } from '@/services/api';
import { apiErrorMessage } from '@/services/apiError';
import { messageKey, showText } from '@/i18n';
import { clearMyGroupsCache, setActiveGroupId } from '@/services/activeGroup';

// Joining a group with its invite code, for a signed-in player (POST
// /groups/join), in GroupDialogV2's pop-up. An invite link opened while
// signed in (/signup?invite=CODE) opens it with the code filled in. On
// success, or when the player is already in that group, the group becomes
// the active one and the app reloads into it: every page reads the active
// group once.
export default {
  name: 'JoinGroupForm',
  props: {
    invite: { type: String, default: '' },
  },
  data() {
    return { linkCode: this.invite, code: this.invite, error: '', joining: false };
  },
  computed: {
    fromLink() {
      return Boolean(this.linkCode) && this.code === this.linkCode;
    },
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
