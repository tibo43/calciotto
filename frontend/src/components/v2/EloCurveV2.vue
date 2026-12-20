<template>
  <section v-if="history" class="sec elo-card">
    <div class="sec-head"><h2>{{ $t('profile.elo.title') }}</h2></div>
    <p class="scope">{{ $t('profile.elo.note', { n: START }) }}</p>
    <p v-if="!points.length" class="elo-empty">{{ $t('profile.elo.empty') }}</p>
    <template v-else>
      <div class="elo-now">
        <div class="elo-rating">{{ rounded(history.rating) }}</div>
        <div class="elo-meta">
          <p class="label">{{ $t('profile.elo.matches', history.games_played) }}</p>
          <p class="elo-last" :class="lastChangeClass">{{ $t('profile.elo.lastChange', { delta: signed(lastDelta) }) }}</p>
        </div>
      </div>
      <svg class="elo-chart" :viewBox="`0 0 ${WIDTH} ${HEIGHT}`" preserveAspectRatio="none" role="img" :aria-label="chartLabel">
        <line class="elo-base" :x1="0" :x2="WIDTH" :y1="baseY" :y2="baseY" vector-effect="non-scaling-stroke" />
        <polyline class="elo-line" :points="polyline" fill="none" vector-effect="non-scaling-stroke" />
      </svg>
      <div class="elo-axis">
        <span>{{ firstDate }}</span>
        <span>{{ $t('profile.elo.start', { n: START }) }}</span>
        <span>{{ lastDate }}</span>
      </div>
    </template>
  </section>
</template>

<script>
import { getMyEloHistory } from '@/services/api';
import { formatCalendarDayShort } from '@/services/datetime';
import { formatNumber } from '@/services/intl';

const WIDTH = 320;
const HEIGHT = 120;
const PAD = 8;
// The rating every player starts at (services.EloStartingRating): the
// dashed line the curve is read against.
const START = 1500;

// The signed-in player's own Elo in one group, and its curve over the
// matches they played (the group's elo-curve feature). Nobody else's
// rating is ever fetched. A failed request just leaves the card out.
export default {
  name: 'EloCurveV2',
  props: { groupId: { type: String, required: true } },
  data() {
    return { history: null, WIDTH, HEIGHT, START };
  },
  computed: {
    points() {
      return (this.history && this.history.points) || [];
    },
    lastDelta() {
      return this.points.length ? this.points[this.points.length - 1].delta : 0;
    },
    lastChangeClass() {
      const delta = Math.round(this.lastDelta);
      if (delta > 0) return 'is-up';
      return delta < 0 ? 'is-down' : '';
    },
    // The curve starts at the starting rating, before the first match.
    series() {
      return [START, ...this.points.map((point) => point.rating)];
    },
    range() {
      const low = Math.min(...this.series);
      const high = Math.max(...this.series);
      const margin = Math.max(10, (high - low) * 0.1);
      return { low: low - margin, high: high + margin };
    },
    baseY() {
      return this.y(START);
    },
    polyline() {
      const step = (WIDTH - 2 * PAD) / (this.series.length - 1);
      return this.series.map((rating, index) => `${(PAD + index * step).toFixed(1)},${this.y(rating).toFixed(1)}`).join(' ');
    },
    firstDate() {
      return this.points.length ? formatCalendarDayShort(this.points[0].date) : '';
    },
    lastDate() {
      return this.points.length ? formatCalendarDayShort(this.points[this.points.length - 1].date) : '';
    },
    chartLabel() {
      return this.$t('profile.elo.chart', {
        from: START, to: this.rounded(this.history.rating), first: this.firstDate, last: this.lastDate,
      });
    },
  },
  watch: {
    groupId() { this.load(); },
  },
  created() {
    this.load();
  },
  methods: {
    async load() {
      this.history = null;
      try {
        const history = await getMyEloHistory(this.groupId);
        this.history = { ...history, points: Array.isArray(history.points) ? history.points : [] };
      } catch {
        this.history = null;
      }
    },
    y(rating) {
      const { low, high } = this.range;
      return PAD + (1 - (rating - low) / (high - low)) * (HEIGHT - 2 * PAD);
    },
    rounded(value) {
      return formatNumber(Math.round(value));
    },
    signed(value) {
      const delta = Math.round(value);
      return delta > 0 ? `+${formatNumber(delta)}` : formatNumber(delta);
    },
  },
};
</script>

<style scoped>
.elo-now {
  display: flex;
  align-items: flex-end;
  gap: 16px;
  margin: 12px 0 16px;
}

.elo-rating {
  font-family: var(--v2-font-display);
  font-weight: 800;
  font-size: clamp(40px, 10vw, 56px);
  line-height: 0.9;
}

.elo-meta p {
  margin: 0;
}

.elo-last {
  font-size: 14px;
  color: var(--v2-text-muted);
  margin-top: 4px !important;
}

.elo-last.is-up {
  color: var(--v2-success);
}

.elo-last.is-down {
  color: var(--v2-danger);
}

.elo-chart {
  display: block;
  width: 100%;
  height: 140px;
}

.elo-line {
  stroke: var(--v2-accent);
  stroke-width: 2.5;
  stroke-linejoin: round;
  stroke-linecap: round;
}

.elo-base {
  stroke: var(--v2-outline);
  stroke-width: 1;
  stroke-dasharray: 4 4;
}

.elo-axis {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  margin: 6px 0 32px;
  font-family: var(--v2-font-label);
  font-size: 10px;
  letter-spacing: 0.08em;
  text-transform: uppercase;
  color: var(--v2-text-muted);
}

.elo-empty {
  margin: 12px 0 32px;
  color: var(--v2-text-muted);
}
</style>
