import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { AuthProvider, useAuth } from './lib/auth'
import Layout from './components/Layout'
import Login from './pages/Login'
import Overview from './pages/Overview'
import Suppliers from './pages/Suppliers'
import Channels from './pages/Channels'
import Bills from './pages/Bills'
import Jobs from './pages/Jobs'
import Settings from './pages/Settings'
import Profile from './pages/Profile'
import { Loading } from './components/ui'
import type { ReactNode } from 'react'

function RequireAuth({ children }: { children: ReactNode }) {
  const { user, loading } = useAuth()
  if (loading) return <Loading />
  if (!user) return <Navigate to="/login" replace />
  return <>{children}</>
}

function RequireRole({ roles, children }: { roles: string[]; children: ReactNode }) {
  const { user } = useAuth()
  if (!user || !roles.includes(user.role)) return <Navigate to="/" replace />
  return <>{children}</>
}

export default function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <Routes>
          <Route path="/login" element={<Login />} />
          <Route
            element={
              <RequireAuth>
                <Layout />
              </RequireAuth>
            }
          >
            <Route path="/" element={<Overview />} />
            <Route path="/suppliers" element={<RequireRole roles={['super_admin', 'supplier_l1']}><Suppliers /></RequireRole>} />
            <Route path="/channels" element={<Channels />} />
            <Route path="/bills" element={<Bills />} />
            <Route path="/jobs" element={<Jobs />} />
            <Route path="/settings" element={<RequireRole roles={['super_admin']}><Settings /></RequireRole>} />
            <Route path="/profile" element={<Profile />} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Route>
        </Routes>
      </AuthProvider>
    </BrowserRouter>
  )
}
