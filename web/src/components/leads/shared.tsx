// Shared pieces of the lead-generation screens (Greek Radar + Leads pipeline):
// score cells, opportunity bars, status meta, niche lookup, optimistic
// creator mutations and small utilities. Go nil slices are guarded everywhere.
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { Mail } from 'lucide-react'
import { api, type PatchCreatorInput } from '@/lib/api'
import { BAND_LABEL, bandColor, bandOf, cn, compact, num, score as fmtScore } from '@/lib/format'
import { trackJob } from '@/lib/live'
import { ELEMENTS, PIPELINE, STATUS, VIDEO_ELEMENTS } from '@/lib/meta'
import type { Creator, DiscoveryRun, IssueAgg, Niche, PipelineStatus, VideoElement } from '@/lib/types'
import { Button, Dialog, Tooltip, type SelectOption } from '@/components/ui'

/* ------------------------------------------------------------------ */
/* Score helpers                                                       */
/* ------------------------------------------------------------------ */

export const LEAD_ELEMENTS: VideoElement[] = VIDEO_ELEMENTS

export const WEAK_LABEL: Record<VideoElement, string> = {
  title: 'Weak titles',
  thumbnail: 'Weak thumbnails',
  description: 'Weak descriptions',
  tags: 'Weak tags',
  links: 'Weak links',
}

/** Select options "Any weak element" + one per element (score below 6). */
export const WEAK_OPTIONS: SelectOption[] = [
  { value: 'all', label: 'Any weak element' },
  ...VIDEO_ELEMENTS.map((el) => ({
    value: el,
    label: (
      <span className="inline-flex items-center gap-2">
        <span className="size-2 rounded-full" style={{ background: ELEMENTS[el].color }} />
        {WEAK_LABEL[el]}
      </span>
    ),
    hint: `${ELEMENTS[el].label} score below 6`,
  })),
]

/** Element score (0 when missing). */
export function elScore(c: Creator, el: VideoElement): number {
  const v = c.scores?.[el]
  return typeof v === 'number' && Number.isFinite(v) ? v : 0
}

export function overallOf(c: Creator): number {
  const v = c.scores?.overall
  return typeof v === 'number' && Number.isFinite(v) ? v : 0
}

/** Lowest scored element (ignores unscored ones). */
export function weakestOf(c: Creator): { element: VideoElement; value: number } | null {
  let best: { element: VideoElement; value: number } | null = null
  for (const el of LEAD_ELEMENTS) {
    const v = elScore(c, el)
    if (v <= 0) continue
    if (!best || v < best.value) best = { element: el, value: v }
  }
  return best
}

export function topIssues(c: Creator): IssueAgg[] {
  return (c.scores?.topIssues ?? []).filter(Boolean)
}

export function emailsOf(c: Creator): string[] {
  const set = new Set<string>()
  for (const e of c.emails ?? []) if (e && e.includes('@')) set.add(e.trim())
  const fromSocial = c.socials?.email
  if (fromSocial) set.add(fromSocial.replace(/^mailto:/i, '').trim())
  for (const l of c.links ?? []) if (l?.platform === 'email' && l.url) set.add(l.url.replace(/^mailto:/i, '').trim())
  return [...set].filter((e) => e.includes('@'))
}

export function hasEmail(c: Creator) {
  return emailsOf(c).length > 0
}

/** True when the channel shows no social profile at all (or the rubric says so for most videos). */
export function lacksSocialLinks(c: Creator): boolean {
  const links = (c.links ?? []).filter((l) => l && l.platform !== 'email' && l.platform !== 'youtube')
  const socials = Object.entries(c.socials ?? {}).filter(([p, u]) => u && p !== 'email' && p !== 'youtube')
  if (!links.length && !socials.length) return true
  const issue = topIssues(c).find((i) => i.checkId === 'links.socials_present')
  return Boolean(issue && issue.total > 0 && issue.count / issue.total >= 0.8)
}

/** True when most audited videos use YouTube's auto-generated frame (rubric check `thumbnail.custom`). */
export function usesAutoThumbs(c: Creator): boolean {
  const issue = topIssues(c).find((i) => i.checkId === 'thumbnail.custom')
  return Boolean(issue && issue.total > 0 && issue.count / issue.total >= 0.5)
}

export function isGoTimeSet(iso?: string | null) {
  if (!iso) return false
  const d = new Date(iso)
  return !Number.isNaN(d.getTime()) && d.getFullYear() > 2000
}

/* ------------------------------------------------------------------ */
/* Visual atoms                                                        */
/* ------------------------------------------------------------------ */

/** Anchor styled like a small secondary Button (avoids nesting a button in a link). */
export const linkButtonClass =
  'inline-flex h-8 shrink-0 items-center justify-center gap-1.5 rounded-lg border border-line bg-surface-3 px-3 text-[13px] font-medium whitespace-nowrap text-fg transition-colors hover:bg-[color-mix(in_oklab,var(--surface-3),var(--fg)_6%)] [&>svg]:size-3.5'

/** One 1-10 element score as a colored cell with the number (band label in the tooltip). */
export function ScoreCell({ value, element, className }: { value: number; element: VideoElement; className?: string }) {
  const has = value > 0
  const color = bandColor(value)
  const label = `${ELEMENTS[element].label}: ${has ? `${fmtScore(value)} / 10 · ${BAND_LABEL[bandOf(value)]}` : 'not scored'}`
  return (
    <Tooltip content={label}>
      <span
        aria-label={label}
        className={cn('inline-flex h-6 w-9 items-center justify-center rounded-md text-[11.5px] font-semibold tabular text-fg', className)}
        style={{
          background: has ? `color-mix(in oklab, ${color}, transparent 80%)` : 'var(--surface-3)',
          boxShadow: has ? `inset 0 -2px 0 ${color}` : undefined,
        }}
      >
        {fmtScore(value)}
      </span>
    </Tooltip>
  )
}

/** Opportunity 0-100 as number + accent bar. */
export function OpportunityBar({ value, className, showNumber = true, height = 6 }: { value: number; className?: string; showNumber?: boolean; height?: number }) {
  const v = Math.max(0, Math.min(100, Math.round(value || 0)))
  return (
    <div className={cn('flex items-center gap-2', className)} aria-label={`Opportunity ${v} of 100`} title={`Opportunity ${v} / 100`}>
      <div className="h-1.5 min-w-10 flex-1 overflow-hidden rounded-full bg-[color-mix(in_oklab,var(--accent),transparent_84%)]" style={{ height }}>
        <div className="h-full rounded-full bg-accent transition-[width] duration-500" style={{ width: `${Math.max(v ? 3 : 0, v)}%` }} />
      </div>
      {showNumber && <span className="w-7 text-right text-[12.5px] font-semibold tabular text-fg">{v}</span>}
    </div>
  )
}

/** Chip naming the weakest element and its score. */
export function WeakChip({ creator, className }: { creator: Creator; className?: string }) {
  const w = weakestOf(creator)
  if (!w) return <span className={cn('text-[12px] text-fg-3', className)}>Not scored</span>
  const m = ELEMENTS[w.element]
  const Icon = m.icon
  return (
    <span
      className={cn('inline-flex h-[22px] items-center gap-1 rounded-md border border-line bg-surface-2 px-1.5 text-[11.5px] font-medium whitespace-nowrap text-fg-2', className)}
      title={`Weakest element: ${m.label} ${fmtScore(w.value)} / 10 (${BAND_LABEL[bandOf(w.value)]})`}
    >
      <Icon className="size-3" style={{ color: m.color }} />
      {m.short}
      <span className="flex items-center gap-1 font-semibold tabular text-fg">
        <span className="size-1.5 rounded-full" style={{ background: bandColor(w.value) }} />
        {fmtScore(w.value)}
      </span>
    </span>
  )
}

export function StatusDot({ status, className }: { status: string; className?: string }) {
  const m = STATUS[status as PipelineStatus] ?? STATUS.lead
  return <span className={cn('inline-block size-2 shrink-0 rounded-full', className)} style={{ background: m.color }} />
}

export function statusLabel(status: string) {
  return (STATUS[status as PipelineStatus] ?? STATUS.lead).label
}

export const STATUS_OPTIONS: SelectOption[] = PIPELINE.map((s) => ({
  value: s.key,
  label: (
    <span className="inline-flex items-center gap-2">
      <span className="size-2 rounded-full" style={{ background: s.color }} />
      {s.label}
    </span>
  ),
}))

export function EmailIcon({ creator }: { creator: Creator }) {
  const emails = emailsOf(creator)
  if (!emails.length) return <span className="text-[12px] text-fg-3" aria-label="No public e-mail">–</span>
  return (
    <Tooltip content={<span className="block">{emails.map((e) => <span key={e} className="block">{e}</span>)}</span>}>
      <a
        href={`mailto:${emails[0]}`}
        onClick={(e) => e.stopPropagation()}
        aria-label={`E-mail ${emails[0]}`}
        className="inline-flex size-7 items-center justify-center rounded-lg text-good-text transition-colors hover:bg-surface-3"
      >
        <Mail className="size-4" />
      </a>
    </Tooltip>
  )
}

/** Animated number (ease-out tween). */
export function CountUp({ value, format = num, duration = 700, className }: { value: number; format?: (v: number) => string; duration?: number; className?: string }) {
  const [display, setDisplay] = useState(0)
  const from = useRef(0)
  useEffect(() => {
    const a = from.current
    const b = Number.isFinite(value) ? value : 0
    if (a === b) {
      setDisplay(b)
      return
    }
    const start = performance.now()
    let raf = 0
    const tick = (t: number) => {
      const k = Math.min(1, (t - start) / duration)
      const e = 1 - Math.pow(1 - k, 3)
      const v = a + (b - a) * e
      from.current = v
      setDisplay(v)
      if (k < 1) raf = requestAnimationFrame(tick)
    }
    raf = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(raf)
  }, [value, duration])
  return <span className={cn('tabular', className)}>{format(display)}</span>
}

/** Re-render every `ms` while `active`. Returns Date.now(). */
export function useNow(ms = 1000, active = true) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (!active) return
    const t = setInterval(() => setNow(Date.now()), ms)
    return () => clearInterval(t)
  }, [ms, active])
  return now
}

export function elapsed(fromIso: string | undefined, now: number): string {
  if (!isGoTimeSet(fromIso)) return '–'
  const s = Math.max(0, Math.round((now - new Date(fromIso as string).getTime()) / 1000))
  const m = Math.floor(s / 60)
  return m ? `${m}m ${String(s % 60).padStart(2, '0')}s` : `${s}s`
}

/** "25k" / "1.5M" / "12000" -> number (0 when empty / invalid). */
export function parseCount(input: string): number {
  const t = input.trim().toLowerCase().replace(/[\s,_]/g, '')
  if (!t) return 0
  const m = /^(\d+(?:\.\d+)?)([km])?$/.exec(t)
  if (!m) return NaN
  const n = parseFloat(m[1]) * (m[2] === 'm' ? 1e6 : m[2] === 'k' ? 1e3 : 1)
  return Math.round(n)
}

export function subsLabel(n: number) {
  return n > 0 ? compact(n, 1) : 'Any'
}

/* ------------------------------------------------------------------ */
/* Niches                                                              */
/* ------------------------------------------------------------------ */

export function useNiches() {
  return useQuery({ queryKey: ['niches'], queryFn: api.niches, staleTime: Infinity })
}

export function useNicheMap(): Map<string, Niche> {
  const { data } = useNiches()
  return useMemo(() => new Map((data ?? []).map((n) => [n.id, n])), [data])
}

/** Niche / category label (emoji + English label) or the raw category. */
export function NicheTag({ id, map, className }: { id: string; map: Map<string, Niche>; className?: string }) {
  if (!id) return <span className={cn('text-[12px] text-fg-3', className)}>–</span>
  const n = map.get(id)
  return (
    <span className={cn('inline-flex max-w-full items-center gap-1.5 truncate text-[12.5px] text-fg-2', className)} title={n ? `${n.label} · ${n.labelEl}` : id}>
      {n?.emoji && <span aria-hidden>{n.emoji}</span>}
      <span className="truncate">{n?.label ?? id}</span>
    </span>
  )
}

/* ------------------------------------------------------------------ */
/* Optimistic creator mutations                                        */
/* ------------------------------------------------------------------ */

type RunData = { run: DiscoveryRun; creators: Creator[] | null }
type Snapshot = [readonly unknown[], unknown][]

function isCreatorList(x: unknown): x is Creator[] {
  return Array.isArray(x)
}

function isRunData(x: unknown): x is RunData {
  return Boolean(x && typeof x === 'object' && 'run' in (x as object) && 'creators' in (x as object))
}

function snapshot(qc: QueryClient, ids: number[]): Snapshot {
  return [
    ...qc.getQueriesData({ queryKey: ['leads'] }),
    ...qc.getQueriesData({ queryKey: ['discovery-run'] }),
    ...ids.map((id) => [['creator', id], qc.getQueryData(['creator', id])] as [readonly unknown[], unknown]),
  ]
}

function restore(qc: QueryClient, snap?: Snapshot) {
  snap?.forEach(([k, d]) => qc.setQueryData(k, d))
}

/** Apply a partial update to every cached copy of the given creators. */
export function patchCachedCreators(qc: QueryClient, ids: number[], fields: Partial<Creator>) {
  const set = new Set(ids)
  const upd = (c: Creator) => (c && set.has(c.id) ? { ...c, ...fields } : c)
  qc.setQueriesData({ queryKey: ['leads'] }, (old: unknown) => (isCreatorList(old) ? old.map(upd) : old))
  qc.setQueriesData({ queryKey: ['discovery-run'] }, (old: unknown) =>
    isRunData(old) ? { ...old, creators: (old.creators ?? []).map(upd) } : old,
  )
  for (const id of ids) qc.setQueryData(['creator', id], (old: Creator | undefined) => (old ? { ...old, ...fields } : old))
}

/** Remove creators from every cached list. */
export function removeCachedCreators(qc: QueryClient, ids: number[]) {
  const set = new Set(ids)
  qc.setQueriesData({ queryKey: ['leads'] }, (old: unknown) => (isCreatorList(old) ? old.filter((c) => !set.has(c.id)) : old))
  qc.setQueriesData({ queryKey: ['discovery-run'] }, (old: unknown) =>
    isRunData(old) ? { ...old, creators: (old.creators ?? []).filter((c) => !set.has(c.id)) } : old,
  )
}

function fieldsOf(p: PatchCreatorInput): Partial<Creator> {
  const { agreement: _agreement, ...rest } = p // the agreement patch has its own shape
  const f: Partial<Creator> = { ...rest, updatedAt: new Date().toISOString() }
  if (p.status === 'client') f.tracked = true
  return f
}

function invalidateAll(qc: QueryClient, ids: number[] = []) {
  qc.invalidateQueries({ queryKey: ['leads'] })
  qc.invalidateQueries({ queryKey: ['creators'] })
  qc.invalidateQueries({ queryKey: ['dashboard'] })
  qc.invalidateQueries({ queryKey: ['discovery-run'] })
  for (const id of ids) qc.invalidateQueries({ queryKey: ['creator', id] })
}

/** PATCH a creator with an optimistic update of every cached list (leads, radar runs, creator). */
export function usePatchCreator() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { id: number; patch: PatchCreatorInput }) => api.patchCreator(v.id, v.patch),
    onMutate: async ({ id, patch }) => {
      await Promise.all([qc.cancelQueries({ queryKey: ['leads'] }), qc.cancelQueries({ queryKey: ['discovery-run'] })])
      const snap = snapshot(qc, [id])
      patchCachedCreators(qc, [id], fieldsOf(patch))
      return { snap }
    },
    onError: (_e, _v, ctx) => restore(qc, ctx?.snap),
    onSuccess: (c, { id }) => {
      if (c && typeof c === 'object') {
        patchCachedCreators(qc, [id], {
          status: c.status,
          tracked: c.tracked,
          notes: c.notes,
          labels: c.labels,
          category: c.category,
          updatedAt: c.updatedAt,
        })
      }
    },
    onSettled: (_d, _e, { id }) => invalidateAll(qc, [id]),
  })
}

export type BulkAction = 'track' | 'untrack' | 'status' | 'delete' | 'audit'

/** Bulk endpoint with optimistic status / track / delete. Started audit jobs are tracked. */
export function useBulkCreators() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { ids: number[]; action: BulkAction; status?: PipelineStatus }) => api.bulkCreators(v.ids, v.action, v.status),
    onMutate: async ({ ids, action, status }) => {
      await Promise.all([qc.cancelQueries({ queryKey: ['leads'] }), qc.cancelQueries({ queryKey: ['discovery-run'] })])
      const snap = snapshot(qc, ids)
      if (action === 'status' && status) patchCachedCreators(qc, ids, fieldsOf({ status }))
      if (action === 'track' || action === 'untrack') patchCachedCreators(qc, ids, { tracked: action === 'track' })
      if (action === 'delete') removeCachedCreators(qc, ids)
      return { snap }
    },
    onError: (_e, _v, ctx) => restore(qc, ctx?.snap),
    onSuccess: (r) => {
      for (const j of r?.jobs ?? []) trackJob(j, { silent: true })
    },
    onSettled: (_d, _e, { ids }) => invalidateAll(qc, ids),
  })
}

/* ------------------------------------------------------------------ */
/* Confirm dialog                                                      */
/* ------------------------------------------------------------------ */

export function ConfirmDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel = 'Delete',
  onConfirm,
  loading,
  children,
}: {
  open: boolean
  onOpenChange: (v: boolean) => void
  title: ReactNode
  description?: ReactNode
  confirmLabel?: string
  onConfirm: () => void
  loading?: boolean
  children?: ReactNode
}) {
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="sm"
      title={title}
      description={description}
      footer={
        <>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="danger" loading={loading} onClick={onConfirm}>
            {confirmLabel}
          </Button>
        </>
      }
    >
      {children ?? <p className="text-[13.5px] text-fg-2">This cannot be undone.</p>}
    </Dialog>
  )
}
