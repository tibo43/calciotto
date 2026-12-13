<template>
  <div ref="root" class="chat-msg" :class="{ 'is-deleted': deleted, 'is-highlight': highlighted, 'is-for-me': forMe, 'is-swiping': swipeX > 0,
      'is-quick': quickOpen && quickVariant === 'touch', 'is-peek': quickOpen && quickVariant === 'pointer' }"
    :data-message-id="message.id || null" :style="swipeStyle" :tabindex="actionable ? 0 : null" @contextmenu="onContextMenu"
    @pointerdown="onPointerDown" @pointermove="onPointerMove" @pointerup="onPointerUp" @pointercancel="cancelPress"
    @pointerenter="onPointerEnter" @pointerleave="onPointerLeave" @focusin="onFocusIn" @focusout="onFocusOut" @keydown="onKeyDown">
    <span v-if="swipeIcon" class="chat-swipe-icon" :class="{ 'is-armed': armed }" :style="swipeIconStyle" aria-hidden="true">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9.5 14.5L4.5 9.5l5-5" /><path d="M4.5 9.5H14a6 6 0 0 1 6 6v3" /></svg>
    </span>
    <div ref="bubble" class="chat-bubble" :class="{ 'is-first': first, 'is-last': last, 'is-gif': gifSrc }">
      <button v-if="message.reply_to" class="chat-quote" type="button" @click.stop="$emit('jump', message.reply_to.id)">
        <b>{{ quoteAuthor }}</b>
        <span>{{ message.reply_to.deleted ? $t('chat.deletedMessage') : (message.reply_to.gif ? $t('chat.gif.label') : message.reply_to.text) }}</span>
      </button>
      <figure v-if="gifSrc" class="chat-gif">
        <img :src="gifSrc" :width="gifSize.width" :height="gifSize.height" :alt="gifAlt" loading="lazy" referrerpolicy="no-referrer"
          draggable="false">
        <figcaption class="sr-only">{{ srAuthor }}</figcaption>
      </figure>
      <p v-else class="chat-text"><span class="sr-only">{{ srAuthor }}: </span><em v-if="deleted" class="chat-deleted">{{ deletedLabel }}</em><template v-else v-for="(part, index) in parts" :key="index"><span v-if="part.type === 'mention'" class="chat-mention" :class="{ 'is-me': part.playerId === myId }">{{ part.text }}</span><a v-else-if="part.type === 'link'" class="chat-link-out" :href="part.href" target="_blank" rel="noopener noreferrer" @click.stop>{{ part.text }}</a><template v-else>{{ part.text }}</template></template><span v-if="edited" class="chat-edited">{{ $t('chat.edited') }}</span></p>
    </div>
    <ChatQuickBar v-if="quickOpen && actionable" ref="quick" :message="message" :my-id="myId" :variant="quickVariant"
      :anchor="bubbleEl()" :focus="quickFocus" :nonce="quickNonce" @react="(reaction) => $emit('react', message, reaction)"
      @reply="$emit('reply', message)" @more="$emit('menu', message)" @close="$emit('quick-close')" @refocus="restoreFocus" />
    <ul v-if="chips.length" class="chat-reactions">
      <li v-for="chip in chips" :key="chip.reaction">
        <button class="chat-chip" type="button" :class="{ 'is-mine': chip.mine }" :aria-pressed="String(chip.mine)"
          :aria-label="$t('chat.reactionCount', { reaction: $t(labelKey(chip.reaction)), n: chip.count })"
          @click.stop="$emit('react', message, chip.reaction)" @contextmenu.prevent.stop="$emit('reactors', message)">
          <ChatReactionIcon :reaction="chip.reaction" :size="16" />
          <span>{{ formatNumber(chip.count) }}</span>
        </button>
      </li>
      <li v-if="actionable">
        <button class="chat-chip is-add" type="button" :aria-label="$t('chat.addReaction')" :title="$t('chat.addReaction')"
          @click.stop="onAdd">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="11" cy="13" r="8" /><path d="M7.6 14.6a4.2 4.2 0 0 0 6.8 0" /><path d="M8.6 11.2h.01M13.4 11.2h.01" stroke-width="2.6" /><path d="M19 2.8v5.4M16.3 5.5h5.4" /></svg>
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
import ChatQuickBar from './ChatQuickBar.vue';
import ChatReactionIcon from './ChatReactionIcon.vue';
import { formatNumber } from '@/services/intl';
import { isDeleted, isEdited, mentionsMe, messageParts, reactionSummary, isDeletedAccount } from '@/services/chatThread';
import { reactionLabelKey } from '@/services/chatReactions';
import { gifUrl } from '@/services/giphy';

// A GIF is shown at most this wide, its height following.
const GIF_MAX_WIDTH = 220;

// A long press (450 ms) opens the quick bar on a phone (a plain tap does
// nothing, so scrolling the thread never opens it by accident); dragging
// the bubble right by SWIPE_REPLY_PX replies to it, the bubble resisting
// from there up to SWIPE_MAX_PX. With a mouse nothing is pressed: the page
// opens the bar after a short hover (see ChatV2.vue).
const LONG_PRESS_MS = 450;
const MOVE_TOLERANCE_PX = 10;
const SWIPE_REPLY_PX = 56;
const SWIPE_MAX_PX = 80;
const SWIPE_RESISTANCE = 0.4;
const SWIPE_RETURN_MS = 220;
const VIBRATE_MS = 10;

const reducedMotion = () => typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
const vibrate = () => {
  if (typeof navigator !== 'undefined' && typeof navigator.vibrate === 'function') navigator.vibrate(VIBRATE_MS);
};
const focusVisible = (element) => {
  try {
    return element.matches(':focus-visible');
  } catch {
    return false;
  }
};

// How far the bubble is drawn for a finger that moved `dx`: with it up to
// the threshold, then resisting (never left of where it rests).
export function swipeOffset(dx, reduce = false) {
  if (dx <= 0) return 0;
  if (dx <= SWIPE_REPLY_PX) return dx;
  if (reduce) return SWIPE_REPLY_PX;
  return Math.min(SWIPE_MAX_PX, SWIPE_REPLY_PX + (dx - SWIPE_REPLY_PX) * SWIPE_RESISTANCE);
}

// One message of the thread: the quoted original of a reply, the text (with
// mentions and links built as elements, never as HTML), "edited", the
// deleted placeholder and the reaction chips. My own unsent messages
// (`localId`) go through it too, without actions.
export default {
  name: 'ChatMessage',
  components: { ChatQuickBar, ChatReactionIcon },
  props: {
    message: { type: Object, required: true },
    myId: { type: String, default: '' },
    authorName: { type: String, default: '' },
    members: { type: Array, default: () => [] },
    first: { type: Boolean, default: false },
    last: { type: Boolean, default: false },
    highlighted: { type: Boolean, default: false },
    quickOpen: { type: Boolean, default: false },
    quickVariant: { type: String, default: 'touch' },
    quickFocus: { type: Boolean, default: false },
    quickNonce: { type: Number, default: 0 },
  },
  emits: ['menu', 'react', 'reactors', 'jump', 'reply', 'quick', 'quick-close', 'peek', 'unpeek'],
  data() {
    return { swipeX: 0, swipeIcon: false, armed: false };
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
    gifSrc() {
      return !this.deleted && this.message.gif ? gifUrl(this.message.gif.id) : '';
    },
    gifSize() {
      const { width, height } = this.message.gif;
      const shown = Math.min(GIF_MAX_WIDTH, width);
      return { width: shown, height: Math.max(1, Math.round((height * shown) / width)) };
    },
    gifAlt() {
      const title = this.message.gif.title;
      return title ? `${this.$t('chat.gif.label')}: ${title}` : this.$t('chat.gif.label');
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
    // The Reply icon follows the bubble: it grows and fades in up to the
    // threshold, then turns orange (.is-armed). Reduced motion: no scale,
    // it simply shows from half way.
    swipeIconStyle() {
      const progress = Math.min(1, this.swipeX / SWIPE_REPLY_PX);
      // Armed: a solid orange disc at full size, in both themes.
      if (this.armed) return { opacity: 1, transform: 'none' };
      if (reducedMotion()) return { opacity: this.swipeX >= SWIPE_REPLY_PX / 2 ? 1 : 0, transform: 'none' };
      return { opacity: progress, transform: `scale(${0.6 + 0.4 * progress})` };
    },
  },
  beforeUnmount() {
    clearTimeout(this.pressTimer);
    clearTimeout(this.iconTimer);
  },
  methods: {
    formatNumber,
    labelKey(reaction) {
      return reactionLabelKey(reaction);
    },
    bubbleEl() {
      return this.$refs.bubble || null;
    },
    restoreFocus() {
      const root = this.$refs.root;
      if (!root) return;
      this.skipFocusOpen = true;
      root.focus({ preventScroll: true });
      this.skipFocusOpen = false;
    },
    // A mouse or the keyboard asks for the bar of this message (the « + »):
    // the focus goes to its first reaction. A finger gets the touch bar.
    // Not every browser says on the click which pointer made it (a click may be
    // a plain MouseEvent): the pointerdown that came just before does.
    onAdd(event) {
      const type = (event && event.pointerType) || this.lastPointerType;
      const touch = type === 'touch' || type === 'pen';
      this.$emit('quick', this.message, touch ? { variant: 'touch', focus: false } : { variant: 'pointer', focus: true });
    },
    onContextMenu(event) {
      if (!this.actionable) return;
      event.preventDefault();
      // A finger's long press also sends « contextmenu » (Android): the timer
      // already opened the quick bar. Only the mouse gets the full sheet.
      if (this.lastPointerType && this.lastPointerType !== 'mouse') return;
      this.$emit('menu', this.message);
    },
    onPointerEnter(event) {
      if (this.actionable && event.pointerType === 'mouse') this.$emit('peek', this.message);
    },
    onPointerLeave(event) {
      if (event.pointerType === 'mouse') {
        if (this.actionable) this.$emit('unpeek', this.message);
        return;
      }
      this.cancelPress();
    },
    onFocusIn(event) {
      if (!this.actionable || this.skipFocusOpen || event.target !== this.$refs.root) return;
      if (focusVisible(event.target)) this.$emit('quick', this.message, { variant: 'pointer', focus: false });
    },
    onFocusOut(event) {
      if (!this.quickOpen || this.quickVariant !== 'pointer') return;
      const next = event.relatedTarget;
      if (next && this.$refs.root.contains(next)) return;
      this.$emit('quick-close');
    },
    onKeyDown(event) {
      if (!this.actionable || event.target !== this.$refs.root) return;
      if (event.key !== 'Enter' && event.key !== ' ') return;
      event.preventDefault();
      if (this.quickOpen && this.$refs.quick) this.$refs.quick.focusFirst();
      else this.$emit('quick', this.message, { variant: 'pointer', focus: true });
    },
    onPointerDown(event) {
      this.lastPointerType = event.pointerType;
      if (!this.actionable || event.pointerType === 'mouse') return;
      if (event.target.closest && event.target.closest('.chat-quick')) return;
      this.press = { x: event.clientX, y: event.clientY, swiping: false, fired: false };
      clearTimeout(this.pressTimer);
      this.pressTimer = setTimeout(() => {
        if (!this.press || this.press.swiping) return;
        this.press.fired = true;
        vibrate();
        this.$emit('quick', this.message, { variant: 'touch', focus: false });
      }, LONG_PRESS_MS);
    },
    onPointerMove(event) {
      if (!this.press) return;
      const dx = event.clientX - this.press.x;
      const dy = event.clientY - this.press.y;
      if (Math.abs(dx) > MOVE_TOLERANCE_PX || Math.abs(dy) > MOVE_TOLERANCE_PX) clearTimeout(this.pressTimer);
      if (!this.press.swiping && dx > MOVE_TOLERANCE_PX && Math.abs(dy) < MOVE_TOLERANCE_PX * 2) {
        this.press.swiping = true;
        // No transform while the bar is open: it closes before the bubble moves.
        if (this.quickOpen) this.$emit('quick-close');
      }
      if (!this.press.swiping) return;
      clearTimeout(this.iconTimer);
      this.swipeIcon = true;
      this.swipeX = swipeOffset(dx, reducedMotion());
      const armed = this.swipeX >= SWIPE_REPLY_PX;
      if (armed && !this.armed) vibrate();
      this.armed = armed;
    },
    onPointerUp() {
      if (this.press && this.press.swiping && this.swipeX >= SWIPE_REPLY_PX) this.$emit('reply', this.message);
      this.cancelPress();
    },
    // Back to rest (with a little overshoot, see the CSS), then the icon goes.
    cancelPress() {
      clearTimeout(this.pressTimer);
      this.press = null;
      this.swipeX = 0;
      this.armed = false;
      if (this.swipeIcon) {
        clearTimeout(this.iconTimer);
        this.iconTimer = setTimeout(() => {
          this.swipeIcon = false;
        }, reducedMotion() ? 0 : SWIPE_RETURN_MS);
      }
    },
  },
};
</script>

<style>
.design-v2 .chat-msg{position:relative;display:flex;flex-direction:column;align-items:flex-start;max-width:78%;min-width:0;touch-action:pan-y;transition:transform 220ms cubic-bezier(.34,1.56,.64,1);}
.design-v2 .chat-msg:focus-visible{outline:2px solid var(--chat-accent-text);outline-offset:2px;border-radius:16px;}
.design-v2 .chat-msg.is-quick{z-index:41;}
.design-v2 .chat-msg.is-peek .chat-bubble{box-shadow:0 0 0 2px var(--v2-outline);}
.design-v2 .chat-msg.is-for-me.is-peek .chat-bubble{box-shadow:inset 3px 0 0 var(--chat-accent-text),0 0 0 2px var(--v2-outline);}
.design-v2 .chat-msg.is-swiping{transition:none;}
.design-v2 .chat-group.is-mine .chat-msg{align-items:flex-end;}
.design-v2 .chat-msg .chat-bubble{max-width:100%;}
/* A GIF: the image fills the bubble but for a thin frame; the space is
   reserved from the stored size, so the thread does not jump as it loads. */
.design-v2 .chat-bubble.is-gif{padding:4px;}
.design-v2 .chat-gif{margin:0;line-height:0;}
.design-v2 .chat-gif img{display:block;max-width:100%;height:auto;border-radius:12px;background:var(--v2-surface-2);}
.design-v2 .chat-bubble.is-gif .chat-quote{width:calc(100% - 8px);min-width:0;margin:4px 4px 6px;}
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
@media (hover:none){.design-v2 .chat-msg{-webkit-user-select:none;user-select:none;-webkit-touch-callout:none;}}
.design-v2 .chat-reactions{display:flex;flex-wrap:wrap;gap:16px 8px;margin:-6px 6px 0;padding:0;list-style:none;position:relative;z-index:1;}
.design-v2 .chat-chip{position:relative;display:flex;align-items:center;gap:4px;min-height:28px;padding:0 8px 0 4px;border-radius:14px;background:var(--v2-surface);border:1px solid var(--v2-rule);color:var(--v2-text);font:700 12px/1 var(--v2-font-label);}
.design-v2 .chat-chip.is-mine{border-color:var(--chat-accent-text);background:var(--v2-surface-2);}
.design-v2 .chat-chip::before{content:"";position:absolute;top:-9px;bottom:-9px;left:min(-4px, calc(50% - 22px));right:min(-4px, calc(50% - 22px));}
.design-v2 .chat-chip.is-who,.design-v2 .chat-chip.is-add{width:36px;padding:0;justify-content:center;color:var(--v2-text-muted);}
.design-v2 .chat-chip.is-add{border-color:var(--v2-outline);}
.design-v2 .chat-chip.is-add svg{width:18px;height:18px;}
@media (hover:hover){.design-v2 .chat-chip.is-add:hover{background:var(--v2-surface-2);color:var(--v2-text);}}
.design-v2 .chat-chip.is-who svg{width:16px;height:16px;}
.design-v2 .chat-chip:focus-visible{outline:2px solid var(--chat-accent-text);outline-offset:1px;}
.design-v2 .chat-swipe-icon{position:absolute;right:calc(100% + 8px);top:4px;width:36px;height:36px;border-radius:50%;display:flex;align-items:center;justify-content:center;background:var(--v2-surface-2);color:var(--v2-text);transform-origin:right center;transition:background-color 120ms ease-out,transform 120ms ease-out,opacity 120ms ease-out;pointer-events:none;}
.design-v2 .chat-swipe-icon svg{width:18px;height:18px;}
.design-v2 .chat-swipe-icon.is-armed,.design-v2.dark-mode .chat-swipe-icon.is-armed{background:#e8743b;color:#141a33;box-shadow:none;border:0;opacity:1;}
@media (prefers-reduced-motion: reduce){.design-v2 .chat-msg{transition:none;}.design-v2 .chat-swipe-icon{transition:none;}}
</style>
