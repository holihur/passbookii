import * as React from 'react'
import { Eye, EyeOff, Loader2, Plus, RefreshCw, Sparkles, Star, Trash2 } from 'lucide-react'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select } from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { useToast } from '@/components/ui/toast'
import { useI18n } from '@/i18n'
import { api } from '@/lib/api'
import { CATEGORIES } from '@/lib/constants'
import { errorMessage } from '@/lib/errors'
import { generatePassword, passwordStrength } from '@/lib/password'
import { parseTotp } from '@/lib/totp'
import { cn } from '@/lib/utils'
import type { ItemPayload, VaultItem } from '@/types'

interface ItemDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  item: VaultItem | null
  onSaved: () => void
}

interface ExtraField {
  key: string
  value: string
}

interface FormState {
  title: string
  username: string
  password: string
  totp: string
  url: string
  category: string
  notes: string
  favorite: boolean
  extra: ExtraField[]
}

const EMPTY: FormState = {
  title: '',
  username: '',
  password: '',
  totp: '',
  url: '',
  category: 'uncategorized',
  notes: '',
  favorite: false,
  extra: [],
}

export function ItemDialog({ open, onOpenChange, item, onSaved }: ItemDialogProps) {
  const { toast } = useToast()
  const { t } = useI18n()
  const [form, setForm] = React.useState<FormState>(EMPTY)
  const [showPassword, setShowPassword] = React.useState(false)
  const [showGen, setShowGen] = React.useState(false)
  const [saving, setSaving] = React.useState(false)
  const [error, setError] = React.useState<string | null>(null)
  const [gen, setGen] = React.useState({ length: 20, lower: true, upper: true, digits: true, symbols: true })

  const isEdit = Boolean(item)

  React.useEffect(() => {
    if (!open) return
    setError(null)
    setShowPassword(false)
    setShowGen(false)
    setForm(
      item
        ? {
            title: item.title,
            username: item.username,
            password: item.password,
            totp: item.totp ?? '',
            url: item.url,
            category: item.category || 'uncategorized',
            notes: item.notes,
            favorite: item.favorite,
            extra: Object.entries(item.extra ?? {}).map(([key, value]) => ({ key, value })),
          }
        : EMPTY,
    )
  }, [open, item])

  const update = <K extends keyof FormState>(key: K, value: FormState[K]) =>
    setForm((prev) => ({ ...prev, [key]: value }))

  const strength = passwordStrength(form.password)

  const handleGenerate = () => {
    const pw = generatePassword(gen)
    update('password', pw)
    setShowPassword(true)
  }

  const addExtra = () => update('extra', [...form.extra, { key: '', value: '' }])
  const setExtra = (i: number, patch: Partial<ExtraField>) =>
    update(
      'extra',
      form.extra.map((f, idx) => (idx === i ? { ...f, ...patch } : f)),
    )
  const removeExtra = (i: number) => update('extra', form.extra.filter((_, idx) => idx !== i))

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!form.title.trim()) {
      setError(t('item.nameRequired'))
      return
    }
    setSaving(true)
    setError(null)
    try {
      const payload: ItemPayload = {
        title: form.title.trim(),
        username: form.username,
        password: form.password,
        totp: form.totp,
        url: form.url,
        notes: form.notes,
        category: form.category,
        favorite: form.favorite,
        extra: Object.fromEntries(
          form.extra.filter((f) => f.key.trim()).map((f) => [f.key.trim(), f.value]),
        ),
      }
      if (item) await api.updateItem(item.id, payload)
      else await api.createItem(payload)
      toast({ title: isEdit ? t('item.updated') : t('item.saved'), variant: 'success' })
      onSaved()
      onOpenChange(false)
    } catch (err) {
      setError(errorMessage(err, t, 'item.saveFailed'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{isEdit ? t('item.editTitle') : t('item.createTitle')}</DialogTitle>
          <DialogDescription>{t('item.encryptedNote')}</DialogDescription>
        </DialogHeader>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="title">{t('item.name')}</Label>
            <Input
              id="title"
              value={form.title}
              onChange={(e) => update('title', e.target.value)}
              placeholder={t('item.namePlaceholder')}
              autoFocus
            />
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="username">{t('item.usernameEmail')}</Label>
              <Input
                id="username"
                value={form.username}
                onChange={(e) => update('username', e.target.value)}
                placeholder="you@example.com"
                autoComplete="off"
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="category">{t('vault.categories')}</Label>
              <Select id="category" value={form.category} onChange={(e) => update('category', e.target.value)}>
                {CATEGORIES.map((c) => (
                  <option key={c.id} value={c.id}>
                    {t(c.label)}
                  </option>
                ))}
              </Select>
            </div>
          </div>

          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <Label htmlFor="password">{t('item.password')}</Label>
              <button
                type="button"
                onClick={() => setShowGen((v) => !v)}
                className="inline-flex items-center gap-1 text-xs text-primary hover:underline"
              >
                <Sparkles className="h-3.5 w-3.5" />
                {showGen ? t('item.hideGenerator') : t('item.genStrong')}
              </button>
            </div>
            <div className="relative">
              <Input
                id="password"
                type={showPassword ? 'text' : 'password'}
                value={form.password}
                onChange={(e) => update('password', e.target.value)}
                placeholder="••••••••"
                autoComplete="new-password"
                className="pe-20 font-mono"
              />
              <div className="absolute end-1 top-1/2 flex -translate-y-1/2 items-center">
                <Button type="button" variant="ghost" size="icon" className="h-7 w-7" onClick={handleGenerate} title={t('item.genPassword')}>
                  <RefreshCw className="h-4 w-4" />
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="h-7 w-7"
                  onClick={() => setShowPassword((v) => !v)}
                  title={showPassword ? t('common.hide') : t('common.show')}
                >
                  {showPassword ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </Button>
              </div>
            </div>

            {form.password ? (
              <div className="flex items-center gap-2">
                <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-muted">
                  <div
                    className={cn('h-full rounded-full transition-all', strength.color)}
                    style={{ width: `${((strength.score + 1) / 5) * 100}%` }}
                  />
                </div>
                <span className="w-10 text-end text-xs text-muted-foreground">{strength.label}</span>
              </div>
            ) : null}

            {showGen ? (
              <div className="space-y-3 rounded-lg border bg-muted/40 p-3">
                <div className="flex items-center gap-3">
                  <Label className="w-16 shrink-0 text-xs text-muted-foreground">{t('item.length', { n: gen.length })}</Label>
                  <input
                    type="range"
                    min={6}
                    max={64}
                    value={gen.length}
                    onChange={(e) => setGen((g) => ({ ...g, length: Number(e.target.value) }))}
                    className="h-1.5 w-full cursor-pointer appearance-none rounded-full bg-border accent-primary"
                  />
                </div>
                <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                  {(
                    [
                      ['lower', t('item.lower')],
                      ['upper', t('item.upper')],
                      ['digits', t('item.digits')],
                      ['symbols', t('item.symbols')],
                    ] as const
                  ).map(([key, label]) => (
                    <label key={key} className="flex cursor-pointer items-center gap-2 text-xs">
                      <input
                        type="checkbox"
                        checked={gen[key]}
                        onChange={(e) => setGen((g) => ({ ...g, [key]: e.target.checked }))}
                        className="h-4 w-4 rounded border-input accent-primary"
                      />
                      {label}
                    </label>
                  ))}
                </div>
                <Button type="button" size="sm" variant="secondary" className="w-full" onClick={handleGenerate}>
                  <RefreshCw className="h-4 w-4" /> {t('item.regenerate')}
                </Button>
              </div>
            ) : null}
          </div>

          <div className="space-y-2">
            <Label htmlFor="totp">{t('item.totpLabel')}</Label>
            <Input
              id="totp"
              value={form.totp}
              onChange={(e) => update('totp', e.target.value)}
              placeholder={t('item.totpPlaceholder')}
              className="font-mono text-xs"
            />
            {form.totp && !parseTotp(form.totp) ? (
              <p className="text-xs text-destructive">{t('item.totpInvalid')}</p>
            ) : (
              <p className="text-xs text-muted-foreground">{t('item.totpHint')}</p>
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="url">{t('item.url')}</Label>
            <Input id="url" value={form.url} onChange={(e) => update('url', e.target.value)} placeholder="https://github.com" />
          </div>

          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <Label>{t('item.customFields')}</Label>
              <button type="button" onClick={addExtra} className="inline-flex items-center gap-1 text-xs text-primary hover:underline">
                <Plus className="h-3.5 w-3.5" /> {t('item.addField')}
              </button>
            </div>
            {form.extra.length === 0 ? (
              <p className="text-xs text-muted-foreground">{t('item.customFieldsHint')}</p>
            ) : (
              <div className="space-y-2">
                {form.extra.map((f, i) => (
                  <div key={i} className="flex items-center gap-2">
                    <Input
                      value={f.key}
                      onChange={(e) => setExtra(i, { key: e.target.value })}
                      placeholder={t('item.fieldNamePlaceholder')}
                      className="w-1/3"
                    />
                    <Input
                      value={f.value}
                      onChange={(e) => setExtra(i, { value: e.target.value })}
                      placeholder={t('item.value')}
                      className="flex-1 font-mono text-xs"
                    />
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      className="h-9 w-9 shrink-0 text-muted-foreground"
                      onClick={() => removeExtra(i)}
                    >
                      <Trash2 className="h-4 w-4" />
                    </Button>
                  </div>
                ))}
              </div>
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="notes">{t('item.notes')}</Label>
            <Textarea id="notes" value={form.notes} onChange={(e) => update('notes', e.target.value)} placeholder={t('item.notesPlaceholder')} />
          </div>

          <label className="flex cursor-pointer items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={form.favorite}
              onChange={(e) => update('favorite', e.target.checked)}
              className="h-4 w-4 rounded border-input accent-primary"
            />
            <Star className={cn('h-4 w-4', form.favorite ? 'fill-amber-400 text-amber-400' : 'text-muted-foreground')} />
            {t('item.markFavorite')}
          </label>

          {error ? <p className="text-sm text-destructive">{error}</p> : null}

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? <Loader2 className="h-4 w-4 animate-spin" /> : null}
              {isEdit ? t('common.save') : t('common.add')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
