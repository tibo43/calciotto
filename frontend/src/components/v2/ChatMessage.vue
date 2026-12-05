<template>
  <div class="chat-msg" :class="{ 'is-deleted': deleted, 'is-highlight': highlighted, 'is-for-me': forMe, 'is-swiping': swipeX > 0 }"
    :data-message-id="message.id || null" :style="swipeStyle" @contextmenu="onContextMenu" @pointerdown="onPointerDown"
    @pointermove="onPointerMove" @pointerup="onPointerUp" @pointercancel="cancelPress" @pointerleave="cancelPress">
    <div class="chat-bubble" :class="{ 'is-first': first, 'is-last': last }">
      <button v-if="message.reply_to" class="chat-quote" type="button" @click.stop="$emit('jump', message.reply_to.id)">
        <b>{{ quoteAuthor }}</b>
        <span>{{ message.reply_to.deleted ? $t('chat.deletedMessage') : message.reply_to.text }}</span>
      </button>
      <p class="chat-text"><span class="sr-only">{{ srAuthor }}: </span><em v-if="deleted" class="chat-deleted">{{ deletedLabel }}</em><template v-else v-for="(part, index) in parts" :key="index"><span v-if="part.type === 'mention'" class="chat-mention" :class="{ 'is-me': part.playerId === myId }">{{ part.text }}</span><a v-else-if="part.type === 'link'" class="chat-link-out" :href="part.href" target="_blank" rel="noopener noreferrer" @click.stop>{{ part.text }}</a><template v-else>{{ part.text }}</template></template><span v-if="edited" class="chat-edited">{{ $t('chat.edited') }}</span></p>
    </div>
    <button v-if="actionable" class="chat-more" type="button" :aria-label="$t('chat.moreActions')" :title="$t('chat.moreActions')"
      @click.stop="$emit('menu', message)">
      <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="5" cy="12" r="2" /><circle cx="12" cy="12" r="2" /><circle cx="19" cy="12" r="2" /></svg>
    </button>
    <ul v-if="chips.length" class="chat-reactions">
      <li v-for="chip in chips" :key="chip.reaction">
        <button class="chat-chip" type="button" :class="{ 'is-mine': chip.mine }" :aria-pressed="String(chip.mine)"
          :aria-label="$t('chat.reactionCount', { reaction: $t(labelKey(chip.reaction)), n: chip.count })"
          @click.stop="$emit('react', message, chip.reaction)" @contextmenu.prevent.stop="$emit('reactors', message)">
          <ChatReactionIcon :reaction="chip.reaction" :size="16" />
          <span>{{ formatNumber(chip.count) }}</span>
        </button>
      </li>
      <li>
        <button class="chat-chip is-who" type="button" :aria-label="$t('chat.whoReacted')" :title="$t('chat.whoReacted')"
          @click.stop="$emit('reactors', message)">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="9" cy="8" r="3.2" /><path d="M3.5 19a5.5 5.5 0 0 1 11 0M16 5.5a3 3 0 0 1 0 5.6M18 19a5 5 0 0 0-2.5-4.4" /></svg>
        </button>
      </li>
    </ul>
  </div>
</template>

<script>
import ChatReactionIcon from './ChatReactionIcon.vue';
import { formatNumber } from '@/services/intl';
import { isDeleted, isEdited, mentionsMe, messageParts, reactionSummary, isDeletedAccount } from '@/services/chatThread';
import { reactionLabelKey } from '@/services/chatReactions';

// A long press opens the actions menu on a phone; dragging the bubble right
// by SWIPE_REPLY_PX replies to it.
const LONG_PRESS_MS = 450;
const MOVE_TOLERANCE_PX = 10;
const SWIPE_REPLY_PX = 56;
const SWIPE_MAX_PX = 80;

// One message of the thread: the quoted original of a reply, the text (with
// mentions and links built as elements, never as HTML), "edited", the
// deleted placeholder and the reaction chips. My own unsent messages
// (`localId`) go through it too, without actions.
export default {
  name: 'ChatMessage',
  components: { ChatReactionIcon },
  props: {
    message: { type: Object, required: true },
    myId: { type: String, default: '' },
    authorName: { type: String, default: '' },
    members: { type: Array, default: () => [] },
    first: { type: Boolean, default: false },
    last: { type: Boolean, default: false },
    highlighted: { type: Boolean, default: false },
  },
  emits: ['menu', 'react', 'reactors', 'jump', 'reply'],
  data() {
    return { swipeX: 0 };
  },
  computed: {
    deleted() {
      return isDeleted(this.message);
    },
    edited() {
      return isEdited(this.message);
    },
    forMe() {
      return mentionsMe(this.message, this.myId);
    },
    actionable() {
      return Boolean(this.message.id) && !this.deleted;
    },
    parts() {
      return messageParts(this.message.text, this.message.mentions, this.members);
    },
    chips() {
      return this.deleted ? [] : reactionSummary(this.message, this.myId);
    },
    srAuthor() {
      return this.message.author_id === this.myId || this.message.localId ? this.$t('match.you') : this.authorName;
    },
    quoteAuthor() {
      const reply = this.message.reply_to;
      if (!reply) return '';
      if (reply.author_id === this.myId) return this.$t('match.you');
      return isDeletedAccount(reply.author_name) ? this.$t('chat.deletedAccount') : reply.author_name;
    },
    deletedLabel() {
      return this.message.deleted_by && this.message.deleted_by !== this.message.author_id
        ? this.$t('chat.deletedByAdmin') : this.$t('chat.deletedMessage');
    },
    swipeStyle() {
      return this.swipeX > 0 ? { transform: `translateX(${this.swipeX}px)` } : null;
    },
  },
  beforeUnmount() {
    clearTimeout(this.pressTimer);
  },
  methods: {
    formatNumber,
    labelKey(reaction) {
      return reactionLabelKey(reaction);
    },
    onContextMenu(event) {
      if (!this.actionable) return;
      event.preventDefault();
      this.$emit('menu', this.message);
    },
    onPointerDown(event) {
      if (!this.actionable || event.pointerType === 'mouse') return;
      this.press = { x: event.clientX, y: event.clientY, swiping: false, fired: false };
      clearTimeout(this.pressTimer);
      this.pressTimer = setTimeout(() => {
        if (!this.press || this.press.swiping) return;
        this.press.fired = true;
        this.$emit('menu', this.message);
      }, LONG_PRESS_MS);
    },
    onPointerMove(event) {
      if (!this.press) return;
      const dx = event.clientX - this.press.x;
      const dy = event.clientY - this.press.y;
      if (Math.abs(dx) > MOVE_TOLERANCE_PX || Math.abs(dy) > MOVE_TOLERANCE_PX) clearTimeout(this.pressTimer);
      if (!this.press.swiping && dx > MOVE_TOLERANCE_PX && Math.abs(dy) < MOVE_TOLERANCE_PX * 2) this.press.swiping = true;
      if (this.press.swiping) this.swipeX = Math.max(0, Math.min(dx, SWIPE_MAX_PX));
    },
    onPointerUp() {
      if (this.press && this.press.swiping && this.swipeX >= SWIPE_REPLY_PX) this.$emit('reply', this.message);
      this.cancelPress();
    },
    cancelPress() {
      clearTimeout(this.pressTimer);
      this.press = null;
      this.swipeX = 0;
    },
  },
};
</script>

<style>
.design-v2 .chat-msg{position:relative;display:flex;flex-direction:column;align-items:flex-start;max-width:78%;min-width:0;touch-action:pan-y;transition:transform .15s ease;}
.design-v2 .chat-msg.is-swiping{transition:none;}
.design-v2 .chat-group.is-mine .chat-msg{align-items:flex-end;}
.design-v2 .chat-msg .chat-bubble{max-width:100%;}
.design-v2 .chat-text{margin:0;white-space:pre-wrap;}
.design-v2 .chat-quote{display:flex;flex-direction:column;align-items:flex-start;gap:2px;width:calc(100% + 12px);min-width:min(240px, 60vw);margin:-3px -6px 8px;padding:6px 10px;border-left:3px solid var(--chat-accent-text);border-radius:6px;background:var(--v2-surface-2);color:var(--v2-text);text-align:left;font:400 13px/1.3 var(--v2-font-body);}
.design-v2 .chat-group.is-mine .chat-quote{background:rgba(0,0,0,0.14);border-left-color:currentColor;color:inherit;}
.design-v2 .chat-quote b{font-weight:700;font-size:12px;}
.design-v2 .chat-quote span{display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden;opacity:0.85;}
.design-v2 .chat-mention{font-weight:700;color:var(--chat-accent-text);}
.design-v2 .chat-group.is-mine .chat-mention{color:inherit;text-decoration:underline;text-underline-offset:2px;}
.design-v2 .chat-mention.is-me{background:var(--v2-accent-soft, rgba(0,0,0,0.08));border-radius:4px;padding:0 2px;}
.design-v2 .chat-link-out{color:inherit;text-decoration:underline;text-underline-offset:2px;overflow-wrap:anywhere;}
.design-v2 .chat-edited{margin-left:6px;font:400 11px/1 var(--v2-font-label);letter-spacing:0.04em;opacity:0.7;white-space:nowrap;}
.design-v2 .chat-msg.is-deleted .chat-bubble{background:transparent;border:1px dashed var(--v2-outline);color:var(--v2-text-muted);}
.design-v2 .chat-deleted{font-style:italic;}
.design-v2 .chat-msg.is-for-me .chat-bubble{box-shadow:inset 3px 0 0 var(--chat-accent-text);}
.design-v2 .chat-msg.is-highlight .chat-bubble{outline:2px solid var(--chat-accent-text);outline-offset:2px;}
.design-v2 .chat-more{position:absolute;top:6px;right:-40px;width:36px;height:36px;border-radius:50%;display:flex;align-items:center;justify-content:center;color:var(--v2-text-muted);opacity:0;}
.design-v2 .chat-group.is-mine .chat-more{right:auto;left:-40px;}
.design-v2 .chat-more svg{width:18px;height:18px;}
.design-v2 .chat-more:focus-visible{opacity:1;outline:2px solid var(--chat-accent-text);}
@media (hover:hover){.design-v2 .chat-msg:hover .chat-more{opacity:1;}.design-v2 .chat-more:hover{background:var(--v2-surface-2);color:var(--v2-text);}}
@media (hover:none){.design-v2 .chat-msg{-webkit-user-select:none;user-select:none;-webkit-touch-callout:none;}}
.design-v2 .chat-reactions{display:flex;flex-wrap:wrap;gap:4px;margin:-6px 6px 0;padding:0;list-style:none;position:relative;z-index:1;}
.design-v2 .chat-chip{display:flex;align-items:center;gap:4px;min-height:28px;padding:0 8px 0 4px;border-radius:14px;background:var(--v2-surface);border:1px solid var(--v2-rule);color:var(--v2-text);font:700 12px/1 var(--v2-font-label);}
.design-v2 .chat-chip.is-mine{border-color:var(--chat-accent-text);background:var(--v2-surface-2);}
.design-v2 .chat-chip.is-who{padding:0 6px;color:var(--v2-text-muted);}
.design-v2 .chat-chip.is-who svg{width:16px;height:16px;}
.design-v2 .chat-chip:focus-visible{outline:2px solid var(--chat-accent-text);outline-offset:1px;}
@media (prefers-reduced-motion: reduce){.design-v2 .chat-msg{transition:none;}}
</style>
