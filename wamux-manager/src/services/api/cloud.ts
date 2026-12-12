/**
 * WhatsApp Cloud API service.
 * Re-exported from ./instances so existing imports keep working.
 */

import apiClient, { asInstance } from './client';
import type {
  CloudCredentialsInput,
  CloudStatus,
  CloudDiagnostics,
  CloudTemplate,
  CloudAccountEvent,
  CloudTemplateInput,
  EmbeddedAsset,
  EmbeddedStart,
  CloudBusinessProfile,
  CoexistenceSyncRequest,
  MarketingMessagesStatus,
  Blocklist,
} from '@/types/instance';

// --- WhatsApp Cloud API -----------------------------------------------------

export const getCloudCredentials = async (instanceToken: string) => {
  const response = await apiClient.get('/cloud/credentials', asInstance(instanceToken));
  return response.data.data;
};

export const setCloudCredentials = async (
  instanceToken: string,
  payload: CloudCredentialsInput
) => {
  const response = await apiClient.put('/cloud/credentials', payload, asInstance(instanceToken));
  return response.data.data;
};

export const verifyCloud = async (instanceToken: string): Promise<CloudStatus> => {
  const response = await apiClient.post('/cloud/verify', {}, asInstance(instanceToken));
  return response.data.data;
};

export const registerCloudPhone = async (
  instanceToken: string,
  pin: string
): Promise<CloudStatus> => {
  const response = await apiClient.post('/cloud/register', { pin }, asInstance(instanceToken));
  return response.data.data;
};

export const getCloudDiagnostics = async (
  instanceToken: string
): Promise<CloudDiagnostics> => {
  const response = await apiClient.get('/cloud/diagnostics', asInstance(instanceToken));
  return response.data.data;
};

export const listCloudTemplates = async (
  instanceToken: string
): Promise<CloudTemplate[]> => {
  const response = await apiClient.get('/cloud/templates', asInstance(instanceToken));
  return response.data.data;
};

export const syncCloudTemplates = async (
  instanceToken: string
): Promise<CloudTemplate[]> => {
  const response = await apiClient.post('/cloud/templates/sync', {}, asInstance(instanceToken));
  return response.data.data;
};

export const deleteCloudTemplate = async (
  instanceToken: string,
  name: string,
  language: string
) => {
  const response = await apiClient.delete(
    `/cloud/templates/${encodeURIComponent(name)}/${encodeURIComponent(language)}`,
    asInstance(instanceToken)
  );
  return response.data;
};

export const deregisterCloudPhone = async (instanceToken: string): Promise<CloudStatus> => {
  const response = await apiClient.post('/cloud/deregister', {}, asInstance(instanceToken));
  return response.data.data;
};

export const listCloudAccountEvents = async (
  instanceToken: string,
  params: { field?: string; limit?: number; offset?: number } = {}
): Promise<CloudAccountEvent[]> => {
  const response = await apiClient.get('/cloud/account-events', {
    ...asInstance(instanceToken),
    params,
  });
  return response.data.data;
};

export const createCloudTemplate = async (
  instanceToken: string,
  payload: CloudTemplateInput
): Promise<CloudTemplate> => {
  const response = await apiClient.post('/cloud/templates', payload, asInstance(instanceToken));
  return response.data.data;
};

export const updateCloudTemplate = async (
  instanceToken: string,
  name: string,
  language: string,
  payload: CloudTemplateInput
): Promise<CloudTemplate> => {
  const response = await apiClient.put(
    `/cloud/templates/${encodeURIComponent(name)}/${encodeURIComponent(language)}`,
    payload,
    asInstance(instanceToken)
  );
  return response.data.data;
};

export const startEmbeddedSignup = async (
  instanceToken: string,
  options: { coexistence?: boolean } = {}
): Promise<EmbeddedStart> => {
  const response = await apiClient.post('/cloud/embedded/start', options, asInstance(instanceToken));
  return response.data.data;
};

export const listEmbeddedAssets = async (
  instanceToken: string,
  state: string
): Promise<EmbeddedAsset[]> => {
  const response = await apiClient.get('/cloud/embedded/assets', {
    ...asInstance(instanceToken),
    params: { state },
  });
  return response.data.data;
};

export const selectEmbeddedAsset = async (
  instanceToken: string,
  state: string,
  wabaId: string,
  phoneNumberId: string
): Promise<CloudStatus> => {
  const response = await apiClient.post('/cloud/embedded/select', { state, wabaId, phoneNumberId }, asInstance(instanceToken));
  return response.data.data;
};

// --- Cloud API: profile, coexistence, marketing, block list -----------------

export const getCloudProfile = async (instanceToken: string): Promise<CloudBusinessProfile> => {
  const response = await apiClient.get('/cloud/profile', asInstance(instanceToken));
  return response.data.data ?? {};
};

/** Changes only the fields present in `profile`. */
export const updateCloudProfile = async (
  instanceToken: string,
  profile: Omit<CloudBusinessProfile, 'profilePictureUrl'>
): Promise<void> => {
  await apiClient.post('/cloud/profile', profile, asInstance(instanceToken));
};

/** Sets the profile picture from a public JPEG/PNG URL. */
export const setCloudProfilePicture = async (instanceToken: string, image: string): Promise<void> => {
  await apiClient.post('/cloud/profile/picture', { image }, asInstance(instanceToken));
};

/** Asks Meta for the WhatsApp Business app's contacts and/or history. */
export const requestCoexistenceSync = async (
  instanceToken: string,
  types: Array<'contacts' | 'history'>
): Promise<CoexistenceSyncRequest[]> => {
  const response = await apiClient.post('/cloud/coexistence/sync', { types }, asInstance(instanceToken));
  return response.data.data ?? [];
};

export const getMarketingMessagesStatus = async (
  instanceToken: string
): Promise<MarketingMessagesStatus> => {
  const response = await apiClient.get('/cloud/marketing-messages/status', asInstance(instanceToken));
  return response.data.data ?? {};
};

export const getBlocklist = async (instanceToken: string): Promise<Blocklist> => {
  const response = await apiClient.get('/user/blocklist', asInstance(instanceToken));
  return response.data.data ?? {};
};

export const blockContact = async (instanceToken: string, number: string): Promise<void> => {
  await apiClient.post('/user/block', { number }, asInstance(instanceToken));
};

export const unblockContact = async (instanceToken: string, number: string): Promise<void> => {
  await apiClient.post('/user/unblock', { number }, asInstance(instanceToken));
};

/** Sends an approved template; marketingMessages uses Meta's Marketing Messages API. */
export const sendCloudTemplate = async (
  instanceToken: string,
  payload: {
    number: string;
    name: string;
    language: string;
    components?: unknown;
    marketingMessages?: boolean;
  }
): Promise<void> => {
  await apiClient.post('/send/template', payload, asInstance(instanceToken));
};
