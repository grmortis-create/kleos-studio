// Shared building blocks of the creator workspace and the creator profile:
// null-safe helpers, status / goal chips, live job lines, sortable table
// headers, confirm + remove dialogs and the re-audit action.
import { useMemo, useState, type ReactNode } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { ArrowDown, ArrowDownRight, ArrowUp, ArrowUpRight, ChevronsUpDown, Trash2, UserMinus } from 'lucide-react'
import { api } from '@/lib/api'
import { cn } from '@/lib/format'
import { trackJob, useJobs } from '@/lib/live'
import { ELEMENTS, STATUS } from '@/lib/meta'
import type { AuditContent, Creator, Element, FixGoals, Job, PipelineStatus, Video, VideoElement } from '@/lib/types'
import { Badge, Button, Dialog, Progress } from '@/components/ui'

/* ------------------------------------------------------------------ */
/* Null-safe helpers                                                   */
/* ------------------------------------------------------------------ */

/** Go nil slices arrive as null: always iterate through this. */
export function list<T>(x: T[] | null | undefined): T[] {
  return Array.isArray(x) ? x : []
}

/** True for a real timestamp (Go zero times are "0001-01-01…"). */
export function validDate(iso?: string | null): boolean {
  if (!iso) return false
  const d = new Date(iso)
  return !Number.isNaN(d.getTime()) && d.getFullYear() >= 2000
}

export function hasAudit(c: Pick<Creator, 'lastAuditAt'> | undefined | null): boolean {
  return Boolean(c && validDate(c.lastAuditAt))
}

export function median(values: number[]): number {
  const v = values.filter((x) => Number.isFinite(x)).sort((a, b) => a - b)
  if (!v.length) return 0
  const m = Math.floor(v.length / 2)
  return v.length % 2 ? v[m] : (v[m - 1] + v[m]) / 2
}

/** Channel-level element scores of a creator. */
export function creatorScores(c: Creator): Record<Element, number> {
  const s = c.scores
  return {
    title: s?.title ?? 0,
    thumbnail: s?.thumbnail ?? 0,
    description: s?.description ?? 0,
    tags: s?.tags ?? 0,
    links: s?.links ?? 0,
    channel: s?.channel ?? 0,
  }
}

/** Element scores of a video (unavailable elements read as 0 = "–"). */
export function videoScore(v: Pick<Video, 'scores'>, el: VideoElement): number {
  const e = v.scores?.[el]
  if (!e || e.available === false) return 0
  return e.score ?? 0
}

export function videoScores(v: Pick<Video, 'scores'>): Partial<Record<Element, number>> {
  return {
    title: videoScore(v, 'title'),
    thumbnail: videoScore(v, 'thumbnail'),
    description: videoScore(v, 'description'),
    tags: videoScore(v, 'tags'),
    links: videoScore(v, 'links'),
  }
}

export const LANGUAGE_LABEL: Record<string, string> = {
  el: 'Greek',
  en: 'English',
  mixed: 'Greek + English',
  other: 'Other language',
}

/* ------------------------------------------------------------------ */
/* Goals                                                               */
/* ------------------------------------------------------------------ */

export type GoalFlag = 'titles' | 'thumbnails' | 'descriptions' | 'tags' | 'links' | 'channel'

export const GOALS: { key: GoalFlag; element: Element; label: string }[] = [
  { key: 'titles', element: 'title', label: 'Titles' },
  { key: 'thumbnails', element: 'thumbnail', label: 'Thumbnails' },
  { key: 'descriptions', element: 'description', label: 'Descriptions' },
  { key: 'tags', element: 'tags', label: 'Tags' },
  { key: 'links', element: 'links', label: 'Links' },
  { key: 'channel', element: 'channel', label: 'Channel page' },
]

export const DEFAULT_GOALS: FixGoals = {
  titles: false,
  thumbnails: false,
  descriptions: false,
  tags: false,
  links: false,
  channel: false,
  priority: 'normal',
}

export const PRIORITY_TONE: Record<FixGoals['priority'], 'neutral' | 'info' | 'warning' | 'critical'> = {
  low: 'neutral',
  normal: 'info',
  high: 'warning',
  urgent: 'critical',
}

export function GoalChips({ goals, className, max = 6 }: { goals: FixGoals | null | undefined; className?: string; max?: number }) {
  const active = GOALS.filter((g) => goals?.[g.key])
  if (!active.length) return null
  const shown = active.slice(0, max)
  return (
    <div className={cn('flex flex-wrap items-center gap-1', className)}>
      {shown.map((g) => (
        <span
          key={g.key}
          className="inline-flex h-[22px] items-center gap-1.5 rounded-md border border-line bg-surface-2 px-1.5 text-[11.5px] font-medium text-fg-2"
        >
          <span className="size-1.5 rounded-full" style={{ background: ELEMENTS[g.element].color }} />
          {g.label}
        </span>
      ))}
      {active.length > shown.length && <span className="text-[11.5px] text-fg-3">+{active.length - shown.length}</span>}
      {goals && (goals.priority === 'high' || goals.priority === 'urgent') && (
        <Badge tone={PRIORITY_TONE[goals.priority]} className="capitalize">
          {goals.priority}
        </Badge>
      )}
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Status                                                              */
/* ------------------------------------------------------------------ */

export function StatusBadge({ status, className }: { status: PipelineStatus | string; className?: string }) {
  const m = STATUS[status as PipelineStatus]
  return (
    <Badge className={className} dot={m?.color ?? 'var(--fg-3)'}>
      {m?.label ?? status ?? 'Unknown'}
    </Badge>
  )
}

export function StatusOption({ status }: { status: PipelineStatus }) {
  const m = STATUS[status]
  return (
    <span className="inline-flex items-center gap-2">
      <span className="size-2 rounded-full" style={{ background: m.color }} />
      {m.label}
    </span>
  )
}

/* ------------------------------------------------------------------ */
/* Live jobs                                                           */
/* ------------------------------------------------------------------ */

const isActive = (j: Job) => j.status === 'queued' || j.status === 'running'

/** Running / queued jobs of a creator (newest first). */
export function useCreatorJobs(creatorId?: number, type?: string): Job[] {
  const jobs = useJobs()
  return useMemo(
    () => (creatorId ? jobs.filter((j) => j.creatorId === creatorId && isActive(j) && (!type || j.type === type)) : []),
    [jobs, creatorId, type],
  )
}

/** Map of creatorId -> its newest active job (for lists). */
export function useActiveJobsByCreator(): Map<number, Job> {
  const jobs = useJobs()
  return useMemo(() => {
    const m = new Map<number, Job>()
    for (const j of jobs) if (j.creatorId && isActive(j) && !m.has(j.creatorId)) m.set(j.creatorId, j)
    return m
  }, [jobs])
}

export function JobLine({ job, className, compact }: { job: Job; className?: string; compact?: boolean }) {
  const p = Math.max(0, Math.min(1, job.progress || 0))
  return (
    <div className={cn('min-w-0', className)} aria-live="polite">
      <div className="mb-1 flex items-center justify-between gap-2 text-[11.5px]">
        <span className="flex min-w-0 items-center gap-1.5 text-fg-2">
          <span className="size-1.5 shrink-0 animate-pulse-soft rounded-full bg-accent" />
          <span className="truncate">{job.message || (job.status === 'queued' ? 'Queued…' : 'Working…')}</span>
        </span>
        {!compact && <span className="shrink-0 tabular text-fg-3">{Math.round(p * 100)}%</span>}
      </div>
      <Progress value={job.status === 'queued' ? 0.02 : p} />
    </div>
  )
}

/** Start a (re-)audit of a creator and track the job. */
export function useReaudit() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (c: Pick<Creator, 'id' | 'title'> & { plan?: { maxVideos?: number; content?: AuditContent } }) => api.auditCreator(c.id, c.plan),
    onSuccess: (job, c) => {
      trackJob(job, { success: `Audit of ${c.title} finished` })
      toast.message(`Auditing ${c.title}`, { description: 'Progress shows live; the profile refreshes when it ends.' })
      qc.invalidateQueries({ queryKey: ['creator', c.id] })
    },
    onError: (e: Error) => toast.error('Could not start the audit', { description: e.message }),
  })
}

export function openReport(id: number, lang?: 'el' | 'en') {
  window.open(api.reportUrl(id, lang), '_blank', 'noopener')
}

/* ------------------------------------------------------------------ */
/* Performance (× channel median)                                      */
/* ------------------------------------------------------------------ */

export function Perf({ value, className }: { value: number | null | undefined; className?: string }) {
  if (!value || value <= 0) return <span className={cn('text-[12.5px] text-fg-3', className)}>–</span>
  const up = value >= 1.15
  const down = value <= 0.85
  const Icon = up ? ArrowUpRight : down ? ArrowDownRight : null
  return (
    <span
      className={cn(
        'inline-flex items-center gap-0.5 text-[12.5px] font-semibold tabular',
        up ? 'text-good-text' : down ? 'text-critical-text' : 'text-fg-2',
        className,
      )}
      title={`${value.toFixed(2)}× the channel median`}
    >
      {Icon && <Icon className="size-3.5" />}×{value >= 10 ? value.toFixed(0) : value.toFixed(1)}
    </span>
  )
}

/* ------------------------------------------------------------------ */
/* Sortable tables                                                     */
/* ------------------------------------------------------------------ */

export type SortDir = 'asc' | 'desc'
export interface SortState<K extends string> {
  key: K
  dir: SortDir
}

export function sortRows<T>(rows: T[], get: (r: T) => number | string, dir: SortDir): T[] {
  const m = dir === 'asc' ? 1 : -1
  return [...rows].sort((a, b) => {
    const x = get(a)
    const y = get(b)
    if (typeof x === 'number' && typeof y === 'number') return (x - y) * m
    return String(x).localeCompare(String(y), 'el') * m
  })
}

export function SortTh<K extends string>({
  k,
  label,
  sort,
  onSort,
  align = 'left',
  className,
  firstDir = 'desc',
  title,
}: {
  k: K
  label: ReactNode
  sort: SortState<K> | null
  onSort: (s: SortState<K> | null) => void
  align?: 'left' | 'right' | 'center'
  className?: string
  firstDir?: SortDir
  title?: string
}) {
  const active = sort?.key === k
  const next = (): SortState<K> | null => {
    if (!active) return { key: k, dir: firstDir }
    if (sort.dir === firstDir) return { key: k, dir: firstDir === 'asc' ? 'desc' : 'asc' }
    return null
  }
  const Icon = !active ? ChevronsUpDown : sort.dir === 'asc' ? ArrowUp : ArrowDown
  return (
    <th
      scope="col"
      aria-sort={active ? (sort.dir === 'asc' ? 'ascending' : 'descending') : 'none'}
      className={cn(
        'px-2 py-2 font-medium whitespace-nowrap',
        align === 'left' && 'text-left',
        align === 'right' && 'text-right',
        align === 'center' && 'text-center',
        className,
      )}
    >
      <button
        type="button"
        title={title}
        onClick={() => onSort(next())}
        className={cn(
          'inline-flex items-center gap-1 rounded transition-colors hover:text-fg',
          active ? 'text-fg' : 'text-fg-3',
          align === 'right' && 'flex-row-reverse',
        )}
      >
        {label}
        <Icon className={cn('size-3', !active && 'opacity-50')} />
      </button>
    </th>
  )
}

/* ------------------------------------------------------------------ */
/* Dialogs                                                             */
/* ------------------------------------------------------------------ */

export function ConfirmDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel = 'Confirm',
  danger,
  loading,
  onConfirm,
  children,
}: {
  open: boolean
  onOpenChange: (v: boolean) => void
  title: ReactNode
  description?: ReactNode
  confirmLabel?: string
  danger?: boolean
  loading?: boolean
  onConfirm: () => void
  children?: ReactNode
}) {
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="sm"
      title={title}
      description={description}
      footer={
        <>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant={danger ? 'danger' : 'primary'} loading={loading} onClick={onConfirm}>
            {confirmLabel}
          </Button>
        </>
      }
    >
      {children ?? <p className="text-[13.5px] text-fg-2">This cannot be undone.</p>}
    </Dialog>
  )
}

/**
 * Remove creators from the workspace: either untrack (keeps the audit, moves
 * them to the leads pool) or delete everything permanently.
 */
export function RemoveCreatorsDialog({
  creators,
  open,
  onOpenChange,
  onDone,
}: {
  creators: Pick<Creator, 'id' | 'title'>[]
  open: boolean
  onOpenChange: (v: boolean) => void
  onDone?: (action: 'untrack' | 'delete') => void
}) {
  const qc = useQueryClient()
  const [action, setAction] = useState<'untrack' | 'delete'>('untrack')
  const ids = creators.map((c) => c.id)
  const name = creators.length === 1 ? creators[0].title : `${creators.length} creators`
  const m = useMutation({
    mutationFn: (a: 'untrack' | 'delete') => api.bulkCreators(ids, a),
    onSuccess: (_r, a) => {
      qc.invalidateQueries({ queryKey: ['creators'] })
      qc.invalidateQueries({ queryKey: ['dashboard'] })
      qc.invalidateQueries({ queryKey: ['leads'] })
      for (const id of ids) qc.invalidateQueries({ queryKey: ['creator', id] })
      toast.success(a === 'delete' ? `Deleted ${name}` : `Moved ${name} out of the workspace`, {
        description: a === 'untrack' ? 'They stay available in the leads pipeline.' : undefined,
      })
      onOpenChange(false)
      onDone?.(a)
    },
    onError: (e: Error) => toast.error('Could not remove', { description: e.message }),
  })
  const opt = (value: 'untrack' | 'delete', icon: ReactNode, title: string, text: string) => (
    <button
      type="button"
      role="radio"
      aria-checked={action === value}
      onClick={() => setAction(value)}
      className={cn(
        'flex w-full items-start gap-3 rounded-xl border p-3.5 text-left transition-colors',
        action === value
          ? value === 'delete'
            ? 'border-critical/60 bg-[color-mix(in_oklab,var(--critical),transparent_92%)]'
            : 'border-accent bg-accent-soft'
          : 'border-line bg-surface-2 hover:border-line-strong',
      )}
    >
      <span className="mt-0.5 text-fg-2 [&>svg]:size-4">{icon}</span>
      <span>
        <span className="block text-[13.5px] font-medium text-fg">{title}</span>
        <span className="mt-0.5 block text-[12.5px] text-fg-3">{text}</span>
      </span>
    </button>
  )
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="sm"
      title={`Remove ${name}?`}
      description="Choose how to remove them from the workspace."
      footer={
        <>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant={action === 'delete' ? 'danger' : 'primary'} loading={m.isPending} onClick={() => m.mutate(action)}>
            {action === 'delete' ? 'Delete permanently' : 'Move to leads'}
          </Button>
        </>
      }
    >
      <div role="radiogroup" className="space-y-2">
        {opt('untrack', <UserMinus />, 'Move to leads', 'Stops tracking. The audit, notes and history are kept in the leads pipeline.')}
        {opt('delete', <Trash2 />, 'Delete permanently', 'Removes the channel, its videos, AI suggestions and history. This cannot be undone.')}
      </div>
    </Dialog>
  )
}

/* ------------------------------------------------------------------ */
/* Small layout pieces                                                 */
/* ------------------------------------------------------------------ */

/** Big number tile used inside tabs. */
export function MetricTile({ label, value, sub, icon, className }: { label: ReactNode; value: ReactNode; sub?: ReactNode; icon?: ReactNode; className?: string }) {
  return (
    <div className={cn('card p-4', className)}>
      <div className="flex items-center justify-between gap-2">
        <span className="text-[12.5px] font-medium text-fg-3">{label}</span>
        {icon && <span className="text-fg-3 [&>svg]:size-4">{icon}</span>}
      </div>
      <div className="mt-2 truncate text-[22px] leading-none font-semibold tracking-tight text-fg tabular">{value}</div>
      {sub && <div className="mt-2 truncate text-[12px] text-fg-3">{sub}</div>}
    </div>
  )
}

/** Element dot + label (compact, for lists). */
export function ElementTag({ element, className }: { element: Element; className?: string }) {
  const m = ELEMENTS[element] ?? ELEMENTS.title
  return (
    <span className={cn('inline-flex items-center gap-1.5 text-[11.5px] font-medium text-fg-3', className)}>
      <span className="size-2 rounded-full" style={{ background: m.color }} />
      {m.label}
    </span>
  )
}

export const IMPACT_TONE = { high: 'critical', medium: 'warning', low: 'neutral' } as const
export const IMPACT_WEIGHT = { high: 3, medium: 2, low: 1 } as const
