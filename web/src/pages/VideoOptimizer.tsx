// /videos/:id - the per-video Optimizer: edit a draft of the title,
// description, tags and thumbnail with live rubric scores, ask several AI
// models for improvements, preview the packaging and apply / publish it.
import { useEffect, useMemo } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { SearchX } from 'lucide-react'
import { api, ApiError } from '@/lib/api'
import { VIDEO_ELEMENTS } from '@/lib/meta'
import type { VideoDetail } from '@/lib/types'
import { Button, EmptyState, ErrorState } from '@/components/ui'
import { OptimizerProvider, useOptimizer, videoPath } from '@/components/optimizer/context'
import { TopBar } from '@/components/optimizer/TopBar'
import { DraftEditor } from '@/components/optimizer/DraftEditor'
import { AIPanel } from '@/components/optimizer/AIPanel'
import { Previews } from '@/components/optimizer/Previews'
import { AuditSection } from '@/components/optimizer/AuditSection'
import { RealPerformance } from '@/components/optimizer/RealPerformance'
import { RetentionPanel } from '@/components/optimizer/RetentionPanel'
import { ApplyBar } from '@/components/optimizer/ApplyBar'
import { OptimizerSkeleton } from '@/components/optimizer/OptimizerSkeleton'

/** Go nil slices / maps arrive as null: normalize once at the edge. */
function normalize(d: VideoDetail): VideoDetail {
  return {
    ...d,
    video: { ...d.video, tags: d.video.tags ?? [], title: d.video.title ?? '', description: d.video.description ?? '' },
    creator: { ...d.creator, socials: d.creator.socials ?? {}, links: d.creator.links ?? [], keywords: d.creator.keywords ?? [] },
    suggestions: (d.suggestions ?? []).map((s) => ({ ...s, content: s.content ?? {} })),
    changes: d.changes ?? [],
  }
}

export default function VideoOptimizer() {
  const { id = '' } = useParams()
  const q = useQuery({ queryKey: ['video', id], queryFn: () => api.video(id), enabled: !!id })
  const detail = useMemo(() => (q.data?.video && q.data.creator ? normalize(q.data) : undefined), [q.data])

  if (q.isLoading) return <OptimizerSkeleton />
  if (q.error && !detail) {
    if (q.error instanceof ApiError && q.error.status === 404) return <NotFound />
    return <ErrorState error={q.error} onRetry={() => q.refetch()} />
  }
  if (!detail) return <NotFound />

  return (
    <OptimizerProvider key={id} detail={detail}>
      <Workspace />
    </OptimizerProvider>
  )
}

function NotFound() {
  return (
    <EmptyState
      icon={<SearchX />}
      title="Video not found"
      description="It may have been removed from the studio. Re-audit the creator to fetch their latest videos."
      action={
        <Link to="/creators">
          <Button variant="secondary">Back to creators</Button>
        </Link>
      }
    />
  )
}

function Workspace() {
  const { detail, setTab, video, tab } = useOptimizer()
  const nav = useNavigate()

  useEffect(() => {
    document.title = `${video.title || 'Video'} · Optimizer · Kleos Studio`
  }, [video.title])

  // [ / ] = previous / next video, 1-5 = element tabs (not while typing)
  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      if (e.metaKey || e.ctrlKey || e.altKey || e.defaultPrevented) return
      const t = e.target as HTMLElement | null
      if (t?.closest('input, textarea, select, [contenteditable="true"], [role="dialog"], [role="menu"], [role="listbox"]')) return
      if (document.querySelector('[role="dialog"]')) return
      if (e.key === '[' && detail.prevId) {
        e.preventDefault()
        nav(videoPath(detail.prevId, tab))
      } else if (e.key === ']' && detail.nextId) {
        e.preventDefault()
        nav(videoPath(detail.nextId, tab))
      } else if (/^[1-5]$/.test(e.key)) {
        e.preventDefault()
        setTab(VIDEO_ELEMENTS[Number(e.key) - 1])
      }
    }
    window.addEventListener('keydown', on)
    return () => window.removeEventListener('keydown', on)
  }, [detail.prevId, detail.nextId, nav, setTab, tab])

  return (
    <div>
      <TopBar />
      <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,62fr)_minmax(0,38fr)] xl:grid-rows-[auto_auto_1fr]">
        <div className="min-w-0 xl:col-start-1 xl:row-start-1">
          <DraftEditor />
        </div>
        <aside className="min-w-0 xl:col-start-2 xl:row-span-3 xl:row-start-1" aria-label="AI co-pilot">
          <div className="xl:sticky xl:top-5">
            <AIPanel className="xl:max-h-[calc(100vh-56px-40px)]" />
          </div>
        </aside>
        <div className="min-w-0 xl:col-start-1 xl:row-start-2">
          <Previews />
        </div>
        <div className="min-w-0 space-y-5 xl:col-start-1 xl:row-start-3">
          <RealPerformance />
          <RetentionPanel />
          <AuditSection />
        </div>
      </div>
      <ApplyBar />
    </div>
  )
}
