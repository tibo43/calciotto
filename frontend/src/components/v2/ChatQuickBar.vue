<template>
  <div class="chat-quick" :class="`is-${variant}`" role="toolbar" :aria-label="$t('chat.menuLabel')" aria-orientation="horizontal"
    @keydown="onKey">
    <div v-if="variant === 'pointer'" ref="bar" class="chat-quick-bar" :style="place.bar">
      <ChatReactionPicks :message="message" :my-id="myId" :size="30" @react="(reaction) => $emit('react', reaction)" />
      <span class="chat-quick-sep" aria-hidden="true"></span>
      <button class="chat-quick-btn" type="button" :aria-label="$t('chat.reply')" :title="$t('chat.reply')" @click="$emit('reply')">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9.5 14.5L4.5 9.5l5-5" /><path d="M4.5 9.5H14a6 6 0 0 1 6 6v3" /></svg>
      </button>
      <button class="chat-quick-btn" type="button" :aria-label="$t('chat.more')" :title="$t('chat.moreActions')" @click="$emit('more')">
        <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="5" cy="12" r="2" /><circle cx="12" cy="12" r="2" /><circle cx="19" cy="12" r="2" /></svg>
      </button>
    </div>
    <template v-else>
      <div ref="reacts" class="chat-quick-reacts" role="group" :aria-label="$t('chat.reactLabel')" :style="place.reacts">
        <ChatReactionPicks :message="message" :my-id="myId" :size="30" @react="(reaction) => $emit('react', reaction)" />
      </div>
      <div ref="actions" class="chat-quick-actions" :style="place.actions">
        <button class="chat-quick-btn is-reply" type="button" :aria-label="$t('chat.reply')" @click="$emit('reply')">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9.5 14.5L4.5 9.5l5-5" /><path d="M4.5 9.5H14a6 6 0 0 1 6 6v3" /></svg>
          <span>{{ $t('chat.reply') }}</span>
        </button>
        <span class="chat-quick-rule" aria-hidden="true"></span>
        <button class="chat-quick-btn" type="button" :aria-label="$t('chat.more')" :title="$t('chat.moreActions')" @click="$emit('more')">
          <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="5" cy="12" r="2" /><circle cx="12" cy="12" r="2" /><circle cx="19" cy="12" r="2" /></svg>
        </button>
      </div>
    </template>
  </div>
</template>

<script>
import { nextTick } from 'vue';
import ChatReactionPicks from './ChatReactionPicks.vue';

// Sizes the layout is drawn for (see the spec): measured when the bar is
// there, these are only the fallback.
const REACTS = { w: 278, h: 58 };
const ACTIONS = { w: 150, h: 46 };
const BAR = { w: 372, h: 54 };
const GAP = 8;
const POINTER_OVERLAP = 6;
const POINTER_REACH = 56;

const clamp = (value, min, max) => Math.max(min, Math.min(value, Math.max(min, max)));

// The quick bar of one message. `touch`: the reactions above the bubble and
// Reply / ⋯ under the message (or stacked, when the screen is short).
// `pointer`: one bar over the top corner of the bubble. Both are fixed, so
// no ancestor clips them, and are placed once when they open (the page
// closes them on scroll).
export default {
  name: 'ChatQuickBar',
  components: { ChatReactionPicks },
  props: {
    message: { type: Object, required: true },
    myId: { type: String, default: '' },
    variant: { type: String, default: 'touch' },
    anchor: { type: Object, default: null },
    focus: { type: Boolean, default: false },
    // Bumped by the page when the layout moved right after opening (a
    // keyboard focus that scrolls the message into view).
    nonce: { type: Number, default: 0 },
  },
  emits: ['react', 'reply', 'more', 'close', 'refocus'],
  data() {
    return { place: { bar: null, reacts: null, actions: null } };
  },
  computed: {
    mine() {
      return Boolean(this.myId) && this.message.author_id === this.myId;
    },
  },
  watch: {
    variant() {
      nextTick(() => this.position());
    },
    nonce() {
      this.position();
    },
    focus(value) {
      if (value) nextTick(() => this.focusFirst());
    },
  },
  mounted() {
    this.position();
    if (this.focus) nextTick(() => this.focusFirst());
  },
  beforeUnmount() {
    // The focus was on a button that is about to go: give it back to the message.
    if (this.$el && this.$el.contains(document.activeElement)) this.$emit('refocus');
  },
  methods: {
    buttons() {
      return Array.from(this.$el.querySelectorAll('button'));
    },
    focusFirst() {
      const first = this.buttons()[0];
      if (first) first.focus({ preventScroll: true });
    },
    onKey(event) {
      if (event.key === 'Escape') {
        this.$emit('close');
        return;
      }
      if (!['ArrowRight', 'ArrowLeft', 'Home', 'End'].includes(event.key)) return;
      const buttons = this.buttons();
      if (!buttons.length) return;
      const at = buttons.indexOf(document.activeElement);
      let next;
      if (event.key === 'Home') next = 0;
      else if (event.key === 'End') next = buttons.length - 1;
      else if (event.key === 'ArrowRight') next = (at + 1) % buttons.length;
      else next = (at - 1 + buttons.length) % buttons.length;
      event.preventDefault();
      buttons[next].focus({ preventScroll: true });
    },
    // The room the bar may use: under the top bar (and the pinned message
    // while it sticks), above the composer.
    limits() {
      let top = 0;
      const topbar = document.querySelector('.topbar');
      if (topbar) top = Math.max(top, topbar.getBoundingClientRect().bottom);
      const pin = document.querySelector('.chat-pin');
      if (pin && window.getComputedStyle(pin).position === 'sticky') top = Math.max(top, pin.getBoundingClientRect().bottom);
      const composer = document.querySelector('.chat-composer');
      const bottom = composer ? composer.getBoundingClientRect().top : window.innerHeight;
      return { top, bottom };
    },
    size(ref, fallback) {
      const el = this.$refs[ref];
      return el && el.offsetWidth ? { w: el.offsetWidth, h: el.offsetHeight } : fallback;
    },
    position() {
      const bubble = this.anchor || (this.$el.parentElement && this.$el.parentElement.querySelector('.chat-bubble'));
      if (!bubble) return;
      const rect = bubble.getBoundingClientRect();
      const message = bubble.closest('.chat-msg') || bubble;
      const msg = message.getBoundingClientRect();
      const { top: top0, bottom: bottom0 } = this.limits();
      const width = document.documentElement.clientWidth || window.innerWidth;
      const px = (top, left) => ({ top: `${Math.round(top)}px`, left: `${Math.round(left)}px` });
      // Each block starts at the bubble's own edge and is then kept 8 px inside the screen.
      const side = (w) => clamp(this.mine ? rect.right - w : rect.left, GAP, width - GAP - w);

      if (this.variant === 'pointer') {
        const { w, h } = this.size('bar', BAR);
        const card = document.querySelector('.chat-card');
        const box = card ? card.getBoundingClientRect() : { left: 0, right: width };
        const min = Math.max(GAP, box.left + GAP);
        const max = Math.min(width, box.right) - GAP - w;
        const wanted = this.mine ? rect.left + POINTER_REACH - w : rect.right - POINTER_REACH;
        let top = rect.top - h + POINTER_OVERLAP;
        if (top < top0 + GAP) top = rect.bottom - POINTER_OVERLAP;
        this.place = { bar: px(top, clamp(wanted, min, max)), reacts: null, actions: null };
        return;
      }

      const r = this.size('reacts', REACTS);
      const a = this.size('actions', ACTIONS);
      let reacts;
      let actions;
      if (rect.top - GAP - r.h >= top0 && msg.bottom + GAP + a.h <= bottom0) {
        // Apart: reactions over the bubble, actions under the message.
        reacts = rect.top - GAP - r.h;
        actions = msg.bottom + GAP;
      } else if (msg.bottom + GAP + r.h + GAP + a.h <= bottom0) {
        reacts = msg.bottom + GAP;
        actions = reacts + r.h + GAP;
      } else if (rect.top - GAP - a.h - GAP - r.h >= top0) {
        reacts = rect.top - GAP - r.h;
        actions = reacts - GAP - a.h;
      } else {
        // A very tall bubble: stacked at the top, over it.
        reacts = top0 + GAP;
        actions = reacts + r.h + GAP;
      }
      this.place = { bar: null, reacts: px(reacts, side(r.w)), actions: px(actions, side(a.w)) };
    },
  },
};
</script>

<style>
.design-v2 .chat-quick{position:static;width:0;height:0;}
.design-v2 .chat-quick-bar,.design-v2 .chat-quick-reacts,.design-v2 .chat-quick-actions{position:fixed;top:0;left:0;width:max-content;z-index:42;display:flex;align-items:center;background:var(--v2-surface-2);border:1px solid var(--v2-outline);color:var(--v2-text);}
.design-v2 .chat-quick-reacts{padding:6px;border-radius:28px;box-shadow:0 6px 20px rgba(0,0,0,.35);}
.design-v2 .chat-quick-actions{border-radius:23px;box-shadow:0 6px 20px rgba(0,0,0,.35);}
.design-v2 .chat-quick-bar{padding:4px 6px;border-radius:26px;box-shadow:0 6px 20px rgba(0,0,0,.3);}
.design-v2 .chat-quick-sep{flex:none;width:1px;height:24px;margin:0 4px;background:var(--v2-outline);opacity:.6;}
.design-v2 .chat-quick-rule{flex:none;width:1px;align-self:stretch;margin:6px 0;background:var(--v2-rule);}
.design-v2 .chat-quick-btn{flex:none;min-width:44px;height:44px;display:flex;align-items:center;justify-content:center;gap:8px;border-radius:22px;color:var(--v2-text);}
.design-v2 .chat-quick-btn svg{width:18px;height:18px;}
.design-v2 .chat-quick-btn.is-reply{padding:0 16px;font:500 15px/1 var(--v2-font-body);}
.design-v2 .chat-quick-btn:focus-visible{outline:2px solid var(--chat-accent-text);outline-offset:-2px;}
@media (hover:hover){.design-v2 .chat-quick-btn:hover{background:var(--v2-surface);}}
</style>
