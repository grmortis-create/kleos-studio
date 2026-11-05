// Floating bulk-action bar for selected creators (no layout jump: it floats
// above the page bottom). Move status, add to workspace, re-audit, delete.
import { useState } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import { toast } from 'sonner'
import { ArrowRightLeft, Bookmark, PanelsTopLeft, RefreshCw, Trash2, UserPlus, X } from 'lucide-react'
import { PIPELINE } from '@/lib/meta'
import type { PipelineStatus } from '@/lib/types'
import { Button, IconButton, Menu } from '@/components/ui'
import { PitchBulkDialog } from '@/components/pitch/PitchPagePanel'
import { ConfirmDialog, statusLabel, useBulkCreators, type BulkAction } from './shared'

export function BulkBar({
  ids,
  onClear,
  reaudit = true,
  track = true,
}: {
  ids: number[]
  onClear: () => void
  reaudit?: boolean
  track?: boolean
}) {
  const bulk = useBulkCreators()
  const [confirm, setConfirm] = useState(false)
  const [pages, setPages] = useState(false)
  const n = ids.length

  const run = (action: BulkAction, status?: PipelineStatus, msg?: string) => {
    const count = ids.length
    bulk.mutate(
      { ids, action, status },
      {
        onSuccess: (r) => {
          const jobs = (r?.jobs ?? []).length
          toast.success(msg ?? 'Done', { description: action === 'audit' ? `${jobs || count} audit job(s) started` : undefined })
          if (action === 'delete') setConfirm(false)
          if (action !== 'audit') onClear()
        },
        onError: (e) => toast.error('Bulk action failed', { description: (e as Error).message }),
      },
    )
  }

  return (
    <>
      <AnimatePresence>
        {n > 0 && (
          <motion.div
            initial={{ opacity: 0, y: 24, x: '-50%' }}
            animate={{ opacity: 1, y: 0, x: '-50%' }}
            exit={{ opacity: 0, y: 24, x: '-50%' }}
            transition={{ duration: 0.18, ease: [0.2, 0.8, 0.2, 1] }}
            className="fixed bottom-6 left-1/2 z-50 flex items-center gap-1.5 rounded-2xl border border-line-strong bg-surface-2/95 p-1.5 pl-4 shadow-2xl backdrop-blur"
            role="toolbar"
            aria-label="Bulk actions"
          >
            <span className="mr-2 text-[13px] font-semibold whitespace-nowrap text-fg tabular">{n} selected</span>
            <Menu
              align="start"
              trigger={
                <Button size="sm" variant="secondary" icon={<ArrowRightLeft className="size-3.5" />} disabled={bulk.isPending}>
                  Move to
                </Button>
              }
              items={PIPELINE.map((s) => ({
                label: (
                  <span className="flex items-center gap-2">
                    <span className="size-2 rounded-full" style={{ background: s.color }} />
                    {s.label}
                  </span>
                ),
                onSelect: () => run('status', s.key, `${n} moved to ${statusLabel(s.key)}`),
              }))}
            />
            <Button size="sm" variant="secondary" icon={<UserPlus className="size-3.5" />} disabled={bulk.isPending} onClick={() => run('status', 'client', `${n} added to the workspace as clients`)}>
              Add to workspace
            </Button>
            {track && (
              <Button size="sm" variant="ghost" icon={<Bookmark className="size-3.5" />} disabled={bulk.isPending} onClick={() => run('track', undefined, `${n} now tracked`)}>
                Track
              </Button>
            )}
            <Button size="sm" variant="ghost" icon={<PanelsTopLeft className="size-3.5" />} disabled={bulk.isPending} onClick={() => setPages(true)}>
              Analysis pages
            </Button>
            {reaudit && (
              <Button size="sm" variant="ghost" icon={<RefreshCw className="size-3.5" />} disabled={bulk.isPending} onClick={() => run('audit', undefined, `Re-auditing ${n} creators`)}>
                Re-audit
              </Button>
            )}
            <Button size="sm" variant="ghost" className="text-critical-text hover:text-critical-text" icon={<Trash2 className="size-3.5" />} disabled={bulk.isPending} onClick={() => setConfirm(true)}>
              Delete
            </Button>
            <span className="mx-1 h-5 w-px bg-line" />
            <IconButton size="sm" label="Clear selection" onClick={onClear}>
              <X className="size-4" />
            </IconButton>
          </motion.div>
        )}
      </AnimatePresence>
      <PitchBulkDialog ids={ids} open={pages} onOpenChange={setPages} />
      <ConfirmDialog
        open={confirm}
        onOpenChange={setConfirm}
        title={`Delete ${n} creator${n === 1 ? '' : 's'}?`}
        description="Their videos, scores and AI suggestions are removed from the studio."
        confirmLabel={`Delete ${n}`}
        loading={bulk.isPending}
        onConfirm={() => run('delete', undefined, `${n} deleted`)}
      />
    </>
  )
}
