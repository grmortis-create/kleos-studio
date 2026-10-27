// Shorts clips: send long videos to the user's own clip system ("YouTube
// Automation Studio") and review the resulting Shorts with their metadata.
import { useCallback, useEffect, useRef, useState } from 'react'
import { RefreshCw, Scissors } from 'lucide-react'
import { Button, PageHeader } from '@/components/ui'
import { ClipsStatusCard, useClipsStatus } from '@/components/creative/ClipsStatus'
import { CreateShortsCard } from '@/components/creative/CreateShorts'
import { ClipJobsCard, useClipJobs } from '@/components/creative/ClipJobs'

export default function Clips() {
  const status = useClipsStatus()
  const jobs = useClipJobs()
  const [expanded, setExpanded] = useState<string[]>([])
  const autoOpened = useRef(false)
  const formRef = useRef<HTMLDivElement>(null)
  const jobsRef = useRef<HTMLDivElement>(null)

  // Open the newest finished job the first time the list loads.
  useEffect(() => {
    if (autoOpened.current || !jobs.data) return
    autoOpened.current = true
    const first = jobs.data.find((j) => (j.clips ?? []).length > 0)
    if (first) setExpanded([first.id])
  }, [jobs.data])

  const toggle = useCallback((id: string) => setExpanded((e) => (e.includes(id) ? e.filter((x) => x !== id) : [...e, id])), [])
  const toForm = () => formRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' })

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Creative"
        title="Shorts clips"
        subtitle="Turn long videos into captioned vertical Shorts with your own clip system, then polish each title against the rubric."
        actions={
          <>
            <Button variant="secondary" loading={status.isFetching && !status.isLoading} icon={<RefreshCw className="size-4" />} onClick={() => status.refetch()}>
              Check clip system
            </Button>
            <Button variant="brand" icon={<Scissors className="size-4" />} onClick={toForm}>
              Create Shorts
            </Button>
          </>
        }
      />

      <div className="grid grid-cols-12 gap-5">
        <div className="col-span-12 xl:col-span-4">
          <div className="xl:sticky xl:top-4">
            <ClipsStatusCard q={status} />
          </div>
        </div>
        <div className="col-span-12 scroll-mt-6 xl:col-span-8" ref={formRef}>
          <CreateShortsCard
            status={status.data}
            onCreated={(id) => {
              setExpanded((e) => (e.includes(id) ? e : [id, ...e]))
              requestAnimationFrame(() => jobsRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }))
            }}
          />
        </div>
      </div>

      <div ref={jobsRef} className="scroll-mt-6">
        <ClipJobsCard q={jobs} expanded={expanded} onToggle={toggle} onCreate={toForm} />
      </div>
    </div>
  )
}
