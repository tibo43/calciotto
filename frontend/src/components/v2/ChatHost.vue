<template>
  <ChatV2 :key="instance" />
</template>

<script>
import ChatV2 from './ChatV2.vue';
import { setActiveGroupId } from '@/services/activeGroup';

// The /chat route. Switching group in the Agora makes that group the active
// one (the whole app's, as the top bar's select does) and starts a fresh
// chat page on it: a new ChatV2, with nothing of the previous group's
// thread, stream or timers left over, and no page reload.
export default {
  name: 'ChatHost',
  components: { ChatV2 },
  inject: {
    v2Context: { default: () => ({}) },
  },
  provide() {
    return { switchChatGroup: this.switchGroup };
  },
  data() {
    return { instance: 0 };
  },
  methods: {
    switchGroup(groupId) {
      setActiveGroupId(groupId);
      // The phone header's picker shows the new name straight away.
      if (this.v2Context) this.v2Context.groupId = groupId;
      this.instance += 1;
    },
  },
};
</script>
