import * as React from 'react'
import { Bot, Check, Copy, Download, KeyRound, Loader2, RefreshCw, ShieldCheck, ShieldOff, Smartphone } from 'lucide-react'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { useToast } from '@/components/ui/toast'
import { useAuth } from '@/context/AuthContext'
import { useI18n } from '@/i18n'
import { api } from '@/lib/api'
import { errorMessage } from '@/lib/errors'
import { copyToClipboard } from '@/lib/password'
import type { MFASetupResponse } from '@/types'

type View = 'overview' | 'setup' | 'recovery'

interface SecurityDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function SecurityDialog({ open, onOpenChange }: SecurityDialogProps) {
  const { user, refresh } = useAuth()
  const { toast } = useToast()
  const { t } = useI18n()

  const [view, setView] = React.useState<View>('overview')
  const [setup, setSetup] = React.useState<MFASetupResponse | null>(null)
  const [codes, setCodes] = React.useState<string[]>([])
  const [code, setCode] = React.useState('')
  const [password, setPassword] = React.useState('')
  const [busy, setBusy] = React.useState(false)
  const [error, setError] = React.useState<string | null>(null)
  const [apiToken, setApiToken] = React.useState<{ token: string; expires_at: string } | null>(null)

  const enabled = Boolean(user?.totp_enabled)

  React.useEffect(() => {
    if (!open) return
    setView('overview')
    setSetup(null)
    setCodes([])
    setCode('')
    setPassword('')
    setError(null)
    setApiToken(null)
  }, [open])

  const run = async (fn: () => Promise<void>) => {
    setBusy(true)
    setError(null)
    try {
      await fn()
    } catch (err) {
      setError(errorMessage(err, t, 'item.operationFailed'))
    } finally {
      setBusy(false)
    }
  }

  const startSetup = () =>
    run(async () => {
      const res = await api.mfaSetup()
      setSetup(res)
      setCode('')
      setView('setup')
    })

  const confirmEnable = () =>
    run(async () => {
      const res = await api.mfaEnable(code.trim())
      setCodes(res.recovery_codes)
      setView('recovery')
      await refresh()
      toast({ title: t('security.enabled'), variant: 'success' })
    })

  const regenerate = () =>
    run(async () => {
      const res = await api.mfaRegenerate(code.trim())
      setCodes(res.recovery_codes)
      setView('recovery')
      toast({ title: t('security.regenDone'), variant: 'success' })
    })

  const disable = () =>
    run(async () => {
      await api.mfaDisable(password)
      setPassword('')
      await refresh()
      toast({ title: t('security.disabled'), variant: 'success' })
    })

  const createToken = () =>
    run(async () => {
      const res = await api.createApiToken()
      setApiToken(res)
      toast({ title: t('security.tokenCopied'), variant: 'success' })
    })

  const mcpConfig = apiToken
    ? JSON.stringify(
        {
          mcpServers: {
            passbookii: {
              url: `${window.location.origin}/api/mcp`,
              headers: { Authorization: `Bearer ${apiToken.token}` },
              exposure: 'deferred',
            },
          },
        },
        null,
        2,
      )
    : ''

  const copyCodes = async () => {
    const ok = await copyToClipboard(codes.join('\n'))
    toast({ title: ok ? t('item.copied', { label: t('common.copy') }) : t('item.copyFailed'), variant: ok ? 'success' : 'destructive' })
  }

  const downloadCodes = () => {
    const blob = new Blob([`Passbookii\n\n${codes.join('\n')}\n`], { type: 'text/plain' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = 'passbookii-recovery-codes.txt'
    a.click()
    URL.revokeObjectURL(url)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto">
        {view === 'recovery' ? (
          <>
            <DialogHeader>
              <DialogTitle className="flex items-center gap-2">
                <KeyRound className="h-5 w-5 text-primary" /> {t('auth.recoveryTitle')}
              </DialogTitle>
              <DialogDescription>{t('security.recoveryBody')}</DialogDescription>
            </DialogHeader>
            <div className="grid grid-cols-2 gap-2 rounded-lg border bg-muted/40 p-4 font-mono text-sm">
              {codes.map((c) => (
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
              <Button className="flex-1" onClick={() => setView('overview')}>
                <Check className="h-4 w-4" /> {t('auth.savedThem')}
              </Button>
            </div>
          </>
        ) : view === 'setup' ? (
          <>
            <DialogHeader>
              <DialogTitle className="flex items-center gap-2">
                <Smartphone className="h-5 w-5 text-primary" /> {t('security.setupAuthenticator')}
              </DialogTitle>
              <DialogDescription>{t('security.setupHint')}</DialogDescription>
            </DialogHeader>

            {setup ? (
              <div className="space-y-4">
                <div className="flex justify-center">
                  <img src={setup.qr_code} alt="TOTP QR code" className="h-48 w-48 rounded-lg border bg-white p-2" />
                </div>
                <div className="space-y-1">
                  <Label className="text-xs text-muted-foreground">{t('auth.manualKeyHint')}</Label>
                  <div className="flex items-center gap-2">
                    <code className="flex-1 break-all rounded-md border bg-muted/40 px-3 py-2 font-mono text-xs">
                      {setup.secret}
                    </code>
                    <Button
                      variant="outline"
                      size="icon"
                      className="h-9 w-9 shrink-0"
                      onClick={async () => {
                        const ok = await copyToClipboard(setup.secret)
                        toast({ title: ok ? t('security.keyCopied') : t('item.copyFailed'), variant: ok ? 'success' : 'destructive' })
                      }}
                    >
                      <Copy className="h-4 w-4" />
                    </Button>
                  </div>
                </div>
                <div className="space-y-2">
                  <Label htmlFor="mfa-code">{t('auth.code')}</Label>
                  <Input
                    id="mfa-code"
                    value={code}
                    onChange={(e) => setCode(e.target.value)}
                    placeholder="000000"
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    className="text-center font-mono text-lg tracking-[0.4em]"
                  />
                </div>
                {error ? <p className="text-sm text-destructive">{error}</p> : null}
                <div className="flex gap-2">
                  <Button variant="outline" className="flex-1" onClick={() => setView('overview')}>
                    {t('common.cancel')}
                  </Button>
                  <Button className="flex-1" onClick={confirmEnable} disabled={busy || code.trim().length === 0}>
                    {busy ? <Loader2 className="h-4 w-4 animate-spin" /> : <ShieldCheck className="h-4 w-4" />}
                    {t('common.enable')}
                  </Button>
                </div>
              </div>
            ) : (
              <div className="flex justify-center py-8">
                <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
              </div>
            )}
          </>
        ) : (
          <>
            <DialogHeader>
              <DialogTitle className="flex items-center gap-2">
                <ShieldCheck className="h-5 w-5 text-primary" /> {t('vault.security')}
              </DialogTitle>
              <DialogDescription>{t('security.protectBody')}</DialogDescription>
            </DialogHeader>

            <div className="flex items-center justify-between rounded-lg border p-4">
              <div className="flex items-center gap-3">
                <Smartphone className="h-5 w-5 text-muted-foreground" />
                <div>
                  <p className="text-sm font-medium">{t('security.twoFactor')}</p>
                  <p className="text-xs text-muted-foreground">
                    {enabled ? t('security.enabledHint') : t('security.notEnabled')}
                  </p>
                </div>
              </div>
              <Badge variant={enabled ? 'default' : 'muted'}>{enabled ? t('common.on') : t('common.off')}</Badge>
            </div>

            {error ? <p className="text-sm text-destructive">{error}</p> : null}

            {enabled ? (
              <div className="space-y-4">
                <div className="space-y-2">
                  <Label htmlFor="regen-code">{t('security.regenLabel')}</Label>
                  <div className="flex gap-2">
                    <Input
                      id="regen-code"
                      value={code}
                      onChange={(e) => setCode(e.target.value)}
                      placeholder="000000"
                      className="font-mono"
                    />
                    <Button variant="outline" onClick={regenerate} disabled={busy || code.trim().length === 0}>
                      {busy ? <Loader2 className="h-4 w-4 animate-spin" /> : <RefreshCw className="h-4 w-4" />}
                      {t('item.regenerate')}
                    </Button>
                  </div>
                </div>

                <div className="space-y-2 border-t pt-4">
                  <Label htmlFor="disable-password">{t('security.disableLabel')}</Label>
                  <div className="flex gap-2">
                    <Input
                      id="disable-password"
                      type="password"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      placeholder={t('security.accountPassword')}
                      autoComplete="current-password"
                    />
                    <Button variant="destructive" onClick={disable} disabled={busy || password.length === 0}>
                      {busy ? <Loader2 className="h-4 w-4 animate-spin" /> : <ShieldOff className="h-4 w-4" />}
                      {t('common.disable')}
                    </Button>
                  </div>
                </div>
              </div>
            ) : (
              <Button className="w-full" onClick={startSetup} disabled={busy}>
                {busy ? <Loader2 className="h-4 w-4 animate-spin" /> : <ShieldCheck className="h-4 w-4" />}
                {t('security.enableTwoFactor')}
              </Button>
            )}

            <div className="space-y-3 border-t pt-4">
              <div className="flex items-center gap-3">
                <Bot className="h-5 w-5 text-muted-foreground" />
                <div>
                  <p className="text-sm font-medium">{t('security.mcp')}</p>
                  <p className="text-xs text-muted-foreground">{t('security.mcpHint')}</p>
                </div>
              </div>

              {apiToken ? (
                <div className="space-y-2">
                  <div className="flex items-center gap-2">
                    <code className="min-w-0 flex-1 truncate rounded-md border bg-muted/40 px-3 py-2 font-mono text-xs">
                      {apiToken.token}
                    </code>
                    <Button
                      variant="outline"
                      size="icon"
                      className="h-9 w-9 shrink-0"
                      onClick={async () => {
                        const ok = await copyToClipboard(apiToken.token)
                        toast({ title: ok ? t('security.tokenCopied') : t('item.copyFailed'), variant: ok ? 'success' : 'destructive' })
                      }}
                    >
                      <Copy className="h-4 w-4" />
                    </Button>
                  </div>
                  <p className="text-xs text-muted-foreground">
                    {t('security.validUntil', { date: new Date(apiToken.expires_at).toLocaleString() })}
                  </p>
                  <div className="space-y-1">
                    <Label className="text-xs text-muted-foreground">{t('security.addToConfig')}</Label>
                    <pre className="overflow-x-auto rounded-md border bg-muted/40 p-3 text-xs">{mcpConfig}</pre>
                    <Button
                      variant="outline"
                      size="sm"
                      className="w-full"
                      onClick={async () => {
                        const ok = await copyToClipboard(mcpConfig)
                        toast({ title: ok ? t('security.configCopied') : t('item.copyFailed'), variant: ok ? 'success' : 'destructive' })
                      }}
                    >
                      <Copy className="h-4 w-4" /> {t('security.copyMcpConfig')}
                    </Button>
                  </div>
                </div>
              ) : (
                <Button variant="outline" className="w-full" onClick={createToken} disabled={busy}>
                  {busy ? <Loader2 className="h-4 w-4 animate-spin" /> : <KeyRound className="h-4 w-4" />}
                  {t('security.generateToken')}
                </Button>
              )}
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
