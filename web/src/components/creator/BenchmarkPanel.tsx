// How one thumbnail compares with the thumbnails of top creators (global and
// Greek): per metric, the typical range of each group (p10-p90 light band,
// p25-p75 strong band, median tick) and where this video sits on it.
import { useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import { AlertTriangle, Check, CheckCircle2, ImageOff, Info, Minus } from 'lucide-react'
import { api } from '@/lib/api'
import { cn, date, pct } from '@/lib/format'
import type { BenchmarkGroupInfo, BenchmarkMetric, BenchmarkPosition, BenchmarkReport, BenchmarkShare, BenchmarkVerdict } from '@/lib/types'
import { EmptyState, ErrorState, Skeleton, Tooltip } from '@/components/ui'
import { list } from './shared'

const CHROME = 'rounded-xl border border-line bg-surface p-4'

const SECTIONS: { id: string; label: string; keys: string[] | null }[] = [
  { id: 'text', label: 'Text', keys: ['textHeight', 'textLines', 'textWords', 'textCoverage'] },
  { id: 'face', label: 'Face', keys: ['faceArea', 'faceCount'] },
  { id: 'image', label: 'Image', keys: null }, // everything else
]

const INT_KEYS = new Set(['textLines', 'textWords', 'faceCount'])

/** Key metrics the summary looks at, in priority order. */
const KEY_METRICS = ['textHeight', 'faceArea', 'contrast', 'colorfulness', 'mobileContrast', 'clutter']

const SAY: Record<string, { low: string; high: string }> = {
  textHeight: { low: 'Text is smaller than', high: 'Text is bigger than' },
  faceArea: { low: 'The face is smaller than in', high: 'The face is bigger than in' },
  contrast: { low: 'Contrast is lower than in', high: 'Contrast is higher than in' },
  colorfulness: { low: 'Colours are duller than in', high: 'Colours are more vivid than in' },
  mobileContrast: { low: 'Contrast on phones is lower than in', high: 'Contrast on phones is higher than in' },
  clutter: { low: 'The image is cleaner than', high: 'The image is busier than' },
}

const VERDICT: Record<BenchmarkVerdict, { color: string; text: string }> = {
  good: { color: 'var(--good)', text: 'text-good-text' },
  typical: { color: 'var(--good)', text: 'text-fg-2' },
  weak: { color: 'var(--warning)', text: 'text-[color-mix(in_oklab,var(--warning),var(--fg)_25%)]' },
  poor: { color: 'var(--critical)', text: 'text-critical-text' },
  unusual: { color: 'var(--serious)', text: 'text-[color-mix(in_oklab,var(--serious),var(--fg)_25%)]' },
  'n/a': { color: 'var(--fg-3)', text: 'text-fg-3' },
}

const DIRECTION: Record<BenchmarkMetric['better'], string> = {
  higher: '↑ higher is better',
  lower: '↓ lower is better',
  band: 'middle is best',
}

const verdictOf = (m: BenchmarkMetric) => VERDICT[m.verdict] ?? VERDICT['n/a']

/* ------------------------------------------------------------------ */
/* Formatting                                                          */
/* ------------------------------------------------------------------ */

function fmtValue(m: BenchmarkMetric, v: number): string {
  if (!Number.isFinite(v)) return '–'
  if (m.unit === '%') return pct(v, v > 0 && v < 0.1 ? 1 : 0)
  if (INT_KEYS.has(m.key)) return String(Math.round(v))
  if (m.key === 'colorfulness') return v.toFixed(0)
  return v.toFixed(2)
}

/** Distribution stats: integer metrics can have fractional quantiles (2.5 words). */
function fmtStat(m: BenchmarkMetric, v: number): string {
  if (INT_KEYS.has(m.key) && Number.isFinite(v) && !Number.isInteger(v)) return v.toFixed(1)
  return fmtValue(m, v)
}

function missingText(m: BenchmarkMetric): string {
  if (m.of === 'text') return 'No text on this thumbnail'
  if (m.of === 'face') return 'No face'
  return 'Not measured'
}

/** Side of the first group's median the value sits on (for band metrics). */
function isLow(m: BenchmarkMetric): boolean {
  const g = list(m.groups)[0]
  if (g && g.percentile >= 0) return g.percentile < 50
  return g ? m.value < g.p50 : false
}

function verdictWord(m: BenchmarkMetric): string {
  switch (m.verdict) {
    case 'good':
      return 'Better than most top creators'
    case 'typical':
      return 'Typical'
    case 'unusual':
      return 'Unusual'
    case 'weak':
    case 'poor': {
      const low = m.better === 'higher' ? true : m.better === 'lower' ? false : isLow(m)
      if (m.verdict === 'weak') return low ? 'Below most top creators' : 'Above most top creators'
      return low ? 'Far below top creators' : 'Far above top creators'
    }
    default:
      return 'Not comparable'
  }
}

/** "Text is smaller than 96% of top creators' thumbnails" */
function summarySentence(m: BenchmarkMetric): string | null {
  const g = list(m.groups)[0]
  if (!g || g.percentile < 0) return null
  const low = isLow(m)
  const share = Math.round(low ? 100 - g.percentile : g.percentile)
  const say = SAY[m.key]
  const lead = say ? (low ? say.low : say.high) : `${m.label} is ${low ? 'lower' : 'higher'} than in`
  return `${lead} ${share}% of ${lcFirst(g.label || 'Top creators')}' thumbnails`
}

function lcFirst(s: string): string {
  return /^Top\b/.test(s) ? s.charAt(0).toLowerCase() + s.slice(1) : s
}

/** "Top Greek creators" -> "Greek" (for compact chips). */
function shortLabel(label: string): string {
  return label.replace(/^top\s+/i, '').replace(/\s+creators$/i, '') || label
}

/* ------------------------------------------------------------------ */
/* Scale                                                               */
/* ------------------------------------------------------------------ */

interface Scale {
  x: (v: number) => number
  clamped: (v: number) => boolean
}

function scaleOf(m: BenchmarkMetric): Scale {
  const gs = list(m.groups).filter((g) => g.n > 0)
  let lo = gs.length ? Math.min(...gs.map((g) => g.p10)) : 0
  let hi = gs.length ? Math.max(...gs.map((g) => g.p90)) : 1
  const span0 = Math.max(hi - lo, 1e-6)
  if (m.has && Number.isFinite(m.value)) {
    // include the value, but an extreme outlier must not squash the bands: it clamps at the edge instead
    lo = Math.min(lo, Math.max(m.value, lo - span0 * 0.6))
    hi = Math.max(hi, Math.min(m.value, hi + span0 * 0.6))
  }
  if (hi - lo < 1e-9) {
    const d = INT_KEYS.has(m.key) ? 1 : Math.max(Math.abs(lo) * 0.5, 0.01)
    lo -= d
    hi += d
  }
  const pad = (hi - lo) * 0.07
  lo = Math.max(0, lo - pad)
  hi = hi + pad
  const span = hi - lo || 1
  return {
    x: (v) => Math.max(0, Math.min(1, (v - lo) / span)) * 100,
    clamped: (v) => v < lo || v > hi,
  }
}

/* ------------------------------------------------------------------ */
/* Pieces                                                              */
/* ------------------------------------------------------------------ */

function RangeBar({ m, g, scale }: { m: BenchmarkMetric; g: BenchmarkPosition; scale: Scale }) {
  const comparable = g.n > 0
  const p = Math.round(g.percentile)
  const you = m.has ? (g.percentile >= 0 ? `, this video p${p}` : ', this video not comparable') : ''
  const tip = comparable
    ? `${g.label}: median ${fmtStat(m, g.p50)}, middle half ${fmtStat(m, g.p25)}-${fmtStat(m, g.p75)}${you}`
    : `${g.label}: no data for this measurement`
  const outer = [scale.x(g.p10), scale.x(g.p90)]
  const inner = [scale.x(g.p25), scale.x(g.p75)]
  const pos = scale.x(m.value)
  return (
    <div className="grid grid-cols-[minmax(0,118px)_minmax(0,1fr)_32px] items-center gap-2.5">
      <span className="truncate text-[11.5px] text-fg-3">{g.label}</span>
      <Tooltip
        content={
          <span className="block">
            {tip}
            {comparable && <span className="mt-0.5 block text-[11.5px] text-fg-3">Light band: middle 80% of {g.n} thumbnails · strong band: middle half</span>}
          </span>
        }
      >
        <div role="img" aria-label={tip} tabIndex={0} className="relative h-4 rounded-sm outline-none focus-visible:ring-2 focus-visible:ring-accent">
          <div className="absolute inset-x-0 top-1/2 h-px -translate-y-1/2 bg-line" />
          {comparable && (
            <>
              <div
                className="absolute top-1/2 h-1.5 -translate-y-1/2 rounded-full bg-[color-mix(in_oklab,var(--fg-3),transparent_74%)]"
                style={{ left: `${outer[0]}%`, width: `max(4px, ${outer[1] - outer[0]}%)` }}
              />
              <div
                className="absolute top-1/2 h-1.5 -translate-y-1/2 rounded-full bg-[color-mix(in_oklab,var(--fg-3),transparent_38%)]"
                style={{ left: `${inner[0]}%`, width: `max(3px, ${inner[1] - inner[0]}%)` }}
              />
              <div className="absolute top-1/2 h-3 w-[2px] -translate-x-1/2 -translate-y-1/2 rounded-full bg-fg-2" style={{ left: `${scale.x(g.p50)}%` }} />
            </>
          )}
          {m.has && Number.isFinite(m.value) && (
            <div
              className={cn(
                'absolute top-1/2 size-3 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-surface shadow-sm',
                scale.clamped(m.value) && 'ring-1 ring-fg-3',
              )}
              style={{ left: `${pos}%`, background: verdictOf(m).color }}
            />
          )}
        </div>
      </Tooltip>
      <span className="text-right text-[11.5px] text-fg-3 tabular">{m.has && comparable && g.percentile >= 0 ? `p${p}` : ''}</span>
    </div>
  )
}

function MetricItem({ m }: { m: BenchmarkMetric }) {
  const scale = useMemo(() => scaleOf(m), [m])
  const v = verdictOf(m)
  const groups = list(m.groups)
  return (
    <div className="grid gap-x-6 gap-y-1.5 py-2.5 @3xl:grid-cols-[minmax(0,300px)_minmax(0,1fr)] @3xl:items-center">
      <div className="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5">
        <Tooltip content={m.plain}>
          <span
            tabIndex={0}
            className="cursor-help text-[13px] font-medium text-fg underline decoration-line-strong decoration-dotted underline-offset-[3px] outline-none focus-visible:text-accent"
          >
            {m.label}
          </span>
        </Tooltip>
        <span className="text-[11px] whitespace-nowrap text-fg-3">{DIRECTION[m.better] ?? ''}</span>
        <span className="ml-auto flex items-baseline gap-2">
          {m.has ? (
            <>
              <span className="text-[13px] font-semibold text-fg tabular">{fmtValue(m, m.value)}</span>
              <span className="inline-flex items-center gap-1.5 self-center text-[12px] whitespace-nowrap">
                <span className="size-1.5 shrink-0 rounded-full" style={{ background: v.color }} aria-hidden />
                <span className={v.text}>{verdictWord(m)}</span>
              </span>
            </>
          ) : (
            <span className="text-[12px] text-fg-3">{missingText(m)}</span>
          )}
        </span>
      </div>
      <div className="space-y-0.5">
        {groups.map((g) => (
          <RangeBar key={g.group} m={m} g={g} scale={scale} />
        ))}
        {groups.length === 0 && <p className="text-[12px] text-fg-3">No benchmark data for this measurement.</p>}
      </div>
    </div>
  )
}

function Summary({ metrics }: { metrics: BenchmarkMetric[] }) {
  const worst = useMemo(() => {
    const sev = (m: BenchmarkMetric) => (m.verdict === 'poor' ? 0 : 1)
    const badness = (m: BenchmarkMetric) => {
      const p = list(m.groups)[0]?.percentile ?? 50
      return m.better === 'lower' ? p : m.better === 'higher' ? 100 - p : Math.abs(p - 50)
    }
    return metrics
      .filter((m) => KEY_METRICS.includes(m.key) && m.has && (m.verdict === 'poor' || m.verdict === 'weak') && (list(m.groups)[0]?.percentile ?? -1) >= 0)
      .sort((a, b) => sev(a) - sev(b) || badness(b) - badness(a) || KEY_METRICS.indexOf(a.key) - KEY_METRICS.indexOf(b.key))
      .slice(0, 3)
      .map((m) => ({ m, text: summarySentence(m) }))
      .filter((x): x is { m: BenchmarkMetric; text: string } => Boolean(x.text))
  }, [metrics])
  if (!worst.length)
    return (
      <div className="flex items-center gap-2 rounded-lg border border-line bg-surface-2 px-3 py-2 text-[13px] text-fg-2">
        <CheckCircle2 className="size-4 shrink-0 text-good-text" />
        In line with top creators on the key measurements (text size, face, contrast, colour, clutter).
      </div>
    )
  return (
    <div className="rounded-lg border border-line bg-surface-2 px-3 py-2">
      <div className="mb-1 flex items-center gap-1.5 text-[12px] font-semibold text-fg-2">
        <AlertTriangle className="size-3.5 text-[var(--warning)]" />
        Biggest gaps
      </div>
      <ul className="space-y-0.5">
        {worst.map(({ m, text }) => (
          <li key={m.key} className="flex items-start gap-2 text-[13px] leading-snug text-fg">
            <span className="mt-[7px] size-1.5 shrink-0 rounded-full" style={{ background: verdictOf(m).color }} aria-hidden />
            {text}
          </li>
        ))}
      </ul>
    </div>
  )
}

const SHARE_COPY: Record<string, { verb: string; yes: string; no: string }> = {
  withText: { verb: 'use text', yes: 'This thumbnail uses text', no: 'This thumbnail has no text' },
  withFace: { verb: 'show a face', yes: 'This thumbnail shows a face', no: 'This thumbnail shows no face' },
}

function ShareChips({ shares, groups }: { shares: BenchmarkShare[]; groups: BenchmarkGroupInfo[] }) {
  if (!shares.length) return null
  return (
    <div className="flex flex-wrap gap-1.5">
      {shares.map((s) => {
        const vals = groups.filter((g) => s.groups && typeof s.groups[g.id] === 'number').map((g) => ({ g, v: s.groups?.[g.id] ?? 0 }))
        if (!vals.length) return null
        const copy = SHARE_COPY[s.key]
        const [first, ...rest] = vals
        const tail = rest.map((x) => ` / ${shortLabel(x.g.label)} ${pct(x.v)}`).join('')
        const text = copy
          ? `${first.g.label} ${copy.verb} in ${pct(first.v)}${tail} of thumbnails`
          : `${s.label}: ${lcFirst(first.g.label)} ${pct(first.v)}${tail}`
        return (
          <Tooltip key={s.key} content={copy ? (s.has ? copy.yes : copy.no) : `This thumbnail: ${s.has ? 'yes' : 'no'}`}>
            <span tabIndex={0} className="inline-flex items-center gap-1.5 rounded-md border border-line bg-surface-2 px-2 py-1 text-[12px] text-fg-2 outline-none focus-visible:ring-2 focus-visible:ring-accent">
              {s.has ? <Check className="size-3.5 shrink-0 text-good-text" aria-label="Yes" /> : <Minus className="size-3.5 shrink-0 text-fg-3" aria-label="No" />}
              {text}
            </span>
          </Tooltip>
        )
      })}
    </div>
  )
}

function Footer({ report }: { report: BenchmarkReport }) {
  const groups = list(report.groups)
  if (!groups.length) return null
  const parts = groups.map((g) => `${list(g.channels).length || g.thumbs} ${lcFirst(g.label)}`)
  const joined = parts.length > 1 ? `${parts.slice(0, -1).join(', ')} and ${parts[parts.length - 1]}` : parts[0]
  const built = date(report.builtAt)
  return (
    <Tooltip
      className="max-w-sm"
      content={
        <span className="block space-y-1.5">
          {groups.map((g) => (
            <span key={g.id} className="block">
              <span className="block font-medium">
                {g.label} · {g.thumbs} thumbnails
              </span>
              <span className="block text-[11.5px] text-fg-3">{list(g.channels).join(', ') || 'Channel list not available'}</span>
            </span>
          ))}
          <span className="block text-[11.5px] text-fg-3">{report.source === 'rebuilt' ? 'Rebuilt from fresh data' : 'Built-in benchmark'}</span>
        </span>
      }
    >
      <p tabIndex={0} className="flex cursor-help items-start gap-1.5 text-[11.5px] leading-snug text-fg-3 outline-none focus-visible:text-fg-2">
        <Info className="mt-px size-3.5 shrink-0" />
        <span>
          Learned from the newest long-form thumbnails of {joined}
          {built !== '–' ? ` (built ${built})` : ''}.
        </span>
      </p>
    </Tooltip>
  )
}

/* ------------------------------------------------------------------ */
/* Panel                                                               */
/* ------------------------------------------------------------------ */

/** Thumbnail vs top creators (global and Greek), metric by metric. */
export function BenchmarkPanel({ videoId, className }: { videoId: string; className?: string }) {
  const q = useQuery({ queryKey: ['video-benchmark', videoId], queryFn: () => api.videoBenchmark(videoId), staleTime: 60_000, enabled: Boolean(videoId) })
  const report = q.data
  const metrics = list(report?.metrics)
  const sections = useMemo(() => {
    const known = new Set(SECTIONS.flatMap((s) => s.keys ?? []))
    return SECTIONS.map((s) => ({
      ...s,
      items: s.keys
        ? s.keys.map((k) => metrics.find((m) => m.key === k)).filter((m): m is BenchmarkMetric => Boolean(m))
        : metrics.filter((m) => !known.has(m.key)),
    })).filter((s) => s.items.length > 0)
  }, [metrics])

  if (q.isLoading)
    return (
      <div className={cn(CHROME, 'space-y-3', className)} aria-busy>
        <Skeleton className="h-[60px]" />
        <div className="flex gap-1.5">
          <Skeleton className="h-7 w-72" />
          <Skeleton className="h-7 w-64" />
        </div>
        {Array.from({ length: 5 }).map((_, i) => (
          <Skeleton key={i} className="h-[62px]" />
        ))}
      </div>
    )
  if (q.error || !report)
    return (
      <div className={cn(CHROME, className)}>
        <ErrorState error={q.error ?? 'No benchmark data'} onRetry={() => q.refetch()} />
      </div>
    )

  return (
    <div className={cn(CHROME, '@container space-y-3', className)}>
      {report.analyzed ? (
        <Summary metrics={metrics} />
      ) : (
        <EmptyState
          className="rounded-lg border border-dashed border-line py-5"
          icon={<ImageOff />}
          title="This thumbnail is not measured yet"
          description="Refresh the video to measure it. The ranges below show what top creators do."
        />
      )}
      <ShareChips shares={list(report.shares)} groups={list(report.groups)} />

      {sections.map((s) => (
        <div key={s.id}>
          <div className="mt-1 border-b border-line pb-1 text-[11.5px] font-semibold tracking-[0.04em] text-fg-3 uppercase">{s.label}</div>
          <div className="divide-y divide-[var(--line)]">
            {s.items.map((m) => (
              <MetricItem key={m.key} m={m} />
            ))}
          </div>
        </div>
      ))}
      {sections.length === 0 && <p className="text-[12.5px] text-fg-3">No measurements in the benchmark yet.</p>}

      <Footer report={report} />
    </div>
  )
}
