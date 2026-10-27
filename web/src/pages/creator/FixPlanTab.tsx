import { useEffect, useMemo, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { differenceInCalendarDays, parseISO } from 'date-fns'
import { toast } from 'sonner'
import { ArrowRight, Bot, CalendarClock, ChevronDown, ClipboardList, Goal, Save, Sparkles, Target, Undo2 } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn, date } from '@/lib/format'
import { trackJob, useJob } from '@/lib/live'
import { ELEMENTS } from '@/lib/meta'
import type { AITarget, FixGoals, IssueAgg, Suggestion } from '@/lib/types'
import { Badge, Button, Card, CardBody, CardHeader, Checkbox, CopyButton, EmptyState, Field, Input, Segmented, Skeleton, Textarea, Tooltip } from '@/components/ui'
import { ScorePill } from '@/components/score'
import { AITargetPicker, Markdown, ProviderIcon, useDefaultTargets } from '@/components/domain'
import {
  DEFAULT_GOALS,
  ElementTag,
  GOALS,
  IMPACT_TONE,
  IMPACT_WEIGHT,
  JobLine,
  PRIORITY_TONE,
  creatorScores,
  hasAudit,
  list,
} from '@/components/creator/shared'
import { videosForElement, type TabProps } from './common'

const PRIORITY_WEIGHT: Record<FixGoals['priority'], number> = { low: 0, normal: 1, high: 2, urgent: 3 }

function normalizeGoals(g: FixGoals | null | undefined): FixGoals {
  return { ...DEFAULT_GOALS, ...(g ?? {}), priority: g?.priority || 'normal' }
}

function sameGoals(a: FixGoals, b: FixGoals): boolean {
  return (
    GOALS.every((g) => Boolean(a[g.key]) === Boolean(b[g.key])) &&
    a.priority === b.priority &&
    (a.deadline ?? '') === (b.deadline ?? '') &&
    (a.notes ?? '') === (b.notes ?? '')
  )
}

function deadlineInfo(deadline?: string) {
  if (!deadline) return null
  const d = parseISO(deadline)
  if (Number.isNaN(d.getTime())) return null
  const days = differenceInCalendarDays(d, new Date())
  const label = days < 0 ? `${-days} day${days === -1 ? '' : 's'} overdue` : days === 0 ? 'Due today' : `${days} day${days === 1 ? '' : 's'} left`
  return { days, label, tone: days < 0 ? ('critical' as const) : days <= 7 ? ('warning' as const) : ('neutral' as const) }
}

/* ------------------------------------------------------------------ */
/* Goals editor                                                        */
/* ------------------------------------------------------------------ */

function GoalsEditor({ creatorId, goals: serverGoals, scores }: { creatorId: number; goals: FixGoals; scores: ReturnType<typeof creatorScores> }) {
  const qc = useQueryClient()
  const initial = useMemo(() => normalizeGoals(serverGoals), [serverGoals])
  const [goals, setGoals] = useState<FixGoals>(initial)
  const baseline = useRef(initial)
  useEffect(() => {
    setGoals((cur) => (sameGoals(cur, baseline.current) ? initial : cur))
    baseline.current = initial
  }, [initial])
  const dirty = !sameGoals(goals, initial)
  const dl = deadlineInfo(goals.deadline)

  const save = useMutation({
    mutationFn: () => api.patchCreator(creatorId, { goals: { ...goals, deadline: goals.deadline || undefined, notes: goals.notes || undefined } }),
    onSuccess: (res) => {
      if (res) {
        qc.setQueryData(['creator', creatorId], res)
        baseline.current = normalizeGoals(res.goals)
      }
      qc.invalidateQueries({ queryKey: ['creators'] })
      toast.success('Fix goals saved')
    },
    onError: (e: Error) => toast.error('Could not save the goals', { description: e.message }),
  })

  return (
    <Card className="col-span-12 lg:col-span-5">
      <CardHeader title="What we fix for this creator" subtitle="Drives the plan, filters and AI priorities" icon={<Goal className="size-4" />} />
      <CardBody className="space-y-5">
        <div className="grid gap-1.5 sm:grid-cols-2">
          {GOALS.map((g) => {
            const on = Boolean(goals[g.key])
            return (
              <div
                key={g.key}
                className={cn(
                  'flex items-center justify-between gap-2 rounded-xl border px-3 py-2.5 transition-colors',
                  on ? 'border-line-strong bg-surface-2' : 'border-line hover:border-line-strong',
                )}
              >
                <Checkbox
                  checked={on}
                  onChange={(v) => setGoals((cur) => ({ ...cur, [g.key]: v }))}
                  label={
                    <span className="inline-flex items-center gap-2 text-[13px] text-fg">
                      <span className="size-2 rounded-full" style={{ background: ELEMENTS[g.element].color }} />
                      {g.label}
                    </span>
                  }
                />
                <ScorePill value={scores[g.element]} size="sm" />
              </div>
            )
          })}
        </div>

        <Field label="Priority">
          <Segmented<FixGoals['priority']>
            value={goals.priority}
            onChange={(v) => setGoals((cur) => ({ ...cur, priority: v }))}
            options={[
              { value: 'low', label: 'Low' },
              { value: 'normal', label: 'Normal' },
              { value: 'high', label: 'High' },
              { value: 'urgent', label: 'Urgent' },
            ]}
          />
        </Field>

        <Field label="Deadline" right={dl && <Badge tone={dl.tone}>{dl.label}</Badge>}>
          <Input type="date" inputSize="sm" className="w-48" value={goals.deadline ?? ''} onChange={(e) => setGoals((cur) => ({ ...cur, deadline: e.target.value }))} />
        </Field>

        <Field label="Brief" hint="What the creator asked for, constraints, tone. Shared with the AI.">
          <Textarea
            className="min-h-20"
            placeholder="e.g. Keep the humour, no clickbait, focus on the cooking series first."
            value={goals.notes ?? ''}
            onChange={(e) => setGoals((cur) => ({ ...cur, notes: e.target.value }))}
          />
        </Field>

        <div className="flex items-center justify-end gap-2 border-t border-line pt-4">
          {dirty && <span className="mr-auto text-[12px] text-fg-3">Unsaved changes</span>}
          <Button size="sm" variant="ghost" icon={<Undo2 className="size-3.5" />} disabled={!dirty} onClick={() => setGoals(initial)}>
            Reset
          </Button>
          <Button size="sm" variant="primary" icon={<Save className="size-3.5" />} disabled={!dirty} loading={save.isPending} onClick={() => save.mutate()}>
            Save goals
          </Button>
        </div>
      </CardBody>
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* Action plan                                                         */
/* ------------------------------------------------------------------ */

function PlanStep({ n, issue, last, onShow }: { n: number; issue: IssueAgg; last: boolean; onShow: () => void }) {
  const total = issue.total || 0
  const passing = Math.max(0, total - issue.count)
  const share = total ? passing / total : 0
  const color = ELEMENTS[issue.element]?.color ?? 'var(--accent)'
  return (
    <li className={cn('relative flex gap-4', !last && 'pb-5')}>
      {!last && <span className="absolute top-8 bottom-0 left-[13px] w-px bg-[var(--line)]" aria-hidden />}
      <span className="relative z-[1] flex size-7 shrink-0 items-center justify-center rounded-full border border-line-strong bg-surface-2 text-[12px] font-semibold text-fg tabular">
        {n}
      </span>
      <div className="min-w-0 flex-1 pt-0.5">
        <div className="flex flex-wrap items-center gap-2">
          <ElementTag element={issue.element} />
          <Badge tone={IMPACT_TONE[issue.impact] ?? 'neutral'}>{issue.impact} impact</Badge>
        </div>
        <div className="mt-1 text-[14px] font-medium text-fg">{issue.label}</div>
        {issue.fix && <p className="mt-0.5 text-[13px] text-fg-2">{issue.fix}</p>}
        <div className="mt-2.5 flex flex-wrap items-center gap-x-3 gap-y-1.5">
          <div className="h-1.5 w-36 overflow-hidden rounded-full bg-surface-3" role="img" aria-label={`${passing} of ${total} videos pass`}>
            <div className="h-full rounded-full" style={{ width: `${Math.max(share ? 3 : 0, share * 100)}%`, background: color }} />
          </div>
          <span className="text-[12px] text-fg-3 tabular">
            <span className="font-semibold text-fg">{passing}</span>/{total} pass · {issue.count} to fix
          </span>
          <Button size="xs" variant="ghost" iconRight={<ArrowRight className="size-3" />} onClick={onShow}>
            {issue.element === 'channel' ? 'Channel checks' : 'Worst videos'}
          </Button>
        </div>
      </div>
    </li>
  )
}

function ActionPlan({ issues, goals, onShow }: { issues: IssueAgg[]; goals: FixGoals; onShow: (i: IssueAgg) => void }) {
  const active = GOALS.filter((g) => goals[g.key]).map((g) => g.element)
  const [showAll, setShowAll] = useState(false)
  const steps = useMemo(() => {
    const scoped = active.length ? issues.filter((i) => active.includes(i.element)) : issues
    return [...scoped].sort(
      (a, b) => (IMPACT_WEIGHT[b.impact] ?? 1) * (b.count / (b.total || 1)) - (IMPACT_WEIGHT[a.impact] ?? 1) * (a.count / (a.total || 1)),
    )
  }, [issues, active.join(',')])
  const hiddenByGoals = issues.length - (active.length ? issues.filter((i) => active.includes(i.element)).length : issues.length)
  const shown = showAll ? steps : steps.slice(0, 7)
  const dl = deadlineInfo(goals.deadline)
  return (
    <Card className="col-span-12 lg:col-span-7">
      <CardHeader
        title="Action plan"
        subtitle={active.length ? `Prioritized by impact and reach, scoped to ${active.length} goal${active.length === 1 ? '' : 's'}` : 'Prioritized by impact and reach · no goals set, showing everything'}
        icon={<ClipboardList className="size-4" />}
        actions={
          <div className="flex items-center gap-1.5">
            {PRIORITY_WEIGHT[goals.priority] >= 2 && (
              <Badge tone={PRIORITY_TONE[goals.priority]} className="capitalize">
                {goals.priority}
              </Badge>
            )}
            {dl && (
              <Badge tone={dl.tone} icon={<CalendarClock />}>
                {date(goals.deadline, { day: 'numeric', month: 'short' })} · {dl.label}
              </Badge>
            )}
          </div>
        }
      />
      <CardBody>
        {steps.length === 0 ? (
          <EmptyState
            className="py-10"
            icon={<Target />}
            title={issues.length ? 'Nothing left for these goals' : 'No recurring issues'}
            description={
              issues.length ? `${hiddenByGoals} issue${hiddenByGoals === 1 ? '' : 's'} belong to elements outside the goals.` : 'Every rubric check passes on most videos.'
            }
          />
        ) : (
          <>
            <ol>
              {shown.map((s, i) => (
                <PlanStep key={`${s.element}-${s.checkId}`} n={i + 1} issue={s} last={i === shown.length - 1} onShow={() => onShow(s)} />
              ))}
            </ol>
            {steps.length > 7 && (
              <Button size="sm" variant="ghost" className="mt-3 w-full" onClick={() => setShowAll((v) => !v)}>
                {showAll ? 'Show fewer steps' : `Show all ${steps.length} steps`}
              </Button>
            )}
            {hiddenByGoals > 0 && <p className="mt-3 text-[12px] text-fg-3">{hiddenByGoals} more issues are outside the selected goals.</p>}
          </>
        )}
      </CardBody>
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* AI channel strategy                                                 */
/* ------------------------------------------------------------------ */

function strategyText(s: Suggestion): string {
  return s.content?.text || s.content?.raw || s.content?.rationale || ''
}

function StrategyCard({ s, defaultOpen }: { s: Suggestion; defaultOpen: boolean }) {
  const [open, setOpen] = useState(defaultOpen)
  const text = strategyText(s)
  return (
    <div className="rounded-xl border border-line bg-surface-2">
      <button type="button" aria-expanded={open} onClick={() => setOpen((v) => !v)} className="flex w-full items-center gap-3 px-4 py-3 text-left">
        <ProviderIcon provider={s.provider} />
        <div className="min-w-0 flex-1">
          <div className="truncate text-[13.5px] font-medium text-fg">
            {s.model || s.provider}
            <span className="ml-2 text-[12px] font-normal text-fg-3">{s.provider}</span>
          </div>
          <div className="text-[12px] text-fg-3">
            <Tooltip content={date(s.createdAt, { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' })}>
              <span>{ago(s.createdAt)}</span>
            </Tooltip>
            {s.createdBy ? ` · by ${s.createdBy}` : ''}
          </div>
        </div>
        {s.status !== 'draft' && <Badge tone={s.status === 'rejected' ? 'critical' : 'good'} className="capitalize">{s.status}</Badge>}
        <ChevronDown className={cn('size-4 text-fg-3 transition-transform', open && 'rotate-180')} />
      </button>
      {open && (
        <div className="border-t border-line px-5 py-4 animate-fade-in">
          {text ? <Markdown text={text} /> : <p className="text-[13px] text-fg-3">The model returned no text.</p>}
          {text && (
            <div className="mt-4 flex justify-end">
              <CopyButton text={text} label="Copy strategy" size="xs" />
            </div>
          )}
        </div>
      )}
    </div>
  )
}

function StrategyPanel({ creatorId, title }: { creatorId: number; title: string }) {
  const qc = useQueryClient()
  const defaults = useDefaultTargets()
  const [target, setTarget] = useState<AITarget[]>([])
  const [language, setLanguage] = useState<'auto' | 'el' | 'en'>('auto')
  const [instructions, setInstructions] = useState('')
  const [jobId, setJobId] = useState<string | null>(null)
  const job = useJob(jobId)
  const running = Boolean(job && (job.status === 'queued' || job.status === 'running'))
  useEffect(() => {
    if (!target.length && defaults.length) setTarget(defaults.slice(0, 1))
  }, [defaults, target.length])

  const list_ = useQuery({
    queryKey: ['suggestions', 'creator', creatorId, 'channel_strategy'],
    queryFn: () => api.creatorSuggestions(creatorId, 'channel_strategy'),
  })
  const strategies = useMemo(() => [...list(list_.data)].sort((a, b) => b.createdAt.localeCompare(a.createdAt)), [list_.data])

  const gen = useMutation({
    mutationFn: () =>
      api.generate({ task: 'channel_strategy', creatorId, targets: target, language, instructions: instructions.trim() || undefined }),
    onSuccess: (j) => {
      setJobId(j.id)
      trackJob(j, {
        success: `Channel strategy for ${title} is ready`,
        onDone: () => qc.invalidateQueries({ queryKey: ['suggestions', 'creator', creatorId] }),
      })
    },
    onError: (e: Error) => toast.error('Could not start the strategy', { description: e.message }),
  })

  return (
    <div className="grid grid-cols-12 gap-4">
      <Card className="col-span-12 h-fit lg:col-span-4">
        <CardHeader title="Channel strategy with AI" subtitle="Diagnosis, priorities and a 30-day plan from the audit" icon={<Sparkles className="size-4" />} />
        <CardBody className="space-y-4">
          <div className="[&>.grid]:grid-cols-1">
            <AITargetPicker value={target} onChange={setTarget} multiple={false} />
          </div>
          <Field label="Language">
            <Segmented
              size="sm"
              value={language}
              onChange={setLanguage}
              options={[
                { value: 'auto', label: 'Auto' },
                { value: 'el', label: 'Greek' },
                { value: 'en', label: 'English' },
              ]}
            />
          </Field>
          <Field label="Extra instructions" hint="Optional. The goals and brief are always included.">
            <Textarea className="min-h-16" placeholder="e.g. Focus on Shorts growth" value={instructions} onChange={(e) => setInstructions(e.target.value)} />
          </Field>
          {running && job && <JobLine job={job} />}
          <Tooltip content={!target.length ? 'Pick a connected AI model first.' : undefined}>
            <span className="block">
              <Button className="w-full" variant="brand" icon={<Bot className="size-4" />} disabled={!target.length || running} loading={gen.isPending} onClick={() => gen.mutate()}>
                {running ? 'Writing the strategy…' : 'Generate channel strategy'}
              </Button>
            </span>
          </Tooltip>
        </CardBody>
      </Card>
      <div className="col-span-12 space-y-2 lg:col-span-8">
        {list_.isLoading ? (
          <Skeleton className="h-64 rounded-xl" />
        ) : strategies.length === 0 ? (
          <Card>
            <EmptyState
              icon={<Sparkles />}
              title="No strategy yet"
              description="Generate one: the model reads the audit, the top issues, the goals and the best and worst videos."
            />
          </Card>
        ) : (
          strategies.map((s, i) => <StrategyCard key={s.id} s={s} defaultOpen={i === 0} />)
        )}
      </div>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Tab                                                                 */
/* ------------------------------------------------------------------ */

export function FixPlanTab({ creator: c, onTab }: TabProps) {
  const goals = normalizeGoals(c.goals)
  const issues = list(c.scores?.topIssues)
  return (
    <div className="space-y-4">
      <div className="grid grid-cols-12 items-start gap-4">
        <GoalsEditor creatorId={c.id} goals={c.goals} scores={creatorScores(c)} />
        {hasAudit(c) ? (
          <ActionPlan
            issues={issues}
            goals={goals}
            onShow={(i) => {
              const t = videosForElement(i.element)
              onTab(t.tab, t.extra)
            }}
          />
        ) : (
          <Card className="col-span-12 lg:col-span-7">
            <EmptyState icon={<ClipboardList />} title="The plan appears after the audit" description="Set the goals now; the plan is built from the audit's failing checks." />
          </Card>
        )}
      </div>
      <StrategyPanel creatorId={c.id} title={c.title} />
    </div>
  )
}
