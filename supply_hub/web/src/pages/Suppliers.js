import { jsx as _jsx, jsxs as _jsxs, Fragment as _Fragment } from "react/jsx-runtime";
import { useCallback, useEffect, useMemo, useState } from 'react';
import { api } from '../lib/api';
import { useAuth } from '../lib/auth';
import { Badge, Empty, ErrorBanner, Field, Loading, Modal, Notice } from '../components/ui';
import { ROLE_LABEL, formatTime } from '../lib/format';
export default function Suppliers() {
    const { user } = useAuth();
    const isSuper = user?.role === 'super_admin';
    const [items, setItems] = useState([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [keyword, setKeyword] = useState('');
    const [creating, setCreating] = useState(false);
    const [secret, setSecret] = useState(null);
    const [editing, setEditing] = useState(null);
    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const res = await api.get('/suppliers', { keyword });
            setItems(res.items || []);
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setLoading(false);
        }
    }, [keyword]);
    useEffect(() => {
        void load();
    }, [load]);
    const l1List = useMemo(() => items.filter((x) => x.role === 'supplier_l1'), [items]);
    const createL2ParentMissing = isSuper && l1List.length === 0;
    const setStatus = async (u, status) => {
        if (status === 2 && !confirm(`确定停用 ${u.username} 吗？停用后该账号无法登录。${u.role === 'supplier_l1' ? '\n（一级停用不影响其下级二级账号登录）' : ''}`))
            return;
        try {
            await api.post(`/suppliers/${u.id}/status`, { status });
            await load();
        }
        catch (e) {
            setError(e.message);
        }
    };
    const resetPw = async (u) => {
        if (!confirm(`确定重置 ${u.username} 的密码吗？旧会话将全部失效。`))
            return;
        try {
            const res = await api.post(`/suppliers/${u.id}/reset-password`);
            setSecret({ username: u.username, password: res.initial_password });
        }
        catch (e) {
            setError(e.message);
        }
    };
    return (_jsxs(_Fragment, { children: [_jsx(Notice, { kind: "warn", children: isSuper
                    ? '超级管理员可创建一级供应商；二级供应商由一级供应商自行创建（或在新建时选择所属一级）。一级供应商被停用不影响其下级二级账号登录。'
                    : '一级供应商可创建和管理自己的二级供应商；按供应商汇总默认包含下属，可在账单页切换「仅自身」。' }), secret && (_jsxs(Modal, { title: "\u521D\u59CB\u5BC6\u7801\uFF08\u4EC5\u663E\u793A\u4E00\u6B21\uFF09", narrow: true, onClose: () => setSecret(null), footer: _jsx("button", { className: "btn primary", onClick: () => setSecret(null), children: "\u6211\u5DF2\u4FDD\u5B58" }), children: [_jsxs("div", { className: "muted small", style: { marginBottom: 8 }, children: ["\u8BF7\u7ACB\u5373\u628A\u8D26\u53F7\u4E0E\u5BC6\u7801\u53D1\u7ED9 ", _jsx("b", { children: secret.username }), "\uFF0C\u5173\u95ED\u540E\u65E0\u6CD5\u518D\u6B21\u67E5\u770B\uFF1A"] }), _jsxs("div", { className: "secret-box", children: ["\u7528\u6237\u540D\uFF1A", secret.username, _jsx("br", {}), "\u5BC6\u7801\uFF1A", secret.password] })] })), creating && (_jsx(CreateSupplierModal, { isSuper: isSuper, l1List: l1List, onClose: () => setCreating(false), onCreated: async (username, password) => {
                    setCreating(false);
                    if (password)
                        setSecret({ username, password });
                    await load();
                } })), editing && (_jsx(EditSupplierModal, { target: editing, onClose: () => setEditing(null), onSaved: async () => {
                    setEditing(null);
                    await load();
                } })), _jsxs("div", { className: "card", children: [_jsxs("div", { className: "row between", style: { marginBottom: 12 }, children: [_jsxs("div", { className: "row", children: [_jsx("input", { type: "text", placeholder: "\u641C\u7D22\u7528\u6237\u540D/\u663E\u793A\u540D", value: keyword, onChange: (e) => setKeyword(e.target.value), onKeyDown: (e) => e.key === 'Enter' && void load() }), _jsx("button", { className: "btn", onClick: () => void load(), children: "\u641C\u7D22" })] }), _jsx("button", { className: "btn primary", onClick: () => setCreating(true), children: "\u65B0\u5EFA\u4F9B\u5E94\u5546" })] }), createL2ParentMissing && _jsx("div", { className: "muted small", style: { marginBottom: 8 }, children: "\u9700\u5148\u521B\u5EFA\u4E00\u7EA7\u4F9B\u5E94\u5546\uFF0C\u624D\u80FD\u521B\u5EFA\u4E8C\u7EA7\u4F9B\u5E94\u5546\u3002" }), _jsx(ErrorBanner, { error: error, onClose: () => setError('') }), loading ? (_jsx(Loading, {})) : items.length === 0 ? (_jsx(Empty, {})) : (_jsx("div", { className: "table-wrap", children: _jsxs("table", { children: [_jsx("thead", { children: _jsxs("tr", { children: [_jsx("th", { children: "ID" }), _jsx("th", { children: "\u7528\u6237\u540D" }), _jsx("th", { children: "\u663E\u793A\u540D" }), _jsx("th", { children: "\u89D2\u8272" }), _jsx("th", { children: "\u4E0A\u7EA7" }), _jsx("th", { children: "\u72B6\u6001" }), _jsx("th", { children: "\u5907\u6CE8" }), _jsx("th", { children: "\u521B\u5EFA\u65F6\u95F4" }), _jsx("th", { children: "\u64CD\u4F5C" })] }) }), _jsx("tbody", { children: items.map((u) => {
                                        const parent = items.find((x) => x.id === u.parent_id);
                                        return (_jsxs("tr", { children: [_jsx("td", { children: u.id }), _jsx("td", { className: "mono", children: u.username }), _jsx("td", { children: u.display_name || '-' }), _jsx("td", { children: ROLE_LABEL[u.role] || u.role }), _jsx("td", { children: parent ? parent.username : u.parent_id ? `#${u.parent_id}` : '-' }), _jsx("td", { children: u.status === 1 ? _jsx(Badge, { tone: "success", children: "\u542F\u7528" }) : _jsx(Badge, { tone: "danger", children: "\u505C\u7528" }) }), _jsx("td", { className: "small muted", children: u.remark || '-' }), _jsx("td", { className: "small muted", children: formatTime(u.created_at) }), _jsxs("td", { className: "actions", children: [_jsx("button", { className: "btn small", onClick: () => setEditing(u), children: "\u7F16\u8F91" }), ' ', u.id !== user?.id && (_jsxs(_Fragment, { children: [u.status === 1 ? (_jsx("button", { className: "btn small danger", onClick: () => void setStatus(u, 2), children: "\u505C\u7528" })) : (_jsx("button", { className: "btn small", onClick: () => void setStatus(u, 1), children: "\u542F\u7528" })), ' ', _jsx("button", { className: "btn small", onClick: () => void resetPw(u), children: "\u91CD\u7F6E\u5BC6\u7801" })] }))] })] }, u.id));
                                    }) })] }) }))] })] }));
}
function CreateSupplierModal({ isSuper, l1List, onClose, onCreated, }) {
    const [role, setRole] = useState(isSuper ? 'supplier_l1' : 'supplier_l2');
    const [parentId, setParentId] = useState('');
    const [username, setUsername] = useState('');
    const [displayName, setDisplayName] = useState('');
    const [password, setPassword] = useState('');
    const [remark, setRemark] = useState('');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const submit = async () => {
        if (username.trim().length < 3) {
            setError('用户名至少 3 位');
            return;
        }
        if (isSuper && role === 'supplier_l2' && !parentId) {
            setError('请选择所属一级供应商');
            return;
        }
        setBusy(true);
        setError('');
        try {
            const res = await api.post('/suppliers', {
                username: username.trim(),
                display_name: displayName.trim(),
                role: isSuper ? role : 'supplier_l2',
                parent_id: isSuper && role === 'supplier_l2' ? Number(parentId) : 0,
                password,
                remark: remark.trim(),
            });
            await onCreated(res.user.username, res.initial_password);
        }
        catch (e) {
            setError(e.message);
            setBusy(false);
        }
    };
    return (_jsxs(Modal, { title: "\u65B0\u5EFA\u4F9B\u5E94\u5546", narrow: true, onClose: onClose, footer: _jsxs(_Fragment, { children: [_jsx("button", { className: "btn", onClick: onClose, children: "\u53D6\u6D88" }), _jsx("button", { className: "btn primary", disabled: busy, onClick: () => void submit(), children: busy ? '创建中…' : '创建' })] }), children: [_jsx(ErrorBanner, { error: error }), isSuper && (_jsx(Field, { label: "\u89D2\u8272", children: _jsxs("select", { value: role, onChange: (e) => setRole(e.target.value), children: [_jsx("option", { value: "supplier_l1", children: "\u4E00\u7EA7\u4F9B\u5E94\u5546" }), _jsxs("option", { value: "supplier_l2", disabled: l1List.length === 0, children: ["\u4E8C\u7EA7\u4F9B\u5E94\u5546", l1List.length === 0 ? '（需先创建一级供应商）' : ''] })] }) })), isSuper && role === 'supplier_l2' && l1List.length === 0 && _jsx(Notice, { kind: "warn", children: "\u5C1A\u65E0\u53EF\u9009\u7684\u4E00\u7EA7\u4F9B\u5E94\u5546\uFF0C\u8BF7\u5148\u9009\u62E9\u300C\u4E00\u7EA7\u4F9B\u5E94\u5546\u300D\u89D2\u8272\u521B\u5EFA\u3002" }), isSuper && role === 'supplier_l2' && l1List.length > 0 && (_jsx(Field, { label: "\u6240\u5C5E\u4E00\u7EA7\u4F9B\u5E94\u5546", children: _jsxs("select", { value: parentId, onChange: (e) => setParentId(e.target.value), children: [_jsx("option", { value: "", children: "\u8BF7\u9009\u62E9" }), l1List.map((x) => (_jsxs("option", { value: x.id, children: [x.display_name || x.username, " (", x.username, ")"] }, x.id)))] }) })), _jsx(Field, { label: "\u7528\u6237\u540D", hint: "\u81F3\u5C11 3 \u4F4D\uFF0C\u767B\u5F55\u7528", children: _jsx("input", { type: "text", value: username, onChange: (e) => setUsername(e.target.value), autoFocus: true }) }), _jsx(Field, { label: "\u663E\u793A\u540D", children: _jsx("input", { type: "text", value: displayName, onChange: (e) => setDisplayName(e.target.value) }) }), _jsx(Field, { label: "\u521D\u59CB\u5BC6\u7801", hint: "\u7559\u7A7A\u5219\u81EA\u52A8\u751F\u6210\u968F\u673A\u5BC6\u7801\uFF08\u521B\u5EFA\u540E\u53EA\u663E\u793A\u4E00\u6B21\uFF09", children: _jsx("input", { type: "text", value: password, onChange: (e) => setPassword(e.target.value) }) }), _jsx(Field, { label: "\u5907\u6CE8", children: _jsx("input", { type: "text", value: remark, onChange: (e) => setRemark(e.target.value) }) })] }));
}
function EditSupplierModal({ target, onClose, onSaved }) {
    const [displayName, setDisplayName] = useState(target.display_name || '');
    const [remark, setRemark] = useState(target.remark || '');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const submit = async () => {
        setBusy(true);
        setError('');
        try {
            await api.put(`/suppliers/${target.id}`, { display_name: displayName.trim(), remark: remark.trim() });
            await onSaved();
        }
        catch (e) {
            setError(e.message);
            setBusy(false);
        }
    };
    return (_jsxs(Modal, { title: `编辑 ${target.username}`, narrow: true, onClose: onClose, footer: _jsxs(_Fragment, { children: [_jsx("button", { className: "btn", onClick: onClose, children: "\u53D6\u6D88" }), _jsx("button", { className: "btn primary", disabled: busy, onClick: () => void submit(), children: busy ? '保存中…' : '保存' })] }), children: [_jsx(ErrorBanner, { error: error }), _jsx(Field, { label: "\u663E\u793A\u540D", children: _jsx("input", { type: "text", value: displayName, onChange: (e) => setDisplayName(e.target.value), autoFocus: true }) }), _jsx(Field, { label: "\u5907\u6CE8", children: _jsx("textarea", { value: remark, onChange: (e) => setRemark(e.target.value), rows: 3 }) })] }));
}
