// Find sponsors: the brands that really work with Greek YouTube channels, with
// the public evidence for each brand, and the contact work of the agency.
import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { ChevronDown, ExternalLink, Globe, Mail, Plus, Search, Sparkles, Trash2 } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn, compact, date, num } from '@/lib/format'
import { trackJob } from '@/lib/live'
import type { Brand, BrandStatus, SponsorChannel, SponsorPitch } from '@/lib/types'
import { Badge, Button, Card, CopyButton, Dialog, EmptyState, ErrorState, Field, IconButton, Input, Menu, Segmented, Select, Skeleton, Switch, Textarea } from '@/components/ui'
import { NewPitch, PitchView } from './PitchDialog'

const STATUS: { value: BrandStatus; label: string }[] = [
  { value: 'new', label: 'Not contacted' },
  { value: 'contacted', label: 'Contacted' },
  { value: 'talking', label: 'In talks' },
  { value: 'deal', label: 'Deal' },
  { value: 'no', label: 'Not interested' },
]

const KIND: Record<string, { label: string; tone: 'good' | 'neutral' | 'info' }> = {
  paid: { label: 'Partnership', tone: 'good' },
  affiliate: { label: 'Affiliate', tone: 'neutral' },
  gifted: { label: 'Gifted', tone: 'info' },
}

function ensureHttp(site: string) {
  return /^https?:\/\//.test(site) ? site : `https://${site}`
}

const CATEGORIES = ['tech', 'gaming', 'finance', 'food', 'beauty', 'fashion', 'fitness', 'travel', 'cars', 'education', 'retail', 'telecom', 'software', 'home', 'kids', 'health', 'entertainment', 'energy', 'betting', 'alcohol', 'other']

const label = (c: string) => c.charAt(0).toUpperCase() + c.slice(1)
export const categoryLabel = label

// How strong the proof of a brand is. A deal in a video is the strongest proof.
type Proof = 'videos' | 'campaign' | 'client' | 'weak' | 'none'

function proofOf(b: Brand): Proof {
  if (b.videos) return 'videos'
  if (b.proofLevel === 'campaign' || b.proofLevel === 'client' || b.proofLevel === 'weak') return b.proofLevel
  return 'none'
}

export const PROOF: Record<Proof, { badge: string; filter: string; explain: string; tone: 'good' | 'info' | 'neutral' | 'warning' }> = {
  videos: { badge: 'Deal in a video', filter: 'Deal in a YouTube video', explain: 'A public video declares this partnership.', tone: 'good' },
  campaign: { badge: 'Campaign on the web', filter: 'Campaign on the web', explain: 'A public page describes a campaign with creators. It does not show the amount of money.', tone: 'info' },
  client: { badge: 'Client logo only', filter: 'Client logo only', explain: 'The logo is on the page of a Greek influencer agency. The page gives no details about a campaign.', tone: 'neutral' },
  weak: { badge: 'Weak proof', filter: 'Weak proof', explain: 'Read the proof first. It can be a detection by a tool, barter, or an event without paid work.', tone: 'warning' },
  none: { badge: 'No proof yet', filter: 'No proof yet', explain: '', tone: 'neutral' },
}

const PROOF_ORDER: Proof[] = ['videos', 'campaign', 'client', 'weak', 'none']

const PLATFORM: Record<string, string> = { youtube: 'YouTube', tiktok: 'TikTok', instagram: 'Instagram', facebook: 'Facebook' }

export function scoreTone(n: number) {
  return n >= 70 ? 'text-good-text' : n >= 45 ? 'text-[var(--warning)]' : 'text-fg-3'
}

function BrandRow({ b, channels, focus }: { b: Brand; channels: SponsorChannel[]; focus?: number }) {
  const qc = useQueryClient()
  const [open, setOpen] = useState(false)
  const [pitchFor, setPitchFor] = useState<SponsorChannel | null>(null)
  const [showing, setShowing] = useState<SponsorPitch | null>(null)
  const [notes, setNotes] = useState(b.notes ?? '')
  const save = useMutation({
    mutationFn: (p: Partial<Brand>) => api.patchBrand(b.id, p),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['brands'] }),
    onError: (e: Error) => toast.error('Could not save', { description: e.message }),
  })
  const contact = useMutation({
    mutationFn: () => api.findBrandContact(b.id),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ['brands'] })
      toast[(r.emails ?? []).length ? 'success' : 'info']((r.emails ?? []).length ? `Found ${(r.emails ?? []).length} e-mail address(es)` : 'No e-mail address on the public pages of this website')
    },
    onError: (e: Error) => toast.error('Could not read the website', { description: e.message }),
  })
  const del = useMutation({
    mutationFn: () => api.deleteBrand(b.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['brands'] }),
  })
  const allowed = channels.filter((c) => c.sponsorOk && c.facts)
  const afterPitch = async (creatorId: number) => {
    const list = await api.sponsorPitches(creatorId)
    qc.invalidateQueries({ queryKey: ['sponsor-pitches', creatorId] })
    if (list[0]) setShowing(list[0])
    if (b.status === 'new') save.mutate({ status: 'contacted' })
  }
  return (
    <li className="px-4 py-3">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <button className="flex min-w-[220px] flex-1 items-center gap-2 text-left" onClick={() => setOpen((v) => !v)}>
          <ChevronDown className={cn('size-3.5 shrink-0 text-fg-3 transition-transform', open && 'rotate-180')} />
          <span className="min-w-0">
            <span className="flex flex-wrap items-center gap-1.5">
              <span className="text-[14px] font-semibold text-fg">{b.name}</span>
              {b.greek ? <Badge tone="info">Greek</Badge> : <Badge tone="neutral">International</Badge>}
              {b.category && b.category !== 'other' && <Badge tone="neutral">{label(b.category)}</Badge>}
              {(b.category === 'betting' || b.category === 'alcohol') && <Badge tone="warning">Regulated</Badge>}
              {proofOf(b) !== 'none' && <Badge tone={PROOF[proofOf(b)].tone}>{PROOF[proofOf(b)].badge}</Badge>}
              {b.manual && <Badge tone="neutral">Added by you</Badge>}
            </span>
            <span className="block text-[12px] text-fg-3 tabular">
              {b.videos ? (
                <>
                  {b.channels} channel{b.channels === 1 ? '' : 's'} · {b.videos} video{b.videos === 1 ? '' : 's'}
                  {b.paid ? ` · ${b.paid} partnership${b.paid === 1 ? '' : 's'}` : ''} · last {date(b.lastSeen, { day: 'numeric', month: 'short', year: 'numeric' })}
                  {b.topChannel ? ` · largest: ${b.topChannel} (${compact(b.topSubscribers)})` : ''}
                </>
              ) : b.sourceUrl ? (
                [b.year ? `Proof from ${b.year}` : 'Proof on the web', (b.platforms ?? []).map((p) => PLATFORM[p] ?? p).join(', ')].filter(Boolean).join(' · ')
              ) : (
                'No evidence yet'
              )}
            </span>
          </span>
        </button>
        <div className="flex flex-wrap items-center gap-2">
          {(b.matches ?? [])
            .filter((m) => !focus || m.creatorId === focus)
            .slice(0, 3)
            .map((m) => (
              <span key={m.creatorId} className="rounded-lg border border-line bg-surface-2 px-2 py-1 text-[12px] text-fg-2" title={(m.reasons ?? []).join('\n')}>
                {m.title} <b className={cn('tabular', scoreTone(m.score))}>{m.score}%</b>
              </span>
            ))}
        </div>
        <Select value={b.status || 'new'} onChange={(v) => save.mutate({ status: v as BrandStatus })} options={STATUS} ariaLabel="Status of the contact" className="w-40" />
        <Menu
          trigger={
            <Button size="sm" variant="brand" icon={<Sparkles className="size-3.5" />} iconRight={<ChevronDown className="size-3.5" />}>
              Pitch
            </Button>
          }
          items={
            allowed.length
              ? allowed.map((c) => ({ label: `With ${c.title}`, onSelect: () => setPitchFor(c) }))
              : [{ label: 'First turn on “The creator agreed” on the Your channels tab', disabled: true }]
          }
        />
      </div>
      {open && (
        <div className="mt-3 space-y-3 pl-5">
          {(b.matches ?? []).length > 0 && (
            <div className="grid gap-2 md:grid-cols-2">
              {(b.matches ?? []).map((m) => (
                <div key={m.creatorId} className="rounded-lg border border-line bg-surface-2 p-3 text-[12.5px]">
                  <div className="mb-1 flex items-center justify-between gap-2">
                    <b className="text-fg">{m.title}</b>
                    <b className={cn('text-[15px] tabular', scoreTone(m.score))}>{m.score}%</b>
                  </div>
                  <ul className="list-disc space-y-0.5 pl-4 text-fg-2">
                    {(m.reasons ?? []).map((r, i) => (
                      <li key={i}>{r}</li>
                    ))}
                  </ul>
                  {(m.warnings ?? []).map((w, i) => (
                    <p key={i} className="mt-1 text-critical-text">
                      {w}
                    </p>
                  ))}
                </div>
              ))}
            </div>
          )}
          {b.sourceUrl && (
            <div className="rounded-lg border border-line bg-surface-2 px-3 py-2 text-[12.5px]">
              <div className="font-semibold text-fg-2">Proof on the web{b.year ? ` (${b.year})` : ''}</div>
              {b.proofLevel && PROOF[b.proofLevel as Proof] && <div className="mt-0.5 text-fg-3">{PROOF[b.proofLevel as Proof].explain}</div>}
              {b.proof && <div className="mt-1 text-fg-2">{b.proof}</div>}
              <a href={b.sourceUrl} target="_blank" rel="noreferrer" className="mt-0.5 inline-flex items-center gap-1 text-accent hover:underline">
                Open the source <ExternalLink className="size-3" />
              </a>
            </div>
          )}
          <div className="flex flex-wrap items-center gap-2">
            {b.website ? (
              <a href={ensureHttp(b.website)} target="_blank" rel="noreferrer">
                <Button size="xs" variant="secondary" icon={<Globe className="size-3" />}>
                  {b.website}
                </Button>
              </a>
            ) : (
              <span className="text-[12px] text-fg-3">No website yet.</span>
            )}
            <Button size="xs" variant="secondary" icon={<Mail className="size-3" />} loading={contact.isPending} onClick={() => contact.mutate()}>
              Find e-mail on the website
            </Button>
            {(b.emails ?? []).map((e) => (
              <CopyButton key={e} text={e} size="xs" variant="ghost" label={e} />
            ))}
            <span className="flex-1" />
            <IconButton label="Delete this brand" size="sm" onClick={() => del.mutate()}>
              <Trash2 className="size-3.5" />
            </IconButton>
          </div>
          <div className="grid gap-3 sm:grid-cols-[minmax(0,10rem)_minmax(0,1fr)_minmax(0,1fr)]">
            <Field label="Category">
              <Select value={b.category || 'other'} onChange={(v) => save.mutate({ category: v })} options={CATEGORIES.map((c) => ({ value: c, label: label(c) }))} ariaLabel="Category" />
            </Field>
            <Field label="Website">
              <Input defaultValue={b.website} onBlur={(e) => e.target.value !== b.website && save.mutate({ website: e.target.value })} placeholder="https://…" spellCheck={false} />
            </Field>
            <Field label="Notes">
              <Textarea value={notes} onChange={(e) => setNotes(e.target.value)} onBlur={() => notes !== (b.notes ?? '') && save.mutate({ notes })} rows={1} placeholder="Who answered, what they want" />
            </Field>
          </div>
          {(b.evidence ?? []).length > 0 && (
            <div className="space-y-1.5">
              <div className="text-[12px] font-semibold text-fg-2">Public evidence</div>
              {(b.evidence ?? []).slice(0, 25).map((e) => (
                <div key={e.videoId} className="rounded-lg border border-line bg-surface-2 px-3 py-2 text-[12.5px]">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge tone={KIND[e.kind]?.tone ?? 'neutral'}>{KIND[e.kind]?.label ?? e.kind}</Badge>
                    <span className="font-medium text-fg">{e.channel}</span>
                    <span className="text-fg-3 tabular">
                      {compact(e.subscribers)} subscribers · {num(e.views)} views · {date(e.publishedAt, { day: 'numeric', month: 'short', year: 'numeric' })}
                    </span>
                    <a href={`https://youtu.be/${e.videoId}`} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-accent hover:underline">
                      Open <ExternalLink className="size-3" />
                    </a>
                  </div>
                  <div className="mt-1 truncate text-fg-2" title={e.title}>
                    {e.title}
                  </div>
                  {e.quote && <div className="mt-0.5 text-fg-3 italic">“{e.quote}”</div>}
                </div>
              ))}
            </div>
          )}
        </div>
      )}
      {pitchFor && (
        <NewPitch
          row={pitchFor}
          open={!!pitchFor}
          onOpenChange={(v) => !v && setPitchFor(null)}
          brandDefaults={{ brand: b.name, website: b.website, product: b.category && b.category !== 'other' ? `Category: ${b.category}` : '' }}
          onDone={() => afterPitch(pitchFor.creatorId)}
        />
      )}
      <Dialog open={!!showing} onOpenChange={(v) => !v && setShowing(null)} title={showing ? `${showing.brand} × ${showing.facts.channel}` : ''} size="lg">
        {showing && <PitchView p={showing} />}
      </Dialog>
    </li>
  )
}

function AddBrand({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  const qc = useQueryClient()
  const [name, setName] = useState('')
  const [website, setWebsite] = useState('')
  const [greek, setGreek] = useState(true)
  const add = useMutation({
    mutationFn: () => api.addBrand({ name, website, greek }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['brands'] })
      onOpenChange(false)
      setName('')
      setWebsite('')
    },
    onError: (e: Error) => toast.error('Could not add the brand', { description: e.message }),
  })
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title="Add a brand that you know"
      footer={
        <Button variant="brand" loading={add.isPending} disabled={!name.trim()} onClick={() => add.mutate()}>
          Add
        </Button>
      }
    >
      <div className="space-y-3">
        <Field label="Name">
          <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Skroutz" />
        </Field>
        <Field label="Website" hint="Optional">
          <Input value={website} onChange={(e) => setWebsite(e.target.value)} placeholder="https://…" spellCheck={false} />
        </Field>
        <Switch checked={greek} onChange={setGreek} label="Greek brand" />
      </div>
    </Dialog>
  )
}

export function BrandsTab({ channels }: { channels: SponsorChannel[] }) {
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['brands'], queryFn: api.brands })
  const [kind, setKind] = useState<'all' | 'greek' | 'intl'>('all')
  const [status, setStatus] = useState<'all' | BrandStatus>('all')
  const [text, setText] = useState('')
  const [category, setCategory] = useState('all')
  const [proof, setProof] = useState<'all' | Proof>('all')
  const [focus, setFocus] = useState('all')
  const [adding, setAdding] = useState(false)
  const scan = useMutation({
    mutationFn: () => api.scanBrands({}),
    onSuccess: (job) => trackJob(job, { success: 'The search for sponsors is ready', onDone: () => qc.invalidateQueries({ queryKey: ['brands'] }) }),
    onError: (e: Error) => toast.error('Could not start the search', { description: e.message }),
  })
  const all = q.data ?? []
  const list = useMemo(() => {
    const needle = text.trim().toLowerCase()
    const chosen = focus === 'all' ? 0 : Number(focus)
    const scoreFor = (b: Brand) => (b.matches ?? []).find((m) => m.creatorId === chosen)?.score ?? 0
    const filtered = all.filter(
      (b) =>
        (kind === 'all' || (kind === 'greek' ? b.greek : !b.greek)) &&
        (category === 'all' || (b.category || 'other') === category) &&
        (proof === 'all' || proofOf(b) === proof) &&
        (status === 'all' || (b.status || 'new') === status) &&
        (!needle || b.name.toLowerCase().includes(needle) || (b.category ?? '').toLowerCase().includes(needle) || (b.evidence ?? []).some((e) => e.channel.toLowerCase().includes(needle))),
    )
    // The best brands for one channel first.
    return chosen ? [...filtered].sort((x, y) => scoreFor(y) - scoreFor(x)) : filtered
  }, [all, kind, status, text, category, proof, focus])
  const last = all.flatMap((b) => b.evidence ?? []).reduce((t, e) => (e.scannedAt > t ? e.scannedAt : t), '')
  return (
    <div className="space-y-4">
      <Card className="flex flex-wrap items-center gap-3 p-4">
        <p className="min-w-[260px] flex-1 text-[13px] text-fg-2">
          The list has brands from web research, and brands from a search of YouTube. The search reads public videos of Greek channels and finds declared partnerships, for example “σε συνεργασία με” or “#ad”. It also searches for each brand on the list. Each brand shows its proof. The proof shows who works with creators, not how much they pay.
          {last && <span className="text-fg-3"> Last search: {ago(last)}.</span>}
        </p>
        <Button variant="secondary" icon={<Plus className="size-4" />} onClick={() => setAdding(true)}>
          Add a brand
        </Button>
        <Button variant="brand" icon={<Search className="size-4" />} loading={scan.isPending} onClick={() => scan.mutate()}>
          Search YouTube now
        </Button>
      </Card>
      <div className="flex flex-wrap items-center gap-2">
        <Segmented
          size="sm"
          value={kind}
          onChange={(v) => setKind(v as typeof kind)}
          options={[
            { value: 'all', label: `All ${all.length}` },
            { value: 'greek', label: `Greek ${all.filter((b) => b.greek).length}` },
            { value: 'intl', label: `International ${all.filter((b) => !b.greek).length}` },
          ]}
        />
        <Select
          value={focus}
          onChange={setFocus}
          options={[{ value: 'all', label: 'Best match for: any channel' }, ...channels.map((c) => ({ value: String(c.creatorId), label: `Best match for: ${c.title}` }))]}
          ariaLabel="Best match for a channel"
          className="w-64"
        />
        <Select
          value={category}
          onChange={setCategory}
          options={[
            { value: 'all', label: 'Any category' },
            ...CATEGORIES.map((c) => ({ value: c, label: `${label(c)} (${all.filter((b) => (b.category || 'other') === c).length})` })),
          ]}
          ariaLabel="Filter by category"
          className="w-44"
        />
        <Select
          value={proof}
          onChange={(v) => setProof(v as typeof proof)}
          options={[
            { value: 'all', label: 'Any proof' },
            ...PROOF_ORDER.map((p) => ({ value: p, label: `${PROOF[p].filter} (${all.filter((b) => proofOf(b) === p).length})` })).filter((o) => !o.label.endsWith('(0)')),
          ]}
          ariaLabel="Filter by proof"
          className="w-56"
        />
        <Select value={status} onChange={(v) => setStatus(v as typeof status)} options={[{ value: 'all', label: 'Any status' }, ...STATUS]} ariaLabel="Filter by status" className="w-44" />
        <Input value={text} onChange={(e) => setText(e.target.value)} placeholder="Search a brand, category or channel" className="max-w-xs" />
      </div>
      {q.isLoading ? (
        <Skeleton className="h-64" />
      ) : q.error ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : !list.length ? (
        <Card>
          <EmptyState
            className="py-12"
            icon={<Search />}
            title={all.length ? 'No brand matches this filter' : 'No brands yet'}
            description={all.length ? 'Change the filter above.' : 'Click “Search YouTube now”. It reads about 150 Greek channels and searches for each brand. It runs in the background.'}
          />
        </Card>
      ) : (
        <Card>
          <ul className="divide-y divide-[var(--line)]">
            {list.map((b) => (
              <BrandRow key={b.id} b={b} channels={channels} focus={focus === 'all' ? undefined : Number(focus)} />
            ))}
          </ul>
        </Card>
      )}
      <AddBrand open={adding} onOpenChange={setAdding} />
    </div>
  )
}
