// Viral-potential rating of a Short (internal/shorts): badge, platform row and
// a details dialog with the fixes, the AI review and the score caps.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Bot, Flame, Sparkles } from 'lucide-react'
import { Link } from 'react-router'
import { api } from '@/lib/api'
import { bandColor, cn, shortsBand } from '@/lib/format'
import { trackJob } from '@/lib/live'
import type { ClipRating, ShortsReport } from '@/lib/types'
import { Badge, Button, Dialog, Skeleton } from '@/components/ui'
import { ScorePill } from '@/components/score'

const PLATFORM_LABEL = { youtube: 'YouTube Shorts', reels: 'Instagram Reels', tiktok: 'TikTok' } as const
const SHORT_LABEL = { youtube: 'YT', reels: 'IG', tiktok: 'TT' } as const
const BAND_LABEL = { viral: 'Viral potential', strong: 'Strong', good: 'Good', average: 'Average', weak: 'Weak', poor: 'Poor' } as const

export function RatingBadge({ rating, className }: { rating: ClipRating; className?: string }) {
  return (
    <span
      className={cn('inline-flex items-center gap-1 rounded-md bg-black/75 px-1.5 py-0.5 text-[11px] font-bold text-white tabular backdrop-blur', className)}
      title={`ViewForge viral score ${rating.score.toFixed(1)} / 10${rating.ai !== undefined ? ' (with AI review)' : ' (measured signals only)'}`}
    >
      <Flame className="size-3" style={{ color: bandColor(rating.score) }} />
      {rating.score.toFixed(1)}
    </span>
  )
}

export function PlatformRow({ rating }: { rating: ClipRating }) {
  return (
    <div className="flex items-center gap-3 text-[11.5px] text-fg-3">
      {(Object.keys(SHORT_LABEL) as (keyof typeof SHORT_LABEL)[]).map((p) => (
        <span key={p} className="inline-flex items-center gap-1" title={PLATFORM_LABEL[p]}>
          <span className="font-semibold text-fg-2">{SHORT_LABEL[p]}</span>
          <span className="font-semibold tabular" style={{ color: bandColor(rating.platforms?.[p] ?? 0) }}>
            {(rating.platforms?.[p] ?? 0).toFixed(1)}
          </span>
        </span>
      ))}
      {rating.ai === undefined ? <span className="ml-auto">no AI review yet</span> : <span className="ml-auto">with AI review</span>}
    </div>
  )
}

export function useClipReview(clipId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api.clipReview(clipId),
    onSuccess: (job) => {
      trackJob(job, {
        success: 'AI review finished',
        onDone: () => {
          qc.invalidateQueries({ queryKey: ['clip-rating', clipId] })
          qc.invalidateQueries({ queryKey: ['clip-jobs'] })
        },
      })
    },
    onError: (e: Error) => toast.error('Could not start the AI review', { description: e.message }),
  })
}

function ReportBody({ report }: { report: ShortsReport }) {
  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center gap-4">
        <ScorePill value={report.overall} size="lg" />
        <div>
          <div className="text-[15px] font-semibold text-fg">{BAND_LABEL[shortsBand(report.overall)]}</div>
          <div className="text-[12.5px] text-fg-3">
            Measured signals {(report.measured * 100).toFixed(0)}%{report.ai !== undefined ? ` · AI review ${(report.ai * 100).toFixed(0)}%` : ' · no AI review yet'}
            {report.disputed && ' · the two disagree: check it yourself'}
          </div>
        </div>
      </div>
      <div className="grid gap-2 sm:grid-cols-3">
        {report.platforms.map((p) => (
          <div key={p.platform} className="rounded-xl border border-line bg-surface-2 p-3">
            <div className="flex items-center justify-between">
              <span className="text-[12.5px] font-medium text-fg-2">{PLATFORM_LABEL[p.platform]}</span>
              <ScorePill value={p.score} size="sm" />
            </div>
            {(p.caps ?? []).length > 0 && (
              <ul className="mt-1.5 space-y-0.5 text-[11.5px] text-fg-3">
                {(p.caps ?? []).slice(0, 3).map((c) => (
                  <li key={c}>· {c}</li>
                ))}
              </ul>
            )}
          </div>
        ))}
      </div>
      <div>
        <div className="mb-2 text-[13px] font-semibold text-fg">What to fix</div>
        {report.fixes.length === 0 ? (
          <p className="text-[12.5px] text-fg-3">Every measured check passes.</p>
        ) : (
          <ul className="space-y-2">
            {report.fixes.map((f) => (
              <li key={f.id} className="rounded-xl border border-line bg-surface-2 px-3 py-2.5">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-[13px] font-medium text-fg">{f.label}</span>
                  <Badge tone={f.status === 'fail' ? 'critical' : 'warning'}>{f.status === 'fail' ? 'fails' : 'partly'}</Badge>
                  <span className="text-[11.5px] text-fg-3">{f.impact} impact</span>
                </div>
                {f.detail && <div className="mt-0.5 text-[12px] text-fg-3">{f.detail}</div>}
                {f.fix && <div className="mt-1 text-[12.5px] text-fg-2">Fix: {f.fix}</div>}
              </li>
            ))}
          </ul>
        )}
      </div>
      {report.review && (
        <div>
          <div className="mb-2 flex items-center gap-2 text-[13px] font-semibold text-fg">
            <Bot className="size-4 text-fg-3" /> AI review
            {report.review.provider && (
              <span className="text-[11.5px] font-normal text-fg-3">
                {report.review.provider}
                {report.review.model ? ` · ${report.review.model}` : ''} · {report.review.frames} frames
              </span>
            )}
          </div>
          {report.review.summary && <p className="mb-2 text-[12.5px] text-fg-2">{report.review.summary}</p>}
          <ul className="grid gap-1.5 sm:grid-cols-2">
            {report.review.answers.map((a) => (
              <li key={a.id} className="flex items-start gap-2 text-[12px]">
                <span
                  className={cn(
                    'mt-0.5 inline-flex size-5 shrink-0 items-center justify-center rounded-md text-[11px] font-bold',
                    a.score >= 2 ? 'bg-[color-mix(in_oklab,var(--good),transparent_80%)] text-good-text' : a.score >= 1 ? 'bg-[color-mix(in_oklab,var(--warning),transparent_80%)]' : 'bg-[color-mix(in_oklab,var(--critical),transparent_80%)] text-critical-text',
                  )}
                >
                  {a.score}
                </span>
                <span className="text-fg-2">
                  <span className="font-mono text-[11px] text-fg-3">{a.id}</span> {a.reason}
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}
      <p className="text-[11.5px] text-fg-3">
        The rules, their sources and the blend are on the <Link to="/methodology#shorts" className="text-accent hover:underline">Methodology</Link> page.
      </p>
    </div>
  )
}

export function RatingDialog({ clipId, open, onOpenChange }: { clipId: string; open: boolean; onOpenChange: (v: boolean) => void }) {
  const q = useQuery({ queryKey: ['clip-rating', clipId], queryFn: () => api.clipRating(clipId), enabled: open, staleTime: 30_000 })
  const review = useClipReview(clipId)
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title="Viral potential"
      description="Measured signals of the clip, blended with an AI review of the transcript and four frames."
      footer={
        <>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Close
          </Button>
          <Button variant="brand" icon={<Sparkles className="size-4" />} loading={review.isPending} onClick={() => review.mutate()}>
            {q.data?.report.review ? 'Run the AI review again' : 'Run the AI review'}
          </Button>
        </>
      }
    >
      {q.isLoading ? <Skeleton className="h-64" /> : q.data ? <ReportBody report={q.data.report} /> : <p className="text-[13px] text-fg-3">{q.error instanceof Error ? q.error.message : 'No rating yet.'}</p>}
    </Dialog>
  )
}
