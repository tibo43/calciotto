import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest';
import { createChatStream, createSseParser, chatStreamUrl } from '@/services/chatStream';

vi.mock('@/services/api', () => ({ apiBaseUrl: 'https://api.test', authorizedFetch: vi.fn() }));

const encoder = new TextEncoder();
function body(chunks, { hang = false } = {}) {
  let index = 0;
  return {
    getReader: () => ({
      read: () => {
        if (index < chunks.length) return Promise.resolve({ value: encoder.encode(chunks[index++]), done: false });
        return hang ? new Promise(() => {}) : Promise.resolve({ done: true });
      },
    }),
  };
}
const ok = (chunks, options) => ({ ok: true, status: 200, body: body(chunks, options) });
const status = (code) => ({ ok: false, status: code, body: null });
const fakeDoc = () => {
  const listeners = {};
  return {
    visibilityState: 'visible',
    addEventListener: (type, fn) => { listeners[type] = fn; },
    removeEventListener: (type) => { delete listeners[type]; },
    fire(type) { listeners[type]?.(); },
  };
};

describe('createSseParser', () => {
  it('splits events across chunks and ignores comments and retry', () => {
    const events = [];
    const parse = createSseParser((event) => events.push(event));
    parse('retry: 3000\n\n: ping\n\nid: 7\nevent: mes');
    parse('sage\ndata: {"id":7}\n\nevent: reset\ndata: {}\r\n\r\n');
    expect(events).toEqual([
      { event: 'message', data: '{"id":7}', id: '7' },
      { event: 'reset', data: '{}', id: '' },
    ]);
  });
});

describe('createChatStream', () => {
  beforeEach(() => { vi.useFakeTimers(); });
  afterEach(() => { vi.useRealTimers(); });

  it('builds the URL on the API origin, with since', () => {
    expect(chatStreamUrl('g1', 0)).toBe('https://api.test/groups/g1/chat/stream');
    expect(chatStreamUrl('g1', 42)).toBe('https://api.test/groups/g1/chat/stream?since=42');
  });

  it('delivers messages, then resumes with since on reconnect', async () => {
    const fetchImpl = vi.fn()
      .mockResolvedValueOnce(ok(['id: 8\nevent: message\ndata: {"id":5,"revision":8,"text":"hi"}\n\nevent: reconnect\ndata: {}\n\n']))
      .mockResolvedValueOnce(ok([], { hang: true }));
    const onMessage = vi.fn();
    let last = 0;
    const stream = createChatStream('g1', {
      fetchImpl, doc: fakeDoc(), lastRevision: () => last, onMessage: (m) => { last = m.revision; onMessage(m); },
    });
    stream.start();
    await vi.runAllTimersAsync();
    expect(onMessage).toHaveBeenCalledWith({ id: 5, revision: 8, text: 'hi' });
    expect(fetchImpl.mock.calls[0][0]).toBe('https://api.test/groups/g1/chat/stream');
    expect(fetchImpl.mock.calls[1][0]).toBe('https://api.test/groups/g1/chat/stream?since=8');
    stream.stop();
  });

  it('reloads on reset and reconnects without since', async () => {
    const fetchImpl = vi.fn()
      .mockResolvedValueOnce(ok(['event: reset\ndata: {}\n\n']))
      .mockResolvedValueOnce(ok([], { hang: true }));
    const onReset = vi.fn();
    const stream = createChatStream('g1', { fetchImpl, doc: fakeDoc(), lastRevision: () => 9, onReset });
    stream.start();
    await vi.runAllTimersAsync();
    expect(onReset).toHaveBeenCalled();
    expect(fetchImpl.mock.calls[0][0]).toContain('since=9');
    expect(fetchImpl.mock.calls[1][0]).toBe('https://api.test/groups/g1/chat/stream');
    stream.stop();
  });

  it('passes typing and presence events on', async () => {
    const fetchImpl = vi.fn()
      .mockResolvedValueOnce(ok([
        'event: presence\ndata: {"online":["a","b"]}\n\n',
        'event: typing\ndata: {"player_id":"b"}\n\nevent: typing\ndata: not json\n\n',
      ], { hang: true }));
    const onTyping = vi.fn();
    const onPresence = vi.fn();
    const stream = createChatStream('g1', { fetchImpl, doc: fakeDoc(), onTyping, onPresence });
    stream.start();
    await vi.advanceTimersByTimeAsync(10);
    expect(onPresence).toHaveBeenCalledWith(['a', 'b']);
    expect(onTyping).toHaveBeenCalledTimes(1);
    expect(onTyping).toHaveBeenCalledWith('b');
    stream.stop();
  });

  it.each([[403, 'denied'], [429, 'limited']])('stops on %s', async (code, state) => {
    const fetchImpl = vi.fn().mockResolvedValue(status(code));
    const onState = vi.fn();
    const stream = createChatStream('g1', { fetchImpl, doc: fakeDoc(), onState });
    stream.start();
    await vi.runAllTimersAsync();
    expect(onState).toHaveBeenLastCalledWith(state);
    expect(fetchImpl).toHaveBeenCalledTimes(1);
  });

  it('retries a failure with a growing delay', async () => {
    const fetchImpl = vi.fn().mockRejectedValueOnce(new TypeError('network'))
      .mockResolvedValueOnce(ok([], { hang: true }));
    const onState = vi.fn();
    const stream = createChatStream('g1', { fetchImpl, doc: fakeDoc(), onState });
    stream.start();
    await vi.advanceTimersByTimeAsync(10);
    expect(onState).toHaveBeenCalledWith('down');
    expect(fetchImpl).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1000);
    expect(fetchImpl).toHaveBeenCalledTimes(2);
    stream.stop();
  });

  it('closes while the page is hidden and reopens when shown', async () => {
    const doc = fakeDoc();
    let signal;
    const fetchImpl = vi.fn((url, init) => { signal = init.signal; return Promise.resolve(ok([], { hang: true })); });
    const onResume = vi.fn();
    const stream = createChatStream('g1', { fetchImpl, doc, onResume, lastRevision: () => 3 });
    stream.start();
    await vi.advanceTimersByTimeAsync(10);
    doc.visibilityState = 'hidden';
    doc.fire('visibilitychange');
    expect(signal.aborted).toBe(true);
    await vi.advanceTimersByTimeAsync(60000);
    expect(fetchImpl).toHaveBeenCalledTimes(1);
    doc.visibilityState = 'visible';
    doc.fire('visibilitychange');
    await vi.advanceTimersByTimeAsync(10);
    expect(onResume).toHaveBeenCalled();
    expect(fetchImpl).toHaveBeenCalledTimes(2);
    expect(fetchImpl.mock.calls[1][0]).toContain('since=3');
    stream.stop();
  });
});
