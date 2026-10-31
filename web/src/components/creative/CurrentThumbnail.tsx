// The live thumbnail of the chosen video: big preview with detection overlays,
// rubric score, measured metrics and the failing checks.
import { useState } from 'react'
import { Download, ImageIcon, ScanFace } from 'lucide-react'
import { api } from '@/lib/api'
import { cn, duration } from '@/lib/format'
import type { Box, ThumbMetrics, VideoDetail } from '@/lib/types'
import { Card, CardBody, CardHeader, IconButton, Switch } from '@/components/ui'
import { BandBadge, CheckList, ScoreRing } from '@/components/score'
import { downloadFile, MetricGrid, PhoneSizePreview, SmartImage, Swatches } from './shared'

/** Image with optional overlays: detected faces, text regions and the time stamp zone. */
export function ThumbnailStage({
  src,
  fallback,
  metrics,
  showDetections,
  durationSec,
  className,
}: {
  src: string
  fallback?: string
  metrics?: ThumbMetrics | null
  showDetections?: boolean
  durationSec?: number
  className?: string
}) {
  const faces = metrics?.faces ?? []
  const texts = metrics?.textBoxes ?? []
  return (
    <div className={cn('relative aspect-video overflow-hidden rounded-xl border border-line bg-surface-3', className)}>
      <SmartImage src={src} fallback={fallback} className="absolute inset-0" />
      {showDetections && (
        <div className="pointer-events-none absolute inset-0 animate-fade-in">
          {faces.map((b, i) => (
            <BoxMark key={`f${i}`} box={b} color="var(--s3)" label={i === 0 ? 'Face' : undefined} />
          ))}
          {texts.map((b, i) => (
            <BoxMark key={`t${i}`} box={b} color="var(--s4)" label={i === 0 ? 'Text' : undefined} />
          ))}
          {/* YouTube draws the duration in the lower-right corner. */}
          <div
            className="absolute right-[2%] bottom-[3%] flex h-[13%] w-[17%] items-center justify-center rounded border border-dashed text-[10px] font-semibold text-white/90"
            style={{ borderColor: 'var(--critical)', background: 'color-mix(in oklab, var(--critical), transparent 75%)' }}
          >
            Time stamp
          </div>
        </div>
      )}
      {!showDetections && durationSec ? (
        <span className="absolute right-2 bottom-2 rounded bg-black/80 px-1.5 text-[12px] font-semibold text-white tabular">{duration(durationSec)}</span>
      ) : null}
    </div>
  )
}

function BoxMark({ box, color, label }: { box: Box; color: string; label?: string }) {
  return (
    <div
      className="absolute rounded-[3px] border-2"
      style={{ left: `${box.x * 100}%`, top: `${box.y * 100}%`, width: `${box.w * 100}%`, height: `${box.h * 100}%`, borderColor: color }}
    >
      {label && (
        <span className="absolute -top-[18px] left-[-2px] rounded-t px-1 text-[10px] leading-4 font-semibold text-white" style={{ background: color }}>
          {label}
        </span>
      )}
    </div>
  )
}

export function DetectionLegend() {
  return (
    <div className="flex flex-wrap items-center gap-3 text-[11.5px] text-fg-3">
      <span className="inline-flex items-center gap-1.5">
        <span className="size-2.5 rounded-[3px] border-2" style={{ borderColor: 'var(--s3)' }} />
        Faces
      </span>
      <span className="inline-flex items-center gap-1.5">
        <span className="size-2.5 rounded-[3px] border-2" style={{ borderColor: 'var(--s4)' }} />
        Text regions
      </span>
      <span className="inline-flex items-center gap-1.5">
        <span className="size-2.5 rounded-[3px] border border-dashed" style={{ borderColor: 'var(--critical)' }} />
        Time stamp zone
      </span>
    </div>
  )
}

export function CurrentThumbnailCard({ detail }: { detail: VideoDetail }) {
  const v = detail.video
  const ts = v.scores?.thumbnail
  const [detect, setDetect] = useState(false)
  const [showPassed, setShowPassed] = useState(false)
  const [showFixes, setShowFixes] = useState(false)
  const checks = ts?.checks ?? []
  const failing = checks.filter((c) => c.status === 'fail').length
  const warnings = checks.filter((c) => c.status === 'warn').length
  const src = api.thumbnailUrl(v.id, v.thumb?.analyzedAt)
  return (
    <Card>
      <CardHeader
        title="Current thumbnail"
        subtitle="What viewers see today, measured by the rubric"
        icon={<ImageIcon className="size-4" />}
        actions={
          <>
            <IconButton label={detect ? 'Hide detections' : 'Show detected faces, text and the time stamp zone'} active={detect} onClick={() => setDetect((d) => !d)}>
              <ScanFace className="size-4" />
            </IconButton>
            <IconButton label="Download the current thumbnail" onClick={() => downloadFile(src, `${v.id}-current.jpg`)}>
              <Download className="size-4" />
            </IconButton>
          </>
        }
      />
      <CardBody className="space-y-5">
        <div className="grid gap-5 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
          <div className="space-y-3">
            <ThumbnailStage src={src} fallback={v.thumbnailUrl} metrics={v.thumb} showDetections={detect} durationSec={v.durationSec} />
            {detect && <DetectionLegend />}
            <div className="flex flex-wrap items-end justify-between gap-3">
              <PhoneSizePreview src={src} />
              <div className="text-right">
                <div className="mb-1 text-[11px] text-fg-3">Dominant colors</div>
                <Swatches colors={v.thumb?.dominantColors} />
              </div>
            </div>
          </div>
          <div className="min-w-0 space-y-4">
            <div className="flex items-center gap-4">
              <ScoreRing value={ts?.available ? ts.score : 0} size={104} stroke={9} />
              <div className="min-w-0">
                <div className="text-[12px] font-medium text-fg-3">Thumbnail score</div>
                <div className="mt-1 flex items-center gap-2">
                  <BandBadge value={ts?.available ? ts.score : 0} className="text-[13.5px]" />
                  {ts?.grade && ts.available && <span className="rounded bg-surface-3 px-1.5 text-[11px] font-semibold text-fg-2">{ts.grade}</span>}
                </div>
                <p className="mt-1.5 text-[12.5px] text-fg-3">
                  {ts?.available ? ts.summary || `${failing} failing · ${warnings} warnings` : 'Not analyzed yet - refresh the video in the optimizer.'}
                </p>
              </div>
            </div>
            <MetricGrid metrics={v.thumb} />
          </div>
        </div>
        {checks.length > 0 && (
          <div className="rounded-xl border border-line">
            <div className="flex items-center justify-between gap-3 border-b border-line px-4 py-2.5">
              <div className="text-[13px] font-semibold text-fg">
                Rubric checks
                <span className="ml-2 text-[12px] font-normal text-fg-3">
                  {failing > 0 && <span className="text-critical-text">{failing} failing</span>}
                  {failing > 0 && warnings > 0 && ' · '}
                  {warnings > 0 && `${warnings} warnings`}
                  {!failing && !warnings && 'all passing'}
                </span>
              </div>
              <div className="flex items-center gap-4">
                <Switch checked={showFixes} onChange={setShowFixes} label={<span className="text-[12.5px] font-normal text-fg-3">Fixes</span>} />
                <Switch checked={showPassed} onChange={setShowPassed} label={<span className="text-[12.5px] font-normal text-fg-3">Passed</span>} />
              </div>
            </div>
            <div className="px-4">
              <CheckList checks={checks} hidePassed={!showPassed} compact={!showFixes} />
            </div>
          </div>
        )}
      </CardBody>
    </Card>
  )
}
