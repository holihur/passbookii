export type Lang = 'zh' | 'zh-TW' | 'en' | 'ja' | 'ko' | 'de' | 'fr' | 'pt' | 'es' | 'ar'

export type Dict = Record<string, string>

export interface LangDef {
  id: Lang
  label: string
  dir: 'ltr' | 'rtl'
}

export const LANGS: LangDef[] = [
  { id: 'zh', label: '简体中文', dir: 'ltr' },
  { id: 'zh-TW', label: '繁體中文', dir: 'ltr' },
  { id: 'en', label: 'English', dir: 'ltr' },
  { id: 'ja', label: '日本語', dir: 'ltr' },
  { id: 'ko', label: '한국어', dir: 'ltr' },
  { id: 'de', label: 'Deutsch', dir: 'ltr' },
  { id: 'fr', label: 'Français', dir: 'ltr' },
  { id: 'pt', label: 'Português', dir: 'ltr' },
  { id: 'es', label: 'Español', dir: 'ltr' },
  { id: 'ar', label: 'العربية', dir: 'rtl' },
]

export function dirOf(lang: Lang): 'ltr' | 'rtl' {
  return LANGS.find((l) => l.id === lang)?.dir ?? 'ltr'
}
