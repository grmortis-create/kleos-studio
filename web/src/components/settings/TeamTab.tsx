// Team & API: open vs team mode, users (roles, reset password, delete),
// API tokens (shown once), and a guide to share the studio on the network.
import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Ellipsis, Eye, EyeOff, KeyRound, LockKeyhole, Network, Plus, ShieldCheck, Trash2, UserPlus, Users } from 'lucide-react'
import { api, ApiError } from '@/lib/api'
import { ago, date } from '@/lib/format'
import type { APIToken, Role, User } from '@/lib/types'
import {
  Avatar,
  Badge,
  Button,
  Card,
  CodeBlock,
  CopyButton,
  Dialog,
  EmptyState,
  ErrorState,
  Field,
  IconButton,
  Input,
  Menu,
  Select,
  Skeleton,
  Tooltip,
} from '@/components/ui'
import { Callout, Code, SettingsSection, Steps, useIsAdmin, useMe } from './shared'

const ROLES: { value: Role; label: string; hint: string }[] = [
  { value: 'admin', label: 'Admin', hint: 'Everything, incl. settings, AI keys and the team' },
  { value: 'editor', label: 'Editor', hint: 'Audit, generate with AI, approve and publish' },
  { value: 'viewer', label: 'Viewer', hint: 'Read-only' },
]

const errMsg = (e: unknown) => (e instanceof Error ? e.message : String(e))

function PasswordInput({ value, onChange, autoFocus }: { value: string; onChange: (v: string) => void; autoFocus?: boolean }) {
  const [show, setShow] = useState(false)
  return (
    <Input
      type={show ? 'text' : 'password'}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      autoComplete="new-password"
      autoFocus={autoFocus}
      icon={<LockKeyhole />}
      right={
        <IconButton size="sm" label={show ? 'Hide' : 'Show'} onClick={() => setShow((s) => !s)}>
          {show ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
        </IconButton>
      }
    />
  )
}

/* ------------------------------------------------------------------ */
/* Users                                                               */
/* ------------------------------------------------------------------ */

function AddUserDialog({ open, onOpenChange, first }: { open: boolean; onOpenChange: (v: boolean) => void; first: boolean }) {
  const qc = useQueryClient()
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [role, setRole] = useState<Role>('editor')
  const valid = name.trim() && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim()) && password.length >= 6
  const m = useMutation({
    mutationFn: () => api.createUser({ name: name.trim(), email: email.trim(), password, role: first ? 'admin' : role }),
    onSuccess: (u) => {
      toast.success(first ? 'Sign-in is now on' : `Added ${u.name}`, {
        description: first ? `You are signed in as ${u.name} (admin).` : `${u.email} can sign in as ${u.role}.`,
      })
      qc.invalidateQueries({ queryKey: ['users'] })
      qc.invalidateQueries({ queryKey: ['me'] })
      qc.invalidateQueries({ queryKey: ['system'] })
      qc.invalidateQueries({ queryKey: ['integrations'] })
      setName('')
      setEmail('')
      setPassword('')
      setRole('editor')
      onOpenChange(false)
    },
    onError: (e) => toast.error('Could not add the account', { description: errMsg(e) }),
  })
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={first ? 'Create the first account' : 'Add a team member'}
      description={first ? 'This account becomes the admin and turns on sign-in for the studio.' : 'They sign in with this e-mail and password.'}
      footer={
        <>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="primary" icon={<UserPlus className="size-4" />} disabled={!valid} loading={m.isPending} onClick={() => m.mutate()}>
            {first ? 'Create admin and turn on sign-in' : 'Add member'}
          </Button>
        </>
      }
    >
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          if (valid) m.mutate()
        }}
      >
        {first && (
          <Callout tone="warning" title="Sign-in turns on">
            After this, everyone needs an account to open the studio. Keep the password safe - the admin manages the team.
          </Callout>
        )}
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Name">
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Νίκος Γεωργίου" autoFocus />
          </Field>
          <Field label="E-mail">
            <Input type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="nikos@agency.gr" autoComplete="off" />
          </Field>
        </div>
        <Field label="Password" hint="At least 6 characters." error={password && password.length < 6 ? 'Too short' : undefined}>
          <PasswordInput value={password} onChange={setPassword} />
        </Field>
        <Field label="Role" hint={first ? 'The first account is always an admin.' : ROLES.find((r) => r.value === role)?.hint}>
          <Select
            value={first ? 'admin' : role}
            onChange={(v) => setRole(v as Role)}
            disabled={first}
            options={ROLES.map((r) => ({ value: r.value, label: r.label, hint: r.hint }))}
            ariaLabel="Role"
          />
        </Field>
        <button type="submit" className="hidden" />
      </form>
    </Dialog>
  )
}

function UsersCard({ team }: { team: boolean }) {
  const admin = useIsAdmin()
  const me = useMe()
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['users'], queryFn: api.users })
  const [adding, setAdding] = useState(false)
  const [resetFor, setResetFor] = useState<User | null>(null)
  const [deleteFor, setDeleteFor] = useState<User | null>(null)
  const [pw, setPw] = useState('')
  const users = q.data ?? []
  const first = users.length === 0

  const role = useMutation({
    mutationFn: ({ id, r }: { id: number; r: Role }) => api.updateUser(id, { role: r }),
    onSuccess: (u) => {
      toast.success(`${u.name} is now ${u.role}`)
      qc.invalidateQueries({ queryKey: ['users'] })
    },
    onError: (e) => toast.error('Could not change the role', { description: errMsg(e) }),
  })
  const reset = useMutation({
    mutationFn: () => api.updateUser(resetFor!.id, { password: pw }),
    onSuccess: () => {
      toast.success(`Password of ${resetFor?.name} changed`)
      setResetFor(null)
      setPw('')
    },
    onError: (e) => toast.error('Could not change the password', { description: errMsg(e) }),
  })
  const del = useMutation({
    mutationFn: () => api.deleteUser(deleteFor!.id),
    onSuccess: () => {
      toast.success(`Removed ${deleteFor?.name}`)
      setDeleteFor(null)
      qc.invalidateQueries({ queryKey: ['users'] })
      qc.invalidateQueries({ queryKey: ['system'] })
      qc.invalidateQueries({ queryKey: ['me'] })
    },
    onError: (e) => toast.error('Could not remove the account', { description: errMsg(e) }),
  })

  const addBtn = (
    <Button variant={first ? 'brand' : 'primary'} size="sm" icon={<Plus className="size-4" />} disabled={!admin} onClick={() => setAdding(true)}>
      {first ? 'Create the first account' : 'Add member'}
    </Button>
  )

  return (
    <Card>
      <div className="flex items-center justify-between gap-3 border-b border-line px-5 py-4">
        <div>
          <div className="text-[14px] font-semibold text-fg">Members</div>
          <div className="text-[12.5px] text-fg-3">{team ? `${users.length} account(s)` : 'No accounts yet - open mode'}</div>
        </div>
        {admin ? addBtn : <Tooltip content="Only admins can add members">{<span>{addBtn}</span>}</Tooltip>}
      </div>
      {q.isLoading ? (
        <div className="space-y-2 p-5">
          <Skeleton className="h-12" />
          <Skeleton className="h-12" />
        </div>
      ) : q.error ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : first ? (
        <EmptyState
          className="py-10"
          icon={<Users />}
          title="Just you, no sign-in"
          description="Create accounts when a teammate or co-developer needs their own access. The first account becomes the admin."
        />
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[620px] text-[13px]">
            <thead>
              <tr className="border-b border-line text-[11.5px] text-fg-3">
                <th className="px-5 py-2 text-left font-medium">Member</th>
                <th className="px-3 py-2 text-left font-medium">Role</th>
                <th className="px-3 py-2 text-left font-medium">Last seen</th>
                <th className="px-3 py-2 text-left font-medium">Added</th>
                <th className="w-12 px-3 py-2" />
              </tr>
            </thead>
            <tbody>
              {users.map((u) => {
                const self = me.data?.user?.id === u.id
                return (
                  <tr key={u.id} className="border-b border-line last:border-0 hover:bg-surface-2">
                    <td className="px-5 py-2.5">
                      <div className="flex min-w-0 items-center gap-3">
                        <Avatar name={u.name} size={32} ring={u.color || undefined} />
                        <div className="min-w-0">
                          <div className="flex items-center gap-1.5 truncate font-medium text-fg">
                            {u.name}
                            {self && <Badge tone="accent">You</Badge>}
                          </div>
                          <div className="truncate text-[12px] text-fg-3">{u.email}</div>
                        </div>
                      </div>
                    </td>
                    <td className="w-40 px-3 py-2.5">
                      <Tooltip content={self ? 'You cannot change your own role' : !admin ? 'Only admins can change roles' : ''}>
                        <span className="block">
                          <Select
                            size="sm"
                            value={u.role}
                            onChange={(v) => role.mutate({ id: u.id, r: v as Role })}
                            options={ROLES.map((r) => ({ value: r.value, label: r.label, hint: r.hint }))}
                            disabled={!admin || self || role.isPending}
                            ariaLabel={`Role of ${u.name}`}
                          />
                        </span>
                      </Tooltip>
                    </td>
                    <td className="px-3 py-2.5 text-fg-2">{ago(u.lastSeenAt)}</td>
                    <td className="px-3 py-2.5 text-fg-3">{date(u.createdAt)}</td>
                    <td className="px-3 py-2.5 text-right">
                      <Menu
                        trigger={
                          <IconButton label={`Actions for ${u.name}`} size="sm" disabled={!admin}>
                            <Ellipsis className="size-4" />
                          </IconButton>
                        }
                        items={[
                          { label: 'Reset password', icon: <KeyRound />, onSelect: () => setResetFor(u) },
                          { separator: true, label: '' },
                          { label: self ? 'Remove (you)' : 'Remove member', icon: <Trash2 />, danger: true, onSelect: () => setDeleteFor(u) },
                        ]}
                      />
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}

      <AddUserDialog open={adding} onOpenChange={setAdding} first={first} />

      <Dialog
        open={!!resetFor}
        onOpenChange={(v) => {
          if (!v) {
            setResetFor(null)
            setPw('')
          }
        }}
        size="sm"
        title={`Reset password · ${resetFor?.name ?? ''}`}
        description="Share the new password with them privately; they can sign in right away."
        footer={
          <>
            <Button variant="ghost" onClick={() => setResetFor(null)}>
              Cancel
            </Button>
            <Button variant="primary" disabled={pw.length < 6} loading={reset.isPending} onClick={() => reset.mutate()}>
              Set password
            </Button>
          </>
        }
      >
        <Field label="New password" hint="At least 6 characters.">
          <PasswordInput value={pw} onChange={setPw} autoFocus />
        </Field>
      </Dialog>

      <Dialog
        open={!!deleteFor}
        onOpenChange={(v) => !v && setDeleteFor(null)}
        size="sm"
        title={`Remove ${deleteFor?.name ?? 'member'}?`}
        description={
          me.data?.user?.id === deleteFor?.id
            ? 'You are removing your own account - you will be signed out.'
            : 'They lose access immediately. Their past activity stays in the history.'
        }
        footer={
          <>
            <Button variant="ghost" onClick={() => setDeleteFor(null)}>
              Cancel
            </Button>
            <Button variant="danger" loading={del.isPending} onClick={() => del.mutate()}>
              Remove
            </Button>
          </>
        }
      >
        <p className="text-[13px] text-fg-2">
          The studio keeps at least one admin. Removing the last account switches the studio back to open mode (no sign-in).
        </p>
      </Dialog>
    </Card>
  )
}

/* ------------------------------------------------------------------ */
/* Tokens                                                              */
/* ------------------------------------------------------------------ */

function TokensCard() {
  const admin = useIsAdmin()
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['tokens'], queryFn: api.tokens, retry: false, enabled: admin })
  const [name, setName] = useState('')
  const [created, setCreated] = useState<{ token: string; info: APIToken } | null>(null)
  const [revoke, setRevoke] = useState<APIToken | null>(null)
  const create = useMutation({
    mutationFn: () => api.createToken(name.trim()),
    onSuccess: (r) => {
      setCreated(r)
      setName('')
      qc.invalidateQueries({ queryKey: ['tokens'] })
    },
    onError: (e) => toast.error('Could not create the token', { description: errMsg(e) }),
  })
  const del = useMutation({
    mutationFn: () => api.deleteToken(revoke!.id),
    onSuccess: () => {
      toast.success(`Revoked “${revoke?.name}”`)
      setRevoke(null)
      qc.invalidateQueries({ queryKey: ['tokens'] })
    },
    onError: (e) => toast.error('Could not revoke the token', { description: errMsg(e) }),
  })
  const tokens = q.data ?? []
  const forbidden = q.error instanceof ApiError && (q.error.status === 403 || q.error.status === 401)

  return (
    <Card>
      <div className="border-b border-line px-5 py-4">
        <div className="text-[14px] font-semibold text-fg">API tokens</div>
        <div className="text-[12.5px] text-fg-3">For MCP agents (Claude Code, Codex …), scripts and automations. A token acts with the rights of the member who created it.</div>
      </div>
      {!admin || forbidden ? (
        <div className="px-5 py-6 text-[13px] text-fg-3">Only admins can see and create API tokens.</div>
      ) : (
        <>
          <form
            className="flex flex-wrap items-end gap-2 border-b border-line px-5 py-4"
            onSubmit={(e) => {
              e.preventDefault()
              if (name.trim()) create.mutate()
            }}
          >
            <Field label="New token name" className="min-w-56 flex-1">
              <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="e.g. Claude Code on Nikos' laptop" icon={<KeyRound />} />
            </Field>
            <Button type="submit" variant="primary" icon={<Plus className="size-4" />} disabled={!name.trim()} loading={create.isPending}>
              Create token
            </Button>
          </form>
          {q.isLoading ? (
            <div className="space-y-2 p-5">
              <Skeleton className="h-10" />
            </div>
          ) : q.error ? (
            <ErrorState error={q.error} onRetry={() => q.refetch()} />
          ) : tokens.length === 0 ? (
            <div className="px-5 py-6 text-[13px] text-fg-3">No tokens yet.</div>
          ) : (
            <ul className="divide-y divide-[var(--line)]">
              {tokens.map((t) => (
                <li key={t.id} className="flex items-center gap-3 px-5 py-3">
                  <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-surface-3 text-fg-3">
                    <KeyRound className="size-4" />
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-[13.5px] font-medium text-fg">{t.name}</div>
                    <div className="truncate text-[12px] text-fg-3">
                      <span className="font-mono">{t.prefix}…</span> · created {date(t.createdAt)} · {t.lastUsedAt ? `last used ${ago(t.lastUsedAt)}` : 'never used'}
                    </div>
                  </div>
                  <Button size="sm" variant="ghost" className="text-critical-text" onClick={() => setRevoke(t)}>
                    Revoke
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </>
      )}

      <Dialog
        open={!!created}
        onOpenChange={(v) => !v && setCreated(null)}
        title="Copy your new token"
        description="This is the only time the full token is shown. Store it in your agent's config or a password manager."
        footer={
          <Button variant="primary" onClick={() => setCreated(null)}>
            I have copied it
          </Button>
        }
      >
        {created && (
          <div className="space-y-3">
            <div className="flex items-center gap-2 rounded-xl border border-[color-mix(in_oklab,var(--accent),transparent_50%)] bg-accent-soft px-3 py-3">
              <code className="min-w-0 flex-1 font-mono text-[13px] break-all text-fg">{created.token}</code>
              <CopyButton text={created.token} />
            </div>
            <p className="text-[12.5px] text-fg-3">
              Use it as <Code>--token</Code> for <Code>kleos mcp</Code> or as the header <Code>Authorization: Bearer &lt;token&gt;</Code>. The AI Hub
              → AI agents tab has ready-made snippets.
            </p>
          </div>
        )}
      </Dialog>

      <Dialog
        open={!!revoke}
        onOpenChange={(v) => !v && setRevoke(null)}
        size="sm"
        title={`Revoke “${revoke?.name ?? ''}”?`}
        description="Agents and scripts that use it stop working immediately."
        footer={
          <>
            <Button variant="ghost" onClick={() => setRevoke(null)}>
              Cancel
            </Button>
            <Button variant="danger" loading={del.isPending} onClick={() => del.mutate()}>
              Revoke
            </Button>
          </>
        }
      >
        <p className="text-[13px] text-fg-2">This cannot be undone - create a new token if you need access again.</p>
      </Dialog>
    </Card>
  )
}

/* ------------------------------------------------------------------ */

export function TeamTab() {
  const me = useMe()
  const sys = useQuery({ queryKey: ['system'], queryFn: api.system, staleTime: 30_000 })
  if (me.isLoading) return <Skeleton className="h-[620px]" />
  const team = me.data?.mode === 'team'
  const port = (() => {
    try {
      return new URL(sys.data?.baseUrl || window.location.origin).port || '8642'
    } catch {
      return '8642'
    }
  })()

  return (
    <div className="space-y-8">
      <SettingsSection
        title="Access mode"
        description={
          <>
            <p>
              <b className="text-fg-2">Open</b> - a single local user, no sign-in. Right for one PC.
            </p>
            <p>
              <b className="text-fg-2">Team</b> - everyone signs in. It turns on automatically once the first account exists.
            </p>
          </>
        }
      >
        <Card className="p-5">
          <div className="flex items-start gap-4">
            <span className="flex size-11 shrink-0 items-center justify-center rounded-xl bg-surface-3 text-fg-2">
              {team ? <ShieldCheck className="size-5" /> : <Users className="size-5" />}
            </span>
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-2">
                <span className="text-[15px] font-semibold text-fg">{team ? 'Team mode' : 'Open mode'}</span>
                <Badge tone={team ? 'good' : 'neutral'}>{team ? 'Sign-in required' : 'No sign-in'}</Badge>
              </div>
              <p className="mt-1 text-[13px] text-fg-2">
                {team
                  ? `Signed in as ${me.data?.user?.name ?? '…'} (${me.data?.user?.role ?? '…'}). Roles: admin manages settings, keys and the team; editors audit, generate and publish; viewers read.`
                  : 'Anyone who can open this address uses the studio as admin. That is fine while it only listens on this PC (127.0.0.1).'}
              </p>
            </div>
          </div>
          {!team && (
            <Callout tone="warning" className="mt-4" title="Creating the first account turns on sign-in">
              That account becomes the admin and you are signed in with it right away. From then on every visitor needs an account.
            </Callout>
          )}
        </Card>
      </SettingsSection>

      <SettingsSection title="Members" description={<p>Each person gets their own login, color and activity trail.</p>}>
        <UsersCard team={team} />
      </SettingsSection>

      <SettingsSection
        title="API tokens"
        description={
          <p>
            Tokens let AI agents and scripts use the studio without a browser session. Needed only in team mode - while there are no accounts, no token is required.
          </p>
        }
      >
        <TokensCard />
      </SettingsSection>

      <SettingsSection
        title="Share with a co-developer"
        description={<p>Run the studio on one PC (or a small server) and let the team use it from their browsers.</p>}
      >
        <Card className="space-y-4 p-5">
          <Steps
            items={[
              <>
                On the PC that keeps the data, start the studio for the whole network:
                <CodeBlock className="mt-2" code={`kleos --host 0.0.0.0 --port ${port}`} />
              </>,
              <>Create an account for yourself (admin) and one per teammate above - sign-in turns on.</>,
              <>
                Find the PC's address with <Code>ipconfig</Code> (Windows) or <Code>ip a</Code> (Linux), e.g. <Code>192.168.1.20</Code>.
              </>,
              <>
                Teammates open <Code>{`http://<ip>:${port}`}</Code> and sign in. Allow the port in Windows Firewall when asked.
              </>,
              <>
                For agents on their laptops: create a token above and use{' '}
                <Code>{`kleos mcp --url http://<ip>:${port} --token <TOKEN>`}</Code>.
              </>,
            ]}
          />
          <p className="flex items-start gap-2 text-[12px] text-fg-3">
            <Network className="mt-0.5 size-3.5 shrink-0" />
            Over the internet, put it behind a VPN (Tailscale, ZeroTier) or an HTTPS reverse proxy - never expose it directly.
          </p>
        </Card>
      </SettingsSection>
    </div>
  )
}
