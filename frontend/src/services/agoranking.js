// Display helpers for the Agoranking tab (RankingsV2.vue). The ranking itself
// is computed by the backend (GET /standings/agoranking): rows arrive already
// sorted, with the unrounded rating.

import { t } from '@/i18n';
import { formatDecimal } from '@/services/intl';

// Hidden feature (GET /players/me/features), matching models.FeatureAgoranking.
export const AGORANKING_FEATURE = 'agoranking';

export function formatRating(rating) {
  const value = Number(rating);
  return Number.isFinite(value) ? formatDecimal(value) : '–';
}

export function pointsLabel(points) {
  return t('unit.points', points);
}

export function recordLine(row) {
  return t('rankings.agr.record', { won: row.Won, drawn: row.Drawn, lost: row.Lost, points: pointsLabel(row.Points) });
}

// Mobile card line of a ranked player: "8 M · 4W 2D 2L · 14 pts".
export function rankedLine(row) {
  return t('rankings.agr.rankedLine', { played: row.Played, record: recordLine(row) });
}

export function emptyAgoranking() {
  return { Matches: 0, N: 0, GroupAverage: 0, Ranked: [], Unranked: [] };
}

// Accepts whatever the API returned and always gives back the full shape.
export function normalizeAgoranking(data) {
  const base = emptyAgoranking();
  if (!data || typeof data !== 'object') return base;
  return {
    ...base,
    ...data,
    Ranked: Array.isArray(data.Ranked) ? data.Ranked : [],
    Unranked: Array.isArray(data.Unranked) ? data.Unranked : [],
  };
}

// The steps behind one player's rating, with their own numbers, for the
// detail pop-up: [{ key, label, how, value }], the last one the rating
// itself (or, for a player not ranked yet, the matches still needed). The
// rating shown is the backend's, never recomputed from the rounded values
// written beside it.
export function ratingSteps(row, data) {
  const played = Number(row.Played) || 0;
  const points = Number(row.Points) || 0;
  const n = Number(data.N) || 0;
  const average = Number(data.GroupAverage) || 0;
  const ranked = played >= n && n > 0;
  const steps = [
    {
      key: 'played',
      label: t('rankings.agr.detail.played'),
      how: t('rankings.agr.detail.playedHow', { won: row.Won, drawn: row.Drawn, lost: row.Lost }),
      value: String(played),
    },
    {
      key: 'points',
      label: t('rankings.agr.detail.points'),
      how: t('rankings.agr.detail.pointsHow', {
        wins: t('rankings.agr.detail.wins', Number(row.Won) || 0),
        draws: t('rankings.agr.detail.draws', Number(row.Drawn) || 0),
      }),
      value: pointsLabel(points),
    },
    {
      key: 'perMatch',
      label: t('rankings.agr.detail.perMatch'),
      how: t('rankings.agr.detail.perMatchHow', { points, played }),
      value: formatDecimal(played ? points / played : 0),
    },
    {
      key: ranked ? 'added' : 'needed',
      label: t(ranked ? 'rankings.agr.detail.added' : 'rankings.agr.detail.needed'),
      how: t('rankings.agr.detail.addedHow', { n: Number(data.Matches) || 0 }, Number(data.Matches) || 0),
      value: String(n),
    },
  ];
  if (!ranked) return steps;
  return [
    ...steps,
    {
      key: 'average',
      label: t('rankings.agr.detail.average'),
      how: t('rankings.agr.detail.averageHow'),
      value: formatDecimal(average),
    },
    {
      key: 'rating',
      label: t('rankings.agr.detail.rating'),
      how: t('rankings.agr.detail.ratingHow', { points, n, average: formatDecimal(average), played }),
      value: formatRating(row.Rating),
    },
  ];
}

// The sentence under the steps: what the "average" matches do to a ranked
// player's rating, or how many matches a player not ranked yet still needs.
export function ratingSummary(row, data) {
  const played = Number(row.Played) || 0;
  const n = Number(data.N) || 0;
  if (n > 0 && played >= n) {
    return t('rankings.agr.detail.why', { n, average: formatDecimal(Number(data.GroupAverage) || 0) }, n);
  }
  const missing = Math.max(n - played, 0);
  return t('rankings.agr.detail.toGo', { n: missing }, missing);
}
