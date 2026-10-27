// "Run a head-to-head": creator → video → task → models (+ judge) → api.generate,
// tracked as a job, with a link to the video optimizer when it is done.
import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { ArrowRight, CircleCheck, CircleX, Gavel, RotateCcw, Search, Swords } from 'lucide-react'
import { api } from '@/lib/api'
import { compact, cn, date, truncate } from '@/lib/format'
import { trackJob, useJob } from '@/lib/live'
import { TASKS } from '@/lib/meta'
import type { AITarget, Job, Task } from '@/lib/types'
import { Avatar, Button, Dialog, Field, Input, Progress, Segmented, Select, Skeleton, Switch, Tooltip } from '@/components/ui'
import { ScorePill } from '@/components/score'
import { AITargetPicker, VideoThumb, useDefaultTargets, useProviders } from '@/components/domain'
import { useSettings } from '@/components/settings/shared'
import { isReady, isTextProvider, providerLabel } from './shared'

export type ArenaTask = 'titles' | 'description' | 'tags' | 'thumbnail' | 'full' | 'links'
const TASK_OPTIONS: ArenaTask[] = ['titles', 'description', 'tags', 'thumbnail', 'full', 'links']
const TEXT_KINDS = ['api', 'cli']

function StepLabel({ n, children }: { n: number; children: ReactNode }) {
  return (
    <span className="inline-flex items-center gap-2">
      <span className="flex size-5 items-center justify-center rounded-full bg-surface-3 text-[11px] font-semibold text-fg-2">{n}</span>
      {children}
    </span>
  )
}

export function HeadToHeadDialog({
  open,
  onOpenChange,
  initialTask = 'titles',
}: {
  open: boolean
  onOpenChange: (v: boolean) => void
  initialTask?: ArenaTask
}) {
  const qc = useQueryClient()
  const providers = useProviders()
  const settings = useSettings()
  const defaults = useDefaultTargets()
  const [creatorId, setCreatorId] = useState<number | null>(null)
  const [videoId, setVideoId] = useState<string | null>(null)
  const [task, setTask] = useState<ArenaTask>(initialTask)
  const [targets, setTargets] = useState<AITarget[]>([])
  const [judge, setJudge] = useState(true)
  const [search, setSearch] = useState('')
  const [jobId, setJobId] = useState<string | null>(null)
  const [seeded, setSeeded] = useState(false)

  // reset when opened
  useEffect(() => {
    if (open) {
      setJobId(null)
      setTask(initialTask)
      setSearch('')
      setSeeded(false)
    }
  }, [open, initialTask])

  // seed the model selection: the compare set, else the first two ready text models
  const readyText = useMemo(() => (providers.data ?? []).filter((p) => isTextProvider(p) && isReady(p)), [providers.data])
  useEffect(() => {
    if (!open || seeded || !providers.data || settings.isLoading) return
    let seed = defaults.filter((t) => readyText.some((p) => p.id === t.provider))
    if (seed.length < 2) {
      for (const p of readyText) {
        if (seed.length >= 2) break
        if (!seed.some((t) => t.provider === p.id)) seed = [...seed, { provider: p.id, model: p.defaultModel }]
      }
    }
    setTargets(seed)
    setSeeded(true)
  }, [open, seeded, providers.data, settings.isLoading, defaults, readyText])

  const creators = useQuery({ queryKey: ['creators', { tracked: true }], queryFn: () => api.creators({ tracked: true }), enabled: open, staleTime: 60_000 })
  const creatorList = useMemo(() => [...(creators.data ?? [])].sort((a, b) => a.title.localeCompare(b.title)), [creators.data])
  useEffect(() => {
    if (open && creatorId === null && creatorList.length) setCreatorId(creatorList[0].id)
  }, [open, creatorId, creatorList])

  const videos = useQuery({
    queryKey: ['creator-videos', creatorId, 'h2h'],
    queryFn: () => api.creatorVideos(creatorId as number, { limit: 80 }),
    enabled: open && creatorId !== null,
    staleTime: 60_000,
  })
  const videoList = useMemo(() => {
    const s = search.trim().toLowerCase()
    return (videos.data ?? []).filter((v) => !s || v.title.toLowerCase().includes(s))
  }, [videos.data, search])
  const video = (videos.data ?? []).find((v) => v.id === videoId)

  const run = useMutation({
    mutationFn: () =>
      api.generate({ task: task as Task, videoId: videoId ?? undefined, creatorId: creatorId ?? undefined, targets, judge: judge && targets.length > 1 }),
    onSuccess: (job: Job) => {
      setJobId(job.id)
      trackJob(job, {
        success: 'Head-to-head finished',
        onDone: () => {
          qc.invalidateQueries({ queryKey: ['arena'] })
          qc.invalidateQueries({ queryKey: ['ai-usage'] })
        },
      })
    },
    onError: (e: Error) => toast.error('Could not start the head-to-head', { description: e.message }),
  })

  const job = useJob(jobId)
  const judgeTarget = settings.data?.judgeTarget
  const judgeName = judgeTarget?.provider ? providerLabel(judgeTarget.provider, providers.data) : 'the first selected model'
  const needVision = task === 'thumbnail' || task === 'full'

  const blocker = !creatorId
    ? 'Pick a creator'
    : !videoId
      ? 'Pick a video'
      : targets.length < 2
        ? 'Pick at least two models to compare'
        : ''

  const running = !!jobId
  const finished = job && (job.status === 'done' || job.status === 'error' || job.status === 'canceled')
  const result = (job?.result ?? {}) as { suggestionIds?: number[]; errors?: { provider: string; error: string }[] | null; winnerId?: number; judgeError?: string }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={
        <span className="inline-flex items-center gap-2">
          <Swords className="size-4 text-fg-3" />
          Run a head-to-head
        </span>
      }
      description="Several models optimize the same video; the studio re-scores every answer with the rubric and the arena keeps score."
      footer={
        running ? (
          <>
            <Button
              variant="ghost"
              icon={<RotateCcw className="size-4" />}
              onClick={() => setJobId(null)}
              disabled={!finished}
            >
              Run another
            </Button>
            {videoId && (
              <Link to={`/videos/${videoId}`} onClick={() => onOpenChange(false)}>
                <Button variant="brand" iconRight={<ArrowRight className="size-4" />}>
                  Open in video optimizer
                </Button>
              </Link>
            )}
          </>
        ) : (
          <>
            <Button variant="ghost" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Tooltip content={blocker}>
              <span>
                <Button variant="brand" icon={<Swords className="size-4" />} disabled={!!blocker} loading={run.isPending} onClick={() => run.mutate()}>
                  Run with {targets.length} model{targets.length === 1 ? '' : 's'}
                </Button>
              </span>
            </Tooltip>
          </>
        )
      }
    >
      {running ? (
        <div className="space-y-5 py-2">
          <div className="flex items-start gap-4">
            {video && <VideoThumb video={video} className="w-40" />}
            <div className="min-w-0 flex-1">
              <div className="text-[12px] font-medium text-fg-3">{TASKS[task].label}</div>
              <div className="mt-0.5 line-clamp-2 text-[14.5px] font-semibold text-fg">{video?.title ?? job?.title ?? 'Head-to-head'}</div>
              <div className="mt-1 text-[12.5px] text-fg-3">{targets.map((t) => providerLabel(t.provider, providers.data)).join(' vs ')}</div>
            </div>
          </div>
          <div className="space-y-2">
            <div className="flex items-center justify-between text-[13px]">
              <span className="flex items-center gap-2 font-medium text-fg">
                {job?.status === 'done' ? (
                  <CircleCheck className="size-4 text-good-text" />
                ) : job?.status === 'error' || job?.status === 'canceled' ? (
                  <CircleX className="size-4 text-critical-text" />
                ) : null}
                {job?.status === 'done' ? 'Finished' : job?.status === 'error' ? 'Failed' : job?.status === 'canceled' ? 'Canceled' : 'Running…'}
              </span>
              <span className="tabular text-fg-3">{Math.round((job?.progress ?? 0) * 100)}%</span>
            </div>
            <Progress value={job?.progress ?? 0.02} color={job?.status === 'error' ? 'var(--critical)' : undefined} />
            <div className="text-[12.5px] text-fg-3">{job?.status === 'error' ? job.error : job?.message || 'Asking the models…'}</div>
          </div>
          {job?.status === 'done' && (
            <div className="rounded-xl border border-line bg-surface-2 px-4 py-3 text-[13px] text-fg-2">
              <b className="text-fg">{(result.suggestionIds ?? []).length} answer(s)</b> saved as drafts and scored with the rubric
              {result.winnerId ? ' · the judge picked a winner' : ''}.
              {(result.errors ?? []).length > 0 && (
                <div className="mt-1.5 space-y-0.5 text-[12.5px] text-critical-text">
                  {(result.errors ?? []).map((e, i) => (
                    <div key={i}>
                      {providerLabel(e.provider, providers.data)}: {truncate(e.error, 140)}
                    </div>
                  ))}
                </div>
              )}
              {result.judgeError && <div className="mt-1 text-[12.5px] text-fg-3">Judge: {truncate(result.judgeError, 140)}</div>}
              <div className="mt-1.5 text-[12.5px] text-fg-3">Review, approve and publish the best one in the video optimizer.</div>
            </div>
          )}
        </div>
      ) : (
        <div className="space-y-6">
          <Field label={<StepLabel n={1}>Creator</StepLabel>}>
            {creators.isLoading ? (
              <Skeleton className="h-9" />
            ) : creatorList.length === 0 ? (
              <div className="rounded-xl border border-dashed border-line-strong p-3 text-[13px] text-fg-3">
                No creators in the workspace yet.{' '}
                <Link to="/creators" className="font-medium text-accent hover:underline" onClick={() => onOpenChange(false)}>
                  Add one
                </Link>{' '}
                first.
              </div>
            ) : (
              <Select
                value={creatorId ? String(creatorId) : ''}
                onChange={(v) => {
                  setCreatorId(Number(v))
                  setVideoId(null)
                  setSearch('')
                }}
                options={creatorList.map((c) => ({
                  value: String(c.id),
                  label: (
                    <span className="inline-flex items-center gap-2">
                      <Avatar src={c.avatarUrl} name={c.title} size={20} />
                      {c.title}
                    </span>
                  ),
                  hint: `${compact(c.subscribers)} subs`,
                }))}
                placeholder="Choose a creator"
                ariaLabel="Creator"
              />
            )}
          </Field>

          <div className="space-y-1.5">
            <div className="flex items-center justify-between gap-3">
              <span className="text-[12.5px] font-medium text-fg-2">
                <StepLabel n={2}>Video</StepLabel>
              </span>
              <Input
                inputSize="sm"
                icon={<Search />}
                placeholder="Filter videos"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                className="w-56"
                aria-label="Filter videos"
              />
            </div>
            <div className="max-h-[248px] overflow-y-auto rounded-xl border border-line bg-surface-2 p-1" role="listbox" aria-label="Videos">
              {videos.isLoading || (creatorId !== null && !videos.data && !videos.error) ? (
                <div className="space-y-1 p-1">
                  {Array.from({ length: 4 }).map((_, i) => (
                    <Skeleton key={i} className="h-14" />
                  ))}
                </div>
              ) : videoList.length === 0 ? (
                <div className="px-3 py-6 text-center text-[13px] text-fg-3">{search ? 'No video matches.' : 'No audited videos for this creator yet.'}</div>
              ) : (
                videoList.map((v) => {
                  const sel = v.id === videoId
                  return (
                    <button
                      key={v.id}
                      type="button"
                      role="option"
                      aria-selected={sel}
                      onClick={() => setVideoId(v.id)}
                      className={cn(
                        'flex w-full items-center gap-3 rounded-lg px-2 py-1.5 text-left transition-colors',
                        sel ? 'bg-accent-soft ring-1 ring-[color-mix(in_oklab,var(--accent),transparent_50%)]' : 'hover:bg-surface-3',
                      )}
                    >
                      <VideoThumb video={v} className="w-[88px]" showScore={false} rounded="rounded-md" />
                      <div className="min-w-0 flex-1">
                        <div className="line-clamp-2 text-[13px] leading-snug font-medium text-fg">{v.title}</div>
                        <div className="mt-0.5 text-[11.5px] text-fg-3">
                          {compact(v.views)} views · {date(v.publishedAt)}
                          {v.isShort ? ' · Short' : ''}
                        </div>
                      </div>
                      <ScorePill value={v.scores?.overall} size="sm" />
                    </button>
                  )
                })
              )}
            </div>
          </div>

          <Field label={<StepLabel n={3}>Task</StepLabel>} hint={TASKS[task].description}>
            <Segmented<ArenaTask>
              value={task}
              onChange={setTask}
              className="flex-wrap"
              options={TASK_OPTIONS.map((t) => ({ value: t, label: TASKS[t].label }))}
            />
          </Field>

          <div className="space-y-1.5">
            <div className="flex items-center justify-between">
              <span className="text-[12.5px] font-medium text-fg-2">
                <StepLabel n={4}>Models</StepLabel>
              </span>
              <span className={cn('text-[12px]', targets.length < 2 ? 'text-[color-mix(in_oklab,var(--warning),var(--fg)_25%)]' : 'text-fg-3')}>
                {targets.length} selected · pick 2 to 8
              </span>
            </div>
            <AITargetPicker value={targets} onChange={(v) => setTargets(v.slice(0, 8))} kinds={TEXT_KINDS} needVision={needVision} />
          </div>

          <div className="rounded-xl border border-line bg-surface-2 px-4 py-3">
            <Switch
              checked={judge}
              onChange={setJudge}
              label={
                <span className="inline-flex items-center gap-2">
                  <Gavel className="size-4 text-fg-3" />
                  Let a judge pick the winner
                </span>
              }
              hint={`Uses ${judgeName} (set it in AI Hub → Routing). The rubric scores every answer either way.`}
            />
          </div>
        </div>
      )}
    </Dialog>
  )
}
