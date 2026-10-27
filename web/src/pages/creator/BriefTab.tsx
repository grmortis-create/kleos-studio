// Client brief: sample fixes for the weakest videos with scores before and
// after, an explanation of every improved check, and a shareable page.
import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import {
  ArrowRight,
  CheckCircle2,
  Copy,
  Download,
  ExternalLink,
  FileText,
  Lightbulb,
  Link2,
  Send,
  Sparkles,
  Trash2,
  Wand2,
  XCircle,
} from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn, compact, usd } from '@/lib/format'
import { useCopy } from '@/lib/hooks'
import { trackJob, useJob } from '@/lib/live'
import { ELEMENTS } from '@/lib/meta'
import type { AITarget, Brief, BriefItem, Element } from '@/lib/types'
import {
  Badge,
  Button,
  Card,
  CardBody,
  CardHeader,
  Dialog,
  EmptyState,
  ErrorState,
  Field,
  Menu,
  Progress,
  Segmented,
  Skeleton,
  Textarea,
} from '@/components/ui'
import { Delta, ElementLabel, ScoreBar, ScorePill, ScoreRing } from '@/components/score'
import { AITargetPicker, useDefaultTargets } from '@/components/domain'
import type { TabProps } from './common'

const ROW_KEYS: { key: string; label: string; element?: Element }[] = [
  { key: 'overall', label: 'Overall' },
  { key: 'title', label: 'Titles', element: 'title' },
  { key: 'description', label: 'Descriptions', element: 'description' },
  { key: 'tags', label: 'Tags', element: 'tags' },
  { key: 'links', label: 'Links', element: 'links' },
  { key: 'thumbnail', label: 'Thumbnails', element: 'thumbnail' },
]

function avg(items: BriefItem[], side: 'before' | 'after') {
  const ok = items.filter((i) => !i.error)
  if (!ok.length) return 0
  return ok.reduce((s, i) => s + (i[side].scores?.overall ?? 0), 0) / ok.length
}

/* ------------------------------------------------------------------ */
/* Create form                                                          */
/* ------------------------------------------------------------------ */

function CreateBrief({ creatorId, onCreated }: { creatorId: number; onCreated: (id: number) => void }) {
  const defaults = useDefaultTargets()
  const [targets, setTargets] = useState<AITarget[]>([])
  const [count, setCount] = useState<'2' | '3' | '4' | '5'>('3')
  const [lang, setLang] = useState<'auto' | 'el' | 'en'>('auto')
  const [instructions, setInstructions] = useState('')
  const [jobId, setJobId] = useState<string | null>(null)
  const job = useJob(jobId)
  const qc = useQueryClient()
  useEffect(() => {
    if (!targets.length && defaults.length) setTargets(defaults.slice(0, 1))
  }, [defaults, targets.length])

  const m = useMutation({
    mutationFn: () => api.createBrief(creatorId, { count: Number(count), target: targets[0], language: lang, instructions: instructions || undefined }),
    onSuccess: (r) => {
      setJobId(r.job.id)
      qc.invalidateQueries({ queryKey: ['briefs', creatorId] })
      onCreated(r.brief.id)
      trackJob(r.job, {
        success: 'Client brief ready',
        onDone: () => {
          qc.invalidateQueries({ queryKey: ['briefs', creatorId] })
          qc.invalidateQueries({ queryKey: ['brief', r.brief.id] })
        },
      })
    },
    onError: (e: Error) => toast.error('Could not start the brief', { description: e.message }),
  })
  const running = job && (job.status === 'queued' || job.status === 'running')

  return (
    <Card className="relative overflow-hidden">
      <div className="pointer-events-none absolute -top-20 -right-20 size-64 rounded-full opacity-20 blur-3xl brand-bg" />
      <CardHeader
        icon={<Sparkles className="size-4" />}
        title="Create a client brief"
        subtitle="The AI rewrites the weakest videos as a sample. The rubric scores them before and after and explains every fix. Nothing is published."
      />
      <CardBody className="relative space-y-4">
        <div className="grid gap-4">
          <Field label="Videos in the sample" hint="The weakest long-form videos are used.">
            <Segmented
              value={count}
              onChange={setCount}
              options={(['2', '3', '4', '5'] as const).map((v) => ({ value: v, label: v }))}
            />
          </Field>
          <Field label="Brief language" hint="Auto = the language of the channel.">
            <Segmented
              value={lang}
              onChange={setLang}
              options={[
                { value: 'auto', label: 'Auto' },
                { value: 'el', label: 'Ελληνικά' },
                { value: 'en', label: 'English' },
              ]}
            />
          </Field>
        </div>
        <Field label="AI model">
          <AITargetPicker value={targets} onChange={setTargets} multiple={false} />
        </Field>
        <Field label="Extra instructions (optional)">
          <Textarea
            className="min-h-16"
            value={instructions}
            onChange={(e) => setInstructions(e.target.value)}
            placeholder="e.g. keep the channel's playful tone, mention the brand name in every description"
          />
        </Field>
        <div className="flex flex-wrap items-center gap-3">
          <Button
            variant="brand"
            icon={<Wand2 className="size-4" />}
            loading={m.isPending}
            disabled={!targets.length || Boolean(running)}
            onClick={() => m.mutate()}
          >
            Create brief
          </Button>
          {running && (
            <div className="min-w-64 flex-1">
              <div className="mb-1 flex justify-between text-[12px] text-fg-3">
                <span>{job?.message}</span>
                <span className="tabular">{Math.round((job?.progress ?? 0) * 100)}%</span>
              </div>
              <Progress value={job?.progress ?? 0} />
            </div>
          )}
          {!running && <span className="text-[12px] text-fg-3">About 10-40 seconds per video, depending on the model.</span>}
        </div>
      </CardBody>
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* Brief detail                                                         */
/* ------------------------------------------------------------------ */

function StatusIcon({ status }: { status: string }) {
  if (status === 'pass') return <CheckCircle2 className="size-3.5 text-good-text" />
  if (status === 'warn') return <span className="inline-block size-3.5 rounded-full border-2 border-[var(--warning)]" />
  return <XCircle className="size-3.5 text-critical-text" />
}

function ItemCard({ item, index }: { item: BriefItem; index: number }) {
  const before = item.before.scores?.overall ?? 0
  const after = item.after.scores?.overall ?? 0
  const fixes = item.improvements ?? []
  if (item.error) {
    return (
      <Card className="p-5">
        <div className="flex items-center gap-3">
          <img src={item.thumbnailUrl} alt="" className="h-14 w-24 rounded-lg object-cover" referrerPolicy="no-referrer" />
          <div className="min-w-0">
            <div className="truncate text-[14px] font-medium text-fg">{item.before.title}</div>
            <div className="text-[12.5px] text-critical-text">The AI could not rewrite this video: {item.error}</div>
          </div>
        </div>
      </Card>
    )
  }
  return (
    <Card className="overflow-hidden">
      <div className="flex flex-wrap items-center gap-4 border-b border-line px-5 py-4">
        <img src={item.thumbnailUrl} alt="" className="h-[68px] w-[120px] rounded-lg object-cover" referrerPolicy="no-referrer" />
        <div className="min-w-0 flex-1">
          <div className="text-[11.5px] font-semibold tracking-wide text-fg-3 uppercase">
            Video {index + 1} · {compact(item.views)} views
          </div>
          <div className="mt-0.5 truncate text-[14px] font-medium text-fg-2">{item.before.title}</div>
        </div>
        <div className="flex items-center gap-3">
          <ScoreRing value={before} size={58} stroke={6} label="" />
          <ArrowRight className="size-4 text-fg-3" />
          <ScoreRing value={after} size={58} stroke={6} label="" />
          <Delta value={after - before} className="text-[14px]" />
        </div>
        <Link to={`/videos/${item.videoId}`}>
          <Button size="sm" variant="secondary" iconRight={<ArrowRight className="size-3.5" />}>
            Open in optimizer
          </Button>
        </Link>
      </div>

      <div className="grid gap-px bg-[var(--line)] md:grid-cols-2">
        <div className="space-y-3 bg-surface p-5">
          <div className="text-[11px] font-semibold tracking-[0.08em] text-fg-3 uppercase">Before</div>
          <div className="text-[15px] font-semibold text-fg">{item.before.title}</div>
          <p className="line-clamp-6 text-[13px] whitespace-pre-line text-fg-3">{item.before.description || '(empty description)'}</p>
          <div className="flex flex-wrap gap-1">
            {(item.before.tags ?? []).slice(0, 12).map((t) => (
              <span key={t} className="rounded-md bg-surface-3 px-1.5 py-0.5 text-[11.5px] text-fg-3">
                {t}
              </span>
            ))}
            {!(item.before.tags ?? []).length && <span className="text-[12px] text-fg-3">No tags</span>}
          </div>
        </div>
        <div className="space-y-3 bg-[color-mix(in_oklab,var(--surface),var(--accent)_5%)] p-5">
          <div className="text-[11px] font-semibold tracking-[0.08em] text-accent uppercase">After</div>
          <div className="text-[15px] font-semibold text-fg">{item.after.title}</div>
          <p className="line-clamp-6 text-[13px] whitespace-pre-line text-fg-2">{item.after.description}</p>
          <div className="flex flex-wrap gap-1">
            {(item.after.tags ?? []).slice(0, 16).map((t) => (
              <span key={t} className="rounded-md bg-accent-soft px-1.5 py-0.5 text-[11.5px] text-accent">
                {t}
              </span>
            ))}
          </div>
        </div>
      </div>

      <div className="grid gap-5 p-5 lg:grid-cols-[1fr_1.2fr]">
        <div className="space-y-2">
          <div className="text-[12.5px] font-semibold text-fg-2">Score per element</div>
          {ROW_KEYS.filter((r) => r.element && r.element !== 'thumbnail').map((r) => {
            const b = item.before.scores?.[r.key] ?? 0
            const a = item.after.scores?.[r.key] ?? 0
            if (!b) return null
            return (
              <div key={r.key} className="grid grid-cols-[110px_1fr_auto] items-center gap-3">
                <ElementLabel element={r.element!} />
                <div className="space-y-1">
                  <ScoreBar value={b} height={5} />
                  <ScoreBar value={a} height={5} />
                </div>
                <span className="w-20 text-right text-[12.5px] tabular text-fg-2">
                  {b.toFixed(1)} → <b className="text-fg">{a.toFixed(1)}</b>
                </span>
              </div>
            )
          })}
          {(item.altTitles ?? []).length > 0 && (
            <div className="pt-3">
              <div className="mb-1.5 text-[12.5px] font-semibold text-fg-2">Other strong titles</div>
              {(item.altTitles ?? []).map((t) => (
                <div key={t.text} className="flex items-center justify-between gap-2 py-1 text-[13px] text-fg-2">
                  <span className="min-w-0 truncate">{t.text}</span>
                  <ScorePill value={t.score} size="sm" />
                </div>
              ))}
            </div>
          )}
        </div>
        <div>
          <div className="mb-1.5 text-[12.5px] font-semibold text-fg-2">What we fixed · {fixes.length}</div>
          {fixes.length === 0 && <p className="text-[13px] text-fg-3">No rubric check changed status.</p>}
          <ul className="divide-y divide-[var(--line)]">
            {fixes.slice(0, 8).map((f) => (
              <li key={f.checkId} className="py-2">
                <div className="flex items-center gap-2">
                  <span className="flex items-center gap-1">
                    <StatusIcon status={f.before} />
                    <ArrowRight className="size-3 text-fg-3" />
                    <StatusIcon status={f.after} />
                  </span>
                  <span className="text-[13px] font-medium text-fg">{f.label}</span>
                  <span className="text-[11px] text-fg-3">{ELEMENTS[f.element]?.label}</span>
                  {f.impact === 'high' && <Badge tone="accent">high impact</Badge>}
                </div>
                {f.detail && <div className="mt-0.5 pl-[52px] text-[12px] text-fg-3">Before: {f.detail}</div>}
              </li>
            ))}
          </ul>
          {item.thumbnail && (item.thumbnail.concept || item.thumbnail.textOverlay) && (
            <div className="mt-3 rounded-xl border border-line bg-surface-2 p-3">
              <div className="flex items-center gap-1.5 text-[12.5px] font-semibold text-fg-2">
                <Lightbulb className="size-3.5 text-[var(--warning)]" /> Thumbnail concept
                {item.thumbnail.textOverlay && <span className="font-normal text-fg-3">· text: “{item.thumbnail.textOverlay}”</span>}
              </div>
              {item.thumbnail.concept && <p className="mt-1 text-[12.5px] text-fg-3">{item.thumbnail.concept}</p>}
            </div>
          )}
          {item.rationale && <p className="mt-3 text-[12.5px] text-fg-3">{item.rationale}</p>}
        </div>
      </div>
    </Card>
  )
}

function BriefDetail({ id, onDeleted }: { id: number; onDeleted: () => void }) {
  const q = useQuery({ queryKey: ['brief', id], queryFn: () => api.brief(id), refetchInterval: (qq) => (qq.state.data?.status === 'running' ? 3000 : false) })
  const job = useJob(q.data?.jobId)
  const [copied, copy] = useCopy()
  const [confirm, setConfirm] = useState(false)
  const [relinking, setRelinking] = useState(false)
  const qc = useQueryClient()
  if (q.isLoading) return <Skeleton className="h-96" />
  if (q.error) return <ErrorState error={q.error} onRetry={() => q.refetch()} />
  const b = q.data as Brief
  const items = b.items ?? []
  if (b.status === 'running' || b.status === 'queued') {
    return (
      <Card className="p-8">
        <div className="mx-auto max-w-md text-center">
          <Wand2 className="mx-auto size-8 animate-pulse-soft text-accent" />
          <div className="mt-3 text-[15px] font-semibold text-fg">Writing the sample fixes…</div>
          <p className="mt-1 text-[13px] text-fg-3">{job?.message ?? 'The AI rewrites each video, then the rubric scores it.'}</p>
          <Progress value={job?.progress ?? 0.05} className="mt-4" />
        </div>
      </Card>
    )
  }
  if (b.status === 'error' || b.status === 'canceled') {
    return <ErrorState error={new Error(b.status === 'canceled' ? 'This brief was canceled.' : items[0]?.error || 'The brief failed.')} />
  }
  const sb = avg(items, 'before')
  const sa = avg(items, 'after')
  const cb = b.channelBefore ?? {}
  const ca = b.channelAfter ?? {}
  return (
    <div className="space-y-4">
      <Card>
        <div className="flex flex-wrap items-center gap-6 p-6">
          <div className="flex items-center gap-3">
            <div className="text-center">
              <div className="mb-1 text-[11px] font-semibold tracking-wide text-fg-3 uppercase">Now</div>
              <ScoreRing value={sb} size={96} stroke={9} />
            </div>
            <ArrowRight className="size-5 text-fg-3" />
            <div className="text-center">
              <div className="mb-1 text-[11px] font-semibold tracking-wide text-accent uppercase">After</div>
              <ScoreRing value={sa} size={96} stroke={9} />
            </div>
          </div>
          <div className="min-w-64 flex-1">
            <div className="flex items-center gap-2">
              <h3 className="text-[16px] font-semibold text-fg">{b.title}</h3>
              <Badge tone="info">{b.language === 'el' ? 'Ελληνικά' : 'English'}</Badge>
            </div>
            <p className="mt-1.5 text-[13.5px] text-fg-2">{b.summary}</p>
            <div className="mt-2 text-[12px] text-fg-3">
              {b.provider}
              {b.model ? ` · ${b.model}` : ''} · {usd(b.costUsd)} · {ago(b.createdAt)} by {b.createdBy}
            </div>
          </div>
          <div className="flex flex-wrap gap-2">
            <Menu
              trigger={
                <Button variant="brand" icon={<Send className="size-4" />}>
                  Open client brief
                </Button>
              }
              items={[
                { label: 'Ελληνικά', icon: <ExternalLink />, onSelect: () => window.open(api.briefUrl(b.id, 'el'), '_blank', 'noopener') },
                { label: 'English', icon: <ExternalLink />, onSelect: () => window.open(api.briefUrl(b.id, 'en'), '_blank', 'noopener') },
              ]}
            />
            <Menu
              trigger={
                <Button variant="secondary" icon={<Download className="size-4" />}>
                  Download
                </Button>
              }
              items={[
                { label: 'Greek HTML', icon: <FileText />, onSelect: () => window.open(api.briefUrl(b.id, 'el', true), '_self') },
                { label: 'English HTML', icon: <FileText />, onSelect: () => window.open(api.briefUrl(b.id, 'en', true), '_self') },
              ]}
            />
            <Button
              variant="ghost"
              icon={<Link2 className="size-4" />}
              loading={relinking}
              onClick={async () => {
                setRelinking(true)
                try {
                  const r = await api.relinkBrief(b.id)
                  qc.setQueryData(['brief', b.id], r.brief)
                  qc.invalidateQueries({ queryKey: ['briefs', b.creatorId] })
                  toast.success(r.changes ? `Social links updated (${r.changes} changes)` : 'Social links are already correct', {
                    description: 'Accounts are now full links, so YouTube shows the clickable platform buttons.',
                  })
                } catch (e) {
                  toast.error('Could not update the links', { description: (e as Error).message })
                } finally {
                  setRelinking(false)
                }
              }}
            >
              Fix social links
            </Button>
            <Button variant="ghost" icon={<Copy className="size-4" />} onClick={() => copy(b.summary)}>
              {copied ? 'Copied' : 'Copy summary'}
            </Button>
            <Button variant="ghost" icon={<Trash2 className="size-4" />} onClick={() => setConfirm(true)} aria-label="Delete brief" />
          </div>
        </div>
        <div className="border-t border-line px-6 py-4">
          <div className="mb-2 text-[12.5px] font-semibold text-fg-2">Projected channel score (same changes on every video)</div>
          <div className="grid gap-x-8 gap-y-2 md:grid-cols-2">
            {ROW_KEYS.map((r) => {
              const before = cb[r.key] ?? 0
              const after = ca[r.key] ?? before
              if (!before) return null
              return (
                <div key={r.key} className="grid grid-cols-[110px_1fr_auto] items-center gap-3">
                  {r.element ? <ElementLabel element={r.element} /> : <span className="text-[13px] font-semibold text-fg">Overall</span>}
                  <div className="space-y-1">
                    <ScoreBar value={before} height={5} />
                    <ScoreBar value={after} height={5} />
                  </div>
                  <span className="flex w-28 items-center justify-end gap-2 text-[12.5px] tabular text-fg-2">
                    {before.toFixed(1)} → <b className="text-fg">{after.toFixed(1)}</b>
                  </span>
                </div>
              )
            })}
          </div>
          <p className="mt-3 text-[11.5px] text-fg-3">
            Top bar = now, bottom bar = after. Thumbnails are not redrawn in a brief; use the Thumbnail lab for image concepts.
          </p>
        </div>
      </Card>
      {items.map((it, i) => (
        <ItemCard key={it.videoId} item={it} index={i} />
      ))}
      <Dialog
        open={confirm}
        onOpenChange={setConfirm}
        title="Delete this brief?"
        description="The AI suggestions stay in each video's history."
        size="sm"
        footer={
          <>
            <Button variant="ghost" onClick={() => setConfirm(false)}>
              Cancel
            </Button>
            <Button
              variant="danger"
              onClick={async () => {
                await api.deleteBrief(b.id)
                setConfirm(false)
                qc.invalidateQueries({ queryKey: ['briefs', b.creatorId] })
                onDeleted()
              }}
            >
              Delete
            </Button>
          </>
        }
      >
        <p className="text-[13px] text-fg-2">{b.title}</p>
      </Dialog>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Tab                                                                  */
/* ------------------------------------------------------------------ */

export function BriefTab({ creator }: TabProps) {
  const list = useQuery({ queryKey: ['briefs', creator.id], queryFn: () => api.briefs(creator.id) })
  const [selected, setSelected] = useState<number | null>(null)
  const briefs = useMemo(() => list.data ?? [], [list.data])
  useEffect(() => {
    if (selected === null && briefs.length) setSelected(briefs[0].id)
    if (selected !== null && briefs.length && !briefs.some((b) => b.id === selected)) setSelected(briefs[0].id)
  }, [briefs, selected])

  if (!creator.lastAuditAt) {
    return <EmptyState icon={<FileText />} title="Audit first" description="A brief compares against the current scores. Run the audit, then come back." />
  }
  return (
    <div className="grid grid-cols-12 gap-4">
      <div className="col-span-12 space-y-4 xl:col-span-4">
        <CreateBrief creatorId={creator.id} onCreated={setSelected} />
        <Card>
          <CardHeader title="Briefs" subtitle={`${briefs.length} for ${creator.title}`} icon={<FileText className="size-4" />} />
          <CardBody className="space-y-1.5">
            {list.isLoading && <Skeleton className="h-20" />}
            {!list.isLoading && !briefs.length && <p className="text-[13px] text-fg-3">No briefs yet.</p>}
            {briefs.map((b) => {
              const items = b.items ?? []
              const sb = avg(items, 'before')
              const sa = avg(items, 'after')
              return (
                <button
                  key={b.id}
                  onClick={() => setSelected(b.id)}
                  className={cn(
                    'w-full rounded-xl border p-3 text-left transition-colors',
                    selected === b.id ? 'border-accent bg-accent-soft' : 'border-line bg-surface-2 hover:border-line-strong',
                  )}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate text-[13px] font-medium text-fg">{b.title}</span>
                    {b.status === 'done' ? <Delta value={sa - sb} /> : <Badge>{b.status}</Badge>}
                  </div>
                  <div className="mt-0.5 text-[11.5px] text-fg-3">
                    {ago(b.createdAt)} · {b.provider} · {b.language === 'el' ? 'Ελληνικά' : 'English'}
                  </div>
                </button>
              )
            })}
          </CardBody>
        </Card>
      </div>
      <div className="col-span-12 xl:col-span-8">
        {selected !== null ? (
          <BriefDetail id={selected} onDeleted={() => setSelected(null)} />
        ) : (
          <Card>
            <EmptyState
              icon={<Send />}
              title="Show a creator what you can do for them"
              description="A brief rewrites a few of their weakest videos, scores the result and explains every fix - ready to send as a link or a file."
            />
          </Card>
        )}
      </div>
    </div>
  )
}
