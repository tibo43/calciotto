# Agoran landing page

Static site for `agoran.app` (apex): one page per language, `/en/ /fr/ /it/ /de/ /es/ /pt-br/`. No JavaScript on the pages (the language menu is a `<details>`), no service worker, no web app manifest — the PWA install stays on `club.agoran.app`.

- **Generated, then committed.** `template.html` + `locales/*.json` → `<lang>/index.html`, `sitemap.xml`, `robots.txt`, with `node landing/build.mjs` (no dependency). CI runs `node landing/build.mjs --check` and fails when a committed page is out of date. Edit the template or a locale, never a generated page.
- **Served by Cloudflare Workers** (`wrangler.jsonc`, Worker `agoran-landing`): `landing/` is uploaded as static assets, with no build step. `.assetsignore` keeps the sources (build script, template, locales, worker, config) out of the upload. The Custom Domain `agoran.app` is declared in the config so that a deploy keeps it; `workers.dev` stays enabled for testing. `www` → apex is a redirect on the Cloudflare zone, not part of this Worker.
- **`/`** is the only path that runs the worker (`assets.run_worker_first`, `worker/index.js`): a 302 to the visitor's language, chosen from `Accept-Language` by preference (q-values, then order) — `en`, `fr`, `it`, `de`, `es`, any `pt` → `/pt-br/`, otherwise `/en/` — with `Vary: Accept-Language` and the query string kept. The choice is `worker/lang.js`, tested by `node --test 'landing/worker/*.test.js'` (in CI).
- **URLs**: `html_handling: auto-trailing-slash` serves `/fr/index.html` at `/fr/` and redirects `/fr` and `/fr/index.html` to `/fr/`. No 404 page (`not_found_handling: none`).
- **Headers** (`_headers`): `X-Content-Type-Options`, `Referrer-Policy`, `X-Frame-Options` everywhere, and a one-year immutable cache on `/assets/*`. The worker sets the same security headers on its redirect, since `_headers` does not apply to responses the worker makes. Note: asset file names carry no hash, so a changed image or font must get a new name to bypass that cache.
- **SEO:** per page `<html lang>`, translated title and description, canonical, `hreflang` for the 6 languages + `x-default` (`/en/`), Open Graph and Twitter card (`assets/og/<lang>.png`, 1200×630), JSON-LD (WebApplication + Organization), `sitemap.xml` with alternates, `robots.txt`; every absolute URL is `https://agoran.app/…`.
- **App captures** (`assets/shots/*.webp`, light and dark, switched by `prefers-color-scheme` in a `<picture>`): cropped from `npm run landing:captures` in `frontend/` (fictional group, English).
- Fonts are self-hosted in `assets/fonts/`; nothing is referenced outside `landing/`.

## Commands (from `landing/`)

- Local preview, no Cloudflare account needed: `npx wrangler dev` → http://localhost:8787 (or, without the redirect, `python3 -m http.server` and open `/en/`).
- Deploy: `npx wrangler deploy`. A version to try without deploying it: `npx wrangler versions upload` (prints a preview URL).
