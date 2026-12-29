// "Stayed to watch" is only in YouTube Studio (no API returns it). The owner
// exports one table there and drops the file here.
import { useRef, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { ExternalLink, Upload } from 'lucide-react'
import { api } from '@/lib/api'
import { cn } from '@/lib/format'
import type { Creator } from '@/lib/types'
import { Button, Dialog } from '@/components/ui'

function studioTableUrl(channelId: string): string {
  const q = new URLSearchParams({
    hl: 'en', entity_type: 'CHANNEL', entity_id: channelId, time_period: 'lifetime', explore_type: 'TABLE_AND_CHART',
    metric: 'EXTERNAL_VIEWS', granularity: 'DAY', dimension: 'VIDEO', o_column: 'EXTERNAL_VIEWS', o_direction: 'ANALYTICS_ORDER_DIRECTION_DESC',
  })
  q.append('t_metrics', 'EXTERNAL_VIEWS')
  q.append('t_metrics', 'SHORTS_FEED_IMPRESSIONS_VTR')
  return `https://studio.youtube.com/channel/${channelId}/analytics/tab-content/period-default/explore?${q}`
}

export function StudioStatsDialog({ creator: c, open, onOpenChange }: { creator: Creator; open: boolean; onOpenChange: (v: boolean) => void }) {
  const qc = useQueryClient()
  const input = useRef<HTMLInputElement>(null)
  const [over, setOver] = useState(false)
  const send = useMutation({
    mutationFn: (f: File) => api.importStudioStats(c.id, f),
    onSuccess: (r) => {
      toast.success(`"Stayed to watch" updated for ${r.videos} Shorts`)
      qc.invalidateQueries({ queryKey: ['creator-performance', c.id] })
      qc.invalidateQueries({ queryKey: ['video-performance'] })
      onOpenChange(false)
    },
    onError: (e: Error) => toast.error('Could not read the file', { description: e.message }),
  })
  const take = (f?: File | null) => f && !send.isPending && send.mutate(f)
  return (
    <Dialog open={open} onOpenChange={onOpenChange} size="sm" title="Update “Stayed to watch”" description="YouTube shows this number only in YouTube Studio, so it comes from a file.">
      <ol className="list-decimal space-y-2 pl-5 text-[13px] text-fg-2">
        <li>
          <a href={studioTableUrl(c.channelId)} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 font-medium text-accent hover:underline">
            Open the table in YouTube Studio <ExternalLink className="size-3.5" />
          </a>
          <div className="text-[12px] text-fg-3">If YouTube says that you have no permission, switch to the account of this channel.</div>
        </li>
        <li>Click the download arrow at the top right, then “Comma-separated values (.csv)”.</li>
        <li>Drop the downloaded file here.</li>
      </ol>
      <div
        className={cn('mt-4 rounded-xl border border-dashed border-line-strong p-5 text-center', over && 'bg-surface-2')}
        onDragOver={(e) => {
          e.preventDefault()
          setOver(true)
        }}
        onDragLeave={() => setOver(false)}
        onDrop={(e) => {
          e.preventDefault()
          setOver(false)
          take(e.dataTransfer.files?.[0])
        }}
      >
        <input
          ref={input}
          type="file"
          accept=".zip,.csv"
          className="hidden"
          onChange={(e) => {
            take(e.target.files?.[0])
            e.target.value = ''
          }}
        />
        <Button size="sm" variant="secondary" icon={<Upload className="size-3.5" />} loading={send.isPending} onClick={() => input.current?.click()}>
          Choose the file
        </Button>
      </div>
    </Dialog>
  )
}
