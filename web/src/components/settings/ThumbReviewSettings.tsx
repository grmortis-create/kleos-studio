import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Eye } from 'lucide-react'
import { api } from '@/lib/api'
import type { AITarget } from '@/lib/types'
import { Button, Card, Field, Slider, Switch } from '@/components/ui'
import { AITargetPicker } from '@/components/domain'

/** Settings → Scoring → AI thumbnail review (vision model, share, auto mode). */
export function ThumbReviewSettings() {
  const qc = useQueryClient()
  const settings = useQuery({ queryKey: ['settings'], queryFn: api.settings })
  const [share, setShare] = useState(50)
  const [targets, setTargets] = useState<AITarget[]>([])
  useEffect(() => {
    const s = settings.data
    if (!s) return
    setShare(Math.round((s.thumbReviewShare ?? 0.5) * 100))
    setTargets(s.thumbReviewTarget?.provider ? [s.thumbReviewTarget] : [])
  }, [settings.data])
  const save = useMutation({
    mutationFn: (p: { thumbReviewAuto?: boolean; thumbReviewShare?: number; thumbReviewTarget?: AITarget }) => api.saveSettings(p),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['settings'] })
      toast.success('AI review settings saved', { description: 'Re-score creators to apply a new share.' })
    },
    onError: (e: Error) => toast.error('Could not save', { description: e.message }),
  })
  const s = settings.data
  return (
    <Card className="space-y-5 p-5">
      <div>
        <div className="flex items-center gap-2 text-[15px] font-semibold text-fg">
          <Eye className="size-4 text-fg-3" /> AI thumbnail review
        </div>
        <p className="mt-1 max-w-2xl text-[13px] text-fg-3">
          Pixel metrics cannot see emotion, story or whether the words are readable. A vision model answers a fixed 8-point checklist for each
          thumbnail; the result is cached per image and mixed into the thumbnail score. Run it from a creator's Thumbnails tab or the video
          optimizer.
        </p>
      </div>
      <Switch
        checked={Boolean(s?.thumbReviewAuto)}
        onChange={(v) => save.mutate({ thumbReviewAuto: v })}
        label="Review new thumbnails during audits"
        hint="Workspace creators only, max 30 thumbnails per audit. Each review is one vision call (about $0.001 with Claude Haiku, or your CLI subscription)."
      />
      <Field label={`Share of the AI review in the thumbnail score: ${share}%`} hint="0% = metrics only. 50% = half metrics, half AI review (recommended).">
        <Slider value={share} onChange={setShare} min={0} max={100} step={5} ariaLabel="AI review share" />
      </Field>
      <Field label="Vision model" hint="Empty = the first connected model that can see images.">
        <AITargetPicker value={targets} onChange={setTargets} multiple={false} needVision columns={1} />
      </Field>
      <div className="flex justify-end">
        <Button
          variant="primary"
          loading={save.isPending}
          onClick={() => save.mutate({ thumbReviewShare: share / 100, thumbReviewTarget: targets[0] ?? { provider: '' } })}
        >
          Save AI review settings
        </Button>
      </div>
    </Card>
  )
}
