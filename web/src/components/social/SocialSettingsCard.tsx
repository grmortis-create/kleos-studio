// Settings → Social: the developer apps (Instagram Login, Facebook Login for
// Business Discovery, TikTok Login Kit), the HTTPS OAuth relay and the
// agency's look-up account. Self-contained: it saves its own fields.
import { useEffect, useState, type ReactNode } from 'react'
import { useSearchParams } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Link2, Plug, Search, Unplug, X } from 'lucide-react'
import { ago, date } from '@/lib/format'
import { socialApi, type SettingsWithSocial, type SocialAppStatus, type SocialSettings } from '@/lib/social'
import { Badge, Button, Card, CardBody, CardHeader, CopyButton, Field, IconButton, Input } from '@/components/ui'
import { SecretInput } from '@/components/aihub/shared'
import { Callout, Code, ExtLink, Steps, useIsAdmin, useSettings } from '@/components/settings/shared'
import { PlatformIcon } from './shared'

type SecretKey = 'instagramAppSecret' | 'facebookAppSecret' | 'tiktokClientSecret'

function UriRow({ uri, label }: { uri: string; label?: ReactNode }) {
  return (
    <div className="mt-2">
      {label && <div className="mb-1 text-[11.5px] text-fg-3">{label}</div>}
      <div className="flex items-center gap-2 rounded-lg border border-line bg-surface px-3 py-2">
        <Link2 className="size-3.5 shrink-0 text-fg-3" />
        <code className="min-w-0 flex-1 truncate font-mono text-[12px] text-fg">{uri}</code>
        <CopyButton text={uri} size="xs" />
      </div>
    </div>
  )
}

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
      title={connected ? `Connected ${connected} for profile look-ups` : 'Could not connect'}
      action={
        <IconButton label="Dismiss" size="sm" onClick={dismiss}>
          <X className="size-4" />
        </IconButton>
      }
    >
      {connected ? 'ViewForge can now read public Instagram Business and Creator accounts by username (Social tab → Look up).' : error}
    </Callout>
  )
}

function SecretField({
  label,
  k,
  stored,
  value,
  onChange,
  removing,
  setRemoving,
  disabled,
}: {
  label: string
  k: SecretKey
  stored?: string
  value: string
  onChange: (v: string) => void
  removing: boolean
  setRemoving: (v: boolean) => void
  disabled: boolean
}) {
  return (
    <Field
      label={label}
      hint={stored ? 'Leave empty to keep the saved secret.' : undefined}
      right={
        stored && !removing ? (
          <button
            type="button"
            className="text-[12px] font-medium text-fg-3 hover:text-critical-text disabled:opacity-50"
            disabled={disabled}
            onClick={(e) => {
              e.preventDefault()
              setRemoving(true)
              onChange('')
            }}
          >
            Remove
          </button>
        ) : undefined
      }
    >
      <SecretInput
        value={value}
        onChange={(v) => {
          onChange(v)
          setRemoving(false)
        }}
        storedHint={stored || undefined}
        removing={removing}
        onUndoRemove={() => setRemoving(false)}
        placeholder="Paste the secret"
        disabled={disabled}
        ariaLabel={`${label} (${k})`}
      />
    </Field>
  )
}

function AppStatus({ st }: { st?: SocialAppStatus }) {
  if (!st) return null
  return (
    <div className="rounded-xl border border-line bg-surface-2 p-3 text-[12.5px] text-fg-3">
      <div className="font-medium text-fg-2">Redirect URI to register in the app</div>
      <UriRow uri={st.redirectUri} />
      {st.viaRelay && <UriRow uri={st.callback} label="The relay forwards to this local callback (do not register it in Meta)" />}
      {st.note && <p className="mt-2 text-[color-mix(in_oklab,var(--warning),var(--fg)_25%)]">{st.note}</p>}
    </div>
  )
}

export function SocialSettingsCard() {
  const admin = useIsAdmin()
  const qc = useQueryClient()
  const s = useSettings()
  const st = useQuery({ queryKey: ['social-status'], queryFn: socialApi.status, staleTime: 15_000 })
  const set = s.data as SettingsWithSocial | undefined
  const [ids, setIds] = useState({ instagramAppId: '', facebookAppId: '', tiktokClientKey: '', socialRedirectUrl: '' })
  const [secrets, setSecrets] = useState<Record<SecretKey, string>>({ instagramAppSecret: '', facebookAppSecret: '', tiktokClientSecret: '' })
  const [removing, setRemoving] = useState<Record<SecretKey, boolean>>({ instagramAppSecret: false, facebookAppSecret: false, tiktokClientSecret: false })

  useEffect(() => {
    if (!set) return
    setIds({
      instagramAppId: set.instagramAppId ?? '',
      facebookAppId: set.facebookAppId ?? '',
      tiktokClientKey: set.tiktokClientKey ?? '',
      socialRedirectUrl: set.socialRedirectUrl ?? '',
    })
  }, [set?.instagramAppId, set?.facebookAppId, set?.tiktokClientKey, set?.socialRedirectUrl]) // eslint-disable-line react-hooks/exhaustive-deps

  const dirtyIds =
    !!set &&
    (ids.instagramAppId !== (set.instagramAppId ?? '') ||
      ids.facebookAppId !== (set.facebookAppId ?? '') ||
      ids.tiktokClientKey !== (set.tiktokClientKey ?? '') ||
      ids.socialRedirectUrl !== (set.socialRedirectUrl ?? ''))
  const dirty = dirtyIds || Object.values(secrets).some((v) => v.trim()) || Object.values(removing).some(Boolean)
  const relayInvalid = ids.socialRedirectUrl.trim() !== '' && !/^https:\/\/[^\s/]+\.[^\s]+/i.test(ids.socialRedirectUrl.trim())

  const save = useMutation({
    mutationFn: () => {
      const patch: Partial<SocialSettings> = { ...ids }
      for (const k of Object.keys(secrets) as SecretKey[]) {
        if (removing[k]) patch[k] = '-'
        else if (secrets[k].trim()) patch[k] = secrets[k].trim()
      }
      return socialApi.saveSettings(patch)
    },
    onSuccess: (next) => {
      qc.setQueryData(['settings'], next)
      qc.invalidateQueries({ queryKey: ['social-status'] })
      qc.invalidateQueries({ queryKey: ['creator-social'] })
      setSecrets({ instagramAppSecret: '', facebookAppSecret: '', tiktokClientSecret: '' })
      setRemoving({ instagramAppSecret: false, facebookAppSecret: false, tiktokClientSecret: false })
      toast.success('Social apps saved')
    },
    onError: (e: Error) => toast.error('Could not save', { description: e.message }),
  })

  const disconnect = useMutation({
    mutationFn: socialApi.disconnectDiscovery,
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['social-status'] })
      toast.success('Look-up account disconnected')
    },
    onError: (e: Error) => toast.error('Could not disconnect', { description: e.message }),
  })

  const status = st.data
  const disc = status?.discovery
  const back = `${window.location.pathname}${window.location.search.replace(/[?&](connected|error)=[^&]*/g, '')}`
  const secretProps = (k: SecretKey, label: string, stored?: string) => ({
    label,
    k,
    stored,
    value: secrets[k],
    onChange: (v: string) => setSecrets((cur) => ({ ...cur, [k]: v })),
    removing: removing[k],
    setRemoving: (v: boolean) => setRemoving((cur) => ({ ...cur, [k]: v })),
    disabled: !admin,
  })

  return (
    <div className="space-y-4">
      <Banner />
      <Card>
        <CardHeader
          title="Instagram & TikTok apps"
          subtitle="Your own developer apps let creators connect their accounts. Imports and manual entry work without them. Full guide: docs/SOCIAL.md in the ViewForge folder."
          icon={<Plug className="size-4" />}
          actions={
            <Button variant="primary" size="sm" disabled={!dirty || !admin || relayInvalid} loading={save.isPending} onClick={() => save.mutate()}>
              Save
            </Button>
          }
        />
        <CardBody className="space-y-6">
          {/* relay */}
          <section className="space-y-2">
            <Field
              label="OAuth relay URL (HTTPS)"
              error={relayInvalid ? 'Must be an https:// address' : undefined}
              hint="Meta only redirects to HTTPS pages. Host docs/oauth-relay/index.html for free on GitHub Pages or Cloudflare Pages and paste its address. Leave empty to use the studio's own callback (may be refused by Meta)."
            >
              <Input
                value={ids.socialRedirectUrl}
                onChange={(e) => setIds((c) => ({ ...c, socialRedirectUrl: e.target.value }))}
                placeholder="https://your-name.github.io/kleos-relay/"
                spellCheck={false}
                className="font-mono text-[13px]"
                disabled={!admin}
              />
            </Field>
            <p className="text-[12px] text-fg-3">
              The relay is a static page with no dependencies: it only forwards the sign-in to <Code>127.0.0.1</Code> or <Code>localhost</Code> on this
              computer, and ViewForge checks the signed state.
            </p>
          </section>

          {/* Instagram */}
          <section className="space-y-3 border-t border-line pt-5">
            <div className="flex items-center gap-2">
              <PlatformIcon platform="instagram" />
              <span className="text-[13.5px] font-semibold text-fg">Instagram API with Instagram Login</span>
              {set?.hasInstagramApp ? <Badge tone="good">Ready</Badge> : <Badge tone="warning">Not set up</Badge>}
            </div>
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
              <Field label="Instagram app ID" hint="Instagram → API setup with Instagram login (not the Facebook app id)">
                <Input value={ids.instagramAppId} onChange={(e) => setIds((c) => ({ ...c, instagramAppId: e.target.value.trim() }))} spellCheck={false} className="font-mono text-[13px]" disabled={!admin} />
              </Field>
              <SecretField {...secretProps('instagramAppSecret', 'Instagram app secret', set?.instagramAppSecret)} />
            </div>
            <AppStatus st={status?.instagram} />
            <Steps
              items={[
                <>
                  <ExtLink href="https://developers.facebook.com/apps">Meta for Developers</ExtLink> → Create app → use case <b className="text-fg">Manage messaging &amp; content on Instagram</b> → Business.
                </>,
                <>
                  Instagram → <b className="text-fg">API setup with Instagram login</b>: copy the app ID and secret above; add the redirect URI shown above under Business login settings.
                </>,
                <>
                  Permissions: <Code>instagram_business_basic</Code>, <Code>instagram_business_manage_insights</Code>.
                </>,
                <>
                  App roles → <b className="text-fg">Instagram testers</b>: add each creator; they accept in the Instagram app (Settings → Website permissions → Apps and websites →
                  Tester invites). Others need App Review + Business Verification.
                </>,
              ]}
            />
          </section>

          {/* Facebook / Business Discovery */}
          <section className="space-y-3 border-t border-line pt-5">
            <div className="flex items-center gap-2">
              <Search className="size-4 text-fg-3" />
              <span className="text-[13.5px] font-semibold text-fg">Profile look-ups (Business Discovery)</span>
              {disc?.connected ? <Badge tone="good">Connected</Badge> : set?.hasFacebookApp ? <Badge tone="accent">App ready</Badge> : <Badge tone="warning">Not set up</Badge>}
            </div>
            <p className="text-[12.5px] text-fg-3">
              Reads public Instagram Business and Creator accounts of leads by username through the agency's own Instagram professional account (linked to a Facebook
              Page). Facebook Login app with <Code>instagram_basic</Code>, <Code>instagram_manage_insights</Code>, <Code>pages_show_list</Code>,{' '}
              <Code>pages_read_engagement</Code>.
            </p>
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
              <Field label="Facebook app ID">
                <Input value={ids.facebookAppId} onChange={(e) => setIds((c) => ({ ...c, facebookAppId: e.target.value.trim() }))} spellCheck={false} className="font-mono text-[13px]" disabled={!admin} />
              </Field>
              <SecretField {...secretProps('facebookAppSecret', 'Facebook app secret', set?.facebookAppSecret)} />
            </div>
            <AppStatus st={disc?.app} />
            {disc?.connected && disc.account ? (
              <div className="flex items-center gap-3 rounded-xl border border-line px-4 py-3">
                <PlatformIcon platform="instagram" />
                <div className="min-w-0 flex-1">
                  <div className="text-[13.5px] font-medium text-fg">@{disc.account.igUsername}</div>
                  <div className="text-[12px] text-fg-3">
                    Page {disc.account.pageName} · connected {ago(disc.account.connectedAt)}
                    {disc.account.expiresAt ? ` · token valid until ${date(disc.account.expiresAt)} (connect again then)` : ''}
                  </div>
                </div>
                <Button size="sm" variant="ghost" icon={<Plug className="size-3.5" />} disabled={!admin || !set?.hasFacebookApp} onClick={() => (window.location.href = socialApi.connectUrl('facebook', undefined, back))}>
                  Reconnect
                </Button>
                <IconButton label="Disconnect" disabled={!admin} onClick={() => disconnect.mutate()}>
                  <Unplug className="size-4" />
                </IconButton>
              </div>
            ) : (
              <Button variant="secondary" size="sm" icon={<Plug className="size-3.5" />} disabled={!admin || !set?.hasFacebookApp || dirty} onClick={() => (window.location.href = socialApi.connectUrl('facebook', undefined, back))}>
                Connect the look-up account
              </Button>
            )}
          </section>

          {/* TikTok */}
          <section className="space-y-3 border-t border-line pt-5">
            <div className="flex items-center gap-2">
              <PlatformIcon platform="tiktok" />
              <span className="text-[13.5px] font-semibold text-fg">TikTok Login Kit (desktop)</span>
              {set?.hasTiktokApp ? <Badge tone="good">Ready</Badge> : <Badge tone="warning">Not set up</Badge>}
            </div>
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
              <Field label="Client key">
                <Input value={ids.tiktokClientKey} onChange={(e) => setIds((c) => ({ ...c, tiktokClientKey: e.target.value.trim() }))} spellCheck={false} className="font-mono text-[13px]" disabled={!admin} />
              </Field>
              <SecretField {...secretProps('tiktokClientSecret', 'Client secret', set?.tiktokClientSecret)} />
            </div>
            <AppStatus st={status?.tiktok} />
            <Steps
              items={[
                <>
                  <ExtLink href="https://developers.tiktok.com/apps">TikTok for Developers</ExtLink> → Create app → platform <b className="text-fg">Desktop</b>.
                </>,
                <>
                  Add <b className="text-fg">Login Kit</b> with <Code>user.info.basic</Code>, <Code>user.info.profile</Code>, <Code>user.info.stats</Code>, <Code>video.list</Code>; add the redirect
                  URI above (a wildcard port <Code>http://127.0.0.1:*/api/social/oauth/tiktok/callback</Code> also works).
                </>,
                <>
                  Sandbox: add up to 10 target accounts (no review). Production needs a verified website and a demo video, and TikTok does not approve apps for private
                  use.
                </>,
              ]}
            />
            <p className="text-[12px] text-fg-3">TikTok offers no way to read accounts that did not connect: for prospects use the data export or manual entry.</p>
          </section>
        </CardBody>
      </Card>
    </div>
  )
}
