// Timeline over the padded source window: filmstrip tiles, waveform, words,
// cuts / silences / fillers, keyframe diamonds, the clip range with handles
// that snap to word boundaries (sentence ends marked), playhead, zoom.
// Drawn on one viewport-sized canvas (virtual horizontal scroll).
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Maximize2, ZoomIn, ZoomOut } from 'lucide-react'
import { cn } from '@/lib/format'
import { endsSentence, engine, fmtTime, isFiller, snapEnd, snapStart, clamp } from '@/lib/clipeditor'
import { IconButton, Tooltip } from '@/components/ui'
import { useEditor } from './store'
import { kfIndexAt, moveKeyframe, trackOf } from './keyframes'

const LANES = { ruler: [0, 18], film: [18, 60], wave: [60, 104], words: [104, 126], keys: [126, 144] } as const
const HEIGHT = 144

function cssVar(name: string) {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || '#888'
}

function tickStep(pps: number) {
  for (const s of [0.5, 1, 2, 5, 10, 15, 30, 60]) if (s * pps >= 64) return s
  return 120
}

export function Timeline() {
  const { clipId, project, draft, derived, wi, player, update, sel, setSel, mediaKey, splitTrack } = useEditor()
  const scrollRef = useRef<HTMLDivElement>(null)
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const playheadRef = useRef<HTMLDivElement>(null)
  const [viewW, setViewW] = useState(900)
  const [zoom, setZoom] = useState(1) // 1 = the whole window fits
  const [snapNote, setSnapNote] = useState<{ x: number; text: string } | null>(null)
  const winA = project.proxy.start_sec
  const winB = project.proxy.end_sec
  const span = Math.max(1, winB - winA)
  const pps = (viewW / span) * zoom
  const totalW = Math.max(viewW, span * pps)
  const xOf = useCallback((t: number) => (t - winA) * pps, [winA, pps])

  const wave = useQuery({ queryKey: ['clip-waveform', clipId, mediaKey], queryFn: () => engine.waveform(clipId, `?w=${mediaKey}`), staleTime: Infinity, retry: 1 })
  const [film, setFilm] = useState<HTMLImageElement | null>(null)
  useEffect(() => {
    const img = new Image()
    img.onload = () => setFilm(img)
    img.src = engine.url(`clips/${clipId}/filmstrip.jpg?w=${mediaKey}`)
    return () => {
      img.onload = null
    }
  }, [clipId, mediaKey])

  const track = draft.layout === 'split' ? splitTrack : 0
  const kfs = trackOf(draft, track) ?? []
  const sentenceEnds = useMemo(() => wi.words.filter((w) => endsSentence(w.word)).map((w) => w.end), [wi.words])

  useLayoutEffect(() => {
    const el = scrollRef.current
    if (!el) return
    const ro = new ResizeObserver(() => setViewW(Math.max(300, el.clientWidth)))
    ro.observe(el)
    setViewW(Math.max(300, el.clientWidth))
    return () => ro.disconnect()
  }, [])

  // ---- drawing -----------------------------------------------------------
  const drawRef = useRef<() => void>(() => undefined)
  drawRef.current = () => {
    const c = canvasRef.current
    const sc = scrollRef.current
    if (!c || !sc) return
    const dpr = Math.min(2, window.devicePixelRatio || 1)
    if (c.width !== Math.round(viewW * dpr) || c.height !== HEIGHT * dpr) {
      c.width = Math.round(viewW * dpr)
      c.height = HEIGHT * dpr
    }
    const ctx = c.getContext('2d')!
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
    ctx.clearRect(0, 0, viewW, HEIGHT)
    const sl = sc.scrollLeft
    const t0 = winA + sl / pps
    const t1 = t0 + viewW / pps
    const X = (t: number) => (t - winA) * pps - sl
    const col = {
      fg3: cssVar('--fg-3'),
      fg2: cssVar('--fg-2'),
      line: cssVar('--line-strong'),
      surface2: cssVar('--surface-2'),
      surface3: cssVar('--surface-3'),
      accent: cssVar('--accent'),
      critical: cssVar('--critical'),
      warning: cssVar('--warning'),
      good: cssVar('--s3'),
      bg: cssVar('--bg'),
    }
    // lane backgrounds
    ctx.fillStyle = col.surface2
    ctx.fillRect(0, LANES.film[0], viewW, HEIGHT - LANES.film[0])

    // ruler
    ctx.fillStyle = col.fg3
    ctx.font = '10px "Inter Variable", sans-serif'
    ctx.textBaseline = 'middle'
    const step = tickStep(pps)
    for (let t = Math.ceil(t0 / step) * step; t <= t1; t += step) {
      const x = Math.round(X(t)) + 0.5
      ctx.fillRect(x, 12, 1, 6)
      ctx.fillText(fmtTime(t, step < 1 ? 1 : 0), x + 3, 7)
    }
    for (const se of sentenceEnds) {
      if (se < t0 || se > t1) continue
      ctx.fillStyle = col.good
      ctx.fillRect(Math.round(X(se)), 13, 2, 5)
    }

    // filmstrip
    const fl = project.filmstrip
    if (film && fl.times.length) {
      const [y0, y1] = LANES.film
      const th = y1 - y0
      const tw = (fl.tile_width / fl.tile_height) * th
      ctx.save()
      ctx.beginPath()
      ctx.rect(0, y0, viewW, th)
      ctx.clip()
      for (let i = 0; i < fl.times.length; i++) {
        const a = fl.times[i]
        const b = i + 1 < fl.times.length ? fl.times[i + 1] : winB
        if (b < t0 || a > t1) continue
        const sx = (i % fl.columns) * fl.tile_width
        const sy = Math.floor(i / fl.columns) * fl.tile_height
        const xa = X(a)
        const xb = X(b)
        ctx.save()
        ctx.beginPath()
        ctx.rect(xa, y0, xb - xa, th)
        ctx.clip()
        for (let x = xa; x < xb; x += tw) ctx.drawImage(film, sx, sy, fl.tile_width, fl.tile_height, x, y0, tw, th)
        ctx.restore()
      }
      ctx.restore()
    }

    // waveform (kept audio in the accent colour, cut audio faded)
    const wv = wave.data
    if (!wv) {
      ctx.fillStyle = col.fg3
      ctx.font = '11px "Inter Variable", sans-serif'
      ctx.fillText(wave.isError ? 'No waveform' : 'Loading the waveform…', 8, (LANES.wave[0] + LANES.wave[1]) / 2)
    }
    if (wv?.peaks?.length) {
      const [y0, y1] = LANES.wave
      const mid = (y0 + y1) / 2
      const amp = (y1 - y0) / 2 - 2
      const per = wv.interval_sec
      const w = Math.max(1, Math.floor(viewW))
      for (let px = 0; px < w; px += 2) {
        const ta = t0 + px / pps
        const tb = t0 + (px + 2) / pps
        let i0 = Math.floor((ta - wv.start_sec) / per)
        const i1 = Math.max(i0 + 1, Math.ceil((tb - wv.start_sec) / per))
        let m = 0
        for (i0 = Math.max(0, i0); i0 < Math.min(wv.peaks.length, i1); i0++) m = Math.max(m, wv.peaks[i0])
        if (m <= 0) continue
        const tm = (ta + tb) / 2
        const kept = derived.tm.toOutput(tm) !== null
        ctx.fillStyle = kept ? col.accent : col.fg3
        ctx.globalAlpha = kept ? 0.9 : 0.35
        const h = Math.max(1, Math.sqrt(m) * amp)
        ctx.fillRect(px, mid - h, 1.5, h * 2)
      }
      ctx.globalAlpha = 1
    }

    // silences (gaps between words) in the words lane, words, fillers
    {
      const [y0, y1] = LANES.words
      for (const s of project.silences) {
        if (s.end < t0 || s.start > t1) continue
        ctx.fillStyle = col.surface3
        ctx.fillRect(X(s.start), y0 + 2, X(s.end) - X(s.start), y1 - y0 - 4)
      }
      ctx.font = '10.5px "Inter Variable", sans-serif'
      ctx.textBaseline = 'middle'
      const [sa, sb] = sel.words ?? [-1, -2]
      wi.words.forEach((w, k) => {
        if (w.end < t0 || w.start > t1) return
        const xa = X(w.start)
        const xb = X(w.end)
        const why = derived.removed.get(w.i)
        const filler = isFiller(w.word)
        const selected = k >= sa && k <= sb
        ctx.fillStyle = selected ? col.accent : filler ? col.warning : col.surface3
        ctx.globalAlpha = selected ? 0.55 : filler ? 0.5 : xb - xa < 4 ? 0.45 : 1
        ctx.fillRect(xa + 0.5, y0 + 3, Math.max(1, xb - xa - 1), y1 - y0 - 6)
        ctx.globalAlpha = 1
        if (xb - xa > 18) {
          ctx.save()
          ctx.beginPath()
          ctx.rect(xa + 2, y0, xb - xa - 4, y1 - y0)
          ctx.clip()
          ctx.fillStyle = why ? col.fg3 : col.fg2
          ctx.fillText(w.word, xa + 3, (y0 + y1) / 2 + 0.5)
          ctx.restore()
        }
        if (why) {
          ctx.fillStyle = why === 'user' ? col.critical : col.fg3
          ctx.fillRect(xa, (y0 + y1) / 2, xb - xa, 1)
        }
      })
    }

    // cuts over film + wave + words
    for (const c of derived.cuts) {
      if (c.end < t0 || c.start > t1) continue
      const xa = X(c.start)
      const xb = X(c.end)
      const y0 = LANES.film[0]
      const y1 = LANES.words[1]
      ctx.fillStyle = c.kind === 'user' ? col.critical : col.fg3
      ctx.globalAlpha = c.kind === 'user' ? 0.32 : 0.28
      ctx.fillRect(xa, y0, xb - xa, y1 - y0)
      ctx.globalAlpha = c.kind === 'user' ? 0.9 : 0.6
      ctx.fillRect(xa, y0, xb - xa, 2)
      ctx.globalAlpha = 1
    }

    // outside the clip: dimmed
    ctx.fillStyle = col.bg
    ctx.globalAlpha = 0.62
    const xs = X(draft.start_sec)
    const xe = X(draft.end_sec)
    if (xs > 0) ctx.fillRect(0, LANES.film[0], Math.min(viewW, xs), HEIGHT - LANES.film[0])
    if (xe < viewW) ctx.fillRect(Math.max(0, xe), LANES.film[0], viewW - Math.max(0, xe), HEIGHT - LANES.film[0])
    ctx.globalAlpha = 1
    // clip range outline
    ctx.strokeStyle = col.accent
    ctx.lineWidth = 2
    ctx.strokeRect(xs, LANES.film[0] + 1, xe - xs, HEIGHT - LANES.film[0] - 2)

    // keyframe diamonds
    {
      const [y0, y1] = LANES.keys
      const cy = (y0 + y1) / 2
      ctx.fillStyle = col.line
      ctx.fillRect(0, cy, viewW, 1)
      kfs.forEach((k, i) => {
        const x = X(k.t)
        if (x < -8 || x > viewW + 8) return
        const selected = sel.kf?.track === track && sel.kf.idx === i
        ctx.save()
        ctx.translate(x, cy)
        ctx.rotate(Math.PI / 4)
        ctx.fillStyle = selected ? col.accent : col.surface3
        ctx.strokeStyle = col.accent
        ctx.lineWidth = 1.5
        ctx.fillRect(-4.5, -4.5, 9, 9)
        ctx.strokeRect(-4.5, -4.5, 9, 9)
        ctx.restore()
        if (k.ease === 'hold' && i + 1 < kfs.length) {
          ctx.fillStyle = col.fg3
          ctx.fillRect(x + 7, cy - 0.5, Math.max(0, X(kfs[i + 1].t) - x - 14), 1)
        }
      })
    }
  }

  const raf = useRef(0)
  const requestDraw = useCallback(() => {
    if (raf.current) return
    raf.current = requestAnimationFrame(() => {
      raf.current = 0
      drawRef.current()
    })
  }, [])
  useEffect(() => requestDraw())

  // playhead (per frame) + follow while playing
  useEffect(
    () =>
      player.onFrame(({ src, playing }) => {
        const el = playheadRef.current
        const sc = scrollRef.current
        if (!el || !sc) return
        const x = xOf(src)
        el.style.transform = `translateX(${x}px)`
        if (playing && (x < sc.scrollLeft || x > sc.scrollLeft + sc.clientWidth - 24)) {
          sc.scrollLeft = Math.max(0, x - sc.clientWidth * 0.15)
          requestDraw()
        }
      }),
    [player, xOf, requestDraw],
  )

  // keep the playhead in view when zooming
  const setZoomAround = (z: number, anchorT?: number) => {
    const sc = scrollRef.current
    const nz = clamp(z, 1, 40)
    if (!sc) return setZoom(nz)
    const t = anchorT ?? player.src
    const rel = (t - winA) * pps - sc.scrollLeft
    setZoom(nz)
    requestAnimationFrame(() => {
      const npps = (viewW / span) * nz
      sc.scrollLeft = Math.max(0, (t - winA) * npps - rel)
      requestDraw()
    })
  }

  // ---- interaction -------------------------------------------------------
  const timeAt = (clientX: number) => {
    const sc = scrollRef.current!
    const r = sc.getBoundingClientRect()
    return winA + (clientX - r.left + sc.scrollLeft) / pps
  }

  const onCanvasDown = (e: React.PointerEvent) => {
    if (e.button !== 0) return
    const sc = scrollRef.current!
    const r = sc.getBoundingClientRect()
    const y = e.clientY - r.top
    const t = timeAt(e.clientX)
    const target = e.currentTarget as HTMLElement
    // keyframe diamonds: select and drag in time
    if (y >= LANES.keys[0] - 2) {
      const tol = 7 / pps
      const idx = kfs.findIndex((k) => Math.abs(k.t - t) <= tol)
      if (idx >= 0) {
        setSel({ kf: { track, idx } })
        player.seekSource(kfs[idx].t)
        target.setPointerCapture(e.pointerId)
        const move = (ev: PointerEvent) => {
          const nt = timeAt(ev.clientX)
          update((d) => moveKeyframe(d, project, track, idx, nt), `kf-move-${track}-${idx}`)
          player.seekSource(nt)
        }
        const up = () => {
          target.removeEventListener('pointermove', move)
          target.removeEventListener('pointerup', up)
        }
        target.addEventListener('pointermove', move)
        target.addEventListener('pointerup', up)
        return
      }
    }
    // a raw user cut in the cut lanes: select it (Delete restores)
    if (y >= LANES.film[0] && y < LANES.words[1]) {
      const ci = draft.user_cuts.findIndex(([a, b]) => t >= a && t <= b)
      setSel({ cut: ci >= 0 ? ci : null })
    }
    // scrub
    player.seekSource(t)
    setSel({ kf: null })
    target.setPointerCapture(e.pointerId)
    const move = (ev: PointerEvent) => player.seekSource(timeAt(ev.clientX))
    const up = () => {
      target.removeEventListener('pointermove', move)
      target.removeEventListener('pointerup', up)
    }
    target.addEventListener('pointermove', move)
    target.addEventListener('pointerup', up)
  }

  const startHandle = (e: React.PointerEvent, which: 'start' | 'end') => {
    if (e.button !== 0) return
    e.preventDefault()
    e.stopPropagation()
    const target = e.currentTarget as HTMLElement
    target.setPointerCapture(e.pointerId)
    const { min_duration_sec: minD, max_duration_sec: maxD } = project.limits
    const move = (ev: PointerEvent) => {
      let t = timeAt(ev.clientX)
      if (!ev.altKey) t = which === 'start' ? snapStart(t, wi.words) : snapEnd(t, wi.words)
      update((d) => {
        if (which === 'start') {
          const s = clamp(t, Math.max(winA, d.end_sec - maxD), d.end_sec - minD)
          return Math.abs(s - d.start_sec) < 1e-4 ? d : { ...d, start_sec: s }
        }
        const en = clamp(t, d.start_sec + minD, Math.min(winB, d.start_sec + maxD, project.source.duration))
        return Math.abs(en - d.end_sec) < 1e-4 ? d : { ...d, end_sec: en }
      }, `trim-${which}`)
      player.seekSource(which === 'start' ? t : t - 0.6)
      const nearSentence = which === 'end' && sentenceEnds.some((se) => Math.abs(se - (t - 0.3)) < 0.35)
      setSnapNote({ x: xOf(t), text: `${fmtTime(t)}${ev.altKey ? ' · free' : nearSentence ? ' · sentence end' : ' · word'}` })
    }
    const up = () => {
      setSnapNote(null)
      target.removeEventListener('pointermove', move)
      target.removeEventListener('pointerup', up)
      target.removeEventListener('pointercancel', up)
    }
    target.addEventListener('pointermove', move)
    target.addEventListener('pointerup', up)
    target.addEventListener('pointercancel', up)
  }

  const onWheel = (e: React.WheelEvent) => {
    if (e.ctrlKey || e.metaKey) {
      e.preventDefault()
      setZoomAround(zoom * (e.deltaY < 0 ? 1.2 : 1 / 1.2), timeAt(e.clientX))
    }
  }

  // ctrl+wheel must not zoom the page
  useEffect(() => {
    const el = scrollRef.current
    if (!el) return
    const stop = (e: WheelEvent) => {
      if (e.ctrlKey || e.metaKey) e.preventDefault()
    }
    el.addEventListener('wheel', stop, { passive: false })
    return () => el.removeEventListener('wheel', stop)
  }, [])

  const atKf = kfIndexAt(kfs, player.src)

  return (
    <div className="select-none">
      <div className="mb-1.5 flex items-center gap-2">
        <span className="text-[12px] font-medium text-fg-2">Timeline</span>
        <span className="text-[11.5px] text-fg-3 tabular">
          clip {fmtTime(draft.start_sec)} – {fmtTime(draft.end_sec)} · source window {fmtTime(winA, 0)} – {fmtTime(winB, 0)}
        </span>
        <Legend />
        <div className="flex-1" />
        {atKf >= 0 && <span className="text-[11.5px] text-accent">on keyframe #{atKf + 1}</span>}
        <Tooltip content="Zoom out (Ctrl + wheel)">
          <IconButton label="Zoom out" size="sm" disabled={zoom <= 1} onClick={() => setZoomAround(zoom / 1.5)}>
            <ZoomOut className="size-4" />
          </IconButton>
        </Tooltip>
        <Tooltip content="Fit the window">
          <IconButton label="Fit the timeline" size="sm" onClick={() => setZoomAround(1)}>
            <Maximize2 className="size-3.5" />
          </IconButton>
        </Tooltip>
        <Tooltip content="Zoom in (Ctrl + wheel)">
          <IconButton label="Zoom in" size="sm" disabled={zoom >= 40} onClick={() => setZoomAround(zoom * 1.5)}>
            <ZoomIn className="size-4" />
          </IconButton>
        </Tooltip>
      </div>
      <div
        ref={scrollRef}
        className="relative overflow-x-auto overflow-y-hidden rounded-lg border border-line bg-surface"
        onScroll={requestDraw}
        onWheel={onWheel}
        role="group"
        aria-label="Timeline: click to seek, drag the clip edges to trim"
      >
        <div className="relative" style={{ width: totalW, height: HEIGHT }}>
          <canvas ref={canvasRef} className="sticky left-0 block cursor-text" style={{ width: viewW, height: HEIGHT }} onPointerDown={onCanvasDown} />
          {/* clip edges */}
          {(['start', 'end'] as const).map((w) => (
            <div
              key={w}
              className="group absolute top-[18px] z-10 flex h-[126px] w-3 cursor-ew-resize items-center justify-center"
              style={{ left: xOf(w === 'start' ? draft.start_sec : draft.end_sec) - (w === 'start' ? 2 : 10) }}
              onPointerDown={(e) => startHandle(e, w)}
              title={w === 'start' ? 'Drag to trim the start (snaps to words; Alt = free)' : 'Drag to trim the end (snaps to words, sentence ends marked; Alt = free)'}
            >
              <div className={cn('h-full w-1.5 bg-accent shadow', w === 'start' ? 'rounded-l-md' : 'rounded-r-md')} />
              <div className="absolute h-6 w-1 rounded-full bg-white/90" />
            </div>
          ))}
          <div ref={playheadRef} className="pointer-events-none absolute top-0 left-0 z-20 h-full w-0">
            <div className="absolute -left-[5px] top-0 size-0 border-x-[5px] border-t-[7px] border-x-transparent border-t-[var(--fg)]" />
            <div className="absolute -left-px top-0 h-full w-[2px] bg-fg" />
          </div>
          {snapNote && (
            <div className="pointer-events-none absolute top-[20px] z-30 -translate-x-1/2 rounded-md bg-surface-3 px-1.5 py-0.5 text-[11px] font-medium text-fg shadow" style={{ left: snapNote.x }}>
              {snapNote.text}
            </div>
          )}
        </div>
      </div>
    </div>
  )
}

function Legend() {
  const item = (color: string, label: string, alpha = 1) => (
    <span className="inline-flex items-center gap-1 text-[11px] text-fg-3">
      <span className="size-2 rounded-sm" style={{ background: color, opacity: alpha }} />
      {label}
    </span>
  )
  return (
    <span className="ml-1 hidden items-center gap-2.5 xl:inline-flex">
      {item('var(--critical)', 'your cuts', 0.7)}
      {item('var(--fg-3)', 'pacing cuts', 0.6)}
      {item('var(--warning)', 'fillers', 0.6)}
      {item('var(--s3)', 'sentence ends')}
      {item('var(--accent)', 'keyframes')}
    </span>
  )
}
