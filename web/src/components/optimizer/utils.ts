// Pure helpers of the Video Optimizer: text measurement, description parsing,
// socials block, link comparison and the "copy all" block. No React here.
import type { Creator, SocialProfile, Video, VideoScores, VideoElement } from '@/lib/types'

/* ------------------------------------------------------------------ */
/* Draft                                                               */
/* ------------------------------------------------------------------ */

export interface DraftValues {
  title: string
  description: string
  tags: string[]
}

export type DraftField = keyof DraftValues
export type ChangeField = DraftField | 'thumbnail'

export function normalizeNewlines(s: string | null | undefined): string {
  return (s ?? '').replace(/\r\n?/g, '\n')
}

export function draftFromVideo(v: Video): DraftValues {
  return { title: v.title ?? '', description: normalizeNewlines(v.description), tags: [...(v.tags ?? [])] }
}

export function sameTags(a: string[], b: string[]): boolean {
  if (a.length !== b.length) return false
  for (let i = 0; i < a.length; i++) if (a[i] !== b[i]) return false
  return true
}

export function fieldDirty(field: DraftField, draft: DraftValues, base: DraftValues): boolean {
  if (field === 'tags') return !sameTags(draft.tags, base.tags)
  return draft[field] !== base[field]
}

/** Element score of a VideoScores by element key (safe when missing). */
export function elementOf(s: VideoScores | undefined, el: VideoElement) {
  return s ? s[el] : undefined
}

export function elScore(s: VideoScores | undefined, el: VideoElement): number {
  const e = s?.[el]
  return e && e.available !== false ? e.score : 0
}

/* ------------------------------------------------------------------ */
/* Text measurement                                                    */
/* ------------------------------------------------------------------ */

/** Length in user-perceived characters (code points). */
export function charLen(s: string): number {
  return Array.from(s ?? '').length
}

export function sliceChars(s: string, from: number, to?: number): string {
  return Array.from(s ?? '').slice(from, to).join('')
}

const GREEK_RE = /[Ͱ-Ͽἀ-῿]/

export function hasGreek(s: string): boolean {
  return GREEK_RE.test(s)
}

/** Lowercase, accent-free, single-spaced (for duplicate detection). */
export function foldText(s: string): string {
  return s
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase()
    .replace(/ς/g, 'σ')
    .replace(/\s+/g, ' ')
    .trim()
}

/** Is the creator's audience Greek (for the socials heading and defaults)? */
export function isGreekCreator(c: Creator | undefined): boolean {
  if (!c) return false
  return c.language === 'el' || c.language === 'mixed' || (c.greekRatio ?? 0) >= 0.5
}

/* ------------------------------------------------------------------ */
/* Title guides                                                        */
/* ------------------------------------------------------------------ */

export const TITLE_GUIDES = [
  { at: 50, label: 'Mobile', hint: 'Home feed on phones cuts around here' },
  { at: 70, label: 'Search', hint: 'Desktop search results cut around here' },
  { at: 100, label: 'Limit', hint: 'YouTube hard limit' },
] as const

export const TITLE_LIMIT = 100
export const DESCRIPTION_LIMIT = 5000
export const TAGS_LIMIT = 500
export const FOLD_CHARS = 150

/* ------------------------------------------------------------------ */
/* Tags                                                                */
/* ------------------------------------------------------------------ */

/** Characters YouTube counts toward the 500 limit (quotes for multi-word tags, commas). */
export function tagsLength(tags: string[]): number {
  if (!tags.length) return 0
  let n = 0
  for (const t of tags) n += charLen(t) + (/\s/.test(t.trim()) ? 2 : 0)
  return n + tags.length - 1
}

/** Map of tag index -> duplicate group size (> 1 means duplicated). */
export function duplicateTags(tags: string[]): Map<number, number> {
  const groups = new Map<string, number[]>()
  tags.forEach((t, i) => {
    const k = foldText(t)
    if (!k) return
    groups.set(k, [...(groups.get(k) ?? []), i])
  })
  const out = new Map<number, number>()
  for (const idx of groups.values()) if (idx.length > 1) idx.forEach((i) => out.set(i, idx.length))
  return out
}

export function dedupeTags(tags: string[]): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const t of tags) {
    const k = foldText(t)
    if (!k || seen.has(k)) continue
    seen.add(k)
    out.push(t.trim())
  }
  return out
}

/* ------------------------------------------------------------------ */
/* Description parsing                                                 */
/* ------------------------------------------------------------------ */

export interface Chapter {
  time: string
  seconds: number
  label: string
}

export interface ChapterReport {
  chapters: Chapter[]
  valid: boolean
  problem?: string
}

const CHAPTER_RE = /^\s*[([]?((?:\d{1,2}:)?\d{1,2}:\d{2})[)\]]?\s*[-–—:|·]?\s*(.*)$/

function toSeconds(t: string): number {
  return t.split(':').reduce((acc, p) => acc * 60 + Number(p), 0)
}

export function parseChapters(desc: string): ChapterReport {
  const chapters: Chapter[] = []
  for (const line of normalizeNewlines(desc).split('\n')) {
    const m = CHAPTER_RE.exec(line)
    if (m) chapters.push({ time: m[1], seconds: toSeconds(m[1]), label: m[2].trim() })
  }
  if (!chapters.length) return { chapters, valid: false }
  let problem: string | undefined
  if (chapters[0].seconds !== 0) problem = 'The first chapter must start at 0:00'
  else if (chapters.length < 3) problem = 'YouTube needs at least 3 chapters'
  else {
    for (let i = 1; i < chapters.length; i++) {
      if (chapters[i].seconds <= chapters[i - 1].seconds) {
        problem = 'Timestamps must go up'
        break
      }
      if (chapters[i].seconds - chapters[i - 1].seconds < 10) {
        problem = 'Chapters must be at least 10 seconds long'
        break
      }
    }
  }
  return { chapters, valid: !problem, problem }
}

export function parseHashtags(desc: string): string[] {
  const out: string[] = []
  const re = /(^|[\s(])#([\p{L}\p{N}_]+)/gu
  let m: RegExpExecArray | null
  while ((m = re.exec(desc))) out.push(`#${m[2]}`)
  return out
}

/* ------------------------------------------------------------------ */
/* Links                                                               */
/* ------------------------------------------------------------------ */

export interface FoundLink {
  url: string
  platform: string
  isEmail: boolean
  index: number
}

const SOCIAL_HOSTS: [RegExp, string][] = [
  [/(^|\.)instagram\.com$|(^|\.)instagr\.am$/, 'instagram'],
  [/(^|\.)tiktok\.com$/, 'tiktok'],
  [/(^|\.)facebook\.com$|(^|\.)fb\.com$|(^|\.)fb\.me$/, 'facebook'],
  [/(^|\.)x\.com$|(^|\.)twitter\.com$/, 'x'],
  [/(^|\.)threads\.net$|(^|\.)threads\.com$/, 'threads'],
  [/(^|\.)youtube\.com$|(^|\.)youtu\.be$/, 'youtube'],
  [/(^|\.)discord\.gg$|(^|\.)discord\.com$/, 'discord'],
  [/(^|\.)twitch\.tv$/, 'twitch'],
  [/(^|\.)kick\.com$/, 'kick'],
  [/(^|\.)patreon\.com$/, 'patreon'],
  [/(^|\.)spotify\.com$/, 'spotify'],
  [/(^|\.)linkedin\.com$/, 'linkedin'],
  [/(^|\.)snapchat\.com$/, 'snapchat'],
  [/(^|\.)pinterest\.[a-z.]+$|(^|\.)pin\.it$/, 'pinterest'],
  [/(^|\.)t\.me$|(^|\.)telegram\.me$/, 'telegram'],
  [/(^|\.)wa\.me$|(^|\.)whatsapp\.com$/, 'whatsapp'],
  [/(^|\.)linktr\.ee$/, 'linktree'],
]

const BARE_SOCIAL =
  /(?:^|[\s(:])((?:www\.)?(?:instagram\.com|tiktok\.com|facebook\.com|fb\.com|x\.com|twitter\.com|threads\.net|threads\.com|youtube\.com|youtu\.be|discord\.gg|twitch\.tv|kick\.com|patreon\.com|open\.spotify\.com|linkedin\.com|snapchat\.com|pinterest\.com|t\.me|wa\.me|linktr\.ee)\/[^\s<>"'()]+)/giu
const URL_RE = /https?:\/\/[^\s<>"'()]+/giu
const EMAIL_RE = /[\p{L}\p{N}._%+-]+@[\p{L}\p{N}.-]+\.[\p{L}]{2,}/gu

function trimPunct(u: string): string {
  return u.replace(/[.,;:!?…»"')\]}]+$/u, '')
}

function hostOf(u: string): string {
  try {
    return new URL(/^https?:\/\//i.test(u) ? u : `https://${u}`).hostname.toLowerCase().replace(/^(www\.|m\.|mobile\.|web\.)+/, '')
  } catch {
    return ''
  }
}

export function classifyUrl(u: string): string {
  if (u.startsWith('mailto:') || (!u.includes('/') && u.includes('@'))) return 'email'
  const h = hostOf(u)
  if (!h) return 'other'
  for (const [re, p] of SOCIAL_HOSTS) if (re.test(h)) return p
  if (/shop|store|merch|eshop/.test(h)) return 'shop'
  return 'website'
}

/** Links and e-mails written in a description, in order of appearance. */
export function extractLinks(desc: string): FoundLink[] {
  const text = normalizeNewlines(desc)
  const out: FoundLink[] = []
  const taken: [number, number][] = []
  const overlaps = (a: number, b: number) => taken.some(([s, e]) => a < e && b > s)
  let m: RegExpExecArray | null
  URL_RE.lastIndex = 0
  while ((m = URL_RE.exec(text))) {
    const url = trimPunct(m[0])
    taken.push([m.index, m.index + m[0].length])
    out.push({ url, platform: classifyUrl(url), isEmail: false, index: m.index })
  }
  BARE_SOCIAL.lastIndex = 0
  while ((m = BARE_SOCIAL.exec(text))) {
    const start = m.index + m[0].indexOf(m[1])
    if (overlaps(start, start + m[1].length)) continue
    const url = trimPunct(m[1])
    taken.push([start, start + m[1].length])
    out.push({ url: `https://${url}`, platform: classifyUrl(url), isEmail: false, index: start })
  }
  EMAIL_RE.lastIndex = 0
  while ((m = EMAIL_RE.exec(text))) {
    if (overlaps(m.index, m.index + m[0].length)) continue
    out.push({ url: trimPunct(m[0]), platform: 'email', isEmail: true, index: m.index })
  }
  return out.sort((a, b) => a.index - b.index)
}

/** Comparable identity of a link: host (aliases merged) + path, lowercase. */
export function linkKey(u: string): string {
  if (!u) return ''
  if (u.startsWith('mailto:')) u = u.slice(7)
  if (!u.includes('/') && u.includes('@')) return `mail:${u.toLowerCase()}`
  let host = hostOf(u)
  host = host
    .replace(/^twitter\.com$/, 'x.com')
    .replace(/^fb\.com$/, 'facebook.com')
    .replace(/^threads\.net$/, 'threads.com')
    .replace(/^instagr\.am$/, 'instagram.com')
  let path = ''
  try {
    path = new URL(/^https?:\/\//i.test(u) ? u : `https://${u}`).pathname
  } catch {
    path = ''
  }
  path = decodeURIComponent(path).toLowerCase().replace(/\/+$/, '')
  return `${host}${path}`
}

/* ------------------------------------------------------------------ */
/* Canonical socials block (mirror of internal/socials.Block)          */
/* ------------------------------------------------------------------ */

const ORDER = [
  'youtube', 'instagram', 'tiktok', 'facebook', 'x', 'threads', 'twitch', 'kick', 'discord', 'patreon', 'spotify',
  'linkedin', 'snapchat', 'pinterest', 'telegram', 'whatsapp', 'linktree', 'website', 'shop', 'email', 'other',
]

const LABEL: Record<string, string> = {
  instagram: 'Instagram', tiktok: 'TikTok', facebook: 'Facebook', x: 'X (Twitter)', threads: 'Threads', youtube: 'YouTube',
  discord: 'Discord', twitch: 'Twitch', kick: 'Kick', patreon: 'Patreon', spotify: 'Spotify', linkedin: 'LinkedIn',
  snapchat: 'Snapchat', pinterest: 'Pinterest', telegram: 'Telegram', whatsapp: 'WhatsApp', linktree: 'Linktree',
  email: 'Email', website: 'Website', shop: 'Shop', other: 'Other',
}

const LABEL_EL: Record<string, string> = { website: 'Ιστοσελίδα', shop: 'Κατάστημα', email: 'Email', other: 'Σύνδεσμος' }

const EMOJI: Record<string, string> = {
  youtube: '▶️', instagram: '📸', tiktok: '🎵', facebook: '👍', x: '🐦', threads: '🧵', twitch: '🎮', kick: '🟢',
  discord: '💬', patreon: '❤️', spotify: '🎧', linkedin: '💼', snapchat: '👻', pinterest: '📌', telegram: '✈️',
  whatsapp: '📱', linktree: '🌳', website: '🌐', shop: '🛒', email: '✉️', other: '🔗',
}

const TEMPLATES: Record<string, string> = {
  instagram: 'https://www.instagram.com/{h}',
  tiktok: 'https://www.tiktok.com/@{h}',
  facebook: 'https://www.facebook.com/{h}',
  x: 'https://x.com/{h}',
  threads: 'https://www.threads.com/@{h}',
  youtube: 'https://www.youtube.com/@{h}',
  twitch: 'https://www.twitch.tv/{h}',
  kick: 'https://kick.com/{h}',
  patreon: 'https://www.patreon.com/{h}',
  discord: 'https://discord.gg/{h}',
  linkedin: 'https://www.linkedin.com/in/{h}',
  snapchat: 'https://www.snapchat.com/add/{h}',
  pinterest: 'https://www.pinterest.com/{h}',
  telegram: 'https://t.me/{h}',
  whatsapp: 'https://wa.me/{h}',
  linktree: 'https://linktr.ee/{h}',
}

export function platformLabel(p: string): string {
  return LABEL[p] ?? (p ? p[0].toUpperCase() + p.slice(1) : '')
}

export function platformEmoji(p: string): string {
  return EMOJI[p] ?? '🔗'
}

/** Canonical URL of a profile value (handle, bare domain or URL). */
export function canonicalUrl(platform: string, value: string): string {
  const v = (value ?? '').trim()
  if (!v) return ''
  if (platform === 'email' || (/^[^\s/]+@[^\s/]+\.[^\s/]+$/.test(v) && !v.includes('/'))) return v.replace(/^mailto:/i, '')
  if (!/[./]/.test(v)) {
    const h = v.replace(/^@/, '')
    const t = TEMPLATES[platform]
    return t && h ? t.replace('{h}', h) : v
  }
  return /^https?:\/\//i.test(v) ? v : `https://${v}`
}

export interface CanonicalSocial {
  platform: string
  url: string
}

export function canonicalSocials(profile: SocialProfile | null | undefined): CanonicalSocial[] {
  if (!profile) return []
  const keys = Object.keys(profile)
  const ordered = [...ORDER.filter((p) => keys.includes(p)), ...keys.filter((k) => !ORDER.includes(k)).sort()]
  return ordered.map((p) => ({ platform: p, url: canonicalUrl(p, profile[p]) })).filter((c) => c.url)
}

export function socialsHeading(greek: boolean): string {
  return greek ? '📲 Ακολούθησέ με:' : '📲 Follow me:'
}

/** The canonical socials block for a description (empty when no socials). */
export function socialsBlock(profile: SocialProfile | null | undefined, greek: boolean): string {
  const cs = canonicalSocials(profile)
  if (!cs.length) return ''
  const lines = cs.map((c) => `${platformEmoji(c.platform)} ${(greek && LABEL_EL[c.platform]) || platformLabel(c.platform)}: ${c.url}`)
  return [socialsHeading(greek), ...lines].join('\n')
}

/**
 * Inserts the socials block: replaces an existing "📲 …" block (heading up to
 * the next blank line), otherwise appends it at the end.
 */
export function insertSocialsBlock(desc: string, block: string): string {
  if (!block) return desc
  const lines = normalizeNewlines(desc).split('\n')
  const start = lines.findIndex((l) => l.trim().startsWith('📲'))
  if (start >= 0) {
    let end = start + 1
    while (end < lines.length && lines[end].trim() !== '') end++
    return [...lines.slice(0, start), ...block.split('\n'), ...lines.slice(end)].join('\n')
  }
  const body = normalizeNewlines(desc).replace(/\s+$/, '')
  return body ? `${body}\n\n${block}` : block
}

export type SocialState = 'ok' | 'wrong' | 'missing'

export interface SocialCheck {
  platform: string
  canonical: string
  state: SocialState
  found: string[]
}

/** Compares the links of a description with the creator's canonical socials. */
export function compareSocials(profile: SocialProfile | null | undefined, links: FoundLink[]): { checks: SocialCheck[]; extra: FoundLink[] } {
  const cs = canonicalSocials(profile)
  const used = new Set<number>()
  const checks = cs.map((c) => {
    const key = linkKey(c.platform === 'email' ? c.url : c.url)
    const same: string[] = []
    let ok = false
    links.forEach((l, i) => {
      const lk = linkKey(l.url)
      if (lk === key) {
        ok = true
        used.add(i)
      } else if (l.platform === c.platform) {
        same.push(l.url)
        used.add(i)
      }
    })
    const state: SocialState = ok ? 'ok' : same.length ? 'wrong' : 'missing'
    return { platform: c.platform, canonical: c.url, state, found: same }
  })
  return { checks, extra: links.filter((_, i) => !used.has(i)) }
}

/* ------------------------------------------------------------------ */
/* Copy-all block                                                      */
/* ------------------------------------------------------------------ */

export function copyAllBlock(d: DraftValues, changed: ChangeField[]): string {
  const mark = (f: ChangeField) => (changed.includes(f) ? ' (new)' : '')
  return [
    `TITLE${mark('title')}`,
    d.title,
    '',
    `DESCRIPTION${mark('description')}`,
    d.description,
    '',
    `TAGS${mark('tags')}`,
    d.tags.join(', '),
  ].join('\n')
}

/* ------------------------------------------------------------------ */
/* Images                                                              */
/* ------------------------------------------------------------------ */

/** Reads an image file and downsizes it to max 1280×720 (JPEG data URL). */
export async function fileToThumbDataUrl(file: File): Promise<string> {
  const raw = await new Promise<string>((resolve, reject) => {
    const r = new FileReader()
    r.onload = () => resolve(String(r.result))
    r.onerror = () => reject(r.error ?? new Error('Could not read the file'))
    r.readAsDataURL(file)
  })
  try {
    const img = await new Promise<HTMLImageElement>((resolve, reject) => {
      const i = new Image()
      i.onload = () => resolve(i)
      i.onerror = () => reject(new Error('Not an image'))
      i.src = raw
    })
    const scale = Math.min(1, 1280 / img.naturalWidth, 720 / img.naturalHeight)
    if (scale >= 1 && file.size < 1.5e6) return raw
    const w = Math.max(1, Math.round(img.naturalWidth * scale))
    const h = Math.max(1, Math.round(img.naturalHeight * scale))
    const c = document.createElement('canvas')
    c.width = w
    c.height = h
    const ctx = c.getContext('2d')
    if (!ctx) return raw
    ctx.drawImage(img, 0, 0, w, h)
    return c.toDataURL('image/jpeg', 0.92)
  } catch {
    return raw
  }
}

/** Fallback still of a YouTube video. */
export function ytThumb(id: string, variant: 'mqdefault' | 'hqdefault' | 'maxresdefault' = 'mqdefault') {
  return `https://i.ytimg.com/vi/${id}/${variant}.jpg`
}
