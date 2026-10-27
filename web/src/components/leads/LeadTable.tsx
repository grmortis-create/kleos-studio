// Dense, sortable creator table shared by Greek Radar results and the Leads
// table view: sticky header + sticky channel column, one colored cell per
// element, opportunity bar, weakest element, status select and row actions.
import { useMemo, useRef, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { ArrowDown, ArrowUp, ArrowUpDown, ArrowUpRight, BadgeCheck, Ellipsis, ExternalLink, PanelRight, RefreshCw, Trash2, UserPlus, Bookmark } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, channelUrl, cn, compact, pct } from '@/lib/format'
import { trackJob } from '@/lib/live'
import { ELEMENTS, PIPELINE } from '@/lib/meta'
import type { Creator, Niche, PipelineStatus, VideoElement } from '@/lib/types'
import { Avatar, Button, Checkbox, IconButton, Menu, Select, Skeleton, Tooltip } from '@/components/ui'
import { ScorePill } from '@/components/score'
import {
  ConfirmDialog,
  EmailIcon,
  LEAD_ELEMENTS,
  NicheTag,
  OpportunityBar,
  ScoreCell,
  STATUS_OPTIONS,
  WeakChip,
  elScore,
  hasEmail,
  overallOf,
  removeCachedCreators,
  statusLabel,
  topIssues,
  usePatchCreator,
  weakestOf,
} from './shared'

export type SortKey =
  | 'name'
  | 'subscribers'
  | 'niche'
  | 'greek'
  | 'overall'
  | VideoElement
  | 'opportunity'
  | 'weakest'
  | 'email'
  | 'status'
  | 'activity'

export interface SortState {
  key: SortKey
  dir: 'asc' | 'desc'
}

const STATUS_ORDER = Object.fromEntries(PIPELINE.map((s, i) => [s.key, i])) as Record<string, number>
const SCORE_KEYS = new Set<SortKey>(['overall', 'title', 'thumbnail', 'description', 'tags', 'links', 'weakest'])

function sortValue(c: Creator, key: SortKey): number | string {
  switch (key) {
    case 'name':
      return (c.title || '').toLocaleLowerCase('el')
    case 'subscribers':
      return c.subscribers || 0
    case 'niche':
      return c.category || '￿'
    case 'greek':
      return c.greekRatio || 0
    case 'overall':
      return overallOf(c)
    case 'opportunity':
      return c.opportunity || 0
    case 'weakest':
      return weakestOf(c)?.value ?? 0
    case 'email':
      return hasEmail(c) ? 1 : 0
    case 'status':
      return STATUS_ORDER[c.status] ?? 0
    case 'activity': {
      const t = Date.parse(c.updatedAt)
      return Number.isNaN(t) ? 0 : t
    }
    default:
      return elScore(c, key)
  }
}

/** Sort a copy; unscored values (0) always go last for score columns. */
export function sortCreators(rows: Creator[], s: SortState): Creator[] {
  const dir = s.dir === 'asc' ? 1 : -1
  const isScore = SCORE_KEYS.has(s.key)
  return [...rows].sort((a, b) => {
    const va = sortValue(a, s.key)
    const vb = sortValue(b, s.key)
    if (isScore) {
      const za = (va as number) <= 0
      const zb = (vb as number) <= 0
      if (za !== zb) return za ? 1 : -1
    }
    if (typeof va === 'string' && typeof vb === 'string') {
      const r = va.localeCompare(vb, 'el')
      if (r) return r * dir
    } else if (va !== vb) return ((va as number) - (vb as number)) * dir
    return (b.opportunity || 0) - (a.opportunity || 0)
  })
}

const DEFAULT_DIR: Partial<Record<SortKey, 'asc' | 'desc'>> = {
  name: 'asc',
  niche: 'asc',
  status: 'asc',
  overall: 'asc',
  title: 'asc',
  thumbnail: 'asc',
  description: 'asc',
  tags: 'asc',
  links: 'asc',
  weakest: 'asc',
}

export interface LeadTableColumns {
  niche?: boolean
  greek?: boolean
  status?: boolean
  activity?: boolean
}

export function LeadTable({
  rows,
  loading,
  sort,
  onSortChange,
  selected,
  onSelectedChange,
  onOpen,
  nicheMap,
  columns = { niche: true, greek: true, status: true },
  animateNew,
  empty,
  pageSize = 100,
  maxHeight = 'max-h-[min(72vh,920px)]',
}: {
  rows: Creator[]
  loading?: boolean
  sort: SortState
  onSortChange: (s: SortState) => void
  selected: Set<number>
  onSelectedChange: (s: Set<number>) => void
  onOpen: (c: Creator) => void
  nicheMap: Map<string, Niche>
  columns?: LeadTableColumns
  animateNew?: boolean
  empty?: ReactNode
  pageSize?: number
  maxHeight?: string
}) {
  const [limit, setLimit] = useState(pageSize)
  const sorted = useMemo(() => sortCreators(rows, sort), [rows, sort])
  const visible = sorted.slice(0, limit)
  const allSelected = rows.length > 0 && rows.every((r) => selected.has(r.id))
  const someSelected = !allSelected && rows.some((r) => selected.has(r.id))
  const lastClicked = useRef<number | null>(null)

  const toggleAll = (v: boolean) => onSelectedChange(v ? new Set(rows.map((r) => r.id)) : new Set())
  const toggleOne = (id: number, v: boolean, shift: boolean) => {
    const next = new Set(selected)
    if (shift && lastClicked.current !== null) {
      const ids = visible.map((r) => r.id)
      const a = ids.indexOf(lastClicked.current)
      const b = ids.indexOf(id)
      if (a >= 0 && b >= 0) {
        for (const x of ids.slice(Math.min(a, b), Math.max(a, b) + 1)) {
          if (v) next.add(x)
          else next.delete(x)
        }
      }
    } else if (v) next.add(id)
    else next.delete(id)
    lastClicked.current = id
    onSelectedChange(next)
  }

  const head = (key: SortKey, label: ReactNode, cls?: string, align: 'left' | 'center' | 'right' = 'left', title?: string) => {
    const active = sort.key === key
    return (
      <th
        scope="col"
        aria-sort={active ? (sort.dir === 'asc' ? 'ascending' : 'descending') : 'none'}
        className={cn('sticky top-0 z-20 border-b border-line bg-surface px-2 py-2.5 font-medium whitespace-nowrap', cls)}
      >
        <SortButton
          label={label}
          title={title}
          active={active}
          dir={sort.dir}
          align={align}
          onClick={() => onSortChange(active ? { key, dir: sort.dir === 'asc' ? 'desc' : 'asc' } : { key, dir: DEFAULT_DIR[key] ?? 'desc' })}
        />
      </th>
    )
  }

  if (loading) {
    return (
      <div className="space-y-2 p-4">
        {Array.from({ length: 8 }).map((_, i) => (
          <Skeleton key={i} className="h-12" />
        ))}
      </div>
    )
  }
  if (!rows.length) return <>{empty}</>

  return (
    <div>
      <div className={cn('overflow-auto', maxHeight)}>
        <table className="w-full min-w-[1180px] border-separate border-spacing-0 text-left text-[13px]">
          <thead>
            <tr>
              <th
                scope="col"
                aria-sort={sort.key === 'name' ? (sort.dir === 'asc' ? 'ascending' : 'descending') : 'none'}
                className="sticky top-0 left-0 z-30 min-w-[270px] border-b border-line bg-surface py-2.5 pr-2 pl-4 shadow-[inset_-1px_0_0_var(--line)]"
              >
                <div className="flex items-center gap-3">
                  <Checkbox checked={allSelected ? true : someSelected ? 'indeterminate' : false} onChange={toggleAll} />
                  <span className="sr-only">Select all</span>
                  <SortButton label="Channel" active={sort.key === 'name'} dir={sort.dir} onClick={() => onSortChange(sort.key === 'name' ? { key: 'name', dir: sort.dir === 'asc' ? 'desc' : 'asc' } : { key: 'name', dir: 'asc' })} />
                </div>
              </th>
              {head('subscribers', 'Subs', 'text-right', 'right')}
              {columns.niche && head('niche', 'Niche', 'min-w-[120px]')}
              {columns.greek && head('greek', 'Greek', 'text-right', 'right', 'Share of Greek text in titles and descriptions')}
              {head('overall', 'Overall')}
              {LEAD_ELEMENTS.map((el) => (
                <th
                  key={el}
                  scope="col"
                  aria-sort={sort.key === el ? (sort.dir === 'asc' ? 'ascending' : 'descending') : 'none'}
                  className="sticky top-0 z-20 border-b border-line bg-surface px-0.5 py-2.5 text-center"
                >
                  <ElementHead element={el} active={sort.key === el} dir={sort.dir} onClick={() => onSortChange(sort.key === el ? { key: el, dir: sort.dir === 'asc' ? 'desc' : 'asc' } : { key: el, dir: 'asc' })} />
                </th>
              ))}
              {head('opportunity', 'Opportunity', 'min-w-[120px]')}
              {head('weakest', 'Weakest · top issue', 'min-w-[220px]')}
              {head('email', 'Mail', 'text-center', 'center', 'Public contact e-mail')}
              {columns.status && head('status', 'Status', 'min-w-[140px]')}
              {columns.activity && head('activity', 'Activity', 'whitespace-nowrap')}
              <th scope="col" className="sticky top-0 z-20 border-b border-line bg-surface px-2 py-2.5 pr-4">
                <span className="sr-only">Actions</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {visible.map((c) => (
              <Row
                key={c.id}
                c={c}
                selected={selected.has(c.id)}
                onToggle={(v, shift) => toggleOne(c.id, v, shift)}
                onOpen={() => onOpen(c)}
                nicheMap={nicheMap}
                columns={columns}
                fresh={animateNew}
              />
            ))}
          </tbody>
        </table>
      </div>
      {sorted.length > limit && (
        <div className="flex items-center justify-center gap-3 border-t border-line py-3 text-[12.5px] text-fg-3">
          Showing {visible.length} of {sorted.length}
          <Button size="sm" variant="secondary" onClick={() => setLimit((l) => l + pageSize)}>
            Show {Math.min(pageSize, sorted.length - limit)} more
          </Button>
        </div>
      )}
    </div>
  )
}

function SortButton({
  label,
  title,
  active,
  dir,
  align = 'left',
  onClick,
}: {
  label: ReactNode
  title?: string
  active: boolean
  dir: 'asc' | 'desc'
  align?: 'left' | 'center' | 'right'
  onClick: () => void
}) {
  const Icon = active ? (dir === 'asc' ? ArrowUp : ArrowDown) : ArrowUpDown
  return (
    <button
      type="button"
      title={title}
      onClick={onClick}
      className={cn(
        'group/h inline-flex items-center gap-1 rounded-md px-1 py-0.5 text-[11.5px] tracking-[0.02em] uppercase transition-colors hover:text-fg',
        active ? 'text-fg' : 'text-fg-3',
        align === 'right' && 'flex-row-reverse',
        align === 'center' && 'justify-center',
      )}
    >
      {label}
      <Icon className={cn('size-3 shrink-0', active ? 'opacity-100' : 'opacity-0 group-hover/h:opacity-60')} />
    </button>
  )
}

function ElementHead({ element, active, dir, onClick }: { element: VideoElement; active: boolean; dir: 'asc' | 'desc'; onClick: () => void }) {
  const m = ELEMENTS[element]
  const Icon = m.icon
  return (
    <Tooltip content={`${m.label} score · ${m.hint}`}>
      <button
        type="button"
        onClick={onClick}
        className={cn(
          'inline-flex w-10 flex-col items-center gap-0.5 rounded-md py-0.5 text-[10.5px] font-medium tracking-[0.02em] uppercase transition-colors hover:text-fg',
          active ? 'text-fg' : 'text-fg-3',
        )}
      >
        <span className="flex items-center gap-0.5">
          <Icon className="size-3" style={{ color: m.color }} />
          {active && (dir === 'asc' ? <ArrowUp className="size-2.5" /> : <ArrowDown className="size-2.5" />)}
        </span>
        {m.short}
      </button>
    </Tooltip>
  )
}

function stop(e: { stopPropagation: () => void }) {
  e.stopPropagation()
}

function Row({
  c,
  selected,
  onToggle,
  onOpen,
  nicheMap,
  columns,
  fresh,
}: {
  c: Creator
  selected: boolean
  onToggle: (v: boolean, shift: boolean) => void
  onOpen: () => void
  nicheMap: Map<string, Niche>
  columns: LeadTableColumns
  fresh?: boolean
}) {
  const patch = usePatchCreator()
  const qc = useQueryClient()
  const [confirm, setConfirm] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const shift = useRef(false)
  const issue = topIssues(c)[0]
  const stickyBg = selected
    ? 'bg-[color-mix(in_oklab,var(--surface),var(--accent)_9%)]'
    : 'bg-surface group-hover:bg-[color-mix(in_oklab,var(--surface),var(--fg)_4%)]'
  const cell = 'border-b border-line px-2 py-2'

  const setStatus = (status: PipelineStatus) => {
    if (status === c.status) return
    const prev = c.status
    patch.mutate(
      { id: c.id, patch: { status } },
      {
        onSuccess: () =>
          toast.success(`${c.title} → ${statusLabel(status)}`, {
            description: status === 'client' ? 'Added to your workspace.' : undefined,
            action: { label: 'Undo', onClick: () => patch.mutate({ id: c.id, patch: { status: prev } }) },
          }),
        onError: (e) => toast.error('Could not change the status', { description: (e as Error).message }),
      },
    )
  }
  const addToWorkspace = (asClient: boolean) =>
    patch.mutate(
      { id: c.id, patch: asClient ? { tracked: true, status: 'client' } : { tracked: true } },
      {
        onSuccess: () => toast.success(asClient ? `${c.title} added to the workspace as a client` : `${c.title} is now tracked (still a ${statusLabel(c.status).toLowerCase()})`),
        onError: (e) => toast.error('Could not add to the workspace', { description: (e as Error).message }),
      },
    )
  const reaudit = async () => {
    try {
      const job = await api.auditCreator(c.id)
      trackJob(job, { success: `Re-audit of ${c.title} finished` })
      toast.info(`Re-auditing ${c.title}`)
    } catch (e) {
      toast.error('Could not start the audit', { description: (e as Error).message })
    }
  }
  const remove = async () => {
    setDeleting(true)
    try {
      await api.deleteCreator(c.id)
      removeCachedCreators(qc, [c.id])
      qc.invalidateQueries({ queryKey: ['leads'] })
      qc.invalidateQueries({ queryKey: ['creators'] })
      qc.invalidateQueries({ queryKey: ['dashboard'] })
      toast.success(`${c.title} deleted`)
      setConfirm(false)
    } catch (e) {
      toast.error('Could not delete', { description: (e as Error).message })
    } finally {
      setDeleting(false)
    }
  }

  return (
    <tr
      onClick={onOpen}
      className={cn('group cursor-pointer transition-colors', selected ? 'bg-[color-mix(in_oklab,var(--surface),var(--accent)_9%)]' : 'hover:bg-[color-mix(in_oklab,var(--surface),var(--fg)_4%)]', fresh && 'animate-fade-in')}
    >
      <td className={cn(cell, 'sticky left-0 z-10 max-w-[320px] min-w-[270px] pl-4 shadow-[inset_-1px_0_0_var(--line)]', stickyBg)}>
        <div className="flex min-w-0 items-center gap-3">
          <span
            onClick={stop}
            onPointerDown={(e) => {
              shift.current = e.shiftKey
            }}
            className="flex"
          >
            <Checkbox checked={selected} onChange={(v) => onToggle(v, shift.current)} />
          </span>
          <div className="flex min-w-0 items-center gap-2.5">
            <Avatar src={c.avatarUrl} name={c.title || '?'} size={32} />
            <div className="min-w-0">
              <div className="flex min-w-0 items-center gap-1.5">
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation()
                    onOpen()
                  }}
                  className="truncate text-left text-[13.5px] font-semibold text-fg hover:underline"
                >
                  {c.title || c.handle || c.channelId}
                </button>
                {c.tracked && (
                  <Tooltip content="In your workspace">
                    <BadgeCheck className="size-3.5 shrink-0 text-accent" aria-label="In workspace" />
                  </Tooltip>
                )}
              </div>
              <a
                href={channelUrl(c.channelId, c.handle)}
                target="_blank"
                rel="noreferrer"
                onClick={stop}
                className="inline-flex max-w-full items-center gap-1 truncate text-[12px] text-fg-3 hover:text-fg-2"
              >
                <span className="truncate">{c.handle || c.channelId}</span>
                <ExternalLink className="size-3 shrink-0 opacity-60" />
              </a>
            </div>
          </div>
        </div>
      </td>
      <td className={cn(cell, 'text-right font-medium tabular text-fg')}>
        {c.subscribers > 0 ? compact(c.subscribers) : <span className="text-fg-3" title="Subscriber count hidden">–</span>}
      </td>
      {columns.niche && (
        <td className={cn(cell, 'max-w-[150px]')}>
          <NicheTag id={c.category} map={nicheMap} />
        </td>
      )}
      {columns.greek && (
        <td className={cn(cell, 'text-right tabular text-fg-2')}>
          <span title={`${pct(c.greekRatio)} of the text is Greek`}>{c.greekRatio > 0 ? pct(c.greekRatio) : '–'}</span>
        </td>
      )}
      <td className={cell}>
        <ScorePill value={overallOf(c)} size="sm" />
      </td>
      {LEAD_ELEMENTS.map((el) => (
        <td key={el} className={cn(cell, 'px-0.5 text-center')}>
          <ScoreCell value={elScore(c, el)} element={el} />
        </td>
      ))}
      <td className={cell}>
        <OpportunityBar value={c.opportunity} className="w-[108px]" />
      </td>
      <td className={cn(cell, 'max-w-[260px]')}>
        <div className="flex min-w-0 flex-col items-start gap-1">
          <WeakChip creator={c} />
          {issue && (
            <Tooltip content={issue.fix ? <><b className="font-semibold">{issue.label}</b><br />{issue.fix}</> : issue.label}>
              <span className="block max-w-full truncate text-[12px] text-fg-3">{issue.label}</span>
            </Tooltip>
          )}
        </div>
      </td>
      <td className={cn(cell, 'text-center')}>
        <EmailIcon creator={c} />
      </td>
      {columns.status && (
        <td className={cell} onClick={stop}>
          <Select size="sm" value={c.status} onChange={(v) => setStatus(v as PipelineStatus)} options={STATUS_OPTIONS} className="w-[132px]" ariaLabel={`Status of ${c.title}`} />
        </td>
      )}
      {columns.activity && <td className={cn(cell, 'text-[12px] whitespace-nowrap text-fg-3')}>{ago(c.updatedAt)}</td>}
      <td className={cn(cell, 'pr-4')} onClick={stop}>
        <div className="flex items-center justify-end gap-0.5">
          {c.tracked ? (
            <Tooltip content="Already in your workspace">
              <span className="inline-flex size-7 items-center justify-center text-accent">
                <BadgeCheck className="size-4" />
              </span>
            </Tooltip>
          ) : (
            <Tooltip content="Add to workspace as a client">
              <IconButton size="sm" label="Add to workspace" onClick={() => addToWorkspace(true)}>
                <UserPlus className="size-4" />
              </IconButton>
            </Tooltip>
          )}
          <Tooltip content="Open full profile">
            <Link to={`/creators/${c.id}`} aria-label="Open full profile" className="inline-flex size-7 items-center justify-center rounded-lg text-fg-3 transition-colors hover:bg-surface-3 hover:text-fg">
              <ArrowUpRight className="size-4" />
            </Link>
          </Tooltip>
          <Menu
            trigger={
              <IconButton size="sm" label="More actions">
                <Ellipsis className="size-4" />
              </IconButton>
            }
            items={[
              { label: 'Open lead panel', icon: <PanelRight />, onSelect: onOpen },
              { label: 'Open on YouTube', icon: <ExternalLink />, href: channelUrl(c.channelId, c.handle) },
              { separator: true, label: '' },
              ...(!c.tracked ? [{ label: 'Track, keep as lead', icon: <Bookmark />, onSelect: () => addToWorkspace(false) }] : []),
              { label: 'Re-audit', icon: <RefreshCw />, onSelect: reaudit },
              { separator: true, label: '' },
              { label: 'Delete', icon: <Trash2 />, danger: true, onSelect: () => setConfirm(true) },
            ]}
          />
        </div>
        <ConfirmDialog
          open={confirm}
          onOpenChange={setConfirm}
          title={`Delete ${c.title}?`}
          description="The creator, its videos, scores and suggestions are removed from the studio."
          onConfirm={remove}
          loading={deleting}
        />
      </td>
    </tr>
  )
}
