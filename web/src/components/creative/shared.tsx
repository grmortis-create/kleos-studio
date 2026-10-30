// Shared building blocks of the Thumbnail lab and Shorts clips screens:
// thumbnail metric descriptors (thresholds mirror internal/scoring), image
// candidates, downloads, provider status, job progress.
import { useEffect, useState, type ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { AlertCircle, CheckCircle2, MinusCircle, XCircle } from 'lucide-react'
import { api } from '@/lib/api'
import { cn, pct } from '@/lib/format'
import { useJob } from '@/lib/live'
import type { AIProvider, Check, Job, ProviderStatus, Suggestion, SuggestionStatus, ThumbMetrics } from '@/lib/types'
import { Badge, Button, Dialog, Progress, Tooltip } from '@/components/ui'

/* ------------------------------------------------------------------ */
/* Providers                                                           */
/* ------------------------------------------------------------------ */

/** Image generator ids handled by internal/creative. */
export const IMAGE_PROVIDER_IDS = ['openai-image', 'gemini-image', 'codex-image', 'comfyui', 'asset-studio']

export function isImageProvider(p: AIProvider): boolean {
  if (IMAGE_PROVIDER_IDS.includes(p.id)) return true
  return p.kind === 'image' || (p.kind === 'local' && (p.capabilities ?? []).includes('image'))
}

/** A provider can be used right now (same rule as AI Hub). */
export const isReady = (p: Pick<AIProvider, 'status'>) => p.status === 'ready'

const STATUS_META: Record<ProviderStatus, { label: string; tone: 'good' | 'warning' | 'critical' | 'neutral' }> = {
  ready: { label: 'Ready', tone: 'good' },
  missing_key: { label: 'Needs key', tone: 'warning' },
  not_installed: { label: 'Not installed', tone: 'neutral' },
  offline: { label: 'Offline', tone: 'critical' },
  error: { label: 'Error', tone: 'critical' },
  disabled: { label: 'Disabled', tone: 'neutral' },
}

export function ProviderStatusBadge({ status }: { status: ProviderStatus | string }) {
  const m = STATUS_META[status as ProviderStatus] ?? { label: status, tone: 'neutral' as const }
  const dot = m.tone === 'good' ? 'var(--good)' : m.tone === 'warning' ? 'var(--warning)' : m.tone === 'critical' ? 'var(--critical)' : 'var(--fg-3)'
  return (
    <Badge tone={m.tone} dot={dot}>
      {m.label}
    </Badge>
  )
}

/** Online / offline pill used by service status cards. */
export function OnlineDot({ online, label }: { online: boolean; label?: ReactNode }) {
  return (
    <span className="inline-flex items-center gap-1.5 text-[12.5px] font-medium text-fg-2">
      <span className="relative flex size-2">
        {online && <span className="absolute inline-flex size-full animate-ping rounded-full opacity-60" style={{ background: 'var(--good)' }} />}
        <span className="relative inline-flex size-2 rounded-full" style={{ background: online ? 'var(--good)' : 'var(--critical)' }} />
      </span>
      {label ?? (online ? 'Online' : 'Offline')}
    </span>
  )
}

/* ------------------------------------------------------------------ */
/* Thumbnail metrics                                                   */
/* ------------------------------------------------------------------ */

export type Level = 'good' | 'warn' | 'bad' | 'info'

export interface MetricDef {
  key: string
  label: string
  target: string
  format: (m: ThumbMetrics) => string
  level: (m: ThumbMetrics) => Level
  /** Higher = better; used to mark the best candidate in compare views. */
  goodness: (m: ThumbMetrics) => number
}

const between = (v: number, lo: number, hi: number) => v >= lo && v <= hi

/** Thresholds mirror the rubric in internal/scoring/methodology.go. */
export const METRICS: MetricDef[] = [
  {
    key: 'contrast',
    label: 'Contrast',
    target: '≥ 22% RMS',
    format: (m) => pct(m.contrast),
    level: (m) => (m.contrast >= 0.22 ? 'good' : m.contrast >= 0.1 ? 'warn' : 'bad'),
    goodness: (m) => m.contrast,
  },
  {
    key: 'mobileContrast',
    label: 'Phone legibility',
    target: '≥ 20% at 168×94',
    format: (m) => pct(m.mobileContrast),
    level: (m) => (m.mobileContrast >= 0.2 ? 'good' : m.mobileContrast >= 0.13 ? 'warn' : 'bad'),
    goodness: (m) => m.mobileContrast,
  },
  {
    key: 'subjectFocus',
    label: 'Focal point',
    target: 'Focus ≥ 50% or a face ≥ 4%',
    format: (m) => (m.faceArea >= 0.04 && m.faceArea * 8 > m.subjectFocus ? `Face ${pct(m.faceArea)}` : pct(m.subjectFocus)),
    level: (m) => (m.faceArea >= 0.04 || m.subjectFocus >= 0.5 ? 'good' : m.subjectFocus >= 0.35 ? 'warn' : 'bad'),
    goodness: (m) => Math.max(m.subjectFocus, Math.min(1, m.faceArea * 8)),
  },
  {
    key: 'faces',
    label: 'Faces',
    target: 'Largest face ≥ 4% of frame',
    format: (m) => (m.faceCount ? `${m.faceCount} · ${pct(m.faceArea)}` : 'None'),
    level: (m) => (!m.faceCount ? 'info' : m.faceArea >= 0.04 ? 'good' : 'warn'),
    goodness: (m) => m.faceArea,
  },
  {
    key: 'colorfulness',
    label: 'Colorfulness',
    target: '≥ 40 (≥ 60 strong)',
    format: (m) => String(Math.round(m.colorfulness)),
    level: (m) => (m.colorfulness >= 40 ? 'good' : m.colorfulness >= 15 ? 'warn' : 'bad'),
    goodness: (m) => m.colorfulness,
  },
  {
    key: 'textCoverage',
    label: 'Text area',
    target: '2-25% of the image',
    format: (m) => (m.textCoverage < 0.005 ? 'No text' : pct(m.textCoverage)),
    level: (m) => (between(m.textCoverage, 0.02, 0.25) ? 'good' : m.textCoverage > 0.4 ? 'bad' : 'warn'),
    goodness: (m) => -Math.abs(m.textCoverage - 0.12),
  },
  {
    key: 'brightness',
    label: 'Brightness',
    target: '35-70% mean luma',
    format: (m) => pct(m.brightness),
    level: (m) => (between(m.brightness, 0.35, 0.7) ? 'good' : between(m.brightness, 0.25, 0.8) ? 'warn' : 'bad'),
    goodness: (m) => -Math.abs(m.brightness - 0.52),
  },
  {
    key: 'clutter',
    label: 'Clutter',
    target: '≤ 45% (lower is cleaner)',
    format: (m) => pct(m.clutter),
    level: (m) => (m.clutter <= 0.45 ? 'good' : m.clutter <= 0.65 ? 'warn' : 'bad'),
    goodness: (m) => -m.clutter,
  },
  {
    key: 'sharpness',
    label: 'Sharpness',
    target: '≥ 35%',
    format: (m) => pct(m.sharpness),
    level: (m) => (m.sharpness >= 0.35 ? 'good' : m.sharpness >= 0.15 ? 'warn' : 'bad'),
    goodness: (m) => m.sharpness,
  },
  {
    key: 'saturation',
    label: 'Saturation',
    target: '20-80%',
    format: (m) => pct(m.saturation),
    level: (m) => (between(m.saturation, 0.2, 0.8) ? 'good' : 'warn'),
    goodness: (m) => -Math.abs(m.saturation - 0.5),
  },
]

/** The four metrics shown on hover in galleries. */
export const KEY_METRICS = ['contrast', 'mobileContrast', 'subjectFocus', 'clutter']

const LEVEL_ICON: Record<Level, { Icon: typeof CheckCircle2; color: string; label: string }> = {
  good: { Icon: CheckCircle2, color: 'var(--good)', label: 'Good' },
  warn: { Icon: AlertCircle, color: 'var(--warning)', label: 'Could be better' },
  bad: { Icon: XCircle, color: 'var(--critical)', label: 'Problem' },
  info: { Icon: MinusCircle, color: 'var(--fg-3)', label: 'Info' },
}

export function LevelIcon({ level, className }: { level: Level; className?: string }) {
  const { Icon, color, label } = LEVEL_ICON[level]
  return <Icon className={cn('size-3.5 shrink-0', className)} style={{ color }} aria-label={label} />
}

/** Grid of measured thumbnail metrics with status icons and targets. */
export function MetricGrid({ metrics, columns = 2, keys, className }: { metrics?: ThumbMetrics | null; columns?: 2 | 3 | 5; keys?: string[]; className?: string }) {
  if (!metrics) return <p className="text-[12.5px] text-fg-3">No measurements yet.</p>
  const defs = keys ? METRICS.filter((d) => keys.includes(d.key)) : METRICS
  return (
    <div
      className={cn(
        'grid gap-1.5',
        columns === 2 && 'grid-cols-2',
        columns === 3 && 'grid-cols-2 sm:grid-cols-3',
        columns === 5 && 'grid-cols-2 sm:grid-cols-3 lg:grid-cols-5',
        className,
      )}
    >
      {defs.map((d) => {
        const lv = d.level(metrics)
        return (
          <Tooltip key={d.key} content={`Target: ${d.target}`}>
            <div className="flex items-center justify-between gap-2 rounded-lg border border-line bg-surface-2 px-2.5 py-1.5">
              <span className="flex min-w-0 items-center gap-1.5">
                <LevelIcon level={lv} />
                <span className="truncate text-[12px] text-fg-3">{d.label}</span>
              </span>
              <span className="text-[12.5px] font-semibold tabular text-fg">{d.format(metrics)}</span>
            </div>
          </Tooltip>
        )
      })}
    </div>
  )
}

/** Compact metric lines for dark overlays on images. */
export function OverlayMetrics({ metrics }: { metrics?: ThumbMetrics | null }) {
  if (!metrics) return null
  return (
    <div className="grid grid-cols-2 gap-x-3 gap-y-0.5">
      {METRICS.filter((d) => KEY_METRICS.includes(d.key)).map((d) => (
        <div key={d.key} className="flex items-center justify-between gap-2 text-[11px] text-white/80">
          <span className="flex items-center gap-1 truncate">
            <LevelIcon level={d.level(metrics)} className="size-3" />
            {d.label}
          </span>
          <span className="font-semibold text-white tabular">{d.format(metrics)}</span>
        </div>
      ))}
    </div>
  )
}

/** Dominant colors swatches (data colors from the analyzer). */
export function Swatches({ colors, size = 14 }: { colors?: string[] | null; size?: number }) {
  const list = (colors ?? []).filter(Boolean).slice(0, 6)
  if (!list.length) return null
  return (
    <span className="inline-flex items-center gap-1" aria-label="Dominant colors">
      {list.map((c) => (
        <Tooltip key={c} content={c}>
          <span className="rounded-[4px] border border-line-strong" style={{ width: size, height: size, background: c }} />
        </Tooltip>
      ))}
    </span>
  )
}

/* ------------------------------------------------------------------ */
/* Candidates                                                          */
/* ------------------------------------------------------------------ */

export interface Candidate {
  key: string
  kind: 'current' | 'generated' | 'upload'
  url: string
  label: string
  score: number
  metrics?: ThumbMetrics | null
  checks?: Check[] | null
  provider?: string
  model?: string
  prompt?: string
  suggestionId?: number
  imageIndex?: number
  status?: SuggestionStatus
  createdAt?: string
  /** "chosen" / "published" when a Change points to this image. */
  applied?: 'chosen' | 'published'
  /** Media file (relative to the media dir) of a stored upload; enables publishing. */
  file?: string
  fileName: string
}

/** Flattens thumbnail_image suggestions into gallery candidates. */
export function candidatesOf(sg: Suggestion, videoId: string, appliedUrls: Map<string, boolean>): Candidate[] {
  return (sg.content.images ?? []).map((img, i) => {
    const url = img.url || (img.file ? `/media/${img.file}` : '')
    const pub = appliedUrls.get(url)
    return {
      key: `${sg.id}:${i}`,
      kind: 'generated' as const,
      url,
      label: `#${sg.id}·${i + 1}`,
      score: img.score,
      metrics: img.metrics,
      provider: img.provider || sg.provider,
      model: img.model || sg.model,
      prompt: img.prompt || sg.content.thumbnail?.prompt,
      suggestionId: sg.id,
      imageIndex: i,
      status: sg.status,
      createdAt: sg.createdAt,
      applied: pub === undefined ? undefined : pub ? 'published' : 'chosen',
      fileName: `kleos-${videoId || 'thumb'}-${sg.id}-${i + 1}.jpg`,
    }
  })
}

export function newestFirst<T extends { createdAt: string; id?: number | string }>(list: T[] | null | undefined): T[] {
  return [...(list ?? [])].sort((a, b) => {
    const d = (b.createdAt ?? '').localeCompare(a.createdAt ?? '')
    if (d) return d
    return String(b.id ?? '').localeCompare(String(a.id ?? ''), undefined, { numeric: true })
  })
}

/* ------------------------------------------------------------------ */
/* Files & downloads                                                   */
/* ------------------------------------------------------------------ */

export function fileToDataUrl(file: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader()
    r.onload = () => resolve(String(r.result))
    r.onerror = () => reject(r.error ?? new Error('Could not read the file'))
    r.readAsDataURL(file)
  })
}

export function fileToText(file: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader()
    r.onload = () => resolve(String(r.result))
    r.onerror = () => reject(r.error ?? new Error('Could not read the file'))
    r.readAsText(file)
  })
}

export async function urlToDataUrl(url: string): Promise<string> {
  const res = await fetch(url, { credentials: 'same-origin' })
  if (!res.ok) throw new Error(`Could not load the image (${res.status})`)
  return fileToDataUrl(await res.blob())
}

/** Downloads a file; falls back to opening it when the browser blocks it. */
export async function downloadFile(url: string, filename: string) {
  try {
    let href = url
    let revoke = false
    if (!url.startsWith('data:')) {
      const res = await fetch(url, { credentials: 'same-origin' })
      if (!res.ok) throw new Error(String(res.status))
      href = URL.createObjectURL(await res.blob())
      revoke = true
    }
    const a = document.createElement('a')
    a.href = href
    a.download = filename
    a.rel = 'noopener'
    document.body.appendChild(a)
    a.click()
    a.remove()
    if (revoke) setTimeout(() => URL.revokeObjectURL(href), 4000)
  } catch {
    window.open(url, '_blank', 'noopener')
  }
}

export async function downloadSequential(items: { url: string; name: string }[], gapMs = 650) {
  for (let i = 0; i < items.length; i++) {
    await downloadFile(items[i].url, items[i].name)
    if (i < items.length - 1) await new Promise((r) => setTimeout(r, gapMs))
  }
}

export function fileExt(url: string, fallback = 'jpg') {
  const d = /^data:[a-z]+\/([a-z0-9.+-]+)[;,]/i.exec(url)
  if (d) return d[1].toLowerCase() === 'jpeg' ? 'jpg' : d[1].toLowerCase()
  const m = /\.([a-z0-9]{2,5})(?:\?|#|$)/i.exec(url)
  return m ? m[1].toLowerCase() : fallback
}

/* ------------------------------------------------------------------ */
/* Publishing accounts                                                 */
/* ------------------------------------------------------------------ */

export function useYtAccounts() {
  return useQuery({ queryKey: ['yt-accounts'], queryFn: api.ytAccounts, staleTime: 60_000, retry: false })
}

/* ------------------------------------------------------------------ */
/* Jobs                                                                */
/* ------------------------------------------------------------------ */

export const isActive = (j?: Pick<Job, 'status'> | null) => !!j && (j.status === 'queued' || j.status === 'running')

/** Live progress row of a tracked job. */
export function JobProgressLine({ jobId, className, fallback }: { jobId?: string | null; className?: string; fallback?: string }) {
  const job = useJob(jobId)
  if (!jobId || !job || !isActive(job)) return null
  return (
    <div className={cn('space-y-1.5', className)} aria-live="polite">
      <div className="flex items-center justify-between gap-3 text-[12px]">
        <span className="truncate text-fg-2">{job.message || fallback || 'Working…'}</span>
        <span className="shrink-0 font-semibold tabular text-fg">{Math.round((job.progress || 0) * 100)}%</span>
      </div>
      <Progress value={Math.max(0.03, job.progress || 0)} />
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Misc                                                                */
/* ------------------------------------------------------------------ */

export function ConfirmDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel = 'Delete',
  onConfirm,
  loading,
}: {
  open: boolean
  onOpenChange: (v: boolean) => void
  title: ReactNode
  description?: ReactNode
  confirmLabel?: string
  onConfirm: () => void
  loading?: boolean
}) {
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={title}
      description={description}
      size="sm"
      footer={
        <>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="danger" loading={loading} onClick={onConfirm}>
            {confirmLabel}
          </Button>
        </>
      }
    >
      <p className="text-[13.5px] text-fg-2">This cannot be undone.</p>
    </Dialog>
  )
}

/** Image with a skeleton until it loads and a quiet fallback on error. */
export function SmartImage({ src, alt = '', className, imgClassName, fallback }: { src: string; alt?: string; className?: string; imgClassName?: string; fallback?: string }) {
  const [state, setState] = useState<'loading' | 'ok' | 'error'>('loading')
  const [cur, setCur] = useState(src)
  useEffect(() => {
    setCur(src)
    setState('loading')
  }, [src])
  return (
    <div className={cn('relative overflow-hidden bg-surface-3', className)}>
      {state === 'loading' && <div className="skeleton absolute inset-0 rounded-none" />}
      {state === 'error' ? (
        <div className="absolute inset-0 flex items-center justify-center text-[11.5px] text-fg-3">Image unavailable</div>
      ) : (
        <img
          src={cur}
          alt={alt}
          loading="lazy"
          referrerPolicy="no-referrer"
          onLoad={() => setState('ok')}
          onError={() => {
            if (fallback && cur !== fallback) setCur(fallback)
            else setState('error')
          }}
          className={cn('size-full object-cover transition-opacity duration-300', state === 'ok' ? 'opacity-100' : 'opacity-0', imgClassName)}
        />
      )}
    </div>
  )
}

/** A thumbnail rendered at real phone size (feed card on a 360 px wide phone). */
export function PhoneSizePreview({ src, label = 'Phone feed size' }: { src: string; label?: string }) {
  return (
    <div className="flex items-end gap-3">
      <div>
        <div className="mb-1 text-[11px] text-fg-3">{label}</div>
        <div className="overflow-hidden rounded-md border border-line" style={{ width: 168, height: 94 }}>
          <img src={src} alt="" className="size-full object-cover" />
        </div>
      </div>
      <div>
        <div className="mb-1 text-[11px] text-fg-3">Suggested</div>
        <div className="overflow-hidden rounded border border-line" style={{ width: 120, height: 68 }}>
          <img src={src} alt="" className="size-full object-cover" />
        </div>
      </div>
    </div>
  )
}

/**
 * Field look-alike built on a div: use it around button groups (Segmented,
 * pickers) where the shared `<label>`-based Field would forward clicks on the
 * label text to the first button.
 */
export function FieldBox({ label, hint, children, className, right }: { label?: ReactNode; hint?: ReactNode; children: ReactNode; className?: string; right?: ReactNode }) {
  return (
    <div className={cn('space-y-1.5', className)} role="group" aria-label={typeof label === 'string' ? label : undefined}>
      {(label || right) && (
        <div className="flex items-center justify-between gap-2">
          <span className="text-[12.5px] font-medium text-fg-2">{label}</span>
          {right}
        </div>
      )}
      {children}
      {hint && <div className="text-xs text-fg-3">{hint}</div>}
    </div>
  )
}

export function KeyValue({ label, children, className }: { label: ReactNode; children: ReactNode; className?: string }) {
  return (
    <div className={cn('min-w-0', className)}>
      <div className="text-[11.5px] font-medium text-fg-3">{label}</div>
      <div className="mt-0.5 text-[13px] text-fg">{children}</div>
    </div>
  )
}
