import { useMemo, type ReactNode } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Bot, Coins, CreditCard, ImagePlus, KeyRound, Plug, Route, ShieldCheck, Swords, Terminal } from 'lucide-react'
import { api } from '@/lib/api'
import { cn, compact, usd } from '@/lib/format'
import type { AIProvider } from '@/lib/types'
import { Button, Card, ErrorState, PageHeader, Skeleton, Tabs } from '@/components/ui'
import { useProviders } from '@/components/domain'
import { ProviderCard, HubSectionHeader } from '@/components/aihub/ProviderCard'
import { CliCard } from '@/components/aihub/CliCard'
import { RoutingPanel } from '@/components/aihub/RoutingPanel'
import { McpPanel } from '@/components/aihub/McpPanel'
import { UsagePanel, useUsage } from '@/components/aihub/UsagePanel'
import { API_ORDER, CLI_ORDER, IMAGE_IDS, byOrder, isCli, isImageProvider, isReady, isTextProvider } from '@/components/aihub/shared'
import { Callout } from '@/components/settings/shared'

type Tab = 'text' | 'cli' | 'image' | 'routing' | 'mcp' | 'usage'
const TABS: Tab[] = ['text', 'cli', 'image', 'routing', 'mcp', 'usage']

function Kpi({
  icon,
  label,
  value,
  total,
  sub,
  onClick,
  active,
  loading,
}: {
  icon: ReactNode
  label: string
  value: ReactNode
  total?: number
  sub?: ReactNode
  onClick?: () => void
  active?: boolean
  loading?: boolean
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        'card group h-full p-4 text-left transition-colors hover:border-line-strong',
        active && 'border-[color-mix(in_oklab,var(--accent),transparent_55%)]',
      )}
    >
      <div className="flex items-center justify-between">
        <span className="text-[12.5px] font-medium text-fg-3">{label}</span>
        <span className="text-fg-3 transition-colors group-hover:text-fg-2 [&>svg]:size-4">{icon}</span>
      </div>
      {loading ? (
        <Skeleton className="mt-2 h-[26px] w-20" />
      ) : (
        <div className="mt-2 flex items-baseline gap-1.5">
          <span className="text-[26px] leading-none font-semibold tracking-tight text-fg tabular">{value}</span>
          {total !== undefined && <span className="text-[14px] font-medium text-fg-3 tabular">/ {total}</span>}
        </div>
      )}
      {sub && <div className="mt-2 truncate text-[12px] text-fg-3">{sub}</div>}
    </button>
  )
}

function CardsSkeleton({ n = 4 }: { n?: number }) {
  return (
    <div className="grid gap-4 lg:grid-cols-2">
      {Array.from({ length: n }).map((_, i) => (
        <Skeleton key={i} className="h-[420px]" />
      ))}
    </div>
  )
}

export default function AIHub() {
  const [params, setParams] = useSearchParams()
  const raw = params.get('tab') as Tab | null
  const tab: Tab = raw && TABS.includes(raw) ? raw : 'text'
  const setTab = (t: string) => setParams({ tab: t }, { replace: true })

  const q = useProviders()
  const usage = useUsage(30)
  const qc = useQueryClient()
  const all: AIProvider[] = useMemo(() => q.data ?? [], [q.data])

  const groups = useMemo(() => {
    const text = all.filter(isTextProvider)
    const api_ = byOrder(
      text.filter((p) => !isCli(p)),
      API_ORDER,
    )
    const cli = byOrder(text.filter(isCli), CLI_ORDER)
    const image = byOrder(all.filter(isImageProvider), IMAGE_IDS)
    return { text, api: api_, cli, image }
  }, [all])

  const readyText = groups.text.filter(isReady)
  const readyApi = groups.api.filter(isReady)
  const readyCli = groups.cli.filter(isReady)
  const readyImage = groups.image.filter(isReady)

  const detect = useMutation({
    mutationFn: api.detectProviders,
    onSuccess: (list) => {
      if (Array.isArray(list)) qc.setQueryData(['providers'], list)
      qc.invalidateQueries({ queryKey: ['providers'] })
      const clis = (list ?? []).filter((p) => p.kind === 'cli')
      const found = clis.filter((p) => p.installed).length
      toast.success('Detection finished', { description: `${found} of ${clis.length} CLIs found on this PC` })
    },
    onError: (e: Error) => toast.error('Detection failed', { description: e.message }),
  })

  const totals = usage.data?.totals

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="AI studio"
        title="AI Hub"
        subtitle="Connect Claude, OpenAI / Codex, DeepSeek, Gemini and local models - by API key or through the CLIs you already pay for - plus image generators and AI agents."
        actions={
          <>
            <Button variant="secondary" icon={<Terminal className="size-4" />} loading={detect.isPending} onClick={() => detect.mutate()}>
              Re-detect
            </Button>
            <Link to="/arena">
              <Button variant="secondary" icon={<Swords className="size-4" />}>
                Model arena
              </Button>
            </Link>
          </>
        }
      />

      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <Kpi
          icon={<Bot />}
          label="Text models connected"
          value={readyText.length}
          total={groups.text.length}
          loading={q.isLoading}
          sub={readyText.length ? readyText.map((p) => p.name.replace(/ \((API|CLI|local)\)$/, '')).join(' · ') : 'None yet - add a key or a CLI'}
          onClick={() => setTab('text')}
          active={tab === 'text'}
        />
        <Kpi
          icon={<Terminal />}
          label="CLIs ready"
          value={readyCli.length}
          total={groups.cli.length}
          loading={q.isLoading}
          sub={`${groups.cli.filter((p) => p.installed).length} installed · subscription billing`}
          onClick={() => setTab('cli')}
          active={tab === 'cli'}
        />
        <Kpi
          icon={<ImagePlus />}
          label="Image generators ready"
          value={readyImage.length}
          total={groups.image.length}
          loading={q.isLoading}
          sub={readyImage.length ? readyImage.map((p) => p.name).join(' · ') : 'GPT Image, Nano Banana, ComfyUI'}
          onClick={() => setTab('image')}
          active={tab === 'image'}
        />
        <Kpi
          icon={<Coins />}
          label="AI calls · 30 days"
          value={compact(totals?.calls ?? 0)}
          loading={usage.isLoading}
          sub={totals ? `${usd(totals.costUsd)} estimated · ${compact(totals.errors)} errors` : usage.error ? 'Usage unavailable' : '–'}
          onClick={() => setTab('usage')}
          active={tab === 'usage'}
        />
      </div>

      <Tabs
        value={tab}
        onChange={setTab}
        items={[
          { value: 'text', label: 'Text AI', icon: <KeyRound />, count: q.data ? readyApi.length : undefined },
          { value: 'cli', label: 'CLIs', icon: <Terminal />, count: q.data ? readyCli.length : undefined },
          { value: 'image', label: 'Image & video', icon: <ImagePlus />, count: q.data ? readyImage.length : undefined },
          { value: 'routing', label: 'Routing', icon: <Route /> },
          { value: 'mcp', label: 'AI agents (MCP)', icon: <Plug /> },
          { value: 'usage', label: 'Usage & cost', icon: <Coins /> },
        ]}
      />

      {q.error && (tab === 'text' || tab === 'cli' || tab === 'image' || tab === 'routing') ? (
        <Card>
          <ErrorState error={q.error} onRetry={() => q.refetch()} />
        </Card>
      ) : (
        <div key={tab} className="animate-fade-in">
          {tab === 'text' && (
            <div className="space-y-4">
              <HubSectionHeader
                title="Text AI by API key"
                description="Pay-as-you-go access. Paste a key, pick the default model and test - the studio measures quality, cost and speed of every call."
              />
              <Callout tone="info" icon={<ShieldCheck className="size-4 text-fg-3" />}>
                Keys are stored encrypted in the studio's data folder and never sent back to the browser - only the last characters are shown.
                An empty key field keeps the saved key.
              </Callout>
              {q.isLoading ? (
                <CardsSkeleton n={4} />
              ) : (
                <div className="grid gap-4 lg:grid-cols-2">
                  {groups.api.map((p) => (
                    <ProviderCard key={p.id} provider={p} all={all} />
                  ))}
                </div>
              )}
            </div>
          )}

          {tab === 'cli' && (
            <div className="space-y-4">
              <HubSectionHeader
                title="CLIs - use your existing subscriptions"
                description="Claude Code, Codex and Gemini CLI run headless on this PC with the account you are signed in with. Calls count against your plan's limits instead of API billing."
                actions={
                  <Button variant="secondary" size="sm" icon={<Terminal className="size-3.5" />} loading={detect.isPending} onClick={() => detect.mutate()}>
                    Re-detect
                  </Button>
                }
              />
              <Callout tone="info" icon={<CreditCard className="size-4 text-fg-3" />}>
                No API key and nothing billed per call: Claude Code uses your Claude Pro / Max plan, Codex your ChatGPT plan and Gemini CLI your
                Google account. Install once, sign in once in a terminal, then Re-detect. Usage shows an API-equivalent cost estimate for comparison.
              </Callout>
              {q.isLoading ? (
                <CardsSkeleton n={3} />
              ) : (
                <div className="grid gap-4 lg:grid-cols-2 2xl:grid-cols-3">
                  {groups.cli.map((p) => (
                    <CliCard key={p.id} provider={p} />
                  ))}
                </div>
              )}
            </div>
          )}

          {tab === 'image' && (
            <div className="space-y-4">
              <HubSectionHeader
                title="Image & video generation"
                description="Thumbnail images and short video clips: GPT Image and Nano Banana in the cloud, Codex with your ChatGPT plan, ComfyUI and Asset Studio on this PC."
              />
              <Callout tone="info">
                GPT Image and Nano Banana reuse the <b className="text-fg">OpenAI</b> and <b className="text-fg">Gemini</b> keys from the Text AI tab
                unless you set a separate key here (e.g. to bill images on another account).
              </Callout>
              {q.isLoading ? (
                <CardsSkeleton n={4} />
              ) : (
                <div className="grid gap-4 lg:grid-cols-2">
                  {groups.image.map((p) => (
                    <ProviderCard key={p.id} provider={p} all={all} />
                  ))}
                </div>
              )}
            </div>
          )}

          {tab === 'routing' && (
            <div className="space-y-4">
              <HubSectionHeader
                title="Routing"
                description="Which model writes what by default, which models are compared side by side, who judges, and which generator draws thumbnails."
              />
              {q.isLoading ? <Skeleton className="h-[520px]" /> : <RoutingPanel providers={all} />}
            </div>
          )}

          {tab === 'mcp' && (
            <div className="space-y-4">
              <HubSectionHeader
                title="Connect AI agents to the studio"
                description="Claude Code, Codex, Claude Desktop and Gemini CLI can work inside Kleos Studio through MCP - with your rubric, your data and your review step."
              />
              <McpPanel />
            </div>
          )}

          {tab === 'usage' && (
            <div className="space-y-4">
              <HubSectionHeader title="Usage & cost" />
              <UsagePanel providers={all} />
            </div>
          )}
        </div>
      )}
    </div>
  )
}
