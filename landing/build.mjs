#!/usr/bin/env node
// Builds the static pages of agoran.app from template.html and locales/*.json:
// one page per language (/en/ /fr/ /it/ /de/ /es/ /pt-br/), sitemap.xml and
// robots.txt. No dependency. The pages work without JavaScript; one small
// deferred script (assets/live.js) only adds the scroll and screen animations.
//
//   node landing/build.mjs          writes the pages
//   node landing/build.mjs --check  fails if a committed page is not what the
//                                   template and the locales give (CI)
//
// The generated files are committed: the Vercel project serves landing/ as
// is, with no build step.
import { readFileSync, writeFileSync, mkdirSync, existsSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = dirname(fileURLToPath(import.meta.url));
const SITE = 'https://agoran.app';

// [URL folder, html lang / hreflang, locale file, code shown in the menu, name]
// (names as LOCALES in frontend/src/locales/index.js)
const LANGS = [
  ['en', 'en', 'en', 'EN', 'English'],
  ['fr', 'fr', 'fr', 'FR', 'Français'],
  ['it', 'it', 'it', 'IT', 'Italiano'],
  ['de', 'de', 'de', 'DE', 'Deutsch'],
  ['es', 'es', 'es', 'ES', 'Español'],
  ['pt-br', 'pt-BR', 'pt-BR', 'PT', 'Português (Brasil)'],
];

// The app captures (assets/shots/<name>-{light,dark}.webp): pixel size, and
// the screen height of the phone frame they fill (CSS px at scale 1, 390 wide).
const SHOTS = {
  mvp: [720, 645],
};

const ICONS = {
  arrow: '<path d="M5 12h14M13 6l6 6-6 6"/>',
  ball: '<circle cx="12" cy="12" r="9"/><path d="M12 7.5l4 2.9-1.5 4.7h-5L8 10.4z"/><path d="M12 3v4.5M16 10.4l4.5-1.4M14.5 15.1l2.7 3.8M9.5 15.1l-2.7 3.8M8 10.4L3.5 9"/>',
  tap: '<circle cx="12" cy="12" r="9"/><path d="M8 12.5l2.7 2.7L16.5 9"/>',
  chat: '<path d="M4 5h16v11H10l-4 4v-4H4z"/>',
  trophy: '<path d="M7 4h10v5a5 5 0 0 1-10 0zM7 6H4a3 3 0 0 0 3 4M17 6h3a3 3 0 0 1-3 4M12 14v4M8 20h8"/>',
  star: '<path d="M12 3.5l2.6 5.3 5.9.9-4.3 4.1 1 5.8L12 16.9l-5.2 2.7 1-5.8L3.5 9.7l5.9-.9z"/>',
  target: '<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="5"/><circle cx="12" cy="12" r="1.2" fill="currentColor"/>',
};

// /assets/* is served immutable for a year: the CSS and JS URLs carry a short
// hash of the file, so a changed file gets a new URL (and --check fails until
// the pages are rebuilt).
// assets/live.js is live.src.js minified (no dependency: comments, line breaks and
// the spaces that are not needed between two tokens are dropped; names are kept).
// live.src.js has no template literal and no regular expression literal.
const WORD = /[\w$]/;
const minify = (src) => {
  const out = [];
  let i = 0, space = false;
  const last = () => (out.length ? out[out.length - 1].slice(-1) : '');
  while (i < src.length) {
    const ch = src[i], nx = src[i + 1];
    if (ch === '/' && nx === '/') { while (i < src.length && src[i] !== '\n') i++; continue; }
    if (ch === '/' && nx === '*') { i = src.indexOf('*/', i + 2) + 2; space = true; continue; }
    if (/\s/.test(ch)) { space = true; i++; continue; }
    if (ch === "'" || ch === '"') {
      let j = i + 1;
      while (src[j] !== ch) j += src[j] === '\\' ? 2 : 1;
      if (space && WORD.test(last()) && WORD.test(ch)) out.push(' ');
      out.push(src.slice(i, j + 1)); i = j + 1; space = false; continue;
    }
    if (space && ((WORD.test(last()) && WORD.test(ch)) || (last() === '+' && ch === '+') || (last() === '-' && ch === '-'))) out.push(' ');
    out.push(ch); i++; space = false;
  }
  return out.join('') + '\n';
};
const liveMin = minify(readFileSync(join(ROOT, 'live.src.js'), 'utf8'));
const asset = (path) => path + '?v=' + createHash('sha256').update(path === 'assets/live.js' ? liveMin : readFileSync(join(ROOT, path))).digest('hex').slice(0, 10);

const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
const url = (folder) => SITE + '/' + folder + '/';
const strings = Object.fromEntries(LANGS.map(([folder, , file]) => [folder, JSON.parse(readFileSync(join(ROOT, 'locales', file + '.json'), 'utf8'))]));

// Every locale has exactly the English keys: a missing string would ship as
// "undefined", an extra one is a typo.
const keys = Object.keys(strings.en).sort().join();
for (const [folder] of LANGS) {
  if (Object.keys(strings[folder]).sort().join() !== keys) throw new Error('locales/' + folder + ': keys differ from en.json');
}

const ico = (name) => '<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + ICONS[name] + '</svg>';

function picture(name, alt, eager) {
  const [w, h] = SHOTS[name];
  const load = eager ? ' fetchpriority="high"' : ' loading="lazy"';
  return '<picture><source media="(prefers-color-scheme: light)" srcset="/assets/shots/' + name + '-light.webp" width="' + w + '" height="' + h + '">'
    + '<img src="/assets/shots/' + name + '-dark.webp" width="' + w + '" height="' + h + '" alt="' + esc(alt) + '" decoding="async"' + load + '></picture>';
}

// A phone frame around an HTML app screen (390 px wide, scaled by k): the
// screen is drawn in its final state, assets/live.js animates it from there.
function mock(name, k, sh, alt) {
  return '<div class="phone" style="--k:' + k + ';--sh:' + sh + 'px"><div class="notch" aria-hidden="true"></div>'
    + '<!--scr--><div class="scr" role="img" aria-label="' + esc(alt) + '"><div class="in" data-q="' + name + '" aria-hidden="true">';
}

function card(name, label, alt) {
  return '<div class="shotcard"><p class="label">' + esc(label) + '</p><div>' + picture(name, alt, false) + '</div></div>';
}

function langMenu(folder, S) {
  const current = LANGS.find((l) => l[0] === folder);
  const items = LANGS.map(([f, tag, , code, name]) => '<li><a lang="' + tag + '" hreflang="' + tag + '" href="/' + f + '/"'
    + (f === folder ? ' aria-current="true"' : '') + ' aria-label="' + esc(name) + ' (' + code + ')"><span>' + esc(name) + '</span><span class="code">' + code + '</span></a></li>').join('');
  return '<details class="lang1"><summary aria-label="' + esc(S['lang.aria'].replace('{name}', current[4])) + '">' + current[3] + '</summary>'
    + '<ul aria-label="' + esc(S['lang.menu']) + '">' + items + '</ul></details>';
}

function head(folder, S) {
  const [, tag] = LANGS.find((l) => l[0] === folder);
  const alternates = LANGS.map(([f, t]) => '<link rel="alternate" hreflang="' + t + '" href="' + url(f) + '">').join('\n')
    + '\n<link rel="alternate" hreflang="x-default" href="' + url('en') + '">';
  const ogAlternates = LANGS.filter(([f]) => f !== folder).map(([f]) => '<meta property="og:locale:alternate" content="' + strings[f]['meta.locale'] + '">').join('\n');
  const image = SITE + '/assets/og/' + folder + '.png';
  const jsonld = {
    '@context': 'https://schema.org',
    '@graph': [
      {
        '@type': 'WebApplication',
        name: 'Agoran',
        url: url(folder),
        description: S['meta.description'],
        inLanguage: tag,
        applicationCategory: 'SportsApplication',
        operatingSystem: 'Web',
        browserRequirements: 'Requires a modern web browser',
        offers: { '@type': 'Offer', price: '0', priceCurrency: 'EUR' },
        publisher: { '@id': SITE + '/#organization' },
      },
      {
        '@type': 'Organization',
        '@id': SITE + '/#organization',
        name: 'Agoran',
        url: SITE + '/',
        logo: SITE + '/apple-touch-icon.png',
        email: 'contact@agoran.app',
      },
    ],
  };
  return [
    '<title>' + esc(S['meta.title']) + '</title>',
    '<meta name="description" content="' + esc(S['meta.description']) + '">',
    '<link rel="canonical" href="' + url(folder) + '">',
    alternates,
    '<meta name="color-scheme" content="dark light">',
    '<meta name="theme-color" media="(prefers-color-scheme: dark)" content="#141a33">',
    '<meta name="theme-color" media="(prefers-color-scheme: light)" content="#eef0f7">',
    '<link rel="preload" href="/assets/fonts/BigShouldersDisplay-normal-800-latin.woff2" as="font" type="font/woff2" crossorigin>',
    '<link rel="preload" href="/assets/fonts/DMSans-normal-400-latin.woff2" as="font" type="font/woff2" crossorigin>',
    '<link rel="stylesheet" href="/' + asset('assets/style.css') + '">',
    '<script src="/' + asset('assets/live.js') + '" defer></script>',
    '<link rel="icon" href="/favicon.ico" sizes="any">',
    '<link rel="icon" type="image/png" sizes="32x32" href="/favicon-32.png">',
    '<link rel="apple-touch-icon" href="/apple-touch-icon.png">',
    '<meta property="og:type" content="website">',
    '<meta property="og:site_name" content="Agoran">',
    '<meta property="og:title" content="' + esc(S['meta.title']) + '">',
    '<meta property="og:description" content="' + esc(S['meta.description']) + '">',
    '<meta property="og:url" content="' + url(folder) + '">',
    '<meta property="og:locale" content="' + S['meta.locale'] + '">',
    ogAlternates,
    '<meta property="og:image" content="' + image + '">',
    '<meta property="og:image:width" content="1200">',
    '<meta property="og:image:height" content="630">',
    '<meta property="og:image:alt" content="' + esc(S['og.alt']) + '">',
    '<meta name="twitter:card" content="summary_large_image">',
    '<meta name="twitter:title" content="' + esc(S['meta.title']) + '">',
    '<meta name="twitter:description" content="' + esc(S['meta.description']) + '">',
    '<meta name="twitter:image" content="' + image + '">',
    '<meta name="twitter:image:alt" content="' + esc(S['og.alt']) + '">',
    '<script type="application/ld+json">' + JSON.stringify(jsonld).replace(/</g, '\\u003c') + '<\/script>',
  ].join('\n');
}

function page(folder) {
  const S = strings[folder];
  const [, tag] = LANGS.find((l) => l[0] === folder);
  const text = (key) => {
    if (!(key in S)) throw new Error(folder + ': no string ' + key);
    return S[key];
  };
  const html = readFileSync(join(ROOT, 'template.html'), 'utf8')
    .replace(/\{\{@(\w+)(?: ([^}]*))?\}\}/g, (_, fn, rawArgs) => {
      const args = (rawArgs || '').split(' ');
      switch (fn) {
        case 'htmllang': return tag;
        case 'head': return head(folder, S);
        case 'langmenu': return langMenu(folder, S);
        case 'ico': return ico(args[0]);
        case 'mock': return mock(args[0], args[1], args[2], text(args[3]));
        // singular/plural label by the language's own rules, for the number n
        // (zero has its own key: "0 places left" in English, but "0 place restante" in French)
        case 'plural': { const n = +args[1], f = n === 0 ? 'zero' : new Intl.PluralRules(tag).select(n) === 'one' ? 'one' : 'other'; return '<span data-zero="' + esc(text(args[0] + '.zero')) + '" data-one="' + esc(text(args[0] + '.one')) + '" data-other="' + esc(text(args[0] + '.other')) + '">' + esc(text(args[0] + '.' + f)) + '</span>'; }
        // a past match day as a numeric date in the language's order (no words to translate)
        case 'date': return new Intl.DateTimeFormat(tag, { day: '2-digit', month: '2-digit', timeZone: 'UTC' }).format(new Date(args[0] + 'T12:00:00Z'));
        case 'mockend': return '</div></div><!--/scr--></div>';
        case 'card': return card(args[0], text(args[1]), text(args[2]));
        default: throw new Error('template: unknown {{@' + fn + '}}');
      }
    })
    .replace(/\{\{([\w.]+)\}\}/g, (_, key) => esc(text(key)));
  // The sticky desktop phone starts with the first hero screen already in the HTML
  // (a decorative copy, shown only where the desktop story applies, which replaces it
  // with the real screens): no empty frame before the script runs.
  const a = html.indexOf('<!--scr-->') + 10, z = html.indexOf('<!--/scr-->');
  const first = html.slice(a, z).replace(/class="scr" role="img" aria-label="[^"]*"/, 'class="scr on" aria-hidden="true"').replace(' data-q="hero"', '');
  return html.replace('<!--stage-->', first).replace(/<!--\/?scr-->/g, '');
}

function sitemap() {
  const links = LANGS.map(([f, t]) => '    <xhtml:link rel="alternate" hreflang="' + t + '" href="' + url(f) + '"/>').join('\n')
    + '\n    <xhtml:link rel="alternate" hreflang="x-default" href="' + url('en') + '"/>';
  return '<?xml version="1.0" encoding="UTF-8"?>\n'
    + '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n'
    + LANGS.map(([f]) => '  <url>\n    <loc>' + url(f) + '</loc>\n' + links + '\n  </url>').join('\n')
    + '\n</urlset>\n';
}

const robots = 'User-agent: *\nAllow: /\n\nSitemap: ' + SITE + '/sitemap.xml\n';

const files = {
  ...Object.fromEntries(LANGS.map(([f]) => [f + '/index.html', page(f)])),
  'sitemap.xml': sitemap(),
  'robots.txt': robots,
  'assets/live.js': liveMin,
};

if (process.argv.includes('--check')) {
  const stale = Object.entries(files).filter(([file, body]) => {
    const path = join(ROOT, file);
    return !existsSync(path) || readFileSync(path, 'utf8') !== body;
  }).map(([file]) => file);
  if (stale.length) {
    console.error('landing/: generated files out of date: ' + stale.join(', ') + '\nRun: node landing/build.mjs');
    process.exit(1);
  }
  console.log('landing/: ' + Object.keys(files).length + ' generated files up to date');
} else {
  for (const [file, body] of Object.entries(files)) {
    mkdirSync(dirname(join(ROOT, file)), { recursive: true });
    writeFileSync(join(ROOT, file), body);
  }
  console.log('landing/: wrote ' + Object.keys(files).join(', '));
}
