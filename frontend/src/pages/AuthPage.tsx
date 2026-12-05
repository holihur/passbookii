import * as React from 'react'
import {
  ArrowLeft,
  Check,
  Copy,
  Download,
  KeyRound,
  Loader2,
  Lock,
  Mail,
  ShieldCheck,
  Smartphone,
  User,
} from 'lucide-react'

import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { useAuth } from '@/context/AuthContext'
import { useI18n } from '@/i18n'
import { api } from '@/lib/api'
import { errorMessage } from '@/lib/errors'
import { copyToClipboard } from '@/lib/password'
import type { MFASetupResponse, User as UserModel } from '@/types'

type Mode = 'login' | 'register'
type Step = 'credentials' | 'mfa' | 'enroll' | 'recovery'

export function AuthPage() {
  const { login, register, completeMfa, completeEnrollment, commitSession } = useAuth()
  const { t } = useI18n()

  const [mode, setMode] = React.useState<Mode>('login')
  const [step, setStep] = React.useState<Step>('credentials')

  const [email, setEmail] = React.useState('')
  const [name, setName] = React.useState('')
  const [password, setPassword] = React.useState('')
  const [code, setCode] = React.useState('')

  const [mfaToken, setMfaToken] = React.useState<string | null>(null)
  const [enrollToken, setEnrollToken] = React.useState<string | null>(null)
  const [enrollData, setEnrollData] = React.useState<MFASetupResponse | null>(null)
  const [recoveryCodes, setRecoveryCodes] = React.useState<string[]>([])
  const [pendingSession, setPendingSession] = React.useState<{ token: string; user: UserModel } | null>(null)

  const [loading, setLoading] = React.useState(false)
  const [error, setError] = React.useState<string | null>(null)

  const startEnrollment = async (token: string) => {
    setEnrollToken(token)
    setStep('enroll')
    try {
      setEnrollData(await api.mfaEnrollSetup(token))
    } catch (err) {
      setError(errorMessage(err, t, 'auth.enrollStartFailed'))
    }
  }

  const submitCredentials = async (e: React.FormEvent) => {
    e.preventDefault()
    setLoading(true)
    setError(null)
    try {
      const res = mode === 'login' ? await login(email, password) : await register(email, password, name)
      if (res.status === 'mfa') {
        setMfaToken(res.mfaToken)
        setCode('')
        setStep('mfa')
      } else if (res.status === 'enroll') {
        await startEnrollment(res.enrollToken)
      }
      // status 'ok' → AuthContext sets the user and App switches to the vault.
    } catch (err) {
      setError(errorMessage(err, t, 'auth.genericError'))
    } finally {
      setLoading(false)
    }
  }

  const submitMfa = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!mfaToken) return
    setLoading(true)
    setError(null)
    try {
      await completeMfa(mfaToken, code.trim())
    } catch (err) {
      setError(errorMessage(err, t, 'auth.verifyFailed'))
    } finally {
      setLoading(false)
    }
  }

  const submitEnroll = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!enrollToken) return
    setLoading(true)
    setError(null)
    try {
      const res = await completeEnrollment(enrollToken, code.trim())
      setRecoveryCodes(res.recoveryCodes)
      setPendingSession({ token: res.token, user: res.user })
      setStep('recovery')
    } catch (err) {
      setError(errorMessage(err, t, 'auth.verifyFailed'))
    } finally {
      setLoading(false)
    }
  }

  const finish = () => {
    if (pendingSession) commitSession(pendingSession.token, pendingSession.user)
  }

  const copyCodes = async () => {
    await copyToClipboard(recoveryCodes.join('\n'))
  }

  const downloadCodes = () => {
    const blob = new Blob([`Passbookii\n\n${recoveryCodes.join('\n')}\n`], { type: 'text/plain' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = 'passbookii-recovery-codes.txt'
    a.click()
    URL.revokeObjectURL(url)
  }

  const backToCredentials = () => {
    setStep('credentials')
    setMfaToken(null)
    setEnrollToken(null)
    setEnrollData(null)
    setPendingSession(null)
    setCode('')
    setError(null)
  }

  return (
    <div className="relative flex min-h-full items-center justify-center overflow-hidden bg-background p-4">
      <div className="pointer-events-none absolute -left-40 -top-40 h-96 w-96 rounded-full bg-primary/20 blur-3xl" />
      <div className="pointer-events-none absolute -bottom-40 -right-40 h-96 w-96 rounded-full bg-primary/10 blur-3xl" />

      <div className="relative z-10 w-full max-w-md">
        <div className="mb-6 flex flex-col items-center gap-2 text-center">
          <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-primary text-primary-foreground shadow-lg">
            <KeyRound className="h-6 w-6" />
          </div>
          <h1 className="text-2xl font-bold tracking-tight">Passbookii</h1>
          <p className="text-sm text-muted-foreground">{t('auth.tagline')}</p>
        </div>

        <Card className="border-border/60 shadow-xl">
          {step === 'mfa' ? (
            <>
              <CardHeader>
                <CardTitle className="flex items-center gap-2">
                  <Smartphone className="h-5 w-5 text-primary" /> {t('auth.twoFactor')}
                </CardTitle>
                <CardDescription>{t('auth.codePrompt')}</CardDescription>
              </CardHeader>
              <CardContent>
                <form onSubmit={submitMfa} className="space-y-4">
                  <Input
                    value={code}
                    onChange={(e) => setCode(e.target.value)}
                    placeholder="000000"
                    autoComplete="one-time-code"
                    autoFocus
                    className="text-center font-mono text-lg tracking-[0.4em]"
                  />
                  {error ? <p className="text-sm text-destructive">{error}</p> : null}
                  <Button type="submit" className="w-full" disabled={loading || code.trim().length === 0}>
                    {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <ShieldCheck className="h-4 w-4" />}
                    {t('auth.verifyAndSignIn')}
                  </Button>
                  <BackLink label={t('common.back')} onClick={backToCredentials} />
                </form>
              </CardContent>
            </>
          ) : step === 'enroll' ? (
            <>
              <CardHeader>
                <CardTitle className="flex items-center gap-2">
                  <Smartphone className="h-5 w-5 text-primary" /> {t('auth.enrollTitle')}
                </CardTitle>
                <CardDescription>{t('auth.enrollBody')}</CardDescription>
              </CardHeader>
              <CardContent>
                {enrollData ? (
                  <form onSubmit={submitEnroll} className="space-y-4">
                    <div className="flex justify-center">
                      <img src={enrollData.qr_code} alt="TOTP QR code" className="h-44 w-44 rounded-lg border bg-white p-2" />
                    </div>
                    <div className="space-y-1">
                      <Label className="text-xs text-muted-foreground">{t('auth.manualKeyHint')}</Label>
                      <div className="flex items-center gap-2">
                        <code className="flex-1 break-all rounded-md border bg-muted/40 px-3 py-2 font-mono text-xs">
                          {enrollData.secret}
                        </code>
                        <Button type="button" variant="outline" size="icon" className="h-9 w-9 shrink-0" onClick={() => copyToClipboard(enrollData.secret)}>
                          <Copy className="h-4 w-4" />
                        </Button>
                      </div>
                    </div>
                    <div className="space-y-2">
                      <Label htmlFor="enroll-code">{t('auth.code')}</Label>
                      <Input
                        id="enroll-code"
                        value={code}
                        onChange={(e) => setCode(e.target.value)}
                        placeholder="000000"
                        inputMode="numeric"
                        autoComplete="one-time-code"
                        autoFocus
                        className="text-center font-mono text-lg tracking-[0.4em]"
                      />
                    </div>
                    {error ? <p className="text-sm text-destructive">{error}</p> : null}
                    <Button type="submit" className="w-full" disabled={loading || code.trim().length === 0}>
                      {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <ShieldCheck className="h-4 w-4" />}
                      {t('auth.enableAndContinue')}
                    </Button>
                    <BackLink label={t('common.back')} onClick={backToCredentials} />
                  </form>
                ) : (
                  <div className="flex justify-center py-8">
                    <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
                  </div>
                )}
              </CardContent>
            </>
          ) : step === 'recovery' ? (
            <>
              <CardHeader>
                <CardTitle className="flex items-center gap-2">
                  <KeyRound className="h-5 w-5 text-primary" /> {t('auth.recoveryTitle')}
                </CardTitle>
                <CardDescription>{t('auth.recoveryBody')}</CardDescription>
              </CardHeader>
              <CardContent className="space-y-4">
                <div className="grid grid-cols-2 gap-2 rounded-lg border bg-muted/40 p-4 font-mono text-sm">
                  {recoveryCodes.map((c) => (
                    <span key={c} className="select-all">
                      {c}
                    </span>
                  ))}
                </div>
                <div className="flex flex-col gap-2 sm:flex-row">
                  <Button variant="outline" className="flex-1" onClick={copyCodes}>
                    <Copy className="h-4 w-4" /> {t('common.copy')}
                  </Button>
                  <Button variant="outline" className="flex-1" onClick={downloadCodes}>
                    <Download className="h-4 w-4" /> {t('common.download')}
                  </Button>
                  <Button className="flex-1" onClick={finish}>
                    <Check className="h-4 w-4" /> {t('auth.savedThem')}
                  </Button>
                </div>
              </CardContent>
            </>
          ) : (
            <>
              <CardHeader>
                <CardTitle>{mode === 'login' ? t('auth.signIn') : t('auth.signUp')}</CardTitle>
                <CardDescription>
                  {mode === 'login' ? t('auth.signInSubtitle') : t('auth.signUpSubtitle')}
                </CardDescription>
              </CardHeader>
              <CardContent>
                <form onSubmit={submitCredentials} className="space-y-4">
                  {mode === 'register' ? (
                    <div className="space-y-2">
                      <Label htmlFor="name">{t('auth.nameOptional')}</Label>
                      <div className="relative">
                        <User className="absolute start-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                        <Input id="name" value={name} onChange={(e) => setName(e.target.value)} placeholder={t('auth.namePlaceholder')} className="ps-9" />
                      </div>
                    </div>
                  ) : null}

                  <div className="space-y-2">
                    <Label htmlFor="email">{t('auth.email')}</Label>
                    <div className="relative">
                      <Mail className="absolute start-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                      <Input
                        id="email"
                        type="email"
                        required
                        value={email}
                        onChange={(e) => setEmail(e.target.value)}
                        placeholder="you@example.com"
                        className="ps-9"
                        autoComplete="email"
                      />
                    </div>
                  </div>

                  <div className="space-y-2">
                    <Label htmlFor="password">{t('auth.masterPassword')}</Label>
                    <div className="relative">
                      <Lock className="absolute start-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                      <Input
                        id="password"
                        type="password"
                        required
                        minLength={8}
                        value={password}
                        onChange={(e) => setPassword(e.target.value)}
                        placeholder={t('auth.passwordHint')}
                        className="ps-9"
                        autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
                      />
                    </div>
                  </div>

                  {error ? <p className="text-sm text-destructive">{error}</p> : null}

                  <Button type="submit" className="w-full" disabled={loading}>
                    {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <ShieldCheck className="h-4 w-4" />}
                    {mode === 'login' ? t('auth.signIn') : t('auth.signUp')}
                  </Button>
                </form>

                <p className="mt-4 text-center text-sm text-muted-foreground">
                  {mode === 'login' ? t('auth.noAccount') : t('auth.haveAccount')}{' '}
                  <button
                    type="button"
                    className="font-medium text-primary hover:underline"
                    onClick={() => {
                      setMode(mode === 'login' ? 'register' : 'login')
                      setError(null)
                    }}
                  >
                    {mode === 'login' ? t('auth.signUp') : t('auth.signIn')}
                  </button>
                </p>
              </CardContent>
            </>
          )}
        </Card>

        <p className="mt-4 flex items-center justify-center gap-1.5 text-center text-xs text-muted-foreground">
          <ShieldCheck className="h-3.5 w-3.5" />
          {t('auth.footerNote')}
        </p>
      </div>
    </div>
  )
}

function BackLink({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="flex w-full items-center justify-center gap-1 text-sm text-muted-foreground hover:text-foreground"
    >
      <ArrowLeft className="h-3.5 w-3.5 rtl:rotate-180" /> {label}
    </button>
  )
}
