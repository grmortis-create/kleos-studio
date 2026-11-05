// Sponsors: the real numbers of each connected channel, the media kit, and an AI
// pitch for one brand with the best placement in the video. Each channel stays
// on its own: YouTube's rules forbid combining the data of different channels.
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { AlertTriangle, BadgeEuro, ChevronDown, FileText, Megaphone, Search, Sparkles, Trash2, UserPlus, Users } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, compact, cn, duration, num, pct } from '@/lib/format'
import type { SponsorChannel, SponsorFacts, SponsorPitch } from '@/lib/types'
import { Avatar, Button, Card, Dialog, EmptyState, ErrorState, IconButton, Menu, PageHeader, Select, Skeleton, Switch, Tabs } from '@/components/ui'
import { BrandsTab } from '@/components/sponsors/BrandsTab'
import { OtherChannelsTab } from '@/components/sponsors/OtherChannelsTab'
import { NewPitch, PitchView } from '@/components/sponsors/PitchDialog'

const share = (x: number) => `${(x * 100).toFixed(0)}%`

/** The name of a country from its two letters. */
function countryName(code: string) {
  try {
    return new Intl.DisplayNames(['en'], { type: 'region' }).of(code) ?? code
  } catch {
    return code
  }
}

function Stat({ label, value, hint, tone }: { label: string; value: string; hint?: string; tone?: 'good' | 'bad' }) {
  return (
    <div className="min-w-0 rounded-xl border border-line bg-surface-2 px-3 py-2">
      <div className="truncate text-[11.5px] text-fg-3">{label}</div>
      <div className={cn('text-[17px] font-semibold text-fg tabular', tone === 'good' && 'text-good-text', tone === 'bad' && 'text-critical-text')}>{value}</div>
      {hint && <div className="truncate text-[11px] text-fg-3">{hint}</div>}
    </div>
  )
}

function Facts({ f }: { f: SponsorFacts }) {
  const age = [...(f.ages ?? [])].sort((a, b) => b.share - a.share)[0]
  const gender = (f.genders ?? [])[0]
  const country = (f.countries ?? [])[0]
  return (
    <div className="grid grid-cols-2 gap-2 md:grid-cols-4">
      <Stat label="Average views, latest 10 videos" value={num(f.avgViews)} hint={`median ${num(f.medianViews)}`} />
      <Stat label="Latest videos: newer against older" value={f.viewsTrend ? `${f.viewsTrend > 0 ? '+' : '−'}${Math.abs(f.viewsTrend * 100).toFixed(0)}%` : '–'} tone={f.viewsTrend > 0 ? 'good' : f.viewsTrend < 0 ? 'bad' : undefined} />
      <Stat label="Subscribers" value={num(f.subscribers)} />
      <Stat label="Views in 28 days" value={num(f.views28)} hint={`90 days: ${num(f.views90)}`} />
      <Stat label="Thumbnail CTR, 90 days" value={f.impressions90 ? pct(f.ctr, 1) : '–'} hint={f.impressions90 ? `${compact(f.impressions90)} impressions` : undefined} />
      <Stat label="Average view, 90 days" value={f.avgViewSec ? duration(Math.round(f.avgViewSec)) : '–'} hint={f.avgViewPct ? `${f.avgViewPct.toFixed(0)}% of a video` : undefined} />
      <Stat label="Likes, comments, shares per view" value={f.engagement > 0 ? pct(f.engagement, 1) : '–'} />
      <Stat label="Videos per month" value={f.uploadsPerMonth.toFixed(1)} hint={f.avgShortViews ? `Shorts: ${num(f.avgShortViews)} views each` : undefined} />
      {age && <Stat label="Largest age group" value={age.name.replace(/-$/, '+')} hint={share(age.share)} />}
      {gender && <Stat label="Largest gender" value={gender.name === 'male' ? 'Men' : gender.name === 'female' ? 'Women' : 'Other'} hint={share(gender.share)} />}
      {country && <Stat label="Largest country" value={countryName(country.name)} hint={share(country.share)} />}
    </div>
  )
}

function ChannelCard({ row }: { row: SponsorChannel }) {
  const qc = useQueryClient()
  const [newOpen, setNewOpen] = useState(false)
  const [showing, setShowing] = useState<SponsorPitch | null>(null)
  const [latest, setLatest] = useState(false)
  const key = ['sponsor-pitches', row.creatorId]
  const pitches = useQuery({ queryKey: key, queryFn: () => api.sponsorPitches(row.creatorId) })
  const consent = useMutation({
    mutationFn: (v: boolean) => api.patchCreator(row.creatorId, { sponsorOk: v }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sponsors'] }),
    onError: (e: Error) => toast.error('Could not save', { description: e.message }),
  })
  const niches = useQuery({ queryKey: ['niches'], queryFn: api.niches, staleTime: 3600_000 })
  const topic = useMutation({
    mutationFn: (v: string) => api.patchCreator(row.creatorId, { category: v }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['sponsors'] })
      qc.invalidateQueries({ queryKey: ['brands'] })
    },
    onError: (e: Error) => toast.error('Could not save', { description: e.message }),
  })
  const del = useMutation({
    mutationFn: (id: number) => api.deleteSponsorPitch(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: key }),
  })
  const f = row.facts
  const brands = useQuery({ queryKey: ['brands'], queryFn: api.brands, staleTime: 5 * 60_000 })
  const best = (brands.data ?? [])
    .flatMap((b) => (b.matches ?? []).filter((m) => m.creatorId === row.creatorId).map((m) => ({ brand: b.name, score: m.score, reasons: m.reasons ?? [] })))
    .sort((a, b) => b.score - a.score)
    .slice(0, 6)
  const refresh = async () => {
    const list = await qc.fetchQuery({ queryKey: key, queryFn: () => api.sponsorPitches(row.creatorId) })
    if (list[0]) setShowing(list[0])
  }
  return (
    <Card className="space-y-3.5 p-4">
      <div className="flex flex-wrap items-center gap-3">
        <Avatar name={row.title} src={row.avatarUrl} size={40} />
        <div className="min-w-0 flex-1">
          <Link to={`/creators/${row.creatorId}`} className="block truncate text-[15px] font-semibold text-fg hover:underline">
            {row.title}
          </Link>
          <div className="truncate text-[12px] text-fg-3">{f ? [f.handle, f.category].filter(Boolean).join(' · ') : row.channelName}</div>
        </div>
        <Select
          value={row.category || ''}
          onChange={(v) => topic.mutate(v)}
          options={(niches.data ?? []).map((n) => ({ value: n.id, label: n.label }))}
          placeholder="Topic of the channel"
          ariaLabel="Topic of the channel"
          className="w-48"
        />
        <Switch checked={row.sponsorOk} onChange={(v) => consent.mutate(v)} label="The creator agreed" />
      </div>
      {!f ? (
        <p className="text-[12.5px] text-fg-3">{row.problem}</p>
      ) : (
        <>
          {f.adShare >= 0.3 && (
            <div className="flex items-start gap-2 rounded-xl border border-line bg-surface-2 p-3 text-[12.5px] text-fg-2">
              <AlertTriangle className="mt-0.5 size-3.5 shrink-0 text-[var(--warning)]" />
              <span>
                <b className="text-fg">{share(f.adShare)} of the views of the last 90 days came from paid ads.</b> Do not sell them as organic views. The average views of the latest videos are the fair number.
              </span>
            </div>
          )}
          <Facts f={f} />
          <div>
            <button className="flex items-center gap-1 text-[12.5px] font-medium text-accent" onClick={() => setLatest((v) => !v)}>
              <ChevronDown className={cn('size-3.5 transition-transform', latest && 'rotate-180')} /> Latest videos and their views
            </button>
            {latest && (
              <table className="mt-2 w-full text-[12.5px]">
                <tbody className="divide-y divide-[var(--line)]">
                  {f.latestVideos.map((v) => (
                    <tr key={v.id}>
                      <td className="max-w-[420px] truncate py-1.5 pr-3 text-fg-2">{v.title}</td>
                      <td className="py-1.5 pr-3 text-right font-medium text-fg tabular">{num(v.views)}</td>
                      <td className="py-1.5 text-right whitespace-nowrap text-fg-3 tabular">{v.ageDays} days ago</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </>
      )}
      {best.length > 0 && (
        <div>
          <div className="mb-1.5 text-[12.5px] font-semibold text-fg">Best brands for this channel</div>
          <div className="flex flex-wrap gap-1.5">
            {best.map((b) => (
              <span key={b.brand} className="rounded-lg border border-line bg-surface-2 px-2 py-1 text-[12px] text-fg-2" title={b.reasons.join('\n')}>
                {b.brand} <b className={cn('tabular', b.score >= 70 ? 'text-good-text' : 'text-fg')}>{b.score}%</b>
              </span>
            ))}
            <Link to="/sponsors?tab=find" className="self-center text-[12px] font-medium text-accent hover:underline">
              See all
            </Link>
          </div>
        </div>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <Button size="sm" variant="brand" icon={<Sparkles className="size-3.5" />} disabled={!f || !row.sponsorOk} onClick={() => setNewOpen(true)}>
          Sponsor pitch
        </Button>
        <Menu
          align="start"
          trigger={
            <Button size="sm" variant="secondary" icon={<FileText className="size-3.5" />} iconRight={<ChevronDown className="size-3.5" />} disabled={!f}>
              Media kit
            </Button>
          }
          items={[
            { label: 'Greek PDF', icon: <FileText />, href: api.mediaKitUrl(row.creatorId, 'el') },
            { label: 'English PDF', icon: <FileText />, href: api.mediaKitUrl(row.creatorId, 'en') },
          ]}
        />
        {!row.sponsorOk && <span className="text-[12px] text-fg-3">Get the creator's OK first, then turn on the switch. Their numbers go to the AI and to sponsors.</span>}
      </div>
      {(pitches.data ?? []).length > 0 && (
        <ul className="divide-y divide-[var(--line)] border-t border-line">
          {(pitches.data ?? []).map((p) => (
            <li key={p.id} className="flex items-center gap-2 py-2 text-[12.5px]">
              <Megaphone className="size-3.5 shrink-0 text-fg-3" />
              <button className="min-w-0 flex-1 truncate text-left font-medium text-fg hover:underline" onClick={() => setShowing(p)}>
                {p.brand}
              </button>
              <span className="shrink-0 text-fg-3">{ago(p.at)}</span>
              <IconButton label="Delete this pitch" size="sm" onClick={() => del.mutate(p.id)}>
                <Trash2 className="size-3.5" />
              </IconButton>
            </li>
          ))}
        </ul>
      )}
      <NewPitch row={row} open={newOpen} onOpenChange={setNewOpen} onDone={refresh} />
      <Dialog open={!!showing} onOpenChange={(v) => !v && setShowing(null)} title={showing ? `${showing.brand} × ${row.title}` : ''} size="lg">
        {showing && <PitchView p={showing} />}
      </Dialog>
    </Card>
  )
}

export default function Sponsors() {
  const [params, setParams] = useSearchParams()
  const tab = params.get('tab') === 'find' ? 'find' : params.get('tab') === 'other' ? 'other' : 'channels'
  const q = useQuery({ queryKey: ['sponsors'], queryFn: api.sponsorChannels, staleTime: 5 * 60_000 })
  return (
    <div className="space-y-5">
      <PageHeader
        title="Sponsors"
        subtitle="Find the brands that work with Greek creators, see which of them fit each channel, and pitch them with the real numbers of the channel."
      />
      <Tabs
        value={tab}
        onChange={(v) => setParams(v === 'channels' ? {} : { tab: v })}
        items={[
          { value: 'channels', label: 'Your channels', icon: <Users /> },
          { value: 'other', label: 'Other channels', icon: <UserPlus /> },
          { value: 'find', label: 'Find sponsors', icon: <Search /> },
        ]}
      />
      {tab === 'find' ? (
        <BrandsTab channels={q.data ?? []} />
      ) : tab === 'other' ? (
        <OtherChannelsTab connected={q.data ?? []} />
      ) : q.isLoading ? (
        <Skeleton className="h-72" />
      ) : q.error ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : !(q.data ?? []).length ? (
        <Card>
          <EmptyState
            className="py-12"
            icon={<BadgeEuro />}
            title="No channel is connected yet"
            description="Sponsors ask for real numbers. Connect a channel in Settings → Publishing, or send an invite to the creator."
          />
        </Card>
      ) : (
        (q.data ?? []).map((row) => <ChannelCard key={row.creatorId} row={row} />)
      )}
    </div>
  )
}
