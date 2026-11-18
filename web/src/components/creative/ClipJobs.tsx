// Clip jobs list with live progress, and the Shorts gallery of a job.
import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { AnimatePresence, motion } from 'motion/react'
import {
  AlertTriangle,
  CheckCircle2,
  ChevronDown,
  CircleDashed,
  ClipboardCopy,
  Clock,
  Download,
  Film,
  Hash,
  Link2,
  Loader2,
  Package,
  Pencil,
  Scissors,
  Sparkles,
  XCircle,
} from 'lucide-react'
import { api } from '@/lib/api'
import { ago, bandColor, cn, duration } from '@/lib/format'
import { trackJob, useJobs } from '@/lib/live'
import { useCopy, useDebounced } from '@/lib/hooks'
import type { Clip, ClipJob, JobStatus } from '@/lib/types'
import { Badge, Button, Card, CardBody, CardHeader, CopyButton, EmptyState, ErrorState, IconButton, Menu, Progress, Skeleton, Tooltip } from '@/components/ui'
import { PlatformRow, RatingBadge, RatingDialog, useClipReview } from './ClipRating'
import { ScorePill } from '@/components/score'
import { truncateUrl } from '@/components/domain'

const STATUS: Record<JobStatus, { label: string; tone: 'neutral' | 'info' | 'good' | 'critical'; icon: typeof CheckCircle2 }> = {
  queued: { label: 'Queued', tone: 'neutral', icon: CircleDashed },
  running: { label: 'Cutting', tone: 'info', icon: Loader2 },
  done: { label: 'Ready', tone: 'good', icon: CheckCircle2 },
  error: { label: 'Failed', tone: 'critical', icon: XCircle },
  canceled: { label: 'Canceled', tone: 'neutral', icon: XCircle },
}

const running = (j: ClipJob) => j.status === 'queued' || j.status === 'running'

export function useClipJobs() {
  return useQuery({
    queryKey: ['clip-jobs'],
    queryFn: () => api.clipJobs(),
    refetchInterval: (q) => ((q.state.data ?? []).some(running) ? 4000 : false),
  })
}

export function ClipJobsCard({
  q,
  expanded,
  onToggle,
  onCreate,
}: {
  q: ReturnType<typeof useClipJobs>
  expanded: string[]
  onToggle: (id: string) => void
  onCreate: () => void
}) {
  const list = q.data ?? []
  const active = list.filter(running).length
  const clips = list.reduce((n, j) => n + (j.clips ?? []).length, 0)
  return (
    <Card>
      <CardHeader
        title="Shorts jobs"
        subtitle={list.length ? `${list.length} job${list.length === 1 ? '' : 's'} · ${clips} clip${clips === 1 ? '' : 's'}${active ? ` · ${active} running` : ''}` : 'Every long video you sent to the clip system'}
        icon={<Film className="size-4" />}
      />
      <CardBody className="space-y-2.5">
        {q.isLoading &&
          Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-[76px]" />)}
        {q.error && <ErrorState error={q.error} onRetry={() => q.refetch()} />}
        {!q.isLoading && !q.error && list.length === 0 && (
          <EmptyState
            icon={<Scissors />}
            title="No Shorts yet"
            description="Send a long video to your clip system: it finds the strongest moments, reframes them to vertical and burns in captions. The clips land here with titles, descriptions and tags."
            action={
              <Button variant="brand" icon={<Scissors className="size-4" />} onClick={onCreate}>
                Create your first Shorts
              </Button>
            }
          />
        )}
        {list.map((j) => (
          <JobRow key={j.id} job={j} open={expanded.includes(j.id)} onToggle={() => onToggle(j.id)} />
        ))}
      </CardBody>
    </Card>
  )
}

function ytId(url: string): string {
  const m = /(?:v=|youtu\.be\/|shorts\/|embed\/|live\/)([A-Za-z0-9_-]{11})/.exec(url)
  return m ? m[1] : ''
}

function useSourceTitle(job: ClipJob): { title: string; fromUrl: boolean } {
  const jobs = useJobs()
  const fromJob = jobs.find((x) => x.type === 'clips' && !!job.videoId && x.videoId === job.videoId)?.title.replace(/^Shorts\s*·\s*/, '')
  const v = useQuery({
    queryKey: ['video', job.videoId],
    queryFn: () => api.video(job.videoId),
    enabled: !!job.videoId && !fromJob,
    staleTime: 10 * 60_000,
    retry: false,
  })
  const known = v.data?.video.title || fromJob
  return known ? { title: known, fromUrl: false } : { title: truncateUrl(job.sourceUrl || '', 70) || 'Untitled source', fromUrl: true }
}

function JobRow({ job, open, onToggle }: { job: ClipJob; open: boolean; onToggle: () => void }) {
  const { title, fromUrl } = useSourceTitle(job)
  const clips = job.clips ?? []
  const s = STATUS[job.status] ?? STATUS.queued
  const Icon = s.icon
  const yid = job.videoId || ytId(job.sourceUrl || '')
  const thumb = job.videoId ? api.thumbnailUrl(job.videoId) : yid ? `https://i.ytimg.com/vi/${yid}/mqdefault.jpg` : ''
  const isRunning = running(job)
  return (
    <div className={cn('overflow-hidden rounded-xl border transition-colors', open ? 'border-line-strong bg-surface' : 'border-line bg-surface-2 hover:border-line-strong')}>
      <button type="button" onClick={onToggle} aria-expanded={open} className="flex w-full items-center gap-3.5 p-3 text-left outline-none focus-visible:ring-2 focus-visible:ring-accent/40 focus-visible:ring-inset">
        <span className="relative aspect-video w-[104px] shrink-0 overflow-hidden rounded-lg bg-surface-3">
          {thumb ? (
            <img src={thumb} alt="" loading="lazy" referrerPolicy="no-referrer" className="size-full object-cover" />
          ) : (
            <span className="flex size-full items-center justify-center text-fg-3">
              <Link2 className="size-5" />
            </span>
          )}
          {clips.length > 0 && (
            <span className="absolute right-1 bottom-1 rounded bg-black/80 px-1 text-[10.5px] font-semibold text-white tabular">{clips.length} clips</span>
          )}
        </span>
        <span className="min-w-0 flex-1">
          <span className="flex items-center gap-2">
            <span className="truncate text-[13.5px] font-semibold text-fg">{title}</span>
          </span>
          <span className="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[12px] text-fg-3">
            <span>Created {ago(job.createdAt)}</span>
            {fromUrl ? <span>Pasted URL</span> : !job.videoId && job.sourceUrl && <span className="truncate">{truncateUrl(job.sourceUrl, 48)}</span>}
            {job.status === 'done' && <span>{clips.length} Short{clips.length === 1 ? '' : 's'}</span>}
          </span>
          {isRunning && (
            <span className="mt-2 flex items-center gap-3">
              <Progress value={Math.max(0.03, job.progress)} className="max-w-xs" />
              <span className="shrink-0 text-[11.5px] font-semibold tabular text-fg-2">{Math.round(job.progress * 100)}%</span>
              <span className="truncate text-[12px] text-fg-3">{job.message}</span>
            </span>
          )}
          {job.status === 'error' && job.message && (
            <span className="mt-1 flex items-center gap-1.5 text-[12px] text-critical-text">
              <AlertTriangle className="size-3.5 shrink-0" />
              <span className="truncate">{job.message}</span>
            </span>
          )}
        </span>
        <Badge tone={s.tone} icon={<Icon className={cn(job.status === 'running' && 'animate-spin')} />}>
          {s.label}
        </Badge>
        <ChevronDown className={cn('size-4 shrink-0 text-fg-3 transition-transform duration-200', open && 'rotate-180')} />
      </button>
      <AnimatePresence initial={false}>
        {open && (
          <motion.div
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: 'auto', opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.24, ease: [0.2, 0.8, 0.2, 1] }}
            className="overflow-hidden"
          >
            <div className="border-t border-line p-4">
              {clips.length > 0 ? (
                <ClipsGallery clips={clips} creatorId={job.creatorId} job={job} />
              ) : isRunning ? (
                <div className="grid grid-cols-2 gap-4 md:grid-cols-3 xl:grid-cols-5">
                  {Array.from({ length: 5 }).map((_, i) => (
                    <div key={i} className="space-y-2">
                      <Skeleton className="aspect-[9/16]" />
                      <Skeleton className="h-4 w-4/5" />
                    </div>
                  ))}
                </div>
              ) : (
                <p className="py-4 text-center text-[13px] text-fg-3">
                  {job.status === 'error' ? 'The clip system could not finish this job.' : 'No clips were produced.'}
                </p>
              )}
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}

const isBuiltin = (c: Clip) => (c.url ?? '').includes('engine=builtin')
const viralOf = (c: Clip) => (c.rating ? c.rating.score * 10 : (c.score ?? 0))

function download(url: string) {
  const a = document.createElement('a')
  a.href = url
  a.download = ''
  document.body.appendChild(a)
  a.click()
  a.remove()
}

/** One short video with the strongest opening of each Short. */
function TrailerCard({ job }: { job: ClipJob }) {
  const qc = useQueryClient()
  const make = useMutation({
    mutationFn: () => api.makeTrailer(job.id),
    onSuccess: (j) => trackJob(j, { success: 'The trailer is ready', onDone: () => qc.invalidateQueries({ queryKey: ['clip-jobs'] }) }),
    onError: (e: Error) => toast.error('Could not make the trailer', { description: e.message }),
  })
  const t = job.trailer
  return (
    <div className="flex flex-wrap items-start gap-4 rounded-2xl border border-line bg-surface-2 p-3">
      {t ? (
        <video className="aspect-[9/16] w-40 shrink-0 rounded-xl bg-black object-cover" controls preload="metadata" src={api.trailerUrl(job.id, { v: t.createdAt })} />
      ) : (
        <div className="grid aspect-[9/16] w-40 shrink-0 place-items-center rounded-xl border border-dashed border-line text-fg-3">
          <Film className="size-8" />
        </div>
      )}
      <div className="min-w-[220px] flex-1 space-y-2">
        <div className="text-[14px] font-semibold text-fg">Trailer</div>
        <p className="text-[12.5px] text-fg-2">
          {t
            ? `${Math.round(t.seconds)} seconds, with the strongest opening of ${t.clips} Shorts, the most viral first. Post it first, or send it to the creator.`
            : 'One short video with the strongest opening of each Short, the most viral first. It is made in about a minute.'}
        </p>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant={t ? 'secondary' : 'brand'} icon={<Film className="size-3.5" />} loading={make.isPending} onClick={() => make.mutate()}>
            {t ? 'Make it again' : 'Make a trailer'}
          </Button>
          {t && (
            <a href={api.trailerUrl(job.id, { download: true })} download="trailer.mp4">
              <Button size="sm" variant="secondary" icon={<Download className="size-3.5" />}>
                Download (MP4)
              </Button>
            </a>
          )}
        </div>
      </div>
    </div>
  )
}

function ClipsGallery({ clips, creatorId, job }: { clips: Clip[]; creatorId: number; job: ClipJob }) {
  const sorted = useMemo(() => [...clips].sort((a, b) => viralOf(b) - viralOf(a)), [clips])
  const builtin = clips.some(isBuiltin)
  const [order, setOrder] = useState<'score' | 'time'>('score')
  const list = order === 'score' ? sorted : [...clips].sort((a, b) => a.startSec - b.startSec)
  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-3">
        <span className="text-[12.5px] text-fg-3">
          {clips.length} Short{clips.length === 1 ? '' : 's'} · click play to preview
        </span>
        {builtin && (
          <Menu
            align="start"
            trigger={
              <Button size="sm" variant="secondary" icon={<Package className="size-3.5" />} iconRight={<ChevronDown className="size-3.5" />}>
                Send to the creator
              </Button>
            }
            items={[
              { label: 'Delivery package, Greek page (ZIP)', icon: <Package />, onSelect: () => download(api.clipDeliveryUrl(job.id, [], 'el')) },
              { label: 'Delivery package, English page (ZIP)', icon: <Package />, onSelect: () => download(api.clipDeliveryUrl(job.id, [], 'en')) },
            ]}
          />
        )}
        <span className="flex-1" />
        <span className="inline-flex rounded-lg border border-line bg-surface-2 p-0.5 text-[12px]">
          {(['score', 'time'] as const).map((o) => (
            <button
              key={o}
              type="button"
              onClick={() => setOrder(o)}
              aria-pressed={order === o}
              className={cn('rounded-md px-2.5 py-1 font-medium', order === o ? 'bg-surface-3 text-fg' : 'text-fg-3 hover:text-fg')}
            >
              {o === 'score' ? 'Most viral' : 'Timeline'}
            </button>
          ))}
        </span>
      </div>
      {builtin && clips.length >= 3 && <TrailerCard job={job} />}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4">
        {list.map((c) => (
          <ClipCard key={c.id} clip={c} creatorId={creatorId} jobId={job.id} />
        ))}
      </div>
    </div>
  )
}

function viralityColor(score: number) {
  return bandColor(Math.max(0.1, score / 10))
}

function ClipCard({ clip, creatorId, jobId }: { clip: Clip; creatorId: number; jobId: string }) {
  const builtin = isBuiltin(clip)
  const [ratingOpen, setRatingOpen] = useState(false)
  const review = useClipReview(clip.id)
  const [title, setTitle] = useState(clip.title ?? '')
  useEffect(() => setTitle(clip.title ?? ''), [clip.title])
  const [descOpen, setDescOpen] = useState(false)
  const [copied, copy] = useCopy()
  const tags = clip.tags ?? []
  const desc = clip.description ?? ''
  const debounced = useDebounced(title.trim(), 450)
  const preview = useQuery({
    queryKey: ['score-preview', 'title', debounced, creatorId],
    queryFn: () => api.scorePreview({ title: debounced, creatorId: creatorId || undefined }),
    enabled: debounced.length > 0,
    staleTime: 5 * 60_000,
    retry: false,
  })
  const ts = preview.data?.title
  const failing = (ts?.checks ?? []).filter((c) => c.status === 'fail' || c.status === 'warn').slice(0, 4)
  const score = Math.max(0, Math.min(100, clip.score ?? 0))
  const len = Math.max(0, (clip.endSec ?? 0) - (clip.startSec ?? 0))
  const hashtags = tags.map((t) => `#${t.replace(/\s+/g, '')}`).join(' ')
  const all = [`Title: ${title}`, desc && `Description:\n${desc}`, tags.length ? `Tags: ${tags.join(', ')}` : '', tags.length ? `Hashtags: ${hashtags}` : '']
    .filter(Boolean)
    .join('\n\n')

  return (
    <div className="group flex flex-col overflow-hidden rounded-xl border border-line bg-surface-2 transition-[border-color,box-shadow] duration-200 hover:border-line-strong hover:shadow-xl">
      <div className="relative mx-auto aspect-[9/16] w-full max-w-[300px] overflow-hidden bg-black">
        <video
          controls
          preload="none"
          playsInline
          poster={(clip.thumbUrl || api.clipThumbUrl(clip.id))}
          src={(clip.url || api.clipFileUrl(clip.id))}
          className="size-full object-contain"
          aria-label={`Short: ${title}`}
        />
        <span className="pointer-events-none absolute top-2 left-2 rounded-md bg-black/75 px-1.5 py-0.5 text-[11px] font-semibold text-white tabular backdrop-blur">
          {duration(len)}
        </span>
        {clip.rating ? (
          <button type="button" onClick={() => setRatingOpen(true)} className="absolute top-2 right-2" aria-label="Why this viral score">
            <RatingBadge rating={clip.rating} />
          </button>
        ) : (
          <span className="pointer-events-none absolute top-2 right-2 rounded-md bg-black/75 px-1.5 py-0.5 text-[11px] font-semibold text-white tabular backdrop-blur">
            {Math.round(score)}/100
          </span>
        )}
      </div>
      <div className="flex flex-1 flex-col gap-3 p-3">
        <div>
          <div className="mb-1 flex items-center justify-between gap-2">
            <span className="text-[11px] font-semibold tracking-[0.06em] text-fg-3 uppercase">Title</span>
            <Tooltip
              content={
                ts ? (
                  <span className="block">
                    <span className="block font-medium">Title rubric {ts.score.toFixed(1)} / 10</span>
                    {failing.length ? (
                      failing.map((c) => (
                        <span key={c.id} className="block text-fg-3">
                          · {c.label}
                          {c.detail ? ` - ${c.detail}` : ''}
                        </span>
                      ))
                    ) : (
                      <span className="block text-fg-3">Every title check passes.</span>
                    )}
                  </span>
                ) : (
                  'Live rubric score of the title'
                )
              }
            >
              <span className="inline-flex items-center gap-1.5">
                {preview.isFetching && <Loader2 className="size-3 animate-spin text-fg-3" />}
                <ScorePill value={ts?.score} size="sm" />
              </span>
            </Tooltip>
          </div>
          <textarea
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            rows={2}
            maxLength={100}
            aria-label="Clip title"
            className="w-full resize-none rounded-lg border border-transparent bg-transparent px-1.5 py-1 text-[13.5px] leading-snug font-semibold text-fg transition-colors hover:border-line focus:border-accent focus:bg-surface focus:outline-none"
          />
          <div className="mt-0.5 flex items-center justify-between px-1.5 text-[11px] text-fg-3">
            <span className="tabular">{Array.from(title).length}/100</span>
            <CopyButton text={title} size="xs" variant="ghost" />
          </div>
        </div>

        {clip.rating && <PlatformRow rating={clip.rating} />}
        <div>
          <div className="mb-1 flex items-center justify-between text-[11.5px]">
            <span className="text-fg-3">{clip.rating ? 'AI planner estimate' : 'Virality'}</span>
            <span className="font-semibold tabular text-fg">{Math.round(score)}</span>
          </div>
          <div className="h-1.5 overflow-hidden rounded-full" style={{ background: `color-mix(in oklab, ${viralityColor(score)}, transparent 82%)` }}>
            <div className="h-full rounded-full transition-[width] duration-500" style={{ width: `${Math.max(3, score)}%`, background: viralityColor(score) }} />
          </div>
        </div>

        <div className="flex items-center gap-1.5 text-[12px] text-fg-3">
          <Clock className="size-3.5" />
          <span className="tabular">
            {duration(clip.startSec)} – {duration(clip.endSec)}
          </span>
          <span>· {Math.round(len)} s</span>
        </div>

        {desc && (
          <div>
            <div className="mb-1 flex items-center justify-between">
              <span className="text-[11px] font-semibold tracking-[0.06em] text-fg-3 uppercase">Description</span>
              <CopyButton text={desc} size="xs" variant="ghost" />
            </div>
            <button
              type="button"
              onClick={() => setDescOpen((o) => !o)}
              aria-expanded={descOpen}
              className={cn('w-full text-left text-[12.5px] whitespace-pre-line text-fg-2 hover:text-fg', !descOpen && 'line-clamp-3')}
            >
              {desc}
            </button>
          </div>
        )}

        {tags.length > 0 && (
          <div>
            <div className="mb-1 flex items-center justify-between">
              <span className="text-[11px] font-semibold tracking-[0.06em] text-fg-3 uppercase">Tags</span>
              <CopyButton text={tags.join(', ')} size="xs" variant="ghost" />
            </div>
            <div className="flex flex-wrap gap-1">
              {tags.slice(0, 12).map((t) => (
                <span key={t} className="inline-flex items-center gap-0.5 rounded-md bg-surface-3 px-1.5 py-0.5 text-[11.5px] text-fg-2">
                  <Hash className="size-3 text-fg-3" />
                  {t}
                </span>
              ))}
              {tags.length > 12 && <span className="text-[11.5px] text-fg-3">+{tags.length - 12}</span>}
            </div>
          </div>
        )}

        <div className="mt-auto flex items-center gap-2 border-t border-line pt-3">
          <Button size="sm" variant="secondary" className="flex-1" icon={copied ? <CheckCircle2 className="size-3.5 text-good-text" /> : <ClipboardCopy className="size-3.5" />} onClick={() => copy(all)}>
            {copied ? 'Copied' : 'Copy all metadata'}
          </Button>
          {builtin ? (
            <Menu
              trigger={
                <IconButton label="Download" size="sm">
                  <Download className="size-4" />
                </IconButton>
              }
              items={[
                { label: 'With captions (MP4)', icon: <Download />, onSelect: () => download(api.clipEngineUrl(`clips/${clip.id}/file?variant=captioned`)) },
                { label: 'Clean, no text (MP4)', icon: <Download />, onSelect: () => download(api.clipEngineUrl(`clips/${clip.id}/file?variant=clean`)) },
                { label: 'Captions (SRT)', icon: <Download />, onSelect: () => download(api.clipEngineUrl(`clips/${clip.id}/captions.srt`)) },
                { label: 'Everything (ZIP)', icon: <Package />, onSelect: () => download(api.clipEngineUrl(`clips/${clip.id}/package.zip`)) },
              ]}
            />
          ) : (
            <a
              href={(clip.url || api.clipFileUrl(clip.id))}
              download={`${slug(title) || `short-${clip.id}`}.mp4`}
              aria-label="Download the clip as MP4"
              className="inline-flex h-8 items-center gap-1.5 rounded-lg px-3 text-[13px] font-medium text-fg-2 transition-colors hover:bg-surface-3 hover:text-fg"
            >
              <Download className="size-3.5" />
              MP4
            </a>
          )}
        </div>
        {builtin && (
          <div className="flex items-center gap-2">
            <Link to={`/clips/${clip.id}/edit?job=${encodeURIComponent(jobId)}${creatorId ? `&creator=${creatorId}` : ''}`} className="flex-1">
              <Button size="sm" variant="brand" className="w-full" icon={<Pencil className="size-3.5" />}>
                Edit
              </Button>
            </Link>
            <Tooltip content={clip.rating?.ai !== undefined ? 'Run the AI review again' : 'AI review: hook, payoff, standalone, emotion, shareability (adds to the score)'}>
              <span>
                <Button size="sm" variant="secondary" icon={<Sparkles className="size-3.5" />} loading={review.isPending} onClick={() => review.mutate()}>
                  AI review
                </Button>
              </span>
            </Tooltip>
            <Button size="sm" variant="ghost" onClick={() => setRatingOpen(true)}>
              Why?
            </Button>
          </div>
        )}
        {builtin && <RatingDialog clipId={clip.id} open={ratingOpen} onOpenChange={setRatingOpen} />}
      </div>
    </div>
  )
}

function slug(s: string) {
  return s
    .normalize('NFKD')
    .replace(/[^\p{L}\p{N}]+/gu, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 60)
}
