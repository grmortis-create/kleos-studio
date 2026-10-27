import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { ChevronLeft, ChevronRight, Eye, ImageOff, Palette, ScanFace, ScanText, Smartphone, Sparkles, SwatchBook, Video as VideoIcon } from 'lucide-react'
import { api } from '@/lib/api'
import { cn, compact, date, pct } from '@/lib/format'
import { useLocalState } from '@/lib/hooks'
import { trackJob, useJob } from '@/lib/live'
import type { Box, Creator, ThumbMetrics, Video } from '@/lib/types'
import { Badge, Button, Card, CardBody, CardHeader, EmptyState, ErrorState, IconButton, Kbd, Segmented, Select, Sheet, Skeleton, Switch, Tooltip } from '@/components/ui'
import { CheckList, ScorePill } from '@/components/score'
import { METRICS, MetricRow, Swatch, TextSizeBadge, paletteSignature } from '@/components/creator/thumbs'
import { MetricTile, list, videoScore } from '@/components/creator/shared'
import { ThumbReviewPanel } from '@/components/creator/ThumbReviewPanel'
import { BenchmarkPanel } from '@/components/creator/BenchmarkPanel'
import type { TabProps } from './common'

type Filter = 'all' | 'custom' | 'auto' | 'faces' | 'nofaces' | 'lowcontrast'
type Sort = 'newest' | 'worst' | 'best'

const isLowContrast = (t?: ThumbMetrics) => Boolean(t && (t.contrast < 0.16 || (t.mobileContrast > 0 && t.mobileContrast < 0.13)))

const FILTERS: { value: Filter; label: string; test: (v: Video) => boolean }[] = [
  { value: 'all', label: 'All', test: () => true },
  { value: 'custom', label: 'Custom', test: (v) => Boolean(v.thumb?.customLikely) },
  { value: 'auto', label: 'Auto-generated', test: (v) => Boolean(v.thumb) && !v.thumb?.customLikely },
  { value: 'faces', label: 'Faces', test: (v) => (v.thumb?.faceCount ?? 0) > 0 },
  { value: 'nofaces', label: 'No faces', test: (v) => Boolean(v.thumb) && (v.thumb?.faceCount ?? 0) === 0 },
  { value: 'lowcontrast', label: 'Low contrast', test: (v) => isLowContrast(v.thumb) },
]

function thumbSrc(v: Pick<Video, 'id' | 'thumbnailUrl'>) {
  return v.thumbnailUrl || `https://i.ytimg.com/vi/${v.id}/mqdefault.jpg`
}

/** Light 320 px image for 1x screens, the full thumbnail for 2x (YouTube CDN only). */
function thumbSet(v: Pick<Video, 'id' | 'thumbnailUrl'>): { src: string; srcSet?: string; sizes?: string } {
  const full = thumbSrc(v)
  if (!/(^https?:)?\/\/i\.ytimg\.com\/vi\//.test(full)) return { src: full }
  const mq = `https://i.ytimg.com/vi/${v.id}/mqdefault.jpg`
  return { src: mq, srcSet: `${mq} 320w, ${full} 1280w`, sizes: '300px' }
}

/* ------------------------------------------------------------------ */
/* Channel consistency                                                 */
/* ------------------------------------------------------------------ */

function Consistency({ videos }: { videos: Video[] }) {
  const sig = useMemo(() => paletteSignature(videos), [videos])
  const withThumb = videos.filter((v) => v.thumb)
  const n = withThumb.length || 1
  const custom = withThumb.filter((v) => v.thumb?.customLikely).length
  const faces = withThumb.filter((v) => (v.thumb?.faceCount ?? 0) > 0).length
  const text = withThumb.filter((v) => (v.thumb?.textCoverage ?? 0) >= 0.02 || list(v.thumb?.textBoxes).length > 0).length
  const scored = videos.map((v) => videoScore(v, 'thumbnail')).filter((x) => x > 0)
  const avg = scored.length ? scored.reduce((a, b) => a + b, 0) / scored.length : 0
  const strip = videos.filter((v) => list(v.thumb?.dominantColors).length > 0).slice(0, 80)
  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-4 md:grid-cols-3 xl:grid-cols-5">
        <MetricTile label="Thumbnail score" value={<ScorePill value={avg} size="lg" showLabel />} sub={`Average of ${scored.length} thumbnails`} />
        <MetricTile label="Custom thumbnails" value={withThumb.length ? pct(custom / n) : '–'} sub={`${custom} of ${withThumb.length} thumbnails`} />
        <MetricTile label="With a face" value={withThumb.length ? pct(faces / n) : '–'} sub="Faces lift click-through" />
        <MetricTile label="With text" value={withThumb.length ? pct(text / n) : '–'} sub="2-4 big words work best" />
        <MetricTile
          label="Colour consistency"
          value={sig.analyzed ? pct(sig.consistency) : '–'}
          sub={sig.analyzed ? (sig.signature ? 'Use the signature colours' : 'No signature colour') : 'No colours measured yet'}
        />
      </div>
      {strip.length > 0 && (
        <Card>
          <CardHeader
            title="Channel palette"
            subtitle="Dominant colours of each thumbnail, newest on the left. A recognizable channel repeats the same few colours."
            icon={<SwatchBook className="size-4" />}
            actions={
              sig.swatches.length > 0 && (
                <div className="hidden items-center gap-1.5 sm:flex">
                  <span className="mr-1 text-[11.5px] text-fg-3">Recurring</span>
                  {sig.swatches.map((s) => (
                    <Tooltip key={s.family} content={`${s.color} · ${pct(s.share)} of measured colours`}>
                      <span>
                        <Swatch color={s.color} className="size-5" />
                      </span>
                    </Tooltip>
                  ))}
                </div>
              )
            }
          />
          <CardBody>
            <div className="scroll-fade-x flex gap-[3px] overflow-x-auto pb-1">
              {strip.map((v) => (
                <Tooltip key={v.id} content={<span className="block max-w-56">{v.title}</span>}>
                  <span className="flex w-3.5 shrink-0 flex-col overflow-hidden rounded-[4px]">
                    {list(v.thumb?.dominantColors)
                      .slice(0, 5)
                      .map((c, i) => (
                        <span key={i} className="h-3" style={{ background: c }} />
                      ))}
                  </span>
                </Tooltip>
              ))}
            </div>
          </CardBody>
        </Card>
      )}
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Tiles                                                               */
/* ------------------------------------------------------------------ */

function Tile({ video: v, active, mobile, onOpen }: { video: Video; active: boolean; mobile: boolean; onOpen: () => void }) {
  const s = videoScore(v, 'thumbnail')
  const t = v.thumb
  if (mobile) {
    return (
      <button type="button" onClick={onOpen} className="flex w-[168px] flex-col text-left" aria-label={`Open thumbnail of ${v.title}`}>
        <div className={cn('relative h-[94px] w-[168px] overflow-hidden rounded-lg bg-surface-3 ring-offset-2 ring-offset-bg', active && 'ring-2 ring-accent')}>
          <img {...thumbSet(v)} sizes="168px" alt="" loading="lazy" referrerPolicy="no-referrer" className="size-full object-cover" />
        </div>
        <div className="mt-1.5 line-clamp-2 text-[12px] leading-[16px] text-white" style={{ fontFamily: 'Roboto, Arial, sans-serif' }}>
          {v.title}
        </div>
        <div className="mt-0.5 flex items-center gap-1.5 text-[11px] text-[#aaa]">
          <ScorePill value={s} size="sm" className="h-5 border-transparent bg-white/10 px-1 text-[11px] text-white" />
          {compact(v.views)} views
        </div>
      </button>
    )
  }
  return (
    <button
      type="button"
      onClick={onOpen}
      className={cn(
        'group flex flex-col rounded-xl border bg-surface p-1.5 text-left transition-[border-color,transform] hover:-translate-y-0.5 hover:border-line-strong',
        active ? 'border-accent' : 'border-line',
      )}
    >
      <div className="relative aspect-video overflow-hidden rounded-lg bg-surface-3">
        <img {...thumbSet(v)} alt="" loading="lazy" referrerPolicy="no-referrer" className="size-full object-cover transition-transform duration-300 group-hover:scale-[1.03]" />
        <span className="absolute top-1.5 left-1.5">
          <ScorePill value={s} size="sm" className="border-transparent bg-black/70 text-white" />
        </span>
        {v.thumbReview?.score ? (
          <Tooltip content="AI review score (1-10)">
            <span className="absolute top-1.5 right-1.5 inline-flex h-6 items-center gap-1 rounded-md bg-black/70 px-1.5 text-[12px] font-semibold text-white tabular">
              <Eye className="size-3 opacity-80" aria-hidden />
              AI {v.thumbReview.score.toFixed(1)}
            </span>
          </Tooltip>
        ) : null}
        {t && !t.customLikely && (
          <span className="absolute right-1.5 bottom-1.5 rounded bg-black/75 px-1.5 py-px text-[10.5px] font-medium text-white">Auto</span>
        )}
      </div>
      <div className="px-1 pt-2 pb-1">
        <div className="line-clamp-2 text-[12.5px] leading-snug font-medium text-fg">{v.title}</div>
        <div className="mt-1 flex flex-wrap items-center gap-x-2 text-[11.5px] text-fg-3">
          <span>{date(v.publishedAt, { day: 'numeric', month: 'short' })}</span>
          {t && <span>{t.faceCount > 0 ? `${t.faceCount} face${t.faceCount === 1 ? '' : 's'}` : 'No face'}</span>}
          {isLowContrast(t) && <span className="text-[var(--serious)]">Low contrast</span>}
        </div>
      </div>
    </button>
  )
}

/* ------------------------------------------------------------------ */
/* Detail                                                              */
/* ------------------------------------------------------------------ */

function Boxes({ boxes, kind }: { boxes: Box[]; kind: 'face' | 'text' }) {
  return (
    <>
      {boxes.map((b, i) => (
        <span
          key={`${kind}-${i}`}
          className={cn(
            'pointer-events-none absolute rounded-[3px] border-2',
            kind === 'face' ? 'border-[var(--s3)] bg-[color-mix(in_oklab,var(--s3),transparent_88%)]' : 'border-[var(--s4)] bg-[color-mix(in_oklab,var(--s4),transparent_88%)]',
          )}
          style={{
            left: `${Math.max(0, b.x) * 100}%`,
            top: `${Math.max(0, b.y) * 100}%`,
            width: `${Math.min(1, b.w) * 100}%`,
            height: `${Math.min(1, b.h) * 100}%`,
          }}
        />
      ))}
    </>
  )
}

function ThumbDetail({ video: v }: { video: Video }) {
  const [faces, setFaces] = useLocalState('thumbs:overlay-faces', true)
  const [texts, setTexts] = useLocalState('thumbs:overlay-text', false)
  const detail = useQuery({ queryKey: ['video', v.id], queryFn: () => api.video(v.id), staleTime: 30_000 })
  const t = v.thumb
  const score = videoScore(v, 'thumbnail')
  const checks = detail.data?.video.scores?.thumbnail?.checks
  const faceBoxes = list(t?.faces)
  const textBoxes = list(t?.textBoxes)
  return (
    <div className="space-y-5">
      <div className="space-y-2.5">
        <div className="relative aspect-video overflow-hidden rounded-xl bg-surface-3">
          <img src={thumbSrc(v)} alt={`Thumbnail of ${v.title}`} referrerPolicy="no-referrer" className="size-full object-cover" />
          {faces && <Boxes boxes={faceBoxes} kind="face" />}
          {texts && <Boxes boxes={textBoxes} kind="text" />}
        </div>
        <div className="flex flex-wrap items-center gap-4">
          <Switch
            checked={faces}
            onChange={setFaces}
            label={
              <span className="inline-flex items-center gap-1.5 text-[13px]">
                <span className="size-2.5 rounded-sm border-2 border-[var(--s3)]" />
                Faces ({faceBoxes.length})
              </span>
            }
          />
          <Switch
            checked={texts}
            onChange={setTexts}
            label={
              <span className="inline-flex items-center gap-1.5 text-[13px]">
                <span className="size-2.5 rounded-sm border-2 border-[var(--s4)]" />
                Text ({textBoxes.length})
              </span>
            }
          />
        </div>
      </div>

      <div className="flex items-start gap-4 rounded-xl border border-line bg-surface-2 p-3">
        <div className="shrink-0">
          <div className="h-[94px] w-[168px] overflow-hidden rounded-md bg-surface-3">
            <img src={thumbSrc(v)} alt="" referrerPolicy="no-referrer" className="size-full object-cover" />
          </div>
          <div className="mt-1 text-center text-[11px] text-fg-3">Real phone size</div>
        </div>
        <div className="min-w-0 space-y-2">
          <div className="flex items-center gap-2">
            <ScorePill value={score} showLabel />
          </div>
          <div className="flex flex-wrap gap-1.5">
            {t ? (
              t.customLikely ? (
                <Badge tone="good">Custom thumbnail</Badge>
              ) : (
                <Badge tone="warning">Auto-generated frame</Badge>
              )
            ) : (
              <Badge>Not analyzed</Badge>
            )}
            {t?.width ? (
              <Badge>
                {t.width}×{t.height}
                {t.variant ? ` · ${t.variant}` : ''}
              </Badge>
            ) : null}
            <TextSizeBadge t={t} />
          </div>
          {t && list(t.dominantColors).length > 0 && (
            <div className="flex flex-wrap items-center gap-1.5">
              {list(t.dominantColors)
                .slice(0, 6)
                .map((c) => (
                  <Tooltip key={c} content={c}>
                    <span className="inline-flex items-center gap-1 text-[11px] text-fg-3 tabular">
                      <Swatch color={c} className="size-4" />
                    </span>
                  </Tooltip>
                ))}
              <span className="text-[11px] text-fg-3">dominant colours</span>
            </div>
          )}
        </div>
      </div>

      {t ? (
        <div>
          <div className="mb-1 text-[12px] font-semibold tracking-[0.04em] text-fg-3 uppercase">Measurements</div>
          <div className="divide-y divide-[var(--line)]">
            {METRICS.map((m) => (
              <MetricRow key={m.key} def={m} t={t} />
            ))}
          </div>
        </div>
      ) : (
        <EmptyState className="py-6" icon={<ImageOff />} title="Not measured" description="This thumbnail was not analyzed. Re-audit the creator to measure it." />
      )}

      <div>
        <div className="mb-1.5 text-[12px] font-semibold tracking-[0.04em] text-fg-3 uppercase">AI review</div>
        {detail.isLoading ? <Skeleton className="h-[120px]" /> : <ThumbReviewPanel video={detail.data?.video ?? v} />}
      </div>

      <div>
        <div className="mb-1.5 text-[12px] font-semibold tracking-[0.04em] text-fg-3 uppercase">Compared with top creators</div>
        <BenchmarkPanel videoId={v.id} />
      </div>

      <div>
        <div className="mb-1 text-[12px] font-semibold tracking-[0.04em] text-fg-3 uppercase">Rubric checks</div>
        {detail.isLoading ? (
          <div className="space-y-2">
            {Array.from({ length: 4 }).map((_, i) => (
              <Skeleton key={i} className="h-10" />
            ))}
          </div>
        ) : detail.error ? (
          <p className="text-[13px] text-fg-3">Could not load the checks.</p>
        ) : (
          <CheckList checks={checks} />
        )}
      </div>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* AI review of every thumbnail                                        */
/* ------------------------------------------------------------------ */

function ReviewAllButton({ creator: c, videos }: { creator: Creator; videos: Video[] }) {
  const qc = useQueryClient()
  const [starting, setStarting] = useState(false)
  const [jobId, setJobId] = useState<string | null>(null)
  const job = useJob(jobId)
  const running = Boolean(job && (job.status === 'queued' || job.status === 'running'))
  const missing = videos.filter((v) => v.thumb && !v.thumbReview).length
  const run = async () => {
    setStarting(true)
    try {
      const j = await api.reviewCreatorThumbnails(c.id)
      setJobId(j.id)
      trackJob(j, {
        success: 'AI review done',
        onDone: () => {
          qc.invalidateQueries({ queryKey: ['creator-videos', c.id] })
          qc.invalidateQueries({ queryKey: ['creator', c.id] })
        },
      })
    } catch (e) {
      toast.error('Could not start the AI review', { description: (e as Error).message })
    } finally {
      setStarting(false)
    }
  }
  const tip = running
    ? job?.message || 'Reviewing thumbnails…'
    : `A vision model reviews each thumbnail: emotion, story, readable words and fit with the title. ${missing ? `${missing} thumbnail${missing === 1 ? '' : 's'} not reviewed yet.` : 'Every thumbnail has a review.'}`
  return (
    <Tooltip content={tip}>
      <span>
        <Button size="sm" variant="subtle" icon={<Eye className="size-3.5" />} loading={starting || running} onClick={run}>
          {running ? `Reviewing… ${Math.round((job?.progress ?? 0) * 100)}%` : 'AI review all thumbnails'}
        </Button>
      </span>
    </Tooltip>
  )
}

/* ------------------------------------------------------------------ */
/* Tab                                                                 */
/* ------------------------------------------------------------------ */

export function ThumbnailsTab({ creator: c }: TabProps) {
  const q = useQuery({ queryKey: ['creator-videos', c.id, 'newest', 'all'], queryFn: () => api.creatorVideos(c.id, { sort: 'newest' }) })
  const [filter, setFilter] = useState<Filter>('all')
  const [sort, setSort] = useState<Sort>('newest')
  const [mobile, setMobile] = useLocalState('thumbs:mobile', false)
  const [openId, setOpenId] = useState<string | null>(null)

  const videos = list(q.data)
  const counts = useMemo(() => Object.fromEntries(FILTERS.map((f) => [f.value, videos.filter(f.test).length])) as Record<Filter, number>, [videos])
  const shown = useMemo(() => {
    const test = FILTERS.find((f) => f.value === filter)?.test ?? (() => true)
    const vs = videos.filter(test)
    if (sort === 'newest') return vs
    const m = sort === 'worst' ? 1 : -1
    return [...vs].sort((a, b) => ((videoScore(a, 'thumbnail') || (sort === 'worst' ? 99 : 0)) - (videoScore(b, 'thumbnail') || (sort === 'worst' ? 99 : 0))) * m)
  }, [videos, filter, sort])

  const idx = openId ? shown.findIndex((v) => v.id === openId) : -1
  const current = idx >= 0 ? shown[idx] : videos.find((v) => v.id === openId)
  const step = (d: number) => {
    if (idx < 0 || !shown.length) return
    setOpenId(shown[(idx + d + shown.length) % shown.length].id)
  }
  useEffect(() => {
    if (!openId) return
    const on = (e: KeyboardEvent) => {
      if ((e.target as HTMLElement)?.closest('input, textarea, [role="switch"]')) return
      if (e.key === 'ArrowRight') step(1)
      if (e.key === 'ArrowLeft') step(-1)
    }
    window.addEventListener('keydown', on)
    return () => window.removeEventListener('keydown', on)
  })

  if (q.isLoading)
    return (
      <div className="space-y-4">
        <div className="grid grid-cols-2 gap-4 md:grid-cols-5">
          {Array.from({ length: 5 }).map((_, i) => (
            <Skeleton key={i} className="h-[104px]" />
          ))}
        </div>
        <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-4">
          {Array.from({ length: 8 }).map((_, i) => (
            <Skeleton key={i} className="aspect-[16/12]" />
          ))}
        </div>
      </div>
    )
  if (q.error)
    return (
      <Card>
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      </Card>
    )
  if (!videos.length)
    return (
      <Card>
        <EmptyState icon={<ImageOff />} title="No thumbnails yet" description="Thumbnails are measured during the audit (contrast, faces, text, colours, clutter, phone legibility)." />
      </Card>
    )

  return (
    <div className="space-y-4">
      <Consistency videos={videos} />

      <Card className="overflow-hidden">
        <div className="flex flex-wrap items-center gap-2 border-b border-line px-4 py-3">
          <Segmented<Filter>
            size="sm"
            value={filter}
            onChange={setFilter}
            className="max-w-full overflow-x-auto"
            options={FILTERS.map((f) => ({
              value: f.value,
              label: (
                <span>
                  {f.label} <span className="text-fg-3 tabular">{counts[f.value]}</span>
                </span>
              ),
            }))}
          />
          <Select
            size="sm"
            className="w-48"
            ariaLabel="Sort thumbnails"
            value={sort}
            onChange={(v) => setSort(v as Sort)}
            options={[
              { value: 'newest', label: 'Newest first' },
              { value: 'worst', label: 'Worst thumbnail first' },
              { value: 'best', label: 'Best thumbnail first' },
            ]}
          />
          <div className="ml-auto flex items-center gap-3">
            <ReviewAllButton creator={c} videos={videos} />
            <Switch
              checked={mobile}
              onChange={setMobile}
              label={
                <span className="inline-flex items-center gap-1.5 text-[13px]">
                  <Smartphone className="size-3.5 text-fg-3" />
                  Mobile view
                </span>
              }
            />
          </div>
        </div>
        <div className={cn('p-4', mobile && 'bg-[#0f0f0f]')}>
          {shown.length === 0 ? (
            <EmptyState className="py-10" title="No thumbnails in this filter" action={<Button variant="secondary" onClick={() => setFilter('all')}>Show all</Button>} />
          ) : mobile ? (
            <div className="flex flex-wrap gap-x-4 gap-y-5">
              {shown.map((v) => (
                <Tile key={v.id} video={v} mobile active={v.id === openId} onOpen={() => setOpenId(v.id)} />
              ))}
            </div>
          ) : (
            <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5">
              {shown.map((v) => (
                <Tile key={v.id} video={v} mobile={false} active={v.id === openId} onOpen={() => setOpenId(v.id)} />
              ))}
            </div>
          )}
        </div>
      </Card>

      <Sheet
        open={Boolean(openId && current)}
        onOpenChange={(o) => !o && setOpenId(null)}
        width="w-[min(620px,96vw)]"
        title={<span className="line-clamp-2 pr-4">{current?.title ?? 'Thumbnail'}</span>}
        description={
          current ? (
            <span className="flex flex-wrap items-center gap-x-2">
              {date(current.publishedAt)} · {compact(current.views)} views
              {shown.length > 1 && idx >= 0 && (
                <span className="text-fg-3">
                  · {idx + 1} of {shown.length} · <Kbd>←</Kbd> <Kbd>→</Kbd>
                </span>
              )}
            </span>
          ) : undefined
        }
        footer={
          current && (
            <div className="flex flex-wrap items-center gap-2">
              <IconButton variant="secondary" size="sm" label="Previous thumbnail" disabled={shown.length < 2 || idx < 0} onClick={() => step(-1)}>
                <ChevronLeft className="size-4" />
              </IconButton>
              <IconButton variant="secondary" size="sm" label="Next thumbnail" disabled={shown.length < 2 || idx < 0} onClick={() => step(1)}>
                <ChevronRight className="size-4" />
              </IconButton>
              <div className="ml-auto flex gap-2">
                <Link to={`/videos/${current.id}`}>
                  <Button size="sm" variant="secondary" icon={<VideoIcon className="size-3.5" />}>
                    Open video
                  </Button>
                </Link>
                <Link to={`/creative?videoId=${encodeURIComponent(current.id)}`}>
                  <Button size="sm" variant="brand" icon={<Palette className="size-3.5" />}>
                    Open in Thumbnail lab
                  </Button>
                </Link>
              </div>
            </div>
          )
        }
      >
        {current && <ThumbDetail key={current.id} video={current} />}
      </Sheet>

      <p className="flex items-center gap-1.5 text-[12px] text-fg-3">
        <Sparkles className="size-3.5" />
        Overlays show what the analyzer detected: <ScanFace className="size-3.5" /> faces and <ScanText className="size-3.5" /> text areas.
      </p>
    </div>
  )
}
