import { useEffect, useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AnimatePresence, motion } from 'motion/react'
import { toast } from 'sonner'
import { EyeOff, ChevronDown, Download, Kanban, LayoutGrid, Plus, Radar, RefreshCw, Rows3, Search, Trash2, Users, X } from 'lucide-react'
import { api, type CreatorListParams } from '@/lib/api'
import { num, score as fmtScore } from '@/lib/format'
import { useDebounced, useLocalState } from '@/lib/hooks'
import { trackJob } from '@/lib/live'
import { PIPELINE, STATUS } from '@/lib/meta'
import type { Creator, PipelineStatus } from '@/lib/types'
import { PrepublishDialog } from '@/components/PrepublishDialog'
import { Button, EmptyState, ErrorState, IconButton, Input, Menu, PageHeader, Segmented, Select, Spinner } from '@/components/ui'
import { AddCreatorDialog } from '@/components/domain'
import { CreatorCard, CreatorCardSkeleton } from '@/components/creator/CreatorCard'
import { CreatorTable, CreatorTableSkeleton } from '@/components/creator/CreatorTable'
import { RemoveCreatorsDialog, StatusOption, hasAudit, list, useActiveJobsByCreator } from '@/components/creator/shared'

const SORTS = [
  { value: 'overall', label: 'Worst score first' },
  { value: '-overall', label: 'Best score first' },
  { value: '-subs', label: 'Most subscribers' },
  { value: 'opportunity', label: 'Biggest opportunity' },
  { value: 'updated', label: 'Recently updated' },
]
const DEFAULT_SORT = 'overall'

type View = 'cards' | 'table'

export default function Creators() {
  const qc = useQueryClient()
  const [params, setParams] = useSearchParams()
  const [view, setView] = useLocalState<View>('creators:view', 'cards')
  const [adding, setAdding] = useState(false)
  const [prepublish, setPrepublish] = useState(false)
  const [search, setSearch] = useState(() => params.get('q') ?? '')
  const [selected, setSelected] = useState<Set<number>>(new Set())
  const [removing, setRemoving] = useState<Creator[]>([])
  const [removeOpen, setRemoveOpen] = useState(false)
  const askRemove = (cs: Creator[]) => {
    setRemoving(cs)
    setRemoveOpen(true)
  }
  const debounced = useDebounced(search.trim(), 300)
  const status = params.get('status') ?? ''
  const sort = params.get('sort') || DEFAULT_SORT
  const jobs = useActiveJobsByCreator()

  const setParam = (k: string, v: string) =>
    setParams(
      (p) => {
        const n = new URLSearchParams(p)
        if (v) n.set(k, v)
        else n.delete(k)
        return n
      },
      { replace: true },
    )

  // keep the search in the URL (shareable, survives reloads)
  useEffect(() => {
    if ((params.get('q') ?? '') !== debounced) setParam('q', debounced)
  }, [debounced])

  // /creators?add=1 opens the add dialog (used by the command palette and dashboard)
  useEffect(() => {
    if (params.get('add') === '1') {
      setAdding(true)
      setParam('add', '')
    }
    if (params.get('prepublish') === '1') {
      setPrepublish(true)
      setParam('prepublish', '')
    }
  }, [params])

  const listParams: CreatorListParams = { tracked: true, q: debounced || undefined, status: status || undefined, sort }
  const q = useQuery({
    queryKey: ['creators', listParams],
    queryFn: () => api.creators(listParams),
    placeholderData: keepPreviousData,
  })
  const creators = list(q.data)
  const filtered = Boolean(debounced || status)

  // drop selections that are no longer visible
  useEffect(() => {
    setSelected((s) => {
      if (!s.size) return s
      const ids = new Set(creators.map((c) => c.id))
      const n = new Set([...s].filter((id) => ids.has(id)))
      return n.size === s.size ? s : n
    })
  }, [creators])

  const summary = useMemo(() => {
    const audited = creators.filter((c) => hasAudit(c) && (c.scores?.overall ?? 0) > 0)
    const avg = audited.length ? audited.reduce((a, c) => a + (c.scores?.overall ?? 0), 0) / audited.length : 0
    const issues = creators.reduce((a, c) => a + (c.scores?.issueCount ?? 0), 0)
    return { avg, issues, running: creators.filter((c) => jobs.has(c.id)).length }
  }, [creators, jobs])

  const selectedCreators = creators.filter((c) => selected.has(c.id))

  const bulkAudit = useMutation({
    mutationFn: (ids: number[]) => api.bulkCreators(ids, 'audit'),
    onSuccess: (r) => {
      const started = list(r?.jobs)
      started.forEach((j) => trackJob(j, { silent: started.length > 3 }))
      toast.success(`Started ${started.length} audit${started.length === 1 ? '' : 's'}`, { description: 'Progress shows on each creator.' })
      setSelected(new Set())
    },
    onError: (e: Error) => toast.error('Could not start the audits', { description: e.message }),
  })
  const bulkStatus = useMutation({
    mutationFn: ({ ids, status }: { ids: number[]; status: PipelineStatus }) => api.bulkCreators(ids, 'status', status),
    onSuccess: (_r, v) => {
      qc.invalidateQueries({ queryKey: ['creators'] })
      qc.invalidateQueries({ queryKey: ['leads'] })
      toast.success(`Moved ${v.ids.length} to ${STATUS[v.status].label}`)
      setSelected(new Set())
    },
    onError: (e: Error) => toast.error('Could not change the status', { description: e.message }),
  })

  const clearFilters = () => {
    setSearch('')
    setParams(new URLSearchParams(), { replace: true })
  }

  return (
    <div className="space-y-5">
      <PageHeader
        title={
          <span className="flex items-baseline gap-2.5">
            Creators
            {q.data && <span className="text-[18px] font-medium text-fg-3 tabular">{num(creators.length)}</span>}
          </span>
        }
        subtitle={
          creators.length
            ? `Your workspace${summary.avg ? ` · average score ${fmtScore(summary.avg)}` : ''} · ${num(summary.issues)} open issues${
                summary.running ? ` · ${summary.running} audit${summary.running === 1 ? '' : 's'} running` : ''
              }`
            : 'Clients and creators you optimize. Every channel is audited and scored 1-10 per element.'
        }
        actions={
          <>
            <a href={api.exportCsvUrl('workspace')} download>
              <Button variant="ghost" icon={<Download className="size-4" />}>
                Export CSV
              </Button>
            </a>
            <Link to="/radar">
              <Button variant="secondary" icon={<Radar className="size-4" />}>
                Find Greek creators
              </Button>
            </Link>
            <Button variant="secondary" onClick={() => setPrepublish(true)} icon={<EyeOff className="size-4" />}>
              Fix before publishing
            </Button>
            <Button variant="brand" onClick={() => setAdding(true)} icon={<Plus className="size-4" />}>
              Add creator
            </Button>
          </>
        }
      />

      <div className="flex flex-wrap items-center gap-2">
        <Input
          className="w-full sm:w-72"
          icon={<Search />}
          placeholder="Search name, @handle or channel id"
          aria-label="Search creators"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          onKeyDown={(e) => e.key === 'Escape' && setSearch('')}
          right={
            search ? (
              <IconButton size="sm" label="Clear search" onClick={() => setSearch('')}>
                <X className="size-3.5" />
              </IconButton>
            ) : undefined
          }
        />
        <Select
          className="w-44"
          ariaLabel="Filter by status"
          value={status || 'all'}
          onChange={(v) => setParam('status', v === 'all' ? '' : v)}
          options={[{ value: 'all', label: 'All statuses' }, ...PIPELINE.map((s) => ({ value: s.key, label: <StatusOption status={s.key} /> }))]}
        />
        <Select
          className="w-48"
          ariaLabel="Sort creators"
          value={sort}
          onChange={(v) => setParam('sort', v === DEFAULT_SORT ? '' : v)}
          options={SORTS}
        />
        {filtered && (
          <Button variant="ghost" size="sm" onClick={clearFilters} icon={<X className="size-3.5" />}>
            Clear
          </Button>
        )}
        <div className="ml-auto flex items-center gap-3">
          {q.isFetching && !q.isLoading && <Spinner />}
          <Segmented<View>
            value={view}
            onChange={setView}
            options={[
              { value: 'cards', label: 'Cards', icon: <LayoutGrid className="size-3.5" /> },
              { value: 'table', label: 'Table', icon: <Rows3 className="size-3.5" /> },
            ]}
          />
        </div>
      </div>

      {q.isLoading ? (
        view === 'cards' ? (
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
            {Array.from({ length: 8 }).map((_, i) => (
              <CreatorCardSkeleton key={i} />
            ))}
          </div>
        ) : (
          <CreatorTableSkeleton />
        )
      ) : q.error ? (
        <div className="card">
          <ErrorState error={q.error} onRetry={() => q.refetch()} />
        </div>
      ) : creators.length === 0 ? (
        <div className="card">
          {filtered ? (
            <EmptyState
              icon={<Search />}
              title="No creators match"
              description="Try another name or handle, or clear the status filter."
              action={
                <Button variant="secondary" onClick={clearFilters}>
                  Clear filters
                </Button>
              }
            />
          ) : (
            <EmptyState
              icon={<Users />}
              title="Your workspace is empty"
              description="Add the channels you work with. The studio audits titles, thumbnails, descriptions, tags and links, and keeps them scored every day."
              action={
                <div className="flex flex-wrap justify-center gap-2">
                  <Button variant="brand" onClick={() => setAdding(true)} icon={<Plus className="size-4" />}>
                    Add creator
                  </Button>
                  <Link to="/radar">
                    <Button variant="secondary" icon={<Radar className="size-4" />}>
                      Find Greek creators
                    </Button>
                  </Link>
                </div>
              }
            />
          )}
        </div>
      ) : view === 'cards' ? (
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
          {creators.map((c, i) => (
            <div
              key={c.id}
              className="flex animate-fade-in [animation-fill-mode:both] [&>*]:w-full"
              style={{ animationDelay: `${Math.min(i, 12) * 25}ms` }}
            >
              <CreatorCard creator={c} job={jobs.get(c.id)} onRemove={(x) => askRemove([x])} />
            </div>
          ))}
        </div>
      ) : (
        <CreatorTable creators={creators} selected={selected} onSelect={setSelected} onRemove={(x) => askRemove([x])} jobs={jobs} />
      )}

      <AnimatePresence>
        {view === 'table' && selected.size > 0 && (
          <motion.div
            initial={{ opacity: 0, y: 16 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: 16 }}
            transition={{ duration: 0.18 }}
            className="fixed bottom-6 left-1/2 z-40 flex -translate-x-1/2 items-center gap-1.5 rounded-2xl border border-line-strong bg-surface-2/95 p-1.5 pl-4 shadow-2xl backdrop-blur"
            role="toolbar"
            aria-label="Bulk actions"
          >
            <span className="mr-2 text-[13px] font-medium text-fg tabular">{selected.size} selected</span>
            <Button size="sm" variant="ghost" icon={<RefreshCw className="size-3.5" />} loading={bulkAudit.isPending} onClick={() => bulkAudit.mutate([...selected])}>
              Re-audit
            </Button>
            <Menu
              align="start"
              trigger={
                <Button size="sm" variant="ghost" icon={<Kanban className="size-3.5" />} iconRight={<ChevronDown className="size-3.5" />} loading={bulkStatus.isPending}>
                  Set status
                </Button>
              }
              items={PIPELINE.map((s) => ({
                label: <StatusOption status={s.key} />,
                onSelect: () => bulkStatus.mutate({ ids: [...selected], status: s.key }),
              }))}
            />
            <Button size="sm" variant="ghost" className="text-critical-text" icon={<Trash2 className="size-3.5" />} onClick={() => askRemove(selectedCreators)}>
              Remove
            </Button>
            <IconButton size="sm" label="Clear selection" onClick={() => setSelected(new Set())}>
              <X className="size-4" />
            </IconButton>
          </motion.div>
        )}
      </AnimatePresence>

      <RemoveCreatorsDialog
        creators={removing}
        open={removeOpen && removing.length > 0}
        onOpenChange={setRemoveOpen}
        onDone={() => setSelected(new Set())}
      />
      <AddCreatorDialog open={adding} onOpenChange={setAdding} />
      <PrepublishDialog open={prepublish} onOpenChange={setPrepublish} />
    </div>
  )
}
