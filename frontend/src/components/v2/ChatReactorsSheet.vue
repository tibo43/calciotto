<template>
  <div class="chat-sheet-backdrop" @click.self="$emit('close')">
    <div ref="sheet" class="chat-sheet" role="dialog" aria-modal="true" :aria-label="$t('chat.whoReacted')">
      <p class="chat-sheet-title">{{ $t('chat.whoReacted') }}</p>
      <ul class="chat-reactors">
        <li v-for="row in rows" :key="row.reaction + row.playerId">
          <ChatReactionIcon :reaction="row.reaction" :size="22" />
          <span class="chat-reactors-name">{{ row.name }}</span>
          <span class="chat-reactors-label">{{ $t(labelKey(row.reaction)) }}</span>
        </li>
      </ul>
      <div class="chat-sheet-buttons">
        <button class="btn btn-ghost" type="button" @click="$emit('close')">{{ $t('common.done') }}</button>
      </div>
    </div>
  </div>
</template>

<script>
import ChatReactionIcon from './ChatReactionIcon.vue';
import { reactionSummary } from '@/services/chatThread';
import { reactionLabelKey } from '@/services/chatReactions';

// Who reacted to a message, one line per person, with their reaction.
export default {
  name: 'ChatReactorsSheet',
  components: { ChatReactionIcon },
  props: {
    message: { type: Object, required: true },
    myId: { type: String, default: '' },
    // id -> display name
    nameOf: { type: Function, required: true },
  },
  emits: ['close'],
  computed: {
    rows() {
      return reactionSummary(this.message, this.myId).flatMap((chip) => chip.playerIds.map((playerId) => ({
        reaction: chip.reaction,
        playerId,
        name: playerId === this.myId ? this.$t('match.you') : this.nameOf(playerId),
      })));
    },
  },
  mounted() {
    this.previous = document.activeElement;
    const button = this.$refs.sheet && this.$refs.sheet.querySelector('button');
    if (button) button.focus();
    document.addEventListener('keydown', this.onKey);
  },
  beforeUnmount() {
    document.removeEventListener('keydown', this.onKey);
    if (this.previous && this.previous.focus) this.previous.focus();
  },
  methods: {
    labelKey(reaction) {
      return reactionLabelKey(reaction);
    },
    onKey(event) {
      if (event.key === 'Escape') this.$emit('close');
    },
  },
};
</script>

<style>
.design-v2 .chat-reactors{list-style:none;margin:0 0 12px;padding:0;}
.design-v2 .chat-reactors li{display:flex;align-items:center;gap:10px;min-height:44px;border-top:1px solid var(--v2-rule);}
.design-v2 .chat-reactors-name{flex:1;min-width:0;overflow-wrap:anywhere;font-size:15px;}
.design-v2 .chat-reactors-label{color:var(--v2-text-muted);font:400 12px/1.2 var(--v2-font-label);}
</style>
