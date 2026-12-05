import { Loader2 } from 'lucide-react'

import { useAuth } from '@/context/AuthContext'
import { useI18n } from '@/i18n'
import { AuthPage } from '@/pages/AuthPage'
import { VaultPage } from '@/pages/VaultPage'

export default function App() {
  const { user, loading } = useAuth()
  const { t } = useI18n()

  if (loading) {
    return (
      <div className="flex h-full items-center justify-center bg-background text-muted-foreground">
        <Loader2 className="me-2 h-5 w-5 animate-spin" />
        {t('app.unlocking')}
      </div>
    )
  }

  return user ? <VaultPage /> : <AuthPage />
}
