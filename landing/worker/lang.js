// Which page / sends a visitor to, from their Accept-Language header.
// Languages are taken by preference (q-values, then order), and the first
// one the site has wins: en, fr, it, de, es, and any Portuguese (pt, pt-BR,
// pt-PT…) goes to /pt-br/, as the app serves pt-BR to every Portuguese
// variant. Nothing usable: /en/.

const SUPPORTED = { en: 'en', fr: 'fr', it: 'it', de: 'de', es: 'es', pt: 'pt-br' };
export const DEFAULT_FOLDER = 'en';

export function pickFolder(acceptLanguage) {
  if (!acceptLanguage) return DEFAULT_FOLDER;
  const ranges = acceptLanguage.split(',').map((part, index) => {
    const [tag, ...params] = part.trim().split(';');
    let q = 1;
    for (const param of params) {
      const [key, value] = param.trim().split('=');
      if (key.trim().toLowerCase() === 'q') {
        q = Number(value);
        if (!Number.isFinite(q)) q = 0;
      }
    }
    return { primary: tag.trim().toLowerCase().split(/[-_]/)[0], q, index };
  }).filter((range) => range.primary && range.q > 0);
  ranges.sort((a, b) => b.q - a.q || a.index - b.index);
  for (const range of ranges) {
    if (Object.hasOwn(SUPPORTED, range.primary)) return SUPPORTED[range.primary];
  }
  return DEFAULT_FOLDER;
}
