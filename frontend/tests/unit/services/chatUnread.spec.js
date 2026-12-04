import { beforeEach, describe, expect, it, vi } from 'vitest';
import { getChatMessages } from '@/services/api';
import {
  chatUnread, countUnread, markChatRead, readMarker, refreshChatUnread, resetChatUnread, unreadBadgeText,
  UNREAD_INTERVAL_MS,
} from '@/services/chatUnread';

vi.mock('@/services/api', () => ({ getChatMessages: vi.fn(), getToken: vi.fn(() => '') }));
vi.mock('@/services/chatThread', () => ({ currentPlayerId: () => 'me' }));

const page = (ids, author = 'other') => ({ messages: ids.map((id) => ({ id, author_id: author })), hasMore: false });

describe('chatUnread', () => {
  beforeEach(() => {
    localStorage.clear();
    resetChatUnread();
    getChatMessages.mockReset();
  });

  it('counts others only, and caps at 50+', () => {
    const list = [{ id: 1, author_id: 'a' }, { id: 2, author_id: 'me' }, { id: 3, author_id: 'b' }];
    expect(countUnread(list, 1, 'me')).toEqual({ count: 1, capped: false });
    const many = Array.from({ length: 50 }, (_, i) => ({ id: i + 10, author_id: 'a' }));
    expect(countUnread(many, 1, 'me')).toEqual({ count: 50, capped: true });
    expect(unreadBadgeText({ count: 50, capped: true })).toBe('50+');
    expect(unreadBadgeText({ count: 3, capped: false })).toBe('3');
    expect(unreadBadgeText({ count: 0, capped: false })).toBe('');
  });

  it('sets the marker on the first run, with no badge', async () => {
    getChatMessages.mockResolvedValue(page([4, 5, 6]));
    await refreshChatUnread('g1', { now: 0 });
    expect(readMarker('g1')).toBe(6);
    expect(chatUnread.count).toBe(0);
  });

  it('counts after the marker, at most once every 2 minutes', async () => {
    markChatRead('g1', 4);
    getChatMessages.mockResolvedValue(page([4, 5, 6]));
    await refreshChatUnread('g1', { now: 0 });
    expect(chatUnread.count).toBe(2);
    getChatMessages.mockResolvedValue(page([4, 5, 6, 7]));
    await refreshChatUnread('g1', { now: UNREAD_INTERVAL_MS - 1 });
    expect(getChatMessages).toHaveBeenCalledTimes(1);
    await refreshChatUnread('g1', { now: UNREAD_INTERVAL_MS });
    expect(getChatMessages).toHaveBeenCalledTimes(2);
    expect(chatUnread.count).toBe(3);
  });

  it('clears the badge when read, and never moves the marker back', () => {
    markChatRead('g1', 9);
    Object.assign(chatUnread, { groupId: 'g1', count: 4 });
    markChatRead('g1', 5);
    expect(readMarker('g1')).toBe(9);
    expect(chatUnread.count).toBe(0);
  });

  it('keeps one marker per player and group', () => {
    markChatRead('g1', 3);
    markChatRead('g2', 8);
    expect(localStorage.getItem('calciotto-chat-read:me:g1')).toBe('3');
    expect(localStorage.getItem('calciotto-chat-read:me:g2')).toBe('8');
  });
});
