import axios, { AxiosInstance, AxiosError, InternalAxiosRequestConfig } from 'axios';
import { translate } from '@/i18n/translate';
import useConnectionStore from '@/store/connectionStore';
import { AUTH_STORAGE_KEY, clearStoredCredentials } from '@/utils/authStorage';

/**
 * API Client configuration
 *
 * This client is configured to work with WaMux API
 * It automatically adds the apikey header and handles authentication
 */

// Create axios instance
const apiClient: AxiosInstance = axios.create({
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

/**
 * Error type every rejection from this client takes. A real Error so call
 * sites testing `error instanceof Error` see the server message, carrying
 * the HTTP status for callers that branch on it (login).
 */
export class ApiError extends Error {
  status?: number;
  code?: string;
  originalError?: unknown;

  constructor(
    message: string,
    options?: { status?: number; code?: string; originalError?: unknown }
  ) {
    super(message);
    this.name = 'ApiError';
    this.status = options?.status;
    this.code = options?.code;
    this.originalError = options?.originalError;
  }
}

// Request interceptor - Add baseURL and admin apikey when needed
apiClient.interceptors.request.use(
  (config: InternalAxiosRequestConfig) => {
    // Get auth data from localStorage (Zustand persist format)
    const authData = localStorage.getItem(AUTH_STORAGE_KEY);

    if (authData) {
      try {
        const parsed = JSON.parse(authData);
        // Zustand persist wraps data in { state: { ... } }
        const { apiUrl, apiKey } = parsed.state || parsed;

        // Only set baseURL if not explicitly provided in the request config
        if (apiUrl && !config.baseURL) {
          config.baseURL = apiUrl;
        }

        // Only add admin apikey if NO apikey header was set
        // Instance-specific operations will set their own instance token
        if (apiKey && !config.headers.has('apikey')) {
          config.headers.set('apikey', apiKey);
        }
      } catch {
        // No stored credentials to apply; the request proceeds without them.
      }
    }

    // Public endpoints (e.g. GET / on the landing page) run before login, when
    // there is no stored apiUrl. Same-origin works because the SPA is served by
    // the API itself.
    if (!config.baseURL) {
      config.baseURL = window.location.origin;
    }

    return config;
  },
  (error: AxiosError) => {
    return Promise.reject(error);
  }
);

// Response interceptor - Handle errors and authentication
apiClient.interceptors.response.use(
  (response) => {
    useConnectionStore.getState().setReconnecting(false);
    return response;
  },
  (error: AxiosError) => {
    // Handle network errors
    if (!error.response) {
      useConnectionStore.getState().setReconnecting(true);
      return Promise.reject(
        new ApiError(translate('common.connectionError'), { originalError: error }),
      );
    }

    const status = error.response.status;
    const errorData = error.response.data as
      | { error?: string; message?: string; code?: string }
      | undefined;
    const errorMessage = errorData
      ? errorData.error || errorData.message || translate('common.unknownError')
      : error.message;

    // Handle 401 Unauthorized - clear credentials and go to login
    if (status === 401) {
      clearStoredCredentials();
      window.location.href = '/manager/login';
    }


    return Promise.reject(
      new ApiError(errorMessage, { status, code: errorData?.code, originalError: error })
    );
  }
);

/** Per-instance apikey header config for instance-scoped endpoints. */
export const asInstance = (instanceToken: string) => ({ headers: { apikey: instanceToken } });

export default apiClient;
