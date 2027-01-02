import { jsx as _jsx } from "react/jsx-runtime";
import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { api, request, setToken, getToken, setUnauthorizedHandler } from './api';
const AuthContext = createContext(null);
export function AuthProvider({ children }) {
    const [user, setUser] = useState(null);
    const [loading, setLoading] = useState(true);
    const refresh = useCallback(async () => {
        try {
            const me = await api.get('/auth/me');
            setUser(me);
        }
        catch {
            setUser(null);
        }
        finally {
            setLoading(false);
        }
    }, []);
    useEffect(() => {
        setUnauthorizedHandler(() => setUser(null));
        // 已有 Cookie 会话时也能恢复登录态
        void refresh();
    }, [refresh]);
    const login = useCallback(async (username, password) => {
        const res = await request('POST', '/auth/login', { username, password });
        if (res.token)
            setToken(res.token);
        setUser(res.user);
    }, []);
    const logout = useCallback(async () => {
        try {
            await api.post('/auth/logout');
        }
        catch {
            /* ignore */
        }
        setToken('');
        setUser(null);
    }, []);
    const value = useMemo(() => ({ user, loading, login, logout, refresh }), [user, loading, login, logout, refresh]);
    return _jsx(AuthContext.Provider, { value: value, children: children });
}
export function useAuth() {
    const ctx = useContext(AuthContext);
    if (!ctx)
        throw new Error('useAuth must be used inside AuthProvider');
    return ctx;
}
export function hasSessionToken() {
    return !!getToken();
}
