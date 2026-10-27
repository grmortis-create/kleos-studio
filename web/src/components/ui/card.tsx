import type { HTMLAttributes, ReactNode } from 'react'
import { cn } from '@/lib/format'

export function Card({ className, ...rest }: HTMLAttributes<HTMLDivElement>) {
  return <div className={cn('card', className)} {...rest} />
}

export interface CardHeaderProps {
  title: ReactNode
  subtitle?: ReactNode
  icon?: ReactNode
  actions?: ReactNode
  className?: string
}

/** Header row of a card: title (sentence case), optional subtitle and actions. */
export function CardHeader({ title, subtitle, icon, actions, className }: CardHeaderProps) {
  return (
    <div className={cn('flex items-start justify-between gap-3 px-5 pt-4 pb-3', className)}>
      <div className="flex min-w-0 items-start gap-2.5">
        {icon && <div className="mt-0.5 text-fg-3">{icon}</div>}
        <div className="min-w-0">
          <h3 className="truncate text-[14px] font-semibold text-fg">{title}</h3>
          {subtitle && <p className="mt-0.5 text-[12.5px] text-fg-3">{subtitle}</p>}
        </div>
      </div>
      {actions && <div className="flex shrink-0 items-center gap-1.5">{actions}</div>}
    </div>
  )
}

export function CardBody({ className, ...rest }: HTMLAttributes<HTMLDivElement>) {
  return <div className={cn('px-5 pb-5', className)} {...rest} />
}

/** Page title block. */
export function PageHeader({
  title,
  subtitle,
  actions,
  eyebrow,
  className,
}: {
  title: ReactNode
  subtitle?: ReactNode
  actions?: ReactNode
  eyebrow?: ReactNode
  className?: string
}) {
  return (
    <div className={cn('mb-6 flex flex-wrap items-end justify-between gap-4', className)}>
      <div className="min-w-0">
        {eyebrow && <div className="mb-1.5 text-[11.5px] font-semibold tracking-[0.08em] text-fg-3 uppercase">{eyebrow}</div>}
        <h1 className="text-[26px] leading-tight font-semibold tracking-[-0.015em] text-fg">{title}</h1>
        {subtitle && <p className="mt-1.5 max-w-3xl text-[14px] text-fg-2">{subtitle}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </div>
  )
}

/** A labelled group inside a page. */
export function Section({ title, actions, children, className }: { title?: ReactNode; actions?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <section className={cn('space-y-3', className)}>
      {(title || actions) && (
        <div className="flex items-center justify-between gap-3">
          {title && <h2 className="text-[13px] font-semibold tracking-[0.04em] text-fg-3 uppercase">{title}</h2>}
          {actions}
        </div>
      )}
      {children}
    </section>
  )
}
