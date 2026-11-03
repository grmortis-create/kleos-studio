// The agreement with a creator: what the agency may change on the channel.
// Publishing refuses the other fields, and CTR alerts follow it (fix the
// thumbnail, or send the CTR information to the creator).
import { useEffect, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Handshake } from 'lucide-react'
import { api } from '@/lib/api'
import { cn } from '@/lib/format'
import type { Agreement, AgreementField, Creator } from '@/lib/types'
import { Button, Dialog, Field, Switch, Textarea } from '@/components/ui'

const FIELDS: { value: AgreementField; label: string }[] = [
  { value: 'tags', label: 'Tags' },
  { value: 'description', label: 'Description' },
  { value: 'title', label: 'Title' },
  { value: 'thumbnail', label: 'Thumbnail' },
]

type Preset = { id: string; label: string; hint: string; all?: boolean; fields: AgreementField[]; thumbAlerts: boolean }

const PRESETS: Preset[] = [
  { id: 'tags', label: 'Tags only', hint: 'We change only the tags.', fields: ['tags'], thumbAlerts: false },
  { id: 'tags_desc', label: 'Tags + description', hint: 'We change tags and description.', fields: ['tags', 'description'], thumbAlerts: false },
  {
    id: 'tags_desc_info',
    label: 'Tags + description + thumbnail CTR info',
    hint: 'We change tags and description. For thumbnails we only send CTR information; the creator changes them.',
    fields: ['tags', 'description'],
    thumbAlerts: true,
  },
  { id: 'tags_desc_thumb', label: 'Tags + description + thumbnail', hint: 'We change tags, description and thumbnails.', fields: ['tags', 'description', 'thumbnail'], thumbAlerts: false },
  { id: 'all', label: 'Everything', hint: 'Title, description, tags and thumbnail.', all: true, fields: ['title', 'description', 'tags', 'thumbnail'], thumbAlerts: false },
]

/** Short label of an agreement (missing = everything). */
export function agreementLabel(a?: Agreement | null): string {
  if (!a) return 'Everything'
  const set = new Set(a.fields)
  const p = PRESETS.find((x) => !x.all && x.fields.length === set.size && x.fields.every((f) => set.has(f)) && x.thumbAlerts === a.thumbAlerts)
  if (p) return p.label
  if (!a.fields.length) return a.thumbAlerts ? 'Reports + thumbnail CTR info' : 'Reports only'
  return FIELDS.filter((f) => set.has(f.value)).map((f) => f.label).join(' + ') + (a.thumbAlerts ? ' + thumbnail CTR info' : '')
}

/** Whether the agreement lets the agency change a field. */
export function agreementAllows(a: Agreement | null | undefined, field: AgreementField): boolean {
  return !a || a.fields.includes(field)
}

export function AgreementButton({ creator }: { creator: Creator }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button size="sm" variant="secondary" icon={<Handshake className="size-3.5" />} onClick={() => setOpen(true)}>
        {agreementLabel(creator.agreement)}
      </Button>
      <AgreementDialog creator={creator} open={open} onOpenChange={setOpen} />
    </>
  )
}

export function AgreementDialog({ creator, open, onOpenChange }: { creator: Creator; open: boolean; onOpenChange: (v: boolean) => void }) {
  const qc = useQueryClient()
  const cur = creator.agreement
  const [fields, setFields] = useState<AgreementField[]>(cur?.fields ?? FIELDS.map((f) => f.value))
  const [thumbAlerts, setThumbAlerts] = useState(cur?.thumbAlerts ?? false)
  const [note, setNote] = useState(cur?.note ?? '')
  useEffect(() => {
    if (!open) return
    setFields(creator.agreement?.fields ?? FIELDS.map((f) => f.value))
    setThumbAlerts(creator.agreement?.thumbAlerts ?? false)
    setNote(creator.agreement?.note ?? '')
  }, [open, creator.agreement])

  const everything = fields.length === FIELDS.length
  const save = useMutation({
    mutationFn: () =>
      api.patchCreator(creator.id, {
        agreement: everything && !note.trim() ? { all: true } : { fields, thumbAlerts: fields.includes('thumbnail') ? false : thumbAlerts, note },
      }),
    onSuccess: (c) => {
      qc.setQueryData(['creator', creator.id], c)
      qc.invalidateQueries({ queryKey: ['creator', creator.id] })
      qc.invalidateQueries({ queryKey: ['alerts'] })
      toast.success('Agreement saved', { description: agreementLabel(c.agreement) })
      onOpenChange(false)
    },
    onError: (e: Error) => toast.error('Could not save the agreement', { description: e.message }),
  })
  const toggle = (f: AgreementField) => setFields((x) => (x.includes(f) ? x.filter((y) => y !== f) : [...x, f]))
  const isPreset = (p: Preset) => p.fields.length === fields.length && p.fields.every((f) => fields.includes(f)) && (p.all || p.thumbAlerts === thumbAlerts)

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={`Agreement with ${creator.title}`}
      description="What your agency may change on this channel. ViewForge publishes only these fields, and the CTR alerts follow the agreement."
      footer={
        <>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="brand" loading={save.isPending} onClick={() => save.mutate()}>
            Save
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="grid gap-2 sm:grid-cols-2">
          {PRESETS.map((p) => (
            <button
              key={p.id}
              type="button"
              onClick={() => {
                setFields(p.fields)
                setThumbAlerts(p.thumbAlerts)
              }}
              className={cn(
                'rounded-xl border p-3 text-left transition-colors',
                isPreset(p) ? 'border-accent bg-accent-soft' : 'border-line bg-surface-2 hover:border-line-strong',
              )}
            >
              <div className="text-[13px] font-semibold text-fg">{p.label}</div>
              <div className="mt-0.5 text-[12px] text-fg-3">{p.hint}</div>
            </button>
          ))}
        </div>
        <Field label="Or choose the fields">
          <div className="flex flex-wrap gap-1.5">
            {FIELDS.map((f) => (
              <button
                key={f.value}
                type="button"
                aria-pressed={fields.includes(f.value)}
                onClick={() => toggle(f.value)}
                className={cn(
                  'rounded-full border px-3 py-1 text-[12.5px] font-medium',
                  fields.includes(f.value) ? 'border-accent bg-accent-soft text-fg' : 'border-line text-fg-3 hover:text-fg',
                )}
              >
                {f.label}
              </button>
            ))}
          </div>
        </Field>
        {!fields.includes('thumbnail') && (
          <Switch
            checked={thumbAlerts}
            onChange={setThumbAlerts}
            label="Send thumbnail CTR information to the creator"
            hint="When a thumbnail's click-through rate is low, ViewForge writes a message with the numbers for the creator, who changes the thumbnail."
          />
        )}
        <Field label="Note" hint="Optional: what you agreed, in your words.">
          <Textarea rows={2} value={note} onChange={(e) => setNote(e.target.value)} placeholder="e.g. Monthly: tags and descriptions of new uploads." />
        </Field>
      </div>
    </Dialog>
  )
}
