import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { useEffect, useState } from 'react';
import { ApiError } from '../lib/api';
export function ErrorBanner({ error, onClose }) {
    if (!error)
        return null;
    return (_jsx("div", { className: "alert error", children: _jsxs("div", { className: "row between", children: [_jsx("span", { className: "wrap grow", children: error }), onClose && (_jsx("button", { className: "btn link small", onClick: onClose, children: "\u5173\u95ED" }))] }) }));
}
export function Notice({ kind = 'success', children }) {
    return _jsx("div", { className: `alert ${kind}`, children: children });
}
export function Badge({ tone = 'muted', children }) {
    return _jsx("span", { className: `badge ${tone}`, children: children });
}
export function Loading() {
    return (_jsxs("div", { className: "empty", children: [_jsx("span", { className: "spinner" }), " \u52A0\u8F7D\u4E2D\u2026"] }));
}
export function Empty({ children = '暂无数据' }) {
    return _jsx("div", { className: "empty", children: children });
}
export function Modal({ title, onClose, children, footer, narrow, }) {
    useEffect(() => {
        const onKey = (e) => {
            if (e.key === 'Escape')
                onClose();
        };
        window.addEventListener('keydown', onKey);
        return () => window.removeEventListener('keydown', onKey);
    }, [onClose]);
    return (_jsx("div", { className: "modal-mask", onMouseDown: (e) => e.target === e.currentTarget && onClose(), children: _jsxs("div", { className: `modal ${narrow ? 'narrow' : ''}`, children: [_jsxs("div", { className: "modal-head", children: [_jsx("h3", { children: title }), _jsx("button", { className: "btn link", onClick: onClose, "aria-label": "\u5173\u95ED", children: "\u2715" })] }), _jsx("div", { className: "modal-body", children: children }), footer && _jsx("div", { className: "modal-foot", children: footer })] }) }));
}
export function Pager({ page, pageSize, total, onChange, }) {
    const pages = Math.max(1, Math.ceil(total / pageSize));
    return (_jsxs("div", { className: "pager", children: [_jsxs("span", { className: "info", children: ["\u5171 ", total, " \u6761 \u00B7 \u7B2C ", page, " / ", pages, " \u9875"] }), _jsx("button", { className: "btn small", disabled: page <= 1, onClick: () => onChange(page - 1), children: "\u4E0A\u4E00\u9875" }), _jsx("button", { className: "btn small", disabled: page >= pages, onClick: () => onChange(page + 1), children: "\u4E0B\u4E00\u9875" })] }));
}
export function useAsyncAction() {
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const run = async (fn) => {
        setBusy(true);
        setError('');
        try {
            await fn();
        }
        catch (e) {
            setError(e instanceof ApiError ? e.message : e instanceof Error ? e.message : String(e));
        }
        finally {
            setBusy(false);
        }
    };
    return { busy, error, setError, run };
}
export function Field({ label, hint, children, full }) {
    return (_jsxs("div", { className: `field ${full ? 'full' : ''}`, children: [_jsx("label", { children: label }), children, hint && _jsx("span", { className: "hint", children: hint })] }));
}
