import type { Citation, ConversationDetail, ConversationItem, RetrievalTrace, VerificationResult } from '../types/chat';

export interface StreamChatParams {
  conversation_id?: string;
  question: string;
}

export interface StreamCallbacks {
  onToken: (token: string) => void;
  onCitations: (citations: Citation[]) => void;
  onAnalysis?: (analysis: RetrievalTrace) => void;
  onVerification?: (verification: VerificationResult) => void;
  onConversation?: (conversationId: string) => void;
  onDone: () => void;
  onError: (message: string) => void;
}

export function streamChat(params: StreamChatParams, callbacks: StreamCallbacks): EventSource {
  const query = new URLSearchParams();
  if (params.conversation_id) query.set('conversation_id', params.conversation_id);
  query.set('question', params.question);
  const es = new EventSource(`/api/chat/stream?${query.toString()}`);
  let finished = false;

  es.addEventListener('token', (event) => {
    const raw = (event as MessageEvent).data;
    try {
      const parsed = JSON.parse(raw);
      if (typeof parsed === 'string') {
        callbacks.onToken(parsed);
      } else if (parsed && typeof parsed.delta === 'string') {
        callbacks.onToken(parsed.delta);
      }
    } catch {
      callbacks.onToken(raw);
    }
  });
  es.addEventListener('conversation', (event) => {
    const data = JSON.parse((event as MessageEvent).data);
    callbacks.onConversation?.(data.conversation_id);
  });
  es.addEventListener('citations', (event) => {
    const data = JSON.parse((event as MessageEvent).data);
    callbacks.onCitations(Array.isArray(data) ? data : []);
  });
  es.addEventListener('analysis', (event) => {
    const data = JSON.parse((event as MessageEvent).data);
    callbacks.onAnalysis?.(data);
  });
  es.addEventListener('verification', (event) => {
    const data = JSON.parse((event as MessageEvent).data);
    callbacks.onVerification?.(data);
  });
  es.addEventListener('done', () => {
    finished = true;
    callbacks.onDone();
    es.close();
  });
  es.addEventListener('app_error', (event) => {
    finished = true;
    const raw = (event as MessageEvent).data;
    let message = 'stream error';
    try {
      const parsed = JSON.parse(raw);
      message = typeof parsed === 'string' ? parsed : parsed?.error || message;
    } catch {
      if (raw) message = raw;
    }
    callbacks.onError(message);
    es.close();
  });
  es.onerror = () => {
    if (finished) return;
    finished = true;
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

export async function deleteConversation(id: string): Promise<void> {
  const res = await fetch(`/api/conversations/${id}`, { method: 'DELETE' });
  if (!res.ok) throw new Error(await res.text());
}
