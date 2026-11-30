import { request } from './client'

export type ContentBlock = { type: 'text'; data: { text: string } } | { type: 'html'; data: { html: string; script: string } }
export interface ConversationMessage {
  id: number
  role: 'user' | 'assistant'
  status?: 'PENDING' | 'COMPLETED' | 'FAILED'
  content: ContentBlock[]
}
export interface Conversation { id: string; messages: ConversationMessage[] }
const path = (id: string) => `/api/conversations/${encodeURIComponent(id)}`
export const createConversation = (signal?: AbortSignal) => request<{ id: string }>('/api/conversations', { method: 'POST', signal })
export const listConversations = (signal?: AbortSignal) => request<{ conversations: { id: string }[] }>('/api/conversations', { signal })
export const getConversation = (id: string, signal?: AbortSignal) => request<Conversation>(path(id), { signal })
export const submitMessage = (id: string, content: string, signal?: AbortSignal) => request<ConversationMessage>(`${path(id)}/messages`, { method: 'POST', body: JSON.stringify({ content }), signal })
export const getMessage = (id: string, mid: number, signal?: AbortSignal) => request<ConversationMessage>(`${path(id)}/messages/${mid}`, { signal })
