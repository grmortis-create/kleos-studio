// Visibility of a not-yet-public video: make it public now or schedule it,
// after the fixes are published (needs the channel's Google sign-in).
import { useState } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { CalendarClock, ChevronDown, Globe2 } from 'lucide-react'
import { api } from '@/lib/api'
import type { Video } from '@/lib/types'
import { Button, Dialog, Input, Menu, Tooltip } from '@/components/ui'
import { VisibilityBadge } from '@/components/PrepublishDialog'

function localInput(d: Date) {
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`
}

export function GoLive({ video, unpublished }: { video: Video; unpublished: number }) {
  const qc = useQueryClient()
  const accounts = useQuery({ queryKey: ['yt-accounts'], queryFn: api.ytAccounts, staleTime: 60_000 })
  const connected = (accounts.data ?? []).some((a) => a.channelId === video.channelId)
  const [confirm, setConfirm] = useState<null | 'public' | 'schedule'>(null)
  const [when, setWhen] = useState(() => localInput(new Date(Date.now() + 24 * 3600_000)))
  const m = useMutation({
    mutationFn: (p: { privacy: 'public' | 'unlisted' | 'private'; publishAt?: string }) => api.setVisibility(video.id, p.privacy, p.publishAt),
    onSuccess: (v) => {
      qc.setQueryData(['video', video.id], (old: unknown) => (old && typeof old === 'object' ? { ...(old as object), video: v } : old))
      qc.invalidateQueries({ queryKey: ['video', video.id] })
      toast.success(v.publishAt ? 'The video is scheduled' : `The video is ${v.privacy} now`)
      setConfirm(null)
    },
    onError: (e: Error) => toast.error('Could not change the visibility', { description: e.message }),
  })
  if (!video.privacy || (video.privacy === 'public' && !video.publishAt)) return null

  const trigger = (
    <Button size="sm" variant={connected ? 'brand' : 'secondary'} icon={<Globe2 className="size-3.5" />} iconRight={connected ? <ChevronDown className="size-3.5" /> : undefined}>
      Make public
    </Button>
  )
  return (
    <span className="inline-flex flex-wrap items-center gap-2">
      <VisibilityBadge video={video} />
      {connected ? (
        <Menu
          align="start"
          trigger={trigger}
          items={[
            { label: 'Public now', icon: <Globe2 />, onSelect: () => setConfirm('public') },
            { label: 'Schedule…', icon: <CalendarClock />, onSelect: () => setConfirm('schedule') },
            ...(video.privacy !== 'unlisted' ? [{ label: 'Unlisted (link only)', onSelect: () => m.mutate({ privacy: 'unlisted' as const }) }] : []),
          ]}
        />
      ) : (
        <Tooltip content="Connect this channel in Settings → Publishing to publish fixes and change the visibility from ViewForge.">
          <span>
            <Link to="/settings?tab=publishing">{trigger}</Link>
          </span>
        </Tooltip>
      )}
      <Dialog
        open={confirm !== null}
        onOpenChange={(v) => !v && setConfirm(null)}
        size="sm"
        title={confirm === 'schedule' ? 'Schedule the video' : 'Make the video public?'}
        description={
          unpublished > 0
            ? `You have ${unpublished} edited field${unpublished === 1 ? '' : 's'} that are not on YouTube yet. Publish them first (Apply bar → Publish), or they stay as they are now.`
            : 'Everyone can find and watch it. YouTube may need some minutes to show it everywhere.'
        }
        footer={
          <>
            <Button variant="ghost" onClick={() => setConfirm(null)}>
              Cancel
            </Button>
            <Button
              variant="brand"
              loading={m.isPending}
              onClick={() => (confirm === 'schedule' ? m.mutate({ privacy: 'public', publishAt: new Date(when).toISOString() }) : m.mutate({ privacy: 'public' }))}
            >
              {confirm === 'schedule' ? 'Schedule' : 'Make public'}
            </Button>
          </>
        }
      >
        {confirm === 'schedule' ? (
          <div className="space-y-2">
            <Input type="datetime-local" value={when} onChange={(e) => setWhen(e.target.value)} />
            <p className="text-[12px] text-fg-3">Your local time. The video stays private until then; YouTube makes it public at that minute.</p>
          </div>
        ) : (
          <span />
        )}
      </Dialog>
    </span>
  )
}
