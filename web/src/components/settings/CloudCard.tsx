// The online service of the private links: its address and upload token.
import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { ago } from '@/lib/format'
import type { ChannelLink, Settings } from '@/lib/types'
import { Badge, Button, Card, CopyButton, Field, Input, Skeleton } from '@/components/ui'
import { messageFor } from '@/components/creator/LinkDialog'
import { SecretInput } from '@/components/aihub/shared'
import { FormCard, SaveBar, SettingsSection, useIsAdmin, useSettingsForm } from './shared'

function LinkRow({ row }: { row: ChannelLink }) {
  const qc = useQueryClient()
  const make = useMutation({
    mutationFn: () => api.publishCreatorLink(row.creatorId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['channel-links'] })
      toast.success(`The page of ${row.title} is online`)
    },
    onError: (e: Error) => toast.error('Could not make the link', { description: e.message }),
  })
  return (
    <li className="space-y-1.5 px-4 py-3">
      <div className="flex flex-wrap items-center gap-2">
        <span className="min-w-0 flex-1 truncate text-[13.5px] font-medium text-fg">{row.channelName || row.title}</span>
        {row.url ? (
          <>
            <CopyButton text={row.url} size="xs" label="Copy link" />
            <CopyButton text={messageFor(row, row.url)} size="xs" variant="ghost" label="Copy message" />
            <Button size="xs" variant="ghost" loading={make.isPending} onClick={() => make.mutate()}>
              Update now
            </Button>
          </>
        ) : (
          <Button size="xs" variant="secondary" loading={make.isPending} onClick={() => make.mutate()}>
            Make the link
          </Button>
        )}
      </div>
      {row.url && <div className="break-all font-mono text-[11.5px] text-fg-3">{row.url}</div>}
      <div className="text-[11.5px] text-fg-3">
        {row.publishedAt ? `Last update: ${ago(row.publishedAt)}. ` : row.url ? 'Not online now. ' : ''}
        {row.error && <span className="text-critical-text">{row.error}</span>}
      </div>
    </li>
  )
}

/** Each connected channel with its own link. */
function ChannelLinks() {
  const q = useQuery({ queryKey: ['channel-links'], queryFn: api.channelLinks })
  const rows = q.data ?? []
  if (!rows.length) return <p className="text-[13px] text-fg-3">Connect a channel first. Each connected channel gets its own link here.</p>
  return (
    <Card>
      <ul className="divide-y divide-[var(--line)]">
        {rows.map((r) => (
          <LinkRow key={r.creatorId} row={r} />
        ))}
      </ul>
    </Card>
  )
}

export function CloudCard() {
  const f = useSettingsForm(['cloudUrl'] as const)
  const admin = useIsAdmin()
  const qc = useQueryClient()
  const [token, setToken] = useState('')
  const [code, setCode] = useState('')
  const useCode = useMutation({
    mutationFn: () => api.cloudSetup(code.trim()),
    onSuccess: (st) => {
      qc.setQueryData(['settings'], st)
      setCode('')
      toast.success('This PC is connected to the online service')
    },
    onError: (e: Error) => toast.error('Could not use the code', { description: e.message }),
  })
  const copyCode = useMutation({
    mutationFn: api.cloudSetupCode,
    onSuccess: async (r) => {
      await navigator.clipboard.writeText(r.code)
      toast.success('Setup code copied', { description: 'Send it only to your partner. It lets a PC upload pages to your online service.' })
    },
    onError: (e: Error) => toast.error('Could not copy the code', { description: e.message }),
  })
  const check = useMutation({
    mutationFn: api.cloudCheck,
    onSuccess: () => toast.success('The online service answers'),
    onError: (e: Error) => toast.error('The online service does not answer', { description: e.message }),
  })
  if (!f.draft || !f.settings) return <Skeleton className="h-52" />
  const s = f.settings
  const dirty = f.dirty || token.trim() !== ''
  const save = async () => {
    const extra: Partial<Settings> = {}
    if (token.trim()) extra.cloudToken = token.trim()
    if (await f.save(extra, 'Saved')) setToken('')
  }
  return (
    <SettingsSection
      title="Private links for creators"
      description={<p>The creator app online: each creator gets a private link that works on any phone or PC. Only encrypted pages leave this PC.</p>}
    >
      <FormCard>
        <div className="flex items-center justify-between gap-3">
          <span className="text-[13px] text-fg-2">{s.hasCloudToken && s.cloudUrl ? 'The online service is set up.' : 'Not set up on this PC.'}</span>
          {s.hasCloudToken && s.cloudUrl ? <Badge tone="good">Ready</Badge> : <Badge tone="neutral">Optional</Badge>}
        </div>
        {!(s.hasCloudToken && s.cloudUrl) && (
          <div className="space-y-2 rounded-xl border border-line bg-surface-2 p-3.5">
            <div className="text-[12.5px] font-semibold text-fg">Connect with a setup code</div>
            <p className="text-[12.5px] text-fg-3">Your partner copies the code on their PC: Settings → Publishing → Copy setup code for another PC. Paste it here.</p>
            <div className="flex gap-2">
              <Input value={code} onChange={(e) => setCode(e.target.value)} placeholder="vf1.…" spellCheck={false} className="font-mono text-[13px]" disabled={!admin} />
              <Button variant="brand" loading={useCode.isPending} disabled={!admin || !code.trim()} onClick={() => useCode.mutate()}>
                Connect
              </Button>
            </div>
          </div>
        )}
        <Field label="Address of the service">
          <Input
            value={f.draft.cloudUrl}
            onChange={(e) => f.set({ cloudUrl: e.target.value.trim() })}
            placeholder="https://viewforge.your-name.workers.dev"
            spellCheck={false}
            className="font-mono text-[13px]"
            disabled={!admin}
          />
        </Field>
        <Field label="Upload token" hint={s.hasCloudToken ? 'Leave empty to keep the saved token.' : 'The UPLOAD_TOKEN secret of the service.'}>
          <SecretInput value={token} onChange={setToken} storedHint={s.hasCloudToken ? s.cloudToken : undefined} placeholder="Paste the token" disabled={!admin} ariaLabel="Upload token" />
        </Field>
        <div className="flex flex-wrap gap-2">
          <Button size="sm" variant="secondary" loading={check.isPending} disabled={!s.hasCloudToken || dirty} onClick={() => check.mutate()}>
            Test the connection
          </Button>
          {s.hasCloudToken && s.cloudUrl && (
            <Button size="sm" variant="secondary" loading={copyCode.isPending} disabled={!admin} onClick={() => copyCode.mutate()}>
              Copy setup code for another PC
            </Button>
          )}
        </div>
        <SaveBar dirty={dirty} saving={f.saving} onSave={save} onReset={() => { f.reset(); setToken('') }} />
      </FormCard>
      {s.hasCloudToken && s.cloudUrl && (
        <div className="mt-4">
          <ChannelLinks />
        </div>
      )}
    </SettingsSection>
  )
}
