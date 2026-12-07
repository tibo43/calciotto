<template>
  <!-- The Agora's group: the group's name, and with several groups a menu of
       the others, each with its unread count. A dot on the name says some
       other group has unread messages. -->
  <h1 v-if="groups.length <= 1" class="cgp-title">{{ name }}</h1>
  <div v-else class="cgp">
    <h1 class="cgp-title">
      <button ref="toggle" class="cgp-toggle" type="button" aria-haspopup="true" :aria-expanded="String(open)"
        :aria-label="toggleLabel" @click="open = !open">
        <span class="cgp-name">{{ name }}</span>
        <span v-if="othersUnread.count" class="cgp-dot" aria-hidden="true"></span>
        <svg class="cgp-chev" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><path d="M2 4l4 4 4-4"/></svg>
      </button>
    </h1>
    <PickList v-if="open" :items="items" :current="groupId" :label="$t('chat.pickGroup')" :anchor="$refs.toggle"
      @pick="pick" @close="open = false" />
  </div>
</template>

<script>
import PickList from './PickList.vue';
import { UNREAD_CAP, unreadBadgeText, unreadTotal } from '@/services/chatUnread';

export default {
  name: 'ChatGroupPicker',
  components: { PickList },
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
    items() {
      return this.groups.map((group) => ({ id: group.id, label: group.name, badge: this.badgeOf(group), ariaLabel: this.itemLabel(group) }));
    },
    toggleLabel() {
      const base = `${this.name}, ${this.$t('chat.pickGroup')}`;
      return this.othersUnread.count ? this.$t('chat.otherGroupsUnread', { name: base }) : base;
    },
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

.design-v2 .cgp-toggle:focus-visible {
  outline: 2px solid var(--v2-accent);
  outline-offset: 2px;
}


</style>
