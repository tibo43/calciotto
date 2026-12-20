import { formatDate } from '@/services/intl';

// RFC3339 formatting for the scheduling fields of POST /matches.
//
// The backend derives a scheduled match's calendar day (and therefore its
// season) from `scheduled_at` **in the offset the client sent**, so the string
// has to carry the UTC offset of the zone the time was typed in: the group's
// (see "The group's zone" below), else the browser's.
//
// This is why nothing here goes through `Date.prototype.toISOString()`: that
// always returns UTC with a `Z` suffix, which silently moves a late-evening
// kick-off to the previous day for anyone east of Greenwich — 00:30 in Paris
// becomes `22:30Z` on the day before, and the match lands on the wrong date.
// `<input type="datetime-local">` has the mirror-image problem: its value
// (`YYYY-MM-DDTHH:MM`) carries no offset at all, so it goes through here too.

// Turns a `Date.prototype.getTimezoneOffset()` value into an RFC3339 offset.
//
// getTimezoneOffset() is minutes to *add to local time to get UTC*, i.e. the
// sign is the opposite of the one RFC3339 wants: Paris in summer reports -120
// and must be written `+02:00`. Half-hour and quarter-hour zones (India +05:30,
// Nepal +05:45, Newfoundland -03:30) are why the remainder is kept rather than
// dividing by 60 and dropping it.
export const formatUTCOffset = (offsetMinutes) => {
  const sign = offsetMinutes > 0 ? '-' : '+';
  const total = Math.abs(offsetMinutes);
  const hours = Math.floor(total / 60).toString().padStart(2, '0');
  const minutes = (total % 60).toString().padStart(2, '0');
  return `${sign}${hours}:${minutes}`;
};

// ---------------------------------------------------------------------------
// The group's zone.
//
// A kick-off is typed and shown on the clock of the group's city
// (Group.time_zone, from its city), not of the phone looking at it: an admin
// travelling to Rio who types 19:45 for a match in Rome means 19:45 in Rome,
// and a player on holiday wants the time printed on the invitation, not a
// conversion. The page that loads a group sets its zone here
// (resolveActiveGroup, findMatchInMyGroups); until one does, or when the zone
// is unknown to this browser, the browser's own zone is used, as before.
//
// Only the kick-off and sign-up times go through it. Chat times stay on the
// viewer's clock, and calendar days (Match.Date) have no zone at all.

let groupTimeZone = '';

const isValidTimeZone = (zone) => {
  try {
    new Intl.DateTimeFormat('en-US', { timeZone: zone }).format(0);
    return true;
  } catch {
    return false;
  }
};

export const setGroupTimeZone = (zone) => {
  groupTimeZone = zone && isValidTimeZone(zone) ? zone : '';
};

export const getGroupTimeZone = () => groupTimeZone;

// Whether the browser's own zone gives the same clock as the group's: false
// for a player abroad, whose screens then say which clock they read.
export const sameClockAsGroup = (at = new Date()) => {
  if (!groupTimeZone) return true;
  return zoneOffsetMinutes(at.getTime(), groupTimeZone) === -at.getTimezoneOffset();
};

// The zone's offset from UTC at an instant, in minutes (Rome in winter: 60).
const zoneOffsetMinutes = (ms, zone) => {
  const parts = {};
  new Intl.DateTimeFormat('en-US', {
    timeZone: zone, hourCycle: 'h23',
    year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric',
  }).formatToParts(new Date(ms)).forEach(({ type, value }) => { parts[type] = Number(value); });
  const asUTC = Date.UTC(parts.year, parts.month - 1, parts.day, parts.hour, parts.minute, parts.second);
  return Math.round((asUTC - Math.floor(ms / 1000) * 1000) / 60000);
};

// The instant as a Date whose *local* fields (getHours, getDate...) read the
// group's clock, so every formatter written for local dates prints the
// group's time without knowing about zones. The browser's own zone (the
// value as it is) when no group zone is set. A wall-clock time the browser's
// own zone skips (its DST gap) moves by an hour; kick-offs at 2 a.m. on the
// night the clocks change are not a case worth more code.
export const groupWallClock = (value) => {
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime()) || !groupTimeZone) return date;
  const shifted = new Date(date.getTime() + zoneOffsetMinutes(date.getTime(), groupTimeZone) * 60000);
  return new Date(shifted.getUTCFullYear(), shifted.getUTCMonth(), shifted.getUTCDate(),
    shifted.getUTCHours(), shifted.getUTCMinutes(), shifted.getUTCSeconds());
};

// The UTC offset, in getTimezoneOffset's sign convention, of a wall-clock
// time typed in `zone`. The zone's offset just before and after can differ
// (DST), so it is computed twice: once from the time read as UTC, once from
// the instant that gives.
const typedOffset = (year, month, day, hours, minutes, seconds, zone) => {
  const asUTC = Date.UTC(year, month - 1, day, hours, minutes, seconds);
  const first = zoneOffsetMinutes(asUTC, zone);
  const second = zoneOffsetMinutes(asUTC - first * 60000, zone);
  return -second;
};

// Combines a calendar day (`YYYY-MM-DD`, what the modal's hand-rolled picker
// produces) and a wall-clock time (`HH:MM` or `HH:MM:SS`, what an
// `<input type="time">` produces) into `YYYY-MM-DDTHH:MM:SS±HH:MM`.
//
// The time is read on the group's clock (`zone`, the group's zone by
// default), else the browser's. The offset is the one in force at that very
// time rather than today's, so a match scheduled across a DST boundary is
// stamped with the right one.
//
// Returns '' for missing/malformed input — callers validate before submitting,
// and an empty string is never a valid scheduling field.
export const toLocalRFC3339 = (day, time, zone = groupTimeZone) => {
  if (!day || !time) return '';

  const dayParts = day.split('-').map(Number);
  const timeParts = time.split(':').map(Number);
  if (dayParts.length !== 3 || timeParts.length < 2) return '';
  if (dayParts.some(Number.isNaN) || timeParts.some(Number.isNaN)) return '';

  const [year, month, dayOfMonth] = dayParts;
  const [hours, minutes] = timeParts;
  const seconds = timeParts.length > 2 ? timeParts[2] : 0;

  const local = new Date(year, month - 1, dayOfMonth, hours, minutes, seconds);
  if (Number.isNaN(local.getTime())) return '';

  const pad = (value) => value.toString().padStart(2, '0');
  const datePart = `${year}-${pad(month)}-${pad(dayOfMonth)}`;
  const timePart = `${pad(hours)}:${pad(minutes)}:${pad(seconds)}`;

  const offset = zone
    ? typedOffset(year, month, dayOfMonth, hours, minutes, seconds, zone)
    : local.getTimezoneOffset();
  return `${datePart}T${timePart}${formatUTCOffset(offset)}`;
};

// Same thing for a raw `<input type="datetime-local">` value, which packs the
// day and the time into one offset-less string.
export const dateTimeLocalToRFC3339 = (value) => {
  if (!value) return '';
  const [day, time] = value.split('T');
  return toLocalRFC3339(day, time);
};

// ---------------------------------------------------------------------------
// Display formatting for the timestamps the backend hands back.
//
// The mirror image of the two functions above: those turn what the user typed
// into an RFC3339 string for the backend, these turn an RFC3339 string from the
// backend into something readable. Both directions live here so there is one
// date path in the app rather than a hand-rolled `toLocaleString` call in each
// component that happens to need one.
//
// The language is the active one (intl.js: en-US in English, so the examples
// below hold there).
//
// Rendering is on the group's clock (groupWallClock, above), else the
// browser's: never in the offset the string happens to carry, which `Date` has
// already resolved to an instant by then.

// Accepts an RFC3339 string, a Date, or anything Date can parse; returns null
// for empty/unparseable input so the callers below can degrade to '' instead of
// rendering "Invalid Date" at the user.
const toDate = (value) => {
  if (!value) return null;
  const date = value instanceof Date ? value : new Date(value);
  return Number.isNaN(date.getTime()) ? null : groupWallClock(date);
};

// Full kick-off / sign-ups-open line, e.g. "Sun, Sep 6, 2026, 8:30 PM".
// Weekday included on purpose: a calciotto is a recurring weekly fixture, so
// "which day of the week" is the first thing a player checks.
export const formatDateTimeForDisplay = (value) => {
  const date = toDate(value);
  if (!date) return '';
  return formatDate(date, {
    weekday: 'short',
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
  });
};

// The compact variant for a match card in the carousel, e.g.
// "Sep 6, 2026, 8:30 PM" — no weekday, since the card has room for one line.
export const formatDateTimeShort = (value) => {
  const date = toDate(value);
  if (!date) return '';
  return formatDate(date, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
  });
};

// ---------------------------------------------------------------------------
// Calendar days (`Match.Date`, the `YYYY-MM-DD` the Go `Date` type marshals to)
// — a different kind of value from the timestamps above, with a trap of its own.
//
// `new Date('2026-09-06')` is specified to parse a date-*only* string as UTC
// midnight, so formatting the result in the browser's zone renders the
// *previous* day for anyone west of Greenwich: a match played on Sep 6 shows up
// as Sep 5 in New York. (A date-*time* string with no offset parses as local
// instead — the inconsistency is in the language, not in the caller.)
//
// The reason the fix is "parse it locally" rather than "render it in UTC" is
// that a calendar day is not an instant. `Match.Date` is the day the group
// played, the same day for every viewer, which is the exact opposite of
// ScheduledAt above: that one is a single instant deliberately shown in each
// viewer's own zone, this one is a label that must not move at all.

// Returns a Date at local midnight on the day `value` names, or null if it
// names none. A full timestamp is handed to Date unchanged — those forms carry
// a time and already parse as local, so the trap above doesn't apply to them.
export const parseCalendarDay = (value) => {
  if (!value) return null;
  if (value instanceof Date) return Number.isNaN(value.getTime()) ? null : value;
  if (typeof value !== 'string') return null;

  const parts = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value.trim());
  if (parts) {
    const [, year, month, day] = parts.map(Number);
    const date = new Date(year, month - 1, day);
    // Rejected rather than accepted: Date rolls an out-of-range day over (Feb
    // 31st becomes Mar 3rd), which would display a day the API never sent.
    if (date.getMonth() !== month - 1 || date.getDate() !== day) return null;
    return date;
  }

  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? null : parsed;
};

// Unparseable input echoes the original string instead of returning '' the way
// the timestamp formatters above do. That is deliberate and the difference is
// the field, not an oversight: a kick-off line can be dropped from a card
// harmlessly, whereas a match's date is the card's identity — showing the raw
// value at least stays diagnosable where a blank would just look broken.
const formatCalendarDayWith = (value, options) => {
  const date = parseCalendarDay(value);
  if (!date) return typeof value === 'string' ? value : '';
  return formatDate(date, options);
};

// "Sun, Sep 6, 2026" — the default: weekday first, since a calciotto is a
// recurring weekly fixture.
export const formatCalendarDay = (value) => formatCalendarDayWith(value, {
  weekday: 'short',
  year: 'numeric',
  month: 'short',
  day: 'numeric',
});

// "Sunday, September 6, 2026" — for the one place with room for it, the match
// detail page's header.
export const formatCalendarDayLong = (value) => formatCalendarDayWith(value, {
  weekday: 'long',
  year: 'numeric',
  month: 'long',
  day: 'numeric',
});

// "Sep 6, 2026" — no weekday, for a match card in the carousel, matching
// formatDateTimeShort's role for a scheduled one.
export const formatCalendarDayShort = (value) => formatCalendarDayWith(value, {
  year: 'numeric',
  month: 'short',
  day: 'numeric',
});

// ---------------------------------------------------------------------------
// Seasons. Mirrors models.SeasonOf (app/internal/models/date.go) exactly —
// a season runs September 1st → August 31st, so a date from September onwards
// belongs to the season starting that same year, an earlier one to the season
// that started the previous year.
//
// This exists on the frontend for exactly one purpose: choosing which season
// to default the selector to. `MatchesAndStandings.vue` used to default to
// whichever season was *last* in the list `GET /standings/seasons` returned —
// which is normally "the current one", but ComputeSeasons deliberately counts
// scheduled matches too (see CLAUDE.md's "Seasons" section), so scheduling a
// match far enough out introduces a season later than today's own and silently
// shifts the default view onto it, away from the history actually in progress.
// `seasonOf(new Date())` answers "what season are we actually in, right now"
// independently of what matches happen to exist — a future scheduled match
// changes the *list* of seasons, but must not change what "today" defaults to.
export const seasonOf = (date) => {
  const year = date.getFullYear();
  // getMonth() is 0-indexed (0 = January), so September is 8.
  const start = date.getMonth() < 8 ? year - 1 : year;
  return `${start}-${start + 1}`;
};
