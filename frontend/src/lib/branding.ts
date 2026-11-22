import { useEffect } from 'react'
import { useQuery } from '@tanstack/react-query'
import { get } from './api'

export type LogoEffect = 'shine' | 'glow' | 'none'

export interface Branding {
  org_name: string | null
  /** system display name ("Infra3D" unless changed in Boshqaruv → Brending) */
  app_name: string
  app_name_custom: boolean
  has_logo: boolean
  effect: LogoEffect
  updated_at: string
}

/** Organisation branding; public endpoint, so it also works on the login page. */
export function useBranding() {
  return useQuery({ queryKey: ['branding'], queryFn: () => get<Branding>('/branding'), staleTime: 5 * 60_000 })
}

/** Logo URL with a cache-busting version, or the built-in icon when none was uploaded. */
export function logoUrl(b: Branding | undefined): string {
  if (!b?.has_logo) return '/favicon.svg'
  return `/api/branding/logo?v=${Date.parse(b.updated_at) || 0}`
}

/** System display name; the built-in default until branding has loaded. */
export function appName(b: Branding | undefined): string {
  return b?.app_name || 'Infra3D'
}

/** Keeps the browser tab title in sync with the configured system name. */
export function useDocumentTitle() {
  const { data } = useBranding()
  const name = appName(data)
  useEffect(() => {
    document.title = `${name} — Infratuzilma monitoringi`
  }, [name])
}
