// YouTube data: Data API key (masked), data mode, audit defaults and today's quota.
import { useState, type ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Activity, Cloud, KeyRound, RefreshCw, Shuffle, Unplug } from 'lucide-react'
import { api } from '@/lib/api'
import { cn, num, pct } from '@/lib/format'
import type { Settings } from '@/lib/types'
import { Badge, Card, CardBody, CardHeader, Field, IconButton, Progress, Select, Skeleton, Switch, Tooltip } from '@/components/ui'
import { SecretInput } from '@/components/aihub/shared'
import { ContentPicker, asContent } from '@/components/domain'
import { AUDIT_CONTENT, contentCount } from '@/lib/meta'
import { Callout, ExtLink, FormCard, SaveBar, SettingsSection, Steps, useIsAdmin, useSettingsForm } from './shared'

const KEYS = ['youtubeMode', 'region', 'language', 'videosPerAudit', 'auditContent', 'checkLinks', 'autoReauditHours'] as const

const MODES: { value: Settings['youtubeMode']; label: string; icon: ReactNode; text: string }[] = [
  {
    value: 'auto',
    label: 'Auto',
    icon: <Shuffle className="size-4" />,
    text: 'Uses the API key while there is quota and falls back to keyless automatically. Recommended.',
  },
  {
    value: 'api',
    label: 'Data API only',
    icon: <Cloud className="size-4" />,
    text: 'Official YouTube Data API v3 - fastest and most complete. Needs a key; stops when the daily quota is used up.',
  },
  {
    value: 'keyless',
    label: 'Keyless',
    icon: <Unplug className="size-4" />,
    text: 'Works without any key: public channel pages, RSS feeds and the YouTube web API. Slower and rate-limited.',
  },
]

const REGIONS = [
  ['GR', 'Greece'],
  ['CY', 'Cyprus'],
  ['US', 'United States'],
  ['GB', 'United Kingdom'],
  ['DE', 'Germany'],
  ['AU', 'Australia'],
  ['CA', 'Canada'],
]

const withCurrent = (opts: { value: string; label: string }[], cur: string, label: (v: string) => string) =>
  opts.some((o) => o.value === cur) || !cur ? opts : [...opts, { value: cur, label: label(cur) }]

function QuotaCard() {
  const q = useQuery({ queryKey: ['system'], queryFn: api.system, refetchInterval: 30_000 })
  const u = q.data?.youtube?.usage
  const limit = u?.quotaLimit || 10000
  const used = u?.unitsToday ?? 0
  const ratio = used / limit
  const methods = Object.entries(u?.byMethod ?? {}).sort((a, b) => b[1] - a[1])
  const maxM = methods[0]?.[1] ?? 1
  return (
    <Card>
      <CardHeader
        title="Quota today"
        subtitle={u?.day ? `Pacific-time day ${u.day} · resets at midnight PT` : 'Resets at midnight Pacific time'}
        icon={<Activity className="size-4" />}
        actions={
          <IconButton label="Refresh" size="sm" onClick={() => q.refetch()}>
            <RefreshCw className={cn('size-4', q.isFetching && 'animate-spin')} />
          </IconButton>
        }
      />
      <CardBody className="space-y-4">
        {q.isLoading ? (
          <Skeleton className="h-28" />
        ) : !u ? (
          <p className="text-[13px] text-fg-3">Quota information is not available.</p>
        ) : (
          <>
            <div>
              <div className="flex items-baseline justify-between">
                <span className="text-[24px] leading-none font-semibold tracking-tight text-fg tabular">
                  {num(used)} <span className="text-[14px] font-medium text-fg-3">/ {num(limit)} units</span>
                </span>
                <span className="text-[12.5px] text-fg-3 tabular">{pct(ratio)}</span>
              </div>
              <Progress
                className="mt-2.5 h-2"
                value={ratio}
                color={ratio > 0.9 ? 'var(--critical)' : ratio > 0.7 ? 'var(--warning)' : 'var(--accent)'}
              />
              <div className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-[12px] text-fg-3">
                <span>
                  Mode now: <b className="font-medium text-fg-2">{q.data?.youtube?.mode === 'keyless' ? 'keyless' : 'Data API'}</b>
                </span>
                <span className="tabular">{num(u.requests)} API requests</span>
                <span className="tabular">{num(u.keylessRequests)} keyless requests since start</span>
              </div>
            </div>
            {u.fallback && (
              <Callout tone="warning" title="Fell back to keyless">
                {u.fallbackReason || 'The Data API could not be used.'}
                {u.fallbackUntil && <span className="text-fg-3"> · until {new Date(u.fallbackUntil).toLocaleString('en-GB')}</span>}
              </Callout>
            )}
            {u.lastError && !u.fallback && (
              <Callout tone="danger" title="Last API error">
                <span className="break-words">{u.lastError}</span>
              </Callout>
            )}
            {methods.length > 0 && (
              <div>
                <div className="mb-1.5 text-[12px] font-medium text-fg-3">Units by method</div>
                <div className="space-y-1.5">
                  {methods.map(([m, v]) => (
                    <div key={m} className="grid grid-cols-[140px_1fr_56px] items-center gap-3 text-[12.5px]">
                      <span className="truncate font-mono text-fg-2">{m}</span>
                      <div className="h-1.5 overflow-hidden rounded-full bg-surface-3">
                        <div className="h-full rounded-full bg-accent" style={{ width: `${Math.max(3, (v / maxM) * 100)}%` }} />
                      </div>
                      <span className="text-right tabular text-fg">{num(v)}</span>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </>
        )}
      </CardBody>
    </Card>
  )
}

export function YouTubeTab() {
  const f = useSettingsForm(KEYS)
  const admin = useIsAdmin()
  const [newKey, setNewKey] = useState('')
  const [removeKey, setRemoveKey] = useState(false)
  if (!f.draft || !f.settings) return <Skeleton className="h-[620px]" />
  const d = f.draft
  const s = f.settings
  const secretDirty = newKey.trim() !== '' || removeKey
  const dirty = f.dirty || secretDirty

  const save = async () => {
    const extra: Partial<Settings> = {}
    if (removeKey) extra.youtubeApiKey = '-'
    else if (newKey.trim()) extra.youtubeApiKey = newKey.trim()
    const res = await f.save(extra, removeKey ? 'API key removed' : newKey.trim() ? 'API key saved' : 'Settings saved')
    if (res) {
      setNewKey('')
      setRemoveKey(false)
    }
  }

  const videoOpts = withCurrent(
    [15, 30, 50, 100, 150, 200].map((v) => ({ value: String(v), label: `${contentCount(v, d.auditContent)} (newest)` })),
    String(d.videosPerAudit),
    (v) => `${contentCount(Number(v), d.auditContent)} (newest)`,
  )
  const reauditOpts = withCurrent(
    [
      { value: '0', label: 'Off' },
      { value: '6', label: 'Every 6 hours' },
      { value: '12', label: 'Every 12 hours' },
      { value: '24', label: 'Every day' },
      { value: '48', label: 'Every 2 days' },
      { value: '72', label: 'Every 3 days' },
      { value: '168', label: 'Every week' },
    ],
    String(d.autoReauditHours),
    (v) => `Every ${v} hours`,
  )

  return (
    <div className="space-y-8">
      <SettingsSection
        title="YouTube Data API key"
        description={
          <>
            <p>Optional. The studio works without a key (keyless mode); a key makes audits faster and more complete.</p>
            <p>The free quota is 10,000 units a day. An audit costs a few units; each Greek Radar search costs 100.</p>
          </>
        }
      >
        <FormCard>
          <div className="flex items-center justify-between gap-3">
            <div className="flex items-center gap-2 text-[13px]">
              <KeyRound className="size-4 text-fg-3" />
              {s.hasYoutubeApiKey ? (
                <span className="text-fg-2">
                  A key is saved <span className="font-mono text-fg">{s.youtubeApiKey}</span>
                </span>
              ) : (
                <span className="text-fg-3">No key saved - keyless mode is used.</span>
              )}
            </div>
            {s.hasYoutubeApiKey ? <Badge tone="good">Connected</Badge> : <Badge>Keyless</Badge>}
          </div>
          <Field
            label="API key"
            right={
              s.hasYoutubeApiKey && !removeKey ? (
                <button
                  type="button"
                  className="text-[12px] font-medium text-fg-3 hover:text-critical-text disabled:opacity-50"
                  disabled={!admin}
                  onClick={(e) => {
                    e.preventDefault()
                    setRemoveKey(true)
                    setNewKey('')
                  }}
                >
                  Remove key
                </button>
              ) : undefined
            }
            hint={s.hasYoutubeApiKey ? 'Leave empty to keep the saved key.' : 'Starts with “AIza…”.'}
          >
            <SecretInput
              value={newKey}
              onChange={(v) => {
                setNewKey(v)
                setRemoveKey(false)
              }}
              storedHint={s.hasYoutubeApiKey ? s.youtubeApiKey || 'saved' : undefined}
              removing={removeKey}
              onUndoRemove={() => setRemoveKey(false)}
              placeholder="AIza…"
              disabled={!admin}
              ariaLabel="YouTube Data API key"
            />
          </Field>
          <div className="rounded-xl border border-line bg-surface-2 p-4">
            <div className="mb-3 text-[12.5px] font-semibold text-fg">Get a key in 2 minutes</div>
            <Steps
              items={[
                <>
                  Open the <ExtLink href="https://console.cloud.google.com/projectcreate">Google Cloud console</ExtLink> and create (or pick) a project.
                </>,
                <>
                  Enable the <ExtLink href="https://console.cloud.google.com/apis/library/youtube.googleapis.com">YouTube Data API v3</ExtLink>.
                </>,
                <>
                  Go to <ExtLink href="https://console.cloud.google.com/apis/credentials">Credentials</ExtLink> → Create credentials → API key.
                  Optionally restrict it to the YouTube Data API v3.
                </>,
                <>Paste the key above and save. No billing account is needed for the free quota.</>,
              ]}
            />
          </div>
        </FormCard>
      </SettingsSection>

      <SettingsSection title="Data mode" description={<p>How the studio reads YouTube. Keyless always works as a safety net in Auto.</p>}>
        <FormCard>
          <div role="radiogroup" aria-label="YouTube data mode" className="grid gap-3 md:grid-cols-3">
            {MODES.map((m) => {
              const on = d.youtubeMode === m.value
              const needsKey = m.value === 'api' && !s.hasYoutubeApiKey && !newKey.trim()
              return (
                <button
                  key={m.value}
                  type="button"
                  role="radio"
                  aria-checked={on}
                  disabled={!admin}
                  onClick={() => f.set({ youtubeMode: m.value })}
                  className={cn(
                    'rounded-xl border p-4 text-left transition-colors disabled:opacity-60',
                    on ? 'border-accent bg-accent-soft' : 'border-line bg-surface-2 hover:border-line-strong',
                  )}
                >
                  <div className="flex items-center gap-2">
                    <span className={cn('text-fg-3', on && 'text-accent')}>{m.icon}</span>
                    <span className="text-[13.5px] font-semibold text-fg">{m.label}</span>
                    {m.value === 'auto' && <Badge className="ml-auto h-[18px] px-1 text-[10px]">default</Badge>}
                  </div>
                  <p className="mt-1.5 text-[12.5px] leading-relaxed text-fg-3">{m.text}</p>
                  {needsKey && on && <p className="mt-1.5 text-[12px] text-critical-text">Add an API key above - this mode needs one.</p>}
                </button>
              )
            })}
          </div>
        </FormCard>
      </SettingsSection>

      <SettingsSection title="Audits" description={<p>Defaults for every audit and for the automatic re-audit that keeps scores and trends fresh.</p>}>
        <FormCard>
          <div className="grid gap-4 md:grid-cols-2">
            <Field label="Region" hint="Used for search, trending and Greek Radar.">
              <Select
                value={d.region}
                onChange={(v) => f.set({ region: v })}
                options={withCurrent(
                  REGIONS.map(([v, l]) => ({ value: v, label: `${l} (${v})` })),
                  d.region,
                  (v) => v,
                )}
                disabled={!admin}
                ariaLabel="Region"
              />
            </Field>
            <Field label="Content language" hint="Relevance language for searches.">
              <Select
                value={d.language}
                onChange={(v) => f.set({ language: v })}
                options={withCurrent(
                  [
                    { value: 'el', label: 'Ελληνικά (el)' },
                    { value: 'en', label: 'English (en)' },
                  ],
                  d.language,
                  (v) => v,
                )}
                disabled={!admin}
                ariaLabel="Content language"
              />
            </Field>
            <Field label="Uploads per audit">
              <Select value={String(d.videosPerAudit)} onChange={(v) => f.set({ videosPerAudit: Number(v) })} options={videoOpts} disabled={!admin} ariaLabel="Videos per audit" />
            </Field>
            <Field label="Automatic re-audit" hint="Re-reads tracked creators in the background.">
              <Select
                value={String(d.autoReauditHours)}
                onChange={(v) => f.set({ autoReauditHours: Number(v) })}
                options={reauditOpts}
                disabled={!admin}
                ariaLabel="Automatic re-audit"
              />
            </Field>
          </div>
          <div className="space-y-4 border-t border-line pt-4">
            <Field
              label="What to audit"
              hint={`${AUDIT_CONTENT[asContent(d.auditContent)].hint} Default for new creators and for creators without their own choice. Shorts are scored with Shorts-specific rules (e.g. links in Shorts descriptions are not clickable).`}
            >
              <div className={cn(!admin && 'pointer-events-none opacity-60')}>
                <ContentPicker value={asContent(d.auditContent)} onChange={(v) => f.set({ auditContent: v })} />
              </div>
            </Field>
            <Switch
              checked={d.checkLinks}
              onChange={(v) => f.set({ checkLinks: v })}
              disabled={!admin}
              label="Check links"
              hint="Opens every link found in descriptions to detect broken or redirected ones."
            />
          </div>
        </FormCard>
      </SettingsSection>

      <SettingsSection
        title="Usage"
        description={
          <p>
            Data API units spent today, by method. When the quota runs out in Auto mode the studio keeps working keyless until the quota resets.
          </p>
        }
        aside={
          <Tooltip content="Google's quota calculator">
            <span>
              <ExtLink href="https://developers.google.com/youtube/v3/determine_quota_cost">Quota cost per method</ExtLink>
            </span>
          </Tooltip>
        }
      >
        <QuotaCard />
      </SettingsSection>

      <SaveBar dirty={dirty} saving={f.saving} onReset={() => {
          f.reset()
          setNewKey('')
          setRemoveKey(false)
        }} onSave={save} />
    </div>
  )
}
