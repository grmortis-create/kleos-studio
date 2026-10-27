import { useMemo, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  Award,
  Bot,
  ChartColumn,
  CircleDollarSign,
  Medal,
  Swords,
  ThumbsUp,
  Timer,
  TrendingUp,
  Trophy,
} from 'lucide-react'
import { api } from '@/lib/api'
import { cn, ms, num, pct, score as fmtScore, usd } from '@/lib/format'
import { TASKS, providerColor } from '@/lib/meta'
import type { AIProvider, ArenaRow, Task } from '@/lib/types'
import { Badge, Button, Card, CardBody, CardHeader, EmptyState, ErrorState, PageHeader, Segmented, Skeleton, Tooltip } from '@/components/ui'
import { Delta, ScorePill, ScoreRing } from '@/components/score'
import { HBarChart, Legend, ScatterPlot, type Series } from '@/components/charts'
import { ProviderIcon, useProviders } from '@/components/domain'
import { HeadToHeadDialog, type ArenaTask } from '@/components/aihub/HeadToHeadDialog'
import { providerLabel } from '@/components/aihub/shared'

type Filter = 'all' | 'titles' | 'description' | 'tags' | 'full' | 'links'
const FILTERS: Filter[] = ['all', 'titles', 'description', 'tags', 'full', 'links']

interface Row extends ArenaRow {
  key: string
  winRate: number
  approvalRate: number
  tasks: string[]
}

/** Merge per-task rows into one row per provider + model (weighted by runs). */
function aggregate(rows: ArenaRow[], filter: Filter): Row[] {
  const enrich = (r: ArenaRow, key: string, tasks: string[]): Row => ({
    ...r,
    key,
    tasks,
    winRate: r.runs ? r.wins / r.runs : 0,
    approvalRate: r.runs ? (r.approved + r.applied) / r.runs : 0,
  })
  if (filter !== 'all') return rows.map((r) => enrich(r, `${r.provider}|${r.model}|${r.task}`, [r.task]))
  const by = new Map<string, { r: ArenaRow; tasks: Set<string> }>()
  for (const r of rows) {
    const k = `${r.provider}|${r.model}`
    const cur = by.get(k)
    if (!cur) {
      by.set(k, { r: { ...r, task: 'all' }, tasks: new Set([r.task]) })
      continue
    }
    const a = cur.r
    const n = a.runs + r.runs
    const w = (x: number, y: number) => (n ? (x * a.runs + y * r.runs) / n : 0)
    cur.r = {
      ...a,
      avgScore: w(a.avgScore, r.avgScore),
      avgLift: w(a.avgLift, r.avgLift),
      avgCost: w(a.avgCost, r.avgCost),
      avgLatencyMs: w(a.avgLatencyMs, r.avgLatencyMs),
      runs: n,
      wins: a.wins + r.wins,
      approved: a.approved + r.approved,
      applied: a.applied + r.applied,
      rejected: a.rejected + r.rejected,
      thumbsUp: a.thumbsUp + r.thumbsUp,
    }
    cur.tasks.add(r.task)
  }
  return [...by.entries()].map(([k, v]) => enrich(v.r, k, [...v.tasks]))
}

const rank = (a: Row, b: Row) => b.avgScore - a.avgScore || b.winRate - a.winRate || b.runs - a.runs

const FREE = 0.00002
const fmtCost = (v: number) => (v <= FREE ? 'Free' : usd(v))

/* ------------------------------------------------------------------ */

function PodiumCard({ row, place, providers, total }: { row: Row; place: 1 | 2 | 3; providers: AIProvider[] | undefined; total: number }) {
  const Icon = place === 1 ? Trophy : place === 2 ? Medal : Award
  return (
    <Card
      className={cn(
        'relative flex flex-col items-center overflow-hidden px-5 text-center',
        place === 1 ? 'pt-7 pb-6' : 'pt-5 pb-5',
        place === 1 && total >= 3 && 'md:order-2',
        place === 2 && total >= 3 && 'md:order-1',
        place === 3 && total >= 3 && 'md:order-3',
      )}
    >
      {place === 1 && <div className="pointer-events-none absolute -top-20 left-1/2 size-56 -translate-x-1/2 rounded-full opacity-25 blur-3xl brand-bg" />}
      <div
        className={cn(
          'relative flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[11.5px] font-semibold',
          place === 1 ? 'brand-bg text-white' : 'bg-surface-3 text-fg-2',
        )}
      >
        <Icon className="size-3.5" />
        {place === 1 ? 'Champion' : place === 2 ? '2nd place' : '3rd place'}
      </div>
      <div className="relative mt-4">
        <ScoreRing value={row.avgScore} size={place === 1 ? 112 : 88} stroke={place === 1 ? 10 : 8} label="avg score" />
      </div>
      <div className="relative mt-4 flex max-w-full items-center gap-2">
        <ProviderIcon provider={row.provider} />
        <span className="truncate text-[14.5px] font-semibold text-fg">{providerLabel(row.provider, providers)}</span>
      </div>
      <div className="relative mt-0.5 max-w-full truncate font-mono text-[12px] text-fg-3" title={row.model}>
        {row.model || 'default model'}
      </div>
      <div className="relative mt-4 grid w-full grid-cols-3 gap-2 border-t border-line pt-3">
        <div>
          <div className="text-[11px] text-fg-3">Lift</div>
          <Delta value={row.avgLift} />
        </div>
        <div>
          <div className="text-[11px] text-fg-3">Win rate</div>
          <div className="text-[13px] font-semibold tabular text-fg">{row.wins ? pct(row.winRate) : '–'}</div>
        </div>
        <div>
          <div className="text-[11px] text-fg-3">Cost</div>
          <div className="text-[13px] font-semibold tabular text-fg">{fmtCost(row.avgCost)}</div>
        </div>
      </div>
      <div className="relative mt-2 text-[11.5px] text-fg-3">{num(row.runs)} answers</div>
    </Card>
  )
}

function Insight({ icon, label, row, value, providers }: { icon: ReactNode; label: string; row?: Row; value: ReactNode; providers: AIProvider[] | undefined }) {
  return (
    <Card className="flex items-center gap-3 p-4">
      <span className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-surface-3 text-fg-2 [&>svg]:size-4">{icon}</span>
      <div className="min-w-0 flex-1">
        <div className="text-[12px] font-medium text-fg-3">{label}</div>
        {row ? (
          <div className="truncate text-[13.5px] font-semibold text-fg">
            {providerLabel(row.provider, providers)} <span className="font-mono text-[12px] font-normal text-fg-3">{row.model}</span>
          </div>
        ) : (
          <div className="text-[13.5px] text-fg-3">Not enough data</div>
        )}
      </div>
      {row && <div className="shrink-0 text-[14px] font-semibold tabular text-fg">{value}</div>}
    </Card>
  )
}

type SortKey = 'avgScore' | 'avgLift' | 'runs' | 'winRate' | 'approvalRate' | 'thumbsUp' | 'avgCost' | 'avgLatencyMs'

function LeaderTable({ rows, providers, showTask }: { rows: Row[]; providers: AIProvider[] | undefined; showTask: boolean }) {
  const [sort, setSort] = useState<{ key: SortKey; dir: 1 | -1 }>({ key: 'avgScore', dir: -1 })
  const sorted = useMemo(() => [...rows].sort((a, b) => (a[sort.key] - b[sort.key]) * sort.dir || rank(a, b)), [rows, sort])
  const place = useMemo(() => new Map([...rows].sort(rank).map((r, i) => [r.key, i + 1])), [rows])
  const head = (key: SortKey, label: string, hint?: string) => (
    <th className="px-3 py-2 text-right font-medium whitespace-nowrap">
      <Tooltip content={hint}>
        <button
          type="button"
          onClick={() => setSort((s) => ({ key, dir: s.key === key ? ((-s.dir) as 1 | -1) : key === 'avgCost' || key === 'avgLatencyMs' ? 1 : -1 }))}
          className={cn('inline-flex items-center gap-1 hover:text-fg', sort.key === key && 'text-fg')}
        >
          {label}
          {sort.key === key ? sort.dir === -1 ? <ArrowDown className="size-3" /> : <ArrowUp className="size-3" /> : <ArrowUpDown className="size-3 opacity-50" />}
        </button>
      </Tooltip>
    </th>
  )
  return (
    <div className="overflow-x-auto px-2 pb-3">
      <table className="w-full min-w-[920px] text-[13px]">
        <thead>
          <tr className="border-b border-line text-[11.5px] text-fg-3">
            <th className="w-10 px-3 py-2 text-left font-medium">#</th>
            <th className="px-3 py-2 text-left font-medium">Model</th>
            {head('runs', 'Answers', 'Suggestions produced and scored')}
            {head('avgScore', 'Avg score', 'Average rubric score of the answers (1-10)')}
            {head('avgLift', 'Avg lift', 'Score after minus score before')}
            {head('winRate', 'Win rate', 'Wins / answers - a win is the best score of its multi-model batch')}
            {head('approvalRate', 'Review', 'Approved + applied vs rejected by your team')}
            {head('thumbsUp', 'Liked', 'Answers rated thumbs-up')}
            {head('avgCost', 'Avg cost', 'Estimated cost per answer')}
            {head('avgLatencyMs', 'Latency', 'Average time per answer')}
          </tr>
        </thead>
        <tbody>
          {sorted.map((r) => {
            const p = place.get(r.key) ?? 0
            return (
              <tr key={r.key} className="border-b border-line last:border-0 hover:bg-surface-2">
                <td className="px-3 py-2.5 text-[12.5px] font-semibold tabular text-fg-3">{p <= 3 ? <span className="text-fg">{p}</span> : p}</td>
                <td className="px-3 py-2.5">
                  <div className="flex min-w-0 items-center gap-2.5">
                    <ProviderIcon provider={r.provider} />
                    <div className="min-w-0">
                      <div className="truncate font-medium text-fg">{providerLabel(r.provider, providers)}</div>
                      <div className="flex items-center gap-1.5 truncate text-[11.5px] text-fg-3">
                        <span className="truncate font-mono">{r.model || 'default'}</span>
                        {showTask && r.tasks.length > 0 && <span>· {r.tasks.map((t) => TASKS[t as Task]?.label ?? t).join(', ')}</span>}
                      </div>
                    </div>
                  </div>
                </td>
                <td className="px-3 py-2.5 text-right tabular text-fg-2">{num(r.runs)}</td>
                <td className="px-3 py-2.5 text-right">
                  <ScorePill value={r.avgScore} size="sm" />
                </td>
                <td className="px-3 py-2.5 text-right">
                  <Delta value={r.avgLift} />
                </td>
                <td className="px-3 py-2.5 text-right tabular">
                  <span className="text-fg">{r.wins ? pct(r.winRate) : '–'}</span>
                  {r.wins > 0 && <span className="ml-1 text-[11.5px] text-fg-3">{num(r.wins)} won</span>}
                </td>
                <td className="px-3 py-2.5 text-right">
                  <Tooltip content={`${r.approved} approved · ${r.applied} applied · ${r.rejected} rejected`}>
                    <span className="inline-flex items-center gap-1.5 text-[12px] tabular">
                      <span className="text-good-text">{r.approved + r.applied}</span>
                      <span className="text-fg-3">/</span>
                      <span className={r.rejected ? 'text-critical-text' : 'text-fg-3'}>{r.rejected}</span>
                    </span>
                  </Tooltip>
                </td>
                <td className="px-3 py-2.5 text-right tabular text-fg-2">
                  {r.thumbsUp ? (
                    <span className="inline-flex items-center gap-1">
                      <ThumbsUp className="size-3.5 text-fg-3" />
                      {r.thumbsUp}
                    </span>
                  ) : (
                    <span className="text-fg-3">–</span>
                  )}
                </td>
                <td className="px-3 py-2.5 text-right tabular text-fg-2">{fmtCost(r.avgCost)}</td>
                <td className="px-3 py-2.5 text-right tabular text-fg-2">{ms(r.avgLatencyMs)}</td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}

function ArenaSkeleton() {
  return (
    <div className="space-y-4">
      <div className="grid gap-4 md:grid-cols-3">
        <Skeleton className="h-[300px]" />
        <Skeleton className="h-[330px]" />
        <Skeleton className="h-[300px]" />
      </div>
      <Skeleton className="h-[320px]" />
    </div>
  )
}

/* ------------------------------------------------------------------ */

export default function Arena() {
  const [filter, setFilter] = useState<Filter>('all')
  const [running, setRunning] = useState(false)
  const providers = useProviders()
  const q = useQuery({ queryKey: ['arena', filter], queryFn: () => api.arena(filter === 'all' ? undefined : filter), staleTime: 15_000 })

  const rows = useMemo(() => aggregate(q.data ?? [], filter).sort(rank), [q.data, filter])
  const pv = providers.data

  const bars = useMemo(() => {
    const top = rows.slice(0, 12)
    const counts = new Map<string, number>()
    for (const r of top) counts.set(r.model, (counts.get(r.model) ?? 0) + 1)
    return top.map((r) => {
      const name = r.model || providerLabel(r.provider, pv)
      const label = counts.get(r.model)! > 1 ? `${name} · ${r.provider.replace(/-cli$/, ' CLI')}` : name
      return {
        label: label.length > 22 ? `${label.slice(0, 21)}…` : label,
        value: Number(r.avgScore.toFixed(2)),
        color: providerColor(r.provider),
        hint: `${providerLabel(r.provider, pv)} · avg score`,
      }
    })
  }, [rows, pv])

  const scatter = useMemo(
    () =>
      rows.map((r) => ({
        id: r.key,
        x: Math.max(r.avgCost, FREE),
        y: r.avgScore,
        label: `${providerLabel(r.provider, pv)} · ${r.model || 'default'}`,
        color: providerColor(r.provider),
        sub: `${num(r.runs)} answers`,
      })),
    [rows, pv],
  )
  const legend: Series[] = useMemo(
    () => Array.from(new Set(rows.map((r) => r.provider))).map((id) => ({ key: id, label: providerLabel(id, pv), color: providerColor(id) })),
    [rows, pv],
  )

  const insights = useMemo(() => {
    const solid = rows.filter((r) => r.runs >= 2)
    const pool = solid.length ? solid : rows
    const best = <K extends keyof Row>(k: K, dir: 1 | -1, filterFn: (r: Row) => boolean = () => true) =>
      pool.filter(filterFn).sort((a, b) => ((a[k] as number) - (b[k] as number)) * dir)[0]
    return {
      lift: best('avgLift', -1),
      fast: best('avgLatencyMs', 1, (r) => r.avgLatencyMs > 0),
      approved: best('approvalRate', -1, (r) => r.approved + r.applied > 0),
    }
  }, [rows])

  const total = rows.reduce((n, r) => n + r.runs, 0)
  const empty = !q.isLoading && !q.error && rows.length === 0

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="AI studio"
        title="Model arena"
        subtitle="Every AI answer is scored by the studio rubric - not by vibes. See which model writes the best Greek titles, descriptions and tags, at what cost and speed."
        actions={
          <>
            <Link to="/ai?tab=routing">
              <Button variant="secondary" icon={<Bot className="size-4" />}>
                Compare set
              </Button>
            </Link>
            <Button variant="brand" icon={<Swords className="size-4" />} onClick={() => setRunning(true)}>
              Run a head-to-head
            </Button>
          </>
        }
      />

      <div className="flex flex-wrap items-center justify-between gap-3">
        <Segmented<Filter>
          value={filter}
          onChange={setFilter}
          className="flex-wrap"
          options={FILTERS.map((f) => ({ value: f, label: f === 'all' ? 'All tasks' : TASKS[f as Task].label }))}
        />
        {!q.isLoading && rows.length > 0 && (
          <span className="text-[12.5px] text-fg-3">
            {num(rows.length)} model{rows.length === 1 ? '' : 's'} · {num(total)} scored answers
          </span>
        )}
      </div>

      {q.isLoading ? (
        <ArenaSkeleton />
      ) : q.error ? (
        <Card>
          <ErrorState error={q.error} onRetry={() => q.refetch()} />
        </Card>
      ) : empty ? (
        <Card>
          <EmptyState
            icon={<Swords />}
            title={filter === 'all' ? 'The arena fills up as you generate' : `No ${TASKS[filter as Task].label.toLowerCase()} answers yet`}
            description="Every suggestion an AI writes is re-scored with the rubric. Generate with two or more models - or run a head-to-head here - and the leaderboard ranks them by real quality, lift, cost and speed."
            action={
              <Button variant="brand" icon={<Swords className="size-4" />} onClick={() => setRunning(true)}>
                Run a head-to-head
              </Button>
            }
          />
        </Card>
      ) : (
        <>
          <div
            className={cn(
              'grid items-end gap-4',
              rows.length >= 3 ? 'md:grid-cols-3' : rows.length === 2 ? 'mx-auto w-full max-w-3xl md:grid-cols-2' : 'mx-auto w-full max-w-md',
            )}
          >
            {rows.slice(0, 3).map((r, i) => (
              <PodiumCard key={r.key} row={r} place={(i + 1) as 1 | 2 | 3} providers={pv} total={Math.min(3, rows.length)} />
            ))}
          </div>

          <div className="grid gap-4 md:grid-cols-3">
            <Insight icon={<TrendingUp />} label="Biggest lift" row={insights.lift} value={insights.lift && <Delta value={insights.lift.avgLift} />} providers={pv} />
            <Insight icon={<Timer />} label="Fastest" row={insights.fast} value={insights.fast && ms(insights.fast.avgLatencyMs)} providers={pv} />
            <Insight
              icon={<ThumbsUp />}
              label="Most approved by the team"
              row={insights.approved}
              value={insights.approved && pct(insights.approved.approvalRate)}
              providers={pv}
            />
          </div>

          <Card>
            <CardHeader
              title="Leaderboard"
              subtitle={filter === 'all' ? 'All tasks combined, weighted by the number of answers' : `${TASKS[filter as Task].label} only`}
              icon={<Trophy className="size-4" />}
              actions={<Badge tone="accent">{num(total)} answers</Badge>}
            />
            <LeaderTable rows={rows} providers={pv} showTask={filter === 'all'} />
          </Card>

          <div className="grid grid-cols-12 gap-4">
            <Card className="col-span-12 lg:col-span-6">
              <CardHeader title="Average score by model" subtitle="Rubric score of the answers, 1-10" icon={<ChartColumn className="size-4" />} />
              <CardBody>
                <Legend series={legend} kind="rect" className="mb-3" />
                <HBarChart data={bars} max={10} format={(v) => fmtScore(v)} />
              </CardBody>
            </Card>
            <Card className="col-span-12 lg:col-span-6">
              <CardHeader title="Cost vs quality" subtitle="Top-left is the sweet spot: high score, low cost" icon={<CircleDollarSign className="size-4" />} />
              <CardBody>
                <Legend series={legend} kind="rect" className="mb-3" />
                <ScatterPlot
                  points={scatter}
                  xLabel="Avg cost per answer"
                  yLabel="Avg score"
                  xDomain={[0, 'auto']}
                  formatX={fmtCost}
                  formatY={(v) => fmtScore(v)}
                  height={Math.max(260, bars.length * 30 + 10)}
                />
              </CardBody>
            </Card>
          </div>
        </>
      )}

      <HeadToHeadDialog open={running} onOpenChange={setRunning} initialTask={filter === 'all' ? 'titles' : (filter as ArenaTask)} />
    </div>
  )
}
