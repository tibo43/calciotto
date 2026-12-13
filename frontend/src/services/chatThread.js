// Group chat: the pure parts (no network, no DOM), shared by ChatV2.vue,
// ChatLink.vue and services/chatUnread.js.
//
// A message is the backend's ChatMessageEntry:
//   { id, revision, author_id, author_name, text, created_at,
//     edited_at?, deleted_at?, deleted_by?, pinned_at?, pinned_by?,
//     mentions: [player ids], gif?: { id, width, height, title } (a GIF
//     from GIPHY, the text then empty), reply_to?: { id, author_id,
//     author_name, text, gif?, deleted }, reactions: [{ reaction, player_ids }] }
// Every change to a message (edit, delete, pin, reaction) sends it again in
// full at a higher revision; the page keeps the highest revision of each.
// Days and times are the device's own time zone.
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

// The reactions, in the order of the reaction bar. These are the keys the
// API stores, never renamed: the drawing and the label of each belong to the
// frontend (and "great" may one day be drawn per sport).
export const CHAT_REACTIONS = ['like', 'great', 'clap', 'funny', 'fire', 'beer'];
// The backend's ChatSearchMinLength, in runes.
export const CHAT_SEARCH_MIN_LENGTH = 2;
// The backend's ChatMaxMentions.
export const CHAT_MAX_MENTIONS = 20;
// While the player types, tell the others at most this often
// (sendChatTyping); the server allows a burst of 3 then one every 2 s.
export const CHAT_TYPING_SEND_EVERY_MS = 3000;
// Show someone as typing for this long after their last typing event.
export const CHAT_TYPING_SHOWN_MS = 6000;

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
// its own POST) and keeps them in id order, the server's order. Of two copies
// of one message, the higher revision wins, so a stale history page can't
// undo an edit the stream already delivered.
export function mergeMessages(current, incoming) {
  const byId = new Map();
  for (const message of current || []) byId.set(message.id, message);
  for (const message of incoming || []) {
    if (!message || !message.id) continue;
    const held = byId.get(message.id);
    if (!held || (message.revision || 0) >= (held.revision || 0)) byId.set(message.id, message);
  }
  return [...byId.values()].sort((a, b) => a.id - b.id);
}

// The highest revision held: the stream's resume cursor.
export const latestRevision = (messages) => (messages || [])
  .reduce((max, message) => Math.max(max, message.revision || 0), 0);

// Applies one message from the stream to the loaded window:
//   - a message held: replaced when this revision is higher ('changed');
//   - a message newer than everything held: appended ('added'), unless the
//     window does not reach the latest messages (hasNewer, after a jump),
//     where it would leave a gap: the page then just knows newer messages
//     exist ('ignored');
//   - an older message not held (edited, reacted to, deleted above the
//     loaded window): 'ignored', it comes in fresh when scrolled to.
// Returns { messages, outcome }.
export function applyStreamMessage(messages, entry, { hasNewer = false } = {}) {
  const list = messages || [];
  if (!entry || !entry.id) return { messages: list, outcome: 'ignored' };
  const held = list.find((message) => message.id === entry.id);
  if (held) {
    if ((entry.revision || 0) <= (held.revision || 0)) return { messages: list, outcome: 'ignored' };
    return { messages: list.map((message) => (message.id === entry.id ? entry : message)), outcome: 'changed' };
  }
  const newest = list.length ? list[list.length - 1].id : 0;
  if (entry.id > newest && !hasNewer) return { messages: [...list, entry], outcome: 'added' };
  return { messages: list, outcome: 'ignored' };
}

export const isDeleted = (message) => Boolean(message && message.deleted_at);
export const isEdited = (message) => Boolean(message && message.edited_at && !message.deleted_at);
export const isPinned = (message) => Boolean(message && message.pinned_at);

// Only the author edits, and not once deleted.
// A GIF is not edited (the API refuses it): it is deleted and sent again.
export const canEdit = (message, myId) => Boolean(message && myId) && !isDeleted(message) && !message.gif && message.author_id === myId;
// The author or a group admin deletes.
export const canDelete = (message, myId, isAdmin) => Boolean(message) && !isDeleted(message)
  && (Boolean(isAdmin) || (Boolean(myId) && message.author_id === myId));
// Reacting, replying and pinning need a message that is not deleted.
export const canReact = (message) => Boolean(message) && !isDeleted(message);
export const canPin = (message, isAdmin) => Boolean(isAdmin) && canReact(message);

// My reaction to a message (a CHAT_REACTIONS key), or ''.
export function myReaction(message, myId) {
  if (!message || !myId) return '';
  const group = (message.reactions || []).find((item) => (item.player_ids || []).includes(myId));
  return group ? group.reaction : '';
}

// The chips under a bubble: [{ reaction, count, mine, playerIds }], in the
// order the API sends them (each key's first reaction first), unknown keys
// dropped (a key from a newer backend has no drawing here yet).
export function reactionSummary(message, myId) {
  return ((message && message.reactions) || [])
    .filter((item) => CHAT_REACTIONS.includes(item.reaction) && (item.player_ids || []).length)
    .map((item) => ({
      reaction: item.reaction,
      count: item.player_ids.length,
      mine: Boolean(myId) && item.player_ids.includes(myId),
      playerIds: item.player_ids,
    }));
}

// Whether the message mentions me, or replies to one of my messages.
export const mentionsMe = (message, myId) => Boolean(message && myId) && !isDeleted(message)
  && ((message.mentions || []).includes(myId) || (message.reply_to && message.reply_to.author_id === myId));

// The text split into parts to render, so a mention or a link can be drawn
// without ever injecting HTML: [{ type: 'text' | 'mention' | 'link', text,
// playerId?, href? }]. A mention is "@Name" for a mentioned member, matched
// on the longest name first; `members` is [{ id, name }]. Links are http(s)
// URLs.
export function messageParts(text, mentionIds = [], members = []) {
  const value = String(text || '');
  const names = (members || [])
    .filter((member) => (mentionIds || []).includes(member.id) && member.name)
    .sort((a, b) => b.name.length - a.name.length);
  const escape = (string) => string.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const alternatives = [];
  if (names.length) alternatives.push(`@(?:${names.map((member) => escape(member.name)).join('|')})`);
  alternatives.push('https?:\\/\\/[^\\s<>"]+[^\\s<>".,;:!?)\\]\'"]');
  const pattern = new RegExp(alternatives.join('|'), 'g');
  const parts = [];
  let last = 0;
  for (const match of value.matchAll(pattern)) {
    if (match.index > last) parts.push({ type: 'text', text: value.slice(last, match.index) });
    const token = match[0];
    if (token.startsWith('@')) {
      const member = names.find((item) => `@${item.name}` === token);
      parts.push({ type: 'mention', text: token, playerId: member ? member.id : '' });
    } else {
      parts.push({ type: 'link', text: token, href: token });
    }
    last = match.index + token.length;
  }
  if (last < value.length) parts.push({ type: 'text', text: value.slice(last) });
  return parts;
}

// The mention being typed at the caret: the text after the last "@" that
// starts a word, when no space-separated word has been closed since — what
// the autocomplete filters the members with. null when the caret is not in
// a mention.
export function mentionQuery(text, caret) {
  const before = String(text || '').slice(0, caret === undefined ? undefined : caret);
  const match = /(?:^|\s)@([^\s@]{0,30})$/.exec(before);
  return match ? { query: match[1], start: before.length - match[1].length - 1 } : null;
}

// The ids of `members` still written as "@Name" in the text: what to send as
// mentions (a mention picked then erased is dropped).
export function mentionsInText(text, members = []) {
  const value = String(text || '');
  return (members || [])
    .filter((member) => member.name && value.includes(`@${member.name}`))
    .map((member) => member.id)
    .slice(0, CHAT_MAX_MENTIONS);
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
