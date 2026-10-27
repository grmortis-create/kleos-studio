// One AI answer (one provider / model of a batch): rubric re-score, titles,
// description with a word diff, tags, thumbnail critique and image prompt,
// rationale, rating and review status. "Use" puts a value in the draft.
import { useMemo, useState, type ReactNode } from 'react'
import { diffWords } from 'diff'
import {
  ArrowDownToLine,
  Award,
  Check,
  CheckCircle2,
  ChevronDown,
  Crown,
  ImagePlus,
  RotateCcw,
  ThumbsDown,
  ThumbsUp,
  X,
  XCircle,
} from 'lucide-react'
import { toast } from 'sonner'
import { cn, ms, usd } from '@/lib/format'
import type { Suggestion } from '@/lib/types'
import { Badge, Button, CopyButton, IconButton, Segmented, Tooltip } from '@/components/ui'
import { ScorePill } from '@/components/score'
import { Markdown, ProviderIcon, useProviders } from '@/components/domain'
import { useOptimizer } from './context'
import { usePatchSuggestion } from './actions'
import { ImageGenDialog } from './ImageGenDialog'
import { ScoreTransition } from './ScoreBits'
import { charLen, normalizeNewlines, sameTags, type DraftField } from './utils'

const MODE_LABEL: Record<string, string> = { api: 'API', cli: 'CLI', mcp: 'MCP', manual: 'Manual', image: 'Image' }

const SCORE_LABEL: Record<string, string> = {
  titles: 'Best title',
  description: 'Description',
  tags: 'Tags',
  thumbnail: 'AI thumbnail score',
  links: 'Links',
  full: 'Overall',
}

export function SuggestionCard({ s, best, winner, className }: { s: Suggestion; best?: boolean; winner?: boolean; className?: string }) {
  const { data: providers } = useProviders()
  const { video } = useOptimizer()
  const patch = usePatchSuggestion(video.id)
  const p = providers?.find((x) => x.id === s.provider)
  const c = s.content ?? {}
  const rejected = s.status === 'rejected'
  const titles = c.titles ?? []
  const tags = c.tags ?? []
  const hasThumb = !!c.thumbnail && (s.task === 'thumbnail' || s.task === 'full' || !!c.thumbnail.critique || !!c.thumbnail.concept)

  return (
    <article
      className={cn(
        'relative overflow-hidden rounded-xl border bg-surface transition-[border-color,opacity] animate-fade-in',
        winner ? 'border-accent shadow-[0_0_0_3px_var(--accent-soft)]' : best ? 'border-[color-mix(in_oklab,var(--good),transparent_45%)]' : 'border-line',
        rejected && 'opacity-60',
        className,
      )}
    >
      {/* header */}
      <header className="flex items-start gap-2.5 border-b border-line px-3.5 pt-3 pb-2.5">
        <ProviderIcon provider={p ?? s.provider} />
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="truncate text-[13px] font-semibold text-fg">{p?.name ?? s.provider}</span>
            <Badge className="h-[18px] px-1 text-[10px]">{MODE_LABEL[s.mode] ?? s.mode}</Badge>
            {winner && (
              <Badge tone="accent" icon={<Crown />}>
                Judge's pick
              </Badge>
            )}
            {best && (
              <Badge tone="good" icon={<Award />}>
                Top score
              </Badge>
            )}
            {s.status !== 'draft' && <StatusBadge status={s.status} />}
          </div>
          <div className="mt-0.5 truncate text-[11.5px] text-fg-3">
            {s.model || 'default model'} · {ms(s.latencyMs)} · {usd(s.costUsd)}
          </div>
        </div>
        {(s.scoreBefore > 0 || s.scoreAfter > 0) && (
          <div className="shrink-0 text-right">
            <div className="text-[10.5px] text-fg-3">{SCORE_LABEL[s.task] ?? 'Score'}</div>
            <ScoreTransition from={s.scoreBefore} to={s.scoreAfter} size="sm" />
          </div>
        )}
      </header>

      <div className="space-y-3.5 px-3.5 py-3">
        {s.task === 'full' && (titles.length > 0 || c.description || tags.length > 0) && <UseAllRow s={s} />}
        {titles.length > 0 && <TitlesBlock s={s} />}
        {c.description ? <DescriptionBlock s={s} /> : null}
        {tags.length > 0 && <TagsBlock s={s} />}
        {(c.hashtags ?? []).length > 0 && (
          <Block label="Hashtags">
            <div className="flex flex-wrap gap-1">
              {(c.hashtags ?? []).map((h) => (
                <span key={h} className="text-[12.5px] font-medium text-accent">
                  {h}
                </span>
              ))}
            </div>
          </Block>
        )}
        {(c.links ?? []).length > 0 && (
          <Block label="Links">
            <ul className="space-y-0.5 text-[12.5px]">
              {(c.links ?? []).map((l, i) => (
                <li key={`${l.url}-${i}`} className="flex gap-2">
                  <span className="w-20 shrink-0 text-fg-3">{l.platform}</span>
                  <span className="min-w-0 truncate text-fg-2">{l.url}</span>
                </li>
              ))}
            </ul>
          </Block>
        )}
        {hasThumb && <ThumbnailBlock s={s} />}
        {(c.text || c.rationale) && <RationaleBlock text={[c.text, c.rationale].filter(Boolean).join('\n\n')} />}
        {!titles.length && !c.description && !tags.length && !hasThumb && !c.text && !c.rationale && c.raw && (
          <Block label="Raw answer">
            <pre className="max-h-48 overflow-auto rounded-lg bg-surface-2 p-2.5 font-mono text-[11.5px] whitespace-pre-wrap text-fg-2">{c.raw}</pre>
          </Block>
        )}
      </div>

      {/* footer */}
      <footer className="flex items-center gap-1 border-t border-line px-2.5 py-1.5">
        <Tooltip content="Good answer">
          <IconButton
            label="Thumbs up"
            size="sm"
            active={s.rating > 0}
            className={cn(s.rating > 0 && 'text-good-text')}
            onClick={() => patch.mutate({ id: s.id, rating: s.rating > 0 ? 0 : 1 })}
          >
            <ThumbsUp className="size-3.5" />
          </IconButton>
        </Tooltip>
        <Tooltip content="Bad answer">
          <IconButton
            label="Thumbs down"
            size="sm"
            active={s.rating < 0}
            className={cn(s.rating < 0 && 'text-critical-text')}
            onClick={() => patch.mutate({ id: s.id, rating: s.rating < 0 ? 0 : -1 })}
          >
            <ThumbsDown className="size-3.5" />
          </IconButton>
        </Tooltip>
        <div className="flex-1" />
        {s.status === 'draft' && (
          <>
            <Button size="xs" variant="ghost" icon={<X className="size-3.5" />} onClick={() => patch.mutate({ id: s.id, status: 'rejected' })}>
              Reject
            </Button>
            <Button size="xs" variant="subtle" icon={<Check className="size-3.5" />} onClick={() => patch.mutate({ id: s.id, status: 'approved' })}>
              Approve
            </Button>
          </>
        )}
        {(s.status === 'rejected' || s.status === 'approved') && (
          <Button size="xs" variant="ghost" icon={<RotateCcw className="size-3.5" />} onClick={() => patch.mutate({ id: s.id, status: 'draft' })}>
            Undo {s.status === 'rejected' ? 'reject' : 'approve'}
          </Button>
        )}
      </footer>
    </article>
  )
}

function StatusBadge({ status }: { status: Suggestion['status'] }) {
  if (status === 'approved') return <Badge tone="good" icon={<CheckCircle2 />}>Approved</Badge>
  if (status === 'applied') return <Badge tone="info" icon={<CheckCircle2 />}>Applied</Badge>
  if (status === 'rejected') return <Badge tone="critical" icon={<XCircle />}>Rejected</Badge>
  return null
}

function Block({ label, actions, children }: { label: ReactNode; actions?: ReactNode; children: ReactNode }) {
  return (
    <section className="space-y-1.5">
      <div className="flex items-center justify-between gap-2">
        <h5 className="text-[11px] font-semibold tracking-[0.06em] text-fg-3 uppercase">{label}</h5>
        {actions && <div className="flex items-center gap-1">{actions}</div>}
      </div>
      {children}
    </section>
  )
}

/** "Use" into the draft with an Undo toast. */
function useUse() {
  const { draft, setField, setTab } = useOptimizer()
  return <K extends DraftField>(field: K, value: (typeof draft)[K], sid: number, tab: 'title' | 'description' | 'tags') => {
    const prev = draft[field]
    setField(field, value, sid)
    setTab(tab)
    toast.success(`${field === 'tags' ? 'Tags' : field === 'title' ? 'Title' : 'Description'} moved to the draft`, {
      action: { label: 'Undo', onClick: () => setField(field, prev) },
    })
  }
}

function UseAllRow({ s }: { s: Suggestion }) {
  const { draft, setField, setTab } = useOptimizer()
  const c = s.content
  return (
    <div className="flex items-center justify-between gap-2 rounded-lg bg-accent-soft px-2.5 py-1.5">
      <span className="text-[12px] text-fg-2">Top title, description and tags in one go</span>
      <Button
        size="xs"
        variant="primary"
        icon={<ArrowDownToLine className="size-3.5" />}
        onClick={() => {
          const prev = { ...draft }
          if (c.titles?.[0]?.text) setField('title', c.titles[0].text, s.id)
          if (c.description) setField('description', normalizeNewlines(c.description), s.id)
          if ((c.tags ?? []).length) setField('tags', [...(c.tags ?? [])], s.id)
          setTab('title')
          toast.success('Draft updated from this answer', {
            action: {
              label: 'Undo',
              onClick: () => {
                setField('title', prev.title)
                setField('description', prev.description)
                setField('tags', prev.tags)
              },
            },
          })
        }}
      >
        Use all
      </Button>
    </div>
  )
}

function TitlesBlock({ s }: { s: Suggestion }) {
  const { draft } = useOptimizer()
  const use = useUse()
  const titles = s.content.titles ?? []
  return (
    <Block label={`Titles · ${titles.length}`}>
      <ol className="space-y-1">
        {titles.map((t, i) => {
          const inDraft = draft.title === t.text
          return (
            <li key={`${t.text}-${i}`} className={cn('group rounded-lg border px-2.5 py-2 transition-colors', inDraft ? 'border-accent/60 bg-accent-soft' : 'border-transparent bg-surface-2 hover:border-line')}>
              <div className="flex items-start gap-2">
                <ScorePill value={t.score} size="sm" className="mt-px" />
                <div className="min-w-0 flex-1">
                  <div className="text-[13px] leading-snug font-medium text-fg">{t.text}</div>
                  <div className="mt-0.5 flex flex-wrap gap-x-2 text-[11.5px] text-fg-3">
                    <span className="tabular">{charLen(t.text)} chars</span>
                    {t.angle && <span className="text-fg-2">{t.angle}</span>}
                  </div>
                  {t.why && <div className="mt-0.5 text-[11.5px] leading-snug text-fg-3">{t.why}</div>}
                </div>
                {inDraft ? (
                  <span className="shrink-0 pt-0.5 text-[11px] font-medium text-accent">In draft</span>
                ) : (
                  <Button size="xs" variant="secondary" className="shrink-0" onClick={() => use('title', t.text, s.id, 'title')}>
                    Use
                  </Button>
                )}
              </div>
            </li>
          )
        })}
      </ol>
    </Block>
  )
}

function DescriptionBlock({ s }: { s: Suggestion }) {
  const { base, draft } = useOptimizer()
  const use = useUse()
  const text = normalizeNewlines(s.content.description)
  const [mode, setMode] = useState<'diff' | 'clean'>('diff')
  const [open, setOpen] = useState(false)
  const parts = useMemo(() => (mode === 'diff' ? diffWords(base.description, text) : null), [mode, base.description, text])
  const stats = useMemo(() => {
    if (!parts) return null
    let add = 0
    let del = 0
    for (const p of parts) {
      if (p.added) add += p.count ?? 1
      else if (p.removed) del += p.count ?? 1
    }
    return { add, del }
  }, [parts])
  const inDraft = draft.description === text
  return (
    <Block
      label={
        <span className="flex items-center gap-2">
          Description
          {stats && (
            <span className="font-normal tracking-normal normal-case">
              <span className="text-good-text">+{stats.add}</span> <span className="text-critical-text">−{stats.del}</span> words
            </span>
          )}
        </span>
      }
      actions={
        <>
          <Segmented
            size="sm"
            value={mode}
            onChange={setMode}
            options={[
              { value: 'diff', label: 'Diff' },
              { value: 'clean', label: 'Clean' },
            ]}
          />
          <CopyButton text={text} label="" size="xs" variant="ghost" />
          {inDraft ? (
            <span className="px-1 text-[11px] font-medium text-accent">In draft</span>
          ) : (
            <Button size="xs" variant="secondary" onClick={() => use('description', text, s.id, 'description')}>
              Use
            </Button>
          )}
        </>
      }
    >
      <div className="relative">
        <div
          className={cn(
            'overflow-hidden rounded-lg border border-line bg-surface-2 px-2.5 py-2 text-[12.5px] leading-relaxed whitespace-pre-wrap text-fg-2',
            open ? 'max-h-[520px] overflow-y-auto' : 'max-h-40',
          )}
        >
          {parts
            ? parts.map((p, i) =>
                p.added ? (
                  <ins key={i} className="rounded-sm bg-[color-mix(in_oklab,var(--good),transparent_80%)] text-fg no-underline">
                    {p.value}
                  </ins>
                ) : p.removed ? (
                  <del key={i} className="rounded-sm bg-[color-mix(in_oklab,var(--critical),transparent_84%)] text-critical-text decoration-[var(--critical)]/60">
                    {p.value}
                  </del>
                ) : (
                  <span key={i}>{p.value}</span>
                ),
              )
            : text}
        </div>
        {!open && <div className="pointer-events-none absolute inset-x-px bottom-px h-10 rounded-b-lg bg-gradient-to-t from-[var(--surface-2)] to-transparent" />}
      </div>
      <button className="flex items-center gap-1 text-[11.5px] font-medium text-fg-3 hover:text-fg" onClick={() => setOpen((v) => !v)}>
        <ChevronDown className={cn('size-3.5 transition-transform', open && 'rotate-180')} />
        {open ? 'Collapse' : 'Expand'} · {charLen(text)} characters
      </button>
    </Block>
  )
}

function TagsBlock({ s }: { s: Suggestion }) {
  const { draft } = useOptimizer()
  const use = useUse()
  const tags = s.content.tags ?? []
  const inDraft = sameTags(draft.tags, tags)
  const have = new Set(draft.tags.map((t) => t.toLowerCase()))
  return (
    <Block
      label={`Tags · ${tags.length}`}
      actions={
        <>
          <CopyButton text={tags.join(', ')} label="" size="xs" variant="ghost" />
          {inDraft ? (
            <span className="px-1 text-[11px] font-medium text-accent">In draft</span>
          ) : (
            <Button size="xs" variant="secondary" onClick={() => use('tags', [...tags], s.id, 'tags')}>
              Use
            </Button>
          )}
        </>
      }
    >
      <div className="flex flex-wrap gap-1">
        {tags.map((t, i) => (
          <span
            key={`${t}-${i}`}
            className={cn('rounded-md px-1.5 py-0.5 text-[12px]', have.has(t.toLowerCase()) ? 'bg-surface-3 text-fg-2' : 'bg-accent-soft text-fg')}
          >
            {t}
          </span>
        ))}
      </div>
    </Block>
  )
}

function ThumbnailBlock({ s }: { s: Suggestion }) {
  const t = s.content.thumbnail ?? {}
  const [gen, setGen] = useState(false)
  const details: [string, string | undefined][] = [
    ['Composition', t.composition],
    ['Colors', t.colors],
    ['Emotion', t.emotion],
  ]
  return (
    <Block
      label="Thumbnail"
      actions={t.aiScore ? <ScorePill value={t.aiScore} size="sm" /> : undefined}
    >
      {t.critique && <p className="text-[12.5px] leading-relaxed text-fg-2">{t.critique}</p>}
      {((t.strengths ?? []).length > 0 || (t.problems ?? []).length > 0) && (
        <div className="grid gap-2 sm:grid-cols-2">
          {(t.strengths ?? []).length > 0 && (
            <ul className="space-y-1">
              {(t.strengths ?? []).map((x, i) => (
                <li key={i} className="flex gap-1.5 text-[12px] text-fg-2">
                  <CheckCircle2 className="mt-0.5 size-3.5 shrink-0 text-[var(--good)]" />
                  {x}
                </li>
              ))}
            </ul>
          )}
          {(t.problems ?? []).length > 0 && (
            <ul className="space-y-1">
              {(t.problems ?? []).map((x, i) => (
                <li key={i} className="flex gap-1.5 text-[12px] text-fg-2">
                  <XCircle className="mt-0.5 size-3.5 shrink-0 text-[var(--critical)]" />
                  {x}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
      {(t.concept || t.textOverlay) && (
        <div className="space-y-1.5 rounded-lg border border-line bg-surface-2 px-2.5 py-2">
          {t.concept && (
            <div className="text-[12.5px] text-fg-2">
              <span className="font-medium text-fg">Concept · </span>
              {t.concept}
            </div>
          )}
          {t.textOverlay && (
            <div className="flex items-center gap-2 text-[12.5px]">
              <span className="font-medium text-fg">Text overlay</span>
              <span className="rounded-md bg-surface-3 px-2 py-0.5 text-[13px] font-bold tracking-tight text-fg uppercase">{t.textOverlay}</span>
              <span className="text-[11px] text-fg-3 tabular">{t.textOverlay.trim().split(/\s+/).length} words</span>
            </div>
          )}
          {details.some(([, v]) => v) && (
            <dl className="grid gap-x-3 gap-y-0.5 text-[12px] sm:grid-cols-[auto_1fr]">
              {details
                .filter(([, v]) => v)
                .map(([k, v]) => (
                  <div key={k} className="contents">
                    <dt className="text-fg-3">{k}</dt>
                    <dd className="text-fg-2">{v}</dd>
                  </div>
                ))}
            </dl>
          )}
        </div>
      )}
      {t.prompt && (
        <div className="space-y-1.5">
          <div className="max-h-28 overflow-y-auto rounded-lg bg-surface-2 px-2.5 py-2 font-mono text-[11.5px] leading-relaxed text-fg-2">{t.prompt}</div>
          <div className="flex items-center gap-1.5">
            <Button size="xs" variant="primary" icon={<ImagePlus className="size-3.5" />} onClick={() => setGen(true)}>
              Generate images
            </Button>
            <CopyButton text={t.prompt} label="Copy prompt" size="xs" variant="ghost" />
          </div>
          <ImageGenDialog open={gen} onOpenChange={setGen} prompt={t.prompt} />
        </div>
      )}
    </Block>
  )
}

function RationaleBlock({ text }: { text: string }) {
  const [open, setOpen] = useState(false)
  return (
    <section>
      <button className="flex w-full items-center gap-1 text-[11px] font-semibold tracking-[0.06em] text-fg-3 uppercase hover:text-fg" onClick={() => setOpen((v) => !v)}>
        <ChevronDown className={cn('size-3.5 transition-transform', open && 'rotate-180')} />
        Rationale
      </button>
      {open && <Markdown text={text} className="mt-1 text-[12.5px]" />}
    </section>
  )
}
