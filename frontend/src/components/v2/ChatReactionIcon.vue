<template>
  <svg class="chat-reaction-icon" :width="size" :height="size" viewBox="0 0 24 24" aria-hidden="true" focusable="false">
    <circle cx="12" cy="12" r="12" :fill="colour" />
    <g v-if="glyph === 'like'" fill="#fff">
      <path d="M8 11v7H6.5a.5.5 0 0 1-.5-.5v-6a.5.5 0 0 1 .5-.5H8zm1.5 7v-7l2.6-4.6a1.2 1.2 0 0 1 2.2.8l-.6 2.8h3.1a1.6 1.6 0 0 1 1.6 1.9l-.8 4.6a1.6 1.6 0 0 1-1.6 1.3H9.5z" />
    </g>
    <g v-else-if="glyph === 'goal'">
      <path d="M4.5 17.5V7.5h15v10" fill="none" stroke="#fff" stroke-width="1.4" stroke-linejoin="round" />
      <path d="M7.5 7.5v10M10.5 7.5v4M13.5 7.5v4M16.5 7.5v10M4.5 10.5h15" stroke="#fff" stroke-width="0.7" opacity="0.6" />
      <circle cx="12" cy="15" r="3.6" fill="#fff" />
      <path d="M12 13.3l1.6 1.1-.6 1.8h-2l-.6-1.8z" :fill="colour" />
    </g>
    <g v-else-if="glyph === 'star'" fill="#fff">
      <path d="M12 5.5l2 4.3 4.6.5-3.4 3.1 1 4.6L12 15.7 7.8 18l1-4.6-3.4-3.1 4.6-.5z" />
    </g>
    <g v-else-if="glyph === 'clap'" fill="#fff">
      <rect x="7" y="8" width="5.2" height="10.5" rx="2.6" transform="rotate(-18 9.6 13.2)" />
      <rect x="11.8" y="8" width="5.2" height="10.5" rx="2.6" transform="rotate(18 14.4 13.2)" opacity="0.85" />
      <path d="M12 3.6v2M8.2 4.6l1 1.5M15.8 4.6l-1 1.5" stroke="#fff" stroke-width="1.4" stroke-linecap="round" />
    </g>
    <g v-else-if="glyph === 'funny'">
      <path d="M6.8 10.2q1.6-1.8 3.2 0M14 10.2q1.6-1.8 3.2 0" fill="none" stroke="#5b3a00" stroke-width="1.5" stroke-linecap="round" />
      <path d="M6.8 13h10.4a5.2 5.2 0 0 1-10.4 0z" fill="#5b3a00" />
      <path d="M9.2 16.4a4.2 2 0 0 1 5.6 0 4.6 4.6 0 0 1-5.6 0z" fill="#e2574c" />
    </g>
    <g v-else-if="glyph === 'fire'" fill="#fff">
      <path d="M12 4.5c.6 3 4.2 4.6 4.2 9.1a4.2 4.2 0 0 1-8.4 0c0-1.8.9-3 1.9-3.9.2 1.3 1 2.2 1.9 2.4C11.2 9.7 11 7.1 12 4.5z" />
    </g>
    <g v-else-if="glyph === 'beer'">
      <rect x="7" y="9" width="8" height="9.5" rx="1.2" fill="#fff" />
      <path d="M15 11h1.4a1.8 1.8 0 0 1 1.8 1.8v1.4a1.8 1.8 0 0 1-1.8 1.8H15" fill="none" stroke="#fff" stroke-width="1.6" />
      <path d="M6.4 9.4a2 2 0 0 1 1.9-2.6 2.6 2.6 0 0 1 4.6-.4 2.1 2.1 0 0 1 2.9 2.2l-.2.8H6.6z" fill="#fff" />
      <path d="M9.5 11.5v5M12.5 11.5v5" :stroke="colour" stroke-width="1.1" stroke-linecap="round" opacity="0.55" />
    </g>
  </svg>
</template>

<script>
import { DEFAULT_SPORT, REACTION_COLOURS, reactionGlyph } from '@/services/chatReactions';

// One reaction, drawn by the app (not an emoji, which every system draws its
// own way). Decorative: the button holding it carries the label.
export default {
  name: 'ChatReactionIcon',
  props: {
    reaction: { type: String, required: true },
    sport: { type: String, default: DEFAULT_SPORT },
    size: { type: Number, default: 20 },
  },
  computed: {
    glyph() {
      return reactionGlyph(this.reaction, this.sport);
    },
    colour() {
      return REACTION_COLOURS[this.reaction] || '#888';
    },
  },
};
</script>
