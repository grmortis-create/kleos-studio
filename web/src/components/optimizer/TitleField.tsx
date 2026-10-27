// Title editor: input with counter, truncation guides (mobile / search /
// hard limit) and a preview of where each surface cuts the title.
import { useRef } from 'react'
import { motion } from 'motion/react'
import { CheckCircle2, Scissors } from 'lucide-react'
import { cn } from '@/lib/format'
import { CopyButton, Input, Tooltip } from '@/components/ui'
import { useOptimizer } from './context'
import { TITLE_GUIDES, TITLE_LIMIT, charLen, hasGreek, sliceChars } from './utils'

export function TitleField() {
  const { draft, setField, base, dirty } = useOptimizer()
  const ref = useRef<HTMLInputElement>(null)
  const len = charLen(draft.title)
  const over = len > TITLE_LIMIT

  return (
    <div className="space-y-4">
      <div className="space-y-1.5">
        <div className="flex items-center justify-between gap-2">
          <label htmlFor="opt-title" className="text-[12.5px] font-medium text-fg-2">
            Draft title
          </label>
          <span className="flex items-center gap-2">
            <span className={cn('text-[12px] tabular', over ? 'font-semibold text-critical-text' : 'text-fg-3')}>
              {len} / {TITLE_LIMIT}
            </span>
            <CopyButton text={draft.title} size="xs" variant="ghost" />
          </span>
        </div>
        <Input
          id="opt-title"
          ref={ref}
          inputSize="lg"
          value={draft.title}
          onChange={(e) => setField('title', e.target.value)}
          placeholder="Write a title that makes people click"
          spellCheck
          lang={hasGreek(draft.title) ? 'el' : undefined}
          className={cn('font-medium', over && 'border-critical focus:border-critical')}
        />
        <TitleRuler length={len} />
      </div>

      <CutPreview title={draft.title} />

      {dirty.title && (
        <div className="rounded-lg border border-dashed border-line px-3 py-2 text-[12.5px] text-fg-3">
          <span className="font-medium text-fg-2">Live now: </span>
          {base.title || <em>empty</em>}
          <button
            className="ml-2 font-medium text-accent hover:underline"
            onClick={() => {
              setField('title', base.title)
              ref.current?.focus()
            }}
          >
            Restore
          </button>
        </div>
      )}
    </div>
  )
}

/** 0-100 ruler with guide marks at the mobile, search and hard limits. */
function TitleRuler({ length }: { length: number }) {
  const max = Math.max(TITLE_LIMIT, length)
  const pct = (n: number) => `${(Math.min(n, max) / max) * 100}%`
  const color = length > TITLE_LIMIT ? 'var(--critical)' : length > 70 ? 'var(--warning)' : length < 20 ? 'var(--serious)' : 'var(--accent)'
  return (
    <div className="pt-1 pb-4">
      <div className="relative h-1.5 rounded-full bg-surface-3">
        <motion.div
          className="absolute inset-y-0 left-0 rounded-full"
          style={{ background: color }}
          animate={{ width: pct(length) }}
          transition={{ type: 'spring', stiffness: 380, damping: 36 }}
        />
        {TITLE_GUIDES.map((g) => (
          <Tooltip key={g.at} content={`${g.hint} (~${g.at} characters)`}>
            <span className="absolute -top-1 h-3.5 w-px bg-fg-3" style={{ left: pct(g.at) }}>
              <span
                className={cn(
                  'absolute top-4 -translate-x-1/2 text-[10.5px] whitespace-nowrap tabular',
                  length > g.at ? 'font-medium text-fg-2' : 'text-fg-3',
                  g.at === TITLE_LIMIT && 'translate-x-[-100%]',
                )}
              >
                {g.label} {g.at}
              </span>
            </span>
          </Tooltip>
        ))}
      </div>
    </div>
  )
}

/** How the title reads on each surface (and how much gets cut). */
function CutPreview({ title }: { title: string }) {
  const len = charLen(title)
  const rows = TITLE_GUIDES.filter((g) => g.at < TITLE_LIMIT)
  return (
    <div className="overflow-hidden rounded-xl border border-line">
      <div className="flex items-center justify-between border-b border-line bg-surface-2 px-3 py-1.5 text-[11.5px] font-semibold tracking-[0.04em] text-fg-3 uppercase">
        Where it cuts
        <span className="font-normal tracking-normal normal-case">Approximate, depends on letter widths</span>
      </div>
      <div className="divide-y divide-[var(--line)]">
        {rows.map((g) => {
          const cut = len > g.at
          return (
            <div key={g.at} className="grid grid-cols-[86px_1fr_auto] items-center gap-3 px-3 py-2">
              <span className="text-[12px] font-medium text-fg-3">
                {g.label} <span className="tabular">~{g.at}</span>
              </span>
              <span className="min-w-0 truncate text-[13px] text-fg" title={title}>
                {cut ? (
                  <>
                    {sliceChars(title, 0, g.at).trimEnd()}
                    <span className="text-fg-3">…</span>
                    <span className="ml-1 text-fg-3 line-through decoration-[var(--critical)]/60">{sliceChars(title, g.at)}</span>
                  </>
                ) : (
                  title || <span className="text-fg-3">Empty title</span>
                )}
              </span>
              {cut ? (
                <span className="inline-flex items-center gap-1 text-[11.5px] font-medium text-fg-2 tabular">
                  <Scissors className="size-3.5 text-[var(--warning)]" />
                  {len - g.at} cut
                </span>
              ) : (
                <span className="inline-flex items-center gap-1 text-[11.5px] text-good-text">
                  <CheckCircle2 className="size-3.5" />
                  fits
                </span>
              )}
            </div>
          )
        })}
      </div>
    </div>
  )
}
