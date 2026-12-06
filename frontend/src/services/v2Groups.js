import { messageKey } from '@/i18n';

// Creating a group (signup's "Create a group", NewGroupV2.vue). The rules
// mirror the backend's (services.NewGroupSpec.normalize) so the reason shows
// next to the field instead of coming back as a 400; the backend still checks
// everything, and its message names the same rule (apiError.<code>).

export const MAX_GROUP_NAME_LENGTH = 60;
export const MAX_TEAM_NAME_LENGTH = 40;

const runes = (text) => Array.from(text).length;

// Either { field, error } for the first problem (error is a messageKey, so it
// follows a language switch), or { group: { name, teams } } trimmed, ready
// for api.signup / api.createGroup. field is 'name', 'first' or 'second'.
export function buildNewGroup({ name, first, second }) {
  const groupName = String(name || '').trim();
  if (!groupName) return { field: 'name', error: messageKey('apiError.group_name_required') };
  if (runes(groupName) > MAX_GROUP_NAME_LENGTH) {
    return { field: 'name', error: messageKey('apiError.group_name_too_long', { max: MAX_GROUP_NAME_LENGTH }) };
  }
  const teams = [String(first || '').trim(), String(second || '').trim()];
  for (const [index, team] of teams.entries()) {
    const field = index === 0 ? 'first' : 'second';
    if (!team) return { field, error: messageKey('apiError.team_name_required') };
    if (runes(team) > MAX_TEAM_NAME_LENGTH) {
      return { field, error: messageKey('apiError.team_name_too_long', { max: MAX_TEAM_NAME_LENGTH }) };
    }
  }
  if (teams[0].toLocaleLowerCase() === teams[1].toLocaleLowerCase()) {
    return { field: 'second', error: messageKey('apiError.team_names_identical') };
  }
  return { group: { name: groupName, teams } };
}

// Which field a backend refusal is about, so the page can show it there.
export function fieldOfGroupError(code) {
  switch (code) {
    case 'group_name_required':
    case 'group_name_too_long':
      return 'name';
    case 'team_names_identical':
      return 'second';
    default:
      return '';
  }
}
