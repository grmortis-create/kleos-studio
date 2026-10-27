// Description editor: textarea with a 5,000 counter, the "above the fold"
// preview, detected chapters / hashtags / links and the canonical socials
// block inserter.
import { useMemo, useRef } from 'react'
import { motion } from 'motion/react'
import { AlertCircle, Hash, Link2, ListOrdered, Share2 } from 'lucide-react'
import { toast } from 'sonner'
import { cn, compact } from '@/lib/format'
import { Badge, Button, CopyButton, Textarea, Tooltip } from '@/components/ui'
import { useOptimizer } from './context'
import {
  DESCRIPTION_LIMIT,
  FOLD_CHARS,
  canonicalSocials,
  charLen,
  extractLinks,
  hasGreek,
  insertSocialsBlock,
  parseChapters,
  parseHashtags,
  sliceChars,
  socialsBlock,
} from './utils'

export function DescriptionField() {
  const { draft, setField } = useOptimizer()
  const ref = useRef<HTMLTextAreaElement>(null)
  const len = charLen(draft.description)
  const over = len > DESCRIPTION_LIMIT
  const chapters = useMemo(() => parseChapters(draft.description), [draft.description])
  const hashtags = useMemo(() => parseHashtags(draft.description), [draft.description])
  const links = useMemo(() => extractLinks(draft.description), [draft.description])

  return (
    <div className="space-y-4">
      <div className="space-y-1.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <label htmlFor="opt-desc" className="text-[12.5px] font-medium text-fg-2">
            Draft description
          </label>
          <div className="flex items-center gap-1.5">
            <SocialsButton
              onInserted={(next) => {
                setField('description', next)
                requestAnimationFrame(() => {
                  const el = ref.current
                  if (el) el.scrollTop = el.scrollHeight
                })
              }}
            />
            <CopyButton text={draft.description} size="xs" variant="ghost" />
          </div>
        </div>
        <Textarea
          id="opt-desc"
          ref={ref}
          value={draft.description}
          onChange={(e) => setField('description', e.target.value)}
          rows={14}
          spellCheck
          lang={hasGreek(draft.description) ? 'el' : undefined}
          placeholder="Hook in the first two lines, then context, chapters, links and 3 hashtags."
          className={cn('min-h-[300px] resize-y text-[13.5px]', over && 'border-critical focus:border-critical')}
        />
        <LengthMeter value={len} limit={DESCRIPTION_LIMIT} />
      </div>

      <div className="flex flex-wrap gap-1.5">
        <Tooltip
          content={
            chapters.chapters.length
              ? chapters.valid
                ? chapters.chapters.map((c) => `${c.time} ${c.label}`).join(' · ')
                : chapters.problem
              : 'Add timestamps (0:00 Intro …) to get chapters in search and on the progress bar'
          }
        >
          <span>
            <Badge
              tone={chapters.chapters.length ? (chapters.valid ? 'good' : 'warning') : 'neutral'}
              icon={chapters.valid || !chapters.chapters.length ? <ListOrdered /> : <AlertCircle />}
            >
              {chapters.chapters.length ? `${chapters.chapters.length} chapters${chapters.valid ? '' : ' · invalid'}` : 'No chapters'}
            </Badge>
          </span>
        </Tooltip>
        <Tooltip
          content={
            hashtags.length
              ? hashtags.length > 15
                ? 'More than 15 hashtags: YouTube ignores all of them'
                : `${hashtags.slice(0, 3).join(' ')} show above the title`
              : 'Add 2-3 hashtags; the first three show above the title'
          }
        >
          <span>
            <Badge tone={hashtags.length === 0 ? 'neutral' : hashtags.length > 15 ? 'critical' : 'info'} icon={<Hash />}>
              {hashtags.length ? `${hashtags.length} hashtag${hashtags.length === 1 ? '' : 's'}` : 'No hashtags'}
            </Badge>
          </span>
        </Tooltip>
        <Badge tone={links.length ? 'info' : 'neutral'} icon={<Link2 />}>
          {links.length ? `${links.length} link${links.length === 1 ? '' : 's'}` : 'No links'}
        </Badge>
        {hashtags.slice(0, 3).map((h) => (
          <span key={h} className="inline-flex h-[22px] items-center rounded-md px-1.5 text-[11.5px] font-medium text-accent">
            {h}
          </span>
        ))}
      </div>

      <AboveTheFold text={draft.description} />
    </div>
  )
}

function LengthMeter({ value, limit }: { value: number; limit: number }) {
  const frac = Math.min(1, value / limit)
  const color = value > limit ? 'var(--critical)' : value > limit * 0.9 ? 'var(--warning)' : 'var(--accent)'
  return (
    <div className="flex items-center gap-3">
      <div className="h-1 flex-1 overflow-hidden rounded-full bg-surface-3">
        <motion.div className="h-full rounded-full" style={{ background: color }} animate={{ width: `${frac * 100}%` }} transition={{ duration: 0.25 }} />
      </div>
      <span className={cn('text-[12px] tabular', value > limit ? 'font-semibold text-critical-text' : 'text-fg-3')}>
        {compact(value)} / {compact(limit)}
      </span>
    </div>
  )
}

/** First ~150 characters as YouTube shows them before "…more". */
function AboveTheFold({ text }: { text: string }) {
  const len = charLen(text)
  const lines = sliceChars(text, 0, FOLD_CHARS).split('\n').slice(0, 3)
  const shown = lines.join('\n')
  const more = len > charLen(shown)
  return (
    <div className="overflow-hidden rounded-xl border border-line">
      <div className="flex items-center justify-between border-b border-line bg-surface-2 px-3 py-1.5 text-[11.5px] font-semibold tracking-[0.04em] text-fg-3 uppercase">
        Above the fold
        <span className="font-normal tracking-normal normal-case">First ~{FOLD_CHARS} characters, as shown under the video</span>
      </div>
      <div className="bg-[#0f0f0f] px-4 py-3 text-[13.5px] leading-5 whitespace-pre-wrap text-[#f1f1f1]" style={{ fontFamily: 'Roboto, Arial, sans-serif' }}>
        {shown.trim() ? shown : <span className="text-[#aaa]">The description is empty.</span>}
        {more && <span className="font-medium text-[#f1f1f1]"> …more</span>}
      </div>
    </div>
  )
}

/** Inserts (or replaces) the creator's canonical socials block. */
function SocialsButton({ onInserted }: { onInserted: (next: string) => void }) {
  const { creator, draft, greek } = useOptimizer()
  const block = useMemo(() => socialsBlock(creator.socials, greek), [creator.socials, greek])
  const count = canonicalSocials(creator.socials).length
  const has = draft.description.includes(block) && !!block
  if (!count)
    return (
      <Tooltip content="This creator has no canonical socials yet. Add them on the creator page (Links tab).">
        <span>
          <Button size="xs" variant="ghost" disabled icon={<Share2 className="size-3.5" />}>
            Insert socials block
          </Button>
        </span>
      </Tooltip>
    )
  return (
    <Tooltip content={<pre className="font-sans text-[12px] whitespace-pre-wrap">{block}</pre>}>
      <Button
        size="xs"
        variant={has ? 'ghost' : 'subtle'}
        icon={<Share2 className="size-3.5" />}
        onClick={() => {
          const next = insertSocialsBlock(draft.description, block)
          if (next === draft.description) {
            toast.message('The socials block is already up to date')
            return
          }
          onInserted(next)
          toast.success(`Socials block ${draft.description.includes('📲') ? 'replaced' : 'added'}`, { description: `${count} canonical links` })
        }}
      >
        {has ? 'Socials block ✓' : 'Insert socials block'}
      </Button>
    </Tooltip>
  )
}

export { SocialsButton }
