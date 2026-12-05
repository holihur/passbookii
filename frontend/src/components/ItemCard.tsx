import * as React from 'react'
import {
  Copy,
  ExternalLink,
  Eye,
  EyeOff,
  Link2,
  Loader2,
  MoreVertical,
  Pencil,
  ShieldCheck,
  Star,
  Trash2,
} from 'lucide-react'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useToast } from '@/components/ui/toast'
import { useI18n } from '@/i18n'
import { api } from '@/lib/api'
import { categoryOf } from '@/lib/constants'
import { errorMessage } from '@/lib/errors'
import { copyToClipboard } from '@/lib/password'
import { formatTotpCode, useTotp } from '@/lib/totp'
import { safeExternalUrl } from '@/lib/url'
import { cn } from '@/lib/utils'
import type { VaultItem } from '@/types'

interface ItemCardProps {
  item: VaultItem
  onEdit: (item: VaultItem) => void
  onChanged: () => void
}

export function ItemCard({ item, onEdit, onChanged }: ItemCardProps) {
  const { toast } = useToast()
  const { t } = useI18n()
  const [revealed, setRevealed] = React.useState(false)
  const [revealedExtra, setRevealedExtra] = React.useState(false)
  const [busy, setBusy] = React.useState(false)
  const [confirmOpen, setConfirmOpen] = React.useState(false)
  const cat = categoryOf(item.category)
  const Icon = cat.icon
  const { config: totpConfig, code: totpCode, remaining, period } = useTotp(item.totp)
  const extraEntries = React.useMemo(() => Object.entries(item.extra ?? {}), [item.extra])
  const safeUrl = React.useMemo(() => safeExternalUrl(item.url), [item.url])

  const copy = async (value: string, label: string) => {
    if (!value) {
      toast({ title: t('item.nothingToCopyFor', { label }), variant: 'destructive' })
      return
    }
    const ok = await copyToClipboard(value)
    toast({ title: ok ? t('item.copied', { label }) : t('item.copyFailed'), variant: ok ? 'success' : 'destructive' })
  }

  const copyLogin = async () => {
    const extraLines = extraEntries.map(([k, v]) => `${k}: ${v}`)
    const lines = [item.url, item.username, item.password, totpCode, ...extraLines].filter(Boolean)
    const ok = lines.length > 0 && (await copyToClipboard(lines.join('\n')))
    toast({ title: ok ? t('item.loginCopied') : t('item.nothingToCopy'), variant: ok ? 'success' : 'destructive' })
  }

  const toggleFavorite = async () => {
    setBusy(true)
    try {
      await api.updateItem(item.id, {
        title: item.title,
        username: item.username,
        url: item.url,
        notes: item.notes,
        category: item.category,
        favorite: !item.favorite,
      })
      onChanged()
    } catch (err) {
      toast({ title: errorMessage(err, t, 'item.operationFailed'), variant: 'destructive' })
    } finally {
      setBusy(false)
    }
  }

  const handleDelete = async () => {
    setBusy(true)
    try {
      await api.deleteItem(item.id)
      toast({ title: t('item.deleted'), variant: 'success' })
      setConfirmOpen(false)
      onChanged()
    } catch (err) {
      toast({ title: errorMessage(err, t, 'item.deleteFailed'), variant: 'destructive' })
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="group relative flex flex-col gap-3 rounded-xl border bg-card p-4 shadow-sm transition-colors hover:border-primary/40">
      <div className="flex items-start gap-3">
        <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
          <Icon className="h-5 w-5" />
        </div>
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <h3 className="truncate font-semibold">{item.title}</h3>
            {item.favorite ? <Star className="h-3.5 w-3.5 shrink-0 fill-amber-400 text-amber-400" /> : null}
          </div>
          <p className="truncate text-sm text-muted-foreground">{item.username || t('item.noUsername')}</p>
        </div>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon" className="h-8 w-8 opacity-60 group-hover:opacity-100">
              <MoreVertical className="h-4 w-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onClick={toggleFavorite} disabled={busy}>
              <Star className={cn('h-4 w-4', item.favorite && 'fill-amber-400 text-amber-400')} />
              {item.favorite ? t('common.unfavorite') : t('common.favorite')}
            </DropdownMenuItem>
            {safeUrl ? (
              <DropdownMenuItem asChild>
                <a href={safeUrl} target="_blank" rel="noreferrer noopener">
                  <ExternalLink className="h-4 w-4 rtl:-scale-x-100" /> {t('item.openUrl')}
                </a>
              </DropdownMenuItem>
            ) : null}
            {item.url ? (
              <DropdownMenuItem onClick={() => copy(item.url, t('item.url'))}>
                <Link2 className="h-4 w-4" /> {t('item.copyUrl')}
              </DropdownMenuItem>
            ) : null}
            <DropdownMenuItem onClick={() => onEdit(item)}>
              <Pencil className="h-4 w-4" /> {t('common.edit')}
            </DropdownMenuItem>
            {item.password || totpConfig || extraEntries.length > 0 ? (
              <DropdownMenuItem onClick={copyLogin}>
                <Copy className="h-4 w-4" /> {t('item.copyLogin')}
              </DropdownMenuItem>
            ) : null}
            <DropdownMenuSeparator />
            <DropdownMenuItem className="text-destructive focus:text-destructive" onClick={() => setConfirmOpen(true)}>
              <Trash2 className="h-4 w-4" /> {t('common.delete')}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>

      <div className="flex items-center gap-2 rounded-lg bg-muted/50 px-3 py-2">
        <code className="min-w-0 flex-1 truncate font-mono text-sm">
          {item.password ? (revealed ? item.password : '•'.repeat(Math.min(item.password.length, 16))) : '——'}
        </code>
        <Button
          variant="ghost"
          size="icon"
          className="h-7 w-7"
          onClick={() => setRevealed((v) => !v)}
          title={revealed ? t('common.hide') : t('common.show')}
          disabled={!item.password}
        >
          {revealed ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
        </Button>
        <Button
          variant="ghost"
          size="icon"
          className="h-7 w-7"
          onClick={() => copy(item.password, t('item.password'))}
          title={t('common.copy')}
          disabled={!item.password}
        >
          <Copy className="h-4 w-4" />
        </Button>
      </div>

      {item.url ? (
        <div className="flex items-center gap-2 rounded-lg bg-muted/50 px-3 py-2">
          <Link2 className="h-4 w-4 shrink-0 text-muted-foreground" />
          <span className="min-w-0 flex-1 truncate text-sm text-muted-foreground" title={item.url}>
            {item.url}
          </span>
          <Button variant="ghost" size="icon" className="h-7 w-7" onClick={() => copy(item.url, t('item.url'))} title={t('item.copyUrl')}>
            <Copy className="h-4 w-4" />
          </Button>
          {safeUrl ? (
            <Button variant="ghost" size="icon" className="h-7 w-7" asChild title={t('item.openUrl')}>
              <a href={safeUrl} target="_blank" rel="noreferrer noopener">
                <ExternalLink className="h-4 w-4 rtl:-scale-x-100" />
              </a>
            </Button>
          ) : null}
        </div>
      ) : null}

      {totpConfig ? (
        <div className="space-y-1 rounded-lg bg-primary/5 px-3 py-2">
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-4 w-4 shrink-0 text-primary" />
            <code className="min-w-0 flex-1 font-mono text-sm tracking-widest">
              {totpCode ? formatTotpCode(totpCode) : '······'}
            </code>
            <span className="text-xs tabular-nums text-muted-foreground">{remaining}s</span>
            <Button
              variant="ghost"
              size="icon"
              className="h-7 w-7"
              onClick={() => copy(totpCode, t('auth.code'))}
              title={t('common.copy')}
              disabled={!totpCode}
            >
              <Copy className="h-4 w-4" />
            </Button>
          </div>
          <div className="h-1 w-full overflow-hidden rounded-full bg-primary/10">
            <div
              className="h-full rounded-full bg-primary transition-[width] duration-500 ease-linear"
              style={{ width: `${(remaining / period) * 100}%` }}
            />
          </div>
        </div>
      ) : null}

      {extraEntries.length > 0 ? (
        <div className="space-y-1">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-muted-foreground">{t('item.extraFields')}</span>
            <Button
              variant="ghost"
              size="sm"
              className="h-6 gap-1 px-2 text-xs text-muted-foreground"
              onClick={() => setRevealedExtra((v) => !v)}
            >
              {revealedExtra ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
              {revealedExtra ? t('common.hide') : t('common.show')}
            </Button>
          </div>
          {extraEntries.map(([k, v]) => (
            <div key={k} className="flex items-center gap-2 rounded-md bg-muted/40 px-2 py-1">
              <span className="w-24 shrink-0 truncate text-xs text-muted-foreground" title={k}>
                {k}
              </span>
              <code className="min-w-0 flex-1 truncate font-mono text-xs">
                {revealedExtra ? v : '•'.repeat(Math.min(v.length, 12))}
              </code>
              <Button variant="ghost" size="icon" className="h-6 w-6" onClick={() => copy(v, k)} title={t('common.copy')}>
                <Copy className="h-3.5 w-3.5" />
              </Button>
            </div>
          ))}
        </div>
      ) : null}

      <div className="flex items-center justify-between">
        <Badge variant="muted">{t(cat.label)}</Badge>
        {item.username ? (
          <Button
            variant="ghost"
            size="sm"
            className="h-7 gap-1 text-xs text-muted-foreground"
            onClick={() => copy(item.username, t('item.username'))}
          >
            <Copy className="h-3.5 w-3.5" /> {t('item.username')}
          </Button>
        ) : null}
      </div>

      {item.notes ? <p className="line-clamp-2 text-xs text-muted-foreground">{item.notes}</p> : null}

      <Dialog open={confirmOpen} onOpenChange={setConfirmOpen}>
        <DialogContent className="max-w-sm">
          <DialogHeader>
            <DialogTitle>{t('item.deleteTitle')}</DialogTitle>
            <DialogDescription>{t('item.deleteConfirm', { title: item.title })}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirmOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button variant="destructive" onClick={handleDelete} disabled={busy}>
              {busy ? <Loader2 className="h-4 w-4 animate-spin" /> : <Trash2 className="h-4 w-4" />}
              {t('common.delete')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
