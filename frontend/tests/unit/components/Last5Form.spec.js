import { mount } from '@vue/test-utils';
import Last5Form from '@/components/v2/Last5Form.vue';

const slot = (Result, Points = 0) => ({ MatchID: 'm', Result, Points });
const form = (results) => mount(Last5Form, { props: { results: results.map((r) => (typeof r === 'string' ? slot(r, r === 'won' ? 0.8 : r === 'lost' ? -1 : 0) : r)) } });
const kinds = (wrapper) => wrapper.findAll('.form-cell').map((cell) => cell.classes().find((c) => c.startsWith('is-')));

describe('Last5Form', () => {
  it("draws the group's last five matches, oldest on the left", () => {
    const w = form(['won', 'none', 'none', 'none', 'lost']);
    expect(kinds(w)).toEqual(['is-won', 'is-none', 'is-none', 'is-none', 'is-lost']);
  });

  it('draws Claudio\'s single early bet as "● – – – –": SVG dots, no emoji or letters', () => {
    const w = form(['won', 'none', 'none', 'none', 'none']);
    expect(kinds(w)).toEqual(['is-won', 'is-none', 'is-none', 'is-none', 'is-none']);
    const cells = w.findAll('.form-cell');
    expect(cells.every((c) => c.element.tagName.toLowerCase() === 'svg')).toBe(true);
    // Filled dot r=5, hollow ring r=4.25, a 6x1.5 rounded dash, all in a 12px box.
    expect(cells[0].get('circle').attributes('r')).toBe('5');
    expect(cells[1].get('rect').attributes()).toMatchObject({ width: '6', height: '1.5', rx: '0.75' });
    expect(form(['lost']).findAll('.form-cell')[4].get('circle').attributes('r')).toBe('4.25');
    cells.forEach((c) => expect(c.attributes()).toMatchObject({ width: '12', height: '12', viewBox: '0 0 12 12' }));
    expect(w.get('.form-dots').text()).toBe('');
    expect(w.text()).not.toMatch(/[✔✘❌●○]/u);
  });

  it('pads the left with dashes when the group has played fewer than five matches', () => {
    const w = form(['won', 'lost']);
    expect(kinds(w)).toEqual(['is-pad', 'is-pad', 'is-pad', 'is-won', 'is-lost']);
  });

  it('keeps only the five newest if given more, and tolerates a missing field', () => {
    expect(kinds(form(['lost', 'won', 'won', 'won', 'won', 'won']))).toEqual(Array(5).fill('is-won'));
    expect(kinds(mount(Last5Form))).toEqual(Array(5).fill('is-pad'));
  });

  it('is one labelled image: the row says the results, the icons are hidden', () => {
    const w = form(['won', 'none', 'lost']);
    const root = w.get('.form');
    expect(root.attributes('role')).toBe('img');
    expect(root.attributes('aria-label')).toBe('Last 5 matches: won, no bet, lost');
    expect(w.get('.form-dots').attributes('aria-hidden')).toBe('true');
    expect(w.get('.form-k').attributes('aria-hidden')).toBe('true');
  });

  it('does not label the matches that were not played', () => {
    expect(form(['won']).get('.form').attributes('aria-label')).toBe('Last 5 matches: won');
  });
});
