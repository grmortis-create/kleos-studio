// Greek Radar run views: the live run panel (progress, animated counters,
// cancel), the finished-run summary, insight charts and the past-runs list.
import { useMemo, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import {
  CircleStop,
  Clock,
  ImageOff,
  Kanban,
  Link2Off,
  Mail,
  RadioTower,
  RotateCcw,
  ScanSearch,
  Search,
  Sparkles,
  Users,
} from 'lucide-react'
import { api, ApiError } from '@/lib/api'
import { ago, BAND_COLOR, BAND_LABEL, bandColor, cn, compact, date, num, score as fmtScore } from '@/lib/format'
import { useJob } from '@/lib/live'
import { ELEMENTS } from '@/lib/meta'
import type { Band, Creator, DiscoveryParams, DiscoveryRun, Job, JobStatus, Niche } from '@/lib/types'
import { Badge, Button, Card, CardBody, CardHeader, EmptyState, Skeleton } from '@/components/ui'
import { HBarChart, ScatterPlot } from '@/components/charts'
import {
  CountUp,
  LEAD_ELEMENTS,
  elScore,
  elapsed,
  emailsOf,
  isGoTimeSet,
  lacksSocialLinks,
  overallOf,
  useNow,
  usesAutoThumbs,
} from './shared'

export function isActive(status?: JobStatus | string) {
  return status === 'queued' || status === 'running'
}

/* ------------------------------------------------------------------ */
/* Params summary                                                      */
/* ------------------------------------------------------------------ */

export function paramChips(p: DiscoveryParams | undefined, nicheMap: Map<string, Niche>): string[] {
  if (!p) return []
  const out: string[] = []
  for (const id of p.niches ?? []) {
    const n = nicheMap.get(id)
    out.push(n ? `${n.emoji} ${n.label}` : id)
  }
  for (const k of p.keywords ?? []) out.push(`“${k}”`)
  if (p.includeTrending) out.push('🔥 Trending GR')
  if (p.minSubs > 0 || p.maxSubs > 0) out.push(`${p.minSubs > 0 ? compact(p.minSubs) : '0'}–${p.maxSubs > 0 ? compact(p.maxSubs) : '∞'} subs`)
  if (p.minGreekRatio > 0) out.push(`≥${Math.round(p.minGreekRatio * 100)}% Greek`)
  if (p.activeWithinDays > 0) out.push(`active ${p.activeWithinDays}d`)
  return out
}

export function paramsSummary(p: DiscoveryParams | undefined, nicheMap: Map<string, Niche>): string {
  if (!p) return 'Scan'
  const parts: string[] = []
  const ids = p.niches ?? []
  if (ids.length > 0 && ids.length <= 2) parts.push(ids.map((id) => { const n = nicheMap.get(id); return n ? `${n.emoji} ${n.label}` : id }).join(', '))
  else if (ids.length) parts.push(`${ids.map((id) => nicheMap.get(id)?.emoji ?? id).join(' ')} (${ids.length} niches)`)
  const kws = p.keywords ?? []
  if (kws.length) parts.push(kws.length <= 2 ? kws.map((k) => `“${k}”`).join(', ') : `${kws.length} keywords`)
  if (p.includeTrending) parts.push('trending')
  return parts.join(' · ') || 'Scan'
}

const STATUS_TONE: Record<string, 'accent' | 'good' | 'critical' | 'neutral' | 'warning'> = {
  queued: 'neutral',
  running: 'accent',
  done: 'good',
  error: 'critical',
  canceled: 'warning',
}
const STATUS_TEXT: Record<string, string> = { queued: 'Queued', running: 'Running', done: 'Done', error: 'Failed', canceled: 'Canceled' }

export function RunStatusBadge({ status }: { status: string }) {
  return (
    <Badge tone={STATUS_TONE[status] ?? 'neutral'} dot={isActive(status) ? 'var(--accent)' : undefined} className={isActive(status) ? '[&>span:first-child]:animate-pulse-soft' : undefined}>
      {STATUS_TEXT[status] ?? status}
    </Badge>
  )
}

/* ------------------------------------------------------------------ */
/* Live run panel                                                      */
/* ------------------------------------------------------------------ */

function parseMessage(msg: string | undefined): { processed?: number; leads?: number } {
  const m = /Audited\s+(\d+)\s+channels?,\s*(\d+)\s+leads?/i.exec(msg ?? '')
  return m ? { processed: Number(m[1]), leads: Number(m[2]) } : {}
}

/**
 * Live job for the run: the shared job store first, a polled fallback after a
 * reload. `lost` is true when the server no longer knows the job (it restarted
 * mid-scan), so a run stuck in "running" can be shown as interrupted.
 */
function useRunJob(run: DiscoveryRun): { job?: Job; lost: boolean } {
  const live = useJob(run.jobId || null)
  const fallback = useQuery({
    queryKey: ['job', run.jobId],
    queryFn: () => api.job(run.jobId),
    enabled: Boolean(run.jobId) && !live && isActive(run.status),
    refetchInterval: (q) => (q.state.status === 'error' ? false : 2500),
    retry: (n, e) => !(e instanceof ApiError && e.status === 404) && n < 2,
  })
  const lost = !live && fallback.error instanceof ApiError && fallback.error.status === 404
  return { job: live ?? fallback.data, lost }
}

export function RunPanel({
  run,
  creators,
  nicheMap,
  onLoadParams,
}: {
  run: DiscoveryRun
  creators: Creator[]
  nicheMap: Map<string, Niche>
  onLoadParams: (p: DiscoveryParams) => void
}) {
  const qc = useQueryClient()
  const { job, lost } = useRunJob(run)
  const status: string = lost && isActive(run.status) ? 'error' : job && !isActive(job.status) && isActive(run.status) ? job.status : run.status
  const running = isActive(status)
  const now = useNow(1000, running)
  const parsed = parseMessage(job?.message)
  const found = Math.max(run.found || 0, parsed.leads ?? 0, creators.length)
  const processed = Math.max(parsed.processed ?? 0, run.audited || 0)
  const progress = running ? Math.max(0.02, job?.progress ?? 0.02) : status === 'done' ? 1 : (job?.progress ?? 0)
  const [canceling, setCanceling] = useState(false)
  const chips = paramChips(run.params, nicheMap)
  const duration = isGoTimeSet(run.finishedAt)
    ? elapsed(run.createdAt, new Date(run.finishedAt as string).getTime())
    : running
      ? elapsed(job?.startedAt || run.createdAt, now)
      : '–'

  const cancel = async () => {
    if (!run.jobId) return
    setCanceling(true)
    try {
      await api.cancelJob(run.jobId)
      toast.success('Scan canceled', { description: `${found} leads were kept.` })
      qc.invalidateQueries({ queryKey: ['discovery-run', run.id] })
      qc.invalidateQueries({ queryKey: ['discovery-runs'] })
    } catch (e) {
      toast.error('Could not cancel the scan', { description: (e as Error).message })
    } finally {
      setCanceling(false)
    }
  }

  return (
    <Card className="relative overflow-hidden">
      {running && <div className="pointer-events-none absolute -top-32 -left-24 size-80 rounded-full opacity-20 blur-3xl brand-bg" />}
      <div className="relative p-5">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-[16px] font-semibold text-fg">
                {running ? 'Scanning YouTube' : 'Scan'} <span className="text-fg-3">#{run.id}</span>
              </h2>
              <RunStatusBadge status={status} />
              <span className="text-[12px] text-fg-3">
                started {ago(run.createdAt)}
                {run.createdBy ? ` by ${run.createdBy}` : ''}
              </span>
            </div>
            {chips.length > 0 && (
              <div className="mt-2 flex flex-wrap gap-1">
                {chips.map((c) => (
                  <span key={c} className="rounded-md bg-surface-3 px-1.5 py-0.5 text-[11.5px] text-fg-2">
                    {c}
                  </span>
                ))}
              </div>
            )}
          </div>
          <div className="flex shrink-0 items-center gap-2">
            {running ? (
              <Button variant="outline" size="sm" icon={<CircleStop className="size-3.5" />} loading={canceling} onClick={cancel} disabled={!run.jobId}>
                Cancel scan
              </Button>
            ) : (
              <>
                <Button variant="ghost" size="sm" icon={<RotateCcw className="size-3.5" />} onClick={() => onLoadParams(run.params)}>
                  Use these settings
                </Button>
                <Link to="/leads">
                  <Button variant="secondary" size="sm" icon={<Kanban className="size-3.5" />}>
                    Open pipeline
                  </Button>
                </Link>
              </>
            )}
          </div>
        </div>

        <div className="mt-5 grid grid-cols-2 gap-3 md:grid-cols-4">
          <Counter icon={<Search />} label="Channels scanned" value={run.scanned || 0} hint={running && !run.scanned ? 'searching…' : 'candidates from search'} />
          <Counter icon={<ScanSearch />} label="Audited" value={processed} hint={`${run.params?.videosPerChannel ?? 8} latest videos each`} />
          <Counter icon={<Users />} label="Leads found" value={found} hint={`target ${run.params?.maxChannels ?? '–'}`} accent />
          <Counter icon={<Clock />} label={running ? 'Elapsed' : 'Duration'} text={duration} hint={isGoTimeSet(run.finishedAt) ? `finished ${ago(run.finishedAt)}` : running ? 'live' : '–'} />
        </div>

        {(running || status === 'canceled' || status === 'error') && (
          <div className="mt-5" aria-live="polite">
            <div className="mb-2 flex items-center justify-between gap-3 text-[13px]">
              <span className={cn('flex min-w-0 items-center gap-2', status === 'error' ? 'text-critical-text' : 'text-fg-2')}>
                {running && <RadioTower className="size-4 shrink-0 animate-pulse-soft text-accent" />}
                <span className="truncate">
                  {status === 'error' ? (lost ? 'This scan was interrupted (the studio restarted). The leads found so far are kept.' : job?.error || 'The scan failed.') : status === 'canceled' ? 'Canceled - the leads found so far are kept.' : job?.message || 'Starting…'}
                </span>
              </span>
              <span className="shrink-0 font-semibold tabular text-fg">{Math.round(progress * 100)}%</span>
            </div>
            <div className="relative h-2.5 overflow-hidden rounded-full bg-surface-3">
              <div
                className={cn('h-full rounded-full transition-[width] duration-700 ease-out', running ? 'brand-bg' : 'bg-fg-3')}
                style={{ width: `${progress * 100}%` }}
              />
              {running && (
                <div className="absolute inset-0 animate-[shimmer_1.6s_linear_infinite] bg-[linear-gradient(90deg,transparent,rgba(255,255,255,0.18),transparent)] bg-[length:400px_100%]" />
              )}
            </div>
            {running && <p className="mt-2 text-[12px] text-fg-3">Leads appear in the table below as soon as each channel is audited. You can leave this page - the scan keeps running.</p>}
          </div>
        )}
      </div>
    </Card>
  )
}

function Counter({ icon, label, value, text, hint, accent }: { icon: ReactNode; label: string; value?: number; text?: string; hint?: string; accent?: boolean }) {
  return (
    <div className={cn('rounded-xl border px-4 py-3', accent ? 'border-[color-mix(in_oklab,var(--accent),transparent_60%)] bg-accent-soft' : 'border-line bg-surface-2')}>
      <div className="flex items-center gap-1.5 text-[12px] font-medium text-fg-3 [&>svg]:size-3.5">
        {icon}
        {label}
      </div>
      <div className="mt-1 text-[28px] leading-none font-semibold tracking-tight text-fg">
        {text !== undefined ? <span className="tabular">{text}</span> : <CountUp value={value ?? 0} format={(v) => num(Math.round(v))} />}
      </div>
      {hint && <div className="mt-1.5 truncate text-[11.5px] text-fg-3">{hint}</div>}
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Insights                                                            */
/* ------------------------------------------------------------------ */

export function RunInsights({ creators, onOpen, loading }: { creators: Creator[]; onOpen: (c: Creator) => void; loading?: boolean }) {
  const stats = useMemo(() => {
    const scored = creators.filter((c) => overallOf(c) > 0)
    const avg = (vals: number[]) => (vals.length ? vals.reduce((a, b) => a + b, 0) / vals.length : 0)
    const elements = LEAD_ELEMENTS.map((el) => {
      const vals = creators.map((c) => elScore(c, el)).filter((v) => v > 0)
      return { label: ELEMENTS[el].label, value: Number(avg(vals).toFixed(1)), color: ELEMENTS[el].color, hint: `Average of ${vals.length}` }
    })
    const subs = creators.map((c) => c.subscribers || 0).filter((v) => v > 0).sort((a, b) => a - b)
    return {
      elements,
      avgOverall: avg(scored.map(overallOf)),
      noLinks: creators.filter(lacksSocialLinks).length,
      autoThumbs: creators.filter(usesAutoThumbs).length,
      withEmail: creators.filter((c) => emailsOf(c).length > 0).length,
      medianSubs: subs.length ? subs[Math.floor(subs.length / 2)] : 0,
      weakest: [...elements].filter((e) => e.value > 0).sort((a, b) => a.value - b.value)[0],
    }
  }, [creators])

  const points = useMemo(
    () =>
      creators
        .filter((c) => (c.subscribers || 0) > 1)
        .map((c) => ({
          id: c.id,
          x: Math.log10(c.subscribers),
          y: Math.round(c.opportunity || 0),
          label: c.title,
          color: overallOf(c) > 0 ? bandColor(overallOf(c)) : 'var(--fg-3)',
          sub: `Overall ${fmtScore(overallOf(c))}`,
        })),
    [creators],
  )

  if (loading) {
    return (
      <div className="grid grid-cols-12 gap-4">
        <Skeleton className="col-span-12 h-[340px] lg:col-span-7" />
        <Skeleton className="col-span-12 h-[340px] lg:col-span-5" />
      </div>
    )
  }
  if (!creators.length) return null
  const n = creators.length
  const share = (k: number) => (n ? `${Math.round((k / n) * 100)}%` : '–')

  return (
    <div className="grid grid-cols-12 gap-4">
      <Card className="col-span-12 lg:col-span-7">
        <CardHeader
          title="Opportunity vs audience"
          subtitle="Top-right = big channel with weak packaging. Click a dot to open the lead."
          icon={<Sparkles className="size-4" />}
        />
        <CardBody>
          <ScatterPlot
            points={points}
            xLabel="Subscribers (log scale)"
            yLabel="Opportunity"
            xDomain={['auto', 'auto']}
            formatX={(v) => compact(Math.round(10 ** v))}
            formatY={(v) => String(Math.round(v))}
            height={270}
            onPointClick={(p) => {
              const c = creators.find((x) => x.id === p.id)
              if (c) onOpen(c)
            }}
          />
          <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-[12px] text-fg-3">
            <span>Dot color = overall score:</span>
            {(['critical', 'serious', 'warning', 'good'] as Band[]).map((b) => (
              <span key={b} className="inline-flex items-center gap-1.5 text-fg-2">
                <span className="size-2.5 rounded-full" style={{ background: BAND_COLOR[b] }} />
                {BAND_LABEL[b]}
              </span>
            ))}
          </div>
        </CardBody>
      </Card>
      <Card className="col-span-12 lg:col-span-5">
        <CardHeader
          title="Where packaging is weakest"
          subtitle={`Average score per element across ${n} leads${stats.avgOverall ? ` · overall ${fmtScore(stats.avgOverall)}` : ''}`}
        />
        <CardBody>
          <HBarChart data={stats.elements} max={10} format={(v) => fmtScore(v)} height={170} />
          <div className="mt-4 grid grid-cols-2 gap-2">
            <Fact icon={<Link2Off />} value={stats.noLinks} label="have no social links" sub={share(stats.noLinks)} />
            <Fact icon={<ImageOff />} value={stats.autoThumbs} label="use auto-generated thumbnails" sub={share(stats.autoThumbs)} />
            <Fact icon={<Mail />} value={stats.withEmail} label="show a contact e-mail" sub={share(stats.withEmail)} />
            <Fact icon={<Users />} text={compact(stats.medianSubs)} label="median subscribers" sub={stats.weakest ? `weakest: ${stats.weakest.label.toLowerCase()}` : undefined} />
          </div>
        </CardBody>
      </Card>
    </div>
  )
}

function Fact({ icon, value, text, label, sub }: { icon: ReactNode; value?: number; text?: string; label: string; sub?: string }) {
  return (
    <div className="flex gap-2.5 rounded-xl border border-line bg-surface-2 px-3 py-2.5">
      <span className="mt-0.5 text-fg-3 [&>svg]:size-4">{icon}</span>
      <div className="min-w-0">
        <div className="text-[17px] leading-tight font-semibold text-fg">
          {text ?? <CountUp value={value ?? 0} format={(v) => num(Math.round(v))} />}
          {sub && <span className="ml-1.5 text-[11.5px] font-medium text-fg-3">{sub}</span>}
        </div>
        <div className="text-[12px] leading-snug text-fg-3">{label}</div>
      </div>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Past runs                                                           */
/* ------------------------------------------------------------------ */

export function RunsList({
  runs,
  loading,
  error,
  onRetry,
  selectedId,
  onSelect,
  nicheMap,
}: {
  runs: DiscoveryRun[]
  loading?: boolean
  error?: unknown
  onRetry?: () => void
  selectedId: number | null
  onSelect: (id: number) => void
  nicheMap: Map<string, Niche>
}) {
  return (
    <Card className="flex h-full flex-col">
      <CardHeader title="Past scans" subtitle={runs.length ? `${runs.length} recent scans` : 'Every scan is kept with its results'} icon={<Clock className="size-4" />} />
      <div className="min-h-0 flex-1 overflow-y-auto px-3 pb-3 xl:max-h-[880px]">
        {loading ? (
          <div className="space-y-2 px-2">
            {Array.from({ length: 5 }).map((_, i) => (
              <Skeleton key={i} className="h-[62px]" />
            ))}
          </div>
        ) : error ? (
          <EmptyState
            title="Could not load past scans"
            description={(error as Error)?.message}
            action={onRetry && <Button size="sm" onClick={onRetry}>Try again</Button>}
          />
        ) : runs.length === 0 ? (
          <EmptyState icon={<RadioTower />} title="No scans yet" description="Pick a few niches and start your first scan. Results are saved here." />
        ) : (
          <ul className="space-y-1">
            {runs.map((r) => {
              const active = r.id === selectedId
              return (
                <li key={r.id}>
                  <button
                    type="button"
                    onClick={() => onSelect(r.id)}
                    aria-current={active ? 'true' : undefined}
                    className={cn(
                      'w-full rounded-xl border px-3 py-2.5 text-left transition-colors',
                      active ? 'border-accent bg-accent-soft' : 'border-transparent hover:bg-surface-2',
                    )}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="min-w-0 truncate text-[13px] font-medium text-fg">{paramsSummary(r.params, nicheMap)}</span>
                      <RunStatusBadge status={r.status} />
                    </div>
                    <div className="mt-1 flex items-center justify-between gap-2 text-[12px] text-fg-3">
                      <span className="truncate">
                        #{r.id} · {date(r.createdAt, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })}
                      </span>
                      <span className="shrink-0 tabular">
                        <span className="font-semibold text-fg-2">{num(r.found)}</span> found / {num(r.scanned)} scanned
                      </span>
                    </div>
                  </button>
                </li>
              )
            })}
          </ul>
        )}
      </div>
    </Card>
  )
}
