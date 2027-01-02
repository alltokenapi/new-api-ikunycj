import { jsx as _jsx, jsxs as _jsxs, Fragment as _Fragment } from "react/jsx-runtime";
import { useCallback, useEffect, useState } from 'react';
import { api } from '../lib/api';
import { useAuth } from '../lib/auth';
import { Badge, Empty, ErrorBanner, Loading, Notice, Pager } from '../components/ui';
import { ISSUE_KIND_LABEL, daysAgoUTC, formatNumber, formatTime, todayUTC } from '../lib/format';
const GROUP_OPTIONS = [
    { value: 'day', label: '按日' },
    { value: 'channel', label: '按渠道' },
    { value: 'supplier', label: '按供应商' },
];
const PAGE_SIZE = 20;
export default function Bills() {
    const { user } = useAuth();
    const isSuper = user?.role === 'super_admin';
    const isL1 = user?.role === 'supplier_l1';
    const [tab, setTab] = useState('summary');
    // 汇总
    const [from, setFrom] = useState(daysAgoUTC(6));
    const [to, setTo] = useState(todayUTC());
    const [groupBy, setGroupBy] = useState('day');
    const [scope, setScope] = useState('tree');
    const [channelId, setChannelId] = useState('');
    const [summary, setSummary] = useState(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [notice, setNotice] = useState('');
    const [pulling, setPulling] = useState(false);
    const [channels, setChannels] = useState([]);
    // 增量流水
    const [deltas, setDeltas] = useState([]);
    const [deltaTotal, setDeltaTotal] = useState(0);
    const [deltaPage, setDeltaPage] = useState(1);
    const [deltaChannelId, setDeltaChannelId] = useState('');
    const [deltaLoading, setDeltaLoading] = useState(false);
    // 异常
    const [issueState, setIssueState] = useState('open');
    const [issues, setIssues] = useState([]);
    const [issueTotal, setIssueTotal] = useState(0);
    const [issuePage, setIssuePage] = useState(1);
    const [issueLoading, setIssueLoading] = useState(false);
    const loadSummary = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const res = await api.get('/usage/summary', {
                from,
                to,
                group_by: groupBy,
                scope: isL1 || isSuper ? scope : undefined,
                channel_id: channelId,
            });
            setSummary(res);
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setLoading(false);
        }
    }, [from, to, groupBy, scope, channelId, isL1, isSuper]);
    const loadDeltas = useCallback(async () => {
        setDeltaLoading(true);
        setError('');
        try {
            const res = await api.get('/usage/deltas', {
                p: deltaPage,
                page_size: PAGE_SIZE,
                channel_id: deltaChannelId,
                from,
                to,
            });
            setDeltas(res.items || []);
            setDeltaTotal(res.total || 0);
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setDeltaLoading(false);
        }
    }, [deltaPage, deltaChannelId, from, to]);
    const loadIssues = useCallback(async () => {
        setIssueLoading(true);
        setError('');
        try {
            const res = await api.get('/usage/issues', { state: issueState, p: issuePage, page_size: PAGE_SIZE });
            setIssues(res.items || []);
            setIssueTotal(res.total || 0);
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setIssueLoading(false);
        }
    }, [issueState, issuePage]);
    useEffect(() => {
        api
            .get('/channels', { page_size: 100 })
            .then((r) => setChannels(r.items || []))
            .catch(() => undefined);
    }, []);
    useEffect(() => {
        if (tab === 'summary')
            void loadSummary();
    }, [tab, loadSummary]);
    useEffect(() => {
        if (tab === 'deltas')
            void loadDeltas();
    }, [tab, loadDeltas]);
    useEffect(() => {
        if (tab === 'issues')
            void loadIssues();
    }, [tab, loadIssues]);
    const channelName = (id) => channels.find((c) => c.id === id)?.name || `#${id}`;
    const reloadCurrent = useCallback(async () => {
        if (tab === 'summary')
            await loadSummary();
        else if (tab === 'deltas')
            await loadDeltas();
        else
            await loadIssues();
    }, [tab, loadSummary, loadDeltas, loadIssues]);
    // refreshNow 只重新读取本地已入库的数据（不打主站）。
    const refreshNow = async () => {
        setError('');
        await reloadCurrent();
    };
    // pullNow 直接调用主站拉取渠道 used_quota 并抄表入账，随后刷新当前视图。
    const pullNow = async () => {
        setPulling(true);
        setError('');
        setNotice('');
        try {
            const res = await api.post('/usage/pull');
            let msg = `已从主站拉取：检查 ${res.checked} 个渠道，更新 ${res.updated} 个，新增增量 ${res.deltas} 条，新基线 ${res.baseline} 个，异常 ${res.issues} 个，失败 ${res.failed} 个`;
            if (res.checked === 0)
                msg = '已连接主站，但当前没有「已生效」的渠道可拉取';
            if (res.failed > 0)
                msg += '（部分渠道拉取失败，请稍后重试或查看任务页）';
            setNotice(msg);
            await reloadCurrent();
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setPulling(false);
        }
    };
    const resolveIssue = async (id) => {
        if (!confirm('确认已处理该异常？标记为已处理后将不再出现在 open 列表。'))
            return;
        try {
            await api.post(`/usage/issues/${id}/resolve`);
            await loadIssues();
        }
        catch (e) {
            setError(e.message);
        }
    };
    return (_jsxs(_Fragment, { children: [_jsx("div", { className: "card", children: _jsxs("div", { className: "row between", children: [_jsxs("div", { className: "row", children: [_jsx("button", { className: `btn ${tab === 'summary' ? 'primary' : ''}`, onClick: () => setTab('summary'), children: "\u7528\u91CF\u6C47\u603B" }), _jsx("button", { className: `btn ${tab === 'deltas' ? 'primary' : ''}`, onClick: () => setTab('deltas'), children: "\u589E\u91CF\u6D41\u6C34" }), _jsx("button", { className: `btn ${tab === 'issues' ? 'primary' : ''}`, onClick: () => setTab('issues'), children: "\u5F02\u5E38\u8BB0\u5F55" })] }), _jsxs("div", { className: "row", children: [_jsx("button", { className: "btn", onClick: () => void refreshNow(), children: "\u5237\u65B0" }), _jsx("button", { className: "btn primary", disabled: pulling, onClick: () => void pullNow(), title: "\u8C03\u7528\u4E3B\u7AD9\u63A5\u53E3\u62C9\u53D6\u5F53\u524D\u53EF\u89C1\u6E20\u9053\u7684 used_quota \u5E76\u6284\u8868\u5165\u8D26", children: pulling ? '拉取中…' : '从主站拉取' })] })] }) }), _jsx(Notice, { kind: "info", children: user?.role === 'super_admin'
                    ? '账单数据隔离：当前为超级管理员，可查看全部供应商渠道的账单。'
                    : user?.role === 'supplier_l1'
                        ? '账单数据隔离：仅可查看您自己及下属二级供应商渠道的账单，其他供应商的渠道账单不可见。'
                        : '账单数据隔离：仅可查看您自己渠道的账单，其他供应商的渠道账单不可见。' }), _jsx("div", { className: "card", children: _jsxs("div", { className: "row", style: { marginBottom: 4 }, children: [_jsx("span", { className: "muted small", children: "\u65E5\u671F\uFF08UTC\uFF09" }), _jsx("input", { type: "date", value: from, onChange: (e) => setFrom(e.target.value) }), _jsx("span", { className: "muted", children: "\u81F3" }), _jsx("input", { type: "date", value: to, onChange: (e) => setTo(e.target.value) }), _jsx("button", { className: "btn small", onClick: () => {
                                setFrom(daysAgoUTC(6));
                                setTo(todayUTC());
                            }, children: "\u8FD1 7 \u5929" }), _jsx("button", { className: "btn small", onClick: () => {
                                setFrom(todayUTC());
                                setTo(todayUTC());
                            }, children: "\u4ECA\u5929" }), _jsx("span", { className: "muted small", style: { marginLeft: 8 }, children: "\u6E20\u9053" }), _jsxs("select", { value: tab === 'deltas' ? deltaChannelId : channelId, onChange: (e) => {
                                if (tab === 'deltas') {
                                    setDeltaChannelId(e.target.value);
                                    setDeltaPage(1);
                                }
                                else {
                                    setChannelId(e.target.value);
                                }
                            }, children: [_jsx("option", { value: "", children: "\u5168\u90E8\u6E20\u9053" }), channels.map((c) => (_jsx("option", { value: c.id, children: c.name }, c.id)))] })] }) }), notice && (_jsx("div", { className: "alert success", children: _jsxs("div", { className: "row between", children: [_jsx("span", { className: "wrap grow", children: notice }), _jsx("button", { className: "btn link small", onClick: () => setNotice(''), children: "\u5173\u95ED" })] }) })), _jsx(ErrorBanner, { error: error, onClose: () => setError('') }), tab === 'summary' && (_jsxs("div", { className: "card", children: [_jsxs("div", { className: "row between", style: { marginBottom: 12 }, children: [_jsx("div", { className: "row", children: GROUP_OPTIONS.map((g) => (_jsx("button", { className: `btn small ${groupBy === g.value ? 'primary' : ''}`, onClick: () => setGroupBy(g.value), children: g.label }, g.value))) }), (isL1 || isSuper) && (_jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: scope === 'self', onChange: (e) => setScope(e.target.checked ? 'self' : 'tree') }), "\u4EC5\u81EA\u8EAB\uFF08\u4E0D\u5305\u542B\u4E0B\u5C5E\uFF09"] }))] }), loading ? (_jsx(Loading, {})) : summary ? (_jsxs(_Fragment, { children: [_jsxs("div", { className: "grid-cards", children: [_jsxs("div", { className: "card stat", style: { marginBottom: 0 }, children: [_jsx("div", { className: "label", children: "\u533A\u95F4\u5408\u8BA1\u91D1\u989D\uFF08USD\uFF09" }), _jsxs("div", { className: "value", children: ["$", summary.usd] }), _jsxs("div", { className: "sub", children: [formatNumber(summary.delta_units), " quota \u5355\u4F4D"] })] }), _jsxs("div", { className: "card stat", style: { marginBottom: 0 }, children: [_jsx("div", { className: "label", children: "\u533A\u95F4" }), _jsxs("div", { className: "value", style: { fontSize: 16 }, children: [summary.from || '不限', " ~ ", summary.to || '不限'] }), _jsxs("div", { className: "sub", children: ["\u8303\u56F4\uFF1A", user?.role === 'supplier_l2' ? '仅自身' : scope === 'self' ? '仅自身' : '含下属', " \u00B7 \u5206\u7EC4\uFF1A", GROUP_OPTIONS.find((g) => g.value === summary.group_by)?.label] })] })] }), summary.items.length === 0 ? (_jsx(Empty, { children: "\u8BE5\u533A\u95F4\u6682\u65E0\u7528\u91CF\u6570\u636E\uFF08\u9996\u6B21\u62C9\u53D6\u53EA\u5EFA\u7ACB\u57FA\u7EBF\uFF0C\u4E4B\u540E\u6309\u589E\u91CF\u5165\u8D26\uFF09" })) : (_jsx("div", { className: "table-wrap", children: _jsxs("table", { children: [_jsx("thead", { children: _jsxs("tr", { children: [_jsx("th", { children: summary.group_by === 'day' ? '日期（UTC）' : summary.group_by === 'channel' ? '渠道' : '供应商' }), _jsx("th", { children: "\u589E\u91CF\u5355\u4F4D" }), _jsx("th", { children: "\u91D1\u989D\uFF08USD\uFF09" }), _jsx("th", { children: "\u8BFB\u6570\u6B21\u6570" })] }) }), _jsx("tbody", { children: summary.items.map((it) => (_jsxs("tr", { children: [_jsx("td", { children: it.label || it.key }), _jsx("td", { children: formatNumber(it.delta_units) }), _jsxs("td", { children: ["$", it.usd] }), _jsx("td", { children: it.readings })] }, it.key))) })] }) }))] })) : null] })), tab === 'deltas' && (_jsx("div", { className: "card", children: deltaLoading ? (_jsx(Loading, {})) : deltas.length === 0 ? (_jsx(Empty, { children: "\u8BE5\u533A\u95F4\u6682\u65E0\u589E\u91CF\u6D41\u6C34" })) : (_jsxs(_Fragment, { children: [_jsx("div", { className: "table-wrap", children: _jsxs("table", { children: [_jsx("thead", { children: _jsxs("tr", { children: [_jsx("th", { children: "\u65F6\u95F4" }), _jsx("th", { children: "\u6E20\u9053" }), _jsx("th", { children: "\u539F\u5355\u4F4D" }), _jsx("th", { children: "\u65B0\u5355\u4F4D" }), _jsx("th", { children: "\u589E\u91CF\u5355\u4F4D" }), _jsx("th", { children: "\u6BCF\u5355\u4F4D" }), _jsx("th", { children: "\u91D1\u989D\uFF08USD\uFF09" })] }) }), _jsx("tbody", { children: deltas.map((d) => (_jsxs("tr", { children: [_jsx("td", { className: "small", children: formatTime(d.period_end) }), _jsx("td", { children: channelName(d.channel_id) }), _jsx("td", { children: formatNumber(d.from_units) }), _jsx("td", { children: formatNumber(d.to_units) }), _jsx("td", { children: formatNumber(d.delta_units) }), _jsx("td", { children: d.per_unit }), _jsxs("td", { children: ["$", d.usd] })] }, d.id))) })] }) }), _jsx(Pager, { page: deltaPage, pageSize: PAGE_SIZE, total: deltaTotal, onChange: setDeltaPage })] })) })), tab === 'issues' && (_jsxs("div", { className: "card", children: [_jsx("div", { className: "row", style: { marginBottom: 12 }, children: _jsxs("select", { value: issueState, onChange: (e) => {
                                setIssueState(e.target.value);
                                setIssuePage(1);
                            }, children: [_jsx("option", { value: "open", children: "\u5F85\u5904\u7406" }), _jsx("option", { value: "resolved", children: "\u5DF2\u5904\u7406" }), _jsx("option", { value: "", children: "\u5168\u90E8" })] }) }), _jsx(Notice, { kind: "info", children: "\u56DE\u9000\u3001\u5355\u4F4D\u53D8\u5316\u3001\u4E3B\u7AD9\u6E20\u9053\u4E0D\u5B58\u5728\u7B49\u5F02\u5E38\u4F1A\u6682\u505C\u8BE5\u6E20\u9053\u5165\u8D26\u5E76\u5728\u6B64\u5C55\u793A\uFF0C\u4EBA\u5DE5\u6838\u5BF9\u540E\u53EF\u6807\u8BB0\u4E3A\u5DF2\u5904\u7406\u3002" }), issueLoading ? (_jsx(Loading, {})) : issues.length === 0 ? (_jsx(Empty, { children: "\u6682\u65E0\u5F02\u5E38\u8BB0\u5F55" })) : (_jsxs(_Fragment, { children: [_jsx("div", { className: "table-wrap", children: _jsxs("table", { children: [_jsx("thead", { children: _jsxs("tr", { children: [_jsx("th", { children: "ID" }), _jsx("th", { children: "\u65F6\u95F4" }), _jsx("th", { children: "\u6E20\u9053" }), _jsx("th", { children: "\u7C7B\u578B" }), _jsx("th", { children: "\u8BE6\u60C5" }), _jsx("th", { children: "\u4E0A\u6B21 / \u672C\u6B21\u5355\u4F4D" }), _jsx("th", { children: "\u72B6\u6001" }), _jsx("th", {})] }) }), _jsx("tbody", { children: issues.map((it) => (_jsxs("tr", { children: [_jsx("td", { children: it.id }), _jsx("td", { className: "small", children: formatTime(it.created_at) }), _jsx("td", { children: channelName(it.channel_id) }), _jsx("td", { children: _jsx(Badge, { tone: "danger", children: ISSUE_KIND_LABEL[it.kind] || it.kind }) }), _jsx("td", { className: "wrap small", style: { maxWidth: 320 }, children: it.detail }), _jsxs("td", { className: "small", children: [formatNumber(it.prev_units), " / ", formatNumber(it.cur_units)] }), _jsx("td", { children: it.state === 'open' ? _jsx(Badge, { tone: "danger", children: "\u5F85\u5904\u7406" }) : _jsx(Badge, { tone: "success", children: "\u5DF2\u5904\u7406" }) }), _jsx("td", { children: it.state === 'open' && (isSuper || isL1) && (_jsx("button", { className: "btn small", onClick: () => void resolveIssue(it.id), children: "\u6807\u8BB0\u5DF2\u5904\u7406" })) })] }, it.id))) })] }) }), _jsx(Pager, { page: issuePage, pageSize: PAGE_SIZE, total: issueTotal, onChange: setIssuePage })] }))] }))] }));
}
