// Group chat: the pure parts (no network, no DOM), shared by ChatV2.vue,
// ChatLink.vue and services/chatUnread.js.
//
// A message is the backend's ChatMessageEntry: { id, author_id, author_name,
// text, created_at }. Days and times are the device's own time zone.
import { getToken } from '@/services/api';
import { dateLabel, formatDate, activeTag, monthName, weekdayName } from '@/services/intl';

export const CHAT_FEATURE = 'chat';
// The backend's ChatMaxMessageLength, in runes.
export const CHAT_MAX_LENGTH = 1000;
// From this many runes the composer shows a counter.
export const CHAT_COUNTER_FROM = 900;
// Messages from one author closer than this stay in one group of bubbles.
export const GROUP_GAP_MS = 5 * 60 * 1000;
// What the API names a deleted account (English, from the backend).
export const DELETED_ACCOUNT_NAME = 'Deleted account';

// The clock of the message times: 24 h in every language, English included,
// in the chat only (Thibaut's choice; the rest of the app keeps each
// language's own clock, see services/intl.js). Drop `hourCycle` to follow
// the app again.
export const CHAT_TIME_OPTIONS = { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' };

export const hasChatFeature = (features) => Array.isArray(features) && features.includes(CHAT_FEATURE);

// The player id of the session's token ('' when signed out).
export function currentPlayerId() {
  const token = getToken();
  if (!token) return '';
  try {
    const payload = JSON.parse(atob(token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')));
    return payload.player_id || '';
  } catch {
    return '';
  }
}

// The backend counts runes (code points), not UTF-16 units.
export const runeCount = (text) => [...String(text || '')].length;
export const trimmedRunes = (text) => runeCount(String(text || '').trim());
export const canSend = (text) => {
  const n = trimmedRunes(text);
  return n > 0 && n <= CHAT_MAX_LENGTH;
};

// Merges messages by id (one can arrive from the stream, a history page and
// its own POST) and keeps them in id order, the server's order.
export function mergeMessages(current, incoming) {
  const byId = new Map();
  for (const message of current || []) byId.set(message.id, message);
  for (const message of incoming || []) {
    if (message && message.id) byId.set(message.id, message);
  }
  return [...byId.values()].sort((a, b) => a.id - b.id);
}

export const isDeletedAccount = (name) => name === DELETED_ACCOUNT_NAME;

export function initialsOf(name) {
  if (isDeletedAccount(name)) return '?';
  const words = String(name || '').trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) return '?';
  const first = [...words[0]][0] || '';
  const second = words.length > 1 ? [...words[words.length - 1]][0] : ([...words[0]][1] || '');
  return (first + second).toUpperCase();
}

const localDayKey = (date) => `${date.getFullYear()}-${date.getMonth() + 1}-${date.getDate()}`;

// The thread as rows to render, in order:
//   { type: 'day', key, date }      a date separator
//   { type: 'new', key }            « New messages », before `firstUnreadId`
//   { type: 'group', key, mine, authorId, authorName, initials, items }
// A group is one author, one local day, each message at most 5 minutes
// after the previous one, never split across « New messages ». `pending`
// are my own unsent messages ({ localId, text, created_at, status }); they
// come last.
export function buildThread(messages, { myId = '', firstUnreadId = 0, pending = [] } = {}) {
  const rows = [];
  let lastDay = '';
  let group = null;
  for (const message of [...(messages || []), ...(pending || [])]) {
    const date = new Date(message.created_at);
    const valid = !Number.isNaN(date.getTime());
    const day = valid ? localDayKey(date) : lastDay;
    if (day !== lastDay) {
      rows.push({ type: 'day', key: `day-${day}`, date });
      lastDay = day;
      group = null;
    }
    if (firstUnreadId && message.id === firstUnreadId) {
      rows.push({ type: 'new', key: 'new' });
      group = null;
    }
    const mine = Boolean(message.localId) || (Boolean(myId) && message.author_id === myId);
    const last = group && group.items[group.items.length - 1];
    const close = Boolean(last) && valid
      && (date.getTime() - new Date(last.created_at).getTime()) <= GROUP_GAP_MS;
    if (group && close && group.mine === mine && (mine || group.authorId === message.author_id)) {
      group.items.push(message);
    } else {
      group = {
        type: 'group',
        key: `g-${message.id || message.localId}`,
        mine,
        authorId: message.author_id,
        authorName: message.author_name,
        initials: initialsOf(message.author_name),
        items: [message],
      };
      rows.push(group);
    }
  }
  return rows;
}

// The first message from someone else after the read marker, where the
// thread draws « New messages » (0: none).
export function firstUnreadAfter(messages, lastReadId, myId) {
  if (!lastReadId) return 0;
  const found = (messages || []).find((message) => message.id > lastReadId && message.author_id !== myId);
  return found ? found.id : 0;
}

export const formatMessageTime = (value) => formatDate(value, CHAT_TIME_OPTIONS);

// « Today », « Yesterday » (Intl.RelativeTimeFormat), else the app's date
// label (« Wed 2 Dec » in English, Intl's own text elsewhere). `now` is
// injectable for tests.
export function formatDayLabel(date, now = new Date()) {
  if (!(date instanceof Date) || Number.isNaN(date.getTime())) return '';
  const startOf = (value) => new Date(value.getFullYear(), value.getMonth(), value.getDate()).getTime();
  const days = Math.round((startOf(date) - startOf(now)) / 86400000);
  if (days === 0 || days === -1) {
    const text = new Intl.RelativeTimeFormat(activeTag(), { numeric: 'auto' }).format(days, 'day');
    return text.charAt(0).toUpperCase() + text.slice(1);
  }
  return dateLabel(date, { weekday: 'short', day: 'numeric', month: 'short' },
    () => `${weekdayName(date)} ${date.getDate()} ${monthName(date)}`);
}

// « 2026-2027 » → « 26-27 », for the season select of a narrow header.
export const shortSeason = (season) => {
  const match = /^(\d{4})-(\d{4})$/.exec(String(season || ''));
  return match ? `${match[1].slice(2)}-${match[2].slice(2)}` : String(season || '');
};
