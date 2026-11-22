import { useRef, type ReactNode } from 'react'
import { useVirtualizer } from '@tanstack/react-virtual'
import { deviceTypeLabel } from '@/lib/i18n'
import { ago, num } from '@/lib/format'
import { useApp } from '@/lib/store'
import type { Device } from '@/lib/types'
import { SimBadge, StatusBadge } from './ui'

export type Col = { key: string; label: string; width: string; render: (d: Device) => ReactNode }

export const baseCols: Col[] = [
  { key: 'status', label: 'Holat', width: '110px', render: (d) => <StatusBadge status={d.status} /> },
  {
    key: 'name',
    label: 'Nomi',
    width: 'minmax(180px,2fr)',
    render: (d) => (
      <span className="flex min-w-0 items-center gap-1.5">
        <span className="truncate font-medium">{d.name}</span>
        <SimBadge show={d.is_simulated} />
      </span>
    ),
  },
  { key: 'type', label: 'Turi', width: '120px', render: (d) => deviceTypeLabel[d.type] ?? d.type },
  { key: 'ip', label: 'IP', width: '150px', render: (d) => <span className="font-mono text-[12px]">{d.ip ?? '—'}{d.snmp_port !== 161 && d.monitor_snmp ? `:${d.snmp_port}` : ''}</span> },
  { key: 'loc', label: 'Joylashuv', width: 'minmax(140px,1.5fr)', render: (d) => <span className="truncate text-muted">{d.building_name ? `${d.floor_name ?? ''}${d.room_number ? ' / ' + d.room_number : ''}` : '—'}</span> },
  { key: 'rtt', label: 'RTT', width: '80px', render: (d) => <span className="tabular-nums">{num(d.last_rtt_ms, 1)}</span> },
  { key: 'cpu', label: 'CPU', width: '64px', render: (d) => <span className="tabular-nums">{num(d.cpu, 0, '%')}</span> },
  { key: 'seen', label: 'Oxirgi faollik', width: '120px', render: (d) => <span className="text-muted">{ago(d.last_seen)}</span> },
]

/** Virtualized device table: renders only visible rows, so pages of 1000 stay smooth. */
export function DeviceTable({ items, cols = baseCols }: { items: Device[]; cols?: Col[] }) {
  const open = useApp((s) => s.openDevice)
  const parent = useRef<HTMLDivElement>(null)
  const v = useVirtualizer({ count: items.length, getScrollElement: () => parent.current, estimateSize: () => 38, overscan: 12 })
  const grid = cols.map((c) => c.width).join(' ')
  return (
    <div className="overflow-x-auto">
      <div className="min-w-[900px]">
        <div className="grid border-b border-line" style={{ gridTemplateColumns: grid }}>
          {cols.map((c) => (
            <div key={c.key} className="th">
              {c.label}
            </div>
          ))}
        </div>
        <div ref={parent} className="max-h-[62vh] overflow-y-auto">
          <div style={{ height: v.getTotalSize(), position: 'relative' }}>
            {v.getVirtualItems().map((r) => {
              const d = items[r.index]
              return (
                <div
                  key={d.id}
                  onClick={() => open(d.id)}
                  className="absolute left-0 right-0 grid cursor-pointer items-center border-b border-line/50 hover:bg-panel2"
                  style={{ gridTemplateColumns: grid, height: r.size, transform: `translateY(${r.start}px)` }}
                >
                  {cols.map((c) => (
                    <div key={c.key} className="td min-w-0 truncate">
                      {c.render(d)}
                    </div>
                  ))}
                </div>
              )
            })}
          </div>
        </div>
      </div>
    </div>
  )
}
