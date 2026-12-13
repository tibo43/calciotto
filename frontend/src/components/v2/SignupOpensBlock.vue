<template>
  <!-- A scheduled match whose sign-ups have not opened yet: when they open,
       in place of the places, the bar and the sign-up list (home and match
       page alike). With no usable opening time, the label alone says so. -->
  <div class="signup-opens">
    <template v-if="opens">
      <p class="label signup-opens-label">{{ $t('match.signupOpens') }}</p>
      <p class="display signup-opens-at"><span class="signup-opens-day">{{ opens.day }}</span> · <span class="signup-opens-time">{{ opens.time }}</span></p>
    </template>
    <p v-else class="label signup-opens-label">{{ $t('home.signups.notOpenYet') }}</p>
  </div>
</template>

<script>
import { signupOpensLabel } from '@/services/v2Home';

export default {
  name: 'SignupOpensBlock',
  props: {
    opensAt: { type: String, default: '' },
  },
  computed: {
    opens() {
      return signupOpensLabel(this.opensAt);
    },
  },
};
</script>
