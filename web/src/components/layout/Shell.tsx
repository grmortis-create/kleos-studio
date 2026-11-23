import { useEffect, useState, type ReactNode } from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import {
  BadgeEuro,
  BellRing,
  BookOpenText,
  Bot,
  ChevronsLeft,
  ChevronsRight,
  Clapperboard,
  Kanban,
  LayoutDashboard,
  Link2,
  LogOut,
  Moon,
  Palette,
  Radar,
  Search,
  Settings,
  Sun,
  Swords,
  Users,
} from 'lucide-react'
import { api } from '@/lib/api'
import { cn } from '@/lib/format'
import { useHotkey, useLocalState, useTheme } from '@/lib/hooks'
import { useActiveJobs, useLiveEvents } from '@/lib/live'
import { useOpenVideo } from '@/lib/useOpenVideo'
import { hasVideoLink } from '@/lib/videolink'
import { PrepublishDialog } from '@/components/PrepublishDialog'
import { Avatar, IconButton, Kbd, Menu, Tooltip } from '@/components/ui'
import { CommandPalette } from './CommandPalette'
import { JobsButton } from './JobsPanel'
import { UpdateBanner } from './UpdateBanner'
import { WhatsNew } from './WhatsNew'
import { useAlerts } from '@/pages/Attention'
import { Logo } from './Logo'

interface NavItem {
  to: string
  label: string
  icon: ReactNode
  end?: boolean
  /** Shows the open alert count. */
  alerts?: boolean
}

const NAV: { group: string; items: NavItem[] }[] = [
  {
    group: 'Workspace',
    items: [
      { to: '/', label: 'Dashboard', icon: <LayoutDashboard />, end: true },
      { to: '/attention', label: 'Needs attention', icon: <BellRing />, alerts: true },
      { to: '/creators', label: 'Creators', icon: <Users /> },
      { to: '/radar', label: 'Greek Radar', icon: <Radar /> },
      { to: '/leads', label: 'Leads pipeline', icon: <Kanban /> },
      { to: '/sponsors', label: 'Sponsors', icon: <BadgeEuro /> },
    ],
  },
  {
    group: 'AI studio',
    items: [
      { to: '/ai', label: 'AI Hub', icon: <Bot /> },
      { to: '/arena', label: 'Model arena', icon: <Swords /> },
      { to: '/creative', label: 'Thumbnail lab', icon: <Palette /> },
      { to: '/clips', label: 'Shorts clips', icon: <Clapperboard /> },
    ],
  },
  {
    group: 'Studio',
    items: [
      { to: '/methodology', label: 'Methodology', icon: <BookOpenText /> },
      { to: '/settings', label: 'Settings', icon: <Settings /> },
    ],
  },
]

/** Open alerts (CTR, A/B ideas) as a small counter on the nav item. */
function AlertCount({ collapsed }: { collapsed: boolean }) {
  const q = useAlerts()
  const n = q.data?.open ?? 0
  if (!n) return null
  return (
    <span
      className={cn(
        'rounded-full bg-[var(--critical)] px-1.5 text-[10.5px] leading-[18px] font-semibold text-white tabular',
        collapsed ? 'absolute top-0.5 right-0.5' : 'ml-auto',
      )}
    >
      {n}
    </span>
  )
}

function SideLink({ item, collapsed }: { item: NavItem; collapsed: boolean }) {
  const link = (
    <NavLink
      to={item.to}
      end={item.end}
      className={({ isActive }) =>
        cn(
          'group relative flex h-9 items-center gap-3 rounded-lg px-2.5 text-[13.5px] font-medium transition-colors [&>svg]:size-[18px] [&>svg]:shrink-0',
          isActive ? 'bg-surface-3 text-fg' : 'text-fg-3 hover:bg-surface-2 hover:text-fg',
          collapsed && 'justify-center px-0',
        )
      }
    >
      {({ isActive }) => (
        <>
          {isActive && <span className="absolute top-2 bottom-2 left-0 w-[3px] rounded-r-full brand-bg" />}
          {item.icon}
          {!collapsed && <span className="truncate">{item.label}</span>}
          {item.alerts && <AlertCount collapsed={collapsed} />}
        </>
      )}
    </NavLink>
  )
  return collapsed ? (
    <Tooltip content={item.label} side="right">
      {link}
    </Tooltip>
  ) : (
    link
  )
}

export function Shell() {
  useLiveEvents()
  const [collapsed, setCollapsed] = useLocalState('sidebar-collapsed', false)
  const [paletteOpen, setPaletteOpen] = useState(false)
  const [linkOpen, setLinkOpen] = useState(false)
  const openLink = useOpenVideo().mutate
  const [theme, setTheme] = useTheme()
  const nav = useNavigate()
  const loc = useLocation()
  const me = useQuery({ queryKey: ['me'], queryFn: api.me, staleTime: 60_000 })
  const active = useActiveJobs()

  useHotkey('mod+k', (e) => {
    e.preventDefault()
    setPaletteOpen((v) => !v)
  })

  useEffect(() => {
    document.querySelector('main')?.scrollTo({ top: 0 })
  }, [loc.pathname])

  // Paste a YouTube video link anywhere on a page (not in a text field): ViewForge offers to open it
  // (unlisted links and YouTube Studio links work).
  useEffect(() => {
    const onPaste = (e: ClipboardEvent) => {
      const el = e.target as HTMLElement | null
      if (el && (el.closest('input, textarea, select, [contenteditable="true"], [role="dialog"]') || el.isContentEditable)) return
      const text = e.clipboardData?.getData('text') ?? ''
      if (!hasVideoLink(text)) return
      e.preventDefault()
      toast('A YouTube video link', {
        description: 'Open this video in ViewForge? Unlisted videos work too.',
        duration: 12_000,
        action: { label: 'Open', onClick: () => openLink(text.trim()) },
      })
    }
    document.addEventListener('paste', onPaste)
    return () => document.removeEventListener('paste', onPaste)
  }, [openLink])

  const user = me.data?.user

  return (
    <div className="flex h-full">
      <aside
        className={cn(
          'flex shrink-0 flex-col border-r border-line bg-[color-mix(in_oklab,var(--surface),transparent_30%)] backdrop-blur-xl transition-[width] duration-200',
          collapsed ? 'w-[64px]' : 'w-[236px]',
        )}
      >
        <div className={cn('flex h-14 items-center gap-2 px-4', collapsed && 'justify-center px-0')}>
          <Logo collapsed={collapsed} />
        </div>
        <nav className="flex-1 space-y-5 overflow-y-auto px-3 py-2">
          {NAV.map((g) => (
            <div key={g.group} className="space-y-0.5">
              {!collapsed && <div className="px-2.5 pb-1.5 text-[10.5px] font-semibold tracking-[0.09em] text-fg-3 uppercase">{g.group}</div>}
              {g.items.map((it) => (
                <SideLink key={it.to} item={it} collapsed={collapsed} />
              ))}
            </div>
          ))}
        </nav>
        <WhatsNew collapsed={collapsed} />
        <div className={cn('flex items-center gap-2 border-t border-line p-3', collapsed && 'flex-col')}>
          {user && (
            <Menu
              align="start"
              trigger={
                <button className={cn('flex min-w-0 flex-1 items-center gap-2 rounded-lg p-1.5 text-left hover:bg-surface-2', collapsed && 'flex-none')}>
                  <Avatar name={user.name} size={28} ring={user.color} />
                  {!collapsed && (
                    <div className="min-w-0">
                      <div className="truncate text-[13px] font-medium text-fg">{user.name}</div>
                      <div className="truncate text-[11px] text-fg-3">{me.data?.mode === 'team' ? user.role : 'Local studio'}</div>
                    </div>
                  )}
                </button>
              }
              items={[
                { label: 'Settings', icon: <Settings />, onSelect: () => nav('/settings') },
                { label: 'Team & API', icon: <Users />, onSelect: () => nav('/settings?tab=team') },
                ...(me.data?.mode === 'team'
                  ? [
                      { separator: true, label: '' },
                      {
                        label: 'Sign out',
                        icon: <LogOut />,
                        onSelect: async () => {
                          await api.logout()
                          window.location.href = '/login'
                        },
                      },
                    ]
                  : []),
              ]}
            />
          )}
          <IconButton label={collapsed ? 'Expand sidebar' : 'Collapse sidebar'} size="sm" onClick={() => setCollapsed(!collapsed)}>
            {collapsed ? <ChevronsRight className="size-4" /> : <ChevronsLeft className="size-4" />}
          </IconButton>
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-14 shrink-0 items-center gap-3 border-b border-line bg-[color-mix(in_oklab,var(--bg),transparent_25%)] px-5 backdrop-blur-xl">
          <button
            onClick={() => setPaletteOpen(true)}
            className="flex h-9 w-full max-w-md items-center gap-2.5 rounded-lg border border-line bg-surface-2 px-3 text-[13px] text-fg-3 transition-colors hover:border-line-strong hover:text-fg-2"
          >
            <Search className="size-4" />
            <span className="flex-1 text-left">Search creators, videos, actions…</span>
            <span className="flex gap-1">
              <Kbd>Ctrl</Kbd>
              <Kbd>K</Kbd>
            </span>
          </button>
          <Tooltip content="Unlisted, private or public: paste the link of the video (also the YouTube Studio link). Or paste a link anywhere with Ctrl+V.">
            <button
              onClick={() => setLinkOpen(true)}
              className="flex h-9 shrink-0 items-center gap-2 rounded-lg border border-line bg-surface-2 px-3 text-[13px] text-fg-2 transition-colors hover:border-line-strong hover:text-fg"
            >
              <Link2 className="size-4" />
              <span className="hidden sm:inline">Open a video by link</span>
            </button>
          </Tooltip>
          <div className="flex-1" />
          <JobsButton count={active.length} />
          <IconButton label={theme === 'dark' ? 'Light theme' : 'Dark theme'} onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}>
            {theme === 'dark' ? <Sun className="size-[18px]" /> : <Moon className="size-[18px]" />}
          </IconButton>
        </header>
        <UpdateBanner />
        <main className="min-h-0 flex-1 overflow-y-auto">
          <div className="mx-auto w-full max-w-[1480px] px-6 py-7 animate-fade-in" key={loc.pathname}>
            <Outlet />
          </div>
        </main>
      </div>
      <CommandPalette open={paletteOpen} onOpenChange={setPaletteOpen} />
      <PrepublishDialog open={linkOpen} onOpenChange={setLinkOpen} />
    </div>
  )
}
