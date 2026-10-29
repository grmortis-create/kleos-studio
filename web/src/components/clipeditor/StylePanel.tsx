// Style panel: Captions | Frame | Text | Speed.
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { AlertTriangle } from 'lucide-react'
import { cn } from '@/lib/format'
import { fmtDur, fmtTime, r3, type CaptionPreset, type Layout, type OutWord } from '@/lib/clipeditor'
import { Field, Input, Segmented, Slider, Switch, Tabs, Tooltip } from '@/components/ui'
import { useEditor, useFieldError, usePlayerStatus } from './store'
import { buildGroups, drawCaptions, effectiveStyle } from './captions'
import { faceMetrics, onFacesLoaded } from './fonts'
import { LAYOUT_OPTIONS } from './SourceViewer'

export type StyleTab = 'captions' | 'frame' | 'text' | 'speed'

export function StylePanel({ tab, onTab }: { tab: StyleTab; onTab: (t: StyleTab) => void }) {
  return (
    <div className="flex h-full min-h-0 flex-col">
      <Tabs
        className="px-2"
        value={tab}
        onChange={(v) => onTab(v as StyleTab)}
        items={[
          { value: 'captions', label: 'Captions' },
          { value: 'frame', label: 'Frame' },
          { value: 'text', label: 'Text' },
          { value: 'speed', label: 'Speed' },
        ]}
      />
      <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
        {tab === 'captions' && <CaptionsTab />}
        {tab === 'frame' && <FrameTab />}
        {tab === 'text' && <TextTab />}
        {tab === 'speed' && <SpeedTab />}
      </div>
    </div>
  )
}

function Row({ label, children, hint }: { label: ReactNode; children: ReactNode; hint?: ReactNode }) {
  return (
    <div className="space-y-1.5">
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-[12.5px] font-medium text-fg-2">{label}</span>
        {hint && <span className="text-[11.5px] text-fg-3 tabular">{hint}</span>}
      </div>
      {children}
    </div>
  )
}

// ---------------------------------------------------------------------------
// Captions
// ---------------------------------------------------------------------------

const SWATCHES = ['#FFE234', '#39FF6A', '#00C8FF', '#FF5FA2', '#7C5CFF', '#FF3B30', '#FFFFFF']

function CaptionsTab() {
  const { draft, update, project, derived } = useEditor()
  const cap = draft.captions
  const err = useFieldError('captions')
  const set = (patch: Partial<typeof cap>, coalesce?: string) => update((d) => ({ ...d, captions: { ...d.captions, ...patch } }), coalesce)
  const preset = derived.preset
  const sample = useMemo(() => sampleWords(derived.outWords), [derived.outWords])
  const limits = project.limits
  return (
    <div className="space-y-5">
      <Switch
        checked={cap.enabled}
        onChange={(v) => set({ enabled: v })}
        label="Burned-in captions"
        hint="Most Shorts are watched with the sound off. The clean variant never has them."
      />
      {err && <p className="text-[12px] text-critical-text">{err}</p>}
      <div className={cn('space-y-5', !cap.enabled && 'pointer-events-none opacity-45')} aria-disabled={!cap.enabled}>
        <Row label="Style" hint={preset?.name}>
          <div className="grid grid-cols-2 gap-2">
            {project.caption_presets.map((p) => (
              <PresetCard key={p.id} preset={p} active={p.id === cap.preset} words={sample} onClick={() => set({ preset: p.id })} />
            ))}
          </div>
        </Row>
        <Row label="Position" hint={cap.position === null ? 'auto (per layout, off faces)' : `${Math.round(cap.position * 100)}% of the height`}>
          <div className="flex items-center gap-3">
            <Segmented
              size="sm"
              value={cap.position === null ? 'auto' : 'custom'}
              onChange={(v) => set({ position: v === 'auto' ? null : 0.7 })}
              options={[
                { value: 'auto', label: 'Auto' },
                { value: 'custom', label: 'Custom' },
              ]}
            />
            {cap.position !== null && (
              <Slider ariaLabel="Caption position" min={0.1} max={0.9} step={0.01} value={cap.position} onChange={(v) => set({ position: Math.round(v * 100) / 100 }, 'cap-pos')} />
            )}
          </div>
        </Row>
        <Row label="Size" hint={`${Math.round(cap.scale * 100)}%`}>
          <Slider ariaLabel="Caption size" min={limits.caption_scale[0]} max={limits.caption_scale[1]} step={0.05} value={cap.scale} onChange={(v) => set({ scale: Math.round(v * 100) / 100 }, 'cap-scale')} />
        </Row>
        <Row label="Words per line" hint={cap.max_words_per_line === null ? `preset: ${preset?.style.max_words_per_line ?? 3}` : undefined}>
          <Segmented
            size="sm"
            value={cap.max_words_per_line === null ? 'auto' : String(cap.max_words_per_line)}
            onChange={(v) => set({ max_words_per_line: v === 'auto' ? null : Number(v) })}
            options={[{ value: 'auto', label: 'Preset' }, ...[1, 2, 3, 4, 5].map((n) => ({ value: String(n), label: String(n) }))]}
          />
        </Row>
        <Row label="Capitals">
          <Segmented
            size="sm"
            value={cap.uppercase === null ? 'auto' : cap.uppercase ? 'on' : 'off'}
            onChange={(v) => set({ uppercase: v === 'auto' ? null : v === 'on' })}
            options={[
              { value: 'auto', label: `Preset (${preset?.style.uppercase === false ? 'Aa' : 'AA'})` },
              { value: 'on', label: 'UPPERCASE' },
              { value: 'off', label: 'Natural case' },
            ]}
          />
        </Row>
        <Row label={preset?.style.highlight_box_color ? 'Active word pill' : 'Active word colour'} hint={cap.highlight_color ?? 'preset'}>
          <div className="flex flex-wrap items-center gap-1.5">
            <button
              type="button"
              onClick={() => set({ highlight_color: null })}
              className={cn('h-7 rounded-md border px-2 text-xs font-medium', cap.highlight_color === null ? 'border-accent bg-accent-soft text-accent' : 'border-line text-fg-2 hover:bg-surface-2')}
            >
              Preset
            </button>
            {SWATCHES.map((c) => (
              <button
                key={c}
                type="button"
                aria-label={`Highlight ${c}`}
                onClick={() => set({ highlight_color: c })}
                className={cn('size-7 rounded-md border-2', cap.highlight_color?.toUpperCase() === c ? 'border-[var(--fg)]' : 'border-transparent')}
                style={{ background: c, boxShadow: 'inset 0 0 0 1px rgba(0,0,0,0.25)' }}
              />
            ))}
            <Tooltip content="Any colour">
              <label className="relative size-7 cursor-pointer overflow-hidden rounded-md border border-line bg-[conic-gradient(red,yellow,lime,aqua,blue,magenta,red)]">
                <input
                  type="color"
                  className="absolute inset-0 cursor-pointer opacity-0"
                  value={cap.highlight_color ?? preset?.style.highlight_box_color ?? preset?.style.highlight_color ?? '#FFE234'}
                  onChange={(e) => set({ highlight_color: e.target.value.toUpperCase() }, 'cap-color')}
                />
              </label>
            </Tooltip>
          </div>
        </Row>
        <Switch checked={cap.emoji_free} onChange={(v) => set({ emoji_free: v })} label="Emoji-free" hint="Strip emoji from the captions (some fonts draw them as boxes)." />
      </div>
    </div>
  )
}

function sampleWords(words: OutWord[]): OutWord[] {
  const pick = words.slice(0, 12).filter((w) => w.word.replace(/[^\p{L}\p{N}]/gu, '').length >= 2).slice(0, 3)
  const texts = pick.length === 3 ? pick.map((w) => w.word.replace(/[.,!?;:]+$/, '')) : ['This', 'changes', 'everything']
  return texts.map((t, k) => ({ i: k, word: t, start: k * 0.45, end: k * 0.45 + 0.4, src_start: 0, src_end: 0 }))
}

function PresetCard({ preset, active, words, onClick }: { preset: CaptionPreset; active: boolean; words: OutWord[]; onClick: () => void }) {
  const { draft } = useEditor()
  const ref = useRef<HTMLCanvasElement>(null)
  const [hover, setHover] = useState(false)
  const cap = draft.captions
  const style = useMemo(
    () => ({ ...effectiveStyle(preset.style, { scale: 1, max_words_per_line: 3, uppercase: cap.uppercase, highlight_color: active ? cap.highlight_color : null }), max_words_per_line: 3, entrance_pop: false }),
    [preset.style, cap.uppercase, cap.highlight_color, active],
  )
  useEffect(() => {
    const c = ref.current
    if (!c) return
    const ctx = c.getContext('2d')!
    const groups = buildGroups(words, style, 1)
    let k = 1
    const draw = () => {
      const dpr = Math.min(2, window.devicePixelRatio || 1)
      const r = c.getBoundingClientRect()
      c.width = Math.max(10, Math.round(r.width * dpr))
      c.height = Math.max(10, Math.round(r.height * dpr))
      const s = c.width / 760
      ctx.setTransform(1, 0, 0, 1, 0, 0)
      const g = ctx.createLinearGradient(0, 0, c.width, c.height)
      g.addColorStop(0, '#23232b')
      g.addColorStop(1, '#3a3346')
      ctx.fillStyle = g
      ctx.fillRect(0, 0, c.width, c.height)
      ctx.setTransform(s, 0, 0, s, -160 * s, 0)
      groups.forEach((gr) => (gr.layout = undefined))
      drawCaptions(ctx, groups, 50 + k * 450, { style, anchor: { align: 5, y: c.height / s / 2 } })
    }
    draw()
    const off = onFacesLoaded(draw)
    faceMetrics(style.font_name)
    const id = hover || active ? window.setInterval(() => {
      k = (k + 1) % 3
      draw()
    }, 650) : 0
    return () => {
      off()
      window.clearInterval(id)
    }
  }, [words, style, hover, active])
  return (
    <button
      type="button"
      onClick={onClick}
      onMouseEnter={() => setHover(true)}
      onMouseLeave={() => setHover(false)}
      aria-pressed={active}
      title={preset.description}
      className={cn(
        'group overflow-hidden rounded-lg border text-left transition-colors',
        active ? 'border-accent ring-2 ring-[var(--accent)]/30' : 'border-line hover:border-line-strong',
      )}
    >
      <canvas ref={ref} className="block h-[58px] w-full" aria-hidden />
      <div className="flex items-center justify-between gap-1 px-2 py-1">
        <span className={cn('truncate text-[12px] font-medium', active ? 'text-accent' : 'text-fg')}>{preset.name}</span>
        <span className="flex gap-0.5">
          <span className="size-2.5 rounded-full border border-black/20" style={{ background: preset.preview_colors.primary }} />
          <span className="size-2.5 rounded-full border border-black/20" style={{ background: preset.preview_colors.highlight }} />
        </span>
      </div>
    </button>
  )
}

// ---------------------------------------------------------------------------
// Frame
// ---------------------------------------------------------------------------

const LAYOUT_HELP: Record<Layout, { title: string; text: string }> = {
  auto: { title: 'Smart', text: 'The analyzer picks per shot: a speaker crop, a two-person split, or screen + webcam.' },
  single: { title: 'Single 9:16 crop', text: 'Your keyframes exactly, or face tracking when there are none.' },
  split: { title: 'Split', text: 'Two 9:8 crops stacked top/bottom (interviews, reactions), each with keyframes.' },
  fit: { title: 'Fit', text: 'The whole frame over a blurred copy of itself. Nothing is cropped out.' },
}

function FrameTab() {
  const { draft, update, project } = useEditor()
  const err = useFieldError('layout', 'crop_keyframes', 'split_keyframes')
  const nonVertical = (project.clip.aspect ?? '9:16') !== '9:16'
  return (
    <div className="space-y-4">
      {nonVertical && <p className="rounded-lg bg-surface-2 p-2.5 text-[12px] text-fg-2">This clip is {project.clip.aspect}: crop layouts need a 9:16 clip, so only Smart is available.</p>}
      <div className="grid grid-cols-1 gap-2">
        {LAYOUT_OPTIONS.map((o) => {
          const h = LAYOUT_HELP[o.value]
          const active = draft.layout === o.value
          return (
            <button
              key={o.value}
              type="button"
              disabled={nonVertical && o.value !== 'auto'}
              onClick={() => update((d) => ({ ...d, layout: o.value }))}
              aria-pressed={active}
              className={cn(
                'flex items-start gap-3 rounded-lg border p-2.5 text-left transition-colors disabled:opacity-40',
                active ? 'border-accent bg-accent-soft' : 'border-line hover:border-line-strong hover:bg-surface-2',
              )}
            >
              <LayoutIcon layout={o.value} />
              <span className="min-w-0">
                <span className={cn('block text-[13px] font-medium', active ? 'text-accent' : 'text-fg')}>{h.title}</span>
                <span className="block text-[12px] leading-snug text-fg-3">{h.text}</span>
                {o.value === 'fit' && (
                  <span className="mt-1 flex items-center gap-1 text-[11.5px] text-[color-mix(in_oklab,var(--warning),var(--fg)_25%)]">
                    <AlertTriangle className="size-3.5" /> Blurred bars are penalised on TikTok and Reels.
                  </span>
                )}
              </span>
            </button>
          )
        })}
      </div>
      {err && <p className="text-[12px] text-critical-text">{err}</p>}
      <p className="text-[12px] leading-relaxed text-fg-3">
        Move and resize the crop on the source video; keyframes animate it (smooth, linear or hold-then-jump). Before the first and after the last keyframe the crop holds.
      </p>
    </div>
  )
}

function LayoutIcon({ layout }: { layout: Layout }) {
  const box = 'absolute rounded-[2px] bg-[var(--accent)]/70'
  return (
    <span className="relative mt-0.5 h-10 w-[23px] shrink-0 overflow-hidden rounded-[4px] border border-line-strong bg-surface-3">
      {layout === 'single' && <span className={cn(box, 'inset-0.5')} />}
      {layout === 'split' && (
        <>
          <span className={cn(box, 'inset-x-0.5 top-0.5 h-[45%]')} />
          <span className={cn(box, 'inset-x-0.5 bottom-0.5 h-[45%]')} />
        </>
      )}
      {layout === 'fit' && <span className={cn(box, 'inset-x-0 top-[35%] h-[30%]')} />}
      {layout === 'auto' && <span className="absolute inset-0 flex items-center justify-center text-[10px] font-bold text-accent">A</span>}
    </span>
  )
}

// ---------------------------------------------------------------------------
// Text overlays
// ---------------------------------------------------------------------------

function TextTab() {
  const { draft, update, project, derived, player } = useEditor()
  const { out } = usePlayerStatus()
  const titleErr = useFieldError('title_card.text', 'title_card')
  const hookTextErr = useFieldError('hook_text.text')
  const hookTimeErr = useFieldError('hook_text.start_sec', 'hook_text.end_sec')
  const hookErr = useFieldError('hook_text')
  const hk = draft.hook_text
  const setHook = (p: Partial<typeof hk>, coalesce?: string) => update((d) => ({ ...d, hook_text: { ...d.hook_text, ...p } }), coalesce)
  const limits = project.limits
  return (
    <div className="space-y-6">
      <section className="space-y-3">
        <Switch
          checked={draft.title_card.enabled}
          onChange={(v) => update((d) => ({ ...d, title_card: { ...d.title_card, enabled: v, text: d.title_card.text || project.clip.title || '' } }))}
          label="Title card"
          hint="A white card at the top for the whole Short (captioned variant)."
        />
        <Field label="Title" error={titleErr} right={<span className="text-[11px] text-fg-3 tabular">{draft.title_card.text.length}/{limits.title_chars}</span>}>
          <Input
            value={draft.title_card.text}
            maxLength={limits.title_chars}
            placeholder="2-7 words work best"
            disabled={!draft.title_card.enabled}
            onChange={(e) => update((d) => ({ ...d, title_card: { ...d.title_card, text: e.target.value } }), 'title-text')}
          />
        </Field>
        {draft.title_card.enabled && draft.title_card.text.trim().split(/\s+/).length > 7 && <p className="text-[11.5px] text-fg-3">The card shows the first 7 words.</p>}
      </section>
      <section className="space-y-3 border-t border-line pt-5">
        <Switch checked={hk.enabled} onChange={(v) => setHook({ enabled: v })} label="Hook text" hint="Bold text on a dark plate for the opening seconds — the reason to keep watching." />
        {hookErr && !hookTextErr && !hookTimeErr && <p className="text-[12px] text-critical-text">{hookErr}</p>}
        <Field label="Text" error={hookTextErr} right={<span className="text-[11px] text-fg-3 tabular">{hk.text.length}/{limits.hook_chars}</span>}>
          <Input value={hk.text} maxLength={limits.hook_chars} placeholder="Wait for the end…" disabled={!hk.enabled} onChange={(e) => setHook({ text: e.target.value }, 'hook-text')} />
        </Field>
        <div className={cn('grid grid-cols-2 gap-3', !hk.enabled && 'opacity-50')}>
          <Field label="From (s)">
            <div className="flex gap-1">
              <Input
                type="number"
                inputSize="sm"
                min={0}
                step={0.1}
                disabled={!hk.enabled}
                value={hk.start_sec}
                onChange={(e) => setHook({ start_sec: Math.max(0, Number(e.target.value) || 0) }, 'hook-start')}
              />
              <Tooltip content="Start at the playhead">
                <button type="button" disabled={!hk.enabled} className="rounded-md border border-line px-1.5 text-[11px] text-fg-2 hover:bg-surface-2" onClick={() => setHook({ start_sec: r3(out) })}>
                  ⟟
                </button>
              </Tooltip>
            </div>
          </Field>
          <Field label="To (s)">
            <div className="flex gap-1">
              <Input
                type="number"
                inputSize="sm"
                min={0}
                step={0.1}
                disabled={!hk.enabled}
                value={hk.end_sec}
                onChange={(e) => setHook({ end_sec: Math.max(0, Number(e.target.value) || 0) }, 'hook-end')}
              />
              <Tooltip content="End at the playhead">
                <button type="button" disabled={!hk.enabled} className="rounded-md border border-line px-1.5 text-[11px] text-fg-2 hover:bg-surface-2" onClick={() => setHook({ end_sec: r3(out) })}>
                  ⟟
                </button>
              </Tooltip>
            </div>
          </Field>
        </div>
        {hookTimeErr && <p className="text-[12px] text-critical-text">{hookTimeErr}</p>}
        <p className="text-[11.5px] text-fg-3">
          Clip seconds (after cuts and speed) · the Short is {fmtDur(derived.duration)} · playhead {fmtTime(out, 1)}
        </p>
        <Row label="Position" hint={`${Math.round(hk.position * 100)}% from the top`}>
          <Slider ariaLabel="Hook text position" min={0} max={1} step={0.01} value={hk.position} onChange={(v) => setHook({ position: Math.round(v * 100) / 100 }, 'hook-pos')} />
        </Row>
        <button type="button" className="text-[12px] text-accent hover:underline" onClick={() => player.seekOutput(hk.start_sec)} disabled={!hk.enabled}>
          Preview the hook
        </button>
      </section>
    </div>
  )
}

// ---------------------------------------------------------------------------
// Speed
// ---------------------------------------------------------------------------

function SpeedTab() {
  const { draft, update, project, derived } = useEditor()
  const err = useFieldError('speed')
  const [lo, hi] = project.limits.speed
  const kept = derived.duration * draft.speed
  return (
    <div className="space-y-5">
      <Row label="Playback speed" hint={`${draft.speed.toFixed(2)}x`}>
        <Slider ariaLabel="Playback speed" min={lo} max={hi} step={0.05} value={draft.speed} onChange={(v) => update((d) => ({ ...d, speed: Math.round(v * 100) / 100 }), 'speed')} />
      </Row>
      <div className="flex flex-wrap gap-1.5">
        {[1, 1.1, 1.15, 1.25, 1.5].filter((s) => s >= lo && s <= hi).map((s) => (
          <button
            key={s}
            type="button"
            onClick={() => update((d) => ({ ...d, speed: s }))}
            className={cn('h-7 rounded-md border px-2.5 text-xs font-medium tabular', Math.abs(draft.speed - s) < 1e-3 ? 'border-accent bg-accent-soft text-accent' : 'border-line text-fg-2 hover:bg-surface-2')}
          >
            {s}x
          </button>
        ))}
      </div>
      {err && <p className="text-[12px] text-critical-text">{err}</p>}
      <div className="rounded-lg bg-surface-2 p-3 text-[12.5px] text-fg-2">
        <div className="flex justify-between tabular">
          <span>Kept speech</span>
          <span>{fmtDur(kept)}</span>
        </div>
        <div className="flex justify-between font-semibold text-fg tabular">
          <span>Short at {draft.speed}x</span>
          <span>{fmtDur(derived.duration)}</span>
        </div>
      </div>
      <p className="text-[12px] leading-relaxed text-fg-3">
        Pitch stays natural (FFmpeg atempo); captions follow. 1.1x makes slow talkers feel lively; above 1.25x speech starts to sound rushed.
      </p>
    </div>
  )
}
