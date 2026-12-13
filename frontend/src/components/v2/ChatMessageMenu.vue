<template>
  <div class="chat-sheet-backdrop" @click.self="$emit('close')">
    <div ref="sheet" class="chat-sheet" role="dialog" aria-modal="true" :aria-label="$t('chat.menuLabel')">
      <p class="chat-sheet-preview">{{ preview }}</p>
      <template v-if="!confirming">
        <div class="chat-reaction-bar" role="group" :aria-label="$t('chat.reactLabel')">
          <ChatReactionPicks :message="message" :my-id="myId" :size="30" @react="(reaction) => $emit('react', reaction)" />
        </div>
        <ul class="chat-sheet-actions">
          <li><button type="button" @click="$emit('reply')">{{ $t('chat.reply') }}</button></li>
          <li v-if="message.text"><button type="button" @click="$emit('copy')">{{ $t('chat.copy') }}</button></li>
          <li v-if="editable"><button type="button" @click="$emit('edit')">{{ $t('chat.edit') }}</button></li>
          <li v-if="pinnable">
            <button type="button" @click="$emit('pin', !pinned)">{{ pinned ? $t('chat.unpin') : $t('chat.pin') }}</button>
          </li>
          <li v-if="deletable">
            <button class="is-danger" type="button" @click="confirming = true">{{ $t('chat.delete') }}</button>
          </li>
        </ul>
      </template>
      <div v-else class="chat-sheet-confirm">
        <p>{{ $t('chat.deleteConfirm') }}</p>
        <div class="chat-sheet-buttons">
          <button class="btn btn-ghost" type="button" @click="confirming = false">{{ $t('common.cancel') }}</button>
          <button class="btn is-danger" type="button" @click="$emit('delete')">{{ $t('chat.delete') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script>
import ChatReactionPicks from './ChatReactionPicks.vue';
import { canDelete, canEdit, canPin, isPinned } from '@/services/chatThread';

// The actions on one message: the reaction bar, then Reply, Copy, Edit (my
// own), Pin/Unpin (admins) and Delete (mine, or anyone's for an admin),
// which asks first. A bottom sheet on a phone, a centred card from 900px.
export default {
  name: 'ChatMessageMenu',
  components: { ChatReactionPicks },
  props: {
    message: { type: Object, required: true },
    myId: { type: String, default: '' },
    isAdmin: { type: Boolean, default: false },
  },
  emits: ['close', 'react', 'reply', 'copy', 'edit', 'pin', 'delete'],
  data() {
    return { confirming: false };
  },
  computed: {
    editable() {
      return canEdit(this.message, this.myId);
    },
    deletable() {
      return canDelete(this.message, this.myId, this.isAdmin);
    },
    pinnable() {
      return canPin(this.message, this.isAdmin);
    },
    pinned() {
      return isPinned(this.message);
    },
    preview() {
      const text = String(this.message.text || '');
      return text.length > 120 ? `${text.slice(0, 120)}…` : text;
    },
  },
  mounted() {
    this.previous = document.activeElement;
    const first = this.$refs.sheet && this.$refs.sheet.querySelector('button');
    if (first) first.focus();
    document.addEventListener('keydown', this.onKey);
  },
  beforeUnmount() {
    document.removeEventListener('keydown', this.onKey);
    if (this.previous && this.previous.focus) this.previous.focus();
  },
  methods: {
    onKey(event) {
      if (event.key === 'Escape') this.$emit('close');
    },
  },
};
</script>

<style>
.design-v2 .chat-sheet-backdrop{position:fixed;inset:0;z-index:40;display:flex;align-items:flex-end;justify-content:center;background:rgba(0,0,0,0.45);}
.design-v2 .chat-sheet{width:100%;max-width:480px;max-height:80dvh;overflow-y:auto;padding:16px 16px calc(16px + env(safe-area-inset-bottom, 0px));border-radius:16px 16px 0 0;background:var(--v2-bg);color:var(--v2-text);border:1px solid var(--v2-rule);}
.design-v2 .chat-sheet-preview{margin:0 0 12px;color:var(--v2-text-muted);font-size:14px;overflow-wrap:anywhere;display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden;}
.design-v2 .chat-sheet-preview:empty{display:none;}
.design-v2 .chat-reaction-bar{display:flex;justify-content:space-between;gap:4px;padding:6px;margin:0 0 12px;border-radius:28px;background:var(--v2-surface-2);}
.design-v2 .chat-sheet-actions{list-style:none;margin:0;padding:0;}
.design-v2 .chat-sheet-actions button{width:100%;min-height:48px;padding:0 4px;text-align:left;border-top:1px solid var(--v2-rule);font:400 16px/1.2 var(--v2-font-body);color:var(--v2-text);}
.design-v2 .chat-sheet-actions button.is-danger{color:var(--v2-danger);}
.design-v2 .chat-sheet-actions button:focus-visible{outline:2px solid var(--chat-accent-text);outline-offset:-2px;}
.design-v2 .chat-sheet-confirm p{margin:0 0 16px;font-size:16px;}
.design-v2 .chat-sheet-buttons{display:flex;justify-content:flex-end;gap:8px;}
.design-v2 .chat-sheet-buttons .is-danger{background:var(--v2-danger);border-color:var(--v2-danger);color:#fff;}
.design-v2 .chat-sheet-title{margin:0 0 12px;font:700 11px/1.2 var(--v2-font-label);letter-spacing:0.1em;text-transform:uppercase;color:var(--v2-text-muted);}
@media(min-width:900px){
  .design-v2 .chat-sheet-backdrop{align-items:center;}
  .design-v2 .chat-sheet{border-radius:12px;max-width:400px;}
}
</style>
