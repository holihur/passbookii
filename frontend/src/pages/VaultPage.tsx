import * as React from 'react'
import {
  ArrowDownUp,
  Check,
  KeyRound,
  Languages,
  Loader2,
  LogOut,
  Monitor,
  Moon,
  Plus,
  Search,
  ShieldCheck,
  ShieldPlus,
  Star,
  Sun,
  User as UserIcon,
  Vault,
} from 'lucide-react'

import { ItemCard } from '@/components/ItemCard'
import { ItemDialog } from '@/components/ItemDialog'
import { SecurityDialog } from '@/components/SecurityDialog'
import { TransferDialog } from '@/components/TransferDialog'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { useToast } from '@/components/ui/toast'
import { useAuth } from '@/context/AuthContext'
import { LANGS, useI18n } from '@/i18n'
import { api, ApiError } from '@/lib/api'
import { CATEGORIES } from '@/lib/constants'
import { useTheme } from '@/lib/useTheme'
import { cn } from '@/lib/utils'
import type { VaultItem } from '@/types'

export function VaultPage() {
  const { user, logout } = useAuth()
  const { theme, resolved, setTheme } = useTheme()
  const { t, lang, setLang } = useI18n()
  const { toast } = useToast()

  const [items, setItems] = React.useState<VaultItem[]>([])
  const [loading, setLoading] = React.useState(true)
  const [search, setSearch] = React.useState('')
  const [category, setCategory] = React.useState('all')
  const [favoritesOnly, setFavoritesOnly] = React.useState(false)
  const [dialogOpen, setDialogOpen] = React.useState(false)
  const [editing, setEditing] = React.useState<VaultItem | null>(null)
  const [securityOpen, setSecurityOpen] = React.useState(false)
  const [transferOpen, setTransferOpen] = React.useState(false)

  const load = React.useCallback(async () => {
    try {
      const { items } = await api.listItems()
      setItems(items)
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        logout()
        return
      }
      toast({ title: t('vault.loadFailed'), description: t('vault.loadFailedDesc'), variant: 'destructive' })
    } finally {
      setLoading(false)
    }
  }, [logout, toast, t])

  React.useEffect(() => {
    load()
  }, [load])

  const counts = React.useMemo(() => {
    const map: Record<string, number> = {}
    for (const it of items) map[it.category] = (map[it.category] ?? 0) + 1
    return map
  }, [items])

  const filtered = React.useMemo(() => {
    const q = search.trim().toLowerCase()
    return items.filter((it) => {
      if (favoritesOnly && !it.favorite) return false
      if (category !== 'all' && it.category !== category) return false
      if (q) {
        const hay = `${it.title} ${it.username} ${it.url} ${it.notes}`.toLowerCase()
        if (!hay.includes(q)) return false
      }
      return true
    })
  }, [items, search, category, favoritesOnly])

  const openCreate = () => {
    setEditing(null)
    setDialogOpen(true)
  }
  const openEdit = (item: VaultItem) => {
    setEditing(item)
    setDialogOpen(true)
  }

  const navItems = [
    { id: 'all', label: t('vault.allItems'), icon: Vault, count: items.length },
    { id: 'favorites', label: t('common.favorite'), icon: Star, count: items.filter((i) => i.favorite).length },
  ]

  return (
    <div className="flex h-full flex-col bg-background">
      <header className="flex h-16 shrink-0 items-center gap-3 border-b bg-card/60 px-4 backdrop-blur md:px-6">
        <div className="flex items-center gap-2">
          <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-primary text-primary-foreground">
            <KeyRound className="h-5 w-5" />
          </div>
          <span className="hidden text-lg font-bold tracking-tight sm:block">Passbookii</span>
        </div>

        <div className="relative ms-auto w-full max-w-md">
          <Search className="absolute start-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t('vault.searchPlaceholder')}
            className="ps-9"
          />
        </div>

        <Button onClick={openCreate} className="shrink-0">
          <Plus className="h-4 w-4" />
          <span className="hidden sm:inline">{t('vault.new')}</span>
        </Button>

        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon" title={t('common.account')}>
              <UserIcon className="h-5 w-5" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-60">
            <DropdownMenuLabel className="truncate text-foreground">{user?.email}</DropdownMenuLabel>
            <DropdownMenuSeparator />

            <DropdownMenuSub>
              <DropdownMenuSubTrigger>
                {resolved === 'dark' ? <Moon className="h-4 w-4" /> : <Sun className="h-4 w-4" />}
                {t('common.theme')}
              </DropdownMenuSubTrigger>
              <DropdownMenuSubContent>
                <DropdownMenuItem onClick={() => setTheme('light')}>
                  <Sun className="h-4 w-4" />
                  <span className="flex-1">{t('common.themeLight')}</span>
                  {theme === 'light' ? <Check className="h-4 w-4" /> : null}
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => setTheme('dark')}>
                  <Moon className="h-4 w-4" />
                  <span className="flex-1">{t('common.themeDark')}</span>
                  {theme === 'dark' ? <Check className="h-4 w-4" /> : null}
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => setTheme('system')}>
                  <Monitor className="h-4 w-4" />
                  <span className="flex-1">{t('common.themeSystem')}</span>
                  {theme === 'system' ? <Check className="h-4 w-4" /> : null}
                </DropdownMenuItem>
              </DropdownMenuSubContent>
            </DropdownMenuSub>

            <DropdownMenuSub>
              <DropdownMenuSubTrigger>
                <Languages className="h-4 w-4" />
                {t('common.language')}
              </DropdownMenuSubTrigger>
              <DropdownMenuSubContent className="max-h-80 overflow-y-auto">
                {LANGS.map((l) => (
                  <DropdownMenuItem key={l.id} onClick={() => setLang(l.id)}>
                    <span className="flex-1">{l.label}</span>
                    {lang === l.id ? <Check className="h-4 w-4" /> : null}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuSubContent>
            </DropdownMenuSub>

            <DropdownMenuSeparator />
            <DropdownMenuItem onClick={() => setSecurityOpen(true)}>
              <ShieldCheck className="h-4 w-4" />
              <span className="flex-1">{t('vault.security')}</span>
              {user?.totp_enabled ? <span className="text-xs text-primary">{t('common.on')}</span> : null}
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => setTransferOpen(true)}>
              <ArrowDownUp className="h-4 w-4" /> {t('vault.transfer')}
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem onClick={logout} className="text-destructive focus:text-destructive">
              <LogOut className="h-4 w-4" /> {t('vault.signOut')}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </header>

      <div className="flex flex-1 overflow-hidden">
        <aside className="hidden w-64 shrink-0 overflow-y-auto border-r bg-card/30 p-4 md:block">
          <nav className="space-y-1">
            {navItems.map((n) => (
              <button
                key={n.id}
                onClick={() => {
                  setFavoritesOnly(n.id === 'favorites')
                  setCategory('all')
                }}
                className={cn(
                  'flex w-full items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors',
                  (n.id === 'favorites' ? favoritesOnly : !favoritesOnly && category === 'all')
                    ? 'bg-primary/10 text-primary'
                    : 'text-muted-foreground hover:bg-accent hover:text-foreground',
                )}
              >
                <n.icon className="h-4 w-4" />
                <span className="flex-1 text-start">{n.label}</span>
                <span className="text-xs tabular-nums opacity-70">{n.count}</span>
              </button>
            ))}
          </nav>

          <div className="mt-6">
            <p className="px-3 pb-2 text-xs font-semibold uppercase tracking-wider text-muted-foreground">
              {t('vault.categories')}
            </p>
            <nav className="space-y-1">
              {CATEGORIES.map((c) => {
                const active = !favoritesOnly && category === c.id
                return (
                  <button
                    key={c.id}
                    onClick={() => {
                      setFavoritesOnly(false)
                      setCategory(c.id)
                    }}
                    className={cn(
                      'flex w-full items-center gap-3 rounded-lg px-3 py-2 text-sm transition-colors',
                      active
                        ? 'bg-primary/10 font-medium text-primary'
                        : 'text-muted-foreground hover:bg-accent hover:text-foreground',
                    )}
                  >
                    <c.icon className="h-4 w-4" />
                    <span className="flex-1 text-start">{t(c.label)}</span>
                    {counts[c.id] ? <span className="text-xs tabular-nums opacity-70">{counts[c.id]}</span> : null}
                  </button>
                )
              })}
            </nav>
          </div>
        </aside>

        <main className="flex-1 overflow-y-auto">
          <div className="mx-auto max-w-6xl p-4 md:p-6">
            <div className="mb-4 flex gap-2 overflow-x-auto pb-1 md:hidden">
              <Button
                size="sm"
                variant={!favoritesOnly && category === 'all' ? 'default' : 'outline'}
                onClick={() => {
                  setFavoritesOnly(false)
                  setCategory('all')
                }}
              >
                {t('vault.all')}
              </Button>
              <Button size="sm" variant={favoritesOnly ? 'default' : 'outline'} onClick={() => setFavoritesOnly(true)}>
                <Star className="h-3.5 w-3.5" /> {t('common.favorite')}
              </Button>
              {CATEGORIES.map((c) => (
                <Button
                  key={c.id}
                  size="sm"
                  variant={!favoritesOnly && category === c.id ? 'default' : 'outline'}
                  onClick={() => {
                    setFavoritesOnly(false)
                    setCategory(c.id)
                  }}
                >
                  {t(c.label)}
                </Button>
              ))}
            </div>

            {loading ? (
              <div className="flex h-64 items-center justify-center text-muted-foreground">
                <Loader2 className="me-2 h-5 w-5 animate-spin" /> {t('vault.loading')}
              </div>
            ) : filtered.length === 0 ? (
              <EmptyState hasItems={items.length > 0} onCreate={openCreate} />
            ) : (
              <>
                <p className="mb-4 text-sm text-muted-foreground">
                  {t('vault.count', { n: filtered.length })}
                  {search ? t('vault.searchSuffix', { q: search }) : ''}
                </p>
                <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
                  {filtered.map((item) => (
                    <ItemCard key={item.id} item={item} onEdit={openEdit} onChanged={load} />
                  ))}
                </div>
              </>
            )}
          </div>
        </main>
      </div>

      <ItemDialog open={dialogOpen} onOpenChange={setDialogOpen} item={editing} onSaved={load} />
      <SecurityDialog open={securityOpen} onOpenChange={setSecurityOpen} />
      <TransferDialog open={transferOpen} onOpenChange={setTransferOpen} onImported={load} />
    </div>
  )
}

function EmptyState({ hasItems, onCreate }: { hasItems: boolean; onCreate: () => void }) {
  const { t } = useI18n()
  return (
    <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed py-20 text-center">
      <div className="mb-4 flex h-14 w-14 items-center justify-center rounded-2xl bg-muted text-muted-foreground">
        <ShieldPlus className="h-7 w-7" />
      </div>
      <h3 className="text-lg font-semibold">{hasItems ? t('vault.noMatches') : t('vault.empty')}</h3>
      <p className="mt-1 max-w-sm text-sm text-muted-foreground">
        {hasItems ? t('vault.noMatchesHint') : t('vault.emptyHint')}
      </p>
      {!hasItems ? (
        <Button className="mt-5" onClick={onCreate}>
          <Plus className="h-4 w-4" /> {t('vault.addItem')}
        </Button>
      ) : null}
    </div>
  )
}
