// Real performance of this video from the owner's YouTube Analytics (only for
// connected channels): last 28 days, lifetime, and results of applied changes.
import { useQuery } from '@tanstack/react-query'
import { LineChart as LineChartIcon } from 'lucide-react'
import { api } from '@/lib/api'
import { compact, date, pct } from '@/lib/format'
import type { PerfComparison, PerfSummary } from '@/lib/types'
import { Badge, Card, CardBody, CardHeader } from '@/components/ui'
import { useOptimizer } from './context'

function Row({ label, s }: { label: string; s?: PerfSummary }) {
  if (!s) return null
  return (
    <tr className="border-t border-line">
      <td className="py-2 pr-2 text-[12.5px] text-fg-3">{label}</td>
      <td className="px-2 py-2 text-right tabular">{compact(s.views)}</td>
      <td className="px-2 py-2 text-right tabular">{s.hasReach ? compact(s.impressions) : '–'}</td>
      <td className="px-2 py-2 text-right tabular">{s.hasReach && s.impressions > 0 ? pct(s.ctr, 1) : '–'}</td>
      <td className="py-2 pl-2 text-right tabular">{s.avgViewPercentage ? `${s.avgViewPercentage.toFixed(0)}%` : '–'}</td>
    </tr>
  )
}

const LABEL: Record<PerfComparison['verdict'], [string, 'good' | 'critical' | 'neutral' | 'info']> = {
  improved: ['Improved', 'good'],
  worse: ['Worse', 'critical'],
  no_change: ['No clear change', 'neutral'],
  too_small: ['Too little data', 'neutral'],
  waiting: ['Measuring', 'info'],
}

export function RealPerformance() {
  const { video } = useOptimizer()
  const q = useQuery({ queryKey: ['video-performance', video.id], queryFn: () => api.videoPerformance(video.id), staleTime: 5 * 60_000 })
  const d = q.data
  if (!d?.account.connected || !d.account.analytics || !d.lastDay) return null
  return (
    <Card>
      <CardHeader
        title="Real performance"
        subtitle={`YouTube Analytics through ${date(d.lastDay)}. These are YouTube's numbers; the scores above are ViewForge's.`}
        icon={<LineChartIcon className="size-4" />}
      />
      <CardBody className="space-y-4">
        <table className="w-full text-[13px]">
          <thead className="text-[11.5px] text-fg-3">
            <tr>
              <th className="pb-1 text-left font-medium" />
              <th className="px-2 pb-1 text-right font-medium">Views</th>
              <th className="px-2 pb-1 text-right font-medium">Impressions</th>
              <th className="px-2 pb-1 text-right font-medium">CTR</th>
              <th className="pb-1 pl-2 text-right font-medium">Avg view</th>
            </tr>
          </thead>
          <tbody>
            <Row label="Last 7 days" s={d.week} />
            <Row label="Last 28 days" s={d.month} />
            <Row label="Since data starts" s={d.lifetime} />
          </tbody>
        </table>
        {(d.changes ?? []).length > 0 && (
          <div className="space-y-2">
            <div className="text-[12.5px] font-semibold text-fg">Applied changes</div>
            {(d.changes ?? []).map((r) => {
              const [label, tone] = LABEL[r.month.verdict === 'waiting' ? r.week.verdict : r.month.verdict] ?? LABEL.no_change
              const c = r.month.verdict === 'waiting' ? r.week : r.month
              return (
                <div key={r.change.id} className="flex flex-wrap items-center gap-2 rounded-lg border border-line bg-surface-2 px-3 py-2 text-[12.5px]">
                  <Badge tone="accent">{r.change.field}</Badge>
                  <span className="text-fg-3">{date(r.change.at)}</span>
                  <Badge tone={tone}>{label}</Badge>
                  <span className="text-fg-2 tabular">
                    {c.metric === 'ctr' ? `CTR ${pct(c.before.ctr, 1)} → ${pct(c.after.ctr, 1)}` : `Views/day ${compact(c.before.viewsPerDay)} → ${compact(c.after.viewsPerDay)}`} ·{' '}
                    {c.window} days
                  </span>
                </div>
              )
            })}
          </div>
        )}
      </CardBody>
    </Card>
  )
}
