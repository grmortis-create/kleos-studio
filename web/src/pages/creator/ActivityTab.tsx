import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import {
  Activity as ActivityIcon,
  ArrowRight,
  Check,
  CircleDot,
  CloudUpload,
  History,
  Kanban,
  Loader2,
  Mail,
  NotebookPen,
  Pencil,
  RefreshCw,
  Sparkles,
  Tags as TagsIcon,
  ThumbsDown,
  ThumbsUp,
  Wand2,
} from 'lucide-react'
import { api } from '@/lib/api'
import { ago, date, truncate } from '@/lib/format'
import { useDebounced } from '@/lib/hooks'
import { TASKS } from '@/lib/meta'
import type { Activity, Change, Creator, Suggestion, SuggestionStatus } from '@/lib/types'
import { Badge, Button, Card, CardBody, CardHeader, EmptyState, Field, IconButton, Segmented, Skeleton, TagInput, Textarea, Tooltip } from '@/components/ui'
import { Delta, ScorePill } from '@/components/score'
import { ProviderIcon } from '@/components/domain'
import { WordDiff } from '@/components/creator/FixLinksDialog'
import { list } from '@/components/creator/shared'
import type { TabProps } from './common'

/* ------------------------------------------------------------------ */
/* Notes (autosave)                                                    */
/* ------------------------------------------------------------------ */

type SaveState = 'idle' | 'typing' | 'saving' | 'saved' | 'error'

function NotesCard({ creator: c }: { creator: Creator }) {
  const qc = useQueryClient()
  const [notes, setNotes] = useState(c.notes ?? '')
  const [state, setState] = useState<SaveState>('idle')
  const saved = useRef(c.notes ?? '')
  const latest = useRef(notes)
  latest.current = notes
  const debounced = useDebounced(notes, 900)

  // adopt server changes (another teammate) while not editing
  useEffect(() => {
    const server = c.notes ?? ''
    if (server !== saved.current && latest.current === saved.current) {
      saved.current = server
      setNotes(server)
    }
  }, [c.notes])

  const persist = (value: string) => {
    setState('saving')
    return api
      .patchCreator(c.id, { notes: value })
      .then((res) => {
        saved.current = value
        if (res) qc.setQueryData<Creator>(['creator', c.id], (old) => (old ? { ...old, notes: res.notes } : res))
        setState(latest.current === value ? 'saved' : 'typing')
      })
      .catch((e: Error) => {
        setState('error')
        toast.error('Notes not saved', { description: e.message })
      })
  }

  useEffect(() => {
    if (debounced !== saved.current) persist(debounced)
  }, [debounced])

  // flush on leave
  useEffect(
    () => () => {
      if (latest.current !== saved.current) api.patchCreator(c.id, { notes: latest.current }).catch(() => {})
    },
    [c.id],
  )

  const indicator: Record<SaveState, ReactNode> = {
    idle: null,
    typing: <span className="text-fg-3">Editing…</span>,
    saving: (
      <span className="inline-flex items-center gap-1 text-fg-3">
        <Loader2 className="size-3 animate-spin" /> Saving
      </span>
    ),
    saved: (
      <span className="inline-flex items-center gap-1 text-good-text">
        <Check className="size-3" /> Saved
      </span>
    ),
    error: (
      <button type="button" className="text-critical-text hover:underline" onClick={() => persist(notes)}>
        Not saved · retry
      </button>
    ),
  }

  return (
    <Card>
      <CardHeader title="Notes" subtitle="Private to the team · saves automatically" icon={<NotebookPen className="size-4" />} actions={<span className="text-[12px]">{indicator[state]}</span>} />
      <CardBody>
        <Textarea
          aria-label="Notes"
          className="min-h-48"
          placeholder="Calls, agreements, what the creator likes and dislikes, next steps…"
          value={notes}
          onChange={(e) => {
            setNotes(e.target.value)
            setState('typing')
          }}
          onBlur={() => notes !== saved.current && persist(notes)}
        />
      </CardBody>
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* Labels + e-mails                                                    */
/* ------------------------------------------------------------------ */

const EMAIL_RE = /^[^@\s]+@[^@\s]+\.[^@\s]+$/

function ContactCard({ creator: c }: { creator: Creator }) {
  const qc = useQueryClient()
  const m = useMutation({
    mutationFn: (p: { labels?: string[]; emails?: string[] }) => api.patchCreator(c.id, p),
    onMutate: async (p) => {
      await qc.cancelQueries({ queryKey: ['creator', c.id] })
      const prev = qc.getQueryData<Creator>(['creator', c.id])
      if (prev) qc.setQueryData<Creator>(['creator', c.id], { ...prev, ...p })
      return { prev }
    },
    onError: (e: Error, _p, ctx) => {
      if (ctx?.prev) qc.setQueryData(['creator', c.id], ctx.prev)
      toast.error('Could not save', { description: e.message })
    },
    onSuccess: (res) => {
      if (res) qc.setQueryData(['creator', c.id], res)
      qc.invalidateQueries({ queryKey: ['creators'] })
    },
  })
  return (
    <Card>
      <CardHeader title="Labels and contact" icon={<TagsIcon className="size-4" />} />
      <CardBody className="space-y-4">
        <Field label="Labels" hint="Group creators (niche, contract, account manager…). Enter or comma to add.">
          <TagInput value={list(c.labels)} onChange={(labels) => m.mutate({ labels })} placeholder="Add a label" />
        </Field>
        <Field label="Contact e-mails" hint="Used for outreach and reports.">
          <TagInput
            value={list(c.emails)}
            placeholder="name@example.com"
            onChange={(emails) => {
              const bad = emails.filter((e) => !EMAIL_RE.test(e))
              if (bad.length) toast.error(`Not an e-mail: ${bad.join(', ')}`)
              m.mutate({ emails: emails.filter((e) => EMAIL_RE.test(e)) })
            }}
          />
        </Field>
        {list(c.emails).length > 0 && (
          <div className="flex flex-wrap gap-2">
            {list(c.emails).map((e) => (
              <a key={e} href={`mailto:${e}`} className="inline-flex items-center gap-1.5 text-[12.5px] text-accent hover:underline">
                <Mail className="size-3.5" />
                {e}
              </a>
            ))}
          </div>
        )}
      </CardBody>
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* AI suggestions                                                      */
/* ------------------------------------------------------------------ */

const STATUS_TONE: Record<SuggestionStatus, 'neutral' | 'accent' | 'good' | 'critical'> = {
  draft: 'neutral',
  approved: 'accent',
  applied: 'good',
  rejected: 'critical',
}

type SFilter = 'all' | SuggestionStatus

function SuggestionsCard({ creator: c, titles }: { creator: Creator; titles: Map<string, string> }) {
  const qc = useQueryClient()
  const key = ['suggestions', 'creator', c.id]
  const q = useQuery({ queryKey: key, queryFn: () => api.creatorSuggestions(c.id) })
  const [filter, setFilter] = useState<SFilter>('all')
  const all = useMemo(() => [...list(q.data)].sort((a, b) => b.createdAt.localeCompare(a.createdAt)), [q.data])
  const counts = useMemo(() => {
    const m: Record<string, number> = { all: all.length }
    for (const s of all) m[s.status] = (m[s.status] ?? 0) + 1
    return m
  }, [all])
  const rows = (filter === 'all' ? all : all.filter((s) => s.status === filter)).slice(0, 60)

  const patch = useMutation({
    mutationFn: ({ id, status }: { id: number; status: SuggestionStatus }) => api.patchSuggestion(id, { status }),
    onMutate: async ({ id, status }) => {
      await qc.cancelQueries({ queryKey: key })
      const prev = qc.getQueryData<Suggestion[]>(key)
      qc.setQueryData<Suggestion[]>(key, (old) => list(old).map((s) => (s.id === id ? { ...s, status } : s)))
      return { prev }
    },
    onError: (e: Error, _v, ctx) => {
      if (ctx?.prev) qc.setQueryData(key, ctx.prev)
      toast.error('Could not update the suggestion', { description: e.message })
    },
    onSuccess: (_r, v) => {
      toast.success(v.status === 'approved' ? 'Approved' : 'Rejected')
      qc.invalidateQueries({ queryKey: ['suggestions'] })
      qc.invalidateQueries({ queryKey: ['arena'] })
    },
  })

  return (
    <Card>
      <CardHeader
        title="AI suggestions"
        subtitle="Everything the models proposed for this creator"
        icon={<Sparkles className="size-4" />}
      />
      <CardBody className="p-0">
        {all.length > 0 && (
          <div className="px-5 pb-3">
            <Segmented<SFilter>
              size="sm"
              value={filter}
              onChange={setFilter}
              className="max-w-full overflow-x-auto"
              options={(['all', 'draft', 'approved', 'applied', 'rejected'] as SFilter[]).map((f) => ({
                value: f,
                label: (
                  <span className="capitalize">
                    {f} <span className="text-fg-3 tabular">{counts[f] ?? 0}</span>
                  </span>
                ),
              }))}
            />
          </div>
        )}
        {q.isLoading ? (
          <div className="space-y-2 px-5 pb-5">
            {Array.from({ length: 4 }).map((_, i) => (
              <Skeleton key={i} className="h-12" />
            ))}
          </div>
        ) : rows.length === 0 ? (
          <EmptyState
            className="py-10"
            icon={<Wand2 />}
            title={all.length ? 'Nothing in this filter' : 'No AI suggestions yet'}
            description={all.length ? undefined : 'Run "AI full optimization" from the Videos tab, or open a video in the optimizer.'}
          />
        ) : (
          <ul className="divide-y divide-[var(--line)] border-t border-line">
            {rows.map((s) => {
              const lift = s.scoreAfter && s.scoreBefore ? s.scoreAfter - s.scoreBefore : 0
              return (
                <li key={s.id} className="flex items-center gap-3 px-5 py-2.5">
                  <ProviderIcon provider={s.provider} />
                  <div className="min-w-0 flex-1">
                    <div className="flex min-w-0 items-center gap-2 text-[13px]">
                      <span className="shrink-0 font-medium text-fg">{TASKS[s.task]?.label ?? s.task}</span>
                      {s.videoId && (
                        <Link to={`/videos/${s.videoId}`} className="truncate text-fg-3 hover:text-fg hover:underline">
                          {truncate(titles.get(s.videoId) ?? s.videoId, 60)}
                        </Link>
                      )}
                    </div>
                    <div className="truncate text-[11.5px] text-fg-3">
                      {s.model || s.provider} · {s.mode} · {ago(s.createdAt)}
                    </div>
                  </div>
                  {s.scoreAfter > 0 && (
                    <span className="hidden items-center gap-1 sm:flex">
                      {s.scoreBefore > 0 && (
                        <>
                          <ScorePill value={s.scoreBefore} size="sm" />
                          <ArrowRight className="size-3 text-fg-3" />
                        </>
                      )}
                      <ScorePill value={s.scoreAfter} size="sm" />
                      {lift !== 0 && <Delta value={lift} />}
                    </span>
                  )}
                  <Badge tone={STATUS_TONE[s.status] ?? 'neutral'} className="capitalize">
                    {s.status}
                  </Badge>
                  <div className="flex w-[60px] justify-end gap-0.5">
                    {s.status !== 'applied' && (
                      <>
                        <IconButton
                          size="sm"
                          label="Approve"
                          active={s.status === 'approved'}
                          disabled={patch.isPending || s.status === 'approved'}
                          onClick={() => patch.mutate({ id: s.id, status: 'approved' })}
                        >
                          <ThumbsUp className="size-3.5" />
                        </IconButton>
                        <IconButton
                          size="sm"
                          label="Reject"
                          active={s.status === 'rejected'}
                          disabled={patch.isPending || s.status === 'rejected'}
                          onClick={() => patch.mutate({ id: s.id, status: 'rejected' })}
                        >
                          <ThumbsDown className="size-3.5" />
                        </IconButton>
                      </>
                    )}
                  </div>
                </li>
              )
            })}
          </ul>
        )}
      </CardBody>
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* Change history                                                      */
/* ------------------------------------------------------------------ */

function ChangeRow({ ch, title }: { ch: Change; title?: string }) {
  const [open, setOpen] = useState(false)
  const long = (ch.oldValue?.length ?? 0) > 90 || (ch.newValue?.length ?? 0) > 90 || ch.field === 'description'
  return (
    <li className="px-5 py-3">
      <div className="flex items-start gap-3">
        <span className="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-lg bg-surface-3 text-fg-2">
          {ch.published ? <CloudUpload className="size-3.5" /> : <Pencil className="size-3.5" />}
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[13px]">
            <Badge className="capitalize">{ch.field}</Badge>
            <Link to={`/videos/${ch.videoId}`} className="min-w-0 truncate font-medium text-fg hover:underline">
              {title ?? ch.videoId}
            </Link>
            {ch.published ? <Badge tone="good">Published</Badge> : <Badge tone="accent">Recorded</Badge>}
          </div>
          {!long ? (
            <div className="mt-1 text-[12.5px]">
              <span className="text-fg-3 line-through">{ch.oldValue || '(empty)'}</span>
              <ArrowRight className="mx-1.5 inline size-3 text-fg-3" />
              <span className="text-fg">{ch.newValue}</span>
            </div>
          ) : (
            <button type="button" className="mt-1 text-[12.5px] text-accent hover:underline" onClick={() => setOpen((v) => !v)}>
              {open ? 'Hide changes' : 'Show changes'}
            </button>
          )}
          {open && long && (
            <div className="mt-2 max-h-72 overflow-y-auto rounded-lg border border-line bg-surface-2 p-3">
              <WordDiff before={ch.oldValue ?? ''} after={ch.newValue ?? ''} />
            </div>
          )}
          <div className="mt-1 text-[11.5px] text-fg-3">
            {ch.user || 'Studio'} ·{' '}
            <Tooltip content={date(ch.at, { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' })}>
              <span>{ago(ch.at)}</span>
            </Tooltip>
          </div>
        </div>
      </div>
    </li>
  )
}

function ChangesCard({ creator: c, titles }: { creator: Creator; titles: Map<string, string> }) {
  const q = useQuery({ queryKey: ['creator-changes', c.id], queryFn: () => api.creatorChanges(c.id) })
  const [limit, setLimit] = useState(15)
  const rows = list(q.data)
  return (
    <Card>
      <CardHeader title="Change history" subtitle="Titles, descriptions, tags and thumbnails changed through the studio" icon={<History className="size-4" />} />
      <CardBody className="p-0">
        {q.isLoading ? (
          <div className="space-y-2 px-5 pb-5">
            <Skeleton className="h-14" />
            <Skeleton className="h-14" />
          </div>
        ) : rows.length === 0 ? (
          <EmptyState className="py-10" icon={<History />} title="No changes yet" description="Applied or published changes are logged here with before and after." />
        ) : (
          <>
            <ul className="divide-y divide-[var(--line)] border-t border-line">
              {rows.slice(0, limit).map((ch) => (
                <ChangeRow key={ch.id} ch={ch} title={titles.get(ch.videoId)} />
              ))}
            </ul>
            {rows.length > limit && (
              <div className="border-t border-line p-2 text-center">
                <Button size="sm" variant="ghost" onClick={() => setLimit((l) => l + 30)}>
                  Show more
                </Button>
              </div>
            )}
          </>
        )}
      </CardBody>
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* Activity feed                                                       */
/* ------------------------------------------------------------------ */

function kindIcon(kind: string) {
  const k = kind.toLowerCase()
  if (k.startsWith('audit') || k.includes('rescore')) return <RefreshCw />
  if (k.startsWith('ai') || k.includes('suggest')) return <Sparkles />
  if (k.includes('publish')) return <CloudUpload />
  if (k.startsWith('lead') || k.includes('status')) return <Kanban />
  if (k.includes('change') || k.includes('apply')) return <Pencil />
  return <CircleDot />
}

function ActivityFeed({ creator: c }: { creator: Creator }) {
  const q = useQuery({ queryKey: ['activity', { creatorId: c.id }], queryFn: () => api.activity({ creatorId: c.id, limit: 100 }) })
  const rows: Activity[] = list(q.data)
  return (
    <Card>
      <CardHeader title="Activity" subtitle="Everything the team and the studio did for this creator" icon={<ActivityIcon className="size-4" />} />
      <CardBody>
        {q.isLoading ? (
          <div className="space-y-3">
            {Array.from({ length: 5 }).map((_, i) => (
              <Skeleton key={i} className="h-9" />
            ))}
          </div>
        ) : rows.length === 0 ? (
          <p className="py-4 text-[13px] text-fg-3">Nothing yet.</p>
        ) : (
          <ol className="relative max-h-[460px] space-y-3.5 overflow-y-auto pr-1">
            {rows.map((a) => (
              <li key={a.id} className="flex gap-3">
                <span className="mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-md bg-surface-2 text-fg-3 [&>svg]:size-3.5">{kindIcon(a.kind)}</span>
                <div className="min-w-0">
                  <div className="text-[13px] text-fg-2">
                    {a.videoId ? (
                      <Link to={`/videos/${a.videoId}`} className="hover:text-fg hover:underline">
                        {a.message}
                      </Link>
                    ) : (
                      a.message
                    )}
                  </div>
                  <div className="text-[11.5px] text-fg-3">
                    {a.user || 'Studio'} · {ago(a.at)}
                  </div>
                </div>
              </li>
            ))}
          </ol>
        )}
      </CardBody>
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* Tab                                                                 */
/* ------------------------------------------------------------------ */

export function ActivityTab({ creator: c }: TabProps) {
  const videos = useQuery({ queryKey: ['creator-videos', c.id, 'newest', 'all'], queryFn: () => api.creatorVideos(c.id, { sort: 'newest' }) })
  const titles = useMemo(() => new Map(list(videos.data).map((v) => [v.id, v.title])), [videos.data])
  return (
    <div className="grid grid-cols-12 items-start gap-4">
      <div className="col-span-12 space-y-4 lg:col-span-5">
        <NotesCard creator={c} />
        <ContactCard creator={c} />
      </div>
      <div className="col-span-12 space-y-4 lg:col-span-7">
        <SuggestionsCard creator={c} titles={titles} />
        <ChangesCard creator={c} titles={titles} />
        <ActivityFeed creator={c} />
      </div>
    </div>
  )
}
