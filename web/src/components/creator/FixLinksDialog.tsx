import { Fragment, useEffect, useMemo, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { diffWords } from 'diff'
import { toast } from 'sonner'
import { ArrowRight, CheckCircle2, ChevronDown, CloudUpload, ClipboardCheck, ExternalLink, Wand2 } from 'lucide-react'
import { api } from '@/lib/api'
import { cn } from '@/lib/format'
import type { Creator, LinkFix } from '@/lib/types'
import { Badge, Button, CopyButton, Dialog, EmptyState, ErrorState, Segmented, Skeleton, Tooltip } from '@/components/ui'
import { Delta, ScorePill } from '@/components/score'
import { truncateUrl } from '@/components/domain'
import { platformLabel } from './links'
import { list } from './shared'

/* ------------------------------------------------------------------ */
/* Word diff                                                           */
/* ------------------------------------------------------------------ */

/** Unchanged runs longer than this many lines are folded (context view). */
const FOLD_LINES = 6

function foldUnchanged(text: string, first: boolean, last: boolean): ReactNode {
  const lines = text.split('\n')
  if (lines.length <= FOLD_LINES) return text
  const head = first ? [] : lines.slice(0, 2)
  const tail = last ? [] : lines.slice(-2)
  const hidden = lines.length - head.length - tail.length
  return (
    <>
      {head.length > 0 && `${head.join('\n')}\n`}
      <span className="my-1 block rounded-md bg-surface-3/70 px-2 py-0.5 text-[11.5px] text-fg-3 select-none">⋯ {hidden} unchanged lines</span>
      {tail.length > 0 && tail.join('\n')}
    </>
  )
}

export function WordDiff({ before, after, context = true, className }: { before: string; after: string; context?: boolean; className?: string }) {
  const parts = useMemo(() => diffWords(before ?? '', after ?? ''), [before, after])
  return (
    <div className={cn('text-[12.5px] leading-relaxed break-words whitespace-pre-wrap text-fg-2', className)}>
      {parts.map((p, i) =>
        p.added ? (
          <ins key={i} className="rounded-[3px] bg-[color-mix(in_oklab,var(--good),transparent_74%)] px-px text-fg no-underline">
            {p.value}
          </ins>
        ) : p.removed ? (
          <del
            key={i}
            className="rounded-[3px] bg-[color-mix(in_oklab,var(--critical),transparent_78%)] px-px text-fg-3 line-through decoration-[var(--critical)]"
          >
            {p.value}
          </del>
        ) : (
          <Fragment key={i}>{context ? foldUnchanged(p.value, i === 0, i === parts.length - 1) : p.value}</Fragment>
        ),
      )}
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* One video                                                           */
/* ------------------------------------------------------------------ */

type Done = 'applied' | 'published'

function FixItem({
  fix,
  open,
  onToggle,
  done,
  onDone,
  connected,
}: {
  fix: LinkFix
  open: boolean
  onToggle: () => void
  done?: Done
  onDone: (d: Done) => void
  connected: boolean
}) {
  const qc = useQueryClient()
  const [mode, setMode] = useState<'diff' | 'after' | 'before'>('diff')
  const [full, setFull] = useState(false)
  const [armed, setArmed] = useState(false)
  useEffect(() => {
    if (!armed) return
    const t = setTimeout(() => setArmed(false), 4000)
    return () => clearTimeout(t)
  }, [armed])

  const replaced = list(fix.replaced)
  const added = list(fix.added)
  const broken = list(fix.broken)

  const refresh = () => {
    qc.invalidateQueries({ queryKey: ['video', fix.videoId] })
    qc.invalidateQueries({ queryKey: ['creator-changes'] })
    qc.invalidateQueries({ queryKey: ['activity'] })
  }
  const mark = useMutation({
    mutationFn: () => api.recordChange(fix.videoId, 'description', fix.after),
    onSuccess: () => {
      onDone('applied')
      refresh()
      toast.success('Marked as applied', { description: fix.title })
    },
    onError: (e: Error) => toast.error('Could not record the change', { description: e.message }),
  })
  const publish = useMutation({
    mutationFn: () => api.publish(fix.videoId, { description: fix.after, publish: true }),
    onSuccess: (r) => {
      onDone(r?.published === false ? 'applied' : 'published')
      refresh()
      toast.success(r?.published === false ? 'Saved, not published' : 'Published to YouTube', { description: fix.title })
    },
    onError: (e: Error) => toast.error('Could not publish', { description: e.message }),
  })

  return (
    <div className={cn('rounded-xl border bg-surface-2 transition-colors', open ? 'border-line-strong' : 'border-line')}>
      <button type="button" aria-expanded={open} onClick={onToggle} className="flex w-full items-center gap-3 p-3 text-left">
        <img
          src={fix.thumbnailUrl || `https://i.ytimg.com/vi/${fix.videoId}/mqdefault.jpg`}
          alt=""
          loading="lazy"
          referrerPolicy="no-referrer"
          className="aspect-video w-24 shrink-0 rounded-md bg-surface-3 object-cover"
        />
        <div className="min-w-0 flex-1">
          <div className="truncate text-[13.5px] font-medium text-fg">{fix.title || fix.videoId}</div>
          <div className="mt-1 flex flex-wrap items-center gap-1.5">
            {replaced.length > 0 && <Badge tone="warning">{replaced.length} replaced</Badge>}
            {added.length > 0 && <Badge tone="good">{added.length} added</Badge>}
            {broken.length > 0 && <Badge tone="critical">{broken.length} broken removed</Badge>}
            {done === 'applied' && (
              <Badge tone="accent" icon={<ClipboardCheck />}>
                Applied
              </Badge>
            )}
            {done === 'published' && (
              <Badge tone="good" icon={<CheckCircle2 />}>
                Published
              </Badge>
            )}
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          <ScorePill value={fix.scoreBefore} size="sm" />
          <ArrowRight className="size-3.5 text-fg-3" />
          <ScorePill value={fix.scoreAfter} size="sm" />
          <Delta value={fix.scoreAfter - fix.scoreBefore} className="w-12 justify-end" />
        </div>
        <ChevronDown className={cn('size-4 shrink-0 text-fg-3 transition-transform', open && 'rotate-180')} />
      </button>

      {open && (
        <div className="space-y-3 border-t border-line p-3 animate-fade-in">
          {(replaced.length > 0 || added.length > 0 || broken.length > 0) && (
            <ul className="space-y-1 text-[12.5px]">
              {replaced.map((r, i) => (
                <li key={`r${i}`} className="flex flex-wrap items-center gap-1.5 text-fg-2">
                  <span className="font-medium text-fg">{platformLabel(r.platform)}</span>
                  <span className="text-fg-3 line-through">{truncateUrl(r.old, 40)}</span>
                  <ArrowRight className="size-3 text-fg-3" />
                  <span className="text-good-text">{truncateUrl(r.new, 40)}</span>
                </li>
              ))}
              {added.length > 0 && (
                <li className="text-fg-2">
                  <span className="font-medium text-fg">Added</span> · {added.map(platformLabel).join(', ')}
                </li>
              )}
              {broken.map((b) => (
                <li key={b} className="text-fg-2">
                  <span className="font-medium text-critical-text">Broken removed</span> · {truncateUrl(b, 60)}
                </li>
              ))}
            </ul>
          )}
          <div className="flex flex-wrap items-center justify-between gap-2">
            <Segmented
              size="sm"
              value={mode}
              onChange={setMode}
              options={[
                { value: 'diff', label: 'Changes' },
                { value: 'after', label: 'New description' },
                { value: 'before', label: 'Current' },
              ]}
            />
            {mode === 'diff' && (
              <Button size="xs" variant="ghost" onClick={() => setFull((v) => !v)}>
                {full ? 'Fold unchanged text' : 'Show full text'}
              </Button>
            )}
          </div>
          <div className="max-h-[340px] overflow-y-auto rounded-lg border border-line bg-surface p-3">
            {mode === 'diff' ? (
              <WordDiff before={fix.before} after={fix.after} context={!full} />
            ) : (
              <div className="text-[12.5px] leading-relaxed break-words whitespace-pre-wrap text-fg-2">{mode === 'after' ? fix.after : fix.before}</div>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <CopyButton text={fix.after} label="Copy new description" />
            <Button
              size="sm"
              variant="secondary"
              icon={<ClipboardCheck className="size-3.5" />}
              loading={mark.isPending}
              disabled={Boolean(done)}
              onClick={() => mark.mutate()}
            >
              {done ? 'Recorded' : 'Mark as applied'}
            </Button>
            <Tooltip
              content={
                connected
                  ? armed
                    ? 'Click again to replace the description on YouTube'
                    : 'Replace the description on YouTube now'
                  : 'Connect this channel in Settings → Publishing to publish directly. Until then, copy the text and mark it as applied.'
              }
            >
              <span>
                <Button
                  size="sm"
                  variant={armed ? 'danger' : 'primary'}
                  icon={<CloudUpload className="size-3.5" />}
                  disabled={!connected || done === 'published'}
                  loading={publish.isPending}
                  onClick={() => {
                    if (!armed) setArmed(true)
                    else {
                      setArmed(false)
                      publish.mutate()
                    }
                  }}
                >
                  {done === 'published' ? 'Published' : armed ? 'Confirm publish' : 'Publish'}
                </Button>
              </span>
            </Tooltip>
            <Link to={`/videos/${fix.videoId}`} className="ml-auto inline-flex items-center gap-1 text-[12.5px] text-fg-3 hover:text-fg">
              Open in optimizer <ExternalLink className="size-3" />
            </Link>
          </div>
        </div>
      )}
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Dialog                                                              */
/* ------------------------------------------------------------------ */

export function FixLinksDialog({
  creator,
  open,
  onOpenChange,
  connected,
}: {
  creator: Creator
  open: boolean
  onOpenChange: (v: boolean) => void
  connected: boolean
}) {
  const [lang, setLang] = useState<'el' | 'en'>(creator.language === 'en' ? 'en' : 'el')
  const [expanded, setExpanded] = useState<string | null>(null)
  const [done, setDone] = useState<Record<string, Done>>({})
  const q = useQuery({
    queryKey: ['creator-links', creator.id, 'fix-preview', lang],
    queryFn: () => api.fixLinksPreview(creator.id, lang),
    enabled: open,
    staleTime: 30_000,
  })
  const fixes = list(q.data)
  const changed = useMemo(() => fixes.filter((f) => f.changed).sort((a, b) => b.scoreAfter - b.scoreBefore - (a.scoreAfter - a.scoreBefore)), [fixes])
  const unchanged = fixes.length - changed.length
  useEffect(() => {
    if (open && changed.length && expanded === null) setExpanded(changed[0].videoId)
  }, [open, changed, expanded])

  const avg = (xs: number[]) => (xs.length ? xs.reduce((a, b) => a + b, 0) / xs.length : 0)
  const before = avg(changed.map((f) => f.scoreBefore))
  const after = avg(changed.map((f) => f.scoreAfter))
  const handled = Object.keys(done).length

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="xl"
      title="Fix links in every description"
      description="Replaces wrong accounts with the official ones, adds missing socials and removes broken links. Nothing changes on YouTube until you publish."
      footer={
        <>
          <span className="mr-auto text-[12.5px] text-fg-3">
            {changed.length > 0 && `${handled} of ${changed.length} handled`}
            {!connected && changed.length > 0 && ' · publishing needs a connected channel'}
          </span>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Close
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <Segmented
            size="sm"
            value={lang}
            onChange={(v) => {
              setLang(v)
              setExpanded(null)
            }}
            options={[
              { value: 'el', label: 'Greek labels' },
              { value: 'en', label: 'English labels' },
            ]}
          />
          {changed.length > 0 && (
            <div className="flex items-center gap-2 text-[13px] text-fg-2">
              <span className="text-fg-3">Average links score</span>
              <ScorePill value={before} size="sm" />
              <ArrowRight className="size-3.5 text-fg-3" />
              <ScorePill value={after} size="sm" />
              <Delta value={after - before} />
            </div>
          )}
        </div>

        {q.isLoading ? (
          <div className="space-y-2">
            {Array.from({ length: 4 }).map((_, i) => (
              <Skeleton key={i} className="h-[78px] rounded-xl" />
            ))}
          </div>
        ) : q.error ? (
          <ErrorState error={q.error} onRetry={() => q.refetch()} />
        ) : changed.length === 0 ? (
          <EmptyState
            icon={<CheckCircle2 />}
            title="Every description is already correct"
            description={
              fixes.length
                ? `${fixes.length} videos checked. Set the official accounts in the socials editor if something is still missing.`
                : 'No videos to fix yet.'
            }
          />
        ) : (
          <>
            <div className="flex items-center gap-2 text-[12.5px] text-fg-3">
              <Wand2 className="size-3.5" />
              {changed.length} video{changed.length === 1 ? '' : 's'} change
              {unchanged > 0 && ` · ${unchanged} already correct`} · biggest gains first
            </div>
            <div className="space-y-2">
              {changed.map((f) => (
                <FixItem
                  key={f.videoId}
                  fix={f}
                  open={expanded === f.videoId}
                  onToggle={() => setExpanded((e) => (e === f.videoId ? '' : f.videoId))}
                  done={done[f.videoId]}
                  onDone={(d) => setDone((m) => ({ ...m, [f.videoId]: d }))}
                  connected={connected}
                />
              ))}
            </div>
          </>
        )}
      </div>
    </Dialog>
  )
}
