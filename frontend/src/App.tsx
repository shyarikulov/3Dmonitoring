import { lazy, Suspense, useEffect } from 'react'
import { Navigate, Route, Routes } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { get, setCsrf, setUnauthorizedHandler } from './lib/api'
import { connectLive } from './lib/live'
import { useApp } from './lib/store'
import type { Me } from './lib/types'
import { Layout } from './components/Layout'
import { Spinner } from './components/ui'
import { LoginPage, ChangePasswordPage } from './pages/Login'
import Overview from './pages/Overview'
import DevicesPage from './pages/Devices'
import { CategoryPage } from './pages/Category'
import AlertsPage from './pages/Alerts'
import NetworkPointsPage from './pages/NetworkPoints'
import LivePage from './pages/Live'
import ReportsPage from './pages/Reports'
import MaintenancePage from './pages/Maintenance'
import AdminPage from './pages/Admin'
import SettingsPage from './pages/Settings'
import { useDocumentTitle } from './lib/branding'

const BuildingPage = lazy(() => import('./pages/Building'))
const FloorPlanPage = lazy(() => import('./pages/FloorPlan'))
const TopologyPage = lazy(() => import('./pages/Topology'))
const AnalyticsPage = lazy(() => import('./pages/Analytics'))
const UptimeKumaPage = lazy(() => import('./pages/UptimeKuma'))

export default function App() {
  const { me, booted, setMe } = useApp()
  useDocumentTitle()
  const qc = useQueryClient()

  useEffect(() => {
    setUnauthorizedHandler(() => {
      setCsrf('')
      useApp.getState().setMe(null)
    })
    get<Me>('/auth/me')
      .then((m) => {
        setCsrf(m.csrf)
        setMe(m)
      })
      .catch(() => setMe(null))
  }, [setMe])

  useEffect(() => {
    if (!me || me.must_change_password) return
    return connectLive(qc)
  }, [me, qc])

  if (!booted) return <Spinner />
  if (!me) return <LoginPage />
  if (me.must_change_password) return <ChangePasswordPage forced />

  return (
    <Layout>
      <Suspense fallback={<Spinner />}>
        <Routes>
          <Route path="/" element={<Overview />} />
          <Route path="/building" element={<BuildingPage />} />
          <Route path="/floorplan" element={<FloorPlanPage />} />
          <Route path="/topology" element={<TopologyPage />} />
          <Route path="/network-points" element={<NetworkPointsPage />} />
          <Route path="/devices" element={<DevicesPage />} />
          <Route path="/live" element={<LivePage />} />
          <Route path="/cctv" element={<CategoryPage kind="cctv" />} />
          <Route path="/telephony" element={<CategoryPage kind="telephony" />} />
          <Route path="/servers" element={<CategoryPage kind="servers" />} />
          <Route path="/smtp" element={<CategoryPage kind="smtp" />} />
          <Route path="/alerts" element={<AlertsPage />} />
          <Route path="/analytics" element={<AnalyticsPage />} />
          <Route path="/uptime" element={<UptimeKumaPage />} />
          <Route path="/reports" element={<ReportsPage />} />
          <Route path="/maintenance" element={<MaintenancePage />} />
          <Route path="/admin" element={<AdminPage />} />
          <Route path="/settings" element={<SettingsPage />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </Suspense>
    </Layout>
  )
}
