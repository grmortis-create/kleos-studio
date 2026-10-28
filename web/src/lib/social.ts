// Instagram + TikTok (internal/social, internal/api/social.go): types and the
// API calls of the Social tab and the Social settings card.
import { ApiError } from './api'
import type { Band, Check, Impact, Job, Settings } from './types'

export type SocialPlatform = 'instagram' | 'tiktok'
export type SocialSource = 'oauth' | 'discovery' | 'import' | 'manual'
export type PostKind = 'reel' | 'video' | 'carousel' | 'image' | 'story'
export type AccountType = 'business' | 'creator' | 'personal' | ''
export type SocialElement = 'profile' | 'bio' | 'links' | 'caption' | 'hashtags' | 'format' | 'cadence' | 'engagement' | 'consistency'

export const SOCIAL_PLATFORMS: SocialPlatform[] = ['instagram', 'tiktok']

export interface SocialElementScore {
  element: SocialElement
  score: number
  available: boolean
  grade: string
  band: Band | ''
  summary: string
  checks: Check[] | null
}

export interface AccountInsights {
  days: number
  since: string
  until: string
  reach: number
  views: number
  accountsEngaged: number
  totalInteractions: number
}

export interface SocialAccount {
  creatorId: number
  platform: SocialPlatform
  platformId?: string
  handle: string
  displayName: string
  bio: string
  website: string
  avatarUrl: string
  hasPhoto?: boolean
  profileUrl: string
  followers: number
  following: number
  posts: number
  likes?: number
  verified: boolean
  accountType?: AccountType
  source: SocialSource
  connected: boolean
  tokenExpiresAt?: string
  insights?: AccountInsights
  manual?: string[]
  lastError?: string
  fetchedAt: string
  updatedAt: string
}

export interface SocialPost {
  id: string
  platform: SocialPlatform
  kind: PostKind
  caption: string
  noCaption?: boolean
  permalink?: string
  coverUrl?: string
  durationSec?: number
  width?: number
  height?: number
  sizeFromCover?: boolean
  postedAt: string
  views: number
  reach: number
  likes: number
  comments: number
  shares: number
  saves: number
  avgWatchSec?: number
  totalWatchSec?: number
  hasCounts: boolean
  hasInsights: boolean
  source: SocialSource
  fetchedAt: string
}

export interface SourceRef {
  title: string
  url: string
}

export interface SocialFix {
  ruleId: string
  element: SocialElement
  label: string
  impact: Impact
  status: 'fail' | 'warn'
  detail?: string
  fix: string
  lost: number
  posts?: number
  of?: number
  sources: SourceRef[]
}

export interface PostScore {
  overall: number
  band: Band | ''
  caption: SocialElementScore
  hashtags: SocialElementScore
  format: SocialElementScore
}

export interface SocialReport {
  platform: SocialPlatform
  overall: number
  band: Band
  grade: string
  elements: SocialElementScore[]
  fixes: SocialFix[]
  posts: Record<string, PostScore>
  postsScored: number
  topics: string[]
  version: number
}

export interface SocialPlatformView {
  account: SocialAccount | null
  posts: SocialPost[]
  report: SocialReport | null
}

export interface SocialAppStatus {
  configured: boolean
  redirectUri: string
  callback: string
  viaRelay: boolean
  note?: string
}

export interface SocialStatus {
  instagram: SocialAppStatus
  tiktok: SocialAppStatus
  discovery: {
    app: SocialAppStatus
    connected: boolean
    account?: { igUsername: string; igUserId: string; pageName: string; connectedAt: string; expiresAt?: string | null }
  }
  relayUrl: string
  limits: {
    instagram: { bio: number; caption: number; hashtags: number; links: number }
    tiktok: { bio: number; caption: number; captionApp: number; hashtags: number; nickname: number }
  }
  importMaxBytes: number
}

export interface SocialPayload {
  creatorId: number
  platforms: Record<SocialPlatform, SocialPlatformView>
  status: SocialStatus
  platform?: SocialPlatform
  posts?: number
  warnings?: string[]
}

export interface SocialRule {
  id: string
  element: SocialElement
  label: string
  impact: Impact
  weight: number
  rationale: string
  pass: string
  fix?: string
  sources: SourceRef[]
  platform: SocialPlatform | 'both'
}

export interface BioOption {
  bio: string
  name?: string
  why?: string
  chars: number
  score: SocialElementScore
  profile: SocialElementScore
  scoreBefore: number
  overLimit: boolean
}

export interface CaptionOption {
  caption: string
  text: string
  hashtags: string[]
  why?: string
  chars: number
  score: number
  captionScore: SocialElementScore
  hashtagScore: SocialElementScore
  scoreBefore: number
  overLimit: boolean
}

export interface RewriteResult {
  target: 'bio' | 'caption'
  platform: SocialPlatform
  postId?: string
  provider: string
  model: string
  scoreBefore: number
  options: BioOption[] | CaptionOption[]
}

export interface SocialPostEdit {
  id?: string
  caption?: string
  kind?: Exclude<PostKind, 'story'>
  postedAt?: string
  permalink?: string
  durationSec?: number
  likes?: number
  comments?: number
  views?: number
}

export interface SocialPatch {
  handle?: string
  displayName?: string
  bio?: string
  website?: string
  followers?: number
  following?: number
  postsCount?: number
  accountType?: AccountType
  hasPhoto?: boolean
  posts?: SocialPostEdit[]
  deletePosts?: string[]
}

/** Social fields of the studio settings (secrets come back masked). */
export interface SocialSettings {
  instagramAppId: string
  instagramAppSecret: string
  facebookAppId: string
  facebookAppSecret: string
  tiktokClientKey: string
  tiktokClientSecret: string
  socialRedirectUrl: string
  hasInstagramApp: boolean
  hasFacebookApp: boolean
  hasTiktokApp: boolean
}

export type SettingsWithSocial = Settings & Partial<SocialSettings>

async function request<R>(method: string, path: string, body?: unknown): Promise<R> {
  const res = await fetch(path, {
    method,
    headers: body !== undefined ? { 'Content-Type': 'application/json' } : undefined,
    body: body !== undefined ? JSON.stringify(body) : undefined,
    credentials: 'same-origin',
  })
  return parse<R>(res.status, res.statusText, await res.text())
}

function parse<R>(status: number, statusText: string, text: string): R {
  let data: any = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = text
    }
  }
  if (status < 200 || status >= 300) {
    const msg = (data && typeof data === 'object' && data.error) || statusText || 'Request failed'
    if (status === 401) window.dispatchEvent(new CustomEvent('kleos:unauthorized', { detail: msg }))
    throw new ApiError(status, msg)
  }
  return data as R
}

/** Multipart upload with progress (0-1). */
function upload<R>(path: string, form: FormData, onProgress?: (p: number) => void): Promise<R> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('POST', path)
    xhr.withCredentials = true
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) onProgress?.(e.loaded / e.total)
    }
    xhr.onload = () => {
      try {
        resolve(parse<R>(xhr.status, xhr.statusText, xhr.responseText))
      } catch (e) {
        reject(e)
      }
    }
    xhr.onerror = () => reject(new ApiError(0, 'The upload failed - check the connection to the studio'))
    xhr.send(form)
  })
}

const base = (id: number) => `/api/creators/${id}/social`

export const socialApi = {
  status: () => request<SocialStatus>('GET', '/api/social/status'),
  methodology: () => request<{ rules: SocialRule[]; weights: Record<SocialElement, number>; elements: SocialElement[]; version: number }>('GET', '/api/social/methodology'),
  creator: (id: number) => request<SocialPayload>('GET', base(id)),
  discover: (id: number, handle: string) => request<SocialPayload>('POST', `${base(id)}/discover`, { platform: 'instagram', handle }),
  importFile: (id: number, file: File, platform?: SocialPlatform, onProgress?: (p: number) => void) => {
    const form = new FormData()
    form.append('file', file)
    if (platform) form.append('platform', platform)
    return upload<SocialPayload>(`${base(id)}/import`, form, onProgress)
  },
  patch: (id: number, platform: SocialPlatform, body: SocialPatch) => request<SocialPayload>('PATCH', `${base(id)}/${platform}`, body),
  refresh: (id: number, platform: SocialPlatform) => request<Job>('POST', `${base(id)}/${platform}/refresh`, {}),
  rewrite: (id: number, platform: SocialPlatform, body: { target: 'bio' | 'caption'; postId?: string; language?: 'auto' | 'el' | 'en'; instructions?: string; count?: number }) =>
    request<Job>('POST', `${base(id)}/${platform}/rewrite`, body),
  disconnect: (id: number, platform: SocialPlatform, purge = false) => request<SocialPayload>('DELETE', `${base(id)}/${platform}${purge ? '?purge=1' : ''}`),
  disconnectDiscovery: () => request<{ ok: boolean }>('DELETE', '/api/social/discovery'),
  saveSettings: (patch: Partial<SocialSettings>) => request<SettingsWithSocial>('PUT', '/api/settings', patch),
  /** Browser navigation target that starts a sign-in (the server redirects to Instagram / TikTok / Facebook). */
  connectUrl: (platform: SocialPlatform | 'facebook', creatorId?: number, back?: string) => {
    const q = new URLSearchParams()
    if (creatorId) q.set('creatorId', String(creatorId))
    if (back) q.set('back', back)
    return `/api/social/oauth/${platform}/start?${q.toString()}`
  },
}
