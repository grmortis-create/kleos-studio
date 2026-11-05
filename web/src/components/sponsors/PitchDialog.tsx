// The AI pitch of one channel to one brand: the form and the result.
import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { AlertTriangle, Sparkles } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, duration, num } from '@/lib/format'
import { trackJob } from '@/lib/live'
import type { SponsorChannel, SponsorPitch } from '@/lib/types'
import { Badge, Button, CopyButton, Dialog, Field, Input, Segmented, Textarea } from '@/components/ui'

const share = (x: number) => `${(x * 100).toFixed(0)}%`

export function PitchView({ p }: { p: SponsorPitch }) {
  const all = [p.subject, p.email].filter(Boolean).join('\n\n')
  return (
    <div className="space-y-4">
      {p.quote ? (
        <p className="text-[13px] text-fg-2">
          Price for one sponsorship in one long video: <b className="text-fg">{num(Math.round(p.quote))} €</b> ({p.facts.avgViews.toLocaleString()} average views at {p.cpm} € for 1,000 views).
        </p>
      ) : null}
      <div>
        <div className="mb-1 flex items-center justify-between gap-2">
          <span className="text-[12.5px] font-semibold text-fg">E-mail to the sponsor</span>
          <CopyButton text={all} size="xs" label="Copy e-mail" />
        </div>
        <div className="max-h-72 overflow-auto rounded-xl border border-line bg-surface-2 p-3 text-[13px] whitespace-pre-wrap text-fg-2">
          <b className="text-fg">{p.subject}</b>
          {'\n\n'}
          {p.email}
        </div>
      </div>
      {p.placements.length > 0 && (
        <div className="space-y-2">
          <div className="text-[12.5px] font-semibold text-fg">Where the sponsorship goes in the video</div>
          {p.placements.map((a, i) => (
            <div key={i} className="space-y-1 rounded-xl border border-line p-3 text-[12.5px]">
              <div className="flex flex-wrap items-center gap-2">
                <Badge tone={i === 0 ? 'good' : 'neutral'}>{i === 0 ? 'Main' : 'Other'}</Badge>
                <b className="text-fg">{a.name}</b>
                {a.id && (
                  <span className="text-fg-3 tabular">
                    at {share(a.share)} of the video (about {duration(a.atSec)}) · {share(a.audience)} still watch · about {num(a.viewers)} viewers
                  </span>
                )}
              </div>
              <p className="text-fg-2">{a.why}</p>
              {a.script && (
                <details>
                  <summary className="cursor-pointer font-medium text-accent">The read for the creator</summary>
                  <p className="mt-1 whitespace-pre-wrap text-fg-2">{a.script}</p>
                  <div className="mt-1">
                    <CopyButton text={a.script} size="xs" label="Copy the read" />
                  </div>
                </details>
              )}
            </div>
          ))}
        </div>
      )}
      {p.whyFit.length > 0 && (
        <div>
          <div className="mb-1 text-[12.5px] font-semibold text-fg">Why it fits</div>
          <ul className="list-disc space-y-0.5 pl-5 text-[12.5px] text-fg-2">
            {p.whyFit.map((x, i) => (
              <li key={i}>{x}</li>
            ))}
          </ul>
        </div>
      )}
      {p.talkingPoints.length > 0 && (
        <div>
          <div className="mb-1 text-[12.5px] font-semibold text-fg">What the creator should say</div>
          <ul className="list-disc space-y-0.5 pl-5 text-[12.5px] text-fg-2">
            {p.talkingPoints.map((x, i) => (
              <li key={i}>{x}</li>
            ))}
          </ul>
        </div>
      )}
      {p.caveats.length > 0 && (
        <div className="rounded-xl border border-line bg-surface-2 p-3">
          <div className="mb-1 flex items-center gap-1.5 text-[12.5px] font-semibold text-fg">
            <AlertTriangle className="size-3.5 text-[var(--warning)]" /> Check this before you send it
          </div>
          <ul className="list-disc space-y-0.5 pl-5 text-[12.5px] text-fg-2">
            {p.caveats.map((x, i) => (
              <li key={i}>{x}</li>
            ))}
          </ul>
        </div>
      )}
      <p className="text-[11.5px] text-fg-3">
        {p.model || p.provider} · {ago(p.at)}. The times and the numbers come from YouTube. The AI wrote the words, so read them before you send them.
      </p>
    </div>
  )
}

export function NewPitch({
  row,
  open,
  onOpenChange,
  onDone,
  brandDefaults,
}: {
  row: SponsorChannel
  open: boolean
  onOpenChange: (v: boolean) => void
  onDone: () => void
  brandDefaults?: { brand?: string; website?: string; product?: string }
}) {
  const [brand, setBrand] = useState(brandDefaults?.brand ?? '')
  const [product, setProduct] = useState(brandDefaults?.product ?? '')
  const [website, setWebsite] = useState(brandDefaults?.website ?? '')
  const [goal, setGoal] = useState('')
  const [cpm, setCpm] = useState('')
  const [lang, setLang] = useState<'el' | 'en'>('el')
  const make = useMutation({
    mutationFn: () => api.createSponsorPitch(row.creatorId, { brand, product, website, goal, lang, cpm: Number(cpm.replace(',', '.')) || 0 }),
    onSuccess: (job) => {
      onOpenChange(false)
      trackJob(job, { success: 'The sponsor pitch is ready', onDone })
    },
    onError: (e: Error) => toast.error('Could not start the pitch', { description: e.message }),
  })
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={`Sponsor pitch for ${row.title}`}
      description="ViewForge sends the numbers of this channel and the audience per moment of the latest videos to the AI that you selected. It sends no tokens."
      footer={
        <Button variant="brand" icon={<Sparkles className="size-4" />} loading={make.isPending} disabled={!brand.trim() || !product.trim()} onClick={() => make.mutate()}>
          Write the pitch
        </Button>
      }
    >
      <div className="space-y-3">
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Brand">
            <Input value={brand} onChange={(e) => setBrand(e.target.value)} placeholder="Trade Republic" />
          </Field>
          <Field label="Website" hint="Optional">
            <Input value={website} onChange={(e) => setWebsite(e.target.value)} placeholder="https://…" spellCheck={false} />
          </Field>
        </div>
        <Field label="What the brand sells">
          <Textarea value={product} onChange={(e) => setProduct(e.target.value)} rows={2} placeholder="Investment app for young people in Greece" />
        </Field>
        <Field label="Your goal" hint="Optional">
          <Input value={goal} onChange={(e) => setGoal(e.target.value)} placeholder="One test video, then a monthly deal" />
        </Field>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Price for 1,000 views (€)" hint="Optional. Without it, the AI writes [PRICE].">
            <Input value={cpm} onChange={(e) => setCpm(e.target.value)} placeholder="15" inputMode="decimal" />
          </Field>
          <Field label="Language of the e-mail">
            <Segmented
              size="sm"
              value={lang}
              onChange={(v) => setLang(v as 'el' | 'en')}
              options={[
                { value: 'el', label: 'Ελληνικά' },
                { value: 'en', label: 'English' },
              ]}
            />
          </Field>
        </div>
      </div>
    </Dialog>
  )
}

