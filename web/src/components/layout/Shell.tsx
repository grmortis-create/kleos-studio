import { useEffect, useState, type ReactNode } from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import {
  BookOpenText,
  Bot,
  ChevronsLeft,
  ChevronsRight,
  Clapperboard,
  Kanban,
  LayoutDashboard,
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
import { Avatar, IconButton, Kbd, Menu, Tooltip } from '@/components/ui'
import { CommandPalette } from './CommandPalette'
import { JobsButton } from './JobsPanel'
import { UpdateBanner } from './UpdateBanner'
import { WhatsNew } from './WhatsNew'
import { Logo } from './Logo'

interface NavItem {
  to: string
  label: string
  icon: ReactNode
  end?: boolean
}

const NAV: { group: string; items: NavItem[] }[] = [
  {
    group: 'Workspace',
    items: [
      { to: '/', label: 'Dashboard', icon: <LayoutDashboard />, end: true },
      { to: '/creators', label: 'Creators', icon: <Users /> },
      { to: '/radar', label: 'Greek Radar', icon: <Radar /> },
      { to: '/leads', label: 'Leads pipeline', icon: <Kanban /> },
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
    </div>
  )
}
