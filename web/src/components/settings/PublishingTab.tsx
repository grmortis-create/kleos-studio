// Publishing: Google OAuth client (id + masked secret) with a precise guide,
// connected YouTube channels, connect / disconnect, OAuth result banners.
import { useState } from 'react'
import { useSearchParams } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { ClipboardPaste, EyeOff, Link2, MonitorPlay, Plus, Send, Trash2, Unplug, X } from 'lucide-react'
import { api } from '@/lib/api'
import { ago } from '@/lib/format'
import type { Settings, YouTubeAccount } from '@/lib/types'
import { Avatar, Badge, Button, Card, CopyButton, Dialog, EmptyState, ErrorState, Field, IconButton, Input, Skeleton, Tooltip } from '@/components/ui'
import { SecretInput } from '@/components/aihub/shared'
import { PrepublishDialog } from '@/components/PrepublishDialog'
import { InviteDialog } from './InviteDialog'
import { CloudCard } from './CloudCard'
import { Callout, Code, ExtLink, FormCard, SaveBar, SettingsSection, Steps, useIsAdmin, useSettingsForm } from './shared'

/** Public pages of ViewForge (GitHub Pages, site/ in the repository). */
const SITE = 'https://grmortis-create.github.io/kleos-studio-site'

function Banner() {
  const [params, setParams] = useSearchParams()
  const connected = params.get('connected')
  const error = params.get('error')
  if (!connected && !error) return null
  const dismiss = () => {
    const next = new URLSearchParams(params)
    next.delete('connected')
    next.delete('error')
    setParams(next, { replace: true })
  }
  return (
    <Callout
      tone={connected ? 'success' : 'danger'}
      title={connected ? `Connected “${connected}”` : 'Could not connect the channel'}
      action={
        <IconButton label="Dismiss" size="sm" onClick={dismiss}>
          <X className="size-4" />
        </IconButton>
      }
    >
      {connected ? 'The studio can now publish titles, descriptions, tags and thumbnails to this channel after your review.' : error}
    </Callout>
  )
}

function Accounts({ canConnect }: { canConnect: boolean }) {
  const admin = useIsAdmin()
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['yt-accounts'], queryFn: api.ytAccounts })
  const [confirm, setConfirm] = useState<YouTubeAccount | null>(null)
  const [prepublish, setPrepublish] = useState(false)
  const [invite, setInvite] = useState<null | 'create' | 'paste'>(null)
  const invites = useQuery({ queryKey: ['yt-invites'], queryFn: api.ytInvites })
  const delInvite = useMutation({
    mutationFn: (id: string) => api.deleteInvite(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['yt-invites'] }),
  })
  const openInvites = (invites.data ?? []).filter((i) => !i.usedAt && new Date(i.expiresAt).getTime() > Date.now())
  const del = useMutation({
    mutationFn: (id: number) => api.ytDisconnect(id),
    onSuccess: () => {
      toast.success(`Disconnected ${confirm?.channelName ?? 'the channel'}`)
      setConfirm(null)
      qc.invalidateQueries({ queryKey: ['yt-accounts'] })
    },
    onError: (e: Error) => toast.error('Could not disconnect', { description: e.message }),
  })
  const list = q.data ?? []
  const connectBtn = (
    <Button variant="brand" icon={<Plus className="size-4" />} disabled={!canConnect} onClick={() => (window.location.href = api.ytConnectUrl())}>
      Connect a YouTube channel
    </Button>
  )
  return (
    <Card>
      <div className="flex items-center justify-between gap-3 border-b border-line px-5 py-4">
        <div>
          <div className="text-[14px] font-semibold text-fg">Connected channels</div>
          <div className="text-[12.5px] text-fg-3">
            The channel owner signs in with Google once. ViewForge can then publish fixes, change the visibility (unlisted → public, schedule), and it reads
            the channel's real data (impressions, click-through rate, views, watch time) every day.
          </div>
        </div>
        <div className="flex shrink-0 flex-wrap items-center justify-end gap-2">
          {list.length > 0 && (
            <Button variant="secondary" icon={<EyeOff className="size-4" />} onClick={() => setPrepublish(true)}>
              Unlisted and scheduled videos
            </Button>
          )}
          <Tooltip content={canConnect ? 'The creator connects from their own phone or PC' : 'Save the OAuth client id and secret first.'}>
            <span>
              <Button variant="secondary" icon={<Send className="size-4" />} disabled={!canConnect} onClick={() => setInvite('create')}>
                Invite a creator
              </Button>
            </span>
          </Tooltip>
          {canConnect ? connectBtn : <Tooltip content="Save the OAuth client id and secret first.">{<span>{connectBtn}</span>}</Tooltip>}
        </div>
      </div>
      {q.isLoading ? (
        <div className="space-y-2 p-5">
          <Skeleton className="h-12" />
          <Skeleton className="h-12" />
        </div>
      ) : q.error ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : list.length === 0 ? (
        <EmptyState
          className="py-10"
          icon={<MonitorPlay />}
          title="No channel connected"
          description="Connect a channel to publish approved titles, descriptions, tags and thumbnails straight to YouTube."
        />
      ) : (
        <ul className="divide-y divide-[var(--line)]">
          {list.map((a) => (
            <li key={a.id} className="flex items-center gap-3 px-5 py-3">
              <Avatar name={a.channelName || a.channelId} size={36} />
              <div className="min-w-0 flex-1">
                <div className="truncate text-[13.5px] font-medium text-fg">{a.channelName || a.channelId}</div>
                <div className="truncate text-[12px] text-fg-3">
                  {a.email ? `${a.email} · ` : ''}connected {ago(a.connectedAt)} · <span className="font-mono">{a.channelId}</span>
                </div>
              </div>
              {signInLost(a.syncError) ? (
                // the Google sign-in expired or was removed: ViewForge cannot publish or read this channel until it connects again
                <Tooltip content={`Google refused the saved sign-in: ${a.syncError}. Connect the channel again (the same Google account).`}>
                  <span>
                    <Button size="xs" variant="brand" disabled={!canConnect} onClick={() => (window.location.href = api.ytConnectUrl())}>
                      Sign in again
                    </Button>
                  </span>
                </Tooltip>
              ) : (
                <Badge tone="good">Can publish</Badge>
              )}
              {signInLost(a.syncError) ? null : a.scopes.includes('yt-analytics.readonly') ? (
                <Tooltip content={a.syncError ? `Last sync: ${a.syncError}` : a.syncedAt ? `Analytics synced ${ago(a.syncedAt)}` : 'The first analytics sync runs now'}>
                  <span>
                    <Badge tone={a.syncError ? 'warning' : 'good'}>{a.syncError ? 'Analytics: check' : 'Real data'}</Badge>
                  </span>
                </Tooltip>
              ) : (
                <Tooltip content="Connected before ViewForge asked for analytics. Connect it again (same button) to read impressions, click-through rate and watch time.">
                  <span>
                    <Button size="xs" variant="secondary" disabled={!canConnect} onClick={() => (window.location.href = api.ytConnectUrl())}>
                      Add real data
                    </Button>
                  </span>
                </Tooltip>
              )}
              <Tooltip content={admin ? 'Disconnect' : 'Only admins can disconnect'}>
                <span>
                  <IconButton label={`Disconnect ${a.channelName}`} disabled={!admin} onClick={() => setConfirm(a)}>
                    <Unplug className="size-4" />
                  </IconButton>
                </span>
              </Tooltip>
            </li>
          ))}
        </ul>
      )}
      <Dialog
        open={!!confirm}
        onOpenChange={(v) => !v && setConfirm(null)}
        size="sm"
        title="Disconnect this channel?"
        description={`The studio will no longer be able to publish to “${confirm?.channelName ?? ''}”. Audits keep working; you can reconnect any time.`}
        footer={
          <>
            <Button variant="ghost" onClick={() => setConfirm(null)}>
              Cancel
            </Button>
            <Button variant="danger" loading={del.isPending} onClick={() => confirm && del.mutate(confirm.id)}>
              Disconnect
            </Button>
          </>
        }
      >
        <p className="text-[13px] text-fg-2">Stored Google tokens for this channel are deleted from the studio.</p>
      </Dialog>
      {openInvites.length > 0 && (
        <div className="border-t border-line px-5 py-3">
          <div className="mb-2 flex items-center justify-between gap-2">
            <span className="text-[12px] font-semibold tracking-[0.06em] text-fg-3 uppercase">Waiting for a code</span>
            <Button size="xs" variant="secondary" icon={<ClipboardPaste className="size-3.5" />} onClick={() => setInvite('paste')}>
              Paste a code
            </Button>
          </div>
          <ul className="space-y-1">
            {openInvites.map((i) => (
              <li key={i.id} className="flex items-center gap-2 text-[12.5px] text-fg-2">
                <Send className="size-3.5 shrink-0 text-fg-3" />
                <span className="min-w-0 flex-1 truncate">
                  {i.creatorName || 'Invite'} · sent {ago(i.createdAt)} · {i.lang === 'en' ? 'English' : 'Ελληνικά'}
                </span>
                {i.link && <CopyButton text={i.link} size="xs" label="Copy link" />}
                {i.message && <CopyButton text={i.message} size="xs" variant="ghost" label="Copy message" />}
                <IconButton label="Cancel this invite" size="sm" onClick={() => delInvite.mutate(i.id)}>
                  <Trash2 className="size-3.5" />
                </IconButton>
              </li>
            ))}
          </ul>
        </div>
      )}
      <PrepublishDialog open={prepublish} onOpenChange={setPrepublish} initialTab="channel" />
      <InviteDialog open={invite !== null} onOpenChange={(v) => !v && setInvite(null)} start={invite ?? 'create'} />
    </Card>
  )
}

// The Google sign-in of a channel no longer works (expired, removed in the Google account, or a test app's 7-day limit):
// the analytics sync reports it. Such a channel must connect again before ViewForge can publish or read it.
function signInLost(err?: string): boolean {
  return !!err && /sign-in|invalid_grant|revoked|reconnect|token missing|expired/i.test(err)
}

export function PublishingTab() {
  const f = useSettingsForm(['googleClientId'] as const)
  const admin = useIsAdmin()
  const sys = useQuery({ queryKey: ['system'], queryFn: api.system, staleTime: 30_000 })
  const [secret, setSecret] = useState('')
  const [removeSecret, setRemoveSecret] = useState(false)
  if (!f.draft || !f.settings) return <Skeleton className="h-[620px]" />
  const s = f.settings
  const hasSecret = !!s.googleClientSecret
  const base = (sys.data?.baseUrl || window.location.origin).replace(/\/$/, '')
  const redirect = `${base}/api/youtube/oauth/callback`
  const here = `${window.location.origin}/api/youtube/oauth/callback`
  const inviteUri = s.youtubeInviteUrl || SITE + '/connect.html'
  const dirty = f.dirty || secret.trim() !== '' || removeSecret

  const save = async () => {
    const extra: Partial<Settings> = {}
    if (removeSecret) extra.googleClientSecret = '-'
    else if (secret.trim()) extra.googleClientSecret = secret.trim()
    if (await f.save(extra, 'OAuth client saved')) {
      setSecret('')
      setRemoveSecret(false)
    }
  }

  return (
    <div className="space-y-8">
      <Banner />
      <SettingsSection
        title="Google OAuth client"
        description={
          <>
            <p>Publishing changes to YouTube needs the channel owner's permission. Google grants it through your own OAuth client - free, created once.</p>
            <p>Audits never need it; only “Publish to YouTube” does.</p>
          </>
        }
      >
        <FormCard>
          <div className="flex items-center justify-between gap-3">
            <span className="text-[13px] text-fg-2">{s.hasGoogleOAuth ? 'OAuth client configured.' : 'Not configured yet.'}</span>
            {s.hasGoogleOAuth ? <Badge tone="good">Ready</Badge> : <Badge tone="warning">Needed to publish</Badge>}
          </div>
          <Field label="Client ID">
            <Input
              value={f.draft.googleClientId}
              onChange={(e) => f.set({ googleClientId: e.target.value.trim() })}
              placeholder="1234567890-abc….apps.googleusercontent.com"
              spellCheck={false}
              className="font-mono text-[13px]"
              disabled={!admin}
            />
          </Field>
          <Field
            label="Client secret"
            hint={hasSecret ? 'Leave empty to keep the saved secret.' : 'Starts with “GOCSPX-”.'}
            right={
              hasSecret && !removeSecret ? (
                <button
                  type="button"
                  className="text-[12px] font-medium text-fg-3 hover:text-critical-text disabled:opacity-50"
                  disabled={!admin}
                  onClick={(e) => {
                    e.preventDefault()
                    setRemoveSecret(true)
                    setSecret('')
                  }}
                >
                  Remove secret
                </button>
              ) : undefined
            }
          >
            <SecretInput
              value={secret}
              onChange={(v) => {
                setSecret(v)
                setRemoveSecret(false)
              }}
              storedHint={hasSecret ? s.googleClientSecret : undefined}
              removing={removeSecret}
              onUndoRemove={() => setRemoveSecret(false)}
              placeholder="GOCSPX-…"
              disabled={!admin}
              ariaLabel="Google OAuth client secret"
            />
          </Field>

          <div className="rounded-xl border border-line bg-surface-2 p-4">
            <div className="mb-3 text-[12.5px] font-semibold text-fg">Create the OAuth client</div>
            <Steps
              items={[
                <>
                  In the <ExtLink href="https://console.cloud.google.com/apis/library/youtube.googleapis.com">Google Cloud console</ExtLink> pick your
                  project and enable three APIs: <b className="text-fg">YouTube Data API v3</b>,{' '}
                  <ExtLink href="https://console.cloud.google.com/apis/library/youtubeanalytics.googleapis.com">YouTube Analytics API</ExtLink> and{' '}
                  <ExtLink href="https://console.cloud.google.com/apis/library/youtubereporting.googleapis.com">YouTube Reporting API</ExtLink>.
                </>,
                <>
                  Open <ExtLink href="https://console.cloud.google.com/auth/branding">Google Auth Platform</ExtLink> (OAuth consent screen): app name,
                  support e-mail, audience <b className="text-fg">External</b>.
                </>,
                <>
                  On the <ExtLink href="https://console.cloud.google.com/auth/branding">Branding</ExtLink> page fill in the two public pages of
                  ViewForge, add the authorized domain and save (do not upload a logo: a logo needs a full Google review):
                  <div className="mt-2 space-y-1.5">
                    {[
                      ['Application home page', SITE + '/'],
                      ['Application privacy policy link', SITE + '/privacy.html'],
                      ['Authorized domain', 'grmortis-create.github.io'],
                    ].map(([label, value]) => (
                      <div key={label} className="flex items-center gap-2 rounded-lg border border-line bg-surface px-3 py-1.5">
                        <span className="w-48 shrink-0 text-[12px] text-fg-3">{label}</span>
                        <code className="min-w-0 flex-1 truncate font-mono text-[12px] text-fg">{value}</code>
                        <CopyButton text={value} size="xs" variant="ghost" />
                      </div>
                    ))}
                  </div>
                </>,
                <>
                  Under <b className="text-fg">Audience</b> click <b className="text-fg">Publish app</b> (“In production”). In “Testing” Google ends
                  every sign-in after 7 days and only test users can sign in. An unverified app shows a warning screen and allows up to 100 users -
                  enough for an agency; Google verification removes both.
                </>,
                <>
                  Go to <ExtLink href="https://console.cloud.google.com/auth/clients">Clients</ExtLink> → Create client → type{' '}
                  <b className="text-fg">Web application</b> (or Desktop app) and add this <b className="text-fg">authorized redirect URI</b>:
                  <div className="mt-2 flex items-center gap-2 rounded-lg border border-line bg-surface px-3 py-2">
                    <Link2 className="size-3.5 shrink-0 text-fg-3" />
                    <code className="min-w-0 flex-1 truncate font-mono text-[12px] text-fg">{redirect}</code>
                    <CopyButton text={redirect} size="xs" />
                  </div>
                  <div className="mt-2 text-[12px] text-fg-3">
                    For <b className="text-fg-2">creator invites</b> (the creator connects from their own phone or PC), add this second URI too:
                    <div className="mt-1 flex items-center gap-2 rounded-lg border border-line bg-surface px-3 py-2">
                      <Send className="size-3.5 shrink-0 text-fg-3" />
                      <code className="min-w-0 flex-1 truncate font-mono text-[12px] text-fg">{inviteUri}</code>
                      <CopyButton text={inviteUri} size="xs" />
                    </div>
                  </div>
                  {here !== redirect && (
                    <div className="mt-2 text-[12px] text-fg-3">
                      You opened the studio at a different address - add this one too:
                      <div className="mt-1 flex items-center gap-2 rounded-lg border border-dashed border-line px-3 py-1.5">
                        <code className="min-w-0 flex-1 truncate font-mono text-fg-2">{here}</code>
                        <CopyButton text={here} size="xs" variant="ghost" />
                      </div>
                    </div>
                  )}
                </>,
                <>
                  Copy the <b className="text-fg">Client ID</b> and <b className="text-fg">Client secret</b> above and save, then click{' '}
                  <b className="text-fg">Connect a YouTube channel</b>.
                </>,
              ]}
            />
            <p className="mt-3 text-[12px] text-fg-3">
              Scopes requested: <Code>youtube.force-ssl</Code> (full management: metadata, thumbnails, visibility), <Code>yt-analytics.readonly</Code> and{' '}
              <Code>youtube.readonly</Code> (read the channel's real performance). Google shows an “unverified app” warning until the app is verified -
              the channel owner clicks Advanced → Continue.
            </p>
          </div>
        </FormCard>
      </SettingsSection>

      <SettingsSection
        title="Channels"
        description={<p>Each creator who wants one-click publishing connects their channel once. Tokens are stored encrypted on this PC.</p>}
      >
        <Accounts canConnect={s.hasGoogleOAuth} />
      </SettingsSection>

      <SaveBar
        dirty={dirty}
        saving={f.saving}
        onReset={() => {
          f.reset()
          setSecret('')
          setRemoveSecret(false)
        }}
        onSave={save}
      />
      <CloudCard />
    </div>
  )
}
