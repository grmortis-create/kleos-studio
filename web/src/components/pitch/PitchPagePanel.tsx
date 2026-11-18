// Channel analysis page: a page with charts for a lead, made from public data,
// to send with the pitch. One creator here, or many from the Leads table.
import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Download, ExternalLink, FileText, Link2, PanelsTopLeft, Sparkles, Trash2 } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, date } from '@/lib/format'
import { useLocalState } from '@/lib/hooks'
import { trackJob, useJob } from '@/lib/live'
import type { PitchPage } from '@/lib/types'
import { Badge, Button, Card, CopyButton, Dialog, Field, IconButton, Input, Progress, Segmented, Select, Switch, Textarea } from '@/components/ui'

type Lang = 'el' | 'en'

const DEFAULT_OFFER: Record<Lang, string> = {
  el: 'Ο πρώτος μήνας είναι δωρεάν. Μετά, από €79 τον μήνα, ανάλογα με το πόσα βίντεο ανεβάζεις. Χωρίς συμβόλαιο: σταματάς όποτε θέλεις.',
  en: 'The first month is free. After that, from €79 per month, by the number of videos that you upload. No contract: stop at any time.',
}

/** The choices of a page. They stay for the next page. */
function usePitchOptions() {
  const [lang, setLang] = useLocalState<Lang>('pitch-lang', 'el')
  const [offers, setOffers] = useLocalState<Record<Lang, string>>('pitch-offers', DEFAULT_OFFER)
  const [publish, setPublish] = useLocalState<boolean>('pitch-publish', true)
  const [retention, setRetention] = useLocalState<boolean>('pitch-retention', false)
  const settings = useQuery({ queryKey: ['settings'], queryFn: api.settings, staleTime: 60_000 })
  const online = Boolean(settings.data?.cloudUrl && settings.data?.hasCloudToken)
  return {
    lang,
    setLang,
    offer: offers[lang] ?? DEFAULT_OFFER[lang],
    setOffer: (v: string) => setOffers((o) => ({ ...DEFAULT_OFFER, ...o, [lang]: v })),
    publish: publish && online,
    setPublish,
    retention,
    setRetention,
    online,
  }
}

/** The Shorts that go on the page of one creator: choose the clip job, and a link to download them all. */
function ShortsOptions({ creatorId, clipJobId, setClipJobId, shortsUrl, setShortsUrl }: { creatorId: number; clipJobId: string; setClipJobId: (v: string) => void; shortsUrl: string; setShortsUrl: (v: string) => void }) {
  const jobs = useQuery({ queryKey: ['clip-jobs', creatorId], queryFn: () => api.clipJobs(creatorId), staleTime: 30_000 })
  const options = useMemo(() => {
    const done = (jobs.data ?? []).filter((j) => j.engine === 'builtin' && j.status === 'done' && j.clips.length > 0)
    return [
      { value: 'auto', label: done.length ? `The newest Shorts of this creator (${done[0].clips.length} Shorts)` : 'The newest Shorts of this creator (none yet)' },
      ...done.map((j) => ({ value: j.id, label: `${date(j.createdAt, { day: 'numeric', month: 'short' })} · ${j.clips.length} Shorts${j.trailer ? ' + trailer' : ''}` })),
      { value: 'none', label: 'No Shorts on the page' },
    ]
  }, [jobs.data])
  return (
    <div className="space-y-3 rounded-lg border border-line p-3">
      <Field label="Shorts on the page" hint="The page shows each Short with its rating, and a small preview. The page comes after the before and after ratings.">
        <Select value={clipJobId} onChange={setClipJobId} options={options} ariaLabel="Shorts on the page" />
      </Field>
      <Field label="Link to download all the Shorts" hint="Optional. A Google Drive, Dropbox or WeTransfer link. The page shows a download button.">
        <Input value={shortsUrl} onChange={(e) => setShortsUrl(e.target.value)} placeholder="https://drive.google.com/..." />
      </Field>
    </div>
  )
}

function Options({ o }: { o: ReturnType<typeof usePitchOptions> }) {
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-3">
        <Segmented
          size="sm"
          value={o.lang}
          onChange={(v) => o.setLang(v as Lang)}
          options={[
            { value: 'el', label: 'Ελληνικά' },
            { value: 'en', label: 'English' },
          ]}
        />
        <Switch checked={o.publish} onChange={o.setPublish} disabled={!o.online} label="Make a private link" />
        {!o.online && <span className="text-[12px] text-fg-3">Set up the online pages in Settings to send a link.</span>}
      </div>
      <Switch
        checked={o.retention}
        onChange={o.setRetention}
        label="Add “where the video can lose viewers” (one video in detail, with times). For creators who already work with you."
      />
      <Field label="Your offer" hint="It goes at the end of the page">
        <Textarea value={o.offer} onChange={(e) => o.setOffer(e.target.value)} rows={2} />
      </Field>
    </div>
  )
}

function PageRow({ p }: { p: PitchPage }) {
  const qc = useQueryClient()
  const del = useMutation({
    mutationFn: () => api.deletePitchPage(p.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['pitch-pages', p.creatorId] }),
    onError: (e: Error) => toast.error('Could not delete the page', { description: e.message }),
  })
  return (
    <li className="space-y-2 py-3">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-[13px] font-medium text-fg">{ago(p.createdAt)}</span>
        <Badge tone="neutral">{p.lang === 'el' ? 'Ελληνικά' : 'English'}</Badge>
        {p.withAi ? <Badge tone="good">With AI examples</Badge> : <Badge tone="neutral">Rules only</Badge>}
        <span className="flex-1" />
        <a href={api.pitchPageUrl(p.id)} target="_blank" rel="noreferrer">
          <Button size="xs" variant="secondary" icon={<ExternalLink className="size-3" />}>
            Open
          </Button>
        </a>
        <a href={api.pitchPageUrl(p.id, { download: true })}>
          <Button size="xs" variant="ghost" icon={<Download className="size-3" />}>
            HTML
          </Button>
        </a>
        <a href={api.pitchPageUrl(p.id, { pdf: true })} target="_blank" rel="noreferrer">
          <Button size="xs" variant="ghost" icon={<FileText className="size-3" />}>
            PDF
          </Button>
        </a>
        <IconButton label="Delete this page" size="sm" onClick={() => del.mutate()}>
          <Trash2 className="size-3.5" />
        </IconButton>
      </div>
      {p.url ? (
        <div className="flex flex-wrap items-center gap-2 text-[12px] text-fg-3">
          <Link2 className="size-3.5" />
          <span>Private link, works until {date(p.expiresAt, { day: 'numeric', month: 'short' })}</span>
          <CopyButton text={p.url} size="xs" label="Copy the link" />
        </div>
      ) : p.linkError ? (
        <p className="text-[12px] text-critical-text">No private link: {p.linkError}</p>
      ) : p.linkId ? (
        <p className="text-[12px] text-fg-3">The private link has expired. Make a new page to send a link.</p>
      ) : null}
      {p.aiNote && <p className="text-[12px] text-fg-3">{p.aiNote}</p>}
    </li>
  )
}

/** The analysis pages of one creator. */
export function PitchPagePanel({ creatorId }: { creatorId: number }) {
  const qc = useQueryClient()
  const o = usePitchOptions()
  const [jobId, setJobId] = useState<string | null>(null)
  const [clipJobId, setClipJobId] = useState('auto')
  const [shortsUrl, setShortsUrl] = useState('')
  const job = useJob(jobId)
  const running = Boolean(job && (job.status === 'queued' || job.status === 'running'))
  const pages = useQuery({ queryKey: ['pitch-pages', creatorId], queryFn: () => api.pitchPages(creatorId) })
  const make = useMutation({
    mutationFn: () => api.createPitchPage(creatorId, { lang: o.lang, offer: o.offer, publish: o.publish, retention: o.retention, clipJobId, shortsUrl: shortsUrl.trim() }),
    onSuccess: (j) => {
      setJobId(j.id)
      trackJob(j, { success: 'The analysis page is ready', onDone: () => qc.invalidateQueries({ queryKey: ['pitch-pages', creatorId] }) })
    },
    onError: (e: Error) => toast.error('Could not make the page', { description: e.message }),
  })
  const list = pages.data ?? []
  return (
    <Card className="space-y-4 p-4">
      <div className="flex items-start gap-3">
        <PanelsTopLeft className="mt-0.5 size-5 shrink-0 text-accent" />
        <div className="min-w-0 flex-1">
          <div className="text-[14px] font-semibold text-fg">Channel analysis page</div>
          <p className="text-[12.5px] text-fg-2">
            A page with charts for the creator: the numbers, the rating of the videos before and after our changes, the Shorts that we made, the score, what we found, examples of better titles and a description, the correct channel links, and the brands that fit. Send the private link or the file. If the last check of the videos is older than 14 days, ViewForge checks them again first.
          </p>
        </div>
      </div>
      <Options o={o} />
      <ShortsOptions creatorId={creatorId} clipJobId={clipJobId} setClipJobId={setClipJobId} shortsUrl={shortsUrl} setShortsUrl={setShortsUrl} />
      <div className="flex flex-wrap items-center gap-3">
        <Button variant="brand" icon={<Sparkles className="size-4" />} loading={make.isPending || running} onClick={() => make.mutate()}>
          Make the page
        </Button>
        {running && job && (
          <div className="min-w-[200px] flex-1">
            <Progress value={job.progress} />
            <div className="mt-1 truncate text-[12px] text-fg-3">{job.message}</div>
          </div>
        )}
      </div>
      {list.length > 0 && (
        <ul className="divide-y divide-[var(--line)] border-t border-line">
          {list.map((p) => (
            <PageRow key={p.id} p={p} />
          ))}
        </ul>
      )}
    </Card>
  )
}

/** One analysis page for each selected creator. */
export function PitchBulkDialog({ ids, open, onOpenChange }: { ids: number[]; open: boolean; onOpenChange: (v: boolean) => void }) {
  const qc = useQueryClient()
  const o = usePitchOptions()
  const make = useMutation({
    mutationFn: () => api.bulkPitchPages({ ids, lang: o.lang, offer: o.offer, publish: o.publish, retention: o.retention }),
    onSuccess: (j) => {
      onOpenChange(false)
      trackJob(j, {
        success: 'The analysis pages are ready',
        onDone: (done) => {
          qc.invalidateQueries({ queryKey: ['pitch-pages'] })
          const failed = ((done.result as { failed?: { title: string; error: string }[] } | undefined)?.failed ?? []).length
          if (failed) toast.warning(`${failed} page(s) could not be made`, { description: 'Open the job for the reasons.' })
        },
      })
    },
    onError: (e: Error) => toast.error('Could not start the pages', { description: e.message }),
  })
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={`Channel analysis pages for ${ids.length} creator${ids.length === 1 ? '' : 's'}`}
      footer={
        <Button variant="brand" icon={<Sparkles className="size-4" />} loading={make.isPending} onClick={() => make.mutate()}>
          Make {ids.length} page{ids.length === 1 ? '' : 's'}
        </Button>
      }
    >
      <div className="space-y-3">
        <p className="text-[12.5px] text-fg-2">
          ViewForge makes one page for each creator, one after the other, in the background. It checks the videos first if the last check is older than 14 days. Open each lead to copy its link.
        </p>
        <Options o={o} />
      </div>
    </Dialog>
  )
}
