import { useMemo, useState } from 'react'
import { useNavigate } from 'react-router'
import { ago, bandColor, cn, compact, score as fmtScore } from '@/lib/format'
import { ELEMENTS } from '@/lib/meta'
import type { Creator, Element, Job } from '@/lib/types'
import { Avatar, Checkbox, Progress, Skeleton, Tooltip } from '@/components/ui'
import { ScorePill } from '@/components/score'
import { CreatorMenu } from './CreatorCard'
import { SortTh, StatusBadge, hasAudit, sortRows, type SortState } from './shared'

type Key = 'creator' | 'status' | 'subs' | 'overall' | Element | 'videos' | 'issues' | 'audit'

const ELEMENT_COLS: Element[] = ['title', 'thumbnail', 'description', 'tags', 'links', 'channel']

function getter(k: Key): (c: Creator) => number | string {
  switch (k) {
    case 'creator':
      return (c) => c.title.toLowerCase()
    case 'status':
      return (c) => c.status
    case 'subs':
      return (c) => c.subscribers
    case 'overall':
      return (c) => c.scores?.overall || 0
    case 'videos':
      return (c) => c.scores?.videosAnalyzed ?? 0
    case 'issues':
      return (c) => c.scores?.issueCount ?? 0
    case 'audit':
      return (c) => (hasAudit(c) ? new Date(c.lastAuditAt as string).getTime() : 0)
    default:
      return (c) => c.scores?.[k] || 0
  }
}

/** Tinted score cell (number + band tint; "–" when not scored). */
function ScoreCell({ value, label }: { value: number; label: string }) {
  return (
    <Tooltip content={`${label}: ${fmtScore(value)}`}>
      <span
        className="inline-flex h-6 w-9 items-center justify-center rounded-md text-[12px] font-semibold tabular text-fg"
        style={{ background: value > 0 ? `color-mix(in oklab, ${bandColor(value)}, transparent 80%)` : 'var(--surface-3)' }}
      >
        {fmtScore(value)}
      </span>
    </Tooltip>
  )
}

export function CreatorTable({
  creators,
  selected,
  onSelect,
  onRemove,
  jobs,
}: {
  creators: Creator[]
  selected: Set<number>
  onSelect: (s: Set<number>) => void
  onRemove: (c: Creator) => void
  jobs: Map<number, Job>
}) {
  const nav = useNavigate()
  const [sort, setSort] = useState<SortState<Key> | null>(null)
  const rows = useMemo(() => (sort ? sortRows(creators, getter(sort.key), sort.dir) : creators), [creators, sort])
  const all = creators.length > 0 && creators.every((c) => selected.has(c.id))
  const some = !all && creators.some((c) => selected.has(c.id))
  const toggle = (id: number, v: boolean) => {
    const n = new Set(selected)
    if (v) n.add(id)
    else n.delete(id)
    onSelect(n)
  }
  const th = { sort, onSort: setSort }
  return (
    <div className="card overflow-hidden">
      <div className="overflow-x-auto">
        <table className="w-full min-w-[1120px] text-[13px]">
          <thead className="border-b border-line bg-surface-2/60 text-[12px]">
            <tr>
              <th className="w-10 py-2 pr-1 pl-4">
                <Checkbox
                  checked={all ? true : some ? 'indeterminate' : false}
                  onChange={(v) => onSelect(v ? new Set(creators.map((c) => c.id)) : new Set())}
                />
              </th>
              <SortTh k="creator" label="Creator" firstDir="asc" {...th} />
              <SortTh k="status" label="Status" firstDir="asc" {...th} />
              <SortTh k="subs" label="Subs" align="right" {...th} />
              <SortTh k="overall" label="Overall" align="center" firstDir="asc" {...th} />
              {ELEMENT_COLS.map((e) => (
                <SortTh key={e} k={e} label={ELEMENTS[e].short} align="center" firstDir="asc" title={`${ELEMENTS[e].label} score`} {...th} />
              ))}
              <SortTh k="videos" label="Videos" align="right" title="Videos analyzed" {...th} />
              <SortTh k="issues" label="Issues" align="right" {...th} />
              <SortTh k="audit" label="Last audit" align="right" {...th} />
              <th className="w-10" />
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--line)]">
            {rows.map((c) => {
              const job = jobs.get(c.id)
              const sel = selected.has(c.id)
              return (
                <tr
                  key={c.id}
                  onClick={() => nav(`/creators/${c.id}`)}
                  className={cn('cursor-pointer transition-colors hover:bg-surface-2/70', sel && 'bg-accent-soft/50 hover:bg-accent-soft/70')}
                >
                  <td className="py-2.5 pr-1 pl-4" onClick={(e) => e.stopPropagation()}>
                    <Checkbox checked={sel} onChange={(v) => toggle(c.id, v)} />
                  </td>
                  <td className="max-w-[280px] px-2 py-2.5">
                    <div className="flex min-w-0 items-center gap-2.5">
                      <Avatar src={c.avatarUrl} name={c.title} size={30} />
                      <div className="min-w-0 flex-1">
                        <div className="truncate font-medium text-fg">{c.title}</div>
                        {job ? (
                          <div className="mt-1 flex items-center gap-2">
                            <Progress value={job.progress} className="h-1 w-24" />
                            <span className="truncate text-[11px] text-fg-3">{job.message || 'Working…'}</span>
                          </div>
                        ) : (
                          <div className="truncate text-[11.5px] text-fg-3">{c.handle || c.channelId}</div>
                        )}
                      </div>
                    </div>
                  </td>
                  <td className="px-2 py-2.5">
                    <StatusBadge status={c.status} />
                  </td>
                  <td className="px-2 py-2.5 text-right tabular text-fg-2">{compact(c.subscribers)}</td>
                  <td className="px-2 py-2.5 text-center">
                    <ScorePill value={c.scores?.overall} size="sm" />
                  </td>
                  {ELEMENT_COLS.map((e) => (
                    <td key={e} className="px-1 py-2.5 text-center">
                      <ScoreCell value={c.scores?.[e] || 0} label={ELEMENTS[e].label} />
                    </td>
                  ))}
                  <td className="px-2 py-2.5 text-right tabular text-fg-2">{c.scores?.videosAnalyzed ?? 0}</td>
                  <td className="px-2 py-2.5 text-right tabular text-fg-2">{c.scores?.issueCount ?? 0}</td>
                  <td className="px-2 py-2.5 text-right whitespace-nowrap text-fg-3">{hasAudit(c) ? ago(c.lastAuditAt) : 'Never'}</td>
                  <td className="py-2.5 pr-3 pl-1">
                    <CreatorMenu creator={c} onRemove={onRemove} busy={Boolean(job)} />
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </div>
  )
}

export function CreatorTableSkeleton({ rows = 8 }: { rows?: number }) {
  return (
    <div className="card divide-y divide-[var(--line)] overflow-hidden">
      <div className="h-10 bg-surface-2/60" />
      {Array.from({ length: rows }).map((_, i) => (
        <div key={i} className="flex items-center gap-4 px-4 py-3">
          <Skeleton className="size-4" />
          <Skeleton className="size-[30px] rounded-full" />
          <Skeleton className="h-4 w-48" />
          <Skeleton className="ml-auto h-6 w-[420px]" />
        </div>
      ))}
    </div>
  )
}
