// Source viewer: the proxy video with the 9:16 crop (or the two 9:8 split
// crops) drawn over it. Drag to move, corner handles to resize with the
// panel aspect locked; keyframe controls underneath.
import { useCallback, useEffect, useRef, useState } from 'react'
import { ChevronLeft, ChevronRight, Diamond, Eye, EyeOff, Loader2, ScanFace, Sparkles, Trash2, TriangleAlert } from 'lucide-react'
import { cn } from '@/lib/format'
import { useLocalState } from '@/lib/hooks'
import { engine, fmtTime, type Box, type Ease, type Layout } from '@/lib/clipeditor'
import { IconButton, Segmented, Select, Tooltip } from '@/components/ui'
import { useEditor, useFieldError, usePlayerStatus } from './store'
import { frameLayout } from './frame'
import { TrimBar } from './TrimBar'
import { aspectOf, currentBox, deleteKeyframe, kfIndexAt, moveBox, resizeBox, setBoxAt, setEase, trackOf, upsertKeyframe, zoomBox } from './keyframes'

type Corner = 'nw' | 'ne' | 'sw' | 'se'

const EASE_OPTIONS = [
  { value: 'ease_in_out', label: 'Smooth (ease in-out)' },
  { value: 'linear', label: 'Linear' },
  { value: 'hold', label: 'Hold, then jump' },
]

export const LAYOUT_OPTIONS: { value: Layout; label: string }[] = [
  { value: 'auto', label: 'Smart' },
  { value: 'single', label: 'Single' },
  { value: 'split', label: 'Split' },
  { value: 'fit', label: 'Fit' },
]

export function SourceViewer() {
  const { clipId, project, draft, update, player, dragRef, splitTrack, setSplitTrack, mediaKey } = useEditor()
  const { width: W, height: H } = project.source
  const wrapRef = useRef<HTMLDivElement>(null)
  const maskRef = useRef<SVGPathElement>(null)
  const boxRefs = useRef<(HTMLDivElement | null)[]>([null, null])
  const facesRef = useRef<SVGGElement>(null)
  const [showFaces, setShowFaces] = useLocalState('clipedit-faces', true)
  const [state, setState] = useState<'loading' | 'ready' | 'error'>('loading')
  const editable = draft.layout === 'single' || draft.layout === 'split'
  const aspect = aspectOf(project, draft.layout)

  const videoRef = useCallback(
    (v: HTMLVideoElement | null) => {
      player.attach(v)
    },
    [player],
  )

  // per frame: position the crop boxes, the dimming mask and the faces
  useEffect(() => {
    const faces = project.analysis.faces ?? []
    let lastFace: unknown = null
    return player.onFrame(({ src }) => {
      const lay = frameLayout(draft, project, src, { boxes: dragRef.current })
      const boxes: Box[] = lay.kind === 'crop' ? lay.views.map((v) => v.src) : []
      boxRefs.current.forEach((el, j) => {
        if (!el) return
        const b = boxes[j]
        if (!b) {
          el.style.display = 'none'
          return
        }
        el.style.display = ''
        el.style.left = `${b[0] * 100}%`
        el.style.top = `${b[1] * 100}%`
        el.style.width = `${b[2] * 100}%`
        el.style.height = `${b[3] * 100}%`
      })
      if (maskRef.current) {
        const holes = boxes.map((b) => `M${b[0]} ${b[1]}h${b[2]}v${b[3]}h${-b[2]}z`).join('')
        maskRef.current.setAttribute('d', boxes.length ? `M0 0H1V1H0z${holes}` : '')
      }
      const g = facesRef.current
      if (g) {
        let best: [number, number[][]] | undefined
        let bestD = 0.4
        for (const f of faces) {
          const dd = Math.abs(f[0] - src)
          if (dd < bestD) {
            bestD = dd
            best = f
          }
        }
        if (best === lastFace) return
        lastFace = best ?? null
        const rects = best?.[1] ?? []
        g.innerHTML = rects
          .map(
            (r) =>
              `<rect x="${r[0]}" y="${r[1]}" width="${r[2]}" height="${r[3]}" fill="none" stroke="var(--s3)" stroke-width="0.004" vector-effect="non-scaling-stroke" style="stroke-width:1.5px" rx="0.004" />`,
          )
          .join('')
      }
    })
  }, [player, draft, project, dragRef, showFaces])

  // pointer drag: move or resize, committed on release (one undo step)
  const startDrag = (e: React.PointerEvent, track: number, corner: Corner | null) => {
    if (!editable || e.button !== 0) return
    e.preventDefault()
    e.stopPropagation()
    const wrap = wrapRef.current
    if (!wrap) return
    const rect = wrap.getBoundingClientRect()
    const t0 = player.src
    const start = currentBox(draft, project, track, t0)
    const px0 = (e.clientX - rect.left) / rect.width
    const py0 = (e.clientY - rect.top) / rect.height
    if (draft.layout === 'split') setSplitTrack(track)
    const target = e.currentTarget as HTMLElement
    target.setPointerCapture(e.pointerId)
    let last: Box = start
    const move = (ev: PointerEvent) => {
      const px = (ev.clientX - rect.left) / rect.width
      const py = (ev.clientY - rect.top) / rect.height
      last = corner ? resizeBox(start, corner, px, py, W, H, aspect) : moveBox(start, px - px0, py - py0)
      dragRef.current = { ...dragRef.current, [track]: last }
      player.invalidate()
    }
    const up = () => {
      target.removeEventListener('pointermove', move)
      target.removeEventListener('pointerup', up)
      target.removeEventListener('pointercancel', up)
      dragRef.current = {}
      if (last !== start) update((d) => setBoxAt(d, project, track, t0, last))
      player.invalidate()
    }
    target.addEventListener('pointermove', move)
    target.addEventListener('pointerup', up)
    target.addEventListener('pointercancel', up)
  }

  const nudge = (track: number, e: React.KeyboardEvent) => {
    if (!editable) return
    const step = e.shiftKey ? 0.05 : 0.005
    const t = player.src
    const b = currentBox(draft, project, track, t)
    let nb: Box | null = null
    if (e.key === 'ArrowLeft') nb = moveBox(b, -step, 0)
    else if (e.key === 'ArrowRight') nb = moveBox(b, step, 0)
    else if (e.key === 'ArrowUp') nb = moveBox(b, 0, -step)
    else if (e.key === 'ArrowDown') nb = moveBox(b, 0, step)
    else if (e.key === '+' || e.key === '=') nb = zoomBox(b, 1.08, W, H, aspect)
    else if (e.key === '-' || e.key === '_') nb = zoomBox(b, 1 / 1.08, W, H, aspect)
    if (!nb) return
    e.preventDefault()
    e.stopPropagation()
    const box = nb
    update((d) => setBoxAt(d, project, track, t, box), `nudge-${track}`)
  }

  const proxyUrl = engine.url(`clips/${clipId}/source.mp4?w=${mediaKey}`)
  const nTracks = draft.layout === 'split' ? 2 : 1

  return (
    <div className="flex min-w-0 flex-col gap-2">
      <div
        ref={wrapRef}
        className="relative w-full overflow-hidden rounded-xl bg-black select-none"
        style={{ aspectRatio: `${W} / ${H}` }}
        onPointerDown={(e) => {
          if (e.target === e.currentTarget || (e.target as Element).tagName === 'VIDEO' || (e.target as Element).tagName === 'svg') player.toggle()
        }}
      >
        <video
          ref={videoRef}
          src={proxyUrl}
          preload="auto"
          playsInline
          className="absolute inset-0 size-full"
          onLoadedData={() => setState('ready')}
          onCanPlay={() => setState('ready')}
          onError={() => setState('error')}
        />
        <svg className="pointer-events-none absolute inset-0 size-full" viewBox="0 0 1 1" preserveAspectRatio="none">
          <path ref={maskRef} fill="rgba(0,0,0,0.55)" fillRule="evenodd" />
          {showFaces && <g ref={facesRef} />}
        </svg>
        {[0, 1].map((j) => (
          <div
            key={j}
            ref={(el) => {
              boxRefs.current[j] = el
            }}
            role={editable ? 'slider' : undefined}
            aria-label={editable ? (nTracks === 2 ? `${j === 0 ? 'Top' : 'Bottom'} crop` : 'Crop') : undefined}
            aria-valuetext={editable ? 'Arrow keys move, plus and minus zoom' : undefined}
            tabIndex={editable && j < nTracks ? 0 : -1}
            data-kbd-local
            onKeyDown={(e) => nudge(j, e)}
            onPointerDown={(e) => startDrag(e, j, null)}
            className={cn(
              'absolute rounded-[3px] outline-none',
              editable ? 'cursor-move border-2 border-white shadow-[0_0_0_1px_rgba(0,0,0,0.6)] focus-visible:border-[var(--accent)]' : 'pointer-events-none border-2 border-dashed border-white/70',
              editable && nTracks === 2 && splitTrack === j && 'border-[var(--accent)]',
            )}
            style={{ display: 'none' }}
          >
            {editable && (
              <>
                {(['nw', 'ne', 'sw', 'se'] as Corner[]).map((c) => (
                  <span
                    key={c}
                    onPointerDown={(e) => startDrag(e, j, c)}
                    className={cn(
                      'absolute z-10 size-4 rounded-[3px] border-2 border-white bg-[var(--accent)] shadow',
                      c[0] === 'n' ? '-top-px' : '-bottom-px',
                      c[1] === 'w' ? '-left-px' : '-right-px',
                      c === 'nw' || c === 'se' ? 'cursor-nwse-resize' : 'cursor-nesw-resize',
                    )}
                  />
                ))}
                <span className="pointer-events-none absolute top-1.5 left-1/2 -translate-x-1/2 rounded bg-black/70 px-1.5 py-0.5 text-[10.5px] font-semibold whitespace-nowrap text-white">
                  {nTracks === 2 ? (j === 0 ? 'Top 9:8' : 'Bottom 9:8') : '9:16'}
                </span>
                {/* rule of thirds */}
                <span className="pointer-events-none absolute inset-0 bg-[linear-gradient(to_right,transparent_33.2%,rgba(255,255,255,0.25)_33.3%,transparent_33.5%,transparent_66.5%,rgba(255,255,255,0.25)_66.6%,transparent_66.8%),linear-gradient(to_bottom,transparent_33.2%,rgba(255,255,255,0.25)_33.3%,transparent_33.5%,transparent_66.5%,rgba(255,255,255,0.25)_66.6%,transparent_66.8%)]" />
              </>
            )}
          </div>
        ))}
        {state === 'loading' && (
          <div className="absolute inset-0 flex flex-col items-center justify-center gap-2 bg-black/60 text-[13px] text-white/80">
            <Loader2 className="size-5 animate-spin" />
            Preparing the 480p preview of the source…
          </div>
        )}
        {state === 'error' && (
          <div className="absolute inset-0 flex flex-col items-center justify-center gap-2 bg-black/75 text-center text-[13px] text-white/85">
            <TriangleAlert className="size-5 text-[var(--warning)]" />
            The source preview could not be loaded.
            <button className="rounded-md bg-white/15 px-2.5 py-1 text-[12px] hover:bg-white/25" onClick={() => location.reload()}>
              Reload
            </button>
          </div>
        )}
      </div>
      <KeyframeBar showFaces={showFaces} setShowFaces={setShowFaces} />
      <TrimBar />
    </div>
  )
}

function KeyframeBar({ showFaces, setShowFaces }: { showFaces: boolean; setShowFaces: (v: boolean) => void }) {
  const { project, draft, update, player, sel, setSel, splitTrack, setSplitTrack } = useEditor()
  const frameErr = useFieldError('crop_keyframes', 'split_keyframes', 'layout')
  const { src } = usePlayerStatus()
  const editable = draft.layout === 'single' || draft.layout === 'split'
  const track = draft.layout === 'split' ? splitTrack : 0
  const kfs = trackOf(draft, track)
  const atIdx = kfIndexAt(kfs, src)
  const selIdx = sel.kf && sel.kf.track === track && kfs?.[sel.kf.idx] ? sel.kf.idx : atIdx
  const selected = selIdx >= 0 && kfs ? kfs[selIdx] : null
  const prev = [...(kfs ?? [])].reverse().find((k) => k.t < src - 0.02)
  const next = (kfs ?? []).find((k) => k.t > src + 0.02)
  const max = project.limits.max_keyframes

  const add = () => {
    const t = player.src
    const b = currentBox(draft, project, track, t)
    update((d) => {
      // a layout without keyframes switches to single (the auto box becomes the first keyframe)
      const base = d.layout === 'auto' || d.layout === 'fit' ? { ...d, layout: 'single' as const } : d
      return upsertKeyframe(base, project, track, t, b)
    })
    setSel({ kf: null })
  }

  const screenOnly = project.analysis.shots.length > 0 && project.analysis.shots.every((s) => s.layout === 'screen')
  const note =
    draft.layout === 'auto'
      ? screenOnly
        ? 'Smart layout: the analyzer saw a screen / no speaker, so the render shows the whole frame over a blurred copy. Switch to Single to crop it to 9:16.'
        : 'Smart layout: the analyzer frames every shot (dashed). Switch to Single or Split to place the crop yourself.'
      : draft.layout === 'fit'
        ? 'Fit: the whole frame over a blurred copy of itself. TikTok and Reels rank bars lower.'
        : draft.layout === 'single' && !draft.crop_keyframes?.length
          ? 'Face tracking: the render follows the speaker (the box shows the analyzer’s crop). Drag it to set your own.'
          : null

  return (
    <div className="space-y-1.5">
      <div className="flex flex-wrap items-center gap-1.5">
        <Segmented
          size="sm"
          value={draft.layout}
          onChange={(v) => update((d) => ({ ...d, layout: v }))}
          options={LAYOUT_OPTIONS}
        />
        {draft.layout === 'split' && (
          <Segmented
            size="sm"
            value={String(splitTrack)}
            onChange={(v) => setSplitTrack(Number(v))}
            options={[
              { value: '0', label: 'Top' },
              { value: '1', label: 'Bottom' },
            ]}
          />
        )}
        <div className="mx-1 h-5 w-px bg-[var(--line)]" />
        <Tooltip content="Previous keyframe">
          <IconButton label="Previous keyframe" size="sm" disabled={!prev} onClick={() => prev && player.seekSource(prev.t)}>
            <ChevronLeft className="size-4" />
          </IconButton>
        </Tooltip>
        <Tooltip content={<span>Add a keyframe at the playhead <kbd className="ml-1 font-mono text-fg-3">K</kbd></span>}>
          <button
            type="button"
            onClick={add}
            disabled={draft.layout === 'fit' || (kfs?.length ?? 0) >= max}
            className="inline-flex h-7 items-center gap-1.5 rounded-md border border-line bg-surface-2 px-2 text-xs font-medium text-fg hover:bg-surface-3 disabled:opacity-40"
          >
            <Diamond className={cn('size-3.5', atIdx >= 0 ? 'fill-[var(--accent)] text-[var(--accent)]' : 'text-fg-3')} />
            {atIdx >= 0 ? 'Update keyframe' : 'Add keyframe'}
          </button>
        </Tooltip>
        <Tooltip content="Next keyframe">
          <IconButton label="Next keyframe" size="sm" disabled={!next} onClick={() => next && player.seekSource(next.t)}>
            <ChevronRight className="size-4" />
          </IconButton>
        </Tooltip>
        <Tooltip content={<span>Delete the selected keyframe <kbd className="ml-1 font-mono text-fg-3">Del</kbd></span>}>
          <IconButton
            label="Delete keyframe"
            size="sm"
            disabled={!selected || (draft.layout === 'split' && (kfs?.length ?? 0) <= 1)}
            onClick={() => {
              update((d) => deleteKeyframe(d, project, track, selIdx))
              setSel({ kf: null })
            }}
          >
            <Trash2 className="size-4" />
          </IconButton>
        </Tooltip>
        <Select
          size="sm"
          className="w-[150px]"
          ariaLabel="How the crop moves to the next keyframe"
          disabled={!selected}
          value={selected?.ease ?? 'ease_in_out'}
          onChange={(v) => update((d) => setEase(d, project, track, selIdx, v as Ease))}
          options={EASE_OPTIONS}
        />
        <div className="mx-1 h-5 w-px bg-[var(--line)]" />
        <Tooltip content="No keyframes: the render follows the speaker's face">
          <button
            type="button"
            onClick={() => update((d) => ({ ...d, layout: 'single', crop_keyframes: null }))}
            className={cn(
              'inline-flex h-7 items-center gap-1.5 rounded-md px-2 text-xs font-medium transition-colors',
              draft.layout === 'single' && !draft.crop_keyframes?.length ? 'bg-accent-soft text-accent' : 'text-fg-2 hover:bg-surface-2 hover:text-fg',
            )}
          >
            <ScanFace className="size-3.5" /> Track faces
          </button>
        </Tooltip>
        <Tooltip content="Start from the analyzer's suggested crops">
          <button
            type="button"
            onClick={() =>
              update((d) =>
                d.layout === 'split'
                  ? { ...d, split_keyframes: project.suggested.split.map((tr) => tr.map((k) => ({ ...k }))) as typeof project.suggested.split }
                  : { ...d, layout: 'single', crop_keyframes: project.suggested.single.map((k) => ({ ...k })) },
              )
            }
            className="inline-flex h-7 items-center gap-1.5 rounded-md px-2 text-xs font-medium text-fg-2 hover:bg-surface-2 hover:text-fg"
          >
            <Sparkles className="size-3.5" /> Use suggested
          </button>
        </Tooltip>
        <div className="flex-1" />
        <span className="text-[11.5px] text-fg-3 tabular">
          {editable ? `${kfs?.length ?? 0} keyframe${(kfs?.length ?? 0) === 1 ? '' : 's'}${selected ? ` · #${selIdx + 1} at ${fmtTime(selected.t)}` : ''}` : draft.layout === 'auto' ? `${project.analysis.shots.length} shot${project.analysis.shots.length === 1 ? '' : 's'} analysed` : 'whole frame'}
        </span>
        <Tooltip content={showFaces ? 'Hide detected faces' : 'Show detected faces'}>
          <IconButton label={showFaces ? 'Hide faces' : 'Show faces'} size="sm" active={showFaces} onClick={() => setShowFaces(!showFaces)}>
            {showFaces ? <Eye className="size-4" /> : <EyeOff className="size-4" />}
          </IconButton>
        </Tooltip>
      </div>
      {(note || frameErr) && (
        <p className={cn('text-[12px]', frameErr ? 'text-critical-text' : 'text-fg-3')}>{frameErr ?? note}</p>
      )}
    </div>
  )
}
