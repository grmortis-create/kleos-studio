// Outreach composer: pick one AI, language and optional instructions, generate a
// personal pitch from the audit, then edit / copy / open in the mail client,
// attach the audit report and mark the lead as contacted.
import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Check, Copy, Download, Eye, FileText, Mail, MailCheck, Pencil, RotateCcw, Save, Send, Sparkles } from 'lucide-react'
import { api } from '@/lib/api'
import { ago, cn, usd } from '@/lib/format'
import { useCopy, useLocalState } from '@/lib/hooks'
import { trackJob, useJob } from '@/lib/live'
import type { AITarget, Creator, Suggestion } from '@/lib/types'
import { Badge, Button, EmptyState, Field, Input, Progress, Segmented, Skeleton, Textarea, Tooltip } from '@/components/ui'
import { AITargetPicker, Markdown, ProviderIcon, useDefaultTargets } from '@/components/domain'
import { emailsOf, linkButtonClass, usePatchCreator } from './shared'

type Lang = 'el' | 'en'

/** Plain-text version for mail clients: drop Markdown emphasis and link syntax. */
function plainText(md: string) {
  return md
    .replace(/\*\*(.+?)\*\*/g, '$1')
    .replace(/__(.+?)__/g, '$1')
    .replace(/\[([^\]]+)\]\((https?:[^)\s]+)\)/g, '$1 ($2)')
    .replace(/^#{1,4}\s+/gm, '')
}

function byNewest(a: Suggestion, b: Suggestion) {
  return (b.createdAt || '').localeCompare(a.createdAt || '') || b.id - a.id
}

export function OutreachComposer({ creator }: { creator: Creator }) {
  const qc = useQueryClient()
  const defaults = useDefaultTargets()
  const [picked, setPicked] = useState<AITarget[] | null>(null)
  const targets = picked ?? defaults.slice(0, 1)
  const [language, setLanguage] = useLocalState<Lang>('outreach-language', 'el')
  const [instructions, setInstructions] = useState('')
  const [jobId, setJobId] = useState<string | null>(null)
  const job = useJob(jobId)
  const generating = Boolean(job && (job.status === 'queued' || job.status === 'running'))

  const key = ['suggestions', 'creator', creator.id, 'outreach'] as const
  const sq = useQuery({ queryKey: key, queryFn: () => api.creatorSuggestions(creator.id, 'outreach') })
  const versions = useMemo(() => [...(sq.data ?? [])].filter((s) => s && s.content).sort(byNewest), [sq.data])
  const [activeId, setActiveId] = useState<number | null>(null)
  const active = versions.find((s) => s.id === activeId) ?? versions[0]

  const gen = useMutation({
    mutationFn: () =>
      api.generate({
        task: 'outreach',
        creatorId: creator.id,
        targets,
        language,
        instructions: instructions.trim() || undefined,
      }),
    onSuccess: (j) => {
      setJobId(j.id)
      trackJob(j, {
        success: `Outreach e-mail for ${creator.title} is ready`,
        onDone: (done) => {
          qc.invalidateQueries({ queryKey: ['suggestions'] })
          if (done.status === 'done') setActiveId(null)
        },
      })
    },
    onError: (e) => toast.error('Could not start the generation', { description: (e as Error).message }),
  })

  return (
    <div className="space-y-5">
      <div className="space-y-4 rounded-xl border border-line bg-surface-2/60 p-4">
        <Field label="AI model">
          <AITargetPicker value={targets} onChange={setPicked} multiple={false} />
        </Field>
        <div className="flex flex-wrap items-end gap-4">
          <Field label="Language">
            <Segmented<Lang>
              value={language}
              onChange={setLanguage}
              options={[
                { value: 'el', label: 'Ελληνικά' },
                { value: 'en', label: 'English' },
              ]}
            />
          </Field>
          <div className="min-w-0 flex-1 text-[12px] text-fg-3">
            The pitch quotes the audit: overall score, the weakest element and the top issues with concrete fixes.
          </div>
        </div>
        <Field label="Instructions" hint="Optional. E.g. “mention our Shorts package”, “informal tone”, “offer a free thumbnail redesign”.">
          <Textarea
            value={instructions}
            onChange={(e) => setInstructions(e.target.value)}
            placeholder="Anything the e-mail should include or avoid…"
            className="min-h-16"
          />
        </Field>
        {generating && job ? (
          <div className="space-y-2" aria-live="polite">
            <div className="flex items-center justify-between text-[12.5px]">
              <span className="text-fg-2">{job.message || 'Writing the e-mail…'}</span>
              <span className="tabular text-fg-3">{Math.round((job.progress || 0) * 100)}%</span>
            </div>
            <Progress value={Math.max(0.05, job.progress || 0)} />
          </div>
        ) : (
          <div className="flex items-center justify-end gap-2">
            {job?.status === 'error' && <span className="mr-auto truncate text-[12.5px] text-critical-text">{job.error || 'Generation failed'}</span>}
            <Tooltip content={!targets.length ? (defaults.length ? 'Pick a model above' : 'Connect an AI in AI Hub first') : undefined}>
              <span>
                <Button
                  variant="brand"
                  icon={<Sparkles className="size-4" />}
                  loading={gen.isPending}
                  disabled={!targets.length}
                  onClick={() => gen.mutate()}
                >
                  {versions.length ? 'Write a new version' : 'Write outreach e-mail'}
                </Button>
              </span>
            </Tooltip>
          </div>
        )}
      </div>

      {sq.isLoading ? (
        <Skeleton className="h-64" />
      ) : active ? (
        <DraftEditor key={active.id} creator={creator} suggestion={active} language={language} />
      ) : (
        <EmptyState
          className="rounded-xl border border-dashed border-line-strong py-10"
          icon={<Mail />}
          title="No outreach e-mail yet"
          description="Generate a personal pitch built on this channel's audit. You can edit it before sending."
        />
      )}

      {versions.length > 1 && (
        <div>
          <div className="mb-2 text-[12px] font-semibold tracking-[0.04em] text-fg-3 uppercase">Previous versions</div>
          <div className="space-y-1">
            {versions.map((s) => (
              <button
                key={s.id}
                type="button"
                onClick={() => setActiveId(s.id)}
                className={cn(
                  'flex w-full items-center gap-2.5 rounded-lg border px-2.5 py-2 text-left transition-colors',
                  s.id === active?.id ? 'border-accent bg-accent-soft' : 'border-transparent hover:bg-surface-2',
                )}
              >
                <ProviderIcon provider={s.provider} />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-[13px] font-medium text-fg">{s.content.subject || 'Untitled e-mail'}</span>
                  <span className="block truncate text-[11.5px] text-fg-3">
                    {s.provider}
                    {s.model ? ` · ${s.model}` : ''} · {ago(s.createdAt)}
                    {s.costUsd > 0 ? ` · ${usd(s.costUsd)}` : ''}
                  </span>
                </span>
                {s.status === 'applied' && <Badge tone="good">Sent</Badge>}
                {s.status === 'approved' && <Badge tone="accent">Edited</Badge>}
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  )
}

function DraftEditor({ creator, suggestion, language }: { creator: Creator; suggestion: Suggestion; language: Lang }) {
  const qc = useQueryClient()
  const patch = usePatchCreator()
  const initialSubject = suggestion.content.subject ?? ''
  const initialBody = suggestion.content.text ?? suggestion.content.raw ?? ''
  const [subject, setSubject] = useState(initialSubject)
  const [body, setBody] = useState(initialBody)
  const [mode, setMode] = useState<'edit' | 'preview'>('edit')
  const [copied, copy] = useCopy()
  const emails = emailsOf(creator)
  const dirty = subject !== initialSubject || body !== initialBody

  useEffect(() => {
    setSubject(initialSubject)
    setBody(initialBody)
  }, [initialSubject, initialBody])

  const save = useMutation({
    mutationFn: () => api.patchSuggestion(suggestion.id, { content: { ...suggestion.content, subject, text: body }, status: suggestion.status === 'draft' ? 'approved' : suggestion.status }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['suggestions'] })
      toast.success('Edits saved')
    },
    onError: (e) => toast.error('Could not save the edits', { description: (e as Error).message }),
  })

  const plain = plainText(body)
  const mailto = emails.length
    ? `mailto:${encodeURIComponent(emails[0]).replace(/%40/g, '@')}?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(plain)}`
    : undefined
  const reportLang: Lang = language
  const contacted = creator.status === 'contacted'

  const markContacted = () => {
    patch.mutate(
      { id: creator.id, patch: { status: 'contacted' } },
      {
        onSuccess: () => toast.success(`${creator.title} marked as contacted`),
        onError: (e) => toast.error('Could not update the status', { description: (e as Error).message }),
      },
    )
    if (suggestion.status !== 'applied') {
      api
        .patchSuggestion(suggestion.id, { status: 'applied', content: { ...suggestion.content, subject, text: body } })
        .then(() => qc.invalidateQueries({ queryKey: ['suggestions'] }))
        .catch(() => {})
    }
  }

  return (
    <div className="overflow-hidden rounded-xl border border-line bg-surface">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-2.5">
        <div className="flex min-w-0 items-center gap-2 text-[12px] text-fg-3">
          <ProviderIcon provider={suggestion.provider} />
          <span className="truncate">
            {suggestion.provider}
            {suggestion.model ? ` · ${suggestion.model}` : ''} · {ago(suggestion.createdAt)}
          </span>
          {dirty && <Badge tone="warning">Unsaved edits</Badge>}
        </div>
        <Segmented
          size="sm"
          value={mode}
          onChange={setMode}
          options={[
            { value: 'edit', label: 'Edit', icon: <Pencil className="size-3" /> },
            { value: 'preview', label: 'Preview', icon: <Eye className="size-3" /> },
          ]}
        />
      </div>
      <div className="space-y-3 p-4">
        {mode === 'edit' ? (
          <>
            <Field label="Subject">
              <Input value={subject} onChange={(e) => setSubject(e.target.value)} placeholder="Subject line" />
            </Field>
            <Field label="Body">
              <Textarea value={body} onChange={(e) => setBody(e.target.value)} className="min-h-72 text-[13.5px]" />
            </Field>
          </>
        ) : (
          <div className="rounded-lg border border-line bg-surface-2 p-4">
            <div className="text-[11.5px] text-fg-3">To: {emails[0] ?? 'no public e-mail'}</div>
            <div className="mt-1 text-[15px] font-semibold text-fg">{subject || 'No subject'}</div>
            <div className="my-3 h-px bg-line" />
            <Markdown text={body} />
          </div>
        )}
        {suggestion.content.rationale && (
          <details className="rounded-lg bg-surface-2 px-3 py-2 text-[12.5px] text-fg-3">
            <summary className="cursor-pointer font-medium text-fg-2">Why this angle</summary>
            <p className="mt-1.5">{suggestion.content.rationale}</p>
          </details>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-2 border-t border-line bg-surface-2/50 px-4 py-3">
        <Button
          size="sm"
          variant="secondary"
          icon={copied ? <Check className="size-3.5 text-good-text" /> : <Copy className="size-3.5" />}
          onClick={() => copy(subject ? `${subject}\n\n${plain}` : plain)}
        >
          {copied ? 'Copied' : 'Copy'}
        </Button>
        {mailto ? (
          <a href={mailto} className={linkButtonClass}>
            <Send />
            Open in e-mail
          </a>
        ) : (
          <Tooltip content="No public e-mail found for this channel. Copy the text and use their social profiles.">
            <span>
              <Button size="sm" variant="secondary" icon={<Send className="size-3.5" />} disabled>
                Open in e-mail
              </Button>
            </span>
          </Tooltip>
        )}
        {dirty && (
          <>
            <Button size="sm" variant="ghost" icon={<RotateCcw className="size-3.5" />} onClick={() => { setSubject(initialSubject); setBody(initialBody) }}>
              Revert
            </Button>
            <Button size="sm" variant="subtle" icon={<Save className="size-3.5" />} loading={save.isPending} onClick={() => save.mutate()}>
              Save edits
            </Button>
          </>
        )}
        <span className="flex-1" />
        <Button
          size="sm"
          variant={contacted ? 'ghost' : 'primary'}
          icon={<MailCheck className="size-3.5" />}
          disabled={contacted || patch.isPending}
          onClick={markContacted}
        >
          {contacted ? 'Contacted' : 'Mark as contacted'}
        </Button>
      </div>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-line px-4 py-2.5 text-[12.5px]">
        <FileText className="size-3.5 text-fg-3" />
        <span className="text-fg-3">Attach the audit report:</span>
        <a href={api.reportUrl(creator.id, reportLang)} target="_blank" rel="noreferrer" className="font-medium text-accent hover:underline">
          Open ({reportLang === 'el' ? 'Ελληνικά' : 'English'})
        </a>
        <a href={api.reportUrl(creator.id, reportLang, true)} className="inline-flex items-center gap-1 font-medium text-accent hover:underline">
          <Download className="size-3.5" />
          Download
        </a>
      </div>
    </div>
  )
}
