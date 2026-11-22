/** Heartbeat of one platform loop as returned by GET /api/system → heartbeats. */
export interface Heartbeat {
  age_sec: number | null
  stale: boolean
}

/** Human-readable heartbeat state, e.g. "✅ 4 s oldin" / "❌ 12 daq. oldin to‘xtagan". */
export function heartbeatText(hb: Heartbeat | undefined): string {
  if (!hb) return '—'
  if (hb.age_sec == null) return '❌ hali signal bermagan'
  const a = hb.age_sec
  const ago = a < 90 ? `${a} s` : a < 5400 ? `${Math.round(a / 60)} daq.` : `${Math.round(a / 3600)} soat`
  return hb.stale ? `❌ ${ago} oldin to‘xtagan` : `✅ ${ago} oldin`
}
