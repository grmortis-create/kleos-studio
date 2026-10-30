// Building blocks shared by the AI Hub, Arena and Settings screens:
// provider status badges, capability chips, the model picker (live list +
// free typing), secret inputs, inline test results and provider mutations.
import { Fragment, useMemo, useState, type ComponentProps, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Ban,
  Braces,
  CircleCheck,
  CircleX,
  Eye,
  EyeOff,
  Film,
  Image as ImageIcon,
  KeyRound,
  List,
  PackageX,
  PencilLine,
  RefreshCw,
  Type,
  WifiOff,
  type LucideIcon,
} from 'lucide-react'
import { api } from '@/lib/api'
import { cn, ms, truncate } from '@/lib/format'
import type { AIProvider, AIProviderConfig, AITarget, ProviderStatus, TestResult } from '@/lib/types'
import { Badge, IconButton, Input, Select, Spinner, Tooltip } from '@/components/ui'

/* ------------------------------------------------------------------ */
/* Provider groups                                                     */
/* ------------------------------------------------------------------ */

export const IMAGE_IDS = ['openai-image', 'gemini-image', 'codex-image', 'comfyui', 'asset-studio']
export const API_ORDER = ['anthropic', 'openai', 'deepseek', 'gemini', 'openrouter', 'groq', 'cloudflare', 'mistral', 'ollama', 'custom']
export const CLI_ORDER = ['claude-cli', 'codex-cli', 'gemini-cli']

export const isImageProvider = (p: Pick<AIProvider, 'id' | 'kind'>) => p.kind === 'image' || IMAGE_IDS.includes(p.id)
export const isTextProvider = (p: Pick<AIProvider, 'id' | 'kind'>) => !isImageProvider(p)
export const isCli = (p: Pick<AIProvider, 'kind'>) => p.kind === 'cli'
export const isReady = (p: Pick<AIProvider, 'enabled' | 'status'>) => p.enabled && p.status === 'ready'

/** Sort providers by a fixed id order, unknown ids last (stable). */
export function byOrder<T extends { id: string }>(list: T[], order: string[]): T[] {
  const idx = (id: string) => {
    const i = order.indexOf(id)
    return i < 0 ? order.length : i
  }
  return [...list].sort((a, b) => idx(a.id) - idx(b.id))
}

/** Names used until the providers list has loaded (same as the backend catalog). */
const KNOWN_NAMES: Record<string, string> = {
  anthropic: 'Claude (API)',
  openai: 'OpenAI (API)',
  deepseek: 'DeepSeek (API)',
  gemini: 'Gemini (API)',
  openrouter: 'OpenRouter',
  groq: 'Groq',
  cloudflare: 'Cloudflare Workers AI',
  mistral: 'Mistral',
  ollama: 'Ollama (local)',
  custom: 'Custom (OpenAI-compatible)',
  'claude-cli': 'Claude Code (CLI)',
  'codex-cli': 'Codex (CLI)',
  'gemini-cli': 'Gemini CLI',
  'openai-image': 'OpenAI GPT Image',
  'gemini-image': 'Google Nano Banana',
  'codex-image': 'Codex image (ChatGPT plan)',
  comfyui: 'ComfyUI',
  'asset-studio': 'Asset Studio',
}

/** Display name of a provider id (falls back to the known name, then the id). */
export function providerLabel(id: string, providers: AIProvider[] | undefined | null): string {
  return (providers ?? []).find((p) => p.id === id)?.name ?? KNOWN_NAMES[id] ?? id
}

/* ------------------------------------------------------------------ */
/* Status                                                              */
/* ------------------------------------------------------------------ */

type Tone = NonNullable<ComponentProps<typeof Badge>['tone']>

export const STATUS_META: Record<ProviderStatus, { label: string; tone: Tone; Icon: LucideIcon; color: string }> = {
  ready: { label: 'Ready', tone: 'good', Icon: CircleCheck, color: 'var(--good)' },
  missing_key: { label: 'Missing key', tone: 'warning', Icon: KeyRound, color: 'var(--warning)' },
  not_installed: { label: 'Not installed', tone: 'neutral', Icon: PackageX, color: 'var(--fg-3)' },
  offline: { label: 'Offline', tone: 'serious', Icon: WifiOff, color: 'var(--serious)' },
  error: { label: 'Error', tone: 'critical', Icon: CircleX, color: 'var(--critical)' },
  disabled: { label: 'Disabled', tone: 'neutral', Icon: Ban, color: 'var(--fg-3)' },
}

export function statusMeta(s: string | undefined) {
  return STATUS_META[(s ?? 'error') as ProviderStatus] ?? STATUS_META.error
}

export function StatusBadge({ status, label, className }: { status: ProviderStatus | string; label?: string; className?: string }) {
  const m = statusMeta(status)
  return (
    <Badge tone={m.tone} icon={<m.Icon />} className={className}>
      {label ?? m.label}
    </Badge>
  )
}

/** Text with `inline code` segments (status texts such as "run `codex login`"). */
export function RichText({ text, className }: { text?: string | null; className?: string }) {
  if (!text) return null
  const parts = text.split('`')
  return (
    <span className={className}>
      {parts.map((p, i) =>
        i % 2 === 1 ? (
          <code key={i} className="rounded bg-surface-3 px-1 py-px font-mono text-[0.92em] text-fg">
            {p}
          </code>
        ) : (
          <Fragment key={i}>{p}</Fragment>
        ),
      )}
    </span>
  )
}

/* ------------------------------------------------------------------ */
/* Capabilities                                                        */
/* ------------------------------------------------------------------ */

const CAPS: Record<string, { label: string; Icon: LucideIcon; hint: string }> = {
  text: { label: 'Text', Icon: Type, hint: 'Writes titles, descriptions, tags and strategy' },
  vision: { label: 'Vision', Icon: Eye, hint: 'Can look at thumbnails' },
  json: { label: 'JSON', Icon: Braces, hint: 'Structured output mode' },
  image: { label: 'Image', Icon: ImageIcon, hint: 'Generates images' },
  video: { label: 'Video', Icon: Film, hint: 'Generates video' },
}

export function CapabilityChips({ caps, className }: { caps: string[] | null | undefined; className?: string }) {
  const list = caps ?? []
  if (!list.length) return null
  return (
    <div className={cn('flex flex-wrap items-center gap-1.5', className)}>
      {list.map((c) => {
        const m = CAPS[c] ?? { label: c, Icon: Type, hint: c }
        return (
          <Tooltip key={c} content={m.hint}>
            <span className="inline-flex h-[22px] items-center gap-1 rounded-md border border-line bg-surface-2 px-1.5 text-[11.5px] font-medium text-fg-2">
              <m.Icon className="size-3 text-fg-3" />
              {m.label}
            </span>
          </Tooltip>
        )
      })}
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Model picker                                                        */
/* ------------------------------------------------------------------ */

const NONE = '__none'

/**
 * Model select populated lazily from the provider's live model list
 * (`api.providerModels`) with a refresh button, plus a free-typing mode for
 * model ids that are not listed.
 */
export function ModelPicker({
  providerId,
  value,
  onChange,
  models,
  live = true,
  emptyLabel,
  size = 'md',
  disabled,
  placeholder = 'Choose a model',
  ariaLabel,
}: {
  providerId: string
  value: string
  onChange: (v: string) => void
  models?: (string | null | undefined)[] | null
  live?: boolean
  /** When set, an extra option maps to "" (e.g. "CLI default"). */
  emptyLabel?: string
  size?: 'sm' | 'md'
  disabled?: boolean
  placeholder?: string
  ariaLabel?: string
}) {
  const [want, setWant] = useState(false)
  const [typing, setTyping] = useState(false)
  const q = useQuery({
    queryKey: ['provider-models', providerId],
    queryFn: () => api.providerModels(providerId),
    enabled: live && want && !!providerId,
    staleTime: 5 * 60_000,
    retry: false,
  })
  const options = useMemo(() => {
    const liveList = (q.data ?? []).filter(Boolean)
    const base = liveList.length ? liveList : (models ?? []).filter((m): m is string => !!m)
    const all = Array.from(new Set([...(value ? [value] : []), ...base]))
    const opts = all.map((m) => ({ value: m, label: m }))
    return emptyLabel ? [{ value: NONE, label: emptyLabel }, ...opts] : opts
  }, [q.data, models, value, emptyLabel])

  const errMsg = q.error instanceof Error ? q.error.message : q.error ? String(q.error) : ''
  return (
    <div className="flex items-center gap-1.5">
      <div
        className="min-w-0 flex-1"
        onPointerDownCapture={() => setWant(true)}
        onFocusCapture={() => setWant(true)}
      >
        {typing ? (
          <Input
            inputSize={size}
            value={value}
            disabled={disabled}
            placeholder={emptyLabel ? `${emptyLabel} (leave empty)` : 'Type a model id'}
            onChange={(e) => onChange(e.target.value)}
            spellCheck={false}
            aria-label={ariaLabel ?? 'Model id'}
            className="font-mono"
            autoFocus
          />
        ) : (
          <Select
            size={size}
            value={value ? value : emptyLabel ? NONE : ''}
            onChange={(v) => onChange(v === NONE ? '' : v)}
            options={options}
            placeholder={placeholder}
            disabled={disabled}
            ariaLabel={ariaLabel ?? 'Model'}
          />
        )}
      </div>
      <IconButton
        size={size === 'sm' ? 'sm' : 'md'}
        variant="secondary"
        label={typing ? 'Pick from the list' : 'Type a model id'}
        onClick={() => setTyping((t) => !t)}
        disabled={disabled}
      >
        {typing ? <List className="size-4" /> : <PencilLine className="size-4" />}
      </IconButton>
      {live && (
        <Tooltip content={errMsg ? `Live list failed: ${truncate(errMsg, 160)} · showing suggestions` : 'Refresh the model list from the provider'}>
          <IconButton
            size={size === 'sm' ? 'sm' : 'md'}
            variant="secondary"
            label="Refresh models"
            disabled={disabled}
            onClick={() => {
              setWant(true)
              if (want) q.refetch()
            }}
            className={cn(errMsg && 'text-[color-mix(in_oklab,var(--warning),var(--fg)_25%)]')}
          >
            {q.isFetching ? <Spinner className="size-4" /> : <RefreshCw className="size-4" />}
          </IconButton>
        </Tooltip>
      )}
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Secret input                                                        */
/* ------------------------------------------------------------------ */

/**
 * Password input for API keys / secrets. Empty keeps the stored secret; the
 * parent decides what "remove" means (usually sending "-").
 */
export function SecretInput({
  value,
  onChange,
  storedHint,
  removing,
  onUndoRemove,
  placeholder = 'Paste the key',
  disabled,
  ariaLabel,
}: {
  value: string
  onChange: (v: string) => void
  storedHint?: string
  removing?: boolean
  onUndoRemove?: () => void
  placeholder?: string
  disabled?: boolean
  ariaLabel?: string
}) {
  const [show, setShow] = useState(false)
  if (removing)
    return (
      <div className="flex h-9 items-center justify-between gap-3 rounded-lg border border-dashed border-[color-mix(in_oklab,var(--critical),transparent_50%)] bg-surface-2 px-3 text-[12.5px]">
        <span className="text-critical-text">The stored key will be removed when you save.</span>
        <button type="button" className="font-medium text-fg-2 hover:text-fg" onClick={onUndoRemove}>
          Undo
        </button>
      </div>
    )
  return (
    <Input
      type={show ? 'text' : 'password'}
      autoComplete="new-password"
      spellCheck={false}
      value={value}
      disabled={disabled}
      aria-label={ariaLabel}
      onChange={(e) => onChange(e.target.value)}
      placeholder={storedHint ? `Saved (${storedHint}) · paste a new one to replace` : placeholder}
      icon={<KeyRound />}
      className="font-mono"
      right={
        <IconButton size="sm" label={show ? 'Hide' : 'Show'} onClick={() => setShow((s) => !s)}>
          {show ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
        </IconButton>
      }
    />
  )
}

/* ------------------------------------------------------------------ */
/* Test result                                                         */
/* ------------------------------------------------------------------ */

export function TestResultLine({ result, pending, className }: { result?: TestResult | null; pending?: boolean; className?: string }) {
  if (pending)
    return (
      <div role="status" className={cn('flex items-center gap-2 rounded-lg border border-line bg-surface-2 px-3 py-2 text-[12.5px] text-fg-3', className)}>
        <Spinner className="size-3.5" /> Sending a test prompt… (CLIs can take up to a minute)
      </div>
    )
  if (!result) return null
  return (
    <div
      role="status"
      className={cn(
        'flex items-start gap-2 rounded-lg border px-3 py-2 text-[12.5px] animate-fade-in',
        result.ok
          ? 'border-[color-mix(in_oklab,var(--good),transparent_65%)] bg-[color-mix(in_oklab,var(--good),transparent_90%)]'
          : 'border-[color-mix(in_oklab,var(--critical),transparent_60%)] bg-[color-mix(in_oklab,var(--critical),transparent_90%)]',
        className,
      )}
    >
      {result.ok ? <CircleCheck className="mt-px size-4 shrink-0 text-good-text" /> : <CircleX className="mt-px size-4 shrink-0 text-critical-text" />}
      <div className="min-w-0">
        <div className="font-medium text-fg">
          {result.ok ? 'Connection works' : 'Test failed'}
          {result.model ? <span className="font-normal text-fg-2"> · {result.model}</span> : null}
          {result.latencyMs ? <span className="font-normal text-fg-2"> · {ms(result.latencyMs)}</span> : null}
        </div>
        {result.message && <div className="mt-0.5 break-words text-fg-2">{truncate(result.message, 320)}</div>}
      </div>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Mutations                                                           */
/* ------------------------------------------------------------------ */

function isProvider(x: unknown): x is AIProvider {
  return !!x && typeof x === 'object' && 'status' in x && 'id' in x
}

/** Save a provider config and refresh the providers cache. */
export function useConfigureProvider(id: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (cfg: AIProviderConfig) => api.configureProvider(id, cfg),
    onSuccess: (res) => {
      if (isProvider(res)) qc.setQueryData<AIProvider[]>(['providers'], (old) => old?.map((x) => (x.id === res.id ? res : x)))
      qc.invalidateQueries({ queryKey: ['providers'] })
      qc.invalidateQueries({ queryKey: ['provider-models', id] })
    },
  })
}

/** Run a connection test and refresh the providers cache (status may change). */
export function useTestProvider(id: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api.testProvider(id),
    onSettled: () => qc.invalidateQueries({ queryKey: ['providers'] }),
  })
}

/* ------------------------------------------------------------------ */
/* Target select (provider + model)                                    */
/* ------------------------------------------------------------------ */

const AUTO = '__auto'

/**
 * Compact provider + model choice used by routing, judge and image target.
 * An empty provider means "automatic".
 */
export function TargetSelect({
  value,
  onChange,
  providers,
  autoLabel = 'Automatic',
  needVision,
  disabled,
  size = 'md',
  ariaLabel,
}: {
  value: AITarget
  onChange: (v: AITarget) => void
  providers: AIProvider[]
  autoLabel?: string
  needVision?: boolean
  disabled?: boolean
  size?: 'sm' | 'md'
  ariaLabel?: string
}) {
  const current = providers.find((p) => p.id === value.provider)
  const ready = providers.filter(isReady)
  const options: { value: string; label: ReactNode; hint?: ReactNode; disabled?: boolean }[] = [
    { value: AUTO, label: autoLabel },
    ...ready.map((p) => ({
      value: p.id,
      label: p.name,
      hint: needVision && !(p.capabilities ?? []).includes('vision') ? 'No vision - uses measured image metrics' : p.kind === 'cli' ? 'CLI · subscription' : p.vendor,
    })),
  ]
  if (value.provider && !ready.some((p) => p.id === value.provider)) {
    options.push({ value: value.provider, label: `${current?.name ?? value.provider} · not ready`, hint: 'Connect it in AI Hub' })
  }
  return (
    <div className="grid min-w-0 grid-cols-1 gap-2 sm:grid-cols-2">
      <Select
        size={size}
        value={value.provider || AUTO}
        onChange={(v) => {
          if (v === AUTO) onChange({ provider: '', model: '' })
          else onChange({ provider: v, model: '' })
        }}
        options={options}
        disabled={disabled}
        ariaLabel={ariaLabel ? `${ariaLabel} provider` : 'Provider'}
      />
      {value.provider ? (
        <ModelPicker
          size={size}
          providerId={value.provider}
          value={value.model ?? ''}
          onChange={(m) => onChange({ ...value, model: m })}
          models={[current?.defaultModel, ...(current?.models ?? [])]}
          live={!!current && isTextProvider(current)}
          emptyLabel={current?.defaultModel ? `Default · ${current.defaultModel}` : 'Default model'}
          disabled={disabled}
          ariaLabel={ariaLabel ? `${ariaLabel} model` : 'Model'}
        />
      ) : (
        <div className={cn('flex items-center rounded-lg border border-dashed border-line px-3 text-[12.5px] text-fg-3', size === 'sm' ? 'h-8' : 'h-9')}>
          Studio decides
        </div>
      )}
    </div>
  )
}
