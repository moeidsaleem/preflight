import * as RSelect from '@radix-ui/react-select'
import * as Popover from '@radix-ui/react-popover'
import * as Switch from '@radix-ui/react-switch'
import { Check, ChevronDown, Search } from 'lucide-react'
import { forwardRef, useId, useMemo, useState, type InputHTMLAttributes, type ReactNode, type TextareaHTMLAttributes } from 'react'
import { cn } from '@/lib/cn'

/* Bottom-line field, like the Auremin form: a hairline underline only, no box. */
const fieldBase =
  'w-full rounded-none border-0 border-b border-field bg-transparent px-0 text-[14px] text-ink placeholder:text-muted outline-none transition-colors duration-150 focus:border-accent focus:shadow-[0_1px_0_0_var(--accent)] focus-visible:outline-none disabled:opacity-60 aria-[invalid=true]:border-bad aria-[invalid=true]:shadow-[0_1px_0_0_var(--bad)]'

export const Input = forwardRef<HTMLInputElement, InputHTMLAttributes<HTMLInputElement>>(function Input({ className, ...p }, ref) {
  return <input ref={ref} className={cn(fieldBase, 'h-10 max-md:h-11', className)} {...p} />
})

export const Textarea = forwardRef<HTMLTextAreaElement, TextareaHTMLAttributes<HTMLTextAreaElement>>(function Textarea({ className, ...p }, ref) {
  return <textarea ref={ref} className={cn(fieldBase, 'min-h-20 py-2', className)} {...p} />
})

export function Field({ label, hint, error, children, htmlFor, className }: { label: ReactNode; hint?: ReactNode; error?: ReactNode; children: ReactNode; htmlFor?: string; className?: string }) {
  return (
    <div className={cn('flex flex-col gap-1.5', className)}>
      <label htmlFor={htmlFor} className="text-[12px] font-medium text-ink-2">{label}</label>
      {children}
      {hint && !error && <p className="text-[12px] text-muted">{hint}</p>}
      {error && <p role="alert" className="text-[12px] text-bad">{error}</p>}
    </div>
  )
}

export interface Option { value: string; label: string; hint?: string }

export function Select({ value, onValueChange, options, placeholder, id, 'aria-label': ariaLabel, className, disabled, testId }: { testId?: string; value: string; onValueChange: (v: string) => void; options: Option[]; placeholder?: string; id?: string; 'aria-label'?: string; className?: string; disabled?: boolean }) {
  return (
    <RSelect.Root value={value || undefined} onValueChange={onValueChange} disabled={disabled}>
      <RSelect.Trigger id={id} data-testid={testId} aria-label={ariaLabel} className={cn(fieldBase, 'inline-flex h-10 items-center justify-between gap-2 max-md:h-11 data-[placeholder]:text-muted', className)}>
        <RSelect.Value placeholder={placeholder ?? 'Select'} />
        <RSelect.Icon><ChevronDown size={14} strokeWidth={1.5} /></RSelect.Icon>
      </RSelect.Trigger>
      <RSelect.Portal>
        <RSelect.Content position="popper" sideOffset={4} className="z-50 max-h-72 min-w-[var(--radix-select-trigger-width)] overflow-hidden rounded-md border border-line-strong bg-surface">
          <RSelect.Viewport className="p-1">
            {options.map((o) => (
              <RSelect.Item key={o.value} value={o.value} className="relative flex min-h-9 cursor-pointer select-none items-center gap-2 rounded-sm py-1.5 ps-7 pe-3 text-[14px] text-ink outline-none data-[highlighted]:bg-accent-wash">
                <RSelect.ItemIndicator className="absolute start-2"><Check size={13} strokeWidth={1.75} /></RSelect.ItemIndicator>
                <RSelect.ItemText>{o.label}</RSelect.ItemText>
                {o.hint && <span className="ms-auto text-[12px] text-muted">{o.hint}</span>}
              </RSelect.Item>
            ))}
          </RSelect.Viewport>
        </RSelect.Content>
      </RSelect.Portal>
    </RSelect.Root>
  )
}

export function Combobox({ value, onValueChange, options, placeholder, searchPlaceholder = 'Search', emptyText = 'No match', id, 'aria-label': ariaLabel, className, testId }: { testId?: string; value: string; onValueChange: (v: string) => void; options: Option[]; placeholder?: string; searchPlaceholder?: string; emptyText?: string; id?: string; 'aria-label'?: string; className?: string }) {
  const [open, setOpen] = useState(false)
  const [q, setQ] = useState('')
  const listId = useId()
  const filtered = useMemo(() => options.filter((o) => (o.label + (o.hint ?? '')).toLowerCase().includes(q.toLowerCase())), [options, q])
  const current = options.find((o) => o.value === value)
  return (
    <Popover.Root open={open} onOpenChange={(o) => { setOpen(o); if (!o) setQ('') }}>
      <Popover.Trigger id={id} data-testid={testId} role="combobox" aria-expanded={open} aria-controls={listId} aria-label={ariaLabel} className={cn(fieldBase, 'inline-flex h-10 items-center justify-between gap-2 text-start max-md:h-11', !current && 'text-muted', className)}>
        <span className="truncate">{current?.label ?? placeholder ?? 'Select'}</span>
        <ChevronDown size={14} strokeWidth={1.5} />
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content align="start" sideOffset={4} className="z-50 w-[var(--radix-popover-trigger-width)] min-w-56 rounded-md border border-line-strong bg-surface">
          <div className="flex items-center gap-2 border-b border-line px-3">
            <Search size={14} strokeWidth={1.5} className="text-muted" />
            <input autoFocus value={q} onChange={(e) => setQ(e.target.value)} placeholder={searchPlaceholder} aria-label={searchPlaceholder} className="h-10 w-full bg-transparent text-[14px] outline-none placeholder:text-muted" />
          </div>
          <ul id={listId} role="listbox" className="scroll-y max-h-64 p-1">
            {filtered.length === 0 && <li className="px-3 py-3 text-[13px] text-muted">{emptyText}</li>}
            {filtered.map((o) => (
              <li key={o.value} role="option" aria-selected={o.value === value}>
                <button type="button" onClick={() => { onValueChange(o.value); setOpen(false) }} className="flex min-h-9 w-full items-center gap-2 rounded-sm px-2 text-start text-[14px] hover:bg-accent-wash focus-visible:bg-accent-wash">
                  <span className="w-4">{o.value === value && <Check size={13} strokeWidth={1.75} />}</span>
                  <span className="truncate">{o.label}</span>
                  {o.hint && <span className="ms-auto text-[12px] text-muted">{o.hint}</span>}
                </button>
              </li>
            ))}
          </ul>
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  )
}

export function Toggle({ checked, onCheckedChange, label, id, testId }: { testId?: string; checked: boolean; onCheckedChange: (v: boolean) => void; label: string; id?: string }) {
  return (
    <Switch.Root id={id} data-testid={testId} checked={checked} onCheckedChange={onCheckedChange} aria-label={label} className="relative h-5 w-9 shrink-0 rounded-sm border border-line-strong bg-surface-2 transition-colors data-[state=checked]:border-accent data-[state=checked]:bg-accent">
      <Switch.Thumb className="block size-3.5 translate-x-0.5 rounded-[2px] bg-ink-2 transition-transform data-[state=checked]:translate-x-[18px] data-[state=checked]:bg-on-accent rtl:-translate-x-0.5 rtl:data-[state=checked]:-translate-x-[18px]" />
    </Switch.Root>
  )
}
