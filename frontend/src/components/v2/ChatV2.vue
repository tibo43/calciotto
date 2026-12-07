<template>
  <main class="chat-page" :style="viewportStyle">
    <div v-if="showReconnecting" class="chat-banner" role="status">
      <i aria-hidden="true"></i>{{ $t('chat.reconnecting') }}
    </div>
    <div v-if="limitedText" class="chat-banner is-error" role="alert">
      <span>{{ limitedText }}</span>
      <button class="btn btn-ghost" type="button" @click="restartStream">{{ $t('common.tryAgain') }}</button>
    </div>
    <div v-if="notice" class="chat-banner" :class="{ 'is-error': notice.error }" :role="notice.error ? 'alert' : 'status'">
      <span>{{ notice.text }}</span>
    </div>

    <header class="chat-head">
      <div class="chat-head-text">
        <div class="chat-title-row">
          <h1>{{ $t('chat.label') }}</h1>
          <p v-if="presenceLabel" class="chat-presence"><i class="chat-dot" aria-hidden="true"></i>{{ presenceLabel }}</p>
        </div>
        <p class="chat-intro">{{ $t('chat.webIntro') }}</p>
      </div>
      <ChatHeaderTools v-if="!failed" class="chat-web-only" :muted="muted" :disabled="loading" @search="searchOpen = true" @mute="toggleMute" />
    </header>

    <section v-if="failed" class="state chat-state">
      <h1>{{ $t('chat.loadError') }}</h1>
      <button class="btn" type="button" @click="load">{{ $t('common.tryAgain') }}</button>
    </section>

    <div v-else class="chat-card">
      <button v-if="currentPin" class="chat-pin" type="button" @click="openPin">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 4h6l-1 5 3 3v2H7v-2l3-3-1-5zM12 14v6" /></svg>
        <span class="chat-pin-body">
          <b>{{ $t('chat.pinned') }}<template v-if="pinned.length > 1"> · {{ $t('chat.pinnedCount', { i: formatNumber(pinPosition), n: formatNumber(pinned.length) }) }}</template></b>
          <span>{{ currentPin.gif ? $t('chat.gif.label') : currentPin.text }}</span>
        </span>
      </button>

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
              <span v-if="!row.mine" class="chat-avatar"
                :class="{ 'is-blank': index !== row.items.length - 1, 'is-online': index === row.items.length - 1 && isOnline(row.authorId) }"
                aria-hidden="true">{{ index === row.items.length - 1 ? row.initials : '' }}</span>
              <ChatMessage :message="item" :my-id="myId" :author-name="authorLabel(row.authorName)" :members="members"
                :first="index === 0" :last="index === row.items.length - 1" :highlighted="item.id === highlightId"
                :quick-open="Boolean(item.id) && item.id === quickId" :quick-variant="quickVariant" :quick-focus="quickFocus" :quick-nonce="quickNonce"
                @menu="openMenu" @react="toggleReaction" @reactors="openReactors" @jump="jumpTo" @reply="startReply"
                @quick="openQuick" @quick-close="closeQuick" @peek="peek" @unpeek="unpeek" />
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

      <ChatComposer ref="composer" v-model="draft" :disabled="loading || failed" :sendable="sendable" :max-length="maxLength"
        :context="composerContext" :members="members" :my-id="myId" @submit="submit" @cancel-context="cancelContext"
        @typing="onDraftTyping" @gif="sendGif">
        <template #above>
          <!-- Inside the sticky composer so that, from 900px, it can sit at the
               bottom right of the card instead of the viewport. -->
          <button v-if="showLatest" class="chat-latest" type="button" @click="goToLatest">
            {{ $t('chat.latest') }} <b v-if="latestCount > 0">{{ latestCount }}</b>
          </button>
          <p v-if="typingLabel" class="chat-typing" aria-live="polite"><span class="chat-typing-dots" aria-hidden="true"><i></i><i></i><i></i></span>{{ typingLabel }}</p>
        </template>
      </ChatComposer>
    </div>

    <!-- Under the touch bar: it darkens the page, the message and the bar stay above (z-index 41, 42). -->
    <div v-if="quickMessage && quickVariant === 'touch'" class="chat-quick-backdrop" @pointerdown.prevent="closeQuick"
      @touchmove.prevent @wheel.prevent @contextmenu.prevent></div>
    <ChatMessageMenu v-if="menuMessage" :message="menuMessage" :my-id="myId" :is-admin="isAdmin" @close="menuId = 0"
      @react="(reaction) => toggleReaction(menuMessage, reaction)" @reply="startReply(menuMessage)" @copy="copyText(menuMessage)"
      @edit="startEdit(menuMessage)" @pin="(on) => setPinned(menuMessage, on)" @delete="removeMessage(menuMessage)" />
    <ChatReactorsSheet v-if="reactorsMessage" :message="reactorsMessage" :my-id="myId" :name-of="nameOf"
      @close="reactorsId = 0" />
    <ChatSearch v-if="searchOpen" :group-id="groupId" :my-id="myId" @close="searchOpen = false" @jump="jumpFromSearch" />
  </main>
</template>

<script>
import { nextTick } from 'vue';
import {
  deleteChatMessage, editChatMessage, getChatMessages, getChatMute, getGroupMembers, getPinnedChatMessages, getSeasons,
  pinChatMessage, postChatMessage, reactToChatMessage, removeChatReaction, sendChatTyping, setChatMute, unpinChatMessage,
} from '@/services/api';
import { resolveActiveGroup, setActiveGroupId } from '@/services/activeGroup';
import { formatNumber } from '@/services/intl';
import {
  CHAT_MAX_LENGTH, CHAT_TYPING_SEND_EVERY_MS, CHAT_TYPING_SHOWN_MS, buildThread, canSend, currentPlayerId,
  firstUnreadAfter, formatDayLabel, formatMessageTime, isDeleted, isDeletedAccount, mergeMessages, mentionsInText,
  myReaction, applyStreamMessage, latestRevision,
} from '@/services/chatThread';
import { createChatStream } from '@/services/chatStream';
import { chatUnread, markChatRead, readMarker } from '@/services/chatUnread';
import { apiErrorText } from '@/services/chatErrors';
import ChatComposer from './ChatComposer.vue';
import ChatHeaderTools from './ChatHeaderTools.vue';
import ChatMessage from './ChatMessage.vue';
import ChatMessageMenu from './ChatMessageMenu.vue';
import ChatReactorsSheet from './ChatReactorsSheet.vue';
import ChatSearch from './ChatSearch.vue';

const NEAR_BOTTOM_PX = 80;
const BANNER_DELAY_MS = 3000;
const MARK_READ_DELAY_MS = 500;
const NOTICE_MS = 4000;
const HIGHLIGHT_MS = 2200;
const PEEK_OPEN_MS = 300;
const PEEK_CLOSE_MS = 200;
const QUICK_SETTLE_MS = 300;

let nextLocalId = 1;

export default {
  name: 'ChatV2',
  components: { ChatComposer, ChatHeaderTools, ChatMessage, ChatMessageMenu, ChatReactorsSheet, ChatSearch },
  inject: {
    v2Context: { default: () => ({}) },
    // ChatHost's: a fresh chat page on another group, without a reload.
    switchChatGroup: { default: null },
  },
  data() {
    return {
      chatUnread,
      groups: [],
      loading: true,
      failed: false,
      groupId: '',
      groupName: '',
      myId: '',
      isAdmin: false,
      members: [],
      messages: [],
      hasMore: false,
      // The window was opened away from the latest messages (a jump): newer
      // ones exist below it, and the stream's new messages wait for "Latest".
      hasNewer: false,
      loadingEarlier: false,
      loadingNewer: false,
      pending: [],
      draft: '',
      composerContext: null,
      firstUnreadId: 0,
      latestCount: 0,
      atBottom: true,
      ready: false,
      streamState: 'closed',
      showReconnecting: false,
      limitedText: '',
      notice: null,
      keyboardInset: 0,
      viewportHeight: 0,
      maxLength: CHAT_MAX_LENGTH,
      online: [],
      typing: {},
      pinned: [],
      pinIndex: 0,
      muted: false,
      menuId: 0,
      quickId: 0,
      quickVariant: 'touch',
      quickFocus: false,
      quickNonce: 0,
      reactorsId: 0,
      searchOpen: false,
      highlightId: 0,
    };
  },
  computed: {
    rows() {
      return buildThread(this.messages, { myId: this.myId, firstUnreadId: this.firstUnreadId, pending: this.pending });
    },
    isEmpty() {
      return !this.loading && !this.failed && this.messages.length === 0 && this.pending.length === 0;
    },
    sendable() {
      return !this.loading && canSend(this.draft);
    },
    lastId() {
      return this.messages.length ? this.messages[this.messages.length - 1].id : 0;
    },
    showLatest() {
      return this.hasNewer || (this.latestCount > 0 && !this.atBottom);
    },
    menuMessage() {
      return this.menuId ? this.messages.find((message) => message.id === this.menuId) || null : null;
    },
    quickMessage() {
      return this.quickId ? this.messages.find((message) => message.id === this.quickId && !isDeleted(message)) || null : null;
    },
    reactorsMessage() {
      return this.reactorsId ? this.messages.find((message) => message.id === this.reactorsId) || null : null;
    },
    othersOnline() {
      return this.online.filter((id) => id !== this.myId);
    },
    presenceLabel() {
      const names = this.othersOnline.map((id) => this.nameOf(id));
      if (names.length === 0) return '';
      if (names.length <= 2) return this.$t('chat.onlineNames', { names: this.listOf(names) });
      return this.$t('chat.onlineCount', { n: formatNumber(names.length) });
    },
    typingLabel() {
      const names = Object.keys(this.typing).filter((id) => id !== this.myId).map((id) => this.nameOf(id));
      if (names.length === 0) return '';
      if (names.length === 1) return this.$t('chat.typingOne', { name: names[0] });
      if (names.length === 2) return this.$t('chat.typingTwo', { a: names[0], b: names[1] });
      return this.$t('chat.typingMany');
    },
    currentPin() {
      return this.pinned.length ? this.pinned[this.pinIndex % this.pinned.length] : null;
    },
    pinPosition() {
      return this.pinned.length ? (this.pinIndex % this.pinned.length) + 1 : 0;
    },
    viewportStyle() {
      const style = { '--chat-kb': `${this.keyboardInset}px` };
      if (this.viewportHeight) style['--chat-vh'] = `${this.viewportHeight}px`;
      return style;
    },
  },
  watch: {
    // Its message is gone (deleted, or out of the window): so is the bar.
    quickMessage(message) {
      if (!message && this.quickId) this.closeQuick();
    },
    quickId(id) {
      if (id) {
        document.addEventListener('keydown', this.onQuickKey);
        window.addEventListener('resize', this.closeQuick);
      } else {
        document.removeEventListener('keydown', this.onQuickKey);
        window.removeEventListener('resize', this.closeQuick);
      }
    },
    // The phone header (App.vue) draws the same two buttons from v2Context.
    muted(value) {
      if (this.v2Context && this.v2Context.chatTools) this.v2Context.chatTools.muted = value;
    },
    loading(value) {
      if (this.v2Context && this.v2Context.chatTools) this.v2Context.chatTools.disabled = value;
    },
  },
  created() {
    this.myId = currentPlayerId();
    this.sendQueue = Promise.resolve();
    this.typingTimers = {};
    this.lastTypingSent = 0;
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
    document.removeEventListener('keydown', this.onQuickKey);
    window.removeEventListener('resize', this.closeQuick);
    clearTimeout(this.peekTimer);
    clearTimeout(this.unpeekTimer);
    if (this.observer) this.observer.disconnect();
    if (this.stream) this.stream.stop();
    clearTimeout(this.bannerTimer);
    clearTimeout(this.readTimer);
    clearTimeout(this.noticeTimer);
    clearTimeout(this.highlightTimer);
    Object.values(this.typingTimers).forEach(clearTimeout);
    if (!this.v2Context) return;
    this.v2Context.chatTools = null;
  },
  methods: {
    formatNumber,
    // Another group in the Agora: it becomes the active group, for the
    // whole app (see ChatHost).
    switchGroup(id) {
      if (!id || id === this.groupId) return;
      if (this.switchChatGroup) {
        this.switchChatGroup(id);
        return;
      }
      setActiveGroupId(id);
      window.location.reload();
    },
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
    listOf(names) {
      try {
        return new Intl.ListFormat(this.$i18n.locale, { style: 'long', type: 'conjunction' }).format(names);
      } catch {
        return names.join(', ');
      }
    },
    // A member's name; someone who left keeps the name their messages carry.
    nameOf(id) {
      const member = this.members.find((item) => item.id === id);
      if (member) return member.name;
      const message = [...this.messages].reverse().find((item) => item.author_id === id);
      return message ? this.authorLabel(message.author_name) : this.$t('chat.someone');
    },
    isOnline(id) {
      return Boolean(id) && this.online.includes(id);
    },
    showNotice(text, error = false) {
      clearTimeout(this.noticeTimer);
      this.notice = { text, error };
      this.noticeTimer = setTimeout(() => { this.notice = null; }, NOTICE_MS);
    },
    actionFailed(error) {
      this.showNotice(apiErrorText(error) || this.$t('chat.actionError'), true);
    },
    async load() {
      this.loading = true;
      this.failed = false;
      this.ready = false;
      try {
        const { groups, activeGroupId } = await resolveActiveGroup();
        let groupId = activeGroupId || '';
        // `?group=<id>` (a notification link) switches the active group
        // first, when it is one of mine; `&message=<id>` jumps to a message.
        const wanted = this.$route.query.group;
        const wantedMessage = Number(this.$route.query.message) || 0;
        if (wanted && groups.some((group) => group.id === wanted)) {
          setActiveGroupId(wanted);
          groupId = wanted;
        }
        if (wanted || wantedMessage) this.$router.replace({ path: '/chat' });
        if (!groupId) {
          this.$router.replace('/');
          return;
        }
        this.groupId = groupId;
        this.groups = groups;
        const group = groups.find((item) => item.id === groupId);
        this.groupName = group ? group.name : '';
        this.isAdmin = Boolean(group && group.role === 'admin');
        const seasons = await getSeasons(groupId).catch(() => []);
        const seasonList = Array.isArray(seasons) ? seasons : [];
        const pinnedSeason = sessionStorage.getItem('calciotto-v2-season');
        const season = pinnedSeason && seasonList.includes(pinnedSeason) ? pinnedSeason : (seasonList[seasonList.length - 1] || '');
        if (this.v2Context) {
          this.v2Context.groups = groups;
          this.v2Context.seasons = seasonList;
          this.v2Context.groupId = groupId;
          this.v2Context.season = season;
          // The top bar's group box picks the group here too (no season:
          // the Agora has none); search and mute join it on a phone.
          this.v2Context.chatTools = {
            muted: this.muted,
            disabled: this.loading,
            onSearch: () => { this.searchOpen = true; },
            onMute: () => this.toggleMute(),
          };
          this.v2Context.onGroup = (id) => this.switchGroup(id);
          this.v2Context.onSeason = (next) => {
            sessionStorage.setItem('calciotto-v2-season', next);
            this.v2Context.season = next;
          };
        }
        // History first, then the stream resuming after its highest
        // revision: the server subscribes before reading what changed, so a
        // write in between arrives through the catch-up. Starting both at
        // once would race (the history could be read before the stream is
        // subscribed, losing a message for good).
        const page = await getChatMessages(groupId);
        this.messages = mergeMessages(this.messages, page.messages);
        this.hasMore = page.hasMore;
        this.startStream();
        this.loadExtras();
        this.firstUnreadId = firstUnreadAfter(this.messages, readMarker(groupId), this.myId);
        this.loading = false;
        await nextTick();
        if (wantedMessage) {
          await this.jumpTo(wantedMessage);
        } else {
          this.scrollToStart();
        }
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
    // Members (mentions, names), my mute and the pinned messages: none of
    // them blocks the thread.
    loadExtras() {
      const groupId = this.groupId;
      getGroupMembers(groupId).then((members) => {
        if (groupId !== this.groupId || !Array.isArray(members)) return;
        this.members = members.map((member) => ({ id: member.id, name: member.name })).filter((member) => member.id && member.name);
      }).catch(() => {});
      getChatMute(groupId).then((muted) => { if (groupId === this.groupId) this.muted = muted; }).catch(() => {});
      getPinnedChatMessages(groupId).then((pinned) => { if (groupId === this.groupId) this.pinned = pinned; }).catch(() => {});
    },
    startStream() {
      if (this.stream) this.stream.stop();
      this.limitedText = '';
      this.stream = createChatStream(this.groupId, {
        lastRevision: () => latestRevision(this.messages),
        onMessage: this.onStreamMessage,
        onTyping: this.onTyping,
        onPresence: this.onPresence,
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
      this.trackPin(entry);
      const wasAtBottom = this.isNearBottom();
      const newest = this.lastId;
      const { messages, outcome } = applyStreamMessage(this.messages, entry, { hasNewer: this.hasNewer });
      if (outcome === 'ignored') {
        // A new message below a window opened by a jump: counted on "Latest".
        if (this.hasNewer && entry.id > newest && !isDeleted(entry) && entry.author_id !== this.myId) this.latestCount += 1;
        return;
      }
      if (outcome === 'changed') {
        this.messages = messages;
        return;
      }
      this.stopTyping(entry.author_id);
      if (entry.author_id === this.myId) {
        // My own message, delivered before its POST answered: it confirms
        // the oldest pending one with the same text.
        const gifId = entry.gif ? entry.gif.id : '';
        const index = this.pending.findIndex((item) => item.status === 'sending' && item.text.trim() === entry.text
          && (item.gif ? item.gif.id : '') === gifId);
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
    onTyping(playerId) {
      if (!playerId || playerId === this.myId) return;
      clearTimeout(this.typingTimers[playerId]);
      this.typing = { ...this.typing, [playerId]: true };
      this.typingTimers[playerId] = setTimeout(() => this.stopTyping(playerId), CHAT_TYPING_SHOWN_MS);
    },
    stopTyping(playerId) {
      clearTimeout(this.typingTimers[playerId]);
      delete this.typingTimers[playerId];
      if (!this.typing[playerId]) return;
      const next = { ...this.typing };
      delete next[playerId];
      this.typing = next;
    },
    onPresence(ids) {
      this.online = Array.isArray(ids) ? ids : [];
    },
    // While I type, the others are told at most every few seconds.
    onDraftTyping() {
      if (this.composerContext && this.composerContext.type === 'edit') return;
      const now = Date.now();
      if (now - this.lastTypingSent < CHAT_TYPING_SEND_EVERY_MS) return;
      this.lastTypingSent = now;
      sendChatTyping(this.groupId).catch(() => {});
    },
    // The pinned list follows every version of a message the page sees.
    trackPin(entry) {
      if (!entry || !entry.id) return;
      const others = this.pinned.filter((message) => message.id !== entry.id);
      if (entry.pinned_at && !isDeleted(entry)) {
        this.pinned = [entry, ...others].sort((a, b) => String(b.pinned_at).localeCompare(String(a.pinned_at)));
      } else if (others.length !== this.pinned.length) {
        this.pinned = others;
      }
    },
    // A write's answer: the message in full, at its new revision.
    applyEntry(entry) {
      if (!entry || !entry.id) return;
      this.trackPin(entry);
      const { messages, outcome } = applyStreamMessage(this.messages, entry, { hasNewer: this.hasNewer });
      if (outcome !== 'ignored') this.messages = messages;
    },
    async reloadLatest() {
      try {
        const page = await getChatMessages(this.groupId);
        // Keep what the stream delivered while the page was loading: only
        // messages newer than the page (or all of them, for an empty page).
        const newest = page.messages.length ? page.messages[page.messages.length - 1].id : 0;
        const kept = this.hasNewer ? [] : this.messages.filter((message) => message.id > newest);
        this.messages = mergeMessages(page.messages, kept);
        this.hasMore = page.hasMore;
        this.hasNewer = false;
        this.latestCount = 0;
        await nextTick();
        this.scrollToBottom(false);
      } catch {
        // The next reconnection resumes from the last revision held.
      }
    },
    goToLatest() {
      if (this.hasNewer) {
        this.reloadLatest();
        return;
      }
      this.scrollToBottom(true);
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
    // Scrolling down a window opened by a jump.
    async loadNewer() {
      if (!this.ready || !this.hasNewer || this.loadingNewer || !this.messages.length) return;
      this.loadingNewer = true;
      try {
        const page = await getChatMessages(this.groupId, { after: this.lastId });
        this.messages = mergeMessages(this.messages, page.messages);
        this.hasNewer = page.hasNewer;
        if (!this.hasNewer) this.latestCount = 0;
      } catch {
        // Scrolling down again tries again.
      } finally {
        this.loadingNewer = false;
      }
    },
    messageElement(id) {
      return this.$el && this.$el.querySelector ? this.$el.querySelector(`[data-message-id="${id}"]`) : null;
    },
    highlight(id) {
      clearTimeout(this.highlightTimer);
      this.highlightId = id;
      this.highlightTimer = setTimeout(() => { this.highlightId = 0; }, HIGHLIGHT_MS);
    },
    // Shows a message: scrolls to it when loaded, else opens a window
    // centred on it (search result, quoted original, pinned message, a
    // notification).
    async jumpTo(id) {
      if (!id) return;
      if (!this.messages.some((message) => message.id === id)) {
        try {
          const page = await getChatMessages(this.groupId, { around: id });
          this.messages = page.messages;
          this.hasMore = page.hasMore;
          this.hasNewer = page.hasNewer;
          this.firstUnreadId = 0;
          this.latestCount = 0;
        } catch {
          this.showNotice(this.$t('chat.jumpError'), true);
          return;
        }
      }
      await nextTick();
      const element = this.messageElement(id);
      if (element && element.scrollIntoView) element.scrollIntoView({ block: 'center' });
      this.atBottom = this.isNearBottom();
      this.highlight(id);
    },
    jumpFromSearch(id) {
      this.searchOpen = false;
      this.jumpTo(id);
    },
    openPin() {
      const pin = this.currentPin;
      if (!pin) return;
      this.jumpTo(pin.id);
      if (this.pinned.length > 1) this.pinIndex = (this.pinIndex + 1) % this.pinned.length;
    },
    openMenu(message) {
      if (!message || !message.id || isDeleted(message)) return;
      this.quickId = 0;
      this.menuId = message.id;
    },
    // The quick bar of a message (see ChatQuickBar.vue).
    openQuick(message, { variant = 'touch', focus = false } = {}) {
      if (!message || !message.id || isDeleted(message)) return;
      clearTimeout(this.peekTimer);
      clearTimeout(this.unpeekTimer);
      this.menuId = 0;
      this.quickVariant = variant;
      this.quickFocus = focus;
      this.quickId = message.id;
      this.quickOpenedAt = Date.now();
    },
    closeQuick() {
      clearTimeout(this.peekTimer);
      clearTimeout(this.unpeekTimer);
      this.quickId = 0;
      this.quickFocus = false;
    },
    onQuickKey(event) {
      if (event.key === 'Escape' && this.quickId) this.closeQuick();
    },
    // A mouse over a message opens its bar after PEEK_OPEN_MS, one timer for
    // the page; leaving the message and the bar closes it after
    // PEEK_CLOSE_MS (coming back in time cancels that).
    peek(message) {
      clearTimeout(this.unpeekTimer);
      if (this.quickId === message.id && this.quickVariant === 'pointer') {
        clearTimeout(this.peekTimer);
        return;
      }
      clearTimeout(this.peekTimer);
      this.peekTimer = setTimeout(() => this.openQuick(message, { variant: 'pointer' }), PEEK_OPEN_MS);
    },
    unpeek(message) {
      clearTimeout(this.peekTimer);
      if (this.quickVariant !== 'pointer' || this.quickId !== message.id) return;
      clearTimeout(this.unpeekTimer);
      this.unpeekTimer = setTimeout(() => {
        // A bar opened from the keyboard stays while the focus is in it.
        const root = document.querySelector(`.chat-msg[data-message-id="${message.id}"]`);
        if (root && root.contains(document.activeElement) && this.quickFocus) return;
        if (this.quickId === message.id) this.closeQuick();
      }, PEEK_CLOSE_MS);
    },
    openReactors(message) {
      if (message && message.id) this.reactorsId = message.id;
    },
    async toggleReaction(message, reaction) {
      this.menuId = 0;
      this.quickId = 0;
      if (!message || !message.id) return;
      try {
        const entry = myReaction(message, this.myId) === reaction
          ? await removeChatReaction(this.groupId, message.id)
          : await reactToChatMessage(this.groupId, message.id, reaction);
        this.applyEntry(entry);
      } catch (error) {
        this.actionFailed(error);
      }
    },
    focusComposer() {
      nextTick(() => {
        if (this.$refs.composer) this.$refs.composer.focus();
      });
    },
    startReply(message) {
      this.menuId = 0;
      this.quickId = 0;
      if (!message || !message.id || isDeleted(message)) return;
      if (this.composerContext && this.composerContext.type === 'edit') this.draft = this.savedDraft || '';
      this.composerContext = { type: 'reply', message };
      this.focusComposer();
    },
    startEdit(message) {
      this.menuId = 0;
      if (!this.composerContext || this.composerContext.type !== 'edit') this.savedDraft = this.draft;
      this.composerContext = { type: 'edit', message };
      this.draft = message.text;
      this.focusComposer();
    },
    cancelContext() {
      if (this.composerContext && this.composerContext.type === 'edit') this.draft = this.savedDraft || '';
      this.savedDraft = '';
      this.composerContext = null;
    },
    async copyText(message) {
      this.menuId = 0;
      try {
        await navigator.clipboard.writeText(message.text);
        this.showNotice(this.$t('chat.copied'));
      } catch {
        this.showNotice(this.$t('chat.copyError'), true);
      }
    },
    async setPinned(message, on) {
      this.menuId = 0;
      try {
        this.applyEntry(on ? await pinChatMessage(this.groupId, message.id) : await unpinChatMessage(this.groupId, message.id));
      } catch (error) {
        this.actionFailed(error);
      }
    },
    async removeMessage(message) {
      this.menuId = 0;
      try {
        this.applyEntry(await deleteChatMessage(this.groupId, message.id));
        if (this.composerContext && this.composerContext.message.id === message.id) this.cancelContext();
      } catch (error) {
        this.actionFailed(error);
      }
    },
    async toggleMute() {
      const next = !this.muted;
      this.muted = next;
      try {
        this.muted = await setChatMute(this.groupId, next);
        this.showNotice(this.$t(this.muted ? 'chat.mutedNote' : 'chat.unmutedNote', { group: this.groupName }));
      } catch (error) {
        this.muted = !next;
        this.actionFailed(error);
      }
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
      // A bar just opened by a focus that scrolled its message into view is
      // placed again; any later scroll closes it.
      if (this.quickId) {
        if (Date.now() - this.quickOpenedAt < QUICK_SETTLE_MS) this.quickNonce += 1;
        else this.closeQuick();
      }
      this.atBottom = this.isNearBottom();
      if (window.scrollY < 200) this.loadEarlier();
      if (this.atBottom && this.hasNewer) this.loadNewer();
      if (this.atBottom && !this.hasNewer) {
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
    // The read marker moves when the bottom of the latest messages is on
    // screen and the page is in the foreground.
    scheduleMarkRead() {
      clearTimeout(this.readTimer);
      this.readTimer = setTimeout(() => {
        if (document.visibilityState === 'hidden' || this.hasNewer || !this.isNearBottom()) return;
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
    submit() {
      if (!this.sendable) return;
      if (this.composerContext && this.composerContext.type === 'edit') {
        this.saveEdit();
        return;
      }
      // Writing from a window opened by a jump brings the latest back first.
      if (this.hasNewer) this.reloadLatest();
      const text = this.draft.trim();
      this.queueMessage({ text, mentions: mentionsInText(text, this.members) });
      this.draft = '';
    },
    // A GIF picked in the composer goes out at once, as a message of its
    // own (replying to the message being replied to, if any); the draft
    // stays as it was.
    sendGif(gif) {
      if (this.loading || this.failed || !gif || !gif.id) return;
      if (this.hasNewer) this.reloadLatest();
      this.queueMessage({ text: '', mentions: [], gif: { id: gif.id, width: gif.width, height: gif.height, title: gif.title } });
    },
    queueMessage({ text, mentions, gif = null }) {
      const reply = this.composerContext && this.composerContext.type === 'reply' ? this.composerContext.message : null;
      const item = {
        localId: `local-${nextLocalId++}`,
        text,
        gif,
        created_at: new Date().toISOString(),
        status: 'sending',
        error: '',
        replyToId: reply ? reply.id : 0,
        reply_to: reply ? { id: reply.id, author_id: reply.author_id, author_name: reply.author_name, text: reply.text, gif: Boolean(reply.gif), deleted: false } : null,
        mentions,
      };
      this.pending.push(item);
      this.composerContext = null;
      nextTick(() => this.scrollToBottom(false));
      this.enqueue(item);
    },
    async saveEdit() {
      const message = this.composerContext.message;
      const text = this.draft.trim();
      try {
        const entry = await editChatMessage(this.groupId, message.id, text, mentionsInText(text, this.members));
        this.applyEntry(entry);
        this.draft = this.savedDraft || '';
        this.savedDraft = '';
        this.composerContext = null;
      } catch (error) {
        this.actionFailed(error);
      }
    },
    // One player's messages go out one after the other, in order.
    enqueue(item) {
      this.sendQueue = this.sendQueue.then(() => this.send(item));
    },
    async send(item) {
      if (!this.pending.includes(item)) return;
      try {
        const entry = await postChatMessage(this.groupId, item.text, item.gif
          ? { replyToId: item.replyToId, mentions: item.mentions, gif: item.gif }
          : { replyToId: item.replyToId, mentions: item.mentions });
        const index = this.pending.indexOf(item);
        if (index >= 0) this.pending.splice(index, 1);
        if (entry && entry.id && !this.hasNewer) this.messages = mergeMessages(this.messages, [entry]);
        await nextTick();
        this.scheduleMarkRead();
      } catch (error) {
        const current = this.pending.find((pending) => pending.localId === item.localId);
        if (current) {
          current.status = 'failed';
          current.error = apiErrorText(error);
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
.design-v2 .chat-head{display:flex;align-items:flex-end;gap:16px;padding:12px var(--chat-pad) 0;}
.design-v2 .chat-head-text{flex:1;min-width:0;}
/* « AGORA · ● 3 online »: the group is the top bar's box, so the title is
   the page's own name, with who else is here beside it. */
.design-v2 .chat-title-row{display:flex;align-items:baseline;gap:12px;min-width:0;}
.design-v2 .chat-head h1{flex:none;margin:0;font:800 22px/1 var(--v2-font-display);text-transform:uppercase;letter-spacing:0.01em;}
.design-v2 .chat-head .chat-presence{margin:0;}
.design-v2 .chat-intro{display:none;}
.design-v2 .chat-card{position:relative;display:flex;flex-direction:column;flex:1;}
.design-v2 .chat-thread{flex:1;padding:12px var(--chat-pad) 8px;overflow-x:clip;}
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
.design-v2 .chat-avatar{position:relative;}
.design-v2 .chat-avatar.is-online::after{content:"";position:absolute;right:-1px;bottom:-1px;width:10px;height:10px;border-radius:50%;background:var(--v2-success, #1f9d55);border:2px solid var(--v2-bg);}
.design-v2 .chat-presence{min-width:0;margin:0;display:flex;align-items:center;gap:8px;font:400 12px/1.3 var(--v2-font-label);letter-spacing:0.04em;color:var(--v2-text-muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;}
.design-v2 .chat-dot{flex:none;width:8px;height:8px;border-radius:50%;background:var(--v2-success, #1f9d55);}
.design-v2 .chat-pin:focus-visible{outline:2px solid var(--chat-accent-text);outline-offset:-2px;}
.design-v2 .chat-pin{position:sticky;top:var(--v2-topbar-h);z-index:13;display:flex;align-items:center;gap:10px;width:100%;min-height:48px;padding:6px var(--chat-pad);background:var(--v2-surface);border-bottom:1px solid var(--v2-rule);text-align:left;color:var(--v2-text);}
.design-v2 .chat-pin svg{flex:none;width:18px;height:18px;color:var(--chat-accent-text);}
.design-v2 .chat-pin-body{flex:1;min-width:0;display:flex;flex-direction:column;gap:2px;}
.design-v2 .chat-pin-body b{font:700 11px/1.2 var(--v2-font-label);letter-spacing:0.08em;text-transform:uppercase;color:var(--chat-accent-text);}
.design-v2 .chat-pin-body span{font-size:14px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;}
.design-v2 .chat-typing{display:flex;align-items:center;gap:8px;margin:0 0 6px;font:400 12px/1.3 var(--v2-font-label);color:var(--v2-text-muted);}
.design-v2 .chat-typing-dots{display:inline-flex;gap:3px;}
.design-v2 .chat-typing-dots i{width:5px;height:5px;border-radius:50%;background:currentColor;animation:chat-typing 1.2s ease-in-out infinite;}
.design-v2 .chat-typing-dots i:nth-child(2){animation-delay:.15s;}
.design-v2 .chat-typing-dots i:nth-child(3){animation-delay:.3s;}
@keyframes chat-typing{0%,60%,100%{opacity:.3;transform:translateY(0);}30%{opacity:1;transform:translateY(-2px);}}
.design-v2 .chat-bubble{min-height:44px;padding:11px 14px;margin:0;font:400 15px/1.4 var(--v2-font-body);border-radius:16px;background:var(--v2-surface);border:1px solid var(--v2-rule);color:var(--v2-text);overflow-wrap:anywhere;}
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
/* Behind the touch quick bar: the sheet's own darkness (ChatMessageMenu). */
.design-v2 .chat-quick-backdrop{position:fixed;inset:0;z-index:40;background:rgba(0,0,0,0.45);}
@media (prefers-reduced-motion: reduce){.design-v2 .chat-skel,.design-v2 .chat-typing-dots i{animation:none;}}
@media(min-width:900px){
  .design-v2 .chat-page{--chat-pad:24px;padding:32px 16px 56px;min-height:0;}
  .design-v2 .chat-head{padding:0 4px 20px;}
  .design-v2 .chat-title-row{gap:16px;}
  .design-v2 .chat-head h1{font-size:44px;line-height:0.95;}
  .design-v2 .chat-intro{display:block;color:var(--v2-text-muted);font-size:15px;margin-top:8px;}
  .design-v2 .chat-card{border:1px solid var(--v2-rule);border-radius:8px;background:var(--v2-bg);flex:none;}
  .design-v2 .chat-thread{padding:8px 24px;}
  .design-v2 .chat-composer{border-radius:0 0 8px 8px;padding:12px 16px;}
  .design-v2 .chat-msg{max-width:68%;}
  .design-v2 .chat-pin{position:static;border-radius:8px 8px 0 0;}
  .design-v2 .chat-latest{position:absolute;right:16px;bottom:calc(100% + 12px);}
  .design-v2 .chat-banner{margin:0 0 12px;}
  .design-v2 .chat-state{padding:24px 4px;}
}
</style>
