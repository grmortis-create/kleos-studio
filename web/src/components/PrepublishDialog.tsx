// "Fix a video before it goes public": open an unlisted video by its link, or
// an unlisted / private / scheduled upload of a connected channel, in the
// video optimizer.
import { useEffect, useState } from 'react'
import { Link } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { CalendarClock, CircleCheck, EyeOff, Link2, Lock, MonitorPlay } from 'lucide-react'
import { api } from '@/lib/api'
import { date, duration } from '@/lib/format'
import { useOpenVideo } from '@/lib/useOpenVideo'
import { videoIdFrom } from '@/lib/videolink'
import type { Video } from '@/lib/types'
import { Badge, Button, Dialog, EmptyState, Input, Segmented, Skeleton } from '@/components/ui'

export function VisibilityBadge({ video }: { video: Pick<Video, 'privacy' | 'publishAt'> }) {
  if (video.publishAt) {
    return (
      <Badge tone="info" icon={<CalendarClock />}>
        Scheduled {date(video.publishAt, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })}
      </Badge>
    )
  }
  if (video.privacy === 'unlisted') {
    return (
      <Badge tone="warning" icon={<EyeOff />}>
        Unlisted
      </Badge>
    )
  }
  if (video.privacy === 'private') {
    return (
      <Badge tone="neutral" icon={<Lock />}>
        Private
      </Badge>
    )
  }
  return null
}

export function PrepublishDialog({
  open,
  onOpenChange,
  initialTab = 'link',
}: {
  open: boolean
  onOpenChange: (v: boolean) => void
  initialTab?: 'link' | 'channel'
}) {
  const [tab, setTab] = useState<'link' | 'channel'>(initialTab)
  const [url, setUrl] = useState('')
  useEffect(() => {
    if (open) setTab(initialTab)
  }, [open, initialTab])
  const drafts = useQuery({ queryKey: ['yt-drafts'], queryFn: api.youtubeDrafts, enabled: open && tab === 'channel', staleTime: 60_000 })
  const imp = useOpenVideo(() => {
    onOpenChange(false)
    setUrl('')
  })
  const found = videoIdFrom(url)
  const channels = drafts.data ?? []
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title="Fix a video before it goes public"
      description="ViewForge scores the title, thumbnail, description, tags and links, and the AI writes better versions. Publish the fixes while the video is still unlisted or private, then make it public."
    >
      <div className="space-y-4">
        <Segmented
          value={tab}
          onChange={setTab}
          options={[
            { value: 'link', label: 'Paste a link', icon: <Link2 className="size-3.5" /> },
            { value: 'channel', label: 'From my connected channels', icon: <MonitorPlay className="size-3.5" /> },
          ]}
        />
        {tab === 'link' ? (
          <form
            className="space-y-3"
            onSubmit={(e) => {
              e.preventDefault()
              if (found) imp.mutate(url.trim())
            }}
          >
            <Input
              autoFocus
              inputSize="lg"
              icon={<Link2 />}
              placeholder="Paste the link: youtu.be/…, youtube.com/watch?v=… or the YouTube Studio link"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
            />
            {url.trim() !== '' && (
              <p className={found ? 'flex items-center gap-1.5 text-[12.5px] text-good-text' : 'text-[12.5px] text-critical-text'}>
                {found ? (
                  <>
                    <CircleCheck className="size-3.5" /> Video {found} found in the link. Press Open and score (or Enter).
                  </>
                ) : (
                  'This is not a YouTube video link. Copy the link of the video: in YouTube Studio, the address bar of the video page, or "Video link" on its details page.'
                )}
              </p>
            )}
            <div className="flex flex-wrap items-center justify-between gap-3">
              <p className="max-w-lg text-[12px] text-fg-3">
                Unlisted videos open from their link. A private video opens only when its channel is connected. To publish fixes and change the visibility from ViewForge, connect the channel in{' '}
                <Link to="/settings?tab=publishing" className="text-accent hover:underline" onClick={() => onOpenChange(false)}>
                  Settings → Publishing
                </Link>
                .
              </p>
              <Button type="submit" variant="brand" loading={imp.isPending} disabled={!found}>
                Open and score
              </Button>
            </div>
          </form>
        ) : drafts.isLoading ? (
          <Skeleton className="h-48" />
        ) : channels.length === 0 ? (
          <EmptyState
            className="py-8"
            icon={<MonitorPlay />}
            title="No channel is connected"
            description="Connect the channel in Settings → Publishing to see its unlisted, private and scheduled videos here."
            action={
              <Link to="/settings?tab=publishing" onClick={() => onOpenChange(false)}>
                <Button variant="secondary">Open Settings → Publishing</Button>
              </Link>
            }
          />
        ) : (
          <div className="max-h-[52vh] space-y-4 overflow-y-auto pr-1">
            <p className="text-[12px] text-fg-3">
              The newest uploads first. A video from the last hours can take some time to show here: then paste its link in{' '}
              <button type="button" className="text-accent hover:underline" onClick={() => setTab('link')}>
                Paste a link
              </button>
              .
            </p>
            {channels.map((ch) => (
              <div key={ch.channelId}>
                <div className="mb-2 text-[13px] font-semibold text-fg">{ch.channelName}</div>
                {ch.error && <p className="mb-2 text-[12px] text-critical-text">{ch.error}</p>}
                {ch.videos.length === 0 && !ch.error && <p className="text-[12.5px] text-fg-3">No unlisted, private or scheduled videos.</p>}
                <ul className="space-y-1.5">
                  {ch.videos.map((v) => (
                    <li key={v.id}>
                      <button
                        type="button"
                        disabled={imp.isPending}
                        onClick={() => imp.mutate(v.id)}
                        className="flex w-full items-center gap-3 rounded-xl border border-line bg-surface-2 p-2 text-left transition-colors hover:border-line-strong disabled:opacity-60"
                      >
                        <img
                          src={v.thumbnailUrl || `https://i.ytimg.com/vi/${v.id}/mqdefault.jpg`}
                          alt=""
                          className="aspect-video w-28 shrink-0 rounded-lg object-cover"
                          referrerPolicy="no-referrer"
                        />
                        <span className="min-w-0 flex-1">
                          <span className="block truncate text-[13.5px] font-medium text-fg">{v.title || 'Untitled'}</span>
                          <span className="mt-1 flex flex-wrap items-center gap-2 text-[12px] text-fg-3">
                            <VisibilityBadge video={v} />
                            {v.durationSec > 0 && <span>{duration(v.durationSec)}</span>}
                            {ch.inStudio.includes(v.id) && <span>in the studio</span>}
                          </span>
                        </span>
                      </button>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </div>
        )}
      </div>
    </Dialog>
  )
}
