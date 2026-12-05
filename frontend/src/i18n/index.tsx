import * as React from 'react'

import { dirOf, type Dict, type Lang } from './types'
import { ar } from './locales/ar'
import { de } from './locales/de'
import { en } from './locales/en'
import { es } from './locales/es'
import { fr } from './locales/fr'
import { ja } from './locales/ja'
import { ko } from './locales/ko'
import { pt } from './locales/pt'
import { zh } from './locales/zh'
import { zhTW } from './locales/zh-TW'

export type { Lang } from './types'
export { LANGS, dirOf } from './types'

const LANG_KEY = 'passbookii.lang'

const dictionaries: Record<Lang, Dict> = {
  zh,
  'zh-TW': zhTW,
  en,
  ja,
  ko,
  de,
  fr,
  pt,
  es,
  ar,
}

const SUPPORTED: Lang[] = ['zh', 'zh-TW', 'en', 'ja', 'ko', 'de', 'fr', 'pt', 'es', 'ar']

function matchLang(tag: string): Lang | null {
  const lower = tag.toLowerCase()
  if (lower.startsWith('zh')) {
    return /(tw|hk|mo|hant)/.test(lower) ? 'zh-TW' : 'zh'
  }
  const base = lower.split('-')[0] as Lang
  return SUPPORTED.includes(base) ? base : null
}

function getInitialLang(): Lang {
  const stored = localStorage.getItem(LANG_KEY) as Lang | null
  if (stored && SUPPORTED.includes(stored)) return stored
  for (const tag of navigator.languages ?? [navigator.language]) {
    const match = matchLang(tag)
    if (match) return match
  }
  return 'zh'
}

interface I18nValue {
  lang: Lang
  setLang: (lang: Lang) => void
  t: (key: string, params?: Record<string, string | number>) => string
}

const I18nContext = React.createContext<I18nValue | null>(null)

export function I18nProvider({ children }: { children: React.ReactNode }) {
  const [lang, setLang] = React.useState<Lang>(getInitialLang)

  React.useEffect(() => {
    localStorage.setItem(LANG_KEY, lang)
    document.documentElement.lang = lang
    document.documentElement.dir = dirOf(lang)
  }, [lang])

  const t = React.useCallback<I18nValue['t']>(
    (key, params) => {
      let text = dictionaries[lang][key] ?? key
      if (params) {
        for (const [name, value] of Object.entries(params)) {
          text = text.replaceAll(`{${name}}`, String(value))
        }
      }
      return text
    },
    [lang],
  )

  const value = React.useMemo(() => ({ lang, setLang, t }), [lang, t])
  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>
}

export function useI18n(): I18nValue {
  const ctx = React.useContext(I18nContext)
  if (!ctx) throw new Error('useI18n must be used within I18nProvider')
  return ctx
}