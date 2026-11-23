import { useState } from 'react'
import { useNavigate } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { Command } from 'cmdk'
import * as RDialog from '@radix-ui/react-dialog'
import { BadgeEuro,
  BookOpenText,
  Bot,
  Clapperboard,
  EyeOff,
  Kanban,
  LayoutDashboard,
  Link2,
  Palette,
  Plus,
  Radar,
  Settings,
  Swords,
  Users,
  Video as VideoIcon,
} from 'lucide-react'
import { api } from '@/lib/api'
import { useDebounced } from '@/lib/hooks'
import { useOpenVideo } from '@/lib/useOpenVideo'
import { videoIdFrom } from '@/lib/videolink'
import { compact } from '@/lib/format'
import { Avatar } from '@/components/ui'
import { ScorePill } from '@/components/score'

const pages = [
  { to: '/', label: 'Dashboard', icon: LayoutDashboard },
  { to: '/creators', label: 'Creators', icon: Users },
  { to: '/radar', label: 'Greek Radar - find creators', icon: Radar },
  { to: '/leads', label: 'Leads pipeline', icon: Kanban },
  { to: '/sponsors', label: 'Sponsors', icon: BadgeEuro },
  { to: '/ai', label: 'AI Hub - connections', icon: Bot },
  { to: '/arena', label: 'Model arena', icon: Swords },
  { to: '/creative', label: 'Thumbnail lab', icon: Palette },
  { to: '/clips', label: 'Shorts clips', icon: Clapperboard },
  { to: '/methodology', label: 'Methodology', icon: BookOpenText },
  { to: '/settings', label: 'Settings', icon: Settings },
]

const itemCls =
  'flex cursor-pointer items-center gap-3 rounded-lg px-3 py-2 text-[13.5px] text-fg-2 data-[selected=true]:bg-surface-3 data-[selected=true]:text-fg'

export function CommandPalette({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  const [q, setQ] = useState('')
  const dq = useDebounced(q, 160)
  const nav = useNavigate()
  const res = useQuery({
    queryKey: ['search', dq],
    queryFn: ({ signal }) => api.search(dq, signal),
    enabled: open && dq.trim().length > 1,
    staleTime: 10_000,
  })
  const go = (to: string) => {
    onOpenChange(false)
    setQ('')
    nav(to)
  }
  // a pasted video link (unlisted and YouTube Studio links too): open that video
  const linkId = videoIdFrom(q)
  const openVideo = useOpenVideo(() => {
    onOpenChange(false)
    setQ('')
  })
  return (
    <RDialog.Root open={open} onOpenChange={onOpenChange}>
      <RDialog.Portal>
        <RDialog.Overlay className="fixed inset-0 z-[70] bg-[var(--overlay)] backdrop-blur-[2px]" />
        <RDialog.Content className="fixed top-[14vh] left-1/2 z-[71] w-[min(640px,94vw)] -translate-x-1/2 overflow-hidden rounded-2xl border border-line-strong bg-surface shadow-2xl animate-fade-in">
          <RDialog.Title className="sr-only">Command palette</RDialog.Title>
          <RDialog.Description className="sr-only">Search creators, videos and pages</RDialog.Description>
          <Command shouldFilter={false} loop>
            <Command.Input
              value={q}
              onValueChange={setQ}
              autoFocus
              placeholder="Search creators, videos, a page, or paste a video link…"
              className="h-13 w-full border-b border-line bg-transparent px-4 text-[15px] text-fg outline-none placeholder:text-fg-3"
            />
            <Command.List className="max-h-[420px] overflow-y-auto p-2">
              <Command.Empty className="px-3 py-8 text-center text-sm text-fg-3">No results.</Command.Empty>
              {linkId && (
                <Command.Group heading="Video link" className="mb-1 [&_[cmdk-group-heading]]:px-3 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-[11px] [&_[cmdk-group-heading]]:font-semibold [&_[cmdk-group-heading]]:text-fg-3 [&_[cmdk-group-heading]]:uppercase">
                  <Command.Item value={`open-link-${linkId}`} onSelect={() => openVideo.mutate(q.trim())} className={itemCls}>
                    <Link2 className="size-4" />
                    <span className="flex-1 truncate text-fg">
                      {openVideo.isPending ? 'Opening the video…' : `Open the video ${linkId}`}
                    </span>
                    <span className="text-xs text-fg-3">unlisted links work</span>
                  </Command.Item>
                </Command.Group>
              )}
              {(res.data?.creators?.length ?? 0) > 0 && (
                <Command.Group heading="Creators" className="mb-1 [&_[cmdk-group-heading]]:px-3 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-[11px] [&_[cmdk-group-heading]]:font-semibold [&_[cmdk-group-heading]]:text-fg-3 [&_[cmdk-group-heading]]:uppercase">
                  {res.data!.creators.map((c) => (
                    <Command.Item key={c.id} value={`c-${c.id}`} onSelect={() => go(`/creators/${c.id}`)} className={itemCls}>
                      <Avatar src={c.avatarUrl} name={c.title} size={24} />
                      <span className="flex-1 truncate text-fg">{c.title}</span>
                      <span className="text-xs text-fg-3">{compact(c.subscribers)} subs</span>
                      <ScorePill value={c.scores.overall} size="sm" />
                    </Command.Item>
                  ))}
                </Command.Group>
              )}
              {(res.data?.videos?.length ?? 0) > 0 && (
                <Command.Group heading="Videos" className="mb-1 [&_[cmdk-group-heading]]:px-3 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-[11px] [&_[cmdk-group-heading]]:font-semibold [&_[cmdk-group-heading]]:text-fg-3 [&_[cmdk-group-heading]]:uppercase">
                  {res.data!.videos.map((v) => (
                    <Command.Item key={v.id} value={`v-${v.id}`} onSelect={() => go(`/videos/${v.id}`)} className={itemCls}>
                      {v.thumbnailUrl ? (
                        <img src={v.thumbnailUrl} alt="" className="h-7 w-12 rounded object-cover" />
                      ) : (
                        <VideoIcon className="size-4" />
                      )}
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-fg">{v.title}</span>
                        <span className="block truncate text-xs text-fg-3">{v.creator}</span>
                      </span>
                      <ScorePill value={v.overall} size="sm" />
                    </Command.Item>
                  ))}
                </Command.Group>
              )}
              <Command.Group heading="Go to" className="[&_[cmdk-group-heading]]:px-3 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-[11px] [&_[cmdk-group-heading]]:font-semibold [&_[cmdk-group-heading]]:text-fg-3 [&_[cmdk-group-heading]]:uppercase">
                <Command.Item value="check-video-before-publishing unlisted" onSelect={() => go('/creators?prepublish=1')} className={itemCls}>
                  <EyeOff className="size-4 text-fg-3" />
                  Open a video by link (unlisted and private too)
                </Command.Item>
                <Command.Item value="add-creator" onSelect={() => go('/creators?add=1')} className={itemCls}>
                  <Plus className="size-4" />
                  Add a creator
                </Command.Item>
                {pages
                  .filter((p) => !q || p.label.toLowerCase().includes(q.toLowerCase()))
                  .map((p) => (
                    <Command.Item key={p.to} value={p.to} onSelect={() => go(p.to)} className={itemCls}>
                      <p.icon className="size-4" />
                      {p.label}
                    </Command.Item>
                  ))}
              </Command.Group>
            </Command.List>
          </Command>
        </RDialog.Content>
      </RDialog.Portal>
    </RDialog.Root>
  )
}
