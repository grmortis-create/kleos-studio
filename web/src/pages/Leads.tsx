// Leads pipeline (CRM): KPI strip, Kanban board with drag-and-drop between
// pipeline statuses, a filterable table view with bulk actions, and the lead
// panel with scores, contact, notes and the outreach composer.
import { useMemo, useState, type ReactNode } from 'react'
import { Link, useSearchParams } from 'react-router'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { Columns3, Download, Handshake, Kanban, Percent, Plus, Radar, Rows3, Search, Send, Trophy, Users, X } from 'lucide-react'
import { api, type LeadParams } from '@/lib/api'
import { cn } from '@/lib/format'
import { useDebounced, useLocalState } from '@/lib/hooks'
import { PIPELINE, STATUS } from '@/lib/meta'
import type { Creator, PipelineStatus } from '@/lib/types'
import { Button, Card, EmptyState, ErrorState, Input, PageHeader, Segmented, Select, Skeleton } from '@/components/ui'
import { AddCreatorDialog } from '@/components/domain'
import { BulkBar } from '@/components/leads/BulkBar'
import { LeadDrawer } from '@/components/leads/LeadDrawer'
import { LeadsKanban } from '@/components/leads/LeadsKanban'
import { LeadTable, type SortState } from '@/components/leads/LeadTable'
import { CountUp, WEAK_OPTIONS, hasEmail, useNicheMap, useNiches } from '@/components/leads/shared'

const BOARD_PARAMS: LeadParams = { all: true, sort: 'opportunity' }

interface TableFilters {
  status: string
  category: string
  minSubs: number
  maxSubs: number
  maxScore: number
  weak: string
  q: string
}
const NO_FILTERS: TableFilters = { status: 'all', category: 'all', minSubs: 0, maxSubs: 0, maxScore: 0, weak: 'all', q: '' }

const SUB_MIN_OPTS = [0, 1_000, 10_000, 50_000, 100_000, 500_000, 1_000_000]
const SUB_MAX_OPTS = [0, 10_000, 50_000, 100_000, 500_000, 1_000_000]
const fmtSubs = (n: number) => (n >= 1e6 ? `${n / 1e6}M` : n >= 1e3 ? `${n / 1e3}K` : String(n))

function Kpi({ icon, label, value, sub, dot, format }: { icon: ReactNode; label: string; value: number; sub: ReactNode; dot?: string; format?: (v: number) => string }) {
  return (
    <Card className="p-4">
      <div className="flex items-center justify-between">
        <span className="flex items-center gap-1.5 text-[12.5px] font-medium text-fg-3">
          {dot && <span className="size-2 rounded-full" style={{ background: dot }} />}
          {label}
        </span>
        <span className="text-fg-3 [&>svg]:size-4">{icon}</span>
      </div>
      <div className="mt-2 text-[26px] leading-none font-semibold tracking-tight text-fg">
        <CountUp value={value} format={format ?? ((v) => Math.round(v).toLocaleString('en-US'))} />
      </div>
      <div className="mt-2 truncate text-[12px] text-fg-3">{sub}</div>
    </Card>
  )
}

export default function Leads() {
  const [sp, setSp] = useSearchParams()
  const leadParam = Number(sp.get('lead')) || null
  const tabParam = sp.get('tab') === 'outreach' ? 'outreach' : 'overview'
  const [view, setView] = useLocalState<'kanban' | 'table'>('leads-view', 'kanban')
  const [adding, setAdding] = useState(false)
  const nicheMap = useNicheMap()
  const nq = useNiches()

  const board = useQuery({ queryKey: ['leads', BOARD_PARAMS], queryFn: () => api.leads(BOARD_PARAMS), refetchInterval: 60_000 })
  const all = useMemo(() => (board.data ?? []).filter(Boolean), [board.data])

  // Table view
  const [filters, setFilters] = useLocalState<TableFilters>('leads-table-filters', NO_FILTERS)
  const f = { ...NO_FILTERS, ...filters }
  const dq = useDebounced(f.q, 250)
  const tableParams: LeadParams = useMemo(
    () => ({
      all: true,
      sort: 'opportunity',
      status: f.status !== 'all' ? f.status : undefined,
      category: f.category !== 'all' ? f.category : undefined,
      minSubs: f.minSubs || undefined,
      maxSubs: f.maxSubs || undefined,
      maxScore: f.maxScore || undefined,
      weak: f.weak !== 'all' ? f.weak : undefined,
      q: dq.trim() || undefined,
    }),
    [f.status, f.category, f.minSubs, f.maxSubs, f.maxScore, f.weak, dq],
  )
  const tableOn = view === 'table'
  const table = useQuery({
    queryKey: ['leads', tableParams],
    queryFn: () => api.leads(tableParams),
    enabled: tableOn,
    placeholderData: keepPreviousData,
  })
  const rows = useMemo(() => (table.data ?? []).filter(Boolean), [table.data])
  const [sort, setSort] = useLocalState<SortState>('leads-sort', { key: 'opportunity', dir: 'desc' })
  const [selected, setSelected] = useState<Set<number>>(new Set())
  const selectedIds = useMemo(() => rows.filter((c) => selected.has(c.id)).map((c) => c.id), [rows, selected])
  const filtersOn = JSON.stringify({ ...f, q: f.q.trim() }) !== JSON.stringify(NO_FILTERS)
  const setF = (patch: Partial<TableFilters>) => setFilters((prev) => ({ ...NO_FILTERS, ...prev, ...patch }))

  const kpi = useMemo(() => {
    const st = (c: Creator) => (STATUS[c.status as PipelineStatus] ? (c.status as PipelineStatus) : 'lead')
    const count = (s: PipelineStatus) => all.filter((c) => st(c) === s).length
    const clients = count('client')
    const fresh = count('lead')
    // Funnel = everyone who went through the pipeline: clients added straight to
    // the workspace (manual + client) never were leads, so they don't count.
    const funnel = all.filter((c) => !(c.source === 'manual' && st(c) === 'client'))
    const won = funnel.filter((c) => st(c) === 'client').length
    const pitched = funnel.filter((c) => st(c) !== 'lead').length
    return {
      prospects: all.length - clients,
      fresh,
      contacted: count('contacted'),
      negotiating: count('negotiating'),
      clients,
      won,
      pitched,
      conversion: pitched > 0 ? won / pitched : 0,
      withEmail: all.filter((c) => st(c) === 'lead' && hasEmail(c)).length,
    }
  }, [all])

  const setParam = (mut: (p: URLSearchParams) => void) =>
    setSp((prev) => {
      const n = new URLSearchParams(prev)
      mut(n)
      return n
    })
  const openLead = (c: Creator, tab?: 'overview' | 'outreach') =>
    setParam((n) => {
      n.set('lead', String(c.id))
      if (tab === 'outreach') n.set('tab', 'outreach')
      else n.delete('tab')
    })
  const drawerInitial = all.find((c) => c.id === leadParam) ?? rows.find((c) => c.id === leadParam)

  const categories = useMemo(() => {
    const ids = new Set<string>((nq.data ?? []).map((n) => n.id))
    for (const c of all) if (c.category) ids.add(c.category)
    return [...ids]
  }, [nq.data, all])

  const empty = board.isSuccess && all.length === 0

  return (
    <div className="space-y-5 pb-20">
      <PageHeader
        eyebrow="Sales"
        title="Leads pipeline"
        subtitle="Every creator you are courting, from first find to signed client. Drag cards between stages; open one to pitch it."
        actions={
          <>
            <a href={api.exportCsvUrl('leads')} download>
              <Button variant="ghost" icon={<Download className="size-4" />}>
                Export CSV
              </Button>
            </a>
            <Link to="/radar">
              <Button variant="secondary" icon={<Radar className="size-4" />}>
                Find Greek creators
              </Button>
            </Link>
            <Button variant="brand" icon={<Plus className="size-4" />} onClick={() => setAdding(true)}>
              Add lead
            </Button>
          </>
        }
      />

      {board.isLoading ? (
        <div className="grid grid-cols-2 gap-4 md:grid-cols-3 xl:grid-cols-5">
          {Array.from({ length: 5 }).map((_, i) => (
            <Skeleton key={i} className="h-[106px]" />
          ))}
        </div>
      ) : (
        !empty &&
        !board.isError && (
          <div className="grid grid-cols-2 gap-4 md:grid-cols-3 xl:grid-cols-5">
            <Kpi icon={<Users />} label="Leads total" value={kpi.prospects} dot={STATUS.lead.color} sub={`${kpi.fresh} new · ${kpi.withEmail} with e-mail`} />
            <Kpi icon={<Send />} label="Contacted" value={kpi.contacted} dot={STATUS.contacted.color} sub="Pitch sent, waiting" />
            <Kpi icon={<Handshake />} label="In talks" value={kpi.negotiating} dot={STATUS.negotiating.color} sub="Discussing a deal" />
            <Kpi icon={<Trophy />} label="Clients" value={kpi.clients} dot={STATUS.client.color} sub={`${kpi.won} won from leads`} />
            <Kpi
              icon={<Percent />}
              label="Conversion"
              value={kpi.conversion * 100}
              format={(v) => `${v.toFixed(v > 0 && v < 10 ? 1 : 0)}%`}
              sub={kpi.pitched ? `${kpi.won} won of ${kpi.pitched} pitched` : 'No pitches yet'}
            />
          </div>
        )
      )}

      {board.isError ? (
        <Card>
          <ErrorState error={board.error} onRetry={() => board.refetch()} />
        </Card>
      ) : empty ? (
        <Card className="relative overflow-hidden">
          <div className="pointer-events-none absolute -top-24 -right-24 size-80 rounded-full opacity-20 blur-3xl brand-bg" />
          <EmptyState
            icon={<Kanban />}
            title="Your pipeline is empty"
            description="Run Greek Radar to find Greek creators with weak titles, thumbnails and links - they land here as leads, ranked by opportunity. Or add a channel you already have in mind."
            action={
              <div className="flex flex-wrap justify-center gap-2">
                <Link to="/radar">
                  <Button variant="brand" icon={<Radar className="size-4" />}>
                    Run Greek Radar
                  </Button>
                </Link>
                <Button variant="secondary" icon={<Plus className="size-4" />} onClick={() => setAdding(true)}>
                  Add a lead manually
                </Button>
              </div>
            }
            className="relative py-20"
          />
        </Card>
      ) : (
        <>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <Segmented
              value={view}
              onChange={(v) => {
                setView(v)
                setSelected(new Set())
              }}
              options={[
                { value: 'kanban', label: 'Board', icon: <Columns3 className="size-3.5" /> },
                { value: 'table', label: 'Table', icon: <Rows3 className="size-3.5" /> },
              ]}
            />
            {view === 'kanban' && (
              <p className="text-[12.5px] text-fg-3">
                Drag a card to change its stage, or use its <span className="font-medium text-fg-2">⋯</span> menu. Moving to Client adds it to your workspace.
              </p>
            )}
          </div>

          {view === 'kanban' ? (
            board.isLoading ? (
              <div className="flex gap-3 overflow-hidden">
                {PIPELINE.map((s) => (
                  <Skeleton key={s.key} className="h-[520px] w-[276px] shrink-0 rounded-2xl" />
                ))}
              </div>
            ) : (
              <LeadsKanban creators={all} onOpen={openLead} />
            )
          ) : (
            <Card>
              <div className="flex flex-wrap items-center gap-2 border-b border-line px-4 py-3">
                <Input
                  inputSize="sm"
                  icon={<Search />}
                  placeholder="Search name or handle"
                  value={f.q}
                  onChange={(e) => setF({ q: e.target.value })}
                  className="w-52"
                  aria-label="Search leads"
                />
                <Select
                  size="sm"
                  value={f.status}
                  onChange={(v) => setF({ status: v })}
                  className="w-36"
                  ariaLabel="Status"
                  options={[
                    { value: 'all', label: 'All stages' },
                    ...PIPELINE.map((s) => ({
                      value: s.key,
                      label: (
                        <span className="inline-flex items-center gap-2">
                          <span className="size-2 rounded-full" style={{ background: s.color }} />
                          {s.label}
                        </span>
                      ),
                    })),
                  ]}
                />
                <Select
                  size="sm"
                  value={f.category}
                  onChange={(v) => setF({ category: v })}
                  className="w-44"
                  ariaLabel="Niche"
                  options={[
                    { value: 'all', label: 'All niches' },
                    ...categories.map((id) => {
                      const n = nicheMap.get(id)
                      return { value: id, label: n ? `${n.emoji} ${n.label}` : id }
                    }),
                  ]}
                />
                <Select
                  size="sm"
                  value={String(f.minSubs)}
                  onChange={(v) => setF({ minSubs: Number(v) })}
                  className="w-32"
                  ariaLabel="Minimum subscribers"
                  options={SUB_MIN_OPTS.map((n) => ({ value: String(n), label: n ? `≥ ${fmtSubs(n)} subs` : 'Min subs' }))}
                />
                <Select
                  size="sm"
                  value={String(f.maxSubs)}
                  onChange={(v) => setF({ maxSubs: Number(v) })}
                  className="w-32"
                  ariaLabel="Maximum subscribers"
                  options={SUB_MAX_OPTS.map((n) => ({ value: String(n), label: n ? `≤ ${fmtSubs(n)} subs` : 'Max subs' }))}
                />
                <Select
                  size="sm"
                  value={String(f.maxScore)}
                  onChange={(v) => setF({ maxScore: Number(v) })}
                  className="w-36"
                  ariaLabel="Maximum overall score"
                  options={[
                    { value: '0', label: 'Any score' },
                    { value: '4', label: 'Overall ≤ 4' },
                    { value: '5', label: 'Overall ≤ 5' },
                    { value: '6', label: 'Overall ≤ 6' },
                    { value: '7', label: 'Overall ≤ 7' },
                  ]}
                />
                <Select size="sm" value={f.weak} onChange={(v) => setF({ weak: v })} className="w-44" ariaLabel="Weak element" options={WEAK_OPTIONS} />
                {filtersOn && (
                  <Button size="sm" variant="ghost" icon={<X className="size-3.5" />} onClick={() => setFilters(NO_FILTERS)}>
                    Reset
                  </Button>
                )}
                <span className={cn('ml-auto text-[12px] text-fg-3 tabular transition-opacity', table.isFetching && 'opacity-50')}>
                  {table.isSuccess ? `${rows.length} creators` : ''}
                </span>
              </div>
              {table.isError ? (
                <ErrorState error={table.error} onRetry={() => table.refetch()} />
              ) : (
                <div className={cn('transition-opacity', table.isPlaceholderData && 'opacity-60')}>
                  <LeadTable
                    rows={rows}
                    loading={table.isLoading}
                    sort={sort}
                    onSortChange={setSort}
                    selected={selected}
                    onSelectedChange={setSelected}
                    onOpen={(c) => openLead(c)}
                    nicheMap={nicheMap}
                    columns={{ niche: true, greek: false, status: true, activity: true }}
                    maxHeight="max-h-[calc(100vh-330px)] min-h-[360px]"
                    empty={
                      <EmptyState
                        icon={<Search />}
                        title="No leads match these filters"
                        description={filtersOn ? 'Loosen a filter or reset them.' : undefined}
                        action={
                          filtersOn && (
                            <Button variant="secondary" onClick={() => setFilters(NO_FILTERS)}>
                              Reset filters
                            </Button>
                          )
                        }
                      />
                    }
                  />
                </div>
              )}
            </Card>
          )}
        </>
      )}

      {view === 'table' && <BulkBar ids={selectedIds} onClear={() => setSelected(new Set())} />}
      <LeadDrawer
        creatorId={leadParam}
        initial={drawerInitial}
        defaultTab={tabParam}
        onClose={() =>
          setParam((n) => {
            n.delete('lead')
            n.delete('tab')
          })
        }
      />
      <AddCreatorDialog open={adding} onOpenChange={setAdding} asLead />
    </div>
  )
}
