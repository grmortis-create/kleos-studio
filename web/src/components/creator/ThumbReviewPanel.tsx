// AI vision review of one thumbnail: checklist 1-5, words read on the image,
// strengths and problems. Also a button to run / re-run the review.
import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { AlertTriangle, CheckCircle2, Eye, RefreshCw, Type } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, bandColor, cn } from '@/lib/format'
import { trackJob, useJob } from '@/lib/live'
import type { ThumbReview, Video } from '@/lib/types'
import { Badge, Button, Progress } from '@/components/ui'
import { ScorePill } from '@/components/score'

function isCurrent(v: Video): boolean {
  const r = v.thumbReview
  if (!r || !v.thumb?.dhash || !r.hash) return false
  let d = 0
  for (let i = 0; i < Math.min(r.hash.length, v.thumb.dhash.length); i++) {
    let x = parseInt(r.hash[i], 16) ^ parseInt(v.thumb.dhash[i], 16)
    while (x) {
      d += x & 1
      x >>= 1
    }
  }
  return d <= 6
}

function Dots({ score }: { score: number }) {
  const color = bandColor(1 + ((score - 1) * 9) / 4)
  return (
    <span className="flex gap-0.5" aria-label={`${score} of 5`}>
      {[1, 2, 3, 4, 5].map((i) => (
        <span key={i} className="h-1.5 w-3 rounded-full" style={{ background: i <= Math.round(score) ? color : 'var(--surface-3)' }} />
      ))}
    </span>
  )
}

export function ReviewDetails({ review }: { review: ThumbReview }) {
  return (
    <div className="space-y-3">
      {review.verdict && <p className="text-[13px] text-fg-2">{review.verdict}</p>}
      <div className="flex flex-wrap gap-2 text-[12px]">
        <Badge tone={review.textReadable ? 'good' : review.textWords ? 'critical' : 'neutral'} icon={<Type />}>
          {review.textWords ? `${review.textWords} word${review.textWords === 1 ? '' : 's'} on the image` : 'No text on the image'}
          {review.textWords ? (review.textReadable ? ' · readable' : ' · hard to read') : ''}
        </Badge>
        {review.emotion && <Badge tone="info">Emotion: {review.emotion}</Badge>}
      </div>
      {review.textRead && (
        <div className="rounded-lg border border-line bg-surface-2 px-3 py-2 text-[13px] text-fg">
          <span className="text-[11px] font-semibold tracking-wide text-fg-3 uppercase">Text the AI read · </span>“{review.textRead}”
        </div>
      )}
      <ul className="space-y-1.5">
        {(review.checklist ?? []).map((it) => (
          <li key={it.key} className="grid grid-cols-[1fr_auto] items-start gap-3">
            <div className="min-w-0">
              <div className="text-[12.5px] font-medium text-fg">{it.label}</div>
              <div className="text-[12px] text-fg-3">{it.note}</div>
            </div>
            <div className="flex items-center gap-2 pt-1">
              <Dots score={it.score} />
              <span className="w-6 text-right text-[12px] font-semibold tabular text-fg">{it.score}/5</span>
            </div>
          </li>
        ))}
      </ul>
      {(review.problems ?? []).length > 0 && (
        <div>
          <div className="mb-1 flex items-center gap-1.5 text-[12.5px] font-semibold text-fg-2">
            <AlertTriangle className="size-3.5 text-[var(--warning)]" /> Fix first
          </div>
          <ol className="list-decimal space-y-1 pl-5 text-[12.5px] text-fg-2">
            {(review.problems ?? []).map((p) => (
              <li key={p}>{p}</li>
            ))}
          </ol>
        </div>
      )}
      {(review.strengths ?? []).length > 0 && (
        <div className="space-y-1">
          {(review.strengths ?? []).map((p) => (
            <div key={p} className="flex items-start gap-1.5 text-[12.5px] text-fg-3">
              <CheckCircle2 className="mt-0.5 size-3.5 shrink-0 text-good-text" />
              {p}
            </div>
          ))}
        </div>
      )}
      <div className="text-[11px] text-fg-3">
        {review.provider}
        {review.model ? ` · ${review.model}` : ''} · {ago(review.at)}
      </div>
    </div>
  )
}

/** Review panel for a video thumbnail (run, progress, result). */
export function ThumbReviewPanel({ video, className }: { video: Video; className?: string }) {
  const [jobId, setJobId] = useState<string | null>(null)
  const job = useJob(jobId)
  const qc = useQueryClient()
  const running = job && (job.status === 'queued' || job.status === 'running')
  const current = isCurrent(video)
  const r = video.thumbReview
  const run = async () => {
    try {
      const j = await api.reviewThumbnail(video.id)
      setJobId(j.id)
      trackJob(j, {
        success: 'AI thumbnail review ready',
        onDone: () => {
          qc.invalidateQueries({ queryKey: ['video', video.id] })
          qc.invalidateQueries({ queryKey: ['creator-videos', video.creatorId] })
          qc.invalidateQueries({ queryKey: ['creator', video.creatorId] })
        },
      })
    } catch (e) {
      toast.error('Could not start the review', { description: (e as Error).message })
    }
  }
  return (
    <div className={cn('rounded-xl border border-line bg-surface p-4', className)}>
      <div className="mb-3 flex items-center gap-2">
        <Eye className="size-4 text-accent" />
        <span className="text-[13.5px] font-semibold text-fg">AI vision review</span>
        {r && current && <ScorePill value={r.score} size="sm" />}
        {r && !current && <Badge tone="warning">Thumbnail changed</Badge>}
        <div className="flex-1" />
        <Button size="xs" variant={r ? 'ghost' : 'subtle'} icon={<RefreshCw className="size-3" />} loading={Boolean(running)} onClick={run}>
          {r ? 'Review again' : 'Review with AI'}
        </Button>
      </div>
      {running && (
        <div className="space-y-1.5">
          <div className="text-[12px] text-fg-3">{job?.message}</div>
          <Progress value={job?.progress ?? 0.1} />
        </div>
      )}
      {!running && r && current && <ReviewDetails review={r} />}
      {!running && (!r || !current) && (
        <p className="text-[12.5px] text-fg-3">
          A vision model checks what metrics cannot: emotion, story, readable words and fit with the title. The result counts for half of the
          thumbnail score (Settings → Scoring).
        </p>
      )}
    </div>
  )
}
