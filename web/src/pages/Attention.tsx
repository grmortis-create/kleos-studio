// Needs attention: the CTR alerts and A/B test ideas of every connected
// channel in one list, each with the action that the creator's agreement
// allows. The numbers come from the owner's YouTube Analytics, one channel
// at a time.
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { BellRing, Check, ChevronDown, FlaskConical, History, ImageUp, MessageSquareText, TrendingDown, X } from 'lucide-react'
import { api } from '@/lib/api'
import { cn, date } from '@/lib/format'
import type { Alert, AlertChannel } from '@/lib/types'
import { Badge, Button, Card, CopyButton, EmptyState, ErrorState, PageHeader, Segmented, Skeleton, Switch, Tooltip } from '@/components/ui'
import { agreementLabel } from '@/components/creator/AgreementDialog'

const pct = (x: number) => `${(x * 100).toFixed(1)}%`

const KIND: Record<Alert['kind'], { label: string; icon: React.ReactNode; tone: 'critical' | 'warning' | 'info' }> = {
  ctr_drop: { label: 'CTR dropped', icon: <TrendingDown />, tone: 'critical' },
  low_ctr: { label: 'Low CTR', icon: <TrendingDown />, tone: 'warning' },
  ab_test: { label: 'A/B test idea', icon: <FlaskConical />, tone: 'info' },
  revival: { label: 'Old video to revive', icon: <History />, tone: 'info' },
}

type View = 'alerts' | 'old'

export function useAlerts() {
  return useQuery({ queryKey: ['alerts'], queryFn: api.alerts, staleTime: 5 * 60_000, refetchOnWindowFocus: false })
}

export default function Attention() {
  const q = useAlerts()
  const [showClosed, setShowClosed] = useState(false)
  const [view, setView] = useState<View>('alerts')
  const everything = q.data?.alerts ?? []
  const all = everything.filter((a) => (a.kind === 'revival') === (view === 'old'))
  const list = showClosed ? all : all.filter((a) => a.status === 'open')
  const oldCount = everything.filter((a) => a.kind === 'revival' && a.status === 'open').length
  const groups = useMemo(() => {
    const m = new Map<number, { name: string; items: Alert[] }>()
    for (const a of list) {
      const g = m.get(a.creatorId) ?? { name: a.creatorName, items: [] }
      g.items.push(a)
      m.set(a.creatorId, g)
    }
    return [...m.entries()]
  }, [list])

  return (
    <div className="space-y-5">
      <PageHeader
        title="Needs attention"
        subtitle="Thumbnails with a low or falling click-through rate, good videos for an A/B test, and old videos to revive - from the real YouTube data of your connected channels. The action follows the agreement with each creator."
        actions={
          <>
            <Segmented
              size="sm"
              value={view}
              onChange={setView}
              options={[
                { value: 'alerts', label: `Alerts${q.data?.open ? ` (${q.data.open})` : ''}` },
                { value: 'old', label: `Old videos${oldCount ? ` (${oldCount})` : ''}` },
              ]}
            />
            <Switch checked={showClosed} onChange={setShowClosed} label="Show done" />
          </>
        }
      />
      {q.isLoading ? (
        <Skeleton className="h-64" />
      ) : q.error ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : (
        <>
          <ChannelStrip channels={q.data?.channels ?? []} />
          {groups.length === 0 ? (
            <Card>
              <EmptyState
                className="py-12"
                icon={<BellRing />}
                title={all.length ? 'Nothing open' : 'All good for now'}
                description={
                  view === 'old'
                    ? "ViewForge looks for videos that are at least 60 days old, with at least 500 impressions in 28 days and a CTR at most 85% of the channel's usual CTR. YouTube already shows these videos, so a new title and thumbnail have the most to win. A video with a new title or thumbnail in the last 28 days is skipped, because that change is still measured."
                    : "ViewForge checks every day: a thumbnail CTR at most 70% of the channel's usual CTR, a CTR that fell against its previous 4 weeks, or many impressions with a CTR below usual (A/B test idea). It needs at least 300 impressions in 7 days, so small numbers do not give false alarms."
                }
              />
            </Card>
          ) : (
            groups.map(([id, g]) => (
              <section key={id} className="space-y-2.5">
                <div className="flex items-center gap-2">
                  <Link to={`/creators/${id}`} className="text-[14px] font-semibold text-fg hover:underline">
                    {g.name}
                  </Link>
                  <Badge tone="neutral">{agreementLabel(q.data?.channels.find((c) => c.creatorId === id)?.agreement)}</Badge>
                </div>
                {g.items.map((a) => (
                  <AlertCard key={a.id} a={a} />
                ))}
              </section>
            ))
          )}
        </>
      )}
    </div>
  )
}

function ChannelStrip({ channels }: { channels: AlertChannel[] }) {
  if (!channels.length) {
    return (
      <Card className="p-4 text-[13px] text-fg-2">
        No channel is connected yet. Connect channels in{' '}
        <Link to="/settings?tab=publishing" className="font-medium text-accent hover:underline">
          Settings → Publishing
        </Link>{' '}
        or send an invite: ViewForge needs the real YouTube data for these alerts.
      </Card>
    )
  }
  return (
    <div className="flex flex-wrap gap-2">
      {channels.map((c) => (
        <Tooltip
          key={c.creatorId}
          content={
            c.hasReach
              ? `Impressions and CTR until ${date(c.lastDay)}. YouTube sends them about 2 days late.`
              : 'YouTube sends the first impressions and CTR about 2 days after the channel was connected.'
          }
        >
          <span className="inline-flex items-center gap-1.5 rounded-full border border-line bg-surface-2 px-2.5 py-1 text-[12px] text-fg-2">
            <span className={cn('size-2 rounded-full', c.hasReach ? 'bg-[var(--good)]' : 'bg-[var(--warning)]')} />
            {c.channelName || c.creatorName}
            <span className="text-fg-3">· {c.hasReach ? `CTR until ${date(c.lastDay, { day: 'numeric', month: 'short' })}` : 'CTR not ready yet'}</span>
          </span>
        </Tooltip>
      ))}
    </div>
  )
}

function AlertCard({ a }: { a: Alert }) {
  const qc = useQueryClient()
  const [open, setOpen] = useState(a.action === 'tell_creator')
  const k = KIND[a.kind]
  const status = useMutation({
    mutationFn: (s: { status: Alert['status']; days?: number }) => api.alertStatus(a.id, s.status, s.days),
    onSuccess: (_, s) => {
      qc.invalidateQueries({ queryKey: ['alerts'] })
      toast.success(s.status === 'open' ? 'Opened again' : s.status === 'done' ? `Marked as done - ViewForge checks it again in ${s.days ?? 14} days` : 'Hidden for 30 days')
    },
  })
  const closed = a.status !== 'open'
  const revival = a.kind === 'revival'
  const again = revival ? 28 : 14
  return (
    <Card className={cn('p-3.5', closed && 'opacity-60')}>
      <div className="flex flex-wrap gap-3.5">
        <Link to={`/videos/${a.videoId}`} className="shrink-0">
          <img
            src={a.thumbnail || `https://i.ytimg.com/vi/${a.videoId}/mqdefault.jpg`}
            alt=""
            className="aspect-video w-40 rounded-lg object-cover"
            referrerPolicy="no-referrer"
          />
        </Link>
        <div className="min-w-0 flex-1 space-y-1.5">
          <div className="flex flex-wrap items-center gap-1.5">
            <Badge tone={k.tone} icon={k.icon}>
              {k.label} {pct(a.ctr)}
            </Badge>
            {a.severity === 'high' && <Badge tone="critical">Urgent</Badge>}
            {closed && <Badge tone="neutral">{a.status}</Badge>}
          </div>
          <Link to={`/videos/${a.videoId}`} className="block truncate text-[14px] font-medium text-fg hover:underline">
            {a.title}
          </Link>
          <p className="text-[12.5px] text-fg-2">
            CTR <b className="text-fg">{pct(a.ctr)}</b> in the last {revival ? 28 : 7} days ({a.impressions.toLocaleString()} impressions, {date(a.from, { day: 'numeric', month: 'short' })} –{' '}
            {date(a.to, { day: 'numeric', month: 'short' })}) vs <b className="text-fg">{pct(a.reference)}</b> for {a.refLabel}.
            {revival && (
              <>
                {' '}
                The video is {a.ageDays} days old. At the usual CTR it can get about <b className="text-fg">{(a.extraClicks ?? 0).toLocaleString()}</b> more clicks in 28 days (an estimate).
              </>
            )}
          </p>
          <div className="flex flex-wrap items-center gap-1.5 pt-1">
            {a.action === 'fix_thumbnail' && revival && (
              <Link to={`/videos/${a.videoId}`}>
                <Button size="sm" variant="brand" icon={<ImageUp className="size-3.5" />}>
                  New title and thumbnail
                </Button>
              </Link>
            )}
            {a.action === 'fix_thumbnail' && !revival && (
              <>
                <Link to={`/videos/${a.videoId}?el=thumbnail`}>
                  <Button size="sm" variant="brand" icon={<ImageUp className="size-3.5" />}>
                    Improve the thumbnail
                  </Button>
                </Link>
                <Link to={`/creative?videoId=${a.videoId}`}>
                  <Button size="sm" variant="secondary" icon={<FlaskConical className="size-3.5" />}>
                    Prepare an A/B test
                  </Button>
                </Link>
              </>
            )}
            {a.action !== 'fix_thumbnail' && a.message && (
              <Button size="sm" variant={a.action === 'tell_creator' ? 'brand' : 'secondary'} icon={<MessageSquareText className="size-3.5" />} onClick={() => setOpen((v) => !v)}>
                Message for the creator
                <ChevronDown className={cn('size-3.5 transition-transform', open && 'rotate-180')} />
              </Button>
            )}
            {a.action === 'report' && <span className="text-[12px] text-fg-3">The agreement does not include {revival ? 'titles or thumbnails' : 'thumbnails'}: information only.</span>}
            <span className="flex-1" />
            {closed ? (
              <Button size="sm" variant="ghost" onClick={() => status.mutate({ status: 'open' })}>
                Open again
              </Button>
            ) : (
              <>
                <Tooltip content={`Done: ViewForge checks this video again in ${again} days`}>
                  <span>
                    <Button size="sm" variant="secondary" icon={<Check className="size-3.5" />} loading={status.isPending} onClick={() => status.mutate({ status: 'done', days: again })}>
                      Done
                    </Button>
                  </span>
                </Tooltip>
                <Tooltip content="Hide it for 30 days">
                  <span>
                    <Button size="sm" variant="ghost" icon={<X className="size-3.5" />} onClick={() => status.mutate({ status: 'dismissed', days: 30 })}>
                      Dismiss
                    </Button>
                  </span>
                </Tooltip>
              </>
            )}
          </div>
          {open && a.message && a.action !== 'fix_thumbnail' && (
            <div className="mt-2 space-y-2 rounded-xl border border-line bg-surface-2 p-3">
              <p className="text-[12.5px] whitespace-pre-line text-fg-2">{a.message}</p>
              <div className="flex items-center gap-2">
                <CopyButton text={a.message} size="xs" label="Copy message" />
                <span className="text-[11.5px] text-fg-3">Send it with Viber, WhatsApp or e-mail, then click Done.</span>
              </div>
            </div>
          )}
        </div>
      </div>
    </Card>
  )
}
