import { beforeEach, describe, expect, it, vi } from 'vitest';
import { getChatUnread } from '@/services/api';
import {
  chatUnread, markChatRead, readMarker, readMarkers, refreshChatUnread, resetChatUnread, unreadBadgeText, unreadTotal,
  UNREAD_INTERVAL_MS,
} from '@/services/chatUnread';

vi.mock('@/services/api', () => ({ getChatUnread: vi.fn(), getToken: vi.fn(() => '') }));
vi.mock('@/services/chatThread', () => ({ currentPlayerId: () => 'me' }));

describe('chatUnread', () => {
  beforeEach(() => {
    localStorage.clear();
    resetChatUnread();
    getChatUnread.mockReset();
  });

  it('writes a badge, and adds the groups up to 50+', () => {
    expect(unreadBadgeText({ count: 50, capped: true })).toBe('50+');
    expect(unreadBadgeText({ count: 3, capped: false })).toBe('3');
    expect(unreadBadgeText({ count: 0, capped: false })).toBe('');
    const groups = { g1: { count: 3, capped: false }, g2: { count: 4, capped: false } };
    expect(unreadTotal(groups)).toEqual({ count: 7, capped: false });
    // The group on screen is left out.
    expect(unreadTotal(groups, 'g2')).toEqual({ count: 3, capped: false });
    expect(unreadTotal({ g1: { count: 30, capped: false }, g2: { count: 30, capped: false } })).toEqual({ count: 50, capped: true });
    expect(unreadTotal({ g1: { count: 50, capped: false } })).toEqual({ count: 50, capped: false });
    expect(unreadTotal({ g1: { count: 50, capped: true } })).toEqual({ count: 50, capped: true });
    expect(unreadTotal({})).toEqual({ count: 0, capped: false });
  });

  it('sends every marker of this player in one request, and takes a group without one as read', async () => {
    markChatRead('g1', 4);
    localStorage.setItem('calciotto-chat-read:someone-else:g9', '12');
    getChatUnread.mockResolvedValue({
      g1: { count: 2, capped: false, latest_id: 6 },
      g2: { count: 0, capped: false, latest_id: 30 },
    });
    await refreshChatUnread({ now: 0 });
    expect(getChatUnread).toHaveBeenCalledWith({ g1: 4 });
    expect(chatUnread.groups).toEqual({ g1: { count: 2, capped: false }, g2: { count: 0, capped: false } });
    expect(readMarker('g2')).toBe(30);
    expect(readMarkers()).toEqual({ g1: 4, g2: 30 });
  });

  it('asks at most once every 2 minutes', async () => {
    getChatUnread.mockResolvedValue({});
    await refreshChatUnread({ now: 0 });
    await refreshChatUnread({ now: UNREAD_INTERVAL_MS - 1 });
    expect(getChatUnread).toHaveBeenCalledTimes(1);
    await refreshChatUnread({ now: UNREAD_INTERVAL_MS });
    expect(getChatUnread).toHaveBeenCalledTimes(2);
    await refreshChatUnread({ now: UNREAD_INTERVAL_MS + 1, force: true });
    expect(getChatUnread).toHaveBeenCalledTimes(3);
  });

  it('keeps no count for a group read while the request was out', async () => {
    markChatRead('g1', 4);
    let answer;
    getChatUnread.mockReturnValue(new Promise((resolve) => { answer = resolve; }));
    const pending = refreshChatUnread({ now: 0 });
    markChatRead('g1', 9);
    answer({ g1: { count: 5, capped: false, latest_id: 9 } });
    await pending;
    expect(chatUnread.groups.g1).toEqual({ count: 0, capped: false });
  });

  it('keeps the last counts when the request fails', async () => {
    markChatRead('g1', 4);
    getChatUnread.mockResolvedValue({ g1: { count: 2, capped: false, latest_id: 6 } });
    await refreshChatUnread({ now: 0 });
    getChatUnread.mockRejectedValue(new Error('offline'));
    await refreshChatUnread({ now: UNREAD_INTERVAL_MS });
    expect(chatUnread.groups.g1.count).toBe(2);
  });

  it('clears a group when read, and never moves the marker back', () => {
    markChatRead('g1', 9);
    chatUnread.groups = { g1: { count: 4, capped: false }, g2: { count: 1, capped: false } };
    markChatRead('g1', 5);
    expect(readMarker('g1')).toBe(9);
    expect(chatUnread.groups).toEqual({ g1: { count: 0, capped: false }, g2: { count: 1, capped: false } });
  });

  it('keeps one marker per player and group', () => {
    markChatRead('g1', 3);
    markChatRead('g2', 8);
    expect(localStorage.getItem('calciotto-chat-read:me:g1')).toBe('3');
    expect(localStorage.getItem('calciotto-chat-read:me:g2')).toBe('8');
  });
});
