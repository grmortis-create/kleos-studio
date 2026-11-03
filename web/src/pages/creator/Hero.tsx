import { useMemo, useState } from 'react'
import { AgreementButton } from '@/components/creator/AgreementDialog'
import { LinkButton } from '@/components/creator/LinkDialog'
import { useNavigate } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { ArrowRight, CalendarDays, ChevronDown, FileText, Globe, Languages, MonitorPlay, Play, RefreshCw, SlidersHorizontal, Tag, Trash2 } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, channelUrl, compact, date, num } from '@/lib/format'
import { ALL_ELEMENTS, ELEMENTS, PIPELINE, STATUS, contentCount } from '@/lib/meta'
import type { Creator, Element, Job, PipelineStatus } from '@/lib/types'
import { Avatar, Badge, Button, Card, IconButton, Menu, Select, Skeleton, Tooltip } from '@/components/ui'
import { BandBadge, Delta, ElementRow, ScoreRing } from '@/components/score'
import { ReauditDialog } from '@/components/domain'
import {
  ConfirmDialog,
  GOALS,
  GoalChips,
  IMPACT_WEIGHT,
  JobLine,
  LANGUAGE_LABEL,
  StatusOption,
  creatorScores,
  hasAudit,
  list,
  openReport,
  useCreatorJobs,
  useReaudit,
  validDate,
} from '@/components/creator/shared'
import { tabForElement, type GoToTab } from './common'

function HeroStat({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <div className="min-w-0" title={hint}>
      <div className="text-[11.5px] font-medium text-fg-3">{label}</div>
      <div className="mt-0.5 truncate text-[18px] font-semibold tracking-tight text-fg tabular">{value}</div>
    </div>
  )
}

/** Overall score change vs the snapshot closest to 30 days ago. */
function useScoreDelta(id: number) {
  const h = useQuery({ queryKey: ['creator-history', id], queryFn: () => api.creatorHistory(id), staleTime: 60_000 })
  return useMemo(() => {
    const snaps = list(h.data).filter((s) => s.overall > 0)
    if (snaps.length < 2) return null
    const last = snaps[snaps.length - 1]
    const target = new Date(last.at).getTime() - 30 * 86400_000
    let base = snaps[0]
    for (const s of snaps) if (new Date(s.at).getTime() <= target) base = s
    if (base === last) return null
    return { delta: last.overall - base.overall, since: base.at }
  }, [h.data])
}

function ScorePanel({ creator: c, job, onTab }: { creator: Creator; job?: Job; onTab: GoToTab }) {
  const reaudit = useReaudit()
  const delta = useScoreDelta(c.id)
  const scores = creatorScores(c)
  const overall = c.scores?.overall ?? 0
  const go = (e: Element) => {
    const t = tabForElement(e)
    onTab(t.tab, t.extra)
  }
  if (!hasAudit(c)) {
    return (
      <div className="flex h-full flex-col items-center justify-center rounded-2xl border border-dashed border-line-strong bg-surface/70 p-6 text-center backdrop-blur">
        {job ? (
          <>
            <ScoreRing value={0} size={96} stroke={8} label="" />
            <div className="mt-3 text-[14px] font-semibold text-fg">Audit in progress</div>
            <p className="mt-1 max-w-xs text-[12.5px] text-fg-3">Fetching videos, measuring thumbnails and scoring every element. This page fills in by itself.</p>
            <JobLine job={job} className="mt-4 w-full max-w-xs text-left" />
          </>
        ) : (
          <>
            <div className="text-[14px] font-semibold text-fg">Not audited yet</div>
            <p className="mt-1 max-w-xs text-[12.5px] text-fg-3">Run the first audit to rate titles, thumbnails, descriptions, tags, links and the channel page.</p>
            <Button className="mt-4" variant="brand" icon={<Play className="size-4" />} loading={reaudit.isPending} onClick={() => reaudit.mutate(c)}>
              Start audit
            </Button>
          </>
        )}
      </div>
    )
  }
  return (
    <div className="rounded-2xl border border-line bg-surface/75 p-4 backdrop-blur-md">
      <div className="flex items-center gap-4 px-1">
        <ScoreRing value={overall} size={104} stroke={9} />
        <div className="min-w-0">
          <div className="text-[12px] font-medium text-fg-3">Overall optimization</div>
          <BandBadge value={overall} className="mt-1 text-[14px]" />
          {delta && (
            <div className="mt-1 flex items-center gap-1.5 text-[11.5px] text-fg-3">
              <Delta value={delta.delta} /> since {date(delta.since, { day: 'numeric', month: 'short' })}
            </div>
          )}
          <div className="mt-1.5 text-[12px] text-fg-3">
            {num(c.scores?.videosAnalyzed ?? 0)} videos · {num(c.scores?.issueCount ?? 0)} issues
          </div>
        </div>
      </div>
      <div className="mt-3 space-y-0.5">
        {ALL_ELEMENTS.map((e) => (
          <ElementRow key={e} element={e} value={scores[e]} onClick={() => go(e)} />
        ))}
      </div>
    </div>
  )
}

/** What we fix for this creator + the single biggest win right now. */
function FocusRow({ creator: c, onTab }: { creator: Creator; onTab: GoToTab }) {
  const top = [...list(c.scores?.topIssues)].sort(
    (a, b) => (IMPACT_WEIGHT[b.impact] ?? 1) * (b.count / (b.total || 1)) - (IMPACT_WEIGHT[a.impact] ?? 1) * (a.count / (a.total || 1)),
  )[0]
  const hasGoals = GOALS.some((g) => c.goals?.[g.key])
  if (!top && !hasGoals) return null
  return (
    <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
      {hasGoals && (
        <div className="flex min-w-0 items-center gap-2">
          <span className="text-[11.5px] font-medium text-fg-3">Fixing</span>
          <GoalChips goals={c.goals} />
        </div>
      )}
      {top && (
        <button
          type="button"
          onClick={() => onTab('plan')}
          className="group flex min-w-0 items-center gap-2 rounded-lg border border-line bg-surface/60 px-2.5 py-1.5 text-left backdrop-blur transition-colors hover:border-line-strong"
        >
          <span className="text-[11.5px] font-medium text-fg-3">Biggest win</span>
          <span className="size-2 shrink-0 rounded-full" style={{ background: ELEMENTS[top.element]?.color ?? 'var(--fg-3)' }} />
          <span className="truncate text-[12.5px] font-medium text-fg">{top.label}</span>
          <span className="shrink-0 text-[11.5px] text-fg-3 tabular">
            {top.count}/{top.total}
          </span>
          <ArrowRight className="size-3.5 shrink-0 text-fg-3 transition-transform group-hover:translate-x-0.5" />
        </button>
      )}
    </div>
  )
}

export function CreatorHero({ creator: c, onTab }: { creator: Creator; onTab: GoToTab }) {
  const qc = useQueryClient()
  const nav = useNavigate()
  const jobs = useCreatorJobs(c.id)
  const auditJob = jobs.find((j) => j.type === 'audit') ?? jobs[0]
  const reaudit = useReaudit()
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [planOpen, setPlanOpen] = useState(false)

  const status = useMutation({
    mutationFn: (s: PipelineStatus) => api.patchCreator(c.id, { status: s }),
    onMutate: async (s) => {
      await qc.cancelQueries({ queryKey: ['creator', c.id] })
      const prev = qc.getQueryData<Creator>(['creator', c.id])
      if (prev) qc.setQueryData<Creator>(['creator', c.id], { ...prev, status: s })
      return { prev }
    },
    onError: (e: Error, _s, ctx) => {
      if (ctx?.prev) qc.setQueryData(['creator', c.id], ctx.prev)
      toast.error('Could not change the status', { description: e.message })
    },
    onSuccess: (res) => {
      if (res) qc.setQueryData(['creator', c.id], res)
      qc.invalidateQueries({ queryKey: ['creators'] })
      qc.invalidateQueries({ queryKey: ['leads'] })
      toast.success(`Status set to ${STATUS[res?.status as PipelineStatus]?.label ?? res?.status}`)
    },
  })

  const remove = useMutation({
    mutationFn: () => api.deleteCreator(c.id),
    onSuccess: () => {
      qc.removeQueries({ queryKey: ['creator', c.id] })
      qc.invalidateQueries({ queryKey: ['creators'] })
      qc.invalidateQueries({ queryKey: ['dashboard'] })
      toast.success(`Deleted ${c.title}`)
      nav('/creators')
    },
    onError: (e: Error) => toast.error('Could not delete', { description: e.message }),
  })

  const labels = list(c.labels)
  const lang = c.language ? (LANGUAGE_LABEL[c.language] ?? c.language) : ''
  const greek = c.greekRatio > 0 ? ` · ${Math.round(c.greekRatio * 100)}% Greek` : ''

  return (
    <Card className="relative overflow-hidden">
      <div aria-hidden className="pointer-events-none absolute inset-0">
        {c.bannerUrl ? (
          <img
            src={c.bannerUrl}
            alt=""
            referrerPolicy="no-referrer"
            className="absolute inset-0 size-full scale-125 object-cover opacity-50 blur-2xl saturate-150"
          />
        ) : (
          <>
            <div className="absolute -top-28 -left-16 size-96 rounded-full opacity-20 blur-3xl brand-bg" />
            <div className="absolute -right-24 -bottom-32 size-80 rounded-full bg-accent opacity-10 blur-3xl" />
          </>
        )}
        <div className="absolute inset-0 bg-linear-to-b from-[color-mix(in_oklab,var(--surface),transparent_50%)] via-[color-mix(in_oklab,var(--surface),transparent_18%)] to-surface" />
      </div>

      <div className="relative grid gap-6 p-6 xl:grid-cols-[minmax(0,1fr)_400px]">
        <div className="flex min-w-0 flex-col justify-between gap-5">
          <div className="flex min-w-0 items-start gap-4">
            <Avatar src={c.avatarUrl} name={c.title} size={84} ring={STATUS[c.status]?.color} className="mt-1" />
            <div className="min-w-0 flex-1">
              <h1 className="truncate text-[26px] leading-tight font-semibold tracking-[-0.015em] text-fg">{c.title}</h1>
              <div className="mt-1.5 flex flex-wrap items-center gap-x-3.5 gap-y-1 text-[13px] text-fg-3">
                <a href={channelUrl(c.channelId, c.handle)} target="_blank" rel="noreferrer" className="font-medium text-fg-2 hover:text-fg hover:underline">
                  {c.handle || c.channelId}
                </a>
                {c.country && (
                  <span className="inline-flex items-center gap-1">
                    <Globe className="size-3.5" />
                    {c.country}
                  </span>
                )}
                {lang && (
                  <span className="inline-flex items-center gap-1">
                    <Languages className="size-3.5" />
                    {lang}
                    {greek}
                  </span>
                )}
                {c.category && (
                  <span className="inline-flex items-center gap-1">
                    <Tag className="size-3.5" />
                    {c.category}
                  </span>
                )}
                {validDate(c.joinedAt) && (
                  <span className="inline-flex items-center gap-1">
                    <CalendarDays className="size-3.5" />
                    Since {date(c.joinedAt, { month: 'short', year: 'numeric' })}
                  </span>
                )}
              </div>
              {c.description && (
                <p className="mt-2.5 line-clamp-2 max-w-2xl text-[13px] leading-relaxed whitespace-pre-line text-fg-2" title={c.description}>
                  {c.description}
                </p>
              )}
              {labels.length > 0 && (
                <div className="mt-2.5 flex flex-wrap gap-1.5">
                  {labels.slice(0, 6).map((l) => (
                    <Badge key={l} tone="accent">
                      {l}
                    </Badge>
                  ))}
                  {labels.length > 6 && (
                    <Tooltip content={labels.slice(6).join(', ')}>
                      <span className="text-[11.5px] text-fg-3">+{labels.length - 6}</span>
                    </Tooltip>
                  )}
                </div>
              )}
            </div>
          </div>

          <div className="grid grid-cols-2 gap-4 rounded-xl border border-line bg-surface/60 px-4 py-3.5 backdrop-blur sm:grid-cols-4">
            <HeroStat label="Subscribers" value={compact(c.subscribers)} hint={num(c.subscribers)} />
            <HeroStat label="Total views" value={compact(c.totalViews)} hint={num(c.totalViews)} />
            <HeroStat label="Videos" value={compact(c.videoCount)} hint={`${num(c.videoCount)} public videos`} />
            <HeroStat
              label="Uploads / week"
              value={c.uploadsPerWeek > 0 ? c.uploadsPerWeek.toFixed(1) : '–'}
              hint={validDate(c.lastUploadAt) ? `Last upload ${ago(c.lastUploadAt)}` : undefined}
            />
          </div>

          <FocusRow creator={c} onTab={onTab} />

          <div className="flex flex-wrap items-center gap-2">
            <Select
              className="w-40"
              size="sm"
              ariaLabel="Pipeline status"
              value={c.status}
              disabled={status.isPending}
              onChange={(v) => v !== c.status && status.mutate(v as PipelineStatus)}
              options={PIPELINE.map((s) => ({ value: s.key, label: <StatusOption status={s.key} />, hint: s.description }))}
            />
            <Button
              size="sm"
              variant="primary"
              icon={<RefreshCw className={auditJob ? 'size-3.5 animate-spin' : 'size-3.5'} />}
              disabled={Boolean(auditJob)}
              loading={reaudit.isPending}
              onClick={() => reaudit.mutate(c)}
            >
              {auditJob ? 'Auditing…' : 'Re-audit'}
            </Button>
            <Tooltip content="Audit options: long videos, Shorts or both, and how many">
              <IconButton label="Audit options" size="sm" variant="secondary" disabled={Boolean(auditJob)} onClick={() => setPlanOpen(true)}>
                <SlidersHorizontal className="size-3.5" />
              </IconButton>
            </Tooltip>
            <Tooltip content="Agreement: what your agency may change on this channel">
              <span>
                <AgreementButton creator={c} />
              </span>
            </Tooltip>
            <LinkButton creator={c} />
            <Menu
              align="start"
              trigger={
                <Button size="sm" variant="secondary" icon={<FileText className="size-3.5" />} iconRight={<ChevronDown className="size-3.5" />}>
                  Report
                </Button>
              }
              items={[
                { label: 'Greek report', icon: <FileText />, onSelect: () => openReport(c.id, 'el') },
                { label: 'English report', icon: <FileText />, onSelect: () => openReport(c.id, 'en') },
              ]}
            />
            <a href={channelUrl(c.channelId, c.handle)} target="_blank" rel="noreferrer">
              <Button size="sm" variant="secondary" icon={<MonitorPlay className="size-3.5" />}>
                YouTube
              </Button>
            </a>
            <span className="ml-auto text-[12px] text-fg-3">{hasAudit(c) ? `Audited ${ago(c.lastAuditAt)} · ${contentCount(c.scores?.videosAnalyzed ?? 0, c.scores?.content)}` : ''}</span>
            <IconButton label="Delete creator" size="sm" variant="ghost" className="hover:text-critical-text" onClick={() => setConfirmDelete(true)}>
              <Trash2 className="size-4" />
            </IconButton>
          </div>
        </div>

        <ScorePanel creator={c} job={auditJob} onTab={onTab} />
      </div>

      {auditJob && hasAudit(c) && (
        <div className="relative border-t border-line bg-surface/70 px-6 py-3 backdrop-blur">
          <JobLine job={auditJob} />
        </div>
      )}

      <ReauditDialog
        creator={c}
        open={planOpen}
        onOpenChange={setPlanOpen}
        busy={reaudit.isPending}
        onStart={(plan) => reaudit.mutate({ ...c, plan }, { onSuccess: () => setPlanOpen(false) })}
      />
      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={setConfirmDelete}
        danger
        title={`Delete ${c.title}?`}
        confirmLabel="Delete permanently"
        loading={remove.isPending}
        onConfirm={() => remove.mutate()}
      >
        <p className="text-[13.5px] text-fg-2">
          Removes the channel, its {num(c.scores?.videosAnalyzed ?? 0)} analyzed videos, AI suggestions, notes and score history. This cannot be undone.
        </p>
        <p className="mt-2 text-[12.5px] text-fg-3">To keep the data but stop tracking, set the status to Paused or Lost instead.</p>
      </ConfirmDialog>
    </Card>
  )
}

export function HeroSkeleton() {
  return (
    <div className="card grid gap-6 p-6 xl:grid-cols-[minmax(0,1fr)_400px]">
      <div className="space-y-5">
        <div className="flex items-center gap-4">
          <Skeleton className="size-[84px] rounded-full" />
          <div className="flex-1 space-y-2">
            <Skeleton className="h-7 w-72" />
            <Skeleton className="h-4 w-96 max-w-full" />
          </div>
        </div>
        <Skeleton className="h-[72px]" />
        <Skeleton className="h-8 w-[420px] max-w-full" />
      </div>
      <Skeleton className="h-[300px] rounded-2xl" />
    </div>
  )
}
