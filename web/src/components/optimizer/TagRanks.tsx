// Where the video ranks in the YouTube search for its first tags (checked
// every day for the connected channels, or now with one click).
import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { ArrowDown, ArrowUp, Minus, RefreshCw, Search } from 'lucide-react'
import { api } from '@/lib/api'
import { cn, date } from '@/lib/format'
import { trackJob } from '@/lib/live'
import { Button, Tooltip } from '@/components/ui'

export function TagRanks({ videoId, hasTags }: { videoId: string; hasTags: boolean }) {
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['tag-ranks', videoId], queryFn: () => api.tagRanks(videoId), staleTime: 60_000 })
  const [checking, setChecking] = useState(false)
  const rows = q.data?.tags ?? []
  const day = rows.reduce((d, r) => (r.day > d ? r.day : d), '')

  const check = async () => {
    setChecking(true)
    try {
      const job = await api.checkTagRanks(videoId)
      trackJob(job, {
        success: 'Search ranks updated',
        onDone: () => {
          setChecking(false)
          qc.invalidateQueries({ queryKey: ['tag-ranks', videoId] })
        },
      })
    } catch (e) {
      setChecking(false)
      toast.error('Could not check the ranks', { description: (e as Error).message })
    }
  }

  return (
    <div className="space-y-2.5 rounded-xl border border-line bg-surface-2 p-3.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <div className="flex items-center gap-1.5 text-[13px] font-semibold text-fg">
            <Search className="size-3.5" />
            Search rank of the first tags
          </div>
          <div className="text-[11.5px] text-fg-3">
            {day ? `Checked ${date(day)}. ` : ''}Position of this video in the YouTube search for each tag (top 50, Greece). Connected channels are
            checked every day.
          </div>
        </div>
        <Button size="sm" variant="secondary" loading={checking} disabled={!hasTags} icon={<RefreshCw className="size-3.5" />} onClick={check}>
          Check now
        </Button>
      </div>
      {rows.length === 0 ? (
        <p className="text-[12px] text-fg-3">{hasTags ? 'Not checked yet.' : 'This video has no tags yet.'}</p>
      ) : (
        <ul className="divide-y divide-[var(--line)]">
          {rows.map((r) => {
            const moved = r.prev && r.rank ? r.prev - r.rank : 0
            return (
              <li key={r.tag} className="flex items-center gap-3 py-1.5 text-[12.5px]">
                <span className="min-w-0 flex-1 truncate text-fg-2">{r.tag}</span>
                <Tooltip content={r.history.map((h) => `${h.day}: ${h.rank ? '#' + h.rank : 'not in top 50'}`).join('\n')}>
                  <span className={cn('w-20 text-right font-semibold tabular', r.rank === 0 ? 'text-fg-3' : r.rank <= 10 ? 'text-good-text' : 'text-fg')}>
                    {r.rank ? `#${r.rank}` : 'not in top 50'}
                  </span>
                </Tooltip>
                <span className="flex w-12 items-center justify-end gap-0.5 text-[11.5px] tabular">
                  {moved > 0 ? (
                    <span className="flex items-center text-good-text">
                      <ArrowUp className="size-3" />
                      {moved}
                    </span>
                  ) : moved < 0 ? (
                    <span className="flex items-center text-critical-text">
                      <ArrowDown className="size-3" />
                      {-moved}
                    </span>
                  ) : (
                    <Minus className="size-3 text-fg-3" />
                  )}
                </span>
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
