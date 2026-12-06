<template>
  <main class="page is-auth auth-v2 verify-email-v2">
    <template v-if="state === 'working'">
      <h1 class="auth-title">{{ $t('auth.verify.title') }}</h1>
      <p class="auth-lead" role="status">{{ $t('auth.verify.working') }}</p>
    </template>
    <template v-else>
      <h1 class="auth-title">{{ $t('auth.verify.failedTitle') }}</h1>
      <p class="auth-lead" role="alert">{{ failureText }}</p>
      <button v-if="state === 'failed'" class="btn btn-block" type="button" @click="verify">{{ $t('auth.verify.retry') }}</button>
      <div class="auth-links">
        <router-link to="/login">{{ $t('auth.verify.login') }}</router-link>
        <router-link v-if="state === 'expired'" to="/signup">{{ $t('auth.verify.signup') }}</router-link>
      </div>
    </template>
  </main>
</template>

<script>
import { getToken, setToken, verifySignup } from '@/services/api';
import { apiErrorMessage, hasApiErrorCode } from '@/services/apiError';
import { clearActiveGroupId } from '@/services/activeGroup';
import { disablePushOnLogout } from '@/services/pushNotifications';
import { asSentence } from '@/services/v2Auth';

// The page the confirmation email opens (/verify-email?token=…). Opening it
// creates the account (POST /auth/signup/verify) and signs the player in. It
// is the page that calls the API, not the link itself, so a mail scanner that
// follows links cannot use the token up.
//
// Then a full page load into the app rather than a router push: whatever this
// tab held for an account signed in before (its groups, its features) must
// not reach the new one. Signed in as someone else on this device, that
// account first stops getting notifications here, as on a logout.
//
// States: 'working', 'expired' (unknown, expired or used link: sign up
// again, or log in if it was already used), 'taken' (the address has an
// account by now: log in), 'failed' (anything else: try again).
export default {
  name: 'VerifyEmailV2',
  data() {
    return { state: 'working', failure: '' };
  },
  computed: {
    failureText() {
      if (this.state === 'expired') return this.$t('auth.verify.expired');
      if (this.state === 'taken') return this.$t('auth.verify.taken');
      return this.failure || this.$t('auth.verify.failed');
    },
  },
  created() {
    this.verify();
  },
  methods: {
    async verify() {
      const token = typeof this.$route.query.token === 'string' ? this.$route.query.token : '';
      if (!token) {
        this.state = 'expired';
        return;
      }
      this.state = 'working';
      let answer;
      try {
        answer = await verifySignup(token);
      } catch (error) {
        if (hasApiErrorCode(error, 'invalid_signup_token')) this.state = 'expired';
        else if (hasApiErrorCode(error, 'email_already_used')) this.state = 'taken';
        else {
          this.state = 'failed';
          this.failure = asSentence(apiErrorMessage(error, ''));
        }
        return;
      }
      if (getToken()) {
        // Another account was signed in here: it must not keep this
        // device's notifications. Needs its token, so before the new one.
        await disablePushOnLogout().catch(() => {});
      }
      clearActiveGroupId();
      setToken(answer.token);
      window.location.assign(answer.invite_no_longer_valid ? '/welcome?invite=expired' : '/');
    },
  },
};
</script>

<style scoped src="./authPageV2.css"></style>
