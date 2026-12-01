"use client";
// Adapted from vercel/chatbot's ChatShell and ActiveChatProvider.
import { useChat } from '@ai-sdk/react';
import { DefaultChatTransport } from 'ai';
import { ArrowUp, Check, Copy, LoaderCircle } from 'lucide-react';
import { usePathname } from 'next/navigation';
import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { useSWRConfig } from 'swr';
import { Streamdown } from 'streamdown';
import { code } from '@streamdown/code';
import { Button } from '@/components/ui/button';
import { Textarea } from '@/components/ui/textarea';
import { SidebarTrigger } from '@/components/ui/sidebar';
import { request } from '@/lib/api';
import { createBacktest } from '@/lib/backtests';
import type { ChatMessage, ScriptData } from '@/lib/types';
import Link from 'next/link';

export function ChatShell() {
  const pathname = usePathname();
  const newId = useRef(crypto.randomUUID());
  const previousPath = useRef(pathname);
  const [, redraw] = useState(0);
  if (pathname === '/' && previousPath.current !== pathname) newId.current = crypto.randomUUID();
  previousPath.current = pathname;
  useEffect(() => {
    const reset = () => { newId.current = crypto.randomUUID(); redraw((n) => n + 1); };
    window.addEventListener('lab-new-chat', reset);
    return () => window.removeEventListener('lab-new-chat', reset);
  }, []);
  const match = pathname.match(/^\/chat\/([^/]+)$/);
  const id = match?.[1] ?? newId.current;
  return <ChatSession key={id} id={id} existing={!!match} />;
}

function ChatSession({ id, existing }: { id: string; existing: boolean }) {
  const { mutate } = useSWRConfig();
  const [input, setInput] = useState('');
  const [loading, setLoading] = useState(existing);
  const [loadError, setLoadError] = useState('');
  const [retry, setRetry] = useState(0);
  const initialized = useRef(!existing);
  const bottom = useRef<HTMLDivElement>(null);
  const transport = useMemo(() => new DefaultChatTransport<ChatMessage>({
    api: '/api/chat',
    prepareSendMessagesRequest: ({ id, messages }) => ({
      body: { id, message: messages.at(-1), selectedVisibilityType: 'private' },
    }),
  }), []);
  const { messages, setMessages, sendMessage, status, error, clearError, resumeStream } = useChat<ChatMessage>({
    id, transport,
    onFinish: () => { void mutate('/api/history?limit=100'); },
  });
  useEffect(() => {
    if (initialized.current) return;
    const controller = new AbortController();
    setLoading(true); setLoadError('');
    request<{ messages: ChatMessage[] }>(`/api/messages?chatId=${encodeURIComponent(id)}`, { signal: controller.signal })
      .then((data) => {
        if (controller.signal.aborted) return;
        setMessages(data.messages); initialized.current = true;
        if (data.messages.at(-1)?.metadata?.status === 'PENDING') {
          void resumeStream().then(async () => {
            const latest = await request<{ messages: ChatMessage[] }>(`/api/messages?chatId=${encodeURIComponent(id)}`, { signal: controller.signal });
            if (!controller.signal.aborted) setMessages(latest.messages);
          }).catch((e: unknown) => {
            if (!controller.signal.aborted) { initialized.current = false; setLoadError(e instanceof Error ? e.message : 'Unable to resume response.'); }
          });
        }
      }).catch((e: unknown) => {
        if (!controller.signal.aborted) setLoadError(e instanceof Error ? e.message : 'Unable to load chat.');
      }).finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [id, retry, setMessages, resumeStream]);
  useEffect(() => { bottom.current?.scrollIntoView({ block: 'nearest' }); }, [messages, status]);
  const busy = status === 'submitted' || status === 'streaming';
  const incomplete = messages.at(-1)?.metadata?.status === 'PENDING' && !busy;
  function submit(event: FormEvent) {
    event.preventDefault();
    if (!input.trim() || busy || loading || loadError || incomplete) return;
    const text = input.trim(); setInput(''); clearError();
    window.history.replaceState({}, '', `/chat/${id}`);
    void sendMessage({ text });
  }
  return <div className="flex h-dvh min-w-0 flex-col bg-background">
    <header className="flex h-14 shrink-0 items-center gap-3 border-b px-4"><SidebarTrigger /><span className="text-sm font-medium">Strategy conversation</span></header>
    <div className="flex-1 overflow-y-auto" role="log" aria-label="Conversation" aria-live="polite">
      <div className="mx-auto w-full max-w-3xl space-y-6 px-4 py-8 md:px-8">
        {loading && <p className="text-sm text-muted-foreground">Loading conversation...</p>}
        {loadError && <div role="alert" className="text-sm text-destructive">{loadError} <Button variant="outline" size="sm" onClick={() => setRetry((x) => x + 1)}>Retry</Button></div>}
        {!loading && !loadError && messages.length === 0 && <div className="py-28 text-center"><h1 className="text-2xl font-semibold tracking-tight md:text-3xl">What would you like to backtest?</h1><p className="mt-3 text-sm text-muted-foreground">Describe a strategy. Refine the rules. Test your idea.</p></div>}
        {messages.map((message) => <article key={message.id} className={`flex flex-col gap-3 ${message.role === 'user' ? 'ml-auto max-w-[85%] items-end' : 'w-full'}`}>
          <span className="text-xs text-muted-foreground">{message.role === 'user' ? 'You' : 'Lab'}</span>
          {message.parts.map((part, index) => {
            if (part.type === 'text') return <div key={index} className={message.role === 'user' ? 'rounded-2xl bg-muted px-4 py-3 text-sm whitespace-pre-wrap' : 'w-full text-sm leading-7'}>{message.role === 'user' ? part.text : <Streamdown>{part.text}</Streamdown>}</div>;
            if (part.type === 'data-script') return <ScriptCard key={index} data={part.data} />;
            return null;
          })}
          {message.metadata?.status === 'FAILED' && <p className="text-xs text-destructive">Generation failed. You can clarify or try a new message.</p>}
        </article>)}
        {busy && <p role="status" className="flex items-center gap-2 text-sm text-muted-foreground"><LoaderCircle className="size-4 animate-spin" />Thinking...</p>}
        {incomplete && <div role="status" className="text-sm text-muted-foreground">Generation is still in progress. <Button variant="outline" size="sm" onClick={() => { initialized.current = false; setRetry((x) => x + 1); }}>Reload response</Button></div>}
        {error && <p role="alert" className="text-sm text-destructive">{error.message}</p>}
        <div ref={bottom} />
      </div>
    </div>
    <div className="mx-auto w-full max-w-3xl px-4 pb-5 md:px-8"><form onSubmit={submit} className="rounded-2xl border bg-muted/30 p-3">
      <label htmlFor="prompt" className="sr-only">Describe your strategy</label>
      <Textarea id="prompt" value={input} maxLength={20000} onChange={(e) => setInput(e.target.value)} placeholder="Describe a strategy or answer the questions..." className="max-h-48 min-h-20 border-0 bg-transparent shadow-none focus-visible:ring-0" disabled={loading || !!loadError || busy || !!incomplete}
        onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) { e.preventDefault(); e.currentTarget.form?.requestSubmit(); } }} />
      <div className="flex items-center justify-between px-1 pt-2"><span className="text-xs text-muted-foreground">Starlark strategy builder</span><Button type="submit" size="icon" aria-label="Send message" disabled={loading || !!loadError || busy || !!incomplete || !input.trim()}><ArrowUp className="size-4" /></Button></div>
    </form><p className="mt-2 text-center text-[11px] text-muted-foreground">Review generated code before running a backtest.</p></div>
  </div>;
}

function ScriptCard({ data }: { data: ScriptData }) {
  const [running, setRunning] = useState(false);
  const [backtest, setBacktest] = useState<string>();
  const [error, setError] = useState('');
  const [copied, setCopied] = useState(false);
  const action = useRef(false);
  async function run() {
    if (action.current || backtest) return;
    action.current = true; setRunning(true); setError('');
    try { setBacktest((await createBacktest(data.source)).id); }
    catch (e) { setError(e instanceof Error ? e.message : 'Unable to submit backtest.'); }
    finally { action.current = false; setRunning(false); }
  }
  return <section className="w-full overflow-hidden rounded-xl border bg-card" aria-label="Generated strategy">
    <div className="flex items-center justify-between border-b px-4 py-2"><span className="text-xs text-muted-foreground">strategy.star</span><Button size="sm" variant="ghost" onClick={async () => { try { await navigator.clipboard.writeText(data.source); setCopied(true); } catch { setError('Unable to copy. Select the script manually.'); } }}>{copied ? <Check className="size-3" /> : <Copy className="size-3" />}{copied ? 'Copied' : 'Copy'}</Button></div>
    <div className="max-h-[440px] overflow-auto p-4 text-xs"><ScriptCode source={data.source} /></div>
    <div className="flex flex-wrap items-center gap-3 border-t p-3"><Button onClick={() => void run()} disabled={running || !!backtest}>{running ? 'Submitting...' : backtest ? 'Backtest submitted' : 'Run Backtest'}</Button>{backtest && <Link href={`/backtests/${backtest}`} className="text-sm underline underline-offset-4">View backtest</Link>}{error && <p role="alert" className="text-xs text-destructive">{error}</p>}</div>
  </section>;
}
function ScriptCode({ source }: { source: string }) {
  // A fence longer than any source backtick run keeps the script a single code block.
  const fence = '`'.repeat(Math.max(3, ...(source.match(/`+/g) ?? []).map((s) => s.length + 1)));
  return <Streamdown plugins={{ code }}>{`${fence}python\n${source}\n${fence}`}</Streamdown>;
}
