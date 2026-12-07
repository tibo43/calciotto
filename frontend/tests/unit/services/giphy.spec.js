import { fetchGifs, gifCommand, gifUrl, toGif, GIF_PAGE_SIZE } from '@/services/giphy';

describe('giphy', () => {
  afterEach(() => vi.unstubAllEnvs());

  it('reads "/gif" and its query at the start of the draft only', () => {
    expect(gifCommand('/gif')).toBe('');
    expect(gifCommand('/GIF  happy dance ')).toBe('happy dance');
    expect(gifCommand('  /gif goal')).toBe('goal');
    expect(gifCommand('/gifs')).toBeNull();
    expect(gifCommand('a /gif')).toBeNull();
    expect(gifCommand('')).toBeNull();
    expect(gifCommand(`/gif ${'x'.repeat(80)}`)).toHaveLength(50);
  });

  it('builds the URL from the id only, and refuses anything else', () => {
    expect(gifUrl('3o7aD2saalBwwftBIY')).toBe('https://media.giphy.com/media/3o7aD2saalBwwftBIY/200w.webp');
    expect(gifUrl('../evil')).toBe('');
    expect(gifUrl('')).toBe('');
  });

  it('keeps the fixed-width rendition of a result, numbers as numbers', () => {
    const item = { id: 'abc', title: ' Goal ', images: { fixed_width: { width: '200', height: '150', webp: 'https://media1.giphy.com/media/abc/200w.webp' } } };
    expect(toGif(item)).toEqual({ id: 'abc', width: 200, height: 150, title: 'Goal', preview: 'https://media1.giphy.com/media/abc/200w.webp' });
    expect(toGif({ id: 'bad/id', images: item.images })).toBeNull();
    expect(toGif({ id: 'abc', images: {} })).toBeNull();
  });

  it('searches, or asks for what is trending when the query is empty', async () => {
    vi.stubEnv('VUE_APP_GIPHY_API_KEY', 'k');
    const fetchImpl = vi.fn(async () => ({
      ok: true,
      json: async () => ({
        data: [{ id: 'a1', title: 'A', images: { fixed_width: { width: '200', height: '100', webp: 'w' } } }],
        pagination: { total_count: 60, count: 1, offset: 0 },
      }),
    }));
    const result = await fetchGifs(' goal ', { lang: 'fr', fetchImpl });
    const url = new URL(fetchImpl.mock.calls[0][0]);
    expect(url.origin + url.pathname).toBe('https://api.giphy.com/v1/gifs/search');
    expect(Object.fromEntries(url.searchParams)).toEqual({
      api_key: 'k', limit: String(GIF_PAGE_SIZE), offset: '0', rating: 'pg-13', bundle: 'messaging_non_clips', q: 'goal', lang: 'fr',
    });
    expect(result).toEqual({ gifs: [{ id: 'a1', width: 200, height: 100, title: 'A', preview: 'w' }], hasMore: true });

    await fetchGifs('', { fetchImpl });
    expect(new URL(fetchImpl.mock.calls[1][0]).pathname).toBe('/v1/gifs/trending');
  });

  it('fails without a key, and on a refusal', async () => {
    vi.stubEnv('VUE_APP_GIPHY_API_KEY', '');
    await expect(fetchGifs('goal', { fetchImpl: vi.fn() })).rejects.toThrow('not configured');
    vi.stubEnv('VUE_APP_GIPHY_API_KEY', 'k');
    await expect(fetchGifs('goal', { fetchImpl: async () => ({ ok: false, status: 429 }) })).rejects.toMatchObject({ status: 429 });
  });
});
