import { jsx as _jsx, jsxs as _jsxs, Fragment as _Fragment } from "react/jsx-runtime";
import { useEffect, useMemo, useRef, useState } from 'react';
import { api } from '../lib/api';
import { ErrorBanner, Field, Notice } from './ui';
import { AdvancedCustomEditor } from './AdvancedCustomEditor';
import { BoxesIcon, ChannelIcon, ChevronDownIcon, KeyRoundIcon, ServerIcon, SettingsIcon, } from './icons';
import { ADD_MODE_OPTIONS, CHANNEL_STATUS, CHANNEL_TYPE_OPTIONS, CHANNEL_TYPE_WARNINGS, ENDPOINT_TYPES, FIELD_PLACEHOLDERS, MODEL_FETCHABLE_TYPES, MULTI_KEY_MODES, TYPE_TO_KEY_PROMPT, UNTESTABLE_TYPES, getChannelTypeConfig, } from '../lib/channelTypes';
import { CHANNEL_FORM_DEFAULT_VALUES, buildSettingsJSON, createAdvancedCustomConfig, stringifyAdvancedCustomConfig, isMultiKeyModeSupported, parseGroups, transformChannelToFormDefaults, transformFormDataToCreatePayload, transformFormDataToUpdatePayload, validateChannelForm, } from '../lib/channelForm';
function toggleInList(list, value) {
    return list.includes(value) ? list.filter((x) => x !== value) : [...list, value];
}
function csvInputToArray(v) {
    return [...new Set(v.split(',').map((x) => x.trim()).filter(Boolean))];
}
function KeyValueChips({ options, selected, onChange, placeholder, filterable = false, }) {
    // 输入框直接展示「已选」列表（逗号分隔）：点选下方候选会同步写入输入框，
    // 也可以直接在输入框里手动键入任意值。
    const [text, setText] = useState(selected.join(','));
    const [filter, setFilter] = useState('');
    const selectedKey = selected.join('\u0000');
    useEffect(() => {
        // 外部 selected 变化（点选候选等）时同步输入框；用户正在输入时保持原样。
        if (csvInputToArray(text).join('\u0000') !== selectedKey) {
            setText(selected.join(','));
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [selectedKey]);
    const commit = (v) => {
        setText(v);
        onChange(csvInputToArray(v));
    };
    const all = [...new Set([...options, ...selected])];
    const shown = filterable && filter.trim()
        ? all.filter((opt) => opt.toLowerCase().includes(filter.trim().toLowerCase()))
        : all;
    return (_jsxs("div", { children: [filterable && all.length > 8 && (_jsx("input", { type: "text", className: "grow", style: { marginBottom: 6 }, value: filter, placeholder: "\u7B5B\u9009\u5019\u9009\u6A21\u578B\u2026", onChange: (e) => setFilter(e.target.value) })), shown.length > 0 && (_jsx("div", { className: "chips", children: shown.map((opt) => (_jsx("button", { type: "button", className: `chip ${selected.includes(opt) ? 'active' : ''}`, onClick: () => onChange(toggleInList(selected, opt)), children: opt }, opt))) })), _jsx("input", { type: "text", className: "grow", style: { marginTop: 6, width: '100%' }, value: text, placeholder: placeholder, onChange: (e) => commit(e.target.value), onBlur: () => setText(csvInputToArray(text).join(',')), onKeyDown: (e) => {
                    if (e.key === 'Enter') {
                        e.preventDefault();
                        setText(csvInputToArray(text).join(','));
                    }
                } })] }));
}
// 表单分区：主站 ChannelMutateDrawer 的 SideDrawerSection 风格（图标 + 标题 + 说明，始终展开）。
function Section({ id, title, description, icon, children, }) {
    return (_jsxs("section", { id: id, className: "cf-section", children: [_jsxs("div", { className: "cf-section-head", children: [_jsx("span", { className: "cf-section-icon", children: icon }), _jsxs("div", { className: "cf-section-copy", children: [_jsx("h3", { className: "cf-section-title", children: title }), description && _jsx("p", { className: "cf-section-desc", children: description })] })] }), _jsx("div", { className: "cf-section-body", children: children })] }));
}
// 高级设置内部的子分区（对应主站左导航 Advanced 的嵌套子项）。
function SubSection({ id, title, children }) {
    return (_jsxs("section", { id: id, className: "cf-subsection", children: [_jsx("h4", { className: "cf-subtitle", children: title }), children] }));
}
// 开关：主站表单里的 Switch（纯 CSS，不依赖组件库）。
function Switch({ checked, onChange, disabled, label, }) {
    return (_jsxs("label", { className: "cf-switch", children: [_jsx("input", { type: "checkbox", role: "switch", "aria-label": label, checked: checked, disabled: disabled, onChange: (e) => onChange(e.target.checked) }), _jsx("span", { className: "cf-switch-track" }), _jsx("span", { className: "cf-switch-thumb" })] }));
}
function SwitchRow({ label, description, checked, onChange, disabled, }) {
    return (_jsxs("div", { className: "cf-switch-row", children: [_jsxs("div", { className: "cf-switch-copy", children: [_jsx("div", { className: "cf-switch-label", children: label }), description && _jsx("div", { className: "cf-switch-desc", children: description })] }), _jsx(Switch, { checked: checked, onChange: onChange, disabled: disabled, label: label })] }));
}
// 渠道类型选择：主站 Combobox 的简化版（可搜索，不引入依赖）。
function ChannelTypeCombobox({ value, onChange }) {
    const [open, setOpen] = useState(false);
    const [query, setQuery] = useState('');
    const rootRef = useRef(null);
    useEffect(() => {
        if (!open)
            return;
        const onDocDown = (e) => {
            if (rootRef.current && !rootRef.current.contains(e.target))
                setOpen(false);
        };
        document.addEventListener('mousedown', onDocDown);
        return () => document.removeEventListener('mousedown', onDocDown);
    }, [open]);
    const selected = CHANNEL_TYPE_OPTIONS.find((o) => o.value === value);
    const q = query.trim().toLowerCase();
    const filtered = q
        ? CHANNEL_TYPE_OPTIONS.filter((o) => `${o.label} ${o.value}`.toLowerCase().includes(q))
        : CHANNEL_TYPE_OPTIONS;
    return (_jsxs("div", { className: "cf-combo", ref: rootRef, onKeyDown: (e) => {
            if (e.key === 'Escape' && open) {
                e.stopPropagation();
                setOpen(false);
            }
        }, children: [_jsxs("button", { type: "button", className: "cf-combo-trigger", "aria-haspopup": "listbox", "aria-expanded": open, onClick: () => {
                    setOpen((v) => !v);
                    setQuery('');
                }, children: [_jsxs("span", { className: "cf-combo-value", children: [selected ? selected.label : '渠道类型', " ", _jsxs("span", { className: "muted", children: ["(", value, ")"] })] }), _jsx(ChevronDownIcon, { size: 16, className: "muted" })] }), open && (_jsxs("div", { className: "cf-combo-pop", children: [_jsx("input", { type: "text", autoFocus: true, className: "cf-combo-search", placeholder: "\u641C\u7D22\u6E20\u9053\u7C7B\u578B\u2026", value: query, onChange: (e) => setQuery(e.target.value) }), _jsxs("ul", { role: "listbox", "aria-label": "\u6E20\u9053\u7C7B\u578B", children: [filtered.map((o) => (_jsx("li", { children: _jsxs("button", { type: "button", role: "option", "aria-selected": o.value === value, className: `cf-combo-option ${o.value === value ? 'active' : ''}`, onClick: () => {
                                        onChange(o.value);
                                        setOpen(false);
                                    }, children: [_jsxs("span", { children: [o.label, " ", _jsxs("span", { className: "muted", children: ["(", o.value, ")"] })] }), UNTESTABLE_TYPES.has(o.value) && (_jsx("span", { className: "cf-combo-hint", children: "\u4E0D\u652F\u6301\u81EA\u52A8\u6D4B\u8BD5" }))] }) }, o.value))), filtered.length === 0 && _jsx("li", { className: "cf-combo-empty", children: "\u6CA1\u6709\u5339\u914D\u7684\u6E20\u9053\u7C7B\u578B" })] })] }))] }));
}
export function ChannelFormModal({ channel, onClose, onSaved, }) {
    const isEdit = !!channel;
    const [form, setForm] = useState(() => channel ? transformChannelToFormDefaults(channel) : { ...CHANNEL_FORM_DEFAULT_VALUES });
    const [endpointType, setEndpointType] = useState(channel?.endpoint_type || '');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const [errorField, setErrorField] = useState('');
    const [vertexFiles, setVertexFiles] = useState([]);
    // 主站 GET /api/models 按渠道类型分组的候选模型（经 hub 后端代理，失败时静默降级为纯手动输入）
    const [typeModels, setTypeModels] = useState({});
    useEffect(() => {
        let alive = true;
        api
            .get('/channel-models')
            .then((data) => {
            if (alive && data && typeof data === 'object')
                setTypeModels(data);
        })
            .catch(() => {
            /* 候选模型加载失败不影响手动输入 */
        });
        return () => {
            alive = false;
        };
    }, []);
    const set = (key, value) => {
        setForm((f) => ({ ...f, [key]: value }));
    };
    const type = form.type;
    const typeConfig = getChannelTypeConfig(type);
    const supportsMulti = isMultiKeyModeSupported(type, form.vertex_key_type);
    const isMultiKeyChannel = !!channel?.is_multi_key;
    const typeWarning = CHANNEL_TYPE_WARNINGS[type];
    const vertexJson = type === 41 && form.vertex_key_type === 'json';
    const isBatchLike = !isEdit && (form.multi_key_mode === 'batch' || form.multi_key_mode === 'multi_to_single');
    const baseUrlTrailingV1 = /\/v1\/?$/.test(form.base_url.trim());
    const supportsModelFetch = MODEL_FETCHABLE_TYPES.has(type);
    const keyPlaceholder = useMemo(() => {
        if (isEdit)
            return '留空表示不修改 key';
        if (type === 33) {
            return form.aws_key_type === 'api_key'
                ? form.multi_key_mode === 'batch'
                    ? '每行一个：APIKey|Region'
                    : 'APIKey|Region'
                : form.multi_key_mode === 'batch'
                    ? '每行一个：AccessKey|SecretAccessKey|Region'
                    : 'AccessKey|SecretAccessKey|Region';
        }
        const prompt = TYPE_TO_KEY_PROMPT[type];
        if (prompt)
            return prompt;
        if (vertexJson) {
            return form.multi_key_mode === 'batch' || form.multi_key_mode === 'multi_to_single'
                ? 'Service Account JSON 数组：[{...},{...}]'
                : 'Service Account JSON：{"type":"service_account", ...}';
        }
        return form.multi_key_mode === 'batch' ? '每行一个 API Key' : FIELD_PLACEHOLDERS.KEY;
    }, [isEdit, type, form.aws_key_type, form.multi_key_mode, vertexJson]);
    const removeDuplicateKeys = () => {
        const lines = form.key
            .split('\n')
            .map((l) => l.trim())
            .filter(Boolean);
        set('key', [...new Set(lines)].join('\n'));
    };
    const onVertexFiles = async (files) => {
        if (!files || files.length === 0)
            return;
        const parsed = [];
        try {
            for (const file of Array.from(files)) {
                const text = await file.text();
                parsed.push(JSON.parse(text));
            }
        }
        catch (e) {
            setError(`读取 JSON 文件失败：${e.message}`);
            return;
        }
        setVertexFiles(Array.from(files).map((f) => f.name));
        if (parsed.length === 1 && form.multi_key_mode === 'single') {
            set('key', JSON.stringify(parsed[0]));
        }
        else {
            set('key', JSON.stringify(parsed));
            // 多文件默认切到多 key 模式（若支持）
            if (supportsMulti && form.multi_key_mode === 'single')
                set('multi_key_mode', 'multi_to_single');
        }
    };
    const changeType = (nextType) => {
        setForm((f) => {
            const next = { ...f, type: nextType };
            // 讯飞 (18) 切换时 other 为空自动填 v2.1
            if (nextType === 18 && !f.other.trim())
                next.other = 'v2.1';
            // Advanced Custom (58) 切换时初始化一条默认路由
            if (nextType === 58 && !f.advanced_custom.trim()) {
                next.advanced_custom = stringifyAdvancedCustomConfig(createAdvancedCustomConfig());
            }
            // 不支持多 key 的类型强制回 single
            if (!isMultiKeyModeSupported(nextType, next.vertex_key_type))
                next.multi_key_mode = 'single';
            return next;
        });
        setVertexFiles([]);
        setError('');
        setErrorField('');
    };
    const changeVertexKeyType = (v) => {
        setForm((f) => ({
            ...f,
            vertex_key_type: v,
            multi_key_mode: v === 'api_key' ? 'single' : f.multi_key_mode,
        }));
    };
    const submit = async () => {
        setError('');
        setErrorField('');
        const v = validateChannelForm(form, isEdit);
        if (v) {
            setError(v.message);
            setErrorField(v.field);
            return;
        }
        if (type === 58 && form.base_url.trim() === '' && form.advanced_custom.trim() === '') {
            setError('请先配置 Advanced Custom 路由');
            setErrorField('advanced_custom');
            return;
        }
        setBusy(true);
        try {
            if (isEdit) {
                const payload = {
                    ...transformFormDataToUpdatePayload(form),
                    endpoint_type: endpointType,
                };
                if (isMultiKeyChannel) {
                    payload.key_mode = form.key_mode;
                }
                const saved = await api.put(`/channels/${channel.id}`, payload);
                await onSaved(saved, 1);
            }
            else {
                const payload = transformFormDataToCreatePayload(form);
                const res = await api.post('/channels', {
                    ...payload,
                    endpoint_type: endpointType,
                });
                await onSaved(res.channel, res.count);
            }
        }
        catch (e) {
            setError(e.message);
            setBusy(false);
        }
    };
    const errClass = (field) => (errorField === field ? 'field-error' : '');
    // ── 抽屉外壳 / 左导航 / 滚动定位（对齐主站 ChannelMutateDrawer） ──
    const bodyRef = useRef(null);
    const [activeSection, setActiveSection] = useState('cf-section-basic');
    const showPassthrough = [1, 14, 57].includes(type);
    const navItems = [
        { id: 'cf-section-basic', title: '基本信息', description: '渠道类型、名称与状态', icon: _jsx(ServerIcon, { size: 16 }) },
        { id: 'cf-section-credentials', title: '凭证', description: '接入地址与 API Key', icon: _jsx(KeyRoundIcon, { size: 16 }) },
        { id: 'cf-section-models', title: '模型与分组', description: '可用模型与分组', icon: _jsx(BoxesIcon, { size: 16 }) },
        {
            id: 'cf-section-advanced',
            title: '高级设置',
            description: '覆盖、透传与探测',
            icon: _jsx(SettingsIcon, { size: 16 }),
            children: [
                { id: 'cf-section-advanced-general', title: '优先级与覆盖' },
                { id: 'cf-section-extra', title: '渠道额外设置' },
                ...(showPassthrough ? [{ id: 'cf-section-passthrough', title: '字段透传控制' }] : []),
                ...(supportsModelFetch ? [{ id: 'cf-section-upstream', title: '上游模型探测' }] : []),
            ],
        },
    ];
    const allSectionIds = navItems.flatMap((item) => [item.id, ...(item.children?.map((c) => c.id) ?? [])]);
    const scrollToSection = (id) => {
        const root = bodyRef.current;
        const el = root?.querySelector(`#${id}`);
        if (!el)
            return;
        setActiveSection(id);
        el.scrollIntoView({ behavior: 'smooth', block: 'start' });
    };
    const handleBodyScroll = () => {
        const root = bodyRef.current;
        if (!root)
            return;
        const rootTop = root.getBoundingClientRect().top;
        let current = allSectionIds[0];
        for (const id of allSectionIds) {
            const el = root.querySelector(`#${id}`);
            if (el && el.getBoundingClientRect().top - rootTop <= 140)
                current = id;
        }
        if (root.scrollTop + root.clientHeight >= root.scrollHeight - 4) {
            current = allSectionIds[allSectionIds.length - 1];
        }
        setActiveSection(current);
    };
    useEffect(() => {
        setActiveSection('cf-section-basic');
        bodyRef.current?.scrollTo({ top: 0 });
    }, [type]);
    // 校验失败时错误提示在抽屉顶部，把滚动位置带回去，避免用户看不到原因。
    useEffect(() => {
        if (error)
            bodyRef.current?.scrollTo({ top: 0, behavior: 'smooth' });
    }, [error]);
    useEffect(() => {
        const onKey = (e) => {
            if (e.key === 'Escape')
                onClose();
        };
        window.addEventListener('keydown', onKey);
        const prevOverflow = document.body.style.overflow;
        document.body.style.overflow = 'hidden';
        return () => {
            window.removeEventListener('keydown', onKey);
            document.body.style.overflow = prevOverflow;
        };
    }, [onClose]);
    return (_jsx("div", { className: "cf-overlay", onMouseDown: (e) => {
            if (e.target === e.currentTarget)
                onClose();
        }, children: _jsxs("aside", { className: "cf-drawer", role: "dialog", "aria-modal": "true", "aria-label": isEdit ? '编辑渠道' : '新建渠道', children: [_jsxs("header", { className: "cf-header", children: [_jsxs("div", { className: "cf-header-main", children: [_jsx("span", { className: "cf-title-icon", children: _jsx(ChannelIcon, { size: 20 }) }), _jsxs("div", { className: "cf-title-copy", children: [_jsxs("h2", { className: "cf-title", children: [isEdit ? '编辑渠道' : '新建渠道', _jsx("span", { className: "cf-title-sub", children: typeConfig.name })] }), _jsx("p", { className: "cf-header-desc", children: isEdit
                                                ? `更新渠道「${channel.name}」的配置，完成后点击保存。`
                                                : '填写渠道所需信息，保存后即可测试连通性并提交主站。' })] })] }), _jsx("button", { type: "button", className: "cf-close", onClick: onClose, "aria-label": "\u5173\u95ED", children: "\u2715" })] }), _jsxs("div", { className: "cf-body", ref: bodyRef, onScroll: handleBodyScroll, children: [_jsx(ErrorBanner, { error: error }), isEdit && (_jsxs(Notice, { kind: "info", children: ["\u5F53\u524D key\uFF1A", _jsxs("span", { className: "mono", children: ["\u2022\u2022\u2022\u2022", channel.key_hint] }), channel.is_multi_key ? `（多 key，共 ${channel.multi_key_size} 个）` : '', channel.remote_channel_id > 0 ? '，已推送主站' : '', "\u3002\u7F16\u8F91\u65F6 key \u7559\u7A7A\u8868\u793A\u4E0D\u53D8\uFF1B\u4FEE\u6539 key \u6216\u5F71\u54CD\u8FDE\u901A\u7684\u5B57\u6BB5\u540E\u9700\u91CD\u65B0\u6D4B\u8BD5\u624D\u80FD\u518D\u6B21\u540C\u6B65\u3002"] })), _jsxs("div", { className: "cf-cols", children: [_jsxs("nav", { className: "cf-nav", "aria-label": "\u6E20\u9053\u8868\u5355\u5BFC\u822A", children: [_jsxs("div", { className: "cf-nav-card", children: [_jsx("span", { className: "cf-nav-card-icon", children: _jsx(ChannelIcon, { size: 18 }) }), _jsxs("div", { className: "min-w-0", children: [_jsx("div", { className: "cf-nav-card-title", children: typeConfig.name }), _jsx("div", { className: "cf-nav-card-sub", children: isEdit ? '编辑渠道' : '新建渠道' })] })] }), _jsx("div", { className: "cf-nav-list", children: navItems.map((item) => {
                                                const childActive = !!item.children?.some((c) => c.id === activeSection);
                                                const active = activeSection === item.id || childActive;
                                                return (_jsxs("div", { children: [_jsxs("button", { type: "button", className: `cf-nav-item ${active ? 'active' : ''}`, "aria-current": active ? 'true' : undefined, onClick: () => scrollToSection(item.id), children: [_jsx("span", { className: "cf-nav-item-icon", children: item.icon }), _jsxs("span", { className: "cf-nav-item-copy", children: [_jsx("span", { className: "cf-nav-item-title", children: item.title }), item.description && _jsx("span", { className: "cf-nav-item-desc", children: item.description })] })] }), item.children && (_jsx("div", { className: "cf-nav-children", children: item.children.map((child) => (_jsx("button", { type: "button", className: `cf-nav-child ${activeSection === child.id ? 'active' : ''}`, "aria-current": activeSection === child.id ? 'true' : undefined, onClick: () => scrollToSection(child.id), children: child.title }, child.id))) }))] }, item.id));
                                            }) })] }), _jsxs("form", { id: "channel-form", className: "cf-form", onSubmit: (e) => {
                                        e.preventDefault();
                                        void submit();
                                    }, children: [_jsxs(Section, { id: "cf-section-basic", title: "\u57FA\u672C\u4FE1\u606F", description: "\u6E20\u9053\u7C7B\u578B\u3001\u540D\u79F0\u4E0E\u53EF\u7528\u6027\u3002", icon: _jsx(ServerIcon, { size: 16 }), children: [_jsxs("div", { className: "form-grid", children: [_jsx(Field, { label: "\u6E20\u9053\u7C7B\u578B *", children: _jsx(ChannelTypeCombobox, { value: type, onChange: changeType }) }), _jsx(Field, { label: "\u6E20\u9053\u540D\u79F0 *", hint: "\u540C\u4E00\u5F52\u5C5E\u4E0B\u552F\u4E00", children: _jsx("input", { type: "text", className: errClass('name'), value: form.name, onChange: (e) => set('name', e.target.value), placeholder: FIELD_PLACEHOLDERS.NAME, autoFocus: true }) }), type === 1 && (_jsx(Field, { label: "OpenAI Organization\uFF08\u53EF\u9009\uFF09", hint: typeConfig.hints?.baseUrl, children: _jsx("input", { type: "text", value: form.openai_organization, onChange: (e) => set('openai_organization', e.target.value), placeholder: "org-..." }) }))] }), !isEdit && (_jsx(SwitchRow, { label: "\u521B\u5EFA\u540E\u542F\u7528", description: "\u5173\u95ED\u540E\u4EE5\u7981\u7528\u72B6\u6001\u521B\u5EFA\uFF08status=2\uFF09\uFF0C\u4E4B\u540E\u53EF\u5728\u5217\u8868\u4E2D\u518D\u542F\u7528\u3002", checked: form.status !== CHANNEL_STATUS.MANUAL_DISABLED, onChange: (v) => set('status', v ? CHANNEL_STATUS.ENABLED : CHANNEL_STATUS.MANUAL_DISABLED) }))] }), _jsxs(Section, { id: "cf-section-credentials", title: "\u51ED\u8BC1", description: "\u63A5\u5165\u5730\u5740\u3001API Key \u4E0E\u521B\u5EFA\u65B9\u5F0F\u3002", icon: _jsx(KeyRoundIcon, { size: 16 }), children: [typeWarning && _jsx(Notice, { kind: "warn", children: typeWarning }), _jsxs("div", { className: "form-grid", children: [type === 3 && (_jsxs(_Fragment, { children: [_jsx(Field, { label: "Azure OpenAI Endpoint *", children: _jsx("input", { type: "text", className: `mono ${errClass('base_url')}`, value: form.base_url, onChange: (e) => set('base_url', e.target.value), placeholder: "https://your-resource.openai.azure.com" }) }), _jsx(Field, { label: "Default API Version *", children: _jsx("input", { type: "text", className: `mono ${errClass('other')}`, value: form.other, onChange: (e) => set('other', e.target.value), placeholder: "2025-04-01-preview" }) }), _jsx(Field, { label: "Responses API Version\uFF08\u53EF\u9009\uFF09", hint: "\u7559\u7A7A\u4F7F\u7528\u9ED8\u8BA4\uFF1B\u4EC5 Azure \u652F\u6301", children: _jsx("input", { type: "text", className: "mono", value: form.azure_responses_version, onChange: (e) => set('azure_responses_version', e.target.value), placeholder: "preview" }) })] })), type === 8 && (_jsx(Field, { label: "Full Base URL\uFF08\u652F\u6301 {model} *\uFF09", full: true, children: _jsx("input", { type: "text", className: `mono ${errClass('base_url')}`, value: form.base_url, onChange: (e) => set('base_url', e.target.value), placeholder: "https://your-upstream.example.com/v1/chat/completions" }) })), type === 18 && (_jsx(Field, { label: "Model Version *", children: _jsx("input", { type: "text", className: `mono ${errClass('other')}`, value: form.other, onChange: (e) => set('other', e.target.value), placeholder: "v2.1" }) })), type === 20 && (_jsx(Field, { label: "\u4F01\u4E1A\u8D26\u53F7", children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: form.is_enterprise_account, onChange: (e) => set('is_enterprise_account', e.target.checked) }), "\u4F7F\u7528 OpenRouter \u4F01\u4E1A\u8D26\u53F7"] }) })), type === 33 && (_jsx(Field, { label: "AWS Key \u7C7B\u578B", children: _jsxs("select", { value: form.aws_key_type, onChange: (e) => set('aws_key_type', e.target.value), children: [_jsx("option", { value: "ak_sk", children: "AccessKey / SecretAccessKey" }), _jsx("option", { value: "api_key", children: "API Key" })] }) })), type === 21 && (_jsx(Field, { label: "Knowledge Base ID *", children: _jsx("input", { type: "text", className: `mono ${errClass('other')}`, value: form.other, onChange: (e) => set('other', e.target.value) }) })), type === 22 && (_jsx(Field, { label: "Private Deployment URL", hint: "\u79C1\u6709\u90E8\u7F72\u5730\u5740", children: _jsx("input", { type: "text", className: "mono", value: form.base_url, onChange: (e) => set('base_url', e.target.value), placeholder: "https://..." }) })), type === 36 && (_jsx(Field, { label: "API Base URL\uFF08\u6CE8\u610F\uFF1A\u4E0D\u662F Chat API\uFF09*", hint: "\u586B\u5199 /suno \u4E4B\u524D\u7684\u5730\u5740", full: true, children: _jsx("input", { type: "text", className: `mono ${errClass('base_url')}`, value: form.base_url, onChange: (e) => set('base_url', e.target.value), placeholder: "https://..." }) })), type === 39 && (_jsx(Field, { label: "Account ID *", children: _jsx("input", { type: "text", className: `mono ${errClass('other')}`, value: form.other, onChange: (e) => set('other', e.target.value) }) })), type === 41 && (_jsxs(_Fragment, { children: [_jsx(Field, { label: "Vertex Key \u7C7B\u578B", children: _jsxs("select", { value: form.vertex_key_type, onChange: (e) => changeVertexKeyType(e.target.value), children: [_jsx("option", { value: "json", children: "Service Account JSON" }), _jsx("option", { value: "api_key", children: "API Key\uFF08\u4E0D\u652F\u6301\u6279\u91CF/\u591A key\uFF09" })] }) }), _jsx(Field, { label: "Deployment Region *", full: true, hint: 'JSON\uFF0C\u53EF\u505A\u6A21\u578B\u6620\u5C04\uFF0C\u4F8B\u5982 {"default":"us-central1","claude-3-5-sonnet-20240620":"europe-west1"}', children: _jsx("textarea", { className: `mono ${errClass('other')}`, rows: 2, value: form.other, onChange: (e) => set('other', e.target.value), placeholder: '{"default":"us-central1"}' }) })] })), type === 45 && (_jsxs(Field, { label: "VolcEngine Base URL *", children: [_jsxs("select", { value: !form.base_url.trim()
                                                                        ? ''
                                                                        : ['https://ark.cn-beijing.volces.com', 'https://ark.ap-southeast.bytepluses.com'].includes(form.base_url.trim())
                                                                            ? form.base_url.trim()
                                                                            : '__custom__', onChange: (e) => {
                                                                        if (e.target.value === '__custom__' || e.target.value === '')
                                                                            set('base_url', '');
                                                                        else
                                                                            set('base_url', e.target.value);
                                                                    }, children: [_jsx("option", { value: "", children: "\u8BF7\u9009\u62E9\u6216\u586B\u5199" }), _jsx("option", { value: "https://ark.cn-beijing.volces.com", children: "https://ark.cn-beijing.volces.com" }), _jsx("option", { value: "https://ark.ap-southeast.bytepluses.com", children: "https://ark.ap-southeast.bytepluses.com" }), _jsx("option", { value: "__custom__", children: "\u81EA\u5B9A\u4E49\u2026" })] }), (!form.base_url.trim() ||
                                                                    !['https://ark.cn-beijing.volces.com', 'https://ark.ap-southeast.bytepluses.com'].includes(form.base_url.trim())) && (_jsx("input", { type: "text", className: `mono mt8 ${errClass('base_url')}`, value: form.base_url, onChange: (e) => set('base_url', e.target.value), placeholder: "https://..." }))] })), type === 49 && (_jsx(Field, { label: "Agent ID *", children: _jsx("input", { type: "text", className: `mono ${errClass('other')}`, value: form.other, onChange: (e) => set('other', e.target.value) }) })), ![3, 8, 22, 36, 45, 58].includes(type) && (_jsxs(Field, { label: "Base URL", full: true, hint: typeConfig.hints?.baseUrl ||
                                                                '填写上游 API 地址；不要带 /v1 或结尾斜杠（除特殊类型外）', children: [_jsx("input", { type: "text", className: "mono", value: form.base_url, onChange: (e) => set('base_url', e.target.value), placeholder: "https://..." }), baseUrlTrailingV1 && (_jsx("span", { className: "err-text", children: "Base URL \u901A\u5E38\u4E0D\u5E94\u4EE5 /v1 \u7ED3\u5C3E\uFF0C\u8BF7\u786E\u8BA4\u4E0A\u6E38\u8981\u6C42" }))] })), type === 58 && (_jsxs(_Fragment, { children: [_jsx(Field, { label: "\u515C\u5E95 Base URL", full: true, hint: "\u8DEF\u7531\u4F7F\u7528\u76F8\u5BF9 upstream path \u65F6\u5FC5\u586B\uFF1B\u7559\u7A7A\u5219\u8DEF\u7531\u5FC5\u987B\u5199\u5B8C\u6574 URL", children: _jsx("input", { type: "text", className: `mono ${errClass('base_url')}`, value: form.base_url, onChange: (e) => set('base_url', e.target.value), placeholder: "https://upstream.example.com" }) }), _jsxs("div", { className: `field full ${errClass('advanced_custom')}`, children: [_jsx("label", { children: "Advanced Routes *" }), _jsx(AdvancedCustomEditor, { value: form.advanced_custom, onChange: (v) => set('advanced_custom', v) })] })] }))] }), !isEdit && (_jsxs("div", { className: "form-grid", children: [_jsx(Field, { label: "\u521B\u5EFA\u65B9\u5F0F", hint: supportsMulti ? undefined : '当前类型仅支持单个 key 创建', children: _jsx("select", { value: supportsMulti ? form.multi_key_mode : 'single', disabled: !supportsMulti, onChange: (e) => set('multi_key_mode', e.target.value), children: ADD_MODE_OPTIONS.map((o) => (_jsx("option", { value: o.value, children: o.label }, o.value))) }) }), form.multi_key_mode === 'multi_to_single' && supportsMulti && (_jsx(Field, { label: "\u591A key \u53D6\u7528\u7B56\u7565", children: _jsx("select", { value: form.multi_key_type, onChange: (e) => set('multi_key_type', e.target.value), children: MULTI_KEY_MODES.map((m) => (_jsx("option", { value: m.value, children: m.label }, m.value))) }) })), form.multi_key_mode === 'batch' && (_jsx(Field, { label: "\u6279\u91CF\u547D\u540D", children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: form.batch_add_set_key_prefix_2_name, onChange: (e) => set('batch_add_set_key_prefix_2_name', e.target.checked) }), "\u4EE5 key \u524D 8 \u4F4D\u533A\u5206\u6E20\u9053\u540D\uFF08\u591A\u4E2A key \u65F6\u5FC5\u987B\u5F00\u542F\uFF0C\u5426\u5219\u540C\u540D\u51B2\u7A81\uFF09"] }) }))] })), isEdit && isMultiKeyChannel && (_jsx("div", { className: "form-grid", children: _jsx(Field, { label: "\u591A key \u66F4\u65B0\u65B9\u5F0F", hint: "\u4EC5\u5F53\u586B\u5199\u4E86\u65B0 key \u65F6\u751F\u6548", children: _jsxs("select", { value: form.key_mode, onChange: (e) => set('key_mode', e.target.value), children: [_jsx("option", { value: "append", children: "Append\uFF08\u8FFD\u52A0\u5E76\u53BB\u91CD\uFF09" }), _jsx("option", { value: "replace", children: "Replace\uFF08\u66FF\u6362\u5168\u90E8\uFF09" })] }) }) })), _jsxs("div", { className: `field ${isBatchLike || isEdit ? 'full' : ''} ${errClass('key')}`, children: [_jsxs("label", { children: [isEdit ? '新 API Key（留空不变）' : 'API Key *', isBatchLike && (_jsxs("span", { className: "muted small", children: [" \u00B7 \u5171 ", form.key.split('\n').filter((l) => l.trim()).length, " \u4E2A key"] }))] }), type === 41 && form.vertex_key_type === 'json' && !isEdit && (_jsxs("div", { className: "row", style: { marginBottom: 6 }, children: [_jsx("input", { type: "file", accept: ".json,application/json", multiple: true, onChange: (e) => void onVertexFiles(e.target.files) }), _jsx("span", { className: "small muted", children: vertexFiles.length > 0
                                                                        ? `已读取：${vertexFiles.join(', ')}`
                                                                        : isBatchLike
                                                                            ? '选择多个 Service Account JSON 文件（或直接粘贴 JSON 数组）'
                                                                            : '选择单个 Service Account JSON 文件（或直接粘贴 JSON）' })] })), _jsx("textarea", { className: `mono ${errClass('key')}`, rows: isBatchLike ? 8 : isEdit ? 2 : 3, value: form.key, onChange: (e) => set('key', e.target.value), placeholder: keyPlaceholder, autoComplete: "off", spellCheck: false }), !isEdit && form.multi_key_mode === 'batch' && (_jsx("div", { className: "row mt8", children: _jsx("button", { type: "button", className: "btn small", onClick: removeDuplicateKeys, children: "\u53BB\u9664\u91CD\u590D key" }) })), _jsx("span", { className: "hint", children: "\u52A0\u5BC6\u4FDD\u5B58\uFF0C\u4FDD\u5B58\u540E\u4EC5\u663E\u793A\u5C3E\u53F7\uFF0C\u4E0D\u56DE\u663E\u660E\u6587" })] })] }), _jsxs(Section, { id: "cf-section-models", title: "\u6A21\u578B\u4E0E\u5206\u7EC4", description: "\u53EF\u7528\u6A21\u578B\u3001\u5206\u7EC4\u4E0E\u6A21\u578B\u91CD\u5B9A\u5411\u3002", icon: _jsx(BoxesIcon, { size: 16 }), children: [_jsx("div", { className: errClass('models'), children: _jsx(Field, { label: _jsxs(_Fragment, { children: ["\u6A21\u578B\u5217\u8868 *", _jsxs("span", { className: "cf-count", children: [csvInputToArray(form.models).length, " \u4E2A\u5DF2\u9009"] })] }), hint: typeConfig.hints?.models || '逗号分隔；点击候选即可加入输入框，也可手动输入', children: _jsx(KeyValueChips, { options: typeModels[String(type)] || [], selected: csvInputToArray(form.models), onChange: (next) => set('models', next.join(',')), placeholder: FIELD_PLACEHOLDERS.MODELS, filterable: true }) }) }), _jsx("div", { className: errClass('group'), children: _jsx(Field, { label: "\u5206\u7EC4 *", hint: "\u53EF\u8BBF\u95EE\u8BE5\u6E20\u9053\u7684\u4E3B\u7AD9\u7528\u6237\u5206\u7EC4\uFF0C\u9017\u53F7\u5206\u9694\uFF0C\u9ED8\u8BA4 default\uFF1B\u70B9\u51FB\u5019\u9009\u6216\u76F4\u63A5\u8F93\u5165", children: _jsx(KeyValueChips, { options: ['default', 'vip', 'svip'], selected: form.group, onChange: (next) => set('group', next.length > 0 ? next : ['default']), placeholder: FIELD_PLACEHOLDERS.GROUP }) }) }), _jsx(Field, { label: "\u6A21\u578B\u91CD\u5B9A\u5411 model_mapping\uFF08JSON \u5BF9\u8C61\uFF0C\u53EF\u9009\uFF09", full: true, hint: '\u952E\u4E3A\u8BF7\u6C42\u6A21\u578B\uFF0C\u503C\u4E3A\u4E0A\u6E38\u5B9E\u9645\u6A21\u578B\uFF1B\u503C\u5FC5\u987B\u662F\u5B57\u7B26\u4E32', children: _jsx("textarea", { className: `mono ${errClass('model_mapping')}`, rows: 2, value: form.model_mapping, onChange: (e) => set('model_mapping', e.target.value), placeholder: FIELD_PLACEHOLDERS.MODEL_MAPPING }) })] }), _jsxs(Section, { id: "cf-section-advanced", title: "\u9AD8\u7EA7\u8BBE\u7F6E", description: "\u4F18\u5148\u7EA7\u3001\u8986\u76D6\u89C4\u5219\u3001\u989D\u5916\u8BBE\u7F6E\u3001\u5B57\u6BB5\u900F\u4F20\u4E0E\u4E0A\u6E38\u6A21\u578B\u63A2\u6D4B\u3002", icon: _jsx(SettingsIcon, { size: 16 }), children: [_jsx(SubSection, { id: "cf-section-advanced-general", title: "\u4F18\u5148\u7EA7\u4E0E\u8986\u76D6", children: _jsxs("div", { className: "form-grid", children: [_jsx(Field, { label: "\u4F18\u5148\u7EA7 priority", hint: "\u6570\u503C\u8D8A\u5927\u8D8A\u4F18\u5148", children: _jsx("input", { type: "number", value: form.priority, onChange: (e) => set('priority', Number(e.target.value)) }) }), _jsx(Field, { label: "\u6743\u91CD weight", hint: "\u8D1F\u8F7D\u5747\u8861\u6743\u91CD\uFF0C\u8D8A\u5927\u5206\u914D\u8D8A\u591A", children: _jsx("input", { type: "number", value: form.weight, onChange: (e) => set('weight', Number(e.target.value)) }) }), _jsx(Field, { label: "\u6D4B\u8BD5\u6A21\u578B test_model", hint: "\u7559\u7A7A\u53D6\u6A21\u578B\u5217\u8868\u7B2C\u4E00\u4E2A\uFF0C\u515C\u5E95 gpt-4o-mini", children: _jsx("input", { type: "text", value: form.test_model, onChange: (e) => set('test_model', e.target.value), placeholder: FIELD_PLACEHOLDERS.TEST_MODEL }) }), _jsx("div", { className: "full", children: _jsx(SwitchRow, { label: "\u81EA\u52A8\u7981\u7528 auto_ban", description: "\u4E3B\u7AD9\u81EA\u52A8\u7981\u7528\u5F02\u5E38\u6E20\u9053", checked: form.auto_ban === 1, onChange: (v) => set('auto_ban', v ? 1 : 0) }) }), _jsx(Field, { label: "\u6807\u7B7E tag\uFF08\u53EF\u9009\uFF09", children: _jsx("input", { type: "text", value: form.tag, onChange: (e) => set('tag', e.target.value), placeholder: FIELD_PLACEHOLDERS.TAG }) }), _jsx(Field, { label: "\u7AEF\u70B9\u7C7B\u578B endpoint_type\uFF08hub \u8FDE\u901A\u6027\u6D4B\u8BD5\u7528\uFF09", children: _jsx("select", { value: endpointType, onChange: (e) => setEndpointType(e.target.value), children: ENDPOINT_TYPES.map((x) => (_jsx("option", { value: x.value, children: x.label }, x.value))) }) }), _jsx(Field, { label: "\u5907\u6CE8 remark", full: true, children: _jsx("input", { type: "text", className: errClass('remark'), value: form.remark, onChange: (e) => set('remark', e.target.value), placeholder: FIELD_PLACEHOLDERS.REMARK }) }), _jsx(Field, { label: "\u72B6\u6001\u7801\u6620\u5C04 status_code_mapping\uFF08JSON\uFF09", full: true, hint: '\u952E\u4E3A\u539F\u72B6\u6001\u7801\uFF0C\u503C\u4E3A\u6620\u5C04\u540E\u7684\u72B6\u6001\u7801\uFF0C\u8303\u56F4 100-599\uFF0C\u4F8B\u5982 {"400":"500","429":"503"}', children: _jsx("textarea", { className: `mono ${errClass('status_code_mapping')}`, rows: 2, value: form.status_code_mapping, onChange: (e) => set('status_code_mapping', e.target.value), placeholder: FIELD_PLACEHOLDERS.STATUS_CODE_MAPPING }) }), _jsx(Field, { label: "\u53C2\u6570\u8986\u76D6 param_override\uFF08JSON \u5BF9\u8C61\uFF09", full: true, hint: `支持模板 {"operations":[{"path":"temperature","mode":"set","value":0.7,"conditions":[{"path":"model","mode":"prefix","value":"gpt"}],"logic":"AND"}]}`, children: _jsx("textarea", { className: `mono ${errClass('param_override')}`, rows: 3, value: form.param_override, onChange: (e) => set('param_override', e.target.value) }) }), _jsx(Field, { label: "\u8BF7\u6C42\u5934\u8986\u76D6 header_override\uFF08JSON \u5BF9\u8C61\uFF09", full: true, hint: `例如 {"*":true,"re:^X-Trace-.*$":true,"X-Foo":"{client_header:X-Foo}","Authorization":"Bearer {api_key}"}`, children: _jsx("textarea", { className: `mono ${errClass('header_override')}`, rows: 3, value: form.header_override, onChange: (e) => set('header_override', e.target.value) }) })] }) }), _jsx(SubSection, { id: "cf-section-extra", title: "\u6E20\u9053\u989D\u5916\u8BBE\u7F6E", children: _jsxs("div", { className: "form-grid", children: [type === 1 && (_jsx(Field, { label: "\u5F3A\u5236\u683C\u5F0F\u5316 force_format", full: true, children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: form.force_format, onChange: (e) => set('force_format', e.target.checked) }), "\u5F3A\u5236\u628A\u54CD\u5E94\u8F6C\u4E3A OpenAI \u683C\u5F0F"] }) })), _jsx(Field, { label: "\u601D\u8003\u5185\u5BB9\u8F6C\u6B63\u6587 thinking_to_content", children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: form.thinking_to_content, onChange: (e) => set('thinking_to_content', e.target.checked) }), "\u628A reasoning/thinking \u5B57\u6BB5\u4F5C\u4E3A\u6B63\u6587\u8FD4\u56DE"] }) }), _jsx(Field, { label: "\u900F\u4F20\u8BF7\u6C42\u4F53 pass_through_body_enabled", children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: form.pass_through_body_enabled, onChange: (e) => set('pass_through_body_enabled', e.target.checked) }), "\u4E0D\u89E3\u6790\u8BF7\u6C42\u4F53\u76F4\u63A5\u900F\u4F20"] }) }), _jsx(Field, { label: "\u7981\u7528\u4EFB\u52A1\u8F6E\u8BE2\u7B49\u5F85 disable_task_polling_sleep", children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: form.disable_task_polling_sleep, onChange: (e) => set('disable_task_polling_sleep', e.target.checked) }), "\u5F02\u6B65\u4EFB\u52A1\u8F6E\u8BE2\u65F6\u4E0D\u4F11\u7720"] }) }), _jsx(Field, { label: "\u4EE3\u7406 proxy\uFF08\u53EF\u9009\uFF09", hint: "\u4F8B\u5982 socks5://user:pass@host:port\uFF1B\u5BC6\u94A5\u7C7B\u4FE1\u606F\u4E0D\u4F1A\u5199\u5165\u65E5\u5FD7", children: _jsx("input", { type: "text", className: "mono", value: form.proxy, onChange: (e) => set('proxy', e.target.value), placeholder: "socks5://user:pass@host:port" }) }), _jsx(Field, { label: "\u7CFB\u7EDF\u63D0\u793A\u8BCD system_prompt\uFF08\u53EF\u9009\uFF09", full: true, children: _jsx("textarea", { rows: 2, value: form.system_prompt, onChange: (e) => set('system_prompt', e.target.value) }) }), _jsx(Field, { label: "\u8986\u76D6\u5DF2\u6709\u7CFB\u7EDF\u63D0\u793A\u8BCD system_prompt_override", full: true, children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: form.system_prompt_override, onChange: (e) => set('system_prompt_override', e.target.checked) }), "\u7528\u4E0A\u9762\u7684 system_prompt \u8986\u76D6\u8BF7\u6C42\u4E2D\u7684 system \u6D88\u606F"] }) })] }) }), [1, 14, 57].includes(type) && (_jsx(SubSection, { id: "cf-section-passthrough", title: "\u5B57\u6BB5\u900F\u4F20\u63A7\u5236", children: _jsxs("div", { className: "form-grid", children: [_jsx(Field, { label: "allow_service_tier", children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: form.allow_service_tier, onChange: (e) => set('allow_service_tier', e.target.checked) }), "\u900F\u4F20 service_tier"] }) }), (type === 1 || type === 57) && (_jsxs(_Fragment, { children: [_jsx(Field, { label: "disable_store", children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: form.disable_store, onChange: (e) => set('disable_store', e.target.checked) }), "\u5F3A\u5236 store=false"] }) }), _jsx(Field, { label: "allow_safety_identifier", children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: form.allow_safety_identifier, onChange: (e) => set('allow_safety_identifier', e.target.checked) }), "\u900F\u4F20 safety_identifier"] }) }), _jsx(Field, { label: "allow_include_obfuscation", children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: form.allow_include_obfuscation, onChange: (e) => set('allow_include_obfuscation', e.target.checked) }), "\u5141\u8BB8 include_obfuscation"] }) })] })), (type === 1 || type === 14 || type === 57) && (_jsx(Field, { label: "allow_inference_geo", children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: form.allow_inference_geo, onChange: (e) => set('allow_inference_geo', e.target.checked) }), "\u900F\u4F20 inference_geo"] }) })), type === 14 && (_jsxs(_Fragment, { children: [_jsx(Field, { label: "allow_speed", children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: form.allow_speed, onChange: (e) => set('allow_speed', e.target.checked) }), "\u900F\u4F20 speed"] }) }), _jsx(Field, { label: "claude_beta_query", children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: form.claude_beta_query, onChange: (e) => set('claude_beta_query', e.target.checked) }), "\u900F\u4F20 beta \u67E5\u8BE2\u53C2\u6570"] }) })] }))] }) })), supportsModelFetch && (_jsx(SubSection, { id: "cf-section-upstream", title: "\u4E0A\u6E38\u6A21\u578B\u63A2\u6D4B", children: _jsxs("div", { className: "form-grid", children: [_jsx(Field, { label: "\u5B9A\u65F6\u68C0\u6D4B\u4E0A\u6E38\u6A21\u578B\u66F4\u65B0", children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", checked: form.upstream_model_update_check_enabled, onChange: (e) => {
                                                                                const v = e.target.checked;
                                                                                setForm((f) => ({
                                                                                    ...f,
                                                                                    upstream_model_update_check_enabled: v,
                                                                                    upstream_model_update_auto_sync_enabled: v ? f.upstream_model_update_auto_sync_enabled : false,
                                                                                }));
                                                                            } }), "\u5F00\u542F\u68C0\u6D4B"] }) }), _jsx(Field, { label: "\u68C0\u6D4B\u5230\u65B0\u6A21\u578B\u540E\u81EA\u52A8\u540C\u6B65", children: _jsxs("label", { className: "checkbox", children: [_jsx("input", { type: "checkbox", disabled: !form.upstream_model_update_check_enabled, checked: form.upstream_model_update_auto_sync_enabled, onChange: (e) => set('upstream_model_update_auto_sync_enabled', e.target.checked) }), "\u81EA\u52A8\u540C\u6B65\u6A21\u578B\u5217\u8868"] }) }), _jsx(Field, { label: "\u5FFD\u7565\u7684\u6A21\u578B\uFF08\u9017\u53F7\u5206\u9694\uFF0C\u652F\u6301 re: \u524D\u7F00\u6B63\u5219\uFF09", full: true, children: _jsx("input", { type: "text", value: form.upstream_model_update_ignored_models, onChange: (e) => set('upstream_model_update_ignored_models', e.target.value), placeholder: "\u4F8B\u5982 gpt-3.5-turbo,re:^tts-" }) })] }) }))] }), isEdit && channel && (_jsxs("div", { className: "small muted mt8", children: ["settings \u9884\u89C8\uFF1A", _jsx("span", { className: "mono wrap", children: buildSettingsJSON(form) })] }))] })] })] }), _jsxs("footer", { className: "cf-footer", children: [_jsx("button", { type: "button", className: "btn", onClick: onClose, children: "\u53D6\u6D88" }), _jsx("button", { type: "submit", form: "channel-form", className: "btn primary", disabled: busy, children: busy ? '保存中…' : isEdit ? '保存' : '创建' })] })] }) }));
}
// 兼容旧导出
export function parseGroupList(v) {
    return parseGroups(v);
}
