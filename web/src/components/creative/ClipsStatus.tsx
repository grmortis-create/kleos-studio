// Status of the external clip system ("YouTube Automation Studio").
import { useQuery } from '@tanstack/react-query'
import { Captions, Clapperboard, LayoutTemplate, RefreshCw, Server } from 'lucide-react'
import { api } from '@/lib/api'
import { cn } from '@/lib/format'
import type { ClipsStatus } from '@/lib/types'
import { Badge, Button, Card, CardBody, CardHeader, CodeBlock, IconButton, Skeleton } from '@/components/ui'
import { KeyValue, OnlineDot } from './shared'
import { ClipEnginePanel } from './ClipEngine'

/** Caption preset or layout offered by the clip engine (internal/creative.ClipOption). */
export interface ClipOption {
  id: string
  name: string
  description?: string
  colors?: Record<string, string> | null
}

/** ClipsStatus plus the extra fields internal/creative returns when available. */
export type ClipsStatusEx = ClipsStatus & {
  mode?: string
  presetDetails?: ClipOption[] | null
  layoutDetails?: ClipOption[] | null
  defaults?: Record<string, unknown> | null
}

export function useClipsStatus() {
  return useQuery({
    queryKey: ['clips-status'],
    queryFn: () => api.clipsStatus() as Promise<ClipsStatusEx>,
    retry: false,
    staleTime: 5_000,
    refetchInterval: (q) => (q.state.data?.online ? 60_000 : 10_000),
  })
}

export function presetsOf(st?: ClipsStatusEx): ClipOption[] {
  const d = (st?.presetDetails ?? []).filter((o) => o && o.id)
  if (d.length) return d
  return (st?.captionPresets ?? []).map((id) => ({ id, name: titleCase(id) }))
}

export function layoutsOf(st?: ClipsStatusEx): ClipOption[] {
  const d = (st?.layoutDetails ?? []).filter((o) => o && o.id)
  if (d.length) return d
  return (st?.layouts ?? []).map((id) => ({ id, name: titleCase(id) }))
}

export function defaultOf<T>(st: ClipsStatusEx | undefined, key: string, fallback: T): T {
  const v = st?.defaults?.[key]
  return v === undefined || v === null || v === '' ? fallback : (v as T)
}

const titleCase = (s: string) => s.replace(/[_-]+/g, ' ').replace(/^./, (c) => c.toUpperCase())

export function ClipsStatusCard({ q }: { q: ReturnType<typeof useClipsStatus> }) {
  const st = q.data
  if (q.isLoading) {
    return (
      <Card className="h-full">
        <CardHeader title="Clip system" icon={<Server className="size-4" />} />
        <CardBody className="space-y-3">
          <Skeleton className="h-6 w-40" />
          <Skeleton className="h-20" />
          <Skeleton className="h-28" />
        </CardBody>
      </Card>
    )
  }
  if (!st?.online) return <ClipsOffline st={st} error={q.error} fetching={q.isFetching} onRetry={() => q.refetch()} />

  const presets = presetsOf(st)
  const layouts = layoutsOf(st)
  const dPreset = defaultOf<string>(st, 'caption_preset', '')
  const dLayout = defaultOf<string>(st, 'layout', '')
  const dPacing = defaultOf<string>(st, 'pacing', '')
  const dTitle = defaultOf<boolean | null>(st, 'title_card', null)
  return (
    <Card className="h-full">
      <CardHeader
        title="Clip system"
        subtitle={st.app || 'External clip engine'}
        icon={<Server className="size-4" />}
        actions={
          <IconButton label="Check again" size="sm" onClick={() => q.refetch()}>
            <RefreshCw className={cn('size-3.5', q.isFetching && 'animate-spin')} />
          </IconButton>
        }
      />
      <CardBody className="space-y-4">
        <div className="flex flex-wrap items-center gap-2">
          <OnlineDot online />
          {st.engineAvailable ? (
            <Badge tone="good">Engine ready{st.mode ? ` · ${st.mode}` : ''}</Badge>
          ) : (
            <Badge tone="critical">Engine unavailable</Badge>
          )}
        </div>
        {!st.engineAvailable && (
          <p className="rounded-lg bg-[color-mix(in_oklab,var(--critical),transparent_88%)] px-3 py-2 text-[12.5px] text-critical-text">
            {st.reason || 'The clip engine reports it cannot run. Check the clip system window for details.'}
          </p>
        )}
        <KeyValue label="Address">
          <a href={st.url} target="_blank" rel="noreferrer" className="font-mono text-[12px] hover:text-accent hover:underline">
            {st.url}
          </a>
        </KeyValue>
        <div className="grid grid-cols-2 gap-3">
          <div className="rounded-xl border border-line bg-surface-2 p-3">
            <div className="flex items-center gap-1.5 text-[11.5px] text-fg-3">
              <Captions className="size-3.5" /> Caption styles
            </div>
            <div className="mt-1 text-[20px] font-semibold tabular text-fg">{presets.length}</div>
          </div>
          <div className="rounded-xl border border-line bg-surface-2 p-3">
            <div className="flex items-center gap-1.5 text-[11.5px] text-fg-3">
              <LayoutTemplate className="size-3.5" /> Layouts
            </div>
            <div className="mt-1 text-[20px] font-semibold tabular text-fg">{layouts.length}</div>
          </div>
        </div>
        {(dPreset || dLayout || dPacing || dTitle !== null) && (
          <div>
            <div className="mb-1.5 text-[11.5px] font-medium text-fg-3">Engine defaults</div>
            <div className="flex flex-wrap gap-1.5">
              {dPreset && <Badge>Captions: {presets.find((p) => p.id === dPreset)?.name ?? dPreset}</Badge>}
              {dLayout && <Badge>Layout: {layouts.find((l) => l.id === dLayout)?.name ?? dLayout}</Badge>}
              {dPacing && <Badge>Pacing: {dPacing}</Badge>}
              {dTitle !== null && <Badge>Title card: {dTitle ? 'on' : 'off'}</Badge>}
            </div>
          </div>
        )}
        {layouts.some((l) => l.description) && (
          <ul className="space-y-1.5">
            {layouts.map((l) => (
              <li key={l.id} className="text-[12.5px]">
                <span className="font-medium text-fg">{l.name}</span>
                {l.description && <span className="text-fg-3"> - {l.description}</span>}
              </li>
            ))}
          </ul>
        )}
        {st.error && <p className="font-mono text-[11px] text-fg-3">{st.error}</p>}
      </CardBody>
    </Card>
  )
}

export function ClipsOffline({ st, error, fetching, onRetry }: { st?: ClipsStatusEx; error?: unknown; fetching: boolean; onRetry: () => void }) {
  // The built-in engine is installed (or chosen): it only needs to start.
  if (st?.engine === 'builtin') return <ClipEnginePanel compact />
  return (
    <div className="space-y-4">
      <ClipEnginePanel compact />
      <ExternalOffline st={st} error={error} fetching={fetching} onRetry={onRetry} />
    </div>
  )
}

function ExternalOffline({ st, error, fetching, onRetry }: { st?: ClipsStatusEx; error?: unknown; fetching: boolean; onRetry: () => void }) {
  const url = st?.url || 'http://127.0.0.1:8099'
  return (
    <Card className="relative h-full overflow-hidden">
      <div className="pointer-events-none absolute -top-24 -right-24 size-64 rounded-full opacity-20 blur-3xl brand-bg" />
      <CardBody className="relative space-y-4 pt-5">
        <div className="flex size-11 items-center justify-center rounded-2xl border border-line bg-surface-2 text-fg-2">
          <Clapperboard className="size-5" />
        </div>
        <div>
          <OnlineDot online={false} label="External clip system offline" />
          <h3 className="mt-2 text-[16px] font-semibold text-fg">Or use your own YouTube Automation Studio</h3>
          <p className="mt-1 text-[13px] text-fg-2">
            Shorts are cut by your own <span className="font-medium text-fg">YouTube Automation Studio</span>: it transcribes the video, finds the strongest moments,
            reframes them to vertical and burns in captions. ViewForge sends it the video and brings the clips back here.
          </p>
        </div>
        <div className="space-y-2">
          <div className="text-[12px] font-medium text-fg-3">Start it in a terminal</div>
          <CodeBlock code={'cd "E:\\claude\\youtube automation"\npython -m app.main'} />
          <p className="text-[12px] text-fg-3">
            It listens on <span className="font-mono text-fg-2">{url}</span> (default port 8099). Using another address? Change it in{' '}
            <span className="font-medium text-fg-2">Settings → Local services</span>.
          </p>
        </div>
        {(!!st?.error || !!error) && (
          <p className="line-clamp-3 font-mono text-[11px] text-fg-3">{st?.error || (error instanceof Error ? error.message : String(error))}</p>
        )}
        <Button variant="secondary" loading={fetching} icon={<RefreshCw className="size-4" />} onClick={onRetry}>
          Check again
        </Button>
        <p className="text-[11.5px] text-fg-3">This page checks again every 10 seconds.</p>
      </CardBody>
    </Card>
  )
}
