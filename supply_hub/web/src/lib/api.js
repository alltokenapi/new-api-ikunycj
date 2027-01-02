const TOKEN_KEY = 'supply_hub_token';
export function getToken() {
    try {
        return localStorage.getItem(TOKEN_KEY) || '';
    }
    catch {
        return '';
    }
}
export function setToken(token) {
    try {
        if (token)
            localStorage.setItem(TOKEN_KEY, token);
        else
            localStorage.removeItem(TOKEN_KEY);
    }
    catch {
        /* ignore */
    }
}
export class ApiError extends Error {
    constructor(status, message) {
        super(message);
        Object.defineProperty(this, "status", {
            enumerable: true,
            configurable: true,
            writable: true,
            value: void 0
        });
        this.status = status;
    }
}
function buildQuery(q) {
    if (!q)
        return '';
    const p = new URLSearchParams();
    for (const [k, v] of Object.entries(q)) {
        if (v === undefined || v === null || v === '')
            continue;
        p.set(k, String(v));
    }
    const s = p.toString();
    return s ? `?${s}` : '';
}
let onUnauthorized = null;
export function setUnauthorizedHandler(fn) {
    onUnauthorized = fn;
}
export async function request(method, path, body, query) {
    const headers = {};
    const token = getToken();
    if (token)
        headers['Authorization'] = `Bearer ${token}`;
    if (body !== undefined)
        headers['Content-Type'] = 'application/json';
    let resp;
    try {
        resp = await fetch(`/api${path}${buildQuery(query)}`, {
            method,
            headers,
            credentials: 'include',
            body: body !== undefined ? JSON.stringify(body) : undefined,
        });
    }
    catch (e) {
        throw new ApiError(0, `网络错误: ${e.message}`);
    }
    let payload = null;
    try {
        payload = await resp.json();
    }
    catch {
        payload = null;
    }
    if (resp.status === 401) {
        setToken('');
        onUnauthorized?.();
    }
    if (!resp.ok || !payload || payload.success === false) {
        const msg = payload?.message || `HTTP ${resp.status}`;
        throw new ApiError(resp.status, msg);
    }
    return payload.data;
}
export const api = {
    get: (path, query) => request('GET', path, undefined, query),
    post: (path, body) => request('POST', path, body ?? {}),
    put: (path, body) => request('PUT', path, body ?? {}),
    del: (path) => request('DELETE', path),
};
