import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { resolve } from 'node:path';
import { DefaultChatTransport, readUIMessageStream } from 'ai';
import type { ChatMessage } from '../lib/types';

test('the native AI SDK consumes real Python SSE and restores the same script part', async () => {
  const python = process.env.AGENT_PYTHON || resolve('../agent/.venv', process.platform === 'win32' ? 'Scripts/python.exe' : 'bin/python');
  const fixture = JSON.parse(execFileSync(python, ['tests/sse_fixture.py'], { encoding: 'utf8' }));
  const transport = new DefaultChatTransport<ChatMessage>({
    api: 'http://test/api/chat',
    fetch: async () => new Response(fixture.body, { headers: { 'Content-Type': 'text/event-stream', 'x-vercel-ai-ui-message-stream': 'v1' } }),
  });
  const stream = await transport.sendMessages({ trigger: 'submit-message', messageId: undefined, abortSignal: undefined, chatId: 'chat1', messages: [{ id: 'second', role: 'user', parts: [{ type: 'text', text: '09:15' }] }] });
  let result: ChatMessage | undefined;
  for await (const message of readUIMessageStream<ChatMessage>({ stream })) result = message;
  assert.equal(result?.id, fixture.persisted.id);
  assert.deepEqual(JSON.parse(JSON.stringify(result?.parts)), fixture.persisted.parts);
  assert.equal(result?.metadata?.status, 'COMPLETED');
  assert.equal(result?.parts[1].type, 'data-script');
  assert.ok(!fixture.body.includes('<button'));
});
