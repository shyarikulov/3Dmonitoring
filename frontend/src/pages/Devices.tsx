import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { Plus } from 'lucide-react'
import { get, qs } from '@/lib/api'
import { deviceTypeLabel, useT } from '@/lib/i18n'
import { can, useApp } from '@/lib/store'
import type { Device, Paged } from '@/lib/types'
import { Button, Card, Empty, ErrorBox, Input, PageHeader, Pager, Select, Spinner } from '@/components/ui'
import { DeviceTable } from '@/components/DeviceTable'
import { DeviceForm } from '@/components/DeviceForm'
import { useBuildings, useFloors } from '@/components/pickers'

const LIMIT = 200

export default function DevicesPage() {
  const t = useT()
  const me = useApp((s) => s.me)
  const [sp, setSp] = useSearchParams()
  const [q, setQ] = useState(sp.get('q') ?? '')
  const [debounced, setDebounced] = useState(q)
  const [offset, setOffset] = useState(0)
  const [create, setCreate] = useState(false)
  const status = sp.get('status') ?? ''
  const type = sp.get('type') ?? ''
  const sim = sp.get('simulated') ?? ''
  const placed = sp.get('placed') ?? ''
  const buildingId = sp.get('building_id') ?? ''
  const floorId = sp.get('floor_id') ?? ''
  const sort = sp.get('sort') ?? 'name'
  const { data: buildings } = useBuildings()
  const { data: floors } = useFloors(buildingId ? Number(buildingId) : null)

  useEffect(() => {
    const h = setTimeout(() => setDebounced(q), 300)
    return () => clearTimeout(h)
  }, [q])
  useEffect(() => setOffset(0), [debounced, status, type, sim, placed, buildingId, floorId, sort])

  const setParam = (k: string, v: string) => {
    const n = new URLSearchParams(sp)
    if (v) n.set(k, v)
    else n.delete(k)
    if (k === 'building_id') n.delete('floor_id')
    setSp(n, { replace: true })
  }

  const { data, error, isFetching } = useQuery({
    queryKey: ['devices', debounced, status, type, sim, placed, buildingId, floorId, sort, offset],
    queryFn: () =>
      get<Paged<Device>>(
        '/devices' + qs({ q: debounced, status, type, simulated: sim, placed, building_id: buildingId, floor_id: floorId, sort, limit: LIMIT, offset }),
      ),
    placeholderData: keepPreviousData,
    refetchInterval: 30_000,
  })

  return (
    <div className="space-y-4">
      <PageHeader
        title={t('nav_devices')}
        subtitle="Inventar, holat va monitoring sozlamalari. Qator ustiga bosing — batafsil panel ochiladi."
        actions={
          can(me, 'operator') && (
            <Button variant="primary" onClick={() => setCreate(true)}>
              <Plus className="h-4 w-4" /> Qurilma qo‘shish
            </Button>
          )
        }
      />
      <Card bodyClass="p-0">
        <div className="flex flex-wrap gap-2 border-b border-line p-3">
          <Input className="!w-64" placeholder="Nom, IP, MAC, vendor…" value={q} onChange={(e) => setQ(e.target.value)} />
          <Select className="!w-36" value={status} onChange={(e) => setParam('status', e.target.value)}>
            <option value="">Holat: hammasi</option>
            {(['online', 'degraded', 'offline', 'unknown', 'unmonitored'] as const).map((s) => (
              <option key={s} value={s}>
                {t(`st_${s}`)}
              </option>
            ))}
          </Select>
          <Select className="!w-40" value={type} onChange={(e) => setParam('type', e.target.value)}>
            <option value="">Tur: hammasi</option>
            {Object.entries(deviceTypeLabel).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </Select>
          <Select className="!w-48" value={buildingId} onChange={(e) => setParam('building_id', e.target.value)}>
            <option value="">Bino: hammasi</option>
            {buildings?.map((b) => (
              <option key={b.id} value={b.id}>
                {b.name}
              </option>
            ))}
          </Select>
          {buildingId && (
            <Select className="!w-36" value={floorId} onChange={(e) => setParam('floor_id', e.target.value)}>
              <option value="">Qavat: hammasi</option>
              {floors?.map((f) => (
                <option key={f.id} value={f.id}>
                  {f.name}
                </option>
              ))}
            </Select>
          )}
          <Select className="!w-40" value={placed} onChange={(e) => setParam('placed', e.target.value)}>
            <option value="">Joylashuv: hammasi</option>
            <option value="yes">Joylashtirilgan</option>
            <option value="no">Joylashtirilmagan</option>
          </Select>
          <Select className="!w-44" value={sim} onChange={(e) => setParam('simulated', e.target.value)}>
            <option value="">Manba: hammasi</option>
            <option value="no">Faqat real</option>
            <option value="yes">Faqat simulyatsiya</option>
          </Select>
          <Select className="!w-40" value={sort} onChange={(e) => setParam('sort', e.target.value)}>
            <option value="name">Saralash: nom</option>
            <option value="status">Holat</option>
            <option value="type">Tur</option>
            <option value="ip">IP</option>
            <option value="last_seen">Oxirgi faollik</option>
            <option value="rtt">RTT</option>
            <option value="cpu">CPU</option>
          </Select>
        </div>
        {error ? (
          <div className="p-3">
            <ErrorBox error={error} />
          </div>
        ) : !data ? (
          <Spinner />
        ) : data.items.length === 0 ? (
          <Empty text="Filtrga mos qurilma topilmadi" />
        ) : (
          <>
            <DeviceTable items={data.items} />
            <Pager total={data.total} limit={LIMIT} offset={offset} onChange={setOffset} />
          </>
        )}
        {isFetching && data && <div className="px-3 pb-2 text-[11px] text-muted">yangilanmoqda…</div>}
      </Card>
      <DeviceForm open={create} onClose={() => setCreate(false)} />
    </div>
  )
}
