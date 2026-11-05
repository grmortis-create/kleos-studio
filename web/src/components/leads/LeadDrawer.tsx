// Lead side panel: identity, scores, top issues with fixes, contact, pipeline
// status, autosaved notes and the outreach composer. Opens from a kanban card,
// a table row or a radar result.
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import { ArrowUpRight, BadgeCheck, Check, ExternalLink, Flame, Mail, NotebookPen, Send, UserPlus, PanelsTopLeft } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, channelUrl, compact, num, pct } from '@/lib/format'
import { useDebounced } from '@/lib/hooks'
import { ELEMENTS, PLATFORMS } from '@/lib/meta'
import type { Creator, PipelineStatus } from '@/lib/types'
import { Avatar, Badge, Button, CopyButton, ErrorState, Select, Sheet, Skeleton, Tabs, Textarea, Tooltip } from '@/components/ui'
import { BandBadge, ElementRow, ScoreRing } from '@/components/score'
import { truncateUrl } from '@/components/domain'
import { OutreachComposer } from './OutreachComposer'
import { PitchPagePanel } from '@/components/pitch/PitchPagePanel'
import {
  LEAD_ELEMENTS,
  NicheTag,
  OpportunityBar,
  STATUS_OPTIONS,
  WeakChip,
  elScore,
  emailsOf,
  isGoTimeSet,
  overallOf,
  statusLabel,
  topIssues,
  useNicheMap,
  usePatchCreator,
} from './shared'

export function LeadDrawer({
  creatorId,
  initial,
  onClose,
  defaultTab = 'overview',
}: {
  creatorId: number | null
  initial?: Creator
  onClose: () => void
  defaultTab?: 'overview' | 'outreach'
}) {
  const open = creatorId !== null
  const q = useQuery({
    queryKey: ['creator', creatorId],
    queryFn: () => api.creator(creatorId as number),
    enabled: open,
    placeholderData: initial && initial.id === creatorId ? initial : undefined,
  })
  const c = q.data && q.data.id === creatorId ? q.data : initial && initial.id === creatorId ? initial : undefined
  const [tab, setTab] = useState<string>(defaultTab)
  useEffect(() => {
    if (open) setTab(defaultTab)
  }, [creatorId, open, defaultTab])

  return (
    <Sheet
      open={open}
      onOpenChange={(v) => !v && onClose()}
      width="w-[min(700px,96vw)]"
      title={
        c ? (
          <span className="flex max-w-[min(560px,78vw)] min-w-0 items-center gap-3">
            <Avatar src={c.avatarUrl} name={c.title || '?'} size={44} />
            <span className="min-w-0">
              <span className="block truncate text-[17px] font-semibold text-fg">{c.title}</span>
              <a href={channelUrl(c.channelId, c.handle)} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-[12.5px] font-normal text-fg-3 hover:text-fg-2">
                {c.handle || c.channelId}
                <ExternalLink className="size-3" />
              </a>
            </span>
          </span>
        ) : (
          <span className="flex items-center gap-3">
            <Skeleton className="size-11 rounded-full" />
            <Skeleton className="h-5 w-48" />
          </span>
        )
      }
    >
      {!c && q.isError ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : !c ? (
        <DrawerSkeleton />
      ) : (
        <div className="space-y-5">
          <PipelineStrip c={c} />
          <Tabs
            value={tab}
            onChange={setTab}
            items={[
              { value: 'overview', label: 'Overview', icon: <Flame /> },
              { value: 'outreach', label: 'Outreach', icon: <Send /> },
              { value: 'page', label: 'Analysis page', icon: <PanelsTopLeft /> },
            ]}
          />
          {tab === 'overview' ? <Overview c={c} /> : tab === 'page' ? <PitchPagePanel creatorId={c.id} /> : <OutreachComposer creator={c} />}
        </div>
      )}
    </Sheet>
  )
}

function DrawerSkeleton() {
  return (
    <div className="space-y-4">
      <Skeleton className="h-16" />
      <Skeleton className="h-10" />
      <Skeleton className="h-44" />
      <Skeleton className="h-32" />
    </div>
  )
}

function PipelineStrip({ c }: { c: Creator }) {
  const patch = usePatchCreator()
  const nicheMap = useNicheMap()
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
  const stats: { label: string; value: ReactNode }[] = [
    { label: 'Subscribers', value: compact(c.subscribers) },
    { label: 'Videos', value: compact(c.videoCount) },
    { label: 'Median views', value: compact(c.medianViews) },
    { label: 'Greek', value: c.greekRatio > 0 ? pct(c.greekRatio) : '–' },
    { label: 'Uploads / week', value: c.uploadsPerWeek > 0 ? c.uploadsPerWeek.toFixed(1) : '–' },
    { label: 'Last upload', value: isGoTimeSet(c.lastUploadAt) ? ago(c.lastUploadAt) : '–' },
  ]
  return (
    <div className="space-y-4">
      <div className="grid grid-cols-3 gap-x-4 gap-y-3 rounded-xl border border-line bg-surface-2/60 p-3.5 sm:grid-cols-6">
        {stats.map((s) => (
          <div key={s.label} className="min-w-0">
            <div className="truncate text-[11px] font-medium text-fg-3">{s.label}</div>
            <div className="mt-0.5 truncate text-[14px] font-semibold tabular text-fg">{s.value}</div>
          </div>
        ))}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <Select value={c.status} onChange={(v) => setStatus(v as PipelineStatus)} options={STATUS_OPTIONS} className="w-[160px]" ariaLabel="Pipeline status" />
        {c.tracked ? (
          <Badge tone="accent" icon={<BadgeCheck />}>
            In workspace
          </Badge>
        ) : (
          <Button
            size="sm"
            variant="secondary"
            icon={<UserPlus className="size-3.5" />}
            onClick={() =>
              patch.mutate(
                { id: c.id, patch: { tracked: true, status: 'client' } },
                {
                  onSuccess: () => toast.success(`${c.title} added to the workspace as a client`),
                  onError: (e) => toast.error('Could not add to the workspace', { description: (e as Error).message }),
                },
              )
            }
          >
            Add to workspace
          </Button>
        )}
        {c.category && <NicheTag id={c.category} map={nicheMap} className="rounded-md bg-surface-3 px-2 py-1" />}
        <span className="flex-1" />
        <Link
          to={`/creators/${c.id}`}
          className="inline-flex h-8 items-center gap-1 rounded-lg px-2.5 text-[13px] font-medium text-accent transition-colors hover:bg-accent-soft"
        >
          Full profile
          <ArrowUpRight className="size-3.5" />
        </Link>
      </div>
    </div>
  )
}

function Overview({ c }: { c: Creator }) {
  const issues = topIssues(c).slice(0, 3)
  const overall = overallOf(c)
  return (
    <div className="space-y-6">
      <section className="grid gap-5 rounded-xl border border-line p-4 sm:grid-cols-[auto_1fr]">
        <div className="flex flex-col items-center gap-2">
          <ScoreRing value={overall} size={104} stroke={9} />
          <BandBadge value={overall} />
        </div>
        <div className="min-w-0">
          <div className="space-y-0.5">
            {LEAD_ELEMENTS.map((el) => (
              <ElementRow key={el} element={el} value={elScore(c, el)} />
            ))}
          </div>
          <div className="mt-3 grid grid-cols-[auto_1fr] items-center gap-x-3 gap-y-2 px-2">
            <span className="text-[12px] text-fg-3">Opportunity</span>
            <OpportunityBar value={c.opportunity} />
            <span className="text-[12px] text-fg-3">Weakest</span>
            <span>
              <WeakChip creator={c} />
            </span>
          </div>
          <div className="mt-3 px-2 text-[11.5px] text-fg-3">
            {num(c.scores?.videosAnalyzed ?? 0)} videos analyzed · audited {ago(c.lastAuditAt)} · {num(c.scores?.issueCount ?? 0)} open issues
          </div>
        </div>
      </section>

      <section>
        <SectionTitle>Top issues to pitch</SectionTitle>
        {issues.length === 0 ? (
          <p className="text-[13px] text-fg-3">No recurring issues found in the audited videos.</p>
        ) : (
          <ol className="space-y-2">
            {issues.map((is, i) => {
              const m = ELEMENTS[is.element] ?? ELEMENTS.title
              const share = is.total ? is.count / is.total : 0
              return (
                <li key={is.checkId || i} className="flex gap-3 rounded-xl border border-line bg-surface-2/60 p-3">
                  <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-surface-3 text-[12px] font-semibold text-fg-2">{i + 1}</span>
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="inline-flex items-center gap-1.5 text-[11.5px] font-medium text-fg-3">
                        <span className="size-2 rounded-full" style={{ background: m.color }} />
                        {m.label}
                      </span>
                      <Badge tone={is.impact === 'high' ? 'critical' : is.impact === 'medium' ? 'warning' : 'neutral'}>{is.impact} impact</Badge>
                      {is.total > 0 && (
                        <span className="text-[11.5px] text-fg-3 tabular">
                          {is.count} of {is.total} videos ({Math.round(share * 100)}%)
                        </span>
                      )}
                    </div>
                    <div className="mt-1 text-[13.5px] font-medium text-fg">{is.label}</div>
                    {is.fix && (
                      <div className="mt-1 text-[12.5px] text-fg-2">
                        <span className="font-medium text-accent">Fix · </span>
                        {is.fix}
                      </div>
                    )}
                  </div>
                </li>
              )
            })}
          </ol>
        )}
      </section>

      <Contact c={c} />

      <section>
        <SectionTitle icon={<NotebookPen className="size-3.5" />}>Notes</SectionTitle>
        <NotesEditor key={c.id} c={c} />
      </section>
    </div>
  )
}

function SectionTitle({ children, icon, right }: { children: ReactNode; icon?: ReactNode; right?: ReactNode }) {
  return (
    <div className="mb-2 flex items-center justify-between gap-2">
      <h3 className="flex items-center gap-1.5 text-[12px] font-semibold tracking-[0.04em] text-fg-3 uppercase">
        {icon}
        {children}
      </h3>
      {right}
    </div>
  )
}

function Contact({ c }: { c: Creator }) {
  const emails = emailsOf(c)
  const links = useMemo(() => {
    const seen = new Set<string>()
    const out: { platform: string; url: string; label?: string }[] = []
    const add = (platform: string, url: string, label?: string) => {
      if (!url || platform === 'email' || url.startsWith('mailto:')) return
      const k = url.replace(/\/+$/, '').toLowerCase()
      if (seen.has(k)) return
      seen.add(k)
      out.push({ platform, url, label })
    }
    for (const [p, u] of Object.entries(c.socials ?? {})) add(p, u)
    for (const l of c.links ?? []) if (l) add(l.platform, l.url, l.label)
    return out
  }, [c.socials, c.links])
  return (
    <section>
      <SectionTitle icon={<Mail className="size-3.5" />}>Contact</SectionTitle>
      <div className="space-y-3 rounded-xl border border-line p-3">
        {emails.length ? (
          <div className="space-y-1.5">
            {emails.map((e) => (
              <div key={e} className="flex items-center gap-2">
                <Mail className="size-4 shrink-0 text-good-text" />
                <a href={`mailto:${e}`} className="min-w-0 flex-1 truncate text-[13.5px] font-medium text-fg hover:underline">
                  {e}
                </a>
                <CopyButton text={e} size="xs" variant="ghost" />
              </div>
            ))}
          </div>
        ) : (
          <p className="text-[13px] text-fg-3">No public business e-mail. Reach out through their social profiles, or check the channel's About page (the e-mail there is behind a captcha).</p>
        )}
        {links.length > 0 && (
          <div className="flex flex-wrap gap-1.5 border-t border-line pt-3">
            {links.map((l) => {
              const meta = PLATFORMS[l.platform] ?? PLATFORMS.other
              return (
                <Tooltip key={l.url} content={l.url}>
                  <a
                    href={l.url}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex h-7 max-w-[240px] items-center gap-1.5 rounded-lg border border-line bg-surface-2 px-2 text-[12.5px] text-fg-2 transition-colors hover:border-line-strong hover:text-fg"
                  >
                    <span className="size-2 shrink-0 rounded-full" style={{ background: meta.color }} />
                    <span className="font-medium">{meta.label}</span>
                    <span className="truncate text-fg-3">{l.label || truncateUrl(l.url, 26)}</span>
                  </a>
                </Tooltip>
              )
            })}
          </div>
        )}
      </div>
    </section>
  )
}

/** Notes textarea that saves itself 800 ms after typing stops (and on close). */
function NotesEditor({ c }: { c: Creator }) {
  const patch = usePatchCreator()
  const [text, setText] = useState(c.notes ?? '')
  const [state, setState] = useState<'idle' | 'saving' | 'saved' | 'error'>('idle')
  const saved = useRef(c.notes ?? '')
  const latest = useRef(text)
  latest.current = text
  const debounced = useDebounced(text, 800)
  const mutate = patch.mutate

  useEffect(() => {
    if (debounced === saved.current) return
    setState('saving')
    const value = debounced
    mutate(
      { id: c.id, patch: { notes: value } },
      {
        onSuccess: () => {
          saved.current = value
          setState('saved')
        },
        onError: () => setState('error'),
      },
    )
  }, [debounced, c.id, mutate])

  // Flush unsaved text when the panel closes.
  useEffect(() => {
    const id = c.id
    return () => {
      if (latest.current !== saved.current) api.patchCreator(id, { notes: latest.current }).catch(() => {})
    }
  }, [c.id])

  return (
    <div className="relative">
      <Textarea
        value={text}
        onChange={(e) => {
          setText(e.target.value)
          if (state !== 'idle') setState('idle')
        }}
        placeholder="Call notes, who to contact, deal size, follow-up date…"
        className="min-h-28"
        aria-label="Notes"
      />
      <div className="pointer-events-none absolute right-3 bottom-2 flex items-center gap-1 text-[11.5px] text-fg-3" aria-live="polite">
        {state === 'saving' && 'Saving…'}
        {state === 'saved' && (
          <>
            <Check className="size-3 text-good-text" /> Saved
          </>
        )}
        {state === 'error' && <span className="text-critical-text">Not saved - keep typing to retry</span>}
      </div>
    </div>
  )
}
