// Domain components shared by pages: creator identity, video thumbnails,
// YouTube previews, add-creator flow, AI target picker, markdown.
import { Fragment, useEffect, useMemo, useState, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { BadgeCheck, Bot, Check, Clapperboard, Cpu, Layers, MonitorPlay, Play, Plus, Terminal } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn, compact, duration, truncate } from '@/lib/format'
import { trackJob } from '@/lib/live'
import { AUDIT_CONTENT, contentCount, providerColor } from '@/lib/meta'
import type { AIProvider, AITarget, AuditContent, Creator, FixGoals, Video } from '@/lib/types'
import { Avatar, Badge, Button, Checkbox, Dialog, Field, Input, Segmented, Select, Tooltip } from './ui'
import { ScorePill } from './score'

/* ------------------------------------------------------------------ */
/* Creator identity                                                    */
/* ------------------------------------------------------------------ */

export function CreatorIdentity({ creator, size = 36, link = true, sub }: { creator: Creator; size?: number; link?: boolean; sub?: ReactNode }) {
  const body = (
    <div className="flex min-w-0 items-center gap-3">
      <Avatar src={creator.avatarUrl} name={creator.title} size={size} />
      <div className="min-w-0">
        <div className="truncate text-[14px] font-semibold text-fg">{creator.title}</div>
        <div className="truncate text-[12px] text-fg-3">
          {sub ?? (
            <>
              {creator.handle || creator.channelId} · {compact(creator.subscribers)} subs
            </>
          )}
        </div>
      </div>
    </div>
  )
  return link ? (
    <Link to={`/creators/${creator.id}`} className="min-w-0 rounded-lg hover:opacity-90">
      {body}
    </Link>
  ) : (
    body
  )
}

/* ------------------------------------------------------------------ */
/* Video thumbnail                                                     */
/* ------------------------------------------------------------------ */

export function VideoThumb({
  video,
  className,
  showScore = true,
  rounded = 'rounded-lg',
}: {
  video: Pick<Video, 'id' | 'thumbnailUrl' | 'durationSec' | 'isShort' | 'scores' | 'title'>
  className?: string
  showScore?: boolean
  rounded?: string
}) {
  const src = video.thumbnailUrl || `https://i.ytimg.com/vi/${video.id}/mqdefault.jpg`
  return (
    <div className={cn('relative aspect-video shrink-0 overflow-hidden bg-surface-3', rounded, className)}>
      <img src={src} alt="" loading="lazy" className="size-full object-cover" referrerPolicy="no-referrer" />
      {video.durationSec > 0 && (
        <span className="absolute right-1 bottom-1 rounded bg-black/80 px-1 text-[10.5px] font-semibold text-white tabular">
          {video.isShort ? 'Short' : duration(video.durationSec)}
        </span>
      )}
      {showScore && video.scores && (
        <span className="absolute top-1 left-1">
          <ScorePill value={video.scores.overall} size="sm" className="border-transparent bg-black/70 text-white" />
        </span>
      )}
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* YouTube surface previews (how the packaging is seen)                */
/* ------------------------------------------------------------------ */

export function YouTubePreview({
  mode,
  title,
  thumbnail,
  channel,
  avatar,
  views,
  publishedAt,
  description,
  durationSec,
}: {
  mode: 'search' | 'home' | 'mobile' | 'suggested'
  title: string
  thumbnail: string
  channel: string
  avatar?: string
  views?: number
  publishedAt?: string
  description?: string
  durationSec?: number
}) {
  const meta = `${views !== undefined ? `${compact(views)} views · ` : ''}${publishedAt ? ago(publishedAt) : 'just now'}`
  const dur = durationSec ? <span className="absolute right-1.5 bottom-1.5 rounded bg-black/80 px-1 text-[11px] font-semibold text-white">{duration(durationSec)}</span> : null
  const clamp = (lines: number) => ({ display: '-webkit-box', WebkitLineClamp: lines, WebkitBoxOrient: 'vertical' as const, overflow: 'hidden' })
  if (mode === 'search') {
    return (
      <div className="flex gap-4 rounded-xl bg-[#0f0f0f] p-3 text-white" style={{ fontFamily: 'Roboto, Arial, sans-serif' }}>
        <div className="relative aspect-video w-[300px] shrink-0 overflow-hidden rounded-xl bg-neutral-800">
          <img src={thumbnail} alt="" className="size-full object-cover" />
          {dur}
        </div>
        <div className="min-w-0 pt-0.5">
          <div className="text-[18px] leading-[26px]" style={clamp(2)}>{title || 'Untitled'}</div>
          <div className="mt-1 text-[12px] text-[#aaa]">{meta}</div>
          <div className="mt-3 flex items-center gap-2 text-[12px] text-[#aaa]">
            <Avatar src={avatar} name={channel} size={24} />
            {channel}
          </div>
          <div className="mt-3 text-[12px] leading-[18px] text-[#aaa]" style={clamp(2)}>
            {description?.split('\n').find((l) => l.trim()) ?? ''}
          </div>
        </div>
      </div>
    )
  }
  if (mode === 'suggested') {
    return (
      <div className="flex gap-2 rounded-xl bg-[#0f0f0f] p-2 text-white" style={{ fontFamily: 'Roboto, Arial, sans-serif' }}>
        <div className="relative aspect-video w-[168px] shrink-0 overflow-hidden rounded-lg bg-neutral-800">
          <img src={thumbnail} alt="" className="size-full object-cover" />
          {dur}
        </div>
        <div className="min-w-0">
          <div className="text-[14px] leading-5 font-medium" style={clamp(2)}>{title || 'Untitled'}</div>
          <div className="mt-1 text-[12px] text-[#aaa]">{channel}</div>
          <div className="text-[12px] text-[#aaa]">{meta}</div>
        </div>
      </div>
    )
  }
  const mobile = mode === 'mobile'
  return (
    <div className={cn('rounded-xl bg-[#0f0f0f] text-white', mobile ? 'w-[360px] p-0' : 'w-[360px] p-2')} style={{ fontFamily: 'Roboto, Arial, sans-serif' }}>
      <div className={cn('relative aspect-video overflow-hidden bg-neutral-800', mobile ? 'rounded-none' : 'rounded-xl')}>
        <img src={thumbnail} alt="" className="size-full object-cover" />
        {dur}
      </div>
      <div className={cn('flex gap-3', mobile ? 'p-3' : 'pt-3')}>
        <Avatar src={avatar} name={channel} size={36} />
        <div className="min-w-0">
          <div className={cn('font-medium', mobile ? 'text-[14px] leading-5' : 'text-[16px] leading-[22px]')} style={clamp(2)}>
            {title || 'Untitled'}
          </div>
          <div className="mt-1 text-[12.5px] text-[#aaa]">
            {mobile ? `${channel} · ${meta}` : channel}
          </div>
          {!mobile && <div className="text-[12.5px] text-[#aaa]">{meta}</div>}
        </div>
      </div>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Add creator                                                         */
/* ------------------------------------------------------------------ */

/* ------------------------------------------------------------------ */
/* Audit plan: how many uploads, and which kind                         */
/* ------------------------------------------------------------------ */

const CONTENT_ICON: Record<AuditContent, ReactNode> = {
  videos: <MonitorPlay className="size-3.5" />,
  shorts: <Clapperboard className="size-3.5" />,
  both: <Layers className="size-3.5" />,
}

/** Videos / Shorts / Both. */
export function ContentPicker({ value, onChange, size }: { value: AuditContent; onChange: (v: AuditContent) => void; size?: 'sm' | 'md' }) {
  return (
    <Segmented
      size={size}
      value={value}
      onChange={onChange}
      options={(Object.keys(AUDIT_CONTENT) as AuditContent[]).map((k) => ({ value: k, label: AUDIT_CONTENT[k].label, icon: CONTENT_ICON[k] }))}
    />
  )
}

export function asContent(v: unknown, fallback: AuditContent = 'both'): AuditContent {
  return v === 'videos' || v === 'shorts' || v === 'both' ? v : fallback
}

const COUNT_CHOICES = [10, 15, 30, 50, 100, 150, 200, 350, 500]

function countOptions(current: number, content: AuditContent) {
  const values = COUNT_CHOICES.includes(current) ? COUNT_CHOICES : [...COUNT_CHOICES, current].sort((a, b) => a - b)
  return values.map((v) => ({ value: String(v), label: contentCount(v, content) }))
}

/** The studio defaults for new audits (Settings -> YouTube). */
function useAuditDefaults() {
  const s = useQuery({ queryKey: ['settings'], queryFn: api.settings, staleTime: 60_000 })
  return { videos: s.data?.videosPerAudit || 30, content: asContent(s.data?.auditContent, s.data?.includeShorts === false ? 'videos' : 'both') }
}

/** Count + content fields used by the add and re-audit dialogs. */
function AuditPlanFields({
  videos,
  content,
  onVideos,
  onContent,
}: {
  videos: number
  content: AuditContent
  onVideos: (v: number) => void
  onContent: (v: AuditContent) => void
}) {
  return (
    <div className="grid gap-4 sm:grid-cols-[auto_minmax(0,1fr)]">
      <Field label="What to audit" hint={AUDIT_CONTENT[content].hint}>
        <ContentPicker value={content} onChange={onContent} />
      </Field>
      <Field label="How many" hint="Newest first">
        <Select value={String(videos)} onChange={(v) => onVideos(Number(v))} options={countOptions(videos, content)} ariaLabel="Uploads to audit" />
      </Field>
    </div>
  )
}

/** Re-audit a creator with a chosen plan. The plan is remembered for the next re-audits. */
export function ReauditDialog({
  creator: c,
  open,
  onOpenChange,
  onStart,
  busy,
}: {
  creator: Pick<Creator, 'title' | 'auditContent' | 'auditVideos' | 'scores'>
  open: boolean
  onOpenChange: (v: boolean) => void
  onStart: (plan: { maxVideos: number; content: AuditContent }) => void
  busy?: boolean
}) {
  const d = useAuditDefaults()
  const [videos, setVideos] = useState(30)
  const [content, setContent] = useState<AuditContent>('both')
  useEffect(() => {
    if (!open) return
    setVideos(c.auditVideos || d.videos)
    setContent(asContent(c.auditContent || c.scores?.content, d.content))
  }, [open]) // eslint-disable-line react-hooks/exhaustive-deps
  const last = c.scores?.videosAnalyzed ? contentCount(c.scores.videosAnalyzed, c.scores.content) : ''
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={`Audit ${c.title}`}
      description={`Choose which uploads to read. The studio remembers this choice for the next re-audits of this creator.${last ? ` Last audit: ${last}.` : ''}`}
      footer={
        <>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="brand" loading={busy} icon={<Play className="size-4" />} onClick={() => onStart({ maxVideos: videos, content })}>
            Audit {contentCount(videos, content)}
          </Button>
        </>
      }
    >
      <AuditPlanFields videos={videos} content={content} onVideos={setVideos} onContent={setContent} />
    </Dialog>
  )
}

const defaultGoals: FixGoals = { titles: true, descriptions: true, tags: true, thumbnails: true, links: true, channel: false, priority: 'normal' }

export function AddCreatorDialog({ open, onOpenChange, asLead = false }: { open: boolean; onOpenChange: (v: boolean) => void; asLead?: boolean }) {
  const [input, setInput] = useState('')
  const [goals, setGoals] = useState<FixGoals>(defaultGoals)
  const defaults = useAuditDefaults()
  const [videos, setVideos] = useState(30)
  const [content, setContent] = useState<AuditContent>('both')
  const [mode, setMode] = useState<'client' | 'lead'>(asLead ? 'lead' : 'client')
  const qc = useQueryClient()
  const nav = useNavigate()
  useEffect(() => {
    if (open) {
      setInput('')
      setGoals(defaultGoals)
      setMode(asLead ? 'lead' : 'client')
      setVideos(defaults.videos)
      setContent(defaults.content)
    }
  }, [open, asLead]) // eslint-disable-line react-hooks/exhaustive-deps
  const m = useMutation({
    mutationFn: () =>
      api.addCreator({
        input: input.trim(),
        tracked: mode === 'client',
        status: mode === 'client' ? 'client' : 'lead',
        goals,
        audit: true,
        videos,
        content,
      }),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ['creators'] })
      qc.invalidateQueries({ queryKey: ['leads'] })
      if (r.job) trackJob(r.job, { success: `Audit of ${r.creator.title} finished` })
      toast.success(r.existed ? `${r.creator.title} is already in the studio` : `Added ${r.creator.title}`, {
        description: r.job ? 'The audit runs in the background.' : undefined,
      })
      onOpenChange(false)
      nav(`/creators/${r.creator.id}`)
    },
    onError: (e: Error) => toast.error('Could not add the channel', { description: e.message }),
  })
  const g = (k: keyof FixGoals, label: string) => (
    <Checkbox checked={Boolean(goals[k])} onChange={(v) => setGoals({ ...goals, [k]: v })} label={label} />
  )
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title="Add a creator"
      description="Paste a channel link, @handle, channel id or any video link of the channel."
      footer={
        <>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="brand" loading={m.isPending} disabled={!input.trim()} onClick={() => m.mutate()} icon={<Plus className="size-4" />}>
            Add and audit
          </Button>
        </>
      }
    >
      <form
        className="space-y-5"
        onSubmit={(e) => {
          e.preventDefault()
          if (input.trim()) m.mutate()
        }}
      >
        <Field label="YouTube channel">
          <Input autoFocus inputSize="lg" icon={<MonitorPlay />} placeholder="https://www.youtube.com/@channel  or  @handle" value={input} onChange={(e) => setInput(e.target.value)} />
        </Field>
        <Field label="Add as">
          <Segmented
            value={mode}
            onChange={setMode}
            options={[
              { value: 'client', label: 'Client (workspace)' },
              { value: 'lead', label: 'Lead (prospect)' },
            ]}
          />
        </Field>
        <Field label="What we must fix for them" hint="Used for the fix plan, filters and AI priorities. You can change it later.">
          <div className="grid grid-cols-2 gap-2.5 rounded-xl border border-line bg-surface-2 p-3 sm:grid-cols-3">
            {g('titles', 'Titles')}
            {g('thumbnails', 'Thumbnails')}
            {g('descriptions', 'Descriptions')}
            {g('tags', 'Tags')}
            {g('links', 'Social links')}
            {g('channel', 'Channel page')}
          </div>
        </Field>
        <AuditPlanFields videos={videos} content={content} onVideos={setVideos} onContent={setContent} />
        <div className="sm:max-w-60">
          <Field label="Priority">
            <Select
              value={goals.priority}
              onChange={(v) => setGoals({ ...goals, priority: v as FixGoals['priority'] })}
              options={[
                { value: 'low', label: 'Low' },
                { value: 'normal', label: 'Normal' },
                { value: 'high', label: 'High' },
                { value: 'urgent', label: 'Urgent' },
              ]}
            />
          </Field>
        </div>
      </form>
    </Dialog>
  )
}

/* ------------------------------------------------------------------ */
/* AI target picker                                                    */
/* ------------------------------------------------------------------ */

export function useProviders() {
  return useQuery({ queryKey: ['providers'], queryFn: api.providers, staleTime: 30_000 })
}

export function ProviderIcon({ provider, className }: { provider: AIProvider | string; className?: string }) {
  const kind = typeof provider === 'string' ? (provider.endsWith('-cli') ? 'cli' : 'api') : provider.kind
  const id = typeof provider === 'string' ? provider : provider.id
  const Icon = kind === 'cli' ? Terminal : kind === 'local' ? Cpu : Bot
  return (
    <span
      className={cn('flex size-6 shrink-0 items-center justify-center rounded-md', className)}
      style={{ background: `color-mix(in oklab, ${providerColor(id)}, transparent 80%)` }}
    >
      <Icon className="size-3.5" style={{ color: providerColor(id) }} />
    </span>
  )
}

const DEFAULT_MODEL = '__default__'

/** A provider that writes text (API, CLI or a local text server such as Ollama). */
export function isTextProvider(p: AIProvider): boolean {
  if (p.kind === 'image') return false
  const caps = p.capabilities ?? []
  return caps.length === 0 ? p.kind !== 'local' : caps.includes('text')
}

/**
 * Multi-select of ready text providers (API + CLI). Each selected provider can
 * have its model picked. Used by every "Generate with AI" surface.
 */
export function AITargetPicker({
  value,
  onChange,
  multiple = true,
  kinds = ['api', 'cli', 'local'],
  needVision,
  columns = 2,
}: {
  value: AITarget[]
  onChange: (v: AITarget[]) => void
  multiple?: boolean
  kinds?: string[]
  needVision?: boolean
  columns?: 1 | 2
}) {
  const { data, isLoading } = useProviders()
  // Text models only: API and CLI providers plus local text servers (Ollama).
  // Image / video generators (ComfyUI, Asset Studio, GPT Image ...) never show here.
  const providers = useMemo(
    () => (data ?? []).filter((p) => isTextProvider(p) && (kinds.includes(p.kind) || p.kind === 'local')),
    [data, kinds],
  )
  const ready = providers.filter((p) => p.status === 'ready' && p.enabled)
  if (isLoading) return <div className="skeleton h-20" />
  if (!ready.length)
    return (
      <div className="rounded-xl border border-dashed border-line-strong p-4 text-[13px] text-fg-3">
        No AI is connected yet.{' '}
        <Link to="/ai" className="font-medium text-accent hover:underline">
          Open AI Hub
        </Link>{' '}
        to add Claude, OpenAI, DeepSeek or Gemini keys, or use the Claude Code / Codex / Gemini CLIs.
      </div>
    )
  const selected = (id: string) => value.find((t) => t.provider === id)
  const toggle = (p: AIProvider) => {
    if (selected(p.id)) onChange(value.filter((t) => t.provider !== p.id))
    else onChange(multiple ? [...value, { provider: p.id, model: p.defaultModel }] : [{ provider: p.id, model: p.defaultModel }])
  }
  return (
    <div className={cn('grid gap-2', columns === 2 && 'sm:grid-cols-2')}>
      {ready.map((p) => {
        const sel = selected(p.id)
        const noVision = needVision && !(p.capabilities ?? []).includes('vision')
        return (
          <div
            key={p.id}
            className={cn(
              'rounded-xl border p-2.5 transition-colors',
              sel ? 'border-accent bg-accent-soft' : 'border-line bg-surface-2 hover:border-line-strong',
            )}
          >
            <button type="button" className="flex w-full items-center gap-2.5 text-left" onClick={() => toggle(p)}>
              <ProviderIcon provider={p} />
              <span className="min-w-0 flex-1">
                <span className="flex items-center gap-1.5 text-[13px] font-medium text-fg">
                  {p.name}
                  {p.kind === 'cli' && <Badge className="h-[18px] px-1 text-[10px]">CLI</Badge>}
                </span>
                <span className="block truncate text-[11.5px] text-fg-3">{p.vendor}</span>
              </span>
              {noVision && (
                <Tooltip content="This model cannot see images; it will use the measured image metrics instead.">
                  <span className="text-[10.5px] text-fg-3">no vision</span>
                </Tooltip>
              )}
              <span className={cn('flex size-5 items-center justify-center rounded-md border', sel ? 'border-accent bg-accent text-white' : 'border-line-strong')}>
                {sel && <Check className="size-3.5" strokeWidth={3} />}
              </span>
            </button>
            {sel && ((p.models?.length ?? 0) > 0 || p.defaultModel) && (
              <div className="mt-2">
                <Select
                  size="sm"
                  value={sel.model || p.defaultModel || DEFAULT_MODEL}
                  onChange={(m) => onChange(value.map((t) => (t.provider === p.id ? { ...t, model: m === DEFAULT_MODEL ? '' : m } : t)))}
                  options={[
                    ...(p.defaultModel ? [] : [{ value: DEFAULT_MODEL, label: p.kind === 'cli' ? 'Default model (CLI setting)' : 'Default model' }]),
                    ...Array.from(new Set([p.defaultModel, ...(p.models ?? [])].filter(Boolean))).map((m) => ({ value: m, label: m })),
                  ]}
                />
              </div>
            )}
          </div>
        )
      })}
    </div>
  )
}

/** Default targets: first ready provider (or the stored arena selection). */
export function useDefaultTargets(): AITarget[] {
  const { data } = useProviders()
  const settings = useQuery({ queryKey: ['settings'], queryFn: api.settings, staleTime: 60_000 })
  return useMemo(() => {
    const arena = settings.data?.arenaTargets ?? []
    const ready = (data ?? []).filter((p) => p.status === 'ready' && p.enabled && isTextProvider(p))
    const valid = arena.filter((t) => ready.some((p) => p.id === t.provider))
    if (valid.length) return valid
    return ready.slice(0, 1).map((p) => ({ provider: p.id, model: p.defaultModel }))
  }, [data, settings.data])
}

/* ------------------------------------------------------------------ */
/* Markdown (small, safe renderer for AI output)                       */
/* ------------------------------------------------------------------ */

function inline(text: string): ReactNode[] {
  const out: ReactNode[] = []
  const re = /(\*\*[^*]+\*\*|`[^`]+`|\[[^\]]+\]\((https?:\/\/[^)\s]+)\)|\*[^*]+\*|https?:\/\/[^\s)]+)/g
  let last = 0
  let m: RegExpExecArray | null
  let k = 0
  while ((m = re.exec(text))) {
    if (m.index > last) out.push(text.slice(last, m.index))
    const t = m[0]
    if (t.startsWith('**')) out.push(<strong key={k++}>{t.slice(2, -2)}</strong>)
    else if (t.startsWith('`')) out.push(<code key={k++}>{t.slice(1, -1)}</code>)
    else if (t.startsWith('[')) {
      const label = t.slice(1, t.indexOf(']'))
      out.push(
        <a key={k++} href={m[2]} target="_blank" rel="noreferrer" className="text-accent underline">
          {label}
        </a>,
      )
    } else if (t.startsWith('http'))
      out.push(
        <a key={k++} href={t} target="_blank" rel="noreferrer" className="break-all text-accent underline">
          {t}
        </a>,
      )
    else out.push(<em key={k++}>{t.slice(1, -1)}</em>)
    last = m.index + t.length
  }
  if (last < text.length) out.push(text.slice(last))
  return out
}

export function Markdown({ text, className }: { text: string; className?: string }) {
  const blocks = useMemo(() => {
    const lines = (text ?? '').replace(/\r/g, '').split('\n')
    const res: ReactNode[] = []
    let list: { ordered: boolean; items: string[] } | null = null
    let para: string[] = []
    let key = 0
    const flushPara = () => {
      if (para.length) res.push(<p key={key++}>{inline(para.join(' '))}</p>)
      para = []
    }
    const flushList = () => {
      if (list) {
        const items = list.items.map((it, i) => <li key={i}>{inline(it)}</li>)
        res.push(list.ordered ? <ol key={key++}>{items}</ol> : <ul key={key++}>{items}</ul>)
      }
      list = null
    }
    for (const raw of lines) {
      const line = raw.trimEnd()
      const h = /^(#{1,4})\s+(.*)$/.exec(line)
      const ul = /^\s*[-*•]\s+(.*)$/.exec(line)
      const ol = /^\s*\d+[.)]\s+(.*)$/.exec(line)
      if (h) {
        flushPara()
        flushList()
        const lvl = h[1].length
        const Tag = (lvl === 1 ? 'h1' : lvl === 2 ? 'h2' : 'h3') as 'h1'
        res.push(<Tag key={key++}>{inline(h[2])}</Tag>)
      } else if (ul || ol) {
        flushPara()
        const ordered = Boolean(ol)
        const item = (ul?.[1] ?? ol?.[1]) as string
        if (!list || list.ordered !== ordered) {
          flushList()
          list = { ordered, items: [] }
        }
        list.items.push(item)
      } else if (!line.trim()) {
        flushPara()
        flushList()
      } else {
        flushList()
        para.push(line)
      }
    }
    flushPara()
    flushList()
    return res
  }, [text])
  return <div className={cn('prose-kleos text-[13.5px] leading-relaxed', className)}>{blocks.map((b, i) => <Fragment key={i}>{b}</Fragment>)}</div>
}

/** Verified badge for official / canonical items. */
export function OfficialMark({ label = 'Official' }: { label?: string }) {
  return (
    <span className="inline-flex items-center gap-1 text-[11.5px] font-medium text-good-text">
      <BadgeCheck className="size-3.5" />
      {label}
    </span>
  )
}

export function truncateUrl(u: string, n = 42) {
  return truncate(u.replace(/^https?:\/\/(www\.)?/, ''), n)
}
