// Link matrix model: one status per (video, platform), shared by the
// platform usage chart and the per-video matrix so both always agree.
import { PLATFORMS, SOCIAL_EDITOR_PLATFORMS } from '@/lib/meta'
import type { LinkHealth, LinkReport, SocialProfile, VideoLinks } from '@/lib/types'
import { list } from './shared'

export type CellStatus = 'correct' | 'wrong' | 'broken' | 'missing' | 'linked' | 'none'

export interface MatrixCell {
  status: CellStatus
  url?: string
}

export interface MatrixRow {
  video: VideoLinks
  cells: Record<string, MatrixCell>
  problems: number
}

export interface PlatformCounts {
  platform: string
  canonical: string
  correct: number
  wrong: number
  broken: number
  missing: number
  linked: number
}

export const CELL_META: Record<CellStatus, { label: string; color: string; glyph: string }> = {
  correct: { label: 'Correct account', color: 'var(--good)', glyph: '✓' },
  wrong: { label: 'Wrong account', color: 'var(--warning)', glyph: '!' },
  broken: { label: 'Broken link', color: 'var(--critical)', glyph: '✕' },
  missing: { label: 'Missing', color: 'var(--fg-3)', glyph: '–' },
  linked: { label: 'Linked (no official account set)', color: 'var(--s1)', glyph: '•' },
  none: { label: 'Not linked', color: 'transparent', glyph: '' },
}

const SKIP = new Set(['youtube', 'email'])

export function platformLabel(p: string): string {
  return PLATFORMS[p]?.label ?? (p ? p[0].toUpperCase() + p.slice(1) : 'Other')
}

export function platformColor(p: string): string {
  return PLATFORMS[p]?.color ?? 'var(--fg-3)'
}

/** Comparable form of a URL / handle / e-mail. */
export function normUrl(u: string | undefined | null): string {
  return (u ?? '')
    .trim()
    .toLowerCase()
    .replace(/^mailto:/, '')
    .replace(/^https?:\/\//, '')
    .replace(/^(www\.|m\.)/, '')
    .replace(/[/?#]+$/, '')
}

/** Strip "mailto:" for display / editing. */
export function displaySocial(p: string, u: string): string {
  return p === 'email' ? u.replace(/^mailto:/i, '') : u
}

export function canonicalPlatforms(socials: SocialProfile | null | undefined): string[] {
  const s = socials ?? {}
  const keys = Object.keys(s).filter((k) => s[k] && !SKIP.has(k))
  const order = (p: string) => {
    const i = SOCIAL_EDITOR_PLATFORMS.indexOf(p)
    return i < 0 ? 99 : i
  }
  return keys.sort((a, b) => order(a) - order(b))
}

export type HealthKind = 'ok' | 'broken' | 'unverifiable' | 'unchecked'

export function healthKind(h: LinkHealth | undefined): HealthKind {
  if (!h) return 'unchecked'
  if (!h.ok) return 'broken'
  if (h.error && h.error.toLowerCase().startsWith('unverifiable')) return 'unverifiable'
  return 'ok'
}

export function buildMatrix(rep: LinkReport | undefined) {
  const canonical = rep?.canonical ?? {}
  const canon = canonicalPlatforms(canonical)
  const freq = new Map<string, number>()
  for (const v of list(rep?.videos)) {
    const seen = new Set<string>()
    for (const l of list(v.links)) {
      if (SKIP.has(l.platform) || seen.has(l.platform)) continue
      seen.add(l.platform)
      freq.set(l.platform, (freq.get(l.platform) ?? 0) + 1)
    }
  }
  const others = [...freq.keys()].filter((p) => !canon.includes(p)).sort((a, b) => (freq.get(b) ?? 0) - (freq.get(a) ?? 0))
  const platforms = [...canon, ...others]

  const rows: MatrixRow[] = list(rep?.videos).map((v) => {
    const byPlat = new Map<string, string[]>()
    for (const l of list(v.links)) {
      if (SKIP.has(l.platform)) continue
      byPlat.set(l.platform, [...(byPlat.get(l.platform) ?? []), l.url])
    }
    const broken = new Set(list(v.broken))
    const wrong = new Set(list(v.wrong))
    const missing = new Set(list(v.missing))
    const cells: Record<string, MatrixCell> = {}
    let problems = 0
    for (const p of platforms) {
      const urls = byPlat.get(p) ?? []
      const brokenUrl = urls.find((u) => broken.has(u))
      let cell: MatrixCell
      if (brokenUrl) cell = { status: 'broken', url: brokenUrl }
      else if (wrong.has(p)) cell = { status: 'wrong', url: urls.find((u) => normUrl(u) !== normUrl(canonical[p])) ?? urls[0] }
      else if (urls.length) cell = { status: canonical[p] ? 'correct' : 'linked', url: urls[0] }
      else if (missing.has(p) || canonical[p]) cell = { status: 'missing', url: canonical[p] }
      else cell = { status: 'none' }
      if (cell.status === 'broken' || cell.status === 'wrong' || cell.status === 'missing') problems++
      cells[p] = cell
    }
    return { video: v, cells, problems }
  })

  const counts: PlatformCounts[] = platforms.map((p) => {
    const c: PlatformCounts = { platform: p, canonical: canonical[p] ?? '', correct: 0, wrong: 0, broken: 0, missing: 0, linked: 0 }
    for (const r of rows) {
      const s = r.cells[p]?.status
      if (s && s !== 'none') c[s]++
    }
    return c
  })

  return { platforms, canonical: canon, rows, counts, total: rows.length }
}
