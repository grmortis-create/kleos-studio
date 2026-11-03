// Viral-potential score of the CURRENT rendered version (ViewForge internal/shorts):
// YouTube Shorts score with its band, Reels and TikTok, measured vs AI, the
// top fixes with a one-click "Fix it" where the editor can do it, and the
// AI review (a ViewForge job).
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Bot, ChevronDown, Info, Sparkles, Wand2 } from 'lucide-react'
import { api } from '@/lib/api'
import { bandColor, cn } from '@/lib/format'
import { trackJob, useJob } from '@/lib/live'
import type { Check, ShortsReport } from '@/lib/types'
import { endAfter, endsSentence, isFiller, startBefore, type Draft } from '@/lib/clipeditor'
import { Badge, Button, Skeleton, Tooltip } from '@/components/ui'
import { ScorePill, ScoreRing } from '@/components/score'
import { useEditor, type EditorApi } from './store'
import { currentBox, zoomBox, aspectOf } from './keyframes'
import { frameLayout } from './frame'
import type { StyleTab } from './StylePanel'

export const SHORTS_BAND_LABEL: Record<string, string> = { viral: 'Viral potential', strong: 'Strong', average: 'Average', weak: 'Weak', poor: 'Poor' }
const PLATFORM = { youtube: 'YouTube Shorts', reels: 'Instagram Reels', tiktok: 'TikTok' } as const

export function useRating(clipId: string) {
  return useQuery({ queryKey: ['clip-rating', clipId], queryFn: () => api.clipRating(clipId), staleTime: 60_000, retry: 1 })
}

export function platformScore(r: ShortsReport | undefined, p: 'youtube' | 'reels' | 'tiktok') {
  return r?.platforms.find((x) => x.platform === p)?.score ?? 0
}

interface FixAction {
  label: string
  apply: (d: Draft) => Draft
  tab?: StyleTab
}

/** What the editor can do about a failing check (null: only advice). */
export function fixFor(c: Check, ed: EditorApi): FixAction | null {
  const { draft, wi, project, derived, player } = ed
  const words = wi.words
  const inClip = (k: number) => words[k].end > draft.start_sec && words[k].start < draft.end_sec
  switch (c.id) {
    case 'shorts.hook.speech_start': {
      const k = words.findIndex((w, i) => inClip(i) && !isFiller(w.word) && !derived.removed.has(w.i))
      if (k < 0) return null
      const s = Math.max(project.proxy.start_sec, startBefore(words[k], words[k - 1]))
      if (Math.abs(s - draft.start_sec) < 0.05) return null
      return { label: 'Trim to the first word', apply: (d) => (d.end_sec - s >= project.limits.min_duration_sec ? { ...d, start_sec: s } : d) }
    }
    case 'shorts.story.ends_sentence': {
      const after = words.findIndex((w) => w.end >= draft.end_sec - 0.35 && endsSentence(w.word) && w.end <= Math.min(project.proxy.end_sec, draft.end_sec + 7))
      let k = after
      if (k < 0) {
        for (let i = words.length - 1; i >= 0; i--) {
          if (words[i].end < draft.end_sec && endsSentence(words[i].word) && words[i].end - draft.start_sec >= project.limits.min_duration_sec) {
            k = i
            break
          }
        }
      }
      if (k < 0) return null
      const e = Math.min(project.proxy.end_sec, endAfter(words[k], words[k + 1]))
      return { label: 'End on the sentence end', apply: (d) => (e - d.start_sec >= project.limits.min_duration_sec ? { ...d, end_sec: e } : d) }
    }
    case 'shorts.pacing.silence':
      return draft.tighten_silences.enabled
        ? { label: 'Tighten pauses to 0.5 s', apply: (d) => ({ ...d, tighten_silences: { enabled: true, max_pause_sec: 0.5 } }) }
        : { label: 'Tighten silences', apply: (d) => ({ ...d, tighten_silences: { enabled: true, max_pause_sec: d.tighten_silences.max_pause_sec } }) }
    case 'shorts.pacing.speech_rate':
      return {
        label: draft.remove_fillers && draft.tighten_silences.enabled ? 'Speed up to 1.1x' : 'Remove fillers + pauses',
        apply: (d) =>
          d.remove_fillers && d.tighten_silences.enabled
            ? { ...d, speed: Math.max(d.speed, 1.1) }
            : { ...d, remove_fillers: true, tighten_silences: { enabled: true, max_pause_sec: d.tighten_silences.max_pause_sec } },
      }
    case 'shorts.captions.coverage':
      return draft.captions.enabled ? null : { label: 'Turn captions on', apply: (d) => ({ ...d, captions: { ...d.captions, enabled: true } }), tab: 'captions' }
    case 'shorts.visual.fills_screen':
      return { label: 'Switch to a 9:16 crop', apply: (d) => ({ ...d, layout: 'single' }), tab: 'frame' }
    case 'shorts.hook.face_first3':
    case 'shorts.visual.face_coverage': {
      const hasFaces = (project.analysis.faces ?? []).some((f) => f[1].length)
      if (!hasFaces) return null
      return { label: 'Track the speaker', apply: (d) => ({ ...d, layout: 'single', crop_keyframes: null }), tab: 'frame' }
    }
    case 'shorts.visual.face_size': {
      const { width: W, height: H } = project.source
      return {
        label: 'Zoom the crop in 25%',
        apply: (d) => {
          const aspect = aspectOf(project, 'single')
          if (d.layout === 'single' && d.crop_keyframes?.length) {
            return { ...d, crop_keyframes: d.crop_keyframes.map((k) => {
              const b = zoomBox([k.x, k.y, k.w, k.h], 1.25, W, H, aspect)
              return { ...k, x: b[0], y: b[1], w: b[2], h: b[3] }
            }) }
          }
          const t = player.src
          const lay = frameLayout(d, project, t)
          const src = lay.kind === 'crop' && lay.views.length === 1 ? lay.views[0].src : currentBox({ ...d, layout: 'single' }, project, 0, t)
          const b = zoomBox(src, 1.25, W, H, aspect)
          return { ...d, layout: 'single', crop_keyframes: [{ t: Math.round(t * 1000) / 1000, x: b[0], y: b[1], w: b[2], h: b[3], ease: 'ease_in_out' }] }
        },
        tab: 'frame',
      }
    }
    case 'shorts.pacing.cuts': {
      if (draft.layout === 'fit') return null
      const { width: W, height: H } = project.source
      return {
        label: 'Add punch-in zooms',
        apply: (d) => {
          const aspect = aspectOf(project, 'single')
          const step = 4
          const kfs = []
          for (let t = d.start_sec, n = 0; t < d.end_sec - 1 && kfs.length < project.limits.max_keyframes; t += step, n++) {
            const lay = frameLayout(d, project, t)
            const base = lay.kind === 'crop' && lay.views.length === 1 ? lay.views[0].src : currentBox({ ...d, layout: 'single' }, project, 0, t)
            const b = n % 2 ? zoomBox(base, 1.2, W, H, aspect) : base
            kfs.push({ t: Math.round(t * 1000) / 1000, x: b[0], y: b[1], w: b[2], h: b[3], ease: 'hold' as const })
          }
          return { ...d, layout: 'single', crop_keyframes: kfs }
        },
        tab: 'frame',
      }
    }
    case 'shorts.length.band':
    case 'reels.length.band': {
      const max = c.id === 'shorts.length.band' ? 59 : 89
      if (derived.duration <= max + 1) return null
      let k = -1
      for (let i = words.length - 1; i >= 0; i--) {
        const o = derived.tm.toOutput(words[i].end)
        if (inClip(i) && o !== null && o <= max - 0.4 && endsSentence(words[i].word)) {
          k = i
          break
        }
      }
      if (k < 0) return null
      const e = endAfter(words[k], words[k + 1])
      return { label: `Trim to ${max + 1} s at a sentence end`, apply: (d) => ({ ...d, end_sec: e }) }
    }
  }
  return null
}

export function ScorePanel({ onTab }: { onTab: (t: StyleTab) => void }) {
  const ed = useEditor()
  const { clipId, derived, update, project } = ed
  const qc = useQueryClient()
  const q = useRating(clipId)
  const [jobId, setJobId] = useState<string | null>(null)
  const job = useJob(jobId)
  const [all, setAll] = useState(false)
  const [showReview, setShowReview] = useState(false)
  const method = useQuery({ queryKey: ['shorts-methodology'], queryFn: api.shortsMethodology, staleTime: Infinity, enabled: showReview })
  const review = useMutation({
    mutationFn: () => api.clipReview(clipId),
    onSuccess: (j) => {
      setJobId(j.id)
      trackJob(j, {
        success: 'AI review finished',
        onDone: () => {
          qc.invalidateQueries({ queryKey: ['clip-rating', clipId] })
          qc.invalidateQueries({ queryKey: ['clip-jobs'] })
          setShowReview(true)
        },
      })
    },
    onError: (e: Error) => toast.error('Could not start the AI review', { description: e.message }),
  })
  const r = q.data?.report
  const yt = platformScore(r, 'youtube')
  const fixes = useMemo(() => {
    const order = { high: 0, medium: 1, low: 2 }
    return [...(r?.fixes ?? [])].sort((a, b) => (a.status === 'fail' ? 0 : 1) - (b.status === 'fail' ? 0 : 1) || order[a.impact] - order[b.impact])
  }, [r])
  const shown = all ? fixes : fixes.slice(0, 4)
  const reviewing = job && (job.status === 'queued' || job.status === 'running')
  const question = (id: string) => method.data?.aiQuestions.find((x) => x.id === id)?.text

  if (q.isLoading) {
    return (
      <div className="space-y-3 p-4">
        <Skeleton className="h-20" />
        <Skeleton className="h-6 w-2/3" />
        <Skeleton className="h-28" />
      </div>
    )
  }
  if (!r) {
    return (
      <div className="p-4 text-[13px] text-fg-3">
        <div className="mb-1 font-semibold text-fg">Viral potential</div>
        {q.error instanceof Error ? q.error.message : 'No score yet: render the clip first.'}
      </div>
    )
  }
  const version = project.clip.current_version
  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex items-center justify-between gap-2 px-4 pt-3.5">
        <div className="flex items-center gap-1.5 text-[13px] font-semibold text-fg">
          Viral potential
          <Tooltip content="Measured signals of the rendered version blended with an optional AI review. The score refers to the current version, not to unrendered edits.">
            <Info className="size-3.5 text-fg-3" />
          </Tooltip>
        </div>
        <span className="text-[11.5px] text-fg-3">{version ? `v${version}` : ''}</span>
      </div>
      <div className="min-h-0 flex-1 space-y-3 overflow-y-auto px-4 pt-2 pb-4">
        <div className="flex items-center gap-3">
          <ScoreRing value={yt} size={76} stroke={8} label="YT Shorts" />
          <div className="min-w-0 flex-1 space-y-1.5">
            <div className="text-[14px] font-semibold" style={{ color: bandColor(yt) }}>
              {SHORTS_BAND_LABEL[r.platforms.find((p) => p.platform === 'youtube')?.band ?? r.band] ?? r.band}
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              <Tooltip content={PLATFORM.reels}>
                <span className="inline-flex items-center gap-1 text-[11.5px] text-fg-3">
                  IG <ScorePill value={platformScore(r, 'reels')} size="sm" />
                </span>
              </Tooltip>
              <Tooltip content={PLATFORM.tiktok}>
                <span className="inline-flex items-center gap-1 text-[11.5px] text-fg-3">
                  TT <ScorePill value={platformScore(r, 'tiktok')} size="sm" />
                </span>
              </Tooltip>
            </div>
            <div className="text-[11.5px] text-fg-3">
              Measured {(r.measured * 100).toFixed(0)}%{r.ai !== undefined && r.ai !== null ? ` · AI ${(r.ai * 100).toFixed(0)}%` : ' · no AI review'}
            </div>
          </div>
        </div>
        <div className="flex flex-wrap gap-1.5">
          {r.disputed && (
            <Tooltip content="The measured signals and the AI review disagree by a lot: watch it yourself.">
              <span>
                <Badge tone="warning">disputed</Badge>
              </span>
            </Tooltip>
          )}
          {derived.dirty && <Badge tone="accent">edited since last render</Badge>}
          {r.platforms
            .flatMap((p) => p.caps ?? [])
            .filter((c, i, a) => a.indexOf(c) === i)
            .slice(0, 2)
            .map((c) => (
              <Badge key={c} tone="neutral">
                capped: {c}
              </Badge>
            ))}
        </div>

        <div>
          <div className="mb-1.5 flex items-center justify-between">
            <span className="text-[12.5px] font-semibold text-fg">Top fixes</span>
            {fixes.length > 4 && (
              <button type="button" className="text-[11.5px] text-accent hover:underline" onClick={() => setAll(!all)}>
                {all ? 'Fewer' : `All ${fixes.length}`}
              </button>
            )}
          </div>
          {fixes.length === 0 ? (
            <p className="text-[12px] text-fg-3">Every measured check passes.</p>
          ) : (
            <ul className="space-y-1.5">
              {shown.map((f) => {
                const fx = fixFor(f, ed)
                return (
                  <li key={f.id} className="rounded-lg border border-line bg-surface-2 px-2.5 py-2">
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="size-1.5 shrink-0 rounded-full" style={{ background: f.status === 'fail' ? 'var(--critical)' : 'var(--warning)' }} />
                          <span className="text-[12.5px] font-medium text-fg">{f.label}</span>
                          <span className={cn('text-[10.5px] font-semibold uppercase', f.impact === 'high' ? 'text-critical-text' : 'text-fg-3')}>{f.impact}</span>
                        </div>
                        {f.detail && <div className="mt-0.5 text-[11.5px] text-fg-3">{f.detail}</div>}
                        {f.fix && <div className="mt-0.5 text-[11.5px] leading-snug text-fg-2">{f.fix}</div>}
                      </div>
                      {fx && (
                        <Tooltip content={`${fx.label} (in the draft; render to re-score)`}>
                          <Button
                            size="xs"
                            variant="subtle"
                            icon={<Wand2 className="size-3.5" />}
                            onClick={() => {
                              update(fx.apply)
                              if (fx.tab) onTab(fx.tab)
                              toast.success(fx.label, { description: 'Applied to the draft. Preview it, then render to update the score.' })
                            }}
                          >
                            Fix it
                          </Button>
                        </Tooltip>
                      )}
                    </div>
                  </li>
                )
              })}
            </ul>
          )}
        </div>

        <div className="space-y-2 border-t border-line pt-3">
          <div className="flex items-center gap-2">
            <Button
              size="sm"
              variant="secondary"
              icon={<Sparkles className="size-3.5" />}
              loading={review.isPending || !!reviewing}
              onClick={() => review.mutate()}
            >
              {r.review ? 'Run the AI review again' : 'Run AI review'}
            </Button>
            {reviewing && <span className="text-[11.5px] text-fg-3">{job?.message || 'Reviewing…'}</span>}
          </div>
          {r.review && (
            <div>
              <button type="button" className="flex w-full items-center gap-1.5 text-left text-[12px] font-medium text-fg-2 hover:text-fg" onClick={() => setShowReview(!showReview)}>
                <Bot className="size-3.5 text-fg-3" /> AI review
                {r.review.provider && <span className="font-normal text-fg-3">· {r.review.provider}</span>}
                <ChevronDown className={cn('ml-auto size-3.5 transition-transform', showReview && 'rotate-180')} />
              </button>
              {showReview && (
                <div className="mt-1.5 space-y-1.5">
                  {r.review.summary && <p className="text-[12px] leading-snug text-fg-2">{r.review.summary}</p>}
                  <ul className="space-y-1">
                    {r.review.answers.map((a) => (
                      <li key={a.id} className="flex items-start gap-1.5 text-[11.5px]" title={question(a.id)}>
                        <span
                          className={cn(
                            'mt-px inline-flex size-4 shrink-0 items-center justify-center rounded text-[10px] font-bold',
                            a.score >= 2 ? 'bg-[color-mix(in_oklab,var(--good),transparent_80%)] text-good-text' : a.score >= 1 ? 'bg-[color-mix(in_oklab,var(--warning),transparent_80%)] text-fg' : 'bg-[color-mix(in_oklab,var(--critical),transparent_80%)] text-critical-text',
                          )}
                        >
                          {a.score}
                        </span>
                        <span className="text-fg-2">
                          <span className="font-mono text-[10.5px] text-fg-3">{a.id}</span> {a.reason}
                        </span>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </div>
          )}
          <Link to="/methodology#shorts" className="block text-[11.5px] text-accent hover:underline">
            How the score works (rules and sources)
          </Link>
        </div>
      </div>
    </div>
  )
}

/** Compact score chip for the top bar (always visible). */
export function ScoreChip({ onClick }: { onClick?: () => void }) {
  const { clipId, derived } = useEditor()
  const q = useRating(clipId)
  const r = q.data?.report
  const yt = platformScore(r, 'youtube')
  return (
    <Tooltip content={r ? `YouTube Shorts ${yt.toFixed(1)} · Reels ${platformScore(r, 'reels').toFixed(1)} · TikTok ${platformScore(r, 'tiktok').toFixed(1)} (current version)${derived.dirty ? ' · edited since' : ''}` : 'Viral potential of the current version'}>
      <button type="button" onClick={onClick} className="inline-flex h-8 items-center gap-2 rounded-lg border border-line bg-surface-2 px-2 text-[12px] hover:border-line-strong">
        <span className="size-2 rounded-full" style={{ background: bandColor(yt) }} />
        <span className="font-semibold text-fg tabular">{q.isLoading ? '…' : yt ? yt.toFixed(1) : '–'}</span>
        <span className="text-fg-3">YT</span>
        {r && (
          <span className="hidden text-fg-3 tabular 2xl:inline">
            IG {platformScore(r, 'reels').toFixed(1)} · TT {platformScore(r, 'tiktok').toFixed(1)}
          </span>
        )}
        {derived.dirty && <span className="size-1.5 rounded-full bg-[var(--accent)]" title="edited since last render" />}
      </button>
    </Tooltip>
  )
}
