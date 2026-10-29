// Preview / final render through the engine (POST clips/{id}/render, then
// GET jobs/{id} every second), the version list, a version player and the
// A/B compare of two versions.
import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Columns2, Download, FileArchive, Film, Pause, Play } from 'lucide-react'
import { ago, bytes, cn } from '@/lib/format'
import { engine, EngineError, fmtDur, renderBody, type EngineJob, type Version } from '@/lib/clipeditor'
import { Badge, Button, Dialog, IconButton, Menu, Segmented, Select, Tooltip } from '@/components/ui'
import { useEditor } from './store'

interface RenderRun {
  jobId: number
  preview: boolean
  summary: string
  duration: number
  started: number
}

interface RenderApi {
  run: RenderRun | null
  job: EngineJob | undefined
  start: (preview: boolean) => Promise<void>
  cancel: () => Promise<void>
  starting: boolean
  /** Open the player for a version. */
  play: (vid: number, variant?: 'captioned' | 'clean') => void
  compare: (a?: number, b?: number) => void
}

const Ctx = createContext<RenderApi | null>(null)
export const useRender = () => {
  const v = useContext(Ctx)
  if (!v) throw new Error('useRender outside RenderProvider')
  return v
}

/** Which tab shows a field the engine rejected. */
export function tabOfField(field: string): 'captions' | 'frame' | 'text' | 'speed' | null {
  if (field.startsWith('captions')) return 'captions'
  if (field.startsWith('title_card') || field.startsWith('hook_text')) return 'text'
  if (field.startsWith('speed')) return 'speed'
  if (field.startsWith('layout') || field.startsWith('crop_keyframes') || field.startsWith('split_keyframes')) return 'frame'
  return null
}

export function RenderProvider({ children, onFieldError }: { children: ReactNode; onFieldError: (field: string) => void }) {
  const ed = useEditor()
  const { clipId, draft, base, wi, derived, setServerErrors } = ed
  const qc = useQueryClient()
  const [run, setRun] = useState<RenderRun | null>(null)
  const [starting, setStarting] = useState(false)
  const [player, setPlayer] = useState<{ vid: number; variant: 'captioned' | 'clean' } | null>(null)
  const [cmp, setCmp] = useState<{ a?: number; b?: number } | null>(null)
  const handled = useRef<number | null>(null)

  const jobQ = useQuery({
    queryKey: ['engine-job', run?.jobId],
    queryFn: () => engine.job(run!.jobId),
    enabled: !!run,
    refetchInterval: (q) => {
      const s = q.state.data?.job.status
      return s === 'succeeded' || s === 'failed' || s === 'cancelled' ? false : 1000
    },
  })

  useEffect(() => {
    const j = jobQ.data?.job
    if (!run || !j || handled.current === run.jobId) return
    if (j.status === 'succeeded') {
      handled.current = run.jobId
      const vid = j.result?.version
      qc.invalidateQueries({ queryKey: ['clip-project', clipId] })
      if (run.preview) {
        toast.success('Preview ready', { description: run.summary })
        if (vid) setPlayer({ vid, variant: 'captioned' })
      } else {
        qc.invalidateQueries({ queryKey: ['clip-rating', clipId] })
        qc.invalidateQueries({ queryKey: ['clip-jobs'] })
        toast.success(`Version ${vid ?? ''} rendered`, { description: `${run.summary} · the score is updating` })
      }
      setTimeout(() => setRun((r) => (r?.jobId === run.jobId ? null : r)), 1200)
    } else if (j.status === 'failed') {
      handled.current = run.jobId
      toast.error(run.preview ? 'Preview failed' : 'Render failed', { description: (j.error ?? '').split('\n')[0] || 'The engine stopped.' })
      setRun(null)
    } else if (j.status === 'cancelled') {
      handled.current = run.jobId
      toast('Render stopped')
      setRun(null)
    }
  }, [jobQ.data, run, qc, clipId])

  const start = useCallback(
    async (preview: boolean) => {
      if (run || starting) return
      const errs = Object.entries(derived.errors)
      if (errs.length) {
        const [field, msg] = errs[0]
        setServerErrors({ [field]: msg })
        onFieldError(field)
        toast.error('Fix this first', { description: `${field}: ${msg}` })
        return
      }
      setStarting(true)
      try {
        const body = { ...renderBody(draft, base, wi), preview }
        const a = await engine.render(clipId, body)
        handled.current = null
        setRun({ jobId: a.job_id, preview, summary: a.summary, duration: a.duration_sec, started: Date.now() })
      } catch (e) {
        if (e instanceof EngineError && e.field) {
          setServerErrors({ [e.field]: e.message.replace(new RegExp(`^${e.field.replace(/[[\].]/g, '\\$&')}:\\s*`), '') })
          onFieldError(e.field)
          toast.error('The engine refused this edit', { description: e.message })
        } else {
          toast.error(preview ? 'Could not start the preview' : 'Could not start the render', { description: e instanceof Error ? e.message : String(e) })
        }
      } finally {
        setStarting(false)
      }
    },
    [run, starting, derived.errors, draft, base, wi, clipId, setServerErrors, onFieldError],
  )

  const cancel = useCallback(async () => {
    if (!run) return
    try {
      await engine.cancel(run.jobId)
    } catch (e) {
      toast.error('Could not stop the render', { description: e instanceof Error ? e.message : String(e) })
    }
  }, [run])

  const value: RenderApi = {
    run,
    job: jobQ.data,
    start,
    cancel,
    starting,
    play: (vid, variant = 'captioned') => setPlayer({ vid, variant }),
    compare: (a, b) => setCmp({ a, b }),
  }
  return (
    <Ctx.Provider value={value}>
      {children}
      {player && <VersionPlayer vid={player.vid} variant={player.variant} onClose={() => setPlayer(null)} onVariant={(v) => setPlayer({ ...player, variant: v })} />}
      {cmp && <CompareDialog a={cmp.a} b={cmp.b} onClose={() => setCmp(null)} />}
    </Ctx.Provider>
  )
}

const versionUrl = (clipId: string, vid: number, variant: string) => engine.url(`clips/${clipId}/versions/${vid}/file?variant=${variant}`)

function VersionPlayer({ vid, variant, onClose, onVariant }: { vid: number; variant: 'captioned' | 'clean'; onClose: () => void; onVariant: (v: 'captioned' | 'clean') => void }) {
  const { clipId, project } = useEditor()
  const v = project.versions.find((x) => x.id === vid)
  const hasClean = v?.variants?.includes('clean')
  return (
    <Dialog
      open
      onOpenChange={(o) => !o && onClose()}
      size="md"
      title={`Version ${vid}${v?.preview ? ' · preview' : ''}`}
      description={v ? `${v.summary} · ${fmtDur(v.duration_sec ?? 0)}${v.preview ? ' · 540×960 quick render' : ''}` : 'Rendering finished'}
      footer={
        <>
          {hasClean && (
            <Segmented
              size="sm"
              value={variant}
              onChange={onVariant}
              options={[
                { value: 'captioned', label: 'Captioned' },
                { value: 'clean', label: 'Clean' },
              ]}
            />
          )}
          <div className="flex-1" />
          <a href={versionUrl(clipId, vid, variant)} download className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-line px-3 text-[13px] text-fg hover:bg-surface-2">
            <Download className="size-4" /> Download
          </a>
          <Button variant="primary" size="sm" onClick={onClose}>
            Close
          </Button>
        </>
      }
    >
      <div className="flex justify-center">
        <video key={`${vid}-${variant}`} src={versionUrl(clipId, vid, variant)} controls autoPlay playsInline className="max-h-[68vh] rounded-xl bg-black" style={{ aspectRatio: '9 / 16' }} />
      </div>
    </Dialog>
  )
}

function CompareDialog({ a, b, onClose }: { a?: number; b?: number; onClose: () => void }) {
  const { clipId, project } = useEditor()
  const vs = [...project.versions].sort((x, y) => y.id - x.id)
  const [va, setVa] = useState(String(a ?? vs[1]?.id ?? vs[0]?.id ?? ''))
  const [vb, setVb] = useState(String(b ?? vs[0]?.id ?? ''))
  const [varA, setVarA] = useState<'captioned' | 'clean'>('captioned')
  const [varB, setVarB] = useState<'captioned' | 'clean'>('captioned')
  const refA = useRef<HTMLVideoElement>(null)
  const refB = useRef<HTMLVideoElement>(null)
  const [playing, setPlaying] = useState(false)
  const opts = vs.map((v) => ({ value: String(v.id), label: `v${v.id} · ${v.kind}${v.preview ? ' (preview)' : ''}${v.id === project.clip.current_version ? ' · current' : ''}` }))
  const both = (fn: (v: HTMLVideoElement) => void) => [refA.current, refB.current].forEach((v) => v && fn(v))
  const side = (vid: string, setVid: (v: string) => void, variant: 'captioned' | 'clean', setVariant: (v: 'captioned' | 'clean') => void, ref: React.RefObject<HTMLVideoElement | null>, label: string) => {
    const v = vs.find((x) => String(x.id) === vid)
    return (
      <div className="min-w-0 flex-1 space-y-2">
        <div className="flex items-center gap-2">
          <Badge tone="accent">{label}</Badge>
          <Select size="sm" className="min-w-0 flex-1" value={vid} onChange={setVid} options={opts} ariaLabel={`Version ${label}`} />
          {v?.variants?.includes('clean') && (
            <Segmented
              size="sm"
              value={variant}
              onChange={setVariant}
              options={[
                { value: 'captioned', label: 'CC' },
                { value: 'clean', label: 'Clean' },
              ]}
            />
          )}
        </div>
        <video ref={ref} key={`${vid}-${variant}`} src={vid ? versionUrl(clipId, Number(vid), variant) : undefined} playsInline controls className="mx-auto max-h-[60vh] rounded-xl bg-black" style={{ aspectRatio: '9 / 16' }} />
        {v && <p className="text-center text-[11.5px] text-fg-3">{v.summary} · {fmtDur(v.duration_sec ?? 0)}</p>}
      </div>
    )
  }
  return (
    <Dialog
      open
      onOpenChange={(o) => !o && onClose()}
      size="xl"
      title="Compare versions"
      description="A/B side by side. Play both from the start to judge the hook and the pacing."
      footer={
        <>
          <Button
            size="sm"
            variant="secondary"
            icon={playing ? <Pause className="size-4" /> : <Play className="size-4" />}
            onClick={() => {
              if (playing) both((v) => v.pause())
              else
                both((v) => {
                  v.currentTime = 0
                  void v.play()
                })
              setPlaying(!playing)
            }}
          >
            {playing ? 'Pause both' : 'Play both from the start'}
          </Button>
          <Button variant="primary" size="sm" onClick={onClose}>
            Close
          </Button>
        </>
      }
    >
      <div className="flex gap-4">
        {side(va, setVa, varA, setVarA, refA, 'A')}
        {side(vb, setVb, varB, setVarB, refB, 'B')}
      </div>
    </Dialog>
  )
}

/** The rendered versions with play, compare and downloads. */
export function VersionsPanel() {
  const { clipId, project } = useEditor()
  const { play, compare } = useRender()
  const vs = [...project.versions].sort((x, y) => y.id - x.id)
  const cur = project.clip.current_version
  const dl = (vid: number, v: Version) => {
    const items = [
      { label: 'Captioned MP4', icon: <Film />, href: versionUrl(clipId, vid, 'captioned') },
      ...(v.variants?.includes('clean') ? [{ label: 'Clean MP4 (no text)', icon: <Film />, href: versionUrl(clipId, vid, 'clean') }] : []),
      { label: 'Captions SRT', icon: <Download />, href: engine.url(`clips/${clipId}/versions/${vid}/captions.srt`) },
      { label: 'Captions VTT', icon: <Download />, href: engine.url(`clips/${clipId}/versions/${vid}/captions.vtt`) },
    ]
    return items
  }
  return (
    <div>
      <div className="flex items-center justify-between gap-2 px-4 pt-3.5 pb-2">
        <span className="text-[13px] font-semibold text-fg">Versions</span>
        <div className="flex items-center gap-1.5">
          <Button size="xs" variant="ghost" icon={<Columns2 className="size-3.5" />} disabled={vs.length < 2} onClick={() => compare()}>
            Compare A/B
          </Button>
          <a
            href={engine.url(`clips/${clipId}/package.zip`)}
            download
            className={cn('inline-flex h-7 items-center gap-1 rounded-md border border-line px-2 text-xs font-medium text-fg hover:bg-surface-2', !cur && 'pointer-events-none opacity-40')}
            title="captioned.mp4, clean.mp4, SRT, VTT, metadata and a 1080×1920 thumbnail of the current version"
          >
            <FileArchive className="size-3.5" /> Package ZIP
          </a>
        </div>
      </div>
      {vs.length === 0 ? (
        <p className="px-4 pb-4 text-[12.5px] text-fg-3">No renders yet.</p>
      ) : (
        <ul className="max-h-[280px] divide-y divide-[var(--line)] overflow-y-auto border-t border-line">
          {vs.map((v) => (
            <li key={v.id} className={cn('flex items-center gap-3 px-4 py-2', v.id === cur && 'bg-accent-soft/40')}>
              <button
                type="button"
                onClick={() => play(v.id)}
                className="relative flex h-12 w-[27px] shrink-0 items-center justify-center rounded-md bg-surface-3 text-fg-2 hover:text-fg"
                aria-label={`Play version ${v.id}`}
              >
                <Play className="size-3.5" />
              </button>
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-1.5 text-[12.5px]">
                  <span className="font-semibold text-fg">v{v.id}</span>
                  <Badge tone={v.preview ? 'neutral' : v.kind === 'auto' ? 'info' : 'accent'}>{v.preview ? 'preview' : v.kind}</Badge>
                  {v.id === cur && <Badge tone="good">current</Badge>}
                  <span className="text-fg-3">{ago(v.created_at)}</span>
                  <span className="text-fg-3 tabular">· {fmtDur(v.duration_sec ?? 0)}</span>
                  {v.size_bytes?.['captioned.mp4'] ? <span className="text-fg-3 tabular">· {bytes(v.size_bytes['captioned.mp4'])}</span> : null}
                </div>
                <div className="truncate text-[11.5px] text-fg-3">{v.summary}</div>
              </div>
              <Tooltip content="Compare with the current version">
                <IconButton label="Compare" size="sm" disabled={!cur || v.id === cur} onClick={() => compare(v.id, cur ?? undefined)}>
                  <Columns2 className="size-4" />
                </IconButton>
              </Tooltip>
              <Menu
                trigger={
                  <IconButton label={`Downloads of version ${v.id}`} size="sm">
                    <Download className="size-4" />
                  </IconButton>
                }
                items={dl(v.id, v)}
              />
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
