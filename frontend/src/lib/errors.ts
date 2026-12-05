import { ApiError } from './api'

type Translate = (key: string, params?: Record<string, string | number>) => string

/**
 * Maps a backend error code (or any thrown value) to a localized message.
 * Unknown codes fall back to the generic error, never the raw key.
 */
export function errorMessage(err: unknown, t: Translate, fallbackKey = 'err.internal_error'): string {
  if (err instanceof ApiError && err.code) {
    const key = `err.${err.code}`
    const message = t(key)
    if (message !== key) return message
  }
  return t(fallbackKey)
}
