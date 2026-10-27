import { useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { ArrowRight, CalendarClock, Clapperboard, Eye, Flame, Gauge, Heart, History, ListChecks, Play, Radar as RadarIcon, ScatterChart, Tv } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn, compact, date, num, pct, truncate } from '@/lib/format'
import { ALL_ELEMENTS, ELEMENTS } from '@/lib/meta'
import type { Creator, IssueAgg } from '@/lib/types'
import { Badge, Button, Card, CardBody, CardHeader, EmptyState, Skeleton } from '@/components/ui'
import { CheckList, ScorePill } from '@/components/score'
import { DistributionChart, ElementRadar, ScatterPlot, TrendChart, type Series } from '@/components/charts'
import {
  ElementTag,
  IMPACT_TONE,
  IMPACT_WEIGHT,
  JobLine,
  MetricTile,
  creatorScores,
  hasAudit,
  list,
  median,
  useCreatorJobs,
  useReaudit,
  validDate,
} from '@/components/creator/shared'
import { videosForElement, type TabProps } from './common'

/* ------------------------------------------------------------------ */

export function AuditPending({ creator: c }: { creator: Creator }) {
  const jobs = useCreatorJobs(c.id)
  const job = jobs.find((j) => j.type === 'audit') ?? jobs[0]
  const reaudit = useReaudit()
  return (
    <Card className="relative overflow-hidden">
      <div className="grid gap-8 p-8 lg:grid-cols-[minmax(0,1fr)_420px] lg:items-center">
        <div className="max-w-lg">
          <Badge tone={job ? 'accent' : 'neutral'}>{job ? 'Audit running' : 'Waiting for the first audit'}</Badge>
          <h2 className="mt-3 text-[20px] font-semibold tracking-tight text-fg">
            {job ? `Auditing ${c.title}…` : `${c.title} has not been audited yet`}
          </h2>
          <p className="mt-2 text-[13.5px] text-fg-2">
            The audit fetches the newest uploads, measures every thumbnail, checks every social link and rates titles, descriptions, tags and
            the channel page from 1 to 10. Charts, issues and the fix plan appear here as soon as it finishes.
          </p>
          <div className="mt-5">
            {job ? (
              <JobLine job={job} className="max-w-md" />
            ) : (
              <Button variant="brand" icon={<Play className="size-4" />} loading={reaudit.isPending} onClick={() => reaudit.mutate(c)}>
                Start audit
              </Button>
            )}
          </div>
        </div>
        <div aria-hidden className="grid grid-cols-2 gap-3 opacity-70">
          <Skeleton className="col-span-2 h-28" />
          <Skeleton className="h-24" />
          <Skeleton className="h-24" />
          <Skeleton className="col-span-2 h-16" />
        </div>
      </div>
    </Card>
  )
}

/* ------------------------------------------------------------------ */

function IssueRow({ issue, onShow }: { issue: IssueAgg; onShow: () => void }) {
  const share = issue.total ? issue.count / issue.total : 0
  const m = ELEMENTS[issue.element] ?? ELEMENTS.title
  return (
    <div className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-4 rounded-xl border border-line bg-surface-2 px-4 py-3">
      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-2">
          <ElementTag element={issue.element} />
          <Badge tone={IMPACT_TONE[issue.impact] ?? 'neutral'}>{issue.impact} impact</Badge>
        </div>
        <div className="mt-1 text-[13.5px] font-medium text-fg">{issue.label}</div>
        {issue.fix && <div className="mt-0.5 line-clamp-2 text-[12.5px] text-fg-3">{issue.fix}</div>}
      </div>
      <div className="flex w-40 flex-col items-end gap-1.5">
        <div className="text-[12px] text-fg-3">
          <span className="text-[14px] font-semibold text-fg tabular">{issue.count}</span>/{issue.total} videos
        </div>
        <div className="h-1.5 w-full overflow-hidden rounded-full bg-surface-3" role="img" aria-label={`${Math.round(share * 100)}% of videos affected`}>
          <div className="h-full rounded-full" style={{ width: `${Math.max(3, share * 100)}%`, background: m.color }} />
        </div>
        <Button size="xs" variant="ghost" iconRight={<ArrowRight className="size-3" />} onClick={onShow}>
          Show videos
        </Button>
      </div>
    </div>
  )
}

const HISTORY_SERIES: Series[] = [
  { key: 'overall', label: 'Overall', color: 'var(--accent)' },
  ...ALL_ELEMENTS.map((e) => ({ key: e, label: ELEMENTS[e].label, color: ELEMENTS[e].color })),
]

function HistoryCard({ creatorId }: { creatorId: number }) {
  const h = useQuery({ queryKey: ['creator-history', creatorId], queryFn: () => api.creatorHistory(creatorId), staleTime: 60_000 })
  const [hidden, setHidden] = useState<Set<string>>(new Set())
  const data = useMemo(
    () =>
      list(h.data).map((s) => ({
        day: s.at,
        overall: s.overall || null,
        title: s.title || null,
        thumbnail: s.thumbnail || null,
        description: s.description || null,
        tags: s.tags || null,
        links: s.links || null,
        channel: s.channel || null,
      })),
    [h.data],
  )
  const series = HISTORY_SERIES.filter((s) => !hidden.has(s.key))
  const toggle = (k: string) =>
    setHidden((prev) => {
      const n = new Set(prev)
      if (n.has(k)) n.delete(k)
      else if (HISTORY_SERIES.length - n.size > 1) n.add(k)
      return n
    })
  return (
    <Card className="col-span-12 lg:col-span-7">
      <CardHeader title="Score history" subtitle="Overall and per-element scores at each audit · 180 days" icon={<History className="size-4" />} />
      <CardBody>
        {h.isLoading ? (
          <Skeleton className="h-[262px]" />
        ) : data.length === 0 ? (
          <EmptyState title="No history yet" description="A point is added at every audit. The studio re-audits tracked creators automatically." />
        ) : (
          <>
            <div className="mb-3 flex flex-wrap gap-1.5" role="group" aria-label="Series">
              {HISTORY_SERIES.map((s) => {
                const on = !hidden.has(s.key)
                return (
                  <button
                    key={s.key}
                    type="button"
                    aria-pressed={on}
                    onClick={() => toggle(s.key)}
                    className={cn(
                      'inline-flex h-7 items-center gap-1.5 rounded-md border px-2 text-[12px] transition-colors',
                      on ? 'border-line-strong bg-surface-2 text-fg-2' : 'border-line text-fg-3 opacity-60 hover:opacity-100',
                    )}
                  >
                    <span className="h-[2px] w-3.5 rounded-full" style={{ background: on ? s.color : 'var(--fg-3)' }} />
                    {s.label}
                  </button>
                )
              })}
            </div>
            <TrendChart
              data={data}
              xKey="day"
              series={series}
              showLegend={false}
              height={220}
              formatX={(v) => date(String(v), { day: 'numeric', month: 'short' })}
            />
            {data.length < 3 && <p className="mt-2 text-[12px] text-fg-3">The trend becomes meaningful after a few audits.</p>}
          </>
        )}
      </CardBody>
    </Card>
  )
}

/* ------------------------------------------------------------------ */

export function OverviewTab({ creator: c, onTab }: TabProps) {
  const nav = useNavigate()
  const [params] = useSearchParams()
  const channelRef = useRef<HTMLDivElement>(null)
  const [allIssues, setAllIssues] = useState(false)
  const audited = hasAudit(c)
  const dash = useQuery({ queryKey: ['dashboard'], queryFn: api.dashboard, staleTime: 60_000, enabled: audited })
  const videos = useQuery({
    queryKey: ['creator-videos', c.id, 'newest', 'all'],
    queryFn: () => api.creatorVideos(c.id, { sort: 'newest' }),
    enabled: audited,
  })
  const focus = params.get('focus')
  useEffect(() => {
    if (focus === 'channel' && audited) {
      const t = setTimeout(() => channelRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }), 250)
      return () => clearTimeout(t)
    }
  }, [focus, audited])

  const vids = list(videos.data)
  const stats = useMemo(() => {
    const eng = median(vids.filter((v) => v.views > 0).map((v) => v.engagementRate))
    const shorts = vids.filter((v) => v.isShort).length
    const newest = vids.reduce<string | undefined>((a, v) => (validDate(v.publishedAt) && (!a || v.publishedAt > a) ? v.publishedAt : a), undefined)
    return { eng, shorts, newest }
  }, [vids])

  const issues = useMemo(
    () =>
      [...list(c.scores?.topIssues)].sort(
        (a, b) => (IMPACT_WEIGHT[b.impact] ?? 1) * (b.count / (b.total || 1)) - (IMPACT_WEIGHT[a.impact] ?? 1) * (a.count / (a.total || 1)),
      ),
    [c.scores?.topIssues],
  )

  if (!audited) return <AuditPending creator={c} />

  const scores = creatorScores(c)
  const ws = dash.data?.elements
  const radarSeries: Series[] = [
    { key: 'creator', label: truncate(c.title, 28), color: 'var(--accent)' },
    ...(ws ? [{ key: 'workspace', label: 'Workspace average', color: 'var(--fg-3)', dashed: true }] : []),
  ]
  const radarData = ALL_ELEMENTS.map((e) => ({ element: ELEMENTS[e].label, creator: scores[e], workspace: ws?.[e] ?? 0 }))
  const points = vids
    .filter((v) => (v.scores?.overall ?? 0) > 0 && v.views > 0)
    .map((v) => ({
      x: v.scores?.overall ?? 0,
      y: v.views,
      id: v.id,
      label: v.title,
      sub: `${date(v.publishedAt)}${v.performance ? ` · ×${v.performance.toFixed(1)}` : ''}`,
    }))
  const lastUpload = validDate(c.lastUploadAt) ? c.lastUploadAt : stats.newest
  const channel = c.scores?.channelElement
  const shownIssues = allIssues ? issues : issues.slice(0, 5)

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-4 md:grid-cols-3 xl:grid-cols-5">
        <MetricTile label="Median views" icon={<Eye />} value={compact(c.medianViews)} sub="Typical video of the channel" />
        <MetricTile
          label="Engagement"
          icon={<Heart />}
          value={stats.eng ? pct(stats.eng, 1) : '–'}
          sub="Likes + comments per view"
        />
        <MetricTile label="Uploads / week" icon={<Gauge />} value={c.uploadsPerWeek > 0 ? c.uploadsPerWeek.toFixed(1) : '–'} sub="Recent cadence" />
        <MetricTile label="Last upload" icon={<CalendarClock />} value={lastUpload ? ago(lastUpload) : '–'} sub={lastUpload ? date(lastUpload) : 'No uploads found'} />
        <MetricTile
          label="Shorts share"
          icon={<Clapperboard />}
          value={vids.length ? pct(stats.shorts / vids.length) : '–'}
          sub={vids.length ? `${stats.shorts} of ${vids.length} analyzed videos` : 'No videos analyzed'}
        />
      </div>

      <div className="grid grid-cols-12 gap-4">
        <Card className="col-span-12 lg:col-span-5">
          <CardHeader title="Element balance" subtitle={ws ? 'This creator vs the workspace average' : 'Score per element'} icon={<RadarIcon className="size-4" />} />
          <CardBody>
            <ElementRadar data={radarData} series={radarSeries} height={262} />
          </CardBody>
        </Card>
        <HistoryCard creatorId={c.id} />
      </div>

      <div className="grid grid-cols-12 gap-4">
        <Card className="col-span-12 lg:col-span-7">
          <CardHeader
            title="Top issues"
            subtitle="Failing checks across the analyzed videos, ranked by impact and reach"
            icon={<Flame className="size-4" />}
            actions={
              <Button size="sm" variant="ghost" iconRight={<ArrowRight className="size-3.5" />} onClick={() => onTab('plan')}>
                Fix plan
              </Button>
            }
          />
          <CardBody className="space-y-2">
            {issues.length === 0 && (
              <EmptyState className="py-8" title="No recurring issues" description="Every rubric check passes on most videos. Keep it that way with the fix plan." />
            )}
            {shownIssues.map((is) => (
              <IssueRow
                key={`${is.element}-${is.checkId}`}
                issue={is}
                onShow={() => {
                  const t = videosForElement(is.element)
                  if (is.element === 'channel') channelRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' })
                  else onTab(t.tab, t.extra)
                }}
              />
            ))}
            {issues.length > 5 && (
              <Button size="sm" variant="ghost" className="w-full" onClick={() => setAllIssues((v) => !v)}>
                {allIssues ? 'Show fewer' : `Show all ${issues.length} issues`}
              </Button>
            )}
          </CardBody>
        </Card>
        <Card className="col-span-12 lg:col-span-5">
          <CardHeader
            title="Score vs views"
            subtitle={`Each dot is a video · views on a log scale · line = median ${compact(c.medianViews)}`}
            icon={<ScatterChart className="size-4" />}
          />
          <CardBody>
            {videos.isLoading ? (
              <Skeleton className="h-[280px]" />
            ) : points.length < 2 ? (
              <EmptyState className="py-10" title="Not enough videos" description="Needs at least two scored videos with views." />
            ) : (
              <>
                <ScatterPlot
                  points={points}
                  xLabel="Overall score"
                  yLabel="Views"
                  logY
                  height={280}
                  refY={c.medianViews > 0 ? c.medianViews : undefined}
                  onPointClick={(p) => nav(`/videos/${p.id}`)}
                />
                <p className="mt-1 text-[12px] text-fg-3">Click a dot to open the video in the optimizer.</p>
              </>
            )}
          </CardBody>
        </Card>
      </div>

      <div className="grid grid-cols-12 gap-4">
        <div ref={channelRef} className="col-span-12 scroll-mt-16 lg:col-span-7">
          <Card className={cn('h-full transition-shadow', focus === 'channel' && 'ring-2 ring-accent/40')}>
            <CardHeader
              title="Channel page checks"
              subtitle={channel?.summary || 'About text, links, branding and cadence'}
              icon={<Tv className="size-4" />}
              actions={<ScorePill value={scores.channel} showLabel />}
            />
            <CardBody>
              <CheckList checks={channel?.checks} />
            </CardBody>
          </Card>
        </div>
        <Card className="col-span-12 lg:col-span-5">
          <CardHeader title="Video score distribution" subtitle={`${num(c.scores?.videosAnalyzed ?? 0)} analyzed videos by overall score`} icon={<ListChecks className="size-4" />} />
          <CardBody>
            <DistributionChart buckets={list(c.scores?.distribution)} height={220} />
          </CardBody>
        </Card>
      </div>
    </div>
  )
}
