// The header bubble's unread count, worked out on the device: the API has no
// unread counter and no read marker (PR #98). Kept on its own so that it can
// be switched off (CHAT_UNREAD_BADGE = false: a bubble with no badge, no
// extra request) without touching the rest of the chat.
//
// - The read marker is the last message id seen on the chat page, per
//   device, per player and per group (localStorage), so it is not shared
//   between devices.
// - Only the active group is counted, from its latest history page (50
//   messages): past that the badge reads « 50+ ».
// - At most one request every 2 minutes, and only while the page is visible
//   (each one can wake Neon).
// - First run with no marker: the newest id becomes the marker, no badge.
import { reactive } from 'vue';
import { getChatMessages } from '@/services/api';
import { currentPlayerId } from '@/services/chatThread';

export const CHAT_UNREAD_BADGE = true;
export const UNREAD_CAP = 50;
export const UNREAD_INTERVAL_MS = 2 * 60 * 1000;

export const chatUnread = reactive({ groupId: '', count: 0, capped: false });

const lastCheck = new Map();
let inFlight = null;

const markerKey = (playerId, groupId) => `calciotto-chat-read:${playerId}:${groupId}`;

export function readMarker(groupId, playerId = currentPlayerId()) {
  if (!groupId || !playerId) return 0;
  try {
    return Number(localStorage.getItem(markerKey(playerId, groupId))) || 0;
  } catch {
    return 0;
  }
}

// Called by the chat page when the bottom of the thread is on screen. Never
// moves the marker back.
export function markChatRead(groupId, id, playerId = currentPlayerId()) {
  if (!groupId || !playerId || !id) return;
  if (Number(id) > readMarker(groupId, playerId)) {
    try {
      localStorage.setItem(markerKey(playerId, groupId), String(id));
    } catch {
      // Private mode with no storage: the badge just stays at 0.
    }
  }
  if (chatUnread.groupId === groupId) {
    chatUnread.count = 0;
    chatUnread.capped = false;
  }
}

// The count for one history page and a marker: my own messages never
// count, and the badge stops at « 50+ » (a page holds 50 messages).
export function countUnread(messages, lastReadId, myId) {
  const unread = (messages || []).filter((message) => message.id > lastReadId && message.author_id !== myId).length;
  return { count: Math.min(unread, UNREAD_CAP), capped: unread >= UNREAD_CAP };
}

// « 3 », « 50+ », '' at 0.
export const unreadBadgeText = ({ count, capped }) => {
  if (!count) return '';
  return capped ? `${UNREAD_CAP}+` : String(count);
};

// Refreshes the badge for the active group. `now` is injectable for tests.
export async function refreshChatUnread(groupId, { force = false, now = Date.now() } = {}) {
  if (!CHAT_UNREAD_BADGE || !groupId) return chatUnread;
  if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return chatUnread;
  const playerId = currentPlayerId();
  if (!playerId) return chatUnread;
  if (chatUnread.groupId !== groupId) {
    Object.assign(chatUnread, { groupId, count: 0, capped: false });
  }
  const previous = lastCheck.get(groupId);
  if (!force && previous !== undefined && now - previous < UNREAD_INTERVAL_MS) return chatUnread;
  if (inFlight) return inFlight;
  lastCheck.set(groupId, now);
  inFlight = (async () => {
    try {
      const { messages } = await getChatMessages(groupId);
      if (chatUnread.groupId !== groupId) return chatUnread;
      const marker = readMarker(groupId, playerId);
      if (!marker) {
        const newest = messages.length ? messages[messages.length - 1].id : 0;
        if (newest) markChatRead(groupId, newest, playerId);
        Object.assign(chatUnread, { count: 0, capped: false });
        return chatUnread;
      }
      Object.assign(chatUnread, countUnread(messages, marker, playerId));
    } catch {
      // A failed check keeps the last count; the next trigger tries again.
    } finally {
      inFlight = null;
    }
    return chatUnread;
  })();
  return inFlight;
}

export function resetChatUnread() {
  lastCheck.clear();
  inFlight = null;
  Object.assign(chatUnread, { groupId: '', count: 0, capped: false });
}
