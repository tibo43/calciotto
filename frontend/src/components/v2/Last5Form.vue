<template>
  <!-- "Last 5": the group's last five matches, oldest on the left, drawn as
       dots (Design's option A): filled accent dot = bet won, hollow grey ring
       = bet lost, short grey dash = no bet (or a match the group has not
       played yet). One labelled image: the dots are decorative, the label
       reads the whole row. Only this template and the .form rules in
       design-v2-ui.css draw a slot; each one also carries its points
       (slot.points) should the style ever show them. -->
  <span class="form" role="img" :aria-label="label">
    <span class="form-k" aria-hidden="true">{{ $t('predictions.cols.last5') }}</span>
    <span class="form-dots" aria-hidden="true">
      <svg v-for="(slot, i) in cells" :key="i" class="form-cell" :class="'is-' + slot.state" viewBox="0 0 12 12"
        width="12" height="12" focusable="false">
        <circle v-if="slot.state === 'won'" cx="6" cy="6" r="5" />
        <circle v-else-if="slot.state === 'lost'" cx="6" cy="6" r="4.25" />
        <rect v-else x="3" y="5.25" width="6" height="1.5" rx="0.75" />
      </svg>
    </span>
  </span>
</template>

<script>
const SLOTS = 5;

export default {
  name: 'Last5Form',
  props: {
    // PredictionStandingRow.Last5, oldest first: [{ MatchID, Result: "won" |
    // "lost" | "none", Points }], fewer than five when the group has played
    // fewer matches.
    results: { type: Array, default: () => [] },
  },
  computed: {
    played() {
      return this.results.slice(-SLOTS).map((slot) => ({
        state: slot && (slot.Result === 'won' || slot.Result === 'lost') ? slot.Result : 'none',
        points: Number(slot && slot.Points) || 0,
      }));
    },
    // Matches the group has not played yet fill the left with a dash, as before.
    cells() {
      return [...Array(SLOTS - this.played.length).fill({ state: 'pad', points: 0 }), ...this.played];
    },
    label() {
      const words = this.played.map((slot) => this.$t(`predictions.form.${slot.state}`));
      return this.$t('predictions.formLabel', { results: words.join(', ') });
    },
  },
};
</script>
