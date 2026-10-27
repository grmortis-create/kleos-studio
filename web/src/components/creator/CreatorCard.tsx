import type { KeyboardEvent, MouseEvent } from 'react'
import { useNavigate } from 'react-router'
import { AlertTriangle, CheckCircle2, ExternalLink, FileText, MonitorPlay, MoreHorizontal, RefreshCw, Trash2 } from 'lucide-react'
import { ago, channelUrl, cn, compact } from '@/lib/format'
import { ELEMENTS } from '@/lib/meta'
import type { Creator, Job } from '@/lib/types'
import { Avatar, Card, IconButton, Menu, Skeleton, Tooltip } from '@/components/ui'
import { BandBadge, ElementStrip, ScoreRing } from '@/components/score'
import { GoalChips, JobLine, StatusBadge, creatorScores, hasAudit, list, openReport, useReaudit } from './shared'

/** Actions menu shared by card and table rows. */
export function CreatorMenu({ creator: c, onRemove, busy }: { creator: Creator; onRemove: (c: Creator) => void; busy?: boolean }) {
  const reaudit = useReaudit()
  return (
    <div onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()}>
      <Menu
        trigger={
          <IconButton label={`Actions for ${c.title}`} size="sm">
            <MoreHorizontal className="size-4" />
          </IconButton>
        }
        items={[
          { label: busy ? 'Audit running…' : 'Re-audit', icon: <RefreshCw />, disabled: busy || reaudit.isPending, onSelect: () => reaudit.mutate(c) },
          { label: 'Open report (Greek)', icon: <FileText />, onSelect: () => openReport(c.id, 'el') },
          { label: 'Open report (English)', icon: <FileText />, onSelect: () => openReport(c.id, 'en') },
          { label: 'Open on YouTube', icon: <MonitorPlay />, href: channelUrl(c.channelId, c.handle) },
          { separator: true, label: '' },
          { label: 'Remove…', icon: <Trash2 />, danger: true, onSelect: () => onRemove(c) },
        ]}
      />
    </div>
  )
}

export function CreatorCard({ creator: c, job, onRemove }: { creator: Creator; job?: Job; onRemove: (c: Creator) => void }) {
  const nav = useNavigate()
  const audited = hasAudit(c)
  const overall = c.scores?.overall ?? 0
  const top = list(c.scores?.topIssues)[0]
  const open = () => nav(`/creators/${c.id}`)
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.target === e.currentTarget && (e.key === 'Enter' || e.key === ' ')) {
      e.preventDefault()
      open()
    }
  }
  const onClick = (e: MouseEvent<HTMLDivElement>) => {
    if (e.metaKey || e.ctrlKey) window.open(`/creators/${c.id}`, '_blank')
    else open()
  }
  return (
    <Card
      role="link"
      tabIndex={0}
      aria-label={`Open ${c.title}`}
      onClick={onClick}
      onKeyDown={onKey}
      className="group flex cursor-pointer flex-col gap-3.5 p-4 transition-[border-color,transform,box-shadow] duration-200 hover:-translate-y-0.5 hover:border-line-strong hover:shadow-[0_18px_40px_-22px_rgba(0,0,0,0.65)] focus-visible:border-accent"
    >
      <div className="flex items-start gap-3">
        <Avatar src={c.avatarUrl} name={c.title} size={42} />
        <div className="min-w-0 flex-1">
          <div className="truncate text-[14.5px] font-semibold text-fg">{c.title}</div>
          <div className="truncate text-[12px] text-fg-3">
            {c.handle || c.channelId} · {compact(c.subscribers)} subs
          </div>
        </div>
        <CreatorMenu creator={c} onRemove={onRemove} busy={Boolean(job)} />
      </div>

      <div className="flex items-center gap-4">
        <ScoreRing value={overall} size={66} stroke={6} label="" />
        <div className="min-w-0 flex-1 space-y-2">
          <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
            {audited ? <BandBadge value={overall} /> : <span className="text-[12px] text-fg-3">{job ? 'Auditing…' : 'Not audited'}</span>}
            <StatusBadge status={c.status} />
          </div>
          <ElementStrip scores={creatorScores(c)} />
        </div>
      </div>

      <GoalChips goals={c.goals} max={4} />

      {top ? (
        <div className="flex items-center gap-2 rounded-lg bg-surface-2 px-2.5 py-2 text-[12.5px]">
          <Tooltip content={`${ELEMENTS[top.element]?.label ?? 'Element'} · ${top.impact} impact`}>
            <span className="size-2 shrink-0 rounded-full" style={{ background: ELEMENTS[top.element]?.color ?? 'var(--fg-3)' }} />
          </Tooltip>
          <span className="min-w-0 flex-1 truncate text-fg-2">{top.label}</span>
          <span className="shrink-0 tabular text-fg-3">
            {top.count}/{top.total}
          </span>
        </div>
      ) : audited ? (
        <div className="flex items-center gap-2 rounded-lg bg-surface-2 px-2.5 py-2 text-[12.5px] text-fg-3">
          <CheckCircle2 className="size-3.5 text-good-text" />
          No recurring issues
        </div>
      ) : null}

      <div className="mt-auto border-t border-line pt-3">
        {job ? (
          <JobLine job={job} />
        ) : (
          <div className="flex items-center justify-between gap-2 text-[12px] text-fg-3">
            <span className={cn('flex items-center gap-1.5', !audited && 'text-fg-2')}>
              {!audited && <AlertTriangle className="size-3.5 text-[var(--warning)]" />}
              {audited ? `Audited ${ago(c.lastAuditAt)}` : 'Not audited yet'}
            </span>
            <span className="flex items-center gap-2 tabular">
              {c.scores?.videosAnalyzed ?? 0} videos
              <ExternalLink className="size-3 opacity-0 transition-opacity group-hover:opacity-100" />
            </span>
          </div>
        )}
      </div>
    </Card>
  )
}

export function CreatorCardSkeleton() {
  return (
    <div className="card space-y-4 p-4">
      <div className="flex items-center gap-3">
        <Skeleton className="size-[42px] rounded-full" />
        <div className="flex-1 space-y-1.5">
          <Skeleton className="h-4 w-2/3" />
          <Skeleton className="h-3 w-1/2" />
        </div>
      </div>
      <div className="flex items-center gap-4">
        <Skeleton className="size-[66px] rounded-full" />
        <div className="flex-1 space-y-2">
          <Skeleton className="h-4 w-1/2" />
          <Skeleton className="h-6 w-full" />
        </div>
      </div>
      <Skeleton className="h-8 w-full" />
      <Skeleton className="h-4 w-full" />
    </div>
  )
}
