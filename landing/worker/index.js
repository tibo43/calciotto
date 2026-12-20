// agoran.app on Cloudflare Workers. The pages are static assets
// (wrangler.jsonc); this script only runs for / (assets.run_worker_first) and
// redirects it, temporarily, to the visitor's language. Every other request is
// served from the assets, with the headers of _headers.
import { pickFolder } from './lang.js';

// _headers does not apply to a response made here: the same security headers.
const SECURITY_HEADERS = {
  'X-Content-Type-Options': 'nosniff',
  'Referrer-Policy': 'strict-origin-when-cross-origin',
  'X-Frame-Options': 'DENY',
};

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    if (url.pathname !== '/') return env.ASSETS.fetch(request);
    const target = new URL('/' + pickFolder(request.headers.get('Accept-Language')) + '/' + url.search, url);
    return new Response(null, {
      status: 302,
      headers: {
        Location: target.href,
        // The answer depends on the header: caches must key on it.
        Vary: 'Accept-Language',
        'Cache-Control': 'no-cache',
        ...SECURITY_HEADERS,
      },
    });
  },
};
