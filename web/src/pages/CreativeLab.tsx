// Thumbnail lab: pick a video, let an AI art-direct, generate candidates with
// GPT Image / Nano Banana / ComfyUI / Asset Studio, score, compare, A/B test
// and apply the winner. ComfyUI workflows live in a collapsible section.
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { FlaskConical, GitCompareArrows, Lightbulb, MousePointerClick, Settings2, WandSparkles } from 'lucide-react'
import { api } from '@/lib/api'
import { useLocalState } from '@/lib/hooks'
import { Badge, Button, Card, ErrorState, PageHeader, Skeleton, Tooltip } from '@/components/ui'
import { VideoPicker } from '@/components/creative/VideoPicker'
import { CurrentThumbnailCard } from '@/components/creative/CurrentThumbnail'
import { ArtDirectionCard, GeneratorCard, useImageProviders } from '@/components/creative/Generator'
import { ResultsGallery } from '@/components/creative/Gallery'
import { UploadCandidateCard } from '@/components/creative/Upload'
import { ComfyPanel } from '@/components/creative/Comfy'
import { candidatesOf, isReady, newestFirst, type Candidate } from '@/components/creative/shared'

export default function CreativeLab() {
  const [params, setParams] = useSearchParams()
  const videoId = params.get('videoId') || undefined
  const [creatorId, setCreatorId] = useLocalState<number>('lab:creator', 0)
  const [prompt, setPrompt] = useLocalState<string>('lab:prompt', '')
  const [imgText, setImgText] = useLocalState<string>('lab:text', '')
  const [imgStyle, setImgStyle] = useLocalState<string>('lab:text-style', '')
  // Uploaded designs, per video, kept for the whole session on this page.
  const [uploadsBy, setUploadsBy] = useState<Record<string, Candidate[]>>({})
  const uploads = useMemo(() => (videoId ? (uploadsBy[videoId] ?? []) : []), [uploadsBy, videoId])
  const setUploads = useCallback(
    (fn: (u: Candidate[]) => Candidate[]) => {
      if (videoId) setUploadsBy((m) => ({ ...m, [videoId]: fn(m[videoId] ?? []) }))
    },
    [videoId],
  )
  const generatorRef = useRef<HTMLDivElement>(null)

  const detail = useQuery({
    queryKey: ['video', videoId],
    queryFn: () => api.video(videoId as string),
    enabled: !!videoId,
  })
  const d = detail.data

  // Keep the creator select in sync with a deep-linked video.
  useEffect(() => {
    if (d?.video.creatorId && d.video.creatorId !== creatorId) setCreatorId(d.video.creatorId)
  }, [d?.video.creatorId])

  const images = useQuery({
    queryKey: ['suggestions', { videoId, task: 'thumbnail_image' }],
    queryFn: () => api.suggestions({ videoId, task: 'thumbnail_image', limit: 200 }),
    enabled: !!videoId,
  })
  const generated = useMemo(
    () => newestFirst(images.data).flatMap((sg) => candidatesOf(sg, videoId ?? '', new Map())),
    [images.data, videoId],
  )

  const selectVideo = useCallback((id: string) => setParams({ videoId: id }), [setParams])
  const selectCreator = useCallback((id: number) => setCreatorId(id), [setCreatorId])
  const applyPrompt = useCallback(
    (p: string, text?: string, style?: string) => {
      setPrompt(p)
      if (text !== undefined) setImgText(text)
      if (style !== undefined) setImgStyle(style)
      requestAnimationFrame(() => generatorRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }))
    },
    [setPrompt, setImgText, setImgStyle],
  )
  const applyText = useCallback(
    (text: string, style?: string) => {
      setImgText(text)
      if (style) setImgStyle(style)
    },
    [setImgText, setImgStyle],
  )
  const baseline = d?.video.scores?.thumbnail.available ? d.video.scores.thumbnail.score : 0

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Creative"
        title="Thumbnail lab"
        subtitle="Generate thumbnail candidates, score them with the same rubric as the live one, compare them in the feed, then publish the winner or A/B test it on YouTube."
        actions={<GeneratorsSummary />}
      />

      <VideoPicker
        detail={d}
        detailLoading={!!videoId && detail.isLoading}
        creatorId={creatorId || undefined}
        onCreator={selectCreator}
        onSelect={selectVideo}
      />

      {videoId && detail.error && (
        <Card>
          <ErrorState error={detail.error} onRetry={() => detail.refetch()} />
        </Card>
      )}

      {!videoId && <HowItWorks />}

      {videoId && detail.isLoading && (
        <div className="grid grid-cols-12 gap-5">
          <div className="col-span-12 space-y-5 xl:col-span-8">
            <Skeleton className="h-[420px]" />
            <Skeleton className="h-[520px]" />
          </div>
          <div className="col-span-12 space-y-5 xl:col-span-4">
            <Skeleton className="h-[360px]" />
            <Skeleton className="h-[200px]" />
          </div>
        </div>
      )}

      {d && (
        <>
          <div className="grid grid-cols-12 gap-5">
            <div className="col-span-12 space-y-5 xl:col-span-8">
              <CurrentThumbnailCard detail={d} />
              <div ref={generatorRef} className="scroll-mt-6">
                <GeneratorCard
                  detail={d}
                  prompt={prompt}
                  setPrompt={setPrompt}
                  text={imgText}
                  setText={setImgText}
                  textStyle={imgStyle}
                  setTextStyle={setImgStyle}
                />
              </div>
            </div>
            <div className="col-span-12 space-y-5 xl:col-span-4">
              <ArtDirectionCard detail={d} onUsePrompt={applyPrompt} onUseText={applyText} />
              <UploadCandidateCard baseline={baseline} recent={uploads} onAdd={(c) => setUploads((u) => [c, ...u.filter((x) => x.key !== c.key)])} />
            </div>
          </div>
          <ResultsGallery
            detail={d}
            uploads={uploads}
            onRemoveUpload={(k) => setUploads((u) => u.filter((c) => c.key !== k))}
            onReusePrompt={applyPrompt}
          />
        </>
      )}

      <ComfyPanel videoId={videoId} labPrompt={prompt} results={[...uploads, ...generated]} />
    </div>
  )
}

function GeneratorsSummary() {
  const { list, isLoading } = useImageProviders()
  if (isLoading) return <Skeleton className="h-8 w-56" />
  const ready = list.filter(isReady)
  return (
    <div className="flex items-center gap-2">
      <Tooltip
        content={
          list.length ? (
            <span className="block space-y-0.5">
              {list.map((p) => (
                <span key={p.id} className="block">
                  {p.name}: <span className="text-fg-3">{p.status === 'ready' ? 'ready' : p.statusText || p.status}</span>
                </span>
              ))}
            </span>
          ) : (
            'No image generator configured'
          )
        }
      >
        <span>
          <Badge tone={ready.length ? 'good' : 'warning'} dot={ready.length ? 'var(--good)' : 'var(--warning)'} className="h-8 px-2.5 text-[12.5px]">
            {ready.length} of {list.length} generators ready
          </Badge>
        </span>
      </Tooltip>
      <Link to="/ai">
        <Button variant="secondary" size="sm" icon={<Settings2 className="size-3.5" />}>
          Set up
        </Button>
      </Link>
    </div>
  )
}

function HowItWorks() {
  const steps: { icon: ReactNode; title: string; text: string }[] = [
    { icon: <MousePointerClick />, title: 'Pick a video', text: 'Choose a creator and a video above. Sort by “Weakest thumbnail” to find the biggest wins.' },
    { icon: <Lightbulb />, title: 'Let AI art-direct', text: 'A vision model critiques the live thumbnail and writes a concept, a short Greek overlay and the image prompt.' },
    { icon: <WandSparkles />, title: 'Generate and score', text: 'GPT Image, Nano Banana, Codex (your ChatGPT plan), ComfyUI or the Asset Studio render candidates; each one is scored by the rubric.' },
    { icon: <GitCompareArrows />, title: 'Compare and ship', text: 'See them in the phone feed side by side, build an A/B pack for Test & Compare, or publish the winner.' },
  ]
  return (
    <Card className="relative overflow-hidden p-6">
      <div className="pointer-events-none absolute -top-28 -right-20 size-72 rounded-full opacity-20 blur-3xl brand-bg" />
      <div className="relative flex items-center gap-2 text-[12px] font-semibold tracking-[0.06em] text-fg-3 uppercase">
        <FlaskConical className="size-4" /> How the lab works
      </div>
      <div className="relative mt-4 grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        {steps.map((s, i) => (
          <div key={s.title} className="rounded-xl border border-line bg-surface-2 p-4">
            <div className="flex items-center gap-2 text-[12px] font-semibold text-fg-3">
              <span className="flex size-7 items-center justify-center rounded-lg bg-surface-3 text-fg-2 [&>svg]:size-4">{s.icon}</span>
              Step {i + 1}
            </div>
            <div className="mt-3 text-[14.5px] font-semibold text-fg">{s.title}</div>
            <p className="mt-1 text-[13px] text-fg-3">{s.text}</p>
          </div>
        ))}
      </div>
    </Card>
  )
}
