// Creator invites: make a link that the channel owner opens on their own
// phone or PC, then paste the code that they send back.
import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { ClipboardPaste, Link2, Send } from 'lucide-react'
import { api } from '@/lib/api'
import type { YouTubeInvite } from '@/lib/types'
import { Button, CopyButton, Dialog, Field, Segmented, Select, Textarea } from '@/components/ui'

type Made = { invite: YouTubeInvite; link: string; message: string }

export function InviteDialog({ open, onOpenChange, start = 'create', creatorId: chosen }: { open: boolean; onOpenChange: (v: boolean) => void; start?: 'create' | 'paste'; creatorId?: number }) {
  const qc = useQueryClient()
  const [mode, setMode] = useState<'create' | 'paste'>(start)
  const [creatorId, setCreatorId] = useState('')
  const [lang, setLang] = useState<'el' | 'en'>('el')
  const [made, setMade] = useState<Made | null>(null)
  const [code, setCode] = useState('')
  useEffect(() => {
    if (open) {
      setMode(start)
      setMade(null)
      setCode('')
      if (chosen) setCreatorId(String(chosen))
    }
  }, [open, start, chosen])

  const creators = useQuery({ queryKey: ['creators', { tracked: true }], queryFn: () => api.creators({ tracked: true }), enabled: open, staleTime: 60_000 })
  const create = useMutation({
    mutationFn: () => api.createInvite({ creatorId: creatorId ? Number(creatorId) : undefined, lang }),
    onSuccess: (r) => {
      setMade(r)
      qc.invalidateQueries({ queryKey: ['yt-invites'] })
    },
    onError: (e: Error) => toast.error('Could not make the invite', { description: e.message }),
  })
  const complete = useMutation({
    mutationFn: () => api.completeInvite(code),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ['yt-accounts'] })
      qc.invalidateQueries({ queryKey: ['yt-invites'] })
      if (r.allScopes) {
        toast.success(`Connected “${r.account.channelName}”`, { description: 'Publishing and real data are on.' })
      } else {
        toast.warning(`Connected “${r.account.channelName}”, but not all permissions were allowed`, {
          description: 'Ask the creator to open the invite link again and click “Select all”.',
        })
      }
      onOpenChange(false)
    },
    onError: (e: Error) => toast.error('Could not connect the channel', { description: e.message }),
  })

  const creatorOptions = [
    { value: '', label: 'No creator selected' },
    ...(creators.data ?? []).map((c) => ({ value: String(c.id), label: c.title || c.channelId })),
  ]

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title="Invite a creator to connect their channel"
      description="The creator opens the link on their own phone or PC, signs in with Google and sends you back a code. You do not need their password."
    >
      <div className="space-y-4">
        <Segmented
          value={mode}
          onChange={setMode}
          options={[
            { value: 'create', label: 'Make an invite', icon: <Send className="size-3.5" /> },
            { value: 'paste', label: 'Paste a code', icon: <ClipboardPaste className="size-3.5" /> },
          ]}
        />

        {mode === 'create' && !made && (
          <div className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_auto]">
              <Field label="Creator" hint="Optional: the message greets them by name.">
                <Select value={creatorId} onChange={setCreatorId} options={creatorOptions} ariaLabel="Creator" />
              </Field>
              <Field label="Language of the message">
                <Segmented
                  value={lang}
                  onChange={setLang}
                  options={[
                    { value: 'el', label: 'Ελληνικά' },
                    { value: 'en', label: 'English' },
                  ]}
                />
              </Field>
            </div>
            <Button variant="brand" icon={<Link2 className="size-4" />} loading={create.isPending} onClick={() => create.mutate()}>
              Make the invite link
            </Button>
          </div>
        )}

        {mode === 'create' && made && (
          <div className="space-y-3">
            <Field label="Message to send" right={<CopyButton text={made.message} size="xs" label="Copy message" />}>
              <Textarea value={made.message} readOnly rows={10} className="text-[13px]" aria-label="Invite message" />
            </Field>
            <div className="flex flex-wrap items-center gap-2 text-[12.5px] text-fg-3">
              <CopyButton text={made.link} size="xs" variant="secondary" label="Copy only the link" />
              <span>The link works for 14 days and for one or more channels of this creator.</span>
            </div>
            <p className="rounded-xl border border-line bg-surface-2 p-3 text-[12.5px] text-fg-2">
              Send it with Viber, WhatsApp or e-mail. The creator sends you a code back: it works for a few minutes, so paste it in{' '}
              <button type="button" className="font-medium text-accent hover:underline" onClick={() => setMode('paste')}>
                Paste a code
              </button>{' '}
              when it arrives. While your Google app is in “Testing”, add the creator's Google account as a test user first.
            </p>
          </div>
        )}

        {mode === 'paste' && (
          <form
            className="space-y-3"
            onSubmit={(e) => {
              e.preventDefault()
              if (code.trim()) complete.mutate()
            }}
          >
            <Field label="Code from the creator" hint="Paste everything they sent: the code with the dot in the middle, or the whole page address. Paste it in the studio that made the invite: another studio does not know this code.">
              <Textarea
                autoFocus
                rows={3}
                value={code}
                onChange={(e) => setCode(e.target.value)}
                placeholder="AbC123….4/0Ab…"
                className="font-mono text-[12.5px]"
                aria-label="Code from the creator"
              />
            </Field>
            <Button type="submit" variant="brand" loading={complete.isPending} disabled={!code.trim()}>
              Connect the channel
            </Button>
          </form>
        )}
      </div>
    </Dialog>
  )
}
