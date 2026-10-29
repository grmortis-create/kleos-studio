// Editor top bar: back link, clip title, versions, draft state, undo/redo,
// Preview and Render (with the running render's progress inline, so nothing
// below moves while it runs).
import { useEffect, useState } from 'react'
import { Link } from 'react-router'
import { ArrowLeft, Check, ChevronDown, Clapperboard, Columns2, Eye, Film, Loader2, Redo2, Square, Undo2 } from 'lucide-react'
import { cn } from '@/lib/format'
import { fmtDur } from '@/lib/clipeditor'
import { Button, IconButton, Kbd, Menu, Tooltip } from '@/components/ui'
import { useEditor } from './store'
import { useRender } from './render'
import { ScoreChip } from './ScorePanel'

function RunLine() {
  const { run, job } = useRender()
  const [now, setNow] = useState(Date.now())
  useEffect(() => {
    if (!run) return
    const id = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(id)
  }, [run])
  if (!run) return null
  const j = job?.job
  const last = job?.events?.[job.events.length - 1]?.message
  const pct = j?.status === 'succeeded' ? 100 : Math.round((j?.progress ?? 0) * 100)
  return (
    <span className="inline-flex min-w-0 items-center gap-1.5 text-accent" role="status" aria-live="polite">
      <Loader2 className="size-3 shrink-0 animate-spin" />
      <span className="shrink-0 font-medium">
        {run.preview ? 'Preview' : 'Render'} {j?.status === 'queued' ? 'queued' : `${pct}%`} · {Math.round((now - run.started) / 1000)} s
      </span>
      <span className="truncate text-fg-3">· {j?.current_stage ? `${j.current_stage}: ` : ''}{last ?? 'starting the engine…'}</span>
    </span>
  )
}

export function TopBar({ backTo, onScore, savedAt }: { backTo: string; onScore: () => void; savedAt: number | null }) {
  const { project, derived, undo, redo, canUndo, canRedo } = useEditor()
  const { start, run, job, starting, play, compare, cancel } = useRender()
  const busy = !!run || starting
  const vs = [...project.versions].sort((a, b) => b.id - a.id)
  const cur = project.clip.current_version
  const pct = run ? (job?.job.status === 'succeeded' ? 1 : job?.job.progress ?? 0) : 0
  return (
    <div className="sticky top-0 z-30 -mx-6 -mt-7 mb-3 border-b border-line bg-[color-mix(in_oklab,var(--bg),transparent_8%)] px-6 py-2.5 backdrop-blur-xl">
      <div className="flex items-center gap-2">
        <Tooltip content="Back to the Shorts clips">
          <Link to={backTo} className="inline-flex size-8 shrink-0 items-center justify-center rounded-lg text-fg-3 hover:bg-surface-2 hover:text-fg" aria-label="Back to the clips">
            <ArrowLeft className="size-4" />
          </Link>
        </Tooltip>
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <Clapperboard className="size-4 shrink-0 text-fg-3" />
            <h1 className="truncate text-[15px] font-semibold text-fg" title={project.clip.title}>
              {project.clip.title || `Clip ${project.clip.id}`}
            </h1>
          </div>
          <div className="flex min-w-0 items-center gap-1.5 text-[11.5px] text-fg-3">
            {run ? (
              <RunLine />
            ) : (
              <>
                <span className="shrink-0 tabular">Short {fmtDur(derived.duration)}</span>
                <span>·</span>
                {derived.dirty ? (
                  <span className="inline-flex items-center gap-1 truncate text-accent">
                    <span className="size-1.5 shrink-0 rounded-full bg-[var(--accent)]" />
                    Edited, not rendered{savedAt ? ' · draft saved in this browser' : ''}
                  </span>
                ) : (
                  <span className="inline-flex items-center gap-1">
                    <Check className="size-3" /> Matches v{cur ?? '–'}
                  </span>
                )}
              </>
            )}
          </div>
        </div>
        <ScoreChip onClick={onScore} />
        <Menu
          trigger={
            <button type="button" className="inline-flex h-8 shrink-0 items-center gap-1.5 rounded-lg border border-line bg-surface-2 px-2.5 text-[12.5px] text-fg hover:border-line-strong" aria-label="Versions">
              <Film className="size-3.5 text-fg-3" />v{cur ?? '–'}
              <span className="text-fg-3">/ {vs.length}</span>
              <ChevronDown className="size-3.5 text-fg-3" />
            </button>
          }
          items={[
            ...vs.slice(0, 12).map((v) => ({
              label: (
                <span className="flex min-w-56 items-center justify-between gap-3">
                  <span>
                    v{v.id} · {v.preview ? 'preview' : v.kind}
                    {v.id === cur ? ' · current' : ''}
                  </span>
                  <span className="text-[11.5px] text-fg-3 tabular">{fmtDur(v.duration_sec ?? 0)}</span>
                </span>
              ),
              icon: <Eye />,
              onSelect: () => play(v.id),
            })),
            { separator: true, label: '' },
            { label: 'Compare A/B…', icon: <Columns2 />, onSelect: () => compare(), disabled: vs.length < 2 },
          ]}
        />
        <div className="flex shrink-0 items-center">
          <Tooltip content={<span>Undo <Kbd>Ctrl</Kbd> <Kbd>Z</Kbd></span>}>
            <IconButton label="Undo" disabled={!canUndo} onClick={undo}>
              <Undo2 className="size-4" />
            </IconButton>
          </Tooltip>
          <Tooltip content={<span>Redo <Kbd>Ctrl</Kbd> <Kbd>Shift</Kbd> <Kbd>Z</Kbd></span>}>
            <IconButton label="Redo" disabled={!canRedo} onClick={redo}>
              <Redo2 className="size-4" />
            </IconButton>
          </Tooltip>
        </div>
        {run && job?.job.status !== 'succeeded' ? (
          <Tooltip content="Stop the render">
            <Button size="sm" variant="secondary" icon={<Square className="size-3.5" />} onClick={() => void cancel()}>
              Stop
            </Button>
          </Tooltip>
        ) : (
          <Tooltip content="Quick 540×960 render of the draft to check it (not made the current version)">
            <Button size="sm" variant="secondary" icon={<Eye className="size-4" />} disabled={busy} loading={starting} onClick={() => void start(true)}>
              Preview
            </Button>
          </Tooltip>
        )}
        <Tooltip content={derived.dirty ? 'Render 1080×1920 (captioned + clean) as a new version and re-score it' : 'Nothing changed since the last render (renders again anyway)'}>
          <Button size="sm" variant="brand" icon={<Film className="size-4" />} disabled={busy} onClick={() => void start(false)} className={cn(!derived.dirty && !busy && 'opacity-80')}>
            Render
          </Button>
        </Tooltip>
      </div>
      {run && (
        <div className="absolute inset-x-0 bottom-0 h-[2px] bg-[color-mix(in_oklab,var(--accent),transparent_80%)]">
          <div className="h-full bg-accent transition-[width] duration-700" style={{ width: `${Math.max(2, pct * 100)}%` }} />
        </div>
      )}
    </div>
  )
}
