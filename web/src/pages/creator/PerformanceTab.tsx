// Real performance from the channel owner's YouTube Analytics: impressions,
// click-through rate, views, watch time, and the measured result of every
// applied change. The numbers are YouTube's; the scores next to them are ViewForge's.
import { useMemo, useState, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import {
  CheckCircle2,
  ChevronDown,
  Clock3,
  Eye,
  Flame,
  FileText,
  Gauge,
  Globe,
  Hourglass,
  LineChart as LineChartIcon,
  MinusCircle,
  Download,
  Megaphone,
  MousePointerClick,
  PlugZap,
  RefreshCw,
  Smartphone,
  ScanEye,
  Timer,
  Trophy,
  UserPlus,
  XCircle,
} from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn, compact, date, duration, num, pct, truncate } from '@/lib/format'
import { trackJob } from '@/lib/live'
import type { PerfChangeResult, PerfComparison, PerfSummary, PerfVideo } from '@/lib/types'
import { Badge, Button, Card, CardBody, CardHeader, EmptyState, Menu, Segmented, Skeleton } from '@/components/ui'
import { ScorePill } from '@/components/score'
import { ScatterPlot, TrendChart } from '@/components/charts'
import { MetricTile } from '@/components/creator/shared'
import { LinkDialog } from '@/components/creator/LinkDialog'
import { StudioStatsDialog } from '@/components/creator/StudioStatsDialog'
import type { TabProps } from './common'

const WINDOWS = ['7', '28', '90'] as const

/** Relative change in percent (null when there is no base). */
function rel(cur: number, prev: number): number | null {
  if (!prev || !Number.isFinite(prev)) return null
  return (cur / prev - 1) * 100
}

function Change({ value, invert }: { value: number | null; invert?: boolean }) {
  if (value === null) return <span className="text-fg-3">no earlier data</span>
  if (value > 1000) return <span className="text-fg-3">almost none before</span>
  if (Math.abs(value) < 0.5) return <span className="text-fg-3">±0% vs before</span>
  const good = invert ? value < 0 : value > 0
  return (
    <span className={cn('font-semibold tabular', good ? 'text-good-text' : 'text-critical-text')}>
      {value > 0 ? '+' : '−'}
      {Math.abs(value).toFixed(0)}% vs before
    </span>
  )
}

const VERDICT: Record<PerfComparison['verdict'], { label: string; tone: 'good' | 'critical' | 'neutral' | 'info'; icon: ReactNode }> = {
  improved: { label: 'Improved', tone: 'good', icon: <CheckCircle2 className="size-3.5" /> },
  worse: { label: 'Worse', tone: 'critical', icon: <XCircle className="size-3.5" /> },
  no_change: { label: 'No clear change', tone: 'neutral', icon: <MinusCircle className="size-3.5" /> },
  too_small: { label: 'Too little data', tone: 'neutral', icon: <Hourglass className="size-3.5" /> },
  waiting: { label: 'Measuring', tone: 'info', icon: <Clock3 className="size-3.5" /> },
}

function VerdictBadge({ c }: { c: PerfComparison }) {
  const v = VERDICT[c.verdict] ?? VERDICT.no_change
  return (
    <Badge tone={v.tone} className="gap-1">
      {v.icon}
      {v.label}
    </Badge>
  )
}

function ComparisonCell({ c }: { c: PerfComparison }) {
  const metric = c.metric === 'ctr' ? 'Click-through rate' : 'Views per day'
  const before = c.metric === 'ctr' ? pct(c.before.ctr, 1) : compact(c.before.viewsPerDay)
  const after = c.metric === 'ctr' ? pct(c.after.ctr, 1) : compact(c.after.viewsPerDay)
  return (
    <div className="space-y-1">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-[12px] font-medium text-fg-3">{c.window} days</span>
        <VerdictBadge c={c} />
      </div>
      <div className="text-[12.5px] text-fg-2 tabular">
        {metric}: {before} → {after}
        {c.before[c.metric === 'ctr' ? 'ctr' : 'viewsPerDay'] > 0 && (
          <span className={cn('ml-1.5 font-semibold', c.change >= 0.005 ? 'text-good-text' : c.change <= -0.005 ? 'text-critical-text' : 'text-fg-3')}>
            ({Math.abs(c.change) < 0.005 ? '±0' : `${c.change > 0 ? '+' : '−'}${Math.abs(c.change * 100).toFixed(0)}`}%)
          </span>
        )}
      </div>
      <div className="text-[11.5px] text-fg-3">
        {c.verdict === 'waiting' ? `${c.afterDays} of ${c.window} days after the change so far` : c.note || ''}
      </div>
    </div>
  )
}

const FIELD_LABEL: Record<string, string> = { title: 'Title', description: 'Description', tags: 'Tags', thumbnail: 'Thumbnail' }

function ChangesCard({ changes, videos }: { changes: PerfChangeResult[]; videos: Map<string, PerfVideo> }) {
  const nav = useNavigate()
  return (
    <Card>
      <CardHeader
        title="Results of applied changes"
        subtitle="Each change compared with the same number of days before it (the change day is not counted). Verdicts need a 95% significant difference."
        icon={<ScanEye className="size-4" />}
      />
      <CardBody className="p-0">
        {changes.length === 0 ? (
          <EmptyState
            className="py-8"
            icon={<ScanEye />}
            title="No changes to measure yet"
            description="When you apply or publish a new title, thumbnail, description or tags, ViewForge measures the result here after 7 and 28 days."
          />
        ) : (
          <ul className="divide-y divide-[var(--line)]">
            {changes.map((r) => {
              const v = videos.get(r.change.videoId)
              return (
                <li key={r.change.id} className="grid gap-4 px-5 py-4 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)_minmax(0,1fr)]">
                  <button className="min-w-0 text-left" onClick={() => nav(`/videos/${r.change.videoId}`)}>
                    <div className="flex flex-wrap items-center gap-2 text-[12px] text-fg-3">
                      <Badge tone="accent">{FIELD_LABEL[r.change.field] ?? r.change.field}</Badge>
                      <span>{date(r.change.at)}</span>
                      <span>{r.change.published ? 'published to YouTube' : 'recorded'}</span>
                    </div>
                    <div className="mt-1 truncate text-[13.5px] font-medium text-fg hover:underline">{v?.title || r.change.videoId}</div>
                    {r.change.field !== 'thumbnail' && r.newValue && (
                      <div className="mt-0.5 truncate text-[12px] text-fg-3" title={r.newValue}>
                        New: {truncate(r.newValue, 110)}
                      </div>
                    )}
                  </button>
                  <ComparisonCell c={r.week} />
                  <ComparisonCell c={r.month} />
                </li>
              )
            })}
          </ul>
        )}
      </CardBody>
    </Card>
  )
}

/** The long videos with the highest real CTR: what works on this channel. */
function BestThumbnails({ videos, days }: { videos: PerfVideo[]; days: string }) {
  const nav = useNavigate()
  const best = videos
    .filter((v) => !v.isShort && v.period.hasReach && v.period.impressions >= 100)
    .sort((a, b) => b.period.ctr - a.period.ctr)
    .slice(0, 6)
  if (best.length < 2) return null
  return (
    <Card>
      <CardHeader
        title="Best thumbnails by CTR"
        subtitle={`The highest real click-through rate in the last ${days} days, with at least 100 impressions. Use what works in them for the next thumbnails.`}
        icon={<Trophy className="size-4" />}
      />
      <CardBody>
        <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
          {best.map((v) => (
            <button key={v.videoId} className="min-w-0 text-left" onClick={() => nav(`/videos/${v.videoId}`)}>
              <img src={v.thumbnail} alt="" className="aspect-video w-full rounded-lg object-cover" referrerPolicy="no-referrer" />
              <div className="mt-1.5 text-[15px] font-semibold text-good-text tabular">{pct(v.period.ctr, 1)}</div>
              <div className="text-[11.5px] text-fg-3 tabular">{num(v.period.impressions)} impressions</div>
              <div className="truncate text-[12px] text-fg-2" title={v.title}>
                {v.title}
              </div>
            </button>
          ))}
        </div>
      </CardBody>
    </Card>
  )
}

function NotConnected({ connected, channel }: { connected: boolean; channel: string }) {
  return (
    <Card className="relative overflow-hidden">
      <div className="pointer-events-none absolute -top-24 -right-24 size-64 rounded-full opacity-20 blur-3xl brand-bg" />
      <CardBody className="relative max-w-3xl space-y-4 py-8">
        <span className="flex size-11 items-center justify-center rounded-2xl border border-line bg-surface-2 text-fg-2">
          <PlugZap className="size-5" />
        </span>
        <h3 className="text-[17px] font-semibold text-fg">
          {connected ? `Connect ${channel} again to read its real data` : 'Connect this channel to see its real YouTube data'}
        </h3>
        <p className="text-[13.5px] text-fg-2">
          {connected
            ? 'This channel was connected before ViewForge asked for the analytics permission. Sign in again once; publishing keeps working.'
            : 'The channel owner signs in with Google one time. ViewForge then reads impressions, click-through rate, views, watch time and retention for every video, and measures the result of every change you apply.'}
        </p>
        <ul className="space-y-1 text-[12.5px] text-fg-3">
          <li>• Only the owner of the channel can connect it (YouTube rule).</li>
          <li>• Impressions and click-through rate appear about 2 days after the first connection, with the 30 days before.</li>
          <li>• ViewForge keeps each channel's data apart and never mixes clients.</li>
        </ul>
        <Link to="/settings?tab=publishing">
          <Button variant="brand" icon={<PlugZap className="size-4" />}>
            {connected ? 'Reconnect in Settings → Publishing' : 'Connect in Settings → Publishing'}
          </Button>
        </Link>
      </CardBody>
    </Card>
  )
}

/** The months of the results report: the newest with data first. */
function reportMonths(lastDay: string): { value: string; label: string }[] {
  const last = new Date(`${lastDay}T00:00:00Z`)
  const monthEnds = new Date(Date.UTC(last.getUTCFullYear(), last.getUTCMonth() + 1, 0)).getUTCDate() === last.getUTCDate()
  return [0, 1, 2].map((back) => {
    const d = new Date(Date.UTC(last.getUTCFullYear(), last.getUTCMonth() - back, 1))
    return {
      value: `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, '0')}`,
      label: d.toLocaleDateString(undefined, { month: 'long', year: 'numeric', timeZone: 'UTC' }) + (back === 0 && !monthEnds ? ' (so far)' : ''),
    }
  })
}

export function PerformanceTab({ creator: c }: TabProps) {
  const [days, setDays] = useState<(typeof WINDOWS)[number]>('28')
  const [linkOpen, setLinkOpen] = useState(false)
  const [statsOpen, setStatsOpen] = useState(false)
  const [kind, setKind] = useState<'shorts' | 'videos' | null>(null)
  const qc = useQueryClient()
  const nav = useNavigate()
  const q = useQuery({ queryKey: ['creator-performance', c.id, days], queryFn: () => api.creatorPerformance(c.id, Number(days)), staleTime: 60_000 })
  const sync = useMutation({
    mutationFn: () => api.syncPerformance(c.channelId),
    onSuccess: (r) => {
      for (const j of r.jobs) trackJob(j, { success: 'YouTube Analytics synced', onDone: () => qc.invalidateQueries({ queryKey: ['creator-performance', c.id] }) })
    },
    onError: (e: Error) => toast.error('Could not sync', { description: e.message }),
  })

  const videos = useMemo(() => new Map((q.data?.videos ?? []).map((v) => [v.videoId, v])), [q.data?.videos])
  const series = q.data?.series ?? []
  const reach = series.some((p) => p.hasReach)
  const scatter = useMemo(
    () =>
      (q.data?.videos ?? [])
        .filter((v) => v.period.hasReach && v.period.impressions >= 100 && v.thumbScore > 0)
        .map((v) => ({ x: v.thumbScore, y: v.period.ctr, id: v.videoId, label: v.title, sub: `${num(v.period.impressions)} impressions` })),
    [q.data?.videos],
  )

  if (q.isLoading) return <Skeleton className="h-[520px]" />
  const d = q.data
  if (!d) return null
  if (!d.account.connected || !d.account.analytics) return <NotConnected connected={d.account.connected} channel={c.title} />

  const cur: PerfSummary | undefined = d.current
  const prev = d.previous
  // Impressions and CTR say little about Shorts: viewers get them in the feed.
  // A channel that lives from Shorts shows the Shorts numbers in the same places.
  const all = d.videos ?? []
  const shorts = all.filter((v) => v.isShort)
  const viewsOf = (l: PerfVideo[]) => l.reduce((n, v) => n + v.period.views, 0)
  const shortsChannel = viewsOf(shorts) * 2 > viewsOf(all)
  const mixed = shorts.length > 0 && shorts.length < all.length
  const showShorts = mixed ? (kind ?? (shortsChannel ? 'shorts' : 'videos')) === 'shorts' : shorts.length > 0
  const rows = showShorts ? shorts : all.filter((v) => !v.isShort)
  const header = (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div className="text-[12.5px] text-fg-3">
        Data from YouTube Analytics{d.lastDay ? ` through ${date(d.lastDay)}` : ''}
        {d.account.syncedAt ? ` · synced ${ago(d.account.syncedAt)}` : ''}. ViewForge scores are ViewForge's own, not YouTube metrics.
        {d.account.syncError && <span className="ml-1 text-critical-text">Last sync: {d.account.syncError}</span>}
      </div>
      <div className="flex items-center gap-2">
        {mixed && (
          <Segmented
            size="sm"
            value={showShorts ? 'shorts' : 'videos'}
            onChange={setKind}
            options={[
              { value: 'shorts', label: 'Shorts' },
              { value: 'videos', label: 'Videos' },
            ]}
          />
        )}
        <Segmented size="sm" value={days} onChange={setDays} options={WINDOWS.map((w) => ({ value: w, label: `${w} days` }))} />
        {d.lastDay && (
          <Menu
            trigger={
              <Button size="sm" variant="secondary" icon={<FileText className="size-3.5" />} iconRight={<ChevronDown className="size-3.5" />}>
                Reports
              </Button>
            }
            items={[
              { label: 'Private link for the creator', icon: <Globe />, onSelect: () => setLinkOpen(true) },
              { separator: true, label: '' },
              { label: 'Creator app (phone + PC)', icon: <Smartphone />, href: api.creatorAppUrl(c.id) },
              { label: 'Download the creator app to send', icon: <Download />, href: api.creatorAppUrl(c.id, true) },
              { separator: true, label: '' },
              ...reportMonths(d.lastDay).map((m) => ({ label: `Results report · ${m.label}`, icon: <FileText />, href: api.resultsReportUrl(c.id, m.value) })),
              { separator: true, label: '' },
              { label: 'Media kit for sponsors (Greek)', icon: <Megaphone />, href: api.mediaKitUrl(c.id, 'el') },
              { label: 'Media kit for sponsors (English)', icon: <Megaphone />, href: api.mediaKitUrl(c.id, 'en') },
            ]}
          />
        )}
        <Button size="sm" variant="secondary" icon={<RefreshCw className="size-3.5" />} loading={sync.isPending} onClick={() => sync.mutate()}>
          Sync now
        </Button>
      </div>
      <LinkDialog creator={c} open={linkOpen} onOpenChange={setLinkOpen} />
    </div>
  )

  if (!d.lastDay || !cur) {
    return (
      <div className="space-y-4">
        {header}
        <Card>
          <EmptyState
            className="py-12"
            icon={<LineChartIcon />}
            title="No analytics data yet"
            description="The first sync reads the last 120 days. YouTube needs 2–3 days to report new days, and about 2 days after the first connection for impressions."
            action={
              <Button variant="brand" icon={<RefreshCw className="size-4" />} loading={sync.isPending} onClick={() => sync.mutate()}>
                Sync now
              </Button>
            }
          />
        </Card>
      </div>
    )
  }

  const net = cur.subscribersGained - cur.subscribersLost
  const prevNet = prev ? prev.subscribersGained - prev.subscribersLost : 0
  const avgView = (s: PerfSummary) => (s.avgViewPercentage ? `${duration(Math.round(s.avgViewDuration))} · ${s.avgViewPercentage.toFixed(0)}%` : '–')
  const share = (s: PerfSummary) => (s.views > 0 && s.engagedViews > 0 ? s.engagedViews / s.views : 0)
  const fmtDay = (v: string) => date(v, { day: 'numeric', month: 'short' })
  const viewsCard = (
        <Card className={cn('col-span-12', showShorts ? 'lg:col-span-5' : 'xl:col-span-4')}>
          <CardHeader title="Views per day" subtitle="All videos of the channel, last 90 days" icon={<Eye className="size-4" />} />
          <CardBody>
            <TrendChart
              data={series}
              xKey="day"
              series={[{ key: 'views', label: 'Views', color: 'var(--s1)' }]}
              showLegend={false}
              area
              yDomain={[0, 'auto']}
              formatX={fmtDay}
              formatY={(v) => num(v)}
              formatTick={(v) => compact(v)}
              height={showShorts ? 300 : 200}
            />
          </CardBody>
        </Card>
  )

  return (
    <div className="space-y-4">
      {header}

      <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
        {showShorts ? (
          <>
            <MetricTile
              label="Stayed to watch"
              icon={<Flame />}
              value={d.stayed ? `${d.stayed.stayed.toFixed(0)}%` : '–'}
              sub={
                <button className="font-medium text-accent hover:underline" title={d.stayed ? `All Shorts since the start, from YouTube Studio, ${ago(d.stayed.at)}` : 'YouTube shows this number only in YouTube Studio'} onClick={() => setStatsOpen(true)}>
                  {d.stayed ? 'All time · Update' : 'Add from Studio'}
                </button>
              }
            />
            <MetricTile
              label="Engaged views"
              icon={<MousePointerClick />}
              value={compact(cur.engagedViews)}
              sub={share(cur) ? `${pct(share(cur), 0)} of all views` : <Change value={rel(cur.engagedViews, prev?.engagedViews ?? 0)} />}
            />
          </>
        ) : (
          <>
        <MetricTile
          label="Impressions"
          icon={<ScanEye />}
          value={cur.hasReach ? compact(cur.impressions) : '–'}
          sub={cur.hasReach ? <Change value={rel(cur.impressions, prev?.impressions ?? 0)} /> : 'Arrives ~2 days after connecting'}
        />
        <MetricTile
          label="Click-through rate"
          icon={<MousePointerClick />}
          value={cur.hasReach ? pct(cur.ctr, 1) : '–'}
          sub={cur.hasReach ? <Change value={prev?.hasReach ? rel(cur.ctr, prev.ctr) : null} /> : 'Impressions that became views'}
        />
          </>
        )}
        <MetricTile label="Views" icon={<Eye />} value={compact(cur.views)} sub={<Change value={rel(cur.views, prev?.views ?? 0)} />} />
        <MetricTile
          label="Average view"
          icon={<Gauge />}
          value={avgView(cur)}
          sub={<Change value={rel(cur.avgViewPercentage, prev?.avgViewPercentage ?? 0)} />}
        />
        <MetricTile label="Watch hours" icon={<Timer />} value={compact(cur.watchHours)} sub={<Change value={rel(cur.watchHours, prev?.watchHours ?? 0)} />} />
        <MetricTile
          label="Net subscribers"
          icon={<UserPlus />}
          value={`${net >= 0 ? '+' : '−'}${num(Math.abs(net))}`}
          sub={<Change value={prevNet > 0 ? rel(net, prevNet) : null} />}
        />
      </div>

      {!showShorts && (
      <div className="grid grid-cols-12 gap-4">
        {viewsCard}
        <Card className="col-span-12 md:col-span-6 xl:col-span-4">
          <CardHeader title="Impressions per day" subtitle="Thumbnail shown on YouTube" icon={<ScanEye className="size-4" />} />
          <CardBody>
            {reach ? (
              <TrendChart
                data={series.filter((p) => p.hasReach)}
                xKey="day"
                series={[{ key: 'impressions', label: 'Impressions', color: 'var(--s3)' }]}
                showLegend={false}
                area
                yDomain={[0, 'auto']}
                formatX={fmtDay}
                formatY={(v) => num(v)}
                formatTick={(v) => compact(v)}
                height={200}
              />
            ) : (
              <p className="py-16 text-center text-[12.5px] text-fg-3">YouTube sends impressions about 2 days after the first connection.</p>
            )}
          </CardBody>
        </Card>
        <Card className="col-span-12 md:col-span-6 xl:col-span-4">
          <CardHeader title="Click-through rate per day" subtitle="Impressions that became views" icon={<MousePointerClick className="size-4" />} />
          <CardBody>
            {reach ? (
              <TrendChart
                data={series.filter((p) => p.hasReach && p.impressions > 0).map((p) => ({ day: p.day, ctrPct: p.ctr * 100 }))}
                xKey="day"
                series={[{ key: 'ctrPct', label: 'Click-through rate', color: 'var(--s2)' }]}
                showLegend={false}
                yDomain={[0, 'auto']}
                formatX={fmtDay}
                formatY={(v) => `${v.toFixed(1)}%`}
                formatTick={(v) => `${v}%`}
                height={200}
              />
            ) : (
              <p className="py-16 text-center text-[12.5px] text-fg-3">Waiting for the first impressions report.</p>
            )}
          </CardBody>
        </Card>
      </div>
      )}

      <div className="grid grid-cols-12 gap-4">
        {showShorts ? (
          viewsCard
        ) : (
        <Card className="col-span-12 lg:col-span-5">
          <CardHeader
            title="Thumbnail score vs real click-through rate"
            subtitle={`One dot per video with at least 100 impressions in the last ${days} days`}
            icon={<MousePointerClick className="size-4" />}
          />
          <CardBody>
            {scatter.length >= 3 ? (
              <ScatterPlot
                points={scatter}
                xLabel="ViewForge thumbnail score"
                yLabel="Click-through rate"
                formatY={(v) => pct(v, 1)}
                xDomain={[1, 10]}
                onPointClick={(p) => nav(`/videos/${p.id}`)}
              />
            ) : (
              <p className="py-16 text-center text-[12.5px] text-fg-3">Needs at least 3 videos with impressions data.</p>
            )}
          </CardBody>
        </Card>
        )}
        <Card className="col-span-12 lg:col-span-7">
          <CardHeader
            title={`${showShorts ? 'Shorts' : 'Videos'} · last ${days} days`}
            subtitle="Most viewed first. Click one to see where its viewers leave."
            icon={<Eye className="size-4" />}
          />
          <CardBody className="p-0">
            <div className="max-h-[360px] overflow-auto">
              <table className="w-full min-w-[640px] text-[13px]">
                <thead className="sticky top-0 border-b border-line bg-surface-2 text-[12px] text-fg-3">
                  <tr>
                    <th className="px-4 py-2 text-left font-medium">Video</th>
                    <th className="px-2 py-2 text-right font-medium">Views</th>
                    <th className="px-2 py-2 text-right font-medium" title={showShorts ? 'Viewers who did not swipe away (YouTube Studio, all time)' : undefined}>
                      {showShorts ? 'Stayed' : 'Impr.'}
                    </th>
                    <th className="px-2 py-2 text-right font-medium" title={showShorts ? 'Views that went past the start' : undefined}>
                      {showShorts ? 'Engaged' : 'CTR'}
                    </th>
                    <th className="px-2 py-2 text-right font-medium">Avg view</th>
                    <th className="px-4 py-2 text-right font-medium">ViewForge</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--line)]">
                  {rows.slice(0, 100).map((v) => (
                    <tr key={v.videoId} className="cursor-pointer hover:bg-surface-2/60" onClick={() => nav(`/videos/${v.videoId}`)}>
                      <td className="max-w-[280px] px-4 py-2">
                        <div className="truncate font-medium text-fg" title={v.title}>
                          {v.title}
                        </div>
                        <div className="text-[11.5px] text-fg-3">{date(v.publishedAt)}</div>
                      </td>
                      <td className="px-2 py-2 text-right tabular">{compact(v.period.views)}</td>
                      {showShorts ? (
                        <>
                          <td className="px-2 py-2 text-right font-medium tabular">{v.stayed !== undefined ? `${v.stayed.toFixed(0)}%` : '–'}</td>
                          <td className="px-2 py-2 text-right tabular">{compact(v.period.engagedViews)}</td>
                        </>
                      ) : (
                        <>
                          <td className="px-2 py-2 text-right tabular">{v.period.hasReach ? compact(v.period.impressions) : '–'}</td>
                          <td className="px-2 py-2 text-right tabular">{v.period.hasReach && v.period.impressions > 0 ? pct(v.period.ctr, 1) : '–'}</td>
                        </>
                      )}
                      <td className="px-2 py-2 text-right whitespace-nowrap tabular">{avgView(v.period)}</td>
                      <td className="px-4 py-2 text-right">
                        <ScorePill value={v.overall} size="sm" />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </CardBody>
        </Card>
      </div>

      <StudioStatsDialog creator={c} open={statsOpen} onOpenChange={setStatsOpen} />

      <BestThumbnails videos={d.videos ?? []} days={days} />

      <ChangesCard changes={d.changes ?? []} videos={videos} />
    </div>
  )
}
