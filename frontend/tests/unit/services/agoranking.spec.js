import { formatRating, pointsLabel, recordLine, rankedLine, normalizeAgoranking, emptyAgoranking, ratingSteps, ratingSummary } from '@/services/agoranking';

describe('agoranking display helpers', () => {
  it('shows the rating with two decimals', () => {
    expect(formatRating(1.6149)).toBe('1.61');
    expect(formatRating(1.665)).toBe('1.67');
    expect(formatRating(2)).toBe('2.00');
    expect(formatRating(0)).toBe('0.00');
    expect(formatRating(undefined)).toBe('–');
  });

  it('says pt for a single point and pts otherwise', () => {
    expect(pointsLabel(0)).toBe('0 pts');
    expect(pointsLabel(1)).toBe('1 pt');
    expect(pointsLabel(14)).toBe('14 pts');
  });

  it('builds the mobile lines', () => {
    const row = { Played: 8, Won: 4, Drawn: 2, Lost: 2, Points: 14 };
    expect(rankedLine(row)).toBe('8 M · 4W 2D 2L · 14 pts');
    expect(recordLine({ Played: 1, Won: 0, Drawn: 1, Lost: 0, Points: 1 })).toBe('0W 1D 0L · 1 pt');
  });

  it('always returns the full shape', () => {
    expect(normalizeAgoranking(null)).toEqual(emptyAgoranking());
    expect(normalizeAgoranking({ Matches: 3, N: 1, Ranked: null })).toEqual({ Matches: 3, N: 1, GroupAverage: 0, Ranked: [], Unranked: [] });
    const ranked = [{ PlayerID: 'a' }];
    expect(normalizeAgoranking({ Ranked: ranked }).Ranked).toBe(ranked);
  });

  it("details a ranked player's rating with their own numbers, keeping the backend's rating", () => {
    const data = { Matches: 9, N: 3, GroupAverage: 1.42 };
    const row = { Played: 9, Won: 6, Drawn: 2, Lost: 1, Points: 20, Rating: 2.0217 };
    expect(ratingSteps(row, data).map(({ key, how, value }) => [key, how, value])).toEqual([
      ['played', '6W 2D 1L', '9'],
      ['points', '6 wins × 3 + 2 draws × 1', '20 pts'],
      ['perMatch', '20 ÷ 9', '2.22'],
      ['added', "A third of the group's 9 matches, rounded up", '3'],
      ['average', 'Points per match, all players together', '1.42'],
      ['rating', '(20 + 3 × 1.42) ÷ (9 + 3)', '2.02'],
    ]);
    expect(ratingSummary(row, data)).toBe('The 3 “average” matches pull the points per match towards the group average (1.42). The more matches played, the less they weigh.');
    expect(ratingSummary(row, { ...data, N: 1 })).toBe('The 1 “average” match pulls the points per match towards the group average (1.42). The more matches played, the less it weighs.');
  });

  it('gives a player not ranked yet the matches still needed instead of a rating', () => {
    const data = { Matches: 1, N: 3, GroupAverage: 1 };
    const row = { Played: 2, Won: 1, Drawn: 0, Lost: 1, Points: 3, Rating: 1.4 };
    const steps = ratingSteps(row, data);
    expect(steps.map((step) => step.key)).toEqual(['played', 'points', 'perMatch', 'needed']);
    expect(steps[1].how).toBe('1 win × 3 + 0 draws × 1');
    expect(steps[3].how).toBe("A third of the group's 1 match, rounded up");
    expect(ratingSummary(row, data)).toBe('Not ranked yet: 1 more match to go.');
  });
});
