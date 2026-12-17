/**
 * Call API (WhatsApp Web instances only).
 *
 * These endpoints are scoped to one instance, so the instance token is sent
 * in the `apikey` header (see messages.ts).
 */

import apiClient, { asInstance } from './client';

/** API view of one tracked call (GET /call/active, POST /call/start|accept). */
export interface CallInfo {
  callId: string;
  peer: string;
  state: string;
  video: boolean;
  incoming: boolean;
  startedAt: string;
}

interface Envelope<T> {
  message: string;
  data: T;
}

/** List calls currently tracked for the instance. GET /call/active */
export const listActiveCalls = async (instanceToken: string): Promise<CallInfo[]> => {
  const response = await apiClient.get<Envelope<CallInfo[]>>('/call/active', asInstance(instanceToken));
  return response.data.data ?? [];
};

/** Start an outgoing 1:1 call. POST /call/start */
export const startCall = async (
  instanceToken: string,
  number: string,
  video: boolean
): Promise<CallInfo> => {
  const response = await apiClient.post<Envelope<CallInfo>>(
    '/call/start',
    { number, video },
    asInstance(instanceToken)
  );
  return response.data.data;
};

/** Answer a ringing incoming call. POST /call/accept */
export const acceptCall = async (instanceToken: string, callId: string): Promise<CallInfo> => {
  const response = await apiClient.post<Envelope<CallInfo>>(
    '/call/accept',
    { callId },
    asInstance(instanceToken)
  );
  return response.data.data;
};

/** End any tracked call. POST /call/end */
export const endCall = async (instanceToken: string, callId: string): Promise<void> => {
  await apiClient.post('/call/end', { callId }, asInstance(instanceToken));
};

/** Recording metadata returned by POST /call/recording/start|stop. */
export interface CallRecordingInfo {
  callId: string;
  instanceId: string;
  startedAt: string;
  endedAt?: string;
  durationSeconds: number;
  audioBytes: number;
  videoBytes: number;
  audioFile: string;
  videoFile?: string;
}

/** Start recording a tracked 1:1 call. POST /call/recording/start */
export const startRecording = async (
  instanceToken: string,
  callId: string
): Promise<CallRecordingInfo> => {
  const response = await apiClient.post<Envelope<CallRecordingInfo>>(
    '/call/recording/start',
    { callId },
    asInstance(instanceToken)
  );
  return response.data.data;
};

/** Stop recording a tracked 1:1 call. POST /call/recording/stop */
export const stopRecording = async (
  instanceToken: string,
  callId: string
): Promise<CallRecordingInfo> => {
  const response = await apiClient.post<Envelope<CallRecordingInfo>>(
    '/call/recording/stop',
    { callId },
    asInstance(instanceToken)
  );
  return response.data.data;
};

/** Reject a ringing incoming call. POST /call/reject */
export const rejectCall = async (
  instanceToken: string,
  callCreator: string,
  callId: string
): Promise<void> => {
  await apiClient.post('/call/reject', { callCreator, callId }, asInstance(instanceToken));
};

/**
 * Short-lived instance-scoped ticket for the browser media WebSocket
 * (browsers cannot send headers). POST /ws/ticket with the instance token.
 */
export const fetchCallMediaTicket = async (instanceToken: string): Promise<string> => {
  const response = await apiClient.post<{ ticket: string }>('/ws/ticket', null, asInstance(instanceToken));
  return response.data.ticket;
};
