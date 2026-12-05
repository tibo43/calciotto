<template>
  <main class="chat-page" :style="viewportStyle">
    <div v-if="showReconnecting" class="chat-banner" role="status">
      <i aria-hidden="true"></i>{{ $t('chat.reconnecting') }}
    </div>
    <div v-if="limitedText" class="chat-banner is-error" role="alert">
      <span>{{ limitedText }}</span>
      <button class="btn btn-ghost" type="button" @click="restartStream">{{ $t('common.tryAgain') }}</button>
    </div>

    <header class="chat-head">
      <p class="label">{{ $t('chat.label') }}</p>
      <h1>{{ groupName }}</h1>
      <p class="chat-intro">{{ $t('chat.webIntro') }}</p>
    </header>

    <section v-if="failed" class="state chat-state">
      <h1>{{ $t('chat.loadError') }}</h1>
      <button class="btn" type="button" @click="load">{{ $t('common.tryAgain') }}</button>
    </section>

    <div v-else class="chat-card">
      <div ref="thread" class="chat-thread" role="log" :aria-label="$t('chat.logLabel')" aria-live="polite"
        aria-relevant="additions">
        <div ref="sentinel" class="chat-sentinel" aria-hidden="true"></div>
        <div v-if="loading || loadingEarlier" class="chat-skels" role="status" :aria-label="$t('chat.loadingEarlier')">
          <div class="chat-skel"></div>
          <div class="chat-skel is-mine"></div>
          <div class="chat-skel"></div>
        </div>

        <div v-if="isEmpty" class="chat-empty">
          <div class="chat-empty-icon" aria-hidden="true">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"
              stroke-linejoin="round"><path d="M5 4h14a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-8l-5 4v-4H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z" /></svg>
          </div>
          <p class="label">{{ $t('chat.emptyLabel') }}</p>
          <h2>{{ $t('chat.emptyTitle') }}</h2>
          <p>{{ $t('chat.emptyText', { group: groupName }) }}</p>
        </div>

        <template v-for="row in rows" :key="row.key">
          <div v-if="row.type === 'day'" class="chat-day">{{ dayLabel(row.date) }}</div>
          <div v-else-if="row.type === 'new'" ref="newLine" class="chat-day is-new">{{ $t('chat.newMessages') }}</div>
          <ul v-else class="chat-group" :class="row.mine ? 'is-mine' : 'is-other'">
            <li v-if="!row.mine" class="chat-who" aria-hidden="true">{{ authorLabel(row.authorName) }}</li>
            <li v-for="(item, index) in row.items" :key="item.id || item.localId" class="chat-line"
              :class="{ 'is-sending': item.status === 'sending', 'is-failed': item.status === 'failed' }">
              <span v-if="!row.mine" class="chat-avatar" :class="{ 'is-blank': index !== row.items.length - 1 }"
                aria-hidden="true">{{ index === row.items.length - 1 ? row.initials : '' }}</span>
              <p class="chat-bubble" :class="{ 'is-first': index === 0, 'is-last': index === row.items.length - 1 }">
                <span class="sr-only">{{ row.mine ? $t('match.you') : authorLabel(row.authorName) }}: </span>{{ item.text }}
              </p>
            </li>
            <li v-if="lastItem(row).status === 'failed'" class="chat-failed">
              <span class="chat-failed-note">{{ $t('chat.notSent') }}</span>
              <span class="chat-failed-actions">
                <button class="chat-failed-btn" type="button" @click="retry(lastItem(row))">{{ $t('chat.retry') }}</button>
                <button class="chat-failed-btn" type="button" @click="discard(lastItem(row))">{{ $t('chat.discard') }}</button>
              </span>
              <span v-if="lastItem(row).error" class="chat-failed-error">{{ lastItem(row).error }}</span>
            </li>
            <li v-else class="chat-time">
              {{ lastItem(row).status === 'sending' ? $t('common.sending') : timeLabel(lastItem(row).created_at) }}
            </li>
          </ul>
        </template>
      </div>


      <form class="chat-composer" @submit.prevent="submit">
        <!-- Inside the sticky composer so that, from 900px, it can sit at the
             bottom right of the card instead of the viewport. -->
        <button v-if="latestCount > 0 && !atBottom" class="chat-latest" type="button" @click="scrollToBottom(true)">
          {{ $t('chat.latest') }} <b>{{ latestCount }}</b>
        </button>
        <div class="chat-composer-in">
          <label class="sr-only" for="chat-input">{{ $t('chat.placeholder') }}</label>
          <textarea id="chat-input" ref="input" v-model="draft" class="chat-input" rows="1"
            :placeholder="$t('chat.placeholder')" :disabled="loading || failed" @input="autosize"
            @keydown.enter="onEnter"></textarea>
          <button class="chat-send" type="submit" :class="{ 'is-off': !sendable }" :aria-disabled="String(!sendable)"
            :aria-label="$t('chat.send')" :title="$t('chat.send')">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"
              stroke-linejoin="round" aria-hidden="true"><path d="M12 19V5M5 12l7-7 7 7" /></svg>
          </button>
        </div>
        <p v-if="showCounter" class="chat-counter" :class="{ 'is-over': draftRunes > maxLength }">
          {{ formatNumber(draftRunes) }} / {{ formatNumber(maxLength) }}
        </p>
      </form>
    </div>
  </main>
</template>

<script>
import { nextTick } from 'vue';
import { getChatMessages, getSeasons, postChatMessage } from '@/services/api';
import { resolveActiveGroup, setActiveGroupId } from '@/services/activeGroup';
import { i18n } from '@/i18n';
import { formatNumber } from '@/services/intl';
import {
  CHAT_COUNTER_FROM, CHAT_MAX_LENGTH, buildThread, canSend, currentPlayerId, firstUnreadAfter,
  formatDayLabel, formatMessageTime, isDeletedAccount, mergeMessages, trimmedRunes,
  applyStreamMessage, latestRevision,
} from '@/services/chatThread';
import { createChatStream } from '@/services/chatStream';
import { markChatRead, readMarker } from '@/services/chatUnread';

const NEAR_BOTTOM_PX = 80;
const BANNER_DELAY_MS = 3000;
const MARK_READ_DELAY_MS = 500;

let nextLocalId = 1;

// The API's own error text only when it is one of its known codes
// (chat_message_too_long, rate_limited...), never a raw server message.
function knownErrorText(error) {
  const data = error?.response?.data;
  const code = data?.code;
  if (typeof code !== 'string' || !i18n.global.te(`apiError.${code}`, 'en')) return '';
  const params = data.params && typeof data.params === 'object' ? data.params : {};
  return i18n.global.t(`apiError.${code}`, params);
}

export default {
  name: 'ChatV2',
  inject: {
    v2Context: { default: () => ({}) },
  },
  data() {
    return {
      loading: true,
      failed: false,
      groupId: '',
      groupName: '',
      myId: '',
      messages: [],
      hasMore: false,
      loadingEarlier: false,
      pending: [],
      draft: '',
      firstUnreadId: 0,
      latestCount: 0,
      atBottom: true,
      ready: false,
      streamState: 'closed',
      showReconnecting: false,
      limitedText: '',
      keyboardInset: 0,
      viewportHeight: 0,
      maxLength: CHAT_MAX_LENGTH,
    };
  },
  computed: {
    rows() {
      return buildThread(this.messages, { myId: this.myId, firstUnreadId: this.firstUnreadId, pending: this.pending });
    },
    isEmpty() {
      return !this.loading && !this.failed && this.messages.length === 0 && this.pending.length === 0;
    },
    draftRunes() {
      return trimmedRunes(this.draft);
    },
    sendable() {
      return !this.loading && canSend(this.draft);
    },
    showCounter() {
      return this.draftRunes >= CHAT_COUNTER_FROM;
    },
    lastId() {
      return this.messages.length ? this.messages[this.messages.length - 1].id : 0;
    },
    viewportStyle() {
      const style = { '--chat-kb': `${this.keyboardInset}px` };
      if (this.viewportHeight) style['--chat-vh'] = `${this.viewportHeight}px`;
      return style;
    },
  },
  created() {
    this.myId = currentPlayerId();
    this.sendQueue = Promise.resolve();
    this.load();
  },
  mounted() {
    window.addEventListener('scroll', this.onScroll, { passive: true });
    document.addEventListener('visibilitychange', this.onVisibility);
    if (window.visualViewport) {
      window.visualViewport.addEventListener('resize', this.onViewport);
      window.visualViewport.addEventListener('scroll', this.onViewport);
    }
    if (typeof IntersectionObserver === 'function' && this.$refs.sentinel) {
      this.observer = new IntersectionObserver((entries) => {
        if (entries.some((entry) => entry.isIntersecting)) this.loadEarlier();
      });
      this.observer.observe(this.$refs.sentinel);
    }
  },
  beforeUnmount() {
    window.removeEventListener('scroll', this.onScroll);
    document.removeEventListener('visibilitychange', this.onVisibility);
    if (window.visualViewport) {
      window.visualViewport.removeEventListener('resize', this.onViewport);
      window.visualViewport.removeEventListener('scroll', this.onViewport);
    }
    if (this.observer) this.observer.disconnect();
    if (this.stream) this.stream.stop();
    clearTimeout(this.bannerTimer);
    clearTimeout(this.readTimer);
    if (!this.v2Context) return;
    this.v2Context.chatTitle = '';
    this.v2Context.chatSub = '';
  },
  methods: {
    formatNumber,
    dayLabel(date) {
      return formatDayLabel(date);
    },
    timeLabel(value) {
      return formatMessageTime(value);
    },
    authorLabel(name) {
      return isDeletedAccount(name) ? this.$t('chat.deletedAccount') : name;
    },
    lastItem(row) {
      return row.items[row.items.length - 1];
    },
    async load() {
      this.loading = true;
      this.failed = false;
      this.ready = false;
      try {
        const { groups, activeGroupId } = await resolveActiveGroup();
        let groupId = activeGroupId || '';
        // `?group=<id>` (a future notification link) switches the active
        // group first, when it is one of mine.
        const wanted = this.$route.query.group;
        if (wanted && groups.some((group) => group.id === wanted)) {
          setActiveGroupId(wanted);
          groupId = wanted;
        }
        if (wanted) this.$router.replace({ path: '/chat' });
        if (!groupId) {
          this.$router.replace('/');
          return;
        }
        this.groupId = groupId;
        const group = groups.find((item) => item.id === groupId);
        this.groupName = group ? group.name : '';
        const seasons = await getSeasons(groupId).catch(() => []);
        const seasonList = Array.isArray(seasons) ? seasons : [];
        const pinned = sessionStorage.getItem('calciotto-v2-season');
        const season = pinned && seasonList.includes(pinned) ? pinned : (seasonList[seasonList.length - 1] || '');
        if (this.v2Context) {
          this.v2Context.groups = groups;
          this.v2Context.seasons = seasonList;
          this.v2Context.groupId = groupId;
          this.v2Context.season = season;
          this.v2Context.hide = false;
          this.v2Context.chatTitle = this.groupName;
          this.v2Context.chatSub = this.$t('chat.label');
          this.v2Context.onGroup = (id) => {
            setActiveGroupId(id);
            window.location.reload();
          };
          this.v2Context.onSeason = (next) => {
            sessionStorage.setItem('calciotto-v2-season', next);
            this.v2Context.season = next;
          };
        }
        // History first, then the stream resuming after its newest id: the
        // server subscribes before reading what was missed, so a message
        // posted in between arrives through the catch-up. Starting both at
        // once would race (the history could be read before the stream is
        // subscribed, losing a message for good).
        const page = await getChatMessages(groupId);
        this.messages = mergeMessages(this.messages, page.messages);
        this.hasMore = page.hasMore;
        this.startStream();
        this.firstUnreadId = firstUnreadAfter(this.messages, readMarker(groupId), this.myId);
        this.loading = false;
        await nextTick();
        this.scrollToStart();
        this.ready = true;
        this.scheduleMarkRead();
        this.checkSentinel();
      } catch (error) {
        if (error?.response?.status === 403) {
          this.$router.replace('/');
          return;
        }
        console.error(error);
        this.failed = true;
        this.loading = false;
      }
    },
    startStream() {
      if (this.stream) this.stream.stop();
      this.limitedText = '';
      this.stream = createChatStream(this.groupId, {
        lastRevision: () => latestRevision(this.messages),
        onMessage: this.onStreamMessage,
        onReset: this.reloadLatest,
        onState: this.onStreamState,
      });
      this.stream.start();
    },
    restartStream() {
      this.startStream();
    },
    onStreamState(state) {
      this.streamState = state;
      if (state === 'down' || state === 'connecting') {
        if (!this.bannerTimer && state === 'down') {
          this.bannerTimer = setTimeout(() => {
            this.bannerTimer = null;
            if (this.streamState !== 'open' && this.streamState !== 'closed') this.showReconnecting = true;
          }, BANNER_DELAY_MS);
        }
        return;
      }
      clearTimeout(this.bannerTimer);
      this.bannerTimer = null;
      this.showReconnecting = false;
      if (state === 'denied') this.$router.replace('/');
      if (state === 'limited') this.limitedText = this.$t('apiError.chat_too_many_streams');
    },
    async onStreamMessage(entry) {
      const wasAtBottom = this.isNearBottom();
      const { messages, outcome } = applyStreamMessage(this.messages, entry);
      if (outcome === 'ignored') return;
      if (outcome === 'changed') {
        this.messages = messages;
        return;
      }
      if (entry.author_id === this.myId) {
        // My own message, delivered before its POST answered: it confirms
        // the oldest pending one with the same text.
        const index = this.pending.findIndex((item) => item.status === 'sending' && item.text.trim() === entry.text);
        if (index >= 0) this.pending.splice(index, 1);
      }
      this.messages = messages;
      await nextTick();
      if (wasAtBottom || entry.author_id === this.myId) {
        this.scrollToBottom(false);
        this.scheduleMarkRead();
      } else if (entry.author_id !== this.myId) {
        this.latestCount += 1;
      }
    },
    async reloadLatest() {
      try {
        const page = await getChatMessages(this.groupId);
        // Keep what the stream delivered while the page was loading: only
        // messages newer than the page (or all of them, for an empty page).
        const newest = page.messages.length ? page.messages[page.messages.length - 1].id : 0;
        this.messages = mergeMessages(page.messages, this.messages.filter((message) => message.id > newest));
        this.hasMore = page.hasMore;
        await nextTick();
        this.scrollToBottom(false);
      } catch {
        // The next reconnection resumes from the last id held.
      }
    },
    async loadEarlier() {
      if (!this.ready || !this.hasMore || this.loadingEarlier || !this.messages.length) return;
      this.loadingEarlier = true;
      const before = document.documentElement.scrollHeight;
      let loaded = false;
      try {
        const page = await getChatMessages(this.groupId, this.messages[0].id);
        this.messages = mergeMessages(this.messages, page.messages);
        this.hasMore = page.hasMore;
        loaded = true;
      } catch {
        // Scrolling back to the top tries again.
      } finally {
        this.loadingEarlier = false;
      }
      await nextTick();
      // Keep the reading position (overflow-anchor is not reliable on iOS).
      window.scrollBy(0, document.documentElement.scrollHeight - before);
      if (loaded) this.checkSentinel();
    },
    // The observer only reports changes: a thread shorter than the screen
    // keeps the sentinel visible, so look again once the page is ready.
    checkSentinel() {
      const sentinel = this.$refs.sentinel;
      if (!sentinel || !sentinel.getBoundingClientRect) return;
      const { top, bottom } = sentinel.getBoundingClientRect();
      if (bottom >= 0 && top <= window.innerHeight) this.loadEarlier();
    },
    isNearBottom() {
      const doc = document.documentElement;
      return window.innerHeight + window.scrollY >= doc.scrollHeight - NEAR_BOTTOM_PX;
    },
    onScroll() {
      this.atBottom = this.isNearBottom();
      if (window.scrollY < 200) this.loadEarlier();
      if (this.atBottom) {
        this.latestCount = 0;
        this.scheduleMarkRead();
      }
    },
    scrollToStart() {
      const line = Array.isArray(this.$refs.newLine) ? this.$refs.newLine[0] : this.$refs.newLine;
      if (line && line.scrollIntoView) {
        line.scrollIntoView({ block: 'center' });
      } else {
        this.scrollToBottom(false);
      }
      this.atBottom = this.isNearBottom();
    },
    scrollToBottom(smooth) {
      const reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
      window.scrollTo({ top: document.documentElement.scrollHeight, behavior: smooth && !reduce ? 'smooth' : 'auto' });
      this.atBottom = true;
      this.latestCount = 0;
    },
    // The read marker moves when the bottom of the thread is on screen and
    // the page is in the foreground.
    scheduleMarkRead() {
      clearTimeout(this.readTimer);
      this.readTimer = setTimeout(() => {
        if (document.visibilityState === 'hidden' || !this.isNearBottom()) return;
        if (this.lastId) markChatRead(this.groupId, this.lastId);
      }, MARK_READ_DELAY_MS);
    },
    onVisibility() {
      if (document.visibilityState === 'visible') this.scheduleMarkRead();
    },
    // The phone keyboard: Chrome Android and iOS shrink the visual viewport
    // only, so the composer is lifted by the part the keyboard covers.
    onViewport() {
      const viewport = window.visualViewport;
      if (!viewport) return;
      const stick = this.isNearBottom();
      this.viewportHeight = Math.round(viewport.height);
      this.keyboardInset = Math.max(0, Math.round(window.innerHeight - viewport.height - viewport.offsetTop));
      if (stick) nextTick(() => this.scrollToBottom(false));
    },
    autosize() {
      const input = this.$refs.input;
      if (!input) return;
      input.style.height = 'auto';
      input.style.height = `${Math.min(input.scrollHeight, 140)}px`;
    },
    onEnter(event) {
      // A computer: Enter sends, Shift+Enter is a new line. A phone: Enter
      // is a new line, only the button sends.
      const coarse = window.matchMedia && window.matchMedia('(pointer: coarse)').matches;
      if (coarse || event.shiftKey || event.isComposing) return;
      event.preventDefault();
      this.submit();
    },
    submit() {
      if (!this.sendable) return;
      const item = {
        localId: `local-${nextLocalId++}`,
        text: this.draft.trim(),
        created_at: new Date().toISOString(),
        status: 'sending',
        error: '',
      };
      this.pending.push(item);
      this.draft = '';
      nextTick(() => {
        this.autosize();
        this.scrollToBottom(false);
      });
      this.enqueue(item);
    },
    // One player's messages go out one after the other, in order.
    enqueue(item) {
      this.sendQueue = this.sendQueue.then(() => this.send(item));
    },
    async send(item) {
      if (!this.pending.includes(item)) return;
      try {
        const entry = await postChatMessage(this.groupId, item.text);
        const index = this.pending.indexOf(item);
        if (index >= 0) this.pending.splice(index, 1);
        if (entry && entry.id) this.messages = mergeMessages(this.messages, [entry]);
        await nextTick();
        this.scheduleMarkRead();
      } catch (error) {
        const current = this.pending.find((pending) => pending.localId === item.localId);
        if (current) {
          current.status = 'failed';
          current.error = knownErrorText(error);
        }
      }
    },
    retry(item) {
      item.status = 'sending';
      item.error = '';
      this.enqueue(item);
    },
    discard(item) {
      const index = this.pending.indexOf(item);
      if (index >= 0) this.pending.splice(index, 1);
    },
  },
};
</script>

<style>
/* Group chat page (ChatV2.vue). Everything under .design-v2; tokens only. */
.design-v2 .chat-page{--chat-pad:12px;display:flex;flex-direction:column;width:100%;max-width:752px;margin:0 auto;padding:0;min-height:calc(100dvh - var(--v2-topbar-h) - 1px);}
.design-v2 .chat-head{display:none;}
.design-v2 .chat-card{position:relative;display:flex;flex-direction:column;flex:1;}
.design-v2 .chat-thread{flex:1;padding:12px var(--chat-pad) 8px;}
.design-v2 .chat-sentinel{height:1px;}
.design-v2 .chat-day{display:flex;align-items:center;gap:12px;margin:20px 0 12px;font:400 11px/1.2 var(--v2-font-label);letter-spacing:0.12em;text-transform:uppercase;color:var(--v2-text-muted);}
.design-v2 .chat-day::before,.design-v2 .chat-day::after{content:"";flex:1;height:1px;background:var(--v2-rule);}
.design-v2 .chat-day.is-new{color:var(--chat-accent-text);}
.design-v2 .chat-day.is-new::before,.design-v2 .chat-day.is-new::after{background:var(--chat-accent-text);opacity:0.5;}
.design-v2 .chat-group{display:flex;flex-direction:column;gap:2px;margin:0 0 10px;}
.design-v2 .chat-group.is-other{align-items:flex-start;}
.design-v2 .chat-group.is-mine{align-items:flex-end;}
.design-v2 .chat-who{font:600 13px/1.2 var(--v2-font-body);margin:0 0 4px 40px;color:var(--v2-text);overflow-wrap:anywhere;}
.design-v2 .chat-line{display:flex;align-items:flex-end;gap:8px;max-width:100%;width:100%;}
.design-v2 .chat-group.is-mine .chat-line{justify-content:flex-end;}
.design-v2 .chat-avatar{flex:none;width:32px;height:32px;border-radius:50%;background:var(--v2-surface-2);color:var(--v2-text);font:700 11px/32px var(--v2-font-label);text-align:center;}
.design-v2 .chat-avatar.is-blank{background:none;}
.design-v2 .chat-bubble{max-width:78%;min-height:44px;padding:11px 14px;margin:0;font:400 15px/1.4 var(--v2-font-body);border-radius:16px;background:var(--v2-surface);border:1px solid var(--v2-rule);color:var(--v2-text);overflow-wrap:anywhere;white-space:pre-wrap;}
.design-v2 .chat-group.is-mine .chat-bubble{background:var(--v2-accent);color:var(--v2-on-accent);border-color:var(--v2-accent);}
.design-v2 .chat-group.is-other .chat-bubble:not(.is-first){border-top-left-radius:4px;}
.design-v2 .chat-group.is-other .chat-bubble:not(.is-last){border-bottom-left-radius:4px;}
.design-v2 .chat-group.is-mine .chat-bubble:not(.is-first){border-top-right-radius:4px;}
.design-v2 .chat-group.is-mine .chat-bubble:not(.is-last){border-bottom-right-radius:4px;}
.design-v2 .chat-line.is-sending .chat-bubble{opacity:0.9;}
.design-v2 .chat-line.is-failed .chat-bubble{background:var(--v2-surface);border-color:var(--v2-danger);color:var(--v2-text);}
.design-v2 .chat-time{font:400 11px/1 var(--v2-font-label);letter-spacing:0.04em;color:var(--v2-text-muted);margin:4px 0 0 40px;}
.design-v2 .chat-group.is-mine .chat-time{margin:4px 2px 0 0;}
.design-v2 .chat-failed{display:flex;flex-wrap:wrap;align-items:center;justify-content:flex-end;gap:8px;margin:4px 2px 0 0;font:400 11px/1.3 var(--v2-font-label);letter-spacing:0.04em;text-transform:uppercase;color:var(--v2-danger);}
/* The two buttons wrap together, under the note, when the line is too narrow (de at 320px). */
.design-v2 .chat-failed-actions{display:flex;gap:8px;}
.design-v2 .chat-failed-btn{min-height:44px;padding:0 12px;border:1px solid var(--v2-danger);border-radius:8px;color:var(--v2-danger);font:700 11px/1 var(--v2-font-label);letter-spacing:0.06em;text-transform:uppercase;}
.design-v2 .chat-failed-error{flex-basis:100%;text-align:right;text-transform:none;letter-spacing:0;font:400 13px/1.3 var(--v2-font-body);}
.design-v2 .chat-skels{padding:8px 0;}
.design-v2 .chat-skel{height:44px;border-radius:16px;background:var(--v2-skel);width:62%;margin-bottom:6px;animation:pulse 1.2s ease-in-out infinite;}
.design-v2 .chat-skel.is-mine{margin-left:auto;width:48%;}
.design-v2 .chat-empty{display:flex;flex-direction:column;align-items:center;text-align:center;padding:72px 12px 24px;gap:12px;}
.design-v2 .chat-empty-icon{width:72px;height:72px;border:1px solid var(--v2-outline);border-radius:50%;display:flex;align-items:center;justify-content:center;color:var(--v2-text-muted);}
.design-v2 .chat-empty-icon svg{width:32px;height:32px;}
.design-v2 .chat-empty h2{font:800 34px/1 var(--v2-font-display);text-transform:uppercase;margin-top:6px;}
.design-v2 .chat-empty p:not(.label){color:var(--v2-text-muted);max-width:34ch;font-size:15px;}
.design-v2 .chat-composer{position:sticky;bottom:var(--chat-kb, 0px);z-index:15;background:var(--v2-bg);border-top:1px solid var(--v2-rule);padding:8px 12px calc(8px + env(safe-area-inset-bottom, 0px));}
.design-v2 .chat-composer-in{display:flex;gap:8px;align-items:flex-end;}
.design-v2 .chat-input{flex:1;min-width:0;min-height:44px;max-height:140px;resize:none;border:1px solid var(--v2-outline);border-radius:8px;background:var(--v2-surface);padding:9px 14px;font:400 16px/24px var(--v2-font-body);color:var(--v2-text);overflow-y:auto;}
.design-v2 .chat-input::placeholder{color:var(--v2-text-muted);opacity:1;}
.design-v2 .chat-input:focus-visible,.design-v2 .chat-send:focus-visible,.design-v2 .chat-failed-btn:focus-visible,.design-v2 .chat-latest:focus-visible{outline:2px solid var(--chat-accent-text);outline-offset:2px;}
.design-v2 .chat-send{width:44px;height:44px;flex:none;border-radius:8px;background:var(--v2-accent);color:var(--v2-on-accent);display:flex;align-items:center;justify-content:center;}
.design-v2 .chat-send svg{width:22px;height:22px;}
.design-v2 .chat-send.is-off{background:var(--v2-surface-2);color:var(--v2-text-muted);cursor:default;}
.design-v2 .chat-counter{margin:6px 52px 0 0;text-align:right;font:400 11px/1 var(--v2-font-label);color:var(--v2-text-muted);}
.design-v2 .chat-counter.is-over{color:var(--v2-danger);}
.design-v2 .chat-latest{position:fixed;right:16px;bottom:calc(76px + var(--chat-kb, 0px));z-index:16;display:flex;align-items:center;gap:8px;min-height:44px;padding:0 14px;border-radius:22px;background:var(--v2-surface-2);border:1px solid var(--v2-outline);color:var(--v2-text);font:700 11px/1 var(--v2-font-label);letter-spacing:0.08em;text-transform:uppercase;}
.design-v2 .chat-latest b{background:var(--v2-accent);color:var(--v2-on-accent);border-radius:9px;min-width:18px;height:18px;line-height:18px;text-align:center;padding:0 5px;}
.design-v2 .chat-banner{position:sticky;top:var(--v2-topbar-h);z-index:16;display:flex;align-items:center;gap:10px;min-height:44px;margin:8px 12px 0;padding:0 14px;border-radius:8px;background:var(--v2-surface-2);font:400 11px/1.3 var(--v2-font-label);letter-spacing:0.06em;text-transform:uppercase;}
.design-v2 .chat-banner i{width:8px;height:8px;border-radius:50%;background:var(--v2-accent);flex:none;}
.design-v2 .chat-banner.is-error{justify-content:space-between;color:var(--v2-danger);}
.design-v2 .chat-state{padding:48px 20px;}
@media (prefers-reduced-motion: reduce){.design-v2 .chat-skel{animation:none;}}
@media(min-width:900px){
  .design-v2 .chat-page{--chat-pad:24px;padding:32px 16px 56px;min-height:0;}
  .design-v2 .chat-head{display:block;padding:0 4px 20px;}
  .design-v2 .chat-head h1{font:800 44px/0.95 var(--v2-font-display);text-transform:uppercase;margin-top:6px;overflow-wrap:anywhere;}
  .design-v2 .chat-intro{color:var(--v2-text-muted);font-size:15px;margin-top:8px;}
  .design-v2 .chat-card{border:1px solid var(--v2-rule);border-radius:8px;background:var(--v2-bg);flex:none;}
  .design-v2 .chat-thread{padding:8px 24px;}
  .design-v2 .chat-composer{border-radius:0 0 8px 8px;padding:12px 16px;}
  .design-v2 .chat-bubble{max-width:68%;}
  .design-v2 .chat-latest{position:absolute;right:16px;bottom:calc(100% + 12px);}
  .design-v2 .chat-banner{margin:0 0 12px;}
  .design-v2 .chat-state{padding:24px 4px;}
}
</style>
