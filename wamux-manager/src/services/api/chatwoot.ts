import apiClient, { asInstance } from './client';

// The Chatwoot handlers return bare JSON (no {message, data} envelope),
// so unlike most services these functions use response.data directly.
// All routes are instance-token scoped: the global admin key gets a 401.

export interface ChatwootConfigResponse {
  id: string;
  instanceId: string;
  enabled: boolean;
  baseUrl: string;
  accountId: number;
  inboxId: number;
  markAsReadOnPhoneReply: boolean;
  tokenConfigured: boolean;
  webhookSecretConfigured: boolean;
  signMessages: boolean;
  signDelimiter: string;
  conversationPending: boolean;
  reopenConversation: boolean;
  ignoreJids: string;
  createdAt: string;
  updatedAt: string;
}

export interface ChatwootConfigRequest {
  enabled?: boolean;
  baseUrl: string;
  accountId: number;
  inboxId: number;
  markAsReadOnPhoneReply?: boolean;
  // Empty/omitted on update means "keep the stored secret".
  token?: string;
  webhookSecret?: string;
  signMessages?: boolean;
  signDelimiter?: string;
  conversationPending?: boolean;
  reopenConversation?: boolean;
  ignoreJids?: string;
}

export interface ChatwootSession {
  id: string;
  instanceId: string;
  configId: string;
  remoteJid: string;
  pushName: string;
  contactId: number;
  conversationId: number;
}

/** GET /chatwoot — rejects with ApiError 404 when no config exists. */
export const getChatwootConfig = async (
  instanceToken: string
): Promise<ChatwootConfigResponse> => {
  const response = await apiClient.get<ChatwootConfigResponse>(
    '/chatwoot',
    asInstance(instanceToken)
  );
  return response.data;
};

/** POST /chatwoot — 409 (CHATWOOT_CONFIG_EXISTS) when one already exists. */
export const createChatwootConfig = async (
  instanceToken: string,
  data: ChatwootConfigRequest
): Promise<ChatwootConfigResponse> => {
  const response = await apiClient.post<ChatwootConfigResponse>(
    '/chatwoot',
    data,
    asInstance(instanceToken)
  );
  return response.data;
};

/** PUT /chatwoot/:id */
export const updateChatwootConfig = async (
  instanceToken: string,
  id: string,
  data: ChatwootConfigRequest
): Promise<ChatwootConfigResponse> => {
  const response = await apiClient.put<ChatwootConfigResponse>(
    `/chatwoot/${id}`,
    data,
    asInstance(instanceToken)
  );
  return response.data;
};

/** DELETE /chatwoot/:id (cascades sessions) */
export const deleteChatwootConfig = async (
  instanceToken: string,
  id: string
): Promise<void> => {
  await apiClient.delete(`/chatwoot/${id}`, asInstance(instanceToken));
};

/** GET /chatwoot/sessions */
export const listChatwootSessions = async (
  instanceToken: string
): Promise<ChatwootSession[]> => {
  const response = await apiClient.get<ChatwootSession[]>(
    '/chatwoot/sessions',
    asInstance(instanceToken)
  );
  return response.data ?? [];
};

/** DELETE /chatwoot/sessions/:id */
export const deleteChatwootSession = async (
  instanceToken: string,
  id: string
): Promise<void> => {
  await apiClient.delete(`/chatwoot/sessions/${id}`, asInstance(instanceToken));
};
