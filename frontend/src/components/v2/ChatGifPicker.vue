<template>
  <section class="chat-gifs" :aria-label="$t('chat.gif.title')" @keydown.esc.prevent.stop="$emit('close')">
    <div class="chat-gifs-head">
      <template v-if="slash">
        <p class="chat-gifs-hint">{{ query ? $t('chat.gif.slashResults', { query }) : $t('chat.gif.slashHint') }}</p>
      </template>
      <template v-else>
        <label class="sr-only" for="chat-gif-search">{{ $t('chat.gif.search') }}</label>
        <input id="chat-gif-search" ref="search" v-model="ownQuery" class="chat-gifs-search" type="search"
          :placeholder="$t('chat.gif.search')" :maxlength="maxQuery" autocomplete="off" enterkeyhint="search"
          @keydown.enter.prevent="pickFirst">
      </template>
      <button class="chat-gifs-close" type="button" :aria-label="$t('common.close')" :title="$t('common.close')" @click="$emit('close')">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
      </button>
    </div>
    <div class="chat-gifs-body" aria-live="polite" :aria-busy="String(loading)">
      <ul v-if="gifs.length" class="chat-gifs-grid">
        <li v-for="gif in gifs" :key="gif.id">
          <button class="chat-gifs-item" type="button" :aria-label="gif.title || $t('chat.gif.label')" @click="$emit('pick', gif)">
            <img :src="gif.preview" :width="gif.width" :height="gif.height" alt="" loading="lazy" referrerpolicy="no-referrer">
          </button>
        </li>
      </ul>
      <p v-else-if="error" class="chat-gifs-state">{{ $t('chat.gif.error') }}</p>
      <p v-else-if="!loading" class="chat-gifs-state">{{ $t('chat.gif.empty') }}</p>
      <button v-if="hasMore && gifs.length" class="chat-gifs-more" type="button" :disabled="loading" @click="loadMore">
        {{ $t('chat.gif.more') }}
      </button>
      <p v-if="loading" class="chat-gifs-state">{{ $t('common.loading') }}</p>
    </div>
    <p class="chat-gifs-credit">{{ $t('chat.gif.credit') }}</p>
  </section>
</template>

<script>
import { fetchGifs, GIF_QUERY_MAX_LENGTH, GIF_SEARCH_DEBOUNCE_MS } from '@/services/giphy';
import { localeState } from '@/services/locale';

// The GIF panel above the composer: GIPHY's trending GIFs, or a search, in
// a grid; a tap sends the GIF. Opened by the GIF button (with its own
// search field) or by typing "/gif cats" in the composer (`slash`: the
// query is the draft's, and Enter sends the first result).
//
// A search waits for the player to stop typing and asks for one page at a
// time: the key's calls are counted for the whole app (see giphy.js).
export default {
  name: 'ChatGifPicker',
  props: {
    slash: { type: Boolean, default: false },
    query: { type: String, default: '' },
  },
  emits: ['pick', 'close'],
  data() {
    return { ownQuery: '', gifs: [], hasMore: false, loading: false, error: false, timer: null, controller: null, searched: null };
  },
  computed: {
    maxQuery() {
      return GIF_QUERY_MAX_LENGTH;
    },
    activeQuery() {
      return (this.slash ? this.query : this.ownQuery).trim();
    },
  },
  watch: {
    activeQuery() {
      this.schedule();
    },
  },
  mounted() {
    this.load(false);
    if (!this.slash) this.$nextTick(() => this.$refs.search && this.$refs.search.focus());
  },
  beforeUnmount() {
    clearTimeout(this.timer);
    if (this.controller) this.controller.abort();
  },
  methods: {
    schedule() {
      clearTimeout(this.timer);
      this.timer = setTimeout(() => this.load(false), GIF_SEARCH_DEBOUNCE_MS);
    },
    async load(more) {
      clearTimeout(this.timer);
      const query = this.activeQuery;
      if (!more && query === this.searched) return;
      if (this.controller) this.controller.abort();
      const controller = typeof AbortController === 'function' ? new AbortController() : null;
      this.controller = controller;
      this.loading = true;
      this.error = false;
      try {
        const { gifs, hasMore } = await fetchGifs(query, {
          offset: more ? this.gifs.length : 0,
          lang: localeState.locale || 'en',
          signal: controller ? controller.signal : undefined,
        });
        if (this.controller !== controller) return;
        const known = more ? new Set(this.gifs.map((gif) => gif.id)) : new Set();
        this.gifs = more ? [...this.gifs, ...gifs.filter((gif) => !known.has(gif.id))] : gifs;
        this.hasMore = hasMore;
        this.searched = query;
      } catch (error) {
        if (error && error.name === 'AbortError') return;
        if (!more) this.gifs = [];
        this.error = true;
        this.searched = null;
      } finally {
        if (this.controller === controller) {
          this.loading = false;
          this.controller = null;
        }
      }
    },
    loadMore() {
      this.load(true);
    },
    // Enter: the first GIF shown, once the shown ones match what was typed.
    pickFirst() {
      if (this.loading || this.searched !== this.activeQuery || !this.gifs.length) return false;
      this.$emit('pick', this.gifs[0]);
      return true;
    },
  },
};
</script>

<style>
.design-v2 .chat-gifs{margin:0 0 8px;border:1px solid var(--v2-outline);border-radius:var(--v2-radius);background:var(--v2-surface);display:flex;flex-direction:column;max-height:min(340px,45dvh);}
.design-v2 .chat-gifs-head{display:flex;align-items:center;gap:8px;padding:6px 6px 6px 10px;border-bottom:1px solid var(--v2-rule);}
.design-v2 .chat-gifs-hint{flex:1;min-width:0;margin:0;font:400 13px/1.3 var(--v2-font-body);color:var(--v2-text-muted);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;}
.design-v2 .chat-gifs-search{flex:1;min-width:0;min-height:40px;padding:0 10px;border:1px solid var(--v2-outline);border-radius:var(--v2-radius);background:var(--v2-bg);color:var(--v2-text);font:400 15px/1.2 var(--v2-font-body);}
.design-v2 .chat-gifs-close{flex:none;width:44px;height:44px;border-radius:50%;display:flex;align-items:center;justify-content:center;color:var(--v2-text-muted);}
.design-v2 .chat-gifs-close svg{width:18px;height:18px;}
.design-v2 .chat-gifs-body{flex:1;min-height:0;overflow-y:auto;padding:6px;}
.design-v2 .chat-gifs-grid{list-style:none;margin:0;padding:0;display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:6px;}
@media(min-width:600px){.design-v2 .chat-gifs-grid{grid-template-columns:repeat(3,minmax(0,1fr));}}
.design-v2 .chat-gifs-item{display:block;width:100%;height:110px;padding:0;border:0;border-radius:6px;overflow:hidden;background:var(--v2-surface-2);cursor:pointer;}
.design-v2 .chat-gifs-item img{display:block;width:100%;height:100%;object-fit:cover;}
.design-v2 .chat-gifs-item:focus-visible{outline:2px solid var(--chat-accent-text);outline-offset:2px;}
.design-v2 .chat-gifs-state{margin:0;padding:16px 8px;text-align:center;font-size:14px;color:var(--v2-text-muted);}
.design-v2 .chat-gifs-more{display:block;margin:8px auto 2px;min-height:40px;padding:0 16px;border:1px solid var(--v2-outline);border-radius:var(--v2-radius);color:var(--v2-text);font:600 14px/1 var(--v2-font-body);}
.design-v2 .chat-gifs-credit{margin:0;padding:4px 10px 6px;text-align:right;font:700 10px/1.2 var(--v2-font-label);letter-spacing:0.08em;text-transform:uppercase;color:var(--v2-text-muted);}
</style>
