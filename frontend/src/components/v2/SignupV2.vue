<template>
  <main class="page is-auth auth-v2 has-toast-room signup-v2">
    <template v-if="sentTo">
      <h1 class="auth-title">{{ $t('auth.signup.sentTitle') }}</h1>
      <p class="auth-lead">
        <i18n-t keypath="auth.signup.sentLead" scope="global">
          <template #email><strong class="sent-email">{{ sentTo }}</strong></template>
        </i18n-t>
      </p>
      <p class="auth-notice" role="status">{{ resent ? $t('auth.signup.resent') : $t('auth.signup.sentHint') }}</p>
      <button class="btn btn-block" type="button" :disabled="isSubmitting" @click="resend">
        {{ isSubmitting ? $t('auth.signup.resending') : $t('auth.signup.resend') }}
      </button>
      <div class="auth-links">
        <button class="link-button" type="button" @click="changeEmail">{{ $t('auth.signup.changeEmail') }}</button>
        <router-link to="/login">{{ $t('auth.signup.login') }}</router-link>
      </div>
    </template>

    <template v-else>
      <h1 class="auth-title">{{ $t('auth.signup.title') }}</h1>
      <p class="auth-lead">{{ $t('auth.signup.lead') }}</p>

      <form novalidate @submit.prevent="submit">
        <div class="field">
          <label class="label" for="name">{{ $t('auth.signup.name') }}</label>
          <input id="name" v-model="name" type="text" required autocomplete="name">
        </div>
        <div class="field">
          <label class="label" for="email">{{ $t('auth.email') }}</label>
          <input id="email" v-model="email" type="email" required autocomplete="email"
            :aria-invalid="String(emailTaken)" :aria-describedby="emailTaken ? 'email-taken' : null" @input="emailTaken = false">
          <p v-if="emailTaken" id="email-taken" class="field-error email-taken" role="alert">
            {{ $t('auth.signup.emailTaken') + ' ' }}<router-link to="/login">{{ $t('auth.signup.emailTakenLogin') }}</router-link>
          </p>
        </div>
        <div class="field">
          <label class="label" for="password">{{ $t('auth.password') }}</label>
          <input id="password" v-model="password" type="password" required autocomplete="new-password"
            aria-describedby="password-hint">
          <p id="password-hint" class="hint">{{ $t('auth.passwordHint', { min: minPasswordLength, max: maxPasswordLength }) }}</p>
        </div>

        <h2 id="signup-group-title" class="label group-section">{{ $t('auth.signup.groupSection') }}</h2>
        <div class="choice" role="radiogroup" aria-labelledby="signup-group-title"
          :aria-describedby="choiceMissing ? 'choice-missing' : null">
          <button v-for="option in options" :key="option.value" type="button" role="radio" class="choice-option"
            :class="{ 'is-on': mode === option.value }" :aria-checked="String(mode === option.value)" @click="choose(option.value)">
            <span class="choice-title">{{ option.title }}</span>
            <span class="choice-note">{{ option.note }}</span>
          </button>
        </div>
        <p v-if="choiceMissing" id="choice-missing" class="field-error choice-missing" role="alert">{{ $t('auth.signup.chooseFirst') }}</p>

        <div v-if="mode === 'join'" class="field">
          <label class="label" for="invite-code">{{ $t('auth.signup.inviteCode') }}</label>
          <input id="invite-code" v-model="inviteCode" class="code-input" type="text" placeholder="AB2N7TQR"
            autocapitalize="characters" autocomplete="off" spellcheck="false" aria-describedby="invite-code-hint">
          <p id="invite-code-hint" class="hint">{{ inviteHint }}</p>
        </div>
        <GroupFieldsV2 v-else-if="mode === 'create'" id-prefix="signup-group" v-model:name="groupName" v-model:first="firstTeam"
          v-model:second="secondTeam" v-model:city="groupCity" :error-field="groupError.field" :error="groupError.error" />

        <button class="btn btn-block" type="submit" :disabled="isSubmitting">{{ isSubmitting ? $t('auth.signup.submitting') : $t('auth.signup.submit') }}</button>
      </form>

      <div class="auth-links">
        <router-link to="/login">{{ $t('auth.signup.login') }}</router-link>
      </div>
    </template>
    <AppToast ref="toast" />
  </main>
</template>

<script>
import AppToast from '@/components/AppToast.vue';
import GroupFieldsV2 from './GroupFieldsV2.vue';
import { signup, setToken } from '@/services/api';
import { hasApiErrorCode } from '@/services/apiError';
import { MIN_PASSWORD_LENGTH, MAX_PASSWORD_LENGTH, authErrorMessage } from '@/services/v2Auth';
import { buildNewGroup, fieldOfGroupError } from '@/services/v2Groups';

// The sign up page: the account first (name, email, password), what every
// sign up page asks for, then "Your group": join one with its invite code (an
// admin's shared link, /signup?invite=CODE, picks that and fills the code in)
// or create one. Neither is picked by default, so nobody creates a duplicate
// of the group they were invited to, or types a code they don't have.
//
// An address that already has an account is said under the email field,
// with a link to the login page.
//
// In production the answer is "check your inbox": the account only exists
// once the emailed link is opened (VerifyEmailV2). Without a mailer (local
// development) it is a session straight away, as before. Failures go to the
// shared toast, except a group field's, which shows under that field.
export default {
  name: 'SignupV2',
  components: { AppToast, GroupFieldsV2 },
  data() {
    const invite = this.$route.query.invite;
    const linkCode = typeof invite === 'string' ? invite : '';
    return {
      minPasswordLength: MIN_PASSWORD_LENGTH,
      maxPasswordLength: MAX_PASSWORD_LENGTH,
      linkCode,
      mode: linkCode ? 'join' : '',
      inviteCode: linkCode,
      groupName: '',
      firstTeam: '',
      secondTeam: '',
      groupCity: null,
      groupError: { field: '', error: '' },
      choiceMissing: false,
      emailTaken: false,
      name: '',
      email: '',
      password: '',
      isSubmitting: false,
      // The address the confirmation email went to; the page then shows
      // "check your inbox".
      sentTo: '',
      lastRequest: null,
      resent: false,
    };
  },
  computed: {
    options() {
      return [
        { value: 'join', title: this.$t('auth.signup.join'), note: this.$t('auth.signup.joinNote') },
        { value: 'create', title: this.$t('auth.signup.create'), note: this.$t('auth.signup.createNote') },
      ];
    },
    // Says where the code came from while the field still holds the link's.
    inviteHint() {
      return this.linkCode && this.inviteCode === this.linkCode
        ? this.$t('auth.signup.hintFromLink')
        : this.$t('auth.signup.hintAskAdmin');
    },
  },
  methods: {
    choose(mode) {
      this.mode = mode;
      this.choiceMissing = false;
      this.groupError = { field: '', error: '' };
      this.$refs.toast?.dismiss();
    },
    // The request for the chosen mode, or null after showing why not.
    buildRequest() {
      const account = { name: this.name, email: this.email, password: this.password };
      if (!this.mode) {
        this.choiceMissing = true;
        return null;
      }
      if (this.mode === 'join') {
        // Checked here before any request: the backend answers the same
        // (ErrInviteCodeRequired).
        if (!this.inviteCode.trim()) {
          this.$refs.toast?.show(this.$t('auth.signup.inviteRequired'), 'error');
          return null;
        }
        return { ...account, inviteCode: this.inviteCode };
      }
      const built = buildNewGroup({ name: this.groupName, first: this.firstTeam, second: this.secondTeam, city: this.groupCity });
      if (built.error) {
        this.groupError = built;
        return null;
      }
      this.groupError = { field: '', error: '' };
      return { ...account, group: built.group };
    },
    async submit() {
      if (this.isSubmitting) return;
      this.$refs.toast?.dismiss();
      const request = this.buildRequest();
      if (request) await this.send(request);
    },
    async send(request) {
      this.isSubmitting = true;
      try {
        const answer = await signup(request);
        if (answer && answer.verification_sent) {
          this.lastRequest = request;
          this.sentTo = request.email.trim();
          return true;
        }
        // No mailer (local development): a session straight away.
        setToken(answer.token);
        this.$router.push('/');
        return true;
      } catch (error) {
        if (hasApiErrorCode(error, 'email_already_used')) {
          this.sentTo = '';
          this.emailTaken = true;
          return false;
        }
        const message = authErrorMessage(error, this.$t('auth.signup.failed'));
        // A refused group name shows under its field, like the page's own
        // checks.
        const field = fieldOfGroupError(error?.response?.data?.code);
        if (this.mode === 'create' && field && !this.sentTo) {
          this.groupError = { field, error: message };
        } else {
          this.$refs.toast?.show(message, 'error');
        }
        return false;
      } finally {
        this.isSubmitting = false;
      }
    },
    // The same request again: the backend sends a new link (at most three in
    // half an hour per address; past that it answers the same, silently).
    async resend() {
      if (this.isSubmitting || !this.lastRequest) return;
      this.$refs.toast?.dismiss();
      this.resent = false;
      if (await this.send(this.lastRequest)) this.resent = true;
    },
    changeEmail() {
      this.sentTo = '';
      this.resent = false;
      this.$refs.toast?.dismiss();
      this.$nextTick(() => document.getElementById('email')?.focus());
    },
  },
};
</script>

<style scoped src="./authPageV2.css"></style>

<style scoped>
.code-input {
  font-family: var(--v2-font-label);
  letter-spacing: 0.12em;
  text-transform: uppercase;
}

/* The placeholder keeps the field's mono capitals. */
.code-input::placeholder {
  letter-spacing: 0.12em;
}

.group-section {
  margin: 28px 0 10px;
  padding-top: 20px;
  border-top: 1px solid var(--v2-rule);
}

.choice {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
  margin: 0 0 16px;
}

.choice-missing {
  margin: -8px 0 16px;
}

.email-taken a {
  white-space: nowrap;
  color: inherit;
  text-decoration: underline;
  text-underline-offset: 3px;
}

.choice-option {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  min-height: 44px;
  padding: 12px;
  text-align: left;
  background: var(--v2-surface);
  color: var(--v2-text);
  border: 1px solid var(--v2-outline);
  border-radius: var(--v2-radius);
  min-width: 0;
}

.choice-option.is-on {
  border-color: var(--v2-accent);
  box-shadow: inset 0 0 0 1px var(--v2-accent);
}

.choice-option:focus-visible {
  outline: 2px solid var(--v2-accent);
  outline-offset: 2px;
}

.choice-title {
  font-weight: 600;
  font-size: 15px;
  line-height: 1.2;
}

.choice-note {
  font-size: 13px;
  line-height: 1.3;
  color: var(--v2-text-muted);
}

.sent-email {
  color: var(--v2-text);
  font-weight: 600;
  overflow-wrap: anywhere;
}

.link-button {
  min-height: 44px;
  padding: 0;
  background: none;
  border: 0;
  color: inherit;
  font: inherit;
  text-decoration: underline;
  text-underline-offset: 3px;
  cursor: pointer;
}
</style>
