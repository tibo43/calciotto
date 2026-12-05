<template>
  <button v-for="reaction in reactions" :key="reaction" class="chat-reaction-pick" type="button"
    :class="{ 'is-mine': reaction === mine }" :aria-pressed="String(reaction === mine)"
    :aria-label="$t(labelKey(reaction))" :title="$t(labelKey(reaction))" @click="$emit('react', reaction)">
    <ChatReactionIcon :reaction="reaction" :size="size" />
  </button>
</template>

<script>
import ChatReactionIcon from './ChatReactionIcon.vue';
import { CHAT_REACTIONS, myReaction } from '@/services/chatThread';
import { reactionLabelKey } from '@/services/chatReactions';

// The six reaction buttons (44 px each), shared by the actions sheet and the
// quick bar. Several roots on purpose: the parent draws the container (a
// group in the sheet, a toolbar in the bar) and the buttons sit in it.
export default {
  name: 'ChatReactionPicks',
  components: { ChatReactionIcon },
  props: {
    message: { type: Object, required: true },
    myId: { type: String, default: '' },
    size: { type: Number, default: 30 },
  },
  emits: ['react'],
  data() {
    return { reactions: CHAT_REACTIONS };
  },
  computed: {
    mine() {
      return myReaction(this.message, this.myId);
    },
  },
  methods: {
    labelKey(reaction) {
      return reactionLabelKey(reaction);
    },
  },
};
</script>

<style>
.design-v2 .chat-reaction-pick{flex:none;width:44px;height:44px;border-radius:50%;display:flex;align-items:center;justify-content:center;transition:transform .12s ease;}
.design-v2 .chat-reaction-pick:hover,.design-v2 .chat-reaction-pick:focus-visible{transform:scale(1.15);}
.design-v2 .chat-reaction-pick:focus-visible{outline:2px solid var(--chat-accent-text);}
.design-v2 .chat-reaction-pick.is-mine{background:var(--v2-bg);box-shadow:0 0 0 2px var(--chat-accent-text);}
@media (prefers-reduced-motion: reduce){.design-v2 .chat-reaction-pick{transition:none;}.design-v2 .chat-reaction-pick:hover,.design-v2 .chat-reaction-pick:focus-visible{transform:none;}}
</style>
