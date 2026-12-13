import { afterEach, describe, expect, it, vi } from 'vitest';
import { setLocale } from '@/services/locale';
import {
  buildThread, canSend, firstUnreadAfter, formatDayLabel, formatMessageTime, initialsOf, mergeMessages,
  runeCount, shortSeason, trimmedRunes, hasChatFeature,
  applyStreamMessage, latestRevision, canEdit, canDelete, canPin, myReaction, reactionSummary, mentionsMe,
  messageParts, mentionQuery, mentionsInText, isEdited,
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

  describe('revisions', () => {
    const rev = (id, revision, text = `m${id}`) => ({ id, revision, author_id: 'a', text, created_at: at(2026, 12, 4, 10, id) });

    it('keeps the higher revision of each message when merging', () => {
      const merged = mergeMessages([rev(1, 5, 'edited')], [rev(1, 2, 'stale'), rev(2, 3)]);
      expect(merged.map((m) => m.text)).toEqual(['edited', 'm2']);
      expect(latestRevision(merged)).toBe(5);
      expect(latestRevision([])).toBe(0);
    });

    it('applies a stream message: changed, added, or ignored', () => {
      const held = [rev(3, 3), rev(4, 4)];
      expect(applyStreamMessage(held, rev(3, 9, 'new text'))).toMatchObject({ outcome: 'changed' });
      expect(applyStreamMessage(held, rev(3, 9, 'new text')).messages[0].text).toBe('new text');
      expect(applyStreamMessage(held, rev(3, 2)).outcome).toBe('ignored');
      expect(applyStreamMessage(held, rev(5, 10)).outcome).toBe('added');
      expect(applyStreamMessage(held, rev(5, 10), { hasNewer: true }).outcome).toBe('ignored');
      expect(applyStreamMessage(held, rev(1, 11)).outcome).toBe('ignored');
    });
  });

  describe('permissions and reactions', () => {
    const message = { id: 1, author_id: 'me', reactions: [{ reaction: 'great', player_ids: ['me', 'b'] }, { reaction: 'gone', player_ids: ['c'] }] };

    it('lets the author edit, the author or an admin delete, an admin pin', () => {
      expect(canEdit(message, 'me')).toBe(true);
      expect(canEdit(message, 'b')).toBe(false);
      expect(canEdit({ ...message, text: '', gif: { id: 'a', width: 1, height: 1 } }, 'me')).toBe(false);
      expect(canDelete(message, 'b', true)).toBe(true);
      expect(canDelete(message, 'b', false)).toBe(false);
      expect(canPin(message, false)).toBe(false);
      const deleted = { ...message, deleted_at: 'x', edited_at: 'y' };
      expect(canEdit(deleted, 'me') || canDelete(deleted, 'me', true) || canPin(deleted, true)).toBe(false);
      expect(isEdited(deleted)).toBe(false);
    });

    it('summarises the reactions and finds mine, dropping unknown keys', () => {
      expect(myReaction(message, 'b')).toBe('great');
      expect(myReaction(message, 'z')).toBe('');
      expect(reactionSummary(message, 'me')).toEqual([{ reaction: 'great', count: 2, mine: true, playerIds: ['me', 'b'] }]);
    });
  });

  describe('mentions and links', () => {
    const members = [{ id: 'p1', name: 'Luca' }, { id: 'p2', name: 'Luca Rossi' }, { id: 'p3', name: 'Sam' }];

    it('splits a text into text, mentions (longest name first) and links', () => {
      expect(messageParts('Hi @Luca Rossi and @Sam, see https://agoran.app/x.', ['p2', 'p3'], members)).toEqual([
        { type: 'text', text: 'Hi ' },
        { type: 'mention', text: '@Luca Rossi', playerId: 'p2' },
        { type: 'text', text: ' and ' },
        { type: 'mention', text: '@Sam', playerId: 'p3' },
        { type: 'text', text: ', see ' },
        { type: 'link', text: 'https://agoran.app/x', href: 'https://agoran.app/x' },
        { type: 'text', text: '.' },
      ]);
      expect(messageParts('@Sam is not mentioned', [], members)).toEqual([{ type: 'text', text: '@Sam is not mentioned' }]);
    });

    it('finds the mention being typed, and the mentions left in a text', () => {
      expect(mentionQuery('hey @Lu')).toEqual({ query: 'Lu', start: 4 });
      expect(mentionQuery('@')).toEqual({ query: '', start: 0 });
      expect(mentionQuery('mail@host')).toBeNull();
      expect(mentionQuery('hey @Luca ')).toBeNull();
      expect(mentionsInText('ok @Sam', members)).toEqual(['p3']);
    });

    it('knows when a message is for me', () => {
      expect(mentionsMe({ mentions: ['me'] }, 'me')).toBe(true);
      expect(mentionsMe({ mentions: [], reply_to: { author_id: 'me' } }, 'me')).toBe(true);
      expect(mentionsMe({ mentions: ['me'], deleted_at: 'x' }, 'me')).toBe(false);
    });
  });
});
