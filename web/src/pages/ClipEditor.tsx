// Shorts editor (/clips/:clipId/edit): turns a clip cut from a long video
// into a finished Short — exact cuts, reframing, captions — with a live
// output preview and the viral-potential score of the rendered version.
// clipId is the built-in engine's clip id; ?job=<clip job>&creator=<id>
// only shape the back link.
import { useCallback, useContext, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { Link, UNSAFE_NavigationContext, useParams, useSearchParams } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Clapperboard, History, PlugZap, TriangleAlert, X } from 'lucide-react'
import { api } from '@/lib/api'
import { ago } from '@/lib/format'
import { canonDraft, draftFromState, engine, EngineError, indexWords, wordAt, type Draft, type EngineProject } from '@/lib/clipeditor'
import { Button, Card, EmptyState, Skeleton } from '@/components/ui'
import { EditorProvider, useEditor } from '@/components/clipeditor/store'
import { SourceViewer } from '@/components/clipeditor/SourceViewer'
import { OutputPreview } from '@/components/clipeditor/OutputPreview'
import { Timeline } from '@/components/clipeditor/Timeline'
import { Transcript, toggleCut } from '@/components/clipeditor/Transcript'
import { StylePanel, type StyleTab } from '@/components/clipeditor/StylePanel'
import { ScorePanel } from '@/components/clipeditor/ScorePanel'
import { RenderProvider, tabOfField, VersionsPanel } from '@/components/clipeditor/render'
import { TopBar } from '@/components/clipeditor/TopBar'
import { currentBox, deleteKeyframe, kfIndexAt, trackOf, upsertKeyframe } from '@/components/clipeditor/keyframes'

const STORE_KEY = (id: string) => `kleos:clipedit:${id}`
/** Container width from which the score gets its own column (keep in sync with the @min-[1180px] classes). */
const WIDE = 1180

interface StoredDraft {
  v: 1
  draft: Draft
  baseCanon: string
  savedAt: number
}

function readStored(id: string): StoredDraft | null {
  try {
    const raw = localStorage.getItem(STORE_KEY(id))
    if (!raw) return null
    const s = JSON.parse(raw) as StoredDraft
    return s && s.v === 1 && s.draft && typeof s.draft.start_sec === 'number' ? s : null
  } catch {
    return null
  }
}

export default function ClipEditor() {
  const { clipId = '' } = useParams()
  const valid = /^[0-9]{1,18}$/.test(clipId)
  const status = useQuery({ queryKey: ['clipengine'], queryFn: api.clipEngine, staleTime: 10_000 })
  const project = useQuery({
    queryKey: ['clip-project', clipId],
    queryFn: () => engine.project(clipId),
    enabled: valid,
    retry: (n, e) => n < 1 && !(e instanceof EngineError && e.status === 404),
    refetchOnWindowFocus: false,
    staleTime: Infinity,
  })

  if (!valid) return <EmptyState icon={<Clapperboard />} title="Unknown clip" description="Open the editor from a clip on the Shorts page." action={<Link to="/clips"><Button>Shorts clips</Button></Link>} />
  if (project.isLoading) return <EditorSkeleton />
  if (project.error || !project.data) {
    const st = status.data
    const engineDown = st && (!st.installed || !st.running || st.phase !== 'running')
    const e = project.error
    if (engineDown || (e instanceof EngineError && (e.status === 503 || e.status === 502))) {
      return (
        <EmptyState
          icon={<PlugZap />}
          title={st && !st.installed ? 'The clip engine is not installed' : 'The clip engine is not running'}
          description={st?.message || (e instanceof Error ? e.message : 'The Shorts editor needs the built-in clip engine.')}
          action={
            <div className="flex gap-2">
              <Link to="/settings?tab=services">
                <Button variant="primary">Settings → Local services</Button>
              </Link>
              <Button variant="ghost" onClick={() => project.refetch()}>
                Try again
              </Button>
            </div>
          }
        />
      )
    }
    return (
      <EmptyState
        icon={<TriangleAlert />}
        title={e instanceof EngineError && e.status === 404 ? 'This clip is not in the engine' : 'Could not open the clip'}
        description={e instanceof Error ? e.message : 'Unknown error'}
        action={
          <div className="flex gap-2">
            <Link to="/clips">
              <Button>Shorts clips</Button>
            </Link>
            <Button variant="ghost" onClick={() => project.refetch()}>
              Try again
            </Button>
          </div>
        }
      />
    )
  }
  return <EditorRoot key={clipId} clipId={clipId} project={project.data} />
}

function EditorSkeleton() {
  return (
    <div className="space-y-3" aria-busy="true" aria-label="Loading the editor">
      <Skeleton className="h-12" />
      <div className="grid grid-cols-[minmax(0,1fr)_230px] gap-3 xl:grid-cols-[minmax(0,1fr)_250px_340px]">
        <Skeleton className="aspect-video" />
        <Skeleton className="aspect-[9/16]" />
        <Skeleton className="hidden xl:block" />
      </div>
      <Skeleton className="h-44" />
      <div className="grid grid-cols-[minmax(0,1fr)_360px] gap-3">
        <Skeleton className="h-96" />
        <Skeleton className="h-96" />
      </div>
    </div>
  )
}

function EditorRoot({ clipId, project }: { clipId: string; project: EngineProject }) {
  const wi = useMemo(() => indexWords(project.transcript.words), [project.transcript.words])
  // the first open of this clip: a stored draft wins over the server state
  const [init] = useState(() => {
    const base = draftFromState(project.edit, wi)
    const s = readStored(clipId)
    if (s && canonDraft({ ...base, ...s.draft }) !== canonDraft(base)) return { draft: { ...base, ...s.draft }, restored: s }
    return { draft: base, restored: null as StoredDraft | null }
  })
  const [restored, setRestored] = useState<StoredDraft | null>(init.restored)
  return (
    <EditorProvider clipId={clipId} project={project} wi={wi} initialDraft={init.draft}>
      <EditorLayout restored={restored} onDismissRestored={() => setRestored(null)} />
    </EditorProvider>
  )
}

function EditorLayout({ restored, onDismissRestored }: { restored: StoredDraft | null; onDismissRestored: () => void }) {
  const ed = useEditor()
  const { clipId, draft, derived, baseDraft, reset, project } = ed
  const [sp] = useSearchParams()
  const [tab, setTab] = useState<StyleTab>('captions')
  const scoreRef = useRef<HTMLDivElement>(null)
  const [savedAt, setSavedAt] = useState<number | null>(null)

  const job = sp.get('job')
  const creator = sp.get('creator')
  const backTo = `/clips${job || creator ? `?${new URLSearchParams({ ...(job ? { job } : {}), ...(creator ? { creator } : {}) }).toString()}` : ''}`

  // draft safety: keep the draft in this browser until it is rendered
  const baseCanon = useMemo(() => canonDraft(baseDraft), [baseDraft])
  useEffect(() => {
    const t = setTimeout(() => {
      try {
        if (derived.dirty) {
          const s: StoredDraft = { v: 1, draft, baseCanon, savedAt: Date.now() }
          localStorage.setItem(STORE_KEY(clipId), JSON.stringify(s))
          setSavedAt(s.savedAt)
        } else {
          localStorage.removeItem(STORE_KEY(clipId))
          setSavedAt(null)
        }
      } catch {
        /* storage full or blocked */
      }
    }, 350)
    return () => clearTimeout(t)
  }, [draft, derived.dirty, baseCanon, clipId])

  useLeaveGuard(derived.dirty)
  useShortcuts()

  const onFieldError = useCallback((field: string) => {
    const t = tabOfField(field)
    if (t) setTab(t)
  }, [])

  // the score lives in the first row on wide screens, below the editors otherwise (mounted once)
  const rootRef = useRef<HTMLDivElement>(null)
  const [wide, setWide] = useState(true)
  useLayoutEffect(() => {
    const el = rootRef.current
    if (!el) return
    const ro = new ResizeObserver(() => setWide(el.clientWidth >= WIDE))
    ro.observe(el)
    setWide(el.clientWidth >= WIDE)
    return () => ro.disconnect()
  }, [])

  const showScore = () => scoreRef.current?.scrollIntoView({ behavior: 'smooth', block: 'center' })

  return (
    <RenderProvider onFieldError={onFieldError}>
      <div ref={rootRef} className="@container">
        <TopBar backTo={backTo} onScore={showScore} savedAt={savedAt} />
        {restored && (
          <div className="mb-3 flex items-center gap-3 rounded-xl border border-[color-mix(in_oklab,var(--accent),transparent_60%)] bg-accent-soft px-3.5 py-2.5 text-[13px]">
            <History className="size-4 shrink-0 text-accent" />
            <span className="min-w-0 flex-1 text-fg">
              Restored your unrendered edit from {ago(new Date(restored.savedAt).toISOString())}.
              {restored.baseCanon !== baseCanon && <span className="text-fg-2"> The clip was rendered since then; your draft is applied on top of the new version.</span>}
            </span>
            <Button
              size="xs"
              variant="ghost"
              onClick={() => {
                reset(baseDraft, true)
                onDismissRestored()
                toast('Draft discarded', { description: 'Undo brings it back.' })
              }}
            >
              Discard draft
            </Button>
            <button type="button" aria-label="Dismiss" className="rounded p-1 text-fg-3 hover:text-fg" onClick={onDismissRestored}>
              <X className="size-4" />
            </button>
          </div>
        )}

        <div className="grid grid-cols-[minmax(0,1fr)_230px] gap-3 @min-[1180px]:grid-cols-[minmax(0,1fr)_250px_330px]">
          <Card className="min-w-0 p-3">
            <SourceViewer />
          </Card>
          <Card className="p-3">
            <OutputPreview />
          </Card>
          {/* h-0 + min-h-full: the score scrolls inside the row the two videos set */}
          {wide && (
            <div ref={scoreRef} className="h-0 min-h-full">
              <Card className="h-full overflow-hidden">
                <ScorePanel onTab={setTab} />
              </Card>
            </div>
          )}
        </div>

        <Card className="mt-3 p-3">
          <Timeline />
        </Card>

        <div className="mt-3 grid grid-cols-[minmax(0,1fr)_340px] gap-3 @min-[1180px]:grid-cols-[minmax(0,1fr)_380px]">
          <Card className="flex h-[520px] min-h-0 flex-col overflow-hidden">
            <Transcript />
          </Card>
          <Card className="flex h-[520px] min-h-0 flex-col overflow-hidden">
            <StylePanel tab={tab} onTab={setTab} />
          </Card>
        </div>

        <div className="mt-3 grid grid-cols-1 gap-3">
          {!wide && (
            <div ref={scoreRef}>
              <Card className="max-h-[560px] overflow-hidden">
                <ScorePanel onTab={setTab} />
              </Card>
            </div>
          )}
          <Card>
            <VersionsPanel />
          </Card>
        </div>
        <p className="mt-3 text-[11.5px] text-fg-3">
          Shortcuts: Space play/pause · I / O set start / end at the playhead (snapped to words) · C cut the selected words · K add a keyframe · Delete remove the selected keyframe · ← / → one word · Shift + ← / → 5 s · Ctrl+Z / Ctrl+Shift+Z undo / redo. Source {project.source.width}×{project.source.height} · {project.transcript.language ?? ''}
        </p>
      </div>
    </RenderProvider>
  )
}

/** Confirm before leaving the page with an edit that is not rendered. */
function useLeaveGuard(dirty: boolean) {
  const nav = useContext(UNSAFE_NavigationContext).navigator as { push: (...a: unknown[]) => void; replace: (...a: unknown[]) => void }
  const dirtyRef = useRef(dirty)
  dirtyRef.current = dirty
  useEffect(() => {
    const before = (e: BeforeUnloadEvent) => {
      if (!dirtyRef.current) return
      e.preventDefault()
      e.returnValue = ''
    }
    window.addEventListener('beforeunload', before)
    const push = nav.push
    const replace = nav.replace
    const ask = () => !dirtyRef.current || window.confirm('This edit is not rendered yet. It stays saved as a draft in this browser — leave the editor?')
    nav.push = (...a: unknown[]) => {
      if (ask()) push.apply(nav, a)
    }
    nav.replace = (...a: unknown[]) => {
      if (ask()) replace.apply(nav, a)
    }
    return () => {
      window.removeEventListener('beforeunload', before)
      nav.push = push
      nav.replace = replace
    }
  }, [nav])
}

/** Editor keyboard shortcuts (ignored while typing in a field). */
function useShortcuts() {
  const ed = useEditor()
  const ref = useRef(ed)
  ref.current = ed
  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null
      if (t && (t.closest('input, textarea, select, [contenteditable="true"], [role="dialog"], [data-kbd-local]') || t.isContentEditable)) return
      if (document.querySelector('[role="dialog"][data-state="open"]')) return
      const { player, draft, update, undo, redo, wi, sel, setSel, derived, project, splitTrack } = ref.current
      const mod = e.ctrlKey || e.metaKey
      const k = e.key
      if (mod && (k === 'z' || k === 'Z')) {
        e.preventDefault()
        if (e.shiftKey) redo()
        else undo()
        return
      }
      if (mod && (k === 'y' || k === 'Y')) {
        e.preventDefault()
        redo()
        return
      }
      if (mod || e.altKey) return
      const limits = project.limits
      switch (k) {
        case ' ':
          e.preventDefault()
          player.toggle()
          return
        case 'i':
        case 'I': {
          const s = snapIn(player.src, wi)
          update((d) => (d.end_sec - s >= limits.min_duration_sec && d.end_sec - s <= limits.max_duration_sec && s >= project.proxy.start_sec ? { ...d, start_sec: s } : d))
          return
        }
        case 'o':
        case 'O': {
          const s = snapOut(player.src, wi)
          update((d) => (s - d.start_sec >= limits.min_duration_sec && s - d.start_sec <= limits.max_duration_sec && s <= project.proxy.end_sec ? { ...d, end_sec: s } : d))
          return
        }
        case 'c':
        case 'C':
          if (sel.words) update((d) => toggleCut(d, wi, sel.words![0], sel.words![1], derived.removed))
          return
        case 'k':
        case 'K': {
          const track = draft.layout === 'split' ? splitTrack : 0
          const at = player.src
          const b = currentBox(draft, project, track, at)
          update((d) => upsertKeyframe(d.layout === 'auto' || d.layout === 'fit' ? { ...d, layout: 'single' } : d, project, track, at, b))
          return
        }
        case 'Delete':
        case 'Backspace': {
          const track = draft.layout === 'split' ? splitTrack : 0
          const kfs = trackOf(draft, track)
          const idx = sel.kf && sel.kf.track === track && kfs?.[sel.kf.idx] ? sel.kf.idx : kfIndexAt(kfs, player.src)
          if (idx >= 0) {
            e.preventDefault()
            update((d) => deleteKeyframe(d, project, track, idx))
            setSel({ kf: null })
            return
          }
          if (sel.cut !== null && draft.user_cuts[sel.cut]) {
            e.preventDefault()
            const ci = sel.cut
            update((d) => ({ ...d, user_cuts: d.user_cuts.filter((_, j) => j !== ci) }))
            setSel({ cut: null })
          }
          return
        }
        case 'ArrowLeft':
        case 'ArrowRight': {
          e.preventDefault()
          const dir = k === 'ArrowLeft' ? -1 : 1
          if (e.shiftKey) {
            player.seekSource(player.src + dir * 5)
            return
          }
          const words = wi.words
          if (!words.length) return
          // next / previous word start (with a tolerance: proxy time + offset is not exact)
          const src = player.src
          let n = -1
          if (dir > 0) {
            n = words.findIndex((w) => w.start > src + 0.02)
            if (n < 0) n = words.length - 1
          } else {
            for (let i = 0; i < words.length; i++) if (words[i].start < src - 0.02) n = i
            if (n < 0) n = 0
          }
          player.seekSource(words[n].start)
          setSel({ words: [n, n] })
          return
        }
        case 'Escape':
          setSel({ words: null, kf: null, cut: null })
          return
      }
    }
    window.addEventListener('keydown', on)
    return () => window.removeEventListener('keydown', on)
  }, [])
}

function snapIn(t: number, wi: ReturnType<typeof indexWords>) {
  const ws = wi.words
  const k = wordAt(ws, t)
  if (k < 0) return t
  // the word under (or right after) the playhead starts the clip
  const w = ws[k].end < t && ws[k + 1] ? k + 1 : k
  const prev = ws[w - 1]
  const air = prev ? Math.min(0.25, Math.max(0, (ws[w].start - prev.end) / 2)) : 0.25
  return Math.round((ws[w].start - air) * 1000) / 1000
}

function snapOut(t: number, wi: ReturnType<typeof indexWords>) {
  const ws = wi.words
  const k = wordAt(ws, t)
  if (k < 0) return t
  // the word under (or right before) the playhead ends the clip
  const w = ws[k].start > t && k > 0 ? k - 1 : k
  const next = ws[w + 1]
  const air = next ? Math.min(0.3, Math.max(0, (next.start - ws[w].end) / 2)) : 0.3
  return Math.round((ws[w].end + air) * 1000) / 1000
}
