import { jsx as _jsx, jsxs as _jsxs, Fragment as _Fragment } from "react/jsx-runtime";
import { useState } from 'react';
import { api } from '../lib/api';
import { Badge, ErrorBanner, Modal, Notice } from './ui';
function splitModels(csv) {
    const seen = new Set();
    const out = [];
    for (const raw of (csv || '').split(',')) {
        const m = raw.trim();
        if (!m || seen.has(m))
            continue;
        seen.add(m);
        out.push(m);
    }
    return out;
}
// ChannelTestModal：按模型逐个测试。任一行测试通过后，渠道即可提交主站。
export function ChannelTestModal({ channel, onClose, onChanged, }) {
    const [ch, setCh] = useState(channel);
    const [rows, setRows] = useState({});
    const [error, setError] = useState('');
    const models = splitModels(ch.models);
    const testModel = (ch.test_model || '').trim();
    // 支持的模型 + 测试模型（test_model 可能不在 models 里），去重后每行一个。
    if (testModel && !models.includes(testModel))
        models.push(testModel);
    // 渠道未填写模型时仍允许按默认规则测一次（test_model / gpt-4o-mini 兜底）。
    const list = models.length > 0 ? models : [''];
    const runRow = async (model) => {
        const key = model || '__default__';
        setError('');
        setRows((r) => ({ ...r, [key]: { running: true, result: r[key]?.result, error: undefined } }));
        try {
            const res = await api.post(`/channels/${ch.id}/test`, model ? { model } : {});
            setRows((r) => ({ ...r, [key]: { running: false, result: res } }));
            if (res.channel)
                setCh(res.channel);
            await onChanged();
        }
        catch (e) {
            setRows((r) => ({ ...r, [key]: { running: false, result: r[key]?.result, error: e.message } }));
        }
    };
    const runAll = async () => {
        for (const model of list) {
            // 顺序执行，避免对上游造成瞬时并发压力
            // eslint-disable-next-line no-await-in-loop
            await runRow(model);
        }
    };
    const anyRunning = Object.values(rows).some((r) => r.running);
    const passed = ch.last_test_ok;
    return (_jsxs(Modal, { title: `测试连通性：${ch.name}`, onClose: onClose, footer: _jsxs(_Fragment, { children: [_jsx("button", { className: "btn", onClick: onClose, children: "\u5173\u95ED" }), _jsx("button", { className: "btn", disabled: anyRunning, onClick: () => void runAll(), children: anyRunning ? '测试中…' : '全部测试' })] }), children: [_jsx(ErrorBanner, { error: error, onClose: () => setError('') }), passed ? (_jsx(Notice, { kind: "success", children: "\u5DF2\u6709\u6A21\u578B\u6D4B\u8BD5\u901A\u8FC7\uFF0C\u53EF\u4EE5\u5173\u95ED\u6B64\u7A97\u53E3\u5E76\u63D0\u4EA4\u4E3B\u7AD9\u3002" })) : (_jsx(Notice, { kind: "info", children: "\u9010\u884C\u70B9\u51FB\u300C\u6D4B\u8BD5\u300D\uFF1B\u53EA\u8981\u4EFB\u610F\u4E00\u4E2A\u6A21\u578B\u6D4B\u8BD5\u901A\u8FC7\uFF0C\u5373\u53EF\u63D0\u4EA4\u4E3B\u7AD9\u3002" })), _jsx("div", { className: "table-wrap", children: _jsxs("table", { children: [_jsx("thead", { children: _jsxs("tr", { children: [_jsx("th", { children: "\u6A21\u578B" }), _jsx("th", { children: "\u7ED3\u679C" }), _jsx("th", { children: "\u8DEF\u5F84 / HTTP" }), _jsx("th", { children: "\u8017\u65F6" }), _jsx("th", {})] }) }), _jsx("tbody", { children: list.map((model) => {
                                const key = model || '__default__';
                                const st = rows[key];
                                const res = st?.result;
                                const ok = !!res?.ok;
                                return (_jsxs("tr", { children: [_jsxs("td", { className: "mono small", children: [model || '（默认：test_model / 模型列表第一个）', model && model === testModel && _jsx("span", { className: "small muted", children: "\uFF08\u6D4B\u8BD5\u6A21\u578B\uFF09" })] }), _jsx("td", { style: { maxWidth: 280 }, children: st?.running ? (_jsx("span", { className: "small muted", children: "\u6D4B\u8BD5\u4E2D\u2026" })) : st?.error ? (_jsx("span", { className: "small wrap", style: { color: 'var(--danger)' }, children: st.error })) : res ? (_jsxs(_Fragment, { children: [ok ? _jsx(Badge, { tone: "success", children: "\u901A\u8FC7" }) : _jsx(Badge, { tone: "danger", children: "\u5931\u8D25" }), !ok && res.error && (_jsx("div", { className: "small wrap", style: { color: 'var(--danger)' }, children: res.error }))] })) : (_jsx("span", { className: "small muted", children: "\u672A\u6D4B\u8BD5" })) }), _jsx("td", { className: "mono small", children: res ? (_jsxs(_Fragment, { children: [res.request_path, _jsxs("div", { className: "muted", children: ["HTTP ", res.http_status] })] })) : ('-') }), _jsx("td", { className: "small", children: res ? `${res.response_time_ms}ms` : '-' }), _jsx("td", { children: _jsx("button", { className: "btn small", disabled: !!st?.running || anyRunning || ch.status === 'disabled', onClick: () => void runRow(model), children: st?.running ? '…' : '测试' }) })] }, key));
                            }) })] }) })] }));
}
