import { jsx as _jsx, jsxs as _jsxs, Fragment as _Fragment } from "react/jsx-runtime";
import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '../lib/api';
import { ErrorBanner, Loading } from '../components/ui';
import { useAuth } from '../lib/auth';
export default function Overview() {
    const { user } = useAuth();
    const [data, setData] = useState(null);
    const [error, setError] = useState('');
    const [loading, setLoading] = useState(true);
    useEffect(() => {
        api
            .get('/overview')
            .then(setData)
            .catch((e) => setError(e.message))
            .finally(() => setLoading(false));
    }, []);
    if (loading)
        return _jsx(Loading, {});
    if (error)
        return _jsx(ErrorBanner, { error: error });
    if (!data)
        return null;
    const c = data.channels;
    return (_jsxs(_Fragment, { children: [_jsxs("div", { className: "grid-cards", children: [_jsxs("div", { className: "card stat", children: [_jsxs("div", { className: "label", children: ["\u4ECA\u65E5\u7528\u91CF\uFF08UTC ", user?.role === 'supplier_l2' ? '仅自身' : '含下属', "\uFF09"] }), _jsxs("div", { className: "value", children: ["$", data.today.usd] }), _jsxs("div", { className: "sub", children: [data.today.delta_units.toLocaleString(), " quota \u5355\u4F4D"] })] }), _jsxs("div", { className: "card stat", children: [_jsx("div", { className: "label", children: "\u8FD1 7 \u5929\u7528\u91CF" }), _jsxs("div", { className: "value", children: ["$", data.week.usd] }), _jsxs("div", { className: "sub", children: [data.week.delta_units.toLocaleString(), " quota \u5355\u4F4D"] })] }), _jsxs("div", { className: "card stat", children: [_jsx("div", { className: "label", children: "\u672C\u6708\u7528\u91CF" }), _jsxs("div", { className: "value", children: ["$", data.month.usd] }), _jsxs("div", { className: "sub", children: [data.month.delta_units.toLocaleString(), " quota \u5355\u4F4D"] })] })] }), _jsxs("div", { className: "card", children: [_jsx("h2", { children: "\u6E20\u9053\u72B6\u6001" }), _jsxs("div", { className: "grid-cards", style: { marginBottom: 0 }, children: [_jsxs("div", { className: "stat", children: [_jsx("div", { className: "label", children: "\u6E20\u9053\u603B\u6570" }), _jsx("div", { className: "value", children: c.total })] }), _jsxs("div", { className: "stat", children: [_jsx("div", { className: "label", children: "\u5DF2\u751F\u6548" }), _jsx("div", { className: "value", style: { color: 'var(--success)' }, children: c.active })] }), _jsxs("div", { className: "stat", children: [_jsx("div", { className: "label", children: "\u8349\u7A3F / \u5F85\u63D0\u4EA4" }), _jsx("div", { className: "value", children: c.draft })] }), _jsxs("div", { className: "stat", children: [_jsx("div", { className: "label", children: "\u63A8\u9001\u5931\u8D25" }), _jsx("div", { className: "value", style: { color: c.push_failed ? 'var(--danger)' : undefined }, children: c.push_failed })] }), _jsxs("div", { className: "stat", children: [_jsx("div", { className: "label", children: "\u5DF2\u505C\u7528" }), _jsx("div", { className: "value", children: c.disabled })] })] }), _jsx("div", { className: "mt12", children: _jsx(Link, { to: "/channels", children: "\u524D\u5F80\u6E20\u9053\u7BA1\u7406 \u2192" }) })] }), _jsxs("div", { className: "card", children: [_jsx("h2", { children: "\u8D26\u5355\u53E3\u5F84\u8BF4\u660E" }), _jsx("div", { className: "muted small", children: "\u7528\u91CF\u7531\u540E\u53F0\u5B9A\u65F6\u4ECE\u4E3B\u7AD9\u6E20\u9053\u7684\u7D2F\u8BA1 used_quota \u505A\u5DEE\u5F97\u5230\uFF08\u6BCF 5 \u5206\u949F\u4E00\u6B21\uFF09\uFF0C\u9996\u6B21\u62C9\u53D6\u53EA\u5EFA\u7ACB\u57FA\u7EBF\uFF1B\u91D1\u989D\u6309\u4E3B\u7AD9 quota_per_unit \u6298\u7B97\u4E3A USD\uFF081 USD = 1,000,000 micro\uFF09\u3002 \u6309\u4F9B\u5E94\u5546\u6C47\u603B\u65F6\uFF0C\u4E00\u7EA7\u4F9B\u5E94\u5546\u9ED8\u8BA4\u5305\u542B\u5176\u4E0B\u5C5E\u4E8C\u7EA7\u4F9B\u5E94\u5546\uFF0C\u53EF\u7528\u300C\u4EC5\u81EA\u8EAB\u300D\u5F00\u5173\u5207\u6362\u3002" })] })] }));
}
