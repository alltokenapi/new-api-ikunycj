import { jsx as _jsx, jsxs as _jsxs, Fragment as _Fragment } from "react/jsx-runtime";
import { useState } from 'react';
import { ADVANCED_CUSTOM_AUTH_MODE_OPTIONS, ADVANCED_CUSTOM_INCOMING_PATH_OPTIONS, ADVANCED_CUSTOM_TEMPLATE_OPTIONS, buildAdvancedCustomAuth, cloneAdvancedCustomConfig, createAdvancedCustomRoute, getAdvancedCustomAuthMode, getAdvancedCustomConverterDefaults, getAdvancedCustomConverterOptions, getAdvancedCustomTemplateConfig, normalizeAdvancedCustomConfig, parseAdvancedCustomConfig, parseAdvancedCustomRouteModels, stringifyAdvancedCustomConfig, validateAdvancedCustomConfig, } from '../lib/channelForm';
/**
 * Advanced Custom（渠道类型 58）路由编辑器。
 * 编辑值是 JSON 字符串（与 settings.advanced_custom 对齐）。
 */
export function AdvancedCustomEditor({ value, onChange }) {
    const [rawMode, setRawMode] = useState(false);
    const config = parseAdvancedCustomConfig(value) || { advanced_routes: [] };
    const routes = config.advanced_routes || [];
    const validation = validateAdvancedCustomConfig(parseAdvancedCustomConfig(value) || null);
    const update = (next) => {
        onChange(stringifyAdvancedCustomConfig(next));
    };
    const updateRoute = (index, patch) => {
        const next = cloneAdvancedCustomConfig(config);
        const list = next.advanced_routes || [];
        list[index] = { ...list[index], ...patch };
        next.advanced_routes = list;
        update(next);
    };
    const removeRoute = (index) => {
        const next = cloneAdvancedCustomConfig(config);
        next.advanced_routes = (next.advanced_routes || []).filter((_, i) => i !== index);
        update(next);
    };
    const addRoute = () => {
        const next = cloneAdvancedCustomConfig(config);
        next.advanced_routes = [...(next.advanced_routes || []), createAdvancedCustomRoute()];
        update(next);
    };
    if (rawMode) {
        return (_jsxs("div", { children: [_jsxs("div", { className: "row", style: { marginBottom: 8 }, children: [_jsx("button", { type: "button", className: "btn small", onClick: () => setRawMode(false), children: "\u5207\u6362\u4E3A\u53EF\u89C6\u5316\u7F16\u8F91" }), _jsx("span", { className: "small muted", children: "\u76F4\u63A5\u7F16\u8F91 advanced_custom JSON" })] }), _jsx("textarea", { className: "mono", rows: 14, value: value, onChange: (e) => onChange(e.target.value), placeholder: '{"advanced_routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"/v1/chat/completions","converter":"none"}]}' }), validation && _jsx("div", { className: "err-text", children: routeErrorText(validation) })] }));
    }
    return (_jsxs("div", { className: "ac-editor", children: [_jsxs("div", { className: "row", style: { marginBottom: 8 }, children: [_jsxs("select", { value: "", onChange: (e) => {
                            if (!e.target.value)
                                return;
                            const tpl = getAdvancedCustomTemplateConfig(e.target.value);
                            update(tpl);
                        }, children: [_jsx("option", { value: "", children: "\u4ECE\u6A21\u677F\u5BFC\u5165\u2026" }), ADVANCED_CUSTOM_TEMPLATE_OPTIONS.map((t) => (_jsx("option", { value: t.value, children: t.label }, t.value)))] }), _jsx("button", { type: "button", className: "btn small", onClick: addRoute, children: "+ \u6DFB\u52A0\u8DEF\u7531" }), _jsx("button", { type: "button", className: "btn small", onClick: () => setRawMode(true), children: "JSON \u7F16\u8F91" })] }), routes.length === 0 && _jsx("div", { className: "alert warn", children: "\u81F3\u5C11\u9700\u8981\u4E00\u6761\u8DEF\u7531" }), routes.map((route, index) => {
                const converter = (route.converter || 'none');
                const authMode = getAdvancedCustomAuthMode(route);
                const converterOptions = getAdvancedCustomConverterOptions(route.incoming_path || '');
                const placeholder = getAdvancedCustomConverterDefaults(converter, route.incoming_path || '').upstream_path;
                return (_jsxs("div", { className: "ac-route", children: [_jsxs("div", { className: "row between", style: { marginBottom: 6 }, children: [_jsxs("strong", { className: "small", children: ["\u8DEF\u7531 #", index + 1] }), _jsx("button", { type: "button", className: "btn small danger", onClick: () => removeRoute(index), children: "\u5220\u9664\u8DEF\u7531" })] }), _jsxs("div", { className: "form-grid", children: [_jsxs("div", { className: "field", children: [_jsx("label", { children: "Incoming Path *" }), _jsx("input", { type: "text", list: `ac-incoming-${index}`, value: route.incoming_path, placeholder: "/v1/chat/completions", onChange: (e) => updateRoute(index, { incoming_path: e.target.value }) }), _jsx("datalist", { id: `ac-incoming-${index}`, children: ADVANCED_CUSTOM_INCOMING_PATH_OPTIONS.map((o) => (_jsx("option", { value: o.value, children: o.label }, o.value))) })] }), _jsxs("div", { className: "field", children: [_jsx("label", { children: "Converter" }), _jsx("select", { value: converter, onChange: (e) => {
                                                const nextConverter = e.target.value;
                                                const defaults = getAdvancedCustomConverterDefaults(nextConverter, route.incoming_path || '');
                                                updateRoute(index, {
                                                    converter: nextConverter,
                                                    upstream_path: defaults.upstream_path,
                                                    auth: defaults.auth,
                                                });
                                            }, children: converterOptions.map((o) => (_jsx("option", { value: o.value, children: o.label }, o.value))) })] }), _jsxs("div", { className: "field full", children: [_jsx("label", { children: "Upstream Path *" }), _jsx("input", { type: "text", className: "mono", value: route.upstream_path, placeholder: placeholder, onChange: (e) => updateRoute(index, { upstream_path: e.target.value }) }), _jsx("span", { className: "hint", children: "\u4EE5 / \u5F00\u5934\u7684\u76F8\u5BF9\u8DEF\u5F84\uFF08\u62FC\u63A5 Base URL\uFF09\uFF0C\u6216\u5B8C\u6574 http(s) URL" })] }), _jsxs("div", { className: "field full", children: [_jsx("label", { children: "\u9650\u5B9A\u6A21\u578B\uFF08\u53EF\u9009\uFF0C\u9017\u53F7\u5206\u9694\uFF09" }), _jsx("input", { type: "text", value: (route.models || []).join(','), placeholder: "\u7559\u7A7A\u8868\u793A\u515C\u5E95\u8DEF\u7531\uFF1B\u652F\u6301 re: \u524D\u7F00\u6B63\u5219\uFF0C\u4F8B\u5982 re:^gpt-.*$", onChange: (e) => {
                                                const models = parseAdvancedCustomRouteModels(e.target.value);
                                                updateRoute(index, { models: models.length > 0 ? models : undefined });
                                            } })] }), _jsxs("div", { className: "field", children: [_jsx("label", { children: "Auth \u65B9\u5F0F" }), _jsx("select", { value: authMode, onChange: (e) => updateRoute(index, {
                                                auth: buildAdvancedCustomAuth(e.target.value, route.auth),
                                            }), children: ADVANCED_CUSTOM_AUTH_MODE_OPTIONS.map((o) => (_jsx("option", { value: o.value, children: o.label }, o.value))) })] }), authMode === 'header' || authMode === 'query' ? (_jsxs(_Fragment, { children: [_jsxs("div", { className: "field", children: [_jsxs("label", { children: [authMode === 'header' ? 'Header Name' : 'Query 参数名', " *"] }), _jsx("input", { type: "text", value: route.auth?.name || '', onChange: (e) => updateRoute(index, {
                                                        auth: { type: authMode, name: e.target.value, value: route.auth?.value || '' },
                                                    }) })] }), _jsxs("div", { className: "field full", children: [_jsx("label", { children: "Auth \u503C *" }), _jsx("input", { type: "text", className: "mono", value: route.auth?.value || '', placeholder: "Bearer {api_key}", onChange: (e) => updateRoute(index, {
                                                        auth: { type: authMode, name: route.auth?.name || '', value: e.target.value },
                                                    }) }), _jsxs("span", { className: "hint", children: ["\u652F\u6301 ", '{api_key}', " \u5360\u4F4D\u7B26"] })] })] })) : null] })] }, index));
            }), validation && _jsx("div", { className: "err-text", children: routeErrorText(validation) })] }));
}
function routeErrorText(v) {
    return typeof v.routeIndex === 'number' ? `路由 #${v.routeIndex + 1}：${v.message}` : v.message;
}
export function advancedCustomSummary(value) {
    const config = parseAdvancedCustomConfig(value);
    if (!config)
        return { routeCount: 0, valid: false, labels: [] };
    const normalized = normalizeAdvancedCustomConfig(config);
    const routes = normalized.advanced_routes || [];
    const labels = [];
    for (const r of routes) {
        const label = r.incoming_path || '';
        if (label && !labels.includes(label))
            labels.push(label);
    }
    return { routeCount: routes.length, valid: validateAdvancedCustomConfig(normalized) === null, labels };
}
