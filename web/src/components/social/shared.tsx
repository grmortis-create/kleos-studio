// Social (Instagram / TikTok) building blocks: element and platform meta,
// element rows and blocks on the 1-10 scale, the fixes list with sources.
import type { ReactNode } from 'react'
import { CalendarClock, Camera, Captions, ExternalLink, FileText, Hash, HeartPulse, Link2, Music2, Ratio, Repeat2, UserRound, type LucideIcon } from 'lucide-react'
import { cn, score as fmtScore } from '@/lib/format'
import type { SocialElement, SocialElementScore, SocialFix, SocialPlatform, SocialSource } from '@/lib/social'
import { Badge } from '@/components/ui'
import { CheckList, ScoreBar, ScoreRing } from '@/components/score'

export const SOCIAL_ELEMENTS: Record<SocialElement, { label: string; icon: LucideIcon; color: string; hint: string }> = {
  profile: { label: 'Profile', icon: UserRound, color: 'var(--s1)', hint: 'Name keyword, account type, photo, username' },
  bio: { label: 'Bio', icon: FileText, color: 'var(--s2)', hint: 'Length, topic keyword, call to action' },
  links: { label: 'Links', icon: Link2, color: 'var(--s5)', hint: 'Link in bio, goes to the own channel or site' },
  caption: { label: 'Captions', icon: Captions, color: 'var(--s3)', hint: 'Keyword and hook first, an ask, length' },
  hashtags: { label: 'Hashtags', icon: Hash, color: 'var(--s4)', hint: 'Count and topical tags' },
  format: { label: 'Format', icon: Ratio, color: 'var(--s7)', hint: '9:16, length sweet spots' },
  cadence: { label: 'Cadence', icon: CalendarClock, color: 'var(--s6)', hint: 'Posts per week' },
  engagement: { label: 'Engagement', icon: HeartPulse, color: 'var(--s8)', hint: 'Against 2026 benchmarks' },
  consistency: { label: 'Cross-platform', icon: Repeat2, color: 'var(--s1)', hint: 'Same handle, linked with YouTube' },
}

export const SOCIAL_ELEMENT_ORDER: SocialElement[] = ['profile', 'bio', 'links', 'caption', 'hashtags', 'format', 'cadence', 'engagement', 'consistency']

export const PLATFORM_META: Record<SocialPlatform, { label: string; icon: LucideIcon; color: string }> = {
  instagram: { label: 'Instagram', icon: Camera, color: '#d62976' },
  tiktok: { label: 'TikTok', icon: Music2, color: '#25c2c8' },
}

export const SOURCE_LABEL: Record<SocialSource, string> = {
  oauth: 'Connected',
  discovery: 'Public look-up',
  import: 'Data export',
  manual: 'Entered by hand',
}

export function PlatformIcon({ platform, className }: { platform: SocialPlatform; className?: string }) {
  const m = PLATFORM_META[platform]
  const Icon = m.icon
  return <Icon className={cn('size-4', className)} style={{ color: m.color }} />
}

export function SocialElementLabel({ element, className }: { element: SocialElement; className?: string }) {
  const m = SOCIAL_ELEMENTS[element]
  const Icon = m.icon
  return (
    <span className={cn('inline-flex items-center gap-1.5 text-[13px] text-fg-2', className)}>
      <span className="flex size-5 items-center justify-center rounded-md" style={{ background: `color-mix(in oklab, ${m.color}, transparent 82%)` }}>
        <Icon className="size-3" style={{ color: m.color }} />
      </span>
      {m.label}
    </span>
  )
}

/** Row: element · bar · score (clickable to open the details). */
export function SocialElementRow({ score, onClick, active }: { score: SocialElementScore; onClick?: () => void; active?: boolean }) {
  const Comp = onClick ? 'button' : 'div'
  const v = score.available ? score.score : 0
  return (
    <Comp
      onClick={onClick}
      title={score.summary}
      className={cn(
        'grid w-full grid-cols-[136px_1fr_44px] items-center gap-3 rounded-lg px-2 py-1.5 text-left',
        onClick && 'transition-colors hover:bg-surface-2',
        active && 'bg-surface-2',
      )}
    >
      <SocialElementLabel element={score.element} />
      <ScoreBar value={v} />
      <span className="text-right text-[13.5px] font-semibold tabular text-fg">{score.available ? fmtScore(v) : <span className="text-fg-3">n/a</span>}</span>
    </Comp>
  )
}

/** Ring + summary + checks of one element. */
export function SocialElementBlock({ score, defaultOpen = false, title }: { score: SocialElementScore; defaultOpen?: boolean; title?: ReactNode }) {
  const checks = score.checks ?? []
  const failing = checks.filter((c) => c.status === 'fail').length
  const warnings = checks.filter((c) => c.status === 'warn').length
  return (
    <details open={defaultOpen} className="group rounded-xl border border-line bg-surface">
      <summary className="flex cursor-pointer list-none items-center gap-3 px-4 py-3">
        <ScoreRing value={score.available ? score.score : 0} size={44} stroke={5} label="" />
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            {title ?? <SocialElementLabel element={score.element} className="text-[14px] font-semibold text-fg" />}
            {score.available && score.grade && <span className="rounded bg-surface-3 px-1.5 text-[11px] font-semibold text-fg-2">{score.grade}</span>}
          </div>
          <div className="mt-0.5 truncate text-[12.5px] text-fg-3">{score.summary}</div>
        </div>
        <span className="flex items-center gap-1.5 text-[12px] text-fg-3">
          {failing > 0 && <span className="text-critical-text">{failing} fail</span>}
          {warnings > 0 && <span>{warnings} warn</span>}
        </span>
      </summary>
      <div className="border-t border-line px-4 pb-2">
        <CheckList checks={checks} />
      </div>
    </details>
  )
}

/** Small source links of a rule. */
export function SourceLinks({ sources, className }: { sources: { title: string; url: string }[]; className?: string }) {
  if (!sources.length) return null
  return (
    <div className={cn('flex flex-wrap gap-x-3 gap-y-1', className)}>
      {sources.map((s) => (
        <a key={s.url} href={s.url} target="_blank" rel="noreferrer" title={s.title} className="inline-flex max-w-[280px] items-center gap-1 truncate text-[11.5px] text-fg-3 hover:text-accent">
          <ExternalLink className="size-3 shrink-0" />
          <span className="truncate">{s.title.split(' - ')[0].split(' (')[0]}</span>
        </a>
      ))}
    </div>
  )
}

const IMPACT_TONE = { high: 'critical', medium: 'warning', low: 'neutral' } as const

/** Failed / warning rules, most important first, with the fix and sources. */
export function FixList({ fixes, limit }: { fixes: SocialFix[]; limit?: number }) {
  const list = limit ? fixes.slice(0, limit) : fixes
  if (!list.length) return <p className="py-6 text-center text-[13px] text-fg-3">Every rule passes - nothing to fix.</p>
  return (
    <ul className="divide-y divide-[var(--line)]">
      {list.map((f) => (
        <li key={f.ruleId} className="flex gap-3 py-3">
          <span className="mt-1 size-2 shrink-0 rounded-full" style={{ background: f.status === 'fail' ? 'var(--critical)' : 'var(--warning)' }} aria-label={f.status} />
          <div className="min-w-0 flex-1 space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[13.5px] font-medium text-fg">{f.label}</span>
              <Badge tone={IMPACT_TONE[f.impact]}>{f.impact}</Badge>
              <SocialElementLabel element={f.element} className="text-[11.5px]" />
              {!!f.of && (
                <span className="text-[11.5px] text-fg-3 tabular">
                  {f.posts}/{f.of} posts
                </span>
              )}
            </div>
            {f.detail && <div className="text-[12.5px] text-fg-3">{f.detail}</div>}
            <div className="text-[12.5px] text-fg-2">
              <span className="font-medium text-accent">Fix · </span>
              {f.fix}
            </div>
            <SourceLinks sources={f.sources} />
          </div>
        </li>
      ))}
    </ul>
  )
}

/** Characters as the apps count them (code points). */
export function chars(s: string): number {
  return [...s].length
}

export function CharCount({ value, limit }: { value: string; limit: number }) {
  const n = chars(value)
  return (
    <span className={cn('text-[11.5px] tabular', n > limit ? 'font-semibold text-critical-text' : 'text-fg-3')}>
      {n}/{limit}
    </span>
  )
}
