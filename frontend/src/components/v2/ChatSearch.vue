<template>
  <div class="chat-sheet-backdrop is-top" @click.self="$emit('close')">
    <div class="chat-sheet chat-search" role="dialog" aria-modal="true" :aria-label="$t('chat.search')">
      <div class="chat-search-row">
        <label class="sr-only" for="chat-search-input">{{ $t('chat.searchPlaceholder') }}</label>
        <input id="chat-search-input" ref="input" v-model="query" class="chat-search-input" type="search"
          :placeholder="$t('chat.searchPlaceholder')" autocomplete="off" @input="schedule" />
        <button class="btn btn-ghost" type="button" @click="$emit('close')">{{ $t('common.cancel') }}</button>
      </div>
      <p v-if="tooShort" class="chat-search-note">{{ $t('chat.searchHint', { n: minLength }) }}</p>
      <p v-else-if="error" class="chat-search-note is-error" role="alert">{{ error }}</p>
      <p v-else-if="searched && !loading && results.length === 0" class="chat-search-note">{{ $t('chat.searchEmpty') }}</p>
      <ul v-if="results.length" class="chat-search-results" :aria-busy="String(loading)">
        <li v-for="result in results" :key="result.id">
          <button type="button" @click="$emit('jump', result.id)">
            <span class="chat-search-meta">
              <b>{{ authorOf(result) }}</b>
              <span>{{ dateOf(result) }}</span>
            </span>
            <span class="chat-search-text"><span><template v-for="(part, index) in highlight(result.text)" :key="index"><mark v-if="part.match">{{ part.text }}</mark><template v-else>{{ part.text }}</template></template></span></span>
          </button>
        </li>
      </ul>
    </div>
  </div>
</template>

<script>
import { searchChatMessages } from '@/services/api';
import { CHAT_SEARCH_MIN_LENGTH, formatDayLabel, formatMessageTime, isDeletedAccount, runeCount } from '@/services/chatThread';
import { apiErrorText } from '@/services/chatErrors';

const DEBOUNCE_MS = 300;

// Searching the group's messages: results newest first; choosing one jumps
// the thread to it. The match is shown in bold by splitting the text, never
// by building HTML.
export default {
  name: 'ChatSearch',
  props: {
    groupId: { type: String, required: true },
    myId: { type: String, default: '' },
  },
  emits: ['close', 'jump'],
  data() {
    return { query: '', results: [], loading: false, searched: false, error: '', minLength: CHAT_SEARCH_MIN_LENGTH };
  },
  computed: {
    tooShort() {
      const n = runeCount(this.query.trim());
      return n > 0 && n < CHAT_SEARCH_MIN_LENGTH;
    },
  },
  mounted() {
    if (this.$refs.input) this.$refs.input.focus();
    document.addEventListener('keydown', this.onKey);
  },
  beforeUnmount() {
    clearTimeout(this.timer);
    document.removeEventListener('keydown', this.onKey);
  },
  methods: {
    onKey(event) {
      if (event.key === 'Escape') this.$emit('close');
    },
    schedule() {
      clearTimeout(this.timer);
      this.error = '';
      if (runeCount(this.query.trim()) < CHAT_SEARCH_MIN_LENGTH) {
        this.results = [];
        this.searched = false;
        return;
      }
      this.timer = setTimeout(() => this.run(), DEBOUNCE_MS);
    },
    async run() {
      const query = this.query.trim();
      this.loading = true;
      try {
        const results = await searchChatMessages(this.groupId, query);
        if (query !== this.query.trim()) return;
        this.results = results;
        this.searched = true;
      } catch (error) {
        this.error = apiErrorText(error) || this.$t('chat.searchError');
      } finally {
        this.loading = false;
      }
    },
    authorOf(message) {
      if (message.author_id === this.myId) return this.$t('match.you');
      return isDeletedAccount(message.author_name) ? this.$t('chat.deletedAccount') : message.author_name;
    },
    dateOf(message) {
      return `${formatDayLabel(new Date(message.created_at))} ${formatMessageTime(message.created_at)}`;
    },
    // [{ text, match }]: every case-insensitive occurrence of the query.
    highlight(text) {
      const value = String(text || '');
      const query = this.query.trim().toLocaleLowerCase();
      if (!query) return [{ text: value, match: false }];
      const lower = value.toLocaleLowerCase();
      const parts = [];
      let from = 0;
      for (let index = lower.indexOf(query); index >= 0 && query.length; index = lower.indexOf(query, from)) {
        if (index > from) parts.push({ text: value.slice(from, index), match: false });
        parts.push({ text: value.slice(index, index + query.length), match: true });
        from = index + query.length;
      }
      if (from < value.length) parts.push({ text: value.slice(from), match: false });
      return parts;
    },
  },
};
</script>

<style>
.design-v2 .chat-sheet-backdrop.is-top{align-items:flex-start;}
.design-v2 .chat-sheet.chat-search{border-radius:0 0 16px 16px;max-width:752px;padding-top:calc(12px + env(safe-area-inset-top, 0px));}
.design-v2 .chat-search-row{display:flex;gap:8px;align-items:center;}
.design-v2 .chat-search-input{flex:1;min-width:0;min-height:44px;border:1px solid var(--v2-outline);border-radius:8px;background:var(--v2-surface);padding:0 14px;font:400 16px/24px var(--v2-font-body);color:var(--v2-text);}
.design-v2 .chat-search-input:focus-visible{outline:2px solid var(--chat-accent-text);outline-offset:1px;}
.design-v2 .chat-search-note{margin:12px 2px 0;color:var(--v2-text-muted);font-size:14px;}
.design-v2 .chat-search-note.is-error{color:var(--v2-danger);}
.design-v2 .chat-search-results{list-style:none;margin:12px 0 0;padding:0;}
.design-v2 .chat-search-results button{display:flex;flex-direction:column;gap:4px;width:100%;padding:10px 4px;border-top:1px solid var(--v2-rule);text-align:left;color:var(--v2-text);}
.design-v2 .chat-search-results button:focus-visible{outline:2px solid var(--chat-accent-text);outline-offset:-2px;}
.design-v2 .chat-search-meta{display:flex;justify-content:space-between;gap:8px;font:400 12px/1.2 var(--v2-font-label);color:var(--v2-text-muted);}
.design-v2 .chat-search-meta b{color:var(--v2-text);font-weight:700;}
.design-v2 .chat-search-text{font-size:15px;line-height:1.35;overflow-wrap:anywhere;display:-webkit-box;-webkit-line-clamp:3;-webkit-box-orient:vertical;overflow:hidden;}
.design-v2 .chat-search-text mark{background:transparent;color:var(--chat-accent-text);font-weight:700;padding:0;}
@media(min-width:900px){.design-v2 .chat-sheet-backdrop.is-top{padding-top:80px;}.design-v2 .chat-sheet.chat-search{border-radius:12px;}}
</style>
