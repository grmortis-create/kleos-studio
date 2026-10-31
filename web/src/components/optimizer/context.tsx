// Optimizer state: the draft (title, description, tags), the candidate
// thumbnail, live rubric scores of the draft and shared UI state. One
// provider per video page; every optimizer component reads it with
// useOptimizer().
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useSearchParams } from 'react-router'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import { api, type Draft } from '@/lib/api'
import { useDebounced } from '@/lib/hooks'
import { useJobs } from '@/lib/live'
import { VIDEO_ELEMENTS } from '@/lib/meta'
import type { Creator, ElementScore, Job, ThumbMetrics, Video, VideoDetail, VideoElement, VideoScores } from '@/lib/types'
import {
  draftFromVideo,
  fieldDirty,
  isGreekCreator,
  sameTags,
  ytThumb,
  type ChangeField,
  type DraftField,
  type DraftValues,
} from './utils'

/** A thumbnail being evaluated instead of the current one. */
export interface Candidate {
  src: string
  label: string
  source: 'upload' | 'generated'
  metrics?: ThumbMetrics
  score?: number
  element?: ElementScore
  suggestionId?: number
  imageIndex?: number
  /** Media file of an uploaded candidate once stored (YouTube-ready 1280×720 JPEG). */
  file?: string
  width?: number
  height?: number
}

export interface GenError {
  provider: string
  model?: string
  error: string
}

/** Result of an `ai` generation job (see internal/api/ai.go runGeneration). */
export interface GenResult {
  batchId?: string
  errors: GenError[]
  suggestionIds: number[]
  bestId?: number
  judgeId?: number
  winnerId?: number
  judgeError?: string
}

export function parseGenResult(job: Job | undefined | null): GenResult | undefined {
  const r = job?.result
  if (!r || typeof r !== 'object') return undefined
  const num = (v: unknown) => (typeof v === 'number' && v > 0 ? v : undefined)
  return {
    batchId: typeof r.batchId === 'string' ? r.batchId : undefined,
    errors: Array.isArray(r.errors)
      ? r.errors
          .filter((e: unknown) => e && typeof e === 'object')
          .map((e: Record<string, unknown>) => ({ provider: String(e.provider ?? ''), model: e.model ? String(e.model) : undefined, error: String(e.error ?? '') }))
      : [],
    suggestionIds: Array.isArray(r.suggestionIds) ? r.suggestionIds.filter((n: unknown) => typeof n === 'number') : [],
    bestId: num(r.bestId),
    judgeId: num(r.judgeId),
    winnerId: num(r.winnerId),
    judgeError: typeof r.judgeError === 'string' ? r.judgeError : undefined,
  }
}

export interface OptimizerState {
  detail: VideoDetail
  video: Video
  creator: Creator
  /** Values of the video as stored (what is live on YouTube, as far as we know). */
  base: DraftValues
  draft: DraftValues
  setField: <K extends DraftField>(field: K, value: DraftValues[K], suggestionId?: number) => void
  resetField: (field: ChangeField) => void
  resetAll: () => void
  dirty: Record<ChangeField, boolean>
  changed: ChangeField[]
  /** Suggestion that produced each draft field (for change records). */
  sources: Partial<Record<DraftField, number>>
  candidate: Candidate | null
  setCandidate: (c: Candidate | null) => void
  /** Images uploaded in this session (newest first): starting images for "Improve with AI". */
  uploads: Candidate[]
  addUpload: (c: Candidate) => void
  /** Stores an uploaded candidate in the media folder (once) and returns it with its file. */
  storeCandidate: () => Promise<Candidate | null>
  /** Rubric scores of the current video (fresh preview, falls back to the audit). */
  current?: VideoScores
  /** Rubric scores of the draft (equals `current` while nothing changed). */
  live?: VideoScores
  scoring: boolean
  scoreError: unknown
  tab: VideoElement
  setTab: (t: VideoElement) => void
  greek: boolean
  /** The creator's channel is connected for publishing. */
  canPublish: boolean
  accountsLoading: boolean
  /** Thumbnail URL used in previews when there is no candidate. */
  currentThumb: string
  /** Running image-generation jobs for this video. */
  imageJobs: Job[]
}

const Ctx = createContext<OptimizerState | null>(null)

/** URL of a video in the optimizer, keeping the selected element tab. */
export function videoPath(id: string, tab?: VideoElement): string {
  return `/videos/${encodeURIComponent(id)}${tab && tab !== 'title' ? `?el=${tab}` : ''}`
}

export function useOptimizer(): OptimizerState {
  const v = useContext(Ctx)
  if (!v) throw new Error('useOptimizer must be used inside <OptimizerProvider>')
  return v
}

export function OptimizerProvider({ detail, children }: { detail: VideoDetail; children: ReactNode }) {
  const state = useOptimizerState(detail)
  return <Ctx.Provider value={state}>{children}</Ctx.Provider>
}

interface SavedDraft {
  draft: DraftValues
  sources: Partial<Record<DraftField, number>>
}

const DRAFT_KEY = (id: string) => `kleos:optimizer-draft:${id}`

function loadSaved(id: string): SavedDraft | null {
  try {
    const raw = localStorage.getItem(DRAFT_KEY(id))
    if (!raw) return null
    const v = JSON.parse(raw) as Partial<SavedDraft> & { at?: number }
    const d = v.draft
    if (!d || typeof d.title !== 'string' || typeof d.description !== 'string' || !Array.isArray(d.tags)) return null
    // drafts older than 30 days are dropped
    if (v.at && Date.now() - v.at > 30 * 864e5) return null
    return { draft: { title: d.title, description: d.description, tags: d.tags.map(String) }, sources: v.sources ?? {} }
  } catch {
    return null
  }
}

function saveDraft(id: string, v: SavedDraft | null) {
  try {
    if (v) localStorage.setItem(DRAFT_KEY(id), JSON.stringify({ ...v, at: Date.now() }))
    else localStorage.removeItem(DRAFT_KEY(id))
  } catch {
    /* storage full or blocked */
  }
}

function isElement(v: string | null): v is VideoElement {
  return !!v && (VIDEO_ELEMENTS as string[]).includes(v)
}

function useOptimizerState(detail: VideoDetail): OptimizerState {
  const { video, creator } = detail
  const base = useMemo(() => draftFromVideo(video), [video])
  const saved = useMemo(() => loadSaved(video.id), [video.id])
  const [draft, setDraft] = useState<DraftValues>(() => saved?.draft ?? base)
  const [sources, setSources] = useState<Partial<Record<DraftField, number>>>(() => saved?.sources ?? {})
  const [candidate, setCandidate] = useState<Candidate | null>(null)
  const [uploads, setUploads] = useState<Candidate[]>([])
  const addUpload = useCallback((c: Candidate) => setUploads((u) => [c, ...u.filter((x) => x.src !== c.src)].slice(0, 8)), [])
  const restored = useRef(!!saved)

  const candRef = useRef(candidate)
  candRef.current = candidate
  const storing = useRef<{ src: string; p: Promise<Candidate> } | null>(null)
  const storeCandidate = useCallback(async (): Promise<Candidate | null> => {
    const c = candRef.current
    if (!c) return null
    if (c.source !== 'upload' || c.file) return c
    if (storing.current?.src !== c.src) {
      const p = api.uploadImage(c.src).then((res) => {
        if (!res?.file) throw new Error('The image could not be stored')
        const next: Candidate = {
          ...c,
          file: res.file,
          src: res.url || c.src,
          width: res.width,
          height: res.height,
          metrics: res.metrics ?? c.metrics,
          score: res.score?.score ?? c.score,
          element: res.score ?? c.element,
        }
        if (candRef.current === c) setCandidate(next)
        return next
      })
      storing.current = { src: c.src, p }
      p.catch(() => undefined).finally(() => {
        if (storing.current?.p === p) storing.current = null
      })
    }
    return storing.current!.p
  }, [])

  // When the stored video changes (refresh / publish), untouched fields follow it.
  const prevBase = useRef(base)
  useEffect(() => {
    const old = prevBase.current
    prevBase.current = base
    if (old === base) return
    setDraft((d) => ({
      title: d.title === old.title ? base.title : d.title,
      description: d.description === old.description ? base.description : d.description,
      tags: sameTags(d.tags, old.tags) ? base.tags : d.tags,
    }))
  }, [base])

  const setField = useCallback(<K extends DraftField>(field: K, value: DraftValues[K], suggestionId?: number) => {
    setDraft((d) => ({ ...d, [field]: value }))
    setSources((s) => {
      if (suggestionId === undefined && s[field] === undefined) return s
      const n = { ...s }
      if (suggestionId === undefined) delete n[field]
      else n[field] = suggestionId
      return n
    })
  }, [])

  const resetField = useCallback(
    (field: ChangeField) => {
      if (field === 'thumbnail') {
        setCandidate(null)
        return
      }
      setDraft((d) => ({ ...d, [field]: base[field] }))
      setSources((s) => {
        const n = { ...s }
        delete n[field]
        return n
      })
    },
    [base],
  )

  const resetAll = useCallback(() => {
    setDraft(base)
    setSources({})
    setCandidate(null)
  }, [base])
  const resetAllRef = useRef(resetAll)
  resetAllRef.current = resetAll

  const dirty = useMemo<Record<ChangeField, boolean>>(
    () => ({
      title: fieldDirty('title', draft, base),
      description: fieldDirty('description', draft, base),
      tags: fieldDirty('tags', draft, base),
      thumbnail: candidate !== null,
    }),
    [draft, base, candidate],
  )
  const changed = useMemo(() => (['title', 'thumbnail', 'description', 'tags'] as ChangeField[]).filter((f) => dirty[f]), [dirty])
  const anyDirty = changed.length > 0
  const textDirty = dirty.title || dirty.description || dirty.tags

  // keep unsaved text drafts per video (survives prev / next and reloads)
  useEffect(() => {
    const t = setTimeout(() => saveDraft(video.id, textDirty ? { draft, sources } : null), 400)
    return () => clearTimeout(t)
  }, [video.id, draft, sources, textDirty])
  useEffect(() => {
    if (!restored.current) return
    restored.current = false
    if (!saved || (saved.draft.title === base.title && saved.draft.description === base.description && sameTags(saved.draft.tags, base.tags))) return
    toast.message('Restored your unsaved draft', {
      description: 'Edits you made earlier on this video are back.',
      action: { label: 'Discard', onClick: () => resetAllRef.current() },
    })
  }, [saved, base])

  /* ---- live scoring ---- */
  const payload = useMemo<Draft>(
    () => ({
      creatorId: video.creatorId || undefined,
      videoId: video.id,
      title: draft.title,
      description: draft.description,
      // keyless audits may not know the tags: do not claim "no tags" unless edited
      tags: video.tagsKnown || dirty.tags ? draft.tags : undefined,
      thumb: candidate?.metrics,
    }),
    [video.creatorId, video.id, video.tagsKnown, draft, dirty.tags, candidate],
  )
  const debounced = useDebounced(payload, 300)

  const baseline = useQuery({
    queryKey: ['score-preview', video.id, 'baseline', video.analyzedAt ?? video.fetchedAt, video.title, video.description, video.tags],
    queryFn: () => api.scorePreview({ creatorId: video.creatorId || undefined, videoId: video.id }),
    staleTime: 60_000,
    retry: 1,
  })
  const draftQ = useQuery({
    queryKey: ['score-preview', video.id, 'draft', debounced],
    queryFn: () => api.scorePreview(debounced),
    enabled: anyDirty,
    placeholderData: keepPreviousData,
    staleTime: 60_000,
    retry: false,
  })

  const current = baseline.data ?? video.scores
  const live = anyDirty ? (draftQ.data ?? current) : current
  const scoring = anyDirty && (draftQ.isFetching || debounced !== payload)

  /* ---- tabs (?el= deep link) ---- */
  const [params, setParams] = useSearchParams()
  const elParam = params.get('el')
  const [tab, setTabState] = useState<VideoElement>(isElement(elParam) ? elParam : 'title')
  const setTab = useCallback(
    (t: VideoElement) => {
      setTabState(t)
      setParams(
        (p) => {
          const n = new URLSearchParams(p)
          if (t === 'title') n.delete('el')
          else n.set('el', t)
          return n
        },
        { replace: true },
      )
    },
    [setParams],
  )

  /* ---- publishing ---- */
  const accounts = useQuery({ queryKey: ['yt-accounts'], queryFn: api.ytAccounts, staleTime: 60_000, retry: false })
  const canPublish = (accounts.data ?? []).some((a) => a.channelId && a.channelId === creator.channelId)

  /* ---- image jobs ---- */
  const jobs = useJobs()
  const imageJobs = useMemo(
    () => jobs.filter((j) => j.type === 'thumbgen' && j.videoId === video.id && (j.status === 'queued' || j.status === 'running')),
    [jobs, video.id],
  )

  return {
    detail,
    video,
    creator,
    base,
    draft,
    setField,
    resetField,
    resetAll,
    dirty,
    changed,
    sources,
    candidate,
    setCandidate,
    uploads,
    addUpload,
    storeCandidate,
    current,
    live,
    scoring,
    scoreError: draftQ.error,
    tab,
    setTab,
    greek: isGreekCreator(creator),
    canPublish,
    accountsLoading: accounts.isLoading,
    currentThumb: video.thumb?.analyzedAt ? api.thumbnailUrl(video.id, video.thumb.analyzedAt) : video.thumbnailUrl || ytThumb(video.id),
    imageJobs,
  }
}
