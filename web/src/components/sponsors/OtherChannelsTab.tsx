// Sponsors for a channel that is not connected yet: the best brands from its public
// numbers, and a message for the creator. It gives the creator a reason to say yes.
// No brand gets a pitch here: that needs the creator's OK and the real numbers.
import { useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { AlertTriangle, ChevronDown, ExternalLink, Lock, Mail, Plus, Search, Send } from 'lucide-react'
import { api } from '@/lib/api'
import { cn, compact, num } from '@/lib/format'
import type { PreviewBrand, SponsorChannel, SponsorPreview } from '@/lib/types'
import { Avatar, Badge, Button, Card, CopyButton, Dialog, EmptyState, ErrorState, Input, Segmented, Select, Skeleton, Switch, Textarea } from '@/components/ui'
import { InviteDialog } from '@/components/settings/InviteDialog'
import { OutreachComposer } from '@/components/leads/OutreachComposer'
import { PitchPagePanel } from '@/components/pitch/PitchPagePanel'
import { PROOF, categoryLabel, scoreTone } from './BrandsTab'

function Stat({ label, value, hint, tone }: { label: string; value: string; hint?: string; tone?: 'good' | 'bad' }) {
  return (
    <div className="min-w-0 rounded-xl border border-line bg-surface-2 px-3 py-2">
      <div className="truncate text-[11.5px] text-fg-3">{label}</div>
      <div className={cn('text-[17px] font-semibold text-fg tabular', tone === 'good' && 'text-good-text', tone === 'bad' && 'text-critical-text')}>{value}</div>
      {hint && <div className="truncate text-[11px] text-fg-3">{hint}</div>}
    </div>
  )
}

/** A number that only a connected channel gives. */
function Locked({ label }: { label: string }) {
  return (
    <div className="min-w-0 rounded-xl border border-dashed border-line px-3 py-2">
      <div className="truncate text-[11.5px] text-fg-3">{label}</div>
      <div className="flex items-center gap-1.5 py-[3px] text-[12.5px] text-fg-3">
        <Lock className="size-3.5" /> After it connects
      </div>
    </div>
  )
}

function BrandLine({ b }: { b: PreviewBrand }) {
  const [open, setOpen] = useState(false)
  const proof = b.proof ? PROOF[b.proof] : undefined
  return (
    <li className="px-4 py-2.5">
      <button className="flex w-full items-center gap-3 text-left" onClick={() => setOpen((v) => !v)}>
        <ChevronDown className={cn('size-3.5 shrink-0 text-fg-3 transition-transform', open && 'rotate-180')} />
        <span className="flex min-w-0 flex-1 flex-wrap items-center gap-1.5">
          <span className="text-[13.5px] font-semibold text-fg">{b.name}</span>
          {b.category && b.category !== 'other' && <Badge tone="neutral">{categoryLabel(b.category)}</Badge>}
          {b.greek ? <Badge tone="info">Greek</Badge> : <Badge tone="neutral">International</Badge>}
          {proof && <Badge tone={proof.tone}>{proof.badge}</Badge>}
          {b.regulated && <Badge tone="warning">Regulated</Badge>}
          {b.ownDeal && <Badge tone="good">Already in this channel's videos</Badge>}
        </span>
        <b className={cn('shrink-0 text-[15px] tabular', scoreTone(b.score))}>{b.score}%</b>
      </button>
      {open && (
        <div className="mt-2 space-y-2 pl-6 text-[12.5px]">
          <ul className="list-disc space-y-0.5 pl-4 text-fg-2">
            {b.reasons.map((r, i) => (
              <li key={i}>{r}</li>
            ))}
          </ul>
          {(b.warnings ?? []).map((w, i) => (
            <p key={i} className="text-critical-text">
              {w}
            </p>
          ))}
          {b.videos > 0 && (
            <p className="text-fg-2">
              Found in {num(b.videos)} video{b.videos === 1 ? '' : 's'} of {num(b.channels)} channel{b.channels === 1 ? '' : 's'}
              {b.topChannel ? `. Largest: ${b.topChannel} (${compact(b.topSubscribers ?? 0)})` : ''}.
            </p>
          )}
          {b.proofText && <p className="text-fg-2">{b.proofText}</p>}
          {b.sourceUrl && (
            <a href={b.sourceUrl} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-accent hover:underline">
              Open the source <ExternalLink className="size-3" />
            </a>
          )}
        </div>
      )}
    </li>
  )
}

function Preview({ p, onEmail }: { p: SponsorPreview; onEmail?: () => void }) {
  const qc = useQueryClient()
  const [lang, setLang] = useState<'el' | 'en'>('el')
  const [category, setCategory] = useState('all')
  const [regulated, setRegulated] = useState(false)
  const [more, setMore] = useState(false)
  const [invite, setInvite] = useState(false)
  const niches = useQuery({ queryKey: ['niches'], queryFn: api.niches, staleTime: 3600_000 })
  const topic = useMutation({
    mutationFn: (v: string) => api.patchCreator(p.creatorId, { category: v }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sponsor-preview', p.creatorId] }),
    onError: (e: Error) => toast.error('Could not save', { description: e.message }),
  })
  const f = p.facts
  const usable = p.brands.filter((b) => regulated || !b.regulated)
  const list = usable.filter((b) => category === 'all' || b.category === category)
  const categories = useMemo(() => [...new Set(usable.map((b) => b.category || 'other'))].sort(), [usable])
  // Your own changes to the message stay until you change the language.
  const [edited, setEdited] = useState<string | null>(null)
  const message = edited ?? (lang === 'el' ? p.messageEl : p.messageEn)
  return (
    <div className="space-y-4">
      <Card className="space-y-3.5 p-4">
        <div className="flex flex-wrap items-center gap-3">
          <Avatar name={p.title} src={p.avatarUrl} size={40} />
          <div className="min-w-0 flex-1">
            <Link to={`/creators/${p.creatorId}`} className="block truncate text-[15px] font-semibold text-fg hover:underline">
              {p.title}
            </Link>
            <div className="truncate text-[12px] text-fg-3">{p.handle}</div>
          </div>
          <Select
            value={p.topic || ''}
            onChange={(v) => topic.mutate(v)}
            options={(niches.data ?? []).map((n) => ({ value: n.id, label: n.label }))}
            placeholder="Topic of the channel"
            ariaLabel="Topic of the channel"
            className="w-48"
          />
          {onEmail && (
            <Button variant="secondary" icon={<Mail className="size-4" />} onClick={onEmail}>
              Write an e-mail with AI
            </Button>
          )}
          <Button variant="brand" icon={<Send className="size-4" />} onClick={() => setInvite(true)}>
            Invite to connect
          </Button>
        </div>
        {p.topicGuessed && <p className="text-[12px] text-fg-3">ViewForge guessed this topic from the titles of the videos. Choose another topic if it is wrong.</p>}
        {!p.connected && (
          <div className="flex items-start gap-2 rounded-xl border border-line bg-surface-2 p-3 text-[12.5px] text-fg-2">
            <AlertTriangle className="mt-0.5 size-3.5 shrink-0 text-[var(--warning)]" />
            <span>
              <b className="text-fg">This channel is not connected, so these are public numbers only.</b> Show the creator which brands fit. A pitch to a brand needs the creator's OK and the exact numbers, so it starts after the channel connects.
            </span>
          </div>
        )}
        <div className="grid grid-cols-2 gap-2 md:grid-cols-4">
          <Stat label="Subscribers" value={num(f.subscribers)} />
          <Stat label="Average views, latest 10 videos" value={num(f.avgViews)} hint={`median ${num(f.medianViews)}`} />
          <Stat label="Latest videos: newer against older" value={f.viewsTrend ? `${f.viewsTrend > 0 ? '+' : '−'}${Math.abs(f.viewsTrend * 100).toFixed(0)}%` : '–'} tone={f.viewsTrend > 0 ? 'good' : f.viewsTrend < 0 ? 'bad' : undefined} />
          <Stat label="Videos per month" value={f.uploadsPerMonth.toFixed(1)} hint={f.avgShortViews ? `Shorts: ${num(f.avgShortViews)} views each` : undefined} />
          {!p.connected && (
            <>
              <Locked label="Gender of the audience" />
              <Locked label="Age of the audience" />
              <Locked label="Country of the audience" />
              <Locked label="Thumbnail CTR" />
            </>
          )}
        </div>
      </Card>
      <Card className="space-y-3 p-4">
        <div className="flex flex-wrap items-center gap-2">
          <div className="mr-auto text-[14px] font-semibold text-fg">Message for the creator</div>
          <Segmented
            size="sm"
            value={lang}
            onChange={(v) => {
              setLang(v as 'el' | 'en')
              setEdited(null)
            }}
            options={[
              { value: 'el', label: 'Greek' },
              { value: 'en', label: 'English' },
            ]}
          />
          <CopyButton text={message} label="Copy the message" />
        </div>
        <Textarea value={message} onChange={(e) => setEdited(e.target.value)} rows={20} />
        <p className="text-[12px] text-fg-3">It names only brands with real proof, and never betting or alcohol. It promises no deal and no amount. You can change the text before you copy it.</p>
      </Card>
      <Card>
        <div className="flex flex-wrap items-center gap-3 border-b border-line px-4 py-3">
          <div className="mr-auto text-[14px] font-semibold text-fg">Best brands for this channel</div>
          <Select
            value={category}
            onChange={setCategory}
            options={[{ value: 'all', label: 'Any category' }, ...categories.map((c) => ({ value: c, label: categoryLabel(c) }))]}
            ariaLabel="Filter by category"
            className="w-44"
          />
          <Switch checked={regulated} onChange={setRegulated} label="Show betting and alcohol" />
        </div>
        <ul className="divide-y divide-[var(--line)]">
          {(more ? list : list.slice(0, 25)).map((b) => (
            <BrandLine key={b.id} b={b} />
          ))}
        </ul>
        {!more && list.length > 25 && (
          <div className="border-t border-line p-3 text-center">
            <Button size="sm" variant="secondary" onClick={() => setMore(true)}>
              Show all {list.length}
            </Button>
          </div>
        )}
      </Card>
      <PitchPagePanel creatorId={p.creatorId} />
      <InviteDialog open={invite} onOpenChange={setInvite} creatorId={p.creatorId} />
    </div>
  )
}

export function OtherChannelsTab({ connected }: { connected: SponsorChannel[] }) {
  const qc = useQueryClient()
  const [params, setParams] = useSearchParams()
  const id = Number(params.get('creator')) || 0
  const [link, setLink] = useState('')
  const [email, setEmail] = useState(false)
  const creators = useQuery({ queryKey: ['creators', 'all'], queryFn: () => api.creators({}), staleTime: 60_000 })
  const others = useMemo(() => {
    const on = new Set(connected.map((c) => c.creatorId))
    return (creators.data ?? [])
      .filter((c) => !on.has(c.id))
      .sort((a, b) => Number(b.status === 'client') - Number(a.status === 'client') || (b.subscribers ?? 0) - (a.subscribers ?? 0))
  }, [creators.data, connected])
  const choose = (v: number) => setParams({ tab: 'other', creator: String(v) })
  const add = useMutation({
    mutationFn: () => api.addCreator({ input: link.trim() }),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ['creators'] })
      setLink('')
      choose(r.creator.id)
    },
    onError: (e: Error) => toast.error('Could not add this channel', { description: e.message }),
  })
  const q = useQuery({ queryKey: ['sponsor-preview', id], queryFn: () => api.sponsorPreview(id), enabled: id > 0, staleTime: 5 * 60_000 })
  const creator = (creators.data ?? []).find((c) => c.id === id)
  return (
    <div className="space-y-4">
      <Card className="flex flex-wrap items-center gap-3 p-4">
        <p className="min-w-[260px] flex-1 text-[13px] text-fg-2">Choose any channel, also one that is not connected yet. ViewForge finds the brands that fit it from its public numbers, and writes a message that you can send to the creator.</p>
        <Select
          value={id ? String(id) : ''}
          onChange={(v) => choose(Number(v))}
          options={others.map((c) => ({ value: String(c.id), label: `${c.title || c.channelId} · ${compact(c.subscribers ?? 0)}` }))}
          placeholder={creators.isLoading ? 'Loading…' : 'Choose a channel'}
          ariaLabel="Choose a channel"
          className="w-64"
        />
        <form
          className="flex items-center gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            if (link.trim()) add.mutate()
          }}
        >
          <Input value={link} onChange={(e) => setLink(e.target.value)} placeholder="Or paste a YouTube link" spellCheck={false} className="w-56" />
          <Button type="submit" variant="secondary" icon={<Plus className="size-4" />} loading={add.isPending} disabled={!link.trim()}>
            Add
          </Button>
        </form>
      </Card>
      {!id ? (
        <Card>
          <EmptyState className="py-12" icon={<Search />} title="Choose a channel" description="Choose a channel above, or paste the YouTube link of a new channel." />
        </Card>
      ) : q.isLoading ? (
        <Skeleton className="h-96" />
      ) : q.error ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : q.data ? (
        <Preview p={q.data} onEmail={creator ? () => setEmail(true) : undefined} />
      ) : null}
      {creator && (
        <Dialog open={email} onOpenChange={setEmail} title={`E-mail to ${creator.title}`} size="lg">
          <OutreachComposer creator={creator} />
        </Dialog>
      )}
    </div>
  )
}
