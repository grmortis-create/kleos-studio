import { Fragment, useEffect, useMemo, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { BookOpenText, CircleCheck, ExternalLink, Lock, Scale, Search, SearchX, SlidersHorizontal, Wrench } from 'lucide-react'
import { api } from '@/lib/api'
import { BAND_LABEL, bandOf, cn, num } from '@/lib/format'
import { useDebounced } from '@/lib/hooks'
import { ALL_ELEMENTS, ELEMENTS, VIDEO_ELEMENTS } from '@/lib/meta'
import type { Element, Impact, Rule } from '@/lib/types'
import { Badge, Button, Card, CardBody, CardHeader, EmptyState, ErrorState, Input, PageHeader, Segmented, Skeleton, Slider } from '@/components/ui'
import { BandBadge, ElementLabel, ScorePill } from '@/components/score'
import { HBarChart } from '@/components/charts'
import { socialApi, type SocialRule } from '@/lib/social'

/** Rules may carry a generic fix text (newer API). */
type RuleX = Rule & { fix?: string }

const curve = (r: number) => Math.round((1 + 9 * Math.pow(Math.max(0, Math.min(1, r)), 1.5)) * 10) / 10

const IMPACT_TONE: Record<Impact, 'critical' | 'warning' | 'neutral'> = { high: 'critical', medium: 'warning', low: 'neutral' }
type ImpactFilter = 'all' | Impact

function escapeRe(s: string) {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

/** Highlights the search term inside a text. */
function Hl({ text, q }: { text: string; q: string }) {
  if (!q || !text) return <>{text}</>
  const parts = text.split(new RegExp(`(${escapeRe(q)})`, 'ig'))
  return (
    <>
      {parts.map((p, i) =>
        i % 2 === 1 ? (
          <mark key={i} className="rounded bg-accent-soft px-0.5 text-fg">
            {p}
          </mark>
        ) : (
          <Fragment key={i}>{p}</Fragment>
        ),
      )}
    </>
  )
}

function host(url: string) {
  try {
    return new URL(url).hostname.replace(/^www\./, '')
  } catch {
    return url
  }
}

/* ------------------------------------------------------------------ */
/* Intro                                                               */
/* ------------------------------------------------------------------ */

function Formula({ children }: { children: ReactNode }) {
  return <div className="rounded-xl border border-line bg-surface-2 px-4 py-3 font-mono text-[13.5px] leading-relaxed text-fg">{children}</div>
}

function IntroCard({ weights, defaults, ruleCount }: { weights: Record<string, number>; defaults: Record<string, number>; ruleCount: number }) {
  const [r, setR] = useState(80)
  const tryScore = curve(r / 100)
  const custom = VIDEO_ELEMENTS.some((e) => Math.abs((weights[e] ?? 0) - (defaults[e] ?? 0)) > 0.001)
  const wsum = VIDEO_ELEMENTS.reduce((s, e) => s + (weights[e] ?? 0), 0) || 1
  const bands: { band: 'good' | 'warning' | 'serious' | 'critical'; range: string }[] = [
    { band: 'good', range: '8.0 – 10' },
    { band: 'warning', range: '6.0 – 7.9' },
    { band: 'serious', range: '4.0 – 5.9' },
    { band: 'critical', range: '1.0 – 3.9' },
  ]
  return (
    <div className="grid grid-cols-12 gap-4">
      <Card className="col-span-12 xl:col-span-8">
        <CardHeader title="How a score is computed" subtitle={`${ruleCount} research-based checks rate every element from 1.0 to 10.0`} icon={<Scale className="size-4" />} />
        <CardBody className="space-y-5">
          <div className="grid gap-5 lg:grid-cols-2">
            <div className="space-y-3">
              <p className="text-[13px] leading-relaxed text-fg-2">
                Each element is rated by weighted checks. A check earns <b className="text-fg">points = weight × ratio</b> (0-1). The share of points
                earned is bent by a curve that keeps excellent work near 10 but separates the middle - many checks reward the absence of a mistake.
              </p>
              <Formula>
                r = earned / possible
                <br />
                score = 1 + 9 × r<sup>1.5</sup> <span className="text-fg-3">(one decimal)</span>
              </Formula>
              <div className="overflow-hidden rounded-xl border border-line">
                <table className="w-full text-[13px]">
                  <thead>
                    <tr className="bg-surface-2 text-[11.5px] text-fg-3">
                      <th className="px-3 py-1.5 text-left font-medium">Points earned (r)</th>
                      <th className="px-3 py-1.5 text-left font-medium">Score</th>
                      <th className="px-3 py-1.5 text-left font-medium">Band</th>
                    </tr>
                  </thead>
                  <tbody>
                    {[0.95, 0.8, 0.6].map((x) => (
                      <tr key={x} className="border-t border-line">
                        <td className="px-3 py-1.5 tabular text-fg-2">{x.toFixed(2)}</td>
                        <td className="px-3 py-1.5">
                          <ScorePill value={curve(x)} size="sm" />
                        </td>
                        <td className="px-3 py-1.5">
                          <BandBadge value={curve(x)} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <div className="rounded-xl border border-dashed border-line-strong px-3 py-2.5">
                <div className="flex items-center justify-between text-[12px] text-fg-3">
                  <span>Try it · r = {(r / 100).toFixed(2)}</span>
                  <span className="flex items-center gap-2">
                    <ScorePill value={tryScore} size="sm" />
                    <span className="text-fg-2">{BAND_LABEL[bandOf(tryScore)]}</span>
                  </span>
                </div>
                <Slider value={r} onChange={setR} min={0} max={100} className="mt-2" ariaLabel="Share of points earned" />
              </div>
            </div>

            <div className="space-y-3">
              <div>
                <div className="mb-1.5 text-[12.5px] font-semibold text-fg">Gates</div>
                <div className="space-y-2">
                  <div className="flex items-start gap-2.5 rounded-xl border border-line bg-surface-2 px-3 py-2.5 text-[13px]">
                    <Lock className="mt-0.5 size-4 shrink-0 text-[color-mix(in_oklab,var(--warning),var(--fg)_25%)]" />
                    <div>
                      <b className="text-fg">1 failing high-impact check</b> caps the element at <b className="text-fg tabular">6.9</b>
                      <div className="text-[12px] text-fg-3">It can never be “Optimized” with a critical flaw.</div>
                    </div>
                  </div>
                  <div className="flex items-start gap-2.5 rounded-xl border border-line bg-surface-2 px-3 py-2.5 text-[13px]">
                    <Lock className="mt-0.5 size-4 shrink-0 text-critical-text" />
                    <div>
                      <b className="text-fg">2 or more</b> cap it at <b className="text-fg tabular">4.9</b>
                      <div className="text-[12px] text-fg-3">“Needs work”, whatever the other checks say.</div>
                    </div>
                  </div>
                </div>
              </div>
              <div>
                <div className="mb-1.5 text-[12.5px] font-semibold text-fg">Bands</div>
                <div className="grid grid-cols-2 gap-2">
                  {bands.map((b) => (
                    <div key={b.band} className="flex items-center gap-2 rounded-lg border border-line px-2.5 py-1.5">
                      <span className="size-2.5 rounded-full" style={{ background: `var(--${b.band})` }} />
                      <span className="text-[12.5px] font-medium text-fg">{BAND_LABEL[b.band]}</span>
                      <span className="ml-auto text-[11.5px] tabular text-fg-3">{b.range}</span>
                    </div>
                  ))}
                </div>
                <div className="mt-1.5 text-[11.5px] text-fg-3">Grades: A+ ≥ 9.5 · A ≥ 8.5 · B ≥ 7 · C ≥ 5.5 · D ≥ 4 · F below.</div>
              </div>
              <div className="space-y-1.5 text-[12.5px] text-fg-2">
                <div className="text-[12.5px] font-semibold text-fg">Overall</div>
                <Formula>
                  <span className="text-[12.5px]">
                    video = Σ(w<sub>e</sub> × score<sub>e</sub>) / Σ w<sub>e</sub>
                    <br />
                    channel = 0.85 × avg(video) + 0.15 × channel
                  </span>
                </Formula>
                <p className="text-[12px] text-fg-3">
                  Weighted mean of the <i>available</i> elements (no tags known, no thumbnail, links on a Short → skipped, weights re-normalized).
                  Info checks weigh 0 and never move a score.
                </p>
              </div>
            </div>
          </div>
        </CardBody>
      </Card>

      <Card className="col-span-12 xl:col-span-4">
        <CardHeader
          title="Element weights"
          subtitle="Share of each element in the overall video score"
          icon={<SlidersHorizontal className="size-4" />}
          actions={custom ? <Badge tone="accent">Custom</Badge> : <Badge>Default</Badge>}
        />
        <CardBody>
          <HBarChart
            data={VIDEO_ELEMENTS.map((e) => ({ label: ELEMENTS[e].label, value: (weights[e] ?? 0) / wsum, color: ELEMENTS[e].color, hint: 'Weight' }))}
            format={(v) => `${Math.round(v * 100)}%`}
            height={170}
          />
          <p className="mt-3 text-[12.5px] leading-relaxed text-fg-3">
            Title and thumbnail weigh most: YouTube judges them together as the packaging that wins the click and the watch time. Tags weigh least
            - YouTube says they play a minimal role in discovery.
          </p>
          <Link to="/settings?tab=scoring" className="mt-3 inline-block">
            <Button size="sm" variant="secondary" icon={<SlidersHorizontal className="size-3.5" />}>
              Change weights
            </Button>
          </Link>
        </CardBody>
      </Card>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Rules                                                               */
/* ------------------------------------------------------------------ */

function RuleCard({ rule, total, q }: { rule: RuleX; total: number; q: string }) {
  const share = total > 0 ? rule.weight / total : 0
  const sources = rule.sources ?? []
  return (
    <article id={`rule-${rule.id}`} className="rounded-xl border border-line bg-surface px-5 py-4 transition-colors hover:border-line-strong">
      <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-1.5">
        <div className="min-w-0">
          <h3 className="text-[14.5px] font-semibold text-fg">
            <Hl text={rule.label} q={q} />
          </h3>
          <div className="mt-0.5 font-mono text-[11.5px] text-fg-3">
            <Hl text={rule.id} q={q} />
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <Badge tone={IMPACT_TONE[rule.impact] ?? 'neutral'}>{rule.impact} impact</Badge>
          <span className="inline-flex h-[22px] items-center rounded-md border border-line bg-surface-2 px-1.5 text-[11.5px] font-medium tabular text-fg-2">
            {rule.weight > 0 ? `${Number(rule.weight.toFixed(1))} pts` : 'info · 0 pts'}
            {share > 0 && <span className="ml-1 text-fg-3">· {Math.round(share * 100)}%</span>}
          </span>
        </div>
      </div>
      {rule.rationale && (
        <p className="mt-2.5 text-[13.5px] leading-relaxed text-fg-2">
          <Hl text={rule.rationale} q={q} />
        </p>
      )}
      <div className={cn('mt-3 grid gap-2.5', rule.fix ? 'md:grid-cols-2' : '')}>
        {rule.pass && (
          <div className="rounded-lg bg-surface-2 px-3 py-2">
            <div className="mb-0.5 flex items-center gap-1.5 text-[11.5px] font-semibold text-fg-3">
              <CircleCheck className="size-3.5 text-good-text" />
              Passes when
            </div>
            <div className="text-[13px] leading-relaxed text-fg-2">
              <Hl text={rule.pass} q={q} />
            </div>
          </div>
        )}
        {rule.fix && (
          <div className="rounded-lg bg-surface-2 px-3 py-2">
            <div className="mb-0.5 flex items-center gap-1.5 text-[11.5px] font-semibold text-fg-3">
              <Wrench className="size-3.5 text-accent" />
              How to fix
            </div>
            <div className="text-[13px] leading-relaxed text-fg-2">
              <Hl text={rule.fix} q={q} />
            </div>
          </div>
        )}
      </div>
      {sources.length > 0 && (
        <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1.5">
          <span className="text-[11.5px] font-medium text-fg-3">Sources</span>
          {sources.map((s, i) => (
            <a
              key={`${s.url}-${i}`}
              href={s.url}
              target="_blank"
              rel="noreferrer"
              className="inline-flex max-w-full items-center gap-1 text-[12.5px] text-fg-2 hover:text-accent hover:underline"
              title={s.url}
            >
              <ExternalLink className="size-3 shrink-0" />
              <span className="truncate">{s.title || host(s.url)}</span>
              {s.title && <span className="shrink-0 text-[11.5px] text-fg-3">· {host(s.url)}</span>}
            </a>
          ))}
        </div>
      )}
    </article>
  )
}

function MethodologySkeleton() {
  return (
    <div className="space-y-5">
      <Skeleton className="h-9 w-72" />
      <div className="grid grid-cols-12 gap-4">
        <Skeleton className="col-span-12 h-[440px] xl:col-span-8" />
        <Skeleton className="col-span-12 h-[440px] xl:col-span-4" />
      </div>
      <div className="grid grid-cols-12 gap-6">
        <Skeleton className="col-span-3 hidden h-64 lg:block" />
        <div className="col-span-12 space-y-3 lg:col-span-9">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="h-36" />
          ))}
        </div>
      </div>
    </div>
  )
}


const IMPACT_TONE_SOCIAL: Record<string, 'critical' | 'warning' | 'neutral'> = { high: 'critical', medium: 'warning', low: 'neutral' }

/** Instagram and TikTok rubric (internal/social), grouped by platform. */
function SocialRules() {
  const q = useQuery({ queryKey: ['social-methodology'], queryFn: socialApi.methodology, staleTime: 5 * 60_000 })
  const [platform, setPlatform] = useState<'instagram' | 'tiktok'>('instagram')
  const rules = (q.data?.rules ?? []).filter((r: SocialRule) => r.platform === platform || r.platform === 'both')
  if (!q.data) return null
  return (
    <Card>
      <CardHeader
        title="Instagram & TikTok rules"
        subtitle={`${q.data.rules.length} research-based checks on the same 1-10 scale: profile, links, captions, hashtags, format, cadence, engagement and cross-platform consistency`}
        icon={<BookOpenText className="size-4" />}
        actions={
          <Segmented
            size="sm"
            value={platform}
            onChange={setPlatform}
            options={[
              { value: 'instagram', label: 'Instagram' },
              { value: 'tiktok', label: 'TikTok' },
            ]}
          />
        }
      />
      <CardBody className="space-y-2">
        {rules.map((r) => (
          <div key={r.id} className="rounded-xl border border-line bg-surface-2 px-4 py-3">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[13.5px] font-semibold text-fg">{r.label}</span>
              <Badge tone={IMPACT_TONE_SOCIAL[r.impact] ?? 'neutral'}>{r.impact} impact</Badge>
              <span className="font-mono text-[11px] text-fg-3">{r.id}</span>
            </div>
            {r.rationale && <p className="mt-1 text-[12.5px] text-fg-2">{r.rationale}</p>}
            {r.pass && <p className="mt-1 text-[12px] text-fg-3">Passes when: {r.pass}</p>}
            {r.fix && <p className="mt-1 text-[12px] text-fg-2">Fix: {r.fix}</p>}
            {r.sources.length > 0 && (
              <div className="mt-1.5 flex flex-wrap gap-x-3 gap-y-1 text-[11.5px]">
                {r.sources.map((src) => (
                  <a key={src.url} href={src.url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-accent hover:underline">
                    <ExternalLink className="size-3" />
                    {src.title || host(src.url)}
                  </a>
                ))}
              </div>
            )}
          </div>
        ))}
      </CardBody>
    </Card>
  )
}


/** Shorts viral-potential rubric (internal/shorts). */
function ShortsRules() {
  const q = useQuery({ queryKey: ['shorts-methodology'], queryFn: api.shortsMethodology, staleTime: 5 * 60_000 })
  if (!q.data) return null
  const d = q.data
  return (
    <Card id="shorts">
      <CardHeader
        title="Shorts: viral potential"
        subtitle={`${d.rules.length} measured checks per clip (YouTube Shorts, Reels, TikTok) and a ${d.aiQuestions.length}-question AI review. ${d.blend}.`}
        icon={<BookOpenText className="size-4" />}
      />
      <CardBody className="space-y-4">
        <div className="space-y-2">
          {d.rules.map((r) => (
            <div key={r.id} className="rounded-xl border border-line bg-surface-2 px-4 py-3">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-[13.5px] font-semibold text-fg">{r.label}</span>
                <Badge tone={IMPACT_TONE_SOCIAL[r.impact] ?? 'neutral'}>{r.impact} impact</Badge>
                <Badge tone="neutral">{r.element}</Badge>
                {(r.platforms ?? []).length > 0 && <span className="text-[11.5px] text-fg-3">only {(r.platforms ?? []).join(', ')}</span>}
                <span className="font-mono text-[11px] text-fg-3">{r.id}</span>
              </div>
              <p className="mt-1 text-[12px] text-fg-3">Passes when: {r.pass}</p>
              <p className="mt-1 text-[12px] text-fg-2">Fix: {r.fix}</p>
              <div className="mt-1.5 flex flex-wrap gap-x-3 gap-y-1 text-[11.5px]">
                {r.sources.map((src) => (
                  <a key={src.url} href={src.url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-accent hover:underline">
                    <ExternalLink className="size-3" />
                    {src.title || host(src.url)}
                  </a>
                ))}
              </div>
            </div>
          ))}
        </div>
        <div>
          <div className="mb-2 text-[13px] font-semibold text-fg">AI review questions (each 0, 1 or 2)</div>
          <ol className="space-y-1 text-[12.5px] text-fg-2">
            {d.aiQuestions.map((qq) => (
              <li key={qq.id}>
                <span className="font-mono text-[11px] text-fg-3">{qq.id}</span> {qq.text} <span className="text-fg-3">({qq.measures})</span>
              </li>
            ))}
          </ol>
        </div>
      </CardBody>
    </Card>
  )
}

export default function Methodology() {
  const q = useQuery({ queryKey: ['methodology'], queryFn: api.methodology, staleTime: 5 * 60_000 })
  const [search, setSearch] = useState('')
  const [impact, setImpact] = useState<ImpactFilter>('all')
  const term = useDebounced(search.trim(), 150)
  const [active, setActive] = useState<Element>('title')

  const rules = useMemo(() => (q.data?.rules ?? []) as RuleX[], [q.data])
  const totals = useMemo(() => {
    const t: Partial<Record<Element, number>> = {}
    for (const r of rules) t[r.element] = (t[r.element] ?? 0) + (r.weight || 0)
    return t
  }, [rules])

  const filtered = useMemo(() => {
    const s = term.toLowerCase()
    return rules.filter((r) => {
      if (impact !== 'all' && r.impact !== impact) return false
      if (!s) return true
      const hay = [r.id, r.label, r.rationale, r.pass, r.fix ?? '', ...(r.sources ?? []).map((x) => `${x.title} ${x.url}`)].join(' ').toLowerCase()
      return hay.includes(s)
    })
  }, [rules, term, impact])

  const groups = useMemo(
    () => ALL_ELEMENTS.map((e) => ({ element: e, rules: filtered.filter((r) => r.element === e), all: rules.filter((r) => r.element === e).length })),
    [filtered, rules],
  )

  // Highlight the element in view (scroll container is <main>).
  useEffect(() => {
    if (!q.data) return
    const root = document.querySelector('main')
    const obs = new IntersectionObserver(
      (entries) => {
        const vis = entries.filter((e) => e.isIntersecting).sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)
        if (vis[0]) setActive(vis[0].target.getAttribute('data-element') as Element)
      },
      { root, rootMargin: '-10% 0px -70% 0px' },
    )
    document.querySelectorAll('[data-element]').forEach((el) => obs.observe(el))
    return () => obs.disconnect()
  }, [q.data, groups])

  if (q.isLoading) return <MethodologySkeleton />
  if (q.error || !q.data) return <ErrorState error={q.error ?? 'No data'} onRetry={() => q.refetch()} />
  const d = q.data

  const jump = (e: Element) => {
    document.getElementById(`el-${e}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    setActive(e)
  }

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Studio"
        title="Methodology"
        subtitle="How ViewForge rates every title, thumbnail, description, tag and link from 1 to 10 - every rule, its threshold, why it matters and the research behind it."
        actions={<Badge icon={<BookOpenText />}>Scoring v{d.version}</Badge>}
      />

      <IntroCard weights={d.weights ?? {}} defaults={d.defaultWeights ?? {}} ruleCount={rules.length} />

      <div className="grid grid-cols-12 gap-6">
        <aside className="col-span-3 hidden lg:block">
          <nav className="sticky top-0 space-y-1 pt-1" aria-label="Elements">
            <div className="px-2.5 pb-1.5 text-[11px] font-semibold tracking-[0.08em] text-fg-3 uppercase">Elements</div>
            {groups.map((g) => {
              const m = ELEMENTS[g.element]
              const on = active === g.element
              return (
                <button
                  key={g.element}
                  type="button"
                  onClick={() => jump(g.element)}
                  aria-current={on ? 'true' : undefined}
                  className={cn(
                    'flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left transition-colors',
                    on ? 'bg-surface-3' : 'hover:bg-surface-2',
                    g.rules.length === 0 && 'opacity-50',
                  )}
                >
                  <span className="h-4 w-[3px] rounded-full" style={{ background: on ? m.color : 'transparent' }} />
                  <ElementLabel element={g.element} className={cn('flex-1', on && 'text-fg')} />
                  <span className="text-[11.5px] tabular text-fg-3">{g.rules.length === g.all ? g.all : `${g.rules.length}/${g.all}`}</span>
                </button>
              )
            })}
            <div className="mt-4 rounded-xl border border-line bg-surface px-3 py-3 text-[12px] leading-relaxed text-fg-3">
              Points in brackets are the rule's weight inside its element; the % is its share of the element's possible points.
            </div>
          </nav>
        </aside>

        <div className="col-span-12 min-w-0 space-y-6 lg:col-span-9">
          <div className="sticky top-0 z-10 -mx-1 flex flex-wrap items-center gap-3 bg-[color-mix(in_oklab,var(--bg),transparent_10%)] px-1 py-2 backdrop-blur-xl">
            <Input
              icon={<Search />}
              placeholder="Search rules, thresholds, sources…"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              className="min-w-56 flex-1"
              aria-label="Search rules"
            />
            <Segmented<ImpactFilter>
              value={impact}
              onChange={setImpact}
              options={[
                { value: 'all', label: 'All' },
                { value: 'high', label: 'High' },
                { value: 'medium', label: 'Medium' },
                { value: 'low', label: 'Low' },
              ]}
            />
            <span className="text-[12.5px] tabular text-fg-3">
              {num(filtered.length)} of {num(rules.length)} rules
            </span>
          </div>

          {filtered.length === 0 && (
            <Card>
              <EmptyState
                icon={<SearchX />}
                title="No rule matches"
                description="Try another word - search covers labels, thresholds, rationale, fixes and sources."
                action={
                  <Button
                    variant="secondary"
                    onClick={() => {
                      setSearch('')
                      setImpact('all')
                    }}
                  >
                    Clear filters
                  </Button>
                }
              />
            </Card>
          )}

          {groups
            .filter((g) => g.rules.length > 0)
            .map((g) => {
              const m = ELEMENTS[g.element]
              const w = g.element === 'channel' ? null : (d.weights as Record<string, number> | undefined)?.[g.element]
              const wsum = VIDEO_ELEMENTS.reduce((s, e) => s + ((d.weights as Record<string, number> | undefined)?.[e] ?? 0), 0) || 1
              return (
                <section key={g.element} id={`el-${g.element}`} data-element={g.element} className="scroll-mt-16 space-y-3">
                  <div className="flex flex-wrap items-end justify-between gap-3 border-b border-line pb-2.5">
                    <div className="flex items-center gap-3">
                      <span className="flex size-9 items-center justify-center rounded-xl" style={{ background: `color-mix(in oklab, ${m.color}, transparent 82%)` }}>
                        <m.icon className="size-[18px]" style={{ color: m.color }} />
                      </span>
                      <div>
                        <h2 className="text-[17px] font-semibold text-fg">{m.label}</h2>
                        <div className="text-[12.5px] text-fg-3">{m.hint}</div>
                      </div>
                    </div>
                    <div className="flex items-center gap-2 text-[12px] text-fg-3">
                      <span className="tabular">{g.rules.length} rules</span>
                      <span>·</span>
                      <span className="tabular">{Number((totals[g.element] ?? 0).toFixed(1))} possible points</span>
                      <span>·</span>
                      <span className="font-medium text-fg-2">
                        {w !== null && w !== undefined ? `${Math.round((w / wsum) * 100)}% of the video score` : '15% of the channel score'}
                      </span>
                    </div>
                  </div>
                  <div className="space-y-3">
                    {g.rules.map((r) => (
                      <RuleCard key={r.id} rule={r} total={totals[g.element] ?? 0} q={term} />
                    ))}
                  </div>
                </section>
              )
            })}
        </div>
      </div>
      <ShortsRules />
      <SocialRules />
    </div>
  )
}
