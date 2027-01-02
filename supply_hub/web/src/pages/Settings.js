import { jsx as _jsx, jsxs as _jsxs, Fragment as _Fragment } from "react/jsx-runtime";
import { useCallback, useEffect, useState } from 'react';
import { api } from '../lib/api';
import { Badge, Empty, ErrorBanner, Field, Loading, Notice, Pager } from '../components/ui';
import { formatTime } from '../lib/format';
const PAGE_SIZE = 20;
export default function Settings() {
    const [tab, setTab] = useState('site');
    return (_jsxs(_Fragment, { children: [_jsx("div", { className: "card", children: _jsxs("div", { className: "row", children: [_jsx("button", { className: `btn ${tab === 'site' ? 'primary' : ''}`, onClick: () => setTab('site'), children: "\u4E3B\u7AD9\u8FDE\u63A5" }), _jsx("button", { className: `btn ${tab === 'settings' ? 'primary' : ''}`, onClick: () => setTab('settings'), children: "\u540C\u6B65\u4E0E\u91CD\u8BD5" }), _jsx("button", { className: `btn ${tab === 'audit' ? 'primary' : ''}`, onClick: () => setTab('audit'), children: "\u5BA1\u8BA1\u65E5\u5FD7" })] }) }), tab === 'site' && _jsx(MainSitePanel, {}), tab === 'settings' && _jsx(RuntimeSettingsPanel, {}), tab === 'audit' && _jsx(AuditPanel, {})] }));
}
function MainSitePanel() {
    const [site, setSite] = useState(null);
    const [endpoint, setEndpoint] = useState('');
    const [token, setToken] = useState('');
    const [userId, setUserId] = useState('0');
    const [loading, setLoading] = useState(true);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const [notice, setNotice] = useState('');
    const load = useCallback(async () => {
        setLoading(true);
        try {
            const res = await api.get('/main-site');
            setSite(res);
            setEndpoint(res.endpoint || '');
            setUserId(String(res.admin_user_id || 0));
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setLoading(false);
        }
    }, []);
    useEffect(() => {
        void load();
    }, [load]);
    const save = async () => {
        setBusy(true);
        setError('');
        setNotice('');
        try {
            await api.put('/main-site', { endpoint: endpoint.trim(), admin_token: token.trim(), admin_user_id: Number(userId) || 0 });
            setToken('');
            setNotice('主站配置已保存；请点击「测试连接」验证并刷新 quota_per_unit');
            await load();
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setBusy(false);
        }
    };
    const test = async () => {
        setBusy(true);
        setError('');
        setNotice('');
        try {
            const res = await api.post('/main-site/test');
            setNotice(`连接成功：主站版本 ${res.version || '未知'}，quota_per_unit=${res.quota_per_unit}，管理员 ${res.remote_user.username} (role=${res.remote_user.role})`);
            await load();
        }
        catch (e) {
            setError(e.message);
            await load();
        }
        finally {
            setBusy(false);
        }
    };
    if (loading)
        return _jsx(Loading, {});
    return (_jsxs("div", { className: "card", children: [_jsx("h2", { children: "\u4E3B\u7AD9\u8FDE\u63A5\uFF08new-api\uFF0C\u4E00\u671F\u4EC5\u4E00\u4E2A\u4E3B\u7AD9\uFF09" }), _jsxs(Notice, { kind: "info", children: ["Hub \u4F7F\u7528\u4E3B\u7AD9\u7BA1\u7406\u5458 Access Token \u8C03\u7528 ", _jsx("span", { className: "mono", children: "/api/channel/" }), " \u7CFB\u5217\u63A5\u53E3\u521B\u5EFA/\u66F4\u65B0/\u542F\u505C/\u5220\u9664\u6E20\u9053\u5E76\u62C9\u53D6\u6E20\u9053\u7528\u91CF\u3002Token \u4EE5 AES-256-GCM \u52A0\u5BC6\u4FDD\u5B58\uFF0C\u9875\u9762\u53EA\u663E\u793A\u5C3E 4 \u4F4D\uFF1B\u672A\u914D\u7F6E ", _jsx("span", { className: "mono", children: "SUPPLY_ENCRYPTION_KEY" }), " \u65F6\u62D2\u7EDD\u4FDD\u5B58\u51ED\u8BC1\u3002"] }), _jsx(ErrorBanner, { error: error, onClose: () => setError('') }), notice && _jsx(Notice, { kind: "success", children: notice }), site && (_jsxs("div", { className: "row", style: { gap: 20, marginBottom: 12 }, children: [_jsxs("span", { children: ["\u5F53\u524D\u72B6\u6001\uFF1A", site.endpoint ? (site.last_check_ok ? (_jsxs(Badge, { tone: "success", children: ["\u6700\u8FD1\u68C0\u67E5\u901A\u8FC7\uFF08", formatTime(site.last_checked_at), "\uFF09"] })) : site.last_checked_at ? (_jsxs(Badge, { tone: "danger", children: ["\u6700\u8FD1\u68C0\u67E5\u5931\u8D25\uFF08", formatTime(site.last_checked_at), "\uFF09"] })) : (_jsx(Badge, { children: "\u672A\u68C0\u67E5" }))) : (_jsx(Badge, { children: "\u672A\u914D\u7F6E" }))] }), _jsxs("span", { children: ["\u5DF2\u5B58 token\uFF1A", _jsx("span", { className: "mono", children: site.admin_token_hint ? `••••${site.admin_token_hint}` : '未设置' })] }), _jsxs("span", { children: ["quota_per_unit\uFF1A", site.quota_per_unit || '-'] })] })), site?.last_check_error && _jsxs("div", { className: "alert error wrap", children: ["\u6700\u8FD1\u9519\u8BEF\uFF1A", site.last_check_error] }), _jsxs("div", { className: "form-grid", children: [_jsx(Field, { label: "\u4E3B\u7AD9\u5730\u5740", hint: "\u4F8B\u5982 http://127.0.0.1:3000", children: _jsx("input", { type: "text", value: endpoint, onChange: (e) => setEndpoint(e.target.value), placeholder: "https://new-api.example.com" }) }), _jsx(Field, { label: "\u7BA1\u7406\u5458\u7528\u6237 ID\uFF08New-Api-User \u5934\uFF09", hint: "\u4E3B\u7AD9\u7BA1\u7406\u5458\u8D26\u53F7\u7684\u6570\u5B57 ID", children: _jsx("input", { type: "number", value: userId, onChange: (e) => setUserId(e.target.value) }) }), _jsx(Field, { label: "\u7BA1\u7406\u5458 Access Token", full: true, hint: "\u7559\u7A7A\u8868\u793A\u4FDD\u6301\u73B0\u6709 token \u4E0D\u53D8\uFF1B\u586B\u5199\u540E\u5C06\u8986\u76D6\u5E76\u52A0\u5BC6\u4FDD\u5B58", children: _jsx("input", { type: "password", value: token, onChange: (e) => setToken(e.target.value), autoComplete: "new-password", placeholder: site?.admin_token_hint ? '••••••••（不修改）' : '粘贴主站系统访问令牌' }) })] }), _jsxs("div", { className: "row", children: [_jsx("button", { className: "btn primary", disabled: busy || !endpoint.trim(), onClick: () => void save(), children: busy ? '处理中…' : '保存' }), _jsx("button", { className: "btn", disabled: busy || !site?.endpoint, onClick: () => void test(), children: "\u6D4B\u8BD5\u8FDE\u63A5" })] })] }));
}
function RuntimeSettingsPanel() {
    const [interval, setInterval] = useState('300');
    const [loading, setLoading] = useState(true);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const [notice, setNotice] = useState('');
    useEffect(() => {
        api
            .get('/settings')
            .then((v) => setInterval(v.usage_pull_interval_seconds || '300'))
            .catch((e) => setError(e.message))
            .finally(() => setLoading(false));
    }, []);
    const save = async () => {
        setBusy(true);
        setError('');
        setNotice('');
        try {
            const res = await api.put('/settings', { usage_pull_interval_seconds: interval.trim() });
            setInterval(res.usage_pull_interval_seconds || interval);
            setNotice('已保存；新的拉取间隔在下一个周期生效');
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setBusy(false);
        }
    };
    if (loading)
        return _jsx(Loading, {});
    return (_jsxs("div", { className: "card", children: [_jsx("h2", { children: "\u540C\u6B65\u4E0E\u91CD\u8BD5" }), _jsx(ErrorBanner, { error: error, onClose: () => setError('') }), notice && _jsx(Notice, { kind: "success", children: notice }), _jsx("div", { className: "form-grid", children: _jsx(Field, { label: "\u7528\u91CF\u62C9\u53D6\u95F4\u9694\uFF08\u79D2\uFF09", hint: "\u540E\u53F0\u5B9A\u65F6\u4ECE\u4E3B\u7AD9\u62C9\u53D6 active \u6E20\u9053 used_quota \u7684\u95F4\u9694\uFF1B\u6700\u5C0F 30\u3002\u63A8\u9001\u91CD\u8BD5\u53C2\u6570\u7531\u90E8\u7F72\u73AF\u5883\u53D8\u91CF PUSH_RETRY_MAX / PUSH_RETRY_BASE_SECONDS \u63A7\u5236\u3002", children: _jsx("input", { type: "number", min: 30, value: interval, onChange: (e) => setInterval(e.target.value) }) }) }), _jsx("button", { className: "btn primary", disabled: busy, onClick: () => void save(), children: busy ? '保存中…' : '保存' })] }));
}
function AuditPanel() {
    const [items, setItems] = useState([]);
    const [total, setTotal] = useState(0);
    const [page, setPage] = useState(1);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const load = useCallback(async () => {
        setLoading(true);
        try {
            const res = await api.get('/audit-logs', { p: page, page_size: PAGE_SIZE });
            setItems(res.items || []);
            setTotal(res.total || 0);
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setLoading(false);
        }
    }, [page]);
    useEffect(() => {
        void load();
    }, [load]);
    return (_jsxs("div", { className: "card", children: [_jsx(ErrorBanner, { error: error, onClose: () => setError('') }), loading ? (_jsx(Loading, {})) : items.length === 0 ? (_jsx(Empty, {})) : (_jsxs(_Fragment, { children: [_jsx("div", { className: "table-wrap", children: _jsxs("table", { children: [_jsx("thead", { children: _jsxs("tr", { children: [_jsx("th", { children: "ID" }), _jsx("th", { children: "\u65F6\u95F4" }), _jsx("th", { children: "\u64CD\u4F5C\u4EBA" }), _jsx("th", { children: "\u52A8\u4F5C" }), _jsx("th", { children: "\u5BF9\u8C61" }), _jsx("th", { children: "\u8BE6\u60C5" }), _jsx("th", { children: "IP" })] }) }), _jsx("tbody", { children: items.map((a) => (_jsxs("tr", { children: [_jsx("td", { children: a.id }), _jsx("td", { className: "small", children: formatTime(a.created_at) }), _jsxs("td", { children: ["#", a.actor_id] }), _jsx("td", { className: "mono small", children: a.action }), _jsxs("td", { className: "small", children: [a.target_type, "#", a.target_id] }), _jsx("td", { className: "mono small wrap", style: { maxWidth: 360 }, children: a.detail }), _jsx("td", { className: "small muted", children: a.ip })] }, a.id))) })] }) }), _jsx(Pager, { page: page, pageSize: PAGE_SIZE, total: total, onChange: setPage })] }))] }));
}
