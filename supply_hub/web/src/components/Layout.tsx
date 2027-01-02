import { NavLink, Outlet, useLocation } from 'react-router-dom'
import { useAuth } from '../lib/auth'
import { ROLE_LABEL } from '../lib/format'

const NAV: { to: string; label: string; roles?: string[] }[] = [
  { to: '/', label: '概览' },
  { to: '/suppliers', label: '供应商', roles: ['super_admin', 'supplier_l1'] },
  { to: '/channels', label: '渠道' },
  { to: '/bills', label: '账单' },
  { to: '/jobs', label: '任务' },
  { to: '/settings', label: '设置', roles: ['super_admin'] },
  { to: '/profile', label: '个人' },
]

const TITLES: Record<string, string> = {
  '/': '概览',
  '/suppliers': '供应商管理',
  '/channels': '渠道管理',
  '/bills': '账单管理',
  '/jobs': '任务记录',
  '/settings': '系统设置',
  '/profile': '个人设置',
}

export default function Layout() {
  const { user, logout } = useAuth()
  const loc = useLocation()
  const title = TITLES[loc.pathname] || ''
  const items = NAV.filter((n) => !n.roles || (user && n.roles.includes(user.role)))
  return (
    <div className="layout">
      <aside className="sidebar">
        <div className="brand">API Supply Hub</div>
        <nav>
          {items.map((n) => (
            <NavLink key={n.to} to={n.to} end={n.to === '/'} className={({ isActive }) => (isActive ? 'active' : '')}>
              {n.label}
            </NavLink>
          ))}
        </nav>
        <div className="spacer" />
        <div className="me">
          <div className="name">
            {user?.display_name || user?.username}
            <span style={{ marginLeft: 6, opacity: 0.75 }}>({user ? ROLE_LABEL[user.role] || user.role : ''})</span>
          </div>
          <button className="btn small" onClick={() => void logout()}>
            退出登录
          </button>
        </div>
      </aside>
      <div className="main">
        <header className="topbar">
          <h1>{title}</h1>
        </header>
        <div className="content">
          <Outlet />
        </div>
      </div>
    </div>
  )
}
