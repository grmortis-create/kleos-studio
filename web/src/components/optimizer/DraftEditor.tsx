// The main editor card: element tiles, current → draft score header, the
// field editor of the selected element and its live rubric checks.
import { useState } from 'react'
import { ListChecks, RotateCcw } from 'lucide-react'
import { cn } from '@/lib/format'
import { ELEMENTS } from '@/lib/meta'
import type { VideoElement } from '@/lib/types'
import { BandBadge, CheckList, ElementLabel } from '@/components/score'
import { Button, Card, Skeleton } from '@/components/ui'
import { useOptimizer } from './context'
import { ElementTabs, ScoreTransition } from './ScoreBits'
import { TitleField } from './TitleField'
import { DescriptionField } from './DescriptionField'
import { TagsField } from './TagsField'
import { ThumbnailField } from './ThumbnailField'
import { LinksField } from './LinksField'
import type { ChangeField } from './utils'

const FIELD_OF: Record<VideoElement, ChangeField> = {
  title: 'title',
  thumbnail: 'thumbnail',
  description: 'description',
  tags: 'tags',
  links: 'description',
}

export function DraftEditor() {
  const { tab } = useOptimizer()
  return (
    <Card className="overflow-hidden">
      <div className="p-2.5">
        <ElementTabs />
      </div>
      <div className="border-t border-line">
        <ElementHeader el={tab} />
        <div key={tab} className="px-5 pb-5 animate-fade-in">
          {tab === 'title' && <TitleField />}
          {tab === 'description' && <DescriptionField />}
          {tab === 'tags' && <TagsField />}
          {tab === 'thumbnail' && <ThumbnailField />}
          {tab === 'links' && <LinksField />}
        </div>
        <LiveChecks el={tab} />
      </div>
    </Card>
  )
}

function ElementHeader({ el }: { el: VideoElement }) {
  const { current, live, dirty, resetField, candidate } = useOptimizer()
  const field = FIELD_OF[el]
  const cur = current?.[el]
  const now = live?.[el]
  const curScore = cur?.available !== false ? (cur?.score ?? 0) : 0
  const nowScore = now?.available !== false ? (now?.score ?? 0) : 0
  const isDirty = dirty[field]
  const resetLabel = field === 'thumbnail' ? 'Clear candidate' : el === 'links' ? 'Reset description' : `Reset ${ELEMENTS[el].label.toLowerCase()}`
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 px-5 pt-4 pb-3">
      <div className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1.5">
        <ElementLabel element={el} className="text-[14px] font-semibold text-fg" />
        {current || live ? (
          <>
            {isDirty ? (
              <ScoreTransition from={curScore} to={nowScore} />
            ) : (
              <span className="text-[13.5px] font-semibold text-fg tabular">{nowScore > 0 ? nowScore.toFixed(1) : '–'}</span>
            )}
            <BandBadge value={nowScore} />
          </>
        ) : (
          <Skeleton className="h-5 w-40" />
        )}
        {el === 'thumbnail' && candidate && <span className="text-[12px] text-fg-3">with candidate “{candidate.label}”</span>}
      </div>
      <Button
        size="xs"
        variant="ghost"
        icon={<RotateCcw className="size-3.5" />}
        onClick={() => resetField(field)}
        className={cn('transition-opacity', isDirty ? 'opacity-100' : 'pointer-events-none opacity-0')}
        tabIndex={isDirty ? 0 : -1}
      >
        {resetLabel}
      </Button>
    </div>
  )
}

function LiveChecks({ el }: { el: VideoElement }) {
  const { live, scoring } = useOptimizer()
  const [showPassed, setShowPassed] = useState(false)
  const es = live?.[el]
  const checks = es?.checks ?? []
  const failing = checks.filter((c) => c.status === 'fail').length
  const warn = checks.filter((c) => c.status === 'warn').length
  const passed = checks.filter((c) => c.status === 'pass').length
  return (
    <div className="border-t border-line bg-surface-2/40 px-5 pt-3.5 pb-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-[12.5px] font-semibold text-fg-2">
          <ListChecks className="size-4 text-fg-3" />
          Live checks
          <span className={cn('text-[11.5px] font-normal text-fg-3 transition-opacity', scoring ? 'opacity-100' : 'opacity-0')}>updating…</span>
        </div>
        <div className="flex items-center gap-3 text-[12px] text-fg-3">
          {failing > 0 && <span className="text-critical-text">{failing} failing</span>}
          {warn > 0 && <span>{warn} warnings</span>}
          {passed > 0 && (
            <button className="hover:text-fg" onClick={() => setShowPassed((v) => !v)}>
              {showPassed ? 'Hide' : 'Show'} {passed} passed
            </button>
          )}
        </div>
      </div>
      <div className={cn('transition-opacity', scoring && 'opacity-70')}>
        {!es ? (
          <div className="space-y-2 py-2">
            <Skeleton className="h-10" />
            <Skeleton className="h-10" />
          </div>
        ) : es.available === false ? (
          <p className="py-2 text-[13px] text-fg-3">{es.summary || 'Not available for this video yet.'}</p>
        ) : (
          <CheckList checks={checks} hidePassed={!showPassed} />
        )}
      </div>
    </div>
  )
}
