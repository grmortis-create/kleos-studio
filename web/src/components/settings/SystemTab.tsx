// Data & system: version, OS, data folder, sizes, uptime, backup and how to
// move the studio to another PC.
import type { ReactNode } from 'react'
import { UpdatesCard } from './UpdatesCard'
import { useQuery } from '@tanstack/react-query'
import { Clock, Cpu, Database, Download, FolderOpen, HardDrive, Image as ImageIcon, MonitorPlay, Server, Users } from 'lucide-react'
import { api } from '@/lib/api'
import { bytes, date } from '@/lib/format'
import { Badge, Button, Card, CodeBlock, CopyButton, ErrorState, Skeleton, Tooltip } from '@/components/ui'
import { Callout, Code, SettingsSection, Steps, useIsAdmin } from './shared'

function uptime(sec: number) {
  if (!sec || sec < 60) return `${Math.max(0, Math.round(sec || 0))} s`
  const d = Math.floor(sec / 86400)
  const h = Math.floor((sec % 86400) / 3600)
  const m = Math.floor((sec % 3600) / 60)
  return [d && `${d}d`, (d || h) && `${h}h`, `${m}m`].filter(Boolean).join(' ')
}

function Tile({ icon, label, value, sub }: { icon: ReactNode; label: string; value: ReactNode; sub?: ReactNode }) {
  return (
    <div className="rounded-xl border border-line bg-surface-2 px-4 py-3">
      <div className="flex items-center gap-1.5 text-[12px] font-medium text-fg-3 [&>svg]:size-3.5">
        {icon}
        {label}
      </div>
      <div className="mt-1 truncate text-[15px] font-semibold text-fg">{value}</div>
      {sub && <div className="truncate text-[11.5px] text-fg-3">{sub}</div>}
    </div>
  )
}

function PathRow({ label, path }: { label: string; path: string }) {
  return (
    <div className="flex items-center gap-3 rounded-xl border border-line bg-surface-2 px-4 py-2.5">
      <FolderOpen className="size-4 shrink-0 text-fg-3" />
      <div className="min-w-0 flex-1">
        <div className="text-[11.5px] font-medium text-fg-3">{label}</div>
        <div className="truncate font-mono text-[12.5px] text-fg" title={path}>
          {path || '–'}
        </div>
      </div>
      {path && <CopyButton text={path} size="xs" variant="ghost" />}
    </div>
  )
}

export function SystemTab() {
  const admin = useIsAdmin()
  const q = useQuery({ queryKey: ['system'], queryFn: api.system, refetchInterval: 30_000 })
  if (q.isLoading) return <Skeleton className="h-[620px]" />
  if (q.error || !q.data)
    return (
      <Card>
        <ErrorState error={q.error ?? 'No data'} onRetry={() => q.refetch()} />
      </Card>
    )
  const s = q.data
  const backupBtn = (
    <Button variant="primary" icon={<Download className="size-4" />} disabled={!admin}>
      Download backup
    </Button>
  )

  return (
    <div className="space-y-8">
      <UpdatesCard />
      <SettingsSection title="System" description={<p>What is running and where the studio keeps its data.</p>}>
        <Card className="space-y-4 p-5">
          <div className="grid grid-cols-2 gap-3 md:grid-cols-3">
            <Tile icon={<Server />} label="Version" value={s.version || 'dev'} sub={s.go} />
            <Tile icon={<Cpu />} label="System" value={s.os} />
            <Tile icon={<Clock />} label="Uptime" value={uptime(s.uptimeSec)} sub={`since ${date(s.startedAt, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })}`} />
            <Tile icon={<Database />} label="Database" value={bytes(s.dbSize)} />
            <Tile icon={<ImageIcon />} label="Media" value={bytes(s.mediaSize)} sub="Thumbnails, generated images, clips" />
            <Tile
              icon={<Users />}
              label="Access"
              value={s.mode === 'team' ? 'Team mode' : 'Open mode'}
              sub={s.mode === 'team' ? `${s.users} account(s)` : 'No sign-in'}
            />
            <Tile
              icon={<MonitorPlay />}
              label="YouTube data"
              value={s.youtube?.mode === 'keyless' ? 'Keyless' : 'Data API'}
              sub={s.youtube?.usage?.fallback ? 'Fallback active' : undefined}
            />
            <Tile icon={<HardDrive />} label="Background jobs" value={`${s.activeJobs} running`} />
            <Tile icon={<Server />} label="Address" value={<span className="font-mono text-[13px]">{s.baseUrl}</span>} />
          </div>
          <PathRow label="Data folder" path={s.dataDir} />
          <PathRow label="Database file" path={s.dbPath} />
        </Card>
      </SettingsSection>

      <SettingsSection
        title="Backup"
        description={<p>A consistent snapshot of the database: creators, audits, history, suggestions, settings and accounts.</p>}
      >
        <Card className="space-y-4 p-5">
          <div className="flex flex-wrap items-center gap-3">
            {admin ? (
              <a href={api.backupUrl()} download>
                {backupBtn}
              </a>
            ) : (
              <Tooltip content="Only admins can download backups">
                <span>{backupBtn}</span>
              </Tooltip>
            )}
            <Badge>{bytes(s.dbSize)}</Badge>
            <span className="text-[12.5px] text-fg-3">Safe while the studio runs.</span>
          </div>
          <Callout tone="warning" title="API keys need the secret key file">
            Keys and secrets inside the database are encrypted with <Code>.secret.key</Code> from the data folder. Keep that file with your backups
            - without it, keys must be entered again. Media files are not in the backup.
          </Callout>
        </Card>
      </SettingsSection>

      <SettingsSection title="Move to another PC" description={<p>The whole studio is the program plus one folder. Copy the folder and you are done.</p>}>
        <Card className="space-y-4 p-5">
          <Steps
            items={[
              <>Stop the studio on the old PC (close its window or press Ctrl+C).</>,
              <>
                Copy the whole data folder - including <Code>.secret.key</Code> and <Code>media</Code>:
                <div className="mt-2">
                  <PathRow label="Copy this folder" path={s.dataDir} />
                </div>
              </>,
              <>
                On the new PC put it next to <Code>kleos.exe</Code> as <Code>data</Code>, or point the studio to it:
                <CodeBlock className="mt-2" code={`kleos --data "D:\\ViewForge\\data"`} />
              </>,
              <>Start the studio - creators, history, suggestions, AI keys and accounts are all there. Re-run “Re-detect” in AI Hub for the CLIs.</>,
            ]}
          />
        </Card>
      </SettingsSection>
    </div>
  )
}
