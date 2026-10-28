// Posts grid: cover, kind, date, caption excerpt, counts and the per-post
// scores (caption · hashtags · format) with AI rewrite and edit actions.
import { useState } from 'react'
import { Bookmark, Clapperboard, Eye, Film, Heart, Image as ImageIcon, Layers, MessageCircle, PenLine, Send, Sparkles } from 'lucide-react'
import { cn, compact, date, score as fmtScore, bandColor } from '@/lib/format'
import type { PostKind, PostScore, SocialElementScore, SocialPost } from '@/lib/social'
import { Badge, Button, IconButton, Segmented, Tooltip } from '@/components/ui'
import { CheckList, ScorePill } from '@/components/score'
import { SOCIAL_ELEMENTS } from './shared'

const KIND: Record<PostKind, { label: string; icon: typeof Film }> = {
  reel: { label: 'Reel', icon: Clapperboard },
  video: { label: 'Video', icon: Film },
  carousel: { label: 'Carousel', icon: Layers },
  image: { label: 'Photo', icon: ImageIcon },
  story: { label: 'Story', icon: ImageIcon },
}

function MiniScore({ es }: { es: SocialElementScore }) {
  const v = es.available ? es.score : 0
  const m = SOCIAL_ELEMENTS[es.element]
  return (
    <Tooltip content={`${m.label}: ${es.available ? fmtScore(v) : 'not rated'} - ${es.summary}`}>
      <span
        className="flex h-6 min-w-9 items-center justify-center gap-1 rounded-md px-1 text-[11px] font-semibold tabular"
        style={{ background: v > 0 ? `color-mix(in oklab, ${bandColor(v)}, transparent 80%)` : 'var(--surface-3)', color: 'var(--fg)' }}
      >
        <m.icon className="size-3 opacity-70" />
        {es.available ? fmtScore(v) : '–'}
      </span>
    </Tooltip>
  )
}

type Sort = 'newest' | 'worst' | 'best'

export function PostsGrid({
  posts,
  scores,
  onRewrite,
  onEdit,
  canEdit,
}: {
  posts: SocialPost[]
  scores: Record<string, PostScore>
  onRewrite: (p: SocialPost) => void
  onEdit: (p: SocialPost) => void
  canEdit: boolean
}) {
  const [sort, setSort] = useState<Sort>('newest')
  const [open, setOpen] = useState<string | null>(null)
  const list = [...posts].filter((p) => p.kind !== 'story')
  if (sort !== 'newest') list.sort((a, b) => (scores[a.id]?.overall ?? 0) - (scores[b.id]?.overall ?? 0) || 0)
  if (sort === 'best') list.reverse()
  if (!list.length) return <p className="px-5 pb-5 text-[13px] text-fg-3">No posts yet - connect, look up, import or add a caption by hand.</p>
  return (
    <div className="space-y-3 px-5 pb-5">
      <div className="flex justify-end">
        <Segmented
          size="sm"
          value={sort}
          onChange={setSort}
          options={[
            { value: 'newest', label: 'Newest' },
            { value: 'worst', label: 'Worst first' },
            { value: 'best', label: 'Best first' },
          ]}
        />
      </div>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3">
        {list.map((p) => {
          const s = scores[p.id]
          const k = KIND[p.kind] ?? KIND.image
          const expanded = open === p.id
          return (
            <div key={p.id} className="flex flex-col overflow-hidden rounded-xl border border-line bg-surface">
              <div className="flex gap-3 p-3">
                <div className="relative h-24 w-16 shrink-0 overflow-hidden rounded-lg bg-surface-3">
                  <k.icon className="absolute inset-0 m-auto size-5 text-fg-3" />
                  {p.coverUrl ? (
                    <img
                      src={p.coverUrl}
                      alt=""
                      loading="lazy"
                      referrerPolicy="no-referrer"
                      className="absolute inset-0 size-full object-cover"
                      onError={(e) => ((e.target as HTMLImageElement).style.display = 'none')}
                    />
                  ) : null}
                </div>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-1.5">
                    <Badge icon={<k.icon />}>{k.label}</Badge>
                    {p.durationSec ? <span className="text-[11.5px] text-fg-3 tabular">{Math.round(p.durationSec)} s</span> : null}
                    <span className="ml-auto text-[11.5px] text-fg-3">{date(p.postedAt)}</span>
                  </div>
                  <p className={cn('mt-1.5 text-[12.5px] text-fg-2', expanded ? 'whitespace-pre-wrap' : 'line-clamp-3')}>
                    {p.noCaption ? <span className="text-fg-3 italic">Caption not provided by this source</span> : p.caption || <span className="text-fg-3 italic">No caption</span>}
                  </p>
                </div>
              </div>
              <div className="mt-auto flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-line px-3 py-2 text-[11.5px] text-fg-3 tabular">
                {p.hasCounts || p.likes > 0 ? (
                  <>
                    <span className="inline-flex items-center gap-1">
                      <Heart className="size-3" />
                      {compact(p.likes)}
                    </span>
                    {p.hasCounts && (
                      <span className="inline-flex items-center gap-1">
                        <MessageCircle className="size-3" />
                        {compact(p.comments)}
                      </span>
                    )}
                    {p.views > 0 && (
                      <span className="inline-flex items-center gap-1">
                        <Eye className="size-3" />
                        {compact(p.views)}
                      </span>
                    )}
                    {p.shares > 0 && (
                      <span className="inline-flex items-center gap-1">
                        <Send className="size-3" />
                        {compact(p.shares)}
                      </span>
                    )}
                    {p.saves > 0 && (
                      <span className="inline-flex items-center gap-1">
                        <Bookmark className="size-3" />
                        {compact(p.saves)}
                      </span>
                    )}
                  </>
                ) : (
                  <span>No counts</span>
                )}
                {p.hasInsights && p.reach > 0 && <span>reach {compact(p.reach)}</span>}
                {p.permalink && (
                  <a href={p.permalink} target="_blank" rel="noreferrer" className="ml-auto font-medium text-accent hover:underline">
                    Open
                  </a>
                )}
              </div>
              {s && (
                <div className="flex items-center gap-1.5 border-t border-line px-3 py-2">
                  <ScorePill value={s.overall} size="sm" />
                  <MiniScore es={s.caption} />
                  <MiniScore es={s.hashtags} />
                  <MiniScore es={s.format} />
                  <span className="ml-auto flex items-center gap-0.5">
                    <Button size="xs" variant="ghost" onClick={() => setOpen(expanded ? null : p.id)}>
                      {expanded ? 'Hide' : 'Checks'}
                    </Button>
                    {canEdit && (
                      <>
                        <Tooltip content={p.noCaption ? 'The caption is unknown - import the export or edit the post first' : 'Rewrite the caption with AI'}>
                          <span>
                            <IconButton size="sm" label="Rewrite caption with AI" disabled={p.noCaption} onClick={() => onRewrite(p)}>
                              <Sparkles className="size-3.5" />
                            </IconButton>
                          </span>
                        </Tooltip>
                        <IconButton size="sm" label="Edit post" onClick={() => onEdit(p)}>
                          <PenLine className="size-3.5" />
                        </IconButton>
                      </>
                    )}
                  </span>
                </div>
              )}
              {expanded && s && (
                <div className="border-t border-line px-3 pb-2">
                  <CheckList checks={[...(s.caption.checks ?? []), ...(s.hashtags.checks ?? []), ...(s.format.checks ?? [])]} compact />
                </div>
              )}
            </div>
          )
        })}
      </div>
    </div>
  )
}
