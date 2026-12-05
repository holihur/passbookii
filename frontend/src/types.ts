export interface User {
  id: number
  email: string
  name: string
  totp_enabled: boolean
  created_at: string
  updated_at: string
}

export interface VaultItem {
  id: number
  user_id: number
  title: string
  username: string
  url: string
  notes: string
  category: string
  favorite: boolean
  password: string
  totp: string
  extra: Record<string, string>
  created_at: string
  updated_at: string
}

export interface ItemPayload {
  title: string
  username?: string
  password?: string
  totp?: string
  extra?: Record<string, string>
  url?: string
  notes?: string
  category?: string
  favorite?: boolean
}

export interface AuthResponse {
  token: string
  user: User
}

export interface MFARequiredResponse {
  mfa_required: true
  mfa_token: string
}

export interface MFAEnrollmentRequiredResponse {
  mfa_enrollment_required: true
  enroll_token: string
}

export type LoginResponse = AuthResponse | MFARequiredResponse | MFAEnrollmentRequiredResponse

export interface MFASetupResponse {
  secret: string
  otpauth_url: string
  qr_code: string
}

export interface MFAVerifyResponse {
  token: string
  user: User
  used_recovery_code: boolean
}

export interface EnrollConfirmResponse {
  token: string
  user: User
  recovery_codes: string[]
}
