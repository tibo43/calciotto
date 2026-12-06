import { buildNewGroup, fieldOfGroupError, MAX_GROUP_NAME_LENGTH, MAX_TEAM_NAME_LENGTH } from '@/services/v2Groups';
import { showText } from '@/i18n';

const reason = (result) => [result.field, showText(result.error)];

describe('buildNewGroup', () => {
  it('trims the three names', () => {
    expect(buildNewGroup({ name: '  Thursday Five ', first: ' Reds', second: 'Blues ' }))
      .toEqual({ group: { name: 'Thursday Five', teams: ['Reds', 'Blues'] } });
  });

  it('names the first problem and its field, in the order the fields are shown', () => {
    expect(reason(buildNewGroup({ name: ' ', first: '', second: '' }))).toEqual(['name', 'Group name must not be empty.']);
    expect(reason(buildNewGroup({ name: 'g'.repeat(MAX_GROUP_NAME_LENGTH + 1), first: 'A', second: 'B' })))
      .toEqual(['name', `Group name must be at most ${MAX_GROUP_NAME_LENGTH} characters.`]);
    expect(reason(buildNewGroup({ name: 'G', first: '', second: '' }))).toEqual(['first', 'Team name must not be empty.']);
    expect(reason(buildNewGroup({ name: 'G', first: 'A', second: 't'.repeat(MAX_TEAM_NAME_LENGTH + 1) })))
      .toEqual(['second', `Team name must be at most ${MAX_TEAM_NAME_LENGTH} characters.`]);
    expect(reason(buildNewGroup({ name: 'G', first: 'Blu ', second: ' BLU' }))).toEqual(['second', 'The two teams need different names.']);
  });

  it('counts characters, not UTF-16 units, like the backend counts runes', () => {
    const emoji = '⚽'.repeat(MAX_GROUP_NAME_LENGTH);
    expect(buildNewGroup({ name: emoji, first: 'A', second: 'B' }).group.name).toBe(emoji);
    const flags = '🇮🇹'.repeat(MAX_TEAM_NAME_LENGTH / 2);
    expect(buildNewGroup({ name: 'G', first: flags, second: 'B' }).group).toBeTruthy();
  });
});

describe('fieldOfGroupError', () => {
  it('maps a backend refusal to its field', () => {
    expect(fieldOfGroupError('group_name_too_long')).toBe('name');
    expect(fieldOfGroupError('group_name_required')).toBe('name');
    expect(fieldOfGroupError('team_names_identical')).toBe('second');
    expect(fieldOfGroupError('email_already_used')).toBe('');
    expect(fieldOfGroupError(undefined)).toBe('');
  });
});
