// Scoring: element weights as percentages that always sum to 100 %, reset to
// defaults, save, then optionally re-score every tracked creator.
import { ThumbReviewSettings } from './ThumbReviewSettings'
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { BookOpenText, RefreshCw, RotateCcw } from 'lucide-react'
import { api } from '@/lib/api'
import { cn } from '@/lib/format'
import { ELEMENTS, VIDEO_ELEMENTS } from '@/lib/meta'
import type { Settings, VideoElement } from '@/lib/types'
import { Button, Card, Progress, Skeleton, Slider } from '@/components/ui'
import { ElementLabel, ScorePill } from '@/components/score'
import { Callout, FormCard, SaveBar, SettingsSection, useIsAdmin, useSettingsForm } from './shared'

type Pct = Record<VideoElement, number>
type Weights = Settings['weights']

/** Integer percentages (largest remainder) that sum to exactly `total`. */
function apportion(values: number[], total: number): number[] {
  const sum = values.reduce((s, v) => s + Math.max(0, v), 0)
  const raw = values.map((v) => (sum > 0 ? (Math.max(0, v) / sum) * total : total / values.length))
  const floor = raw.map(Math.floor)
  let left = total - floor.reduce((s, v) => s + v, 0)
  const order = raw.map((v, i) => [v - Math.floor(v), i] as const).sort((a, b) => b[0] - a[0])
  for (const [, i] of order) {
    if (left <= 0) break
    floor[i]++
    left--
  }
  return floor
}

const toPct = (w: Weights | undefined): Pct => {
  const vals = apportion(VIDEO_ELEMENTS.map((e) => w?.[e] ?? 0), 100)
  return Object.fromEntries(VIDEO_ELEMENTS.map((e, i) => [e, vals[i]])) as Pct
}
const fromPct = (p: Pct): Weights => ({ title: p.title / 100, thumbnail: p.thumbnail / 100, description: p.description / 100, tags: p.tags / 100, links: p.links / 100 })

/** Set one element and scale the others proportionally so the total stays 100. */
function rebalance(cur: Pct, key: VideoElement, value: number): Pct {
  const v = Math.max(0, Math.min(100, Math.round(value)))
  const others = VIDEO_ELEMENTS.filter((e) => e !== key)
  const vals = apportion(
    others.map((e) => cur[e]),
    100 - v,
  )
  const next = { ...cur, [key]: v }
  others.forEach((e, i) => (next[e] = vals[i]))
  return next
}

// A sample video to show the effect of the weights.
const SAMPLE: Pct = { title: 8.2, thumbnail: 5.1, description: 6.4, tags: 9.0, links: 3.0 }
const overall = (p: Pct) => {
  const s = VIDEO_ELEMENTS.reduce((acc, e) => acc + p[e], 0) || 1
  return VIDEO_ELEMENTS.reduce((acc, e) => acc + SAMPLE[e] * p[e], 0) / s
}

function RescoreAll() {
  const qc = useQueryClient()
  const [state, setState] = useState<{ running: boolean; done: number; total: number; errors: number; finished: boolean }>({
    running: false,
    done: 0,
    total: 0,
    errors: 0,
    finished: false,
  })
  const run = async () => {
    let list: { id: number }[] = []
    try {
      list = (await api.creators({ tracked: true })) ?? []
    } catch (e) {
      toast.error('Could not load creators', { description: e instanceof Error ? e.message : String(e) })
      return
    }
    if (!list.length) {
      toast.info('No tracked creators to re-score yet')
      return
    }
    setState({ running: true, done: 0, total: list.length, errors: 0, finished: false })
    let done = 0
    let errors = 0
    let i = 0
    const worker = async () => {
      while (i < list.length) {
        const c = list[i++]
        try {
          await api.rescoreCreator(c.id)
        } catch {
          errors++
        }
        done++
        setState((s) => ({ ...s, done, errors }))
      }
    }
    await Promise.all([worker(), worker()])
    setState({ running: false, done, total: list.length, errors, finished: true })
    qc.invalidateQueries({ queryKey: ['creators'] })
    qc.invalidateQueries({ queryKey: ['creator'] })
    qc.invalidateQueries({ queryKey: ['creator-videos'] })
    qc.invalidateQueries({ queryKey: ['dashboard'] })
    qc.invalidateQueries({ queryKey: ['leads'] })
    qc.invalidateQueries({ queryKey: ['video'] })
    if (errors) toast.warning(`Re-scored ${done - errors} of ${list.length} creators`, { description: `${errors} failed - try again later.` })
    else toast.success(`Re-scored ${done} creators with the new weights`)
  }
  return (
    <div className="space-y-2.5">
      <div className="flex flex-wrap items-center gap-3">
        <Button variant="primary" icon={<RefreshCw className={cn('size-4', state.running && 'animate-spin')} />} disabled={state.running} onClick={run}>
          {state.running ? 'Re-scoring…' : 'Re-score all creators'}
        </Button>
        {(state.running || state.finished) && (
          <span className="text-[12.5px] text-fg-3 tabular">
            {state.done} / {state.total}
            {state.errors ? ` · ${state.errors} failed` : ''}
          </span>
        )}
      </div>
      {(state.running || state.finished) && <Progress value={state.total ? state.done / state.total : 0} color={state.errors ? 'var(--warning)' : undefined} />}
    </div>
  )
}

export function ScoringTab() {
  const f = useSettingsForm(['weights'] as const)
  const admin = useIsAdmin()
  const meth = useQuery({ queryKey: ['methodology'], queryFn: api.methodology, staleTime: 5 * 60_000 })
  const [saved, setSaved] = useState(false)
  const pct = useMemo(() => toPct(f.draft?.weights), [f.draft?.weights])
  const base = useMemo(() => toPct(f.settings?.weights), [f.settings?.weights])
  const defaults = useMemo(() => toPct(meth.data?.defaultWeights), [meth.data?.defaultWeights])

  if (!f.draft) return <Skeleton className="h-[520px]" />
  const isDefault = meth.data ? VIDEO_ELEMENTS.every((e) => pct[e] === defaults[e]) : true

  const setPct = (p: Pct) => f.set({ weights: fromPct(p) })

  return (
    <div className="space-y-8">
      <SettingsSection
        title="Element weights"
        description={
          <>
            <p>How much each element counts in a video's overall score. The weights always add up to 100 % - moving one slider rebalances the others.</p>
            <p>
              Unavailable elements (e.g. tags that YouTube hides) are skipped and the rest re-normalized. See the{' '}
              <Link to="/methodology" className="font-medium text-accent hover:underline">
                methodology
              </Link>{' '}
              for every rule.
            </p>
          </>
        }
        aside={
          <Card className="p-4">
            <div className="text-[11.5px] font-semibold tracking-[0.06em] text-fg-3 uppercase">Example video</div>
            <div className="mt-2 space-y-1">
              {VIDEO_ELEMENTS.map((e) => (
                <div key={e} className="flex items-center justify-between text-[12.5px]">
                  <ElementLabel element={e} short />
                  <span className="tabular text-fg-2">{SAMPLE[e].toFixed(1)}</span>
                </div>
              ))}
            </div>
            <div className="mt-3 flex items-center justify-between border-t border-line pt-2.5 text-[12.5px]">
              <span className="text-fg-3">Overall</span>
              <span className="flex items-center gap-2">
                {f.dirty && <span className="text-fg-3 tabular line-through">{overall(base).toFixed(1)}</span>}
                <ScorePill value={overall(pct)} size="sm" />
              </span>
            </div>
          </Card>
        }
      >
        <FormCard>
          {/* 100 % bar */}
          <div>
            <div className="flex h-3 overflow-hidden rounded-full bg-surface-3" aria-hidden>
              {VIDEO_ELEMENTS.map((e) => (
                <div key={e} className="h-full transition-[width] duration-200" style={{ width: `${pct[e]}%`, background: ELEMENTS[e].color }} />
              ))}
            </div>
            <div className="mt-1.5 flex justify-between text-[11.5px] text-fg-3">
              <span>0 %</span>
              <span className="font-medium text-fg-2 tabular">Total {VIDEO_ELEMENTS.reduce((s, e) => s + pct[e], 0)} %</span>
              <span>100 %</span>
            </div>
          </div>

          <div className="space-y-4">
            {VIDEO_ELEMENTS.map((e) => {
              const delta = pct[e] - defaults[e]
              return (
                <div key={e} className="grid grid-cols-[150px_1fr_88px] items-center gap-4">
                  <ElementLabel element={e} />
                  <Slider value={pct[e]} onChange={(v) => setPct(rebalance(pct, e, v))} min={0} max={100} ariaLabel={`${ELEMENTS[e].label} weight`} />
                  <div className="text-right">
                    <span className="text-[15px] font-semibold text-fg tabular">{pct[e]} %</span>
                    {meth.data && delta !== 0 && (
                      <div className="text-[11px] text-fg-3 tabular">
                        default {defaults[e]} %
                      </div>
                    )}
                  </div>
                </div>
              )
            })}
          </div>

          <div className="flex flex-wrap items-center gap-2 border-t border-line pt-4">
            <Button
              variant="secondary"
              size="sm"
              icon={<RotateCcw className="size-3.5" />}
              disabled={!admin || !meth.data || isDefault}
              onClick={() => meth.data && setPct(toPct(meth.data.defaultWeights))}
            >
              Reset to defaults
            </Button>
            <Link to="/methodology">
              <Button variant="ghost" size="sm" icon={<BookOpenText className="size-3.5" />}>
                Methodology
              </Button>
            </Link>
            <span className="ml-auto text-[12px] text-fg-3">{isDefault ? 'Research-based defaults' : 'Custom weights'}</span>
          </div>
        </FormCard>
      </SettingsSection>

      <SettingsSection
        title="Re-score"
        description={
          <p>
            Saving new weights does not touch existing scores. Re-score every tracked creator to apply them (no YouTube quota is used - the stored
            data is scored again).
          </p>
        }
      >
        <FormCard>
          {saved && (
            <Callout tone="success" title="New weights saved">
              Re-score now so dashboards, reports and the leaderboard use them.
            </Callout>
          )}
          <RescoreAll />
        </FormCard>
      </SettingsSection>

      <ThumbReviewSettings />

      <SaveBar
        dirty={f.dirty}
        saving={f.saving}
        onReset={f.reset}
        onSave={async () => {
          if (await f.save({}, 'Weights saved')) setSaved(true)
        }}
        label="Save weights"
      />
    </div>
  )
}
