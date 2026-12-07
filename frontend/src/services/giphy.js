// GIFs in the chat, searched on GIPHY from the browser (GIPHY asks for calls
// straight from the client, never through a proxy, and for nothing to be
// cached). The key comes from the build (VUE_APP_GIPHY_API_KEY, a GitHub
// variable): without it the GIF button and the /gif shortcut are hidden.
//
// A message stores the GIF's GIPHY id, its size and its title
// (models.ChatGif); the URL is always rebuilt here from the id, on GIPHY's
// media host, so a message can never point an <img> anywhere else.
//
// A beta key allows 100 calls an hour for the whole app, which is why a
// search waits for the player to stop typing (GIF_SEARCH_DEBOUNCE_MS) and
// only asks for one page at a time.

export const GIPHY_API = 'https://api.giphy.com/v1/gifs';
export const GIF_PAGE_SIZE = 24;
export const GIF_SEARCH_DEBOUNCE_MS = 400;
// GIPHY's own maximum for q.
export const GIF_QUERY_MAX_LENGTH = 50;
// No adult content in a group's chat.
export const GIF_RATING = 'pg-13';

const GIF_ID = /^[A-Za-z0-9]{1,64}$/;

export const giphyApiKey = () => String(import.meta.env.VUE_APP_GIPHY_API_KEY || '').trim();
export const gifsEnabled = () => giphyApiKey() !== '';

// The image shown for a GIF of the thread: its 200 px wide WebP.
export function gifUrl(id) {
  return GIF_ID.test(String(id || '')) ? `https://media.giphy.com/media/${id}/200w.webp` : '';
}

// "/gif cats" (or "/gif" alone) at the start of the draft: the query, ''
// for none; null when the draft is not the shortcut. "/gifs" is not it.
export function gifCommand(draft) {
  const match = /^\/gif(?:\s+([\s\S]*))?$/i.exec(String(draft || '').trimStart());
  if (!match) return null;
  return (match[1] || '').trim().slice(0, GIF_QUERY_MAX_LENGTH);
}

// One result of a search, as the picker and a message use it.
export function toGif(item) {
  const still = item && item.images && item.images.fixed_width;
  const width = Number(still && still.width);
  const height = Number(still && still.height);
  if (!item || !GIF_ID.test(String(item.id || '')) || !(width > 0) || !(height > 0)) return null;
  return {
    id: item.id,
    width: Math.round(width),
    height: Math.round(height),
    title: String(item.title || '').trim(),
    preview: (still && (still.webp || still.url)) || gifUrl(item.id),
  };
}

// A page of GIFs: the search for `query`, or what is trending when it is
// empty. { gifs, hasMore }. Throws on a network error or a refusal (a 429
// when the key's hourly calls are used up).
export async function fetchGifs(query, { offset = 0, lang = 'en', signal, fetchImpl = fetch } = {}) {
  const key = giphyApiKey();
  if (!key) throw new Error('GIFs are not configured');
  const q = String(query || '').trim().slice(0, GIF_QUERY_MAX_LENGTH);
  const params = new URLSearchParams({
    api_key: key,
    limit: String(GIF_PAGE_SIZE),
    offset: String(offset),
    rating: GIF_RATING,
    bundle: 'messaging_non_clips',
  });
  if (q) {
    params.set('q', q);
    params.set('lang', lang);
  }
  const response = await fetchImpl(`${GIPHY_API}/${q ? 'search' : 'trending'}?${params}`, { signal });
  if (!response.ok) {
    const error = new Error(`GIPHY answered ${response.status}`);
    error.status = response.status;
    throw error;
  }
  const body = await response.json();
  const gifs = (body.data || []).map(toGif).filter(Boolean);
  const pagination = body.pagination || {};
  const total = Number(pagination.total_count) || 0;
  const seen = (Number(pagination.offset) || offset) + (Number(pagination.count) || gifs.length);
  return { gifs, hasMore: gifs.length > 0 && seen < total };
}
