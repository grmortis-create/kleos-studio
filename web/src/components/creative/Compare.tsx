// Side-by-side compare of 2-4 thumbnails and the YouTube Test & Compare pack.
import { useMemo, useState, type ReactNode } from 'react'
import { ArrowUpRight, Download, FlaskConical, Trophy } from 'lucide-react'
import { cn } from '@/lib/format'
import type { VideoDetail } from '@/lib/types'
import { Badge, Button, CopyButton, Dialog, Segmented, Tooltip } from '@/components/ui'
import { Delta, ScorePill } from '@/components/score'
import { YouTubePreview } from '@/components/domain'
import { downloadFile, downloadSequential, fileExt, LevelIcon, METRICS, type Candidate } from './shared'

type PreviewMode = 'mobile' | 'home' | 'raw'

const shortModel = (m: string) => m.replace(/^gemini-/, '').replace(/^models\//, '')

export function candidateTitle(c: Candidate) {
  if (c.kind === 'current') return 'Current'
  if (c.kind === 'upload') return c.label
  return `${shortModel(c.model || c.provider || 'Generated')} #${(c.imageIndex ?? 0) + 1}`
}

export function CompareDialog({
  open,
  onOpenChange,
  candidates,
  detail,
  baseline,
}: {
  open: boolean
  onOpenChange: (v: boolean) => void
  candidates: Candidate[]
  detail: VideoDetail
  baseline: number
}) {
  const [mode, setMode] = useState<PreviewMode>('mobile')
  const v = detail.video
  const best = useMemo(() => {
    const out: Record<string, string | null> = {}
    const withM = candidates.filter((c) => c.metrics)
    for (const d of METRICS) {
      if (withM.length < 2) {
        out[d.key] = null
        continue
      }
      const vals = withM.map((c) => ({ key: c.key, g: d.goodness(c.metrics!) }))
      const max = Math.max(...vals.map((x) => x.g))
      const winners = vals.filter((x) => Math.abs(x.g - max) < 1e-6)
      out[d.key] = winners.length === 1 ? winners[0].key : null
    }
    const scored = candidates.filter((c) => c.score > 0)
    const top = scored.length ? scored.reduce((a, b) => (b.score > a.score ? b : a)) : null
    out.score = top && scored.filter((c) => c.score === top.score).length === 1 ? top.key : null
    return out
  }, [candidates])
  const winner = candidates.find((c) => c.key === best.score)
  const cols = { gridTemplateColumns: `160px repeat(${candidates.length}, minmax(${mode === 'raw' ? 240 : 360}px, 1fr))` }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="full"
      title="Compare thumbnails"
      description="How each option reads in the feed, and what the analyzer measured"
    >
      <div className="space-y-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <Segmented<PreviewMode>
            value={mode}
            onChange={setMode}
            options={[
              { value: 'mobile', label: 'Phone feed' },
              { value: 'home', label: 'Home grid' },
              { value: 'raw', label: 'Images only' },
            ]}
          />
          {winner && (
            <div className="flex items-center gap-2 rounded-lg border border-line bg-surface-2 px-3 py-1.5 text-[12.5px] text-fg-2">
              <Trophy className="size-4" style={{ color: 'var(--warning)' }} aria-hidden />
              Highest score: <span className="font-semibold text-fg">{candidateTitle(winner)}</span>
              <ScorePill value={winner.score} size="sm" />
              {winner.kind !== 'current' && baseline > 0 && <Delta value={winner.score - baseline} />}
            </div>
          )}
        </div>

        <div className="overflow-x-auto pb-2">
          <div className="grid min-w-max gap-x-4" style={cols}>
            {/* header row */}
            <div />
            {candidates.map((c) => (
              <div key={c.key} className="mb-3 flex items-center justify-between gap-2">
                <span className="flex min-w-0 items-center gap-2">
                  <Badge tone={c.kind === 'current' ? 'neutral' : c.kind === 'upload' ? 'info' : 'accent'}>
                    {c.kind === 'current' ? 'Current' : c.kind === 'upload' ? 'Upload' : 'Generated'}
                  </Badge>
                  <span className="truncate text-[12.5px] font-medium text-fg">{c.kind === 'current' ? 'Live today' : candidateTitle(c)}</span>
                </span>
                <span className="flex shrink-0 items-center gap-1.5">
                  <ScorePill value={c.score} size="sm" />
                  {c.kind !== 'current' && baseline > 0 && <Delta value={c.score - baseline} />}
                </span>
              </div>
            ))}

            {/* preview row */}
            <div className="pt-2 text-[12px] font-medium text-fg-3">{mode === 'raw' ? 'Image' : mode === 'mobile' ? 'Phone feed' : 'Home grid'}</div>
            {candidates.map((c) => (
              <div key={c.key} className="mb-5">
                {mode === 'raw' ? (
                  <img src={c.url} alt="" className="aspect-video w-full rounded-xl border border-line object-cover" />
                ) : (
                  <YouTubePreview
                    mode={mode}
                    title={v.title}
                    thumbnail={c.url}
                    channel={detail.creator?.title ?? ''}
                    avatar={detail.creator?.avatarUrl}
                    views={v.views}
                    publishedAt={v.publishedAt}
                    durationSec={v.durationSec}
                  />
                )}
              </div>
            ))}

            {/* metric rows */}
            <MetricRowLabel label="Thumbnail score" />
            {candidates.map((c) => (
              <MetricCell key={c.key} best={best.score === c.key}>
                <ScorePill value={c.score} showLabel size="sm" />
              </MetricCell>
            ))}
            {METRICS.map((d) => (
              <MetricRow key={d.key} label={d.label} target={d.target}>
                {candidates.map((c) => (
                  <MetricCell key={c.key} best={best[d.key] === c.key}>
                    {c.metrics ? (
                      <span className="inline-flex items-center gap-1.5">
                        <LevelIcon level={d.level(c.metrics)} />
                        <span className="font-semibold tabular text-fg">{d.format(c.metrics)}</span>
                      </span>
                    ) : (
                      <span className="text-fg-3">–</span>
                    )}
                  </MetricCell>
                ))}
              </MetricRow>
            ))}
            <MetricRowLabel label="Source" />
            {candidates.map((c) => (
              <MetricCell key={c.key}>
                <span className="truncate text-fg-2">{c.kind === 'current' ? 'YouTube' : c.kind === 'upload' ? 'Your upload' : [c.provider, c.model].filter(Boolean).join(' · ')}</span>
              </MetricCell>
            ))}
          </div>
        </div>
        <p className="flex items-center gap-1.5 text-[12px] text-fg-3">
          <Trophy className="size-3.5" aria-hidden /> marks the best value of a row. Targets come from the methodology; hover a row name to see it.
        </p>
      </div>
    </Dialog>
  )
}

function MetricRowLabel({ label, target }: { label: string; target?: string }) {
  const body = <div className="flex items-center border-t border-line py-2 text-[12.5px] text-fg-3">{label}</div>
  return target ? (
    <Tooltip content={`Target: ${target}`}>
      <div>{body}</div>
    </Tooltip>
  ) : (
    body
  )
}

function MetricRow({ label, target, children }: { label: string; target: string; children: ReactNode }) {
  return (
    <>
      <MetricRowLabel label={label} target={target} />
      {children}
    </>
  )
}

function MetricCell({ children, best }: { children: ReactNode; best?: boolean }) {
  return (
    <div className={cn('flex min-w-0 items-center justify-between gap-2 border-t border-line px-2 py-2 text-[12.5px]', best && 'rounded-md bg-accent-soft')}>
      {children}
      {best && (
        <span className="inline-flex items-center gap-1 text-[11px] font-semibold text-accent">
          <Trophy className="size-3.5" aria-hidden />
          Best
        </span>
      )}
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* A/B test pack                                                       */
/* ------------------------------------------------------------------ */

const LETTERS = ['A', 'B', 'C']

export function ABPackDialog({
  open,
  onOpenChange,
  candidates,
  detail,
  baseline,
}: {
  open: boolean
  onOpenChange: (v: boolean) => void
  candidates: Candidate[]
  detail: VideoDetail
  baseline: number
}) {
  const [busy, setBusy] = useState(false)
  const v = detail.video
  const files = candidates.slice(0, 3).map((c, i) => ({ c, letter: LETTERS[i], name: `${v.id}-test-${LETTERS[i]}.${fileExt(c.url)}` }))
  const steps = [
    'Download the images above. YouTube wants 1280×720 under 2 MB; generated images already are.',
    'In YouTube Studio open Content → this video → Details.',
    'In the Thumbnail section choose “Test & compare” and upload the images in the order A, B, C.',
    'Save. YouTube shows each thumbnail to a share of viewers and picks the winner by watch time share - usually within a few days to two weeks.',
    'When the test ends, come back here and use “Mark as chosen” on the winner so the history and reports stay correct.',
  ]
  const instructions = `A/B test pack for “${v.title}”\n\n${steps.map((s, i) => `${i + 1}. ${s}`).join('\n')}\n\n${files.map((f) => `${f.letter}: ${f.name} (score ${f.c.score.toFixed(1)})`).join('\n')}`

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title="A/B test pack"
      description="YouTube Test & Compare tests up to 3 thumbnails on real viewers"
      footer={
        <>
          <CopyButton text={instructions} label="Copy instructions" variant="ghost" size="md" />
          <a href={`https://studio.youtube.com/video/${v.id}/edit`} target="_blank" rel="noreferrer">
            <Button variant="secondary" iconRight={<ArrowUpRight className="size-4" />}>
              Open YouTube Studio
            </Button>
          </a>
          <Button
            variant="brand"
            loading={busy}
            icon={<Download className="size-4" />}
            onClick={async () => {
              setBusy(true)
              try {
                await downloadSequential(files.map((f) => ({ url: f.c.url, name: f.name })))
              } finally {
                setBusy(false)
              }
            }}
          >
            Download all ({files.length})
          </Button>
        </>
      }
    >
      <div className="space-y-5">
        <div className="grid gap-3 sm:grid-cols-3">
          {files.map((f) => (
            <div key={f.c.key} className="overflow-hidden rounded-xl border border-line bg-surface-2">
              <div className="relative">
                <img src={f.c.url} alt="" className="aspect-video w-full object-cover" />
                <span className="absolute top-2 left-2 flex size-7 items-center justify-center rounded-lg bg-black/75 text-[13px] font-bold text-white">{f.letter}</span>
              </div>
              <div className="flex items-center justify-between gap-2 p-2.5">
                <span className="flex items-center gap-1.5">
                  <ScorePill value={f.c.score} size="sm" />
                  {f.c.kind !== 'current' && baseline > 0 && <Delta value={f.c.score - baseline} />}
                </span>
                <Button size="xs" variant="ghost" icon={<Download className="size-3.5" />} onClick={() => downloadFile(f.c.url, f.name)}>
                  {f.letter}
                </Button>
              </div>
            </div>
          ))}
        </div>
        {files.length < 2 && <p className="text-[12.5px] text-critical-text">Pick at least 2 images - a test needs something to compare.</p>}
        <div className="rounded-xl border border-line bg-surface-2 p-4">
          <div className="mb-2 flex items-center gap-2 text-[13px] font-semibold text-fg">
            <FlaskConical className="size-4 text-fg-3" />
            How to run the test
          </div>
          <ol className="list-decimal space-y-1.5 pl-5 text-[13px] text-fg-2">
            {steps.map((s) => (
              <li key={s}>{s}</li>
            ))}
          </ol>
          <p className="mt-3 text-[12px] text-fg-3">Test & Compare needs a channel with advanced features enabled, on desktop YouTube Studio.</p>
        </div>
      </div>
    </Dialog>
  )
}
