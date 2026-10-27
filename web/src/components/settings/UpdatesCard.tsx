import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { CloudDownload, ExternalLink, GitBranch, RefreshCw, ShieldCheck } from 'lucide-react'
import { api } from '@/lib/api'
import { ago } from '@/lib/format'
import { Badge, Button, Card, Field, Input, Switch } from '@/components/ui'
import { Markdown } from '@/components/domain'

/** Settings → Data & system → Updates: GitHub repository, token, auto-update. */
export function UpdatesCard() {
  const qc = useQueryClient()
  const settings = useQuery({ queryKey: ['settings'], queryFn: api.settings })
  const update = useQuery({ queryKey: ['update'], queryFn: () => api.checkUpdate(false), staleTime: 60_000 })
  const [repo, setRepo] = useState('')
  const [token, setToken] = useState('')
  useEffect(() => {
    if (settings.data) setRepo(settings.data.updateRepo || '')
  }, [settings.data])

  const save = useMutation({
    mutationFn: (p: { updateRepo?: string; githubToken?: string; autoUpdate?: boolean }) => api.saveSettings(p),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['settings'] })
      qc.invalidateQueries({ queryKey: ['update'] })
      setToken('')
      toast.success('Update settings saved')
    },
    onError: (e: Error) => toast.error('Could not save', { description: e.message }),
  })
  const install = useMutation({
    mutationFn: api.installUpdate,
    onSuccess: (r) => {
      toast.success(`Installed ${r.installed}`, { description: 'The studio restarts now and reloads in a few seconds.' })
      setTimeout(() => window.location.reload(), 6000)
    },
    onError: (e: Error) => toast.error('Update failed', { description: e.message }),
  })
  const u = update.data
  const s = settings.data

  return (
    <Card className="space-y-5 p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="flex items-center gap-2 text-[15px] font-semibold text-fg">
            <CloudDownload className="size-4 text-fg-3" /> Updates
          </div>
          <p className="mt-1 max-w-2xl text-[13px] text-fg-3">
            New versions are published as GitHub Releases. Every studio (yours and your teammates') checks every 6 hours and can install
            them with one click - or automatically when no job runs. Only the program file changes; your data folder stays as it is and is
            backed up first.
          </p>
        </div>
        <Button variant="secondary" size="sm" icon={<RefreshCw className="size-3.5" />} loading={update.isFetching} onClick={() => update.refetch()}>
          Check now
        </Button>
      </div>

      <div className="rounded-xl border border-line bg-surface-2 p-4">
        {u?.error ? (
          <div className="text-[13px] text-fg-2">
            <Badge tone="warning">Not configured</Badge> <span className="ml-1">{u.error}</span>
          </div>
        ) : u?.available ? (
          <div className="space-y-3">
            <div className="flex flex-wrap items-center gap-3">
              <Badge tone="accent">Update available</Badge>
              <span className="text-[14px] font-semibold text-fg">
                {u.current} → {u.latest}
              </span>
              <span className="text-[12px] text-fg-3">published {ago(u.publishedAt)}</span>
              <div className="flex-1" />
              {u.url && (
                <a href={u.url} target="_blank" rel="noreferrer">
                  <Button size="sm" variant="ghost" icon={<ExternalLink className="size-3.5" />}>
                    Release notes
                  </Button>
                </a>
              )}
              <Button size="sm" variant="brand" loading={install.isPending} disabled={u.devBuild} onClick={() => install.mutate()}>
                Install & restart
              </Button>
            </div>
            {u.devBuild && <p className="text-[12px] text-fg-3">This is a development build - update it with git (scripts\update.ps1).</p>}
            {u.notes && <Markdown text={u.notes} className="max-h-48 overflow-y-auto text-[12.5px]" />}
          </div>
        ) : u ? (
          <div className="flex items-center gap-2 text-[13px] text-fg-2">
            <ShieldCheck className="size-4 text-good-text" /> You run the latest version ({u.current}). Checked {ago(u.checkedAt)}.
          </div>
        ) : (
          <div className="text-[13px] text-fg-3">Checking…</div>
        )}
      </div>

      <div className="grid gap-4 md:grid-cols-2">
        <Field label="GitHub repository" hint="owner/name - the repository that publishes the releases.">
          <Input icon={<GitBranch />} placeholder="grmortis-create/kleos-studio" value={repo} onChange={(e) => setRepo(e.target.value)} />
        </Field>
        <Field
          label="GitHub token (private repository only)"
          hint={s?.hasGithubToken ? `Saved (${s.githubToken}). Leave empty to keep it.` : 'A fine-grained token with read-only "Contents" access to the repository.'}
        >
          <Input type="password" placeholder={s?.hasGithubToken ? '••••••••' : 'github_pat_…'} value={token} onChange={(e) => setToken(e.target.value)} />
        </Field>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <Switch
          checked={Boolean(s?.autoUpdate)}
          onChange={(v) => save.mutate({ autoUpdate: v })}
          label="Install updates automatically"
          hint="When a release appears and no job is running, the studio backs up the database, updates and restarts."
        />
        <Button variant="primary" loading={save.isPending} onClick={() => save.mutate({ updateRepo: repo.trim(), githubToken: token.trim() || undefined })}>
          Save
        </Button>
      </div>
    </Card>
  )
}
