# Agoran landing page

Static site for `agoran.app` (apex): one page per language, `/en/ /fr/ /it/ /de/ /es/ /pt-br/`. No JavaScript on the pages (the language menu is a `<details>`), no service worker, no web app manifest — the PWA install stays on `club.agoran.app`.

- **Generated, then committed.** `template.html` + `locales/*.json` → `<lang>/index.html`, `sitemap.xml`, `robots.txt`, with `node landing/build.mjs` (no dependency). CI runs `node landing/build.mjs --check` and fails when a committed page is out of date. Edit the template or a locale, never a generated page.
- **Deployed by a separate Vercel project** whose Root Directory is `landing/` (framework preset: Other, no build command). `.vercelignore` keeps the sources out of the deployment.
- **`/`** redirects (302, `Vary: Accept-Language`) to the first language of the browser's `Accept-Language` (`fr`, `it`, `de`, `es`, any `pt` → `/pt-br/`), otherwise `/en/` (see `vercel.json`).
- **SEO:** per page `<html lang>`, translated title and description, canonical, `hreflang` for the 6 languages + `x-default` (`/en/`), Open Graph and Twitter card (`assets/og/<lang>.png`, 1200×630), JSON-LD (WebApplication + Organization), `sitemap.xml` with alternates, `robots.txt`.
- **App captures** (`assets/shots/*.webp`, light and dark, switched by `prefers-color-scheme` in a `<picture>`): cropped from `npm run landing:captures` in `frontend/` (fictional group, English). Light/dark follows `prefers-color-scheme` only.
- Fonts are self-hosted in `assets/fonts/`; nothing is referenced outside `landing/`.
- Preview locally: `node landing/build.mjs && python3 -m http.server -d landing 8000`, then open http://localhost:8000/en/.
