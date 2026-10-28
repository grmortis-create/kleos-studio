// Local services: ComfyUI, the built-in clip engine, the external clip system
// (YouTube Automation Studio) and Asset Studio - URL + live status for each.
import type { ReactNode } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Clapperboard, ExternalLink, Layers, RefreshCw, Workflow } from 'lucide-react'
import { api } from '@/lib/api'
import { cn } from '@/lib/format'
import { Badge, Button, Card, Field, Input, Segmented, Skeleton } from '@/components/ui'
import { useProviders } from '@/components/domain'
import { ComfyLive } from '@/components/aihub/ProviderCard'
import { RichText, statusMeta } from '@/components/aihub/shared'
import { LiveDot, SaveBar, SettingsSection, useIsAdmin, useSettingsForm } from './shared'
import { ClipEnginePanel } from '@/components/creative/ClipEngine'
import type { Settings } from '@/lib/types'

const KEYS = ['comfyUrl', 'clipsUrl', 'clipsMode', 'assetStudioUrl'] as const
const urlOk = (v: string) => /^https?:\/\/[^\s/]+/i.test(v.trim())

function ServiceCard({
  icon,
  title,
  description,
  url,
  onUrl,
  placeholder,
  saved,
  onCheck,
  checking,
  status,
  disabled,
}: {
  icon: ReactNode
  title: string
  description: string
  url: string
  onUrl: (v: string) => void
  placeholder: string
  saved: string
  onCheck: () => void
  checking?: boolean
  status: ReactNode
  disabled?: boolean
}) {
  const bad = !!url && !urlOk(url)
  return (
    <Card className="p-5">
      <div className="flex items-start gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-surface-3 text-fg-2 [&>svg]:size-5">{icon}</span>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="text-[15px] font-semibold text-fg">{title}</h3>
            <div className="flex items-center gap-1.5">
              <Button size="xs" variant="ghost" icon={<RefreshCw className={cn('size-3.5', checking && 'animate-spin')} />} onClick={onCheck}>
                Check now
              </Button>
              {urlOk(saved) && (
                <a href={saved} target="_blank" rel="noreferrer">
                  <Button size="xs" variant="ghost" icon={<ExternalLink className="size-3.5" />}>
                    Open
                  </Button>
                </a>
              )}
            </div>
          </div>
          <p className="mt-0.5 text-[13px] text-fg-3">{description}</p>
        </div>
      </div>
      <div className="mt-4 space-y-3">
        <Field label="URL" error={bad ? 'Use a full URL such as http://127.0.0.1:8188' : undefined}>
          <Input value={url} onChange={(e) => onUrl(e.target.value)} placeholder={placeholder} spellCheck={false} className="font-mono text-[13px]" disabled={disabled} />
        </Field>
        {url.trim().replace(/\/$/, '') !== saved && !bad && <p className="text-[12px] text-fg-3">Save to check the new address.</p>}
        {status}
      </div>
    </Card>
  )
}

function ClipsLive() {
  const q = useQuery({ queryKey: ['clips-status'], queryFn: api.clipsStatus, refetchInterval: 20_000, retry: false })
  if (q.isLoading)
    return (
      <div className="rounded-lg border border-line bg-surface-2 px-3 py-2.5">
        <LiveDot state="checking" label="Checking the clip system…" />
      </div>
    )
  const s = q.data
  if (!s)
    return (
      <div className="rounded-lg border border-line bg-surface-2 px-3 py-2.5">
        <LiveDot state="offline" label="Status unavailable" />
      </div>
    )
  return (
    <div className="space-y-2 rounded-lg border border-line bg-surface-2 px-3 py-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <LiveDot
          state={!s.online ? 'offline' : s.engineAvailable ? 'online' : 'warning'}
          label={!s.online ? `Offline at ${s.url}` : s.engineAvailable ? `Online${s.app ? ` · ${s.app}` : ''}` : `Online - clip engine not available`}
        />
        {s.online && (
          <span className="text-[12px] text-fg-3">
            {(s.layouts ?? []).length} layouts · {(s.captionPresets ?? []).length} caption presets
          </span>
        )}
      </div>
      {(s.reason || s.error) && <div className="text-[12px] break-words text-fg-3">{s.reason || s.error}</div>}
    </div>
  )
}

function AssetLive() {
  const providers = useProviders()
  const p = (providers.data ?? []).find((x) => x.id === 'asset-studio')
  if (providers.isLoading)
    return (
      <div className="rounded-lg border border-line bg-surface-2 px-3 py-2.5">
        <LiveDot state="checking" label="Checking Asset Studio…" />
      </div>
    )
  if (!p)
    return (
      <div className="rounded-lg border border-line bg-surface-2 px-3 py-2.5">
        <LiveDot state="offline" label="Status unavailable" />
      </div>
    )
  const m = statusMeta(p.status)
  return (
    <div className="space-y-2 rounded-lg border border-line bg-surface-2 px-3 py-2.5">
      <LiveDot
        state={p.status === 'ready' ? 'online' : p.status === 'offline' ? 'offline' : p.status === 'disabled' ? 'checking' : 'warning'}
        label={m.label === 'Ready' ? 'Online' : m.label}
      />
      {p.statusText && <RichText text={p.statusText} className="block text-[12px] break-words text-fg-3" />}
      {(p.models ?? []).length > 0 && (
        <div className="flex flex-wrap gap-1.5">
          {(p.models ?? []).map((x) => (
            <Badge key={x} tone={x === p.defaultModel ? 'accent' : 'neutral'}>
              {x}
            </Badge>
          ))}
        </div>
      )}
    </div>
  )
}

export function ServicesTab() {
  const f = useSettingsForm(KEYS)
  const admin = useIsAdmin()
  const qc = useQueryClient()
  if (!f.draft || !f.settings) return <Skeleton className="h-[620px]" />
  const d = f.draft
  const s = f.settings
  const invalid = [d.comfyUrl, d.clipsUrl, d.assetStudioUrl].some((u) => !!u && !urlOk(u))

  const recheck = (key: string) => {
    if (key === 'providers') qc.invalidateQueries({ queryKey: ['providers'] })
    else qc.invalidateQueries({ queryKey: [key] })
  }

  return (
    <div className="space-y-8">
      <SettingsSection
        title="Local services"
        description={
          <>
            <p>Programs on this PC (or your network) that the studio drives. Each one is optional - the rest of the studio works without them.</p>
            <p>Status refreshes automatically every few seconds.</p>
          </>
        }
      >
        <div className="space-y-4">
          <ServiceCard
            icon={<Workflow />}
            title="ComfyUI"
            description="Local image and video workflows (txt2img, img2img, image-to-video) for thumbnails."
            url={d.comfyUrl}
            onUrl={(v) => f.set({ comfyUrl: v })}
            placeholder="http://127.0.0.1:8188"
            saved={s.comfyUrl}
            onCheck={() => recheck('comfy-status')}
            status={<ComfyLive />}
            disabled={!admin}
          />
          <ClipEnginePanel />
          <Card className="flex flex-wrap items-center justify-between gap-3 p-4">
            <div className="min-w-0">
              <div className="text-[13.5px] font-semibold text-fg">Which clip engine makes the Shorts</div>
              <div className="text-[12.5px] text-fg-3">
                Auto uses the built-in engine when it is installed, else the external clip system. Clips you made before stay with the engine that made them.
              </div>
            </div>
            <Segmented
              value={d.clipsMode || 'auto'}
              onChange={(v) => f.set({ clipsMode: v as Settings['clipsMode'] })}
              options={[
                { value: 'auto', label: 'Auto' },
                { value: 'builtin', label: 'Built-in' },
                { value: 'external', label: 'External' },
              ]}
            />
          </Card>
          <ServiceCard
            icon={<Clapperboard />}
            title="External clip system (optional)"
            description="YouTube Automation Studio - your separate program that cuts long videos into captioned Shorts."
            url={d.clipsUrl}
            onUrl={(v) => f.set({ clipsUrl: v })}
            placeholder="http://127.0.0.1:8099"
            saved={s.clipsUrl}
            onCheck={() => recheck('clips-status')}
            status={<ClipsLive />}
            disabled={!admin}
          />
          <ServiceCard
            icon={<Layers />}
            title="Asset Studio"
            description="Local image pipeline whose providers (diffusers, ComfyUI, GPT Image, Nano Banana …) the Thumbnail lab can use."
            url={d.assetStudioUrl}
            onUrl={(v) => f.set({ assetStudioUrl: v })}
            placeholder="http://127.0.0.1:8777"
            saved={s.assetStudioUrl}
            onCheck={() => recheck('providers')}
            status={<AssetLive />}
            disabled={!admin}
          />
        </div>
      </SettingsSection>

      <SaveBar
        dirty={f.dirty}
        saving={f.saving}
        onReset={f.reset}
        onSave={async () => {
          if (invalid) {
            toast.error('Fix the highlighted URL first')
            return
          }
          const res = await f.save({}, 'Service addresses saved')
          if (res) {
            qc.invalidateQueries({ queryKey: ['comfy-status'] })
            qc.invalidateQueries({ queryKey: ['clips-status'] })
            qc.invalidateQueries({ queryKey: ['providers'] })
          }
        }}
      />
    </div>
  )
}
