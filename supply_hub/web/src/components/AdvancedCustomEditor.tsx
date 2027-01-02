import { useState } from 'react'
import {
  ADVANCED_CUSTOM_AUTH_MODE_OPTIONS,
  ADVANCED_CUSTOM_INCOMING_PATH_OPTIONS,
  ADVANCED_CUSTOM_TEMPLATE_OPTIONS,
  buildAdvancedCustomAuth,
  cloneAdvancedCustomConfig,
  createAdvancedCustomRoute,
  getAdvancedCustomAuthMode,
  getAdvancedCustomConverterDefaults,
  getAdvancedCustomConverterOptions,
  getAdvancedCustomTemplateConfig,
  normalizeAdvancedCustomConfig,
  parseAdvancedCustomConfig,
  parseAdvancedCustomRouteModels,
  stringifyAdvancedCustomConfig,
  validateAdvancedCustomConfig,
  type AdvancedCustomAuthMode,
  type AdvancedCustomConfig,
  type AdvancedCustomConverter,
  type AdvancedCustomRoute,
} from '../lib/channelForm'

/**
 * Advanced Custom（渠道类型 58）路由编辑器。
 * 编辑值是 JSON 字符串（与 settings.advanced_custom 对齐）。
 */
export function AdvancedCustomEditor({ value, onChange }: { value: string; onChange: (next: string) => void }) {
  const [rawMode, setRawMode] = useState(false)
  const config: AdvancedCustomConfig = parseAdvancedCustomConfig(value) || { advanced_routes: [] }
  const routes = config.advanced_routes || []
  const validation = validateAdvancedCustomConfig(parseAdvancedCustomConfig(value) || null)

  const update = (next: AdvancedCustomConfig) => {
    onChange(stringifyAdvancedCustomConfig(next))
  }
  const updateRoute = (index: number, patch: Partial<AdvancedCustomRoute>) => {
    const next = cloneAdvancedCustomConfig(config)
    const list = next.advanced_routes || []
    list[index] = { ...list[index], ...patch }
    next.advanced_routes = list
    update(next)
  }
  const removeRoute = (index: number) => {
    const next = cloneAdvancedCustomConfig(config)
    next.advanced_routes = (next.advanced_routes || []).filter((_, i) => i !== index)
    update(next)
  }
  const addRoute = () => {
    const next = cloneAdvancedCustomConfig(config)
    next.advanced_routes = [...(next.advanced_routes || []), createAdvancedCustomRoute()]
    update(next)
  }

  if (rawMode) {
    return (
      <div>
        <div className="row" style={{ marginBottom: 8 }}>
          <button type="button" className="btn small" onClick={() => setRawMode(false)}>
            切换为可视化编辑
          </button>
          <span className="small muted">直接编辑 advanced_custom JSON</span>
        </div>
        <textarea
          className="mono"
          rows={14}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder='{"advanced_routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"/v1/chat/completions","converter":"none"}]}'
        />
        {validation && <div className="err-text">{routeErrorText(validation)}</div>}
      </div>
    )
  }

  return (
    <div className="ac-editor">
      <div className="row" style={{ marginBottom: 8 }}>
        <select
          value=""
          onChange={(e) => {
            if (!e.target.value) return
            const tpl = getAdvancedCustomTemplateConfig(e.target.value)
            update(tpl)
          }}
        >
          <option value="">从模板导入…</option>
          {ADVANCED_CUSTOM_TEMPLATE_OPTIONS.map((t) => (
            <option key={t.value} value={t.value}>
              {t.label}
            </option>
          ))}
        </select>
        <button type="button" className="btn small" onClick={addRoute}>
          + 添加路由
        </button>
        <button type="button" className="btn small" onClick={() => setRawMode(true)}>
          JSON 编辑
        </button>
      </div>
      {routes.length === 0 && <div className="alert warn">至少需要一条路由</div>}
      {routes.map((route, index) => {
        const converter = (route.converter || 'none') as AdvancedCustomConverter
        const authMode = getAdvancedCustomAuthMode(route)
        const converterOptions = getAdvancedCustomConverterOptions(route.incoming_path || '')
        const placeholder = getAdvancedCustomConverterDefaults(converter, route.incoming_path || '').upstream_path
        return (
          <div key={index} className="ac-route">
            <div className="row between" style={{ marginBottom: 6 }}>
              <strong className="small">路由 #{index + 1}</strong>
              <button type="button" className="btn small danger" onClick={() => removeRoute(index)}>
                删除路由
              </button>
            </div>
            <div className="form-grid">
              <div className="field">
                <label>Incoming Path *</label>
                <input
                  type="text"
                  list={`ac-incoming-${index}`}
                  value={route.incoming_path}
                  placeholder="/v1/chat/completions"
                  onChange={(e) => updateRoute(index, { incoming_path: e.target.value })}
                />
                <datalist id={`ac-incoming-${index}`}>
                  {ADVANCED_CUSTOM_INCOMING_PATH_OPTIONS.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </datalist>
              </div>
              <div className="field">
                <label>Converter</label>
                <select
                  value={converter}
                  onChange={(e) => {
                    const nextConverter = e.target.value as AdvancedCustomConverter
                    const defaults = getAdvancedCustomConverterDefaults(nextConverter, route.incoming_path || '')
                    updateRoute(index, {
                      converter: nextConverter,
                      upstream_path: defaults.upstream_path,
                      auth: defaults.auth,
                    })
                  }}
                >
                  {converterOptions.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
              </div>
              <div className="field full">
                <label>Upstream Path *</label>
                <input
                  type="text"
                  className="mono"
                  value={route.upstream_path}
                  placeholder={placeholder}
                  onChange={(e) => updateRoute(index, { upstream_path: e.target.value })}
                />
                <span className="hint">以 / 开头的相对路径（拼接 Base URL），或完整 http(s) URL</span>
              </div>
              <div className="field full">
                <label>限定模型（可选，逗号分隔）</label>
                <input
                  type="text"
                  value={(route.models || []).join(',')}
                  placeholder="留空表示兜底路由；支持 re: 前缀正则，例如 re:^gpt-.*$"
                  onChange={(e) => {
                    const models = parseAdvancedCustomRouteModels(e.target.value)
                    updateRoute(index, { models: models.length > 0 ? models : undefined })
                  }}
                />
              </div>
              <div className="field">
                <label>Auth 方式</label>
                <select
                  value={authMode}
                  onChange={(e) =>
                    updateRoute(index, {
                      auth: buildAdvancedCustomAuth(e.target.value as AdvancedCustomAuthMode, route.auth),
                    })
                  }
                >
                  {ADVANCED_CUSTOM_AUTH_MODE_OPTIONS.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
              </div>
              {authMode === 'header' || authMode === 'query' ? (
                <>
                  <div className="field">
                    <label>{authMode === 'header' ? 'Header Name' : 'Query 参数名'} *</label>
                    <input
                      type="text"
                      value={route.auth?.name || ''}
                      onChange={(e) =>
                        updateRoute(index, {
                          auth: { type: authMode, name: e.target.value, value: route.auth?.value || '' },
                        })
                      }
                    />
                  </div>
                  <div className="field full">
                    <label>Auth 值 *</label>
                    <input
                      type="text"
                      className="mono"
                      value={route.auth?.value || ''}
                      placeholder="Bearer {api_key}"
                      onChange={(e) =>
                        updateRoute(index, {
                          auth: { type: authMode, name: route.auth?.name || '', value: e.target.value },
                        })
                      }
                    />
                    <span className="hint">支持 {'{api_key}'} 占位符</span>
                  </div>
                </>
              ) : null}
            </div>
          </div>
        )
      })}
      {validation && <div className="err-text">{routeErrorText(validation)}</div>}
    </div>
  )
}

function routeErrorText(v: { message: string; routeIndex?: number }): string {
  return typeof v.routeIndex === 'number' ? `路由 #${v.routeIndex + 1}：${v.message}` : v.message
}

export function advancedCustomSummary(value: string): { routeCount: number; valid: boolean; labels: string[] } {
  const config = parseAdvancedCustomConfig(value)
  if (!config) return { routeCount: 0, valid: false, labels: [] }
  const normalized = normalizeAdvancedCustomConfig(config)
  const routes = normalized.advanced_routes || []
  const labels: string[] = []
  for (const r of routes) {
    const label = r.incoming_path || ''
    if (label && !labels.includes(label)) labels.push(label)
  }
  return { routeCount: routes.length, valid: validateAdvancedCustomConfig(normalized) === null, labels }
}
