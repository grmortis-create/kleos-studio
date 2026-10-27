import type { ReactNode } from 'react'
import * as RProgress from '@radix-ui/react-progress'
import * as RTabs from '@radix-ui/react-tabs'
import { AlertTriangle, Check, Copy, Loader2 } from 'lucide-react'
import { cn } from '@/lib/format'
import { useCopy } from '@/lib/hooks'
import { Button } from './button'

type Tone = 'neutral' | 'accent' | 'good' | 'warning' | 'serious' | 'critical' | 'info'

const tones: Record<Tone, string> = {
  neutral: 'bg-surface-3 text-fg-2 border-line',
  accent: 'bg-accent-soft text-accent border-transparent',
  good: 'bg-[color-mix(in_oklab,var(--good),transparent_86%)] text-good-text border-transparent',
  warning: 'bg-[color-mix(in_oklab,var(--warning),transparent_86%)] text-[color-mix(in_oklab,var(--warning),var(--fg)_25%)] border-transparent',
  serious: 'bg-[color-mix(in_oklab,var(--serious),transparent_86%)] text-[color-mix(in_oklab,var(--serious),var(--fg)_25%)] border-transparent',
  critical: 'bg-[color-mix(in_oklab,var(--critical),transparent_86%)] text-critical-text border-transparent',
  info: 'bg-[color-mix(in_oklab,var(--s1),transparent_86%)] text-[color-mix(in_oklab,var(--s1),var(--fg)_30%)] border-transparent',
}

export function Badge({
  children,
  tone = 'neutral',
  className,
  icon,
  dot,
}: {
  children: ReactNode
  tone?: Tone
  className?: string
  icon?: ReactNode
  dot?: string
}) {
  return (
    <span
      className={cn(
        'inline-flex h-[22px] items-center gap-1 rounded-md border px-1.5 text-[11.5px] font-medium whitespace-nowrap [&>svg]:size-3.5',
        tones[tone],
        className,
      )}
    >
      {dot && <span className="size-1.5 rounded-full" style={{ background: dot }} />}
      {icon}
      {children}
    </span>
  )
}

export function Spinner({ className }: { className?: string }) {
  return <Loader2 className={cn('size-4 animate-spin text-fg-3', className)} />
}

export function Skeleton({ className }: { className?: string }) {
  return <div className={cn('skeleton', className)} />
}

export function EmptyState({
  icon,
  title,
  description,
  action,
  className,
}: {
  icon?: ReactNode
  title: ReactNode
  description?: ReactNode
  action?: ReactNode
  className?: string
}) {
  return (
    <div className={cn('flex flex-col items-center justify-center px-6 py-14 text-center', className)}>
      {icon && (
        <div className="mb-4 flex size-12 items-center justify-center rounded-2xl border border-line bg-surface-2 text-fg-3 [&>svg]:size-6">
          {icon}
        </div>
      )}
      <div className="text-[15px] font-semibold text-fg">{title}</div>
      {description && <p className="mt-1.5 max-w-md text-[13.5px] text-fg-3">{description}</p>}
      {action && <div className="mt-5">{action}</div>}
    </div>
  )
}

export function ErrorState({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const msg = error instanceof Error ? error.message : String(error ?? 'Something went wrong')
  return (
    <EmptyState
      icon={<AlertTriangle />}
      title="Could not load this"
      description={msg}
      action={onRetry && <Button onClick={onRetry}>Try again</Button>}
    />
  )
}

export function Progress({ value, className, color }: { value: number; className?: string; color?: string }) {
  const v = Math.max(0, Math.min(1, value || 0))
  return (
    <RProgress.Root value={v * 100} className={cn('relative h-1.5 w-full overflow-hidden rounded-full bg-surface-3', className)}>
      <RProgress.Indicator
        className="h-full rounded-full transition-[width] duration-500"
        style={{ width: `${v * 100}%`, background: color ?? 'var(--accent)' }}
      />
    </RProgress.Root>
  )
}

export function Kbd({ children }: { children: ReactNode }) {
  return (
    <kbd className="inline-flex h-5 min-w-5 items-center justify-center rounded border border-line-strong bg-surface-3 px-1 font-mono text-[10.5px] text-fg-3">
      {children}
    </kbd>
  )
}

export function Avatar({ src, name, size = 32, className, ring }: { src?: string; name: string; size?: number; className?: string; ring?: string }) {
  const initials = name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => Array.from(w)[0])
    .join('')
    .toUpperCase()
  return (
    <span
      className={cn('relative inline-flex shrink-0 items-center justify-center overflow-hidden rounded-full bg-surface-3 font-semibold text-fg-2', className)}
      style={{ width: size, height: size, fontSize: Math.max(10, size * 0.36), boxShadow: ring ? `0 0 0 2px var(--surface), 0 0 0 4px ${ring}` : undefined }}
    >
      {src ? (
        <img src={src} alt="" className="size-full object-cover" loading="lazy" referrerPolicy="no-referrer" />
      ) : (
        initials || '?'
      )}
    </span>
  )
}

export function CopyButton({ text, label = 'Copy', size = 'sm', variant = 'secondary', className }: { text: string; label?: string; size?: 'xs' | 'sm' | 'md'; variant?: 'secondary' | 'ghost' | 'outline'; className?: string }) {
  const [copied, copy] = useCopy()
  return (
    <Button
      size={size}
      variant={variant}
      className={className}
      onClick={(e) => {
        e.stopPropagation()
        copy(text)
      }}
      icon={copied ? <Check className="size-3.5 text-good-text" /> : <Copy className="size-3.5" />}
    >
      {copied ? 'Copied' : label}
    </Button>
  )
}

/** Code block with a copy button. */
export function CodeBlock({ code, className }: { code: string; className?: string }) {
  return (
    <div className={cn('group relative rounded-xl border border-line bg-surface-2', className)}>
      <pre className="overflow-x-auto p-3.5 pr-20 font-mono text-[12px] leading-relaxed text-fg-2">{code}</pre>
      <div className="absolute top-2 right-2">
        <CopyButton text={code} size="xs" />
      </div>
    </div>
  )
}

export interface TabItem {
  value: string
  label: ReactNode
  icon?: ReactNode
  count?: number
}

/** Underline tabs (controlled). Content is rendered by the caller. */
export function Tabs({
  value,
  onChange,
  items,
  className,
}: {
  value: string
  onChange: (v: string) => void
  items: TabItem[]
  className?: string
}) {
  return (
    <RTabs.Root value={value} onValueChange={onChange}>
      <RTabs.List className={cn('scroll-fade-x flex gap-1 overflow-x-auto border-b border-line', className)}>
        {items.map((t) => (
          <RTabs.Trigger
            key={t.value}
            value={t.value}
            className="relative inline-flex h-10 items-center gap-2 px-3 text-[13.5px] font-medium whitespace-nowrap text-fg-3 transition-colors outline-none hover:text-fg data-[state=active]:text-fg after:absolute after:inset-x-2 after:-bottom-px after:h-[2px] after:rounded-full after:bg-transparent data-[state=active]:after:bg-accent [&>svg]:size-4"
          >
            {t.icon}
            {t.label}
            {t.count !== undefined && (
              <span className="rounded-md bg-surface-3 px-1.5 text-[11px] tabular text-fg-3">{t.count}</span>
            )}
          </RTabs.Trigger>
        ))}
      </RTabs.List>
    </RTabs.Root>
  )
}

/** Small key/value row. */
export function Stat({ label, value, className }: { label: ReactNode; value: ReactNode; className?: string }) {
  return (
    <div className={cn('min-w-0', className)}>
      <div className="text-[11.5px] font-medium text-fg-3">{label}</div>
      <div className="mt-0.5 truncate text-[15px] font-semibold text-fg">{value}</div>
    </div>
  )
}
