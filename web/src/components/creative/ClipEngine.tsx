// The clip engine inside ViewForge: one-click install, status, start/stop, log.
import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Cpu, Download, FileText, Play, Scissors, Square, Trash2, Wrench } from 'lucide-react'
import { api } from '@/lib/api'
import { bytes, cn } from '@/lib/format'
import { trackJob } from '@/lib/live'
import type { ClipEngineStatus } from '@/lib/types'
import { Badge, Button, Card, Checkbox, CodeBlock, Dialog, Progress, Skeleton } from '@/components/ui'
import { useIsAdmin } from '@/components/settings/shared'

const busyPhases = new Set(['installing', 'updating', 'starting'])

export function useClipEngine() {
  return useQuery({
    queryKey: ['clipengine'],
    queryFn: api.clipEngine,
    retry: false,
    refetchInterval: (q) => (busyPhases.has(q.state.data?.phase ?? '') ? 1500 : 15_000),
  })
}

function phaseBadge(s: ClipEngineStatus) {
  if (!s.installed && s.phase !== 'installing') return <Badge tone="neutral">Not installed</Badge>
  switch (s.phase) {
    case 'running':
      return <Badge tone="good">Running</Badge>
    case 'installing':
      return <Badge tone="accent">Installing</Badge>
    case 'updating':
      return <Badge tone="accent">Updating</Badge>
    case 'starting':
      return <Badge tone="accent">Starting</Badge>
    case 'error':
      return <Badge tone="critical">Error</Badge>
    default:
      return <Badge tone="warning">Stopped</Badge>
  }
}

function InstallDialog({ open, onOpenChange, status }: { open: boolean; onOpenChange: (v: boolean) => void; status: ClipEngineStatus }) {
  const qc = useQueryClient()
  const [gpu, setGpu] = useState(Boolean(status.gpu))
  const m = useMutation({
    mutationFn: () => api.installClipEngine({ gpu }),
    onSuccess: (job) => {
      trackJob(job, {
        success: 'The clip engine is installed and running',
        onDone: () => {
          qc.invalidateQueries({ queryKey: ['clipengine'] })
          qc.invalidateQueries({ queryKey: ['clips-status'] })
        },
      })
      qc.invalidateQueries({ queryKey: ['clipengine'] })
      onOpenChange(false)
    },
    onError: (e: Error) => toast.error('Could not start the install', { description: e.message }),
  })
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={status.installed ? 'Repair the clip engine' : 'Install the clip engine'}
      description="One time. ViewForge downloads what the engine needs into its data folder. Later ViewForge updates also update the engine."
      footer={
        <>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="brand" loading={m.isPending} icon={<Download className="size-4" />} onClick={() => m.mutate()}>
            {status.installed ? 'Repair' : 'Install'}
          </Button>
        </>
      }
    >
      <div className="space-y-4 text-[13px] text-fg-2">
        <ul className="space-y-1.5">
          <li>• Python {`3.12`} and its packages (speech recognition, face framing, video tools), about 1 GB</li>
          <li>• ffmpeg and a JavaScript runtime for YouTube downloads, about 200 MB</li>
          <li>• The speech model: {gpu ? 'large-v3-turbo, about 1.6 GB' : 'small, about 500 MB'}</li>
        </ul>
        <p className="text-fg-3">The install takes about 5–15 minutes, depending on your internet. You can keep working in the studio.</p>
        {status.gpu ? (
          <div className="rounded-xl border border-line bg-surface-2 p-3">
            <Checkbox checked={gpu} onChange={setGpu} label={`Use the NVIDIA GPU (${status.gpu}) for fast speech recognition (+1 GB)`} />
            <p className="mt-1.5 pl-6 text-[12px] text-fg-3">Without the GPU the engine uses the processor. It works, but transcription is slower.</p>
          </div>
        ) : (
          <p className="text-[12px] text-fg-3">No NVIDIA GPU was found, so the engine uses the processor (slower transcription).</p>
        )}
      </div>
    </Dialog>
  )
}

function LogDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  const q = useQuery({ queryKey: ['clipengine-log'], queryFn: api.clipEngineLog, enabled: open, refetchInterval: open ? 3000 : false })
  return (
    <Dialog open={open} onOpenChange={onOpenChange} size="xl" title="Clip engine log" description="The last lines of the engine and of the install.">
      <div className="space-y-4">
        <div>
          <div className="mb-1.5 text-[12px] font-medium text-fg-3">Engine</div>
          <CodeBlock className="max-h-72 overflow-auto text-[11px]" code={q.data?.engine || '(empty)'} />
        </div>
        <div>
          <div className="mb-1.5 text-[12px] font-medium text-fg-3">Install</div>
          <CodeBlock className="max-h-56 overflow-auto text-[11px]" code={q.data?.install || '(empty)'} />
        </div>
      </div>
    </Dialog>
  )
}

/** Full panel (Settings → Services) or a compact call to action (Shorts page). */
export function ClipEnginePanel({ compact = false }: { compact?: boolean }) {
  const q = useClipEngine()
  const qc = useQueryClient()
  const admin = useIsAdmin()
  const [installOpen, setInstallOpen] = useState(false)
  const [logOpen, setLogOpen] = useState(false)
  const [confirmRemove, setConfirmRemove] = useState(false)
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ['clipengine'] })
    qc.invalidateQueries({ queryKey: ['clips-status'] })
  }
  const start = useMutation({ mutationFn: api.startClipEngine, onSuccess: refresh, onError: (e: Error) => toast.error('Could not start', { description: e.message }) })
  const stop = useMutation({ mutationFn: api.stopClipEngine, onSuccess: refresh })
  const remove = useMutation({
    mutationFn: () => api.removeClipEngine(true),
    onSuccess: () => {
      refresh()
      setConfirmRemove(false)
      toast.success('The clip engine was removed. Your clips stay in the data folder.')
    },
    onError: (e: Error) => toast.error('Could not remove', { description: e.message }),
  })

  if (q.isLoading) return <Skeleton className={compact ? 'h-40' : 'h-48'} />
  const s = q.data
  if (!s) return null
  const busy = busyPhases.has(s.phase)

  if (!s.supported) {
    return (
      <Card className="p-5 text-[13px] text-fg-2">The built-in clip engine does not run on this computer (Windows, macOS or Linux on x64 / ARM64 only).</Card>
    )
  }

  return (
    <Card className={cn('relative overflow-hidden p-5', compact && 'border-accent/40')}>
      {compact && <div className="pointer-events-none absolute -top-24 -right-24 size-64 rounded-full opacity-20 blur-3xl brand-bg" />}
      <div className="relative flex items-start gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-accent-soft text-accent [&>svg]:size-5">
          <Scissors />
        </span>
        <div className="min-w-0 flex-1 space-y-3">
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="text-[15px] font-semibold text-fg">Built-in clip engine</h3>
            {phaseBadge(s)}
            {s.version && <span className="text-[12px] text-fg-3 tabular">v{s.version}</span>}
          </div>
          <p className="text-[13px] text-fg-2">
            Cuts long videos into captioned vertical Shorts inside ViewForge: it transcribes the video, lets your AI from the AI hub pick the strongest moments,
            frames the faces for 9:16 and burns in the captions. It comes with every ViewForge update, on every PC.
          </p>

          {busy && (
            <div className="space-y-1.5">
              <Progress value={s.phase === 'installing' || s.phase === 'updating' ? Math.max(0.03, s.progress ?? 0) : 0.5} />
              <div className="truncate text-[12px] text-fg-3">{s.message || 'Working…'}</div>
            </div>
          )}
          {s.phase === 'error' && s.error && <p className="rounded-lg bg-surface-2 px-3 py-2 font-mono text-[11.5px] break-words text-critical-text">{s.error}</p>}

          {s.installed && !compact && (
            <div className="flex flex-wrap gap-x-5 gap-y-1 text-[12px] text-fg-3">
              <span>Disk: {bytes(s.diskBytes)}</span>
              <span className="inline-flex items-center gap-1">
                <Cpu className="size-3.5" />
                {s.useGpu ? `GPU${s.gpu ? ` (${s.gpu})` : ''}` : 'Processor'}
              </span>
              {s.ffmpeg && <span>ffmpeg: {s.ffmpeg}</span>}
              {s.jsRuntime && <span>JavaScript: {s.jsRuntime}</span>}
              {s.dir && <span className="font-mono">{s.dir}</span>}
            </div>
          )}

          {admin ? (
            <div className="flex flex-wrap items-center gap-2">
              {!s.installed && !busy && (
                <Button variant="brand" icon={<Download className="size-4" />} onClick={() => setInstallOpen(true)}>
                  Install the clip engine
                </Button>
              )}
              {s.installed && !s.running && !busy && (
                <Button variant="brand" icon={<Play className="size-4" />} loading={start.isPending} onClick={() => start.mutate()}>
                  Start
                </Button>
              )}
              {s.running && !compact && (
                <Button variant="secondary" icon={<Square className="size-3.5" />} loading={stop.isPending} onClick={() => stop.mutate()}>
                  Stop
                </Button>
              )}
              {!compact && (
                <>
                  <Button variant="ghost" icon={<FileText className="size-4" />} onClick={() => setLogOpen(true)}>
                    Log
                  </Button>
                  {s.installed && !busy && (
                    <>
                      <Button variant="ghost" icon={<Wrench className="size-4" />} onClick={() => setInstallOpen(true)}>
                        Repair
                      </Button>
                      <Button variant="ghost" className="hover:text-critical-text" icon={<Trash2 className="size-4" />} onClick={() => setConfirmRemove(true)}>
                        Remove
                      </Button>
                    </>
                  )}
                </>
              )}
              {!s.installed && !busy && <span className="text-[12px] text-fg-3">One time, about 2 GB. No extra AI keys: it uses the AI hub.</span>}
            </div>
          ) : (
            !s.installed && <p className="text-[12px] text-fg-3">An admin of this studio can install it in Settings → Services.</p>
          )}
        </div>
      </div>
      <InstallDialog open={installOpen} onOpenChange={setInstallOpen} status={s} />
      <LogDialog open={logOpen} onOpenChange={setLogOpen} />
      <Dialog
        open={confirmRemove}
        onOpenChange={setConfirmRemove}
        title="Remove the clip engine?"
        description="This deletes Python, the packages, the tools and the speech model (about 2 GB). The Shorts you made stay. You can install it again at any time."
        footer={
          <>
            <Button variant="ghost" onClick={() => setConfirmRemove(false)}>
              Cancel
            </Button>
            <Button variant="danger" loading={remove.isPending} onClick={() => remove.mutate()}>
              Remove
            </Button>
          </>
        }
      >
        <span />
      </Dialog>
    </Card>
  )
}
