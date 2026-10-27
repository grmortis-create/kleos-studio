// Small score visuals of the optimizer: animated numbers, "current → draft"
// transitions and the element tab strip with live scores.
import { useEffect, useRef } from 'react'
import { motion } from 'motion/react'
import { ArrowRight, Loader2 } from 'lucide-react'
import { BAND_LABEL, bandColor, bandOf, cn, score as fmtScore } from '@/lib/format'
import { ELEMENTS, VIDEO_ELEMENTS } from '@/lib/meta'
import type { VideoElement } from '@/lib/types'
import { Delta, ScoreBar } from '@/components/score'
import { Kbd, Tooltip } from '@/components/ui'
import { useOptimizer } from './context'
import { elScore } from './utils'

/** A score number that flips softly when it changes (CSS keyframes, keyed by value). */
export function AnimatedScore({ value, className }: { value: number; className?: string }) {
  const text = fmtScore(value)
  const first = useRef(true)
  useEffect(() => {
    first.current = false
  }, [])
  return (
    <span className={cn('relative inline-flex tabular', className)}>
      <span key={text} className={first.current ? undefined : 'animate-fade-in'}>
        {text}
      </span>
    </span>
  )
}

/** "6.2 → 7.4  ↗ +1.2" with band dots. */
export function ScoreTransition({ from, to, className, size = 'md' }: { from: number; to: number; className?: string; size?: 'sm' | 'md' }) {
  const changed = Math.abs(to - from) >= 0.05
  return (
    <span className={cn('inline-flex items-center gap-1.5 font-semibold tabular', size === 'sm' ? 'text-[12px]' : 'text-[13.5px]', className)}>
      <span className="inline-flex items-center gap-1 text-fg-3">
        <span className="size-1.5 rounded-full" style={{ background: bandColor(from) }} />
        {fmtScore(from)}
      </span>
      <ArrowRight className="size-3 text-fg-3" />
      <span className="inline-flex items-center gap-1 text-fg">
        <span className="size-1.5 rounded-full" style={{ background: bandColor(to) }} />
        <AnimatedScore value={to} />
      </span>
      {changed && <Delta value={to - from} className={size === 'sm' ? 'text-[11.5px]' : undefined} />}
    </span>
  )
}

/** Element tabs as score tiles (live draft score, delta, meter). */
export function ElementTabs() {
  const { tab, setTab, current, live, dirty, scoring } = useOptimizer()
  return (
    <div role="tablist" aria-label="Element" className="grid grid-cols-5 gap-1.5">
      {VIDEO_ELEMENTS.map((el, i) => {
        const m = ELEMENTS[el]
        const Icon = m.icon
        const cur = elScore(current, el)
        const now = elScore(live, el)
        const active = tab === el
        const edited = isEdited(el, dirty)
        return (
          <Tooltip
            key={el}
            content={
              <span className="flex items-center gap-2">
                {m.hint}
                <Kbd>{i + 1}</Kbd>
              </span>
            }
          >
            <button
              role="tab"
              aria-selected={active}
              onClick={() => setTab(el)}
              className={cn(
                'group relative min-w-0 rounded-xl border px-2.5 pt-2 pb-2.5 text-left transition-[background,border-color,box-shadow] duration-150',
                active
                  ? 'border-line-strong bg-surface-2 shadow-[0_1px_0_rgba(255,255,255,0.04)_inset]'
                  : 'border-transparent hover:border-line hover:bg-surface-2/60',
              )}
            >
              <span className="flex items-center gap-1.5">
                <Icon className="size-3.5 shrink-0" style={{ color: m.color }} />
                <span className={cn('truncate text-[12.5px] font-medium', active ? 'text-fg' : 'text-fg-2')}>{m.label}</span>
                {edited && <span className="ml-auto size-1.5 shrink-0 rounded-full bg-accent" aria-label="edited" />}
              </span>
              <span className="mt-1.5 flex items-baseline gap-1.5">
                <AnimatedScore value={now} className="text-[19px] leading-none font-semibold text-fg" />
                <span className="min-w-0 truncate">
                  {scoring && edited ? (
                    <Loader2 className="inline size-3 animate-spin text-fg-3" />
                  ) : Math.abs(now - cur) >= 0.05 && cur > 0 ? (
                    <Delta value={now - cur} className="text-[11px]" />
                  ) : (
                    <span className="hidden text-[11px] text-fg-3 sm:inline">{now > 0 ? BAND_LABEL[bandOf(now)] : 'n/a'}</span>
                  )}
                </span>
              </span>
              <ScoreBar value={now} height={3} className="mt-2" />
              {active && (
                <motion.span layoutId="opt-tab-underline" className="absolute inset-x-3 -bottom-px h-[2px] rounded-full bg-accent" />
              )}
            </button>
          </Tooltip>
        )
      })}
    </div>
  )
}

function isEdited(el: VideoElement, dirty: ReturnType<typeof useOptimizer>['dirty']): boolean {
  if (el === 'links') return dirty.description
  return dirty[el]
}
