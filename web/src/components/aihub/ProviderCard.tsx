// One connection card: status, capabilities, enable switch, API key, base URL,
// default model, save and test. Used for text API providers and image
// generators (GPT Image, Nano Banana, ComfyUI, Asset Studio).
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import { BookOpen, ChevronRight, Cpu, ExternalLink, FlaskConical, Gauge, KeyRound, Layers, Lock, Save } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, bytes, cn, ms } from '@/lib/format'
import type { AIProvider, AIProviderConfig, TestResult } from '@/lib/types'
import { Badge, Button, Card, Field, Input, Progress, Switch, Tooltip } from '@/components/ui'
import { ProviderIcon } from '@/components/domain'
import { useIsAdmin, LiveDot } from '@/components/settings/shared'
import {
  CapabilityChips,
  ModelPicker,
  RichText,
  SecretInput,
  StatusBadge,
  TestResultLine,
  isImageProvider,
  statusMeta,
  useConfigureProvider,
  useTestProvider,
} from './shared'

/** Ids whose base URL is shown up front (others keep it under "Advanced"). */
const BASE_VISIBLE = ['openai', 'openrouter', 'ollama', 'custom', 'comfyui', 'asset-studio']

const BASE_LABEL: Record<string, string> = {
  ollama: 'Ollama URL',
  comfyui: 'ComfyUI URL',
  'asset-studio': 'Asset Studio URL',
  custom: 'Server base URL',
}

const BASE_HINT: Record<string, string> = {
  openai: 'Optional - only for Azure / a proxy. Leave the default for OpenAI.',
  openrouter: 'Leave the default unless you use a proxy.',
  cloudflare: 'Replace ACCOUNT_ID with your account id (Cloudflare dashboard → Workers AI → Use REST API).',
  ollama: 'Local default http://127.0.0.1:11434/v1 - or the URL of a remote Ollama.',
  custom: 'Any OpenAI-compatible server: LM Studio, vLLM, LiteLLM, Together, Groq …',
  comfyui: 'Default http://127.0.0.1:8188',
  'asset-studio': 'Default http://127.0.0.1:8777',
}

/** Which text provider key an image provider reuses. */
const KEY_SOURCE: Record<string, { id: string; label: string }> = {
  'openai-image': { id: 'openai', label: 'OpenAI (API)' },
  'gemini-image': { id: 'gemini', label: 'Gemini (API)' },
}

interface Draft {
  apiKey: string
  removeKey: boolean
  baseUrl: string
  defaultModel: string
}

const initial = (p: AIProvider): Draft => ({ apiKey: '', removeKey: false, baseUrl: p.baseUrl ?? '', defaultModel: p.defaultModel ?? '' })

export function ProviderCard({ provider: p, all }: { provider: AIProvider; all: AIProvider[] }) {
  const admin = useIsAdmin()
  const image = isImageProvider(p)
  const save = useConfigureProvider(p.id)
  const test = useTestProvider(p.id)
  const [draft, setDraft] = useState<Draft>(() => initial(p))
  const [result, setResult] = useState<TestResult | null>(null)
  const [advanced, setAdvanced] = useState(false)

  const keySource = KEY_SOURCE[p.id]
  const sourceProvider = keySource ? all.find((x) => x.id === keySource.id) : undefined
  const reusingKey = !!keySource && !!p.keyHint && !!sourceProvider?.keyHint && sourceProvider.keyHint === p.keyHint

  const showKey = p.needsKey || p.id === 'custom' || !!keySource
  const keyOptional = p.id === 'custom' || !!keySource
  const showModel = p.id !== 'comfyui' && p.id !== 'asset-studio' && p.id !== 'codex-image'
  const baseVisible = BASE_VISIBLE.includes(p.id)

  const dirty =
    draft.apiKey.trim() !== '' ||
    draft.removeKey ||
    draft.baseUrl.trim() !== (p.baseUrl ?? '') ||
    (showModel && draft.defaultModel.trim() !== (p.defaultModel ?? ''))

  // Follow server changes while the form is clean.
  const dirtyRef = useRef(dirty)
  dirtyRef.current = dirty
  useEffect(() => {
    if (!dirtyRef.current) setDraft(initial(p))
  }, [p.baseUrl, p.defaultModel, p.keyHint]) // eslint-disable-line react-hooks/exhaustive-deps

  const buildConfig = (enabled: boolean): AIProviderConfig => {
    const baseChanged = draft.baseUrl.trim() !== (p.baseUrl ?? '')
    const modelChanged = showModel && draft.defaultModel.trim() !== (p.defaultModel ?? '')
    return {
      enabled,
      apiKey: draft.removeKey ? '-' : draft.apiKey.trim(),
      // "" keeps the stored value; "-" resets text providers to their default.
      baseUrl: baseChanged ? draft.baseUrl.trim() || (image ? '' : '-') : '',
      defaultModel: modelChanged ? draft.defaultModel.trim() || (image ? '' : '-') : '',
    }
  }

  const doSave = async (quiet = false) => {
    try {
      const res = await save.mutateAsync(buildConfig(p.enabled))
      setDraft(initial(res && 'status' in res ? res : p))
      setResult(null)
      if (!quiet) toast.success(`${p.name} saved`, { description: res && 'statusText' in res && res.statusText ? res.statusText : undefined })
      return true
    } catch (e) {
      toast.error(`Could not save ${p.name}`, { description: e instanceof Error ? e.message : String(e) })
      return false
    }
  }

  const doTest = async () => {
    if (dirty && !(await doSave(true))) return
    setResult(null)
    try {
      const r = await test.mutateAsync()
      setResult(r)
    } catch (e) {
      setResult({ ok: false, latencyMs: 0, model: '', message: e instanceof Error ? e.message : String(e) })
    }
  }

  const toggle = (enabled: boolean) => {
    save.mutate(
      { enabled, apiKey: '', baseUrl: '', defaultModel: '' },
      {
        onSuccess: () => toast.success(`${p.name} ${enabled ? 'enabled' : 'disabled'}`),
        onError: (e) => toast.error(`Could not update ${p.name}`, { description: e.message }),
      },
    )
  }

  // Why "Test" may not work yet.
  const testBlock =
    !p.enabled
      ? 'Enable the connection first.'
      : p.status === 'missing_key' && !draft.apiKey.trim() && p.id !== 'custom'
        ? 'Add an API key first.'
        : p.status === 'not_installed'
          ? 'Install it first.'
          : ''

  const meta = statusMeta(p.status)
  const keyLinkLabel = p.id === 'ollama' ? 'Download' : p.id === 'comfyui' ? 'GitHub' : 'Get a key'

  const baseField = (
    <Field label={BASE_LABEL[p.id] ?? 'Base URL'} hint={BASE_HINT[p.id]}>
      <Input
        value={draft.baseUrl}
        onChange={(e) => setDraft({ ...draft, baseUrl: e.target.value })}
        placeholder="https://…"
        spellCheck={false}
        className="font-mono text-[13px]"
        disabled={!admin}
      />
    </Field>
  )

  return (
    <Card className={cn('flex flex-col transition-colors', !p.enabled && 'opacity-[0.88]')}>
      {/* header */}
      <div className="flex items-start gap-3 px-5 pt-5">
        <ProviderIcon provider={p} className="size-10 rounded-xl [&>svg]:size-5" />
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="text-[15px] font-semibold text-fg">{p.name}</h3>
            <StatusBadge status={p.status} />
            {p.kind === 'local' && <Badge tone="info">Runs on this PC</Badge>}
            {p.free && (
              <Tooltip content={p.free}>
                <span>
                  <Badge tone="good">Free tier</Badge>
                </span>
              </Tooltip>
            )}
          </div>
          <div className="mt-0.5 text-[12.5px] text-fg-3">{p.vendor}</div>
        </div>
        <Tooltip content={admin ? (p.enabled ? 'Turn off - the studio will not use it' : 'Turn on') : 'Only admins can change connections'}>
          <span>
            <Switch checked={p.enabled} onChange={toggle} disabled={!admin || save.isPending} label={<span className="sr-only">Enable {p.name}</span>} />
          </span>
        </Tooltip>
      </div>

      <p className="mt-3 line-clamp-2 px-5 text-[13px] leading-relaxed text-fg-2" title={p.description}>
        {p.description}
      </p>

      <div className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-2 px-5">
        <CapabilityChips caps={p.capabilities} />
        {p.lastTestAt && (
          <span className="text-[11.5px] text-fg-3">
            Last test {ago(p.lastTestAt)} · {p.lastTestOk ? 'passed' : 'failed'}
            {p.lastTestMs ? ` · ${ms(p.lastTestMs)}` : ''}
          </span>
        )}
      </div>

      {p.statusText && !(p.status === 'missing_key' && /^add an api key\.?$/i.test(p.statusText.trim())) && (
        <div
          className={cn(
            'mx-5 mt-3 flex items-start gap-2 rounded-lg px-3 py-2 text-[12.5px]',
            p.status === 'ready' ? 'bg-surface-2 text-fg-2' : 'border border-line bg-surface-2 text-fg-2',
          )}
        >
          <meta.Icon className="mt-0.5 size-3.5 shrink-0" style={{ color: meta.color }} />
          <RichText text={p.statusText} className="min-w-0 break-words" />
        </div>
      )}

      {/* form */}
      <div className="mt-4 space-y-4 border-t border-line px-5 py-4">
        {showKey && (
          <Field
            label={
              <span className="inline-flex items-center gap-1.5">
                API key
                {keyOptional && <span className="font-normal text-fg-3">· optional</span>}
              </span>
            }
            right={
              <span className="flex items-center gap-3 text-[12px]">
                {p.hasKey && !draft.removeKey && !reusingKey && (
                  <button
                    type="button"
                    className="font-medium text-fg-3 hover:text-critical-text disabled:opacity-50"
                    disabled={!admin}
                    onClick={(e) => {
                      e.preventDefault()
                      setDraft({ ...draft, apiKey: '', removeKey: true })
                    }}
                  >
                    Remove key
                  </button>
                )}
                {p.keyUrl && (
                  <a href={p.keyUrl} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 font-medium text-accent hover:underline">
                    {keyLinkLabel}
                    <ExternalLink className="size-3" />
                  </a>
                )}
              </span>
            }
            hint={
              keySource
                ? reusingKey
                  ? `Reusing the ${keySource.label} key (${p.keyHint}). Paste a key only to bill images separately.`
                  : p.hasKey
                    ? 'A separate key is set for images.'
                    : `Leave empty to reuse the ${keySource.label} key once you add it.`
                : p.hasKey
                  ? 'Leave empty to keep the saved key. Keys are stored encrypted and never sent back to the browser.'
                  : p.id === 'custom'
                    ? 'Only if your server needs one.'
                    : 'Stored encrypted on this PC - only the last characters are ever shown.'
            }
          >
            <SecretInput
              value={draft.apiKey}
              onChange={(v) => setDraft({ ...draft, apiKey: v, removeKey: false })}
              storedHint={p.hasKey && !reusingKey ? p.keyHint || 'saved' : undefined}
              removing={draft.removeKey}
              onUndoRemove={() => setDraft({ ...draft, removeKey: false })}
              placeholder={keySource ? `Reuses the ${keySource.label} key` : 'Paste your API key'}
              disabled={!admin}
              ariaLabel={`${p.name} API key`}
            />
          </Field>
        )}

        {baseVisible && baseField}

        {showModel && (
          <Field label="Default model" hint={image ? 'Used when a generation does not name a model.' : 'Used by routing and every “Generate with AI” unless you pick another.'}>
            <ModelPicker
              providerId={p.id}
              value={draft.defaultModel}
              onChange={(v) => setDraft({ ...draft, defaultModel: v })}
              models={[p.defaultModel, ...(p.models ?? [])]}
              live={!image}
              disabled={!admin}
              placeholder={p.id === 'ollama' ? 'Pull a model with ollama pull' : 'Choose a model'}
              ariaLabel={`${p.name} default model`}
            />
          </Field>
        )}

        {p.id === 'comfyui' && <ComfyLive enabled={p.enabled} />}

        {p.id === 'asset-studio' && (p.models ?? []).length > 0 && (
          <Field label="Image providers inside Asset Studio" hint={p.defaultModel ? `Default: ${p.defaultModel}` : undefined}>
            <div className="flex flex-wrap gap-1.5">
              {(p.models ?? []).map((m) => (
                <Badge key={m} tone={m === p.defaultModel ? 'accent' : 'neutral'} icon={<Layers />}>
                  {m}
                </Badge>
              ))}
            </div>
          </Field>
        )}

        {!baseVisible && (
          <div>
            <button
              type="button"
              onClick={() => setAdvanced((a) => !a)}
              aria-expanded={advanced}
              className="inline-flex items-center gap-1 text-[12.5px] font-medium text-fg-3 hover:text-fg"
            >
              <ChevronRight className={cn('size-3.5 transition-transform', advanced && 'rotate-90')} />
              Advanced
            </button>
            {advanced && <div className="mt-3 animate-fade-in">{baseField}</div>}
          </div>
        )}

        {(test.isPending || result) && <TestResultLine pending={test.isPending} result={result} />}
      </div>

      {/* footer */}
      <div className="mt-auto flex flex-wrap items-center gap-2 border-t border-line px-5 py-3">
        {p.docsUrl && (
          <a
            href={p.docsUrl}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1.5 rounded-md px-1 text-[12.5px] font-medium text-fg-3 hover:text-fg"
          >
            <BookOpen className="size-3.5" />
            Docs
          </a>
        )}
        {p.keyUrl && showKey && !p.hasKey && (
          <a
            href={p.keyUrl}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1.5 rounded-md px-1 text-[12.5px] font-medium text-fg-3 hover:text-fg"
          >
            <KeyRound className="size-3.5" />
            {keyLinkLabel}
          </a>
        )}
        <div className="flex-1" />
        <Tooltip content={testBlock || (dirty ? 'Saves your changes, then sends a tiny test prompt' : 'Send a tiny test prompt')}>
          <span>
            <Button
              size="sm"
              variant="secondary"
              icon={<FlaskConical className="size-3.5" />}
              onClick={doTest}
              loading={test.isPending}
              disabled={!!testBlock || save.isPending}
            >
              {dirty ? 'Save & test' : 'Test'}
            </Button>
          </span>
        </Tooltip>
        <Tooltip content={!admin ? 'Only admins can change connections' : !dirty ? 'Nothing to save yet' : ''}>
          <span>
            <Button
              size="sm"
              variant="primary"
              icon={admin ? <Save className="size-3.5" /> : <Lock className="size-3.5" />}
              onClick={() => doSave()}
              loading={save.isPending && !test.isPending}
              disabled={!dirty || !admin}
            >
              Save
            </Button>
          </span>
        </Tooltip>
      </div>
    </Card>
  )
}

/** Live ComfyUI status (device, VRAM, queue, checkpoints). */
export function ComfyLive({ enabled = true, compact }: { enabled?: boolean; compact?: boolean }) {
  const q = useQuery({ queryKey: ['comfy-status'], queryFn: api.comfyStatus, refetchInterval: 15_000, enabled, retry: false })
  if (!enabled) return null
  if (q.isLoading)
    return (
      <div className="rounded-lg border border-line bg-surface-2 px-3 py-2.5">
        <LiveDot state="checking" label="Checking ComfyUI…" />
      </div>
    )
  const s = q.data
  if (!s || q.error)
    return (
      <div className="rounded-lg border border-line bg-surface-2 px-3 py-2.5">
        <LiveDot state="offline" label="Could not reach the studio status endpoint" />
      </div>
    )
  const ckpts = s.checkpoints ?? []
  const usedVram = s.vramTotalMb > 0 ? 1 - s.vramFreeMb / s.vramTotalMb : 0
  return (
    <div className="space-y-2.5 rounded-lg border border-line bg-surface-2 px-3 py-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <LiveDot state={s.online ? 'online' : 'offline'} label={s.online ? `Online${s.version ? ` · v${s.version}` : ''}` : `Offline at ${s.url}`} />
        {s.online && (
          <span className="text-[12px] text-fg-3 tabular">
            Queue {s.queueRunning} running · {s.queuePending} pending
          </span>
        )}
      </div>
      {!s.online && s.error && <div className="text-[12px] break-words text-fg-3">{s.error}</div>}
      {s.online && (
        <>
          {s.vramTotalMb > 0 && (
            <div>
              <div className="mb-1 flex items-center justify-between text-[12px] text-fg-3">
                <span className="inline-flex items-center gap-1.5">
                  <Cpu className="size-3.5" />
                  {s.device || 'GPU'}
                </span>
                <span className="tabular">
                  <Gauge className="mr-1 inline size-3.5" />
                  {bytes(s.vramFreeMb * 1024 * 1024)} free of {bytes(s.vramTotalMb * 1024 * 1024)}
                </span>
              </div>
              <Progress value={usedVram} color={usedVram > 0.9 ? 'var(--critical)' : usedVram > 0.7 ? 'var(--warning)' : 'var(--accent)'} />
            </div>
          )}
          {!compact && (
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="text-[12px] text-fg-3">{ckpts.length} checkpoint(s)</span>
              {ckpts.slice(0, 5).map((c) => (
                <Badge key={c} className="max-w-56 truncate">
                  {c}
                </Badge>
              ))}
              {ckpts.length > 5 && <span className="text-[12px] text-fg-3">+{ckpts.length - 5} more</span>}
            </div>
          )}
        </>
      )}
    </div>
  )
}

/** Section header used inside AI Hub tabs. */
export function HubSectionHeader({ title, description, actions }: { title: ReactNode; description?: ReactNode; actions?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-3">
      <div className="min-w-0">
        <h2 className="text-[17px] font-semibold text-fg">{title}</h2>
        {description && <p className="mt-1 max-w-3xl text-[13.5px] text-fg-3">{description}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </div>
  )
}
