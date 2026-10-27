import { forwardRef, useId, type InputHTMLAttributes, type ReactNode, type TextareaHTMLAttributes } from 'react'
import * as RSelect from '@radix-ui/react-select'
import * as RSwitch from '@radix-ui/react-switch'
import * as RCheckbox from '@radix-ui/react-checkbox'
import * as RSlider from '@radix-ui/react-slider'
import { Check, ChevronDown } from 'lucide-react'
import { cn } from '@/lib/format'

const fieldBase =
  'w-full rounded-lg border border-line bg-surface-2 text-fg placeholder:text-fg-3 transition-colors hover:border-line-strong focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/25 disabled:opacity-60'

export interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  icon?: ReactNode
  right?: ReactNode
  inputSize?: 'sm' | 'md' | 'lg'
}

export const Input = forwardRef<HTMLInputElement, InputProps>(function Input({ icon, right, className, inputSize = 'md', ...rest }, ref) {
  const h = inputSize === 'sm' ? 'h-8 text-[13px]' : inputSize === 'lg' ? 'h-11 text-[15px]' : 'h-9 text-sm'
  if (!icon && !right) return <input ref={ref} className={cn(fieldBase, h, 'px-3', className)} {...rest} />
  return (
    <div className={cn('relative flex items-center', className)}>
      {icon && <span className="pointer-events-none absolute left-3 text-fg-3 [&>svg]:size-4">{icon}</span>}
      <input ref={ref} className={cn(fieldBase, h, icon ? 'pl-9' : 'pl-3', right ? 'pr-10' : 'pr-3')} {...rest} />
      {right && <span className="absolute right-2 flex items-center">{right}</span>}
    </div>
  )
})

export const Textarea = forwardRef<HTMLTextAreaElement, TextareaHTMLAttributes<HTMLTextAreaElement>>(function Textarea(
  { className, ...rest },
  ref,
) {
  return <textarea ref={ref} className={cn(fieldBase, 'min-h-24 px-3 py-2 text-sm leading-relaxed', className)} {...rest} />
})

export function Field({
  label,
  hint,
  error,
  children,
  className,
  right,
}: {
  label?: ReactNode
  hint?: ReactNode
  error?: ReactNode
  children: ReactNode
  className?: string
  right?: ReactNode
}) {
  return (
    <label className={cn('block space-y-1.5', className)}>
      {(label || right) && (
        <span className="flex items-center justify-between gap-2">
          <span className="text-[12.5px] font-medium text-fg-2">{label}</span>
          {right}
        </span>
      )}
      {children}
      {error ? <span className="block text-xs text-critical-text">{error}</span> : hint ? <span className="block text-xs text-fg-3">{hint}</span> : null}
    </label>
  )
}

export interface SelectOption {
  value: string
  label: ReactNode
  hint?: ReactNode
  disabled?: boolean
}

export function Select({
  value,
  onChange,
  options,
  placeholder = 'Choose…',
  className,
  size = 'md',
  disabled,
  ariaLabel,
}: {
  value?: string
  onChange: (v: string) => void
  options: SelectOption[]
  placeholder?: string
  className?: string
  size?: 'sm' | 'md'
  disabled?: boolean
  ariaLabel?: string
}) {
  return (
    <RSelect.Root value={value || undefined} onValueChange={onChange} disabled={disabled}>
      <RSelect.Trigger
        aria-label={ariaLabel}
        className={cn(fieldBase, 'flex items-center justify-between gap-2 px-3 text-left', size === 'sm' ? 'h-8 text-[13px]' : 'h-9 text-sm', className)}
      >
        <span className="truncate">
          <RSelect.Value placeholder={<span className="text-fg-3">{placeholder}</span>} />
        </span>
        <RSelect.Icon>
          <ChevronDown className="size-4 text-fg-3" />
        </RSelect.Icon>
      </RSelect.Trigger>
      <RSelect.Portal>
        <RSelect.Content
          position="popper"
          sideOffset={6}
          className="z-[80] max-h-[min(380px,var(--radix-select-content-available-height))] min-w-[var(--radix-select-trigger-width)] overflow-hidden rounded-xl border border-line-strong bg-surface-2 p-1 shadow-2xl animate-fade-in"
        >
          <RSelect.Viewport>
            {options.map((o) => (
              <RSelect.Item
                key={o.value}
                value={o.value}
                disabled={o.disabled}
                className="relative flex cursor-pointer items-center gap-2 rounded-lg py-2 pr-3 pl-8 text-sm text-fg outline-none select-none data-[disabled]:opacity-40 data-[highlighted]:bg-surface-3"
              >
                <RSelect.ItemIndicator className="absolute left-2.5">
                  <Check className="size-4 text-accent" strokeWidth={2.5} />
                </RSelect.ItemIndicator>
                <div className="min-w-0">
                  <RSelect.ItemText>{o.label}</RSelect.ItemText>
                  {o.hint && <div className="text-xs text-fg-3">{o.hint}</div>}
                </div>
              </RSelect.Item>
            ))}
          </RSelect.Viewport>
        </RSelect.Content>
      </RSelect.Portal>
    </RSelect.Root>
  )
}

export function Switch({
  checked,
  onChange,
  label,
  hint,
  disabled,
  className,
}: {
  checked: boolean
  onChange: (v: boolean) => void
  label?: ReactNode
  hint?: ReactNode
  disabled?: boolean
  className?: string
}) {
  const id = useId()
  return (
    <div className={cn('flex items-start justify-between gap-4', className)}>
      {(label || hint) && (
        <label htmlFor={id} className="min-w-0 cursor-pointer">
          {label && <div className="text-sm font-medium text-fg">{label}</div>}
          {hint && <div className="text-xs text-fg-3">{hint}</div>}
        </label>
      )}
      <RSwitch.Root
        id={id}
        checked={checked}
        onCheckedChange={onChange}
        disabled={disabled}
        className="relative h-[22px] w-[38px] shrink-0 rounded-full border border-line-strong bg-surface-3 transition-colors data-[state=checked]:border-accent data-[state=checked]:bg-accent disabled:opacity-50"
      >
        <RSwitch.Thumb className="block size-4 translate-x-[2px] rounded-full bg-white shadow transition-transform data-[state=checked]:translate-x-[18px]" />
      </RSwitch.Root>
    </div>
  )
}

export function Checkbox({
  checked,
  onChange,
  label,
  className,
  disabled,
}: {
  checked: boolean | 'indeterminate'
  onChange: (v: boolean) => void
  label?: ReactNode
  className?: string
  disabled?: boolean
}) {
  const id = useId()
  return (
    <div className={cn('flex items-center gap-2', className)}>
      <RCheckbox.Root
        id={id}
        checked={checked}
        disabled={disabled}
        onCheckedChange={(v) => onChange(v === true)}
        className="flex size-[18px] shrink-0 items-center justify-center rounded-[5px] border border-line-strong bg-surface-2 transition-colors data-[state=checked]:border-accent data-[state=checked]:bg-accent data-[state=indeterminate]:border-accent data-[state=indeterminate]:bg-accent"
      >
        <RCheckbox.Indicator>
          {checked === 'indeterminate' ? (
            <span className="block h-[2px] w-2.5 rounded bg-white" />
          ) : (
            <Check className="size-3.5 text-white" strokeWidth={3} />
          )}
        </RCheckbox.Indicator>
      </RCheckbox.Root>
      {label && (
        <label htmlFor={id} className="cursor-pointer text-sm text-fg-2 select-none">
          {label}
        </label>
      )}
    </div>
  )
}

export function Slider({
  value,
  onChange,
  min = 0,
  max = 100,
  step = 1,
  className,
  ariaLabel,
}: {
  value: number
  onChange: (v: number) => void
  min?: number
  max?: number
  step?: number
  className?: string
  ariaLabel?: string
}) {
  return (
    <RSlider.Root
      value={[value]}
      onValueChange={(v) => onChange(v[0])}
      min={min}
      max={max}
      step={step}
      aria-label={ariaLabel}
      className={cn('relative flex h-5 w-full touch-none items-center select-none', className)}
    >
      <RSlider.Track className="relative h-1.5 grow overflow-hidden rounded-full bg-surface-3">
        <RSlider.Range className="absolute h-full rounded-full bg-accent" />
      </RSlider.Track>
      <RSlider.Thumb className="block size-4 rounded-full border-2 border-accent bg-white shadow focus:ring-4 focus:ring-accent/25 focus:outline-none" />
    </RSlider.Root>
  )
}

/** Segmented control (single choice among few options). */
export function Segmented<T extends string>({
  value,
  onChange,
  options,
  size = 'md',
  className,
}: {
  value: T
  onChange: (v: T) => void
  options: { value: T; label: ReactNode; icon?: ReactNode }[]
  size?: 'sm' | 'md'
  className?: string
}) {
  return (
    <div role="radiogroup" className={cn('inline-flex rounded-lg border border-line bg-surface-2 p-0.5', className)}>
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={value === o.value}
          onClick={() => onChange(o.value)}
          className={cn(
            'inline-flex items-center gap-1.5 rounded-md font-medium whitespace-nowrap transition-colors',
            size === 'sm' ? 'h-7 px-2.5 text-xs' : 'h-8 px-3 text-[13px]',
            value === o.value ? 'bg-surface-3 text-fg shadow-sm' : 'text-fg-3 hover:text-fg',
          )}
        >
          {o.icon}
          {o.label}
        </button>
      ))}
    </div>
  )
}

/** Tag input: type and press Enter / comma. */
export function TagInput({
  value,
  onChange,
  placeholder = 'Add and press Enter',
  className,
}: {
  value: string[]
  onChange: (v: string[]) => void
  placeholder?: string
  className?: string
}) {
  return (
    <div className={cn(fieldBase, 'flex min-h-9 flex-wrap items-center gap-1.5 px-2 py-1.5', className)}>
      {value.map((t, i) => (
        <span key={`${t}-${i}`} className="inline-flex items-center gap-1 rounded-md bg-surface-3 px-2 py-0.5 text-[12.5px] text-fg">
          {t}
          <button
            type="button"
            aria-label={`Remove ${t}`}
            className="text-fg-3 hover:text-fg"
            onClick={() => onChange(value.filter((_, j) => j !== i))}
          >
            ×
          </button>
        </span>
      ))}
      <input
        className="min-w-24 flex-1 bg-transparent text-sm text-fg outline-none placeholder:text-fg-3"
        placeholder={placeholder}
        onKeyDown={(e) => {
          const el = e.currentTarget
          if ((e.key === 'Enter' || e.key === ',') && el.value.trim()) {
            e.preventDefault()
            const parts = el.value.split(',').map((s) => s.trim()).filter(Boolean)
            onChange([...value, ...parts.filter((p) => !value.includes(p))])
            el.value = ''
          } else if (e.key === 'Backspace' && !el.value && value.length) {
            onChange(value.slice(0, -1))
          }
        }}
        onPaste={(e) => {
          const text = e.clipboardData.getData('text')
          if (text.includes(',')) {
            e.preventDefault()
            const parts = text.split(',').map((s) => s.trim()).filter(Boolean)
            onChange([...value, ...parts.filter((p) => !value.includes(p))])
          }
        }}
      />
    </div>
  )
}
