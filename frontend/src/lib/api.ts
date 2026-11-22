let csrfToken = ''
let onUnauthorized: () => void = () => {}

export function setCsrf(t: string) {
  csrfToken = t
}
export function setUnauthorizedHandler(fn: () => void) {
  onUnauthorized = fn
}

export class ApiError extends Error {
  constructor(public status: number, public code: string) {
    super(code)
  }
}

const messages: Record<string, string> = {
  invalid_credentials: 'Login yoki parol noto‘g‘ri',
  too_many_attempts: 'Juda ko‘p urinish. Birozdan so‘ng qayta urinib ko‘ring',
  invalid_code: 'Kod noto‘g‘ri yoki eskirgan',
  unauthenticated: 'Sessiya tugadi. Qayta kiring',
  forbidden: 'Bu amal uchun huquqingiz yetarli emas',
  csrf: 'Xavfsizlik tokeni eskirdi. Sahifani yangilang',
  not_found: 'Topilmadi',
  already_exists: 'Bunday yozuv allaqachon mavjud',
  referenced_object_invalid: 'Bog‘langan obyekt mavjud emas',
  invalid_value: 'Qiymat noto‘g‘ri',
  internal_error: 'Server xatosi',
  wrong_current_password: 'Joriy parol noto‘g‘ri',
  setup_expired: 'MFA sozlash muddati tugadi, qaytadan boshlang',
  rate_limited: 'So‘rovlar chegarasi oshdi',
  password_change_required: 'Avval parolni almashtiring',
  invalid_json: 'So‘rov formati noto‘g‘ri',
}

export function errorText(e: unknown): string {
  if (e instanceof ApiError) return messages[e.code] ?? e.code
  if (e instanceof Error) return e.message
  return String(e)
}

type Opts = { method?: string; body?: unknown }

export async function api<T = unknown>(path: string, opts: Opts = {}): Promise<T> {
  const method = opts.method ?? 'GET'
  const headers: Record<string, string> = {}
  let body: BodyInit | undefined
  if (opts.body instanceof Blob) {
    body = opts.body
    headers['Content-Type'] = 'application/octet-stream'
  } else if (opts.body !== undefined) {
    body = JSON.stringify(opts.body)
    headers['Content-Type'] = 'application/json'
  }
  if (method !== 'GET') headers['X-CSRF-Token'] = csrfToken
  const res = await fetch('/api' + path, { method, headers, body, credentials: 'same-origin' })
  if (!res.ok) {
    const j = await res.json().catch(() => ({}))
    const code = (j as { error?: string }).error ?? `http_${res.status}`
    if (res.status === 401 && code !== 'invalid_credentials' && code !== 'invalid_code' && code !== 'mfa_required') onUnauthorized()
    throw new ApiError(res.status, code)
  }
  return (await res.json()) as T
}

/** POSTs raw bytes and returns the binary response (e.g. a generated PDF). */
export async function postForBlob(path: string, body: Blob): Promise<Blob> {
  const res = await fetch('/api' + path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/octet-stream', 'X-CSRF-Token': csrfToken },
    body,
    credentials: 'same-origin',
  })
  if (!res.ok) {
    const j = await res.json().catch(() => ({}))
    throw new ApiError(res.status, (j as { error?: string }).error ?? `http_${res.status}`)
  }
  return res.blob()
}

/** Saves a blob or data URL as a file download. */
export function download(data: Blob | string, filename: string) {
  const url = typeof data === 'string' ? data : URL.createObjectURL(data)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  if (typeof data !== 'string') setTimeout(() => URL.revokeObjectURL(url), 10_000)
}

export const get = <T,>(p: string) => api<T>(p)
export const post = <T,>(p: string, body?: unknown) => api<T>(p, { method: 'POST', body: body ?? {} })
export const put = <T,>(p: string, body?: unknown) => api<T>(p, { method: 'PUT', body: body ?? {} })
export const del = <T,>(p: string) => api<T>(p, { method: 'DELETE' })

export function qs(params: Record<string, string | number | boolean | undefined | null>) {
  const s = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== null && v !== '') s.set(k, String(v))
  const str = s.toString()
  return str ? '?' + str : ''
}
