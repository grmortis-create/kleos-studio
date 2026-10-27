// ComfyUI section of the Thumbnail lab: server status, workflow library with
// import / delete, a form generated from a workflow's {{placeholders}} and the
// outputs of recent runs (images and videos).
import { useEffect, useMemo, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AnimatePresence, motion } from 'motion/react'
import { toast } from 'sonner'
import {
  ChevronDown,
  Cpu,
  Dices,
  Download,
  FileJson,
  Film,
  HardDrive,
  ImageIcon,
  ImagePlus,
  ListOrdered,
  Play,
  Plus,
  RefreshCw,
  Trash2,
  Upload,
  Workflow,
  X,
} from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn } from '@/lib/format'
import { jobStore, trackJob, useJob } from '@/lib/live'
import { useLocalState } from '@/lib/hooks'
import type { ComfyStatus, ComfyWorkflow } from '@/lib/types'
import {
  Badge,
  Button,
  Card,
  CodeBlock,
  Dialog,
  EmptyState,
  Field,
  IconButton,
  Input,
  Popover,
  Progress,
  Segmented,
  Select,
  Skeleton,
  Textarea,
  Tooltip,
} from '@/components/ui'
import {
  ConfirmDialog,
  downloadFile,
  FieldBox,
  fileExt,
  fileToDataUrl,
  fileToText,
  isActive,
  KeyValue,
  OnlineDot,
  urlToDataUrl,
  type Candidate,
} from './shared'

const TEXT_AREA_KEYS = ['prompt', 'negative']
const NUMERIC_KEYS = new Set([
  'seed', 'width', 'height', 'steps', 'cfg', 'denoise', 'length', 'frames', 'fps', 'batch', 'batch_size', 'motion', 'guidance', 'strength', 'shift',
])
const STEP: Record<string, number> = { cfg: 0.5, denoise: 0.05, guidance: 0.1, strength: 0.05, shift: 0.1 }
const HINT: Record<string, string> = {
  width: 'Pixels, multiple of 8',
  height: 'Pixels, multiple of 8',
  seed: 'Empty = random',
  steps: 'Sampling steps',
  cfg: 'Prompt adherence',
  denoise: '0 keeps the input, 1 ignores it',
  length: 'Frames',
  fps: 'Frames per second',
  motion: 'Motion bucket (SVD)',
}
const VIDEO_NODES = ['SaveVideo', 'SaveWEBM', 'SaveAnimatedWEBP', 'SaveAnimatedPNG', 'VHS_VideoCombine', 'CreateVideo', 'SaveVideoWebm']
const isImageKey = (k: string) => /image|img|frame|video|mask/i.test(k) && !NUMERIC_KEYS.has(k)
const label = (k: string) => k.replace(/[_.-]+/g, ' ').replace(/^./, (c) => c.toUpperCase())

interface RunRecord {
  jobId: string
  workflowId: string
  workflowName: string
  kind: 'image' | 'video'
  at: string
  outputs?: ComfyOutput[]
  error?: string
}
interface ComfyOutput {
  url: string
  file: string
  kind: 'image' | 'video'
}

function outputsOf(result: unknown): ComfyOutput[] {
  const r = result as { outputs?: unknown } | null | undefined
  const arr = Array.isArray(r?.outputs) ? (r.outputs as Record<string, unknown>[]) : []
  return arr
    .filter((o) => o && typeof o.url === 'string')
    .map((o) => {
      const url = String(o.url)
      return { url, file: String(o.file ?? url), kind: /\.(mp4|webm|mov|mkv|m4v)(\?|$)/i.test(url) ? ('video' as const) : ('image' as const) }
    })
}

export function useComfyStatus(enabled = true, fast = false) {
  return useQuery({
    queryKey: ['comfy-status'],
    queryFn: api.comfyStatus,
    enabled,
    staleTime: 5_000,
    refetchInterval: fast ? 10_000 : 60_000,
    retry: false,
  })
}

export function ComfyPanel({ videoId, labPrompt, results }: { videoId?: string; labPrompt?: string; results: Candidate[] }) {
  const [open, setOpen] = useLocalState<boolean>('lab:comfy-open', false)
  const status = useComfyStatus(true, open)
  const workflows = useQuery({ queryKey: ['comfy-workflows'], queryFn: api.comfyWorkflows, staleTime: 60_000, enabled: open })
  const [runWf, setRunWf] = useState<string>('txt2img')
  const [importing, setImporting] = useState(false)
  const [runs, setRuns] = useLocalState<RunRecord[]>('lab:comfy-runs', [])
  const formRef = useRef<HTMLDivElement>(null)
  const st = status.data
  const online = !!st?.online

  const addRun = (r: RunRecord) => setRuns((list) => [r, ...list].slice(0, 12))
  const patchRun = (jobId: string, p: Partial<RunRecord>) => setRuns((list) => list.map((r) => (r.jobId === jobId ? { ...r, ...p } : r)))

  return (
    <Card className="overflow-hidden">
      <button
        type="button"
        onClick={() => setOpen(!open)}
        aria-expanded={open}
        className="flex w-full items-center gap-3 px-5 py-4 text-left transition-colors hover:bg-surface-2/60"
      >
        <span className="flex size-9 items-center justify-center rounded-xl bg-surface-3 text-fg-2">
          <Workflow className="size-4.5" />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block text-[14px] font-semibold text-fg">ComfyUI</span>
          <span className="block truncate text-[12.5px] text-fg-3">
            {status.isLoading
              ? 'Checking the local server…'
              : online
                ? `Local workflows · ${[st?.device, st?.version && `v${st.version}`].filter(Boolean).join(' · ') || st?.url}`
                : `Not reachable at ${st?.url ?? 'http://127.0.0.1:8188'} · txt2img, img2img and image-to-video once it runs`}
          </span>
        </span>
        {!status.isLoading && <OnlineDot online={online} />}
        <ChevronDown className={cn('size-4 text-fg-3 transition-transform duration-200', open && 'rotate-180')} />
      </button>

      <AnimatePresence initial={false}>
        {open && (
          <motion.div
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: 'auto', opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.25, ease: [0.2, 0.8, 0.2, 1] }}
            className="overflow-hidden"
          >
            <div className="space-y-5 border-t border-line px-5 py-5">
              <div className="grid grid-cols-12 gap-5">
                <div className="col-span-12 lg:col-span-4">
                  <StatusBlock status={st} loading={status.isLoading} fetching={status.isFetching} onRetry={() => status.refetch()} />
                </div>
                <div className="col-span-12 lg:col-span-8">
                  <WorkflowsTable
                    list={workflows.data ?? []}
                    loading={workflows.isLoading}
                    error={workflows.error}
                    onRetry={() => workflows.refetch()}
                    onImport={() => setImporting(true)}
                    onRun={(id) => {
                      setRunWf(id)
                      formRef.current?.scrollIntoView({ behavior: 'smooth', block: 'center' })
                    }}
                  />
                </div>
              </div>
              <div className="grid grid-cols-12 gap-5" ref={formRef}>
                <div className="col-span-12 lg:col-span-5">
                  <RunForm
                    workflows={workflows.data ?? []}
                    workflowId={runWf}
                    onWorkflow={setRunWf}
                    status={st}
                    videoId={videoId}
                    labPrompt={labPrompt}
                    results={results}
                    onStarted={addRun}
                    onFinished={patchRun}
                  />
                </div>
                <div className="col-span-12 lg:col-span-7">
                  <RunsList
                    runs={runs}
                    onClear={() => setRuns([])}
                    onRemove={(id) => setRuns((l) => l.filter((r) => r.jobId !== id))}
                    onPatch={patchRun}
                  />
                </div>
              </div>
            </div>
          </motion.div>
        )}
      </AnimatePresence>
      <ImportWorkflowDialog open={importing} onOpenChange={setImporting} onSaved={(wf) => setRunWf(wf.id)} />
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* Status                                                              */
/* ------------------------------------------------------------------ */

function StatusBlock({ status, loading, fetching, onRetry }: { status?: ComfyStatus; loading: boolean; fetching: boolean; onRetry: () => void }) {
  if (loading) return <Skeleton className="h-64" />
  if (!status?.online) {
    return (
      <div className="h-full rounded-xl border border-dashed border-line-strong bg-surface-2 p-4">
        <div className="flex items-center gap-2">
          <OnlineDot online={false} label="ComfyUI is not running" />
        </div>
        <p className="mt-2 text-[12.5px] text-fg-3">
          The studio looks for it at <span className="font-mono text-fg-2">{status?.url ?? 'http://127.0.0.1:8188'}</span>.
        </p>
        <ol className="mt-3 list-decimal space-y-1.5 pl-4 text-[12.5px] text-fg-2">
          <li>Start ComfyUI Desktop, or run it from its folder:</li>
        </ol>
        <CodeBlock code="python main.py --listen 127.0.0.1 --port 8188" className="mt-2" />
        <ol start={2} className="mt-3 list-decimal space-y-1.5 pl-4 text-[12.5px] text-fg-2">
          <li>Put at least one checkpoint in models/checkpoints (SDXL works well for 16:9).</li>
          <li>Different address? Change it in Settings → Local services.</li>
        </ol>
        {status?.error && <p className="mt-3 line-clamp-3 font-mono text-[11px] text-fg-3">{status.error}</p>}
        <Button className="mt-4" size="sm" variant="secondary" loading={fetching} icon={<RefreshCw className="size-3.5" />} onClick={onRetry}>
          Check again
        </Button>
      </div>
    )
  }
  const total = status.vramTotalMb || 0
  const free = status.vramFreeMb || 0
  const used = total ? (total - free) / total : 0
  const ckpts = status.checkpoints ?? []
  return (
    <div className="h-full space-y-4 rounded-xl border border-line bg-surface-2 p-4">
      <div className="flex items-center justify-between gap-2">
        <OnlineDot online label={`Online${status.version ? ` · v${status.version}` : ''}`} />
        <IconButton label="Refresh status" size="sm" onClick={onRetry}>
          <RefreshCw className={cn('size-3.5', fetching && 'animate-spin')} />
        </IconButton>
      </div>
      <div className="grid grid-cols-2 gap-3">
        <KeyValue label="Address" className="col-span-2">
          <span className="font-mono text-[12px]">{status.url}</span>
        </KeyValue>
        <KeyValue label="Device" className="col-span-2">
          <span className="inline-flex items-center gap-1.5">
            <Cpu className="size-3.5 text-fg-3" />
            <span className="truncate">{status.device || 'Unknown'}</span>
          </span>
        </KeyValue>
        <KeyValue label="Queue">
          <span className="inline-flex items-center gap-1.5 tabular">
            <ListOrdered className="size-3.5 text-fg-3" />
            {status.queueRunning} running · {status.queuePending} pending
          </span>
        </KeyValue>
        <KeyValue label="Checkpoints">
          <span className="tabular">{ckpts.length}</span>
        </KeyValue>
      </div>
      {total > 0 && (
        <div>
          <div className="mb-1.5 flex items-center justify-between text-[11.5px] text-fg-3">
            <span className="inline-flex items-center gap-1.5">
              <HardDrive className="size-3.5" />
              VRAM
            </span>
            <span className="tabular">
              {(free / 1024).toFixed(1)} GB free of {(total / 1024).toFixed(1)} GB
            </span>
          </div>
          <Progress value={used} color={used > 0.9 ? 'var(--critical)' : used > 0.7 ? 'var(--warning)' : 'var(--accent)'} />
        </div>
      )}
      <div>
        <div className="mb-1.5 text-[11.5px] font-medium text-fg-3">Models</div>
        {ckpts.length ? (
          <div className="flex max-h-28 flex-wrap gap-1.5 overflow-y-auto">
            {ckpts.map((c) => (
              <span key={c} className="max-w-full truncate rounded-md border border-line bg-surface px-1.5 py-0.5 font-mono text-[11px] text-fg-2" title={c}>
                {c}
              </span>
            ))}
          </div>
        ) : (
          <p className="text-[12px] text-fg-3">No checkpoints in models/checkpoints.</p>
        )}
      </div>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Workflows                                                           */
/* ------------------------------------------------------------------ */

function WorkflowsTable({
  list,
  loading,
  error,
  onRetry,
  onImport,
  onRun,
}: {
  list: ComfyWorkflow[]
  loading: boolean
  error: unknown
  onRetry: () => void
  onImport: () => void
  onRun: (id: string) => void
}) {
  const qc = useQueryClient()
  const [del, setDel] = useState<ComfyWorkflow | null>(null)
  const m = useMutation({
    mutationFn: (id: string) => api.deleteComfyWorkflow(id),
    onSuccess: () => {
      toast.success('Workflow deleted')
      setDel(null)
      qc.invalidateQueries({ queryKey: ['comfy-workflows'] })
    },
    onError: (e: Error) => toast.error('Could not delete the workflow', { description: e.message }),
  })
  return (
    <div className="rounded-xl border border-line">
      <div className="flex items-center justify-between gap-3 border-b border-line px-4 py-3">
        <div>
          <div className="text-[13.5px] font-semibold text-fg">Workflows</div>
          <div className="text-[12px] text-fg-3">Templates with {'{{placeholders}}'} the studio fills in</div>
        </div>
        <Button size="sm" variant="secondary" icon={<Plus className="size-3.5" />} onClick={onImport}>
          Import workflow
        </Button>
      </div>
      {loading && (
        <div className="space-y-2 p-4">
          {Array.from({ length: 3 }).map((_, i) => (
            <Skeleton key={i} className="h-12" />
          ))}
        </div>
      )}
      {!!error && (
        <div className="p-4 text-[13px] text-fg-3">
          Could not load workflows.{' '}
          <button type="button" onClick={onRetry} className="font-medium text-accent hover:underline">
            Try again
          </button>
        </div>
      )}
      {!loading && !error && list.length === 0 && <EmptyState title="No workflows" description="Import an API-format workflow exported from ComfyUI." className="py-8" />}
      {list.length > 0 && (
        <div className="max-h-[340px] overflow-y-auto">
          <table className="w-full text-left text-[13px]">
            <thead className="sticky top-0 bg-surface text-[11.5px] text-fg-3">
              <tr>
                <th className="px-4 py-2 font-medium">Name</th>
                <th className="px-2 py-2 font-medium">Kind</th>
                <th className="hidden px-2 py-2 font-medium md:table-cell">Inputs</th>
                <th className="px-4 py-2" />
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--line)]">
              {list.map((w) => {
                const inputs = w.inputs ?? []
                return (
                  <tr key={w.id} className="group align-top transition-colors hover:bg-surface-2">
                    <td className="px-4 py-2.5">
                      <div className="flex items-center gap-2">
                        <span className="font-medium text-fg">{w.name}</span>
                        {w.builtin && <Badge>Builtin</Badge>}
                      </div>
                      {w.description && <div className="mt-0.5 line-clamp-2 max-w-md text-[12px] text-fg-3">{w.description}</div>}
                    </td>
                    <td className="px-2 py-2.5">
                      <Badge tone={w.kind === 'video' ? 'info' : 'accent'} icon={w.kind === 'video' ? <Film /> : <ImageIcon />}>
                        {w.kind === 'video' ? 'Video' : 'Image'}
                      </Badge>
                    </td>
                    <td className="hidden px-2 py-2.5 md:table-cell">
                      <div className="flex max-w-xs flex-wrap gap-1">
                        {inputs.slice(0, 7).map((i) => (
                          <span key={i} className="rounded bg-surface-3 px-1.5 font-mono text-[11px] text-fg-2">
                            {i}
                          </span>
                        ))}
                        {inputs.length > 7 && <span className="text-[11px] text-fg-3">+{inputs.length - 7}</span>}
                        {!inputs.length && <span className="text-[11.5px] text-fg-3">none</span>}
                      </div>
                    </td>
                    <td className="px-4 py-2.5">
                      <div className="flex justify-end gap-1">
                        <Button size="xs" variant="subtle" icon={<Play className="size-3" />} onClick={() => onRun(w.id)}>
                          Run
                        </Button>
                        {!w.builtin && (
                          <IconButton label={`Delete ${w.name}`} size="sm" onClick={() => setDel(w)}>
                            <Trash2 className="size-3.5" />
                          </IconButton>
                        )}
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      <ConfirmDialog
        open={!!del}
        onOpenChange={(o) => !o && setDel(null)}
        title={`Delete “${del?.name ?? ''}”?`}
        description="The workflow template is removed from the studio. ComfyUI itself is not touched."
        loading={m.isPending}
        onConfirm={() => del && m.mutate(del.id)}
      />
    </div>
  )
}

function inspectWorkflow(text: string): { ok: boolean; error?: string; placeholders: string[]; video: boolean; nodes: number } {
  const t = text.trim()
  if (!t) return { ok: false, placeholders: [], video: false, nodes: 0 }
  const placeholders = Array.from(new Set(Array.from(t.matchAll(/\{\{\s*([A-Za-z_][\w.-]*)\s*\}\}/g)).map((m) => m[1])))
  let data: unknown
  try {
    // Bare placeholders ("seed": {{seed}}) are valid for the studio: quote them to parse.
    data = JSON.parse(t.replace(/:\s*(\{\{[^}]+\}\})/g, ': "$1"'))
  } catch (e) {
    return { ok: false, error: `Not valid JSON: ${e instanceof Error ? e.message : String(e)}`, placeholders, video: false, nodes: 0 }
  }
  if (!data || typeof data !== 'object' || Array.isArray(data)) return { ok: false, error: 'Expected a JSON object of nodes.', placeholders, video: false, nodes: 0 }
  const obj = data as Record<string, unknown>
  if (Array.isArray(obj.nodes) && Array.isArray(obj.links)) {
    return { ok: false, error: 'This is the editor (UI) format. Export it with “Export (API)” / “Save (API format)” instead.', placeholders, video: false, nodes: 0 }
  }
  const nodes = Object.values(obj).filter((n) => n && typeof n === 'object' && 'class_type' in (n as object))
  if (!nodes.length) return { ok: false, error: 'No API-format nodes found (each node needs class_type and inputs).', placeholders, video: false, nodes: 0 }
  const video = nodes.some((n) => VIDEO_NODES.includes(String((n as { class_type?: unknown }).class_type)))
  return { ok: true, placeholders, video, nodes: nodes.length }
}

function ImportWorkflowDialog({ open, onOpenChange, onSaved }: { open: boolean; onOpenChange: (v: boolean) => void; onSaved: (wf: ComfyWorkflow) => void }) {
  const qc = useQueryClient()
  const [name, setName] = useState('')
  const [kind, setKind] = useState<'image' | 'video'>('image')
  const [kindTouched, setKindTouched] = useState(false)
  const [description, setDescription] = useState('')
  const [json, setJson] = useState('')
  const file = useRef<HTMLInputElement>(null)
  useEffect(() => {
    if (open) {
      setName('')
      setKind('image')
      setKindTouched(false)
      setDescription('')
      setJson('')
    }
  }, [open])
  const info = useMemo(() => inspectWorkflow(json), [json])
  useEffect(() => {
    if (info.ok && !kindTouched) setKind(info.video ? 'video' : 'image')
  }, [info.ok, info.video, kindTouched])

  const m = useMutation({
    mutationFn: () => api.saveComfyWorkflow({ name: name.trim(), kind, description: description.trim() || undefined, workflow: json }),
    onSuccess: (wf) => {
      toast.success(`Saved “${wf.name}”`, { description: `${(wf.inputs ?? []).length} input(s): ${(wf.inputs ?? []).join(', ') || 'none'}` })
      qc.invalidateQueries({ queryKey: ['comfy-workflows'] })
      onSaved(wf)
      onOpenChange(false)
    },
    onError: (e: Error) => toast.error('Could not save the workflow', { description: e.message }),
  })

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title="Import a ComfyUI workflow"
      description="Paste an API-format workflow or load the exported .json file"
      footer={
        <>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="primary" loading={m.isPending} disabled={!info.ok || !name.trim()} onClick={() => m.mutate()}>
            Save workflow
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="rounded-xl border border-line bg-surface-2 p-3.5 text-[12.5px] text-fg-2">
          <div className="mb-1.5 font-semibold text-fg">How to export from ComfyUI</div>
          <ol className="list-decimal space-y-1 pl-4">
            <li>Build and test the workflow in ComfyUI.</li>
            <li>
              Use <span className="font-medium text-fg">Workflow → Export (API)</span>. In older versions enable <span className="font-medium text-fg">Settings → Dev mode</span>{' '}
              first, then click <span className="font-medium text-fg">Save (API format)</span>.
            </li>
            <li>
              Optional: replace values with <code className="font-mono text-[11.5px]">{'{{prompt}}'}</code>, <code className="font-mono text-[11.5px]">{'{{negative}}'}</code>,{' '}
              <code className="font-mono text-[11.5px]">{'{{seed}}'}</code>, <code className="font-mono text-[11.5px]">{'{{width}}'}</code>,{' '}
              <code className="font-mono text-[11.5px]">{'{{image}}'}</code>… Without placeholders the studio detects prompt, seed, size and image inputs itself and keeps
              your values as defaults.
            </li>
          </ol>
        </div>
        <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_auto]">
          <Field label="Name">
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="e.g. Flux thumbnail 16:9" autoFocus />
          </Field>
          <FieldBox label="Kind" hint={info.ok && !kindTouched ? 'Detected from the output nodes' : undefined}>
            <Segmented<'image' | 'video'>
              value={kind}
              onChange={(k) => {
                setKind(k)
                setKindTouched(true)
              }}
              options={[
                { value: 'image', label: 'Image', icon: <ImageIcon className="size-3.5" /> },
                { value: 'video', label: 'Video', icon: <Film className="size-3.5" /> },
              ]}
            />
          </FieldBox>
        </div>
        <Field label="Description">
          <Input value={description} onChange={(e) => setDescription(e.target.value)} placeholder="What it does, which models it needs" />
        </Field>
        <FieldBox
          label="Workflow JSON (API format)"
          right={
            <Button size="xs" variant="ghost" icon={<FileJson className="size-3.5" />} onClick={() => file.current?.click()}>
              Load .json file
            </Button>
          }
        >
          <Textarea
            aria-label="Workflow JSON"
            rows={10}
            value={json}
            onChange={(e) => setJson(e.target.value)}
            spellCheck={false}
            placeholder={'{\n  "3": { "class_type": "KSampler", "inputs": { "seed": "{{seed}}", … } },\n  …\n}'}
            className="font-mono text-[12px]"
          />
          <input
            ref={file}
            type="file"
            accept=".json,application/json"
            className="hidden"
            onChange={async (e) => {
              const f = e.target.files?.[0]
              e.target.value = ''
              if (!f) return
              try {
                setJson(await fileToText(f))
                if (!name.trim()) setName(f.name.replace(/\.json$/i, '').replace(/[_-]+/g, ' '))
              } catch (err) {
                toast.error('Could not read the file', { description: err instanceof Error ? err.message : String(err) })
              }
            }}
          />
        </FieldBox>
        {json.trim() && (
          <div className={cn('rounded-lg border px-3 py-2 text-[12.5px]', info.ok ? 'border-line bg-surface-2 text-fg-2' : 'border-transparent bg-[color-mix(in_oklab,var(--critical),transparent_88%)] text-critical-text')}>
            {info.ok ? (
              <>
                {info.nodes} nodes ·{' '}
                {info.placeholders.length ? (
                  <>
                    inputs: <span className="font-mono text-[11.5px]">{info.placeholders.join(', ')}</span>
                  </>
                ) : (
                  'no placeholders - inputs will be detected automatically'
                )}
              </>
            ) : (
              info.error
            )}
          </div>
        )}
      </div>
    </Dialog>
  )
}

/* ------------------------------------------------------------------ */
/* Run form                                                            */
/* ------------------------------------------------------------------ */

function RunForm({
  workflows,
  workflowId,
  onWorkflow,
  status,
  videoId,
  labPrompt,
  results,
  onStarted,
  onFinished,
}: {
  workflows: ComfyWorkflow[]
  workflowId: string
  onWorkflow: (id: string) => void
  status?: ComfyStatus
  videoId?: string
  labPrompt?: string
  results: Candidate[]
  onStarted: (r: RunRecord) => void
  onFinished: (jobId: string, p: Partial<RunRecord>) => void
}) {
  const wf = workflows.find((w) => w.id === workflowId) ?? workflows[0]
  const [values, setValues] = useState<Record<string, string>>({})
  const inputs = wf?.inputs ?? []
  useEffect(() => setValues({}), [wf?.id])
  const set = (k: string, v: string) => setValues((s) => ({ ...s, [k]: v }))
  const online = !!status?.online

  const run = useMutation({
    mutationFn: () => {
      const payload: Record<string, unknown> = {}
      for (const k of inputs) {
        const raw = (values[k] ?? '').trim()
        if (!raw || raw === '__default') continue
        payload[k] = NUMERIC_KEYS.has(k) && !Number.isNaN(Number(raw)) ? Number(raw) : raw
      }
      return api.runComfy({ workflowId: wf!.id, inputs: payload, videoId })
    },
    onSuccess: (job) => {
      onStarted({ jobId: job.id, workflowId: wf!.id, workflowName: wf!.name, kind: wf!.kind, at: new Date().toISOString() })
      trackJob(job, {
        success: `${wf!.name} finished`,
        onDone: async (j) => {
          if (j.status !== 'done') {
            onFinished(j.id, { error: j.error || 'Failed' })
            return
          }
          let outs = outputsOf(j.result)
          if (!outs.length) {
            try {
              const full = await api.job(j.id)
              outs = outputsOf(full.result)
            } catch {
              /* ignore */
            }
          }
          onFinished(j.id, { outputs: outs })
        },
      })
    },
    onError: (e: Error) => toast.error('Could not start the workflow', { description: e.message }),
  })

  const blocker = !online ? 'ComfyUI is offline' : !wf ? 'Choose a workflow' : ''
  const ckpts = status?.checkpoints ?? []

  return (
    <div className="h-full space-y-4 rounded-xl border border-line p-4">
      <div className="flex items-center justify-between gap-2">
        <div className="text-[13.5px] font-semibold text-fg">Run a workflow</div>
        {wf && (
          <Badge tone={wf.kind === 'video' ? 'info' : 'accent'} icon={wf.kind === 'video' ? <Film /> : <ImageIcon />}>
            {wf.kind === 'video' ? 'Video' : 'Image'}
          </Badge>
        )}
      </div>
      <Field label="Workflow">
        <Select
          ariaLabel="Workflow"
          value={wf?.id}
          onChange={onWorkflow}
          options={workflows.map((w) => ({ value: w.id, label: w.name, hint: `${w.kind}${w.builtin ? ' · builtin' : ''}` }))}
          placeholder={workflows.length ? 'Choose…' : 'No workflows'}
        />
      </Field>
      {wf?.description && <p className="-mt-2 text-[12px] text-fg-3">{wf.description}</p>}

      <div className="grid grid-cols-2 gap-3">
        {inputs.map((k) => {
          const v = values[k] ?? ''
          if (TEXT_AREA_KEYS.includes(k) || /prompt/i.test(k)) {
            return (
              <FieldBox
                key={k}
                className="col-span-2"
                label={label(k)}
                right={
                  k === 'prompt' &&
                  labPrompt?.trim() && (
                    <button type="button" className="text-[11.5px] font-medium text-accent hover:underline" onClick={() => set(k, labPrompt)}>
                      Use the lab prompt
                    </button>
                  )
                }
              >
                <Textarea aria-label={label(k)} rows={k === 'prompt' ? 4 : 2} value={v} onChange={(e) => set(k, e.target.value)} placeholder={k === 'negative' ? 'Workflow default' : 'Describe the image'} className="min-h-0" />
              </FieldBox>
            )
          }
          if (isImageKey(k)) {
            return <ImageInput key={k} name={k} value={v} onChange={(nv) => set(k, nv)} videoId={videoId} results={results} />
          }
          if (k === 'ckpt' || k === 'checkpoint') {
            return (
              <Field key={k} label="Checkpoint" className="col-span-2">
                <Select
                  ariaLabel="Checkpoint"
                  value={v || '__default'}
                  onChange={(nv) => set(k, nv)}
                  options={[{ value: '__default', label: 'Workflow default' }, ...ckpts.map((c) => ({ value: c, label: c }))]}
                />
              </Field>
            )
          }
          if (NUMERIC_KEYS.has(k)) {
            return (
              <Field key={k} label={label(k)} hint={HINT[k]}>
                <Input
                  type="number"
                  step={STEP[k] ?? 1}
                  value={v}
                  onChange={(e) => set(k, e.target.value)}
                  placeholder={k === 'seed' ? 'Random' : 'Default'}
                  right={
                    k === 'seed' ? (
                      <IconButton label="Roll a seed" size="sm" onClick={() => set(k, String(Math.floor(Math.random() * 2_000_000_000)))}>
                        <Dices className="size-3.5" />
                      </IconButton>
                    ) : undefined
                  }
                />
              </Field>
            )
          }
          return (
            <Field key={k} label={label(k)}>
              <Input value={v} onChange={(e) => set(k, e.target.value)} placeholder="Default" />
            </Field>
          )
        })}
      </div>
      {wf && !inputs.length && <p className="text-[12.5px] text-fg-3">This workflow has no inputs; it runs as saved.</p>}
      <p className="text-[11.5px] text-fg-3">Empty fields keep the workflow's own values.</p>
      <Tooltip content={blocker || undefined}>
        <span className="block">
          <Button variant="primary" className="w-full" loading={run.isPending} disabled={!!blocker} icon={<Play className="size-4" />} onClick={() => run.mutate()}>
            Run {wf?.name ?? 'workflow'}
          </Button>
        </span>
      </Tooltip>
    </div>
  )
}

function ImageInput({ name, value, onChange, videoId, results }: { name: string; value: string; onChange: (v: string) => void; videoId?: string; results: Candidate[] }) {
  const file = useRef<HTMLInputElement>(null)
  const [busy, setBusy] = useState(false)
  const [pickOpen, setPickOpen] = useState(false)
  const isVideo = /video/i.test(name)
  // Generated images and stored uploads are /media/ URLs the backend uploads to ComfyUI.
  const pickable = results.filter((c) => c.url).slice(0, 24)
  return (
    <FieldBox label={label(name)} className="col-span-2" hint={isVideo ? 'A video file' : 'Uploaded to ComfyUI before the run'}>
      <div className="flex items-center gap-3 rounded-lg border border-line bg-surface-2 p-2">
        <div className="flex aspect-video w-28 shrink-0 items-center justify-center overflow-hidden rounded-md bg-surface-3">
          {value ? (
            isVideo ? <Film className="size-5 text-fg-3" /> : <img src={value} alt="" className="size-full object-cover" />
          ) : (
            <ImagePlus className="size-5 text-fg-3" />
          )}
        </div>
        <div className="flex min-w-0 flex-1 flex-wrap gap-1.5">
          <Button size="xs" variant="secondary" icon={<Upload className="size-3" />} onClick={() => file.current?.click()}>
            Upload
          </Button>
          {videoId && !isVideo && (
            <Button
              size="xs"
              variant="secondary"
              loading={busy}
              onClick={async () => {
                setBusy(true)
                try {
                  onChange(await urlToDataUrl(api.thumbnailUrl(videoId)))
                } catch (e) {
                  toast.error('Could not load the thumbnail', { description: e instanceof Error ? e.message : String(e) })
                } finally {
                  setBusy(false)
                }
              }}
            >
              Current thumbnail
            </Button>
          )}
          {!isVideo && pickable.length > 0 && (
            <Popover
              open={pickOpen}
              onOpenChange={setPickOpen}
              trigger={
                <Button size="xs" variant="secondary">
                  From results
                </Button>
              }
              className="w-[360px]"
            >
              <div className="mb-2 text-[12px] font-medium text-fg-3">Pick a candidate</div>
              <div className="grid max-h-72 grid-cols-3 gap-2 overflow-y-auto">
                {pickable.map((c) => (
                  <button
                    key={c.key}
                    type="button"
                    onClick={() => {
                      onChange(c.url)
                      setPickOpen(false)
                    }}
                    className="overflow-hidden rounded-md border border-line hover:border-accent focus-visible:ring-2 focus-visible:ring-accent/40 focus-visible:outline-none"
                  >
                    <img src={c.url} alt="" className="aspect-video w-full object-cover" />
                  </button>
                ))}
              </div>
            </Popover>
          )}
          {value && (
            <IconButton label="Clear" size="sm" onClick={() => onChange('')}>
              <X className="size-3.5" />
            </IconButton>
          )}
          {!value && <span className="self-center text-[11.5px] text-fg-3">Workflow default</span>}
        </div>
      </div>
      <input
        ref={file}
        type="file"
        accept={isVideo ? 'video/*' : 'image/*'}
        className="hidden"
        onChange={async (e) => {
          const f = e.target.files?.[0]
          e.target.value = ''
          if (!f) return
          try {
            onChange(await fileToDataUrl(f))
          } catch (err) {
            toast.error('Could not read the file', { description: err instanceof Error ? err.message : String(err) })
          }
        }}
      />
    </FieldBox>
  )
}

/* ------------------------------------------------------------------ */
/* Runs & outputs                                                      */
/* ------------------------------------------------------------------ */

function RunsList({
  runs,
  onClear,
  onRemove,
  onPatch,
}: {
  runs: RunRecord[]
  onClear: () => void
  onRemove: (jobId: string) => void
  onPatch: (jobId: string, p: Partial<RunRecord>) => void
}) {
  return (
    <div className="h-full rounded-xl border border-line">
      <div className="flex items-center justify-between gap-3 border-b border-line px-4 py-3">
        <div>
          <div className="text-[13.5px] font-semibold text-fg">Outputs</div>
          <div className="text-[12px] text-fg-3">Recent runs on this computer, saved in the studio media folder</div>
        </div>
        {runs.length > 0 && (
          <Button size="xs" variant="ghost" onClick={onClear}>
            Clear list
          </Button>
        )}
      </div>
      <div className="max-h-[560px] space-y-4 overflow-y-auto p-4">
        {runs.length === 0 && (
          <EmptyState
            icon={<Workflow />}
            title="Nothing run yet"
            description="Run a workflow: images and videos appear here, ready to download or use as input for the next step."
            className="py-8"
          />
        )}
        {runs.map((r) => (
          <RunItem key={r.jobId} run={r} onRemove={() => onRemove(r.jobId)} onPatch={(p) => onPatch(r.jobId, p)} />
        ))}
      </div>
    </div>
  )
}

function RunItem({ run, onRemove, onPatch }: { run: RunRecord; onRemove: () => void; onPatch: (p: Partial<RunRecord>) => void }) {
  const live = useJob(run.jobId)
  const job = live ?? jobStore.get(run.jobId)
  const active = isActive(job)
  const outs = run.outputs ?? []
  // Runs that finished while this page was closed: read their result once.
  const settled = run.outputs !== undefined || run.error !== undefined
  const patchRef = useRef(onPatch)
  patchRef.current = onPatch
  useEffect(() => {
    if (settled || active) return
    let cancel = false
    api
      .job(run.jobId)
      .then((j) => {
        if (cancel || isActive(j)) return
        if (j.status === 'done') patchRef.current({ outputs: outputsOf(j.result) })
        else patchRef.current({ error: j.error || `Job ${j.status}` })
      })
      .catch(() => !cancel && patchRef.current({ error: 'This run is no longer known to the studio' }))
    return () => {
      cancel = true
    }
  }, [settled, active, run.jobId])
  return (
    <div className="space-y-2.5 animate-fade-in">
      <div className="flex items-center gap-2">
        <span className="flex size-6 items-center justify-center rounded-md bg-surface-3 text-fg-2">
          {run.kind === 'video' ? <Film className="size-3.5" /> : <ImageIcon className="size-3.5" />}
        </span>
        <span className="min-w-0 flex-1 truncate text-[13px] font-medium text-fg">{run.workflowName}</span>
        <span className="text-[11.5px] text-fg-3">{ago(run.at)}</span>
        {run.error ? <Badge tone="critical">Failed</Badge> : active ? <Badge tone="info">Running</Badge> : outs.length ? <Badge tone="good">{outs.length} output{outs.length === 1 ? '' : 's'}</Badge> : null}
        <IconButton label="Remove from list" size="sm" onClick={onRemove}>
          <X className="size-3.5" />
        </IconButton>
      </div>
      {active && job && (
        <div className="space-y-1.5">
          <Progress value={Math.max(0.03, job.progress)} />
          <div className="text-[11.5px] text-fg-3">{job.message || 'Queued in ComfyUI…'}</div>
        </div>
      )}
      {run.error && <p className="rounded-lg bg-surface-2 px-3 py-2 text-[12px] text-critical-text">{run.error}</p>}
      {outs.length > 0 && (
        <div className="grid gap-3 sm:grid-cols-2">
          {outs.map((o, i) => (
            <div key={o.url} className="group relative overflow-hidden rounded-xl border border-line bg-surface-3">
              {o.kind === 'video' ? (
                <video controls preload="metadata" src={o.url} className="aspect-video w-full bg-black object-contain" />
              ) : (
                <a href={o.url} target="_blank" rel="noreferrer" aria-label="Open full size">
                  <img src={o.url} alt="" loading="lazy" className="aspect-video w-full object-cover" />
                </a>
              )}
              <span className="absolute top-2 right-2 opacity-0 transition-opacity group-hover:opacity-100 focus-within:opacity-100">
                <IconButton
                  label="Download"
                  size="sm"
                  variant="secondary"
                  onClick={() => downloadFile(o.url, `comfy-${run.workflowId}-${i + 1}.${fileExt(o.url, o.kind === 'video' ? 'mp4' : 'png')}`)}
                >
                  <Download className="size-3.5" />
                </IconButton>
              </span>
            </div>
          ))}
        </div>
      )}
      {!active && !run.error && !outs.length && job?.status === 'done' && <p className="text-[12px] text-fg-3">Finished without downloadable outputs.</p>}
    </div>
  )
}
