import { jsx as _jsx, jsxs as _jsxs, Fragment as _Fragment } from "react/jsx-runtime";
import { useState } from 'react';
import { api } from '../lib/api';
import { useAuth } from '../lib/auth';
import { ErrorBanner, Field, Notice } from '../components/ui';
import { ROLE_LABEL, formatTime } from '../lib/format';
export default function Profile() {
    const { user } = useAuth();
    const [oldPw, setOldPw] = useState('');
    const [newPw, setNewPw] = useState('');
    const [confirmPw, setConfirmPw] = useState('');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const [notice, setNotice] = useState('');
    const submit = async () => {
        setError('');
        setNotice('');
        if (!oldPw || !newPw) {
            setError('请填写原密码和新密码');
            return;
        }
        if (newPw.length < 8) {
            setError('新密码至少 8 位');
            return;
        }
        if (newPw !== confirmPw) {
            setError('两次输入的新密码不一致');
            return;
        }
        setBusy(true);
        try {
            await api.post('/auth/change-password', { old_password: oldPw, new_password: newPw });
            setOldPw('');
            setNewPw('');
            setConfirmPw('');
            setNotice('密码已修改');
        }
        catch (e) {
            setError(e.message);
        }
        finally {
            setBusy(false);
        }
    };
    return (_jsxs(_Fragment, { children: [_jsxs("div", { className: "card", children: [_jsx("h2", { children: "\u8D26\u53F7\u4FE1\u606F" }), _jsx("table", { children: _jsxs("tbody", { children: [_jsxs("tr", { children: [_jsx("th", { style: { width: 120 }, children: "\u7528\u6237\u540D" }), _jsx("td", { className: "mono", children: user?.username })] }), _jsxs("tr", { children: [_jsx("th", { children: "\u663E\u793A\u540D" }), _jsx("td", { children: user?.display_name || '-' })] }), _jsxs("tr", { children: [_jsx("th", { children: "\u89D2\u8272" }), _jsx("td", { children: user ? ROLE_LABEL[user.role] || user.role : '-' })] }), _jsxs("tr", { children: [_jsx("th", { children: "\u521B\u5EFA\u65F6\u95F4" }), _jsx("td", { children: user ? formatTime(user.created_at) : '-' })] })] }) })] }), _jsxs("div", { className: "card", style: { maxWidth: 520 }, children: [_jsx("h2", { children: "\u4FEE\u6539\u5BC6\u7801" }), _jsx(ErrorBanner, { error: error, onClose: () => setError('') }), notice && _jsx(Notice, { kind: "success", children: notice }), _jsx(Field, { label: "\u539F\u5BC6\u7801", children: _jsx("input", { type: "password", value: oldPw, onChange: (e) => setOldPw(e.target.value), autoComplete: "current-password" }) }), _jsx(Field, { label: "\u65B0\u5BC6\u7801", hint: "\u81F3\u5C11 8 \u4F4D", children: _jsx("input", { type: "password", value: newPw, onChange: (e) => setNewPw(e.target.value), autoComplete: "new-password" }) }), _jsx(Field, { label: "\u786E\u8BA4\u65B0\u5BC6\u7801", children: _jsx("input", { type: "password", value: confirmPw, onChange: (e) => setConfirmPw(e.target.value), autoComplete: "new-password" }) }), _jsx("button", { className: "btn primary", disabled: busy, onClick: () => void submit(), children: busy ? '提交中…' : '修改密码' })] })] }));
}
