// Greek Radar search builder: niche presets, custom Greek / Greeklish keywords,
// trending charts, subscriber range, depth and filters. Parameters are kept by
// the page (persisted in localStorage) so a past run can be loaded back.
import { useEffect, useMemo, useState } from 'react'
import { Check, Flame, Play, RotateCcw, SlidersHorizontal } from 'lucide-react'
import { cn, compact, num } from '@/lib/format'
import { contentCount } from '@/lib/meta'
import type { DiscoveryParams, Niche } from '@/lib/types'
import { ContentPicker, asContent } from '@/components/domain'
import { Button, Card, CardBody, CardHeader, Input, Segmented, Skeleton, Slider, Switch, TagInput, Tooltip } from '@/components/ui'
import { parseCount, useNiches } from './shared'

export const DEFAULT_PARAMS: DiscoveryParams = {
  keywords: [],
  niches: [],
  includeTrending: true,
  minSubs: 1000,
  maxSubs: 500_000,
  maxChannels: 25,
  videosPerChannel: 8,
  content: 'both',
  minGreekRatio: 0.35,
  activeWithinDays: 90,
}

/** Normalize stored / loaded parameters (Go nil slices, out-of-range values). */
export function normalizeParams(p: Partial<DiscoveryParams> | null | undefined): DiscoveryParams {
  const v = { ...DEFAULT_PARAMS, ...(p ?? {}) }
  return {
    ...v,
    keywords: [...(v.keywords ?? [])],
    niches: [...(v.niches ?? [])],
    includeTrending: Boolean(v.includeTrending),
    minSubs: Math.max(0, Number(v.minSubs) || 0),
    maxSubs: Math.max(0, Number(v.maxSubs) || 0),
    maxChannels: Math.min(100, Math.max(5, Number(v.maxChannels) || 25)),
    videosPerChannel: [5, 8, 12, 20, 30].includes(Number(v.videosPerChannel)) ? Number(v.videosPerChannel) : 8,
    content: asContent(v.content),
    minGreekRatio: Math.min(1, Math.max(0, Number(v.minGreekRatio) || 0)),
    activeWithinDays: [0, 30, 90, 180].includes(Number(v.activeWithinDays)) ? Number(v.activeWithinDays) : 0,
  }
}

/** Same expansion as the backend (discovery.Queries): keywords + niche keywords, deduplicated. */
export function expandQueries(p: DiscoveryParams, niches: Niche[] | undefined): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  const add = (q: string) => {
    const t = q.trim()
    const k = t.toLowerCase()
    if (!t || seen.has(k)) return
    seen.add(k)
    out.push(t)
  }
  for (const k of p.keywords ?? []) add(k)
  const map = new Map((niches ?? []).map((n) => [n.id, n]))
  for (const id of p.niches ?? []) for (const k of map.get(id)?.keywords ?? []) add(k)
  return out
}

const MIN_PRESETS = [0, 1_000, 10_000, 50_000, 100_000, 500_000, 1_000_000]
const MAX_PRESETS = [10_000, 50_000, 100_000, 500_000, 1_000_000, 0]

export function SearchBuilder({
  value,
  onChange,
  onStart,
  starting,
  runningCount,
}: {
  value: DiscoveryParams
  onChange: (p: DiscoveryParams) => void
  onStart: () => void
  starting: boolean
  runningCount: number
}) {
  const nq = useNiches()
  const niches = nq.data ?? []
  const set = <K extends keyof DiscoveryParams>(k: K, v: DiscoveryParams[K]) => onChange({ ...value, [k]: v })
  const queries = useMemo(() => expandQueries(value, nq.data), [value, nq.data])
  const subsInvalid = value.maxSubs > 0 && value.minSubs > 0 && value.maxSubs < value.minSubs
  const nothing = queries.length === 0 && !value.includeTrending
  const disabledReason = nothing
    ? 'Pick at least one niche, add a keyword or include the trending charts'
    : subsInvalid
      ? 'Max subscribers must be higher than min subscribers'
      : undefined
  const selected = new Set(value.niches ?? [])
  const toggleNiche = (id: string) => {
    const next = new Set(selected)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    set('niches', niches.filter((n) => next.has(n.id)).map((n) => n.id))
  }
  const greekPct = Math.round(value.minGreekRatio * 100)

  return (
    <Card className="h-full">
      <CardHeader
        title="New scan"
        subtitle="Choose what to search for. Each keyword is one YouTube search; matching channels are audited one by one."
        icon={<SlidersHorizontal className="size-4" />}
        actions={
          <Button size="sm" variant="ghost" icon={<RotateCcw className="size-3.5" />} onClick={() => onChange(DEFAULT_PARAMS)}>
            Reset
          </Button>
        }
      />
      <CardBody className="space-y-6">
        <div>
          <div className="mb-2 flex items-center justify-between gap-3">
            <div className="text-[12.5px] font-medium text-fg-2">
              Niches <span className="font-normal text-fg-3">· {selected.size} selected</span>
            </div>
            <div className="flex items-center gap-1">
              <Button size="xs" variant="ghost" onClick={() => set('niches', niches.map((n) => n.id))} disabled={!niches.length || selected.size === niches.length}>
                Select all
              </Button>
              <Button size="xs" variant="ghost" onClick={() => set('niches', [])} disabled={!selected.size}>
                Clear
              </Button>
            </div>
          </div>
          {nq.isLoading ? (
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 2xl:grid-cols-4">
              {Array.from({ length: 12 }).map((_, i) => (
                <Skeleton key={i} className="h-[52px] rounded-xl" />
              ))}
            </div>
          ) : niches.length === 0 ? (
            <p className="rounded-xl border border-dashed border-line-strong p-4 text-[13px] text-fg-3">
              Niche presets are not available{nq.isError ? ' (the studio server is not reachable)' : ''}. Add your own keywords below.
            </p>
          ) : (
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 2xl:grid-cols-4" role="group" aria-label="Niches">
              {niches.map((n) => {
                const on = selected.has(n.id)
                const kws = n.keywords ?? []
                return (
                  <Tooltip
                    key={n.id}
                    side="bottom"
                    content={
                      <span className="block">
                        <span className="mb-1 block font-semibold">
                          {kws.length} search keywords
                        </span>
                        <span className="block text-fg-2">{kws.join(' · ')}</span>
                      </span>
                    }
                  >
                    <button
                      type="button"
                      aria-pressed={on}
                      onClick={() => toggleNiche(n.id)}
                      className={cn(
                        'relative flex min-w-0 items-center gap-2.5 rounded-xl border px-2.5 py-2 text-left transition-[background,border-color,box-shadow] duration-150',
                        on
                          ? 'border-accent bg-accent-soft shadow-[0_0_0_1px_var(--accent)_inset]'
                          : 'border-line bg-surface-2 hover:border-line-strong hover:bg-surface-3',
                      )}
                    >
                      <span className="text-[20px] leading-none" aria-hidden>
                        {n.emoji}
                      </span>
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-[13px] font-medium text-fg">{n.label}</span>
                        <span className="block truncate text-[11.5px] text-fg-3">
                          {n.labelEl && n.labelEl.toLowerCase() !== n.label.toLowerCase() ? n.labelEl : `${kws.length} keywords`}
                        </span>
                      </span>
                      <span
                        className={cn(
                          'flex h-5 min-w-5 items-center justify-center rounded-md px-1 text-[10.5px] font-semibold tabular',
                          on ? 'bg-accent text-accent-fg' : 'bg-surface-3 text-fg-3',
                        )}
                      >
                        {on ? <Check className="size-3" strokeWidth={3} /> : kws.length}
                      </span>
                    </button>
                  </Tooltip>
                )
              })}
            </div>
          )}
        </div>

        <div>
          <div className="mb-1.5 text-[12.5px] font-medium text-fg-2">Custom keywords</div>
          <TagInput
            value={value.keywords ?? []}
            onChange={(v) => set('keywords', v)}
            placeholder="Greek or Greeklish, e.g. συνταγές, gameplay ellinika - press Enter"
          />
          <p className="mt-1.5 text-[12px] text-fg-3">Each keyword is searched as-is. Mix Greek and Greeklish to reach creators who title in either.</p>
        </div>

        <div className="grid gap-x-8 gap-y-6 md:grid-cols-2">
          <div className="space-y-2.5">
            <div className="flex items-center justify-between text-[12.5px] font-medium text-fg-2">
              Subscribers
              <span className="font-normal text-fg-3 tabular">
                {value.minSubs > 0 ? compact(value.minSubs) : 'Any'} – {value.maxSubs > 0 ? compact(value.maxSubs) : 'no limit'}
              </span>
            </div>
            <PresetRow
              label="Min"
              presets={MIN_PRESETS}
              value={value.minSubs}
              onChange={(v) => set('minSubs', v)}
              format={(v) => (v ? compact(v) : 'Any')}
            />
            <PresetRow
              label="Max"
              presets={MAX_PRESETS}
              value={value.maxSubs}
              onChange={(v) => set('maxSubs', v)}
              format={(v) => (v ? compact(v) : 'No limit')}
            />
            {subsInvalid && <p className="text-[12px] text-critical-text">Max must be higher than min.</p>}
          </div>

          <div className="space-y-5">
            <div>
              <div className="mb-2 flex items-center justify-between text-[12.5px] font-medium text-fg-2">
                Max channels to audit
                <span className="text-[13px] font-semibold text-fg tabular">{value.maxChannels}</span>
              </div>
              <Slider value={value.maxChannels} onChange={(v) => set('maxChannels', v)} min={5} max={100} step={5} ariaLabel="Max channels" />
            </div>
            <div>
              <div className="mb-2 flex items-center justify-between text-[12.5px] font-medium text-fg-2">
                Min Greek share
                <span className="text-[13px] font-semibold text-fg tabular">{greekPct}%</span>
              </div>
              <Slider value={greekPct} onChange={(v) => set('minGreekRatio', v / 100)} min={0} max={100} step={5} ariaLabel="Minimum Greek share" />
              <p className="mt-1.5 text-[12px] text-fg-3">Share of Greek text in the channel's titles and descriptions.</p>
            </div>
          </div>

          <div>
            <div className="mb-2 text-[12.5px] font-medium text-fg-2">Uploads audited per channel</div>
            <div className="flex flex-wrap items-center gap-2">
              <ContentPicker value={value.content} onChange={(v) => set('content', v)} />
              <Segmented
                value={String(value.videosPerChannel)}
                onChange={(v) => set('videosPerChannel', Number(v))}
                options={['5', '8', '12', '20', '30'].map((v) => ({ value: v, label: v }))}
              />
            </div>
            <p className="mt-1.5 text-[12px] text-fg-3">
              {value.content === 'shorts'
                ? 'Only Shorts are scored. Channels without Shorts get no video score.'
                : value.content === 'videos'
                  ? 'Only long-form videos are scored. Shorts and live streams are skipped.'
                  : 'The newest uploads of both kinds. More uploads = steadier scores, slower scan.'}
            </p>
          </div>

          <div>
            <div className="mb-2 text-[12.5px] font-medium text-fg-2">Active within</div>
            <Segmented
              value={String(value.activeWithinDays)}
              onChange={(v) => set('activeWithinDays', Number(v))}
              options={[
                { value: '0', label: 'Any' },
                { value: '30', label: '30 days' },
                { value: '90', label: '90 days' },
                { value: '180', label: '180 days' },
              ]}
            />
            <p className="mt-1.5 text-[12px] text-fg-3">Skip channels without a recent upload.</p>
          </div>
        </div>

        <Switch
          checked={value.includeTrending}
          onChange={(v) => set('includeTrending', v)}
          label={
            <span className="inline-flex items-center gap-1.5">
              <Flame className="size-4 text-[var(--serious)]" />
              Include Greek trending charts
            </span>
          }
          hint="Adds the channels currently trending in Greece (region GR) to the candidates."
          className="rounded-xl border border-line bg-surface-2 px-3.5 py-3"
        />

        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-line pt-5">
          <div className="text-[12.5px] text-fg-3">
            <span className="font-semibold text-fg tabular">{num(queries.length)}</span> searches
            {value.includeTrending && ' + trending'} · up to <span className="font-semibold text-fg tabular">{value.maxChannels}</span> channels ×{' '}
            {contentCount(value.videosPerChannel, value.content)}
            {runningCount > 0 && <span className="ml-2 text-fg-2">· {runningCount} scan{runningCount === 1 ? '' : 's'} already running</span>}
          </div>
          <Tooltip content={disabledReason}>
            <span>
              <Button
                variant="brand"
                size="lg"
                icon={starting ? undefined : <Play className="size-4 fill-current" />}
                loading={starting}
                disabled={Boolean(disabledReason)}
                onClick={onStart}
              >
                Start scan
              </Button>
            </span>
          </Tooltip>
        </div>
      </CardBody>
    </Card>
  )
}

function PresetRow({
  label,
  presets,
  value,
  onChange,
  format,
}: {
  label: string
  presets: number[]
  value: number
  onChange: (v: number) => void
  format: (v: number) => string
}) {
  const [text, setText] = useState(value ? compact(value) : '')
  const [bad, setBad] = useState(false)
  useEffect(() => {
    setText(value ? compact(value) : '')
    setBad(false)
  }, [value])
  const commit = () => {
    const n = parseCount(text)
    if (Number.isNaN(n)) {
      setBad(true)
      return
    }
    setBad(false)
    if (n !== value) onChange(n)
  }
  return (
    <div className="flex items-center gap-2">
      <span className="w-8 shrink-0 text-[12px] text-fg-3">{label}</span>
      <div className="flex min-w-0 flex-1 flex-wrap gap-1">
        {presets.map((p) => (
          <button
            key={p}
            type="button"
            aria-pressed={value === p}
            onClick={() => onChange(p)}
            className={cn(
              'h-7 rounded-md border px-2 text-[12px] font-medium tabular transition-colors',
              value === p ? 'border-accent bg-accent-soft text-fg' : 'border-line bg-surface-2 text-fg-3 hover:border-line-strong hover:text-fg',
            )}
          >
            {format(p)}
          </button>
        ))}
      </div>
      <Input
        inputSize="sm"
        aria-label={`${label} subscribers`}
        value={text}
        placeholder={label === 'Min' ? 'Any' : 'No limit'}
        onChange={(e) => setText(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => e.key === 'Enter' && commit()}
        className={cn('w-[76px] shrink-0 text-right tabular', bad && 'border-critical')}
      />
    </div>
  )
}
