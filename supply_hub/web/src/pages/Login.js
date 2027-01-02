import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { useState } from 'react';
import { Navigate, useLocation, useNavigate } from 'react-router-dom';
import { useAuth } from '../lib/auth';
import { ErrorBanner } from '../components/ui';
export default function Login() {
    const { user, loading, login } = useAuth();
    const nav = useNavigate();
    const loc = useLocation();
    const [username, setUsername] = useState('');
    const [password, setPassword] = useState('');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    if (!loading && user) {
        return _jsx(Navigate, { to: loc.state?.from || '/', replace: true });
    }
    const submit = async (e) => {
        e.preventDefault();
        if (!username.trim() || !password) {
            setError('请输入用户名和密码');
            return;
        }
        setBusy(true);
        setError('');
        try {
            await login(username.trim(), password);
            nav(loc.state?.from || '/', { replace: true });
        }
        catch (err) {
            setError(err instanceof Error ? err.message : String(err));
        }
        finally {
            setBusy(false);
        }
    };
    return (_jsx("div", { className: "login-page", children: _jsxs("form", { className: "login-box", onSubmit: submit, children: [_jsx("h1", { children: "API Supply Hub" }), _jsx("div", { className: "sub", children: "\u4F9B\u5E94\u5546\u4E0E\u6E20\u9053\u7BA1\u7406\u5E73\u53F0" }), _jsx(ErrorBanner, { error: error }), _jsxs("div", { className: "field", children: [_jsx("label", { children: "\u7528\u6237\u540D" }), _jsx("input", { type: "text", value: username, onChange: (e) => setUsername(e.target.value), autoFocus: true, autoComplete: "username" })] }), _jsxs("div", { className: "field", children: [_jsx("label", { children: "\u5BC6\u7801" }), _jsx("input", { type: "password", value: password, onChange: (e) => setPassword(e.target.value), autoComplete: "current-password" })] }), _jsx("button", { className: "btn primary", style: { width: '100%', padding: '9px 12px' }, disabled: busy, children: busy ? '登录中…' : '登录' })] }) }));
}
