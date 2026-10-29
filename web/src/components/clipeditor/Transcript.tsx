// Text-based editing: the transcript of the padded window as word tokens.
// Click = seek, shift-click / drag = select, C = cut (struck through,
// restorable), double-click = fix the caption text of a word.
import { useEffect, useMemo, useRef, useState } from 'react'
import { ArrowLeftToLine, ArrowRightToLine, Scissors, Undo2 } from 'lucide-react'
import { cn } from '@/lib/format'
import { endAfter, fmtDur, fmtTime, isFiller, r3, startBefore, type Draft, type Word, type WordIndex } from '@/lib/clipeditor'
import { Button, Slider, Switch, Tooltip } from '@/components/ui'
import { useEditor, useFieldError, type CutReason } from './store'

/** Cut or restore transcript words (positions a..b in wi.words). */
export function toggleCut(d: Draft, wi: WordIndex, a: number, b: number, removed: Map<number, CutReason>): Draft {
  const words = wi.words.slice(Math.min(a, b), Math.max(a, b) + 1).filter((w) => w.end > d.start_sec && w.start < d.end_sec)
  if (!words.length) return d
  const userCut = (w: Word) => d.cut_words.includes(w.i) || removed.get(w.i) === 'user'
  if (words.every(userCut)) {
    // restore: drop the words and carve them out of any raw cut range
    const ids = new Set(words.map((w) => w.i))
    let raw = d.user_cuts
    for (const w of words) {
      const next: [number, number][] = []
      for (const [s, e] of raw) {
        if (e <= w.start - 0.02 || s >= w.end + 0.02) next.push([s, e])
        else {
          if (w.start - 0.02 - s >= 0.1) next.push([s, r3(w.start - 0.02)])
          if (e - (w.end + 0.02) >= 0.1) next.push([r3(w.end + 0.02), e])
        }
      }
      raw = next
    }
    return { ...d, cut_words: d.cut_words.filter((i) => !ids.has(i)), user_cuts: raw }
  }
  return { ...d, cut_words: [...new Set([...d.cut_words, ...words.map((w) => w.i)])].sort((x, y) => x - y) }
}

export function Transcript() {
  const { wi, draft, derived, update, sel, setSel, player, project, base } = useEditor()
  const boxRef = useRef<HTMLDivElement>(null)
  const tokenRefs = useRef<Map<number, HTMLSpanElement>>(new Map())
  const anchor = useRef<number | null>(null)
  const dragging = useRef(false)
  const [editing, setEditing] = useState<number | null>(null)
  const cutErr = useFieldError('cuts', 'cut_words', 'remove_fillers', 'tighten_silences')

  // paragraphs from the transcript segments
  const paragraphs = useMemo(() => {
    const segs = project.transcript.segments
    const out: number[][] = []
    let cur: number[] = []
    let seg = -1
    wi.words.forEach((w, k) => {
      const m = (w.start + w.end) / 2
      let s = segs.findIndex((x) => m >= x.start && m < x.end)
      if (s < 0) s = seg
      if (s !== seg && cur.length) {
        out.push(cur)
        cur = []
      }
      seg = s
      cur.push(k)
    })
    if (cur.length) out.push(cur)
    return out
  }, [wi.words, project.transcript.segments])

  const gaps = useMemo(() => {
    const m = new Map<number, number>()
    for (const s of project.silences) {
      const k = wi.words.findIndex((w) => Math.abs(w.start - s.end) < 0.02)
      if (k > 0) m.set(k, s.duration)
    }
    return m
  }, [project.silences, wi.words])

  // highlight the word under the playhead (no React render per frame)
  useEffect(() => {
    let last: HTMLSpanElement | undefined
    return player.onFrame(({ src, playing }) => {
      let k = -1
      for (let i = 0; i < wi.words.length; i++) {
        if (wi.words[i].start <= src + 0.01 && src < wi.words[i].end + 0.05) {
          k = i
          break
        }
        if (wi.words[i].start > src) break
      }
      const el = k >= 0 ? tokenRefs.current.get(k) : undefined
      if (el === last) return
      if (last) delete last.dataset.active
      if (el) {
        el.dataset.active = '1'
        const box = boxRef.current
        if (playing && box) {
          const top = el.offsetTop - box.offsetTop
          if (top < box.scrollTop || top > box.scrollTop + box.clientHeight - 30) box.scrollTop = Math.max(0, top - box.clientHeight / 3)
        }
      }
      last = el
    })
  }, [player, wi.words])

  useEffect(() => {
    const up = () => {
      dragging.current = false
    }
    window.addEventListener('pointerup', up)
    return () => window.removeEventListener('pointerup', up)
  }, [])

  const kOf = (e: React.SyntheticEvent) => {
    const t = (e.target as HTMLElement).closest('[data-k]') as HTMLElement | null
    return t ? Number(t.dataset.k) : null
  }

  const onDown = (e: React.PointerEvent) => {
    const k = kOf(e)
    if (k === null || e.button !== 0) return
    if (e.shiftKey && anchor.current !== null) {
      setSel({ words: [Math.min(anchor.current, k), Math.max(anchor.current, k)] })
      return
    }
    anchor.current = k
    dragging.current = true
    setSel({ words: [k, k] })
    player.seekSource(wi.words[k].start)
  }
  const onOver = (e: React.PointerEvent) => {
    if (!dragging.current || anchor.current === null) return
    const k = kOf(e)
    if (k === null) return
    setSel({ words: [Math.min(anchor.current, k), Math.max(anchor.current, k)] })
  }

  const [sa, sb] = sel.words ?? [-1, -2]
  const selWords = sel.words ? wi.words.slice(sa, sb + 1) : []
  const selInClip = selWords.filter((w) => w.end > draft.start_sec && w.start < draft.end_sec)
  const allCut = selInClip.length > 0 && selInClip.every((w) => derived.removed.get(w.i) === 'user')
  const fillerCount = useMemo(
    () => wi.words.filter((w) => isFiller(w.word) && w.end > draft.start_sec && w.start < draft.end_sec).length,
    [wi.words, draft.start_sec, draft.end_sec],
  )
  const windowLen = draft.end_sec - draft.start_sec
  const lastRender = project.edit_map.duration_sec
  const edits = draft.captions.word_edits
  const limits = project.limits

  const commitEdit = (w: Word, text: string) => {
    const clean = text.split(/\s+/).filter(Boolean).join(' ').slice(0, limits.word_chars)
    update((d) => {
      const we = { ...d.captions.word_edits }
      if (clean === w.word) delete we[String(w.i)]
      else we[String(w.i)] = clean
      return { ...d, captions: { ...d.captions, word_edits: we } }
    })
    setEditing(null)
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-2 border-b border-line px-4 py-2.5">
        <Tooltip content={<span>{allCut ? 'Restore the selected words' : 'Cut the selected words'} <kbd className="ml-1 font-mono text-fg-3">C</kbd></span>}>
          <Button
            size="xs"
            variant={allCut ? 'secondary' : 'outline'}
            disabled={!selInClip.length}
            icon={allCut ? <Undo2 className="size-3.5" /> : <Scissors className="size-3.5" />}
            onClick={() => sel.words && update((d) => toggleCut(d, wi, sa, sb, derived.removed))}
          >
            {allCut ? 'Restore' : 'Cut'}
          </Button>
        </Tooltip>
        <Tooltip content="Start the clip on the first selected word">
          <Button
            size="xs"
            variant="ghost"
            disabled={!selWords.length}
            icon={<ArrowLeftToLine className="size-3.5" />}
            onClick={() => {
              const w = selWords[0]
              const s = startBefore(w, wi.words[sa - 1])
              update((d) => (d.end_sec - s >= limits.min_duration_sec && d.end_sec - s <= limits.max_duration_sec ? { ...d, start_sec: Math.max(project.proxy.start_sec, s) } : d))
            }}
          >
            Start here
          </Button>
        </Tooltip>
        <Tooltip content="End the clip on the last selected word">
          <Button
            size="xs"
            variant="ghost"
            disabled={!selWords.length}
            icon={<ArrowRightToLine className="size-3.5" />}
            onClick={() => {
              const w = selWords[selWords.length - 1]
              const e = endAfter(w, wi.words[sb + 1])
              update((d) => (e - d.start_sec >= limits.min_duration_sec && e - d.start_sec <= limits.max_duration_sec ? { ...d, end_sec: Math.min(project.proxy.end_sec, e) } : d))
            }}
          >
            End here
          </Button>
        </Tooltip>
        {selWords.length > 0 && (
          <span className="text-[11.5px] text-fg-3 tabular">
            {selWords.length} word{selWords.length === 1 ? '' : 's'} · {fmtTime(selWords[0].start)}–{fmtTime(selWords[selWords.length - 1].end)}
          </span>
        )}
        <div className="flex-1" />
        <span className="text-[11.5px] text-fg-3">Double-click a word to fix its caption</span>
      </div>
      <div className="flex flex-wrap items-center gap-x-5 gap-y-2 border-b border-line px-4 py-2.5">
        <Switch
          checked={draft.remove_fillers}
          onChange={(v) => update((d) => ({ ...d, remove_fillers: v }))}
          label={<span className="text-[13px]">Remove all fillers</span>}
          hint={`${fillerCount} um / uh in the clip`}
          className="items-center"
        />
        <div className="flex items-center gap-3">
          <Switch
            checked={draft.tighten_silences.enabled}
            onChange={(v) => update((d) => ({ ...d, tighten_silences: { ...d.tighten_silences, enabled: v } }))}
            label={<span className="text-[13px]">Tighten silences</span>}
            hint={`pauses over ${(draft.tighten_silences.max_pause_sec ?? 0.7).toFixed(1)} s → 0.26 s`}
            className="items-center"
          />
          {draft.tighten_silences.enabled && (
            <Slider
              className="w-28"
              ariaLabel="Longest pause kept"
              min={limits.max_pause_sec[0]}
              max={limits.max_pause_sec[1]}
              step={0.1}
              value={draft.tighten_silences.max_pause_sec ?? 0.7}
              onChange={(v) => update((d) => ({ ...d, tighten_silences: { enabled: true, max_pause_sec: Math.round(v * 10) / 10 } }), 'max-pause')}
            />
          )}
        </div>
        <div className="ml-auto text-right text-[12px] leading-tight">
          <div className="font-semibold text-fg tabular">
            Output {fmtDur(derived.duration)}
            {windowLen - derived.duration * draft.speed > 0.05 && <span className="font-normal text-fg-3"> ({(windowLen - derived.duration * draft.speed).toFixed(1)} s cut)</span>}
          </div>
          <div className="text-fg-3 tabular">
            {derived.cuts.length} cut{derived.cuts.length === 1 ? '' : 's'} · last render {fmtDur(lastRender)}
            {derived.dirty ? ' · edited' : ''}
          </div>
        </div>
      </div>
      {(cutErr || derived.errors.end_sec) && <p className="border-b border-line px-4 py-1.5 text-[12px] text-critical-text">{cutErr ?? derived.errors.end_sec}</p>}
      <div
        ref={boxRef}
        className="min-h-0 flex-1 overflow-y-auto px-4 py-3 text-[14.5px] leading-[1.9] select-none"
        onPointerDown={onDown}
        onPointerOver={onOver}
        onDoubleClick={(e) => {
          const k = kOf(e)
          if (k !== null) setEditing(k)
        }}
      >
        {paragraphs.map((p, pi) => (
          <p key={pi} className="mb-2">
            <button
              type="button"
              tabIndex={-1}
              className="mr-1.5 rounded px-1 align-[1px] font-mono text-[10.5px] text-fg-3 hover:bg-surface-2 hover:text-fg"
              onPointerDown={(e) => e.stopPropagation()}
              onClick={() => player.seekSource(wi.words[p[0]].start)}
            >
              {fmtTime(wi.words[p[0]].start, 0)}
            </button>
            {p.map((k) => {
              const w = wi.words[k]
              const inClip = w.end > draft.start_sec && w.start < draft.end_sec
              const why = derived.removed.get(w.i)
              const filler = isFiller(w.word)
              const edited = String(w.i) in edits
              const shown = edited ? edits[String(w.i)] : w.word
              const selected = k >= sa && k <= sb
              const gap = gaps.get(k)
              const baseEdited = String(w.i) in (base.captions?.word_edits ?? {})
              return (
                <span key={w.i}>
                  {gap !== undefined && (
                    <span
                      className={cn(
                        'mx-0.5 inline-block rounded px-1 align-[1px] font-mono text-[10px] leading-4',
                        gap >= 0.8 ? 'bg-[color-mix(in_oklab,var(--warning),transparent_82%)] text-fg-2' : 'bg-surface-3 text-fg-3',
                      )}
                      title={`${gap.toFixed(2)} s pause`}
                    >
                      {gap.toFixed(1)}s
                    </span>
                  )}
                  {editing === k ? (
                    <WordEditor word={w} initial={shown} max={limits.word_chars} onDone={(t) => (t === null ? setEditing(null) : commitEdit(w, t))} />
                  ) : (
                    <span
                      data-k={k}
                      ref={(el) => {
                        if (el) tokenRefs.current.set(k, el)
                        else tokenRefs.current.delete(k)
                      }}
                      title={`${fmtTime(w.start)}–${fmtTime(w.end)}${edited ? ` · caption: “${shown || '(hidden)'}” (heard: ${w.word})` : ''}${why ? ` · cut (${why === 'user' ? 'yours' : why})` : ''}`}
                      className={cn(
                        'cursor-pointer rounded-[4px] px-px py-[1px] transition-colors data-[active=1]:bg-accent data-[active=1]:text-accent-fg',
                        !inClip && 'text-fg-3 opacity-55',
                        inClip && !why && 'text-fg',
                        why === 'user' && 'text-critical-text line-through decoration-2 opacity-80',
                        (why === 'filler' || why === 'silence') && 'text-fg-3 line-through',
                        filler && !why && 'bg-[color-mix(in_oklab,var(--warning),transparent_78%)]',
                        edited && 'underline decoration-dotted decoration-[var(--accent)] underline-offset-4',
                        edited && !shown && 'italic',
                        selected && 'bg-accent-soft ring-1 ring-[var(--accent)]',
                        baseEdited && !edited && 'decoration-dashed',
                      )}
                    >
                      {shown || w.word}
                    </span>
                  )}{' '}
                </span>
              )
            })}
          </p>
        ))}
        {!wi.words.length && <p className="py-8 text-center text-[13px] text-fg-3">No transcript for this clip.</p>}
      </div>
    </div>
  )
}

function WordEditor({ word, initial, max, onDone: done }: { word: Word; initial: string; max: number; onDone: (t: string | null) => void }) {
  const ref = useRef<HTMLInputElement>(null)
  const finished = useRef(false)
  const onDone = (t: string | null) => {
    if (finished.current) return
    finished.current = true
    done(t)
  }
  useEffect(() => {
    ref.current?.focus()
    ref.current?.select()
  }, [])
  return (
    <input
      ref={ref}
      defaultValue={initial}
      maxLength={max}
      aria-label={`Caption text for “${word.word}” (empty hides it)`}
      data-kbd-local
      className="mx-0.5 inline-block w-[9ch] min-w-[6ch] rounded border border-accent bg-surface-2 px-1 py-0 text-[14px] text-fg outline-none focus:ring-2 focus:ring-accent/25"
      style={{ width: `${Math.max(6, initial.length + 2)}ch` }}
      onPointerDown={(e) => e.stopPropagation()}
      onKeyDown={(e) => {
        e.stopPropagation()
        if (e.key === 'Enter') onDone(e.currentTarget.value)
        if (e.key === 'Escape') onDone(null)
      }}
      onBlur={(e) => onDone(e.currentTarget.value)}
    />
  )
}
