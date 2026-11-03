// Header of the optimizer: breadcrumb, prev/next navigation, video facts,
// actions and the big live score ring.
import { useState, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import {
  CalendarDays,
  ChevronLeft,
  ChevronRight,
  Clock3,
  ExternalLink,
  Eye,
  Gauge,
  Keyboard,
  MessageSquare,
  RefreshCw,
  Scissors,
  ThumbsUp,
} from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn, compact, date, duration, youtubeUrl } from '@/lib/format'
import { trackJob, useJob } from '@/lib/live'
import { Avatar, Badge, Button, Card, IconButton, Kbd, Popover, Tooltip } from '@/components/ui'
import { BandBadge, Delta, ScoreRing } from '@/components/score'
import { GoLive } from './GoLive'
import { useOptimizer, videoPath } from './context'
import { AnimatedScore } from './ScoreBits'

export function TopBar() {
  const { video, creator, detail, current, live, scoring, changed, tab } = useOptimizer()
  const nav = useNavigate()
  const qc = useQueryClient()
  const [refreshJobId, setRefreshJobId] = useState<string | null>(null)
  const refreshJob = useJob(refreshJobId)
  const refreshing = !!refreshJobId && (!refreshJob || refreshJob.status === 'queued' || refreshJob.status === 'running')

  const refresh = async () => {
    try {
      const job = await api.refreshVideo(video.id)
      setRefreshJobId(job.id)
      trackJob(job, {
        success: 'Video refreshed from YouTube',
        onDone: () => {
          setRefreshJobId(null)
          qc.invalidateQueries({ queryKey: ['video', video.id] })
        },
      })
    } catch (e) {
      toast.error('Could not refresh the video', { description: (e as Error).message })
    }
  }

  const prefetch = (id?: string) => {
    if (id) qc.prefetchQuery({ queryKey: ['video', id], queryFn: () => api.video(id), staleTime: 30_000 })
  }

  const overallNow = live?.overall ?? 0
  const overallCur = current?.overall ?? 0
  const perf = video.performance ?? 0

  return (
    <div className="mb-5 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <nav aria-label="Breadcrumb" className="flex min-w-0 items-center gap-1.5 text-[12.5px] text-fg-3">
          <Link to="/creators" className="hover:text-fg">
            Creators
          </Link>
          <ChevronRight className="size-3.5 shrink-0" />
          <Link to={`/creators/${creator.id}?tab=videos`} className="flex min-w-0 items-center gap-1.5 hover:text-fg">
            <Avatar src={creator.avatarUrl} name={creator.title} size={18} />
            <span className="truncate">{creator.title}</span>
          </Link>
          <ChevronRight className="size-3.5 shrink-0" />
          <span className="font-medium text-fg-2">Optimizer</span>
        </nav>
        <div className="flex items-center gap-1">
          <ShortcutsHelp />
          <Tooltip content={detail.prevId ? <span className="flex items-center gap-2">Newer video <Kbd>[</Kbd></span> : 'This is the newest video'}>
            <span>
              <IconButton
                label="Previous video"
                variant="secondary"
                size="sm"
                disabled={!detail.prevId}
                onMouseEnter={() => prefetch(detail.prevId)}
                onClick={() => detail.prevId && nav(videoPath(detail.prevId, tab))}
              >
                <ChevronLeft className="size-4" />
              </IconButton>
            </span>
          </Tooltip>
          <Tooltip content={detail.nextId ? <span className="flex items-center gap-2">Older video <Kbd>]</Kbd></span> : 'This is the oldest video'}>
            <span>
              <IconButton
                label="Next video"
                variant="secondary"
                size="sm"
                disabled={!detail.nextId}
                onMouseEnter={() => prefetch(detail.nextId)}
                onClick={() => detail.nextId && nav(videoPath(detail.nextId, tab))}
              >
                <ChevronRight className="size-4" />
              </IconButton>
            </span>
          </Tooltip>
        </div>
      </div>

      <Card className="relative overflow-hidden">
        <div className="pointer-events-none absolute -top-28 -right-16 size-72 rounded-full opacity-[0.12] blur-3xl brand-bg" />
        <div className="relative flex flex-col gap-5 p-5 lg:flex-row lg:items-center">
          <a
            href={youtubeUrl(video.id)}
            target="_blank"
            rel="noreferrer"
            className="relative hidden aspect-video w-[184px] shrink-0 overflow-hidden rounded-xl bg-surface-3 sm:block"
          >
            <img
              src={video.thumb?.analyzedAt ? api.thumbnailUrl(video.id, video.thumb.analyzedAt) : video.thumbnailUrl || `https://i.ytimg.com/vi/${video.id}/mqdefault.jpg`}
              alt=""
              className="size-full object-cover"
              referrerPolicy="no-referrer"
            />
            {video.durationSec > 0 && (
              <span className="absolute right-1.5 bottom-1.5 rounded bg-black/80 px-1 text-[11px] font-semibold text-white tabular">
                {video.isShort ? 'Short' : duration(video.durationSec)}
              </span>
            )}
          </a>

          <div className="min-w-0 flex-1">
            <div className="mb-1.5 flex flex-wrap items-center gap-1.5">
              {video.isShort && <Badge tone="info">Short</Badge>}
              {video.isLive && <Badge tone="critical">Live</Badge>}
              {perf > 0 && (
                <Tooltip content="Views compared with the channel's median video">
                  <span>
                    <Badge tone={perf >= 1.5 ? 'good' : perf < 0.6 ? 'serious' : 'neutral'} icon={<Gauge />}>
                      {perf.toFixed(perf >= 10 ? 0 : 1)}× median
                    </Badge>
                  </span>
                </Tooltip>
              )}
              {changed.length > 0 && <Badge tone="accent">Draft · {changed.length} edited</Badge>}
              <GoLive video={video} unpublished={changed.length} />
            </div>
            <h1 className="text-[21px] leading-snug font-semibold tracking-[-0.01em] text-fg" style={{ display: '-webkit-box', WebkitLineClamp: 2, WebkitBoxOrient: 'vertical', overflow: 'hidden' }}>
              {video.title || 'Untitled video'}
            </h1>
            <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-[12.5px] text-fg-3">
              <Fact icon={<CalendarDays />} label={`${date(video.publishedAt)} · ${ago(video.publishedAt)}`} />
              {video.durationSec > 0 && <Fact icon={<Clock3 />} label={duration(video.durationSec)} />}
              <Fact icon={<Eye />} label={`${compact(video.views)} views`} />
              <Fact icon={<ThumbsUp />} label={compact(video.likes)} />
              <Fact icon={<MessageSquare />} label={compact(video.comments)} />
              {video.engagementRate > 0 && <span>{(video.engagementRate * 100).toFixed(1)}% engagement</span>}
            </div>
            <div className="mt-3.5 flex flex-wrap gap-2">
              <a href={youtubeUrl(video.id)} target="_blank" rel="noreferrer">
                <Button size="sm" variant="secondary" icon={<ExternalLink className="size-3.5" />}>
                  Open on YouTube
                </Button>
              </a>
              {!video.isShort && (
                <Link to={`/clips?video=${encodeURIComponent(video.id)}&creator=${creator.id}`}>
                  <Button size="sm" variant="secondary" icon={<Scissors className="size-3.5" />}>
                    Make Shorts
                  </Button>
                </Link>
              )}
              <Button size="sm" variant="ghost" loading={refreshing} onClick={refresh} icon={<RefreshCw className="size-3.5" />}>
                {refreshing ? refreshJob?.message || 'Refreshing…' : 'Refresh from YouTube'}
              </Button>
              <span className="self-center text-[11.5px] text-fg-3">Fetched {ago(video.fetchedAt)}</span>
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-4 rounded-2xl border border-line bg-surface-2/70 px-4 py-3">
            <ScoreRing value={overallNow} size={104} stroke={9} label={changed.length ? 'draft' : '/ 10'} />
            <div className="min-w-[128px] space-y-1.5">
              <div className="text-[11.5px] font-semibold tracking-[0.06em] text-fg-3 uppercase">{changed.length ? 'Live draft' : 'Overall'}</div>
              <BandBadge value={overallNow} className="text-[13px]" />
              <div className="flex items-center gap-2 text-[12px] text-fg-3">
                {changed.length > 0 ? (
                  <>
                    <span className="tabular">
                      from <AnimatedScore value={overallCur} className="font-semibold text-fg-2" />
                    </span>
                    <Delta value={overallNow - overallCur} />
                  </>
                ) : (
                  <span>Edit the draft to see the score move</span>
                )}
              </div>
              <div className={cn('h-4 text-[11px] text-fg-3 transition-opacity', scoring ? 'opacity-100' : 'opacity-0')}>Scoring draft…</div>
            </div>
          </div>
        </div>
      </Card>
    </div>
  )
}

function Fact({ icon, label }: { icon: ReactNode; label: string }) {
  return (
    <span className="inline-flex items-center gap-1.5 tabular [&>svg]:size-3.5">
      {icon}
      {label}
    </span>
  )
}

function ShortcutsHelp() {
  const rows: [string[], string][] = [
    [['['], 'Previous (newer) video'],
    [[']'], 'Next (older) video'],
    [['1', '…', '5'], 'Switch element'],
    [['Ctrl', 'Enter'], 'Generate with AI'],
    [['Ctrl', 'V'], 'Paste an image to test (Thumbnail tab)'],
  ]
  return (
    <Popover
      align="end"
      trigger={
        <span>
          <IconButton label="Keyboard shortcuts" size="sm">
            <Keyboard className="size-4" />
          </IconButton>
        </span>
      }
      className="w-64"
    >
      <div className="mb-2 text-[12.5px] font-semibold text-fg">Keyboard shortcuts</div>
      <ul className="space-y-1.5">
        {rows.map(([keys, label]) => (
          <li key={label} className="flex items-center justify-between gap-3 text-[12.5px] text-fg-2">
            {label}
            <span className="flex gap-1">
              {keys.map((k) => (
                <Kbd key={k}>{k}</Kbd>
              ))}
            </span>
          </li>
        ))}
      </ul>
    </Popover>
  )
}
