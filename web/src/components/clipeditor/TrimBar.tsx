// Exact in / out points: source times you can type, step one word at a time
// (snapped like the engine: word-safe with its lead / tail air), and jump to.
import { useEffect, useState } from 'react'
import { ChevronLeft, ChevronRight, CornerDownLeft } from 'lucide-react'
import { cn } from '@/lib/format'
import { endAfter, fmtDur, fmtTime, r3, startBefore } from '@/lib/clipeditor'
import { IconButton, Tooltip } from '@/components/ui'
import { useEditor, useFieldError } from './store'

function parseTime(s: string): number | null {
  const t = s.trim()
  if (!t) return null
  const m = t.match(/^(?:(\d+):)?(\d+(?:\.\d+)?)$/)
  if (!m) return null
  return (m[1] ? Number(m[1]) * 60 : 0) + Number(m[2])
}

function TimeField({ label, value, onCommit, onStep, onGo, error }: { label: string; value: number; onCommit: (v: number) => void; onStep: (dir: -1 | 1) => void; onGo: () => void; error?: string }) {
  const [text, setText] = useState(fmtTime(value))
  useEffect(() => setText(fmtTime(value)), [value])
  const commit = () => {
    const v = parseTime(text)
    if (v === null) setText(fmtTime(value))
    else onCommit(v)
  }
  return (
    <div className="flex items-center gap-1">
      <span className="w-7 text-[11.5px] font-medium text-fg-3">{label}</span>
      <Tooltip content="One word earlier">
        <IconButton label={`${label}: one word earlier`} size="sm" onClick={() => onStep(-1)}>
          <ChevronLeft className="size-4" />
        </IconButton>
      </Tooltip>
      <input
        value={text}
        onChange={(e) => setText(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => {
          if (e.key === 'Enter') commit()
          if (e.key === 'Escape') setText(fmtTime(value))
        }}
        aria-label={`${label} point (m:ss.cc of the source)`}
        aria-invalid={!!error}
        className={cn(
          'h-7 w-[78px] rounded-md border bg-surface-2 px-1.5 text-center font-mono text-[12px] text-fg tabular outline-none focus:border-accent focus:ring-2 focus:ring-accent/25',
          error ? 'border-[var(--critical)]' : 'border-line',
        )}
      />
      <Tooltip content="One word later">
        <IconButton label={`${label}: one word later`} size="sm" onClick={() => onStep(1)}>
          <ChevronRight className="size-4" />
        </IconButton>
      </Tooltip>
      <Tooltip content={`Go to the ${label.toLowerCase()} point`}>
        <IconButton label={`Go to ${label}`} size="sm" onClick={onGo}>
          <CornerDownLeft className="size-3.5" />
        </IconButton>
      </Tooltip>
    </div>
  )
}

export function TrimBar() {
  const { draft, update, wi, project, player, derived } = useEditor()
  const startErr = useFieldError('start_sec')
  const endErr = useFieldError('end_sec')
  const words = wi.words
  const { min_duration_sec: minD, max_duration_sec: maxD } = project.limits
  const lo = project.proxy.start_sec
  const hi = Math.min(project.proxy.end_sec, project.source.duration)

  const setStart = (s: number) =>
    update((d) => {
      const v = r3(Math.max(lo, Math.min(s, d.end_sec - minD)))
      return d.end_sec - v > maxD ? d : { ...d, start_sec: v }
    })
  const setEnd = (e: number) =>
    update((d) => {
      const v = r3(Math.min(hi, Math.max(e, d.start_sec + minD)))
      return v - d.start_sec > maxD ? d : { ...d, end_sec: v }
    })
  const stepStart = (dir: -1 | 1) => {
    // the first word of the clip, then one word earlier / later
    const k = words.findIndex((w) => w.start >= draft.start_sec - 0.01)
    const n = Math.max(0, Math.min(words.length - 1, (k < 0 ? words.length - 1 : k) + dir))
    if (words[n]) setStart(startBefore(words[n], words[n - 1]))
  }
  const stepEnd = (dir: -1 | 1) => {
    let k = -1
    for (let i = words.length - 1; i >= 0; i--)
      if (words[i].end <= draft.end_sec + 0.01) {
        k = i
        break
      }
    const n = Math.max(0, Math.min(words.length - 1, (k < 0 ? 0 : k) + dir))
    if (words[n]) setEnd(endAfter(words[n], words[n + 1]))
  }
  const len = draft.end_sec - draft.start_sec
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5 border-t border-line pt-2">
      <TimeField label="In" value={draft.start_sec} onCommit={setStart} onStep={stepStart} onGo={() => player.seekSource(draft.start_sec)} error={startErr} />
      <TimeField label="Out" value={draft.end_sec} onCommit={setEnd} onStep={stepEnd} onGo={() => player.seekSource(Math.max(draft.start_sec, draft.end_sec - 2))} error={endErr} />
      <div className="ml-auto text-right text-[11.5px] leading-tight text-fg-3 tabular">
        <div>
          window <span className="text-fg-2">{fmtDur(len)}</span> → Short <span className="font-semibold text-fg">{fmtDur(derived.duration)}</span>
        </div>
        {(startErr || endErr) && <div className="text-critical-text">{startErr ?? endErr}</div>}
      </div>
    </div>
  )
}
