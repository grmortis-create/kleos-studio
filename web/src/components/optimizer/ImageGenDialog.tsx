// "Generate images" dialog: image provider, model, count, prompt and the text
// that the image must show. With a reference image (your upload, or a
// generated candidate) it improves that image instead of starting from
// scratch, and a vision model can review it first and write the edit. The
// job's images land in the Thumbnail tab gallery.
import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ImagePlus, Sparkles, Type } from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { cn } from '@/lib/format'
import { useLocalState } from '@/lib/hooks'
import { trackJob } from '@/lib/live'
import type { ThumbnailIdea } from '@/lib/types'
import { Badge, Button, Dialog, Field, Input, Segmented, Select, Switch, Textarea, Tooltip } from '@/components/ui'
import { ProviderIcon, useProviders } from '@/components/domain'
import { ideaTexts, useLatestIdea } from '@/components/creative/Generator'
import { newestFirst } from '@/components/creative/shared'
import { useOptimizer } from './context'

/** Default prompt of keep mode: the same picture, light color fixes. */
export const KEEP_PROMPT =
  'Keep the picture exactly as it is. Only make the colors a little richer and the contrast a little stronger where it helps, so it stands out at phone size.'

/** Default prompt of redesign mode. */
export const IMPROVE_PROMPT =
  'Improve this YouTube thumbnail and keep what works: the same main subject (the same person and face, if there is one) and the overall layout. ' +
  'Make it more click-worthy: one clear focal point, a bigger and more readable expression, a cleaner background, stronger contrast, ' +
  'richer colors, sharper details and better lighting. Remove clutter and any small unreadable text.'

/** Generators that write short text well. */
const TEXT_GOOD = ['openai-image', 'gemini-image', 'codex-image']

const wordCount = (s: string) => s.trim().split(/\s+/).filter(Boolean).length

/** Labels that say what the video is, read from its title and description. */
function typeLabels(title: string, description: string): string[] {
  const t = `${title}\n${description.slice(0, 600)}`
  const out: string[] = []
  const add = (re: RegExp, label: string) => re.test(t) && !out.includes(label) && out.push(label)
  add(/highlight|χάιλαϊτ/i, 'HIGHLIGHTS')
  add(/best moments|καλύτερες στιγμές/i, 'BEST MOMENTS')
  const top = t.match(/\btop\s*(\d{1,3})\b/i)
  if (top) out.push(`TOP ${top[1]}`)
  add(/\breview\b|κριτική/i, 'REVIEW')
  add(/tutorial|how to|οδηγός|πώς να/i, 'HOW TO')
  add(/reaction|αντίδραση/i, 'REACTION')
  add(/challenge|πρόκληση/i, 'CHALLENGE')
  add(/funny|fails|αστεί/i, 'FUNNY MOMENTS')
  add(/\bfinal\b|τελικός/i, 'FINAL')
  return out.slice(0, 3)
}

async function toDataUrl(src: string): Promise<string> {
  if (src.startsWith('data:')) return src
  const blob = await (await fetch(src)).blob()
  return new Promise((resolve, reject) => {
    const r = new FileReader()
    r.onload = () => resolve(String(r.result))
    r.onerror = () => reject(new Error('could not read the image'))
    r.readAsDataURL(blob)
  })
}

export function ImageGenDialog({
  open,
  onOpenChange,
  prompt: initialPrompt,
  reference,
}: {
  open: boolean
  onOpenChange: (v: boolean) => void
  prompt: string
  /** Image to improve (data URL or a /media URL). */
  reference?: { src: string; label?: string }
}) {
  const { video, setTab, uploads, detail } = useOptimizer()
  const qc = useQueryClient()
  const { data, isLoading } = useProviders()
  const imageProviders = useMemo(
    () =>
      (data ?? []).filter(
        (p) => (p.kind === 'image' || p.kind === 'local') && (p.capabilities ?? []).includes('image') && p.status === 'ready' && p.enabled,
      ),
    [data],
  )
  const [providerId, setProviderId] = useLocalState<string>('optimizer:image-provider', '')
  const provider = imageProviders.find((p) => p.id === providerId) ?? imageProviders[0]
  const [model, setModel] = useState('')
  const [count, setCount] = useState<'1' | '2' | '3' | '4'>('2')
  const [mode, setMode] = useState<'keep' | 'redesign'>('keep')
  const [prompt, setPrompt] = useState(initialPrompt)
  const [text, setText] = useState('')
  const [textStyle, setTextStyle] = useState('')
  const [useThumbnail, setUseThumbnail] = useState(false)
  const [busy, setBusy] = useState(false)
  const [asking, setAsking] = useState(false)
  const [review, setReview] = useState<ThumbnailIdea | null>(null)
  // The starting image: the one the dialog opened with, or any other the
  // user picks (uploads of this session, the live thumbnail, generated ones).
  const [refPick, setRefPick] = useState<{ src: string; label?: string } | undefined>(reference)
  const choices = useMemo(() => {
    if (!reference) return []
    const out: { src: string; label: string; kind: string }[] = []
    const add = (src: string | undefined, label: string, kind: string) => {
      if (src && !out.some((x) => x.src === src)) out.push({ src, label, kind })
    }
    add(reference.src, reference.label || 'Selected image', 'selected')
    uploads.forEach((u) => add(u.src, u.label || 'Your upload', 'upload'))
    add(api.thumbnailUrl(video.id, video.thumb?.analyzedAt), 'Live thumbnail', 'live')
    ;(detail.suggestions ?? [])
      .filter((s) => s.task === 'thumbnail_image')
      .flatMap((s) => (s.content.images ?? []).map((img, i) => ({ src: img.url, label: `${s.provider} #${i + 1}` })))
      .slice(0, 8)
      .forEach((g) => add(g.src, g.label, 'generated'))
    return out
  }, [reference, uploads, video.id, video.thumb?.analyzedAt, detail.suggestions])
  const ref = reference ? refPick ?? reference : undefined
  const idea = useLatestIdea(video.id)
  const types = useMemo(() => typeLabels(video.title ?? '', video.description ?? ''), [video.title, video.description])
  const ideas = useMemo(() => {
    const all = [...types.map((text) => ({ text, why: 'What the video is, from its title' })), ...ideaTexts(review ?? idea)]
    return all.filter((o, i) => all.findIndex((x) => x.text.toLowerCase() === o.text.toLowerCase()) === i)
  }, [types, review, idea])

  useEffect(() => {
    if (open) {
      setRefPick(reference)
      setMode('keep')
      setPrompt(reference ? KEEP_PROMPT : initialPrompt)
      setReview(null)
      // A highlights video gets HIGHLIGHTS, and so on: one click less.
      if (reference && types[0]) setText((t) => t || types[0])
    }
  }, [open, initialPrompt]) // eslint-disable-line react-hooks/exhaustive-deps

  const switchMode = (m: 'keep' | 'redesign') => {
    setMode(m)
    // Swap the default prompt; a prompt the user wrote stays.
    if (m === 'redesign' && prompt === KEEP_PROMPT) setPrompt(IMPROVE_PROMPT)
    if (m === 'keep' && prompt === IMPROVE_PROMPT) setPrompt(KEEP_PROMPT)
  }
  useEffect(() => {
    setModel(provider?.defaultModel ?? '')
  }, [provider?.id, provider?.defaultModel])

  const models = provider ? Array.from(new Set([provider.defaultModel, ...(provider.models ?? [])].filter(Boolean))) : []

  // A vision model reviews the reference image and writes the edit.
  const askAI = async () => {
    if (!ref) return
    setAsking(true)
    try {
      const job = await api.generate({ task: 'thumbnail', videoId: video.id, image: await toDataUrl(ref.src), imageMode: mode })
      trackJob(job, {
        success: 'The AI reviewed your image',
        onDone: async (j) => {
          setAsking(false)
          if (j.status !== 'done') return
          const list = await qc.fetchQuery({
            queryKey: ['suggestions', { videoId: video.id, task: 'thumbnail' }],
            queryFn: () => api.suggestions({ videoId: video.id, task: 'thumbnail', limit: 20 }),
            staleTime: 0,
          })
          const t = newestFirst(list).find((s) => s.content.thumbnail?.prompt)?.content.thumbnail
          if (!t?.prompt) return
          setReview(t)
          setPrompt(t.prompt)
          if (t.textOverlay) setText(t.textOverlay)
          if (t.textStyle) setTextStyle(t.textStyle)
        },
      })
    } catch (e) {
      setAsking(false)
      toast.error('Could not ask the AI', { description: (e as Error).message })
    }
  }

  const submit = async () => {
    if (!provider || !prompt.trim()) return
    setBusy(true)
    try {
      const t = text.trim()
      const job = await api.generateImages({
        videoId: video.id,
        provider: provider.id,
        model: model || undefined,
        prompt: prompt.trim(),
        count: Number(count),
        useThumbnail: reference ? false : useThumbnail,
        reference: ref ? await toDataUrl(ref.src) : undefined,
        mode: reference ? mode : undefined,
        text: t || undefined,
        textStyle: t ? textStyle.trim() || undefined : undefined,
      })
      trackJob(job, {
        success: 'Thumbnails generated',
        onDone: () => {
          qc.invalidateQueries({ queryKey: ['video', video.id] })
          qc.invalidateQueries({ queryKey: ['suggestions'] })
        },
      })
      toast.message(`Generating ${count} thumbnail${count === '1' ? '' : 's'} with ${provider.name}`, { description: 'They appear in the Thumbnail tab.' })
      setTab('thumbnail')
      onOpenChange(false)
    } catch (e) {
      toast.error('Could not start the image job', { description: (e as Error).message })
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size={reference ? 'lg' : undefined}
      title={reference ? 'Improve this image with AI' : 'Generate thumbnail images'}
      description={
        reference
          ? mode === 'keep'
            ? 'The generator keeps your picture as it is, corrects colors and contrast only where it helps, and adds the text. Each result is scored with the thumbnail rubric.'
            : 'The generator makes a new design based on your picture. Each result is scored with the thumbnail rubric.'
          : 'Each image is measured and scored with the thumbnail rubric.'
      }
      footer={
        <>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="brand" loading={busy} disabled={!provider || !prompt.trim() || asking} onClick={submit} icon={<ImagePlus className="size-4" />}>
            {reference ? 'Improve' : 'Generate'}
          </Button>
        </>
      }
    >
      {isLoading ? (
        <div className="skeleton h-40" />
      ) : !imageProviders.length ? (
        <div className="rounded-xl border border-dashed border-line-strong p-4 text-[13px] text-fg-3">
          No image generator is ready.{' '}
          <Link to="/ai" className="font-medium text-accent hover:underline">
            Open AI Hub
          </Link>{' '}
          to connect GPT Image, Nano Banana, Codex, ComfyUI or Asset Studio.
        </div>
      ) : (
        <div className="space-y-4">
          {reference && (
            <div className="flex flex-wrap items-center gap-3 rounded-xl border border-line bg-surface-2 p-3">
              <img src={ref?.src} alt="" className="aspect-video w-36 shrink-0 rounded-lg object-cover" />
              <div className="min-w-0 flex-1">
                <div className="text-[12px] text-fg-3">Starting image</div>
                <div className="truncate text-[13px] font-medium text-fg">{ref?.label || 'Your image'}</div>
                {review && (review.aiScore ?? 0) > 0 && (
                  <div className="mt-1 text-[12px] text-fg-2">
                    AI score of this image: <b className="text-fg">{review.aiScore?.toFixed(1)}</b>
                    {review.videoType && review.videoType !== 'other' ? ` · ${review.videoType}` : ''}
                  </div>
                )}
              </div>
              <Tooltip content="A vision model looks at this image and writes what to change, the text and its style">
                <span>
                  <Button size="sm" variant="secondary" loading={asking} icon={<Sparkles className="size-3.5" />} onClick={askAI}>
                    {asking ? 'The AI looks at it…' : 'Ask the AI what to change'}
                  </Button>
                </span>
              </Tooltip>
              {review && (review.problems ?? []).length > 0 && (
                <ul className="w-full space-y-1 border-t border-line pt-2 text-[12px] text-fg-2">
                  {(review.problems ?? []).slice(0, 3).map((p, i) => (
                    <li key={i}>• {p}</li>
                  ))}
                </ul>
              )}
            </div>
          )}

          {choices.length > 1 && (
            <Field label="Starting image" hint="Click the image that the generator must start from.">
              <div className="flex gap-2 overflow-x-auto pb-1">
                {choices.map((c) => (
                  <button
                    key={c.src}
                    type="button"
                    title={c.label}
                    onClick={() => {
                      setRefPick({ src: c.src, label: c.label })
                      setReview(null)
                    }}
                    className={cn(
                      'relative shrink-0 overflow-hidden rounded-lg border-2 transition-colors',
                      ref?.src === c.src ? 'border-accent' : 'border-transparent opacity-70 hover:opacity-100',
                    )}
                  >
                    <img src={c.src} alt="" className="aspect-video w-24 object-cover" />
                    <span className="absolute inset-x-0 bottom-0 truncate bg-black/65 px-1 text-[10px] text-white">
                      {c.kind === 'upload' ? 'Upload' : c.kind === 'live' ? 'Live' : c.kind === 'generated' ? 'AI' : 'Selected'}
                    </span>
                  </button>
                ))}
              </div>
            </Field>
          )}

          {reference && (
            <Field label="Mode">
              <Segmented
                value={mode}
                onChange={switchMode}
                options={[
                  { value: 'keep', label: 'Keep my image (colors + text)' },
                  { value: 'redesign', label: 'Redesign from my image' },
                ]}
              />
            </Field>
          )}

          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Generator">
              <Select
                value={provider?.id}
                onChange={setProviderId}
                options={imageProviders.map((p) => ({
                  value: p.id,
                  label: (
                    <span className="flex items-center gap-2">
                      <ProviderIcon provider={p} className="size-5" />
                      {p.name}
                    </span>
                  ),
                }))}
              />
            </Field>
            <Field label="Model">
              <Select
                value={model}
                onChange={setModel}
                disabled={!models.length}
                placeholder={models.length ? 'Choose…' : 'Default'}
                options={models.map((m) => ({ value: m, label: m }))}
              />
            </Field>
          </div>
          <Field label="Images">
            <Segmented value={count} onChange={setCount} options={(['1', '2', '3', '4'] as const).map((v) => ({ value: v, label: v }))} />
          </Field>
          <Field label={reference ? 'What to change' : 'Prompt'} hint="Describe the picture only. Put the words in “Text in the image” below.">
            <Textarea value={prompt} onChange={(e) => setPrompt(e.target.value)} rows={5} className="text-[13px]" />
          </Field>

          <div className="space-y-3 rounded-xl border border-line bg-surface-2 p-3.5">
            <div className="flex items-center gap-1.5 text-[13px] font-medium text-fg">
              <Type className="size-3.5" />
              Text in the image
              <span className="font-normal text-fg-3">
                · optional, {reference && mode === 'keep' ? 'added on top of your picture' : 'replaces any old text'}
              </span>
            </div>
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
              <Input value={text} onChange={(e) => setText(e.target.value)} placeholder="1-4 words, e.g. ΤΟ ΤΕΛΙΚΟ ΓΚΟΛ" maxLength={60} className="font-semibold" />
            </Field>
            {ideas.length > 0 && (
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="text-[11.5px] text-fg-3">AI suggestions:</span>
                {ideas.map((o) => (
                  <Tooltip key={o.text} content={o.why || undefined}>
                    <button
                      type="button"
                      onClick={() => {
                        setText(o.text)
                        const st = (review ?? idea)?.textStyle
                        if (!textStyle.trim() && st) setTextStyle(st)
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
            )}
            {text.trim() && (
              <Field label="Text style" hint="Empty = big white capitals with a thick black outline">
                <Input value={textStyle} onChange={(e) => setTextStyle(e.target.value)} placeholder="e.g. heavy bold italic, yellow with a thick black stroke, top-left" />
              </Field>
            )}
            {provider && text.trim() && !TEXT_GOOD.includes(provider.id) && (
              <p className="text-[12px] text-fg-3">Local diffusion models often misspell text, mostly Greek. For text, select GPT Image, Codex or Nano Banana.</p>
            )}
          </div>

          {!reference && (
            <Switch
              checked={useThumbnail}
              onChange={setUseThumbnail}
              label="Use the current thumbnail as reference"
              hint="Image-to-image when the generator supports it (keeps the face / setting)."
            />
          )}
        </div>
      )}
    </Dialog>
  )
}
