// Greek Radar: finds Greek YouTube channels, quick-audits their latest videos,
// rates every packaging element 1-10 and ranks them as leads by opportunity.
import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { ArrowRight, Gauge, Kanban, Radar as RadarIcon, ScanSearch, Search, SearchX, TrendingUp, X } from 'lucide-react'
import { api } from '@/lib/api'
import { cn } from '@/lib/format'
import { useDebounced, useLocalState } from '@/lib/hooks'
import { trackJob, useActiveJobs } from '@/lib/live'
import type { Creator, DiscoveryParams, DiscoveryRun, VideoElement } from '@/lib/types'
import { Button, Card, CardHeader, EmptyState, ErrorState, Input, Select, Skeleton } from '@/components/ui'
import { BulkBar } from '@/components/leads/BulkBar'
import { LeadDrawer } from '@/components/leads/LeadDrawer'
import { LeadTable, type SortState } from '@/components/leads/LeadTable'
import { RunInsights, RunPanel, RunsList, isActive } from '@/components/leads/RadarRun'
import { DEFAULT_PARAMS, SearchBuilder, normalizeParams } from '@/components/leads/RadarSearch'
import { WEAK_OPTIONS, elScore, useNicheMap } from '@/components/leads/shared'

type SubsBucket = 'all' | 'lt10k' | '10k-100k' | '100k-1m' | 'gt1m'
const SUBS_BUCKETS: { value: SubsBucket; label: string; test: (n: number) => boolean }[] = [
  { value: 'all', label: 'Any size', test: () => true },
  { value: 'lt10k', label: 'Under 10K', test: (n) => n < 10_000 },
  { value: '10k-100k', label: '10K – 100K', test: (n) => n >= 10_000 && n < 100_000 },
  { value: '100k-1m', label: '100K – 1M', test: (n) => n >= 100_000 && n < 1_000_000 },
  { value: 'gt1m', label: '1M+', test: (n) => n >= 1_000_000 },
]

function Hero({ scanning }: { scanning: boolean }) {
  const steps = [
    { icon: <Search />, title: 'Scan', text: 'Greek niche keywords + the GR trending charts' },
    { icon: <ScanSearch />, title: 'Quick-audit', text: 'The latest videos of every Greek channel found' },
    { icon: <Gauge />, title: 'Rate 1-10', text: 'Title, thumbnail, description, tags, links' },
    { icon: <TrendingUp />, title: 'Rank', text: 'Opportunity = big audience × weak packaging' },
  ]
  return (
    <Card className="relative mb-5 overflow-hidden p-6 md:p-7">
      <div className="pointer-events-none absolute -top-28 -right-20 size-96 rounded-full opacity-[0.18] blur-3xl brand-bg" />
      <div className="relative flex flex-wrap items-start justify-between gap-6">
        <div className="flex min-w-0 max-w-3xl items-start gap-5">
          <RadarDish scanning={scanning} />
          <div className="min-w-0">
            <div className="mb-1.5 text-[11.5px] font-semibold tracking-[0.08em] text-fg-3 uppercase">Lead generation</div>
            <h1 className="text-[26px] leading-tight font-semibold tracking-[-0.015em] text-fg">Greek Radar</h1>
            <p className="mt-1.5 text-[14px] text-fg-2">
              Scans YouTube for Greek channels, quick-audits their latest videos, rates the title, thumbnail, description, tags and links of each
              from 1 to 10, and ranks the creators by how much better packaging would do for them. Your next clients, sorted.
            </p>
          </div>
        </div>
        <Link to="/leads">
          <Button variant="secondary" icon={<Kanban className="size-4" />} iconRight={<ArrowRight className="size-3.5" />}>
            Leads pipeline
          </Button>
        </Link>
      </div>
      <ol className="relative mt-6 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        {steps.map((s, i) => (
          <li key={s.title} className="flex items-start gap-3 rounded-xl border border-line bg-surface-2/70 px-3.5 py-3">
            <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-surface-3 text-fg-2 [&>svg]:size-4">{s.icon}</span>
            <span className="min-w-0">
              <span className="block text-[13px] font-semibold text-fg">
                <span className="mr-1.5 text-fg-3 tabular">{i + 1}</span>
                {s.title}
              </span>
              <span className="block text-[12px] text-fg-3">{s.text}</span>
            </span>
          </li>
        ))}
      </ol>
    </Card>
  )
}

function RadarDish({ scanning }: { scanning: boolean }) {
  return (
    <div className="relative flex size-16 shrink-0 items-center justify-center overflow-hidden rounded-2xl border border-line-strong bg-surface-2" aria-hidden>
      <div className="absolute inset-2 rounded-full border border-line" />
      <div className="absolute inset-4 rounded-full border border-line" />
      <div
        className={cn('absolute inset-0 rounded-full opacity-70', scanning ? 'animate-spin' : 'opacity-40')}
        style={{
          background: 'conic-gradient(from 0deg, transparent 0deg, transparent 290deg, color-mix(in oklab, var(--accent), transparent 30%) 360deg)',
          animationDuration: '2.4s',
        }}
      />
      <RadarIcon className="relative size-6 text-accent" />
    </div>
  )
}

export default function Radar() {
  const qc = useQueryClient()
  const [sp, setSp] = useSearchParams()
  const runParam = Number(sp.get('run')) || null
  const leadParam = Number(sp.get('lead')) || null
  const [stored, setStored] = useLocalState<DiscoveryParams>('radar-params', DEFAULT_PARAMS)
  const params = useMemo(() => normalizeParams(stored), [stored])
  const nicheMap = useNicheMap()
  const runRef = useRef<HTMLDivElement>(null)

  // Running scans come from the live job store (a run row can stay "running" after a server restart).
  const activeScans = useActiveJobs().filter((j) => j.type === 'discovery').length
  const runs = useQuery({
    queryKey: ['discovery-runs'],
    queryFn: api.discoveryRuns,
    refetchInterval: activeScans > 0 ? 4000 : false,
  })
  const prevScans = useRef(activeScans)
  useEffect(() => {
    // Refresh the list whenever a scan starts or ends anywhere in the studio.
    if (prevScans.current !== activeScans) qc.invalidateQueries({ queryKey: ['discovery-runs'] })
    prevScans.current = activeScans
  }, [activeScans, qc])
  const runList = useMemo(() => [...(runs.data ?? [])].sort((a, b) => b.id - a.id), [runs.data])
  const runId = runParam ?? runList[0]?.id ?? null
  const runQ = useQuery({
    queryKey: ['discovery-run', runId],
    queryFn: () => api.discoveryRun(runId as number),
    enabled: runId !== null,
    placeholderData: keepPreviousData,
    refetchInterval: (q) => (isActive(q.state.data?.run?.status) && activeScans > 0 ? 3000 : false),
  })
  const run = runQ.data?.run
  const creators = useMemo(() => (runQ.data?.creators ?? []).filter(Boolean), [runQ.data])
  const live = isActive(run?.status)
  const stale = runQ.isPlaceholderData

  const setParam = (mut: (p: URLSearchParams) => void, replace = false) =>
    setSp(
      (prev) => {
        const n = new URLSearchParams(prev)
        mut(n)
        return n
      },
      { replace },
    )

  const start = useMutation({
    mutationFn: () => {
      const p = { ...params }
      // The server treats 0 as "use the default (35 %)"; send a tiny value to mean "any Greek".
      if (p.minGreekRatio <= 0) p.minGreekRatio = 0.001
      return api.runDiscovery(p)
    },
    onSuccess: ({ run: r, job }) => {
      qc.setQueryData(['discovery-run', r.id], { run: r, creators: [] })
      qc.setQueryData<DiscoveryRun[]>(['discovery-runs'], (old) => [r, ...(old ?? []).filter((x) => x.id !== r.id)])
      trackJob(job, {
        success: 'Greek Radar finished',
        onDone: () => {
          qc.invalidateQueries({ queryKey: ['discovery-runs'] })
          qc.invalidateQueries({ queryKey: ['discovery-run', r.id] })
          qc.invalidateQueries({ queryKey: ['leads'] })
        },
      })
      toast.success('Scan started', { description: 'Leads stream in below as channels are audited.' })
      setParam((n) => {
        n.set('run', String(r.id))
        n.delete('lead')
      })
      requestAnimationFrame(() => runRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }))
    },
    onError: (e) => toast.error('Could not start the scan', { description: (e as Error).message }),
  })

  // Results filters
  const [q, setQ] = useState('')
  const dq = useDebounced(q, 150)
  const [weak, setWeak] = useState<'all' | VideoElement>('all')
  const [niche, setNiche] = useState('all')
  const [subs, setSubs] = useState<SubsBucket>('all')
  const [sort, setSort] = useLocalState<SortState>('radar-sort', { key: 'opportunity', dir: 'desc' })
  const [selected, setSelected] = useState<Set<number>>(new Set())

  const niches = useMemo(() => {
    const ids = new Set(creators.map((c) => c.category).filter(Boolean))
    return [...ids].sort()
  }, [creators])
  const filtered = useMemo(() => {
    const needle = dq.trim().toLocaleLowerCase('el')
    const bucket = SUBS_BUCKETS.find((b) => b.value === subs) ?? SUBS_BUCKETS[0]
    return creators.filter((c) => {
      if (needle && !`${c.title} ${c.handle}`.toLocaleLowerCase('el').includes(needle)) return false
      if (weak !== 'all') {
        const v = elScore(c, weak)
        if (v <= 0 || v >= 6) return false
      }
      if (niche !== 'all' && c.category !== niche) return false
      return bucket.test(c.subscribers || 0)
    })
  }, [creators, dq, weak, niche, subs])
  const filtersOn = Boolean(dq.trim()) || weak !== 'all' || niche !== 'all' || subs !== 'all'
  const clearFilters = () => {
    setQ('')
    setWeak('all')
    setNiche('all')
    setSubs('all')
  }
  const selectedIds = useMemo(() => creators.filter((c) => selected.has(c.id)).map((c) => c.id), [creators, selected])

  const openLead = (c: Creator) => setParam((n) => n.set('lead', String(c.id)))
  const drawerInitial = creators.find((c) => c.id === leadParam)
  const runningCount = activeScans

  return (
    <div className="space-y-5 pb-20">
      <Hero scanning={runningCount > 0} />

      <div className="grid grid-cols-12 gap-4">
        <div className="col-span-12 xl:col-span-8">
          <SearchBuilder
            value={params}
            onChange={(p) => setStored(p)}
            onStart={() => start.mutate()}
            starting={start.isPending}
            runningCount={runningCount}
          />
        </div>
        <div className="col-span-12 xl:col-span-4">
          <RunsList
            runs={runList}
            loading={runs.isLoading}
            error={runs.error}
            onRetry={() => runs.refetch()}
            selectedId={runId}
            onSelect={(id) => {
              setSelected(new Set())
              setParam((n) => {
                n.set('run', String(id))
                n.delete('lead')
              })
              requestAnimationFrame(() => runRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }))
            }}
            nicheMap={nicheMap}
          />
        </div>
      </div>

      <div ref={runRef} className="scroll-mt-4 space-y-5">
        {runId !== null && runQ.isLoading && (
          <>
            <Skeleton className="h-[220px]" />
            <Skeleton className="h-[340px]" />
          </>
        )}
        {runId !== null && runQ.isError && !runQ.data && (
          <Card>
            <ErrorState error={runQ.error} onRetry={() => runQ.refetch()} />
          </Card>
        )}
        {run && (
          <div className={cn('space-y-5 transition-opacity', stale && 'opacity-60')}>
            <RunPanel
              run={run}
              creators={creators}
              nicheMap={nicheMap}
              onLoadParams={(p) => {
                setStored(normalizeParams(p))
                window.document.querySelector('main')?.scrollTo({ top: 0, behavior: 'smooth' })
                toast.success('Settings loaded into the scan builder')
              }}
            />

            <RunInsights creators={creators} onOpen={openLead} />

            <Card>
              <CardHeader
                title={
                  <span className="flex items-center gap-2">
                    Found creators
                    <span className="rounded-md bg-surface-3 px-1.5 text-[12px] font-medium tabular text-fg-2">
                      {filtersOn ? `${filtered.length} / ${creators.length}` : creators.length}
                    </span>
                  </span>
                }
                subtitle="Ranked by opportunity. Click a row for the full audit, contact details and an outreach e-mail."
              />
              <div className="flex flex-wrap items-center gap-2 border-b border-line px-5 pb-3">
                <Input
                  inputSize="sm"
                  icon={<Search />}
                  placeholder="Search channels"
                  value={q}
                  onChange={(e) => setQ(e.target.value)}
                  className="w-56"
                  aria-label="Search found channels"
                />
                <Select
                  size="sm"
                  value={weak}
                  onChange={(v) => setWeak(v as 'all' | VideoElement)}
                  className="w-48"
                  ariaLabel="Weak element"
                  options={WEAK_OPTIONS}
                />
                <Select
                  size="sm"
                  value={niche}
                  onChange={setNiche}
                  className="w-44"
                  ariaLabel="Niche"
                  options={[
                    { value: 'all', label: 'All niches' },
                    ...niches.map((id) => {
                      const n = nicheMap.get(id)
                      return { value: id, label: n ? `${n.emoji} ${n.label}` : id }
                    }),
                  ]}
                />
                <Select
                  size="sm"
                  value={subs}
                  onChange={(v) => setSubs(v as SubsBucket)}
                  className="w-36"
                  ariaLabel="Subscribers"
                  options={SUBS_BUCKETS.map((b) => ({ value: b.value, label: b.label }))}
                />
                {filtersOn && (
                  <Button size="sm" variant="ghost" icon={<X className="size-3.5" />} onClick={clearFilters}>
                    Clear
                  </Button>
                )}
              </div>
              {live && creators.length === 0 ? (
                <div className="space-y-2 p-5">
                  <p className="mb-3 text-[13px] text-fg-3">Searching and auditing - the first leads usually appear within a minute.</p>
                  {Array.from({ length: 4 }).map((_, i) => (
                    <Skeleton key={i} className="h-12" />
                  ))}
                </div>
              ) : (
                <LeadTable
                  rows={filtered}
                  sort={sort}
                  onSortChange={setSort}
                  selected={selected}
                  onSelectedChange={setSelected}
                  onOpen={openLead}
                  nicheMap={nicheMap}
                  columns={{ niche: true, greek: true, status: true }}
                  animateNew={live}
                  empty={
                    creators.length === 0 ? (
                      <EmptyState
                        icon={<SearchX />}
                        title="No Greek creators matched"
                        description="Try more niches or keywords, widen the subscriber range, lower the minimum Greek share or allow older uploads."
                        action={
                          <Button variant="secondary" onClick={() => window.document.querySelector('main')?.scrollTo({ top: 0, behavior: 'smooth' })}>
                            Adjust the scan
                          </Button>
                        }
                      />
                    ) : (
                      <EmptyState
                        icon={<SearchX />}
                        title="No creators match these filters"
                        action={
                          <Button variant="secondary" onClick={clearFilters}>
                            Clear filters
                          </Button>
                        }
                      />
                    )
                  }
                />
              )}
            </Card>
          </div>
        )}
      </div>

      <BulkBar ids={selectedIds} onClear={() => setSelected(new Set())} />
      <LeadDrawer
        creatorId={leadParam}
        initial={drawerInitial}
        onClose={() => setParam((n) => n.delete('lead'))}
      />
    </div>
  )
}
