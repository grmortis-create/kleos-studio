// "Generate images" dialog: image provider, model, count and prompt. The
// job's images land in the Thumbnail tab gallery.
import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ImagePlus } from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { useLocalState } from '@/lib/hooks'
import { trackJob } from '@/lib/live'
import { Button, Dialog, Field, Segmented, Select, Switch, Textarea } from '@/components/ui'
import { ProviderIcon, useProviders } from '@/components/domain'
import { useOptimizer } from './context'

export function ImageGenDialog({ open, onOpenChange, prompt: initialPrompt }: { open: boolean; onOpenChange: (v: boolean) => void; prompt: string }) {
  const { video, setTab } = useOptimizer()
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
  const [prompt, setPrompt] = useState(initialPrompt)
  const [useThumbnail, setUseThumbnail] = useState(false)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (open) setPrompt(initialPrompt)
  }, [open, initialPrompt])
  useEffect(() => {
    setModel(provider?.defaultModel ?? '')
  }, [provider?.id, provider?.defaultModel])

  const models = provider ? Array.from(new Set([provider.defaultModel, ...(provider.models ?? [])].filter(Boolean))) : []

  const submit = async () => {
    if (!provider || !prompt.trim()) return
    setBusy(true)
    try {
      const job = await api.generateImages({
        videoId: video.id,
        provider: provider.id,
        model: model || undefined,
        prompt: prompt.trim(),
        count: Number(count),
        useThumbnail,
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
      title="Generate thumbnail images"
      description="Each image is measured and scored with the thumbnail rubric."
      footer={
        <>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="brand" loading={busy} disabled={!provider || !prompt.trim()} onClick={submit} icon={<ImagePlus className="size-4" />}>
            Generate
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
          to connect GPT Image, Nano Banana, ComfyUI or Asset Studio.
        </div>
      ) : (
        <div className="space-y-4">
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
          <Field label="Prompt" hint="English prompts work best with most generators. Keep the text overlay short (2-4 words).">
            <Textarea value={prompt} onChange={(e) => setPrompt(e.target.value)} rows={6} className="text-[13px]" />
          </Field>
          <Switch
            checked={useThumbnail}
            onChange={setUseThumbnail}
            label="Use the current thumbnail as reference"
            hint="Image-to-image when the generator supports it (keeps the face / setting)."
          />
        </div>
      )}
    </Dialog>
  )
}
