// Usage & cost: calls per day by provider, per provider / model table and the
// most recent calls (time, provider, model, task, mode, latency, result).
import { useMemo, useState, type ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { ArrowDown, ArrowUp, ArrowUpDown, ChartColumn, CircleCheck, CircleX, Coins, History, Table2 } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn, compact, date, ms, num, pct, usd } from '@/lib/format'
import { TASKS, providerColor } from '@/lib/meta'
import type { AIProvider, Task, UsageResponse, UsageRow } from '@/lib/types'
import { Badge, Card, CardBody, CardHeader, EmptyState, ErrorState, Segmented, Skeleton, Tooltip } from '@/components/ui'
import { StackedColumns, type Series } from '@/components/charts'
import { ProviderIcon } from '@/components/domain'
import { providerLabel } from './shared'

export type UsageDays = '7' | '30' | '90'

export function useUsage(days: number) {
  return useQuery({ queryKey: ['ai-usage', days], queryFn: () => api.usage(days), refetchInterval: 60_000, staleTime: 20_000 })
}

const isoDay = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`

const perDayFmt = (v: number) => (v === 0 ? '0' : v < 0.1 ? '<0.1' : v < 10 ? v.toFixed(1) : Math.round(v).toString())

type SortKey = 'calls' | 'errors' | 'inTokens' | 'outTokens' | 'costUsd' | 'avgLatencyMs'

export function UsagePanel({ providers }: { providers: AIProvider[] }) {
  const [days, setDays] = useState<UsageDays>('30')
  const q = useUsage(Number(days))

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-[13.5px] text-fg-3">
          Every call is logged - API and CLI, success or failure - with tokens, estimated cost and latency. For CLIs the cost is the
          API-equivalent estimate; the call itself runs on your subscription.
        </p>
        <Segmented<UsageDays>
          value={days}
          onChange={setDays}
          options={[
            { value: '7', label: '7 days' },
            { value: '30', label: '30 days' },
            { value: '90', label: '90 days' },
          ]}
        />
      </div>
      {q.isLoading ? (
        <div className="space-y-4">
          <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            {Array.from({ length: 4 }).map((_, i) => (
              <Skeleton key={i} className="h-[84px]" />
            ))}
          </div>
          <Skeleton className="h-[300px]" />
          <Skeleton className="h-[240px]" />
        </div>
      ) : q.error || !q.data ? (
        <Card>
          <ErrorState error={q.error ?? 'No data'} onRetry={() => q.refetch()} />
        </Card>
      ) : (
        <UsageBody data={q.data} days={Number(days)} providers={providers} />
      )}
    </div>
  )
}

function MiniStat({ label, value, sub }: { label: string; value: ReactNode; sub?: ReactNode }) {
  return (
    <Card className="p-4">
      <div className="text-[12px] font-medium text-fg-3">{label}</div>
      <div className="mt-1.5 text-[22px] leading-none font-semibold tracking-tight text-fg tabular">{value}</div>
      {sub && <div className="mt-1.5 text-[12px] text-fg-3">{sub}</div>}
    </Card>
  )
}

function UsageBody({ data, days, providers }: { data: UsageResponse; days: number; providers: AIProvider[] }) {
  const rows = data.rows ?? []
  const perDay = data.days ?? []
  const recent = data.recent ?? []
  const totals = data.totals ?? { calls: 0, errors: 0, costUsd: 0, inTokens: 0, outTokens: 0 }

  const { chart, series } = useMemo(() => {
    const ids = Array.from(new Set(perDay.map((u) => u.provider)))
    const byDay = new Map<string, Record<string, number | string>>()
    // continuous x axis: every day of the period, even without calls. The
    // range ends at the later of the local date and the newest server day,
    // so a skewed client clock cannot hide the data.
    const latest = perDay.reduce((m, u) => ((u.day ?? '') > m ? (u.day ?? '').slice(0, 10) : m), '')
    const local = isoDay(new Date())
    const endKey = latest > local ? latest : local
    const end = new Date(`${endKey}T12:00:00`)
    for (let i = days - 1; i >= 0; i--) {
      const d = new Date(end)
      d.setDate(end.getDate() - i)
      const k = isoDay(d)
      byDay.set(k, { day: k })
    }
    for (const u of perDay) {
      const k = (u.day ?? '').slice(0, 10)
      const row = byDay.get(k) ?? { day: k }
      row[u.provider] = ((row[u.provider] as number) ?? 0) + u.calls
      byDay.set(k, row)
    }
    for (const row of byDay.values()) for (const id of ids) if (row[id] === undefined) row[id] = 0
    const series: Series[] = ids.map((id) => ({ key: id, label: providerLabel(id, providers), color: providerColor(id) }))
    return { chart: [...byDay.values()].sort((a, b) => String(a.day).localeCompare(String(b.day))), series }
  }, [perDay, days, providers])

  const [sort, setSort] = useState<{ key: SortKey; dir: 1 | -1 }>({ key: 'calls', dir: -1 })
  const sorted = useMemo(() => [...rows].sort((a, b) => ((a[sort.key] ?? 0) - (b[sort.key] ?? 0)) * sort.dir), [rows, sort])
  const errRate = totals.calls ? totals.errors / totals.calls : 0
  const avgLatency = rows.length ? rows.reduce((s, r) => s + r.avgLatencyMs * r.calls, 0) / Math.max(1, rows.reduce((s, r) => s + r.calls, 0)) : 0

  if (!totals.calls && !recent.length)
    return (
      <Card>
        <EmptyState
          icon={<ChartColumn />}
          title={`No AI calls in the last ${days} days`}
          description="Connect a model and generate titles, descriptions or tags - every call shows up here with its tokens, cost and latency."
        />
      </Card>
    )

  const head = (key: SortKey, label: string) => (
    <th className="px-3 py-2 text-right font-medium">
      <button
        type="button"
        onClick={() => setSort((s) => ({ key, dir: s.key === key ? ((-s.dir) as 1 | -1) : -1 }))}
        className={cn('inline-flex items-center gap-1 hover:text-fg', sort.key === key && 'text-fg')}
        aria-label={`Sort by ${label}`}
      >
        {label}
        {sort.key === key ? sort.dir === -1 ? <ArrowDown className="size-3" /> : <ArrowUp className="size-3" /> : <ArrowUpDown className="size-3 opacity-50" />}
      </button>
    </th>
  )

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <MiniStat label="Calls" value={compact(totals.calls)} sub={`${perDayFmt(totals.calls / Math.max(1, days))} per day`} />
        <MiniStat label="Estimated cost" value={usd(totals.costUsd)} sub={totals.calls ? `${usd(totals.costUsd / totals.calls)} per call` : '–'} />
        <MiniStat label="Tokens in / out" value={`${compact(totals.inTokens)} / ${compact(totals.outTokens)}`} sub={`${compact(totals.inTokens + totals.outTokens)} total`} />
        <MiniStat
          label="Errors"
          value={num(totals.errors)}
          sub={
            <span className={cn(errRate > 0.1 && 'text-critical-text')}>
              {pct(errRate, 1)} of calls · avg {ms(avgLatency)}
            </span>
          }
        />
      </div>

      <Card>
        <CardHeader title="Calls per day" subtitle={`By provider · last ${days} days`} icon={<ChartColumn className="size-4" />} />
        <CardBody>
          <StackedColumns data={chart} xKey="day" series={series} height={240} formatX={(v) => date(String(v), { day: 'numeric', month: 'short' })} formatY={(v) => num(v)} />
        </CardBody>
      </Card>

      <div className="grid grid-cols-12 gap-4">
        <Card className="col-span-12 xl:col-span-7">
          <CardHeader title="By provider and model" subtitle="Click a column to sort" icon={<Table2 className="size-4" />} />
          <div className="overflow-x-auto px-2 pb-3">
            <table className="w-full min-w-[640px] text-[13px]">
              <thead>
                <tr className="border-b border-line text-[11.5px] text-fg-3">
                  <th className="px-3 py-2 text-left font-medium">Provider · model</th>
                  {head('calls', 'Calls')}
                  {head('errors', 'Errors')}
                  {head('inTokens', 'In')}
                  {head('outTokens', 'Out')}
                  {head('costUsd', 'Cost')}
                  {head('avgLatencyMs', 'Latency')}
                </tr>
              </thead>
              <tbody>
                {sorted.map((r: UsageRow) => (
                  <tr key={`${r.provider}|${r.model}`} className="border-b border-line last:border-0 hover:bg-surface-2">
                    <td className="px-3 py-2">
                      <div className="flex min-w-0 items-center gap-2">
                        <ProviderIcon provider={r.provider} />
                        <div className="min-w-0">
                          <div className="truncate font-medium text-fg">{providerLabel(r.provider, providers)}</div>
                          <div className="truncate font-mono text-[11.5px] text-fg-3">{r.model || 'default'}</div>
                        </div>
                      </div>
                    </td>
                    <td className="px-3 py-2 text-right tabular text-fg">{num(r.calls)}</td>
                    <td className={cn('px-3 py-2 text-right tabular', r.errors ? 'text-critical-text' : 'text-fg-3')}>{num(r.errors)}</td>
                    <td className="px-3 py-2 text-right tabular text-fg-2">{compact(r.inTokens)}</td>
                    <td className="px-3 py-2 text-right tabular text-fg-2">{compact(r.outTokens)}</td>
                    <td className="px-3 py-2 text-right font-medium tabular text-fg">{usd(r.costUsd)}</td>
                    <td className="px-3 py-2 text-right tabular text-fg-2">{ms(r.avgLatencyMs)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>

        <Card className="col-span-12 xl:col-span-5">
          <CardHeader title="Recent calls" subtitle={`Latest ${Math.min(recent.length, 60)}`} icon={<History className="size-4" />} />
          <div className="max-h-[420px] overflow-y-auto px-2 pb-3">
            {recent.length === 0 && <p className="px-3 py-6 text-center text-[13px] text-fg-3">No calls yet.</p>}
            <ul className="divide-y divide-[var(--line)]">
              {recent.slice(0, 60).map((e) => (
                <li key={e.id} className="flex items-center gap-3 px-3 py-2 hover:bg-surface-2">
                  <ProviderIcon provider={e.provider} />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5 text-[13px]">
                      <span className="truncate font-medium text-fg">{TASKS[e.task as Task]?.label ?? (e.task || 'call')}</span>
                      <Badge className="h-[18px] px-1 text-[10px] uppercase">{e.mode || 'api'}</Badge>
                    </div>
                    <div className="truncate text-[11.5px] text-fg-3">
                      {providerLabel(e.provider, providers)} · <span className="font-mono">{e.model || 'default'}</span>
                      {e.user ? ` · ${e.user}` : ''}
                    </div>
                  </div>
                  <div className="shrink-0 text-right">
                    <div className="text-[12px] tabular text-fg-2">
                      {ms(e.latencyMs)}
                      {e.costUsd > 0 && <span className="text-fg-3"> · {usd(e.costUsd)}</span>}
                    </div>
                    <Tooltip content={new Date(e.at).toLocaleString('en-GB')}>
                      <div className="text-[11.5px] text-fg-3">{ago(e.at)}</div>
                    </Tooltip>
                  </div>
                  {e.ok ? (
                    <CircleCheck className="size-4 shrink-0 text-good-text" aria-label="OK" />
                  ) : (
                    <Tooltip content={e.error || 'Error'}>
                      <CircleX className="size-4 shrink-0 text-critical-text" aria-label={`Error: ${e.error ?? ''}`} />
                    </Tooltip>
                  )}
                </li>
              ))}
            </ul>
          </div>
        </Card>
      </div>

      <p className="flex items-center gap-1.5 text-[12px] text-fg-3">
        <Coins className="size-3.5" />
        Costs are estimates from public list prices (OpenRouter reports the real cost per call).
      </p>
    </div>
  )
}
