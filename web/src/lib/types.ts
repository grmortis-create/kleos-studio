// Mirror of internal/model/model.go (Go JSON field names). Keep in sync.

export type Element = 'title' | 'thumbnail' | 'description' | 'tags' | 'links' | 'channel'
export type VideoElement = Exclude<Element, 'channel'>
export type Band = 'good' | 'warning' | 'serious' | 'critical'
export type CheckStatus = 'pass' | 'warn' | 'fail' | 'info'
export type Impact = 'high' | 'medium' | 'low'

export interface Check {
  id: string
  label: string
  status: CheckStatus
  impact: Impact
  detail?: string
  fix?: string
  points: number
  max: number
}

export interface ElementScore {
  element: Element
  score: number
  available: boolean
  grade: string
  band: Band
  summary: string
  checks: Check[] | null
}

export interface VideoScores {
  overall: number
  band: Band
  title: ElementScore
  description: ElementScore
  tags: ElementScore
  thumbnail: ElementScore
  links: ElementScore
  version: number
}

export interface IssueAgg {
  checkId: string
  element: Element
  label: string
  impact: Impact
  count: number
  total: number
  fix: string
}

/** Which uploads an audit or a Radar scan reads. */
export type AuditContent = 'videos' | 'shorts' | 'both'

export interface ChannelScores {
  overall: number
  band: Band
  title: number
  description: number
  tags: number
  thumbnail: number
  links: number
  channel: number
  channelElement: ElementScore
  videosAnalyzed: number
  /** What the last audit read. Missing for audits made before the choice existed. */
  content?: AuditContent
  issueCount: number
  topIssues: IssueAgg[]
  distribution: number[]
}

export interface Source {
  title: string
  url: string
}

export interface Rule {
  id: string
  element: Element
  label: string
  impact: Impact
  weight: number
  rationale: string
  pass: string
  fix?: string
  sources: Source[]
}

export type Platform =
  | 'instagram' | 'tiktok' | 'facebook' | 'x' | 'threads' | 'youtube' | 'discord' | 'twitch' | 'kick'
  | 'patreon' | 'spotify' | 'linkedin' | 'snapchat' | 'pinterest' | 'telegram' | 'whatsapp' | 'linktree'
  | 'email' | 'website' | 'shop' | 'other'

export interface SocialLink {
  platform: Platform | string
  url: string
  handle?: string
  label?: string
  source: 'about' | 'description' | 'manual' | 'ai' | string
}

export type SocialProfile = Record<string, string>

export interface LinkHealth {
  url: string
  status: number
  ok: boolean
  finalUrl?: string
  redirects: number
  error?: string
  responseMs: number
  checkedAt: string
}

export interface Box { x: number; y: number; w: number; h: number }

export interface ThumbMetrics {
  url: string
  variant: string
  width: number
  height: number
  aspectRatio: number
  customLikely: boolean
  customKnown?: boolean
  frameDistance?: number
  brightness: number
  contrast: number
  colorfulness: number
  saturation: number
  sharpness: number
  edgeDensity: number
  entropy: number
  clutter: number
  textCoverage: number
  textBoxes?: Box[]
  faceCount: number
  faceArea: number
  faces?: Box[]
  subjectFocus: number
  mobileContrast: number
  dominantColors: string[]
  dhash: string
  analyzedAt: string
}

export type PipelineStatus = 'lead' | 'contacted' | 'negotiating' | 'client' | 'paused' | 'lost'

export interface FixGoals {
  titles: boolean
  descriptions: boolean
  tags: boolean
  thumbnails: boolean
  links: boolean
  channel: boolean
  priority: 'low' | 'normal' | 'high' | 'urgent'
  deadline?: string
  notes?: string
}

/** What the agency may change on a creator's channel (none = everything). */
export interface Agreement {
  fields: AgreementField[]
  /** Tell the creator about a low thumbnail CTR (when the agency does not change thumbnails). */
  thumbAlerts: boolean
  note?: string
}
export type AgreementField = 'title' | 'description' | 'tags' | 'thumbnail'

/** Something that needs attention, from the real YouTube data of one channel. */
export interface Alert {
  id: string
  kind: 'low_ctr' | 'ctr_drop' | 'ab_test' | 'revival'
  severity: 'high' | 'medium' | 'low'
  creatorId: number
  creatorName: string
  videoId: string
  title: string
  thumbnail?: string
  ctr: number
  impressions: number
  reference: number
  refLabel: string
  from: string
  to: string
  action: 'fix_thumbnail' | 'tell_creator' | 'report'
  message?: string
  status: 'open' | 'done' | 'dismissed'
  /** Old video revival only. */
  ageDays?: number
  extraClicks?: number
}

export interface AlertChannel {
  creatorId: number
  creatorName: string
  channelName: string
  lastDay: string
  hasReach: boolean
  agreement?: Agreement
  sponsorOk?: boolean
}

export interface TagRankRow {
  tag: string
  rank: number
  prev: number
  day: string
  history: { day: string; rank: number }[]
}

export interface Creator {
  id: number
  /** What the agency may change (missing = everything). */
  agreement?: Agreement
  channelId: string
  handle: string
  title: string
  description: string
  country: string
  language: 'el' | 'en' | 'mixed' | 'other' | string
  greekRatio: number
  avatarUrl: string
  bannerUrl: string
  subscribers: number
  totalViews: number
  videoCount: number
  joinedAt?: string
  keywords: string[]
  links: SocialLink[]
  emails: string[]
  category: string
  tracked: boolean
  source: string
  status: PipelineStatus
  labels: string[]
  notes: string
  goals: FixGoals
  socials: SocialProfile
  scores: ChannelScores
  opportunity: number
  uploadsPerWeek: number
  lastUploadAt?: string
  medianViews: number
  ownerId: number
  /** Remembered audit plan for this creator ('' / 0 = studio default). */
  auditContent?: AuditContent | ''
  auditVideos?: number
  lastAuditAt?: string
  createdAt: string
  updatedAt: string
}

export interface Video {
  id: string
  creatorId: number
  channelId: string
  title: string
  description: string
  tags: string[]
  tagsKnown: boolean
  publishedAt: string
  durationSec: number
  isShort: boolean
  isLive: boolean
  views: number
  likes: number
  comments: number
  thumbnailUrl: string
  categoryId: string
  defaultLanguage: string
  audioLanguage: string
  hasCaptions: boolean
  madeForKids: boolean
  scores?: VideoScores
  thumb?: ThumbMetrics
  thumbReview?: ThumbReview
  performance: number
  engagementRate: number
  fetchedAt: string
  analyzedAt?: string
  /** public | unlisted | private (empty = unknown, public for audited uploads). */
  privacy?: 'public' | 'unlisted' | 'private' | ''
  /** Scheduled publish time of a private video. */
  publishAt?: string
}

export interface Snapshot {
  creatorId: number
  at: string
  subscribers: number
  totalViews: number
  videoCount: number
  overall: number
  title: number
  description: number
  tags: number
  thumbnail: number
  links: number
  channel: number
}

export interface KeywordStat {
  term: string
  count: number
  videos: number
  inTitle: number
  inTags: number
  inDesc: number
  avgPerf: number
}

export type Task =
  | 'titles' | 'description' | 'tags' | 'thumbnail' | 'thumbnail_image' | 'links' | 'full' | 'quick'
  | 'channel_strategy' | 'outreach' | 'shorts_metadata' | 'judge' | 'clips' | 'retention' | 'sponsor' | 'brands' | 'channel_brief'

export interface TitleIdea { text: string; angle?: string; why?: string; score: number }

/** One description option of the 1-click check. */
export interface DescriptionIdea { text: string; angle?: string; why?: string; score: number }

export interface ThumbnailIdea {
  critique?: string
  strengths?: string[]
  problems?: string[]
  concept?: string
  /** highlights | tutorial | review | reaction | vlog | challenge | gaming | ... */
  videoType?: string
  textOverlay?: string
  /** Text options for the image, best first. */
  textOptions?: { text: string; why?: string }[]
  /** How the text looks in the image. */
  textStyle?: string
  composition?: string
  colors?: string
  emotion?: string
  prompt?: string
  aiScore?: number
}

export interface GeneratedImage {
  file: string
  url: string
  width: number
  height: number
  provider: string
  model: string
  prompt: string
  /** The text the image was asked to show, and its style. */
  text?: string
  textStyle?: string
  metrics?: ThumbMetrics
  score: number
}

export interface SuggestionContent {
  titles?: TitleIdea[]
  description?: string
  /** 1-click check: the description options, best first. */
  descriptions?: DescriptionIdea[]
  tags?: string[]
  hashtags?: string[]
  thumbnail?: ThumbnailIdea
  links?: SocialLink[]
  images?: GeneratedImage[]
  subject?: string
  text?: string
  rationale?: string
  raw?: string
}

export type SuggestionStatus = 'draft' | 'approved' | 'applied' | 'rejected'

export interface Suggestion {
  id: number
  creatorId: number
  videoId?: string
  task: Task
  provider: string
  model: string
  mode: 'api' | 'cli' | 'mcp' | 'manual' | 'image' | string
  content: SuggestionContent
  scoreBefore: number
  scoreAfter: number
  status: SuggestionStatus
  rating: number
  costUsd: number
  latencyMs: number
  batchId?: string
  createdBy: string
  createdAt: string
}

export type ProviderKind = 'api' | 'cli' | 'image' | 'local'
export type ProviderStatus = 'ready' | 'missing_key' | 'not_installed' | 'offline' | 'error' | 'disabled'

export interface AIProvider {
  id: string
  name: string
  /** Free tier and its limits ("" or missing = paid only). */
  free?: string
  vendor: string
  kind: ProviderKind
  description: string
  enabled: boolean
  hasKey: boolean
  keyHint?: string
  needsKey: boolean
  baseUrl?: string
  defaultModel: string
  models: string[] | null
  capabilities: string[] | null
  installed: boolean
  version?: string
  path?: string
  status: ProviderStatus
  statusText?: string
  lastTestAt?: string
  lastTestOk: boolean
  lastTestMs: number
  docsUrl?: string
  keyUrl?: string
}

export interface AIProviderConfig {
  id?: string
  enabled: boolean
  apiKey?: string
  baseUrl?: string
  defaultModel?: string
  command?: string
  extra?: Record<string, string>
}

export interface AITarget { provider: string; model?: string }

export interface AIUsageEvent {
  id: number
  at: string
  provider: string
  model: string
  task: string
  mode: string
  inTokens: number
  outTokens: number
  costUsd: number
  latencyMs: number
  ok: boolean
  error?: string
  user?: string
}

export type JobStatus = 'queued' | 'running' | 'done' | 'error' | 'canceled'

export interface Job {
  id: string
  type: string
  title: string
  status: JobStatus
  progress: number
  message: string
  creatorId?: number
  videoId?: string
  result?: any
  error?: string
  createdBy?: string
  createdAt: string
  startedAt?: string
  finishedAt?: string
}

export interface Activity {
  id: number
  at: string
  user: string
  kind: string
  message: string
  creatorId?: number
  videoId?: string
}

export type Role = 'admin' | 'editor' | 'viewer'

export interface User {
  id: number
  name: string
  email: string
  role: Role
  color: string
  createdAt: string
  lastSeenAt?: string
}

export interface APIToken {
  id: number
  name: string
  prefix: string
  createdAt: string
  lastUsedAt?: string
}

export interface DiscoveryParams {
  keywords: string[]
  niches: string[]
  includeTrending: boolean
  minSubs: number
  maxSubs: number
  maxChannels: number
  videosPerChannel: number
  content: AuditContent
  minGreekRatio: number
  activeWithinDays: number
}

export interface DiscoveryRun {
  id: number
  params: DiscoveryParams
  status: JobStatus
  jobId: string
  scanned: number
  found: number
  audited: number
  creatorIds: number[]
  createdBy: string
  createdAt: string
  finishedAt?: string
}

export interface Niche {
  id: string
  label: string
  labelEl: string
  emoji: string
  keywords: string[]
}

export interface YouTubeInvite {
  id: string
  creatorId?: number
  creatorName?: string
  lang: 'el' | 'en'
  createdBy?: string
  createdAt: string
  expiresAt: string
  usedAt?: string
  channelId?: string
  channelName?: string
  /** Open invites only: copy these again at any time. */
  link?: string
  message?: string
}

export interface YouTubeAccount {
  id: number
  channelId: string
  channelName: string
  email?: string
  scopes: string
  connectedAt: string
  /** Real performance data (YouTube Analytics) was granted. */
  analytics?: boolean
  syncedAt?: string
  syncedThrough?: string
  syncError?: string
}

export interface Change {
  id: number
  videoId: string
  creatorId: number
  field: 'title' | 'description' | 'tags' | 'thumbnail'
  oldValue: string
  newValue: string
  suggestionId?: number
  published: boolean
  user: string
  at: string
}

export interface ComfyWorkflow {
  id: string
  name: string
  kind: 'image' | 'video'
  description: string
  inputs: string[]
  file: string
  builtin: boolean
}

export interface ComfyStatus {
  online: boolean
  url: string
  version?: string
  device?: string
  vramTotalMb: number
  vramFreeMb: number
  queueRunning: number
  queuePending: number
  checkpoints: string[] | null
  error?: string
}

export interface Clip {
  id: string
  title: string
  description?: string
  tags?: string[]
  startSec: number
  endSec: number
  score: number
  file?: string
  url?: string
  thumbUrl?: string
  /** ViewForge viral-potential rating (built-in engine clips). */
  rating?: ClipRating
}

export interface ClipJob {
  id: string
  externalId?: string
  engine?: 'builtin' | 'external'
  videoId: string
  creatorId: number
  sourceUrl: string
  status: JobStatus
  progress: number
  message: string
  clips: Clip[]
  trailer?: { seconds: number; clips: number; createdAt: string }
  createdAt: string
  updatedAt: string
}

export interface ClipsStatus {
  online: boolean
  url: string
  app?: string
  engineAvailable: boolean
  reason?: string
  captionPresets: string[] | null
  layouts: string[] | null
  error?: string
  /** Engine that new clip jobs use. */
  engine?: 'builtin' | 'external'
  builtinInstalled?: boolean
  engineVersion?: string
}

/** The clip engine inside ViewForge (internal/clipengine.Status). */
export interface ClipEngineStatus {
  supported: boolean
  installed: boolean
  phase: '' | 'installing' | 'updating' | 'starting' | 'running' | 'stopped' | 'error'
  running: boolean
  url?: string
  version: string
  installedVersion?: string
  message?: string
  progress?: number
  error?: string
  gpu?: string
  useGpu: boolean
  ffmpeg?: string
  jsRuntime?: string
  diskBytes: number
  dir: string
  installedAt?: string
}

// ---- API response shapes -------------------------------------------------

export interface Me {
  user: User | null
  mode: 'open' | 'team' | 'setup'
  authenticated: boolean
  version: string
  agency: string
}

export interface TrendPoint { day: string; value: number; count: number }

export interface UsageRow {
  provider: string
  model: string
  calls: number
  errors: number
  inTokens: number
  outTokens: number
  costUsd: number
  avgLatencyMs: number
}

export interface UsageDay { day: string; provider: string; calls: number; costUsd: number }

export interface Dashboard {
  kpis: {
    tracked: number
    audited: number
    leads: number
    clients: number
    videosAnalyzed: number
    avgScore: number
    avgScoreDelta: number
    openIssues: number
    aiCalls30d: number
    aiCost30d: number
    applied30d: number
    pendingSuggestions: number
  }
  elements: Record<'title' | 'thumbnail' | 'description' | 'tags' | 'links' | 'channel', number>
  distribution: number[]
  trend: TrendPoint[]
  topIssues: (IssueAgg & { creators: number })[]
  needsAttention: Creator[]
  topOpportunities: Creator[]
  improvers: { creator: Creator; from: number; to: number; delta: number }[]
  pipeline: Record<string, number>
  activity: Activity[]
  aiUsage: UsageDay[]
}

export interface VideoDetail {
  video: Video
  creator: Creator
  suggestions: Suggestion[]
  changes: Change[]
  prevId?: string
  nextId?: string
}

export interface PlatformUsage {
  platform: string
  canonical: string
  videos: number
  correct: number
  wrong: number
  broken: number
  urls: string[]
}

export interface VideoLinks {
  videoId: string
  title: string
  publishedAt: string
  links: SocialLink[]
  missing: string[]
  wrong: string[]
  broken: string[]
  score: number
}

export interface LinkReport {
  official: SocialLink[]
  canonical: SocialProfile
  platforms: PlatformUsage[]
  health: Record<string, LinkHealth>
  videos: VideoLinks[]
  emails: string[]
  score: number
}

export interface LinkFix {
  videoId: string
  title: string
  thumbnailUrl: string
  changed: boolean
  replaced: { platform: string; old: string; new: string }[] | null
  added: string[] | null
  broken: string[] | null
  before: string
  after: string
  scoreBefore: number
  scoreAfter: number
}

export interface KeywordsResponse {
  keywords: KeywordStat[]
  videos: number
  videosWithTags: number
  avgTags: number
}

export interface ArenaRow {
  provider: string
  model: string
  task: string
  runs: number
  avgScore: number
  avgLift: number
  wins: number
  approved: number
  applied: number
  rejected: number
  thumbsUp: number
  avgCost: number
  avgLatencyMs: number
}

export interface UsageResponse {
  rows: UsageRow[]
  days: UsageDay[]
  recent: AIUsageEvent[]
  totals: { calls: number; errors: number; costUsd: number; inTokens: number; outTokens: number }
}

export interface Settings {
  youtubeApiKey: string
  hasYoutubeApiKey: boolean
  youtubeMode: 'auto' | 'api' | 'keyless'
  region: string
  language: string
  videosPerAudit: number
  includeShorts: boolean
  auditContent: AuditContent
  checkLinks: boolean
  autoReauditHours: number
  weights: { title: number; thumbnail: number; description: number; tags: number; links: number }
  aiLanguage: 'auto' | 'el' | 'en'
  aiTone: string
  routing: Record<string, AITarget>
  arenaTargets: AITarget[]
  judgeTarget: AITarget
  imageTarget: AITarget
  autoScoreAi: boolean
  googleClientId: string
  googleClientSecret: string
  hasGoogleOAuth: boolean
  /** Public page that shows the code of a creator invite. */
  youtubeInviteUrl?: string
  comfyUrl: string
  clipsUrl: string
  clipsMode: 'auto' | 'builtin' | 'external'
  assetStudioUrl: string
  agencyName: string
  agencyEmail: string
  agencyWebsite: string
  agencySender: string
  updateRepo: string
  githubToken: string
  hasGithubToken: boolean
  cloudUrl: string
  cloudToken: string
  hasCloudToken: boolean
  autoUpdate: boolean
  thumbReviewAuto: boolean
  thumbReviewTarget: AITarget
  thumbReviewShare: number
}

export interface SystemInfo {
  version: string
  go: string
  os: string
  dataDir: string
  dbPath: string
  dbSize: number
  mediaSize: number
  startedAt: string
  uptimeSec: number
  mode: 'open' | 'team'
  users: number
  baseUrl: string
  youtube: {
    mode: 'api' | 'keyless'
    usage: {
      mode: string
      unitsToday: number
      requests: number
      byMethod?: Record<string, number>
      keylessRequests: number
      day: string
      quotaLimit: number
      fallback: boolean
      fallbackReason?: string
      fallbackUntil?: string
      lastError?: string
    }
  }
  activeJobs: number
}

export interface Integrations {
  baseUrl: string
  tokenNote: string
  mcp: {
    command: string
    claudeCode: string
    codex: string
    codexPath: string
    claudeDesktop: string
    gemini: string
    geminiPath: string
  }
  rest: { example: string }
}

export interface SearchResult {
  creators: Creator[]
  videos: { id: string; creatorId: number; title: string; thumbnailUrl: string; overall: number; creator: string }[]
}

export interface TestResult { ok: boolean; latencyMs: number; model: string; message: string }

// ---- Client briefs (before / after example fixes) ------------------------

export interface CheckChange {
  checkId: string
  element: Element
  label: string
  before: CheckStatus
  after: CheckStatus
  detail: string
  fix?: string
  impact: Impact
}

export interface BriefSide {
  title: string
  description: string
  tags: string[] | null
  scores: Record<string, number>
}

export interface BriefItem {
  videoId: string
  thumbnailUrl: string
  views: number
  durationSec: number
  publishedAt: string
  before: BriefSide
  after: BriefSide
  altTitles: TitleIdea[] | null
  improvements: CheckChange[] | null
  thumbnail?: ThumbnailIdea
  rationale?: string
  suggestionId: number
  provider: string
  model: string
  error?: string
}

export interface Brief {
  id: number
  creatorId: number
  title: string
  language: 'el' | 'en'
  status: JobStatus
  jobId: string
  items: BriefItem[] | null
  channelBefore: Record<string, number> | null
  channelAfter: Record<string, number> | null
  summary: string
  provider: string
  model: string
  costUsd: number
  createdBy: string
  createdAt: string
}

// ---- AI thumbnail review & updates ----------------------------------------

export interface ReviewItem {
  key: string
  label: string
  score: number // 1-5
  note: string
}

export interface ThumbReview {
  score: number // 1-10
  verdict: string
  strengths: string[] | null
  problems: string[] | null
  checklist: ReviewItem[] | null
  textWords: number
  textRead: string
  textReadable: boolean
  emotion?: string
  provider: string
  model: string
  hash: string
  at: string
}

export interface UpdateInfo {
  current: string
  latest: string
  available: boolean
  notes: string
  url: string
  publishedAt: string
  asset: string
  repo: string
  checkedAt: string
  error?: string
  devBuild: boolean
}

// ---- Thumbnail benchmark vs top creators -----------------------------------

/** Extra thumbnail measurements (declaration merging with ThumbMetrics above). */
export interface ThumbMetrics {
  /** Tallest text line / image height (0-1, 0 when no text). */
  textHeight?: number
  /** Number of text rows. */
  textLines?: number
  textCenterX?: number
  textCenterY?: number
  faceCenterX?: number
  faceCenterY?: number
}

export type BenchmarkMetricKey =
  | 'textHeight'
  | 'textLines'
  | 'textWords'
  | 'textCoverage'
  | 'faceArea'
  | 'faceCount'
  | 'contrast'
  | 'mobileContrast'
  | 'colorfulness'
  | 'saturation'
  | 'brightness'
  | 'sharpness'
  | 'clutter'
  | 'subjectFocus'

export type BenchmarkVerdict = 'good' | 'typical' | 'weak' | 'poor' | 'unusual' | 'n/a'

export interface BenchmarkGroupInfo {
  id: string
  label: string
  thumbs: number
  channels: string[] | null
}

/** Where a value sits in one benchmark group's distribution. */
export interface BenchmarkPosition {
  group: string
  label: string
  /** 0-100, -1 when not comparable. */
  percentile: number
  n: number
  p10: number
  p25: number
  p50: number
  p75: number
  p90: number
}

export interface BenchmarkMetric {
  key: BenchmarkMetricKey | (string & {})
  label: string
  plain: string
  /** "%" = 0-1 share shown as percent; "" = plain number. */
  unit: '%' | '' | (string & {})
  better: 'higher' | 'lower' | 'band'
  /** Population the metric is measured on. */
  of: 'all' | 'text' | 'face'
  /** False when this thumbnail is outside the population (e.g. no text). */
  has: boolean
  value: number
  verdict: BenchmarkVerdict
  groups: BenchmarkPosition[] | null
}

export interface BenchmarkShare {
  key: string
  label: string
  has: boolean
  /** Share (0-1) of thumbnails per group id. */
  groups: Record<string, number> | null
}

export interface BenchmarkReport {
  videoId: string
  analyzed: boolean
  source: 'default' | 'rebuilt' | (string & {})
  builtAt: string
  groups: BenchmarkGroupInfo[] | null
  metrics: BenchmarkMetric[] | null
  shares: BenchmarkShare[] | null
}

// ---- Real performance (owner's YouTube Analytics) -----------------------

export interface PerfSummary {
  from: string
  to: string
  days: number
  views: number
  engagedViews: number
  watchHours: number
  avgViewDuration: number
  avgViewPercentage: number
  impressions: number
  clicks: number
  ctr: number
  hasReach: boolean
  likes: number
  comments: number
  shares: number
  subscribersGained: number
  subscribersLost: number
  viewsPerDay: number
  impressionsPerDay: number
}

export interface PerfDay {
  day: string
  views: number
  watchHours: number
  impressions: number
  ctr: number
  hasReach: boolean
}

export interface PerfAccount {
  connected: boolean
  analytics: boolean
  channelName?: string
  syncedAt?: string
  syncedThrough?: string
  syncError?: string
  reachReady: boolean
}

export type PerfVerdict = 'waiting' | 'improved' | 'worse' | 'no_change' | 'too_small'

export interface PerfComparison {
  changeId: number
  videoId: string
  field: string
  at: string
  window: number
  before: PerfSummary
  after: PerfSummary
  afterDays: number
  metric: 'ctr' | 'views'
  change: number
  z: number
  verdict: PerfVerdict
  note?: string
}

export interface PerfChangeResult {
  change: { id: number; videoId: string; field: string; at: string; published: boolean; user: string }
  week: PerfComparison
  month: PerfComparison
  oldValue: string
  newValue: string
}

export interface PerfVideo {
  videoId: string
  title: string
  thumbnail: string
  isShort: boolean
  publishedAt: string
  overall: number
  titleScore: number
  thumbScore: number
  period: PerfSummary
  /** "Stayed to watch" 0-100, from a YouTube Studio export. */
  stayed?: number
}

export interface StudioStat {
  id: string
  stayed: number
  at: string
}

export interface CreatorPerformance {
  account: PerfAccount
  lastDay?: string
  window?: number
  current?: PerfSummary
  previous?: PerfSummary
  series?: PerfDay[]
  videos?: PerfVideo[]
  changes?: PerfChangeResult[]
  stayed?: StudioStat
}

export interface VideoPerformance {
  account: PerfAccount
  lastDay?: string
  series?: PerfDay[]
  week?: PerfSummary
  month?: PerfSummary
  lifetime?: PerfSummary
  changes?: PerfChangeResult[]
  stayed?: StudioStat
  retention?: { at: number; watching: number; relative: number }[]
  retentionError?: string
}

/** The private link of a creator: the creator app online. */
export interface CreatorLinkInfo {
  configured: boolean
  url?: string
  publishedAt?: string
  error?: string
}

export interface NamedShare { name: string; share: number }

export interface SponsorVideo { id: string; title: string; views: number; ageDays: number; thumb?: string }

/** A moment of a video, with the audience of the latest videos. */
export interface SponsorSlot { id: string; share: number; atSec: number; audience: number; viewers: number }

/** The real numbers of one channel for a sponsor. */
export interface SponsorFacts {
  channel: string
  handle: string
  category: string
  subscribers: number
  totalViews: number
  videoCount: number
  lastDay: string
  uploadsPerMonth: number
  latestVideos: SponsorVideo[]
  latestShorts: SponsorVideo[]
  avgViews: number
  medianViews: number
  minViews: number
  maxViews: number
  viewsTrend: number
  avgShortViews: number
  views28: number
  views90: number
  watchHours90: number
  avgViewSec: number
  avgViewPct: number
  ctr: number
  impressions90: number
  engagement: number
  subsGained90: number
  adShare: number
  ages: NamedShare[] | null
  genders: NamedShare[] | null
  countries: NamedShare[] | null
  traffic: NamedShare[] | null
  devices: NamedShare[] | null
  content: NamedShare[] | null
  slots: SponsorSlot[] | null
}

export interface SponsorChannel {
  creatorId: number
  title: string
  avatarUrl?: string
  channelName: string
  sponsorOk: boolean
  category: string
  facts?: SponsorFacts
  problem?: string
}

export type BrandStatus = 'new' | 'contacted' | 'talking' | 'deal' | 'no'

/** One public video that declares a partnership with a brand. */
export interface BrandEvidence {
  brandId: number
  videoId: string
  title: string
  channel: string
  channelId?: string
  subscribers: number
  views: number
  publishedAt: string
  quote?: string
  kind: 'paid' | 'affiliate' | 'gifted'
  platform: string
  scannedAt: string
}

/** How well a brand fits one channel. */
export interface BrandMatch {
  creatorId: number
  title: string
  score: number
  reasons: string[] | null
  warnings?: string[] | null
}

/** A possible sponsor. */
export interface Brand {
  id: number
  key: string
  name: string
  website?: string
  category?: string
  greek: boolean
  manual?: boolean
  status: BrandStatus
  notes?: string
  emails?: string[]
  sourceUrl?: string
  proof?: string
  proofLevel?: 'campaign' | 'client' | 'weak'
  year?: number
  platforms?: string[]
  gender?: 'male' | 'female' | 'any'
  channels: number
  videos: number
  paid: number
  views: number
  lastSeen: string
  topChannel?: string
  topSubscribers?: number
  evidence?: BrandEvidence[]
  matches?: BrandMatch[]
}

export interface PitchPage {
  id: number
  creatorId: number
  lang: 'el' | 'en'
  createdAt: string
  withAi: boolean
  aiNote?: string
  linkId?: string
  url?: string
  expiresAt?: string
  linkError?: string
}

export interface PreviewBrand {
  id: number
  name: string
  website?: string
  category?: string
  greek: boolean
  proof?: 'videos' | 'campaign' | 'client' | 'weak' | ''
  proofText?: string
  sourceUrl?: string
  year?: number
  channels: number
  videos: number
  topChannel?: string
  topSubscribers?: number
  score: number
  reasons: string[]
  warnings?: string[]
  regulated?: boolean
  ownDeal?: boolean
}

export interface SponsorPreview {
  creatorId: number
  title: string
  avatarUrl?: string
  handle?: string
  topic: string
  topicGuessed?: boolean
  connected: boolean
  facts: SponsorFacts
  brands: PreviewBrand[]
  messageEl: string
  messageEn: string
}

export interface SponsorPlacement extends SponsorSlot { name: string; why: string; script: string }

/** The AI's pitch of one channel to one brand. */
export interface SponsorPitch {
  id: number
  creatorId: number
  at: string
  brand: string
  product: string
  website?: string
  goal?: string
  lang: 'el' | 'en'
  cpm?: number
  quote?: number
  provider: string
  model: string
  subject: string
  email: string
  whyFit: string[]
  placements: SponsorPlacement[]
  talkingPoints: string[]
  caveats: string[]
  facts: SponsorFacts
}

/** A connected channel with its own private link. */
export interface ChannelLink extends CreatorLinkInfo {
  creatorId: number
  title: string
  language: string
  channelName: string
}

/** A part of a video where the audience changes quickly (from YouTube). */
export interface RetentionMoment {
  id: string
  kind: 'drop' | 'peak'
  fromSec: number
  toSec: number
  before: number
  after: number
}

export interface RetentionFacts {
  durationSec: number
  average: number
  hookSec: number
  atHook: number
  hookVsPeers: number
  moments: RetentionMoment[]
}

export interface RetentionFinding extends RetentionMoment {
  what: string
  why: string
  fix: string
}

/** The AI review of a retention curve. */
export interface RetentionReview {
  videoId: string
  at: string
  provider: string
  model: string
  hasCaptions: boolean
  summary: string
  hookVerdict: 'good' | 'ok' | 'weak'
  hookWhy: string
  hookFix: string
  findings: RetentionFinding[]
  nextVideo: string[]
  facts: RetentionFacts
}

export interface VideoRetention {
  account: PerfAccount
  points?: { at: number; watching: number; relative: number }[]
  facts?: RetentionFacts
  review?: RetentionReview
  fewViews?: boolean
  error?: string
}

// ---- Shorts viral-potential rating (internal/shorts) ---------------------

export interface ClipRating {
  score: number
  band: ShortsBand
  platforms: Record<'youtube' | 'reels' | 'tiktok', number>
  measured: number
  ai?: number
  disputed?: boolean
  fixes: number
  version?: number
  at: string
}

export type ShortsBand = 'viral' | 'strong' | 'good' | 'average' | 'weak' | 'poor'

export interface ShortsAIAnswer {
  id: string
  score: number
  reason?: string
  at?: number
}

export interface ShortsReport {
  overall: number
  band: ShortsBand
  platforms: { platform: 'youtube' | 'reels' | 'tiktok'; score: number; band: ShortsBand; caps?: string[] }[]
  measured: number
  ai?: number
  disputed: boolean
  elements: { element: string; score: number; weight: number; checks: Check[] }[]
  fixes: Check[]
  review?: { answers: ShortsAIAnswer[]; frames: number; summary?: string; provider?: string; model?: string }
  version: number
}

export interface ShortsRule {
  id: string
  element: string
  label: string
  impact: Impact
  platforms?: string[]
  pass: string
  fix: string
  sources: { title: string; url: string }[]
}
