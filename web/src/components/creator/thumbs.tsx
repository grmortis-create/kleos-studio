// Thumbnail metrics in plain language: thresholds mirror
// internal/scoring/thumbnail.go so "good" here means "passes the rubric".
import type { ReactNode } from 'react'
import { AlertCircle, CheckCircle2, MinusCircle, XCircle } from 'lucide-react'
import { cn, pct } from '@/lib/format'
import type { ThumbMetrics, Video } from '@/lib/types'
import { Badge, Tooltip } from '@/components/ui'
import { list } from './shared'

export type MetricStatus = 'good' | 'warn' | 'bad' | 'info'

export const METRIC_STATUS: Record<MetricStatus, { label: string; color: string; Icon: typeof CheckCircle2 }> = {
  good: { label: 'Good', color: 'var(--good)', Icon: CheckCircle2 },
  warn: { label: 'Could be better', color: 'var(--warning)', Icon: AlertCircle },
  bad: { label: 'Problem', color: 'var(--critical)', Icon: XCircle },
  info: { label: 'Not measured', color: 'var(--fg-3)', Icon: MinusCircle },
}

export interface MetricDef {
  key: string
  label: string
  plain: string
  min: number
  max: number
  good: [number, number]
  value: (t: ThumbMetrics) => number
  format: (t: ThumbMetrics) => string
  status: (t: ThumbMetrics) => MetricStatus
  note?: (t: ThumbMetrics) => string | undefined
}

const f2 = (v: number) => (v ?? 0).toFixed(2)

/**
 * Height of the tallest text line as a share of the image height (0 = no text).
 * Old analyses have no textHeight: derive it from the text boxes like the
 * backend does (boxes are padded by 8% of the line height on each side).
 */
export function textHeightOf(t: ThumbMetrics | undefined | null): number {
  if (!t) return 0
  if (t.textHeight && t.textHeight > 0) return t.textHeight
  const hs = list(t.textBoxes).map((b) => b.h || 0)
  return hs.length ? Math.max(...hs) / 1.16 : 0
}

/** Text size thresholds of the thumbnail.text_size rule (fail < 7%, warn < 10.5%, full >= 14%). */
export const TEXT_SIZE = { fail: 0.07, warn: 0.105, full: 0.14 } as const

/** "5.2%" under 10%, "14%" above (enough precision around the thresholds). */
export const textSizePct = (h: number) => pct(h, h > 0 && h < 0.1 ? 1 : 0)

export function textSizeStatus(h: number): { status: MetricStatus; word: string; tone: 'critical' | 'warning' | 'good' } {
  if (h < TEXT_SIZE.fail) return { status: 'bad', word: 'too small', tone: 'critical' }
  if (h < TEXT_SIZE.warn) return { status: 'warn', word: 'small', tone: 'warning' }
  return { status: 'good', word: h >= TEXT_SIZE.full ? 'big' : 'readable', tone: 'good' }
}

/** Chip "Text size 5% · too small" (nothing when the thumbnail has no text). */
export function TextSizeBadge({ t, className }: { t: ThumbMetrics | undefined | null; className?: string }) {
  const h = textHeightOf(t)
  if (!h) return null
  const s = textSizeStatus(h)
  return (
    <Tooltip content="Height of the biggest text line. On a phone (168×94 px) text below ~7% of the height cannot be read; top creators' median is ~14%.">
      <span className={cn('inline-flex', className)} tabIndex={0}>
        <Badge tone={s.tone}>
          Text size {textSizePct(h)} · {s.word}
        </Badge>
      </span>
    </Tooltip>
  )
}

export const METRICS: MetricDef[] = [
  {
    key: 'brightness',
    label: 'Brightness',
    plain: 'How light the image is. Too dark disappears in dark mode, too bright looks washed out.',
    min: 0,
    max: 1,
    good: [0.35, 0.7],
    value: (t) => t.brightness,
    format: (t) => pct(t.brightness),
    status: ({ brightness: b }) => (b >= 0.35 && b <= 0.7 ? 'good' : (b >= 0.25 && b < 0.35) || (b > 0.7 && b <= 0.8) ? 'warn' : 'bad'),
    note: ({ brightness: b }) => (b < 0.35 ? 'Too dark' : b > 0.7 ? 'Too bright' : undefined),
  },
  {
    key: 'contrast',
    label: 'Contrast',
    plain: 'Separation between light and dark areas. Strong contrast makes the subject pop.',
    min: 0,
    max: 0.45,
    good: [0.22, 0.45],
    value: (t) => t.contrast,
    format: (t) => f2(t.contrast),
    status: ({ contrast: c }) => (c >= 0.22 ? 'good' : c >= 0.1 ? 'warn' : 'bad'),
  },
  {
    key: 'colorfulness',
    label: 'Colourfulness',
    plain: 'How vivid the colours are. Bold, complementary colours stand out in the feed.',
    min: 0,
    max: 120,
    good: [40, 120],
    value: (t) => t.colorfulness,
    format: (t) => (t.colorfulness ?? 0).toFixed(0),
    status: ({ colorfulness: c }) => (c >= 40 ? 'good' : c >= 15 ? 'warn' : 'bad'),
  },
  {
    key: 'saturation',
    label: 'Saturation',
    plain: 'Colour intensity. Dull images look flat; oversaturated ones look cheap.',
    min: 0,
    max: 1,
    good: [0.2, 0.8],
    value: (t) => t.saturation,
    format: (t) => pct(t.saturation),
    status: ({ saturation: s }) => (s >= 0.2 && s <= 0.8 ? 'good' : 'warn'),
    note: ({ saturation: s }) => (s < 0.2 ? 'Dull' : s > 0.8 ? 'Oversaturated' : undefined),
  },
  {
    key: 'sharpness',
    label: 'Sharpness',
    plain: 'How crisp the details are. Blurry frames look low quality.',
    min: 0,
    max: 1,
    good: [0.35, 1],
    value: (t) => t.sharpness,
    format: (t) => f2(t.sharpness),
    status: (t) => (t.sharpness === 0 && t.edgeDensity === 0 ? 'info' : t.sharpness >= 0.35 ? 'good' : t.sharpness >= 0.15 ? 'warn' : 'bad'),
  },
  {
    key: 'faces',
    label: 'Face size',
    plain: 'A large, expressive face is the strongest click driver. Shows the largest face as a share of the frame.',
    min: 0,
    max: 0.3,
    good: [0.04, 0.3],
    value: (t) => t.faceArea,
    format: (t) => (t.faceCount > 0 ? `${t.faceCount} face${t.faceCount === 1 ? '' : 's'} · ${pct(t.faceArea)}` : 'No face'),
    status: (t) => (t.faceCount > 0 ? (t.faceArea >= 0.04 ? 'good' : 'warn') : 'info'),
    note: (t) => (t.faceCount > 0 && t.faceArea < 0.04 ? 'Face too small' : undefined),
  },
  {
    key: 'text',
    label: 'Text coverage',
    plain: 'Share of the image covered by text. 2-4 big words work best.',
    min: 0,
    max: 0.6,
    good: [0.02, 0.25],
    value: (t) => t.textCoverage,
    format: (t) => `${pct(t.textCoverage)} · ${list(t.textBoxes).length} area${list(t.textBoxes).length === 1 ? '' : 's'}`,
    status: (t) => {
      const n = list(t.textBoxes).length
      const c = t.textCoverage
      if (c < 0.02 && n === 0) return 'warn'
      if (c <= 0.25) return n > 6 ? 'warn' : 'good'
      return c <= 0.4 ? 'warn' : 'bad'
    },
    note: (t) => (t.textCoverage < 0.02 && list(t.textBoxes).length === 0 ? 'No text' : t.textCoverage > 0.25 ? 'Too much text' : undefined),
  },
  {
    key: 'textSize',
    label: 'Text size',
    plain: "Height of the biggest text line. On a phone (168×94 px) text below ~7% of the height cannot be read; top creators' median is ~14%.",
    min: 0,
    max: 0.3,
    good: [TEXT_SIZE.warn, 0.3],
    value: (t) => textHeightOf(t),
    format: (t) => {
      const h = textHeightOf(t)
      if (!h) return 'No text'
      const n = t.textLines ?? 0
      return `${textSizePct(h)} of height${n > 0 ? ` · ${n} line${n === 1 ? '' : 's'}` : ''}`
    },
    status: (t) => {
      const h = textHeightOf(t)
      return h ? textSizeStatus(h).status : 'info'
    },
    note: (t) => {
      const h = textHeightOf(t)
      if (!h) return 'No text'
      return h < TEXT_SIZE.fail ? 'Too small for phones' : h < TEXT_SIZE.warn ? 'Small on phones' : undefined
    },
  },
  {
    key: 'clutter',
    label: 'Clutter',
    plain: 'Visual busyness. One subject on a clean background reads best at small sizes.',
    min: 0,
    max: 1,
    good: [0, 0.45],
    value: (t) => t.clutter,
    format: (t) => f2(t.clutter),
    status: ({ clutter: c }) => (c <= 0.45 ? 'good' : c <= 0.65 ? 'warn' : 'bad'),
  },
  {
    key: 'focus',
    label: 'Subject focus',
    plain: 'How clearly one subject dominates the frame.',
    min: 0,
    max: 1,
    good: [0.5, 1],
    value: (t) => t.subjectFocus,
    format: (t) => f2(t.subjectFocus),
    status: ({ subjectFocus: s }) => (s >= 0.5 ? 'good' : 'warn'),
  },
  {
    key: 'mobile',
    label: 'Contrast on phones',
    plain: 'Contrast after shrinking to 168×94 px, the size most viewers see.',
    min: 0,
    max: 0.45,
    good: [0.2, 0.45],
    value: (t) => t.mobileContrast,
    format: (t) => (t.mobileContrast ? f2(t.mobileContrast) : '–'),
    status: (t) => (t.mobileContrast === 0 ? 'info' : t.mobileContrast >= 0.2 ? 'good' : t.mobileContrast >= 0.13 ? 'warn' : 'bad'),
  },
]

/** Meter with the "good" zone shaded and a marker at the value. */
export function MetricMeter({ def, t }: { def: MetricDef; t: ThumbMetrics }) {
  const span = def.max - def.min || 1
  const clamp = (v: number) => Math.max(0, Math.min(1, (v - def.min) / span))
  const a = clamp(def.good[0]) * 100
  const b = clamp(def.good[1]) * 100
  const st = def.status(t)
  const pos = clamp(def.value(t) ?? 0) * 100
  return (
    <div className="relative h-1.5 w-full rounded-full bg-surface-3" aria-hidden>
      <div className="absolute inset-y-0 rounded-full bg-[color-mix(in_oklab,var(--good),transparent_68%)]" style={{ left: `${a}%`, width: `${Math.max(1, b - a)}%` }} />
      {st !== 'info' && (
        <div
          className="absolute top-1/2 size-3 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-surface shadow"
          style={{ left: `${pos}%`, background: METRIC_STATUS[st].color }}
        />
      )}
    </div>
  )
}

export function MetricRow({ def, t }: { def: MetricDef; t: ThumbMetrics }) {
  const st = def.status(t)
  const m = METRIC_STATUS[st]
  const note = def.note?.(t)
  return (
    <div className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-1.5 py-2.5">
      <div className="min-w-0">
        <div className="flex items-center gap-1.5 text-[13px] font-medium text-fg">
          <m.Icon className="size-3.5 shrink-0" style={{ color: m.color }} aria-label={m.label} />
          {def.label}
        </div>
        <div className="text-[12px] leading-snug text-fg-3">{def.plain}</div>
      </div>
      <div className="text-right">
        <div className="text-[13px] font-semibold text-fg tabular">{def.format(t)}</div>
        <div className={cn('text-[11.5px]', st === 'bad' ? 'text-critical-text' : 'text-fg-3')}>{note ?? m.label}</div>
      </div>
      <div className="col-span-2">
        <MetricMeter def={def} t={t} />
      </div>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Channel palette                                                     */
/* ------------------------------------------------------------------ */

function hexToHsl(hex: string): [number, number, number] | null {
  const m = /^#?([0-9a-f]{6})$/i.exec(hex.trim())
  if (!m) return null
  const n = parseInt(m[1], 16)
  const r = ((n >> 16) & 255) / 255
  const g = ((n >> 8) & 255) / 255
  const b = (n & 255) / 255
  const max = Math.max(r, g, b)
  const min = Math.min(r, g, b)
  const l = (max + min) / 2
  if (max === min) return [0, 0, l]
  const d = max - min
  const s = l > 0.5 ? d / (2 - max - min) : d / (max + min)
  let h = 0
  if (max === r) h = (g - b) / d + (g < b ? 6 : 0)
  else if (max === g) h = (b - r) / d + 2
  else h = (r - g) / d + 4
  return [h * 60, s, l]
}

/** Colour family of a hex: 12 hue bins for saturated colours, plus dark / light / grey. */
export function colorFamily(hex: string): string {
  const hsl = hexToHsl(hex)
  if (!hsl) return 'grey'
  const [h, s, l] = hsl
  if (l < 0.16) return 'dark'
  if (l > 0.86) return 'light'
  if (s < 0.22) return 'grey'
  return `h${Math.floor(((h + 15) % 360) / 30)}`
}

/**
 * Channel colour signature: the colour families that recur across thumbnails
 * and the share of videos that use at least one of the top two.
 */
export function paletteSignature(videos: Pick<Video, 'thumb'>[]) {
  const fam = new Map<string, { n: number; sample: string }>()
  const perVideo: string[][] = []
  for (const v of videos) {
    const cols = list(v.thumb?.dominantColors).slice(0, 3)
    if (!cols.length) continue
    const fs = Array.from(new Set(cols.map(colorFamily)))
    perVideo.push(fs)
    cols.forEach((c) => {
      const f = colorFamily(c)
      const cur = fam.get(f)
      if (cur) cur.n++
      else fam.set(f, { n: 1, sample: c })
    })
  }
  const top = [...fam.entries()].sort((a, b) => b[1].n - a[1].n)
  // dark / light / grey are in almost every image: the signature is chromatic only
  const chromatic = top.filter(([f]) => f.startsWith('h'))
  const sig = chromatic.slice(0, 2).map(([f]) => f)
  const consistent = sig.length ? perVideo.filter((fs) => fs.some((f) => sig.includes(f))).length : 0
  return {
    swatches: [...chromatic, ...top.filter(([f]) => !f.startsWith('h'))]
      .slice(0, 5)
      .map(([f, x]) => ({ family: f, color: x.sample, share: perVideo.length ? x.n / (perVideo.length * 3) : 0 })),
    signature: sig.length > 0,
    consistency: perVideo.length ? consistent / perVideo.length : 0,
    analyzed: perVideo.length,
  }
}

export function Swatch({ color, className, children }: { color: string; className?: string; children?: ReactNode }) {
  return (
    <span className={cn('inline-block rounded-[4px] ring-1 ring-black/20 ring-inset', className)} style={{ background: color }}>
      {children}
    </span>
  )
}
