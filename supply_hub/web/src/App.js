import { jsx as _jsx, Fragment as _Fragment, jsxs as _jsxs } from "react/jsx-runtime";
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AuthProvider, useAuth } from './lib/auth';
import Layout from './components/Layout';
import Login from './pages/Login';
import Overview from './pages/Overview';
import Suppliers from './pages/Suppliers';
import Channels from './pages/Channels';
import Bills from './pages/Bills';
import Jobs from './pages/Jobs';
import Settings from './pages/Settings';
import Profile from './pages/Profile';
import { Loading } from './components/ui';
function RequireAuth({ children }) {
    const { user, loading } = useAuth();
    if (loading)
        return _jsx(Loading, {});
    if (!user)
        return _jsx(Navigate, { to: "/login", replace: true });
    return _jsx(_Fragment, { children: children });
}
function RequireRole({ roles, children }) {
    const { user } = useAuth();
    if (!user || !roles.includes(user.role))
        return _jsx(Navigate, { to: "/", replace: true });
    return _jsx(_Fragment, { children: children });
}
export default function App() {
    return (_jsx(BrowserRouter, { children: _jsx(AuthProvider, { children: _jsxs(Routes, { children: [_jsx(Route, { path: "/login", element: _jsx(Login, {}) }), _jsxs(Route, { element: _jsx(RequireAuth, { children: _jsx(Layout, {}) }), children: [_jsx(Route, { path: "/", element: _jsx(Overview, {}) }), _jsx(Route, { path: "/suppliers", element: _jsx(RequireRole, { roles: ['super_admin', 'supplier_l1'], children: _jsx(Suppliers, {}) }) }), _jsx(Route, { path: "/channels", element: _jsx(Channels, {}) }), _jsx(Route, { path: "/bills", element: _jsx(Bills, {}) }), _jsx(Route, { path: "/jobs", element: _jsx(Jobs, {}) }), _jsx(Route, { path: "/settings", element: _jsx(RequireRole, { roles: ['super_admin'], children: _jsx(Settings, {}) }) }), _jsx(Route, { path: "/profile", element: _jsx(Profile, {}) }), _jsx(Route, { path: "*", element: _jsx(Navigate, { to: "/", replace: true }) })] })] }) }) }));
}
