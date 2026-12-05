import * as React from 'react'

import { api, getToken, setToken } from '@/lib/api'
import type { User } from '@/types'

type LoginResult =
  | { status: 'ok' }
  | { status: 'mfa'; mfaToken: string }
  | { status: 'enroll'; enrollToken: string }

interface AuthContextValue {
  user: User | null
  loading: boolean
  login: (email: string, password: string) => Promise<LoginResult>
  completeMfa: (mfaToken: string, code: string) => Promise<{ usedRecoveryCode: boolean }>
  completeEnrollment: (
    enrollToken: string,
    code: string,
  ) => Promise<{ recoveryCodes: string[]; token: string; user: User }>
  commitSession: (token: string, user: User) => void
  register: (email: string, password: string, name?: string) => Promise<LoginResult>
  logout: () => void
  refresh: () => Promise<void>
}

const AuthContext = React.createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [user, setUser] = React.useState<User | null>(null)
  const [loading, setLoading] = React.useState(true)

  React.useEffect(() => {
    let active = true
    async function bootstrap() {
      if (!getToken()) {
        setLoading(false)
        return
      }
      try {
        const { user } = await api.me()
        if (active) setUser(user)
      } catch {
        setToken(null)
      } finally {
        if (active) setLoading(false)
      }
    }
    bootstrap()
    return () => {
      active = false
    }
  }, [])

  const login = React.useCallback(async (email: string, password: string): Promise<LoginResult> => {
    const res = await api.login({ email, password })
    if ('mfa_required' in res) {
      return { status: 'mfa', mfaToken: res.mfa_token }
    }
    if ('mfa_enrollment_required' in res) {
      return { status: 'enroll', enrollToken: res.enroll_token }
    }
    setToken(res.token)
    setUser(res.user)
    return { status: 'ok' }
  }, [])

  const completeMfa = React.useCallback(async (mfaToken: string, code: string) => {
    const res = await api.mfaVerify(mfaToken, code)
    setToken(res.token)
    setUser(res.user)
    return { usedRecoveryCode: res.used_recovery_code }
  }, [])

  // Enrolment deliberately does not log in yet: the caller must show the
  // recovery codes before commitSession is called.
  const completeEnrollment = React.useCallback(async (enrollToken: string, code: string) => {
    const res = await api.mfaEnrollConfirm(enrollToken, code)
    return { recoveryCodes: res.recovery_codes, token: res.token, user: res.user }
  }, [])

  const commitSession = React.useCallback((token: string, nextUser: User) => {
    setToken(token)
    setUser(nextUser)
  }, [])

  const register = React.useCallback(async (email: string, password: string, name?: string): Promise<LoginResult> => {
    const res = await api.register({ email, password, name })
    if ('mfa_enrollment_required' in res) {
      return { status: 'enroll', enrollToken: res.enroll_token }
    }
    setToken(res.token)
    setUser(res.user)
    return { status: 'ok' }
  }, [])

  const refresh = React.useCallback(async () => {
    const { user } = await api.me()
    setUser(user)
  }, [])

  const logout = React.useCallback(() => {
    setToken(null)
    setUser(null)
  }, [])

  const value = React.useMemo(
    () => ({ user, loading, login, completeMfa, completeEnrollment, commitSession, register, logout, refresh }),
    [user, loading, login, completeMfa, completeEnrollment, commitSession, register, logout, refresh],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthContextValue {
  const ctx = React.useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}
