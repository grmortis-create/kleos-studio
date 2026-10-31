// Tags editor: TagInput, total length vs the 500 limit (as YouTube counts
// it), duplicate detection (case / accent insensitive) and copy as a list.
import { useMemo } from 'react'
import { motion } from 'motion/react'
import { CircleAlert, Eraser, Info } from 'lucide-react'
import { cn } from '@/lib/format'
import { Badge, Button, CopyButton, TagInput, Tooltip } from '@/components/ui'
import { useOptimizer } from './context'
import { TagRanks } from './TagRanks'
import { TAGS_LIMIT, charLen, dedupeTags, duplicateTags, hasGreek, tagsLength } from './utils'

export function TagsField() {
  const { draft, setField, video, dirty, base } = useOptimizer()
  const tags = draft.tags
  const total = tagsLength(tags)
  const dups = useMemo(() => duplicateTags(tags), [tags])
  const greek = tags.filter(hasGreek).length
  const unknown = !video.tagsKnown && !dirty.tags && base.tags.length === 0

  return (
    <div className="space-y-4">
      {unknown && (
        <div className="flex gap-2.5 rounded-xl border border-line bg-surface-2 px-3.5 py-2.5 text-[12.5px] text-fg-2">
          <Info className="mt-0.5 size-4 shrink-0 text-fg-3" />
          <span>
            The tags of this video could not be read (keyless mode hides them). Add the tags you use in YouTube Studio to score them, or
            connect a YouTube API key in Settings.
          </span>
        </div>
      )}

      <div className="space-y-1.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-[12.5px] font-medium text-fg-2">Draft tags</span>
          <div className="flex items-center gap-1.5">
            {dups.size > 0 && (
              <Button size="xs" variant="subtle" icon={<Eraser className="size-3.5" />} onClick={() => setField('tags', dedupeTags(tags))}>
                Remove duplicates
              </Button>
            )}
            <CopyButton text={tags.join(', ')} label="Copy as comma list" size="xs" variant="ghost" />
          </div>
        </div>
        <TagInput
          value={tags}
          onChange={(v) => setField('tags', v)}
          placeholder={tags.length ? 'Add a tag and press Enter (comma-separated paste works)' : 'Primary keyword first, then variants, Greeklish, English'}
          className="min-h-[52px]"
        />
        <TagsMeter total={total} />
      </div>

      <div className="flex flex-wrap items-center gap-1.5 text-[12px] text-fg-3">
        <Badge>{tags.length} tags</Badge>
        {tags.length > 0 && (
          <Badge tone="info">
            {greek} Greek · {tags.length - greek} Latin / Greeklish
          </Badge>
        )}
        {dups.size > 0 && (
          <Badge tone="critical" icon={<CircleAlert />}>
            {dups.size} duplicated
          </Badge>
        )}
      </div>

      {tags.length > 0 && (
        <div className="overflow-hidden rounded-xl border border-line">
          <div className="flex items-center justify-between border-b border-line bg-surface-2 px-3 py-1.5 text-[11.5px] font-semibold tracking-[0.04em] text-fg-3 uppercase">
            Tag order
            <span className="font-normal tracking-normal normal-case">The first tags weigh most · duplicates in red</span>
          </div>
          <ol className="flex flex-wrap gap-1.5 p-3">
            {tags.map((t, i) => {
              const dup = dups.get(i)
              return (
                <li key={`${t}-${i}`}>
                  <Tooltip content={dup ? `Duplicate (${dup}× ignoring case and accents)` : `${charLen(t)} characters`}>
                    <span
                      className={cn(
                        'inline-flex h-7 items-center gap-1.5 rounded-lg border px-2 text-[12.5px]',
                        dup
                          ? 'border-[color-mix(in_oklab,var(--critical),transparent_50%)] bg-[color-mix(in_oklab,var(--critical),transparent_86%)] text-critical-text'
                          : 'border-line bg-surface-2 text-fg',
                      )}
                    >
                      <span className="text-[10.5px] text-fg-3 tabular">{i + 1}</span>
                      {t}
                      <button
                        type="button"
                        aria-label={`Remove ${t}`}
                        className="text-fg-3 hover:text-fg"
                        onClick={() => setField('tags', tags.filter((_, j) => j !== i))}
                      >
                        ×
                      </button>
                    </span>
                  </Tooltip>
                </li>
              )
            })}
          </ol>
        </div>
      )}
      <TagRanks videoId={video.id} hasTags={video.tags.length > 0} />
    </div>
  )
}

function TagsMeter({ total }: { total: number }) {
  const frac = Math.min(1, total / TAGS_LIMIT)
  const color = total > TAGS_LIMIT ? 'var(--critical)' : total > 450 ? 'var(--warning)' : total < 120 ? 'var(--serious)' : 'var(--good)'
  return (
    <div className="flex items-center gap-3">
      <div className="relative h-1.5 flex-1 overflow-hidden rounded-full bg-surface-3">
        <motion.div className="h-full rounded-full" style={{ background: color }} animate={{ width: `${frac * 100}%` }} transition={{ duration: 0.25 }} />
      </div>
      <Tooltip content="YouTube counts commas and adds 2 quote characters for each multi-word tag.">
        <span className={cn('cursor-help text-[12px] tabular', total > TAGS_LIMIT ? 'font-semibold text-critical-text' : 'text-fg-3')}>
          {total} / {TAGS_LIMIT}
        </span>
      </Tooltip>
    </div>
  )
}
