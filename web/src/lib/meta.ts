// Display metadata shared by every page: elements, pipeline statuses,
// platforms, tasks and providers. Colors are CSS variables (theme aware).
import {
  Type,
  Image,
  AlignLeft,
  Tags,
  Link2,
  Tv,
  type LucideIcon,
} from 'lucide-react'
import type { AuditContent, Element, PipelineStatus, Task, VideoElement } from './types'

export interface ElementMeta {
  key: Element
  label: string
  short: string
  color: string // series color (fixed order: title, thumbnail, description, tags, links, channel)
  icon: LucideIcon
  hint: string
}

export const ELEMENTS: Record<Element, ElementMeta> = {
  title: { key: 'title', label: 'Title', short: 'Title', color: 'var(--s1)', icon: Type, hint: 'Length, keyword placement, hook, clarity' },
  thumbnail: { key: 'thumbnail', label: 'Thumbnail', short: 'Thumb', color: 'var(--s2)', icon: Image, hint: 'Contrast, faces, text, mobile legibility' },
  description: { key: 'description', label: 'Description', short: 'Desc', color: 'var(--s3)', icon: AlignLeft, hint: 'Hook, keywords, chapters, CTA, hashtags' },
  tags: { key: 'tags', label: 'Tags', short: 'Tags', color: 'var(--s4)', icon: Tags, hint: 'Primary keyword, variants, Greeklish, limit' },
  links: { key: 'links', label: 'Links', short: 'Links', color: 'var(--s5)', icon: Link2, hint: 'Correct socials, broken links, placement' },
  channel: { key: 'channel', label: 'Channel', short: 'Channel', color: 'var(--s7)', icon: Tv, hint: 'About, links, cadence, branding' },
}

export const VIDEO_ELEMENTS: VideoElement[] = ['title', 'thumbnail', 'description', 'tags', 'links']
export const ALL_ELEMENTS: Element[] = ['title', 'thumbnail', 'description', 'tags', 'links', 'channel']

export interface StatusMeta {
  key: PipelineStatus
  label: string
  color: string
  description: string
}

export const PIPELINE: StatusMeta[] = [
  { key: 'lead', label: 'Lead', color: 'var(--s1)', description: 'Found, not contacted yet' },
  { key: 'contacted', label: 'Contacted', color: 'var(--s7)', description: 'Pitch sent' },
  { key: 'negotiating', label: 'In talks', color: 'var(--s4)', description: 'Discussing a deal' },
  { key: 'client', label: 'Client', color: 'var(--s3)', description: 'Active client' },
  { key: 'paused', label: 'Paused', color: 'var(--fg-3)', description: 'On hold' },
  { key: 'lost', label: 'Lost', color: 'var(--s8)', description: 'Not interested' },
]

export const STATUS: Record<PipelineStatus, StatusMeta> = Object.fromEntries(PIPELINE.map((s) => [s.key, s])) as Record<
  PipelineStatus,
  StatusMeta
>

export const PLATFORMS: Record<string, { label: string; color: string; placeholder: string }> = {
  instagram: { label: 'Instagram', color: '#e1306c', placeholder: 'https://instagram.com/handle' },
  tiktok: { label: 'TikTok', color: '#25f4ee', placeholder: 'https://tiktok.com/@handle' },
  facebook: { label: 'Facebook', color: '#1877f2', placeholder: 'https://facebook.com/page' },
  x: { label: 'X / Twitter', color: '#a0a0a0', placeholder: 'https://x.com/handle' },
  threads: { label: 'Threads', color: '#a0a0a0', placeholder: 'https://threads.net/@handle' },
  youtube: { label: 'YouTube', color: '#ff0033', placeholder: 'https://youtube.com/@handle' },
  discord: { label: 'Discord', color: '#5865f2', placeholder: 'https://discord.gg/invite' },
  twitch: { label: 'Twitch', color: '#9146ff', placeholder: 'https://twitch.tv/handle' },
  kick: { label: 'Kick', color: '#53fc18', placeholder: 'https://kick.com/handle' },
  patreon: { label: 'Patreon', color: '#ff424d', placeholder: 'https://patreon.com/handle' },
  spotify: { label: 'Spotify', color: '#1db954', placeholder: 'https://open.spotify.com/…' },
  linkedin: { label: 'LinkedIn', color: '#0a66c2', placeholder: 'https://linkedin.com/in/handle' },
  snapchat: { label: 'Snapchat', color: '#fffc00', placeholder: 'https://snapchat.com/add/handle' },
  pinterest: { label: 'Pinterest', color: '#e60023', placeholder: 'https://pinterest.com/handle' },
  telegram: { label: 'Telegram', color: '#26a5e4', placeholder: 'https://t.me/handle' },
  whatsapp: { label: 'WhatsApp', color: '#25d366', placeholder: 'https://wa.me/30…' },
  linktree: { label: 'Linktree', color: '#43e55e', placeholder: 'https://linktr.ee/handle' },
  email: { label: 'E-mail', color: '#c3c2b7', placeholder: 'contact@example.com' },
  website: { label: 'Website', color: '#c3c2b7', placeholder: 'https://example.com' },
  shop: { label: 'Shop / merch', color: '#c3c2b7', placeholder: 'https://shop.example.com' },
  other: { label: 'Other', color: '#898781', placeholder: 'https://…' },
}

/** Platforms offered in the canonical socials editor, in display order. */
export const SOCIAL_EDITOR_PLATFORMS = [
  'instagram', 'tiktok', 'facebook', 'x', 'threads', 'discord', 'twitch', 'kick', 'patreon', 'spotify',
  'linkedin', 'snapchat', 'telegram', 'linktree', 'website', 'shop', 'email',
]

export const TASKS: Record<Task, { label: string; description: string; needsVideo: boolean }> = {
  titles: { label: 'Titles', description: 'Title variants scored by the rubric', needsVideo: true },
  description: { label: 'Description', description: 'Full description with hook, chapters, socials and hashtags', needsVideo: true },
  tags: { label: 'Tags', description: 'Greek + Greeklish + English tag set', needsVideo: true },
  thumbnail: { label: 'Thumbnail review', description: 'Vision critique + new concept + image prompt', needsVideo: true },
  thumbnail_image: { label: 'Thumbnail images', description: 'Generated thumbnails', needsVideo: true },
  links: { label: 'Links fix', description: 'Correct social links', needsVideo: true },
  full: { label: 'Full optimization', description: 'Titles, description, tags and thumbnail concept at once', needsVideo: true },
  quick: { label: '1-click check', description: '3 titles and 3 descriptions to pick from, learned from your earlier picks', needsVideo: true },
  channel_strategy: { label: 'Channel strategy', description: 'Diagnosis, priorities and a 30-day plan', needsVideo: false },
  outreach: { label: 'Outreach e-mail', description: 'Personal pitch based on the audit', needsVideo: false },
  shorts_metadata: { label: 'Shorts metadata', description: 'Title, description and tags for a Short', needsVideo: false },
  clips: { label: 'Clip planner', description: 'The built-in clip engine: picks the best moments and checks the cuts', needsVideo: false },
  judge: { label: 'Judge', description: 'A model ranks the answers', needsVideo: false },
  retention: { label: 'Retention review', description: 'Where viewers leave, and what to change in the next video', needsVideo: true },
  sponsor: { label: 'Sponsor pitch', description: 'A pitch to one brand from the real numbers, with the best place in the video', needsVideo: false },
  channel_brief: { label: 'Channel analysis page', description: 'Examples of better titles, a description and tags for the page that goes to a lead', needsVideo: false },
  brands: { label: 'Find sponsors', description: 'Reads public video descriptions and finds the brands that work with Greek channels', needsVideo: false },
}

export const AUDIT_CONTENT: Record<AuditContent, { label: string; noun: string; hint: string }> = {
  videos: { label: 'Videos', noun: 'long videos', hint: 'Long-form uploads only. Shorts and live streams are skipped.' },
  shorts: { label: 'Shorts', noun: 'Shorts', hint: 'Shorts only, scored with the Shorts rules.' },
  both: { label: 'Both', noun: 'uploads', hint: 'The newest uploads of both kinds, mixed by date.' },
}

/** "30 long videos", "12 Shorts", "30 uploads". */
export function contentCount(n: number, content?: AuditContent | ''): string {
  const k = content && content in AUDIT_CONTENT ? (content as AuditContent) : 'both'
  return `${n} ${AUDIT_CONTENT[k].noun}`
}

export const NICHE_COLORS = ['var(--s1)', 'var(--s2)', 'var(--s3)', 'var(--s4)', 'var(--s5)', 'var(--s7)']

/** Stable categorical color for a provider id (fixed order, never cycled by rank). */
const PROVIDER_ORDER = ['anthropic', 'openai', 'deepseek', 'gemini', 'claude-cli', 'codex-cli', 'gemini-cli', 'openrouter']
const SERIES = ['var(--s1)', 'var(--s2)', 'var(--s3)', 'var(--s4)', 'var(--s5)', 'var(--s7)', 'var(--s8)', 'var(--s6)']
export function providerColor(id: string): string {
  const i = PROVIDER_ORDER.indexOf(id)
  return i >= 0 ? SERIES[i] : 'var(--fg-3)'
}
