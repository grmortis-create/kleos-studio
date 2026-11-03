// Thumbnail generator (GPT Image / Nano Banana / Codex / ComfyUI / Asset
// Studio) with the text the image must show, and the AI art-direction card
// that drafts the prompt and the text options from a thumbnail review.
import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import {
  Banana,
  Boxes,
  SquareTerminal,
  ChevronLeft,
  ChevronRight,
  CircleCheck,
  CircleX,
  Dices,
  Lightbulb,
  Palette,
  Sparkles,
  Type,
  WandSparkles,
  Workflow,
  X,
} from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn } from '@/lib/format'
import { trackJob, useJobs } from '@/lib/live'
import { useLocalState } from '@/lib/hooks'
import type { AIProvider, AITarget, Suggestion, VideoDetail } from '@/lib/types'
import { Badge, Button, Card, CardBody, CardHeader, CopyButton, Field, IconButton, Input, Segmented, Select, Skeleton, Switch, Textarea, Tooltip } from '@/components/ui'
import { Delta, ScorePill } from '@/components/score'
import { AITargetPicker, isTextProvider, Markdown, ProviderIcon, useProviders } from '@/components/domain'
import { FieldBox, IMAGE_PROVIDER_IDS, isActive, isImageProvider, isReady, JobProgressLine, newestFirst, ProviderStatusBadge } from './shared'

const PROVIDER_ICON: Record<string, ReactNode> = {
  'openai-image': <Sparkles className="size-4" />,
  'gemini-image': <Banana className="size-4" />,
  comfyui: <Workflow className="size-4" />,
  'asset-studio': <Boxes className="size-4" />,
  'codex-image': <SquareTerminal className="size-4" />,
}

const PROMPT_BOOSTERS = [
  'YouTube thumbnail, 16:9, bold and readable at phone size',
  'one large subject, close-up face with a strong emotion',
  'high contrast, bright subject on a darker background',
  'clean uncluttered background, rim light',
  'complementary colors, vivid but natural skin tones',
  'leave the lower-right corner empty',
]

export function useImageProviders() {
  const q = useProviders()
  const list = useMemo(() => {
    const all = (q.data ?? []).filter(isImageProvider)
    const rank = (id: string) => {
      const i = IMAGE_PROVIDER_IDS.indexOf(id)
      return i < 0 ? 99 : i
    }
    return all.sort((a, b) => rank(a.id) - rank(b.id))
  }, [q.data])
  return { ...q, list }
}

/** Icon of an image generator (falls back to the generic provider icon). */
export function ImageProviderIcon({ id }: { id: string }) {
  const icon = PROVIDER_ICON[id]
  if (!icon) return <ProviderIcon provider={id} />
  return <span className="flex size-6 shrink-0 items-center justify-center rounded-md bg-surface-3 text-fg-2 [&>svg]:size-3.5">{icon}</span>
}

const modelOptions = (p?: AIProvider) =>
  p ? Array.from(new Set([p.defaultModel, ...(p.models ?? [])].filter(Boolean))).map((m) => ({ value: m, label: m })) : []

const modelLabel = (id?: string) => (id === 'comfyui' ? 'Checkpoint' : id === 'asset-studio' ? 'Engine' : 'Model')

/* ------------------------------------------------------------------ */
/* Generator                                                           */
/* ------------------------------------------------------------------ */

/** Same default as internal/creative (DefaultTextStyle). */
const DEFAULT_TEXT_STYLE =
  'heavy bold sans-serif capitals, white fill with a thick black outline and a soft shadow, about 20% of the image height, in the top-left or left third'

/** Generators that write short text well. */
const TEXT_GOOD = ['openai-image', 'gemini-image', 'codex-image']

const wordCount = (s: string) => s.trim().split(/\s+/).filter(Boolean).length

/** The newest art direction of the video (text options, style, video type). */
export function useLatestIdea(videoId?: string) {
  const q = useQuery({
    queryKey: ['suggestions', { videoId, task: 'thumbnail' }],
    queryFn: () => api.suggestions({ videoId, task: 'thumbnail', limit: 20 }),
    enabled: !!videoId,
  })
  return useMemo(() => newestFirst(q.data).find((s) => s.content.thumbnail?.textOverlay || (s.content.thumbnail?.textOptions ?? []).length)?.content.thumbnail, [q.data])
}

export function ideaTexts(t?: { textOverlay?: string; textOptions?: { text: string; why?: string }[] } | null) {
  const out: { text: string; why?: string }[] = []
  for (const o of [...(t?.textOptions ?? []), ...(t?.textOverlay ? [{ text: t.textOverlay }] : [])]) {
    if (o.text.trim() && !out.some((x) => x.text.toLowerCase() === o.text.toLowerCase())) out.push(o)
  }
  return out
}

export function GeneratorCard({
  detail,
  prompt,
  setPrompt,
  text,
  setText,
  textStyle,
  setTextStyle,
}: {
  detail?: VideoDetail
  prompt: string
  setPrompt: (v: string) => void
  text: string
  setText: (v: string) => void
  textStyle: string
  setTextStyle: (v: string) => void
}) {
  const qc = useQueryClient()
  const providers = useImageProviders()
  const [providerId, setProviderId] = useLocalState<string>('lab:provider', 'openai-image')
  const [models, setModels] = useLocalState<Record<string, string>>('lab:models', {})
  const [count, setCount] = useLocalState<number>('lab:count', 3)
  const [negative, setNegative] = useLocalState<string>('lab:negative', '')
  const [withRef, setWithRef] = useLocalState<boolean>('lab:use-ref', false)
  const [workflowId, setWorkflowId] = useLocalState<string>('lab:workflow', 'auto')
  const [seed, setSeed] = useState('')
  const [jobId, setJobId] = useState<string | null>(null)
  const [textOn, setTextOn] = useLocalState<boolean>('lab:text-on', true)
  const video = detail?.video
  const idea = useLatestIdea(video?.id)
  const textIdeas = ideaTexts(idea)
  const sendText = textOn && text.trim() ? text.trim() : ''

  const provider = providers.list.find((p) => p.id === providerId)
  // Fall back to a ready provider when the stored one is unknown or not ready.
  useEffect(() => {
    if (!providers.list.length) return
    const ready = providers.list.find(isReady)
    if (!provider) setProviderId((ready ?? providers.list[0]).id)
    else if (ready && !isReady(provider)) setProviderId(ready.id)
  }, [providers.list, provider, setProviderId])

  const workflows = useQuery({
    queryKey: ['comfy-workflows'],
    queryFn: api.comfyWorkflows,
    enabled: providerId === 'comfyui',
    staleTime: 60_000,
  })
  const imageWorkflows = (workflows.data ?? []).filter((w) => w.kind === 'image')

  const opts = modelOptions(provider)
  const model = models[providerId] && opts.some((o) => o.value === models[providerId]) ? models[providerId] : provider?.defaultModel || opts[0]?.value || ''

  const jobs = useJobs()
  const running = jobs.filter((j) => j.type === 'thumbgen' && j.videoId === video?.id && isActive(j))

  const ready = !!provider && isReady(provider)
  const blocker = !video
    ? 'Choose a video first'
    : !provider
      ? 'Choose an image generator'
      : !ready
        ? provider.statusText || 'This generator is not ready'
        : !prompt.trim()
          ? 'Write a prompt, or draft one with AI'
          : ''

  const gen = useMutation({
    mutationFn: () =>
      api.generateImages({
        videoId: video?.id,
        creatorId: video?.creatorId,
        provider: providerId,
        model: model || undefined,
        prompt: prompt.trim(),
        negativePrompt: negative.trim() || undefined,
        text: sendText || undefined,
        textStyle: sendText ? textStyle.trim() || undefined : undefined,
        count,
        workflowId: providerId === 'comfyui' && workflowId !== 'auto' ? workflowId : undefined,
        seed: seed.trim() ? Number(seed) : undefined,
        useThumbnail: withRef && !!video,
      }),
    onSuccess: (job) => {
      setJobId(job.id)
      trackJob(job, {
        success: `${count} thumbnail${count === 1 ? '' : 's'} ready`,
        onDone: () => {
          qc.invalidateQueries({ queryKey: ['suggestions'] })
          setJobId(null)
        },
      })
      toast.message('Generating thumbnails', { description: `${provider?.name ?? providerId} · ${count} image${count === 1 ? '' : 's'}. They appear in the results below.` })
    },
    onError: (e: Error) => toast.error('Could not start the generation', { description: e.message }),
  })

  const addBooster = (b: string) => {
    const cur = prompt.trim()
    if (cur.toLowerCase().includes(b.toLowerCase())) return
    setPrompt(cur ? `${cur.replace(/[.,\s]+$/, '')}, ${b}` : b)
  }

  return (
    <Card>
      <CardHeader
        title="Generate candidates"
        subtitle="Every image is scored by the same rubric as the current thumbnail"
        icon={<WandSparkles className="size-4" />}
        actions={
          <Link to="/ai">
            <Button size="sm" variant="ghost">
              Manage generators
            </Button>
          </Link>
        }
      />
      <CardBody className="space-y-5">
        <div role="radiogroup" aria-label="Image generator" className="grid gap-2 sm:grid-cols-2 xl:grid-cols-4">
          {providers.isLoading &&
            Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-[92px]" />)}
          {providers.list.map((p) => {
            const ok = isReady(p)
            const sel = p.id === providerId
            const tile = (
              <button
                type="button"
                role="radio"
                aria-checked={sel}
                aria-disabled={!ok}
                onClick={() => ok && setProviderId(p.id)}
                className={cn(
                  'flex h-full w-full flex-col gap-2 rounded-xl border p-3 text-left transition-colors outline-none focus-visible:ring-2 focus-visible:ring-accent/40',
                  sel && ok ? 'border-accent bg-accent-soft' : 'border-line bg-surface-2',
                  ok ? 'hover:border-line-strong' : 'cursor-not-allowed opacity-60',
                )}
              >
                <span className="flex items-center gap-2">
                  <span className={cn('flex size-7 items-center justify-center rounded-lg', sel && ok ? 'bg-accent text-accent-fg' : 'bg-surface-3 text-fg-2')}>
                    {PROVIDER_ICON[p.id] ?? <ProviderIcon provider={p} />}
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-[13px] font-semibold text-fg">{p.name}</span>
                    <span className="block truncate text-[11.5px] text-fg-3">{p.vendor}</span>
                  </span>
                </span>
                <span className="flex items-center justify-between gap-2">
                  <ProviderStatusBadge status={p.status} />
                  {p.kind === 'local' && <span className="text-[11px] text-fg-3">local</span>}
                </span>
              </button>
            )
            return ok ? (
              <div key={p.id}>{tile}</div>
            ) : (
              <Tooltip
                key={p.id}
                content={
                  <span>
                    {p.statusText || 'Not ready'}
                    <br />
                    <span className="text-fg-3">Connect it in AI Hub.</span>
                  </span>
                }
              >
                <div>{tile}</div>
              </Tooltip>
            )
          })}
          {!providers.isLoading && providers.list.length === 0 && (
            <div className="col-span-full rounded-xl border border-dashed border-line-strong p-4 text-[13px] text-fg-3">
              No image generator found.{' '}
              <Link to="/ai" className="font-medium text-accent hover:underline">
                Open AI Hub
              </Link>{' '}
              to add an OpenAI or Gemini key, or start ComfyUI / Asset Studio.
            </div>
          )}
        </div>
        {provider?.statusText && ready && <p className="-mt-2 text-[12px] text-fg-3">{provider.statusText}</p>}

        <div className="grid gap-4 sm:grid-cols-2">
          <Field
            label={modelLabel(providerId)}
            hint={providerId === 'asset-studio' ? 'Image engine inside the Asset Studio' : providerId === 'codex-image' ? 'Codex picks the image model of your ChatGPT plan' : undefined}
          >
            <Select
              ariaLabel={modelLabel(providerId)}
              value={model}
              onChange={(m) => setModels({ ...models, [providerId]: m })}
              options={opts}
              placeholder={opts.length ? 'Choose…' : 'Default'}
              disabled={!opts.length}
            />
          </Field>
          {providerId === 'comfyui' ? (
            <Field label="Workflow" hint="Import your own in the ComfyUI section below">
              <Select
                ariaLabel="ComfyUI workflow"
                value={workflowId}
                onChange={setWorkflowId}
                options={[
                  { value: 'auto', label: 'Automatic', hint: 'txt2img, or img2img with a reference' },
                  ...imageWorkflows.map((w) => ({ value: w.id, label: w.name, hint: w.builtin ? 'Builtin' : w.description || undefined })),
                ]}
              />
            </Field>
          ) : (
            <FieldBox label="Candidates" hint="YouTube Test & Compare takes up to 3">
              <Segmented<string>
                value={String(count)}
                onChange={(v) => setCount(Number(v))}
                options={[1, 2, 3, 4, 5, 6].map((n) => ({ value: String(n), label: String(n) }))}
              />
            </FieldBox>
          )}
        </div>
        {providerId === 'comfyui' && (
          <FieldBox label="Candidates" hint="Each one runs the workflow with the next seed">
            <Segmented<string>
              value={String(count)}
              onChange={(v) => setCount(Number(v))}
              options={[1, 2, 3, 4, 5, 6].map((n) => ({ value: String(n), label: String(n) }))}
            />
          </FieldBox>
        )}

        <FieldBox
          label="Prompt"
          right={
            <span className="flex items-center gap-2">
              <span className="text-[11.5px] tabular text-fg-3">{prompt.length} chars</span>
              {prompt && (
                <button type="button" className="text-[11.5px] text-fg-3 hover:text-fg" onClick={() => setPrompt('')}>
                  Clear
                </button>
              )}
            </span>
          }
          hint="Describe the picture only. Put the words in “Text in the image” below: ViewForge adds them with an exact instruction."
        >
          <Textarea
            rows={6}
            value={prompt}
            onChange={(e) => setPrompt(e.target.value)}
            placeholder="Describe the thumbnail: subject, emotion, the key moment, setting, colors, composition… or draft it with AI on the right."
            className="min-h-32"
            aria-label="Image prompt"
          />
        </FieldBox>
        <div className="-mt-2 flex flex-wrap gap-1.5">
          {PROMPT_BOOSTERS.map((b) => (
            <button
              key={b}
              type="button"
              onClick={() => addBooster(b)}
              className="rounded-full border border-line bg-surface-2 px-2.5 py-1 text-[11.5px] text-fg-3 transition-colors hover:border-line-strong hover:text-fg"
            >
              + {b}
            </button>
          ))}
        </div>

        <div className="space-y-3 rounded-xl border border-line bg-surface-2 p-3.5">
          <Switch
            checked={textOn}
            onChange={setTextOn}
            label={
              <span className="inline-flex items-center gap-1.5">
                <Type className="size-3.5" />
                Text in the image
              </span>
            }
            hint="The generator writes the text into the thumbnail: big, bold and in the style below. GPT Image, Codex and Nano Banana write short text well."
          />
          {textOn && (
            <>
              <Field
                label="Text"
                right={
                  text.trim() ? (
                    <Badge tone={wordCount(text) <= 4 ? 'good' : 'warning'}>
                      {wordCount(text)} word{wordCount(text) === 1 ? '' : 's'}
                      {wordCount(text) > 4 ? ' · use 4 or fewer' : ''}
                    </Badge>
                  ) : undefined
                }
              >
                <Input
                  value={text}
                  onChange={(e) => setText(e.target.value)}
                  placeholder="1-4 words that make people click, e.g. ΤΟ ΤΕΛΙΚΟ ΓΚΟΛ"
                  maxLength={60}
                  className="font-semibold"
                  aria-label="Text in the image"
                />
              </Field>
              {textIdeas.length > 0 ? (
                <div className="space-y-1.5">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="text-[11.5px] text-fg-3">AI suggestions{idea?.videoType && idea.videoType !== 'other' ? ` · ${idea.videoType}` : ''}:</span>
                    {textIdeas.map((o) => (
                      <Tooltip key={o.text} content={o.why || undefined}>
                        <button
                          type="button"
                          onClick={() => {
                            setText(o.text)
                            if (!textStyle.trim() && idea?.textStyle) setTextStyle(idea.textStyle)
                          }}
                          className={cn(
                            'rounded-full border px-2.5 py-1 text-[12px] font-semibold uppercase transition-colors',
                            o.text === text.trim() ? 'border-accent bg-accent-soft text-fg' : 'border-line bg-surface text-fg-2 hover:border-line-strong hover:text-fg',
                          )}
                        >
                          {o.text}
                        </button>
                      </Tooltip>
                    ))}
                  </div>
                </div>
              ) : (
                <p className="text-[11.5px] text-fg-3">
                  No suggestions yet. Click “Draft the prompt with AI” in AI art direction: it suggests 4 texts from the title, the description and the
                  current thumbnail, and a style for this type of video.
                </p>
              )}
              <Field
                label="Text style"
                hint={idea?.textStyle && idea.textStyle !== textStyle ? undefined : 'Empty = big white capitals with a thick black outline'}
                right={
                  idea?.textStyle && idea.textStyle !== textStyle ? (
                    <button type="button" className="text-[11.5px] font-medium text-accent hover:underline" onClick={() => setTextStyle(idea.textStyle ?? '')}>
                      Use the AI style
                    </button>
                  ) : undefined
                }
              >
                <Input value={textStyle} onChange={(e) => setTextStyle(e.target.value)} placeholder={DEFAULT_TEXT_STYLE} aria-label="Text style" />
              </Field>
              {provider && !TEXT_GOOD.includes(provider.id) && sendText && (
                <p className="rounded-lg border border-line bg-surface px-3 py-2 text-[12px] text-fg-2">
                  Local diffusion models often misspell text, mostly Greek. For text in the image, select GPT Image, Codex or Nano Banana.
                </p>
              )}
            </>
          )}
        </div>

        <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_200px]">
          <Field
            label="Negative prompt"
            hint={providerId === 'comfyui' || providerId === 'asset-studio' ? 'Sent as the negative conditioning' : 'Added to the prompt as “Avoid: …”'}
          >
            <Input value={negative} onChange={(e) => setNegative(e.target.value)} placeholder="blurry, watermark, extra fingers, garbled text" />
          </Field>
          <Field label="Seed" hint="Empty = random">
            <Input
              type="number"
              inputMode="numeric"
              value={seed}
              onChange={(e) => setSeed(e.target.value.replace(/[^0-9]/g, ''))}
              placeholder="Random"
              right={
                <span className="flex items-center">
                  {seed && (
                    <IconButton label="Clear seed" size="sm" onClick={() => setSeed('')}>
                      <X className="size-3.5" />
                    </IconButton>
                  )}
                  <IconButton label="Roll a seed" size="sm" onClick={() => setSeed(String(Math.floor(Math.random() * 2_000_000_000)))}>
                    <Dices className="size-3.5" />
                  </IconButton>
                </span>
              }
            />
          </Field>
        </div>

        <Switch
          checked={withRef && !!video}
          onChange={setWithRef}
          disabled={!video}
          label="Use the current thumbnail as reference"
          hint="Keeps the subject and layout recognizable; the model edits instead of starting from scratch."
          className="rounded-xl border border-line bg-surface-2 px-3.5 py-3"
        />

        <div className="space-y-3 border-t border-line pt-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="text-[12px] text-fg-3">
              {provider ? (
                <>
                  {provider.name}
                  {model ? ` · ${model}` : ''} · {count} candidate{count === 1 ? '' : 's'}
                  {withRef && video ? ' · with reference' : ''}
                  {sendText ? ` · text “${sendText}”` : ''}
                </>
              ) : (
                'No generator selected'
              )}
            </div>
            <Tooltip content={blocker || undefined}>
              <span>
                <Button
                  variant="brand"
                  size="lg"
                  loading={gen.isPending}
                  disabled={!!blocker}
                  onClick={() => gen.mutate()}
                  icon={<WandSparkles className="size-4" />}
                >
                  Generate {count} thumbnail{count === 1 ? '' : 's'}
                </Button>
              </span>
            </Tooltip>
          </div>
          <JobProgressLine jobId={jobId ?? running[0]?.id} fallback="Generating…" />
          {running.length > 1 && <p className="text-[11.5px] text-fg-3">{running.length} generations running for this video.</p>}
        </div>
      </CardBody>
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* AI art direction                                                    */
/* ------------------------------------------------------------------ */

function useTextTargetDefault(): AITarget[] {
  const { data } = useProviders()
  return useMemo(() => {
    const ready = (data ?? []).filter((p) => isTextProvider(p) && p.status === 'ready' && p.enabled)
    const vision = ready.find((p) => (p.capabilities ?? []).includes('vision')) ?? ready[0]
    return vision ? [{ provider: vision.id, model: vision.defaultModel }] : []
  }, [data])
}

export function ArtDirectionCard({
  detail,
  onUsePrompt,
  onUseText,
}: {
  detail?: VideoDetail
  onUsePrompt: (prompt: string, text?: string, style?: string) => void
  onUseText: (text: string, style?: string) => void
}) {
  const qc = useQueryClient()
  const video = detail?.video
  const defaults = useTextTargetDefault()
  const [targets, setTargets] = useState<AITarget[]>([])
  const [jobId, setJobId] = useState<string | null>(null)
  const [idx, setIdx] = useState(0)
  useEffect(() => {
    if (!targets.length && defaults.length) setTargets(defaults)
  }, [defaults, targets.length])
  useEffect(() => setIdx(0), [video?.id])

  const key = ['suggestions', { videoId: video?.id, task: 'thumbnail' }] as const
  const reviews = useQuery({
    queryKey: key,
    queryFn: () => api.suggestions({ videoId: video?.id, task: 'thumbnail', limit: 20 }),
    enabled: !!video,
  })
  const list = useMemo(() => newestFirst(reviews.data).filter((s) => s.content.thumbnail), [reviews.data])
  const cur: Suggestion | undefined = list[Math.min(idx, Math.max(0, list.length - 1))]

  const draft = useMutation({
    mutationFn: () => api.generate({ task: 'thumbnail', videoId: video?.id, targets }),
    onSuccess: (job) => {
      setJobId(job.id)
      trackJob(job, {
        success: 'Art direction ready',
        onDone: async (j) => {
          setJobId(null)
          if (j.status !== 'done' || !video) return
          try {
            const fresh = await qc.fetchQuery({
              queryKey: key,
              queryFn: () => api.suggestions({ videoId: video.id, task: 'thumbnail', limit: 20 }),
              staleTime: 0,
            })
            const newest = newestFirst(fresh).find((s) => s.content.thumbnail?.prompt)
            setIdx(0)
            const t = newest?.content.thumbnail
            if (t?.prompt) {
              onUsePrompt(t.prompt, t.textOverlay ?? '', t.textStyle ?? '')
              toast.success(t.textOverlay ? 'Prompt and text filled in' : 'Prompt filled in', { description: 'Review them, then generate.' })
            }
          } catch {
            /* the list refreshes by itself */
          }
        },
      })
    },
    onError: (e: Error) => toast.error('Could not ask the AI', { description: e.message }),
  })

  const currentScore = video?.scores?.thumbnail.available ? video.scores.thumbnail.score : 0

  return (
    <Card>
      <CardHeader
        title="AI art direction"
        subtitle="A vision model critiques the thumbnail and writes the prompt"
        icon={<Lightbulb className="size-4" />}
      />
      <CardBody className="space-y-4">
        <AITargetPicker value={targets} onChange={setTargets} multiple={false} needVision columns={1} />
        <Tooltip content={!video ? 'Choose a video first' : !targets.length ? 'Choose a model' : undefined}>
          <span className="block">
            <Button
              variant="subtle"
              className="w-full"
              loading={draft.isPending}
              disabled={!video || !targets.length || !!jobId}
              onClick={() => draft.mutate()}
              icon={<Sparkles className="size-4" />}
            >
              {jobId ? 'Drafting…' : 'Draft the prompt with AI'}
            </Button>
          </span>
        </Tooltip>
        <JobProgressLine jobId={jobId} fallback="Reviewing the thumbnail…" />

        {reviews.isLoading && video && <Skeleton className="h-40" />}
        {cur?.content.thumbnail && (
          <ReviewView
            sg={cur}
            currentScore={currentScore}
            onUsePrompt={onUsePrompt}
            onUseText={onUseText}
            pager={
              list.length > 1 && (
                <span className="flex items-center gap-0.5">
                  <IconButton label="Newer review" size="sm" disabled={idx === 0} onClick={() => setIdx((i) => Math.max(0, i - 1))}>
                    <ChevronLeft className="size-4" />
                  </IconButton>
                  <span className="text-[11.5px] tabular text-fg-3">
                    {idx + 1}/{list.length}
                  </span>
                  <IconButton label="Older review" size="sm" disabled={idx >= list.length - 1} onClick={() => setIdx((i) => Math.min(list.length - 1, i + 1))}>
                    <ChevronRight className="size-4" />
                  </IconButton>
                </span>
              )
            }
          />
        )}
        {!reviews.isLoading && video && !list.length && !jobId && (
          <p className="rounded-xl border border-dashed border-line-strong p-3 text-[12.5px] text-fg-3">
            No review yet. The AI looks at the current thumbnail, finds the type of video, lists what works and what does not, proposes a concept,
            4 short texts for the image with a style, and writes an image prompt for you.
          </p>
        )}
      </CardBody>
    </Card>
  )
}

function ReviewView({
  sg,
  currentScore,
  onUsePrompt,
  onUseText,
  pager,
}: {
  sg: Suggestion
  currentScore: number
  onUsePrompt: (p: string, text?: string, style?: string) => void
  onUseText: (text: string, style?: string) => void
  pager?: ReactNode
}) {
  const t = sg.content.thumbnail!
  const words = (t.textOverlay ?? '').trim().split(/\s+/).filter(Boolean)
  const more = ideaTexts(t).filter((o) => o.text !== t.textOverlay)
  return (
    <div className="space-y-4 rounded-xl border border-line bg-surface-2 p-3.5 animate-fade-in">
      <div className="flex items-center justify-between gap-2">
        <span className="flex min-w-0 items-center gap-2">
          <ProviderIcon provider={sg.provider} />
          <span className="min-w-0">
            <span className="block truncate text-[12.5px] font-medium text-fg">{sg.model || sg.provider}</span>
            <span className="block text-[11px] text-fg-3">{ago(sg.createdAt)}</span>
          </span>
        </span>
        {pager}
      </div>

      {(t.aiScore ?? 0) > 0 && (
        <div className="flex items-center justify-between gap-3 rounded-lg border border-line bg-surface px-3 py-2">
          <span className="text-[12px] text-fg-3">AI's score of the current thumbnail</span>
          <span className="flex items-center gap-2">
            <ScorePill value={t.aiScore} />
            {currentScore > 0 && (
              <Tooltip content={`Rubric: ${currentScore.toFixed(1)}`}>
                <span>
                  <Delta value={(t.aiScore ?? 0) - currentScore} />
                </span>
              </Tooltip>
            )}
          </span>
        </div>
      )}

      {t.critique && (
        <div>
          <SectionLabel>Critique</SectionLabel>
          <Markdown text={t.critique} className="text-[13px] text-fg-2" />
        </div>
      )}

      {((t.strengths ?? []).length > 0 || (t.problems ?? []).length > 0) && (
        <ul className="space-y-1.5">
          {(t.strengths ?? []).map((s, i) => (
            <li key={`s${i}`} className="flex gap-2 text-[12.5px] text-fg-2">
              <CircleCheck className="mt-0.5 size-3.5 shrink-0" style={{ color: 'var(--good)' }} aria-label="Strength" />
              {s}
            </li>
          ))}
          {(t.problems ?? []).map((s, i) => (
            <li key={`p${i}`} className="flex gap-2 text-[12.5px] text-fg-2">
              <CircleX className="mt-0.5 size-3.5 shrink-0" style={{ color: 'var(--critical)' }} aria-label="Problem" />
              {s}
            </li>
          ))}
        </ul>
      )}

      {t.concept && (
        <div>
          <SectionLabel>New concept</SectionLabel>
          <p className="text-[13px] leading-relaxed text-fg">{t.concept}</p>
        </div>
      )}

      {words.length > 0 && (
        <div>
          <SectionLabel
            right={
              <Badge tone={words.length <= 4 ? 'good' : 'warning'}>
                {words.length} word{words.length === 1 ? '' : 's'}
                {words.length > 4 ? ' · trim to 4' : ''}
              </Badge>
            }
          >
            Text overlay
          </SectionLabel>
          <div className="flex items-center justify-between gap-3 rounded-lg bg-surface-3 px-3 py-2.5">
            <span className="text-[19px] leading-tight font-extrabold tracking-tight text-fg uppercase">{t.textOverlay}</span>
            <span className="flex shrink-0 items-center gap-1">
              <Button size="xs" variant="secondary" onClick={() => onUseText(t.textOverlay ?? '', t.textStyle)}>
                Use
              </Button>
              <CopyButton text={t.textOverlay ?? ''} size="xs" variant="ghost" label="Copy" />
            </span>
          </div>
          {more.length > 0 && (
            <ul className="mt-2 space-y-1.5">
              {more.map((o) => (
                <li key={o.text} className="flex items-center justify-between gap-3 rounded-lg border border-line px-3 py-2">
                  <span className="min-w-0">
                    <span className="block text-[13.5px] font-bold text-fg uppercase">{o.text}</span>
                    {o.why && <span className="block text-[11.5px] text-fg-3">{o.why}</span>}
                  </span>
                  <Button size="xs" variant="ghost" onClick={() => onUseText(o.text, t.textStyle)}>
                    Use
                  </Button>
                </li>
              ))}
            </ul>
          )}
          {t.textStyle && <p className="mt-2 text-[12px] text-fg-3">Style: {t.textStyle}</p>}
        </div>
      )}

      {(t.composition || t.colors || t.emotion) && (
        <div className="grid gap-2.5">
          {t.composition && <Detail icon={<Boxes className="size-3.5" />} label="Composition" text={t.composition} />}
          {t.colors && <Detail icon={<Palette className="size-3.5" />} label="Colors" text={t.colors} />}
          {t.emotion && <Detail icon={<Sparkles className="size-3.5" />} label="Emotion" text={t.emotion} />}
        </div>
      )}

      {t.prompt && (
        <div>
          <SectionLabel>Image prompt</SectionLabel>
          <p className="max-h-40 overflow-y-auto rounded-lg border border-line bg-surface p-2.5 font-mono text-[11.5px] leading-relaxed text-fg-2">{t.prompt}</p>
          <div className="mt-2 flex gap-2">
            <Button size="sm" variant="primary" icon={<WandSparkles className="size-3.5" />} onClick={() => onUsePrompt(t.prompt ?? '', t.textOverlay ?? '', t.textStyle ?? '')}>
              {t.textOverlay ? 'Use this prompt and text' : 'Use this prompt'}
            </Button>
            <CopyButton text={t.prompt} size="sm" />
          </div>
        </div>
      )}
    </div>
  )
}

function SectionLabel({ children, right }: { children: ReactNode; right?: ReactNode }) {
  return (
    <div className="mb-1.5 flex items-center justify-between gap-2">
      <span className="text-[11px] font-semibold tracking-[0.06em] text-fg-3 uppercase">{children}</span>
      {right}
    </div>
  )
}

function Detail({ icon, label, text }: { icon: ReactNode; label: string; text: string }) {
  return (
    <div className="flex gap-2.5">
      <span className="mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-md bg-surface-3 text-fg-3">{icon}</span>
      <div className="min-w-0">
        <div className="text-[11.5px] font-medium text-fg-3">{label}</div>
        <div className="text-[12.5px] text-fg-2">{text}</div>
      </div>
    </div>
  )
}
