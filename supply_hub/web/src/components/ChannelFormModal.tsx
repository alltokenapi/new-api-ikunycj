import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api } from '../lib/api'
import type { Channel } from '../lib/types'
import { ErrorBanner, Field, Notice } from './ui'
import { AdvancedCustomEditor } from './AdvancedCustomEditor'
import {
  BoxesIcon,
  ChannelIcon,
  ChevronDownIcon,
  KeyRoundIcon,
  ServerIcon,
  SettingsIcon,
} from './icons'
import {
  ADD_MODE_OPTIONS,
  CHANNEL_STATUS,
  CHANNEL_TYPE_OPTIONS,
  CHANNEL_TYPE_WARNINGS,
  ENDPOINT_TYPES,
  FIELD_PLACEHOLDERS,
  MODEL_FETCHABLE_TYPES,
  MULTI_KEY_MODES,
  TYPE_TO_KEY_PROMPT,
  UNTESTABLE_TYPES,
  getChannelTypeConfig,
  getDefaultBaseUrl,
} from '../lib/channelTypes'
import {
  CHANNEL_FORM_DEFAULT_VALUES,
  buildSettingsJSON,
  createAdvancedCustomConfig,
  stringifyAdvancedCustomConfig,
  isMultiKeyModeSupported,
  parseGroups,
  transformChannelToFormDefaults,
  transformFormDataToCreatePayload,
  transformFormDataToUpdatePayload,
  validateChannelForm,
  type ChannelFormValues,
} from '../lib/channelForm'

function toggleInList(list: string[], value: string): string[] {
  return list.includes(value) ? list.filter((x) => x !== value) : [...list, value]
}

function csvInputToArray(v: string): string[] {
  return [...new Set(v.split(',').map((x) => x.trim()).filter(Boolean))]
}

function KeyValueChips({
  options,
  selected,
  onChange,
  placeholder,
  filterable = false,
}: {
  options: string[]
  selected: string[]
  onChange: (next: string[]) => void
  placeholder: string
  filterable?: boolean
}) {
  // 输入框直接展示「已选」列表（逗号分隔）：点选下方候选会同步写入输入框，
  // 也可以直接在输入框里手动键入任意值。
  const [text, setText] = useState(selected.join(','))
  const [filter, setFilter] = useState('')
  const selectedKey = selected.join('\u0000')
  useEffect(() => {
    // 外部 selected 变化（点选候选等）时同步输入框；用户正在输入时保持原样。
    if (csvInputToArray(text).join('\u0000') !== selectedKey) {
      setText(selected.join(','))
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedKey])

  const commit = (v: string) => {
    setText(v)
    onChange(csvInputToArray(v))
  }
  const all = [...new Set([...options, ...selected])]
  const shown = filterable && filter.trim()
    ? all.filter((opt) => opt.toLowerCase().includes(filter.trim().toLowerCase()))
    : all
  return (
    <div>
      {filterable && all.length > 8 && (
        <input
          type="text"
          className="grow"
          style={{ marginBottom: 6 }}
          value={filter}
          placeholder="筛选候选模型…"
          onChange={(e) => setFilter(e.target.value)}
        />
      )}
      {shown.length > 0 && (
        <div className="chips">
          {shown.map((opt) => (
            <button
              type="button"
              key={opt}
              className={`chip ${selected.includes(opt) ? 'active' : ''}`}
              onClick={() => onChange(toggleInList(selected, opt))}
            >
              {opt}
            </button>
          ))}
        </div>
      )}
      <input
        type="text"
        className="grow"
        style={{ marginTop: 6, width: '100%' }}
        value={text}
        placeholder={placeholder}
        onChange={(e) => commit(e.target.value)}
        onBlur={() => setText(csvInputToArray(text).join(','))}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault()
            setText(csvInputToArray(text).join(','))
          }
        }}
      />
    </div>
  )
}

// 表单分区：主站 ChannelMutateDrawer 的 SideDrawerSection 风格（图标 + 标题 + 说明，始终展开）。
function Section({
  id,
  title,
  description,
  icon,
  children,
}: {
  id: string
  title: string
  description?: string
  icon: ReactNode
  children: ReactNode
}) {
  return (
    <section id={id} className="cf-section">
      <div className="cf-section-head">
        <span className="cf-section-icon">{icon}</span>
        <div className="cf-section-copy">
          <h3 className="cf-section-title">{title}</h3>
          {description && <p className="cf-section-desc">{description}</p>}
        </div>
      </div>
      <div className="cf-section-body">{children}</div>
    </section>
  )
}

// 高级设置内部的子分区（对应主站左导航 Advanced 的嵌套子项）。
function SubSection({ id, title, children }: { id: string; title: string; children: ReactNode }) {
  return (
    <section id={id} className="cf-subsection">
      <h4 className="cf-subtitle">{title}</h4>
      {children}
    </section>
  )
}

// 开关：主站表单里的 Switch（纯 CSS，不依赖组件库）。
function Switch({
  checked,
  onChange,
  disabled,
  label,
}: {
  checked: boolean
  onChange: (next: boolean) => void
  disabled?: boolean
  label: string
}) {
  return (
    <label className="cf-switch">
      <input
        type="checkbox"
        role="switch"
        aria-label={label}
        checked={checked}
        disabled={disabled}
        onChange={(e) => onChange(e.target.checked)}
      />
      <span className="cf-switch-track" />
      <span className="cf-switch-thumb" />
    </label>
  )
}

function SwitchRow({
  label,
  description,
  checked,
  onChange,
  disabled,
}: {
  label: string
  description?: string
  checked: boolean
  onChange: (next: boolean) => void
  disabled?: boolean
}) {
  return (
    <div className="cf-switch-row">
      <div className="cf-switch-copy">
        <div className="cf-switch-label">{label}</div>
        {description && <div className="cf-switch-desc">{description}</div>}
      </div>
      <Switch checked={checked} onChange={onChange} disabled={disabled} label={label} />
    </div>
  )
}

// 渠道类型选择：主站 Combobox 的简化版（可搜索，不引入依赖）。
function ChannelTypeCombobox({ value, onChange }: { value: number; onChange: (next: number) => void }) {
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const rootRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const onDocDown = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDocDown)
    return () => document.removeEventListener('mousedown', onDocDown)
  }, [open])

  const selected = CHANNEL_TYPE_OPTIONS.find((o) => o.value === value)
  const q = query.trim().toLowerCase()
  const filtered = q
    ? CHANNEL_TYPE_OPTIONS.filter((o) => `${o.label} ${o.value}`.toLowerCase().includes(q))
    : CHANNEL_TYPE_OPTIONS

  return (
    <div
      className="cf-combo"
      ref={rootRef}
      onKeyDown={(e) => {
        if (e.key === 'Escape' && open) {
          e.stopPropagation()
          setOpen(false)
        }
      }}
    >
      <button
        type="button"
        className="cf-combo-trigger"
        aria-haspopup="listbox"
        aria-expanded={open}
        onClick={() => {
          setOpen((v) => !v)
          setQuery('')
        }}
      >
        <span className="cf-combo-value">
          {selected ? selected.label : '渠道类型'} <span className="muted">({value})</span>
        </span>
        <ChevronDownIcon size={16} className="muted" />
      </button>
      {open && (
        <div className="cf-combo-pop">
          <input
            type="text"
            autoFocus
            className="cf-combo-search"
            placeholder="搜索渠道类型…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          <ul role="listbox" aria-label="渠道类型">
            {filtered.map((o) => (
              <li key={o.value}>
                <button
                  type="button"
                  role="option"
                  aria-selected={o.value === value}
                  className={`cf-combo-option ${o.value === value ? 'active' : ''}`}
                  onClick={() => {
                    onChange(o.value)
                    setOpen(false)
                  }}
                >
                  <span>
                    {o.label} <span className="muted">({o.value})</span>
                  </span>
                  {UNTESTABLE_TYPES.has(o.value) && (
                    <span className="cf-combo-hint">不支持自动测试</span>
                  )}
                </button>
              </li>
            ))}
            {filtered.length === 0 && <li className="cf-combo-empty">没有匹配的渠道类型</li>}
          </ul>
        </div>
      )}
    </div>
  )
}

export function ChannelFormModal({
  channel,
  onClose,
  onSaved,
}: {
  channel: Channel | null
  onClose: () => void
  onSaved: (saved: Channel, count?: number) => Promise<void>
}) {
  const isEdit = !!channel
  const [form, setForm] = useState<ChannelFormValues>(() =>
    channel ? transformChannelToFormDefaults(channel) : { ...CHANNEL_FORM_DEFAULT_VALUES },
  )
  const [endpointType, setEndpointType] = useState(channel?.endpoint_type || '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [errorField, setErrorField] = useState('')
  const [vertexFiles, setVertexFiles] = useState<string[]>([])
  // 主站 GET /api/models 按渠道类型分组的候选模型（经 hub 后端代理，失败时静默降级为纯手动输入）
  const [typeModels, setTypeModels] = useState<Record<string, string[]>>({})
  useEffect(() => {
    let alive = true
    api
      .get<Record<string, string[]>>('/channel-models')
      .then((data) => {
        if (alive && data && typeof data === 'object') setTypeModels(data)
      })
      .catch(() => {
        /* 候选模型加载失败不影响手动输入 */
      })
    return () => {
      alive = false
    }
  }, [])

  const set = <K extends keyof ChannelFormValues>(key: K, value: ChannelFormValues[K]) => {
    setForm((f) => ({ ...f, [key]: value }))
  }
  const type = form.type
  const typeConfig = getChannelTypeConfig(type)
  const supportsMulti = isMultiKeyModeSupported(type, form.vertex_key_type)
  const isMultiKeyChannel = !!channel?.is_multi_key
  const typeWarning = CHANNEL_TYPE_WARNINGS[type]
  const vertexJson = type === 41 && form.vertex_key_type === 'json'
  const isBatchLike = !isEdit && (form.multi_key_mode === 'batch' || form.multi_key_mode === 'multi_to_single')
  const baseUrlTrailingV1 = /\/v1\/?$/.test(form.base_url.trim())
  const supportsModelFetch = MODEL_FETCHABLE_TYPES.has(type)

  const keyPlaceholder = useMemo(() => {
    if (isEdit) return '留空表示不修改 key'
    if (type === 33) {
      return form.aws_key_type === 'api_key'
        ? form.multi_key_mode === 'batch'
          ? '每行一个：APIKey|Region'
          : 'APIKey|Region'
        : form.multi_key_mode === 'batch'
          ? '每行一个：AccessKey|SecretAccessKey|Region'
          : 'AccessKey|SecretAccessKey|Region'
    }
    const prompt = TYPE_TO_KEY_PROMPT[type]
    if (prompt) return prompt
    if (vertexJson) {
      return form.multi_key_mode === 'batch' || form.multi_key_mode === 'multi_to_single'
        ? 'Service Account JSON 数组：[{...},{...}]'
        : 'Service Account JSON：{"type":"service_account", ...}'
    }
    return form.multi_key_mode === 'batch' ? '每行一个 API Key' : FIELD_PLACEHOLDERS.KEY
  }, [isEdit, type, form.aws_key_type, form.multi_key_mode, vertexJson])

  const removeDuplicateKeys = () => {
    const lines = form.key
      .split('\n')
      .map((l) => l.trim())
      .filter(Boolean)
    set('key', [...new Set(lines)].join('\n'))
  }

  const onVertexFiles = async (files: FileList | null) => {
    if (!files || files.length === 0) return
    const parsed: unknown[] = []
    try {
      for (const file of Array.from(files)) {
        const text = await file.text()
        parsed.push(JSON.parse(text))
      }
    } catch (e) {
      setError(`读取 JSON 文件失败：${(e as Error).message}`)
      return
    }
    setVertexFiles(Array.from(files).map((f) => f.name))
    if (parsed.length === 1 && form.multi_key_mode === 'single') {
      set('key', JSON.stringify(parsed[0]))
    } else {
      set('key', JSON.stringify(parsed))
      // 多文件默认切到多 key 模式（若支持）
      if (supportsMulti && form.multi_key_mode === 'single') set('multi_key_mode', 'multi_to_single')
    }
  }

  const changeType = (nextType: number) => {
    setForm((f) => {
      const next = { ...f, type: nextType }
      // 与主站交互一致：切换类型时若默认 Base URL 为空且尚未填写则预填默认地址
      const def = getDefaultBaseUrl(nextType)
      const prevDef = getDefaultBaseUrl(f.type)
      if (def && (!f.base_url.trim() || f.base_url.trim() === prevDef)) {
        next.base_url = def
      }
      // 讯飞 (18) 切换时 other 为空自动填 v2.1
      if (nextType === 18 && !f.other.trim()) next.other = 'v2.1'
      // Advanced Custom (58) 切换时初始化一条默认路由
      if (nextType === 58 && !f.advanced_custom.trim()) {
        next.advanced_custom = stringifyAdvancedCustomConfig(createAdvancedCustomConfig())
      }
      // 不支持多 key 的类型强制回 single
      if (!isMultiKeyModeSupported(nextType, next.vertex_key_type)) next.multi_key_mode = 'single'
      return next
    })
    setVertexFiles([])
    setError('')
    setErrorField('')
  }

  const changeVertexKeyType = (v: 'json' | 'api_key') => {
    setForm((f) => ({
      ...f,
      vertex_key_type: v,
      multi_key_mode: v === 'api_key' ? 'single' : f.multi_key_mode,
    }))
  }

  const submit = async () => {
    setError('')
    setErrorField('')
    const v = validateChannelForm(form, isEdit)
    if (v) {
      setError(v.message)
      setErrorField(v.field)
      return
    }
    if (type === 58 && form.base_url.trim() === '' && form.advanced_custom.trim() === '') {
      setError('请先配置 Advanced Custom 路由')
      setErrorField('advanced_custom')
      return
    }
    setBusy(true)
    try {
      if (isEdit) {
        const payload: Record<string, unknown> = {
          ...transformFormDataToUpdatePayload(form),
          endpoint_type: endpointType,
        }
        if (isMultiKeyChannel) {
          payload.key_mode = form.key_mode
        }
        const saved = await api.put<Channel>(`/channels/${channel!.id}`, payload)
        await onSaved(saved, 1)
      } else {
        const payload = transformFormDataToCreatePayload(form)
        const res = await api.post<{ id: number; channel: Channel; items: Channel[]; count: number }>('/channels', {
          ...payload,
          endpoint_type: endpointType,
        })
        await onSaved(res.channel, res.count)
      }
    } catch (e) {
      setError((e as Error).message)
      setBusy(false)
    }
  }

  const errClass = (field: string) => (errorField === field ? 'field-error' : '')

  // ── 抽屉外壳 / 左导航 / 滚动定位（对齐主站 ChannelMutateDrawer） ──
  const bodyRef = useRef<HTMLDivElement>(null)
  const [activeSection, setActiveSection] = useState('cf-section-basic')
  const showPassthrough = [1, 14, 57].includes(type)
  type FormNavItem = {
    id: string
    title: string
    description?: string
    icon: ReactNode
    children?: { id: string; title: string }[]
  }
  const navItems: FormNavItem[] = [
    { id: 'cf-section-basic', title: '基本信息', description: '渠道类型、名称与状态', icon: <ServerIcon size={16} /> },
    { id: 'cf-section-credentials', title: '凭证', description: '接入地址与 API Key', icon: <KeyRoundIcon size={16} /> },
    { id: 'cf-section-models', title: '模型与分组', description: '可用模型与分组', icon: <BoxesIcon size={16} /> },
    {
      id: 'cf-section-advanced',
      title: '高级设置',
      description: '覆盖、透传与探测',
      icon: <SettingsIcon size={16} />,
      children: [
        { id: 'cf-section-advanced-general', title: '优先级与覆盖' },
        { id: 'cf-section-extra', title: '渠道额外设置' },
        ...(showPassthrough ? [{ id: 'cf-section-passthrough', title: '字段透传控制' }] : []),
        ...(supportsModelFetch ? [{ id: 'cf-section-upstream', title: '上游模型探测' }] : []),
      ],
    },
  ]
  const allSectionIds = navItems.flatMap((item) => [item.id, ...(item.children?.map((c) => c.id) ?? [])])

  const scrollToSection = (id: string) => {
    const root = bodyRef.current
    const el = root?.querySelector<HTMLElement>(`#${id}`)
    if (!el) return
    setActiveSection(id)
    el.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }

  const handleBodyScroll = () => {
    const root = bodyRef.current
    if (!root) return
    const rootTop = root.getBoundingClientRect().top
    let current = allSectionIds[0]
    for (const id of allSectionIds) {
      const el = root.querySelector<HTMLElement>(`#${id}`)
      if (el && el.getBoundingClientRect().top - rootTop <= 140) current = id
    }
    if (root.scrollTop + root.clientHeight >= root.scrollHeight - 4) {
      current = allSectionIds[allSectionIds.length - 1]
    }
    setActiveSection(current)
  }

  useEffect(() => {
    setActiveSection('cf-section-basic')
    bodyRef.current?.scrollTo({ top: 0 })
  }, [type])

  // 校验失败时错误提示在抽屉顶部，把滚动位置带回去，避免用户看不到原因。
  useEffect(() => {
    if (error) bodyRef.current?.scrollTo({ top: 0, behavior: 'smooth' })
  }, [error])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    const prevOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => {
      window.removeEventListener('keydown', onKey)
      document.body.style.overflow = prevOverflow
    }
  }, [onClose])

  return (
    <div
      className="cf-overlay"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
    >
      <aside className="cf-drawer" role="dialog" aria-modal="true" aria-label={isEdit ? '编辑渠道' : '新建渠道'}>
        <header className="cf-header">
          <div className="cf-header-main">
            <span className="cf-title-icon">
              <ChannelIcon size={20} />
            </span>
            <div className="cf-title-copy">
              <h2 className="cf-title">
                {isEdit ? '编辑渠道' : '新建渠道'}
                <span className="cf-title-sub">{typeConfig.name}</span>
              </h2>
              <p className="cf-header-desc">
                {isEdit
                  ? `更新渠道「${channel!.name}」的配置，完成后点击保存。`
                  : '填写渠道所需信息，保存后即可测试连通性并提交主站。'}
              </p>
            </div>
          </div>
          <button type="button" className="cf-close" onClick={onClose} aria-label="关闭">
            ✕
          </button>
        </header>

        <div className="cf-body" ref={bodyRef} onScroll={handleBodyScroll}>
          <ErrorBanner error={error} />
          {isEdit && (
            <Notice kind="info">
              当前 key：<span className="mono">••••{channel!.key_hint}</span>
              {channel!.is_multi_key ? `（多 key，共 ${channel!.multi_key_size} 个）` : ''}
              {channel!.remote_channel_id > 0 ? '，已推送主站' : ''}。编辑时 key 留空表示不变；修改 key 或影响连通的字段后需重新测试才能再次同步。
            </Notice>
          )}

          <div className="cf-cols">
            <nav className="cf-nav" aria-label="渠道表单导航">
              <div className="cf-nav-card">
                <span className="cf-nav-card-icon">
                  <ChannelIcon size={18} />
                </span>
                <div className="min-w-0">
                  <div className="cf-nav-card-title">{typeConfig.name}</div>
                  <div className="cf-nav-card-sub">{isEdit ? '编辑渠道' : '新建渠道'}</div>
                </div>
              </div>
              <div className="cf-nav-list">
                {navItems.map((item) => {
                  const childActive = !!item.children?.some((c) => c.id === activeSection)
                  const active = activeSection === item.id || childActive
                  return (
                    <div key={item.id}>
                      <button
                        type="button"
                        className={`cf-nav-item ${active ? 'active' : ''}`}
                        aria-current={active ? 'true' : undefined}
                        onClick={() => scrollToSection(item.id)}
                      >
                        <span className="cf-nav-item-icon">{item.icon}</span>
                        <span className="cf-nav-item-copy">
                          <span className="cf-nav-item-title">{item.title}</span>
                          {item.description && <span className="cf-nav-item-desc">{item.description}</span>}
                        </span>
                      </button>
                      {item.children && (
                        <div className="cf-nav-children">
                          {item.children.map((child) => (
                            <button
                              key={child.id}
                              type="button"
                              className={`cf-nav-child ${activeSection === child.id ? 'active' : ''}`}
                              aria-current={activeSection === child.id ? 'true' : undefined}
                              onClick={() => scrollToSection(child.id)}
                            >
                              {child.title}
                            </button>
                          ))}
                        </div>
                      )}
                    </div>
                  )
                })}
              </div>
            </nav>

            <form
              id="channel-form"
              className="cf-form"
              onSubmit={(e) => {
                e.preventDefault()
                void submit()
              }}
            >
              {/* 基本信息 */}
              <Section
                id="cf-section-basic"
                title="基本信息"
                description="渠道类型、名称与可用性。"
                icon={<ServerIcon size={16} />}
              >
                <div className="form-grid">
                  <Field label="渠道类型 *">
                    <ChannelTypeCombobox value={type} onChange={changeType} />
                  </Field>
                  <Field label="渠道名称 *" hint="同一归属下唯一">
                    <input
                      type="text"
                      className={errClass('name')}
                      value={form.name}
                      onChange={(e) => set('name', e.target.value)}
                      placeholder={FIELD_PLACEHOLDERS.NAME}
                      autoFocus
                    />
                  </Field>
                  {type === 1 && (
                    <Field label="OpenAI Organization（可选）" hint={typeConfig.hints?.baseUrl}>
                      <input
                        type="text"
                        value={form.openai_organization}
                        onChange={(e) => set('openai_organization', e.target.value)}
                        placeholder="org-..."
                      />
                    </Field>
                  )}
                </div>
                {!isEdit && (
                  <SwitchRow
                    label="创建后启用"
                    description="关闭后以禁用状态创建（status=2），之后可在列表中再启用。"
                    checked={form.status !== CHANNEL_STATUS.MANUAL_DISABLED}
                    onChange={(v) => set('status', v ? CHANNEL_STATUS.ENABLED : CHANNEL_STATUS.MANUAL_DISABLED)}
                  />
                )}
              </Section>

              {/* 凭证 */}
              <Section
                id="cf-section-credentials"
                title="凭证"
                description="接入地址、API Key 与创建方式。"
                icon={<KeyRoundIcon size={16} />}
              >
                {typeWarning && <Notice kind="warn">{typeWarning}</Notice>}
        <div className="form-grid">
          {type === 3 && (
            <>
              <Field label="Azure OpenAI Endpoint *">
                <input
                  type="text"
                  className={`mono ${errClass('base_url')}`}
                  value={form.base_url}
                  onChange={(e) => set('base_url', e.target.value)}
                  placeholder="https://your-resource.openai.azure.com"
                />
              </Field>
              <Field label="Default API Version *">
                <input
                  type="text"
                  className={`mono ${errClass('other')}`}
                  value={form.other}
                  onChange={(e) => set('other', e.target.value)}
                  placeholder="2025-04-01-preview"
                />
              </Field>
              <Field label="Responses API Version（可选）" hint="留空使用默认；仅 Azure 支持">
                <input
                  type="text"
                  className="mono"
                  value={form.azure_responses_version}
                  onChange={(e) => set('azure_responses_version', e.target.value)}
                  placeholder="preview"
                />
              </Field>
            </>
          )}
          {type === 8 && (
            <Field label="Full Base URL（支持 {model} *）" full>
              <input
                type="text"
                className={`mono ${errClass('base_url')}`}
                value={form.base_url}
                onChange={(e) => set('base_url', e.target.value)}
                placeholder="https://api.openai.com/v1/chat/completions"
              />
            </Field>
          )}
          {type === 18 && (
            <Field label="Model Version *">
              <input
                type="text"
                className={`mono ${errClass('other')}`}
                value={form.other}
                onChange={(e) => set('other', e.target.value)}
                placeholder="v2.1"
              />
            </Field>
          )}
          {type === 20 && (
            <Field label="企业账号">
              <label className="checkbox">
                <input
                  type="checkbox"
                  checked={form.is_enterprise_account}
                  onChange={(e) => set('is_enterprise_account', e.target.checked)}
                />
                使用 OpenRouter 企业账号
              </label>
            </Field>
          )}
          {type === 33 && (
            <Field label="AWS Key 类型">
              <select value={form.aws_key_type} onChange={(e) => set('aws_key_type', e.target.value as 'ak_sk' | 'api_key')}>
                <option value="ak_sk">AccessKey / SecretAccessKey</option>
                <option value="api_key">API Key</option>
              </select>
            </Field>
          )}
          {type === 21 && (
            <Field label="Knowledge Base ID *">
              <input
                type="text"
                className={`mono ${errClass('other')}`}
                value={form.other}
                onChange={(e) => set('other', e.target.value)}
              />
            </Field>
          )}
          {type === 22 && (
            <Field label="Private Deployment URL" hint="私有部署地址，例如 https://fastgpt.run/api/openapi">
              <input
                type="text"
                className="mono"
                value={form.base_url}
                onChange={(e) => set('base_url', e.target.value)}
                placeholder="https://fastgpt.run/api/openapi"
              />
            </Field>
          )}
          {type === 36 && (
            <Field label="API Base URL（注意：不是 Chat API）*" hint="填写 /suno 之前的地址" full>
              <input
                type="text"
                className={`mono ${errClass('base_url')}`}
                value={form.base_url}
                onChange={(e) => set('base_url', e.target.value)}
                placeholder="https://api.sunoapi.org"
              />
            </Field>
          )}
          {type === 39 && (
            <Field label="Account ID *">
              <input
                type="text"
                className={`mono ${errClass('other')}`}
                value={form.other}
                onChange={(e) => set('other', e.target.value)}
              />
            </Field>
          )}
          {type === 41 && (
            <>
              <Field label="Vertex Key 类型">
                <select
                  value={form.vertex_key_type}
                  onChange={(e) => changeVertexKeyType(e.target.value as 'json' | 'api_key')}
                >
                  <option value="json">Service Account JSON</option>
                  <option value="api_key">API Key（不支持批量/多 key）</option>
                </select>
              </Field>
              <Field label="Deployment Region *" full hint='JSON，可做模型映射，例如 {"default":"us-central1","claude-3-5-sonnet-20240620":"europe-west1"}'>
                <textarea
                  className={`mono ${errClass('other')}`}
                  rows={2}
                  value={form.other}
                  onChange={(e) => set('other', e.target.value)}
                  placeholder='{"default":"us-central1"}'
                />
              </Field>
            </>
          )}
          {type === 45 && (
            <Field label="VolcEngine Base URL *">
              <select
                value={
                  ['https://ark.cn-beijing.volces.com', 'https://ark.ap-southeast.bytepluses.com'].includes(
                    form.base_url.trim(),
                  ) || !form.base_url.trim()
                    ? form.base_url.trim() || 'https://ark.cn-beijing.volces.com'
                    : '__custom__'
                }
                onChange={(e) => {
                  if (e.target.value === '__custom__') set('base_url', '')
                  else set('base_url', e.target.value)
                }}
              >
                <option value="https://ark.cn-beijing.volces.com">https://ark.cn-beijing.volces.com</option>
                <option value="https://ark.ap-southeast.bytepluses.com">https://ark.ap-southeast.bytepluses.com</option>
                <option value="__custom__">自定义…</option>
              </select>
              {(!form.base_url.trim() ||
                !['https://ark.cn-beijing.volces.com', 'https://ark.ap-southeast.bytepluses.com'].includes(
                  form.base_url.trim(),
                )) && (
                <input
                  type="text"
                  className={`mono mt8 ${errClass('base_url')}`}
                  value={form.base_url}
                  onChange={(e) => set('base_url', e.target.value)}
                  placeholder="https://ark.cn-beijing.volces.com"
                />
              )}
            </Field>
          )}
          {type === 49 && (
            <Field label="Agent ID *">
              <input
                type="text"
                className={`mono ${errClass('other')}`}
                value={form.other}
                onChange={(e) => set('other', e.target.value)}
              />
            </Field>
          )}
          {![3, 8, 22, 36, 45, 58].includes(type) && (
            <Field
              label="Base URL"
              full
              hint={
                typeConfig.hints?.baseUrl ||
                '留空使用默认地址；不要带 /v1 或结尾斜杠（除特殊类型外）'
              }
            >
              <input
                type="text"
                className="mono"
                value={form.base_url}
                onChange={(e) => set('base_url', e.target.value)}
                placeholder={getDefaultBaseUrl(type) || 'https://...'}
              />
              {baseUrlTrailingV1 && (
                <span className="err-text">Base URL 通常不应以 /v1 结尾，请确认上游要求</span>
              )}
            </Field>
          )}
          {type === 58 && (
            <>
              <Field label="兜底 Base URL" full hint="路由使用相对 upstream path 时必填；留空则路由必须写完整 URL">
                <input
                  type="text"
                  className={`mono ${errClass('base_url')}`}
                  value={form.base_url}
                  onChange={(e) => set('base_url', e.target.value)}
                  placeholder="https://upstream.example.com"
                />
              </Field>
              <div className={`field full ${errClass('advanced_custom')}`}>
                <label>Advanced Routes *</label>
                <AdvancedCustomEditor value={form.advanced_custom} onChange={(v) => set('advanced_custom', v)} />
              </div>
            </>
          )}
        </div>

        {/* 创建方式（仅新建） */}
        {!isEdit && (
          <div className="form-grid">
            <Field label="创建方式" hint={supportsMulti ? undefined : '当前类型仅支持单个 key 创建'}>
              <select
                value={supportsMulti ? form.multi_key_mode : 'single'}
                disabled={!supportsMulti}
                onChange={(e) => set('multi_key_mode', e.target.value as ChannelFormValues['multi_key_mode'])}
              >
                {ADD_MODE_OPTIONS.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </select>
            </Field>
            {form.multi_key_mode === 'multi_to_single' && supportsMulti && (
              <Field label="多 key 取用策略">
                <select
                  value={form.multi_key_type}
                  onChange={(e) => set('multi_key_type', e.target.value as 'random' | 'polling')}
                >
                  {MULTI_KEY_MODES.map((m) => (
                    <option key={m.value} value={m.value}>
                      {m.label}
                    </option>
                  ))}
                </select>
              </Field>
            )}
            {form.multi_key_mode === 'batch' && (
              <Field label="批量命名">
                <label className="checkbox">
                  <input
                    type="checkbox"
                    checked={form.batch_add_set_key_prefix_2_name}
                    onChange={(e) => set('batch_add_set_key_prefix_2_name', e.target.checked)}
                  />
                  以 key 前 8 位区分渠道名（多个 key 时必须开启，否则同名冲突）
                </label>
              </Field>
            )}
          </div>
        )}

        {/* 多 key 编辑：append / replace */}
        {isEdit && isMultiKeyChannel && (
          <div className="form-grid">
            <Field label="多 key 更新方式" hint="仅当填写了新 key 时生效">
              <select value={form.key_mode} onChange={(e) => set('key_mode', e.target.value as 'append' | 'replace')}>
                <option value="append">Append（追加并去重）</option>
                <option value="replace">Replace（替换全部）</option>
              </select>
            </Field>
          </div>
        )}

        <div className={`field ${isBatchLike || isEdit ? 'full' : ''} ${errClass('key')}`}>
          <label>
            {isEdit ? '新 API Key（留空不变）' : 'API Key *'}
            {isBatchLike && (
              <span className="muted small"> · 共 {form.key.split('\n').filter((l) => l.trim()).length} 个 key</span>
            )}
          </label>
          {type === 41 && form.vertex_key_type === 'json' && !isEdit && (
            <div className="row" style={{ marginBottom: 6 }}>
              <input type="file" accept=".json,application/json" multiple onChange={(e) => void onVertexFiles(e.target.files)} />
              <span className="small muted">
                {vertexFiles.length > 0
                  ? `已读取：${vertexFiles.join(', ')}`
                  : isBatchLike
                    ? '选择多个 Service Account JSON 文件（或直接粘贴 JSON 数组）'
                    : '选择单个 Service Account JSON 文件（或直接粘贴 JSON）'}
              </span>
            </div>
          )}
          <textarea
            className={`mono ${errClass('key')}`}
            rows={isBatchLike ? 8 : isEdit ? 2 : 3}
            value={form.key}
            onChange={(e) => set('key', e.target.value)}
            placeholder={keyPlaceholder}
            autoComplete="off"
            spellCheck={false}
          />
          {!isEdit && form.multi_key_mode === 'batch' && (
            <div className="row mt8">
              <button type="button" className="btn small" onClick={removeDuplicateKeys}>
                去除重复 key
              </button>
            </div>
          )}
          <span className="hint">加密保存，保存后仅显示尾号，不回显明文</span>
        </div>
      </Section>

      {/* Models & Groups */}
      <Section
        id="cf-section-models"
        title="模型与分组"
        description="可用模型、分组与模型重定向。"
        icon={<BoxesIcon size={16} />}
      >
        <div className={errClass('models')}>
          <Field
            label={
              <>
                模型列表 *
                <span className="cf-count">{csvInputToArray(form.models).length} 个已选</span>
              </>
            }
            hint={typeConfig.hints?.models || '逗号分隔；点击候选即可加入输入框，也可手动输入'}
          >
            <KeyValueChips
              options={typeModels[String(type)] || []}
              selected={csvInputToArray(form.models)}
              onChange={(next) => set('models', next.join(','))}
              placeholder={FIELD_PLACEHOLDERS.MODELS}
              filterable
            />
          </Field>
        </div>
        <div className={errClass('group')}>
          <Field label="分组 *" hint="可访问该渠道的主站用户分组，逗号分隔，默认 default；点击候选或直接输入">
            <KeyValueChips
              options={['default', 'vip', 'svip']}
              selected={form.group}
              onChange={(next) => set('group', next.length > 0 ? next : ['default'])}
              placeholder={FIELD_PLACEHOLDERS.GROUP}
            />
          </Field>
        </div>
        <Field label="模型重定向 model_mapping（JSON 对象，可选）" full hint='键为请求模型，值为上游实际模型；值必须是字符串'>
          <textarea
            className={`mono ${errClass('model_mapping')}`}
            rows={2}
            value={form.model_mapping}
            onChange={(e) => set('model_mapping', e.target.value)}
            placeholder={FIELD_PLACEHOLDERS.MODEL_MAPPING}
          />
        </Field>
      </Section>

      {/* Advanced Settings */}
      <Section
        id="cf-section-advanced"
        title="高级设置"
        description="优先级、覆盖规则、额外设置、字段透传与上游模型探测。"
        icon={<SettingsIcon size={16} />}
      >
        <SubSection id="cf-section-advanced-general" title="优先级与覆盖">
          <div className="form-grid">
          <Field label="优先级 priority" hint="数值越大越优先">
            <input type="number" value={form.priority} onChange={(e) => set('priority', Number(e.target.value))} />
          </Field>
          <Field label="权重 weight" hint="负载均衡权重，越大分配越多">
            <input type="number" value={form.weight} onChange={(e) => set('weight', Number(e.target.value))} />
          </Field>
          <Field label="测试模型 test_model" hint="留空取模型列表第一个，兜底 gpt-4o-mini">
            <input
              type="text"
              value={form.test_model}
              onChange={(e) => set('test_model', e.target.value)}
              placeholder={FIELD_PLACEHOLDERS.TEST_MODEL}
            />
          </Field>
          <div className="full">
            <SwitchRow
              label="自动禁用 auto_ban"
              description="主站自动禁用异常渠道"
              checked={form.auto_ban === 1}
              onChange={(v) => set('auto_ban', v ? 1 : 0)}
            />
          </div>
          <Field label="标签 tag（可选）">
            <input type="text" value={form.tag} onChange={(e) => set('tag', e.target.value)} placeholder={FIELD_PLACEHOLDERS.TAG} />
          </Field>
          <Field label="端点类型 endpoint_type（hub 连通性测试用）">
            <select value={endpointType} onChange={(e) => setEndpointType(e.target.value)}>
              {ENDPOINT_TYPES.map((x) => (
                <option key={x.value} value={x.value}>
                  {x.label}
                </option>
              ))}
            </select>
          </Field>
          <Field label="备注 remark" full>
            <input
              type="text"
              className={errClass('remark')}
              value={form.remark}
              onChange={(e) => set('remark', e.target.value)}
              placeholder={FIELD_PLACEHOLDERS.REMARK}
            />
          </Field>
          <Field
            label="状态码映射 status_code_mapping（JSON）"
            full
            hint='键为原状态码，值为映射后的状态码，范围 100-599，例如 {"400":"500","429":"503"}'
          >
            <textarea
              className={`mono ${errClass('status_code_mapping')}`}
              rows={2}
              value={form.status_code_mapping}
              onChange={(e) => set('status_code_mapping', e.target.value)}
              placeholder={FIELD_PLACEHOLDERS.STATUS_CODE_MAPPING}
            />
          </Field>
          <Field
            label="参数覆盖 param_override（JSON 对象）"
            full
            hint={`支持模板 {"operations":[{"path":"temperature","mode":"set","value":0.7,"conditions":[{"path":"model","mode":"prefix","value":"gpt"}],"logic":"AND"}]}`}
          >
            <textarea
              className={`mono ${errClass('param_override')}`}
              rows={3}
              value={form.param_override}
              onChange={(e) => set('param_override', e.target.value)}
            />
          </Field>
          <Field
            label="请求头覆盖 header_override（JSON 对象）"
            full
            hint={`例如 {"*":true,"re:^X-Trace-.*$":true,"X-Foo":"{client_header:X-Foo}","Authorization":"Bearer {api_key}"}`}
          >
            <textarea
              className={`mono ${errClass('header_override')}`}
              rows={3}
              value={form.header_override}
              onChange={(e) => set('header_override', e.target.value)}
            />
          </Field>
        </div>
        </SubSection>

      {/* Channel Extra Settings */}
      <SubSection id="cf-section-extra" title="渠道额外设置">
        <div className="form-grid">
          {type === 1 && (
            <Field label="强制格式化 force_format" full>
              <label className="checkbox">
                <input type="checkbox" checked={form.force_format} onChange={(e) => set('force_format', e.target.checked)} />
                强制把响应转为 OpenAI 格式
              </label>
            </Field>
          )}
          <Field label="思考内容转正文 thinking_to_content">
            <label className="checkbox">
              <input
                type="checkbox"
                checked={form.thinking_to_content}
                onChange={(e) => set('thinking_to_content', e.target.checked)}
              />
              把 reasoning/thinking 字段作为正文返回
            </label>
          </Field>
          <Field label="透传请求体 pass_through_body_enabled">
            <label className="checkbox">
              <input
                type="checkbox"
                checked={form.pass_through_body_enabled}
                onChange={(e) => set('pass_through_body_enabled', e.target.checked)}
              />
              不解析请求体直接透传
            </label>
          </Field>
          <Field label="禁用任务轮询等待 disable_task_polling_sleep">
            <label className="checkbox">
              <input
                type="checkbox"
                checked={form.disable_task_polling_sleep}
                onChange={(e) => set('disable_task_polling_sleep', e.target.checked)}
              />
              异步任务轮询时不休眠
            </label>
          </Field>
          <Field label="代理 proxy（可选）" hint="例如 socks5://user:pass@host:port；密钥类信息不会写入日志">
            <input
              type="text"
              className="mono"
              value={form.proxy}
              onChange={(e) => set('proxy', e.target.value)}
              placeholder="socks5://user:pass@host:port"
            />
          </Field>
          <Field label="系统提示词 system_prompt（可选）" full>
            <textarea rows={2} value={form.system_prompt} onChange={(e) => set('system_prompt', e.target.value)} />
          </Field>
          <Field label="覆盖已有系统提示词 system_prompt_override" full>
            <label className="checkbox">
              <input
                type="checkbox"
                checked={form.system_prompt_override}
                onChange={(e) => set('system_prompt_override', e.target.checked)}
              />
              用上面的 system_prompt 覆盖请求中的 system 消息
            </label>
          </Field>
        </div>
      </SubSection>

      {/* Field passthrough（仅 1 / 14 / 57） */}
      {[1, 14, 57].includes(type) && (
        <SubSection id="cf-section-passthrough" title="字段透传控制">
          <div className="form-grid">
            <Field label="allow_service_tier">
              <label className="checkbox">
                <input
                  type="checkbox"
                  checked={form.allow_service_tier}
                  onChange={(e) => set('allow_service_tier', e.target.checked)}
                />
                透传 service_tier
              </label>
            </Field>
            {(type === 1 || type === 57) && (
              <>
                <Field label="disable_store">
                  <label className="checkbox">
                    <input
                      type="checkbox"
                      checked={form.disable_store}
                      onChange={(e) => set('disable_store', e.target.checked)}
                    />
                    强制 store=false
                  </label>
                </Field>
                <Field label="allow_safety_identifier">
                  <label className="checkbox">
                    <input
                      type="checkbox"
                      checked={form.allow_safety_identifier}
                      onChange={(e) => set('allow_safety_identifier', e.target.checked)}
                    />
                    透传 safety_identifier
                  </label>
                </Field>
                <Field label="allow_include_obfuscation">
                  <label className="checkbox">
                    <input
                      type="checkbox"
                      checked={form.allow_include_obfuscation}
                      onChange={(e) => set('allow_include_obfuscation', e.target.checked)}
                    />
                    允许 include_obfuscation
                  </label>
                </Field>
              </>
            )}
            {(type === 1 || type === 14 || type === 57) && (
              <Field label="allow_inference_geo">
                <label className="checkbox">
                  <input
                    type="checkbox"
                    checked={form.allow_inference_geo}
                    onChange={(e) => set('allow_inference_geo', e.target.checked)}
                  />
                  透传 inference_geo
                </label>
              </Field>
            )}
            {type === 14 && (
              <>
                <Field label="allow_speed">
                  <label className="checkbox">
                    <input
                      type="checkbox"
                      checked={form.allow_speed}
                      onChange={(e) => set('allow_speed', e.target.checked)}
                    />
                    透传 speed
                  </label>
                </Field>
                <Field label="claude_beta_query">
                  <label className="checkbox">
                    <input
                      type="checkbox"
                      checked={form.claude_beta_query}
                      onChange={(e) => set('claude_beta_query', e.target.checked)}
                    />
                    透传 beta 查询参数
                  </label>
                </Field>
              </>
            )}
          </div>
        </SubSection>
      )}

      {/* Upstream Model Detection */}
      {supportsModelFetch && (
        <SubSection id="cf-section-upstream" title="上游模型探测">
          <div className="form-grid">
            <Field label="定时检测上游模型更新">
              <label className="checkbox">
                <input
                  type="checkbox"
                  checked={form.upstream_model_update_check_enabled}
                  onChange={(e) => {
                    const v = e.target.checked
                    setForm((f) => ({
                      ...f,
                      upstream_model_update_check_enabled: v,
                      upstream_model_update_auto_sync_enabled: v ? f.upstream_model_update_auto_sync_enabled : false,
                    }))
                  }}
                />
                开启检测
              </label>
            </Field>
            <Field label="检测到新模型后自动同步">
              <label className="checkbox">
                <input
                  type="checkbox"
                  disabled={!form.upstream_model_update_check_enabled}
                  checked={form.upstream_model_update_auto_sync_enabled}
                  onChange={(e) => set('upstream_model_update_auto_sync_enabled', e.target.checked)}
                />
                自动同步模型列表
              </label>
            </Field>
            <Field label="忽略的模型（逗号分隔，支持 re: 前缀正则）" full>
              <input
                type="text"
                value={form.upstream_model_update_ignored_models}
                onChange={(e) => set('upstream_model_update_ignored_models', e.target.value)}
                placeholder="例如 gpt-3.5-turbo,re:^tts-"
              />
            </Field>
          </div>
        </SubSection>
      )}

      </Section>

              {isEdit && channel && (
                <div className="small muted mt8">
                  settings 预览：<span className="mono wrap">{buildSettingsJSON(form)}</span>
                </div>
              )}
            </form>
          </div>
        </div>

        <footer className="cf-footer">
          <button type="button" className="btn" onClick={onClose}>
            取消
          </button>
          <button type="submit" form="channel-form" className="btn primary" disabled={busy}>
            {busy ? '保存中…' : isEdit ? '保存' : '创建'}
          </button>
        </footer>
      </aside>
    </div>
  )
}

// 兼容旧导出
export function parseGroupList(v: string): string[] {
  return parseGroups(v)
}
