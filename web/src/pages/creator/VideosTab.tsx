import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Clapperboard, RefreshCw, Search, Video as VideoIcon, Wand2, X } from 'lucide-react'
import { api } from '@/lib/api'
import { cn, compact, date, num, score as fmtScore, bandColor } from '@/lib/format'
import { useLocalState } from '@/lib/hooks'
import { trackJob } from '@/lib/live'
import { ELEMENTS, VIDEO_ELEMENTS } from '@/lib/meta'
import type { Video, VideoElement } from '@/lib/types'
import { Badge, Button, Card, Checkbox, EmptyState, ErrorState, IconButton, Input, Segmented, Select, Skeleton, Spinner, Tooltip } from '@/components/ui'
import { ElementLabel, ElementStrip, ScorePill } from '@/components/score'
import { VideoThumb, useDefaultTargets } from '@/components/domain'
import { Perf, hasAudit, list, useReaudit, videoScore, videoScores } from '@/components/creator/shared'
import type { TabProps } from './common'

type SortKey = 'newest' | 'score' | '-score' | '-views'
type Kind = 'all' | 'long' | 'shorts'

const SORT_OPTIONS = [
  { value: 'newest', label: 'Newest first' },
  { value: 'score', label: 'Worst score first' },
  { value: '-score', label: 'Best score first' },
  { value: '-views', label: 'Most viewed' },
  ...VIDEO_ELEMENTS.map((e) => ({ value: `el:${e}`, label: `Worst ${ELEMENTS[e].label.toLowerCase()} first`, hint: 'Focus on one element' })),
]

/** Accent-insensitive lowercase (Greek tonos, diaeresis…). */
export function fold(s: string): string {
  return (s ?? '').normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
}

export function VideosTab({ creator: c }: TabProps) {
  const nav = useNavigate()
  const [params, setParams] = useSearchParams()
  const rawEl = params.get('el') as VideoElement | null
  const el = rawEl && VIDEO_ELEMENTS.includes(rawEl) ? rawEl : null
  const [sort, setSort] = useState<SortKey>('newest')
  const [kind, setKind] = useLocalState<Kind>('creator-videos:kind', 'all')
  const [search, setSearch] = useState('')
  const [selected, setSelected] = useState<Set<string>>(new Set())
  const [limit, setLimit] = useState(60)
  const [running, setRunning] = useState(false)
  const targets = useDefaultTargets()
  const reaudit = useReaudit()

  // element focus ranks client-side from the newest list
  const serverSort: SortKey = el ? 'newest' : sort
  const shorts = kind === 'all' ? undefined : kind === 'shorts' ? 1 : 0
  const q = useQuery({
    queryKey: ['creator-videos', c.id, serverSort, kind],
    queryFn: () => api.creatorVideos(c.id, { sort: serverSort, shorts }),
    placeholderData: keepPreviousData,
  })

  useEffect(() => setLimit(60), [sort, kind, el, search])

  const rows = useMemo(() => {
    let vs = list(q.data)
    const f = fold(search.trim())
    if (f) vs = vs.filter((v) => fold(v.title).includes(f) || v.id === search.trim())
    if (el) {
      vs = [...vs].sort((a, b) => {
        const x = videoScore(a, el) || 99
        const y = videoScore(b, el) || 99
        return x - y
      })
    }
    return vs
  }, [q.data, search, el])

  const setSortValue = (v: string) => {
    if (v.startsWith('el:')) {
      setParams(
        (p) => {
          const n = new URLSearchParams(p)
          n.set('el', v.slice(3))
          return n
        },
        { replace: true },
      )
    } else {
      setSort(v as SortKey)
      if (el)
        setParams(
          (p) => {
            const n = new URLSearchParams(p)
            n.delete('el')
            return n
          },
          { replace: true },
        )
    }
  }

  const visible = rows.slice(0, limit)
  const allSel = visible.length > 0 && visible.every((v) => selected.has(v.id))
  const someSel = !allSel && visible.some((v) => selected.has(v.id))
  const toggle = (id: string, on: boolean) =>
    setSelected((s) => {
      const n = new Set(s)
      if (on) n.add(id)
      else n.delete(id)
      return n
    })

  const optimize = async () => {
    const ids = [...selected]
    if (!ids.length || !targets.length) return
    setRunning(true)
    let ok = 0
    const byId = new Map(list(q.data).map((v) => [v.id, v]))
    for (const id of ids) {
      try {
        const job = await api.generate({ task: 'full', videoId: id, targets })
        trackJob(job, { success: `Optimization ready · ${byId.get(id)?.title ?? id}`, silent: ids.length > 3 })
        ok++
      } catch (e) {
        toast.error(`Could not start optimization for ${byId.get(id)?.title ?? id}`, { description: e instanceof Error ? e.message : String(e) })
      }
    }
    setRunning(false)
    if (ok) {
      toast.success(`AI optimization started for ${ok} video${ok === 1 ? '' : 's'}`, {
        description: `Using ${targets.map((t) => t.model || t.provider).join(', ')}. Suggestions appear in each video and in Activity.`,
      })
      setSelected(new Set())
    }
  }

  if (!q.isLoading && !q.error && list(q.data).length === 0 && kind === 'all') {
    return (
      <Card>
        <EmptyState
          icon={<VideoIcon />}
          title={hasAudit(c) ? 'No videos analyzed' : 'No videos yet'}
          description={hasAudit(c) ? 'The last audit found no public videos. Re-audit after the creator uploads.' : 'Videos appear here after the first audit.'}
          action={
            <Button variant="secondary" icon={<RefreshCw className="size-4" />} loading={reaudit.isPending} onClick={() => reaudit.mutate(c)}>
              {hasAudit(c) ? 'Re-audit' : 'Start audit'}
            </Button>
          }
        />
      </Card>
    )
  }

  const aiDisabledReason = !targets.length ? 'Connect an AI model in AI Hub first.' : undefined

  return (
    <Card className="overflow-hidden">
      <div className="flex flex-wrap items-center gap-2 border-b border-line px-4 py-3">
        <Input
          inputSize="sm"
          className="w-full sm:w-64"
          icon={<Search />}
          placeholder="Search titles"
          aria-label="Search videos"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          right={
            search ? (
              <IconButton size="sm" label="Clear search" onClick={() => setSearch('')}>
                <X className="size-3.5" />
              </IconButton>
            ) : undefined
          }
        />
        <Segmented<Kind>
          size="sm"
          value={kind}
          onChange={setKind}
          options={[
            { value: 'all', label: 'All' },
            { value: 'long', label: 'Long-form' },
            { value: 'shorts', label: 'Shorts', icon: <Clapperboard className="size-3.5" /> },
          ]}
        />
        <Select size="sm" className="w-56" ariaLabel="Sort videos" value={el ? `el:${el}` : sort} onChange={setSortValue} options={SORT_OPTIONS} />
        {el && (
          <Badge tone="accent" className="h-7 gap-1.5 pr-1">
            <ElementLabel element={el} short className="text-[12px] text-fg" />
            focus
            <button
              type="button"
              aria-label="Clear element focus"
              className="ml-0.5 rounded p-0.5 hover:bg-surface-3"
              onClick={() => setSortValue('newest')}
            >
              <X className="size-3" />
            </button>
          </Badge>
        )}
        <div className="ml-auto flex items-center gap-2">
          {q.isFetching && !q.isLoading && <Spinner />}
          <span className="text-[12px] text-fg-3 tabular">
            {num(rows.length)} video{rows.length === 1 ? '' : 's'}
          </span>
        </div>
      </div>

      {selected.size > 0 && (
        <div className="flex flex-wrap items-center gap-2 border-b border-line bg-accent-soft/60 px-4 py-2 animate-fade-in">
          <span className="text-[13px] font-medium text-fg tabular">{selected.size} selected</span>
          <Tooltip content={aiDisabledReason ?? `Titles, description, tags and a thumbnail concept with ${targets.map((t) => t.model || t.provider).join(', ')}`}>
            <span>
              <Button size="sm" variant="brand" icon={<Wand2 className="size-3.5" />} disabled={Boolean(aiDisabledReason)} loading={running} onClick={optimize}>
                AI full optimization
              </Button>
            </span>
          </Tooltip>
          {aiDisabledReason && (
            <Link to="/ai" className="text-[12.5px] font-medium text-accent hover:underline">
              Open AI Hub
            </Link>
          )}
          <Button size="sm" variant="ghost" onClick={() => setSelected(new Set())}>
            Clear
          </Button>
        </div>
      )}

      {q.error ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : q.isLoading ? (
        <div className="divide-y divide-[var(--line)]">
          {Array.from({ length: 8 }).map((_, i) => (
            <div key={i} className="flex items-center gap-4 px-4 py-3">
              <Skeleton className="size-4" />
              <Skeleton className="h-[63px] w-[112px] rounded-lg" />
              <div className="flex-1 space-y-2">
                <Skeleton className="h-4 w-3/4" />
                <Skeleton className="h-3 w-1/3" />
              </div>
              <Skeleton className="h-6 w-[180px]" />
            </div>
          ))}
        </div>
      ) : rows.length === 0 ? (
        <EmptyState
          className="py-12"
          icon={<Search />}
          title="No videos match"
          description="Try another search or switch between long-form and Shorts."
          action={
            <Button
              variant="secondary"
              onClick={() => {
                setSearch('')
                setKind('all')
              }}
            >
              Reset filters
            </Button>
          }
        />
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[980px] text-[13px]">
            <thead className="border-b border-line bg-surface-2/60 text-[12px] text-fg-3">
              <tr>
                <th className="w-10 py-2 pr-1 pl-4">
                  <Checkbox
                    checked={allSel ? true : someSel ? 'indeterminate' : false}
                    onChange={(v) =>
                      setSelected((s) => {
                        const n = new Set(s)
                        for (const x of visible) {
                          if (v) n.add(x.id)
                          else n.delete(x.id)
                        }
                        return n
                      })
                    }
                  />
                </th>
                <th className="px-2 py-2 text-left font-medium">Video</th>
                <th className="px-2 py-2 text-left font-medium">Published</th>
                <th className="px-2 py-2 text-right font-medium">Views</th>
                <th className="px-2 py-2 text-right font-medium" title="Views compared with the channel median">
                  Performance
                </th>
                {el && <th className="px-2 py-2 text-center font-medium text-fg">{ELEMENTS[el].label}</th>}
                <th className="px-2 py-2 text-left font-medium">
                  <span className="flex gap-1" aria-label="Element scores: title, thumbnail, description, tags, links">
                    {VIDEO_ELEMENTS.map((e) => (
                      <span key={e} className="w-8 text-center text-[10.5px]" title={ELEMENTS[e].label}>
                        {ELEMENTS[e].short}
                      </span>
                    ))}
                  </span>
                </th>
                <th className="py-2 pr-4 pl-2 text-right font-medium">Overall</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--line)]">
              {visible.map((v) => (
                <VideoRow
                  key={v.id}
                  video={v}
                  el={el}
                  selected={selected.has(v.id)}
                  onSelect={(on) => toggle(v.id, on)}
                  onOpen={() => nav(`/videos/${v.id}`)}
                />
              ))}
            </tbody>
          </table>
          {rows.length > limit && (
            <div className="border-t border-line p-3 text-center">
              <Button size="sm" variant="ghost" onClick={() => setLimit((l) => l + 60)}>
                Show {Math.min(60, rows.length - limit)} more of {num(rows.length - limit)}
              </Button>
            </div>
          )}
        </div>
      )}
    </Card>
  )
}

function VideoRow({
  video: v,
  el,
  selected,
  onSelect,
  onOpen,
}: {
  video: Video
  el: VideoElement | null
  selected: boolean
  onSelect: (on: boolean) => void
  onOpen: () => void
}) {
  const focus = el ? videoScore(v, el) : 0
  return (
    <tr
      tabIndex={0}
      onClick={onOpen}
      onKeyDown={(e) => {
        if (e.target === e.currentTarget && e.key === 'Enter') onOpen()
      }}
      className={cn('cursor-pointer transition-colors outline-none hover:bg-surface-2/70 focus-visible:bg-surface-2', selected && 'bg-accent-soft/40')}
    >
      <td className="py-2.5 pr-1 pl-4" onClick={(e) => e.stopPropagation()}>
        <Checkbox checked={selected} onChange={onSelect} />
      </td>
      <td className="px-2 py-2.5">
        <div className="flex min-w-0 items-center gap-3">
          <VideoThumb video={v} showScore={false} className="w-[112px]" />
          <div className="min-w-0 max-w-[460px]">
            <div className="line-clamp-2 text-[13.5px] leading-snug font-medium text-fg">{v.title || 'Untitled'}</div>
            <div className="mt-1 flex flex-wrap items-center gap-1.5">
              {v.isShort && <Badge>Short</Badge>}
              {v.isLive && <Badge tone="critical">Live</Badge>}
              {v.thumb && !v.thumb.customLikely && <Badge tone="warning">Auto thumbnail</Badge>}
              {v.tagsKnown && (v.tags ?? []).length === 0 && <Badge tone="serious">No tags</Badge>}
            </div>
          </div>
        </div>
      </td>
      <td className="px-2 py-2.5 whitespace-nowrap text-fg-2">{date(v.publishedAt)}</td>
      <td className="px-2 py-2.5 text-right whitespace-nowrap text-fg-2 tabular" title={`${num(v.views)} views`}>
        {compact(v.views)}
      </td>
      <td className="px-2 py-2.5 text-right">
        <Perf value={v.performance} />
      </td>
      {el && (
        <td className="px-2 py-2.5 text-center">
          <span
            className="inline-flex h-7 min-w-11 items-center justify-center rounded-md px-1.5 text-[13px] font-semibold tabular text-fg ring-1 ring-[var(--line-strong)]"
            style={{ background: focus > 0 ? `color-mix(in oklab, ${bandColor(focus)}, transparent 72%)` : 'var(--surface-3)' }}
          >
            {fmtScore(focus)}
          </span>
        </td>
      )}
      <td className="px-2 py-2.5">
        <ElementStrip scores={videoScores(v)} />
      </td>
      <td className="py-2.5 pr-4 pl-2 text-right">
        <ScorePill value={v.scores?.overall} />
      </td>
    </tr>
  )
}
