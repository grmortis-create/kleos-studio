// "Get the data": the four ways to fill the Social tab, with honest notes on
// what each gives per platform.
import { useRef, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { FileArchive, PenLine, Plug, Search, Upload } from 'lucide-react'
import { bytes, cn } from '@/lib/format'
import { socialApi, type SocialPayload, type SocialPlatform, type SocialStatus } from '@/lib/social'
import { Badge, Button, Card, CardBody, CardHeader, Input, Progress } from '@/components/ui'
import { PLATFORM_META } from './shared'

function Way({ n, icon, title, badge, children }: { n: number; icon: ReactNode; title: string; badge?: ReactNode; children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col rounded-xl border border-line bg-surface-2 p-4">
      <div className="mb-2 flex items-center gap-2">
        <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-surface-3 text-[11.5px] font-semibold text-fg-2">{n}</span>
        <span className="text-fg-3 [&>svg]:size-4">{icon}</span>
        <span className="text-[13.5px] font-semibold text-fg">{title}</span>
        <span className="ml-auto">{badge}</span>
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-2.5 text-[12.5px] leading-relaxed text-fg-3">{children}</div>
    </div>
  )
}

const EXPORT_STEPS: Record<SocialPlatform, string[]> = {
  instagram: [
    'Instagram app → profile → ☰ → Accounts Center → Your information and permissions.',
    'Export your information → Create export → the profile → Export to device.',
    'Information: All available · Date range: All time · Format: JSON (not HTML).',
    'When the e-mail arrives (minutes to a few days), download the ZIP and upload it here.',
  ],
  tiktok: [
    'TikTok app → profile → ☰ → Settings and privacy → Account → Download your data.',
    'Select All data and the file format JSON (not TXT), then Request data.',
    'When the Download data tab shows it as ready (usually within a few days), download the ZIP.',
    'Upload the ZIP or the user_data_tiktok.json file here.',
  ],
}

export function DataPanel({
  creatorId,
  platform,
  status,
  connected,
  onManual,
  defaultHandle,
}: {
  creatorId: number
  platform: SocialPlatform
  status: SocialStatus
  connected: boolean
  onManual: () => void
  defaultHandle?: string
}) {
  const qc = useQueryClient()
  const meta = PLATFORM_META[platform]
  const app = status[platform]
  const [handle, setHandle] = useState(defaultHandle ?? '')
  const [progress, setProgress] = useState<number | null>(null)
  const fileRef = useRef<HTMLInputElement>(null)
  const [drag, setDrag] = useState(false)

  const onData = (p: SocialPayload, msg: string) => {
    qc.setQueryData(['creator-social', creatorId], p)
    toast.success(msg, { description: p.warnings?.length ? p.warnings.slice(0, 2).join(' · ') : undefined })
  }

  const lookup = useMutation({
    mutationFn: () => socialApi.discover(creatorId, handle.trim()),
    onSuccess: (p) => onData(p, `Read @${handle.trim().replace(/^@/, '')} (${p.posts ?? 0} posts)`),
    onError: (e: Error) => toast.error('Look-up failed', { description: e.message }),
  })

  const imp = useMutation({
    mutationFn: (file: File) => socialApi.importFile(creatorId, file, platform, setProgress),
    onSuccess: (p) => onData(p, `Imported the ${PLATFORM_META[p.platform ?? platform].label} export (${p.posts ?? 0} posts)`),
    onError: (e: Error) => toast.error('Import failed', { description: e.message }),
    onSettled: () => setProgress(null),
  })

  const pick = (f?: File | null) => {
    if (!f) return
    if (f.size > status.importMaxBytes) {
      toast.error('The file is too large', { description: `${bytes(f.size)} - the limit is ${bytes(status.importMaxBytes)}.` })
      return
    }
    imp.mutate(f)
  }

  const connectBtn = (
    <Button
      size="sm"
      variant={connected ? 'secondary' : 'brand'}
      icon={<Plug className="size-3.5" />}
      disabled={!app.configured}
      onClick={() => (window.location.href = socialApi.connectUrl(platform, creatorId, `${window.location.pathname}?tab=social&platform=${platform}`))}
    >
      {connected ? 'Reconnect' : `Connect ${meta.label}`}
    </Button>
  )

  return (
    <Card>
      <CardHeader
        title="Get the data"
        subtitle={`Four ways to fill the ${meta.label} profile. They can be combined: an export adds captions and old posts, a connection adds insights.`}
        icon={<FileArchive className="size-4" />}
      />
      <CardBody className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-4">
        <Way n={1} icon={<Plug />} title="Connect" badge={connected ? <Badge tone="good">Connected</Badge> : app.configured ? <Badge tone="accent">Ready</Badge> : <Badge tone="warning">Needs the app</Badge>}>
          <p>
            The creator signs in once with {meta.label}.{' '}
            {platform === 'instagram'
              ? 'Gives the profile, the latest 50 posts and private insights (reach, shares, saves, watch time). Business or Creator accounts only.'
              : 'Gives the profile and the latest 50 public videos with views, likes, comments and shares.'}
          </p>
          <p>
            Needs your own developer app ({platform === 'instagram' ? 'Meta, Instagram Login' : 'TikTok Login Kit for Desktop'}). While it is in{' '}
            {platform === 'instagram' ? 'development mode the creator must be an Instagram Tester' : 'sandbox the creator must be one of up to 10 target users'};
            for everyone else the app needs review.
          </p>
          {app.note && <p className="text-[12px] text-[color-mix(in_oklab,var(--warning),var(--fg)_25%)]">{app.note}</p>}
          <div className="mt-auto flex flex-wrap items-center gap-2 pt-1">
            {connectBtn}
            {!app.configured && (
              <Link to="/settings?tab=social" className="text-[12px] font-medium text-accent hover:underline">
                Set up the app
              </Link>
            )}
          </div>
        </Way>

        <Way n={2} icon={<Search />} title="Look up public profile" badge={platform === 'instagram' ? (status.discovery.connected ? <Badge tone="accent">Ready</Badge> : <Badge tone="warning">Needs setup</Badge>) : <Badge>Not available</Badge>}>
          {platform === 'instagram' ? (
            <>
              <p>
                Reads any public Business or Creator account by username - no sign-in from the creator, ideal for leads. Gives the profile and the 25 latest
                posts with public likes and comments (no insights). Personal and private accounts cannot be read.
              </p>
              {status.discovery.connected ? (
                <form
                  className="mt-auto flex gap-2 pt-1"
                  onSubmit={(e) => {
                    e.preventDefault()
                    if (handle.trim()) lookup.mutate()
                  }}
                >
                  <Input inputSize="sm" value={handle} onChange={(e) => setHandle(e.target.value)} placeholder="@username" spellCheck={false} className="min-w-0" />
                  <Button size="sm" type="submit" loading={lookup.isPending} disabled={!handle.trim()}>
                    Look up
                  </Button>
                </form>
              ) : (
                <p className="mt-auto pt-1">
                  Connect the agency's own Instagram professional account in{' '}
                  <Link to="/settings?tab=social" className="font-medium text-accent hover:underline">
                    Settings → Social
                  </Link>
                  .
                </p>
              )}
            </>
          ) : (
            <p>
              TikTok has <b className="text-fg-2">no official way</b> to read an account that did not sign in (its Research API is for academic research only,
              and ViewForge does not scrape). For a prospect, ask for the data export or enter the profile by hand.
            </p>
          )}
        </Way>

        <Way n={3} icon={<Upload />} title="Import the data export" badge={<Badge tone="good">No app needed</Badge>}>
          <p>
            The creator downloads their data from the app and sends you the file. Gives the profile and every post with its caption and date
            {platform === 'instagram' ? ' (Creator accounts: also likes, comments and reach)' : ' and likes (no views)'}. Messages and other private data are
            never read.
          </p>
          <ol className="list-decimal space-y-0.5 pl-4 text-[12px]">
            {EXPORT_STEPS[platform].map((s) => (
              <li key={s}>{s}</li>
            ))}
          </ol>
          <div
            onDragOver={(e) => {
              e.preventDefault()
              setDrag(true)
            }}
            onDragLeave={() => setDrag(false)}
            onDrop={(e) => {
              e.preventDefault()
              setDrag(false)
              pick(e.dataTransfer.files?.[0])
            }}
            className={cn('mt-auto rounded-lg border border-dashed border-line p-3 text-center transition-colors', drag && 'border-accent bg-accent-soft')}
          >
            {progress !== null ? (
              <div className="space-y-1.5">
                <Progress value={progress} />
                <div className="text-[11.5px]">{progress < 1 ? `Uploading ${Math.round(progress * 100)}%` : 'Reading the export…'}</div>
              </div>
            ) : (
              <>
                <Button size="sm" icon={<Upload className="size-3.5" />} loading={imp.isPending} onClick={() => fileRef.current?.click()}>
                  Choose ZIP or JSON
                </Button>
                <div className="mt-1 text-[11px]">or drop it here · max {bytes(status.importMaxBytes)}</div>
              </>
            )}
            <input
              ref={fileRef}
              type="file"
              accept=".zip,.json,application/zip,application/json"
              className="hidden"
              onChange={(e) => {
                pick(e.target.files?.[0])
                e.target.value = ''
              }}
            />
          </div>
        </Way>

        <Way n={4} icon={<PenLine />} title="Enter manually" badge={<Badge tone="good">Always works</Badge>}>
          <p>Type or paste the username, name, bio, link in bio, follower count and post captions. Good for a quick audit of a lead in a sales call.</p>
          <p>Values you type are replaced by fresher data when the account is connected, looked up or imported.</p>
          <div className="mt-auto pt-1">
            <Button size="sm" icon={<PenLine className="size-3.5" />} onClick={onManual}>
              Enter manually
            </Button>
          </div>
        </Way>
      </CardBody>
    </Card>
  )
}
