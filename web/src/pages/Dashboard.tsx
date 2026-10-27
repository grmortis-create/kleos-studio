import { useMemo, useState, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import {
  ArrowRight,
  Bot,
  CircleAlert,
  Flame,
  Kanban,
  Plus,
  Radar,
  Rocket,
  Sparkles,
  TrendingUp,
  Users,
  Video as VideoIcon,
  Wand2,
} from 'lucide-react'
import { api } from '@/lib/api'
import { ago, compact, date, num, plural, usd } from '@/lib/format'
import { ALL_ELEMENTS, ELEMENTS, PIPELINE, providerColor } from '@/lib/meta'
import type { Dashboard as DashboardData } from '@/lib/types'
import { Avatar, Badge, Button, Card, CardBody, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '@/components/ui'
import { BandBadge, Delta, ElementRow, ElementStrip, ScorePill, ScoreRing } from '@/components/score'
import { DistributionChart, ElementRadar, HBarChart, Sparkline, StackedColumns, TrendChart, type Series } from '@/components/charts'
import { AddCreatorDialog } from '@/components/domain'

function greeting() {
  const h = new Date().getHours()
  if (h < 12) return 'Good morning'
  if (h < 18) return 'Good afternoon'
  return 'Good evening'
}

function Kpi({ icon, label, value, sub, to }: { icon: ReactNode; label: string; value: ReactNode; sub?: ReactNode; to?: string }) {
  const body = (
    <Card className="group h-full p-4 transition-colors hover:border-line-strong">
      <div className="flex items-center justify-between">
        <span className="text-[12.5px] font-medium text-fg-3">{label}</span>
        <span className="text-fg-3 transition-colors group-hover:text-fg-2 [&>svg]:size-4">{icon}</span>
      </div>
      <div className="mt-2 text-[26px] leading-none font-semibold tracking-tight text-fg">{value}</div>
      {sub && <div className="mt-2 text-[12px] text-fg-3">{sub}</div>}
    </Card>
  )
  return to ? <Link to={to}>{body}</Link> : body
}

function Onboarding({ onAdd }: { onAdd: () => void }) {
  const steps = [
    { icon: <Plus />, title: 'Add your creators', text: 'Paste a channel link. The studio audits titles, thumbnails, descriptions, tags and links in seconds.', action: <Button variant="brand" onClick={onAdd} icon={<Plus className="size-4" />}>Add a creator</Button> },
    { icon: <Radar />, title: 'Find Greek creators', text: 'Greek Radar scans YouTube for Greek channels with weak packaging and ranks them as leads.', action: <Link to="/radar"><Button variant="secondary" icon={<Radar className="size-4" />}>Open Greek Radar</Button></Link> },
    { icon: <Bot />, title: 'Connect your AIs', text: 'Claude, OpenAI / Codex, DeepSeek, Gemini - by API key or through their CLIs - plus image models.', action: <Link to="/ai"><Button variant="secondary" icon={<Bot className="size-4" />}>Open AI Hub</Button></Link> },
  ]
  return (
    <Card className="relative overflow-hidden p-8">
      <div className="pointer-events-none absolute -top-24 -right-24 size-80 rounded-full opacity-25 blur-3xl brand-bg" />
      <div className="relative max-w-2xl">
        <Badge tone="accent" icon={<Rocket />}>Welcome to Kleos Studio</Badge>
        <h2 className="mt-3 text-[24px] font-semibold tracking-tight text-fg">Make every Greek creator's packaging world-class.</h2>
        <p className="mt-2 text-[14px] text-fg-2">
          Rate every title, thumbnail, description, tag and social link from 1 to 10 with research-based rules, then let your AI models fix
          them - and find new clients who need it.
        </p>
      </div>
      <div className="relative mt-7 grid gap-4 md:grid-cols-3">
        {steps.map((s, i) => (
          <div key={s.title} className="rounded-xl border border-line bg-surface-2 p-5">
            <div className="flex items-center gap-2 text-[12px] font-semibold text-fg-3">
              <span className="flex size-6 items-center justify-center rounded-md bg-surface-3 text-fg-2 [&>svg]:size-3.5">{s.icon}</span>
              Step {i + 1}
            </div>
            <div className="mt-3 text-[15px] font-semibold text-fg">{s.title}</div>
            <p className="mt-1 mb-4 text-[13px] text-fg-3">{s.text}</p>
            {s.action}
          </div>
        ))}
      </div>
    </Card>
  )
}

function DashboardSkeleton() {
  return (
    <div className="space-y-5">
      <Skeleton className="h-9 w-80" />
      <div className="grid grid-cols-12 gap-4">
        <Skeleton className="col-span-12 h-56 lg:col-span-5" />
        <div className="col-span-12 grid grid-cols-3 gap-4 lg:col-span-7">
          {Array.from({ length: 6 }).map((_, i) => (
            <Skeleton key={i} className="h-[104px]" />
          ))}
        </div>
      </div>
      <Skeleton className="h-72" />
    </div>
  )
}

export default function Dashboard() {
  const [adding, setAdding] = useState(false)
  const nav = useNavigate()
  const q = useQuery({ queryKey: ['dashboard'], queryFn: api.dashboard, refetchInterval: 60_000 })

  if (q.isLoading) return <DashboardSkeleton />
  if (q.error) return <ErrorState error={q.error} onRetry={() => q.refetch()} />
  const d = q.data as DashboardData
  const k = d.kpis

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow={date(new Date().toISOString(), { weekday: 'long', day: 'numeric', month: 'long' })}
        title={greeting()}
        subtitle={
          k.tracked
            ? `${plural(k.tracked, 'creator')} in your workspace · ${plural(k.videosAnalyzed, 'video')} analyzed · ${plural(k.openIssues, 'open issue')}`
            : 'Your optimization studio is ready.'
        }
        actions={
          <>
            <Link to="/radar">
              <Button variant="secondary" icon={<Radar className="size-4" />}>
                Find Greek creators
              </Button>
            </Link>
            <Button variant="brand" onClick={() => setAdding(true)} icon={<Plus className="size-4" />}>
              Add creator
            </Button>
          </>
        }
      />

      {k.tracked === 0 && <Onboarding onAdd={() => setAdding(true)} />}

      {k.tracked > 0 && (
        <>
          <div className="grid grid-cols-12 gap-4">
            <Card className="col-span-12 flex items-center gap-6 p-6 lg:col-span-5">
              <ScoreRing value={k.avgScore} size={148} stroke={12} />
              <div className="min-w-0 flex-1">
                <div className="text-[12.5px] font-medium text-fg-3">Portfolio optimization</div>
                <div className="mt-1 flex items-center gap-2">
                  <BandBadge value={k.avgScore} className="text-[14px]" />
                  <Delta value={k.avgScoreDelta} />
                  <span className="text-[11.5px] text-fg-3">vs 90 days</span>
                </div>
                <p className="mt-3 text-[13px] text-fg-3">
                  Average of {plural(k.audited, 'audited creator')}. Each element is rated 1-10 by the research-based rubric.
                </p>
                <div className="mt-3">
                  <Sparkline values={d.trend.map((t) => t.value)} width={220} height={36} />
                </div>
              </div>
            </Card>
            <div className="col-span-12 grid grid-cols-2 gap-4 sm:grid-cols-3 lg:col-span-7">
              <Kpi icon={<Users />} label="Creators" value={k.tracked} sub={`${plural(k.clients, 'client')} · ${plural(k.leads, 'lead')}`} to="/creators" />
              <Kpi icon={<VideoIcon />} label="Videos analyzed" value={compact(k.videosAnalyzed)} sub="Across the workspace" />
              <Kpi icon={<CircleAlert />} label="Open issues" value={compact(k.openIssues)} sub="Failing rubric checks" />
              <Kpi icon={<Wand2 />} label="AI suggestions" value={k.pendingSuggestions} sub={`${k.applied30d} applied in 30 days`} />
              <Kpi icon={<Bot />} label="AI calls · 30 days" value={compact(k.aiCalls30d)} sub={`${usd(k.aiCost30d)} estimated`} to="/ai" />
              <Kpi icon={<Kanban />} label="Leads" value={k.leads} sub="Ready for outreach" to="/leads" />
            </div>
          </div>

          <div className="grid grid-cols-12 gap-4">
            <Card className="col-span-12 lg:col-span-8">
              <CardHeader title="Optimization trend" subtitle="Average overall score of your workspace, last 90 days" icon={<TrendingUp className="size-4" />} />
              <CardBody>
                {d.trend.length > 0 ? (
                  <TrendChart
                    data={d.trend}
                    xKey="day"
                    area
                    series={[{ key: 'value', label: 'Average score', color: 'var(--accent)' }]}
                    formatX={(v) => date(v, { day: 'numeric', month: 'short' })}
                    height={240}
                  />
                ) : (
                  <EmptyState title="No history yet" description="The trend fills in as audits run (the studio re-audits creators automatically every day)." />
                )}
              </CardBody>
            </Card>
            <Card className="col-span-12 lg:col-span-4">
              <CardHeader title="Element balance" subtitle="Workspace average per element" />
              <CardBody>
                <ElementRadar
                  height={250}
                  data={ALL_ELEMENTS.map((e) => ({ element: ELEMENTS[e].label, value: d.elements[e] ?? 0 }))}
                  series={[{ key: 'value', label: 'Average', color: 'var(--accent)' }]}
                />
              </CardBody>
            </Card>
          </div>

          <div className="grid grid-cols-12 gap-4">
            <Card className="col-span-12 lg:col-span-4">
              <CardHeader title="Score distribution" subtitle="All analyzed videos, by overall score" />
              <CardBody>
                <DistributionChart buckets={d.distribution} />
                <div className="mt-3 space-y-0.5">
                  {ALL_ELEMENTS.slice(0, 5).map((e) => (
                    <ElementRow key={e} element={e} value={d.elements[e] ?? 0} />
                  ))}
                </div>
              </CardBody>
            </Card>
            <Card className="col-span-12 lg:col-span-8">
              <CardHeader
                title="Biggest problems across the workspace"
                subtitle="Rubric checks that fail most often, weighted by impact"
                icon={<Flame className="size-4" />}
              />
              <CardBody className="space-y-2">
                {d.topIssues.length === 0 && <p className="text-[13px] text-fg-3">No recurring issues. Excellent.</p>}
                {d.topIssues.map((is) => {
                  const share = is.total ? is.count / is.total : 0
                  const m = ELEMENTS[is.element] ?? ELEMENTS.title
                  return (
                    <div key={is.checkId} className="grid grid-cols-[1fr_auto] items-center gap-4 rounded-xl border border-line bg-surface-2 px-4 py-3">
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <span className="size-2 rounded-full" style={{ background: m.color }} />
                          <span className="text-[11.5px] font-medium text-fg-3">{m.label}</span>
                          <Badge tone={is.impact === 'high' ? 'critical' : is.impact === 'medium' ? 'warning' : 'neutral'}>{is.impact} impact</Badge>
                        </div>
                        <div className="mt-1 truncate text-[13.5px] font-medium text-fg">{is.label}</div>
                        {is.fix && <div className="mt-0.5 truncate text-[12.5px] text-fg-3">{is.fix}</div>}
                      </div>
                      <div className="w-36 text-right">
                        <div className="text-[15px] font-semibold tabular text-fg">{Math.round(share * 100)}%</div>
                        <div className="text-[11.5px] text-fg-3">
                          {num(is.count)} videos · {is.creators} creators
                        </div>
                        <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-surface-3">
                          <div className="h-full rounded-full" style={{ width: `${Math.max(4, share * 100)}%`, background: m.color }} />
                        </div>
                      </div>
                    </div>
                  )
                })}
              </CardBody>
            </Card>
          </div>

          <div className="grid grid-cols-12 gap-4">
            <Card className="col-span-12 lg:col-span-6">
              <CardHeader
                title="Needs attention"
                subtitle="Lowest-scoring creators in your workspace"
                actions={
                  <Link to="/creators?sort=overall">
                    <Button size="sm" variant="ghost" iconRight={<ArrowRight className="size-3.5" />}>
                      All creators
                    </Button>
                  </Link>
                }
              />
              <CardBody className="space-y-1">
                {d.needsAttention.map((c) => (
                  <button
                    key={c.id}
                    onClick={() => nav(`/creators/${c.id}`)}
                    className="flex w-full items-center gap-3 rounded-xl px-2 py-2 text-left transition-colors hover:bg-surface-2"
                  >
                    <Avatar src={c.avatarUrl} name={c.title} size={36} />
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-[13.5px] font-medium text-fg">{c.title}</div>
                      <div className="truncate text-[12px] text-fg-3">
                        {compact(c.subscribers)} subs · {c.scores.topIssues?.[0]?.label ?? 'audited ' + ago(c.lastAuditAt)}
                      </div>
                    </div>
                    <ElementStrip
                      className="hidden md:flex"
                      scores={{ title: c.scores.title, thumbnail: c.scores.thumbnail, description: c.scores.description, tags: c.scores.tags, links: c.scores.links }}
                    />
                    <ScorePill value={c.scores.overall} />
                  </button>
                ))}
              </CardBody>
            </Card>
            <Card className="col-span-12 lg:col-span-6">
              <CardHeader
                title="Best opportunities"
                subtitle="Leads with big audiences and weak packaging"
                icon={<Sparkles className="size-4" />}
                actions={
                  <Link to="/leads">
                    <Button size="sm" variant="ghost" iconRight={<ArrowRight className="size-3.5" />}>
                      Pipeline
                    </Button>
                  </Link>
                }
              />
              <CardBody className="space-y-1">
                {d.topOpportunities.length === 0 && (
                  <EmptyState
                    title="No leads yet"
                    description="Run Greek Radar to find Greek creators who need optimization."
                    action={
                      <Link to="/radar">
                        <Button variant="secondary" icon={<Radar className="size-4" />}>
                          Open Greek Radar
                        </Button>
                      </Link>
                    }
                  />
                )}
                {d.topOpportunities.slice(0, 6).map((c) => (
                  <button
                    key={c.id}
                    onClick={() => nav(`/creators/${c.id}`)}
                    className="flex w-full items-center gap-3 rounded-xl px-2 py-2 text-left transition-colors hover:bg-surface-2"
                  >
                    <Avatar src={c.avatarUrl} name={c.title} size={36} />
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-[13.5px] font-medium text-fg">{c.title}</div>
                      <div className="truncate text-[12px] text-fg-3">
                        {compact(c.subscribers)} subs · {c.category || 'uncategorized'}
                      </div>
                    </div>
                    <div className="w-28">
                      <div className="flex justify-between text-[11px] text-fg-3">
                        <span>Opportunity</span>
                        <span className="font-semibold text-fg tabular">{Math.round(c.opportunity)}</span>
                      </div>
                      <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-[color-mix(in_oklab,var(--accent),transparent_82%)]">
                        <div className="h-full rounded-full bg-accent" style={{ width: `${Math.min(100, c.opportunity)}%` }} />
                      </div>
                    </div>
                    <ScorePill value={c.scores.overall} />
                  </button>
                ))}
              </CardBody>
            </Card>
          </div>

          <div className="grid grid-cols-12 gap-4">
            <Card className="col-span-12 md:col-span-6 xl:col-span-4">
              <CardHeader title="Pipeline" subtitle="Creators by status" icon={<Kanban className="size-4" />} />
              <CardBody>
                <HBarChart
                  data={PIPELINE.map((s) => ({ label: s.label, value: d.pipeline[s.key] ?? 0, color: s.color, hint: 'Creators' }))}
                  format={(v) => num(v)}
                />
              </CardBody>
            </Card>
            <AIUsageCard usage={d.aiUsage} />
            <Card className="col-span-12 xl:col-span-4">
              <CardHeader title="Activity" subtitle="Everything the team and the studio did" />
              <CardBody className="max-h-[300px] space-y-3 overflow-y-auto">
                {d.activity.length === 0 && <p className="text-[13px] text-fg-3">Nothing yet.</p>}
                {d.activity.map((a) => (
                  <div key={a.id} className="flex gap-3">
                    <span className="mt-1.5 size-1.5 shrink-0 rounded-full bg-accent" />
                    <div className="min-w-0">
                      <div className="text-[13px] text-fg-2">
                        {a.creatorId ? (
                          <Link to={a.videoId ? `/videos/${a.videoId}` : `/creators/${a.creatorId}`} className="hover:text-fg hover:underline">
                            {a.message}
                          </Link>
                        ) : (
                          a.message
                        )}
                      </div>
                      <div className="text-[11.5px] text-fg-3">
                        {a.user} · {ago(a.at)}
                      </div>
                    </div>
                  </div>
                ))}
              </CardBody>
            </Card>
          </div>

          {d.improvers.length > 0 && (
            <Card>
              <CardHeader title="Most improved · 30 days" subtitle="Score gains after optimizations" icon={<TrendingUp className="size-4" />} />
              <CardBody className="grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
                {d.improvers.map((i) => (
                  <Link key={i.creator.id} to={`/creators/${i.creator.id}`} className="rounded-xl border border-line bg-surface-2 p-3 hover:border-line-strong">
                    <div className="flex items-center gap-2">
                      <Avatar src={i.creator.avatarUrl} name={i.creator.title} size={28} />
                      <span className="truncate text-[13px] font-medium text-fg">{i.creator.title}</span>
                    </div>
                    <div className="mt-2 flex items-center gap-2 text-[13px] tabular">
                      <span className="text-fg-3">{i.from.toFixed(1)}</span>
                      <ArrowRight className="size-3.5 text-fg-3" />
                      <span className="font-semibold text-fg">{i.to.toFixed(1)}</span>
                      <Delta value={i.delta} />
                    </div>
                  </Link>
                ))}
              </CardBody>
            </Card>
          )}
        </>
      )}
      <AddCreatorDialog open={adding} onOpenChange={setAdding} />
    </div>
  )
}

function AIUsageCard({ usage }: { usage: DashboardData['aiUsage'] }) {
  const { data, series } = useMemo(() => {
    const providers = Array.from(new Set(usage.map((u) => u.provider)))
    const byDay = new Map<string, Record<string, number | string>>()
    for (const u of usage) {
      const row = byDay.get(u.day) ?? { day: u.day }
      row[u.provider] = ((row[u.provider] as number) ?? 0) + u.calls
      byDay.set(u.day, row)
    }
    const series: Series[] = providers.map((p) => ({ key: p, label: p, color: providerColor(p) }))
    return { data: [...byDay.values()].sort((a, b) => String(a.day).localeCompare(String(b.day))), series }
  }, [usage])
  return (
    <Card className="col-span-12 md:col-span-6 xl:col-span-4">
      <CardHeader title="AI usage" subtitle="Calls per day by provider · 30 days" icon={<Bot className="size-4" />} />
      <CardBody>
        {data.length ? (
          <StackedColumns data={data} xKey="day" series={series} height={210} formatX={(v) => date(v, { day: 'numeric', month: 'short' })} />
        ) : (
          <EmptyState
            title="No AI calls yet"
            description="Connect a model in AI Hub and generate your first optimization."
            action={
              <Link to="/ai">
                <Button size="sm" variant="secondary">
                  Open AI Hub
                </Button>
              </Link>
            }
          />
        )}
      </CardBody>
    </Card>
  )
}
