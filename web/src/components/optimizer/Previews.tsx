// How the draft packaging looks on YouTube: search, home, mobile and
// suggested surfaces, optionally next to the current packaging.
import { useState } from 'react'
import { Eye } from 'lucide-react'
import { cn } from '@/lib/format'
import { useLocalState } from '@/lib/hooks'
import { Card, CardBody, CardHeader, Segmented, Switch } from '@/components/ui'
import { YouTubePreview } from '@/components/domain'
import { useOptimizer } from './context'

type Surface = 'search' | 'home' | 'mobile' | 'suggested'
type Mode = Surface | 'all'

const LABEL: Record<Surface, string> = { search: 'Search', home: 'Home feed', mobile: 'Mobile', suggested: 'Suggested' }

export function Previews() {
  const { video, creator, draft, candidate, currentThumb, changed } = useOptimizer()
  const [mode, setMode] = useLocalState<Mode>('optimizer:preview-mode', 'all')
  const [compare, setCompare] = useState(false)
  const surfaces: Surface[] = mode === 'all' ? ['search', 'home', 'mobile', 'suggested'] : [mode]

  const props = (draftSide: boolean) => ({
    title: draftSide ? draft.title : video.title,
    thumbnail: draftSide ? (candidate?.src ?? currentThumb) : currentThumb,
    channel: creator.title,
    avatar: creator.avatarUrl,
    views: video.views,
    publishedAt: video.publishedAt,
    description: draftSide ? draft.description : video.description,
    durationSec: video.durationSec,
  })

  const one = (s: Surface, draftSide: boolean, label?: string) => (
    <figure key={`${s}-${draftSide}`} className={cn('min-w-0', s === 'search' ? 'w-full' : 'w-[360px] max-w-full')}>
      <figcaption className="mb-1.5 flex items-center gap-2 text-[11.5px] font-medium text-fg-3">
        {label ?? LABEL[s]}
      </figcaption>
      <div className="overflow-x-auto rounded-xl">
        <div className={cn(s === 'search' && 'min-w-[600px]')}>
          <YouTubePreview mode={s} {...props(draftSide)} />
        </div>
      </div>
    </figure>
  )

  return (
    <Card>
      <CardHeader
        title="Previews"
        subtitle={changed.length ? 'With your draft title, description and candidate thumbnail' : 'How the video looks on YouTube today'}
        icon={<Eye className="size-4" />}
        actions={
          <div className="flex flex-wrap items-center justify-end gap-3">
            <Switch checked={compare} onChange={setCompare} label={<span className="text-[12.5px] font-medium text-fg-2">Before / after</span>} className="items-center gap-2" />
            <Segmented
              size="sm"
              value={mode}
              onChange={setMode}
              options={[
                { value: 'all', label: 'All' },
                { value: 'search', label: 'Search' },
                { value: 'home', label: 'Home' },
                { value: 'mobile', label: 'Mobile' },
                { value: 'suggested', label: 'Suggested' },
              ]}
            />
          </div>
        }
      />
      <CardBody>
        <div className="flex flex-wrap items-start gap-5">
          {surfaces.flatMap((s) =>
            compare
              ? [
                  <div key={s} className={cn('flex min-w-0 flex-wrap gap-4', s === 'search' ? 'w-full flex-col' : '')}>
                    {one(s, false, `${LABEL[s]} · now`)}
                    {one(s, true, `${LABEL[s]} · draft`)}
                  </div>,
                ]
              : [one(s, true)],
          )}
        </div>
      </CardBody>
    </Card>
  )
}
