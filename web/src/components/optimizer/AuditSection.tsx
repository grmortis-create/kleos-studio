// Full audit of the current video (all five elements, collapsible) and the
// history of recorded / published changes.
import { useState } from 'react'
import { ChevronsDownUp, ChevronsUpDown, ClipboardList, History, Send } from 'lucide-react'
import { ago, cn, truncate } from '@/lib/format'
import { ELEMENTS, VIDEO_ELEMENTS } from '@/lib/meta'
import type { Change } from '@/lib/types'
import { Avatar, Badge, Button, Card, CardBody, CardHeader, EmptyState, Skeleton } from '@/components/ui'
import { ElementLabel, ElementScoreBlock } from '@/components/score'
import { useOptimizer } from './context'

export function AuditSection() {
  const { current, video } = useOptimizer()
  const [allOpen, setAllOpen] = useState(false)
  const [rev, setRev] = useState(0)
  const failing = VIDEO_ELEMENTS.reduce((n, el) => n + (current?.[el]?.checks ?? []).filter((c) => c.status === 'fail').length, 0)
  return (
    <div className="space-y-4">
      <Card>
        <CardHeader
          title="Full audit"
          subtitle={`The live video as scored by the rubric${failing ? ` · ${failing} failing checks` : ''}${video.analyzedAt ? ` · analyzed ${ago(video.analyzedAt)}` : ''}`}
          icon={<ClipboardList className="size-4" />}
          actions={
            <Button
              size="xs"
              variant="ghost"
              icon={allOpen ? <ChevronsDownUp className="size-3.5" /> : <ChevronsUpDown className="size-3.5" />}
              onClick={() => {
                setAllOpen((v) => !v)
                setRev((r) => r + 1)
              }}
            >
              {allOpen ? 'Collapse all' : 'Expand all'}
            </Button>
          }
        />
        <CardBody className="grid gap-2.5 2xl:grid-cols-2">
          {current
            ? VIDEO_ELEMENTS.map((el) =>
                current[el] ? <ElementScoreBlock key={`${el}-${rev}`} score={{ ...current[el], element: el }} defaultOpen={allOpen} hidePassed /> : null,
              )
            : VIDEO_ELEMENTS.map((el) => <Skeleton key={el} className="h-[72px]" />)}
        </CardBody>
      </Card>
      <ChangeHistory />
    </div>
  )
}

function ChangeHistory() {
  const { detail } = useOptimizer()
  const changes = detail.changes ?? []
  return (
    <Card>
      <CardHeader title="Change history" subtitle="Everything recorded or published for this video" icon={<History className="size-4" />} />
      <CardBody>
        {changes.length === 0 ? (
          <EmptyState className="py-8" title="No changes yet" description="Use Mark as applied or Publish in the bar at the bottom once the draft is ready." />
        ) : (
          <ol className="relative space-y-3 before:absolute before:top-2 before:bottom-2 before:left-[13px] before:w-px before:bg-line">
            {changes.map((c) => (
              <ChangeRow key={c.id} c={c} />
            ))}
          </ol>
        )}
      </CardBody>
    </Card>
  )
}

function ChangeRow({ c }: { c: Change }) {
  const [open, setOpen] = useState(false)
  const el = c.field in ELEMENTS ? c.field : 'title'
  const isImg = c.field === 'thumbnail' && /^(https?:|\/media\/|\/api\/)/.test(c.newValue)
  const long = c.field === 'description'
  const show = (v: string) => (long && !open ? truncate(v.replace(/\s+/g, ' '), 160) : v)
  return (
    <li className="relative flex gap-3">
      <span className="relative z-10 mt-0.5">
        <Avatar name={c.user || '?'} size={27} />
      </span>
      <div className="min-w-0 flex-1 rounded-xl border border-line bg-surface-2 px-3 py-2.5">
        <div className="flex flex-wrap items-center gap-2 text-[12px] text-fg-3">
          <ElementLabel element={el} className="text-[12.5px] font-medium text-fg" />
          {c.published ? (
            <Badge tone="good" icon={<Send />}>
              Published
            </Badge>
          ) : (
            <Badge>Recorded</Badge>
          )}
          {c.suggestionId ? <Badge tone="accent">AI suggestion #{c.suggestionId}</Badge> : null}
          <span className="ml-auto">
            {c.user || 'Someone'} · {ago(c.at)}
          </span>
        </div>
        {isImg ? (
          <div className="mt-2 flex items-center gap-3">
            {c.oldValue && <img src={c.oldValue} alt="before" className="aspect-video w-28 rounded-md object-cover opacity-60" referrerPolicy="no-referrer" />}
            <span className="text-fg-3">→</span>
            <img src={c.newValue} alt="after" className="aspect-video w-28 rounded-md object-cover" referrerPolicy="no-referrer" />
          </div>
        ) : (
          <div className={cn('mt-1.5 space-y-1 text-[12.5px] leading-relaxed', long && open && 'whitespace-pre-wrap')}>
            {c.oldValue && <div className="text-fg-3 line-through decoration-[var(--critical)]/40">{show(c.oldValue)}</div>}
            <div className="text-fg">{show(c.newValue) || <em className="text-fg-3">empty</em>}</div>
          </div>
        )}
        {long && (
          <button className="mt-1 text-[11.5px] font-medium text-fg-3 hover:text-fg" onClick={() => setOpen((v) => !v)}>
            {open ? 'Show less' : 'Show full text'}
          </button>
        )}
      </div>
    </li>
  )
}
