// How each chat reaction is drawn and named. The API stores only the key
// (CHAT_REACTIONS in chatThread.js), so a drawing or a label can change here
// without touching a stored reaction.
//
// "great" means "excellent": for football it is drawn as a goal and called
// "Goal!". Groups have no sport yet; once they do, add the sport's own entry
// under SPORT_VARIANTS and pass the group's sport, every other reaction keeps
// its single drawing.
import { CHAT_REACTIONS } from '@/services/chatThread';

export const DEFAULT_SPORT = 'football';

// key -> { glyph, labelKey } for the reactions drawn differently per sport.
const SPORT_VARIANTS = {
  football: { great: { glyph: 'goal', labelKey: 'chat.reactions.greatFootball' } },
};

// The disc colour behind each glyph: fixed, so a reaction reads the same in
// light and dark mode (the glyph is white on every disc but `funny`, drawn
// on yellow).
export const REACTION_COLOURS = {
  like: '#2f6fd6',
  great: '#1f9d55',
  clap: '#d9822b',
  funny: '#f2c230',
  fire: '#e8492c',
  beer: '#b9770e',
};

export function reactionGlyph(reaction, sport = DEFAULT_SPORT) {
  const variant = SPORT_VARIANTS[sport] && SPORT_VARIANTS[sport][reaction];
  if (variant) return variant.glyph;
  return reaction === 'great' ? 'star' : reaction;
}

export function reactionLabelKey(reaction, sport = DEFAULT_SPORT) {
  const variant = SPORT_VARIANTS[sport] && SPORT_VARIANTS[sport][reaction];
  return variant ? variant.labelKey : `chat.reactions.${reaction}`;
}

export const isKnownReaction = (reaction) => CHAT_REACTIONS.includes(reaction);
