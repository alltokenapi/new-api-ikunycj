import { jsx as _jsx, jsxs as _jsxs, Fragment as _Fragment } from "react/jsx-runtime";
import { useCallback, useEffect, useState } from 'react';
import { api } from '../lib/api';
import { useAuth } from '../lib/auth';
import { Badge, Empty, ErrorBanner, Loading, Modal, Notice, Pager } from '../components/ui';
import { ACTION_LABEL, CHANNEL_STATUS_LABEL, CHANNEL_STATUS_TONE, JOB_STATE_LABEL, formatTime, } from '../lib/format';
import { channelTypeLabel } from '../lib/channelTypes';
import { ChannelFormModal } from '../components/ChannelFormModal';
import { ChannelTestModal } from '../components/ChannelTestModal';
const PAGE_SIZE = 20;
export default function Channels() {
    const { user } = useAuth();
    const [items, setItems] = useState([]);
    const [total, setTotal] = useState(0);
    const [page, setPage] = useState(1);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [notice, setNotice] = useState('');
    const [status, setStatus] = useState('');
    const [keyword, setKeyword] = useState('');
    const [ownerId, setOwnerId] = useState('');
    const [owners, setOwners] = useState([]);
    const [editing, setEditing] = useState(null);
    const [detail, setDetail] = useState(null);
    const [testing, setTesting] = useState(null);
    const [busyId, setBusyId] = useState(null);
    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const res = await api.get('/channels', {
                p: page,
                page_size: PAGE_SIZE,
                status,
                keyword,
                owner_id: user?.role === 'super_admin' ? ownerId : undefined,
            });
            setItems(res.items || []);
            setTotal(res.total || 0);
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setLoading(false);
        }
    }, [page, status, keyword, ownerId, user?.role]);
    useEffect(() => {
        void load();
    }, [load]);
    useEffect(() => {
        if (user?.role !== 'super_admin')
            return;
        api
            .get('/suppliers')
            .then((r) => setOwners((r.items || []).filter((u) => u.role !== 'super_admin')))
            .catch(() => undefined);
    }, [user?.role]);
    // 有任务进行中时自动刷新列表
    const hasPending = items.some((c) => c.status === 'pushing' || c.status === 'testing');
    useEffect(() => {
        if (!hasPending)
            return;
        const t = setInterval(() => void load(), 2500);
        return () => clearInterval(t);
    }, [hasPending, load]);
    const openTest = (ch) => {
        setError('');
        setNotice('');
        setTesting(ch);
    };
    const runPush = async (ch) => {
        if (!ch.test_supported && !ch.last_test_ok) {
            if (!confirm('该渠道类型不支持自动连通性测试，确认已人工核验可用并提交到主站？'))
                return;
        }
        setBusyId(ch.id);
        setError('');
        setNotice('');
        try {
            const res = await api.post(`/channels/${ch.id}/push`, {
                human_confirmed: !ch.last_test_ok,
            });
            setNotice(`「${ch.name}」已提交主站任务 #${res.job_id}（${ACTION_LABEL[res.action] || res.action}），稍候自动执行`);
            await load();
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setBusyId(null);
        }
    };
    const toggleStatus = async (ch) => {
        const target = ch.status === 'active' ? 2 : 1;
        if (target === 2 && !confirm(`确定停用「${ch.name}」吗？主站渠道将同步停用。`))
            return;
        setBusyId(ch.id);
        setError('');
        try {
            await api.post(`/channels/${ch.id}/status`, { status: target });
            setNotice(`「${ch.name}」${target === 1 ? '启用' : '停用'}任务已提交`);
            await load();
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setBusyId(null);
        }
    };
    const remove = async (ch) => {
        const msg = ch.remote_channel_id > 0
            ? `「${ch.name}」已推送主站（主站 ID ${ch.remote_channel_id}）。\n删除会先同步删除主站渠道，成功后再删除本地记录。确认删除？`
            : `确定删除「${ch.name}」吗？`;
        if (!confirm(msg))
            return;
        setBusyId(ch.id);
        setError('');
        setNotice('');
        try {
            const res = await api.del(`/channels/${ch.id}`);
            if (res && res.pending_delete) {
                setNotice(`「${ch.name}」删除任务 #${res.job_id} 已提交，主站删除成功后本地记录将被移除`);
            }
            else {
                setNotice(`「${ch.name}」已删除`);
            }
            await load();
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setBusyId(null);
        }
    };
    const canCreate = true;
    return (_jsxs(_Fragment, { children: [editing && (_jsx(ChannelFormModal, { channel: editing === 'new' ? null : editing, onClose: () => setEditing(null), onSaved: async (saved, count) => {
                    setEditing(null);
                    if (count && count > 1) {
                        setNotice(`已批量创建 ${count} 个渠道（首个：${saved.name}）`);
                    }
                    else {
                        setNotice(`渠道「${saved.name}」已保存`);
                    }
                    await load();
                } })), detail && _jsx(ChannelDetailModal, { channelId: detail.id, onClose: () => setDetail(null), onChanged: load }), testing && (_jsx(ChannelTestModal, { channel: testing, onClose: () => {
                    setTesting(null);
                    void load();
                }, onChanged: load })), _jsxs("div", { className: "card", children: [_jsxs("div", { className: "row between", style: { marginBottom: 12 }, children: [_jsxs("div", { className: "row", children: [_jsxs("select", { value: status, onChange: (e) => {
                                            setPage(1);
                                            setStatus(e.target.value);
                                        }, children: [_jsx("option", { value: "", children: "\u5168\u90E8\u72B6\u6001" }), Object.entries(CHANNEL_STATUS_LABEL).map(([k, v]) => (_jsx("option", { value: k, children: v }, k)))] }), user?.role === 'super_admin' && (_jsxs("select", { value: ownerId, onChange: (e) => {
                                            setPage(1);
                                            setOwnerId(e.target.value);
                                        }, children: [_jsx("option", { value: "", children: "\u5168\u90E8\u5F52\u5C5E" }), owners.map((o) => (_jsxs("option", { value: o.id, children: [o.display_name || o.username, " (", o.username, ")"] }, o.id)))] })), _jsx("input", { type: "text", placeholder: "\u641C\u7D22\u6E20\u9053\u540D", value: keyword, onChange: (e) => setKeyword(e.target.value), onKeyDown: (e) => {
                                            if (e.key === 'Enter') {
                                                setPage(1);
                                                void load();
                                            }
                                        } }), _jsx("button", { className: "btn", onClick: () => {
                                            setPage(1);
                                            void load();
                                        }, children: "\u67E5\u8BE2" })] }), canCreate && (_jsx("button", { className: "btn primary", onClick: () => setEditing('new'), children: "\u65B0\u5EFA\u6E20\u9053" }))] }), _jsx(Notice, { kind: "info", children: "\u6D41\u7A0B\uFF1A\u65B0\u5EFA\u6E20\u9053\uFF08\u652F\u6301\u5355 key / \u6BCF\u884C\u4E00\u4E2A key \u6279\u91CF\u521B\u5EFA / \u591A key \u5408\u5E76\u4E3A\u4E00\u4E2A\u6E20\u9053\uFF0C\u5B57\u6BB5\u968F\u6E20\u9053\u7C7B\u578B\u53D8\u5316\uFF0C\u4E0E\u4E3B\u7AD9\u521B\u5EFA\u89C4\u5219\u4E00\u81F4\uFF09\u2192 \u6D4B\u8BD5\u8FDE\u901A\u6027 \u2192 \u901A\u8FC7\u540E\u63D0\u4EA4\u4E3B\u7AD9\uFF08\u65E0\u9700\u4EBA\u5DE5\u5BA1\u6838\uFF0C\u63A8\u9001\u6210\u529F\u5373\u751F\u6548\uFF09\u2192 \u5B9A\u65F6\u62C9\u53D6\u7528\u91CF\u3002\u4FEE\u6539 key \u6216\u5F71\u54CD\u8FDE\u901A\u7684\u5B57\u6BB5\u540E\u9700\u91CD\u65B0\u6D4B\u8BD5\u624D\u80FD\u518D\u6B21\u540C\u6B65\u3002" }), notice && (_jsx("div", { className: "alert success", children: _jsxs("div", { className: "row between", children: [_jsx("span", { className: "wrap grow", children: notice }), _jsx("button", { className: "btn link small", onClick: () => setNotice(''), children: "\u5173\u95ED" })] }) })), _jsx(ErrorBanner, { error: error, onClose: () => setError('') }), loading && items.length === 0 ? (_jsx(Loading, {})) : items.length === 0 ? (_jsx(Empty, { children: "\u6682\u65E0\u6E20\u9053\uFF0C\u70B9\u51FB\u53F3\u4E0A\u89D2\u300C\u65B0\u5EFA\u6E20\u9053\u300D\u5F00\u59CB" })) : (_jsx("div", { className: "table-wrap", children: _jsxs("table", { children: [_jsx("thead", { children: _jsxs("tr", { children: [_jsx("th", { children: "ID" }), _jsx("th", { children: "\u540D\u79F0" }), _jsx("th", { children: "\u5F52\u5C5E" }), _jsx("th", { children: "\u7C7B\u578B" }), _jsx("th", { children: "\u72B6\u6001" }), _jsx("th", { children: "\u6700\u8FD1\u6D4B\u8BD5" }), _jsx("th", { children: "\u4E3B\u7AD9" }), _jsx("th", { children: "key" }), _jsx("th", { children: "\u64CD\u4F5C" })] }) }), _jsx("tbody", { children: items.map((ch) => {
                                        const tested = ch.last_test_ok;
                                        const busy = busyId === ch.id;
                                        const canPush = ch.test_supported ? tested : true;
                                        const pushDisabled = busy || !canPush || ch.status === 'disabled' || ch.status === 'testing' || ch.status === 'pushing';
                                        const pushLabel = ch.remote_channel_id > 0 ? '同步更新' : '提交主站';
                                        return (_jsxs("tr", { children: [_jsx("td", { children: ch.id }), _jsxs("td", { children: [_jsx("button", { className: "btn link", onClick: () => setDetail(ch), style: { padding: 0 }, children: ch.name }), _jsx("div", { className: "small muted truncate", style: { maxWidth: 220 }, title: ch.base_url, children: ch.base_url || '(默认地址)' })] }), _jsx("td", { children: ch.owner_name || `#${ch.owner_id}` }), _jsx("td", { children: channelTypeLabel(ch.type) }), _jsx("td", { children: _jsx(Badge, { tone: CHANNEL_STATUS_TONE[ch.status] || 'muted', children: CHANNEL_STATUS_LABEL[ch.status] || ch.status }) }), _jsxs("td", { children: [ch.last_test_at ? (_jsxs(_Fragment, { children: [ch.last_test_ok ? _jsx(Badge, { tone: "success", children: "\u901A\u8FC7" }) : _jsx(Badge, { tone: "danger", children: "\u5931\u8D25" }), ' ', _jsxs("span", { className: "small muted", children: [ch.response_time_ms, "ms"] }), !ch.last_test_ok && ch.last_test_error && (_jsx("div", { className: "small", style: { color: 'var(--danger)', maxWidth: 240 }, children: _jsx("div", { className: "truncate", title: ch.last_test_error, children: ch.last_test_error }) }))] })) : (_jsx("span", { className: "small muted", children: "\u672A\u6D4B\u8BD5" })), !ch.test_supported && _jsx("div", { className: "small muted", children: "\u4E0D\u652F\u6301\u81EA\u52A8\u6D4B\u8BD5" })] }), _jsxs("td", { children: [ch.remote_channel_id > 0 ? (_jsxs("span", { className: "mono small", children: ["#", ch.remote_channel_id] })) : (_jsx("span", { className: "small muted", children: "\u672A\u63A8\u9001" })), ch.remote_sync_error && (_jsx("div", { className: "small", style: { color: 'var(--danger)', maxWidth: 200 }, children: _jsx("div", { className: "truncate", title: ch.remote_sync_error, children: ch.remote_sync_error }) }))] }), _jsxs("td", { className: "mono small", children: ["\u2022\u2022\u2022\u2022", ch.key_hint, ch.is_multi_key && _jsxs("div", { className: "small muted", children: ["\u591A key \u00D7 ", ch.multi_key_size] })] }), _jsxs("td", { className: "actions", children: [ch.test_supported && (_jsx("button", { className: "btn small", disabled: busy || ch.status === 'disabled' || ch.status === 'testing', onClick: () => openTest(ch), children: "\u6D4B\u8BD5" })), ' ', _jsx("button", { className: "btn small primary", disabled: pushDisabled, title: !canPush ? '请先测试连通性（任一模型通过即可）' : ch.test_supported ? '' : '不支持自动测试，提交时需人工确认', onClick: () => void runPush(ch), children: pushLabel }), ' ', ch.remote_channel_id > 0 && (_jsxs(_Fragment, { children: [ch.status === 'active' ? (_jsx("button", { className: "btn small", disabled: busy, onClick: () => void toggleStatus(ch), children: "\u505C\u7528" })) : ch.status === 'disabled' ? (_jsx("button", { className: "btn small", disabled: busy, onClick: () => void toggleStatus(ch), children: "\u542F\u7528" })) : null, ' '] })), _jsx("button", { className: "btn small", onClick: () => setEditing(ch), children: "\u7F16\u8F91" }), ' ', _jsx("button", { className: "btn small danger", disabled: busy, onClick: () => void remove(ch), children: "\u5220\u9664" })] })] }, ch.id));
                                    }) })] }) })), _jsx(Pager, { page: page, pageSize: PAGE_SIZE, total: total, onChange: setPage })] })] }));
}
function ChannelDetailModal({ channelId, onClose, onChanged, }) {
    const [ch, setCh] = useState(null);
    const [tests, setTests] = useState([]);
    const [jobs, setJobs] = useState([]);
    const [error, setError] = useState('');
    const [notice, setNotice] = useState('');
    const [loading, setLoading] = useState(true);
    const load = useCallback(async () => {
        setError('');
        try {
            const [c, t, j] = await Promise.all([
                api.get(`/channels/${channelId}`),
                api.get(`/channels/${channelId}/tests`),
                api.get(`/channels/${channelId}/push-jobs`),
            ]);
            setCh(c);
            setTests(t.items || []);
            setJobs(j.items || []);
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setLoading(false);
        }
    }, [channelId]);
    useEffect(() => {
        void load();
    }, [load]);
    const retry = async (job) => {
        setError('');
        setNotice('');
        try {
            await api.post(`/push-jobs/${job.id}/retry`);
            setNotice(`任务 #${job.id} 已重新入队，稍候自动执行`);
            await load();
            await onChanged();
        }
        catch (e) {
            setError(e.message);
        }
    };
    return (_jsxs(Modal, { title: ch ? `渠道详情：${ch.name}` : '渠道详情', onClose: onClose, footer: _jsx("button", { className: "btn", onClick: onClose, children: "\u5173\u95ED" }), children: [_jsx(ErrorBanner, { error: error, onClose: () => setError('') }), notice && _jsx(Notice, { kind: "success", children: notice }), loading ? (_jsx(Loading, {})) : ch ? (_jsxs(_Fragment, { children: [_jsx("table", { style: { marginBottom: 14 }, children: _jsxs("tbody", { children: [_jsxs("tr", { children: [_jsx("th", { style: { width: 120 }, children: "\u72B6\u6001" }), _jsx("td", { children: _jsx(Badge, { tone: CHANNEL_STATUS_TONE[ch.status] || 'muted', children: CHANNEL_STATUS_LABEL[ch.status] || ch.status }) })] }), _jsxs("tr", { children: [_jsx("th", { children: "\u7C7B\u578B / Base URL" }), _jsxs("td", { children: [channelTypeLabel(ch.type), " \u00B7 ", _jsx("span", { className: "mono", children: ch.base_url || '(默认)' })] })] }), _jsxs("tr", { children: [_jsx("th", { children: "Key" }), _jsxs("td", { className: "mono", children: ["\u2022\u2022\u2022\u2022", ch.key_hint, ' ', _jsxs("span", { className: "muted small", children: ["\uFF08v", ch.key_version, "\uFF0C\u4EC5\u663E\u793A\u5C3E\u53F7", ch.is_multi_key ? `；多 key，共 ${ch.multi_key_size} 个，策略 ${ch.multi_key_strategy || 'random'}` : '', "\uFF09"] })] })] }), ch.openai_organization && (_jsxs("tr", { children: [_jsx("th", { children: "OpenAI Org" }), _jsx("td", { className: "mono", children: ch.openai_organization })] })), _jsxs("tr", { children: [_jsx("th", { children: "\u5206\u7EC4 / \u6743\u91CD / \u4F18\u5148\u7EA7" }), _jsxs("td", { children: [ch.group || '-', " \u00B7 ", ch.weight, " \u00B7 ", ch.priority] })] }), ch.other && (_jsxs("tr", { children: [_jsx("th", { children: "\u9644\u52A0\u914D\u7F6E other" }), _jsx("td", { className: "mono wrap small", children: ch.other })] })), ch.tag && (_jsxs("tr", { children: [_jsx("th", { children: "\u6807\u7B7E" }), _jsx("td", { children: ch.tag })] })), ch.remark && (_jsxs("tr", { children: [_jsx("th", { children: "\u5907\u6CE8" }), _jsx("td", { className: "wrap", children: ch.remark })] })), ch.model_mapping && (_jsxs("tr", { children: [_jsx("th", { children: "\u6A21\u578B\u91CD\u5B9A\u5411" }), _jsx("td", { className: "mono wrap small", children: ch.model_mapping })] })), ch.status_code_mapping && (_jsxs("tr", { children: [_jsx("th", { children: "\u72B6\u6001\u7801\u6620\u5C04" }), _jsx("td", { className: "mono wrap small", children: ch.status_code_mapping })] })), ch.settings && ch.settings !== '{}' && (_jsxs("tr", { children: [_jsx("th", { children: "settings" }), _jsx("td", { className: "mono wrap small", children: ch.settings })] })), _jsxs("tr", { children: [_jsx("th", { children: "\u6A21\u578B" }), _jsx("td", { className: "wrap", children: ch.models || '-' })] }), _jsxs("tr", { children: [_jsx("th", { children: "\u4E3B\u7AD9\u6E20\u9053" }), _jsxs("td", { children: [ch.remote_channel_id > 0 ? `#${ch.remote_channel_id}` : '未推送', ch.remote_synced_at ? _jsxs("span", { className: "muted small", children: [" \u00B7 \u540C\u6B65\u4E8E ", formatTime(ch.remote_synced_at)] }) : null, ch.remote_sync_error && _jsx("div", { style: { color: 'var(--danger)' }, className: "wrap small", children: ch.remote_sync_error })] })] })] }) }), _jsx("div", { className: "tabs", children: "\u63A8\u9001\u4EFB\u52A1" }), jobs.length === 0 ? (_jsx(Empty, { children: "\u6682\u65E0\u63A8\u9001\u4EFB\u52A1" })) : (_jsx("div", { className: "table-wrap", children: _jsxs("table", { children: [_jsx("thead", { children: _jsxs("tr", { children: [_jsx("th", { children: "ID" }), _jsx("th", { children: "\u52A8\u4F5C" }), _jsx("th", { children: "\u72B6\u6001" }), _jsx("th", { children: "\u5C1D\u8BD5" }), _jsx("th", { children: "\u4E0B\u6B21\u91CD\u8BD5" }), _jsx("th", { children: "\u9519\u8BEF / \u65F6\u95F4" }), _jsx("th", {})] }) }), _jsx("tbody", { children: jobs.map((j) => (_jsxs("tr", { children: [_jsx("td", { children: j.id }), _jsx("td", { children: ACTION_LABEL[j.action] || j.action }), _jsx("td", { children: _jsx(Badge, { tone: j.state === 'succeeded' ? 'success' : j.state === 'failed' ? 'danger' : j.state === 'pending' ? 'info' : 'muted', children: JOB_STATE_LABEL[j.state] || j.state }) }), _jsx("td", { children: j.attempts }), _jsx("td", { className: "small muted", children: j.state === 'pending' && j.next_retry_at ? formatTime(j.next_retry_at) : '-' }), _jsxs("td", { className: "small", style: { maxWidth: 260 }, children: [j.last_error && (_jsx("div", { className: "wrap", style: { color: 'var(--danger)' }, children: j.last_error })), _jsxs("span", { className: "muted", children: ["\u521B\u5EFA ", formatTime(j.created_at)] }), j.finished_at ? _jsxs("span", { className: "muted", children: [" \u00B7 \u7ED3\u675F ", formatTime(j.finished_at)] }) : null] }), _jsx("td", { children: j.state === 'failed' && (_jsx("button", { className: "btn small", onClick: () => void retry(j), children: "\u91CD\u8BD5" })) })] }, j.id))) })] }) })), _jsx("div", { className: "tabs mt16", children: "\u6D4B\u8BD5\u5386\u53F2" }), tests.length === 0 ? (_jsx(Empty, { children: "\u6682\u65E0\u6D4B\u8BD5\u8BB0\u5F55" })) : (_jsx("div", { className: "table-wrap", children: _jsxs("table", { children: [_jsx("thead", { children: _jsxs("tr", { children: [_jsx("th", { children: "\u65F6\u95F4" }), _jsx("th", { children: "\u7ED3\u679C" }), _jsx("th", { children: "\u6A21\u578B" }), _jsx("th", { children: "\u8DEF\u5F84" }), _jsx("th", { children: "HTTP" }), _jsx("th", { children: "\u8017\u65F6" }), _jsx("th", { children: "\u9519\u8BEF" })] }) }), _jsx("tbody", { children: tests.map((t) => (_jsxs("tr", { children: [_jsx("td", { className: "small muted", children: formatTime(t.created_at) }), _jsx("td", { children: t.ok ? _jsx(Badge, { tone: "success", children: "\u901A\u8FC7" }) : _jsx(Badge, { tone: "danger", children: "\u5931\u8D25" }) }), _jsx("td", { className: "mono small", children: t.model }), _jsx("td", { className: "mono small", children: t.request_path }), _jsx("td", { children: t.http_status }), _jsxs("td", { children: [t.response_time_ms, "ms"] }), _jsx("td", { className: "small wrap", style: { color: 'var(--danger)', maxWidth: 240 }, children: t.error })] }, t.id))) })] }) }))] })) : null] }));
}
