import { jsx as _jsx, jsxs as _jsxs, Fragment as _Fragment } from "react/jsx-runtime";
import { useCallback, useEffect, useState } from 'react';
import { api } from '../lib/api';
import { Badge, Empty, ErrorBanner, Loading, Pager } from '../components/ui';
import { SYNC_TYPE_LABEL, formatTime } from '../lib/format';
import { useAuth } from '../lib/auth';
const PAGE_SIZE = 20;
const STATE_LABEL = {
    running: '运行中',
    succeeded: '成功',
    failed: '失败',
};
export default function Jobs() {
    const { user } = useAuth();
    const [items, setItems] = useState([]);
    const [total, setTotal] = useState(0);
    const [page, setPage] = useState(1);
    const [type, setType] = useState('');
    const [state, setState] = useState('');
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const res = await api.get('/sync-jobs', { p: page, page_size: PAGE_SIZE, type, state });
            setItems(res.items || []);
            setTotal(res.total || 0);
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setLoading(false);
        }
    }, [page, type, state]);
    useEffect(() => {
        void load();
    }, [load]);
    return (_jsxs("div", { className: "card", children: [_jsxs("div", { className: "row", style: { marginBottom: 12 }, children: [_jsxs("select", { value: type, onChange: (e) => {
                            setPage(1);
                            setType(e.target.value);
                        }, children: [_jsx("option", { value: "", children: "\u5168\u90E8\u7C7B\u578B" }), Object.entries(SYNC_TYPE_LABEL).map(([k, v]) => (_jsx("option", { value: k, children: v }, k)))] }), _jsxs("select", { value: state, onChange: (e) => {
                            setPage(1);
                            setState(e.target.value);
                        }, children: [_jsx("option", { value: "", children: "\u5168\u90E8\u72B6\u6001" }), Object.entries(STATE_LABEL).map(([k, v]) => (_jsx("option", { value: k, children: v }, k)))] }), _jsx("button", { className: "btn small", onClick: () => void load(), children: "\u5237\u65B0" }), user?.role !== 'super_admin' && _jsx("span", { className: "small muted", children: "\u6E20\u9053\u63A8\u9001\u4EFB\u52A1\u4E0E\u91CD\u8BD5\u8BF7\u5728\u300C\u6E20\u9053\u300D\u9875\u67E5\u770B" })] }), _jsx(ErrorBanner, { error: error, onClose: () => setError('') }), loading ? (_jsx(Loading, {})) : items.length === 0 ? (_jsx(Empty, {})) : (_jsxs(_Fragment, { children: [_jsx("div", { className: "table-wrap", children: _jsxs("table", { children: [_jsx("thead", { children: _jsxs("tr", { children: [_jsx("th", { children: "ID" }), _jsx("th", { children: "\u7C7B\u578B" }), _jsx("th", { children: "\u89E6\u53D1" }), _jsx("th", { children: "\u72B6\u6001" }), _jsx("th", { children: "\u6458\u8981" }), _jsx("th", { children: "\u9519\u8BEF" }), _jsx("th", { children: "\u5F00\u59CB" }), _jsx("th", { children: "\u7ED3\u675F" })] }) }), _jsx("tbody", { children: items.map((j) => (_jsxs("tr", { children: [_jsx("td", { children: j.id }), _jsx("td", { children: SYNC_TYPE_LABEL[j.type] || j.type }), _jsx("td", { children: j.trigger }), _jsx("td", { children: _jsx(Badge, { tone: j.state === 'succeeded' ? 'success' : j.state === 'failed' ? 'danger' : 'info', children: STATE_LABEL[j.state] || j.state }) }), _jsx("td", { className: "small mono wrap", style: { maxWidth: 260 }, children: j.summary || '-' }), _jsx("td", { className: "small wrap", style: { color: 'var(--danger)', maxWidth: 260 }, children: j.error }), _jsx("td", { className: "small", children: formatTime(j.started_at || j.created_at) }), _jsx("td", { className: "small", children: j.finished_at ? formatTime(j.finished_at) : '-' })] }, j.id))) })] }) }), _jsx(Pager, { page: page, pageSize: PAGE_SIZE, total: total, onChange: setPage })] }))] }));
}
