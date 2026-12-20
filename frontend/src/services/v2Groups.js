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
// for api.signup / api.createGroup. field is 'name', 'first', 'second' or
// 'city'. city is the one picked in CityPickerV2 ({ id, name, ... }); the
// group's kick-off times are typed and shown on its clock.
export function buildNewGroup({ name, first, second, city }) {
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
  if (!city || !city.id) return { field: 'city', error: messageKey('apiError.group_city_required') };
  return { group: { name: groupName, teams, city: { id: city.id, name: city.name } } };
}

// Which field a backend refusal is about, so the page can show it there.
export function fieldOfGroupError(code) {
  switch (code) {
    case 'group_name_required':
    case 'group_name_too_long':
      return 'name';
    case 'team_names_identical':
      return 'second';
    case 'group_city_required':
    case 'group_city_not_found':
      return 'city';
    default:
      return '';
  }
}

// The create/join pop-up (GroupDialogV2) lives in the URL, so a link can open
// it: ?group=create, or ?group=join with an optional ?code=CODE. Not
// ?invite=: the welcome page already reads ?invite=expired.
export function groupDialogOf(query = {}) {
  const mode = query.group === 'create' || query.group === 'join' ? query.group : '';
  if (!mode) return null;
  const invite = mode === 'join' && typeof query.code === 'string' ? query.code : '';
  return { mode, invite };
}

// The query with the pop-up open in `mode`, or closed (mode '').
export function withGroupDialog(query = {}, mode = '') {
  const rest = { ...query };
  delete rest.group;
  if (mode !== 'join') delete rest.code;
  return mode ? { ...rest, group: mode } : rest;
}
