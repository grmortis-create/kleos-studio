// Card for a local AI CLI (Claude Code, Codex, Gemini CLI): detected path and
// version, sign-in status, default model, optional executable path, test.
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import { BookOpen, ChevronRight, CreditCard, FlaskConical, FolderOpen, Lock, Save, Terminal } from 'lucide-react'
import { ago, cn, ms } from '@/lib/format'
import type { AIProvider, TestResult } from '@/lib/types'
import { Badge, Button, Card, CodeBlock, CopyButton, Field, Input, Switch, Tooltip } from '@/components/ui'
import { ProviderIcon } from '@/components/domain'
import { useIsAdmin } from '@/components/settings/shared'
import { CapabilityChips, ModelPicker, RichText, StatusBadge, TestResultLine, statusMeta, useConfigureProvider, useTestProvider } from './shared'

export const CLI_INFO: Record<string, { plan: string; install: string; signIn: string; bin: string }> = {
  'claude-cli': {
    plan: 'Claude Pro / Max subscription',
    install: 'npm install -g @anthropic-ai/claude-code',
    signIn: 'claude',
    bin: 'claude',
  },
  'codex-cli': {
    plan: 'ChatGPT Plus / Pro / Business plan',
    install: 'npm install -g @openai/codex',
    signIn: 'codex login',
    bin: 'codex',
  },
  'gemini-cli': {
    plan: 'Google account (free tier or Google AI plan)',
    install: 'npm install -g @google/gemini-cli',
    signIn: 'gemini',
    bin: 'gemini',
  },
}

export function CliCard({ provider: p }: { provider: AIProvider }) {
  const admin = useIsAdmin()
  const info = CLI_INFO[p.id] ?? { plan: 'your subscription', install: '', signIn: p.id.replace(/-cli$/, ''), bin: p.id.replace(/-cli$/, '') }
  const save = useConfigureProvider(p.id)
  const test = useTestProvider(p.id)
  const [model, setModel] = useState(p.defaultModel ?? '')
  const [command, setCommand] = useState('')
  const [advanced, setAdvanced] = useState(false)
  const [result, setResult] = useState<TestResult | null>(null)

  const dirty = model.trim() !== (p.defaultModel ?? '') || command.trim() !== ''
  const dirtyRef = useRef(dirty)
  dirtyRef.current = dirty
  useEffect(() => {
    if (!dirtyRef.current) setModel(p.defaultModel ?? '')
  }, [p.defaultModel])

  const doSave = async (quiet = false) => {
    try {
      const modelChanged = model.trim() !== (p.defaultModel ?? '')
      await save.mutateAsync({
        enabled: p.enabled,
        apiKey: '',
        baseUrl: '',
        defaultModel: modelChanged ? model.trim() || '-' : '',
        command: command.trim(),
      })
      setCommand('')
      setResult(null)
      if (!quiet) toast.success(`${p.name} saved`)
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
      setResult(await test.mutateAsync())
    } catch (e) {
      setResult({ ok: false, latencyMs: 0, model: '', message: e instanceof Error ? e.message : String(e) })
    }
  }

  const toggle = (enabled: boolean) =>
    save.mutate(
      { enabled, apiKey: '', baseUrl: '', defaultModel: '' },
      {
        onSuccess: () => toast.success(`${p.name} ${enabled ? 'enabled' : 'disabled'}`),
        onError: (e) => toast.error(`Could not update ${p.name}`, { description: e.message }),
      },
    )

  const notInstalled = p.status === 'not_installed' || (!p.installed && p.status !== 'disabled' && p.status !== 'ready')
  const needsSignIn = p.status === 'error' && /sign|log ?in/i.test(p.statusText ?? '')
  const meta = statusMeta(p.status)
  const testBlock = !p.enabled ? 'Enable it first.' : notInstalled ? `Install ${info.bin} first.` : ''

  return (
    <Card className={cn('flex flex-col', !p.enabled && 'opacity-[0.88]')}>
      <div className="flex items-start gap-3 px-5 pt-5">
        <ProviderIcon provider={p} className="size-10 rounded-xl [&>svg]:size-5" />
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="text-[15px] font-semibold text-fg">{p.name}</h3>
            <StatusBadge status={p.status} label={needsSignIn ? 'Not signed in' : undefined} />
          </div>
          <div className="mt-0.5 flex items-center gap-1.5 text-[12.5px] text-fg-3">
            <CreditCard className="size-3.5" />
            Uses your {info.plan}
          </div>
        </div>
        <Tooltip content={admin ? (p.enabled ? 'Turn off' : 'Turn on') : 'Only admins can change connections'}>
          <span>
            <Switch checked={p.enabled} onChange={toggle} disabled={!admin || save.isPending} label={<span className="sr-only">Enable {p.name}</span>} />
          </span>
        </Tooltip>
      </div>

      <p className="mt-3 line-clamp-2 px-5 text-[13px] leading-relaxed text-fg-2" title={p.description}>
        <RichText text={p.description} />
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

      {/* detection */}
      <div className="mx-5 mt-3 space-y-2 rounded-lg border border-line bg-surface-2 px-3 py-2.5">
        {p.installed ? (
          <div className="flex items-center gap-2 text-[12.5px]">
            <Terminal className="size-3.5 shrink-0 text-fg-3" />
            <span className="min-w-0 flex-1 truncate font-mono text-fg-2" title={p.path}>
              {p.path || info.bin}
            </span>
            {p.version && <Badge className="font-mono">{p.version}</Badge>}
            {p.path && <CopyButton text={p.path} size="xs" variant="ghost" label="Copy" />}
          </div>
        ) : (
          <div className="flex items-center gap-2 text-[12.5px] text-fg-3">
            <Terminal className="size-3.5 shrink-0" />
            {info.bin} was not found on this PC
          </div>
        )}
        {p.statusText && (
          <div className="flex items-start gap-2 text-[12.5px] text-fg-2">
            <meta.Icon className="mt-0.5 size-3.5 shrink-0" style={{ color: meta.color }} />
            <RichText text={p.statusText} className="min-w-0 break-words" />
          </div>
        )}
      </div>

      <div className="mt-4 space-y-4 border-t border-line px-5 py-4">
        {notInstalled && (
          <Field label="Install" hint="Then sign in once and click Re-detect.">
            <CodeBlock code={info.install} />
          </Field>
        )}
        {(needsSignIn || notInstalled) && (
          <Field label="Sign in once in a terminal" hint="The studio reuses that login - no API key needed.">
            <CodeBlock code={info.signIn} />
          </Field>
        )}

        <Field label="Model" hint="Leave on the CLI default or pick a model of your plan. Aliases like opus / sonnet also work.">
          <ModelPicker
            providerId={p.id}
            value={model}
            onChange={setModel}
            models={[p.defaultModel, ...(p.models ?? [])]}
            live={false}
            emptyLabel="CLI default"
            disabled={!admin}
            ariaLabel={`${p.name} model`}
          />
        </Field>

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
          {advanced && (
            <div className="mt-3 animate-fade-in">
              <Field label="Executable path" hint="Only if it is installed outside your PATH. Empty keeps the current one.">
                <Input
                  value={command}
                  onChange={(e) => setCommand(e.target.value)}
                  placeholder={p.path || `C:\\Users\\you\\AppData\\Roaming\\npm\\${info.bin}.cmd`}
                  icon={<FolderOpen />}
                  spellCheck={false}
                  className="font-mono text-[13px]"
                  disabled={!admin}
                />
              </Field>
            </div>
          )}
        </div>

        {(test.isPending || result) && <TestResultLine pending={test.isPending} result={result} />}
      </div>

      <div className="mt-auto flex flex-wrap items-center gap-2 border-t border-line px-5 py-3">
        {p.docsUrl && (
          <a href={p.docsUrl} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1.5 rounded-md px-1 text-[12.5px] font-medium text-fg-3 hover:text-fg">
            <BookOpen className="size-3.5" />
            Docs
          </a>
        )}
        <div className="flex-1" />
        <Tooltip content={testBlock || (dirty ? 'Saves, then runs a tiny headless prompt' : 'Runs a tiny headless prompt')}>
          <span>
            <Button size="sm" variant="secondary" icon={<FlaskConical className="size-3.5" />} onClick={doTest} loading={test.isPending} disabled={!!testBlock || save.isPending}>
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
