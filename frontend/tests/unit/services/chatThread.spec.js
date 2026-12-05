import { afterEach, describe, expect, it, vi } from 'vitest';
import { setLocale } from '@/services/locale';
import {
  buildThread, canSend, firstUnreadAfter, formatDayLabel, formatMessageTime, initialsOf, mergeMessages,
  runeCount, shortSeason, trimmedRunes, hasChatFeature,
} from '@/services/chatThread';

vi.mock('@/services/api', () => ({ getToken: vi.fn(() => '') }));

const at = (y, m, d, h, min) => new Date(y, m - 1, d, h, min).toISOString();
const msg = (id, author, created_at, text = `m${id}`) => ({ id, author_id: author, author_name: author.toUpperCase(), text, created_at });

afterEach(() => { setLocale('en'); });

describe('chatThread', () => {
  it('knows the feature', () => {
    expect(hasChatFeature(['design-v2', 'chat'])).toBe(true);
    expect(hasChatFeature(['design-v2'])).toBe(false);
    expect(hasChatFeature(undefined)).toBe(false);
  });

  it('merges by id and keeps id order', () => {
    const merged = mergeMessages([msg(3, 'a', at(2026, 12, 4, 10, 0)), msg(1, 'a', at(2026, 12, 4, 9, 0))],
      [msg(2, 'b', at(2026, 12, 4, 9, 30)), msg(3, 'a', at(2026, 12, 4, 10, 0), 'again')]);
    expect(merged.map((m) => m.id)).toEqual([1, 2, 3]);
    expect(merged[2].text).toBe('again');
  });

  it('counts runes like the backend, not UTF-16 units', () => {
    expect('⚽'.length).toBe(1);
    expect('😀'.length).toBe(2);
    expect(runeCount('😀😀')).toBe(2);
    expect(trimmedRunes('  hi  ')).toBe(2);
    expect(canSend('   ')).toBe(false);
    expect(canSend('😀'.repeat(1000))).toBe(true);
    expect(canSend('😀'.repeat(1001))).toBe(false);
  });

  it('groups one author, one day, at most 5 minutes apart, and adds day separators', () => {
    const rows = buildThread([
      msg(1, 'a', at(2026, 12, 3, 22, 41)),
      msg(2, 'a', at(2026, 12, 3, 22, 44)),
      msg(3, 'a', at(2026, 12, 3, 22, 50)),
      msg(4, 'b', at(2026, 12, 3, 22, 51)),
      msg(5, 'b', at(2026, 12, 4, 9, 0)),
      msg(6, 'me', at(2026, 12, 4, 9, 1)),
    ], { myId: 'me' });
    expect(rows.map((r) => r.type)).toEqual(['day', 'group', 'group', 'group', 'day', 'group', 'group']);
    expect(rows[1].items.map((m) => m.id)).toEqual([1, 2]);
    expect(rows[2].items.map((m) => m.id)).toEqual([3]);
    expect(rows[6].mine).toBe(true);
    expect(rows[5].mine).toBe(false);
  });

  it('splits a group at « New messages » and puts my pending messages last', () => {
    const rows = buildThread([msg(1, 'a', at(2026, 12, 4, 9, 0)), msg(2, 'a', at(2026, 12, 4, 9, 1))], {
      myId: 'me', firstUnreadId: 2,
      pending: [{ localId: 'local-1', text: 'x', created_at: at(2026, 12, 4, 9, 2), status: 'sending' }],
    });
    expect(rows.map((r) => r.type)).toEqual(['day', 'group', 'new', 'group', 'group']);
    expect(rows[4].mine).toBe(true);
  });

  it('finds the first unread message from someone else', () => {
    const list = [msg(1, 'a', ''), msg(2, 'me', ''), msg(3, 'b', '')];
    expect(firstUnreadAfter(list, 1, 'me')).toBe(3);
    expect(firstUnreadAfter(list, 3, 'me')).toBe(0);
    expect(firstUnreadAfter(list, 0, 'me')).toBe(0);
  });

  it('writes initials, and « ? » for a deleted account', () => {
    expect(initialsOf('Marco Pellegrini')).toBe('MP');
    expect(initialsOf('Damien')).toBe('DA');
    expect(initialsOf('Deleted account')).toBe('?');
  });

  it('labels days with Intl, in the player language', () => {
    const now = new Date(2026, 11, 4, 12, 0);
    expect(formatDayLabel(new Date(2026, 11, 4, 9, 0), now)).toBe('Today');
    expect(formatDayLabel(new Date(2026, 11, 3, 9, 0), now)).toBe('Yesterday');
    expect(formatDayLabel(new Date(2026, 10, 30, 9, 0), now)).toBe('Mon 30 Nov');
    setLocale('fr');
    expect(formatDayLabel(new Date(2026, 11, 3, 9, 0), now)).toBe('Hier');
  });

  it('writes times on a 24 h clock in every language, English included', () => {
    const value = new Date(2026, 11, 4, 18, 12).toISOString();
    expect(formatMessageTime(value)).toBe('18:12');
    expect(formatMessageTime(new Date(2026, 11, 4, 9, 5).toISOString())).toBe('09:05');
    setLocale('fr');
    expect(formatMessageTime(value)).toBe('18:12');
  });

  it('shortens a season for a narrow header', () => {
    expect(shortSeason('2026-2027')).toBe('26-27');
    expect(shortSeason('No season yet')).toBe('No season yet');
  });
});
