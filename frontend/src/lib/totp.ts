import * as React from 'react'

const BASE32_ALPHABET = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'

export type TotpAlgorithm = 'SHA1' | 'SHA256' | 'SHA512'

export interface TotpConfig {
  secret: string
  digits: number
  period: number
  algorithm: TotpAlgorithm
}

/** Decode an RFC 4648 Base32 string (padding optional) into bytes. */
function base32Decode(input: string): Uint8Array<ArrayBuffer> {
  const cleaned = input.replace(/=+$/, '').replace(/\s+/g, '').toUpperCase()
  let bits = 0
  let value = 0
  const out: number[] = []
  for (const ch of cleaned) {
    const idx = BASE32_ALPHABET.indexOf(ch)
    if (idx === -1) throw new Error('invalid base32 character')
    value = (value << 5) | idx
    bits += 5
    if (bits >= 8) {
      out.push((value >>> (bits - 8)) & 0xff)
      bits -= 8
    }
  }
  return new Uint8Array(out)
}

/**
 * Parse either an `otpauth://` URI or a bare Base32 secret into a TOTP config.
 * Returns null when the input cannot be understood.
 */
export function parseTotp(input: string | undefined | null): TotpConfig | null {
  const raw = (input ?? '').trim()
  if (!raw) return null

  let secret = raw
  let digits = 6
  let period = 30
  let algorithm: TotpAlgorithm = 'SHA1'

  if (/^otpauth:\/\//i.test(raw)) {
    let url: URL
    try {
      url = new URL(raw)
    } catch {
      return null
    }
    secret = url.searchParams.get('secret') ?? ''
    const d = Number(url.searchParams.get('digits'))
    const p = Number(url.searchParams.get('period'))
    if (Number.isInteger(d) && d >= 6 && d <= 10) digits = d
    if (Number.isInteger(p) && p > 0) period = p
    const a = (url.searchParams.get('algorithm') ?? 'SHA1').toUpperCase()
    if (a === 'SHA1' || a === 'SHA256' || a === 'SHA512') algorithm = a
  }

  secret = secret.replace(/[\s-]+/g, '').toUpperCase()
  if (!secret || !/^[A-Z2-7]+=*$/.test(secret)) return null
  return { secret, digits, period, algorithm }
}

const HASHES: Record<TotpAlgorithm, string> = {
  SHA1: 'SHA-1',
  SHA256: 'SHA-256',
  SHA512: 'SHA-512',
}

/** Compute the TOTP code for a config at a given time (ms since epoch). */
export async function generateTotp(config: TotpConfig, at: number = Date.now()): Promise<string> {
  const keyBytes = base32Decode(config.secret)
  const counter = Math.floor(at / 1000 / config.period)
  const counterBuf = new ArrayBuffer(8)
  const view = new DataView(counterBuf)
  view.setUint32(0, Math.floor(counter / 2 ** 32))
  view.setUint32(4, counter >>> 0)

  const key = await crypto.subtle.importKey(
    'raw',
    keyBytes,
    { name: 'HMAC', hash: HASHES[config.algorithm] },
    false,
    ['sign'],
  )
  const signature = new Uint8Array(await crypto.subtle.sign('HMAC', key, counterBuf))

  const offset = signature[signature.length - 1] & 0x0f
  const binary =
    ((signature[offset] & 0x7f) << 24) |
    (signature[offset + 1] << 16) |
    (signature[offset + 2] << 8) |
    signature[offset + 3]
  const code = binary % 10 ** config.digits
  return code.toString().padStart(config.digits, '0')
}

export interface TotpState {
  config: TotpConfig | null
  code: string
  remaining: number
  period: number
}

/** Live TOTP code for a secret, refreshed every second. */
export function useTotp(secret: string | undefined): TotpState {
  const config = React.useMemo(() => parseTotp(secret), [secret])
  const [now, setNow] = React.useState(() => Date.now())
  const [code, setCode] = React.useState('')

  React.useEffect(() => {
    if (!config) return
    const id = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(id)
  }, [config])

  const counter = config ? Math.floor(now / 1000 / config.period) : 0

  React.useEffect(() => {
    if (!config) {
      setCode('')
      return
    }
    let active = true
    generateTotp(config, counter * config.period * 1000)
      .then((c) => active && setCode(c))
      .catch(() => active && setCode(''))
    return () => {
      active = false
    }
  }, [config, counter])

  const period = config?.period ?? 30
  const remaining = config ? period - (Math.floor(now / 1000) % period) : 0
  return { config, code, remaining, period }
}

/** Format a code as "123 456" for readability. */
export function formatTotpCode(code: string): string {
  if (code.length === 6) return `${code.slice(0, 3)} ${code.slice(3)}`
  if (code.length === 8) return `${code.slice(0, 4)} ${code.slice(4)}`
  return code
}
