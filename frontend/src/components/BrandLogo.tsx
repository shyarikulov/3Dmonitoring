import clsx from 'clsx'
import type { CSSProperties } from 'react'
import { logoUrl, useBranding, type LogoEffect } from '@/lib/branding'

/**
 * Organisation logo on a glass tile. Effects:
 * - shine: a light streak sweeps across the logo; the streak is masked by the logo
 *   itself, so it only lights up the logo's own shape (transparent PNG/WebP);
 * - glow: a soft pulsing halo in the accent colours;
 * - none: static.
 * `src` / `effect` override the saved branding (live preview in the admin form).
 */
export function BrandLogo({ size = 36, src, effect, framed = true, className }: { size?: number; src?: string; effect?: LogoEffect; framed?: boolean; className?: string }) {
  const { data } = useBranding()
  const url = src ?? logoUrl(data)
  const fx = effect ?? data?.effect ?? 'shine'
  const style = { width: size, height: size, '--logo': `url("${url}")` } as CSSProperties
  return (
    <div
      className={clsx(
        'brand-logo shrink-0',
        framed && 'brand-frame',
        fx === 'shine' && 'brand-shine',
        fx === 'glow' && 'brand-glow',
        className,
      )}
      style={style}
      data-testid="brand-logo"
      data-effect={fx}
    >
      <img src={url} alt={data?.org_name ?? 'Logotip'} draggable={false} />
    </div>
  )
}
