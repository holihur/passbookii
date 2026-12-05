/**
 * Returns a safe http(s) URL for opening in a new tab, or null.
 *
 * Stored URLs are attacker-controllable (imports, MCP, another device), so a
 * `javascript:` or `data:` scheme must never reach an anchor's href.
 */
export function safeExternalUrl(raw: string | undefined | null): string | null {
  const value = (raw ?? '').trim()
  if (!value) return null

  const allowed = (u: URL) => (u.protocol === 'http:' || u.protocol === 'https:' ? u.toString() : null)

  try {
    return allowed(new URL(value))
  } catch {
    // Allow scheme-less input like "github.com" by retrying with https.
    try {
      return allowed(new URL(`https://${value}`))
    } catch {
      return null
    }
  }
}
