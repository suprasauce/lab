export async function proxy(request: Request, path: string[]) {
  const allowed = ['chat', 'messages', 'history', 'backtests'];
  if (!allowed.includes(path[0])) return Response.json({ error: 'Not found.' }, { status: 404 });
  const base = path[0] === 'backtests' && request.method === 'POST'
    ? process.env.GO_BASE_URL || 'http://127.0.0.1:8080'
    : process.env.AGENT_BASE_URL || 'http://127.0.0.1:8001';
  const search = new URL(request.url).search;
  try {
    const headers = new Headers({ 'X-User-ID': process.env.LAB_USER_ID || '2' });
    if (request.headers.has('Content-Type')) headers.set('Content-Type', request.headers.get('Content-Type')!);
    const response = await fetch(`${base.replace(/\/$/, '')}/api/${path.map(encodeURIComponent).join('/')}${search}`, {
      method: request.method, headers, body: request.method === 'GET' ? undefined : await request.text(),
      cache: 'no-store', signal: request.signal,
    });
    const outgoing = new Headers();
    for (const name of ['content-type', 'x-vercel-ai-ui-message-stream', 'cache-control', 'x-accel-buffering']) {
      const value = response.headers.get(name); if (value) outgoing.set(name, value);
    }
    return new Response(response.body, { status: response.status, headers: outgoing });
  } catch {
    return Response.json({ error: 'Unable to reach the Lab service.' }, { status: 502 });
  }
}
