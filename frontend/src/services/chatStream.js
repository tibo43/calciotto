// The live side of the group chat page: GET /groups/:id/chat/stream, Server-
// Sent Events read with fetch (EventSource cannot send Authorization), on the
// API's own origin.
//
// Only the chat page opens one, and it is closed while the page is hidden:
// an open stream reads nothing from the database while nobody posts, but
// every (re)connection does, and Neon (Free plan) must not be woken by a
// forgotten tab every 15 minutes.
import { apiBaseUrl, authorizedFetch } from '@/services/api';

const MIN_DELAY_MS = 1000;
const MAX_DELAY_MS = 30000;

// `since` is the highest message revision the page holds: the stream first
// replays every message that changed after it.
export const chatStreamUrl = (groupId, since) => {
  const query = since ? `?since=${encodeURIComponent(since)}` : '';
  return `${apiBaseUrl}/groups/${encodeURIComponent(groupId)}/chat/stream${query}`;
};

// A minimal SSE parser: feed it text chunks, it calls onEvent({ event, data,
// id }) for each complete event. Comments (« : ping ») and `retry:` are
// ignored.
export function createSseParser(onEvent) {
  let buffer = '';
  let event = '';
  let data = [];
  let id = '';
  const dispatch = () => {
    if (data.length || event) onEvent({ event: event || 'message', data: data.join('\n'), id });
    event = '';
    data = [];
    id = '';
  };
  return (chunk) => {
    buffer += chunk;
    let index;
    while ((index = buffer.search(/\r\n|\r|\n/)) >= 0) {
      const line = buffer.slice(0, index);
      buffer = buffer.slice(index + (buffer[index] === '\r' && buffer[index + 1] === '\n' ? 2 : 1));
      if (line === '') {
        dispatch();
        continue;
      }
      if (line.startsWith(':')) continue;
      const colon = line.indexOf(':');
      const field = colon < 0 ? line : line.slice(0, colon);
      let value = colon < 0 ? '' : line.slice(colon + 1);
      if (value.startsWith(' ')) value = value.slice(1);
      if (field === 'event') event = value;
      else if (field === 'data') data.push(value);
      else if (field === 'id') id = value;
    }
  };
}

// options:
//   lastRevision()    the highest message revision the page holds (resume
//                     cursor), 0 for none: see latestRevision in chatThread.js
//   onMessage(entry)  a message, new or changed (edit, delete, pin,
//                     reaction), always in full: apply it with
//                     applyStreamMessage (chatThread.js)
//   onTyping(id)      that player (never me) is typing
//   onPresence(ids)   the players with the chat open (me included), on
//                     every (re)connection and whenever it changes
//   onReset()         more changed than a catch-up replays: reload the
//                     history
//   onState(state)    'connecting' | 'open' | 'down' (retrying) |
//                     'denied' (401/403/404, stopped) | 'limited' (429, stopped)
//   onResume()        the page is shown again after being hidden
export function createChatStream(groupId, options = {}) {
  const {
    lastRevision = () => 0, onMessage = () => {}, onTyping = () => {}, onPresence = () => {},
    onReset = () => {}, onState = () => {}, onResume = () => {},
    fetchImpl = authorizedFetch, doc = typeof document === 'undefined' ? null : document,
  } = options;
  let controller = null;
  let timer = null;
  let delay = MIN_DELAY_MS;
  let running = false;
  // After a `reset`, reconnect once without `since`.
  let skipCursor = false;

  const hidden = () => Boolean(doc) && doc.visibilityState === 'hidden';
  const clearTimer = () => {
    if (timer) clearTimeout(timer);
    timer = null;
  };
  const schedule = (failed) => {
    clearTimer();
    if (!running || hidden()) return;
    if (failed) onState('down');
    const wait = delay;
    delay = Math.min(delay * 2, MAX_DELAY_MS);
    timer = setTimeout(() => {
      timer = null;
      connect();
    }, wait);
  };

  async function connect() {
    if (!running || controller || hidden()) return;
    const own = new AbortController();
    controller = own;
    onState('connecting');
    let planned = false;
    try {
      const since = skipCursor ? 0 : lastRevision();
      skipCursor = false;
      const response = await fetchImpl(chatStreamUrl(groupId, since), {
        headers: { Accept: 'text/event-stream' },
        cache: 'no-store',
        signal: own.signal,
      });
      if (controller !== own) return;
      if ([401, 403, 404].includes(response.status)) {
        controller = null;
        running = false;
        onState('denied');
        return;
      }
      if (response.status === 429) {
        controller = null;
        running = false;
        onState('limited');
        return;
      }
      if (!response.ok || !response.body) {
        controller = null;
        schedule(true);
        return;
      }
      onState('open');
      delay = MIN_DELAY_MS;
      const parse = createSseParser((event) => {
        const payload = () => {
          try {
            return JSON.parse(event.data);
          } catch {
            // A malformed event is skipped; the next one carries on.
            return null;
          }
        };
        if (event.event === 'message') {
          const entry = payload();
          if (entry && entry.id) onMessage(entry);
        } else if (event.event === 'typing') {
          const data = payload();
          if (data && data.player_id) onTyping(data.player_id);
        } else if (event.event === 'presence') {
          const data = payload();
          if (data && Array.isArray(data.online)) onPresence(data.online);
        } else if (event.event === 'reset') {
          skipCursor = true;
          onReset();
        } else if (event.event === 'reconnect') {
          planned = true;
        }
      });
      const reader = response.body.getReader();
      const decoder = new TextDecoder();
      for (;;) {
        const { value, done } = await reader.read();
        if (done) break;
        parse(decoder.decode(value, { stream: true }));
      }
      if (controller !== own) return;
      controller = null;
      // `reconnect` (the 15 min lifetime) or the server closing a stream
      // that fell behind: resume from the last revision at once.
      if (planned) delay = MIN_DELAY_MS;
      schedule(false);
    } catch (error) {
      if (controller !== own) return;
      controller = null;
      if (error?.name === 'AbortError') return;
      schedule(true);
    }
  }

  function close() {
    clearTimer();
    if (controller) controller.abort();
    controller = null;
  }

  function onVisibility() {
    if (!running) return;
    if (hidden()) {
      close();
    } else if (!controller && !timer) {
      delay = MIN_DELAY_MS;
      onResume();
      connect();
    }
  }

  return {
    start() {
      if (running) return;
      running = true;
      if (doc) doc.addEventListener('visibilitychange', onVisibility);
      connect();
    },
    stop() {
      running = false;
      close();
      if (doc) doc.removeEventListener('visibilitychange', onVisibility);
      onState('closed');
    },
    // Re-subscribe after a 'limited' or 'denied' stop (« Try again »).
    restart() {
      this.stop();
      this.start();
    },
    get running() {
      return running;
    },
  };
}
