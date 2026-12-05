<template>
  <!-- The header's way into the group chat: a 44px bubble, with the unread
       badge of services/chatUnread.js. The badge is decorative; the count is
       in the accessible name. -->
  <router-link to="/chat" class="chat-link" :class="{ 'is-on': active }" :aria-label="label" :title="label"
    :aria-current="active ? 'page' : null">
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"
      stroke-linejoin="round" aria-hidden="true">
      <path d="M5 4h14a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-8l-5 4v-4H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z" />
    </svg>
    <span v-if="badge" class="chat-badge" :class="{ 'is-capped': capped }" aria-hidden="true">{{ badge }}</span>
  </router-link>
</template>

<script>
import { UNREAD_CAP, unreadBadgeText } from '@/services/chatUnread';

export default {
  name: 'ChatLink',
  props: {
    count: { type: Number, default: 0 },
    capped: { type: Boolean, default: false },
    active: { type: Boolean, default: false },
  },
  computed: {
    badge() {
      return this.active ? '' : unreadBadgeText({ count: this.count, capped: this.capped });
    },
    label() {
      if (!this.badge) return this.$t('chat.open');
      if (this.capped) return this.$t('chat.openUnreadMore', { n: UNREAD_CAP });
      return this.$t('chat.openUnread', { n: this.count }, this.count);
    },
  },
};
</script>
