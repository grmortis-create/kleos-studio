import { useMemo, useState, type ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { ArrowLeftRight, Hash, Search, Tags, TrendingUp, Trophy, Type, X } from 'lucide-react'
import { api } from '@/lib/api'
import { num, pct } from '@/lib/format'
import { ELEMENTS } from '@/lib/meta'
import type { KeywordStat } from '@/lib/types'
import { Card, CardBody, CardHeader, CopyButton, EmptyState, ErrorState, IconButton, Input, Skeleton, Tooltip } from '@/components/ui'
import { HBarChart } from '@/components/charts'
import { MetricTile, Perf, SortTh, list, sortRows, type SortState } from '@/components/creator/shared'
import { fold } from './VideosTab'
import type { TabProps } from './common'

type Key = 'term' | 'count' | 'videos' | 'inTitle' | 'inTags' | 'inDesc' | 'avgPerf'

/** Count with a thin share-of-videos bar. */
function Coverage({ n, of, color }: { n: number; of: number; color: string }) {
  const share = of ? n / of : 0
  return (
    <Tooltip content={`${n} of ${of} videos with this term`}>
      <span className="inline-flex w-full items-center justify-end gap-2">
        <span className="tabular text-fg-2">{n}</span>
        <span className="h-1 w-12 overflow-hidden rounded-full bg-surface-3">
          <span className="block h-full rounded-full" style={{ width: `${Math.max(n ? 6 : 0, share * 100)}%`, background: color }} />
        </span>
      </span>
    </Tooltip>
  )
}

function GapList({
  icon,
  title,
  hint,
  items,
  detail,
  copy,
}: {
  icon: ReactNode
  title: string
  hint: string
  items: KeywordStat[]
  detail: (k: KeywordStat) => string
  copy?: string
}) {
  return (
    <div className="flex min-w-0 flex-col rounded-xl border border-line bg-surface-2 p-3.5">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="flex items-center gap-1.5 text-[13px] font-semibold text-fg [&>svg]:size-3.5 [&>svg]:text-fg-3">
            {icon}
            {title}
          </div>
          <p className="mt-0.5 text-[12px] text-fg-3">{hint}</p>
        </div>
        {copy && items.length > 0 && <CopyButton text={copy} label="Copy" size="xs" variant="ghost" />}
      </div>
      {items.length === 0 ? (
        <p className="mt-3 text-[12.5px] text-fg-3">Nothing here. Good.</p>
      ) : (
        <ul className="mt-2.5 space-y-1.5">
          {items.map((k) => (
            <li key={k.term} className="flex items-center gap-2 text-[13px]">
              <span className="min-w-0 flex-1 truncate font-medium text-fg">{k.term}</span>
              <span className="shrink-0 text-[11.5px] text-fg-3">{detail(k)}</span>
              <Perf value={k.avgPerf} className="w-12 justify-end" />
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

export function KeywordsTab({ creator: c }: TabProps) {
  const q = useQuery({ queryKey: ['creator-keywords', c.id], queryFn: () => api.creatorKeywords(c.id, 80) })
  const [sort, setSort] = useState<SortState<Key> | null>(null)
  const [search, setSearch] = useState('')
  const kws = list(q.data?.keywords)
  const total = q.data?.videos ?? 0

  const derived = useMemo(() => {
    const titleNotTagged = kws
      .filter((k) => k.inTitle >= 2 && k.inTags < k.inTitle * 0.5)
      .sort((a, b) => b.inTitle - b.inTags - (a.inTitle - a.inTags))
      .slice(0, 8)
    const taggedNotTitled = kws
      .filter((k) => k.inTags >= 2 && k.inTitle === 0)
      .sort((a, b) => b.inTags - a.inTags)
      .slice(0, 8)
    const top = [...kws]
      .filter((k) => k.videos >= 2 && k.avgPerf > 0)
      .sort((a, b) => b.avgPerf - a.avgPerf)
      .slice(0, 12)
    const charted = new Set(top.map((k) => k.term))
    const winners = kws
      .filter((k) => k.avgPerf >= 1.3 && k.videos <= 2 && !charted.has(k.term))
      .sort((a, b) => b.avgPerf - a.avgPerf)
      .slice(0, 8)
    const top20 = [...kws].sort((a, b) => b.videos - a.videos).slice(0, 20)
    const tagCover = top20.length ? top20.filter((k) => k.inTags > 0).length / top20.length : 0
    return { titleNotTagged, taggedNotTitled, winners, top, tagCover }
  }, [kws, total])

  const rows = useMemo(() => {
    const f = fold(search.trim())
    const base = f ? kws.filter((k) => fold(k.term).includes(f)) : kws
    return sort ? sortRows(base, (k) => (sort.key === 'term' ? k.term : k[sort.key]), sort.dir) : base
  }, [kws, search, sort])

  if (q.isLoading)
    return (
      <div className="space-y-4">
        <div className="grid grid-cols-2 gap-4 md:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="h-[104px]" />
          ))}
        </div>
        <div className="grid grid-cols-12 gap-4">
          <Skeleton className="col-span-12 h-96 lg:col-span-5" />
          <Skeleton className="col-span-12 h-96 lg:col-span-7" />
        </div>
      </div>
    )
  if (q.error)
    return (
      <Card>
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      </Card>
    )
  if (!kws.length)
    return (
      <Card>
        <EmptyState icon={<Hash />} title="No keywords yet" description="Keywords are extracted from titles, tags and descriptions after the audit." />
      </Card>
    )

  const withTags = q.data?.videosWithTags ?? 0
  const th = { sort, onSort: setSort }

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-4 md:grid-cols-4">
        <MetricTile label="Videos analyzed" icon={<Type />} value={num(total)} sub={`${num(kws.length)} recurring terms found`} />
        <MetricTile
          label="Videos with tags"
          icon={<Tags />}
          value={total ? pct(withTags / total) : '–'}
          sub={withTags ? `${withTags} of ${total} videos` : 'No tags found (hidden in keyless mode)'}
        />
        <MetricTile label="Tags per video" icon={<Hash />} value={q.data?.avgTags ? q.data.avgTags.toFixed(1) : '–'} sub="Average on tagged videos" />
        <MetricTile label="Top terms in tags" icon={<ArrowLeftRight />} value={pct(derived.tagCover)} sub="Of the 20 most used terms" />
      </div>

      <div className="grid grid-cols-12 gap-4">
        <Card className="col-span-12 lg:col-span-5">
          <CardHeader
            title="Terms that perform"
            subtitle="Average views of videos using the term, × the channel median"
            icon={<TrendingUp className="size-4" />}
          />
          <CardBody>
            {derived.top.length ? (
              <>
                <HBarChart
                  data={derived.top.map((k) => ({
                    label: k.term,
                    value: k.avgPerf,
                    hint: `Avg performance · ${k.videos} videos`,
                    color: k.avgPerf >= 1 ? 'var(--s3)' : 'var(--s8)',
                  }))}
                  format={(v) => `×${v.toFixed(1)}`}
                />
                <p className="mt-2 flex items-center gap-3 text-[12px] text-fg-3">
                  <span className="inline-flex items-center gap-1.5">
                    <span className="size-2.5 rounded-[3px] bg-[var(--s3)]" />
                    Above median
                  </span>
                  <span className="inline-flex items-center gap-1.5">
                    <span className="size-2.5 rounded-[3px] bg-[var(--s8)]" />
                    Below median
                  </span>
                  <span>Terms used in 2+ videos</span>
                </p>
              </>
            ) : (
              <p className="text-[13px] text-fg-3">Not enough repeated terms to compare.</p>
            )}
          </CardBody>
        </Card>

        <Card className="col-span-12 lg:col-span-7">
          <CardHeader title="Keyword gaps" subtitle="Where titles and tags disagree, and topics worth repeating" icon={<ArrowLeftRight className="size-4" />} />
          <CardBody className="grid gap-3 md:grid-cols-2">
            <GapList
              icon={<Type />}
              title="In titles, missing from tags"
              hint="Add these as tags (plus Greeklish variants)."
              items={derived.titleNotTagged}
              detail={(k) => `${k.inTitle} titles · ${k.inTags} tags`}
              copy={derived.titleNotTagged.map((k) => k.term).join(', ')}
            />
            <GapList
              icon={<Tags />}
              title="Tagged, never in titles"
              hint="If they matter, put them in titles; otherwise drop them."
              items={derived.taggedNotTitled}
              detail={(k) => `${k.inTags} tags`}
            />
            <div className="md:col-span-2">
              <GapList
                icon={<Trophy />}
                title="Winning terms used rarely"
                hint="Used in only one or two videos that beat the channel median. Worth another video?"
                items={derived.winners}
                detail={(k) => `${k.videos} video${k.videos === 1 ? '' : 's'}`}
              />
            </div>
          </CardBody>
        </Card>
      </div>

      <Card className="overflow-hidden">
        <CardHeader
          title="All keywords"
          subtitle="Greek and English terms (accents merged, stopwords and template lines removed)"
          icon={<Hash className="size-4" />}
          actions={
            <Input
              inputSize="sm"
              className="w-56"
              icon={<Search />}
              placeholder="Filter terms"
              aria-label="Filter keywords"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              right={
                search ? (
                  <IconButton size="sm" label="Clear" onClick={() => setSearch('')}>
                    <X className="size-3.5" />
                  </IconButton>
                ) : undefined
              }
            />
          }
        />
        <div className="max-h-[560px] overflow-auto border-t border-line">
          <table className="w-full min-w-[720px] text-[13px]">
            <thead className="sticky top-0 z-10 bg-surface-2 text-[12px] shadow-[0_1px_0_var(--line)]">
              <tr>
                <SortTh k="term" label="Term" firstDir="asc" className="pl-5" {...th} />
                <SortTh k="count" label="Uses" align="right" {...th} />
                <SortTh k="videos" label="Videos" align="right" {...th} />
                <SortTh k="inTitle" label="In titles" align="right" {...th} />
                <SortTh k="inTags" label="In tags" align="right" {...th} />
                <SortTh k="inDesc" label="In descriptions" align="right" {...th} />
                <SortTh k="avgPerf" label="Avg performance" align="right" className="pr-5" {...th} />
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--line)]">
              {rows.map((k) => (
                <tr key={k.term} className="hover:bg-surface-2/60">
                  <td className="py-2 pr-2 pl-5 font-medium text-fg">{k.term}</td>
                  <td className="px-2 py-2 text-right tabular text-fg-2">{num(k.count)}</td>
                  <td className="px-2 py-2 text-right tabular text-fg-2">{num(k.videos)}</td>
                  <td className="px-2 py-2">
                    <Coverage n={k.inTitle} of={total} color={ELEMENTS.title.color} />
                  </td>
                  <td className="px-2 py-2">
                    <Coverage n={k.inTags} of={total} color={ELEMENTS.tags.color} />
                  </td>
                  <td className="px-2 py-2">
                    <Coverage n={k.inDesc} of={total} color={ELEMENTS.description.color} />
                  </td>
                  <td className="py-2 pr-5 pl-2 text-right">
                    <Perf value={k.avgPerf} />
                  </td>
                </tr>
              ))}
              {rows.length === 0 && (
                <tr>
                  <td colSpan={7} className="py-10 text-center text-[13px] text-fg-3">
                    No term matches “{search}”.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  )
}
