// Where the viewers of this video leave: the retention curve from the owner's
// YouTube Analytics, the moments that stand out, and an AI review with the
// changes for the next video (only for connected channels).
import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { ExternalLink, Sparkles, TrendingDown, TrendingUp, Users } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn, duration } from '@/lib/format'
import { trackJob } from '@/lib/live'
import type { RetentionFinding, RetentionMoment, RetentionReview } from '@/lib/types'
import { Badge, Button, Card, CardBody, CardHeader, CopyButton, Skeleton } from '@/components/ui'
import { TrendChart } from '@/components/charts'
import { ConfirmDialog } from '@/components/creator/shared'
import { useOptimizer } from './context'

const share = (x: number) => `${(x * 100).toFixed(0)}%`

function TimeLink({ videoId, sec }: { videoId: string; sec: number }) {
  return (
    <a
      href={`https://youtu.be/${videoId}?t=${sec}`}
      target="_blank"
      rel="noreferrer"
      className="inline-flex items-center gap-1 font-semibold text-accent tabular hover:underline"
    >
      {duration(sec)}
      <ExternalLink className="size-3" />
    </a>
  )
}

function MomentRow({ videoId, m, finding }: { videoId: string; m: RetentionMoment; finding?: RetentionFinding }) {
  const drop = m.kind === 'drop'
  return (
    <li className="space-y-1 rounded-lg border border-line bg-surface-2 px-3 py-2.5 text-[12.5px]">
      <div className="flex flex-wrap items-center gap-2">
        <span className={cn('[&>svg]:size-4', drop ? 'text-critical-text' : 'text-good-text')}>{drop ? <TrendingDown /> : <TrendingUp />}</span>
        <TimeLink videoId={videoId} sec={m.fromSec} />
        <span className="text-fg-2 tabular">
          {drop ? 'Viewers leave' : 'Viewers rewatch'}: {share(m.before)} → {share(m.after)}
        </span>
      </div>
      {finding?.what && <p className="text-fg-2">{finding.what}</p>}
      {finding?.why && (
        <p className="text-fg-3">
          <b className="font-medium text-fg-2">Probable reason:</b> {finding.why}
        </p>
      )}
      {finding?.fix && (
        <p className="text-fg">
          <b className="font-medium">Next video:</b> {finding.fix}
        </p>
      )}
    </li>
  )
}

/** The review as a text that the agency can send to the creator. */
function reviewText(title: string, r: RetentionReview): string {
  const parts = [`«${title}»`, r.summary]
  if (r.hookFix) parts.push(`Αρχή του βίντεο: ${r.hookFix}`)
  for (const f of r.findings) if (f.kind === 'drop' && f.fix) parts.push(`${duration(f.fromSec)}: ${f.fix}`)
  if (r.nextVideo.length) parts.push(r.nextVideo.map((n, i) => `${i + 1}. ${n}`).join('\n'))
  return parts.join('\n\n')
}

const HOOK: Record<RetentionReview['hookVerdict'], { label: string; tone: 'good' | 'neutral' | 'critical' }> = {
  good: { label: 'Strong opening', tone: 'good' },
  ok: { label: 'Normal opening', tone: 'neutral' },
  weak: { label: 'Weak opening', tone: 'critical' },
}

export function RetentionPanel() {
  const { video } = useOptimizer()
  const qc = useQueryClient()
  const [ask, setAsk] = useState(false)
  const q = useQuery({ queryKey: ['video-retention', video.id], queryFn: () => api.videoRetention(video.id), staleTime: 10 * 60_000, retry: false })
  const review = useMutation({
    mutationFn: () => api.retentionReview(video.id),
    onSuccess: (job) => {
      setAsk(false)
      trackJob(job, { success: 'The retention review is ready', onDone: () => qc.invalidateQueries({ queryKey: ['video-retention', video.id] }) })
    },
    onError: (e: Error) => toast.error('Could not start the review', { description: e.message }),
  })
  const d = q.data
  const facts = d?.facts
  const data = useMemo(
    () => (d?.points ?? []).map((p) => ({ sec: Math.round(p.at * (facts?.durationSec || video.durationSec)), audience: p.watching * 100 })),
    [d?.points, facts?.durationSec, video.durationSec],
  )
  if (q.isLoading) return <Skeleton className="h-72" />
  if (!d?.account.connected || !d.account.analytics) return null
  const rv = d.review
  const header = (
    <CardHeader
      title="Where viewers leave"
      subtitle="Audience retention from YouTube Analytics, without paid views. 100% means all viewers; rewatches can make it higher."
      icon={<Users className="size-4" />}
    />
  )
  if (d.error) {
    return (
      <Card>
        {header}
        <CardBody>
          <p className="text-[12.5px] text-fg-3">YouTube did not give the retention of this video: {d.error}</p>
        </CardBody>
      </Card>
    )
  }
  if (!data.length || !facts) {
    return (
      <Card>
        {header}
        <CardBody>
          <p className="text-[12.5px] text-fg-3">YouTube has no retention data for this video yet. It needs more views, and new videos come about 2 days late.</p>
        </CardBody>
      </Card>
    )
  }
  const findings = new Map((rv?.findings ?? []).map((f) => [f.id, f]))
  const moments = [...facts.moments].sort((a, b) => a.fromSec - b.fromSec)
  return (
    <Card>
      {header}
      <CardBody className="space-y-4">
        <TrendChart
          data={data}
          xKey="sec"
          series={[{ key: 'audience', label: 'Audience', color: 'var(--s1)' }]}
          showLegend={false}
          area
          yDomain={[0, 'auto']}
          formatX={(v) => duration(Number(v))}
          formatY={(v) => `${v.toFixed(0)}%`}
          formatTick={(v) => `${v}%`}
          height={190}
        />
        <div className="flex flex-wrap items-center gap-x-5 gap-y-1 text-[12.5px] text-fg-2">
          <span>
            At <b className="text-fg tabular">{duration(facts.hookSec)}</b>: <b className="text-fg tabular">{share(facts.atHook)}</b> still watch
            {facts.hookVsPeers > 0 && (
              <span className="text-fg-3"> ({facts.hookVsPeers >= 0.55 ? 'better than' : facts.hookVsPeers <= 0.45 ? 'worse than' : 'like'} similar videos)</span>
            )}
          </span>
          <span>
            Average audience: <b className="text-fg tabular">{share(facts.average)}</b>
          </span>
        </div>
        {d.fewViews && <p className="text-[12px] text-fg-3">This video has few views, so small changes in the curve can be chance.</p>}

        {moments.length > 0 ? (
          <ul className="space-y-2">
            {moments.map((m) => (
              <MomentRow key={m.id} videoId={video.id} m={m} finding={findings.get(m.id)} />
            ))}
          </ul>
        ) : (
          <p className="text-[12.5px] text-fg-3">After the opening, the audience falls evenly. No moment stands out.</p>
        )}

        {rv && (
          <div className="space-y-3 rounded-xl border border-line p-3.5">
            <div className="flex flex-wrap items-center gap-2">
              <Badge tone={HOOK[rv.hookVerdict]?.tone ?? 'neutral'}>{HOOK[rv.hookVerdict]?.label ?? 'Opening'}</Badge>
              <span className="text-[11.5px] text-fg-3">
                {rv.model || rv.provider} · {ago(rv.at)}
                {!rv.hasCaptions && ' · no captions: the AI does not know the words, so the fixes are general'}
              </span>
              <span className="flex-1" />
              <CopyButton text={reviewText(video.title, rv)} size="xs" label="Copy for the creator" />
            </div>
            <p className="text-[13px] text-fg">{rv.summary}</p>
            {(rv.hookWhy || rv.hookFix) && (
              <p className="text-[12.5px] text-fg-2">
                {rv.hookWhy} {rv.hookFix && <b className="font-medium text-fg">{rv.hookFix}</b>}
              </p>
            )}
            {rv.nextVideo.length > 0 && (
              <div>
                <div className="mb-1 text-[12.5px] font-semibold text-fg">For the next video</div>
                <ol className="list-decimal space-y-1 pl-5 text-[12.5px] text-fg-2">
                  {rv.nextVideo.map((n, i) => (
                    <li key={i}>{n}</li>
                  ))}
                </ol>
              </div>
            )}
          </div>
        )}

        <Button size="sm" variant={rv ? 'secondary' : 'brand'} icon={<Sparkles className="size-3.5" />} onClick={() => setAsk(true)}>
          {rv ? 'Review again with AI' : 'Review with AI: what to change in the next video'}
        </Button>
        <ConfirmDialog
          open={ask}
          onOpenChange={setAsk}
          title="Send this to your AI?"
          description="ViewForge sends the title, the retention facts above and the words spoken at those moments to the AI that you selected for this task. It sends no other Analytics data and no tokens. Do this only with the creator's OK."
          confirmLabel="Start the review"
          loading={review.isPending}
          onConfirm={() => review.mutate()}
        />
      </CardBody>
    </Card>
  )
}
