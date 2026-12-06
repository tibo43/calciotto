// The unread counts of the Agora, for every group at once: the header
// bubble shows their total, the Agora's group picker each group's.
// Kept on its own so that it can be switched off (CHAT_UNREAD_BADGE =
// false: no badge, no extra request) without touching the rest of the chat.
//
// - The read marker is the last message id seen on the chat page, per
//   device, per player and per group (localStorage), so it is not shared
//   between devices. The server keeps none.
// - One request (POST /players/me/chat/unread) sends every marker this
//   device holds and gets back every group of the player: messages from
//   others after the marker, stopping at 50 (« 50+ »).
// - At most one request every 2 minutes, and only while the page is visible
//   (each one can wake Neon).
// - A group with no marker yet (first visit on this device, a group just
//   joined): its newest message becomes the marker, no badge.
import { reactive } from 'vue';
import { getChatUnread } from '@/services/api';
import { currentPlayerId } from '@/services/chatThread';

export const CHAT_UNREAD_BADGE = true;
export const UNREAD_CAP = 50;
export const UNREAD_INTERVAL_MS = 2 * 60 * 1000;

// groups: { [groupId]: { count, capped } }.
export const chatUnread = reactive({ groups: {} });

let lastCheck;
let inFlight = null;

const MARKER_PREFIX = 'calciotto-chat-read:';
const markerKey = (playerId, groupId) => `${MARKER_PREFIX}${playerId}:${groupId}`;

export function readMarker(groupId, playerId = currentPlayerId()) {
  if (!groupId || !playerId) return 0;
  try {
    return Number(localStorage.getItem(markerKey(playerId, groupId))) || 0;
  } catch {
    return 0;
  }
}

// Every marker this device holds for the player: { [groupId]: id }.
export function readMarkers(playerId = currentPlayerId()) {
  const markers = {};
  if (!playerId) return markers;
  const prefix = `${MARKER_PREFIX}${playerId}:`;
  try {
    for (let i = 0; i < localStorage.length; i += 1) {
      const key = localStorage.key(i);
      if (!key || !key.startsWith(prefix)) continue;
      const id = Number(localStorage.getItem(key)) || 0;
      if (id > 0) markers[key.slice(prefix.length)] = id;
    }
  } catch {
    // No storage: no markers, every group starts again from its newest.
  }
  return markers;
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
  if (chatUnread.groups[groupId]) chatUnread.groups[groupId] = { count: 0, capped: false };
}

// One group's count, { count: 0, capped: false } when unknown.
export const unreadOf = (groupId) => chatUnread.groups[groupId] || { count: 0, capped: false };

// The sum over the groups, except `exceptGroupId` (the one on screen),
// stopping at the cap like each group's.
export function unreadTotal(groups, exceptGroupId = '') {
  let count = 0;
  let capped = false;
  for (const [groupId, unread] of Object.entries(groups || {})) {
    if (groupId === exceptGroupId) continue;
    count += unread.count;
    capped = capped || unread.capped;
  }
  if (count >= UNREAD_CAP && (capped || count > UNREAD_CAP)) return { count: UNREAD_CAP, capped: true };
  return { count: Math.min(count, UNREAD_CAP), capped };
}

// « 3 », « 50+ », '' at 0.
export const unreadBadgeText = ({ count, capped }) => {
  if (!count) return '';
  return capped ? `${UNREAD_CAP}+` : String(count);
};

// Refreshes every group's count. `now` is injectable for tests.
export async function refreshChatUnread({ force = false, now = Date.now() } = {}) {
  if (!CHAT_UNREAD_BADGE) return chatUnread;
  if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return chatUnread;
  const playerId = currentPlayerId();
  if (!playerId) return chatUnread;
  if (!force && lastCheck !== undefined && now - lastCheck < UNREAD_INTERVAL_MS) return chatUnread;
  if (inFlight) return inFlight;
  lastCheck = now;
  inFlight = (async () => {
    try {
      const sent = readMarkers(playerId);
      const answer = await getChatUnread(sent);
      if (currentPlayerId() !== playerId) return chatUnread;
      const markers = readMarkers(playerId);
      const groups = {};
      for (const [groupId, unread] of Object.entries(answer)) {
        if (!markers[groupId]) {
          // No marker yet: what is there now counts as read.
          if (unread.latest_id) markChatRead(groupId, unread.latest_id, playerId);
          groups[groupId] = { count: 0, capped: false };
        } else if (markers[groupId] !== sent[groupId]) {
          // Read on the chat page while the request was out: the count
          // is about an older marker.
          groups[groupId] = { count: 0, capped: false };
        } else {
          groups[groupId] = { count: unread.count || 0, capped: Boolean(unread.capped) };
        }
      }
      chatUnread.groups = groups;
    } catch {
      // A failed check keeps the last counts; the next trigger tries again.
    } finally {
      inFlight = null;
    }
    return chatUnread;
  })();
  return inFlight;
}

export function resetChatUnread() {
  lastCheck = undefined;
  inFlight = null;
  chatUnread.groups = {};
}
