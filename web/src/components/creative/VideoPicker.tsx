// Creator -> video picker of the Thumbnail lab (long-form videos only).
import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { ArrowUpRight, ChevronDown, ChevronUp, Film, Search, Users } from 'lucide-react'
import { motion, AnimatePresence } from 'motion/react'
import { api } from '@/lib/api'
import { ago, cn, compact, duration } from '@/lib/format'
import type { Video, VideoDetail } from '@/lib/types'
import { Avatar, Button, Card, CardBody, CardHeader, EmptyState, ErrorState, Input, Segmented, Select, Skeleton } from '@/components/ui'
import { ScorePill } from '@/components/score'

type Sort = 'recent' | 'weakest' | 'views'

export function VideoPicker({
  detail,
  detailLoading,
  creatorId,
  onCreator,
  onSelect,
}: {
  detail?: VideoDetail
  detailLoading?: boolean
  creatorId?: number
  onCreator: (id: number) => void
  onSelect: (videoId: string) => void
}) {
  const [open, setOpen] = useState(!detail)
  const [q, setQ] = useState('')
  const [sort, setSort] = useState<Sort>('recent')
  const creators = useQuery({ queryKey: ['creators', { tracked: true }], queryFn: () => api.creators({ tracked: true }), staleTime: 60_000 })
  const list = creators.data ?? []

  // Default to the first creator when nothing is chosen yet.
  useEffect(() => {
    if (!creatorId && !detail && !detailLoading && list.length) onCreator(list[0].id)
  }, [creatorId, detail, detailLoading, list, onCreator])

  // Collapse once a video is loaded.
  const loadedId = detail?.video.id
  useEffect(() => {
    if (loadedId) setOpen(false)
  }, [loadedId])

  const videos = useQuery({
    queryKey: ['creator-videos', creatorId, { shorts: 0, limit: 120 }],
    queryFn: () => api.creatorVideos(creatorId as number, { shorts: 0, limit: 120 }),
    enabled: !!creatorId,
    staleTime: 30_000,
  })

  const shown = useMemo(() => {
    const needle = q.trim().toLowerCase()
    let vs = (videos.data ?? []).filter((v) => !v.isShort && (!needle || v.title.toLowerCase().includes(needle)))
    if (sort === 'weakest') vs = [...vs].sort((a, b) => thumbScore(a) - thumbScore(b))
    if (sort === 'views') vs = [...vs].sort((a, b) => b.views - a.views)
    return vs
  }, [videos.data, q, sort])

  const v = detail?.video
  const creator = detail?.creator ?? list.find((c) => c.id === creatorId)

  return (
    <Card>
      <CardHeader
        title="Video"
        subtitle="Pick a creator and the long-form video whose thumbnail you want to beat"
        icon={<Film className="size-4" />}
        actions={
          v && (
            <>
              <Link to={`/videos/${v.id}`}>
                <Button size="sm" variant="ghost" iconRight={<ArrowUpRight className="size-3.5" />}>
                  Open in optimizer
                </Button>
              </Link>
              <Button
                size="sm"
                variant="secondary"
                onClick={() => setOpen((o) => !o)}
                aria-expanded={open}
                iconRight={open ? <ChevronUp className="size-3.5" /> : <ChevronDown className="size-3.5" />}
              >
                {open ? 'Hide videos' : 'Change video'}
              </Button>
            </>
          )
        }
      />
      <CardBody className="space-y-4">
        {detailLoading && !v && <Skeleton className="h-[72px]" />}
        {v && !open && (
          <div className="flex items-center gap-4 rounded-xl border border-line bg-surface-2 p-2.5 pr-4">
            <img src={api.thumbnailUrl(v.id)} alt="" className="aspect-video w-[128px] shrink-0 rounded-lg object-cover" />
            <div className="min-w-0 flex-1">
              <div className="truncate text-[14px] font-semibold text-fg">{v.title}</div>
              <div className="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[12px] text-fg-3">
                {creator && (
                  <span className="inline-flex items-center gap-1.5">
                    <Avatar src={creator.avatarUrl} name={creator.title} size={16} />
                    {creator.title}
                  </span>
                )}
                <span>{compact(v.views)} views</span>
                <span>{ago(v.publishedAt)}</span>
                {v.durationSec > 0 && <span>{duration(v.durationSec)}</span>}
              </div>
            </div>
            <div className="text-right">
              <div className="text-[11px] text-fg-3">Thumbnail</div>
              <ScorePill value={v.scores?.thumbnail.score} />
            </div>
          </div>
        )}

        <AnimatePresence initial={false}>
          {open && (
            <motion.div
              key="grid"
              initial={{ height: 0, opacity: 0 }}
              animate={{ height: 'auto', opacity: 1 }}
              exit={{ height: 0, opacity: 0 }}
              transition={{ duration: 0.22, ease: [0.2, 0.8, 0.2, 1] }}
              className="overflow-hidden"
            >
              <div className="space-y-3">
                <div className="flex flex-wrap items-center gap-2">
                  <div className="w-full sm:w-72">
                    {creators.isLoading ? (
                      <Skeleton className="h-9" />
                    ) : (
                      <Select
                        ariaLabel="Creator"
                        value={creatorId ? String(creatorId) : undefined}
                        onChange={(id) => onCreator(Number(id))}
                        placeholder="Choose a creator"
                        options={list.map((c) => ({ value: String(c.id), label: c.title, hint: `${compact(c.subscribers)} subs · ${c.videoCount} videos` }))}
                      />
                    )}
                  </div>
                  <Input
                    className="min-w-48 flex-1"
                    icon={<Search />}
                    placeholder="Filter videos by title"
                    value={q}
                    onChange={(e) => setQ(e.target.value)}
                    aria-label="Filter videos"
                  />
                  <Segmented<Sort>
                    value={sort}
                    onChange={setSort}
                    size="sm"
                    options={[
                      { value: 'recent', label: 'Newest' },
                      { value: 'weakest', label: 'Weakest thumbnail' },
                      { value: 'views', label: 'Most viewed' },
                    ]}
                  />
                </div>

                {!creators.isLoading && list.length === 0 && (
                  <EmptyState
                    icon={<Users />}
                    title="No creators in your workspace yet"
                    description="Add a creator first; their videos show up here."
                    action={
                      <Link to="/creators">
                        <Button variant="secondary">Go to creators</Button>
                      </Link>
                    }
                  />
                )}
                {creators.error && <ErrorState error={creators.error} onRetry={() => creators.refetch()} />}
                {videos.error && <ErrorState error={videos.error} onRetry={() => videos.refetch()} />}

                {videos.isLoading && (
                  <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-6">
                    {Array.from({ length: 12 }).map((_, i) => (
                      <div key={i} className="space-y-2">
                        <Skeleton className="aspect-video" />
                        <Skeleton className="h-3.5 w-4/5" />
                      </div>
                    ))}
                  </div>
                )}

                {!videos.isLoading && creatorId && shown.length === 0 && !videos.error && (
                  <p className="py-6 text-center text-[13px] text-fg-3">
                    {q ? 'No video matches this filter.' : 'No long-form videos audited for this creator yet.'}
                  </p>
                )}

                {shown.length > 0 && (
                  <div className="grid max-h-[420px] grid-cols-2 gap-3 overflow-y-auto pr-1 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-6">
                    {shown.map((vid) => (
                      <VideoTile key={vid.id} video={vid} active={vid.id === v?.id} onClick={() => onSelect(vid.id)} />
                    ))}
                  </div>
                )}
              </div>
            </motion.div>
          )}
        </AnimatePresence>
      </CardBody>
    </Card>
  )
}

function thumbScore(v: Video) {
  return v.scores?.thumbnail.available === false ? 99 : (v.scores?.thumbnail.score ?? 99)
}

function VideoTile({ video, active, onClick }: { video: Video; active: boolean; onClick: () => void }) {
  const ts = video.scores?.thumbnail
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={active}
      className={cn(
        'group rounded-xl p-1.5 text-left transition-colors outline-none hover:bg-surface-2 focus-visible:ring-2 focus-visible:ring-accent/40',
        active && 'bg-accent-soft ring-1 ring-accent',
      )}
    >
      <div className="relative aspect-video overflow-hidden rounded-lg bg-surface-3">
        <img
          src={video.thumbnailUrl || `https://i.ytimg.com/vi/${video.id}/mqdefault.jpg`}
          alt=""
          loading="lazy"
          referrerPolicy="no-referrer"
          className="size-full object-cover transition-transform duration-300 group-hover:scale-[1.03]"
        />
        {ts && ts.available && (
          <span className="absolute top-1 left-1">
            <ScorePill value={ts.score} size="sm" className="border-transparent bg-black/70 text-white" />
          </span>
        )}
        {video.durationSec > 0 && (
          <span className="absolute right-1 bottom-1 rounded bg-black/80 px-1 text-[10.5px] font-semibold text-white tabular">{duration(video.durationSec)}</span>
        )}
      </div>
      <div className="mt-1.5 line-clamp-2 text-[12.5px] leading-snug font-medium text-fg">{video.title}</div>
      <div className="mt-0.5 text-[11.5px] text-fg-3">
        {compact(video.views)} views · {ago(video.publishedAt)}
      </div>
    </button>
  )
}
