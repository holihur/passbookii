import type {
  AuthResponse,
  EnrollConfirmResponse,
  ItemPayload,
  LoginResponse,
  MFAEnrollmentRequiredResponse,
  MFASetupResponse,
  MFAVerifyResponse,
  User,
  VaultItem,
} from '@/types'

const TOKEN_KEY = 'passbookii.token'

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY)
}

export function setToken(token: string | null): void {
  if (token) localStorage.setItem(TOKEN_KEY, token)
  else localStorage.removeItem(TOKEN_KEY)
}

interface RequestOptions {
  method?: string
  body?: unknown
  auth?: boolean
}

export class ApiError extends Error {
  status: number
  code: string
  constructor(code: string, status: number) {
    super(code)
    this.name = 'ApiError'
    this.code = code
    this.status = status
  }
}

async function request<T>(path: string, { method = 'GET', body, auth = true }: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = {}
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (auth) {
    const token = getToken()
    if (token) headers['Authorization'] = `Bearer ${token}`
  }

  const res = await fetch(`/api${path}`, {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })

  const isJson = res.headers.get('content-type')?.includes('application/json')
  const data = isJson ? await res.json() : null

  if (!res.ok) {
    const code = (data as { error?: string } | null)?.error ?? 'internal_error'
    throw new ApiError(code, res.status)
  }
  return data as T
}

export const api = {
  register: (payload: { email: string; name?: string; password: string }) =>
    request<AuthResponse | MFAEnrollmentRequiredResponse>('/auth/register', { method: 'POST', body: payload, auth: false }),
  login: (payload: { email: string; password: string }) =>
    request<LoginResponse>('/auth/login', { method: 'POST', body: payload, auth: false }),
  me: () => request<{ user: User }>('/auth/me'),
  createApiToken: () => request<{ token: string; expires_at: string }>('/auth/token', { method: 'POST' }),

  mfaStatus: () => request<{ enabled: boolean }>('/auth/mfa/status'),
  mfaSetup: () => request<MFASetupResponse>('/auth/mfa/setup', { method: 'POST' }),
  mfaEnable: (code: string) =>
    request<{ enabled: boolean; recovery_codes: string[] }>('/auth/mfa/enable', { method: 'POST', body: { code } }),
  mfaDisable: (password: string) =>
    request<{ enabled: boolean }>('/auth/mfa/disable', { method: 'POST', body: { password } }),
  mfaRegenerate: (code: string) =>
    request<{ recovery_codes: string[] }>('/auth/mfa/recovery-codes', { method: 'POST', body: { code } }),
  mfaVerify: (mfa_token: string, code: string) =>
    request<MFAVerifyResponse>('/auth/mfa/verify', { method: 'POST', body: { mfa_token, code }, auth: false }),
  mfaEnrollSetup: (enroll_token: string) =>
    request<MFASetupResponse>('/auth/mfa/enroll/setup', { method: 'POST', body: { enroll_token }, auth: false }),
  mfaEnrollConfirm: (enroll_token: string, code: string) =>
    request<EnrollConfirmResponse>('/auth/mfa/enroll/confirm', { method: 'POST', body: { enroll_token, code }, auth: false }),

  listItems: (params: Record<string, string | boolean | undefined> = {}) => {
    const qs = new URLSearchParams(
      Object.entries(params)
        .filter(([, v]) => v !== '' && v != null)
        .map(([k, v]) => [k, String(v)]),
    ).toString()
    return request<{ items: VaultItem[] }>(`/items${qs ? `?${qs}` : ''}`)
  },
  createItem: (payload: ItemPayload) => request<{ item: VaultItem }>('/items', { method: 'POST', body: payload }),
  updateItem: (id: number, payload: ItemPayload) =>
    request<{ item: VaultItem }>(`/items/${id}`, { method: 'PUT', body: payload }),
  deleteItem: (id: number) => request<{ message: string }>(`/items/${id}`, { method: 'DELETE' }),

  exportVault: (format: 'json' | 'csv' | 'encrypted', passphrase?: string) =>
    request<{ filename: string; mime: string; count: number; content: string }>('/export', {
      method: 'POST',
      body: { format, passphrase },
    }),
  importVault: (payload: { format: string; content: string; passphrase?: string }) =>
    request<{ imported: number; total: number }>('/import', { method: 'POST', body: payload }),
}
