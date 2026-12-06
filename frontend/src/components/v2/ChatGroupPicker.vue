<template>
  <!-- The Agora's group: the group's name, and with several groups a menu of
       the others, each with its unread count. A dot on the name says some
       other group has unread messages. -->
  <h1 v-if="groups.length <= 1" class="cgp-title">{{ name }}</h1>
  <div v-else ref="root" class="cgp" @keydown.esc="close">
    <h1 class="cgp-title">
      <button class="cgp-toggle" type="button" aria-haspopup="true" :aria-expanded="String(open)"
        :aria-label="toggleLabel" @click="open = !open">
        <span class="cgp-name">{{ name }}</span>
        <span v-if="othersUnread.count" class="cgp-dot" aria-hidden="true"></span>
        <svg class="cgp-chev" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><path d="M2 4l4 4 4-4"/></svg>
      </button>
    </h1>
    <ul v-if="open" class="cgp-list" :aria-label="$t('chat.pickGroup')">
      <li v-for="group in groups" :key="group.id">
        <button class="cgp-item" type="button" :class="{ 'is-on': group.id === groupId }"
          :aria-current="group.id === groupId ? 'true' : null" :aria-label="itemLabel(group)" @click="pick(group.id)">
          <span class="cgp-item-name">{{ group.name }}</span>
          <span v-if="badgeOf(group)" class="cgp-badge" aria-hidden="true">{{ badgeOf(group) }}</span>
          <svg v-if="group.id === groupId" class="cgp-check" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>
        </button>
      </li>
    </ul>
  </div>
</template>

<script>
import { UNREAD_CAP, unreadBadgeText, unreadTotal } from '@/services/chatUnread';

export default {
  name: 'ChatGroupPicker',
  props: {
    groups: { type: Array, default: () => [] },
    groupId: { type: String, default: '' },
    // { [groupId]: { count, capped } } (services/chatUnread.js).
    unread: { type: Object, default: () => ({}) },
  },
  emits: ['pick'],
  data() {
    return { open: false };
  },
  computed: {
    name() {
      const group = this.groups.find((item) => item.id === this.groupId);
      return group ? group.name : '';
    },
    othersUnread() {
      return unreadTotal(this.unread, this.groupId);
    },
    toggleLabel() {
      const base = `${this.name}, ${this.$t('chat.pickGroup')}`;
      return this.othersUnread.count ? this.$t('chat.otherGroupsUnread', { name: base }) : base;
    },
  },
  watch: {
    open(value) {
      if (value) document.addEventListener('click', this.onOutside, true);
      else document.removeEventListener('click', this.onOutside, true);
    },
  },
  beforeUnmount() {
    document.removeEventListener('click', this.onOutside, true);
  },
  methods: {
    // The group on screen has no badge: it is being read.
    badgeOf(group) {
      if (group.id === this.groupId) return '';
      return unreadBadgeText(this.unread[group.id] || { count: 0, capped: false });
    },
    itemLabel(group) {
      const unread = group.id === this.groupId ? null : this.unread[group.id];
      if (!unread || !unread.count) return group.name;
      if (unread.capped) return this.$t('chat.groupUnreadMore', { name: group.name, n: UNREAD_CAP });
      return this.$t('chat.groupUnread', { name: group.name, n: unread.count }, unread.count);
    },
    pick(id) {
      this.open = false;
      if (id !== this.groupId) this.$emit('pick', id);
    },
    close() {
      this.open = false;
    },
    onOutside(event) {
      if (this.$refs.root && !this.$refs.root.contains(event.target)) this.open = false;
    },
  },
};
</script>

<style>
.design-v2 .cgp {
  position: relative;
  min-width: 0;
}

/* The name gives way inside the button, not the heading (whose hidden
   overflow would also cut the 44px tap area). */
.design-v2 .cgp .cgp-title {
  overflow: visible;
}

.design-v2 .cgp-toggle {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  max-width: 100%;
  min-height: 44px;
  margin: -6px 0;
  padding: 0;
  background: transparent;
  border: 0;
  color: inherit;
  font: inherit;
  text-transform: inherit;
  letter-spacing: inherit;
  cursor: pointer;
}

.design-v2 .cgp-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.design-v2 .cgp-chev {
  flex: none;
  width: 14px;
  height: 14px;
  color: var(--v2-text-muted);
}

.design-v2 .cgp-dot {
  flex: none;
  width: 9px;
  height: 9px;
  border-radius: 50%;
  background: var(--v2-accent);
}

.design-v2 .cgp-toggle:focus-visible,
.design-v2 .cgp-item:focus-visible {
  outline: 2px solid var(--v2-accent);
  outline-offset: 2px;
}

.design-v2 .cgp-list {
  position: absolute;
  left: 0;
  top: calc(100% + 8px);
  z-index: 70;
  width: max-content;
  min-width: 220px;
  max-width: min(340px, calc(100vw - 32px));
  max-height: 60vh;
  overflow-y: auto;
  margin: 0;
  padding: 6px;
  list-style: none;
  background: var(--v2-surface);
  border: 1px solid var(--v2-outline);
  border-radius: var(--v2-radius-lg);
  box-shadow: 0 8px 24px rgba(8, 10, 20, 0.25);
}

.design-v2 .cgp-item {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  min-height: 44px;
  padding: 8px 10px;
  background: transparent;
  border: 0;
  border-radius: var(--v2-radius);
  color: var(--v2-text);
  font: 500 15px/1.2 var(--v2-font-body);
  text-transform: none;
  letter-spacing: normal;
  text-align: left;
  cursor: pointer;
}

.design-v2 .cgp-item:hover {
  background: var(--v2-rule);
}

.design-v2 .cgp-item.is-on {
  font-weight: 700;
}

.design-v2 .cgp-check {
  flex: none;
  width: 18px;
  height: 18px;
  color: var(--v2-text-muted);
}

.design-v2 .cgp-item-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.design-v2 .cgp-badge {
  flex: none;
  min-width: 18px;
  height: 20px;
  padding: 0 6px;
  border-radius: 10px;
  background: var(--v2-accent);
  color: var(--v2-on-accent);
  font: 700 11px/20px var(--v2-font-label);
  text-align: center;
}
</style>
