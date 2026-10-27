import { useEffect, useMemo, useRef, useState } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import {
  AtSign,
  BadgeCheck,
  CornerDownRight,
  Grid3x3,
  Link2,
  Mail,
  Plus,
  RefreshCw,
  Save,
  ShieldQuestion,
  Undo2,
  Wand2,
  X,
} from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn, date, ms, num, score as fmtScore } from '@/lib/format'
import { trackJob } from '@/lib/live'
import { SOCIAL_EDITOR_PLATFORMS } from '@/lib/meta'
import type { Creator, LinkHealth, LinkReport, SocialLink } from '@/lib/types'
import { Badge, Button, Card, CardBody, CardHeader, CopyButton, EmptyState, ErrorState, IconButton, Input, Menu, Segmented, Skeleton, Tooltip } from '@/components/ui'
import { ScorePill } from '@/components/score'
import { OfficialMark, truncateUrl } from '@/components/domain'
import { FixLinksDialog } from '@/components/creator/FixLinksDialog'
import {
  CELL_META,
  buildMatrix,
  displaySocial,
  healthKind,
  normUrl,
  platformColor,
  platformLabel,
  type CellStatus,
  type MatrixRow,
  type PlatformCounts,
} from '@/components/creator/links'
import { JobLine, list, useCreatorJobs } from '@/components/creator/shared'
import type { TabProps } from './common'

/* ------------------------------------------------------------------ */
/* Helpers                                                             */
/* ------------------------------------------------------------------ */

function PlatformDot({ platform, className }: { platform: string; className?: string }) {
  return <span className={cn('size-2 shrink-0 rounded-full', className)} style={{ background: platformColor(platform) }} />
}

function isValidSocial(p: string, v: string): boolean {
  const s = v.trim()
  if (!s) return true
  if (p === 'email') return /^(mailto:)?[^@\s]+@[^@\s]+\.[^@\s]+$/i.test(s)
  return /^(https?:\/\/)?[^\s/]+\.[^\s]+/i.test(s)
}

function HealthBadge({ health }: { health?: LinkHealth }) {
  const k = healthKind(health)
  const meta = health
    ? [health.status ? `HTTP ${health.status}` : 'No response', health.responseMs ? ms(health.responseMs) : '', `checked ${ago(health.checkedAt)}`]
        .filter(Boolean)
        .join(' · ')
    : 'Run "Check links now" to verify this link.'
  const tip = [health?.error, meta].filter(Boolean).join(' — ')
  if (k === 'ok')
    return (
      <Tooltip content={tip}>
        <span>
          <Badge tone="good">OK{health?.status ? ` · ${health.status}` : ''}</Badge>
        </span>
      </Tooltip>
    )
  if (k === 'broken')
    return (
      <Tooltip content={tip}>
        <span>
          <Badge tone="critical">{health?.status ? `Broken · ${health.status}` : 'Unreachable'}</Badge>
        </span>
      </Tooltip>
    )
  if (k === 'unverifiable')
    return (
      <Tooltip content={tip}>
        <span>
          <Badge icon={<ShieldQuestion />}>Unverifiable</Badge>
        </span>
      </Tooltip>
    )
  return (
    <Tooltip content={tip}>
      <span>
        <Badge>Not checked</Badge>
      </span>
    </Tooltip>
  )
}

/* ------------------------------------------------------------------ */
/* Socials editor                                                      */
/* ------------------------------------------------------------------ */

type Values = Record<string, string>

function toValues(socials: Creator['socials']): Values {
  const out: Values = {}
  for (const [p, u] of Object.entries(socials ?? {})) if (u) out[p] = displaySocial(p, u)
  return out
}

function same(a: Values, b: Values): boolean {
  const ka = Object.keys(a).filter((k) => a[k].trim())
  const kb = Object.keys(b).filter((k) => b[k].trim())
  if (ka.length !== kb.length) return false
  return ka.every((k) => normUrl(a[k]) === normUrl(b[k] ?? ''))
}

function SocialsEditor({ creator: c, counts, total }: { creator: Creator; counts: PlatformCounts[]; total: number }) {
  const qc = useQueryClient()
  const initial = useMemo(() => toValues(c.socials), [c.socials])
  const [values, setValues] = useState<Values>(initial)
  const baseline = useRef(initial)
  // follow server changes while the user has no unsaved edits
  useEffect(() => {
    setValues((cur) => (same(cur, baseline.current) ? initial : cur))
    baseline.current = initial
  }, [initial])

  const dirty = !same(values, initial)
  const known = new Set(SOCIAL_EDITOR_PLATFORMS)
  const rows = [...SOCIAL_EDITOR_PLATFORMS.filter((p) => p in values), ...Object.keys(values).filter((p) => !known.has(p))]
  const addable = SOCIAL_EDITOR_PLATFORMS.filter((p) => !(p in values))
  const invalid = rows.filter((p) => !isValidSocial(p, values[p] ?? ''))
  const usage = new Map(counts.map((x) => [x.platform, x]))

  // About-page links that can be adopted as the official account
  const adoptable = useMemo(() => {
    const seen = new Set<string>()
    const out: SocialLink[] = []
    for (const l of list(c.links)) {
      if (!known.has(l.platform) || seen.has(l.platform)) continue
      seen.add(l.platform)
      const cur = values[l.platform]
      if (cur && normUrl(cur) === normUrl(l.url)) continue
      out.push(l)
    }
    return out
  }, [c.links, values])

  const save = useMutation({
    mutationFn: () => {
      const clean: Record<string, string> = {}
      for (const [p, v] of Object.entries(values)) if (v.trim()) clean[p] = v.trim()
      return api.patchCreator(c.id, { socials: clean })
    },
    onSuccess: (res) => {
      if (res) {
        qc.setQueryData(['creator', c.id], res)
        baseline.current = toValues(res.socials)
        setValues(toValues(res.socials))
      }
      qc.invalidateQueries({ queryKey: ['creator-links', c.id] })
      qc.invalidateQueries({ queryKey: ['creator-videos', c.id] })
      qc.invalidateQueries({ queryKey: ['creators'] })
      toast.success('Official socials saved', {
        description: res?.scores ? `Links re-scored: ${fmtScore(res.scores.links)} / 10` : 'Links are re-scored against the new accounts.',
      })
    },
    onError: (e: Error) => toast.error('Could not save the socials', { description: e.message }),
  })

  const set = (p: string, v: string) => setValues((cur) => ({ ...cur, [p]: v }))
  const remove = (p: string) =>
    setValues((cur) => {
      const n = { ...cur }
      delete n[p]
      return n
    })

  return (
    <Card>
      <CardHeader
        title="Official accounts"
        subtitle="The canonical socials every description should link to. Saving re-scores the links of every video."
        icon={<BadgeCheck className="size-4" />}
        actions={
          <Menu
            trigger={
              <Button size="sm" variant="ghost" icon={<Plus className="size-3.5" />} disabled={!addable.length}>
                Add platform
              </Button>
            }
            items={addable.map((p) => ({
              label: (
                <span className="flex items-center gap-2">
                  <PlatformDot platform={p} />
                  {platformLabel(p)}
                </span>
              ),
              onSelect: () => set(p, ''),
            }))}
          />
        }
      />
      <CardBody className="space-y-4">
        {adoptable.length > 0 && (
          <div className="rounded-xl border border-dashed border-line-strong bg-surface-2/60 p-3">
            <div className="mb-2 flex items-center justify-between gap-2">
              <span className="text-[12.5px] font-medium text-fg-2">Found on the channel's About page</span>
              {adoptable.length > 1 && (
                <Button
                  size="xs"
                  variant="subtle"
                  onClick={() => setValues((cur) => ({ ...cur, ...Object.fromEntries(adoptable.map((l) => [l.platform, displaySocial(l.platform, l.url)])) }))}
                >
                  Adopt all
                </Button>
              )}
            </div>
            <ul className="space-y-1.5">
              {adoptable.map((l) => (
                <li key={l.platform} className="flex items-center gap-2.5 text-[12.5px]">
                  <PlatformDot platform={l.platform} />
                  <span className="w-24 shrink-0 font-medium text-fg">{platformLabel(l.platform)}</span>
                  <span className="min-w-0 flex-1 truncate text-fg-3" title={l.url}>
                    {truncateUrl(displaySocial(l.platform, l.url), 52)}
                    {values[l.platform] ? <span className="ml-1.5 text-[11.5px] text-[var(--warning)]">differs from the saved one</span> : null}
                  </span>
                  <Button size="xs" variant="secondary" onClick={() => set(l.platform, displaySocial(l.platform, l.url))}>
                    {values[l.platform] ? 'Replace' : 'Adopt'}
                  </Button>
                </li>
              ))}
            </ul>
          </div>
        )}

        {rows.length === 0 ? (
          <EmptyState
            className="py-8"
            icon={<AtSign />}
            title="No official accounts yet"
            description="Add the creator's real Instagram, TikTok and other accounts. Descriptions are checked against them."
          />
        ) : (
          <div className="space-y-2">
            {rows.map((p) => {
              const v = values[p] ?? ''
              const bad = !isValidSocial(p, v)
              const u = usage.get(p)
              return (
                <div key={p} className="grid grid-cols-[112px_minmax(0,1fr)_88px_28px] items-center gap-2">
                  <label htmlFor={`social-${p}`} className="flex min-w-0 items-center gap-2 text-[13px] text-fg-2">
                    <PlatformDot platform={p} />
                    <span className="truncate">{platformLabel(p)}</span>
                  </label>
                  <Input
                    id={`social-${p}`}
                    inputSize="sm"
                    value={v}
                    placeholder={p in values && !v ? 'Paste the link…' : undefined}
                    aria-invalid={bad}
                    className={cn(bad && 'border-critical focus:border-critical')}
                    onChange={(e) => set(p, e.target.value)}
                    autoFocus={!v && p in values && p !== rows[0]}
                  />
                  <span className="text-right text-[11.5px] text-fg-3 tabular" title="Videos linking the official account">
                    {u && total ? `${u.correct}/${total} videos` : bad ? <span className="text-critical-text">Check format</span> : ''}
                  </span>
                  <IconButton size="sm" label={`Remove ${platformLabel(p)}`} onClick={() => remove(p)}>
                    <X className="size-3.5" />
                  </IconButton>
                </div>
              )
            })}
          </div>
        )}

        <div className="flex items-center justify-end gap-2 border-t border-line pt-4">
          {dirty && <span className="mr-auto text-[12px] text-fg-3">Unsaved changes</span>}
          <Button size="sm" variant="ghost" icon={<Undo2 className="size-3.5" />} disabled={!dirty || save.isPending} onClick={() => setValues(initial)}>
            Reset
          </Button>
          <Tooltip content={invalid.length ? `Fix the format of ${invalid.map(platformLabel).join(', ')}` : undefined}>
            <span>
              <Button size="sm" variant="primary" icon={<Save className="size-3.5" />} disabled={!dirty || invalid.length > 0} loading={save.isPending} onClick={() => save.mutate()}>
                Save and re-score
              </Button>
            </span>
          </Tooltip>
        </div>
      </CardBody>
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* Official links + e-mails                                            */
/* ------------------------------------------------------------------ */

function OfficialLinks({ creator: c, report }: { creator: Creator; report?: LinkReport }) {
  const links = list(report?.official ?? c.links)
  const health = report?.health ?? {}
  const canonical = report?.canonical ?? c.socials ?? {}
  const emails = Array.from(new Set([...list(report?.emails), ...list(c.emails)]))
  const broken = links.filter((l) => healthKind(health[l.url]) === 'broken').length
  return (
    <Card>
      <CardHeader
        title="About page links"
        subtitle={links.length ? `${links.length} links${broken ? ` · ${broken} broken` : ''}` : 'Links shown on the channel page'}
        icon={<Link2 className="size-4" />}
      />
      <CardBody>
        {links.length === 0 ? (
          <p className="py-3 text-[13px] text-fg-3">The channel page has no links. That costs clicks: add the main socials to the About section.</p>
        ) : (
          <ul className="divide-y divide-[var(--line)]">
            {links.map((l, i) => {
              const h = health[l.url]
              const inUse = canonical[l.platform] && normUrl(canonical[l.platform]) === normUrl(l.url)
              const redirected = h?.finalUrl && normUrl(h.finalUrl) !== normUrl(l.url)
              return (
                <li key={`${l.url}-${i}`} className="flex items-start gap-3 py-2.5">
                  <PlatformDot platform={l.platform} className="mt-1.5" />
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2 text-[13px] font-medium text-fg">
                      {l.label || platformLabel(l.platform)}
                      {inUse && <OfficialMark label="Official" />}
                    </div>
                    <a href={l.url} target="_blank" rel="noreferrer" className="block truncate text-[12px] text-fg-3 hover:text-fg hover:underline" title={l.url}>
                      {truncateUrl(displaySocial(l.platform, l.url), 56)}
                    </a>
                    {redirected && (
                      <div className="mt-0.5 flex items-center gap-1 text-[11.5px] text-fg-3" title={h?.finalUrl}>
                        <CornerDownRight className="size-3" />
                        {truncateUrl(h?.finalUrl ?? '', 46)}
                        {h && h.redirects > 0 && ` · ${h.redirects} redirect${h.redirects === 1 ? '' : 's'}`}
                      </div>
                    )}
                  </div>
                  <HealthBadge health={h} />
                </li>
              )
            })}
          </ul>
        )}
        <div className="mt-4 border-t border-line pt-4">
          <div className="mb-2 flex items-center gap-2 text-[12.5px] font-medium text-fg-2">
            <Mail className="size-3.5 text-fg-3" />
            Contact e-mails found
          </div>
          {emails.length === 0 ? (
            <p className="text-[12.5px] text-fg-3">No public e-mail found on the channel or in descriptions.</p>
          ) : (
            <ul className="space-y-1.5">
              {emails.map((e) => (
                <li key={e} className="flex items-center gap-2">
                  <a href={`mailto:${e}`} className="min-w-0 flex-1 truncate text-[13px] text-fg hover:underline">
                    {e}
                  </a>
                  <CopyButton text={e} size="xs" variant="ghost" />
                </li>
              ))}
            </ul>
          )}
        </div>
      </CardBody>
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* Platform usage (stacked bars)                                       */
/* ------------------------------------------------------------------ */

const USAGE_ORDER: CellStatus[] = ['correct', 'linked', 'wrong', 'broken', 'missing']

function segmentStyle(s: CellStatus) {
  if (s === 'missing')
    return {
      background: 'repeating-linear-gradient(135deg, color-mix(in oklab, var(--fg-3), transparent 45%) 0 2px, transparent 2px 6px)',
    }
  return { background: CELL_META[s].color }
}

function UsageLegend() {
  return (
    <div className="flex max-w-xl flex-wrap items-center justify-end gap-x-4 gap-y-1">
      {USAGE_ORDER.map((s) => (
        <span key={s} className="inline-flex items-center gap-1.5 text-[12px] text-fg-2">
          <span className="size-2.5 rounded-[3px]" style={segmentStyle(s)} />
          {CELL_META[s].label}
        </span>
      ))}
    </div>
  )
}

function PlatformUsage({ counts, total }: { counts: PlatformCounts[]; total: number }) {
  return (
    <Card>
      <CardHeader
        title="Platform usage"
        subtitle={`How each platform is linked across ${num(total)} video descriptions`}
        actions={<UsageLegend />}
        className="flex-wrap"
      />
      <CardBody>
        {counts.length === 0 ? (
          <p className="text-[13px] text-fg-3">No social links in descriptions and no official accounts set.</p>
        ) : (
          <div className="grid gap-x-8 gap-y-3.5 md:grid-cols-2 2xl:grid-cols-3">
            {counts.map((c) => {
              const ok = c.correct + c.linked
              return (
                <div key={c.platform}>
                  <div className="mb-1 flex items-center justify-between gap-2 text-[12.5px]">
                    <span className="flex items-center gap-2 font-medium text-fg">
                      <PlatformDot platform={c.platform} />
                      {platformLabel(c.platform)}
                      {!c.canonical && <span className="text-[11.5px] font-normal text-fg-3">no official account</span>}
                    </span>
                    <span className="text-fg-3 tabular">
                      <span className="font-semibold text-fg">{ok}</span>/{total}
                      {c.wrong + c.broken > 0 && <span className="ml-1.5 text-critical-text">{c.wrong + c.broken} to fix</span>}
                    </span>
                  </div>
                  <div className="flex h-2.5 w-full overflow-hidden rounded-full bg-surface-3" role="img" aria-label={`${platformLabel(c.platform)}: ${ok} of ${total} correct`}>
                    {USAGE_ORDER.map((s) => {
                      const n = c[s as Exclude<CellStatus, 'none'>]
                      if (!n || !total) return null
                      return (
                        <Tooltip key={s} content={`${CELL_META[s].label}: ${n} video${n === 1 ? '' : 's'}`}>
                          <span className="h-full border-r border-surface last:border-r-0" style={{ width: `${(n / total) * 100}%`, ...segmentStyle(s) }} />
                        </Tooltip>
                      )
                    })}
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </CardBody>
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* Per-video matrix                                                    */
/* ------------------------------------------------------------------ */

function CellGlyph({ status, url, platform }: { status: CellStatus; url?: string; platform: string }) {
  if (status === 'none') return <span className="text-fg-3/40">·</span>
  const m = CELL_META[status]
  return (
    <Tooltip
      content={
        <div className="max-w-64">
          <div className="font-medium">
            {platformLabel(platform)} · {m.label}
          </div>
          {url && <div className="mt-0.5 text-[11.5px] break-all text-fg-3">{displaySocial(platform, url)}</div>}
        </div>
      }
    >
      <span
        tabIndex={0}
        aria-label={`${platformLabel(platform)}: ${m.label}`}
        className="inline-flex size-6 items-center justify-center rounded-md text-[13px] font-bold"
        style={{
          color: status === 'missing' ? 'var(--fg-3)' : m.color,
          background: status === 'missing' ? 'transparent' : `color-mix(in oklab, ${m.color}, transparent 84%)`,
        }}
      >
        {m.glyph}
      </span>
    </Tooltip>
  )
}

function LinkMatrix({ rows, platforms }: { rows: MatrixRow[]; platforms: string[] }) {
  const [only, setOnly] = useState<'all' | 'problems'>('problems')
  const [limit, setLimit] = useState(40)
  const problems = rows.filter((r) => r.problems > 0)
  const shown = (only === 'problems' ? problems : rows).slice(0, limit)
  useEffect(() => {
    if (only === 'problems' && problems.length === 0 && rows.length > 0) setOnly('all')
  }, [only, problems.length, rows.length])
  return (
    <Card className="overflow-hidden">
      <CardHeader
        title="Links per video"
        subtitle={`${problems.length} of ${rows.length} videos have a missing, wrong or broken link`}
        icon={<Grid3x3 className="size-4" />}
        actions={
          <Segmented
            size="sm"
            value={only}
            onChange={(v) => {
              setOnly(v)
              setLimit(40)
            }}
            options={[
              { value: 'problems', label: `With problems · ${problems.length}` },
              { value: 'all', label: `All · ${rows.length}` },
            ]}
          />
        }
      />
      {platforms.length === 0 ? (
        <CardBody>
          <p className="text-[13px] text-fg-3">Set the official accounts above to see which videos link them.</p>
        </CardBody>
      ) : shown.length === 0 ? (
        <CardBody>
          <EmptyState className="py-8" icon={<BadgeCheck />} title="Every video links correctly" />
        </CardBody>
      ) : (
        <div className="max-h-[560px] overflow-auto border-t border-line">
          <table className="w-full min-w-[720px] text-[13px]">
            <thead className="sticky top-0 z-10 bg-surface-2 text-[11.5px] text-fg-3 shadow-[0_1px_0_var(--line)]">
              <tr>
                <th className="px-4 py-2 text-left font-medium">Video</th>
                <th className="px-2 py-2 text-center font-medium">Links</th>
                {platforms.map((p) => (
                  <th key={p} className="w-[60px] px-1 py-2 text-center font-medium">
                    <span className="inline-flex flex-col items-center gap-1">
                      <PlatformDot platform={p} />
                      <span className="max-w-[58px] truncate">{platformLabel(p).split(' ')[0]}</span>
                    </span>
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--line)]">
              {shown.map((r) => (
                <tr key={r.video.videoId} className="hover:bg-surface-2/60">
                  <td className="max-w-[360px] px-4 py-2">
                    <Link to={`/videos/${r.video.videoId}`} className="line-clamp-1 font-medium text-fg hover:underline" title={r.video.title}>
                      {r.video.title || r.video.videoId}
                    </Link>
                    <div className="text-[11.5px] text-fg-3">{date(r.video.publishedAt)}</div>
                  </td>
                  <td className="px-2 py-2 text-center">
                    <ScorePill value={r.video.score} size="sm" />
                  </td>
                  {platforms.map((p) => (
                    <td key={p} className="px-1 py-2 text-center">
                      <CellGlyph status={r.cells[p]?.status ?? 'none'} url={r.cells[p]?.url} platform={p} />
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
          {(only === 'problems' ? problems.length : rows.length) > limit && (
            <div className="border-t border-line p-3 text-center">
              <Button size="sm" variant="ghost" onClick={() => setLimit((l) => l + 60)}>
                Show more
              </Button>
            </div>
          )}
        </div>
      )}
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* Tab                                                                 */
/* ------------------------------------------------------------------ */

export function LinksTab({ creator: c }: TabProps) {
  const qc = useQueryClient()
  const rep = useQuery({ queryKey: ['creator-links', c.id], queryFn: () => api.creatorLinks(c.id) })
  const accounts = useQuery({ queryKey: ['yt-accounts'], queryFn: api.ytAccounts, staleTime: 60_000, retry: false })
  const connected = list(accounts.data).some((a) => a.channelId === c.channelId)
  const checkJob = useCreatorJobs(c.id, 'links')[0]
  const [fixOpen, setFixOpen] = useState(false)
  const m = useMemo(() => buildMatrix(rep.data), [rep.data])

  const check = useMutation({
    mutationFn: () => api.checkLinks(c.id),
    onSuccess: (job) =>
      trackJob(job, {
        success: 'Link check finished',
        onDone: () => {
          qc.invalidateQueries({ queryKey: ['creator-links', c.id] })
          qc.invalidateQueries({ queryKey: ['creator', c.id] })
        },
      }),
    onError: (e: Error) => toast.error('Could not start the link check', { description: e.message }),
  })

  const health = rep.data?.health ?? {}
  const brokenOfficial = list(rep.data?.official).filter((l) => healthKind(health[l.url]) === 'broken').length
  const problemVideos = m.rows.filter((r) => r.problems > 0).length
  const linksScore = rep.data?.score || c.scores?.links || 0

  return (
    <div className="space-y-4">
      <Card className="flex flex-wrap items-center gap-x-6 gap-y-3 px-5 py-4">
        <div className="flex items-center gap-3">
          <ScorePill value={linksScore} size="lg" showLabel />
          <div className="text-[12.5px] text-fg-3">Links score</div>
        </div>
        <div className="flex flex-wrap gap-x-6 gap-y-1 text-[13px] text-fg-2">
          <span>
            <span className="font-semibold text-fg tabular">{m.canonical.length}</span> official accounts
          </span>
          <span>
            <span className={cn('font-semibold tabular', problemVideos ? 'text-critical-text' : 'text-fg')}>{problemVideos}</span> videos to fix
          </span>
          <span>
            <span className={cn('font-semibold tabular', brokenOfficial ? 'text-critical-text' : 'text-fg')}>{brokenOfficial}</span> broken About links
          </span>
        </div>
        <div className="ml-auto flex flex-wrap items-center gap-2">
          {checkJob && <JobLine job={checkJob} compact className="w-48" />}
          <Button size="sm" variant="secondary" icon={<RefreshCw className={cn('size-3.5', checkJob && 'animate-spin')} />} disabled={Boolean(checkJob)} loading={check.isPending} onClick={() => check.mutate()}>
            {checkJob ? 'Checking…' : 'Check links now'}
          </Button>
          <Tooltip content={!m.canonical.length ? 'Set at least one official account first.' : undefined}>
            <span>
              <Button size="sm" variant="brand" icon={<Wand2 className="size-3.5" />} disabled={!m.canonical.length} onClick={() => setFixOpen(true)}>
                Fix all descriptions
              </Button>
            </span>
          </Tooltip>
        </div>
      </Card>

      {rep.error && (
        <Card>
          <ErrorState error={rep.error} onRetry={() => rep.refetch()} />
        </Card>
      )}

      <div className="grid grid-cols-12 items-start gap-4">
        <div className="col-span-12 xl:col-span-7">
          <SocialsEditor creator={c} counts={m.counts} total={m.total} />
        </div>
        <div className="col-span-12 xl:col-span-5">
          {rep.isLoading ? <Skeleton className="h-80" /> : <OfficialLinks creator={c} report={rep.data} />}
        </div>
      </div>

      {rep.isLoading ? (
        <>
          <Skeleton className="h-40" />
          <Skeleton className="h-80" />
        </>
      ) : (
        rep.data && (
          <>
            <PlatformUsage counts={m.counts} total={m.total} />
            <LinkMatrix rows={m.rows} platforms={m.platforms} />
          </>
        )
      )}

      <FixLinksDialog creator={c} open={fixOpen} onOpenChange={setFixOpen} connected={connected} />
    </div>
  )
}
