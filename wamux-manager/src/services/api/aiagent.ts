import apiClient, { asInstance } from './client';

// AI agent handlers return bare JSON (no {message, data} envelope), instance
// token scoped. Providers: openai (OpenAI-compatible), dify, webhook (n8n).

export type AIProvider = 'openai' | 'dify' | 'flowise' | 'webhook';

export interface AIConfig {
  id: string;
  instanceId: string;
  enabled: boolean;
  provider: AIProvider | string;
  name: string;
  baseUrl: string;
  apiKeyConfigured: boolean;
  model: string;
  systemPrompt: string;
  contextMessages: number;
  temperature: number;
  maxTokens: number;
  timeoutMs: number;
  ignoreGroups: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface AIConfigRequest {
  enabled?: boolean;
  provider?: string;
  name?: string;
  baseUrl?: string;
  apiKey?: string;
  model?: string;
  systemPrompt?: string;
  contextMessages?: number;
  temperature?: number;
  maxTokens?: number;
  timeoutMs?: number;
  ignoreGroups?: boolean;
}

export interface AISession {
  id: string;
  instanceId: string;
  remoteJid: string;
  conversationId?: string;
  history?: string;
  createdAt: string;
  updatedAt: string;
}

/** GET /ai — rejects with ApiError 404 when no config exists. */
export const getAIConfig = async (instanceToken: string): Promise<AIConfig> => {
  const response = await apiClient.get<AIConfig>('/ai', asInstance(instanceToken));
  return response.data;
};

/** POST /ai — 409 (AI_CONFIG_EXISTS) when one already exists. */
export const createAIConfig = async (
  instanceToken: string,
  data: AIConfigRequest
): Promise<AIConfig> => {
  const response = await apiClient.post<AIConfig>('/ai', data, asInstance(instanceToken));
  return response.data;
};

/** PUT /ai/:id — apiKey omitted/empty keeps the stored secret. */
export const updateAIConfig = async (
  instanceToken: string,
  id: string,
  data: AIConfigRequest
): Promise<AIConfig> => {
  const response = await apiClient.put<AIConfig>(`/ai/${id}`, data, asInstance(instanceToken));
  return response.data;
};

/** DELETE /ai/:id (also removes sessions) */
export const deleteAIConfig = async (instanceToken: string, id: string): Promise<void> => {
  await apiClient.delete(`/ai/${id}`, asInstance(instanceToken));
};

/** GET /ai/sessions */
export const listAISessions = async (instanceToken: string): Promise<AISession[]> => {
  const response = await apiClient.get<AISession[]>('/ai/sessions', asInstance(instanceToken));
  return response.data ?? [];
};

/** DELETE /ai/sessions/:id */
export const deleteAISession = async (instanceToken: string, id: string): Promise<void> => {
  await apiClient.delete(`/ai/sessions/${id}`, asInstance(instanceToken));
};
