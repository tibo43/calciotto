<template>
  <form class="chat-composer" @submit.prevent="submit">
    <slot name="above" />
    <div v-if="context" class="chat-context" :class="`is-${context.type}`">
      <span class="chat-context-text">
        <b>{{ context.type === 'edit' ? $t('chat.editing') : $t('chat.replyingTo', { name: contextAuthor }) }}</b>
        <span v-if="context.type === 'reply'">{{ context.message.gif ? $t('chat.gif.label') : context.message.text }}</span>
      </span>
      <button class="chat-context-close" type="button" :aria-label="$t('common.cancel')" :title="$t('common.cancel')"
        @click="$emit('cancel-context')">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
      </button>
    </div>
    <ul v-if="suggestions.length" id="chat-mentions" class="chat-mentions" role="listbox" :aria-label="$t('chat.mentionList')">
      <li v-for="(member, index) in suggestions" :id="`chat-mention-${index}`" :key="member.id" role="option"
        :aria-selected="String(index === activeSuggestion)" :class="{ 'is-active': index === activeSuggestion }"
        @mousedown.prevent="pick(member)">
        {{ member.name }}
      </li>
    </ul>
    <ChatGifPicker v-if="gifPicker" ref="gifs" :slash="gifQuery !== null" :query="gifQuery || ''"
      @pick="pickGif" @close="closeGifs" />
    <div class="chat-composer-in">
      <button v-if="gifsOn" class="chat-gif-toggle" type="button" :class="{ 'is-on': gifPicker }" :aria-expanded="String(gifPicker)"
        :aria-label="$t('chat.gif.open')" :title="$t('chat.gif.open')" :disabled="disabled" @click="toggleGifs">{{ $t('chat.gif.label') }}</button>
      <label class="sr-only" for="chat-input">{{ $t('chat.placeholder') }}</label>
      <textarea id="chat-input" ref="input" :value="modelValue" class="chat-input" rows="1"
        :placeholder="$t('chat.placeholder')" :disabled="disabled" role="combobox" aria-autocomplete="list"
        :aria-expanded="String(suggestions.length > 0)" :aria-controls="suggestions.length ? 'chat-mentions' : null"
        :aria-activedescendant="suggestions.length ? `chat-mention-${activeSuggestion}` : null"
        @input="onInput" @keydown="onKeydown" @click="updateCaret" @keyup="onKeyup"></textarea>
      <button class="chat-send" type="submit" :class="{ 'is-off': !sendable }" :aria-disabled="String(!sendable)"
        :aria-label="sendLabel" :title="sendLabel">
        <svg v-if="context && context.type === 'edit'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4"
          stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5" /></svg>
        <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"
          stroke-linejoin="round" aria-hidden="true"><path d="M12 19V5M5 12l7-7 7 7" /></svg>
      </button>
    </div>
    <p v-if="showCounter" class="chat-counter" :class="{ 'is-over': runes > maxLength }">
      {{ formatNumber(runes) }} / {{ formatNumber(maxLength) }}
    </p>
  </form>
</template>

<script>
import ChatGifPicker from './ChatGifPicker.vue';
import { formatNumber } from '@/services/intl';
import { gifCommand, gifsEnabled } from '@/services/giphy';
import { CHAT_COUNTER_FROM, CHAT_MAX_LENGTH, mentionQuery, trimmedRunes, isDeletedAccount } from '@/services/chatThread';

const MAX_SUGGESTIONS = 6;

// The bottom of the chat: the text field, with a "Replying to" or "Editing"
// banner above it and the "@" autocomplete over the group's members. It
// holds no message state: the page owns the draft (v-model) and what a
// submit does.
//
// GIFs: the GIF button opens the GIF panel, and so does a draft starting
// with "/gif" ("/gif cats" searches "cats"; Enter or Send then sends the
// first GIF). A picked GIF goes out at once (`gif`), as a message of its
// own; the "/gif" draft is cleared.
export default {
  name: 'ChatComposer',
  components: { ChatGifPicker },
  props: {
    modelValue: { type: String, default: '' },
    disabled: { type: Boolean, default: false },
    sendable: { type: Boolean, default: false },
    maxLength: { type: Number, default: CHAT_MAX_LENGTH },
    // null, or { type: 'reply' | 'edit', message }
    context: { type: Object, default: null },
    // [{ id, name }], me excluded
    members: { type: Array, default: () => [] },
    myId: { type: String, default: '' },
  },
  emits: ['update:modelValue', 'submit', 'cancel-context', 'typing', 'gif'],
  data() {
    return { caret: 0, activeSuggestion: 0, dismissedAt: -1, gifOpen: false };
  },
  computed: {
    // Not while editing: an edit changes a text, it cannot become a GIF.
    gifsOn() {
      return gifsEnabled() && !(this.context && this.context.type === 'edit');
    },
    // The "/gif" shortcut's query ('' for "/gif" alone), null otherwise.
    gifQuery() {
      return this.gifsOn ? gifCommand(this.modelValue) : null;
    },
    gifPicker() {
      return this.gifsOn && (this.gifOpen || this.gifQuery !== null);
    },
    runes() {
      return trimmedRunes(this.modelValue);
    },
    showCounter() {
      return this.runes >= CHAT_COUNTER_FROM;
    },
    sendLabel() {
      return this.context && this.context.type === 'edit' ? this.$t('chat.saveEdit') : this.$t('chat.send');
    },
    contextAuthor() {
      const message = this.context && this.context.message;
      if (!message) return '';
      if (message.author_id === this.myId) return this.$t('match.you');
      return isDeletedAccount(message.author_name) ? this.$t('chat.deletedAccount') : message.author_name;
    },
    mention() {
      return mentionQuery(this.modelValue, this.caret);
    },
    suggestions() {
      const mention = this.mention;
      if (!mention || mention.start === this.dismissedAt) return [];
      const query = mention.query.toLocaleLowerCase();
      return this.members
        .filter((member) => member.id !== this.myId && member.name
          && member.name.toLocaleLowerCase().split(/\s+/).some((word) => word.startsWith(query)))
        .slice(0, MAX_SUGGESTIONS);
    },
  },
  watch: {
    suggestions() {
      this.activeSuggestion = 0;
    },
  },
  methods: {
    formatNumber,
    focus() {
      const input = this.$refs.input;
      if (!input) return;
      input.focus();
      const end = input.value.length;
      if (input.setSelectionRange) input.setSelectionRange(end, end);
      this.caret = end;
      this.autosize();
    },
    autosize() {
      const input = this.$refs.input;
      if (!input) return;
      input.style.height = 'auto';
      input.style.height = `${Math.min(input.scrollHeight, 140)}px`;
    },
    updateCaret() {
      const input = this.$refs.input;
      if (input) this.caret = input.selectionStart ?? input.value.length;
    },
    onInput(event) {
      this.$emit('update:modelValue', event.target.value);
      this.caret = event.target.selectionStart ?? event.target.value.length;
      this.dismissedAt = -1;
      this.autosize();
      if (event.target.value.trim() && gifCommand(event.target.value) === null) this.$emit('typing');
    },
    onKeyup(event) {
      if (['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) this.updateCaret();
    },
    onKeydown(event) {
      if (this.suggestions.length) {
        if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
          event.preventDefault();
          const step = event.key === 'ArrowDown' ? 1 : -1;
          this.activeSuggestion = (this.activeSuggestion + step + this.suggestions.length) % this.suggestions.length;
          return;
        }
        if ((event.key === 'Enter' && !event.shiftKey) || event.key === 'Tab') {
          event.preventDefault();
          this.pick(this.suggestions[this.activeSuggestion]);
          return;
        }
        if (event.key === 'Escape') {
          event.preventDefault();
          this.dismissedAt = this.mention.start;
          return;
        }
      }
      if (this.gifQuery !== null && event.key === 'Escape') {
        event.preventDefault();
        this.closeGifs();
        return;
      }
      if (event.key === 'Escape' && this.context) {
        event.preventDefault();
        this.$emit('cancel-context');
        return;
      }
      if (event.key === 'Enter') this.onEnter(event);
    },
    onEnter(event) {
      // A computer: Enter sends, Shift+Enter is a new line. A phone: Enter
      // is a new line, only the button sends.
      const coarse = window.matchMedia && window.matchMedia('(pointer: coarse)').matches;
      if (coarse || event.shiftKey || event.isComposing) return;
      event.preventDefault();
      this.submit();
    },
    // Replaces the "@query" being typed with "@Full Name ".
    pick(member) {
      const mention = this.mention;
      if (!mention || !member) return;
      const value = this.modelValue;
      const end = mention.start + 1 + mention.query.length;
      const inserted = `@${member.name} `;
      const next = value.slice(0, mention.start) + inserted + value.slice(end);
      this.$emit('update:modelValue', next);
      const caret = mention.start + inserted.length;
      this.caret = caret;
      this.$nextTick(() => {
        const input = this.$refs.input;
        if (!input) return;
        input.focus();
        if (input.setSelectionRange) input.setSelectionRange(caret, caret);
        this.autosize();
      });
    },
    toggleGifs() {
      if (this.gifPicker) this.closeGifs();
      else this.gifOpen = true;
    },
    // Closing from the "/gif" shortcut clears it, or it would reopen.
    closeGifs() {
      this.gifOpen = false;
      if (this.gifQuery !== null) this.$emit('update:modelValue', '');
      this.$nextTick(() => this.focus());
    },
    pickGif(gif) {
      this.$emit('gif', gif);
      this.gifOpen = false;
      if (this.gifQuery !== null) this.$emit('update:modelValue', '');
      this.$nextTick(() => this.focus());
    },
    submit() {
      if (this.gifQuery !== null) {
        if (this.$refs.gifs) this.$refs.gifs.pickFirst();
        return;
      }
      if (!this.sendable) return;
      this.$emit('submit');
      this.$nextTick(() => this.autosize());
    },
  },
};
</script>

<style>
.design-v2 .chat-gif-toggle{flex:none;align-self:flex-end;min-width:44px;height:44px;padding:0 6px;border-radius:var(--v2-radius);color:var(--v2-text-muted);font:700 12px/1 var(--v2-font-label);letter-spacing:0.06em;}
.design-v2 .chat-gif-toggle.is-on{color:var(--chat-accent-text);}
.design-v2 .chat-gif-toggle:focus-visible{outline:2px solid var(--chat-accent-text);}
.design-v2 .chat-context{display:flex;align-items:center;gap:8px;margin:0 0 8px;padding:6px 6px 6px 10px;border-left:3px solid var(--chat-accent-text);border-radius:6px;background:var(--v2-surface-2);}
.design-v2 .chat-context-text{flex:1;min-width:0;display:flex;flex-direction:column;gap:2px;font:400 13px/1.3 var(--v2-font-body);}
.design-v2 .chat-context-text b{font-weight:700;font-size:12px;color:var(--chat-accent-text);}
.design-v2 .chat-context-text span{white-space:nowrap;overflow:hidden;text-overflow:ellipsis;color:var(--v2-text-muted);}
.design-v2 .chat-context-close{flex:none;width:44px;height:44px;margin:-4px;border-radius:50%;display:flex;align-items:center;justify-content:center;color:var(--v2-text-muted);}
.design-v2 .chat-context-close svg{width:18px;height:18px;}
.design-v2 .chat-context-close:focus-visible{outline:2px solid var(--chat-accent-text);}
.design-v2 .chat-mentions{list-style:none;margin:0 0 8px;padding:4px;border:1px solid var(--v2-outline);border-radius:8px;background:var(--v2-surface);max-height:240px;overflow-y:auto;}
.design-v2 .chat-mentions li{min-height:40px;display:flex;align-items:center;padding:0 10px;border-radius:6px;cursor:pointer;font-size:15px;overflow-wrap:anywhere;}
.design-v2 .chat-mentions li.is-active{background:var(--v2-surface-2);color:var(--chat-accent-text);font-weight:700;}
</style>
