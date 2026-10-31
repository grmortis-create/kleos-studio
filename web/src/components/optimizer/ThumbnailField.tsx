// Thumbnail workbench: current vs candidate viewer with face / text
// overlays, measured metrics, the phone-size preview, an upload zone that
// scores your own image and the gallery of generated thumbnails.
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { agreementAllows } from '@/components/creator/AgreementDialog'
import { Link } from 'react-router'
import { motion } from 'motion/react'
import { BarChart3, CheckCircle2, ExternalLink, Eye, ImagePlus, MoreHorizontal, Palette, ScanFace, Send, Sparkles, Type as TypeIcon, Upload, X } from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { ago, cn, duration, pct } from '@/lib/format'
import { useLocalState } from '@/lib/hooks'
import type { GeneratedImage, Suggestion, ThumbMetrics } from '@/lib/types'
import { Badge, Button, EmptyState, IconButton, Menu, Progress, Segmented, Spinner, Tooltip } from '@/components/ui'
import { Delta, ScorePill } from '@/components/score'
import { ThumbReviewPanel } from '@/components/creator/ThumbReviewPanel'
import { BenchmarkPanel } from '@/components/creator/BenchmarkPanel'
import { TextSizeBadge } from '@/components/creator/thumbs'
import { useOptimizer, type Candidate } from './context'
import { useApplyImage, useChooseCandidate } from './actions'
import { ConfirmDialog } from './Confirm'
import { ImageGenDialog, KEEP_PROMPT } from './ImageGenDialog'
import { fileToThumbDataUrl, ytThumb } from './utils'

export function ThumbnailField() {
  const { video, candidate, current } = useOptimizer()
  const [view, setView] = useState<'current' | 'candidate'>(candidate ? 'candidate' : 'current')
  const lastCandidate = useRef(candidate)
  useEffect(() => {
    if (candidate && candidate !== lastCandidate.current) setView('candidate')
    if (!candidate) setView('current')
    lastCandidate.current = candidate
  }, [candidate])

  const showCandidate = view === 'candidate' && !!candidate
  const currentSrc = api.thumbnailUrl(video.id, video.thumb?.analyzedAt)
  const metrics = showCandidate ? candidate?.metrics : video.thumb
  const score = showCandidate ? (candidate?.score ?? 0) : (current?.thumbnail?.score ?? 0)

  return (
    <div className="space-y-5">
      <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_200px]">
        <div className="min-w-0 space-y-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            {candidate ? (
              <Segmented
                size="sm"
                value={view}
                onChange={setView}
                options={[
                  { value: 'current', label: 'Current' },
                  { value: 'candidate', label: 'Candidate' },
                ]}
              />
            ) : (
              <span className="text-[12.5px] font-medium text-fg-2">Current thumbnail</span>
            )}
            <div className="flex items-center gap-2">
              {showCandidate && candidate && current?.thumbnail && candidate.score ? (
                <Delta value={candidate.score - current.thumbnail.score} />
              ) : null}
              <ScorePill value={score} showLabel />
            </div>
          </div>
          <ThumbViewer key={showCandidate ? candidate?.src : currentSrc} src={showCandidate && candidate ? candidate.src : currentSrc} fallback={video.thumbnailUrl || ytThumb(video.id, 'hqdefault')} metrics={metrics} />
          {candidate && <CandidateActions />}
        </div>
        <div className="space-y-3">
          <PhonePreview />
          <UploadZone />
        </div>
      </div>

      <MetricsGrid metrics={metrics} compare={showCandidate ? video.thumb : undefined} />
      <Insights candidateShown={showCandidate} />
      <Gallery />
    </div>
  )
}

/* ------------------------------------------------------------------ */

function ThumbViewer({ src, fallback, metrics }: { src: string; fallback: string; metrics?: ThumbMetrics }) {
  const [faces, setFaces] = useState(true)
  const [text, setText] = useState(true)
  const [img, setImg] = useState(src)
  const ratio = metrics && metrics.width > 0 && metrics.height > 0 ? metrics.width / metrics.height : 16 / 9
  const faceBoxes = metrics?.faces ?? []
  const textBoxes = metrics?.textBoxes ?? []
  return (
    <div className="space-y-2">
      <div className="relative w-full overflow-hidden rounded-xl border border-line bg-surface-3" style={{ aspectRatio: String(ratio) }}>
        <img src={img} alt="Thumbnail" className="absolute inset-0 size-full object-fill" referrerPolicy="no-referrer" onError={() => img !== fallback && setImg(fallback)} />
        {faces &&
          faceBoxes.map((b, i) => (
            <span
              key={`f${i}`}
              className="absolute rounded-md border-2 border-[var(--s3)] shadow-[0_0_0_1px_rgba(0,0,0,0.35)]"
              style={{ left: `${b.x * 100}%`, top: `${b.y * 100}%`, width: `${b.w * 100}%`, height: `${b.h * 100}%` }}
            >
              <span className="absolute -top-5 left-0 rounded bg-[var(--s3)] px-1 text-[10px] font-semibold text-white">face</span>
            </span>
          ))}
        {text &&
          textBoxes.map((b, i) => (
            <span
              key={`t${i}`}
              className="absolute rounded-sm border-2 border-dashed border-[var(--s4)] bg-[color-mix(in_oklab,var(--s4),transparent_88%)]"
              style={{ left: `${b.x * 100}%`, top: `${b.y * 100}%`, width: `${b.w * 100}%`, height: `${b.h * 100}%` }}
            />
          ))}
      </div>
      <div className="flex flex-wrap items-center gap-1.5">
        <OverlayToggle on={faces} onChange={setFaces} icon={<ScanFace />} label={`Faces · ${metrics?.faceCount ?? faceBoxes.length}`} color="var(--s3)" disabled={!metrics} />
        <OverlayToggle on={text} onChange={setText} icon={<TypeIcon />} label={`Text boxes · ${textBoxes.length}`} color="var(--s4)" disabled={!metrics} />
        {!metrics && <span className="text-[11.5px] text-fg-3">No image analysis yet - refresh the video to measure it.</span>}
      </div>
    </div>
  )
}

function OverlayToggle({ on, onChange, icon, label, color, disabled }: { on: boolean; onChange: (v: boolean) => void; icon: ReactNode; label: string; color: string; disabled?: boolean }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      disabled={disabled}
      onClick={() => onChange(!on)}
      className={cn(
        'inline-flex h-7 items-center gap-1.5 rounded-lg border px-2 text-[12px] font-medium transition-colors disabled:opacity-40 [&>svg]:size-3.5',
        on ? 'border-line-strong bg-surface-3 text-fg' : 'border-line text-fg-3 hover:text-fg',
      )}
    >
      <span className="size-2 rounded-sm" style={{ background: on ? color : 'transparent', outline: `1.5px solid ${color}` }} />
      {icon}
      {label}
    </button>
  )
}

/* ------------------------------------------------------------------ */

function PhonePreview() {
  const { video, candidate, currentThumb } = useOptimizer()
  const tiles = [{ label: 'Current', src: currentThumb }, ...(candidate ? [{ label: 'Candidate', src: candidate.src }] : [])]
  return (
    <div className="rounded-xl border border-line bg-surface-2 p-3">
      <div className="mb-2 text-[11.5px] font-semibold tracking-[0.04em] text-fg-3 uppercase">Phone size · 168×94</div>
      <div className="flex flex-wrap gap-3">
        {tiles.map((t) => (
          <div key={t.label}>
            <div className="relative h-[94px] w-[168px] overflow-hidden rounded-lg bg-surface-3">
              <img src={t.src} alt="" className="size-full object-cover" referrerPolicy="no-referrer" />
              {video.durationSec > 0 && (
                <span className="absolute right-1 bottom-1 rounded bg-black/80 px-1 text-[10px] font-semibold text-white tabular">{duration(video.durationSec)}</span>
              )}
            </div>
            <div className="mt-1 text-[11.5px] text-fg-3">{t.label}</div>
          </div>
        ))}
      </div>
    </div>
  )
}

/* ------------------------------------------------------------------ */

function UploadZone() {
  const { setCandidate, addUpload } = useOptimizer()
  const [busy, setBusy] = useState(false)
  const [over, setOver] = useState(false)
  const input = useRef<HTMLInputElement>(null)

  const score = useCallback(
    async (file: File | undefined | null) => {
      if (!file) return
      if (!file.type.startsWith('image/')) {
        toast.error('That is not an image', { description: 'Use a PNG, JPG or WebP.' })
        return
      }
      setBusy(true)
      try {
        const dataUrl = await fileToThumbDataUrl(file)
        const res = await api.scoreImage(dataUrl)
        const c: Candidate = {
          src: dataUrl,
          label: file.name || 'Pasted image',
          source: 'upload',
          metrics: res.metrics,
          score: res.score?.score,
          element: res.score,
        }
        setCandidate(c)
        addUpload(c)
        toast.success(`Candidate scored ${res.score?.score?.toFixed(1) ?? '–'} / 10`, { description: c.label })
      } catch (e) {
        toast.error('Could not score the image', { description: (e as Error).message })
      } finally {
        setBusy(false)
      }
    },
    [setCandidate, addUpload],
  )

  // paste an image anywhere on the page while the Thumbnail tab is open
  useEffect(() => {
    const onPaste = (e: ClipboardEvent) => {
      const t = e.target as HTMLElement | null
      if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.isContentEditable)) return
      const file = Array.from(e.clipboardData?.files ?? []).find((f) => f.type.startsWith('image/'))
      if (file) {
        e.preventDefault()
        score(file)
      }
    }
    window.addEventListener('paste', onPaste)
    return () => window.removeEventListener('paste', onPaste)
  }, [score])

  return (
    <div
      onDragOver={(e) => {
        e.preventDefault()
        setOver(true)
      }}
      onDragLeave={() => setOver(false)}
      onDrop={(e) => {
        e.preventDefault()
        setOver(false)
        score(e.dataTransfer.files?.[0])
      }}
      className={cn(
        'relative rounded-xl border border-dashed p-3 text-center transition-colors',
        over ? 'border-accent bg-accent-soft' : 'border-line-strong bg-surface-2/50 hover:border-accent/60',
      )}
    >
      <input ref={input} type="file" accept="image/*" className="hidden" onChange={(e) => score(e.target.files?.[0])} />
      {busy ? (
        <div className="flex h-[92px] flex-col items-center justify-center gap-2 text-[12.5px] text-fg-3">
          <Spinner />
          Measuring the image…
        </div>
      ) : (
        <button type="button" onClick={() => input.current?.click()} className="flex w-full flex-col items-center gap-1.5 py-1.5">
          <span className="flex size-8 items-center justify-center rounded-lg bg-surface-3 text-fg-2">
            <Upload className="size-4" />
          </span>
          <span className="text-[12.5px] font-medium text-fg">Test your own image</span>
          <span className="text-[11.5px] leading-snug text-fg-3">Drop, browse or paste. Scored with the same rubric.</span>
        </button>
      )}
    </div>
  )
}

/* ------------------------------------------------------------------ */

/** The candidate's score, storage state and the "use it" actions. */
function CandidateActions() {
  const { candidate, setCandidate, current, canPublish, accountsLoading, detail } = useOptimizer()
  const choose = useChooseCandidate()
  const [confirm, setConfirm] = useState(false)
  const [improve, setImprove] = useState(false)
  const [chosenSrc, setChosenSrc] = useState<string | null>(null)
  if (!candidate) return null
  const cur = current?.thumbnail?.score ?? 0
  const uploaded = candidate.source === 'upload'
  const chosen = chosenSrc === candidate.src
  const publishReason = accountsLoading
    ? 'Checking connected channels…'
    : !canPublish
      ? 'This channel is not connected for publishing. The channel owner signs in with Google in Settings → Publishing.'
      : !agreementAllows(detail.creator?.agreement, 'thumbnail')
        ? `The agreement with ${detail.creator?.title ?? 'this creator'} does not include the thumbnail. Send the image to the creator, or change the agreement.`
        : undefined
  const pending = choose.isPending ? choose.variables?.publish : undefined
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-2 rounded-xl border border-accent/40 bg-accent-soft px-3 py-2.5">
      <div className="flex min-w-[240px] flex-1 items-center gap-2.5">
        <img src={candidate.src} alt="" className="aspect-video w-14 shrink-0 rounded-md object-cover" referrerPolicy="no-referrer" />
        <div className="min-w-0">
          <div className="flex items-center gap-1.5">
            <span className="truncate text-[12.5px] font-medium text-fg" title={candidate.label}>
              {candidate.label}
            </span>
            {candidate.score ? <ScorePill value={candidate.score} size="sm" /> : null}
            {candidate.score && cur ? <Delta value={candidate.score - cur} className="text-[11px]" /> : null}
          </div>
          <div className="text-[11.5px] text-fg-3">
            {uploaded
              ? candidate.file
                ? `Stored · ${candidate.width || 1280}×${candidate.height || 720} JPEG, ready for YouTube`
                : 'Your image · saved as a 1280×720 JPEG on use'
              : 'Generated thumbnail'}
            {chosen && <span className="text-good-text"> · marked as chosen</span>}
          </div>
        </div>
      </div>
      <div className="ml-auto flex items-center gap-1.5">
        <IconButton label="Clear candidate" size="sm" onClick={() => setCandidate(null)}>
          <X className="size-3.5" />
        </IconButton>
        <Tooltip content="Use this image as the starting point: the AI improves it and can add text">
          <span>
            <Button size="xs" variant="secondary" icon={<Sparkles className="size-3.5" />} onClick={() => setImprove(true)}>
              Improve with AI
            </Button>
          </span>
        </Tooltip>
        <Button
          size="xs"
          variant="outline"
          loading={pending === false}
          disabled={choose.isPending || chosen}
          icon={chosen ? <CheckCircle2 className="size-3.5 text-good-text" /> : <ImagePlus className="size-3.5" />}
          onClick={() => choose.mutate({ publish: false }, { onSuccess: (r) => setChosenSrc(r.src) })}
        >
          {chosen ? 'Chosen' : 'Mark as chosen'}
        </Button>
        <Tooltip content={publishReason}>
          <span>
            <Button
              size="xs"
              variant="brand"
              loading={pending === true}
              disabled={!!publishReason || choose.isPending}
              icon={<Send className="size-3.5" />}
              onClick={() => setConfirm(true)}
            >
              Publish to YouTube
            </Button>
          </span>
        </Tooltip>
      </div>
      <ConfirmDialog
        open={confirm}
        onOpenChange={setConfirm}
        title="Publish this thumbnail?"
        description="It replaces the live thumbnail of the video on YouTube. The previous one stays in the change history."
        confirmLabel="Publish to YouTube"
        icon={<Send className="size-4" />}
        loading={pending === true}
        onConfirm={() => choose.mutate({ publish: true }, { onSettled: () => setConfirm(false) })}
      >
        <img src={candidate.src} alt="" className="aspect-video w-full rounded-xl object-cover" referrerPolicy="no-referrer" />
        <div className="mt-3 flex items-center gap-2 text-[12.5px] text-fg-3">
          Thumbnail score <ScorePill value={candidate.score} size="sm" />
          {candidate.score && cur ? (
            <>
              vs {cur.toFixed(1)} now <Delta value={candidate.score - cur} />
            </>
          ) : null}
        </div>
      </ConfirmDialog>
      <ImageGenDialog open={improve} onOpenChange={setImprove} prompt={KEEP_PROMPT} reference={{ src: candidate.src, label: candidate.label }} />
    </div>
  )
}

interface MetricDef {
  key: keyof ThumbMetrics
  label: string
  hint: string
  fmt: (m: ThumbMetrics) => string
  frac: (m: ThumbMetrics) => number
  /** Lower is better (shown inverted in the delta). */
  invert?: boolean
}

const METRICS: MetricDef[] = [
  { key: 'contrast', label: 'Contrast', hint: 'RMS contrast of brightness', fmt: (m) => pct(m.contrast), frac: (m) => m.contrast / 0.4 },
  { key: 'mobileContrast', label: 'Mobile contrast', hint: 'Contrast after shrinking to 168×94', fmt: (m) => pct(m.mobileContrast), frac: (m) => m.mobileContrast / 0.4 },
  { key: 'brightness', label: 'Brightness', hint: 'Mean brightness (0-100%)', fmt: (m) => pct(m.brightness), frac: (m) => m.brightness },
  { key: 'colorfulness', label: 'Colorfulness', hint: 'Hasler-Süsstrunk (0 - ~150)', fmt: (m) => Math.round(m.colorfulness).toString(), frac: (m) => m.colorfulness / 120 },
  { key: 'saturation', label: 'Saturation', hint: 'Mean color saturation', fmt: (m) => pct(m.saturation), frac: (m) => m.saturation },
  { key: 'sharpness', label: 'Sharpness', hint: 'Normalized edge variance', fmt: (m) => pct(m.sharpness), frac: (m) => m.sharpness },
  { key: 'clutter', label: 'Clutter', hint: 'Visual complexity (lower reads better on phones)', fmt: (m) => pct(m.clutter), frac: (m) => m.clutter, invert: true },
  { key: 'textCoverage', label: 'Text coverage', hint: 'Share of the image covered by text', fmt: (m) => pct(m.textCoverage), frac: (m) => m.textCoverage / 0.4 },
  { key: 'faceArea', label: 'Largest face', hint: 'Area of the biggest face', fmt: (m) => (m.faceCount ? pct(m.faceArea) : 'none'), frac: (m) => m.faceArea / 0.25 },
  { key: 'subjectFocus', label: 'Subject focus', hint: 'How concentrated the salient region is', fmt: (m) => pct(m.subjectFocus), frac: (m) => m.subjectFocus },
]

function MetricsGrid({ metrics, compare }: { metrics?: ThumbMetrics; compare?: ThumbMetrics }) {
  if (!metrics) return null
  return (
    <div className="space-y-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-[12.5px] font-semibold text-fg-2">Measured</span>
        <span className="flex flex-wrap items-center gap-1.5 text-[11.5px] text-fg-3">
          <span className="tabular">
            {metrics.width}×{metrics.height}
          </span>
          {metrics.variant && <Badge>{metrics.variant}</Badge>}
          {metrics.variant !== 'generated' && (
            <Badge tone={metrics.customLikely ? 'good' : 'warning'}>{metrics.customLikely ? 'Custom thumbnail' : 'Looks like a frame grab'}</Badge>
          )}
          <TextSizeBadge t={metrics} />
          {(metrics.dominantColors ?? []).length > 0 && (
            <span className="ml-1 inline-flex items-center gap-1">
              <Palette className="size-3.5" />
              {(metrics.dominantColors ?? []).slice(0, 6).map((c) => (
                <Tooltip key={c} content={c}>
                  <span className="size-3.5 rounded-[4px] border border-line-strong" style={{ background: c }} />
                </Tooltip>
              ))}
            </span>
          )}
        </span>
      </div>
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 2xl:grid-cols-5">
        {METRICS.map((d) => {
          const v = Number(metrics[d.key]) || 0
          const prev = compare ? Number(compare[d.key]) || 0 : undefined
          const delta = prev !== undefined ? (v - prev) * (d.key === 'colorfulness' ? 1 : 100) : 0
          return (
            <Tooltip key={d.key} content={d.hint}>
              <div className="rounded-lg border border-line bg-surface-2 px-2.5 py-2">
                <div className="flex items-center justify-between gap-1 text-[11.5px] text-fg-3">
                  <span className="truncate">{d.label}</span>
                  {prev !== undefined && Math.abs(delta) >= 1 && <Delta value={delta} digits={0} invert={d.invert} className="text-[10.5px]" />}
                </div>
                <div className="mt-0.5 text-[14px] font-semibold text-fg tabular">{d.fmt(metrics)}</div>
                <div className="mt-1.5 h-1 overflow-hidden rounded-full bg-surface-3">
                  <motion.div
                    className="h-full rounded-full bg-fg-3"
                    animate={{ width: `${Math.max(2, Math.min(1, d.frac(metrics)) * 100)}%` }}
                    transition={{ duration: 0.4 }}
                  />
                </div>
              </div>
            </Tooltip>
          )
        })}
      </div>
    </div>
  )
}

/* ------------------------------------------------------------------ */

/** AI vision review and the comparison with top creators (of the live thumbnail). */
function Insights({ candidateShown }: { candidateShown: boolean }) {
  const { video } = useOptimizer()
  const [tab, setTab] = useLocalState<'review' | 'benchmark'>('optimizer:thumb-insights', 'review')
  return (
    <div className="space-y-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="flex items-center gap-2 text-[12.5px] font-semibold text-fg-2">
          Current thumbnail
          {candidateShown && <span className="font-normal text-fg-3">· not the candidate</span>}
        </span>
        <Segmented<'review' | 'benchmark'>
          size="sm"
          value={tab}
          onChange={setTab}
          options={[
            { value: 'review', label: 'AI review', icon: <Eye className="size-3.5" /> },
            { value: 'benchmark', label: 'Top creators', icon: <BarChart3 className="size-3.5" /> },
          ]}
        />
      </div>
      {tab === 'review' ? <ThumbReviewPanel video={video} /> : <BenchmarkPanel videoId={video.id} />}
    </div>
  )
}

/* ------------------------------------------------------------------ */

interface Tile {
  sug: Suggestion
  img: GeneratedImage
  index: number
}

function Gallery() {
  const { detail, video, candidate, setCandidate, imageJobs, canPublish } = useOptimizer()
  const apply = useApplyImage(video.id)
  const [confirm, setConfirm] = useState<Tile | null>(null)
  const tiles = useMemo<Tile[]>(
    () =>
      (detail.suggestions ?? [])
        .filter((s) => s.task === 'thumbnail_image')
        .flatMap((s) => (s.content?.images ?? []).map((img, index) => ({ sug: s, img, index }))),
    [detail.suggestions],
  )
  const isCandidate = (t: Tile) => candidate?.suggestionId === t.sug.id && candidate.imageIndex === t.index
  const preview = (t: Tile) =>
    setCandidate({
      src: t.img.url,
      label: `${t.sug.provider}${t.img.model ? ` · ${t.img.model}` : ''} #${t.index + 1}`,
      source: 'generated',
      metrics: t.img.metrics,
      score: t.img.score,
      suggestionId: t.sug.id,
      imageIndex: t.index,
    })

  return (
    <div className="space-y-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="flex items-center gap-2 text-[12.5px] font-semibold text-fg-2">
          <Sparkles className="size-4 text-fg-3" />
          Generated thumbnails
          {tiles.length > 0 && <span className="font-normal text-fg-3">{tiles.length}</span>}
        </span>
        <Link to={`/creative?videoId=${encodeURIComponent(video.id)}`}>
          <Button size="xs" variant="ghost" iconRight={<ExternalLink className="size-3.5" />}>
            Open in Creative Lab
          </Button>
        </Link>
      </div>
      {tiles.length === 0 && imageJobs.length === 0 ? (
        <EmptyState
          className="rounded-xl border border-dashed border-line py-8"
          icon={<ImagePlus />}
          title="No generated thumbnails yet"
          description="Run a Thumbnail review in the AI panel, then press Generate images on its image prompt."
        />
      ) : (
        <div className="grid grid-cols-2 gap-3 md:grid-cols-3">
          {imageJobs.map((j) => (
            <div key={j.id} className="overflow-hidden rounded-xl border border-line bg-surface-2 animate-fade-in">
              <div className="skeleton aspect-video rounded-none" />
              <div className="space-y-1.5 p-2.5">
                <div className="truncate text-[12px] text-fg-2">{j.message || 'Generating…'}</div>
                <Progress value={j.progress} />
              </div>
            </div>
          ))}
          {tiles.map((t) => (
            <div
              key={`${t.sug.id}-${t.index}`}
              className={cn(
                'group overflow-hidden rounded-xl border bg-surface-2 transition-colors animate-fade-in',
                isCandidate(t) ? 'border-accent ring-2 ring-accent/25' : 'border-line hover:border-line-strong',
              )}
            >
              <button type="button" onClick={() => preview(t)} className="relative block aspect-video w-full overflow-hidden bg-surface-3">
                <img src={t.img.url} alt="" loading="lazy" className="size-full object-cover transition-transform duration-300 group-hover:scale-[1.02]" />
                <span className="absolute top-1.5 left-1.5">
                  <ScorePill value={t.img.score} size="sm" className="border-transparent bg-black/70 text-white" />
                </span>
                {isCandidate(t) && (
                  <span className="absolute top-1.5 right-1.5">
                    <Badge tone="accent" className="bg-black/70">Candidate</Badge>
                  </span>
                )}
                {t.sug.status === 'applied' && (
                  <span className="absolute right-1.5 bottom-1.5">
                    <Badge tone="good" className="bg-black/70">Applied</Badge>
                  </span>
                )}
              </button>
              <div className="flex items-center gap-1 p-2">
                <div className="min-w-0 flex-1">
                  <div className="truncate text-[12px] font-medium text-fg">{t.img.model || t.sug.model || t.sug.provider}</div>
                  <div className="truncate text-[11px] text-fg-3">
                    {t.sug.provider} · {ago(t.sug.createdAt)}
                  </div>
                </div>
                <Menu
                  trigger={
                    <IconButton label="Thumbnail actions" size="sm">
                      <MoreHorizontal className="size-4" />
                    </IconButton>
                  }
                  items={[
                    { label: 'Preview as candidate', icon: <ScanFace />, onSelect: () => preview(t) },
                    {
                      label: 'Use as thumbnail · mark applied',
                      icon: <ImagePlus />,
                      onSelect: () => apply.mutate({ suggestionId: t.sug.id, imageIndex: t.index, publish: false }),
                    },
                    {
                      label: canPublish ? 'Use as thumbnail · publish' : 'Publish (connect the channel first)',
                      icon: <Send />,
                      disabled: !canPublish,
                      onSelect: () => setConfirm(t),
                    },
                    { separator: true, label: '' },
                    { label: 'Open full size', icon: <ExternalLink />, href: t.img.url },
                    {
                      label: 'Copy prompt',
                      icon: <Sparkles />,
                      onSelect: () => {
                        navigator.clipboard?.writeText(t.img.prompt || t.sug.content?.thumbnail?.prompt || '').then(() => toast.success('Prompt copied'))
                      },
                    },
                  ]}
                />
              </div>
            </div>
          ))}
        </div>
      )}
      <ConfirmDialog
        open={!!confirm}
        onOpenChange={(v) => !v && setConfirm(null)}
        title="Publish this thumbnail?"
        description="It replaces the live thumbnail of the video on YouTube."
        confirmLabel="Publish to YouTube"
        icon={<Send className="size-4" />}
        loading={apply.isPending}
        onConfirm={() => {
          if (!confirm) return
          apply.mutate({ suggestionId: confirm.sug.id, imageIndex: confirm.index, publish: true }, { onSettled: () => setConfirm(null) })
        }}
      >
        {confirm && <img src={confirm.img.url} alt="" className="aspect-video w-full rounded-xl object-cover" />}
      </ConfirmDialog>
    </div>
  )
}
