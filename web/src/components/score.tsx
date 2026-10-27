// Score visuals: every 1-10 rating in the studio is shown with these, so the
// band color is always paired with a number and a label (never color alone).
import type { ReactNode } from 'react'
import { motion } from 'motion/react'
import { AlertCircle, ArrowDownRight, ArrowUpRight, CheckCircle2, Info, MinusCircle, XCircle } from 'lucide-react'
import { BAND_LABEL, bandColor, bandOf, cn, score as fmtScore } from '@/lib/format'
import { ELEMENTS } from '@/lib/meta'
import type { Check, Element, ElementScore } from '@/lib/types'
import { Tooltip } from './ui'

/** Circular gauge for a 1-10 score. */
export function ScoreRing({
  value,
  size = 112,
  stroke = 10,
  label,
  sublabel,
  className,
  animate = true,
}: {
  value: number
  size?: number
  stroke?: number
  label?: ReactNode
  sublabel?: ReactNode
  className?: string
  animate?: boolean
}) {
  const r = (size - stroke) / 2
  const c = 2 * Math.PI * r
  const has = value > 0
  const frac = has ? Math.max(0.02, Math.min(1, (value - 1) / 9)) : 0
  const color = bandColor(value)
  return (
    <div className={cn('relative inline-flex shrink-0 items-center justify-center', className)} style={{ width: size, height: size }}>
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} className="-rotate-90" aria-hidden>
        <circle cx={size / 2} cy={size / 2} r={r} fill="none" stroke="var(--surface-3)" strokeWidth={stroke} />
        {has && (
          <motion.circle
            cx={size / 2}
            cy={size / 2}
            r={r}
            fill="none"
            stroke={color}
            strokeWidth={stroke}
            strokeLinecap="round"
            strokeDasharray={c}
            initial={animate ? { strokeDashoffset: c } : false}
            animate={{ strokeDashoffset: c * (1 - frac) }}
            transition={{ duration: 0.9, ease: [0.2, 0.8, 0.2, 1] }}
          />
        )}
      </svg>
      <div className="absolute inset-0 flex flex-col items-center justify-center" role="img" aria-label={has ? `${value.toFixed(1)} out of 10` : 'Not scored'}>
        <span className="font-semibold tracking-tight text-fg" style={{ fontSize: size * 0.28, lineHeight: 1 }}>
          {fmtScore(value)}
        </span>
        {label !== undefined ? (
          <span className="mt-1 text-[11px] font-medium text-fg-3" style={{ fontSize: Math.max(10, size * 0.095) }}>
            {label}
          </span>
        ) : (
          has && (
            <span className="mt-1 font-medium text-fg-3" style={{ fontSize: Math.max(10, size * 0.095) }}>
              / 10
            </span>
          )
        )}
        {sublabel}
      </div>
    </div>
  )
}

/** Compact score: colored dot + number (+ optional band label). */
export function ScorePill({
  value,
  showLabel = false,
  size = 'md',
  className,
}: {
  value: number | undefined
  showLabel?: boolean
  size?: 'sm' | 'md' | 'lg'
  className?: string
}) {
  const v = value ?? 0
  const has = v > 0
  const band = bandOf(v)
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 rounded-md border border-line bg-surface-2 font-semibold tabular text-fg',
        size === 'sm' && 'h-6 px-1.5 text-[12px]',
        size === 'md' && 'h-7 px-2 text-[13px]',
        size === 'lg' && 'h-9 px-2.5 text-[16px]',
        className,
      )}
      title={has ? `${v.toFixed(1)} / 10 · ${BAND_LABEL[band]}` : 'Not scored'}
    >
      <span className="size-2 rounded-full" style={{ background: has ? bandColor(v) : 'var(--fg-3)' }} />
      {fmtScore(v)}
      {showLabel && has && <span className="text-[11.5px] font-medium text-fg-3">{BAND_LABEL[band]}</span>}
    </span>
  )
}

/** Band badge with icon + label (status never by color alone). */
export function BandBadge({ value, className }: { value: number; className?: string }) {
  if (!value) return <span className={cn('text-xs text-fg-3', className)}>Not scored</span>
  const band = bandOf(value)
  const Icon = band === 'good' ? CheckCircle2 : band === 'warning' ? Info : band === 'serious' ? AlertCircle : XCircle
  return (
    <span className={cn('inline-flex items-center gap-1 text-[12px] font-medium text-fg-2', className)}>
      <Icon className="size-3.5" style={{ color: bandColor(value) }} />
      {BAND_LABEL[band]}
    </span>
  )
}

/** Horizontal meter. Track is a lighter step of the fill. */
export function ScoreBar({ value, className, height = 6, color }: { value: number; className?: string; height?: number; color?: string }) {
  const has = value > 0
  const w = has ? Math.max(3, Math.min(100, value * 10)) : 0
  const c = color ?? bandColor(value)
  return (
    <div
      className={cn('w-full overflow-hidden rounded-full', className)}
      style={{ height, background: has ? `color-mix(in oklab, ${c}, transparent 82%)` : 'var(--surface-3)' }}
    >
      <motion.div
        className="h-full rounded-full"
        style={{ background: c }}
        initial={{ width: 0 }}
        animate={{ width: `${w}%` }}
        transition={{ duration: 0.7, ease: [0.2, 0.8, 0.2, 1] }}
      />
    </div>
  )
}

/** Element label with its icon and series color swatch. */
export function ElementLabel({ element, className, short }: { element: Element; className?: string; short?: boolean }) {
  const m = ELEMENTS[element]
  const Icon = m.icon
  return (
    <span className={cn('inline-flex items-center gap-1.5 text-[13px] text-fg-2', className)}>
      <span className="flex size-5 items-center justify-center rounded-md" style={{ background: `color-mix(in oklab, ${m.color}, transparent 82%)` }}>
        <Icon className="size-3" style={{ color: m.color }} />
      </span>
      {short ? m.short : m.label}
    </span>
  )
}

/** Row: element · bar · score. */
export function ElementRow({ element, value, onClick, active }: { element: Element; value: number; onClick?: () => void; active?: boolean }) {
  const Comp = onClick ? 'button' : 'div'
  return (
    <Comp
      onClick={onClick}
      className={cn(
        'grid w-full grid-cols-[132px_1fr_44px] items-center gap-3 rounded-lg px-2 py-1.5 text-left',
        onClick && 'transition-colors hover:bg-surface-2',
        active && 'bg-surface-2',
      )}
    >
      <ElementLabel element={element} />
      <ScoreBar value={value} />
      <span className="text-right text-[13.5px] font-semibold tabular text-fg">{fmtScore(value)}</span>
    </Comp>
  )
}

/** Signed delta, colored by direction (up is good for scores). */
export function Delta({ value, digits = 1, suffix = '', className, invert }: { value: number; digits?: number; suffix?: string; className?: string; invert?: boolean }) {
  if (!value || Math.abs(value) < 10 ** -digits / 2) return <span className={cn('text-xs text-fg-3', className)}>±0{suffix}</span>
  const up = value > 0
  const good = invert ? !up : up
  const Icon = up ? ArrowUpRight : ArrowDownRight
  return (
    <span className={cn('inline-flex items-center gap-0.5 text-[12px] font-semibold tabular', good ? 'text-good-text' : 'text-critical-text', className)}>
      <Icon className="size-3.5" />
      {up ? '+' : '−'}
      {Math.abs(value).toFixed(digits)}
      {suffix}
    </span>
  )
}

const checkIcon = {
  pass: { Icon: CheckCircle2, color: 'var(--good)' },
  warn: { Icon: AlertCircle, color: 'var(--warning)' },
  fail: { Icon: XCircle, color: 'var(--critical)' },
  info: { Icon: MinusCircle, color: 'var(--fg-3)' },
}

/** List of rubric checks with status icon, measured detail and fix. */
export function CheckList({ checks, compact, hidePassed }: { checks: Check[] | null | undefined; compact?: boolean; hidePassed?: boolean }) {
  const order = { fail: 0, warn: 1, info: 2, pass: 3 }
  const impact = { high: 0, medium: 1, low: 2 }
  const list = [...(checks ?? [])]
    .filter((c) => !hidePassed || c.status !== 'pass')
    .sort((a, b) => order[a.status] - order[b.status] || impact[a.impact] - impact[b.impact])
  if (!list.length) return <p className="py-2 text-[13px] text-fg-3">{hidePassed ? 'Every check passes.' : 'No checks.'}</p>
  return (
    <ul className="divide-y divide-[var(--line)]">
      {list.map((c) => {
        const { Icon, color } = checkIcon[c.status]
        return (
          <li key={c.id} className={cn('flex gap-3', compact ? 'py-2' : 'py-2.5')}>
            <Icon className="mt-0.5 size-4 shrink-0" style={{ color }} aria-label={c.status} />
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5">
                <span className="text-[13.5px] font-medium text-fg">{c.label}</span>
                <span className="flex items-center gap-2 text-[11.5px] text-fg-3">
                  {c.impact !== 'low' && c.status !== 'pass' && (
                    <span className={cn('rounded px-1 font-semibold uppercase', c.impact === 'high' ? 'text-critical-text' : 'text-fg-2')}>{c.impact}</span>
                  )}
                  {c.max > 0 && (
                    <span className="tabular">
                      {Number(c.points.toFixed(1))}/{Number(c.max.toFixed(1))}
                    </span>
                  )}
                </span>
              </div>
              {c.detail && <div className="mt-0.5 text-[12.5px] text-fg-3">{c.detail}</div>}
              {c.fix && c.status !== 'pass' && !compact && (
                <div className="mt-1 text-[12.5px] text-fg-2">
                  <span className="font-medium text-accent">Fix · </span>
                  {c.fix}
                </div>
              )}
            </div>
          </li>
        )
      })}
    </ul>
  )
}

/** Card-like block for one element score: ring + summary + checks. */
export function ElementScoreBlock({ score, title, defaultOpen = true, hidePassed }: { score: ElementScore; title?: ReactNode; defaultOpen?: boolean; hidePassed?: boolean }) {
  const failing = (score.checks ?? []).filter((c) => c.status === 'fail').length
  const warnings = (score.checks ?? []).filter((c) => c.status === 'warn').length
  return (
    <details open={defaultOpen} className="group rounded-xl border border-line bg-surface">
      <summary className="flex cursor-pointer list-none items-center gap-3 px-4 py-3">
        <ScoreRing value={score.available ? score.score : 0} size={46} stroke={5} label="" />
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            {title ?? <ElementLabel element={score.element} className="text-[14px] font-semibold text-fg" />}
            {score.grade && score.available && <span className="rounded bg-surface-3 px-1.5 text-[11px] font-semibold text-fg-2">{score.grade}</span>}
          </div>
          <div className="mt-0.5 truncate text-[12.5px] text-fg-3">
            {score.available ? score.summary || `${failing} failing · ${warnings} warnings` : 'Not available for this video'}
          </div>
        </div>
        <span className="flex items-center gap-1.5 text-[12px] text-fg-3">
          {failing > 0 && <span className="text-critical-text">{failing} fail</span>}
          {warnings > 0 && <span>{warnings} warn</span>}
        </span>
      </summary>
      <div className="border-t border-line px-4 pb-2">
        <CheckList checks={score.checks} hidePassed={hidePassed} />
      </div>
    </details>
  )
}

/** Mini 5-cell heat strip of element scores (title → links). */
export function ElementStrip({ scores, className }: { scores: Partial<Record<Element, number>>; className?: string }) {
  const els: Element[] = ['title', 'thumbnail', 'description', 'tags', 'links']
  return (
    <div className={cn('flex gap-1', className)}>
      {els.map((e) => {
        const v = scores[e] ?? 0
        return (
          <Tooltip key={e} content={`${ELEMENTS[e].label}: ${fmtScore(v)}`}>
            <span
              className="flex h-6 w-8 items-center justify-center rounded-md text-[11px] font-semibold tabular"
              style={{
                background: v > 0 ? `color-mix(in oklab, ${bandColor(v)}, transparent 80%)` : 'var(--surface-3)',
                color: 'var(--fg)',
              }}
            >
              {fmtScore(v)}
            </span>
          </Tooltip>
        )
      })}
    </div>
  )
}
