import apiClient from './client';

export type RBACRole = 'admin' | 'operator' | 'viewer';

export interface RBACUser {
  id: string;
  name: string;
  email: string;
  role: RBACRole;
  createdAt: string;
  updatedAt?: string;
}

export interface RBACToken {
  id: string;
  userId: string;
  userName?: string;
  userRole?: string;
  name: string;
  tokenPrefix: string;
  instanceIds: string[];
  expiresAt?: string;
  lastUsedAt?: string;
  revokedAt?: string;
  createdAt: string;
  active: boolean;
}

export interface RBACTokenCreated {
  token: string;
  tokenInfo: RBACToken;
}

/** GET /rbac/users */
export const listUsers = async (): Promise<RBACUser[]> => {
  const res = await apiClient.get<{ data: RBACUser[] }>('/rbac/users');
  return res.data.data ?? [];
};

/** POST /rbac/users */
export const createUser = async (payload: {
  name: string;
  email: string;
  role: RBACRole;
}): Promise<RBACUser> => {
  const res = await apiClient.post<{ data: RBACUser }>('/rbac/users', payload);
  return res.data.data;
};

/** PUT /rbac/users/:id */
export const updateUser = async (
  id: string,
  payload: { name?: string; role?: RBACRole }
): Promise<RBACUser> => {
  const res = await apiClient.put<{ data: RBACUser }>(`/rbac/users/${id}`, payload);
  return res.data.data;
};

/** DELETE /rbac/users/:id */
export const deleteUser = async (id: string): Promise<void> => {
  await apiClient.delete(`/rbac/users/${id}`);
};

/** GET /rbac/tokens */
export const listTokens = async (): Promise<RBACToken[]> => {
  const res = await apiClient.get<{ data: RBACToken[] }>('/rbac/tokens');
  return res.data.data ?? [];
};

/** POST /rbac/tokens — the plaintext token is returned only in this response */
export const createToken = async (payload: {
  userId: string;
  name: string;
  instanceIds?: string[];
  expiresAt?: string;
}): Promise<RBACTokenCreated> => {
  const res = await apiClient.post<{ data: RBACTokenCreated }>('/rbac/tokens', payload);
  return res.data.data;
};

/** DELETE /rbac/tokens/:id (revoke) */
export const revokeToken = async (id: string): Promise<void> => {
  await apiClient.delete(`/rbac/tokens/${id}`);
};

/** POST /rbac/login — public e-mail/password login returning a 24h RBAC token */
export const login = async (
  apiUrl: string,
  email: string,
  password: string
): Promise<RBACTokenCreated> => {
  const cleanUrl = apiUrl.replace(/\/$/, '');
  const res = await apiClient.post<{ data: RBACTokenCreated }>(
    '/rbac/login',
    { email, password },
    { baseURL: cleanUrl, headers: { apikey: '' } }
  );
  return res.data.data;
};
