<template>
  <ul ref="list" class="pick-list" :style="position" :aria-label="label" @keydown="onKey">
    <li v-for="item in items" :key="item.id">
      <button class="pick-item" type="button" :class="{ 'is-on': item.id === current }"
        :aria-current="item.id === current ? 'true' : null" :aria-label="item.ariaLabel || null" @click="pick(item.id)">
        <span class="pick-item-name">{{ item.label }}</span>
        <span v-if="item.badge" class="pick-badge" aria-hidden="true">{{ item.badge }}</span>
        <svg v-if="item.id === current" class="pick-check" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>
      </button>
    </li>
  </ul>
</template>

<script>
import { toRaw } from 'vue';

const GAP = 8;
const EDGE = 16;

// The app's one drop-down list (the top bar's group and season, the Agora's
// group): fixed under the control that opened it, the current choice
// ticked, an optional badge per line.
//
// Opens focused on the current line; arrows move, Escape or a click
// elsewhere close it (`close`). A scroll or a resize moves it with its
// control rather than closing it: the chat page scrolls on its own (to the
// latest message, on a new one), which must not shut a list just opened. `anchor` is the control it hangs
// from: a click on it is left to the control (it toggles the list), and the
// list lines up with its left edge, or its right edge with align="right".
export default {
  name: 'PickList',
  props: {
    items: { type: Array, required: true },
    current: { type: String, default: '' },
    label: { type: String, default: '' },
    // An element: read raw, as a reactive proxy cannot call DOM methods.
    anchor: { type: null, default: null },
    align: { type: String, default: 'left' },
  },
  emits: ['pick', 'close'],
  data() {
    return { position: {} };
  },
  mounted() {
    this.place();
    document.addEventListener('click', this.onOutside, true);
    document.addEventListener('keydown', this.onEscape);
    window.addEventListener('resize', this.place);
    window.addEventListener('scroll', this.place, { passive: true });
    const buttons = this.buttons();
    const on = buttons.find((button) => button.classList.contains('is-on')) || buttons[0];
    if (on) on.focus();
  },
  beforeUnmount() {
    document.removeEventListener('click', this.onOutside, true);
    document.removeEventListener('keydown', this.onEscape);
    window.removeEventListener('resize', this.place);
    window.removeEventListener('scroll', this.place);
  },
  methods: {
    anchorElement() {
      return this.anchor ? toRaw(this.anchor) : null;
    },
    place() {
      const anchor = this.anchorElement();
      if (!anchor || typeof anchor.getBoundingClientRect !== 'function') return;
      const rect = anchor.getBoundingClientRect();
      const width = document.documentElement.clientWidth || window.innerWidth;
      const position = { top: `${Math.round(rect.bottom + GAP)}px` };
      if (this.align === 'right') position.right = `${Math.max(EDGE, Math.round(width - rect.right))}px`;
      else position.left = `${Math.max(EDGE, Math.round(rect.left))}px`;
      this.position = position;
    },
    buttons() {
      return this.$refs.list ? [...this.$refs.list.querySelectorAll('.pick-item')] : [];
    },
    pick(id) {
      this.$emit('pick', id);
    },
    close() {
      this.$emit('close');
    },
    onKey(event) {
      if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;
      event.preventDefault();
      const buttons = this.buttons();
      const index = buttons.indexOf(document.activeElement);
      const step = event.key === 'ArrowDown' ? 1 : -1;
      const next = buttons[(index + step + buttons.length) % buttons.length];
      if (next) next.focus();
    },
    onEscape(event) {
      if (event.key !== 'Escape') return;
      this.close();
      const anchor = this.anchorElement();
      if (anchor && typeof anchor.focus === 'function') anchor.focus();
    },
    onOutside(event) {
      if (this.$refs.list && this.$refs.list.contains(event.target)) return;
      const anchor = this.anchorElement();
      if (anchor && typeof anchor.contains === 'function' && anchor.contains(event.target)) return;
      this.close();
    },
  },
};
</script>

<style>
.design-v2 .pick-list {
  position: fixed;
  z-index: 70;
  width: max-content;
  min-width: 200px;
  max-width: calc(100vw - 32px);
  max-height: 60vh;
  overflow-y: auto;
  margin: 0;
  padding: 6px;
  list-style: none;
  background: var(--v2-surface);
  border: 1px solid var(--v2-outline);
  border-radius: var(--v2-radius-lg);
  box-shadow: 0 8px 24px rgba(8, 10, 20, 0.25);
}

.design-v2 .pick-item {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  min-height: 44px;
  padding: 8px 10px;
  background: transparent;
  border: 0;
  border-radius: var(--v2-radius);
  color: var(--v2-text);
  font: 500 15px/1.2 var(--v2-font-body);
  text-transform: none;
  letter-spacing: normal;
  text-align: left;
  cursor: pointer;
}

.design-v2 .pick-item:hover {
  background: var(--v2-rule);
}

.design-v2 .pick-item:focus-visible {
  outline: 2px solid var(--v2-accent);
  outline-offset: -2px;
}

.design-v2 .pick-item.is-on {
  font-weight: 700;
}

.design-v2 .pick-item-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.design-v2 .pick-badge {
  flex: none;
  min-width: 18px;
  height: 20px;
  padding: 0 6px;
  border-radius: 10px;
  background: var(--v2-accent);
  color: var(--v2-on-accent);
  font: 700 11px/20px var(--v2-font-label);
  text-align: center;
}

.design-v2 .pick-check {
  flex: none;
  width: 18px;
  height: 18px;
  color: var(--v2-text-muted);
}
</style>
