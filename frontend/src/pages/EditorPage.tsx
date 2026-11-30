import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { LoaderCircle, MessageSquare, Send } from 'lucide-react'
import { createConversation, getConversation, getMessage, submitMessage, type ConversationMessage } from '../api/agent'
import { createBacktest } from '../api/backtests'
import AgentHTML from '../components/AgentHTML'

export default function EditorPage() {
  const { cid } = useParams()
  return <ConversationChat key={cid ?? 'new'} cid={cid} />
}

function ConversationChat({ cid }: { cid?: string }) {
  const navigate = useNavigate()
  const [messages, setMessages] = useState<ConversationMessage[]>([])
  const [text, setText] = useState('')
  const [loading, setLoading] = useState(!!cid)
  const [loadError, setLoadError] = useState('')
  const [error, setError] = useState('')
  const [sending, setSending] = useState(false)
  const [running, setRunning] = useState<string>()
  const [submitted, setSubmitted] = useState<Record<string, string>>({})
  const [pollError, setPollError] = useState('')
  const [retry, setRetry] = useState(0)
  const [reload, setReload] = useState(0)
  const action = useRef<AbortController | null>(null)
  const bottom = useRef<HTMLDivElement>(null)
  const pending = messages.find((m) => m.status === 'PENDING')?.id
  const busy = sending || pending !== undefined || loading

  useEffect(() => {
    if (!cid) return
    const controller = new AbortController()
    setLoading(true); setLoadError('')
    getConversation(cid, controller.signal).then((result) => { if (!controller.signal.aborted) setMessages(result.messages) })
      .catch((e: unknown) => { if (!controller.signal.aborted) setLoadError(e instanceof Error ? e.message : 'Unable to load conversation.') })
      .finally(() => { if (!controller.signal.aborted) setLoading(false) })
    return () => controller.abort()
  }, [cid, reload])
  useEffect(() => () => action.current?.abort(), [])
  useEffect(() => { bottom.current?.scrollIntoView({ block: 'nearest' }) }, [messages])
  useEffect(() => {
    if (!cid || pending === undefined) return
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout> | undefined
    setPollError('')
    async function poll() {
      try {
        const result = await getMessage(cid!, pending!, controller.signal)
        if (controller.signal.aborted) return
        setMessages((previous) => previous.map((m) => m.id === result.id ? result : m))
        if (result.status === 'PENDING') timer = setTimeout(poll, 1500)
      } catch (e) {
        if (!controller.signal.aborted) setPollError(e instanceof Error ? e.message : 'Unable to check response.')
      }
    }
    void poll()
    return () => { controller.abort(); clearTimeout(timer) }
  }, [cid, pending, retry])

  async function send(event: FormEvent) {
    event.preventDefault()
    if (busy || !text.trim() || action.current || loadError) return
    const controller = new AbortController(); action.current = controller
    setSending(true); setError('')
    try {
      const id = cid ?? (await createConversation(controller.signal)).id
      await submitMessage(id, text.trim(), controller.signal)
      if (controller.signal.aborted) return
      setText('')
      if (!cid) { navigate(`/conversations/${id}`); return }
      // Read canonical history; Go assigns both user and assistant message IDs.
      setReload((n) => n + 1)
    } catch (e) {
      if (!controller.signal.aborted) {
        setError(e instanceof Error ? e.message : 'Unable to submit prompt.')
        if (cid) setReload((n) => n + 1)
      }
    } finally { action.current = null; if (!controller.signal.aborted) setSending(false) }
  }

  async function run(script: string, key: string) {
    if (action.current || submitted[key]) return
    const controller = new AbortController(); action.current = controller
    setRunning(key); setError('')
    try {
      const result = await createBacktest(script, controller.signal)
      if (!controller.signal.aborted) setSubmitted((previous) => ({ ...previous, [key]: result.id }))
    } catch (e) {
      if (!controller.signal.aborted) setError(e instanceof Error ? e.message : 'Unable to submit backtest.')
    } finally { action.current = null; if (!controller.signal.aborted) setRunning(undefined) }
  }

  return <>
    <header className="page-header"><div><h1>{cid ? 'Conversation' : 'Strategy Builder'}</h1><p className="page-subtitle">Describe your idea. Refine the rules. Run your backtest.</p></div></header>
    {loading && <p className="panel-message" role="status">Loading conversation...</p>}
    {loadError && <div className="error-message" role="alert">{loadError} <button className="secondary-button" onClick={() => setReload((n) => n + 1)}>Retry</button></div>}
    <section className="agent-chat" aria-label="Strategy conversation">
      <div className="agent-messages" role="log" aria-live="polite">
        {!loading && !loadError && !messages.length && <div className="agent-welcome"><MessageSquare size={28} /><h2>What would you like to backtest?</h2><p>Tell me the instrument, dates, and trading rules. I will ask about anything that needs clarification.</p></div>}
        {messages.map((message) => <article key={message.id} className={`agent-message agent-message-${message.role}`}>
          <span>{message.role === 'user' ? 'You' : 'Lab'}</span>
          {message.content.map((block, index) => {
            const key = `${message.id}/${index}`
            if (block.type === 'text') return <p key={key}>{block.data.text}</p>
            if (block.type === 'html') return <div key={key}>
              <AgentHTML html={block.data.html} onRun={() => void run(block.data.script, key)} disabled={!!running || sending || !!submitted[key]} />
              {running === key && <p role="status">Submitting backtest...</p>}
              {submitted[key] && <p className="save-success" role="status">Backtest submitted. <Link to={`/backtests/${submitted[key]}`}>View backtest</Link> or open <Link to="/backtests">My Backtests</Link>.</p>}
            </div>
            return null
          })}
          {message.status === 'PENDING' && <p className="agent-working" role="status"><LoaderCircle size={16} className="loading-icon" />Thinking...</p>}
          {message.status === 'FAILED' && <p className="error-message">Response failed. You can send another message.</p>}
        </article>)}
        <div ref={bottom} />
      </div>
      <form className="agent-compose" onSubmit={send}>
        <label htmlFor="strategy-message" className="sr-only">Your strategy or clarification</label>
        <textarea id="strategy-message" rows={3} value={text} maxLength={20000} onChange={(event) => setText(event.target.value)} disabled={busy || !!running || !!loadError} placeholder="Describe your strategy or answer the questions..." />
        <button className="run-button" type="submit" disabled={busy || !!running || !!loadError || !text.trim()}><Send size={16} />{sending ? 'Sending...' : 'Send'}</button>
      </form>
    </section>
    {error && <p className="error-message" role="alert">{error}</p>}
    {pollError && <div className="error-message" role="alert">{pollError} <button className="secondary-button" onClick={() => setRetry((n) => n + 1)}>Check again</button></div>}
  </>
}
