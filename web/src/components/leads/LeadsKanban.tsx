// Pipeline Kanban: one droppable column per PIPELINE status, draggable lead
// cards with a drag overlay, optimistic moves with undo, and a status menu on
// every card as the keyboard-accessible alternative to dragging.
import { memo, useCallback, useMemo, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import {
  DndContext,
  DragOverlay,
  MouseSensor,
  TouchSensor,
  pointerWithin,
  rectIntersection,
  useDraggable,
  useDroppable,
  useSensor,
  useSensors,
  type Announcements,
  type CollisionDetection,
  type DragEndEvent,
  type DragStartEvent,
} from '@dnd-kit/core'
import { toast } from 'sonner'
import { BadgeCheck, Check, Clock, Ellipsis, Mail, PanelRight, Send } from 'lucide-react'
import { ago, cn, compact } from '@/lib/format'
import { PIPELINE, STATUS, type StatusMeta } from '@/lib/meta'
import type { Creator, PipelineStatus } from '@/lib/types'
import { Avatar, Button, IconButton, Menu, Tooltip } from '@/components/ui'
import { ScorePill } from '@/components/score'
import { OpportunityBar, WeakChip, hasEmail, overallOf, statusLabel, usePatchCreator } from './shared'

type OpenFn = (c: Creator, tab?: 'overview' | 'outreach') => void

const collision: CollisionDetection = (args) => {
  const hits = pointerWithin(args)
  return hits.length ? hits : rectIntersection(args)
}

function normStatus(s: string): PipelineStatus {
  return (STATUS[s as PipelineStatus] ? s : 'lead') as PipelineStatus
}

export function LeadsKanban({ creators, onOpen }: { creators: Creator[]; onOpen: OpenFn }) {
  // mutateAsync: every move gets its own promise (per-call mutate callbacks only fire for the latest call).
  const { mutateAsync } = usePatchCreator()
  const [activeId, setActiveId] = useState<number | null>(null)
  const justDragged = useRef(0)

  const byId = useMemo(() => new Map(creators.map((c) => [c.id, c])), [creators])
  const columns = useMemo(() => {
    const m = new Map<PipelineStatus, Creator[]>(PIPELINE.map((s) => [s.key, []]))
    for (const c of creators) m.get(normStatus(c.status))?.push(c)
    for (const list of m.values()) list.sort((a, b) => (b.opportunity || 0) - (a.opportunity || 0))
    return m
  }, [creators])

  const sensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 180, tolerance: 8 } }),
  )

  const move = useCallback(
    (c: Creator, to: PipelineStatus) => {
      const from = normStatus(c.status)
      if (from === to) return
      mutateAsync({ id: c.id, patch: { status: to } })
        .then(() =>
          toast.success(`${c.title} → ${statusLabel(to)}`, {
            description: to === 'client' ? 'Added to your workspace (tracked and audited daily).' : undefined,
            action: {
              label: 'Undo',
              onClick: () =>
                mutateAsync({ id: c.id, patch: { status: from } }).catch((e: Error) => toast.error('Could not undo', { description: e.message })),
            },
          }),
        )
        .catch((e: Error) => toast.error(`Could not move ${c.title}`, { description: e.message }))
    },
    [mutateAsync],
  )

  // Stable callback so memoized cards don't re-render when the page re-renders.
  const onOpenRef = useRef(onOpen)
  onOpenRef.current = onOpen
  const open = useCallback<OpenFn>((c, tab) => {
    if (Date.now() - justDragged.current < 250) return
    onOpenRef.current(c, tab)
  }, [])

  const onDragStart = (e: DragStartEvent) => setActiveId(Number(e.active.id))
  const onDragEnd = (e: DragEndEvent) => {
    setActiveId(null)
    justDragged.current = Date.now()
    const c = byId.get(Number(e.active.id))
    const to = e.over?.id as PipelineStatus | undefined
    if (c && to && STATUS[to]) move(c, to)
  }

  const name = (id: string | number) => byId.get(Number(id))?.title ?? 'Lead'
  const col = (id: string | number) => STATUS[id as PipelineStatus]?.label ?? String(id)
  const announcements: Announcements = {
    onDragStart: ({ active }) => `Picked up ${name(active.id)}.`,
    onDragOver: ({ active, over }) => (over ? `${name(active.id)} is over ${col(over.id)}.` : `${name(active.id)} is not over a column.`),
    onDragEnd: ({ active, over }) => (over ? `${name(active.id)} moved to ${col(over.id)}.` : `${name(active.id)} was dropped.`),
    onDragCancel: ({ active }) => `Moving ${name(active.id)} was cancelled.`,
  }

  const active = activeId !== null ? byId.get(activeId) : undefined

  return (
    <DndContext
      sensors={sensors}
      collisionDetection={collision}
      onDragStart={onDragStart}
      onDragEnd={onDragEnd}
      onDragCancel={() => setActiveId(null)}
      accessibility={{
        announcements,
        screenReaderInstructions: { draggable: 'To move a lead with the keyboard, open its actions menu and choose a status.' },
      }}
    >
      <div className="-mx-1 flex h-[max(500px,calc(100vh-390px))] gap-3 overflow-x-auto px-1 pb-2">
        {PIPELINE.map((s) => (
          <Column key={s.key} meta={s} items={columns.get(s.key) ?? []} onOpen={open} onMove={move} dragging={activeId !== null} activeId={activeId} />
        ))}
      </div>
      {createPortal(
        <DragOverlay dropAnimation={{ duration: 200, easing: 'cubic-bezier(0.2, 0.8, 0.2, 1)' }} zIndex={70}>
          {active ? <LeadCard c={active} overlay /> : null}
        </DragOverlay>,
        document.body,
      )}
    </DndContext>
  )
}

const PAGE = 30

function Column({
  meta,
  items,
  onOpen,
  onMove,
  dragging,
  activeId,
}: {
  meta: StatusMeta
  items: Creator[]
  onOpen: OpenFn
  onMove: (c: Creator, to: PipelineStatus) => void
  dragging: boolean
  activeId: number | null
}) {
  const { setNodeRef, isOver } = useDroppable({ id: meta.key })
  const [limit, setLimit] = useState(PAGE)
  const fromHere = activeId !== null && items.some((c) => c.id === activeId)
  return (
    <section
      ref={setNodeRef}
      aria-label={`${meta.label}: ${items.length} creators`}
      className={cn(
        'relative flex w-[276px] shrink-0 flex-col overflow-hidden rounded-2xl border transition-[background,border-color,box-shadow] duration-150',
        isOver && !fromHere
          ? 'border-[color-mix(in_oklab,var(--accent),transparent_40%)] bg-[color-mix(in_oklab,var(--surface-2),var(--accent)_7%)] shadow-[0_0_0_3px_var(--accent-soft)]'
          : 'border-line bg-[color-mix(in_oklab,var(--surface),var(--bg)_45%)]',
      )}
    >
      <span className="absolute inset-x-0 top-0 h-[2px]" style={{ background: meta.color }} aria-hidden />
      <header className="px-3.5 pt-3.5 pb-2.5">
        <div className="flex items-center gap-2">
          <span className="size-2 rounded-full" style={{ background: meta.color }} />
          <h3 className="text-[13.5px] font-semibold text-fg">{meta.label}</h3>
          <span className="rounded-md bg-surface-3 px-1.5 text-[11.5px] font-medium tabular text-fg-2">{items.length}</span>
        </div>
        <p className="mt-0.5 truncate text-[11.5px] text-fg-3">{meta.description}</p>
      </header>
      <div className="min-h-0 flex-1 space-y-2 overflow-y-auto px-2 pb-2">
        {items.slice(0, limit).map((c) => (
          <DraggableCard key={c.id} c={c} onOpen={onOpen} onMove={onMove} />
        ))}
        {items.length === 0 && (
          <div
            className={cn(
              'flex h-24 items-center justify-center rounded-xl border border-dashed text-[12px] transition-colors',
              dragging ? 'border-[color-mix(in_oklab,var(--accent),transparent_50%)] text-fg-2' : 'border-line-strong text-fg-3',
            )}
          >
            {dragging ? 'Drop here' : 'No creators'}
          </div>
        )}
        {items.length > limit && (
          <Button size="xs" variant="ghost" className="w-full" onClick={() => setLimit((l) => l + PAGE)}>
            Show {Math.min(PAGE, items.length - limit)} more
          </Button>
        )}
      </div>
    </section>
  )
}

const DraggableCard = memo(function DraggableCard({
  c,
  onOpen,
  onMove,
}: {
  c: Creator
  onOpen: OpenFn
  onMove: (c: Creator, to: PipelineStatus) => void
}) {
  const { setNodeRef, listeners, isDragging } = useDraggable({ id: c.id })
  return (
    <div ref={setNodeRef} {...listeners} onClick={() => onOpen(c)} className={cn('touch-manipulation', isDragging && 'opacity-35')}>
      <LeadCard c={c} onOpen={onOpen} onMove={onMove} />
    </div>
  )
})

/** Presentational lead card (also used inside the drag overlay). */
export function LeadCard({
  c,
  onOpen,
  onMove,
  overlay,
}: {
  c: Creator
  onOpen?: OpenFn
  onMove?: (c: Creator, to: PipelineStatus) => void
  overlay?: boolean
}) {
  const status = normStatus(c.status)
  const email = hasEmail(c)
  return (
    <article
      className={cn(
        'group relative cursor-grab rounded-xl border bg-surface p-3 select-none',
        overlay
          ? 'scale-[1.03] rotate-[1.5deg] cursor-grabbing border-line-strong shadow-2xl ring-1 ring-[var(--accent-soft)]'
          : 'border-line shadow-[var(--shadow)] transition-[border-color,transform,box-shadow] duration-150 hover:-translate-y-px hover:border-line-strong',
      )}
    >
      <div className="flex items-start gap-2.5">
        <Avatar src={c.avatarUrl} name={c.title || '?'} size={34} />
        <div className="min-w-0 flex-1">
          <button
            type="button"
            className="block w-full truncate text-left text-[13.5px] leading-5 font-semibold text-fg outline-none hover:underline focus-visible:underline"
            onClick={(e) => {
              e.stopPropagation()
              onOpen?.(c)
            }}
            tabIndex={overlay ? -1 : 0}
          >
            {c.title || c.handle || c.channelId}
          </button>
          <div className="flex items-center gap-1 truncate text-[12px] text-fg-3">
            <span className="tabular">{compact(c.subscribers)} subs</span>
            <span aria-hidden>·</span>
            <Clock className="size-3 shrink-0" aria-hidden />
            <span className="truncate" title="Last activity">
              {ago(c.updatedAt)}
            </span>
          </div>
        </div>
        {!overlay && onMove && (
          <span onClick={(e) => e.stopPropagation()} onMouseDown={(e) => e.stopPropagation()} onTouchStart={(e) => e.stopPropagation()} className="-mt-1 -mr-1.5">
            <Menu
              trigger={
                <IconButton size="sm" label={`Actions for ${c.title}`} className="opacity-60 group-hover:opacity-100 focus-visible:opacity-100 data-[state=open]:opacity-100">
                  <Ellipsis className="size-4" />
                </IconButton>
              }
              items={[
                ...PIPELINE.map((s) => ({
                  label: (
                    <span className="flex w-full items-center gap-2">
                      <span className="size-2 rounded-full" style={{ background: s.color }} />
                      <span className="flex-1">Move to {s.label}</span>
                      {s.key === status && <Check className="size-3.5 text-accent" />}
                    </span>
                  ),
                  disabled: s.key === status,
                  onSelect: () => onMove(c, s.key),
                })),
                { separator: true, label: '' },
                { label: 'Open lead panel', icon: <PanelRight />, onSelect: () => onOpen?.(c) },
                { label: 'Write outreach e-mail', icon: <Send />, onSelect: () => onOpen?.(c, 'outreach') },
              ]}
            />
          </span>
        )}
      </div>
      <div className="mt-2.5 flex items-center gap-1.5">
        <ScorePill value={overallOf(c)} size="sm" />
        <WeakChip creator={c} />
        <span className="flex-1" />
        {email && (
          <Tooltip content="Public e-mail available">
            <Mail className="size-3.5 text-good-text" aria-label="E-mail available" />
          </Tooltip>
        )}
        {c.tracked && (
          <Tooltip content="In your workspace">
            <BadgeCheck className="size-3.5 text-accent" aria-label="In workspace" />
          </Tooltip>
        )}
      </div>
      <div className="mt-2.5 flex items-center gap-2">
        <span className="text-[11px] text-fg-3">Opportunity</span>
        <OpportunityBar value={c.opportunity} height={4} className="flex-1" />
      </div>
    </article>
  )
}
