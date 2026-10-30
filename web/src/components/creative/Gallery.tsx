// Results gallery of the Thumbnail lab: generated candidates grouped by batch,
// uploads, live placeholders, full-size view, compare, A/B pack and apply.
import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AnimatePresence, motion } from 'motion/react'
import { toast } from 'sonner'
import {
  ArrowUpRight,
  BadgeCheck,
  Check,
  ChevronLeft,
  ChevronRight,
  Copy,
  Download,
  FlaskConical,
  GalleryHorizontalEnd,
  GitCompareArrows,
  ImageUp,
  LayoutGrid,
  Maximize2,
  MoreHorizontal,
  RotateCcw,
  ScanFace,
  Smartphone,
  Trash2,
  UploadCloud,
  WandSparkles,
  X,
} from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn } from '@/lib/format'
import { useJobs } from '@/lib/live'
import { useCopy, useLocalState } from '@/lib/hooks'
import type { Job, VideoDetail } from '@/lib/types'
import { Badge, Button, Card, CardBody, CardHeader, CopyButton, Dialog, EmptyState, ErrorState, IconButton, Menu, Progress, Segmented, Skeleton, Tooltip } from '@/components/ui'
import { BandBadge, CheckList, Delta, ScorePill, ScoreRing } from '@/components/score'
import { useProviders } from '@/components/domain'
import { ImageProviderIcon } from './Generator'
import { ABPackDialog, CompareDialog, candidateTitle } from './Compare'
import { DetectionLegend, ThumbnailStage } from './CurrentThumbnail'
import {
  candidatesOf,
  ConfirmDialog,
  downloadFile,
  isActive,
  MetricGrid,
  newestFirst,
  OverlayMetrics,
  PhoneSizePreview,
  useYtAccounts,
  type Candidate,
} from './shared'

type SelMode = 'compare' | 'ab'
interface Group {
  key: string
  createdAt: string
  provider: string
  model: string
  prompt: string
  text?: string
  textStyle?: string
  ids: number[]
  items: Candidate[]
}

export function ResultsGallery({
  detail,
  uploads,
  onRemoveUpload,
  onReusePrompt,
}: {
  detail: VideoDetail
  uploads: Candidate[]
  onRemoveUpload: (key: string) => void
  onReusePrompt: (prompt: string, text?: string, style?: string) => void
}) {
  const v = detail.video
  const qc = useQueryClient()
  const baseline = v.scores?.thumbnail.available ? v.scores.thumbnail.score : 0
  const q = useQuery({
    queryKey: ['suggestions', { videoId: v.id, task: 'thumbnail_image' }],
    queryFn: () => api.suggestions({ videoId: v.id, task: 'thumbnail_image', limit: 200 }),
  })
  const providers = useProviders()
  const providerName = (id: string) => providers.data?.find((p) => p.id === id)?.name ?? id

  const [view, setView] = useLocalState<'grid' | 'phone'>('lab:gallery-view', 'grid')
  const [order, setOrder] = useState<'batch' | 'score'>('batch')
  const [sel, setSel] = useState<{ mode: SelMode | null; keys: string[] }>({ mode: null, keys: [] })
  const [compareOpen, setCompareOpen] = useState(false)
  const [abOpen, setAbOpen] = useState(false)
  const [viewKey, setViewKey] = useState<string | null>(null)
  const [applyKey, setApplyKey] = useState<string | null>(null)
  const [delGroup, setDelGroup] = useState<Group | null>(null)

  // Images that were applied (Change.newValue is the /media/ URL of the image).
  const applied = useMemo(() => {
    const m = new Map<string, boolean>()
    for (const ch of [...(detail.changes ?? [])].sort((a, b) => a.at.localeCompare(b.at))) {
      if (ch.field === 'thumbnail') m.set(ch.newValue, (m.get(ch.newValue) ?? false) || ch.published)
    }
    return m
  }, [detail.changes])

  const groups = useMemo<Group[]>(() => {
    const by = new Map<string, Group>()
    for (const sg of newestFirst(q.data)) {
      const k = sg.batchId || `sg-${sg.id}`
      const items = candidatesOf(sg, v.id, applied)
      const g = by.get(k)
      if (g) {
        g.items.push(...items)
        g.ids.push(sg.id)
      } else {
        by.set(k, {
          key: k,
          createdAt: sg.createdAt,
          provider: sg.provider,
          model: sg.model,
          prompt: sg.content.thumbnail?.prompt || items[0]?.prompt || '',
          text: sg.content.thumbnail?.textOverlay ?? sg.content.images?.[0]?.text ?? '',
          textStyle: sg.content.thumbnail?.textStyle ?? sg.content.images?.[0]?.textStyle ?? '',
          ids: [sg.id],
          items,
        })
      }
    }
    return [...by.values()].filter((g) => g.items.length)
  }, [q.data, v.id, applied])

  const current: Candidate = useMemo(
    () => ({
      key: 'current',
      kind: 'current',
      url: api.thumbnailUrl(v.id),
      label: 'Current',
      score: baseline,
      metrics: v.thumb,
      checks: v.scores?.thumbnail.checks,
      fileName: `${v.id}-current.jpg`,
    }),
    [v.id, v.thumb, v.scores, baseline],
  )

  const generated = useMemo(() => groups.flatMap((g) => g.items), [groups])
  const ordered = useMemo(() => (order === 'score' ? [...generated].sort((a, b) => b.score - a.score) : generated), [generated, order])
  // Uploads are stored files too: mark the ones that were applied.
  const uploadList = useMemo(
    () =>
      uploads.map((c) => {
        const pub = applied.get(c.url) ?? (c.file ? applied.get(`/media/${c.file}`) : undefined)
        return pub === undefined ? c : { ...c, applied: pub ? ('published' as const) : ('chosen' as const) }
      }),
    [uploads, applied],
  )
  const navList = useMemo(() => [...uploadList, ...ordered], [uploadList, ordered])
  const all = useMemo(() => {
    const m = new Map<string, Candidate>()
    for (const c of [current, ...uploadList, ...generated]) m.set(c.key, c)
    return m
  }, [current, uploadList, generated])
  const best = generated.reduce((b, c) => Math.max(b, c.score), 0)

  const jobs = useJobs()
  const running = jobs.filter((j) => j.type === 'thumbgen' && j.videoId === v.id && isActive(j))

  // Drop selections that no longer exist (deleted batch, removed upload).
  useEffect(() => {
    setSel((s) => (s.keys.every((k) => all.has(k)) ? s : { ...s, keys: s.keys.filter((k) => all.has(k)) }))
  }, [all])

  const max = sel.mode === 'compare' ? 4 : 3
  const toggle = (key: string) =>
    setSel((s) => {
      if (s.keys.includes(key)) return { ...s, keys: s.keys.filter((k) => k !== key) }
      if (s.keys.length >= max) {
        toast.message(sel.mode === 'compare' ? 'Compare up to 4 images' : 'YouTube Test & Compare takes up to 3 images')
        return s
      }
      return { ...s, keys: [...s.keys, key] }
    })
  const selected = sel.keys.map((k) => all.get(k)).filter(Boolean) as Candidate[]

  const del = useMutation({
    mutationFn: async (g: Group) => {
      for (const id of g.ids) await api.deleteSuggestion(id)
    },
    onSuccess: () => {
      toast.success('Batch deleted')
      setDelGroup(null)
      qc.invalidateQueries({ queryKey: ['suggestions'] })
    },
    onError: (e: Error) => toast.error('Could not delete', { description: e.message }),
  })

  const viewing = viewKey ? all.get(viewKey) : undefined
  const applying = applyKey ? all.get(applyKey) : undefined
  const total = generated.length + uploads.length

  const tileProps = (c: Candidate) => ({
    c,
    baseline,
    phone: view === 'phone',
    selecting: !!sel.mode,
    selIndex: sel.keys.indexOf(c.key),
    selLabel: (sel.mode === 'ab' ? 'letter' : 'number') as 'letter' | 'number',
    onToggle: () => toggle(c.key),
    onOpen: () => setViewKey(c.key),
    onApply: canApply(c) ? () => setApplyKey(c.key) : undefined,
    onRemove: c.kind === 'upload' ? () => onRemoveUpload(c.key) : undefined,
    providerLabel: c.provider ? providerName(c.provider) : undefined,
  })

  const gridCls = view === 'phone' ? 'flex flex-wrap gap-4' : 'grid gap-4 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4'

  return (
    <Card>
      <CardHeader
        title="Results"
        subtitle={
          total
            ? `${generated.length} generated${uploads.length ? ` · ${uploads.length} uploaded` : ''}${best ? ` · best ${best.toFixed(1)}` : ''}${baseline ? ` vs current ${baseline.toFixed(1)}` : ''}`
            : 'Generated and uploaded candidates, scored against the current thumbnail'
        }
        icon={<GalleryHorizontalEnd className="size-4" />}
        actions={
          total > 0 && (
            <>
              <Segmented<'batch' | 'score'>
                size="sm"
                value={order}
                onChange={setOrder}
                options={[
                  { value: 'batch', label: 'By batch' },
                  { value: 'score', label: 'Best first' },
                ]}
              />
              <Segmented<'grid' | 'phone'>
                size="sm"
                value={view}
                onChange={setView}
                options={[
                  { value: 'grid', label: 'Large', icon: <LayoutGrid className="size-3.5" /> },
                  { value: 'phone', label: 'Phone size', icon: <Smartphone className="size-3.5" /> },
                ]}
              />
              {!sel.mode && (
                <>
                  <Button size="sm" variant="secondary" icon={<GitCompareArrows className="size-3.5" />} onClick={() => setSel({ mode: 'compare', keys: ['current'] })}>
                    Compare
                  </Button>
                  <Button size="sm" variant="secondary" icon={<FlaskConical className="size-3.5" />} onClick={() => setSel({ mode: 'ab', keys: [] })}>
                    A/B test pack
                  </Button>
                </>
              )}
            </>
          )
        }
      />
      <CardBody className="space-y-6">
        {view === 'phone' && total > 0 && (
          <p className="-mt-2 text-[12.5px] text-fg-3">
            Real phone-feed size (168×94). If you cannot tell what the image is about at this size, neither can the viewer.
          </p>
        )}

        {sel.mode && (
          <div className="space-y-2">
            <div className="text-[11.5px] font-semibold tracking-[0.06em] text-fg-3 uppercase">Baseline</div>
            <div className={gridCls}>
              <CandidateTile {...tileProps(current)} />
            </div>
          </div>
        )}

        {running.map((j) => (
          <PendingBatch key={j.id} job={j} phone={view === 'phone'} />
        ))}

        {uploads.length > 0 && (
          <section className="space-y-3">
            <GroupHeader
              icon={
                <span className="flex size-6 items-center justify-center rounded-md bg-surface-3 text-fg-2">
                  <ImageUp className="size-3.5" />
                </span>
              }
              title="Your uploads"
              sub="Stored as 1280×720 JPEG · compare, test, mark as chosen or publish"
            />
            <div className={gridCls}>
              {uploadList.map((c) => (
                <CandidateTile key={c.key} {...tileProps(c)} />
              ))}
            </div>
          </section>
        )}

        {q.isLoading && (
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
            {Array.from({ length: 3 }).map((_, i) => (
              <Skeleton key={i} className="aspect-video" />
            ))}
          </div>
        )}
        {q.error && <ErrorState error={q.error} onRetry={() => q.refetch()} />}

        {!q.isLoading && !q.error && generated.length === 0 && running.length === 0 && uploads.length === 0 && (
          <EmptyState
            icon={<WandSparkles />}
            title="No candidates yet"
            description="Generate thumbnails above, or upload your own design to score it against the current one."
          />
        )}

        {order === 'score' && ordered.length > 0 && (
          <div className={gridCls}>
            {ordered.map((c) => (
              <CandidateTile key={c.key} {...tileProps(c)} />
            ))}
          </div>
        )}

        {order === 'batch' &&
          groups.map((g) => {
            const top = g.items.reduce((b, c) => Math.max(b, c.score), 0)
            return (
              <section key={g.key} className="space-y-3">
                <GroupHeader
                  icon={<ImageProviderIcon id={g.provider} />}
                  title={
                    <>
                      {providerName(g.provider)}
                      {g.model && <span className="font-normal text-fg-3"> · {g.model}</span>}
                    </>
                  }
                  sub={
                    <span className="inline-flex flex-wrap items-center gap-x-2 gap-y-1">
                      <span>
                        {g.items.length} image{g.items.length === 1 ? '' : 's'} · {ago(g.createdAt)}
                      </span>
                      {top > 0 && (
                        <span className="inline-flex items-center gap-1">
                          best <ScorePill value={top} size="sm" />
                          {baseline > 0 && <Delta value={top - baseline} />}
                        </span>
                      )}
                    </span>
                  }
                  prompt={g.prompt}
                  actions={
                    <Menu
                      trigger={
                        <IconButton label="Batch actions" size="sm">
                          <MoreHorizontal className="size-4" />
                        </IconButton>
                      }
                      items={[
                        { label: g.text ? 'Reuse this prompt and text' : 'Reuse this prompt', icon: <RotateCcw />, onSelect: () => onReusePrompt(g.prompt, g.text ?? '', g.textStyle ?? ''), disabled: !g.prompt },
                        {
                          label: 'Copy prompt',
                          icon: <Copy />,
                          disabled: !g.prompt,
                          onSelect: () => {
                            navigator.clipboard?.writeText(g.prompt).then(() => toast.success('Prompt copied'))
                          },
                        },
                        { separator: true, label: '' },
                        { label: 'Delete batch', icon: <Trash2 />, danger: true, onSelect: () => setDelGroup(g) },
                      ]}
                    />
                  }
                />
                <div className={gridCls}>
                  {g.items.map((c) => (
                    <CandidateTile key={c.key} {...tileProps(c)} />
                  ))}
                </div>
              </section>
            )
          })}
      </CardBody>

      <SelectionTray
        mode={sel.mode}
        selected={selected}
        max={max}
        onCancel={() => setSel({ mode: null, keys: [] })}
        onClear={() => setSel((s) => ({ ...s, keys: [] }))}
        onRemove={(k) => toggle(k)}
        onGo={() => (sel.mode === 'compare' ? setCompareOpen(true) : setAbOpen(true))}
      />

      <CompareDialog open={compareOpen} onOpenChange={setCompareOpen} candidates={selected} detail={detail} baseline={baseline} />
      <ABPackDialog open={abOpen} onOpenChange={setAbOpen} candidates={selected} detail={detail} baseline={baseline} />
      {viewing && (
        <ImageDetailDialog
          c={viewing}
          detail={detail}
          baseline={baseline}
          list={navList}
          onNavigate={setViewKey}
          onClose={() => setViewKey(null)}
          onApply={canApply(viewing) ? () => setApplyKey(viewing.key) : undefined}
          onCompare={() => {
            setSel({ mode: 'compare', keys: viewing.key === 'current' ? ['current'] : ['current', viewing.key] })
            setViewKey(null)
            setCompareOpen(true)
          }}
          providerLabel={viewing.provider ? providerName(viewing.provider) : undefined}
        />
      )}
      {applying && <ApplyDialog c={applying} detail={detail} baseline={baseline} onClose={() => setApplyKey(null)} />}
      <ConfirmDialog
        open={!!delGroup}
        onOpenChange={(o) => !o && setDelGroup(null)}
        title="Delete this batch?"
        description={delGroup ? `${delGroup.items.length} generated image(s) from ${providerName(delGroup.provider)}.` : undefined}
        loading={del.isPending}
        onConfirm={() => delGroup && del.mutate(delGroup)}
      />
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* Pieces                                                              */
/* ------------------------------------------------------------------ */

/** Generated images apply through their suggestion; uploads through their stored file. */
const canApply = (c: Candidate) => (c.kind === 'generated' && !!c.suggestionId) || (c.kind === 'upload' && !!c.file)

function GroupHeader({ icon, title, sub, prompt, actions }: { icon: ReactNode; title: ReactNode; sub?: ReactNode; prompt?: string; actions?: ReactNode }) {
  const [open, setOpen] = useState(false)
  return (
    <div className="flex items-start gap-3">
      <div className="mt-0.5">{icon}</div>
      <div className="min-w-0 flex-1">
        <div className="truncate text-[13.5px] font-semibold text-fg">{title}</div>
        {sub && <div className="mt-0.5 text-[12px] text-fg-3">{sub}</div>}
        {prompt && (
          <button
            type="button"
            onClick={() => setOpen((o) => !o)}
            aria-expanded={open}
            className={cn('mt-1 block max-w-4xl text-left text-[12.5px] text-fg-2 hover:text-fg', !open && 'line-clamp-1')}
            title={open ? undefined : 'Show the full prompt'}
          >
            “{prompt}”
          </button>
        )}
      </div>
      {actions}
    </div>
  )
}

function PendingBatch({ job, phone }: { job: Job; phone: boolean }) {
  const n = Math.max(1, Math.min(6, Number(/(\d+)\s*image/.exec(job.title)?.[1] ?? 2)))
  return (
    <section className="space-y-3 animate-fade-in" aria-live="polite">
      <div className="flex items-center gap-3">
        <span className="flex size-6 items-center justify-center rounded-md bg-accent-soft text-accent">
          <WandSparkles className="size-3.5 animate-pulse-soft" />
        </span>
        <div className="min-w-0 flex-1">
          <div className="truncate text-[13.5px] font-semibold text-fg">{job.title}</div>
          <div className="mt-1 flex items-center gap-3">
            <Progress value={Math.max(0.04, job.progress)} className="max-w-sm" />
            <span className="truncate text-[12px] text-fg-3">{job.message || 'Starting…'}</span>
          </div>
        </div>
      </div>
      <div className={phone ? 'flex flex-wrap gap-4' : 'grid gap-4 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4'}>
        {Array.from({ length: n }).map((_, i) => (
          <div key={i} className={cn('skeleton rounded-xl', phone ? 'h-[94px] w-[168px]' : 'aspect-video')} />
        ))}
      </div>
    </section>
  )
}

const LETTERS = ['A', 'B', 'C', 'D']

function CandidateTile({
  c,
  baseline,
  phone,
  selecting,
  selIndex,
  selLabel,
  onToggle,
  onOpen,
  onApply,
  onRemove,
  providerLabel,
}: {
  c: Candidate
  baseline: number
  phone: boolean
  selecting: boolean
  selIndex: number
  selLabel: 'letter' | 'number'
  onToggle: () => void
  onOpen: () => void
  onApply?: () => void
  onRemove?: () => void
  providerLabel?: string
}) {
  const selected = selIndex >= 0
  const [copied, copy] = useCopy()
  const delta = c.kind !== 'current' && baseline > 0 && c.score > 0 ? c.score - baseline : null
  const mark = selected && (
    <span className="flex size-6 items-center justify-center rounded-full bg-accent text-[12px] font-bold text-accent-fg shadow-lg">
      {selLabel === 'letter' ? LETTERS[selIndex] : selIndex + 1}
    </span>
  )
  const appliedBadge = c.applied && (
    <Badge tone={c.applied === 'published' ? 'good' : 'accent'} icon={<BadgeCheck />} className="border-transparent">
      {c.applied === 'published' ? 'Published' : 'Chosen'}
    </Badge>
  )

  if (phone) {
    return (
      <div className="w-[168px] space-y-1.5">
        <button
          type="button"
          onClick={selecting ? onToggle : onOpen}
          aria-pressed={selecting ? selected : undefined}
          aria-label={selecting ? `Select ${candidateTitle(c)}` : `Open ${candidateTitle(c)}`}
          className={cn(
            'relative block h-[94px] w-[168px] overflow-hidden rounded-md outline-none focus-visible:ring-2 focus-visible:ring-accent',
            selected && 'ring-2 ring-accent ring-offset-2 ring-offset-[var(--surface)]',
          )}
        >
          <img src={c.url} alt="" loading="lazy" className="size-full object-cover" />
          {mark && <span className="absolute top-1 right-1">{mark}</span>}
        </button>
        <div className="flex items-center gap-1.5">
          <ScorePill value={c.score} size="sm" />
          {delta !== null && <Delta value={delta} />}
        </div>
      </div>
    )
  }

  return (
    <div
      className={cn(
        'group relative overflow-hidden rounded-xl border bg-surface-2 transition-[border-color,box-shadow,transform] duration-200 hover:-translate-y-0.5 hover:shadow-xl',
        selected ? 'border-accent ring-1 ring-accent' : 'border-line hover:border-line-strong',
      )}
    >
      <button
        type="button"
        onClick={selecting ? onToggle : onOpen}
        aria-pressed={selecting ? selected : undefined}
        aria-label={selecting ? `Select ${candidateTitle(c)}` : `Open ${candidateTitle(c)} full size`}
        className="relative block aspect-video w-full overflow-hidden bg-surface-3 outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-inset"
      >
        <img src={c.url} alt="" loading="lazy" className="size-full object-cover transition-transform duration-500 group-hover:scale-[1.025]" />
        <span className="absolute top-2 left-2">
          <ScorePill value={c.score} size="sm" className="border-transparent bg-black/75 text-white backdrop-blur" />
        </span>
        <span className="absolute top-2 right-2 flex items-center gap-1.5">
          {appliedBadge}
          {mark}
          {selecting && !selected && <span className="size-6 rounded-full border-2 border-white/80 bg-black/30" />}
        </span>
        {/* hover reveal */}
        <span className="pointer-events-none absolute inset-x-0 bottom-0 translate-y-2 bg-gradient-to-t from-black/90 via-black/60 to-transparent px-3 pt-8 pb-2.5 text-left opacity-0 transition-all duration-200 group-hover:translate-y-0 group-hover:opacity-100 group-focus-within:translate-y-0 group-focus-within:opacity-100">
          {(providerLabel || c.model) && (
            <span className="mb-1.5 block truncate text-[11px] font-medium text-white/70">
              {c.kind === 'current' ? 'Live thumbnail' : [providerLabel, c.model].filter(Boolean).join(' · ')}
            </span>
          )}
          <OverlayMetrics metrics={c.metrics} />
        </span>
      </button>
      <div className="flex items-center justify-between gap-2 px-3 py-2">
        <span className="flex min-w-0 items-center gap-1.5">
          {c.kind === 'current' ? (
            <span className="text-[12.5px] font-medium text-fg">Current thumbnail</span>
          ) : (
            <>
              {delta !== null ? <Delta value={delta} /> : <span className="text-[11.5px] text-fg-3">{c.kind === 'upload' ? 'Upload' : '–'}</span>}
              <span className="truncate text-[11.5px] text-fg-3">{c.kind === 'upload' ? c.label : `vs current`}</span>
            </>
          )}
        </span>
        {!selecting && (
          <span className="flex shrink-0 items-center gap-0.5">
            <IconButton label="Full size" size="sm" onClick={onOpen}>
              <Maximize2 className="size-3.5" />
            </IconButton>
            <IconButton label="Download" size="sm" onClick={() => downloadFile(c.url, c.fileName)}>
              <Download className="size-3.5" />
            </IconButton>
            {c.prompt && (
              <IconButton label={copied ? 'Copied' : 'Copy prompt'} size="sm" onClick={() => copy(c.prompt ?? '')}>
                {copied ? <Check className="size-3.5 text-good-text" /> : <Copy className="size-3.5" />}
              </IconButton>
            )}
            {onRemove && (
              <IconButton label="Remove upload" size="sm" onClick={onRemove}>
                <X className="size-3.5" />
              </IconButton>
            )}
            {onApply && (
              <Button size="xs" variant="subtle" className="ml-1" onClick={onApply}>
                Use
              </Button>
            )}
          </span>
        )}
      </div>
    </div>
  )
}

function SelectionTray({
  mode,
  selected,
  max,
  onCancel,
  onClear,
  onRemove,
  onGo,
}: {
  mode: SelMode | null
  selected: Candidate[]
  max: number
  onCancel: () => void
  onClear: () => void
  onRemove: (key: string) => void
  onGo: () => void
}) {
  const enough = selected.length >= 2
  return (
    <AnimatePresence>
      {mode && (
        <motion.div
          initial={{ y: 80, opacity: 0 }}
          animate={{ y: 0, opacity: 1 }}
          exit={{ y: 80, opacity: 0 }}
          transition={{ type: 'spring', stiffness: 380, damping: 32 }}
          className="fixed bottom-5 left-1/2 z-40 w-[min(760px,calc(100vw-2rem))] -translate-x-1/2"
        >
          <div className="flex items-center gap-3 rounded-2xl border border-line-strong bg-surface/95 p-2.5 pl-4 shadow-2xl backdrop-blur">
            <div className="min-w-0">
              <div className="text-[13px] font-semibold text-fg">{mode === 'compare' ? 'Compare' : 'A/B test pack'}</div>
              <div className="text-[11.5px] text-fg-3">
                {selected.length}/{max} selected · {mode === 'compare' ? 'pick 2-4 incl. the current one' : 'pick 2-3 for YouTube Test & Compare'}
              </div>
            </div>
            <div className="flex min-w-0 flex-1 items-center gap-2 overflow-x-auto">
              {selected.map((c, i) => (
                <span key={c.key} className="group/chip relative shrink-0">
                  <img src={c.url} alt="" className="h-10 w-[71px] rounded-md border border-line object-cover" />
                  <span className="absolute top-0.5 left-0.5 rounded bg-black/75 px-1 text-[10px] font-bold text-white">
                    {mode === 'ab' ? LETTERS[i] : i + 1}
                  </span>
                  <button
                    type="button"
                    aria-label={`Remove ${candidateTitle(c)}`}
                    onClick={() => onRemove(c.key)}
                    className="absolute -top-1.5 -right-1.5 hidden size-4 items-center justify-center rounded-full bg-surface-3 text-fg shadow group-hover/chip:flex focus:flex"
                  >
                    <X className="size-3" />
                  </button>
                </span>
              ))}
              {selected.length === 0 && <span className="text-[12px] text-fg-3">Click images to select them</span>}
            </div>
            {selected.length > 0 && (
              <Button size="sm" variant="ghost" onClick={onClear}>
                Clear
              </Button>
            )}
            <Button size="sm" variant="ghost" onClick={onCancel}>
              Cancel
            </Button>
            <Tooltip content={enough ? undefined : 'Select at least 2 images'}>
              <span>
                <Button size="sm" variant="primary" disabled={!enough} onClick={onGo} icon={mode === 'compare' ? <GitCompareArrows className="size-3.5" /> : <FlaskConical className="size-3.5" />}>
                  {mode === 'compare' ? 'Compare' : 'Build pack'}
                </Button>
              </span>
            </Tooltip>
          </div>
        </motion.div>
      )}
    </AnimatePresence>
  )
}

/* ------------------------------------------------------------------ */
/* Full-size view                                                      */
/* ------------------------------------------------------------------ */

function ImageDetailDialog({
  c,
  detail,
  baseline,
  list,
  onNavigate,
  onClose,
  onApply,
  onCompare,
  providerLabel,
}: {
  c: Candidate
  detail: VideoDetail
  baseline: number
  list: Candidate[]
  onNavigate: (key: string) => void
  onClose: () => void
  onApply?: () => void
  onCompare: () => void
  providerLabel?: string
}) {
  const [detect, setDetect] = useState(false)
  const i = list.findIndex((x) => x.key === c.key)
  const prev = i > 0 ? list[i - 1] : undefined
  const next = i >= 0 && i < list.length - 1 ? list[i + 1] : undefined
  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null
      if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA')) return
      if (e.key === 'ArrowLeft' && prev) onNavigate(prev.key)
      if (e.key === 'ArrowRight' && next) onNavigate(next.key)
    }
    window.addEventListener('keydown', on)
    return () => window.removeEventListener('keydown', on)
  }, [prev, next, onNavigate])
  const delta = c.kind !== 'current' && baseline > 0 && c.score > 0 ? c.score - baseline : null

  return (
    <Dialog
      open
      onOpenChange={(o) => !o && onClose()}
      size="full"
      title={candidateTitle(c)}
      description={
        c.kind === 'generated'
          ? `${providerLabel ?? c.provider ?? ''}${c.model ? ` · ${c.model}` : ''}${c.createdAt ? ` · ${ago(c.createdAt)}` : ''}`
          : c.kind === 'upload'
            ? c.file
              ? 'Your upload - stored as a 1280×720 JPEG'
              : 'Your upload - scored only'
            : 'The live thumbnail'
      }
    >
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_340px]">
        <div className="space-y-3">
          <div className="relative">
            <ThumbnailStage src={c.url} metrics={c.metrics} showDetections={detect} durationSec={detail.video.durationSec} />
            {prev && (
              <button
                type="button"
                aria-label="Previous image"
                onClick={() => onNavigate(prev.key)}
                className="absolute top-1/2 left-2 flex size-9 -translate-y-1/2 items-center justify-center rounded-full bg-black/60 text-white backdrop-blur transition hover:bg-black/80"
              >
                <ChevronLeft className="size-5" />
              </button>
            )}
            {next && (
              <button
                type="button"
                aria-label="Next image"
                onClick={() => onNavigate(next.key)}
                className="absolute top-1/2 right-2 flex size-9 -translate-y-1/2 items-center justify-center rounded-full bg-black/60 text-white backdrop-blur transition hover:bg-black/80"
              >
                <ChevronRight className="size-5" />
              </button>
            )}
          </div>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <Button size="sm" variant={detect ? 'subtle' : 'ghost'} icon={<ScanFace className="size-3.5" />} onClick={() => setDetect((d) => !d)}>
              {detect ? 'Hide detections' : 'Show detections'}
            </Button>
            {detect ? <DetectionLegend /> : list.length > 1 && i >= 0 && <span className="text-[12px] text-fg-3">{i + 1} of {list.length} · ← → to browse</span>}
          </div>
          <PhoneSizePreview src={c.url} />
        </div>

        <div className="space-y-5">
          <div className="flex items-center gap-4">
            <ScoreRing value={c.score} size={96} stroke={8} />
            <div>
              <div className="text-[12px] text-fg-3">Thumbnail score</div>
              <BandBadge value={c.score} className="mt-1 text-[13.5px]" />
              {delta !== null && (
                <div className="mt-1 flex items-center gap-1.5 text-[12px] text-fg-3">
                  <Delta value={delta} /> vs current ({baseline.toFixed(1)})
                </div>
              )}
              {c.applied && (
                <Badge tone={c.applied === 'published' ? 'good' : 'accent'} icon={<BadgeCheck />} className="mt-2">
                  {c.applied === 'published' ? 'Published to YouTube' : 'Marked as chosen'}
                </Badge>
              )}
            </div>
          </div>
          <MetricGrid metrics={c.metrics} />
          {(c.checks ?? []).length > 0 && (
            <div className="rounded-xl border border-line px-3">
              <CheckList checks={c.checks} hidePassed compact />
            </div>
          )}
          {c.prompt && (
            <div>
              <div className="mb-1.5 flex items-center justify-between">
                <span className="text-[11px] font-semibold tracking-[0.06em] text-fg-3 uppercase">Prompt</span>
                <CopyButton text={c.prompt} size="xs" variant="ghost" />
              </div>
              <p className="max-h-36 overflow-y-auto rounded-lg border border-line bg-surface-2 p-2.5 font-mono text-[11.5px] leading-relaxed text-fg-2">{c.prompt}</p>
            </div>
          )}
          <div className="flex flex-wrap gap-2">
            {onApply && (
              <Button variant="brand" icon={<UploadCloud className="size-4" />} onClick={onApply}>
                Use as thumbnail
              </Button>
            )}
            {c.kind !== 'current' && (
              <Button variant="secondary" icon={<GitCompareArrows className="size-4" />} onClick={onCompare}>
                Compare with current
              </Button>
            )}
            <Button variant="ghost" icon={<Download className="size-4" />} onClick={() => downloadFile(c.url, c.fileName)}>
              Download
            </Button>
          </div>
        </div>
      </div>
    </Dialog>
  )
}

/* ------------------------------------------------------------------ */
/* Apply                                                               */
/* ------------------------------------------------------------------ */

function ApplyDialog({ c, detail, baseline, onClose }: { c: Candidate; detail: VideoDetail; baseline: number; onClose: () => void }) {
  const qc = useQueryClient()
  const v = detail.video
  const accounts = useYtAccounts()
  const canPublish = (accounts.data ?? []).some((a) => a.channelId === v.channelId)
  const [publish, setPublish] = useState(false)
  const m = useMutation({
    mutationFn: () =>
      c.kind === 'upload'
        ? api.publish(v.id, { image: c.file, publish })
        : api.applySuggestion(c.suggestionId as number, { fields: ['thumbnail'], imageIndex: c.imageIndex ?? 0, publish }),
    onSuccess: (r) => {
      toast.success(r.published ? 'Published to YouTube' : 'Marked as the chosen thumbnail', {
        description: r.published ? 'The studio re-analyzes the video in a few seconds.' : 'Recorded in the change history. Upload it in YouTube Studio when ready.',
      })
      qc.invalidateQueries({ queryKey: ['suggestions'] })
      qc.invalidateQueries({ queryKey: ['video', v.id] })
      onClose()
    },
    onError: (e: Error) => toast.error(publish ? 'Publishing failed' : 'Could not apply', { description: e.message }),
  })
  const delta = baseline > 0 && c.score > 0 ? c.score - baseline : null

  return (
    <Dialog
      open
      onOpenChange={(o) => !o && onClose()}
      size="lg"
      title="Use as thumbnail"
      description={v.title}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant={publish ? 'brand' : 'primary'} loading={m.isPending} disabled={!canApply(c) || (publish && !canPublish)} onClick={() => m.mutate()}>
            {publish ? 'Publish now' : 'Mark as chosen'}
          </Button>
        </>
      }
    >
      <div className="space-y-5">
        <div className="grid grid-cols-[1fr_auto_1fr] items-center gap-3">
          <figure className="space-y-1.5">
            <img src={api.thumbnailUrl(v.id)} alt="" className="aspect-video w-full rounded-lg border border-line object-cover opacity-80" />
            <figcaption className="flex items-center justify-between text-[12px] text-fg-3">
              Current <ScorePill value={baseline} size="sm" />
            </figcaption>
          </figure>
          <ChevronRight className="size-5 text-fg-3" aria-hidden />
          <figure className="space-y-1.5">
            <img src={c.url} alt="" className="aspect-video w-full rounded-lg border border-accent object-cover" />
            <figcaption className="flex items-center justify-between text-[12px] text-fg-3">
              New
              <span className="flex items-center gap-1.5">
                <ScorePill value={c.score} size="sm" />
                {delta !== null && <Delta value={delta} />}
              </span>
            </figcaption>
          </figure>
        </div>

        <div role="radiogroup" aria-label="How to apply" className="grid gap-2.5 sm:grid-cols-2">
          <OptionCard
            selected={!publish}
            onSelect={() => setPublish(false)}
            title="Mark as chosen"
            text="Records the choice in the change history and reports. You upload the image in YouTube Studio yourself."
          />
          {canPublish ? (
            <OptionCard
              selected={publish}
              onSelect={() => setPublish(true)}
              title="Publish to YouTube"
              text="Uploads it as the video's thumbnail through the connected channel, then re-scores the video."
            />
          ) : (
            <Tooltip
              content={
                accounts.isLoading
                  ? 'Checking connected channels…'
                  : 'This channel is not connected for publishing. Connect it in Settings → Publishing.'
              }
            >
              <div>
                <OptionCard
                  selected={false}
                  disabled
                  title="Publish to YouTube"
                  text={
                    <>
                      Needs this channel connected with Google.{' '}
                      <Link to="/settings?tab=publishing" className="inline-flex items-center gap-0.5 font-medium text-accent hover:underline">
                        Settings → Publishing <ArrowUpRight className="size-3" />
                      </Link>
                    </>
                  }
                />
              </div>
            </Tooltip>
          )}
        </div>
      </div>
    </Dialog>
  )
}

function OptionCard({ selected, onSelect, title, text, disabled }: { selected: boolean; onSelect?: () => void; title: string; text: ReactNode; disabled?: boolean }) {
  return (
    <div
      role="radio"
      aria-checked={selected}
      aria-disabled={disabled}
      tabIndex={disabled ? -1 : 0}
      onClick={() => !disabled && onSelect?.()}
      onKeyDown={(e) => {
        if (!disabled && (e.key === 'Enter' || e.key === ' ')) {
          e.preventDefault()
          onSelect?.()
        }
      }}
      className={cn(
        'h-full rounded-xl border p-3.5 transition-colors outline-none focus-visible:ring-2 focus-visible:ring-accent/40',
        disabled ? 'cursor-not-allowed border-line bg-surface-2 opacity-60' : 'cursor-pointer hover:border-line-strong',
        selected ? 'border-accent bg-accent-soft' : 'border-line bg-surface-2',
      )}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="text-[13.5px] font-semibold text-fg">{title}</span>
        <span className={cn('flex size-4 items-center justify-center rounded-full border', selected ? 'border-accent bg-accent' : 'border-line-strong')}>
          {selected && <span className="size-1.5 rounded-full bg-white" />}
        </span>
      </div>
      <p className="mt-1 text-[12.5px] text-fg-3">{text}</p>
    </div>
  )
}
