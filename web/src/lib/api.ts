// Typed client for the ViewForge REST API. Every endpoint of
// internal/api/routes.go has one function here.
import type * as T from './types'

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

async function request<R>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<R> {
  let res: Response
  try {
    res = await fetch(path, {
      method,
      headers: body !== undefined ? { 'Content-Type': body instanceof File ? 'application/octet-stream' : 'application/json' } : undefined,
      body: body instanceof File ? body : body !== undefined ? JSON.stringify(body) : undefined,
      credentials: 'same-origin',
      signal,
    })
  } catch (e) {
    if ((e as Error)?.name === 'AbortError') throw e
    // The browser reached no server: ViewForge is not running, or it restarts.
    throw new Error('ViewForge does not answer. If it does not come back in a minute, start ViewForge again, then try again.')
  }
  const text = await res.text()
  let data: any = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = text
    }
  }
  if (!res.ok) {
    const msg = (data && typeof data === 'object' && data.error) || res.statusText || 'Request failed'
    if (res.status === 401) window.dispatchEvent(new CustomEvent('kleos:unauthorized', { detail: msg }))
    throw new ApiError(res.status, msg)
  }
  return data as R
}

const get = <R>(p: string, signal?: AbortSignal) => request<R>('GET', p, undefined, signal)
const post = <R>(p: string, b: unknown = {}) => request<R>('POST', p, b)
const put = <R>(p: string, b: unknown) => request<R>('PUT', p, b)
const patch = <R>(p: string, b: unknown) => request<R>('PATCH', p, b)
const del = <R>(p: string) => request<R>('DELETE', p)

function qs(params: Record<string, string | number | boolean | undefined | null>): string {
  const u = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) {
    if (v === undefined || v === null || v === '') continue
    u.set(k, String(v))
  }
  const s = u.toString()
  return s ? `?${s}` : ''
}

export interface CreatorListParams {
  tracked?: boolean
  status?: string
  source?: string
  q?: string
  category?: string
  sort?: string
  limit?: number
}

export interface LeadParams {
  status?: string
  q?: string
  category?: string
  sort?: string
  minSubs?: number
  maxSubs?: number
  maxScore?: number
  weak?: string
  all?: boolean
  limit?: number
}

export interface AddCreatorInput {
  input: string
  tracked?: boolean
  status?: T.PipelineStatus
  category?: string
  labels?: string[]
  goals?: T.FixGoals
  audit?: boolean
  videos?: number
  content?: T.AuditContent
}

export interface PatchCreatorInput {
  sponsorOk?: boolean
  tracked?: boolean
  status?: T.PipelineStatus
  labels?: string[]
  notes?: string
  goals?: T.FixGoals
  socials?: T.SocialProfile
  category?: string
  ownerId?: number
  emails?: string[]
  /** all: true = everything (no limit). */
  agreement?: { all?: boolean; fields?: T.AgreementField[]; thumbAlerts?: boolean; note?: string }
}

export interface Draft {
  creatorId?: number
  videoId?: string
  title?: string
  description?: string
  tags?: string[]
  thumb?: T.ThumbMetrics
}

export interface GenerateInput {
  task: T.Task
  videoId?: string
  creatorId?: number
  targets?: T.AITarget[]
  language?: 'auto' | 'el' | 'en'
  tone?: string
  count?: number
  instructions?: string
  judge?: boolean
  /** Task thumbnail: review this design (data URL) instead of the live thumbnail. */
  image?: string
  /** With image: keep (light edit + text, default) or redesign. */
  imageMode?: 'keep' | 'redesign'
}

export interface ImagesInput {
  videoId?: string
  creatorId?: number
  provider: string
  model?: string
  prompt: string
  negativePrompt?: string
  /** Exact text the image must show (ViewForge adds the instruction). */
  text?: string
  textStyle?: string
  /** With a reference image: keep the picture (colors, contrast, text) or redesign it. */
  mode?: 'keep' | 'redesign'
  count?: number
  workflowId?: string
  seed?: number
  useThumbnail?: boolean
  reference?: string
  params?: Record<string, unknown>
}

export interface ClipsInput {
  videoId?: string
  creatorId?: number
  url?: string
  count?: number
  aspect?: string
  layout?: string
  pacing?: string
  captionPreset?: string
  titleCard?: boolean
  instructions?: string
  keyterms?: string[]
  fast?: boolean
  autoMetadata?: boolean
  target?: T.AITarget
}

export interface ApplyInput {
  fields: ('title' | 'description' | 'tags' | 'thumbnail')[]
  titleIndex?: number
  imageIndex?: number
  publish: boolean
}

export interface PublishInput {
  title?: string
  description?: string
  tags?: string[]
  image?: string
  suggestionId?: number
  publish?: boolean
}

export const api = {
  // auth & team
  health: () => get<{ ok: boolean; version: string; previous?: string }>('/api/health'),
  me: () => get<T.Me>('/api/auth/me'),
  login: (email: string, password: string) => post<{ user: T.User }>('/api/auth/login', { email, password }),
  logout: () => post<{ ok: boolean }>('/api/auth/logout'),
  users: () => get<T.User[]>('/api/team/users'),
  createUser: (u: { name: string; email: string; password: string; role: T.Role }) => post<T.User>('/api/team/users', u),
  updateUser: (id: number, u: { name?: string; role?: T.Role; password?: string }) => patch<T.User>(`/api/team/users/${id}`, u),
  deleteUser: (id: number) => del<{ ok: boolean }>(`/api/team/users/${id}`),
  tokens: () => get<T.APIToken[]>('/api/tokens'),
  createToken: (name: string) => post<{ token: string; info: T.APIToken }>('/api/tokens', { name }),
  deleteToken: (id: number) => del<{ ok: boolean }>(`/api/tokens/${id}`),

  // overview
  dashboard: () => get<T.Dashboard>('/api/dashboard'),
  activity: (p: { creatorId?: number; limit?: number } = {}) => get<T.Activity[]>(`/api/activity${qs(p)}`),
  jobs: (limit = 40) => get<T.Job[]>(`/api/jobs${qs({ limit })}`),
  job: (id: string) => get<T.Job>(`/api/jobs/${id}`),
  cancelJob: (id: string) => post<{ canceled: boolean }>(`/api/jobs/${id}/cancel`),
  search: (q: string, signal?: AbortSignal) => get<T.SearchResult>(`/api/search${qs({ q })}`, signal),

  // creators
  creators: (p: CreatorListParams = {}) =>
    get<T.Creator[]>(`/api/creators${qs({ ...p, tracked: p.tracked === undefined ? undefined : p.tracked ? 1 : 0 })}`),
  addCreator: (input: AddCreatorInput) => post<{ creator: T.Creator; existed: boolean; job?: T.Job }>('/api/creators', input),
  bulkCreators: (ids: number[], action: 'track' | 'untrack' | 'status' | 'delete' | 'audit', status?: T.PipelineStatus) =>
    post<{ ok: boolean; jobs: T.Job[] }>('/api/creators/bulk', { ids, action, status }),
  creator: (id: number) => get<T.Creator>(`/api/creators/${id}`),
  patchCreator: (id: number, p: PatchCreatorInput) => patch<T.Creator>(`/api/creators/${id}`, p),
  deleteCreator: (id: number) => del<{ ok: boolean }>(`/api/creators/${id}`),
  auditCreator: (id: number, plan: { maxVideos?: number; content?: T.AuditContent } = {}) => post<T.Job>(`/api/creators/${id}/audit`, plan),
  rescoreCreator: (id: number) => post<T.Creator>(`/api/creators/${id}/rescore`),
  creatorVideos: (id: number, p: { sort?: string; shorts?: 0 | 1; limit?: number; full?: 1 } = {}) =>
    get<T.Video[]>(`/api/creators/${id}/videos${qs(p)}`),
  creatorHistory: (id: number, days = 180) => get<T.Snapshot[]>(`/api/creators/${id}/history${qs({ days })}`),
  creatorKeywords: (id: number, limit = 60) => get<T.KeywordsResponse>(`/api/creators/${id}/keywords${qs({ limit })}`),
  creatorLinks: (id: number) => get<T.LinkReport>(`/api/creators/${id}/links`),
  fixLinksPreview: (id: number, lang?: 'el' | 'en' | 'auto') => post<T.LinkFix[]>(`/api/creators/${id}/links/fix-preview`, { lang }),
  checkLinks: (id: number) => post<T.Job>(`/api/creators/${id}/links/check`),
  creatorSuggestions: (id: number, task?: T.Task) => get<T.Suggestion[]>(`/api/creators/${id}/suggestions${qs({ task })}`),
  creatorChanges: (id: number) => get<T.Change[]>(`/api/creators/${id}/changes`),
  briefs: (creatorId: number) => get<T.Brief[]>(`/api/creators/${creatorId}/briefs`),
  createBrief: (
    creatorId: number,
    b: { videoIds?: string[]; count?: number; target?: T.AITarget; language?: 'auto' | 'el' | 'en'; instructions?: string } = {},
  ) => post<{ brief: T.Brief; job: T.Job }>(`/api/creators/${creatorId}/briefs`, b),
  brief: (id: number) => get<T.Brief>(`/api/briefs/${id}`),
  deleteBrief: (id: number) => del<{ ok: boolean }>(`/api/briefs/${id}`),
  relinkBrief: (id: number) => post<{ brief: T.Brief; changes: number }>(`/api/briefs/${id}/relink`),
  briefUrl: (id: number, lang?: 'el' | 'en', download = false) =>
    `/api/briefs/${id}/view${qs({ lang, download: download ? 1 : undefined })}`,
  reportUrl: (id: number, lang?: 'el' | 'en', download = false) =>
    `/api/creators/${id}/report${qs({ lang, download: download ? 1 : undefined })}`,

  // videos & scoring
  video: (id: string) => get<T.VideoDetail>(`/api/videos/${id}`),
  refreshVideo: (id: string) => post<T.Job>(`/api/videos/${id}/refresh`),
  reviewThumbnail: (id: string, target?: T.AITarget) => post<T.Job>(`/api/videos/${id}/thumb-review`, { target }),
  reviewCreatorThumbnails: (id: number, p: { target?: T.AITarget; force?: boolean; limit?: number } = {}) =>
    post<T.Job>(`/api/creators/${id}/thumb-review`, p),
  /** The studio's copy of the live thumbnail. Pass video.thumb?.analyzedAt so the
   *  address changes with every new picture (the browser keeps old ones). */
  thumbnailUrl: (id: string, version?: string) =>
    `/api/videos/${id}/thumbnail${version ? `?v=${encodeURIComponent(version)}` : ''}`,
  publish: (id: string, p: PublishInput) => post<{ published: boolean; changes: T.Change[] }>(`/api/videos/${id}/publish`, p),
  recordChange: (id: string, field: T.Change['field'], newValue: string, suggestionId?: number) =>
    post<T.Change>(`/api/videos/${id}/changes`, { field, newValue, suggestionId }),
  scorePreview: (d: Draft) => post<T.VideoScores>('/api/score/preview', d),
  uploadImage: (dataUrl: string) =>
    post<{ file: string; url: string; width: number; height: number; metrics?: T.ThumbMetrics; score?: T.ElementScore }>('/api/media/upload', { image: dataUrl }),
  scoreImage: (dataUrl: string) => post<{ metrics: T.ThumbMetrics; score: T.ElementScore }>('/api/score/image', { image: dataUrl }),
  methodology: () =>
    get<{ rules: T.Rule[]; weights: T.Settings['weights']; defaultWeights: T.Settings['weights']; version: number }>('/api/methodology'),

  // suggestions
  suggestions: (p: { videoId?: string; creatorId?: number; batchId?: string; task?: string; status?: string; limit?: number } = {}) =>
    get<T.Suggestion[]>(`/api/suggestions${qs(p)}`),
  createSuggestion: (s: { videoId?: string; creatorId?: number; task: T.Task; provider?: string; model?: string; mode?: string; content: T.SuggestionContent }) =>
    post<T.Suggestion>('/api/suggestions', s),
  patchSuggestion: (id: number, p: { status?: T.SuggestionStatus; rating?: number; content?: T.SuggestionContent }) =>
    patch<T.Suggestion>(`/api/suggestions/${id}`, p),
  deleteSuggestion: (id: number) => del<{ ok: boolean }>(`/api/suggestions/${id}`),
  applySuggestion: (id: number, p: ApplyInput) => post<{ published: boolean; changes: T.Change[] }>(`/api/suggestions/${id}/apply`, p),

  // AI
  providers: () => get<T.AIProvider[]>('/api/ai/providers'),
  configureProvider: (id: string, cfg: T.AIProviderConfig) => put<T.AIProvider>(`/api/ai/providers/${id}`, cfg),
  testProvider: (id: string) => post<T.TestResult>(`/api/ai/providers/${id}/test`),
  providerModels: (id: string) => get<string[]>(`/api/ai/providers/${id}/models`),
  detectProviders: () => post<T.AIProvider[]>('/api/ai/detect'),
  generate: (g: GenerateInput) => post<T.Job>('/api/ai/generate', g),
  /** What the agency picked before (learned from published AI options). */
  alerts: () => get<{ alerts: T.Alert[]; open: number; channels: T.AlertChannel[] }>('/api/alerts'),
  alertStatus: (id: string, status: T.Alert['status'], days?: number) => post<{ ok: boolean }>('/api/alerts/status', { id, status, days }),
  tagRanks: (videoId: string) => get<{ tags: T.TagRankRow[]; checkedTags: number }>(`/api/videos/${videoId}/tag-ranks`),
  checkTagRanks: (videoId: string) => post<T.Job>(`/api/videos/${videoId}/tag-ranks`, {}),
  aiTaste: (creatorId?: number) =>
    get<{ picks: number; ownPicks: number; titleAngles: Record<string, number>; descAngles: Record<string, number> }>(
      `/api/ai/taste${creatorId ? `?creatorId=${creatorId}` : ''}`,
    ),
  chat: (c: { target?: T.AITarget; prompt: string; history?: { role: 'user' | 'assistant'; text: string }[]; creatorId?: number; videoId?: string }) =>
    post<{ text: string; provider: string; model: string; mode: string; inTokens: number; outTokens: number; costUsd: number; latencyMs: number }>('/api/ai/chat', c),
  usage: (days = 30) => get<T.UsageResponse>(`/api/ai/usage${qs({ days })}`),
  arena: (task?: string) => get<T.ArenaRow[]>(`/api/ai/arena${qs({ task })}`),

  // creative
  generateImages: (i: ImagesInput) => post<T.Job>('/api/creative/images', i),
  comfyStatus: () => get<T.ComfyStatus>('/api/comfy/status'),
  comfyWorkflows: () => get<T.ComfyWorkflow[]>('/api/comfy/workflows'),
  saveComfyWorkflow: (w: { name: string; kind: 'image' | 'video'; description?: string; workflow: string }) =>
    post<T.ComfyWorkflow>('/api/comfy/workflows', w),
  deleteComfyWorkflow: (id: string) => del<{ ok: boolean }>(`/api/comfy/workflows/${id}`),
  runComfy: (r: { workflowId: string; inputs: Record<string, unknown>; videoId?: string; creatorId?: number }) =>
    post<T.Job>('/api/comfy/run', r),
  clipsStatus: () => get<T.ClipsStatus>('/api/clips/status'),
  clipEngine: () => get<T.ClipEngineStatus>('/api/clipengine'),
  clipRating: (clipId: string) => get<{ report: T.ShortsReport; features: Record<string, unknown> }>(`/api/clips/rating/${clipId}`),
  clipReview: (clipId: string, target?: T.AITarget) => post<T.Job>(`/api/clips/review/${clipId}`, { target }),
  makeTrailer: (clipJobId: string) => post<T.Job>(`/api/clips/jobs/${encodeURIComponent(clipJobId)}/trailer`, {}),
  trailerUrl: (clipJobId: string, o: { download?: boolean; v?: string } = {}) =>
    `/api/clips/jobs/${encodeURIComponent(clipJobId)}/trailer.mp4${qs({ download: o.download ? 1 : undefined, v: o.v })}`,
  clipDeliveryUrl: (clipJobId: string, clipIds: string[] = [], lang: 'el' | 'en' = 'el') =>
    `/api/clips/jobs/${encodeURIComponent(clipJobId)}/delivery.zip${qs({ clips: clipIds.length ? clipIds.join(',') : undefined, lang })}`,
  shortsMethodology: () =>
    get<{ rules: T.ShortsRule[]; aiQuestions: { id: string; text: string; measures: string }[]; weights: Record<string, number>; elements: string[]; blend: string; version: number }>('/api/shorts/methodology'),
  /** Built-in clip engine paths through the studio (editor): clips/{id}/project, source.mp4, render … */
  clipEngineUrl: (path: string) => `/api/clipengine/x/${path.replace(/^\/+/, '')}`,
  creatorPerformance: (id: number, days = 28) => get<T.CreatorPerformance>(`/api/creators/${id}/performance?days=${days}`),
  videoPerformance: (id: string, retention = false) => get<T.VideoPerformance>(`/api/videos/${encodeURIComponent(id)}/performance${retention ? '?retention=1' : ''}`),
  /** The .zip or .csv of YouTube Studio, sent as it is. */
  importStudioStats: (id: number, file: File) => request<{ videos: number; skipped: number }>('POST', `/api/creators/${id}/studio-stats`, file),
  videoRetention: (id: string) => get<T.VideoRetention>(`/api/videos/${encodeURIComponent(id)}/retention`),
  retentionReview: (id: string) => post<T.Job>(`/api/videos/${encodeURIComponent(id)}/retention-review`, {}),
  resultsReportUrl: (id: number, month: string, lang?: 'el' | 'en') => `/api/creators/${id}/results${qs({ month, lang, format: 'pdf' })}`,
  mediaKitUrl: (id: number, lang?: 'el' | 'en') => `/api/creators/${id}/media-kit${qs({ lang, format: 'pdf' })}`,
  sponsorChannels: () => get<T.SponsorChannel[]>('/api/sponsors'),
  pitchPages: (creatorId: number) => get<T.PitchPage[]>(`/api/creators/${creatorId}/pitch-pages`),
  createPitchPage: (creatorId: number, o: { lang: 'el' | 'en'; offer: string; publish: boolean; retention?: boolean; clipJobId?: string; shortsUrl?: string }) => post<T.Job>(`/api/creators/${creatorId}/pitch-page`, o),
  bulkPitchPages: (o: { ids: number[]; lang: 'el' | 'en'; offer: string; publish: boolean; retention?: boolean }) => post<T.Job>('/api/pitch-pages/bulk', o),
  pitchPageUrl: (id: number, o: { download?: boolean; pdf?: boolean } = {}) =>
    `/api/pitch-pages/${id}/view${qs({ download: o.download ? 1 : undefined, format: o.pdf ? 'pdf' : undefined })}`,
  deletePitchPage: (id: number) => del<{ ok: boolean }>(`/api/pitch-pages/${id}`),
  sponsorPreview: (creatorId: number) => get<T.SponsorPreview>(`/api/creators/${creatorId}/sponsor-preview`),
  brands: () => get<T.Brand[]>('/api/brands'),
  scanBrands: (o: { maxChannels?: number; niche?: string; again?: boolean }) => post<T.Job>('/api/brands/scan', o),
  addBrand: (b: { name: string; website?: string; category?: string; greek?: boolean }) => post<T.Brand>('/api/brands', b),
  patchBrand: (id: number, p: Partial<T.Brand>) => patch<T.Brand>(`/api/brands/${id}`, p),
  deleteBrand: (id: number) => del<{ ok: boolean }>(`/api/brands/${id}`),
  findBrandContact: (id: number) => post<T.Brand>(`/api/brands/${id}/contact`, {}),
  sponsorPitches: (id: number) => get<T.SponsorPitch[]>(`/api/creators/${id}/sponsor-pitches`),
  createSponsorPitch: (id: number, b: { brand: string; product: string; website?: string; goal?: string; lang: 'el' | 'en'; cpm?: number }) => post<T.Job>(`/api/creators/${id}/sponsor-pitch`, b),
  deleteSponsorPitch: (id: number) => del<{ ok: boolean }>(`/api/sponsor-pitches/${id}`),
  channelLinks: () => get<T.ChannelLink[]>('/api/links'),
  creatorLink: (id: number) => get<T.CreatorLinkInfo>(`/api/creators/${id}/link`),
  publishCreatorLink: (id: number) => post<T.CreatorLinkInfo>(`/api/creators/${id}/link`, {}),
  deleteCreatorLink: (id: number) => del<T.CreatorLinkInfo>(`/api/creators/${id}/link`),
  cloudCheck: () => post<{ ok: boolean }>('/api/cloud/check', {}),
  cloudSetupCode: () => get<{ code: string }>('/api/cloud/setup-code'),
  cloudSetup: (code: string) => post<T.Settings>('/api/cloud/setup', { code }),
  creatorAppUrl: (id: number, download = false) => `/api/creators/${id}/app${qs({ download: download ? 1 : undefined })}`,
  syncPerformance: (channelId?: string) => post<{ jobs: T.Job[] }>('/api/performance/sync', { channelId }),
  installClipEngine: (p: { gpu: boolean }) => post<T.Job>('/api/clipengine/install', p),
  startClipEngine: () => post<T.ClipEngineStatus>('/api/clipengine/start', {}),
  stopClipEngine: () => post<T.ClipEngineStatus>('/api/clipengine/stop', {}),
  removeClipEngine: (keepClips = true) => post<T.ClipEngineStatus>('/api/clipengine/remove', { keepClips }),
  clipEngineLog: () => get<{ engine: string; install: string }>('/api/clipengine/log?lines=300'),
  clipJobs: (creatorId?: number) => get<T.ClipJob[]>(`/api/clips/jobs${qs({ creatorId })}`),
  clipJob: (id: string) => get<T.ClipJob>(`/api/clips/jobs/${id}`),
  startClips: (c: ClipsInput) => post<{ clipJob: T.ClipJob; job: T.Job }>('/api/clips/jobs', c),
  clipFileUrl: (clipId: string) => `/api/clips/file/${clipId}`,
  clipThumbUrl: (clipId: string) => `/api/clips/thumb/${clipId}`,

  // discovery & leads
  niches: () => get<T.Niche[]>('/api/discovery/niches'),
  runDiscovery: (p: Partial<T.DiscoveryParams>) => post<{ run: T.DiscoveryRun; job: T.Job }>('/api/discovery/run', p),
  discoveryRuns: () => get<T.DiscoveryRun[]>('/api/discovery/runs'),
  discoveryRun: (id: number) => get<{ run: T.DiscoveryRun; creators: T.Creator[] }>(`/api/discovery/runs/${id}`),
  exportCsvUrl: (scope: 'leads' | 'workspace' | 'all' = 'leads') => `/api/export/creators.csv${qs({ scope })}`,
  leads: (p: LeadParams = {}) => get<T.Creator[]>(`/api/leads${qs({ ...p, all: p.all ? 1 : undefined })}`),

  // settings & system
  settings: () => get<T.Settings>('/api/settings'),
  saveSettings: (s: Partial<T.Settings>) => put<T.Settings>('/api/settings', s),
  system: () => get<T.SystemInfo>('/api/system'),
  backupUrl: () => '/api/system/backup',
  checkUpdate: (cached = false) => get<T.UpdateInfo>(`/api/system/update${qs({ cached: cached ? 1 : undefined })}`),
  installUpdate: () => post<{ installed: string; restarting: boolean }>('/api/system/update'),
  integrations: () => get<T.Integrations>('/api/integrations'),

  // publishing
  ytAccounts: () => get<T.YouTubeAccount[]>('/api/youtube/accounts'),
  youtubeDrafts: () =>
    get<{ channelId: string; channelName: string; videos: T.Video[]; inStudio: string[]; error?: string }[]>('/api/youtube/drafts'),
  importVideo: (url: string) => post<{ video: T.Video; connected: boolean }>('/api/videos/import', { url }),
  setVisibility: (id: string, privacy: 'public' | 'unlisted' | 'private', publishAt?: string) =>
    post<T.Video>(`/api/videos/${encodeURIComponent(id)}/visibility`, { privacy, publishAt }),
  ytDisconnect: (id: number) => del<{ ok: boolean }>(`/api/youtube/accounts/${id}`),
  ytConnectUrl: () => '/api/youtube/oauth/start',
  ytInvites: () => get<T.YouTubeInvite[]>('/api/youtube/invites'),
  createInvite: (i: { creatorId?: number; lang: 'el' | 'en' }) =>
    post<{ invite: T.YouTubeInvite; link: string; message: string }>('/api/youtube/invites', i),
  completeInvite: (code: string) =>
    post<{ account: T.YouTubeAccount; invite: T.YouTubeInvite; allScopes: boolean }>('/api/youtube/invites/complete', { code }),
  deleteInvite: (id: string) => del<{ ok: boolean }>(`/api/youtube/invites/${encodeURIComponent(id)}`),

  // thumbnail benchmark vs top creators
  videoBenchmark: (id: string) => get<T.BenchmarkReport>(`/api/videos/${id}/benchmark`),
  rebuildBenchmark: (body: { groups?: { id: string; label?: string; channels: string[] }[]; perChannel?: number; merge?: boolean } = {}) =>
    post<T.Job>('/api/benchmark/rebuild', body),
}

export type Api = typeof api
