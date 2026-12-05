import { CHAT_REACTIONS } from '@/services/chatThread';
import { REACTION_COLOURS, reactionGlyph, reactionLabelKey } from '@/services/chatReactions';
import en from '@/locales/en.json';

vi.mock('@/services/api', () => ({ getToken: vi.fn(() => '') }));

describe('chatReactions', () => {
  it('draws "great" as a goal for football, and as a star without a sport variant', () => {
    expect(reactionGlyph('great')).toBe('goal');
    expect(reactionLabelKey('great')).toBe('chat.reactions.greatFootball');
    expect(reactionGlyph('great', 'basketball')).toBe('star');
    expect(reactionLabelKey('great', 'basketball')).toBe('chat.reactions.great');
    expect(reactionGlyph('beer', 'basketball')).toBe('beer');
  });

  it('has a colour and an English label for every reaction', () => {
    for (const reaction of CHAT_REACTIONS) {
      expect(REACTION_COLOURS[reaction], reaction).toBeTruthy();
      expect(en.chat.reactions[reaction], reaction).toBeTruthy();
    }
  });
});
