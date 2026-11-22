import { useEffect, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { get, post, put } from '@/lib/api'
import { deviceTypeLabel } from '@/lib/i18n'
import { parsePorts } from '@/lib/format'
import { useApp } from '@/lib/store'
import type { Credential, Device } from '@/lib/types'
import { Button, Check, ErrorBox, Field, Input, Modal, Select } from './ui'

const types = Object.keys(deviceTypeLabel)

const empty = {
  name: '', type: 'desktop', ip: '', mac: '', vendor: '', model: '', firmware: '', serial: '',
  monitoring_enabled: true, monitor_icmp: true, monitor_snmp: false, snmp_port: 161,
  credential_id: null as number | null, tcp_ports: '', poll_interval_sec: 60, criticality: 'normal',
  monitor_source: 'native' as 'native' | 'zabbix' | 'both',
}

export function DeviceForm({ open, onClose, device, defaultType }: { open: boolean; onClose: () => void; device?: Device | null; defaultType?: string }) {
  const qc = useQueryClient()
  const toast = useApp((s) => s.toast)
  const [f, setF] = useState(empty)
  const [err, setErr] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const { data: creds } = useQuery({ queryKey: ['credentials'], queryFn: () => get<Credential[]>('/credentials'), enabled: open })

  useEffect(() => {
    if (!open) return
    setErr(null)
    if (device)
      setF({
        name: device.name, type: device.type, ip: device.ip ?? '', mac: device.mac ?? '', vendor: device.vendor ?? '',
        model: device.model ?? '', firmware: device.firmware ?? '', serial: device.serial ?? '',
        monitoring_enabled: device.monitoring_enabled, monitor_icmp: device.monitor_icmp, monitor_snmp: device.monitor_snmp,
        snmp_port: device.snmp_port, credential_id: device.credential_id, tcp_ports: device.tcp_ports.join(', '),
        poll_interval_sec: device.poll_interval_sec, criticality: device.criticality, monitor_source: device.monitor_source,
      })
    else setF({ ...empty, type: defaultType ?? 'desktop' })
  }, [open, device, defaultType])

  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((s) => ({ ...s, [k]: v }))
  const submit = async () => {
    setErr(null)
    setBusy(true)
    const body = { ...f, tcp_ports: parsePorts(f.tcp_ports), snmp_port: Number(f.snmp_port), poll_interval_sec: Number(f.poll_interval_sec) }
    try {
      if (device) await put(`/devices/${device.id}`, body)
      else await post('/devices', body)
      qc.invalidateQueries({ queryKey: ['devices'] })
      qc.invalidateQueries({ queryKey: ['device'] })
      qc.invalidateQueries({ queryKey: ['overview'] })
      toast(device ? 'Qurilma yangilandi' : 'Qurilma qo‘shildi')
      onClose()
    } catch (e) {
      setErr(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      open={open}
      onClose={onClose}
      wide
      title={device ? `Tahrirlash: ${device.name}` : 'Yangi qurilma'}
      footer={
        <>
          <Button onClick={onClose}>Bekor qilish</Button>
          <Button variant="primary" loading={busy} onClick={submit}>
            Saqlash
          </Button>
        </>
      }
    >
      <div className="grid grid-cols-2 gap-3">
        <Field label="Nomi">
          <Input value={f.name} onChange={(e) => set('name', e.target.value)} />
        </Field>
        <Field label="Turi">
          <Select value={f.type} onChange={(e) => set('type', e.target.value)}>
            {types.map((t) => (
              <option key={t} value={t}>
                {deviceTypeLabel[t]}
              </option>
            ))}
          </Select>
        </Field>
        <Field label="IP manzil">
          <Input value={f.ip} onChange={(e) => set('ip', e.target.value)} placeholder="10.0.0.10" />
        </Field>
        <Field label="MAC manzil">
          <Input value={f.mac} onChange={(e) => set('mac', e.target.value)} placeholder="aa:bb:cc:dd:ee:ff" />
        </Field>
        <Field label="Vendor">
          <Input value={f.vendor} onChange={(e) => set('vendor', e.target.value)} />
        </Field>
        <Field label="Model">
          <Input value={f.model} onChange={(e) => set('model', e.target.value)} />
        </Field>
        <Field label="Firmware">
          <Input value={f.firmware} onChange={(e) => set('firmware', e.target.value)} />
        </Field>
        <Field label="Seriya raqami">
          <Input value={f.serial} onChange={(e) => set('serial', e.target.value)} />
        </Field>
      </div>
      <div className="mt-4 rounded-lg border border-line p-3">
        <div className="mb-2 flex flex-wrap gap-4">
          <Check label="Monitoring yoqilgan" checked={f.monitoring_enabled} onChange={(v) => set('monitoring_enabled', v)} />
          <Check label="ICMP (ping)" checked={f.monitor_icmp} onChange={(v) => set('monitor_icmp', v)} />
          <Check label="SNMP" checked={f.monitor_snmp} onChange={(v) => set('monitor_snmp', v)} />
        </div>
        <div className="grid grid-cols-3 gap-3">
          <Field label="SNMP credential">
            <Select value={f.credential_id ?? ''} onChange={(e) => set('credential_id', e.target.value ? Number(e.target.value) : null)} disabled={!f.monitor_snmp}>
              <option value="">—</option>
              {creds?.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name} ({c.kind})
                </option>
              ))}
            </Select>
          </Field>
          <Field label="SNMP port">
            <Input type="number" value={f.snmp_port} onChange={(e) => set('snmp_port', Number(e.target.value))} disabled={!f.monitor_snmp} />
          </Field>
          <Field label="Polling (soniya)" hint="10–3600">
            <Input type="number" min={10} max={3600} value={f.poll_interval_sec} onChange={(e) => set('poll_interval_sec', Number(e.target.value))} />
          </Field>
          <Field label="TCP portlar" hint="25/465/587 — SMTP tekshiruvi" className="col-span-2">
            <Input value={f.tcp_ports} onChange={(e) => set('tcp_ports', e.target.value)} placeholder="22, 443" />
          </Field>
          <Field label="Muhimlik">
            <Select value={f.criticality} onChange={(e) => set('criticality', e.target.value)}>
              <option value="low">Past</option>
              <option value="normal">Oddiy</option>
              <option value="high">Yuqori</option>
              <option value="critical">Kritik</option>
            </Select>
          </Field>
          <Field label="Holat manbasi" hint="Zabbix — holat Zabbix integratsiyasidan olinadi (Boshqaruv → Integratsiyalar)" className="col-span-3">
            <Select value={f.monitor_source} onChange={(e) => set('monitor_source', e.target.value as typeof f.monitor_source)}>
              <option value="native">O‘z poller: ICMP / SNMP / TCP</option>
              <option value="zabbix">Faqat Zabbix (o‘z poller ishlamaydi)</option>
              <option value="both">O‘z poller + Zabbix triggerlari</option>
            </Select>
          </Field>
        </div>
      </div>
      <div className="mt-3">
        <ErrorBox error={err} />
      </div>
    </Modal>
  )
}
