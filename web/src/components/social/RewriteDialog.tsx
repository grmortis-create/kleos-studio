// AI rewrite of a bio or a caption: runs as a "social" job, every option is
// re-scored with the rubric and shown with its before → after score.
import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Sparkles, TriangleAlert } from 'lucide-react'
import { cn } from '@/lib/format'
import { trackJob, useJob } from '@/lib/live'
import { socialApi, type BioOption, type CaptionOption, type RewriteResult, type SocialPlatform } from '@/lib/social'
import { Badge, Button, CopyButton, Dialog, Field, Input, Progress, Segmented } from '@/components/ui'
import { CheckList, Delta, ScorePill } from '@/components/score'
import { PLATFORM_META } from './shared'

export interface RewriteTarget {
  target: 'bio' | 'caption'
  postId?: string
  current: string
  label?: string
}

export function RewriteDialog({
  creatorId,
  platform,
  target,
  onOpenChange,
}: {
  creatorId: number
  platform: SocialPlatform
  target: RewriteTarget | null
  onOpenChange: (v: boolean) => void
}) {
  const [lang, setLang] = useState<'auto' | 'el' | 'en'>('auto')
  const [instructions, setInstructions] = useState('')
  const [jobId, setJobId] = useState<string | null>(null)
  const job = useJob(jobId)
  const start = useMutation({
    mutationFn: () => socialApi.rewrite(creatorId, platform, { target: target!.target, postId: target!.postId, language: lang, instructions, count: 3 }),
    onSuccess: (j) => {
      trackJob(j, { silent: true })
      setJobId(j.id)
    },
    onError: (e: Error) => toast.error('Could not start the AI rewrite', { description: e.message }),
  })
  const close = (v: boolean) => {
    if (!v) setJobId(null)
    onOpenChange(v)
  }
  const result = job?.status === 'done' ? (job.result as RewriteResult | undefined) : undefined
  const running = job && (job.status === 'queued' || job.status === 'running')
  const what = target?.target === 'bio' ? 'bio' : 'caption'

  return (
    <Dialog
      open={!!target}
      onOpenChange={close}
      size="lg"
      title={`AI ${what} · ${PLATFORM_META[platform].label}`}
      description={`The AI writes ${what === 'bio' ? 'bios and names' : 'captions with hashtags'} that fix the failed rules; ViewForge re-scores every option with the same rubric. Copy the one you like into the app.`}
      footer={
        <>
          <Button variant="ghost" onClick={() => close(false)}>
            Close
          </Button>
          <Button variant="brand" icon={<Sparkles className="size-4" />} loading={start.isPending || !!running} onClick={() => start.mutate()}>
            {result ? 'Write new options' : 'Write options'}
          </Button>
        </>
      }
    >
      {target && (
        <div className="space-y-4">
          <div className="rounded-xl border border-line bg-surface-2 p-3">
            <div className="mb-1 text-[11.5px] font-medium text-fg-3">Current {what}</div>
            <p className="text-[13px] whitespace-pre-wrap text-fg-2">{target.current || <span className="text-fg-3">(empty)</span>}</p>
          </div>
          <div className="flex flex-wrap items-end gap-3">
            <Field label="Language">
              <Segmented
                size="sm"
                value={lang}
                onChange={setLang}
                options={[
                  { value: 'auto', label: 'Auto' },
                  { value: 'el', label: 'Ελληνικά' },
                  { value: 'en', label: 'English' },
                ]}
              />
            </Field>
            <Field label="Instructions (optional)" className="min-w-[240px] flex-1">
              <Input inputSize="sm" value={instructions} onChange={(e) => setInstructions(e.target.value)} placeholder="e.g. mention the Friday upload, keep it playful" />
            </Field>
          </div>
          {running && (
            <div className="space-y-1.5">
              <Progress value={job.progress} />
              <div className="text-[12px] text-fg-3">{job.message || 'Asking the AI…'}</div>
            </div>
          )}
          {job?.status === 'error' && (
            <div className="flex items-start gap-2 rounded-xl border border-line bg-surface-2 p-3 text-[12.5px] text-critical-text">
              <TriangleAlert className="mt-0.5 size-4 shrink-0" />
              {job.error}
            </div>
          )}
          {result && (
            <div className="space-y-3">
              <div className="text-[12px] text-fg-3">
                {result.provider} · {result.model}
              </div>
              {result.target === 'bio'
                ? (result.options as BioOption[]).map((o, i) => <BioCard key={i} o={o} best={i === 0} />)
                : (result.options as CaptionOption[]).map((o, i) => <CaptionCard key={i} o={o} best={i === 0} />)}
            </div>
          )}
        </div>
      )}
    </Dialog>
  )
}

function ScoreChange({ before, after }: { before: number; after: number }) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <ScorePill value={before} size="sm" />
      <span className="text-fg-3">→</span>
      <ScorePill value={after} size="sm" />
      <Delta value={after - before} />
    </span>
  )
}

function BioCard({ o, best }: { o: BioOption; best: boolean }) {
  const text = o.name ? `${o.name}\n${o.bio}` : o.bio
  return (
    <div className={cn('rounded-xl border bg-surface p-4', best ? 'border-[color-mix(in_oklab,var(--accent),transparent_55%)]' : 'border-line')}>
      <div className="mb-2 flex flex-wrap items-center gap-2">
        {best && <Badge tone="accent">Best score</Badge>}
        {o.overLimit && <Badge tone="critical">Over the limit</Badge>}
        <span className="text-[12px] text-fg-3 tabular">{o.chars} characters</span>
        <span className="ml-auto">
          <ScoreChange before={o.scoreBefore} after={o.score.score} />
        </span>
      </div>
      {o.name && (
        <div className="text-[13px] font-semibold text-fg">
          {o.name} <span className="text-[11.5px] font-normal text-fg-3">(name · profile {o.profile.score.toFixed(1)})</span>
        </div>
      )}
      <p className="mt-1 text-[13.5px] whitespace-pre-wrap text-fg">{o.bio}</p>
      {o.why && <p className="mt-2 text-[12px] text-fg-3">{o.why}</p>}
      <details className="mt-2">
        <summary className="cursor-pointer text-[12px] text-fg-3 hover:text-fg">Rubric checks</summary>
        <CheckList checks={o.score.checks} compact />
      </details>
      <div className="mt-2 flex gap-2">
        <CopyButton text={o.bio} label="Copy bio" size="xs" />
        {o.name && <CopyButton text={text} label="Copy name + bio" size="xs" variant="ghost" />}
      </div>
    </div>
  )
}

function CaptionCard({ o, best }: { o: CaptionOption; best: boolean }) {
  return (
    <div className={cn('rounded-xl border bg-surface p-4', best ? 'border-[color-mix(in_oklab,var(--accent),transparent_55%)]' : 'border-line')}>
      <div className="mb-2 flex flex-wrap items-center gap-2">
        {best && <Badge tone="accent">Best score</Badge>}
        {o.overLimit && <Badge tone="critical">Over the limit</Badge>}
        <span className="text-[12px] text-fg-3 tabular">
          {o.chars} characters · {o.hashtags.length} hashtags
        </span>
        <span className="ml-auto">
          <ScoreChange before={o.scoreBefore} after={o.score} />
        </span>
      </div>
      <p className="text-[13.5px] whitespace-pre-wrap text-fg">{o.caption}</p>
      {o.why && <p className="mt-2 text-[12px] text-fg-3">{o.why}</p>}
      <details className="mt-2">
        <summary className="cursor-pointer text-[12px] text-fg-3 hover:text-fg">Rubric checks</summary>
        <CheckList checks={[...(o.captionScore.checks ?? []), ...(o.hashtagScore.checks ?? [])]} compact />
      </details>
      <div className="mt-2">
        <CopyButton text={o.caption} label="Copy caption" size="xs" />
      </div>
    </div>
  )
}
