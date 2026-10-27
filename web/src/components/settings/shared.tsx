// Settings building blocks: the settings draft hook (load, diff, save), the
// sticky save bar, the two-column settings section and small helpers.
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Check, CircleAlert, Info, Lock, TriangleAlert } from 'lucide-react'
import { api } from '@/lib/api'
import { cn } from '@/lib/format'
import { useHotkey } from '@/lib/hooks'
import type { Settings } from '@/lib/types'
import { Button, Card, Tooltip } from '@/components/ui'

export function useSettings() {
  return useQuery({ queryKey: ['settings'], queryFn: api.settings, staleTime: 30_000 })
}

export function useMe() {
  return useQuery({ queryKey: ['me'], queryFn: api.me, staleTime: 60_000 })
}

/** True when the current user may change studio settings (open mode or admin). */
export function useIsAdmin(): boolean {
  const me = useMe()
  if (!me.data) return true // the server enforces it anyway
  return me.data.mode === 'open' || me.data.user?.role === 'admin'
}

function pick<K extends keyof Settings>(s: Settings, keys: readonly K[]): Pick<Settings, K> {
  const out = {} as Pick<Settings, K>
  for (const k of keys) out[k] = s[k]
  return out
}

const same = (a: unknown, b: unknown) => JSON.stringify(a ?? null) === JSON.stringify(b ?? null)

/**
 * Local draft of a subset of the settings. Only changed keys are sent on save
 * (so tabs never overwrite each other), the cache is updated with the answer.
 */
export function useSettingsForm<K extends keyof Settings>(keys: readonly K[]) {
  const q = useSettings()
  const qc = useQueryClient()
  const base = useMemo(() => (q.data ? pick(q.data, keys) : null), [q.data]) // eslint-disable-line react-hooks/exhaustive-deps
  const [draft, setDraft] = useState<Pick<Settings, K> | null>(null)
  const dirtyRef = useRef(false)

  const dirtyKeys = useMemo(() => (draft && base ? keys.filter((k) => !same(draft[k], base[k])) : []), [draft, base]) // eslint-disable-line react-hooks/exhaustive-deps
  const dirty = dirtyKeys.length > 0
  dirtyRef.current = dirty

  // Sync the draft with the server value unless the user is editing.
  useEffect(() => {
    if (base && (!draft || !dirtyRef.current)) setDraft(base)
  }, [base]) // eslint-disable-line react-hooks/exhaustive-deps

  const m = useMutation({
    mutationFn: (patch: Partial<Settings>) => api.saveSettings(patch),
    onSuccess: (s) => {
      qc.setQueryData(['settings'], s)
      setDraft(pick(s, keys))
      qc.invalidateQueries({ queryKey: ['system'] })
    },
  })

  const save = async (extra: Partial<Settings> = {}, okMessage = 'Settings saved') => {
    if (!draft) return null
    const patch: Partial<Settings> = { ...extra }
    for (const k of dirtyKeys) (patch as Record<string, unknown>)[k as string] = draft[k]
    if (!Object.keys(patch).length) return null
    try {
      const s = await m.mutateAsync(patch)
      toast.success(okMessage)
      return s
    } catch (e) {
      toast.error('Could not save the settings', { description: e instanceof Error ? e.message : String(e) })
      return null
    }
  }

  return {
    query: q,
    settings: q.data,
    draft,
    set: (patch: Partial<Pick<Settings, K>>) => setDraft((d) => (d ? { ...d, ...patch } : d)),
    dirty,
    reset: () => setDraft(base),
    save,
    saving: m.isPending,
  }
}

/** Two-column settings block: explanation on the left, the form card on the right. */
export function SettingsSection({
  title,
  description,
  children,
  aside,
  className,
}: {
  title: ReactNode
  description?: ReactNode
  children: ReactNode
  aside?: ReactNode
  className?: string
}) {
  return (
    <section className={cn('grid grid-cols-12 gap-x-8 gap-y-3', className)}>
      <div className="col-span-12 lg:col-span-4">
        <h2 className="text-[15px] font-semibold text-fg">{title}</h2>
        {description && <div className="mt-1.5 space-y-2 text-[13px] leading-relaxed text-fg-3">{description}</div>}
        {aside && <div className="mt-4">{aside}</div>}
      </div>
      <div className="col-span-12 min-w-0 lg:col-span-8">{children}</div>
    </section>
  )
}

/** Card used as the form surface of a settings section. */
export function FormCard({ children, className }: { children: ReactNode; className?: string }) {
  return <Card className={cn('space-y-5 p-5', className)}>{children}</Card>
}

/** Sticky footer with dirty state, discard and save (Ctrl+S). */
export function SaveBar({
  dirty,
  saving,
  onSave,
  onReset,
  label = 'Save changes',
}: {
  dirty: boolean
  saving?: boolean
  onSave: () => void
  onReset: () => void
  label?: string
}) {
  const admin = useIsAdmin()
  useHotkey('mod+s', (e) => {
    e.preventDefault()
    if (dirty && admin && !saving) onSave()
  })
  const saveBtn = (
    <Button variant="primary" onClick={onSave} disabled={!dirty || !admin} loading={saving} icon={!admin ? <Lock className="size-4" /> : undefined}>
      {label}
    </Button>
  )
  return (
    <div className="sticky bottom-0 z-20 -mx-2 mt-6 px-2 pb-3">
      <div
        className={cn(
          'flex items-center gap-3 rounded-xl border bg-[color-mix(in_oklab,var(--surface),transparent_8%)] px-4 py-2.5 shadow-[var(--shadow)] backdrop-blur-xl transition-colors',
          dirty ? 'border-[color-mix(in_oklab,var(--accent),transparent_55%)]' : 'border-line',
        )}
      >
        {dirty ? (
          <span className="flex items-center gap-2 text-[13px] font-medium text-fg">
            <span className="size-2 rounded-full bg-accent animate-pulse-soft" />
            Unsaved changes
          </span>
        ) : (
          <span className="flex items-center gap-2 text-[13px] text-fg-3">
            <Check className="size-4 text-good-text" />
            All changes saved
          </span>
        )}
        <span className="hidden text-[11.5px] text-fg-3 sm:inline">Ctrl+S</span>
        <div className="flex-1" />
        <Button variant="ghost" onClick={onReset} disabled={!dirty || saving}>
          Discard
        </Button>
        {admin ? saveBtn : <Tooltip content="Only admins can change studio settings.">{saveBtn}</Tooltip>}
      </div>
    </div>
  )
}

/** Inline callout (info / warning / danger / success). */
export function Callout({
  tone = 'info',
  title,
  children,
  icon,
  className,
  action,
}: {
  tone?: 'info' | 'warning' | 'danger' | 'success'
  title?: ReactNode
  children?: ReactNode
  icon?: ReactNode
  className?: string
  action?: ReactNode
}) {
  const styles = {
    info: { box: 'border-line bg-surface-2', icon: <Info className="size-4 text-fg-3" /> },
    warning: {
      box: 'border-[color-mix(in_oklab,var(--warning),transparent_60%)] bg-[color-mix(in_oklab,var(--warning),transparent_92%)]',
      icon: <TriangleAlert className="size-4 text-[color-mix(in_oklab,var(--warning),var(--fg)_25%)]" />,
    },
    danger: {
      box: 'border-[color-mix(in_oklab,var(--critical),transparent_60%)] bg-[color-mix(in_oklab,var(--critical),transparent_92%)]',
      icon: <CircleAlert className="size-4 text-critical-text" />,
    },
    success: {
      box: 'border-[color-mix(in_oklab,var(--good),transparent_60%)] bg-[color-mix(in_oklab,var(--good),transparent_92%)]',
      icon: <Check className="size-4 text-good-text" />,
    },
  }[tone]
  return (
    <div role={tone === 'danger' ? 'alert' : undefined} className={cn('flex items-start gap-3 rounded-xl border px-4 py-3', styles.box, className)}>
      <span className="mt-0.5 shrink-0">{icon ?? styles.icon}</span>
      <div className="min-w-0 flex-1 text-[13px] leading-relaxed text-fg-2">
        {title && <div className="font-semibold text-fg">{title}</div>}
        {children}
      </div>
      {action && <div className="shrink-0">{action}</div>}
    </div>
  )
}

/** Numbered how-to steps. */
export function Steps({ items, className }: { items: ReactNode[]; className?: string }) {
  return (
    <ol className={cn('space-y-2.5', className)}>
      {items.map((it, i) => (
        <li key={i} className="flex gap-3 text-[13px] leading-relaxed text-fg-2">
          <span className="mt-px flex size-5 shrink-0 items-center justify-center rounded-full bg-surface-3 text-[11px] font-semibold text-fg-2 tabular">
            {i + 1}
          </span>
          <div className="min-w-0 flex-1">{it}</div>
        </li>
      ))}
    </ol>
  )
}

/** External link with an arrow, opens in a new tab. */
export function ExtLink({ href, children, className }: { href: string; children: ReactNode; className?: string }) {
  return (
    <a href={href} target="_blank" rel="noreferrer" className={cn('font-medium text-accent hover:underline', className)}>
      {children}
      <span aria-hidden> ↗</span>
    </a>
  )
}

/** Small inline code. */
export function Code({ children }: { children: ReactNode }) {
  return <code className="rounded bg-surface-3 px-1 py-px font-mono text-[0.92em] text-fg">{children}</code>
}

/** Live dot + label for a service status. */
export function LiveDot({ state, label }: { state: 'online' | 'offline' | 'checking' | 'warning'; label: ReactNode }) {
  const color = { online: 'var(--good)', offline: 'var(--critical)', checking: 'var(--fg-3)', warning: 'var(--warning)' }[state]
  return (
    <span className="inline-flex items-center gap-2 text-[12.5px] font-medium text-fg-2">
      <span className="relative flex size-2.5">
        {state === 'online' && <span className="absolute inset-0 animate-ping rounded-full opacity-40" style={{ background: color }} />}
        <span className={cn('relative size-2.5 rounded-full', state === 'checking' && 'animate-pulse-soft')} style={{ background: color }} />
      </span>
      {label}
    </span>
  )
}
