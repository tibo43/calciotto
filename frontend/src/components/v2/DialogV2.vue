<template>
  <div class="dialog-v2-scrim" @click.self="close">
    <div ref="panel" class="dialog-v2" role="dialog" aria-modal="true" :aria-labelledby="titleId" @keydown.esc="close">
      <div class="dialog-v2-head">
        <h2 :id="titleId" class="dialog-v2-title" :class="{ 'is-danger': danger }">{{ title }}</h2>
        <button class="dialog-v2-close" type="button" :aria-label="$t('common.close')" @click="close">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"/></svg>
        </button>
      </div>
      <slot />
    </div>
  </div>
</template>

<script>
let nextId = 0;

// A pop-up: a card centred over the page from 900px, a sheet from the
// bottom edge on a phone, over the tab bar. It sits in the viewport rather
// than in the page, so it is whole wherever the page was scrolled to. The
// page behind does not scroll while it is open. Closes with the button, a
// click on the dimmed page or Escape (the parent decides: it gets `close`).
export default {
  name: 'DialogV2',
  props: {
    title: { type: String, required: true },
    // The title in the danger colour (an irreversible action).
    danger: { type: Boolean, default: false },
  },
  emits: ['close'],
  data() {
    nextId += 1;
    return { titleId: `dialog-v2-title-${nextId}`, previousFocus: null, previousOverflow: '' };
  },
  mounted() {
    this.previousFocus = document.activeElement;
    this.previousOverflow = document.documentElement.style.overflow;
    document.documentElement.style.overflow = 'hidden';
    const first = this.$refs.panel.querySelector('input, textarea, select');
    (first || this.$refs.panel.querySelector('.dialog-v2-close'))?.focus();
  },
  beforeUnmount() {
    document.documentElement.style.overflow = this.previousOverflow;
    if (this.previousFocus && typeof this.previousFocus.focus === 'function') this.previousFocus.focus();
  },
  methods: {
    close() {
      this.$emit('close');
    },
  },
};
</script>

<style>
.design-v2 .dialog-v2-scrim {
  position: fixed;
  inset: 0;
  z-index: 60;
  display: flex;
  align-items: flex-end;
  justify-content: center;
  background: rgba(8, 10, 20, 0.55);
}

.design-v2:not(.dark-mode) .dialog-v2-scrim {
  background: rgba(20, 26, 51, 0.35);
}

.design-v2 .dialog-v2 {
  box-sizing: border-box;
  width: 100%;
  max-height: calc(100dvh - 24px);
  overflow-y: auto;
  overscroll-behavior: contain;
  background: var(--v2-surface);
  color: var(--v2-text);
  border-top: 1px solid var(--v2-rule);
  border-radius: var(--v2-radius-lg) var(--v2-radius-lg) 0 0;
  padding: 16px 20px calc(24px + env(safe-area-inset-bottom));
}

.design-v2 .dialog-v2-head {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin: 0 0 12px;
}

.design-v2 .dialog-v2-title {
  flex: 1;
  min-width: 0;
  margin: 10px 0 0;
  font-family: var(--v2-font-display);
  font-weight: 800;
  font-size: 28px;
  line-height: 0.95;
  text-transform: uppercase;
  overflow-wrap: anywhere;
}

.design-v2 .dialog-v2-title.is-danger {
  color: var(--v2-danger);
}

.design-v2 .dialog-v2-close {
  flex: none;
  width: 44px;
  height: 44px;
  margin: 0 -10px 0 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0;
  background: transparent;
  border: 0;
  color: var(--v2-text-muted);
  cursor: pointer;
}

.design-v2 .dialog-v2-close svg {
  width: 22px;
  height: 22px;
}

.design-v2 .dialog-v2-close:hover {
  color: var(--v2-text);
}

.design-v2 .dialog-v2-close:focus-visible {
  outline: 2px solid var(--v2-accent);
  outline-offset: 2px;
}

.design-v2 .dialog-v2 .ref {
  color: var(--v2-text-muted);
  font-size: 15px;
  line-height: 1.4;
  margin: 0 0 16px;
}

/* A confirmation's two buttons: stacked on a phone, the action on top;
   side by side on a wide screen, the action on the right. */
.design-v2 .dialog-v2 .dialog-actions {
  display: flex;
  flex-direction: column-reverse;
  gap: 8px;
  margin-top: 8px;
}

.design-v2 .dialog-v2 .dialog-actions .btn {
  width: 100%;
}

@media (min-width: 900px) {
  .design-v2 .dialog-v2 .dialog-actions {
    flex-direction: row;
  }

  .design-v2 .dialog-v2 .dialog-actions .btn {
    flex: 1 1 0;
    width: auto;
  }

  .design-v2 .dialog-v2-scrim {
    align-items: center;
    padding: 24px;
  }

  .design-v2 .dialog-v2 {
    width: min(460px, 100%);
    max-height: calc(100dvh - 48px);
    border: 1px solid var(--v2-outline);
    border-radius: var(--v2-radius-lg);
    padding: 20px 24px 24px;
  }
}
</style>
