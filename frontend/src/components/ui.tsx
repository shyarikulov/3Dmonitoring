import clsx from 'clsx'
import { X, Loader2, AlertTriangle, FlaskConical } from 'lucide-react'
import { useEffect, type ReactNode, type ButtonHTMLAttributes, type InputHTMLAttributes, type SelectHTMLAttributes } from 'react'
import { createPortal } from 'react-dom'
import { errorText } from '@/lib/api'
import { occupancyColor, severityColor, statusColor } from '@/lib/format'
import { useT } from '@/lib/i18n'
import type { Occupancy, Severity, Status } from '@/lib/types'

type BtnProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: 'primary' | 'ghost' | 'danger' | 'outline'
  size?: 'sm' | 'md'
  loading?: boolean
}

export function Button({ variant = 'outline', size = 'md', loading, className, children, disabled, ...rest }: BtnProps) {
  return (
    <button
      {...rest}
      disabled={disabled || loading}
      className={clsx(
        'inline-flex items-center justify-center gap-1.5 rounded-lg font-medium transition-all duration-150 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50 disabled:active:scale-100',
        size === 'sm' ? 'h-7 px-2.5 text-xs' : 'h-8 px-3.5 text-[13px]',
        variant === 'primary' && 'bg-gradient-to-b from-accent to-accent/80 text-[#0B0E14] shadow-[0_6px_20px_-8px_rgb(var(--accent)/0.8)] hover:brightness-110',
        variant === 'danger' && 'bg-bad/90 text-white shadow-[0_6px_20px_-8px_rgb(var(--bad)/0.8)] hover:bg-bad',
        variant === 'ghost' && 'text-muted hover:bg-panel2 hover:text-fg',
        variant === 'outline' && 'border border-line bg-panel hover:border-accent/40 hover:bg-panel2',
        className,
      )}
    >
      {loading && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
      {children}
    </button>
  )
}

export function Card({ title, actions, children, className, bodyClass }: { title?: ReactNode; actions?: ReactNode; children: ReactNode; className?: string; bodyClass?: string }) {
  return (
    <section className={clsx('glass-card rounded-2xl', className)}>
      {(title || actions) && (
        <header className="flex items-center justify-between gap-2 border-b border-line/60 px-4 py-3">
          <h3 className="text-[13px] font-semibold tracking-tight">{title}</h3>
          <div className="flex items-center gap-2">{actions}</div>
        </header>
      )}
      <div className={clsx('p-4', bodyClass)}>{children}</div>
    </section>
  )
}

export function Badge({ color, children, className }: { color?: string; children: ReactNode; className?: string }) {
  return (
    <span
      className={clsx('inline-flex items-center gap-1 whitespace-nowrap rounded-full px-2 py-0.5 text-[11px] font-medium', className)}
      style={color ? { background: color + '22', color, boxShadow: `inset 0 0 0 1px ${color}44` } : undefined}
    >
      {children}
    </span>
  )
}

export function StatusBadge({ status }: { status: Status }) {
  const t = useT()
  return (
    <Badge color={statusColor[status]}>
      <span className="h-1.5 w-1.5 rounded-full" style={{ background: statusColor[status] }} />
      {t(`st_${status}` as const)}
    </Badge>
  )
}

export function OccupancyBadge({ o }: { o: Occupancy }) {
  const t = useT()
  return <Badge color={occupancyColor[o]}>{t(`occ_${o}` as const)}</Badge>
}

export function SeverityBadge({ s }: { s: Severity }) {
  const t = useT()
  return <Badge color={severityColor[s]}>{t(`sev_${s}` as const)}</Badge>
}

/** Every simulated datum is visibly labeled — never shown as real. */
export function SimBadge({ show = true }: { show?: boolean }) {
  const t = useT()
  if (!show) return null
  return (
    <Badge color="#a855f7" className="uppercase">
      <FlaskConical className="h-3 w-3" />
      {t('simulated')}
    </Badge>
  )
}

export function Input(props: InputHTMLAttributes<HTMLInputElement>) {
  return <input {...props} className={clsx('input', props.className)} />
}

export function Select({ children, ...props }: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select {...props} className={clsx('input pr-7', props.className)}>
      {children}
    </select>
  )
}

export function Field({ label, children, hint, className }: { label: string; children: ReactNode; hint?: string; className?: string }) {
  return (
    <label className={clsx('block', className)}>
      <span className="label">{label}</span>
      {children}
      {hint && <span className="mt-1 block text-[11px] text-muted">{hint}</span>}
    </label>
  )
}

export function Check({ label, checked, onChange, disabled }: { label: string; checked: boolean; onChange: (v: boolean) => void; disabled?: boolean }) {
  return (
    <label className="inline-flex cursor-pointer items-center gap-2 select-none">
      <input type="checkbox" className="h-3.5 w-3.5 accent-[rgb(var(--accent))]" checked={checked} disabled={disabled} onChange={(e) => onChange(e.target.checked)} />
      <span>{label}</span>
    </label>
  )
}

export function Modal({ open, onClose, title, children, footer, wide }: { open: boolean; onClose: () => void; title: ReactNode; children: ReactNode; footer?: ReactNode; wide?: boolean }) {
  useEffect(() => {
    if (!open) return
    const h = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', h)
    return () => window.removeEventListener('keydown', h)
  }, [open, onClose])
  if (!open) return null
  return createPortal(
    <div className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-black/40 p-4 pt-[8vh] backdrop-blur-[2px]" onMouseDown={onClose}>
      <div className={clsx('glass-strong w-full rounded-2xl', wide ? 'max-w-3xl' : 'max-w-lg')} onMouseDown={(e) => e.stopPropagation()} role="dialog" aria-modal>
        <header className="flex items-center justify-between border-b border-line px-4 py-3">
          <h2 className="text-sm font-semibold">{title}</h2>
          <button className="text-muted hover:text-fg" onClick={onClose} aria-label="close">
            <X className="h-4 w-4" />
          </button>
        </header>
        <div className="max-h-[70vh] overflow-y-auto p-4">{children}</div>
        {footer && <footer className="flex justify-end gap-2 border-t border-line px-4 py-3">{footer}</footer>}
      </div>
    </div>,
    document.body,
  )
}

export function Drawer({ open, onClose, title, children, width = 'max-w-xl' }: { open: boolean; onClose: () => void; title: ReactNode; children: ReactNode; width?: string }) {
  useEffect(() => {
    if (!open) return
    const h = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', h)
    return () => window.removeEventListener('keydown', h)
  }, [open, onClose])
  if (!open) return null
  return createPortal(
    <div className="fixed inset-0 z-40 flex justify-end bg-black/30" onMouseDown={onClose}>
      <aside className={clsx('glass-strong flex h-full w-full flex-col rounded-l-2xl', width)} onMouseDown={(e) => e.stopPropagation()}>
        <header className="flex items-center justify-between border-b border-line px-4 py-3">
          <div className="min-w-0 text-sm font-semibold">{title}</div>
          <button className="text-muted hover:text-fg" onClick={onClose} aria-label="close">
            <X className="h-4 w-4" />
          </button>
        </header>
        <div className="flex-1 overflow-y-auto p-4">{children}</div>
      </aside>
    </div>,
    document.body,
  )
}

export function Spinner({ text }: { text?: string }) {
  const t = useT()
  return (
    <div className="flex items-center gap-2 p-6 text-muted">
      <Loader2 className="h-4 w-4 animate-spin" /> {text ?? t('loading')}
    </div>
  )
}

export function Empty({ text, children }: { text?: string; children?: ReactNode }) {
  const t = useT()
  return (
    <div className="flex flex-col items-center gap-2 p-8 text-center text-muted">
      <div>{text ?? t('no_data')}</div>
      {children}
    </div>
  )
}

export function ErrorBox({ error }: { error: unknown }) {
  if (!error) return null
  return (
    <div className="flex items-center gap-2 rounded-xl border border-bad/40 bg-bad/10 px-3 py-2 text-bad">
      <AlertTriangle className="h-4 w-4 shrink-0" /> {errorText(error)}
    </div>
  )
}

export function Notice({ children, tone = 'info' }: { children: ReactNode; tone?: 'info' | 'warn' }) {
  return (
    <div className={clsx('rounded-xl border px-3 py-2 text-[12px]', tone === 'warn' ? 'border-warn/40 bg-warn/10 text-warn' : 'border-accent/25 bg-accent/[0.08] text-fg/85')}>
      {children}
    </div>
  )
}

export function Stat({ label, value, color, hint, onClick }: { label: string; value: ReactNode; color?: string; hint?: ReactNode; onClick?: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={!onClick}
      className={clsx(
        'glass-card group relative overflow-hidden rounded-2xl p-4 text-left transition-all duration-200',
        onClick && 'hover:-translate-y-0.5 hover:border-accent/40',
      )}
    >
      {/* coloured glow keyed to the metric's status colour */}
      <span
        aria-hidden
        className="pointer-events-none absolute -right-8 -top-10 h-24 w-24 rounded-full opacity-25 blur-2xl transition-opacity group-hover:opacity-40"
        style={{ background: color ?? 'rgb(var(--accent))' }}
      />
      <div className="relative text-[11px] font-medium uppercase tracking-wide text-muted">{label}</div>
      <div className="relative mt-1.5 text-[26px] font-semibold leading-tight tracking-tight tabular-nums" style={color ? { color } : undefined}>
        {value}
      </div>
      {hint && <div className="relative mt-1 text-[11px] text-muted">{hint}</div>}
    </button>
  )
}

export function Tabs<T extends string>({ value, onChange, items }: { value: T; onChange: (v: T) => void; items: { id: T; label: ReactNode }[] }) {
  return (
    <div className="inline-flex max-w-full flex-wrap gap-1 rounded-full border border-line bg-panel p-1">
      {items.map((i) => (
        <button
          key={i.id}
          onClick={() => onChange(i.id)}
          className={clsx(
            'rounded-full px-3.5 py-1.5 text-[12.5px] font-medium transition-all',
            value === i.id ? 'bg-accent/90 text-[#0B0E14] shadow-[0_4px_14px_-6px_rgb(var(--accent)/0.9)]' : 'text-muted hover:bg-panel2 hover:text-fg',
          )}
        >
          {i.label}
        </button>
      ))}
    </div>
  )
}

export function Pager({ total, limit, offset, onChange }: { total: number; limit: number; offset: number; onChange: (o: number) => void }) {
  const page = Math.floor(offset / limit) + 1
  const pages = Math.max(1, Math.ceil(total / limit))
  return (
    <div className="flex items-center justify-between gap-2 px-3 py-2 text-xs text-muted">
      <span>
        {total === 0 ? 0 : offset + 1}–{Math.min(offset + limit, total)} / {total}
      </span>
      <div className="flex items-center gap-1">
        <Button size="sm" disabled={page <= 1} onClick={() => onChange(Math.max(0, offset - limit))}>
          ‹
        </Button>
        <span className="px-2 tabular-nums">
          {page} / {pages}
        </span>
        <Button size="sm" disabled={page >= pages} onClick={() => onChange(offset + limit)}>
          ›
        </Button>
      </div>
    </div>
  )
}

export function PageHeader({ title, subtitle, actions }: { title: ReactNode; subtitle?: ReactNode; actions?: ReactNode }) {
  return (
    <div className="mb-4 flex flex-wrap items-end justify-between gap-3">
      <div>
        <h1 className="text-[22px] font-semibold tracking-tight">{title}</h1>
        {subtitle && <p className="mt-0.5 text-[12px] text-muted">{subtitle}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </div>
  )
}

export function KV({ k, v }: { k: string; v: ReactNode }) {
  return (
    <div className="flex justify-between gap-3 border-b border-line/60 py-1.5 last:border-0">
      <span className="text-muted">{k}</span>
      <span className="min-w-0 truncate text-right font-medium">{v ?? '—'}</span>
    </div>
  )
}
