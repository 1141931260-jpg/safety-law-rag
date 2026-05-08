import type { Citation, ConversationDetail, ConversationItem } from '../types/chat';

export interface StreamChatParams {
  conversation_id?: string;
  question: string;
}

export interface StreamCallbacks {
  onToken: (token: string) => void;
  onCitations: (citations: Citation[]) => void;
  onConversation?: (conversationId: string) => void;
  onDone: () => void;
  onError: (message: string) => void;
}

export function streamChat(params: StreamChatParams, callbacks: StreamCallbacks): EventSource {
  const query = new URLSearchParams();
  if (params.conversation_id) query.set('conversation_id', params.conversation_id);
  query.set('question', params.question);
  const es = new EventSource(`/api/chat/stream?${query.toString()}`);

  es.addEventListener('token', (event) => callbacks.onToken((event as MessageEvent).data));
  es.addEventListener('conversation', (event) => {
    const data = JSON.parse((event as MessageEvent).data);
    callbacks.onConversation?.(data.conversation_id);
  });
  es.addEventListener('citations', (event) => {
    const data = JSON.parse((event as MessageEvent).data);
    callbacks.onCitations(Array.isArray(data) ? data : []);
  });
  es.addEventListener('done', () => {
    callbacks.onDone();
    es.close();
  });
  es.addEventListener('app_error', (event) => {
    callbacks.onError((event as MessageEvent).data || 'stream error');
    es.close();
  });
  es.onerror = () => {
    callbacks.onError('SSE connection failed');
    es.close();
  };
  return es;
}

export async function listConversations(): Promise<ConversationItem[]> {
  const res = await fetch('/api/conversations');
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

export async function getConversation(id: string): Promise<ConversationDetail> {
  const res = await fetch(`/api/conversations/${id}`);
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}
