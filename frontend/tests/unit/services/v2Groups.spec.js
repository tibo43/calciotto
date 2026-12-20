import { buildNewGroup, fieldOfGroupError, MAX_GROUP_NAME_LENGTH, MAX_TEAM_NAME_LENGTH } from '@/services/v2Groups';
import { showText } from '@/i18n';

const reason = (result) => [result.field, showText(result.error)];
const ROME = { id: 3169070, name: 'Roma', region: 'Lazio', country_code: 'IT', time_zone: 'Europe/Rome' };

describe('buildNewGroup', () => {
  it('trims the three names', () => {
    expect(buildNewGroup({ name: '  Thursday Five ', first: ' Reds', second: 'Blues ', city: ROME }))
      .toEqual({ group: { name: 'Thursday Five', teams: ['Reds', 'Blues'], city: { id: 3169070, name: 'Roma' } } });
  });

  it('names the first problem and its field, in the order the fields are shown', () => {
    expect(reason(buildNewGroup({ name: ' ', first: '', second: '' }))).toEqual(['name', 'Group name must not be empty.']);
    expect(reason(buildNewGroup({ name: 'g'.repeat(MAX_GROUP_NAME_LENGTH + 1), first: 'A', second: 'B' })))
      .toEqual(['name', `Group name must be at most ${MAX_GROUP_NAME_LENGTH} characters.`]);
    expect(reason(buildNewGroup({ name: 'G', first: '', second: '' }))).toEqual(['first', 'Team name must not be empty.']);
    expect(reason(buildNewGroup({ name: 'G', first: 'A', second: 't'.repeat(MAX_TEAM_NAME_LENGTH + 1) })))
      .toEqual(['second', `Team name must be at most ${MAX_TEAM_NAME_LENGTH} characters.`]);
    expect(reason(buildNewGroup({ name: 'G', first: 'Blu ', second: ' BLU' }))).toEqual(['second', 'The two teams need different names.']);
    expect(reason(buildNewGroup({ name: 'G', first: 'A', second: 'B' }))).toEqual(['city', "Choose the group's city."]);
    expect(reason(buildNewGroup({ name: 'G', first: 'A', second: 'B', city: { name: 'Typed, not picked' } })))
      .toEqual(['city', "Choose the group's city."]);
  });

  it('counts characters, not UTF-16 units, like the backend counts runes', () => {
    const emoji = '⚽'.repeat(MAX_GROUP_NAME_LENGTH);
    expect(buildNewGroup({ name: emoji, first: 'A', second: 'B', city: ROME }).group.name).toBe(emoji);
    const flags = '🇮🇹'.repeat(MAX_TEAM_NAME_LENGTH / 2);
    expect(buildNewGroup({ name: 'G', first: flags, second: 'B', city: ROME }).group).toBeTruthy();
  });
});

describe('fieldOfGroupError', () => {
  it('maps a backend refusal to its field', () => {
    expect(fieldOfGroupError('group_name_too_long')).toBe('name');
    expect(fieldOfGroupError('group_name_required')).toBe('name');
    expect(fieldOfGroupError('team_names_identical')).toBe('second');
    expect(fieldOfGroupError('group_city_required')).toBe('city');
    expect(fieldOfGroupError('group_city_not_found')).toBe('city');
    expect(fieldOfGroupError('email_already_used')).toBe('');
    expect(fieldOfGroupError(undefined)).toBe('');
  });
});
