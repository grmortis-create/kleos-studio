import { useState } from 'react'
import { Link } from 'react-router'
import { Activity as ActivityIcon, CheckCircle2, CircleSlash, Loader2, XCircle, X } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn } from '@/lib/format'
import { useJobs } from '@/lib/live'
import type { Job } from '@/lib/types'
import { Badge, EmptyState, IconButton, Progress, Sheet } from '@/components/ui'

const typeLabel: Record<string, string> = {
  audit: 'Audit',
  discovery: 'Greek Radar',
  ai: 'AI',
  thumbgen: 'Images',
  comfy: 'ComfyUI',
  clips: 'Shorts',
  clipengine: 'Clip engine',
  social: 'Instagram & TikTok',
  analytics: 'YouTube Analytics',
  links: 'Links',
  refresh: 'Refresh',
  publish: 'Publish',
}

function JobRow({ job }: { job: Job }) {
  const running = job.status === 'running' || job.status === 'queued'
  const Icon = running ? Loader2 : job.status === 'done' ? CheckCircle2 : job.status === 'error' ? XCircle : CircleSlash
  const color = running ? 'var(--accent)' : job.status === 'done' ? 'var(--good)' : job.status === 'error' ? 'var(--critical)' : 'var(--fg-3)'
  const link = job.videoId ? `/videos/${job.videoId}` : job.creatorId ? `/creators/${job.creatorId}` : job.type === 'discovery' ? '/radar' : undefined
  return (
    <div className="rounded-xl border border-line bg-surface-2 p-3">
      <div className="flex items-start gap-2.5">
        <Icon className={cn('mt-0.5 size-4 shrink-0', running && 'animate-spin')} style={{ color }} />
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <Badge>{typeLabel[job.type] ?? job.type}</Badge>
            <span className="text-[11.5px] text-fg-3">{ago(job.createdAt)}</span>
          </div>
          {link ? (
            <Link to={link} className="mt-1 block truncate text-[13px] font-medium text-fg hover:underline">
              {job.title}
            </Link>
          ) : (
            <div className="mt-1 truncate text-[13px] font-medium text-fg">{job.title}</div>
          )}
          <div className={cn('mt-0.5 text-[12px]', job.status === 'error' ? 'text-critical-text' : 'text-fg-3')}>
            {job.status === 'error' ? job.error : job.message}
          </div>
          {running && <Progress value={job.progress} className="mt-2" />}
        </div>
        {running && (
          <IconButton label="Cancel job" size="sm" onClick={() => api.cancelJob(job.id)}>
            <X className="size-3.5" />
          </IconButton>
        )}
      </div>
    </div>
  )
}

export function JobsButton({ count }: { count: number }) {
  const [open, setOpen] = useState(false)
  const jobs = useJobs()
  return (
    <>
      <button
        onClick={() => setOpen(true)}
        className={cn(
          'relative flex h-9 items-center gap-2 rounded-lg px-2.5 text-[13px] font-medium transition-colors',
          count ? 'bg-accent-soft text-accent' : 'text-fg-3 hover:bg-surface-2 hover:text-fg',
        )}
        aria-label="Background jobs"
      >
        {count ? <Loader2 className="size-4 animate-spin" /> : <ActivityIcon className="size-[18px]" />}
        {count ? `${count} running` : 'Jobs'}
      </button>
      <Sheet open={open} onOpenChange={setOpen} title="Background jobs" description="Audits, AI runs, discovery and renders - live.">
        {jobs.length === 0 ? (
          <EmptyState icon={<ActivityIcon />} title="No jobs yet" description="Audits, AI generations and discovery runs show up here." />
        ) : (
          <div className="space-y-2">
            {jobs.map((j) => (
              <JobRow key={j.id} job={j} />
            ))}
          </div>
        )}
      </Sheet>
    </>
  )
}
