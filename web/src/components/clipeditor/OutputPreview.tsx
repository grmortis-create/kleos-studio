// Live output: the proxy frame through the interpolated crop (split, fit with
// blur), the caption group of the moment in the preset's style, the title
// card and the hook text, drawn per frame on a 9:16 canvas. Transport plays
// the OUTPUT timeline (cuts skipped, speed applied, looped).
import { useEffect, useRef, useState } from 'react'
import { Pause, Play, Repeat, Scissors, Volume2, VolumeX } from 'lucide-react'
import { cn } from '@/lib/format'
import { useLocalState } from '@/lib/hooks'
import { fmtTime } from '@/lib/clipeditor'
import { IconButton, Segmented, Tooltip } from '@/components/ui'
import { useEditor, usePlayerStatus } from './store'
import { drawFrame, frameLayout } from './frame'
import { drawCaptions, drawHook, drawTitleCard, positionAnchor } from './captions'
import { faceMetrics, onFacesLoaded, TITLE_FACE } from './fonts'

export type SafeZone = 'off' | 'youtube' | 'tiktok' | 'reels'

/** Approximate UI overlays of each app (share of width / height). */
const ZONES: Record<Exclude<SafeZone, 'off'>, { l: number; t: number; w: number; h: number }[]> = {
  youtube: [
    { l: 0, t: 75, w: 100, h: 25 },
    { l: 84, t: 40, w: 16, h: 35 },
  ],
  tiktok: [
    { l: 0, t: 66, w: 100, h: 34 },
    { l: 78, t: 44, w: 22, h: 22 },
  ],
  reels: [
    { l: 0, t: 0, w: 100, h: 14 },
    { l: 0, t: 65, w: 100, h: 35 },
    { l: 0, t: 14, w: 6, h: 51 },
    { l: 94, t: 14, w: 6, h: 51 },
  ],
}

const ZONE_NOTE: Record<Exclude<SafeZone, 'off'>, string> = {
  youtube: 'YouTube Shorts (approximate): title, channel and buttons cover the bottom ~25% and the right column.',
  tiktok: 'TikTok (approximate): caption and sound bar cover the bottom ~34%; the buttons the right ~22% below 44%.',
  reels: 'Reels (approximate): keep key text inside x 6–94%, y 14–65%.',
}

export function OutputCanvas({ className, zone = 'off', small }: { className?: string; zone?: SafeZone; small?: boolean }) {
  const { project, draft, derived, player, dragRef } = useEditor()
  const canvasRef = useRef<HTMLCanvasElement>(null)

  useEffect(() => {
    faceMetrics(derived.style.font_name)
    faceMetrics(TITLE_FACE)
    return onFacesLoaded(() => {
      derived.groups.forEach((g) => (g.layout = undefined))
      player.invalidate()
    })
  }, [derived.style.font_name, derived.groups, player])

  useEffect(() => {
    const c = canvasRef.current
    if (!c) return
    const ctx = c.getContext('2d', { alpha: false })
    if (!ctx) return
    const resize = () => {
      const r = c.getBoundingClientRect()
      const dpr = Math.min(2, window.devicePixelRatio || 1)
      const w = Math.max(90, Math.min(1080, Math.round(r.width * dpr)))
      const h = Math.round((w * 16) / 9)
      if (c.width !== w || c.height !== h) {
        c.width = w
        c.height = h
        derived.groups.forEach((g) => (g.layout = undefined))
        player.invalidate()
      }
    }
    resize()
    const ro = new ResizeObserver(resize)
    ro.observe(c)
    const cap = draft.captions
    const hook = draft.hook_text
    const off = player.onFrame(({ src, out }) => {
      const v = player.video
      ctx.setTransform(c.width / 1080, 0, 0, c.height / 1920, 0, 0)
      const lay = frameLayout(draft, project, src, { boxes: dragRef.current })
      if (v) drawFrame(ctx, v, lay)
      const inClip = derived.tm.toOutput(src) !== null
      if (cap.enabled && inClip) {
        const anchor = cap.position !== null && cap.position !== undefined ? positionAnchor(cap.position) : lay.anchor
        drawCaptions(ctx, derived.groups, out * draft.speed * 1000, { style: derived.style, anchor })
      }
      if (draft.title_card.enabled && draft.title_card.text.trim()) drawTitleCard(ctx, draft.title_card.text)
      if (hook.enabled && hook.text.trim() && out >= hook.start_sec && out < hook.end_sec) drawHook(ctx, hook.text, hook.position)
      if (!inClip) {
        ctx.fillStyle = 'rgba(0,0,0,0.55)'
        ctx.fillRect(0, 0, 1080, 1920)
        const outside = src < draft.start_sec || src >= draft.end_sec
        const label = outside ? 'Outside the clip' : 'Cut from the edit'
        ctx.font = '600 76px "Inter Variable", sans-serif'
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        const w = ctx.measureText(label).width + 90
        ctx.fillStyle = outside ? 'rgba(20,20,24,0.85)' : 'rgba(208,59,59,0.9)'
        ctx.beginPath()
        ctx.roundRect(540 - w / 2, 960 - 70, w, 140, 70)
        ctx.fill()
        ctx.fillStyle = '#fff'
        ctx.fillText(label, 540, 962)
        ctx.textAlign = 'left'
      }
    })
    return () => {
      off()
      ro.disconnect()
    }
  }, [player, draft, project, derived, dragRef])

  return (
    <div className={cn('relative overflow-hidden bg-black', small ? 'rounded-lg' : 'rounded-xl', className)} style={{ aspectRatio: '9 / 16' }}>
      <canvas ref={canvasRef} className="absolute inset-0 size-full" aria-label="Live preview of the Short" role="img" />
      {zone !== 'off' &&
        ZONES[zone].map((z, i) => (
          <div
            key={i}
            className="pointer-events-none absolute border border-dashed border-[color-mix(in_oklab,var(--critical),transparent_30%)]"
            style={{
              left: `${z.l}%`,
              top: `${z.t}%`,
              width: `${z.w}%`,
              height: `${z.h}%`,
              background: 'repeating-linear-gradient(45deg, color-mix(in oklab, var(--critical), transparent 72%) 0 6px, color-mix(in oklab, var(--critical), transparent 86%) 6px 12px)',
            }}
          />
        ))}
    </div>
  )
}

export function OutputPreview() {
  const { player, derived, draft } = useEditor()
  const status = usePlayerStatus()
  const [zone, setZone] = useLocalState<SafeZone>('clipedit-zone', 'off')
  const [muted, setMuted] = useState(false)
  const timeRef = useRef<HTMLSpanElement>(null)
  const barRef = useRef<HTMLInputElement>(null)
  const dur = derived.duration

  useEffect(
    () =>
      player.onFrame(({ out }) => {
        if (timeRef.current) timeRef.current.textContent = fmtTime(out, 1)
        if (barRef.current && document.activeElement !== barRef.current) barRef.current.value = String(out)
      }),
    [player],
  )
  useEffect(() => {
    if (player.video) player.video.muted = muted
  }, [muted, player, status.playing])

  return (
    <div className="flex flex-col gap-2">
      <OutputCanvas zone={zone} />
      <div className="flex items-center gap-1.5">
        <Tooltip content={<span>{status.playing ? 'Pause' : 'Play the edit'} <kbd className="ml-1 font-mono text-fg-3">Space</kbd></span>}>
          <button
            type="button"
            onClick={() => player.toggle()}
            aria-label={status.playing ? 'Pause' : 'Play'}
            className="inline-flex size-8 shrink-0 items-center justify-center rounded-full bg-accent text-accent-fg hover:bg-accent-hover"
          >
            {status.playing ? <Pause className="size-4" /> : <Play className="size-4 translate-x-px" />}
          </button>
        </Tooltip>
        <div className="min-w-0 flex-1">
          <input
            ref={barRef}
            type="range"
            min={0}
            max={Math.max(0.01, dur)}
            step={0.01}
            defaultValue={0}
            aria-label="Position in the Short"
            onChange={(e) => player.seekOutput(Number(e.target.value))}
            className="h-1.5 w-full cursor-pointer accent-[var(--accent)]"
            data-kbd-local
          />
          <div className="flex justify-between text-[11px] text-fg-3 tabular">
            <span ref={timeRef}>0:00.0</span>
            <span>{fmtTime(dur, 1)}</span>
          </div>
        </div>
        <Tooltip content={status.loop ? 'Loop the Short: on' : 'Loop the Short: off'}>
          <IconButton
            label="Loop"
            size="sm"
            active={status.loop}
            onClick={() => player.setLoop(!player.loop)}
          >
            <Repeat className="size-4" />
          </IconButton>
        </Tooltip>
        <Tooltip content={muted ? 'Unmute' : 'Mute'}>
          <IconButton label={muted ? 'Unmute' : 'Mute'} size="sm" onClick={() => setMuted(!muted)}>
            {muted ? <VolumeX className="size-4" /> : <Volume2 className="size-4" />}
          </IconButton>
        </Tooltip>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-1.5">
        <Tooltip content="Edit: plays the Short (cuts skipped, speed applied). Source: plays the raw source window.">
          <span>
            <Segmented
              size="sm"
              value={status.mode}
              onChange={(m) => player.setMode(m)}
              options={[
                { value: 'edit', label: 'Edit', icon: <Scissors className="size-3" /> },
                { value: 'source', label: 'Source' },
              ]}
            />
          </span>
        </Tooltip>
        <Segmented<SafeZone>
          size="sm"
          value={zone}
          onChange={setZone}
          options={[
            { value: 'off', label: 'Safe' },
            { value: 'youtube', label: 'YT' },
            { value: 'tiktok', label: 'TT' },
            { value: 'reels', label: 'IG' },
          ]}
        />
      </div>
      {zone !== 'off' && <p className="text-[11.5px] leading-snug text-fg-3">{ZONE_NOTE[zone]}</p>}
      {draft.speed !== 1 && <p className="text-[11.5px] text-fg-3">Playing at {draft.speed}x like the render (pitch kept).</p>}
    </div>
  )
}
