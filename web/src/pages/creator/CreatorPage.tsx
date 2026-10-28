import { useCallback, type ReactNode } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { AnimatePresence, motion } from 'motion/react'
import { Activity, AtSign, ChevronRight, Hash, Image, LayoutDashboard, LineChart as LineChartIcon, Link2, ListTodo, Send, UserX, Video as VideoIcon } from 'lucide-react'
import { ApiError, api } from '@/lib/api'
import { Button, EmptyState, ErrorState, Skeleton, Tabs } from '@/components/ui'
import { CreatorHero, HeroSkeleton } from './Hero'
import { OverviewTab } from './OverviewTab'
import { PerformanceTab } from './PerformanceTab'
import { SocialTab } from './SocialTab'
import { VideosTab } from './VideosTab'
import { LinksTab } from './LinksTab'
import { ThumbnailsTab } from './ThumbnailsTab'
import { KeywordsTab } from './KeywordsTab'
import { FixPlanTab } from './FixPlanTab'
import { ActivityTab } from './ActivityTab'
import { BriefTab } from './BriefTab'
import { TAB_KEYS, type TabKey, type TabProps } from './common'

const TAB_META: Record<TabKey, { label: string; icon: ReactNode }> = {
  overview: { label: 'Overview', icon: <LayoutDashboard /> },
  performance: { label: 'Performance', icon: <LineChartIcon /> },
  videos: { label: 'Videos', icon: <VideoIcon /> },
  social: { label: 'Instagram & TikTok', icon: <AtSign /> },
  links: { label: 'Links & socials', icon: <Link2 /> },
  thumbnails: { label: 'Thumbnails', icon: <Image /> },
  keywords: { label: 'Keywords', icon: <Hash /> },
  plan: { label: 'Fix plan', icon: <ListTodo /> },
  brief: { label: 'Client brief', icon: <Send /> },
  activity: { label: 'Activity', icon: <Activity /> },
}

const TAB_COMPONENT: Record<TabKey, (p: TabProps) => ReactNode> = {
  overview: OverviewTab,
  performance: PerformanceTab,
  videos: VideosTab,
  social: SocialTab,
  links: LinksTab,
  thumbnails: ThumbnailsTab,
  keywords: KeywordsTab,
  plan: FixPlanTab,
  brief: BriefTab,
  activity: ActivityTab,
}

function PageSkeleton() {
  return (
    <div className="space-y-5">
      <Skeleton className="h-4 w-56" />
      <HeroSkeleton />
      <Skeleton className="h-10 w-full" />
      <div className="grid grid-cols-12 gap-4">
        <Skeleton className="col-span-12 h-72 lg:col-span-5" />
        <Skeleton className="col-span-12 h-72 lg:col-span-7" />
      </div>
    </div>
  )
}

export default function CreatorPage() {
  const { id } = useParams()
  const cid = Number(id)
  const valid = Number.isInteger(cid) && cid > 0
  const [params, setParams] = useSearchParams()
  const raw = params.get('tab') as TabKey | null
  const tab: TabKey = raw && TAB_KEYS.includes(raw) ? raw : 'overview'

  const q = useQuery({ queryKey: ['creator', cid], queryFn: () => api.creator(cid), enabled: valid })

  const go = useCallback(
    (t: TabKey, extra?: Record<string, string>) => {
      const n = new URLSearchParams()
      if (t !== 'overview') n.set('tab', t)
      for (const [k, v] of Object.entries(extra ?? {})) if (v) n.set(k, v)
      setParams(n)
      if (extra && Object.keys(extra).length) document.querySelector('[data-creator-tabs]')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    },
    [setParams],
  )

  if (!valid || (q.error instanceof ApiError && q.error.status === 404)) {
    return (
      <div className="card">
        <EmptyState
          icon={<UserX />}
          title="Creator not found"
          description="It may have been deleted, or the link is wrong."
          action={
            <Link to="/creators">
              <Button variant="secondary">Back to creators</Button>
            </Link>
          }
        />
      </div>
    )
  }
  if (q.isLoading) return <PageSkeleton />
  if (q.error || !q.data)
    return (
      <div className="card">
        <ErrorState error={q.error ?? 'Not found'} onRetry={() => q.refetch()} />
      </div>
    )

  const c = q.data
  const Content = TAB_COMPONENT[tab]
  const videoCount = c.scores?.videosAnalyzed ?? 0

  return (
    <div className="space-y-5">
      <nav aria-label="Breadcrumb" className="flex items-center gap-1.5 text-[12.5px] text-fg-3">
        <Link to="/creators" className="hover:text-fg">
          Creators
        </Link>
        <ChevronRight className="size-3.5" />
        <span className="truncate text-fg-2">{c.title}</span>
      </nav>

      <CreatorHero creator={c} onTab={go} />

      <div
        data-creator-tabs
        className="sticky top-0 z-20 -mx-6 bg-[color-mix(in_oklab,var(--bg),transparent_12%)] px-6 pt-2 backdrop-blur-xl"
      >
        <Tabs
          value={tab}
          onChange={(v) => go(v as TabKey)}
          items={TAB_KEYS.map((k) => ({
            value: k,
            label: TAB_META[k].label,
            icon: TAB_META[k].icon,
            count: k === 'videos' && videoCount > 0 ? videoCount : undefined,
          }))}
        />
      </div>

      <AnimatePresence mode="wait" initial={false}>
        <motion.div
          key={tab}
          initial={{ opacity: 0, y: 6 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -4 }}
          transition={{ duration: 0.16, ease: 'easeOut' }}
        >
          <Content creator={c} onTab={go} />
        </motion.div>
      </AnimatePresence>
    </div>
  )
}
