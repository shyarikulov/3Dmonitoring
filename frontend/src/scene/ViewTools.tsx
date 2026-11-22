import { useEffect, useState, type RefObject } from 'react'
import { Maximize2, Minimize2, ImageDown, FileDown, Loader2 } from 'lucide-react'
import { download, errorText, postForBlob } from '@/lib/api'
import { useApp } from '@/lib/store'

/** Safe file name part: letters, digits and dashes only. */
export function slug(s: string) {
  return (
    s
      .normalize('NFKD')
      .replace(/[^\p{L}\p{N}]+/gu, '-')
      .replace(/^-+|-+$/g, '')
      .toLowerCase()
      .slice(0, 60) || 'infra3d'
  )
}

// digits only, e.g. 202611221530 (written without a [..] class so Tailwind does not read it as CSS)
const stamp = () => new Date().toISOString().slice(0, 16).replace(/\D/g, '')

/** data:image/png;base64,... → Blob, without fetch (CSP connect-src does not allow data:). */
export function dataUrlToBlob(url: string): Blob {
  const [head, b64] = url.split(',', 2)
  const mime = /data:([^;]+)/.exec(head)?.[1] ?? 'application/octet-stream'
  const bin = atob(b64)
  const bytes = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i)
  return new Blob([bytes], { type: mime })
}

/**
 * Tools over the 3D view: fullscreen, PNG snapshot, printable PDF.
 * The PDF is built by the server from the snapshot plus device counts read from the database.
 */
export function ViewTools({ target, capture, floorId, name, walk }: { target: RefObject<HTMLElement>; capture: () => string | null; floorId: number; name: string; walk: boolean }) {
  const toast = useApp((s) => s.toast)
  const [full, setFull] = useState(false)
  const [busy, setBusy] = useState<'png' | 'pdf' | null>(null)

  useEffect(() => {
    const h = () => setFull(document.fullscreenElement === target.current)
    document.addEventListener('fullscreenchange', h)
    return () => document.removeEventListener('fullscreenchange', h)
  }, [target])

  const toggleFull = async () => {
    try {
      if (document.fullscreenElement) await document.exitFullscreen()
      else await target.current?.requestFullscreen()
    } catch {
      toast('Brauzer to‘liq ekranga ruxsat bermadi', 'bad')
    }
  }
  const png = () => {
    const url = capture()
    if (!url) return toast('3D ko‘rinish hali tayyor emas', 'bad')
    download(dataUrlToBlob(url), `${slug(name)}-${stamp()}.png`)
  }
  const pdf = async () => {
    const url = capture()
    if (!url) return toast('3D ko‘rinish hali tayyor emas', 'bad')
    setBusy('pdf')
    try {
      const out = await postForBlob(`/floors/${floorId}/snapshot.pdf${walk ? '?view=walk' : ''}`, dataUrlToBlob(url))
      download(out, `${slug(name)}-${stamp()}.pdf`)
      toast('PDF tayyor — chop etish uchun oching')
    } catch (e) {
      toast(errorText(e), 'bad')
    } finally {
      setBusy(null)
    }
  }
  const btn = 'flex h-9 w-9 items-center justify-center rounded-full text-fg/80 transition-colors hover:bg-panel2 hover:text-fg disabled:opacity-50'
  return (
    <div className="glass-strong absolute bottom-14 right-3 z-10 flex flex-col gap-0.5 rounded-full p-1" data-testid="view-tools">
      <button className={btn} onClick={toggleFull} title={full ? 'To‘liq ekrandan chiqish (Esc)' : 'To‘liq ekran'} aria-label={full ? 'To‘liq ekrandan chiqish' : 'To‘liq ekran'} data-testid="view-fullscreen">
        {full ? <Minimize2 className="h-4 w-4" /> : <Maximize2 className="h-4 w-4" />}
      </button>
      <button className={btn} onClick={png} title="Rasm sifatida saqlash (PNG)" aria-label="PNG rasm" data-testid="view-png">
        <ImageDown className="h-4 w-4" />
      </button>
      <button className={btn} onClick={pdf} disabled={busy !== null} title="Chop etish uchun PDF (A4, holat statistikasi bilan)" aria-label="PDF" data-testid="view-pdf">
        {busy === 'pdf' ? <Loader2 className="h-4 w-4 animate-spin" /> : <FileDown className="h-4 w-4" />}
      </button>
    </div>
  )
}
