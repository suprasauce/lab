import { useEffect, useState } from 'react'
import { BarChart3, ChartNoAxesColumnIncreasing, MessageSquare, Plus, UserRound } from 'lucide-react'
import { NavLink, useLocation, useNavigate } from 'react-router-dom'
import { createConversation, listConversations } from '../api/agent'

export default function Sidebar() {
  const location = useLocation(), navigate = useNavigate()
  const [conversations, setConversations] = useState<{ id: string }[]>([])
  const [error, setError] = useState('')
  const [creating, setCreating] = useState(false)
  const [retry, setRetry] = useState(0)
  useEffect(() => {
    const controller = new AbortController()
    setError('')
    listConversations(controller.signal).then((result) => { if (!controller.signal.aborted) setConversations(result.conversations) })
      .catch((e: unknown) => { if (!controller.signal.aborted) setError(e instanceof Error ? e.message : 'Unable to load conversations.') })
    return () => controller.abort()
  }, [location.pathname, retry])
  async function start() {
    if (creating) return
    setCreating(true); setError('')
    try { const result = await createConversation(); navigate(`/conversations/${result.id}`) }
    catch (e) { setError(e instanceof Error ? e.message : 'Unable to create conversation.') }
    finally { setCreating(false) }
  }
  return <aside className="sidebar">
    <div className="brand"><ChartNoAxesColumnIncreasing size={29} strokeWidth={3} /><span>Lab</span></div>
    <nav aria-label="Main navigation" className="flex flex-col gap-2">
      <button className="nav-link" type="button" onClick={start} disabled={creating} title="New conversation"><Plus size={21} /><span className="nav-label">{creating ? 'Creating...' : 'New Conversation'}</span></button>
      <NavLink to="/backtests" title="My Backtests" className={({ isActive }) => `nav-link ${isActive ? 'nav-link-active' : ''}`}><BarChart3 size={21} /><span className="nav-label">My Backtests</span></NavLink>
    </nav>
    <div className="conversation-sidebar">
      <h2>Conversations</h2>
      {error && <div className="sidebar-error" role="alert">{error}<button type="button" className="secondary-button" onClick={() => setRetry((n) => n + 1)}>Retry</button></div>}
      {!conversations.length && !error && <p className="sidebar-empty">No conversations yet</p>}
      <nav aria-label="Conversations">
        {conversations.map(({ id }) => <NavLink key={id} to={`/conversations/${id}`} title={`Conversation ${id}`} className={({ isActive }) => `nav-link ${isActive ? 'nav-link-active' : ''}`}><MessageSquare size={18} /><span className="nav-label">Conversation {id.slice(0, 6)}</span></NavLink>)}
      </nav>
    </div>
    <div className="sidebar-footer"><div className="profile-avatar" role="img" aria-label="Profile"><UserRound size={21} /></div><span className="profile-label">Your workspace</span></div>
  </aside>
}
