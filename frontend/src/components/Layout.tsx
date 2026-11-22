import clsx from 'clsx'
import { useState, type ReactNode } from 'react'
import { NavLink } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import {
  LayoutDashboard, Box, Map, Network, Cable, Server, Activity, Cctv, Phone, HardDrive, Mail, Siren,
  BarChart3, FileText, Wrench, ShieldCheck, Settings, LogOut, Sun, Moon, Wifi, WifiOff, PanelLeftClose, PanelLeftOpen, HeartPulse,
} from 'lucide-react'
import { get, post, setCsrf } from '@/lib/api'
import { useT, type TKey } from '@/lib/i18n'
import { can, useApp } from '@/lib/store'
import { appName, useBranding } from '@/lib/branding'
import { useDemo } from '@/lib/demo'
import { BrandLogo } from './BrandLogo'
import { DeviceDrawer } from './DeviceDrawer'

type Item = { to: string; key: TKey; icon: typeof Box; admin?: boolean }
const groups: { key: TKey; items: Item[] }[] = [
  {
    key: 'grp_monitor',
    items: [
      { to: '/', key: 'nav_overview', icon: LayoutDashboard },
      { to: '/live', key: 'nav_live', icon: Activity },
      { to: '/alerts', key: 'nav_alerts', icon: Siren },
      { to: '/analytics', key: 'nav_analytics', icon: BarChart3 },
      { to: '/uptime', key: 'nav_uptime', icon: HeartPulse },
    ],
  },
  {
    key: 'grp_infra',
    items: [
      { to: '/building', key: 'nav_building', icon: Box },
      { to: '/floorplan', key: 'nav_floorplan', icon: Map },
      { to: '/topology', key: 'nav_topology', icon: Network },
      { to: '/network-points', key: 'nav_points', icon: Cable },
      { to: '/devices', key: 'nav_devices', icon: Server },
    ],
  },
  {
    key: 'grp_ops',
    items: [
      { to: '/cctv', key: 'nav_cctv', icon: Cctv },
      { to: '/telephony', key: 'nav_telephony', icon: Phone },
      { to: '/servers', key: 'nav_servers', icon: HardDrive },
      { to: '/smtp', key: 'nav_smtp', icon: Mail },
      { to: '/reports', key: 'nav_reports', icon: FileText },
    ],
  },
  {
    key: 'grp_system',
    items: [
      { to: '/maintenance', key: 'nav_maintenance', icon: Wrench },
      { to: '/admin', key: 'nav_admin', icon: ShieldCheck, admin: true },
      { to: '/settings', key: 'nav_settings', icon: Settings },
    ],
  },
]

export function Layout({ children }: { children: ReactNode }) {
  const t = useT()
  const { me, setMe, theme, setTheme, lang, setLang, wsState, toasts } = useApp()
  const { data: alerts } = useQuery({
    queryKey: ['alerts', 'badge'],
    queryFn: () => get<{ total: number }>('/alerts?status=active&limit=1'),
    refetchInterval: 30_000,
  })
  const logout = async () => {
    await post('/auth/logout').catch(() => {})
    setCsrf('')
    setMe(null)
  }
  const [compact, setCompact] = useState(readCompact)
  const toggleCompact = () => {
    setCompact((v) => {
      try {
        localStorage.setItem(COMPACT_KEY, v ? '0' : '1')
      } catch {
        /* storage unavailable: the choice just is not remembered */
      }
      return !v
    })
  }
  const initials = (me?.username ?? '?').slice(0, 2).toUpperCase()
  const { data: branding } = useBranding()
  return (
    <div className="flex h-full gap-3 p-3">
      <aside
        className={clsx('glass-card flex shrink-0 flex-col rounded-2xl transition-[width] duration-200', compact ? 'w-[64px]' : 'w-60')}
        data-testid="sidebar"
      >
        <div className={clsx('flex items-center gap-2.5 py-4', compact ? 'justify-center px-2' : 'px-4')}>
          <BrandLogo size={compact ? 40 : 42} />
          {!compact && (
            <div className="min-w-0">
              <div className="truncate text-sm font-semibold leading-tight tracking-tight" title={branding?.org_name ?? undefined}>
                {branding?.org_name ?? appName(branding)}
              </div>
              <div className="mt-0.5 truncate text-[10px] text-muted">{branding?.org_name ? `${appName(branding)} · ${t('app_tagline')}` : t('app_tagline')}</div>
            </div>
          )}
        </div>
        <nav className={clsx('flex-1 overflow-y-auto pb-3', compact ? 'px-2' : 'px-3')}>
          {groups.map((g) => (
            <div key={g.key} className="mt-3 first:mt-1">
              {compact ? (
                <div className="mx-auto mb-1 h-px w-6 bg-line" />
              ) : (
                <div className="px-2 pb-1 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted/70">{t(g.key)}</div>
              )}
              {g.items
                .filter((i) => !i.admin || can(me, 'admin'))
                .map((i) => (
                  <NavLink
                    key={i.to}
                    to={i.to}
                    end={i.to === '/'}
                    title={compact ? t(i.key) : undefined}
                    className={({ isActive }) =>
                      clsx(
                        'group relative my-0.5 flex items-center gap-2.5 rounded-xl py-2 text-[13px] transition-all',
                        compact ? 'justify-center px-0' : 'px-2.5',
                        isActive
                          ? 'bg-gradient-to-r from-accent/20 to-accent/5 font-medium text-fg ring-1 ring-inset ring-accent/25'
                          : 'text-fg/70 hover:bg-panel2 hover:text-fg',
                      )
                    }
                  >
                    {({ isActive }) => (
                      <>
                        {isActive && <span className="absolute -left-[5px] top-1/2 h-5 w-1 -translate-y-1/2 rounded-full bg-accent shadow-[0_0_12px_rgb(var(--accent))]" />}
                        <i.icon className={clsx('h-4 w-4 shrink-0', isActive ? 'text-accent' : 'text-muted group-hover:text-fg')} />
                        {/* label stays in the DOM (visually hidden when compact) so links keep their accessible name */}
                        <span className={clsx('flex-1 truncate', compact && 'sr-only')}>{t(i.key)}</span>
                        {i.to === '/alerts' && !!alerts?.total && (
                          <span
                            className={clsx(
                              'rounded-full bg-bad px-1.5 text-[10px] font-semibold leading-4 text-white shadow-[0_0_12px_rgb(var(--bad)/0.6)]',
                              compact && 'absolute right-1 top-0.5',
                            )}
                          >
                            {alerts.total}
                          </span>
                        )}
                      </>
                    )}
                  </NavLink>
                ))}
            </div>
          ))}
        </nav>
        <button
          onClick={toggleCompact}
          className="m-2 flex items-center justify-center gap-2 rounded-xl py-2 text-[12px] text-muted transition-colors hover:bg-panel2 hover:text-fg"
          title={compact ? 'Menyuni kengaytirish' : 'Menyuni ixchamlashtirish'}
          aria-label={compact ? 'Menyuni kengaytirish' : 'Menyuni ixchamlashtirish'}
          data-testid="sidebar-toggle"
        >
          {compact ? <PanelLeftOpen className="h-4 w-4" /> : <><PanelLeftClose className="h-4 w-4" /> Ixchamlashtirish</>}
        </button>
      </aside>
      <div className="flex min-w-0 flex-1 flex-col gap-3">
        <header className="glass-card flex h-14 shrink-0 items-center gap-3 rounded-2xl px-3">
          <div className="flex min-w-0 items-center gap-2.5">
            <div className="grid h-9 w-9 shrink-0 place-items-center rounded-full bg-gradient-to-br from-accent to-accent2 text-[12px] font-semibold text-[#0B0E14]">{initials}</div>
            <div className="min-w-0 leading-tight">
              <div className="truncate text-[13px] font-medium">{me?.username}</div>
              <div className="text-[10px] uppercase tracking-wider text-muted">{me?.role}</div>
            </div>
          </div>
          <div className="flex-1" />
          <DemoPill />
          <span className={clsx('pill', wsState === 'open' ? 'text-ok' : 'text-warn')}>
            <span className={clsx('h-1.5 w-1.5 rounded-full', wsState === 'open' ? 'bg-ok shadow-[0_0_8px_rgb(var(--ok))]' : 'bg-warn')} />
            {wsState === 'open' ? <Wifi className="h-3.5 w-3.5" /> : <WifiOff className="h-3.5 w-3.5" />}
            {wsState === 'open' ? t('live_on') : t('live_off')}
          </span>
          <button className="pill font-mono font-medium hover:bg-panel2" onClick={() => setLang(lang === 'uz' ? 'en' : 'uz')} title={t('language')}>
            {lang.toUpperCase()}
          </button>
          <button className="pill w-8 justify-center px-0 text-muted hover:bg-panel2 hover:text-fg" onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')} title={t('theme')} aria-label={t('theme')}>
            {theme === 'dark' ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
          </button>
          <button className="pill text-muted hover:bg-panel2 hover:text-fg" onClick={logout}>
            <LogOut className="h-3.5 w-3.5" /> {t('logout')}
          </button>
        </header>
        <main className="min-h-0 flex-1 overflow-y-auto rounded-2xl p-5">{children}</main>
      </div>
      <DeviceDrawer />
      <div className="fixed bottom-4 right-4 z-[60] flex flex-col gap-2">
        {toasts.map((x) => (
          <div
            key={x.id}
            className={clsx('glass-strong flex items-center gap-2 rounded-xl px-3.5 py-2.5 text-[13px]', x.tone === 'ok' ? 'text-ok' : 'text-bad')}
          >
            <span className={clsx('h-2 w-2 rounded-full', x.tone === 'ok' ? 'bg-ok' : 'bg-bad')} />
            <span className="text-fg">{x.text}</span>
          </div>
        ))}
      </div>
    </div>
  )
}

const COMPACT_KEY = 'infra3d.sidebar.compact'
function readCompact() {
  try {
    return localStorage.getItem(COMPACT_KEY) === '1'
  } catch {
    return false
  }
}

/** Always visible while simulated demo data is loaded: nobody should mistake it for the real plant. */
function DemoPill() {
  const { data } = useDemo()
  if (!data?.enabled) return null
  return (
    <span
      className="pill border-warn/40 bg-warn/15 font-semibold text-warn"
      title="Demo rejim: simulyatsiya qilingan zavod ko‘rsatilmoqda. Real ma’lumot emas. Boshqaruv → Demo rejimda o‘chiriladi."
      data-testid="demo-pill"
    >
      DEMO · simulyatsiya
    </span>
  )
}
