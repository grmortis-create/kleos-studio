// AI co-pilot (right column): models, task and options, generation with
// live progress, results of the selected batch (compare view, judge verdict,
// per-provider errors) and the history of earlier batches.
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AlertTriangle,
  AlignLeft,
  ChevronDown,
  Columns3,
  Gavel,
  History,
  Image as ImageIcon,
  Link2,
  Sparkles,
  Tags as TagsIcon,
  Type,
  Wand2,
} from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { ago, cn, plural } from '@/lib/format'
import { useHotkey, useLocalState } from '@/lib/hooks'
import { trackJob, useJob } from '@/lib/live'
import { TASKS } from '@/lib/meta'
import type { AITarget, Job, Suggestion, Task } from '@/lib/types'
import { Badge, Button, Card, Dialog, EmptyState, Field, Input, Kbd, Progress, Segmented, Select, Skeleton, Switch, Textarea, Tooltip } from '@/components/ui'
import { ScorePill } from '@/components/score'
import { AITargetPicker, Markdown, ProviderIcon, isTextProvider, useDefaultTargets, useProviders } from '@/components/domain'
import { parseGenResult, useOptimizer, type GenResult } from './context'
import { SuggestionCard } from './SuggestionCard'
import { QuickCheck } from './QuickCheck'

type GenTask = Extract<Task, 'full' | 'titles' | 'description' | 'tags' | 'thumbnail' | 'links'>
type Lang = 'auto' | 'el' | 'en'

const TASK_OPTIONS: { value: GenTask; label: string; icon: ReactNode }[] = [
  { value: 'full', label: 'Full', icon: <Wand2 /> },
  { value: 'titles', label: 'Titles', icon: <Type /> },
  { value: 'description', label: 'Description', icon: <AlignLeft /> },
  { value: 'tags', label: 'Tags', icon: <TagsIcon /> },
  { value: 'thumbnail', label: 'Thumbnail', icon: <ImageIcon /> },
  { value: 'links', label: 'Links', icon: <Link2 /> },
]

interface Batch {
  id: string
  task: Task
  createdAt: string
  items: Suggestion[]
}

/** Groups the video's text suggestions by batch, newest first. */
function groupBatches(list: Suggestion[]): Batch[] {
  const map = new Map<string, Batch>()
  for (const s of list) {
    if (s.task === 'thumbnail_image') continue
    const id = s.batchId || `single-${s.id}`
    const b = map.get(id) ?? { id, task: s.task, createdAt: s.createdAt, items: [] }
    b.items.push(s)
    if (s.task !== 'judge') b.task = s.task
    if (s.createdAt < b.createdAt) b.createdAt = s.createdAt
    map.set(id, b)
  }
  return [...map.values()].sort((a, b) => b.createdAt.localeCompare(a.createdAt))
}

const isActive = (j?: Job) => !!j && (j.status === 'queued' || j.status === 'running')

export function AIPanel({ className }: { className?: string }) {
  const { video, detail } = useOptimizer()
  const qc = useQueryClient()
  const providers = useProviders()
  const defaults = useDefaultTargets()
  const [targets, setTargets] = useLocalState<AITarget[]>('optimizer:targets', [])
  const [storedTask, setTask] = useLocalState<GenTask>('optimizer:task', 'full')
  const task: GenTask = TASK_OPTIONS.some((o) => o.value === storedTask) ? storedTask : 'full'
  const [language, setLanguage] = useLocalState<Lang>('optimizer:language', 'auto')
  const [tone, setTone] = useLocalState<string>('optimizer:tone', '')
  const [count, setCount] = useLocalState<string>('optimizer:count', '5')
  const [judge, setJudge] = useLocalState<boolean>('optimizer:judge', false)
  const [instructions, setInstructions] = useState('')
  const [starting, setStarting] = useState(false)
  const [selected, setSelected] = useState<string | null>(null)
  const [expected, setExpected] = useState<Record<string, number>>({})
  const [setupOpen, setSetupOpen] = useState(true)
  const scroller = useRef<HTMLDivElement>(null)

  const ready = useMemo(() => (providers.data ?? []).filter((p) => p.status === 'ready' && p.enabled && isTextProvider(p)), [providers.data])
  const validTargets = useMemo(() => targets.filter((t) => ready.some((p) => p.id === t.provider)), [targets, ready])

  // first visit: take the studio defaults
  const seeded = useRef(false)
  useEffect(() => {
    if (seeded.current || providers.isLoading || !ready.length) return
    seeded.current = true
    if (validTargets.length) return
    const usable = defaults.filter((t) => ready.some((p) => p.id === t.provider))
    setTargets(usable.length ? usable : [{ provider: ready[0].id, model: ready[0].defaultModel }])
  }, [defaults, ready, providers.isLoading, validTargets.length, setTargets])

  const batches = useMemo(() => groupBatches(detail.suggestions ?? []), [detail.suggestions])
  const batchId = selected ?? batches[0]?.id ?? null

  const run = async () => {
    if (starting) return
    if (!validTargets.length) {
      toast.error('Choose at least one AI model')
      return
    }
    setStarting(true)
    try {
      const job = await api.generate({
        task,
        videoId: video.id,
        creatorId: video.creatorId || undefined,
        targets: validTargets,
        language,
        tone: tone.trim() || undefined,
        count: task === 'titles' || task === 'full' ? Number(count) : undefined,
        instructions: instructions.trim() || undefined,
        judge: judge && validTargets.length > 1,
      })
      setExpected((e) => ({ ...e, [job.id]: validTargets.length }))
      setSelected(job.id)
      setSetupOpen(false)
      requestAnimationFrame(() => scroller.current?.scrollTo({ top: 0, behavior: 'smooth' }))
      trackJob(job, {
        success: 'AI answers ready',
        onDone: () => {
          qc.invalidateQueries({ queryKey: ['suggestions', 'batch', job.id] })
          qc.invalidateQueries({ queryKey: ['video', video.id] })
        },
      })
    } catch (e) {
      toast.error('Could not start the AI', { description: (e as Error).message })
    } finally {
      setStarting(false)
    }
  }

  useHotkey('mod+enter', (e) => {
    if (document.querySelector('[role="dialog"]')) return
    e.preventDefault()
    run()
  })

  const showCount = task === 'titles' || task === 'full'
  const multi = validTargets.length > 1

  return (
    <Card className={cn('flex flex-col', className)}>
      <div className="flex items-center justify-between gap-2 border-b border-line px-4 py-3">
        <div className="flex items-center gap-2">
          <span className="flex size-7 items-center justify-center rounded-lg brand-bg text-white">
            <Sparkles className="size-4" />
          </span>
          <div>
            <h2 className="text-[14px] font-semibold text-fg">AI co-pilot</h2>
            <p className="text-[11.5px] text-fg-3">Answers are re-scored with the rubric</p>
          </div>
        </div>
        {batches.length > 0 && <HistoryMenu batches={batches} value={batchId} onChange={setSelected} />}
      </div>

      <div ref={scroller} className="min-h-0 flex-1 overflow-y-auto">
        <QuickCheck targets={validTargets} />
        {!setupOpen && (
          <div className="flex items-center gap-2 border-b border-line px-4 py-2.5">
            <button
              className="flex min-w-0 flex-1 items-center gap-2 text-left text-[12.5px] text-fg-2 hover:text-fg"
              onClick={() => setSetupOpen(true)}
              aria-expanded={false}
            >
              <ChevronDown className="size-3.5 shrink-0 text-fg-3" />
              <span className="truncate">
                <span className="font-medium text-fg">{TASK_OPTIONS.find((o) => o.value === task)?.label}</span> · {plural(validTargets.length, 'model')} ·{' '}
                {language === 'auto' ? 'Auto language' : language === 'el' ? 'Ελληνικά' : 'English'}
                {judge && multi ? ' · judge' : ''}
              </span>
            </button>
            <Button size="xs" variant="primary" loading={starting} disabled={!validTargets.length} onClick={run} icon={<Sparkles className="size-3.5" />}>
              Run again
            </Button>
          </div>
        )}
        <div className={cn('space-y-4 px-4 py-4', !setupOpen && 'hidden')}>
          {batchId && (
            <div className="-mt-1 -mb-1 flex justify-end">
              <button className="flex items-center gap-1 text-[11.5px] font-medium text-fg-3 hover:text-fg" onClick={() => setSetupOpen(false)}>
                <ChevronDown className="size-3.5 rotate-180" />
                Hide setup
              </button>
            </div>
          )}
          <div role="radiogroup" aria-label="Task" className="grid grid-cols-3 gap-1.5">
            {TASK_OPTIONS.map((o) => (
              <button
                key={o.value}
                role="radio"
                aria-checked={task === o.value}
                onClick={() => setTask(o.value)}
                className={cn(
                  'flex h-9 items-center justify-center gap-1.5 rounded-lg border text-[12.5px] font-medium transition-colors [&>svg]:size-3.5',
                  task === o.value ? 'border-accent bg-accent-soft text-fg' : 'border-line bg-surface-2 text-fg-3 hover:text-fg',
                )}
              >
                {o.icon}
                {o.label}
              </button>
            ))}
          </div>
          <p className="-mt-2 text-[11.5px] text-fg-3">{TASKS[task].description}</p>

          <Field label={`Models${validTargets.length ? ` · ${validTargets.length} selected` : ''}`}>
            <AITargetPicker value={validTargets} onChange={setTargets} needVision={task === 'thumbnail' || task === 'full'} />
          </Field>

          <div className="grid grid-cols-[1fr_auto] gap-3">
            <Field label="Language">
              <Segmented
                size="sm"
                value={language}
                onChange={setLanguage}
                className="w-full [&>button]:flex-1 [&>button]:justify-center"
                options={[
                  { value: 'auto', label: 'Auto' },
                  { value: 'el', label: 'Ελληνικά' },
                  { value: 'en', label: 'English' },
                ]}
              />
            </Field>
            {showCount && (
              <Field label="Titles">
                <Select size="sm" value={count} onChange={setCount} className="w-[76px]" options={['3', '5', '8', '10'].map((v) => ({ value: v, label: v }))} />
              </Field>
            )}
          </div>
          <Field label="Tone">
            <Input inputSize="sm" value={tone} onChange={(e) => setTone(e.target.value)} placeholder="Default from Settings (e.g. playful, curious, no clickbait)" />
          </Field>
          <Field label="Extra instructions">
            <Textarea
              value={instructions}
              onChange={(e) => setInstructions(e.target.value)}
              rows={2}
              className="min-h-16 text-[13px]"
              placeholder="e.g. keep the brand name, mention the recipe, target “μουσακάς”"
            />
          </Field>
          <Tooltip content={multi ? undefined : 'Select two or more models to let a judge compare them'}>
            <div>
              <Switch
                checked={judge && multi}
                onChange={setJudge}
                disabled={!multi}
                label="Let a judge pick the best"
                hint="A model compares the answers and explains its pick"
              />
            </div>
          </Tooltip>

          <Tooltip content={!validTargets.length ? 'Connect or select an AI model first' : undefined}>
            <div>
              <Button variant="brand" size="lg" className="w-full" loading={starting} disabled={!validTargets.length} onClick={run} icon={<Sparkles className="size-4" />}>
                Generate {TASK_OPTIONS.find((o) => o.value === task)?.label.toLowerCase()}
                {validTargets.length > 1 ? ` · ${validTargets.length} models` : ''}
                <span className="ml-1 hidden items-center gap-0.5 opacity-80 sm:inline-flex">
                  <Kbd>Ctrl</Kbd>
                  <Kbd>↵</Kbd>
                </span>
              </Button>
            </div>
          </Tooltip>
        </div>

        <div className={cn('px-4 py-4', setupOpen && 'border-t border-line')}>
          {batchId ? (
            <BatchResults key={batchId} batchId={batchId} fallback={batches.find((b) => b.id === batchId)?.items ?? []} expected={expected[batchId]} />
          ) : (
            <EmptyState
              className="py-8"
              icon={<Sparkles />}
              title="No AI answers yet"
              description="Pick models and a task, then generate. Every answer is re-scored with the same rubric as the draft."
            />
          )}
        </div>
      </div>
    </Card>
  )
}

/* ------------------------------------------------------------------ */

function HistoryMenu({ batches, value, onChange }: { batches: Batch[]; value: string | null; onChange: (id: string) => void }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button size="xs" variant="ghost" icon={<History className="size-3.5" />} onClick={() => setOpen(true)}>
        History · {batches.length}
      </Button>
      <Dialog open={open} onOpenChange={setOpen} title="AI history for this video" description="Every batch of answers, newest first." size="md">
        <ul className="space-y-1.5">
          {batches.map((b) => {
            const answers = b.items.filter((s) => s.task !== 'judge')
            const best = Math.max(0, ...answers.map((s) => s.scoreAfter))
            const hasJudge = b.items.some((s) => s.task === 'judge')
            return (
              <li key={b.id}>
                <button
                  onClick={() => {
                    onChange(b.id)
                    setOpen(false)
                  }}
                  className={cn(
                    'flex w-full items-center gap-3 rounded-xl border px-3 py-2.5 text-left transition-colors',
                    b.id === value ? 'border-accent bg-accent-soft' : 'border-line bg-surface-2 hover:border-line-strong',
                  )}
                >
                  <div className="flex -space-x-1.5">
                    {answers.slice(0, 4).map((s) => (
                      <ProviderIcon key={s.id} provider={s.provider} className="ring-2 ring-[var(--surface-2)]" />
                    ))}
                  </div>
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5 text-[13px] font-medium text-fg">
                      {TASKS[b.task]?.label ?? b.task}
                      {hasJudge && <Gavel className="size-3.5 text-fg-3" />}
                    </div>
                    <div className="text-[11.5px] text-fg-3">
                      {plural(answers.length, 'answer')} · {ago(b.createdAt)}
                    </div>
                  </div>
                  {best > 0 && <ScorePill value={best} size="sm" />}
                </button>
              </li>
            )
          })}
        </ul>
      </Dialog>
    </>
  )
}

/* ------------------------------------------------------------------ */

function BatchResults({ batchId, fallback, expected }: { batchId: string; fallback: Suggestion[]; expected?: number }) {
  const single = batchId.startsWith('single-')
  const live = useJob(single ? null : batchId)
  const fetchedJob = useQuery({
    queryKey: ['ai-job', batchId],
    queryFn: () => api.job(batchId),
    enabled: !single && !live,
    retry: false,
    staleTime: Infinity,
  })
  const job = live ?? fetchedJob.data
  const running = isActive(job)
  const list = useQuery({
    queryKey: ['suggestions', 'batch', batchId],
    queryFn: () => api.suggestions({ batchId }),
    enabled: !single,
    placeholderData: fallback.length ? fallback : undefined,
    refetchInterval: running ? 5000 : false,
  })
  const items = useMemo(() => (single ? fallback : (list.data ?? fallback)) ?? [], [single, list.data, fallback])
  const result: GenResult | undefined = parseGenResult(job)
  const judgeSug = items.find((s) => s.task === 'judge')
  const answers = useMemo(() => items.filter((s) => s.task !== 'judge').sort((a, b) => b.scoreAfter - a.scoreAfter), [items])
  const bestId = result?.bestId ?? (answers.length > 1 ? answers[0]?.id : undefined)
  const winnerId = result?.winnerId
  const errors = result?.errors ?? []
  const pending = running ? Math.max(0, (expected ?? 0) - answers.length - errors.length) : 0
  const [compare, setCompare] = useState(false)
  const task = answers[0]?.task

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <div className="min-w-0">
          <div className="flex items-center gap-2 text-[13px] font-semibold text-fg">
            {task ? (TASKS[task]?.label ?? task) : 'Results'}
            {answers.length > 0 && <Badge>{plural(answers.length, 'answer')}</Badge>}
          </div>
          <div className="text-[11.5px] text-fg-3">{answers[0] ? ago(answers[0].createdAt) : running ? 'Started just now' : ''}</div>
        </div>
        {answers.length > 1 && (
          <Button size="xs" variant="secondary" icon={<Columns3 className="size-3.5" />} onClick={() => setCompare(true)}>
            Compare side by side
          </Button>
        )}
      </div>

      {running && job && (
        <div className="animate-fade-in">
          <div className="space-y-2 rounded-xl border border-line bg-surface-2 px-3 py-2.5">
            <div className="flex items-center justify-between gap-2 text-[12.5px]">
              <span className="flex min-w-0 items-center gap-2 text-fg-2">
                <span className="size-1.5 shrink-0 animate-pulse rounded-full bg-accent" />
                <span className="truncate">{job.message || 'Working…'}</span>
              </span>
              <span className="text-fg-3 tabular">{Math.round((job.progress ?? 0) * 100)}%</span>
            </div>
            <Progress value={job.progress} />
          </div>
        </div>
      )}

      {errors.length > 0 && (
        <div className="space-y-1.5">
          {errors.map((e, i) => (
            <div key={i} className="flex gap-2 rounded-xl border border-[color-mix(in_oklab,var(--critical),transparent_60%)] bg-[color-mix(in_oklab,var(--critical),transparent_92%)] px-3 py-2">
              <AlertTriangle className="mt-0.5 size-4 shrink-0 text-critical-text" />
              <div className="min-w-0 text-[12.5px]">
                <div className="font-medium text-fg">
                  {e.provider}
                  {e.model ? <span className="font-normal text-fg-3"> · {e.model}</span> : null} failed
                </div>
                <div className="break-words text-fg-3">{e.error}</div>
              </div>
            </div>
          ))}
        </div>
      )}
      {job?.status === 'error' && !errors.length && job.error && (
        <div className="rounded-xl border border-[color-mix(in_oklab,var(--critical),transparent_60%)] px-3 py-2 text-[12.5px] text-critical-text">{job.error}</div>
      )}

      {judgeSug && <JudgeVerdict s={judgeSug} />}
      {result?.judgeError && (
        <div className="rounded-xl border border-line bg-surface-2 px-3 py-2 text-[12.5px] text-fg-3">
          <Gavel className="mr-1.5 inline size-3.5" />
          The judge could not decide: {result.judgeError}
        </div>
      )}

      <div className="space-y-3">
        {answers.map((s) => (
          <SuggestionCard key={s.id} s={s} best={answers.length > 1 && s.id === bestId} winner={s.id === winnerId} />
        ))}
        {Array.from({ length: pending }).map((_, i) => (
          <div key={`p${i}`} className="space-y-2.5 rounded-xl border border-line p-3.5">
            <div className="flex items-center gap-2.5">
              <Skeleton className="size-6 rounded-md" />
              <Skeleton className="h-4 w-32" />
            </div>
            <Skeleton className="h-14" />
            <Skeleton className="h-9" />
          </div>
        ))}
        {!running && !answers.length && !errors.length && list.isLoading && <Skeleton className="h-40" />}
      </div>

      <Dialog open={compare} onOpenChange={setCompare} title="Compare answers" description="One column per model. Use any value - it goes into the draft." size="full">
        <div className="grid gap-4" style={{ gridTemplateColumns: `repeat(${Math.min(answers.length, 4)}, minmax(300px, 1fr))` }}>
          {answers.map((s) => (
            <SuggestionCard key={s.id} s={s} best={answers.length > 1 && s.id === bestId} winner={s.id === winnerId} />
          ))}
        </div>
      </Dialog>
    </div>
  )
}

function JudgeVerdict({ s }: { s: Suggestion }) {
  const [open, setOpen] = useState(true)
  const text = [s.content?.text, s.content?.rationale].filter(Boolean).join('\n\n')
  if (!text) return null
  return (
    <div className="overflow-hidden rounded-xl border border-accent/40 bg-accent-soft">
      <button className="flex w-full items-center gap-2 px-3 py-2 text-left" onClick={() => setOpen((v) => !v)}>
        <Gavel className="size-4 text-accent" />
        <span className="text-[12.5px] font-semibold text-fg">Judge's verdict</span>
        <span className="truncate text-[11.5px] text-fg-3">
          {s.provider}
          {s.model ? ` · ${s.model}` : ''}
        </span>
        <span className="ml-auto text-[11.5px] text-fg-3">{open ? 'Hide' : 'Show'}</span>
      </button>
      {open && (
        <div className="max-h-72 overflow-y-auto border-t border-accent/20 px-3 py-2">
          <Markdown text={text} className="text-[12.5px]" />
        </div>
      )}
    </div>
  )
}
