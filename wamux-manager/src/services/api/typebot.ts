import apiClient, { asInstance } from './client';

// The Typebot handlers return bare JSON (no {message, data} envelope),
// so these functions use response.data directly. All routes are
// instance-token scoped: the global admin key gets a 401.

export interface TypebotConfig {
  id: string;
  instanceId: string;
  enabled: boolean;
  description: string;
  url: string;
  /** Public flow name: the {typebot} in /api/v1/typebots/{typebot}/startChat. */
  typebot: string;
  /** Minutes without interaction before the session expires (0 = never). */
  expire: number;
  keywordFinish: string;
  unknownMessage: string;
  /** Pause in ms before each bot message (0 = immediate). */
  delayMessage: number;
  listeningFromMe: boolean;
  stopBotFromMe: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface TypebotConfigRequest {
  enabled?: boolean;
  description?: string;
  url: string;
  typebot: string;
  expire?: number;
  keywordFinish?: string;
  unknownMessage?: string;
  delayMessage?: number;
  listeningFromMe?: boolean;
  stopBotFromMe?: boolean;
}

export interface TypebotSession {
  id: string;
  instanceId: string;
  typebotId: string;
  remoteJid: string;
  pushName: string;
  sessionId: string;
  status: string;
  awaitUser: boolean;
  msgCount: number;
}

/** GET /typebot — every bot configured for the instance (bare array). */
export const listTypebotBots = async (instanceToken: string): Promise<TypebotConfig[]> => {
  const response = await apiClient.get<TypebotConfig[]>('/typebot', asInstance(instanceToken));
  return response.data ?? [];
};

/** POST /typebot */
export const createTypebotBot = async (
  instanceToken: string,
  data: TypebotConfigRequest
): Promise<TypebotConfig> => {
  const response = await apiClient.post<TypebotConfig>(
    '/typebot',
    data,
    asInstance(instanceToken)
  );
  return response.data;
};

/** PUT /typebot/:id — string fields left empty keep the stored value. */
export const updateTypebotBot = async (
  instanceToken: string,
  id: string,
  data: TypebotConfigRequest
): Promise<TypebotConfig> => {
  const response = await apiClient.put<TypebotConfig>(
    `/typebot/${id}`,
    data,
    asInstance(instanceToken)
  );
  return response.data;
};

/** DELETE /typebot/:id (cascades sessions) */
export const deleteTypebotBot = async (instanceToken: string, id: string): Promise<void> => {
  await apiClient.delete(`/typebot/${id}`, asInstance(instanceToken));
};

/** GET /typebot/sessions */
export const listTypebotSessions = async (
  instanceToken: string
): Promise<TypebotSession[]> => {
  const response = await apiClient.get<TypebotSession[]>(
    '/typebot/sessions',
    asInstance(instanceToken)
  );
  return response.data ?? [];
};

/** PUT /typebot/sessions/:id/status — opened | paused | closed */
export const updateTypebotSessionStatus = async (
  instanceToken: string,
  id: string,
  status: string
): Promise<void> => {
  await apiClient.put(`/typebot/sessions/${id}/status`, { status }, asInstance(instanceToken));
};

/** DELETE /typebot/sessions/:id */
export const deleteTypebotSession = async (
  instanceToken: string,
  id: string
): Promise<void> => {
  await apiClient.delete(`/typebot/sessions/${id}`, asInstance(instanceToken));
};
