const SETS = {
  lower: 'abcdefghijklmnopqrstuvwxyz',
  upper: 'ABCDEFGHIJKLMNOPQRSTUVWXYZ',
  digits: '0123456789',
  symbols: '!@#$%^&*()-_=+[]{};:,.?/',
} as const

export interface PasswordOptions {
  length?: number
  lower?: boolean
  upper?: boolean
  digits?: boolean
  symbols?: boolean
}

/** Cryptographically secure random integer in [0, max). */
function randomInt(max: number): number {
  const buf = new Uint32Array(1)
  const limit = Math.floor(0xffffffff / max) * max
  let x: number
  do {
    crypto.getRandomValues(buf)
    x = buf[0]
  } while (x >= limit)
  return x % max
}

export function generatePassword({
  length = 20,
  lower = true,
  upper = true,
  digits = true,
  symbols = true,
}: PasswordOptions = {}): string {
  let pool = ''
  const required: string[] = []

  if (lower) {
    pool += SETS.lower
    required.push(SETS.lower)
  }
  if (upper) {
    pool += SETS.upper
    required.push(SETS.upper)
  }
  if (digits) {
    pool += SETS.digits
    required.push(SETS.digits)
  }
  if (symbols) {
    pool += SETS.symbols
    required.push(SETS.symbols)
  }
  if (!pool) {
    pool = SETS.lower
    required.push(SETS.lower)
  }

  const chars: string[] = []
  for (const set of required) chars.push(set[randomInt(set.length)])
  for (let i = chars.length; i < length; i++) chars.push(pool[randomInt(pool.length)])

  for (let i = chars.length - 1; i > 0; i--) {
    const j = randomInt(i + 1)
    ;[chars[i], chars[j]] = [chars[j], chars[i]]
  }
  return chars.join('')
}

export interface Strength {
  score: number
  label: string
  color: string
}

/** Rough password strength score 0..4 with a label. */
export function passwordStrength(pw: string): Strength {
  if (!pw) return { score: 0, label: '空', color: 'bg-muted' }
  let score = 0
  if (pw.length >= 8) score++
  if (pw.length >= 14) score++
  if (/[a-z]/.test(pw) && /[A-Z]/.test(pw)) score++
  if (/\d/.test(pw)) score++
  if (/[^A-Za-z0-9]/.test(pw)) score++
  score = Math.min(4, score)

  const meta = [
    { label: '很弱', color: 'bg-red-500' },
    { label: '弱', color: 'bg-orange-500' },
    { label: '一般', color: 'bg-yellow-500' },
    { label: '强', color: 'bg-lime-500' },
    { label: '很强', color: 'bg-emerald-500' },
  ][score]
  return { score, ...meta }
}

export async function copyToClipboard(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    return false
  }
}
