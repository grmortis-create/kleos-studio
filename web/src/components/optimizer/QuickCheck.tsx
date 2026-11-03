// 1-click check: one AI run gives 3 titles and 3 complete descriptions (with
// the official links) and a tag set, each scored with the rubric. ViewForge
// pre-selects the option most like what the agency picked before, so most of
// the time "Use selected" is the only other click.
import { useEffect, useMemo, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Check, ChevronDown, GraduationCap, Zap } from 'lucide-react'
import { api } from '@/lib/api'
import { cn } from '@/lib/format'
import { trackJob } from '@/lib/live'
import type { AITarget, Suggestion } from '@/lib/types'
import { Badge, Button, Switch, Tooltip } from '@/components/ui'
import { ScorePill } from '@/components/score'
import { newestFirst } from '@/components/creative/shared'
import { useOptimizer } from './context'
import { agreementAllows } from '@/components/creator/AgreementDialog'

type Option = { text: string; angle?: string; why?: string; score: number }

/** The option the agency would pick: the angle it picked most, then the score. */
function predict(options: Option[], angles?: Record<string, number>): { index: number; learned: boolean } {
  if (!options.length) return { index: -1, learned: false }
  let best = 0
  let bestCount = -1
  options.forEach((o, i) => {
    const n = angles?.[(o.angle ?? '').toLowerCase()] ?? 0
    if (n > bestCount || (n === bestCount && o.score > options[best].score)) {
      best = i
      bestCount = n
    }
  })
  return { index: best, learned: bestCount > 0 }
}

export function QuickCheck({ targets }: { targets: AITarget[] }) {
  const { video, detail, setField, setTab } = useOptimizer()
  const qc = useQueryClient()
  const [jobId, setJobId] = useState<string | null>(null)
  const [starting, setStarting] = useState(false)
  const latest: Suggestion | undefined = useMemo(
    () => newestFirst((detail.suggestions ?? []).filter((s) => s.task === 'quick'))[0],
    [detail.suggestions],
  )
  const taste = useQuery({
    queryKey: ['taste', video.creatorId],
    queryFn: () => api.aiTaste(video.creatorId),
    staleTime: 60_000,
  })
  const titles: Option[] = latest?.content.titles ?? []
  const descs: Option[] = latest?.content.descriptions ?? []
  const tags = latest?.content.tags ?? []
  const [pickT, setPickT] = useState(-1)
  const [pickD, setPickD] = useState(-1)
  const [withTags, setWithTags] = useState(true)
  const [open, setOpen] = useState<number | null>(null)
  const predT = predict(titles, taste.data?.titleAngles)
  const predD = predict(descs, taste.data?.descAngles)

  // A new answer: pre-select the likely picks.
  useEffect(() => {
    setPickT(predT.index)
    setPickD(predD.index)
    setOpen(null)
  }, [latest?.id, taste.data]) // eslint-disable-line react-hooks/exhaustive-deps

  const run = async () => {
    setStarting(true)
    try {
      const job = await api.generate({
        task: 'quick',
        videoId: video.id,
        creatorId: video.creatorId || undefined,
        targets: targets.length ? targets.slice(0, 1) : undefined,
      })
      setJobId(job.id)
      trackJob(job, {
        success: '3 titles and 3 descriptions ready',
        onDone: () => {
          setJobId(null)
          qc.invalidateQueries({ queryKey: ['video', video.id] })
        },
      })
    } catch (e) {
      toast.error('Could not start the check', { description: (e as Error).message })
    } finally {
      setStarting(false)
    }
  }

  const agreement = detail.creator?.agreement
  const use = () => {
    if (!latest) return
    const moved: string[] = []
    const skipped: string[] = []
    if (titles[pickT] && !agreementAllows(agreement, 'title')) skipped.push('title')
    else if (titles[pickT]) {
      setField('title', titles[pickT].text, latest.id)
      moved.push('title')
    }
    if (descs[pickD] && !agreementAllows(agreement, 'description')) skipped.push('description')
    else if (descs[pickD]) {
      setField('description', descs[pickD].text, latest.id)
      moved.push('description')
    }
    if (withTags && tags.length && !agreementAllows(agreement, 'tags')) skipped.push('tags')
    else if (withTags && tags.length) {
      setField('tags', [...tags], latest.id)
      moved.push('tags')
    }
    setTab(moved.includes('title') ? 'title' : moved.includes('description') ? 'description' : 'tags')
    toast.success(moved.length ? `Moved to the draft: ${moved.join(', ')}` : 'Nothing moved', {
      description: skipped.length
        ? `Not in the agreement with ${detail.creator?.title ?? 'this creator'}: ${skipped.join(', ')}. Copy them from the card to send them to the creator.`
        : 'Check it, then click Publish to YouTube in the bar at the bottom.',
    })
  }

  const picks = taste.data?.picks ?? 0
  const running = !!jobId || starting

  return (
    <div className="space-y-3 border-b border-line px-4 py-4">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex items-center gap-1.5 text-[13.5px] font-semibold text-fg">
            <Zap className="size-4 text-accent" />
            1-click check
          </div>
          <p className="text-[11.5px] text-fg-3">
            3 titles and 3 descriptions with the right links, scored.{' '}
            {picks > 0 ? (
              <span className="inline-flex items-center gap-1">
                <GraduationCap className="size-3.5" />
                Learned from {picks} earlier pick{picks === 1 ? '' : 's'}
                {taste.data && taste.data.ownPicks < picks ? ' (some on other channels)' : ''}.
              </span>
            ) : (
              'ViewForge learns from what you publish.'
            )}
          </p>
        </div>
        <Button size="sm" variant={latest ? 'secondary' : 'brand'} loading={running} onClick={run} icon={<Zap className="size-3.5" />}>
          {running ? 'Checking…' : latest ? 'Run again' : 'Run'}
        </Button>
      </div>

      {latest && (
        <div className="space-y-3">
          <OptionGroup
            label="Title"
            options={titles}
            pick={pickT}
            setPick={setPickT}
            predicted={predT}
            render={(o) => <span className="text-[13px] font-medium text-fg">{o.text}</span>}
          />
          <OptionGroup
            label="Description"
            options={descs}
            pick={pickD}
            setPick={setPickD}
            predicted={predD}
            render={(o, i) => (
              <span className="block">
                <span className={cn('block text-[12.5px] whitespace-pre-line text-fg-2', open !== i && 'line-clamp-3')}>{o.text}</span>
                <button
                  type="button"
                  className="mt-1 inline-flex items-center gap-1 text-[11.5px] font-medium text-fg-3 hover:text-fg"
                  onClick={(e) => {
                    e.stopPropagation()
                    setOpen(open === i ? null : i)
                  }}
                >
                  <ChevronDown className={cn('size-3.5 transition-transform', open === i && 'rotate-180')} />
                  {open === i ? 'Less' : 'Read all'}
                </button>
              </span>
            )}
          />
          {tags.length > 0 && (
            <Switch
              checked={withTags}
              onChange={setWithTags}
              label={`Also use the tags (${tags.length})`}
              hint={tags.slice(0, 6).join(', ') + (tags.length > 6 ? '…' : '')}
            />
          )}
          <Button className="w-full" variant="brand" icon={<Check className="size-4" />} disabled={pickT < 0 && pickD < 0} onClick={use}>
            Use selected
          </Button>
        </div>
      )}
    </div>
  )
}

function OptionGroup({
  label,
  options,
  pick,
  setPick,
  predicted,
  render,
}: {
  label: string
  options: Option[]
  pick: number
  setPick: (i: number) => void
  predicted: { index: number; learned: boolean }
  render: (o: Option, i: number) => React.ReactNode
}) {
  if (!options.length) return null
  return (
    <div role="radiogroup" aria-label={label} className="space-y-1.5">
      <div className="text-[11px] font-semibold tracking-[0.06em] text-fg-3 uppercase">{label}</div>
      {options.map((o, i) => (
        <div
          key={i}
          role="radio"
          aria-checked={pick === i}
          tabIndex={0}
          onClick={() => setPick(pick === i ? -1 : i)}
          onKeyDown={(e) => (e.key === 'Enter' || e.key === ' ') && setPick(i)}
          className={cn(
            'flex cursor-pointer gap-2.5 rounded-xl border p-2.5 transition-colors outline-none focus-visible:ring-2 focus-visible:ring-accent/40',
            pick === i ? 'border-accent bg-accent-soft' : 'border-line bg-surface-2 hover:border-line-strong',
          )}
        >
          <span
            className={cn(
              'mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-full border',
              pick === i ? 'border-accent bg-accent text-accent-fg' : 'border-line-strong',
            )}
          >
            {pick === i && <Check className="size-3" />}
          </span>
          <span className="min-w-0 flex-1 space-y-1">
            {render(o, i)}
            <span className="flex flex-wrap items-center gap-1.5">
              <ScorePill value={o.score} size="sm" />
              {o.angle && <Badge tone="neutral">{o.angle}</Badge>}
              {predicted.learned && predicted.index === i && <Badge tone="accent">Your usual pick</Badge>}
              {o.why && (
                <Tooltip content={o.why}>
                  <span className="text-[11px] text-fg-3 underline decoration-dotted">why</span>
                </Tooltip>
              )}
            </span>
          </span>
        </div>
      ))}
    </div>
  )
}
