// Routing: default model per task, the default compare set, the judge model
// and the default image generator. Stored in the studio settings.
import { useEffect, useMemo, useRef, useState } from 'react'
import { Link } from 'react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Gavel, ImagePlus, Route, Scale, Swords } from 'lucide-react'
import { api } from '@/lib/api'
import { TASKS } from '@/lib/meta'
import type { AIProvider, AITarget, Settings, Task } from '@/lib/types'
import { Badge, Card, CardBody, CardHeader, ErrorState, Skeleton } from '@/components/ui'
import { AITargetPicker } from '@/components/domain'
import { SaveBar, useSettings } from '@/components/settings/shared'
import { TargetSelect, isImageProvider, isReady, isTextProvider, providerLabel } from './shared'

const ROUTED_TASKS: Task[] = ['quick', 'titles', 'description', 'tags', 'thumbnail', 'full', 'channel_strategy', 'outreach', 'shorts_metadata', 'clips', 'retention', 'sponsor', 'brands', 'channel_brief']
const VISION_TASKS: Task[] = ['thumbnail', 'full']
// ComfyUI / Asset Studio are kind "local" too, so the picker is limited to API + CLI text models.
const TEXT_KINDS = ['api', 'cli']

interface RoutingDraft {
  routing: Record<string, AITarget>
  arenaTargets: AITarget[]
  judgeTarget: AITarget
  imageTarget: AITarget
}

const empty: AITarget = { provider: '', model: '' }
const norm = (t?: AITarget | null): AITarget => ({ provider: t?.provider ?? '', model: t?.model ?? '' })

function fromSettings(s: Settings): RoutingDraft {
  const routing: Record<string, AITarget> = {}
  for (const t of ROUTED_TASKS) routing[t] = norm(s.routing?.[t])
  return {
    routing,
    arenaTargets: (s.arenaTargets ?? []).map(norm).filter((t) => t.provider),
    judgeTarget: norm(s.judgeTarget),
    imageTarget: norm(s.imageTarget),
  }
}

export function RoutingPanel({ providers }: { providers: AIProvider[] }) {
  const q = useSettings()
  const qc = useQueryClient()
  const base = useMemo(() => (q.data ? fromSettings(q.data) : null), [q.data])
  const [draft, setDraft] = useState<RoutingDraft | null>(null)
  const dirty = !!draft && !!base && JSON.stringify(draft) !== JSON.stringify(base)
  const dirtyRef = useRef(dirty)
  dirtyRef.current = dirty
  useEffect(() => {
    if (base && (!draft || !dirtyRef.current)) setDraft(base)
  }, [base]) // eslint-disable-line react-hooks/exhaustive-deps

  const text = useMemo(() => providers.filter(isTextProvider), [providers])
  const images = useMemo(() => providers.filter(isImageProvider), [providers])
  const readyText = text.filter(isReady)

  const m = useMutation({
    mutationFn: (d: RoutingDraft) =>
      api.saveSettings({
        // empty provider = automatic (the map is merged server side, so send every task)
        routing: d.routing,
        arenaTargets: d.arenaTargets,
        judgeTarget: d.judgeTarget,
        imageTarget: d.imageTarget,
      }),
    onSuccess: (s) => {
      qc.setQueryData(['settings'], s)
      setDraft(fromSettings(s))
      toast.success('Routing saved')
    },
    onError: (e: Error) => toast.error('Could not save routing', { description: e.message }),
  })

  if (q.isLoading || !draft) return <Skeleton className="h-[520px]" />
  if (q.error) return <ErrorState error={q.error} onRetry={() => q.refetch()} />

  const firstArena = draft.arenaTargets[0]
  const autoHint = firstArena
    ? `Automatic → ${providerLabel(firstArena.provider, providers)}${firstArena.model ? ` · ${firstArena.model}` : ''}`
    : readyText[0]
      ? `Automatic → ${readyText[0].name}`
      : 'Automatic'

  const setRoute = (task: string, t: AITarget) => setDraft({ ...draft, routing: { ...draft.routing, [task]: t } })

  return (
    <div className="space-y-5">
      {readyText.length === 0 && (
        <div className="rounded-xl border border-dashed border-line-strong p-4 text-[13px] text-fg-3">
          No text AI is ready yet - connect one in the <b className="text-fg-2">Text AI</b> or <b className="text-fg-2">CLIs</b> tab, then pick defaults here.
        </div>
      )}

      <Card>
        <CardHeader
          title="Default model per task"
          subtitle="Used when a “Generate with AI” action runs without an explicit model (also by MCP agents and scheduled jobs)."
          icon={<Route className="size-4" />}
        />
        <CardBody className="space-y-1">
          <div className="hidden grid-cols-[minmax(0,0.9fr)_minmax(0,1.4fr)] gap-4 px-2 pb-1 text-[11.5px] font-medium text-fg-3 md:grid">
            <span>Task</span>
            <span>Provider · model</span>
          </div>
          {ROUTED_TASKS.map((t) => {
            const v = draft.routing[t] ?? empty
            return (
              <div key={t} className="grid grid-cols-1 items-center gap-2 rounded-xl px-2 py-2.5 transition-colors hover:bg-surface-2 md:grid-cols-[minmax(0,0.9fr)_minmax(0,1.4fr)] md:gap-4">
                <div className="min-w-0">
                  <div className="flex items-center gap-2 text-[13.5px] font-medium text-fg">
                    {TASKS[t].label}
                    {VISION_TASKS.includes(t) && <Badge className="h-[18px] px-1 text-[10.5px]">vision</Badge>}
                  </div>
                  <div className="truncate text-[12px] text-fg-3">{TASKS[t].description}</div>
                </div>
                <TargetSelect
                  size="sm"
                  value={v}
                  onChange={(nv) => setRoute(t, nv)}
                  providers={text}
                  autoLabel={autoHint}
                  needVision={VISION_TASKS.includes(t)}
                  ariaLabel={TASKS[t].label}
                />
              </div>
            )
          })}
        </CardBody>
      </Card>

      <div className="grid grid-cols-12 gap-4">
        <Card className="col-span-12 xl:col-span-7">
          <CardHeader
            title="Default compare set"
            subtitle="Pre-selected models when you generate with several AIs at once - the arena ranks them by the rubric."
            icon={<Swords className="size-4" />}
            actions={
              <Link to="/arena" className="text-[12.5px] font-medium text-accent hover:underline">
                Open arena
              </Link>
            }
          />
          <CardBody>
            <AITargetPicker value={draft.arenaTargets} onChange={(v) => setDraft({ ...draft, arenaTargets: v })} kinds={TEXT_KINDS} />
            {draft.arenaTargets.length > 0 && (
              <p className="mt-3 text-[12px] text-fg-3">
                {draft.arenaTargets.length} model(s) selected. The first one is also the automatic default for tasks without a route.
              </p>
            )}
          </CardBody>
        </Card>

        <div className="col-span-12 space-y-4 xl:col-span-5">
          <Card>
            <CardHeader title="Judge model" subtitle="Compares the answers of a multi-model run and names a winner." icon={<Gavel className="size-4" />} />
            <CardBody>
              <TargetSelect
                value={draft.judgeTarget}
                onChange={(v) => setDraft({ ...draft, judgeTarget: v })}
                providers={text}
                autoLabel="First model of the run"
                ariaLabel="Judge"
              />
              <p className="mt-2.5 flex items-start gap-1.5 text-[12px] text-fg-3">
                <Scale className="mt-0.5 size-3.5 shrink-0" />
                Every answer is also re-scored with the studio rubric - the judge only adds a qualitative opinion.
              </p>
            </CardBody>
          </Card>
          <Card>
            <CardHeader title="Default image generator" subtitle="Used for thumbnail images unless you pick one in the Thumbnail lab." icon={<ImagePlus className="size-4" />} />
            <CardBody>
              <TargetSelect
                value={draft.imageTarget}
                onChange={(v) => setDraft({ ...draft, imageTarget: v })}
                providers={images}
                autoLabel="First ready generator"
                ariaLabel="Image generator"
              />
            </CardBody>
          </Card>
        </div>
      </div>

      <SaveBar dirty={dirty} saving={m.isPending} onSave={() => m.mutate(draft)} onReset={() => base && setDraft(base)} label="Save routing" />
    </div>
  )
}
