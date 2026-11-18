// "Create Shorts" form: long-form source (creator video or any URL) + clip
// engine options -> POST /api/clips/jobs.
import { useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Check, Link2, MonitorPlay, Scissors, Search, Sparkles } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn, compact, duration } from '@/lib/format'
import { trackJob } from '@/lib/live'
import { useLocalState } from '@/lib/hooks'
import type { AITarget } from '@/lib/types'
import { Badge, Button, Card, CardBody, CardHeader, Field, Input, Segmented, Select, Skeleton, Slider, Switch, TagInput, Textarea, Tooltip } from '@/components/ui'
import { AITargetPicker, isTextProvider, useProviders } from '@/components/domain'
import { defaultOf, layoutsOf, presetsOf, type ClipOption, type ClipsStatusEx } from './ClipsStatus'
import { FieldBox } from './shared'

type Source = 'video' | 'url'
const PACING: Record<string, { label: string; hint: string }> = {
  tight: { label: 'Tight', hint: 'Cuts dead air and filler words' },
  natural: { label: 'Natural', hint: 'Keeps the original timing' },
}

export function CreateShortsCard({ status, onCreated }: { status?: ClipsStatusEx; onCreated: (clipJobId: string) => void }) {
  const qc = useQueryClient()
  const [source, setSource] = useLocalState<Source>('clips:source', 'video')
  const [creatorId, setCreatorId] = useLocalState<number>('clips:creator', 0)
  const [videoId, setVideoId] = useState('')
  const [url, setUrl] = useState('')
  const [q, setQ] = useState('')
  const [count, setCount] = useLocalState<number>('clips:count', 5)
  const [aspect, setAspect] = useLocalState<string>('clips:aspect', '9:16')
  const [layout, setLayout] = useState('')
  const [preset, setPreset] = useState('')
  const [pacing, setPacing] = useState('')
  const [titleCard, setTitleCard] = useState<boolean | null>(null)
  const [instructions, setInstructions] = useState('')
  const [keyterms, setKeyterms] = useState<string[]>([])
  const [fast, setFast] = useLocalState<boolean>('clips:fast', false)
  const [autoMeta, setAutoMeta] = useLocalState<boolean>('clips:auto-meta', true)
  const [targets, setTargets] = useState<AITarget[]>([])

  // "Make Shorts" on a video page opens this form with that video.
  const [params] = useSearchParams()
  useEffect(() => {
    const v = params.get('video')
    if (!v) return
    const c = Number(params.get('creator'))
    setSource('video')
    if (c) setCreatorId(c)
    setVideoId(v)
    // Only the link that opened the page counts.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const presets = presetsOf(status)
  const layouts = layoutsOf(status)
  const online = !!status?.online
  const engineOk = online && status?.engineAvailable !== false

  // Engine defaults, applied until the user picks something.
  const effLayout = layout || defaultOf(status, 'layout', layouts[0]?.id ?? 'auto')
  const effPreset = preset || defaultOf(status, 'caption_preset', presets[0]?.id ?? 'pop')
  const effPacing = pacing || defaultOf(status, 'pacing', 'tight')
  const effTitleCard = titleCard ?? defaultOf<boolean>(status, 'title_card', true)
  const pacingOptions = Array.from(new Set(['tight', 'natural', effPacing]))

  // Default AI target for the per-clip metadata.
  const providers = useProviders()
  useEffect(() => {
    if (targets.length) return
    const p = (providers.data ?? []).find((x) => isTextProvider(x) && x.status === 'ready' && x.enabled)
    if (p) setTargets([{ provider: p.id, model: p.defaultModel }])
  }, [providers.data, targets.length])

  const creators = useQuery({ queryKey: ['creators', { tracked: true }], queryFn: () => api.creators({ tracked: true }), staleTime: 60_000 })
  const creatorList = creators.data ?? []
  useEffect(() => {
    if (!creatorId && creatorList.length) setCreatorId(creatorList[0].id)
  }, [creatorId, creatorList, setCreatorId])

  const videos = useQuery({
    queryKey: ['creator-videos', creatorId, { shorts: 0, limit: 80 }],
    queryFn: () => api.creatorVideos(creatorId, { shorts: 0, limit: 80 }),
    enabled: source === 'video' && !!creatorId,
    staleTime: 30_000,
  })
  const longForm = useMemo(() => {
    const needle = q.trim().toLowerCase()
    return (videos.data ?? []).filter((v) => !v.isShort && (!needle || v.title.toLowerCase().includes(needle)))
  }, [videos.data, q])
  const chosen = (videos.data ?? []).find((v) => v.id === videoId)

  const urlOk = /^https?:\/\/\S+\.\S+/i.test(url.trim())
  const blocker = !online
    ? 'Start the clip system first'
    : !engineOk
      ? status?.reason || 'The clip engine is unavailable'
      : source === 'video' && !videoId
        ? 'Choose a video'
        : source === 'url' && !urlOk
          ? 'Paste a video URL (http or https)'
          : autoMeta && !targets.length
            ? 'Choose an AI for the metadata, or turn it off'
            : ''

  const start = useMutation({
    mutationFn: () =>
      api.startClips({
        videoId: source === 'video' ? videoId : undefined,
        creatorId: source === 'video' ? chosen?.creatorId || creatorId || undefined : undefined,
        url: source === 'url' ? url.trim() : undefined,
        count,
        aspect,
        layout: effLayout,
        captionPreset: effPreset,
        pacing: effPacing,
        titleCard: effTitleCard,
        instructions: instructions.trim() || undefined,
        keyterms: keyterms.length ? keyterms : undefined,
        fast,
        autoMetadata: autoMeta,
        target: autoMeta ? targets[0] : undefined,
      }),
    onSuccess: (r) => {
      trackJob(r.job, { success: 'Shorts ready', onDone: () => qc.invalidateQueries({ queryKey: ['clip-jobs'] }) })
      qc.invalidateQueries({ queryKey: ['clip-jobs'] })
      toast.success('Sent to the clip system', { description: 'Progress shows in the jobs list below.' })
      onCreated(r.clipJob.id)
    },
    onError: (e: Error) => toast.error('Could not start the clip job', { description: e.message }),
  })

  return (
    <Card>
      <CardHeader title="Create Shorts" subtitle="The clip system finds the best moments, reframes them and burns in captions" icon={<Scissors className="size-4" />} />
      <CardBody className="space-y-5">
        {/* Source */}
        <FieldBox
          label="Source"
          right={
            <Segmented<Source>
              size="sm"
              value={source}
              onChange={setSource}
              options={[
                { value: 'video', label: 'Creator video', icon: <MonitorPlay className="size-3.5" /> },
                { value: 'url', label: 'Any URL', icon: <Link2 className="size-3.5" /> },
              ]}
            />
          }
        >
          {source === 'url' ? (
            <Input
              icon={<Link2 />}
              inputSize="lg"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder="https://www.youtube.com/watch?v=…  (or any video link the clip system can download)"
              aria-label="Video URL"
            />
          ) : (
            <div className="space-y-2">
              <div className="flex flex-wrap gap-2">
                <div className="w-full sm:w-64">
                  {creators.isLoading ? (
                    <Skeleton className="h-9" />
                  ) : (
                    <Select
                      ariaLabel="Creator"
                      value={creatorId ? String(creatorId) : undefined}
                      onChange={(v) => {
                        setCreatorId(Number(v))
                        setVideoId('')
                      }}
                      placeholder="Choose a creator"
                      options={creatorList.map((c) => ({ value: String(c.id), label: c.title, hint: `${compact(c.subscribers)} subs` }))}
                    />
                  )}
                </div>
                <Input className="min-w-40 flex-1" icon={<Search />} value={q} onChange={(e) => setQ(e.target.value)} placeholder="Filter long-form videos" aria-label="Filter videos" />
              </div>
              <div role="radiogroup" aria-label="Video" className="max-h-[264px] space-y-1 overflow-y-auto rounded-xl border border-line bg-surface-2 p-1.5">
                {videos.isLoading &&
                  Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-[52px]" />)}
                {!videos.isLoading && !creatorList.length && !creators.isLoading && (
                  <p className="p-4 text-center text-[12.5px] text-fg-3">No creators yet - paste a URL instead, or add a creator first.</p>
                )}
                {!videos.isLoading && !!creatorId && longForm.length === 0 && (
                  <p className="p-4 text-center text-[12.5px] text-fg-3">{q ? 'No video matches.' : 'No long-form videos for this creator yet.'}</p>
                )}
                {longForm.map((v) => {
                  const sel = v.id === videoId
                  return (
                    <button
                      key={v.id}
                      type="button"
                      role="radio"
                      aria-checked={sel}
                      onClick={() => setVideoId(v.id)}
                      className={cn(
                        'flex w-full items-center gap-3 rounded-lg p-1.5 pr-3 text-left transition-colors outline-none focus-visible:ring-2 focus-visible:ring-accent/40',
                        sel ? 'bg-accent-soft' : 'hover:bg-surface-3',
                      )}
                    >
                      <span className="relative aspect-video w-[72px] shrink-0 overflow-hidden rounded-md bg-surface-3">
                        <img src={v.thumbnailUrl || `https://i.ytimg.com/vi/${v.id}/mqdefault.jpg`} alt="" loading="lazy" referrerPolicy="no-referrer" className="size-full object-cover" />
                      </span>
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-[13px] font-medium text-fg">{v.title}</span>
                        <span className="block text-[11.5px] text-fg-3">
                          {duration(v.durationSec)} · {compact(v.views)} views · {ago(v.publishedAt)}
                        </span>
                      </span>
                      <span className={cn('flex size-5 shrink-0 items-center justify-center rounded-full border', sel ? 'border-accent bg-accent text-white' : 'border-line-strong')}>
                        {sel && <Check className="size-3" strokeWidth={3} />}
                      </span>
                    </button>
                  )
                })}
              </div>
            </div>
          )}
        </FieldBox>

        {/* Count + aspect */}
        <div className="grid gap-5 sm:grid-cols-2">
          <FieldBox label="Number of Shorts" right={<span className="text-[13px] font-semibold tabular text-fg">{count}</span>}>
            <Slider value={count} onChange={setCount} min={1} max={10} ariaLabel="Number of Shorts" className="mt-2" />
            <div className="mt-1 flex justify-between text-[11px] text-fg-3">
              <span>1</span>
              <span>10</span>
            </div>
          </FieldBox>
          <FieldBox label="Aspect ratio" hint={aspect === '9:16' ? 'Vertical - Shorts, Reels, TikTok' : aspect === '1:1' ? 'Square - feeds' : 'Landscape - teasers'}>
            <Segmented<string>
              value={aspect}
              onChange={setAspect}
              options={[
                { value: '9:16', label: '9:16' },
                { value: '1:1', label: '1:1' },
                { value: '16:9', label: '16:9' },
              ]}
            />
          </FieldBox>
        </div>

        {/* Layout + pacing */}
        <div className="grid gap-5 sm:grid-cols-2">
          <Field label="Layout" hint={layouts.find((l) => l.id === effLayout)?.description}>
            <Select
              ariaLabel="Layout"
              value={effLayout}
              onChange={setLayout}
              disabled={!layouts.length}
              placeholder={online ? 'Engine default' : 'Available when online'}
              options={layouts.map((l) => ({ value: l.id, label: l.name, hint: l.description }))}
            />
          </Field>
          <FieldBox label="Pacing" hint={PACING[effPacing]?.hint}>
            <Segmented<string>
              value={effPacing}
              onChange={setPacing}
              options={pacingOptions.map((p) => ({ value: p, label: PACING[p]?.label ?? p }))}
            />
          </FieldBox>
        </div>

        {/* Caption style */}
        <FieldBox label="Caption style" hint={presets.length ? undefined : 'Caption styles load from the clip system when it is online.'}>
          {presets.length > 0 && (
            <div role="radiogroup" aria-label="Caption style" className="grid max-h-[300px] grid-cols-2 gap-2 overflow-y-auto pr-1 md:grid-cols-3">
              {presets.map((p) => (
                <PresetCard key={p.id} preset={p} selected={p.id === effPreset} onSelect={() => setPreset(p.id)} />
              ))}
            </div>
          )}
        </FieldBox>

        {/* Guidance */}
        <Field label="What moments to clip" hint="Optional. Plain words, Greek or English - e.g. “the funniest reactions” or “every tip about investing”.">
          <Textarea rows={3} value={instructions} onChange={(e) => setInstructions(e.target.value)} placeholder="Leave empty to let the engine pick the most viral moments" className="min-h-20" />
        </Field>
        <FieldBox label="Names in the video" hint="Shops, brands and people that the video names, for example Kuki. The captions and titles spell them like this. English words such as cookie dough are corrected without help. Press Enter after each.">
          <TagInput value={keyterms} onChange={setKeyterms} placeholder="e.g. Kuki, PAOK, the creator's name…" />
        </FieldBox>

        {/* Switches */}
        <div className="grid gap-2.5 sm:grid-cols-2">
          <Switch
            checked={effTitleCard}
            onChange={setTitleCard}
            label="Title card"
            hint="A hook title over the first seconds"
            className="rounded-xl border border-line bg-surface-2 px-3.5 py-3"
          />
          <Switch checked={fast} onChange={setFast} label="Fast mode" hint="Quicker, slightly less precise analysis" className="rounded-xl border border-line bg-surface-2 px-3.5 py-3" />
        </div>
        <div className="space-y-3 rounded-xl border border-line bg-surface-2 p-3.5">
          <Switch
            checked={autoMeta}
            onChange={setAutoMeta}
            label={
              <span className="inline-flex items-center gap-1.5">
                <Sparkles className="size-3.5 text-accent" /> AI writes title, description and tags for each clip
              </span>
            }
            hint="Runs the Shorts metadata task after the clips are cut"
          />
          {autoMeta && <AITargetPicker value={targets} onChange={setTargets} multiple={false} />}
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-line pt-4">
          <div className="text-[12px] text-fg-3">
            {count} × {aspect} · {layouts.find((l) => l.id === effLayout)?.name ?? effLayout} · {presets.find((p) => p.id === effPreset)?.name ?? effPreset} captions
            {fast && ' · fast'}
          </div>
          <Tooltip content={blocker || undefined}>
            <span>
              <Button variant="brand" size="lg" disabled={!!blocker} loading={start.isPending} icon={<Scissors className="size-4" />} onClick={() => start.mutate()}>
                Create {count} Short{count === 1 ? '' : 's'}
              </Button>
            </span>
          </Tooltip>
        </div>
      </CardBody>
    </Card>
  )
}

function PresetCard({ preset, selected, onSelect }: { preset: ClipOption; selected: boolean; onSelect: () => void }) {
  const primary = preset.colors?.primary || 'var(--fg)'
  const highlight = preset.colors?.highlight || 'var(--accent)'
  const paper = /paper/i.test(preset.id)
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      onClick={onSelect}
      className={cn(
        'group rounded-xl border p-2 text-left transition-colors outline-none focus-visible:ring-2 focus-visible:ring-accent/40',
        selected ? 'border-accent bg-accent-soft' : 'border-line bg-surface hover:border-line-strong',
      )}
    >
      <span
        className="flex h-12 items-center justify-center rounded-lg bg-gradient-to-br from-neutral-700 to-neutral-950 px-2 text-center text-[13px] leading-tight font-extrabold tracking-tight uppercase"
        aria-hidden
      >
        {paper ? (
          <span className="rounded-md bg-white px-1.5 py-0.5 normal-case" style={{ color: primary }}>
            this is <span style={{ color: highlight }}>how</span> it reads
          </span>
        ) : (
          <span style={{ color: primary, textShadow: '0 2px 0 rgba(0,0,0,.6)' }}>
            this is <span style={{ color: highlight }}>how</span> it reads
          </span>
        )}
      </span>
      <span className="mt-1.5 flex items-center justify-between gap-1">
        <span className="truncate text-[12.5px] font-semibold text-fg">{preset.name}</span>
        {selected && <Badge tone="accent">Selected</Badge>}
      </span>
      {preset.description && <span className="mt-0.5 line-clamp-2 block text-[11.5px] text-fg-3">{preset.description}</span>}
    </button>
  )
}
