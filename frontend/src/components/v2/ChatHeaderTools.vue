<template>
  <div class="chat-head-tools">
    <button class="chat-tool" type="button" :aria-label="$t('chat.search')" :title="$t('chat.search')" :disabled="disabled"
      @click="$emit('search')">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="6.5" /><path d="M16 16l4.5 4.5" /></svg>
    </button>
    <button class="chat-tool" type="button" :class="{ 'is-on': muted }" :aria-pressed="String(muted)" :aria-label="$t('chat.mute')"
      :title="muted ? $t('chat.mutedHint') : $t('chat.mute')" @click="$emit('mute')">
      <svg v-if="muted" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 17h12l-1.5-2V11a4.5 4.5 0 0 0-7.6-3.3M7.5 11v4L6 17M10 20a2 2 0 0 0 4 0M4 4l16 16" /></svg>
      <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 17h12l-1.5-2V11a4.5 4.5 0 0 0-9 0v4L6 17zM10 20a2 2 0 0 0 4 0" /></svg>
    </button>
  </div>
</template>

<script>
// The chat's two header buttons, search and the mute bell (this group only;
// the Notifications page sets each type for every group): in the app's
// header on a phone (App.vue, through v2Context.chatTools), beside the
// page title from 900px (ChatV2.vue).
export default {
  name: 'ChatHeaderTools',
  props: {
    muted: { type: Boolean, default: false },
    disabled: { type: Boolean, default: false },
  },
  emits: ['search', 'mute'],
};
</script>

<style>
.design-v2 .chat-head-tools{display:flex;align-items:center;gap:2px;flex:none;}
.design-v2 .chat-tool{flex:none;width:44px;height:44px;border-radius:50%;display:flex;align-items:center;justify-content:center;color:var(--v2-text);}
.design-v2 .chat-tool svg{width:21px;height:21px;}
.design-v2 .chat-tool.is-on{color:var(--chat-accent-text);}
.design-v2 .chat-tool:disabled{opacity:0.5;}
.design-v2 .chat-tool:focus-visible{outline:2px solid var(--chat-accent-text);outline-offset:-2px;}
@media (hover:hover){.design-v2 .chat-tool:hover{background:var(--v2-surface-2);}}
</style>
