// Sticky bar at the bottom of the page while the draft differs from the
// video: changed fields with their score gain, copy-all, mark as applied
// and publish to YouTube.
import { useMemo, useState } from 'react'
import { agreementAllows } from '@/components/creator/AgreementDialog'
import type { AgreementField } from '@/lib/types'
import { useQueryClient } from '@tanstack/react-query'
import { Check, CheckCircle2, ClipboardCheck, Copy, RefreshCw, Send, Undo2 } from 'lucide-react'
import { toast } from 'sonner'
import { api, type PublishInput } from '@/lib/api'
import { cn } from '@/lib/format'
import { useCopy } from '@/lib/hooks'
import { trackJob } from '@/lib/live'
import { ELEMENTS } from '@/lib/meta'
import type { VideoElement } from '@/lib/types'
import { Button, Checkbox, IconButton, Tooltip } from '@/components/ui'
import { Delta, ScorePill } from '@/components/score'
import { useOptimizer } from './context'
import { ConfirmDialog } from './Confirm'
import { ScoreTransition } from './ScoreBits'
import { DESCRIPTION_LIMIT, TAGS_LIMIT, TITLE_LIMIT, charLen, copyAllBlock, elScore, tagsLength, type ChangeField } from './utils'

const FIELD_EL: Record<ChangeField, VideoElement> = { title: 'title', description: 'description', tags: 'tags', thumbnail: 'thumbnail' }

export function ApplyBar() {
  const o = useOptimizer()
  const { changed, draft, current, live, video, sources, candidate, canPublish, accountsLoading, dirty } = o
  const qc = useQueryClient()
  const [copied, copy] = useCopy()
  const [publishOpen, setPublishOpen] = useState(false)
  const [withThumb, setWithThumb] = useState(true)
  const [busy, setBusy] = useState<'mark' | 'publish' | null>(null)
  const [done, setDone] = useState<{ sig: string; kind: 'applied' | 'published' } | null>(null)

  const sig = useMemo(() => JSON.stringify([draft, candidate?.src ?? null]), [draft, candidate])
  const settled = done?.sig === sig ? done : null
  const textFields = changed.filter((f): f is 'title' | 'description' | 'tags' => f !== 'thumbnail')

  const problems = [
    charLen(draft.title) > TITLE_LIMIT && `the title is over ${TITLE_LIMIT} characters`,
    !draft.title.trim() && 'the title is empty',
    charLen(draft.description) > DESCRIPTION_LIMIT && `the description is over ${DESCRIPTION_LIMIT} characters`,
    tagsLength(draft.tags) > TAGS_LIMIT && `the tags are over ${TAGS_LIMIT} characters`,
  ].filter(Boolean) as string[]

  const suggestionId = () => {
    const ids = new Set(textFields.map((f) => sources[f]).filter((x): x is number => typeof x === 'number'))
    return ids.size === 1 ? [...ids][0] : undefined
  }

  const refresh = async () => {
    try {
      const job = await api.refreshVideo(video.id)
      trackJob(job, { success: 'Video refreshed from YouTube', onDone: () => qc.invalidateQueries({ queryKey: ['video', video.id] }) })
    } catch (e) {
      toast.error('Could not refresh', { description: (e as Error).message })
    }
  }

  const markApplied = async () => {
    setBusy('mark')
    try {
      const sid = suggestionId()
      const calls: Promise<unknown>[] = []
      if (dirty.title) calls.push(api.recordChange(video.id, 'title', draft.title, sources.title ?? sid))
      if (dirty.description) calls.push(api.recordChange(video.id, 'description', draft.description, sources.description ?? sid))
      if (dirty.tags) calls.push(api.recordChange(video.id, 'tags', draft.tags.join(', '), sources.tags ?? sid))
      // an uploaded candidate is stored first (1280×720 JPEG), then recorded like any thumbnail
      const c = candidate
        ? await o.storeCandidate().catch((e: unknown) => {
            calls.push(Promise.reject(e))
            return null
          })
        : null
      if (c) {
        if (c.source === 'generated' && c.suggestionId !== undefined)
          calls.push(api.applySuggestion(c.suggestionId, { fields: ['thumbnail'], imageIndex: c.imageIndex ?? 0, publish: false }))
        else if (c.file) calls.push(api.publish(video.id, { image: c.file, publish: false }))
      }
      const res = await Promise.allSettled(calls)
      const failed = res.filter((r) => r.status === 'rejected') as PromiseRejectedResult[]
      qc.invalidateQueries({ queryKey: ['video', video.id] })
      qc.invalidateQueries({ queryKey: ['suggestions'] })
      if (failed.length === res.length) throw failed[0].reason
      setDone({ sig: JSON.stringify([draft, c?.src ?? null]), kind: 'applied' })
      toast.success(`Recorded ${res.length - failed.length} change${res.length - failed.length === 1 ? '' : 's'}`, {
        description: failed.length ? `${failed.length} could not be saved: ${(failed[0].reason as Error)?.message}` : 'Paste them in YouTube Studio, then refresh to re-score.',
        action: { label: 'Refresh', onClick: refresh },
      })
    } catch (e) {
      toast.error('Could not record the changes', { description: (e as Error).message })
    } finally {
      setBusy(null)
    }
  }

  const publish = async () => {
    setBusy('publish')
    try {
      const c = candidate && withThumb ? await o.storeCandidate() : null
      const generated = c?.source === 'generated' && c.suggestionId !== undefined
      const image = c && !generated ? c.file : undefined
      let thumbDone = false
      if (textFields.length || image) {
        // text fields and an uploaded thumbnail go to YouTube in one call
        const body: PublishInput = { publish: true, suggestionId: suggestionId() }
        if (dirty.title) body.title = draft.title
        if (dirty.description) body.description = draft.description
        if (dirty.tags) body.tags = draft.tags
        if (image) body.image = image
        await api.publish(video.id, body)
        thumbDone = !!image
      }
      if (c && generated && c.suggestionId !== undefined) {
        await api.applySuggestion(c.suggestionId, { fields: ['thumbnail'], imageIndex: c.imageIndex ?? 0, publish: true })
        thumbDone = true
      }
      setPublishOpen(false)
      if (thumbDone) o.setCandidate(null)
      setDone({ sig: JSON.stringify([draft, thumbDone ? null : (c?.src ?? candidate?.src ?? null)]), kind: 'published' })
      qc.invalidateQueries({ queryKey: ['video', video.id] })
      qc.invalidateQueries({ queryKey: ['suggestions'] })
      toast.success('Published to YouTube', { description: 'The studio re-reads the video in a few seconds and re-scores it.' })
    } catch (e) {
      toast.error('Publishing failed', { description: (e as Error).message })
    } finally {
      setBusy(null)
    }
  }

  const discard = () => {
    const prev = { draft: { ...draft }, candidate, sources: { ...sources } }
    o.resetAll()
    toast('Draft discarded', {
      action: {
        label: 'Undo',
        onClick: () => {
          o.setField('title', prev.draft.title, prev.sources.title)
          o.setField('description', prev.draft.description, prev.sources.description)
          o.setField('tags', prev.draft.tags, prev.sources.tags)
          o.setCandidate(prev.candidate)
        },
      },
    })
  }

  const agreement = o.detail.creator?.agreement
  const blocked = changed.filter((f) => !agreementAllows(agreement, f as AgreementField))
  const publishDisabledReason = accountsLoading
    ? 'Checking connected channels…'
    : !canPublish
      ? 'This channel is not connected for publishing. The channel owner signs in with Google in Settings → Publishing.'
      : blocked.length
        ? `The agreement with ${o.detail.creator?.title ?? 'this creator'} does not include: ${blocked.join(', ')}. Undo these changes, or change the agreement on the creator page.`
        : problems.length
        ? `Fix first: ${problems.join(', ')}.`
        : undefined

  const overallFrom = current?.overall ?? 0
  const overallTo = live?.overall ?? 0

  return (
    <>
      {changed.length > 0 && (
        // spans the editor column only, so the AI panel stays fully usable
        <div className="pointer-events-none sticky bottom-4 z-30 mt-5 animate-fade-in xl:grid xl:grid-cols-[minmax(0,62fr)_minmax(0,38fr)] xl:gap-5">
          <div className="pointer-events-auto flex flex-wrap items-center gap-x-4 gap-y-2.5 rounded-2xl border border-line-strong bg-[color-mix(in_oklab,var(--surface),transparent_8%)] px-4 py-3 shadow-[0_18px_48px_-16px_rgba(0,0,0,0.55)] backdrop-blur-xl">
            <div className="flex min-w-0 items-center gap-3">
              {settled ? (
                <span className="flex items-center gap-2 text-[13px] font-medium text-good-text">
                  <CheckCircle2 className="size-4" />
                  {settled.kind === 'published' ? 'Published · waiting for YouTube' : 'Marked as applied'}
                </span>
              ) : (
                <span className="text-[13px] font-semibold text-fg">
                  {changed.length} change{changed.length === 1 ? '' : 's'}
                </span>
              )}
              <span className="hidden h-5 w-px bg-line-strong sm:block" />
              <span className="flex items-center gap-1.5 text-[12px] text-fg-3">
                Overall <ScoreTransition from={overallFrom} to={overallTo} size="sm" />
              </span>
            </div>

            <div className="flex flex-1 flex-wrap items-center gap-1.5">
              {changed.map((f) => {
                const el = FIELD_EL[f]
                const m = ELEMENTS[el]
                const Icon = m.icon
                const d = elScore(live, el) - elScore(current, el)
                const dl = f === 'description' ? elScore(live, 'links') - elScore(current, 'links') : 0
                return (
                  <button
                    key={f}
                    onClick={() => o.setTab(el)}
                    className="inline-flex h-7 shrink-0 items-center gap-1.5 rounded-lg border border-line bg-surface-2 px-2 text-[12px] whitespace-nowrap text-fg-2 transition-colors hover:border-line-strong hover:text-fg"
                  >
                    <Icon className="size-3.5" style={{ color: m.color }} />
                    {m.label}
                    <Delta value={d} className="text-[11px]" />
                    {Math.abs(dl) >= 0.05 && (
                      <span className="inline-flex items-center gap-0.5 text-[11px] text-fg-3">
                        links <Delta value={dl} className="text-[11px]" />
                      </span>
                    )}
                  </button>
                )
              })}
            </div>

            <div className="ml-auto flex flex-wrap items-center gap-1.5">
              {settled && (
                <Button size="sm" variant="ghost" icon={<RefreshCw className="size-3.5" />} onClick={refresh}>
                  Refresh
                </Button>
              )}
              <Tooltip content="Discard the whole draft (undo available)">
                <IconButton label="Discard draft" size="sm" onClick={discard}>
                  <Undo2 className="size-4" />
                </IconButton>
              </Tooltip>
              <Tooltip content="Title, description and tags as one block for YouTube Studio">
                <Button
                  size="sm"
                  variant="secondary"
                  icon={copied ? <Check className="size-3.5 text-good-text" /> : <Copy className="size-3.5" />}
                  onClick={() => {
                    copy(copyAllBlock(draft, changed))
                    toast.success('Draft copied', { description: 'Paste each part in YouTube Studio → Details.' })
                  }}
                >
                  {copied ? 'Copied' : 'Copy all'}
                </Button>
              </Tooltip>
              <Button size="sm" variant="outline" loading={busy === 'mark'} disabled={!!settled || !!busy} icon={<ClipboardCheck className="size-3.5" />} onClick={markApplied}>
                Mark as applied
              </Button>
              <Tooltip content={publishDisabledReason}>
                <span>
                  <Button
                    size="sm"
                    variant="brand"
                    disabled={!!publishDisabledReason || !!busy || settled?.kind === 'published'}
                    loading={busy === 'publish'}
                    icon={<Send className="size-3.5" />}
                    onClick={() => setPublishOpen(true)}
                  >
                    Publish to YouTube
                  </Button>
                </span>
              </Tooltip>
            </div>
          </div>
        </div>
      )}

      <ConfirmDialog
        open={publishOpen}
        onOpenChange={setPublishOpen}
        title="Publish to YouTube?"
        description="These changes go live on the video right away. The previous values are kept in the change history."
        confirmLabel="Publish now"
        icon={<Send className="size-4" />}
        loading={busy === 'publish'}
        onConfirm={publish}
      >
        <ul className="space-y-2">
          {textFields.map((f) => (
            <li key={f} className="rounded-xl border border-line bg-surface-2 px-3 py-2">
              <div className="flex items-center justify-between text-[12px] text-fg-3">
                <span className="font-medium text-fg-2">{ELEMENTS[FIELD_EL[f]].label}</span>
                <Delta value={elScore(live, FIELD_EL[f]) - elScore(current, FIELD_EL[f])} />
              </div>
              <div className={cn('mt-1 text-[12.5px] text-fg', f === 'description' && 'line-clamp-3 whitespace-pre-wrap')}>
                {f === 'tags' ? draft.tags.join(', ') : draft[f]}
              </div>
            </li>
          ))}
          {candidate && (
            <li className="flex items-center gap-3 rounded-xl border border-line bg-surface-2 px-3 py-2">
              <img src={candidate.src} alt="" className="aspect-video w-20 shrink-0 rounded-md object-cover" referrerPolicy="no-referrer" />
              <div className="min-w-0 flex-1 space-y-1">
                <Checkbox checked={withThumb} onChange={setWithThumb} label={`Also set the thumbnail “${candidate.label}”`} />
                <div className="flex items-center gap-2 pl-[26px] text-[12px] text-fg-3">
                  <ScorePill value={candidate.score} size="sm" />
                  <Delta value={elScore(live, 'thumbnail') - elScore(current, 'thumbnail')} />
                  {candidate.source === 'upload' && !candidate.file && <span>stored as 1280×720 JPEG first</span>}
                </div>
              </div>
            </li>
          )}
        </ul>
      </ConfirmDialog>
    </>
  )
}
