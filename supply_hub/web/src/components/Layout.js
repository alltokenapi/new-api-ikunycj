import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { NavLink, Outlet, useLocation } from 'react-router-dom';
import { useAuth } from '../lib/auth';
import { ROLE_LABEL } from '../lib/format';
const NAV = [
    { to: '/', label: '概览' },
    { to: '/suppliers', label: '供应商', roles: ['super_admin', 'supplier_l1'] },
    { to: '/channels', label: '渠道' },
    { to: '/bills', label: '账单' },
    { to: '/jobs', label: '任务' },
    { to: '/settings', label: '设置', roles: ['super_admin'] },
    { to: '/profile', label: '个人' },
];
const TITLES = {
    '/': '概览',
    '/suppliers': '供应商管理',
    '/channels': '渠道管理',
    '/bills': '账单管理',
    '/jobs': '任务记录',
    '/settings': '系统设置',
    '/profile': '个人设置',
};
export default function Layout() {
    const { user, logout } = useAuth();
    const loc = useLocation();
    const title = TITLES[loc.pathname] || '';
    const items = NAV.filter((n) => !n.roles || (user && n.roles.includes(user.role)));
    return (_jsxs("div", { className: "layout", children: [_jsxs("aside", { className: "sidebar", children: [_jsx("div", { className: "brand", children: "API Supply Hub" }), _jsx("nav", { children: items.map((n) => (_jsx(NavLink, { to: n.to, end: n.to === '/', className: ({ isActive }) => (isActive ? 'active' : ''), children: n.label }, n.to))) }), _jsx("div", { className: "spacer" }), _jsxs("div", { className: "me", children: [_jsxs("div", { className: "name", children: [user?.display_name || user?.username, _jsxs("span", { style: { marginLeft: 6, opacity: 0.75 }, children: ["(", user ? ROLE_LABEL[user.role] || user.role : '', ")"] })] }), _jsx("button", { className: "btn small", onClick: () => void logout(), children: "\u9000\u51FA\u767B\u5F55" })] })] }), _jsxs("div", { className: "main", children: [_jsx("header", { className: "topbar", children: _jsx("h1", { children: title }) }), _jsx("div", { className: "content", children: _jsx(Outlet, {}) })] })] }));
}
