import { test } from 'node:test';
import assert from 'node:assert/strict';
import { proxy } from '../lib/proxy';

test('proxy routes submission to Go and history/read/chat to Python, preserving SSE', async (t) => {
  process.env.GO_BASE_URL = 'http://go'; process.env.AGENT_BASE_URL = 'http://python'; process.env.LAB_USER_ID = '2';
  const urls: string[] = [];
  t.mock.method(globalThis, 'fetch', async (url: string, options: RequestInit) => {
    urls.push(url); assert.equal(new Headers(options.headers).get('X-User-ID'), '2');
    return new Response('data: [DONE]\n\n', { headers: { 'Content-Type': 'text/event-stream', 'x-vercel-ai-ui-message-stream': 'v1' } });
  });
  const result = await proxy(new Request('http://web/api/chat', { method: 'POST', body: '{"id":"c"}' }), ['chat']);
  assert.equal(result.headers.get('x-vercel-ai-ui-message-stream'), 'v1');
  assert.equal(await result.text(), 'data: [DONE]\n\n');
  await proxy(new Request('http://web/api/backtests', { method: 'POST', body: '{"script":"source"}' }), ['backtests']);
  await proxy(new Request('http://web/api/backtests/1'), ['backtests', '1']);
  await proxy(new Request('http://web/api/history?limit=20'), ['history']);
  assert.deepEqual(urls, ['http://python/api/chat', 'http://go/api/backtests', 'http://python/api/backtests/1', 'http://python/api/history?limit=20']);
});
test('proxy handles upstream failures without exposing details', async (t) => {
  t.mock.method(globalThis, 'fetch', async () => { throw new Error('private token'); });
  const response = await proxy(new Request('http://web/api/chat'), ['chat']);
  assert.equal(response.status, 502); assert.ok(!(await response.text()).includes('private'));
});
