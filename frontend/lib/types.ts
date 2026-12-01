import type { UIMessage } from 'ai';
export type ScriptData = { language: 'python'; source: string };
export type ChatMessage = UIMessage<{ status?: 'PENDING' | 'COMPLETED' | 'FAILED' }, { script: ScriptData; 'waiting-status': { message: string } }>;
export type Chat = { id: string; title: string; createdAt: string; visibility: 'private' };
