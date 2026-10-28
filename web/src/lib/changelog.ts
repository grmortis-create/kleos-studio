// Release notes from CHANGELOG.md (bundled at build time).
import raw from '../../../CHANGELOG.md?raw'

export interface Release {
  version: string
  date: string
  notes: string // markdown bullet list
}

/** Releases, newest first. */
export const RELEASES: Release[] = parse(raw)

function parse(md: string): Release[] {
  const out: Release[] = []
  let cur: Release | null = null
  for (const line of md.split(/\r?\n/)) {
    const h = /^##\s+v?(\d+\.\d+\.\d+)\s*(?:[-–—]\s*(.+))?$/.exec(line.trim())
    if (h) {
      cur = { version: h[1], date: (h[2] ?? '').trim(), notes: '' }
      out.push(cur)
    } else if (cur) {
      cur.notes += line + '\n'
    }
  }
  for (const r of out) r.notes = r.notes.trim()
  return out
}

/** "1.0.3+abc123" -> [1, 0, 3]; null when it is not a release version. */
export function versionParts(v: string | null | undefined): [number, number, number] | null {
  const m = /^v?(\d+)\.(\d+)\.(\d+)/.exec((v ?? '').trim())
  return m ? [Number(m[1]), Number(m[2]), Number(m[3])] : null
}

/** a > b (only the numeric release part counts). */
export function newerThan(a: string, b: string): boolean {
  const x = versionParts(a)
  const y = versionParts(b)
  if (!x || !y) return false
  for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] > y[i]
  return false
}

/** "1.0.3+abc123" -> "1.0.3". */
export function baseVersion(v: string | null | undefined): string {
  const p = versionParts(v)
  return p ? p.join('.') : (v ?? '')
}

/**
 * Releases after `seen` up to and including `current`. Without `seen` (first
 * visit, or a browser that ran an older studio) only the current release.
 */
export function releasesSince(seen: string | null, current: string): Release[] {
  const cur = baseVersion(current)
  const upTo = RELEASES.filter((r) => !newerThan(r.version, cur))
  if (!seen || !versionParts(seen)) return upTo.filter((r) => r.version === cur)
  return upTo.filter((r) => newerThan(r.version, seen))
}
